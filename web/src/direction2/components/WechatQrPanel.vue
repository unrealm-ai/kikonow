<script setup lang="ts">
import { computed, onMounted, onUnmounted, ref } from 'vue';
import { NAlert, NButton, NSpin } from 'naive-ui';
import {
  platformAuth,
  savePendingWechatAttempt,
  type WechatAuthPurpose,
  type WechatAuthStartResponse,
  type WechatBindingStatus,
} from '../api/platform';
import { D2ApiError } from '../api/client';
import type { AuthSessionResponse } from '../types';
import { t } from '../i18n';

const props = withDefaults(defineProps<{
  purpose: WechatAuthPurpose;
  referralCode?: string | undefined;
  agreementsAccepted?: boolean;
  requireAgreements?: boolean;
  disabled?: boolean;
  theme?: 'light' | 'dark' | undefined;
}>(), {
  referralCode: undefined,
  agreementsAccepted: false,
  requireAgreements: false,
  disabled: false,
  theme: undefined,
});

const emit = defineEmits<{
  (e: 'authenticated', session: AuthSessionResponse, isNewUser: boolean): void;
  (e: 'bound', binding: WechatBindingStatus): void;
  (e: 'agreements-required'): void;
  (e: 'error', message: string): void;
}>();

type PanelState = 'loading' | 'ready' | 'completing' | 'awaiting_consent' | 'expired' | 'error';

const state = ref<PanelState>('loading');
const attempt = ref<WechatAuthStartResponse | null>(null);
const localError = ref('');
const remainingSeconds = ref(0);

let activeController: AbortController | undefined;
let pollTimer: ReturnType<typeof setInterval> | undefined;
let countdownTimer: ReturnType<typeof setInterval> | undefined;
let completeInFlight = false;
let unmounted = false;

const formattedRemaining = computed(() => {
  const secs = Math.max(0, remainingSeconds.value);
  const mins = Math.floor(secs / 60);
  const rem = secs % 60;
  return `${String(mins).padStart(2, '0')}:${String(rem).padStart(2, '0')}`;
});

function stopTimers() {
  if (pollTimer) {
    clearInterval(pollTimer);
    pollTimer = undefined;
  }
  if (countdownTimer) {
    clearInterval(countdownTimer);
    countdownTimer = undefined;
  }
}

function abortActive() {
  activeController?.abort();
  activeController = undefined;
}

function startTimers(expiresAt: string, fallbackSeconds: number) {
  stopTimers();
  const parsedExpiry = Date.parse(expiresAt);
  const computeRemaining = () => {
    if (Number.isFinite(parsedExpiry)) {
      return Math.max(0, Math.ceil((parsedExpiry - Date.now()) / 1000));
    }
    return Math.max(0, remainingSeconds.value - 1);
  };
  remainingSeconds.value = Number.isFinite(parsedExpiry)
    ? Math.max(0, Math.ceil((parsedExpiry - Date.now()) / 1000))
    : Math.max(0, fallbackSeconds || 300);

  countdownTimer = setInterval(() => {
    const left = computeRemaining();
    remainingSeconds.value = left;
    if (left <= 0 && (state.value === 'ready' || state.value === 'awaiting_consent')) {
      stopTimers();
      state.value = 'expired';
    }
  }, 1000);

  pollTimer = setInterval(() => {
    if (unmounted || props.disabled || state.value !== 'ready' || completeInFlight) return;
    if (typeof document !== 'undefined' && document.hidden) return;
    void tryComplete(false);
  }, 2000);
}

async function startAttempt() {
  abortActive();
  stopTimers();
  completeInFlight = false;
  attempt.value = null;
  localError.value = '';
  state.value = 'loading';

  const controller = new AbortController();
  activeController = controller;
  try {
    const res = await platformAuth.startWechatAuth({
      purpose: props.purpose,
      ...(props.purpose === 'login' && props.referralCode ? { referral_code: props.referralCode } : {}),
    }, controller.signal);
    if (unmounted || controller.signal.aborted) return;
    attempt.value = res;
    state.value = 'ready';
    startTimers(res.expires_at, res.expires_in);
  } catch (err) {
    if (unmounted || controller.signal.aborted) return;
    const msg = err instanceof Error ? err.message : t('shell.auth.wechat.errorStartFailed');
    localError.value = msg;
    state.value = 'error';
    emit('error', msg);
  }
}

