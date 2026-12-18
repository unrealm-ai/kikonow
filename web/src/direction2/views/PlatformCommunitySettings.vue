<script setup lang="ts">
import { computed, onMounted, ref } from 'vue';
import { NAlert, NButton, NForm, NFormItem, NInput, NSelect, NSwitch, NTag } from 'naive-ui';
import { platformSettings } from '../api/platform-settings';
import {
  MAX_COMMUNITY_CONTACTS,
  MAX_COMMUNITY_GROUPS,
  applyCommunitySettingsToPublic,
  defaultCommunityDraft,
  isSafeCommunityLink,
  isSafeCommunityQrSrc,
  isValidCommunityEmail,
  readQrFileAsDataUrl,
  type CommunityContactItem,
  type CommunityContactKind,
  type CommunityGroupItem,
  type CommunitySettings,
} from '../api/community';
import CommunityModal from '../components/CommunityModal.vue';
import { useVersionedPlatformSettings } from '../composables/useVersionedPlatformSettings';
import { t } from '../i18n';

interface Draft {
  enabled: boolean;
  groups: CommunityGroupItem[];
  contacts: CommunityContactItem[];
}

function cloneDraft(source: { enabled: boolean; groups: CommunityGroupItem[]; contacts: CommunityContactItem[] }): Draft {
  return {
    enabled: Boolean(source.enabled),
    groups: (source.groups || []).map(g => ({
      name: g.name || '',
      description: g.description || '',
      qr_image: g.qr_image || '',
      link_url: g.link_url || '',
    })),
    contacts: (source.contacts || []).map(c => ({
      kind: c.kind || 'other',
      label: c.label || '',
      value: c.value || '',
      description: c.description || '',
      qr_image: c.qr_image || '',
    })),
  };
}

function validate(d: Draft): string | undefined {
  if (d.groups.length > MAX_COMMUNITY_GROUPS) return t('settings.community.errorApiTooManyGroups');
  if (d.contacts.length > MAX_COMMUNITY_CONTACTS) return t('settings.community.errorApiTooManyContacts');
  if (d.enabled && d.groups.length === 0 && d.contacts.length === 0) {
    return t('settings.community.errorIncomplete');
  }
  for (let i = 0; i < d.groups.length; i++) {
    const g = d.groups[i]!;
    const idx = i + 1;
    if (!g.name.trim()) return t('settings.community.errorGroupNameRequired', { index: idx });
    const qr = g.qr_image.trim();
    const link = g.link_url.trim();
    if (!qr && !link) return t('settings.community.errorGroupTargetRequired', { index: idx });
    if (qr && !isSafeCommunityQrSrc(qr)) return t('settings.community.errorApiInvalidQr');
    if (link && !isSafeCommunityLink(link)) return t('settings.community.errorInvalidUrl');
  }
  for (let i = 0; i < d.contacts.length; i++) {
    const c = d.contacts[i]!;
    const idx = i + 1;
    if (!c.label.trim()) return t('settings.community.errorContactLabelRequired', { index: idx });
    const val = c.value.trim();
    const qr = c.qr_image.trim();
    if (qr && !isSafeCommunityQrSrc(qr)) return t('settings.community.errorApiInvalidQr');
    if (c.kind === 'email') {
      if (!isValidCommunityEmail(val)) return t('settings.community.errorInvalidEmail', { index: idx });
    } else if (c.kind === 'link') {
      if (!isSafeCommunityLink(val)) return t('settings.community.errorInvalidUrl');
    } else if (c.kind === 'phone') {
      if (!val) return t('settings.community.errorContactValueRequired', { index: idx });
    } else if (!val && !qr) {
      return t('settings.community.errorContactValueRequired', { index: idx });
    }
  }
  return undefined;
}

