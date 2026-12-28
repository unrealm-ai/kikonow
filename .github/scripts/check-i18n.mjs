import { appendFileSync, existsSync, readdirSync, readFileSync, statSync } from 'node:fs';
import { execFileSync } from 'node:child_process';
import path from 'node:path';
import { fileURLToPath, pathToFileURL } from 'node:url';

const __filename = fileURLToPath(import.meta.url);
const __dirname = path.dirname(__filename);
const DEFAULT_REPO_ROOT = path.resolve(__dirname, '../..');

export const README_LOCALES = [
  {
    code: 'en',
    label: 'English',
    path: 'README.md',
    previewPattern: /(?:^|\/)docs\/assets\/readme\/preview-carousel-en\.webp$/,
    architecturePattern: /(?:^|\/)docs\/architecture\/assets\/architecture-en\.png$/,
    requireRtl: false,
  },
  {
    code: 'zh-CN',
    label: '简体中文',
    path: 'docs/zh-CN/README.md',
    previewPattern: /(?:^|\/)docs\/assets\/readme\/preview-carousel-zh\.webp$/,
    architecturePattern: /(?:^|\/)docs\/architecture\/assets\/architecture-zh\.png$/,
    requireRtl: false,
  },
  {
    code: 'zh-TW',
    label: '繁體中文',
    path: 'docs/zh-TW/README.md',
    previewPattern: /(?:^|\/)docs\/assets\/readme\/preview-carousel-(?:zh|zh-tw)\.webp$/,
    architecturePattern: /(?:^|\/)docs\/architecture\/assets\/architecture-(?:zh|zh-tw)\.png$/,
    requireRtl: false,
  },
  {
    code: 'ja-JP',
    label: '日本語',
    path: 'docs/ja-JP/README.md',
    previewPattern: /(?:^|\/)docs\/assets\/readme\/preview-carousel-(?:en|ja)\.webp$/,
    architecturePattern: /(?:^|\/)docs\/architecture\/assets\/architecture-(?:en|ja)\.png$/,
    requireRtl: false,
  },
  {
    code: 'ko-KR',
    label: '한국어',
    path: 'docs/ko-KR/README.md',
    previewPattern: /(?:^|\/)docs\/assets\/readme\/preview-carousel-(?:en|ko)\.webp$/,
    architecturePattern: /(?:^|\/)docs\/architecture\/assets\/architecture-(?:en|ko)\.png$/,
    requireRtl: false,
  },
  {
    code: 'ar-SA',
    label: 'العربية',
    path: 'docs/ar-SA/README.md',
    previewPattern: /(?:^|\/)docs\/assets\/readme\/preview-carousel-(?:en|ar)\.webp$/,
    architecturePattern: /(?:^|\/)docs\/architecture\/assets\/architecture-(?:en|ar)\.png$/,
    requireRtl: true,
  },
];

export const CANONICAL_README_PATHS = new Set(['README.md', 'docs/zh-CN/README.md']);

export const BILINGUAL_README_IMAGE_PAIRS = [
  ['docs/assets/readme/preview-carousel-en.webp', 'docs/assets/readme/preview-carousel-zh.webp'],
  ['docs/architecture/assets/architecture-en.png', 'docs/architecture/assets/architecture-zh.png'],
];

const REQUIRED_REPO_LINK_TARGETS = [
  'LICENSE',
  'NOTICE',
  'SECURITY.md',
  'docs/deployment.md',
  'docs/spec/tagged-multiarch-release.md',
];

const HAN_RE = /[\u4e00-\u9fff]/;
const KANA_RE = /[\u3040-\u30ff]/;
const HANGUL_RE = /[\uac00-\ud7af]/;
const ARABIC_RE = /[\u0600-\u06ff]/;
const NORTHEAST_ARROW_RE = /\u2197|&nearr;|&#8599;|&#x2197;/i;

export function normalizeRepoPath(rawPath) {
  return String(rawPath ?? '')
    .trim()
    .replace(/\\/g, '/')
    .replace(/^(?:\.\/|\/)+/, '');
}

export function slugifyHeading(rawText) {
  const cleaned = String(rawText ?? '')
    .replace(/!\[([^\]]*)\]\([^)]*\)/g, '$1')
    .replace(/\[([^\]]+)\]\([^)]*\)/g, '$1')
    .replace(/<[^>]+>/g, '')
    .replace(/[`*_~]/g, '')
    .trim()
    .toLowerCase();

  let slug = '';
  for (const ch of cleaned) {
    if (ch === ' ' || ch === '-') {
      slug += '-';
    } else if (/[\p{L}\p{M}\p{N}_]/u.test(ch)) {
      slug += ch;
    }
  }
  return slug;
}

function collectHeadingSlugs(markdown) {
  const slugs = new Set();
  const seenCounts = new Map();
  const lines = stripFencedCodeBlocks(markdown).split('\n');
  for (const line of lines) {
    const match = /^\s*#{1,6}\s+(.+?)\s*#*\s*$/.exec(line);
    if (!match) continue;
    const base = slugifyHeading(match[1]);
    if (!base) continue;
    const count = seenCounts.get(base) ?? 0;
    seenCounts.set(base, count + 1);
    slugs.add(count === 0 ? base : `${base}-${count}`);
  }
  for (const match of markdown.matchAll(/\b(?:id|name)=["']([^"']+)["']/gi)) {
    slugs.add(match[1]);
  }
  return slugs;
}

function stripFencedCodeBlocks(markdown) {
  const lines = markdown.replace(/\r\n/g, '\n').split('\n');
  const out = [];
  let fenceChar = null;
  let fenceLen = 0;
  for (const line of lines) {
    const fenceMatch = /^\s*(`{3,}|~{3,})/.exec(line);
    if (!fenceChar && fenceMatch) {
      fenceChar = fenceMatch[1][0];
      fenceLen = fenceMatch[1].length;
      out.push('');
      continue;
    }
    if (fenceChar) {
      const closeRe = new RegExp(`^\\s*${fenceChar}{${fenceLen},}\\s*$`);
      if (closeRe.test(line)) {
        fenceChar = null;
        fenceLen = 0;
      }
      out.push('');
      continue;
    }
    out.push(line);
  }
  return out.join('\n');
}

