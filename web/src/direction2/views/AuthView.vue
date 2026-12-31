<script setup lang="ts">
import { ref, reactive, computed, nextTick, onMounted, onUnmounted, watch } from 'vue';
import {
  NTabs, NTabPane, NForm, NFormItem, NInput, NButton, NAlert, NModal, NDivider, NCheckbox,
  useMessage, type FormInst, type FormItemInst, type FormRules
} from 'naive-ui';
import { authApi } from '../api';
import {
  realPlatform,
  validPlatformPassword,
  platformAuth,
  readPendingWechatAttempt,
  clearPendingWechatAttempt,
  savePendingSocialOAuthAttempt,
  readPendingSocialOAuthAttempt,
  clearPendingSocialOAuthAttempt,
  type AuthConfig,
  type PasswordVerificationReceipt,
  type SocialOAuthProvider,
} from '../api/platform';
import { D2ApiError, setAuthToken } from '../api/client';
import type { AuthSessionResponse } from '../types';
import LanguageSwitcher from '../components/LanguageSwitcher.vue';
import SiteContactModal from '../components/SiteContactModal.vue';
import LegalDocumentModal from '../components/LegalDocumentModal.vue';
import WechatQrPanel from '../components/WechatQrPanel.vue';
import {
  ICP_FILING_URL,
  footerLegalDocuments,
  hasSiteCompanyInfo,
  hasSiteContactInfo,
  hasSiteFilingInfo,
  isSafeSiteLink,
  loadSiteInfo,
  publicSecurityFilingUrl,
  registerConsentDocuments,
  siteInfo,
} from '../api/site';
import { legalDocumentPath, localizedLegalTitle } from '../api/legal';
import { storePasswordCredential } from '../utils/password-credential';
import { useI18n } from '../i18n';

const { t, locale, isZh, listSeparator, docsUrl, blogUrl } = useI18n();

const props = defineProps<{
  initialTab?: 'login' | 'register' | undefined;
  initialMethod?: 'password' | 'forgot';
  initialEmail?: string;
  preferCodeRegistration?: boolean;
  referralCode?: string;
  modal?: boolean;
  theme?: 'light' | 'dark';
  busy?: boolean;
}>();

const emit = defineEmits<{
  (e: 'authenticated', session: AuthSessionResponse, entry?: 'registration'): void;
  (e: 'session-invalidated'): void;
  (e: 'close'): void;
}>();

const message = useMessage();
const isDevMode = import.meta.env.DEV && !realPlatform;

const activeTab = ref<'login' | 'register' | 'wechat'>(props.initialTab === 'register' ? 'register' : 'login');
let userChangedTab = false;
let userChangedLoginMethod = false;
let userChangedRegisterMethod = false;
const loginMethod = ref<'sms' | 'password' | 'code' | 'forgot'>(props.initialMethod || 'password');
const registerMethod = ref<'sms' | 'email'>('email');

const authConfig = ref<AuthConfig | null>(null);
const configLoading = ref(realPlatform);
const smsEnabled = computed(() => realPlatform && authConfig.value?.sms_code_enabled === true);
const wechatEnabled = computed(() => realPlatform && authConfig.value?.wechat_login_enabled === true);
const googleOAuthEnabled = computed(() => {
  if (!realPlatform) return true;
  const cfg = authConfig.value as (AuthConfig & { google_oauth_enabled?: boolean; google_login_enabled?: boolean }) | null;
  return cfg?.google_oauth_enabled === true || cfg?.google_login_enabled === true;
});
const githubOAuthEnabled = computed(() => realPlatform && authConfig.value?.github_login_enabled === true);
const showWechatOAuth = computed(() => wechatEnabled.value && activeTab.value !== 'wechat');
const hasVisibleOAuthOption = computed(() => showWechatOAuth.value || googleOAuthEnabled.value || githubOAuthEnabled.value);
const registrationNeedsCode = computed(() => !realPlatform || (authConfig.value?.registration_verification_required === true || (props.preferCodeRegistration === true && authConfig.value?.email_code_enabled === true)));
const emailRegistrationAvailable = computed(() => !realPlatform || (registrationNeedsCode.value ? authConfig.value?.email_code_enabled === true : authConfig.value?.password_registration_enabled === true));
const registrationAvailable = computed(() => emailRegistrationAvailable.value || smsEnabled.value || wechatEnabled.value || googleOAuthEnabled.value || githubOAuthEnabled.value);
const initialAdminSetup = computed(() => realPlatform && authConfig.value?.initial_admin_setup === true);
const codeEnabled = computed(() => !realPlatform || authConfig.value?.email_code_enabled === true);
const wechatAgreementsAccepted = ref(false);
const isProcessingWechatCallback = ref(false);
const pendingWechatFallbackAttempt = ref<{ attemptId: string; attemptSecret: string } | null>(null);
const pendingSocialOAuthAttempt = ref<{ provider: SocialOAuthProvider; attemptId: string; attemptSecret: string } | null>(null);
const socialOAuthAgreementsAccepted = ref(false);
async function loadAuthConfig() {
  if (!realPlatform) return;
  configLoading.value = true;
  try {
    authConfig.value = await platformAuth.getConfig();
    if (authConfig.value.sms_code_enabled === true) {
      if (!props.initialMethod && !props.initialEmail && !props.preferCodeRegistration && !userChangedLoginMethod) {
        loginMethod.value = 'sms';
      }
      if ((!props.preferCodeRegistration && !props.initialEmail && !userChangedRegisterMethod) || !emailRegistrationAvailable.value) {
        registerMethod.value = 'sms';
      }
    }
    if (authConfig.value.initial_admin_setup === true && !props.initialTab && !props.initialMethod && !userChangedTab && registrationAvailable.value) {
      activeTab.value = (emailRegistrationAvailable.value || smsEnabled.value) ? 'register' : (wechatEnabled.value ? 'wechat' : 'login');
    }
    if (loginMethod.value === 'forgot' && !authConfig.value.email_code_enabled) {
      loginMethod.value = authConfig.value.sms_code_enabled === true ? 'sms' : 'password'; authError.value = t('shell.auth.error.emailCodeDisabled');
    }
  }
  catch (e) { authError.value = e instanceof Error ? e.message : t('shell.auth.error.configLoadFailed'); }
  finally { configLoading.value = false; }
}
const authError = ref('');
const authSuccess = ref('');
const isSubmitting = ref(false);
const isBusy = computed(() => isSubmitting.value || props.busy === true);
const isStartingGoogleOAuth = ref(false);
const isStartingGithubOAuth = ref(false);
const isProcessingOAuthCallback = ref(false);

// Login forms
const loginPasswordFormRef = ref<FormInst | null>(null);
const loginPasswordModel = reactive({
  email: props.initialEmail || '',
  password: ''
});

let passwordLoginAbort: AbortController | undefined;
const passwordVerification = ref<PasswordVerificationReceipt | null>(null);
const passwordVerificationCode = ref('');
const passwordVerificationCountdown = ref(0);
function clearPasswordVerification() {
  passwordVerification.value = null;
  passwordVerificationCode.value = '';
  passwordVerificationCountdown.value = 0;
}
const loginCodeFormRef = ref<FormInst | null>(null);
const loginCodeModel = reactive({
  email: '',
  code: ''
});

// SMS login / auto-register form
const smsFormRef = ref<FormInst | null>(null);
const smsRegisterFormRef = ref<FormInst | null>(null);
const smsModel = reactive({
  phone: '',
  code: '',
  agreementsAccepted: false,
});

// Forgot / Reset Password form
const forgotFormRef = ref<FormInst | null>(null);
const forgotModel = reactive({
  email: props.initialEmail || '',
  code: '',
  newPassword: '',
  confirmPassword: ''
});

// Register form
const registerFormRef = ref<FormInst | null>(null);
const registerCodeField = ref<FormItemInst | null>(null);
const registerModel = reactive({
  name: '',
  email: '',
  code: '',
  password: '',
  agreementsAccepted: false,
});

// Verification code countdown, resend tracking & local debug hint
const sendingPurpose = ref<'register' | 'login' | 'reset_password' | 'sms' | null>(null);
// The server throttles each purpose and normalized recipient separately.
const cooldowns = reactive(new Map<string, number>());
const sentTo = reactive(new Set<string>());
let disposed = false;
let sendErrorKey: string | undefined;
watch(authError, () => { sendErrorKey = undefined; }, { flush: 'sync' });
function trackCode(model: { code: string }, recipient: () => string) {
  const key = computed(recipient);
  const debugCode = ref('');
  watch(key, (_, previous) => {
    model.code = '';
    debugCode.value = '';
    if (sendErrorKey === previous) authError.value = '';
  }, { flush: 'sync' });
  return reactive({
    key, debugCode,
    showError(err: unknown) {
      authError.value = err instanceof Error ? err.message : t('shell.auth.error.sendCodeFailed');
      sendErrorKey = key.value;
    },
    countdown: computed(() => cooldowns.get(key.value) ?? 0),
    hasSent: computed(() => sentTo.has(key.value)),
  });
}
const emailCodes = {
  register: trackCode(registerModel, () => 'register:' + registerModel.email.trim().toLowerCase()),
  login: trackCode(loginCodeModel, () => 'login:' + loginCodeModel.email.trim().toLowerCase()),
  reset_password: trackCode(forgotModel, () => 'reset_password:' + forgotModel.email.trim().toLowerCase()),
};
const smsCode = trackCode(smsModel, () => 'sms:' + phoneDigits(smsModel.phone));
let countdownTimer: ReturnType<typeof setInterval> | null = null;

// Google OAuth interactive account picker (when local mock server returns isMock: true)
const showMockGoogleModal = ref(false);
const isConfirmingMockGoogle = ref(false);
const showSiteContactModal = ref(false);
const legalModalOpen = ref(false);
const legalModalSlug = ref('');
function openLegalModal(slug: string) {
  legalModalSlug.value = slug;
  legalModalOpen.value = true;
}
const pendingGoogleState = ref('');
const pendingGoogleRedirectUri = ref('');
const mockGoogleFormRef = ref<FormInst | null>(null);
const mockGoogleModel = reactive({
  email: '',
  name: ''
});

const EMAIL_REGEX = /^[^\s@]+@[^\s@]+\.[^\s@]+$/;

function isValidEmail(val: string): boolean {
  return val.trim().length <= 254 && EMAIL_REGEX.test(val.trim());
}

function phoneDigits(raw: string): string {
  let digits = raw.trim().replace(/[\s-]+/g, '');
  if (digits.startsWith('+86')) digits = digits.slice(3);
  else if (digits.length === 13 && digits.startsWith('86')) digits = digits.slice(2);
  return digits;
}
function isValidChinaPhone(raw: string): boolean {
  return /^1[3-9]\d{9}$/.test(phoneDigits(raw));
}

function startCountdown(key: string, seconds: number, markSent = true) {
  if (disposed) return;
  if (key === 'verify_login') {
    passwordVerificationCountdown.value = seconds;
  } else {
    if (seconds > 0) cooldowns.set(key, seconds);
    if (markSent) sentTo.add(key);
  }
  if (!countdownTimer) {
    countdownTimer = setInterval(() => {
      for (const [recipient, remaining] of cooldowns) {
        if (remaining <= 1) cooldowns.delete(recipient);
        else cooldowns.set(recipient, remaining - 1);
      }
      if (passwordVerificationCountdown.value > 0) passwordVerificationCountdown.value -= 1;
      if (!cooldowns.size && passwordVerificationCountdown.value <= 0 && countdownTimer) {
        clearInterval(countdownTimer);
        countdownTimer = null;
      }
    }, 1000);
  }
}

function codeRetryDelay(err: unknown): number {
  if (!(err instanceof D2ApiError)) return 1; // No response: the server will check the previous send on retry.
  if (['resend_too_soon', 'email_delivery_failed', 'sms_delivery_failed'].includes(err.code)) return err.retryAfterSeconds ?? 1;
  return err.code === 'INVALID_JSON_RESPONSE' || err.status >= 500 ? 1 : 0;
}

