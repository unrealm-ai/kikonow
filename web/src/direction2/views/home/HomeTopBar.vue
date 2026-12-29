<script setup lang="ts">
import { computed, onMounted, onUnmounted, ref } from 'vue';
import LanguageSwitcher from '../../components/LanguageSwitcher.vue';
import { angelUrl, blogUrl, docsUrl, landingUrl, useI18n } from '../../i18n';
import type { HomeTheme } from '../../api/home';
import type { UserProfile, WorkspaceInfo } from '../../types';

const props = defineProps<{
  active: 'home' | 'plaza';
  guest: boolean;
  theme: HomeTheme;
  user?: UserProfile | null | undefined;
  workspaces?: WorkspaceInfo[] | undefined;
  currentWorkspace?: WorkspaceInfo | null | undefined;
  assistantAgentId?: string | undefined;
  platformAdmin?: boolean | undefined;
  pendingApprovals?: number | undefined;
}>();

const emit = defineEmits<{
  toggleTheme: [];
  goHome: [section?: string];
  goPlaza: [];
  requestAuth: [tab: 'login' | 'register'];
  navigate: [view: string, param?: string, targetId?: string];
  openAssistant: [];
  switchWorkspace: [id: string];
  openAccountSecurity: [];
  logout: [];
}>();

const { t } = useI18n();
const menu = ref<'' | 'workspace' | 'account' | 'guest'>('');
const themeToggleLabel = computed(() => props.theme === 'dark' ? t('home.theme.toLight') : t('home.theme.toDark'));
const avatarInitial = computed(() => Array.from(props.user?.name?.trim() || 'K')[0] ?? 'K');
const otherWorkspaces = computed(() => (props.workspaces ?? []).filter(ws => ws.id !== props.currentWorkspace?.id));

function toggleMenu(name: 'workspace' | 'account' | 'guest') {
  menu.value = menu.value === name ? '' : name;
}
function onDocumentClick(event: MouseEvent) {
  if (menu.value && !(event.target as HTMLElement | null)?.closest('.menu-anchor')) menu.value = '';
}
function onDocumentKeydown(event: KeyboardEvent) {
  if (event.key === 'Escape' && menu.value) menu.value = '';
}
function go(view: string, param?: string, targetId?: string) {
  menu.value = '';
  emit('navigate', view, param, targetId);
}
function pickWorkspace(id: string) {
  menu.value = '';
  emit('switchWorkspace', id);
}
function openPlaza() {
  menu.value = '';
  emit('goPlaza');
}
function openAssistant() {
  menu.value = '';
  emit('openAssistant');
}
function openHome(section?: string) {
  menu.value = '';
  emit('goHome', section);
}
function openAuth(tab: 'login' | 'register') {
  menu.value = '';
  emit('requestAuth', tab);
}

onMounted(() => {
  document.addEventListener('click', onDocumentClick);
  document.addEventListener('keydown', onDocumentKeydown);
});
onUnmounted(() => {
  document.removeEventListener('click', onDocumentClick);
  document.removeEventListener('keydown', onDocumentKeydown);
});
</script>

