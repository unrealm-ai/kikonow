export type BuiltinLocale = 'zh-CN' | 'zh-TW' | 'en-US' | 'ko-KR' | 'ja-JP';
export type LocaleCode = BuiltinLocale | (string & {});

export interface LocaleOption {
  code: LocaleCode;
  /** Short badge label used in compact toggles (e.g. "中", "繁", "EN"). */
  shortLabel: string;
  /** Native display name (e.g. "简体中文", "繁體中文", "English"). */
  label: string;
  /** Value written to document.documentElement.lang. */
  htmlLang: string;
  /** BCP-47 locale passed to Intl formatters and localeCompare. */
  intlLocale: string;
  /** Maps to backend ResourceCard summary language. */
  summaryLang: 'zh' | 'zh-TW' | 'en' | 'ja';
}

export type MessageParams = Record<string, string | number>;
export type MessageDictionary = Record<string, string>;

export interface SetLocaleOptions {
  persist?: boolean;
  syncUrl?: boolean;
}
