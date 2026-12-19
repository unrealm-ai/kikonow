<script setup lang="ts">
import { computed, onMounted, onUnmounted, ref, watch } from 'vue';
import { useMessage } from 'naive-ui';
import D2EmployeeAvatar from '../../components/D2EmployeeAvatar.vue';
import HomeTopBar from './HomeTopBar.vue';
import HomeFooter from './HomeFooter.vue';
import HomeTemplateDrawer from './HomeTemplateDrawer.vue';
import { useI18n } from '../../i18n';
import {
  CORE_MARKET_INDUSTRIES,
  EXTENDED_MARKET_INDUSTRIES,
  MARKET_TAG_DIMENSIONS,
  getCategoryLabelKey,
  getIndustryDef,
  getTagDef,
  getTagDimension,
  type MarketTagDimensionKey,
} from '../../constants/market-taxonomy';
import { templatesApi, type AgentTemplate } from '../../api/templates';
import { localizedTemplateTag } from '../../api/template-display';
import {
  fromAgentTemplate,
  officialCatalogCounts,
  officialCatalogTemplates,
  readHomeTheme,
  saveHomeTheme,
  takeHomeIntent,
  type HomeIntent,
  type HomeTemplate,
  type HomeTemplateLaunch,
  type HomeTheme,
} from '../../api/home';
import { resolveDistinctTemplateAvatars, type UserProfile, type WorkspaceInfo } from '../../types';

const props = defineProps<{
  guest: boolean;
  user?: UserProfile | null | undefined;
  workspaces?: WorkspaceInfo[] | undefined;
  currentWorkspace?: WorkspaceInfo | null | undefined;
  assistantAgentId?: string | undefined;
  platformAdmin?: boolean | undefined;
  pendingApprovals?: number | undefined;
}>();

const emit = defineEmits<{
  requestAuth: [intent: HomeIntent | null, tab: 'login' | 'register', subjectName?: string];
  themeChange: [theme: HomeTheme];
  goHome: [section?: string];
  navigate: [view: string, param?: string, targetId?: string];
  openTemplate: [launch: HomeTemplateLaunch];
  openAssistant: [draft?: string];
  switchWorkspace: [id: string];
  logout: [];
}>();

const { t, locale, listSeparator } = useI18n();
const message = useMessage();
const root = ref<HTMLElement>();

// ---------- theme ----------
const theme = ref<HomeTheme>(readHomeTheme());
function toggleTheme() {
  theme.value = theme.value === 'dark' ? 'light' : 'dark';
  saveHomeTheme(theme.value);
  emit('themeChange', theme.value);
}

// ---------- filters & pagination ----------
type Scope = 'official' | 'workspace';
type SortKey = 'recommended' | 'published_at';
const PAGE_SIZE = 24;

const scope = ref<Scope>('official');
const industry = ref('');
const category = ref('');
const selectedTags = ref<string[]>([]);
const sort = ref<SortKey>('recommended');
const searchInput = ref('');
const committedSearch = ref('');
const page = ref(1);
const showMoreIndustries = ref(false);
const tagsPanelOpen = ref(false);

// ---------- remote data (signed-in) ----------
const serverItems = ref<AgentTemplate[]>([]);
const serverTotal = ref(0);
const serverAvailableTags = ref<string[]>([]);
const loadState = ref<'idle' | 'loading' | 'ready' | 'error'>('idle');
let loadEpoch = 0;
let dataAbort: AbortController | undefined;
let searchTimer: ReturnType<typeof setTimeout> | undefined;

const catalogCounts = officialCatalogCounts();
const guestAllOfficial = computed<HomeTemplate[]>(() => {
  const raw = officialCatalogTemplates(locale.value);
  const avatars = resolveDistinctTemplateAvatars(raw, item => item.avatar, item => item.key || item.id);
  return raw.map((item, idx) => {
    const avatar = avatars[idx]!;
    return avatar === item.avatar ? item : { ...item, avatar };
  });
});

// Client-side tag matching handles both canonical zh-CN values and localized en-US catalog tags.
function itemMatchesTag(item: HomeTemplate, canonicalTag: string): boolean {
  const def = getTagDef(canonicalTag);
  const expected = new Set<string>([canonicalTag.toLowerCase()]);
  if (def) expected.add(t(def.labelKey).toLowerCase());
  return item.tags.some(entry => expected.has(entry.trim().toLowerCase()));
}

function itemMatchesSelectedTags(item: HomeTemplate, tags: readonly string[]): boolean {
  if (!tags.length) return true;
  const byDim = new Map<string, string[]>();
  for (const tag of tags) {
    const dim = getTagDimension(tag) ?? 'legacy';
    const list = byDim.get(dim);
    if (list) list.push(tag);
    else byDim.set(dim, [tag]);
  }
  for (const group of byDim.values()) {
    if (!group.some(tag => itemMatchesTag(item, tag))) return false;
  }
  return true;
}

const guestFiltered = computed<HomeTemplate[]>(() => {
  const q = committedSearch.value.trim().toLowerCase();
  return guestAllOfficial.value.filter(item => {
    if (industry.value && getIndustryDef(item.industry, item.category)?.key !== industry.value) return false;
    if (category.value && item.category !== category.value) return false;
    if (!itemMatchesSelectedTags(item, selectedTags.value)) return false;
    if (!q) return true;
    const hay = [
      item.name,
      item.role,
      item.deliverables,
      item.audience,
      ...item.tags,
      ...item.packages.flatMap(p => [p.name, p.description]),
      ...item.examples.flatMap(e => [e.title, e.text, e.output]),
    ].join(' ').toLowerCase();
    return hay.includes(q);
  });
});

const signedInDisplayItems = computed<HomeTemplate[]>(() => {
  const raw = serverItems.value.map(item => fromAgentTemplate(item, locale.value));
  const avatars = resolveDistinctTemplateAvatars(raw, item => item.avatar, item => item.key || item.id);
  return raw.map((item, idx) => {
    const avatar = avatars[idx]!;
    return avatar === item.avatar ? item : { ...item, avatar };
  });
});

const visibleItems = computed<HomeTemplate[]>(() => (props.guest ? guestFiltered.value : signedInDisplayItems.value));
const totalCount = computed(() => (props.guest ? guestFiltered.value.length : serverTotal.value));
const totalPages = computed(() => Math.max(1, Math.ceil(totalCount.value / PAGE_SIZE)));
const effectiveState = computed(() => (props.guest ? 'ready' : loadState.value));

// Featured portraits shown in the masthead parade (always distinct v3 portraits).
const paradeEmployees = computed<HomeTemplate[]>(() => {
  const source = props.guest ? guestAllOfficial.value : (signedInDisplayItems.value.length ? signedInDisplayItems.value : guestAllOfficial.value);
  return source.slice(0, 6);
});

