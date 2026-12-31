<script setup lang="ts">
import { computed, onMounted, onUnmounted, ref, watch } from 'vue';
import { NButton, NConfigProvider } from 'naive-ui';
import { D2ApiError } from '../api/client';
import {
  fetchPublicLegalDocument,
  legalDocumentPath,
  localizedLegalContent,
  localizedLegalTitle,
  parseLegalRoute,
  type PublicLegalDocument,
  type PublicLegalDocumentSummary,
} from '../api/legal';
import {
  ICP_FILING_URL,
  hasSiteCompanyInfo,
  hasSiteContactInfo,
  hasSiteFilingInfo,
  isSafeSiteLink,
  loadSiteInfo,
  publicSecurityFilingUrl,
  siteInfo,
} from '../api/site';
import LanguageSwitcher from '../components/LanguageSwitcher.vue';
import SessionMarkdown from '../components/SessionMarkdown.vue';
import SiteContactModal from '../components/SiteContactModal.vue';
import { formatDate, initLocale, useI18n, withLangQuery } from '../i18n';
import { naiveDateLocale, naiveLocale, naiveRtl } from '../i18n/naive';
import { d2ThemeOverrides } from '../styles/theme-overrides';

const props = defineProps<{ initialSlug: string }>();

const { t, locale } = useI18n();
const activeSlug = ref(props.initialSlug);
const loading = ref(true);
const notFound = ref(false);
const error = ref('');
const doc = ref<PublicLegalDocument | null>(null);
const contactOpen = ref(false);
let fetchController: AbortController | undefined;
let requestSeq = 0;

const navDocs = computed<PublicLegalDocumentSummary[]>(() => {
  if (doc.value?.documents?.length) return doc.value.documents;
  return siteInfo.value.legal?.enabled ? siteInfo.value.legal.documents : [];
});

const docTitle = computed(() =>
  doc.value ? localizedLegalTitle(doc.value, locale.value) : t('shell.legal.pageFallbackTitle'),
);
const docContent = computed(() => (doc.value ? localizedLegalContent(doc.value, locale.value) : ''));
const loginHref = computed(() => (locale.value === 'zh-CN' ? '/login' : withLangQuery('/login', locale.value)));
const homeHref = computed(() => (locale.value === 'zh-CN' ? '/' : withLangQuery('/', locale.value)));

function syncDocumentTitle() {
  if (typeof document === 'undefined') return;
  document.title = `${docTitle.value} - ${t('common.brand.name')}`;
}

async function loadDocument(targetSlug: string) {
  fetchController?.abort();
  const controller = (fetchController = new AbortController());
  const seq = ++requestSeq;
  loading.value = true;
  notFound.value = false;
  error.value = '';

  let slug = targetSlug.trim().toLowerCase();
  if (!slug) {
    const info = await loadSiteInfo();
    if (seq !== requestSeq || controller.signal.aborted) return;
    const first = info.legal?.enabled ? info.legal.documents[0]?.slug : '';
    if (!first) {
      doc.value = null;
      notFound.value = true;
      loading.value = false;
      syncDocumentTitle();
      return;
    }
    slug = first;
    activeSlug.value = slug;
    if (typeof window !== 'undefined') {
      window.history.replaceState(null, '', legalDocumentPath(slug, locale.value));
    }
  }

  try {
    const loaded = await fetchPublicLegalDocument(slug, controller.signal);
    if (seq !== requestSeq || controller.signal.aborted) return;
    doc.value = loaded;
    activeSlug.value = loaded.slug;
    syncDocumentTitle();
  } catch (err) {
    if (seq !== requestSeq || controller.signal.aborted) return;
    doc.value = null;
    if (err instanceof D2ApiError && err.status === 404) {
      notFound.value = true;
    } else {
      error.value = err instanceof Error ? err.message : t('shell.legal.loadFailed');
    }
    syncDocumentTitle();
  } finally {
    if (seq === requestSeq) loading.value = false;
  }
}

function selectDocument(slug: string) {
  if (!slug || slug === activeSlug.value) return;
  activeSlug.value = slug;
  if (typeof window !== 'undefined') {
    window.history.pushState(null, '', legalDocumentPath(slug, locale.value));
  }
  void loadDocument(slug);
}

function handlePopState() {
  if (typeof window === 'undefined') return;
  const parsed = parseLegalRoute(window.location.pathname);
  if (!parsed.isLegalRoute) return;
  if (new URLSearchParams(window.location.search).has('lang')) initLocale();
  activeSlug.value = parsed.slug;
  void loadDocument(parsed.slug);
}

watch(locale, () => {
  syncDocumentTitle();
});

