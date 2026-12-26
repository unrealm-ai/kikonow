import { computed, shallowRef } from 'vue';
import { realPlatform } from './platform';
import {
  buildPublicLegalSummaryFromSettings,
  emptyPublicLegalSummary,
  sanitizePublicLegalSummary,
  type LegalSettings,
  type PublicLegalDocumentSummary,
  type PublicLegalSummary,
} from './legal';
import { t } from '../i18n';

export interface SitePublicInfo {
  wechat_group_qr: string;
  contact_emails: string[];
  contact_phone: string;
  icp_filing: string;
  public_security_filing: string;
  company_name: string;
  company_website: string;
  legal?: PublicLegalSummary | undefined;
}

export interface SiteSettings {
  version: number;
  source: 'default' | 'database';
  wechat_group_qr: string;
  contact_emails: string[];
  contact_phone: string;
  icp_filing: string;
  public_security_filing: string;
  company_name: string;
  company_website: string;
}

export interface SiteSettingsWrite {
  expected_version: number;
  wechat_group_qr: string;
  contact_emails: string[];
  contact_phone: string;
  icp_filing: string;
  public_security_filing: string;
  company_name: string;
  company_website: string;
}

export const DEFAULT_SITE_WECHAT_GROUP_QR = '/brand/community-group-qr.jpg';
export const DEFAULT_SITE_CONTACT_EMAIL = 'public@weizhilingyu.com';
export const DEFAULT_SITE_ICP_FILING = '浙ICP备2023040519号-3';
export const DEFAULT_SITE_COMPANY_NAME = '杭州未知领域有限公司';
export const DEFAULT_SITE_COMPANY_WEBSITE = 'https://weizhilingyu.com';

export const MAX_SITE_CONTACT_EMAILS = 3;
export const MAX_SITE_PHONE_CHARS = 64;
export const MAX_SITE_FILING_CHARS = 120;
export const MAX_SITE_COMPANY_NAME_CHARS = 120;
export const MAX_SITE_URL_CHARS = 512;
export const MAX_SITE_QR_BYTES = 1024 * 1024;

export const ICP_FILING_URL = 'https://beian.miit.gov.cn/';
export const PUBLIC_SECURITY_FILING_BASE_URL = 'https://beian.mps.gov.cn/';

const ALLOWED_QR_MIMES = new Set(['image/png', 'image/jpeg', 'image/jpg', 'image/webp']);
const BRAND_QR_PATH_RE = /^\/brand\/[a-zA-Z0-9._/-]+\.(?:png|jpe?g|webp)$/;
const DATA_QR_PREFIX_RE = /^data:image\/(?:png|jpeg|webp);base64,[A-Za-z0-9+/=\s]+$/;

export function defaultSiteDraft(): SitePublicInfo {
  return {
    wechat_group_qr: DEFAULT_SITE_WECHAT_GROUP_QR,
    contact_emails: [DEFAULT_SITE_CONTACT_EMAIL],
    contact_phone: '',
    icp_filing: DEFAULT_SITE_ICP_FILING,
    public_security_filing: '',
    company_name: DEFAULT_SITE_COMPANY_NAME,
    company_website: DEFAULT_SITE_COMPANY_WEBSITE,
  };
}

export function isSafeSiteQrSrc(raw: string | undefined | null): boolean {
  const value = (raw || '').trim();
  if (!value) return false;
  if (BRAND_QR_PATH_RE.test(value) && !value.includes('..')) return true;
  if (DATA_QR_PREFIX_RE.test(value)) return true;
  try {
    const parsed = new URL(value);
    return parsed.protocol === 'https:' && Boolean(parsed.host) && !parsed.username && !parsed.password;
  } catch {
    return false;
  }
}

