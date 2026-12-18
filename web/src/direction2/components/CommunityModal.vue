<script setup lang="ts">
import { computed, onUnmounted, ref, watch } from 'vue';
import {
  communityInfo,
  isSafeCommunityLink,
  isSafeCommunityQrSrc,
  type CommunityContactItem,
  type CommunityContactKind,
  type CommunityPublicInfo,
} from '../api/community';
import { useI18n } from '../i18n';

const props = withDefaults(
  defineProps<{
    show: boolean;
    info?: CommunityPublicInfo | null | undefined;
    theme?: 'light' | 'dark' | undefined;
  }>(),
  {
    info: undefined,
    theme: 'light',
  },
);

const emit = defineEmits<{
  (e: 'update:show', value: boolean): void;
}>();

const { t } = useI18n();
const copiedKey = ref('');
const copyErrorKey = ref('');
let copyTimer: ReturnType<typeof setTimeout> | undefined;

const activeInfo = computed<CommunityPublicInfo>(() => props.info ?? communityInfo.value);
const visibleGroups = computed(() =>
  (activeInfo.value.groups || []).filter(g => g.name.trim() && (isSafeCommunityQrSrc(g.qr_image) || isSafeCommunityLink(g.link_url))),
);
const visibleContacts = computed(() =>
  (activeInfo.value.contacts || []).filter(c => c.label.trim() && (c.value.trim() || isSafeCommunityQrSrc(c.qr_image))),
);

function close() {
  emit('update:show', false);
}

function kindLabel(kind: CommunityContactKind): string {
  switch (kind) {
    case 'wechat':
      return t('shell.community.kindWechat');
    case 'email':
      return t('shell.community.kindEmail');
    case 'phone':
      return t('shell.community.kindPhone');
    case 'link':
      return t('shell.community.kindLink');
    default:
      return t('shell.community.kindOther');
  }
}

function contactHref(item: CommunityContactItem): string {
  const val = item.value.trim();
  if (!val) return '';
  if (item.kind === 'email') return `mailto:${val}`;
  if (item.kind === 'phone') return `tel:${val.replace(/\s+/g, '')}`;
  if (item.kind === 'link' && isSafeCommunityLink(val)) return val;
  return '';
}

function contactActionLabel(item: CommunityContactItem): string {
  if (item.kind === 'email') return t('shell.community.sendEmail');
  if (item.kind === 'phone') return t('shell.community.callPhone');
  return t('shell.community.openLink');
}

async function copyText(key: string, text: string) {
  if (!text) return;
  if (copyTimer) clearTimeout(copyTimer);
  copyErrorKey.value = '';
  try {
    if (typeof navigator !== 'undefined' && navigator.clipboard?.writeText) {
      await navigator.clipboard.writeText(text);
    } else {
      const textarea = document.createElement('textarea');
      textarea.value = text;
      textarea.style.position = 'fixed';
      textarea.style.opacity = '0';
      document.body.appendChild(textarea);
      textarea.select();
      const ok = document.execCommand('copy');
      textarea.remove();
      if (!ok) throw new Error('copy_failed');
    }
    copiedKey.value = key;
  } catch {
    copiedKey.value = '';
    copyErrorKey.value = key;
  }
  copyTimer = setTimeout(() => {
    copiedKey.value = '';
    copyErrorKey.value = '';
  }, 2200);
}

function handleKeydown(event: KeyboardEvent) {
  if (event.key === 'Escape' && props.show) {
    event.stopPropagation();
    close();
  }
}

watch(
  () => props.show,
  visible => {
    if (typeof window === 'undefined') return;
    if (visible) {
      window.addEventListener('keydown', handleKeydown);
    } else {
      window.removeEventListener('keydown', handleKeydown);
    }
  },
  { immediate: true },
);

onUnmounted(() => {
  if (copyTimer) clearTimeout(copyTimer);
  if (typeof window !== 'undefined') {
    window.removeEventListener('keydown', handleKeydown);
  }
});
</script>