function sendButtonLabel(countdown: number, hasSent: boolean): string {
  if (countdown > 0) return t('shell.auth.code.resendIn', { seconds: countdown });
  return hasSent ? t('shell.auth.code.resend') : t('shell.auth.code.send');
}

const loginPasswordRules = computed<FormRules>(() => ({
  email: [
    { required: true, message: t('shell.auth.validation.emailRequired'), trigger: ['blur', 'input'] },
    {
      validator: (_rule, val: string) => isValidEmail(val || ''),
      message: t('shell.auth.validation.emailInvalid'),
      trigger: 'blur'
    }
  ],
  password: [
    { required: true, message: t('shell.auth.validation.passwordRequired'), trigger: ['blur', 'input'] }
  ]
}));

const loginCodeRules = computed<FormRules>(() => ({
  email: [
    { required: true, message: t('shell.auth.validation.emailRequired'), trigger: ['blur', 'input'] },
    {
      validator: (_rule, val: string) => isValidEmail(val || ''),
      message: t('shell.auth.validation.emailInvalid'),
      trigger: 'blur'
    }
  ],
  code: [
    { required: true, message: t('shell.auth.validation.codeRequired'), trigger: ['blur', 'input'] },
    {
      validator: (_rule, val: string) => /^\d{6}$/.test((val || '').trim()),
      message: t('shell.auth.validation.codeDigits'),
      trigger: 'blur'
    }
  ]
}));

const smsRules = computed<FormRules>(() => ({
  phone: [
    { required: true, message: t('shell.auth.validation.phoneRequired'), trigger: ['blur', 'input'] },
    {
      validator: (_rule, val: string) => isValidChinaPhone(val || ''),
      message: t('shell.auth.validation.phoneInvalid'),
      trigger: 'blur'
    }
  ],
  code: [
    { required: true, message: t('shell.auth.validation.smsCodeRequired'), trigger: ['blur', 'input'] },
    {
      validator: (_rule, val: string) => /^\d{6}$/.test((val || '').trim()),
      message: t('shell.auth.validation.codeDigits'),
      trigger: 'blur'
    }
  ]
}));

const forgotRules = computed<FormRules>(() => ({
  email: [
    { required: true, message: t('shell.auth.validation.registeredEmailRequired'), trigger: ['blur', 'input'] },
    {
      validator: (_rule, val: string) => isValidEmail(val || ''),
      message: t('shell.auth.validation.emailInvalid'),
      trigger: 'blur'
    }
  ],
  code: [
    { required: true, message: t('shell.auth.validation.codeRequired'), trigger: ['blur', 'input'] },
    {
      validator: (_rule, val: string) => /^\d{6}$/.test((val || '').trim()),
      message: t('shell.auth.validation.codeSixDigits'),
      trigger: 'blur'
    }
  ],
  newPassword: [
    { required: true, message: t('shell.auth.validation.newPasswordRequired'), trigger: ['blur', 'input'] },
    {
      validator: (_rule, val: string) => realPlatform ? validPlatformPassword(val || '') : (val || '').length >= 8,
      message: realPlatform ? t('shell.auth.validation.passwordBytes') : t('shell.auth.validation.newPasswordMin'),
      trigger: ['blur', 'input']
    }
  ],
  confirmPassword: [
    { required: true, message: t('shell.auth.validation.confirmPasswordRequired'), trigger: ['blur', 'input'] },
    {
      validator: (_rule, val: string) => val === forgotModel.newPassword,
      message: t('shell.auth.validation.passwordMismatch'),
      trigger: ['blur', 'input']
    }
  ]
}));

const registerRules = computed<FormRules>(() => ({
  name: [
    { required: true, message: t('shell.auth.validation.nameRequired'), trigger: ['blur', 'input'] },
    {
      validator: (_rule, val: string) => {
        const len = (val || '').trim().length;
        return len >= 1 && len <= 40;
      },
      message: t('shell.auth.validation.nameLength'),
      trigger: 'blur'
    }
  ],
  email: [
    { required: true, message: t('shell.auth.validation.emailRequired'), trigger: ['blur', 'input'] },
    {
      validator: (_rule, val: string) => isValidEmail(val || ''),
      message: t('shell.auth.validation.emailInvalid'),
      trigger: 'blur'
    }
  ],
  code: [
    { required: true, whitespace: true, message: t('shell.auth.validation.registerCodeRequired'), trigger: 'submit' },
    {
      validator: (_rule, val: string) => !val?.trim() || /^\d{6}$/.test(val.trim()),
      message: t('shell.auth.validation.codeSixDigits'),
      trigger: 'submit'
    }
  ],
  password: [
    { required: true, message: t('shell.auth.validation.setPasswordRequired'), trigger: ['blur', 'input'] },
    {
      validator: (_rule, val: string) => !val || (realPlatform ? validPlatformPassword(val) : val.length >= 8),
      message: realPlatform ? t('shell.auth.validation.passwordBytes') : t('shell.auth.validation.passwordMin'),
      trigger: ['blur', 'input']
    }
  ]
}));

const mockGoogleRules = computed<FormRules>(() => ({
  email: [
    { required: true, message: t('shell.auth.validation.googleEmailRequired'), trigger: ['blur', 'input'] },
    {
      validator: (_rule, val: string) => isValidEmail(val || ''),
      message: t('shell.auth.validation.emailInvalid'),
      trigger: 'blur'
    }
  ],
  name: [
    { required: true, message: t('shell.auth.validation.displayNameRequired'), trigger: ['blur', 'input'] }
  ]
}));

function handleTabChange(val: string | number) {
  if (isBusy.value) return;
  userChangedTab = true;
  clearPasswordVerification();
  if (val === 'wechat' && wechatEnabled.value) {
    activeTab.value = 'wechat';
  } else {
    activeTab.value = val === 'register' ? 'register' : 'login';
  }
  authError.value = '';
  authSuccess.value = '';
}

function switchToWechat() {
  if (isBusy.value || !wechatEnabled.value) return;
  userChangedTab = true;
  clearPasswordVerification();
  activeTab.value = 'wechat';
  authError.value = '';
  authSuccess.value = '';
}

function handleWechatAuthenticated(session: AuthSessionResponse, isNewUser: boolean) {
  clearPendingWechatAttempt();
  pendingWechatFallbackAttempt.value = null;
  if (isNewUser) {
    message.success(session.user.isPlatformAdmin ? t('shell.auth.success.wechatRegisteredAdmin') : t('shell.auth.success.wechatRegistered'));
    completeSession(session, 'registration');
  } else {
    message.success(t('shell.auth.success.wechatSignedIn', { name: session.user.name }));
    completeSession(session);
  }
}

function handleWechatAgreementsRequired() {
  void loadSiteInfo(true);
  authError.value = t('shell.auth.validation.agreementsRequired');
}

function cleanWechatParamsFromUrl() {
  if (typeof window === 'undefined') return;
  const url = new URL(window.location.href);
  let changed = false;
  for (const paramKey of ['wechat_attempt', 'wechat_ok', 'wechat_error']) {
    if (url.searchParams.has(paramKey)) {
      url.searchParams.delete(paramKey);
      changed = true;
    }
  }
  if (changed) {
    window.history.replaceState(null, '', `${url.pathname}${url.search}${url.hash}`);
  }
}

async function completePendingWechatFallback(agreementsAccepted = false) {
  const pending = pendingWechatFallbackAttempt.value;
  if (!pending) return;
  isProcessingWechatCallback.value = true;
  authError.value = '';
  try {
    const res = await platformAuth.completeWechatAuth({
      attempt_id: pending.attemptId,
      attempt_secret: pending.attemptSecret,
      ...(agreementsAccepted ? { agreements_accepted: true } : {}),
    });
    if (res.status === 'completed' && res.purpose === 'login') {
      handleWechatAuthenticated(res.session, res.is_new_user);
    } else {
      pendingWechatFallbackAttempt.value = null;
      clearPendingWechatAttempt();
      authError.value = t('shell.auth.wechat.errorSessionMissing');
    }
  } catch (err) {
    if (err instanceof D2ApiError && err.code === 'agreements_acceptance_required') {
      void loadSiteInfo(true);
      authError.value = t('shell.auth.validation.agreementsRequired');
      activeTab.value = 'wechat';
      return;
    }
    pendingWechatFallbackAttempt.value = null;
    clearPendingWechatAttempt();
    authError.value = err instanceof Error ? err.message : t('shell.auth.wechat.errorCompleteFailed');
  } finally {
    isProcessingWechatCallback.value = false;
  }
}

async function checkAndConsumeWechatCallbackOnMount() {
  if (!realPlatform || typeof window === 'undefined') return;
  const params = new URLSearchParams(window.location.search);
  const attemptId = params.get('wechat_attempt') || '';
  const wechatError = params.get('wechat_error') || '';
  if (!attemptId && !wechatError) return;
  cleanWechatParamsFromUrl();
  if (wechatError) {
    clearPendingWechatAttempt();
    authError.value = t('shell.auth.wechat.errorCancelled');
    return;
  }
  const secret = readPendingWechatAttempt(attemptId);
  if (!secret) {
    authError.value = t('shell.auth.wechat.errorSessionMissing');
    return;
  }
  pendingWechatFallbackAttempt.value = { attemptId, attemptSecret: secret };
  await completePendingWechatFallback(false);
}

function switchLoginMethod(method: 'sms' | 'password' | 'code' | 'forgot') {
  if (isBusy.value) return;
  if (method === 'sms' && !smsEnabled.value) return;
  if ((method === 'code' || method === 'forgot') && !codeEnabled.value) return;
  userChangedLoginMethod = true;
  clearPasswordVerification();
  if (method === 'forgot' && !forgotModel.email.trim() && loginPasswordModel.email.trim()) {
    forgotModel.email = loginPasswordModel.email.trim();
  } else if (method === 'code' && !loginCodeModel.email.trim() && loginPasswordModel.email.trim()) {
    loginCodeModel.email = loginPasswordModel.email.trim();
  }
  loginMethod.value = method;
  authError.value = '';
  if (method !== 'password') {
    authSuccess.value = '';
  }
}

function switchRegisterMethod(method: 'sms' | 'email') {
  if (isBusy.value) return;
  if (method === 'sms' && !smsEnabled.value) return;
  if (method === 'email' && !emailRegistrationAvailable.value) return;
  userChangedRegisterMethod = true;
  registerMethod.value = method;
  authError.value = '';
  authSuccess.value = '';
}

function completeSession(session: AuthSessionResponse, entry?: 'registration') {
  if (session.token) {
    setAuthToken(session.token);
  }
  emit('authenticated', session, entry);
}

async function handleSendVerificationCode(purpose: 'register' | 'login' | 'reset_password') {
  const email = (
    purpose === 'register'
      ? registerModel.email
      : purpose === 'login'
        ? loginCodeModel.email
        : forgotModel.email
  ).trim();
  if (!email || !isValidEmail(email)) {
    authError.value = t('shell.auth.error.emailBeforeCode');
    return;
  }
  const delivery = emailCodes[purpose];
  if (sendingPurpose.value !== null || delivery.countdown > 0) return;
  const key = delivery.key;

  authError.value = '';
  authSuccess.value = '';
  sendingPurpose.value = purpose;
  try {
    const res = await authApi.sendEmailCode({ email, purpose });
    startCountdown(key, res.resendAfterSeconds ?? 1);
    if (disposed || key !== delivery.key) return;
    delivery.debugCode = res.debugCode || '';
    if (purpose === 'register') registerCodeField.value?.restoreValidation();
    if (purpose !== 'register') message.success(t('shell.auth.success.codeSent', { email: res.email, minutes: Math.floor((res.expiresInSeconds || 300) / 60) }));
  } catch (err) {
    const retry = codeRetryDelay(err);
    if (retry > 0) startCountdown(key, retry, false);
    if (!disposed && key === delivery.key) delivery.showError(err);
  } finally {
    sendingPurpose.value = null;
  }
}