async function tryComplete(explicit: boolean) {
  const current = attempt.value;
  if (!current || completeInFlight || unmounted) return;
  if (explicit && state.value === 'awaiting_consent' && props.requireAgreements && !props.agreementsAccepted) {
    localError.value = t('shell.auth.validation.agreementsRequired');
    emit('agreements-required');
    return;
  }

  completeInFlight = true;
  if (explicit) {
    state.value = 'completing';
    localError.value = '';
  }

  const controller = new AbortController();
  activeController = controller;
  try {
    const res = await platformAuth.completeWechatAuth({
      attempt_id: current.attempt_id,
      attempt_secret: current.attempt_secret,
      ...(props.agreementsAccepted ? { agreements_accepted: true } : {}),
    }, controller.signal);
    if (unmounted || controller.signal.aborted) return;
    if (res.status === 'pending') {
      if (explicit) state.value = 'ready';
      return;
    }
    stopTimers();
    if (res.purpose === 'bind') {
      emit('bound', res.binding);
    } else {
      emit('authenticated', res.session, res.is_new_user);
    }
  } catch (err) {
    if (unmounted || controller.signal.aborted) return;
    if (err instanceof D2ApiError) {
      if (err.code === 'agreements_acceptance_required') {
        state.value = 'awaiting_consent';
        localError.value = '';
        emit('agreements-required');
        return;
      }
      if (err.status === 410 || err.status === 404 || err.code === 'wechat_attempt_expired' || err.code === 'oauth_client_changed') {
        stopTimers();
        state.value = 'expired';
        localError.value = err.message;
        return;
      }
      stopTimers();
      state.value = 'error';
      localError.value = err.message;
      emit('error', err.message);
      return;
    }
    if (explicit) {
      const msg = err instanceof Error ? err.message : t('shell.auth.wechat.errorCompleteFailed');
      stopTimers();
      state.value = 'error';
      localError.value = msg;
      emit('error', msg);
    }
  } finally {
    completeInFlight = false;
  }
}

function handleWindowMessage(event: MessageEvent) {
  if (typeof window === 'undefined' || event.origin !== window.location.origin) return;
  const data = event.data as { type?: unknown; attempt_id?: unknown; ok?: unknown; error_code?: unknown } | null;
  if (!data || data.type !== 'kiko:wechat-auth-callback') return;
  if (!attempt.value || data.attempt_id !== attempt.value.attempt_id) return;
  if (data.ok === true) {
    void tryComplete(true);
  } else {
    stopTimers();
    state.value = 'error';
    localError.value = t('shell.auth.wechat.errorCancelled');
    emit('error', localError.value);
  }
}

function openTopLevelAuthorize() {
  if (!attempt.value || props.purpose !== 'login' || typeof window === 'undefined') return;
  savePendingWechatAttempt(attempt.value.attempt_id, attempt.value.attempt_secret);
  window.location.assign(attempt.value.authorize_url);
}

onMounted(() => {
  if (typeof window !== 'undefined') {
    window.addEventListener('message', handleWindowMessage);
  }
  void startAttempt();
});

onUnmounted(() => {
  unmounted = true;
  abortActive();
  stopTimers();
  if (typeof window !== 'undefined') {
    window.removeEventListener('message', handleWindowMessage);
  }
});

defineExpose({ refresh: startAttempt });
</script>