<template>
  <Teleport to="body">
    <div
      v-if="show"
      class="kiko-community-backdrop"
      :class="{ 'is-dark': theme === 'dark' }"
      role="presentation"
      data-testid="community-modal-backdrop"
      @click.self="close"
    >
      <section
        class="kiko-community-dialog"
        role="dialog"
        aria-modal="true"
        :aria-label="t('shell.community.modalTitle')"
        data-testid="community-modal"
      >
        <header class="kiko-community-head">
          <div class="kiko-community-title-group">
            <h2>{{ t('shell.community.modalTitle') }}</h2>
            <p>{{ t('shell.community.modalSubtitle') }}</p>
          </div>
          <button
            type="button"
            class="kiko-community-close"
            :aria-label="t('shell.community.close')"
            @click="close"
          >
            <svg width="16" height="16" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2" stroke-linecap="round" aria-hidden="true">
              <path d="M18 6 6 18M6 6l12 12" />
            </svg>
          </button>
        </header>

        <div class="kiko-community-body">
          <p v-if="!visibleGroups.length && !visibleContacts.length" class="kiko-community-empty">
            {{ t('shell.community.empty') }}
          </p>

          <section v-if="visibleGroups.length" class="kiko-community-section">
            <h3 class="kiko-community-section-title">{{ t('shell.community.groupsHeading') }}</h3>
            <div class="kiko-community-groups" :class="{ 'is-single': visibleGroups.length === 1 }">
              <article v-for="(group, idx) in visibleGroups" :key="'g-' + idx" class="kiko-community-group-card">
                <div v-if="isSafeCommunityQrSrc(group.qr_image)" class="kiko-community-qr-frame">
                  <img :src="group.qr_image" :alt="t('shell.community.qrAlt', { name: group.name })" loading="lazy" />
                </div>
                <div class="kiko-community-group-meta">
                  <strong>{{ group.name }}</strong>
                  <p v-if="group.description">{{ group.description }}</p>
                  <a
                    v-if="isSafeCommunityLink(group.link_url)"
                    :href="group.link_url"
                    target="_blank"
                    rel="noopener noreferrer"
                    class="kiko-community-join-btn"
                  >
                    {{ t('shell.community.joinGroup') }} ↗
                  </a>
                </div>
              </article>
            </div>
          </section>

          <section v-if="visibleContacts.length" class="kiko-community-section">
            <h3 class="kiko-community-section-title">{{ t('shell.community.contactsHeading') }}</h3>
            <div class="kiko-community-contacts">
              <article v-for="(contact, idx) in visibleContacts" :key="'c-' + idx" class="kiko-community-contact-card">
                <div v-if="isSafeCommunityQrSrc(contact.qr_image)" class="kiko-community-contact-qr">
                  <img :src="contact.qr_image" :alt="t('shell.community.qrAlt', { name: contact.label })" loading="lazy" />
                </div>
                <div class="kiko-community-contact-main">
                  <div class="kiko-community-contact-top">
                    <span class="kiko-community-kind-pill">{{ kindLabel(contact.kind) }}</span>
                    <strong>{{ contact.label }}</strong>
                  </div>
                  <p v-if="contact.value" class="kiko-community-contact-value">{{ contact.value }}</p>
                  <p v-if="contact.description" class="kiko-community-contact-desc">{{ contact.description }}</p>
                  <div class="kiko-community-contact-actions">
                    <a
                      v-if="contactHref(contact)"
                      :href="contactHref(contact)"
                      :target="contact.kind === 'link' ? '_blank' : undefined"
                      :rel="contact.kind === 'link' ? 'noopener noreferrer' : undefined"
                      class="kiko-community-action-link"
                    >
                      {{ contactActionLabel(contact) }}<span v-if="contact.kind === 'link'"> ↗</span>
                    </a>
                    <button
                      v-if="contact.value && contact.kind !== 'link'"
                      type="button"
                      class="kiko-community-copy-btn"
                      @click="copyText(`c-${idx}`, contact.value)"
                    >
                      {{
                        copiedKey === `c-${idx}`
                          ? t('shell.community.copied')
                          : copyErrorKey === `c-${idx}`
                            ? t('shell.community.copyFailed')
                            : t('shell.community.copy')
                      }}
                    </button>
                  </div>
                </div>
              </article>
            </div>
          </section>
        </div>
      </section>
    </div>
  </Teleport>
</template>