async function handleEmailPasswordLogin(resend = false) {
  if (isBusy.value || ((resend || !passwordVerification.value) && passwordVerificationCountdown.value > 0)) return;
  authError.value = '';
  authSuccess.value = '';
  const challenge = resend ? null : passwordVerification.value;
  const code = passwordVerificationCode.value.trim();
  if (challenge && !/^\d{6}$/.test(code)) {
    authError.value = t('shell.auth.validation.codeSixDigits');
    return;
  }
  isSubmitting.value = true;
  const controller = new AbortController();
  passwordLoginAbort = controller;
  const signal = AbortSignal.any([controller.signal, AbortSignal.timeout(20000)]);
  let validated = false;
  try {
    await loginPasswordFormRef.value?.validate();
    if (controller.signal.aborted) return;
    validated = true;
    const credentials = { email: loginPasswordModel.email.trim(), password: loginPasswordModel.password };
    let session: AuthSessionResponse;
    if (realPlatform) {
      const result = await platformAuth.loginWithEmail({
        ...credentials,
        ...(challenge ? {code, challenge_id: challenge.challenge_id} : {}),
      }, signal);
      if (controller.signal.aborted) return;
      if (result.verification) {
        passwordVerification.value = result.verification;
        passwordVerificationCode.value = '';
        startCountdown('verify_login', result.verification.resend_after ?? 1);
        return;
      }
      session = result.session;
    } else {
      session = await authApi.loginWithEmail(credentials) as AuthSessionResponse;
    }
    if (controller.signal.aborted) return;
    void storePasswordCredential(credentials.email, credentials.password, session.user.name);
    message.success(t('shell.auth.success.welcomeBack', { name: session.user.name }));
    clearPasswordVerification();
    completeSession(session);
  } catch (err) {
    if (!validated || controller.signal.aborted) return;
    if (err instanceof D2ApiError && ['invalid_credentials', 'login_verification_changed', 'email_code_disabled'].includes(err.code)) {
      clearPasswordVerification();
    }
    const retry = !challenge ? codeRetryDelay(err) : 0;
    if (retry > 0) startCountdown('verify_login', retry, false);
    authError.value = err instanceof Error ? err.message : t('shell.auth.error.loginFailed');
  } finally {
    passwordLoginAbort = undefined;
    isSubmitting.value = false;
  }
}

async function handleSendSmsCode() {
  if (!smsEnabled.value) return;
  const phone = smsModel.phone.trim();
  if (!phone || !isValidChinaPhone(phone)) {
    authError.value = t('shell.auth.error.phoneBeforeCode');
    return;
  }
  if (sendingPurpose.value !== null || smsCode.countdown > 0) return;
  const key = smsCode.key;

  authError.value = '';
  authSuccess.value = '';
  sendingPurpose.value = 'sms';
  try {
    const res = await platformAuth.sendSmsCode({ phone });
    startCountdown(key, res.resendAfterSeconds ?? 60);
    if (disposed || key !== smsCode.key) return;
    message.success(t('shell.auth.success.smsCodeSent', { minutes: Math.max(1, Math.floor((res.expiresInSeconds || 300) / 60)) }));
  } catch (err) {
    const retry = codeRetryDelay(err);
    if (retry > 0) startCountdown(key, retry, false);
    if (!disposed && key === smsCode.key) smsCode.showError(err);
  } finally {
    sendingPurpose.value = null;
  }
}

async function handleSmsAuthenticate(mode: 'login' | 'register') {
  if (isBusy.value || !smsEnabled.value) return;
  authError.value = '';
  authSuccess.value = '';
  const formRef = mode === 'register' ? smsRegisterFormRef.value : smsFormRef.value;
  try {
    await formRef?.validate();
  } catch {
    return;
  }
  const needsAgreementConsent = realPlatform && registerConsentDocuments.value.length > 0;
  if (mode === 'register' && needsAgreementConsent && !smsModel.agreementsAccepted) {
    authError.value = t('shell.auth.validation.agreementsRequired');
    return;
  }
  isSubmitting.value = true;
  try {
    const { session, created } = await platformAuth.authenticateWithSms({
      phone: smsModel.phone.trim(),
      code: smsModel.code.trim(),
      ...(props.referralCode ? { referral_code: props.referralCode } : {}),
      ...(smsModel.agreementsAccepted ? { agreements_accepted: true } : {}),
    });
    if (created) {
      message.success(session.user.isPlatformAdmin ? t('shell.auth.success.registeredAdmin') : t('shell.auth.success.registered'));
      completeSession(session, 'registration');
    } else {
      message.success(t('shell.auth.success.welcomeBack', { name: session.user.name }));
      completeSession(session);
    }
  } catch (err) {
    if (err instanceof D2ApiError && err.code === 'agreements_acceptance_required') {
      void loadSiteInfo(true);
      authError.value = t('shell.auth.validation.agreementsRequired');
    } else {
      authError.value = err instanceof Error ? err.message : t('shell.auth.error.smsLoginFailed');
    }
  } finally {
    isSubmitting.value = false;
  }
}

async function handleEmailCodeLogin() {
  if (isBusy.value) return;
  authError.value = '';
  authSuccess.value = '';
  try {
    await loginCodeFormRef.value?.validate();
  } catch {
    return;
  }
  isSubmitting.value = true;
  try {
    const session = await authApi.loginWithEmailCode({
      email: loginCodeModel.email.trim(),
      code: loginCodeModel.code.trim()
    });
    message.success(t('shell.auth.success.welcomeBack', { name: session.user.name }));
    completeSession(session);
  } catch (err) {
    authError.value = err instanceof Error ? err.message : t('shell.auth.error.codeLoginFailed');
  } finally {
    isSubmitting.value = false;
  }
}

async function handleResetPassword() {
  if (isBusy.value) return;
  authError.value = '';
  authSuccess.value = '';
  try {
    await forgotFormRef.value?.validate();
  } catch {
    return;
  }
  isSubmitting.value = true;
  try {
    const submittedEmail = forgotModel.email.trim();
    const submittedPassword = forgotModel.newPassword;
    const res = await authApi.resetPassword({
      email: submittedEmail,
      code: forgotModel.code.trim(),
      newPassword: submittedPassword
    });
    const resolvedEmail = res.email || submittedEmail;
    void storePasswordCredential(resolvedEmail, submittedPassword);
    if (realPlatform) emit('session-invalidated');
    loginPasswordModel.email = resolvedEmail;
    loginPasswordModel.password = '';
    forgotModel.code = '';
    emailCodes.reset_password.debugCode = '';
    cooldowns.delete(emailCodes.reset_password.key);
    sentTo.delete(emailCodes.reset_password.key);
    loginMethod.value = 'password';
    void nextTick(() => {
      forgotModel.newPassword = '';
      forgotModel.confirmPassword = '';
    });
    authSuccess.value = t('shell.auth.success.passwordReset');
    message.success(t('shell.auth.success.passwordReset'));
  } catch (err) {
    authError.value = err instanceof Error ? err.message : t('shell.auth.error.resetFailed');
  } finally {
    isSubmitting.value = false;
  }
}

async function handleRegister() {
  if (isBusy.value || (realPlatform && (!authConfig.value || configLoading.value || !registrationAvailable.value))) return;
  authError.value = '';
  authSuccess.value = '';
  try {
    await registerFormRef.value?.validate();
  } catch {
    return;
  }
  const needsAgreementConsent = realPlatform && registerConsentDocuments.value.length > 0;
  if (needsAgreementConsent && !registerModel.agreementsAccepted) {
    authError.value = t('shell.auth.validation.agreementsRequired');
    return;
  }
  isSubmitting.value = true;
  try {
    const submittedName = registerModel.name.trim();
    const submittedEmail = registerModel.email.trim();
    const submittedPassword = registerModel.password;
    const session = await authApi.registerWithEmail({
      name: submittedName,
      email: submittedEmail,
      code: registerModel.code.trim(),
      ...(realPlatform ? { method: registrationNeedsCode.value ? 'code' as const : 'password' as const, ...(props.referralCode ? { referral_code: props.referralCode } : {}), ...(needsAgreementConsent ? { agreements_accepted: true } : {}) } : {}),
      password: submittedPassword
    });
    if (submittedPassword) {
      void storePasswordCredential(submittedEmail, submittedPassword, session.user.name || submittedName);
    }
    message.success(realPlatform && session.user.isPlatformAdmin ? t('shell.auth.success.registeredAdmin') : t('shell.auth.success.registered'));
    completeSession(session, 'registration');
  } catch (err) {
    if (err instanceof D2ApiError && err.code === 'agreements_acceptance_required') {
      void loadSiteInfo(true);
      authError.value = t('shell.auth.validation.agreementsRequired');
    } else {
      authError.value = err instanceof Error ? err.message : t('shell.auth.error.registerFailed');
    }
  } finally {
    isSubmitting.value = false;
  }
}

function getOAuthRedirectUri(): string {
  return `${window.location.origin}${window.location.pathname}`;
}

async function startRealSocialOAuth(provider: SocialOAuthProvider) {
  const startingRef = provider === 'google' ? isStartingGoogleOAuth : isStartingGithubOAuth;
  authError.value = '';
  authSuccess.value = '';
  pendingSocialOAuthAttempt.value = null;
  startingRef.value = true;
  try {
    const res = await platformAuth.startSocialOAuth(provider, {
      purpose: 'login',
      ...(props.referralCode ? { referral_code: props.referralCode } : {}),
    });
    const agreementsChecked = activeTab.value === 'register' && (
      registerMethod.value === 'sms' ? smsModel.agreementsAccepted : registerModel.agreementsAccepted
    );
    savePendingSocialOAuthAttempt({
      provider,
      purpose: 'login',
      attemptId: res.attempt_id,
      attemptSecret: res.attempt_secret,
      ...(agreementsChecked ? { agreementsAccepted: true } : {}),
    });
    window.location.assign(res.authorize_url);
  } catch (err) {
    authError.value = err instanceof Error
      ? err.message
      : t(provider === 'google' ? 'shell.auth.error.googleStartFailed' : 'shell.auth.error.githubStartFailed');
  } finally {
    startingRef.value = false;
  }
}

async function handleGoogleOAuthLogin() {
  if (!googleOAuthEnabled.value || isStartingGoogleOAuth.value || isStartingGithubOAuth.value || isSubmitting.value) return;
  if (realPlatform) {
    await startRealSocialOAuth('google');
    return;
  }
  authError.value = '';
  authSuccess.value = '';
  isStartingGoogleOAuth.value = true;
  try {
    const redirectUri = getOAuthRedirectUri();
    const res = await authApi.getGoogleOAuthUrl(redirectUri);
    if (res.isMock) {
      pendingGoogleState.value = res.state;
      pendingGoogleRedirectUri.value = redirectUri;
      showMockGoogleModal.value = true;
      return;
    }
    window.location.assign(res.authorizeUrl);
  } catch (err) {
    authError.value = err instanceof Error ? err.message : t('shell.auth.error.googleStartFailed');
  } finally {
    isStartingGoogleOAuth.value = false;
  }
}

async function handleGithubOAuthLogin() {
  if (!githubOAuthEnabled.value || isStartingGithubOAuth.value || isStartingGoogleOAuth.value || isSubmitting.value) return;
  await startRealSocialOAuth('github');
}

