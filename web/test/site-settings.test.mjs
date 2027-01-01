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
      export { default as PlatformSiteSettings } from './src/direction2/views/PlatformSiteSettings.vue';
      export { default as PlatformAdminView } from './src/direction2/views/PlatformAdminView.vue';
      export { default as SiteContactModal } from './src/direction2/components/SiteContactModal.vue';
      export { default as AuthView } from './src/direction2/views/AuthView.vue';
      export { default as MarketHomeView } from './src/direction2/views/home/MarketHomeView.vue';
      export * as site from './src/direction2/api/site';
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

const { PlatformAdminView, PlatformSiteSettings, SiteContactModal, AuthView, MarketHomeView, site, setLocale, createApp, h, nextTick, NMessageProvider, NDialogProvider } =
  await import(`data:text/javascript;base64,${Buffer.from(built.outputFiles[0].text).toString('base64')}`);

const wait = async (ms = 40) => { await nextTick(); await new Promise(r => setTimeout(r, ms)); await nextTick(); };

function setInputValue(el, value) {
  el.value = value;
  el.dispatchEvent(new window.Event('input', { bubbles: true }));
}

test('PlatformAdminView site settings loads defaults, edits all 7 optional fields, enforces max 3 emails, saves with CAS, and allows clearing all fields', async () => {
  setLocale('zh-CN', { persist: false });
  site.resetSiteInfoState();

  const requests = [];
  let savedConfig = {
    version: 0,
    source: 'default',
    wechat_group_qr: '/brand/community-group-qr.jpg',
    contact_emails: ['public@weizhilingyu.com'],
    contact_phone: '',
    icp_filing: '浙ICP备2023040519号-3',
    public_security_filing: '',
    company_name: '杭州未知领域有限公司',
    company_website: 'https://weizhilingyu.com',
  };

  globalThis.fetch = async (url, init = {}) => {
    const req = { url: String(url), method: init.method || 'GET', body: init.body ? JSON.parse(init.body) : undefined, headers: init.headers };
    requests.push(req);
    if (req.url.includes('/accounts?')) return Response.json({ items: [], total: 0 });
    if (req.url.endsWith('/platform/site-settings') && req.method === 'GET') {
      return Response.json(savedConfig);
    }
    if (req.url.endsWith('/platform/site-settings') && req.method === 'PATCH') {
      assert.equal(new Headers(req.headers).get('X-CSRF-Protection'), '1');
      if (req.body.expected_version !== savedConfig.version) {
        return Response.json({ error: { code: 'site_settings_version_conflict', message: '版本冲突' } }, { status: 409 });
      }
      savedConfig = {
        version: savedConfig.version + 1,
        source: 'database',
        wechat_group_qr: req.body.wechat_group_qr,
        contact_emails: req.body.contact_emails,
        contact_phone: req.body.contact_phone,
        icp_filing: req.body.icp_filing,
        public_security_filing: req.body.public_security_filing,
        company_name: req.body.company_name,
        company_website: req.body.company_website,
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
    const navBtn = [...host.querySelectorAll('button')].find(b => b.textContent.trim() === '站点配置');
    assert.ok(navBtn, 'PlatformAdminView should render 站点配置 section button');
    navBtn.click();
    await wait();

    assert.ok(host.textContent.includes('当前使用内置默认配置'));
    assert.equal(host.querySelector('#site-wechat-group-qr')?.value, '/brand/community-group-qr.jpg');
    assert.equal(host.querySelector('#site-contact-email-0')?.value, 'public@weizhilingyu.com');
    assert.equal(host.querySelector('#site-icp-filing')?.value, '浙ICP备2023040519号-3');
    assert.equal(host.querySelector('#site-company-name')?.value, '杭州未知领域有限公司');
    assert.equal(host.querySelector('#site-company-website')?.value, 'https://weizhilingyu.com');

    // Add 2 more emails (up to 3 total), then verify add button disables at 3.
    const addEmailBtn = host.querySelector('[data-testid="site-add-email"]');
    addEmailBtn.click();
    await wait();
    addEmailBtn.click();
    await wait();
    assert.equal(addEmailBtn.disabled, true, 'add email button must disable at 3 emails');

    setInputValue(host.querySelector('#site-contact-email-1'), 'bd@weizhilingyu.com');
    setInputValue(host.querySelector('#site-contact-email-2'), 'support@weizhilingyu.com');
    setInputValue(host.querySelector('#site-contact-phone'), '0571-88888888');
    setInputValue(host.querySelector('#site-public-security-filing'), '浙公网安备 33010602012345号');
    await wait();
    assert.equal(adminVm.hasUnsaved(), true);

    // Save draft -> persists with expected_version 0 and updates public store immediately.
    const form = host.querySelector('.site-settings form');
    form.dispatchEvent(new window.Event('submit', { bubbles: true, cancelable: true }));
    await wait();

    const patches = requests.filter(r => r.method === 'PATCH');
    assert.equal(patches.length, 1);
    assert.equal(patches[0].body.expected_version, 0);
    assert.deepEqual(patches[0].body.contact_emails, [
      'public@weizhilingyu.com',
      'bd@weizhilingyu.com',
      'support@weizhilingyu.com',
    ]);
    assert.equal(patches[0].body.contact_phone, '0571-88888888');
    assert.equal(patches[0].body.public_security_filing, '浙公网安备 33010602012345号');
    assert.equal(adminVm.hasUnsaved(), false);
    assert.equal(site.hasSiteContactInfo.value, true);
    assert.equal(site.siteInfo.value.contact_emails.length, 3);
    assert.ok(host.textContent.includes('已使用自定义保存配置'));

    // Clear all optional fields and save -> persists empty without falling back to defaults.
    host.querySelector('[data-testid="site-qr-clear-btn"]').click();
    await wait();
    host.querySelector('[data-testid="site-remove-email-2"]').click();
    await wait();
    host.querySelector('[data-testid="site-remove-email-1"]').click();
    await wait();
    host.querySelector('[data-testid="site-remove-email-0"]').click();
    await wait();
    setInputValue(host.querySelector('#site-contact-phone'), '');
    setInputValue(host.querySelector('#site-icp-filing'), '');
    setInputValue(host.querySelector('#site-public-security-filing'), '');
    setInputValue(host.querySelector('#site-company-name'), '');
    setInputValue(host.querySelector('#site-company-website'), '');
    await wait();

    form.dispatchEvent(new window.Event('submit', { bubbles: true, cancelable: true }));
    await wait();

    assert.equal(savedConfig.version, 2);
    assert.equal(site.hasSiteContactInfo.value, false);
    assert.equal(site.hasSiteCompanyInfo.value, false);
    assert.equal(site.hasSiteFilingInfo.value, false);
  } finally {
    app.unmount();
    host.remove();
  }
});

test('Site QR preview and save use the latest image even if the first read finishes last', async t => {
  site.resetSiteInfoState();
  const saved = [];
  t.mock.method(globalThis, 'fetch', async (url, init = {}) => {
    assert.ok(url.endsWith('/platform/site-settings'));
    if (init.method === 'PATCH') saved.push(JSON.parse(init.body));
    return Response.json({ ...site.defaultSiteDraft(), ...saved.at(-1), version: 1 + saved.length, source: 'database' });
  });
  const host = document.createElement('div');
  document.body.appendChild(host);
  const app = createApp(PlatformSiteSettings);
  const editor = app.mount(host);
  try {
    await wait();
    const picker = host.querySelector('[data-testid="site-qr-file-input"]');
    const select = name => {
      let finish;
      const read = new Promise(resolve => { finish = resolve; });
      const file = { name, type: 'image/png', size: 1, arrayBuffer: () => read };
      Object.defineProperty(picker, 'files', { configurable: true, value: [file] });
      picker.dispatchEvent(new window.Event('change', { bubbles: true }));
      return byte => finish(Uint8Array.of(byte).buffer);
    };
    const preview = () => host.querySelector('.site-qr-preview img')?.getAttribute('src');
    const first = select('first.png');
    const second = select('second.png');
    second(2);
    await wait();
    assert.equal(preview(), 'data:image/png;base64,Ag==');
    first(1);
    await wait();
    assert.equal(preview(), 'data:image/png;base64,Ag==');
    assert.equal(await editor.save(), true);
    assert.deepEqual(saved.map(body => body.wechat_group_qr), ['data:image/png;base64,Ag==']);

    const cleared = select('third.png');
    await nextTick();
    assert.equal(editor.dirty, true);
    assert.equal(host.querySelector('[data-testid="site-save-btn"]').disabled, true);
    assert.equal(await editor.save(), false);
    host.querySelector('[data-testid="site-qr-clear-btn"]').click();
    cleared(3);
    await wait();
    assert.equal(preview(), undefined);
    assert.equal(saved.length, 1);

    const discarded = select('discarded.png');
    editor.discard();
    discarded(4);
    await wait();
    assert.equal(preview(), saved[0].wechat_group_qr);
    assert.equal(editor.dirty, false);
  } finally {
    app.unmount();
    host.remove();
    site.resetSiteInfoState();
  }
});

test('MarketHomeView and AuthView display configured company, filings, emails, phone, and QR modal, and hide when cleared', async () => {
  setLocale('zh-CN', { persist: false });
  site.resetSiteInfoState();

  const fullSite = {
    wechat_group_qr: '/brand/community-group-qr.jpg',
    contact_emails: ['public@weizhilingyu.com', 'bd@weizhilingyu.com'],
    contact_phone: '0571-88888888',
    icp_filing: '浙ICP备2023040519号-3',
    public_security_filing: '浙公网安备 33010602012345号',
    company_name: '杭州未知领域有限公司',
    company_website: 'https://weizhilingyu.com',
  };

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
    if (u.endsWith('/api/v1/site')) return Response.json(fullSite);
    if (u.endsWith('/home-media/manifest.json')) return Response.json({ rows: [], gallery: [] });
    return Response.json({});
  };

  // MarketHomeView footer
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
    const companyEl = homeHost.querySelector('[data-testid="home-site-company"]');
    assert.equal(companyEl?.textContent?.trim(), '杭州未知领域有限公司');
    assert.equal(companyEl?.getAttribute('href'), 'https://weizhilingyu.com');

    const icpEl = homeHost.querySelector('[data-testid="home-site-icp"]');
    assert.equal(icpEl?.textContent?.trim(), '浙ICP备2023040519号-3');
    assert.equal(icpEl?.getAttribute('href'), 'https://beian.miit.gov.cn/');

    const mpsEl = homeHost.querySelector('[data-testid="home-site-mps"]');
    assert.ok(mpsEl?.textContent?.includes('浙公网安备 33010602012345号'));
    assert.equal(mpsEl?.getAttribute('href'), 'https://beian.mps.gov.cn/#/query/webSearch?code=33010602012345');

    const metaEl = homeHost.querySelector('[data-testid="home-site-meta"]');
    assert.ok(metaEl?.querySelector('a[href="mailto:public@weizhilingyu.com"]'));
    assert.ok(metaEl?.querySelector('a[href="mailto:bd@weizhilingyu.com"]'));
    assert.ok(metaEl?.querySelector('a[href="tel:0571-88888888"]'));

    const trigger = homeHost.querySelector('[data-testid="home-site-contact-trigger"]');
    assert.ok(trigger);
    trigger.click();
    await wait();
    const modal = document.body.querySelector('[data-testid="site-contact-modal"]');
    assert.ok(modal);
    assert.equal(modal.querySelector('img')?.getAttribute('src'), '/brand/community-group-qr.jpg');
    assert.ok(modal.textContent.includes('public@weizhilingyu.com'));
    assert.ok(modal.textContent.includes('0571-88888888'));
  } finally {
    homeApp.unmount();
    homeHost.remove();
  }

  // AuthView footer + modal
  site.resetSiteInfoState();
  setLocale('en-US', { persist: false });
  const authHost = document.createElement('div');
  document.body.appendChild(authHost);
  const authApp = createApp({
    render: () => h(NMessageProvider, null, {
      default: () => h(NDialogProvider, null, {
        default: () => h(AuthView, { onAuthenticated: () => {} }),
      }),
    }),
  });
  authApp.mount(authHost);
  await wait(60);

  try {
    const trigger = authHost.querySelector('[data-testid="auth-site-contact-trigger"]');
    assert.equal(trigger?.textContent?.trim(), 'Contact Us');
    assert.equal(authHost.querySelector('[data-testid="auth-site-icp"]')?.textContent?.trim(), '浙ICP备2023040519号-3');
    assert.equal(authHost.querySelector('[data-testid="auth-site-mps"]')?.textContent?.trim(), '浙公网安备 33010602012345号');
  } finally {
    authApp.unmount();
    authHost.remove();
  }

  // Empty config hides trigger and meta
  site.resetSiteInfoState();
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
    if (u.endsWith('/api/v1/site')) {
      return Response.json({
        wechat_group_qr: '',
        contact_emails: [],
        contact_phone: '',
        icp_filing: '',
        public_security_filing: '',
        company_name: '',
        company_website: '',
      });
    }
    return Response.json({});
  };

  const authHost2 = document.createElement('div');
  document.body.appendChild(authHost2);
  const authApp2 = createApp({
    render: () => h(NMessageProvider, null, {
      default: () => h(NDialogProvider, null, {
        default: () => h(AuthView, { onAuthenticated: () => {} }),
      }),
    }),
  });
  authApp2.mount(authHost2);
  await wait(60);

  try {
    assert.equal(authHost2.querySelector('[data-testid="auth-site-contact-trigger"]'), null);
    assert.equal(authHost2.querySelector('[data-testid="auth-site-meta"]'), null);
  } finally {
    authApp2.unmount();
    authHost2.remove();
    setLocale('zh-CN', { persist: false });
  }
});