const { snapshot, draft, busy, error, notice, conflict, dirty, edit, load, save, discard } =
  useVersionedPlatformSettings<CommunitySettings, Draft>({
    read: platformSettings.community,
    write: async (d, current, signal) => {
      const saved = await platformSettings.saveCommunity(
        {
          expected_version: current.version,
          enabled: d.enabled,
          groups: d.groups.map(g => ({
            name: g.name.trim(),
            description: g.description.trim(),
            qr_image: g.qr_image.trim(),
            link_url: g.link_url.trim(),
          })),
          contacts: d.contacts.map(c => ({
            kind: c.kind,
            label: c.label.trim(),
            value: c.value.trim(),
            description: c.description.trim(),
            qr_image: c.qr_image.trim(),
          })),
        },
        signal,
      );
      applyCommunitySettingsToPublic(saved);
      return saved;
    },
    toDraft: s => cloneDraft(s),
    validate,
    errors: () => ({
      community_settings_incomplete: t('settings.community.errorIncomplete'),
      too_many_community_groups: t('settings.community.errorApiTooManyGroups'),
      too_many_community_contacts: t('settings.community.errorApiTooManyContacts'),
      community_qr_image_too_large: t('settings.community.errorQrTooLarge'),
      community_qr_total_too_large: t('settings.community.errorApiQrTotalTooLarge'),
      invalid_community_qr_image: t('settings.community.errorApiInvalidQr'),
      invalid_community_url: t('settings.community.errorInvalidUrl'),
      invalid_community_email: t('settings.community.errorInvalidEmail', { index: 1 }),
    }),
  });

const localError = ref('');
const localNotice = ref('');
const previewOpen = ref(false);
const uploadInput = ref<HTMLInputElement>();
const uploadTarget = ref<{ section: 'group' | 'contact'; index: number } | null>(null);

const contactKindOptions = computed<Array<{ label: string; value: CommunityContactKind }>>(() => [
  { label: t('settings.community.contactKindWechat'), value: 'wechat' },
  { label: t('settings.community.contactKindEmail'), value: 'email' },
  { label: t('settings.community.contactKindPhone'), value: 'phone' },
  { label: t('settings.community.contactKindLink'), value: 'link' },
  { label: t('settings.community.contactKindOther'), value: 'other' },
]);

function contactValuePlaceholder(kind: CommunityContactKind): string {
  switch (kind) {
    case 'wechat':
      return t('settings.community.contactValuePlaceholderWechat');
    case 'email':
      return t('settings.community.contactValuePlaceholderEmail');
    case 'phone':
      return t('settings.community.contactValuePlaceholderPhone');
    case 'link':
      return t('settings.community.contactValuePlaceholderLink');
    default:
      return t('settings.community.contactValuePlaceholderOther');
  }
}

function clearLocalStatus() {
  localError.value = '';
  localNotice.value = '';
}

function setEnabled(enabled: boolean) {
  clearLocalStatus();
  edit({ enabled });
}

function addGroup() {
  if (!draft.value || draft.value.groups.length >= MAX_COMMUNITY_GROUPS) return;
  clearLocalStatus();
  edit({
    groups: [...draft.value.groups, { name: '', description: '', qr_image: '', link_url: '' }],
  });
}

function updateGroup(index: number, patch: Partial<CommunityGroupItem>) {
  if (!draft.value) return;
  clearLocalStatus();
  const next = draft.value.groups.map((item, idx) => (idx === index ? { ...item, ...patch } : item));
  edit({ groups: next });
}

function removeGroup(index: number) {
  if (!draft.value) return;
  clearLocalStatus();
  edit({ groups: draft.value.groups.filter((_, idx) => idx !== index) });
}

function moveGroup(index: number, delta: -1 | 1) {
  if (!draft.value) return;
  const target = index + delta;
  if (target < 0 || target >= draft.value.groups.length) return;
  clearLocalStatus();
  const next = [...draft.value.groups];
  const [moved] = next.splice(index, 1);
  next.splice(target, 0, moved!);
  edit({ groups: next });
}

function addContact() {
  if (!draft.value || draft.value.contacts.length >= MAX_COMMUNITY_CONTACTS) return;
  clearLocalStatus();
  edit({
    contacts: [...draft.value.contacts, { kind: 'wechat', label: '', value: '', description: '', qr_image: '' }],
  });
}

function updateContact(index: number, patch: Partial<CommunityContactItem>) {
  if (!draft.value) return;
  clearLocalStatus();
  const next = draft.value.contacts.map((item, idx) => (idx === index ? { ...item, ...patch } : item));
  edit({ contacts: next });
}

function removeContact(index: number) {
  if (!draft.value) return;
  clearLocalStatus();
  edit({ contacts: draft.value.contacts.filter((_, idx) => idx !== index) });
}