function cleanSocialOAuthParamsFromUrl() {
  if (typeof window === 'undefined') return;
  const url = new URL(window.location.href);
  let changed = false;
  for (const paramKey of ['oauth_provider', 'oauth_attempt', 'oauth_error', 'oauth_purpose']) {
    if (url.searchParams.has(paramKey)) {
      url.searchParams.delete(paramKey);
      changed = true;
    }
  }
  if (changed) {
    window.history.replaceState(null, '', `${url.pathname}${url.search}${url.hash}`);
  }
}

function handleSocialOAuthAuthenticated(provider: SocialOAuthProvider, session: AuthSessionResponse, isNewUser: boolean) {
  clearPendingSocialOAuthAttempt();
  pendingSocialOAuthAttempt.value = null;
  if (provider === 'google') {
    if (isNewUser) {
      message.success(session.user.isPlatformAdmin ? t('shell.auth.success.googleRegisteredAdmin') : t('shell.auth.success.googleRegistered'));
    } else {
      message.success(t('shell.auth.success.googleSignedIn', { email: session.user.email || session.user.name }));
    }
  } else {
    if (isNewUser) {
      message.success(session.user.isPlatformAdmin ? t('shell.auth.success.githubRegisteredAdmin') : t('shell.auth.success.githubRegistered'));
    } else {
      message.success(t('shell.auth.success.githubSignedIn', { name: session.user.name || session.user.githubLogin || 'GitHub' }));
    }
  }
  completeSession(session, isNewUser ? 'registration' : undefined);
}

function cancelPendingSocialOAuth() {
  pendingSocialOAuthAttempt.value = null;
  socialOAuthAgreementsAccepted.value = false;
  clearPendingSocialOAuthAttempt();
  authError.value = '';
}

async function completePendingSocialOAuth(agreementsAccepted = false) {
  const pending = pendingSocialOAuthAttempt.value;
  if (!pending) return;
  isProcessingOAuthCallback.value = true;
  authError.value = '';
  try {
    const res = await platformAuth.completeSocialOAuth(pending.provider, {
      attempt_id: pending.attemptId,
      attempt_secret: pending.attemptSecret,
      ...(agreementsAccepted ? { agreements_accepted: true } : {}),
    });
    if (res.status === 'completed' && res.purpose === 'login') {
      handleSocialOAuthAuthenticated(pending.provider, res.session, res.is_new_user);
    } else {
      pendingSocialOAuthAttempt.value = null;
      clearPendingSocialOAuthAttempt();
      authError.value = t('shell.auth.error.oauthSessionMissing');
    }
  } catch (err) {
    if (err instanceof D2ApiError && err.code === 'agreements_acceptance_required') {
      void loadSiteInfo(true);
      authError.value = t('shell.auth.validation.agreementsRequired');
      return;
    }
    pendingSocialOAuthAttempt.value = null;
    clearPendingSocialOAuthAttempt();
    authError.value = err instanceof Error ? err.message : t('shell.auth.error.oauthCompleteFailed');
  } finally {
    isProcessingOAuthCallback.value = false;
  }
}

async function checkAndConsumeSocialOAuthCallbackOnMount() {
  if (!realPlatform || typeof window === 'undefined') return;
  const params = new URLSearchParams(window.location.search);
  const rawProvider = (params.get('oauth_provider') || '').trim().toLowerCase();
  const attemptId = params.get('oauth_attempt') || '';
  const oauthError = params.get('oauth_error') || '';
  const oauthPurpose = params.get('oauth_purpose') || '';
  if ((rawProvider !== 'google' && rawProvider !== 'github') || (!attemptId && !oauthError)) return;
  const provider: SocialOAuthProvider = rawProvider;
  cleanSocialOAuthParamsFromUrl();
  if (oauthPurpose === 'bind') {
    clearPendingSocialOAuthAttempt();
    authError.value = t('shell.auth.error.oauthSessionMissing');
    return;
  }
  if (oauthError) {
    clearPendingSocialOAuthAttempt();
    authError.value = t('shell.auth.error.oauthCancelled');
    return;
  }
  const pending = readPendingSocialOAuthAttempt(provider, attemptId);
  if (!pending || pending.purpose !== 'login') {
    authError.value = t('shell.auth.error.oauthSessionMissing');
    return;
  }
  pendingSocialOAuthAttempt.value = {
    provider,
    attemptId,
    attemptSecret: pending.attemptSecret,
  };
  socialOAuthAgreementsAccepted.value = pending.agreementsAccepted === true;
  await completePendingSocialOAuth(pending.agreementsAccepted === true);
}

async function confirmMockGoogleConsent() {
  try {
    await mockGoogleFormRef.value?.validate();
  } catch {
    return;
  }
  isConfirmingMockGoogle.value = true;
  authError.value = '';
  try {
    const code = `gauth_${Date.now().toString(36)}_${Math.random().toString(36).slice(2, 8)}`;
    const session = await authApi.exchangeGoogleOAuthCallback({
      code,
      state: pendingGoogleState.value,
      redirectUri: pendingGoogleRedirectUri.value || getOAuthRedirectUri(),
      mockAccount: {
        email: mockGoogleModel.email.trim(),
        name: mockGoogleModel.name.trim()
      }
    });
    showMockGoogleModal.value = false;
    message.success(t('shell.auth.success.googleSignedIn', { email: session.user.email }));
    completeSession(session);
  } catch (err) {
    authError.value = err instanceof Error ? err.message : t('shell.auth.error.googleLoginFailed');
  } finally {
    isConfirmingMockGoogle.value = false;
  }
}

function cancelMockGoogleConsent() {
  showMockGoogleModal.value = false;
  pendingGoogleState.value = '';
}

function cleanOAuthParamsFromUrl() {
  if (typeof window === 'undefined') return;
  const url = new URL(window.location.href);
  const keysToDelete = ['code', 'state', 'scope', 'authuser', 'prompt', 'error', 'error_description', 'mock_google_oauth'];
  let changed = false;
  for (const key of keysToDelete) {
    if (url.searchParams.has(key)) {
      url.searchParams.delete(key);
      changed = true;
    }
  }
  if (changed) {
    const nextUrl = `${url.pathname}${url.search}${url.hash}`;
    window.history.replaceState(null, '', nextUrl);
  }
}

async function checkAndConsumeOAuthCallbackOnMount() {
  if (realPlatform || typeof window === 'undefined') return;
  const params = new URLSearchParams(window.location.search);
  const oauthError = params.get('error');
  const code = params.get('code');
  const state = params.get('state');

  if (oauthError) {
    const desc = params.get('error_description');
    authError.value = desc ? t('shell.auth.error.googleIncompleteWithDesc', { desc }) : t('shell.auth.error.googleCancelled');
    cleanOAuthParamsFromUrl();
    return;
  }

  if (code && state) {
    isProcessingOAuthCallback.value = true;
    authError.value = '';
    try {
      const session = await authApi.exchangeGoogleOAuthCallback({
        code,
        state,
        redirectUri: getOAuthRedirectUri()
      });
      cleanOAuthParamsFromUrl();
      message.success(t('shell.auth.success.googleSignedIn', { email: session.user.email }));
      completeSession(session);
    } catch (err) {
      cleanOAuthParamsFromUrl();
      authError.value = err instanceof Error ? err.message : t('shell.auth.error.googleCallbackFailed');
    } finally {
      isProcessingOAuthCallback.value = false;
    }
  }
}

onMounted(() => {
  void loadAuthConfig();
  void loadSiteInfo();
  if (!props.modal) {
    checkAndConsumeOAuthCallbackOnMount();
    void checkAndConsumeWechatCallbackOnMount();
    void checkAndConsumeSocialOAuthCallbackOnMount();
  }
});

onUnmounted(() => {
  disposed = true;
  passwordLoginAbort?.abort();
  if (countdownTimer) {
    clearInterval(countdownTimer);
    countdownTimer = null;
  }
});
</script>

