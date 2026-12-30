<script setup lang="ts">
import { computed, onMounted, ref } from 'vue';
import { NAlert, NButton, NCheckbox, NForm, NFormItem, NInput, NPopconfirm, NTabPane, NTabs, NTag } from 'naive-ui';
import { platformSettings } from '../api/platform-settings';
import {
  LEGAL_SLUG_PRIVACY,
  LEGAL_SLUG_TERMS,
  MAX_LEGAL_CONTENT_BYTES,
  MAX_LEGAL_DOCUMENTS,
  MAX_LEGAL_SLUG_CHARS,
  MAX_LEGAL_TITLE_CHARS,
  interpolateLegalPreview,
  isBuiltinLegalSlug,
  isValidLegalSlug,
  legalDocumentPath,
  localizedLegalTitle,
  type LegalDocument,
  type LegalSettings,
} from '../api/legal';
import { applyLegalSettingsToPublic, loadSiteInfo, siteInfo } from '../api/site';
import LegalDocumentModal, { type LegalPreviewDocument } from '../components/LegalDocumentModal.vue';
import { useVersionedPlatformSettings } from '../composables/useVersionedPlatformSettings';
import { getMessagesForLocale, useI18n } from '../i18n';

interface Draft {
  enabled: boolean;
  require_consent_on_register: boolean;
  documents: LegalDocument[];
}

const encoder = new TextEncoder();

function textBytes(value: string): number {
  return encoder.encode(value).length;
}

function formatBytes(bytes: number): string {
  if (bytes < 1024) return `${bytes} B`;
  return `${(bytes / 1024).toFixed(1)} KB`;
}

function cloneDocument(doc: LegalDocument): LegalDocument {
  return {
    slug: doc.slug || '',
    builtin: isBuiltinLegalSlug(doc.slug),
    enabled: Boolean(doc.enabled),
    require_consent: Boolean(doc.require_consent),
    show_in_footer: Boolean(doc.show_in_footer),
    title_zh: doc.title_zh || '',
    title_en: doc.title_en || '',
    content_zh: doc.content_zh || '',
    content_en: doc.content_en || '',
  };
}

function cloneDraft(source: Pick<LegalSettings, 'enabled' | 'require_consent_on_register' | 'documents'>): Draft {
  return {
    enabled: Boolean(source.enabled),
    require_consent_on_register: Boolean(source.require_consent_on_register),
    documents: (source.documents || []).map(cloneDocument),
  };
}

const { t, locale } = useI18n();

function validate(d: Draft): string | undefined {
  if (d.documents.length > MAX_LEGAL_DOCUMENTS) {
    return t('settings.legal.errorTooManyDocuments');
  }
  const seen = new Set<string>();
  let hasTerms = false;
  let hasPrivacy = false;
  let enabledCount = 0;

  for (let i = 0; i < d.documents.length; i++) {
    const doc = d.documents[i]!;
    const slug = doc.slug.trim().toLowerCase();
    if (!isValidLegalSlug(slug)) {
      return t('settings.legal.errorInvalidSlug', { index: i + 1 });
    }
    if (seen.has(slug)) {
      return t('settings.legal.errorDuplicateSlug', { slug });
    }
    seen.add(slug);
    if (slug === LEGAL_SLUG_TERMS) hasTerms = true;
    if (slug === LEGAL_SLUG_PRIVACY) hasPrivacy = true;

    const titleZh = doc.title_zh.trim();
    const titleEn = doc.title_en.trim();
    if (!titleZh && !titleEn) {
      return t('settings.legal.errorTitleRequired', { slug });
    }
    if (titleZh.length > MAX_LEGAL_TITLE_CHARS || titleEn.length > MAX_LEGAL_TITLE_CHARS) {
      return t('settings.legal.errorTitleTooLong', { slug });
    }
    if (doc.content_zh.includes('\0') || doc.content_en.includes('\0')) {
      return t('settings.legal.errorContentNullByte', { slug });
    }
    if (textBytes(doc.content_zh) > MAX_LEGAL_CONTENT_BYTES || textBytes(doc.content_en) > MAX_LEGAL_CONTENT_BYTES) {
      return t('settings.legal.errorContentTooLarge', { slug });
    }
    if (doc.enabled) {
      enabledCount++;
      if (!doc.content_zh.trim() && !doc.content_en.trim()) {
        return t('settings.legal.errorEnabledContentRequired', { slug });
      }
    }
  }

  if (!hasTerms || !hasPrivacy) {
    return t('settings.legal.errorMissingBuiltins');
  }
  if (d.enabled && enabledCount === 0) {
    return t('settings.legal.errorNoEnabledDocument');
  }
  return undefined;
}

