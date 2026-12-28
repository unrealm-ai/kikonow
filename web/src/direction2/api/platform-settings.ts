import { platformRequest, post } from './platform';
import type { SiteSettings, SiteSettingsWrite } from './site';
import type { LegalSettings, LegalSettingsWrite } from './legal';

export interface MailSettingsFields {
  enabled: boolean;
  registration_verification_required: boolean;
  address: string;
  host: string;
  username: string;
  from: string;
  implicit_tls: boolean;
}
export type MailSettings = MailSettingsFields & {
  version: number;
  source: 'unset' | 'database';
  password_configured: boolean;
};
export type MailSettingsWrite = MailSettingsFields & { version: number; password?: string };

export type SmsProvider = '' | 'aliyun' | 'tencent';
export interface SmsSettingsFields {
  enabled: boolean;
  provider: SmsProvider;
  sign_name: string;
  template_code: string;
  region: string;
  sdk_app_id: string;
  access_key_id: string;
  template_include_ttl: boolean;
}
export type SmsSettings = SmsSettingsFields & {
  version: number;
  source: 'unset' | 'database';
  secret_configured: boolean;
};
export type SmsSettingsWrite = SmsSettingsFields & {
  version: number;
  access_key_secret?: string;
  test_phone?: string;
  test_receipt?: string;
};

export interface GithubOAuthApp {
  provider: 'github';
  purpose: 'plugin';
  version: number;
  enabled: boolean;
  client_id: string;
  has_client_secret: boolean;
  source: 'unset' | 'database';
  redirect_uri: string;
}
export interface GithubOAuthWrite {
  expected_version: number;
  enabled: boolean;
  client_id?: string;
  client_secret?: string;
  clear_client_secret?: boolean;
}

export interface WechatOAuthApp {
  provider: 'wechat';
  purpose: 'auth';
  version: number;
  enabled: boolean;
  client_id: string;
  has_client_secret: boolean;
  source: 'unset' | 'database';
  redirect_uri: string;
  callback_domain: string;
}
export interface WechatOAuthWrite {
  expected_version: number;
  enabled: boolean;
  client_id?: string;
  client_secret?: string;
  clear_client_secret?: boolean;
}

export type SocialOAuthProvider = 'google' | 'github';
export interface SocialOAuthApp {
  provider: SocialOAuthProvider;
  purpose: 'auth';
  version: number;
  enabled: boolean;
  client_id: string;
  has_client_secret: boolean;
  source: 'unset' | 'database';
  redirect_uri: string;
}
export interface SocialOAuthWrite {
  expected_version: number;
  enabled: boolean;
  client_id?: string;
  client_secret?: string;
  clear_client_secret?: boolean;
}

export interface ChannelDownloadSettings {
  version: number;
  validate_public_ip: boolean;
}
type ChannelDownloadSettingsWrite = Omit<ChannelDownloadSettings, 'version'> & { expected_version: number };

export interface TimezoneSettings { version: number; timezone: string }
const timezonePath = '/platform/timezone-settings';

export interface DeveloperModeSettings { version: number; enabled: boolean }
const developerModePath = '/platform/developer-mode-settings';

export interface WechatDraftSettings { version: number; egress_ip: string }
export interface MCPNetworkSettings { version: number; private_cidrs: string }
const wechatDraftPath = '/platform/wechat-draft-settings';
const mcpNetworkPath = '/platform/mcp-network-settings';

export interface MarketOnboardingSettings { reset_version: number; reset_at: string | null }
const marketOnboardingPath = '/platform/market-onboarding-settings';

export interface TaskLinkSettings {
  oauth_redirect_uri: string; version: number; origin: string; enabled: boolean }
type TaskLinkSettingsWrite = Omit<TaskLinkSettings, 'version' | 'oauth_redirect_uri'> & { expected_version: number };
const taskLinkPath = '/platform/task-link-settings';

export interface LandingPageSettings {
  version: number;
  enabled: boolean;
  serve_at_root: boolean;
  path_suffix: string;
  html: string;
  public_origin: string;
  url: string;
}
export interface LandingPageSettingsWrite {
  expected_version: number;
  enabled: boolean;
  serve_at_root?: boolean;
  path_suffix: string;
  html: string;
}
const landingPagePath = '/platform/landing-page-settings';
const sitePath = '/platform/site-settings';
const legalPath = '/platform/legal-settings';
const mailPath = '/platform/mail-settings';
const smsPath = '/platform/sms-settings';
const githubPath = '/platform/oauth-apps/github';
const wechatPath = '/platform/oauth-apps/wechat';
const googleAuthPath = '/platform/oauth-apps/google';
const githubAuthPath = '/platform/oauth-apps/github-auth';
const channelDownloadPath = '/platform/channel-download-settings';
const bounded = (signal: AbortSignal) => AbortSignal.any([signal, AbortSignal.timeout(20_000)]);
const update = <T>(path: string, data: unknown, signal: AbortSignal) =>
  platformRequest<T>(path, { method: 'PATCH', body: JSON.stringify(data), signal: bounded(signal) });