const rosterTotalDisplay = computed(() => (props.guest ? guestAllOfficial.value.length : (serverTotal.value || visibleItems.value.length)));

// ---------- taxonomy controls ----------
const coreIndustryTabs = computed(() => CORE_MARKET_INDUSTRIES.map(def => ({ key: def.key, label: t(def.labelKey) })));
const extendedIndustryTabs = computed(() => EXTENDED_MARKET_INDUSTRIES.map(def => ({ key: def.key, label: t(def.labelKey) })));
const isExtendedSelected = computed(() => EXTENDED_MARKET_INDUSTRIES.some(def => def.key === industry.value));
const showExtendedRow = computed(() => showMoreIndustries.value || isExtendedSelected.value);
const activeIndustryDef = computed(() => getIndustryDef(industry.value));
const subcategoryTabs = computed(() =>
  activeIndustryDef.value
    ? activeIndustryDef.value.subcategories.map(sub => ({ key: sub.key, label: t(sub.labelKey) }))
    : [],
);

interface TagGroup {
  key: MarketTagDimensionKey;
  label: string;
  tags: Array<{ value: string; label: string }>;
}

const tagGroups = computed<TagGroup[]>(() => {
  if (props.guest) {
    const present = new Set<string>();
    for (const item of guestAllOfficial.value) {
      for (const dim of MARKET_TAG_DIMENSIONS) {
        for (const tagDef of dim.tags) {
          if (itemMatchesTag(item, tagDef.value)) present.add(tagDef.value);
        }
      }
    }
    return MARKET_TAG_DIMENSIONS
      .map(dim => ({
        key: dim.key,
        label: t(dim.labelKey),
        tags: dim.tags
          .filter(tagDef => present.has(tagDef.value) || selectedTags.value.includes(tagDef.value))
          .map(tagDef => ({ value: tagDef.value, label: t(tagDef.labelKey) })),
      }))
      .filter(group => group.tags.length > 0);
  }
  const present = new Set<string>([...serverAvailableTags.value, ...selectedTags.value].map(tag => tag.trim().toLowerCase()));
  const useAll = present.size === 0;
  return MARKET_TAG_DIMENSIONS
    .map(dim => ({
      key: dim.key,
      label: t(dim.labelKey),
      tags: dim.tags
        .filter(tagDef => useAll || present.has(tagDef.value.toLowerCase()))
        .map(tagDef => ({
          value: tagDef.value,
          label: serverItems.value.length ? localizedTemplateTag(tagDef.value, serverItems.value, locale.value) : t(tagDef.labelKey),
        })),
    }))
    .filter(group => group.tags.length > 0);
});

const hasActiveFilters = computed(() =>
  Boolean(committedSearch.value.trim() || industry.value || category.value || selectedTags.value.length),
);

function selectIndustry(nextKey: string) {
  if (industry.value === nextKey) {
    if (category.value) {
      category.value = '';
      page.value = 1;
    }
    return;
  }
  industry.value = nextKey;
  category.value = '';
  page.value = 1;
}

function selectCategory(nextKey: string) {
  if (category.value === nextKey) return;
  category.value = nextKey;
  page.value = 1;
}

function isTagSelected(tagValue: string): boolean {
  const key = tagValue.toLowerCase();
  return selectedTags.value.some(entry => entry.toLowerCase() === key);
}

function toggleTag(tagValue: string) {
  const key = tagValue.toLowerCase();
  if (isTagSelected(tagValue)) {
    selectedTags.value = selectedTags.value.filter(entry => entry.toLowerCase() !== key);
  } else {
    selectedTags.value = [...selectedTags.value, tagValue];
  }
  page.value = 1;
}

function setScope(next: Scope) {
  if (scope.value === next) return;
  scope.value = next;
  industry.value = '';
  category.value = '';
  selectedTags.value = [];
  page.value = 1;
}

function clearAllFilters() {
  if (searchTimer) {
    clearTimeout(searchTimer);
    searchTimer = undefined;
  }
  searchInput.value = '';
  committedSearch.value = '';
  industry.value = '';
  category.value = '';
  selectedTags.value = [];
  page.value = 1;
}

function clearSearch() {
  if (searchTimer) {
    clearTimeout(searchTimer);
    searchTimer = undefined;
  }
  searchInput.value = '';
  committedSearch.value = '';
  page.value = 1;
}

function commitSearchNow() {
  if (searchTimer) {
    clearTimeout(searchTimer);
    searchTimer = undefined;
  }
  if (committedSearch.value !== searchInput.value) {
    committedSearch.value = searchInput.value;
    page.value = 1;
  } else if (!props.guest) {
    void loadServerTemplates();
  }
}

watch(searchInput, value => {
  if (searchTimer) clearTimeout(searchTimer);
  if (props.guest) {
    committedSearch.value = value;
    page.value = 1;
    return;
  }
  searchTimer = setTimeout(() => {
    searchTimer = undefined;
    committedSearch.value = value;
    page.value = 1;
  }, 220);
});

watch(sort, () => {
  page.value = 1;
});

async function loadServerTemplates() {
  if (props.guest || !props.currentWorkspace?.id) return;
  const current = ++loadEpoch;
  dataAbort?.abort();
  const controller = dataAbort = new AbortController();
  const { signal } = controller;
  const workspaceId = props.currentWorkspace.id;
  loadState.value = 'loading';
  const query = new URLSearchParams({
    page: String(page.value),
    page_size: String(PAGE_SIZE),
    sort_by: sort.value,
  });
  if (committedSearch.value.trim()) query.set('q', committedSearch.value.trim());
  if (industry.value) query.set('industry', industry.value);
  if (category.value) query.set('category', category.value);
  for (const tag of selectedTags.value) query.append('tag', tag);

  try {
    const result = await templatesApi.list(workspaceId, scope.value === 'official', query, signal);
    if (current !== loadEpoch || signal.aborted) return;
    serverItems.value = result.items;
    serverTotal.value = result.total;
    serverAvailableTags.value = Array.isArray(result.available_tags)
      ? result.available_tags
      : [...new Set(result.items.flatMap(item => item.content.tags || []))];
    loadState.value = 'ready';
  } catch {
    if (current !== loadEpoch || signal.aborted) return;
    loadState.value = 'error';
  }
}

watch(
  () => [props.guest, props.currentWorkspace?.id] as const,
  () => {
    scope.value = 'official';
    clearAllFilters();
    closeDrawer();
    serverItems.value = [];
    serverTotal.value = 0;
    serverAvailableTags.value = [];
  },
);

