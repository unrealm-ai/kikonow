import test from 'node:test';
import assert from 'node:assert/strict';
import fs from 'node:fs/promises';
import os from 'node:os';
import path from 'node:path';
import { fileURLToPath } from 'node:url';
import {
  checkCatalogI18n,
  checkDocsAndBlogI18n,
  checkLandingPagesI18n,
  checkReadmeI18n,
  runAllI18nChecks,
  slugifyHeading,
} from './check-i18n.mjs';

const __dirname = path.dirname(fileURLToPath(import.meta.url));
const repoRoot = path.resolve(__dirname, '../..');

async function copyFileInto(srcAbs, dstAbs) {
  await fs.mkdir(path.dirname(dstAbs), { recursive: true });
  await fs.copyFile(srcAbs, dstAbs);
}

async function createMinimalReadmeFixture() {
  const dir = await fs.mkdtemp(path.join(os.tmpdir(), 'kiko-i18n-test-'));
  const filesToCopy = [
    'README.md',
    'docs/zh-CN/README.md',
    'docs/zh-TW/README.md',
    'docs/ja-JP/README.md',
    'docs/ko-KR/README.md',
    'docs/ar-SA/README.md',
    'LICENSE',
    'NOTICE',
    'SECURITY.md',
    'backend/go.mod',
    'web/package.json',
    'web/public/brand/mark.svg',
    'web/public/brand/community-group-qr.jpg',
    'docs/README.md',
    'docs/deployment.md',
    'docs/spec/tagged-multiarch-release.md',
    'docs/architecture/README.md',
    'docs/architecture/domain-model.md',
    'docs/architecture/conversation-lifecycle.md',
    'docs/guides/channels-and-collaboration.md',
    'docs/guides/employees-and-capabilities.md',
    'sandbox-runner/docs/execution-modes.md',
    'agent-engine/docs/builtin-claude-code.md',
    'docs/assets/readme/preview-carousel-en.webp',
    'docs/assets/readme/preview-carousel-zh.webp',
    'docs/architecture/assets/architecture-en.png',
    'docs/architecture/assets/architecture-zh.png',
  ];
  for (const rel of filesToCopy) {
    await copyFileInto(path.join(repoRoot, rel), path.join(dir, rel));
  }
  return dir;
}

test('slugifyHeading matches GitHub anchors for English, Chinese, Japanese, and Arabic headings', () => {
  assert.equal(slugifyHeading('Quick Start'), 'quick-start');
  assert.equal(slugifyHeading('快速开始'), '快速开始');
  assert.equal(slugifyHeading('快速開始'), '快速開始');
  assert.equal(slugifyHeading('クイックスタート'), 'クイックスタート');
  assert.equal(slugifyHeading('빠른 시작'), '빠른-시작');
  assert.equal(slugifyHeading('البدء السريع'), 'البدء-السريع');
  assert.equal(slugifyHeading('功能状态'), '功能状态');
});

test('repository passes all multi-language i18n checks (README, docs, landing, catalog)', () => {
  const result = runAllI18nChecks(repoRoot);
  assert.deepEqual(result.errors, [], `Unexpected i18n errors:\n${result.errors.join('\n')}`);
  assert.equal(result.ok, true);
  assert.equal(result.sections.readme.stats.localesChecked, 6);
  assert.ok(result.sections.docs.stats.zh_docs >= 12);
  assert.equal(result.sections.docs.stats.zh_docs, result.sections.docs.stats['zh-tw_docs']);
  assert.equal(result.sections.docs.stats.zh_docs, result.sections.docs.stats.en_docs);
  assert.equal(result.sections.docs.stats.zh_docs, result.sections.docs.stats.ko_docs);
  assert.equal(result.sections.docs.stats.zh_docs, result.sections.docs.stats.ja_docs);
  assert.equal(result.sections.docs.stats.zh_docs, result.sections.docs.stats.ar_docs);
  assert.ok(result.sections.docs.stats.zh_blog >= 8);
  assert.equal(result.sections.docs.stats.zh_blog, result.sections.docs.stats['zh-tw_blog']);
  assert.equal(result.sections.docs.stats.zh_blog, result.sections.docs.stats.en_blog);
  assert.equal(result.sections.docs.stats.zh_blog, result.sections.docs.stats.ko_blog);
  assert.equal(result.sections.docs.stats.zh_blog, result.sections.docs.stats.ja_blog);
  assert.equal(result.sections.docs.stats.zh_blog, result.sections.docs.stats.ar_blog);
  assert.equal(result.sections.landing.stats.pagesChecked, 12);
  assert.ok(result.sections.landing.stats.reservedSegments >= 25);
  assert.ok(result.sections.catalog.stats.templates >= 7);
});

