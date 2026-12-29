<script setup lang="ts">
import { computed, onMounted, onUnmounted, ref } from 'vue';
import { NAlert, NButton, NModal } from 'naive-ui';
import { referralsApi, referralSettingsChanged } from '../api/referrals';
import { useI18n } from '../i18n';

const { t } = useI18n();

defineProps<{ muted?: boolean }>();

const enabled = ref(false), open = ref(false), loading = ref(false);
const code = ref(''), error = ref(''), notice = ref('');
const linkInput = ref<HTMLTextAreaElement>();
const url = computed(() => code.value ? new URL(`/r/${code.value}`, location.origin).href : '');
let active = true;
let refreshRequest: AbortController | undefined;
let refreshPending = false;

async function refresh() {
  // A read racing first-time creation can still return an empty code.
  if (loading.value) {
    refreshPending = true;
    return;
  }
  refreshRequest?.abort();
  const request = refreshRequest = new AbortController();
  try {
    const result = await referralsApi.link({ signal: request.signal });
    if (!active || request.signal.aborted) return;
    enabled.value = result.enabled;
    code.value = result.code || '';
    if (!enabled.value) open.value = false;
  } catch {
    // This optional feature must not block the workbench.
  }
}
function onVisibility() {
  if (!document.hidden) void refresh();
}
async function showInvite() {
  open.value = true;
  error.value = notice.value = '';
  if (loading.value) return;
  refreshRequest?.abort();
  loading.value = true;
  try {
    const result = await referralsApi.create();
    if (!active) return;
    enabled.value = result.enabled;
    code.value = result.code || '';
    if (!result.enabled) open.value = false;
  } catch (e) {
    if (active) error.value = e instanceof Error ? e.message : t('shell.referral.createFailed');
  } finally {
    loading.value = false;
    if (active && refreshPending) {
      refreshPending = false;
      void refresh();
    }
  }
}
async function copyInvite() {
  if (!url.value) return;
  try {
    await navigator.clipboard.writeText(url.value);
    notice.value = t('shell.referral.copied');
  } catch {
    linkInput.value?.focus();
    linkInput.value?.select();
    notice.value = t('shell.referral.manualCopy');
  }
}
onMounted(() => {
  void refresh();
  window.addEventListener(referralSettingsChanged, refresh);
  document.addEventListener('visibilitychange', onVisibility);
});
onUnmounted(() => {
  active = false;
  refreshRequest?.abort();
  window.removeEventListener(referralSettingsChanged, refresh);
  document.removeEventListener('visibilitychange', onVisibility);
});
</script>

<template>
  <button
    v-if="enabled"
    type="button"
    class="referral-trigger"
    :class="{ 'is-muted': muted }"
    :aria-label="t('shell.referral.title')"
    aria-haspopup="dialog"
    :aria-expanded="open"
    :title="t('shell.referral.title')"
    @click="showInvite"
  >
    <span class="referral-trigger-icon" aria-hidden="true">
      <svg
        class="referral-trigger-svg"
        width="14"
        height="14"
        viewBox="0 0 24 24"
        fill="none"
        stroke="currentColor"
        stroke-width="1.7"
        stroke-linecap="round"
        stroke-linejoin="round"
        aria-hidden="true"
      >
        <rect x="3" y="8" width="18" height="4" rx="1" />
        <path d="M12 8v13" />
        <path d="M19 12v7a2 2 0 0 1-2 2H7a2 2 0 0 1-2-2v-7" />
        <path d="M7.5 8a2.5 2.5 0 0 1 0-5A4.8 8 0 0 1 12 8a4.8 8 0 0 1 4.5-5 2.5 2.5 0 0 1 0 5" />
      </svg>
    </span>
    <span class="referral-trigger-label">{{ t('shell.referral.title') }}</span>
    <span class="referral-trigger-reward" aria-hidden="true">+100</span>
  </button>
  <NModal v-model:show="open" preset="card" :title="t('shell.referral.title')" class="referral-invite-dialog"
    style="width: 380px; max-width: calc(100vw - 32px)"
    :header-style="{ padding: '14px 16px 0' }" :content-style="{ padding: '8px 16px 14px' }">
    <div class="referral-details">
      <p>{{ t('shell.referral.rewardPrefix') }}<strong>{{ t('shell.referral.rewardAmount') }}</strong>{{ t('shell.referral.rewardSuffix') }}</p>
      <p>{{ t('shell.referral.desc') }}</p>
      <NAlert v-if="error" type="error">{{ error }} <NButton text @click="showInvite">{{ t('common.action.retry') }}</NButton></NAlert>
      <div v-else class="referral-copy">
        <textarea ref="linkInput" :value="url" rows="2" readonly spellcheck="false"
          :aria-label="t('shell.referral.linkAria')" :placeholder="t('shell.referral.generating')" />
        <NButton size="small" type="primary" :loading="loading" :disabled="!url" @click="copyInvite">{{ t('shell.referral.copyLink') }}</NButton>
      </div>
      <p v-if="notice" role="status">{{ notice }}</p>
    </div>
  </NModal>