const { snapshot, draft, busy, error, notice, conflict, dirty, edit, load, save, discard } =
  useVersionedPlatformSettings<LegalSettings, Draft>({
    read: platformSettings.legal,
    write: async (d, current, signal) => {
      const saved = await platformSettings.saveLegal(
        {
          expected_version: current.version,
          enabled: d.enabled,
          require_consent_on_register: d.require_consent_on_register,
          documents: d.documents.map(doc => ({
            slug: doc.slug.trim().toLowerCase(),
            builtin: isBuiltinLegalSlug(doc.slug.trim().toLowerCase()),
            enabled: doc.enabled,
            require_consent: doc.require_consent,
            show_in_footer: doc.show_in_footer,
            title_zh: doc.title_zh.trim(),
            title_en: doc.title_en.trim(),
            content_zh: doc.content_zh.trim() ? doc.content_zh : '',
            content_en: doc.content_en.trim() ? doc.content_en : '',
          })),
        },
        signal,
      );
      applyLegalSettingsToPublic(saved);
      return saved;
    },
    toDraft: s => cloneDraft(s),
    validate,
    errors: () => ({
      too_many_legal_documents: t('settings.legal.errorTooManyDocuments'),
      duplicate_legal_slug: t('settings.legal.errorApiDuplicateSlug'),
      missing_builtin_legal_documents: t('settings.legal.errorMissingBuiltins'),
      legal_settings_no_enabled_document: t('settings.legal.errorNoEnabledDocument'),
      invalid_legal_slug: t('settings.legal.errorApiInvalidSlug'),
      invalid_legal_title: t('settings.legal.errorApiInvalidTitle'),
      legal_document_content_required: t('settings.legal.errorApiContentRequired'),
      invalid_legal_content: t('settings.legal.errorApiInvalidContent'),
      legal_content_too_large: t('settings.legal.errorApiContentTooLarge'),
    }),
  });

const activeIndex = ref(0);
const contentLang = ref<'zh' | 'en'>(locale.value === 'en-US' ? 'en' : 'zh');
const localNotice = ref('');
const previewOpen = ref(false);

const activeDoc = computed<LegalDocument | undefined>(() => {
  const docs = draft.value?.documents || [];
  if (!docs.length) return undefined;
  return docs[activeIndex.value] ?? docs[0];
});

const activeSavedLiveHref = computed(() => {
  if (dirty.value || !snapshot.value?.enabled || !activeDoc.value) return '';
  const slug = activeDoc.value.slug.trim().toLowerCase();
  const savedDoc = snapshot.value.documents.find(item => item.slug === slug && item.enabled);
  if (!savedDoc) return '';
  return legalDocumentPath(savedDoc.slug, locale.value);
});

const activeContentBytes = computed(() => {
  if (!activeDoc.value) return 0;
  return textBytes(contentLang.value === 'zh' ? activeDoc.value.content_zh : activeDoc.value.content_en);
});

const previewDocument = computed<LegalPreviewDocument | null>(() => {
  if (!activeDoc.value) return null;
  const lang = contentLang.value;
  const rawTitle =
    lang === 'zh'
      ? activeDoc.value.title_zh.trim() || activeDoc.value.title_en.trim() || activeDoc.value.slug
      : activeDoc.value.title_en.trim() || activeDoc.value.title_zh.trim() || activeDoc.value.slug;
  const rawContent =
    lang === 'zh'
      ? activeDoc.value.content_zh.trim()
        ? activeDoc.value.content_zh
        : activeDoc.value.content_en
      : activeDoc.value.content_en.trim()
        ? activeDoc.value.content_en
        : activeDoc.value.content_zh;
  return {
    slug: activeDoc.value.slug,
    title: rawTitle,
    content: interpolateLegalPreview(rawContent, siteInfo.value, lang),
    updatedAt: snapshot.value?.updated_at,
  };
});