<template>
  <div :class="modal ? ['auth-modal-host', { 'is-dark': theme === 'dark' }] : 'auth-page'">
    <div class="auth-card" :class="{ 'auth-card--modal': modal }">
      <div class="auth-brand-header">
        <div class="auth-brand-row">
          <div class="auth-brand-identity">
            <img :src="theme === 'dark' ? '/brand/mark-dark.svg' : '/brand/mark.svg'" class="auth-brand-mark" alt="" aria-hidden="true" />
            <div class="auth-brand-wordmark">
              <span class="auth-brand-name">{{ t('common.brand.short') }}</span>
              <span v-if="!modal" class="auth-brand-badge">{{ t('common.brand.descriptor') }}</span>
            </div>
          </div>
          <LanguageSwitcher v-if="!modal" variant="pill" compact />
          <button
            v-else
            type="button"
            class="auth-modal-close"
            :disabled="isBusy"
            :aria-label="t('home.authModal.close')"
            data-testid="home-auth-modal-close"
            @click="emit('close')"
          >
            <svg width="16" height="16" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2" stroke-linecap="round" aria-hidden="true">
              <path d="M18 6 6 18M6 6l12 12" />
            </svg>
          </button>
        </div>
        <h1 class="auth-title">
          {{
            activeTab === 'wechat'
              ? t('shell.auth.title.wechat')
              : activeTab === 'register'
                ? (initialAdminSetup ? t('shell.auth.title.adminSetup') : t('shell.auth.title.register'))
                : (loginMethod === 'forgot' ? t('shell.auth.title.forgot') : t('shell.auth.title.login'))
          }}
        </h1>
      </div>

      <NAlert v-if="isProcessingOAuthCallback || isProcessingWechatCallback" type="info" :show-icon="true" class="auth-alert">
        {{
          isProcessingWechatCallback
            ? t('shell.auth.wechat.checkingCallback')
            : realPlatform
              ? t('shell.auth.social.checkingCallback')
              : t('shell.auth.alert.oauthChecking')
        }}
      </NAlert>

      <NAlert v-else-if="authError" type="error" :show-icon="true" closable class="auth-alert" @close="authError = ''">
        {{ authError }}
      </NAlert>

      <NAlert v-else-if="authSuccess" type="success" :show-icon="true" closable class="auth-alert" @close="authSuccess = ''">
        {{ authSuccess }}
      </NAlert>

      <div
        v-if="pendingSocialOAuthAttempt && !isProcessingOAuthCallback"
        class="auth-social-consent-card"
        data-testid="auth-social-oauth-consent"
      >
        <NAlert type="success" :show-icon="true">
          {{ t('shell.auth.social.consentPending', { provider: pendingSocialOAuthAttempt.provider === 'google' ? 'Google' : 'GitHub' }) }}
        </NAlert>
        <div v-if="realPlatform && registerConsentDocuments.length > 0" class="auth-legal-consent">
          <NCheckbox
            v-model:checked="socialOAuthAgreementsAccepted"
            :disabled="isBusy"
            data-testid="auth-social-legal-consent-checkbox"
          >
            <span class="auth-legal-consent-text">{{ t('shell.auth.legal.agreePrefix') }}<template v-for="(doc, idx) in registerConsentDocuments" :key="doc.slug"><span v-if="idx > 0" class="auth-legal-sep">{{ idx === registerConsentDocuments.length - 1 ? t('shell.auth.legal.conjunction') : listSeparator() }}</span><button
                type="button"
                class="auth-legal-doc-btn"
                :data-testid="`auth-social-legal-doc-${doc.slug}`"
                @click.stop.prevent="openLegalModal(doc.slug)"
              >{{ t('shell.auth.legal.docQuote', { title: localizedLegalTitle(doc, locale) }) }}</button></template></span>
          </NCheckbox>
        </div>
        <div class="auth-social-consent-actions">
          <NButton
            type="primary"
            size="large"
            block
            :loading="isProcessingOAuthCallback || isBusy"
            :disabled="realPlatform && registerConsentDocuments.length > 0 && !socialOAuthAgreementsAccepted"
            data-testid="auth-social-consent-confirm"
            @click="completePendingSocialOAuth(socialOAuthAgreementsAccepted)"
          >
            {{ t('shell.auth.social.consentConfirm') }}
          </NButton>
          <NButton size="small" quaternary :disabled="isBusy" @click="cancelPendingSocialOAuth">
            {{ t('common.action.cancel') }}
          </NButton>
        </div>
      </div>

      <NAlert v-if="realPlatform && !configLoading && !authConfig" type="warning"><NButton text @click="loadAuthConfig">{{ t('shell.auth.alert.retryConfig') }}</NButton></NAlert>
      <NAlert v-if="initialAdminSetup && registrationAvailable" type="info" :show-icon="true" class="auth-alert">
        {{ t('shell.auth.alert.adminSetupBanner') }}
      </NAlert>
      <NAlert v-if="realPlatform && authConfig && activeTab === 'register' && !registrationAvailable" type="warning">{{ t('shell.auth.alert.registrationUnavailable') }}</NAlert>
      <NTabs
        :value="activeTab"
        type="segment"
        animated
        class="auth-mode-tabs"
        @update:value="handleTabChange"
      >
        <NTabPane name="login" :tab="t('shell.auth.tab.login')">
          <NForm
            v-if="loginMethod === 'sms' && smsEnabled"
            id="kiko-sms-login-form"
            ref="smsFormRef"
            name="sms-login"
            method="post"
            action="/login"
            :model="smsModel"
            :rules="smsRules"
            label-placement="top"
            :show-require-mark="false"
            class="auth-form"
            @submit.prevent="handleSmsAuthenticate('login')"
          >
            <NFormItem :label="t('shell.auth.field.phone')" path="phone">
              <NInput
                v-model:value="smsModel.phone"
                :readonly="isBusy"
                :placeholder="t('shell.auth.placeholder.phone')"
                size="large"
                maxlength="20"
                :input-props="{ id: 'kiko-sms-phone', name: 'tel', type: 'tel', inputmode: 'tel', autocomplete: 'tel-national' }"
              >
                <template #prefix>
                  <span class="sms-phone-prefix">+86</span>
                </template>
              </NInput>
            </NFormItem>

            <NFormItem :label="t('shell.auth.field.smsCode')" path="code">
              <div class="verify-code-row">
                <NInput
                  v-model:value="smsModel.code"
                  :readonly="isBusy"
                  :placeholder="t('shell.auth.placeholder.codeShort')"
                  size="large"
                  maxlength="6"
                  class="verify-code-input"
                  :input-props="{ id: 'kiko-sms-otp', name: 'one-time-code', inputmode: 'numeric', autocomplete: 'one-time-code' }"
                />
                <NButton
                  size="large"
                  attr-type="button"
                  class="send-code-btn"
                  :loading="sendingPurpose === 'sms'"
                  :disabled="!isValidChinaPhone(smsModel.phone) || smsCode.countdown > 0 || sendingPurpose !== null || isBusy"
                  @click="handleSendSmsCode"
                >
                  {{ sendButtonLabel(smsCode.countdown, smsCode.hasSent) }}
                </NButton>
              </div>
            </NFormItem>

            <p class="auth-sms-hint">{{ t('shell.auth.sms.autoRegisterHint') }}</p>

            <div v-if="realPlatform && registerConsentDocuments.length > 0" class="auth-legal-consent" data-testid="auth-sms-legal-consent">
              <NCheckbox
                v-model:checked="smsModel.agreementsAccepted"
                :disabled="isBusy"
                data-testid="auth-sms-legal-consent-checkbox"
              >
                <span class="auth-legal-consent-text">{{ t('shell.auth.legal.agreePrefix') }}<template v-for="(doc, idx) in registerConsentDocuments" :key="doc.slug"><span v-if="idx > 0" class="auth-legal-sep">{{ idx === registerConsentDocuments.length - 1 ? t('shell.auth.legal.conjunction') : listSeparator() }}</span><button
                    type="button"
                    class="auth-legal-doc-btn"
                    :data-testid="`auth-sms-legal-doc-${doc.slug}`"
                    @click.stop.prevent="openLegalModal(doc.slug)"
                  >{{ t('shell.auth.legal.docQuote', { title: localizedLegalTitle(doc, locale) }) }}</button></template></span>
              </NCheckbox>
            </div>

            <div class="auth-method-row">
              <button type="button" class="auth-link-btn" @click="switchLoginMethod('password')">
                {{ t('shell.auth.link.usePasswordLogin') }}
              </button>
              <button v-if="codeEnabled" type="button" class="auth-link-btn" @click="switchLoginMethod('code')">
                {{ t('shell.auth.link.useCodeLogin') }}
              </button>
            </div>

            <NButton
              type="primary"
              attr-type="submit"
              size="large"
              block
              :loading="isBusy"
              :disabled="isProcessingOAuthCallback || configLoading || (realPlatform && !authConfig)"
            >
              {{ busy ? t('home.authModal.completing') : t('shell.auth.submit.smsAuth') }}
            </NButton>
          </NForm>

          <NForm
            v-else-if="loginMethod === 'password'"
            id="kiko-login-form"
            ref="loginPasswordFormRef"
            name="login"
            method="post"
            action="/login"
            :model="loginPasswordModel"
            :rules="loginPasswordRules"
            label-placement="top"
            :show-require-mark="false"
            class="auth-form"
            @submit.prevent="handleEmailPasswordLogin()"
          >
            <NFormItem :label="t('shell.auth.field.email')" path="email">
              <NInput
                v-model:value="loginPasswordModel.email"
                :readonly="isBusy || Boolean(passwordVerification)"
                :class="{ 'is-locked-input': Boolean(passwordVerification) }"
                placeholder="name@company.com"
                size="large"
                :input-props="{ id: 'kiko-login-email', name: 'username', type: 'email', autocomplete: 'username', autocapitalize: 'none', spellcheck: false }"
              />
            </NFormItem>

            <NFormItem :label="t('shell.auth.field.password')" path="password">
              <NInput
                v-model:value="loginPasswordModel.password"
                :readonly="isBusy || Boolean(passwordVerification)"
                :class="{ 'is-locked-input': Boolean(passwordVerification) }"
                type="password"
                show-password-on="click"
                :placeholder="t('shell.auth.placeholder.password')"
                size="large"
                :input-props="{ id: 'kiko-login-password', name: 'password', autocomplete: 'current-password' }"
              />
            </NFormItem>

            <NFormItem v-if="passwordVerification" :label="t('shell.auth.field.code')">
              <div class="verify-code-row">
                <NInput
                  v-model:value="passwordVerificationCode"
                  :placeholder="t('shell.auth.placeholder.codeShort')"
                  size="large"
                  maxlength="6"
                  class="verify-code-input"
                  :readonly="isBusy"
                  :input-props="{ id: 'kiko-login-otp', name: 'one-time-code', inputmode: 'numeric', autocomplete: 'one-time-code', autofocus: true }"
                />
                <NButton
                  size="large"
                  attr-type="button"
                  class="send-code-btn"
                  :disabled="passwordVerificationCountdown > 0 || isBusy"
                  @click="handleEmailPasswordLogin(true)"
                >
                  {{ sendButtonLabel(passwordVerificationCountdown, true) }}
                </NButton>
              </div>
            </NFormItem>

            <div class="auth-method-row">
              <button v-if="passwordVerification" type="button" class="auth-link-btn" :disabled="isBusy" @click="clearPasswordVerification(); authError = ''">
                {{ t('shell.auth.link.editCredentials') }}
              </button>
              <button v-if="smsEnabled && !passwordVerification" type="button" class="auth-link-btn" @click="switchLoginMethod('sms')">
                {{ t('shell.auth.link.useSmsLogin') }}
              </button>
              <button v-if="codeEnabled && !passwordVerification" type="button" class="auth-link-btn" @click="switchLoginMethod('code')">
                {{ t('shell.auth.link.useCodeLogin') }}
              </button>
              <button v-if="codeEnabled" type="button" class="auth-link-btn" @click="switchLoginMethod('forgot')">
                {{ t('shell.auth.link.forgotPassword') }}
              </button>
            </div>

            <NButton
              type="primary"
              attr-type="submit"
              size="large"
              block
              :loading="isBusy"
              :disabled="isProcessingOAuthCallback || configLoading || (realPlatform && !authConfig) || (!passwordVerification && passwordVerificationCountdown > 0)"
            >
              {{ busy ? t('home.authModal.completing') : (!passwordVerification && passwordVerificationCountdown > 0 ? sendButtonLabel(passwordVerificationCountdown, false) : t('shell.auth.submit.login')) }}
            </NButton>
          </NForm>

          <NForm
            v-else-if="loginMethod === 'code'"
            id="kiko-code-login-form"
            ref="loginCodeFormRef"
            name="code-login"
            method="post"
            action="/login"
            :model="loginCodeModel"
            :rules="loginCodeRules"
            label-placement="top"
            :show-require-mark="false"
            class="auth-form"
            @submit.prevent="handleEmailCodeLogin"
          >
            <NFormItem :label="t('shell.auth.field.email')" path="email">
              <NInput
                v-model:value="loginCodeModel.email"
                :readonly="isBusy"
                placeholder="name@company.com"
                size="large"
                :input-props="{ id: 'kiko-code-login-email', name: 'username', type: 'email', autocomplete: 'username', autocapitalize: 'none', spellcheck: false }"
              />
            </NFormItem>

            <NFormItem :label="t('shell.auth.field.code')" path="code">
              <div class="verify-code-row">
                <NInput
                  v-model:value="loginCodeModel.code"
                  :readonly="isBusy"
                  :placeholder="t('shell.auth.placeholder.codeShort')"
                  size="large"
                  maxlength="6"
                  class="verify-code-input"
                  :input-props="{ id: 'kiko-code-login-otp', name: 'one-time-code', inputmode: 'numeric', autocomplete: 'one-time-code' }"
                />
                <NButton
                  size="large"
                  attr-type="button"
                  class="send-code-btn"
                  :loading="sendingPurpose === 'login'"
                  :disabled="emailCodes.login.countdown > 0 || sendingPurpose !== null || isBusy"
                  @click="handleSendVerificationCode('login')"
                >
                  {{ sendButtonLabel(emailCodes.login.countdown, emailCodes.login.hasSent) }}
                </NButton>
              </div>
            </NFormItem>

            <NAlert v-if="isDevMode && emailCodes.login.debugCode" type="info" :show-icon="true" class="debug-code-alert">
              <div class="debug-code-row">
                <span>{{ t('shell.auth.code.debugLabel') }}<strong class="tabular-num mono-code">{{ emailCodes.login.debugCode }}</strong></span>
                <button type="button" class="auth-link-btn" @click="loginCodeModel.code = emailCodes.login.debugCode">{{ t('shell.auth.code.debugFill') }}</button>
              </div>
            </NAlert>

            <div class="auth-method-row">
              <button v-if="smsEnabled" type="button" class="auth-link-btn" @click="switchLoginMethod('sms')">
                {{ t('shell.auth.link.useSmsLogin') }}
              </button>
              <button type="button" class="auth-link-btn" @click="switchLoginMethod('password')">
                {{ t('shell.auth.link.backToPassword') }}
              </button>
              <button v-if="codeEnabled" type="button" class="auth-link-btn" @click="switchLoginMethod('forgot')">
                {{ t('shell.auth.link.forgotPassword') }}
              </button>
            </div>

            <NButton
              type="primary"
              attr-type="submit"
              size="large"
              block
              :loading="isBusy"
              :disabled="isProcessingOAuthCallback || configLoading || (realPlatform && !authConfig)"
            >
              {{ busy ? t('home.authModal.completing') : t('shell.auth.submit.codeLogin') }}
            </NButton>
          </NForm>

          <NForm
            v-else
            id="kiko-reset-password-form"
            ref="forgotFormRef"
            name="reset-password"
            method="post"
            action="/login"
            :model="forgotModel"
            :rules="forgotRules"
            label-placement="top"
            :show-require-mark="true"
            class="auth-form"
            @submit.prevent="handleResetPassword"
          >
            <NFormItem :label="t('shell.auth.field.registeredEmail')" path="email">
              <NInput
                v-model:value="forgotModel.email"
                :readonly="isBusy"
                placeholder="name@company.com"
                size="large"
                :input-props="{ id: 'kiko-reset-email', name: 'username', type: 'email', autocomplete: 'username', autocapitalize: 'none', spellcheck: false }"
              />
            </NFormItem>

            <NFormItem :label="t('shell.auth.field.code')" path="code">
              <div class="verify-code-row">
                <NInput
                  v-model:value="forgotModel.code"
                  :readonly="isBusy"
                  :placeholder="t('shell.auth.placeholder.codeInput')"
                  size="large"
                  maxlength="6"
                  class="verify-code-input"
                  :input-props="{ id: 'kiko-reset-otp', name: 'one-time-code', inputmode: 'numeric', autocomplete: 'one-time-code' }"
                />
                <NButton
                  size="large"
                  attr-type="button"
                  class="send-code-btn"
                  :loading="sendingPurpose === 'reset_password'"
                  :disabled="emailCodes.reset_password.countdown > 0 || sendingPurpose !== null || isBusy"
                  @click="handleSendVerificationCode('reset_password')"
                >
                  {{ sendButtonLabel(emailCodes.reset_password.countdown, emailCodes.reset_password.hasSent) }}
                </NButton>
              </div>
            </NFormItem>

            <NAlert v-if="isDevMode && emailCodes.reset_password.debugCode" type="info" :show-icon="true" class="debug-code-alert">
              <div class="debug-code-row">
                <span>{{ t('shell.auth.code.debugLabel') }}<strong class="tabular-num mono-code">{{ emailCodes.reset_password.debugCode }}</strong></span>
                <button type="button" class="auth-link-btn" @click="forgotModel.code = emailCodes.reset_password.debugCode">{{ t('shell.auth.code.debugFill') }}</button>
              </div>
            </NAlert>

            <NFormItem :label="t('shell.auth.field.newPassword')" path="newPassword">
              <NInput
                v-model:value="forgotModel.newPassword"
                :readonly="isBusy"
                type="password"
                show-password-on="click"
                :placeholder="realPlatform ? t('shell.auth.placeholder.passwordBytes') : t('shell.auth.placeholder.passwordMin')"
                size="large"
                :input-props="{ id: 'kiko-reset-new-password', name: 'new-password', autocomplete: 'new-password' }"
              />
            </NFormItem>

            <NFormItem :label="t('shell.auth.field.confirmPassword')" path="confirmPassword">
              <NInput
                v-model:value="forgotModel.confirmPassword"
                :readonly="isBusy"
                type="password"
                show-password-on="click"
                :placeholder="t('shell.auth.placeholder.confirmPassword')"
                size="large"
                :input-props="{ id: 'kiko-reset-confirm-password', name: 'confirm-password', autocomplete: 'new-password' }"
              />
            </NFormItem>

            <div class="auth-method-row">
              <button type="button" class="auth-link-btn" @click="switchLoginMethod('password')">
                {{ t('shell.auth.link.backToPassword') }}
              </button>
              <button v-if="codeEnabled" type="button" class="auth-link-btn" @click="switchLoginMethod('code')">
                {{ t('shell.auth.link.switchToCode') }}
              </button>
            </div>

            <NButton
              type="primary"
              attr-type="submit"
              size="large"
              block
              :loading="isBusy"
              :disabled="isProcessingOAuthCallback || configLoading || (realPlatform && !authConfig)"
            >
              {{ t('shell.auth.submit.resetPassword') }}
            </NButton>
          </NForm>
        </NTabPane>

        <NTabPane name="register" :tab="t('shell.auth.tab.register')">
          <NForm
            v-if="registerMethod === 'sms' && smsEnabled"
            id="kiko-sms-register-form"
            ref="smsRegisterFormRef"
            name="sms-register"
            method="post"
            action="/register"
            :model="smsModel"
            :rules="smsRules"
            label-placement="top"
            :show-require-mark="false"
            class="auth-form"
            @submit.prevent="handleSmsAuthenticate('register')"
          >
            <NFormItem :label="t('shell.auth.field.phone')" path="phone">
              <NInput
                v-model:value="smsModel.phone"
                :readonly="isBusy"
                :placeholder="t('shell.auth.placeholder.phone')"
                size="large"
                maxlength="20"
                :input-props="{ id: 'kiko-sms-register-phone', name: 'tel', type: 'tel', inputmode: 'tel', autocomplete: 'tel-national' }"
              >
                <template #prefix>
                  <span class="sms-phone-prefix">+86</span>
                </template>
              </NInput>
            </NFormItem>

            <NFormItem :label="t('shell.auth.field.smsCode')" path="code">
              <div class="verify-code-row">
                <NInput
                  v-model:value="smsModel.code"
                  :readonly="isBusy"
                  :placeholder="t('shell.auth.placeholder.codeShort')"
                  size="large"
                  maxlength="6"
                  class="verify-code-input"
                  :input-props="{ id: 'kiko-sms-register-otp', name: 'one-time-code', inputmode: 'numeric', autocomplete: 'one-time-code' }"
                />
                <NButton
                  size="large"
                  attr-type="button"
                  class="send-code-btn"
                  :loading="sendingPurpose === 'sms'"
                  :disabled="!isValidChinaPhone(smsModel.phone) || smsCode.countdown > 0 || sendingPurpose !== null || isBusy"
                  @click="handleSendSmsCode"
                >
                  {{ sendButtonLabel(smsCode.countdown, smsCode.hasSent) }}
                </NButton>
              </div>
            </NFormItem>

            <p class="auth-sms-hint">{{ t('shell.auth.sms.autoRegisterHint') }}</p>

            <div v-if="realPlatform && registerConsentDocuments.length > 0" class="auth-legal-consent" data-testid="auth-legal-consent">
              <NCheckbox
                v-model:checked="smsModel.agreementsAccepted"
                :disabled="isBusy"
                data-testid="auth-legal-consent-checkbox"
              >
                <span class="auth-legal-consent-text">{{ t('shell.auth.legal.agreePrefix') }}<template v-for="(doc, idx) in registerConsentDocuments" :key="doc.slug"><span v-if="idx > 0" class="auth-legal-sep">{{ idx === registerConsentDocuments.length - 1 ? t('shell.auth.legal.conjunction') : listSeparator() }}</span><button
                    type="button"
                    class="auth-legal-doc-btn"
                    :data-testid="`auth-legal-doc-${doc.slug}`"
                    @click.stop.prevent="openLegalModal(doc.slug)"
                  >{{ t('shell.auth.legal.docQuote', { title: localizedLegalTitle(doc, locale) }) }}</button></template></span>
              </NCheckbox>
            </div>

            <div v-if="emailRegistrationAvailable" class="auth-method-row">
              <button type="button" class="auth-link-btn" @click="switchRegisterMethod('email')">
                {{ t('shell.auth.link.useEmailRegister') }}
              </button>
            </div>

            <NButton
              type="primary"
              attr-type="submit"
              size="large"
              block
              :loading="isBusy"
              :disabled="isProcessingOAuthCallback || configLoading || (realPlatform && !authConfig)"
            >
              {{ busy ? t('home.authModal.completing') : t('shell.auth.submit.smsRegister') }}
            </NButton>
          </NForm>

          <NForm
            v-else
            id="kiko-register-form"
            ref="registerFormRef"
            name="register"
            method="post"
            action="/register"
            :model="registerModel"
            :rules="registerRules"
            label-placement="top"
            :show-require-mark="true"
            class="auth-form"
            @submit.prevent="handleRegister"
          >
            <NFormItem :label="t('shell.auth.field.name')" path="name">
              <NInput
                v-model:value="registerModel.name"
                :readonly="isBusy"
                :placeholder="t('shell.auth.placeholder.name')"
                size="large"
                :input-props="{ id: 'kiko-register-name', name: 'display_name', autocomplete: 'name' }"
              />
            </NFormItem>

            <NFormItem :label="t('shell.auth.field.email')" path="email">
              <NInput
                v-model:value="registerModel.email"
                :readonly="isBusy"
                placeholder="name@company.com"
                size="large"
                :input-props="{ id: 'kiko-register-email', name: 'username', type: 'email', autocomplete: 'username', autocapitalize: 'none', spellcheck: false }"
              />
            </NFormItem>

            <NFormItem v-if="registrationNeedsCode" ref="registerCodeField" :label="t('shell.auth.field.code')" path="code">
              <div class="verify-code-row">
                <NInput
                  v-model:value="registerModel.code"
                  :readonly="isBusy"
                  :placeholder="t('shell.auth.placeholder.codeInput')"
                  size="large"
                  maxlength="6"
                  class="verify-code-input"
                  :input-props="{ id: 'kiko-register-otp', name: 'one-time-code', inputmode: 'numeric', autocomplete: 'one-time-code' }"
                />
                <NButton
                  size="large"
                  attr-type="button"
                  class="send-code-btn"
                  :loading="sendingPurpose === 'register'"
                  :disabled="!isValidEmail(registerModel.email) || emailCodes.register.countdown > 0 || sendingPurpose !== null || isBusy"
                  @click="handleSendVerificationCode('register')"
                >
                  {{ sendButtonLabel(emailCodes.register.countdown, emailCodes.register.hasSent) }}
                </NButton>
              </div>
            </NFormItem>

            <NAlert v-if="isDevMode && emailCodes.register.debugCode" type="info" :show-icon="true" class="debug-code-alert">
              <div class="debug-code-row">
                <span>{{ t('shell.auth.code.debugLabel') }}<strong class="tabular-num mono-code">{{ emailCodes.register.debugCode }}</strong></span>
                <button type="button" class="auth-link-btn" @click="registerModel.code = emailCodes.register.debugCode">{{ t('shell.auth.code.debugFill') }}</button>
              </div>
            </NAlert>

            <NFormItem :label="t('shell.auth.field.setPassword')" path="password">
              <NInput
                v-model:value="registerModel.password"
                :readonly="isBusy"
                type="password"
                show-password-on="click"
                :placeholder="realPlatform ? t('shell.auth.placeholder.passwordBytes') : t('shell.auth.placeholder.passwordMin')"
                size="large"
                :input-props="{ id: 'kiko-register-password', name: 'password', autocomplete: 'new-password' }"
              />
            </NFormItem>

            <div v-if="realPlatform && registerConsentDocuments.length > 0" class="auth-legal-consent" data-testid="auth-legal-consent">
              <NCheckbox
                v-model:checked="registerModel.agreementsAccepted"
                :disabled="isBusy"
                data-testid="auth-legal-consent-checkbox"
              >
                <span class="auth-legal-consent-text">{{ t('shell.auth.legal.agreePrefix') }}<template v-for="(doc, idx) in registerConsentDocuments" :key="doc.slug"><span v-if="idx > 0" class="auth-legal-sep">{{ idx === registerConsentDocuments.length - 1 ? t('shell.auth.legal.conjunction') : listSeparator() }}</span><button
                    type="button"
                    class="auth-legal-doc-btn"
                    :data-testid="`auth-legal-doc-${doc.slug}`"
                    @click.stop.prevent="openLegalModal(doc.slug)"
                  >{{ t('shell.auth.legal.docQuote', { title: localizedLegalTitle(doc, locale) }) }}</button></template></span>
              </NCheckbox>
            </div>

            <div v-if="smsEnabled" class="auth-method-row">
              <button type="button" class="auth-link-btn" @click="switchRegisterMethod('sms')">
                {{ t('shell.auth.link.useSmsRegister') }}
              </button>
            </div>

            <NButton
              type="primary"
              attr-type="submit"
              size="large"
              block
              :loading="isBusy"
              :disabled="isProcessingOAuthCallback || configLoading || (realPlatform && !authConfig) || !emailRegistrationAvailable"
            >
              {{ busy ? t('home.authModal.completing') : t('shell.auth.submit.register') }}
            </NButton>
          </NForm>
        </NTabPane>

        <NTabPane v-if="wechatEnabled" name="wechat" :tab="t('shell.auth.tab.wechat')">
          <div class="auth-wechat-pane" data-testid="auth-wechat-pane">
            <div v-if="pendingWechatFallbackAttempt" class="auth-wechat-fallback-consent">
              <NAlert type="success" :show-icon="true">
                {{ t('shell.auth.wechat.consentPending') }}
              </NAlert>
              <NButton
                type="primary"
                size="large"
                block
                :loading="isProcessingWechatCallback || isBusy"
                :disabled="realPlatform && registerConsentDocuments.length > 0 && !wechatAgreementsAccepted"
                @click="completePendingWechatFallback(wechatAgreementsAccepted)"
              >
                {{ t('shell.auth.wechat.consentConfirm') }}
              </NButton>
            </div>
            <WechatQrPanel
              v-else-if="activeTab === 'wechat'"
              purpose="login"
              :referral-code="props.referralCode"
              :agreements-accepted="wechatAgreementsAccepted"
              :require-agreements="realPlatform && registerConsentDocuments.length > 0"
              :disabled="isBusy"
              :theme="theme"
              @authenticated="handleWechatAuthenticated"
              @agreements-required="handleWechatAgreementsRequired"
              @error="msg => { authError = msg; }"
            />

            <p class="auth-wechat-hint">{{ t('shell.auth.wechat.autoRegisterHint') }}</p>

            <div v-if="realPlatform && registerConsentDocuments.length > 0" class="auth-legal-consent" data-testid="auth-wechat-legal-consent">
              <NCheckbox
                v-model:checked="wechatAgreementsAccepted"
                :disabled="isBusy"
                data-testid="auth-wechat-legal-consent-checkbox"
              >
                <span class="auth-legal-consent-text">{{ t('shell.auth.legal.agreePrefix') }}<template v-for="(doc, idx) in registerConsentDocuments" :key="doc.slug"><span v-if="idx > 0" class="auth-legal-sep">{{ idx === registerConsentDocuments.length - 1 ? t('shell.auth.legal.conjunction') : listSeparator() }}</span><button
                    type="button"
                    class="auth-legal-doc-btn"
                    :data-testid="`auth-wechat-legal-doc-${doc.slug}`"
                    @click.stop.prevent="openLegalModal(doc.slug)"
                  >{{ t('shell.auth.legal.docQuote', { title: localizedLegalTitle(doc, locale) }) }}</button></template></span>
              </NCheckbox>
            </div>
          </div>
        </NTabPane>
      </NTabs>

      <template v-if="hasVisibleOAuthOption">
        <NDivider class="auth-divider" data-testid="auth-oauth-divider">{{ t('shell.auth.oauth.divider') }}</NDivider>

        <div class="oauth-section" data-testid="auth-oauth-section">
          <NButton
            v-if="showWechatOAuth"
            block
            size="large"
            class="wechat-oauth-btn"
            :disabled="isBusy"
            data-testid="auth-wechat-switch-btn"
            @click="switchToWechat"
          >
            <template #icon>
              <svg width="18" height="18" viewBox="0 0 24 24" aria-hidden="true">
                <path fill="#07C160" d="M8.69 3C4.44 3 1 5.93 1 9.55c0 2.04 1.12 3.86 2.86 5.06l-.72 2.2 2.52-1.26c.94.28 1.96.44 3.03.44.33 0 .66-.02.98-.05a5.8 5.8 0 0 1-.27-1.76c0-3.38 3.1-6.12 6.93-6.12.23 0 .45.01.67.03C16.22 5.13 12.8 3 8.69 3Zm-2.5 4.02a1.02 1.02 0 1 1 0 2.04 1.02 1.02 0 0 1 0-2.04Zm5.06 0a1.02 1.02 0 1 1 0 2.04 1.02 1.02 0 0 1 0-2.04Z" />
                <path fill="#07C160" d="M16.33 9.2c-3.48 0-6.3 2.38-6.3 5.31 0 2.93 2.82 5.31 6.3 5.31.83 0 1.62-.13 2.35-.38l2.06 1.03-.58-1.78c1.49-.97 2.47-2.48 2.47-4.18 0-2.93-2.82-5.31-6.3-5.31Zm-2.1 3.35a.86.86 0 1 1 0 1.72.86.86 0 0 1 0-1.72Zm4.2 0a.86.86 0 1 1 0 1.72.86.86 0 0 1 0-1.72Z" />
              </svg>
            </template>
            {{ t('shell.auth.oauth.wechatContinue') }}
          </NButton>

          <NButton
            v-if="googleOAuthEnabled"
            block
            size="large"
            class="google-oauth-btn"
            :loading="isStartingGoogleOAuth || isProcessingOAuthCallback"
            :disabled="isBusy || isStartingGithubOAuth"
            data-testid="auth-google-oauth-btn"
            @click="handleGoogleOAuthLogin"
          >
            <template #icon>
              <svg width="18" height="18" viewBox="0 0 24 24" aria-hidden="true">
                <path fill="#4285F4" d="M23.49 12.27c0-.79-.07-1.54-.2-2.27H12v4.3h6.46a5.52 5.52 0 0 1-2.4 3.62v3h3.88c2.27-2.09 3.55-5.17 3.55-8.65Z" />
                <path fill="#34A853" d="M12 24c3.24 0 5.95-1.07 7.94-2.91l-3.88-3c-1.07.72-2.44 1.15-4.06 1.15-3.12 0-5.77-2.11-6.72-4.95H1.28v3.11A12 12 0 0 0 12 24Z" />
                <path fill="#FBBC05" d="M5.28 14.29A7.2 7.2 0 0 1 4.9 12c0-.8.14-1.57.38-2.29V6.6H1.28A12 12 0 0 0 0 12c0 1.94.46 3.77 1.28 5.4l4-3.11Z" />
                <path fill="#EA4335" d="M12 4.75c1.76 0 3.34.61 4.58 1.8l3.44-3.44C17.95 1.19 15.24 0 12 0A12 12 0 0 0 1.28 6.6l4 3.11C6.23 6.86 8.88 4.75 12 4.75Z" />
              </svg>
            </template>
            {{ t('shell.auth.oauth.googleContinue') }}
          </NButton>

          <NButton
            v-if="githubOAuthEnabled"
            block
            size="large"
            class="github-oauth-btn"
            :loading="isStartingGithubOAuth || isProcessingOAuthCallback"
            :disabled="isBusy || isStartingGoogleOAuth"
            data-testid="auth-github-oauth-btn"
            @click="handleGithubOAuthLogin"
          >
            <template #icon>
              <svg width="18" height="18" viewBox="0 0 24 24" fill="currentColor" aria-hidden="true">
                <path fill-rule="evenodd" clip-rule="evenodd" d="M12 2C6.48 2 2 6.58 2 12.26c0 4.54 2.87 8.39 6.84 9.75.5.09.68-.22.68-.49 0-.24-.01-.88-.01-1.73-2.78.62-3.37-1.37-3.37-1.37-.45-1.18-1.11-1.49-1.11-1.49-.91-.64.07-.63.07-.63 1 .07 1.53 1.06 1.53 1.06.89 1.57 2.34 1.12 2.91.85.09-.66.35-1.12.63-1.38-2.22-.26-4.56-1.14-4.56-5.08 0-1.12.39-2.04 1.03-2.76-.1-.26-.45-1.31.1-2.72 0 0 .84-.28 2.75 1.05A9.35 9.35 0 0 1 12 6.84c.85 0 1.71.12 2.51.35 1.91-1.33 2.75-1.05 2.75-1.05.55 1.41.2 2.46.1 2.72.64.72 1.03 1.64 1.03 2.76 0 3.95-2.34 4.82-4.57 5.07.36.32.68.94.68 1.9 0 1.37-.01 2.48-.01 2.82 0 .27.18.59.69.49A10.26 10.26 0 0 0 22 12.26C22 6.58 17.52 2 12 2Z" />
              </svg>
            </template>
            {{ t('shell.auth.oauth.githubContinue') }}
          </NButton>
        </div>
      </template>

      <div v-if="!modal" class="auth-footer-note">
        <div>{{ t('shell.auth.footer.inviteNote') }}</div>
        <nav class="auth-public-links" :aria-label="t('shell.auth.footer.publicLinksAria')">
          <a :href="docsUrl()">{{ t('common.links.docs') }}</a>
          <span aria-hidden="true">·</span>
          <a :href="blogUrl()">{{ t('common.links.blog') }}</a>
          <span aria-hidden="true">·</span>
          <a :href="isZh ? docsUrl('', 'en-US') : docsUrl('', 'zh-CN')">{{ isZh ? t('common.lang.en') : t('common.lang.zh') }}</a>
          <span aria-hidden="true">·</span>
          <a href="https://github.com/unrealm-ai/kikonow" target="_blank" rel="noopener noreferrer">{{ t('common.links.github') }}</a>
          <template v-for="doc in footerLegalDocuments" :key="doc.slug">
            <span aria-hidden="true">·</span>
            <a
              :href="legalDocumentPath(doc.slug, locale)"
              target="_blank"
              rel="noopener noreferrer"
              :data-testid="`auth-legal-${doc.slug}`"
            >{{ localizedLegalTitle(doc, locale) }}</a>
          </template>
          <template v-if="hasSiteContactInfo">
            <span aria-hidden="true">·</span>
            <button
              type="button"
              class="auth-public-link-btn"
              data-testid="auth-site-contact-trigger"
              @click="showSiteContactModal = true"
            >{{ t('common.links.contact') }}</button>
          </template>
        </nav>
        <div v-if="hasSiteCompanyInfo || hasSiteFilingInfo" class="auth-site-meta" data-testid="auth-site-meta">
          <a
            v-if="isSafeSiteLink(siteInfo.company_website)"
            :href="siteInfo.company_website"
            target="_blank"
            rel="noopener noreferrer"
          >{{ siteInfo.company_name || siteInfo.company_website }}</a>
          <span v-else-if="siteInfo.company_name">{{ siteInfo.company_name }}</span>
          <a
            v-if="siteInfo.icp_filing"
            :href="ICP_FILING_URL"
            target="_blank"
            rel="noopener noreferrer"
            data-testid="auth-site-icp"
          >{{ siteInfo.icp_filing }}</a>
          <a
            v-if="siteInfo.public_security_filing"
            :href="publicSecurityFilingUrl(siteInfo.public_security_filing)"
            target="_blank"
            rel="noopener noreferrer"
            data-testid="auth-site-mps"
          >{{ siteInfo.public_security_filing }}</a>
        </div>
      </div>

      <nav
        v-else-if="footerLegalDocuments.length > 0"
        class="auth-modal-legal-links"
        :aria-label="t('shell.legal.navAria')"
        data-testid="auth-modal-legal-links"
      >
        <template v-for="(doc, idx) in footerLegalDocuments" :key="doc.slug">
          <span v-if="idx > 0" aria-hidden="true">·</span>
          <button
            type="button"
            class="auth-public-link-btn"
            :data-testid="`auth-modal-legal-${doc.slug}`"
            @click="openLegalModal(doc.slug)"
          >{{ localizedLegalTitle(doc, locale) }}</button>
        </template>
      </nav>
    </div>

    <!-- Google OAuth 本地授权选择弹窗 (仅当后端返回 isMock 时触发) -->
    <NModal
      v-model:show="showMockGoogleModal"
      preset="card"
      :title="t('shell.auth.oauth.mockTitle')"
      style="width: min(440px, 94vw);"
      :mask-closable="true"
    >
      <div class="google-picker-body">
        <p class="google-picker-desc">
          {{ t('shell.auth.oauth.mockDesc') }}
        </p>

        <NForm
          ref="mockGoogleFormRef"
          :model="mockGoogleModel"
          :rules="mockGoogleRules"
          label-placement="top"
          :show-require-mark="false"
        >
          <NFormItem :label="t('shell.auth.oauth.mockEmail')" path="email">
            <NInput v-model:value="mockGoogleModel.email" placeholder="user@gmail.com" />
          </NFormItem>
          <NFormItem :label="t('shell.auth.oauth.mockName')" path="name">
            <NInput v-model:value="mockGoogleModel.name" placeholder="Alex Chen" />
          </NFormItem>
        </NForm>
      </div>

      <template #footer>
        <div class="google-modal-footer">
          <NButton @click="cancelMockGoogleConsent">{{ t('shell.auth.oauth.mockCancel') }}</NButton>
          <NButton type="primary" :loading="isConfirmingMockGoogle" @click="confirmMockGoogleConsent">
            {{ t('shell.auth.oauth.mockConfirm') }}
          </NButton>
        </div>
      </template>
    </NModal>
    <SiteContactModal v-if="!modal" v-model:show="showSiteContactModal" />
    <LegalDocumentModal v-model:show="legalModalOpen" :slug="legalModalSlug" :theme="theme" />
  </div>