</template>

<style scoped>
.referral-trigger {
  display: inline-flex;
  align-items: center;
  gap: 6px;
  flex-shrink: 0;
  height: 34px;
  padding: 0 6px 0 5px;
  border: 1px solid #FCD34D;
  border-radius: var(--id-radius-pill);
  background: linear-gradient(135deg, #FFFBEB 0%, #FEF3C7 100%);
  color: #92400E;
  font: 600 12.5px/1 var(--id-font-sans);
  white-space: nowrap;
  cursor: pointer;
  box-shadow: 0 1px 4px rgba(245, 158, 11, 0.14);
  transition: background 0.15s ease, border-color 0.15s ease, color 0.15s ease, box-shadow 0.15s ease;
}
.referral-trigger:hover {
  background: linear-gradient(135deg, #FEF3C7 0%, #FDE68A 100%);
  border-color: #F59E0B;
}
.referral-trigger:focus-visible {
  outline: 2px solid #D97706;
  outline-offset: 2px;
}
.referral-trigger-icon {
  display: inline-flex;
  align-items: center;
  justify-content: center;
  width: 22px;
  height: 22px;
  flex-shrink: 0;
  border-radius: 50%;
  background: #FFFFFF;
  color: inherit;
  box-shadow: 0 1px 2px rgba(28, 25, 23, 0.06);
}
.referral-trigger-svg {
  display: block;
  width: 14px;
  height: 14px;
  flex-shrink: 0;
}
.referral-trigger-reward {
  display: inline-flex;
  align-items: center;
  padding: 3px 6px;
  border-radius: var(--id-radius-pill);
  background: rgba(245, 158, 11, 0.18);
  color: #92400E;
  font-size: 11px;
  font-weight: 700;
  line-height: 1;
  font-variant-numeric: tabular-nums;
}
.referral-trigger.is-muted {
  background: var(--id-bg-surface);
  border-color: var(--id-border-subtle);
  color: var(--id-text-secondary);
  font-weight: 500;
  box-shadow: var(--id-shadow-xs);
}
.referral-trigger.is-muted:hover {
  background: var(--id-bg-subtle);
  border-color: var(--id-border-strong);
  color: var(--id-text-primary);
}
.referral-trigger.is-muted .referral-trigger-icon {
  background: var(--id-bg-muted);
  box-shadow: none;
}
.referral-trigger.is-muted .referral-trigger-reward {
  background: var(--id-bg-muted);
  color: var(--id-text-secondary);
}
:root[data-theme='dark'] .referral-trigger:not(.is-muted) {
  border-color: rgba(245, 158, 11, 0.36);
  background: linear-gradient(135deg, rgba(245, 158, 11, 0.16) 0%, rgba(217, 119, 6, 0.12) 100%);
  color: #FCD34D;
  box-shadow: 0 1px 4px rgba(0, 0, 0, 0.28);
}
:root[data-theme='dark'] .referral-trigger:not(.is-muted):hover {
  border-color: rgba(251, 191, 36, 0.54);
  background: linear-gradient(135deg, rgba(245, 158, 11, 0.24) 0%, rgba(217, 119, 6, 0.18) 100%);
}
:root[data-theme='dark'] .referral-trigger:not(.is-muted):focus-visible {
  outline-color: #FBBF24;
}
:root[data-theme='dark'] .referral-trigger:not(.is-muted) .referral-trigger-icon {
  background: rgba(245, 158, 11, 0.2);
  box-shadow: none;
}
:root[data-theme='dark'] .referral-trigger:not(.is-muted) .referral-trigger-reward {
  background: rgba(245, 158, 11, 0.22);
  color: #FDE68A;
}
@media (max-width: 760px) {
  .referral-trigger {
    height: 30px;
    gap: 5px;
    padding: 0 5px 0 4px;
  }
  .referral-trigger-label { display: none; }
}

.referral-details, .referral-copy { display: grid; gap: 6px; }
.referral-details p { margin: 0; }
.referral-copy .n-button { justify-self: end; }
.referral-copy textarea {
  box-sizing: border-box;
  width: 100%;
  min-width: 0;
  resize: none;
  overflow-wrap: anywhere;
  font-size: 12px;
  line-height: 1.3;
  border: 1px solid var(--n-border-color, #d9d9df);
  color: inherit;
  background: transparent;
  border-radius: 6px;
  padding: 5px 8px;
}
</style>