<template>
  <div class="wechat-qr-panel" :class="{ 'is-dark': theme === 'dark' }" data-testid="wechat-qr-panel">
    <div v-if="state === 'awaiting_consent'" class="wechat-consent-box" data-testid="wechat-qr-consent-box">
      <NAlert type="success" :show-icon="true">
        {{ t('shell.auth.wechat.consentPending') }}
      </NAlert>
      <NAlert v-if="localError" type="warning" :show-icon="true">
        {{ localError }}
      </NAlert>
      <NButton
        type="primary"
        size="large"
        block
        :disabled="disabled"
        data-testid="wechat-consent-confirm-btn"
        @click="tryComplete(true)"
      >
        {{ t('shell.auth.wechat.consentConfirm') }}
      </NButton>
    </div>

    <div v-else class="wechat-qr-stage">
      <div class="wechat-qr-frame">
        <div v-if="state === 'loading' || state === 'completing'" class="wechat-qr-overlay">
          <NSpin size="medium" />
          <span class="wechat-qr-overlay-text">
            {{ state === 'completing' ? t('shell.auth.wechat.completing') : t('shell.auth.wechat.loading') }}
          </span>
        </div>

        <iframe
          v-else-if="attempt && (state === 'ready' || state === 'expired')"
          :src="attempt.qr_url"
          :title="t('shell.auth.wechat.iframeTitle')"
          class="wechat-qr-iframe"
          referrerpolicy="no-referrer"
          data-testid="wechat-qr-iframe"
        />

        <div v-if="state === 'expired'" class="wechat-qr-overlay wechat-qr-overlay--mask" data-testid="wechat-qr-expired">
          <p class="wechat-qr-overlay-text">{{ localError || t('shell.auth.wechat.expired') }}</p>
          <NButton type="primary" size="small" :disabled="disabled" data-testid="wechat-qr-refresh-btn" @click="startAttempt">
            {{ t('shell.auth.wechat.refresh') }}
          </NButton>
        </div>

        <div v-else-if="state === 'error'" class="wechat-qr-overlay" data-testid="wechat-qr-error">
          <p class="wechat-qr-overlay-text wechat-qr-overlay-text--err">{{ localError || t('shell.auth.wechat.errorStartFailed') }}</p>
          <NButton type="primary" size="small" :disabled="disabled" data-testid="wechat-qr-retry-btn" @click="startAttempt">
            {{ t('shell.auth.wechat.refresh') }}
          </NButton>
        </div>
      </div>

      <div class="wechat-qr-meta">
        <span v-if="state === 'ready'" class="wechat-qr-status">
          {{ t('shell.auth.wechat.waiting') }}
          <span v-if="remainingSeconds > 0" class="wechat-qr-ttl tabular-num">
            · {{ t('shell.auth.wechat.expiresIn', { time: formattedRemaining }) }}
          </span>
        </span>
        <div class="wechat-qr-actions">
          <button
            type="button"
            class="wechat-link-btn"
            :disabled="disabled || state === 'loading' || state === 'completing'"
            @click="startAttempt"
          >
            {{ t('shell.auth.wechat.refresh') }}
          </button>
          <button
            v-if="purpose === 'login' && attempt && state === 'ready'"
            type="button"
            class="wechat-link-btn"
            :disabled="disabled"
            data-testid="wechat-fallback-authorize-btn"
            @click="openTopLevelAuthorize"
          >
            {{ t('shell.auth.wechat.openFallback') }}
          </button>
        </div>
      </div>
    </div>
  </div>
</template>

<style scoped>
.wechat-qr-panel {
  display: flex;
  flex-direction: column;
  align-items: center;
  gap: 10px;
  width: 100%;
}
.wechat-consent-box {
  width: 100%;
  display: flex;
  flex-direction: column;
  gap: 12px;
  padding: 8px 0;
}
.wechat-qr-stage {
  display: flex;
  flex-direction: column;
  align-items: center;
  gap: 10px;
  width: 100%;
}
.wechat-qr-frame {
  position: relative;
  width: min(304px, 100%);
  height: 360px;
  border-radius: 14px;
  background: #ffffff;
  border: 1px solid var(--id-border-subtle);
  overflow: hidden;
  display: flex;
  align-items: center;
  justify-content: center;
}
.wechat-qr-iframe {
  width: 300px;
  height: 390px;
  border: 0;
  background: #ffffff;
  display: block;
}
.wechat-qr-overlay {
  position: absolute;
  inset: 0;
  display: flex;
  flex-direction: column;
  align-items: center;
  justify-content: center;
  gap: 12px;
  padding: 20px;
  text-align: center;
  background: #ffffff;
  color: #1f2937;
}
.wechat-qr-overlay--mask {
  background: rgba(255, 255, 255, 0.94);
  backdrop-filter: blur(2px);
}
.wechat-qr-overlay-text {
  margin: 0;
  font-size: 13px;
  line-height: 1.5;
  color: #4b5563;
}
.wechat-qr-overlay-text--err {
  color: #dc2626;
}
.wechat-qr-meta {
  display: flex;
  flex-direction: column;
  align-items: center;
  gap: 6px;
  text-align: center;
}
.wechat-qr-status {
  font-size: 12.5px;
  color: var(--id-text-secondary);
}
.wechat-qr-ttl {
  color: var(--id-text-muted);
}
.wechat-qr-actions {
  display: flex;
  align-items: center;
  justify-content: center;
  flex-wrap: wrap;
  gap: 14px;
}
.wechat-link-btn {
  appearance: none;
  border: 0;
  background: transparent;
  padding: 0;
  font: inherit;
  font-size: 12.5px;
  font-weight: 500;
  color: var(--id-accent-primary);
  cursor: pointer;
}
.wechat-link-btn:hover:not(:disabled) {
  color: var(--id-accent-primary-hover);
  text-decoration: underline;
}
.wechat-link-btn:disabled {
  opacity: 0.45;
  cursor: not-allowed;
}
</style>
