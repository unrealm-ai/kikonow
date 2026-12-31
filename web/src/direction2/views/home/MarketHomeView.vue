<script setup lang="ts">
import { computed, nextTick, onMounted, onUnmounted, ref, watch } from 'vue';
import { useMessage } from 'naive-ui';
import D2EmployeeAvatar from '../../components/D2EmployeeAvatar.vue';
import HomeTopBar from './HomeTopBar.vue';
import HomeFooter from './HomeFooter.vue';
import HomeEmployeeOrbit, { type HeroOrbitEmployee } from './HomeEmployeeOrbit.vue';
import HomeFaq from './HomeFaq.vue';
import HomeWorkSamples from './HomeWorkSamples.vue';
import HomeConnections from './HomeConnections.vue';
import HomeMissionTheater from './HomeMissionTheater.vue';
import HomeTemplateDrawer from './HomeTemplateDrawer.vue';
import { useI18n } from '../../i18n';
import { getIndustryDef } from '../../constants/market-taxonomy';
import { templatesApi, type AgentTemplate } from '../../api/templates';
import { agentsApi, type Agent } from '../../api/agents';
import type { AssistantCard } from '../../api/assistant';
import { resolveDistinctTemplateAvatars, type UserProfile, type WorkspaceInfo } from '../../types';
import {
  SELF_HOST_COMMAND, fromAgentTemplate, loadHomeMedia, matchTemplates, officialCatalogCounts,
  pickText, readHomeTheme, saveHomeTheme, takeHomeIntent,
  type HomeHeroVariant, type HomeIntent, type HomeMedia, type HomeTemplate, type HomeTemplateLaunch, type HomeTheme, type ScenarioKey,
} from '../../api/home';

const props = defineProps<{
  guest: boolean;
  authOpen?: boolean | undefined;
  heroVariant?: HomeHeroVariant | undefined;
  initialSection?: string | undefined;
  user?: UserProfile | null | undefined;
  workspaces?: WorkspaceInfo[] | undefined;
  currentWorkspace?: WorkspaceInfo | null | undefined;
  assistantAgentId?: string | undefined;
  assistantCards?: AssistantCard[] | undefined;
  platformAdmin?: boolean | undefined;
  pendingApprovals?: number | undefined;
}>();
const emit = defineEmits<{
  requestAuth: [intent: HomeIntent | null, tab: 'login' | 'register'];
  themeChange: [theme: HomeTheme];
  navigate: [view: string, param?: string, targetId?: string];
  openPlaza: [];
  openTemplate: [launch: HomeTemplateLaunch];
  openAssistant: [draft?: string];
  assistantDemo: [scenario: ScenarioKey];
  switchWorkspace: [id: string];
  openAccountSecurity: [];
  logout: [];
}>();

const { t, locale, docsUrl } = useI18n();
const landing = computed(() => props.guest && !props.heroVariant);
const message = useMessage();
const root = ref<HTMLElement>();

// ---------- colour theme ----------
const theme = ref<HomeTheme>(readHomeTheme());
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
const official = ref<AgentTemplate[]>([]);
const officialTotal = ref(0);
const workspace = ref<AgentTemplate[]>([]);
const loadState = ref<Record<Scope, 'idle' | 'loading' | 'ready' | 'error'>>({ official: 'idle', workspace: 'idle' });
const agents = ref<Agent[]>([]);
const agentsState = ref<'idle' | 'loading' | 'ready' | 'error'>('idle');
let dataAbort: AbortController | undefined;

