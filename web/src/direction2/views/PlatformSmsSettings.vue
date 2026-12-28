<script setup lang="ts">
import { computed, onMounted, onUnmounted, ref, watch } from 'vue';
import { NAlert, NButton, NCheckbox, NForm, NFormItem, NInput, NRadio, NRadioGroup, NTag } from 'naive-ui';
import {
  platformSettings,
  type SmsProvider,
  type SmsSettings,
  type SmsSettingsFields,
  type SmsSettingsWrite,
} from '../api/platform-settings';
import { D2ApiError } from '../api/client';
import { useVersionedPlatformSettings } from '../composables/useVersionedPlatformSettings';
import { t } from '../i18n';

type ActiveSmsProvider = 'aliyun' | 'tencent';
type Draft = {
  enabled: boolean;
  provider: SmsProvider;
  sign_name: string;
  template_code: string;
  region: string;
  sdk_app_id: string;
  access_key_id: string;
  template_include_ttl: boolean;
  access_key_secret: string;
};

const defaultTencentRegion = 'ap-guangzhou';
const regionPattern = /^[a-z0-9-]{2,32}$/;
const sdkAppPattern = /^[A-Za-z0-9_-]{1,64}$/;

function isValidChinaPhone(raw: string): boolean {
  let digits = raw.trim().replace(/[\s-]+/g, '');
  if (digits.startsWith('+86')) digits = digits.slice(3);
  else if (digits.length === 13 && digits.startsWith('86')) digits = digits.slice(2);
  return /^1[3-9]\d{9}$/.test(digits);
}

const toDraft = (s: SmsSettings): Draft => ({
  enabled: s.enabled,
  provider: s.provider,
  sign_name: s.sign_name,
  template_code: s.template_code,
  region: s.region,
  sdk_app_id: s.sdk_app_id,
  access_key_id: s.access_key_id,
  template_include_ttl: s.template_include_ttl,
  access_key_secret: '',
});

function savedTarget(s: SmsSettingsFields) {
  return {
    provider: s.provider,
    sign_name: s.sign_name,
    template_code: s.template_code,
    region: s.region,
    sdk_app_id: s.sdk_app_id,
    access_key_id: s.access_key_id,
    template_include_ttl: s.template_include_ttl,
  };
}

function normalizedTarget(d: Draft) {
  const provider: ActiveSmsProvider = d.provider === 'tencent' ? 'tencent' : 'aliyun';
  return {
    provider,
    sign_name: d.sign_name.trim(),
    template_code: d.template_code.trim(),
    region: provider === 'tencent' ? (d.region.trim().toLowerCase() || defaultTencentRegion) : '',
    sdk_app_id: provider === 'tencent' ? d.sdk_app_id.trim() : '',
    access_key_id: d.access_key_id.trim(),
    template_include_ttl: provider === 'tencent' ? d.template_include_ttl : false,
  };
}

function sameCredentialTarget(
  a: { provider: SmsProvider; access_key_id: string; sdk_app_id: string },
  b: { provider: SmsProvider; access_key_id: string; sdk_app_id: string },
) {
  return a.provider !== '' &&
    a.provider === b.provider &&
    a.access_key_id.trim() === b.access_key_id.trim() &&
    (a.provider === 'aliyun' || a.sdk_app_id.trim() === b.sdk_app_id.trim());
}

function keepsStoredSecret(d: Draft, s: SmsSettings) {
  return s.secret_configured && sameCredentialTarget(normalizedTarget(d), s);
}

function candidate(d: Draft, s: SmsSettings, testPhoneValue = ''): SmsSettingsWrite {
  const target = d.enabled ? normalizedTarget(d) : savedTarget(s);
  const secret = d.access_key_secret.trim();
  return {
    version: s.version,
    enabled: d.enabled,
    ...target,
    ...(d.enabled && secret ? { access_key_secret: secret } : {}),
    ...(testPhoneValue ? { test_phone: testPhoneValue } : {}),
  };
}

const testPhone = ref('');
const testReceipt = ref('');
let receiptExpiry: ReturnType<typeof setTimeout> | undefined;
function invalidateTestReceipt() {
  clearTimeout(receiptExpiry);
  testReceipt.value = '';
}
onUnmounted(invalidateTestReceipt);

