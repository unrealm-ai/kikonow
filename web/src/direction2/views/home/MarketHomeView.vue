<script setup lang="ts">
import { computed, onMounted, onUnmounted, ref, watch } from 'vue';
import { useMessage } from 'naive-ui';
import D2EmployeeAvatar from '../../components/D2EmployeeAvatar.vue';
import LanguageSwitcher from '../../components/LanguageSwitcher.vue';
import SiteContactModal from '../../components/SiteContactModal.vue';
import {
  ICP_FILING_URL,
  hasSiteContactInfo,
  hasSiteFilingInfo,
  isSafeSiteLink,
  loadSiteInfo,
  publicSecurityFilingUrl,
  siteInfo,
} from '../../api/site';
import HomeEmployeeOrbit, { type HeroOrbitEmployee } from './HomeEmployeeOrbit.vue';
import HomeMissionTheater from './HomeMissionTheater.vue';
import HomeTemplateDrawer from './HomeTemplateDrawer.vue';
import { blogUrl, docsUrl, landingUrl, useI18n } from '../../i18n';
import { getIndustryDef } from '../../constants/market-taxonomy';
import { templatesApi, type AgentTemplate } from '../../api/templates';
import { agentsApi, type Agent } from '../../api/agents';
import type { AssistantCard } from '../../api/assistant';
import { resolveDistinctTemplateAvatars, type UserProfile, type WorkspaceInfo } from '../../types';
import {
  SELF_HOST_COMMAND, fromAgentTemplate, loadHomeMedia, matchTemplates, officialCatalogCounts, officialCatalogTemplates,
  pickText, readHomeTheme, saveHomeTheme, takeHomeIntent,
  type HomeHeroVariant, type HomeIntent, type HomeMedia, type HomeTemplate, type HomeTemplateLaunch, type HomeTheme, type ScenarioKey,
} from '../../api/home';

const props = defineProps<{
  guest: boolean;
  authOpen?: boolean | undefined;
  heroVariant?: HomeHeroVariant | undefined;
  user?: UserProfile | null | undefined;
  workspaces?: WorkspaceInfo[] | undefined;
  currentWorkspace?: WorkspaceInfo | null | undefined;
  assistantAgentId?: string | undefined;
  assistantCards?: AssistantCard[] | undefined;
  platformAdmin?: boolean | undefined;
  pendingApprovals?: number | undefined;
}>();
const emit = defineEmits<{
  requestAuth: [intent: HomeIntent | null, tab: 'login' | 'register', subjectName?: string];
  themeChange: [theme: HomeTheme];
  navigate: [view: string, param?: string, targetId?: string];
  openTemplate: [launch: HomeTemplateLaunch];
  openAssistant: [draft?: string];
  assistantDemo: [scenario: ScenarioKey];
  switchWorkspace: [id: string];
  logout: [];
}>();

const { t, locale } = useI18n();
const message = useMessage();
const root = ref<HTMLElement>();
const contactOpen = ref(false);
const showFooterMeta = computed(() =>
  Boolean(siteInfo.value.contact_emails.length > 0 || siteInfo.value.contact_phone || hasSiteFilingInfo.value),
);

// ---------- colour theme ----------
const theme = ref<HomeTheme>(readHomeTheme());
const themeToggleLabel = computed(() => theme.value === 'dark' ? t('home.theme.toLight') : t('home.theme.toDark'));
function toggleTheme() {
  theme.value = theme.value === 'dark' ? 'light' : 'dark';
  saveHomeTheme(theme.value);
  emit('themeChange', theme.value);
}
const theater = ref<InstanceType<typeof HomeMissionTheater>>();
const composerInput = ref<HTMLTextAreaElement>();

// ---------- media wall ----------
const media = ref<HomeMedia>({ rows: [], gallery: [] });
let mediaAbort: AbortController | undefined;
async function refreshMedia() {
  mediaAbort?.abort();
  const controller = mediaAbort = new AbortController();
  try {
    const value = await loadHomeMedia(controller.signal);
    if (!controller.signal.aborted) media.value = value;
  } catch {
    // The wall is decorative; a missing manifest leaves the hero on a plain background.
  }
}

// ---------- templates ----------
type Scope = 'official' | 'workspace';
const scope = ref<Scope>('official');
const industry = ref('');
const search = ref('');
const official = ref<AgentTemplate[]>([]);
const workspace = ref<AgentTemplate[]>([]);
const loadState = ref<Record<Scope, 'idle' | 'loading' | 'ready' | 'error'>>({ official: 'idle', workspace: 'idle' });
const officialTotal = ref(0);
const agents = ref<Agent[]>([]);
const agentsState = ref<'idle' | 'loading' | 'ready' | 'error'>('idle');
let dataAbort: AbortController | undefined;

const spreadTemplates = computed(() => {
  const rawOfficial = props.guest
    ? officialCatalogTemplates(locale.value)
    : official.value.map(item => fromAgentTemplate(item, locale.value));
  const rawWorkspace = props.guest
    ? []
    : workspace.value.map(item => fromAgentTemplate(item, locale.value));
  const combined = [...rawOfficial, ...rawWorkspace];
  const avatars = resolveDistinctTemplateAvatars(
    combined,
    item => item.avatar,
    item => item.key || item.id,
  );
  const apply = (list: HomeTemplate[], offset: number) => list.map((item, idx) => {
    const avatar = avatars[offset + idx]!;
    return avatar === item.avatar ? item : { ...item, avatar };
  });
  return {
    official: apply(rawOfficial, 0),
    workspace: apply(rawWorkspace, rawOfficial.length),
  };
});
const officialTemplates = computed<HomeTemplate[]>(() => spreadTemplates.value.official);
const workspaceTemplates = computed<HomeTemplate[]>(() => spreadTemplates.value.workspace);
const allTemplates = computed(() => [...officialTemplates.value, ...workspaceTemplates.value]);
const scopeTemplates = computed(() => scope.value === 'official' ? officialTemplates.value : workspaceTemplates.value);
const scopeState = computed(() => props.guest ? 'ready' : loadState.value[scope.value]);
const industryTabs = computed(() => {
  const seen = new Map<string, string>();
  for (const item of scopeTemplates.value) {
    const def = getIndustryDef(item.industry, item.category);
    if (def && !seen.has(def.key)) seen.set(def.key, t(def.labelKey));
  }
  return [...seen].map(([key, label]) => ({ key, label }));
});
const visibleTemplates = computed(() => {
  const q = search.value.trim().toLowerCase();
  return scopeTemplates.value.filter(item => {
    if (industry.value && getIndustryDef(item.industry, item.category)?.key !== industry.value) return false;
    if (!q) return true;
    return [item.name, item.role, item.deliverables, item.audience, ...item.tags].join(' ').toLowerCase().includes(q);
  });
});
const hotTemplates = computed(() => officialTemplates.value.slice(0, 12));
const counts = officialCatalogCounts();
const industryLabel = (item: HomeTemplate) => {
  const def = getIndustryDef(item.industry, item.category);
  return def ? t(def.labelKey) : '';
};
const firstOutput = (item: HomeTemplate) => item.examples.find(e => e.output)?.output ?? '';

async function loadSignedInData(workspaceId: string) {
  dataAbort?.abort();
  const controller = dataAbort = new AbortController();
  const { signal } = controller;
  official.value = []; workspace.value = []; agents.value = [];
  loadState.value = { official: 'loading', workspace: 'loading' };
  agentsState.value = 'loading';
  const query = () => new URLSearchParams({ page: '1', page_size: '50', sort_by: 'recommended' });
  const settle = async <T,>(work: Promise<T>, apply: (value: T) => void, fail: () => void) => {
    try { const value = await work; if (!signal.aborted) apply(value); } catch { if (!signal.aborted) fail(); }
  };
  await Promise.all([
    settle(templatesApi.list(workspaceId, true, query(), signal), page => { official.value = page.items; officialTotal.value = page.total; loadState.value.official = 'ready'; }, () => { loadState.value.official = 'error'; }),
    settle(templatesApi.list(workspaceId, false, query(), signal), page => { workspace.value = page.items; loadState.value.workspace = 'ready'; }, () => { loadState.value.workspace = 'error'; }),
    settle(agentsApi.list(workspaceId, 1, signal), page => { agents.value = page.items.filter(agent => !agent.is_assistant); agentsState.value = 'ready'; }, () => { agentsState.value = 'error'; }),
  ]);
}
function retryTemplates() { if (props.currentWorkspace) void loadSignedInData(props.currentWorkspace.id); }


// ---------- composer & matching ----------
const prompt = ref('');
const matches = ref<HomeTemplate[]>([]);
const matchOpen = ref(false);
const assistantReady = computed(() => !props.guest && Boolean(props.assistantAgentId));
const quickTasks = computed(() => [
  { key: 'reconcile', label: t('home.quick.reconcileLabel'), text: t('home.quick.reconcileText') },
  { key: 'brief', label: t('home.quick.briefLabel'), text: t('home.quick.briefText') },
  { key: 'content', label: t('home.quick.contentLabel'), text: t('home.quick.contentText') },
  { key: 'meeting', label: t('home.quick.meetingLabel'), text: t('home.quick.meetingText') },
]);
function previewMatch(text: string) {
  matches.value = matchTemplates(text, allTemplates.value);
  matchOpen.value = true;
}
function runMatch() {
  const text = prompt.value.trim();
  if (props.guest) {
    if (text) {
      previewMatch(text);
      emit('requestAuth', { kind: 'task', prompt: text }, 'register');
    } else {
      emit('requestAuth', null, 'register');
    }
    return;
  }
  if (!text) { message.info(t('home.composer.empty')); composerInput.value?.focus(); return; }
  previewMatch(text);
}
function useQuick(text: string) {
  prompt.value = text;
  if (props.guest) {
    previewMatch(text);
    return;
  }
  runMatch();
}
function dismissMatch() { matchOpen.value = false; matches.value = []; }
function onComposerKey(event: KeyboardEvent) {
  if (event.key === 'Enter' && !event.shiftKey && !event.isComposing) { event.preventDefault(); runMatch(); }
}
function toAssistant(text = prompt.value.trim(), subjectName?: string) {
  if (props.guest) { emit('requestAuth', { kind: 'task', prompt: text }, 'register', subjectName); return; }
  if (!assistantReady.value) { message.warning(t('home.match.assistantUnavailable')); return; }
  emit('openAssistant', text || undefined);
}