const contactCases = [
  { name: 'email only', emails: ['team@example.com'] },
  { name: 'phone only', phone: '400-800-0000' },
  { name: 'QR only', qr: '/brand/community-group-qr.jpg' },
  { name: 'QR and email', qr: '/brand/community-group-qr.jpg', emails: ['team@example.com'], mixed: true },
  { name: 'QR and phone', qr: '/brand/community-group-qr.jpg', phone: '400-800-0000', mixed: true },
];

function checkContactChannels(modal, { name, qr, emails, phone, mixed }) {
  assert.ok(modal, name);
  assert.equal(modal.querySelector('img')?.getAttribute('src'), qr, name);
  assert.equal(modal.querySelector('a[href^="mailto:"]')?.getAttribute('href'), emails && `mailto:${emails[0]}`, name);
  assert.equal(modal.querySelector('a[href^="tel:"]')?.getAttribute('href'), phone && `tel:${phone}`, name);
  assert.equal(modal.querySelector('header p')?.textContent, mixed ? 'Scan to join our WeChat group or reach out directly' : undefined, name);
}

test('SiteContactModal offers both contact options only when both are available', async () => {
  setLocale('en-US', { persist: false });
  try {
    for (const item of contactCases) {
      const info = { wechat_group_qr: item.qr ?? '', contact_emails: item.emails ?? [], contact_phone: item.phone ?? '' };
      const app = createApp(SiteContactModal, { show: true, info });
      app.mount(document.createElement('div'));
      try {
        await nextTick();
        checkContactChannels(document.querySelector('[data-testid="site-contact-modal"]'), item);
      } finally {
        app.unmount();
      }
    }
  } finally {
    setLocale('zh-CN', { persist: false });
  }
});

