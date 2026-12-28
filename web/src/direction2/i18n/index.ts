import { computed, ref, type ComputedRef, type Ref } from 'vue';
import type {
  BuiltinLocale,
  LocaleCode,
  LocaleOption,
  MessageDictionary,
  MessageParams,
  SetLocaleOptions,
  TextDirection,
} from './types';

import zhCommon from './locales/zh-CN/common';
import zhShell from './locales/zh-CN/shell';
import zhMarket from './locales/zh-CN/market';
import zhChat from './locales/zh-CN/chat';
import zhTasks from './locales/zh-CN/tasks';
import zhWorkforce from './locales/zh-CN/workforce';
import zhChannels from './locales/zh-CN/channels';
import zhTriggers from './locales/zh-CN/triggers';
import zhResources from './locales/zh-CN/resources';
import zhSettings from './locales/zh-CN/settings';
import zhApi from './locales/zh-CN/api';
import zhHome from './locales/zh-CN/home';
import zhProjects from './locales/zh-CN/projects';

import zhTwCommon from './locales/zh-TW/common';
import zhTwShell from './locales/zh-TW/shell';
import zhTwMarket from './locales/zh-TW/market';
import zhTwChat from './locales/zh-TW/chat';
import zhTwTasks from './locales/zh-TW/tasks';
import zhTwWorkforce from './locales/zh-TW/workforce';
import zhTwChannels from './locales/zh-TW/channels';
import zhTwTriggers from './locales/zh-TW/triggers';
import zhTwResources from './locales/zh-TW/resources';
import zhTwSettings from './locales/zh-TW/settings';
import zhTwApi from './locales/zh-TW/api';
import zhTwHome from './locales/zh-TW/home';
import zhTwProjects from './locales/zh-TW/projects';

import enCommon from './locales/en-US/common';
import enShell from './locales/en-US/shell';
import enMarket from './locales/en-US/market';
import enChat from './locales/en-US/chat';
import enTasks from './locales/en-US/tasks';
import enWorkforce from './locales/en-US/workforce';
import enChannels from './locales/en-US/channels';
import enTriggers from './locales/en-US/triggers';
import enResources from './locales/en-US/resources';
import enSettings from './locales/en-US/settings';
import enApi from './locales/en-US/api';
import enHome from './locales/en-US/home';
import enProjects from './locales/en-US/projects';

import koCommon from './locales/ko-KR/common';
import koShell from './locales/ko-KR/shell';
import koMarket from './locales/ko-KR/market';
import koChat from './locales/ko-KR/chat';
import koTasks from './locales/ko-KR/tasks';
import koWorkforce from './locales/ko-KR/workforce';
import koChannels from './locales/ko-KR/channels';
import koTriggers from './locales/ko-KR/triggers';
import koResources from './locales/ko-KR/resources';
import koSettings from './locales/ko-KR/settings';
import koApi from './locales/ko-KR/api';
import koHome from './locales/ko-KR/home';
import koProjects from './locales/ko-KR/projects';

import jaCommon from './locales/ja-JP/common';
import jaShell from './locales/ja-JP/shell';
import jaMarket from './locales/ja-JP/market';
import jaChat from './locales/ja-JP/chat';
import jaTasks from './locales/ja-JP/tasks';
import jaWorkforce from './locales/ja-JP/workforce';
import jaChannels from './locales/ja-JP/channels';
import jaTriggers from './locales/ja-JP/triggers';
import jaResources from './locales/ja-JP/resources';
import jaSettings from './locales/ja-JP/settings';
import jaApi from './locales/ja-JP/api';
import jaHome from './locales/ja-JP/home';
import jaProjects from './locales/ja-JP/projects';

import arCommon from './locales/ar-SA/common';
import arShell from './locales/ar-SA/shell';
import arMarket from './locales/ar-SA/market';
import arChat from './locales/ar-SA/chat';
import arTasks from './locales/ar-SA/tasks';
import arWorkforce from './locales/ar-SA/workforce';
import arChannels from './locales/ar-SA/channels';
import arTriggers from './locales/ar-SA/triggers';
import arResources from './locales/ar-SA/resources';
import arSettings from './locales/ar-SA/settings';
import arApi from './locales/ar-SA/api';
import arHome from './locales/ar-SA/home';
import arProjects from './locales/ar-SA/projects';

