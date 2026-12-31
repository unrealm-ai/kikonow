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
      export { default as AuthView } from './src/direction2/views/AuthView.vue';
      export { default as MarketHomeView } from './src/direction2/views/home/MarketHomeView.vue';
      export { default as PublicLegalDocumentView } from './src/direction2/views/PublicLegalDocumentView.vue';
      export * as site from './src/direction2/api/site';
      export * as legal from './src/direction2/api/legal';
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

const {
  PlatformAdminView,
  AuthView,
  MarketHomeView,
  PublicLegalDocumentView,
  site,
  legal,
  setLocale,
  createApp,
  h,
  nextTick,
  NMessageProvider,
  NDialogProvider,
} = await import(`data:text/javascript;base64,${Buffer.from(built.outputFiles[0].text).toString('base64')}`);

const wait = async (ms = 40) => { await nextTick(); await new Promise(r => setTimeout(r, ms)); await nextTick(); };

function setInputValue(el, value) {
  el.value = value;
  el.dispatchEvent(new window.Event('input', { bubbles: true }));
}

const defaultLegalDocs = [
  {
    slug: 'terms',
    builtin: true,
    enabled: true,
    require_consent: true,
    show_in_footer: true,
    title_zh: '用户协议',
    title_en: 'Terms of Service',
    content_zh: '# 用户协议\n\n由 **{{company_name}}** 提供，联系邮箱：{{contact_email}}。',
    content_en: '# Terms of Service\n\nOperated by **{{company_name}}**, contact: {{contact_email}}.',
  },
  {
    slug: 'privacy',
    builtin: true,
    enabled: true,
    require_consent: true,
    show_in_footer: true,
    title_zh: '隐私协议',
    title_en: 'Privacy Policy',
    content_zh: '# 隐私协议\n\n我们保护您在 {{company_name}} 的数据安全。',
    content_en: '# Privacy Policy\n\nWe safeguard your data at {{company_name}}.',
  },
];

test('parseLegalRoute recognizes /terms, /privacy, /legal, and /legal/:slug', () => {
  assert.deepEqual(legal.parseLegalRoute('/terms'), { isLegalRoute: true, slug: 'terms' });
  assert.deepEqual(legal.parseLegalRoute('/terms/'), { isLegalRoute: true, slug: 'terms' });
  assert.deepEqual(legal.parseLegalRoute('/privacy'), { isLegalRoute: true, slug: 'privacy' });
  assert.deepEqual(legal.parseLegalRoute('/legal'), { isLegalRoute: true, slug: '' });
  assert.deepEqual(legal.parseLegalRoute('/legal/cookie-policy'), { isLegalRoute: true, slug: 'cookie-policy' });
  assert.deepEqual(legal.parseLegalRoute('/legal/bad/nested'), { isLegalRoute: false, slug: '' });
  assert.deepEqual(legal.parseLegalRoute('/login'), { isLegalRoute: false, slug: '' });
});