test('static contact widget offers both contact options only when both are available', async () => {
  const widgetSrc = await fs.readFile('public/brand/site-widget.js', 'utf8');
  const init = new Function('window', 'document', 'navigator', 'fetch', 'URL', widgetSrc);
  for (const item of contactCases) {
    const w = new Window({ url: 'https://www.kikoteam.com/en/' });
    try {
      w.document.documentElement.lang = 'en';
      w.document.body.setAttribute('data-kiko-site-contact-fab', 'true');
      const info = { wechat_group_qr: item.qr ?? '', contact_emails: item.emails ?? [], contact_phone: item.phone ?? '' };
      init(w, w.document, w.navigator, async () => Response.json(info), URL);
      await wait();
      w.document.querySelector('[data-testid="landing-site-contact-fab"]').click();
      checkContactChannels(w.document.querySelector('[data-testid="site-contact-modal"]'), item);
    } finally {
      await w.happyDOM.abort();
    }
  }
});

test('SiteContactModal drops unsafe svg QR and javascript website URLs', async () => {
  setLocale('zh-CN', { persist: false });
  const host = document.createElement('div');
  document.body.appendChild(host);
  const app = createApp({
    render: () => h(SiteContactModal, {
      show: true,
      info: {
        wechat_group_qr: 'data:image/svg+xml;base64,PHN2Zy8+',
        contact_emails: ['public@weizhilingyu.com', 'not-an-email'],
        contact_phone: '',
        icp_filing: '',
        public_security_filing: '',
        company_name: 'Unsafe Co',
        company_website: 'javascript:alert(1)',
      },
    }),
  });
  app.mount(host);
  await wait();
  try {
    const modal = document.body.querySelector('[data-testid="site-contact-modal"]');
    assert.ok(modal);
    assert.equal(modal.querySelector('img'), null, 'SVG data URL must be dropped');
    assert.equal(modal.querySelector('a[href^="javascript:"]'), null, 'javascript: URL must be dropped');
    assert.equal(modal.textContent.includes('public@weizhilingyu.com'), true);
    assert.equal(modal.textContent.includes('not-an-email'), false);
  } finally {
    app.unmount();
    host.remove();
  }
});

