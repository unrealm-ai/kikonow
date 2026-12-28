import test from 'node:test';
import assert from 'node:assert/strict';
import fs from 'node:fs/promises';
import { Window } from 'happy-dom';
import { parse, compileScript } from '@vue/compiler-sfc';
import esbuild from 'esbuild';

const win = new Window({ url: 'http://127.0.0.1:5173/' });
for (const key of [
  'window', 'document', 'navigator', 'HTMLElement', 'Element', 'SVGElement', 'Node', 'Text', 'Comment',
  'Image', 'InputEvent', 'MouseEvent', 'KeyboardEvent', 'HTMLInputElement', 'Document',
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
      export { default as PlatformChannelsView } from './src/direction2/views/PlatformChannelsView.vue';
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

const { PlatformChannelsView, setLocale, createApp, h, nextTick, ref, NMessageProvider, NDialogProvider } =
  await import(`data:text/javascript;base64,${Buffer.from(built.outputFiles[0].text).toString('base64')}`);

const wait = async (ms = 60) => {
  await new Promise(r => setTimeout(r, ms));
  await nextTick();
};

async function mountChannels(override, initialWorkspace = 'w1') {
  const calls = [];
  const navigations = [];
  const activated = [];
  const workspaceRef = ref(initialWorkspace);

  globalThis.fetch = async (url, init = {}) => {
    const s = String(url);
    calls.push({ url: s, init });
    const res = await override(s, init);
    if (res) return res;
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
              h(PlatformChannelsView, {
                workspace: workspaceRef.value,
                onNavigate: (...args) => navigations.push(args),
                onSuperAgentActivated: (id) => activated.push(id),
              }),
          }),
      }),
  });
  app.mount(host);
  await wait(80);
  return {
    calls,
    navigations,
    activated,
    workspaceRef,
    host,
    async cleanup() {
      app.unmount();
      host.remove();
      await wait(30);
    },
  };
}

