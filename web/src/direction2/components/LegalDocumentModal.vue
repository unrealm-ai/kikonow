<script setup lang="ts">
import { computed, onUnmounted, ref, watch } from 'vue';
import { D2ApiError } from '../api/client';
import {
  fetchPublicLegalDocument,
  legalDocumentPath,
  localizedLegalContent,
  localizedLegalTitle,
  type PublicLegalDocument,
} from '../api/legal';
import SessionMarkdown from './SessionMarkdown.vue';
import { formatDate, useI18n } from '../i18n';

export interface LegalPreviewDocument {
  slug: string;
  title: string;
  content: string;
  updatedAt?: string | undefined;
}

const props = withDefaults(
  defineProps<{
    show: boolean;
    slug?: string | undefined;
    previewDoc?: LegalPreviewDocument | null | undefined;
    theme?: 'light' | 'dark' | undefined;
  }>(),
  {
    slug: '',
    previewDoc: undefined,
    theme: 'light',
  },
);

const emit = defineEmits<{
  (e: 'update:show', value: boolean): void;
}>();

const { t, locale } = useI18n();
const loading = ref(false);
const notFound = ref(false);
const error = ref('');
const loadedDoc = ref<PublicLegalDocument | null>(null);
let fetchController: AbortController | undefined;
let requestSeq = 0;

const activeTitle = computed(() => {
  if (props.previewDoc) return props.previewDoc.title || props.previewDoc.slug;
  if (loadedDoc.value) return localizedLegalTitle(loadedDoc.value, locale.value);
  return t('shell.legal.modalFallbackTitle');
});

const activeContent = computed(() => {
  if (props.previewDoc) return props.previewDoc.content;
  if (loadedDoc.value) return localizedLegalContent(loadedDoc.value, locale.value);
  return '';
});

const activeUpdatedAt = computed(() => {
  if (props.previewDoc) return props.previewDoc.updatedAt || '';
  return loadedDoc.value?.updated_at || '';
});

const standaloneHref = computed(() => {
  if (props.previewDoc) return '';
  const targetSlug = (loadedDoc.value?.slug || props.slug || '').trim();
  return targetSlug ? legalDocumentPath(targetSlug, locale.value) : '';
});

function close() {
  emit('update:show', false);
}

async function loadDocument() {
  if (!props.show || props.previewDoc) return;
  const slug = (props.slug || '').trim();
  if (!slug) {
    loadedDoc.value = null;
    notFound.value = true;
    error.value = '';
    return;
  }
  fetchController?.abort();
  const controller = (fetchController = new AbortController());
  const seq = ++requestSeq;
  loading.value = true;
  notFound.value = false;
  error.value = '';
  try {
    const doc = await fetchPublicLegalDocument(slug, controller.signal);
    if (seq !== requestSeq || controller.signal.aborted) return;
    loadedDoc.value = doc;
  } catch (err) {
    if (seq !== requestSeq || controller.signal.aborted) return;
    loadedDoc.value = null;
    if (err instanceof D2ApiError && err.status === 404) {
      notFound.value = true;
    } else {
      error.value = err instanceof Error ? err.message : t('shell.legal.loadFailed');
    }
  } finally {
    if (seq === requestSeq) loading.value = false;
  }
}

function handleKeydown(event: KeyboardEvent) {
  if (event.key === 'Escape' && props.show) {
    event.stopPropagation();
    event.stopImmediatePropagation?.();
    close();
  }
}

watch(
  () => [props.show, props.slug, props.previewDoc] as const,
  ([visible, , preview]) => {
    if (typeof window !== 'undefined') {
      if (visible) {
        window.addEventListener('keydown', handleKeydown, true);
      } else {
        window.removeEventListener('keydown', handleKeydown, true);
      }
    }
    if (!visible) {
      fetchController?.abort();
      loading.value = false;
      return;
    }
    if (!preview) {
      void loadDocument();
    } else {
      fetchController?.abort();
      loading.value = false;
      notFound.value = false;
      error.value = '';
    }
  },
  { immediate: true },
);

