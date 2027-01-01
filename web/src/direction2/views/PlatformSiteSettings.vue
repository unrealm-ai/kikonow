<script setup lang="ts">
import { computed, onMounted, ref, shallowRef } from 'vue';
import { NAlert, NButton, NForm, NFormItem, NInput, NTag } from 'naive-ui';
import { platformSettings } from '../api/platform-settings';
import {
  MAX_SITE_COMPANY_NAME_CHARS,
  MAX_SITE_CONTACT_EMAILS,
  MAX_SITE_FILING_CHARS,
  MAX_SITE_PHONE_CHARS,
  MAX_SITE_URL_CHARS,
  applySiteSettingsToPublic,
  defaultSiteDraft,
  isSafeSiteLink,
  isSafeSiteQrSrc,
  isValidSiteEmail,
  readSiteQrFileAsDataUrl,
  type SitePublicInfo,
  type SiteSettings,
} from '../api/site';
import SiteContactModal from '../components/SiteContactModal.vue';
import { useVersionedPlatformSettings } from '../composables/useVersionedPlatformSettings';
import { t } from '../i18n';

type Draft = SitePublicInfo;

function cloneDraft(source: SitePublicInfo): Draft {
  return {
    wechat_group_qr: source.wechat_group_qr || '',
    contact_emails: [...(source.contact_emails || [])],
    contact_phone: source.contact_phone || '',
    icp_filing: source.icp_filing || '',
    public_security_filing: source.public_security_filing || '',
    company_name: source.company_name || '',
    company_website: source.company_website || '',
  };
}

function validate(d: Draft): string | undefined {
  const qr = d.wechat_group_qr.trim();
  if (qr && !isSafeSiteQrSrc(qr)) return t('settings.site.errorApiInvalidQr');

  if (d.contact_emails.length > MAX_SITE_CONTACT_EMAILS) return t('settings.site.errorApiTooManyEmails');
  const seen = new Set<string>();
  for (let i = 0; i < d.contact_emails.length; i++) {
    const email = (d.contact_emails[i] || '').trim();
    const idx = i + 1;
    if (!isValidSiteEmail(email)) return t('settings.site.errorInvalidEmail', { index: idx });
    const key = email.toLowerCase();
    if (seen.has(key)) return t('settings.site.errorDuplicateEmail');
    seen.add(key);
  }

  const phone = d.contact_phone.trim();
  if (phone.length > MAX_SITE_PHONE_CHARS) return t('settings.site.errorInvalidPhone');

  const icp = d.icp_filing.trim();
  if (icp.length > MAX_SITE_FILING_CHARS) return t('settings.site.errorInvalidIcp');

  const publicSecurity = d.public_security_filing.trim();
  if (publicSecurity.length > MAX_SITE_FILING_CHARS) return t('settings.site.errorInvalidPublicSecurity');

  const companyName = d.company_name.trim();
  if (companyName.length > MAX_SITE_COMPANY_NAME_CHARS) return t('settings.site.errorInvalidCompanyName');

  const website = d.company_website.trim();
  if (website && !isSafeSiteLink(website)) return t('settings.site.errorInvalidWebsite');

  return undefined;
}