// ---------- hiring & drawer ----------
const drawerTemplate = ref<HomeTemplate | null>(null);
function openDrawer(item: HomeTemplate) { drawerTemplate.value = item; }
function closeDrawer() { drawerTemplate.value = null; }
/** Cards open the drawer, except when the click landed on one of their own buttons. */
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
    emit('requestAuth', item.key ? { kind: 'task', prompt: value, templateKey: item.key } : { kind: 'task', prompt: value }, 'register', item.name);
    return;
  }
  if (!assistantReady.value) { message.warning(t('home.match.assistantUnavailable')); return; }
  closeDrawer();
  emit('openAssistant', value);
}
function templateByKey(key: string) { return officialTemplates.value.find(item => item.key === key); }
const contentEditor = computed(() => templateByKey('content-editor'));
function openGalleryItem(key: string) { const item = key ? templateByKey(key) : undefined; if (item) openDrawer(item); }

// ---------- sections & media actions ----------
function scrollToSection(id: string) {
  root.value?.querySelector<HTMLElement>(`#${id}`)?.scrollIntoView({ behavior: 'smooth', block: 'start' });
}
function focusScenario(key: ScenarioKey) {
  theater.value?.focusScenario(key);
  scrollToSection('home-theater');
}
function onOrbitPreview(employee: HeroOrbitEmployee) {
  if (employee.template) { openDrawer(employee.template); return; }
  if (employee.scenario) { focusScenario(employee.scenario); return; }
  if (employee.hirePrompt) {
    prompt.value = employee.hirePrompt;
    composerInput.value?.focus();
  }
}
function onOrbitHire(employee: HeroOrbitEmployee) {
  if (employee.template) { hire(employee.template); return; }
  if (employee.hirePrompt) { toAssistant(employee.hirePrompt, employee.fullName); return; }
  scrollToSection('home-templates');
}
function runReal(key: ScenarioKey) {
  if (props.guest) { emit('requestAuth', { kind: 'scenario', scenario: key }, 'register'); return; }
  if (!props.assistantCards?.some(card => card.key === key)) { message.warning(t('home.match.assistantUnavailable')); return; }
  emit('assistantDemo', key);
}
function customEmployee() {
  const text = t('home.custom.prompt');
  if (assistantReady.value) { emit('openAssistant', text); return; }
  prompt.value = text;
  scrollToSection('home-top');
  composerInput.value?.focus();
}
async function copyCommand() {
  try {
    await navigator.clipboard.writeText(SELF_HOST_COMMAND);
    message.success(t('home.selfhost.copied'));
  } catch {
    message.warning(t('home.selfhost.copyFailed'));
  }
}
function scrollRail(id: string, direction: 1 | -1) {
  const rail = root.value?.querySelector<HTMLElement>(`#${id}`);
  rail?.scrollBy({ left: direction * rail.clientWidth * 0.8, behavior: 'smooth' });
}

// ---------- header menus ----------
const menu = ref<'' | 'workspace' | 'account'>('');
function toggleMenu(name: 'workspace' | 'account') { menu.value = menu.value === name ? '' : name; }
function onDocumentClick(event: MouseEvent) {
  if (menu.value && !(event.target as HTMLElement | null)?.closest('.menu-anchor')) menu.value = '';
}
function go(view: string, param?: string, targetId?: string) { menu.value = ''; emit('navigate', view, param, targetId); }
function pickWorkspace(id: string) { menu.value = ''; emit('switchWorkspace', id); }

// ---------- guest perk ----------
const PERK_KEY = 'kiko:home-perk-dismissed';
const perkOpen = ref(false);
let perkTimer: ReturnType<typeof setTimeout> | undefined;
function dismissPerk() {
  perkOpen.value = false;
  try { sessionStorage.setItem(PERK_KEY, '1'); } catch { /* storage unavailable */ }
}

// ---------- scroll state: the perk only greets the first screen; back-to-top appears after it ----------
const scrolledPastHero = ref(false);
function onAnyScroll(event: Event) {
  const target = event.target;
  const top = target instanceof Element ? target.scrollTop : (document.scrollingElement?.scrollTop ?? 0);
  if (target instanceof Element && !target.contains(root.value ?? null)) return;
  scrolledPastHero.value = top > 480;
}

// ---------- restore work started before sign-in ----------
const pendingIntent = ref<HomeIntent>();
function restoreIntent() {
  const intent = pendingIntent.value;
  if (!intent) return;
  if (intent.kind === 'task') {
    pendingIntent.value = undefined;
    prompt.value = intent.prompt;
    runMatch();
    message.info(t('home.intent.restored'));
  } else if (intent.kind === 'hire') {
    if (loadState.value.official === 'loading' || loadState.value.official === 'idle') return;
    pendingIntent.value = undefined;
    const item = templateByKey(intent.templateKey);
    if (item?.template) hire(item); else message.warning(t('home.intent.templateMissing'));
  } else if (props.assistantCards?.some(card => card.key === intent.scenario)) {
    pendingIntent.value = undefined;
    emit('assistantDemo', intent.scenario);
  }
}
watch(() => [loadState.value.official, props.assistantCards] as const, () => restoreIntent());
watch(allTemplates, list => {
  if (!props.guest && matchOpen.value && prompt.value.trim()) {
    matches.value = matchTemplates(prompt.value.trim(), list);
  }
});
let scenarioFallback: ReturnType<typeof setTimeout> | undefined;

// Declared after every ref it touches: the immediate run happens during setup.
watch(() => [props.guest, props.currentWorkspace?.id] as const, ([guest, id]) => {
  scope.value = 'official'; industry.value = ''; search.value = '';
  closeDrawer(); dismissMatch();
  if (!guest && id) void loadSignedInData(id);
}, { immediate: true });
watch([scope, () => locale.value], () => { industry.value = ''; });

onMounted(() => {
  void refreshMedia();
  void loadSiteInfo();
  document.addEventListener('click', onDocumentClick);
  document.addEventListener('scroll', onAnyScroll, { capture: true, passive: true });
  if (props.guest) {
    let dismissed = false;
    try { dismissed = sessionStorage.getItem(PERK_KEY) === '1'; } catch { /* storage unavailable */ }
    if (!dismissed) perkTimer = setTimeout(() => { perkOpen.value = true; }, 700);
    return;
  }
  pendingIntent.value = takeHomeIntent();
  restoreIntent();
  if (pendingIntent.value?.kind === 'scenario') {
    const scenario = pendingIntent.value.scenario;
    // Without a demo-capable assistant, show the static scenario instead of waiting forever.
    scenarioFallback = setTimeout(() => {
      if (pendingIntent.value?.kind === 'scenario') { pendingIntent.value = undefined; focusScenario(scenario); }
    }, 4000);
  }
});
onUnmounted(() => {
  mediaAbort?.abort(); dataAbort?.abort();
  document.removeEventListener('click', onDocumentClick);
  document.removeEventListener('scroll', onAnyScroll, { capture: true });
  if (perkTimer) clearTimeout(perkTimer);
  if (scenarioFallback) clearTimeout(scenarioFallback);
});

const headline = computed(() => props.guest || !props.user?.name ? t('home.hero.headlineGuest') : t('home.hero.headlineAuth', { name: props.user.name }));
const avatarInitial = computed(() => Array.from(props.user?.name?.trim() || 'K')[0] ?? 'K');
const otherWorkspaces = computed(() => (props.workspaces ?? []).filter(ws => ws.id !== props.currentWorkspace?.id));
const channels = computed(() => [
  { key: 'feishu', label: t('home.trust.feishu') },
  { key: 'dingtalk', label: t('home.trust.dingtalk') },
  { key: 'wecom', label: t('home.trust.wecom') },
]);
</script>

