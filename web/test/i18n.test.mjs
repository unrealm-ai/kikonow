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
  'localStorage', 'HTMLElement', 'Element', 'SVGElement', 'Node', 'Text', 'Comment', 'Image',
  'InputEvent', 'MouseEvent', 'KeyboardEvent', 'HTMLInputElement', 'HTMLSelectElement',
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
      export * from './src/direction2/i18n/index.ts';
      export { naiveLocale, naiveDateLocale, naiveRtl } from './src/direction2/i18n/naive.ts';
      export { localizedTemplateContent, localizedTemplateTag, resolveTemplateLocaleCopy } from './src/direction2/api/template-display.ts';
      export { renderInstruction } from './src/direction2/api/templates.ts';
      export { categories, resourceHighlights, resourceSummary, pluginConnectionLabel } from './src/direction2/api/resource-display.ts';
      export { default as LanguageSwitcher } from './src/direction2/components/LanguageSwitcher.vue';
      export { default as AuthView } from './src/direction2/views/AuthView.vue';
      export { default as InvitationView } from './src/direction2/views/InvitationView.vue';
      export { createApp, h, nextTick } from 'vue';
      export { NMessageProvider, NDialogProvider, zhCN, zhTW, enUS, jaJP, arDZ, viVN, dateViVN } from 'naive-ui';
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
          const source = await fs.readFile(filePath, 'utf8');
          const { descriptor } = parse(source);
          return {
            contents: compileScript(descriptor, { id: filePath, inlineTemplate: true }).content,
            loader: 'ts',
          };
        });
      },
    },
  ],
});

const mod = await import(
  `data:text/javascript;base64,${Buffer.from(built.outputFiles[0].text, 'utf8').toString('base64')}`
);

const {
  DEFAULT_LOCALE,
  LOCALE_STORAGE_KEY,
  currentLocale,
  availableLocales,
  isZh,
  isEn,
  isAr,
  isRtl,
  documentDir,
  summaryLanguage,
  naiveLocale,
  naiveDateLocale,
  naiveRtl,
  initLocale,
  setLocale,
  toggleLocale,
  normalizeLocale,
  registerLocale,
  getMessagesForLocale,
  t,
  formatDate,
  formatDateTime,
  formatNumber,
  compareLocaleText,
  listSeparator,
  landingUrl,
  angelUrl,
  docsUrl,
  blogUrl,
  templatesUrl,
  withLangQuery,
  localizedTemplateContent,
  localizedTemplateTag,
  resolveTemplateLocaleCopy,
  renderInstruction,
  categories,
  resourceHighlights,
  resourceSummary,
  pluginConnectionLabel,
  LanguageSwitcher,
  AuthView,
  InvitationView,
  createApp,
  h,
  nextTick,
  NMessageProvider,
  NDialogProvider,
  zhCN,
  zhTW,
  enUS,
  jaJP,
  arDZ,
  viVN,
  dateViVN,
} = mod;

function resetLocaleState(url = 'http://127.0.0.1:5173/') {
  win.localStorage.clear();
  win.happyDOM.setURL(url);
  setLocale(DEFAULT_LOCALE, { persist: false });
}

