import { t } from '../i18n';
import type { AuthSessionResponse, UserProfile, WorkspaceInfo, SendEmailCodeResponse, SendSmsCodeResponse } from '../types';
import { D2ApiError } from './client';
export function takeLocalFirstRunToken(): string {
  if (typeof location === 'undefined' || !location.hash.startsWith('#local-first-run=')) return '';
  const token = location.hash.slice('#local-first-run='.length);
  history.replaceState(null, '', location.pathname + location.search);
  return /^[0-9a-f]{64}$/.test(token) ? token : '';
}
export function readInvitationToken(): string {
  const url = new URL(location.href);
  let token = url.searchParams.get('invitation_token') || '';
  if (!token && url.pathname.startsWith('/invite/')) {
    const raw = url.pathname.slice(8);
    try { token = decodeURIComponent(raw); } catch { token = raw; }
  }
  if (token) {
    url.searchParams.delete('invitation_token');
    if (url.pathname.startsWith('/invite/')) url.pathname = '/';
    history.replaceState(null, '', url);
  }
  return token;
}
export function validPlatformPassword(value: string): boolean {
  const bytes = new TextEncoder().encode(value).length;
  return bytes >= 8 && bytes <= 72;
}
export const realPlatform = import.meta.env?.VITE_PLATFORM_REAL === true;
export const deviceDemo = realPlatform && import.meta.env?.VITE_DEVICE_DEMO === true;
export async function platformRequest<T>(path: string, init: RequestInit = {}): Promise<T> {
  const headers = new Headers(init.headers);
  if (init.body !== undefined) headers.set('Content-Type', 'application/json');
  if (init.method && !['GET', 'HEAD'].includes(init.method)) headers.set('X-CSRF-Protection', '1');
  const response = await fetch(`/api/v1${path}`, { ...init, signal: init.signal || AbortSignal.timeout(20000), credentials: 'include', headers });
  const payload = response.status === 204 ? null : await response.json().catch(() => null);
  if (payload === null && response.status !== 204 && init.signal?.aborted) init.signal.throwIfAborted();
  if (!response.ok) {
    const requestId = payload?.error?.request_id || response.headers.get('X-Request-ID');
    const header = response.headers.get('Retry-After') || '';
    const retry = /^\d+$/.test(header) ? Number(header) : Math.ceil((Date.parse(header) - Date.now()) / 1000);
    throw new D2ApiError(response.status, payload?.error?.code || `HTTP_${response.status}`, `${payload?.error?.code === 'email_verification_required' ? t('api.platform.emailVerificationRequired') : payload?.error?.message || t('api.client.requestFailed')}${requestId ? t('api.platform.requestIdSuffix', { id: requestId }) : ''}`, Number.isSafeInteger(retry) && retry > 0 ? retry : undefined, requestId);
  }
  if (response.status !== 204 && payload === null) throw new D2ApiError(response.status, 'INVALID_JSON_RESPONSE', t('api.platform.invalidResponseFormat'));
  return payload as T;
}
export type PasswordVerificationReceipt = { challenge_id: string; expires_at: string; resend_after: number };
export type WechatAuthPurpose = 'login' | 'bind';
export interface WechatAuthStartResponse {
  attempt_id: string;
  attempt_secret: string;
  purpose: WechatAuthPurpose;
  qr_url: string;
  authorize_url: string;
  expires_at: string;
  expires_in: number;
}
export interface WechatBindingStatus {
  enabled: boolean;
  bound: boolean;
  nickname?: string;
  avatar_url?: string;
  bound_at?: string;
  can_unbind: boolean;
  has_email: boolean;
  email?: string;
  email_verified: boolean;
  has_password: boolean;
  has_phone: boolean;
  phone_verified: boolean;
}
export type WechatCompleteResponse =
  | { status: 'pending'; expires_at?: string }
  | { status: 'completed'; purpose: 'login'; is_new_user: boolean; session: AuthSessionResponse }
  | { status: 'completed'; purpose: 'bind'; binding: WechatBindingStatus };