export type {
  BuiltinLocale,
  LocaleCode,
  LocaleOption,
  MessageDictionary,
  MessageParams,
  SetLocaleOptions,
  TextDirection,
};

type PrefixedKeys<P extends string, T extends Record<string, string>> =
  `${P}.${Extract<keyof T, string>}`;

export type MessageKey =
  | PrefixedKeys<'common', typeof zhCommon>
  | PrefixedKeys<'shell', typeof zhShell>
  | PrefixedKeys<'market', typeof zhMarket>
  | PrefixedKeys<'chat', typeof zhChat>
  | PrefixedKeys<'tasks', typeof zhTasks>
  | PrefixedKeys<'workforce', typeof zhWorkforce>
  | PrefixedKeys<'channels', typeof zhChannels>
  | PrefixedKeys<'triggers', typeof zhTriggers>
  | PrefixedKeys<'resources', typeof zhResources>
  | PrefixedKeys<'settings', typeof zhSettings>
  | PrefixedKeys<'api', typeof zhApi>
  | PrefixedKeys<'home', typeof zhHome>
  | PrefixedKeys<'projects', typeof zhProjects>;

export const DEFAULT_LOCALE: BuiltinLocale = 'zh-CN';
export const FALLBACK_LOCALE: BuiltinLocale = 'en-US';
export const LOCALE_STORAGE_KEY = 'kiko_locale';

const BUILTIN_LOCALE_OPTIONS: readonly LocaleOption[] = [
  {
    code: 'zh-CN',
    shortLabel: '中',
    label: '简体中文',
    htmlLang: 'zh-CN',
    intlLocale: 'zh-CN',
    summaryLang: 'zh',
  },
  {
    code: 'zh-TW',
    shortLabel: '繁',
    label: '繁體中文',
    htmlLang: 'zh-TW',
    intlLocale: 'zh-TW',
    summaryLang: 'zh-TW',
  },
  {
    code: 'en-US',
    shortLabel: 'EN',
    label: 'English',
    htmlLang: 'en',
    intlLocale: 'en-US',
    summaryLang: 'en',
  },
  {
    code: 'ko-KR',
    shortLabel: 'KO',
    label: '한국어',
    htmlLang: 'ko-KR',
    intlLocale: 'ko-KR',
    summaryLang: 'en',
  },
  {
    code: 'ja-JP',
    shortLabel: 'JA',
    label: '日本語',
    htmlLang: 'ja',
    intlLocale: 'ja-JP',
    summaryLang: 'ja',
  },
  {
    code: 'ar-SA',
    shortLabel: 'AR',
    label: 'العربية',
    htmlLang: 'ar',
    intlLocale: 'ar-SA',
    dir: 'rtl',
    summaryLang: 'ar',
  },
];

function buildBundle(namespaces: Record<string, Record<string, string>>): MessageDictionary {
  const out: MessageDictionary = {};
  for (const [prefix, entries] of Object.entries(namespaces)) {
    for (const [key, value] of Object.entries(entries)) {
      out[`${prefix}.${key}`] = value;
    }
  }
  return out;
}

const localeRegistry = ref<LocaleOption[]>([...BUILTIN_LOCALE_OPTIONS]);