export function isSafeSiteLink(raw: string | undefined | null): boolean {
  const value = (raw || '').trim();
  if (!value) return false;
  try {
    const parsed = new URL(value);
    return (
      (parsed.protocol === 'https:' || parsed.protocol === 'http:') &&
      Boolean(parsed.host) &&
      !parsed.username &&
      !parsed.password
    );
  } catch {
    return false;
  }
}

export function isValidSiteEmail(raw: string | undefined | null): boolean {
  const value = (raw || '').trim();
  if (!value || value.length > 254 || /\s/.test(value)) return false;
  const parts = value.split('@');
  if (parts.length !== 2 || !parts[0] || !parts[1]) return false;
  const domain = parts[1];
  return domain.includes('.') && !domain.startsWith('.') && !domain.endsWith('.');
}

export function publicSecurityFilingUrl(filing: string | undefined | null): string {
  const text = (filing || '').trim();
  const match = /\d{8,}/.exec(text);
  if (match) {
    return `https://beian.mps.gov.cn/#/query/webSearch?code=${match[0]}`;
  }
  return PUBLIC_SECURITY_FILING_BASE_URL;
}

export async function readSiteQrFileAsDataUrl(file: File): Promise<string> {
  const mime = (file.type || '').toLowerCase();
  if (!ALLOWED_QR_MIMES.has(mime)) {
    throw new Error(t('settings.site.errorInvalidQrFile'));
  }
  if (file.size > MAX_SITE_QR_BYTES) {
    throw new Error(t('settings.site.errorQrTooLarge'));
  }
  const normalizedMime = mime === 'image/jpg' ? 'image/jpeg' : mime;
  if (typeof file.arrayBuffer === 'function') {
    const buf = new Uint8Array(await file.arrayBuffer());
    let binary = '';
    const chunk = 0x8000;
    for (let i = 0; i < buf.length; i += chunk) {
      binary += String.fromCharCode(...buf.subarray(i, i + chunk));
    }
    return `data:${normalizedMime};base64,${btoa(binary)}`;
  }
  return await new Promise<string>((resolve, reject) => {
    const reader = new FileReader();
    reader.onload = () => {
      if (typeof reader.result === 'string') resolve(reader.result);
      else reject(new Error(t('settings.site.errorQrReadFailed')));
    };
    reader.onerror = () => reject(new Error(t('settings.site.errorQrReadFailed')));
    reader.readAsDataURL(file);
  });
}

export function sanitizePublicSiteInfo(raw: unknown): SitePublicInfo | null {
  if (!raw || typeof raw !== 'object') return null;
  const obj = raw as Record<string, unknown>;
  if (typeof obj.wechat_group_qr !== 'string' || !Array.isArray(obj.contact_emails)) return null;

  const qrRaw = obj.wechat_group_qr.trim();
  const wechat_group_qr = isSafeSiteQrSrc(qrRaw) ? qrRaw : '';

  const seenEmails = new Set<string>();
  const contact_emails: string[] = [];
  for (const item of obj.contact_emails) {
    if (typeof item !== 'string') continue;
    const trimmed = item.trim();
    const key = trimmed.toLowerCase();
    if (!isValidSiteEmail(trimmed) || seenEmails.has(key)) continue;
    seenEmails.add(key);
    contact_emails.push(trimmed);
    if (contact_emails.length >= MAX_SITE_CONTACT_EMAILS) break;
  }

  const contact_phone = typeof obj.contact_phone === 'string' ? obj.contact_phone.trim() : '';
  const icp_filing = typeof obj.icp_filing === 'string' ? obj.icp_filing.trim() : '';
  const public_security_filing = typeof obj.public_security_filing === 'string' ? obj.public_security_filing.trim() : '';
  const company_name = typeof obj.company_name === 'string' ? obj.company_name.trim() : '';
  const websiteRaw = typeof obj.company_website === 'string' ? obj.company_website.trim() : '';
  const company_website = isSafeSiteLink(websiteRaw) ? websiteRaw : '';

  const legal = sanitizePublicLegalSummary(obj.legal);

  return {
    wechat_group_qr,
    contact_emails,
    contact_phone,
    icp_filing,
    public_security_filing,
    company_name,
    company_website,
    legal,
  };
}

