import test from 'node:test';
import assert from 'node:assert/strict';
import fs from 'node:fs/promises';
import { Window } from 'happy-dom';
import { parse, compileScript } from '@vue/compiler-sfc';
import esbuild from 'esbuild';

const window = new Window({ url: 'https://kikoteam.com/' });
for (const name of [
  'window', 'document', 'navigator', 'location', 'history', 'HTMLElement', 'Element', 'SVGElement',
  'ShadowRoot', 'Node', 'Text', 'Comment', 'Image', 'InputEvent', 'MouseEvent', 'KeyboardEvent',
  'HTMLInputElement', 'HTMLTextAreaElement', 'Document', 'MutationObserver', 'ResizeObserver', 'getComputedStyle',
  'requestAnimationFrame', 'cancelAnimationFrame', 'matchMedia', 'sessionStorage', 'localStorage',
]) {
  if (name === 'window') globalThis.window = window;
  else if (window[name] !== undefined) {
    Object.defineProperty(globalThis, name, {
      configurable: true,
      writable: true,
      value: typeof window[name] === 'function' && ['getComputedStyle', 'requestAnimationFrame', 'cancelAnimationFrame', 'matchMedia'].includes(name)
        ? window[name].bind(window)
        : window[name],
    });
  }
}
window.HTMLElement.prototype.scrollIntoView = function scrollIntoView() {};