function extractBashBlocks(markdown) {
  const lines = markdown.replace(/\r\n/g, '\n').split('\n');
  const blocks = [];
  let inBash = false;
  let fenceChar = null;
  let fenceLen = 0;
  let buf = [];
  for (const line of lines) {
    const openMatch = /^\s*(`{3,}|~{3,})\s*([a-zA-Z0-9_-]*)/.exec(line);
    if (!fenceChar && openMatch) {
      fenceChar = openMatch[1][0];
      fenceLen = openMatch[1].length;
      const lang = openMatch[2].toLowerCase();
      inBash = lang === 'bash' || lang === 'sh' || lang === 'shell';
      buf = [];
      continue;
    }
    if (fenceChar) {
      const closeRe = new RegExp(`^\\s*${fenceChar}{${fenceLen},}\\s*$`);
      if (closeRe.test(line)) {
        if (inBash) {
          blocks.push(buf.join('\n').trim());
        }
        fenceChar = null;
        fenceLen = 0;
        inBash = false;
        buf = [];
        continue;
      }
      if (inBash) buf.push(line);
    }
  }
  return blocks;
}

function extractMarkdownTables(markdown) {
  const lines = stripFencedCodeBlocks(markdown).split('\n');
  const sepRe = /^\s*\|?\s*:?-{3,}:?\s*(?:\|\s*:?-{3,}:?\s*)+\|?\s*$/;
  const tables = [];
  let i = 0;
  while (i < lines.length - 1) {
    if (lines[i].includes('|') && sepRe.test(lines[i + 1])) {
      let rowCount = 0;
      let j = i + 2;
      while (j < lines.length && lines[j].trim() !== '' && lines[j].includes('|')) {
        rowCount += 1;
        j += 1;
      }
      tables.push(rowCount);
      i = j;
      continue;
    }
    i += 1;
  }
  return tables;
}

function extractInlineCodeTokens(markdown) {
  const stripped = stripFencedCodeBlocks(markdown);
  const tokens = new Set();
  for (const m of stripped.matchAll(/`([^`\n]+)`/g)) {
    const token = m[1].trim();
    if (token) tokens.add(token);
  }
  return [...tokens].sort();
}

function parseLinkTarget(rawTarget) {
  let trimmed = String(rawTarget ?? '').trim();
  if (trimmed.startsWith('<') && trimmed.endsWith('>')) {
    trimmed = trimmed.slice(1, -1).trim();
  } else {
    trimmed = trimmed.split(/\s+/)[0] ?? '';
  }
  return trimmed.replace(/&amp;/g, '&');
}

function extractLinksAndImages(markdown) {
  const stripped = stripFencedCodeBlocks(markdown);
  const links = [];
  const images = [];

  for (const m of stripped.matchAll(/!\[([^\]]*)\]\(([^)\n]+)\)/g)) {
    images.push({ alt: m[1].trim(), src: parseLinkTarget(m[2]), kind: 'md' });
  }
  for (const m of stripped.matchAll(/(?<!!)\[([^\]]*)\]\(([^)\n]+)\)/g)) {
    links.push({ text: m[1].trim(), href: parseLinkTarget(m[2]), kind: 'md' });
  }
  for (const m of stripped.matchAll(/<img\b([^>]*?)>/gi)) {
    const attrs = m[1];
    const srcMatch = /\bsrc=["']([^"']+)["']/i.exec(attrs);
    const altMatch = /\balt=["']([^"']*)["']/i.exec(attrs);
    if (srcMatch) {
      images.push({
        alt: altMatch ? altMatch[1].trim() : '',
        src: srcMatch[1].replace(/&amp;/g, '&').trim(),
        kind: 'html',
      });
    }
  }
  for (const m of stripped.matchAll(/<source\b([^>]*?)>/gi)) {
    const attrs = m[1];
    const srcsetMatch = /\bsrcset=["']([^"']+)["']/i.exec(attrs);
    if (srcsetMatch) {
      const firstUrl = srcsetMatch[1].split(',')[0].trim().split(/\s+/)[0];
      if (firstUrl) {
        images.push({
          alt: '<source>',
          src: firstUrl.replace(/&amp;/g, '&'),
          kind: 'source',
        });
      }
    }
  }
  for (const m of stripped.matchAll(/<a\b([^>]*?)>([\s\S]*?)<\/a>/gi)) {
    const attrs = m[1];
    const hrefMatch = /\bhref=["']([^"']+)["']/i.exec(attrs);
    if (hrefMatch) {
      links.push({
        text: m[2].replace(/<[^>]+>/g, '').trim(),
        href: hrefMatch[1].replace(/&amp;/g, '&').trim(),
        kind: 'html',
      });
    }
  }
  return { links, images };
}

function isExternalRef(ref) {
  return /^(?:https?:|mailto:|tel:|data:)/i.test(ref);
}

function resolveLocalRepoPath(repoRoot, fromFileRel, rawRef) {
  const [rawFilePart, ...anchorParts] = rawRef.split('#');
  const anchor = anchorParts.length > 0 ? anchorParts.join('#') : '';
  const fromDirAbs = path.dirname(path.resolve(repoRoot, fromFileRel));
  const targetAbs = rawFilePart
    ? path.resolve(fromDirAbs, rawFilePart)
    : path.resolve(repoRoot, fromFileRel);
  const relFromRoot = path.relative(path.resolve(repoRoot), targetAbs).split(path.sep).join('/');
  const outsideRepo = relFromRoot === '..' || relFromRoot.startsWith('../') || path.isAbsolute(relFromRoot);
  return {
    filePart: rawFilePart,
    anchor,
    targetAbs,
    relFromRoot,
    outsideRepo,
  };
}

function expectedRelativeLink(fromRelPath, toRelPath) {
  const fromDir = path.posix.dirname(fromRelPath);
  return path.posix.relative(fromDir, toRelPath);
}

