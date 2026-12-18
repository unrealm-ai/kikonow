import { computed, shallowRef } from 'vue';
import { realPlatform } from './platform';
import { t } from '../i18n';

export type CommunityContactKind = 'wechat' | 'email' | 'phone' | 'link' | 'other';

export interface CommunityGroupItem {
  name: string;
  description: string;
  qr_image: string;
  link_url: string;
}

export interface CommunityContactItem {
  kind: CommunityContactKind;
  label: string;
  value: string;
  description: string;
  qr_image: string;
}

export interface CommunitySettings {
  version: number;
  source: 'default' | 'database';
  enabled: boolean;
  groups: CommunityGroupItem[];
  contacts: CommunityContactItem[];
}

export interface CommunitySettingsWrite {
  expected_version: number;
  enabled: boolean;
  groups: CommunityGroupItem[];
  contacts: CommunityContactItem[];
}

export interface CommunityPublicInfo {
  enabled: boolean;
  groups: CommunityGroupItem[];
  contacts: CommunityContactItem[];
}

export const DEFAULT_COMMUNITY_GROUP_QR = '/brand/community-group-qr.jpg';
export const MAX_COMMUNITY_GROUPS = 10;
export const MAX_COMMUNITY_CONTACTS = 10;
export const MAX_COMMUNITY_QR_BYTES = 1024 * 1024;

const ALLOWED_QR_MIMES = new Set(['image/png', 'image/jpeg', 'image/jpg', 'image/webp']);
const BRAND_QR_PATH_RE = /^\/brand\/[a-zA-Z0-9._/-]+\.(?:png|jpe?g|webp)$/;
const DATA_QR_PREFIX_RE = /^data:image\/(?:png|jpeg|webp);base64,[A-Za-z0-9+/=\s]+$/;

export function defaultCommunityDraft(): CommunityPublicInfo {
  return {
    enabled: true,
    groups: [
      {
        name: t('settings.community.defaultGroupName'),
        description: t('settings.community.defaultGroupDesc'),
        qr_image: DEFAULT_COMMUNITY_GROUP_QR,
        link_url: '',
      },
    ],
    contacts: [
      {
        kind: 'link',
        label: 'GitHub Issues',
        value: 'https://github.com/unrealm-ai/kikoteam/issues',
        description: t('settings.community.defaultContactDesc'),
        qr_image: '',
      },
    ],
  };
}

export function isSafeCommunityQrSrc(raw: string | undefined | null): boolean {
  const value = (raw || '').trim();
  if (!value) return false;
  if (BRAND_QR_PATH_RE.test(value) && !value.includes('..')) return true;
  if (DATA_QR_PREFIX_RE.test(value)) return true;
  try {
    const parsed = new URL(value);
    return parsed.protocol === 'https:' && Boolean(parsed.host);
  } catch {
    return false;
  }
}

export function isSafeCommunityLink(raw: string | undefined | null): boolean {
  const value = (raw || '').trim();
  if (!value) return false;
  try {
    const parsed = new URL(value);
    return (parsed.protocol === 'https:' || parsed.protocol === 'http:') && Boolean(parsed.host);
  } catch {
    return false;
  }
}

export function isValidCommunityEmail(raw: string | undefined | null): boolean {
  const value = (raw || '').trim();
  if (!value || value.length > 254 || /\s/.test(value)) return false;
  const parts = value.split('@');
  if (parts.length !== 2 || !parts[0] || !parts[1]) return false;
  const domain = parts[1];
  return domain.includes('.') && !domain.startsWith('.') && !domain.endsWith('.');
}

export async function readQrFileAsDataUrl(file: File): Promise<string> {
  const mime = (file.type || '').toLowerCase();
  if (!ALLOWED_QR_MIMES.has(mime)) {
    throw new Error(t('settings.community.errorInvalidQrFile'));
  }
  if (file.size > MAX_COMMUNITY_QR_BYTES) {
    throw new Error(t('settings.community.errorQrTooLarge'));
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
      else reject(new Error(t('settings.community.errorQrReadFailed')));
    };
    reader.onerror = () => reject(new Error(t('settings.community.errorQrReadFailed')));
    reader.readAsDataURL(file);
  });
}

