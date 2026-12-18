import test from 'node:test';
import assert from 'node:assert/strict';
import fs from 'node:fs/promises';
import { Window } from 'happy-dom';
import { parse, compileScript } from '@vue/compiler-sfc';
import esbuild from 'esbuild';

const win = new Window({ url: 'http://127.0.0.1:5173/' });
for (const name of [
  'window', 'document', 'navigator', 'location', 'history', 'Event', 'File', 'FileReader',
  'HTMLElement', 'Element', 'SVGElement', 'ShadowRoot', 'Node', 'Text', 'Comment', 'Image',
  'InputEvent', 'MouseEvent', 'KeyboardEvent', 'HTMLInputElement', 'HTMLTextAreaElement',
  'Document', 'MutationObserver', 'ResizeObserver', 'getComputedStyle', 'requestAnimationFrame',
  'cancelAnimationFrame', 'localStorage', 'sessionStorage', 'matchMedia',
]) {
  if (name === 'window') globalThis.window = win;
  else if (win[name] !== undefined) {
    Object.defineProperty(globalThis, name, {
      configurable: true,
      writable: true,
      value: typeof win[name] === 'function' && ['getComputedStyle', 'requestAnimationFrame', 'cancelAnimationFrame', 'matchMedia'].includes(name)
        ? win[name].bind(win)
        : win[name],
    });
  }
}

const built = await esbuild.build({
  stdin: {
    contents: `
      export { default as PlatformAdminView } from './src/direction2/views/PlatformAdminView.vue';
      export { default as CommunityModal } from './src/direction2/components/CommunityModal.vue';
      export { default as AuthView } from './src/direction2/views/AuthView.vue';
      export * as community from './src/direction2/api/community';
      export { setLocale } from './src/direction2/i18n';
      export { createApp, h, nextTick } from 'vue';
      export { NMessageProvider, NDialogProvider } from 'naive-ui';
    `,
    resolveDir: process.cwd(),
    loader: 'ts',
  },
  bundle: true,
  write: false,
  format: 'esm',
  platform: 'node',
  define: { 'import.meta.env.VITE_PLATFORM_REAL': 'true', 'import.meta.env.DEV': 'false' },
  plugins: [{
    name: 'vue-test',
    setup(build) {
      build.onLoad({ filter: /\.vue$/ }, async ({ path }) => {
        const { descriptor } = parse(await fs.readFile(path, 'utf8'));
        return { contents: compileScript(descriptor, { id: path, inlineTemplate: true }).content, loader: 'ts' };
      });
    },
  }],
});

const { PlatformAdminView, CommunityModal, AuthView, community, setLocale, createApp, h, nextTick, NMessageProvider, NDialogProvider } =
  await import(`data:text/javascript;base64,${Buffer.from(built.outputFiles[0].text).toString('base64')}`);

const wait = async (ms = 40) => { await nextTick(); await new Promise(r => setTimeout(r, ms)); await nextTick(); };

