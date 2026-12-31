<script setup lang="ts">
import { computed, onUnmounted, reactive, ref, shallowRef, watch } from 'vue';
import {
  NAlert, NButton, NForm, NFormItem, NInput, NModal, NPopconfirm, NSpin, NTag,
  useMessage, type FormInst, type FormRules,
} from 'naive-ui';
import WechatQrPanel from './WechatQrPanel.vue';
import {
  platformAuth,
  savePendingSocialOAuthAttempt,
  validPlatformPassword,
  type AuthConfig,
  type SocialOAuthBindingItem,
  type SocialOAuthBindingsStatus,
  type SocialOAuthProvider,
  type WechatBindingStatus,
} from '../api/platform';
import { D2ApiError } from '../api/client';
import { storePasswordCredential } from '../utils/password-credential';
import type { UserProfile } from '../types';
import { formatDateTime, t } from '../i18n';

const props = defineProps<{
  show: boolean;
  user: UserProfile | null;
  initialNotice?: string;
  initialError?: string;
}>();

const emit = defineEmits<{
  (e: 'update:show', value: boolean): void;
  (e: 'user-updated', user: UserProfile): void;
}>();

const message = useMessage();

const loading = ref(false);
const loadError = ref('');
const actionError = ref('');
const actionSuccess = ref('');
const binding = ref<WechatBindingStatus | null>(null);
const socialBindings = ref<SocialOAuthBindingsStatus | null>(null);
const authConfig = ref<AuthConfig | null>(null);
const showBindQr = ref(false);
const unbinding = ref(false);
const bindingProvider = ref<SocialOAuthProvider | null>(null);
const unbindingProvider = ref<SocialOAuthProvider | null>(null);

// Password change / initial password setup form (shown when user has email or password)
const showPasswordForm = ref(false);
const changingPassword = ref(false);
const passwordFormRef = ref<FormInst | null>(null);
const passwordForm = reactive({
  currentPassword: '',
  newPassword: '',
  confirmPassword: '',
});

// Email + password fallback binding form (shown when user has no email bound)
const emailFormRef = ref<FormInst | null>(null);
const emailForm = reactive({
  email: '',
  code: '',
  password: '',
  confirmPassword: '',
});
const codeRequest = shallowRef<AbortController>();
const recipient = computed(() => emailForm.email.trim().toLowerCase());
const cooldowns = reactive(new Map<string, number>());
const sentTo = reactive(new Set<string>());
const codeCountdown = computed(() => cooldowns.get(recipient.value) ?? 0);
const hasSentCode = computed(() => sentTo.has(recipient.value));
const bindingEmail = ref(false);

let loadController: AbortController | undefined;
let passwordController: AbortController | undefined;
let countdownTimer: ReturnType<typeof setInterval> | undefined;

const EMAIL_REGEX = /^[^\s@]+@[^\s@]+\.[^\s@]+$/;
function isValidEmail(val: string): boolean {
  return val.trim().length <= 254 && EMAIL_REGEX.test(val.trim());
}

const showEmailCodeField = computed(() => authConfig.value?.email_code_enabled === true);
const emailCodeRequired = computed(() => authConfig.value?.registration_verification_required === true);
const hasEmail = computed(() => binding.value ? binding.value.has_email : socialBindings.value ? socialBindings.value.has_email : Boolean(props.user?.email));
const hasPassword = computed(() => binding.value?.has_password ?? socialBindings.value?.has_password ?? props.user?.hasPassword ?? false);
const accountEmail = computed(() => props.user?.email || binding.value?.email || socialBindings.value?.email || '');
const canManagePassword = computed(() => hasEmail.value || hasPassword.value);

const socialProviderItems = computed<Array<{
  provider: SocialOAuthProvider;
  data: SocialOAuthBindingItem;
  heading: string;
  desc: string;
  fallbackLabel: string;
  bindHint: string;
  bindAction: string;
  unbindConfirm: string;
  unbindGuard: string;
  disabledHint: string;
  primaryText: string;
  secondaryText: string;
  avatarFallback: string;
}>>(() => {
  const status = socialBindings.value;
  if (!status) return [];
  const entries: Array<{ provider: SocialOAuthProvider; data: SocialOAuthBindingItem }> = [
    { provider: 'google', data: status.google },
    { provider: 'github', data: status.github },
  ];
  return entries.map(({ provider, data }) => {
    const isGoogle = provider === 'google';
    const fallbackLabel = isGoogle
      ? t('shell.accountSecurity.googleBoundFallback')
      : t('shell.accountSecurity.githubBoundFallback');
    const handle = data.login ? `@${data.login}` : '';
    const primaryText = data.display_name || (isGoogle ? data.email : handle || data.email) || fallbackLabel;
    const secondaryCandidate = isGoogle ? data.email || '' : handle || data.email || '';
    const secondaryText = secondaryCandidate && secondaryCandidate !== primaryText ? secondaryCandidate : '';
    return {
      provider,
      data,
      heading: isGoogle ? t('shell.accountSecurity.googleHeading') : t('shell.accountSecurity.githubHeading'),
      desc: isGoogle ? t('shell.accountSecurity.googleDesc') : t('shell.accountSecurity.githubDesc'),
      fallbackLabel,
      bindHint: isGoogle ? t('shell.accountSecurity.googleBindHint') : t('shell.accountSecurity.githubBindHint'),
      bindAction: isGoogle ? t('shell.accountSecurity.googleBindAction') : t('shell.accountSecurity.githubBindAction'),
      unbindConfirm: isGoogle ? t('shell.accountSecurity.googleUnbindConfirm') : t('shell.accountSecurity.githubUnbindConfirm'),
      unbindGuard: isGoogle ? t('shell.accountSecurity.googleUnbindGuard') : t('shell.accountSecurity.githubUnbindGuard'),
      disabledHint: isGoogle ? t('shell.accountSecurity.googleDisabledHint') : t('shell.accountSecurity.githubDisabledHint'),
      primaryText,
      secondaryText,
      avatarFallback: (primaryText || (isGoogle ? 'G' : 'GH')).slice(0, 1).toUpperCase(),
    };
  });
});