function sanitizePublicInfo(raw: unknown): CommunityPublicInfo | null {
  if (!raw || typeof raw !== 'object') return null;
  const obj = raw as Record<string, unknown>;
  if (typeof obj.enabled !== 'boolean') return null;
  const groups: CommunityGroupItem[] = Array.isArray(obj.groups)
    ? obj.groups
        .filter((item): item is Record<string, unknown> => Boolean(item && typeof item === 'object'))
        .map(item => ({
          name: typeof item.name === 'string' ? item.name.trim() : '',
          description: typeof item.description === 'string' ? item.description.trim() : '',
          qr_image: typeof item.qr_image === 'string' ? item.qr_image.trim() : '',
          link_url: typeof item.link_url === 'string' ? item.link_url.trim() : '',
        }))
        .filter(item => item.name && (isSafeCommunityQrSrc(item.qr_image) || isSafeCommunityLink(item.link_url)))
    : [];
  const validKinds = new Set<CommunityContactKind>(['wechat', 'email', 'phone', 'link', 'other']);
  const contacts: CommunityContactItem[] = Array.isArray(obj.contacts)
    ? obj.contacts
        .filter((item): item is Record<string, unknown> => Boolean(item && typeof item === 'object'))
        .map(item => ({
          kind: (typeof item.kind === 'string' && validKinds.has(item.kind as CommunityContactKind)
            ? item.kind
            : 'other') as CommunityContactKind,
          label: typeof item.label === 'string' ? item.label.trim() : '',
          value: typeof item.value === 'string' ? item.value.trim() : '',
          description: typeof item.description === 'string' ? item.description.trim() : '',
          qr_image: typeof item.qr_image === 'string' ? item.qr_image.trim() : '',
        }))
        .filter(item => item.label && (item.value || isSafeCommunityQrSrc(item.qr_image)))
    : [];
  const enabled = obj.enabled && (groups.length > 0 || contacts.length > 0);
  return {
    enabled,
    groups: enabled ? groups : [],
    contacts: enabled ? contacts : [],
  };
}

const emptyInfo = (): CommunityPublicInfo => ({ enabled: false, groups: [], contacts: [] });
const communityInfoState = shallowRef<CommunityPublicInfo>(emptyInfo());
let loadedOnce = false;
let inflight: Promise<CommunityPublicInfo> | null = null;

export const communityInfo = computed(() => communityInfoState.value);
export const hasCommunityInfo = computed(
  () =>
    communityInfoState.value.enabled &&
    (communityInfoState.value.groups.length > 0 || communityInfoState.value.contacts.length > 0),
);

export function applyCommunitySettingsToPublic(settings: CommunitySettings): void {
  const next = sanitizePublicInfo(settings) ?? emptyInfo();
  communityInfoState.value = next;
  loadedOnce = true;
}

export async function loadCommunityInfo(force = false): Promise<CommunityPublicInfo> {
  if (!realPlatform) {
    const mock = defaultCommunityDraft();
    communityInfoState.value = mock;
    loadedOnce = true;
    return mock;
  }
  if (loadedOnce && !force) return communityInfoState.value;
  if (inflight && !force) return inflight;
  let run: Promise<CommunityPublicInfo> | null = null;
  run = (async () => {
    try {
      const response = await fetch('/api/v1/community', {
        headers: { Accept: 'application/json' },
        credentials: 'same-origin',
      });
      if (!response.ok) return communityInfoState.value;
      const parsed = sanitizePublicInfo(await response.json());
      if (parsed) {
        communityInfoState.value = parsed;
        loadedOnce = true;
      }
      return communityInfoState.value;
    } catch {
      return communityInfoState.value;
    } finally {
      if (inflight === run) inflight = null;
    }
  })();
  inflight = run;
  return run;
}

export function resetCommunityInfoState(): void {
  communityInfoState.value = emptyInfo();
  loadedOnce = false;
  inflight = null;
}
