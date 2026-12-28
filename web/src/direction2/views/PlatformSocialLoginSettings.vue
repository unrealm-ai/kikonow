<script setup lang="ts">
import { computed, onMounted, onUnmounted, ref } from 'vue';
import { NAlert, NButton, NCheckbox, NForm, NFormItem, NInput, NTag } from 'naive-ui';
import {
  platformSettings,
  type SocialOAuthApp,
  type SocialOAuthProvider,
  type SocialOAuthWrite,
} from '../api/platform-settings';
import { useVersionedPlatformSettings } from '../composables/useVersionedPlatformSettings';
import { copyText } from '../utils/clipboard';
import { t } from '../i18n';

const props = defineProps<{
  provider: SocialOAuthProvider;
}>();

interface Draft {
  enabled: boolean;
  clientId: string;
  clientSecret: string;
  clearSecret: boolean;
}

const keyPrefix = computed(() => props.provider === 'google' ? 'settings.googleLogin' : 'settings.githubLogin');
const idPrefix = computed(() => props.provider === 'google' ? 'platform-google-auth' : 'platform-github-auth');
const clientIdPlaceholder = computed(() =>
  props.provider === 'google'
    ? '1234567890-xxxxxxxx.apps.googleusercontent.com'
    : 'Ov23li...',
);

function candidate(d: Draft, s: SocialOAuthApp): SocialOAuthWrite {
  const clientId = d.clientId.trim();
  return {
    expected_version: s.version,
    enabled: d.enabled,
    ...(clientId !== s.client_id ? { client_id: clientId } : {}),
    ...(d.clientSecret ? { client_secret: d.clientSecret } : {}),
    ...(d.clearSecret ? { clear_client_secret: true } : {}),
  };
}

const editor = useVersionedPlatformSettings<SocialOAuthApp, Draft>({
  read: signal => props.provider === 'google'
    ? platformSettings.googleAuth(signal)
    : platformSettings.githubAuth(signal),
  write: (d, s, signal) => props.provider === 'google'
    ? platformSettings.saveGoogleAuth(candidate(d, s), signal)
    : platformSettings.saveGithubAuth(candidate(d, s), signal),
  toDraft: s => ({ enabled: s.enabled, clientId: s.client_id, clientSecret: '', clearSecret: false }),
  validate(d, s) {
    if (d.clearSecret && (d.enabled || d.clientSecret)) return t(`${keyPrefix.value}.errorClearRequiresDisable`);
    if (d.enabled && !s.redirect_uri) return t(`${keyPrefix.value}.errorOriginRequired`);
    if (d.enabled && d.clientId.trim() !== s.client_id && !d.clientSecret) return t(`${keyPrefix.value}.errorSecretRequiredOnChange`);
    if (d.enabled && (!d.clientId.trim() || !(d.clientSecret || s.has_client_secret))) return t(`${keyPrefix.value}.errorIncompleteConfig`);
    return undefined;
  },
  reviewRebase(previous, merged) {
    return previous.clientSecret && previous.clientId.trim() !== merged.clientId.trim()
      ? { draft: { ...merged, clientSecret: '' }, notice: t(`${keyPrefix.value}.noticeRebaseClientIdChanged`) }
      : { draft: merged };
  },
  errors: () => ({
    invalid_oauth_app_config: t(`${keyPrefix.value}.errorInvalidConfig`),
    oauth_app_client_secret_required: t(`${keyPrefix.value}.errorSecretRequiredOnChange`),
    oauth_redirect_uri_required: t(`${keyPrefix.value}.errorOriginRequired`),
    platform_admin_login_required: t(`${keyPrefix.value}.errorApiAdminLoginRequired`),
  }),
});

const { snapshot, draft, busy, error, notice, conflict, dirty, edit, load, save, discard } = editor;
const clientIdChanged = computed(() => draft.value?.clientId.trim() !== snapshot.value?.client_id);