const { snapshot, draft, busy, error, notice, conflict, dirty: draftDirty, edit, load, save, discard } =
  useVersionedPlatformSettings<SiteSettings, Draft>({
    read: platformSettings.site,
    write: async (d, current, signal) => {
      const saved = await platformSettings.saveSite(
        {
          expected_version: current.version,
          wechat_group_qr: d.wechat_group_qr.trim(),
          contact_emails: d.contact_emails.map(email => email.trim()),
          contact_phone: d.contact_phone.trim(),
          icp_filing: d.icp_filing.trim(),
          public_security_filing: d.public_security_filing.trim(),
          company_name: d.company_name.trim(),
          company_website: d.company_website.trim(),
        },
        signal,
      );
      applySiteSettingsToPublic(saved);
      return saved;
    },
    toDraft: s => cloneDraft(s),
    validate,
    errors: () => ({
      too_many_site_emails: t('settings.site.errorApiTooManyEmails'),
      duplicate_site_email: t('settings.site.errorDuplicateEmail'),
      invalid_site_email: t('settings.site.errorInvalidEmail', { index: 1 }),
      site_qr_image_too_large: t('settings.site.errorQrTooLarge'),
      invalid_site_qr_image: t('settings.site.errorApiInvalidQr'),
      invalid_site_phone: t('settings.site.errorInvalidPhone'),
      invalid_site_icp_filing: t('settings.site.errorInvalidIcp'),
      invalid_site_public_security_filing: t('settings.site.errorInvalidPublicSecurity'),
      invalid_site_company_name: t('settings.site.errorInvalidCompanyName'),
      invalid_site_company_website: t('settings.site.errorInvalidWebsite'),
    }),
  });

const localError = ref('');
const localNotice = ref('');
const previewOpen = ref(false);
const uploadInput = ref<HTMLInputElement>();
const pendingQr = shallowRef<File>();
const dirty = computed(() => draftDirty.value || Boolean(pendingQr.value));

const isDataUrlQr = computed(() => Boolean(draft.value?.wechat_group_qr.startsWith('data:')));

function clearLocalStatus() {
  localError.value = '';
  localNotice.value = '';
}

function updateField<K extends keyof Draft>(field: K, value: Draft[K]) {
  if (field === 'wechat_group_qr') pendingQr.value = undefined;
  clearLocalStatus();
  edit({ [field]: value } as Partial<Draft>);
}

function addEmail() {
  if (!draft.value || draft.value.contact_emails.length >= MAX_SITE_CONTACT_EMAILS) return;
  clearLocalStatus();
  edit({ contact_emails: [...draft.value.contact_emails, ''] });
}

function updateEmail(index: number, value: string) {
  if (!draft.value) return;
  clearLocalStatus();
  const next = draft.value.contact_emails.map((item, idx) => (idx === index ? value : item));
  edit({ contact_emails: next });
}

function removeEmail(index: number) {
  if (!draft.value) return;
  clearLocalStatus();
  edit({ contact_emails: draft.value.contact_emails.filter((_, idx) => idx !== index) });
}

function triggerQrUpload() {
  clearLocalStatus();
  if (uploadInput.value) {
    uploadInput.value.value = '';
    uploadInput.value.click();
  }
}

async function onQrFileSelected(event: Event) {
  const input = event.target as HTMLInputElement | null;
  const file = input?.files?.[0];
  if (!file || busy.value) return;
  clearLocalStatus();
  pendingQr.value = file;
  try {
    const dataUrl = await readSiteQrFileAsDataUrl(file);
    if (pendingQr.value === file) updateField('wechat_group_qr', dataUrl);
  } catch (err) {
    if (pendingQr.value !== file) return;
    pendingQr.value = undefined;
    localError.value = err instanceof Error ? err.message : t('settings.site.errorQrReadFailed');
  }
}

function restoreDefaults() {
  if (!draft.value || busy.value) return;
  pendingQr.value = undefined;
  clearLocalStatus();
  edit(cloneDraft(defaultSiteDraft()));
  localNotice.value = t('settings.site.restoreDefaultNotice');
}

function handleDiscard() {
  pendingQr.value = undefined;
  clearLocalStatus();
  discard();
}

async function handleSave() {
  if (pendingQr.value) return false;
  clearLocalStatus();
  return await save(snapshot.value?.source === 'default');
}

onMounted(() => void load());
defineExpose({ dirty, save: handleSave, discard: handleDiscard });
</script>