const spreadTemplates = computed(() => {
  const rawOfficial = official.value.map(item => fromAgentTemplate(item, locale.value));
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
const hotTemplates = computed(() => officialTemplates.value.slice(0, 12));
const counts = officialCatalogCounts();
const industryLabel = (item: HomeTemplate) => {
  const def = getIndustryDef(item.industry, item.category);
  return def ? t(def.labelKey) : '';
};

async function loadGuestData() {
  dataAbort?.abort();
  const controller = dataAbort = new AbortController();
  const { signal } = controller;
  official.value = []; officialTotal.value = 0; workspace.value = []; agents.value = [];
  loadState.value = { official: 'loading', workspace: 'idle' };
  agentsState.value = 'idle';
  const query = new URLSearchParams({ page: '1', page_size: '50', sort_by: 'recommended' });
  try {
    const page = await templatesApi.listPublicOfficial(query, signal);
    if (!signal.aborted) {
      const items = Array.isArray(page?.items) ? page.items : [];
      official.value = items;
      officialTotal.value = typeof page?.total === 'number' ? page.total : items.length;
      loadState.value.official = 'ready';
    }
  } catch {
    if (!signal.aborted) loadState.value.official = 'error';
  }
}

async function loadSignedInData(workspaceId: string) {
  dataAbort?.abort();
  const controller = dataAbort = new AbortController();
  const { signal } = controller;
  official.value = []; officialTotal.value = 0; workspace.value = []; agents.value = [];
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
function retryTemplates() {
  if (props.guest) { void loadGuestData(); return; }
  if (props.currentWorkspace) void loadSignedInData(props.currentWorkspace.id);
}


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
function toAssistant(text = prompt.value.trim()) {
  if (props.guest) { emit('requestAuth', { kind: 'task', prompt: text }, 'register'); return; }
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
    const intent: HomeIntent | null = item.id || item.key
      ? {
          kind: 'hire',
          ...(item.id ? { templateId: item.id } : {}),
          ...(item.key ? { templateKey: item.key } : {}),
        }
      : null;
    emit('requestAuth', intent, 'register');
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
    emit('requestAuth', item.key ? { kind: 'task', prompt: value, templateKey: item.key } : { kind: 'task', prompt: value }, 'register');
    return;
  }
  if (!assistantReady.value) { message.warning(t('home.match.assistantUnavailable')); return; }
  closeDrawer();
  emit('openAssistant', value);
}
function templateByKey(key: string) { return officialTemplates.value.find(item => item.key === key); }
const contentEditor = computed(() => templateByKey('content-editor'));
const galleryDialog = ref<HTMLDialogElement>();
const selectedWork = ref<HomeMedia['gallery'][number]>();
const workTemplate = computed(() => selectedWork.value && templateByKey(selectedWork.value.template));
function openGalleryItem(item: HomeMedia['gallery'][number]) {
  if (!landing.value) {
    const template = templateByKey(item.template);
    if (template) openDrawer(template);
    return;
  }
  selectedWork.value = item;
  galleryDialog.value?.showModal();
}
function previewWorkTemplate() {
  galleryDialog.value?.close();
  if (workTemplate.value) openDrawer(workTemplate.value);
}

// ---------- sections & media actions ----------
function scrollToSection(id: string) {
  root.value?.querySelector<HTMLElement>(`#${id}`)?.scrollIntoView({ behavior: 'smooth', block: 'start' });
}
function focusScenario(key: ScenarioKey) {
  theater.value?.focusScenario(key);
  scrollToSection('home-theater');
}

let lastRoleSuggestion = '';
let rolePreview: ReturnType<typeof message.info> | undefined;
function closeRolePreview() {
  rolePreview?.destroy();
  rolePreview = undefined;
}
watch([prompt, () => props.authOpen], closeRolePreview);
function onOrbitPreview(employee: HeroOrbitEmployee) {
  closeRolePreview();
  if (employee.template) { openDrawer(employee.template); return; }
  if (employee.scenario) { focusScenario(employee.scenario); return; }
  if (employee.hirePrompt) {
    if (prompt.value.trim() && prompt.value !== lastRoleSuggestion) {
      rolePreview = message.info(employee.hirePrompt, { duration: 8000, closable: true });
      return;
    }
    dismissMatch();
    lastRoleSuggestion = employee.hirePrompt;
    prompt.value = employee.hirePrompt;
    composerInput.value?.focus();
  }
}
function onOrbitHire(employee: HeroOrbitEmployee) {
  if (employee.template) { hire(employee.template); return; }
  if (employee.hirePrompt) { toAssistant(employee.hirePrompt); return; }
  emit('openPlaza');
}
function runReal(key: ScenarioKey) {
  if (props.guest) { emit('requestAuth', { kind: 'scenario', scenario: key }, 'register'); return; }
  if (!props.assistantCards?.some(card => card.key === key)) { message.warning(t('home.match.assistantUnavailable')); return; }
  emit('assistantDemo', key);
}
function customEmployee() {
  const text = t('home.custom.prompt');
  if (assistantReady.value) { emit('openAssistant', text); return; }
  if (prompt.value.trim()) { message.warning(t('home.match.assistantUnavailable')); return; }
  dismissMatch();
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
  if (!rail) return;
  const rtl = getComputedStyle(rail).direction === 'rtl';
  rail.scrollBy({ left: (rtl ? -direction : direction) * rail.clientWidth * 0.8, behavior: 'smooth' });
}

function go(view: string, param?: string, targetId?: string) { emit('navigate', view, param, targetId); }
function onHeaderHome(section?: string) { scrollToSection(section || 'home-top'); }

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
    if (loadState.value.official !== 'ready') return;
    pendingIntent.value = undefined;
    const item = officialTemplates.value.find(entry =>
      (intent.templateId && entry.id === intent.templateId)
      || (intent.templateKey && entry.key === intent.templateKey),
    );
    if (item?.template) {
      hire(item);
    } else if (intent.templateId && officialTotal.value > officialTemplates.value.length) {
      closeDrawer();
      emit('openTemplate', { templateId: intent.templateId, official: true, action: 'create' });
    } else {
      message.warning(t('home.intent.templateMissing'));
    }
  } else if (props.assistantCards?.some(card => card.key === intent.scenario)) {
    pendingIntent.value = undefined;
    emit('assistantDemo', intent.scenario);
  }
}
watch(() => [loadState.value.official, props.assistantCards] as const, () => restoreIntent());
watch(allTemplates, list => {
  if (matchOpen.value && prompt.value.trim()) {
    matches.value = matchTemplates(prompt.value.trim(), list);
  }
});
let scenarioFallback: ReturnType<typeof setTimeout> | undefined;