test('checkReadmeI18n rejects README_ZH.md regression, broken images, structural drift, and RTL omission', async () => {
  const dir = await createMinimalReadmeFixture();
  try {
    assert.deepEqual(checkReadmeI18n(dir).errors, []);

    // 1. Legacy README_ZH.md regression fails.
    await fs.writeFile(path.join(dir, 'README_ZH.md'), '# legacy\n', 'utf8');
    let res = checkReadmeI18n(dir);
    assert.ok(res.errors.some((e) => e.includes('README_ZH.md must not exist')), res.errors.join('\n'));
    await fs.rm(path.join(dir, 'README_ZH.md'));

    // 2. Wrong image locale in zh-CN README fails.
    const zhPath = path.join(dir, 'docs/zh-CN/README.md');
    const origZh = await fs.readFile(zhPath, 'utf8');
    await fs.writeFile(zhPath, origZh.replace('architecture-zh.png', 'architecture-en.png'), 'utf8');
    res = checkReadmeI18n(dir);
    assert.ok(res.errors.some((e) => e.includes('docs/zh-CN/README.md: missing expected architecture diagram')), res.errors.join('\n'));
    await fs.writeFile(zhPath, origZh, 'utf8');

    // 3. Adding a capability table row only in README.md fails parity for all other locales.
    const enPath = path.join(dir, 'README.md');
    const origEn = await fs.readFile(enPath, 'utf8');
    await fs.writeFile(
      enPath,
      origEn.replace(
        '| **Per-Surface Permissions &amp; Tool Boundaries**',
        '| **Extra Capability** | Added only in English | [Docs](docs/README.md) |\n| **Per-Surface Permissions &amp; Tool Boundaries**',
      ),
      'utf8',
    );
    res = checkReadmeI18n(dir);
    assert.ok(res.errors.some((e) => e.includes('docs/zh-TW/README.md: markdown table row counts')), res.errors.join('\n'));
    assert.ok(res.errors.some((e) => e.includes('docs/ja-JP/README.md: markdown table row counts')), res.errors.join('\n'));
    assert.ok(res.errors.some((e) => e.includes('docs/ar-SA/README.md: markdown table row counts')), res.errors.join('\n'));
    await fs.writeFile(enPath, origEn, 'utf8');

    // 4. Removing dir="rtl" from Arabic README fails.
    const arPath = path.join(dir, 'docs/ar-SA/README.md');
    const origAr = await fs.readFile(arPath, 'utf8');
    await fs.writeFile(arPath, origAr.replaceAll('<div dir="rtl">', '<div>'), 'utf8');
    res = checkReadmeI18n(dir);
    assert.ok(res.errors.some((e) => e.includes('must wrap body sections in <div dir="rtl">')), res.errors.join('\n'));
    await fs.writeFile(arPath, origAr, 'utf8');

    // 5. Broken relative link in ja-JP README fails.
    const jaPath = path.join(dir, 'docs/ja-JP/README.md');
    const origJa = await fs.readFile(jaPath, 'utf8');
    await fs.writeFile(jaPath, origJa.replace('../deployment.md', 'docs/deployment.md'), 'utf8');
    res = checkReadmeI18n(dir);
    assert.ok(res.errors.some((e) => e.includes('broken relative link "docs/deployment.md"')), res.errors.join('\n'));
    await fs.writeFile(jaPath, origJa, 'utf8');
  } finally {
    await fs.rm(dir, { recursive: true, force: true });
  }
});