watch(
  [() => props.guest, () => props.currentWorkspace?.id, scope, industry, category, () => selectedTags.value.join('\u0001'), committedSearch, sort, page],
  ([guest, wsId]) => {
    if (!guest && wsId) void loadServerTemplates();
  },
  { immediate: true },
);

function goPage(next: number) {
  const clamped = Math.min(totalPages.value, Math.max(1, next));
  if (clamped === page.value) return;
  page.value = clamped;
  scrollToTop();
}

// ---------- card display helpers ----------
function itemMetaLine(item: HomeTemplate): string {
  const parts: string[] = [];
  const indDef = getIndustryDef(item.industry, item.category);
  if (indDef) parts.push(t(indDef.labelKey));
  const catKey = getCategoryLabelKey(item.category);
  if (catKey) parts.push(t(catKey));
  return parts.join(' · ');
}

function firstOutput(item: HomeTemplate): string {
  return item.examples.find(e => e.output)?.output ?? '';
}

function capabilitySummary(item: HomeTemplate): string {
  if (item.tags.length > 0) {
    return item.tags.slice(0, 2).join(listSeparator());
  }
  if (item.packages.length > 0) {
    return t('home.plaza.packagesCount', { count: item.packages.length });
  }
  return t('home.plaza.readyNow');
}

// ---------- drawer, hiring, custom assistant ----------
const drawerTemplate = ref<HomeTemplate | null>(null);
const assistantReady = computed(() => !props.guest && Boolean(props.assistantAgentId));
const canManageAny = computed(() =>
  !props.guest && (props.platformAdmin === true || ['owner', 'admin'].includes(props.currentWorkspace?.role || '')),
);

function openDrawer(item: HomeTemplate) {
  drawerTemplate.value = item;
}
function closeDrawer() {
  drawerTemplate.value = null;
}
function onCardClick(event: MouseEvent, item: HomeTemplate) {
  if ((event.target as HTMLElement | null)?.closest('button')) return;
  openDrawer(item);
}
function hire(item: HomeTemplate) {
  if (props.guest) {
    emit('requestAuth', item.key ? { kind: 'hire', templateKey: item.key } : null, 'register', item.name);
    return;
  }
  if (!item.template) return;
  closeDrawer();
  emit('openTemplate', { templateId: item.template.id, official: item.source === 'official', action: 'create' });
}
function tryTemplate(item: HomeTemplate, text: string) {
  const value = text.trim();
  if (!value) return;
  if (props.guest) {
    emit(
      'requestAuth',
      item.key ? { kind: 'task', prompt: value, templateKey: item.key } : { kind: 'task', prompt: value },
      'register',
      item.name,
    );
    return;
  }
  if (!assistantReady.value) {
    message.warning(t('home.match.assistantUnavailable'));
    return;
  }
  closeDrawer();
  emit('openAssistant', value);
}
function customEmployee() {
  const text = t('home.custom.prompt');
  if (props.guest) {
    emit('requestAuth', { kind: 'task', prompt: text }, 'register');
    return;
  }
  if (!assistantReady.value) {
    message.warning(t('home.match.assistantUnavailable'));
    return;
  }
  emit('openAssistant', text);
}

// ---------- restore work started before sign-in ----------
const pendingIntent = ref<HomeIntent>();
function restoreIntent() {
  const intent = pendingIntent.value;
  if (!intent || props.guest) return;
  if (intent.kind === 'hire') {
    if (loadState.value === 'loading' || loadState.value === 'idle') return;
    pendingIntent.value = undefined;
    const item = signedInDisplayItems.value.find(entry => entry.key === intent.templateKey);
    if (item?.template) hire(item);
    else message.warning(t('home.intent.templateMissing'));
  } else if (intent.kind === 'task') {
    if (!props.assistantAgentId) return;
    pendingIntent.value = undefined;
    emit('openAssistant', intent.prompt);
  }
}
watch(() => [loadState.value, props.assistantAgentId] as const, () => restoreIntent());

// ---------- scroll state ----------
const scrolledDown = ref(false);
function onAnyScroll(event: Event) {
  const target = event.target;
  const top = target instanceof Element ? target.scrollTop : (document.scrollingElement?.scrollTop ?? 0);
  if (target instanceof Element && !target.contains(root.value ?? null)) return;
  scrolledDown.value = top > 420;
}
function scrollToTop() {
  root.value?.querySelector<HTMLElement>('#plaza-top')?.scrollIntoView({ behavior: 'smooth', block: 'start' });
}

onMounted(() => {
  document.addEventListener('scroll', onAnyScroll, { capture: true, passive: true });
  if (!props.guest) {
    pendingIntent.value = takeHomeIntent();
    restoreIntent();
  }
});
onUnmounted(() => {
  dataAbort?.abort();
  if (searchTimer) clearTimeout(searchTimer);
  document.removeEventListener('scroll', onAnyScroll, { capture: true });
});
</script>