const passwordRules = computed<FormRules>(() => ({
  ...(hasPassword.value ? {
    currentPassword: [
      { required: true, message: t('shell.accountSecurity.currentPasswordRequired'), trigger: ['blur', 'input'] },
    ],
  } : {}),
  newPassword: [
    {
      required: true,
      message: hasPassword.value
        ? t('shell.auth.validation.newPasswordRequired')
        : t('shell.auth.validation.setPasswordRequired'),
      trigger: ['blur', 'input'],
    },
    { validator: (_rule, val: string) => validPlatformPassword(val || ''), message: t('shell.auth.validation.passwordBytes'), trigger: ['blur', 'input'] },
    ...(hasPassword.value ? [{
      validator: (_rule: unknown, val: string) => !passwordForm.currentPassword || val !== passwordForm.currentPassword,
      message: t('shell.accountSecurity.passwordSameAsCurrent'),
      trigger: ['blur', 'input'],
    }] : []),
  ],
  confirmPassword: [
    { required: true, message: t('shell.auth.validation.confirmPasswordRequired'), trigger: ['blur', 'input'] },
    { validator: (_rule, val: string) => val === passwordForm.newPassword, message: t('shell.auth.validation.passwordMismatch'), trigger: ['blur', 'input'] },
  ],
}));

const emailRules = computed<FormRules>(() => ({
  email: [
    { required: true, message: t('shell.auth.validation.emailRequired'), trigger: ['blur', 'input'] },
    { validator: (_rule, val: string) => isValidEmail(val || ''), message: t('shell.auth.validation.emailInvalid'), trigger: 'blur' },
  ],
  ...(showEmailCodeField.value ? {
    code: [
      ...(emailCodeRequired.value ? [{ required: true, message: t('shell.auth.validation.codeRequired'), trigger: ['blur', 'input'] }] : []),
      { validator: (_rule, val: string) => !val?.trim() || /^\d{6}$/.test(val.trim()), message: t('shell.auth.validation.codeSixDigits'), trigger: 'blur' },
    ],
  } : {}),
  password: [
    { required: true, message: t('shell.auth.validation.setPasswordRequired'), trigger: ['blur', 'input'] },
    { validator: (_rule, val: string) => validPlatformPassword(val || ''), message: t('shell.auth.validation.passwordBytes'), trigger: ['blur', 'input'] },
  ],
  confirmPassword: [
    { required: true, message: t('shell.auth.validation.confirmPasswordRequired'), trigger: ['blur', 'input'] },
    { validator: (_rule, val: string) => val === emailForm.password, message: t('shell.auth.validation.passwordMismatch'), trigger: ['blur', 'input'] },
  ],
}));

let sendErrorFor: string | undefined;
watch(actionError, () => { sendErrorFor = undefined; }, { flush: 'sync' });
watch(recipient, (_, previous) => {
  emailForm.code = '';
  if (sendErrorFor === previous) actionError.value = '';
}, { flush: 'sync' });

function startCountdown(address: string, seconds: number) {
  if (seconds <= 0) return;
  cooldowns.set(address, seconds);
  if (countdownTimer) return;
  countdownTimer = setInterval(() => {
    for (const [key, remaining] of cooldowns) {
      if (remaining <= 1) cooldowns.delete(key);
      else cooldowns.set(key, remaining - 1);
    }
    if (!cooldowns.size && countdownTimer) {
      clearInterval(countdownTimer);
      countdownTimer = undefined;
    }
  }, 1000);
}

function resetPasswordForm() {
  passwordForm.currentPassword = '';
  passwordForm.newPassword = '';
  passwordForm.confirmPassword = '';
  passwordFormRef.value?.restoreValidation();
}