test('PlatformAdminView legal settings loads defaults, toggles on, adds custom policy, previews, restores default, and saves with CAS', async () => {
  setLocale('zh-CN', { persist: false });
  site.resetSiteInfoState();

  const requests = [];
  let savedConfig = {
    version: 0,
    source: 'default',
    enabled: false,
    require_consent_on_register: true,
    documents: structuredClone(defaultLegalDocs),
    default_documents: structuredClone(defaultLegalDocs),
  };

  globalThis.fetch = async (url, init = {}) => {
    const req = {
      url: String(url),
      method: init.method || 'GET',
      body: init.body ? JSON.parse(init.body) : undefined,
      headers: init.headers,
    };
    requests.push(req);
    if (req.url.includes('/accounts?')) return Response.json({ items: [], total: 0 });
    if (req.url.endsWith('/api/v1/site')) {
      return Response.json({
        wechat_group_qr: '',
        contact_emails: ['legal@acme.example'],
        contact_phone: '',
        icp_filing: '',
        public_security_filing: '',
        company_name: 'Acme 科技',
        company_website: 'https://acme.example',
        legal: { enabled: false, require_consent_on_register: false, documents: [] },
      });
    }
    if (req.url.endsWith('/platform/legal-settings') && req.method === 'GET') {
      return Response.json(savedConfig);
    }
    if (req.url.endsWith('/platform/legal-settings') && req.method === 'PATCH') {
      assert.equal(new Headers(req.headers).get('X-CSRF-Protection'), '1');
      if (req.body.expected_version !== savedConfig.version) {
        return Response.json({ error: { code: 'legal_settings_version_conflict', message: '版本冲突' } }, { status: 409 });
      }
      savedConfig = {
        version: savedConfig.version + 1,
        source: 'database',
        updated_at: '2026-12-26T12:00:00Z',
        enabled: req.body.enabled,
        require_consent_on_register: req.body.require_consent_on_register,
        documents: req.body.documents,
        default_documents: structuredClone(defaultLegalDocs),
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
    const navBtn = [...host.querySelectorAll('button')].find(b => b.textContent.trim() === '协议与政策');
    assert.ok(navBtn, 'PlatformAdminView should render 协议与政策 tab');
    navBtn.click();
    await wait();

    assert.ok(host.textContent.includes('当前使用内置默认模板'));
    assert.equal(host.querySelector('#legal-doc-title-zh')?.value, '用户协议');

    // Preview interpolates active site company_name and contact_email.
    host.querySelector('[data-testid="legal-preview-btn"]').click();
    await wait();
    const previewModal = document.body.querySelector('[data-testid="legal-document-modal"]');
    assert.ok(previewModal);
    assert.ok(previewModal.textContent.includes('Acme 科技'));
    assert.ok(previewModal.textContent.includes('legal@acme.example'));
    document.body.querySelector('[data-testid="legal-modal-close"]').click();
    await wait();

    // Edit terms content, then restore built-in default template.
    setInputValue(host.querySelector('#legal-doc-content-zh'), '# 临时改写');
    await wait();
    assert.equal(host.querySelector('#legal-doc-content-zh')?.value, '# 临时改写');
    host.querySelector('[data-testid="legal-restore-default-btn"]').click();
    await wait();
    assert.ok(host.querySelector('#legal-doc-content-zh')?.value.includes('{{company_name}}'));

    // Turn on legal agreements and add a custom Cookie policy.
    host.querySelector('[data-testid="legal-enable-toggle"]').click();
    await wait();
    host.querySelector('[data-testid="legal-add-doc-btn"]').click();
    await wait();
    setInputValue(host.querySelector('#legal-doc-slug'), 'cookies');
    setInputValue(host.querySelector('#legal-doc-title-zh'), 'Cookie 政策');
    setInputValue(host.querySelector('#legal-doc-content-zh'), '# Cookie 政策\n仅使用必要 Cookie。');
    await wait();
    assert.equal(adminVm.hasUnsaved(), true);

    const form = host.querySelector('.legal-settings form');
    form.dispatchEvent(new window.Event('submit', { bubbles: true, cancelable: true }));
    await wait();

    const patches = requests.filter(r => r.method === 'PATCH');
    assert.equal(patches.length, 1);
    assert.equal(patches[0].body.expected_version, 0);
    assert.equal(patches[0].body.enabled, true);
    assert.equal(patches[0].body.documents.length, 3);
    assert.equal(patches[0].body.documents[2].slug, 'cookies');
    assert.equal(adminVm.hasUnsaved(), false);
    assert.equal(site.siteLegalSummary.value.enabled, true);
    assert.equal(site.footerLegalDocuments.value.length, 3);
    assert.equal(site.registerConsentDocuments.value.length, 2);
  } finally {
    app.unmount();
    host.remove();
  }
});

test('AuthView enforces registration agreement consent, opens in-place modal, and MarketHomeView renders footer legal links', async () => {
  setLocale('zh-CN', { persist: false });
  site.resetSiteInfoState();

  const registerPayloads = [];
  const siteWithLegal = {
    wechat_group_qr: '',
    contact_emails: [],
    contact_phone: '',
    icp_filing: '',
    public_security_filing: '',
    company_name: '杭州未知领域有限公司',
    company_website: 'https://weizhilingyu.com',
    legal: {
      enabled: true,
      require_consent_on_register: true,
      documents: [
        { slug: 'terms', builtin: true, require_consent: true, show_in_footer: true, title_zh: '用户协议', title_en: 'Terms of Service' },
        { slug: 'privacy', builtin: true, require_consent: true, show_in_footer: true, title_zh: '隐私协议', title_en: 'Privacy Policy' },
      ],
    },
  };

  globalThis.fetch = async (url, init = {}) => {
    const u = String(url);
    if (u.includes('/auth/options')) {
      return Response.json({
        password_registration_enabled: true,
        email_code_enabled: false,
        registration_verification_required: false,
        initial_admin_setup: false,
      });
    }
    if (u.endsWith('/api/v1/site')) return Response.json(siteWithLegal);
    if (u.endsWith('/api/v1/legal/documents/terms')) {
      return Response.json({
        slug: 'terms',
        builtin: true,
        require_consent: true,
        show_in_footer: true,
        title_zh: '用户协议',
        title_en: 'Terms of Service',
        content_zh: '# 用户协议正文\n\n欢迎使用 KIKONOW。',
        content_en: '# Terms of Service\n\nWelcome to KIKONOW.',
        version: 1,
        updated_at: '2026-12-26T12:00:00Z',
        documents: siteWithLegal.legal.documents,
      });
    }
    if (u.endsWith('/api/v1/auth/registrations')) {
      const body = JSON.parse(init.body);
      registerPayloads.push(body);
      return Response.json({ user: { id: 'u-1', email: body.email, name: body.name, email_verified: false } }, { status: 201 });
    }
    if (u.endsWith('/home-media/manifest.json')) return Response.json({ rows: [], gallery: [] });
    return Response.json({});
  };

  const authHost = document.createElement('div');
  document.body.appendChild(authHost);
  const authApp = createApp({
    render: () => h(NMessageProvider, null, {
      default: () => h(NDialogProvider, null, {
        default: () => h(AuthView, { initialTab: 'register', onAuthenticated: () => {} }),
      }),
    }),
  });
  authApp.mount(authHost);
  await wait(60);

  try {
    assert.ok(authHost.querySelector('[data-testid="auth-legal-consent"]'));
    assert.equal(authHost.querySelector('[data-testid="auth-legal-terms"]')?.getAttribute('href'), '/legal/terms');
    assert.equal(authHost.querySelector('[data-testid="auth-legal-privacy"]')?.getAttribute('href'), '/legal/privacy');

    // Open in-place Terms modal from registration consent row.
    authHost.querySelector('[data-testid="auth-legal-doc-terms"]').click();
    await wait(60);
    const modal = document.body.querySelector('[data-testid="legal-document-modal"]');
    assert.ok(modal);
    assert.ok(modal.textContent.includes('欢迎使用 KIKONOW'));
    document.body.querySelector('[data-testid="legal-modal-close"]').click();
    await wait();

    // Fill registration form without checking consent -> blocked client-side.
    const form = authHost.querySelector('form#kiko-register-form');
    setInputValue(form.querySelector('#kiko-register-name'), 'Alice');
    setInputValue(form.querySelector('#kiko-register-email'), 'alice@example.test');
    setInputValue(form.querySelector('#kiko-register-password'), 'StrongPass1234');
    await wait();
    form.dispatchEvent(new window.Event('submit', { bubbles: true, cancelable: true }));
    await wait();
    assert.equal(registerPayloads.length, 0);
    assert.ok(authHost.textContent.includes('请先阅读并勾选同意相关协议后再注册'));

    // Check consent box -> submits with agreements_accepted: true.
    authHost.querySelector('[data-testid="auth-legal-consent-checkbox"]').click();
    await wait();
    form.dispatchEvent(new window.Event('submit', { bubbles: true, cancelable: true }));
    await wait();
    assert.equal(registerPayloads.length, 1);
    assert.equal(registerPayloads[0].agreements_accepted, true);
  } finally {
    authApp.unmount();
    authHost.remove();
  }

  // HomeFooter shows legal links in both zh-CN and en-US.
  const homeHost = document.createElement('div');
  document.body.appendChild(homeHost);
  const homeApp = createApp({
    render: () => h(NMessageProvider, null, {
      default: () => h(MarketHomeView, { guest: true }),
    }),
  });
  homeApp.mount(homeHost);
  await wait(60);

  try {
    assert.equal(homeHost.querySelector('[data-testid="home-legal-terms"]')?.textContent?.trim(), '用户协议');
    assert.equal(homeHost.querySelector('[data-testid="home-legal-terms"]')?.getAttribute('href'), '/legal/terms');
    setLocale('en-US', { persist: false });
    await wait();
    assert.equal(homeHost.querySelector('[data-testid="home-legal-terms"]')?.textContent?.trim(), 'Terms of Service');
    assert.equal(homeHost.querySelector('[data-testid="home-legal-terms"]')?.getAttribute('href'), '/legal/terms?lang=en');
    assert.equal(homeHost.querySelector('[data-testid="home-legal-privacy"]')?.textContent?.trim(), 'Privacy Policy');
  } finally {
    homeApp.unmount();
    homeHost.remove();
    setLocale('zh-CN', { persist: false });
  }
});

test('PublicLegalDocumentView renders document, switches between sibling docs, and handles disabled 404', async () => {
  setLocale('zh-CN', { persist: false });
  site.resetSiteInfoState();
  const originalUrl = location.href;
  const storedLocale = localStorage.getItem('kiko_locale');
  const siblingDocs = [
    { slug: 'terms', builtin: true, require_consent: true, show_in_footer: true, title_zh: '用户协议', title_en: 'Terms of Service' },
    { slug: 'privacy', builtin: true, require_consent: true, show_in_footer: true, title_zh: '隐私协议', title_en: 'Privacy Policy' },
  ];

  globalThis.fetch = async (url) => {
    const u = String(url);
    if (u.endsWith('/api/v1/site')) {
      return Response.json({
        wechat_group_qr: '',
        contact_emails: [],
        contact_phone: '',
        icp_filing: '',
        public_security_filing: '',
        company_name: '杭州未知领域有限公司',
        company_website: 'https://weizhilingyu.com',
        legal: { enabled: true, require_consent_on_register: true, documents: siblingDocs },
      });
    }
    if (u.endsWith('/api/v1/legal/documents/terms')) {
      return Response.json({
        slug: 'terms',
        builtin: true,
        require_consent: true,
        show_in_footer: true,
        title_zh: '用户协议',
        title_en: 'Terms of Service',
        content_zh: '## 总则\n欢迎使用 KIKONOW。',
        content_en: '## General\nWelcome to KIKONOW.',
        version: 1,
        updated_at: '2026-12-26T12:00:00Z',
        documents: siblingDocs,
      });
    }
    if (u.endsWith('/api/v1/legal/documents/privacy')) {
      return Response.json({
        slug: 'privacy',
        builtin: true,
        require_consent: true,
        show_in_footer: true,
        title_zh: '隐私协议',
        title_en: 'Privacy Policy',
        content_zh: '## 隐私保护\n仅收集最小必要信息。',
        content_en: '## Privacy Protection\nMinimal data collection.',
        version: 1,
        updated_at: '2026-12-26T12:00:00Z',
        documents: siblingDocs,
      });
    }
    return Response.json({ error: { code: 'legal_document_not_found', message: '未启用' } }, { status: 404 });
  };

  const host = document.createElement('div');
  document.body.appendChild(host);
  const app = createApp({
    render: () => h(PublicLegalDocumentView, { initialSlug: 'terms' }),
  });
  app.mount(host);
  await wait(60);

  try {
    assert.equal(host.querySelector('[data-testid="public-legal-title"]')?.textContent?.trim(), '用户协议');
    assert.ok(host.querySelector('[data-testid="public-legal-content"]')?.textContent?.includes('欢迎使用 KIKONOW'));

    // Switch to Privacy Policy via document tab.
    host.querySelector('[data-testid="legal-nav-privacy"]').click();
    await wait(60);
    assert.equal(host.querySelector('[data-testid="public-legal-title"]')?.textContent?.trim(), '隐私协议');
    assert.ok(host.querySelector('[data-testid="public-legal-content"]')?.textContent?.includes('仅收集最小必要信息'));

    // Switch language to English.
    setLocale('en-US', { persist: false });
    await wait();
    assert.equal(host.querySelector('[data-testid="public-legal-title"]')?.textContent?.trim(), 'Privacy Policy');
    assert.ok(host.querySelector('[data-testid="public-legal-content"]')?.textContent?.includes('Minimal data collection'));

    // Each tab has its own history entry. Changing language replaces only the current URL.
    host.querySelector('[data-testid="legal-nav-terms"]').click();
    await wait();
    assert.equal(location.pathname + location.search, '/legal/terms?lang=en');
    host.querySelector('[data-testid="legal-nav-privacy"]').click();
    await wait();
    const language = host.querySelector('.kiko-lang-select');
    language.value = 'zh-CN';
    language.dispatchEvent(new window.Event('change', { bubbles: true }));
    await wait();
    assert.equal(location.pathname + location.search, '/legal/privacy?lang=zh');

    history.back();
    await wait();
    assert.equal(location.pathname + location.search, '/legal/terms?lang=en');
    assert.equal(host.querySelector('[data-testid="public-legal-title"]').textContent.trim(), 'Terms of Service');
    assert.match(host.querySelector('[data-testid="public-legal-content"]').textContent, /Welcome to KIKONOW/);
    assert.equal(language.value, 'en-US');
    assert.equal(document.documentElement.lang, 'en');
    assert.ok(host.querySelector('a[href="/login?lang=en"]'));

    history.forward();
    await wait();
    assert.equal(location.pathname + location.search, '/legal/privacy?lang=zh');
    assert.equal(host.querySelector('[data-testid="public-legal-title"]').textContent.trim(), '隐私协议');
    assert.equal(language.value, 'zh-CN');
    assert.ok(host.querySelector('a[href="/login"]'));
  } finally {
    app.unmount();
    host.remove();
    history.replaceState(null, '', originalUrl);
    if (storedLocale === null) localStorage.removeItem('kiko_locale');
    else localStorage.setItem('kiko_locale', storedLocale);
    setLocale('zh-CN', { persist: false });
  }

  // Disabled / missing document shows 404 unavailable message.
  const host404 = document.createElement('div');
  document.body.appendChild(host404);
  const app404 = createApp({
    render: () => h(PublicLegalDocumentView, { initialSlug: 'missing-policy' }),
  });
  app404.mount(host404);
  await wait(60);
  try {
    assert.ok(host404.querySelector('[data-testid="public-legal-not-found"]'));
  } finally {
    app404.unmount();
    host404.remove();
  }
});

test('site-widget.js renders footer legal links when enabled and hides them when disabled', async () => {
  const widgetSrc = await fs.readFile('public/brand/site-widget.js', 'utf8');
  const w = new Window({ url: 'https://www.kikoteam.com/en/' });
  w.document.documentElement.lang = 'en';
  w.document.body.innerHTML = '<footer><div data-kiko-site-meta></div></footer>';

  const mockFetch = async () => Response.json({
    wechat_group_qr: '',
    contact_emails: [],
    contact_phone: '',
    icp_filing: '',
    public_security_filing: '',
    company_name: '',
    company_website: '',
    legal: {
      enabled: true,
      require_consent_on_register: true,
      documents: [
        { slug: 'terms', show_in_footer: true, title_zh: '用户协议', title_en: 'Terms of Service' },
        { slug: 'privacy', show_in_footer: true, title_zh: '隐私协议', title_en: 'Privacy Policy' },
        { slug: 'hidden-doc', show_in_footer: false, title_zh: '隐藏', title_en: 'Hidden' },
      ],
    },
  });

  const fn = new Function('window', 'document', 'navigator', 'fetch', 'URL', widgetSrc);
  fn(w, w.document, w.navigator, mockFetch, URL);
  await new Promise(r => setTimeout(r, 40));

  const meta = w.document.querySelector('[data-kiko-site-meta]');
  assert.equal(meta.hidden, false);
  const termsLink = meta.querySelector('[data-kiko-site-legal="terms"]');
  const privacyLink = meta.querySelector('[data-kiko-site-legal="privacy"]');
  assert.equal(termsLink?.textContent, 'Terms of Service');
  assert.equal(termsLink?.getAttribute('href'), '/legal/terms?lang=en');
  assert.equal(privacyLink?.textContent, 'Privacy Policy');
  assert.equal(meta.querySelector('[data-kiko-site-legal="hidden-doc"]'), null);
});