const emptyInfo = (): SitePublicInfo => ({
  wechat_group_qr: '',
  contact_emails: [],
  contact_phone: '',
  icp_filing: '',
  public_security_filing: '',
  company_name: '',
  company_website: '',
  legal: emptyPublicLegalSummary(),
});

const siteInfoState = shallowRef<SitePublicInfo>(emptyInfo());
let loadedOnce = false;
let inflight: Promise<SitePublicInfo> | null = null;

export const siteInfo = computed(() => siteInfoState.value);
export const hasSiteContactInfo = computed(() => {
  const s = siteInfoState.value;
  return Boolean(isSafeSiteQrSrc(s.wechat_group_qr) || s.contact_emails.length > 0 || s.contact_phone);
});
export const hasSiteCompanyInfo = computed(() => {
  const s = siteInfoState.value;
  return Boolean(s.company_name || isSafeSiteLink(s.company_website));
});
export const hasSiteFilingInfo = computed(() => {
  const s = siteInfoState.value;
  return Boolean(s.icp_filing || s.public_security_filing);
});
export const siteLegalSummary = computed<PublicLegalSummary>(
  () => siteInfoState.value.legal ?? emptyPublicLegalSummary(),
);
export const allPublicLegalDocuments = computed<PublicLegalDocumentSummary[]>(() =>
  siteLegalSummary.value.enabled ? siteLegalSummary.value.documents : [],
);
export const footerLegalDocuments = computed<PublicLegalDocumentSummary[]>(() =>
  allPublicLegalDocuments.value.filter(doc => doc.show_in_footer),
);
export const registerConsentDocuments = computed<PublicLegalDocumentSummary[]>(() =>
  siteLegalSummary.value.enabled && siteLegalSummary.value.require_consent_on_register
    ? siteLegalSummary.value.documents.filter(doc => doc.require_consent)
    : [],
);

export function applySiteSettingsToPublic(settings: SitePublicInfo): void {
  const prevLegal = siteInfoState.value.legal ?? emptyPublicLegalSummary();
  const next = sanitizePublicSiteInfo(settings) ?? emptyInfo();
  siteInfoState.value = {
    ...next,
    legal: settings.legal ? (next.legal ?? prevLegal) : prevLegal,
  };
  loadedOnce = true;
}

export function applyLegalSettingsToPublic(
  settings: Pick<LegalSettings, 'enabled' | 'require_consent_on_register' | 'documents'>,
): void {
  siteInfoState.value = {
    ...siteInfoState.value,
    legal: buildPublicLegalSummaryFromSettings(settings),
  };
}

export async function loadSiteInfo(force = false): Promise<SitePublicInfo> {
  if (!realPlatform) {
    const mock = defaultSiteDraft();
    siteInfoState.value = mock;
    loadedOnce = true;
    return mock;
  }
  if (loadedOnce && !force) return siteInfoState.value;
  if (inflight && !force) return inflight;
  let run: Promise<SitePublicInfo> | null = null;
  run = (async () => {
    try {
      const response = await fetch('/api/v1/site', {
        headers: { Accept: 'application/json' },
        credentials: 'same-origin',
      });
      if (!response.ok) return siteInfoState.value;
      const parsed = sanitizePublicSiteInfo(await response.json());
      if (parsed) {
        siteInfoState.value = parsed;
        loadedOnce = true;
      }
      return siteInfoState.value;
    } catch {
      return siteInfoState.value;
    } finally {
      if (inflight === run) inflight = null;
    }
  })();
  inflight = run;
  return run;
}

export function resetSiteInfoState(): void {
  siteInfoState.value = emptyInfo();
  loadedOnce = false;
  inflight = null;
}