</template>

<style scoped>
.auth-page {
  min-height: 100vh;
  display: flex;
  align-items: center;
  justify-content: center;
  padding: 32px 16px;
  background:
    radial-gradient(62% 48% at 80% 0%, rgba(43, 207, 153, 0.12) 0%, transparent 64%),
    radial-gradient(48% 40% at 15% 100%, rgba(10, 131, 92, 0.06) 0%, transparent 60%),
    var(--id-bg-canvas);
  color: var(--id-text-primary);
  font-family: var(--id-font-sans);
}

.auth-modal-host {
  width: 100%;
  color: var(--id-text-primary);
  font-family: var(--id-font-sans);
  --id-accent-primary: #0A835C;
  --id-accent-primary-hover: #086E4D;
  --id-focus-ring: 0 0 0 3px rgba(43, 207, 153, 0.24);
}

.auth-modal-host.is-dark {
  --id-bg-surface: #151716;
  --id-bg-muted: #1E2120;
  --id-border-subtle: rgba(255, 255, 255, 0.12);
  --id-border-hairline: rgba(255, 255, 255, 0.09);
  --id-text-primary: #F4F6F5;
  --id-text-secondary: #C5CECA;
  --id-text-muted: #8F9B95;
  --id-accent-primary: #2BCF99;
  --id-accent-primary-hover: #4FE0B0;
}