function clearLocalStatus() {
  localNotice.value = '';
}

function updateTop<K extends 'enabled' | 'require_consent_on_register'>(field: K, value: Draft[K]) {
  clearLocalStatus();
  edit({ [field]: value } as Partial<Draft>);
}

function updateActiveDoc<K extends keyof LegalDocument>(field: K, value: LegalDocument[K]) {
  if (!draft.value || !activeDoc.value) return;
  clearLocalStatus();
  const idx = activeIndex.value;
  const nextDocs = draft.value.documents.map((item, i) => (i === idx ? { ...item, [field]: value } : item));
  edit({ documents: nextDocs });
}

function addCustomDocument() {
  if (!draft.value || busy.value || draft.value.documents.length >= MAX_LEGAL_DOCUMENTS) return;
  clearLocalStatus();
  const used = new Set(draft.value.documents.map(item => item.slug.trim().toLowerCase()));
  let suffix = 1;
  while (used.has(`policy-${suffix}`)) suffix++;
  const slug = `policy-${suffix}`;
  const zhDict = getMessagesForLocale('zh-CN');
  const enDict = getMessagesForLocale('en-US');
  const nextDocs = [
    ...draft.value.documents,
    {
      slug,
      builtin: false,
      enabled: true,
      require_consent: false,
      show_in_footer: true,
      title_zh: zhDict['settings.legal.customDefaultTitle'] || '',
      title_en: enDict['settings.legal.customDefaultTitle'] || 'Custom Policy',
      content_zh: '',
      content_en: '',
    },
  ];
  edit({ documents: nextDocs });
  activeIndex.value = nextDocs.length - 1;
}

function removeCustomDocument(index: number) {
  if (!draft.value || busy.value) return;
  const target = draft.value.documents[index];
  if (!target || isBuiltinLegalSlug(target.slug)) return;
  clearLocalStatus();
  const nextDocs = draft.value.documents.filter((_, i) => i !== index);
  edit({ documents: nextDocs });
  if (activeIndex.value >= nextDocs.length) {
    activeIndex.value = Math.max(0, nextDocs.length - 1);
  }
}

function restoreActiveBuiltinDefault() {
  if (!draft.value || !snapshot.value || !activeDoc.value || busy.value) return;
  const slug = activeDoc.value.slug;
  const def = snapshot.value.default_documents?.find(item => item.slug === slug);
  if (!def) return;
  clearLocalStatus();
  const idx = activeIndex.value;
  const nextDocs = draft.value.documents.map((item, i) =>
    i === idx
      ? {
          ...item,
          title_zh: def.title_zh,
          title_en: def.title_en,
          content_zh: def.content_zh,
          content_en: def.content_en,
        }
      : item,
  );
  edit({ documents: nextDocs });
  localNotice.value = t('settings.legal.restoredDefaultNotice', {
    title: localizedLegalTitle(def, locale.value),
  });
}

async function reload() {
  const previous = draft.value?.documents;
  await load(dirty.value);
  const latest = draft.value?.documents;
  if (!latest || latest === previous) return;
  const slug = previous?.[activeIndex.value]?.slug;
  activeIndex.value = Math.max(0, latest.findIndex(doc => doc.slug === slug));
}

function handleDiscard() {
  clearLocalStatus();
  discard();
  if (draft.value && activeIndex.value >= draft.value.documents.length) {
    activeIndex.value = 0;
  }
}

async function handleSave() {
  clearLocalStatus();
  return await save(snapshot.value?.source === 'default');
}

onMounted(() => {
  void loadSiteInfo();
  void load();
});

defineExpose({ dirty, save: handleSave, discard: handleDiscard });
</script>