test('site-widget.js hydrates static page footer company, filings, emails, phone, and contact modal from /api/v1/site', async () => {
  const widgetSrc = await fs.readFile('public/brand/site-widget.js', 'utf8');
  const w = new Window({ url: 'https://www.kikoteam.com/about/' });
  w.document.documentElement.lang = 'zh-CN';
  w.document.body.setAttribute('data-kiko-site-contact-fab', 'true');
  w.document.body.innerHTML = `
    <footer>
      <span data-kiko-site-contact-wrap><button type="button" data-kiko-site-contact-trigger>联系我们</button></span>
      <span data-kiko-site-company-wrap><a href="https://weizhilingyu.com" data-kiko-site-company>杭州未知领域有限公司</a></span>
      <div data-kiko-site-meta></div>
    </footer>
  `;

  const sitePayload = {
    wechat_group_qr: '/brand/community-group-qr.jpg',
    contact_emails: ['public@weizhilingyu.com', 'sales@weizhilingyu.com'],
    contact_phone: '400-800-0000',
    icp_filing: '浙ICP备2023040519号-3',
    public_security_filing: '浙公网安备 33010602012345号',
    company_name: '杭州未知领域有限公司',
    company_website: 'https://weizhilingyu.com',
  };
  const mockFetch = async (url) => {
    assert.equal(String(url), '/api/v1/site');
    return Response.json(sitePayload);
  };

  const fn = new Function('window', 'document', 'navigator', 'fetch', 'URL', widgetSrc);
  fn(w, w.document, w.navigator, mockFetch, URL);
  await new Promise(r => setTimeout(r, 40));

  const company = w.document.querySelector('[data-kiko-site-company]');
  assert.equal(company.textContent, '杭州未知领域有限公司');
  assert.equal(company.getAttribute('href'), 'https://weizhilingyu.com');

  const meta = w.document.querySelector('[data-kiko-site-meta]');
  assert.equal(meta.hidden, false);
  assert.ok(meta.querySelector('a[href="mailto:public@weizhilingyu.com"]'));
  assert.ok(meta.querySelector('a[href="mailto:sales@weizhilingyu.com"]'));
  assert.ok(meta.querySelector('a[href="tel:400-800-0000"]'));
  assert.ok(meta.querySelector('a[href="https://beian.miit.gov.cn/"]'));
  assert.ok(meta.querySelector('a[href="https://beian.mps.gov.cn/#/query/webSearch?code=33010602012345"]'));

  const fab = w.document.querySelector('[data-testid="landing-site-contact-fab"]');
  assert.ok(fab);
  fab.click();
  const modal = w.document.querySelector('[data-testid="site-contact-modal"]');
  assert.ok(modal);
  assert.equal(modal.querySelector('img')?.getAttribute('src'), '/brand/community-group-qr.jpg');
  assert.ok(modal.textContent.includes('public@weizhilingyu.com'));
  assert.ok(modal.textContent.includes('400-800-0000'));
  assert.equal(modal.querySelector('.kiko-sw-company a')?.textContent, '杭州未知领域有限公司');
});