test('PlatformAdminView community settings loads defaults, edits, uploads QR, saves with CAS, and updates public state', async () => {
  setLocale('zh-CN', { persist: false });
  community.resetCommunityInfoState();

  const requests = [];
  let savedConfig = {
    version: 0,
    source: 'default',
    enabled: true,
    groups: [
      { name: 'KikoTeam 官方用户群1', description: '用微信或企业微信扫码加入', qr_image: '/brand/community-group-qr.jpg', link_url: '' },
    ],
    contacts: [
      { kind: 'link', label: 'GitHub Issues', value: 'https://github.com/unrealm-ai/kikoteam/issues', description: '问题反馈', qr_image: '' },
    ],
  };

  globalThis.fetch = async (url, init = {}) => {
    const req = { url: String(url), method: init.method || 'GET', body: init.body ? JSON.parse(init.body) : undefined, headers: init.headers };
    requests.push(req);
    if (req.url.includes('/accounts?')) return Response.json({ items: [], total: 0 });
    if (req.url.endsWith('/platform/community-settings') && req.method === 'GET') {
      return Response.json(savedConfig);
    }
    if (req.url.endsWith('/platform/community-settings') && req.method === 'PATCH') {
      assert.equal(new Headers(req.headers).get('X-CSRF-Protection'), '1');
      if (req.body.expected_version !== savedConfig.version) {
        return Response.json({ error: { code: 'community_settings_version_conflict', message: '版本冲突' } }, { status: 409 });
      }
      savedConfig = {
        version: savedConfig.version + 1,
        source: 'database',
        enabled: req.body.enabled,
        groups: req.body.groups,
        contacts: req.body.contacts,
      };
      return Response.json(savedConfig);
    }
    throw new Error('unexpected request: ' + req.method + ' ' + req.url);
  };

  const host = document.createElement('div');
  document.body.appendChild(host);
  let adminVm;
  const app = createApp({
    render: () => h(NMessageProvider, null, {
      default: () => h(PlatformAdminView, { ref: vm => { adminVm = vm; } }),
    }),
  });
  app.mount(host);
  await wait();

  try {
    const navBtn = [...host.querySelectorAll('button')].find(b => b.textContent.trim() === '用户群与联系');
    assert.ok(navBtn, 'PlatformAdminView should render 用户群与联系 section button');
    navBtn.click();
    await wait();

    assert.ok(host.textContent.includes('当前使用内置默认配置'));
    const groupName = host.querySelector('#community-group-name-0');
    assert.equal(groupName.value, 'KikoTeam 官方用户群1');

    // Edit group name and add a contact channel.
    groupName.value = 'KikoTeam 客户交流群';
    groupName.dispatchEvent(new window.Event('input', { bubbles: true }));
    await wait();
    assert.equal(adminVm.hasUnsaved(), true);

    host.querySelector('[data-testid="community-add-contact"]').click();
    await wait();
    const labelInput = host.querySelector('#community-contact-label-1');
    const valInput = host.querySelector('#community-contact-value-1');
    labelInput.value = '官方客服微信';
    labelInput.dispatchEvent(new window.Event('input', { bubbles: true }));
    valInput.value = 'kiko_support';
    valInput.dispatchEvent(new window.Event('input', { bubbles: true }));
    await wait();

    // Save draft -> persists with expected_version 0 and refreshes public store immediately.
    const form = host.querySelector('.community-settings form');
    form.dispatchEvent(new window.Event('submit', { bubbles: true, cancelable: true }));
    await wait();

    const patches = requests.filter(r => r.method === 'PATCH');
    assert.equal(patches.length, 1);
    assert.equal(patches[0].body.expected_version, 0);
    assert.equal(patches[0].body.groups[0].name, 'KikoTeam 客户交流群');
    assert.equal(patches[0].body.contacts[1].value, 'kiko_support');
    assert.equal(adminVm.hasUnsaved(), false);
    assert.equal(community.hasCommunityInfo.value, true);
    assert.equal(community.communityInfo.value.groups[0].name, 'KikoTeam 客户交流群');
    assert.ok(host.textContent.includes('已使用自定义保存配置'));

    // Disable switch -> saves enabled=false and hides public community info without falling back.
    const switchEl = host.querySelector('[data-testid="community-enabled-switch"]');
    switchEl.click();
    await wait();
    form.dispatchEvent(new window.Event('submit', { bubbles: true, cancelable: true }));
    await wait();
    assert.equal(savedConfig.enabled, false);
    assert.equal(community.hasCommunityInfo.value, false);
  } finally {
    app.unmount();
    host.remove();
  }
});

