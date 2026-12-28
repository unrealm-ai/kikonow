import test from 'node:test';
import assert from 'node:assert/strict';
import fs from 'node:fs/promises';
import { Window } from 'happy-dom';
import { parse, compileScript } from '@vue/compiler-sfc';
import esbuild from 'esbuild';

const window = new Window({ url: 'http://127.0.0.1:5173/login' });
for (const name of [
  'window', 'document', 'navigator', 'location', 'history', 'sessionStorage',
  'HTMLElement', 'Element', 'SVGElement', 'ShadowRoot', 'Node', 'Text', 'Comment',
  'Image', 'InputEvent', 'MouseEvent', 'KeyboardEvent', 'MessageEvent',
  'HTMLInputElement', 'Document', 'MutationObserver', 'ResizeObserver',
  'getComputedStyle', 'requestAnimationFrame', 'cancelAnimationFrame',
]) {
  if (name === 'window') globalThis.window = window;
  else if (window[name] !== undefined) {
    Object.defineProperty(globalThis, name, {
      configurable: true,
      writable: true,
      value: typeof window[name] === 'function' && ['getComputedStyle', 'requestAnimationFrame', 'cancelAnimationFrame'].includes(name)
        ? window[name].bind(window)
        : window[name],
    });
  }
}

const built = await esbuild.build({
  stdin: {
    contents: `
      export { default as PlatformAdminView } from './src/direction2/views/PlatformAdminView.vue';
      export { default as AuthView } from './src/direction2/views/AuthView.vue';
      export { default as AccountSecurityModal } from './src/direction2/components/AccountSecurityModal.vue';
      export { createApp, h, nextTick } from 'vue';
      export { NMessageProvider } from 'naive-ui';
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
  plugins: [{
    name: 'vue-test',
    setup(build) {
      build.onLoad({ filter: /\.vue$/ }, async ({ path }) => {
        const { descriptor } = parse(await fs.readFile(path, 'utf8'));
        return {
          contents: compileScript(descriptor, { id: path, inlineTemplate: true }).content,
          loader: 'ts',
        };
      });
    },
  }],
});

const { PlatformAdminView, AuthView, AccountSecurityModal, createApp, h, nextTick, NMessageProvider } =
  await import(`data:text/javascript;base64,${Buffer.from(built.outputFiles[0].text).toString('base64')}`);

const wait = async (ms = 40) => {
  await nextTick();
  await new Promise(resolve => setTimeout(resolve, ms));
  await nextTick();
};

const defaultSitePayload = {
  wechat_group_qr: '',
  contact_emails: [],
  contact_phone: '',
  icp_filing: '',
  public_security_filing: '',
  company_name: '',
  company_website: '',
  legal: {
    enabled: false,
    require_consent_on_register: false,
    documents: [],
  },
};

test('PlatformWechatLoginSettings loads callback domain, validates AppID/AppSecret rules, and saves', async () => {
  const requests = [];
  let wechatCfg = {
    provider: 'wechat',
    purpose: 'auth',
    version: 0,
    enabled: false,
    client_id: '',
    has_client_secret: false,
    source: 'unset',
    redirect_uri: 'https://kiko.example.test/api/v1/auth/callbacks/wechat',
    callback_domain: 'kiko.example.test',
  };

  globalThis.fetch = async (url, init = {}) => {
    const req = { url, method: init.method || 'GET', body: init.body ? JSON.parse(init.body) : undefined };
    requests.push(req);
    if (url.includes('/accounts?')) return Response.json({ items: [], total: 0 });
    if (url.endsWith('/credit-settings')) return Response.json({ signup_bonus: '0', version: 1 });
    if (url.endsWith('/referral-settings')) return Response.json({ enabled: false, version: 0 });
    if (url.endsWith('/mail-settings')) {
      return Response.json({ version: 0, source: 'unset', enabled: false, registration_verification_required: false, address: '', host: '', username: '', from: '', implicit_tls: true, password_configured: false });
    }
    if (url.endsWith('/sms-settings')) {
      return Response.json({ version: 0, source: 'unset', enabled: false, provider: '', sign_name: '', template_code: '', region: '', sdk_app_id: '', access_key_id: '', template_include_ttl: false, secret_configured: false });
    }
    if (url.endsWith('/oauth-apps/google')) {
      return Response.json({
        provider: 'google',
        purpose: 'auth',
        version: 0,
        enabled: false,
        client_id: '',
        has_client_secret: false,
        source: 'unset',
        redirect_uri: 'https://kiko.example.test/api/v1/auth/callbacks/google',
      });
    }
    if (url.endsWith('/oauth-apps/github-auth')) {
      return Response.json({
        provider: 'github',
        purpose: 'auth',
        version: 0,
        enabled: false,
        client_id: '',
        has_client_secret: false,
        source: 'unset',
        redirect_uri: 'https://kiko.example.test/api/v1/auth/callbacks/github',
      });
    }
    if (url.endsWith('/oauth-apps/wechat')) {
      if (req.method === 'PATCH') {
        wechatCfg = {
          ...wechatCfg,
          version: wechatCfg.version + 1,
          enabled: req.body.enabled,
          client_id: req.body.client_id ?? wechatCfg.client_id,
          has_client_secret: req.body.clear_client_secret ? false : Boolean(req.body.client_secret || wechatCfg.has_client_secret),
          source: 'database',
        };
      }
      return Response.json(wechatCfg);
    }
    return Response.json({});
  };

  const host = document.createElement('div');
  document.body.appendChild(host);
  const app = createApp({
    render: () => h(NMessageProvider, null, {
      default: () => h(PlatformAdminView, { initialSection: 'auth' }),
    }),
  });
  app.provide('d2DraftGuard', { register() {}, unregister() {} });
  app.mount(host);

  try {
    await wait(60);
    const wechatTab = host.querySelector('[data-testid="auth-provider-tab-wechat"]');
    assert.ok(wechatTab, 'WeChat provider tab should render in auth settings');
    wechatTab.click();
    await wait();
    const card = host.querySelector('.wechat-login-editor');
    assert.ok(card, 'WeChat login settings card should render in auth tab');
    assert.equal(host.querySelector('#platform-wechat-callback-domain').value, 'kiko.example.test');
    assert.equal(host.querySelector('#platform-wechat-redirect-uri').value, 'https://kiko.example.test/api/v1/auth/callbacks/wechat');

    const enableCheckbox = card.querySelector('.setting-toggle-box .n-checkbox');
    assert.ok(enableCheckbox);
    enableCheckbox.click();
    await wait();

    // Submitting without AppID/AppSecret blocks locally without PATCH.
    card.querySelector('form').dispatchEvent(new window.Event('submit', { bubbles: true, cancelable: true }));
    await wait();
    assert.equal(requests.filter(r => r.url.endsWith('/oauth-apps/wechat') && r.method === 'PATCH').length, 0);
    assert.match(card.textContent, /AppID/);

    // Fill AppID and AppSecret and submit.
    const appIdInput = host.querySelector('#platform-wechat-app-id');
    appIdInput.value = 'wxtest1234567890';
    appIdInput.dispatchEvent(new window.Event('input', { bubbles: true }));
    const secretInput = host.querySelector('#platform-wechat-app-secret');
    secretInput.value = 'wechat-app-secret-placeholder';
    secretInput.dispatchEvent(new window.Event('input', { bubbles: true }));
    await wait();

    card.querySelector('form').dispatchEvent(new window.Event('submit', { bubbles: true, cancelable: true }));
    await wait(60);

    const patches = requests.filter(r => r.url.endsWith('/oauth-apps/wechat') && r.method === 'PATCH');
    assert.equal(patches.length, 1);
    assert.deepEqual(patches[0].body, {
      expected_version: 0,
      enabled: true,
      client_id: 'wxtest1234567890',
      client_secret: 'wechat-app-secret-placeholder',
    });
    assert.equal(host.querySelector('#platform-wechat-app-secret').value, '');
  } finally {
    app.unmount();
    host.remove();
  }
});

test('AuthView embeds WeChat QR panel, handles postMessage completion and legal consent gate without rescan', async () => {
  const requests = [];
  const authenticated = [];
  let legalRequired = true;

  globalThis.fetch = async (url, init = {}) => {
    const req = { url, method: init.method || 'GET', body: init.body ? JSON.parse(init.body) : undefined };
    requests.push(req);
    if (url === '/api/v1/site') {
      return Response.json({
        ...defaultSitePayload,
        legal: {
          enabled: legalRequired,
          require_consent_on_register: legalRequired,
          documents: legalRequired ? [{
            slug: 'terms',
            builtin: true,
            require_consent: true,
            show_in_footer: true,
            title_zh: '用户协议',
            title_en: 'Terms of Service',
          }] : [],
        },
      });
    }
    if (url === '/api/v1/auth/options') {
      return Response.json({
        password_registration_enabled: true,
        email_code_enabled: false,
        sms_code_enabled: false,
        wechat_login_enabled: true,
        registration_verification_required: false,
      });
    }
    if (url === '/api/v1/auth/wechat/start') {
      return Response.json({
        attempt_id: 'att-wx-1',
        attempt_secret: 'sec-wx-1',
        purpose: 'login',
        qr_url: 'https://open.weixin.qq.com/connect/qrconnect?appid=wxtest&self_redirect=true',
        authorize_url: 'https://open.weixin.qq.com/connect/qrconnect?appid=wxtest',
        expires_at: new Date(Date.now() + 300_000).toISOString(),
        expires_in: 300,
      }, { status: 201 });
    }
    if (url === '/api/v1/auth/wechat/complete') {
      if (!req.body.agreements_accepted) {
        return Response.json(
          { error: { code: 'agreements_acceptance_required', message: '请先阅读并同意平台协议' } },
          { status: 400 },
        );
      }
      return Response.json({
        status: 'completed',
        purpose: 'login',
        is_new_user: true,
        user: {
          id: 'u-wx-new',
          email: '',
          name: '微信新用户',
          email_verified: false,
          has_password: false,
          wechat_bound: true,
          wechat_nickname: '微信新用户',
          is_platform_admin: false,
        },
        workspaces: [{ id: 'ws-wx-1', name: '微信新用户的工作区', role: 'owner', version: 1 }],
      });
    }
    return Response.json({});
  };

  const host = document.createElement('div');
  document.body.appendChild(host);
  const app = createApp({
    render: () => h(NMessageProvider, null, {
      default: () => h(AuthView, {
        initialTab: 'login',
        referralCode: 'REF888',
        modal: true,
        onAuthenticated: (session, entry) => authenticated.push({ session, entry }),
      }),
    }),
  });
  app.mount(host);

  try {
    await wait(60);
    // Quick WeChat switch button appears even in modal mode when wechat_login_enabled=true.
    const switchBtn = host.querySelector('[data-testid="auth-wechat-switch-btn"]');
    assert.ok(switchBtn, 'WeChat quick switch button should be rendered');
    switchBtn.click();
    await wait(60);

    const startReqs = requests.filter(r => r.url === '/api/v1/auth/wechat/start');
    assert.equal(startReqs.length, 1);
    assert.deepEqual(startReqs[0].body, { purpose: 'login', referral_code: 'REF888' });

    const iframe = host.querySelector('[data-testid="wechat-qr-iframe"]');
    assert.ok(iframe, 'Embedded WeChat QR iframe should render');
    assert.match(iframe.src, /self_redirect=true/);

    // Simulate same-origin postMessage from callback bridge.
    window.dispatchEvent(new window.MessageEvent('message', {
      origin: window.location.origin,
      data: { type: 'kiko:wechat-auth-callback', attempt_id: 'att-wx-1', ok: true },
    }));
    await wait(60);

    // Without agreements checkbox ticked, panel preserves verified attempt and asks for consent.
    assert.ok(host.querySelector('[data-testid="wechat-qr-consent-box"]'));
    assert.equal(authenticated.length, 0);

    // Tick legal consent checkbox and click confirm — finishes without calling /start again.
    const consentBox = host.querySelector('[data-testid="auth-wechat-legal-consent-checkbox"]');
    assert.ok(consentBox);
    consentBox.click();
    await wait();
    host.querySelector('[data-testid="wechat-consent-confirm-btn"]').click();
    await wait(60);

    assert.equal(requests.filter(r => r.url === '/api/v1/auth/wechat/start').length, 1);
    assert.equal(authenticated.length, 1);
    assert.equal(authenticated[0].entry, 'registration');
    assert.equal(authenticated[0].session.user.authProvider, 'wechat');
    assert.equal(authenticated[0].session.user.wechatBound, true);
  } finally {
    app.unmount();
    host.remove();
  }
});

test('AccountSecurityModal blocks unbind for WeChat-only user until email+password bound, then unbinds cleanly', async () => {
  const requests = [];
  const updatedUsers = [];
  let bindingState = {
    enabled: true,
    bound: true,
    nickname: '小微',
    avatar_url: '',
    bound_at: '2026-12-26T10:00:00Z',
    can_unbind: false,
    has_email: false,
    email_verified: false,
    has_password: false,
    has_phone: false,
    phone_verified: false,
  };

  globalThis.fetch = async (url, init = {}) => {
    const req = { url, method: init.method || 'GET', body: init.body ? JSON.parse(init.body) : undefined };
    requests.push(req);
    if (url === '/api/v1/me/wechat' && req.method === 'GET') {
      return Response.json(bindingState);
    }
    if (url === '/api/v1/auth/options') {
      return Response.json({
        password_registration_enabled: true,
        email_code_enabled: false,
        sms_code_enabled: false,
        wechat_login_enabled: true,
        registration_verification_required: false,
      });
    }
    if (url === '/api/v1/me/email' && req.method === 'POST') {
      bindingState = { ...bindingState, has_email: true, has_password: true, can_unbind: true };
      return Response.json({
        user: {
          id: 'u-wx-1',
          name: '小微',
          email: req.body.email,
          email_verified: false,
          has_password: true,
          wechat_bound: true,
          wechat_nickname: '小微',
        },
      });
    }
    if (url === '/api/v1/me/wechat' && req.method === 'DELETE') {
      bindingState = { ...bindingState, bound: false, nickname: '', bound_at: '', can_unbind: false };
      return new Response(null, { status: 204 });
    }
    if (url === '/api/v1/me') {
      return Response.json({
        user: {
          id: 'u-wx-1',
          name: '小微',
          email: bindingState.has_email ? 'fallback@example.test' : '',
          has_password: bindingState.has_password,
          wechat_bound: bindingState.bound,
        },
      });
    }
    return Response.json({});
  };

  const host = document.createElement('div');
  document.body.appendChild(host);
  let currentUser = {
    id: 'u-wx-1',
    name: '小微',
    email: '',
    role: '',
    avatarText: '小微',
    authProvider: 'wechat',
    hasPassword: false,
    wechatBound: true,
    wechatNickname: '小微',
  };
  const app = createApp({
    render: () => h(NMessageProvider, null, {
      default: () => h(AccountSecurityModal, {
        show: true,
        user: currentUser,
        'onUser-updated': u => {
          currentUser = u;
          updatedUsers.push(u);
        },
      }),
    }),
  });
  app.mount(host);

  try {
    await wait(60);
    // NModal teleports to document.body.
    const modal = document.body.querySelector('[data-testid="account-security-modal"]');
    assert.ok(modal, 'Account security modal should mount');
    const unbindBtn = modal.querySelector('[data-testid="account-wechat-unbind-btn"]');
    assert.ok(unbindBtn);
    assert.equal(unbindBtn.disabled, true, 'Unbind must be disabled when WeChat is the sole login method');
    assert.ok(modal.querySelector('[data-testid="account-wechat-unbind-guard"]'));

    // Fill email + password fallback binding form.
    const emailSection = modal.querySelector('[data-testid="account-security-bind-email-section"]');
    assert.ok(emailSection);
    const inputs = [...emailSection.querySelectorAll('input')];
    assert.equal(inputs.length, 3);
    inputs[0].value = 'fallback@example.test';
    inputs[0].dispatchEvent(new window.Event('input', { bubbles: true }));
    inputs[1].value = 'StrongPass123';
    inputs[1].dispatchEvent(new window.Event('input', { bubbles: true }));
    inputs[2].value = 'StrongPass123';
    inputs[2].dispatchEvent(new window.Event('input', { bubbles: true }));
    await wait();

    emailSection.querySelector('form').dispatchEvent(new window.Event('submit', { bubbles: true, cancelable: true }));
    await wait(80);

    assert.equal(updatedUsers.length, 1);
    assert.equal(updatedUsers[0].email, 'fallback@example.test');
    assert.equal(modal.querySelector('[data-testid="account-wechat-unbind-btn"]').disabled, false);
    assert.equal(modal.querySelector('[data-testid="account-security-bind-email-section"]'), null);
  } finally {
    app.unmount();
    host.remove();
  }
});