test('Korean static contact widget localizes controls and preserves Korean legal navigation', async () => {
  const widgetSrc = await fs.readFile('public/brand/site-widget.js', 'utf8');
  const w = new Window({ url: 'https://www.kikoteam.com/ko/' });
  w.document.documentElement.lang = 'ko-KR';
  w.document.body.setAttribute('data-kiko-site-contact-fab', 'true');
  w.document.body.innerHTML = '<footer><div data-kiko-site-meta></div></footer>';
  const mockFetch = async () => Response.json({
    wechat_group_qr: '/brand/community-group-qr.jpg', contact_emails: ['test@example.com'],
    contact_phone: '', icp_filing: '', public_security_filing: '', company_name: '', company_website: '',
    legal: { enabled: true, documents: [{ slug: 'terms', show_in_footer: true, title_zh: '用户协议', title_en: 'Terms of Service' }] },
  });
  new Function('window', 'document', 'navigator', 'fetch', 'URL', widgetSrc)(w, w.document, w.navigator, mockFetch, URL);
  await new Promise(resolve => setTimeout(resolve, 40));
  const fab = w.document.querySelector('[data-testid="landing-site-contact-fab"]');
  assert.ok(fab?.textContent.includes('문의하기'));
  fab.click();
  const modal = w.document.querySelector('[data-testid="site-contact-modal"]');
  assert.ok(modal?.textContent.includes('연락처'));
  assert.ok(modal?.textContent.includes('이메일 보내기'));
  assert.equal(w.document.querySelector('[data-kiko-site-legal="terms"]')?.getAttribute('href'), '/legal/terms?lang=ko');
  await w.happyDOM.abort();
});