function moveContact(index: number, delta: -1 | 1) {
  if (!draft.value) return;
  const target = index + delta;
  if (target < 0 || target >= draft.value.contacts.length) return;
  clearLocalStatus();
  const next = [...draft.value.contacts];
  const [moved] = next.splice(index, 1);
  next.splice(target, 0, moved!);
  edit({ contacts: next });
}

function triggerQrUpload(section: 'group' | 'contact', index: number) {
  clearLocalStatus();
  uploadTarget.value = { section, index };
  if (uploadInput.value) {
    uploadInput.value.value = '';
    uploadInput.value.click();
  }
}

async function onQrFileSelected(event: Event) {
  const input = event.target as HTMLInputElement | null;
  const file = input?.files?.[0];
  const target = uploadTarget.value;
  uploadTarget.value = null;
  if (!file || !target) return;
  try {
    const dataUrl = await readQrFileAsDataUrl(file);
    if (target.section === 'group') {
      updateGroup(target.index, { qr_image: dataUrl });
    } else {
      updateContact(target.index, { qr_image: dataUrl });
    }
  } catch (err) {
    localError.value = err instanceof Error ? err.message : t('settings.community.errorQrReadFailed');
  }
}

function restoreDefaults() {
  if (!draft.value || busy.value) return;
  clearLocalStatus();
  edit(cloneDraft(defaultCommunityDraft()));
  localNotice.value = t('settings.community.restoreDefaultNotice');
}

function handleDiscard() {
  clearLocalStatus();
  discard();
}

async function handleSave() {
  clearLocalStatus();
  return await save(snapshot.value?.source === 'default');
}

onMounted(() => void load());
defineExpose({ dirty, save: handleSave, discard: handleDiscard });
</script>