<template>
  <header class="home-header">
    <div class="header-inner">
      <div class="header-left">
        <button type="button" class="brand" @click="openHome('home-top')">
          <img :src="theme === 'dark' ? '/brand/mark-dark.svg' : '/brand/mark.svg'" alt="" width="30" height="25" />
          <span>KIKO</span>
        </button>
        <nav v-if="guest" class="header-nav header-nav--guest" :aria-label="t('home.nav.aria')">
          <button
            type="button"
            class="nav-item"
            :class="{ 'is-active': active === 'plaza' }"
            :aria-current="active === 'plaza' ? 'page' : undefined"
            @click="openPlaza"
          >{{ t('home.nav.plaza') }}</button>
          <a class="nav-item" :href="landingUrl()">{{ t('home.nav.product') }}</a>
          <a class="nav-item" :href="docsUrl()">{{ t('home.nav.docs') }}</a>
          <a class="nav-item" :href="blogUrl()">{{ t('home.nav.blog') }}</a>
          <a class="nav-item" :href="angelUrl()">{{ t('home.nav.angel') }}</a>
        </nav>
        <nav v-else class="header-nav header-nav--auth" :aria-label="t('home.nav.aria')">
          <div class="menu-anchor">
            <button type="button" class="ws-chip" :aria-expanded="menu === 'workspace'" :aria-label="t('home.nav.workspaceMenu')" @click="toggleMenu('workspace')">
              <span class="dot" aria-hidden="true" />{{ currentWorkspace?.name }}<span aria-hidden="true">▾</span>
            </button>
            <div v-if="menu === 'workspace' && otherWorkspaces.length" class="menu">
              <button v-for="ws in otherWorkspaces" :key="ws.id" type="button" @click="pickWorkspace(ws.id)">{{ ws.name }}</button>
            </div>
          </div>
          <button
            type="button"
            class="nav-item"
            :class="{ 'is-active': active === 'plaza' }"
            :aria-current="active === 'plaza' ? 'page' : undefined"
            @click="openPlaza"
          >{{ t('home.nav.templates') }}</button>
          <button type="button" class="nav-item" @click="go('employees')">{{ t('home.nav.myEmployees') }}</button>
          <button type="button" class="nav-item" @click="go('chat')">{{ t('home.nav.chat') }}</button>
          <button type="button" class="nav-item" @click="go('tasks')">{{ t('home.nav.tasks') }}</button>
          <button type="button" class="nav-item" @click="go('resources')">{{ t('home.nav.resources') }}</button>
          <button type="button" class="nav-item" @click="go('templates')">{{ t('home.nav.templateAdmin') }}</button>
        </nav>
      </div>
      <div class="header-right">
        <a
          v-if="guest"
          class="github-link"
          href="https://github.com/unrealm-ai/kikonow"
          target="_blank"
          rel="noopener noreferrer"
          :aria-label="t('home.nav.github')"
          :title="t('home.nav.github')"
        >
          <svg width="16" height="16" viewBox="0 0 24 24" fill="currentColor" aria-hidden="true">
            <path d="M12 2C6.477 2 2 6.484 2 12.017c0 4.425 2.865 8.18 6.839 9.504.5.092.682-.217.682-.483 0-.237-.008-.868-.013-1.703-2.782.605-3.369-1.343-3.369-1.343-.454-1.158-1.11-1.466-1.11-1.466-.908-.62.069-.608.069-.608 1.003.07 1.53 1.032 1.53 1.032.892 1.53 2.341 1.088 2.91.832.092-.647.35-1.088.636-1.338-2.22-.253-4.555-1.113-4.555-4.951 0-1.093.39-1.988 1.029-2.688-.103-.253-.446-1.272.098-2.65 0 0 .84-.27 2.75 1.026A9.564 9.564 0 0 1 12 6.844a9.59 9.59 0 0 1 2.504.337c1.909-1.296 2.747-1.027 2.747-1.027.546 1.379.202 2.398.1 2.651.64.7 1.028 1.595 1.028 2.688 0 3.848-2.339 4.695-4.566 4.943.359.309.678.92.678 1.855 0 1.338-.012 2.419-.012 2.747 0 .268.18.58.688.482A10.02 10.02 0 0 0 22 12.017C22 6.484 17.522 2 12 2Z" />
          </svg>
          <span class="github-label">{{ t('home.nav.github') }}</span>
        </a>
        <button type="button" class="theme-toggle" :aria-label="themeToggleLabel" :title="themeToggleLabel" :aria-pressed="theme === 'light'" @click="emit('toggleTheme')">
          <svg v-if="theme === 'dark'" viewBox="0 0 24 24" width="18" height="18" fill="none" stroke="currentColor" stroke-width="1.8" stroke-linecap="round" aria-hidden="true">
            <circle cx="12" cy="12" r="4.2" /><path d="M12 2.5v2.2M12 19.3v2.2M4.6 4.6l1.6 1.6M17.8 17.8l1.6 1.6M2.5 12h2.2M19.3 12h2.2M4.6 19.4l1.6-1.6M17.8 6.2l1.6-1.6" />
          </svg>
          <svg v-else viewBox="0 0 24 24" width="18" height="18" fill="none" stroke="currentColor" stroke-width="1.8" stroke-linecap="round" stroke-linejoin="round" aria-hidden="true">
            <path d="M20.2 14.6A8.4 8.4 0 0 1 9.4 3.8a8.4 8.4 0 1 0 10.8 10.8Z" />
          </svg>
        </button>
        <LanguageSwitcher variant="ghost" compact class="lang" />
        <template v-if="guest">
          <button type="button" class="link-plain" @click="openAuth('login')">{{ t('home.nav.login') }}</button>
          <button type="button" class="btn-mint" @click="openAuth('register')">{{ t('home.nav.signup') }}</button>
          <div class="menu-anchor guest-mobile-menu">
            <button
              type="button"
              class="mobile-menu-btn"
              data-testid="home-guest-menu-trigger"
              :aria-expanded="menu === 'guest'"
              :aria-label="t('home.nav.mobileMenu')"
              @click="toggleMenu('guest')"
            >
              <svg v-if="menu === 'guest'" width="17" height="17" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2" stroke-linecap="round" aria-hidden="true">
                <path d="M6 6l12 12M18 6 6 18" />
              </svg>
              <svg v-else width="17" height="17" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2" stroke-linecap="round" aria-hidden="true">
                <path d="M4 7h16M4 12h16M4 17h16" />
              </svg>
            </button>
            <div v-if="menu === 'guest'" class="menu menu-right" data-testid="home-guest-menu">
              <button
                type="button"
                :class="{ 'is-active': active === 'plaza' }"
                :aria-current="active === 'plaza' ? 'page' : undefined"
                @click="openPlaza"
              >{{ t('home.nav.plaza') }}</button>
              <a :href="landingUrl()" @click="menu = ''">{{ t('home.nav.product') }}</a>
              <a :href="docsUrl()" @click="menu = ''">{{ t('home.nav.docs') }}</a>
              <a :href="blogUrl()" @click="menu = ''">{{ t('home.nav.blog') }}</a>
              <a :href="angelUrl()" @click="menu = ''">{{ t('home.nav.angel') }}</a>
              <hr />
              <a
                href="https://github.com/unrealm-ai/kikonow"
                target="_blank"
                rel="noopener noreferrer"
                @click="menu = ''"
              >
                <svg width="16" height="16" viewBox="0 0 24 24" fill="currentColor" aria-hidden="true">
                  <path d="M12 2C6.477 2 2 6.484 2 12.017c0 4.425 2.865 8.18 6.839 9.504.5.092.682-.217.682-.483 0-.237-.008-.868-.013-1.703-2.782.605-3.369-1.343-3.369-1.343-.454-1.158-1.11-1.466-1.11-1.466-.908-.62.069-.608.069-.608 1.003.07 1.53 1.032 1.53 1.032.892 1.53 2.341 1.088 2.91.832.092-.647.35-1.088.636-1.338-2.22-.253-4.555-1.113-4.555-4.951 0-1.093.39-1.988 1.029-2.688-.103-.253-.446-1.272.098-2.65 0 0 .84-.27 2.75 1.026A9.564 9.564 0 0 1 12 6.844a9.59 9.59 0 0 1 2.504.337c1.909-1.296 2.747-1.027 2.747-1.027.546 1.379.202 2.398.1 2.651.64.7 1.028 1.595 1.028 2.688 0 3.848-2.339 4.695-4.566 4.943.359.309.678.92.678 1.855 0 1.338-.012 2.419-.012 2.747 0 .268.18.58.688.482A10.02 10.02 0 0 0 22 12.017C22 6.484 17.522 2 12 2Z" />
                </svg>
                <span>{{ t('home.nav.github') }}</span>
              </a>
            </div>
          </div>
        </template>
        <template v-else>
          <button v-if="assistantAgentId" type="button" class="chip" @click="openAssistant">{{ t('home.nav.assistant') }}</button>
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
                <button type="button" @click="openHome('home-top')">{{ t('shell.nav.home') }}</button>
                <button type="button" @click="openPlaza">{{ t('home.nav.templates') }}</button>
                <button type="button" @click="go('employees')">{{ t('home.nav.myEmployees') }}</button>
                <button type="button" @click="go('chat')">{{ t('home.nav.chat') }}</button>
                <button v-if="assistantAgentId" type="button" @click="openAssistant">{{ t('home.nav.assistant') }}</button>
                <button type="button" @click="go('tasks')">{{ t('home.nav.tasks') }}</button>
                <button type="button" @click="go('tasks', 'approvals')">{{ t('home.nav.pending') }} {{ pendingApprovals ?? 0 }}</button>
                <button type="button" @click="go('resources')">{{ t('home.nav.resources') }}</button>
                <button type="button" @click="go('templates')">{{ t('home.nav.templateAdmin') }}</button>
                <hr />
              </div>
              <button type="button" data-testid="home-account-security-trigger" @click="menu = ''; emit('openAccountSecurity')">{{ t('home.nav.accountSecurity') }}</button>
              <button type="button" @click="go('settings')">{{ t('home.nav.settings') }}</button>
              <button v-if="platformAdmin" type="button" @click="go('platform-admin')">{{ t('home.nav.platformAdmin') }}</button>
              <button type="button" @click="menu = ''; emit('logout')">{{ t('home.nav.logout') }}</button>
            </div>
          </div>
        </template>
      </div>
    </div>
  </header>
