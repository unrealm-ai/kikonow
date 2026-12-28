import test from 'node:test';
import assert from 'node:assert/strict';
import fs from 'node:fs/promises';
import { Window } from 'happy-dom';
import { parse, compileScript } from '@vue/compiler-sfc';
import esbuild from 'esbuild';

const win = new Window({ url: 'http://127.0.0.1:5173/' });
for (const key of [
  'window', 'document', 'navigator', 'HTMLElement', 'Element', 'SVGElement', 'Node', 'Text', 'Comment',
  'Image', 'InputEvent', 'MouseEvent', 'KeyboardEvent', 'HTMLInputElement', 'HTMLSelectElement', 'Document',
  'MutationObserver', 'ResizeObserver', 'getComputedStyle', 'requestAnimationFrame', 'cancelAnimationFrame',
]) {
  const value = key === 'window' ? win : win[key];
  if (value !== undefined) {
    Object.defineProperty(globalThis, key, {
      configurable: true,
      writable: true,
      value:
        typeof value === 'function' && ['getComputedStyle', 'requestAnimationFrame', 'cancelAnimationFrame'].includes(key)
          ? value.bind(win)
          : value,
    });
  }
}

const built = await esbuild.build({
  stdin: {
    contents: `
      export { default as PlatformProjectsView } from './src/direction2/views/PlatformProjectsView.vue';
      export { setLocale } from './src/direction2/i18n/index.ts';
      export { createApp, h, nextTick, ref } from 'vue';
      export { NMessageProvider, NDialogProvider } from 'naive-ui';
    `,
    resolveDir: process.cwd(),
    loader: 'ts',
  },
  bundle: true,
  write: false,
  format: 'esm',
  platform: 'node',
  define: {
    'import.meta.env.VITE_PLATFORM_REAL': 'true',
    'import.meta.env.DEV': 'false',
  },
  plugins: [
    {
      name: 'vue-test',
      setup(build) {
        build.onLoad({ filter: /\.vue$/ }, async ({ path }) => {
          if (path.endsWith('/TaskDetailPanel.vue')) {
            return {
              contents:
                "import {defineComponent,h} from 'vue';export default defineComponent({props:['taskId','workspaceId'],setup:p=>()=>h('div',{'data-testid':'stub-task-detail'},p.workspaceId+':'+p.taskId)})",
              loader: 'ts',
            };
          }
          const source = await fs.readFile(path, 'utf8');
          const { descriptor } = parse(source);
          return {
            contents: compileScript(descriptor, { id: path, inlineTemplate: true }).content,
            loader: 'ts',
          };
        });
      },
    },
  ],
});

const { PlatformProjectsView, setLocale, createApp, h, nextTick, ref, NMessageProvider, NDialogProvider } =
  await import(`data:text/javascript;base64,${Buffer.from(built.outputFiles[0].text).toString('base64')}`);

const wait = async (ms = 60) => {
  await new Promise(r => setTimeout(r, ms));
  await nextTick();
};

const defaultPermissions = {
  member_access: { mode: 'workspace', allow_user_ids: [], deny_user_ids: [], allow_channel_principals: true },
  tool_policy: { mode: 'read_only', allowed_tools: [], denied_tools: ['delete_issue'], require_explicit_authorization: false },
  enforce_authorization_whitelist: false,
  allowed_authorization_ids: [],
  execution_policy: { allow_handoff_within_project: true, require_human_confirmation_for_writes: false },
};