onUnmounted(() => {
  fetchController?.abort();
  if (typeof window !== 'undefined') {
    window.removeEventListener('keydown', handleKeydown, true);
  }
});
</script>

<template>
  <Teleport to="body">
    <div
      v-if="show"
      class="kiko-legal-backdrop"
      :class="{ 'is-dark': theme === 'dark' }"
      role="presentation"
      data-testid="legal-document-modal-backdrop"
      @click.self="close"
    >
      <section
        class="kiko-legal-dialog"
        role="dialog"
        aria-modal="true"
        :aria-label="activeTitle"
        data-testid="legal-document-modal"
      >
        <header class="kiko-legal-head">
          <div class="kiko-legal-title-wrap">
            <h2>{{ activeTitle }}</h2>
            <p v-if="activeUpdatedAt" class="kiko-legal-meta">
              {{ t('shell.legal.updatedAt', { date: formatDate(activeUpdatedAt) }) }}
            </p>
          </div>
          <div class="kiko-legal-head-actions">
            <a
              v-if="standaloneHref && !loading && !notFound && !error"
              :href="standaloneHref"
              target="_blank"
              rel="noopener noreferrer"
              class="kiko-legal-open-link"
              data-testid="legal-modal-open-page"
            >
              {{ t('shell.legal.openFullPage') }}
            </a>
            <button
              type="button"
              class="kiko-legal-close"
              :aria-label="t('common.action.close')"
              data-testid="legal-modal-close"
              @click="close"
            >
              <svg width="16" height="16" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2" stroke-linecap="round" aria-hidden="true">
                <path d="M18 6 6 18M6 6l12 12" />
              </svg>
            </button>
          </div>
        </header>

        <div class="kiko-legal-body">
          <p v-if="loading" class="kiko-legal-state">{{ t('shell.legal.loading') }}</p>
          <div v-else-if="notFound" class="kiko-legal-state">
            <p class="kiko-legal-state-title">{{ t('shell.legal.notFoundTitle') }}</p>
            <p class="kiko-legal-state-desc">{{ t('shell.legal.notFoundDesc') }}</p>
          </div>
          <div v-else-if="error" class="kiko-legal-state">
            <p class="kiko-legal-state-title">{{ error }}</p>
            <button type="button" class="kiko-legal-retry-btn" @click="loadDocument">
              {{ t('common.action.retry') }}
            </button>
          </div>
          <p v-else-if="!activeContent.trim()" class="kiko-legal-state">{{ t('shell.legal.emptyContent') }}</p>
          <article v-else class="kiko-legal-prose" data-testid="legal-modal-content">
            <SessionMarkdown :text="activeContent" />
          </article>
        </div>
      </section>
    </div>
  </Teleport>
</template>

<style scoped>
.kiko-legal-backdrop {
  --lg-bg: #ffffff;
  --lg-border: #e2e8e5;
  --lg-text: #111815;
  --lg-muted: #5a6b63;
  --lg-accent: #0f7656;
  --lg-pill-bg: #eef3f1;
  --lg-shadow: 0 24px 64px rgba(15, 23, 20, 0.24);
  --gb-text-primary: #111815;
  --gb-text-secondary: #41524a;
  --gb-text-tertiary: #5a6b63;
  --gb-bg-elevated: #f8faf9;
  --gb-accent-text: #0f7656;
  --gb-border-primary: rgba(17, 24, 21, 0.2);
  --gb-border-secondary: rgba(17, 24, 21, 0.12);
  --gb-border-tertiary: rgba(17, 24, 21, 0.08);
  --gb-border-quaternary: rgba(17, 24, 21, 0.06);
  --gb-prose-size: 14.5px;
  --gb-prose-line: 1.72;

  position: fixed;
  inset: 0;
  z-index: 2650;
  background: rgba(11, 18, 16, 0.56);
  backdrop-filter: blur(6px);
  -webkit-backdrop-filter: blur(6px);
  display: flex;
  align-items: center;
  justify-content: center;
  padding: 20px;
}