test('i18n dictionaries maintain 100% key, placeholder, and non-CJK parity across all 12 namespaces', () => {
  const zh = getMessagesForLocale('zh-CN');
  const zhTw = getMessagesForLocale('zh-TW');
  const en = getMessagesForLocale('en-US');
  const ko = getMessagesForLocale('ko-KR');
  const ja = getMessagesForLocale('ja-JP');
  const ar = getMessagesForLocale('ar-SA');
  const vi = getMessagesForLocale('vi-VN');
  const zhKeys = Object.keys(zh).sort();
  const zhTwKeys = Object.keys(zhTw).sort();
  const enKeys = Object.keys(en).sort();
  const koKeys = Object.keys(ko).sort();
  const jaKeys = Object.keys(ja).sort();
  const arKeys = Object.keys(ar).sort();
  const viKeys = Object.keys(vi).sort();

  assert.ok(zhKeys.length >= 4000, `expected >= 4000 total i18n keys, got ${zhKeys.length}`);
  assert.deepEqual(zhTwKeys, zhKeys, 'zh-TW and zh-CN key sets must match identically');
  assert.deepEqual(enKeys, zhKeys, 'en-US and zh-CN key sets must match identically');
  assert.deepEqual(koKeys, zhKeys, 'ko-KR and zh-CN key sets must match identically');
  assert.deepEqual(jaKeys, zhKeys, 'ja-JP and zh-CN key sets must match identically');
  assert.deepEqual(arKeys, zhKeys, 'ar-SA and zh-CN key sets must match identically');
  assert.deepEqual(viKeys, zhKeys, 'vi-VN and zh-CN key sets must match identically');

  const placeholderRe = /\{([a-zA-Z0-9_]+)\}/g;
  const hanRe = /[\u4e00-\u9fff]/;
  const kanaRe = /[\u3040-\u30ff]/;
  const arabicRe = /[\u0600-\u06ff]/;
  const allowedEnHanKeys = new Set(['common.lang.zh']);
  let jaKanaCount = 0;
  let zhTwHanCount = 0;
  let arArabicCount = 0;
  let viAccentedCount = 0;

  for (const key of zhKeys) {
    assert.equal(typeof zh[key], 'string', `zh-CN[${key}] must be string`);
    assert.equal(typeof zhTw[key], 'string', `zh-TW[${key}] must be string`);
    assert.equal(typeof en[key], 'string', `en-US[${key}] must be string`);
    assert.equal(typeof ko[key], 'string', `ko-KR[${key}] must be string`);
    assert.equal(typeof ja[key], 'string', `ja-JP[${key}] must be string`);
    assert.equal(typeof ar[key], 'string', `ar-SA[${key}] must be string`);
    assert.equal(typeof vi[key], 'string', `vi-VN[${key}] must be string`);
    assert.ok(zh[key].length > 0, `zh-CN[${key}] must be non-empty`);
    assert.ok(zhTw[key].length > 0, `zh-TW[${key}] must be non-empty`);
    assert.ok(en[key].length > 0, `en-US[${key}] must be non-empty`);
    assert.ok(ko[key].length > 0, `ko-KR[${key}] must be non-empty`);
    assert.ok(ja[key].length > 0, `ja-JP[${key}] must be non-empty`);
    assert.ok(ar[key].length > 0, `ar-SA[${key}] must be non-empty`);
    assert.ok(vi[key].length > 0, `vi-VN[${key}] must be non-empty`);
    if (kanaRe.test(ja[key])) jaKanaCount += 1;
    if (hanRe.test(zhTw[key])) zhTwHanCount += 1;
    if (arabicRe.test(ar[key])) arArabicCount += 1;
    if (/[ăđơưạ-ỹ]/iu.test(vi[key])) viAccentedCount += 1;

    const zhParams = [...zh[key].matchAll(placeholderRe)].map((m) => m[1]).sort();
    const zhTwParams = [...zhTw[key].matchAll(placeholderRe)].map((m) => m[1]).sort();
    const enParams = [...en[key].matchAll(placeholderRe)].map((m) => m[1]).sort();
    const koParams = [...ko[key].matchAll(placeholderRe)].map((m) => m[1]).sort();
    const jaParams = [...ja[key].matchAll(placeholderRe)].map((m) => m[1]).sort();
    const arParams = [...ar[key].matchAll(placeholderRe)].map((m) => m[1]).sort();
    const viParams = [...vi[key].matchAll(placeholderRe)].map((m) => m[1]).sort();
    assert.deepEqual(zhTwParams, zhParams, `placeholder mismatch on key "${key}": zh=${zhParams} zh-TW=${zhTwParams}`);
    assert.deepEqual(enParams, zhParams, `placeholder mismatch on key "${key}": zh=${zhParams} en=${enParams}`);
    assert.deepEqual(koParams, zhParams, `placeholder mismatch on key "${key}": zh=${zhParams} ko=${koParams}`);
    assert.deepEqual(jaParams, zhParams, `placeholder mismatch on key "${key}": zh=${zhParams} ja=${jaParams}`);
    assert.deepEqual(arParams, zhParams, `placeholder mismatch on key "${key}": zh=${zhParams} ar=${arParams}`);
    assert.deepEqual(viParams, zhParams, `placeholder mismatch on key "${key}": zh=${zhParams} vi=${viParams}`);

    if (!allowedEnHanKeys.has(key)) {
      assert.equal(hanRe.test(en[key]), false, `unexpected Han character in en-US[${key}]: ${en[key]}`);
      assert.equal(hanRe.test(ko[key]), false, `unexpected Han character in ko-KR[${key}]: ${ko[key]}`);
      assert.equal(hanRe.test(ar[key]), false, `unexpected Han character in ar-SA[${key}]: ${ar[key]}`);
      assert.equal(hanRe.test(vi[key]), false, `unexpected Han character in vi-VN[${key}]: ${vi[key]}`);
    }
  }
  assert.ok(zhTwHanCount >= 3500, `expected >= 3500 Traditional Chinese dictionary entries with Han characters, got ${zhTwHanCount}`);
  assert.ok(jaKanaCount >= 3000, `expected >= 3000 Japanese dictionary entries with kana, got ${jaKanaCount}`);
  assert.ok(viAccentedCount >= 3000, `expected >= 3000 dictionary entries with Vietnamese letters, got ${viAccentedCount}`);
  assert.ok(arArabicCount >= 3000, `expected >= 3000 Arabic dictionary entries with Arabic script, got ${arArabicCount}`);
});

test('production web/src files contain no unintended hardcoded Chinese UI text', async () => {
  const srcRoot = path.join(webRoot, 'src');
  const blockCommentRe = /\/\*[\s\S]*?\*\/|<!--[\s\S]*?-->/g;
  const lineCommentRe = /(?<!:)\/\/.*$/;
  const hanRe = /[\u4e00-\u9fff]/;

  const allowedLineSnippets = new Map([
    ['direction2/Direction2App.vue', ['所有者', '管理员', '成员']],
    ['direction2/i18n/index.ts', ["shortLabel: '中'", "label: '简体中文'", "shortLabel: '繁'", "label: '繁體中文'", "label: '日本語'"]],
    ['direction2/i18n/locales/en-US/common.ts', ["'lang.zh': '简体中文'"]],
    ['direction2/i18n/locales/ko-KR/common.ts', ["'lang.zh': '简体中文'"]],
    ['direction2/i18n/locales/ar-SA/common.ts', ["'lang.zh': '简体中文'"]],
    ['direction2/i18n/locales/vi-VN/common.ts', ["'lang.zh': '简体中文'"]],
    ['direction2/product-brand.ts', ["export const productDescriptor = '企业级AI员工云平台'"]],
    // Canonical MIIT ICP filing number and registered legal entity defaults (restored verbatim in admin settings).
    ['direction2/api/site.ts', [
      "export const DEFAULT_SITE_ICP_FILING = '浙ICP备2023040519号-3'",
      "export const DEFAULT_SITE_COMPANY_NAME = '杭州未知领域有限公司'",
    ]],
    ['direction2/views/HomeDashboard.vue', ["err.message === '接口不存在'"]],
  ]);

  const violations = [];
  async function walk(dir) {
    for (const entry of await fs.readdir(dir, { withFileTypes: true })) {
      const full = path.join(dir, entry.name);
      if (entry.isDirectory()) {
        await walk(full);
        continue;
      }
      if (!/\.(vue|ts|js)$/.test(entry.name)) continue;
      const rel = path.relative(srcRoot, full).split(path.sep).join('/');
      if (
        rel.startsWith('direction2/mock-server/') ||
        rel.startsWith('direction2/i18n/locales/zh-CN/') ||
        rel.startsWith('direction2/i18n/locales/zh-TW/') ||
        rel.startsWith('direction2/i18n/locales/ja-JP/')
      ) continue;

      const text = await fs.readFile(full, 'utf8');
      const stripped = text.replace(blockCommentRe, (m) => '\n'.repeat((m.match(/\n/g) || []).length));
      const allowed = allowedLineSnippets.get(rel) || [];
      stripped.split('\n').forEach((line, idx) => {
        const code = line.replace(lineCommentRe, '');
        if (!hanRe.test(code)) return;
        if (allowed.some((snippet) => code.includes(snippet))) return;
        violations.push(`${rel}:${idx + 1}: ${code.trim().slice(0, 120)}`);
      });
    }
  }
  await walk(srcRoot);
  assert.deepEqual(violations, [], `Found unintended hardcoded Chinese UI text:\n${violations.join('\n')}`);
});

