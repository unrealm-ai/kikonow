import { D2ApiError } from './client';
import { currentLocale, getMessagesForLocale, t, withLangQuery, type LocaleCode } from '../i18n';

export const LEGAL_SLUG_TERMS = 'terms';
export const LEGAL_SLUG_PRIVACY = 'privacy';
export const MAX_LEGAL_DOCUMENTS = 12;
export const MAX_LEGAL_SLUG_CHARS = 64;
export const MAX_LEGAL_TITLE_CHARS = 120;
export const MAX_LEGAL_CONTENT_BYTES = 200 * 1024;

const LEGAL_SLUG_RE = /^[a-z0-9][a-z0-9-]{0,63}$/;
const DEFAULT_SITE_COMPANY_NAME_CANONICAL = '\u676d\u5dde\u672a\u77e5\u9886\u57df\u6709\u9650\u516c\u53f8';

export interface LegalDocument {
  slug: string;
  builtin: boolean;
  enabled: boolean;
  require_consent: boolean;
  show_in_footer: boolean;
  title_zh: string;
  title_en: string;
  content_zh: string;
  content_en: string;
}

export interface LegalSettings {
  version: number;
  source: 'default' | 'database';
  enabled: boolean;
  require_consent_on_register: boolean;
  updated_at?: string;
  documents: LegalDocument[];
  default_documents: LegalDocument[];
}

export interface LegalSettingsWrite {
  expected_version: number;
  enabled: boolean;
  require_consent_on_register: boolean;
  documents: LegalDocument[];
}

export interface PublicLegalDocumentSummary {
  slug: string;
  builtin: boolean;
  require_consent: boolean;
  show_in_footer: boolean;
  title_zh: string;
  title_en: string;
}

export interface PublicLegalSummary {
  enabled: boolean;
  require_consent_on_register: boolean;
  documents: PublicLegalDocumentSummary[];
}

export interface PublicLegalDocument extends PublicLegalDocumentSummary {
  content_zh: string;
  content_en: string;
  version: number;
  updated_at?: string;
  documents: PublicLegalDocumentSummary[];
}

export interface LegalSitePreviewContext {
  company_name?: string;
  contact_emails?: string[];
  contact_phone?: string;
  company_website?: string;
}

export function emptyPublicLegalSummary(): PublicLegalSummary {
  return {
    enabled: false,
    require_consent_on_register: false,
    documents: [],
  };
}

export function isValidLegalSlug(raw: string | undefined | null): boolean {
  const value = (raw || '').trim();
  return value.length > 0 && value.length <= MAX_LEGAL_SLUG_CHARS && LEGAL_SLUG_RE.test(value);
}

export function isBuiltinLegalSlug(slug: string | undefined | null): boolean {
  return slug === LEGAL_SLUG_TERMS || slug === LEGAL_SLUG_PRIVACY;
}

export function parseLegalRoute(pathname: string): { isLegalRoute: boolean; slug: string } {
  if (/^\/terms\/?$/.test(pathname)) {
    return { isLegalRoute: true, slug: LEGAL_SLUG_TERMS };
  }
  if (/^\/privacy\/?$/.test(pathname)) {
    return { isLegalRoute: true, slug: LEGAL_SLUG_PRIVACY };
  }
  if (/^\/legal\/?$/.test(pathname)) {
    return { isLegalRoute: true, slug: '' };
  }
  const match = /^\/legal\/([a-z0-9][a-z0-9-]{0,63})\/?$/.exec(pathname);
  if (match && match[1]) {
    return { isLegalRoute: true, slug: match[1] };
  }
  return { isLegalRoute: false, slug: '' };
}

export function legalDocumentPath(slug: string, locale: LocaleCode = currentLocale.value): string {
  const base = `/legal/${encodeURIComponent(slug)}`;
  return locale === 'zh-CN' ? base : withLangQuery(base, locale);
}

export function localizedLegalTitle(
  doc: Pick<PublicLegalDocumentSummary, 'slug' | 'title_zh' | 'title_en'>,
  locale: LocaleCode = currentLocale.value,
): string {
  const zh = (doc.title_zh || '').trim();
  const en = (doc.title_en || '').trim();
  if (locale === 'zh-CN' || locale === 'zh-TW') return zh || en || doc.slug;
  return en || zh || doc.slug;
}

export function localizedLegalContent(
  doc: Pick<PublicLegalDocument, 'content_zh' | 'content_en'>,
  locale: LocaleCode = currentLocale.value,
): string {
  const zh = doc.content_zh || '';
  const en = doc.content_en || '';
  if (locale === 'zh-CN' || locale === 'zh-TW') return zh.trim() ? zh : en;
  return en.trim() ? en : zh;
}