function openPasswordForm() {
  actionError.value = '';
  actionSuccess.value = '';
  resetPasswordForm();
  showPasswordForm.value = true;
}

function cancelPasswordForm() {
  if (changingPassword.value) return;
  resetPasswordForm();
  showPasswordForm.value = false;
}

function resetEmailForm() {
  emailForm.email = '';
  emailForm.code = '';
  emailForm.password = '';
  emailForm.confirmPassword = '';
  codeRequest.value?.abort();
  codeRequest.value = undefined;
  sentTo.clear();
  cooldowns.clear();
  if (countdownTimer) {
    clearInterval(countdownTimer);
    countdownTimer = undefined;
  }
}

async function loadState() {
  loadController?.abort();
  const controller = new AbortController();
  loadController = controller;
  loading.value = true;
  loadError.value = '';
  try {
    const [status, social, config] = await Promise.all([
      platformAuth.getMyWechatBinding(controller.signal),
      platformAuth.getMySocialBindings(controller.signal).catch(() => null),
      platformAuth.getConfig().catch(() => null),
    ]);
    if (controller.signal.aborted) return;
    binding.value = status;
    socialBindings.value = social && social.google && social.github ? social : null;
    authConfig.value = config;
  } catch (err) {
    if (controller.signal.aborted) return;
    loadError.value = err instanceof Error ? err.message : t('shell.accountSecurity.wechatLoadFailed');
  } finally {
    if (!controller.signal.aborted) loading.value = false;
  }
}

watch(() => props.show, open => {
  actionError.value = open ? (props.initialError || '') : '';
  actionSuccess.value = open ? (props.initialNotice || '') : '';
  showBindQr.value = false;
  showPasswordForm.value = false;
  if (open) {
    void loadState();
  } else {
    loadController?.abort();
    passwordController?.abort();
    changingPassword.value = false;
    resetPasswordForm();
    resetEmailForm();
  }
}, { immediate: true });

watch(() => props.user?.id, (nextId, prevId) => {
  if (nextId === prevId) return;
  passwordController?.abort();
  changingPassword.value = false;
  showPasswordForm.value = false;
  resetPasswordForm();
  resetEmailForm();
  if (props.show) {
    actionError.value = '';
    actionSuccess.value = '';
    void loadState();
  }
});

watch(() => [props.initialNotice, props.initialError] as const, ([notice, err]) => {
  if (!props.show) return;
  if (err) {
    actionError.value = err;
    actionSuccess.value = '';
  } else if (notice) {
    actionSuccess.value = notice;
    actionError.value = '';
  }
});

onUnmounted(() => {
  loadController?.abort();
  passwordController?.abort();
  codeRequest.value?.abort();
  if (countdownTimer) clearInterval(countdownTimer);
});

async function refreshUserProfile() {
  try {
    const fresh = await platformAuth.getMe();
    emit('user-updated', fresh);
  } catch {
    // Non-fatal: binding state is already updated.
  }
}

async function handleWechatBound(status: WechatBindingStatus) {
  binding.value = status;
  showBindQr.value = false;
  actionError.value = '';
  actionSuccess.value = t('shell.accountSecurity.wechatBoundSuccess');
  message.success(t('shell.accountSecurity.wechatBoundSuccess'));
  await refreshUserProfile();
}

async function handleUnbindWechat() {
  if (unbinding.value) return;
  unbinding.value = true;
  actionError.value = '';
  actionSuccess.value = '';
  try {
    await platformAuth.unbindMyWechat();
    actionSuccess.value = t('shell.accountSecurity.wechatUnboundSuccess');
    message.success(t('shell.accountSecurity.wechatUnboundSuccess'));
    await Promise.all([loadState(), refreshUserProfile()]);
  } catch (err) {
    actionError.value = err instanceof Error ? err.message : t('shell.accountSecurity.wechatUnbindFailed');
  } finally {
    unbinding.value = false;
  }
}

async function handleStartSocialBind(provider: SocialOAuthProvider) {
  if (bindingProvider.value || unbindingProvider.value) return;
  bindingProvider.value = provider;
  actionError.value = '';
  actionSuccess.value = '';
  try {
    const res = await platformAuth.startSocialOAuth(provider, { purpose: 'bind' });
    savePendingSocialOAuthAttempt({
      provider,
      purpose: 'bind',
      attemptId: res.attempt_id,
      attemptSecret: res.attempt_secret,
      ...(typeof window !== 'undefined' && window.location.hash ? { returnHash: window.location.hash } : {}),
    });
    window.location.assign(res.authorize_url);
  } catch (err) {
    actionError.value = err instanceof Error ? err.message : t('shell.accountSecurity.oauthBindFailed');
  } finally {
    bindingProvider.value = null;
  }
}

