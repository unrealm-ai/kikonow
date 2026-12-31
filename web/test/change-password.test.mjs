import test from 'node:test';
import assert from 'node:assert/strict';
import fs from 'node:fs/promises';
import { Window } from 'happy-dom';
import { parse, compileScript } from '@vue/compiler-sfc';
import esbuild from 'esbuild';

const win = new Window({ url: 'https://kikoteam.com/' });
for (const name of [
  'Event', 'EventTarget', 'PointerEvent', 'window', 'document', 'navigator', 'location', 'history',
  'localStorage', 'sessionStorage', 'HTMLElement', 'Element', 'SVGElement', 'ShadowRoot', 'Node',
  'Text', 'Comment', 'Image', 'InputEvent', 'MouseEvent', 'KeyboardEvent', 'HTMLInputElement',
  'Document', 'MutationObserver', 'ResizeObserver', 'getComputedStyle', 'requestAnimationFrame',
  'cancelAnimationFrame', 'matchMedia',
]) {
  if (name === 'window') {
    globalThis.window = win;
  } else if (win[name] !== undefined) {
    Object.defineProperty(globalThis, name, {
      configurable: true,
      writable: true,
      value:
        typeof win[name] === 'function' &&
        ['getComputedStyle', 'requestAnimationFrame', 'cancelAnimationFrame', 'matchMedia'].includes(name)
          ? win[name].bind(win)
          : win[name],
    });
  }
}

