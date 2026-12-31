import test from 'node:test';
import assert from 'node:assert/strict';
import fs from 'node:fs/promises';
import path from 'node:path';
import { fileURLToPath } from 'node:url';
import { Window } from 'happy-dom';
import { parse, compileScript } from '@vue/compiler-sfc';
import esbuild from 'esbuild';

const __dirname = path.dirname(fileURLToPath(import.meta.url));
const webRoot = path.resolve(__dirname, '..');

const win = new Window({ url: 'http://127.0.0.1:5173/' });
for (const name of [
  'Event', 'EventTarget', 'PointerEvent', 'location', 'history', 'window', 'document', 'navigator',
  'localStorage', 'HTMLElement', 'Element', 'SVGElement', 'ShadowRoot', 'Node', 'Text', 'Comment',
  'Image', 'InputEvent', 'MouseEvent', 'KeyboardEvent', 'HTMLInputElement', 'HTMLSelectElement',
  'Document', 'MutationObserver', 'ResizeObserver', 'getComputedStyle',
  'requestAnimationFrame', 'cancelAnimationFrame',
]) {
  if (name === 'window') {
    globalThis.window = win;
  } else if (win[name] !== undefined) {
    Object.defineProperty(globalThis, name, {
      configurable: true,
      writable: true,
      value:
        typeof win[name] === 'function' &&
        ['getComputedStyle', 'requestAnimationFrame', 'cancelAnimationFrame'].includes(name)
          ? win[name].bind(win)
          : win[name],
    });
  }
}

const built = await esbuild.build({
  stdin: {
    contents: `
      export { default as PlatformAdminView } from './src/direction2/views/PlatformAdminView.vue';
      export { setLocale, t } from './src/direction2/i18n/index.ts';
      export { createApp, h, nextTick } from 'vue';
      export { NMessageProvider } from 'naive-ui';
    `,
    resolveDir: webRoot,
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
        build.onLoad({ filter: /\.vue$/ }, async ({ path: filePath }) => {
          const { descriptor } = parse(await fs.readFile(filePath, 'utf8'));
          return {
            contents: compileScript(descriptor, { id: filePath, inlineTemplate: true }).content,
            loader: 'ts',
          };
        });
      },
    },
  ],
});

const { PlatformAdminView, setLocale, t, createApp, h, nextTick, NMessageProvider } = await import(
  `data:text/javascript;base64,${Buffer.from(built.outputFiles[0].text, 'utf8').toString('base64')}`
);

const wait = async () => {
  await nextTick();
  await new Promise(r => setTimeout(r, 40));
  await nextTick();
};

const userId = '11111111-1111-4111-8111-111111111111';
const convId = '22222222-2222-4222-8222-222222222222';
const chatSessionId = '33333333-3333-4333-8333-333333333333';
const taskSessionId = '44444444-4444-4444-8444-444444444444';
const turn1Id = '55555555-5555-4555-8555-555555555555';
const turn2Id = '66666666-6666-4666-8666-666666666666';

const chatSummary = {
  id: chatSessionId,
  workspace_id: '77777777-7777-4777-8777-777777777777',
  workspace_name: 'QA Workspace',
  agent_id: '88888888-8888-4888-8888-888888888888',
  agent_name: 'Support Assistant',
  conversation_id: convId,
  task_id: null,
  task_space_id: null,
  mode: 'chat',
  source: 'web',
  title: 'Billing issue check',
  lifecycle: 'active',
  account_id: userId,
  account_name: 'Alice Tester',
  account_contact: 'alice@example.test',
  harness: 'pi',
  model_name: 'Official Pro',
  turn_count: 1,
  input_count: 1,
  latest_turn_status: 'completed',
  has_error: false,
  preview_input: 'Why did my invoice fail?',
  preview_reply: 'Your tax ID field was empty.',
  created_at: '2026-12-29T10:00:00Z',
  last_activity_at: '2026-12-29T10:01:00Z',
};

const taskSummary = {
  ...chatSummary,
  id: taskSessionId,
  task_id: '99999999-9999-4999-8999-999999999999',
  mode: 'task',
  title: 'Invoice diagnostic task',
  latest_turn_status: 'failed',
  has_error: true,
  preview_input: 'Run invoice diagnostic',
  preview_reply: '',
  last_activity_at: '2026-12-29T10:02:00Z',
};