<style scoped>
.kiko-community-backdrop {
  --cm-bg: #ffffff;
  --cm-card-bg: #f8faf9;
  --cm-border: #e2e8e5;
  --cm-text: #111815;
  --cm-muted: #5a6b63;
  --cm-accent: #159f73;
  --cm-accent-soft: rgba(43, 207, 153, 0.14);
  --cm-accent-text: #0f7656;
  --cm-pill-bg: #eef3f1;
  --cm-shadow: 0 24px 64px rgba(15, 23, 20, 0.22);

  position: fixed;
  inset: 0;
  z-index: 2600;
  background: rgba(11, 18, 16, 0.56);
  backdrop-filter: blur(6px);
  -webkit-backdrop-filter: blur(6px);
  display: flex;
  align-items: center;
  justify-content: center;
  padding: 20px;
}

.kiko-community-backdrop.is-dark {
  --cm-bg: #111816;
  --cm-card-bg: #18221f;
  --cm-border: rgba(255, 255, 255, 0.12);
  --cm-text: #f1f6f4;
  --cm-muted: #9eb0a9;
  --cm-accent: #2bcf99;
  --cm-accent-soft: rgba(43, 207, 153, 0.16);
  --cm-accent-text: #3ee2ab;
  --cm-pill-bg: rgba(255, 255, 255, 0.08);
  --cm-shadow: 0 28px 72px rgba(0, 0, 0, 0.56);
}

.kiko-community-dialog {
  width: min(640px, 100%);
  max-height: min(86vh, 760px);
  display: flex;
  flex-direction: column;
  background: var(--cm-bg);
  color: var(--cm-text);
  border: 1px solid var(--cm-border);
  border-radius: 16px;
  box-shadow: var(--cm-shadow);
  overflow: hidden;
  font-family: -apple-system, BlinkMacSystemFont, 'PingFang SC', 'Segoe UI', system-ui, sans-serif;
}

.kiko-community-head {
  display: flex;
  align-items: flex-start;
  justify-content: space-between;
  gap: 16px;
  padding: 20px 22px 16px;
  border-bottom: 1px solid var(--cm-border);
}

.kiko-community-title-group h2 {
  margin: 0;
  font-size: 18px;
  line-height: 1.35;
  font-weight: 600;
  color: var(--cm-text);
}

.kiko-community-title-group p {
  margin: 4px 0 0;
  font-size: 13px;
  line-height: 1.5;
  color: var(--cm-muted);
}

.kiko-community-close {
  flex: 0 0 auto;
  width: 32px;
  height: 32px;
  border-radius: 8px;
  border: 1px solid transparent;
  background: transparent;
  color: var(--cm-muted);
  display: inline-flex;
  align-items: center;
  justify-content: center;
  cursor: pointer;
  transition: background-color 150ms ease, color 150ms ease;
}

.kiko-community-close:hover {
  background: var(--cm-pill-bg);
  color: var(--cm-text);
}

.kiko-community-body {
  padding: 18px 22px 22px;
  overflow-y: auto;
  display: flex;
  flex-direction: column;
  gap: 20px;
}

.kiko-community-empty {
  margin: 12px 0;
  text-align: center;
  font-size: 14px;
  color: var(--cm-muted);
}

.kiko-community-section {
  display: flex;
  flex-direction: column;
  gap: 12px;
}

.kiko-community-section-title {
  margin: 0;
  font-size: 13px;
  font-weight: 600;
  letter-spacing: 0.02em;
  color: var(--cm-muted);
}

.kiko-community-groups {
  display: grid;
  grid-template-columns: repeat(auto-fit, minmax(220px, 1fr));
  gap: 14px;
}

.kiko-community-groups.is-single {
  grid-template-columns: minmax(0, 1fr);
}

.kiko-community-group-card {
  background: var(--cm-card-bg);
  border: 1px solid var(--cm-border);
  border-radius: 12px;
  padding: 16px;
  display: flex;
  flex-direction: column;
  align-items: center;
  text-align: center;
  gap: 12px;
}

.kiko-community-qr-frame {
  width: 100%;
  max-width: 240px;
  background: #ffffff;
  border: 1px solid rgba(17, 24, 21, 0.08);
  border-radius: 10px;
  padding: 8px;
  display: flex;
  align-items: center;
  justify-content: center;
}