const editor = useVersionedPlatformSettings<SmsSettings, Draft>({
  read: platformSettings.sms,
  write: async (d, s, signal) => {
    try {
      return await platformSettings.saveSms({
        ...candidate(d, s),
        ...(d.enabled ? { test_receipt: testReceipt.value } : {}),
      }, signal);
    } catch (error) {
      if (error instanceof D2ApiError && error.code === 'sms_test_required') invalidateTestReceipt();
      throw error;
    }
  },
  toDraft,
  validate(d, s, operation) {
    if (!d.enabled) {
      if (operation === 'test') return t('settings.sms.errorEnableBeforeTest');
      return undefined;
    }
    if (d.provider !== 'aliyun' && d.provider !== 'tencent') {
      return t('settings.sms.errorProviderRequired');
    }
    const target = normalizedTarget(d);
    if (!target.sign_name || !target.template_code || !target.access_key_id) {
      return t('settings.sms.errorFieldsRequired');
    }
    if (target.provider === 'tencent') {
      if (!sdkAppPattern.test(target.sdk_app_id)) return t('settings.sms.errorSdkAppIdRequired');
      if (!regionPattern.test(target.region)) return t('settings.sms.errorRegionInvalid');
    }
    if (!d.access_key_secret.trim() && !keepsStoredSecret(d, s)) {
      return t('settings.sms.errorSecretRequired');
    }
    if (operation === 'test' && !isValidChinaPhone(testPhone.value)) {
      return t('settings.sms.errorInvalidTestPhone');
    }
    if (operation === 'write' && !testReceipt.value) {
      return t('settings.sms.errorTestRequired');
    }
    return undefined;
  },
  reviewRebase(previous, merged) {
    return previous.access_key_secret && !sameCredentialTarget(previous, merged)
      ? { draft: { ...merged, access_key_secret: '' }, notice: t('settings.sms.noticeRebaseTargetChanged') }
      : { draft: merged };
  },
  errors: () => ({
    invalid_sms_settings: t('settings.sms.errorApiInvalid'),
    invalid_phone: t('settings.sms.errorInvalidTestPhone'),
    sms_test_required: t('settings.sms.errorApiTestRequired'),
    sms_test_failed: t('settings.sms.errorApiTestFailed'),
    platform_admin_login_required: t('settings.sms.errorApiAdminLoginRequired'),
    platform_admin_password_required: t('settings.sms.errorApiAdminLoginRequired'),
  }),
});

const { snapshot, draft, busy, error, notice, conflict, dirty, edit, load, save, test, discard } = editor;

watch([
  () => snapshot.value?.version,
  () => snapshot.value?.source,
  () => draft.value?.provider,
  () => draft.value?.sign_name,
  () => draft.value?.template_code,
  () => draft.value?.region,
  () => draft.value?.sdk_app_id,
  () => draft.value?.access_key_id,
  () => draft.value?.template_include_ttl,
  () => draft.value?.access_key_secret,
], invalidateTestReceipt, { flush: 'sync' });

const enabledSaveBlocked = computed(() => draft.value?.enabled === true && !testReceipt.value);
const canKeepSecret = computed(() => !!draft.value && !!snapshot.value && keepsStoredSecret(draft.value, snapshot.value));
const isTencent = computed(() => draft.value?.provider === 'tencent');
const activeProvider = computed<ActiveSmsProvider>(() => draft.value?.provider === 'tencent' ? 'tencent' : 'aliyun');

function toggleEnabled(enabled: boolean) {
  if (!draft.value) return;
  if (enabled && draft.value.provider === '') {
    edit({ enabled: true, provider: 'aliyun' });
    return;
  }
  edit({ enabled });
}

function switchProvider(provider: ActiveSmsProvider) {
  if (!draft.value || draft.value.provider === provider) return;
  edit({
    provider,
    access_key_secret: '',
    ...(provider === 'tencent'
      ? { region: draft.value.region.trim() || defaultTencentRegion }
      : { region: '', sdk_app_id: '', template_include_ttl: false }),
  });
}

function editAccessKeyId(value: string) {
  if (!draft.value) return;
  const changed = value.trim() !== draft.value.access_key_id.trim();
  edit({ access_key_id: value, ...(changed ? { access_key_secret: '' } : {}) });
}

