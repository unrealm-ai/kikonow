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
      export { savePendingSocialOAuthAttempt, readPendingSocialOAuthAttempt, clearPendingSocialOAuthAttempt } from './src/direction2/api/platform';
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

const {
  PlatformAdminView,
  AuthView,
  AccountSecurityModal,
  savePendingSocialOAuthAttempt,
  readPendingSocialOAuthAttempt,
  clearPendingSocialOAuthAttempt,
  createApp,
  h,
  nextTick,
  NMessageProvider,
} = await import(`data:text/javascript;base64,${Buffer.from(built.outputFiles[0].text).toString('base64')}`);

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

test('PlatformAuthSettings consolidates all 5 providers and saves Google & GitHub login configs independently', async () => {
  const requests = [];
  let googleCfg = {
    provider: 'google',
    purpose: 'auth',
    version: 0,
    enabled: false,
    client_id: '',
    has_client_secret: false,
    source: 'unset',
    redirect_uri: 'https://kiko.example.test/api/v1/auth/callbacks/google',
  };
  let githubCfg = {
    provider: 'github',
    purpose: 'auth',
    version: 0,
    enabled: false,
    client_id: '',
    has_client_secret: false,
    source: 'unset',
    redirect_uri: 'https://kiko.example.test/api/v1/auth/callbacks/github',
  };
  let blockDisableGithub = false;

  globalThis.fetch = async (url, init = {}) => {
    const req = { url, method: init.method || 'GET', body: init.body ? JSON.parse(init.body) : undefined };
    requests.push(req);
    if (url.endsWith('/mail-settings')) {
      return Response.json({ version: 0, source: 'unset', enabled: false, registration_verification_required: false, address: '', host: '', username: '', from: '', implicit_tls: true, password_configured: false });
    }
    if (url.endsWith('/sms-settings')) {
      return Response.json({ version: 0, source: 'unset', enabled: false, provider: '', sign_name: '', template_code: '', region: '', sdk_app_id: '', access_key_id: '', template_include_ttl: false, secret_configured: false });
    }
    if (url.endsWith('/oauth-apps/wechat')) {
      return Response.json({ provider: 'wechat', purpose: 'auth', version: 0, enabled: false, client_id: '', has_client_secret: false, source: 'unset', redirect_uri: 'https://kiko.example.test/api/v1/auth/callbacks/wechat', callback_domain: 'kiko.example.test' });
    }
    if (url.endsWith('/oauth-apps/google')) {
      if (req.method === 'PATCH') {
        googleCfg = {
          ...googleCfg,
          version: googleCfg.version + 1,
          enabled: req.body.enabled,
          client_id: req.body.client_id ?? googleCfg.client_id,
          has_client_secret: req.body.clear_client_secret ? false : Boolean(req.body.client_secret || googleCfg.has_client_secret),
          source: 'database',
        };
      }
      return Response.json(googleCfg);
    }
    if (url.endsWith('/oauth-apps/github-auth')) {
      if (req.method === 'PATCH') {
        if (blockDisableGithub && req.body.enabled === false) {
          return Response.json({ error: { code: 'platform_admin_login_required', message: 'lockout' } }, { status: 409 });
        }
        githubCfg = {
          ...githubCfg,
          version: githubCfg.version + 1,
          enabled: req.body.enabled,
          client_id: req.body.client_id ?? githubCfg.client_id,
          has_client_secret: req.body.clear_client_secret ? false : Boolean(req.body.client_secret || githubCfg.has_client_secret),
          source: 'database',
        };
      }
      return Response.json(githubCfg);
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
    for (const key of ['mail', 'sms', 'wechat', 'google', 'github']) {
      assert.ok(host.querySelector(`[data-testid="auth-provider-tab-${key}"]`), `${key} provider tile should exist`);
    }

    // Configure Google login.
    host.querySelector('[data-testid="auth-provider-tab-google"]').click();
    await wait();
    const googlePanel = host.querySelector('[data-testid="platform-google-login-settings"]');
    assert.ok(googlePanel);
    assert.equal(host.querySelector('#platform-google-auth-redirect').value, 'https://kiko.example.test/api/v1/auth/callbacks/google');

    googlePanel.querySelector('.setting-toggle-box .n-checkbox').click();
    await wait();
    // Missing credentials rejected locally without PATCH.
    googlePanel.querySelector('form').dispatchEvent(new window.Event('submit', { bubbles: true, cancelable: true }));
    await wait();
    assert.equal(requests.filter(r => r.url.endsWith('/oauth-apps/google') && r.method === 'PATCH').length, 0);
    assert.match(googlePanel.textContent, /Client ID/);

    const gId = host.querySelector('#platform-google-auth-client-id');
    gId.value = 'google-client-id.apps.googleusercontent.com';
    gId.dispatchEvent(new window.Event('input', { bubbles: true }));
    const gSecret = host.querySelector('#platform-google-auth-client-secret');
    gSecret.value = 'google-test-secret-value';
    gSecret.dispatchEvent(new window.Event('input', { bubbles: true }));
    await wait();

    // Switching to GitHub keeps Google unsaved indicator visible.
    host.querySelector('[data-testid="auth-provider-tab-github"]').click();
    await wait();
    assert.equal(host.querySelector('[data-testid="auth-provider-tab-google"]').classList.contains('has-unsaved'), true);

    // Back to Google and save.
    host.querySelector('[data-testid="auth-provider-tab-google"]').click();
    await wait();
    googlePanel.querySelector('form').dispatchEvent(new window.Event('submit', { bubbles: true, cancelable: true }));
    await wait(60);

    const googlePatches = requests.filter(r => r.url.endsWith('/oauth-apps/google') && r.method === 'PATCH');
    assert.equal(googlePatches.length, 1);
    assert.deepEqual(googlePatches[0].body, {
      expected_version: 0,
      enabled: true,
      client_id: 'google-client-id.apps.googleusercontent.com',
      client_secret: 'google-test-secret-value',
    });
    assert.equal(host.querySelector('#platform-google-auth-client-secret').value, '');
    assert.match(host.querySelector('[data-testid="auth-provider-tab-google"]').textContent, /已启用/);

    // Configure GitHub website login and verify lockout error feedback.
    host.querySelector('[data-testid="auth-provider-tab-github"]').click();
    await wait();
    const githubPanel = host.querySelector('[data-testid="platform-github-login-settings"]');
    assert.equal(host.querySelector('#platform-github-auth-redirect').value, 'https://kiko.example.test/api/v1/auth/callbacks/github');
    githubPanel.querySelector('.setting-toggle-box .n-checkbox').click();
    await wait();
    const ghId = host.querySelector('#platform-github-auth-client-id');
    ghId.value = 'Ov23liTestGitHubLogin';
    ghId.dispatchEvent(new window.Event('input', { bubbles: true }));
    const ghSecret = host.querySelector('#platform-github-auth-client-secret');
    ghSecret.value = 'github-test-secret-value';
    ghSecret.dispatchEvent(new window.Event('input', { bubbles: true }));
    await wait();
    githubPanel.querySelector('form').dispatchEvent(new window.Event('submit', { bubbles: true, cancelable: true }));
    await wait(60);

    const ghPatches = requests.filter(r => r.url.endsWith('/oauth-apps/github-auth') && r.method === 'PATCH');
    assert.equal(ghPatches.length, 1);
    assert.deepEqual(ghPatches[0].body, {
      expected_version: 0,
      enabled: true,
      client_id: 'Ov23liTestGitHubLogin',
      client_secret: 'github-test-secret-value',
    });

    blockDisableGithub = true;
    githubPanel.querySelector('.setting-toggle-box .n-checkbox').click();
    await wait();
    githubPanel.querySelector('form').dispatchEvent(new window.Event('submit', { bubbles: true, cancelable: true }));
    await wait(60);
    assert.match(githubPanel.textContent, /不能关闭 GitHub 登录/);
  } finally {
    app.unmount();
    host.remove();
  }
});

test('AuthView starts realPlatform Google/GitHub login and completes callback with legal consent gate', async () => {
  const requests = [];
  const authenticated = [];
  const navigated = [];
  const originalAssign = window.location.assign.bind(window.location);
  Object.defineProperty(window.location, 'assign', {
    configurable: true,
    value: url => { navigated.push(String(url)); },
  });

  globalThis.fetch = async (url, init = {}) => {
    const req = { url, method: init.method || 'GET', body: init.body ? JSON.parse(init.body) : undefined };
    requests.push(req);
    if (url === '/api/v1/site') {
      return Response.json({
        ...defaultSitePayload,
        legal: {
          enabled: true,
          require_consent_on_register: true,
          documents: [{
            slug: 'terms',
            builtin: true,
            require_consent: true,
            show_in_footer: true,
            title_zh: '用户协议',
            title_en: 'Terms of Service',
          }],
        },
      });
    }
    if (url === '/api/v1/auth/options') {
      return Response.json({
        password_registration_enabled: true,
        email_code_enabled: false,
        sms_code_enabled: false,
        wechat_login_enabled: false,
        google_login_enabled: true,
        github_login_enabled: true,
        registration_verification_required: false,
      });
    }
    if (url === '/api/v1/auth/oauth/google/start') {
      return Response.json({
        attempt_id: 'att-google-1',
        attempt_secret: 'sec-google-1',
        provider: 'google',
        authorize_url: 'https://accounts.google.com/o/oauth2/v2/auth?state=s1',
        expires_at: new Date(Date.now() + 600_000).toISOString(),
      }, { status: 201 });
    }
    if (url === '/api/v1/auth/oauth/github/complete') {
      if (!req.body.agreements_accepted) {
        return Response.json(
          { error: { code: 'agreements_acceptance_required', message: '请先阅读并同意平台协议' } },
          { status: 400 },
        );
      }
      return Response.json({
        status: 'completed',
        provider: 'github',
        purpose: 'login',
        is_new_user: true,
        user: {
          id: 'u-gh-new',
          email: '',
          name: 'Octocat',
          email_verified: false,
          has_password: false,
          github_bound: true,
          github_login: 'octocat',
          is_platform_admin: false,
        },
        workspaces: [{ id: 'ws-gh-1', name: 'Octocat 的工作区', role: 'owner', version: 1 }],
      });
    }
    return Response.json({});
  };

  // Phase 1: click Google button -> calls /start, persists attempt in sessionStorage, navigates to authorize_url.
  clearPendingSocialOAuthAttempt();
  window.history.replaceState(null, '', '/login');
  const host1 = document.createElement('div');
  document.body.appendChild(host1);
  const app1 = createApp({
    render: () => h(NMessageProvider, null, {
      default: () => h(AuthView, { initialTab: 'login', referralCode: 'REF92' }),
    }),
  });
  app1.mount(host1);
  try {
    await wait(60);
    const googleBtn = host1.querySelector('[data-testid="auth-google-oauth-btn"]');
    const githubBtn = host1.querySelector('[data-testid="auth-github-oauth-btn"]');
    assert.ok(googleBtn && githubBtn, 'Both Google and GitHub buttons should render');
    googleBtn.click();
    await wait(60);

    const startCall = requests.find(r => r.url === '/api/v1/auth/oauth/google/start');
    assert.ok(startCall);
    assert.deepEqual(startCall.body, { purpose: 'login', referral_code: 'REF92' });
    assert.deepEqual(navigated, ['https://accounts.google.com/o/oauth2/v2/auth?state=s1']);
    const saved = readPendingSocialOAuthAttempt('google', 'att-google-1');
    assert.equal(saved?.attemptSecret, 'sec-google-1');
    assert.equal(saved?.purpose, 'login');
  } finally {
    app1.unmount();
    host1.remove();
  }

  // Phase 2: return from GitHub callback -> requires legal consent -> check box & confirm completes without restarting.
  savePendingSocialOAuthAttempt({
    provider: 'github',
    purpose: 'login',
    attemptId: 'att-gh-2',
    attemptSecret: 'sec-gh-2',
  });
  window.history.replaceState(null, '', '/login?oauth_provider=github&oauth_attempt=att-gh-2');
  const host2 = document.createElement('div');
  document.body.appendChild(host2);
  const app2 = createApp({
    render: () => h(NMessageProvider, null, {
      default: () => h(AuthView, {
        initialTab: 'login',
        onAuthenticated: (session, entry) => authenticated.push({ session, entry }),
      }),
    }),
  });
  app2.mount(host2);
  try {
    await wait(80);
    assert.equal(window.location.search, '', 'Callback query params must be cleaned immediately');
    assert.ok(host2.querySelector('[data-testid="auth-social-oauth-consent"]'), 'Inline legal consent card should appear');
    assert.equal(authenticated.length, 0);

    const checkbox = host2.querySelector('[data-testid="auth-social-legal-consent-checkbox"]');
    assert.ok(checkbox);
    checkbox.click();
    await wait();
    host2.querySelector('[data-testid="auth-social-consent-confirm"]').click();
    await wait(60);

    assert.equal(authenticated.length, 1);
    assert.equal(authenticated[0].entry, 'registration');
    assert.equal(authenticated[0].session.user.authProvider, 'github');
    assert.equal(authenticated[0].session.user.githubBound, true);
    assert.equal(authenticated[0].session.user.githubLogin, 'octocat');
  } finally {
    app2.unmount();
    host2.remove();
    Object.defineProperty(window.location, 'assign', { configurable: true, value: originalAssign });
    clearPendingSocialOAuthAttempt();
  }
});

test('AccountSecurityModal renders Google/GitHub bindings, enforces unbind guard, starts bind, and unbinds', async () => {
  const requests = [];
  const navigated = [];
  const originalAssign = window.location.assign.bind(window.location);
  Object.defineProperty(window.location, 'assign', {
    configurable: true,
    value: url => { navigated.push(String(url)); },
  });

  let socialState = {
    has_email: true,
    email: 'dev@example.test',
    email_verified: true,
    has_password: true,
    has_phone: false,
    phone_verified: false,
    google: {
      provider: 'google',
      enabled: true,
      bound: false,
      can_unbind: false,
    },
    github: {
      provider: 'github',
      enabled: true,
      bound: true,
      can_unbind: true,
      login: 'devcat',
      display_name: 'Dev Cat',
      bound_at: '2026-12-28T10:00:00Z',
    },
  };

  globalThis.fetch = async (url, init = {}) => {
    const req = { url, method: init.method || 'GET', body: init.body ? JSON.parse(init.body) : undefined };
    requests.push(req);
    if (url === '/api/v1/me/wechat') {
      return Response.json({
        enabled: false,
        bound: false,
        can_unbind: false,
        has_email: true,
        email_verified: true,
        has_password: true,
        has_phone: false,
        phone_verified: false,
      });
    }
    if (url === '/api/v1/me/oauth-identities') {
      return Response.json(socialState);
    }
    if (url === '/api/v1/auth/options') {
      return Response.json({
        password_registration_enabled: true,
        email_code_enabled: false,
        google_login_enabled: true,
        github_login_enabled: true,
        registration_verification_required: false,
      });
    }
    if (url === '/api/v1/auth/oauth/google/start') {
      return Response.json({
        attempt_id: 'att-bind-g',
        attempt_secret: 'sec-bind-g',
        provider: 'google',
        authorize_url: 'https://accounts.google.com/o/oauth2/v2/auth?state=bind1',
        expires_at: new Date(Date.now() + 600_000).toISOString(),
      }, { status: 201 });
    }
    if (url === '/api/v1/me/oauth-identities/github' && req.method === 'DELETE') {
      socialState = {
        ...socialState,
        github: { provider: 'github', enabled: true, bound: false, can_unbind: false },
      };
      return new Response(null, { status: 204 });
    }
    if (url === '/api/v1/me') {
      return Response.json({
        user: {
          id: 'u-dev-1',
          name: 'Dev',
          email: 'dev@example.test',
          email_verified: true,
          has_password: true,
          github_bound: socialState.github.bound,
        },
      });
    }
    return Response.json({});
  };

  const host = document.createElement('div');
  document.body.appendChild(host);
  const app = createApp({
    render: () => h(NMessageProvider, null, {
      default: () => h(AccountSecurityModal, {
        show: true,
        user: {
          id: 'u-dev-1',
          name: 'Dev',
          email: 'dev@example.test',
          role: '',
          avatarText: 'De',
          authProvider: 'email',
          emailVerified: true,
          hasPassword: true,
          githubBound: true,
          githubLogin: 'devcat',
        },
      }),
    }),
  });
  app.mount(host);

  try {
    await wait(60);
    const googleSection = document.querySelector('[data-testid="account-security-google-section"]');
    const githubSection = document.querySelector('[data-testid="account-security-github-section"]');
    assert.ok(googleSection && githubSection, 'Both Google and GitHub account sections should render');
    assert.match(githubSection.textContent, /@devcat/);

    // Click Bind Google -> calls /auth/oauth/google/start with purpose=bind and navigates.
    const googleBindBtn = document.querySelector('[data-testid="account-google-bind-btn"]');
    assert.ok(googleBindBtn);
    googleBindBtn.click();
    await wait(60);
    const bindStart = requests.find(r => r.url === '/api/v1/auth/oauth/google/start');
    assert.deepEqual(bindStart?.body, { purpose: 'bind' });
    assert.deepEqual(navigated, ['https://accounts.google.com/o/oauth2/v2/auth?state=bind1']);

    // Unbind GitHub via popconfirm -> DELETE /api/v1/me/oauth-identities/github.
    document.querySelector('[data-testid="account-github-unbind-btn"]').click();
    await wait();
    const confirmBtn = [...document.querySelectorAll('.n-popconfirm button')]
      .find(b => ['确认', '确定', 'Confirm'].includes(b.textContent.trim()));
    assert.ok(confirmBtn);
    confirmBtn.click();
    await wait(60);

    assert.equal(requests.filter(r => r.url === '/api/v1/me/oauth-identities/github' && r.method === 'DELETE').length, 1);
    assert.ok(document.querySelector('[data-testid="account-github-bind-btn"]'));
  } finally {
    app.unmount();
    host.remove();
    Object.defineProperty(window.location, 'assign', { configurable: true, value: originalAssign });
    clearPendingSocialOAuthAttempt();
  }
});

test.after(() => {
  window.happyDOM.close();
});