.kiko-legal-backdrop.is-dark {
  --lg-bg: #141918;
  --lg-border: rgba(255, 255, 255, 0.12);
  --lg-text: #f1f6f4;
  --lg-muted: #9eb0a9;
  --lg-accent: #3ee2ab;
  --lg-pill-bg: rgba(255, 255, 255, 0.08);
  --lg-shadow: 0 28px 72px rgba(0, 0, 0, 0.62);
  --gb-text-primary: #f1f6f4;
  --gb-text-secondary: #b9c9c2;
  --gb-text-tertiary: #8ea099;
  --gb-bg-elevated: #1c2422;
  --gb-accent-text: #3ee2ab;
  --gb-border-primary: rgba(255, 255, 255, 0.2);
  --gb-border-secondary: rgba(255, 255, 255, 0.14);
  --gb-border-tertiary: rgba(255, 255, 255, 0.1);
  --gb-border-quaternary: rgba(255, 255, 255, 0.08);
}

.kiko-legal-dialog {
  width: min(760px, 100%);
  max-height: min(86vh, 780px);
  display: flex;
  flex-direction: column;
  background: var(--lg-bg);
  color: var(--lg-text);
  border: 1px solid var(--lg-border);
  border-radius: 16px;
  box-shadow: var(--lg-shadow);
  overflow: hidden;
  font-family: -apple-system, BlinkMacSystemFont, 'PingFang SC', 'Segoe UI', system-ui, sans-serif;
}

.kiko-legal-head {
  display: flex;
  align-items: flex-start;
  justify-content: space-between;
  gap: 16px;
  padding: 18px 22px 14px;
  border-bottom: 1px solid var(--lg-border);
}

.kiko-legal-title-wrap {
  min-width: 0;
}

.kiko-legal-title-wrap h2 {
  margin: 0;
  font-size: 18px;
  line-height: 1.35;
  font-weight: 600;
  color: var(--lg-text);
}

.kiko-legal-meta {
  margin: 4px 0 0;
  font-size: 12.5px;
  color: var(--lg-muted);
}

.kiko-legal-head-actions {
  display: flex;
  align-items: center;
  gap: 10px;
  flex-shrink: 0;
}

.kiko-legal-open-link {
  font-size: 12.5px;
  font-weight: 500;
  color: var(--lg-accent);
  text-decoration: none;
  padding: 5px 10px;
  border-radius: 8px;
  border: 1px solid var(--lg-border);
}

.kiko-legal-open-link:hover {
  background: var(--lg-pill-bg);
}

.kiko-legal-close {
  width: 32px;
  height: 32px;
  border-radius: 8px;
  border: 1px solid transparent;
  background: transparent;
  color: var(--lg-muted);
  display: inline-flex;
  align-items: center;
  justify-content: center;
  cursor: pointer;
}

.kiko-legal-close:hover {
  background: var(--lg-pill-bg);
  color: var(--lg-text);
}

.kiko-legal-body {
  padding: 20px 24px 26px;
  overflow-y: auto;
  flex: 1 1 auto;
}

.kiko-legal-state {
  padding: 36px 12px;
  text-align: center;
  color: var(--lg-muted);
  font-size: 14px;
}

.kiko-legal-state-title {
  margin: 0 0 8px;
  font-size: 15px;
  font-weight: 600;
  color: var(--lg-text);
}

.kiko-legal-state-desc {
  margin: 0;
  font-size: 13.5px;
  color: var(--lg-muted);
}

.kiko-legal-retry-btn {
  margin-top: 12px;
  padding: 6px 14px;
  border-radius: 8px;
  border: 1px solid var(--lg-border);
  background: transparent;
  color: var(--lg-text);
  font-size: 13px;
  cursor: pointer;
}

.kiko-legal-retry-btn:hover {
  background: var(--lg-pill-bg);
}

.kiko-legal-prose {
  min-width: 0;
}

@media (max-width: 600px) {
  .kiko-legal-backdrop {
    padding: 12px;
  }

  .kiko-legal-head {
    padding: 14px 16px 12px;
  }

  .kiko-legal-body {
    padding: 16px;
  }
}
</style>