const messageRegistry: Record<string, MessageDictionary> = {
  'zh-CN': buildBundle({
    common: zhCommon,
    shell: zhShell,
    market: zhMarket,
    chat: zhChat,
    tasks: zhTasks,
    workforce: zhWorkforce,
    channels: zhChannels,
    triggers: zhTriggers,
    resources: zhResources,
    settings: zhSettings,
    api: zhApi,
    home: zhHome,
    projects: zhProjects,
  }),
  'zh-TW': buildBundle({
    common: zhTwCommon,
    shell: zhTwShell,
    market: zhTwMarket,
    chat: zhTwChat,
    tasks: zhTwTasks,
    workforce: zhTwWorkforce,
    channels: zhTwChannels,
    triggers: zhTwTriggers,
    resources: zhTwResources,
    settings: zhTwSettings,
    api: zhTwApi,
    home: zhTwHome,
    projects: zhTwProjects,
  }),
  'en-US': buildBundle({
    common: enCommon,
    shell: enShell,
    market: enMarket,
    chat: enChat,
    tasks: enTasks,
    workforce: enWorkforce,
    channels: enChannels,
    triggers: enTriggers,
    resources: enResources,
    settings: enSettings,
    api: enApi,
    home: enHome,
    projects: enProjects,
  }),
  'ko-KR': buildBundle({
    common: koCommon,
    shell: koShell,
    market: koMarket,
    chat: koChat,
    tasks: koTasks,
    workforce: koWorkforce,
    channels: koChannels,
    triggers: koTriggers,
    resources: koResources,
    settings: koSettings,
    api: koApi,
    home: koHome,
    projects: koProjects,
  }),
  'ja-JP': buildBundle({
    common: jaCommon,
    shell: jaShell,
    market: jaMarket,
    chat: jaChat,
    tasks: jaTasks,
    workforce: jaWorkforce,
    channels: jaChannels,
    triggers: jaTriggers,
    resources: jaResources,
    settings: jaSettings,
    api: jaApi,
    home: jaHome,
    projects: jaProjects,
  }),
  'ar-SA': buildBundle({
    common: arCommon,
    shell: arShell,
    market: arMarket,
    chat: arChat,
    tasks: arTasks,
    workforce: arWorkforce,
    channels: arChannels,
    triggers: arTriggers,
    resources: arResources,
    settings: arSettings,
    api: arApi,
    home: arHome,
    projects: arProjects,
  }),
};

const registryRevision = ref(0);

function getStorage(): Storage | null {
  try {
    if (typeof window !== 'undefined' && window.localStorage) {
      return window.localStorage;
    }
  } catch {
    return null;
  }
  try {
    if (typeof globalThis !== 'undefined' && 'localStorage' in globalThis) {
      const s = (globalThis as { localStorage?: Storage }).localStorage;
      return s ?? null;
    }
  } catch {
    return null;
  }
  return null;
}

function readStoredLocale(): LocaleCode | null {
  const storage = getStorage();
  if (!storage) return null;
  try {
    return normalizeLocale(storage.getItem(LOCALE_STORAGE_KEY));
  } catch {
    return null;
  }
}

function writeStoredLocale(code: LocaleCode): void {
  const storage = getStorage();
  if (!storage) return;
  try {
    storage.setItem(LOCALE_STORAGE_KEY, code);
  } catch {
    // Ignore storage quota or privacy-mode errors.
  }
}

export function normalizeLocale(raw: string | null | undefined): LocaleCode | null {
  if (!raw) return null;
  const cleaned = raw.trim().replace(/_/g, '-');
  if (!cleaned) return null;
  const lower = cleaned.toLowerCase();

  for (const opt of localeRegistry.value) {
    if (opt.code.toLowerCase() === lower || opt.htmlLang.toLowerCase() === lower) {
      return opt.code;
    }
  }
  if (
    lower === 'zh-tw' ||
    lower === 'zh-hk' ||
    lower === 'zh-mo' ||
    lower === 'zh-hant' ||
    lower.startsWith('zh-hant-')
  ) {
    return 'zh-TW';
  }
  if (lower === 'zh' || lower.startsWith('zh-')) return 'zh-CN';
  if (lower === 'en' || lower.startsWith('en-')) return 'en-US';
  if (lower === 'ko' || lower.startsWith('ko-')) return 'ko-KR';
  if (lower === 'ja' || lower.startsWith('ja-') || lower === 'jp') return 'ja-JP';
  if (lower === 'ar' || lower.startsWith('ar-')) return 'ar-SA';

  const base = lower.split('-')[0];
  if (base) {
    for (const opt of localeRegistry.value) {
      if (opt.code.toLowerCase().split('-')[0] === base) {
        return opt.code;
      }
    }
  }
  return null;
}

export function detectBrowserLocale(): LocaleCode {
  try {
    if (typeof navigator !== 'undefined') {
      const candidates = Array.isArray(navigator.languages) && navigator.languages.length > 0
        ? navigator.languages
        : navigator.language
          ? [navigator.language]
          : [];
      for (const candidate of candidates) {
        const matched = normalizeLocale(candidate);
        if (matched) return matched;
      }
    }
  } catch {
    // Fall back to default locale.
  }
  return DEFAULT_LOCALE;
}