<template>
  <section class="platform-settings-editor community-settings" :aria-label="t('settings.community.title')">
    <header class="editor-card-head">
      <div class="editor-title-block">
        <div class="community-head-row">
          <h2>{{ t('settings.community.title') }}</h2>
          <NTag v-if="snapshot" size="small" round :type="snapshot.source === 'database' ? 'success' : 'info'">
            {{ snapshot.source === 'database' ? t('settings.community.sourceDatabase') : t('settings.community.sourceDefault') }}
          </NTag>
        </div>
        <p class="editor-desc">{{ t('settings.community.desc') }}</p>
      </div>
    </header>

    <NAlert v-if="error || localError" type="error">{{ error || localError }}</NAlert>
    <NAlert v-if="notice || localNotice" type="success">{{ notice || localNotice }}</NAlert>

    <input
      ref="uploadInput"
      type="file"
      accept="image/png,image/jpeg,image/webp"
      class="sr-file-input"
      data-testid="community-qr-file-input"
      @change="onQrFileSelected"
    />

    <NForm v-if="draft" :disabled="Boolean(busy)" @submit.prevent="handleSave()">
      <div class="community-toggle-box">
        <div class="community-toggle-copy">
          <strong>{{ t('settings.community.enableLabel') }}</strong>
          <p class="sub-desc">{{ t('settings.community.enableHint') }}</p>
        </div>
        <NSwitch
          :value="draft.enabled"
          :aria-label="t('settings.community.enableLabel')"
          data-testid="community-enabled-switch"
          @update:value="setEnabled"
        />
      </div>

      <!-- User Groups Section -->
      <section class="community-block">
        <div class="community-block-head">
          <div>
            <h3>{{ t('settings.community.groupsTitle') }}</h3>
            <p class="sub-desc">{{ t('settings.community.groupsDesc') }}</p>
          </div>
          <NButton
            size="small"
            secondary
            :disabled="Boolean(busy) || draft.groups.length >= MAX_COMMUNITY_GROUPS"
            data-testid="community-add-group"
            @click="addGroup"
          >
            + {{ t('settings.community.addGroup') }}
          </NButton>
        </div>

        <p v-if="!draft.groups.length" class="community-empty-hint">{{ t('settings.community.groupsEmpty') }}</p>

        <div v-else class="community-items-list">
          <article v-for="(group, idx) in draft.groups" :key="'edit-group-' + idx" class="community-item-card">
            <header class="community-item-head">
              <strong>{{ t('settings.community.groupItemTitle', { index: idx + 1 }) }}</strong>
              <div class="community-item-actions">
                <NButton size="tiny" quaternary :disabled="idx === 0 || Boolean(busy)" @click="moveGroup(idx, -1)">
                  {{ t('settings.community.moveUp') }}
                </NButton>
                <NButton
                  size="tiny"
                  quaternary
                  :disabled="idx === draft.groups.length - 1 || Boolean(busy)"
                  @click="moveGroup(idx, 1)"
                >
                  {{ t('settings.community.moveDown') }}
                </NButton>
                <NButton size="tiny" quaternary type="error" :disabled="Boolean(busy)" @click="removeGroup(idx)">
                  {{ t('settings.community.removeItem') }}
                </NButton>
              </div>
            </header>

            <div class="community-item-grid">
              <div class="community-item-fields">
                <NFormItem :label="t('settings.community.groupNameLabel')">
                  <NInput
                    :value="group.name"
                    :maxlength="80"
                    :placeholder="t('settings.community.groupNamePlaceholder')"
                    :input-props="{ id: `community-group-name-${idx}` }"
                    @update:value="name => updateGroup(idx, { name })"
                  />
                </NFormItem>
                <NFormItem :label="t('settings.community.groupDescLabel')">
                  <NInput
                    :value="group.description"
                    :maxlength="240"
                    :placeholder="t('settings.community.groupDescPlaceholder')"
                    :input-props="{ id: `community-group-desc-${idx}` }"
                    @update:value="description => updateGroup(idx, { description })"
                  />
                </NFormItem>
                <NFormItem :label="t('settings.community.groupLinkLabel')">
                  <NInput
                    :value="group.link_url"
                    :maxlength="512"
                    :placeholder="t('settings.community.groupLinkPlaceholder')"
                    :input-props="{ id: `community-group-link-${idx}` }"
                    @update:value="link_url => updateGroup(idx, { link_url })"
                  />
                </NFormItem>
                <NFormItem :label="t('settings.community.qrLabel')">
                  <div class="community-qr-input-row">
                    <NInput
                      :value="group.qr_image.startsWith('data:') ? '' : group.qr_image"
                      :placeholder="group.qr_image.startsWith('data:') ? t('settings.community.qrReplace') : t('settings.community.qrPlaceholder')"
                      :disabled="Boolean(busy) || group.qr_image.startsWith('data:')"
                      :input-props="{ id: `community-group-qr-${idx}` }"
                      @update:value="qr_image => updateGroup(idx, { qr_image })"
                    />
                    <NButton size="small" secondary :disabled="Boolean(busy)" @click="triggerQrUpload('group', idx)">
                      {{ group.qr_image ? t('settings.community.qrReplace') : t('settings.community.qrUpload') }}
                    </NButton>
                    <NButton
                      v-if="group.qr_image"
                      size="small"
                      quaternary
                      type="error"
                      :disabled="Boolean(busy)"
                      @click="updateGroup(idx, { qr_image: '' })"
                    >
                      {{ t('settings.community.qrClear') }}
                    </NButton>
                  </div>
                </NFormItem>
                <p class="community-qr-hint">{{ t('settings.community.qrHint') }}</p>
              </div>

              <div v-if="isSafeCommunityQrSrc(group.qr_image)" class="community-qr-preview">
                <img :src="group.qr_image" :alt="t('shell.community.qrAlt', { name: group.name || String(idx + 1) })" />
              </div>
            </div>
          </article>
        </div>
      </section>

      <!-- Contacts Section -->
      <section class="community-block">
        <div class="community-block-head">
          <div>
            <h3>{{ t('settings.community.contactsTitle') }}</h3>
            <p class="sub-desc">{{ t('settings.community.contactsDesc') }}</p>
          </div>
          <NButton
            size="small"
            secondary
            :disabled="Boolean(busy) || draft.contacts.length >= MAX_COMMUNITY_CONTACTS"
            data-testid="community-add-contact"
            @click="addContact"
          >
            + {{ t('settings.community.addContact') }}
          </NButton>
        </div>

        <p v-if="!draft.contacts.length" class="community-empty-hint">{{ t('settings.community.contactsEmpty') }}</p>

        <div v-else class="community-items-list">
          <article v-for="(contact, idx) in draft.contacts" :key="'edit-contact-' + idx" class="community-item-card">
            <header class="community-item-head">
              <strong>{{ t('settings.community.contactItemTitle', { index: idx + 1 }) }}</strong>
              <div class="community-item-actions">
                <NButton size="tiny" quaternary :disabled="idx === 0 || Boolean(busy)" @click="moveContact(idx, -1)">
                  {{ t('settings.community.moveUp') }}
                </NButton>
                <NButton
                  size="tiny"
                  quaternary
                  :disabled="idx === draft.contacts.length - 1 || Boolean(busy)"
                  @click="moveContact(idx, 1)"
                >
                  {{ t('settings.community.moveDown') }}
                </NButton>
                <NButton size="tiny" quaternary type="error" :disabled="Boolean(busy)" @click="removeContact(idx)">
                  {{ t('settings.community.removeItem') }}
                </NButton>
              </div>
            </header>

            <div class="community-item-grid">
              <div class="community-item-fields">
                <div class="community-two-col">
                  <NFormItem :label="t('settings.community.contactKindLabel')">
                    <NSelect
                      :value="contact.kind"
                      :options="contactKindOptions"
                      :disabled="Boolean(busy)"
                      @update:value="kind => updateContact(idx, { kind })"
                    />
                  </NFormItem>
                  <NFormItem :label="t('settings.community.contactLabelField')">
                    <NInput
                      :value="contact.label"
                      :maxlength="80"
                      :placeholder="t('settings.community.contactLabelPlaceholder')"
                      :input-props="{ id: `community-contact-label-${idx}` }"
                      @update:value="label => updateContact(idx, { label })"
                    />
                  </NFormItem>
                </div>
                <NFormItem :label="t('settings.community.contactValueLabel')">
                  <NInput
                    :value="contact.value"
                    :maxlength="500"
                    :placeholder="contactValuePlaceholder(contact.kind)"
                    :input-props="{ id: `community-contact-value-${idx}` }"
                    @update:value="value => updateContact(idx, { value })"
                  />
                </NFormItem>
                <NFormItem :label="t('settings.community.contactDescLabel')">
                  <NInput
                    :value="contact.description"
                    :maxlength="240"
                    :placeholder="t('settings.community.contactDescPlaceholder')"
                    :input-props="{ id: `community-contact-desc-${idx}` }"
                    @update:value="description => updateContact(idx, { description })"
                  />
                </NFormItem>
                <NFormItem v-if="contact.kind === 'wechat' || contact.kind === 'other'" :label="t('settings.community.qrLabel')">
                  <div class="community-qr-input-row">
                    <NInput
                      :value="contact.qr_image.startsWith('data:') ? '' : contact.qr_image"
                      :placeholder="contact.qr_image.startsWith('data:') ? t('settings.community.qrReplace') : t('settings.community.qrPlaceholder')"
                      :disabled="Boolean(busy) || contact.qr_image.startsWith('data:')"
                      :input-props="{ id: `community-contact-qr-${idx}` }"
                      @update:value="qr_image => updateContact(idx, { qr_image })"
                    />
                    <NButton size="small" secondary :disabled="Boolean(busy)" @click="triggerQrUpload('contact', idx)">
                      {{ contact.qr_image ? t('settings.community.qrReplace') : t('settings.community.qrUpload') }}
                    </NButton>
                    <NButton
                      v-if="contact.qr_image"
                      size="small"
                      quaternary
                      type="error"
                      :disabled="Boolean(busy)"
                      @click="updateContact(idx, { qr_image: '' })"
                    >
                      {{ t('settings.community.qrClear') }}
                    </NButton>
                  </div>
                </NFormItem>
              </div>

              <div v-if="isSafeCommunityQrSrc(contact.qr_image)" class="community-qr-preview">
                <img :src="contact.qr_image" :alt="t('shell.community.qrAlt', { name: contact.label || String(idx + 1) })" />
              </div>
            </div>
          </article>
        </div>
      </section>

      <div class="editor-footer community-footer">
        <div class="community-footer-left">
          <NButton size="small" secondary :loading="busy === 'read'" @click="load(dirty)">
            {{ t('settings.shared.reloadLatest') }}
          </NButton>
          <NButton size="small" secondary :disabled="Boolean(busy)" @click="restoreDefaults">
            {{ t('settings.community.restoreDefault') }}
          </NButton>
          <NButton size="small" secondary :disabled="Boolean(busy)" @click="previewOpen = true">
            {{ t('settings.community.previewButton') }}
          </NButton>
        </div>
        <NButton
          size="small"
          type="primary"
          attr-type="submit"
          :disabled="(!dirty && snapshot?.source === 'database') || conflict"
          :loading="busy === 'write'"
          data-testid="community-save-btn"
        >
          {{ t('settings.community.saveButton') }}
        </NButton>
      </div>
    </NForm>

    <NButton v-else size="small" :loading="busy === 'read'" @click="load()">
      {{ t('settings.shared.reloadLatest') }}
    </NButton>

    <CommunityModal v-if="draft" v-model:show="previewOpen" :info="draft" />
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