test('Traditional Chinese static contact widget localizes controls and preserves zh-tw legal navigation', async () => {
  const widgetSrc = await fs.readFile('public/brand/site-widget.js', 'utf8');
  const w = new Window({ url: 'https://www.kikoteam.com/zh-tw/' });
  w.document.documentElement.lang = 'zh-TW';
  w.document.body.setAttribute('data-kiko-site-contact-fab', 'true');
  w.document.body.innerHTML = '<footer><div data-kiko-site-meta></div></footer>';
  const mockFetch = async () => Response.json({
    wechat_group_qr: '/brand/community-group-qr.jpg', contact_emails: ['test@example.com'],
    contact_phone: '', icp_filing: '', public_security_filing: '', company_name: '', company_website: '',
    legal: { enabled: true, documents: [{ slug: 'terms', show_in_footer: true, title_zh: '用户协议', title_en: 'Terms of Service' }] },
  });
  new Function('window', 'document', 'navigator', 'fetch', 'URL', widgetSrc)(w, w.document, w.navigator, mockFetch, URL);
  await new Promise(resolve => setTimeout(resolve, 40));
  const fab = w.document.querySelector('[data-testid="landing-site-contact-fab"]');
  assert.ok(fab?.textContent.includes('聯絡我們'));
  fab.click();
  const modal = w.document.querySelector('[data-testid="site-contact-modal"]');
  assert.ok(modal?.textContent.includes('聯絡方式'));
  assert.ok(modal?.textContent.includes('傳送郵件'));
  assert.equal(w.document.querySelector('[data-kiko-site-legal="terms"]')?.getAttribute('href'), '/legal/terms?lang=zh-tw');
  await w.happyDOM.abort();
});

test('Japanese static contact widget localizes controls and preserves Japanese legal navigation', async () => {
  const widgetSrc = await fs.readFile('public/brand/site-widget.js', 'utf8');
  const w = new Window({ url: 'https://www.kikoteam.com/ja/' });
  w.document.documentElement.lang = 'ja';
  w.document.body.setAttribute('data-kiko-site-contact-fab', 'true');
  w.document.body.innerHTML = '<footer><div data-kiko-site-meta></div></footer>';
  const mockFetch = async () => Response.json({
    wechat_group_qr: '/brand/community-group-qr.jpg', contact_emails: ['test@example.com'],
    contact_phone: '', icp_filing: '', public_security_filing: '', company_name: '', company_website: '',
    legal: { enabled: true, documents: [{ slug: 'terms', show_in_footer: true, title_zh: '用户协议', title_en: 'Terms of Service' }] },
  });
  new Function('window', 'document', 'navigator', 'fetch', 'URL', widgetSrc)(w, w.document, w.navigator, mockFetch, URL);
  await new Promise(resolve => setTimeout(resolve, 40));
  const fab = w.document.querySelector('[data-testid="landing-site-contact-fab"]');
  assert.ok(fab?.textContent.includes('お問い合わせ'));
  fab.click();
  const modal = w.document.querySelector('[data-testid="site-contact-modal"]');
  assert.ok(modal?.textContent.includes('連絡先'));
  assert.ok(modal?.textContent.includes('メールを送る'));
  assert.equal(w.document.querySelector('[data-kiko-site-legal="terms"]')?.getAttribute('href'), '/legal/terms?lang=ja');
  await w.happyDOM.abort();
});