test('frontend source, i18n dictionaries, site scripts, and public content forbid northeast arrow (U+2197)', async () => {
  const blockCommentRe = /\/\*[\s\S]*?\*\/|<!--[\s\S]*?-->/g;
  const lineCommentRe = /(?<!:)\/\/.*$/;
  const arrowRe = /\u2197|&nearr;|&#8599;|&#x2197;|\\u2197|\\u\{2197\}|\\2197/i;
  const targets = [
    { dir: path.join(webRoot, 'src'), exts: /\.(vue|ts|tsx|js|mjs|css|html)$/ },
    { dir: path.join(webRoot, 'public', 'brand'), exts: /\.(js|mjs|css|html)$/ },
    { dir: path.join(webRoot, 'scripts'), exts: /\.(js|mjs|css|html)$/ },
    { dir: path.join(webRoot, 'content'), exts: /\.(html|md|json)$/ },
  ];
  const singleFiles = [
    path.join(webRoot, 'public', 'kiko.html'),
    path.join(webRoot, 'public', 'landing.html'),
  ];

  const violations = [];
  async function inspectFile(full) {
    const rel = path.relative(webRoot, full).split(path.sep).join('/');
    const text = await fs.readFile(full, 'utf8');
    const isCode = /\.(vue|ts|tsx|js|mjs|css|html)$/.test(full);
    const stripped = isCode
      ? text.replace(blockCommentRe, (m) => '\n'.repeat((m.match(/\n/g) || []).length))
      : text;
    stripped.split('\n').forEach((line, idx) => {
      const candidate = /\.(ts|tsx|js|mjs)$/.test(full) ? line.replace(lineCommentRe, '') : line;
      if (arrowRe.test(candidate)) {
        violations.push(`${rel}:${idx + 1}: ${candidate.trim().slice(0, 120)}`);
      }
    });
  }

  async function walk(dir, exts) {
    for (const entry of await fs.readdir(dir, { withFileTypes: true })) {
      const full = path.join(dir, entry.name);
      if (entry.isDirectory()) {
        await walk(full, exts);
      } else if (exts.test(entry.name)) {
        await inspectFile(full);
      }
    }
  }

  for (const target of targets) {
    await walk(target.dir, target.exts);
  }
  for (const file of singleFiles) {
    try {
      await fs.access(file);
    } catch {
      continue;
    }
    await inspectFile(file);
  }

  assert.deepEqual(
    violations,
    [],
    `Found forbidden northeast arrow (U+2197) in frontend/site files:\n${violations.join('\n')}`,
  );
});