.kiko-community-qr-frame img {
  display: block;
  width: 100%;
  max-height: 290px;
  object-fit: contain;
  border-radius: 6px;
}

.kiko-community-group-meta {
  display: flex;
  flex-direction: column;
  align-items: center;
  gap: 6px;
  width: 100%;
}

.kiko-community-group-meta strong {
  font-size: 15px;
  font-weight: 600;
  color: var(--cm-text);
  word-break: break-word;
}

.kiko-community-group-meta p {
  margin: 0;
  font-size: 13px;
  line-height: 1.55;
  color: var(--cm-muted);
  word-break: break-word;
}

.kiko-community-join-btn {
  margin-top: 4px;
  display: inline-flex;
  align-items: center;
  justify-content: center;
  gap: 4px;
  padding: 6px 14px;
  border-radius: 8px;
  background: var(--cm-accent);
  color: #ffffff;
  font-size: 13px;
  font-weight: 500;
  text-decoration: none;
  transition: opacity 150ms ease;
}

.kiko-community-join-btn:hover {
  opacity: 0.9;
}

.kiko-community-contacts {
  display: flex;
  flex-direction: column;
  gap: 10px;
}

.kiko-community-contact-card {
  background: var(--cm-card-bg);
  border: 1px solid var(--cm-border);
  border-radius: 12px;
  padding: 14px 16px;
  display: flex;
  align-items: flex-start;
  gap: 14px;
}

.kiko-community-contact-qr {
  flex: 0 0 92px;
  width: 92px;
  background: #ffffff;
  border: 1px solid rgba(17, 24, 21, 0.08);
  border-radius: 8px;
  padding: 5px;
}

.kiko-community-contact-qr img {
  display: block;
  width: 100%;
  max-height: 124px;
  object-fit: contain;
  border-radius: 4px;
}

.kiko-community-contact-main {
  min-width: 0;
  flex: 1 1 auto;
  display: flex;
  flex-direction: column;
  gap: 4px;
}

.kiko-community-contact-top {
  display: flex;
  align-items: center;
  gap: 8px;
  flex-wrap: wrap;
}

.kiko-community-kind-pill {
  font-size: 11px;
  font-weight: 600;
  padding: 2px 7px;
  border-radius: 999px;
  background: var(--cm-accent-soft);
  color: var(--cm-accent-text);
  white-space: nowrap;
}

.kiko-community-contact-top strong {
  font-size: 14px;
  font-weight: 600;
  color: var(--cm-text);
  word-break: break-word;
}

.kiko-community-contact-value {
  margin: 0;
  font-size: 13px;
  font-family: ui-monospace, SFMono-Regular, Menlo, Monaco, Consolas, monospace;
  color: var(--cm-text);
  word-break: break-all;
}

.kiko-community-contact-desc {
  margin: 0;
  font-size: 12.5px;
  line-height: 1.5;
  color: var(--cm-muted);
  word-break: break-word;
}

.kiko-community-contact-actions {
  margin-top: 6px;
  display: flex;
  align-items: center;
  gap: 8px;
  flex-wrap: wrap;
}

.kiko-community-action-link,
.kiko-community-copy-btn {
  display: inline-flex;
  align-items: center;
  gap: 4px;
  padding: 4px 10px;
  border-radius: 6px;
  border: 1px solid var(--cm-border);
  background: var(--cm-bg);
  color: var(--cm-text);
  font-size: 12px;
  font-weight: 500;
  text-decoration: none;
  cursor: pointer;
  transition: border-color 150ms ease, color 150ms ease, background-color 150ms ease;
}

.kiko-community-action-link:hover,
.kiko-community-copy-btn:hover {
  border-color: var(--cm-accent);
  color: var(--cm-accent-text);
}

@media (max-width: 560px) {
  .kiko-community-backdrop {
    padding: 12px;
  }

  .kiko-community-head {
    padding: 16px 16px 12px;
  }

  .kiko-community-body {
    padding: 14px 16px 18px;
  }

  .kiko-community-contact-card {
    flex-direction: column;
  }
}
</style>
