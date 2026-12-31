import test from 'node:test';
import assert from 'node:assert/strict';
import * as fs from 'node:fs/promises';
import os from 'node:os';
import path from 'node:path';
import { fileURLToPath } from 'node:url';
import { Window } from 'happy-dom';
import { buildContent, parseFrontmatter, safeJsonLd } from '../scripts/build-content.mjs';

const webRoot = path.resolve(path.dirname(fileURLToPath(import.meta.url)), '..');

test('parseFrontmatter parses scalars, inline arrays, string lists, and object lists', () => {
  const sample = `---
title: "Hello: KIKO"
order: 2
featured: true
tags: ["AI员工", "MCP"]
related:
  - /docs/overview/
  - /blog/post/
faq:
  - q: "What is KIKO?"
    a: "KIKO (kikoteam.com) is an AI employee platform."
---

Body paragraph.
`;
  const { data, body } = parseFrontmatter(sample, 'sample.md');
  assert.equal(data.title, 'Hello: KIKO');
  assert.equal(data.order, 2);
  assert.equal(data.featured, true);
  assert.deepEqual(data.tags, ['AI员工', 'MCP']);
  assert.deepEqual(data.related, ['/docs/overview/', '/blog/post/']);
  assert.deepEqual(data.faq, [{ q: 'What is KIKO?', a: 'KIKO (kikoteam.com) is an AI employee platform.' }]);
  assert.equal(body.trim(), 'Body paragraph.');
});

test('safeJsonLd escapes closing script sequences and HTML metacharacters', () => {
  const serialized = safeJsonLd({ text: '</script><img src=x onerror=alert(1)>&' });
  assert.equal(serialized.includes('</script>'), false);
  assert.equal(serialized.includes('<'), false);
  assert.equal(serialized.includes('>'), false);
  assert.deepEqual(JSON.parse(serialized), { text: '</script><img src=x onerror=alert(1)>&' });
});