// Declared after every ref it touches: the immediate run happens during setup.
watch(() => [props.guest, props.currentWorkspace?.id] as const, ([guest, id]) => {
  closeDrawer(); dismissMatch();
  if (guest) { void loadGuestData(); return; }
  if (id) void loadSignedInData(id);
}, { immediate: true });
watch(() => props.initialSection, section => {
  if (section) void nextTick(() => scrollToSection(section));
});

onMounted(() => {
  void refreshMedia();
  document.addEventListener('scroll', onAnyScroll, { capture: true, passive: true });
  if (props.initialSection) void nextTick(() => scrollToSection(props.initialSection!));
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
  closeRolePreview();
  mediaAbort?.abort(); dataAbort?.abort();
  document.removeEventListener('scroll', onAnyScroll, { capture: true });
  if (perkTimer) clearTimeout(perkTimer);
  if (scenarioFallback) clearTimeout(scenarioFallback);
});

const headline = computed(() => props.guest || !props.user?.name ? t('home.hero.headlineGuest') : t('home.hero.headlineAuth', { name: props.user.name }));
const channels = computed(() => [
  { key: 'feishu', label: t('home.trust.feishu') },
  { key: 'dingtalk', label: t('home.trust.dingtalk') },
  { key: 'wecom', label: t('home.trust.wecom') },
]);
</script>