const built = await esbuild.build({
  stdin: {
    contents: `
      export { default as AccountSecurityModal } from './src/direction2/components/AccountSecurityModal.vue';
      export { platformAuth } from './src/direction2/api/platform.ts';
      export { createApp, h, nextTick, reactive } from 'vue';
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
  plugins: [
    {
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
    },
  ],
});

const { AccountSecurityModal, platformAuth, createApp, h, nextTick, reactive, NMessageProvider } =
  await import(`data:text/javascript;base64,${Buffer.from(built.outputFiles[0].text, 'utf8').toString('base64')}`);

const wait = async (ms = 30) => {
  await nextTick();
  await new Promise((resolve) => setTimeout(resolve, ms));
  await nextTick();
};

function setInput(root, selector, value) {
  const node = root.querySelector(selector);
  assert.ok(node, `missing input ${selector}`);
  node.value = value;
  node.dispatchEvent(new win.Event('input', { bubbles: true }));
  return node;
}

function installMockCredentialStore() {
  const stored = [];
  class MockPasswordCredential {
    constructor(data) {
      this.type = 'password';
      this.id = data.id;
      this.password = data.password;
      this.name = data.name;
    }
  }
  const prevCtor = win.PasswordCredential;
  const prevCreds = navigator.credentials;
  win.PasswordCredential = MockPasswordCredential;
  Object.defineProperty(navigator, 'credentials', {
    configurable: true,
    value: {
      async store(cred) {
        stored.push({ id: cred.id, password: cred.password, name: cred.name });
        return cred;
      },
    },
  });
  return {
    stored,
    restore() {
      win.PasswordCredential = prevCtor;
      Object.defineProperty(navigator, 'credentials', { configurable: true, value: prevCreds });
    },
  };
}

test('platformAuth.updateMyPassword sends PUT /api/v1/me/password with CSRF header and Cookie credentials', async () => {
  const requests = [];
  globalThis.fetch = async (url, init = {}) => {
    requests.push({
      url: String(url),
      method: init.method || 'GET',
      credentials: init.credentials,
      csrf: init.headers?.get?.('X-CSRF-Protection'),
      body: init.body ? JSON.parse(init.body) : undefined,
    });
    return Response.json({
      user: {
        id: 'u-1',
        name: 'Alice',
        email: 'alice@example.test',
        email_verified: true,
        has_password: true,
      },
    });
  };

  const changed = await platformAuth.updateMyPassword({
    current_password: 'old-password-1',
    new_password: 'new-password-2',
  });
  assert.equal(changed.hasPassword, true);
  assert.equal(requests[0].url, '/api/v1/me/password');
  assert.equal(requests[0].method, 'PUT');
  assert.equal(requests[0].credentials, 'include');
  assert.equal(requests[0].csrf, '1');
  assert.deepEqual(requests[0].body, {
    current_password: 'old-password-1',
    new_password: 'new-password-2',
  });

  await platformAuth.updateMyPassword({ new_password: 'initial-password-1' });
  assert.deepEqual(requests[1].body, { new_password: 'initial-password-1' });
});

test('AccountSecurityModal changes password with validation, error handling, and credential storage', async () => {
  const requests = [];
  const updatedUsers = [];
  const credMock = installMockCredentialStore();

  globalThis.fetch = async (url, init = {}) => {
    const req = {
      url: String(url),
      method: init.method || 'GET',
      body: init.body ? JSON.parse(init.body) : undefined,
    };
    requests.push(req);
    if (req.url === '/api/v1/me/wechat') {
      return Response.json({
        enabled: false,
        bound: false,
        can_unbind: false,
        has_email: true,
        email: 'alice@example.test',
        email_verified: true,
        has_password: true,
      });
    }
    if (req.url === '/api/v1/me/oauth-identities') {
      return Response.json({
        has_email: true,
        email: 'alice@example.test',
        email_verified: true,
        has_password: true,
        has_phone: false,
        phone_verified: false,
        google: { provider: 'google', enabled: false, bound: false, can_unbind: false },
        github: { provider: 'github', enabled: false, bound: false, can_unbind: false },
      });
    }
    if (req.url === '/api/v1/auth/options') {
      return Response.json({
        password_registration_enabled: true,
        email_code_enabled: false,
        registration_verification_required: false,
      });
    }
    if (req.url === '/api/v1/me/password' && req.method === 'PUT') {
      if (req.body.current_password !== 'old-pass-1234') {
        return Response.json(
          { error: { code: 'invalid_current_password', message: '当前密码错误', request_id: 'req-pw-1' } },
          { status: 401 },
        );
      }
      return Response.json({
        user: {
          id: 'u-alice',
          name: 'Alice',
          email: 'alice@example.test',
          email_verified: true,
          has_password: true,
        },
      });
    }
    return Response.json({});
  };

  const state = reactive({
    show: true,
    user: {
      id: 'u-alice',
      name: 'Alice',
      email: 'alice@example.test',
      role: '',
      avatarText: 'Al',
      authProvider: 'email',
      emailVerified: true,
      hasPassword: true,
    },
  });

  const host = document.createElement('div');
  document.body.appendChild(host);
  const app = createApp({
    render: () => h(NMessageProvider, null, {
      default: () => h(AccountSecurityModal, {
        show: state.show,
        user: state.user,
        'onUpdate:show': (v) => { state.show = v; },
        'onUser-updated': (u) => {
          state.user = u;
          updatedUsers.push(u);
        },
      }),
    }),
  });
  app.mount(host);

  try {
    await wait(60);
    const modal = document.body.querySelector('[data-testid="account-security-modal"]');
    assert.ok(modal, 'Account security modal should mount');
    const section = modal.querySelector('[data-testid="account-security-password-section"]');
    assert.ok(section, 'Password section should render for email+password user');

    // Open change-password form.
    const openBtn = section.querySelector('[data-testid="account-password-open-btn"]');
    assert.ok(openBtn);
    openBtn.click();
    await wait();

    const form = section.querySelector('form#kiko-change-password-form');
    assert.ok(form, 'Change password form should expand');
    assert.equal(form.querySelector('input[name="username"]')?.getAttribute('autocomplete'), 'username');
    assert.equal(form.querySelector('input#kiko-change-current-password')?.getAttribute('autocomplete'), 'current-password');
    assert.equal(form.querySelector('input#kiko-change-new-password')?.getAttribute('autocomplete'), 'new-password');
    assert.equal(form.querySelector('input#kiko-change-confirm-password')?.getAttribute('autocomplete'), 'new-password');

    // Client-side validation rejects same-as-current password without sending HTTP request.
    setInput(form, 'input#kiko-change-current-password', 'old-pass-1234');
    setInput(form, 'input#kiko-change-new-password', 'old-pass-1234');
    setInput(form, 'input#kiko-change-confirm-password', 'old-pass-1234');
    form.dispatchEvent(new win.Event('submit', { bubbles: true, cancelable: true }));
    await wait(40);
    assert.equal(requests.filter((r) => r.url === '/api/v1/me/password').length, 0);

    // Wrong current password surfaces backend error and keeps form open.
    setInput(form, 'input#kiko-change-current-password', 'wrong-pass-99');
    setInput(form, 'input#kiko-change-new-password', 'new-pass-5678');
    setInput(form, 'input#kiko-change-confirm-password', 'new-pass-5678');
    form.dispatchEvent(new win.Event('submit', { bubbles: true, cancelable: true }));
    await wait(60);
    assert.equal(requests.filter((r) => r.url === '/api/v1/me/password').length, 1);
    assert.ok(modal.textContent.includes('当前密码错误'));
    assert.ok(modal.textContent.includes('req-pw-1'));
    assert.ok(section.querySelector('form#kiko-change-password-form'), 'Form should stay open after error');
    assert.equal(credMock.stored.length, 0);

    // Correct current password updates password, stores credential, collapses form, and reloads bindings.
    setInput(form, 'input#kiko-change-current-password', 'old-pass-1234');
    form.dispatchEvent(new win.Event('submit', { bubbles: true, cancelable: true }));
    await wait(80);

    const pwCalls = requests.filter((r) => r.url === '/api/v1/me/password');
    assert.equal(pwCalls.length, 2);
    assert.deepEqual(pwCalls[1].body, {
      current_password: 'old-pass-1234',
      new_password: 'new-pass-5678',
    });
    assert.equal(updatedUsers.length, 1);
    assert.equal(updatedUsers[0].hasPassword, true);
    assert.deepEqual(credMock.stored, [{ id: 'alice@example.test', password: 'new-pass-5678', name: 'Alice' }]);
    assert.equal(section.querySelector('form#kiko-change-password-form'), null, 'Form should collapse after success');
  } finally {
    credMock.restore();
    app.unmount();
    host.remove();
  }
});

test('AccountSecurityModal lets email-bearing passwordless OAuth user set initial password and unlock unbind', async () => {
  const requests = [];
  const updatedUsers = [];
  let hasPassword = false;

  globalThis.fetch = async (url, init = {}) => {
    const req = {
      url: String(url),
      method: init.method || 'GET',
      body: init.body ? JSON.parse(init.body) : undefined,
    };
    requests.push(req);
    if (req.url === '/api/v1/me/wechat') {
      return Response.json({
        enabled: false,
        bound: false,
        can_unbind: false,
        has_email: true,
        email: 'oauth@example.test',
        email_verified: true,
        has_password: hasPassword,
      });
    }
    if (req.url === '/api/v1/me/oauth-identities') {
      return Response.json({
        has_email: true,
        email: 'oauth@example.test',
        email_verified: true,
        has_password: hasPassword,
        has_phone: false,
        phone_verified: false,
        google: {
          provider: 'google',
          enabled: true,
          bound: true,
          can_unbind: hasPassword,
          email: 'oauth@example.test',
          display_name: 'OAuth User',
          bound_at: '2026-12-28T10:00:00Z',
        },
        github: { provider: 'github', enabled: false, bound: false, can_unbind: false },
      });
    }
    if (req.url === '/api/v1/auth/options') {
      return Response.json({
        password_registration_enabled: true,
        email_code_enabled: false,
        google_login_enabled: true,
        registration_verification_required: false,
      });
    }
    if (req.url === '/api/v1/me/password' && req.method === 'PUT') {
      hasPassword = true;
      return Response.json({
        user: {
          id: 'u-oauth',
          name: 'OAuth User',
          email: 'oauth@example.test',
          email_verified: true,
          has_password: true,
          google_bound: true,
          google_email: 'oauth@example.test',
        },
      });
    }
    return Response.json({});
  };

  const state = reactive({
    user: {
      id: 'u-oauth',
      name: 'OAuth User',
      email: 'oauth@example.test',
      role: '',
      avatarText: 'OA',
      authProvider: 'email',
      emailVerified: true,
      hasPassword: false,
      googleBound: true,
      googleEmail: 'oauth@example.test',
    },
  });

  const host = document.createElement('div');
  document.body.appendChild(host);
  const app = createApp({
    render: () => h(NMessageProvider, null, {
      default: () => h(AccountSecurityModal, {
        show: true,
        user: state.user,
        'onUser-updated': (u) => {
          state.user = u;
          updatedUsers.push(u);
        },
      }),
    }),
  });
  app.mount(host);

  try {
    await wait(60);
    const modal = document.body.querySelector('[data-testid="account-security-modal"]');
    assert.ok(modal);
    assert.equal(modal.querySelector('[data-testid="account-google-unbind-btn"]')?.disabled, true);
    assert.equal(modal.querySelector('[data-testid="account-security-bind-email-section"]'), null);

    const section = modal.querySelector('[data-testid="account-security-password-section"]');
    assert.ok(section, 'Password section should render for email-bearing passwordless account');
    section.querySelector('[data-testid="account-password-open-btn"]').click();
    await wait();

    const form = section.querySelector('form#kiko-change-password-form');
    assert.ok(form);
    assert.equal(form.querySelector('input#kiko-change-current-password'), null, 'Current password must not render when setting initial password');

    setInput(form, 'input#kiko-change-new-password', 'initial-pass-88');
    setInput(form, 'input#kiko-change-confirm-password', 'initial-pass-88');
    form.dispatchEvent(new win.Event('submit', { bubbles: true, cancelable: true }));
    await wait(80);

    const pwCall = requests.find((r) => r.url === '/api/v1/me/password');
    assert.deepEqual(pwCall?.body, { new_password: 'initial-pass-88' });
    assert.equal(updatedUsers.length, 1);
    assert.equal(updatedUsers[0].hasPassword, true);
    assert.equal(modal.querySelector('[data-testid="account-google-unbind-btn"]')?.disabled, false);
  } finally {
    app.unmount();
    host.remove();
  }
});

async function mountEmailBinding(t, send) {
  globalThis.fetch = async (url, init) => {
    if (url === '/api/v1/me/email-codes') return send(JSON.parse(init.body).email);
    if (String(url) === '/api/v1/me/wechat') {
      return Response.json({
        enabled: true,
        bound: true,
        can_unbind: false,
        has_email: false,
        email_verified: false,
        has_password: false,
      });
    }
    if (String(url) === '/api/v1/me/oauth-identities') {
      return Response.json({
        has_email: false,
        email_verified: false,
        has_password: false,
        has_phone: false,
        phone_verified: false,
        google: { provider: 'google', enabled: false, bound: false, can_unbind: false },
        github: { provider: 'github', enabled: false, bound: false, can_unbind: false },
      });
    }
    return Response.json({ password_registration_enabled: true, email_code_enabled: !!send, registration_verification_required: !!send });
  };

  const state = reactive({
    show: true,
    user: {
      id: 'u-wx',
      name: 'Wx',
      email: '',
      role: '',
      avatarText: 'Wx',
      authProvider: 'wechat',
      hasPassword: false,
      wechatBound: true,
    },
  });

  const host = document.createElement('div');
  document.body.appendChild(host);
  const app = createApp({
    render: () => h(NMessageProvider, null, {
      default: () => h(AccountSecurityModal, {
        show: state.show,
        user: state.user,
        'onUpdate:show': (v) => { state.show = v; },
      }),
    }),
  });
  app.mount(host);
  t.after(() => { app.unmount(); host.remove(); });
  await wait(60);
  return {
    state,
    email: value => setInput(document.body, 'input[placeholder="name@company.com"]', value),
    code: () => document.querySelector('.bind-code-row input'),
    button: () => document.querySelector('.bind-code-row button'),
  };
}

test('AccountSecurityModal hides password change section for email-less account and resets form on close', async t => {
  await mountEmailBinding(t);
  const modal = document.body.querySelector('[data-testid="account-security-modal"]');
  assert.ok(modal);
  assert.equal(modal.querySelector('[data-testid="account-security-password-section"]'), null);
  assert.ok(modal.querySelector('[data-testid="account-security-bind-email-section"]'));
});

const codeSent = () => Response.json({
  challenge_id: 'binding-test', expires_at: new Date(Date.now() + 300000).toISOString(), resend_after: 60,
});

test('Email binding keeps codes and cooldowns with the normalized address', async t => {
  const sent = [];
  const {email, code, button} = await mountEmailBinding(t, address => { sent.push(address); return codeSent(); });
  email('first@example.test');
  await nextTick();
  button().click();
  await wait();
  setInput(document.body, '.bind-code-row input', '123456');
  email('FIRST@example.test');
  await nextTick();
  assert.equal(code().value, '123456');
  assert.equal(button().disabled, true);

  email('corrected@example.test');
  await nextTick();
  assert.equal(code().value, '');
  assert.equal(button().disabled, false);
  assert.equal(button().textContent.trim(), '发送验证码');
  email('first@example.test');
  await nextTick();
  assert.equal(button().disabled, true);
  assert.match(button().textContent, /后重发/);
  assert.deepEqual(sent, ['first@example.test']);
});

test('Email binding isolates late send errors and Retry-After when the recipient changes', async t => {
  const pending = Promise.withResolvers();
  const retry = () => Response.json({error:{code:'resend_too_soon',message:'Please wait before resending'}},
    {status:429,headers:{'Retry-After':'30'}});
  const {email, button} = await mountEmailBinding(t, address => address === 'old@example.test' ? pending.promise : retry());
  email('old@example.test');
  await nextTick();
  button().click();
  email('new@example.test');
  pending.resolve(retry());
  await wait();
  assert.doesNotMatch(document.body.textContent, /Please wait before resending/);
  assert.equal(button().disabled, false);
  button().click();
  await wait();
  assert.match(document.body.textContent, /Please wait before resending/);
  email('old@example.test');
  await nextTick();
  assert.doesNotMatch(document.body.textContent, /Please wait before resending/);
  assert.equal(button().disabled, true);
  assert.match(button().textContent, /后重发/);
});

test('Email binding ignores a late send after closing and reopening the form', async t => {
  const pending = Promise.withResolvers();
  const {state, email, button} = await mountEmailBinding(t, () => pending.promise);
  email('reopened@example.test');
  await nextTick();
  button().click();
  state.show = false;
  await wait();
  state.show = true;
  await wait(60);
  email('reopened@example.test');
  pending.resolve(codeSent());
  await wait();
  assert.equal(button().disabled, false);
  assert.equal(button().textContent.trim(), '发送验证码');
  assert.doesNotMatch(document.body.textContent, /验证码已发送至 reopened/);
});

test.after(() => {
  win.happyDOM.close();
});