export type SocialOAuthProvider = 'google' | 'github';
export type SocialOAuthPurpose = 'login' | 'bind';
export interface SocialOAuthStartResponse {
  attempt_id: string;
  attempt_secret: string;
  provider: SocialOAuthProvider;
  authorize_url: string;
  expires_at: string;
}
export interface SocialOAuthBindingItem {
  provider: SocialOAuthProvider;
  enabled: boolean;
  bound: boolean;
  can_unbind: boolean;
  email?: string;
  email_verified?: boolean;
  login?: string;
  display_name?: string;
  avatar_url?: string;
  bound_at?: string;
}
export interface SocialOAuthBindingsStatus {
  has_email: boolean;
  email?: string;
  email_verified: boolean;
  has_password: boolean;
  has_phone: boolean;
  phone_verified: boolean;
  google: SocialOAuthBindingItem;
  github: SocialOAuthBindingItem;
}
export type SocialOAuthCompleteResponse =
  | { status: 'pending'; provider: SocialOAuthProvider; purpose?: SocialOAuthPurpose }
  | { status: 'completed'; provider: SocialOAuthProvider; purpose: 'login'; is_new_user: boolean; session: AuthSessionResponse }
  | { status: 'completed'; provider: SocialOAuthProvider; purpose: 'bind'; binding: SocialOAuthBindingItem };

export interface PendingSocialOAuthAttempt {
  provider: SocialOAuthProvider;
  purpose: SocialOAuthPurpose;
  attemptId: string;
  attemptSecret: string;
  returnHash?: string;
  agreementsAccepted?: boolean;
}

const SOCIAL_OAUTH_PENDING_KEY = 'kiko:social-oauth-pending-attempt';
export function savePendingSocialOAuthAttempt(attempt: PendingSocialOAuthAttempt) {
  if (typeof sessionStorage === 'undefined') return;
  try {
    sessionStorage.setItem(SOCIAL_OAUTH_PENDING_KEY, JSON.stringify({ ...attempt, savedAt: Date.now() }));
  } catch { /* ignore storage restrictions */ }
}
export function readPendingSocialOAuthAttempt(provider: SocialOAuthProvider, attemptId: string): PendingSocialOAuthAttempt | null {
  if (typeof sessionStorage === 'undefined' || !attemptId) return null;
  try {
    const raw = sessionStorage.getItem(SOCIAL_OAUTH_PENDING_KEY);
    if (!raw) return null;
    const parsed = JSON.parse(raw) as Partial<PendingSocialOAuthAttempt> & { savedAt?: number };
    if (parsed.provider !== provider || parsed.attemptId !== attemptId || !parsed.attemptSecret) return null;
    if (parsed.savedAt && Date.now() - parsed.savedAt > 15 * 60 * 1000) return null;
    return {
      provider: parsed.provider,
      purpose: parsed.purpose === 'bind' ? 'bind' : 'login',
      attemptId: parsed.attemptId,
      attemptSecret: parsed.attemptSecret,
      ...(parsed.returnHash ? { returnHash: parsed.returnHash } : {}),
      ...(parsed.agreementsAccepted === true ? { agreementsAccepted: true } : {}),
    };
  } catch {
    return null;
  }
}
export function clearPendingSocialOAuthAttempt() {
  if (typeof sessionStorage === 'undefined') return;
  try {
    sessionStorage.removeItem(SOCIAL_OAUTH_PENDING_KEY);
  } catch { /* ignore */ }
}

const WECHAT_PENDING_KEY = 'kiko:wechat-pending-attempt';
export function savePendingWechatAttempt(attemptId: string, attemptSecret: string) {
  if (typeof sessionStorage === 'undefined') return;
  try {
    sessionStorage.setItem(WECHAT_PENDING_KEY, JSON.stringify({ attemptId, attemptSecret, savedAt: Date.now() }));
  } catch { /* ignore storage restrictions */ }
}
export function readPendingWechatAttempt(attemptId: string): string {
  if (typeof sessionStorage === 'undefined' || !attemptId) return '';
  try {
    const raw = sessionStorage.getItem(WECHAT_PENDING_KEY);
    if (!raw) return '';
    const parsed = JSON.parse(raw) as { attemptId?: string; attemptSecret?: string; savedAt?: number };
    if (parsed.attemptId !== attemptId || !parsed.attemptSecret) return '';
    if (parsed.savedAt && Date.now() - parsed.savedAt > 15 * 60 * 1000) return '';
    return parsed.attemptSecret;
  } catch {
    return '';
  }
}
export function clearPendingWechatAttempt() {
  if (typeof sessionStorage === 'undefined') return;
  try {
    sessionStorage.removeItem(WECHAT_PENDING_KEY);
  } catch { /* ignore */ }
}