const sampleProject = (overrides = {}) => ({
  id: 'p1',
  workspace_id: 'w1',
  name: 'Customer Operations',
  description: 'Handles order lookup and refund workflows.',
  status: 'active',
  version: 2,
  can_manage: true,
  agent_count: 1,
  plugin_count: 2,
  task_count: 1,
  permissions: structuredClone(defaultPermissions),
  agents: [
    {
      agent_id: 'emp-1',
      name: 'Support Specialist',
      role: 'Refunds',
      avatar: 'v3-001',
      agent_enabled: true,
      enabled: true,
      created_at: '2026-12-28T10:00:00Z',
    },
  ],
  plugins: [
    {
      plugin_id: 'plug-gh',
      plugin_name: 'GitHub',
      plugin_scope: 'official',
      plugin_enabled: true,
      version_id: 'pv-1',
      version_label: '1.2.0',
      auth_type: 'oauth',
      authorization_id: 'auth-1',
      authorization_name: 'Engineering GitHub',
      authorization_valid: true,
      tool_grants: null,
      discovered_tools: [
        { name: 'get_issue', description: 'Read issue', schema_digest: 'd1', read_only: true },
        { name: 'delete_issue', description: 'Delete issue', schema_digest: 'd2', read_only: false },
      ],
      effective_tools: ['get_issue'],
      effective_status: 'ready',
      enabled: true,
    },
    {
      plugin_id: 'plug-custom',
      plugin_name: 'Unannotated CRM',
      plugin_scope: 'workspace',
      plugin_enabled: true,
      version_id: 'pv-2',
      version_label: '1.0.0',
      auth_type: 'none',
      authorization_id: null,
      tool_grants: null,
      discovered_tools: [{ name: 'update_ticket', schema_digest: 'd3', read_only: false }],
      effective_tools: [],
      effective_status: 'all_tools_filtered_by_policy',
      enabled: true,
    },
  ],
  created_by: 'u1',
  created_at: '2026-12-28T10:00:00Z',
  updated_at: '2026-12-28T12:00:00Z',
  ...overrides,
});

const sampleTask = (overrides = {}) => ({
  task_id: 't-proj-1',
  session_id: 's-proj-1',
  conversation_id: 'c1',
  project_id: 'p1',
  project: { id: 'p1', name: 'Customer Operations', status: 'active' },
  title: 'Audit Q4 Refunds',
  agent: { id: 'emp-1', name: 'Support Specialist', avatar: 'v3-001' },
  source: { kind: 'chat_delegation', chat_session_id: 'chat-1', chat_input_id: 'in-1' },
  lifecycle: 'active',
  execution: { state: 'idle', active_turn_id: null, queued_input_count: 0, background_process_count: 0, block_reason: null },
  latest_input: null,
  latest_turn: null,
  created_at: '2026-12-28T11:00:00Z',
  revision: '1',
  accepts_input: true,
  input_block_reason: null,
  actions: { rename: { allowed: true, reason: null }, stop: { allowed: true, reason: null }, archive: { allowed: true, reason: null } },
  ...overrides,
});