function readQueryLang(): string | null {
  try {
    if (typeof window === 'undefined' || !window.location) return null;
    const searchLang = new URLSearchParams(window.location.search).get('lang');
    if (searchLang) return searchLang;
    const hash = window.location.hash || '';
    const qIdx = hash.indexOf('?');
    if (qIdx >= 0) {
      const hashLang = new URLSearchParams(hash.slice(qIdx + 1)).get('lang');
      if (hashLang) return hashLang;
    }
  } catch {
    return null;
  }
  return null;
}

function readReferrerLocale(): LocaleCode | null {
  try {
    if (typeof document === 'undefined' || !document.referrer || typeof window === 'undefined' || !window.location) {
      return null;
    }
    const refUrl = new URL(document.referrer);
    if (refUrl.origin !== window.location.origin) return null;
    if (refUrl.pathname === '/zh-tw' || refUrl.pathname.startsWith('/zh-tw/')) {
      return 'zh-TW';
    }
    if (refUrl.pathname === '/en' || refUrl.pathname.startsWith('/en/')) {
      return 'en-US';
    }
    if (refUrl.pathname === '/ko' || refUrl.pathname.startsWith('/ko/')) {
      return 'ko-KR';
    }
    if (refUrl.pathname === '/ja' || refUrl.pathname.startsWith('/ja/')) {
      return 'ja-JP';
    }
    if (refUrl.pathname === '/ar' || refUrl.pathname.startsWith('/ar/')) {
      return 'ar-SA';
    }
  } catch {
    return null;
  }
  return null;
}

function syncDocumentLang(code: LocaleCode): void {
  try {
    if (typeof document !== 'undefined' && document.documentElement) {
      const opt = getLocaleOption(code);
      document.documentElement.lang = opt.htmlLang;
      document.documentElement.dir = opt.dir ?? 'ltr';
    }
  } catch {
    // Ignore non-DOM environments.
  }
}

export function getLocaleOption(code: LocaleCode = currentLocale.value): LocaleOption {
  const found = localeRegistry.value.find((opt) => opt.code === code);
  return found ?? BUILTIN_LOCALE_OPTIONS[0]!;
}

export function resolveInitialLocale(): LocaleCode {
  const queryLang = readQueryLang();
  if (queryLang) {
    if (queryLang.trim().toLowerCase() === 'auto') {
      const detected = detectBrowserLocale();
      writeStoredLocale(detected);
      return detected;
    }
    const normalized = normalizeLocale(queryLang);
    if (normalized) {
      writeStoredLocale(normalized);
      return normalized;
    }
  }

  const stored = readStoredLocale();
  if (stored) return stored;

  const fromReferrer = readReferrerLocale();
  if (fromReferrer) return fromReferrer;

  return DEFAULT_LOCALE;
}

export const currentLocale: Ref<LocaleCode> = ref<LocaleCode>(DEFAULT_LOCALE);

export const availableLocales: ComputedRef<LocaleOption[]> = computed(() => [
  ...localeRegistry.value,
]);

export const isZh: ComputedRef<boolean> = computed(() => currentLocale.value === 'zh-CN');
export const isEn: ComputedRef<boolean> = computed(() => currentLocale.value === 'en-US');
export const isAr: ComputedRef<boolean> = computed(() => currentLocale.value === 'ar-SA');
export const documentDir: ComputedRef<TextDirection> = computed(
  () => getLocaleOption(currentLocale.value).dir ?? 'ltr',
);
export const isRtl: ComputedRef<boolean> = computed(() => documentDir.value === 'rtl');
export const summaryLanguage: ComputedRef<'zh' | 'zh-TW' | 'en' | 'ja' | 'ar'> = computed(
  () => getLocaleOption(currentLocale.value).summaryLang,
);

export function initLocale(): LocaleCode {
  const resolved = resolveInitialLocale();
  currentLocale.value = resolved;
  syncDocumentLang(resolved);
  return resolved;
}

