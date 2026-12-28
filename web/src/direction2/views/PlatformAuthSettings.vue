<script setup lang="ts">
import { computed, ref } from 'vue';
import { NTag } from 'naive-ui';
import PlatformMailSettings from './PlatformMailSettings.vue';
import PlatformSmsSettings from './PlatformSmsSettings.vue';
import PlatformWechatLoginSettings from './PlatformWechatLoginSettings.vue';
import PlatformSocialLoginSettings from './PlatformSocialLoginSettings.vue';
import { t } from '../i18n';

export type AuthProviderTab = 'mail' | 'sms' | 'wechat' | 'google' | 'github';

const activeTab = ref<AuthProviderTab>('mail');
const mailEditor = ref<InstanceType<typeof PlatformMailSettings>>();
const smsEditor = ref<InstanceType<typeof PlatformSmsSettings>>();
const wechatEditor = ref<InstanceType<typeof PlatformWechatLoginSettings>>();
const googleEditor = ref<InstanceType<typeof PlatformSocialLoginSettings>>();
const githubEditor = ref<InstanceType<typeof PlatformSocialLoginSettings>>();

const dirty = computed(() =>
  mailEditor.value?.dirty === true ||
  smsEditor.value?.dirty === true ||
  wechatEditor.value?.dirty === true ||
  googleEditor.value?.dirty === true ||
  githubEditor.value?.dirty === true,
);

const providerCards = computed(() => [
  {
    key: 'mail' as const,
    label: t('settings.authMethods.providerMail'),
    hint: t('settings.authMethods.providerMailHint'),
    enabled: mailEditor.value?.snapshot?.enabled === true,
    alwaysAvailable: true,
    statusLabel: mailEditor.value?.snapshot?.enabled
      ? (mailEditor.value.snapshot.registration_verification_required
          ? t('settings.authMethods.statusMailVerifyRequired')
          : t('settings.authMethods.statusMailCodeEnabled'))
      : t('settings.authMethods.statusPasswordDefault'),
    dirty: mailEditor.value?.dirty === true,
  },
  {
    key: 'sms' as const,
    label: t('settings.authMethods.providerSms'),
    hint: t('settings.authMethods.providerSmsHint'),
    enabled: smsEditor.value?.snapshot?.enabled === true,
    alwaysAvailable: false,
    statusLabel: smsEditor.value?.snapshot?.enabled
      ? t('settings.authMethods.statusEnabled')
      : t('settings.authMethods.statusDisabled'),
    dirty: smsEditor.value?.dirty === true,
  },
  {
    key: 'wechat' as const,
    label: t('settings.authMethods.providerWechat'),
    hint: t('settings.authMethods.providerWechatHint'),
    enabled: wechatEditor.value?.snapshot?.enabled === true,
    alwaysAvailable: false,
    statusLabel: wechatEditor.value?.snapshot?.enabled
      ? t('settings.authMethods.statusEnabled')
      : t('settings.authMethods.statusDisabled'),
    dirty: wechatEditor.value?.dirty === true,
  },
  {
    key: 'google' as const,
    label: t('settings.authMethods.providerGoogle'),
    hint: t('settings.authMethods.providerGoogleHint'),
    enabled: googleEditor.value?.snapshot?.enabled === true,
    alwaysAvailable: false,
    statusLabel: googleEditor.value?.snapshot?.enabled
      ? t('settings.authMethods.statusEnabled')
      : t('settings.authMethods.statusDisabled'),
    dirty: googleEditor.value?.dirty === true,
  },
  {
    key: 'github' as const,
    label: t('settings.authMethods.providerGithub'),
    hint: t('settings.authMethods.providerGithubHint'),
    enabled: githubEditor.value?.snapshot?.enabled === true,
    alwaysAvailable: false,
    statusLabel: githubEditor.value?.snapshot?.enabled
      ? t('settings.authMethods.statusEnabled')
      : t('settings.authMethods.statusDisabled'),
    dirty: githubEditor.value?.dirty === true,
  },
]);

function selectTab(key: AuthProviderTab) {
  activeTab.value = key;
}

async function save(): Promise<boolean> {
  const entries: Array<{ key: AuthProviderTab; editor: { dirty?: boolean; save: () => Promise<boolean> } | undefined }> = [
    { key: 'mail', editor: mailEditor.value },
    { key: 'sms', editor: smsEditor.value },
    { key: 'wechat', editor: wechatEditor.value },
    { key: 'google', editor: googleEditor.value },
    { key: 'github', editor: githubEditor.value },
  ];
  for (const entry of entries) {
    if (entry.editor?.dirty && !(await entry.editor.save())) {
      activeTab.value = entry.key;
      return false;
    }
  }
  return true;
}

function discard() {
  mailEditor.value?.discard();
  smsEditor.value?.discard();
  wechatEditor.value?.discard();
  googleEditor.value?.discard();
  githubEditor.value?.discard();
}