async function mountView(override = () => null, initialProps = {}) {
  const calls = [];
  const navigations = [];
  const propsRef = ref({
    workspace: 'w1',
    canManageWorkspace: true,
    assistantAgentId: 'super-agent-1',
    ...initialProps,
  });

  globalThis.fetch = async (url, init = {}) => {
    const s = String(url);
    calls.push({ url: s, init });
    const custom = await override(s, init);
    if (custom) return custom;
    if (/\/projects\?/.test(s)) {
      return Response.json({ items: [sampleProject()], total: 1, page: 1, page_size: 100 });
    }
    if (/\/projects\/p1$/.test(s)) {
      return Response.json(sampleProject());
    }
    if (s.includes('/members?')) {
      return Response.json({ items: [{ id: 'u1', name: 'Alice', email: 'alice@example.test', role: 'owner', status: 'active', joined_at: '2026-12-01T00:00:00Z', version: 1 }], total: 1 });
    }
    if (s.endsWith('/plugin-accounts')) {
      return Response.json({
        items: [
          { id: 'acc-1', authorization_id: 'auth-1', plugin_id: 'plug-gh', plugin_version_id: 'pv-1', name: 'Engineering GitHub', version: 1, enabled: true, validated: true, tools: [], validated_at: '2026-12-01T00:00:00Z' },
          { id: 'conn-anon-only', plugin_id: 'plug-gh', plugin_version_id: 'pv-1', name: 'Anonymous Connection Without Auth', version: 1, enabled: true, validated: true, tools: [], validated_at: '2026-12-01T00:00:00Z' },
        ],
      });
    }
    if (s.includes('/plugins?')) {
      return Response.json({
        items: [
          { id: 'plug-gh', name: 'GitHub', description: 'GitHub MCP', endpoint: 'https://gh.example/mcp', auth_type: 'oauth', header_name: '', definition_version: 1, enabled: true, version: 1, version_id: 'pv-1', created_at: '2026-12-01T00:00:00Z', updated_at: '2026-12-01T00:00:00Z' },
          { id: 'plug-cli', name: 'CLI Tool', description: 'CLI only', endpoint: '', auth_type: 'none', header_name: '', cli: { commands: ['gh'], version: '1.0', auth: { type: 'token' }, skills: [] }, definition_version: 1, enabled: true, version: 1, version_id: 'pv-cli', created_at: '2026-12-01T00:00:00Z', updated_at: '2026-12-01T00:00:00Z' },
          { id: 'plug-extra', name: 'Slack Reader', description: 'MCP plugin', endpoint: 'https://slack.example/mcp', auth_type: 'bearer', header_name: '', definition_version: 1, enabled: true, version: 1, version_id: 'pv-extra', created_at: '2026-12-01T00:00:00Z', updated_at: '2026-12-01T00:00:00Z' },
        ],
        total: 3,
        page: 1,
        page_size: 20,
      });
    }
    if (s.includes('/agents?')) {
      return Response.json({
        items: [
          { id: 'super-agent-1', is_assistant: true, name: 'KIKO 助手', role: 'Super Agent', avatar: 'v3-001', instruction: '', model_profile_id: 'm1', model_name: 'M1', model_available: true, enabled: true, version: 1, config_version: 1, admission_epoch: 1, harness: 'pi', created_at: '2026-12-01T00:00:00Z', updated_at: '2026-12-01T00:00:00Z' },
          { id: 'emp-1', name: 'Support Specialist', role: 'Refunds', avatar: 'v3-001', instruction: '', model_profile_id: 'm1', model_name: 'M1', model_available: true, enabled: true, version: 1, config_version: 1, admission_epoch: 1, harness: 'pi', created_at: '2026-12-01T00:00:00Z', updated_at: '2026-12-01T00:00:00Z' },
          { id: 'emp-2', name: 'Finance Auditor', role: 'Reconciliation', avatar: 'v3-002', instruction: '', model_profile_id: 'm1', model_name: 'M1', model_available: true, enabled: true, version: 1, config_version: 1, admission_epoch: 1, harness: 'pi', created_at: '2026-12-01T00:00:00Z', updated_at: '2026-12-01T00:00:00Z' },
        ],
        total: 3,
        page: 1,
        page_size: 20,
      });
    }
    if (s.includes('/tasks?')) {
      return Response.json({ items: [sampleTask()], next_cursor: null });
    }
    return Response.json({ error: { code: 'not_found', message: 'not found' } }, { status: 404 });
  };

  const host = document.createElement('div');
  document.body.appendChild(host);
  const app = createApp({
    render: () =>
      h(NMessageProvider, null, {
        default: () =>
          h(NDialogProvider, null, {
            default: () =>
              h(PlatformProjectsView, {
                ...propsRef.value,
                onNavigate: (...args) => navigations.push(args),
              }),
          }),
      }),
  });
  app.mount(host);
  await wait(80);
  await wait(80);
  return {
    calls,
    navigations,
    host,
    propsRef,
    async cleanup() {
      app.unmount();
      host.remove();
      await wait(30);
    },
  };
}

test('PlatformProjectsView loads projects, creates a project with CSRF, and shows intersection status on Plugins tab', async () => {
  setLocale('zh-CN', { persist: false });
  const createdProjects = [];
  const m = await mountView((url, init) => {
    if (url.endsWith('/projects') && init.method === 'POST') {
      const body = JSON.parse(init.body);
      const created = sampleProject({ id: 'p2', name: body.name, description: body.description || '', version: 1, agents: [], plugins: [], agent_count: 0, plugin_count: 0, task_count: 0 });
      createdProjects.push({ body, csrf: init.headers?.get?.('X-CSRF-Protection') || init.headers?.['X-CSRF-Protection'] });
      return Response.json(created, { status: 201 });
    }
    if (url.endsWith('/projects/p2')) return Response.json(sampleProject({ id: 'p2', name: 'Billing Ops', version: 1 }));
    return null;
  });

  try {
    assert.match(m.host.textContent, /Customer Operations/);
    assert.match(m.host.textContent, /1 位员工/);
    assert.match(m.host.textContent, /2 个插件/);

    // Switch to Plugins & Auth tab to verify intersection effective_status and effective_tools
    const pluginsTab = [...m.host.querySelectorAll('.n-tabs-tab')].find(el => el.textContent.includes('插件与授权'));
    assert.ok(pluginsTab, 'Plugins & Auth tab must exist');
    pluginsTab.click();
    await wait(80);
    assert.match(m.host.textContent, /GitHub/);
    assert.match(m.host.textContent, /get_issue/);
    assert.match(m.host.textContent, /全部工具被权限策略过滤/);
    assert.doesNotMatch(m.host.textContent, /CLI Tool/, 'CLI plugins must not be listed as bound/eligible project plugins');
    assert.doesNotMatch(m.host.textContent, /Anonymous Connection Without Auth/, 'connections without authorization_id must not be offered');

    // Open Create Project modal and submit
    const createBtn = m.host.querySelector('[data-testid="create-project-btn"]');
    assert.ok(createBtn);
    createBtn.click();
    await wait(40);
    const nameInput = document.querySelector('[data-testid="create-project-name-input"] input');
    assert.ok(nameInput);
    nameInput.value = 'Billing Ops';
    nameInput.dispatchEvent(new win.Event('input', { bubbles: true }));
    await wait(20);
    const submitBtn = document.querySelector('[data-testid="submit-create-project-btn"]');
    assert.ok(submitBtn);
    submitBtn.click();
    await wait(80);

    assert.equal(createdProjects.length, 1);
    assert.equal(createdProjects[0].body.name, 'Billing Ops');
    assert.equal(createdProjects[0].csrf, '1');
  } finally {
    await m.cleanup();
  }
});