async function handleUnbindSocial(provider: SocialOAuthProvider) {
  if (unbindingProvider.value || bindingProvider.value) return;
  unbindingProvider.value = provider;
  actionError.value = '';
  actionSuccess.value = '';
  try {
    await platformAuth.unbindMySocial(provider);
    const successMsg = provider === 'google'
      ? t('shell.accountSecurity.googleUnboundSuccess')
      : t('shell.accountSecurity.githubUnboundSuccess');
    actionSuccess.value = successMsg;
    message.success(successMsg);
    await Promise.all([loadState(), refreshUserProfile()]);
  } catch (err) {
    actionError.value = err instanceof Error ? err.message : t('shell.accountSecurity.oauthUnbindFailed');
  } finally {
    unbindingProvider.value = null;
  }
}

async function handleChangePassword() {
  if (changingPassword.value) return;
  actionError.value = '';
  actionSuccess.value = '';
  try {
    await passwordFormRef.value?.validate();
  } catch {
    return;
  }
  const hadPassword = hasPassword.value;
  const submittedNewPassword = passwordForm.newPassword;
  const submittedEmail = accountEmail.value;
  const targetUserId = props.user?.id;
  passwordController?.abort();
  const controller = new AbortController();
  passwordController = controller;
  changingPassword.value = true;
  try {
    const updatedUser = await platformAuth.updateMyPassword(
      {
        ...(hadPassword ? { current_password: passwordForm.currentPassword } : {}),
        new_password: submittedNewPassword,
      },
      controller.signal,
    );
    if (controller.signal.aborted || props.user?.id !== targetUserId) return;
    const credentialEmail = submittedEmail || updatedUser.email || '';
    if (credentialEmail) {
      void storePasswordCredential(credentialEmail, submittedNewPassword, updatedUser.name || props.user?.name);
    }
    emit('user-updated', updatedUser);
    resetPasswordForm();
    showPasswordForm.value = false;
    const successText = hadPassword
      ? t('shell.accountSecurity.changePasswordSuccess')
      : t('shell.accountSecurity.setPasswordSuccess');
    actionSuccess.value = successText;
    message.success(successText);
    await loadState();
  } catch (err) {
    if (controller.signal.aborted) return;
    actionError.value = err instanceof Error ? err.message : t('shell.accountSecurity.changePasswordFailed');
  } finally {
    if (passwordController === controller) {
      passwordController = undefined;
      changingPassword.value = false;
    }
  }
}

async function handleSendBindEmailCode() {
  const email = emailForm.email.trim();
  if (!isValidEmail(email)) {
    actionError.value = t('shell.auth.error.emailBeforeCode');
    return;
  }
  if (codeRequest.value || codeCountdown.value > 0) return;
  const address = recipient.value;
  const controller = new AbortController();
  codeRequest.value = controller;
  actionError.value = '';
  try {
    const signal = AbortSignal.any([controller.signal, AbortSignal.timeout(20000)]);
    const res = await platformAuth.requestBindEmailCode(email, signal);
    if (controller.signal.aborted) return;
    sentTo.add(address);
    startCountdown(address, res.resendAfterSeconds ?? 60);
    if (recipient.value !== address) return;
    message.success(t('shell.auth.success.codeSent', { email: res.email, minutes: Math.max(1, Math.floor((res.expiresInSeconds || 300) / 60)) }));
  } catch (err) {
    if (controller.signal.aborted) return;
    if (err instanceof D2ApiError && err.retryAfterSeconds) {
      startCountdown(address, err.retryAfterSeconds);
    }
    if (recipient.value !== address) return;
    actionError.value = err instanceof Error ? err.message : t('shell.auth.error.sendCodeFailed');
    sendErrorFor = address;
  } finally {
    if (codeRequest.value === controller) codeRequest.value = undefined;
  }
}

async function handleBindEmail() {
  if (bindingEmail.value) return;
  actionError.value = '';
  actionSuccess.value = '';
  try {
    await emailFormRef.value?.validate();
  } catch {
    return;
  }
  bindingEmail.value = true;
  try {
    const updatedUser = await platformAuth.bindMyEmail({
      email: emailForm.email.trim(),
      password: emailForm.password,
      ...(showEmailCodeField.value && emailForm.code.trim() ? { code: emailForm.code.trim() } : {}),
    });
    emit('user-updated', updatedUser);
    resetEmailForm();
    actionSuccess.value = t('shell.accountSecurity.bindEmailSuccess');
    message.success(t('shell.accountSecurity.bindEmailSuccess'));
    await loadState();
  } catch (err) {
    actionError.value = err instanceof Error ? err.message : t('shell.accountSecurity.bindEmailFailed');
  } finally {
    bindingEmail.value = false;
  }
}
</script>