test('PlatformChannelsView activates missing Super Agent, displays Web + IM cards, and tests & saves Feishu credentials', async () => {
  setLocale('zh-CN', { persist: false });
  let ensured = false;
  let savedPayload = null;
  let testedPayload = null;

  const m = await mountChannels((url, init) => {
    if (url.endsWith('/workspaces/w1/channels')) {
      return Response.json({
        super_agent: ensured
          ? { agent_id: 'sa-1', name: 'KIKO 助手', avatar: 'v3-001', ready: true }
          : { ready: false },
        can_manage: true,
        channels: [
          { provider: 'feishu', enabled: false, configured: false, connected: false },
          { provider: 'dingtalk', enabled: true, configured: true, connected: true, applied_status: 'connected', app_id: 'ding-123' },
          { provider: 'wecom', enabled: true, configured: true, connected: false, applied_status: 'error', applied_error: 'wecom_auth_failed' },
        ],
        legacy_agent_binding_count: 2,
      });
    }
    if (url.endsWith('/workspaces/w1/super-agent/ensure') && init.method === 'POST') {
      ensured = true;
      return Response.json({ agent_id: 'sa-1', name: 'KIKO 助手', created: true });
    }
    if (url.includes('/workspaces/w1/channels/feishu?include_rebind_impact=true')) {
      return Response.json({ error: { code: 'channel_not_configured', message: 'not configured' } }, { status: 404 });
    }
    if (url.endsWith('/workspaces/w1/channels/feishu/test-connection') && init.method === 'POST') {
      testedPayload = JSON.parse(init.body);
      return Response.json({ credential_status: 'verified', receipt: 'rcpt-feishu-1', tested_at: '2026-12-28T12:00:00Z' });
    }
    if (url.endsWith('/workspaces/w1/channels/feishu') && init.method === 'PUT') {
      savedPayload = {
        body: JSON.parse(init.body),
        csrf: init.headers?.get?.('X-CSRF-Protection'),
      };
      return Response.json({
        id: 'b1',
        agent_id: 'sa-1',
        provider: 'feishu',
        app_id: savedPayload.body.app_id,
        external_tenant_id: 't1',
        enabled: savedPayload.body.enabled,
        has_secret: true,
        connection_generation: 1,
        rules_version: 1,
        config_revision: 1,
        applied: { connection_generation: 1, rules_version: 1, config_revision: 1, status: 'connected' },
      });
    }
    return null;
  });

  try {
    // Legacy notice and built-in Web channel present
    assert.ok(m.host.querySelector('[data-testid="legacy-bindings-notice"]'));
    assert.ok(m.host.querySelector('[data-channel-provider="web"]'));
    assert.match(m.host.textContent, /内置已连接/);
    assert.match(m.host.textContent, /ding-123/);
    assert.match(m.host.textContent, /wecom_auth_failed/);

    // Activate Super Agent
    const activateBtn = m.host.querySelector('[data-testid="activate-super-agent-btn"]');
    assert.ok(activateBtn);
    activateBtn.click();
    await wait(80);
    assert.deepEqual(m.activated, ['sa-1']);
    assert.match(m.host.textContent, /已就绪/);

    // Open Feishu config panel
    const cfgBtn = m.host.querySelector('[data-testid="configure-channel-feishu"]');
    assert.ok(cfgBtn);
    cfgBtn.click();
    await wait(80);
    assert.ok(m.host.querySelector('[data-testid="channel-config-panel"]'));

    const idInput = m.host.querySelector('[data-testid="channel-app-id-input"] input');
    const secretInput = m.host.querySelector('[data-testid="channel-app-secret-input"] input');
    assert.ok(idInput && secretInput);
    idInput.value = 'cli_feishu_app';
    idInput.dispatchEvent(new win.Event('input', { bubbles: true }));
    secretInput.value = 'super-secret-value';
    secretInput.dispatchEvent(new win.Event('input', { bubbles: true }));
    await wait(20);

    // Test connection
    const testBtn = m.host.querySelector('[data-testid="channel-test-btn"]');
    assert.ok(testBtn);
    testBtn.click();
    await wait(80);
    assert.equal(testedPayload.app_id, 'cli_feishu_app');
    assert.match(m.host.textContent, /凭据验证通过/);

    // Save channel config with receipt
    const saveBtn = m.host.querySelector('[data-testid="channel-save-btn"]');
    assert.ok(saveBtn);
    saveBtn.click();
    await wait(80);
    assert.ok(savedPayload);
    assert.equal(savedPayload.body.app_id, 'cli_feishu_app');
    assert.equal(savedPayload.body.test_receipt, 'rcpt-feishu-1');
    assert.equal(savedPayload.body.version, 0);
    assert.equal(savedPayload.csrf, '1');
  } finally {
    await m.cleanup();
  }
});

test('PlatformChannelsView enforces read-only access and discards stale responses on workspace switch', async () => {
  setLocale('en-US', { persist: false });
  let resolveStale;
  const m = await mountChannels((url) => {
    if (url.endsWith('/workspaces/w1/channels')) {
      return new Promise(resolve => {
        resolveStale = () =>
          resolve(
            Response.json({
              super_agent: { agent_id: 'sa-stale', name: 'STALE_ASSISTANT', ready: true },
              can_manage: true,
              channels: [],
              legacy_agent_binding_count: 0,
            }),
          );
      });
    }
    if (url.endsWith('/workspaces/w2/channels')) {
      return Response.json({
        super_agent: { agent_id: 'sa-w2', name: 'Workspace Two Assistant', ready: true, pending: false },
        can_manage: false,
        channels: [{ provider: 'feishu', enabled: true, configured: true, connected: true, applied_status: 'connected' }],
        legacy_agent_binding_count: 0,
      });
    }
    return null;
  });

  try {
    m.workspaceRef.value = 'w2';
    await wait(80);
    resolveStale?.();
    await wait(60);

    assert.match(m.host.textContent, /Workspace Two Assistant/);
    assert.doesNotMatch(m.host.textContent, /STALE_ASSISTANT/);
    assert.match(m.host.textContent, /Read-only access/);
    assert.equal(m.host.querySelector('[data-testid="configure-channel-feishu"]'), null);
    assert.equal(/[\u4e00-\u9fff]/.test(m.host.textContent), false);
  } finally {
    setLocale('zh-CN', { persist: false });
    await m.cleanup();
  }
});