.community-head-row {
  display: flex;
  align-items: center;
  gap: 10px;
  flex-wrap: wrap;
}

.community-toggle-box {
  display: flex;
  align-items: center;
  justify-content: space-between;
  gap: 16px;
  padding: 14px 16px;
  background: var(--id-bg-canvas);
  border: 1px solid var(--id-border-subtle);
  border-radius: var(--id-radius-md);
  margin-bottom: 18px;
}

.community-toggle-copy {
  display: flex;
  flex-direction: column;
  gap: 4px;
}

.community-toggle-copy strong {
  font-size: 14px;
  color: var(--id-text-primary);
}

.community-block {
  display: flex;
  flex-direction: column;
  gap: 12px;
  margin-bottom: 22px;
}

.community-block-head {
  display: flex;
  align-items: flex-start;
  justify-content: space-between;
  gap: 12px;
  flex-wrap: wrap;
}

.community-block-head h3 {
  margin: 0 0 2px;
  font-size: 14px;
  font-weight: 600;
  color: var(--id-text-primary);
}

.community-empty-hint {
  margin: 0;
  padding: 16px;
  border-radius: var(--id-radius-md);
  border: 1px dashed var(--id-border-subtle);
  text-align: center;
  font-size: 13px;
  color: var(--id-text-muted);
}