const built = await esbuild.build({
  stdin: {
    contents: `export { default as Direction2App } from './src/direction2/Direction2App.vue';
      export { default as HomeTopBar } from './src/direction2/views/home/HomeTopBar.vue';
      export * as home from './src/direction2/api/home';
      export { angelUrl, setLocale } from './src/direction2/i18n';
      export { createApp, h, nextTick, ref } from 'vue';`,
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

const { Direction2App, HomeTopBar, home, angelUrl, setLocale, createApp, h, nextTick, ref } =
  await import(`data:text/javascript;base64,${Buffer.from(built.outputFiles[0].text).toString('base64')}`);
const wait = async (ms = 50) => { await nextTick(); await new Promise(r => setTimeout(r, ms)); await nextTick(); };
const manifest = JSON.parse(await fs.readFile('public/home-media/manifest.json', 'utf8'));
const rawCatalog = JSON.parse(await fs.readFile('content/templates.json', 'utf8'));
const button = (root, text) => [...root.querySelectorAll('button')].find(b => b.textContent.trim() === text);

const publicOfficialFixtures = [...rawCatalog.templates]
  .sort((a, b) => b.rank - a.rank)
  .map((item, idx) => ({
    id: `tpl-${item.key}`,
    builtin_key: item.key,
    scope: 'official',
    version: 1,
    sequence: 1,
    template_version_id: `ver-${item.key}`,
    published_version_id: `ver-${item.key}`,
    has_unpublished_changes: false,
    is_listed: true,
    recommended_rank: item.rank,
    status: 'published',
    published_at: `2026-12-0${idx + 1}T00:00:00Z`,
    card: {
      locales: {
        en: {
          name: item.en.name,
          role: item.en.role,
          tags: item.en.tags ?? [],
          audience: item.en.audience ?? '',
          deliverables: item.en.deliverables ?? '',
          model_requirements: item.en.model_requirements ?? '',
          packages: Object.fromEntries((item.en.packages ?? []).map(p => [p.key, { name: p.name, description: p.description }])),
          examples: Object.fromEntries((item.en.examples ?? []).map(e => [e.key, { title: e.title, text: e.text ?? '', output: e.output ?? '' }])),
        },
      },
    },
    content: {
      schema_version: 1,
      name: item.zh.name,
      avatar: item.avatar,
      role: item.zh.role,
      category: item.category,
      industry: item.industry,
      tags: item.zh.tags ?? [],
      audience: item.zh.audience ?? '',
      deliverables: item.zh.deliverables ?? '',
      model_requirements: item.zh.model_requirements ?? '',
      instruction_template: '',
      parameters: [],
      packages: (item.zh.packages ?? []).map(p => ({
        package_key: p.key,
        name: p.name,
        description: p.description,
        onboarding_requirement: p.onboarding === 'deferred' ? 'deferred' : 'required',
        skills: [],
        plugins: [],
      })),
      resource_refs: [],
      examples: (item.zh.examples ?? []).map(e => ({
        key: e.key,
        title: e.title,
        text: e.text ?? '',
        output: e.output ?? '',
        package_keys: [],
      })),
    },
  }));

function servePublicOfficial(url, items = publicOfficialFixtures) {
  const parsed = new URL(url, 'https://kikoteam.com');
  const industry = parsed.searchParams.get('industry') || '';
  const category = parsed.searchParams.get('category') || '';
  const tags = parsed.searchParams.getAll('tag');
  const q = (parsed.searchParams.get('q') || '').trim().toLowerCase();
  const page = Math.max(1, Number(parsed.searchParams.get('page') || '1'));
  const pageSize = Math.max(1, Number(parsed.searchParams.get('page_size') || '24'));
  const filtered = items.filter(item => {
    if (industry && item.content.industry !== industry) return false;
    if (category && item.content.category !== category) return false;
    if (tags.length && !tags.every(tag => (item.content.tags || []).some(t => t.toLowerCase() === tag.toLowerCase()))) return false;
    if (q) {
      const hay = [item.content.name, item.content.role, item.content.deliverables, item.card?.locales?.en?.name || ''].join(' ').toLowerCase();
      if (!hay.includes(q)) return false;
    }
    return true;
  });
  const start = (page - 1) * pageSize;
  const availableTags = [...new Set(items.flatMap(item => item.content.tags || []))];
  return Response.json({
    items: filtered.slice(start, start + pageSize),
    total: filtered.length,
    page,
    page_size: pageSize,
    available_tags: availableTags,
  });
}

async function mount(fetchImpl) {
  globalThis.fetch = fetchImpl;
  const host = document.createElement('div');
  document.body.appendChild(host);
  const app = createApp({ render: () => h(Direction2App) });
  app.mount(host);
  await wait();
  return { host, cleanup: async () => { app.unmount(); host.remove(); await wait(); } };
}

test('official catalog gives every bundled role its own portrait and both languages', () => {
  const zh = home.officialCatalogTemplates('zh-CN');
  const en = home.officialCatalogTemplates('en-US');
  assert.equal(zh.length, en.length);
  assert.ok(zh.length >= 7);
  assert.equal(new Set(zh.map(item => item.avatar)).size, zh.length, 'official templates must not share a portrait');
  assert.equal(zh[0].key, en[0].key);
  assert.notEqual(zh[0].name, en[0].name);
  assert.equal(/[\u4e00-\u9fff]/.test(en.map(item => item.name + item.role).join('')), false);
});

test('work descriptions match relevant templates in Chinese and English', () => {
  const zh = home.officialCatalogTemplates('zh-CN');
  assert.equal(home.matchTemplates('帮我把销售 Excel 对账，出一份晨会结论', zh)[0]?.key, 'business-analyst');
  assert.equal(home.matchTemplates('整理会议纪要里的决议和负责人', zh)[0]?.key, 'meeting-coordinator');
  const en = home.officialCatalogTemplates('en-US');
  assert.equal(home.matchTemplates('review the PR and write the release weekly report', en)[0]?.key, 'release-assistant');
  assert.deepEqual(home.matchTemplates('   ', zh), []);
  assert.ok(home.matchTemplates('对账', zh, 2).length <= 2);
});

test('signed-in homepage matches Korean workspace roles by name and inflected Hangul queries', async () => {
  window.history.replaceState(null, '', '/#/?ws=ws1&view=market');
  sessionStorage.clear();
  setLocale('ko-KR', { persist: false });
  const ws = { id: 'ws1', name: '팀', role: 'owner', version: 1 };
  const template = {
    ...publicOfficialFixtures[0], id: 'ws-minutes', scope: 'workspace', builtin_key: '', card: {},
    content: { ...publicOfficialFixtures[0].content, name: '회의록 담당자', role: '결정 사항 기록' },
  };
  const m = await mount(async url => {
    const u = String(url);
    if (u.endsWith('/me')) return Response.json({ user: { id: 'u1', name: 'Kim', email: 'user@example.test', email_verified: true }, workspaces: [ws] });
    if (u.includes('/workspaces?')) return Response.json({ items: [ws], total: 1 });
    if (u.includes('/agent-templates?')) return Response.json({ items: [template], total: 1, page: 1, page_size: 50 });
    if (u === '/home-media/manifest.json') return Response.json(manifest);
    return Response.json({ items: [], total: 0 });
  });
  try {
    const input = m.host.querySelector('textarea');
    for (const query of ['회의록 담당자', '회의록을 작성해 주세요'.normalize('NFD')]) {
      input.value = query;
      input.dispatchEvent(new window.Event('input', { bubbles: true }));
      await nextTick();
      button(m.host, 'AI 직원 찾기').click();
      await nextTick();
      assert.equal(m.host.querySelector('.match-list .match-text strong')?.textContent, template.content.name);
    }
  } finally {
    await m.cleanup();
    setLocale('zh-CN', { persist: false });
  }
});

test('media manifest keeps valid local entries and drops hotlinks or unknown actions', () => {
  const parsed = home.parseHomeMedia(manifest);
  assert.equal(parsed.rows.length, 2);
  assert.ok(parsed.rows.flat().every(tile => tile.src.startsWith('/home-media/') && tile.label['zh-CN'] && tile.label['en-US']));
  assert.ok(parsed.gallery.length > 0);

  const dirty = home.parseHomeMedia({
    rows: [[
      { id: 'ok', src: '/home-media/a.webp', label: { 'zh-CN': '甲', 'en-US': 'A' }, action: { type: 'scenario', target: 'meeting' } },
      { id: 'remote', src: 'https://www.runninghub.cn/banner.webp', label: { 'en-US': 'Remote' } },
      { id: 'protocol-relative', src: '//cdn.example.com/x.webp', label: { 'en-US': 'X' } },
      { id: 'bad-action', src: '/home-media/b.webp', label: { 'en-US': 'B' }, action: { type: 'navigate', target: 'javascript:alert(1)' } },
      { id: 'no-label', src: '/home-media/c.webp' },
    ]],
    gallery: [{ id: 'g', src: 'http://evil.test/x.png', title: { 'en-US': 'x' }, caption: { 'en-US': 'y' } }],
  });
  assert.deepEqual(dirty.rows[0].map(tile => tile.id), ['ok', 'bad-action']);
  assert.equal(dirty.rows[0][1].action, undefined);
  assert.deepEqual(dirty.gallery, []);
  assert.deepEqual(home.parseHomeMedia(null), { rows: [], gallery: [] });
});

test('template covers follow the wall tile that links to the template', () => {
  const media = home.parseHomeMedia(manifest);
  assert.equal(home.templateCover(media, { key: 'release-assistant', id: 'x' }), '/home-media/court.webp');
  const fallback = home.templateCover(media, { key: '', id: 'workspace-template-1' });
  assert.equal(fallback, home.templateCover(media, { key: '', id: 'workspace-template-1' }));
  assert.ok(fallback.startsWith('/home-media/'));
});

test('pre-sign-in intent is read once, validated, cleared, and expires', () => {
  const now = Date.now();
  home.saveHomeIntent({ kind: 'task', prompt: '  整理周报  ', templateKey: 'release-assistant' }, now);
  assert.deepEqual(home.takeHomeIntent(now + 1000), { kind: 'task', prompt: '整理周报', templateKey: 'release-assistant' });
  assert.equal(home.takeHomeIntent(now + 2000), undefined, 'intent must be consumed');
  const prompt = 'a'.repeat(1999) + '📊\nKeep this final instruction.';
  home.saveHomeIntent({ kind: 'task', prompt, templateKey: 'business-analyst' }, now);
  assert.deepEqual(home.takeHomeIntent(now), { kind: 'task', prompt, templateKey: 'business-analyst' });
  for (const invalid of ['   ', 42, null]) {
    sessionStorage.setItem('kiko:home-intent', JSON.stringify({ kind: 'task', prompt: invalid, at: now }));
    assert.equal(home.takeHomeIntent(now), undefined);
  }
  home.saveHomeIntent({ kind: 'hire', templateKey: 'business-analyst' }, now);
  home.clearHomeIntent();
  assert.equal(home.takeHomeIntent(now + 1000), undefined, 'cleared intent must not survive');
  home.saveHomeIntent({ kind: 'hire', templateId: 'tpl-cloud-only' }, now);
  assert.deepEqual(home.takeHomeIntent(now + 1000), { kind: 'hire', templateId: 'tpl-cloud-only' });
  home.saveHomeIntent({ kind: 'hire', templateId: 'tpl-ba', templateKey: 'business-analyst' }, now);
  assert.deepEqual(home.takeHomeIntent(now + 1000), { kind: 'hire', templateId: 'tpl-ba', templateKey: 'business-analyst' });
  home.saveHomeIntent({ kind: 'hire', templateKey: 'business-analyst' }, now);
  assert.equal(home.takeHomeIntent(now + 31 * 60 * 1000), undefined, 'stale intent must expire');
  sessionStorage.setItem('kiko:home-intent', JSON.stringify({ kind: 'scenario', scenario: 'unknown', at: now }));
  assert.equal(home.takeHomeIntent(now), undefined);
});

test('signed-out visitors on / see the shared homepage, keep their choice through sign-up, and deep links still open auth', async () => {
  window.history.replaceState(null, '', '/#/?ws=ws1&view=settings');
  sessionStorage.clear();
  setLocale('zh-CN', { persist: false });
  let signedIn = false;
  const ws = { id: 'ws1', name: '增长团队', description: '', role: 'owner', version: 1 };
  const user = { id: 'u1', name: '王总', email: 'boss@example.test', is_platform_admin: false, email_verified: true };
  const requested = [];
  const fetchImpl = async (url, init = {}) => {
    const u = String(url);
    requested.push(u);
    if (u.endsWith('/me')) return signedIn ? Response.json({ user }) : Response.json({ error: { code: 'unauthenticated', message: 'unauthenticated' } }, { status: 401 });
    if (u.endsWith('/auth/options')) return Response.json({ password_registration_enabled: true, email_code_enabled: false, registration_verification_required: false });
    if (u.endsWith('/auth/registrations') && init.method === 'POST') { signedIn = true; return Response.json({ user, workspaces: [ws] }); }
    if (u.endsWith('/workspaces/ws1')) return Response.json(ws);
    if (u.includes('/workspaces?')) return Response.json({ items: [ws], total: 1, page: 1, page_size: 50 });
    if (u.includes('/public/official-agent-templates')) return servePublicOfficial(u);
    if (u.includes('/official-agent-templates')) return Response.json({ items: [], total: 0, page: 1, page_size: 50 });
    if (u.includes('/agent-templates')) return Response.json({ items: [], total: 0, page: 1, page_size: 50 });
    if (u.includes('/agents?')) return Response.json({ items: [], total: 0, page: 1, page_size: 20 });
    if (u.includes('/assistant')) return Response.json({ pending: false, cards: [] });
    if (u.includes('/human-requests/summary')) return Response.json({ pending: 0 });
    if (u === '/home-media/manifest.json') return Response.json(manifest);
    return Response.json({ items: [], total: 0 });
  };

  // Deep link to another view keeps opening AuthView directly so the destination survives sign-in.
  let m = await mount(fetchImpl);
  try {
    await wait();
    assert.equal(m.host.querySelector('.kiko-home'), null, 'deep link does not mount guest homepage');
    assert.ok(m.host.querySelector('form'), 'deep link keeps the auth form');
  } finally {
    await m.cleanup();
  }

  requested.length = 0;
  window.history.replaceState(null, '', '/');
  m = await mount(fetchImpl);
  try {
    await wait();
    assert.equal(m.host.querySelector('h1')?.textContent.trim(), '工作群里的 AI 员工');
    assert.equal(m.host.querySelector('.roles')?.getAttribute('aria-label'), '热门 AI 员工');
    assert.equal(m.host.querySelector('#home-templates'), null, 'full template grid moved out of / onto /employees');
    assert.match(m.host.textContent, /经营数据分析师/);
    assert.match(m.host.textContent, /看看 KIKO 怎么处理这些工作/);
    assert.ok(m.host.querySelector('.landing .deck'), '/ opens the employee badge carousel');
    assert.match(m.host.querySelector('.pitch')?.textContent, /数据分析师核对销售额/);
    assert.deepEqual([...m.host.querySelectorAll('.landing .integrations strong')].map(el => el.textContent.trim()),
      ['飞书', '钉钉', '企业微信', 'GitHub', 'MCP']);
    assert.equal(m.host.querySelector('.composer-hint'), null, 'composer keeps the keyboard shortcut hint removed');
    assert.doesNotMatch(m.host.textContent, /Enter 发送|Shift \+ Enter/);
    const orbitCards = [...m.host.querySelectorAll('.orbit-card')];
    assert.equal(orbitCards.length, 5, 'the carousel shows five distinct employees at a time');
    assert.equal(new Set(orbitCards.map(card => card.querySelector('img').src)).size, 5);
    assert.ok(orbitCards.every(card => card.querySelector('img').src.endsWith('.webp')));
    orbitCards[0].dispatchEvent(new window.MouseEvent('mouseenter'));
    await nextTick();
    assert.equal(m.host.querySelectorAll('.deck img[src$=".gif"]').length, 1);
    orbitCards[1].dispatchEvent(new window.MouseEvent('mouseenter'));
    await nextTick();
    assert.equal(m.host.querySelector('.deck img[src$=".gif"]'), orbitCards[1].querySelector('img'));
    assert.equal(m.host.querySelectorAll('.deck img[src$=".gif"]').length, 1);
    orbitCards[1].dispatchEvent(new window.MouseEvent('mouseleave'));
    await nextTick();
    assert.equal(m.host.querySelectorAll('.deck img[src$=".gif"]').length, 0);
    assert.equal(m.host.querySelectorAll('.mq-tile').length, 0, 'horizontal scrolling marquee is replaced');
    assert.ok(orbitCards.every(card => button(card, '招聘我')), 'every employee card exposes a 招聘我 button below it');
    assert.equal(angelUrl('zh-CN'), '/angel/');
    assert.equal(angelUrl('zh-TW'), '/zh-tw/angel/');
    assert.equal(angelUrl('en-US'), '/en/angel/');
    assert.equal(angelUrl('ko-KR'), '/ko/angel/');
    assert.equal(angelUrl('ja-JP'), '/ja/angel/');
    assert.equal(angelUrl('vi-VN'), '/vi/angel/');
    assert.equal(angelUrl('ar-SA'), '/ar/angel/');
    const guestHeaderNav = [...m.host.querySelectorAll('.header-nav--guest .nav-item')];
    assert.deepEqual(
      guestHeaderNav.map(el => el.textContent.trim()),
      ['AI 员工', '产品介绍', '文档', '博客', '天使企业'],
      'guest header exposes the 5 unified top-level channels without in-page scroll anchors',
    );
    assert.equal(m.host.querySelector('.home-header a[href="/about/"]')?.textContent.trim(), '产品介绍');
    assert.equal(m.host.querySelector('.home-header a[href="/docs/"]')?.textContent.trim(), '文档');
    assert.equal(m.host.querySelector('.home-header a[href="/blog/"]')?.textContent.trim(), '博客');
    assert.equal(m.host.querySelector('.home-header a[href="/angel/"]')?.textContent.trim(), '天使企业');
    assert.equal(m.host.querySelector('.home-header a[href="https://github.com/unrealm-ai/kikonow"]')?.textContent.trim(), 'GitHub');

    const footerLinks = [...m.host.querySelectorAll('.home-footer nav a')];
    assert.deepEqual(
      footerLinks.slice(0, 6).map(a => [a.textContent.trim(), a.getAttribute('href')]),
      [
        ['AI 员工', '/employees'],
        ['产品介绍', '/about/'],
        ['文档', '/docs/'],
        ['博客', '/blog/'],
        ['天使企业', '/angel/'],
        ['GitHub', 'https://github.com/unrealm-ai/kikonow'],
      ],
      'guest footer exposes all unified site channels in Chinese',
    );

    // Guest mobile menu exposes all 5 nav channels + GitHub link and closes cleanly on Escape.
    const guestMenuTrigger = m.host.querySelector('[data-testid="home-guest-menu-trigger"]');
    assert.ok(guestMenuTrigger, 'guest mobile menu trigger exists');
    guestMenuTrigger.click();
    await wait();
    const guestMobileMenu = m.host.querySelector('[data-testid="home-guest-menu"]');
    assert.ok(guestMobileMenu, 'guest mobile dropdown opens');
    assert.deepEqual(
      [...guestMobileMenu.querySelectorAll('button, a')].map(el => el.textContent.trim()),
      ['AI 员工', '产品介绍', '文档', '博客', '天使企业', 'GitHub'],
    );
    document.dispatchEvent(new window.KeyboardEvent('keydown', { key: 'Escape', bubbles: true }));
    await wait();
    assert.equal(m.host.querySelector('[data-testid="home-guest-menu"]'), null, 'Escape closes guest mobile dropdown');

    assert.ok(requested.some(url => url.includes('/public/official-agent-templates')), 'guests load live public official templates');
    assert.ok(!requested.some(url => !url.includes('/public/') && url.includes('agent-templates')), 'guests must not call authenticated template APIs');

    // The static demo approves locally without any request.
    const before = requested.length;
    button(m.host, '批准同城加急换货').click();
    await wait();
    assert.match(m.host.textContent, /已按授权续跑完成/);
    assert.equal(requested.length, before);

    // Clicking 免费开始 opens the floating auth modal in place on / without navigating to /register.
    button(m.host, '免费开始').click();
    await wait();
    assert.equal(window.location.pathname, '/', 'header signup keeps the user on /');
    assert.ok(m.host.querySelector('.kiko-home.is-guest'), 'homepage stays mounted behind the floating auth modal');
    const signupModal = document.querySelector('[data-testid="home-auth-modal"]');
    assert.ok(signupModal, 'floating auth modal opens on signup CTA');
    assert.match(signupModal.textContent, /创建企业协同账号/);
    assert.equal(signupModal.querySelector('.auth-subtitle'), null, 'floating auth modal omits redundant subtitle');
    assert.equal(signupModal.querySelector('[data-testid="home-auth-context-hint"]'), null, 'floating auth modal omits redundant context hint');

    // Pressing Escape dismisses the modal without leaving /.
    window.dispatchEvent(new window.KeyboardEvent('keydown', { key: 'Escape', bubbles: true }));
    await wait();
    assert.equal(document.querySelector('[data-testid="home-auth-modal"]'), null, 'Escape closes the floating auth modal');

    // Clicking 登录 opens the floating auth modal on the login tab.
    button(m.host, '登录').click();
    await wait();
    assert.equal(window.location.pathname, '/', 'header login keeps the user on /');
    const loginModal = document.querySelector('[data-testid="home-auth-modal"]');
    assert.ok(loginModal, 'floating auth modal opens on login CTA');
    assert.match(loginModal.textContent, /登录到工作区/);
    loginModal.querySelector('[data-testid="home-auth-modal-close"]').click();
    await wait();
    assert.equal(document.querySelector('[data-testid="home-auth-modal"]'), null);

    // Matching as a guest opens the floating auth modal directly on /.
    const composerBtn = button(m.host, '匹配 AI 员工');
    assert.ok(composerBtn, 'composer submit button exists');
    composerBtn.click();
    await wait();
    assert.equal(window.location.pathname, '/', 'composer submit keeps the user on /');
    assert.ok(document.querySelector('[data-testid="home-auth-modal"]'), 'composer submit opens the floating auth modal');
    document.querySelector('[data-testid="home-auth-modal-backdrop"]').click();
    await wait();
    assert.equal(document.querySelector('[data-testid="home-auth-modal"]'), null, 'clicking backdrop closes modal');

    // Clicking a quick task chip previews matched employees locally without popping the modal yet.
    button(m.host, '核对销售表').click();
    await wait();
    assert.equal(document.querySelector('[data-testid="home-auth-modal"]'), null, 'quick task chip previews locally');
    assert.match(m.host.textContent, /推荐的 AI 员工/);

    // Dismissing a work-triggered modal clears the queued intent so it does not leak into a later login.
    const orbitCard = orbitCards.find(el => el.textContent.includes('经营数据分析师'));
    const hireButton = button(orbitCard, '招聘我');
    assert.ok(hireButton, 'orbital employee card exposes a 招聘我 button');
    hireButton.click();
    await wait();
    assert.equal(window.location.pathname, '/', 'clicking 招聘我 stays on /');
    const hireModal = document.querySelector('[data-testid="home-auth-modal"]');
    assert.ok(hireModal, 'clicking 招聘我 opens floating auth modal');
    assert.equal(hireModal.querySelector('[data-testid="home-auth-context-hint"]'), null);
    assert.equal(JSON.parse(sessionStorage.getItem('kiko:home-intent') || '{}').templateKey, 'business-analyst', 'clicking 招聘我 queues the selected template intent');
    hireModal.querySelector('[data-testid="home-auth-modal-close"]').click();
    await wait();
    assert.equal(home.takeHomeIntent(), undefined, 'dismissing floating auth modal clears saved intent');

    // Opening the template drawer from a hot portrait card and clicking 登录后用此模板创建 opens the modal above the drawer; Escape closes only the modal.
    m.host.querySelector('#home-hot-rail .portrait').click();
    await wait();
    assert.ok(document.querySelector('.home-drawer-root.open'), 'template drawer opens');
    button(document.querySelector('.home-drawer-root'), '登录后用此模板创建').click();
    await wait();
    assert.ok(document.querySelector('[data-testid="home-auth-modal"]'), 'drawer action opens floating auth modal');
    window.dispatchEvent(new window.KeyboardEvent('keydown', { key: 'Escape', bubbles: true }));
    await wait();
    assert.equal(document.querySelector('[data-testid="home-auth-modal"]'), null, 'Escape closes modal');
    assert.ok(document.querySelector('.home-drawer-root.open'), 'template drawer remains open after closing modal');
    document.querySelector('.home-drawer-root .close').click();
    await wait();

    // Completing registration in the floating auth modal transitions directly into the signed-in homepage on /.
    hireButton.click();
    await wait();
    const modal = document.querySelector('[data-testid="home-auth-modal"]');
    assert.ok(modal, 'floating auth modal reopens on 招聘我');
    assert.match(modal.textContent, /创建账号/);
    const form = modal.querySelector('form input[autocomplete=name]').closest('form');
    const set = (sel, val) => { const el = form.querySelector(sel); assert.ok(el, sel); el.value = val; el.dispatchEvent(new window.Event('input', { bubbles: true })); };
    set('input[autocomplete=name]', '王总');
    set('input[type=email]', 'boss@example.test');
    set('input[type=password]', 'StrongPass123!');
    form.dispatchEvent(new window.Event('submit', { bubbles: true, cancelable: true }));
    await wait(160);
    assert.equal(document.querySelector('[data-testid="home-auth-modal"]'), null, 'modal closes after registration');
    assert.equal(window.location.pathname, '/', 'registration from floating modal stays on /');
    assert.ok(m.host.querySelector('.kiko-home:not(.is-guest)'), 'signed-in member lands directly on the / homepage');
  } finally {
    await m.cleanup();
  }
});

test('guest typing a task and signing in via the floating modal restores matched templates in place on /', async () => {
  window.history.replaceState(null, '', '/');
  sessionStorage.clear();
  setLocale('zh-CN', { persist: false });
  let signedIn = false;
  const ws = { id: 'ws1', name: '增长团队', description: '', role: 'owner', version: 1 };
  const user = { id: 'u1', name: '李总', email: 'li@example.test', is_platform_admin: false, email_verified: true };
  const official = {
    id: 'tpl-ba', builtin_key: 'business-analyst', scope: 'official', version: 1, sequence: 1, template_version_id: 'v1', latest_version_id: 'v1',
    published_version_id: 'v1', has_unpublished_changes: false, is_listed: true, recommended_rank: 60, status: 'published', published_at: null,
    content: { schema_version: 1, name: '经营数据分析师', avatar: 'cn-v2-01', role: '销售表汇总与对账，输出晨会结论', category: 'analytics', industry: 'retail', tags: ['数据分析'],
      audience: '经营负责人', deliverables: '销售表对账与晨会结论', model_requirements: '', instruction_template: '', parameters: [], packages: [], resource_refs: [],
      examples: [{ key: 'first', title: '首次试用', text: '销售表对账', output: '结论', package_keys: [] }] },
  };
  const m = await mount(async (url, init = {}) => {
    const u = String(url);
    if (u.endsWith('/me')) return signedIn ? Response.json({ user }) : Response.json({ error: { code: 'unauthenticated', message: 'unauthenticated' } }, { status: 401 });
    if (u.endsWith('/auth/options')) return Response.json({ password_registration_enabled: true, email_code_enabled: false, registration_verification_required: false });
    if (u.endsWith('/auth/sessions') && init.method === 'POST') { signedIn = true; return Response.json({ user, workspaces: [ws] }); }
    if (u.endsWith('/workspaces/ws1')) return Response.json(ws);
    if (u.includes('/workspaces?')) return Response.json({ items: [ws], total: 1, page: 1, page_size: 50 });
    if (u.includes('/official-agent-templates')) return Response.json({ items: [official], total: 1, page: 1, page_size: 50 });
    if (u.includes('/agent-templates')) return Response.json({ items: [], total: 0, page: 1, page_size: 50 });
    if (u.includes('/agents?')) return Response.json({ items: [], total: 0, page: 1, page_size: 20 });
    if (u.includes('/assistant')) return Response.json({ pending: false, cards: [] });
    if (u.includes('/human-requests/summary')) return Response.json({ pending: 0 });
    if (u.includes('/referral-settings')) return Response.json({ enabled: false, version: 0 });
    if (u === '/home-media/manifest.json') return Response.json(manifest);
    return Response.json({ items: [], total: 0 });
  });
  try {
    await wait();
    const textarea = m.host.querySelector('textarea');
    const prompt = '订单号,金额\n' + 'ABC,123\n'.repeat(260) + '📊 把 3 份销售表对账并出晨会结论';
    textarea.value = prompt;
    textarea.dispatchEvent(new window.Event('input', { bubbles: true }));
    await wait();

    const submitBtn = button(m.host, '匹配 AI 员工');
    submitBtn.click();
    await wait();
    assert.equal(window.location.pathname, '/', 'submitting composer stays on /');
    const modal = document.querySelector('[data-testid="home-auth-modal"]');
    assert.ok(modal, 'floating auth modal opens with task context');
    assert.equal(modal.querySelector('[data-testid="home-auth-context-hint"]'), null);
    assert.equal(JSON.parse(sessionStorage.getItem('kiko:home-intent') || '{}').kind, 'task', 'submitting composer queues the task intent');

    // Switch to the Login tab inside the floating modal and sign in.
    const loginTab = [...modal.querySelectorAll('[role="tab"], .n-tabs-tab')].find(el => el.textContent.trim() === '登录');
    assert.ok(loginTab, 'login tab exists in floating auth modal');
    loginTab.click();
    await wait();

    const loginForm = modal.querySelector('form#kiko-login-form');
    assert.ok(loginForm, 'password login form renders inside floating modal');
    const emailInput = loginForm.querySelector('input#kiko-login-email');
    const passInput = loginForm.querySelector('input#kiko-login-password');
    emailInput.value = 'li@example.test';
    emailInput.dispatchEvent(new window.Event('input', { bubbles: true }));
    passInput.value = 'StrongPass123!';
    passInput.dispatchEvent(new window.Event('input', { bubbles: true }));
    loginForm.dispatchEvent(new window.Event('submit', { bubbles: true, cancelable: true }));
    await wait(160);

    assert.equal(document.querySelector('[data-testid="home-auth-modal"]'), null, 'modal closes after login');
    assert.equal(window.location.pathname, '/');
    assert.ok(m.host.querySelector('.kiko-home:not(.is-guest)'), 'user stays directly on signed-in homepage');
    assert.equal(m.host.querySelector('textarea').value, prompt, 'the entire pasted task is restored after login');
    assert.match(m.host.querySelector('.match')?.textContent || '', /经营数据分析师/, 'matched server template populates once loaded');
  } finally {
    await m.cleanup();
  }
});

test('signed-in members on / get workspace data, restored work, and view=templates management', async () => {
  window.history.replaceState(null, '', '/#/?ws=ws1&view=market');
  sessionStorage.clear();
  setLocale('zh-CN', { persist: false });
  home.saveHomeIntent({ kind: 'task', prompt: '把这周的工单整理成周报' });
  const official = {
    id: 'tpl-1', builtin_key: 'release-assistant', scope: 'official', version: 1, sequence: 1, template_version_id: 'v1', latest_version_id: 'v1',
    published_version_id: 'v1', has_unpublished_changes: false, is_listed: true, recommended_rank: 10, status: 'published', published_at: null,
    content: { schema_version: 1, name: '研发交付助理', avatar: 'cn-v2-06', role: '交付 PR 评审与发布周报', category: 'software_delivery', industry: 'software', tags: ['代码研发'],
      audience: '研发负责人', deliverables: '变更摘要、发布周报', model_requirements: '', instruction_template: '', parameters: [], packages: [], resource_refs: [],
      examples: [{ key: 'first', title: '首次试用', text: '整理本周周报', output: '待验证：大表导出', package_keys: [] }] },
  };
  let signedIn = true;
  const fetchImpl = async (url, init = {}) => {
    const u = String(url);
    if (u.endsWith('/auth/logout') || (u.endsWith('/auth/sessions/current') && init.method === 'DELETE')) { signedIn = false; return Response.json({ ok: true }); }
    if (u.endsWith('/me')) return signedIn
      ? Response.json({ user: { id: 'u1', name: '王总', email: 'boss@example.test', is_platform_admin: false, email_verified: true }, workspaces: [{ id: 'ws1', name: '增长团队', description: '', role: 'owner', version: 1 }] })
      : Response.json({ error: { code: 'unauthenticated', message: 'unauthenticated' } }, { status: 401 });
    if (u.endsWith('/auth/options')) return Response.json({ password_registration_enabled: true, email_code_enabled: false, registration_verification_required: false });
    if (u.includes('/workspaces?')) return Response.json({ items: [{ id: 'ws1', name: '增长团队', description: '', role: 'owner', version: 1 }], total: 1, page: 1, page_size: 50 });
    if (u.includes('/official-agent-templates')) return Response.json({ items: [official], total: 1, page: 1, page_size: 50 });
    if (u.includes('/agent-templates')) return Response.json({ items: [], total: 0, page: 1, page_size: 50 });
    if (u.includes('/agents?')) return Response.json({ items: [{ id: 'a1', name: '周报助手', role: '整理周报', avatar: 'cn-v2-07', enabled: true, card_resources: { channels: [], package_count: 0, trigger_count: 0 } }], total: 1, page: 1, page_size: 20, status_counts: { enabled: 1, disabled: 0 } });
    if (u === '/home-media/manifest.json') return Response.json(manifest);
    if (u.includes('/assistant')) return Response.json({ pending: false, cards: [] });
    if (u.includes('/human-requests/summary')) return Response.json({ pending: 2 });
    if (u.includes('/referral-settings')) return Response.json({ enabled: false, version: 0 });
    return Response.json({ items: [], total: 0 });
  };
  const m = await mount(fetchImpl);
  try {
    await wait(120);
    assert.match(m.host.textContent, /王总，今天把哪件工作交给 AI 团队？/);
    assert.match(m.host.textContent, /研发交付助理/);
    assert.match(m.host.textContent, /周报助手/);
    assert.ok(m.host.querySelector('.d2-main-content.is-immersive-home'), 'homepage takes over the shell on /');
    assert.equal(m.host.querySelector('textarea').value, '把这周的工单整理成周报', 'work typed before sign-in is restored');
    assert.match(m.host.textContent, /推荐的 AI 员工/);

    // Template management moves to view=templates (AgentMarketView) inside the workbench shell.
    button(m.host, '模板管理').click();
    await wait(100);
    assert.equal(window.location.pathname, '/');
    assert.match(window.location.hash, /view=templates/);
    assert.equal(m.host.querySelector('.d2-main-content.is-immersive-home'), null);
    assert.equal(m.host.querySelector('.kiko-home'), null);
    assert.equal(m.host.querySelector('.market-section-title')?.textContent, 'AI 员工市场');

    // Navigating back to view=market returns to the unified homepage.
    window.history.replaceState(null, '', '/#/?ws=ws1&view=market');
    window.dispatchEvent(new window.Event('hashchange'));
    await wait(100);
    assert.ok(m.host.querySelector('.kiko-home:not(.is-guest)'));

    // Signing out routes cleanly to /login.
    m.host.querySelector('.avatar-btn').click();
    await wait();
    button(m.host, '退出登录').click();
    await wait(100);
    assert.equal(window.location.pathname, '/login');
    assert.ok(m.host.querySelector('form'));
  } finally {
    await m.cleanup();
  }
});

test('invitation acceptance and switching accounts cannot run concurrently', async () => {
  window.history.replaceState(null, '', '/invite/sample-invite');
  sessionStorage.clear();
  setLocale('zh-CN', { persist: false });
  const workspace = { id: 'own', name: '原团队', role: 'owner', version: 1 };
  const user = { id: 'u1', name: '陈总', email: 'member@example.test', email_verified: true };
  let finishJoin, finishLogout;
  let joins = 0, logouts = 0;
  const m = await mount(async (url, init = {}) => {
    if (url.endsWith('/me')) return Response.json({ user });
    if (url.includes('/workspaces?')) return Response.json({ items: [workspace], total: 1 });
    if (url.endsWith('/invitations/sample-invite')) return Response.json({ status: 'valid', kind: 'link', workspace_name: '受邀团队' });
    if (url.endsWith('/invitations/sample-invite/accept')) {
      joins++;
      return new Promise(resolve => { finishJoin = resolve; });
    }
    if (init.method === 'DELETE') {
      logouts++;
      return new Promise(resolve => { finishLogout = resolve; });
    }
    return Response.json({ items: [], total: 0 });
  });
  try {
    assert.equal(joins, 1);
    button(m.host, '切换账号').click();
    await wait();
    assert.equal(logouts, 0, 'a pending join must not sign out the account it belongs to');

    finishJoin(Response.json({ error: { code: 'unavailable', message: '稍后重试' } }, { status: 503 }));
    await wait();
    button(m.host, '切换账号').click();
    await wait();
    assert.equal(logouts, 1);
    button(m.host, '重试加入').click();
    await wait();
    assert.equal(joins, 1, 'the outgoing account must not submit another join');
    assert.equal(button(m.host, '进入自己的工作区').disabled, true);

    finishLogout(Response.json({ error: { code: 'unavailable', message: '退出失败' } }, { status: 503 }));
    await wait();
    assert.equal(button(m.host, '重试加入').disabled, false);
    button(m.host, '切换账号').click();
    await wait();
    assert.equal(logouts, 2);
    finishLogout(Response.json({ ok: true }));
    await wait();
    assert.match(m.host.textContent, /受邀团队/);
    assert.ok(button(m.host, '登录或注册后加入'));
  } finally {
    await m.cleanup();
    window.history.replaceState(null, '', '/');
  }
});

test('signed-in mobile navigation exposes the assistant only when available and closes on selection', async () => {
  setLocale('en-US', { persist: false });
  const assistantAgentId = ref();
  let opened = 0;
  const workspaces = Array.from({ length: 25 }, (_, i) => ({ id: String(i), name: `Team ${i}` }));
  const host = document.createElement('div');
  const app = createApp(() => h(HomeTopBar, {
    active: 'home', guest: false, theme: 'light', workspaces, currentWorkspace: workspaces[0],
    assistantAgentId: assistantAgentId.value, onOpenAssistant: () => { opened++; },
  }));
  app.mount(host);
  try {
    const avatar = host.querySelector('.avatar-btn');
    avatar.click();
    await nextTick();
    const menu = host.querySelector('.menu-mobile');
    assert.ok(button(menu, 'Team 24'));
    assert.equal(button(menu, 'KIKO Assistant'), undefined);

    assistantAgentId.value = 'assistant-1';
    await nextTick();
    const shortcut = button(menu, 'KIKO Assistant');
    assert.ok(shortcut, 'mobile menu includes the assistant when available');
    shortcut.click();
    await nextTick();
    assert.equal(opened, 1);
    assert.equal(avatar.getAttribute('aria-expanded'), 'false');
    assert.equal(host.querySelector('.menu-mobile'), null);
  } finally {
    app.unmount();
    setLocale('zh-CN', { persist: false });
  }
});

test('homepage copy switches to English without reloading', async () => {
  window.history.replaceState(null, '', '/');
  sessionStorage.setItem('kiko:home-perk-dismissed', '1');
  setLocale('zh-CN', { persist: false });
  const m = await mount(async url => {
    const u = String(url);
    if (u.endsWith('/me')) return Response.json({ error: { code: 'unauthenticated', message: 'unauthenticated' } }, { status: 401 });
    if (u.endsWith('/auth/options')) return Response.json({ password_registration_enabled: true, email_code_enabled: false, registration_verification_required: false });
    if (u.includes('/public/official-agent-templates')) return servePublicOfficial(u);
    if (u === '/home-media/manifest.json') return Response.json(manifest);
    return Response.json({});
  });
  try {
    setLocale('en-US', { persist: false });
    await wait();
    assert.equal(m.host.querySelector('h1')?.textContent.trim(), 'AI teammates in your group chat');
    assert.equal(m.host.querySelector('.integrations')?.getAttribute('href'), '/en/docs/skills-and-mcp/');
    assert.equal(m.host.querySelector('.faq summary')?.textContent, 'What can KIKO AI employees do?');
    const analyst = m.host.querySelector('.deck button[title="Business Data Analyst"]');
    assert.equal(analyst?.querySelector('strong')?.textContent, 'Data Analyst');
    assert.match(analyst?.getAttribute('aria-label'), /Business Data Analyst/);
    assert.ok([...m.host.querySelectorAll('.orbit-card')].every(card => button(card, 'Hire me')), 'orbital hire buttons switch to English');
    assert.deepEqual(
      [...m.host.querySelectorAll('.header-nav--guest .nav-item')].map(el => el.textContent.trim()),
      ['AI Employees', 'Product', 'Docs', 'Blog', 'Angel Program'],
      'English guest header switches all 5 unified channels cleanly',
    );
    assert.equal(m.host.querySelector('.home-header a[href="/en/"]')?.textContent.trim(), 'Product');
    assert.equal(m.host.querySelector('.home-header a[href="/en/docs/"]')?.textContent.trim(), 'Docs');
    assert.equal(m.host.querySelector('.home-header a[href="/en/blog/"]')?.textContent.trim(), 'Blog');
    assert.equal(m.host.querySelector('.home-header a[href="/en/angel/"]')?.textContent.trim(), 'Angel Program');
    assert.deepEqual(
      [...m.host.querySelectorAll('.home-footer nav a')].slice(0, 6).map(a => [a.textContent.trim(), a.getAttribute('href')]),
      [
        ['AI Employees', '/employees?lang=en'],
        ['Product', '/en/'],
        ['Docs', '/en/docs/'],
        ['Blog', '/en/blog/'],
        ['Angel Program', '/en/angel/'],
        ['GitHub', 'https://github.com/unrealm-ai/kikonow'],
      ],
      'English footer points to localized channels including /employees?lang=en and /en/angel/',
    );
    assert.doesNotMatch(m.host.textContent, /工作群里的/);
    assert.equal(m.host.querySelector('.composer-hint'), null, 'English composer omits the keyboard shortcut hint');
    assert.doesNotMatch(m.host.textContent, /Enter to send|Shift \+ Enter/);

    button(m.host, 'Start free').click();
    await wait();
    const modal = document.querySelector('[data-testid="home-auth-modal"]');
    assert.ok(modal, 'English signup button opens floating auth modal');
    assert.match(modal.textContent, /Create workspace account/);
    assert.equal(modal.querySelector('.auth-subtitle'), null);
    assert.equal(modal.querySelector('[data-testid="home-auth-context-hint"]'), null);
    assert.equal(/[\u4e00-\u9fff]/.test(modal.textContent), false, 'English floating auth modal contains no Chinese text');
    modal.querySelector('[data-testid="home-auth-modal-close"]').click();
    await wait();

    // Verify localized header/footer URLs across zh-TW, ko-KR, ja-JP, ar-SA (RTL), and vi-VN.
    for (const [code, langQuery, prefix, expectedDir] of [
      ['zh-TW', 'zh-tw', '/zh-tw', 'ltr'],
      ['ko-KR', 'ko', '/ko', 'ltr'],
      ['ja-JP', 'ja', '/ja', 'ltr'],
      ['ar-SA', 'ar', '/ar', 'rtl'],
      ['vi-VN', 'vi', '/vi', 'ltr'],
    ]) {
      setLocale(code, { persist: false });
      await wait();
      assert.equal(document.documentElement.dir, expectedDir, `${code} sets document dir=${expectedDir}`);
      assert.ok(m.host.querySelector(`.home-header a[href="${prefix}/"]`), `${code} header product link -> ${prefix}/`);
      assert.ok(m.host.querySelector(`.home-header a[href="${prefix}/docs/"]`), `${code} header docs link -> ${prefix}/docs/`);
      assert.ok(m.host.querySelector(`.home-header a[href="${prefix}/blog/"]`), `${code} header blog link -> ${prefix}/blog/`);
      assert.ok(m.host.querySelector(`.home-header a[href="${prefix}/angel/"]`), `${code} header angel link -> ${prefix}/angel/`);
      assert.ok(
        m.host.querySelector(`.home-footer a[href="/employees?lang=${langQuery}"]`),
        `${code} footer employees link -> /employees?lang=${langQuery}`,
      );
      assert.ok(m.host.querySelector(`.home-footer a[href="${prefix}/angel/"]`), `${code} footer angel link -> ${prefix}/angel/`);
    }
  } finally {
    setLocale('zh-CN', { persist: false });
    await m.cleanup();
  }
});

test('previewing a role without a published template preserves the guest task when opening sign-in', async () => {
  window.history.replaceState(null, '', '/');
  sessionStorage.clear();
  setLocale('zh-CN', { persist: false });
  const m = await mount(async url => {
    const u = String(url);
    if (u.endsWith('/me')) return Response.json({ error: { code: 'unauthenticated' } }, { status: 401 });
    if (u.includes('/public/official-agent-templates')) return servePublicOfficial(u, []);
    if (u === '/home-media/manifest.json') return Response.json(manifest);
    return Response.json({});
  });
  try {
    const input = m.host.querySelector('.composer textarea');
    const finance = m.host.querySelector('.deck button[title="财务对账助理"]');
    const legal = m.host.querySelector('.deck button[title="合同初审助理"]');
    assert.ok(input && finance && legal);
    finance.click();
    await nextTick();
    const financeSuggestion = input.value;
    assert.match(financeSuggestion, /财务对账助理/);
    legal.click();
    await nextTick();
    assert.match(input.value, /合同初审助理/, 'an unedited suggestion can still be replaced');

    const draft = '请只核对合同附表中的交付日期，并列出超过三天的延期。';
    input.value = draft;
    input.dispatchEvent(new window.Event('input', { bubbles: true }));
    await nextTick();
    finance.click();
    await wait();
    assert.equal(input.value, draft);
    assert.ok(document.body.textContent.includes(financeSuggestion), 'show the role preview separately');
    assert.equal(sessionStorage.getItem('kiko:home-intent'), null);

    button(m.host, '匹配 AI 员工').click();
    await wait();
    assert.equal(JSON.parse(sessionStorage.getItem('kiko:home-intent')).prompt, draft);
  } finally {
    home.clearHomeIntent();
    await m.cleanup();
  }
});

test('guest homepage shows job samples and matches the published FAQ markup', async () => {
  const html = await fs.readFile('index.html', 'utf8');
  const schema = html.match(/id="home-faq-schema">([^<]+)</)[1];
  const questions = JSON.parse(schema).mainEntity;
  window.history.replaceState(null, '', '/');
  const m = await mount(async url => {
    const u = String(url);
    if (u.endsWith('/me')) return Response.json({ error: { code: 'unauthenticated' } }, { status: 401 });
    if (u.includes('/public/official-agent-templates')) return servePublicOfficial(u);
    if (u === '/home-media/manifest.json') return Response.json(manifest);
    return Response.json({});
  });
  try {
    const roles = [...m.host.querySelectorAll('#home-samples .choices button')];
    const coordinator = roles.find(role => role.textContent.includes('会议跟进专员'));
    assert.ok(coordinator);
    coordinator.click();
    await nextTick();
    assert.equal(m.host.querySelector('#home-samples h3')?.textContent, '会议跟进专员');
    assert.match(m.host.querySelector('#home-samples article')?.textContent, /客户培训/);
    assert.equal(m.host.querySelector('#home-selfhost code')?.textContent, home.SELF_HOST_COMMAND);
    assert.deepEqual([...m.host.querySelectorAll('.faq summary')].map(el => el.textContent), questions.map(q => q.name));
    assert.deepEqual([...m.host.querySelectorAll('.faq details p')].map(el => el.textContent), questions.map(q => q.acceptedAnswer.text));
  } finally {
    await m.cleanup();
  }
});

test('homepage defaults to the light theme, switches to dark, and remembers the choice', async () => {
  window.history.replaceState(null, '', '/');
  sessionStorage.setItem('kiko:home-perk-dismissed', '1');
  localStorage.removeItem('kiko:home-theme');
  setLocale('zh-CN', { persist: false });
  const guestFetch = async url => {
    const u = String(url);
    if (u.endsWith('/me')) return Response.json({ error: { code: 'unauthenticated', message: 'unauthenticated' } }, { status: 401 });
    if (u.includes('/public/official-agent-templates')) return servePublicOfficial(u);
    if (u === '/home-media/manifest.json') return Response.json(manifest);
    return Response.json({});
  };
  let m = await mount(guestFetch);
  try {
    const page = () => m.host.querySelector('.kiko-home');
    const toggle = () => m.host.querySelector('.theme-toggle');
    assert.equal(page().dataset.theme, 'light', 'light is the default look');
    assert.equal(toggle().getAttribute('aria-label'), '切换到暗色主题');
    toggle().click();
    await wait();
    assert.equal(page().dataset.theme, 'dark');
    assert.equal(toggle().getAttribute('aria-label'), '切换到亮色主题');
    assert.equal(localStorage.getItem('kiko:home-theme'), 'dark');

    // The teleported template drawer and floating auth modal follow the page theme.
    m.host.querySelector('#home-hot-rail .portrait').click();
    await wait();
    assert.equal(document.querySelector('.home-drawer-root')?.dataset.theme, 'dark');
    document.querySelector('.home-drawer-root .close').click();
    await wait();

    button(m.host, '免费开始').click();
    await wait();
    assert.equal(document.querySelector('[data-testid="home-auth-modal-backdrop"]')?.dataset.theme, 'dark');
    document.querySelector('[data-testid="home-auth-modal-close"]').click();
    await wait();

    // A fresh visit restores the saved theme.
    await m.cleanup();
    m = await mount(guestFetch);
    assert.equal(page().dataset.theme, 'dark');
    toggle().click();
    await wait();
    assert.equal(page().dataset.theme, 'light');
    assert.equal(localStorage.getItem('kiko:home-theme'), 'light');
  } finally {
    localStorage.removeItem('kiko:home-theme');
    await m.cleanup();
  }
});

test('homepage spreads distinct v3 portraits across legacy-default custom templates without duplicates', async () => {
  window.history.replaceState(null, '', '/#/?ws=ws1&view=market');
  sessionStorage.clear();
  setLocale('zh-CN', { persist: false });
  const makeTpl = (id, name, avatar, builtin_key = '') => ({
    id, builtin_key, scope: 'official', version: 1, sequence: 1, template_version_id: `v-${id}`, latest_version_id: `v-${id}`,
    published_version_id: `v-${id}`, has_unpublished_changes: false, is_listed: true, recommended_rank: 10, status: 'published', published_at: null,
    content: {
      schema_version: 1, name, avatar, role: `${name}职责`, category: 'general_meeting', industry: 'general', tags: ['流程跟进'],
      audience: '业务团队', deliverables: '交付物', model_requirements: '', instruction_template: '', parameters: [], packages: [], resource_refs: [], examples: [],
    },
  });
  const officialItems = [
    makeTpl('o-1', '经营数据分析师', 'v3-005', 'business-analyst'),
    makeTpl('o-2', '行情简报员', 'v3-022', 'market-reporter'),
    makeTpl('o-3', '会议跟进专员', 'v3-032', 'meeting-coordinator'),
    makeTpl('o-4', '内容运营编辑', 'v3-041', 'content-editor'),
    makeTpl('o-5', '客户跟进助理', 'v3-051', 'customer-followup'),
    makeTpl('o-6', '用户反馈分析师', 'v3-060', 'feedback-analyst'),
    makeTpl('o-7', '研发交付助理', 'v3-067', 'release-assistant'),
    makeTpl('c-1', '爆款选题雷达', 'cn-v2-01'),
    makeTpl('c-2', 'SEO / GEO 内容增长', 'cn-v2-01'),
    makeTpl('c-3', '盘前盘后异动监控', 'cn-v2-01'),
    makeTpl('c-4', '跨平台会议纪要', 'cn-v2-01'),
    makeTpl('c-5', '产品用户群答疑小助手', 'cn-v2-01'),
  ];
  const m = await mount(async url => {
    const u = String(url);
    if (u.endsWith('/me')) return Response.json({ user: { id: 'u1', name: '王清', email: 'wq@example.test', is_platform_admin: true, email_verified: true }, workspaces: [{ id: 'ws1', name: '111', description: '', role: 'owner', version: 1 }] });
    if (u.endsWith('/auth/options')) return Response.json({ password_registration_enabled: true, email_code_enabled: false, registration_verification_required: false });
    if (u.includes('/workspaces?')) return Response.json({ items: [{ id: 'ws1', name: '111', description: '', role: 'owner', version: 1 }], total: 1, page: 1, page_size: 50 });
    if (u.includes('/official-agent-templates')) return Response.json({ items: officialItems, total: officialItems.length, page: 1, page_size: 50 });
    if (u.includes('/agent-templates')) return Response.json({ items: [], total: 0, page: 1, page_size: 50 });
    if (u.includes('/agents?')) return Response.json({ items: [], total: 0, page: 1, page_size: 20, status_counts: { enabled: 0, disabled: 0 } });
    if (u === '/home-media/manifest.json') return Response.json(manifest);
    if (u.includes('/assistant')) return Response.json({ pending: false, cards: [] });
    if (u.includes('/human-requests/summary')) return Response.json({ pending: 0 });
    if (u.includes('/referral-settings')) return Response.json({ enabled: false, version: 0 });
    return Response.json({ items: [], total: 0 });
  });
  try {
    await wait(120);
    const orbitSrcs = [...m.host.querySelectorAll('.orbit-card img')].map(img => img.getAttribute('src'));
    assert.equal(orbitSrcs.length, 12, 'renders all 12 constellation cards');
    assert.equal(new Set(orbitSrcs).size, 12, `constellation portraits must all be distinct, got ${orbitSrcs.join(', ')}`);
    for (const src of orbitSrcs) {
      assert.match(src, /^\/employee-avatars\/stills\/v3-0(0[1-9]|[1-6][0-9]|7[0-2])\.webp$/, `expected a static v3 portrait, got ${src}`);
      await fs.access('public' + src);
    }
    const hotSrcs = [...m.host.querySelectorAll('#home-hot-rail .portrait img')].map(img => img.getAttribute('src'));
    assert.equal(hotSrcs.length, 12);
    assert.equal(new Set(hotSrcs).size, 12, 'hot rail portraits must all be distinct');
  } finally {
    await m.cleanup();
  }
});

test('floating auth modal supports email verification login, forgot password, and code registration identically to /login', async () => {
  window.history.replaceState(null, '', '/');
  sessionStorage.clear();
  setLocale('zh-CN', { persist: false });
  let signedIn = false;
  const sentPurposes = [];
  let submittedMethod = '';
  const ws = { id: 'ws1', name: '邮件验证团队', description: '', role: 'owner', version: 1 };
  const user = { id: 'u-otp', name: '陈总', email: 'otp@example.test', is_platform_admin: false, email_verified: true };

  const fetchImpl = async (url, init = {}) => {
    const u = String(url);
    if (u.endsWith('/me')) return signedIn ? Response.json({ user }) : Response.json({ error: { code: 'unauthenticated', message: 'unauthenticated' } }, { status: 401 });
    if (u.endsWith('/auth/options')) {
      return Response.json({
        password_registration_enabled: false,
        email_code_enabled: true,
        registration_verification_required: true,
      });
    }
    if (u.endsWith('/auth/email-codes') && init.method === 'POST') {
      const body = JSON.parse(init.body);
      sentPurposes.push(body.purpose);
      return Response.json({ challenge_id: `ch-${body.purpose}`, expires_at: new Date(Date.now() + 300000).toISOString(), resend_after: 60 });
    }
    if (u.endsWith('/auth/sessions') && init.method === 'POST') {
      const body = JSON.parse(init.body);
      submittedMethod = body.method;
      assert.equal(body.challenge_id, 'ch-login');
      assert.equal(body.code, '654321');
      signedIn = true;
      return Response.json({ user, workspaces: [ws] });
    }
    if (u.endsWith('/auth/registrations') && init.method === 'POST') {
      const body = JSON.parse(init.body);
      submittedMethod = body.method;
      assert.equal(body.challenge_id, 'ch-register');
      assert.equal(body.code, '123456');
      assert.equal(body.password, 'HomeModalPass123');
      signedIn = true;
      return Response.json({ user, workspaces: [ws] }, { status: 201 });
    }
    if (u.endsWith('/workspaces/ws1')) return Response.json(ws);
    if (u.includes('/workspaces?')) return Response.json({ items: [ws], total: 1, page: 1, page_size: 50 });
    if (u.includes('/official-agent-templates') || u.includes('/agent-templates')) return Response.json({ items: [], total: 0, page: 1, page_size: 50 });
    if (u.includes('/agents?')) return Response.json({ items: [], total: 0, page: 1, page_size: 20 });
    if (u.includes('/assistant')) return Response.json({ pending: false, cards: [] });
    if (u.includes('/human-requests/summary')) return Response.json({ pending: 0 });
    if (u.includes('/referral-settings')) return Response.json({ enabled: false, version: 0 });
    if (u === '/home-media/manifest.json') return Response.json(manifest);
    return Response.json({ items: [], total: 0 });
  };

  // 1. Login tab exposes email-code login & forgot password, and completes OTP login directly on /.
  let m = await mount(fetchImpl);
  try {
    await wait();
    button(m.host, '登录').click();
    await wait();
    const modal = document.querySelector('[data-testid="home-auth-modal"]');
    assert.ok(modal);
    assert.equal(modal.querySelector('.auth-subtitle'), null, 'floating auth modal omits redundant subtitle');
    assert.equal(modal.querySelector('[data-testid="home-auth-context-hint"]'), null, 'floating auth modal omits redundant context hint');
    assert.doesNotMatch(modal.textContent, /支持邮箱密码或邮箱验证码登录|完成登录或注册后/);
    assert.ok(button(modal, '使用邮箱验证码登录'), 'floating modal exposes email code login switch');
    assert.ok(button(modal, '忘记密码？'), 'floating modal exposes forgot password link');

    // Forgot password view opens cleanly inside the modal.
    button(modal, '忘记密码？').click();
    await wait();
    assert.ok(modal.querySelector('form#kiko-reset-password-form'), 'reset password form renders inside floating modal');

    // Switch to email code login and complete login.
    button(modal, '改用验证码直接登录').click();
    await wait();
    const codeForm = modal.querySelector('form#kiko-code-login-form');
    assert.ok(codeForm, 'code login form renders inside floating modal');
    const emailEl = codeForm.querySelector('input#kiko-code-login-email');
    emailEl.value = 'otp@example.test';
    emailEl.dispatchEvent(new window.Event('input', { bubbles: true }));
    await wait();
    button(codeForm, '发送验证码').click();
    await wait();
    assert.deepEqual(sentPurposes, ['login']);

    const otpEl = codeForm.querySelector('input#kiko-code-login-otp');
    otpEl.value = '654321';
    otpEl.dispatchEvent(new window.Event('input', { bubbles: true }));
    codeForm.dispatchEvent(new window.Event('submit', { bubbles: true, cancelable: true }));
    await wait(160);

    assert.equal(submittedMethod, 'code');
    assert.equal(document.querySelector('[data-testid="home-auth-modal"]'), null);
    assert.equal(window.location.pathname, '/');
    assert.ok(m.host.querySelector('.kiko-home:not(.is-guest)'));
  } finally {
    await m.cleanup();
  }

  // 2. Register tab exposes email verification code + required password and completes code registration on /.
  signedIn = false;
  submittedMethod = '';
  sentPurposes.length = 0;
  window.history.replaceState(null, '', '/');
  m = await mount(fetchImpl);
  try {
    await wait();
    button(m.host, '免费开始').click();
    await wait();
    const modal = document.querySelector('[data-testid="home-auth-modal"]');
    assert.ok(modal);
    const regForm = modal.querySelector('form#kiko-register-form');
    assert.ok(regForm, 'register form renders inside floating modal');
    assert.match(regForm.textContent, /邮箱验证码/);
    assert.match(regForm.textContent, /设置密码/);
    assert.doesNotMatch(regForm.textContent, /设置密码（可选）/);

    const nameEl = regForm.querySelector('input#kiko-register-name');
    const emailEl = regForm.querySelector('input#kiko-register-email');
    nameEl.value = '陈总';
    nameEl.dispatchEvent(new window.Event('input', { bubbles: true }));
    emailEl.value = 'otp@example.test';
    emailEl.dispatchEvent(new window.Event('input', { bubbles: true }));
    await wait();

    button(regForm, '发送验证码').click();
    await wait();
    assert.deepEqual(sentPurposes, ['register']);

    const otpEl = regForm.querySelector('input#kiko-register-otp');
    otpEl.value = '123456';
    otpEl.dispatchEvent(new window.Event('input', { bubbles: true }));
    // Submitting without password must be rejected client-side.
    regForm.dispatchEvent(new window.Event('submit', { bubbles: true, cancelable: true }));
    await wait();
    assert.equal(submittedMethod, '', 'floating modal code registration without password must be blocked');
    assert.match(regForm.textContent, /请设置登录密码/);

    const passwordEl = regForm.querySelector('input#kiko-register-password');
    passwordEl.value = 'HomeModalPass123';
    passwordEl.dispatchEvent(new window.Event('input', { bubbles: true }));
    regForm.dispatchEvent(new window.Event('submit', { bubbles: true, cancelable: true }));
    await wait(160);

    assert.equal(submittedMethod, 'code');
    assert.equal(document.querySelector('[data-testid="home-auth-modal"]'), null);
    assert.equal(window.location.pathname, '/');
    assert.ok(m.host.querySelector('.kiko-home:not(.is-guest)'));
  } finally {
    await m.cleanup();
  }
});

test('standalone AI Employee Plaza (/employees) works for guests, filters in zh/en, and signs in in place', async () => {
  window.history.replaceState(null, '', '/');
  sessionStorage.clear();
  localStorage.removeItem('kiko:home-theme');
  setLocale('zh-CN', { persist: false });
  let signedIn = false;
  const requested = [];
  const ws = { id: 'ws1', name: '广场团队', description: '', role: 'owner', version: 1 };
  const user = { id: 'u1', name: '张总', email: 'zhang@example.test', is_platform_admin: false, email_verified: true };
  const cloudOfficial = {
    id: 'tpl-cloud-extra', builtin_key: '', scope: 'official', version: 1, sequence: 1, template_version_id: 'v-cloud',
    published_version_id: 'v-cloud', has_unpublished_changes: false, is_listed: true, recommended_rank: 55, status: 'published', published_at: '2026-12-10T00:00:00Z',
    content: { schema_version: 1, name: '云端专属增长顾问', avatar: 'v3-018', role: '跨渠道增长复盘与活动方案', category: 'marketing_growth', industry: 'content_marketing', tags: ['数据分析', '开箱即用'],
      audience: '增长负责人', deliverables: '增长实验清单与周度复盘', model_requirements: '', instruction_template: '', parameters: [], packages: [], resource_refs: [],
      examples: [{ key: 'first', title: '首次试用', text: '复盘本周转化', output: '转化漏斗与优化建议', package_keys: [] }] },
  };
  const liveOfficialPool = [...publicOfficialFixtures, cloudOfficial];
  const fetchImpl = async (url, init = {}) => {
    const u = String(url);
    requested.push(u);
    if (u.endsWith('/me')) return signedIn ? Response.json({ user }) : Response.json({ error: { code: 'unauthenticated', message: 'unauthenticated' } }, { status: 401 });
    if (u.endsWith('/auth/options')) return Response.json({ password_registration_enabled: true, email_code_enabled: false, registration_verification_required: false });
    if (u.endsWith('/auth/sessions') && init.method === 'POST') { signedIn = true; return Response.json({ user, workspaces: [ws] }); }
    if (u.endsWith('/workspaces/ws1')) return Response.json(ws);
    if (u.includes('/workspaces?')) return Response.json({ items: [ws], total: 1, page: 1, page_size: 50 });
    if (u.includes('/public/official-agent-templates')) return servePublicOfficial(u, liveOfficialPool);
    if (u.includes('/official-agent-templates')) return servePublicOfficial(u, liveOfficialPool);
    if (u.includes('/agent-templates')) return Response.json({ items: [], total: 0, page: 1, page_size: 24, available_tags: [] });
    if (u.includes('/agents?')) return Response.json({ items: [], total: 0, page: 1, page_size: 20 });
    if (u.includes('/assistant')) return Response.json({ pending: false, cards: [] });
    if (u.includes('/human-requests/summary')) return Response.json({ pending: 0 });
    if (u === '/home-media/manifest.json') return Response.json(manifest);
    return Response.json({ items: [], total: 0 });
  };

  const m = await mount(fetchImpl);
  try {
    await wait();
    // Clicking AI 员工 from / navigates cleanly to /employees.
    button(m.host, 'AI 员工').click();
    await wait(80);
    assert.equal(window.location.pathname, '/employees');
    assert.ok(m.host.querySelector('.kiko-plaza.is-guest'), '/employees renders guest AI Employee Plaza');
    assert.equal(m.host.querySelector('.header-nav--guest .nav-item.is-active')?.textContent.trim(), 'AI 员工');
    assert.equal(m.host.querySelector('.header-nav--guest .nav-item.is-active')?.getAttribute('aria-current'), 'page');
    assert.match(document.title, /AI 员工广场/);
    assert.ok(requested.some(u => u.includes('/public/official-agent-templates')), 'guest plaza fetches live public official templates');
    assert.ok(!requested.some(u => !u.includes('/public/') && u.includes('agent-templates')), 'guest plaza never calls authenticated template APIs');

    const allCards = [...m.host.querySelectorAll('[data-testid="plaza-employee-card"]')];
    assert.equal(allCards.length, liveOfficialPool.length, 'guest plaza lists all live published official AI employees including cloud-created ones');
    assert.match(m.host.textContent, /云端专属增长顾问/);
    assert.ok(m.host.querySelector('.sort-select'), 'guest plaza exposes sort selector');
    const cardAvatars = allCards.map(c => c.querySelector('img')?.getAttribute('src'));
    assert.equal(new Set(cardAvatars).size, allCards.length, 'plaza cards display distinct portraits');

    // Industry tab + contextual subcategory filter.
    button(m.host, '金融投研').click();
    await wait(80);
    assert.equal(m.host.querySelectorAll('[data-testid="plaza-employee-card"]').length, 1);
    assert.match(m.host.textContent, /行情简报员/);
    assert.ok(button(m.host, '行情简报'), 'selecting industry reveals subcategory tabs');

    // Clear filters restores full list.
    button(m.host, '清除全部筛选').click();
    await wait(80);
    assert.equal(m.host.querySelectorAll('[data-testid="plaza-employee-card"]').length, allCards.length);

    // Multi-dimensional capability tag filter works in Chinese and English.
    button(m.host, '能力标签').click();
    await wait();
    button(m.host, '代码研发').click();
    await wait(80);
    assert.equal(m.host.querySelectorAll('[data-testid="plaza-employee-card"]').length, 1);
    assert.match(m.host.textContent, /研发交付助理/);

    setLocale('en-US', { persist: false });
    await wait();
    assert.match(m.host.querySelector('h1')?.textContent || '', /AI Employee Plaza/);
    assert.equal(m.host.querySelectorAll('[data-testid="plaza-employee-card"]').length, 1, 'selected tag keeps matching in English');
    assert.match(m.host.textContent, /Release Delivery Assistant/);
    assert.equal(/[\u4e00-\u9fff]/.test(m.host.querySelector('.plaza-main')?.textContent || ''), false, 'English plaza main contains no Chinese text');
    setLocale('zh-CN', { persist: false });
    await wait();
    button(m.host, '清除全部筛选').click();
    await wait(80);

    // Browser back / forward (popstate) switches between / and /employees.
    window.history.replaceState(null, '', '/');
    window.dispatchEvent(new window.Event('popstate'));
    await wait(80);
    assert.ok(m.host.querySelector('.kiko-home.is-guest'), 'popstate to / returns to guest homepage');

    button(m.host, '查看全部').click();
    await wait(80);
    assert.equal(window.location.pathname, '/employees');
    assert.ok(m.host.querySelector('.kiko-plaza.is-guest'), 'View all on hot rail opens /employees');

    // Signing in via floating modal on /employees stays directly on signed-in /employees (view=plaza) with identical template count.
    button(m.host, '登录').click();
    await wait();
    const modal = document.querySelector('[data-testid="home-auth-modal"]');
    assert.ok(modal, 'floating auth modal opens directly on /employees');
    const loginForm = modal.querySelector('form#kiko-login-form');
    const emailEl = loginForm.querySelector('input#kiko-login-email');
    const passEl = loginForm.querySelector('input#kiko-login-password');
    emailEl.value = 'zhang@example.test';
    emailEl.dispatchEvent(new window.Event('input', { bubbles: true }));
    passEl.value = 'StrongPass123!';
    passEl.dispatchEvent(new window.Event('input', { bubbles: true }));
    loginForm.dispatchEvent(new window.Event('submit', { bubbles: true, cancelable: true }));
    await wait(180);

    assert.equal(document.querySelector('[data-testid="home-auth-modal"]'), null);
    assert.equal(window.location.pathname, '/employees', 'in-place sign-in keeps user on /employees');
    assert.match(window.location.hash, /view=plaza/);
    assert.ok(m.host.querySelector('.kiko-plaza:not(.is-guest)'), 'signed-in user sees authenticated plaza');
    assert.ok(m.host.querySelector('.d2-main-content.is-immersive-home'), 'signed-in plaza renders full-screen without sidebar');
    assert.equal(m.host.querySelectorAll('[data-testid="plaza-employee-card"]').length, liveOfficialPool.length, 'guest and signed-in plaza render identical official template counts');
  } finally {
    setLocale('zh-CN', { persist: false });
    await m.cleanup();
  }
});

test('signed-in /employees plaza queries server filters, ignores stale responses, and separates from view=employees', async () => {
  window.history.replaceState(null, '', '/employees');
  sessionStorage.clear();
  setLocale('zh-CN', { persist: false });
  const ws = { id: 'ws1', name: '研发团队', description: '', role: 'owner', version: 1 };
  const user = { id: 'u1', name: '李工', email: 'li@example.test', is_platform_admin: false, email_verified: true };
  const makeTpl = (id, name, industry, category) => ({
    id, builtin_key: id, scope: 'official', version: 1, sequence: 1, template_version_id: `v-${id}`, latest_version_id: `v-${id}`,
    published_version_id: `v-${id}`, has_unpublished_changes: false, is_listed: true, recommended_rank: 50, status: 'published', published_at: null,
    content: { schema_version: 1, name, avatar: 'v3-012', role: `${name}简介`, category, industry, tags: ['数据分析'],
      audience: '团队', deliverables: `${name}交付物`, model_requirements: '', instruction_template: '', parameters: [], packages: [], resource_refs: [], examples: [] },
  });
  let resolveSlowFinance;
  const listUrls = [];
  const fetchImpl = async (url) => {
    const u = String(url);
    if (u.endsWith('/me')) return Response.json({ user, workspaces: [ws] });
    if (u.endsWith('/workspaces/ws1')) return Response.json(ws);
    if (u.includes('/workspaces?')) return Response.json({ items: [ws], total: 1, page: 1, page_size: 50 });
    if (u.includes('/official-agent-templates')) {
      listUrls.push(u);
      if (u.includes('industry=finance')) {
        await new Promise(r => { resolveSlowFinance = r; });
        return Response.json({ items: [makeTpl('fin-1', '迟到的金融员工', 'finance', 'finance_market')], total: 1, page: 1, page_size: 24, available_tags: ['情报调研'] });
      }
      if (u.includes('industry=software')) {
        return Response.json({ items: [makeTpl('sw-1', '研发交付助理', 'software', 'software_delivery')], total: 1, page: 1, page_size: 24, available_tags: ['代码研发'] });
      }
      return Response.json({ items: [makeTpl('ba-1', '经营数据分析师', 'ecommerce', 'ecommerce_growth')], total: 1, page: 1, page_size: 24, available_tags: ['数据分析'] });
    }
    if (u.includes('/agent-templates')) {
      listUrls.push(u);
      return Response.json({ items: [], total: 0, page: 1, page_size: 24, available_tags: [] });
    }
    if (u.includes('/agents?')) return Response.json({ items: [], total: 0, page: 1, page_size: 20, status_counts: { enabled: 0, disabled: 0 } });
    if (u.includes('/assistant')) return Response.json({ pending: false, cards: [] });
    if (u.includes('/human-requests/summary')) return Response.json({ pending: 0 });
    if (u.includes('/referral-settings')) return Response.json({ enabled: false, version: 0 });
    if (u === '/home-media/manifest.json') return Response.json(manifest);
    return Response.json({ items: [], total: 0 });
  };

  const m = await mount(fetchImpl);
  try {
    await wait(120);
    assert.ok(m.host.querySelector('.kiko-plaza:not(.is-guest)'), 'direct /employees visit opens signed-in plaza');
    assert.match(window.location.hash, /view=plaza/);
    assert.match(m.host.textContent, /经营数据分析师/);

    // Trigger slow finance query, then switch quickly to software; stale finance response must not overwrite software results.
    button(m.host, '金融投研').click();
    await wait(20);
    button(m.host, '软件开发').click();
    await wait(80);
    assert.match(m.host.textContent, /研发交付助理/);
    resolveSlowFinance?.();
    await wait(60);
    assert.match(m.host.textContent, /研发交付助理/, 'newer filter results remain visible');
    assert.equal(m.host.textContent.includes('迟到的金融员工'), false, 'stale filter response is ignored');

    // Switching to workspace templates queries workspace endpoint and renders workspace empty state.
    button(m.host, '工作区模板').click();
    await wait(80);
    assert.ok(listUrls.some(u => u.includes('/workspaces/ws1/agent-templates')), 'workspace scope queries workspace templates endpoint');
    assert.match(m.host.textContent, /工作区还没有已发布的模板/);

    // Navigating to 我的员工 switches pathname back to / and opens WorkforceView (view=employees).
    button(m.host, '我的员工').click();
    await wait(100);
    assert.equal(window.location.pathname, '/');
    assert.match(window.location.hash, /view=employees/);
    assert.equal(m.host.querySelector('.kiko-plaza'), null);
    assert.equal(m.host.querySelector('.d2-main-content.is-immersive-home'), null);
  } finally {
    await m.cleanup();
  }
});

test('guest plaza paginates 25+ live official templates and restores cloud-only template hire intent after sign-in', async () => {
  window.history.replaceState(null, '', '/employees');
  sessionStorage.clear();
  setLocale('zh-CN', { persist: false });
  let signedIn = false;
  const ws = { id: 'ws1', name: '增长团队', description: '', role: 'owner', version: 1 };
  const user = { id: 'u1', name: '陈总', email: 'chen@example.test', is_platform_admin: false, email_verified: true };
  const pool = Array.from({ length: 26 }, (_, idx) => ({
    id: `tpl-live-${idx + 1}`,
    builtin_key: '',
    scope: 'official',
    version: 1,
    sequence: 1,
    template_version_id: `ver-live-${idx + 1}`,
    published_version_id: `ver-live-${idx + 1}`,
    has_unpublished_changes: false,
    is_listed: true,
    recommended_rank: 100 - idx,
    status: 'published',
    published_at: '2026-12-15T00:00:00Z',
    content: {
      schema_version: 1,
      name: `云端官方员工 ${idx + 1}`,
      avatar: `v3-${String((idx % 72) + 1).padStart(3, '0')}`,
      role: `负责第 ${idx + 1} 号官方岗位`,
      category: 'general_meeting',
      industry: 'general',
      tags: ['流程跟进', '开箱即用'],
      audience: '业务团队',
      deliverables: `交付物 ${idx + 1}`,
      model_requirements: '',
      instruction_template: '',
      parameters: [],
      packages: [],
      resource_refs: [],
      examples: [],
    },
  }));
  const requested = [];
  const fetchImpl = async (url, init = {}) => {
    const u = String(url);
    requested.push(u);
    if (u.endsWith('/me')) return signedIn ? Response.json({ user }) : Response.json({ error: { code: 'unauthenticated', message: 'unauthenticated' } }, { status: 401 });
    if (u.endsWith('/auth/options')) return Response.json({ password_registration_enabled: true, email_code_enabled: false, registration_verification_required: false });
    if (u.endsWith('/auth/sessions') && init.method === 'POST') { signedIn = true; return Response.json({ user, workspaces: [ws] }); }
    if (u.endsWith('/workspaces/ws1')) return Response.json(ws);
    if (u.includes('/workspaces?')) return Response.json({ items: [ws], total: 1, page: 1, page_size: 50 });
    if (u.includes('/public/official-agent-templates')) return servePublicOfficial(u, pool);
    if (u.includes('/official-agent-templates/tpl-live-25')) return Response.json(pool[24]);
    if (u.includes('/official-agent-templates')) return servePublicOfficial(u, pool);
    if (u.includes('/agent-templates')) return Response.json({ items: [], total: 0, page: 1, page_size: 24, available_tags: [] });
    if (u.includes('/agents?')) return Response.json({ items: [], total: 0, page: 1, page_size: 20 });
    if (u.includes('/models?')) return Response.json({ items: [], total: 0, page: 1, page_size: 50 });
    if (u.includes('/assistant')) return Response.json({ pending: false, cards: [] });
    if (u.includes('/human-requests/summary')) return Response.json({ pending: 0 });
    if (u.includes('/referral-settings')) return Response.json({ enabled: false, version: 0 });
    if (u === '/home-media/manifest.json') return Response.json(manifest);
    return Response.json({ items: [], total: 0 });
  };

  const m = await mount(fetchImpl);
  try {
    await wait(80);
    assert.equal(m.host.querySelectorAll('[data-testid="plaza-employee-card"]').length, 24, 'page 1 renders 24 live official employees');
    assert.match(m.host.querySelector('.masthead-meta')?.textContent || '', /26/, 'masthead displays live total of 26 employees');
    const nextBtn = button(m.host, '下一页');
    assert.ok(nextBtn, 'guest plaza renders pagination when total exceeds 24');
    nextBtn.click();
    await wait(80);

    const page2Cards = [...m.host.querySelectorAll('[data-testid="plaza-employee-card"]')];
    assert.equal(page2Cards.length, 2, 'page 2 renders the remaining 2 employees');
    assert.match(page2Cards[0].textContent, /云端官方员工 25/);

    // Click hire on page-2 cloud-only template (no builtin_key) -> opens floating auth modal and saves templateId intent.
    button(page2Cards[0], '登录后上岗').click();
    await wait();
    const modal = document.querySelector('[data-testid="home-auth-modal"]');
    assert.ok(modal, 'clicking hire on cloud-only template opens floating auth modal');
    assert.equal(modal.querySelector('[data-testid="home-auth-context-hint"]'), null);
    assert.equal(JSON.parse(sessionStorage.getItem('kiko:home-intent') || '{}').templateId, 'tpl-live-25', 'clicking hire queues the cloud-only template ID intent');

    // Switch to login and sign in -> restores hire intent by templateId even though tpl-live-25 is on page 2.
    const loginTab = [...modal.querySelectorAll('[role="tab"], .n-tabs-tab')].find(el => el.textContent.trim() === '登录');
    loginTab.click();
    await wait();
    const loginForm = modal.querySelector('form#kiko-login-form');
    const emailEl = loginForm.querySelector('input#kiko-login-email');
    const passEl = loginForm.querySelector('input#kiko-login-password');
    emailEl.value = 'chen@example.test';
    emailEl.dispatchEvent(new window.Event('input', { bubbles: true }));
    passEl.value = 'StrongPass123!';
    passEl.dispatchEvent(new window.Event('input', { bubbles: true }));
    loginForm.dispatchEvent(new window.Event('submit', { bubbles: true, cancelable: true }));
    await wait(220);

    assert.match(window.location.hash, /view=templates/, 'cloud-only page-2 template hire intent opens template creation view after sign-in');
    assert.ok(requested.some(u => u.includes('/official-agent-templates/tpl-live-25')), 'restored hire intent fetches the exact cloud-only template by ID');
  } finally {
    await m.cleanup();
  }
});

test('officialCatalogTemplates and matchTemplates support Traditional Chinese (zh-TW), Japanese (ja-JP), Arabic (ar-SA), and Vietnamese (vi-VN) catalogs & queries', () => {
  const zhTwTemplates = home.officialCatalogTemplates('zh-TW');
  assert.equal(zhTwTemplates.length, 7);
  const zhTwAnalyst = zhTwTemplates.find(t => t.key === 'business-analyst');
  assert.ok(zhTwAnalyst);
  assert.equal(zhTwAnalyst.name, '營運數據分析師');
  const zhTwHits = home.matchTemplates('會議紀要與待辦追蹤', zhTwTemplates);
  assert.ok(zhTwHits.some(t => t.key === 'meeting-coordinator'), 'Traditional Chinese query should match meeting-coordinator');

  const jaTemplates = home.officialCatalogTemplates('ja-JP');
  assert.equal(jaTemplates.length, 7);
  const analyst = jaTemplates.find(t => t.key === 'business-analyst');
  assert.ok(analyst);
  assert.equal(analyst.name, '経営データアナリスト');
  const hits = home.matchTemplates('議事録フォローとアクション管理', jaTemplates);
  assert.ok(hits.some(t => t.key === 'meeting-coordinator'), 'Japanese kana/kanji query should match meeting-coordinator');

  const arTemplates = home.officialCatalogTemplates('ar-SA');
  assert.equal(arTemplates.length, 7);
  const arAnalyst = arTemplates.find(t => t.key === 'business-analyst');
  assert.ok(arAnalyst);
  assert.equal(arAnalyst.name, 'محلل بيانات الأعمال');
  assert.equal(/[\u4e00-\u9fff]/.test(arTemplates.map(item => item.name + item.role).join('')), false);
  const arHits = home.matchTemplates('استخلاص القرارات من محاضر الاجتماعات', arTemplates);
  assert.ok(arHits.some(t => t.key === 'meeting-coordinator'), 'Arabic query should match meeting-coordinator');

  const viTemplates = home.officialCatalogTemplates('vi-VN');
  assert.equal(viTemplates.find(t => t.key === 'business-analyst').name, 'Chuyên viên phân tích dữ liệu kinh doanh');
  const viQuery = 'Điều phối cuộc họp'.normalize('NFD');
  assert.deepEqual(home.matchTokens(viQuery), ['điều', 'phối', 'cuộc', 'họp']);
  assert.equal(home.matchTemplates(viQuery, viTemplates)[0].key, 'meeting-coordinator');

  const parsed = home.parseHomeMedia(manifest);
  assert.ok(parsed.gallery.length > 0);
  assert.ok(parsed.rows.flat().every(tile => tile.label['zh-TW'] && tile.label['ar-SA'] && tile.label['vi-VN']));
  assert.ok(parsed.gallery.every(item => item.title['vi-VN'] && item.caption['vi-VN']));
  assert.ok(home.pickText(parsed.gallery[0].title, 'zh-TW').length > 0);
  assert.ok(/[\u3040-\u30ff]/.test(home.pickText(parsed.gallery[0].title, 'ja-JP')));
  assert.ok(/[\u0600-\u06ff]/.test(home.pickText(parsed.gallery[0].title, 'ar-SA')));
});

for (const [path, switchScope] of [['/', false], ['/employees', false], ['/employees', true]]) {
  const title = switchScope
    ? 'switching to workspace templates abandons a pending official hire after a failed read'
    : `retrying the official catalog on ${path} recovers the hire selected before sign-in`;
  test(title, async () => {
    window.history.replaceState(null, '', path);
    sessionStorage.clear();
    setLocale('zh-CN', { persist: false });
    const template = publicOfficialFixtures[1];
    home.saveHomeIntent({ kind: 'hire', templateId: template.id });
    const ws = { id: 'ws1', name: '增长团队', role: 'owner', version: 1 };
    const user = { id: 'u1', name: '陈总', email: 'chen@example.test', email_verified: true };
    let catalogReads = 0;
    const details = [];
    const m = await mount(async url => {
      const u = String(url);
      if (u.endsWith('/me')) return Response.json({ user, workspaces: [ws] });
      if (u.includes('/workspaces?')) return Response.json({ items: [ws], total: 1 });
      if (u.endsWith('/workspaces/ws1')) return Response.json(ws);
      if (u.includes('/official-agent-templates?')) {
        if (++catalogReads === 1) return Response.json({ error: { message: 'offline' } }, { status: 503 });
        return servePublicOfficial(u);
      }
      if (u.includes('/official-agent-templates/')) {
        details.push(new URL(u, window.location.origin).pathname.split('/').at(-1));
        return Response.json(template);
      }
      if (u.includes('/assistant')) return Response.json({ pending: false, cards: [] });
      if (u === '/home-media/manifest.json') return Response.json(manifest);
      return Response.json({ items: [], total: 0 });
    });
    try {
      await wait(100);
      assert.equal(catalogReads, 1);
      assert.deepEqual(details, []);
      assert.doesNotMatch(document.body.textContent, /登录前选择的模板已不可用/);
      const root = m.host.querySelector('.kiko-home, .kiko-plaza');
      const retry = button(root, '重试');
      assert.ok(retry, 'a failed catalog read must offer a retry');
      if (path === '/') assert.ok(root.querySelector('#home-gallery-rail'), 'local gallery stays available');
      if (switchScope) {
        button(root, '工作区模板').click();
        await wait();
        assert.match(root.textContent, /工作区还没有已发布的模板/);
        assert.doesNotMatch(document.body.textContent, /登录前选择的模板已不可用/);
        button(root, '官方精选').click();
        await wait();
        assert.equal(catalogReads, 2);
        assert.deepEqual(details, []);
        assert.match(window.location.hash, /view=plaza/);
        return;
      }
      retry.click();
      await wait(160);
      assert.match(window.location.hash, /view=templates/);
      assert.deepEqual(details, [template.id], 'open the exact selected template once');
      assert.equal(sessionStorage.getItem('kiko:home-intent'), null);
    } finally {
      await m.cleanup();
    }
  });
}