<template>
  <div ref="root" class="kiko-plaza" :class="{ 'is-guest': guest }" :data-theme="theme">
    <HomeTopBar
      active="plaza"
      :guest="guest"
      :theme="theme"
      :user="user"
      :workspaces="workspaces"
      :current-workspace="currentWorkspace"
      :assistant-agent-id="assistantAgentId"
      :platform-admin="platformAdmin"
      :pending-approvals="pendingApprovals"
      @toggle-theme="toggleTheme"
      @go-home="emit('goHome', $event)"
      @go-plaza="scrollToTop"
      @request-auth="emit('requestAuth', null, $event)"
      @navigate="(view, param, targetId) => emit('navigate', view, param, targetId)"
      @open-assistant="emit('openAssistant')"
      @switch-workspace="emit('switchWorkspace', $event)"
      @logout="emit('logout')"
    />

    <main id="plaza-top" class="plaza-main">
      <!-- ================= Masthead (immediate directory opening) ================= -->
      <section class="masthead">
        <div class="masthead-wash" aria-hidden="true" />
        <div class="container masthead-inner">
          <div class="masthead-copy">
            <h1>{{ t('home.plaza.title') }}</h1>
            <p class="masthead-sub">{{ t('home.plaza.sub') }}</p>
            <p class="masthead-meta tabular">
              {{ t('home.plaza.rosterSummary', { count: rosterTotalDisplay, skills: catalogCounts.skills, plugins: catalogCounts.plugins }) }}
            </p>
          </div>
          <div class="masthead-right">
            <div class="parade" :aria-label="t('home.plaza.portraitPreviewAria')" role="group">
              <button
                v-for="item in paradeEmployees"
                :key="item.id"
                type="button"
                class="parade-item"
                :title="item.name"
                :aria-label="t('home.orbit.previewAria', { name: item.name })"
                @click="openDrawer(item)"
              >
                <D2EmployeeAvatar :name="item.name" :preset="item.avatar" :identity-key="item.id" size="lg" rounded="square" class="parade-avatar" />
              </button>
            </div>
            <button v-if="canManageAny" type="button" class="manage-link" @click="emit('navigate', 'templates')">
              {{ t('home.market.manage') }} →
            </button>
          </div>
        </div>

        <!-- Command Search & Scope Control Strip -->
        <div class="container controls-wrap">
          <div class="controls-bar">
            <div v-if="!guest" class="segmented" role="tablist" :aria-label="t('home.market.scopeAria')">
              <button type="button" role="tab" class="seg-tab" :aria-selected="scope === 'official'" @click="setScope('official')">
                {{ t('home.market.scopeOfficial') }}
              </button>
              <button type="button" role="tab" class="seg-tab" :aria-selected="scope === 'workspace'" @click="setScope('workspace')">
                {{ t('home.market.scopeWorkspace') }}
              </button>
            </div>

            <form class="search-field" role="search" @submit.prevent="commitSearchNow">
              <svg class="search-icon" viewBox="0 0 24 24" width="17" height="17" fill="none" stroke="currentColor" stroke-width="2" stroke-linecap="round" stroke-linejoin="round" aria-hidden="true">
                <circle cx="11" cy="11" r="7" /><path d="m20 20-3.6-3.6" />
              </svg>
              <input
                v-model="searchInput"
                type="search"
                class="search-input"
                :placeholder="t('home.plaza.searchPlaceholder')"
                :aria-label="t('home.plaza.searchAria')"
              />
              <button
                v-if="searchInput"
                type="button"
                class="search-clear"
                :aria-label="t('home.plaza.searchClear')"
                @click="clearSearch"
              >✕</button>
            </form>

            <div class="controls-end">
              <button
                type="button"
                class="filter-toggle"
                :class="{ 'is-open': tagsPanelOpen || selectedTags.length > 0 }"
                :aria-expanded="tagsPanelOpen"
                @click="tagsPanelOpen = !tagsPanelOpen"
              >
                <svg viewBox="0 0 24 24" width="15" height="15" fill="none" stroke="currentColor" stroke-width="2" stroke-linecap="round" stroke-linejoin="round" aria-hidden="true">
                  <path d="M3 6h18M7 12h10M10 18h4" />
                </svg>
                <span>{{ selectedTags.length ? t('home.plaza.tagsToggleCount', { count: selectedTags.length }) : t('home.plaza.tagsToggle') }}</span>
              </button>

              <label v-if="!guest" class="sort-wrap">
                <span class="sr-only">{{ t('home.plaza.sortAria') }}</span>
                <select v-model="sort" class="sort-select" :aria-label="t('home.plaza.sortAria')">
                  <option value="recommended">{{ t('market.sort.recommended') }}</option>
                  <option value="published_at">{{ t('market.sort.publishedAt') }}</option>
                </select>
              </label>
            </div>
          </div>
        </div>
      </section>

      <!-- ================= Sticky Industry & Subcategory Rail ================= -->
      <section class="taxonomy-bar" :aria-label="t('home.market.industryAria')">
        <div class="container">
          <div class="industry-row">
            <div class="tab-strip" role="tablist" :aria-label="t('home.market.industryAria')">
              <button type="button" role="tab" class="ind-tab" :aria-selected="!industry" @click="selectIndustry('')">
                {{ t('home.market.all') }}
              </button>
              <button
                v-for="tab in coreIndustryTabs"
                :key="tab.key"
                type="button"
                role="tab"
                class="ind-tab"
                :aria-selected="industry === tab.key"
                @click="selectIndustry(tab.key)"
              >{{ tab.label }}</button>
              <template v-if="showExtendedRow">
                <button
                  v-for="tab in extendedIndustryTabs"
                  :key="tab.key"
                  type="button"
                  role="tab"
                  class="ind-tab"
                  :aria-selected="industry === tab.key"
                  @click="selectIndustry(tab.key)"
                >{{ tab.label }}</button>
              </template>
            </div>
            <button
              v-if="extendedIndustryTabs.length"
              type="button"
              class="more-ind-btn"
              @click="showMoreIndustries = !showMoreIndustries"
            >
              {{ showExtendedRow ? t('home.plaza.lessIndustries') : t('home.plaza.moreIndustries') }}
            </button>
          </div>

          <!-- Contextual Subcategories -->
          <div v-if="subcategoryTabs.length" class="sub-row" role="tablist" :aria-label="t('market.filter.subcategoryAriaLabel')">
            <button type="button" role="tab" class="sub-tab" :aria-selected="!category" @click="selectCategory('')">
              {{ t('home.plaza.allSubcategories') }}
            </button>
            <button
              v-for="sub in subcategoryTabs"
              :key="sub.key"
              type="button"
              role="tab"
              class="sub-tab"
              :aria-selected="category === sub.key"
              @click="selectCategory(sub.key)"
            >{{ sub.label }}</button>
          </div>

          <!-- Expandable Multi-dimensional Capability Tags -->
          <div v-if="tagsPanelOpen && tagGroups.length" class="tags-panel" role="region" :aria-label="t('home.plaza.tagsPanelAria')">
            <div class="tags-panel-head">
              <span>{{ t('home.plaza.tagsHint') }}</span>
              <button v-if="selectedTags.length" type="button" class="link-mint" @click="selectedTags = []; page = 1">
                {{ t('market.filter.clearTags') }}
              </button>
            </div>
            <div class="tags-dims">
              <div v-for="group in tagGroups" :key="group.key" class="tag-dim-row">
                <span class="tag-dim-label">{{ group.label }}</span>
                <div class="tag-dim-list" role="group" :aria-label="group.label">
                  <button
                    v-for="tag in group.tags"
                    :key="tag.value"
                    type="button"
                    class="tag-option"
                    :aria-pressed="isTagSelected(tag.value)"
                    @click="toggleTag(tag.value)"
                  >{{ tag.label }}</button>
                </div>
              </div>
            </div>
          </div>
        </div>
      </section>

      <!-- ================= Employee Grid ================= -->
      <div class="container directory-body">
        <div v-if="hasActiveFilters && effectiveState === 'ready'" class="active-summary">
          <span class="tabular">{{ t('home.plaza.resultCount', { count: totalCount }) }}</span>
          <button type="button" class="link-mint" @click="clearAllFilters">{{ t('home.plaza.clearAll') }}</button>
        </div>

        <!-- Loading Skeletons -->
        <div v-if="effectiveState === 'loading' || effectiveState === 'idle'" class="emp-grid" :aria-label="t('home.plaza.loading')">
          <div v-for="n in 6" :key="n" class="emp-skeleton" aria-hidden="true">
            <div class="sk-head">
              <div class="sk-avatar" />
              <div class="sk-lines">
                <div class="sk-line w-60" />
                <div class="sk-line w-40" />
                <div class="sk-line w-90" />
              </div>
            </div>
            <div class="sk-band">
              <div class="sk-line w-35" />
              <div class="sk-line w-85" />
              <div class="sk-line w-70" />
            </div>
            <div class="sk-foot">
              <div class="sk-line w-45" />
              <div class="sk-btn" />
            </div>
          </div>
        </div>

        <!-- Error State -->
        <div v-else-if="effectiveState === 'error'" class="empty-state">
          <p class="empty-title">{{ t('home.plaza.loadFailed') }}</p>
          <button type="button" class="btn-mint" @click="loadServerTemplates">{{ t('common.action.retry') }}</button>
        </div>

        <!-- Empty State -->
        <div v-else-if="!visibleItems.length" class="empty-state">
          <p class="empty-title">
            {{ scope === 'workspace' && !hasActiveFilters ? t('home.plaza.emptyWorkspaceTitle') : t('home.plaza.emptyTitle') }}
          </p>
          <p class="empty-desc">
            {{ scope === 'workspace' && !hasActiveFilters ? t('home.plaza.emptyWorkspaceDesc') : t('home.plaza.emptyDesc') }}
          </p>
          <div class="empty-actions">
            <button v-if="hasActiveFilters" type="button" class="btn-ghost" @click="clearAllFilters">
              {{ t('home.plaza.clearAll') }}
            </button>
            <button type="button" class="btn-mint" @click="customEmployee">
              {{ guest ? t('home.plaza.customCtaGuest') : t('home.plaza.customCta') }}
            </button>
          </div>
        </div>

        <!-- Employee Showcase Cards -->
        <div v-else class="emp-grid">
          <article
            v-for="item in visibleItems"
            :key="item.id"
            class="emp-card"
            data-testid="plaza-employee-card"
            @click="onCardClick($event, item)"
          >
            <div class="emp-card-head">
              <div class="emp-portrait">
                <D2EmployeeAvatar :name="item.name" :preset="item.avatar" :identity-key="item.id" size="xl" rounded="square" class="emp-avatar" />
              </div>
              <div class="emp-identity">
                <h3>{{ item.name }}</h3>
                <p v-if="itemMetaLine(item)" class="emp-meta">{{ itemMetaLine(item) }}</p>
                <p class="emp-role">{{ item.role }}</p>
              </div>
            </div>

            <div class="emp-deliverable">
              <span class="emp-deliv-label">{{ t('home.market.deliverables') }}</span>
              <strong class="emp-deliv-title">{{ item.deliverables || item.role }}</strong>
              <p v-if="firstOutput(item)" class="emp-deliv-sample">{{ firstOutput(item) }}</p>
            </div>

            <div class="emp-card-foot">
              <span class="emp-cap-summary">{{ capabilitySummary(item) }}</span>
              <button type="button" class="emp-hire-btn" @click="hire(item)">
                {{ guest ? t('home.market.hireGuest') : t('home.market.hire') }}
              </button>
            </div>
          </article>
        </div>

        <!-- Pagination (signed-in multi-page results) -->
        <nav v-if="!guest && effectiveState === 'ready' && totalPages > 1" class="pagination" :aria-label="t('home.plaza.title')">
          <button type="button" class="btn-ghost" :disabled="page <= 1" @click="goPage(page - 1)">
            {{ t('home.plaza.prevPage') }}
          </button>
          <span class="page-info tabular">{{ t('home.plaza.pageSummary', { page, totalPages, total: totalCount }) }}</span>
          <button type="button" class="btn-ghost" :disabled="page >= totalPages" @click="goPage(page + 1)">
            {{ t('home.plaza.nextPage') }}
          </button>
        </nav>

        <!-- Bottom Custom Role Band -->
        <section class="custom-band">
          <div class="custom-copy">
            <h2>{{ t('home.plaza.customTitle') }}</h2>
            <p>{{ t('home.plaza.customDesc') }}</p>
          </div>
          <button type="button" class="btn-mint" @click="customEmployee">
            {{ guest ? t('home.plaza.customCtaGuest') : t('home.plaza.customCta') }}
          </button>
        </section>
      </div>
    </main>

    <HomeFooter :theme="theme" />

    <button v-if="scrolledDown" type="button" class="to-top" :aria-label="t('home.backToTop')" @click="scrollToTop">↑</button>

    <HomeTemplateDrawer
      :template="drawerTemplate"
      :guest="guest"
      :theme="theme"
      :can-create="!guest && Boolean(drawerTemplate?.template)"
      @close="closeDrawer"
      @create="hire"
      @try="tryTemplate"
    />
  </div>