<template>
  <section class="platform-settings-editor site-settings" :aria-label="t('settings.site.title')">
    <header class="editor-card-head">
      <div class="editor-title-block">
        <div class="site-head-row">
          <h2>{{ t('settings.site.title') }}</h2>
          <NTag v-if="snapshot" size="small" round :type="snapshot.source === 'database' ? 'success' : 'info'">
            {{ snapshot.source === 'database' ? t('settings.site.sourceDatabase') : t('settings.site.sourceDefault') }}
          </NTag>
        </div>
        <p class="editor-desc">{{ t('settings.site.desc') }}</p>
      </div>
    </header>

    <NAlert v-if="error || localError" type="error">{{ error || localError }}</NAlert>
    <NAlert v-if="notice || localNotice" type="success">{{ notice || localNotice }}</NAlert>

    <input
      ref="uploadInput"
      type="file"
      accept="image/png,image/jpeg,image/webp"
      class="sr-file-input"
      data-testid="site-qr-file-input"
      @change="onQrFileSelected"
    />

    <NForm v-if="draft" :disabled="Boolean(busy)" label-placement="top" @submit.prevent="handleSave()">
      <!-- Contact & WeChat Group -->
      <section class="site-block">
        <div class="site-block-head">
          <div>
            <h3>{{ t('settings.site.contactSectionTitle') }}</h3>
            <p class="sub-desc">{{ t('settings.site.contactSectionDesc') }}</p>
          </div>
        </div>

        <div class="site-card">
          <div class="site-qr-grid">
            <div class="site-qr-fields">
              <NFormItem :label="t('settings.site.wechatQrLabel')">
                <div class="site-qr-input-row">
                  <NInput
                    :value="isDataUrlQr ? '' : draft.wechat_group_qr"
                    :placeholder="isDataUrlQr ? t('settings.site.qrUploadedPlaceholder') : t('settings.site.wechatQrPlaceholder')"
                    :disabled="Boolean(busy) || isDataUrlQr"
                    :input-props="{ id: 'site-wechat-group-qr' }"
                    @update:value="val => updateField('wechat_group_qr', val)"
                  />
                  <NButton size="small" secondary :disabled="Boolean(busy)" data-testid="site-qr-upload-btn" @click="triggerQrUpload">
                    {{ draft.wechat_group_qr ? t('settings.site.qrReplace') : t('settings.site.qrUpload') }}
                  </NButton>
                  <NButton
                    v-if="draft.wechat_group_qr || pendingQr"
                    size="small"
                    quaternary
                    type="error"
                    :disabled="Boolean(busy)"
                    data-testid="site-qr-clear-btn"
                    @click="updateField('wechat_group_qr', '')"
                  >
                    {{ t('settings.site.qrClear') }}
                  </NButton>
                </div>
              </NFormItem>
              <p class="site-field-hint">{{ t('settings.site.qrHint') }}</p>
            </div>

            <div v-if="isSafeSiteQrSrc(draft.wechat_group_qr)" class="site-qr-preview">
              <img :src="draft.wechat_group_qr" :alt="t('shell.siteContact.wechatGroupQrAlt')" />
            </div>
          </div>

          <div class="site-emails-block">
            <div class="site-emails-head">
              <label class="site-emails-label">{{ t('settings.site.emailsLabel') }}</label>
              <NButton
                size="tiny"
                secondary
                :disabled="Boolean(busy) || draft.contact_emails.length >= MAX_SITE_CONTACT_EMAILS"
                data-testid="site-add-email"
                @click="addEmail"
              >
                + {{ t('settings.site.addEmail') }}
              </NButton>
            </div>
            <p v-if="!draft.contact_emails.length" class="site-empty-hint">{{ t('settings.site.emailsEmpty') }}</p>
            <div v-else class="site-emails-list">
              <div v-for="(email, idx) in draft.contact_emails" :key="'site-email-' + idx" class="site-email-row">
                <NInput
                  :value="email"
                  :maxlength="254"
                  :placeholder="t('settings.site.emailPlaceholder')"
                  :input-props="{ id: `site-contact-email-${idx}`, type: 'email' }"
                  @update:value="val => updateEmail(idx, val)"
                />
                <NButton
                  size="small"
                  quaternary
                  type="error"
                  :disabled="Boolean(busy)"
                  :data-testid="`site-remove-email-${idx}`"
                  @click="removeEmail(idx)"
                >
                  {{ t('settings.site.removeItem') }}
                </NButton>
              </div>
            </div>
            <p class="site-field-hint">{{ t('settings.site.emailsHint') }}</p>
          </div>

          <NFormItem :label="t('settings.site.phoneLabel')">
            <NInput
              :value="draft.contact_phone"
              :maxlength="MAX_SITE_PHONE_CHARS"
              :placeholder="t('settings.site.phonePlaceholder')"
              :input-props="{ id: 'site-contact-phone' }"
              @update:value="val => updateField('contact_phone', val)"
            />
          </NFormItem>
        </div>
      </section>

      <!-- Company Information -->
      <section class="site-block">
        <div class="site-block-head">
          <div>
            <h3>{{ t('settings.site.companySectionTitle') }}</h3>
            <p class="sub-desc">{{ t('settings.site.companySectionDesc') }}</p>
          </div>
        </div>

        <div class="site-card site-two-col">
          <NFormItem :label="t('settings.site.companyNameLabel')">
            <NInput
              :value="draft.company_name"
              :maxlength="MAX_SITE_COMPANY_NAME_CHARS"
              :placeholder="t('settings.site.companyNamePlaceholder')"
              :input-props="{ id: 'site-company-name' }"
              @update:value="val => updateField('company_name', val)"
            />
          </NFormItem>
          <NFormItem :label="t('settings.site.companyWebsiteLabel')">
            <NInput
              :value="draft.company_website"
              :maxlength="MAX_SITE_URL_CHARS"
              :placeholder="t('settings.site.companyWebsitePlaceholder')"
              :input-props="{ id: 'site-company-website' }"
              @update:value="val => updateField('company_website', val)"
            />
          </NFormItem>
        </div>
      </section>

      <!-- Filing Information -->
      <section class="site-block">
        <div class="site-block-head">
          <div>
            <h3>{{ t('settings.site.filingSectionTitle') }}</h3>
            <p class="sub-desc">{{ t('settings.site.filingSectionDesc') }}</p>
          </div>
        </div>

        <div class="site-card site-two-col">
          <div>
            <NFormItem :label="t('settings.site.icpLabel')">
              <NInput
                :value="draft.icp_filing"
                :maxlength="MAX_SITE_FILING_CHARS"
                :placeholder="t('settings.site.icpPlaceholder')"
                :input-props="{ id: 'site-icp-filing' }"
                @update:value="val => updateField('icp_filing', val)"
              />
            </NFormItem>
            <p class="site-field-hint">{{ t('settings.site.icpHint') }}</p>
          </div>
          <div>
            <NFormItem :label="t('settings.site.publicSecurityLabel')">
              <NInput
                :value="draft.public_security_filing"
                :maxlength="MAX_SITE_FILING_CHARS"
                :placeholder="t('settings.site.publicSecurityPlaceholder')"
                :input-props="{ id: 'site-public-security-filing' }"
                @update:value="val => updateField('public_security_filing', val)"
              />
            </NFormItem>
            <p class="site-field-hint">{{ t('settings.site.publicSecurityHint') }}</p>
          </div>
        </div>
      </section>

      <div class="editor-footer site-footer">
        <div class="site-footer-left">
          <NButton size="small" secondary :loading="busy === 'read'" :disabled="Boolean(pendingQr)" @click="load(dirty)">
            {{ t('settings.shared.reloadLatest') }}
          </NButton>
          <NButton size="small" secondary :disabled="Boolean(busy)" data-testid="site-restore-defaults" @click="restoreDefaults">
            {{ t('settings.site.restoreDefault') }}
          </NButton>
          <NButton size="small" secondary :disabled="Boolean(busy || pendingQr)" data-testid="site-preview-btn" @click="previewOpen = true">
            {{ t('settings.site.previewButton') }}
          </NButton>
        </div>
        <NButton
          size="small"
          type="primary"
          attr-type="submit"
          :disabled="Boolean(pendingQr) || (!dirty && snapshot?.source === 'database') || conflict"
          :loading="busy === 'write'"
          data-testid="site-save-btn"
        >
          {{ t('settings.site.saveButton') }}
        </NButton>
      </div>
    </NForm>

    <NButton v-else size="small" :loading="busy === 'read'" @click="load()">
      {{ t('settings.shared.reloadLatest') }}
    </NButton>

    <SiteContactModal v-if="draft" v-model:show="previewOpen" :info="draft" />
  </section>