.auth-card {
  width: min(444px, 100%);
  background:
    radial-gradient(95% 42% at 100% 0%, rgba(43, 207, 153, 0.10) 0%, transparent 62%),
    var(--id-bg-surface);
  border: 1px solid var(--id-border-subtle);
  border-radius: 20px;
  box-shadow: var(--id-shadow-lg);
  padding: 28px 28px 24px;
  display: flex;
  flex-direction: column;
  gap: 16px;
}

.auth-card--modal {
  width: 100%;
  border: 0;
  border-radius: 20px;
  box-shadow: none;
  padding: 24px 24px 22px;
  background:
    radial-gradient(95% 45% at 100% 0%, rgba(43, 207, 153, 0.12) 0%, transparent 62%),
    var(--id-bg-surface);
}

.auth-modal-host.is-dark .auth-card--modal {
  background:
    radial-gradient(95% 45% at 100% 0%, rgba(43, 207, 153, 0.16) 0%, transparent 62%),
    var(--id-bg-surface);
}

.auth-modal-close {
  flex: 0 0 auto;
  width: 32px;
  height: 32px;
  border-radius: 999px;
  border: 1px solid var(--id-border-subtle);
  background: transparent;
  color: var(--id-text-muted);
  display: inline-flex;
  align-items: center;
  justify-content: center;
  cursor: pointer;
  transition: background-color 150ms ease, color 150ms ease, border-color 150ms ease;
}