function editSdkAppId(value: string) {
  if (!draft.value) return;
  const changed = value.trim() !== draft.value.sdk_app_id.trim();
  edit({ sdk_app_id: value, ...(changed ? { access_key_secret: '' } : {}) });
}

function sendTest() {
  return test(async (d, s, signal) => {
    invalidateTestReceipt();
    const response = await platformSettings.testSms(candidate(d, s, testPhone.value.trim()), signal);
    if (response?.ok !== true || typeof response.test_receipt !== 'string' || !response.test_receipt.trim()) {
      throw new Error('Unexpected SMS test response');
    }
    if (signal.aborted) return;
    testReceipt.value = response.test_receipt;
    receiptExpiry = setTimeout(invalidateTestReceipt, 10 * 60 * 1000);
  }, t('settings.sms.testAcceptedNotice'));
}

onMounted(() => void load());
defineExpose({ dirty, save, discard, snapshot });
</script>

<template>
  <section class="platform-settings-editor sms-settings-editor" :aria-label="t('settings.sms.ariaLabel')">
    <header class="editor-card-head">
      <div class="editor-title-block">
        <h2>{{ t('settings.sms.title') }}</h2>
        <p class="editor-desc">{{ t('settings.sms.desc') }}</p>
      </div>
      <div v-if="snapshot || dirty" class="editor-meta-pills">
        <template v-if="snapshot">
          <NTag size="small">{{ snapshot.source === 'database' ? t('settings.shared.sourceDatabase') : t('settings.sms.sourceUnset') }}</NTag>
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
      <span>{{ t('settings.sms.loading') }}</span>
    </div>
    <div v-else-if="!draft" class="editor-loading-state">
      <span>{{ t('settings.sms.notLoaded') }}</span>
      <NButton size="small" :loading="busy === 'read'" @click="load()">{{ t('common.action.reload') }}</NButton>
    </div>

    <NForm v-if="draft" :disabled="Boolean(busy)" label-placement="top" class="editor-form-stack" @submit.prevent="save()">
      <div class="setting-toggle-box">
        <div class="setting-toggle-row">
          <NCheckbox :checked="draft.enabled" @update:checked="toggleEnabled">{{ t('settings.sms.enableLabel') }}</NCheckbox>
        </div>
        <p v-if="!draft.enabled" class="setting-toggle-help">{{ t('settings.sms.disabledHelp') }}</p>
      </div>

      <div v-if="draft.enabled" class="editor-subpanel">
        <NFormItem :label="t('settings.sms.providerLabel')" :show-feedback="false">
          <NRadioGroup :value="activeProvider" :aria-label="t('settings.sms.providerLabel')" @update:value="v => switchProvider(v as ActiveSmsProvider)">
            <NRadio value="aliyun">{{ t('settings.sms.providerAliyun') }}</NRadio>
            <NRadio value="tencent">{{ t('settings.sms.providerTencent') }}</NRadio>
          </NRadioGroup>
        </NFormItem>

        <div class="sms-fields-grid">
          <NFormItem :label="t('settings.sms.signNameLabel')" for="platform-sms-sign-name" :show-feedback="false">
            <NInput
              :value="draft.sign_name"
              :input-props="{ id: 'platform-sms-sign-name', maxlength: 64 }"
              :placeholder="t('settings.sms.signNamePlaceholder')"
              @update:value="v => edit({ sign_name: v })"
            />
          </NFormItem>

          <NFormItem :label="isTencent ? t('settings.sms.templateIdLabel') : t('settings.sms.templateCodeLabel')" for="platform-sms-template-code" :show-feedback="false">
            <NInput
              :value="draft.template_code"
              :input-props="{ id: 'platform-sms-template-code', maxlength: 64 }"
              :placeholder="isTencent ? t('settings.sms.templateIdPlaceholder') : t('settings.sms.templateCodePlaceholder')"
              @update:value="v => edit({ template_code: v })"
            />
          </NFormItem>

          <NFormItem v-if="isTencent" :label="t('settings.sms.sdkAppIdLabel')" for="platform-sms-sdk-app-id" :show-feedback="false">
            <NInput
              :value="draft.sdk_app_id"
              :input-props="{ id: 'platform-sms-sdk-app-id', maxlength: 64 }"
              :placeholder="t('settings.sms.sdkAppIdPlaceholder')"
              @update:value="editSdkAppId"
            />
          </NFormItem>

          <NFormItem v-if="isTencent" :label="t('settings.sms.regionLabel')" for="platform-sms-region" :show-feedback="false">
            <NInput
              :value="draft.region"
              :input-props="{ id: 'platform-sms-region', maxlength: 32 }"
              placeholder="ap-guangzhou"
              @update:value="v => edit({ region: v })"
            />
          </NFormItem>

          <NFormItem :label="isTencent ? t('settings.sms.secretIdLabel') : t('settings.sms.accessKeyIdLabel')" for="platform-sms-access-key-id" :show-feedback="false">
            <NInput
              :value="draft.access_key_id"
              :input-props="{ id: 'platform-sms-access-key-id', autocomplete: 'off', maxlength: 128 }"
              :placeholder="isTencent ? t('settings.sms.secretIdPlaceholder') : t('settings.sms.accessKeyIdPlaceholder')"
              @update:value="editAccessKeyId"
            />
          </NFormItem>

          <NFormItem :label="isTencent ? t('settings.sms.secretKeyLabel') : t('settings.sms.accessKeySecretLabel')" for="platform-sms-access-key-secret" :show-feedback="false">
            <NInput
              type="password"
              show-password-on="click"
              :value="draft.access_key_secret"
              :input-props="{ id: 'platform-sms-access-key-secret', autocomplete: 'new-password', maxlength: 256 }"
              :placeholder="canKeepSecret ? t('settings.sms.secretKeepPlaceholder') : t('settings.sms.secretEnterPlaceholder')"
              @update:value="v => edit({ access_key_secret: v })"
            />
          </NFormItem>
        </div>

        <NCheckbox
          v-if="isTencent"
          :checked="draft.template_include_ttl"
          @update:checked="v => edit({ template_include_ttl: v })"
        >
          {{ t('settings.sms.templateIncludeTtlLabel') }}
        </NCheckbox>

        <NFormItem :label="t('settings.sms.testPhoneLabel')" for="platform-sms-test-phone" :show-feedback="false">
          <div class="sms-test-row">
            <NInput
              v-model:value="testPhone"
              :input-props="{ id: 'platform-sms-test-phone', inputmode: 'tel', maxlength: 20 }"
              :placeholder="t('settings.sms.testPhonePlaceholder')"
            />
            <NButton
              size="small"
              secondary
              :disabled="!draft.enabled || conflict"
              :loading="busy === 'test'"
              @click="sendTest"
            >
              {{ t('settings.sms.sendTestButton') }}
            </NButton>
          </div>
        </NFormItem>
      </div>

      <p v-if="enabledSaveBlocked" class="setting-toggle-help">{{ t('settings.sms.testBeforeSaveHint') }}</p>

      <footer class="editor-footer">
        <NButton size="small" secondary :loading="busy === 'read'" @click="load(dirty)">{{ t('settings.shared.reloadLatest') }}</NButton>
        <div class="editor-footer-primary">
          <NButton size="small" :disabled="!dirty || conflict || enabledSaveBlocked" :loading="busy === 'write'" type="primary" attr-type="submit">{{ t('settings.sms.saveButton') }}</NButton>
        </div>
      </footer>
    </NForm>
  </section>
</template>

<style scoped>
.sms-fields-grid {
  display: grid;
  grid-template-columns: repeat(2, minmax(0, 1fr));
  gap: 12px;
}
.sms-test-row {
  display: flex;
  align-items: center;
  gap: 8px;
  width: 100%;
}
.sms-test-row :deep(.n-input) {
  flex: 1;
  min-width: 0;
}
.sms-settings-editor.platform-settings-editor {
  width: 100%;
  box-sizing: border-box;
  padding: 16px;
  gap: 12px;
}
.sms-settings-editor .editor-card-head { padding-bottom: 10px; }
.sms-settings-editor .editor-form-stack { gap: 10px; }
.sms-settings-editor .setting-toggle-box { padding: 8px 10px; }
.sms-settings-editor .editor-subpanel { padding: 12px; gap: 10px; }
.sms-settings-editor .editor-footer { margin-top: 0; padding-top: 10px; }
@media (max-width: 760px) {
  .sms-fields-grid {
    grid-template-columns: 1fr;
  }
  .sms-test-row {
    flex-wrap: wrap;
  }
}
</style>

<style scoped src="../components/workspace-settings-shared.css"></style>