test('PlatformProjectsView handles CAS 409 conflict on permissions save and supports direct Project Task Card creation with Idempotency-Key', async () => {
  setLocale('zh-CN', { persist: false });
  let taskCreateCall = null;
  const m = await mountView(
    (url, init) => {
      if (url.endsWith('/projects/p1') && init.method === 'PATCH') {
        return Response.json(
          { error: { code: 'project_version_conflict', message: 'version mismatch' } },
          { status: 409 },
        );
      }
      if (url.endsWith('/projects/p1/tasks') && init.method === 'POST') {
        taskCreateCall = {
          body: JSON.parse(init.body),
          idempotencyKey: init.headers?.get?.('Idempotency-Key'),
          csrf: init.headers?.get?.('X-CSRF-Protection'),
        };
        return Response.json(sampleTask({ task_id: 't-new-1', title: taskCreateCall.body.title }), { status: 201 });
      }
      return null;
    },
    { initialTab: 'permissions' },
  );

  try {
    // Toggle a switch on permissions tab to mark dirty, then save -> expect 409 conflict banner
    const switches = [...m.host.querySelectorAll('.n-switch')];
    assert.ok(switches.length > 0);
    switches[0].click();
    await wait(30);
    const saveBtn = m.host.querySelector('[data-testid="save-project-permissions"]');
    assert.ok(saveBtn);
    saveBtn.click();
    await wait(80);
    assert.match(m.host.textContent, /版本冲突/);

    // Switch to Tasks tab (first discard dirty via cancel button)
    const cancelBtn = [...m.host.querySelectorAll('button')].find(b => b.textContent.trim() === '取消');
    cancelBtn?.click();
    await wait(30);

    const tasksTab = [...m.host.querySelectorAll('.n-tabs-tab')].find(el => el.textContent.includes('任务卡'));
    assert.ok(tasksTab);
    tasksTab.click();
    await wait(80);
    assert.match(m.host.textContent, /Audit Q4 Refunds/);
    assert.ok(m.calls.some(c => c.url.includes('/tasks?') && c.url.includes('project_id=p1') && c.url.includes('cards_only=true')));

    // Create a new Project Task Card
    const newTaskBtn = m.host.querySelector('[data-testid="new-project-task-btn"]');
    assert.ok(newTaskBtn);
    newTaskBtn.click();
    await wait(40);
    const titleInput = document.querySelector('.n-modal input[placeholder*="账单"]');
    const goalTextarea = document.querySelector('.n-modal textarea');
    assert.ok(titleInput && goalTextarea);
    titleInput.value = 'Check December Invoices';
    titleInput.dispatchEvent(new win.Event('input', { bubbles: true }));
    goalTextarea.value = 'Compare invoices against bank exports.';
    goalTextarea.dispatchEvent(new win.Event('input', { bubbles: true }));
    await wait(20);
    const submitTaskBtn = document.querySelector('[data-testid="submit-project-task-btn"]');
    assert.ok(submitTaskBtn);
    submitTaskBtn.click();
    await wait(80);

    assert.ok(taskCreateCall, 'POST /projects/p1/tasks must be called');
    assert.equal(taskCreateCall.body.title, 'Check December Invoices');
    assert.equal(taskCreateCall.body.agent_id, 'emp-1');
    assert.equal(taskCreateCall.csrf, '1');
    assert.ok(taskCreateCall.idempotencyKey && taskCreateCall.idempotencyKey.length > 0);
  } finally {
    await m.cleanup();
  }
});