async function mountAdmin(handler) {
  const requests = [];
  const errors = [];
  globalThis.fetch = async (url, init = {}) => {
    const req = { url: String(url), method: init.method || 'GET' };
    requests.push(req);
    return handler(req);
  };
  const host = document.createElement('div');
  document.body.appendChild(host);
  const app = createApp({
    render: () => h(NMessageProvider, null, { default: () => h(PlatformAdminView) }),
  });
  app.config.errorHandler = e => errors.push(String(e));
  app.mount(host);
  await wait();
  return {
    host,
    requests,
    errors,
    button(label) {
      const btn = [...document.querySelectorAll('button')].find(el => el.textContent.trim() === label);
      assert.ok(btn, `button not found: ${label}`);
      return btn;
    },
    async close() {
      app.unmount();
      host.remove();
      await wait();
    },
  };
}

function accountPage(name, total = 1) {
  const account = { id: userId, name, email: 'user@example.test', is_platform_admin: false, platform_admin_version: 1, credit_balance: '0' };
  return Response.json({ items: [account], total });
}

test('user management paginates and retries the submitted search while the next query is being edited', async () => {
  setLocale('zh-CN');
  const queries = [];
  let fail = true;
  const m = await mountAdmin(({ url }) => {
    const params = new URL(url, window.location.origin).searchParams;
    queries.push([params.get('q'), params.get('page')]);
    if (params.get('page') === '2') {
      if (fail) return Response.json({ error: { message: 'Page unavailable' } }, { status: 503 });
      return accountPage('Team 21', 21);
    }
    return accountPage('Team 1', 21);
  });
  try {
    const input = m.host.querySelector('.accounts-toolbar input');
    function type(value) {
      input.value = value;
      input.dispatchEvent(new window.Event('input', { bubbles: true }));
    }
    type('Team');
    m.button(t('common.action.search')).click();
    await wait();
    assert.equal(m.host.querySelector('.account-row strong').textContent, 'Team 1');
    type('Other');
    await wait();
    [...m.host.querySelectorAll('.accounts-pagination .n-pagination-item')].find(el => el.textContent.trim() === '2').click();
    await wait();
    assert.match(m.host.textContent, /Page unavailable/);
    assert.ok(!m.host.querySelector('.account-row'), 'page one actions must not appear under page two');
    assert.deepEqual(queries.at(-1), ['Team', '2']);

    fail = false;
    type('Next');
    m.button(t('settings.admin.reloadUsers')).click();
    await wait();
    assert.deepEqual(queries.at(-1), ['Team', '2']);
    assert.equal(input.value, 'Next');
    assert.equal(m.host.querySelector('.account-row strong').textContent, 'Team 21');
    input.dispatchEvent(new window.KeyboardEvent('keyup', { key: 'Enter', bubbles: true }));
    await wait();
    assert.deepEqual(queries.at(-1), ['Next', '1']);
    assert.deepEqual(m.errors, []);
  } finally { await m.close(); }
});

test('clearing a user management search ignores a late result from the previous query', async () => {
  setLocale('zh-CN');
  const pending = Promise.withResolvers();
  const queries = [];
  const m = await mountAdmin(({ url }) => {
    const params = new URL(url, window.location.origin).searchParams;
    queries.push([params.get('q'), params.get('page')]);
    return params.get('q') ? pending.promise : accountPage('All users');
  });
  try {
    const input = m.host.querySelector('.accounts-toolbar input');
    input.focus();
    input.value = 'Previous';
    input.dispatchEvent(new window.Event('input', { bubbles: true }));
    m.button(t('common.action.search')).click();
    await wait();
    m.host.querySelector('.accounts-toolbar [data-clear]').click();
    await wait();
    pending.resolve(accountPage('Previous query'));
    await wait();
    assert.deepEqual(queries, [['', '1'], ['Previous', '1'], ['', '1']]);
    assert.equal(input.value, '');
    assert.equal(m.host.querySelector('.account-row strong').textContent, 'All users');
    assert.deepEqual(m.errors, []);
  } finally { await m.close(); }
});

