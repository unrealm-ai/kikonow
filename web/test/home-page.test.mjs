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
      export * as home from './src/direction2/api/home';
      export { setLocale } from './src/direction2/i18n';
      export { createApp, h, nextTick } from 'vue';`,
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

const { Direction2App, home, setLocale, createApp, h, nextTick } =
  await import(`data:text/javascript;base64,${Buffer.from(built.outputFiles[0].text).toString('base64')}`);
const wait = async (ms = 50) => { await nextTick(); await new Promise(r => setTimeout(r, ms)); await nextTick(); };
const manifest = JSON.parse(await fs.readFile('public/home-media/manifest.json', 'utf8'));
const button = (root, text) => [...root.querySelectorAll('button')].find(b => b.textContent.trim() === text);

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

test('pre-sign-in intent is read once, validated, and expires', () => {
  const now = Date.now();
  home.saveHomeIntent({ kind: 'task', prompt: '  整理周报  ', templateKey: 'release-assistant' }, now);
  assert.deepEqual(home.takeHomeIntent(now + 1000), { kind: 'task', prompt: '整理周报', templateKey: 'release-assistant' });
  assert.equal(home.takeHomeIntent(now + 2000), undefined, 'intent must be consumed');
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
    if (u.includes('/workspaces?')) return Response.json({ items: [ws], total: 1, page: 1, page_size: 50 });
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
    assert.match(m.host.textContent, /把最耗你的工作，交给专属 AI 员工/);
    assert.match(m.host.textContent, /按交付物挑选 AI 员工/);
    assert.match(m.host.textContent, /经营数据分析师/);
    assert.match(m.host.textContent, /先当一次老板/);
    assert.ok(m.host.querySelector('.hero.is-orbit'), '/ renders the orbital employee hero');
    assert.equal(m.host.querySelector('.hero-sub'), null, 'hero keeps the subtitle line removed');
    const orbitCards = [...m.host.querySelectorAll('.orbit-card')];
    assert.equal(orbitCards.length, 12, 'orbital ring shows 12 distinct AI employee cards');
    assert.equal(m.host.querySelectorAll('.mq-tile').length, 0, 'horizontal scrolling marquee is replaced');
    assert.ok(orbitCards.every(card => button(card, '招聘我')), 'every employee card exposes a 招聘我 button below it');
    assert.equal(m.host.querySelector('a[href="/about/"]')?.textContent.trim(), '关于 KIKO');
    assert.ok(!requested.some(url => url.includes('agent-templates')), 'guests must not call authenticated template APIs');

    // The static demo approves locally without any request.
    const before = requested.length;
    button(m.host, '批准同城加急换货').click();
    await wait();
    assert.match(m.host.textContent, /已按授权续跑完成/);
    assert.equal(requested.length, before);

    // Clicking 招聘我 on an orbital employee card gates behind sign-up, preserves the choice, and returns to /.
    const orbitCard = orbitCards.find(el => el.textContent.includes('经营数据分析师'));
    const hireButton = button(orbitCard, '招聘我');
    assert.ok(hireButton, 'orbital employee card exposes a 招聘我 button');
    hireButton.click();
    await wait();
    assert.equal(window.location.pathname, '/register');
    assert.match(m.host.textContent, /创建账号/);

    const form = m.host.querySelector('form input[autocomplete=name]').closest('form');
    const set = (sel, val) => { const el = form.querySelector(sel); assert.ok(el, sel); el.value = val; el.dispatchEvent(new window.Event('input', { bubbles: true })); };
    set('input[autocomplete=name]', '王总');
    set('input[type=email]', 'boss@example.test');
    set('input[type=password]', 'StrongPass123!');
    form.dispatchEvent(new window.Event('submit', { bubbles: true, cancelable: true }));
    await wait(160);
    assert.equal(window.location.pathname, '/', 'registration from / returns to /');
    assert.ok(m.host.querySelector('.kiko-home:not(.is-guest)'), 'signed-in member lands on the / homepage');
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

test('homepage copy switches to English without reloading', async () => {
  window.history.replaceState(null, '', '/');
  sessionStorage.setItem('kiko:home-perk-dismissed', '1');
  setLocale('zh-CN', { persist: false });
  const m = await mount(async url => {
    if (String(url).endsWith('/me')) return Response.json({ error: { code: 'unauthenticated', message: 'unauthenticated' } }, { status: 401 });
    if (String(url) === '/home-media/manifest.json') return Response.json(manifest);
    return Response.json({});
  });
  try {
    setLocale('en-US', { persist: false });
    await wait();
    assert.match(m.host.textContent, /Hand your most draining work to a dedicated AI employee/);
    assert.match(m.host.textContent, /Business Data Analyst/);
    assert.ok([...m.host.querySelectorAll('.orbit-card')].every(card => button(card, 'Hire me')), 'orbital hire buttons switch to English');
    assert.ok(m.host.querySelector('a[href="/en/"]'), 'English about link points to /en/');
    assert.equal(/把最耗你的工作/.test(m.host.textContent), false);
  } finally {
    setLocale('zh-CN', { persist: false });
    await m.cleanup();
  }
});

test('homepage defaults to the light theme, switches to dark, and remembers the choice', async () => {
  window.history.replaceState(null, '', '/');
  sessionStorage.setItem('kiko:home-perk-dismissed', '1');
  localStorage.removeItem('kiko:home-theme');
  setLocale('zh-CN', { persist: false });
  const guestFetch = async url => {
    if (String(url).endsWith('/me')) return Response.json({ error: { code: 'unauthenticated', message: 'unauthenticated' } }, { status: 401 });
    if (String(url) === '/home-media/manifest.json') return Response.json(manifest);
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

    // The teleported template drawer follows the page theme.
    m.host.querySelector('.dl-card').click();
    await wait();
    assert.equal(document.querySelector('.home-drawer-root')?.dataset.theme, 'dark');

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
      assert.match(src, /^\/employee-avatars\/v3\/0(0[1-9]|[1-6][0-9]|7[0-2])\/front\.gif$/, `expected v3 gif portrait, got ${src}`);
    }
    const hotSrcs = [...m.host.querySelectorAll('#home-hot-rail .portrait img')].map(img => img.getAttribute('src'));
    assert.equal(hotSrcs.length, 12);
    assert.equal(new Set(hotSrcs).size, 12, 'hot rail portraits must all be distinct');
  } finally {
    await m.cleanup();
  }
});