<template>
  <div ref="root" class="kiko-home" :class="{ 'is-guest': guest, 'is-landing': landing }" :data-theme="theme">
    <HomeTopBar
      active="home"
      :guest="guest"
      :theme="theme"
      :user="user"
      :workspaces="workspaces"
      :current-workspace="currentWorkspace"
      :assistant-agent-id="assistantAgentId"
      :platform-admin="platformAdmin"
      :pending-approvals="pendingApprovals"
      @toggle-theme="toggleTheme"
      @go-home="onHeaderHome"
      @go-plaza="emit('openPlaza')"
      @request-auth="emit('requestAuth', null, $event)"
      @navigate="(view, param, targetId) => go(view, param, targetId)"
      @open-assistant="emit('openAssistant')"
      @switch-workspace="emit('switchWorkspace', $event)"
      @open-account-security="emit('openAccountSecurity')"
      @logout="emit('logout')"
    />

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
      <section id="home-top" class="hero" :class="landing ? 'landing' : heroVariant === 'backdrop' ? 'is-backdrop' : 'is-orbit'">
        <div v-if="heroVariant === 'backdrop'" class="hero-backdrop" aria-hidden="true">
          <div class="hero-backdrop-art" />
          <div class="hero-backdrop-grid" />
          <div class="hero-backdrop-fade" />
        </div>
        <div class="hero-content">
          <template v-if="landing">
            <h1>{{ t('home.hero.title') }} <em>{{ t('home.hero.accent') }}</em></h1>
            <p class="pitch">{{ t('home.hero.description') }}</p>
            <a class="integrations" :title="t('home.hero.tools')" :href="docsUrl('skills-and-mcp/')">
              <span>{{ t('home.hero.tools') }}</span>
              <strong v-for="channel in channels" :key="channel.key">
                <img :src="`/channel-logos/${channel.key}.png`" width="28" height="28" alt="" />{{ channel.label }}
              </strong>
              <strong><svg viewBox="0 0 24 24" width="26" height="26" fill="currentColor" aria-hidden="true">
                <path d="M12 .7a11.5 11.5 0 0 0-3.64 22.41c.58.1.79-.25.79-.56v-2.17c-3.21.69-3.89-1.37-3.89-1.37-.53-1.34-1.28-1.69-1.28-1.69-1.05-.72.08-.7.08-.7 1.16.08 1.77 1.19 1.77 1.19 1.03 1.77 2.71 1.26 3.37.96.1-.75.4-1.26.73-1.55-2.56-.29-5.25-1.28-5.25-5.7 0-1.26.45-2.29 1.19-3.1-.12-.29-.52-1.46.11-3.05 0 0 .97-.31 3.17 1.18a11 11 0 0 1 5.78 0c2.2-1.49 3.16-1.18 3.16-1.18.64 1.59.24 2.76.12 3.05.74.81 1.18 1.84 1.18 3.1 0 4.43-2.69 5.4-5.26 5.69.42.36.78 1.06.78 2.14v3.19c0 .31.21.67.8.56A11.5 11.5 0 0 0 12 .7Z" />
              </svg>GitHub</strong>
              <strong><svg viewBox="0 0 24 24" width="26" height="26" fill="none" stroke="currentColor" stroke-width="2" stroke-linecap="round" aria-hidden="true"><path d="m2 11 8-8a3 3 0 0 1 4.2 4.2l-6.5 6.5M5.5 14.5l10-10a3 3 0 0 1 4.3 4.3l-8 8a1.6 1.6 0 0 0 0 2.3l3 3M22 12l-6.6 6.6" /></svg>MCP</strong>
            </a>
            <div class="badge-browser">
              <HomeEmployeeOrbit deck :templates="allTemplates" @preview="onOrbitPreview" @hire="onOrbitHire" />
              <button type="button" class="badge-all" :title="t('home.nav.templates')" @click="emit('openPlaza')">
                <span aria-hidden="true" />{{ t('home.hot.viewAll') }}
              </button>
            </div>
          </template>
          <template v-else>
            <div class="wordmark" aria-hidden="true"><img :src="theme === 'dark' ? '/brand/mark-dark.svg' : '/brand/mark.svg'" alt="" /><span>KIKO</span></div>
            <h1>{{ headline }}</h1>
          </template>

          <p v-if="loadState.official === 'error'" class="state-line" role="status">
            {{ t('home.market.loadFailed') }}
            <button type="button" class="link-mint" @click="retryTemplates">{{ t('common.action.retry') }}</button>
          </p>
          <div class="composer">
            <textarea
              ref="composerInput" v-model="prompt" rows="2" :aria-label="t('home.composer.aria')"
              :placeholder="landing ? t('home.hero.placeholder') : t('home.composer.placeholder')" @keydown="onComposerKey"
            />
            <div class="composer-foot">
              <button v-if="landing" type="button" class="play-demo" @click="focusScenario('complaints')">
                <span aria-hidden="true" />{{ t('home.hero.demo') }}
              </button>
              <button type="button" class="btn-mint" @click="runMatch">{{ t('home.composer.submit') }}</button>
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
                <D2EmployeeAvatar still :name="item.name" :preset="item.avatar" :identity-key="item.id" size="md" rounded="square" />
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
          v-if="!landing && heroVariant !== 'backdrop'"
          :templates="allTemplates"
          :paused="matchOpen || authOpen"
          @preview="onOrbitPreview"
          @hire="onOrbitHire"
        />
      </section>

      <div class="container">
        <HomeWorkSamples v-if="landing" :templates="officialTemplates" @preview="openDrawer" />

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
              <D2EmployeeAvatar still :name="agent.name" :preset="agent.avatar" :identity-key="agent.id" size="lg" rounded="square" />
              <div class="team-text">
                <strong>{{ agent.name }}</strong>
                <span>{{ agent.enabled ? agent.role : t('home.myTeam.disabled') }}</span>
              </div>
              <button type="button" class="btn-ghost small" :disabled="!agent.enabled" @click="go('chat', undefined, agent.id)">{{ t('home.myTeam.chat') }}</button>
            </article>
          </div>
        </section>

        <!-- ================= hot employees ================= -->
        <section v-if="!landing && hotTemplates.length" class="section" :aria-label="t('home.hot.title')">
          <div class="section-head">
            <h2>{{ t('home.hot.title') }}</h2>
            <button type="button" class="more-link" @click="emit('openPlaza')">{{ t('home.hot.viewAll') }}</button>
          </div>
          <div class="rail-wrap">
            <button type="button" class="rail-arrow left" :aria-label="t('home.hot.prev')" @click="scrollRail('home-hot-rail', -1)">‹</button>
            <div id="home-hot-rail" class="rail">
              <article v-for="item in hotTemplates" :key="item.id" class="portrait" @click="onCardClick($event, item)">
                <div class="portrait-image">
                  <D2EmployeeAvatar still :name="item.name" :preset="item.avatar" :identity-key="item.id" size="xl" rounded="square" class="portrait-avatar" />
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
        <section v-if="!landing" id="home-selfhost" class="section">
          <div class="promo">
            <code class="promo-term"><span>$</span> git clone …/kikonow.git<br /><span>$</span> ./start.sh</code>
            <div class="promo-text">
              <strong>{{ t('home.selfhost.title') }} · <em>{{ t('home.selfhost.highlight') }}</em></strong>
              <span>{{ t('home.selfhost.desc') }}</span>
            </div>
            <button type="button" class="btn-mint square" @click="copyCommand">{{ t('home.selfhost.copy') }}</button>
          </div>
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
              <button v-for="item in media.gallery" :key="item.id" type="button" class="work" @click="openGalleryItem(item)">
                <span class="work-image"><img :src="item.src" alt="" loading="lazy" /><span v-if="!landing" class="portrait-chip">{{ t('home.gallery.sample') }}</span></span>
                <strong>{{ pickText(item.title, locale) }}</strong>
                <span>{{ pickText(item.caption, locale) }}</span>
              </button>
            </div>
            <button type="button" class="rail-arrow right" :aria-label="t('home.hot.next')" @click="scrollRail('home-gallery-rail', 1)">›</button>
          </div>
          <dialog v-if="landing" ref="galleryDialog" class="work-dialog" aria-labelledby="work-title" @close="selectedWork = undefined" @click.self="galleryDialog?.close()">
            <template v-if="selectedWork">
              <button type="button" class="close-work" :aria-label="t('home.perk.close')" @click="galleryDialog?.close()">×</button>
              <img :src="selectedWork.src" :alt="pickText(selectedWork.title, locale)" />
              <div>
                <strong id="work-title">{{ pickText(selectedWork.title, locale) }}</strong>
                <button v-if="workTemplate" type="button" class="btn-mint" @click="previewWorkTemplate">{{ t('home.landing.details') }}</button>
              </div>
            </template>
          </dialog>
        </section>

        <!-- ================= trust / custom ================= -->
        <HomeConnections v-if="landing" />
        <section v-else-if="guest" class="section">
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
        <HomeFaq v-if="landing" />
        <section v-if="landing" id="home-selfhost" class="section start">
          <h2>{{ t('home.landing.start') }}</h2>
          <div class="start-options">
            <article class="cloud">
              <h3>{{ t('home.landing.cloud') }}</h3>
              <p>{{ t('home.landing.cloudBody') }}</p>
              <button type="button" class="btn-mint" @click="emit('requestAuth', null, 'register')">{{ t('home.nav.signup') }}</button>
            </article>
            <article class="server">
              <h3>{{ t('home.landing.server') }}</h3>
              <p>{{ t('home.landing.serverBody') }}</p>
              <code dir="ltr">{{ SELF_HOST_COMMAND }}</code>
              <div class="server-links">
                <button type="button" class="btn-mint" @click="copyCommand">{{ t('home.selfhost.copy') }}</button>
                <a :href="docsUrl('self-hosted-deployment/')">{{ t('home.landing.guide') }}</a>
                <a href="https://github.com/unrealm-ai/kikonow">GitHub</a>
              </div>
            </article>
          </div>
        </section>
      </div>
    </main>

    <HomeFooter :theme="theme" />

    <button v-if="scrolledPastHero" type="button" class="to-top" :aria-label="t('home.backToTop')" @click="scrollToSection('home-top')">
      <svg width="16" height="16" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2" stroke-linecap="round" stroke-linejoin="round" aria-hidden="true">
        <path d="M12 19V5" />
        <path d="m5 12 7-7 7 7" />
      </svg>
    </button>

    <HomeTemplateDrawer
      :template="drawerTemplate" :guest="guest" :theme="theme"
      :can-create="!guest && Boolean(drawerTemplate?.template)"
      @close="closeDrawer" @create="hire" @try="tryTemplate"
    />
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
.container { max-width: 1440px; margin: 0 auto; padding: 0 56px; }