defineExpose({ dirty, save, discard, selectTab, activeTab });
</script>

<template>
  <section class="auth-settings-page" :aria-label="t('settings.authMethods.ariaLabel')" data-testid="platform-auth-settings">
    <div class="auth-overview-card">
      <div class="auth-overview-head">
        <div>
          <h2>{{ t('settings.authMethods.title') }}</h2>
          <p class="auth-overview-desc">{{ t('settings.authMethods.desc') }}</p>
        </div>
      </div>

      <div class="auth-provider-grid" role="tablist" :aria-label="t('settings.authMethods.navAria')">
        <button
          v-for="item in providerCards"
          :key="item.key"
          type="button"
          role="tab"
          class="auth-provider-tile"
          :class="{ 'is-active': activeTab === item.key, 'has-unsaved': item.dirty }"
          :aria-selected="activeTab === item.key"
          :data-testid="`auth-provider-tab-${item.key}`"
          @click="selectTab(item.key)"
        >
          <div class="auth-provider-tile-top">
            <span class="auth-provider-icon" :class="`auth-provider-icon--${item.key}`" aria-hidden="true">
              <svg v-if="item.key === 'mail'" width="18" height="18" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="1.9" stroke-linecap="round" stroke-linejoin="round">
                <rect x="3" y="5" width="18" height="14" rx="2.5" />
                <path d="m4 7 8 6 8-6" />
              </svg>
              <svg v-else-if="item.key === 'sms'" width="18" height="18" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="1.9" stroke-linecap="round" stroke-linejoin="round">
                <rect x="6" y="2.5" width="12" height="19" rx="2.5" />
                <path d="M10.5 18h3" />
              </svg>
              <svg v-else-if="item.key === 'wechat'" width="18" height="18" viewBox="0 0 24 24">
                <path fill="#07C160" d="M8.69 3C4.44 3 1 5.93 1 9.55c0 2.04 1.12 3.86 2.86 5.06l-.72 2.2 2.52-1.26c.94.28 1.96.44 3.03.44.33 0 .66-.02.98-.05a5.8 5.8 0 0 1-.27-1.76c0-3.38 3.1-6.12 6.93-6.12.23 0 .45.01.67.03C16.22 5.13 12.8 3 8.69 3Zm-2.5 4.02a1.02 1.02 0 1 1 0 2.04 1.02 1.02 0 0 1 0-2.04Zm5.06 0a1.02 1.02 0 1 1 0 2.04 1.02 1.02 0 0 1 0-2.04Z" />
                <path fill="#07C160" d="M16.33 9.2c-3.48 0-6.3 2.38-6.3 5.31 0 2.93 2.82 5.31 6.3 5.31.83 0 1.62-.13 2.35-.38l2.06 1.03-.58-1.78c1.49-.97 2.47-2.48 2.47-4.18 0-2.93-2.82-5.31-6.3-5.31Zm-2.1 3.35a.86.86 0 1 1 0 1.72.86.86 0 0 1 0-1.72Zm4.2 0a.86.86 0 1 1 0 1.72.86.86 0 0 1 0-1.72Z" />
              </svg>
              <svg v-else-if="item.key === 'google'" width="18" height="18" viewBox="0 0 24 24">
                <path fill="#4285F4" d="M23.49 12.27c0-.79-.07-1.54-.2-2.27H12v4.3h6.46a5.52 5.52 0 0 1-2.4 3.62v3h3.88c2.27-2.09 3.55-5.17 3.55-8.65Z" />
                <path fill="#34A853" d="M12 24c3.24 0 5.95-1.07 7.94-2.91l-3.88-3c-1.07.72-2.44 1.15-4.06 1.15-3.12 0-5.77-2.11-6.72-4.95H1.28v3.11A12 12 0 0 0 12 24Z" />
                <path fill="#FBBC05" d="M5.28 14.29A7.2 7.2 0 0 1 4.9 12c0-.8.14-1.57.38-2.29V6.6H1.28A12 12 0 0 0 0 12c0 1.94.46 3.77 1.28 5.4l4-3.11Z" />
                <path fill="#EA4335" d="M12 4.75c1.76 0 3.34.61 4.58 1.8l3.44-3.44C17.95 1.19 15.24 0 12 0A12 12 0 0 0 1.28 6.6l4 3.11C6.23 6.86 8.88 4.75 12 4.75Z" />
              </svg>
              <svg v-else width="18" height="18" viewBox="0 0 24 24" fill="currentColor">
                <path fill-rule="evenodd" clip-rule="evenodd" d="M12 2C6.48 2 2 6.58 2 12.26c0 4.54 2.87 8.39 6.84 9.75.5.09.68-.22.68-.49 0-.24-.01-.88-.01-1.73-2.78.62-3.37-1.37-3.37-1.37-.45-1.18-1.11-1.49-1.11-1.49-.91-.64.07-.63.07-.63 1 .07 1.53 1.06 1.53 1.06.89 1.57 2.34 1.12 2.91.85.09-.66.35-1.12.63-1.38-2.22-.26-4.56-1.14-4.56-5.08 0-1.12.39-2.04 1.03-2.76-.1-.26-.45-1.31.1-2.72 0 0 .84-.28 2.75 1.05A9.35 9.35 0 0 1 12 6.84c.85 0 1.71.12 2.51.35 1.91-1.33 2.75-1.05 2.75-1.05.55 1.41.2 2.46.1 2.72.64.72 1.03 1.64 1.03 2.76 0 3.95-2.34 4.82-4.57 5.07.36.32.68.94.68 1.9 0 1.37-.01 2.48-.01 2.82 0 .27.18.59.69.49A10.26 10.26 0 0 0 22 12.26C22 6.58 17.52 2 12 2Z" />
              </svg>
            </span>
            <NTag size="small" round :type="item.enabled || item.alwaysAvailable ? 'success' : 'default'">
              {{ item.statusLabel }}
            </NTag>
          </div>
          <div class="auth-provider-tile-text">
            <strong>{{ item.label }}</strong>
            <span>{{ item.hint }}</span>
          </div>
        </button>
      </div>
    </div>

    <div class="auth-provider-panel">
      <PlatformMailSettings v-show="activeTab === 'mail'" ref="mailEditor" />
      <PlatformSmsSettings v-show="activeTab === 'sms'" ref="smsEditor" />
      <PlatformWechatLoginSettings v-show="activeTab === 'wechat'" ref="wechatEditor" />
      <PlatformSocialLoginSettings v-show="activeTab === 'google'" ref="googleEditor" provider="google" />
      <PlatformSocialLoginSettings v-show="activeTab === 'github'" ref="githubEditor" provider="github" />
    </div>
  </section>