export function sanitizePublicLegalSummary(raw: unknown): PublicLegalSummary {
  if (!raw || typeof raw !== 'object') return emptyPublicLegalSummary();
  const obj = raw as Record<string, unknown>;
  if (obj.enabled !== true || !Array.isArray(obj.documents)) return emptyPublicLegalSummary();
  const seen = new Set<string>();
  const documents: PublicLegalDocumentSummary[] = [];
  for (const item of obj.documents) {
    if (!item || typeof item !== 'object') continue;
    const rec = item as Record<string, unknown>;
    const slug = typeof rec.slug === 'string' ? rec.slug.trim().toLowerCase() : '';
    if (!isValidLegalSlug(slug) || seen.has(slug)) continue;
    const title_zh = typeof rec.title_zh === 'string' ? rec.title_zh.trim() : '';
    const title_en = typeof rec.title_en === 'string' ? rec.title_en.trim() : '';
    if (!title_zh && !title_en) continue;
    seen.add(slug);
    documents.push({
      slug,
      builtin: isBuiltinLegalSlug(slug),
      require_consent: rec.require_consent === true,
      show_in_footer: rec.show_in_footer !== false,
      title_zh,
      title_en,
    });
    if (documents.length >= MAX_LEGAL_DOCUMENTS) break;
  }
  if (!documents.length) return emptyPublicLegalSummary();
  const hasConsentDoc = documents.some(doc => doc.require_consent);
  return {
    enabled: true,
    require_consent_on_register: obj.require_consent_on_register === true && hasConsentDoc,
    documents,
  };
}

export function buildPublicLegalSummaryFromSettings(
  settings: Pick<LegalSettings, 'enabled' | 'require_consent_on_register' | 'documents'>,
): PublicLegalSummary {
  if (!settings.enabled) return emptyPublicLegalSummary();
  const active = (settings.documents || [])
    .filter(doc => doc.enabled && isValidLegalSlug(doc.slug) && ((doc.title_zh || '').trim() || (doc.title_en || '').trim()))
    .map<PublicLegalDocumentSummary>(doc => ({
      slug: doc.slug.trim().toLowerCase(),
      builtin: isBuiltinLegalSlug(doc.slug.trim().toLowerCase()),
      require_consent: doc.require_consent,
      show_in_footer: doc.show_in_footer,
      title_zh: (doc.title_zh || '').trim(),
      title_en: (doc.title_en || '').trim(),
    }));
  if (!active.length) return emptyPublicLegalSummary();
  return {
    enabled: true,
    require_consent_on_register: settings.require_consent_on_register && active.some(doc => doc.require_consent),
    documents: active,
  };
}

export function interpolateLegalPreview(
  content: string,
  site: LegalSitePreviewContext,
  lang: 'zh' | 'en',
): string {
  if (!content || !content.includes('{{')) return content;
  const dict = getMessagesForLocale(lang === 'en' ? 'en-US' : 'zh-CN');
  const rawCompany = (site.company_name || '').trim();
  const company =
    lang === 'en'
      ? rawCompany === DEFAULT_SITE_COMPANY_NAME_CANONICAL
        ? 'Hangzhou Unrealm Co., Ltd.'
        : rawCompany || dict['settings.legal.previewFallbackCompany'] || 'the Platform Operator'
      : rawCompany || dict['settings.legal.previewFallbackCompany'] || '';
  const firstEmail = (site.contact_emails || []).map(item => item.trim()).find(Boolean) || '';
  const contact =
    firstEmail ||
    (site.contact_phone || '').trim() ||
    dict['settings.legal.previewFallbackContact'] ||
    '';
  const website =
    (site.company_website || '').trim() ||
    dict['settings.legal.previewFallbackWebsite'] ||
    '';

  return content
    .replaceAll('{{company_name}}', company)
    .replaceAll('{{contact_email}}', contact)
    .replaceAll('{{company_website}}', website);
}

export async function fetchPublicLegalDocument(
  slug: string,
  signal?: AbortSignal,
): Promise<PublicLegalDocument> {
  const clean = slug.trim().toLowerCase();
  if (!isValidLegalSlug(clean)) {
    throw new D2ApiError(404, 'legal_document_not_found', t('shell.legal.notFoundTitle'));
  }
  const response = await fetch(`/api/v1/legal/documents/${encodeURIComponent(clean)}`, {
    headers: { Accept: 'application/json' },
    credentials: 'same-origin',
    signal: signal ?? AbortSignal.timeout(20_000),
  });
  const payload = await response.json().catch(() => null);
  if (!response.ok) {
    const requestId = payload?.error?.request_id || response.headers.get('X-Request-ID');
    const code = payload?.error?.code || `HTTP_${response.status}`;
    const msg = payload?.error?.message || t('shell.legal.loadFailed');
    throw new D2ApiError(
      response.status,
      code,
      requestId ? `${msg}${t('api.platform.requestIdSuffix', { id: requestId })}` : msg,
    );
  }
  if (!payload || typeof payload !== 'object') {
    throw new D2ApiError(response.status, 'INVALID_JSON_RESPONSE', t('api.platform.invalidResponseFormat'));
  }
  return payload as PublicLegalDocument;
}