</template>

<style scoped>
.kiko-plaza {
  min-height: 100vh;
  min-height: 100dvh;
  display: flex;
  flex-direction: column;
  background: var(--home-bg);
  color: var(--home-text);
  transition: background-color 240ms var(--home-ease), color 240ms var(--home-ease);
  font-family: var(--home-font);
  font-size: 14px;
  line-height: 1.6;
  -webkit-font-smoothing: antialiased;
}
.kiko-plaza :deep(button:focus-visible),
.kiko-plaza :deep(a:focus-visible),
.kiko-plaza :deep(input:focus-visible),
.kiko-plaza :deep(select:focus-visible) {
  outline: 2px solid var(--home-mint);
  outline-offset: 2px;
}
.plaza-main { flex: 1; }
.container { max-width: 1440px; margin: 0 auto; padding: 0 40px; }
.tabular { font-variant-numeric: tabular-nums; }
.sr-only { position: absolute; width: 1px; height: 1px; overflow: hidden; clip: rect(0 0 0 0); white-space: nowrap; }

/* Masthead */
.masthead {
  position: relative;
  overflow: hidden;
  padding: 36px 0 24px;
}
.masthead-wash {
  position: absolute;
  inset: -64px 0 0;
  pointer-events: none;
  background: var(--home-plaza-wash);
}
.masthead-inner {
  position: relative;
  display: flex;
  align-items: flex-end;
  justify-content: space-between;
  gap: 32px;
}
.masthead-copy { min-width: 0; max-width: 680px; }
.masthead-copy h1 {
  margin: 0;
  font-size: clamp(30px, 3.2vw, 42px);
  font-weight: 800;
  line-height: 1.12;
  letter-spacing: -0.03em;
}
.masthead-sub {
  margin: 10px 0 0;
  font-size: 15px;
  line-height: 1.55;
  color: var(--home-text-2);
}
.masthead-meta {
  margin: 8px 0 0;
  font-size: 13px;
  color: var(--home-muted);
}
.masthead-right {
  flex: none;
  display: flex;
  flex-direction: column;
  align-items: flex-end;
  gap: 12px;
}
.parade {
  display: flex;
  align-items: center;
}
.parade-item {
  position: relative;
  margin-left: -10px;
  border-radius: 16px;
  transition: transform 200ms var(--home-ease), z-index 0ms;
}
.parade-item:first-child { margin-left: 0; }
.parade-item:hover,
.parade-item:focus-visible {
  transform: translateY(-5px) scale(1.06);
  z-index: 4;
}
.parade-avatar {
  width: 56px !important;
  height: 56px !important;
  border-radius: 15px !important;
  border: 2px solid var(--home-bg) !important;
  background: var(--home-portrait-bg) !important;
  box-shadow: 0 8px 20px -12px var(--home-shadow);
}
.manage-link {
  font-size: 13px;
  font-weight: 600;
  color: var(--home-accent-text) !important;
  transition: opacity 160ms var(--home-ease);
}
.manage-link:hover { opacity: 0.8; }