test('frontend buttons, links, CTA labels, and i18n action copy forbid decorative right arrows (U+2192)', async () => {
  const rightArrowRe = /\u2192|&rarr;|&#8594;|&#x2192;|\\u2192|\\u\{2192\}|\\2192/i;
  const trailingArrowRe = /(?:\u2192|&rarr;|&#8594;|&#x2192;)\s*$/i;
  const violations = [];

  for (const locale of ['zh-CN', 'zh-TW', 'en-US', 'ko-KR', 'ja-JP', 'ar-SA', 'vi-VN']) {
    const dict = getMessagesForLocale(locale);
    for (const [key, value] of Object.entries(dict)) {
      if (trailingArrowRe.test(value)) {
        violations.push(`i18n:${locale}:${key}: ${value}`);
      }
    }
  }

  const blockCommentRe = /\/\*[\s\S]*?\*\/|<!--[\s\S]*?-->/g;
  const interactiveElRe = /<(button|NButton|a)\b[^>]*>[\s\S]*?<\/\1>/gi;
  const decorativeArrowSpanRe = /<span\b[^>]*class="[^"]*\b(?:arw|k-arrow|k-row-arrow|demo-card-arrow)\b[^"]*"[^>]*>[\s\S]*?<\/span>/gi;
  const repoRoot = path.resolve(webRoot, '..');
  const targets = [
    { dir: path.join(webRoot, 'src'), exts: /\.(vue|ts|tsx|js|mjs|html)$/ },
    { dir: path.join(webRoot, 'public', 'brand'), exts: /\.(js|mjs|html)$/ },
    { dir: path.join(webRoot, 'scripts'), exts: /\.(js|mjs|html)$/ },
    { dir: path.join(webRoot, 'content'), exts: /\.html$/ },
  ];
  const singleFiles = [
    path.join(repoRoot, 'landing.html'),
    path.join(repoRoot, 'landing.en.html'),
    path.join(webRoot, 'public', 'kiko.html'),
    path.join(webRoot, 'public', 'landing.html'),
  ];

  async function inspectFile(full) {
    const rel = path.relative(repoRoot, full).split(path.sep).join('/');
    const text = await fs.readFile(full, 'utf8');
    const stripped = text.replace(blockCommentRe, (m) => '\n'.repeat((m.match(/\n/g) || []).length));
    for (const re of [interactiveElRe, decorativeArrowSpanRe]) {
      re.lastIndex = 0;
      let match;
      while ((match = re.exec(stripped)) !== null) {
        if (!rightArrowRe.test(match[0])) continue;
        const line = stripped.slice(0, match.index).split('\n').length;
        violations.push(`${rel}:${line}: ${match[0].replace(/\s+/g, ' ').trim().slice(0, 120)}`);
      }
    }
  }

  async function walk(dir, exts) {
    for (const entry of await fs.readdir(dir, { withFileTypes: true })) {
      const full = path.join(dir, entry.name);
      if (entry.isDirectory()) {
        await walk(full, exts);
      } else if (exts.test(entry.name)) {
        await inspectFile(full);
      }
    }
  }

  for (const target of targets) {
    await walk(target.dir, target.exts);
  }
  for (const file of singleFiles) {
    try {
      await fs.access(file);
    } catch {
      continue;
    }
    await inspectFile(file);
  }

  assert.deepEqual(
    violations,
    [],
    `Found forbidden decorative right arrow (U+2192) on buttons/links/CTAs:\n${violations.join('\n')}`,
  );
});

test('i18n core resolves URL ?lang=, hash #/?lang=, localStorage, interpolation, URLs, and Naive UI locales', () => {
  resetLocaleState('http://127.0.0.1:5173/');
  assert.equal(initLocale(), 'zh-CN');
  assert.equal(isZh.value, true);
  assert.equal(isEn.value, false);
  assert.equal(summaryLanguage.value, 'zh');
  assert.equal(document.documentElement.lang, 'zh-CN');
  assert.equal(document.documentElement.dir, 'ltr');
  assert.equal(isRtl.value, false);
  assert.equal(documentDir.value, 'ltr');
  assert.equal(naiveLocale.value, zhCN);
  assert.deepEqual(naiveRtl.value, []);
  assert.equal(listSeparator(), '、');
  assert.equal(landingUrl(), '/about/');
  assert.equal(docsUrl('quickstart/'), '/docs/quickstart/');
  assert.equal(blogUrl(), '/blog/');
  assert.equal(templatesUrl('business-analyst/'), '/templates/business-analyst/');

  // Query param ?lang=en overrides default and persists to localStorage.
  resetLocaleState('http://127.0.0.1:5173/login?lang=en');
  assert.equal(initLocale(), 'en-US');
  assert.equal(win.localStorage.getItem(LOCALE_STORAGE_KEY), 'en-US');
  assert.equal(isEn.value, true);
  assert.equal(summaryLanguage.value, 'en');
  assert.equal(document.documentElement.lang, 'en');
  assert.equal(naiveLocale.value, enUS);
  assert.ok(naiveDateLocale.value);
  assert.equal(listSeparator(), ', ');
  assert.equal(landingUrl(), '/en/');
  assert.equal(docsUrl('quickstart/'), '/en/docs/quickstart/');
  assert.equal(blogUrl(), '/en/blog/');
  assert.equal(templatesUrl('business-analyst/'), '/en/templates/business-analyst/');
  assert.equal(withLangQuery('/login'), '/login?lang=en');
  assert.equal(withLangQuery('/login?next=1#top', 'zh-CN'), '/login?next=1&lang=zh#top');

  // Hash query #/?lang=zh overrides stored en-US.
  win.happyDOM.setURL('http://127.0.0.1:5173/#/?view=market&lang=zh');
  assert.equal(initLocale(), 'zh-CN');
  assert.equal(win.localStorage.getItem(LOCALE_STORAGE_KEY), 'zh-CN');

  // Persisted value survives reload without ?lang=.
  setLocale('en-US', { persist: true });
  win.happyDOM.setURL('http://127.0.0.1:5173/');
  assert.equal(initLocale(), 'en-US');

  // Normalization covers variant forms.
  assert.equal(normalizeLocale('en_GB'), 'en-US');
  assert.equal(normalizeLocale('zh-Hans'), 'zh-CN');
  assert.equal(normalizeLocale('zh-TW'), 'zh-TW');
  assert.equal(normalizeLocale('zh_TW'), 'zh-TW');
  assert.equal(normalizeLocale('zh-Hant'), 'zh-TW');
  assert.equal(normalizeLocale('zh-Hant-TW'), 'zh-TW');
  assert.equal(normalizeLocale('zh-HK'), 'zh-TW');
  assert.equal(normalizeLocale('zh-MO'), 'zh-TW');
  assert.equal(normalizeLocale('ja'), 'ja-JP');
  assert.equal(normalizeLocale('ja_JP'), 'ja-JP');
  assert.equal(normalizeLocale('ar'), 'ar-SA');
  assert.equal(normalizeLocale('ar-SA'), 'ar-SA');
  assert.equal(normalizeLocale('ar_EG'), 'ar-SA');
  assert.equal(normalizeLocale('vi'), 'vi-VN');
  assert.equal(normalizeLocale('VI_vn'), 'vi-VN');
  assert.equal(normalizeLocale(''), null);

  // Single-pass interpolation guards against double-interpolation and preserves missing placeholders.
  assert.equal(
    t('common.pagination.summary', { page: '{total}', totalPages: 4, total: 80 }),
    'Page {total} / 4 · 80 total',
  );
  assert.equal(t('common.unit.days', {}), '{count} days');

  // Formatting & localeCompare helpers work cleanly in both locales.
  assert.ok(formatDate('2026-12-08T12:00:00Z').length > 0);
  assert.ok(formatDateTime('2026-12-08T12:00:00Z').length > 0);
  assert.equal(formatDate('not-a-date', undefined, '--'), '--');
  assert.equal(formatNumber(12345), '12,345');
  assert.equal(compareLocaleText('alpha', 'beta') < 0, true);

  // toggleLocale cycles en-US -> ko-KR -> ja-JP -> ar-SA -> vi-VN -> zh-CN -> zh-TW -> en-US.
  assert.equal(toggleLocale(), 'ko-KR');
  assert.equal(currentLocale.value, 'ko-KR');
  assert.equal(docsUrl('quickstart/'), '/ko/docs/quickstart/');
  assert.equal(blogUrl(), '/ko/blog/');
  assert.equal(templatesUrl(), '/ko/templates/');
  assert.equal(withLangQuery('/login'), '/login?lang=ko');
  assert.equal(toggleLocale(), 'ja-JP');
  assert.equal(currentLocale.value, 'ja-JP');
  assert.equal(document.documentElement.lang, 'ja');
  assert.equal(document.documentElement.dir, 'ltr');
  assert.equal(naiveLocale.value, jaJP);
  assert.deepEqual(naiveRtl.value, []);
  assert.equal(summaryLanguage.value, 'ja');
  assert.equal(listSeparator(), '、');
  assert.equal(landingUrl(), '/ja/');
  assert.equal(docsUrl('quickstart/'), '/ja/docs/quickstart/');
  assert.equal(blogUrl(), '/ja/blog/');
  assert.equal(templatesUrl('business-analyst/'), '/ja/templates/business-analyst/');
  assert.equal(withLangQuery('/login'), '/login?lang=ja');
  assert.equal(toggleLocale(), 'ar-SA');
  assert.equal(currentLocale.value, 'ar-SA');
  assert.equal(isAr.value, true);
  assert.equal(isRtl.value, true);
  assert.equal(documentDir.value, 'rtl');
  assert.equal(document.documentElement.lang, 'ar');
  assert.equal(document.documentElement.dir, 'rtl');
  assert.equal(naiveLocale.value, arDZ);
  assert.ok(Array.isArray(naiveRtl.value) && naiveRtl.value.length > 0, 'ar-SA must activate Naive UI RTL styles');
  assert.equal(summaryLanguage.value, 'ar');
  assert.equal(listSeparator(), '، ');
  assert.equal(landingUrl(), '/ar/');
  assert.equal(docsUrl('quickstart/'), '/ar/docs/quickstart/');
  assert.equal(blogUrl(), '/ar/blog/');
  assert.equal(templatesUrl('business-analyst/'), '/ar/templates/business-analyst/');
  assert.equal(withLangQuery('/login'), '/login?lang=ar');
  assert.equal(toggleLocale(), 'vi-VN');
  assert.equal(document.documentElement.lang, 'vi');
  assert.equal(document.documentElement.dir, 'ltr');
  assert.deepEqual(naiveRtl.value, []);
  assert.equal(naiveLocale.value, viVN);
  assert.equal(naiveDateLocale.value, dateViVN);
  assert.equal(summaryLanguage.value, 'vi');
  assert.equal(listSeparator(), ', ');
  assert.equal(formatNumber(12345.67), '12.345,67');
  const date = new Date('2026-12-08T12:00:00Z');
  assert.equal(formatDate(date), date.toLocaleDateString('vi-VN'));
  assert.equal(landingUrl(), '/vi/');
  assert.equal(angelUrl(), '/vi/angel/');
  assert.equal(docsUrl('/quickstart/'), '/vi/docs/quickstart/');
  assert.equal(blogUrl(), '/vi/blog/');
  assert.equal(templatesUrl('business-analyst/'), '/vi/templates/business-analyst/');
  assert.equal(withLangQuery('/login?x=1#join'), '/login?x=1&lang=vi#join');
  assert.equal(toggleLocale(), 'zh-CN');
  assert.equal(currentLocale.value, 'zh-CN');
  assert.equal(isRtl.value, false);
  assert.equal(document.documentElement.dir, 'ltr');
  assert.deepEqual(naiveRtl.value, []);
  assert.equal(toggleLocale(), 'zh-TW');
  assert.equal(currentLocale.value, 'zh-TW');
  assert.equal(document.documentElement.lang, 'zh-TW');
  assert.equal(naiveLocale.value, zhTW);
  assert.equal(summaryLanguage.value, 'zh-TW');
  assert.equal(listSeparator(), '、');
  assert.equal(landingUrl(), '/zh-tw/');
  assert.equal(docsUrl('quickstart/'), '/zh-tw/docs/quickstart/');
  assert.equal(blogUrl(), '/zh-tw/blog/');
  assert.equal(templatesUrl('business-analyst/'), '/zh-tw/templates/business-analyst/');
  assert.equal(withLangQuery('/login'), '/login?lang=zh-tw');
  assert.equal(toggleLocale(), 'en-US');
  assert.equal(currentLocale.value, 'en-US');
});

test('a public language choice survives returning to a workbench URL without lang', async () => {
  resetLocaleState('http://127.0.0.1:5173/?lang=en');
  assert.equal(initLocale(), 'en-US');
  const site = new Window({url:'http://127.0.0.1:5173/ko/docs/'});
  // Separate documents on the same origin share the browser's locale preference.
  Object.defineProperty(site, 'localStorage', {configurable:true, value:win.localStorage});
  try {
    site.document.documentElement.lang = 'ko';
    site.document.body.innerHTML = `
      <a class="k-lang-switch" href="/docs/" hreflang="zh-CN">中文</a>
      <a class="lang-link" href="/zh-tw/" hreflang="zh-TW">繁體中文</a>
      <div class="k-footer-langs"><a href="/ar/docs/" hreflang="ar">العربية</a></div>
      <div class="foot-locales"><a href="/vi/" hreflang="vi">Tiếng Việt</a></div>
      <a href="/ja/blog/post/" hreflang="ja">Related article</a>
      <a class="lang-link" href="https://example.test/en/" hreflang="en">External</a>`;
    const src = await fs.readFile(path.join(webRoot, 'public/brand/site-widget.js'), 'utf8');
    const widget = new Function('window', 'document', 'navigator', 'fetch', 'URL', src);
    widget(site, site.document, site.navigator, async () => Response.json({}), URL);
    await site.happyDOM.waitUntilComplete();
    assert.equal(win.localStorage.getItem(LOCALE_STORAGE_KEY), 'en-US');
    for (const [language, entry, expected] of [
      ['zh-CN', '/employees', 'zh-CN'],
      ['zh-TW', '/login', 'zh-TW'],
      ['ar', '/', 'ar-SA'],
      ['vi', '/register', 'vi-VN'],
      ['ja', '/', 'vi-VN'], // An ordinary article link is not a preference change.
      ['en', '/', 'vi-VN'], // Ignore other origins.
    ]) {
      const link = site.document.querySelector(`a[hreflang="${language}"]`);
      link.addEventListener('click', event => event.preventDefault(), {once:true});
      link.click();
      win.happyDOM.setURL(new URL(entry, site.location.origin).href);
      assert.equal(initLocale(), expected, language);
    }
  } finally {
    site.happyDOM.close();
    resetLocaleState();
  }
});

test('Vietnamese persists across public and workbench entries and uses short language URLs', () => {
  resetLocaleState('http://127.0.0.1:5173/?lang=vi');
  assert.equal(initLocale(), 'vi-VN');
  assert.equal(win.localStorage.getItem(LOCALE_STORAGE_KEY), 'vi-VN');
  setLocale('en-US', { syncUrl: true });
  setLocale('vi-VN', { syncUrl: true });
  assert.equal(win.location.search, '?lang=vi');
  win.happyDOM.setURL('http://127.0.0.1:5173/');
  assert.equal(initLocale(), 'vi-VN');
  resetLocaleState('http://127.0.0.1:5173/#/?lang=vi-VN&view=templates');
  assert.equal(initLocale(), 'vi-VN');
  setLocale('en-US', { syncUrl: true });
  assert.equal(win.location.hash, '#/?lang=en&view=templates');
  setLocale('vi-VN', { syncUrl: true });
  assert.equal(win.location.hash, '#/?lang=vi&view=templates');
  resetLocaleState();
  Object.defineProperty(document, 'referrer', { configurable: true, value: 'http://127.0.0.1:5173/vi/docs/' });
  try {
    assert.equal(initLocale(), 'vi-VN');
  } finally {
    delete document.referrer;
  }
});

test('template-display and resource-display overlay official metadata without mutating raw content', () => {
  resetLocaleState();
  const tpl = {
    builtin_key: 'business-analyst',
    id: 'tpl-1',
    scope: 'official',
    version: 1,
    sequence: 1,
    template_version_id: 'tv-1',
    latest_version_id: 'tv-1',
    published_version_id: 'tv-1',
    has_unpublished_changes: false,
    is_listed: true,
    recommended_rank: 60,
    status: 'published',
    published_at: '2026-12-01T00:00:00Z',
    content: {
      schema_version: 1,
      name: '经营数据分析师',
      avatar: 'cn-v2-01',
      role: 'excel 汇总与对账',
      category: 'analytics',
      industry: 'retail',
      tags: ['数据分析', 'Excel'],
      audience: '经营负责人',
      deliverables: '指标汇总',
      model_requirements: '需启用已验证模型',
      instruction_template: '按{{preference}}计算',
      parameters: [{ key: 'preference', label: '统计口径', description: '', type: 'short_text', required: false, default: '销售额' }],
      packages: [{ package_key: 'core', name: '基础交付', description: '核心能力', onboarding_requirement: 'required', skills: [], plugins: [] }],
      resource_refs: [],
      examples: [{ key: 'first_task', title: '首次试用', text: '示例输入', output: '示例输出', package_keys: ['core'] }],
    },
    card: {
      locales: {
        'zh-tw': {
          name: '營運數據分析師',
          role: 'Excel 彙整與對帳。',
          tags: ['資料分析', 'Excel'],
          audience: '營運負責人',
          deliverables: '指標彙總',
          model_requirements: '需啟用已驗證模型',
          instruction_template: '按{{preference}}計算',
          parameters: { preference: { label: '統計口徑', default: '營收' } },
          packages: { core: { name: '基礎交付', description: '核心能力' } },
          examples: { first_task: { title: '首次試用', text: '範例輸入', output: '範例輸出' } },
        },
        en: {
          name: 'Business Data Analyst',
          role: 'Consolidate Excel workbooks and reconcile records.',
          tags: ['Data Analysis', 'Excel'],
          audience: 'Operations leads',
          deliverables: 'Metric summary',
          model_requirements: 'Requires a verified model',
          instruction_template: 'Calculate by {{preference}}',
          parameters: { preference: { label: 'Metric basis', default: 'Revenue' } },
          packages: { core: { name: 'Core Delivery', description: 'Core skills' } },
          examples: { first_task: { title: 'First Try', text: 'Sample prompt', output: 'Sample output' } },
        },
        ja: {
          name: '経営データアナリスト',
          role: 'Excel ブックの統合と入金突合を行います。',
          tags: ['データ分析', 'Excel'],
          audience: '事業責任者',
          deliverables: 'KPIサマリー',
          model_requirements: '検証済みモデルが必要',
          instruction_template: '{{preference}}で計算',
          parameters: { preference: { label: '集計基準', default: '売上' } },
          packages: { core: { name: 'コアデリバリー', description: 'コア機能' } },
          examples: { first_task: { title: '初回トライアル', text: 'サンプル入力', output: 'サンプル出力' } },
        },
        vi: {
          name: 'Chuyên viên phân tích dữ liệu',
          role: 'Tổng hợp dữ liệu Excel.',
          tags: ['Phân tích dữ liệu', 'Excel'],
          instruction_template: 'Tính theo {{preference}}',
          parameters: { preference: { label: 'Tiêu chí', default: 'Doanh thu' } },
          packages: { core: { name: 'Gói cơ bản', description: 'Kỹ năng chính' } },
          examples: { first_task: { title: 'Dùng thử', text: 'Đầu vào', output: 'Đầu ra' } },
        },
        ar: {
          name: 'محلل بيانات الأعمال',
          role: 'توحيد جداول Excel ومطابقة السجلات.',
          tags: ['تحليل البيانات', 'Excel'],
          audience: 'مديرو العمليات',
          deliverables: 'ملخص المؤشرات',
          model_requirements: 'يتطلب نموذجًا مُتحققًا منه',
          instruction_template: 'احسب وفق {{preference}}',
          parameters: { preference: { label: 'معيار القياس', default: 'الإيرادات' } },
          packages: { core: { name: 'التسليم الأساسي', description: 'القدرات الأساسية' } },
          examples: { first_task: { title: 'التجربة الأولى', text: 'مثال إدخال', output: 'مثال إخراج' } },
        },
      },
    },
  };

  assert.equal(resolveTemplateLocaleCopy(tpl, 'zh-CN'), null);
  assert.equal(localizedTemplateContent(tpl, 'zh-CN').name, '经营数据分析师');
  assert.equal(renderInstruction(tpl.content, { preference: ['A', 'B'] }), '按A、B计算');

  setLocale('en-US', { persist: false });
  const enContent = localizedTemplateContent(tpl, 'en-US');
  assert.equal(enContent.name, 'Business Data Analyst');
  assert.equal(enContent.packages[0].name, 'Core Delivery');
  assert.equal(enContent.parameters[0].label, 'Metric basis');
  assert.equal(enContent.examples[0].title, 'First Try');
  assert.equal(tpl.content.name, '经营数据分析师', 'raw template.content must not be mutated');
  assert.equal(localizedTemplateTag('数据分析', [tpl], 'en-US'), 'Data Analysis');
  assert.equal(localizedTemplateTag('开箱即用', [], 'en-US'), 'Ready to Use');
  assert.equal(localizedTemplateTag('人工审批', [], 'en-US'), 'Human Approval');
  assert.equal(renderInstruction(enContent, { preference: ['A', 'B'] }), 'Calculate by A, B');

  // Resource display helpers react to locale switches and highlights_en fallback.
  assert.equal(categories.dev, 'Engineering');
  const pluginItem = {
    description: 'fallback',
    auth_type: 'api_key',
    shared_connection_state: 'connected',
    card: {
      category: 'research',
      summary_zh: '中文简介',
      summary_zh_tw: '繁體中文簡介',
      summary_en: 'English summary',
      summary_ja: '日本語の概要',
      summary_vi: 'Tóm tắt',
      highlights_vi: 'Tìm kiếm trên web',
      summary_ar: 'ملخص عربي',
      highlights: '中文亮点',
      highlights_zh_tw: '繁體中文亮點',
      highlights_en: 'Web search, page extract',
      highlights_ja: 'Web検索・本文抽出',
      highlights_ar: 'بحث الويب واستخراج الصفحات',
    },
  };
  assert.equal(resourceSummary(pluginItem, 'zh-TW'), '繁體中文簡介');
  assert.equal(resourceHighlights(pluginItem, 'zh-TW'), '繁體中文亮點');
  assert.equal(resourceSummary(pluginItem, 'en'), 'English summary');
  assert.equal(resourceHighlights(pluginItem, 'en'), 'Web search, page extract');
  assert.equal(resourceSummary(pluginItem, 'ja'), '日本語の概要');
  assert.equal(resourceHighlights(pluginItem, 'ja'), 'Web検索・本文抽出');
  assert.equal(resourceSummary(pluginItem, 'ar'), 'ملخص عربي');
  assert.equal(resourceHighlights(pluginItem, 'ar'), 'بحث الويب واستخراج الصفحات');
  assert.equal(resourceSummary(pluginItem, 'vi'), 'Tóm tắt');
  assert.equal(resourceHighlights(pluginItem, 'vi'), 'Tìm kiếm trên web');
  assert.equal(resourceSummary({ card: { summary_en: 'English' } }, 'vi'), 'English');
  assert.equal(resourceHighlights(pluginItem, 'zh'), '中文亮点');
  assert.equal(pluginConnectionLabel(pluginItem), 'Shared · Connected');

  setLocale('zh-TW', { persist: false });
  const zhTwContent = localizedTemplateContent(tpl, 'zh-TW');
  assert.equal(zhTwContent.name, '營運數據分析師');
  assert.equal(zhTwContent.packages[0].name, '基礎交付');
  assert.equal(zhTwContent.parameters[0].label, '統計口徑');
  assert.equal(zhTwContent.examples[0].title, '首次試用');
  assert.equal(localizedTemplateTag('数据分析', [tpl], 'zh-TW'), '資料分析');
  assert.equal(localizedTemplateTag('开箱即用', [], 'zh-TW'), '開箱即用');
  assert.equal(renderInstruction(zhTwContent, { preference: ['A', 'B'] }), '按A、B計算');
  assert.equal(categories.dev, '工程研發');

  setLocale('ja-JP', { persist: false });
  const jaContent = localizedTemplateContent(tpl, 'ja-JP');
  assert.equal(jaContent.name, '経営データアナリスト');
  assert.equal(jaContent.packages[0].name, 'コアデリバリー');
  assert.equal(jaContent.parameters[0].label, '集計基準');
  assert.equal(jaContent.examples[0].title, '初回トライアル');
  assert.equal(localizedTemplateTag('数据分析', [tpl], 'ja-JP'), 'データ分析');
  assert.equal(localizedTemplateTag('开箱即用', [], 'ja-JP'), 'すぐ使える');
  assert.equal(renderInstruction(jaContent, { preference: ['A', 'B'] }), 'A、Bで計算');
  assert.equal(categories.dev, 'エンジニアリング');

  setLocale('vi-VN', { persist: false });
  const viContent = localizedTemplateContent(tpl, 'vi-VN');
  assert.equal(viContent.name, 'Chuyên viên phân tích dữ liệu');
  assert.equal(viContent.packages[0].name, 'Gói cơ bản');
  assert.equal(viContent.parameters[0].label, 'Tiêu chí');
  assert.equal(viContent.examples[0].title, 'Dùng thử');
  assert.equal(localizedTemplateTag('数据分析', [tpl], 'vi-VN'), 'Phân tích dữ liệu');
  assert.equal(localizedTemplateTag('开箱即用', [], 'vi-VN'), 'Dùng ngay');
  assert.equal(renderInstruction(viContent, { preference: ['A', 'B'] }), 'Tính theo A, B');
  assert.equal(tpl.content.name, '经营数据分析师');

  setLocale('ar-SA', { persist: false });
  const arContent = localizedTemplateContent(tpl, 'ar-SA');
  assert.equal(arContent.name, 'محلل بيانات الأعمال');
  assert.equal(arContent.packages[0].name, 'التسليم الأساسي');
  assert.equal(arContent.parameters[0].label, 'معيار القياس');
  assert.equal(arContent.examples[0].title, 'التجربة الأولى');
  assert.ok(/[\u0600-\u06ff]/.test(localizedTemplateTag('数据分析', [tpl], 'ar-SA')));
  assert.ok(/[\u0600-\u06ff]/.test(localizedTemplateTag('开箱即用', [], 'ar-SA')));
  assert.equal(renderInstruction(arContent, { preference: ['A', 'B'] }), 'احسب وفق A، B');
  assert.ok(/[\u0600-\u06ff]/.test(categories.dev));
});

test('LanguageSwitcher, AuthView, and InvitationView update reactively between zh-CN and en-US', async () => {
  resetLocaleState('http://127.0.0.1:5173/login');
  globalThis.fetch = async (url) => {
    if (String(url).includes('/auth/options')) {
      return Response.json({
        password_login_enabled: true,
        password_registration_enabled: true,
        email_code_enabled: false,
        registration_requires_email_verification: false,
        initial_admin_setup: false,
      });
    }
    return Response.json({});
  };

  const host = document.createElement('div');
  document.body.append(host);
  const app = createApp({
    render: () =>
      h(NMessageProvider, null, {
        default: () =>
          h(NDialogProvider, null, {
            default: () => h(AuthView, { onAuthenticated: () => {} }),
          }),
      }),
  });
  app.mount(host);
  await new Promise((r) => setTimeout(r, 30));
  await nextTick();

  assert.ok(host.textContent.includes('企业级AI员工云平台'));
  const langSelect = host.querySelector('select.kiko-lang-select');
  const enBtn = host.querySelector('button[data-locale="en-US"]');
  assert.ok(langSelect || enBtn, 'AuthView must render LanguageSwitcher with en-US option');
  if (langSelect) {
    langSelect.value = 'en-US';
    langSelect.dispatchEvent(new Event('change'));
  } else {
    enBtn.click();
  }
  await nextTick();

  assert.equal(currentLocale.value, 'en-US');
  assert.equal(document.documentElement.lang, 'en');
  assert.equal(win.localStorage.getItem(LOCALE_STORAGE_KEY), 'en-US');
  assert.ok(host.textContent.includes('Enterprise AI Employee Cloud Platform'));
  const docsLink = [...host.querySelectorAll('a')].find((a) => a.getAttribute('href') === '/en/docs/');
  assert.ok(docsLink, 'AuthView docs link must switch to /en/docs/ in en-US');
  const signUpTab = [...host.querySelectorAll('.n-tabs-tab')].find((el) => el.textContent.includes('Sign Up'));
  assert.ok(signUpTab, 'AuthView must render Sign Up tab in en-US');
  signUpTab.click();
  await nextTick();
  assert.ok(host.textContent.includes('Set password'), 'Register form must label password as Set password in en-US');
  assert.equal(host.textContent.includes('optional'), false, 'Register password must not be labeled optional in en-US');
  const koSelect = host.querySelector('select.kiko-lang-select');
  assert.ok(koSelect);
  koSelect.value = 'ko-KR';
  koSelect.dispatchEvent(new Event('change'));
  await nextTick();
  assert.equal(currentLocale.value, 'ko-KR');
  assert.equal(document.documentElement.lang, 'ko-KR');
  assert.equal(win.localStorage.getItem(LOCALE_STORAGE_KEY), 'ko-KR');
  assert.ok(host.textContent.includes('회원가입'));
  assert.ok(host.textContent.includes('비밀번호 설정'));
  assert.ok(host.querySelector('a[href="/ko/docs/"]'), 'AuthView docs link must switch to /ko/docs/');

  koSelect.value = 'zh-TW';
  koSelect.dispatchEvent(new Event('change'));
  await nextTick();
  assert.equal(currentLocale.value, 'zh-TW');
  assert.equal(document.documentElement.lang, 'zh-TW');
  assert.equal(win.localStorage.getItem(LOCALE_STORAGE_KEY), 'zh-TW');
  assert.ok(host.querySelector('a[href="/zh-tw/docs/"]'), 'AuthView docs link must switch to /zh-tw/docs/');

  koSelect.value = 'ja-JP';
  koSelect.dispatchEvent(new Event('change'));
  await nextTick();
  assert.equal(currentLocale.value, 'ja-JP');
  assert.equal(document.documentElement.lang, 'ja');
  assert.equal(win.localStorage.getItem(LOCALE_STORAGE_KEY), 'ja-JP');
  assert.ok(host.querySelector('a[href="/ja/docs/"]'), 'AuthView docs link must switch to /ja/docs/');

  koSelect.value = 'ar-SA';
  koSelect.dispatchEvent(new Event('change'));
  await nextTick();
  assert.equal(currentLocale.value, 'ar-SA');
  assert.equal(document.documentElement.lang, 'ar');
  assert.equal(document.documentElement.dir, 'rtl');
  assert.equal(win.localStorage.getItem(LOCALE_STORAGE_KEY), 'ar-SA');
  assert.ok(host.querySelector('a[href="/ar/docs/"]'), 'AuthView docs link must switch to /ar/docs/');

  koSelect.value = 'vi-VN';
  koSelect.dispatchEvent(new Event('change'));
  await nextTick();
  assert.equal(currentLocale.value, 'vi-VN');
  assert.equal(document.documentElement.dir, 'ltr');
  assert.equal(win.localStorage.getItem(LOCALE_STORAGE_KEY), 'vi-VN');
  assert.ok(host.textContent.includes('Đăng ký'));
  assert.ok(host.querySelector('a[href="/vi/docs/"]'));

  app.unmount();
  host.remove();

  setLocale('en-US', { persist: false });
  // InvitationView also renders in English and shows LanguageSwitcher.
  const invHost = document.createElement('div');
  document.body.append(invHost);
  const invApp = createApp({
    render: () =>
      h(InvitationView, {
        token: 'sample-token',
        user: null,
        invitation: {
          status: 'revoked',
          workspace_name: 'Acme',
          inviter_email: 'admin@example.com',
        },
        loading: false,
        error: '',
      }),
  });
  invApp.mount(invHost);
  await nextTick();
  assert.ok(invHost.querySelector('[data-testid="language-switcher"]'));
  assert.equal(
    /[\u4e00-\u9fff]/.test(
      invHost.textContent
        .replace('简体中文', '')
        .replace('繁體中文', '')
        .replace('日本語', '')
        .replace('中', '')
        .replace('繁', ''),
    ),
    false,
    `unexpected Chinese in EN InvitationView: ${invHost.textContent}`,
  );
  invApp.unmount();
  invHost.remove();
});

test('registerLocale supports adding future languages with automatic en-US -> zh-CN fallback', async () => {
  resetLocaleState();
  registerLocale(
    {
      code: 'fr-FR',
      shortLabel: 'FR',
      label: 'Français',
      htmlLang: 'fr',
      intlLocale: 'fr-FR',
      summaryLang: 'en',
    },
    { 'common.action.save': 'Enregistrer' },
  );
  assert.ok(availableLocales.value.some((opt) => opt.code === 'fr-FR'));
  setLocale('fr-FR', { persist: false });
  assert.equal(document.documentElement.lang, 'fr');
  assert.equal(t('common.action.save'), 'Enregistrer');
  assert.equal(t('common.action.cancel'), 'Cancel', 'missing key in custom locale should fall back to en-US');

  // With > 2 registered locales, LanguageSwitcher automatically switches to a <select> menu.
  const host = document.createElement('div');
  document.body.append(host);
  const app = createApp({ render: () => h(LanguageSwitcher) });
  app.mount(host);
  await nextTick();
  const select = host.querySelector('select.kiko-lang-select');
  assert.ok(select, 'LanguageSwitcher should render <select> when >2 locales are registered');
  assert.equal(select.value, 'fr-FR');
  app.unmount();
  host.remove();
  setLocale('zh-CN', { persist: false });
});
