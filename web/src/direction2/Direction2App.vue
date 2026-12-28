<script setup lang="ts">
import { ref, computed, onMounted, onUnmounted, watch, provide, nextTick } from 'vue';
import {
  NConfigProvider, NMessageProvider, NDialogProvider, NButton,
  NInput, NPopover, NAlert, NModal, NSkeleton, NTooltip,
  darkTheme,
  type InputInst
} from 'naive-ui';
import HomeDashboard from './views/HomeDashboard.vue';
import ConversationsView from './views/ConversationsView.vue';
import PlatformConversationsView from './views/PlatformConversationsView.vue';
import WorkforceView from './views/WorkforceView.vue';
import { assistantApi, type AssistantEntry, type AssistantCard, type MarketOnboardingCollapseResult } from './api/assistant';
import AgentMarketView from './views/AgentMarketView.vue';
import MarketHomeView from './views/home/MarketHomeView.vue';
import EmployeePlazaView from './views/home/EmployeePlazaView.vue';
import HomeAuthModal from './views/home/HomeAuthModal.vue';
import { clearHomeIntent, readHomeTheme, saveHomeIntent, saveHomeTheme, stageChatDraft, type HomeIntent, type HomeTemplateLaunch, type HomeTheme, type ScenarioKey } from './api/home';
import MyCreditsView from './views/MyCreditsView.vue';

import { humanRequestsApi } from './api/human-requests';
import TasksAndCollaborationView from './views/TasksAndCollaborationView.vue';
import TaskDetailPanel from './components/TaskDetailPanel.vue';
import ResourcesView from './views/ResourcesView.vue';
import PlatformProjectsView from './views/PlatformProjectsView.vue';
import PlatformChannelsView from './views/PlatformChannelsView.vue';
import WorkspaceMcpDrawer from './components/WorkspaceMcpDrawer.vue';
import SettingsView from './views/SettingsView.vue';
import PlatformAdminView from './views/PlatformAdminView.vue';
import AuthView from './views/AuthView.vue';
import InvitationView from './views/InvitationView.vue';
import ReferralInvite from './views/ReferralInvite.vue';
import { referralCodeFromPath } from './api/referrals';
import {
  takeLocalFirstRunToken,
  platformAuth,
  readInvitationToken,
  readPendingSocialOAuthAttempt,
  clearPendingSocialOAuthAttempt,
  realPlatform,
  platformRequest,
  post,
  workspaceFromWire,
  type SocialOAuthProvider,
  type WorkspaceWire,
} from './api/platform';
import { activeWorkspaceId, pendingApprovalsCount, clearAuthToken, D2ApiError } from './api/client';
import { authApi, dashboardApi } from './api';
import type { UserProfile, WorkspaceInfo, GlobalSearchResultItem, AuthSessionResponse } from './types';
import LanguageSwitcher from './components/LanguageSwitcher.vue';
import RailNavIcon, { type RailNavIconKind } from './components/RailNavIcon.vue';
import SiteContactModal from './components/SiteContactModal.vue';
import AccountSecurityModal from './components/AccountSecurityModal.vue';
import { allPublicLegalDocuments, hasSiteContactInfo, loadSiteInfo } from './api/site';
import { legalDocumentPath, localizedLegalTitle } from './api/legal';
import { provideWorkbenchFullscreen } from './composables/useWorkbenchFullscreen';
import { useI18n } from './i18n';
import { naiveLocale, naiveDateLocale, naiveRtl } from './i18n/naive';
import { d2ThemeOverrides, d2DarkThemeOverrides } from './styles/theme-overrides';

const { t, locale, listSeparator, docsUrl, blogUrl } = useI18n();

// 导航视图状态
type RailView = 'home' | 'chat' | 'projects' | 'employees' | 'tasks' | 'resources' | 'channels' | 'settings' | 'market' | 'plaza' | 'templates' | 'platform-admin' | 'credits';
interface RailNavItem {
  view: RailView;
  label: string;
  icon: RailNavIconKind;
}

const railNavItems = computed<RailNavItem[]>(() => [
  { view: 'market', label: t('shell.nav.home'), icon: 'market' },
  { view: 'projects', label: t('shell.nav.projects'), icon: 'projects' },
  { view: 'tasks', label: t('shell.nav.tasks'), icon: 'tasks' },
  { view: 'employees', label: t('shell.nav.employees'), icon: 'employees' },
  { view: 'resources', label: t('shell.nav.resources'), icon: 'resources' },
  { view: 'channels', label: t('shell.nav.channels'), icon: 'channels' },
  { view: 'templates', label: t('shell.nav.templates'), icon: 'templates' },
  { view: 'chat', label: t('shell.nav.chat'), icon: 'chat' },
  { view: 'settings', label: t('shell.nav.settings'), icon: 'settings' },
  { view: 'platform-admin', label: t('shell.nav.platformAdmin'), icon: 'platform-admin' }
]);