</template>

<style scoped src="../components/workspace-settings-shared.css"></style>
<style scoped>
.sr-file-input {
  position: absolute;
  width: 1px;
  height: 1px;
  opacity: 0;
  pointer-events: none;
}

.site-head-row {
  display: flex;
  align-items: center;
  gap: 10px;
  flex-wrap: wrap;
}

.site-block {
  display: flex;
  flex-direction: column;
  gap: 10px;
  margin-bottom: 20px;
}

.site-block-head h3 {
  margin: 0 0 2px;
  font-size: 14px;
  font-weight: 600;
  color: var(--id-text-primary);
}

.site-card {
  border: 1px solid var(--id-border-subtle);
  border-radius: var(--id-radius-md);
  background: var(--id-bg-canvas);
  padding: 16px;
  display: flex;
  flex-direction: column;
  gap: 14px;
}

.site-two-col {
  display: grid;
  grid-template-columns: repeat(2, minmax(0, 1fr));
  gap: 14px;
}

.site-qr-grid {
  display: grid;
  grid-template-columns: minmax(0, 1fr) auto;
  gap: 16px;
  align-items: start;
}

.site-qr-fields {
  min-width: 0;
}

.site-qr-input-row {
  display: flex;
  align-items: center;
  gap: 8px;
  width: 100%;
  flex-wrap: wrap;
}