test('checkReadmeI18n enforces PR diff sync for canonical README edits and bilingual image pairs', async () => {
  const dir = await createMinimalReadmeFixture();
  try {
    // Editing README.md alone fails PR sync check.
    let res = checkReadmeI18n(dir, { changedFiles: ['README.md'] });
    assert.ok(res.errors.some((e) => e.includes('without updating all README language versions')), res.errors.join('\n'));

    // Editing all 6 READMEs passes.
    res = checkReadmeI18n(dir, {
      changedFiles: ['README.md', 'docs/zh-CN/README.md', 'docs/zh-TW/README.md', 'docs/ja-JP/README.md', 'docs/ko-KR/README.md', 'docs/ar-SA/README.md'],
    });
    assert.deepEqual(res.errors, []);

    // Pure typo fix in ja-JP README alone passes without forcing edits to other locales.
    res = checkReadmeI18n(dir, { changedFiles: ['docs/ja-JP/README.md'] });
    assert.deepEqual(res.errors, []);

    // Updating only architecture-en.png without architecture-zh.png fails.
    res = checkReadmeI18n(dir, { changedFiles: ['docs/architecture/assets/architecture-en.png'] });
    assert.ok(res.errors.some((e) => e.includes('without updating its pair')), res.errors.join('\n'));

    // Updating both architecture-en.png and architecture-zh.png passes.
    res = checkReadmeI18n(dir, {
      changedFiles: [
        'docs/architecture/assets/architecture-en.png',
        'docs/architecture/assets/architecture-zh.png',
      ],
    });
    assert.deepEqual(res.errors, []);

    // Maintainer opt-out flag allows verified single-locale fix.
    res = checkReadmeI18n(dir, {
      changedFiles: ['README.md'],
      allowSingleLocale: true,
    });
    assert.deepEqual(res.errors, []);
  } finally {
    await fs.rm(dir, { recursive: true, force: true });
  }
});