<template>
  <div ref="root" class="kiko-home" :class="{ 'is-guest': guest }" :data-theme="theme">
    <!-- ================= header ================= -->
    <header class="home-header">
      <div class="header-inner">
        <div class="header-left">
          <button type="button" class="brand" @click="scrollToSection('home-top')">
            <img src="/brand/mark.svg" alt="" width="30" height="25" />
            <span>KIKO</span>
          </button>
          <nav v-if="guest" class="header-nav" :aria-label="t('home.nav.aria')">
            <button type="button" @click="scrollToSection('home-templates')">{{ t('home.nav.templates') }}</button>
            <button type="button" @click="scrollToSection('home-theater')">{{ t('home.nav.theater') }}</button>
            <button type="button" @click="scrollToSection('home-gallery')">{{ t('home.nav.gallery') }}</button>
            <button type="button" @click="scrollToSection('home-selfhost')">{{ t('home.nav.selfhost') }}</button>
            <a :href="docsUrl()">{{ t('home.nav.docs') }}</a>
            <a :href="landingUrl()">{{ t('home.nav.about') }}</a>
          </nav>
          <nav v-else class="header-nav" :aria-label="t('home.nav.aria')">
            <div class="menu-anchor">
              <button type="button" class="ws-chip" :aria-expanded="menu === 'workspace'" :aria-label="t('home.nav.workspaceMenu')" @click="toggleMenu('workspace')">
                <span class="dot" aria-hidden="true" />{{ currentWorkspace?.name }}<span aria-hidden="true">▾</span>
              </button>
              <div v-if="menu === 'workspace' && otherWorkspaces.length" class="menu">
                <button v-for="ws in otherWorkspaces" :key="ws.id" type="button" @click="pickWorkspace(ws.id)">{{ ws.name }}</button>
              </div>
            </div>
            <button type="button" @click="go('employees')">{{ t('home.nav.myEmployees') }}</button>
            <button type="button" @click="go('chat')">{{ t('home.nav.chat') }}</button>
            <button type="button" @click="go('tasks')">{{ t('home.nav.tasks') }}</button>
            <button type="button" @click="go('resources')">{{ t('home.nav.resources') }}</button>
            <button type="button" @click="go('templates')">{{ t('home.nav.templateAdmin') }}</button>
          </nav>
        </div>
        <div class="header-right">
          <button type="button" class="theme-toggle" :aria-label="themeToggleLabel" :title="themeToggleLabel" :aria-pressed="theme === 'light'" @click="toggleTheme">
            <svg v-if="theme === 'dark'" viewBox="0 0 24 24" width="18" height="18" fill="none" stroke="currentColor" stroke-width="1.8" stroke-linecap="round" aria-hidden="true">
              <circle cx="12" cy="12" r="4.2" /><path d="M12 2.5v2.2M12 19.3v2.2M4.6 4.6l1.6 1.6M17.8 17.8l1.6 1.6M2.5 12h2.2M19.3 12h2.2M4.6 19.4l1.6-1.6M17.8 6.2l1.6-1.6" />
            </svg>
            <svg v-else viewBox="0 0 24 24" width="18" height="18" fill="none" stroke="currentColor" stroke-width="1.8" stroke-linecap="round" stroke-linejoin="round" aria-hidden="true">
              <path d="M20.2 14.6A8.4 8.4 0 0 1 9.4 3.8a8.4 8.4 0 1 0 10.8 10.8Z" />
            </svg>
          </button>
          <LanguageSwitcher variant="ghost" compact class="lang" />
          <template v-if="guest">
            <button type="button" class="link-plain" @click="emit('requestAuth', null, 'login')">{{ t('home.nav.login') }}</button>
            <button type="button" class="btn-mint" @click="emit('requestAuth', null, 'register')">{{ t('home.nav.signup') }}</button>
          </template>
          <template v-else>
            <button v-if="assistantAgentId" type="button" class="chip" @click="emit('openAssistant')">{{ t('home.nav.assistant') }}</button>
            <button type="button" class="chip" :class="{ 'chip-amber': (pendingApprovals ?? 0) > 0 }" @click="go('tasks', 'approvals')">
              <span v-if="(pendingApprovals ?? 0) > 0" class="pulse" aria-hidden="true" />{{ t('home.nav.pending') }}
              <span class="tabular">{{ pendingApprovals ?? 0 }}</span>
            </button>
            <div class="menu-anchor">
              <button type="button" class="avatar-btn" :aria-expanded="menu === 'account'" :aria-label="t('home.nav.accountMenu')" @click="toggleMenu('account')">{{ avatarInitial }}</button>
              <div v-if="menu === 'account'" class="menu menu-right">
                <div class="menu-mobile">
                  <p class="menu-label">{{ currentWorkspace?.name }}</p>
                  <button v-for="ws in otherWorkspaces" :key="ws.id" type="button" @click="pickWorkspace(ws.id)">{{ ws.name }}</button>
                  <hr />
                  <button type="button" @click="go('employees')">{{ t('home.nav.myEmployees') }}</button>
                  <button type="button" @click="go('chat')">{{ t('home.nav.chat') }}</button>
                  <button type="button" @click="go('tasks')">{{ t('home.nav.tasks') }}</button>
                  <button type="button" @click="go('tasks', 'approvals')">{{ t('home.nav.pending') }} {{ pendingApprovals ?? 0 }}</button>
                  <button type="button" @click="go('resources')">{{ t('home.nav.resources') }}</button>
                  <button type="button" @click="go('templates')">{{ t('home.nav.templateAdmin') }}</button>
                  <hr />
                </div>
                <button type="button" @click="go('settings')">{{ t('home.nav.settings') }}</button>
                <button v-if="platformAdmin" type="button" @click="go('platform-admin')">{{ t('home.nav.platformAdmin') }}</button>
                <button type="button" @click="menu = ''; emit('logout')">{{ t('home.nav.logout') }}</button>
              </div>
            </div>
          </template>
        </div>
      </div>
    </header>

    <!-- guest perk (backdrop variant only so the floating card never covers the orbiting employees) -->
    <aside v-if="guest && heroVariant === 'backdrop' && perkOpen && !scrolledPastHero" class="perk" :aria-label="t('home.perk.aria')">
      <button type="button" class="perk-close" :aria-label="t('home.perk.close')" @click="dismissPerk">✕</button>
      <p class="perk-title">{{ t('home.perk.title') }}</p>
      <div class="perk-grid">
        <div><strong>{{ t('home.perk.workspace') }}</strong><span>{{ t('home.perk.workspaceDesc') }}</span></div>
        <div><strong>{{ t('home.perk.models') }}</strong><span>{{ t('home.perk.modelsDesc') }}</span></div>
        <div><strong class="mint">{{ t('home.perk.openSource') }}</strong><span>{{ t('home.perk.openSourceDesc') }}</span></div>
      </div>
      <button type="button" class="btn-mint block" @click="dismissPerk(); emit('requestAuth', null, 'register')">{{ t('home.perk.cta') }}</button>
    </aside>

    <main>
      <!-- ================= hero ================= -->
      <section id="home-top" class="hero" :class="heroVariant === 'backdrop' ? 'is-backdrop' : 'is-orbit'">
        <div v-if="heroVariant === 'backdrop'" class="hero-backdrop" aria-hidden="true">
          <div class="hero-backdrop-art" />
          <div class="hero-backdrop-grid" />
          <div class="hero-backdrop-fade" />
        </div>
        <div class="hero-content">
          <div class="wordmark" aria-hidden="true"><img src="/brand/mark.svg" alt="" /><span>KIKO</span></div>
          <h1>{{ headline }}</h1>

          <div class="composer">
            <textarea
              ref="composerInput" v-model="prompt" rows="2" :aria-label="t('home.composer.aria')"
              :placeholder="t('home.composer.placeholder')" @keydown="onComposerKey"
            />
            <div class="composer-foot">
              <span class="composer-hint">{{ t('home.composer.hint') }}</span>
              <button type="button" class="btn-mint" @click="runMatch">{{ t('home.composer.submit') }} →</button>
            </div>
          </div>
          <div class="quick" role="group" :aria-label="t('home.quick.aria')">
            <button v-for="item in quickTasks" :key="item.key" type="button" class="chip-glass" @click="useQuick(item.text)">{{ item.label }}</button>
          </div>

          <div v-if="matchOpen" class="match" aria-live="polite">
            <div class="match-head">
              <strong>{{ t('home.match.title') }}</strong>
              <button type="button" class="link-muted" @click="dismissMatch">{{ t('home.match.dismiss') }}</button>
            </div>
            <p v-if="guest" class="match-note">{{ t('home.match.guestNote') }}</p>
            <p v-if="!matches.length" class="match-note">{{ t('home.match.none') }}</p>
            <ul v-else class="match-list">
              <li v-for="item in matches" :key="item.id">
                <D2EmployeeAvatar :name="item.name" :preset="item.avatar" :identity-key="item.id" size="md" rounded="square" />
                <div class="match-text">
                  <strong>{{ item.name }}</strong>
                  <span>{{ item.role }}</span>
                </div>
                <button type="button" class="link-muted" @click="openDrawer(item)">{{ t('home.match.view') }}</button>
                <button type="button" class="btn-ghost" @click="hire(item)">{{ guest ? t('home.match.createGuest') : t('home.match.create') }}</button>
              </li>
            </ul>
            <div class="match-foot">
              <button type="button" class="btn-mint" @click="toAssistant()">{{ guest ? t('home.match.toAssistantGuest') : t('home.match.toAssistant') }}</button>
            </div>
          </div>
        </div>
        <HomeEmployeeOrbit
          v-if="heroVariant !== 'backdrop'"
          :templates="allTemplates"
          :paused="matchOpen || authOpen"
          @preview="onOrbitPreview"
          @hire="onOrbitHire"
        />
      </section>

      <div class="container">
        <!-- ================= theater ================= -->
        <div id="home-theater" class="section">
          <HomeMissionTheater ref="theater" :guest="guest" :collapsible="!guest" @run-real="runReal" />
        </div>

        <!-- ================= my team ================= -->
        <section v-if="!guest" class="section" :aria-label="t('home.myTeam.title')">
          <div class="section-head">
            <h2>{{ t('home.myTeam.title') }} <span v-if="agentsState === 'ready'" class="count">{{ t('home.myTeam.count', { count: agents.length }) }}</span></h2>
            <button type="button" class="more-link" @click="go('employees')">{{ t('home.myTeam.manage') }}</button>
          </div>
          <p v-if="agentsState === 'error'" class="state-line">{{ t('home.myTeam.loadFailed') }} <button type="button" class="link-mint" @click="retryTemplates">{{ t('common.action.retry') }}</button></p>
          <p v-else-if="agentsState === 'ready' && !agents.length" class="state-line">{{ t('home.myTeam.empty') }}</p>
          <div v-else-if="agents.length" class="rail">
            <article v-for="agent in agents" :key="agent.id" class="team-card">
              <D2EmployeeAvatar :name="agent.name" :preset="agent.avatar" :identity-key="agent.id" size="lg" rounded="square" />
              <div class="team-text">
                <strong>{{ agent.name }}</strong>
                <span>{{ agent.enabled ? agent.role : t('home.myTeam.disabled') }}</span>
              </div>
              <button type="button" class="btn-ghost small" :disabled="!agent.enabled" @click="go('chat', undefined, agent.id)">{{ t('home.myTeam.chat') }}</button>
            </article>
          </div>
        </section>

        <!-- ================= hot employees ================= -->
        <section v-if="hotTemplates.length" class="section" :aria-label="t('home.hot.title')">
          <div class="section-head">
            <h2>{{ t('home.hot.title') }}</h2>
            <button type="button" class="more-link" @click="scrollToSection('home-templates')">{{ t('home.hot.viewAll') }}</button>
          </div>
          <div class="rail-wrap">
            <button type="button" class="rail-arrow left" :aria-label="t('home.hot.prev')" @click="scrollRail('home-hot-rail', -1)">‹</button>
            <div id="home-hot-rail" class="rail">
              <article v-for="item in hotTemplates" :key="item.id" class="portrait" @click="onCardClick($event, item)">
                <div class="portrait-image">
                  <D2EmployeeAvatar :name="item.name" :preset="item.avatar" :identity-key="item.id" size="xl" rounded="square" class="portrait-avatar" />
                  <span v-if="industryLabel(item)" class="portrait-chip">{{ industryLabel(item) }}</span>
                  <div class="portrait-overlay">
                    <button type="button" class="btn-mint" @click="hire(item)">{{ guest ? t('home.market.hireGuest') : t('home.market.hire') }}</button>
                  </div>
                </div>
                <strong>{{ item.name }}</strong>
                <span>{{ item.role }}</span>
              </article>
            </div>
            <button type="button" class="rail-arrow right" :aria-label="t('home.hot.next')" @click="scrollRail('home-hot-rail', 1)">›</button>
          </div>
        </section>

        <!-- ================= self-host banner ================= -->
        <section id="home-selfhost" class="section">
          <div class="promo">
            <code class="promo-term"><span>$</span> git clone …/kikoteam.git<br /><span>$</span> ./start.sh</code>
            <div class="promo-text">
              <strong>{{ t('home.selfhost.title') }} · <em>{{ t('home.selfhost.highlight') }}</em></strong>
              <span>{{ t('home.selfhost.desc') }}</span>
            </div>
            <button type="button" class="btn-mint square" @click="copyCommand">{{ t('home.selfhost.copy') }}</button>
          </div>
        </section>

        <!-- ================= marketplace ================= -->
        <section id="home-templates" class="section">
          <div class="section-head">
            <div>
              <h2>{{ t('home.market.title') }}</h2>
              <p class="section-sub">{{ t('home.market.sub') }}</p>
            </div>
            <button v-if="!guest" type="button" class="btn-ghost" @click="go('templates')">{{ t('home.market.manage') }}</button>
          </div>
          <div class="filter-bar">
            <div class="pill-row">
              <div v-if="!guest" class="pill-group" role="tablist" :aria-label="t('home.market.scopeAria')">
                <button type="button" role="tab" class="pill" :aria-selected="scope === 'official'" @click="scope = 'official'">{{ t('home.market.scopeOfficial') }}</button>
                <button type="button" role="tab" class="pill" :aria-selected="scope === 'workspace'" @click="scope = 'workspace'">{{ t('home.market.scopeWorkspace') }}</button>
              </div>
              <div class="pill-group" role="group" :aria-label="t('home.market.industryAria')">
                <button type="button" class="pill subtle" :aria-pressed="!industry" @click="industry = ''">{{ t('home.market.all') }}</button>
                <button v-for="tab in industryTabs" :key="tab.key" type="button" class="pill subtle" :aria-pressed="industry === tab.key" @click="industry = tab.key">{{ tab.label }}</button>
              </div>
            </div>
            <input v-model="search" class="search" type="search" :placeholder="t('home.market.searchPlaceholder')" :aria-label="t('home.market.searchPlaceholder')" />
          </div>

          <p v-if="scopeState === 'loading' || scopeState === 'idle'" class="state-line">{{ t('home.market.loading') }}</p>
          <p v-else-if="scopeState === 'error'" class="state-line">{{ t('home.market.loadFailed') }} <button type="button" class="link-mint" @click="retryTemplates">{{ t('common.action.retry') }}</button></p>
          <div v-else-if="!visibleTemplates.length" class="state-line">
            {{ scope === 'workspace' && !scopeTemplates.length ? t('home.market.emptyWorkspace') : t('home.market.empty') }}
            <button v-if="search || industry" type="button" class="link-mint" @click="search = ''; industry = ''">{{ t('home.market.clear') }}</button>
          </div>
          <div v-else class="grid">
            <article v-for="item in visibleTemplates" :key="item.id" class="dl-card" @click="onCardClick($event, item)">
              <div class="dl-stage">
                <div class="dl-stage-bar">
                  <span v-if="industryLabel(item)" class="dl-stage-ind">{{ industryLabel(item) }}</span>
                  <span v-for="tag in item.tags.slice(0, 2)" :key="tag" class="dl-stage-tag">{{ tag }}</span>
                </div>
                <div class="dl-doc">
                  <div class="dl-doc-head"><span>{{ t('home.market.deliverables') }}</span><span class="mint">{{ t('home.market.sample') }}</span></div>
                  <strong>{{ item.deliverables || item.role }}</strong>
                  <p v-if="firstOutput(item)">{{ firstOutput(item) }}</p>
                </div>
              </div>
              <div class="dl-meta">
                <D2EmployeeAvatar :name="item.name" :preset="item.avatar" :identity-key="item.id" size="md" />
                <div class="dl-text">
                  <h3>{{ item.name }}</h3>
                  <p>{{ item.role }}</p>
                </div>
                <button type="button" class="btn-ghost small" @click="hire(item)">{{ guest ? t('home.market.hireGuest') : t('home.market.hire') }}</button>
              </div>
            </article>
          </div>
          <p v-if="!guest && scope === 'official' && officialTotal > official.length" class="state-line">
            <button type="button" class="link-mint" @click="go('templates')">{{ t('home.market.viewAll') }}</button>
          </p>
        </section>

        <!-- ================= gallery ================= -->
        <section v-if="media.gallery.length" id="home-gallery" class="section" :aria-label="t('home.media.galleryAria')">
          <div class="section-head">
            <div>
              <h2>{{ t('home.gallery.title') }}</h2>
              <p class="section-sub">{{ t('home.gallery.sub') }}</p>
            </div>
            <button v-if="contentEditor" type="button" class="more-link" @click="openDrawer(contentEditor)">{{ t('home.gallery.hire') }}</button>
          </div>
          <div class="rail-wrap">
            <button type="button" class="rail-arrow left" :aria-label="t('home.hot.prev')" @click="scrollRail('home-gallery-rail', -1)">‹</button>
            <div id="home-gallery-rail" class="rail">
              <article v-for="item in media.gallery" :key="item.id" class="work" @click="openGalleryItem(item.template)">
                <div class="work-image"><img :src="item.src" :alt="pickText(item.title, locale)" loading="lazy" /><span class="portrait-chip">{{ t('home.gallery.sample') }}</span></div>
                <strong>{{ pickText(item.title, locale) }}</strong>
                <span>{{ pickText(item.caption, locale) }}</span>
              </article>
            </div>
            <button type="button" class="rail-arrow right" :aria-label="t('home.hot.next')" @click="scrollRail('home-gallery-rail', 1)">›</button>
          </div>
        </section>

        <!-- ================= trust / custom ================= -->
        <section v-if="guest" class="section">
          <div class="trust">
            <div class="trust-text">
              <h2>{{ t('home.trust.title') }}</h2>
              <p>{{ t('home.trust.desc') }}</p>
              <div class="channels">
                <span v-for="channel in channels" :key="channel.key" class="channel"><img :src="`/channel-logos/${channel.key}.png`" alt="" />{{ channel.label }}</span>
              </div>
            </div>
            <div class="stats">
              <div><strong class="tabular">{{ counts.skills }}</strong><span>{{ t('home.trust.skills') }}</span></div>
              <div><strong class="tabular">{{ counts.plugins }}</strong><span>{{ t('home.trust.plugins') }}</span></div>
              <div><strong class="mint">{{ t('home.trust.openSource') }}</strong><span>{{ t('home.trust.openSourceDesc') }}</span></div>
            </div>
          </div>
        </section>
        <section v-else class="section">
          <div class="custom">
            <div>
              <h2>{{ t('home.custom.title') }}</h2>
              <p>{{ t('home.custom.desc') }}</p>
            </div>
            <button type="button" class="btn-mint" @click="customEmployee">{{ t('home.custom.cta') }}</button>
          </div>
        </section>
      </div>
    </main>

    <footer class="home-footer">
      <div class="container footer-inner">
        <span class="footer-brand">
          <img src="/brand/mark.svg" alt="" width="22" height="18" />
          <strong>KIKO</strong>
          <template v-if="siteInfo.company_name || isSafeSiteLink(siteInfo.company_website)">
            <span aria-hidden="true">·</span>
            <a
              v-if="isSafeSiteLink(siteInfo.company_website)"
              :href="siteInfo.company_website"
              target="_blank"
              rel="noopener noreferrer"
              class="footer-company-link"
              data-testid="home-site-company"
            >{{ siteInfo.company_name || siteInfo.company_website }}</a>
            <span v-else data-testid="home-site-company">{{ siteInfo.company_name }}</span>
          </template>
        </span>
        <nav>
          <a :href="docsUrl()">{{ t('home.footer.docs') }}</a>
          <a :href="blogUrl()">{{ t('home.footer.blog') }}</a>
          <a href="https://github.com/unrealm-ai/kikoteam" target="_blank" rel="noopener noreferrer">{{ t('home.footer.github') }}</a>
          <a :href="landingUrl()">{{ t('home.footer.about') }}</a>
          <button
            v-if="hasSiteContactInfo"
            type="button"
            class="footer-community-btn"
            data-testid="home-site-contact-trigger"
            @click="contactOpen = true"
          >{{ t('home.footer.contact') }}</button>
        </nav>
      </div>
      <div v-if="showFooterMeta" class="container footer-meta" data-testid="home-site-meta">
        <a
          v-for="email in siteInfo.contact_emails"
          :key="email"
          :href="`mailto:${email}`"
          class="footer-meta-link"
        >{{ email }}</a>
        <a
          v-if="siteInfo.contact_phone"
          :href="`tel:${siteInfo.contact_phone.replace(/\s+/g, '')}`"
          class="footer-meta-link"
        >{{ siteInfo.contact_phone }}</a>
        <a
          v-if="siteInfo.icp_filing"
          :href="ICP_FILING_URL"
          target="_blank"
          rel="noopener noreferrer"
          class="footer-meta-link"
          data-testid="home-site-icp"
        >{{ siteInfo.icp_filing }}</a>
        <a
          v-if="siteInfo.public_security_filing"
          :href="publicSecurityFilingUrl(siteInfo.public_security_filing)"
          target="_blank"
          rel="noopener noreferrer"
          class="footer-meta-link footer-meta-link--mps"
          data-testid="home-site-mps"
        >
          <svg width="13" height="13" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2" stroke-linecap="round" stroke-linejoin="round" aria-hidden="true">
            <path d="M12 22s8-4 8-10V5l-8-3-8 3v7c0 6 8 10 8 10z" />
          </svg>
          <span>{{ siteInfo.public_security_filing }}</span>
        </a>
      </div>
    </footer>

    <button v-if="scrolledPastHero" type="button" class="to-top" :aria-label="t('home.backToTop')" @click="scrollToSection('home-top')">↑</button>

    <HomeTemplateDrawer
      :template="drawerTemplate" :guest="guest" :theme="theme"
      :can-create="!guest && Boolean(drawerTemplate?.template)"
      @close="closeDrawer" @create="hire" @try="tryTemplate"
    />
    <SiteContactModal v-model:show="contactOpen" :theme="theme" />
  </div>