/* Controls strip */
.controls-wrap { position: relative; margin-top: 24px; }
.controls-bar {
  display: flex;
  align-items: center;
  gap: 12px;
  flex-wrap: wrap;
}
.segmented {
  display: inline-flex;
  align-items: center;
  padding: 3px;
  border-radius: 12px;
  background: var(--home-surface-2);
  border: 1px solid var(--home-line);
  flex: none;
}
.seg-tab {
  height: 36px;
  padding: 0 16px !important;
  border-radius: 9px;
  font-size: 14px;
  font-weight: 500;
  color: var(--home-text-3);
  white-space: nowrap;
  transition: background-color 160ms var(--home-ease), color 160ms var(--home-ease);
}
.seg-tab:hover { color: var(--home-text); }
.seg-tab[aria-selected='true'] {
  background: var(--home-surface) !important;
  color: var(--home-text);
  font-weight: 700;
  box-shadow: 0 2px 8px -4px var(--home-shadow);
}

.search-field {
  flex: 1 1 320px;
  min-width: 0;
  height: 44px;
  display: flex;
  align-items: center;
  gap: 10px;
  padding: 0 14px;
  border-radius: 12px;
  background: var(--home-surface);
  border: 1px solid var(--home-line-2);
  transition: border-color 180ms var(--home-ease), box-shadow 180ms var(--home-ease);
}
.search-field:focus-within {
  border-color: var(--home-mint-line);
  box-shadow: 0 0 0 3px var(--home-mint-soft);
}
.search-icon { flex: none; color: var(--home-muted); }
.search-input {
  flex: 1;
  min-width: 0;
  border: 0;
  background: transparent;
  color: var(--home-text);
  font: inherit;
  font-size: 14px;
  outline: none !important;
}
.search-input::placeholder { color: var(--home-faint); }
.search-clear {
  flex: none;
  width: 24px;
  height: 24px;
  border-radius: 999px;
  display: inline-flex;
  align-items: center;
  justify-content: center;
  font-size: 12px;
  color: var(--home-muted);
}
.search-clear:hover { background: var(--home-hover); color: var(--home-text); }

.controls-end {
  display: flex;
  align-items: center;
  gap: 10px;
  flex: none;
}
.filter-toggle {
  height: 44px;
  padding: 0 16px !important;
  border-radius: 12px;
  display: inline-flex;
  align-items: center;
  gap: 8px;
  background: var(--home-surface) !important;
  border: 1px solid var(--home-line-2) !important;
  color: var(--home-text-2);
  font-size: 14px;
  font-weight: 500;
  white-space: nowrap;
  transition: border-color 160ms var(--home-ease), background-color 160ms var(--home-ease), color 160ms var(--home-ease);
}
.filter-toggle:hover { border-color: var(--home-line-3) !important; color: var(--home-text); }
.filter-toggle.is-open {
  background: var(--home-mint-soft) !important;
  border-color: var(--home-mint-line) !important;
  color: var(--home-text);
  font-weight: 600;
}
.sort-wrap { display: inline-flex; align-items: center; }
.sort-select {
  height: 44px;
  padding: 0 32px 0 14px;
  border-radius: 12px;
  background: var(--home-surface);
  border: 1px solid var(--home-line-2);
  color: var(--home-text-1);
  font: inherit;
  font-size: 14px;
  font-weight: 500;
  cursor: pointer;
  appearance: none;
  background-image: linear-gradient(45deg, transparent 50%, var(--home-muted) 50%), linear-gradient(135deg, var(--home-muted) 50%, transparent 50%);
  background-position: calc(100% - 16px) 50%, calc(100% - 11px) 50%;
  background-size: 5px 5px, 5px 5px;
  background-repeat: no-repeat;
  transition: border-color 160ms var(--home-ease);
}
.sort-select:hover { border-color: var(--home-line-3); }

/* Sticky Industry Rail */
.taxonomy-bar {
  position: sticky;
  top: 64px;
  z-index: 30;
  background: rgb(var(--home-bg-rgb) / 0.94);
  backdrop-filter: blur(14px);
  -webkit-backdrop-filter: blur(14px);
  border-top: 1px solid var(--home-divider);
  border-bottom: 1px solid var(--home-divider);
}
.industry-row {
  display: flex;
  align-items: center;
  justify-content: space-between;
  gap: 16px;
}
.tab-strip {
  display: flex;
  align-items: center;
  gap: 24px;
  overflow-x: auto;
  scrollbar-width: none;
  min-width: 0;
}
.tab-strip::-webkit-scrollbar { display: none; }
.ind-tab {
  position: relative;
  flex: none;
  height: 48px;
  display: inline-flex;
  align-items: center;
  font-size: 14px;
  font-weight: 500;
  color: var(--home-muted);
  white-space: nowrap;
  transition: color 160ms var(--home-ease);
}
.ind-tab:hover { color: var(--home-text); }
.ind-tab[aria-selected='true'] {
  color: var(--home-text);
  font-weight: 700;
}
.ind-tab[aria-selected='true']::after {
  content: '';
  position: absolute;
  left: 0;
  right: 0;
  bottom: 0;
  height: 2px;
  border-radius: 2px 2px 0 0;
  background: var(--home-mint);
}
.more-ind-btn {
  flex: none;
  font-size: 13px;
  font-weight: 500;
  color: var(--home-muted) !important;
  white-space: nowrap;
  transition: color 160ms var(--home-ease);
}
.more-ind-btn:hover { color: var(--home-text) !important; }

