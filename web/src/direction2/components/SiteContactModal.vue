<script setup lang="ts">
import { computed, onUnmounted, ref, watch } from 'vue';
import {
  isSafeSiteLink,
  isSafeSiteQrSrc,
  isValidSiteEmail,
  siteInfo,
  type SitePublicInfo,
} from '../api/site';
import { useI18n } from '../i18n';

const props = withDefaults(
  defineProps<{
    show: boolean;
    info?: SitePublicInfo | null | undefined;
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

const activeInfo = computed<SitePublicInfo>(() => props.info ?? siteInfo.value);
const visibleQr = computed(() => {
  const qr = (activeInfo.value.wechat_group_qr || '').trim();
  return isSafeSiteQrSrc(qr) ? qr : '';
});
const visibleEmails = computed(() =>
  (activeInfo.value.contact_emails || [])
    .map(email => email.trim())
    .filter(email => isValidSiteEmail(email)),
);
const visiblePhone = computed(() => (activeInfo.value.contact_phone || '').trim());
const hasDirectContact = computed(() => visibleEmails.value.length > 0 || Boolean(visiblePhone.value));
const visibleCompanyName = computed(() => (activeInfo.value.company_name || '').trim());
const visibleCompanyWebsite = computed(() => {
  const url = (activeInfo.value.company_website || '').trim();
  return isSafeSiteLink(url) ? url : '';
});
const hasAnyContent = computed(() =>
  Boolean(visibleQr.value || hasDirectContact.value || visibleCompanyName.value || visibleCompanyWebsite.value),
);

function close() {
  emit('update:show', false);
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
      class="kiko-site-contact-backdrop"
      :class="{ 'is-dark': theme === 'dark' }"
      role="presentation"
      data-testid="site-contact-modal-backdrop"
      @click.self="close"
    >
      <section
        class="kiko-site-contact-dialog"
        role="dialog"
        aria-modal="true"
        :aria-label="t('shell.siteContact.modalTitle')"
        data-testid="site-contact-modal"
      >
        <header class="kiko-site-contact-head">
          <div class="kiko-site-contact-title-group">
            <h2>{{ t('shell.siteContact.modalTitle') }}</h2>
            <p v-if="visibleQr && hasDirectContact">{{ t('shell.siteContact.modalSubtitle') }}</p>
          </div>
          <button
            type="button"
            class="kiko-site-contact-close"
            :aria-label="t('shell.siteContact.close')"
            @click="close"
          >
            <svg width="16" height="16" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2" stroke-linecap="round" aria-hidden="true">
              <path d="M18 6 6 18M6 6l12 12" />
            </svg>
          </button>
        </header>

        <div class="kiko-site-contact-body">
          <p v-if="!hasAnyContent" class="kiko-site-contact-empty">
            {{ t('shell.siteContact.empty') }}
          </p>

          <section v-if="visibleQr" class="kiko-site-contact-section">
            <h3 class="kiko-site-contact-section-title">{{ t('shell.siteContact.wechatGroupHeading') }}</h3>
            <div class="kiko-site-qr-card">
              <div class="kiko-site-qr-frame">
                <img :src="visibleQr" :alt="t('shell.siteContact.wechatGroupQrAlt')" loading="lazy" />
              </div>
              <p class="kiko-site-qr-hint">{{ t('shell.siteContact.wechatGroupHint') }}</p>
            </div>
          </section>

          <section v-if="hasDirectContact" class="kiko-site-contact-section">
            <h3 class="kiko-site-contact-section-title">{{ t('shell.siteContact.contactsHeading') }}</h3>
            <div class="kiko-site-contact-list">
              <article v-for="(email, idx) in visibleEmails" :key="'e-' + idx" class="kiko-site-contact-card">
                <div class="kiko-site-contact-main">
                  <div class="kiko-site-contact-top">
                    <span class="kiko-site-kind-pill">{{ t('shell.siteContact.kindEmail') }}</span>
                    <span class="kiko-site-contact-value">{{ email }}</span>
                  </div>
                  <div class="kiko-site-contact-actions">
                    <a :href="`mailto:${email}`" class="kiko-site-action-link">
                      {{ t('shell.siteContact.sendEmail') }}
                    </a>
                    <button
                      type="button"
                      class="kiko-site-copy-btn"
                      @click="copyText(`e-${idx}`, email)"
                    >
                      {{
                        copiedKey === `e-${idx}`
                          ? t('shell.siteContact.copied')
                          : copyErrorKey === `e-${idx}`
                            ? t('shell.siteContact.copyFailed')
                            : t('shell.siteContact.copy')
                      }}
                    </button>
                  </div>
                </div>
              </article>

              <article v-if="visiblePhone" class="kiko-site-contact-card">
                <div class="kiko-site-contact-main">
                  <div class="kiko-site-contact-top">
                    <span class="kiko-site-kind-pill">{{ t('shell.siteContact.kindPhone') }}</span>
                    <span class="kiko-site-contact-value">{{ visiblePhone }}</span>
                  </div>
                  <div class="kiko-site-contact-actions">
                    <a :href="`tel:${visiblePhone.replace(/\s+/g, '')}`" class="kiko-site-action-link">
                      {{ t('shell.siteContact.callPhone') }}
                    </a>
                    <button
                      type="button"
                      class="kiko-site-copy-btn"
                      @click="copyText('phone', visiblePhone)"
                    >
                      {{
                        copiedKey === 'phone'
                          ? t('shell.siteContact.copied')
                          : copyErrorKey === 'phone'
                            ? t('shell.siteContact.copyFailed')
                            : t('shell.siteContact.copy')
                      }}
                    </button>
                  </div>
                </div>
              </article>
            </div>
          </section>

          <footer v-if="visibleCompanyName || visibleCompanyWebsite" class="kiko-site-contact-company">
            <span class="kiko-site-company-label">{{ t('shell.siteContact.companyHeading') }}</span>
            <a
              v-if="visibleCompanyWebsite"
              :href="visibleCompanyWebsite"
              target="_blank"
              rel="noopener noreferrer"
              class="kiko-site-company-link"
            >
              {{ visibleCompanyName || visibleCompanyWebsite }}
            </a>
            <span v-else class="kiko-site-company-text">{{ visibleCompanyName }}</span>
          </footer>
        </div>
      </section>
    </div>
  </Teleport>
</template>

<style scoped>
.kiko-site-contact-backdrop {
  --sc-bg: #ffffff;
  --sc-card-bg: #f8faf9;
  --sc-border: #e2e8e5;
  --sc-text: #111815;
  --sc-muted: #5a6b63;
  --sc-accent: #159f73;
  --sc-accent-soft: rgba(43, 207, 153, 0.14);
  --sc-accent-text: #0f7656;
  --sc-pill-bg: #eef3f1;
  --sc-shadow: 0 24px 64px rgba(15, 23, 20, 0.22);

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

.kiko-site-contact-backdrop.is-dark {
  --sc-bg: #111816;
  --sc-card-bg: #18221f;
  --sc-border: rgba(255, 255, 255, 0.12);
  --sc-text: #f1f6f4;
  --sc-muted: #9eb0a9;
  --sc-accent: #2bcf99;
  --sc-accent-soft: rgba(43, 207, 153, 0.16);
  --sc-accent-text: #3ee2ab;
  --sc-pill-bg: rgba(255, 255, 255, 0.08);
  --sc-shadow: 0 28px 72px rgba(0, 0, 0, 0.56);
}

.kiko-site-contact-dialog {
  width: min(520px, 100%);
  max-height: min(86vh, 720px);
  display: flex;
  flex-direction: column;
  background: var(--sc-bg);
  color: var(--sc-text);
  border: 1px solid var(--sc-border);
  border-radius: 16px;
  box-shadow: var(--sc-shadow);
  overflow: hidden;
  font-family: -apple-system, BlinkMacSystemFont, 'PingFang SC', 'Segoe UI', system-ui, sans-serif;
}

.kiko-site-contact-head {
  display: flex;
  align-items: flex-start;
  justify-content: space-between;
  gap: 16px;
  padding: 20px 22px 16px;
  border-bottom: 1px solid var(--sc-border);
}

.kiko-site-contact-title-group h2 {
  margin: 0;
  font-size: 18px;
  line-height: 1.35;
  font-weight: 600;
  color: var(--sc-text);
}

.kiko-site-contact-title-group p {
  margin: 4px 0 0;
  font-size: 13px;
  line-height: 1.5;
  color: var(--sc-muted);
}

.kiko-site-contact-close {
  flex: 0 0 auto;
  width: 32px;
  height: 32px;
  border-radius: 8px;
  border: 1px solid transparent;
  background: transparent;
  color: var(--sc-muted);
  display: inline-flex;
  align-items: center;
  justify-content: center;
  cursor: pointer;
  transition: background-color 150ms ease, color 150ms ease;
}

.kiko-site-contact-close:hover {
  background: var(--sc-pill-bg);
  color: var(--sc-text);
}

.kiko-site-contact-body {
  padding: 18px 22px 22px;
  overflow-y: auto;
  display: flex;
  flex-direction: column;
  gap: 18px;
}

.kiko-site-contact-empty {
  margin: 12px 0;
  text-align: center;
  font-size: 14px;
  color: var(--sc-muted);
}

.kiko-site-contact-section {
  display: flex;
  flex-direction: column;
  gap: 10px;
}

.kiko-site-contact-section-title {
  margin: 0;
  font-size: 13px;
  font-weight: 600;
  letter-spacing: 0.02em;
  color: var(--sc-muted);
}

.kiko-site-qr-card {
  background: var(--sc-card-bg);
  border: 1px solid var(--sc-border);
  border-radius: 12px;
  padding: 18px 16px;
  display: flex;
  flex-direction: column;
  align-items: center;
  text-align: center;
  gap: 10px;
}

.kiko-site-qr-frame {
  width: 204px;
  height: 204px;
  background: #ffffff;
  border: 1px solid rgba(17, 24, 21, 0.08);
  border-radius: 10px;
  padding: 8px;
  display: flex;
  align-items: center;
  justify-content: center;
}

.kiko-site-qr-frame img {
  display: block;
  width: 100%;
  height: 100%;
  object-fit: contain;
  border-radius: 6px;
}

.kiko-site-qr-hint {
  margin: 0;
  font-size: 13px;
  color: var(--sc-muted);
}

.kiko-site-contact-list {
  display: flex;
  flex-direction: column;
  gap: 10px;
}

.kiko-site-contact-card {
  background: var(--sc-card-bg);
  border: 1px solid var(--sc-border);
  border-radius: 12px;
  padding: 12px 14px;
}

.kiko-site-contact-main {
  display: flex;
  align-items: center;
  justify-content: space-between;
  gap: 12px;
  flex-wrap: wrap;
}

.kiko-site-contact-top {
  display: flex;
  align-items: center;
  gap: 8px;
  flex-wrap: wrap;
  min-width: 0;
}

.kiko-site-kind-pill {
  font-size: 11px;
  font-weight: 600;
  padding: 2px 7px;
  border-radius: 999px;
  background: var(--sc-accent-soft);
  color: var(--sc-accent-text);
  white-space: nowrap;
}

.kiko-site-contact-value {
  font-size: 13.5px;
  font-family: ui-monospace, SFMono-Regular, Menlo, Monaco, Consolas, monospace;
  color: var(--sc-text);
  word-break: break-all;
}

.kiko-site-contact-actions {
  display: flex;
  align-items: center;
  gap: 8px;
  flex-wrap: wrap;
}

.kiko-site-action-link,
.kiko-site-copy-btn {
  display: inline-flex;
  align-items: center;
  gap: 4px;
  padding: 4px 10px;
  border-radius: 6px;
  border: 1px solid var(--sc-border);
  background: var(--sc-bg);
  color: var(--sc-text);
  font-size: 12px;
  font-weight: 500;
  text-decoration: none;
  cursor: pointer;
  transition: border-color 150ms ease, color 150ms ease;
}

.kiko-site-action-link:hover,
.kiko-site-copy-btn:hover {
  border-color: var(--sc-accent);
  color: var(--sc-accent-text);
}

.kiko-site-contact-company {
  padding-top: 12px;
  border-top: 1px solid var(--sc-border);
  display: flex;
  align-items: center;
  justify-content: space-between;
  gap: 12px;
  flex-wrap: wrap;
  font-size: 12.5px;
}

.kiko-site-company-label {
  color: var(--sc-muted);
}

.kiko-site-company-link {
  color: var(--sc-accent-text);
  text-decoration: none;
  font-weight: 500;
}

.kiko-site-company-link:hover {
  text-decoration: underline;
}

.kiko-site-company-text {
  color: var(--sc-text);
  font-weight: 500;
}

@media (max-width: 560px) {
  .kiko-site-contact-backdrop {
    padding: 12px;
  }

  .kiko-site-contact-head {
    padding: 16px 16px 12px;
  }

  .kiko-site-contact-body {
    padding: 14px 16px 18px;
  }
}
</style>