/* buttons */
.btn-mint { display: inline-flex; align-items: center; justify-content: center; gap: 6px; height: 40px; padding: 0 20px; border-radius: 999px; background: var(--home-mint) !important; color: var(--home-on-mint) !important; font-size: 14px; font-weight: 700; white-space: nowrap; transition: background-color 160ms var(--home-ease), transform 160ms var(--home-ease); }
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
.hero.is-orbit .composer textarea { font-size: 14.5px; line-height: 1.5; min-height: 52px; }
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
.composer-foot { display: flex; align-items: center; justify-content: flex-end; gap: 12px; margin-top: 8px; }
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
.rail-arrow { position: absolute; top: 38%; z-index: 5; width: 38px; height: 38px; border-radius: 999px; background: var(--home-to-top-bg) !important; backdrop-filter: blur(12px); -webkit-backdrop-filter: blur(12px); box-shadow: 0 6px 20px -10px var(--home-shadow); border: 1px solid var(--home-line-2) !important; font-size: 20px; line-height: 1; display: none; align-items: center; justify-content: center; transition: background-color 160ms var(--home-ease), color 160ms var(--home-ease), border-color 160ms var(--home-ease), transform 160ms var(--home-ease); }
.rail-arrow:hover { background: var(--home-invert-bg) !important; color: var(--home-invert-text) !important; border-color: var(--home-invert-bg) !important; transform: scale(1.04); }
.rail-arrow.left { left: -14px; }
.rail-arrow.right { right: -14px; }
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
.work { width: 188px; cursor: pointer; display: flex; flex-direction: column; gap: 2px; text-align: start; }
.work-dialog { width: min(92vw, 540px); padding: 12px; margin: auto; border: none; border-radius: 20px; color: var(--home-text); background: var(--home-surface); }
.work-dialog::backdrop { background: #09100ecc; }
.work-dialog img { width: 100%; display: block; max-height: 70svh; object-fit: contain; border-radius: 12px; }
.work-dialog div { display: flex; align-items: center; justify-content: space-between; gap: 12px; padding: 16px 4px 4px; flex-wrap: wrap; }
.close-work { position: absolute; inset-block-start: 18px; inset-inline-end: 18px; width: 36px; height: 36px; border-radius: 50%; color: white !important; background: #101716ed !important; font-size: 24px; }
.work-image { display: block; position: relative; aspect-ratio: 3 / 4; border-radius: 16px; overflow: hidden; background: var(--home-media-bg); margin-bottom: 8px; }
.work-image img { width: 100%; height: 100%; object-fit: cover; display: block; transition: transform 500ms var(--home-ease); }
.work:hover .work-image img { transform: scale(1.05); }

/* promo */
.promo { display: flex; align-items: center; gap: 28px; padding: 24px 28px; border-radius: 22px; background: var(--home-promo); border: 1px solid var(--home-promo-line); box-shadow: 0 1px 2px rgba(24, 23, 21, 0.03), 0 14px 36px -26px var(--home-shadow); }
.promo-term { flex: none; padding: 12px 16px; border-radius: 12px; background: var(--home-term-bg); border: 1px solid rgba(255, 255, 255, 0.1); font-family: ui-monospace, 'SF Mono', Menlo, Consolas, monospace; font-size: 13px; line-height: 1.7; color: #cfe3da; }
.promo-term span { color: var(--home-mint); }
.promo-text { flex: 1; min-width: 0; display: flex; flex-direction: column; gap: 4px; }
.promo-text strong { font-size: 21px; font-weight: 700; }
.promo-text em { font-style: normal; color: var(--home-accent-text); }
.promo-text span { font-size: 14px; color: var(--home-text-2); }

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

.to-top {
  position: fixed;
  right: 12px;
  bottom: 20px;
  z-index: 40;
  width: 40px;
  height: 40px;
  border-radius: 999px;
  display: inline-flex;
  align-items: center;
  justify-content: center;
  background: var(--home-to-top-bg) !important;
  backdrop-filter: blur(14px) saturate(140%);
  -webkit-backdrop-filter: blur(14px) saturate(140%);
  border: 1px solid var(--home-line-2) !important;
  color: var(--home-text-2);
  box-shadow: 0 8px 24px -12px var(--home-shadow);
  transition: background-color 160ms var(--home-ease), color 160ms var(--home-ease), border-color 160ms var(--home-ease), transform 160ms var(--home-ease);
}
.to-top:hover { background: var(--home-surface) !important; color: var(--home-text); border-color: var(--home-line-3) !important; transform: translateY(-2px); }

@media (max-width: 1279px) {
  .container { padding: 0 32px; }
}

@media (max-width: 1119px) {
  .hero.is-orbit { min-height: 0; padding: 48px 0 36px; }
  .hero.is-orbit .hero-content { max-width: 680px; margin-top: 0; padding: 0 20px; }
  .hero.is-orbit .composer, .hero.is-orbit .composer::after { animation: none; }
}
@media (max-width: 1100px) {
  .trust { grid-template-columns: 1fr; }
}
@media (max-width: 767px) {
  .container { padding: 0 16px; }
  .hero.is-orbit { padding: 36px 0 28px; }
  .hero.is-orbit .hero-content { padding: 0 16px; }
  .hero.is-orbit .composer textarea { min-height: 98px; font-size: 14px; }
  .hero.is-backdrop { min-height: 0; }
  .hero.is-backdrop .hero-content { margin-top: 0; padding: 48px 16px 44px; }
  .hero.is-backdrop .hero-backdrop-art { background-position: center 20%; }
  .hero.is-backdrop .hero-backdrop-fade {
    background:
      radial-gradient(88% 58% at 50% 46%, rgb(var(--home-bg-rgb) / 0.72) 0%, rgb(var(--home-bg-rgb) / 0.25) 62%, rgb(var(--home-bg-rgb) / 0) 100%),
      linear-gradient(180deg, rgb(var(--home-bg-rgb) / 0.35) 0%, rgb(var(--home-bg-rgb) / 0) 20%, rgb(var(--home-bg-rgb) / 0.82) 82%, var(--home-bg) 100%);
  }
  .promo, .custom { flex-direction: column; align-items: flex-start; }
  /* The header CTA already invites sign-up; a floating card would cover the first screen on phones. */
  .perk { display: none; }
  .trust, .custom { padding: 24px; }
  .portrait { width: 168px; }
  .work { width: 160px; }
  .match-list li { flex-wrap: wrap; }
}
@media (prefers-reduced-motion: reduce) {
  .perk, .hero.is-orbit .composer, .hero.is-orbit .composer::after { animation: none; }
  .portrait-avatar, .work-image img, .portrait-overlay { transition: none; }
}
</style>

<style src="./home-theme.css"></style>
<style scoped src="./guest-home.css"></style>