<template>
  <section class="platform-settings-editor legal-settings" :aria-label="t('settings.legal.title')">
    <header class="editor-card-head">
      <div class="editor-title-block">
        <div class="legal-head-row">
          <h2>{{ t('settings.legal.title') }}</h2>
          <NTag v-if="snapshot" size="small" round :type="snapshot.source === 'database' ? 'success' : 'info'">
            {{ snapshot.source === 'database' ? t('settings.legal.sourceDatabase') : t('settings.legal.sourceDefault') }}
          </NTag>
        </div>
        <p class="editor-desc">{{ t('settings.legal.desc') }}</p>
      </div>
      <div v-if="snapshot || dirty" class="editor-meta-pills">
        <span v-if="snapshot" class="mono-pill tabular-num">{{ t('settings.shared.versionLabel', { version: snapshot.version }) }}</span>
        <span v-if="snapshot" class="status-pill" :class="snapshot.enabled ? 'status-pill--success' : 'status-pill--muted'">
          <span class="status-dot" :class="snapshot.enabled ? 'dot--success' : 'dot--muted'" />
          <span>{{ snapshot.enabled ? t('common.state.enabled') : t('common.state.inactive') }}</span>
        </span>
        <span v-if="dirty" class="status-pill status-pill--warning">
          <span class="status-dot dot--warning" />
          <span>{{ t('settings.shared.unsaved') }}</span>
        </span>
      </div>
    </header>

    <NAlert v-if="error" type="error" role="alert">{{ error }}</NAlert>
    <NAlert v-if="notice || localNotice" type="success" role="status">{{ notice || localNotice }}</NAlert>

    <div v-if="!draft && busy === 'read'" class="editor-loading-state">
      <span>{{ t('settings.legal.loading') }}</span>
    </div>
    <div v-else-if="!draft" class="editor-loading-state">
      <span>{{ t('settings.legal.notLoaded') }}</span>
      <NButton size="small" @click="load()">{{ t('common.action.reload') }}</NButton>
    </div>

    <NForm v-if="draft" :disabled="Boolean(busy)" label-placement="top" class="editor-form-stack" @submit.prevent="handleSave()">
      <!-- Global Enable & Registration Consent -->
      <div class="editor-subpanel legal-policy-panel">
        <div class="setting-toggle-box">
          <NCheckbox
            :checked="draft.enabled"
            data-testid="legal-enable-toggle"
            @update:checked="val => updateTop('enabled', val)"
          >
            {{ t('settings.legal.enableLabel') }}
          </NCheckbox>
          <p class="setting-toggle-help">{{ t('settings.legal.enableHelp') }}</p>
        </div>

        <div class="setting-toggle-box legal-sub-toggle">
          <NCheckbox
            :checked="draft.require_consent_on_register"
            :disabled="Boolean(busy) || !draft.enabled"
            data-testid="legal-require-consent-toggle"
            @update:checked="val => updateTop('require_consent_on_register', val)"
          >
            {{ t('settings.legal.requireConsentLabel') }}
          </NCheckbox>
          <p class="setting-toggle-help">{{ t('settings.legal.requireConsentHelp') }}</p>
        </div>
      </div>

      <!-- Document Selector -->
      <div class="editor-subpanel legal-docs-panel">
        <div class="legal-docs-header">
          <div>
            <h3>{{ t('settings.legal.docsSectionTitle') }}</h3>
            <p class="setting-toggle-help">{{ t('settings.legal.docsSectionDesc') }}</p>
          </div>
          <NButton
            size="small"
            secondary
            :disabled="Boolean(busy) || draft.documents.length >= MAX_LEGAL_DOCUMENTS"
            data-testid="legal-add-doc-btn"
            @click="addCustomDocument"
          >
            + {{ t('settings.legal.addCustomDoc') }}
          </NButton>
        </div>

        <div class="legal-doc-pills" role="tablist" :aria-label="t('settings.legal.docsSectionTitle')">
          <button
            v-for="(item, idx) in draft.documents"
            :key="`${item.slug}-${idx}`"
            type="button"
            role="tab"
            :aria-selected="idx === activeIndex"
            class="legal-doc-pill"
            :class="{ 'is-active': idx === activeIndex, 'is-disabled': !item.enabled }"
            :data-testid="`legal-doc-tab-${item.slug || idx}`"
            @click="activeIndex = idx"
          >
            <span class="legal-doc-pill-dot" :class="item.enabled ? 'is-on' : 'is-off'" aria-hidden="true" />
            <span class="legal-doc-pill-title">{{ localizedLegalTitle(item, locale) }}</span>
            <code class="legal-doc-pill-slug">{{ item.slug }}</code>
          </button>
        </div>

        <!-- Active Document Editor -->
        <div v-if="activeDoc" class="legal-editor-card" data-testid="legal-active-editor">
          <div class="legal-editor-top">
            <div class="legal-editor-badges">
              <NTag size="small" :type="isBuiltinLegalSlug(activeDoc.slug) ? 'info' : 'default'" round>
                {{ isBuiltinLegalSlug(activeDoc.slug) ? t('settings.legal.badgeBuiltin') : t('settings.legal.badgeCustom') }}
              </NTag>
              <code class="legal-path-code">/legal/{{ activeDoc.slug || 'slug' }}</code>
              <a
                v-if="activeSavedLiveHref"
                :href="activeSavedLiveHref"
                target="_blank"
                rel="noopener noreferrer"
                class="legal-live-link"
                data-testid="legal-open-live-link"
              >
                {{ t('settings.legal.openLivePage') }}
              </a>
            </div>
            <div class="legal-editor-top-actions">
              <NButton
                v-if="isBuiltinLegalSlug(activeDoc.slug)"
                size="tiny"
                secondary
                :disabled="Boolean(busy)"
                data-testid="legal-restore-default-btn"
                @click="restoreActiveBuiltinDefault"
              >
                {{ t('settings.legal.restoreDefaultDoc') }}
              </NButton>
              <NPopconfirm v-else @positive-click="removeCustomDocument(activeIndex)">
                <template #trigger>
                  <NButton size="tiny" quaternary type="error" :disabled="Boolean(busy)" data-testid="legal-remove-doc-btn">
                    {{ t('settings.legal.removeDoc') }}
                  </NButton>
                </template>
                {{ t('settings.legal.removeDocConfirm', { title: localizedLegalTitle(activeDoc, locale) }) }}
              </NPopconfirm>
            </div>
          </div>

          <div class="legal-doc-flags">
            <NCheckbox
              :checked="activeDoc.enabled"
              data-testid="legal-doc-enabled-toggle"
              @update:checked="val => updateActiveDoc('enabled', val)"
            >
              {{ t('settings.legal.docEnabledLabel') }}
            </NCheckbox>
            <NCheckbox
              :checked="activeDoc.require_consent"
              :disabled="Boolean(busy) || !activeDoc.enabled"
              data-testid="legal-doc-consent-toggle"
              @update:checked="val => updateActiveDoc('require_consent', val)"
            >
              {{ t('settings.legal.docRequireConsentLabel') }}
            </NCheckbox>
            <NCheckbox
              :checked="activeDoc.show_in_footer"
              :disabled="Boolean(busy) || !activeDoc.enabled"
              data-testid="legal-doc-footer-toggle"
              @update:checked="val => updateActiveDoc('show_in_footer', val)"
            >
              {{ t('settings.legal.docShowInFooterLabel') }}
            </NCheckbox>
          </div>

          <NFormItem v-if="!isBuiltinLegalSlug(activeDoc.slug)" :label="t('settings.legal.slugLabel')" for="legal-doc-slug">
            <NInput
              :value="activeDoc.slug"
              :maxlength="MAX_LEGAL_SLUG_CHARS"
              :placeholder="t('settings.legal.slugPlaceholder')"
              :input-props="{ id: 'legal-doc-slug', autocomplete: 'off', spellcheck: false }"
              @update:value="val => updateActiveDoc('slug', val)"
            >
              <template #prefix>
                <span class="legal-slug-prefix">/legal/</span>
              </template>
            </NInput>
          </NFormItem>

          <NTabs v-model:value="contentLang" type="line" size="small" class="legal-lang-tabs">
            <NTabPane name="zh" :tab="t('settings.legal.langTabZh')">
              <NFormItem :label="t('settings.legal.titleZhLabel')" for="legal-doc-title-zh">
                <NInput
                  :value="activeDoc.title_zh"
                  :maxlength="MAX_LEGAL_TITLE_CHARS"
                  :placeholder="t('settings.legal.titleZhPlaceholder')"
                  :input-props="{ id: 'legal-doc-title-zh' }"
                  @update:value="val => updateActiveDoc('title_zh', val)"
                />
              </NFormItem>
              <div class="legal-md-toolbar">
                <label for="legal-doc-content-zh" class="legal-md-label">{{ t('settings.legal.contentZhLabel') }}</label>
                <div class="legal-md-actions">
                  <span class="mono-pill tabular-num">{{ formatBytes(activeContentBytes) }} / 200 KB</span>
                  <NButton size="tiny" secondary :disabled="Boolean(busy)" data-testid="legal-preview-btn" @click="previewOpen = true">
                    {{ t('settings.legal.previewButton') }}
                  </NButton>
                </div>
              </div>
              <NInput
                type="textarea"
                :value="activeDoc.content_zh"
                :autosize="{ minRows: 14, maxRows: 26 }"
                class="legal-md-textarea"
                :placeholder="t('settings.legal.contentPlaceholder')"
                :input-props="{ id: 'legal-doc-content-zh' }"
                @update:value="val => updateActiveDoc('content_zh', val)"
              />
            </NTabPane>

            <NTabPane name="en" :tab="t('settings.legal.langTabEn')">
              <NFormItem :label="t('settings.legal.titleEnLabel')" for="legal-doc-title-en">
                <NInput
                  :value="activeDoc.title_en"
                  :maxlength="MAX_LEGAL_TITLE_CHARS"
                  :placeholder="t('settings.legal.titleEnPlaceholder')"
                  :input-props="{ id: 'legal-doc-title-en' }"
                  @update:value="val => updateActiveDoc('title_en', val)"
                />
              </NFormItem>
              <div class="legal-md-toolbar">
                <label for="legal-doc-content-en" class="legal-md-label">{{ t('settings.legal.contentEnLabel') }}</label>
                <div class="legal-md-actions">
                  <span class="mono-pill tabular-num">{{ formatBytes(activeContentBytes) }} / 200 KB</span>
                  <NButton size="tiny" secondary :disabled="Boolean(busy)" data-testid="legal-preview-btn-en" @click="previewOpen = true">
                    {{ t('settings.legal.previewButton') }}
                  </NButton>
                </div>
              </div>
              <NInput
                type="textarea"
                :value="activeDoc.content_en"
                :autosize="{ minRows: 14, maxRows: 26 }"
                class="legal-md-textarea"
                :placeholder="t('settings.legal.contentPlaceholder')"
                :input-props="{ id: 'legal-doc-content-en' }"
                @update:value="val => updateActiveDoc('content_en', val)"
              />
            </NTabPane>
          </NTabs>

          <p class="setting-toggle-help legal-vars-hint">
            {{ t('settings.legal.variablesHintPrefix') }}
            <code>&#123;&#123;company_name&#125;&#125;</code>
            <code>&#123;&#123;contact_email&#125;&#125;</code>
            <code>&#123;&#123;company_website&#125;&#125;</code>
            {{ t('settings.legal.variablesHintSuffix') }}
          </p>
        </div>
      </div>

      <footer class="editor-footer">
        <NButton size="small" secondary :loading="busy === 'read'" @click="reload">
          {{ t('settings.shared.reloadLatest') }}
        </NButton>
        <div class="editor-footer-primary">
          <NButton
            size="small"
            type="primary"
            attr-type="submit"
            :disabled="(!dirty && snapshot?.source === 'database') || conflict"
            :loading="busy === 'write'"
            data-testid="legal-save-btn"
          >
            {{ t('settings.legal.saveButton') }}
          </NButton>
        </div>
      </footer>
    </NForm>

    <LegalDocumentModal v-model:show="previewOpen" :preview-doc="previewDocument" />
  </section>