test('checkDocsAndBlogI18n catches missing translationKey pairs and leaked Chinese in English docs', async () => {
  const dir = await fs.mkdtemp(path.join(os.tmpdir(), 'kiko-docs-i18n-test-'));
  try {
    await fs.mkdir(path.join(dir, 'web/content/zh/docs'), { recursive: true });
    await fs.mkdir(path.join(dir, 'web/content/zh-tw/docs'), { recursive: true });
    await fs.mkdir(path.join(dir, 'web/content/en/docs'), { recursive: true });
    await fs.mkdir(path.join(dir, 'web/content/ko/docs'), { recursive: true });
    await fs.mkdir(path.join(dir, 'web/content/ja/docs'), { recursive: true });
    await fs.mkdir(path.join(dir, 'web/content/ar/docs'), { recursive: true });
    await fs.mkdir(path.join(dir, 'web/content/zh/blog'), { recursive: true });
    await fs.mkdir(path.join(dir, 'web/content/zh-tw/blog'), { recursive: true });
    await fs.mkdir(path.join(dir, 'web/content/en/blog'), { recursive: true });
    await fs.mkdir(path.join(dir, 'web/content/ko/blog'), { recursive: true });
    await fs.mkdir(path.join(dir, 'web/content/ja/blog'), { recursive: true });
    await fs.mkdir(path.join(dir, 'web/content/ar/blog'), { recursive: true });
    await fs.writeFile(
      path.join(dir, 'web/content/site.config.json'),
      JSON.stringify({ locales: { zh: {}, 'zh-tw': {}, en: {}, ko: {}, ja: {}, ar: {} } }),
      'utf8',
    );
    await fs.writeFile(
      path.join(dir, 'web/content/zh/docs/intro.md'),
      '---\ntitle: "简介"\ntranslationKey: "doc-intro"\n---\n\n中文内容。\n',
      'utf8',
    );
    await fs.writeFile(
      path.join(dir, 'web/content/zh-tw/docs/intro.md'),
      '---\ntitle: "簡介"\ntranslationKey: "doc-intro"\n---\n\n繁體中文內容。\n',
      'utf8',
    );
    await fs.writeFile(
      path.join(dir, 'web/content/en/docs/intro.md'),
      '---\ntitle: "Intro"\ntranslationKey: "doc-intro"\n---\n\nEnglish body with Fxiaoke (纷享销客 CRM).\n',
      'utf8',
    );
    await fs.writeFile(path.join(dir, 'web/content/ko/docs/intro.md'), '---\ntitle: "소개"\ntranslationKey: "doc-intro"\n---\n\n한국어 내용.\n', 'utf8');
    await fs.writeFile(path.join(dir, 'web/content/ja/docs/intro.md'), '---\ntitle: "概要"\ntranslationKey: "doc-intro"\n---\n\n日本語の本文です。\n', 'utf8');
    await fs.writeFile(path.join(dir, 'web/content/ar/docs/intro.md'), '---\ntitle: "مقدمة"\ntranslationKey: "doc-intro"\n---\n\nمحتوى عربي للمنصة.\n', 'utf8');
    assert.deepEqual(checkDocsAndBlogI18n(dir).errors, []);

    // Add orphan zh blog post without ZH-TW/EN/KO/JA/AR counterparts.
    await fs.writeFile(
      path.join(dir, 'web/content/zh/blog/orphan.md'),
      '---\ntitle: "孤儿文章"\ntranslationKey: "blog-orphan"\n---\n\n正文。\n',
      'utf8',
    );
    let res = checkDocsAndBlogI18n(dir);
    assert.ok(res.errors.some((e) => e.includes('has no Traditional Chinese counterpart')), res.errors.join('\n'));
    assert.ok(res.errors.some((e) => e.includes('has no English counterpart')), res.errors.join('\n'));
    assert.ok(res.errors.some((e) => e.includes('has no Korean counterpart')), res.errors.join('\n'));
    assert.ok(res.errors.some((e) => e.includes('has no Japanese counterpart')), res.errors.join('\n'));
    assert.ok(res.errors.some((e) => e.includes('has no Arabic counterpart')), res.errors.join('\n'));

    // Add EN blog post with leaked bare Chinese text.
    await fs.writeFile(
      path.join(dir, 'web/content/en/blog/orphan.md'),
      '---\ntitle: "Orphan"\ntranslationKey: "blog-orphan"\n---\n\n这里漏翻了一句中文。\n',
      'utf8',
    );
    res = checkDocsAndBlogI18n(dir);
    assert.ok(res.errors.some((e) => e.includes('unexpected untranslated Chinese text')), res.errors.join('\n'));
  } finally {
    await fs.rm(dir, { recursive: true, force: true });
  }
});