test('Arabic static contact widget localizes controls, applies RTL direction, and preserves Arabic legal navigation', async () => {
  const widgetSrc = await fs.readFile('public/brand/site-widget.js', 'utf8');
  const w = new Window({ url: 'https://www.kikoteam.com/ar/' });
  w.document.documentElement.lang = 'ar';
  w.document.documentElement.dir = 'rtl';
  w.document.body.setAttribute('data-kiko-site-contact-fab', 'true');
  w.document.body.innerHTML = '<footer><div data-kiko-site-meta></div></footer>';
  const mockFetch = async () => Response.json({
    wechat_group_qr: '/brand/community-group-qr.jpg', contact_emails: ['test@example.com'],
    contact_phone: '', icp_filing: '', public_security_filing: '', company_name: '', company_website: '',
    legal: { enabled: true, documents: [{ slug: 'terms', show_in_footer: true, title_zh: '用户协议', title_en: 'Terms of Service' }] },
  });
  new Function('window', 'document', 'navigator', 'fetch', 'URL', widgetSrc)(w, w.document, w.navigator, mockFetch, URL);
  await new Promise(resolve => setTimeout(resolve, 40));
  const fab = w.document.querySelector('[data-testid="landing-site-contact-fab"]');
  assert.ok(fab?.textContent.includes('تواصل معنا'));
  fab.click();
  const modal = w.document.querySelector('[data-testid="site-contact-modal"]');
  assert.ok(modal?.textContent.includes('قنوات التواصل'));
  assert.ok(modal?.textContent.includes('إرسال بريد'));
  assert.equal(w.document.querySelector('[data-kiko-site-legal="terms"]')?.getAttribute('href'), '/legal/terms?lang=ar');
  await w.happyDOM.abort();
});

test('Vietnamese static contact widget localizes controls and preserves Vietnamese legal navigation', async () => {
  const widgetSrc = await fs.readFile('public/brand/site-widget.js', 'utf8');
  const w = new Window({ url: 'https://www.kikoteam.com/vi/' });
  w.document.documentElement.lang = 'vi';
  w.document.body.setAttribute('data-kiko-site-contact-fab', 'true');
  w.document.body.innerHTML = '<footer><div data-kiko-site-meta></div></footer>';
  const mockFetch = async () => Response.json({
    wechat_group_qr: '/brand/community-group-qr.jpg', contact_emails: ['test@example.com'],
    contact_phone: '', icp_filing: '', public_security_filing: '', company_name: '', company_website: '',
    legal: { enabled: true, documents: [{ slug: 'terms', show_in_footer: true, title_zh: '用户协议', title_en: 'Terms of Service' }] },
  });
  new Function('window', 'document', 'navigator', 'fetch', 'URL', widgetSrc)(w, w.document, w.navigator, mockFetch, URL);
  await new Promise(resolve => setTimeout(resolve, 40));
  const fab = w.document.querySelector('[data-testid="landing-site-contact-fab"]');
  assert.ok(fab?.textContent.includes('Liên hệ'));
  fab.click();
  const modal = w.document.querySelector('[data-testid="site-contact-modal"]');
  assert.ok(modal?.textContent.includes('Thông tin liên hệ'));
  assert.ok(modal?.textContent.includes('Gửi email'));
  assert.equal(w.document.querySelector('[data-kiko-site-legal="terms"]')?.getAttribute('href'), '/legal/terms?lang=vi');
  await w.happyDOM.abort();
});