</template>

<style scoped>
.home-header { position: sticky; top: 0; z-index: 50; height: 64px; background: var(--home-header-bg); backdrop-filter: blur(16px) saturate(140%); -webkit-backdrop-filter: blur(16px) saturate(140%); border-bottom: 1px solid var(--home-header-line); }
.header-inner { max-width: 1440px; height: 100%; margin: 0 auto; padding: 0 56px; display: flex; align-items: center; justify-content: space-between; gap: 20px; }
.header-left { display: flex; align-items: center; gap: 24px; min-width: 0; }
.brand { display: inline-flex; align-items: center; gap: 10px; font-size: 21px; font-weight: 800; letter-spacing: 0.06em; flex: none; }
.brand img { width: 30px; height: auto; display: block; }
.header-nav { display: flex; align-items: center; gap: 20px; font-size: 14px; font-weight: 500; color: var(--home-text-3); white-space: nowrap; }
.nav-item { position: relative; display: inline-flex; align-items: center; height: 64px; color: inherit; text-decoration: none; transition: color 160ms var(--home-ease); }
.nav-item:hover { color: var(--home-text); }
.nav-item.is-active { color: var(--home-text); font-weight: 600; }
.nav-item.is-active::after { content: ''; position: absolute; inset-inline: 0; bottom: 0; height: 2px; border-radius: 2px 2px 0 0; background: var(--home-mint); }
.header-right { display: flex; align-items: center; gap: 10px; flex: none; }
.github-link { display: inline-flex; align-items: center; justify-content: center; gap: 6px; height: 36px; padding: 0 10px; border-radius: 999px; font-size: 13.5px; font-weight: 500; color: var(--home-text-3); text-decoration: none; white-space: nowrap; transition: color 160ms var(--home-ease), background-color 160ms var(--home-ease); }
.github-link:hover { color: var(--home-text); background: var(--home-hover); }
.github-link svg { flex: none; display: block; }
.lang {
  --kiko-lang-height: 36px;
  --kiko-lang-border: var(--home-line-2);
  --kiko-lang-border-hover: var(--home-line-3);
  --kiko-lang-bg: transparent;
  --kiko-lang-bg-hover: var(--home-hover);
  --kiko-lang-text: var(--home-text-2);
  --kiko-lang-text-hover: var(--home-text);
  --kiko-lang-active-bg: var(--home-surface);
  color: var(--home-text-2);
}
.tabular { font-variant-numeric: tabular-nums; }
.theme-toggle,
.mobile-menu-btn { display: inline-flex; align-items: center; justify-content: center; width: 36px; height: 36px; border-radius: 999px; color: var(--home-text-2); border: 1px solid var(--home-line-2) !important; transition: color 160ms var(--home-ease), background-color 160ms var(--home-ease), border-color 160ms var(--home-ease); }
.theme-toggle:hover,
.mobile-menu-btn:hover { color: var(--home-text); background: var(--home-hover); border-color: var(--home-line-3) !important; }
.guest-mobile-menu { display: none; }
.link-plain { padding: 0 10px; height: 36px; font-size: 14px; color: var(--home-text-2); white-space: nowrap; transition: color 160ms var(--home-ease); }
.link-plain:hover { color: var(--home-text); }
.btn-mint { display: inline-flex; align-items: center; justify-content: center; gap: 6px; height: 36px; padding: 0 16px; border-radius: 999px; background: var(--home-mint) !important; color: var(--home-on-mint) !important; font-size: 13px; font-weight: 700; white-space: nowrap; transition: background-color 160ms var(--home-ease), transform 160ms var(--home-ease); }
.btn-mint:hover { background: var(--home-mint-hover) !important; }
.btn-mint:active { transform: scale(0.98); }
.chip { display: inline-flex; align-items: center; gap: 6px; height: 36px; padding: 0 14px; border-radius: 999px; background: var(--home-surface-2); border: 1px solid var(--home-line-2); font-size: 13px; font-weight: 600; transition: border-color 160ms var(--home-ease); }
.chip:hover { border-color: var(--home-line-3); }
.chip-amber { background: var(--home-chip-amber-bg); border-color: var(--home-chip-amber-line); color: var(--home-amber-text); }
.pulse { width: 8px; height: 8px; border-radius: 999px; background: var(--home-amber); box-shadow: 0 0 0 0 rgba(255, 176, 32, 0.6); animation: home-pulse 2s var(--home-ease) infinite; }
@keyframes home-pulse { 70% { box-shadow: 0 0 0 8px rgba(255, 176, 32, 0); } 100% { box-shadow: 0 0 0 0 rgba(255, 176, 32, 0); } }
.avatar-btn { width: 36px; height: 36px; border-radius: 999px; background: var(--home-mint); color: var(--home-on-mint); font-weight: 800; font-size: 14px; }
.ws-chip { display: inline-flex; align-items: center; gap: 6px; height: 30px; padding: 0 12px; border-radius: 999px; background: var(--home-surface-2); border: 1px solid var(--home-line-2); color: var(--home-text); font-size: 13px; font-weight: 600; max-width: 200px; overflow: hidden; text-overflow: ellipsis; }
.ws-chip .dot { width: 8px; height: 8px; border-radius: 999px; background: var(--home-mint); flex: none; }
.menu-anchor { position: relative; }
.menu {
  position: absolute; top: calc(100% + 8px); inset-inline-start: 0; z-index: 60;
  min-width: min(200px, 100vw - 32px);
  max-width: min(320px, 100vw - 32px);
  /* Keep the last action reachable below the sticky 64px header. */
  max-height: calc(100vh - 72px);
  max-height: calc(100dvh - 72px - env(safe-area-inset-bottom, 0px));
  overflow-y: auto;
  overscroll-behavior: contain;
  white-space: normal;
  overflow-wrap: anywhere;
  display: flex; flex-direction: column; padding: 6px; border-radius: 14px;
  background: var(--home-surface-3); border: 1px solid var(--home-line-2); box-shadow: 0 24px 60px -16px var(--home-shadow);
}
.menu-right { inset-inline-start: auto; inset-inline-end: 0; }
.menu button,
.menu a { display: flex; align-items: center; gap: 8px; text-align: start; padding: 9px 12px; border-radius: 10px; font-size: 14px; font-weight: 500; color: var(--home-text-1); text-decoration: none; transition: background-color 140ms var(--home-ease), color 140ms var(--home-ease); }
.menu button:hover,
.menu a:hover { background: var(--home-hover); color: var(--home-text); }
.menu button.is-active { color: var(--home-accent-text); font-weight: 600; background: var(--home-mint-soft); }
.menu-mobile { display: none; flex-direction: column; }
.menu-label { margin: 0; padding: 8px 12px 4px; font-size: 12px; color: var(--home-muted); }
.menu hr { width: 100%; margin: 6px 0; border: 0; border-top: 1px solid var(--home-divider); }