type SessionWire = {
  user: {
    id: string;
    email: string;
    phone?: string;
    name: string;
    email_verified?: boolean;
    phone_verified?: boolean;
    has_password?: boolean;
    wechat_bound?: boolean;
    wechat_nickname?: string;
    wechat_avatar_url?: string;
    wechat_bound_at?: string;
    google_bound?: boolean;
    google_email?: string;
    github_bound?: boolean;
    github_login?: string;
    is_platform_admin?: boolean;
  };
  workspaces?: WorkspaceWire[];
};
export type WorkspaceWire = { id: string; name: string; description?: string; role: string; version: number };
export function workspaceFromWire(w: WorkspaceWire): WorkspaceInfo { return { ...w, desc: w.description || '' }; }
function userFromWire(user: SessionWire['user']): UserProfile {
  const authProvider = user.email
    ? 'email'
    : user.phone
      ? 'phone'
      : user.wechat_bound
        ? 'wechat'
        : user.google_bound
          ? 'google'
          : user.github_bound
            ? 'github'
            : 'email';
  return {
    ...user,
    isPlatformAdmin: user.is_platform_admin === true,
    role: '',
    avatarText: user.name.slice(0, 2),
    authProvider,
    emailVerified: user.email_verified === true,
    phoneVerified: user.phone_verified === true,
    hasPassword: user.has_password === true,
    wechatBound: user.wechat_bound === true,
    wechatNickname: user.wechat_nickname || undefined,
    wechatAvatarUrl: user.wechat_avatar_url || undefined,
    wechatBoundAt: user.wechat_bound_at || undefined,
    googleBound: user.google_bound === true,
    googleEmail: user.google_email || undefined,
    githubBound: user.github_bound === true,
    githubLogin: user.github_login || undefined,
  };
}
function sessionFromWire(s: SessionWire): AuthSessionResponse { return { user: userFromWire(s.user), workspaces: (s.workspaces || []).map(workspaceFromWire) }; }
const challenges = new Map<string, string>();
const smsChallenges = new Map<string, string>();
const key = (email: string, purpose: string) => `${purpose}:${email.trim().toLowerCase()}`;
const smsKey = (phone: string) => {
  const cleaned = phone.trim().replace(/[\s-]+/g, '').replace(/^\+86/, '');
  return cleaned.length === 13 && cleaned.startsWith('86') ? cleaned.slice(2) : cleaned;
};
export const post = (body: unknown): RequestInit => ({ method: 'POST', body: JSON.stringify(body) });
export type AuthConfig = {
  password_registration_enabled: boolean;
  email_code_enabled: boolean;
  sms_code_enabled?: boolean;
  wechat_login_enabled?: boolean;
  google_login_enabled?: boolean;
  github_login_enabled?: boolean;
  registration_verification_required: boolean;
  initial_admin_setup?: boolean;
};
export const platformAuth = {
  redeemLocalFirstRun: (token: string) => platformRequest<void>('/auth/local-first-run', post({ token })),
  getConfig: () => platformRequest<AuthConfig>('/auth/options'),
  getMe: async () => userFromWire((await platformRequest<SessionWire>('/me')).user),
  getWorkspaces: async () => {
    const all: WorkspaceWire[] = [];
    for (let page = 1; ; page++) {
      const result = await platformRequest<{items: WorkspaceWire[]; total: number}>(`/workspaces?page=${page}&page_size=100`);
      all.push(...result.items);
      if (result.items.length < 100 || all.length >= result.total) break;
    }
    return all.map(workspaceFromWire);
  },
  loginWithEmail: async (p: { email: string; password: string; code?: string; challenge_id?: string }, signal?: AbortSignal) => {
    const result = await platformRequest<SessionWire | PasswordVerificationReceipt>('/auth/sessions', { ...post({ ...p, method: 'password' }), signal: signal ?? null });
    if ('challenge_id' in result) return { verification: result } as const;
    return { session: sessionFromWire(result) } as const;
  },
  loginWithEmailCode: async (p: { email: string; code: string }) => sessionFromWire(await platformRequest<SessionWire>('/auth/sessions', post({ ...p, method: 'code', challenge_id: challenges.get(key(p.email, 'login')) }))),
  sendEmailCode: async (p: { email: string; purpose: 'login' | 'register' | 'reset_password' }): Promise<SendEmailCodeResponse> => {
    const result = await platformRequest<{ challenge_id: string; expires_at: string; resend_after: number }>('/auth/email-codes', post(p));
    challenges.set(key(p.email, p.purpose), result.challenge_id);
    return { sent: true, ...p, expiresInSeconds: Math.max(0, Math.floor((Date.parse(result.expires_at) - Date.now()) / 1000)), resendAfterSeconds: result.resend_after };
  },
  sendSmsCode: async (p: { phone: string }): Promise<SendSmsCodeResponse> => {
    const result = await platformRequest<{ challenge_id: string; expires_at: string; resend_after: number }>('/auth/sms-codes', post({ phone: p.phone, purpose: 'auth' }));
    smsChallenges.set(smsKey(p.phone), result.challenge_id);
    return { sent: true, phone: p.phone, expiresInSeconds: Math.max(0, Math.floor((Date.parse(result.expires_at) - Date.now()) / 1000)), resendAfterSeconds: result.resend_after };
  },
  authenticateWithSms: async (p: { phone: string; code: string; referral_code?: string; agreements_accepted?: boolean }) => {
    const result = await platformRequest<SessionWire & { created: boolean }>('/auth/sms-sessions', post({
      phone: p.phone,
      code: p.code,
      challenge_id: smsChallenges.get(smsKey(p.phone)),
      ...(p.referral_code ? { referral_code: p.referral_code } : {}),
      ...(p.agreements_accepted === true ? { agreements_accepted: true } : {}),
    }));
    return { session: sessionFromWire(result), created: result.created === true };
  },
  startWechatAuth: (p: { purpose: WechatAuthPurpose; referral_code?: string }, signal?: AbortSignal) =>
    platformRequest<WechatAuthStartResponse>('/auth/wechat/start', {
      ...post({
        purpose: p.purpose,
        ...(p.referral_code ? { referral_code: p.referral_code } : {}),
      }),
      signal: signal ?? null,
    }),
  completeWechatAuth: async (
    p: { attempt_id: string; attempt_secret: string; agreements_accepted?: boolean },
    signal?: AbortSignal,
  ): Promise<WechatCompleteResponse> => {
    const raw = await platformRequest<
      | { status: 'pending'; expires_at?: string }
      | ({ status: 'completed'; purpose: 'login'; is_new_user?: boolean } & SessionWire)
      | { status: 'completed'; purpose: 'bind'; binding: WechatBindingStatus }
    >('/auth/wechat/complete', {
      ...post({
        attempt_id: p.attempt_id,
        attempt_secret: p.attempt_secret,
        ...(p.agreements_accepted === true ? { agreements_accepted: true } : {}),
      }),
      signal: signal ?? null,
    });
    if (raw.status === 'pending') {
      return raw.expires_at ? { status: 'pending', expires_at: raw.expires_at } : { status: 'pending' };
    }
    if (raw.purpose === 'bind') {
      return { status: 'completed', purpose: 'bind', binding: raw.binding };
    }
    return {
      status: 'completed',
      purpose: 'login',
      is_new_user: raw.is_new_user === true,
      session: sessionFromWire(raw),
    };
  },
  getMyWechatBinding: (signal?: AbortSignal) =>
    platformRequest<WechatBindingStatus>('/me/wechat', { signal: signal ?? null }),
  unbindMyWechat: () =>
    platformRequest<void>('/me/wechat', { method: 'DELETE' }),
  startSocialOAuth: (
    provider: SocialOAuthProvider,
    p: { purpose: SocialOAuthPurpose; referral_code?: string },
    signal?: AbortSignal,
  ) =>
    platformRequest<SocialOAuthStartResponse>(`/auth/oauth/${provider}/start`, {
      ...post({
        purpose: p.purpose,
        ...(p.referral_code ? { referral_code: p.referral_code } : {}),
      }),
      signal: signal ?? null,
    }),
  completeSocialOAuth: async (
    provider: SocialOAuthProvider,
    p: { attempt_id: string; attempt_secret: string; agreements_accepted?: boolean },
    signal?: AbortSignal,
  ): Promise<SocialOAuthCompleteResponse> => {
    const raw = await platformRequest<
      | { status: 'pending'; provider: SocialOAuthProvider; purpose?: SocialOAuthPurpose }
      | ({ status: 'completed'; provider: SocialOAuthProvider; purpose?: 'login'; is_new_user?: boolean } & SessionWire)
      | { status: 'completed'; provider: SocialOAuthProvider; purpose: 'bind'; binding: SocialOAuthBindingItem }
    >(`/auth/oauth/${provider}/complete`, {
      ...post({
        attempt_id: p.attempt_id,
        attempt_secret: p.attempt_secret,
        ...(p.agreements_accepted === true ? { agreements_accepted: true } : {}),
      }),
      signal: signal ?? null,
    });
    if (raw.status === 'pending') {
      return raw;
    }
    if (raw.purpose === 'bind' && 'binding' in raw) {
      return { status: 'completed', provider: raw.provider, purpose: 'bind', binding: raw.binding };
    }
    const loginPayload = raw as { status: 'completed'; provider: SocialOAuthProvider; is_new_user?: boolean } & SessionWire;
    return {
      status: 'completed',
      provider: loginPayload.provider,
      purpose: 'login',
      is_new_user: loginPayload.is_new_user === true,
      session: sessionFromWire(loginPayload),
    };
  },
  getMySocialBindings: (signal?: AbortSignal) =>
    platformRequest<SocialOAuthBindingsStatus>('/me/oauth-identities', { signal: signal ?? null }),
  unbindMySocial: (provider: SocialOAuthProvider) =>
    platformRequest<void>(`/me/oauth-identities/${provider}`, { method: 'DELETE' }),
  requestBindEmailCode: async (email: string) => {
    const result = await platformRequest<{ challenge_id: string; expires_at: string; resend_after: number }>('/me/email-codes', post({ email }));
    challenges.set(key(email, 'bind_email'), result.challenge_id);
    return {
      sent: true,
      email,
      expiresInSeconds: Math.max(0, Math.floor((Date.parse(result.expires_at) - Date.now()) / 1000)),
      resendAfterSeconds: result.resend_after,
    };
  },
  bindMyEmail: async (p: { email: string; password: string; code?: string }) => {
    const cid = p.code ? challenges.get(key(p.email, 'bind_email')) : undefined;
    const result = await platformRequest<SessionWire>('/me/email', post({
      email: p.email,
      password: p.password,
      ...(p.code ? { code: p.code, ...(cid ? { challenge_id: cid } : {}) } : {}),
    }));
    return userFromWire(result.user);
  },
  updateMyPassword: async (
    p: { current_password?: string; new_password: string },
    signal?: AbortSignal,
  ) => {
    const result = await platformRequest<SessionWire>('/me/password', {
      method: 'PUT',
      body: JSON.stringify({
        ...(p.current_password !== undefined && p.current_password !== '' ? { current_password: p.current_password } : {}),
        new_password: p.new_password,
      }),
      signal: signal ?? null,
    });
    return userFromWire(result.user);
  },
  registerWithEmail: async (p: { email: string; name: string; code: string; password: string; method?: 'password' | 'code'; referral_code?: string; agreements_accepted?: boolean }) => {
    const { agreements_accepted, ...rest } = p;
    const acceptedPatch = agreements_accepted === true ? { agreements_accepted: true } : {};
    return sessionFromWire(await platformRequest<SessionWire>('/auth/registrations', post(rest.method === 'password' ? { email: rest.email, name: rest.name, password: rest.password, method: 'password', referral_code: rest.referral_code, ...acceptedPatch } : { ...rest, method: 'code', challenge_id: challenges.get(key(rest.email, 'register')), ...acceptedPatch })));
  },
  resetPassword: async (p: { email: string; code: string; newPassword: string }) => { await platformRequest('/auth/password-reset', post({ email: p.email, code: p.code, new_password: p.newPassword, challenge_id: challenges.get(key(p.email, 'reset_password')) })); return { ok: true, email: p.email }; },
  logout: async () => { await platformRequest('/auth/session', { method: 'DELETE' }); return { ok: true }; }
};