test('PlatformProjectsView enforces read-only RBAC, cancels stale workspace responses, and renders cleanly in en-US and ar-SA', async () => {
  let resolveStaleW1;
  const m = await mountView(
    (url) => {
      if (url.includes('/workspaces/w1/projects?')) {
        return Response.json({ items: [sampleProject({ can_manage: false })], total: 1, page: 1, page_size: 100 });
      }
      if (url.includes('/workspaces/w1/projects/p1')) {
        return new Promise(resolve => {
          resolveStaleW1 = () => resolve(Response.json(sampleProject({ name: 'STALE_W1_PROJECT', can_manage: false })));
        });
      }
      if (url.includes('/workspaces/w2/projects?')) {
        return Response.json({ items: [sampleProject({ id: 'p-w2', workspace_id: 'w2', name: 'Workspace Two Project', can_manage: false })], total: 1, page: 1, page_size: 100 });
      }
      if (url.includes('/workspaces/w2/projects/p-w2')) {
        return Response.json(sampleProject({ id: 'p-w2', workspace_id: 'w2', name: 'Workspace Two Project', can_manage: false }));
      }
      return null;
    },
    { canManageWorkspace: false },
  );

  try {
    // Non-admin must not see Create Project button
    assert.equal(m.host.querySelector('[data-testid="create-project-btn"]'), null);

    // Switch workspace before stale w1 detail resolves
    m.propsRef.value = { ...m.propsRef.value, workspace: 'w2' };
    await wait(80);
    resolveStaleW1?.();
    await wait(60);

    assert.match(m.host.textContent, /Workspace Two Project/);
    assert.doesNotMatch(m.host.textContent, /STALE_W1_PROJECT/);
    assert.match(m.host.textContent, /只读查看/);

    // Verify en-US and ar-SA render cleanly without Han characters
    setLocale('en-US', { persist: false });
    await wait(30);
    assert.match(m.host.textContent, /Projects/);
    assert.match(m.host.textContent, /Read-only/);
    assert.equal(/[\u4e00-\u9fff]/.test(m.host.textContent), false);

    setLocale('ar-SA', { persist: false });
    await wait(30);
    assert.equal(document.documentElement.dir, 'rtl');
    assert.match(m.host.textContent, /المشاريع/);
    assert.equal(/[\u4e00-\u9fff]/.test(m.host.textContent), false);
  } finally {
    setLocale('zh-CN', { persist: false });
    await m.cleanup();
  }
});

test('PlatformProjectsView AI Employees tab excludes Super Agent and persists employee toggles via PUT /agents', async () => {
  setLocale('zh-CN', { persist: false });
  let savedAgentsCall = null;
  const m = await mountView(
    (url, init) => {
      if (url.endsWith('/projects/p1/agents') && init.method === 'PUT') {
        savedAgentsCall = {
          body: JSON.parse(init.body),
          csrf: init.headers?.get?.('X-CSRF-Protection'),
        };
        return Response.json(
          sampleProject({
            version: 3,
            agents: [{ ...sampleProject().agents[0], enabled: false }],
          }),
        );
      }
      return null;
    },
    { initialTab: 'employees' },
  );

  try {
    assert.match(m.host.textContent, /Support Specialist/);
    assert.doesNotMatch(m.host.textContent, /KIKO 助手/, 'Super Agent must not appear in project employee list');
    const toggle = m.host.querySelector('[data-agent-id="emp-1"] .n-switch');
    assert.ok(toggle);
    toggle.click();
    await wait(30);
    const saveBtn = m.host.querySelector('[data-testid="save-project-employees"]');
    assert.ok(saveBtn);
    saveBtn.click();
    await wait(80);

    assert.ok(savedAgentsCall);
    assert.equal(savedAgentsCall.csrf, '1');
    assert.equal(savedAgentsCall.body.version, 2);
    assert.deepEqual(savedAgentsCall.body.agents, [{ agent_id: 'emp-1', enabled: false }]);
  } finally {
    await m.cleanup();
  }
});