.sub-row {
  display: flex;
  align-items: center;
  gap: 18px;
  overflow-x: auto;
  scrollbar-width: none;
  padding: 10px 0 12px;
  border-top: 1px solid var(--home-divider);
}
.sub-row::-webkit-scrollbar { display: none; }
.sub-tab {
  flex: none;
  font-size: 13px;
  font-weight: 500;
  color: var(--home-muted);
  white-space: nowrap;
  padding: 4px 10px !important;
  border-radius: 8px;
  transition: background-color 160ms var(--home-ease), color 160ms var(--home-ease);
}
.sub-tab:hover { color: var(--home-text); background: var(--home-hover) !important; }
.sub-tab[aria-selected='true'] {
  color: var(--home-accent-text);
  background: var(--home-mint-soft) !important;
  font-weight: 600;
}

/* Multi-dimensional Tags Panel */
.tags-panel {
  padding: 16px 0 18px;
  border-top: 1px solid var(--home-divider);
  display: flex;
  flex-direction: column;
  gap: 12px;
}
.tags-panel-head {
  display: flex;
  align-items: center;
  justify-content: space-between;
  gap: 12px;
  font-size: 13px;
  color: var(--home-muted);
}
.tags-dims {
  display: flex;
  flex-direction: column;
  gap: 10px;
}
.tag-dim-row {
  display: flex;
  align-items: baseline;
  gap: 16px;
}
.tag-dim-label {
  flex: none;
  min-width: 124px;
  font-size: 13px;
  font-weight: 600;
  color: var(--home-text-2);
}
.tag-dim-list {
  display: flex;
  flex-wrap: wrap;
  gap: 8px;
}
.tag-option {
  padding: 5px 12px !important;
  border-radius: 999px;
  font-size: 13px;
  font-weight: 500;
  color: var(--home-text-2);
  background: var(--home-surface-2) !important;
  border: 1px solid var(--home-line) !important;
  transition: background-color 160ms var(--home-ease), border-color 160ms var(--home-ease), color 160ms var(--home-ease);
}
.tag-option:hover { color: var(--home-text); border-color: var(--home-line-3) !important; }
.tag-option[aria-pressed='true'] {
  background: var(--home-mint-soft) !important;
  border-color: var(--home-mint-line) !important;
  color: var(--home-text);
  font-weight: 600;
}

/* Directory Body */
.directory-body {
  padding-top: 28px;
  padding-bottom: 64px;
}
.active-summary {
  display: flex;
  align-items: center;
  justify-content: space-between;
  gap: 12px;
  margin-bottom: 20px;
  font-size: 13px;
  color: var(--home-muted);
}
.link-mint {
  font-size: 13px;
  font-weight: 600;
  color: var(--home-accent-text) !important;
}
.link-mint:hover { opacity: 0.8; }

/* Employee Showcase Cards */
.emp-grid {
  display: grid;
  grid-template-columns: repeat(3, minmax(0, 1fr));
  gap: 24px;
}
.emp-card {
  display: flex;
  flex-direction: column;
  min-width: 0;
  border-radius: 20px;
  overflow: hidden;
  background: var(--home-surface);
  border: 1px solid var(--home-line);
  cursor: pointer;
  transition: transform 220ms var(--home-ease), border-color 220ms var(--home-ease), box-shadow 220ms var(--home-ease);
}
.emp-card:hover {
  transform: translateY(-3px);
  border-color: var(--home-mint-line);
  box-shadow: var(--home-card-hover-shadow);
}
.emp-card-head {
  display: flex;
  align-items: flex-start;
  gap: 16px;
  padding: 20px 20px 18px;
}
.emp-portrait {
  flex: none;
  width: 76px;
  height: 76px;
  border-radius: 18px;
  overflow: hidden;
  background: var(--home-portrait-bg);
  border: 1px solid var(--home-line);
}
.emp-avatar {
  width: 100% !important;
  height: 100% !important;
  border-radius: 0 !important;
  border: 0 !important;
  background: transparent !important;
  transition: transform 320ms var(--home-ease);
}
.emp-avatar :deep(img) {
  width: 100%;
  height: 100%;
  object-fit: cover;
  object-position: center 18%;
}
.emp-card:hover .emp-avatar { transform: scale(1.06); }
.emp-identity {
  flex: 1;
  min-width: 0;
  display: flex;
  flex-direction: column;
  gap: 3px;
}
.emp-identity h3 {
  margin: 0;
  font-size: 17px;
  font-weight: 700;
  line-height: 1.3;
  letter-spacing: -0.01em;
  overflow: hidden;
  text-overflow: ellipsis;
  white-space: nowrap;
}
.emp-meta {
  margin: 0;
  font-size: 13px;
  font-weight: 500;
  color: var(--home-accent-text);
  overflow: hidden;
  text-overflow: ellipsis;
  white-space: nowrap;
}
.emp-role {
  margin: 3px 0 0;
  font-size: 14px;
  line-height: 1.5;
  color: var(--home-text-2);
  display: -webkit-box;
  -webkit-line-clamp: 2;
  -webkit-box-orient: vertical;
  overflow: hidden;
}

.emp-deliverable {
  flex: 1;
  padding: 16px 20px;
  background: var(--home-inset);
  border-top: 1px solid var(--home-divider);
  border-bottom: 1px solid var(--home-divider);
  display: flex;
  flex-direction: column;
  gap: 6px;
}
.emp-deliv-label {
  font-size: 13px;
  color: var(--home-muted);
}
.emp-deliv-title {
  font-size: 14px;
  font-weight: 600;
  line-height: 1.45;
  color: var(--home-text-1);
  display: -webkit-box;
  -webkit-line-clamp: 2;
  -webkit-box-orient: vertical;
  overflow: hidden;
}
.emp-deliv-sample {
  margin: 2px 0 0;
  padding-left: 10px;
  border-left: 2px solid var(--home-mint-line);
  font-size: 13px;
  line-height: 1.5;
  color: var(--home-muted);
  display: -webkit-box;
  -webkit-line-clamp: 2;
  -webkit-box-orient: vertical;
  overflow: hidden;
}