export function setLocale(next: LocaleCode, options: SetLocaleOptions = {}): LocaleCode {
  const normalized = normalizeLocale(next) ?? DEFAULT_LOCALE;
  currentLocale.value = normalized;
  if (options.persist !== false) {
    writeStoredLocale(normalized);
  }
  syncDocumentLang(normalized);
  if (options.syncUrl) {
    try {
      if (typeof window !== 'undefined' && window.location && window.history?.replaceState) {
        const url = new URL(window.location.href);
        if (url.searchParams.has('lang')) {
          url.searchParams.set(
            'lang',
            normalized === 'en-US'
              ? 'en'
              : normalized === 'zh-CN'
                ? 'zh'
                : normalized === 'zh-TW'
                  ? 'zh-tw'
                  : normalized === 'ko-KR'
                    ? 'ko'
                    : normalized === 'ja-JP'
                      ? 'ja'
                      : normalized === 'ar-SA'
                        ? 'ar'
                        : normalized,
          );
          window.history.replaceState(window.history.state, '', url.toString());
        }
      }
    } catch {
      // Ignore history API errors in sandboxed contexts.
    }
  }
  return normalized;
}

export function toggleLocale(options: SetLocaleOptions = {}): LocaleCode {
  const list = localeRegistry.value;
  const idx = list.findIndex((opt) => opt.code === currentLocale.value);
  const next = list[(idx + 1) % list.length]?.code ?? DEFAULT_LOCALE;
  return setLocale(next, options);
}

/**
 * Registers an additional locale at runtime (for future language packs beyond zh-CN and en-US).
 * Missing keys automatically fall back to en-US and then zh-CN.
 */
export function registerLocale(
  option: LocaleOption,
  messages: Partial<Record<MessageKey, string>>,
): void {
  const existingIdx = localeRegistry.value.findIndex((item) => item.code === option.code);
  if (existingIdx >= 0) {
    localeRegistry.value[existingIdx] = option;
  } else {
    localeRegistry.value = [...localeRegistry.value, option];
  }
  const merged: MessageDictionary = { ...(messageRegistry[option.code] ?? {}) };
  for (const [k, v] of Object.entries(messages)) {
    if (typeof v === 'string') merged[k] = v;
  }
  messageRegistry[option.code] = merged;
  registryRevision.value += 1;
}

const INTERPOLATION_RE = /\{([a-zA-Z0-9_]+)\}/g;

function interpolate(template: string, params?: MessageParams): string {
  if (!params) return template;
  return template.replace(INTERPOLATION_RE, (token, name: string) => {
    if (!Object.prototype.hasOwnProperty.call(params, name)) return token;
    const val = params[name];
    return val === undefined ? token : String(val);
  });
}

export function t(key: MessageKey, params?: MessageParams): string {
  void registryRevision.value;
  const active = currentLocale.value;
  const activeDict = messageRegistry[active];
  const raw =
    activeDict?.[key] ??
    (active !== FALLBACK_LOCALE ? messageRegistry[FALLBACK_LOCALE]?.[key] : undefined) ??
    messageRegistry[DEFAULT_LOCALE]?.[key] ??
    key;
  return interpolate(raw, params);
}

export function intlLocale(): string {
  return getLocaleOption(currentLocale.value).intlLocale;
}

function toValidDate(value: string | number | Date | null | undefined): Date | null {
  if (value === null || value === undefined || value === '') return null;
  const date = value instanceof Date ? value : new Date(value);
  return Number.isNaN(date.getTime()) ? null : date;
}

export function formatDateTime(
  value: string | number | Date | null | undefined,
  options?: Intl.DateTimeFormatOptions,
  fallback = '',
): string {
  const date = toValidDate(value);
  if (!date) return fallback;
  const loc = intlLocale();
  return options
    ? new Intl.DateTimeFormat(loc, options).format(date)
    : date.toLocaleString(loc);
}

export function formatDate(
  value: string | number | Date | null | undefined,
  options?: Intl.DateTimeFormatOptions,
  fallback = '',
): string {
  const date = toValidDate(value);
  if (!date) return fallback;
  const loc = intlLocale();
  return options
    ? new Intl.DateTimeFormat(loc, options).format(date)
    : date.toLocaleDateString(loc);
}

export function formatTime(
  value: string | number | Date | null | undefined,
  options?: Intl.DateTimeFormatOptions,
  fallback = '',
): string {
  const date = toValidDate(value);
  if (!date) return fallback;
  const loc = intlLocale();
  return options
    ? new Intl.DateTimeFormat(loc, options).format(date)
    : date.toLocaleTimeString(loc);
}