</template>

<style scoped src="../components/workspace-settings-shared.css"></style>
<style scoped>
.legal-settings {
  max-width: 960px;
}

.legal-head-row {
  display: flex;
  align-items: center;
  gap: 10px;
  flex-wrap: wrap;
}

.legal-policy-panel {
  display: flex;
  flex-direction: column;
  gap: 12px;
}

.legal-sub-toggle {
  padding-top: 8px;
  border-top: 1px solid var(--id-border-hairline);
}

.legal-docs-panel {
  display: flex;
  flex-direction: column;
  gap: 14px;
}

.legal-docs-header {
  display: flex;
  align-items: flex-start;
  justify-content: space-between;
  gap: 12px;
  flex-wrap: wrap;
}

.legal-docs-header h3 {
  margin: 0 0 2px;
  font-size: 14px;
  font-weight: 600;
  color: var(--id-text-primary);
}

.legal-doc-pills {
  display: flex;
  flex-wrap: wrap;
  gap: 8px;
}

.legal-doc-pill {
  appearance: none;
  display: inline-flex;
  align-items: center;
  gap: 7px;
  padding: 7px 12px;
  border-radius: 10px;
  border: 1px solid var(--id-border-subtle);
  background: var(--id-bg-surface);
  color: var(--id-text-primary);
  font-size: 13px;
  cursor: pointer;
  transition: border-color 150ms ease, background-color 150ms ease;
}