.emp-card-foot {
  padding: 14px 20px;
  display: flex;
  align-items: center;
  justify-content: space-between;
  gap: 12px;
}
.emp-cap-summary {
  min-width: 0;
  font-size: 13px;
  color: var(--home-muted);
  overflow: hidden;
  text-overflow: ellipsis;
  white-space: nowrap;
}
.emp-hire-btn {
  flex: none;
  height: 34px;
  padding: 0 16px !important;
  border-radius: 999px;
  font-size: 13px;
  font-weight: 600;
  white-space: nowrap;
  background: var(--home-surface-2) !important;
  border: 1px solid var(--home-line-3) !important;
  color: var(--home-text);
  transition: background-color 160ms var(--home-ease), border-color 160ms var(--home-ease), color 160ms var(--home-ease);
}
.emp-card:hover .emp-hire-btn,
.emp-hire-btn:hover,
.emp-hire-btn:focus-visible {
  background: var(--home-mint) !important;
  border-color: var(--home-mint) !important;
  color: var(--home-on-mint) !important;
}

/* Skeletons */
.emp-skeleton {
  border-radius: 20px;
  overflow: hidden;
  background: var(--home-surface);
  border: 1px solid var(--home-line);
}
.sk-head { display: flex; gap: 16px; padding: 20px; }
.sk-avatar { width: 76px; height: 76px; border-radius: 18px; flex: none; background: var(--home-skeleton-a); }
.sk-lines { flex: 1; display: flex; flex-direction: column; gap: 10px; justify-content: center; }
.sk-band { padding: 18px 20px; background: var(--home-inset); border-top: 1px solid var(--home-divider); border-bottom: 1px solid var(--home-divider); display: flex; flex-direction: column; gap: 10px; }
.sk-foot { padding: 14px 20px; display: flex; align-items: center; justify-content: space-between; }
.sk-line { height: 12px; border-radius: 6px; background: var(--home-skeleton-b); }
.sk-btn { width: 74px; height: 34px; border-radius: 999px; background: var(--home-skeleton-a); }
.w-35 { width: 35%; }
.w-40 { width: 40%; }
.w-45 { width: 45%; }
.w-60 { width: 60%; }
.w-70 { width: 70%; }
.w-85 { width: 85%; }
.w-90 { width: 90%; }

/* Empty / Error State */
.empty-state {
  padding: 64px 24px;
  text-align: center;
  border-radius: 20px;
  background: var(--home-surface);
  border: 1px solid var(--home-line);
  display: flex;
  flex-direction: column;
  align-items: center;
  gap: 10px;
}
.empty-title { margin: 0; font-size: 18px; font-weight: 700; }
.empty-desc { margin: 0; max-width: 48ch; font-size: 14px; color: var(--home-muted); }
.empty-actions { margin-top: 8px; display: flex; flex-wrap: wrap; justify-content: center; gap: 10px; }

/* Pagination */
.pagination {
  margin-top: 32px;
  display: flex;
  align-items: center;
  justify-content: center;
  gap: 16px;
}
.page-info { font-size: 13px; color: var(--home-muted); }

/* Buttons */
.btn-mint {
  display: inline-flex;
  align-items: center;
  justify-content: center;
  gap: 6px;
  height: 40px;
  padding: 0 20px !important;
  border-radius: 999px;
  background: var(--home-mint) !important;
  color: var(--home-on-mint) !important;
  font-size: 14px;
  font-weight: 700;
  white-space: nowrap;
  transition: background-color 160ms var(--home-ease), transform 160ms var(--home-ease);
}
.btn-mint:hover { background: var(--home-mint-hover) !important; }
.btn-mint:active { transform: scale(0.98); }
.btn-ghost {
  display: inline-flex;
  align-items: center;
  justify-content: center;
  height: 36px;
  padding: 0 16px !important;
  border-radius: 999px;
  background: var(--home-surface-2) !important;
  border: 1px solid var(--home-line-3) !important;
  font-size: 13px;
  font-weight: 600;
  white-space: nowrap;
  transition: background-color 160ms var(--home-ease), color 160ms var(--home-ease), border-color 160ms var(--home-ease);
}
.btn-ghost:hover:not(:disabled) {
  background: var(--home-invert-bg) !important;
  border-color: var(--home-invert-bg) !important;
  color: var(--home-invert-text) !important;
}
.btn-ghost:disabled { opacity: 0.45; cursor: not-allowed; }

/* Bottom Custom Role Band */
.custom-band {
  margin-top: 48px;
  display: flex;
  align-items: center;
  justify-content: space-between;
  gap: 24px;
  padding: 32px 36px;
  border-radius: 22px;
  border: 1px solid var(--home-line);
  background: radial-gradient(90% 140% at 0% 0%, var(--home-glow) 0%, var(--home-surface) 56%);
}
.custom-copy h2 {
  margin: 0;
  font-size: clamp(20px, 2vw, 24px);
  font-weight: 700;
  letter-spacing: -0.02em;
  line-height: 1.3;
}
.custom-copy p {
  margin: 8px 0 0;
  max-width: 56ch;
  font-size: 14px;
  color: var(--home-muted);
}

.to-top {
  position: fixed;
  right: 20px;
  bottom: 20px;
  z-index: 40;
  width: 48px;
  height: 48px;
  border-radius: 999px;
  background: var(--home-surface-1) !important;
  border: 1px solid var(--home-line-2) !important;
  box-shadow: 0 10px 30px -12px var(--home-shadow);
  font-size: 18px;
}
.to-top:hover { background: var(--home-surface-2) !important; }

@media (max-width: 1120px) {
  .emp-grid { grid-template-columns: repeat(2, minmax(0, 1fr)); }
  .masthead-inner { align-items: flex-start; flex-direction: column; gap: 20px; }
  .masthead-right { align-items: flex-start; }
}
@media (max-width: 767px) {
  .container { padding: 0 16px; }
  .masthead { padding: 24px 0 18px; }
  .parade-avatar { width: 46px !important; height: 46px !important; border-radius: 12px !important; }
  .controls-bar { flex-direction: column; align-items: stretch; }
  .segmented { width: 100%; }
  .seg-tab { flex: 1; }
  .search-field { flex: none; width: 100%; }
  .controls-end { width: 100%; }
  .filter-toggle, .sort-wrap, .sort-select { flex: 1; width: 100%; }
  .tab-strip {
    gap: 18px;
    padding-right: 18px;
    -webkit-mask-image: linear-gradient(to right, #000 86%, transparent 100%);
    mask-image: linear-gradient(to right, #000 86%, transparent 100%);
  }
  .tag-dim-row { flex-direction: column; gap: 6px; }
  .tag-dim-label { min-width: 0; width: auto; }
  .emp-grid { grid-template-columns: 1fr; gap: 18px; }
  .custom-band { flex-direction: column; align-items: flex-start; padding: 24px; }
}
@media (prefers-reduced-motion: reduce) {
  .emp-card, .emp-avatar, .parade-item, .emp-hire-btn { transition: none; }
}
</style>

<style src="./home-theme.css"></style>