export function formatNumber(value: number, options?: Intl.NumberFormatOptions): string {
  return new Intl.NumberFormat(intlLocale(), options).format(value);
}

export function compareLocaleText(a: string, b: string): number {
  return a.localeCompare(b, intlLocale());
}

export function listSeparator(): string {
  if (currentLocale.value === 'zh-CN' || currentLocale.value === 'zh-TW' || currentLocale.value === 'ja-JP') return '、';
  if (currentLocale.value === 'ar-SA') return '، ';
  return ', ';
}

function normalizeSubPath(subPath: string): string {
  return subPath.replace(/^\/+/, '');
}

export function landingUrl(locale: LocaleCode = currentLocale.value): string {
  if (locale === 'zh-CN') return '/about/';
  if (locale === 'zh-TW') return '/zh-tw/';
  if (locale === 'ko-KR') return '/ko/';
  if (locale === 'ja-JP') return '/ja/';
  if (locale === 'ar-SA') return '/ar/';
  return '/en/';
}

export function docsUrl(subPath = '', locale: LocaleCode = currentLocale.value): string {
  const prefix =
    locale === 'zh-CN'
      ? '/docs/'
      : locale === 'zh-TW'
        ? '/zh-tw/docs/'
        : locale === 'ko-KR'
          ? '/ko/docs/'
          : locale === 'ja-JP'
            ? '/ja/docs/'
            : locale === 'ar-SA'
              ? '/ar/docs/'
              : '/en/docs/';
  const clean = normalizeSubPath(subPath);
  return clean ? `${prefix}${clean}` : prefix;
}

export function blogUrl(subPath = '', locale: LocaleCode = currentLocale.value): string {
  const prefix =
    locale === 'zh-CN'
      ? '/blog/'
      : locale === 'zh-TW'
        ? '/zh-tw/blog/'
        : locale === 'ko-KR'
          ? '/ko/blog/'
          : locale === 'ja-JP'
            ? '/ja/blog/'
            : locale === 'ar-SA'
              ? '/ar/blog/'
              : '/en/blog/';
  const clean = normalizeSubPath(subPath);
  return clean ? `${prefix}${clean}` : prefix;
}

export function templatesUrl(subPath = '', locale: LocaleCode = currentLocale.value): string {
  const prefix =
    locale === 'zh-CN'
      ? '/templates/'
      : locale === 'zh-TW'
        ? '/zh-tw/templates/'
        : locale === 'ko-KR'
          ? '/ko/templates/'
          : locale === 'ja-JP'
            ? '/ja/templates/'
            : locale === 'ar-SA'
              ? '/ar/templates/'
              : '/en/templates/';
  const clean = normalizeSubPath(subPath);
  return clean ? `${prefix}${clean}` : prefix;
}

export function withLangQuery(url: string, locale: LocaleCode = currentLocale.value): string {
  const code =
    locale === 'zh-CN'
      ? 'zh'
      : locale === 'zh-TW'
        ? 'zh-tw'
        : locale === 'en-US'
          ? 'en'
          : locale === 'ko-KR'
            ? 'ko'
            : locale === 'ja-JP'
              ? 'ja'
              : locale === 'ar-SA'
                ? 'ar'
                : locale;
  const [withoutHash = '', hash = ''] = url.split('#');
  const sep = withoutHash.includes('?') ? '&' : '?';
  return `${withoutHash}${sep}lang=${encodeURIComponent(code)}${hash ? `#${hash}` : ''}`;
}

export function getMessagesForLocale(code: LocaleCode): Readonly<MessageDictionary> {
  return messageRegistry[code] ?? {};
}

export function useI18n() {
  return {
    locale: currentLocale,
    isZh,
    isEn,
    isAr,
    isRtl,
    documentDir,
    summaryLanguage,
    availableLocales,
    setLocale,
    toggleLocale,
    t,
    intlLocale,
    formatDateTime,
    formatDate,
    formatTime,
    formatNumber,
    compareLocaleText,
    listSeparator,
    landingUrl,
    docsUrl,
    blogUrl,
    templatesUrl,
    withLangQuery,
  };
}

initLocale();