.legal-doc-pill:hover {
  border-color: var(--id-accent-primary);
}

.legal-doc-pill.is-active {
  border-color: var(--id-accent-primary);
  background: var(--id-bg-subtle);
  box-shadow: inset 0 0 0 1px var(--id-accent-primary);
}

.legal-doc-pill.is-disabled {
  opacity: 0.7;
}

.legal-doc-pill-dot {
  width: 7px;
  height: 7px;
  border-radius: 50%;
  flex-shrink: 0;
}

.legal-doc-pill-dot.is-on {
  background: var(--id-status-success-dot, #18a058);
}

.legal-doc-pill-dot.is-off {
  background: var(--id-text-muted);
}

.legal-doc-pill-title {
  font-weight: 500;
}

.legal-doc-pill-slug {
  font-family: var(--id-font-mono);
  font-size: 11px;
  color: var(--id-text-muted);
}

.legal-editor-card {
  border: 1px solid var(--id-border-subtle);
  border-radius: var(--id-radius-md);
  background: var(--id-bg-surface);
  padding: 16px;
  display: flex;
  flex-direction: column;
  gap: 14px;
}

.legal-editor-top {
  display: flex;
  align-items: center;
  justify-content: space-between;
  gap: 10px;
  flex-wrap: wrap;
}

.legal-editor-badges {
  display: flex;
  align-items: center;
  gap: 8px;
  flex-wrap: wrap;
}

.legal-path-code {
  font-family: var(--id-font-mono);
  font-size: 12px;
  color: var(--id-text-secondary);
  background: var(--id-bg-muted);
  padding: 2px 7px;
  border-radius: 6px;
}

.legal-live-link {
  font-size: 12.5px;
  font-weight: 500;
  color: var(--id-accent-primary);
  text-decoration: none;
}

.legal-live-link:hover {
  text-decoration: underline;
}

.legal-editor-top-actions {
  display: flex;
  align-items: center;
  gap: 8px;
}

.legal-doc-flags {
  display: flex;
  align-items: center;
  flex-wrap: wrap;
  gap: 10px 20px;
  padding: 10px 12px;
  border-radius: var(--id-radius-sm);
  background: var(--id-bg-canvas);
  border: 1px solid var(--id-border-hairline);
}

.legal-slug-prefix {
  font-family: var(--id-font-mono);
  font-size: 12px;
  color: var(--id-text-muted);
  user-select: none;
}

.legal-md-toolbar {
  display: flex;
  align-items: center;
  justify-content: space-between;
  gap: 8px;
  flex-wrap: wrap;
  margin-bottom: 8px;
}

.legal-md-label {
  font-size: 13px;
  font-weight: 500;
  color: var(--id-text-primary);
}

.legal-md-actions {
  display: flex;
  align-items: center;
  gap: 8px;
}

.legal-md-textarea :deep(textarea) {
  font-family: var(--id-font-mono);
  font-size: 12.5px;
  line-height: 1.6;
}

.legal-vars-hint {
  margin: 0;
  display: flex;
  align-items: center;
  flex-wrap: wrap;
  gap: 4px 6px;
}

.legal-vars-hint code {
  font-family: var(--id-font-mono);
  font-size: 11.5px;
  background: var(--id-bg-muted);
  padding: 1px 5px;
  border-radius: 4px;
}
</style>
