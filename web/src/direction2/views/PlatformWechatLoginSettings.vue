<script setup lang="ts">
import { computed, onMounted, onUnmounted, ref } from 'vue';
import { NAlert, NButton, NCheckbox, NForm, NFormItem, NInput, NTag } from 'naive-ui';
import { platformSettings, type WechatOAuthApp, type WechatOAuthWrite } from '../api/platform-settings';
import { useVersionedPlatformSettings } from '../composables/useVersionedPlatformSettings';
import { copyText } from '../utils/clipboard';
import { t } from '../i18n';

interface Draft {
  enabled: boolean;
  clientId: string;
  clientSecret: string;
  clearSecret: boolean;
}

function candidate(d: Draft, s: WechatOAuthApp): WechatOAuthWrite {
  const clientId = d.clientId.trim();
  return {
    expected_version: s.version,
    enabled: d.enabled,
    ...(clientId !== s.client_id ? { client_id: clientId } : {}),
    ...(d.clientSecret ? { client_secret: d.clientSecret } : {}),
    ...(d.clearSecret ? { clear_client_secret: true } : {}),
  };
}

const editor = useVersionedPlatformSettings<WechatOAuthApp, Draft>({
  read: platformSettings.wechat,
  write: (d, s, signal) => platformSettings.saveWechat(candidate(d, s), signal),
  toDraft: s => ({ enabled: s.enabled, clientId: s.client_id, clientSecret: '', clearSecret: false }),
  validate(d, s) {
    if (d.clearSecret && (d.enabled || d.clientSecret)) return t('settings.wechatLogin.errorClearRequiresDisable');
    if (d.enabled && !s.redirect_uri) return t('settings.wechatLogin.errorOriginRequired');
    if (d.enabled && d.clientId.trim() !== s.client_id && !d.clientSecret) return t('settings.wechatLogin.errorSecretRequiredOnChange');
    if (d.enabled && (!d.clientId.trim() || !(d.clientSecret || s.has_client_secret))) return t('settings.wechatLogin.errorIncompleteConfig');
    return undefined;
  },
  reviewRebase(previous, merged) {
    return previous.clientSecret && previous.clientId.trim() !== merged.clientId.trim()
      ? { draft: { ...merged, clientSecret: '' }, notice: t('settings.wechatLogin.noticeRebaseClientIdChanged') }
      : { draft: merged };
  },
  errors: () => ({
    invalid_oauth_app_config: t('settings.wechatLogin.errorInvalidConfig'),
    oauth_app_client_secret_required: t('settings.wechatLogin.errorSecretRequiredOnChange'),
    wechat_redirect_uri_required: t('settings.wechatLogin.errorOriginRequired'),
    platform_admin_login_required: t('settings.wechatLogin.errorApiAdminLoginRequired'),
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
    : t('settings.wechatLogin.sourceUnset'),
);

const copyDomainState = ref<'idle' | 'copied' | 'failed'>('idle');
const copyUriState = ref<'idle' | 'copied' | 'failed'>('idle');
let copyDomainTimer: ReturnType<typeof setTimeout> | undefined;
let copyUriTimer: ReturnType<typeof setTimeout> | undefined;

async function copyField(
  value: string,
  selector: string,
  timerKind: 'domain' | 'uri',
) {
  if (!value) return;
  const stateRef = timerKind === 'domain' ? copyDomainState : copyUriState;
  if (timerKind === 'domain') clearTimeout(copyDomainTimer);
  else clearTimeout(copyUriTimer);
  const inputEl = document.querySelector<HTMLInputElement>(selector);
  try {
    await copyText(value, inputEl);
    stateRef.value = 'copied';
  } catch {
    stateRef.value = 'failed';
  }
  const timer = setTimeout(() => { stateRef.value = 'idle'; }, 2400);
  if (timerKind === 'domain') copyDomainTimer = timer;
  else copyUriTimer = timer;
}

onMounted(() => void load());
onUnmounted(() => {
  clearTimeout(copyDomainTimer);
  clearTimeout(copyUriTimer);
});

defineExpose({ dirty, save, discard, snapshot });
</script>

<template>
  <section class="platform-settings-editor wechat-login-editor" :aria-label="t('settings.wechatLogin.ariaLabel')">
    <header class="editor-card-head">
      <div class="editor-title-block">
        <h2>{{ t('settings.wechatLogin.title') }}</h2>
        <p class="editor-desc">{{ t('settings.wechatLogin.desc') }}</p>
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
      <span>{{ t('settings.wechatLogin.loading') }}</span>
    </div>
    <div v-else-if="!draft" class="editor-loading-state">
      <span>{{ t('settings.wechatLogin.notLoaded') }}</span>
      <NButton size="small" :loading="busy === 'read'" @click="load()">{{ t('common.action.reload') }}</NButton>
    </div>

    <NForm v-if="draft" :disabled="Boolean(busy)" label-placement="top" class="editor-form-stack" @submit.prevent="save()">
      <div class="setting-toggle-box">
        <NCheckbox
          :checked="draft.enabled"
          @update:checked="v => edit({ enabled: v, ...(v ? { clearSecret: false } : {}) })"
        >
          {{ t('settings.wechatLogin.enableLabel') }}
        </NCheckbox>
        <p class="setting-toggle-help">{{ t('settings.wechatLogin.enableHelp') }}</p>
      </div>

      <NAlert v-if="snapshot && !snapshot.redirect_uri" type="warning">
        {{ t('settings.wechatLogin.originMissingWarn') }}
      </NAlert>

      <div class="editor-subpanel">
        <NFormItem :label="t('settings.wechatLogin.callbackDomainLabel')" for="platform-wechat-callback-domain" :show-feedback="false">
          <div class="inline-input-copy">
            <NInput
              :value="snapshot?.callback_domain || ''"
              :input-props="{ id: 'platform-wechat-callback-domain' }"
              readonly
              class="mono-input"
            />
            <NButton
              size="small"
              secondary
              :disabled="!snapshot?.callback_domain"
              @click="copyField(snapshot?.callback_domain || '', '#platform-wechat-callback-domain', 'domain')"
            >
              {{ t('settings.wechatLogin.copyCallbackDomain') }}
            </NButton>
          </div>
        </NFormItem>
        <p v-if="copyDomainState === 'copied'" class="copy-feedback copy-feedback--ok">{{ t('settings.wechatLogin.copySuccess') }}</p>
        <p v-else-if="copyDomainState === 'failed'" class="copy-feedback copy-feedback--err">{{ t('settings.wechatLogin.copyFailed') }}</p>

        <NFormItem :label="t('settings.wechatLogin.redirectUriLabel')" for="platform-wechat-redirect-uri" :show-feedback="false">
          <div class="inline-input-copy">
            <NInput
              :value="snapshot?.redirect_uri || ''"
              :input-props="{ id: 'platform-wechat-redirect-uri' }"
              readonly
              class="mono-input"
            />
            <NButton
              size="small"
              secondary
              :disabled="!snapshot?.redirect_uri"
              @click="copyField(snapshot?.redirect_uri || '', '#platform-wechat-redirect-uri', 'uri')"
            >
              {{ t('settings.wechatLogin.copyRedirectUri') }}
            </NButton>
          </div>
        </NFormItem>
        <p v-if="copyUriState === 'copied'" class="copy-feedback copy-feedback--ok">{{ t('settings.wechatLogin.copySuccess') }}</p>
        <p v-else-if="copyUriState === 'failed'" class="copy-feedback copy-feedback--err">{{ t('settings.wechatLogin.copyFailed') }}</p>

        <div class="wechat-fields-grid">
          <NFormItem :label="t('settings.wechatLogin.appIdLabel')" for="platform-wechat-app-id" :show-feedback="false">
            <NInput
              :value="draft.clientId"
              :input-props="{ id: 'platform-wechat-app-id', autocomplete: 'off' }"
              placeholder="wx1234567890abcdef"
              @update:value="editClientId"
            />
          </NFormItem>
          <NFormItem :label="t('settings.wechatLogin.appSecretLabel')" for="platform-wechat-app-secret" :show-feedback="false">
            <NInput
              type="password"
              show-password-on="click"
              :value="draft.clientSecret"
              :input-props="{ id: 'platform-wechat-app-secret', autocomplete: 'new-password' }"
              :placeholder="clientIdChanged ? t('settings.wechatLogin.secretPlaceholderChanged') : snapshot?.has_client_secret ? t('settings.wechatLogin.secretPlaceholderKeep') : t('settings.shared.unset')"
              :disabled="draft.clearSecret"
              @update:value="v => edit({ clientSecret: v })"
            />
          </NFormItem>
        </div>

        <div v-if="clientIdChanged" class="scope-notice-strip scope-notice-strip--warning">
          <p class="notice-text">{{ t('settings.wechatLogin.clientIdChangedWarn') }}</p>
        </div>
      </div>

      <div v-if="snapshot?.has_client_secret && !clientIdChanged" class="setting-toggle-box setting-toggle-box--danger">
        <NCheckbox
          :checked="draft.clearSecret"
          :disabled="draft.enabled || Boolean(draft.clientSecret)"
          @update:checked="v => edit({ clearSecret: v })"
        >
          {{ t('settings.wechatLogin.clearSecretLabel') }}
        </NCheckbox>
      </div>

      <footer class="editor-footer">
        <NButton size="small" secondary :loading="busy === 'read'" @click="load(dirty)">{{ t('settings.shared.reloadLatest') }}</NButton>
        <div class="editor-footer-primary">
          <NButton size="small" :disabled="!dirty || conflict" :loading="busy === 'write'" type="primary" attr-type="submit">
            {{ t('settings.wechatLogin.saveButton') }}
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
.wechat-fields-grid {
  display: grid;
  grid-template-columns: repeat(2, minmax(0, 1fr));
  gap: 12px;
}
.wechat-login-editor.platform-settings-editor {
  width: 100%;
  box-sizing: border-box;
  padding: 16px;
  gap: 12px;
}
.wechat-login-editor .editor-card-head { padding-bottom: 10px; }
.wechat-login-editor .editor-form-stack { gap: 10px; }
.wechat-login-editor .setting-toggle-box { padding: 8px 10px; }
.wechat-login-editor .editor-subpanel { padding: 12px; gap: 10px; }
.wechat-login-editor .editor-footer { margin-top: 0; padding-top: 10px; }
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
  .wechat-fields-grid {
    grid-template-columns: 1fr;
  }
}
</style>

<style scoped src="../components/workspace-settings-shared.css"></style>