.site-qr-input-row > :first-child {
  flex: 1 1 200px;
  min-width: 0;
}

.site-qr-preview {
  width: 120px;
  height: 120px;
  background: #ffffff;
  border: 1px solid var(--id-border-subtle);
  border-radius: 10px;
  padding: 6px;
  display: flex;
  align-items: center;
  justify-content: center;
}

.site-qr-preview img {
  display: block;
  width: 100%;
  height: 100%;
  object-fit: contain;
  border-radius: 6px;
}

.site-emails-block {
  display: flex;
  flex-direction: column;
  gap: 8px;
}

.site-emails-head {
  display: flex;
  align-items: center;
  justify-content: space-between;
  gap: 12px;
}

.site-emails-label {
  font-size: 13px;
  font-weight: 500;
  color: var(--id-text-primary);
}

.site-emails-list {
  display: flex;
  flex-direction: column;
  gap: 8px;
}

.site-email-row {
  display: flex;
  align-items: center;
  gap: 8px;
}

.site-email-row > :first-child {
  flex: 1 1 auto;
  min-width: 0;
}

.site-empty-hint {
  margin: 0;
  padding: 12px;
  border-radius: var(--id-radius-sm);
  border: 1px dashed var(--id-border-subtle);
  text-align: center;
  font-size: 12.5px;
  color: var(--id-text-muted);
}

.site-field-hint {
  margin: -8px 0 0;
  font-size: 12px;
  color: var(--id-text-muted);
}

.site-emails-block .site-field-hint {
  margin-top: 0;
}

.site-footer {
  display: flex;
  align-items: center;
  justify-content: space-between;
  gap: 12px;
  flex-wrap: wrap;
}

.site-footer-left {
  display: flex;
  align-items: center;
  gap: 8px;
  flex-wrap: wrap;
}

@media (max-width: 720px) {
  .site-qr-grid,
  .site-two-col {
    grid-template-columns: 1fr;
  }

  .site-qr-preview {
    width: 132px;
    height: 132px;
  }
}
</style>