.community-items-list {
  display: flex;
  flex-direction: column;
  gap: 12px;
}

.community-item-card {
  border: 1px solid var(--id-border-subtle);
  border-radius: var(--id-radius-md);
  background: var(--id-bg-canvas);
  padding: 14px 16px;
  display: flex;
  flex-direction: column;
  gap: 12px;
}

.community-item-head {
  display: flex;
  align-items: center;
  justify-content: space-between;
  gap: 12px;
  padding-bottom: 8px;
  border-bottom: 1px solid var(--id-border-hairline);
}

.community-item-head strong {
  font-size: 13px;
  font-weight: 600;
  color: var(--id-text-primary);
}

.community-item-actions {
  display: flex;
  align-items: center;
  gap: 4px;
}

.community-item-grid {
  display: grid;
  grid-template-columns: minmax(0, 1fr) auto;
  gap: 16px;
  align-items: start;
}

.community-item-fields {
  min-width: 0;
}

.community-two-col {
  display: grid;
  grid-template-columns: 180px minmax(0, 1fr);
  gap: 12px;
}

.community-qr-input-row {
  display: flex;
  align-items: center;
  gap: 8px;
  width: 100%;
  flex-wrap: wrap;
}

.community-qr-input-row > :first-child {
  flex: 1 1 200px;
  min-width: 0;
}

.community-qr-hint {
  margin: -8px 0 4px;
  font-size: 12px;
  color: var(--id-text-muted);
}

.community-qr-preview {
  width: 124px;
  background: #ffffff;
  border: 1px solid var(--id-border-subtle);
  border-radius: 10px;
  padding: 6px;
}

.community-qr-preview img {
  display: block;
  width: 100%;
  max-height: 170px;
  object-fit: contain;
  border-radius: 6px;
}

.community-footer {
  display: flex;
  align-items: center;
  justify-content: space-between;
  gap: 12px;
  flex-wrap: wrap;
}

.community-footer-left {
  display: flex;
  align-items: center;
  gap: 8px;
  flex-wrap: wrap;
}

@media (max-width: 720px) {
  .community-item-grid,
  .community-two-col {
    grid-template-columns: 1fr;
  }

  .community-qr-preview {
    width: 140px;
  }
}
</style>