onMounted(() => {
  void loadSiteInfo();
  void loadDocument(activeSlug.value);
  if (typeof window !== 'undefined') {
    window.addEventListener('popstate', handlePopState);
  }
});

onUnmounted(() => {
  fetchController?.abort();
  if (typeof window !== 'undefined') {
    window.removeEventListener('popstate', handlePopState);
  }
});
</script>

<template>
  <NConfigProvider :locale="naiveLocale" :date-locale="naiveDateLocale" :rtl="naiveRtl" :theme-overrides="d2ThemeOverrides">
    <div class="legal-page">
      <header class="legal-topbar">
        <div class="legal-topbar-inner">
          <a :href="homeHref" class="legal-brand">
            <img src="/brand/mark.svg" alt="" width="24" height="20" aria-hidden="true" />
            <strong>{{ t('common.brand.short') }}</strong>
            <span class="legal-brand-desc">{{ t('common.brand.descriptor') }}</span>
          </a>
          <div class="legal-topbar-actions">
            <LanguageSwitcher variant="pill" compact />
            <NButton tag="a" :href="homeHref" size="small" secondary>
              {{ t('shell.legal.backHome') }}
            </NButton>
            <NButton tag="a" :href="loginHref" size="small" type="primary">
              {{ t('shell.legal.signInAction') }}
            </NButton>
          </div>
        </div>
      </header>

      <main class="legal-main">
        <nav v-if="navDocs.length > 1" class="legal-doc-tabs" :aria-label="t('shell.legal.navAria')">
          <button
            v-for="item in navDocs"
            :key="item.slug"
            type="button"
            class="legal-doc-tab"
            :class="{ 'is-active': item.slug === activeSlug }"
            :aria-current="item.slug === activeSlug ? 'page' : undefined"
            :data-testid="`legal-nav-${item.slug}`"
            @click="selectDocument(item.slug)"
          >
            {{ localizedLegalTitle(item, locale) }}
          </button>
        </nav>

        <article class="legal-paper" data-testid="public-legal-paper">
          <div v-if="loading" class="legal-state" data-testid="public-legal-loading">
            {{ t('shell.legal.loading') }}
          </div>
          <div v-else-if="notFound" class="legal-state" data-testid="public-legal-not-found">
            <h1>{{ t('shell.legal.notFoundTitle') }}</h1>
            <p>{{ t('shell.legal.notFoundDesc') }}</p>
            <NButton tag="a" :href="homeHref" type="primary" size="small">
              {{ t('shell.legal.backHome') }}
            </NButton>
          </div>
          <div v-else-if="error" class="legal-state" data-testid="public-legal-error">
            <h1>{{ t('shell.legal.loadFailed') }}</h1>
            <p>{{ error }}</p>
            <NButton size="small" secondary @click="loadDocument(activeSlug)">
              {{ t('common.action.retry') }}
            </NButton>
          </div>
          <template v-else-if="doc">
            <header class="legal-paper-head">
              <h1 data-testid="public-legal-title">{{ docTitle }}</h1>
              <p v-if="doc.updated_at" class="legal-paper-meta" data-testid="public-legal-updated">
                {{ t('shell.legal.updatedAt', { date: formatDate(doc.updated_at) }) }}
              </p>
            </header>
            <div class="legal-paper-body" data-testid="public-legal-content">
              <SessionMarkdown :text="docContent" />
            </div>
          </template>
        </article>
      </main>

      <footer class="legal-footer">
        <div class="legal-footer-inner">
          <div v-if="hasSiteCompanyInfo || hasSiteContactInfo" class="legal-footer-row">
            <template v-if="isSafeSiteLink(siteInfo.company_website)">
              <a :href="siteInfo.company_website" target="_blank" rel="noopener noreferrer">
                {{ siteInfo.company_name || siteInfo.company_website }}
              </a>
            </template>
            <span v-else-if="siteInfo.company_name">{{ siteInfo.company_name }}</span>
            <button
              v-if="hasSiteContactInfo"
              type="button"
              class="legal-footer-btn"
              @click="contactOpen = true"
            >
              {{ t('common.links.contact') }}
            </button>
          </div>
          <div v-if="hasSiteFilingInfo" class="legal-footer-row">
            <a
              v-if="siteInfo.icp_filing"
              :href="ICP_FILING_URL"
              target="_blank"
              rel="noopener noreferrer"
            >
              {{ siteInfo.icp_filing }}
            </a>
            <a
              v-if="siteInfo.public_security_filing"
              :href="publicSecurityFilingUrl(siteInfo.public_security_filing)"
              target="_blank"
              rel="noopener noreferrer"
            >
              {{ siteInfo.public_security_filing }}
            </a>
          </div>
        </div>
      </footer>

      <SiteContactModal v-model:show="contactOpen" />
    </div>
  </NConfigProvider>