export const platformSettings = {
  developerMode: (signal: AbortSignal) => platformRequest<DeveloperModeSettings>(developerModePath, {signal: bounded(signal)}),
  saveDeveloperMode: (data: {expected_version: number; enabled: boolean}, signal: AbortSignal) =>
    update<DeveloperModeSettings>(developerModePath, data, signal),
  timezone: (signal: AbortSignal) => platformRequest<TimezoneSettings>(timezonePath, {signal: bounded(signal)}),
  saveTimezone: (data: {expected_version: number; timezone: string}, signal: AbortSignal) =>
    update<TimezoneSettings>(timezonePath, data, signal),
  marketOnboarding: (signal: AbortSignal) =>
    platformRequest<MarketOnboardingSettings>(marketOnboardingPath, { signal: bounded(signal) }),
  resetMarketOnboarding: (data: { expected_version: number }, signal: AbortSignal) =>
    platformRequest<MarketOnboardingSettings>(marketOnboardingPath + '/reset', { ...post(data), signal: bounded(signal) }),
  mail: (signal: AbortSignal) => platformRequest<MailSettings>(mailPath, { signal: bounded(signal) }),
  saveMail: (data: MailSettingsWrite & { test_receipt?: string }, signal: AbortSignal) => update<MailSettings>(mailPath, data, signal),
  testMail: (data: MailSettingsWrite, signal: AbortSignal) =>
    platformRequest<{ok: true; test_receipt: string}>(mailPath + '/test', { ...post(data), signal: bounded(signal) }),
  sms: (signal: AbortSignal) => platformRequest<SmsSettings>(smsPath, { signal: bounded(signal) }),
  saveSms: (data: SmsSettingsWrite, signal: AbortSignal) => update<SmsSettings>(smsPath, data, signal),
  testSms: (data: SmsSettingsWrite, signal: AbortSignal) =>
    platformRequest<{ok: true; test_receipt: string}>(smsPath + '/test', { ...post(data), signal: bounded(signal) }),
  github: (signal: AbortSignal) => platformRequest<GithubOAuthApp>(githubPath, { signal: bounded(signal) }),
  saveGithub: (data: GithubOAuthWrite, signal: AbortSignal) => update<GithubOAuthApp>(githubPath, data, signal),
  wechat: (signal: AbortSignal) => platformRequest<WechatOAuthApp>(wechatPath, { signal: bounded(signal) }),
  saveWechat: (data: WechatOAuthWrite, signal: AbortSignal) => update<WechatOAuthApp>(wechatPath, data, signal),
  googleAuth: (signal: AbortSignal) => platformRequest<SocialOAuthApp>(googleAuthPath, { signal: bounded(signal) }),
  saveGoogleAuth: (data: SocialOAuthWrite, signal: AbortSignal) => update<SocialOAuthApp>(googleAuthPath, data, signal),
  githubAuth: (signal: AbortSignal) => platformRequest<SocialOAuthApp>(githubAuthPath, { signal: bounded(signal) }),
  saveGithubAuth: (data: SocialOAuthWrite, signal: AbortSignal) => update<SocialOAuthApp>(githubAuthPath, data, signal),
  wechatDrafts: (signal: AbortSignal) => platformRequest<WechatDraftSettings>(wechatDraftPath, { signal: bounded(signal) }),
  mcpNetwork: (signal: AbortSignal) => platformRequest<MCPNetworkSettings>(mcpNetworkPath, { signal: bounded(signal) }),
  saveWechatDrafts: (data: { expected_version: number; egress_ip: string }, signal: AbortSignal) => update<WechatDraftSettings>(wechatDraftPath, data, signal),
  saveMCPNetwork: (data: { expected_version: number; private_cidrs: string }, signal: AbortSignal) => update<MCPNetworkSettings>(mcpNetworkPath, data, signal),
  wechatDraftSetup: (signal: AbortSignal) => platformRequest<{ egress_ip: string }>('/integrations/wechat-drafts/setup', { signal: bounded(signal) }),
  taskLinks: (signal: AbortSignal) => platformRequest<TaskLinkSettings>(taskLinkPath, { signal: bounded(signal) }),
  saveTaskLinks: (data: TaskLinkSettingsWrite, signal: AbortSignal) => update<TaskLinkSettings>(taskLinkPath, data, signal),
  landingPage: (signal: AbortSignal) => platformRequest<LandingPageSettings>(landingPagePath, { signal: bounded(signal) }),
  saveLandingPage: (data: LandingPageSettingsWrite, signal: AbortSignal) => update<LandingPageSettings>(landingPagePath, data, signal),
  site: (signal: AbortSignal) => platformRequest<SiteSettings>(sitePath, { signal: bounded(signal) }),
  saveSite: (data: SiteSettingsWrite, signal: AbortSignal) => update<SiteSettings>(sitePath, data, signal),
  legal: (signal: AbortSignal) => platformRequest<LegalSettings>(legalPath, { signal: bounded(signal) }),
  saveLegal: (data: LegalSettingsWrite, signal: AbortSignal) => update<LegalSettings>(legalPath, data, signal),
  channelDownloads: (signal: AbortSignal) => platformRequest<ChannelDownloadSettings>(channelDownloadPath, { signal: bounded(signal) }),
  saveChannelDownloads: (data: ChannelDownloadSettingsWrite, signal: AbortSignal) =>
    update<ChannelDownloadSettings>(channelDownloadPath, data, signal),
};