test('admin jumps from user row to Session Inspector, inspects messages & tools, and switches sibling task session', async () => {
  setLocale('zh-CN');
  const m = await mountAdmin(req => {
    if (req.url.includes('/accounts?')) {
      return Response.json({
        items: [
          {
            id: userId,
            name: 'Alice Tester',
            email: 'alice@example.test',
            is_platform_admin: false,
            platform_admin_version: 1,
            credit_balance: '850.000000',
          },
        ],
        total: 1,
      });
    }
    if (req.url.startsWith('/api/v1/platform/sessions?')) {
      return Response.json({ items: [chatSummary, taskSummary], next_cursor: null });
    }
    if (req.url === `/api/v1/platform/sessions/${chatSessionId}`) {
      return Response.json({
        session: chatSummary,
        related_sessions: [
          {
            id: chatSessionId,
            mode: 'chat',
            task_id: null,
            title: chatSummary.title,
            lifecycle: 'active',
            turn_count: 1,
            latest_turn_status: 'completed',
            has_error: false,
            created_at: chatSummary.created_at,
            last_activity_at: chatSummary.last_activity_at,
          },
          {
            id: taskSessionId,
            mode: 'task',
            task_id: taskSummary.task_id,
            title: taskSummary.title,
            lifecycle: 'active',
            turn_count: 1,
            latest_turn_status: 'failed',
            has_error: true,
            created_at: taskSummary.created_at,
            last_activity_at: taskSummary.last_activity_at,
          },
        ],
        turns: [
          {
            id: turn1Id,
            input_id: 'aaaaaaaa-aaaa-4aaa-8aaa-aaaaaaaaaaaa',
            turn_no: '1',
            status: 'completed',
            result_summary: 'Your tax ID field was empty.',
            error: null,
            has_unknown_tool_results: false,
            started_at: '2026-12-29T10:00:00Z',
            finished_at: '2026-12-29T10:01:00Z',
          },
        ],
      });
    }
    if (req.url.startsWith(`/api/v1/platform/sessions/${chatSessionId}/events`)) {
      return Response.json({
        items: [
          {
            type: 'user.message',
            seq: '1',
            session_id: chatSessionId,
            message_id: 'aaaaaaaa-aaaa-4aaa-8aaa-aaaaaaaaaaaa',
            source_kind: 'user',
            content: [{ type: 'text', text: 'Why did my invoice fail?' }],
            occurred_at: '2026-12-29T10:00:00Z',
          },
          {
            type: 'agent.tool_result',
            seq: '2',
            session_id: chatSessionId,
            turn_id: turn1Id,
            tool_use_id: 'bbbbbbbb-bbbb-4bbb-8bbb-bbbbbbbbbbbb',
            name: 'lookup_invoice',
            status: 'completed',
            input: { invoice_id: 'INV-42' },
            output: { tax_id: '' },
            input_state: 'available',
            output_state: 'available',
            occurred_at: '2026-12-29T10:00:30Z',
          },
          {
            type: 'agent.message',
            seq: '3',
            session_id: chatSessionId,
            turn_id: turn1Id,
            message_id: 'cccccccc-cccc-4ccc-8ccc-cccccccccccc',
            status: 'completed',
            content: [{ type: 'text', text: 'Your tax ID field was empty.' }],
            occurred_at: '2026-12-29T10:01:00Z',
          },
        ],
        next_cursor: null,
      });
    }
    if (req.url === `/api/v1/platform/sessions/${taskSessionId}`) {
      return Response.json({
        session: taskSummary,
        related_sessions: [
          {
            id: chatSessionId,
            mode: 'chat',
            task_id: null,
            title: chatSummary.title,
            lifecycle: 'active',
            turn_count: 1,
            latest_turn_status: 'completed',
            has_error: false,
            created_at: chatSummary.created_at,
            last_activity_at: chatSummary.last_activity_at,
          },
          {
            id: taskSessionId,
            mode: 'task',
            task_id: taskSummary.task_id,
            title: taskSummary.title,
            lifecycle: 'active',
            turn_count: 1,
            latest_turn_status: 'failed',
            has_error: true,
            created_at: taskSummary.created_at,
            last_activity_at: taskSummary.last_activity_at,
          },
        ],
        turns: [
          {
            id: turn2Id,
            input_id: 'dddddddd-dddd-4ddd-8ddd-dddddddddddd',
            turn_no: '1',
            status: 'failed',
            result_summary: null,
            error: { code: 'upstream_timeout', message: 'Upstream timed out' },
            has_unknown_tool_results: false,
            started_at: '2026-12-29T10:01:10Z',
            finished_at: '2026-12-29T10:02:00Z',
          },
        ],
      });
    }
    if (req.url.startsWith(`/api/v1/platform/sessions/${taskSessionId}/events`)) {
      return Response.json({
        items: [
          {
            type: 'user.message',
            seq: '1',
            session_id: taskSessionId,
            message_id: 'dddddddd-dddd-4ddd-8ddd-dddddddddddd',
            source_kind: 'user',
            content: [{ type: 'text', text: 'Run invoice diagnostic' }],
            occurred_at: '2026-12-29T10:01:10Z',
          },
        ],
        next_cursor: null,
      });
    }
    return Response.json({ error: { code: 'not_found', message: req.url } }, { status: 404 });
  });

  try {
    // Click "查看会话" on Alice Tester's row.
    m.button(t('settings.admin.viewSessions')).click();
    await wait();

    assert.ok(
      m.requests.some(r => r.url.includes(`/api/v1/platform/sessions?`) && r.url.includes(`account_id=${userId}`)),
      `expected account_id-filtered session request, got ${JSON.stringify(m.requests)}`,
    );
    assert.ok(m.host.textContent.includes('Why did my invoice fail?'));
    assert.ok(m.host.textContent.includes('Your tax ID field was empty.'));
    assert.ok(m.host.textContent.includes('Alice Tester'));

    // Open session detail drawer.
    m.button(t('settings.sessions.actionInspect')).click();
    await wait();

    assert.ok(document.body.textContent.includes('Why did my invoice fail?'));
    assert.ok(document.body.textContent.includes('Your tax ID field was empty.'));
    assert.ok(document.body.textContent.includes('lookup_invoice'));

    // Switch to sibling task session inside the same conversation drawer.
    const siblingBtn = [...document.querySelectorAll('button')].find(el =>
      el.textContent.includes('Invoice diagnostic task'),
    );
    assert.ok(siblingBtn, 'expected sibling task session button in drawer');
    siblingBtn.click();
    await wait();

    assert.ok(document.body.textContent.includes('Run invoice diagnostic'));
    assert.ok(document.body.textContent.includes('upstream_timeout'));

    // Clear user filter chip and verify unfiltered reload.
    m.button(t('settings.sessions.clearAccountFilter')).click();
    await wait();
    const lastListReq = [...m.requests].reverse().find(r => r.url.startsWith('/api/v1/platform/sessions?'));
    assert.ok(lastListReq && !lastListReq.url.includes('account_id='), `expected unfiltered reload, got ${lastListReq?.url}`);

    // Verify reactive switch to English.
    setLocale('en-US');
    await wait();
    assert.ok(m.host.textContent.includes('Session Inspector'));
    assert.deepEqual(m.errors, []);
  } finally {
    setLocale('zh-CN');
    await m.close();
  }
});