</template>

<style scoped>
.kiko-home {
  min-height: 100vh;
  min-height: 100dvh;
  background: var(--home-bg);
  color: var(--home-text);
  transition: background-color 240ms var(--home-ease), color 240ms var(--home-ease);
  font-family: var(--home-font);
  font-size: 15px;
  line-height: 1.6;
  -webkit-font-smoothing: antialiased;
}
.kiko-home :deep(button:focus-visible), .kiko-home :deep(a:focus-visible), .kiko-home :deep(textarea:focus-visible), .kiko-home :deep(input:focus-visible) { outline: 2px solid var(--home-mint); outline-offset: 2px; }
.kiko-home a { color: inherit; text-decoration: none; }
.tabular { font-variant-numeric: tabular-nums; }
.mint { color: var(--home-accent-text); }
.container { max-width: 1440px; margin: 0 auto; padding: 0 40px; }

/* header */
.home-header { position: sticky; top: 0; z-index: 50; height: 64px; background: var(--home-header-bg); backdrop-filter: blur(16px) saturate(140%); -webkit-backdrop-filter: blur(16px) saturate(140%); border-bottom: 1px solid var(--home-header-line); }
.header-inner { max-width: 1440px; height: 100%; margin: 0 auto; padding: 0 40px; display: flex; align-items: center; justify-content: space-between; gap: 24px; }
.header-left { display: flex; align-items: center; gap: 28px; min-width: 0; }
.brand { display: inline-flex; align-items: center; gap: 10px; font-size: 21px; font-weight: 800; letter-spacing: 0.06em; flex: none; }
.brand img { width: 30px; height: auto; }
.header-nav { display: flex; align-items: center; gap: 24px; font-size: 14px; font-weight: 500; color: var(--home-text-3); white-space: nowrap; }
.header-nav > button:hover, .header-nav > a:hover { color: var(--home-text); }
.header-right { display: flex; align-items: center; gap: 10px; flex: none; }
.lang { color: var(--home-text-2); }
.theme-toggle { display: inline-flex; align-items: center; justify-content: center; width: 36px; height: 36px; border-radius: 999px; color: var(--home-text-2); border: 1px solid var(--home-line-2) !important; transition: color 160ms var(--home-ease), background-color 160ms var(--home-ease), border-color 160ms var(--home-ease); }
.theme-toggle:hover { color: var(--home-text); background: var(--home-hover); border-color: var(--home-line-3) !important; }
.link-plain { padding: 0 10px; height: 36px; font-size: 14px; color: var(--home-text-2); }
.link-plain:hover { color: var(--home-text); }
.chip { display: inline-flex; align-items: center; gap: 6px; height: 36px; padding: 0 14px; border-radius: 999px; background: var(--home-surface-2); border: 1px solid var(--home-line-2); font-size: 13px; font-weight: 600; }
.chip:hover { border-color: var(--home-line-3); }
.chip-amber { background: var(--home-chip-amber-bg); border-color: var(--home-chip-amber-line); color: var(--home-amber-text); }
.pulse { width: 8px; height: 8px; border-radius: 999px; background: var(--home-amber); box-shadow: 0 0 0 0 rgba(255, 176, 32, 0.6); animation: home-pulse 2s var(--home-ease) infinite; }
@keyframes home-pulse { 70% { box-shadow: 0 0 0 8px rgba(255, 176, 32, 0); } 100% { box-shadow: 0 0 0 0 rgba(255, 176, 32, 0); } }
.avatar-btn { width: 36px; height: 36px; border-radius: 999px; background: var(--home-mint); color: var(--home-on-mint); font-weight: 800; font-size: 14px; }
.ws-chip { display: inline-flex; align-items: center; gap: 6px; height: 30px; padding: 0 12px; border-radius: 999px; background: var(--home-surface-2); border: 1px solid var(--home-line-2); color: var(--home-text); font-size: 13px; font-weight: 600; max-width: 220px; overflow: hidden; text-overflow: ellipsis; }
.ws-chip .dot { width: 8px; height: 8px; border-radius: 999px; background: var(--home-mint); flex: none; }
.menu-anchor { position: relative; }
.menu { position: absolute; top: calc(100% + 8px); left: 0; min-width: 200px; padding: 6px; border-radius: 14px; background: var(--home-surface-3); border: 1px solid var(--home-line-2); box-shadow: 0 24px 60px -16px var(--home-shadow); display: flex; flex-direction: column; z-index: 60; }
.menu-right { left: auto; right: 0; }
.menu button { text-align: left; padding: 9px 12px; border-radius: 10px; font-size: 14px; color: var(--home-text-1); }
.menu button:hover { background: var(--home-hover); }
/* Phone-only copy of the header navigation inside the account menu. */
.menu-mobile { display: none; flex-direction: column; }
.menu-label { margin: 0; padding: 8px 12px 4px; font-size: 12px; color: var(--home-muted); }
.menu hr { width: 100%; margin: 6px 0; border: 0; border-top: 1px solid var(--home-divider); }