<template>
  <NModal
    :show="show"
    preset="card"
    :title="t('shell.accountSecurity.title')"
    style="width: min(540px, 94vw);"
    data-testid="account-security-modal"
    @update:show="v => emit('update:show', v)"
  >
    <div class="security-modal-body">
      <NAlert v-if="actionError" type="error" closable @close="actionError = ''">{{ actionError }}</NAlert>
      <NAlert v-else-if="actionSuccess" type="success" closable @close="actionSuccess = ''">{{ actionSuccess }}</NAlert>

      <section class="security-section">
        <h3 class="security-section-title">{{ t('shell.accountSecurity.overviewHeading') }}</h3>
        <div class="overview-grid">
          <div class="overview-row">
            <span class="overview-label">{{ t('shell.accountSecurity.displayNameLabel') }}</span>
            <span class="overview-value">{{ user?.name || '-' }}</span>
          </div>
          <div class="overview-row">
            <span class="overview-label">{{ t('shell.accountSecurity.emailLabel') }}</span>
            <span class="overview-value">
              <template v-if="user?.email">
                <code class="mono-text">{{ user.email }}</code>
                <NTag size="small" :type="user.emailVerified ? 'success' : 'warning'" round>
                  {{ user.emailVerified ? t('shell.accountSecurity.emailVerifiedBadge') : t('shell.accountSecurity.emailUnverifiedBadge') }}
                </NTag>
              </template>
              <NTag v-else size="small" round>{{ t('shell.accountSecurity.emailUnbound') }}</NTag>
            </span>
          </div>
          <div v-if="user?.phone" class="overview-row">
            <span class="overview-label">{{ t('shell.accountSecurity.phoneLabel') }}</span>
            <span class="overview-value"><code class="mono-text">{{ user.phone }}</code></span>
          </div>
          <div class="overview-row">
            <span class="overview-label">{{ t('shell.accountSecurity.passwordLabel') }}</span>
            <span class="overview-value">
              <NTag size="small" :type="hasPassword ? 'success' : 'default'" round>
                {{ hasPassword ? t('shell.accountSecurity.passwordSet') : t('shell.accountSecurity.passwordUnset') }}
              </NTag>
            </span>
          </div>
        </div>
      </section>

      <section v-if="canManagePassword" class="security-section" data-testid="account-security-password-section">
        <div class="security-section-head">
          <div>
            <h3 class="security-section-title">{{ t('shell.accountSecurity.passwordHeading') }}</h3>
            <p class="security-section-desc">
              {{ hasPassword ? t('shell.accountSecurity.changePasswordDesc') : t('shell.accountSecurity.setPasswordDesc') }}
            </p>
          </div>
          <NTag size="small" :type="hasPassword ? 'success' : 'default'" round>
            {{ hasPassword ? t('shell.accountSecurity.passwordSet') : t('shell.accountSecurity.passwordUnset') }}
          </NTag>
        </div>

        <div v-if="!showPasswordForm" class="wechat-unbound-row">
          <p class="security-hint">
            {{ hasPassword ? t('shell.accountSecurity.changePasswordHint') : t('shell.accountSecurity.setPasswordHint') }}
          </p>
          <NButton
            type="primary"
            size="small"
            data-testid="account-password-open-btn"
            @click="openPasswordForm"
          >
            {{ hasPassword ? t('shell.accountSecurity.changePasswordAction') : t('shell.accountSecurity.setPasswordAction') }}
          </NButton>
        </div>

        <NForm
          v-else
          id="kiko-change-password-form"
          ref="passwordFormRef"
          :model="passwordForm"
          :rules="passwordRules"
          label-placement="top"
          :show-require-mark="false"
          @submit.prevent="handleChangePassword"
        >
          <input
            v-if="accountEmail"
            type="email"
            name="username"
            autocomplete="username"
            :value="accountEmail"
            readonly
            tabindex="-1"
            aria-hidden="true"
            class="sr-only"
          />
          <NFormItem v-if="hasPassword" :label="t('shell.accountSecurity.currentPasswordLabel')" path="currentPassword">
            <NInput
              v-model:value="passwordForm.currentPassword"
              :readonly="changingPassword"
              type="password"
              show-password-on="click"
              :placeholder="t('shell.accountSecurity.currentPasswordPlaceholder')"
              :input-props="{ id: 'kiko-change-current-password', name: 'current-password', autocomplete: 'current-password' }"
            />
          </NFormItem>
          <NFormItem
            :label="hasPassword ? t('shell.auth.field.newPassword') : t('shell.auth.field.setPassword')"
            path="newPassword"
          >
            <NInput
              v-model:value="passwordForm.newPassword"
              :readonly="changingPassword"
              type="password"
              show-password-on="click"
              :placeholder="t('shell.auth.placeholder.passwordBytes')"
              :input-props="{ id: 'kiko-change-new-password', name: 'new-password', autocomplete: 'new-password' }"
            />
          </NFormItem>
          <NFormItem :label="t('shell.auth.field.confirmPassword')" path="confirmPassword">
            <NInput
              v-model:value="passwordForm.confirmPassword"
              :readonly="changingPassword"
              type="password"
              show-password-on="click"
              :placeholder="t('shell.auth.placeholder.confirmPassword')"
              :input-props="{ id: 'kiko-change-confirm-password', name: 'confirm-password', autocomplete: 'new-password' }"
            />
          </NFormItem>
          <div class="password-form-actions">
            <NButton
              type="primary"
              attr-type="submit"
              :loading="changingPassword"
              data-testid="account-password-submit"
            >
              {{ hasPassword ? t('shell.accountSecurity.changePasswordSubmit') : t('shell.accountSecurity.setPasswordSubmit') }}
            </NButton>
            <NButton
              attr-type="button"
              :disabled="changingPassword"
              data-testid="account-password-cancel"
              @click="cancelPasswordForm"
            >
              {{ t('common.action.cancel') }}
            </NButton>
          </div>
        </NForm>
      </section>

      <section class="security-section" data-testid="account-security-wechat-section">
        <div class="security-section-head">
          <div>
            <h3 class="security-section-title">{{ t('shell.accountSecurity.wechatHeading') }}</h3>
            <p class="security-section-desc">{{ t('shell.accountSecurity.wechatDesc') }}</p>
          </div>
          <NTag v-if="binding" size="small" :type="binding.bound ? 'success' : 'default'" round>
            {{ binding.bound ? t('shell.accountSecurity.wechatBoundBadge') : t('shell.accountSecurity.wechatUnboundBadge') }}
          </NTag>
        </div>

        <div v-if="loading && !binding" class="security-loading">
          <NSpin size="small" />
          <span>{{ t('shell.accountSecurity.wechatLoading') }}</span>
        </div>

        <NAlert v-else-if="loadError && !binding" type="error">
          {{ loadError }}
          <NButton text size="small" @click="loadState">{{ t('common.action.retry') }}</NButton>
        </NAlert>

        <template v-else-if="binding">
          <template v-if="binding.bound">
            <div class="wechat-bound-card">
              <div class="wechat-bound-identity">
                <img
                  v-if="binding.avatar_url"
                  :src="binding.avatar_url"
                  alt=""
                  class="wechat-bound-avatar"
                  referrerpolicy="no-referrer"
                />
                <span v-else class="wechat-bound-avatar-fallback" aria-hidden="true">
                  {{ (binding.nickname || 'W').slice(0, 1) }}
                </span>
                <div class="wechat-bound-meta">
                  <strong>{{ binding.nickname || t('shell.accountSecurity.wechatBoundFallback') }}</strong>
                  <span v-if="binding.bound_at" class="wechat-bound-time">
                    {{ t('shell.accountSecurity.wechatBoundAt', { time: formatDateTime(binding.bound_at) }) }}
                  </span>
                </div>
              </div>
              <NPopconfirm v-if="binding.can_unbind" @positive-click="handleUnbindWechat">
                <template #trigger>
                  <NButton size="small" type="error" secondary :loading="unbinding" data-testid="account-wechat-unbind-btn">
                    {{ t('shell.accountSecurity.wechatUnbindAction') }}
                  </NButton>
                </template>
                {{ t('shell.accountSecurity.wechatUnbindConfirm') }}
              </NPopconfirm>
              <NButton v-else size="small" secondary disabled data-testid="account-wechat-unbind-btn">
                {{ t('shell.accountSecurity.wechatUnbindAction') }}
              </NButton>
            </div>
            <NAlert v-if="!binding.can_unbind" type="warning" :show-icon="true" data-testid="account-wechat-unbind-guard">
              {{ t('shell.accountSecurity.wechatUnbindGuard') }}
            </NAlert>
          </template>

          <template v-else>
            <template v-if="binding.enabled">
              <div v-if="!showBindQr" class="wechat-unbound-row">
                <p class="security-hint">{{ t('shell.accountSecurity.wechatBindHint') }}</p>
                <NButton type="primary" size="small" data-testid="account-wechat-bind-btn" @click="showBindQr = true; actionError = ''; actionSuccess = ''">
                  {{ t('shell.accountSecurity.wechatBindAction') }}
                </NButton>
              </div>
              <div v-else class="wechat-bind-qr-box">
                <WechatQrPanel
                  purpose="bind"
                  @bound="handleWechatBound"
                  @error="msg => { actionError = msg; }"
                />
                <NButton size="small" quaternary @click="showBindQr = false">
                  {{ t('shell.accountSecurity.wechatCancelBind') }}
                </NButton>
              </div>
            </template>
            <p v-else class="security-hint">{{ t('shell.accountSecurity.wechatDisabledHint') }}</p>
          </template>
        </template>
      </section>

      <section
        v-for="item in socialProviderItems"
        :key="item.provider"
        class="security-section"
        :data-testid="`account-security-${item.provider}-section`"
      >
        <div class="security-section-head">
          <div>
            <h3 class="security-section-title">{{ item.heading }}</h3>
            <p class="security-section-desc">{{ item.desc }}</p>
          </div>
          <NTag size="small" :type="item.data.bound ? 'success' : 'default'" round>
            {{ item.data.bound ? t('shell.accountSecurity.oauthBoundBadge') : t('shell.accountSecurity.oauthUnboundBadge') }}
          </NTag>
        </div>

        <template v-if="item.data.bound">
          <div class="wechat-bound-card">
            <div class="wechat-bound-identity">
              <img
                v-if="item.data.avatar_url"
                :src="item.data.avatar_url"
                alt=""
                class="wechat-bound-avatar"
                referrerpolicy="no-referrer"
              />
              <span
                v-else
                class="wechat-bound-avatar-fallback"
                :class="`social-avatar-fallback--${item.provider}`"
                aria-hidden="true"
              >
                {{ item.avatarFallback }}
              </span>
              <div class="wechat-bound-meta">
                <strong>{{ item.primaryText }}</strong>
                <span v-if="item.secondaryText" class="wechat-bound-time mono-text">{{ item.secondaryText }}</span>
                <span v-if="item.data.bound_at" class="wechat-bound-time">
                  {{ t('shell.accountSecurity.oauthBoundAt', { time: formatDateTime(item.data.bound_at) }) }}
                </span>
              </div>
            </div>
            <NPopconfirm v-if="item.data.can_unbind" @positive-click="handleUnbindSocial(item.provider)">
              <template #trigger>
                <NButton
                  size="small"
                  type="error"
                  secondary
                  :loading="unbindingProvider === item.provider"
                  :disabled="Boolean(bindingProvider) || (Boolean(unbindingProvider) && unbindingProvider !== item.provider)"
                  :data-testid="`account-${item.provider}-unbind-btn`"
                >
                  {{ t('shell.accountSecurity.oauthUnbindAction') }}
                </NButton>
              </template>
              {{ item.unbindConfirm }}
            </NPopconfirm>
            <NButton v-else size="small" secondary disabled :data-testid="`account-${item.provider}-unbind-btn`">
              {{ t('shell.accountSecurity.oauthUnbindAction') }}
            </NButton>
          </div>
          <NAlert v-if="!item.data.can_unbind" type="warning" :show-icon="true" :data-testid="`account-${item.provider}-unbind-guard`">
            {{ item.unbindGuard }}
          </NAlert>
        </template>

        <template v-else>
          <div v-if="item.data.enabled" class="wechat-unbound-row">
            <p class="security-hint">{{ item.bindHint }}</p>
            <NButton
              type="primary"
              size="small"
              :loading="bindingProvider === item.provider"
              :disabled="Boolean(unbindingProvider) || (Boolean(bindingProvider) && bindingProvider !== item.provider)"
              :data-testid="`account-${item.provider}-bind-btn`"
              @click="handleStartSocialBind(item.provider)"
            >
              {{ item.bindAction }}
            </NButton>
          </div>
          <p v-else class="security-hint">{{ item.disabledHint }}</p>
        </template>
      </section>

      <section v-if="(binding || socialBindings) && !hasEmail" class="security-section" data-testid="account-security-bind-email-section">
        <div class="security-section-head">
          <div>
            <h3 class="security-section-title">{{ t('shell.accountSecurity.bindEmailHeading') }}</h3>
            <p class="security-section-desc">{{ t('shell.accountSecurity.bindEmailDesc') }}</p>
          </div>
        </div>
        <NForm
          ref="emailFormRef"
          :model="emailForm"
          :rules="emailRules"
          label-placement="top"
          :show-require-mark="false"
          :disabled="bindingEmail"
          @submit.prevent="handleBindEmail"
        >
          <NFormItem :label="t('shell.auth.field.email')" path="email">
            <NInput
              v-model:value="emailForm.email"
              placeholder="name@company.com"
              :input-props="{ type: 'email', autocomplete: 'email' }"
            />
          </NFormItem>
          <NFormItem
            v-if="showEmailCodeField"
            :label="emailCodeRequired ? t('shell.auth.field.code') : t('shell.accountSecurity.bindEmailCodeOptional')"
            path="code"
          >
            <div class="bind-code-row">
              <NInput
                v-model:value="emailForm.code"
                maxlength="6"
                :placeholder="t('shell.auth.placeholder.codeShort')"
                :input-props="{ inputmode: 'numeric', autocomplete: 'one-time-code' }"
              />
              <NButton
                attr-type="button"
                secondary
                :loading="!!codeRequest"
                :disabled="!isValidEmail(emailForm.email) || codeCountdown > 0 || bindingEmail"
                @click="handleSendBindEmailCode"
              >
                {{ codeCountdown > 0 ? t('shell.auth.code.resendIn', { seconds: codeCountdown }) : hasSentCode ? t('shell.auth.code.resend') : t('shell.auth.code.send') }}
              </NButton>
            </div>
          </NFormItem>
          <NFormItem :label="t('shell.auth.field.setPassword')" path="password">
            <NInput
              v-model:value="emailForm.password"
              type="password"
              show-password-on="click"
              :placeholder="t('shell.auth.placeholder.passwordBytes')"
              :input-props="{ autocomplete: 'new-password' }"
            />
          </NFormItem>
          <NFormItem :label="t('shell.auth.field.confirmPassword')" path="confirmPassword">
            <NInput
              v-model:value="emailForm.confirmPassword"
              type="password"
              show-password-on="click"
              :placeholder="t('shell.auth.placeholder.confirmPassword')"
              :input-props="{ autocomplete: 'new-password' }"
            />
          </NFormItem>
          <NButton type="primary" attr-type="submit" :loading="bindingEmail" data-testid="account-bind-email-submit">
            {{ t('shell.accountSecurity.bindEmailSubmit') }}
          </NButton>
        </NForm>
      </section>
    </div>

    <template #footer>
      <div class="security-modal-footer">
        <NButton @click="emit('update:show', false)">{{ t('shell.accountSecurity.close') }}</NButton>
      </div>
    </template>
  </NModal>