function editClientId(value: string) {
  const reset = value.trim() !== draft.value?.clientId.trim();
  edit({ clientId: value, ...(reset ? { clientSecret: '', clearSecret: false } : {}) });
}

const sourceLabel = computed(() =>
  snapshot.value?.source === 'database'
    ? t('settings.shared.sourceDatabase')
    : t('common.state.unconfigured'),
);

const copyState = ref<'idle' | 'copied' | 'failed'>('idle');
let copyTimer: ReturnType<typeof setTimeout> | undefined;

async function copyRedirectUri() {
  const uri = snapshot.value?.redirect_uri || '';
  if (!uri) return;
  clearTimeout(copyTimer);
  const inputEl = document.querySelector<HTMLInputElement>(`#${idPrefix.value}-redirect`);
  try {
    await copyText(uri, inputEl);
    copyState.value = 'copied';
  } catch {
    copyState.value = 'failed';
  }
  copyTimer = setTimeout(() => { copyState.value = 'idle'; }, 2400);
}

onMounted(() => void load());
onUnmounted(() => clearTimeout(copyTimer));

defineExpose({ dirty, save, discard, snapshot });
</script>

<template>
  <section
    class="platform-settings-editor social-login-editor"
    :aria-label="t(`${keyPrefix}.ariaLabel`)"
    :data-testid="`platform-${provider}-login-settings`"
  >
    <header class="editor-card-head">
      <div class="editor-title-block">
        <h2>{{ t(`${keyPrefix}.title`) }}</h2>
        <p class="editor-desc">{{ t(`${keyPrefix}.desc`) }}</p>
      </div>
      <div v-if="snapshot || dirty" class="editor-meta-pills">
        <template v-if="snapshot">
          <NTag size="small">{{ sourceLabel }}</NTag>
          <span class="mono-pill tabular-num">{{ t('settings.shared.versionLabel', { version: snapshot.version }) }}</span>
        </template>
        <span v-if="dirty" class="status-pill status-pill--warning">
          <span class="status-dot dot--warning"></span>
          <span>{{ t('settings.shared.unsaved') }}</span>
        </span>
      </div>
    </header>

    <NAlert v-if="error" type="error" role="alert">{{ error }}</NAlert>
    <NAlert v-if="notice" type="success" role="status">{{ notice }}</NAlert>

    <div v-if="!draft && busy === 'read'" class="editor-loading-state">
      <span>{{ t(`${keyPrefix}.loading`) }}</span>
    </div>
    <div v-else-if="!draft" class="editor-loading-state">
      <span>{{ t(`${keyPrefix}.notLoaded`) }}</span>
      <NButton size="small" :loading="busy === 'read'" @click="load()">{{ t('common.action.reload') }}</NButton>
    </div>

    <NForm v-if="draft" :disabled="Boolean(busy)" label-placement="top" class="editor-form-stack" @submit.prevent="save()">
      <div class="setting-toggle-box">
        <NCheckbox
          :checked="draft.enabled"
          @update:checked="v => edit({ enabled: v, ...(v ? { clearSecret: false } : {}) })"
        >
          {{ t(`${keyPrefix}.enableLabel`) }}
        </NCheckbox>
        <p class="setting-toggle-help">{{ t(`${keyPrefix}.enableHelp`) }}</p>
      </div>

      <NAlert v-if="snapshot && !snapshot.redirect_uri" type="warning">
        {{ t(`${keyPrefix}.originMissingWarn`) }}
      </NAlert>

      <div class="editor-subpanel">
        <NFormItem :label="t(`${keyPrefix}.redirectUriLabel`)" :for="`${idPrefix}-redirect`" :show-feedback="false">
          <div class="inline-input-copy">
            <NInput
              :value="snapshot?.redirect_uri || ''"
              :input-props="{ id: `${idPrefix}-redirect` }"
              readonly
              class="mono-input"
            />
            <NButton
              size="small"
              secondary
              :disabled="!snapshot?.redirect_uri"
              @click="copyRedirectUri"
            >
              {{ t(`${keyPrefix}.copyRedirectUri`) }}
            </NButton>
          </div>
        </NFormItem>
        <p v-if="copyState === 'copied'" class="copy-feedback copy-feedback--ok">{{ t(`${keyPrefix}.copySuccess`) }}</p>
        <p v-else-if="copyState === 'failed'" class="copy-feedback copy-feedback--err">{{ t(`${keyPrefix}.copyFailed`) }}</p>

        <div class="social-fields-grid">
          <NFormItem :label="t(`${keyPrefix}.clientIdLabel`)" :for="`${idPrefix}-client-id`" :show-feedback="false">
            <NInput
              :value="draft.clientId"
              :input-props="{ id: `${idPrefix}-client-id`, autocomplete: 'off' }"
              :placeholder="clientIdPlaceholder"
              @update:value="editClientId"
            />
          </NFormItem>
          <NFormItem :label="t(`${keyPrefix}.clientSecretLabel`)" :for="`${idPrefix}-client-secret`" :show-feedback="false">
            <NInput
              type="password"
              show-password-on="click"
              :value="draft.clientSecret"
              :input-props="{ id: `${idPrefix}-client-secret`, autocomplete: 'new-password' }"
              :placeholder="clientIdChanged ? t(`${keyPrefix}.secretPlaceholderChanged`) : snapshot?.has_client_secret ? t(`${keyPrefix}.secretPlaceholderKeep`) : t('settings.shared.unset')"
              :disabled="draft.clearSecret"
              @update:value="v => edit({ clientSecret: v })"
            />
          </NFormItem>
        </div>

        <div v-if="clientIdChanged" class="scope-notice-strip scope-notice-strip--warning">
          <p class="notice-text">{{ t(`${keyPrefix}.clientIdChangedWarn`) }}</p>
        </div>
      </div>

      <div v-if="snapshot?.has_client_secret && !clientIdChanged" class="setting-toggle-box setting-toggle-box--danger">
        <NCheckbox
          :checked="draft.clearSecret"
          :disabled="draft.enabled || Boolean(draft.clientSecret)"
          @update:checked="v => edit({ clearSecret: v })"
        >
          {{ t(`${keyPrefix}.clearSecretLabel`) }}
        </NCheckbox>
      </div>

      <footer class="editor-footer">
        <NButton size="small" secondary :loading="busy === 'read'" @click="load(dirty)">{{ t('settings.shared.reloadLatest') }}</NButton>
        <div class="editor-footer-primary">
          <NButton size="small" :disabled="!dirty || conflict" :loading="busy === 'write'" type="primary" attr-type="submit">
            {{ t(`${keyPrefix}.saveButton`) }}
          </NButton>
        </div>
      </footer>
    </NForm>
  </section>
</template>

<style scoped>
.mono-input :deep(input) {
  font-family: var(--id-font-mono);
}
.social-fields-grid {
  display: grid;
  grid-template-columns: repeat(2, minmax(0, 1fr));
  gap: 12px;
}
.social-login-editor.platform-settings-editor {
  width: 100%;
  box-sizing: border-box;
  padding: 16px;
  gap: 12px;
}
.social-login-editor .editor-card-head { padding-bottom: 10px; }
.social-login-editor .editor-form-stack { gap: 10px; }
.social-login-editor .setting-toggle-box { padding: 8px 10px; }
.social-login-editor .editor-subpanel { padding: 12px; gap: 10px; }
.social-login-editor .editor-footer { margin-top: 0; padding-top: 10px; }
.copy-feedback {
  margin: -4px 0 4px 0;
  font-size: 12px;
}
.copy-feedback--ok {
  color: var(--id-status-success);
}
.copy-feedback--err {
  color: var(--id-status-danger);
}
@media (max-width: 760px) {
  .social-fields-grid {
    grid-template-columns: 1fr;
  }
}
</style>

<style scoped src="../components/workspace-settings-shared.css"></style>