const defaultView: RailView = realPlatform ? 'market' : 'employees';
const currentView = ref<RailView>(defaultView);
const isEmployeesPlazaPath = (pathname: string) => /^\/employees\/?$/.test(pathname);
const referralEntry = ref(realPlatform && window.location.pathname.startsWith('/r/'));
const referralCode = computed(() => referralEntry.value ? referralCodeFromPath(window.location.pathname) : '');
const registerEntry = ref(realPlatform && /^\/register\/?$/.test(window.location.pathname));
const loginEntry = ref(realPlatform && /^\/login\/?$/.test(window.location.pathname));
// A signed-out visitor following a deep link to another view (e.g. settings) goes to sign-in so the link survives.
const initialGuestHashView = new URLSearchParams(window.location.hash.replace(/^#\/?\??/, '')).get('view');
const guestDeepLinkView = Boolean(initialGuestHashView && initialGuestHashView !== 'market' && initialGuestHashView !== 'plaza');
const employeesPlazaEntry = ref(realPlatform && (isEmployeesPlazaPath(window.location.pathname) || initialGuestHashView === 'plaza'));
const pendingHomeSection = ref<string | undefined>(undefined);
const showGuestPlaza = computed(() => realPlatform && !guestDeepLinkView && !loginEntry.value && !registerEntry.value && !referralEntry.value && employeesPlazaEntry.value);
const showGuestHome = computed(() => realPlatform && !guestDeepLinkView && !loginEntry.value && !registerEntry.value && !referralEntry.value && !employeesPlazaEntry.value);
const invitationToken = ref(referralEntry.value ? '' : readInvitationToken());
function leaveReferralEntry() {
  if (!referralEntry.value) return;
  window.history.replaceState(null, '', '/');
  referralEntry.value = false;
}
function leaveAuthEntryPath(push = false): boolean {
  if (!/^\/(login|register)\/?$/.test(window.location.pathname)) return false;
  const target = '/' + window.location.search + window.location.hash;
  if (push) {
    window.history.pushState(null, '', target);
  } else {
    window.history.replaceState(null, '', target);
  }
  registerEntry.value = false;
  loginEntry.value = false;
  return push;
}
const showCreateWorkspace = ref(false);
const newWorkspaceName = ref('');
const creatingWorkspace = ref(false);
const workspaceCreateError = ref('');
async function createWorkspace() {
  if (creatingWorkspace.value || !newWorkspaceName.value.trim()) return;
  creatingWorkspace.value = true; workspaceCreateError.value = '';
  try {
    const ws = workspaceFromWire(await platformRequest<WorkspaceWire>('/workspaces', post({name: newWorkspaceName.value.trim(), description: ''})));
    workspaces.value.push(ws);
    activeWorkspaceId.value = ws.id;
    applyNavigation(defaultView);
    showCreateWorkspace.value = false;
    newWorkspaceName.value = '';
  } catch (error) { workspaceCreateError.value = error instanceof Error ? error.message : t('shell.workspace.createFailed'); }
  finally { creatingWorkspace.value = false; }
}
async function invitationCompleted(workspaceId?: string) {
  invitationToken.value = '';
  const url = new URL(window.location.href); url.searchParams.delete('invitation_token'); if (url.pathname.startsWith('/invite/')) url.pathname = '/'; window.history.replaceState(null, '', url);
  await bootstrapShell(workspaceId);
}
const subParam = ref<string | undefined>(undefined);
const isMobileSidebarOpen = ref(false);
const showAccountPopover = ref(false);
const showSiteContactModal = ref(false);
const showAccountSecurityModal = ref(false);
const accountSecurityInitialNotice = ref('');
const accountSecurityInitialError = ref('');
function openSiteContactModal() {
  showAccountPopover.value = false;
  isMobileSidebarOpen.value = false;
  showSiteContactModal.value = true;
}
function openAccountSecurityModal() {
  showAccountPopover.value = false;
  isMobileSidebarOpen.value = false;
  accountSecurityInitialNotice.value = '';
  accountSecurityInitialError.value = '';
  showAccountSecurityModal.value = true;
}
function handleAccountSecurityShowChange(open: boolean) {
  showAccountSecurityModal.value = open;
  if (!open) {
    accountSecurityInitialNotice.value = '';
    accountSecurityInitialError.value = '';
  }
}
async function consumeSocialOAuthBindCallbackIfPresent() {
  if (!realPlatform || typeof window === 'undefined' || shellStatus.value !== 'ready') return;
  const url = new URL(window.location.href);
  const rawProvider = (url.searchParams.get('oauth_provider') || '').trim().toLowerCase();
  const attemptId = url.searchParams.get('oauth_attempt') || '';
  const oauthError = url.searchParams.get('oauth_error') || '';
  const oauthPurpose = url.searchParams.get('oauth_purpose') || '';
  if ((rawProvider !== 'google' && rawProvider !== 'github') || (!attemptId && !oauthError)) return;
  const provider: SocialOAuthProvider = rawProvider;
  const pending = attemptId ? readPendingSocialOAuthAttempt(provider, attemptId) : null;
  for (const paramKey of ['oauth_provider', 'oauth_attempt', 'oauth_error', 'oauth_purpose']) {
    url.searchParams.delete(paramKey);
  }
  const targetHash = pending?.returnHash || url.hash;
  window.history.replaceState(null, '', `${url.pathname}${url.search}${targetHash}`);
  if (pending?.returnHash) {
    handleHashChange();
  }
  if (oauthPurpose !== 'bind' && pending?.purpose !== 'bind') {
    return;
  }
  if (oauthError) {
    clearPendingSocialOAuthAttempt();
    accountSecurityInitialNotice.value = '';
    accountSecurityInitialError.value = t('shell.accountSecurity.oauthBindCancelled');
    showAccountSecurityModal.value = true;
    return;
  }
  if (!pending || pending.purpose !== 'bind') {
    accountSecurityInitialNotice.value = '';
    accountSecurityInitialError.value = t('shell.accountSecurity.oauthBindSessionMissing');
    showAccountSecurityModal.value = true;
    return;
  }
  try {
    const res = await platformAuth.completeSocialOAuth(provider, {
      attempt_id: attemptId,
      attempt_secret: pending.attemptSecret,
    });
    clearPendingSocialOAuthAttempt();
    if (res.status === 'completed' && res.purpose === 'bind') {
      try {
        currentUser.value = await platformAuth.getMe();
      } catch {
        // Non-fatal: AccountSecurityModal reloads full binding state on open.
      }
      accountSecurityInitialError.value = '';
      accountSecurityInitialNotice.value = provider === 'google'
        ? t('shell.accountSecurity.googleBoundSuccess')
        : t('shell.accountSecurity.githubBoundSuccess');
    } else {
      accountSecurityInitialNotice.value = '';
      accountSecurityInitialError.value = t('shell.accountSecurity.oauthBindSessionMissing');
    }
  } catch (err) {
    clearPendingSocialOAuthAttempt();
    accountSecurityInitialNotice.value = '';
    accountSecurityInitialError.value = err instanceof Error ? err.message : t('shell.accountSecurity.oauthBindFailed');
  }
  showAccountSecurityModal.value = true;
}
function openWorkspaceMcpDrawer() {
  showAccountPopover.value = false;
  isMobileSidebarOpen.value = false;
  showWorkspaceMcp.value = true;
}
const isMobileViewport = ref(
  typeof window !== 'undefined' && typeof window.matchMedia === 'function'
    ? window.matchMedia('(max-width: 960px)').matches
    : false
);
const isRailCollapsed = computed(() => !isMobileViewport.value);

// 全局工作区与用户状态 (严格由后端 /api/auth/me 与 /api/workspaces 驱动，无本地写死兜底)
const shellStatus = ref<'loading' | 'unauthenticated' | 'ready' | 'error'>('loading');
const shellError = ref('');
const currentUser = ref<UserProfile | null>(null);
const canOpenPlatformAdmin = computed(() => realPlatform && currentUser.value?.isPlatformAdmin === true);
const assistantEntry = ref<AssistantEntry>();
const assistantRefreshSeq = ref(0);
const localFirstRunToken = realPlatform ? takeLocalFirstRunToken() : '';
const assistantOpenRequest = ref(0);
const assistantDemo = ref<{card: AssistantCard; workspace: string; agent: string; key: string}>();
const assistantNavActive = computed(() => !!assistantEntry.value?.agent_id && currentView.value === 'chat' && !subParam.value && targetEmployeeId.value === assistantEntry.value.agent_id);
const visibleRailNavItems = computed(() =>
  railNavItems.value.filter(item => {
    if (item.view === 'market' || item.view === 'templates') return realPlatform;
    if (item.view === 'platform-admin') return canOpenPlatformAdmin.value;
    return true;
  })
);
watch(canOpenPlatformAdmin, allowed => {
  if (!allowed && shellStatus.value === 'ready' && currentView.value === 'platform-admin') {
    applyNavigation('settings', undefined, undefined, undefined, false);
    syncUrlHash(true);
  }
});
watch([activeWorkspaceId, shellStatus, () => currentUser.value?.id, currentView, assistantRefreshSeq], ([workspace, status], _old, onCleanup) => {
  const controller = new AbortController();
  let retry: ReturnType<typeof setTimeout> | undefined;
  onCleanup(() => { controller.abort(); if (retry) clearTimeout(retry); });
  if (!realPlatform || !workspace || status !== 'ready') { assistantEntry.value = undefined; return; }
  if (_old?.[0] !== workspace || _old?.[2] !== currentUser.value?.id) assistantEntry.value = undefined;
  async function refresh() {
    try {
      const value = await assistantApi.entry(workspace, controller.signal);
      if (controller.signal.aborted) return;
      assistantEntry.value = value;
      if (value.pending) retry = setTimeout(refresh, 2500);
    } catch {
      if (!controller.signal.aborted) assistantEntry.value = undefined;
    }
  }
  void refresh();
}, {immediate:true});
const showWorkspaceMcp = ref(false);
watch(activeWorkspaceId, () => { showWorkspaceMcp.value = false; });
function handleOnboardingCollapsed(result: MarketOnboardingCollapseResult) {
  if (!assistantEntry.value) return;
  const currentReset = assistantEntry.value.onboarding_reset_version ?? 0;
  if (result.reset_version < currentReset) return;
  assistantEntry.value = {
    ...assistantEntry.value,
    onboarding_collapsed: result.collapsed,
    onboarding_reset_version: result.reset_version,
  };
}
const workspaces = ref<WorkspaceInfo[]>([]);
const currentWorkspace = computed(() => workspaces.value.find(w => w.id === activeWorkspaceId.value) ?? workspaces.value[0] ?? null);
const isLoggingOut = ref(false);
const workbenchFullscreen = provideWorkbenchFullscreen(() => {
  closeSearchPopover(false);
  isMobileSidebarOpen.value = false;
  showAccountPopover.value = false;
});
const isWorkbenchFullscreen = workbenchFullscreen.isFullscreen;
const isWorkbenchPopoutPreview = workbenchFullscreen.isPreviewingPopout;
const canPopoutWorkbench = computed(() => shellStatus.value === 'ready' && !!currentWorkspace.value);
watch(canPopoutWorkbench, ready => {
  if (!ready) {
    workbenchFullscreen.setPreviewPopout(false);
    if (isWorkbenchFullscreen.value) {
      workbenchFullscreen.setFullscreen(false);
    }
  }
});
watch([currentView, activeWorkspaceId], () => {
  workbenchFullscreen.setPreviewPopout(false);
});

function workspaceRoleLabel(role?: string) {
  if (!role) return t('common.role.member');
  const lower = role.toLowerCase();
  if (lower === 'owner' || lower.includes('owner') || role.includes('所有者')) return t('common.role.owner');
  if (lower === 'admin' || lower.includes('admin') || role.includes('管理员')) return t('common.role.admin');
  if (lower === 'member' || lower.includes('member') || role.includes('成员')) return t('common.role.member');
  return role.replace(/\s*\(.*?\)\s*/g, '').trim() || t('common.role.member');
}

// 全域搜索：请求与结果都绑定当前工作区。
const globalSearchInputRef = ref<InputInst | null>(null);
const globalSearchQuery = ref('');
const searchResults = ref<GlobalSearchResultItem[]>([]);
type SearchKind = GlobalSearchResultItem['kind'];
const searchKindOrder: readonly SearchKind[] = ['employee', 'task', 'conversation', 'work_item', 'skill', 'mcp'];
const searchKindLabels = computed<Record<SearchKind, string>>(() => ({
  employee: t('shell.search.kind.employee'),
  task: t('shell.search.kind.task'),
  conversation: t('shell.search.kind.conversation'),
  work_item: t('shell.search.kind.workItem'),
  skill: t('shell.search.kind.skill'),
  mcp: t('shell.search.kind.mcp'),
}));
const searchGroups = computed(() => searchKindOrder
  .map(kind => ({ kind, items: searchResults.value.filter(item => item.kind === kind) }))
  .filter(group => group.items.length));
const searchLoading = ref(false);
const searchError = ref('');
const searchUnavailable = ref<SearchKind[]>([]);
let searchRequest: AbortController | undefined;
const showSearchPopover = ref(false);
let searchDebounce: ReturnType<typeof setTimeout> | null = null;
let searchReqSeq = 0;
let pollTimer: ReturnType<typeof setInterval> | null = null;

function cancelPendingSearch() {
  searchReqSeq += 1;
  searchRequest?.abort();
  searchRequest = undefined;
  searchLoading.value = false;
  if (searchDebounce) {
    clearTimeout(searchDebounce);
    searchDebounce = null;
  }
}

function closeSearchPopover(clearQuery = false) {
  cancelPendingSearch();
  showSearchPopover.value = false;
  if (clearQuery) {
    globalSearchQuery.value = '';
    searchResults.value = [];
    searchError.value = '';
    searchUnavailable.value = [];
  }
}

function handleGlobalKeydown(e: KeyboardEvent) {
  if ((e.metaKey || e.ctrlKey) && e.key.toLowerCase() === 'k') {
    e.preventDefault();
    if (isWorkbenchFullscreen.value) {
      workbenchFullscreen.setFullscreen(false);
      void nextTick(() => {
        globalSearchInputRef.value?.focus();
        if (!showSearchPopover.value && globalSearchInputRef.value) onSearchInput(globalSearchQuery.value);
      });
      return;
    }
    globalSearchInputRef.value?.focus();
    if (!showSearchPopover.value && globalSearchInputRef.value) onSearchInput(globalSearchQuery.value);
  } else if (e.key === 'Escape') {
    if (showSearchPopover.value) {
      closeSearchPopover(false);
      globalSearchInputRef.value?.blur();
    } else if (isMobileSidebarOpen.value) {
      isMobileSidebarOpen.value = false;
    } else if (
      isWorkbenchFullscreen.value &&
      !e.defaultPrevented &&
      !e.isComposing &&
      !showWorkspaceMcp.value &&
      !showCreateWorkspace.value &&
      !showShellUnsavedModal.value &&
      !document.querySelector('.n-modal-mask, .n-drawer-mask, .task-detail-panel.is-fullscreen, .tasks.is-fullscreen')
    ) {
      workbenchFullscreen.setFullscreen(false);
    }
  }
}

async function enterAuthenticatedShell(me: UserProfile, wsList: WorkspaceInfo[], landing?: { invitedWorkspaceId?: string; registration?: boolean; fromAuthSubmit?: boolean; preserveView?: RailView }) {
  if (!me?.id || !Array.isArray(wsList)) {
    throw new Error(t('shell.bootstrap.invalidSession'));
  }
  const invitedWorkspaceId = landing?.invitedWorkspaceId;
  const routeState = invitedWorkspaceId && wsList.some(w => w.id === invitedWorkspaceId)
    ? { ws: invitedWorkspaceId, view: defaultView }
    : landing?.preserveView
      ? { ws: wsList[0]?.id, view: landing.preserveView }
      : landing?.registration
        ? { ws: wsList[0]?.id, view: defaultView }
        : readStateFromHash();
  currentUser.value = me;
  let pushedAuthPath = false;
  if (me) {
    leaveReferralEntry();
    pushedAuthPath = leaveAuthEntryPath(Boolean(landing?.fromAuthSubmit));
  }
  workspaces.value = wsList;
  setCrossWorkspaceTask(routeState);
  if (routeState.ws && wsList.some(w => w.id === routeState.ws)) {
    activeWorkspaceId.value = routeState.ws;
  } else if (!wsList.some(w => w.id === activeWorkspaceId.value)) {
    activeWorkspaceId.value = wsList[0]?.id || '';
  }
  isApplyingHash = true;
  try {
    applyNavigation(routeState.view, routeState.sub, routeState.targetId, routeState.extraType, false);
  } finally {
    isApplyingHash = false;
  }
  shellStatus.value = 'ready';
  void refreshHumanCount();
  syncUrlHash(pushedAuthPath || !landing?.fromAuthSubmit);
  void consumeSocialOAuthBindCallbackIfPresent();
}

async function bootstrapShell(invitedWorkspaceId?: string) {
  shellStatus.value = 'loading';
  shellError.value = '';
  try {
    const me = await authApi.getMe();
    const wsList = await authApi.getWorkspaces();
    await enterAuthenticatedShell(me, wsList, invitedWorkspaceId ? { invitedWorkspaceId } : undefined);
  } catch (err) {
    currentUser.value = null;
    workspaces.value = [];
    activeWorkspaceId.value = '';
    if (err instanceof D2ApiError && err.status === 401) {
      clearAuthToken();
      shellStatus.value = 'unauthenticated';
      return;
    }
    shellStatus.value = 'error';
    shellError.value = err instanceof Error ? err.message : t('shell.bootstrap.loadFailed');
  }
}

async function handleAuthenticated(session: AuthSessionResponse, entry?: 'registration') {
  shellStatus.value = 'loading';
  shellError.value = '';
  try {
    const wsList = session.workspaces?.length ? session.workspaces : await authApi.getWorkspaces();
    await enterAuthenticatedShell(session.user, wsList, { registration: entry === 'registration', fromAuthSubmit: true });
  } catch (err) {
    currentUser.value = null;
    workspaces.value = [];
    activeWorkspaceId.value = '';
    if (err instanceof D2ApiError && err.status === 401) {
      clearAuthToken();
      shellStatus.value = 'unauthenticated';
      return;
    }
    shellStatus.value = 'error';
    shellError.value = err instanceof Error ? err.message : t('shell.bootstrap.workspacesLoadFailed');
  }
}

function invalidateLocalSession() {
  clearAuthToken(); currentUser.value = null; workspaces.value = []; activeWorkspaceId.value = ''; pendingApprovalsCount.value = 0; shellStatus.value = 'unauthenticated';
}
async function performLogout() {
  if (isLoggingOut.value) return;
  isLoggingOut.value = true;
  showAccountPopover.value = false;
  isMobileSidebarOpen.value = false;
  try {
    await authApi.logout();
  } catch (error) {
    if (realPlatform) {
      isLoggingOut.value = false;
      shellError.value = error instanceof Error ? error.message : t('shell.account.logoutFailed');
      return;
    }
  }
  {
    clearAuthToken();
    currentUser.value = null;
    workspaces.value = [];
    activeWorkspaceId.value = '';
    pendingApprovalsCount.value = 0;
    shellStatus.value = 'unauthenticated';
    if (realPlatform && !window.location.pathname.startsWith('/invite/') && !window.location.pathname.startsWith('/r/')) {
      window.history.replaceState(null, '', '/login');
      employeesPlazaEntry.value = false;
      registerEntry.value = false;
      loginEntry.value = true;
    }
    isLoggingOut.value = false;
  }
}

function requestLogout() {
  runWithUnsavedGuard(() => {
    performLogout();
  });
}

function onSearchInput(val: string) {
  globalSearchQuery.value = val;
  cancelPendingSearch();
  searchResults.value = [];
  searchError.value = '';
  searchUnavailable.value = [];
  showSearchPopover.value = true;
  const q = val.trim();
  if (!q) return;
  const seq = searchReqSeq;
  const wsId = activeWorkspaceId.value;
  const request = searchRequest = new AbortController();
  searchLoading.value = true;
  const current = () => seq === searchReqSeq && !request.signal.aborted && activeWorkspaceId.value === wsId;
  searchDebounce = setTimeout(async () => {
    searchDebounce = null;
    try {
      const res = await dashboardApi.search(q, wsId, request.signal);
      if (!current()) return;
      searchResults.value = res.items.filter(item => item.kind !== "work_item");
      searchUnavailable.value = (res.unavailable ?? []).filter(kind => kind !== "work_item");
    } catch (error) {
      if (current()) searchError.value = error instanceof D2ApiError && [401,403,404].includes(error.status)
        ? t('shell.search.errorForbidden') : t('shell.search.errorFailed');
    } finally {
      if (current()) searchLoading.value = false;
    }
  }, 180);
}

function openSearch() {
  if (!showSearchPopover.value) onSearchInput(globalSearchQuery.value);
}

function selectSearchItem(item: GlobalSearchResultItem) {
  closeSearchPopover(true);
  globalSearchInputRef.value?.blur();
  if (item.kind === 'work_item') navigate('tasks', 'work-items', item.targetId || item.id, 'work-item');
  else if (item.kind === 'task') navigate('tasks', 'tasks', item.targetId || item.id, 'task');
  else if (item.kind === 'conversation' && item.agent_id) navigate('chat', item.id, item.agent_id);
  else if (item.kind === 'employee') navigate('employees', undefined, item.targetId || item.id);
  else if (item.kind === 'skill') navigate('resources', 'skills', item.targetId || item.id);
  else if (item.kind === 'mcp') navigate('resources', 'mcp', item.targetId || item.id);
}

const d2ViewTitleMap = computed<Record<string, string>>(() => ({
  home: t('shell.nav.home'),
  chat: t('shell.nav.chat'),
  projects: t('shell.nav.projects'),
  employees: t('shell.nav.employees'),
  market: t('shell.nav.home'),
  plaza: t('home.plaza.title'),
  templates: t('shell.nav.templates'),
  tasks: t('shell.nav.tasks'),
  resources: t('shell.nav.resources'),
  channels: t('shell.nav.channels'),
  credits: t('shell.nav.credits'),
  settings: t('shell.nav.settings'),
  'platform-admin': t('shell.nav.platformAdmin')
}));

watch(
  [currentView, () => currentWorkspace.value?.name, shellStatus, locale, showGuestHome, showGuestPlaza],
  ([view, wsName, status, , guestHome, guestPlaza]) => {
    const brand = t('common.brand.name');
    if (status === 'unauthenticated') {
      document.title = guestPlaza
        ? `${t('home.plaza.title')} · ${brand}`
        : guestHome
          ? `${t('shell.nav.home')} · ${brand}`
          : `${t('shell.title.auth')} · ${brand}`;
      return;
    }
    if (status === 'error') {
      document.title = `${t('shell.title.error')} · ${brand}`;
      return;
    }
    const label = d2ViewTitleMap.value[view] || t('shell.title.console');
    document.title = wsName ? `${label} · ${wsName} · ${brand}` : `${label} · ${brand}`;
  },
  { immediate: true }
);

let humanCountRequest = 0;
async function refreshHumanCount() {
  const request = ++humanCountRequest, workspace = activeWorkspaceId.value;
  if (!realPlatform || !workspace || shellStatus.value !== 'ready') return;
  try {
    const result = await humanRequestsApi.summary(workspace, 'mine');
    if (request === humanCountRequest && workspace === activeWorkspaceId.value && shellStatus.value === 'ready') {
      pendingApprovalsCount.value = typeof result?.pending === 'number' && Number.isFinite(result.pending) ? result.pending : 0;
    }
  } catch {
    // The inbox owns load errors. Keep the last successful count.
  }
}


function updateHumanCount(count: number) {
  ++humanCountRequest;
  pendingApprovalsCount.value = count;
}

watch(activeWorkspaceId, wsId => {
  closeSearchPopover(true);
  pendingApprovalsCount.value = 0;
  void refreshHumanCount();
  if (!realPlatform && wsId) syncUrlHash(false);
});

let mobileMq: MediaQueryList | null = null;
function handleViewportChange(e: MediaQueryListEvent) {
  isMobileViewport.value = e.matches;
  if (!e.matches) {
    isMobileSidebarOpen.value = false;
  }
}

onMounted(() => {
  void loadSiteInfo();
  if (localFirstRunToken) {
    // The fragment was stripped before any requests, and is only exchanged once.
    void platformAuth.redeemLocalFirstRun(localFirstRunToken).catch(() => {}).then(() => bootstrapShell());
  } else {
    void bootstrapShell();
  }
  if (typeof window !== 'undefined' && typeof window.matchMedia === 'function') {
    mobileMq = window.matchMedia('(max-width: 960px)');
    isMobileViewport.value = mobileMq.matches;
    mobileMq.addEventListener('change', handleViewportChange);
  }
  window.addEventListener('beforeunload', handleBeforeUnload);
  window.addEventListener('keydown', handleGlobalKeydown);
  window.addEventListener('hashchange', handleHashChange);
  window.addEventListener('popstate', syncAuthEntryFromPath);
  window.addEventListener('storage', handleStorageTheme);
  if (realPlatform) {
    pollTimer = setInterval(() => {
      if (!document.hidden) void refreshHumanCount();
    }, 10000);
  }
});

onUnmounted(() => {
  mobileMq?.removeEventListener('change', handleViewportChange);
  window.removeEventListener('beforeunload', handleBeforeUnload);
  window.removeEventListener('keydown', handleGlobalKeydown);
  window.removeEventListener('hashchange', handleHashChange);
  window.removeEventListener('popstate', syncAuthEntryFromPath);
  window.removeEventListener('storage', handleStorageTheme);
  if (pollTimer) clearInterval(pollTimer);
  if (searchDebounce) clearTimeout(searchDebounce);
});

export interface DraftLeaveGuardHandler {
  hasUnsaved: () => boolean;
  save: () => Promise<boolean>;
  discard: () => void;
  getLabel?: () => string;
}

const activeDraftGuard = ref<DraftLeaveGuardHandler | null>(null);
const showShellUnsavedModal = ref(false);
const shellSavingLeave = ref(false);
const pendingLeaveAction = ref<(() => void) | null>(null);

provide('d2DraftGuard', {
  register(handler: DraftLeaveGuardHandler) {
    activeDraftGuard.value = handler;
  },
  unregister(handler: DraftLeaveGuardHandler) {
    if (activeDraftGuard.value === handler) {
      activeDraftGuard.value = null;
    }
  }
});

function handleBeforeUnload(e: BeforeUnloadEvent) {
  if (activeDraftGuard.value?.hasUnsaved()) {
    e.preventDefault();
    e.returnValue = '';
  }
}

function runWithUnsavedGuard(action: () => void) {
  if (activeDraftGuard.value?.hasUnsaved()) {
    pendingLeaveAction.value = action;
    showShellUnsavedModal.value = true;
    return;
  }
  action();
}

function getUnsavedDraftBody(): string {
  const label = activeDraftGuard.value?.getLabel?.();
  return label
    ? t('shell.unsaved.bodyNamed', { label })
    : t('shell.unsaved.bodyDefault');
}

function cancelShellLeave() {
  showShellUnsavedModal.value = false;
  pendingLeaveAction.value = null;
}

function discardAndContinueLeave() {
  activeDraftGuard.value?.discard();
  showShellUnsavedModal.value = false;
  const act = pendingLeaveAction.value;
  pendingLeaveAction.value = null;
  act?.();
}

async function saveAndContinueLeave() {
  if (!activeDraftGuard.value || shellSavingLeave.value) return;
  shellSavingLeave.value = true;
  try {
    const ok = await activeDraftGuard.value.save();
    if (ok) {
      showShellUnsavedModal.value = false;
      const act = pendingLeaveAction.value;
      pendingLeaveAction.value = null;
      act?.();
    }
  } finally {
    shellSavingLeave.value = false;
  }
}

const targetEmployeeId = ref<string | undefined>(undefined);
const targetProjectId = ref<string | undefined>(undefined);
const targetTrace = ref<string | undefined>();
const canTrace = computed(() => ['owner', 'admin'].includes(currentWorkspace.value?.role || ''));
const targetTaskId = ref<string | undefined>(undefined);
const crossWorkspaceTask = ref('');
const targetWorkItemId = ref<string | undefined>(undefined);
const targetApprovalId = ref<string | undefined>(undefined);
const targetResourceId = ref<string | undefined>(undefined);

const validViews = new Set(['home', 'chat', 'projects', 'employees', 'tasks', 'resources', 'channels', 'settings', 'market', 'plaza', 'templates', 'platform-admin', 'credits']);
let isApplyingHash = false;

function readStateFromHash(): {
  ws?: string | undefined;
  view: RailView;
  sub?: string | undefined;
  targetId?: string | undefined;
  extraType?: string | undefined;
} {
  const raw = window.location.hash.replace(/^#\/?/, '');
  const queryIdx = raw.indexOf('?');
  const params = new URLSearchParams(queryIdx >= 0 ? raw.slice(queryIdx + 1) : raw);
  const explicitView = params.get('view');
  const fallbackView: RailView = realPlatform && isEmployeesPlazaPath(window.location.pathname) ? 'plaza' : defaultView;
  const rawView = explicitView || fallbackView;
  const view = (validViews.has(rawView) ? rawView : fallbackView) as RailView;
  const sub = params.get('sub') || undefined;
  const ws = params.get('ws') || undefined;
  let targetId: string | undefined;
  let extraType: string | undefined;
  if (sub === 'trace' && params.get('trace')) {
    targetId = params.get('trace') || undefined;
    extraType = 'trace';
  } else if (params.get('appr')) {
    targetId = params.get('appr') || undefined;
    extraType = 'approval';
  } else if (params.get('wi')) {
    targetId = params.get('wi') || undefined;
    extraType = 'work-item';
  } else if (params.get('task')) {
    targetId = params.get('task') || undefined;
    extraType = 'task';
  } else if (params.get('emp')) {
    targetId = params.get('emp') || undefined;
    extraType = 'employee';
  } else if (params.get('proj')) {
    targetId = params.get('proj') || undefined;
    extraType = 'project';
  } else if (params.get('res')) {
    targetId = params.get('res') || undefined;
  }
  return { ws, view, sub, targetId, extraType };
}

function syncUrlHash(replace = false) {
  if (isApplyingHash || shellStatus.value !== 'ready') return;
  const params = new URLSearchParams();
  const ws = currentView.value === 'tasks' && targetTaskId.value && crossWorkspaceTask.value || activeWorkspaceId.value;
  if (ws) params.set('ws', ws);
  params.set('view', currentView.value);
  if (subParam.value && subParam.value !== 'create') params.set('sub', subParam.value);
  if (targetEmployeeId.value) params.set('emp', targetEmployeeId.value);
  if (targetProjectId.value) params.set('proj', targetProjectId.value);
  if (targetTaskId.value) params.set('task', targetTaskId.value);
  if (targetTrace.value) params.set('trace', targetTrace.value);
  if (targetWorkItemId.value) params.set('wi', targetWorkItemId.value);
  if (targetApprovalId.value) params.set('appr', targetApprovalId.value);
  if (targetResourceId.value) params.set('res', targetResourceId.value);
  const qs = params.toString();
  const nextHash = qs ? `#/?${qs}` : '#/';
  const targetPath = realPlatform
    ? currentView.value === 'plaza'
      ? '/employees'
      : isEmployeesPlazaPath(window.location.pathname)
        ? '/'
        : window.location.pathname
    : window.location.pathname;
  if (window.location.pathname === targetPath && window.location.hash === nextHash) return;
  const nextUrl = `${targetPath}${window.location.search}${nextHash}`;
  if (replace) {
    window.history.replaceState(null, '', nextUrl);
  } else {
    window.history.pushState(null, '', nextUrl);
  }
}

const platformAdminSections = new Set(['auth', 'registration', 'models', 'sharing', 'integrations', 'images', 'scheduling', 'landing', 'site', 'legal', 'onboarding', 'developer']);

function resolveNavigationTarget(view: string, param?: string): { view: string; param?: string | undefined } {
  if (view === 'settings' && param === 'platform-admin') {
    return canOpenPlatformAdmin.value
      ? { view: 'platform-admin', param: undefined }
      : { view: 'settings', param: undefined };
  }
  if (view === 'platform-admin') {
    if (!canOpenPlatformAdmin.value) return { view: 'settings', param: undefined };
    return {
      view: 'platform-admin',
      param: param && platformAdminSections.has(param) ? param : undefined
    };
  }
  return { view, param };
}

function setCrossWorkspaceTask(route: ReturnType<typeof readStateFromHash>) {
  crossWorkspaceTask.value = currentUser.value?.isPlatformAdmin && route.view === 'tasks' &&
    route.extraType === 'task' && route.ws && !workspaces.value.some(w => w.id === route.ws)
    ? route.ws : '';
}

function handleHashChange() {
  if (shellStatus.value !== 'ready') return;
  const routeState = readStateFromHash();
  const resolved = resolveNavigationTarget(routeState.view, routeState.sub);
  const applyFromHash = () => {
    isApplyingHash = true;
    try {
      setCrossWorkspaceTask(routeState);
      if (routeState.ws && workspaces.value.some(w => w.id === routeState.ws) && routeState.ws !== activeWorkspaceId.value) {
        activeWorkspaceId.value = routeState.ws;
      }
      applyNavigation(routeState.view, routeState.sub, routeState.targetId, routeState.extraType, false);
    } finally {
      isApplyingHash = false;
    }
    const normalizedAdminRoute =
      (routeState.view === 'platform-admin' || (routeState.view === 'settings' && routeState.sub === 'platform-admin')) &&
      (routeState.view !== currentView.value || routeState.sub !== subParam.value);
    if (normalizedAdminRoute) syncUrlHash(true);
  };
  const stayingInPlatformAdmin =
    currentView.value === 'platform-admin' &&
    resolved.view === 'platform-admin' &&
    (!routeState.ws || routeState.ws === activeWorkspaceId.value);
  if (!stayingInPlatformAdmin && activeDraftGuard.value?.hasUnsaved()) {
    syncUrlHash(true);
    runWithUnsavedGuard(applyFromHash);
  } else {
    applyFromHash();
  }
}

function applyNavigation(view: string, param?: string, targetId?: string, extraType?: string, updateUrl = true) {
  ({ view, param } = resolveNavigationTarget(view, param));
  if (updateUrl) crossWorkspaceTask.value = '';
  closeSearchPopover(false);
  isMobileSidebarOpen.value = false;
  showAccountPopover.value = false;
  if (view === 'chat') currentView.value = 'chat';
  else if (view === 'projects') currentView.value = 'projects';
  else if (view === 'employees') currentView.value = 'employees';
  else if (view === 'tasks') currentView.value = 'tasks';
  else if (view === 'resources') currentView.value = 'resources';
  else if (view === 'channels') currentView.value = 'channels';
  else if (view === 'settings') currentView.value = 'settings';
  else if (view === 'platform-admin') currentView.value = 'platform-admin';
  else if (view === 'market') currentView.value = 'market';
  else if (view === 'plaza') currentView.value = 'plaza';
  else if (view === 'templates') currentView.value = 'templates';
  else if (view === 'credits') currentView.value = 'credits';
  else if (view === 'home') currentView.value = 'home';
  else currentView.value = defaultView;
  subParam.value = param;

  targetTrace.value = view === 'tasks' && param === 'trace' ? targetId : undefined;
  targetResourceId.value = view === 'resources' ? targetId : undefined;
  targetProjectId.value = view === 'projects' ? targetId : undefined;
  targetEmployeeId.value = view === 'employees' || view === 'chat' || (view === 'tasks' && extraType === 'employee') ? targetId : undefined;
  if (view === 'tasks') {
    if (param === 'trace') {
      targetApprovalId.value = undefined;
      targetTaskId.value = undefined;
      targetWorkItemId.value = undefined;
    } else if (param === 'approvals' || extraType === 'approval') {
      targetApprovalId.value = targetId;
      targetTaskId.value = undefined;
      targetWorkItemId.value = undefined;
    } else if (param === 'work-items' || extraType === 'work-item') {
      targetWorkItemId.value = targetId;
      targetTaskId.value = undefined;
      targetApprovalId.value = undefined;
    } else if (extraType === 'employee') {
      targetTaskId.value = undefined;
      targetWorkItemId.value = undefined;
      targetApprovalId.value = undefined;
    } else {
      targetTaskId.value = targetId;
      targetWorkItemId.value = undefined;
      targetApprovalId.value = undefined;
    }
  } else {
    targetApprovalId.value = undefined;
    targetTaskId.value = undefined;
    targetWorkItemId.value = undefined;
  }
  if (updateUrl) {
    syncUrlHash(false);
  }
}

function syncChatEmployee(id: string, direct = false) {
  if (currentView.value !== 'chat' || (!direct && targetEmployeeId.value === id)) return;
  subParam.value = undefined;
  targetEmployeeId.value = id;
  syncUrlHash(true);
}

function openAssistant(card?: AssistantCard) {
  const agent = assistantEntry.value?.agent_id;
  if (!agent || card && !assistantEntry.value?.cards.some(item => item.key === card.key)) return;
  runWithUnsavedGuard(() => {
    if (agent !== assistantEntry.value?.agent_id) return;
    if (card) assistantDemo.value = {card, workspace: activeWorkspaceId.value, agent, key: crypto.randomUUID()};
    assistantOpenRequest.value++;
    applyNavigation('chat', undefined, agent);
  });
}

function navigate(view: string, param?: string, targetId?: string, extraType?: string) {
  const resolved = resolveNavigationTarget(view, param);
  const isSameEmpDetailSwitch =
    currentView.value === 'employees' &&
    resolved.view === 'employees' &&
    Boolean(targetId) &&
    targetEmployeeId.value !== targetId;
  const isLeavingCurrentView = resolved.view !== currentView.value || isSameEmpDetailSwitch;
  if (isLeavingCurrentView) {
    runWithUnsavedGuard(() => applyNavigation(resolved.view, resolved.param, targetId, extraType));
  } else {
    applyNavigation(resolved.view, resolved.param, targetId, extraType);
  }
}

// ---------- unified homepage & standalone AI Employee Plaza (/ and /employees) ----------
const authViewKey = computed(() => (registerEntry.value || referralEntry.value ? 'register' : 'login'));
const isImmersiveHome = computed(() =>
  realPlatform &&
  shellStatus.value === 'ready' &&
  !!currentWorkspace.value &&
  (currentView.value === 'market' || currentView.value === 'plaza') &&
  !isWorkbenchFullscreen.value
);
function openGuestPlaza() {
  pendingHomeSection.value = undefined;
  employeesPlazaEntry.value = true;
  if (!isEmployeesPlazaPath(window.location.pathname) || window.location.hash) {
    window.history.pushState(null, '', `/employees${window.location.search}`);
  }
  window.scrollTo?.(0, 0);
}
function openGuestHome(section?: string) {
  pendingHomeSection.value = section && section !== 'home-top' ? section : undefined;
  employeesPlazaEntry.value = false;
  if (window.location.pathname !== '/' || window.location.hash) {
    window.history.pushState(null, '', `/${window.location.search}`);
  }
  if (!pendingHomeSection.value) window.scrollTo?.(0, 0);
}
function openSignedInPlaza() {
  pendingHomeSection.value = undefined;
  navigate('plaza');
  void nextTick(() => {
    const scroller = document.querySelector<HTMLElement>('.d2-main-content.is-immersive-home');
    if (scroller) scroller.scrollTop = 0;
    else window.scrollTo?.(0, 0);
  });
}
function openSignedInHome(section?: string) {
  pendingHomeSection.value = section && section !== 'home-top' ? section : undefined;
  navigate('market');
  if (!pendingHomeSection.value) {
    void nextTick(() => {
      const scroller = document.querySelector<HTMLElement>('.d2-main-content.is-immersive-home');
      if (scroller) scroller.scrollTop = 0;
      else window.scrollTo?.(0, 0);
    });
  }
}
const templateLaunch = ref<HomeTemplateLaunch & { key: string }>();
const homeTheme = ref<HomeTheme>(readHomeTheme());
const isDark = computed(() => homeTheme.value === 'dark');
const themeToggleLabel = computed(() => isDark.value ? t('home.theme.toLight') : t('home.theme.toDark'));
const brandMarkSrc = computed(() => isDark.value ? '/brand/mark-dark.svg' : '/brand/mark.svg');
function applyDocumentTheme(theme: HomeTheme) {
  if (typeof document === 'undefined') return;
  document.documentElement.dataset.theme = theme;
  document.documentElement.style.colorScheme = theme;
}
function setWorkbenchTheme(theme: HomeTheme) {
  homeTheme.value = theme;
  saveHomeTheme(theme);
  applyDocumentTheme(theme);
}
function toggleWorkbenchTheme() {
  setWorkbenchTheme(isDark.value ? 'light' : 'dark');
}
function handleStorageTheme(e: StorageEvent) {
  if (e.key === 'kiko:home-theme') {
    homeTheme.value = readHomeTheme();
  }
}
watch(homeTheme, applyDocumentTheme, { immediate: true });
const homeAuthModalOpen = ref(false);
const homeAuthModalTab = ref<'login' | 'register'>('login');
const homeAuthCompleting = ref(false);
const pendingHomeAuthIntent = ref<HomeIntent | null>(null);
function requestAuthFromHome(intent: HomeIntent | null, tab: 'login' | 'register') {
  if (intent) saveHomeIntent(intent);
  else clearHomeIntent();
  pendingHomeAuthIntent.value = intent;
  homeAuthModalTab.value = tab;
  homeTheme.value = readHomeTheme();
  homeAuthModalOpen.value = true;
}
function closeHomeAuthModal() {
  if (homeAuthCompleting.value) return;
  homeAuthModalOpen.value = false;
  pendingHomeAuthIntent.value = null;
  clearHomeIntent();
}
async function handleHomeModalAuthenticated(session: AuthSessionResponse, entry?: 'registration') {
  if (homeAuthCompleting.value) return;
  homeAuthCompleting.value = true;
  const preserveView: RailView | undefined = showGuestPlaza.value ? 'plaza' : undefined;
  const keepScrollY = !pendingHomeAuthIntent.value && typeof window !== 'undefined'
    ? (window.scrollY || document.scrollingElement?.scrollTop || 0)
    : null;
  shellError.value = '';
  try {
    const wsList = session.workspaces?.length ? session.workspaces : await authApi.getWorkspaces();
    homeAuthModalOpen.value = false;
    pendingHomeAuthIntent.value = null;
    await enterAuthenticatedShell(session.user, wsList, {
      registration: entry === 'registration',
      fromAuthSubmit: true,
      ...(preserveView ? { preserveView } : {}),
    });
    if (keepScrollY !== null && keepScrollY > 0) {
      await nextTick();
      const scroller = document.querySelector<HTMLElement>('.d2-main-content.is-immersive-home');
      if (scroller) scroller.scrollTop = keepScrollY;
      else window.scrollTo?.(0, keepScrollY);
    }
  } catch (err) {
    homeAuthModalOpen.value = false;
    pendingHomeAuthIntent.value = null;
    currentUser.value = null;
    workspaces.value = [];
    activeWorkspaceId.value = '';
    if (err instanceof D2ApiError && err.status === 401) {
      clearAuthToken();
      shellStatus.value = 'unauthenticated';
      return;
    }
    shellStatus.value = 'error';
    shellError.value = err instanceof Error ? err.message : t('shell.bootstrap.workspacesLoadFailed');
  } finally {
    homeAuthCompleting.value = false;
  }
}
function syncAuthEntryFromPath() {
  if (shellStatus.value === 'ready') {
    handleHashChange();
    return;
  }
  if (shellStatus.value !== 'unauthenticated') return;
  const hashView = new URLSearchParams(window.location.hash.replace(/^#\/?\??/, '')).get('view');
  employeesPlazaEntry.value = realPlatform && (isEmployeesPlazaPath(window.location.pathname) || hashView === 'plaza');
  registerEntry.value = realPlatform && /^\/register\/?$/.test(window.location.pathname);
  loginEntry.value = realPlatform && /^\/login\/?$/.test(window.location.pathname);
  if (registerEntry.value || loginEntry.value) {
    homeAuthModalOpen.value = false;
    pendingHomeAuthIntent.value = null;
  }
}
watch(currentView, view => {
  if (view !== 'templates') templateLaunch.value = undefined;
  const stored = readHomeTheme();
  if (stored !== homeTheme.value) homeTheme.value = stored;
});
function openTemplateFromHome(launch: HomeTemplateLaunch) {
  templateLaunch.value = { ...launch, key: crypto.randomUUID() };
  navigate('templates');
}
function openAssistantWithDraft(draft?: string) {
  const agent = assistantEntry.value?.agent_id;
  if (draft && agent) stageChatDraft(activeWorkspaceId.value, agent, draft);
  openAssistant();
}
function openAssistantDemo(scenario: ScenarioKey) {
  const card = assistantEntry.value?.cards.find(item => item.key === scenario);
  if (card) openAssistant(card);
}

function requestSwitchWorkspace(wsId: string) {
  isMobileSidebarOpen.value = false;
  showAccountPopover.value = false;
  if (wsId === activeWorkspaceId.value) return;
  runWithUnsavedGuard(() => {
    activeWorkspaceId.value = wsId;
  });
}

function openApproval(id: string) {
  // 统一人工确认入口：直接跳转至任务与协同中心的人在回路待确认看板并定位到具体审批项
  navigate('tasks', 'approvals', id, 'approval');
}

</script>

<template>
  <NConfigProvider :locale="naiveLocale" :date-locale="naiveDateLocale" :rtl="naiveRtl" :theme="isDark ? darkTheme : null" :theme-overrides="isDark ? d2DarkThemeOverrides : d2ThemeOverrides">
    <NDialogProvider>
    <NMessageProvider placement="top" :container-style="{ top: isWorkbenchFullscreen ? '14px' : '62px' }">
      <InvitationView v-if="realPlatform && invitationToken" :token="invitationToken" :user="currentUser" :theme="homeTheme" @authenticated="handleAuthenticated" @session-invalidated="invalidateLocalSession" @completed="invitationCompleted" @signout="performLogout" />
      <template v-else-if="shellStatus === 'unauthenticated' && (showGuestHome || showGuestPlaza)">
        <EmployeePlazaView
          v-if="showGuestPlaza"
          guest
          @go-home="openGuestHome"
          @request-auth="requestAuthFromHome"
          @theme-change="setWorkbenchTheme($event)"
        />
        <MarketHomeView
          v-else
          guest
          :auth-open="homeAuthModalOpen"
          :initial-section="pendingHomeSection"
          @open-plaza="openGuestPlaza"
          @request-auth="requestAuthFromHome"
          @theme-change="setWorkbenchTheme($event)"
        />
        <HomeAuthModal
          :show="homeAuthModalOpen"
          :initial-tab="homeAuthModalTab"
          :theme="homeTheme"
          :completing="homeAuthCompleting"
          @close="closeHomeAuthModal"
          @authenticated="handleHomeModalAuthenticated"
        />
      </template>
      <AuthView
        v-else-if="shellStatus === 'unauthenticated'"
        :key="authViewKey"
        :theme="homeTheme"
        :initial-tab="referralEntry || registerEntry ? 'register' : (loginEntry ? 'login' : undefined)"
        :referral-code="referralCode"
        @authenticated="handleAuthenticated"
      />
      <div v-else class="d2-shell d2-app" :class="{ 'is-workbench-fullscreen': isWorkbenchFullscreen }" :data-theme="homeTheme">
        <!-- 1. 顶部栏 (Top Bar - 轻量全局导航：Logo、全域搜索、待人工确认) -->
        <header class="d2-topbar">
          <div class="topbar-left">
            <button
              type="button"
              class="mobile-menu-btn"
              :aria-expanded="isMobileSidebarOpen"
              :aria-label="isMobileSidebarOpen ? t('shell.nav.closeMenu') : t('shell.nav.openMenu')"
              @click="isMobileSidebarOpen = !isMobileSidebarOpen"
            >
              <svg width="18" height="18" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2" stroke-linecap="round" stroke-linejoin="round">
                <line x1="3" y1="6" x2="21" y2="6"/><line x1="3" y1="12" x2="21" y2="12"/><line x1="3" y1="18" x2="21" y2="18"/>
              </svg>
            </button>
            <div class="brand-logo" :title="t('common.brand.name')" @click="navigate(defaultView)">
              <img :src="brandMarkSrc" class="brand-logo-mark" alt="" aria-hidden="true" />
              <span class="brand-wordmark">
                <span class="brand-kiko-text">{{ t('common.brand.short') }}</span>
                <span class="platform-tag">{{ t('common.brand.descriptor') }}</span>
              </span>
            </div>
          </div>

          <div class="topbar-center">
            <div class="omnibar-shell">
              <NPopover
                :show="showSearchPopover"
                trigger="manual"
                placement="bottom-start"
                :show-arrow="false"
                style="width: min(440px, 92vw);"
                @update:show="(v: boolean) => { if (!v) closeSearchPopover(); }"
                @clickoutside="closeSearchPopover()"
              >
                <template #trigger>
                  <div class="global-search">
                    <NInput
                      ref="globalSearchInputRef"
                      :value="globalSearchQuery"
                      :placeholder="t('shell.search.placeholder')"
                      :maxlength="120"
                      size="small"
                      clearable
                      @update:value="onSearchInput"
                      @focus="openSearch"
                      @click="openSearch"
                    >
                      <template #prefix>
                        <svg width="14" height="14" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2" stroke-linecap="round" stroke-linejoin="round" class="search-prefix-icon">
                          <circle cx="11" cy="11" r="8"/><path d="m21 21-4.3-4.3"/>
                        </svg>
                      </template>
                      <template v-if="!globalSearchQuery" #suffix>
                        <kbd class="search-kbd" :title="t('shell.search.shortcutTitle')">⌘K</kbd>
                      </template>
                    </NInput>
                  </div>
                </template>
                <div class="search-popover-list">
                  <div v-if="!globalSearchQuery.trim()" class="search-empty-hint">{{ t('shell.search.emptyHint') }}</div>
                  <div v-else-if="searchLoading" class="search-empty-hint" role="status">{{ t('shell.search.loading') }}</div>
                  <div v-else-if="searchError" class="search-empty-hint" role="alert">{{ searchError }}</div>
                  <template v-else>
                    <div v-if="searchUnavailable.length" class="search-empty-hint" role="status">
                      {{ t('shell.search.unavailable', { kinds: searchUnavailable.map(kind => searchKindLabels[kind]).join(listSeparator()) }) }}
                    </div>
                    <div v-if="searchResults.length === 0 && !searchUnavailable.length" class="search-empty-hint" role="status">
                      {{ t('shell.search.noResults', { query: globalSearchQuery }) }}
                    </div>
                    <section v-for="group in searchGroups" :key="group.kind" :aria-label="searchKindLabels[group.kind]">
                      <div class="search-group-label">{{ searchKindLabels[group.kind] }}</div>
                      <button
                        v-for="item in group.items" :key="item.id" type="button"
                        class="ws-item-choice ws-item-choice--btn" @click="selectSearchItem(item)"
                      >
                        <div class="ws-item-info"><strong>{{ item.title }}</strong><span v-if="item.subtitle">{{ item.subtitle }}</span></div>
                      </button>
                    </section>
                  </template>
                </div>
              </NPopover>

              <template v-if="realPlatform && assistantEntry?.agent_id">
                <button
                  type="button"
                  class="assistant-pill-btn"
                  :class="{ 'is-active': assistantNavActive }"
                  :aria-label="t('shell.topbar.assistant')"
                  @click="openAssistant()"
                >
                  <span class="assistant-pill-icon" aria-hidden="true">
                    <img src="/brand/kiko-assistant-nav.svg" alt="" width="18" height="18" />
                  </span>
                  <span class="assistant-pill-text">{{ t('shell.topbar.assistant') }}</span>
                  <span class="assistant-pill-sub">{{ t('shell.topbar.assistantSub') }}</span>
                </button>
              </template>
            </div>
          </div>

          <div class="topbar-right">
            <ReferralInvite v-if="realPlatform && currentUser" :key="currentUser.id" :muted="pendingApprovalsCount > 0" />
            <!-- 待处理提醒入口 (人在回路全局统一入口：直达任务中心待确认审批流) -->
            <button
              type="button"
              v-if="realPlatform"
              class="reminder-pill-btn"
              :aria-label="t('shell.topbar.pendingApprovalsAria', { count: pendingApprovalsCount })"
              :class="{ 'has-pending': pendingApprovalsCount > 0 }"
              @click="navigate('tasks', 'approvals')"
            >
              <span v-if="pendingApprovalsCount > 0" class="reminder-dot" aria-hidden="true"></span>
              <span v-else class="bell-icon" aria-hidden="true">
                <svg width="14" height="14" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2" stroke-linecap="round" stroke-linejoin="round">
                  <path d="M6 8a6 6 0 0 1 12 0c0 7 3 9 3 9H3s3-2 3-9"/><path d="M10.3 21a1.94 1.94 0 0 0 3.4 0"/>
                </svg>
              </span>
              <span class="reminder-text">{{ t('shell.topbar.pendingApprovals') }}</span>
              <span v-if="pendingApprovalsCount > 0" class="badge-count tabular-num">{{ pendingApprovalsCount }}</span>
            </button>
            <LanguageSwitcher variant="pill" compact />
            <NTooltip placement="bottom" :delay="120" :duration="80">
              <template #trigger>
                <button
                  type="button"
                  class="workbench-theme-btn"
                  :aria-label="themeToggleLabel"
                  :aria-pressed="isDark"
                  data-testid="workbench-theme-toggle"
                  @click="toggleWorkbenchTheme"
                >
                  <svg v-if="isDark" width="15" height="15" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="1.8" stroke-linecap="round" aria-hidden="true">
                    <circle cx="12" cy="12" r="4.2" />
                    <path d="M12 2.5v2.2M12 19.3v2.2M4.6 4.6l1.6 1.6M17.8 17.8l1.6 1.6M2.5 12h2.2M19.3 12h2.2M4.6 19.4l1.6-1.6M17.8 6.2l1.6-1.6" />
                  </svg>
                  <svg v-else width="15" height="15" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="1.8" stroke-linecap="round" stroke-linejoin="round" aria-hidden="true">
                    <path d="M20.2 14.6A8.4 8.4 0 0 1 9.4 3.8a8.4 8.4 0 1 0 10.8 10.8Z" />
                  </svg>
                </button>
              </template>
              {{ themeToggleLabel }}
            </NTooltip>
            <NTooltip v-if="canPopoutWorkbench" placement="bottom-end" :delay="120" :duration="80">
              <template #trigger>
                <button
                  type="button"
                  class="workbench-popout-btn"
                  :aria-label="t('shell.workbench.expand')"
                  :aria-pressed="isWorkbenchFullscreen"
                  data-testid="workbench-fullscreen-toggle"
                  @mouseenter="workbenchFullscreen.setPreviewPopout(true)"
                  @mouseleave="workbenchFullscreen.setPreviewPopout(false)"
                  @focus="workbenchFullscreen.setPreviewPopout(true)"
                  @blur="workbenchFullscreen.setPreviewPopout(false)"
                  @click="workbenchFullscreen.toggle()"
                >
                  <svg width="15" height="15" viewBox="0 0 20 20" fill="none" stroke="currentColor" stroke-width="1.65" stroke-linecap="round" stroke-linejoin="round" aria-hidden="true">
                    <path d="M3.5 7.5V5.2A1.7 1.7 0 0 1 5.2 3.5h2.3" />
                    <path d="M12.5 3.5h2.3a1.7 1.7 0 0 1 1.7 1.7v2.3" />
                    <path d="M16.5 12.5v2.3a1.7 1.7 0 0 1-1.7 1.7h-2.3" />
                    <path d="M7.5 16.5H5.2a1.7 1.7 0 0 1-1.7-1.7v-2.3" />
                  </svg>
                </button>
              </template>
              {{ t('shell.workbench.expand') }}
            </NTooltip>
          </div>
        </header>

        <!-- 2. 主体框架：左侧 RailNav + 右侧工作区 -->
        <div class="d2-body">
          <div
            v-if="isMobileSidebarOpen"
            class="mobile-nav-backdrop"
            @click="isMobileSidebarOpen = false"
          ></div>
          <aside class="d2-rail-nav" :class="{ 'mobile-open': isMobileSidebarOpen, collapsed: isRailCollapsed }">
            <div class="mobile-rail-header">
              <span>{{ t('shell.nav.mobileTitle') }}</span>
              <button type="button" class="mobile-close-btn" :aria-label="t('shell.nav.closeMenu')" @click="isMobileSidebarOpen = false">✕</button>
            </div>

            <!-- 上部：置顶 KIKO 助手座舱 + 主导航项目 -->
            <div class="rail-nav-scroll">
              <template v-if="realPlatform && assistantEntry?.agent_id">
                <div class="rail-kiko-wrap">
                  <NTooltip placement="right" :disabled="!isRailCollapsed" :delay="80" :duration="80">
                    <template #trigger>
                      <button
                        type="button"
                        class="rail-kiko-anchor"
                        :class="{ active: assistantNavActive }"
                        :aria-label="t('shell.topbar.assistantQuickOpen')"
                        @click="openAssistant()"
                      >
                        <img src="/brand/kiko-assistant-nav.svg" alt="" width="26" height="26" />
                        <span class="rail-kiko-dot" aria-hidden="true"></span>
                        <span class="rail-label">{{ t('shell.topbar.assistant') }}</span>
                      </button>
                    </template>
                    {{ t('shell.topbar.assistant') }}
                  </NTooltip>
                </div>
                <div class="rail-top-divider" aria-hidden="true"></div>
              </template>

              <nav class="nav-items-group" :aria-label="t('shell.nav.ariaMain')">
                <NTooltip
                  v-for="item in visibleRailNavItems"
                  :key="item.view"
                  placement="right"
                  :disabled="!isRailCollapsed"
                  :delay="60"
                  :duration="80"
                >
                  <template #trigger>
                    <button
                      type="button"
                      class="rail-item"
                      :class="{ active: currentView === item.view }"
                      :data-nav="item.icon"
                      :aria-label="item.label"
                      :aria-current="currentView === item.view ? 'page' : undefined"
                      @click="navigate(item.view)"
                    >
                      <span class="rail-icon" aria-hidden="true">
                        <RailNavIcon :kind="item.icon" :active="currentView === item.view" />
                      </span>
                      <span class="rail-label">{{ item.label }}</span>
                    </button>
                  </template>
                  {{ item.label }}
                </NTooltip>
              </nav>
            </div>

            <!-- 下部：工作区 MCP 接入、联系入口与账号工作区切换 -->
            <div class="rail-footer">
                <NTooltip v-if="realPlatform && currentWorkspace" placement="right" :disabled="!isRailCollapsed" :delay="60" :duration="80">
                  <template #trigger>
                    <button
                      type="button"
                      class="rail-item rail-mcp-btn"
                      :class="{ active: showWorkspaceMcp }"
                      data-nav="mcp"
                      aria-haspopup="dialog"
                      :aria-expanded="showWorkspaceMcp"
                      :aria-label="t('shell.topbar.mcpAria', { workspace: currentWorkspace.name })"
                      data-testid="rail-workspace-mcp-trigger"
                      @click="openWorkspaceMcpDrawer"
                    >
                      <span class="rail-icon" aria-hidden="true">
                        <RailNavIcon kind="mcp" :active="showWorkspaceMcp" />
                      </span>
                      <span class="rail-label">{{ t('shell.topbar.mcpAction') }}</span>
                    </button>
                  </template>
                  {{ t('shell.topbar.mcpTitle', { workspace: currentWorkspace.name }) }}
                </NTooltip>
                <NTooltip v-if="hasSiteContactInfo" placement="right" :disabled="!isRailCollapsed" :delay="60" :duration="80">
                  <template #trigger>
                    <button
                      type="button"
                      class="rail-item rail-community-btn"
                      data-nav="community"
                      :aria-label="t('shell.siteContact.entryLabel')"
                      data-testid="rail-site-contact-trigger"
                      @click="openSiteContactModal"
                    >
                      <span class="rail-icon" aria-hidden="true">
                        <RailNavIcon kind="community" />
                      </span>
                      <span class="rail-label">{{ t('shell.siteContact.entryLabel') }}</span>
                    </button>
                  </template>
                  {{ t('shell.siteContact.entryLabel') }}
                </NTooltip>
                <NPopover
                  v-if="shellStatus === 'ready' && currentUser && currentWorkspace"
                  v-model:show="showAccountPopover"
                  trigger="click"
                  :placement="isMobileViewport ? 'top-start' : 'right-end'"
                  :show-arrow="false"
                  raw
                >
                  <template #trigger>
                    <button
                      type="button"
                      class="unified-account-card"
                      :aria-label="`${currentWorkspace.name} · ${currentUser.name}`"
                    >
                      <NTooltip placement="right" :disabled="!isRailCollapsed || showAccountPopover" :delay="80" :duration="80">
                        <template #trigger>
                          <span class="account-avatar-slot">
                            <span class="user-avatar-circle">{{ currentUser.name.slice(0, 1) }}</span>
                          </span>
                        </template>
                        {{ currentWorkspace.name }} · {{ currentUser.name }}
                      </NTooltip>
                      <div class="account-meta">
                        <div class="ws-row">
                          <span class="ws-title" :title="currentWorkspace.name">{{ currentWorkspace.name }}</span>
                          <span class="caret-icon">⌄</span>
                        </div>
                        <span class="user-role-label" :title="`${currentUser.name} · ${workspaceRoleLabel(currentWorkspace.role)}`">
                          {{ currentUser.name }} · {{ workspaceRoleLabel(currentWorkspace.role) }}
                        </span>
                      </div>
                    </button>
                  </template>

                  <!-- 点击弹出的统一组织与个人设置 Popover -->
                  <div class="account-popover-menu">
                    <section class="popover-workspaces" :aria-label="t('shell.account.switchWorkspace')">
                      <div class="popover-workspaces-header">
                        <span class="popover-section-label">{{ t('shell.account.switchWorkspace') }}</span>
                        <button
                          v-if="realPlatform"
                          type="button"
                          class="popover-workspace-create"
                          :aria-label="t('shell.account.createWorkspace')"
                          :title="t('shell.account.createWorkspace')"
                          @click="runWithUnsavedGuard(() => { showCreateWorkspace = true; showAccountPopover = false })"
                        >
                          <svg width="16" height="16" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2" stroke-linecap="round" aria-hidden="true"><path d="M12 5v14M5 12h14"/></svg>
                        </button>
                      </div>
                      <div class="workspace-list">
                        <button
                          v-for="ws in workspaces"
                          :key="ws.id"
                          type="button"
                          class="ws-item-choice ws-item-choice--btn"
                          :class="{ selected: ws.id === activeWorkspaceId }"
                          :aria-current="ws.id === activeWorkspaceId ? 'true' : undefined"
                          @click="requestSwitchWorkspace(ws.id)"
                        >
                          <span class="ws-item-info"><strong :title="ws.name">{{ ws.name }}</strong></span>
                          <span v-if="ws.id === activeWorkspaceId" class="check-mark" aria-hidden="true">✓</span>
                        </button>
                      </div>
                    </section>

                    <div class="popover-divider" aria-hidden="true"></div>

                    <div class="popover-lang-row">
                      <span class="popover-section-label">{{ t('common.lang.label') }}</span>
                      <LanguageSwitcher variant="menu" />
                    </div>

                    <div class="popover-divider" aria-hidden="true"></div>

                    <div class="popover-nav-list" role="group" :aria-label="t('shell.account.actionsAria')">
                      <button v-if="realPlatform" type="button" class="pop-nav-item pop-nav-item--btn" data-testid="account-security-trigger" @click="openAccountSecurityModal">{{ t('shell.account.accountSecurity') }}</button>
                      <button type="button" class="pop-nav-item pop-nav-item--btn" @click="navigate('settings')">{{ t('shell.account.workspaceSettings') }}</button>
                      <button v-if="canOpenPlatformAdmin" type="button" class="pop-nav-item pop-nav-item--btn" @click="navigate('platform-admin')">{{ t('shell.nav.platformAdmin') }}</button>
                      <button v-if="realPlatform" type="button" class="pop-nav-item pop-nav-item--btn" @click="navigate('credits')">{{ t('shell.nav.credits') }}</button>
                      <a :href="docsUrl()" class="pop-nav-item pop-nav-item--link" target="_blank" rel="noopener noreferrer" @click="showAccountPopover = false">{{ t('common.links.docs') }}</a>
                      <a :href="blogUrl()" class="pop-nav-item pop-nav-item--link" target="_blank" rel="noopener noreferrer" @click="showAccountPopover = false">{{ t('common.links.blog') }}</a>
                      <a
                        v-for="doc in allPublicLegalDocuments"
                        :key="doc.slug"
                        :href="legalDocumentPath(doc.slug, locale)"
                        class="pop-nav-item pop-nav-item--link"
                        target="_blank"
                        rel="noopener noreferrer"
                        :data-testid="`account-legal-${doc.slug}`"
                        @click="showAccountPopover = false"
                      >{{ localizedLegalTitle(doc, locale) }}</a>
                      <button v-if="hasSiteContactInfo" type="button" class="pop-nav-item pop-nav-item--btn" data-testid="account-site-contact-trigger" @click="openSiteContactModal">{{ t('shell.siteContact.entryLabel') }}</button>
                      <button
                        type="button"
                        class="pop-nav-item pop-nav-item--btn pop-nav-item--danger"
                        :disabled="isLoggingOut"
                        @click="requestLogout"
                      >
                        <span>{{ isLoggingOut ? t('shell.account.loggingOut') : t('shell.account.logout') }}</span>
                      </button>
                    </div>
                  </div>
                </NPopover>
                <NTooltip v-else-if="shellStatus === 'error'" placement="right" :disabled="!isRailCollapsed" :delay="80" :duration="80">
                  <template #trigger>
                    <button
                      type="button"
                      class="unified-account-card unified-account-card--error"
                      :aria-label="t('shell.account.loadErrorAria')"
                      @click="bootstrapShell()"
                    >
                      <span class="account-avatar-slot">
                        <span class="user-avatar-circle user-avatar-circle--error">!</span>
                      </span>
                      <div class="account-meta">
                        <span class="ws-title">{{ t('shell.account.loadErrorTitle') }}</span>
                        <span class="user-role-label">{{ t('shell.account.loadErrorRetry') }}</span>
                      </div>
                    </button>
                  </template>
                  {{ t('shell.account.loadErrorTooltip') }}
                </NTooltip>
                <div v-else class="unified-account-card unified-account-card--loading">
                  <NSkeleton circle size="small" style="width: 28px; height: 28px; flex-shrink: 0;" />
                  <div class="account-meta" style="gap: 4px;">
                    <NSkeleton text style="width: 80%; height: 12px;" />
                    <NSkeleton text style="width: 60%; height: 12px;" />
                  </div>
                </div>
            </div>
          </aside>

          <!-- 3. 内容区容器（浅瓷白底壳上的极细描边悬浮工作台） -->
          <main
            class="d2-main-content"
            :class="{
              'is-chat-sheet': currentView === 'chat' && shellStatus === 'ready' && !!currentWorkspace,
              'is-immersive-home': isImmersiveHome,
              'is-workbench-fullscreen': isWorkbenchFullscreen,
              'is-popout-preview': isWorkbenchPopoutPreview && !isWorkbenchFullscreen
            }"
          >
            <div
              v-if="isWorkbenchFullscreen && currentView !== 'chat'"
              class="workbench-fullscreen-bar"
              role="region"
              :aria-label="t('shell.workbench.fullscreenBarAria')"
            >
              <div class="workbench-fullscreen-meta">
                <img :src="brandMarkSrc" class="workbench-fullscreen-mark" alt="" aria-hidden="true" />
                <strong>{{ d2ViewTitleMap[currentView] || t('shell.title.console') }}</strong>
                <span v-if="currentWorkspace" class="workbench-fullscreen-ws">{{ currentWorkspace.name }}</span>
              </div>
              <button
                type="button"
                class="workbench-exit-btn"
                :aria-label="t('shell.workbench.exit')"
                :title="t('shell.workbench.exitHint')"
                data-testid="workbench-fullscreen-exit"
                @click="workbenchFullscreen.setFullscreen(false)"
              >
                <svg width="15" height="15" viewBox="0 0 20 20" fill="none" stroke="currentColor" stroke-width="1.65" stroke-linecap="round" stroke-linejoin="round" aria-hidden="true">
                  <path d="M7.5 3.5v2.3a1.7 1.7 0 0 1-1.7 1.7H3.5" />
                  <path d="M16.5 7.5h-2.3a1.7 1.7 0 0 1-1.7-1.7V3.5" />
                  <path d="M12.5 16.5v-2.3a1.7 1.7 0 0 1 1.7-1.7h2.3" />
                  <path d="M3.5 12.5h2.3a1.7 1.7 0 0 1 1.7 1.7v2.3" />
                </svg>
                <span>{{ t('shell.workbench.exitShort') }}</span>
              </button>
            </div>
            <NAlert v-if="shellError && shellStatus === 'ready'" type="error">{{ shellError }}</NAlert>
            <div v-if="shellStatus === 'loading'" class="shell-loading-skeleton">
              <div class="shell-sk-header">
                <div style="display: flex; flex-direction: column; gap: 6px; width: 280px;">
                  <NSkeleton text style="width: 60%; height: 24px;" />
                  <NSkeleton text style="width: 100%; height: 14px;" />
                </div>
                <NSkeleton style="width: 120px; height: 30px; border-radius: 6px;" />
              </div>
              <NSkeleton style="width: 100%; height: 76px; border-radius: 8px;" />
              <div class="shell-sk-grid">
                <NSkeleton v-for="n in 3" :key="'sh-sk-' + n" style="height: 140px; border-radius: 8px;" />
              </div>
            </div>
            <div v-else-if="shellStatus === 'error'" style="max-width: 560px; margin: 48px auto;">
              <NAlert type="error" :title="t('shell.bootstrap.errorTitle')">
                <p style="margin: 6px 0 12px 0;">{{ shellError }}</p>
                <NButton size="small" type="primary" @click="bootstrapShell()">{{ t('shell.bootstrap.reload') }}</NButton>
              </NAlert>
            </div>
            <div v-else-if="!currentWorkspace" style="max-width: 560px; margin: 48px auto;">
              <h2>{{ t('shell.workspace.welcome', { name: currentUser?.name ?? '' }) }}</h2><p>{{ t('shell.workspace.emptyDesc') }}</p>
              <NButton type="primary" @click="showCreateWorkspace = true">{{ t('shell.account.createWorkspace') }}</NButton>
              <NButton quaternary @click="performLogout">{{ t('shell.account.logout') }}</NButton>
            </div>
            <template v-else>
              <HomeDashboard
                v-if="currentView === 'home'"
                :key="'home-' + activeWorkspaceId"
                @navigate="navigate"
                @open-approval="openApproval"
              />
              <PlatformConversationsView v-else-if="realPlatform && currentView === 'chat'" :key="'manager-chat-' + currentUser?.id + '-' + activeWorkspaceId" :account-id="currentUser?.id" :selected-employee-id="targetEmployeeId" :selected-conversation-id="subParam" :assistant-entry="assistantEntry" :can-configure-models="['owner', 'admin'].includes(currentWorkspace.role)" :can-trace="canTrace" @configure-models="navigate('resources', 'models')" :assistant-open-request="assistantOpenRequest" :assistant-demo="assistantDemo" @select-conversation="c => navigate('chat', c.id, c.agent_id)" @select-employee="syncChatEmployee" @navigate="navigate" @demo-consumed="key => { if (assistantDemo?.key === key) assistantDemo = undefined }" />
              <ConversationsView
                v-else-if="currentView === 'chat'"
                :key="'chat-' + activeWorkspaceId"
                :selected-employee-id="targetEmployeeId"
                @navigate="navigate"
              />
              <MarketHomeView
                v-else-if="realPlatform && currentView === 'market'"
                :key="'market-home-' + (currentUser?.id || '') + '-' + activeWorkspaceId"
                :guest="false"
                :initial-section="pendingHomeSection"
                :user="currentUser"
                :workspaces="workspaces"
                :current-workspace="currentWorkspace"
                :assistant-agent-id="assistantEntry?.agent_id"
                :assistant-cards="assistantEntry?.cards"
                :platform-admin="currentUser?.isPlatformAdmin === true"
                :pending-approvals="pendingApprovalsCount"
                @open-plaza="openSignedInPlaza"
                @navigate="navigate"
                @open-template="openTemplateFromHome"
                @open-assistant="openAssistantWithDraft"
                @assistant-demo="openAssistantDemo"
                @switch-workspace="requestSwitchWorkspace"
                @open-account-security="openAccountSecurityModal"
                @logout="requestLogout"
                @theme-change="setWorkbenchTheme($event)"
              />
              <EmployeePlazaView
                v-else-if="realPlatform && currentView === 'plaza'"
                :key="'employee-plaza-' + (currentUser?.id || '') + '-' + activeWorkspaceId"
                :guest="false"
                :user="currentUser"
                :workspaces="workspaces"
                :current-workspace="currentWorkspace"
                :assistant-agent-id="assistantEntry?.agent_id"
                :platform-admin="currentUser?.isPlatformAdmin === true"
                :pending-approvals="pendingApprovalsCount"
                @go-home="openSignedInHome"
                @navigate="navigate"
                @open-template="openTemplateFromHome"
                @open-assistant="openAssistantWithDraft"
                @switch-workspace="requestSwitchWorkspace"
                @open-account-security="openAccountSecurityModal"
                @logout="requestLogout"
                @theme-change="setWorkbenchTheme($event)"
              />
              <AgentMarketView v-else-if="realPlatform && currentView === 'templates'" :key="'templates-' + (currentUser?.id || '') + '-' + activeWorkspaceId" :initial-tab="subParam" :launch="templateLaunch" :platform-admin="currentUser?.isPlatformAdmin===true" :assistant-agent-id="assistantEntry?.agent_id" :assistant-cards="assistantEntry?.cards" :onboarding-collapsed="assistantEntry?.onboarding_collapsed" :onboarding-reset-version="assistantEntry?.onboarding_reset_version" @onboarding-collapsed="handleOnboardingCollapsed" @assistant-demo="openAssistant" @open-assistant="openAssistant()" @navigate="navigate"/>
              <MyCreditsView v-else-if="realPlatform && currentView === 'credits' && currentUser" :key="currentUser.id" :account-id="currentUser.id" />
              <WorkforceView
                v-else-if="currentView === 'employees'"
                :key="'emp-' + activeWorkspaceId"
                :initial-tab="subParam"
                :selected-employee-id="targetEmployeeId"
                @navigate="navigate"
              />
              <TaskDetailPanel v-else-if="realPlatform && currentView === 'tasks' && currentUser?.isPlatformAdmin && crossWorkspaceTask && targetTaskId"
                :key="crossWorkspaceTask + ':' + targetTaskId" :workspace-id="crossWorkspaceTask" :task-id="targetTaskId"
                presentation="page" @close="navigate('tasks')" @open-project="id => navigate('projects', 'overview', id, 'project')" />
              <PlatformProjectsView
                v-else-if="realPlatform && currentView === 'projects'"
                :key="'projects-' + activeWorkspaceId"
                :workspace="activeWorkspaceId"
                :selected-project-id="targetProjectId"
                :initial-tab="subParam"
                :can-manage-workspace="['owner', 'admin'].includes(currentWorkspace.role)"
                :can-trace="canTrace"
                :assistant-agent-id="assistantEntry?.agent_id"
                @navigate="navigate"
                @select-project="(id, tab) => { targetProjectId = id; subParam = tab === 'overview' ? undefined : tab; syncUrlHash(true); }"
                @chat-with-project="proj => openAssistantWithDraft(`[${proj.name}] `)"
              />
              <NAlert v-else-if="currentView === 'projects'" type="info" :title="t('projects.error.backendRequiredTitle')">
                {{ t('projects.error.backendRequiredBody') }}
              </NAlert>
              <PlatformChannelsView
                v-else-if="realPlatform && currentView === 'channels'"
                :key="'channels-' + activeWorkspaceId"
                :workspace="activeWorkspaceId"
                @navigate="navigate"
                @super-agent-activated="() => { assistantRefreshSeq++; }"
              />
              <NAlert v-else-if="currentView === 'channels'" type="info" :title="t('channels.workspace.backendRequiredTitle')">
                {{ t('channels.workspace.backendRequiredBody') }}
              </NAlert>
              <TasksAndCollaborationView v-else-if="realPlatform && currentView === 'tasks'" :key="'tasks-' + activeWorkspaceId"
                :workspace="activeWorkspaceId" :can-trace="canTrace" :trace-target="targetTrace" :initial-tab="subParam"
                :selected-task-id="targetTaskId" :selected-approval-id="targetApprovalId"
                :selected-employee-id="targetEmployeeId" @count="updateHumanCount" @navigate="navigate" />
              <NAlert v-else-if="currentView === 'tasks'" type="info" :title="t('shell.bootstrap.tasksNeedBackendTitle')">
                {{ t('shell.bootstrap.tasksNeedBackendBody') }}
              </NAlert>
              <ResourcesView
                :platform-admin="currentUser?.isPlatformAdmin === true"
                v-else-if="currentView === 'resources'"
                :key="'res-' + activeWorkspaceId"
                :initial-tab="subParam"
                :target-id="targetResourceId"
                @navigate="navigate"
              />
              <SettingsView
                v-else-if="currentView === 'settings'"
                :key="'set-' + activeWorkspaceId"
                :initial-tab="subParam"
                :workspace-id="activeWorkspaceId"
                :user="currentUser"
                @open-workspace-mcp="showWorkspaceMcp = true"
                @tab-changed="tab => { subParam = tab === 'workspace' ? undefined : tab; syncUrlHash() }"
                @renamed="ws => { workspaces = workspaces.map(w => w.id === ws.id ? workspaceFromWire(ws) : w) }"
              />
              <PlatformAdminView
                v-else-if="canOpenPlatformAdmin && currentView === 'platform-admin'"
                :key="'platform-admin-' + currentUser?.id"
                :initial-section="subParam"
                @section-changed="section => { subParam = section === 'users' ? undefined : section; syncUrlHash() }"
              />
            </template>
          </main>
        </div>

        <WorkspaceMcpDrawer v-if="showWorkspaceMcp && currentWorkspace" :key="currentWorkspace.id" :workspace-id="currentWorkspace.id" :workspace-name="currentWorkspace.name" :can-manage="['owner','admin'].includes(currentWorkspace.role)" @close="showWorkspaceMcp = false" />
        <NModal v-model:show="showCreateWorkspace" preset="card" :title="t('shell.account.createWorkspace')" style="width: min(460px, 94vw)">
          <NInput v-model:value="newWorkspaceName" maxlength="100" :placeholder="t('shell.workspace.namePlaceholder')" />
          <NAlert v-if="workspaceCreateError" type="error">{{ workspaceCreateError }}</NAlert>
          <template #footer><NButton type="primary" :loading="creatingWorkspace" :disabled="!newWorkspaceName.trim()" @click="createWorkspace">{{ t('shell.workspace.createSubmit') }}</NButton></template>
        </NModal>
        <!-- 全局统一未保存草稿离开守卫弹窗 -->
        <NModal v-model:show="showShellUnsavedModal" preset="card" :title="t('shell.unsaved.title')" style="width: min(480px, 94vw);">
          <div>
            <p style="margin-bottom: 12px; color: var(--id-text-secondary); line-height: 1.6;">
              {{ getUnsavedDraftBody() }}
            </p>
          </div>
          <template #footer>
            <div style="display: flex; justify-content: flex-end; gap: 8px; flex-wrap: wrap;">
              <NButton @click="cancelShellLeave">{{ t('shell.unsaved.cancel') }}</NButton>
              <NButton type="error" secondary @click="discardAndContinueLeave">{{ t('shell.unsaved.discard') }}</NButton>
              <NButton type="primary" :loading="shellSavingLeave" @click="saveAndContinueLeave">{{ t('shell.unsaved.save') }}</NButton>
            </div>
          </template>
        </NModal>
        <SiteContactModal v-model:show="showSiteContactModal" :theme="homeTheme" />
        <AccountSecurityModal
          v-if="realPlatform"
          :show="showAccountSecurityModal"
          :user="currentUser"
          :initial-notice="accountSecurityInitialNotice"
          :initial-error="accountSecurityInitialError"
          @update:show="handleAccountSecurityShowChange"
          @user-updated="u => { currentUser = u; }"
        />
      </div>
    </NMessageProvider>
    </NDialogProvider>
  </NConfigProvider>
</template>

<style scoped>
.d2-shell {
  min-height: 100vh;
  display: flex;
  flex-direction: column;
  background: var(--id-bg-canvas);
  color: var(--id-text-primary);
  font-family: var(--id-font-sans);
}

/* 顶栏：融入暖瓷白底壳 + 中央全能指令舱 */
.d2-topbar {
  height: 58px;
  background: var(--id-bg-canvas);
  display: flex;
  justify-content: space-between;
  align-items: center;
  padding: 0 18px;
  gap: 16px;
  position: sticky;
  top: 0;
  z-index: 100;
}
.topbar-left {
  display: flex;
  align-items: center;
  gap: 14px;
}
.mobile-menu-btn {
  display: none;
  align-items: center;
  justify-content: center;
  width: 32px;
  height: 32px;
  border-radius: var(--id-radius-md);
  border: 1px solid var(--id-border-subtle);
  background: var(--id-bg-surface);
  color: var(--id-text-secondary);
  cursor: pointer;
  flex-shrink: 0;
  transition: background-color 0.15s ease, color 0.15s ease, border-color 0.15s ease;
}
.mobile-menu-btn:hover {
  background: var(--id-bg-muted);
  color: var(--id-text-primary);
  border-color: var(--id-border-strong);
}
.mobile-menu-btn:focus-visible {
  outline: none;
  box-shadow: var(--id-focus-ring);
}
.mobile-rail-header {
  display: none;
  align-items: center;
  justify-content: space-between;
  padding: 2px 4px 10px 4px;
  margin-bottom: 8px;
  border-bottom: 1px solid var(--id-border-subtle);
  font-size: 13px;
  font-weight: 600;
  color: var(--id-text-primary);
}
.mobile-close-btn {
  width: 28px;
  height: 28px;
  border-radius: var(--id-radius-md);
  border: 1px solid var(--id-border-subtle);
  background: var(--id-bg-muted);
  color: var(--id-text-secondary);
  cursor: pointer;
  display: inline-flex;
  align-items: center;
  justify-content: center;
  font-size: 13px;
}
.mobile-close-btn:hover {
  color: var(--id-text-primary);
  border-color: var(--id-border-strong);
}
.mobile-nav-backdrop {
  display: none;
}
.brand-logo {
  display: inline-flex;
  align-items: center;
  gap: 10px;
  padding: 4px 6px 4px 2px;
  border-radius: 10px;
  cursor: pointer;
  user-select: none;
  flex-shrink: 0;
  transition: opacity 150ms ease;
}
.brand-logo-mark {
  height: 26px;
  width: 31.5px;
  display: block;
  object-fit: contain;
  flex-shrink: 0;
  transition: transform 180ms cubic-bezier(0.22, 1, 0.36, 1);
}
.brand-logo:hover .brand-logo-mark {
  transform: translateY(-0.5px);
}
.brand-wordmark {
  display: flex;
  flex-direction: column;
  justify-content: center;
  gap: 2.5px;
  min-width: 0;
}
.brand-kiko-text {
  font-size: 14.5px;
  font-weight: 800;
  letter-spacing: 0.11em;
  line-height: 1.02;
  color: #141413;
}
.platform-tag {
  display: block;
  font-size: 11px;
  font-weight: 500;
  letter-spacing: 0.02em;
  line-height: 1.15;
  background: transparent;
  color: var(--id-text-muted);
  padding: 0;
  margin: 0;
  white-space: nowrap;
  transition: color 150ms ease;
}
.brand-logo:hover .platform-tag {
  color: var(--id-text-secondary);
}

.topbar-center {
  flex: 1;
  min-width: 0;
  max-width: 650px;
  display: flex;
  justify-content: center;
}
.omnibar-shell {
  width: 100%;
  height: 38px;
  background: var(--id-bg-surface);
  border: 1px solid rgba(24, 23, 21, 0.10);
  border-radius: var(--id-radius-pill);
  box-shadow: 0 1px 3px rgba(24, 23, 21, 0.035);
  display: flex;
  align-items: center;
  padding-block: 3px;
  padding-inline: 10px 4px;
  gap: 6px;
  transition: border-color 160ms cubic-bezier(0.22, 1, 0.36, 1), box-shadow 160ms cubic-bezier(0.22, 1, 0.36, 1);
}
.omnibar-shell:focus-within {
  border-color: var(--id-accent-primary-border);
  box-shadow: 0 0 0 3px var(--id-accent-primary-soft), 0 2px 8px rgba(24, 23, 21, 0.05);
}
.global-search {
  flex: 1;
  min-width: 0;
}
.global-search :deep(.n-input) {
  background: transparent !important;
  border: none !important;
  --n-border: none !important;
  --n-border-hover: none !important;
  --n-border-focus: none !important;
  --n-box-shadow-focus: none !important;
  --n-color: transparent !important;
  --n-color-focus: transparent !important;
}
.search-prefix-icon {
  color: var(--id-text-muted);
  flex-shrink: 0;
}
.search-kbd {
  font-family: var(--id-font-mono);
  font-size: 11px;
  line-height: 1.1;
  color: var(--id-text-muted);
  background: #F5F4F0;
  border: 1px solid var(--id-border-subtle);
  border-radius: 5px;
  padding: 2px 6px;
  user-select: none;
}
.search-group-label { padding: 6px 8px; font-size: 12px; font-weight: 600; color: var(--id-text-secondary); }
.search-popover-list {
  display: flex;
  flex-direction: column;
  gap: 2px;
  max-height: min(320px, 60vh);
  overflow-y: auto;
}
.search-empty-hint {
  padding: 12px 10px;
  text-align: center;
  font-size: 13px;
  color: var(--id-text-muted);
}

.topbar-right {
  display: flex;
  align-items: center;
  gap: 8px;
  flex-shrink: 0;
}
.assistant-pill-btn {
  display: inline-flex;
  align-items: center;
  gap: 7px;
  height: 32px;
  padding-block: 0;
  padding-inline: 5px 13px;
  border-radius: 999px;
  border: none;
  background: linear-gradient(135deg, #10B981 0%, #059669 100%);
  color: #FFFFFF;
  cursor: pointer;
  white-space: nowrap;
  flex-shrink: 0;
  box-shadow: 0 2px 8px rgba(16, 185, 129, 0.28);
  transition: transform 0.15s ease, box-shadow 0.15s ease, filter 0.15s ease;
}
.assistant-pill-btn:hover {
  filter: brightness(1.03);
  box-shadow: 0 3px 12px rgba(16, 185, 129, 0.36);
}
.assistant-pill-btn:focus-visible {
  outline: none;
  box-shadow: 0 0 0 2px #FFFFFF, 0 0 0 4px #10B981;
}
.assistant-pill-btn.is-active {
  box-shadow: 0 0 0 2px rgba(16, 185, 129, 0.28), 0 3px 12px rgba(5, 150, 105, 0.36);
}
.assistant-pill-icon {
  width: 24px;
  height: 24px;
  border-radius: 50%;
  display: inline-flex;
  align-items: center;
  justify-content: center;
  background: #FFFFFF;
  flex-shrink: 0;
}
.assistant-pill-text {
  font-size: 12.5px;
  font-weight: 600;
  line-height: 1;
}
.assistant-pill-sub {
  font-size: 11px;
  font-weight: 500;
  color: #D1FAE5;
  line-height: 1;
}
.reminder-pill-btn {
  display: inline-flex;
  align-items: center;
  gap: 7px;
  height: 34px;
  background: var(--id-bg-surface);
  border: 1px solid #DFDDD6;
  padding: 0 12px;
  border-radius: 999px;
  cursor: pointer;
  box-shadow: 0 1px 2px rgba(28, 25, 23, 0.03);
  transition: background-color 0.15s ease, border-color 0.15s ease, box-shadow 0.15s ease;
}
.reminder-pill-btn:hover {
  background: var(--id-bg-subtle);
  border-color: var(--id-border-strong);
}
.reminder-pill-btn:focus-visible {
  outline: none;
  box-shadow: var(--id-focus-ring);
}
.reminder-pill-btn.has-pending {
  padding-block: 0;
  padding-inline: 12px 8px;
  background: linear-gradient(135deg, #FFFBEB 0%, #FEF3C7 100%);
  border-color: #F59E0B;
  box-shadow: 0 2px 8px rgba(245, 158, 11, 0.16);
}
.reminder-pill-btn.has-pending:hover {
  background: linear-gradient(135deg, #FEF3C7 0%, #FDE68A 100%);
}
.reminder-dot {
  width: 7px;
  height: 7px;
  border-radius: 50%;
  background: #F59E0B;
  box-shadow: 0 0 0 3px rgba(245, 158, 11, 0.22);
  flex-shrink: 0;
}
.bell-icon {
  display: inline-flex;
  align-items: center;
  color: var(--id-text-muted);
}
.reminder-text {
  font-size: 12.5px;
  font-weight: 500;
  color: var(--id-text-secondary);
}
.reminder-pill-btn.has-pending .reminder-text {
  color: #92400E;
  font-weight: 600;
}
.badge-count {
  background: #F59E0B;
  color: #FFFFFF;
  font-size: 11px;
  font-weight: 700;
  line-height: 1.2;
  padding: 1px 6px;
  border-radius: 999px;
  font-family: var(--id-font-mono);
}
.tabular-num {
  font-variant-numeric: tabular-nums;
}
.workbench-theme-btn {
  display: inline-flex;
  align-items: center;
  justify-content: center;
  width: 30px;
  height: 30px;
  padding: 0;
  border-radius: 999px;
  border: 1px solid var(--id-border-subtle);
  background: var(--id-bg-surface);
  color: var(--id-text-secondary);
  cursor: pointer;
  flex-shrink: 0;
  transition: background-color 150ms ease, border-color 150ms ease, color 150ms ease, box-shadow 150ms ease, transform 120ms ease;
}
.workbench-theme-btn:hover {
  background: var(--id-bg-muted);
  border-color: var(--id-border-strong);
  color: var(--id-text-primary);
}
.workbench-theme-btn:active {
  transform: scale(0.95);
}
.workbench-theme-btn:focus-visible {
  outline: none;
  box-shadow: var(--id-focus-ring);
}
.workbench-popout-btn {
  display: inline-flex;
  align-items: center;
  justify-content: center;
  width: 32px;
  height: 32px;
  padding: 0;
  border-radius: 9px;
  border: 1px solid transparent;
  background: transparent;
  color: var(--id-text-muted);
  cursor: pointer;
  flex-shrink: 0;
  transition: background-color 150ms ease, border-color 150ms ease, color 150ms ease, box-shadow 150ms ease, transform 120ms ease;
}
.workbench-popout-btn:hover {
  background: var(--id-bg-surface);
  border-color: rgba(28, 25, 23, 0.11);
  color: var(--id-text-primary);
  box-shadow: 0 1px 3px rgba(28, 25, 23, 0.06);
}
.workbench-popout-btn:active {
  transform: scale(0.95);
}
.workbench-popout-btn:focus-visible {
  outline: none;
  box-shadow: var(--id-focus-ring);
}

/* 主体与固定折叠左侧主导航 */
.d2-body {
  display: flex;
  flex: 1;
  min-height: 0;
  padding-block: 2px 16px;
  padding-inline: 8px 16px;
  gap: 10px;
}
.d2-rail-nav {
  width: 60px;
  background: transparent;
  display: flex;
  flex-direction: column;
  justify-content: space-between;
  padding: 6px 0 4px;
  flex-shrink: 0;
  position: sticky;
  top: 58px;
  height: calc(100vh - 76px);
  height: calc(100dvh - 76px);
  align-self: flex-start;
  overflow: visible;
  z-index: 50;
}
.rail-nav-scroll {
  flex: 1;
  min-height: 0;
  overflow-y: auto;
  overflow-x: hidden;
  display: flex;
  flex-direction: column;
  align-items: center;
}
.rail-kiko-wrap {
  display: flex;
  justify-content: center;
  width: 100%;
}
.rail-kiko-anchor {
  appearance: none;
  width: 42px;
  height: 42px;
  border-radius: 13px;
  background: linear-gradient(145deg, #ECFDF5 0%, #D1FAE5 100%);
  border: 1.5px solid #34D399;
  box-shadow:
    0 4px 12px -2px rgba(16, 185, 129, 0.2),
    0 1px 3px rgba(16, 185, 129, 0.12),
    inset 0 1px 0 rgba(255, 255, 255, 0.85);
  display: inline-flex;
  align-items: center;
  justify-content: center;
  position: relative;
  cursor: pointer;
  padding: 0;
  color: #065F46;
  transition:
    transform 180ms cubic-bezier(0.22, 1, 0.36, 1),
    box-shadow 180ms cubic-bezier(0.22, 1, 0.36, 1),
    border-color 180ms ease;
}
.rail-kiko-anchor:hover {
  transform: translateY(-1px) scale(1.02);
  box-shadow:
    0 6px 16px -3px rgba(16, 185, 129, 0.28),
    0 2px 4px rgba(16, 185, 129, 0.14),
    inset 0 1px 0 rgba(255, 255, 255, 0.92);
}
.rail-kiko-anchor:active {
  transform: scale(0.96);
}
.rail-kiko-anchor.active {
  border-color: #059669;
  box-shadow:
    0 0 0 2.5px rgba(16, 185, 129, 0.22),
    0 5px 15px -2px rgba(16, 185, 129, 0.26),
    inset 0 1px 0 rgba(255, 255, 255, 0.9);
}
.rail-kiko-anchor:focus-visible {
  outline: none;
  box-shadow: var(--id-focus-ring);
}
.rail-kiko-dot {
  position: absolute;
  inset-inline-end: -2px;
  top: -2px;
  width: 9px;
  height: 9px;
  border-radius: 50%;
  background: #10B981;
  border: 2px solid var(--id-bg-canvas);
}
.rail-top-divider {
  width: 24px;
  height: 1px;
  background: linear-gradient(90deg, transparent 0%, rgba(28, 25, 23, 0.15) 50%, transparent 100%);
  margin: 10px 0;
  flex-shrink: 0;
}
.d2-rail-nav.collapsed {
  width: 58px;
}
.d2-rail-nav.collapsed .nav-items-group {
  width: 48px;
  padding: 4px;
  gap: 3px;
  border-radius: 16px;
  background: linear-gradient(180deg, rgba(255, 255, 255, 0.74) 0%, rgba(250, 249, 245, 0.56) 100%);
  border: 1px solid rgba(28, 25, 23, 0.075);
  box-shadow:
    0 4px 16px -6px rgba(28, 25, 23, 0.08),
    0 1px 2px rgba(28, 25, 23, 0.03),
    inset 0 1px 0 rgba(255, 255, 255, 0.96);
  align-items: center;
  justify-content: center;
}
.d2-rail-nav.collapsed .rail-footer {
  display: flex;
  flex-direction: column;
  align-items: center;
  justify-content: center;
  gap: 8px;
}
.nav-items-group {
  display: flex;
  flex-direction: column;
  gap: 4px;
  width: 100%;
}
.rail-item {
  --rail-icon-vivid: 0;
  --rail-accent-pill: linear-gradient(180deg, #34D399 0%, #059669 100%);
  --rail-accent-ring: rgba(16, 185, 129, 0.34);
  --rail-accent-shadow: rgba(16, 185, 129, 0.22);
  --rail-accent-surface: #F2FDF8;
  appearance: none;
  position: relative;
  border: 1px solid transparent;
  background: transparent;
  width: 100%;
  text-align: start;
  font-family: inherit;
  display: flex;
  align-items: center;
  gap: 11px;
  padding: 8px 10px;
  border-radius: 12px;
  font-size: 13px;
  font-weight: 500;
  color: var(--id-text-secondary);
  cursor: pointer;
  transition:
    background-color 180ms cubic-bezier(0.22, 1, 0.36, 1),
    border-color 180ms cubic-bezier(0.22, 1, 0.36, 1),
    color 180ms ease,
    box-shadow 200ms cubic-bezier(0.22, 1, 0.36, 1),
    transform 160ms cubic-bezier(0.22, 1, 0.36, 1);
}
.rail-item[data-nav='market'] {
  --rail-accent-pill: linear-gradient(180deg, #43E2AF 0%, #059669 100%);
  --rail-accent-ring: rgba(16, 185, 129, 0.36);
  --rail-accent-shadow: rgba(16, 185, 129, 0.24);
  --rail-accent-surface: #EFFDF7;
}
.rail-item[data-nav='employees'] {
  --rail-accent-pill: linear-gradient(180deg, #2DD4BF 0%, #0D9488 100%);
  --rail-accent-ring: rgba(20, 184, 166, 0.36);
  --rail-accent-shadow: rgba(13, 148, 136, 0.24);
  --rail-accent-surface: #F0FDFA;
}
.rail-item[data-nav='templates'] {
  --rail-accent-pill: linear-gradient(180deg, #A78BFA 0%, #4F46E5 100%);
  --rail-accent-ring: rgba(99, 102, 241, 0.34);
  --rail-accent-shadow: rgba(99, 102, 241, 0.24);
  --rail-accent-surface: #F4F4FF;
}
.rail-item[data-nav='chat'] {
  --rail-accent-pill: linear-gradient(180deg, #38BDF8 0%, #2563EB 100%);
  --rail-accent-ring: rgba(37, 99, 235, 0.32);
  --rail-accent-shadow: rgba(37, 99, 235, 0.24);
  --rail-accent-surface: #F0F6FF;
}
.rail-item[data-nav='tasks'] {
  --rail-accent-pill: linear-gradient(180deg, #FBBF24 0%, #EA580C 100%);
  --rail-accent-ring: rgba(245, 158, 11, 0.42);
  --rail-accent-shadow: rgba(234, 88, 12, 0.22);
  --rail-accent-surface: #FFF9EC;
}
.rail-item[data-nav='resources'] {
  --rail-accent-pill: linear-gradient(180deg, #38BDF8 0%, #0284C7 100%);
  --rail-accent-ring: rgba(14, 165, 233, 0.36);
  --rail-accent-shadow: rgba(2, 132, 199, 0.24);
  --rail-accent-surface: #EFF9FF;
}
.rail-item[data-nav='settings'] {
  --rail-accent-pill: linear-gradient(180deg, #5CF2C4 0%, #334155 100%);
  --rail-accent-ring: rgba(71, 85, 105, 0.28);
  --rail-accent-shadow: rgba(51, 65, 85, 0.2);
  --rail-accent-surface: #F4F6F9;
}
.rail-item[data-nav='platform-admin'] {
  --rail-accent-pill: linear-gradient(180deg, #818CF8 0%, #3730A3 100%);
  --rail-accent-ring: rgba(79, 70, 229, 0.34);
  --rail-accent-shadow: rgba(79, 70, 229, 0.24);
  --rail-accent-surface: #F3F3FF;
}
.rail-item[data-nav='mcp'] {
  --rail-accent-pill: linear-gradient(180deg, #38BDF8 0%, #2563EB 100%);
  --rail-accent-ring: rgba(37, 99, 235, 0.32);
  --rail-accent-shadow: rgba(37, 99, 235, 0.22);
  --rail-accent-surface: #F0F6FF;
}
.rail-item[data-nav='community'] {
  --rail-accent-pill: linear-gradient(180deg, #34D399 0%, #059669 100%);
  --rail-accent-ring: rgba(16, 185, 129, 0.32);
  --rail-accent-shadow: rgba(16, 185, 129, 0.2);
  --rail-accent-surface: #EFFDF7;
}
.rail-item::before {
  content: '';
  position: absolute;
  inset-inline-start: 0;
  top: 50%;
  width: 3px;
  height: 18px;
  border-radius: 999px;
  background: var(--rail-accent-pill);
  opacity: 0;
  transform: translateY(-50%) scaleY(0.35);
  transition:
    opacity 180ms cubic-bezier(0.22, 1, 0.36, 1),
    transform 220ms cubic-bezier(0.22, 1, 0.36, 1);
  pointer-events: none;
}
.rail-item.active::before {
  opacity: 1;
  transform: translateY(-50%) scaleY(1);
}
.d2-rail-nav.collapsed .rail-item::before {
  display: none;
}
.rail-label {
  white-space: nowrap;
  overflow: hidden;
  text-overflow: ellipsis;
}
.d2-rail-nav.collapsed .rail-item,
.d2-rail-nav.collapsed .rail-kiko-anchor {
  justify-content: center;
}
.d2-rail-nav.collapsed .rail-item {
  width: 40px;
  height: 40px;
  padding: 0;
  gap: 0;
  border-radius: 12px;
}
.d2-rail-nav.collapsed .rail-label {
  display: none;
}
.rail-item:hover:not(.active) {
  --rail-icon-vivid: 1;
  background: rgba(255, 255, 255, 0.94);
  border-color: rgba(28, 25, 23, 0.08);
  color: var(--id-text-primary);
  box-shadow:
    0 3px 9px -2px rgba(28, 25, 23, 0.08),
    0 1px 2px rgba(28, 25, 23, 0.04),
    inset 0 1px 0 rgba(255, 255, 255, 0.98);
}
.rail-item:active {
  transform: scale(0.95);
}
.rail-item:focus-visible {
  --rail-icon-vivid: 1;
  outline: none;
  box-shadow: var(--id-focus-ring);
}
.rail-item.active {
  --rail-icon-vivid: 1;
  background: var(--id-bg-surface);
  border-color: rgba(24, 23, 21, 0.11);
  color: var(--id-text-primary);
  font-weight: 600;
  box-shadow:
    0 2px 8px -2px rgba(24, 23, 21, 0.09),
    0 1px 2px rgba(24, 23, 21, 0.05),
    inset 0 1px 0 #FFFFFF;
}
.rail-icon {
  display: flex;
  align-items: center;
  justify-content: center;
  width: 23px;
  height: 23px;
  flex-shrink: 0;
  transition: transform 200ms cubic-bezier(0.22, 1, 0.36, 1), filter 200ms cubic-bezier(0.22, 1, 0.36, 1);
}
.rail-item:hover .rail-icon {
  transform: translateY(-0.5px) scale(1.07);
}
.rail-item.active .rail-icon {
  transform: scale(1.03);
  filter: drop-shadow(0 2px 4px var(--rail-accent-shadow));
}
.rail-mcp-btn::before,
.rail-community-btn::before {
  display: none;
}
.d2-rail-nav.collapsed .rail-mcp-btn,
.d2-rail-nav.collapsed .rail-community-btn {
  background: rgba(255, 255, 255, 0.56);
  border-color: rgba(28, 25, 23, 0.07);
  box-shadow: 0 2px 6px -2px rgba(28, 25, 23, 0.06), inset 0 1px 0 rgba(255, 255, 255, 0.9);
}
.d2-rail-nav.collapsed .rail-mcp-btn:hover,
.d2-rail-nav.collapsed .rail-mcp-btn.active {
  background: linear-gradient(180deg, #FFFFFF 0%, var(--rail-accent-surface) 100%);
  border-color: var(--rail-accent-ring);
  box-shadow: 0 4px 12px -3px var(--rail-accent-shadow), inset 0 1px 0 #FFFFFF;
}
.d2-rail-nav.collapsed .rail-community-btn:hover {
  background: linear-gradient(180deg, #FFFFFF 0%, var(--rail-accent-surface) 100%);
  border-color: var(--rail-accent-ring);
  box-shadow: 0 4px 12px -3px rgba(16, 185, 129, 0.2), inset 0 1px 0 #FFFFFF;
}

/* 左下角整合卡片 */
.rail-footer {
  margin-top: 8px;
  padding-top: 8px;
  display: flex;
  flex-direction: column;
  gap: 6px;
  flex-shrink: 0;
}
.unified-account-card {
  appearance: none;
  width: 100%;
  text-align: start;
  font-family: inherit;
  display: flex;
  align-items: center;
  gap: 7px;
  padding: 7px 8px;
  border-radius: var(--id-radius-lg);
  background: var(--id-bg-subtle);
  border: 1px solid var(--id-border-subtle);
  cursor: pointer;
  transition: background-color 0.15s ease, border-color 0.15s ease;
}
.unified-account-card:focus-visible {
  outline: none;
  box-shadow: var(--id-focus-ring);
}
.account-avatar-slot {
  display: inline-flex;
  align-items: center;
  justify-content: center;
  flex-shrink: 0;
}
.d2-rail-nav.collapsed .unified-account-card {
  width: 36px;
  height: 36px;
  padding: 0;
  gap: 0;
  justify-content: center;
  border-radius: 50%;
  border-color: transparent;
  background: transparent;
}
.d2-rail-nav.collapsed .account-avatar-slot {
  width: 100%;
  height: 100%;
}
.d2-rail-nav.collapsed .account-meta {
  display: none;
}
.unified-account-card:hover {
  background: var(--id-bg-surface);
  border-color: var(--id-border-strong);
}
.d2-rail-nav.collapsed .unified-account-card:hover {
  background: rgba(255, 255, 255, 0.72);
  border-color: transparent;
}
.unified-account-card--error {
  width: 100%;
  text-align: left;
  font-family: inherit;
  border-color: var(--id-status-danger-border);
  background: var(--id-status-danger-soft);
}
.unified-account-card--error:hover {
  border-color: var(--id-status-danger);
  background: var(--id-status-danger-soft);
}
.d2-rail-nav.collapsed .unified-account-card--error,
.d2-rail-nav.collapsed .unified-account-card--error:hover {
  background: transparent;
  border-color: transparent;
}
.unified-account-card--loading {
  cursor: default;
}
.unified-account-card--loading:hover {
  background: var(--id-bg-subtle);
  border-color: var(--id-border-subtle);
}
.d2-rail-nav.collapsed .unified-account-card--loading:hover {
  background: transparent;
  border-color: transparent;
}
.user-avatar-circle {
  width: 28px;
  height: 28px;
  border-radius: 50%;
  background: linear-gradient(145deg, #2E2A27 0%, #141210 100%);
  color: var(--id-text-inverse);
  display: flex;
  align-items: center;
  justify-content: center;
  font-size: 12px;
  font-weight: 600;
  flex-shrink: 0;
  box-shadow: 0 0 0 2px rgba(255, 255, 255, 0.88), 0 2px 6px rgba(28, 25, 23, 0.18);
  transition: transform 180ms cubic-bezier(0.22, 1, 0.36, 1), box-shadow 180ms ease;
}
.unified-account-card:hover .user-avatar-circle {
  transform: scale(1.06);
  box-shadow: 0 0 0 2px #FFFFFF, 0 4px 10px rgba(28, 25, 23, 0.22);
}
.user-avatar-circle--error {
  background: var(--id-status-danger);
}
.account-meta {
  display: flex;
  flex-direction: column;
  min-width: 0;
  flex: 1;
}
.ws-row {
  display: flex;
  align-items: center;
  justify-content: space-between;
  gap: 4px;
}
.ws-title {
  font-size: 12px;
  font-weight: 600;
  color: var(--id-text-primary);
  overflow: hidden;
  text-overflow: ellipsis;
  white-space: nowrap;
}
.caret-icon {
  font-size: 12px;
  color: var(--id-text-muted);
  flex-shrink: 0;
}
.user-role-label {
  font-size: 12px;
  color: var(--id-text-muted);
  overflow: hidden;
  text-overflow: ellipsis;
  white-space: nowrap;
}

/* 账号与工作区浮层菜单 */
.account-popover-menu {
  width: min(276px, 84vw);
  background: var(--id-bg-surface);
  border: 1px solid var(--id-border-subtle);
  border-radius: var(--id-radius-lg);
  box-shadow: var(--id-shadow-lg);
  padding: 12px;
  display: flex;
  flex-direction: column;
  gap: 10px;
}
.popover-workspaces-header {
  display: flex;
  align-items: center;
  justify-content: space-between;
  gap: 8px;
  margin-bottom: 4px;
  padding-inline-start: 10px;
}
.popover-workspace-create {
  display: grid;
  place-items: center;
  width: 28px;
  height: 28px;
  border: 1px solid var(--id-border-subtle);
  border-radius: var(--id-radius-md);
  background: var(--id-bg-surface);
  color: var(--id-text-secondary);
  cursor: pointer;
}
.popover-workspace-create:hover {
  background: var(--id-bg-muted);
  color: var(--id-text-primary);
}
.popover-workspace-create:focus-visible {
  outline: 2px solid var(--id-accent-primary);
  outline-offset: 2px;
}

.popover-divider {
  height: 1px;
  background: var(--id-border-hairline);
  margin: 2px 0;
}
.popover-section-label {
  font-size: 12px;
  font-weight: 600;
  color: var(--id-text-muted);
}
.workspace-list {
  max-height: min(240px, 38dvh);
  overflow: auto;
  display: flex;
  flex-direction: column;
  gap: 2px;
}
.ws-item-choice {
  display: flex;
  justify-content: space-between;
  align-items: center;
  gap: 8px;
  padding: 8px 10px;
  border-radius: var(--id-radius-md);
  cursor: pointer;
  transition: background-color 0.15s ease;
}
.ws-item-choice--btn {
  appearance: none;
  border: none;
  background: transparent;
  width: 100%;
  text-align: left;
  font-family: inherit;
}
.ws-item-choice:hover {
  background: var(--id-bg-muted);
}
.ws-item-choice.selected {
  background: var(--id-bg-muted);
}
.ws-item-info {
  display: flex;
  flex-direction: column;
  min-width: 0;
}
.ws-item-info strong {
  font-size: 13px;
  font-weight: 600;
  color: var(--id-text-primary);
  overflow: hidden;
  text-overflow: ellipsis;
  white-space: nowrap;
}
.ws-item-info span {
  font-size: 12px;
  color: var(--id-text-muted);
  overflow: hidden;
  text-overflow: ellipsis;
  white-space: nowrap;
}
.check-mark {
  color: var(--id-accent-primary);
  font-weight: 700;
  flex-shrink: 0;
}

.popover-lang-row {
  display: flex;
  flex-direction: column;
  gap: 6px;
  padding: 2px 10px 4px;
}
.popover-lang-row :deep(.kiko-lang-switcher--menu) {
  width: 100%;
}

.popover-nav-list {
  display: flex;
  flex-direction: column;
  gap: 2px;
}
.pop-nav-item {
  display: flex;
  align-items: center;
  gap: 8px;
  padding: 8px 10px;
  border-radius: var(--id-radius-md);
  font-size: 13px;
  color: var(--id-text-secondary);
  cursor: pointer;
  transition: background-color 0.15s ease, color 0.15s ease;
}
.pop-nav-item--btn {
  appearance: none;
  border: none;
  background: transparent;
  width: 100%;
  text-align: left;
  font-family: inherit;
}
.pop-nav-item--link {
  text-decoration: none;
}
.pop-nav-item:hover {
  background: var(--id-bg-muted);
  color: var(--id-text-primary);
}
.pop-nav-item--danger {
  color: var(--id-status-danger);
}
.pop-nav-item--danger:hover {
  background: var(--id-status-danger-soft);
  color: var(--id-status-danger);
}

/* 右侧主视窗（暖瓷白底壳上的 Apple 级极细描边与轻盈环境浮层）与骨架屏 */
.d2-main-content {
  flex: 1;
  min-width: 0;
  background: var(--id-bg-surface);
  color: var(--id-text-primary);
  border: 1px solid rgba(24, 23, 21, 0.085);
  border-radius: 16px;
  box-shadow:
    0 10px 28px -14px rgba(24, 23, 21, 0.10),
    0 2px 6px -2px rgba(24, 23, 21, 0.045),
    0 1px 2px rgba(24, 23, 21, 0.03);
  padding: 22px 28px;
  overflow-x: hidden;
  transition: box-shadow 180ms cubic-bezier(0.22, 1, 0.36, 1), border-color 180ms cubic-bezier(0.22, 1, 0.36, 1);
}
.d2-main-content.is-chat-sheet {
  padding: 0;
  height: calc(100vh - 76px);
  height: calc(100dvh - 76px);
  min-height: 540px;
  overflow: hidden;
  display: flex;
  flex-direction: column;
  border: 1px solid rgba(24, 23, 21, 0.085);
  border-radius: 16px;
  box-shadow:
    0 10px 28px -14px rgba(24, 23, 21, 0.10),
    0 2px 6px -2px rgba(24, 23, 21, 0.045),
    0 1px 2px rgba(24, 23, 21, 0.03);
}
.d2-main-content.is-popout-preview:not(.is-workbench-fullscreen) {
  border-color: rgba(16, 185, 129, 0.55);
  box-shadow:
    0 20px 44px -12px rgba(16, 185, 129, 0.18),
    0 6px 16px -4px rgba(28, 25, 23, 0.08),
    0 1px 3px rgba(16, 185, 129, 0.12);
}
.shell-loading-skeleton {
  display: flex;
  flex-direction: column;
  gap: 20px;
  padding: 4px 0;
}
.shell-sk-header {
  display: flex;
  justify-content: space-between;
  align-items: center;
  gap: 16px;
}
.shell-sk-grid {
  display: grid;
  grid-template-columns: repeat(3, minmax(0, 1fr));
  gap: 16px;
}

/* 全局 Tabs 规范化：去重边框与高对比度中性态 */
:deep(.n-tabs.n-tabs--segment-type .n-tabs-rail) {
  background-color: var(--id-bg-muted) !important;
  padding: 3px !important;
  border-radius: var(--id-radius-md) !important;
  border: 1px solid var(--id-border-subtle) !important;
}
:deep(.n-tabs.n-tabs--segment-type .n-tabs-tab) {
  font-weight: 500 !important;
  color: var(--id-text-secondary) !important;
  transition: background-color 150ms cubic-bezier(0.22, 1, 0.36, 1), color 150ms cubic-bezier(0.22, 1, 0.36, 1), box-shadow 150ms cubic-bezier(0.22, 1, 0.36, 1) !important;
}
:deep(.n-tabs.n-tabs--segment-type .n-tabs-tab .n-tabs-tab__label) {
  color: var(--id-text-secondary) !important;
  font-weight: 500 !important;
  opacity: 1 !important;
  visibility: visible !important;
  display: inline-block !important;
}
:deep(.n-tabs.n-tabs--segment-type .n-tabs-tab.n-tabs-tab--active) {
  font-weight: 600 !important;
  color: var(--id-text-primary) !important;
  background-color: var(--id-bg-surface) !important;
  border-radius: 4px !important;
  box-shadow: var(--id-shadow-xs) !important;
}
:deep(.n-tabs.n-tabs--segment-type .n-tabs-tab.n-tabs-tab--active .n-tabs-tab__label) {
  color: var(--id-text-primary) !important;
  font-weight: 600 !important;
}
:deep(.n-tabs.n-tabs--line-type .n-tabs-tab) {
  color: var(--id-text-muted);
  font-weight: 500;
}
:deep(.n-tabs.n-tabs--line-type .n-tabs-tab:hover) {
  color: var(--id-text-primary);
}
:deep(.n-tabs.n-tabs--line-type .n-tabs-tab.n-tabs-tab--active) {
  color: var(--id-text-primary);
  font-weight: 600;
}

@media (max-width: 1120px) {
  .platform-tag {
    display: none;
  }
  .brand-logo-mark {
    width: 26px;
    height: 21.5px;
  }
  .brand-kiko-text {
    font-size: 15.5px;
    letter-spacing: 0.07em;
  }
}

@media (max-width: 960px) {
  .d2-topbar {
    padding: 0 14px;
    gap: 10px;
  }
  .mobile-menu-btn {
    display: inline-flex;
  }
  .platform-tag,
  .assistant-pill-sub {
    display: none;
  }
  .d2-body {
    padding: 2px 12px 12px;
    gap: 0;
  }
  .mobile-nav-backdrop {
    display: block;
    position: fixed;
    inset: 0;
    background: rgba(28, 25, 23, 0.35);
    z-index: 110;
  }
  .d2-rail-nav,
  .d2-rail-nav.collapsed {
    position: fixed;
    top: 0;
    inset-inline-start: 0;
    bottom: 0;
    height: 100vh;
    width: 236px;
    padding: 12px 10px;
    background: var(--id-bg-surface);
    border-inline-end: 1px solid var(--id-border-subtle);
    z-index: 120;
    transform: translateX(-100%);
    transition: transform 0.2s ease;
    box-shadow: var(--id-shadow-drawer);
  }
  :global(html[dir='rtl']) .d2-rail-nav,
  :global(html[dir='rtl']) .d2-rail-nav.collapsed {
    transform: translateX(100%);
  }
  .d2-rail-nav.mobile-open,
  :global(html[dir='rtl']) .d2-rail-nav.mobile-open {
    transform: translateX(0);
  }
  .d2-rail-nav .rail-nav-scroll,
  .d2-rail-nav.collapsed .rail-nav-scroll {
    align-items: stretch;
  }
  .d2-rail-nav .rail-kiko-wrap,
  .d2-rail-nav.collapsed .rail-kiko-wrap {
    justify-content: stretch;
  }
  .d2-rail-nav .rail-kiko-anchor,
  .d2-rail-nav.collapsed .rail-kiko-anchor {
    width: 100%;
    height: auto;
    padding: 8px 10px;
    gap: 10px;
    justify-content: flex-start;
  }
  .d2-rail-nav .rail-top-divider,
  .d2-rail-nav.collapsed .rail-top-divider {
    width: 100%;
  }
  .d2-rail-nav.collapsed .nav-items-group {
    width: 100%;
    padding: 0;
    gap: 4px;
    border: none;
    border-radius: 0;
    background: transparent;
    box-shadow: none;
    align-items: stretch;
  }
  .d2-rail-nav.collapsed .rail-footer {
    display: flex;
    align-items: stretch;
  }
  .d2-rail-nav.collapsed .rail-item {
    width: 100%;
    height: 40px;
    padding-block: 0;
    padding-inline: 14px 12px;
    gap: 11px;
    border-radius: 11px;
    justify-content: flex-start;
  }
  .d2-rail-nav.collapsed .rail-item::before {
    display: block;
    inset-inline-start: 3px;
    height: 16px;
  }
  .d2-rail-nav.collapsed .rail-mcp-btn:not(.active),
  .d2-rail-nav.collapsed .rail-community-btn {
    background: transparent;
    border-color: transparent;
  }
  .d2-rail-nav.collapsed .rail-label {
    display: inline;
  }
  .d2-rail-nav.collapsed .unified-account-card {
    width: 100%;
    height: auto;
    padding: 8px 10px;
    gap: 10px;
    justify-content: flex-start;
    border-radius: var(--id-radius-lg);
    border-color: var(--id-border-subtle);
    background: var(--id-bg-subtle);
  }
  .d2-rail-nav.collapsed .account-avatar-slot {
    width: auto;
    height: auto;
  }
  .d2-rail-nav.collapsed .account-meta {
    display: flex;
  }
  .mobile-rail-header {
    display: flex;
  }
  .d2-main-content {
    padding: 16px;
    border-radius: 14px;
  }
  .d2-main-content.is-chat-sheet {
    padding: 0;
    height: calc(100vh - 72px);
    height: calc(100dvh - 72px);
  }
  .shell-sk-grid {
    grid-template-columns: 1fr;
  }
}

@media (max-width: 760px) {
  .d2-topbar {
    height: auto;
    min-height: 54px;
    flex-wrap: wrap;
    padding: 8px 12px;
    gap: 8px;
  }
  .topbar-left {
    order: 1;
  }
  .topbar-right {
    order: 2;
    flex-wrap: wrap;
    justify-content: flex-end;
    gap: 6px;
  }
  .topbar-center {
    order: 3;
    flex: 1 1 100%;
    max-width: none;
    width: 100%;
  }
  .omnibar-shell {
    height: 38px;
  }
  .brand-logo-mark {
    width: 24px;
    height: 20px;
  }
  .brand-kiko-text {
    font-size: 15px;
  }
  .assistant-pill-btn,
  .reminder-pill-btn {
    padding: 0 10px;
    height: 30px;
  }
  .assistant-pill-btn {
    padding-inline-start: 5px;
  }
  .search-kbd {
    display: none;
  }
  .d2-main-content {
    padding: 14px 12px;
  }
  .d2-main-content.is-chat-sheet {
    padding: 0;
    height: calc(100vh - 152px);
    height: calc(100dvh - 152px);
    min-height: 440px;
  }
  .workbench-popout-btn {
    width: 30px;
    height: 30px;
  }
}

/* 暗色工作台壳层细节：深曜石底壳、暖石墨细边与高对比度交互态 */
.d2-shell[data-theme='dark'] .brand-kiko-text {
  color: var(--id-text-primary);
}
.d2-shell[data-theme='dark'] .omnibar-shell {
  border-color: rgba(255, 255, 255, 0.11);
  box-shadow: 0 1px 4px rgba(0, 0, 0, 0.32), inset 0 0.5px 0 rgba(255, 255, 255, 0.06);
}
.d2-shell[data-theme='dark'] .omnibar-shell:focus-within {
  border-color: var(--id-accent-primary-border);
  box-shadow: 0 0 0 3px var(--id-accent-primary-soft), 0 4px 14px rgba(0, 0, 0, 0.44);
}
.d2-shell[data-theme='dark'] .search-kbd {
  background: var(--id-bg-muted);
  border-color: var(--id-border-subtle);
  color: var(--id-text-muted);
}
.d2-shell[data-theme='dark'] .assistant-pill-btn {
  background: linear-gradient(135deg, #109E6E 0%, #097A54 100%);
  box-shadow: 0 2px 10px rgba(16, 185, 129, 0.24);
}
.d2-shell[data-theme='dark'] .assistant-pill-btn:focus-visible {
  box-shadow: 0 0 0 2px var(--id-bg-canvas), 0 0 0 4px var(--id-accent-primary);
}
.d2-shell[data-theme='dark'] .reminder-pill-btn {
  border-color: var(--id-border-subtle);
  box-shadow: 0 1px 3px rgba(0, 0, 0, 0.28);
}
.d2-shell[data-theme='dark'] .reminder-pill-btn:hover {
  background: var(--id-bg-muted);
  border-color: var(--id-border-strong);
}
.d2-shell[data-theme='dark'] .reminder-pill-btn.has-pending {
  background: linear-gradient(135deg, rgba(251, 191, 36, 0.15) 0%, rgba(245, 158, 11, 0.22) 100%);
  border-color: rgba(251, 191, 36, 0.46);
  box-shadow: 0 2px 10px rgba(0, 0, 0, 0.36);
}
.d2-shell[data-theme='dark'] .reminder-pill-btn.has-pending:hover {
  background: linear-gradient(135deg, rgba(251, 191, 36, 0.22) 0%, rgba(245, 158, 11, 0.30) 100%);
}
.d2-shell[data-theme='dark'] .reminder-pill-btn.has-pending .reminder-text {
  color: #FCD34D;
}
.d2-shell[data-theme='dark'] .badge-count {
  background: #F59E0B;
  color: #111113;
}
.d2-shell[data-theme='dark'] .workbench-popout-btn:hover {
  border-color: var(--id-border-subtle);
  box-shadow: 0 1px 4px rgba(0, 0, 0, 0.34);
}
.d2-shell[data-theme='dark'] .rail-kiko-anchor {
  background: linear-gradient(145deg, rgba(43, 207, 153, 0.16) 0%, rgba(16, 185, 129, 0.24) 100%);
  border-color: rgba(63, 217, 166, 0.44);
  color: #3FD9A6;
  box-shadow:
    0 4px 14px -2px rgba(0, 0, 0, 0.48),
    0 1px 3px rgba(0, 0, 0, 0.32),
    inset 0 1px 0 rgba(255, 255, 255, 0.12);
}
.d2-shell[data-theme='dark'] .rail-kiko-anchor:hover {
  border-color: rgba(63, 217, 166, 0.65);
  box-shadow:
    0 6px 18px -3px rgba(0, 0, 0, 0.56),
    0 2px 6px rgba(43, 207, 153, 0.22),
    inset 0 1px 0 rgba(255, 255, 255, 0.16);
}
.d2-shell[data-theme='dark'] .rail-kiko-anchor.active {
  border-color: #3FD9A6;
  box-shadow:
    0 0 0 2.5px rgba(63, 217, 166, 0.26),
    0 6px 16px -2px rgba(0, 0, 0, 0.52),
    inset 0 1px 0 rgba(255, 255, 255, 0.14);
}
.d2-shell[data-theme='dark'] .rail-top-divider {
  background: linear-gradient(90deg, transparent 0%, rgba(255, 255, 255, 0.16) 50%, transparent 100%);
}
.d2-shell[data-theme='dark'] .d2-rail-nav.collapsed .nav-items-group {
  background: linear-gradient(180deg, rgba(30, 30, 36, 0.88) 0%, rgba(22, 22, 27, 0.78) 100%);
  border-color: rgba(255, 255, 255, 0.09);
  box-shadow:
    0 8px 24px -8px rgba(0, 0, 0, 0.56),
    0 1px 2px rgba(0, 0, 0, 0.32),
    inset 0 1px 0 rgba(255, 255, 255, 0.06);
}
.d2-shell[data-theme='dark'] .rail-item:hover:not(.active) {
  background: rgba(255, 255, 255, 0.08);
  border-color: rgba(255, 255, 255, 0.10);
  box-shadow:
    0 3px 10px -2px rgba(0, 0, 0, 0.42),
    inset 0 1px 0 rgba(255, 255, 255, 0.06);
}
.d2-shell[data-theme='dark'] .rail-item.active {
  background: #25252C;
  border-color: rgba(255, 255, 255, 0.14);
  box-shadow:
    0 4px 12px -2px rgba(0, 0, 0, 0.50),
    0 1px 2px rgba(0, 0, 0, 0.34),
    inset 0 1px 0 rgba(255, 255, 255, 0.09);
}
.d2-shell[data-theme='dark'] .d2-rail-nav.collapsed .rail-mcp-btn,
.d2-shell[data-theme='dark'] .d2-rail-nav.collapsed .rail-community-btn {
  background: rgba(255, 255, 255, 0.05);
  border-color: rgba(255, 255, 255, 0.09);
  box-shadow: 0 2px 8px -2px rgba(0, 0, 0, 0.36), inset 0 1px 0 rgba(255, 255, 255, 0.06);
}
.d2-shell[data-theme='dark'] .d2-rail-nav.collapsed .rail-mcp-btn:hover,
.d2-shell[data-theme='dark'] .d2-rail-nav.collapsed .rail-mcp-btn.active,
.d2-shell[data-theme='dark'] .d2-rail-nav.collapsed .rail-community-btn:hover {
  background: #25252C;
  border-color: var(--rail-accent-ring);
  box-shadow: 0 4px 14px -3px rgba(0, 0, 0, 0.52), inset 0 1px 0 rgba(255, 255, 255, 0.08);
}
.d2-shell[data-theme='dark'] .d2-rail-nav.collapsed .unified-account-card:hover {
  background: rgba(255, 255, 255, 0.08);
}
.d2-shell[data-theme='dark'] .user-avatar-circle {
  background: linear-gradient(145deg, #32323B 0%, #202027 100%);
  color: #F3F2EE;
  box-shadow: 0 0 0 1.5px rgba(255, 255, 255, 0.16), 0 2px 8px rgba(0, 0, 0, 0.45);
}
.d2-shell[data-theme='dark'] .unified-account-card:hover .user-avatar-circle {
  box-shadow: 0 0 0 1.5px rgba(63, 217, 166, 0.55), 0 4px 12px rgba(0, 0, 0, 0.55);
}
.d2-shell[data-theme='dark'] .d2-main-content,
.d2-shell[data-theme='dark'] .d2-main-content.is-chat-sheet {
  border-color: rgba(255, 255, 255, 0.085);
  box-shadow:
    0 16px 40px -16px rgba(0, 0, 0, 0.65),
    0 2px 8px -2px rgba(0, 0, 0, 0.42),
    inset 0 0.5px 0 rgba(255, 255, 255, 0.05);
}
.d2-shell[data-theme='dark'] .mobile-nav-backdrop {
  background: rgba(0, 0, 0, 0.62);
}
.d2-shell[data-theme='dark'] .workbench-fullscreen-bar {
  background: rgba(26, 26, 30, 0.88);
}
.d2-shell[data-theme='dark'] .workbench-exit-btn {
  border-color: var(--id-border-subtle);
  box-shadow: 0 1px 3px rgba(0, 0, 0, 0.34);
}
.d2-shell[data-theme='dark'] .workbench-exit-btn:hover {
  border-color: var(--id-border-strong);
  box-shadow: 0 2px 8px rgba(0, 0, 0, 0.44);
}

/* 统一首页：沉浸式全屏，页面自带顶栏，隐藏工作台外壳 */
.d2-main-content.is-immersive-home {
  position: fixed;
  inset: 0;
  z-index: 300;
  width: 100vw;
  height: 100vh;
  height: 100dvh;
  max-width: none;
  padding: 0;
  border: 0;
  border-radius: 0;
  box-shadow: none;
  background: #f6f6f3;
  overflow-y: auto;
  overflow-x: hidden;
}
/* 暗色首页/广场时，滚动容器的回弹底色随主题切换（默认亮色） */
.d2-main-content.is-immersive-home:has(.kiko-home[data-theme='dark']),
.d2-main-content.is-immersive-home:has(.kiko-plaza[data-theme='dark']) {
  background: #0a0a0a;
}

/* 工作台全屏弹出模式（置于响应式规则之后，确保各断点的圆角与高度均铺满整个视口） */
.d2-shell.is-workbench-fullscreen {
  height: 100vh;
  height: 100dvh;
  overflow: hidden;
}
.d2-main-content.is-workbench-fullscreen {
  position: fixed;
  inset: 0;
  z-index: 300;
  width: 100vw;
  height: 100vh;
  height: 100dvh;
  min-height: 0;
  max-width: none;
  border: 0;
  border-radius: 0;
  box-shadow: none;
  overflow-y: auto;
  overflow-x: hidden;
  padding: 0 28px 22px;
  animation: d2-workbench-popout 180ms cubic-bezier(0.22, 1, 0.36, 1);
}
.d2-main-content.is-chat-sheet.is-workbench-fullscreen {
  padding: 0;
  height: 100vh;
  height: 100dvh;
  min-height: 0;
  overflow: hidden;
}
.workbench-fullscreen-bar {
  position: sticky;
  top: 0;
  z-index: 40;
  display: flex;
  align-items: center;
  justify-content: space-between;
  gap: 12px;
  margin: 0 -28px 18px;
  padding: 10px 28px;
  background: rgba(255, 255, 255, 0.92);
  backdrop-filter: blur(12px);
  -webkit-backdrop-filter: blur(12px);
  border-bottom: 1px solid var(--id-border-subtle);
}
.workbench-fullscreen-meta {
  display: flex;
  align-items: center;
  gap: 10px;
  min-width: 0;
}
.workbench-fullscreen-mark {
  width: 20px;
  height: 17px;
  display: block;
  object-fit: contain;
  flex-shrink: 0;
}
.workbench-fullscreen-meta strong {
  font-size: 13.5px;
  font-weight: 600;
  color: var(--id-text-primary);
  white-space: nowrap;
}
.workbench-fullscreen-ws {
  font-size: 12.5px;
  color: var(--id-text-muted);
  background: transparent;
  padding: 0;
  overflow: hidden;
  text-overflow: ellipsis;
  white-space: nowrap;
}
.workbench-exit-btn {
  display: inline-flex;
  align-items: center;
  gap: 6px;
  height: 30px;
  padding: 0 11px;
  border-radius: 9px;
  border: 1px solid rgba(28, 25, 23, 0.11);
  background: var(--id-bg-surface);
  color: var(--id-text-primary);
  font-family: inherit;
  font-size: 12.5px;
  font-weight: 500;
  cursor: pointer;
  flex-shrink: 0;
  box-shadow: 0 1px 2px rgba(28, 25, 23, 0.04);
  transition: background-color 150ms ease, border-color 150ms ease, color 150ms ease, box-shadow 150ms ease, transform 120ms ease;
}
.workbench-exit-btn svg {
  color: var(--id-text-muted);
  transition: color 150ms ease;
}
.workbench-exit-btn:hover {
  background: var(--id-bg-subtle);
  border-color: rgba(28, 25, 23, 0.22);
  box-shadow: 0 2px 6px rgba(28, 25, 23, 0.06);
}
.workbench-exit-btn:hover svg {
  color: var(--id-text-primary);
}
.workbench-exit-btn:active {
  transform: scale(0.97);
}
.workbench-exit-btn:focus-visible {
  outline: none;
  box-shadow: var(--id-focus-ring);
}
@keyframes d2-workbench-popout {
  from {
    opacity: 0.92;
    transform: scale(0.988);
  }
  to {
    opacity: 1;
    transform: scale(1);
  }
}
@media (max-width: 960px) {
  .d2-main-content.is-workbench-fullscreen:not(.is-chat-sheet) {
    padding: 0 16px 16px;
  }
  .workbench-fullscreen-bar {
    margin: 0 -16px 14px;
    padding: 8px 16px;
  }
}
@media (max-width: 760px) {
  .d2-main-content.is-workbench-fullscreen:not(.is-chat-sheet) {
    padding: 0 12px 14px;
  }
  .workbench-fullscreen-bar {
    margin: 0 -12px 12px;
    padding: 8px 12px;
  }
  .workbench-exit-kbd {
    display: none;
  }
}
@media (prefers-reduced-motion: reduce) {
  .d2-main-content,
  .d2-main-content.is-workbench-fullscreen,
  .rail-kiko-anchor,
  .rail-item,
  .rail-item::before,
  .rail-icon,
  .user-avatar-circle {
    animation: none;
    transition: none;
  }
}
</style>