/* buttons */
.btn-mint { display: inline-flex; align-items: center; justify-content: center; gap: 6px; height: 40px; padding: 0 20px; border-radius: 999px; background: var(--home-mint) !important; color: var(--home-on-mint) !important; font-size: 14px; font-weight: 700; white-space: nowrap; transition: background-color 160ms var(--home-ease), transform 160ms var(--home-ease); }
.header-right .btn-mint { height: 36px; padding: 0 16px; font-size: 13px; }
.btn-mint:hover { background: var(--home-mint-hover) !important; }
.btn-mint:active { transform: scale(0.98); }
.btn-mint.block { width: 100%; }
.btn-mint.square { border-radius: 10px; }
.btn-ghost { display: inline-flex; align-items: center; height: 36px; padding: 0 16px; border-radius: 999px; background: var(--home-surface-2) !important; border: 1px solid var(--home-line-3) !important; font-size: 13px; font-weight: 600; white-space: nowrap; transition: background-color 160ms var(--home-ease), color 160ms var(--home-ease), border-color 160ms var(--home-ease); }
.btn-ghost:hover:not(:disabled) { background: var(--home-mint) !important; border-color: var(--home-mint) !important; color: var(--home-on-mint) !important; }
.btn-ghost:disabled { opacity: 0.45; cursor: not-allowed; }
.btn-ghost.small { height: 32px; padding: 0 14px; }
.link-mint { color: var(--home-accent-text) !important; font-weight: 600; }
.link-muted { color: var(--home-muted) !important; font-size: 13px; }
.link-muted:hover { color: var(--home-text) !important; }
.more-link { font-size: 13px; color: var(--home-muted) !important; border-bottom: 1px solid var(--home-line-3) !important; padding-bottom: 1px !important; }
.more-link:hover { color: var(--home-text) !important; border-color: var(--home-text) !important; }

/* perk */
.perk { position: fixed; top: 74px; right: 24px; z-index: 45; width: 304px; padding: 20px; border-radius: 18px; background: radial-gradient(120% 120% at 100% 0%, var(--home-glow) 0%, var(--home-surface-3) 60%); border: 1px solid var(--home-line-2); box-shadow: 0 30px 70px -20px var(--home-shadow); display: flex; flex-direction: column; gap: 14px; animation: home-fade-in 220ms var(--home-ease); }
@keyframes home-fade-in { from { opacity: 0; transform: translateY(-8px); } to { opacity: 1; transform: none; } }
.perk-close { position: absolute; top: 12px; right: 12px; width: 28px; height: 28px; border-radius: 999px; color: var(--home-muted); font-size: 12px; }
.perk-close:hover { background: var(--home-hover); }
.perk-title { margin: 0; padding-right: 24px; font-size: 17px; font-weight: 700; line-height: 1.45; }
.perk-grid { display: grid; grid-template-columns: repeat(3, 1fr); gap: 8px; text-align: center; }
.perk-grid div { display: flex; flex-direction: column; padding: 10px 4px; border-radius: 12px; background: var(--home-surface-2); }
.perk-grid strong { font-size: 13px; }
.perk-grid span { font-size: 12px; color: var(--home-muted); }

/* hero */
.hero { position: relative; overflow: hidden; }
.hero-content { position: relative; z-index: 6; width: 100%; max-width: 820px; margin: 0 auto; padding: 0 20px; text-align: center; }

/* 3D floating employee hero (/new) */
.hero.is-orbit {
  min-height: clamp(740px, calc(100dvh - 64px), 860px);
  padding: 20px 0 28px;
  display: flex;
  flex-direction: column;
  align-items: center;
  justify-content: center;
}
.hero.is-orbit .hero-content {
  max-width: 656px;
  margin-top: clamp(160px, 21vh, 212px);
  padding: 8px 16px 24px;
}
.hero.is-orbit .wordmark { font-size: clamp(38px, 4vw, 50px); gap: 11px; }
.hero.is-orbit .wordmark img { width: clamp(38px, 3.8vw, 48px); }
.hero.is-orbit h1 { margin-top: 10px; font-size: clamp(19px, 1.85vw, 24px); line-height: 1.28; letter-spacing: -0.02em; }
.hero.is-orbit .composer {
  position: relative;
  margin-top: 30px;
  padding: 13px 16px;
  border-radius: 22px;
  background: var(--home-composer-float-bg);
  border-color: var(--home-composer-float-line);
  backdrop-filter: blur(28px) saturate(165%);
  -webkit-backdrop-filter: blur(28px) saturate(165%);
  box-shadow: var(--home-composer-float-shadow);
  animation: home-composer-float 6.4s ease-in-out infinite;
  transition: transform 280ms var(--home-ease), border-color 200ms var(--home-ease), box-shadow 280ms var(--home-ease);
}
.hero.is-orbit .composer::after {
  content: '';
  position: absolute;
  left: 9%;
  right: 9%;
  bottom: -24px;
  height: 22px;
  border-radius: 50%;
  pointer-events: none;
  background: var(--home-composer-underglow);
  filter: blur(12px);
  opacity: 0.9;
  animation: home-composer-shadow 6.4s ease-in-out infinite;
}
.hero.is-orbit .composer:hover,
.hero.is-orbit .composer:focus-within {
  animation-play-state: paused;
  transform: translateY(-4px);
}
.hero.is-orbit .composer:hover::after,
.hero.is-orbit .composer:focus-within::after {
  animation-play-state: paused;
}
.hero.is-orbit .composer:focus-within {
  border-color: var(--home-mint-line);
  box-shadow: 0 0 0 4px var(--home-mint-soft), var(--home-composer-float-shadow-focus);
}
@keyframes home-composer-float {
  0%, 100% { transform: translateY(0); }
  50% { transform: translateY(-6px); }
}
@keyframes home-composer-shadow {
  0%, 100% { transform: scaleX(1); opacity: 0.92; }
  50% { transform: scaleX(0.92); opacity: 0.56; }
}
.hero.is-orbit .composer textarea { font-size: 14.5px; line-height: 1.5; }
.hero.is-orbit .quick { margin-top: 16px; gap: 7px; }
.hero.is-orbit .chip-glass { padding: 5px 12px !important; font-size: 12px; box-shadow: 0 8px 20px -12px var(--home-shadow); backdrop-filter: blur(12px); -webkit-backdrop-filter: blur(12px); }