test('AuthView shows community trigger when enabled, opens modal with QR and contacts, and hides when disabled', async () => {
  setLocale('en-US', { persist: false });
  community.resetCommunityInfoState();

  globalThis.fetch = async (url) => {
    const u = String(url);
    if (u.includes('/auth/options')) {
      return Response.json({
        password_login_enabled: true,
        password_registration_enabled: true,
        email_code_enabled: false,
        registration_verification_required: false,
        initial_admin_setup: false,
      });
    }
    if (u.endsWith('/api/v1/community')) {
      return Response.json({
        enabled: true,
        groups: [
          { name: 'Official Community', description: 'Scan to join', qr_image: '/brand/community-group-qr.jpg', link_url: 'https://example.com/group' },
        ],
        contacts: [
          { kind: 'email', label: 'Support', value: 'support@kikoteam.com', description: 'Mon-Fri', qr_image: '' },
        ],
      });
    }
    return Response.json({});
  };

  const host = document.createElement('div');
  document.body.appendChild(host);
  const app = createApp({
    render: () => h(NMessageProvider, null, {
      default: () => h(NDialogProvider, null, {
        default: () => h(AuthView, { onAuthenticated: () => {} }),
      }),
    }),
  });
  app.mount(host);
  await wait(60);

  try {
    const trigger = host.querySelector('[data-testid="auth-community-trigger"]');
    assert.ok(trigger, 'AuthView should render Community & Contact trigger when enabled');
    assert.equal(trigger.textContent.trim(), 'Community & Contact');
    trigger.click();
    await wait();

    const modal = document.body.querySelector('[data-testid="community-modal"]');
    assert.ok(modal, 'clicking trigger should open CommunityModal');
    assert.ok(modal.textContent.includes('Official Community'));
    assert.ok(modal.textContent.includes('support@kikoteam.com'));
    const img = modal.querySelector('img');
    assert.equal(img?.getAttribute('src'), '/brand/community-group-qr.jpg');
    const mailto = modal.querySelector('a[href="mailto:support@kikoteam.com"]');
    assert.ok(mailto);
  } finally {
    app.unmount();
    host.remove();
  }

  // Now verify disabled state hides the trigger.
  community.resetCommunityInfoState();
  globalThis.fetch = async (url) => {
    const u = String(url);
    if (u.includes('/auth/options')) {
      return Response.json({
        password_login_enabled: true,
        password_registration_enabled: true,
        email_code_enabled: false,
        registration_verification_required: false,
        initial_admin_setup: false,
      });
    }
    if (u.endsWith('/api/v1/community')) {
      return Response.json({ enabled: false, groups: [], contacts: [] });
    }
    return Response.json({});
  };

  const host2 = document.createElement('div');
  document.body.appendChild(host2);
  const app2 = createApp({
    render: () => h(NMessageProvider, null, {
      default: () => h(NDialogProvider, null, {
        default: () => h(AuthView, { onAuthenticated: () => {} }),
      }),
    }),
  });
  app2.mount(host2);
  await wait(60);
  try {
    assert.equal(host2.querySelector('[data-testid="auth-community-trigger"]'), null);
  } finally {
    app2.unmount();
    host2.remove();
    setLocale('zh-CN', { persist: false });
  }
});

test('CommunityModal drops unsafe javascript/svg QR and link URLs', async () => {
  setLocale('zh-CN', { persist: false });
  const host = document.createElement('div');
  document.body.appendChild(host);
  const app = createApp({
    render: () => h(CommunityModal, {
      show: true,
      info: {
        enabled: true,
        groups: [
          { name: 'Unsafe', description: '', qr_image: 'data:image/svg+xml;base64,PHN2Zy8+', link_url: 'javascript:alert(1)' },
          { name: 'Safe Group', description: 'ok', qr_image: '/brand/community-group-qr.jpg', link_url: '' },
        ],
        contacts: [],
      },
    }),
  });
  app.mount(host);
  await wait();
  try {
    const modal = document.body.querySelector('[data-testid="community-modal"]');
    assert.ok(modal);
    assert.equal(modal.textContent.includes('Unsafe'), false);
    assert.equal(modal.textContent.includes('Safe Group'), true);
  } finally {
    app.unmount();
    host.remove();
  }
});