function parseReadmeStructure(repoRoot, localeSpec, rawText, headingCache) {
  const errors = [];
  const stripped = stripFencedCodeBlocks(rawText);
  const { links, images } = extractLinksAndImages(rawText);
  const localSlugs = collectHeadingSlugs(rawText);

  if (NORTHEAST_ARROW_RE.test(rawText)) {
    errors.push(`${localeSpec.path}: contains forbidden northeast arrow (U+2197)`);
  }

  // 1. Validate language switcher completeness and exact relative links.
  const selfBoldRe = new RegExp(`<(?:b|strong)>\\s*${escapeRegExp(localeSpec.label)}\\s*</(?:b|strong)>`);
  if (!selfBoldRe.test(stripped)) {
    errors.push(`${localeSpec.path}: missing highlighted current language label <b>${localeSpec.label}</b>`);
  }
  for (const other of README_LOCALES) {
    if (other.code === localeSpec.code) {
      const selfLinked = links.some((l) => l.text === other.label && !isExternalRef(l.href));
      if (selfLinked) {
        errors.push(`${localeSpec.path}: current language "${other.label}" must not link to itself`);
      }
      continue;
    }
    const wantHref = expectedRelativeLink(localeSpec.path, other.path);
    const hasLink = links.some((l) => l.text === other.label && l.href === wantHref);
    if (!hasLink) {
      errors.push(`${localeSpec.path}: missing language switcher link "${other.label}" -> "${wantHref}"`);
    }
  }

  // 2. Validate every local link, image, and anchor.
  const resolvedLocalLinkTargets = new Set();
  const resolvedLocalImages = new Set();

  for (const link of links) {
    if (!link.href || isExternalRef(link.href)) continue;
    const resolved = resolveLocalRepoPath(repoRoot, localeSpec.path, link.href);
    if (resolved.outsideRepo) {
      errors.push(`${localeSpec.path}: relative link "${link.href}" escapes repository root`);
      continue;
    }
    if (!existsSync(resolved.targetAbs)) {
      errors.push(`${localeSpec.path}: broken relative link "${link.href}" (missing ${resolved.relFromRoot})`);
      continue;
    }
    resolvedLocalLinkTargets.add(resolved.relFromRoot);

    if (resolved.anchor) {
      let decodedAnchor = resolved.anchor;
      try {
        decodedAnchor = decodeURIComponent(resolved.anchor);
      } catch {
        // Keep raw anchor if percent-encoding is literal.
      }
      const normalizedAnchor = decodedAnchor.toLowerCase();
      if (!resolved.filePart) {
        if (!localSlugs.has(decodedAnchor) && !localSlugs.has(normalizedAnchor)) {
          errors.push(`${localeSpec.path}: broken in-page anchor "#${resolved.anchor}"`);
        }
      } else if (resolved.targetAbs.endsWith('.md')) {
        if (!headingCache.has(resolved.targetAbs)) {
          headingCache.set(resolved.targetAbs, collectHeadingSlugs(readFileSync(resolved.targetAbs, 'utf8')));
        }
        const targetSlugs = headingCache.get(resolved.targetAbs);
        if (!targetSlugs.has(decodedAnchor) && !targetSlugs.has(normalizedAnchor)) {
          errors.push(`${localeSpec.path}: broken cross-file anchor "${link.href}"`);
        }
      }
    }
  }

  for (const img of images) {
    if (img.kind !== 'source' && !img.alt) {
      errors.push(`${localeSpec.path}: image "${img.src}" is missing non-empty alt text`);
    }
    if (!img.src || isExternalRef(img.src)) continue;
    const resolved = resolveLocalRepoPath(repoRoot, localeSpec.path, img.src);
    if (resolved.outsideRepo) {
      errors.push(`${localeSpec.path}: image "${img.src}" escapes repository root`);
      continue;
    }
    if (!existsSync(resolved.targetAbs)) {
      errors.push(`${localeSpec.path}: broken local image "${img.src}" (missing ${resolved.relFromRoot})`);
      continue;
    }
    const stat = statSync(resolved.targetAbs);
    if (!stat.isFile() || stat.size === 0) {
      errors.push(`${localeSpec.path}: local image "${img.src}" is empty or not a file`);
      continue;
    }
    resolvedLocalImages.add(resolved.relFromRoot);
  }

  // 3. Validate locale-specific required visual assets.
  if (!resolvedLocalImages.has('web/public/brand/mark.svg')) {
    errors.push(`${localeSpec.path}: missing brand mark image web/public/brand/mark.svg`);
  }
  if (![...resolvedLocalImages].some((p) => localeSpec.previewPattern.test(p))) {
    errors.push(`${localeSpec.path}: missing expected preview carousel image matching ${localeSpec.previewPattern}`);
  }
  if (![...resolvedLocalImages].some((p) => localeSpec.architecturePattern.test(p))) {
    errors.push(`${localeSpec.path}: missing expected architecture diagram matching ${localeSpec.architecturePattern}`);
  }
  if (!resolvedLocalImages.has('web/public/brand/community-group-qr.jpg')) {
    errors.push(`${localeSpec.path}: missing community group QR image web/public/brand/community-group-qr.jpg`);
  }
  if (!images.some((img) => img.src.includes('contrib.rocks/image?repo=unrealm-ai/kikonow'))) {
    errors.push(`${localeSpec.path}: missing contrib.rocks contributors image`);
  }
  if (!images.some((img) => img.src.includes('api.star-history.com/svg?repos=unrealm-ai/kikonow'))) {
    errors.push(`${localeSpec.path}: missing star-history chart image`);
  }

  for (const requiredTarget of REQUIRED_REPO_LINK_TARGETS) {
    if (!resolvedLocalLinkTargets.has(requiredTarget)) {
      errors.push(`${localeSpec.path}: missing required repository link to "${requiredTarget}"`);
    }
  }

  // 4. Validate target-language script and RTL layout.
  if (localeSpec.code === 'en') {
    const withoutSwitcherAndAnchors = stripped
      .replace(/<a\b[^>]*>简体中文<\/a>/g, '')
      .replace(/<a\b[^>]*>繁體中文<\/a>/g, '')
      .replace(/<a\b[^>]*>日本語<\/a>/g, '')
      .replace(/#功能状态/g, '');
    const hanMatch = /.{0,20}[\u4e00-\u9fff]+.{0,20}/.exec(withoutSwitcherAndAnchors);
    if (hanMatch) {
      errors.push(`${localeSpec.path}: unexpected Chinese characters leaked into English README: "${hanMatch[0].trim()}"`);
    }
  } else if (localeSpec.code === 'zh-CN') {
    if (!HAN_RE.test(stripped)) {
      errors.push(`${localeSpec.path}: expected Simplified Chinese content`);
    }
  } else if (localeSpec.code === 'zh-TW') {
    if (!HAN_RE.test(stripped)) {
      errors.push(`${localeSpec.path}: expected Traditional Chinese content`);
    }
  } else if (localeSpec.code === 'ja-JP') {
    if (!KANA_RE.test(stripped)) {
      errors.push(`${localeSpec.path}: expected Japanese kana content`);
    }
  } else if (localeSpec.code === 'ko-KR') {
    if (!HANGUL_RE.test(stripped)) {
      errors.push(`${localeSpec.path}: expected Korean Hangul content`);
    }
  } else if (localeSpec.code === 'ar-SA') {
    if (!ARABIC_RE.test(stripped)) {
      errors.push(`${localeSpec.path}: expected Arabic script content`);
    }
    if (!/<div\s+dir=["']rtl["']>/i.test(rawText)) {
      errors.push(`${localeSpec.path}: Arabic README must wrap body sections in <div dir="rtl">`);
    }
    if (!/<div\s+dir=["']ltr["']>/i.test(rawText)) {
      errors.push(`${localeSpec.path}: Arabic README must wrap shell code blocks in <div dir="ltr">`);
    }
  }

  const h2Count = (stripped.match(/^##\s+/gm) ?? []).length;
  const h3Count = (stripped.match(/^###\s+/gm) ?? []).length;
  const badgeCount = images.filter((img) => img.src.includes('img.shields.io/')).length;
  const tables = extractMarkdownTables(rawText);
  const bashBlocks = extractBashBlocks(rawText);
  const ghcrImages = extractInlineCodeTokens(rawText).filter((tok) => tok.startsWith('ghcr.io/'));
  const startCommands = extractInlineCodeTokens(rawText).filter((tok) => tok.startsWith('./start.sh'));

  return {
    errors,
    structure: {
      h2Count,
      h3Count,
      badgeCount,
      tables,
      bashBlocks,
      ghcrImages,
      startCommands,
    },
  };
}

function escapeRegExp(str) {
  return str.replace(/[.*+?^${}()|[\]\\]/g, '\\$&');
}

export function checkReadmeI18n(repoRoot, options = {}) {
  const errors = [];
  const warnings = [];
  const headingCache = new Map();

  if (existsSync(path.join(repoRoot, 'README_ZH.md'))) {
    errors.push('README_ZH.md must not exist at repo root; Simplified Chinese README lives at docs/zh-CN/README.md');
  }

  const parsedByCode = new Map();
  for (const localeSpec of README_LOCALES) {
    const absPath = path.join(repoRoot, localeSpec.path);
    if (!existsSync(absPath)) {
      errors.push(`Missing required README file: ${localeSpec.path}`);
      continue;
    }
    const raw = readFileSync(absPath, 'utf8');
    const result = parseReadmeStructure(repoRoot, localeSpec, raw, headingCache);
    errors.push(...result.errors);
    parsedByCode.set(localeSpec.code, { spec: localeSpec, ...result.structure });
  }

  const baseline = parsedByCode.get('en');
  if (baseline) {
    for (const [code, current] of parsedByCode.entries()) {
      if (code === 'en') continue;
      const file = current.spec.path;
      if (current.badgeCount !== baseline.badgeCount) {
        errors.push(`${file}: shields badge count (${current.badgeCount}) differs from README.md (${baseline.badgeCount})`);
      }
      if (current.h2Count !== baseline.h2Count) {
        errors.push(`${file}: ## section count (${current.h2Count}) differs from README.md (${baseline.h2Count})`);
      }
      if (current.h3Count !== baseline.h3Count) {
        errors.push(`${file}: ### subsection count (${current.h3Count}) differs from README.md (${baseline.h3Count})`);
      }
      if (JSON.stringify(current.tables) !== JSON.stringify(baseline.tables)) {
        errors.push(`${file}: markdown table row counts ${JSON.stringify(current.tables)} differ from README.md ${JSON.stringify(baseline.tables)}`);
      }
      if (JSON.stringify(current.bashBlocks) !== JSON.stringify(baseline.bashBlocks)) {
        errors.push(`${file}: bash code blocks differ from README.md`);
      }
      if (JSON.stringify(current.ghcrImages) !== JSON.stringify(baseline.ghcrImages)) {
        errors.push(`${file}: GHCR image list ${JSON.stringify(current.ghcrImages)} differs from README.md ${JSON.stringify(baseline.ghcrImages)}`);
      }
      if (JSON.stringify(current.startCommands) !== JSON.stringify(baseline.startCommands)) {
        errors.push(`${file}: ./start.sh command list ${JSON.stringify(current.startCommands)} differs from README.md ${JSON.stringify(baseline.startCommands)}`);
      }
    }
  }

  // PR diff sync guard: editing canonical README or bilingual README images must sync all language versions.
  const changedFiles = (options.changedFiles ?? []).map(normalizeRepoPath).filter(Boolean);
  if (changedFiles.length > 0 && !options.allowSingleLocale) {
    const changedSet = new Set(changedFiles);
    const touchedCanonical = [...CANONICAL_README_PATHS].filter((p) => changedSet.has(p));
    if (touchedCanonical.length > 0) {
      const missingReadmes = README_LOCALES.map((l) => l.path).filter((p) => !changedSet.has(p));
      if (missingReadmes.length > 0) {
        errors.push(
          `Canonical README (${touchedCanonical.join(', ')}) changed without updating all README language versions. ` +
          `Missing: ${missingReadmes.join(', ')}. Review and sync all ${README_LOCALES.length} READMEs (or apply label "i18n-single-locale" for a verified single-language typo fix).`,
        );
      }
    }

    for (const [enImg, zhImg] of BILINGUAL_README_IMAGE_PAIRS) {
      const enChanged = changedSet.has(enImg);
      const zhChanged = changedSet.has(zhImg);
      if (enChanged !== zhChanged) {
        const updated = enChanged ? enImg : zhImg;
        const missing = enChanged ? zhImg : enImg;
        errors.push(
          `Bilingual README visual asset "${updated}" changed without updating its pair "${missing}". ` +
          `Update both language assets and verify all ${README_LOCALES.length} READMEs (or apply label "i18n-single-locale" for a verified single-language fix).`,
        );
      }
    }
  }

  return {
    errors,
    warnings,
    stats: {
      localesChecked: parsedByCode.size,
      expectedLocales: README_LOCALES.length,
    },
  };
}

function extractFrontmatterValue(markdown, fieldName) {
  const normalized = markdown.replace(/\r\n/g, '\n');
  if (!normalized.startsWith('---\n')) return null;
  const endIdx = normalized.indexOf('\n---\n', 4);
  if (endIdx < 0) return null;
  const fm = normalized.slice(4, endIdx);
  const match = new RegExp(`^${escapeRegExp(fieldName)}:\\s*(.+)$`, 'm').exec(fm);
  if (!match) return null;
  return match[1].trim().replace(/^['"]|['"]$/g, '');
}

export function checkDocsAndBlogI18n(repoRoot) {
  const errors = [];
  const warnings = [];
  const stats = {};

  const siteConfigPath = path.join(repoRoot, 'web', 'content', 'site.config.json');
  if (!existsSync(siteConfigPath)) {
    errors.push('Missing web/content/site.config.json');
  } else {
    const config = JSON.parse(readFileSync(siteConfigPath, 'utf8'));
    for (const loc of ['zh', 'zh-tw', 'en', 'ko', 'ja', 'ar']) {
      if (!config?.locales?.[loc]) {
        errors.push(`web/content/site.config.json: missing locales.${loc}`);
      }
    }
  }

  for (const section of ['docs', 'blog']) {
    const byLocale = new Map();
    for (const locale of ['zh', 'zh-tw', 'en', 'ko', 'ja', 'ar']) {
      const dir = path.join(repoRoot, 'web', 'content', locale, section);
      if (!existsSync(dir)) {
        errors.push(`Missing content directory: web/content/${locale}/${section}`);
        continue;
      }
      const files = readdirSync(dir)
        .filter((name) => name.endsWith('.md'))
        .sort();
      const keyToFile = new Map();
      for (const file of files) {
        const relPath = `web/content/${locale}/${section}/${file}`;
        const content = readFileSync(path.join(dir, file), 'utf8');
        const tk = extractFrontmatterValue(content, 'translationKey');
        if (!tk) {
          errors.push(`${relPath}: missing required frontmatter field "translationKey"`);
          continue;
        }
        if (keyToFile.has(tk)) {
          errors.push(`${relPath}: duplicate translationKey "${tk}" (also in ${keyToFile.get(tk)})`);
          continue;
        }
        keyToFile.set(tk, relPath);

        if (NORTHEAST_ARROW_RE.test(content)) {
          errors.push(`${relPath}: contains forbidden northeast arrow (U+2197)`);
        }

        if (locale === 'en' || locale === 'ko') {
          // Allow explicit parenthetical Chinese brand clarifications such as (纷享销客 CRM).
          const withoutParentheticalBrand = stripFencedCodeBlocks(content).replace(/\([^)\n]*[\u4e00-\u9fff][^)\n]*\)/g, '');
          const hanMatch = /.{0,20}[\u4e00-\u9fff]+.{0,20}/.exec(withoutParentheticalBrand);
          if (hanMatch) {
            errors.push(`${relPath}: unexpected untranslated Chinese text in ${locale === 'en' ? 'English' : 'Korean'} ${section} page: "${hanMatch[0].trim()}"`);
          }
        } else if (locale === 'zh-tw') {
          if (!HAN_RE.test(stripFencedCodeBlocks(content))) {
            errors.push(`${relPath}: expected Traditional Chinese content in Traditional Chinese ${section} page`);
          }
        } else if (locale === 'ja') {
          if (!KANA_RE.test(stripFencedCodeBlocks(content))) {
            errors.push(`${relPath}: expected Japanese kana content in Japanese ${section} page`);
          }
        } else if (locale === 'ar') {
          const bodyNoCode = stripFencedCodeBlocks(content);
          if (!ARABIC_RE.test(bodyNoCode)) {
            errors.push(`${relPath}: expected Arabic script content in Arabic ${section} page`);
          }
          const withoutParentheticalBrand = bodyNoCode.replace(/\([^)\n]*[\u4e00-\u9fff][^)\n]*\)/g, '');
          const hanMatch = /.{0,20}[\u4e00-\u9fff]+.{0,20}/.exec(withoutParentheticalBrand);
          if (hanMatch) {
            errors.push(`${relPath}: unexpected untranslated Chinese text in Arabic ${section} page: "${hanMatch[0].trim()}"`);
          }
        }
      }
      byLocale.set(locale, keyToFile);
      stats[`${locale}_${section}`] = files.length;
    }

    const zhKeys = byLocale.get('zh');
    for (const [locale, language] of [['zh-tw', 'Traditional Chinese'], ['en', 'English'], ['ko', 'Korean'], ['ja', 'Japanese'], ['ar', 'Arabic']]) {
      const translatedKeys = byLocale.get(locale);
      if (!zhKeys || !translatedKeys) continue;
      for (const [tk, relPath] of zhKeys.entries()) {
        if (!translatedKeys.has(tk)) errors.push(`${relPath}: translationKey "${tk}" has no ${language} counterpart in web/content/${locale}/${section}/`);
      }
      for (const [tk, relPath] of translatedKeys.entries()) {
        if (!zhKeys.has(tk)) errors.push(`${relPath}: translationKey "${tk}" has no Chinese counterpart in web/content/zh/${section}/`);
      }
    }
  }

  return { errors, warnings, stats };
}

function extractGoReservedSegments(goSource) {
  const blockMatch = /reservedLandingPageSegments\s*=\s*map\[string\]struct\{\}\{([\s\S]*?)\n\}/.exec(goSource);
  if (!blockMatch) return null;
  return [...blockMatch[1].matchAll(/"([^"]+)"/g)].map((m) => m[1]).sort();
}

function extractVueReservedSegments(vueSource) {
  const blockMatch = /RESERVED_SEGMENTS\s*=\s*new\s+Set\(\[([\s\S]*?)\]\)/.exec(vueSource);
  if (!blockMatch) return null;
  return [...blockMatch[1].matchAll(/['"]([^'"]+)['"]/g)].map((m) => m[1]).sort();
}

export function checkLandingPagesI18n(repoRoot, options = {}) {
  const errors = [];
  const warnings = [];

  // 1. Root landing HTML must exactly match hermetic web/content copies.
  const mirrorPairs = [
    ['landing.html', 'web/content/zh/landing.html'],
    ['landing.en.html', 'web/content/en/landing.html'],
  ];
  for (const [rootRel, webRel] of mirrorPairs) {
    const rootAbs = path.join(repoRoot, rootRel);
    const webAbs = path.join(repoRoot, webRel);
    if (!existsSync(rootAbs)) {
      errors.push(`Missing root landing page: ${rootRel}`);
      continue;
    }
    if (!existsSync(webAbs)) {
      errors.push(`Missing web mirror landing page: ${webRel}`);
      continue;
    }
    const rootHtml = readFileSync(rootAbs, 'utf8');
    const webHtml = readFileSync(webAbs, 'utf8');
    if (rootHtml !== webHtml) {
      errors.push(`${webRel} is out of sync with ${rootRel}`);
    }
  }

  // 2. Localized landing and angel pages must declare matching lang, hreflang, og:locale, and localized CTAs.
  const pageSpecs = [
    {
      rel: 'web/content/zh/landing.html',
      htmlLang: 'zh-CN',
      ogLocale: 'zh_CN',
      ogAlt: 'en_US',
      hreflangZh: 'https://www.kikoteam.com/about/',
      hreflangZhTw: 'https://www.kikoteam.com/zh-tw/',
      hreflangEn: 'https://www.kikoteam.com/en/',
      hreflangKo: 'https://www.kikoteam.com/ko/',
      hreflangJa: 'https://www.kikoteam.com/ja/',
      hreflangAr: 'https://www.kikoteam.com/ar/',
      isEn: false,
    },
    {
      rel: 'web/content/zh-tw/landing.html',
      htmlLang: 'zh-TW',
      ogLocale: 'zh_TW',
      ogAlt: 'en_US',
      hreflangZh: 'https://www.kikoteam.com/about/',
      hreflangZhTw: 'https://www.kikoteam.com/zh-tw/',
      hreflangEn: 'https://www.kikoteam.com/en/',
      hreflangKo: 'https://www.kikoteam.com/ko/',
      hreflangJa: 'https://www.kikoteam.com/ja/',
      hreflangAr: 'https://www.kikoteam.com/ar/',
      isZhTw: true,
    },
    {
      rel: 'web/content/en/landing.html',
      htmlLang: 'en',
      ogLocale: 'en_US',
      ogAlt: 'zh_CN',
      hreflangZh: 'https://www.kikoteam.com/about/',
      hreflangZhTw: 'https://www.kikoteam.com/zh-tw/',
      hreflangEn: 'https://www.kikoteam.com/en/',
      hreflangKo: 'https://www.kikoteam.com/ko/',
      hreflangJa: 'https://www.kikoteam.com/ja/',
      hreflangAr: 'https://www.kikoteam.com/ar/',
      isEn: true,
    },
    {
      rel: 'web/content/zh/angel.html',
      htmlLang: 'zh-CN',
      ogLocale: 'zh_CN',
      ogAlt: 'en_US',
      hreflangZh: 'https://www.kikoteam.com/angel/',
      hreflangZhTw: 'https://www.kikoteam.com/zh-tw/angel/',
      hreflangEn: 'https://www.kikoteam.com/en/angel/',
      hreflangKo: 'https://www.kikoteam.com/ko/angel/',
      hreflangJa: 'https://www.kikoteam.com/ja/angel/',
      hreflangAr: 'https://www.kikoteam.com/ar/angel/',
      isEn: false,
    },
    {
      rel: 'web/content/zh-tw/angel.html',
      htmlLang: 'zh-TW',
      ogLocale: 'zh_TW',
      ogAlt: 'en_US',
      hreflangZh: 'https://www.kikoteam.com/angel/',
      hreflangZhTw: 'https://www.kikoteam.com/zh-tw/angel/',
      hreflangEn: 'https://www.kikoteam.com/en/angel/',
      hreflangKo: 'https://www.kikoteam.com/ko/angel/',
      hreflangJa: 'https://www.kikoteam.com/ja/angel/',
      hreflangAr: 'https://www.kikoteam.com/ar/angel/',
      isZhTw: true,
    },
    {
      rel: 'web/content/en/angel.html',
      htmlLang: 'en',
      ogLocale: 'en_US',
      ogAlt: 'zh_CN',
      hreflangZh: 'https://www.kikoteam.com/angel/',
      hreflangZhTw: 'https://www.kikoteam.com/zh-tw/angel/',
      hreflangEn: 'https://www.kikoteam.com/en/angel/',
      hreflangKo: 'https://www.kikoteam.com/ko/angel/',
      hreflangJa: 'https://www.kikoteam.com/ja/angel/',
      hreflangAr: 'https://www.kikoteam.com/ar/angel/',
      isEn: true,
    },
    {
      rel: 'web/content/ko/landing.html',
      htmlLang: 'ko-KR', ogLocale: 'ko_KR', ogAlt: 'en_US',
      hreflangZh: 'https://www.kikoteam.com/about/', hreflangZhTw: 'https://www.kikoteam.com/zh-tw/', hreflangEn: 'https://www.kikoteam.com/en/', hreflangKo: 'https://www.kikoteam.com/ko/', hreflangJa: 'https://www.kikoteam.com/ja/', hreflangAr: 'https://www.kikoteam.com/ar/',
      isKo: true,
    },
    {
      rel: 'web/content/ko/angel.html',
      htmlLang: 'ko-KR', ogLocale: 'ko_KR', ogAlt: 'en_US',
      hreflangZh: 'https://www.kikoteam.com/angel/', hreflangZhTw: 'https://www.kikoteam.com/zh-tw/angel/', hreflangEn: 'https://www.kikoteam.com/en/angel/', hreflangKo: 'https://www.kikoteam.com/ko/angel/', hreflangJa: 'https://www.kikoteam.com/ja/angel/', hreflangAr: 'https://www.kikoteam.com/ar/angel/',
      isKo: true,
    },
    {
      rel: 'web/content/ja/landing.html',
      htmlLang: 'ja', ogLocale: 'ja_JP', ogAlt: 'en_US',
      hreflangZh: 'https://www.kikoteam.com/about/', hreflangZhTw: 'https://www.kikoteam.com/zh-tw/', hreflangEn: 'https://www.kikoteam.com/en/', hreflangKo: 'https://www.kikoteam.com/ko/', hreflangJa: 'https://www.kikoteam.com/ja/', hreflangAr: 'https://www.kikoteam.com/ar/',
      isJa: true,
    },
    {
      rel: 'web/content/ja/angel.html',
      htmlLang: 'ja', ogLocale: 'ja_JP', ogAlt: 'en_US',
      hreflangZh: 'https://www.kikoteam.com/angel/', hreflangZhTw: 'https://www.kikoteam.com/zh-tw/angel/', hreflangEn: 'https://www.kikoteam.com/en/angel/', hreflangKo: 'https://www.kikoteam.com/ko/angel/', hreflangJa: 'https://www.kikoteam.com/ja/angel/', hreflangAr: 'https://www.kikoteam.com/ar/angel/',
      isJa: true,
    },
    {
      rel: 'web/content/ar/landing.html',
      htmlLang: 'ar', requireDirRtl: true, ogLocale: 'ar_SA', ogAlt: 'en_US',
      hreflangZh: 'https://www.kikoteam.com/about/', hreflangZhTw: 'https://www.kikoteam.com/zh-tw/', hreflangEn: 'https://www.kikoteam.com/en/', hreflangKo: 'https://www.kikoteam.com/ko/', hreflangJa: 'https://www.kikoteam.com/ja/', hreflangAr: 'https://www.kikoteam.com/ar/',
      isAr: true,
    },
    {
      rel: 'web/content/ar/angel.html',
      htmlLang: 'ar', requireDirRtl: true, ogLocale: 'ar_SA', ogAlt: 'en_US',
      hreflangZh: 'https://www.kikoteam.com/angel/', hreflangZhTw: 'https://www.kikoteam.com/zh-tw/angel/', hreflangEn: 'https://www.kikoteam.com/en/angel/', hreflangKo: 'https://www.kikoteam.com/ko/angel/', hreflangJa: 'https://www.kikoteam.com/ja/angel/', hreflangAr: 'https://www.kikoteam.com/ar/angel/',
      isAr: true,
    },
  ];

  for (const spec of pageSpecs) {
    const abs = path.join(repoRoot, spec.rel);
    if (!existsSync(abs)) {
      errors.push(`Missing landing page: ${spec.rel}`);
      continue;
    }
    const html = readFileSync(abs, 'utf8');
    if (spec.requireDirRtl) {
      if (
        !new RegExp(
          `<html\\b[^>]*\\blang=["']${escapeRegExp(spec.htmlLang)}["'][^>]*\\bdir=["']rtl["'][^>]*>|<html\\b[^>]*\\bdir=["']rtl["'][^>]*\\blang=["']${escapeRegExp(spec.htmlLang)}["'][^>]*>`,
          'i',
        ).test(html)
      ) {
        errors.push(`${spec.rel}: expected <html lang="${spec.htmlLang}" dir="rtl">`);
      }
    } else if (!new RegExp(`<html\\s+lang=["']${escapeRegExp(spec.htmlLang)}["']>`, 'i').test(html)) {
      errors.push(`${spec.rel}: expected <html lang="${spec.htmlLang}">`);
    }
    if (!new RegExp(`hreflang=["']zh-CN["']\\s+href=["']${escapeRegExp(spec.hreflangZh)}["']`, 'i').test(html)) {
      errors.push(`${spec.rel}: missing hreflang="zh-CN" link to ${spec.hreflangZh}`);
    }
    if (!new RegExp(`hreflang=["']zh-TW["']\\s+href=["']${escapeRegExp(spec.hreflangZhTw)}["']`, 'i').test(html)) {
      errors.push(`${spec.rel}: missing hreflang="zh-TW" link to ${spec.hreflangZhTw}`);
    }
    if (!new RegExp(`hreflang=["']en["']\\s+href=["']${escapeRegExp(spec.hreflangEn)}["']`, 'i').test(html)) {
      errors.push(`${spec.rel}: missing hreflang="en" link to ${spec.hreflangEn}`);
    }
    if (!new RegExp(`hreflang=["']ko["']\\s+href=["']${escapeRegExp(spec.hreflangKo)}["']`, 'i').test(html)) {
      errors.push(`${spec.rel}: missing hreflang="ko" link to ${spec.hreflangKo}`);
    }
    if (!new RegExp(`hreflang=["']ja["']\\s+href=["']${escapeRegExp(spec.hreflangJa)}["']`, 'i').test(html)) {
      errors.push(`${spec.rel}: missing hreflang="ja" link to ${spec.hreflangJa}`);
    }
    if (!new RegExp(`hreflang=["']ar["']\\s+href=["']${escapeRegExp(spec.hreflangAr)}["']`, 'i').test(html)) {
      errors.push(`${spec.rel}: missing hreflang="ar" link to ${spec.hreflangAr}`);
    }
    if (!new RegExp(`<meta\\s+property=["']og:locale["']\\s+content=["']${escapeRegExp(spec.ogLocale)}["']`, 'i').test(html)) {
      errors.push(`${spec.rel}: missing og:locale "${spec.ogLocale}"`);
    }
    if (!new RegExp(`<meta\\s+property=["']og:locale:alternate["']\\s+content=["']${escapeRegExp(spec.ogAlt)}["']`, 'i').test(html)) {
      errors.push(`${spec.rel}: missing og:locale:alternate "${spec.ogAlt}"`);
    }
    if (NORTHEAST_ARROW_RE.test(html)) {
      errors.push(`${spec.rel}: contains forbidden northeast arrow (U+2197)`);
    }
    if (spec.isZhTw || spec.isEn || spec.isKo || spec.isJa || spec.isAr) {
      const lang = spec.isZhTw ? 'zh-tw' : spec.isKo ? 'ko' : spec.isJa ? 'ja' : spec.isAr ? 'ar' : 'en';
      if (!new RegExp(`href=["']/login\\?lang=${lang}["']`).test(html)) {
        errors.push(`${spec.rel}: localized landing page must link login CTA to /login?lang=${lang}`);
      }
      if (spec.isZhTw) {
        if (!HAN_RE.test(html)) {
          errors.push(`${spec.rel}: expected Traditional Chinese content in Traditional Chinese landing page`);
        }
      } else if (spec.isJa) {
        if (!KANA_RE.test(html)) {
          errors.push(`${spec.rel}: expected Japanese kana content in Japanese landing page`);
        }
      } else {
        if (spec.isAr && !ARABIC_RE.test(html)) {
          errors.push(`${spec.rel}: expected Arabic script content in Arabic landing page`);
        }
        const sanitized = html
          .replace(/<!--[\s\S]*?-->/g, '')
          .replace(/<a\b[^>]*\blang=["'](?:zh-CN|zh-TW|ja)["'][^>]*>[\s\S]*?<\/a>/gi, '')
          .replace(/"alternateName"\s*:\s*\[[^\]]*\]/g, '')
          // Canonical MIIT ICP filing number required by Chinese regulations.
          .replace(/[\u4e00-\u9fff]ICP备\d+号(?:-\d+)?/g, '');
        const hanMatch = /.{0,20}[\u4e00-\u9fff]+.{0,20}/.exec(sanitized);
        if (hanMatch) {
          errors.push(`${spec.rel}: unexpected untranslated Chinese characters in ${spec.isKo ? 'Korean' : spec.isAr ? 'Arabic' : 'English'} landing page: "${hanMatch[0].trim()}"`);
        }
      }
    }
  }

  // 3. Backend and frontend reserved landing page route prefixes must stay identical.
  const goPath = path.join(repoRoot, 'backend/internal/platform/service/landing_page_settings.go');
  const vuePath = path.join(repoRoot, 'web/src/direction2/views/PlatformLandingPageSettings.vue');
  let reservedCount = 0;
  if (!existsSync(goPath)) {
    errors.push('Missing backend/internal/platform/service/landing_page_settings.go');
  } else if (!existsSync(vuePath)) {
    errors.push('Missing web/src/direction2/views/PlatformLandingPageSettings.vue');
  } else {
    const goSegments = extractGoReservedSegments(readFileSync(goPath, 'utf8'));
    const vueSegments = extractVueReservedSegments(readFileSync(vuePath, 'utf8'));
    if (!goSegments) {
      errors.push('Could not parse reservedLandingPageSegments in backend/internal/platform/service/landing_page_settings.go');
    } else if (!vueSegments) {
      errors.push('Could not parse RESERVED_SEGMENTS in web/src/direction2/views/PlatformLandingPageSettings.vue');
    } else if (JSON.stringify(goSegments) !== JSON.stringify(vueSegments)) {
      const onlyGo = goSegments.filter((s) => !vueSegments.includes(s));
      const onlyVue = vueSegments.filter((s) => !goSegments.includes(s));
      errors.push(
        `Reserved landing page segments out of sync between backend and web. ` +
        `Backend-only: [${onlyGo.join(', ')}]; Web-only: [${onlyVue.join(', ')}]`,
      );
    } else {
      reservedCount = goSegments.length;
    }
  }

  // 4. PR diff reminder if only one language of landing/angel HTML changed.
  const changedSet = new Set((options.changedFiles ?? []).map(normalizeRepoPath).filter(Boolean));
  if (changedSet.size > 0) {
    const zhLandingChanged = changedSet.has('landing.html') || changedSet.has('web/content/zh/landing.html');
    const enLandingChanged = changedSet.has('landing.en.html') || changedSet.has('web/content/en/landing.html');
    if (zhLandingChanged !== enLandingChanged) {
      warnings.push('Only one language version of the landing page changed; verify whether the paired zh/en landing page also needs updating.');
    }
    const zhAngelChanged = changedSet.has('web/content/zh/angel.html');
    const enAngelChanged = changedSet.has('web/content/en/angel.html');
    if (zhAngelChanged !== enAngelChanged) {
      warnings.push('Only one language version of angel.html changed; verify whether the paired zh/en angel page also needs updating.');
    }
  }

  return {
    errors,
    warnings,
    stats: {
      pagesChecked: pageSpecs.length,
      reservedSegments: reservedCount,
    },
  };
}

export function checkCatalogI18n(repoRoot) {
  const errors = [];
  const warnings = [];

  const backendDir = path.join(repoRoot, 'backend/internal/platform/service/catalog/templates');
  const webCatalogPath = path.join(repoRoot, 'web/content/templates.json');

  if (!existsSync(backendDir)) {
    errors.push('Missing backend/internal/platform/service/catalog/templates directory');
    return { errors, warnings, stats: {} };
  }
  if (!existsSync(webCatalogPath)) {
    errors.push('Missing web/content/templates.json');
    return { errors, warnings, stats: {} };
  }

  const backendKeys = readdirSync(backendDir)
    .filter((f) => f.endsWith('.json'))
    .map((f) => f.replace(/\.json$/, ''))
    .sort();

  const webCatalog = JSON.parse(readFileSync(webCatalogPath, 'utf8'));
  const templates = Array.isArray(webCatalog?.templates) ? webCatalog.templates : [];
  const webKeys = templates.map((t) => t.key).sort();

  if (JSON.stringify(backendKeys) !== JSON.stringify(webKeys)) {
    errors.push(
      `Official template catalog keys out of sync: backend=[${backendKeys.join(', ')}] vs web/content/templates.json=[${webKeys.join(', ')}]`,
    );
  }

  const requiredStringFields = ['name', 'role', 'audience', 'deliverables', 'model_requirements'];
  for (const tpl of templates) {
    for (const loc of ['zh', 'zh-tw', 'en', 'ja', 'ar']) {
      const copy = tpl?.[loc];
      if (!copy || typeof copy !== 'object') {
        errors.push(`web/content/templates.json: template "${tpl?.key}" missing "${loc}" locale object`);
        continue;
      }
      for (const field of requiredStringFields) {
        if (typeof copy[field] !== 'string' || !copy[field].trim()) {
          errors.push(`web/content/templates.json: template "${tpl.key}".${loc}.${field} must be non-empty`);
        }
      }
      if (!Array.isArray(copy.tags) || copy.tags.length === 0) {
        errors.push(`web/content/templates.json: template "${tpl.key}".${loc}.tags must be non-empty`);
      }
    }
    if (tpl?.zh && tpl?.['zh-tw']) {
      if ((tpl.zh.tags?.length ?? 0) !== (tpl['zh-tw'].tags?.length ?? 0)) {
        errors.push(`web/content/templates.json: template "${tpl.key}" tag count mismatch between zh and zh-tw`);
      }
      if ((tpl.zh.packages?.length ?? 0) !== (tpl['zh-tw'].packages?.length ?? 0)) {
        errors.push(`web/content/templates.json: template "${tpl.key}" packages count mismatch between zh and zh-tw`);
      }
      if ((tpl.zh.examples?.length ?? 0) !== (tpl['zh-tw'].examples?.length ?? 0)) {
        errors.push(`web/content/templates.json: template "${tpl.key}" examples count mismatch between zh and zh-tw`);
      }
      if (!HAN_RE.test(JSON.stringify(tpl['zh-tw']))) {
        errors.push(`web/content/templates.json: template "${tpl.key}".zh-tw must contain Traditional Chinese characters`);
      }
    }
    if (tpl?.zh && tpl?.en) {
      if ((tpl.zh.tags?.length ?? 0) !== (tpl.en.tags?.length ?? 0)) {
        errors.push(`web/content/templates.json: template "${tpl.key}" tag count mismatch between zh and en`);
      }
      if ((tpl.zh.packages?.length ?? 0) !== (tpl.en.packages?.length ?? 0)) {
        errors.push(`web/content/templates.json: template "${tpl.key}" packages count mismatch between zh and en`);
      }
      if ((tpl.zh.examples?.length ?? 0) !== (tpl.en.examples?.length ?? 0)) {
        errors.push(`web/content/templates.json: template "${tpl.key}" examples count mismatch between zh and en`);
      }
      if (HAN_RE.test(JSON.stringify(tpl.en))) {
        errors.push(`web/content/templates.json: template "${tpl.key}".en contains unexpected Chinese characters`);
      }
    }
    if (tpl?.zh && tpl?.ja) {
      if ((tpl.zh.tags?.length ?? 0) !== (tpl.ja.tags?.length ?? 0)) {
        errors.push(`web/content/templates.json: template "${tpl.key}" tag count mismatch between zh and ja`);
      }
      if ((tpl.zh.packages?.length ?? 0) !== (tpl.ja.packages?.length ?? 0)) {
        errors.push(`web/content/templates.json: template "${tpl.key}" packages count mismatch between zh and ja`);
      }
      if ((tpl.zh.examples?.length ?? 0) !== (tpl.ja.examples?.length ?? 0)) {
        errors.push(`web/content/templates.json: template "${tpl.key}" examples count mismatch between zh and ja`);
      }
      if (!KANA_RE.test(JSON.stringify(tpl.ja))) {
        errors.push(`web/content/templates.json: template "${tpl.key}".ja must contain Japanese kana`);
      }
    }
    if (tpl?.zh && tpl?.ar) {
      if ((tpl.zh.tags?.length ?? 0) !== (tpl.ar.tags?.length ?? 0)) {
        errors.push(`web/content/templates.json: template "${tpl.key}" tag count mismatch between zh and ar`);
      }
      if ((tpl.zh.packages?.length ?? 0) !== (tpl.ar.packages?.length ?? 0)) {
        errors.push(`web/content/templates.json: template "${tpl.key}" packages count mismatch between zh and ar`);
      }
      if ((tpl.zh.examples?.length ?? 0) !== (tpl.ar.examples?.length ?? 0)) {
        errors.push(`web/content/templates.json: template "${tpl.key}" examples count mismatch between zh and ar`);
      }
      if (!ARABIC_RE.test(JSON.stringify(tpl.ar))) {
        errors.push(`web/content/templates.json: template "${tpl.key}".ar must contain Arabic script characters`);
      }
      if (HAN_RE.test(JSON.stringify(tpl.ar))) {
        errors.push(`web/content/templates.json: template "${tpl.key}".ar contains unexpected Chinese characters`);
      }
    }
  }

  let skillCount = 0;
  let pluginCount = 0;
  for (const kind of ['skills', 'plugins']) {
    const entries = webCatalog?.[kind] && typeof webCatalog[kind] === 'object' ? Object.entries(webCatalog[kind]) : [];
    if (kind === 'skills') skillCount = entries.length;
    if (kind === 'plugins') pluginCount = entries.length;
    for (const [key, item] of entries) {
      for (const field of ['name_zh', 'name_zh_tw', 'name_en', 'name_ja', 'name_ar', 'summary_zh', 'summary_zh_tw', 'summary_en', 'summary_ja', 'summary_ar']) {
        if (typeof item?.[field] !== 'string' || !item[field].trim()) {
          errors.push(`web/content/templates.json: ${kind}.${key}.${field} must be non-empty`);
        }
      }
      if (!HAN_RE.test(String(item?.summary_zh_tw ?? ''))) {
        errors.push(`web/content/templates.json: ${kind}.${key}.summary_zh_tw must contain Traditional Chinese characters`);
      }
      if (HAN_RE.test(String(item?.name_en ?? '')) || HAN_RE.test(String(item?.summary_en ?? ''))) {
        errors.push(`web/content/templates.json: ${kind}.${key} English copy contains unexpected Chinese characters`);
      }
      if (!KANA_RE.test(String(item?.summary_ja ?? ''))) {
        errors.push(`web/content/templates.json: ${kind}.${key}.summary_ja must contain Japanese kana`);
      }
      if (!ARABIC_RE.test(String(item?.summary_ar ?? ''))) {
        errors.push(`web/content/templates.json: ${kind}.${key}.summary_ar must contain Arabic script characters`);
      }
      if (HAN_RE.test(String(item?.name_ar ?? '')) || HAN_RE.test(String(item?.summary_ar ?? ''))) {
        errors.push(`web/content/templates.json: ${kind}.${key} Arabic copy contains unexpected Chinese characters`);
      }
    }
  }

  return {
    errors,
    warnings,
    stats: {
      templates: templates.length,
      skills: skillCount,
      plugins: pluginCount,
    },
  };
}

export function runAllI18nChecks(repoRoot, options = {}) {
  const only = options.only ? new Set(options.only) : new Set(['readme', 'docs', 'landing', 'catalog']);
  const sections = {};
  const errors = [];
  const warnings = [];

  if (only.has('readme')) {
    sections.readme = checkReadmeI18n(repoRoot, options);
  }
  if (only.has('docs')) {
    sections.docs = checkDocsAndBlogI18n(repoRoot);
  }
  if (only.has('landing')) {
    sections.landing = checkLandingPagesI18n(repoRoot, options);
  }
  if (only.has('catalog')) {
    sections.catalog = checkCatalogI18n(repoRoot);
  }

  for (const [name, res] of Object.entries(sections)) {
    for (const err of res.errors) errors.push(`[${name}] ${err}`);
    for (const warn of res.warnings) warnings.push(`[${name}] ${warn}`);
  }

  return {
    ok: errors.length === 0,
    errors,
    warnings,
    sections,
  };
}

function readChangedFilesFromGit(repoRoot, baseRef, headRef) {
  const argsList = [
    ['diff', '--name-only', `${baseRef}...${headRef}`],
    ['diff', '--name-only', `${baseRef}..${headRef}`],
  ];
  for (const args of argsList) {
    try {
      const out = execFileSync('git', args, { cwd: repoRoot, encoding: 'utf8', stdio: ['ignore', 'pipe', 'pipe'] });
      return out
        .split(/\r?\n/)
        .map((line) => normalizeRepoPath(line))
        .filter(Boolean);
    } catch {
      // Try next diff syntax.
    }
  }
  throw new Error(`Failed to compute git diff between "${baseRef}" and "${headRef}"`);
}

function parseCliArgs(argv) {
  const opts = {
    root: DEFAULT_REPO_ROOT,
    base: '',
    head: '',
    changedFiles: [],
    allowSingleLocale: false,
    only: null,
  };
  for (let i = 0; i < argv.length; i += 1) {
    const arg = argv[i];
    if (arg === '--root' && argv[i + 1]) {
      opts.root = path.resolve(argv[++i]);
    } else if (arg === '--base' && argv[i + 1]) {
      opts.base = argv[++i];
    } else if (arg === '--head' && argv[i + 1]) {
      opts.head = argv[++i];
    } else if (arg === '--changed-files' && argv[i + 1]) {
      opts.changedFiles = argv[++i]
        .split(',')
        .map((s) => normalizeRepoPath(s))
        .filter(Boolean);
    } else if (arg === '--allow-single-locale') {
      opts.allowSingleLocale = true;
    } else if (arg === '--only' && argv[i + 1]) {
      opts.only = argv[++i]
        .split(',')
        .map((s) => s.trim())
        .filter(Boolean);
    } else {
      throw new Error(`Unknown CLI argument: ${arg}`);
    }
  }
  return opts;
}

function writeStepSummary(result) {
  const summaryPath = process.env.GITHUB_STEP_SUMMARY;
  if (!summaryPath) return;
  const lines = [
    '### Multi-Language (i18n) Verification Summary',
    '',
    '| Scope | Status | Details |',
    '| --- | --- | --- |',
  ];
  for (const [name, sec] of Object.entries(result.sections)) {
    const status = sec.errors.length === 0 ? 'PASS' : `FAIL (${sec.errors.length})`;
    const details = Object.entries(sec.stats ?? {})
      .map(([k, v]) => `${k}=${v}`)
      .join(', ');
    lines.push(`| ${name} | ${status} | ${details || '-'} |`);
  }
  if (result.warnings.length > 0) {
    lines.push('', '**Warnings**', ...result.warnings.map((w) => `- ${w}`));
  }
  if (result.errors.length > 0) {
    lines.push('', '**Errors**', ...result.errors.map((e) => `- ${e}`));
  }
  lines.push('');
  appendFileSync(summaryPath, `${lines.join('\n')}\n`, 'utf8');
}

function main() {
  const opts = parseCliArgs(process.argv.slice(2));
  let changedFiles = opts.changedFiles;
  if (changedFiles.length === 0 && opts.base && opts.head) {
    changedFiles = readChangedFilesFromGit(opts.root, opts.base, opts.head);
  }
  const result = runAllI18nChecks(opts.root, {
    changedFiles,
    allowSingleLocale: opts.allowSingleLocale,
    only: opts.only,
  });

  for (const [name, sec] of Object.entries(result.sections)) {
    const status = sec.errors.length === 0 ? 'OK' : 'FAIL';
    const summary = Object.entries(sec.stats ?? {})
      .map(([k, v]) => `${k}=${v}`)
      .join(' ');
    console.log(`[i18n:${name}] ${status}${summary ? ` (${summary})` : ''}`);
  }
  for (const warning of result.warnings) {
    if (process.env.GITHUB_ACTIONS) {
      console.log(`::warning::${warning}`);
    } else {
      console.warn(`WARN: ${warning}`);
    }
  }
  for (const error of result.errors) {
    if (process.env.GITHUB_ACTIONS) {
      console.error(`::error::${error}`);
    } else {
      console.error(`ERROR: ${error}`);
    }
  }

  writeStepSummary(result);
  if (!result.ok) {
    process.exitCode = 1;
  }
}

if (process.argv[1] && import.meta.url === pathToFileURL(path.resolve(process.argv[1])).href) {
  main();
}