test('session inspector paginates the applied filters while the next search is being edited', async () => {
  setLocale('zh-CN');
  const searches = [];
  const m = await mountAdmin(req => {
    if (req.url.includes('/accounts?')) return Response.json({ items: [], total: 0 });
    if (req.url.startsWith('/api/v1/platform/sessions?')) {
      const params = new URL(req.url, window.location.origin).searchParams;
      searches.push(Object.fromEntries(params));
      if (params.has('cursor')) {
        if (params.get('q') !== 'invoice' || params.has('from')) {
          return Response.json({ error: { code: 'invalid_cursor', message: '分页游标无效' } }, { status: 400 });
        }
        return Response.json({ items: [taskSummary], next_cursor: null });
      }
      return params.get('q') === 'diagnostic'
        ? Response.json({ items: [taskSummary], next_cursor: null })
        : Response.json({ items: [chatSummary], next_cursor: 'page-2' });
    }
    return Response.json({ items: [], next_cursor: null });
  });

  try {
    m.button(t('settings.admin.navSessions')).click();
    await wait();
    const search = m.host.querySelector('.inspector-search-row input');
    const from = m.host.querySelector('.inspector-filters-row input[type="date"]');
    function typeQuery(value) {
      search.value = value;
      search.dispatchEvent(new window.Event('input', { bubbles: true }));
    }
    typeQuery('invoice');
    m.button(t('settings.sessions.filterApply')).click();
    await wait();

    typeQuery('diagnostic');
    from.value = '2026-12-28';
    from.dispatchEvent(new window.Event('input', { bubbles: true }));
    await wait();

    m.button(t('settings.shared.loadMore')).click();
    await wait();
    assert.deepEqual(searches[2], { limit: '20', q: 'invoice', cursor: 'page-2' });
    assert.ok(m.host.textContent.includes(chatSummary.title));
    assert.ok(m.host.textContent.includes(taskSummary.title));
    assert.equal(search.value, 'diagnostic');

    m.button(t('settings.sessions.filterApply')).click();
    await wait();
    assert.deepEqual(searches[3], { limit: '20', q: 'diagnostic', from: new Date('2026-12-28T00:00:00').toISOString() });
    assert.ok(!m.host.textContent.includes(chatSummary.title));
    assert.ok(m.host.textContent.includes(taskSummary.title));
    assert.deepEqual(m.errors, []);
  } finally {
    await m.close();
  }
});

test('session inspector reports duplicate cursor protocol error instead of looping', async () => {
  setLocale('zh-CN');
  const m = await mountAdmin(req => {
    if (req.url.includes('/accounts?')) return Response.json({ items: [], total: 0 });
    if (req.url.startsWith('/api/v1/platform/sessions?')) {
      return Response.json({ items: [chatSummary], next_cursor: 'stuck-cursor-1' });
    }
    return Response.json({ items: [], next_cursor: null });
  });

  try {
    m.button(t('settings.admin.navSessions')).click();
    await wait();
    m.button(t('settings.shared.loadMore')).click();
    await wait();
    assert.ok(m.host.textContent.includes(t('settings.sessions.cursorStuck')));
    assert.deepEqual(m.errors, []);
  } finally {
    await m.close();
  }
});