test('checkLandingPagesI18n catches mirror drift and backend/web reserved segment drift', async () => {
  const dir = await fs.mkdtemp(path.join(os.tmpdir(), 'kiko-landing-i18n-test-'));
  try {
    for (const rel of [
      'landing.html',
      'landing.en.html',
      'web/content/zh/landing.html',
      'web/content/zh-tw/landing.html',
      'web/content/en/landing.html',
      'web/content/zh/angel.html',
      'web/content/zh-tw/angel.html',
      'web/content/en/angel.html',
      'web/content/ko/landing.html',
      'web/content/ko/angel.html',
      'web/content/ja/landing.html',
      'web/content/ja/angel.html',
      'web/content/ar/landing.html',
      'web/content/ar/angel.html',
      'backend/internal/platform/service/landing_page_settings.go',
      'web/src/direction2/views/PlatformLandingPageSettings.vue',
    ]) {
      await copyFileInto(path.join(repoRoot, rel), path.join(dir, rel));
    }
    assert.deepEqual(checkLandingPagesI18n(dir).errors, []);

    // Drift web/content/en/landing.html from landing.en.html.
    await fs.appendFile(path.join(dir, 'web/content/en/landing.html'), '\n<!-- drifted -->\n', 'utf8');
    let res = checkLandingPagesI18n(dir);
    assert.ok(res.errors.some((e) => e.includes('is out of sync with landing.en.html')), res.errors.join('\n'));
    await copyFileInto(path.join(repoRoot, 'web/content/en/landing.html'), path.join(dir, 'web/content/en/landing.html'));

    // Drift frontend RESERVED_SEGMENTS from backend reservedLandingPageSegments.
    const vuePath = path.join(dir, 'web/src/direction2/views/PlatformLandingPageSettings.vue');
    const origVue = await fs.readFile(vuePath, 'utf8');
    await fs.writeFile(vuePath, origVue.replace("'en', ", ''), 'utf8');
    res = checkLandingPagesI18n(dir);
    assert.ok(res.errors.some((e) => e.includes('Reserved landing page segments out of sync')), res.errors.join('\n'));
    await fs.writeFile(vuePath, origVue, 'utf8');

    // Leak Chinese copy into English landing page (both root and web copy updated together).
    const enLanding = await fs.readFile(path.join(dir, 'landing.en.html'), 'utf8');
    const leaked = enLanding.replace('</body>', '<p>未翻译中文文案</p></body>');
    await fs.writeFile(path.join(dir, 'landing.en.html'), leaked, 'utf8');
    await fs.writeFile(path.join(dir, 'web/content/en/landing.html'), leaked, 'utf8');
    res = checkLandingPagesI18n(dir);
    assert.ok(res.errors.some((e) => e.includes('unexpected untranslated Chinese characters')), res.errors.join('\n'));
    await fs.writeFile(path.join(dir, 'landing.en.html'), enLanding, 'utf8');
    await fs.writeFile(path.join(dir, 'web/content/en/landing.html'), enLanding, 'utf8');

    // Removing dir="rtl" from Arabic landing page fails RTL check.
    const arLandingPath = path.join(dir, 'web/content/ar/landing.html');
    const origArLanding = await fs.readFile(arLandingPath, 'utf8');
    await fs.writeFile(arLandingPath, origArLanding.replace('<html lang="ar" dir="rtl">', '<html lang="ar">'), 'utf8');
    res = checkLandingPagesI18n(dir);
    assert.ok(res.errors.some((e) => e.includes('expected <html lang="ar" dir="rtl">')), res.errors.join('\n'));
  } finally {
    await fs.rm(dir, { recursive: true, force: true });
  }
});

test('checkCatalogI18n catches backend/web template key drift and Chinese leaks in EN catalog', async () => {
  const dir = await fs.mkdtemp(path.join(os.tmpdir(), 'kiko-catalog-i18n-test-'));
  try {
    const backendDir = path.join(repoRoot, 'backend/internal/platform/service/catalog/templates');
    for (const file of await fs.readdir(backendDir)) {
      if (file.endsWith('.json')) {
        await copyFileInto(
          path.join(backendDir, file),
          path.join(dir, 'backend/internal/platform/service/catalog/templates', file),
        );
      }
    }
    await copyFileInto(path.join(repoRoot, 'web/content/templates.json'), path.join(dir, 'web/content/templates.json'));
    assert.deepEqual(checkCatalogI18n(dir).errors, []);

    // Add an extra backend template without updating web/content/templates.json.
    await fs.writeFile(
      path.join(dir, 'backend/internal/platform/service/catalog/templates/new-role.json'),
      '{}\n',
      'utf8',
    );
    const res = checkCatalogI18n(dir);
    assert.ok(res.errors.some((e) => e.includes('Official template catalog keys out of sync')), res.errors.join('\n'));
  } finally {
    await fs.rm(dir, { recursive: true, force: true });
  }
});