test('buildContent emits complete HTML, .md mirrors, valid JSON-LD, hreflang, RSS, sitemap, and llms.txt', async t => {
  const tmpOut = await fs.mkdtemp(path.join(os.tmpdir(), 'kiko-ssg-test-'));
  try {
    const res = await buildContent({ webRoot, outDir: tmpOut });
    assert.ok(res.counts.zhDocs >= 12, `expected >=12 zh docs, got ${res.counts.zhDocs}`);
    assert.ok(res.counts.zhPosts >= 8, `expected >=8 zh blog posts, got ${res.counts.zhPosts}`);
    assert.equal(res.counts.zhTwDocs, res.counts.zhDocs, `expected zhTwDocs (${res.counts.zhTwDocs}) === zhDocs (${res.counts.zhDocs})`);
    assert.equal(res.counts.zhTwPosts, res.counts.zhPosts, `expected zhTwPosts (${res.counts.zhTwPosts}) === zhPosts (${res.counts.zhPosts})`);
    assert.equal(res.counts.enDocs, res.counts.zhDocs, `expected enDocs (${res.counts.enDocs}) === zhDocs (${res.counts.zhDocs})`);
    assert.equal(res.counts.enPosts, res.counts.zhPosts, `expected enPosts (${res.counts.enPosts}) === zhPosts (${res.counts.zhPosts})`);
    assert.equal(res.counts.jaDocs, res.counts.zhDocs, `expected jaDocs (${res.counts.jaDocs}) === zhDocs (${res.counts.zhDocs})`);
    assert.equal(res.counts.jaPosts, res.counts.zhPosts, `expected jaPosts (${res.counts.jaPosts}) === zhPosts (${res.counts.zhPosts})`);
    assert.equal(res.counts.arDocs, res.counts.zhDocs, `expected arDocs (${res.counts.arDocs}) === zhDocs (${res.counts.zhDocs})`);
    assert.equal(res.counts.arPosts, res.counts.zhPosts, `expected arPosts (${res.counts.arPosts}) === zhPosts (${res.counts.zhPosts})`);
    assert.equal(res.counts.viDocs, res.counts.zhDocs);
    assert.equal(res.counts.viPosts, res.counts.zhPosts);
    assert.equal(res.counts.hasViLanding, true);
    assert.equal(res.counts.hasViAngel, true);
    assert.equal(res.counts.templates, 7, `expected 7 official templates, got ${res.counts.templates}`);
    assert.equal(res.counts.hasZhLanding, true, 'expected web/content/zh/landing.html to be emitted');
    assert.equal(res.counts.hasZhTwLanding, true, 'expected web/content/zh-tw/landing.html to be emitted');
    assert.equal(res.counts.hasEnLanding, true, 'expected web/content/en/landing.html to be emitted');
    assert.equal(res.counts.hasJaLanding, true, 'expected web/content/ja/landing.html to be emitted');
    assert.equal(res.counts.hasArLanding, true, 'expected web/content/ar/landing.html to be emitted');
    assert.equal(res.counts.hasZhAngel, true, 'expected web/content/zh/angel.html to be emitted');
    assert.equal(res.counts.hasZhTwAngel, true, 'expected web/content/zh-tw/angel.html to be emitted');
    assert.equal(res.counts.hasEnAngel, true, 'expected web/content/en/angel.html to be emitted');
    assert.equal(res.counts.hasJaAngel, true, 'expected web/content/ja/angel.html to be emitted');
    assert.equal(res.counts.hasArAngel, true, 'expected web/content/ar/angel.html to be emitted');

    // Verify essential files exist.
    const requiredFiles = [
      'content-assets/site.css',
      'content-assets/site.js',
      'content-assets/media/cover-guide-2026.webp',
      'content-assets/media/cover-rpa-vs-ai.webp',
      'content-assets/media/cover-team-shift.webp',
      'content-assets/media/cover-openclaw-cloud.webp',
      'about/index.html',
      'angel/index.html',
      'docs/index.html',
      'docs/index.md',
      'docs/overview/index.html',
      'docs/overview.md',
      'docs/quickstart/index.html',
      'docs/quickstart.md',
      'blog/index.html',
      'blog/index.md',
      'blog/rss.xml',
      'blog/ai-digital-employee-guide-2026/index.html',
      'blog/ai-digital-employee-guide-2026.md',
      'zh-tw/index.html',
      'zh-tw/angel/index.html',
      'zh-tw/docs/index.html',
      'zh-tw/docs/index.md',
      'zh-tw/docs/overview/index.html',
      'zh-tw/docs/overview.md',
      'zh-tw/docs/quickstart/index.html',
      'zh-tw/blog/index.html',
      'zh-tw/blog/index.md',
      'zh-tw/blog/rss.xml',
      'zh-tw/blog/enterprise-ai-employee-platform-guide/index.html',
      'zh-tw/templates/index.html',
      'zh-tw/templates/index.md',
      'zh-tw/templates/business-analyst/index.html',
      'zh-tw/templates/business-analyst.md',
      'en/index.html',
      'en/angel/index.html',
      'en/docs/index.html',
      'en/docs/index.md',
      'en/docs/overview/index.html',
      'en/docs/overview.md',
      'en/docs/quickstart/index.html',
      'en/docs/skills-and-mcp/index.html',
      'en/docs/self-hosted-deployment/index.html',
      'en/blog/index.html',
      'en/blog/index.md',
      'en/blog/rss.xml',
      'en/blog/enterprise-ai-employee-platform-guide/index.html',
      'en/blog/coze-dify-betteryeah-vs-kiko/index.html',
      'templates/index.html',
      'templates/index.md',
      'templates/business-analyst/index.html',
      'templates/business-analyst.md',
      'en/templates/index.html',
      'en/templates/index.md',
      'en/templates/business-analyst/index.html',
      'en/templates/business-analyst.md',
      'ja/index.html',
      'ja/angel/index.html',
      'ja/docs/index.html',
      'ja/docs/index.md',
      'ja/docs/overview/index.html',
      'ja/docs/overview.md',
      'ja/docs/quickstart/index.html',
      'ja/blog/index.html',
      'ja/blog/index.md',
      'ja/blog/rss.xml',
      'ja/blog/enterprise-ai-employee-platform-guide/index.html',
      'ja/templates/index.html',
      'ja/templates/index.md',
      'ja/templates/business-analyst/index.html',
      'ja/templates/business-analyst.md',
      'ar/index.html',
      'ar/angel/index.html',
      'ar/docs/index.html',
      'ar/docs/index.md',
      'ar/docs/overview/index.html',
      'ar/docs/overview.md',
      'ar/docs/quickstart/index.html',
      'ar/blog/index.html',
      'ar/blog/index.md',
      'ar/blog/rss.xml',
      'ar/blog/enterprise-ai-employee-platform-guide/index.html',
      'ar/templates/index.html',
      'ar/templates/index.md',
      'ar/templates/business-analyst/index.html',
      'ar/templates/business-analyst.md',
      'vi/index.html',
      'vi/angel/index.html',
      'vi/docs/index.html',
      'vi/docs/index.md',
      'vi/docs/quickstart/index.html',
      'vi/docs/quickstart.md',
      'vi/blog/index.html',
      'vi/blog/index.md',
      'vi/blog/rss.xml',
      'vi/blog/enterprise-ai-employee-platform-guide/index.html',
      'vi/templates/index.html',
      'vi/templates/index.md',
      'vi/templates/business-analyst/index.html',
      'vi/templates/business-analyst.md',
      'sitemap.xml',
      'llms.txt',
      'llms-full.txt',
    ];
    for (const rel of requiredFiles) {
      const stat = await fs.stat(path.join(tmpOut, rel));
      assert.ok(stat.isFile() && stat.size > 0, `expected non-empty file ${rel}`);
    }

    await t.test('public template filters hide nonmatching cards and the empty grid', async () => {
      const window = new Window();
      try {
        const { document } = window;
        const html = await fs.readFile(path.join(tmpOut, 'templates/index.html'), 'utf8');
        document.body.innerHTML = html.match(/<main\b[^>]*>[\s\S]*?<\/main>/)[0];
        const style = document.createElement('style');
        style.textContent = await fs.readFile(path.join(tmpOut, 'content-assets/site.css'), 'utf8');
        document.head.append(style);
        const script = await fs.readFile(path.join(tmpOut, 'content-assets/site.js'), 'utf8');
        new Function('window', 'document', 'Event', script)(window, document, window.Event);

        const grid = document.querySelector('.k-tpl-grid');
        const cards = [...grid.querySelectorAll('[data-k-item]')];
        const search = document.querySelector('[data-k-search]');
        const visible = node => window.getComputedStyle(node).display !== 'none';
        const filter = value => {
          search.value = value;
          search.dispatchEvent(new window.Event('input'));
        };
        assert.equal(cards.filter(visible).length, res.counts.templates);
        const ecommerce = cards.filter(card => card.dataset.kCategory === 'ecommerce');
        assert.ok(ecommerce.length && ecommerce.length < cards.length);
        document.querySelector('[data-k-filter-tab="ecommerce"]').click();
        assert.deepEqual(cards.map(visible), cards.map(card => ecommerce.includes(card)));

        filter('no-matching-template-xyz');
        assert.equal(visible(grid), false);
        assert.equal(visible(document.querySelector('[data-k-empty]')), true);
        filter('');
        assert.equal(visible(grid), true);
        assert.equal(cards.filter(visible).length, ecommerce.length);
        document.querySelector('[data-k-filter-tab="all"]').click();
        assert.equal(cards.filter(visible).length, res.counts.templates);
        filter(cards[0].querySelector('.k-tpl-card-title').textContent);
        assert.equal(cards.filter(visible).length, 1);
      } finally {
        await window.happyDOM.close();
      }
    });

    // Verify every generated HTML page has canonical, meta description, direct content, no noindex, and valid JSON-LD.
    const htmlFiles = [];
    async function walk(dir) {
      for (const entry of await fs.readdir(dir, { withFileTypes: true })) {
        const full = path.join(dir, entry.name);
        if (entry.isDirectory()) await walk(full);
        else if (entry.name.endsWith('.html')) htmlFiles.push(full);
      }
    }
    await walk(tmpOut);
    // Every locale has a product page, an Angel page, three indexes and all template details.
    const expectedHtmlCount = res.pagesCount + 7 * (5 + res.counts.templates);
    assert.equal(htmlFiles.length, expectedHtmlCount);

    const zhLandingPath = path.join(tmpOut, 'about', 'index.html');
    await assert.rejects(fs.access(path.join(tmpOut, '_landing', 'index.html')), 'the zh marketing page moved to /about/ and must not be written to _landing');
    const zhTwLandingPath = path.join(tmpOut, 'zh-tw', 'index.html');
    const enLandingPath = path.join(tmpOut, 'en', 'index.html');
    const koLandingPath = path.join(tmpOut, 'ko', 'index.html');
    const jaLandingPath = path.join(tmpOut, 'ja', 'index.html');
    const arLandingPath = path.join(tmpOut, 'ar', 'index.html');
    const zhAngelPath = path.join(tmpOut, 'angel', 'index.html');
    const zhTwAngelPath = path.join(tmpOut, 'zh-tw', 'angel', 'index.html');
    const enAngelPath = path.join(tmpOut, 'en', 'angel', 'index.html');
    const koAngelPath = path.join(tmpOut, 'ko', 'angel', 'index.html');
    const jaAngelPath = path.join(tmpOut, 'ja', 'angel', 'index.html');
    const arAngelPath = path.join(tmpOut, 'ar', 'angel', 'index.html');
    const viLandingPath = path.join(tmpOut, 'vi', 'index.html');
    const viAngelPath = path.join(tmpOut, 'vi', 'angel', 'index.html');
    const viRootPrefix = `${path.join(tmpOut, 'vi')}${path.sep}`;
    const arRootPrefix = `${path.join(tmpOut, 'ar')}${path.sep}`;
    for (const file of htmlFiles) {
      const html = await fs.readFile(file, 'utf8');
      assert.match(html, /<link rel="canonical" href="https:\/\/www\.kikoteam\.com\/(?:[^"]*\/)?"\s*\/?>/, file);
      assert.match(html, /<meta name="description" content="[^"]+"\s*\/?>/, file);
      assert.match(html, /<meta name="robots" content="index, follow[^"]*"\s*\/?>/, file);
      assert.equal(/<meta name="robots"[^>]*noindex/i.test(html), false, `unexpected noindex meta in ${file}`);
      assert.equal(/\u2197|&nearr;|&#8599;|&#x2197;/i.test(html), false, `unexpected northeast arrow (U+2197) in ${file}`);
      const interactiveRightArrow = [...html.matchAll(/<(a|button)\b[^>]*>[\s\S]*?<\/\1>/gi)]
        .map((m) => m[0])
        .filter((snippet) => /\u2192|&rarr;|&#8594;|&#x2192;/i.test(snippet));
      assert.deepEqual(interactiveRightArrow, [], `unexpected decorative right arrow (U+2192) inside button/link in ${file}`);
      assert.match(html, /<h1>[\s\S]+?<\/h1>/, file);
      const jsonLdMatch = /<script type="application\/ld\+json">\s*([\s\S]*?)\s*<\/script>/.exec(html);
      assert.ok(jsonLdMatch, `missing JSON-LD in ${file}`);
      const parsed = JSON.parse(jsonLdMatch[1]);
      assert.equal(parsed['@context'], 'https://schema.org', file);
      assert.ok(Array.isArray(parsed['@graph']) && parsed['@graph'].length >= 3, file);
      if (file.startsWith(viRootPrefix)) {
        assert.match(html, /<html lang="vi">/, file);
        assert.match(html, /<meta property="og:locale" content="vi_VN"/, file);
        assert.match(html, /href="\/login\?lang=vi"/, file);
        assert.match(html, /href="\/register\?lang=vi"/, file);
        assert.ok(parsed['@graph'].some((node) => node.inLanguage === 'vi'), file);
      } else {
        assert.match(html, /<meta property="og:locale:alternate" content="vi_VN"/, file);
      }
      if (file === viLandingPath) {
        assert.match(html, /Đồng đội AI/);
        assert.match(html, /Đối soát quý III/);
      } else if (file === viAngelPath) {
        assert.match(html, /Chương trình KIKO Angel/);
      } else if (file === zhLandingPath) {
        assert.match(html, /<html lang="zh-CN">/, file);
        assert.match(html, /<link rel="canonical" href="https:\/\/www\.kikoteam\.com\/about\/"\s*\/?>/, file);
        assert.match(html, /hreflang="zh-CN" href="https:\/\/www\.kikoteam\.com\/about\/"/, file);
        assert.match(html, /hreflang="en" href="https:\/\/www\.kikoteam\.com\/en\/"/, file);
        assert.match(html, /href="\/login"/, file);
        assert.match(html, /href="\/en\/"/, file);
      } else if (file === enLandingPath) {
        assert.match(html, /<html lang="en">/, file);
        assert.match(html, /hreflang="zh-CN" href="https:\/\/www\.kikoteam\.com\/about\/"/, file);
        assert.match(html, /href="\/about\/" hreflang="zh-CN"/, file);
        assert.match(html, /hreflang="en" href="https:\/\/www\.kikoteam\.com\/en\/"/, file);
        assert.match(html, /href="\/login\?lang=en"/, file);
        assert.match(html, /href="\/en\/angel\/"/, file);
      } else if (file === zhAngelPath) {
        assert.match(html, /<html lang="zh-CN">/, file);
        assert.match(html, /<link rel="canonical" href="https:\/\/www\.kikoteam\.com\/angel\/"\s*\/?>/, file);
        assert.match(html, /hreflang="zh-CN" href="https:\/\/www\.kikoteam\.com\/angel\/"/, file);
        assert.match(html, /hreflang="en" href="https:\/\/www\.kikoteam\.com\/en\/angel\/"/, file);
        assert.match(html, /href="\/login"/, file);
        assert.match(html, /href="\/en\/angel\/"/, file);
      } else if (file === enAngelPath) {
        assert.match(html, /<html lang="en">/, file);
        assert.match(html, /<link rel="canonical" href="https:\/\/www\.kikoteam\.com\/en\/angel\/"\s*\/?>/, file);
        assert.match(html, /hreflang="zh-CN" href="https:\/\/www\.kikoteam\.com\/angel\/"/, file);
        assert.match(html, /hreflang="en" href="https:\/\/www\.kikoteam\.com\/en\/angel\/"/, file);
        assert.match(html, /href="\/login\?lang=en"/, file);
        assert.match(html, /href="\/angel\/"/, file);
      } else if (file === zhTwLandingPath) {
        assert.match(html, /<html lang="zh-TW">/, file);
        assert.match(html, /hreflang="zh-TW" href="https:\/\/www\.kikoteam\.com\/zh-tw\/"/, file);
        assert.match(html, /href="\/login\?lang=zh-tw"/, file);
      } else if (file === zhTwAngelPath) {
        assert.match(html, /<html lang="zh-TW">/, file);
        assert.match(html, /hreflang="zh-TW" href="https:\/\/www\.kikoteam\.com\/zh-tw\/angel\/"/, file);
        assert.match(html, /href="\/login\?lang=zh-tw"/, file);
      } else if (file === koLandingPath) {
        assert.match(html, /<html lang="ko-KR">/, file);
        assert.match(html, /hreflang="ko" href="https:\/\/www\.kikoteam\.com\/ko\/"/, file);
        assert.match(html, /href="\/login\?lang=ko"/, file);
      } else if (file === koAngelPath) {
        assert.match(html, /<html lang="ko-KR">/, file);
        assert.match(html, /hreflang="ko" href="https:\/\/www\.kikoteam\.com\/ko\/angel\/"/, file);
        assert.match(html, /href="\/login\?lang=ko"/, file);
      } else if (file === jaLandingPath) {
        assert.match(html, /<html lang="ja">/, file);
        assert.match(html, /hreflang="ja" href="https:\/\/www\.kikoteam\.com\/ja\/"/, file);
        assert.match(html, /href="\/login\?lang=ja"/, file);
      } else if (file === jaAngelPath) {
        assert.match(html, /<html lang="ja">/, file);
        assert.match(html, /hreflang="ja" href="https:\/\/www\.kikoteam\.com\/ja\/angel\/"/, file);
        assert.match(html, /href="\/login\?lang=ja"/, file);
      } else if (file === arLandingPath) {
        assert.match(html, /<html lang="ar" dir="rtl">/, file);
        assert.match(html, /hreflang="ar" href="https:\/\/www\.kikoteam\.com\/ar\/"/, file);
        assert.match(html, /href="\/login\?lang=ar"/, file);
      } else if (file === arAngelPath) {
        assert.match(html, /<html lang="ar" dir="rtl">/, file);
        assert.match(html, /hreflang="ar" href="https:\/\/www\.kikoteam\.com\/ar\/angel\/"/, file);
        assert.match(html, /href="\/login\?lang=ar"/, file);
      } else {
        if (file.startsWith(arRootPrefix)) {
          assert.match(html, /<html lang="ar" dir="rtl">/, file);
        }
        assert.match(html, /<link rel="alternate" type="text\/markdown"/, file);
        assert.match(html, /class="k-lang-switch"[^>]*>(?:EN|中文|繁體|KO|한국어|JA|日本語|AR|العربية|Tiếng Việt)<\/a>/, `missing language switcher label in ${file}`);
      }
    }

    // Every generated locale selector must use an emitted route. Article
    // translations are joined by translationKey, even when their slugs differ.
    const expectedGuide = {
      'zh-CN': '/blog/ai-digital-employee-guide-2026/',
      'zh-TW': '/zh-tw/blog/enterprise-ai-employee-platform-guide/',
      en: '/en/blog/enterprise-ai-employee-platform-guide/',
      ko: '/ko/blog/enterprise-ai-employee-platform-guide/',
      ja: '/ja/blog/enterprise-ai-employee-platform-guide/',
      ar: '/ar/blog/enterprise-ai-employee-platform-guide/',
      vi: '/vi/blog/enterprise-ai-employee-platform-guide/',
    };
    const expectedDocs = { 'zh-CN': '/docs/quickstart/', 'zh-TW': '/zh-tw/docs/quickstart/', en: '/en/docs/quickstart/', ko: '/ko/docs/quickstart/', ja: '/ja/docs/quickstart/', ar: '/ar/docs/quickstart/', vi: '/vi/docs/quickstart/' };
    const expectedIndex = { 'zh-CN': '/docs/', 'zh-TW': '/zh-tw/docs/', en: '/en/docs/', ko: '/ko/docs/', ja: '/ja/docs/', ar: '/ar/docs/', vi: '/vi/docs/' };
    const expectedTemplate = { 'zh-CN': '/templates/business-analyst/', 'zh-TW': '/zh-tw/templates/business-analyst/', en: '/en/templates/business-analyst/', ko: '/ko/templates/business-analyst/', ja: '/ja/templates/business-analyst/', ar: '/ar/templates/business-analyst/', vi: '/vi/templates/business-analyst/' };
    const switchLinks = html => Object.fromEntries([...html.matchAll(/<a class="k-lang-switch" href="([^"]+)" hreflang="([^"]+)">/g)].map(([, href, lang]) => [lang, href]));
    async function assertMappedSwitches(expected) {
      for (const [locale, route] of Object.entries(expected)) {
        const html = await fs.readFile(path.join(tmpOut, route.slice(1), 'index.html'), 'utf8');
        const otherLocales = Object.fromEntries(Object.entries(expected).filter(([lang]) => lang !== locale));
        assert.deepEqual(switchLinks(html), otherLocales, `language switch routes for ${route}`);
        for (const [lang, href] of Object.entries(expected)) {
          assert.ok(html.includes(`hreflang="${lang}" href="https://www.kikoteam.com${href}"`), `missing alternate ${lang}:${href} on ${route}`);
        }
      }
    }
    for (const expected of [expectedGuide, expectedDocs, expectedIndex, expectedTemplate]) await assertMappedSwitches(expected);
    for (const [routes, targets] of [
      [['about/', 'zh-tw/', 'en/', 'ko/', 'ja/', 'ar/', 'vi/'], [['zh-TW', '/zh-tw/'], ['ko', '/ko/'], ['ja', '/ja/'], ['ar', '/ar/'], ['vi', '/vi/']]],
      [['angel/', 'zh-tw/angel/', 'en/angel/', 'ko/angel/', 'ja/angel/', 'ar/angel/', 'vi/angel/'], [['zh-TW', '/zh-tw/angel/'], ['ko', '/ko/angel/'], ['ja', '/ja/angel/'], ['ar', '/ar/angel/'], ['vi', '/vi/angel/']]],
    ]) {
      for (const route of routes) {
        const html = await fs.readFile(path.join(tmpOut, route, 'index.html'), 'utf8');
        for (const [lang, target] of targets) {
          assert.ok(html.includes(`hreflang="${lang}" href="https://www.kikoteam.com${target}"`), `missing ${lang} SEO alternate on ${route}`);
          assert.ok(html.includes(`class="lang-link" href="${target}" hreflang="${lang}"`), `missing ${lang} language selection on ${route}`);
        }
      }
    }

    for (const file of htmlFiles) {
      const html = await fs.readFile(file, 'utf8');
      for (const [lang, href] of Object.entries(switchLinks(html))) {
        assert.ok(href.endsWith('/'), `non-canonical ${lang} language route on ${file}: ${href}`);
        const target = await fs.stat(path.join(tmpOut, href.slice(1), 'index.html'));
        assert.ok(target.isFile(), `missing language target ${href} from ${file}`);
      }
      // Verify actual Traditional Chinese, Korean, Japanese, Arabic, and Vietnamese content links (including .md mirrors and feeds).
      for (const [, href] of html.matchAll(/href="(\/(?:zh-tw|ko|ja|ar|vi)\/(?:docs|blog|templates)(?:\/[^"#?]*)?)(?:[?#][^"]*)?"/g)) {
        const target = href.endsWith('/') ? path.join(tmpOut, href.slice(1), 'index.html') : path.join(tmpOut, href.slice(1));
        assert.ok((await fs.stat(target)).isFile(), `missing localized content target ${href} from ${file}`);
      }
    }

    // Check inline signup links independently of the header and footer CTAs.
    for (const lang of ['zh-tw', 'en', 'ko', 'ja', 'ar', 'vi']) {
      const signup = `/register?lang=${lang}`;
      for (const slug of ['docs/quickstart', 'blog/openclaw-vs-kiko-cloud']) {
        const route = `${lang}/${slug}`;
        const html = await fs.readFile(path.join(tmpOut, route, 'index.html'), 'utf8');
        const article = html.match(/<article\b[^>]*data-k-article[^>]*>[\s\S]*?<\/article>/)?.[0];
        assert.ok(article?.includes(`href="${signup}"`), `missing inline ${signup} on ${route}`);
        const mirror = await fs.readFile(path.join(tmpOut, `${route}.md`), 'utf8');
        assert.ok(mirror.includes(`](${signup})`), `missing inline ${signup} in ${route}.md`);
      }
    }

    // Verify EN and AR pages route auth CTAs with ?lang=, interactive Home to /?lang=, unified 5-item nav, 7-locale dropdown, footer, and localize inline SVG blog diagrams.
    const enComparePost = await fs.readFile(path.join(tmpOut, 'en/blog/coze-dify-betteryeah-vs-kiko/index.html'), 'utf8');
    assert.match(enComparePost, /class="k-brand" href="\/\?lang=en"/);
    assert.match(enComparePost, /<nav class="k-breadcrumb"[^>]*>\s*<a href="\/\?lang=en">Home<\/a>/);
    assert.match(enComparePost, /<a href="\/employees\?lang=en">AI Employees<\/a>/);
    assert.match(enComparePost, /<a href="\/en\/">Product<\/a>/);
    assert.match(enComparePost, /<a href="\/en\/docs\/">Docs<\/a>/);
    assert.match(enComparePost, /<a href="\/en\/blog\/" class="is-active">Blog<\/a>/);
    assert.match(enComparePost, /<a href="\/en\/angel\/">Angel Program<\/a>/);
    assert.match(enComparePost, /class="k-gh-link" href="https:\/\/github\.com\/unrealm-ai\/kikonow"[^>]*><svg[^>]*>[\s\S]*?<\/svg><span>GitHub<\/span><\/a>/);
    assert.match(enComparePost, /class="k-lang-menu"/);
    assert.match(enComparePost, /class="k-mobile-nav"/);
    assert.match(enComparePost, /href="\/login\?lang=en">Sign in<\/a>/);
    assert.match(enComparePost, /class="k-btn-primary" href="\/register\?lang=en">Start free<\/a>/);
    assert.match(enComparePost, /<h3>Product<\/h3>[\s\S]*?href="\/\?lang=en">Home<\/a>[\s\S]*?href="\/employees\?lang=en">AI Employees<\/a>[\s\S]*?href="\/en\/">Product<\/a>[\s\S]*?href="\/en\/angel\/">Angel Program<\/a>[\s\S]*?href="\/en\/templates\/">Template Catalog<\/a>/);
    assert.match(enComparePost, /<h3>Resources &amp; Contact<\/h3>[\s\S]*?data-kiko-site-contact-trigger[\s\S]*?data-kiko-site-company[\s\S]*?\/llms\.txt[\s\S]*?\/sitemap\.xml[\s\S]*?\/en\/blog\/rss\.xml/);
    assert.match(enComparePost, /data-kiko-site-meta/);
    assert.match(enComparePost, /KIKO · Role AI Employees/);
    assert.equal(enComparePost.includes('岗位型 AI 员工'), false);
    const enPostJsonLd = JSON.parse(/<script type="application\/ld\+json">\s*([\s\S]*?)\s*<\/script>/.exec(enComparePost)[1]);
    const enPostBreadcrumbs = enPostJsonLd['@graph'].find((n) => n['@type'] === 'BreadcrumbList');
    assert.equal(enPostBreadcrumbs.itemListElement[0].item, 'https://www.kikoteam.com/en/');

    const arComparePost = await fs.readFile(path.join(tmpOut, 'ar/blog/coze-dify-betteryeah-vs-kiko/index.html'), 'utf8');
    assert.match(arComparePost, /<html lang="ar" dir="rtl">/);
    assert.match(arComparePost, /class="k-brand" href="\/\?lang=ar"/);
    assert.match(arComparePost, /<a href="\/employees\?lang=ar">موظفو AI<\/a>/);
    assert.match(arComparePost, /<a href="\/ar\/">المنتج<\/a>/);
    assert.match(arComparePost, /<a href="\/ar\/blog\/" class="is-active">المدونة<\/a>/);
    assert.match(arComparePost, /<a href="\/ar\/angel\/">برنامج Angel<\/a>/);
    assert.match(arComparePost, /href="\/login\?lang=ar"/);
    assert.match(arComparePost, /href="\/register\?lang=ar"/);
    assert.match(arComparePost, /[\u0600-\u06ff]/);
    assert.equal(arComparePost.includes('岗位型 AI 员工'), false);

    // Verify all 7 locales route interactive Home, Employees, Product, Docs, Blog, and Angel correctly.
    for (const [docRel, homeHref, empHref, prodHref, angelHref] of [
      ['docs/index.html', '/', '/employees', '/about/', '/angel/'],
      ['zh-tw/docs/index.html', '/?lang=zh-tw', '/employees?lang=zh-tw', '/zh-tw/', '/zh-tw/angel/'],
      ['en/docs/index.html', '/?lang=en', '/employees?lang=en', '/en/', '/en/angel/'],
      ['ko/docs/index.html', '/?lang=ko', '/employees?lang=ko', '/ko/', '/ko/angel/'],
      ['ja/docs/index.html', '/?lang=ja', '/employees?lang=ja', '/ja/', '/ja/angel/'],
      ['vi/docs/index.html', '/?lang=vi', '/employees?lang=vi', '/vi/', '/vi/angel/'],
      ['ar/docs/index.html', '/?lang=ar', '/employees?lang=ar', '/ar/', '/ar/angel/'],
    ]) {
      const html = await fs.readFile(path.join(tmpOut, docRel), 'utf8');
      assert.ok(html.includes(`class="k-brand" href="${homeHref}"`), `expected brand href ${homeHref} in ${docRel}`);
      assert.ok(html.includes(`href="${empHref}"`), `expected employees href ${empHref} in ${docRel}`);
      assert.ok(html.includes(`href="${prodHref}"`), `expected product href ${prodHref} in ${docRel}`);
      assert.ok(html.includes(`href="${angelHref}"`), `expected angel href ${angelHref} in ${docRel}`);
    }

    const viComparePost = await fs.readFile(path.join(tmpOut, 'vi/blog/coze-dify-betteryeah-vs-kiko/index.html'), 'utf8');
    assert.match(viComparePost, /KIKO · Nhân viên AI theo vị trí/);
    assert.match(viComparePost, /href="\/vi\/docs\/">Tài liệu<\/a>/);
    const viQuickstart = await fs.readFile(path.join(tmpOut, 'vi/docs/quickstart.md'), 'utf8');
    assert.match(viQuickstart, /Bắt đầu trong 5 phút/);
    assert.match(viQuickstart, /\/register\?lang=vi/);
    const viTplDetail = await fs.readFile(path.join(tmpOut, 'vi/templates/business-analyst/index.html'), 'utf8');
    assert.match(viTplDetail, /Chuyên viên phân tích dữ liệu kinh doanh/);
    assert.match(viTplDetail, /Gộp bảng tính Excel và kiểm tra công thức/);

    // Verify bidirectional hreflang on public template marketplace pages and AI Employees active state.
    const zhTplDetail = await fs.readFile(path.join(tmpOut, 'templates/business-analyst/index.html'), 'utf8');
    assert.match(zhTplDetail, /hreflang="zh-CN" href="https:\/\/www\.kikoteam\.com\/templates\/business-analyst\/"/);
    assert.match(zhTplDetail, /hreflang="en" href="https:\/\/www\.kikoteam\.com\/en\/templates\/business-analyst\/"/);
    assert.match(zhTplDetail, /hreflang="ar" href="https:\/\/www\.kikoteam\.com\/ar\/templates\/business-analyst\/"/);
    assert.match(zhTplDetail, /"@type": "SoftwareApplication"/);
    assert.match(zhTplDetail, /<a href="\/employees" class="is-active">AI 员工<\/a>/);
    const zhTwTplDetail = await fs.readFile(path.join(tmpOut, 'zh-tw/templates/business-analyst/index.html'), 'utf8');
    assert.match(zhTwTplDetail, /營運數據分析師/);
    assert.match(zhTwTplDetail, /Excel 合併與公式校驗/);
    assert.match(zhTwTplDetail, /<a href="\/employees\?lang=zh-tw" class="is-active">AI 員工<\/a>/);
    assert.match(zhTwTplDetail, /href="\/login\?lang=zh-tw"/);
    const enTplDetail = await fs.readFile(path.join(tmpOut, 'en/templates/business-analyst/index.html'), 'utf8');
    assert.match(enTplDetail, /Business Data Analyst/);
    assert.match(enTplDetail, /class="k-brand" href="\/\?lang=en"/);
    assert.match(enTplDetail, /<nav class="k-breadcrumb"[^>]*>\s*<a href="\/\?lang=en">Home<\/a>/);
    assert.match(enTplDetail, /<a href="\/employees\?lang=en" class="is-active">AI Employees<\/a>/);
    assert.match(enTplDetail, /href="\/login\?lang=en"/);
    const jaTplDetail = await fs.readFile(path.join(tmpOut, 'ja/templates/business-analyst/index.html'), 'utf8');
    assert.match(jaTplDetail, /経営データアナリスト/);
    assert.match(jaTplDetail, /Excel 統合・数式検証/);
    assert.match(jaTplDetail, /<a href="\/employees\?lang=ja" class="is-active">AI 社員<\/a>/);
    assert.match(jaTplDetail, /href="\/login\?lang=ja"/);
    const arTplDetail = await fs.readFile(path.join(tmpOut, 'ar/templates/business-analyst/index.html'), 'utf8');
    assert.match(arTplDetail, /<html lang="ar" dir="rtl">/);
    assert.match(arTplDetail, /<a href="\/employees\?lang=ar" class="is-active">موظفو AI<\/a>/);
    assert.match(arTplDetail, /[\u0600-\u06ff]/);
    assert.match(arTplDetail, /href="\/login\?lang=ar"/);

    // If running inside full repo checkout (not Docker web-only build), verify root landing pages match web/content copies.
    for (const [rootName, webRel] of [
      ['landing.html', path.join('content', 'zh', 'landing.html')],
      ['landing.en.html', path.join('content', 'en', 'landing.html')],
    ]) {
      const repoLanding = path.resolve(webRoot, '..', rootName);
      try {
        const rootCopy = await fs.readFile(repoLanding, 'utf8');
        const webCopy = await fs.readFile(path.join(webRoot, webRel), 'utf8');
        assert.equal(webCopy, rootCopy, `web/${webRel} is out of sync with ${rootName}`);
      } catch (err) {
        if (!err || err.code !== 'ENOENT') throw err;
      }
    }

    // Verify bidirectional hreflang on paired zh/en quickstart pages & HowTo + FAQPage schemas.
    const zhQuickstart = await fs.readFile(path.join(tmpOut, 'docs/quickstart/index.html'), 'utf8');
    assert.match(zhQuickstart, /hreflang="zh-CN" href="https:\/\/www\.kikoteam\.com\/docs\/quickstart\/"/);
    assert.match(zhQuickstart, /hreflang="en" href="https:\/\/www\.kikoteam\.com\/en\/docs\/quickstart\/"/);
    assert.match(zhQuickstart, /hreflang="x-default" href="https:\/\/www\.kikoteam\.com\/docs\/quickstart\/"/);
    assert.match(zhQuickstart, /"@type": "HowTo"/);
    assert.match(zhQuickstart, /"@type": "FAQPage"/);
    assert.match(zhQuickstart, /class="k-alert k-alert-important"/);

    // Verify GitHub alerts do not leak literal [!TIP] / [!NOTE] / [!IMPORTANT] tokens.
    const zhDeploy = await fs.readFile(path.join(tmpOut, 'docs/self-hosted-deployment/index.html'), 'utf8');
    assert.equal(zhDeploy.includes('[!CAUTION]'), false);
    assert.match(zhDeploy, /class="k-alert k-alert-caution"/);

    // Verify sitemap.xml contains expected count & xhtml:link alternates.
    const sitemap = await fs.readFile(path.join(tmpOut, 'sitemap.xml'), 'utf8');
    const locCount = (sitemap.match(/<loc>/g) || []).length;
    assert.equal(locCount, expectedHtmlCount + 1); // The interactive home route is also indexed.
    assert.match(sitemap, /<loc>https:\/\/www\.kikoteam\.com\/vi\/angel\/<\/loc>/);
    assert.match(sitemap, /<loc>https:\/\/www\.kikoteam\.com\/vi\/templates\/business-analyst\/<\/loc>/);
    assert.match(sitemap, /hreflang="vi" href="https:\/\/www\.kikoteam\.com\/vi\/blog\/enterprise-ai-employee-platform-guide\/"/);
    assert.match(sitemap, /xmlns:xhtml="http:\/\/www\.w3\.org\/1999\/xhtml"/);
    assert.match(sitemap, /<loc>https:\/\/www\.kikoteam\.com\/about\/<\/loc>/);
    assert.match(sitemap, /https:\/\/www\.kikoteam\.com\/zh-tw\//);
    assert.match(sitemap, /https:\/\/www\.kikoteam\.com\/en\//);
    assert.match(sitemap, /https:\/\/www\.kikoteam\.com\/ja\//);
    assert.match(sitemap, /https:\/\/www\.kikoteam\.com\/ar\//);
    assert.match(sitemap, /https:\/\/www\.kikoteam\.com\/angel\//);
    assert.match(sitemap, /https:\/\/www\.kikoteam\.com\/zh-tw\/angel\//);
    assert.match(sitemap, /https:\/\/www\.kikoteam\.com\/en\/angel\//);
    assert.match(sitemap, /https:\/\/www\.kikoteam\.com\/ja\/angel\//);
    assert.match(sitemap, /https:\/\/www\.kikoteam\.com\/ar\/angel\//);
    assert.match(sitemap, /https:\/\/www\.kikoteam\.com\/templates\/business-analyst\//);
    assert.match(sitemap, /https:\/\/www\.kikoteam\.com\/zh-tw\/templates\/business-analyst\//);
    assert.match(sitemap, /https:\/\/www\.kikoteam\.com\/en\/templates\/business-analyst\//);
    assert.match(sitemap, /https:\/\/www\.kikoteam\.com\/ja\/templates\/business-analyst\//);
    assert.match(sitemap, /https:\/\/www\.kikoteam\.com\/ar\/templates\/business-analyst\//);
    assert.match(sitemap, /https:\/\/www\.kikoteam\.com\/zh-tw\/blog\/enterprise-ai-employee-platform-guide\//);
    assert.match(sitemap, /https:\/\/www\.kikoteam\.com\/en\/blog\/enterprise-ai-employee-platform-guide\//);
    assert.match(sitemap, /https:\/\/www\.kikoteam\.com\/ja\/blog\/enterprise-ai-employee-platform-guide\//);
    assert.match(sitemap, /https:\/\/www\.kikoteam\.com\/ar\/blog\/enterprise-ai-employee-platform-guide\//);

    // Verify RSS feeds list posts.
    const zhRss = await fs.readFile(path.join(tmpOut, 'blog/rss.xml'), 'utf8');
    assert.equal((zhRss.match(/<item>/g) || []).length, res.counts.zhPosts);
    const zhTwRss = await fs.readFile(path.join(tmpOut, 'zh-tw/blog/rss.xml'), 'utf8');
    assert.equal((zhTwRss.match(/<item>/g) || []).length, res.counts.zhTwPosts);
    const enRss = await fs.readFile(path.join(tmpOut, 'en/blog/rss.xml'), 'utf8');
    assert.equal((enRss.match(/<item>/g) || []).length, res.counts.enPosts);
    const jaRss = await fs.readFile(path.join(tmpOut, 'ja/blog/rss.xml'), 'utf8');
    assert.equal((jaRss.match(/<item>/g) || []).length, res.counts.jaPosts);
    const viRss = await fs.readFile(path.join(tmpOut, 'vi/blog/rss.xml'), 'utf8');
    assert.equal((viRss.match(/<item>/g) || []).length, res.counts.viPosts);
    const arRss = await fs.readFile(path.join(tmpOut, 'ar/blog/rss.xml'), 'utf8');
    assert.equal((arRss.match(/<item>/g) || []).length, res.counts.arPosts);

    // Verify llms.txt references docs, blog, en pages, and .md mirrors.
    const llms = await fs.readFile(path.join(tmpOut, 'llms.txt'), 'utf8');
    assert.match(llms, /https:\/\/www\.kikoteam\.com\/en\//);
    assert.match(llms, /https:\/\/www\.kikoteam\.com\/angel\//);
    assert.match(llms, /https:\/\/www\.kikoteam\.com\/en\/angel\//);
    assert.match(llms, /https:\/\/www\.kikoteam\.com\/templates\//);
    assert.match(llms, /https:\/\/www\.kikoteam\.com\/en\/templates\//);
    assert.match(llms, /https:\/\/www\.kikoteam\.com\/docs\//);
    assert.match(llms, /https:\/\/www\.kikoteam\.com\/blog\//);
    assert.match(llms, /https:\/\/www\.kikoteam\.com\/en\/docs\//);
    assert.match(llms, /https:\/\/www\.kikoteam\.com\/docs\/quickstart\.md/);

    // Verify committed public/ SEO files stay synchronized with SSG output.
    for (const pubFile of ['sitemap.xml', 'llms.txt', 'llms-full.txt']) {
      const committed = await fs.readFile(path.join(webRoot, 'public', pubFile), 'utf8');
      const generated = await fs.readFile(path.join(tmpOut, pubFile), 'utf8');
      assert.equal(committed, generated, `web/public/${pubFile} is stale; run npm run sync:seo`);
    }
  } finally {
    await fs.rm(tmpOut, { recursive: true, force: true });
  }
});