</template>

<style scoped>
.security-modal-body {
  display: flex;
  flex-direction: column;
  gap: 16px;
}
.security-section {
  display: flex;
  flex-direction: column;
  gap: 10px;
  padding: 14px;
  border-radius: var(--id-radius-md);
  border: 1px solid var(--id-border-subtle);
  background: var(--id-bg-canvas);
}
.security-section-head {
  display: flex;
  align-items: flex-start;
  justify-content: space-between;
  gap: 12px;
}
.security-section-title {
  margin: 0;
  font-size: 14px;
  font-weight: 600;
  color: var(--id-text-primary);
}
.security-section-desc {
  margin: 4px 0 0;
  font-size: 12.5px;
  line-height: 1.5;
  color: var(--id-text-secondary);
}
.overview-grid {
  display: flex;
  flex-direction: column;
  gap: 8px;
}
.overview-row {
  display: flex;
  align-items: center;
  justify-content: space-between;
  gap: 12px;
  font-size: 13px;
}
.overview-label {
  color: var(--id-text-muted);
  flex-shrink: 0;
}
.overview-value {
  display: inline-flex;
  align-items: center;
  gap: 6px;
  color: var(--id-text-primary);
  min-width: 0;
  flex-wrap: wrap;
  justify-content: flex-end;
}
.mono-text {
  font-family: var(--id-font-mono);
  font-size: 12.5px;
}
.security-loading {
  display: flex;
  align-items: center;
  gap: 8px;
  font-size: 13px;
  color: var(--id-text-secondary);
}
.security-hint {
  margin: 0;
  font-size: 12.5px;
  line-height: 1.5;
  color: var(--id-text-secondary);
}
.wechat-bound-card {
  display: flex;
  align-items: center;
  justify-content: space-between;
  gap: 12px;
  flex-wrap: wrap;
  padding: 10px 12px;
  border-radius: var(--id-radius-md);
  background: var(--id-bg-surface);
  border: 1px solid var(--id-border-subtle);
}
.wechat-bound-identity {
  display: flex;
  align-items: center;
  gap: 10px;
  min-width: 0;
}
.wechat-bound-avatar,
.wechat-bound-avatar-fallback {
  width: 36px;
  height: 36px;
  border-radius: 50%;
  flex-shrink: 0;
  object-fit: cover;
}
.wechat-bound-avatar-fallback {
  display: inline-flex;
  align-items: center;
  justify-content: center;
  background: #07c160;
  color: #ffffff;
  font-weight: 600;
  font-size: 14px;
}
.social-avatar-fallback--google {
  background: #4285f4;
}
.social-avatar-fallback--github {
  background: #24292f;
}
.wechat-bound-meta {
  display: flex;
  flex-direction: column;
  gap: 2px;
  min-width: 0;
}
.wechat-bound-meta strong {
  font-size: 13.5px;
  color: var(--id-text-primary);
}
.wechat-bound-time {
  font-size: 12px;
  color: var(--id-text-muted);
}
.wechat-unbound-row {
  display: flex;
  align-items: center;
  justify-content: space-between;
  gap: 12px;
  flex-wrap: wrap;
}
.wechat-bind-qr-box {
  display: flex;
  flex-direction: column;
  align-items: center;
  gap: 8px;
}
.bind-code-row {
  display: flex;
  align-items: center;
  gap: 8px;
  width: 100%;
}
.bind-code-row :deep(.n-input) {
  flex: 1;
  min-width: 0;
}
.password-form-actions {
  display: flex;
  align-items: center;
  gap: 8px;
  flex-wrap: wrap;
}
.sr-only {
  position: absolute;
  width: 1px;
  height: 1px;
  padding: 0;
  margin: -1px;
  overflow: hidden;
  clip: rect(0, 0, 0, 0);
  white-space: nowrap;
  border: 0;
}
.security-modal-footer {
  display: flex;
  justify-content: flex-end;
}
</style>