.auth-modal-close:hover:not(:disabled) {
  background: var(--id-bg-muted);
  color: var(--id-text-primary);
}

.auth-modal-close:disabled {
  opacity: 0.45;
  cursor: not-allowed;
}

.auth-modal-close:focus-visible {
  outline: none;
  box-shadow: var(--id-focus-ring);
}

.auth-brand-header {
  display: flex;
  flex-direction: column;
  gap: 8px;
}

.auth-brand-row {
  display: flex;
  align-items: center;
  justify-content: space-between;
  gap: 8px;
}

.auth-brand-identity {
  display: flex;
  align-items: center;
  gap: 10px;
  min-width: 0;
}

.auth-brand-wordmark {
  display: flex;
  flex-direction: column;
  justify-content: center;
  gap: 1px;
  min-width: 0;
}

.auth-brand-mark {
  width: 28px;
  height: 24px;
  display: block;
  object-fit: contain;
  flex-shrink: 0;
}

.auth-brand-name {
  font-size: 16px;
  font-weight: 800;
  letter-spacing: 0.05em;
  line-height: 1.15;
  color: var(--id-text-primary);
}

.auth-brand-badge {
  font-size: 12px;
  font-weight: 400;
  line-height: 1.3;
  color: var(--id-text-muted);
  background: transparent;
  border: 0;
  padding: 0;
  overflow: hidden;
  text-overflow: ellipsis;
  white-space: nowrap;
}

.auth-title {
  margin: 6px 0 0;
  font-size: 22px;
  line-height: 1.3;
  font-weight: 700;
  letter-spacing: -0.02em;
  color: var(--id-text-primary);
}

.auth-alert {
  margin: 0;
}

.oauth-section {
  display: flex;
  flex-direction: column;
  gap: 8px;
}

.google-oauth-btn,
.github-oauth-btn,
.wechat-oauth-btn {
  font-weight: 500;
}

.auth-social-consent-card {
  display: flex;
  flex-direction: column;
  gap: 10px;
  padding: 12px;
  border-radius: 12px;
  border: 1px solid var(--id-border-subtle);
  background: var(--id-bg-canvas);
}

.auth-social-consent-actions {
  display: flex;
  flex-direction: column;
  align-items: center;
  gap: 6px;
}

.auth-wechat-pane {
  display: flex;
  flex-direction: column;
  gap: 10px;
}

.auth-wechat-fallback-consent {
  display: flex;
  flex-direction: column;
  gap: 12px;
}

.auth-wechat-hint {
  margin: 0;
  font-size: 12px;
  line-height: 18px;
  color: var(--id-text-muted);
  text-align: center;
}

.auth-divider {
  margin: 0;
  font-size: 12px;
  color: var(--id-text-muted);
}

.auth-mode-tabs :deep(.n-tabs-pane-wrapper) {
  padding-top: 12px;
}

.auth-form {
  display: flex;
  flex-direction: column;
  gap: 4px;
}

.sms-phone-prefix {
  font-family: var(--id-font-mono);
  font-variant-numeric: tabular-nums;
  font-size: 13px;
  font-weight: 500;
  color: var(--id-text-secondary);
  padding-right: 4px;
}

.auth-sms-hint {
  margin: -4px 0 10px;
  font-size: 12px;
  line-height: 18px;
  color: var(--id-text-muted);
}

.verify-code-row {
  display: flex;
  align-items: center;
  gap: 8px;
  width: 100%;
}

.verify-code-input {
  flex: 1;
  min-width: 0;
}

.verify-code-input :deep(input) {
  font-family: var(--id-font-mono);
  font-variant-numeric: tabular-nums;
  letter-spacing: 0.08em;
}

.send-code-btn {
  flex-shrink: 0;
  min-width: 124px;
  font-variant-numeric: tabular-nums;
}

.debug-code-alert {
  margin-bottom: 12px;
}

.debug-code-row {
  display: flex;
  align-items: center;
  justify-content: space-between;
  gap: 12px;
  font-size: 13px;
}

.mono-code {
  font-family: var(--id-font-mono);
  color: var(--id-text-primary);
}

.auth-method-row {
  display: flex;
  align-items: center;
  justify-content: space-between;
  gap: 8px;
  flex-wrap: wrap;
  margin: 0 0 12px;
}

.auth-link-btn {
  appearance: none;
  border: none;
  background: transparent;
  padding: 0;
  font-family: inherit;
  font-size: 13px;
  font-weight: 500;
  color: var(--id-accent-primary);
  cursor: pointer;
}

.auth-link-btn:hover {
  color: var(--id-accent-primary-hover);
  text-decoration: underline;
}

.auth-link-btn:focus-visible {
  outline: none;
  box-shadow: var(--id-focus-ring);
  border-radius: var(--id-radius-sm);
}

.auth-hint-row {
  margin-top: 8px;
  text-align: center;
}

.auth-hint-mono {
  font-size: 12px;
  color: var(--id-text-muted);
  font-family: var(--id-font-mono);
}

.auth-footer-note {
  font-size: 12px;
  line-height: 18px;
  color: var(--id-text-muted);
  border-top: 1px solid var(--id-border-hairline);
  padding-top: 12px;
}

.auth-public-links {
  margin-top: 8px;
  display: flex;
  align-items: center;
  justify-content: center;
  gap: 8px;
  flex-wrap: wrap;
}

.auth-public-links a {
  color: var(--id-text-secondary);
  text-decoration: none;
}

.auth-public-links a:hover,
.auth-public-link-btn:hover {
  color: var(--id-accent-primary);
  text-decoration: underline;
}

.auth-public-link-btn {
  appearance: none;
  border: none;
  background: transparent;
  padding: 0;
  font: inherit;
  color: var(--id-text-secondary);
  cursor: pointer;
}

.auth-legal-consent {
  margin: 2px 0 12px;
}

.auth-legal-consent :deep(.n-checkbox) {
  align-items: flex-start;
}

.auth-legal-consent :deep(.n-checkbox__label) {
  font-size: 12.5px;
  line-height: 1.55;
  color: var(--id-text-secondary);
}

.auth-legal-doc-btn {
  appearance: none;
  border: 0;
  background: transparent;
  padding: 0;
  font: inherit;
  font-weight: 500;
  color: var(--id-accent-primary);
  cursor: pointer;
}

.auth-legal-doc-btn:hover {
  color: var(--id-accent-primary-hover);
  text-decoration: underline;
}

.auth-modal-legal-links {
  display: flex;
  align-items: center;
  justify-content: center;
  flex-wrap: wrap;
  gap: 8px;
  padding-top: 10px;
  border-top: 1px solid var(--id-border-hairline);
  font-size: 12px;
  color: var(--id-text-muted);
}

.auth-site-meta {
  margin-top: 8px;
  display: flex;
  align-items: center;
  justify-content: center;
  gap: 6px 12px;
  flex-wrap: wrap;
  font-size: 12px;
  color: var(--id-text-muted);
}

.auth-site-meta a {
  color: var(--id-text-muted);
  text-decoration: none;
}

.auth-site-meta a:hover {
  color: var(--id-accent-primary);
  text-decoration: underline;
}

.google-picker-body {
  display: flex;
  flex-direction: column;
  gap: 12px;
}

.google-picker-desc {
  margin: 0;
  font-size: 13px;
  line-height: 20px;
  color: var(--id-text-secondary);
}

.google-modal-footer {
  display: flex;
  justify-content: flex-end;
  gap: 8px;
}

.auth-form .is-locked-input :deep(.n-input__input-el) {
  opacity: 0.72;
  cursor: default;
}

@media (max-width: 640px) {
  .auth-page {
    padding: 16px 12px;
    align-items: flex-start;
  }

  .auth-card {
    padding: 20px 16px;
  }

  .verify-code-row {
    flex-wrap: wrap;
  }

  .send-code-btn {
    width: 100%;
  }
}
</style>