</template>

<style scoped>
.auth-settings-page {
  display: flex;
  flex-direction: column;
  gap: 14px;
  width: 100%;
  max-width: 920px;
}
.auth-overview-card {
  display: flex;
  flex-direction: column;
  gap: 14px;
  padding: 16px;
  border-radius: var(--id-radius-lg);
  border: 1px solid var(--id-border-subtle);
  background: var(--id-bg-surface);
}
.auth-overview-head h2 {
  margin: 0;
  font-size: 16px;
  font-weight: 600;
  color: var(--id-text-primary);
}
.auth-overview-desc {
  margin: 4px 0 0;
  font-size: 13px;
  line-height: 1.5;
  color: var(--id-text-secondary);
}
.auth-provider-grid {
  display: grid;
  grid-template-columns: repeat(auto-fit, minmax(156px, 1fr));
  gap: 10px;
}
.auth-provider-tile {
  position: relative;
  display: flex;
  flex-direction: column;
  gap: 10px;
  padding: 12px;
  text-align: left;
  border-radius: var(--id-radius-md);
  border: 1px solid var(--id-border-subtle);
  background: var(--id-bg-canvas);
  color: var(--id-text-primary);
  cursor: pointer;
  transition: border-color 0.16s ease, background-color 0.16s ease, box-shadow 0.16s ease;
}
.auth-provider-tile:hover {
  border-color: var(--id-border-strong);
  background: var(--id-bg-subtle);
}
.auth-provider-tile.is-active {
  border-color: var(--id-brand-primary, #0a835c);
  background: var(--id-bg-surface);
  box-shadow: 0 0 0 1px var(--id-brand-primary, #0a835c);
}
.auth-provider-tile.has-unsaved::after {
  content: '';
  position: absolute;
  top: 7px;
  right: 7px;
  width: 7px;
  height: 7px;
  border-radius: 50%;
  background: var(--id-status-warning-dot);
}
.auth-provider-tile-top {
  display: flex;
  align-items: center;
  justify-content: space-between;
  gap: 8px;
}
.auth-provider-icon {
  width: 32px;
  height: 32px;
  border-radius: var(--id-radius-sm);
  display: inline-flex;
  align-items: center;
  justify-content: center;
  background: var(--id-bg-surface);
  border: 1px solid var(--id-border-subtle);
  color: var(--id-text-primary);
  flex-shrink: 0;
}
.auth-provider-tile-text {
  display: flex;
  flex-direction: column;
  gap: 2px;
  min-width: 0;
}
.auth-provider-tile-text strong {
  font-size: 13.5px;
  font-weight: 600;
  color: var(--id-text-primary);
}
.auth-provider-tile-text span {
  font-size: 12px;
  line-height: 1.4;
  color: var(--id-text-muted);
}
.auth-provider-panel {
  width: 100%;
}
</style>