/* editorial backdrop hero (/new1) */
.hero.is-backdrop {
  padding: 0; min-height: clamp(580px, 76vh, 720px);
  display: flex; align-items: center; justify-content: center;
}
.hero-backdrop { position: absolute; inset: 0; pointer-events: none; overflow: hidden; }
.hero-backdrop-art {
  position: absolute; inset: -16px 0 0;
  background-image: var(--home-hero-backdrop);
  background-size: cover; background-position: center 42%; background-repeat: no-repeat;
  transition: opacity 280ms var(--home-ease);
}
.hero-backdrop-grid {
  position: absolute; inset: 0;
  background-image:
    linear-gradient(to right, var(--home-hero-grid) 1px, transparent 1px),
    linear-gradient(to bottom, var(--home-hero-grid) 1px, transparent 1px);
  background-size: 56px 56px;
  -webkit-mask-image: radial-gradient(56% 52% at 50% 44%, #000 0%, rgba(0, 0, 0, 0.35) 55%, transparent 88%);
  mask-image: radial-gradient(56% 52% at 50% 44%, #000 0%, rgba(0, 0, 0, 0.35) 55%, transparent 88%);
}
.hero-backdrop-fade {
  position: absolute; inset: 0;
  background:
    radial-gradient(52% 46% at 50% 48%, rgb(var(--home-bg-rgb) / 0.56) 0%, rgb(var(--home-bg-rgb) / 0.14) 60%, rgb(var(--home-bg-rgb) / 0) 100%),
    linear-gradient(180deg, rgb(var(--home-bg-rgb) / 0.32) 0%, rgb(var(--home-bg-rgb) / 0) 18%, rgb(var(--home-bg-rgb) / 0) 68%, rgb(var(--home-bg-rgb) / 0.72) 86%, var(--home-bg) 100%);
}
.hero.is-backdrop .hero-content {
  width: 100%; max-width: 820px; margin: 0 auto; padding: 60px 20px 68px;
}
.hero.is-backdrop .wordmark { font-size: clamp(46px, 5.8vw, 76px); }
.hero.is-backdrop h1 { margin-top: 18px; font-size: clamp(23px, 2.6vw, 32px); letter-spacing: -0.025em; }
.hero.is-backdrop .composer {
  margin-top: 28px; padding: 16px 18px;
  box-shadow: 0 28px 72px -26px var(--home-shadow), inset 0 1px 0 var(--home-composer-rim);
}
.hero.is-backdrop .quick { margin-top: 16px; }
.wordmark { display: flex; align-items: center; justify-content: center; gap: 16px; font-size: clamp(44px, 6.4vw, 84px); font-weight: 800; letter-spacing: 0.05em; line-height: 1; }
.wordmark img { width: clamp(46px, 6vw, 78px); height: auto; }
.hero h1 { margin: 16px 0 0; font-size: clamp(20px, 2.2vw, 26px); font-weight: 700; letter-spacing: -0.01em; text-wrap: balance; }
.composer { margin-top: 24px; padding: 14px 16px; border-radius: 24px; text-align: left; background: var(--home-glass-bg); border: 1px solid var(--home-glass-line); backdrop-filter: blur(22px) saturate(140%); -webkit-backdrop-filter: blur(22px) saturate(140%); box-shadow: 0 30px 80px -30px var(--home-shadow); transition: border-color 180ms var(--home-ease), box-shadow 180ms var(--home-ease); }
.composer:focus-within { border-color: var(--home-mint-line); box-shadow: 0 0 0 4px var(--home-mint-soft), 0 30px 80px -30px var(--home-shadow); }
.composer textarea { width: 100%; resize: none; border: 0; background: transparent; color: var(--home-text); font: inherit; font-size: 16px; line-height: 1.55; outline: none !important; padding: 4px 6px; }
.composer textarea::placeholder { color: var(--home-faint); }
.composer-foot { display: flex; align-items: center; justify-content: space-between; gap: 12px; margin-top: 8px; }
.composer-hint { font-size: 13px; color: var(--home-faint); padding-left: 6px; }
.quick { margin-top: 14px; display: flex; flex-wrap: wrap; justify-content: center; gap: 8px; }
.chip-glass { padding: 6px 14px !important; border-radius: 999px; font-size: 13px; color: var(--home-text-1); background: var(--home-glass-soft) !important; border: 1px solid var(--home-glass-soft-line) !important; transition: background-color 160ms var(--home-ease), border-color 160ms var(--home-ease); }
.chip-glass:hover { background: var(--home-mint-soft) !important; border-color: var(--home-mint-line) !important; }
.match { margin-top: 20px; padding: 18px 20px; border-radius: 20px; text-align: left; background: var(--home-panel-bg); border: 1px solid var(--home-glass-line); box-shadow: 0 24px 60px -30px var(--home-shadow); backdrop-filter: blur(22px); -webkit-backdrop-filter: blur(22px); }
.match-head { display: flex; justify-content: space-between; align-items: center; gap: 12px; }
.match-note { margin: 6px 0 0; color: var(--home-muted); font-size: 13px; }
.match-list { margin: 12px 0 0; padding: 0; list-style: none; display: flex; flex-direction: column; gap: 10px; }
.match-list li { display: flex; align-items: center; gap: 12px; padding: 10px; border-radius: 14px; background: var(--home-hover); }
.match-text { flex: 1; min-width: 0; display: flex; flex-direction: column; }
.match-text span { color: var(--home-muted); font-size: 13px; overflow: hidden; text-overflow: ellipsis; white-space: nowrap; }
.match-foot { margin-top: 14px; display: flex; justify-content: flex-end; }

/* sections */
.section { padding-bottom: 56px; }
.section-head { display: flex; align-items: flex-end; justify-content: space-between; gap: 16px; margin-bottom: 20px; }
.section-head h2 { margin: 0; font-size: 22px; font-weight: 700; letter-spacing: -0.01em; }
.section-head .count { margin-left: 6px; color: var(--home-accent-text); font-size: 15px; font-weight: 600; }
.section-sub { margin: 4px 0 0; color: var(--home-muted); font-size: 14px; }
.state-line { margin: 12px 0; color: var(--home-muted); font-size: 14px; display: flex; align-items: center; gap: 10px; }

/* rails */
.rail-wrap { position: relative; }
.rail { display: flex; gap: 16px; overflow-x: auto; scroll-snap-type: x mandatory; scroll-behavior: smooth; padding-bottom: 4px; scrollbar-width: none; }
.rail::-webkit-scrollbar { display: none; }
.rail > * { flex: none; scroll-snap-align: start; }
.rail-arrow { position: absolute; top: 38%; z-index: 5; width: 40px; height: 40px; border-radius: 999px; background: var(--home-surface-1) !important; box-shadow: 0 8px 24px -12px var(--home-shadow); border: 1px solid var(--home-line-2) !important; font-size: 20px; line-height: 1; display: none; align-items: center; justify-content: center; }
.rail-arrow:hover { background: var(--home-invert-bg) !important; color: var(--home-invert-text) !important; }
.rail-arrow.left { left: -16px; }
.rail-arrow.right { right: -16px; }
@media (min-width: 768px) { .rail-arrow { display: flex; } }
.team-card { width: 300px; display: flex; align-items: center; gap: 14px; padding: 16px; border-radius: 16px; background: var(--home-surface); border: 1px solid var(--home-line); }
.team-text { flex: 1; min-width: 0; display: flex; flex-direction: column; }
.team-text strong { font-size: 14px; overflow: hidden; text-overflow: ellipsis; white-space: nowrap; }
.team-text span { font-size: 13px; color: var(--home-muted); overflow: hidden; text-overflow: ellipsis; white-space: nowrap; }
.portrait { width: 200px; cursor: pointer; display: flex; flex-direction: column; gap: 2px; }
.portrait-image { position: relative; aspect-ratio: 1 / 1; border-radius: 16px; overflow: hidden; background: var(--home-media-bg); margin-bottom: 8px; }
.portrait-avatar { width: 100% !important; height: 100% !important; border-radius: 0 !important; transition: transform 400ms var(--home-ease); }
.portrait-avatar :deep(img) { width: 100%; height: 100%; object-fit: cover; }
.portrait:hover .portrait-avatar { transform: scale(1.05); }
.portrait-chip { position: absolute; left: 10px; top: 10px; padding: 3px 9px; border-radius: 999px; font-size: 12px; font-weight: 600; background: rgba(10, 10, 10, 0.72); color: #fff; backdrop-filter: blur(8px); -webkit-backdrop-filter: blur(8px); }
.portrait-overlay { position: absolute; inset: 0; display: flex; align-items: flex-end; justify-content: center; padding: 14px; background: linear-gradient(180deg, rgba(0, 0, 0, 0) 45%, rgba(0, 0, 0, 0.72) 100%); opacity: 0; transition: opacity 220ms var(--home-ease); }
.portrait:hover .portrait-overlay, .portrait:focus-within .portrait-overlay { opacity: 1; }
.portrait strong, .work strong { font-size: 15px; font-weight: 600; overflow: hidden; text-overflow: ellipsis; white-space: nowrap; }
.portrait > span, .work > span { font-size: 13px; color: var(--home-muted); overflow: hidden; text-overflow: ellipsis; white-space: nowrap; }
.work { width: 188px; cursor: pointer; display: flex; flex-direction: column; gap: 2px; }
.work-image { position: relative; aspect-ratio: 3 / 4; border-radius: 16px; overflow: hidden; background: var(--home-media-bg); margin-bottom: 8px; }
.work-image img { width: 100%; height: 100%; object-fit: cover; display: block; transition: transform 500ms var(--home-ease); }
.work:hover .work-image img { transform: scale(1.05); }

/* promo */
.promo { display: flex; align-items: center; gap: 28px; padding: 22px 24px; border-radius: 20px; background: var(--home-promo); }
.promo-term { flex: none; padding: 12px 16px; border-radius: 12px; background: var(--home-term-bg); border: 1px solid rgba(255, 255, 255, 0.1); font-family: ui-monospace, 'SF Mono', Menlo, Consolas, monospace; font-size: 13px; line-height: 1.7; color: #cfe3da; }
.promo-term span { color: var(--home-mint); }
.promo-text { flex: 1; min-width: 0; display: flex; flex-direction: column; gap: 4px; }
.promo-text strong { font-size: 21px; font-weight: 700; }
.promo-text em { font-style: normal; color: var(--home-accent-text); }
.promo-text span { font-size: 14px; color: var(--home-text-2); }

/* marketplace */
.filter-bar { position: sticky; top: 64px; z-index: 30; display: flex; align-items: center; justify-content: space-between; gap: 12px; margin: 0 -40px 20px; padding: 12px 40px; background: rgb(var(--home-bg-rgb) / 0.95); backdrop-filter: blur(12px); -webkit-backdrop-filter: blur(12px); }
.pill-row { display: flex; align-items: center; gap: 16px; overflow-x: auto; scrollbar-width: none; min-width: 0; }
.pill-row::-webkit-scrollbar { display: none; }
.pill-group { display: flex; gap: 8px; flex: none; }
.pill { padding: 7px 16px !important; border-radius: 999px; font-size: 14px; font-weight: 500; white-space: nowrap; background: var(--home-surface-2) !important; color: var(--home-text-3); border: 1px solid var(--home-line) !important; transition: background-color 160ms var(--home-ease), color 160ms var(--home-ease); }
.pill:hover { color: var(--home-text); }
.pill[aria-selected="true"] { background: var(--home-invert-bg) !important; color: var(--home-invert-text); border-color: var(--home-invert-bg) !important; font-weight: 700; }
.pill.subtle[aria-pressed="true"] { background: var(--home-mint-soft) !important; border-color: var(--home-mint-line) !important; color: var(--home-text); font-weight: 600; }
.search { flex: none; width: 240px; height: 36px; padding: 0 14px; border-radius: 999px; background: var(--home-surface-2); border: 1px solid var(--home-line-2); color: var(--home-text); font: inherit; font-size: 13px; outline: none; }
.search:focus { border-color: var(--home-mint); }
.grid { display: grid; grid-template-columns: repeat(3, minmax(0, 1fr)); gap: 36px 24px; }
.dl-card { cursor: pointer; min-width: 0; }
.dl-stage {
  aspect-ratio: 16 / 10; border-radius: 18px; border: 1px solid var(--home-line);
  background:
    radial-gradient(95% 85% at 100% 0%, var(--home-glow) 0%, transparent 58%),
    radial-gradient(var(--home-stage-dot) 1px, transparent 1px) 0 0 / 16px 16px,
    var(--home-stage-bg);
  display: flex; flex-direction: column; justify-content: space-between; gap: 12px; padding: 14px 16px 16px;
  transition: border-color 220ms var(--home-ease), transform 220ms var(--home-ease);
}
.dl-card:hover .dl-stage { border-color: var(--home-mint-line); transform: translateY(-3px); }
.dl-stage-bar { display: flex; align-items: center; gap: 6px; overflow: hidden; flex: none; }
.dl-stage-ind { padding: 2px 9px; border-radius: 999px; font-size: 11px; font-weight: 700; background: var(--home-mint-soft); color: var(--home-accent-text); white-space: nowrap; }
.dl-stage-tag { padding: 2px 8px; border-radius: 999px; font-size: 11px; font-weight: 500; background: var(--home-surface); border: 1px solid var(--home-line); color: var(--home-muted); white-space: nowrap; }
.dl-doc { flex: 1; width: 100%; padding: 13px 15px; border-radius: 13px; background: var(--home-surface); border: 1px solid var(--home-line-2); box-shadow: 0 10px 26px -18px var(--home-shadow); display: flex; flex-direction: column; gap: 6px; font-size: 12px; overflow: hidden; }
.dl-doc-head { display: flex; justify-content: space-between; color: var(--home-muted); }
.dl-doc strong { font-size: 14px; line-height: 1.45; display: -webkit-box; -webkit-line-clamp: 2; -webkit-box-orient: vertical; overflow: hidden; }
.dl-doc p { margin: 0; color: var(--home-text-2); line-height: 1.55; display: -webkit-box; -webkit-line-clamp: 3; -webkit-box-orient: vertical; overflow: hidden; white-space: pre-line; }
.dl-meta { margin-top: 14px; display: flex; align-items: center; gap: 12px; }
.dl-text { flex: 1; min-width: 0; }
.dl-text h3 { margin: 0; font-size: 16px; font-weight: 700; overflow: hidden; text-overflow: ellipsis; white-space: nowrap; }
.dl-text p { margin: 0; color: var(--home-muted); font-size: 13px; overflow: hidden; text-overflow: ellipsis; white-space: nowrap; }

/* trust & custom */
.trust { display: grid; grid-template-columns: minmax(0, 7fr) minmax(0, 5fr); gap: 32px; align-items: center; padding: 40px; border-radius: 24px; background: var(--home-surface); border: 1px solid var(--home-line); }
.trust-text h2, .custom h2 { margin: 0; font-size: clamp(22px, 2.4vw, 30px); font-weight: 700; letter-spacing: -0.02em; line-height: 1.25; }
.trust-text p, .custom p { margin: 12px 0 0; max-width: 56ch; color: var(--home-muted); font-size: 15px; }
.channels { margin-top: 24px; display: flex; flex-wrap: wrap; gap: 12px; }
.channel { display: inline-flex; align-items: center; gap: 8px; height: 44px; padding: 0 16px 0 8px; border-radius: 999px; background: var(--home-surface-2); border: 1px solid var(--home-line-2); font-size: 14px; font-weight: 600; }
.channel img { width: 28px; height: 28px; padding: 2px; border-radius: 999px; background: #fff; }
.stats { display: grid; grid-template-columns: repeat(3, 1fr); gap: 12px; }
.stats div { display: flex; flex-direction: column; padding: 16px; border-radius: 16px; background: var(--home-surface-2); border: 1px solid var(--home-line); }
.stats strong { font-size: clamp(20px, 1.8vw, 26px); font-weight: 800; white-space: nowrap; }
.stats span { font-size: 13px; color: var(--home-muted); }
.custom { display: flex; align-items: center; justify-content: space-between; gap: 24px; padding: 36px; border-radius: 24px; border: 1px solid var(--home-line); background: radial-gradient(90% 140% at 0% 0%, var(--home-glow) 0%, var(--home-surface) 55%); }

/* footer */
.home-footer { border-top: 1px solid var(--home-divider); }
.footer-inner { padding-top: 26px; padding-bottom: 22px; display: flex; flex-wrap: wrap; align-items: center; justify-content: space-between; gap: 16px; font-size: 13px; color: var(--home-faint); }
.footer-brand { display: inline-flex; align-items: center; gap: 8px; flex-wrap: wrap; }
.footer-brand strong { color: var(--home-text); letter-spacing: 0.06em; }
.footer-company-link:hover { color: var(--home-text); }
.footer-inner nav { display: flex; flex-wrap: wrap; align-items: center; gap: 20px; }
.footer-inner nav a:hover,
.footer-community-btn:hover,
.footer-meta-link:hover { color: var(--home-text); }
.footer-community-btn { appearance: none; border: 0; background: transparent; padding: 0; font: inherit; color: inherit; cursor: pointer; }
.footer-meta { padding-top: 0; padding-bottom: 24px; display: flex; flex-wrap: wrap; align-items: center; gap: 8px 18px; font-size: 12px; color: var(--home-faint); }
.footer-meta-link { display: inline-flex; align-items: center; gap: 5px; }
.to-top { position: fixed; right: 20px; bottom: 20px; z-index: 40; width: 48px; height: 48px; border-radius: 999px; background: var(--home-surface-1) !important; border: 1px solid var(--home-line-2) !important; box-shadow: 0 10px 30px -12px var(--home-shadow); font-size: 18px; }
.to-top:hover { background: var(--home-surface-2) !important; }

@media (max-width: 1119px) {
  .hero.is-orbit { min-height: 0; padding: 48px 0 36px; }
  .hero.is-orbit .hero-content { max-width: 680px; margin-top: 0; padding: 0 20px; }
  .hero.is-orbit .composer, .hero.is-orbit .composer::after { animation: none; }
}
@media (max-width: 1100px) {
  .header-nav > button:nth-child(n + 4), .header-nav > a { display: none; }
  .grid { grid-template-columns: repeat(2, minmax(0, 1fr)); }
  .trust { grid-template-columns: 1fr; }
}
@media (max-width: 767px) {
  .container, .header-inner { padding: 0 16px; }
  .header-nav, .chip:not(.chip-amber) { display: none; }
  .menu-mobile { display: flex; }
  .header-inner { gap: 12px; }
  .header-left { gap: 12px; }
  .header-right { gap: 8px; }
  .header-right .btn-mint { padding: 0 12px; }
  .hero.is-orbit { padding: 36px 0 28px; }
  .hero.is-orbit .hero-content { padding: 0 16px; }
  .hero.is-backdrop { min-height: 0; }
  .hero.is-backdrop .hero-content { margin-top: 0; padding: 48px 16px 44px; }
  .hero.is-backdrop .hero-backdrop-art { background-position: center 20%; }
  .hero.is-backdrop .hero-backdrop-fade {
    background:
      radial-gradient(88% 58% at 50% 46%, rgb(var(--home-bg-rgb) / 0.72) 0%, rgb(var(--home-bg-rgb) / 0.25) 62%, rgb(var(--home-bg-rgb) / 0) 100%),
      linear-gradient(180deg, rgb(var(--home-bg-rgb) / 0.35) 0%, rgb(var(--home-bg-rgb) / 0) 20%, rgb(var(--home-bg-rgb) / 0.82) 82%, var(--home-bg) 100%);
  }
  .composer-hint { display: none; }
  .composer-foot { justify-content: flex-end; }
  .filter-bar { flex-direction: column; align-items: stretch; margin: 0 -16px 16px; padding: 10px 16px; }
  .search { width: 100%; }
  .grid { grid-template-columns: 1fr; }
  .promo, .custom { flex-direction: column; align-items: flex-start; }
  /* The header CTA already invites sign-up; a floating card would cover the first screen on phones. */
  .perk { display: none; }
  .trust, .custom { padding: 24px; }
  .portrait { width: 168px; }
  .work { width: 160px; }
  .match-list li { flex-wrap: wrap; }
}
@media (max-width: 480px) {
  /* Keep the wordmark for screen readers only; phones show the mark so the header actions fit in every language. */
  .brand span { position: absolute; width: 1px; height: 1px; overflow: hidden; clip: rect(0 0 0 0); white-space: nowrap; }
}
@media (prefers-reduced-motion: reduce) {
  .perk, .pulse, .hero.is-orbit .composer, .hero.is-orbit .composer::after { animation: none; }
  .dl-stage, .portrait-avatar, .work-image img, .portrait-overlay { transition: none; }
}
</style>

<style>
/*
 * Homepage colour tokens. The page always sets data-theme (light by default); the base block holds the dark palette
 * and [data-theme='light'] swaps in a warm paper palette.
 * The drawer is teleported to <body>, so it carries the same root class contract (.home-drawer-root + data-theme).
 * KIKO mint (#2BCF99) stays the primary action colour in both themes; text-sized mint uses --home-accent-text for contrast.
 */
.kiko-home,
.home-drawer-root {
  color-scheme: dark;
  --home-font: Inter, -apple-system, BlinkMacSystemFont, 'PingFang SC', 'HarmonyOS Sans SC', 'Hiragino Sans GB', 'Microsoft YaHei', system-ui, sans-serif;
  --home-ease: cubic-bezier(0.22, 1, 0.36, 1);
  --home-bg: #0a0a0a;
  --home-bg-rgb: 10 10 10;
  --home-surface: #111;
  --home-surface-1: #141414;
  --home-surface-2: #1b1b1b;
  --home-surface-3: #171717;
  --home-inset: #0d0d0d;
  --home-media-bg: #151515;
  --home-line: #262626;
  --home-line-2: #2e2e2e;
  --home-line-3: #3a3a3a;
  --home-divider: #222;
  --home-text: #fff;
  --home-text-1: #e5e5e5;
  --home-text-2: #d4d4d4;
  --home-text-3: #bdbdbd;
  --home-muted: #9a9a9a;
  --home-faint: #8a8a8a;
  --home-hover: rgba(255, 255, 255, 0.08);
  --home-header-bg: rgba(10, 10, 10, 0.86);
  --home-header-line: rgba(255, 255, 255, 0.06);
  --home-glass-bg: rgba(38, 38, 38, 0.58);
  --home-glass-line: rgba(255, 255, 255, 0.16);
  --home-glass-soft: rgba(255, 255, 255, 0.06);
  --home-glass-soft-line: rgba(255, 255, 255, 0.12);
  --home-panel-bg: rgba(28, 28, 28, 0.86);
  --home-shadow: rgba(0, 0, 0, 0.85);
  --home-invert-bg: #fff;
  --home-invert-text: #0a0a0a;
  --home-mint: #2bcf99;
  --home-mint-hover: #4fe0b0;
  --home-on-mint: #06120e;
  --home-mint-soft: rgba(43, 207, 153, 0.14);
  --home-mint-line: rgba(43, 207, 153, 0.55);
  --home-accent-text: #2bcf99;
  --home-amber: #ffb020;
  --home-amber-bg: #1f1808;
  --home-amber-line: #6b4a0e;
  --home-amber-text: #ffc657;
  --home-amber-body: #eadbc4;
  --home-amber-meta: #c9a56a;
  --home-amber-outline-text: #f5d6a8;
  --home-chip-amber-bg: #2a1e08;
  --home-chip-amber-line: #5c4210;
  --home-danger: #ff6b6b;
  --home-danger-bg: #2a1414;
  --home-danger-line: #5a2424;
  --home-danger-text: #fdeaea;
  --home-danger-grid: #4a2222;
  --home-danger-label: #b96868;
  --home-done-bg: #0c1a14;
  --home-orbit-halo: radial-gradient(48% 42% at 50% 56%, rgba(43, 207, 153, 0.12) 0%, rgba(43, 207, 153, 0.025) 48%, transparent 74%);
  --home-orbit-shadow: 0 2px 6px rgba(0, 0, 0, 0.45), 0 12px 28px -8px rgba(0, 0, 0, 0.72);
  --home-orbit-shadow-near: 0 6px 14px rgba(0, 0, 0, 0.56), 0 22px 44px -12px rgba(0, 0, 0, 0.86);
  --home-orbit-shadow-hover: 0 6px 14px rgba(0, 0, 0, 0.55), 0 18px 36px -10px rgba(43, 207, 153, 0.28);
  --home-orbit-frame-line: rgba(255, 255, 255, 0.14);
  --home-orbit-cta-bg: rgba(43, 207, 153, 0.12);
  --home-orbit-cta-text: #2bcf99;
  --home-orbit-cta-line: rgba(43, 207, 153, 0.36);
  --home-composer-float-bg: rgba(26, 28, 30, 0.76);
  --home-composer-float-line: rgba(255, 255, 255, 0.16);
  --home-composer-float-shadow: 0 14px 32px -14px rgba(0, 0, 0, 0.82), 0 36px 84px -24px rgba(0, 0, 0, 0.94), inset 0 1px 0 rgba(255, 255, 255, 0.16);
  --home-composer-float-shadow-focus: 0 18px 40px -14px rgba(0, 0, 0, 0.85), 0 42px 92px -24px rgba(43, 207, 153, 0.26), inset 0 1px 0 rgba(255, 255, 255, 0.2);
  --home-composer-underglow: radial-gradient(ellipse at center, rgba(43, 207, 153, 0.22) 0%, rgba(0, 0, 0, 0.6) 52%, transparent 78%);
  --home-stage-bg: #121415;
  --home-stage-dot: rgba(255, 255, 255, 0.08);
  --home-status-run-bg: rgba(59, 130, 246, 0.16);
  --home-status-run-text: #7cb5ff;
  --home-hero-backdrop: url('/home-media/hero-backdrop-dark.webp');
  --home-hero-grid: rgba(255, 255, 255, 0.045);
  --home-composer-rim: rgba(255, 255, 255, 0.14);
  --home-promo: linear-gradient(100deg, #0e2a1f 0%, #1c1b3a 50%, #3a1630 100%);
  --home-term-bg: rgba(0, 0, 0, 0.4);
  --home-glow: rgba(43, 207, 153, 0.18);
  --home-backdrop: rgba(0, 0, 0, 0.6);
}

.kiko-home[data-theme='light'],
.home-drawer-root[data-theme='light'] {
  color-scheme: light;
  --home-bg: #f6f6f3;
  --home-bg-rgb: 246 246 243;
  --home-surface: #fff;
  --home-surface-1: #fff;
  --home-surface-2: #efefeb;
  --home-surface-3: #fff;
  --home-inset: #f5f5f2;
  --home-media-bg: #e9e9e4;
  --home-line: #e4e4de;
  --home-line-2: #d9d9d2;
  --home-line-3: #c9c9c1;
  --home-divider: #ebebe6;
  --home-text: #0a0a0a;
  --home-text-1: #1c1c1c;
  --home-text-2: #3b3b3b;
  --home-text-3: #4f4f4f;
  --home-muted: #6b6b6b;
  --home-faint: #8a8a8a;
  --home-hover: rgba(10, 10, 10, 0.05);
  --home-header-bg: rgba(246, 246, 243, 0.86);
  --home-header-line: rgba(10, 10, 10, 0.07);
  --home-glass-bg: rgba(255, 255, 255, 0.8);
  --home-glass-line: rgba(10, 10, 10, 0.1);
  --home-glass-soft: rgba(255, 255, 255, 0.72);
  --home-glass-soft-line: rgba(10, 10, 10, 0.1);
  --home-panel-bg: rgba(255, 255, 255, 0.94);
  --home-shadow: rgba(24, 40, 32, 0.18);
  --home-invert-bg: #0a0a0a;
  --home-invert-text: #fff;
  --home-mint-soft: rgba(43, 207, 153, 0.16);
  --home-mint-line: rgba(18, 160, 115, 0.5);
  --home-accent-text: #0b8f66;
  --home-amber-bg: #fff8e8;
  --home-amber-line: #f0cd85;
  --home-amber-text: #9a5800;
  --home-amber-body: #4a3a1c;
  --home-amber-meta: #8a6a2e;
  --home-amber-outline-text: #8a5200;
  --home-chip-amber-bg: #fff3d6;
  --home-chip-amber-line: #f0cd85;
  --home-danger: #e5484d;
  --home-danger-bg: #fff1f1;
  --home-danger-line: #f4c4c4;
  --home-danger-text: #7a1f1f;
  --home-danger-grid: #f1c9c9;
  --home-danger-label: #c25555;
  --home-done-bg: #eefaf5;
  --home-orbit-halo: radial-gradient(50% 44% at 50% 56%, rgba(43, 207, 153, 0.11) 0%, rgba(43, 207, 153, 0.02) 50%, transparent 74%);
  --home-orbit-shadow: 0 1px 2px rgba(38, 37, 35, 0.08), 0 8px 22px -6px rgba(38, 37, 35, 0.14);
  --home-orbit-shadow-near: 0 4px 10px rgba(38, 37, 35, 0.1), 0 20px 42px -12px rgba(24, 40, 32, 0.22);
  --home-orbit-shadow-hover: 0 4px 10px rgba(38, 37, 35, 0.12), 0 16px 32px -8px rgba(18, 160, 115, 0.24);
  --home-orbit-frame-line: rgba(38, 37, 35, 0.08);
  --home-orbit-cta-bg: #ffffff;
  --home-orbit-cta-text: #087a56;
  --home-orbit-cta-line: rgba(11, 143, 102, 0.38);
  --home-composer-float-bg: rgba(255, 255, 255, 0.88);
  --home-composer-float-line: rgba(255, 255, 255, 0.92);
  --home-composer-float-shadow: 0 12px 28px -12px rgba(24, 40, 32, 0.16), 0 34px 72px -22px rgba(24, 40, 32, 0.22), 0 0 0 1px rgba(10, 10, 10, 0.06), inset 0 1px 0 rgba(255, 255, 255, 0.96);
  --home-composer-float-shadow-focus: 0 16px 34px -12px rgba(24, 40, 32, 0.18), 0 40px 84px -22px rgba(18, 160, 115, 0.22), inset 0 1px 0 rgba(255, 255, 255, 1);
  --home-composer-underglow: radial-gradient(ellipse at center, rgba(24, 40, 32, 0.16) 0%, rgba(43, 207, 153, 0.14) 42%, transparent 76%);
  --home-stage-bg: #efefe9;
  --home-stage-dot: rgba(10, 10, 10, 0.08);
  --home-status-run-bg: #ebf3ff;
  --home-status-run-text: #1d5fd1;
  --home-hero-backdrop: url('/home-media/hero-backdrop-light.webp');
  --home-hero-grid: rgba(10, 10, 10, 0.04);
  --home-composer-rim: rgba(255, 255, 255, 0.9);
  --home-promo: linear-gradient(100deg, #dbf6ea 0%, #e8e7ff 52%, #fde5f0 100%);
  --home-term-bg: #111815;
  --home-glow: rgba(43, 207, 153, 0.2);
  --home-backdrop: rgba(10, 10, 10, 0.32);
}

/* Zero-specificity button reset for the homepage and its teleported drawer, so every component's own button rules win. */
:where(.kiko-home, .home-drawer-root) button { font: inherit; color: inherit; background: none; border: 0; padding: 0; cursor: pointer; }
</style>