</template>

<style scoped>
.legal-page {
  min-height: 100vh;
  display: flex;
  flex-direction: column;
  background: var(--id-bg-canvas);
  color: var(--id-text-primary);
  font-family: var(--id-font-sans);
}

.legal-topbar {
  position: sticky;
  top: 0;
  z-index: 20;
  background: rgba(255, 255, 255, 0.9);
  backdrop-filter: blur(10px);
  border-bottom: 1px solid var(--id-border-subtle);
}

.legal-topbar-inner {
  max-width: 960px;
  margin: 0 auto;
  padding: 12px 20px;
  display: flex;
  align-items: center;
  justify-content: space-between;
  gap: 12px;
  flex-wrap: wrap;
}

.legal-brand {
  display: inline-flex;
  align-items: center;
  gap: 8px;
  text-decoration: none;
  color: var(--id-text-primary);
}

.legal-brand strong {
  font-size: 16px;
  font-weight: 700;
  letter-spacing: -0.02em;
}

.legal-brand-desc {
  font-size: 12px;
  color: var(--id-text-secondary);
  background: var(--id-bg-muted);
  border: 1px solid var(--id-border-subtle);
  border-radius: var(--id-radius-sm);
  padding: 2px 8px;
}

.legal-topbar-actions {
  display: flex;
  align-items: center;
  gap: 8px;
  flex-wrap: wrap;
}

.legal-main {
  flex: 1 0 auto;
  width: 100%;
  max-width: 860px;
  margin: 0 auto;
  padding: 28px 20px 48px;
  display: flex;
  flex-direction: column;
  gap: 16px;
}

.legal-doc-tabs {
  display: flex;
  align-items: center;
  flex-wrap: wrap;
  gap: 8px;
}

.legal-doc-tab {
  appearance: none;
  border: 1px solid var(--id-border-subtle);
  background: var(--id-bg-surface);
  color: var(--id-text-secondary);
  border-radius: 999px;
  padding: 6px 14px;
  font-size: 13px;
  font-weight: 500;
  cursor: pointer;
  transition: border-color 150ms ease, color 150ms ease, background-color 150ms ease;
}

.legal-doc-tab:hover {
  border-color: var(--id-accent-primary);
  color: var(--id-text-primary);
}

.legal-doc-tab.is-active {
  background: var(--id-accent-primary);
  border-color: var(--id-accent-primary);
  color: #ffffff;
}

.legal-paper {
  background: var(--id-bg-surface);
  border: 1px solid var(--id-border-subtle);
  border-radius: 16px;
  padding: 32px 36px 40px;
  --gb-prose-size: 15px;
  --gb-prose-line: 1.78;
}

.legal-paper-head {
  padding-bottom: 18px;
  margin-bottom: 22px;
  border-bottom: 1px solid var(--id-border-hairline);
}

.legal-paper-head h1 {
  margin: 0;
  font-size: 26px;
  line-height: 1.3;
  font-weight: 700;
  color: var(--id-text-primary);
}

.legal-paper-meta {
  margin: 8px 0 0;
  font-size: 13px;
  color: var(--id-text-muted);
}

.legal-paper-body {
  min-width: 0;
}

.legal-state {
  padding: 48px 16px;
  text-align: center;
  display: flex;
  flex-direction: column;
  align-items: center;
  gap: 10px;
  color: var(--id-text-secondary);
}

.legal-state h1 {
  margin: 0;
  font-size: 20px;
  color: var(--id-text-primary);
}

.legal-state p {
  margin: 0 0 8px;
  font-size: 14px;
  color: var(--id-text-muted);
}

.legal-footer {
  border-top: 1px solid var(--id-border-subtle);
  background: var(--id-bg-surface);
}

.legal-footer-inner {
  max-width: 860px;
  margin: 0 auto;
  padding: 18px 20px 24px;
  display: flex;
  flex-direction: column;
  align-items: center;
  gap: 8px;
  font-size: 12.5px;
  color: var(--id-text-muted);
}

.legal-footer-row {
  display: flex;
  align-items: center;
  justify-content: center;
  flex-wrap: wrap;
  gap: 8px 18px;
}

.legal-footer a,
.legal-footer-btn {
  color: var(--id-text-muted);
  text-decoration: none;
  background: transparent;
  border: 0;
  padding: 0;
  font: inherit;
  cursor: pointer;
}

.legal-footer a:hover,
.legal-footer-btn:hover {
  color: var(--id-accent-primary);
  text-decoration: underline;
}

@media (max-width: 640px) {
  .legal-brand-desc {
    display: none;
  }

  .legal-paper {
    padding: 22px 18px 28px;
  }

  .legal-paper-head h1 {
    font-size: 22px;
  }
}
</style>