@media (max-width: 1279px) {
  .header-inner { padding: 0 32px; }
}
@media (max-width: 1120px) {
  .header-inner { padding: 0 24px; gap: 16px; }
  .header-left { gap: 18px; }
  .header-nav { gap: 16px; }
  .github-link { width: 36px; padding: 0; }
  .github-label { display: none; }
}
@media (max-width: 960px) {
  .header-inner { padding: 0 16px; gap: 10px; }
  .header-left { gap: 12px; }
  .header-nav--guest { gap: 12px; font-size: 13px; }
  .header-nav--auth, .chip:not(.chip-amber) { display: none; }
  .menu-mobile { display: flex; }
  .header-right { gap: 8px; }
  .link-plain { padding: 0 6px; font-size: 13px; }
  .btn-mint { padding: 0 13px; font-size: 13px; }
}
@media (max-width: 860px) {
  .header-inner { padding: 0 16px; gap: 12px; }
  .header-left { gap: 12px; }
  .header-nav--guest, .github-link { display: none; }
  .guest-mobile-menu { display: block; }
  .header-right { gap: 8px; }
  .theme-toggle,
  .mobile-menu-btn { width: 34px; height: 34px; }
  .lang { --kiko-lang-height: 34px; }
  .btn-mint { height: 34px; padding: 0 14px; font-size: 13px; }
}
@media (max-width: 520px) {
  .header-inner { padding: 0 14px; gap: 10px; }
  .brand span { position: absolute; width: 1px; height: 1px; overflow: hidden; clip: rect(0 0 0 0); white-space: nowrap; }
  .brand img { width: 28px; }
  .header-right { gap: 6px; }
  .theme-toggle,
  .mobile-menu-btn { width: 32px; height: 32px; }
  .theme-toggle svg,
  .mobile-menu-btn svg { width: 16px; height: 16px; }
  .lang { --kiko-lang-height: 32px; }
  .lang :deep(.kiko-lang-btn--single) { padding: 0 9px !important; font-size: 12px; gap: 4px; }
  .lang :deep(.kiko-lang-select) { padding-inline: 26px 22px; font-size: 12px; }
  .lang :deep(.kiko-lang-select-globe) { inset-inline-start: 8px; }
  .lang :deep(.kiko-lang-chevron) { inset-inline-end: 6px; }
  .link-plain { padding: 0 6px; height: 32px; font-size: 13px; }
  .btn-mint { height: 32px; padding: 0 12px; font-size: 12.5px; }
}
@media (prefers-reduced-motion: reduce) {
  .pulse { animation: none; }
}
</style>
