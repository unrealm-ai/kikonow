<script setup lang="ts">
import { computed, useId } from 'vue';

export type RailNavIconKind =
  | 'market'
  | 'home'
  | 'projects'
  | 'employees'
  | 'templates'
  | 'chat'
  | 'tasks'
  | 'resources'
  | 'channels'
  | 'settings'
  | 'platform-admin'
  | 'mcp'
  | 'community';

const props = withDefaults(defineProps<{
  kind: RailNavIconKind;
  active?: boolean;
}>(), {
  active: false
});

const uid = useId();
const id = (name: string) => `rni-${uid}-${name}`;
const resolvedKind = computed(() => (props.kind === 'home' ? 'market' : props.kind));
</script>

<template>
  <svg
    class="rail-nav-icon"
    :class="[`is-${resolvedKind}`, { 'is-active': active }]"
    viewBox="0 0 24 24"
    fill="none"
    xmlns="http://www.w3.org/2000/svg"
    aria-hidden="true"
  >
    <defs>
      <!-- Shared architectural satin pewter-stone (calm, airy, tactile rest surface) -->
      <linearGradient :id="id('stone')" x1="4" y1="3" x2="20" y2="21" gradientUnits="userSpaceOnUse">
        <stop offset="0%" stop-color="#908B84" />
        <stop offset="52%" stop-color="#736E68" />
        <stop offset="100%" stop-color="#5B5651" />
      </linearGradient>
      <linearGradient :id="id('stone-soft')" x1="3" y1="3" x2="21" y2="21" gradientUnits="userSpaceOnUse">
        <stop offset="0%" stop-color="#DCD9D2" />
        <stop offset="100%" stop-color="#C2BEB5" />
      </linearGradient>
      <linearGradient :id="id('spec')" x1="12" y1="2.5" x2="12" y2="14" gradientUnits="userSpaceOnUse">
        <stop offset="0%" stop-color="#FFFFFF" stop-opacity="0.54" />
        <stop offset="100%" stop-color="#FFFFFF" stop-opacity="0" />
      </linearGradient>
      <linearGradient :id="id('spec-soft')" x1="12" y1="3" x2="12" y2="13" gradientUnits="userSpaceOnUse">
        <stop offset="0%" stop-color="#FFFFFF" stop-opacity="0.28" />
        <stop offset="100%" stop-color="#FFFFFF" stop-opacity="0" />
      </linearGradient>

      <!-- 1. Home (KIKO Signature Emerald Mint) -->
      <linearGradient :id="id('home-v1')" x1="4" y1="4" x2="20" y2="21" gradientUnits="userSpaceOnUse">
        <stop offset="0%" stop-color="#43E2AF" />
        <stop offset="52%" stop-color="#19BE8B" />
        <stop offset="100%" stop-color="#078F64" />
      </linearGradient>
      <linearGradient :id="id('home-roof')" x1="3" y1="3.5" x2="21" y2="12" gradientUnits="userSpaceOnUse">
        <stop offset="0%" stop-color="#13AA79" />
        <stop offset="100%" stop-color="#047451" />
      </linearGradient>
      <linearGradient :id="id('home-door-r')" x1="12" y1="12.6" x2="12" y2="21" gradientUnits="userSpaceOnUse">
        <stop offset="0%" stop-color="#89E7C7" />
        <stop offset="100%" stop-color="#3FC79B" />
      </linearGradient>
      <linearGradient :id="id('home-door-v')" x1="12" y1="12.6" x2="12" y2="21" gradientUnits="userSpaceOnUse">
        <stop offset="0%" stop-color="#FFFFFF" stop-opacity="0.98" />
        <stop offset="100%" stop-color="#CCFBF1" stop-opacity="0.9" />
      </linearGradient>

      <!-- 2. AI Employees (Jade-Teal + Luminous Mint Spark) -->
      <linearGradient :id="id('emp-v1')" x1="4" y1="4" x2="16" y2="21" gradientUnits="userSpaceOnUse">
        <stop offset="0%" stop-color="#2DD4BF" />
        <stop offset="52%" stop-color="#0FA89A" />
        <stop offset="100%" stop-color="#0A7C73" />
      </linearGradient>
      <linearGradient :id="id('emp-v2')" x1="15" y1="13" x2="21" y2="21" gradientUnits="userSpaceOnUse">
        <stop offset="0%" stop-color="#7EEAD9" />
        <stop offset="100%" stop-color="#22B8A9" />
      </linearGradient>
      <linearGradient :id="id('emp-star-r')" x1="14" y1="2.5" x2="21.5" y2="10" gradientUnits="userSpaceOnUse">
        <stop offset="0%" stop-color="#5CE0BA" />
        <stop offset="100%" stop-color="#1EA886" />
      </linearGradient>
      <linearGradient :id="id('emp-star-v')" x1="14" y1="2" x2="22" y2="10" gradientUnits="userSpaceOnUse">
        <stop offset="0%" stop-color="#62F4C7" />
        <stop offset="52%" stop-color="#1ECA96" />
        <stop offset="100%" stop-color="#059669" />
      </linearGradient>

      <!-- 3. Templates (Iris-Violet Bento Gallery) -->
      <linearGradient :id="id('tpl-v1')" x1="3" y1="3" x2="21" y2="21" gradientUnits="userSpaceOnUse">
        <stop offset="0%" stop-color="#8B8FF8" />
        <stop offset="55%" stop-color="#6366F1" />
        <stop offset="100%" stop-color="#4338CA" />
      </linearGradient>
      <linearGradient :id="id('tpl-v2')" x1="3" y1="13" x2="11" y2="21" gradientUnits="userSpaceOnUse">
        <stop offset="0%" stop-color="#C7D2FE" />
        <stop offset="100%" stop-color="#9399FA" />
      </linearGradient>
      <linearGradient :id="id('tpl-hero-r')" x1="13" y1="3" x2="21" y2="11" gradientUnits="userSpaceOnUse">
        <stop offset="0%" stop-color="#ACAFF8" />
        <stop offset="100%" stop-color="#7679DB" />
      </linearGradient>
      <linearGradient :id="id('tpl-hero-v')" x1="13" y1="3" x2="21" y2="11" gradientUnits="userSpaceOnUse">
        <stop offset="0%" stop-color="#C4B5FD" />
        <stop offset="50%" stop-color="#8B5CF6" />
        <stop offset="100%" stop-color="#6D28D9" />
      </linearGradient>

      <!-- 4. Chat (Sapphire-Azure Layered Dialogue) -->
      <linearGradient :id="id('chat-v1')" x1="3" y1="7" x2="17" y2="20" gradientUnits="userSpaceOnUse">
        <stop offset="0%" stop-color="#4DA3FF" />
        <stop offset="52%" stop-color="#2563EB" />
        <stop offset="100%" stop-color="#1A49B8" />
      </linearGradient>
      <linearGradient :id="id('chat-v2')" x1="10" y1="3" x2="21" y2="15" gradientUnits="userSpaceOnUse">
        <stop offset="0%" stop-color="#93DBFE" />
        <stop offset="100%" stop-color="#38BDF8" />
      </linearGradient>
      <linearGradient :id="id('chat-back-r')" x1="10" y1="3" x2="21" y2="15" gradientUnits="userSpaceOnUse">
        <stop offset="0%" stop-color="#A1D0F4" />
        <stop offset="100%" stop-color="#6CAEE5" />
      </linearGradient>

      <!-- 5. Tasks (Warm Amber-Gold Card + Precision Cutout Mask + Seal) -->
      <mask :id="id('task-cutout')" maskUnits="userSpaceOnUse" x="0" y="0" width="24" height="24">
        <rect x="0" y="0" width="24" height="24" fill="#FFFFFF" />
        <circle cx="16.45" cy="16.45" r="5.55" fill="#000000" />
      </mask>
      <linearGradient :id="id('task-v1')" x1="4" y1="3" x2="17" y2="20" gradientUnits="userSpaceOnUse">
        <stop offset="0%" stop-color="#FBBF24" />
        <stop offset="54%" stop-color="#F59E0B" />
        <stop offset="100%" stop-color="#D97706" />
      </linearGradient>
      <linearGradient :id="id('task-clip-v')" x1="7" y1="2.4" x2="14" y2="5.4" gradientUnits="userSpaceOnUse">
        <stop offset="0%" stop-color="#D97706" />
        <stop offset="100%" stop-color="#9A3412" />
      </linearGradient>
      <linearGradient :id="id('task-seal-r')" x1="12" y1="12" x2="21" y2="21" gradientUnits="userSpaceOnUse">
        <stop offset="0%" stop-color="#F5BC52" />
        <stop offset="100%" stop-color="#D98218" />
      </linearGradient>
      <linearGradient :id="id('task-seal-v')" x1="12" y1="12" x2="21" y2="21" gradientUnits="userSpaceOnUse">
        <stop offset="0%" stop-color="#FB923C" />
        <stop offset="52%" stop-color="#EA580C" />
        <stop offset="100%" stop-color="#C2410C" />
      </linearGradient>

      <!-- 6. Resources (Ocean-Cyan Stacked Ceramic Planes) -->
      <linearGradient :id="id('res-top-r')" x1="4" y1="3" x2="20" y2="13" gradientUnits="userSpaceOnUse">
        <stop offset="0%" stop-color="#84D6F0" />
        <stop offset="100%" stop-color="#48AED2" />
      </linearGradient>
      <linearGradient :id="id('res-top-v')" x1="4" y1="3" x2="20" y2="13" gradientUnits="userSpaceOnUse">
        <stop offset="0%" stop-color="#60E3F8" />
        <stop offset="52%" stop-color="#0EA5E9" />
        <stop offset="100%" stop-color="#0284C7" />
      </linearGradient>
      <linearGradient :id="id('res-mid-v')" x1="4" y1="12" x2="20" y2="17" gradientUnits="userSpaceOnUse">
        <stop offset="0%" stop-color="#38BDF8" />
        <stop offset="100%" stop-color="#0284C7" />
      </linearGradient>
      <linearGradient :id="id('res-bot-v')" x1="4" y1="16" x2="20" y2="21" gradientUnits="userSpaceOnUse">
        <stop offset="0%" stop-color="#0EA5E9" />
        <stop offset="100%" stop-color="#0369A1" />
      </linearGradient>

      <!-- 7. Settings (Brushed Space-Titanium Dial + Emerald Jewel Core) -->
      <linearGradient :id="id('set-v1')" x1="4" y1="3" x2="20" y2="21" gradientUnits="userSpaceOnUse">
        <stop offset="0%" stop-color="#7A889E" />
        <stop offset="50%" stop-color="#4B586E" />
        <stop offset="100%" stop-color="#2B3648" />
      </linearGradient>
      <linearGradient :id="id('set-bevel')" x1="5" y1="3" x2="17" y2="16" gradientUnits="userSpaceOnUse">
        <stop offset="0%" stop-color="#FFFFFF" stop-opacity="0.34" />
        <stop offset="100%" stop-color="#FFFFFF" stop-opacity="0" />
      </linearGradient>
      <linearGradient :id="id('set-core-r')" x1="10" y1="10" x2="14" y2="14" gradientUnits="userSpaceOnUse">
        <stop offset="0%" stop-color="#63DAB4" />
        <stop offset="100%" stop-color="#1FA57C" />
      </linearGradient>
      <linearGradient :id="id('set-core-v')" x1="9.5" y1="9.5" x2="14.5" y2="14.5" gradientUnits="userSpaceOnUse">
        <stop offset="0%" stop-color="#5CF2C4" />
        <stop offset="55%" stop-color="#18BD8B" />
        <stop offset="100%" stop-color="#059669" />
      </linearGradient>

      <!-- 8. Platform Admin (Deep Royal Governance Shield) -->
      <linearGradient :id="id('adm-v1')" x1="4" y1="3" x2="20" y2="21" gradientUnits="userSpaceOnUse">
        <stop offset="0%" stop-color="#747DFC" />
        <stop offset="52%" stop-color="#4F46E5" />
        <stop offset="100%" stop-color="#312E81" />
      </linearGradient>
      <linearGradient :id="id('adm-facet-r')" x1="12" y1="3" x2="20" y2="20" gradientUnits="userSpaceOnUse">
        <stop offset="0%" stop-color="#A6ACFA" stop-opacity="0.6" />
        <stop offset="100%" stop-color="#6F76D6" stop-opacity="0.28" />
      </linearGradient>
      <linearGradient :id="id('adm-facet-v')" x1="12" y1="3" x2="20" y2="20" gradientUnits="userSpaceOnUse">
        <stop offset="0%" stop-color="#FFFFFF" stop-opacity="0.26" />
        <stop offset="100%" stop-color="#FFFFFF" stop-opacity="0.06" />
      </linearGradient>

      <!-- 9. Workspace MCP (Cobalt-Azure Modular Connector) -->
      <linearGradient :id="id('mcp-v1')" x1="6" y1="6" x2="18" y2="20" gradientUnits="userSpaceOnUse">
        <stop offset="0%" stop-color="#4DA3FF" />
        <stop offset="54%" stop-color="#2563EB" />
        <stop offset="100%" stop-color="#1A49B8" />
      </linearGradient>
      <linearGradient :id="id('mcp-prong-r')" x1="8" y1="2.5" x2="16" y2="8" gradientUnits="userSpaceOnUse">
        <stop offset="0%" stop-color="#9BD3F4" />
        <stop offset="100%" stop-color="#5FA9DF" />
      </linearGradient>
      <linearGradient :id="id('mcp-prong-v')" x1="8" y1="2.5" x2="16" y2="8" gradientUnits="userSpaceOnUse">
        <stop offset="0%" stop-color="#7DD3FC" />
        <stop offset="100%" stop-color="#2563EB" />
      </linearGradient>
      <linearGradient :id="id('mcp-core-r')" x1="10.5" y1="12" x2="13.5" y2="15" gradientUnits="userSpaceOnUse">
        <stop offset="0%" stop-color="#89D3F6" />
        <stop offset="100%" stop-color="#4594CE" />
      </linearGradient>
      <linearGradient :id="id('mcp-core-v')" x1="10.5" y1="12" x2="13.5" y2="15" gradientUnits="userSpaceOnUse">
        <stop offset="0%" stop-color="#FFFFFF" />
        <stop offset="100%" stop-color="#DBEAFE" />
      </linearGradient>

      <!-- 10. Community (KIKO Brand Twin Connection) -->
      <linearGradient :id="id('com-v1')" x1="3" y1="4" x2="16" y2="20" gradientUnits="userSpaceOnUse">
        <stop offset="0%" stop-color="#3FDCA9" />
        <stop offset="55%" stop-color="#15B483" />
        <stop offset="100%" stop-color="#05865E" />
      </linearGradient>
      <linearGradient :id="id('com-back-r')" x1="14" y1="6" x2="21" y2="20" gradientUnits="userSpaceOnUse">
        <stop offset="0%" stop-color="#9BE1C9" />
        <stop offset="100%" stop-color="#5AC09F" />
      </linearGradient>
      <linearGradient :id="id('com-back-v')" x1="14" y1="6" x2="21" y2="20" gradientUnits="userSpaceOnUse">
        <stop offset="0%" stop-color="#86EFCE" />
        <stop offset="100%" stop-color="#28C392" />
      </linearGradient>

      <!-- 11. Projects (Indigo-Cobalt Folder + Workspace Layers) -->
      <linearGradient :id="id('proj-v1')" x1="3" y1="5" x2="21" y2="20" gradientUnits="userSpaceOnUse">
        <stop offset="0%" stop-color="#60A5FA" />
        <stop offset="52%" stop-color="#3B82F6" />
        <stop offset="100%" stop-color="#1D4ED8" />
      </linearGradient>
      <linearGradient :id="id('proj-tab-r')" x1="3" y1="4" x2="14" y2="9" gradientUnits="userSpaceOnUse">
        <stop offset="0%" stop-color="#A8C5E8" />
        <stop offset="100%" stop-color="#769CC9" />
      </linearGradient>
      <linearGradient :id="id('proj-tab-v')" x1="3" y1="4" x2="14" y2="9" gradientUnits="userSpaceOnUse">
        <stop offset="0%" stop-color="#93C5FD" />
        <stop offset="100%" stop-color="#2563EB" />
      </linearGradient>

      <!-- 12. IM Channels (Teal-Emerald Omnichannel Signal Hub) -->
      <linearGradient :id="id('ch-v1')" x1="3" y1="4" x2="21" y2="20" gradientUnits="userSpaceOnUse">
        <stop offset="0%" stop-color="#34D399" />
        <stop offset="52%" stop-color="#10B981" />
        <stop offset="100%" stop-color="#047857" />
      </linearGradient>
      <linearGradient :id="id('ch-node-r')" x1="14" y1="3" x2="21" y2="11" gradientUnits="userSpaceOnUse">
        <stop offset="0%" stop-color="#9ADAC3" />
        <stop offset="100%" stop-color="#5DB596" />
      </linearGradient>
      <linearGradient :id="id('ch-node-v')" x1="14" y1="3" x2="21" y2="11" gradientUnits="userSpaceOnUse">
        <stop offset="0%" stop-color="#6EE7B7" />
        <stop offset="100%" stop-color="#059669" />
      </linearGradient>
    </defs>

    <!-- 1. 首页 (Home Pavilion) -->
    <template v-if="resolvedKind === 'market'">
      <g class="ri-rest">
        <path
          d="M4.55 10.65L11.12 4.88C11.62 4.44 12.38 4.44 12.88 4.88L19.45 10.65C19.8 10.96 20 11.4 20 11.88V18.15C20 19.72 18.72 21 17.15 21H6.85C5.28 21 4 19.72 4 18.15V11.88C4 11.4 4.2 10.96 4.55 10.65Z"
          :fill="`url(#${id('stone')})`"
        />
        <path
          d="M4.55 10.65L11.12 4.88C11.62 4.44 12.38 4.44 12.88 4.88L19.45 10.65C19.8 10.96 20 11.4 20 11.88V13.6H4V11.88C4 11.4 4.2 10.96 4.55 10.65Z"
          :fill="`url(#${id('spec-soft')})`"
        />
        <path
          d="M2.85 10.85L10.72 4.02C11.45 3.38 12.55 3.38 13.28 4.02L21.15 10.85"
          :stroke="`url(#${id('stone')})`"
          stroke-width="2.1"
          stroke-linecap="round"
          stroke-linejoin="round"
        />
        <path
          d="M9.35 21V15.45C9.35 13.99 10.54 12.8 12 12.8C13.46 12.8 14.65 13.99 14.65 15.45V21H9.35Z"
          :fill="`url(#${id('home-door-r')})`"
        />
      </g>
      <g class="ri-vivid">
        <path
          d="M4.55 10.65L11.12 4.88C11.62 4.44 12.38 4.44 12.88 4.88L19.45 10.65C19.8 10.96 20 11.4 20 11.88V18.15C20 19.72 18.72 21 17.15 21H6.85C5.28 21 4 19.72 4 18.15V11.88C4 11.4 4.2 10.96 4.55 10.65Z"
          :fill="`url(#${id('home-v1')})`"
        />
        <path
          d="M4.55 10.65L11.12 4.88C11.62 4.44 12.38 4.44 12.88 4.88L19.45 10.65C19.8 10.96 20 11.4 20 11.88V13.8H4V11.88C4 11.4 4.2 10.96 4.55 10.65Z"
          :fill="`url(#${id('spec')})`"
        />
        <path
          d="M2.85 10.85L10.72 4.02C11.45 3.38 12.55 3.38 13.28 4.02L21.15 10.85"
          :stroke="`url(#${id('home-roof')})`"
          stroke-width="2.1"
          stroke-linecap="round"
          stroke-linejoin="round"
        />
        <path
          d="M9.35 21V15.45C9.35 13.99 10.54 12.8 12 12.8C13.46 12.8 14.65 13.99 14.65 15.45V21H9.35Z"
          :fill="`url(#${id('home-door-v')})`"
        />
      </g>
    </template>

    <!-- 2. AI 员工 (AI Teammate + Bold Luminous AI Spark) -->
    <template v-else-if="resolvedKind === 'employees'">
      <g class="ri-rest">
        <path
          d="M15.75 14.45C18.55 14.75 20.8 16.68 20.8 19.22C20.8 20.1 20.08 20.8 19.2 20.8H16.95C17.4 20.22 17.68 19.48 17.68 18.65C17.68 16.88 16.95 15.4 15.75 14.45Z"
          :fill="`url(#${id('stone-soft')})`"
        />
        <circle cx="9.4" cy="8.35" r="3.7" :fill="`url(#${id('stone')})`" />
        <circle cx="9.4" cy="8.35" r="3.7" :fill="`url(#${id('spec-soft')})`" />
        <path
          d="M2.85 19.18C2.85 15.78 5.68 13.5 9.4 13.5C13.12 13.5 15.95 15.78 15.95 19.18C15.95 20.18 15.13 21 14.12 21H4.68C3.67 21 2.85 20.18 2.85 19.18Z"
          :fill="`url(#${id('stone')})`"
        />
        <path
          d="M17.85 2.25C18.52 4.75 19.25 5.48 21.75 6.15C19.25 6.82 18.52 7.55 17.85 10.05C17.18 7.55 16.45 6.82 13.95 6.15C16.45 5.48 17.18 4.75 17.85 2.25Z"
          :fill="`url(#${id('emp-star-r')})`"
        />
      </g>
      <g class="ri-vivid">
        <path
          d="M15.75 14.45C18.55 14.75 20.8 16.68 20.8 19.22C20.8 20.1 20.08 20.8 19.2 20.8H16.95C17.4 20.22 17.68 19.48 17.68 18.65C17.68 16.88 16.95 15.4 15.75 14.45Z"
          :fill="`url(#${id('emp-v2')})`"
          fill-opacity="0.9"
        />
        <circle cx="9.4" cy="8.35" r="3.7" :fill="`url(#${id('emp-v1')})`" />
        <circle cx="9.4" cy="8.35" r="3.7" :fill="`url(#${id('spec')})`" />
        <path
          d="M2.85 19.18C2.85 15.78 5.68 13.5 9.4 13.5C13.12 13.5 15.95 15.78 15.95 19.18C15.95 20.18 15.13 21 14.12 21H4.68C3.67 21 2.85 20.18 2.85 19.18Z"
          :fill="`url(#${id('emp-v1')})`"
        />
        <path
          d="M17.85 2.25C18.52 4.75 19.25 5.48 21.75 6.15C19.25 6.82 18.52 7.55 17.85 10.05C17.18 7.55 16.45 6.82 13.95 6.15C16.45 5.48 17.18 4.75 17.85 2.25Z"
          :fill="`url(#${id('emp-star-v')})`"
        />
      </g>
    </template>

    <!-- 3. 模板市场 (Dynamic Bento Gallery + Tilted Featured Jewel Tile) -->
    <template v-else-if="resolvedKind === 'templates'">
      <g class="ri-rest">
        <rect x="3.2" y="3.2" width="7.6" height="7.6" rx="2.4" :fill="`url(#${id('stone')})`" />
        <rect x="3.2" y="3.2" width="7.6" height="3.6" rx="2.2" :fill="`url(#${id('spec-soft')})`" />
        <rect x="3.2" y="13.2" width="7.6" height="7.6" rx="2.4" :fill="`url(#${id('stone-soft')})`" />
        <rect x="13.2" y="13.2" width="7.6" height="7.6" rx="2.4" :fill="`url(#${id('stone')})`" />
        <rect
          x="13.55"
          y="3.55"
          width="6.9"
          height="6.9"
          rx="2.15"
          transform="rotate(14 17 7)"
          :fill="`url(#${id('tpl-hero-r')})`"
        />
        <circle cx="17" cy="7" r="1.25" fill="#FFFFFF" fill-opacity="0.92" />
      </g>
      <g class="ri-vivid">
        <rect x="3.2" y="3.2" width="7.6" height="7.6" rx="2.4" :fill="`url(#${id('tpl-v1')})`" />
        <rect x="3.2" y="3.2" width="7.6" height="3.8" rx="2.2" :fill="`url(#${id('spec')})`" />
        <rect x="3.2" y="13.2" width="7.6" height="7.6" rx="2.4" :fill="`url(#${id('tpl-v2')})`" />
        <rect x="13.2" y="13.2" width="7.6" height="7.6" rx="2.4" :fill="`url(#${id('tpl-v1')})`" />
        <rect
          x="13.55"
          y="3.55"
          width="6.9"
          height="6.9"
          rx="2.15"
          transform="rotate(14 17 7)"
          :fill="`url(#${id('tpl-hero-v')})`"
        />
        <circle cx="17" cy="7" r="1.32" fill="#FFFFFF" fill-opacity="0.96" />
      </g>
    </template>

    <!-- 4. 对话 (Layered Frosted-Glass Dialogue Capsules) -->
    <template v-else-if="resolvedKind === 'chat'">
      <g class="ri-rest">
        <path
          d="M12.75 3.15H17.75C19.77 3.15 21.4 4.78 21.4 6.8V9.9C21.4 11.48 20.38 12.83 18.96 13.33L19.6 15.08C19.73 15.43 19.35 15.74 19.04 15.53L16.58 13.85H12.75C10.73 13.85 9.1 12.22 9.1 10.2V6.8C9.1 4.78 10.73 3.15 12.75 3.15Z"
          :fill="`url(#${id('chat-back-r')})`"
        />
        <path
          d="M6.4 7.35H13.6C15.7 7.35 17.4 9.05 17.4 11.15V14.85C17.4 16.95 15.7 18.65 13.6 18.65H7.65L4.18 20.72C3.8 20.94 3.34 20.6 3.46 20.18L4.28 17.95C3.25 17.24 2.6 16.12 2.6 14.85V11.15C2.6 9.05 4.3 7.35 6.4 7.35Z"
          :fill="`url(#${id('stone')})`"
        />
        <path
          d="M6.4 7.35H13.6C15.7 7.35 17.4 9.05 17.4 11.15V12.1H2.6V11.15C2.6 9.05 4.3 7.35 6.4 7.35Z"
          :fill="`url(#${id('spec-soft')})`"
        />
        <circle cx="7" cy="13" r="1.05" fill="#FFFFFF" fill-opacity="0.92" />
        <circle cx="10" cy="13" r="1.05" fill="#FFFFFF" fill-opacity="0.92" />
        <circle cx="13" cy="13" r="1.05" fill="#FFFFFF" fill-opacity="0.92" />
      </g>
      <g class="ri-vivid">
        <path
          d="M12.75 3.15H17.75C19.77 3.15 21.4 4.78 21.4 6.8V9.9C21.4 11.48 20.38 12.83 18.96 13.33L19.6 15.08C19.73 15.43 19.35 15.74 19.04 15.53L16.58 13.85H12.75C10.73 13.85 9.1 12.22 9.1 10.2V6.8C9.1 4.78 10.73 3.15 12.75 3.15Z"
          :fill="`url(#${id('chat-v2')})`"
        />
        <path
          d="M6.4 7.35H13.6C15.7 7.35 17.4 9.05 17.4 11.15V14.85C17.4 16.95 15.7 18.65 13.6 18.65H7.65L4.18 20.72C3.8 20.94 3.34 20.6 3.46 20.18L4.28 17.95C3.25 17.24 2.6 16.12 2.6 14.85V11.15C2.6 9.05 4.3 7.35 6.4 7.35Z"
          :fill="`url(#${id('chat-v1')})`"
        />
        <path
          d="M6.4 7.35H13.6C15.7 7.35 17.4 9.05 17.4 11.15V12.2H2.6V11.15C2.6 9.05 4.3 7.35 6.4 7.35Z"
          :fill="`url(#${id('spec')})`"
        />
        <circle cx="7" cy="13" r="1.08" fill="#FFFFFF" />
        <circle cx="10" cy="13" r="1.08" fill="#FFFFFF" />
        <circle cx="13" cy="13" r="1.08" fill="#FFFFFF" />
      </g>
    </template>

    <!-- 5. 任务 (Sculpted Task Card with True Transparent Cutout Moat + Check Seal) -->
    <template v-else-if="resolvedKind === 'tasks'">
      <g class="ri-rest">
        <g :mask="`url(#${id('task-cutout')})`">
          <rect x="3.5" y="3.8" width="13.9" height="16.4" rx="3.1" :fill="`url(#${id('stone')})`" />
          <rect x="3.5" y="3.8" width="13.9" height="5.8" rx="3.1" :fill="`url(#${id('spec-soft')})`" />
          <rect x="6.4" y="8.4" width="7.9" height="1.75" rx="0.88" fill="#FFFFFF" fill-opacity="0.86" />
          <rect x="6.4" y="11.9" width="4.9" height="1.75" rx="0.88" fill="#FFFFFF" fill-opacity="0.68" />
        </g>
        <rect x="7.35" y="2.55" width="6.2" height="2.6" rx="1.3" :fill="`url(#${id('stone-soft')})`" />
        <circle cx="16.45" cy="16.45" r="4.5" :fill="`url(#${id('task-seal-r')})`" />
        <path
          d="M14.42 16.5L15.82 17.9L18.62 15.08"
          stroke="#FFFFFF"
          stroke-width="1.8"
          stroke-linecap="round"
          stroke-linejoin="round"
        />
      </g>
      <g class="ri-vivid">
        <g :mask="`url(#${id('task-cutout')})`">
          <rect x="3.5" y="3.8" width="13.9" height="16.4" rx="3.1" :fill="`url(#${id('task-v1')})`" />
          <rect x="3.5" y="3.8" width="13.9" height="6.2" rx="3.1" :fill="`url(#${id('spec')})`" />
          <rect x="6.4" y="8.4" width="7.9" height="1.75" rx="0.88" fill="#FFFFFF" fill-opacity="0.95" />
          <rect x="6.4" y="11.9" width="4.9" height="1.75" rx="0.88" fill="#FFFFFF" fill-opacity="0.8" />
        </g>
        <rect x="7.35" y="2.55" width="6.2" height="2.6" rx="1.3" :fill="`url(#${id('task-clip-v')})`" />
        <circle cx="16.45" cy="16.45" r="4.5" :fill="`url(#${id('task-seal-v')})`" />
        <path
          d="M14.42 16.5L15.82 17.9L18.62 15.08"
          stroke="#FFFFFF"
          stroke-width="1.85"
          stroke-linecap="round"
          stroke-linejoin="round"
        />
      </g>
    </template>

    <!-- 6. 资源库 (Three Smooth Isometric Ceramic/Glass Planes) -->
    <template v-else-if="resolvedKind === 'resources'">
      <g class="ri-rest">
        <path
          d="M4.2 16.35L11.15 20.08C11.68 20.36 12.32 20.36 12.85 20.08L19.8 16.35"
          :stroke="`url(#${id('stone-soft')})`"
          stroke-width="2.2"
          stroke-linecap="round"
          stroke-linejoin="round"
        />
        <path
          d="M4.2 12.55L11.15 16.28C11.68 16.56 12.32 16.56 12.85 16.28L19.8 12.55"
          :stroke="`url(#${id('stone')})`"
          stroke-width="2.2"
          stroke-linecap="round"
          stroke-linejoin="round"
        />
        <path
          d="M11.15 3.15C11.68 2.86 12.32 2.86 12.85 3.15L20.12 7.08C20.85 7.47 20.85 8.51 20.12 8.91L12.85 12.83C12.32 13.12 11.68 13.12 11.15 12.83L3.88 8.91C3.15 8.51 3.15 7.47 3.88 7.08L11.15 3.15Z"
          :fill="`url(#${id('res-top-r')})`"
        />
      </g>
      <g class="ri-vivid">
        <path
          d="M4.2 16.35L11.15 20.08C11.68 20.36 12.32 20.36 12.85 20.08L19.8 16.35"
          :stroke="`url(#${id('res-bot-v')})`"
          stroke-width="2.25"
          stroke-linecap="round"
          stroke-linejoin="round"
        />
        <path
          d="M4.2 12.55L11.15 16.28C11.68 16.56 12.32 16.56 12.85 16.28L19.8 12.55"
          :stroke="`url(#${id('res-mid-v')})`"
          stroke-width="2.25"
          stroke-linecap="round"
          stroke-linejoin="round"
        />
        <path
          d="M11.15 3.15C11.68 2.86 12.32 2.86 12.85 3.15L20.12 7.08C20.85 7.47 20.85 8.51 20.12 8.91L12.85 12.83C12.32 13.12 11.68 13.12 11.15 12.83L3.88 8.91C3.15 8.51 3.15 7.47 3.88 7.08L11.15 3.15Z"
          :fill="`url(#${id('res-top-v')})`"
        />
        <path
          d="M11.15 3.15C11.68 2.86 12.32 2.86 12.85 3.15L20.12 7.08C20.85 7.47 20.85 8.51 20.12 8.91L12.85 12.83C12.32 13.12 11.68 13.12 11.15 12.83L3.88 8.91C3.15 8.51 3.15 7.47 3.88 7.08L11.15 3.15Z"
          :fill="`url(#${id('spec')})`"
        />
      </g>
    </template>

    <!-- 7. 设置 (Brushed Titanium 6-Lobe Precision Dial + Emerald Core Jewel) -->
    <template v-else-if="resolvedKind === 'settings'">
      <g class="ri-rest">
        <path
          d="M12 2.8C12.52 2.8 13.15 2.74 13.56 3.16C13.96 3.59 14.11 4.86 14.42 5.35C14.73 5.83 15.07 5.86 15.42 6.07C15.78 6.27 15.98 6.55 16.55 6.58C17.12 6.61 18.3 6.1 18.87 6.23C19.44 6.37 19.71 6.95 19.97 7.4C20.23 7.85 20.6 8.37 20.43 8.93C20.26 9.49 19.23 10.26 18.97 10.77C18.71 11.28 18.85 11.59 18.85 12C18.85 12.41 18.71 12.72 18.97 13.23C19.23 13.74 20.26 14.51 20.43 15.07C20.6 15.63 20.23 16.15 19.97 16.6C19.71 17.05 19.44 17.63 18.87 17.77C18.3 17.9 17.12 17.39 16.55 17.42C15.98 17.45 15.78 17.73 15.42 17.93C15.07 18.14 14.73 18.17 14.42 18.65C14.11 19.14 13.96 20.41 13.56 20.84C13.15 21.26 12.52 21.2 12 21.2C11.48 21.2 10.85 21.26 10.44 20.84C10.04 20.41 9.89 19.14 9.58 18.65C9.27 18.17 8.93 18.14 8.57 17.93C8.22 17.73 8.02 17.45 7.45 17.42C6.88 17.39 5.7 17.9 5.13 17.77C4.56 17.63 4.29 17.05 4.03 16.6C3.77 16.15 3.4 15.63 3.57 15.07C3.74 14.51 4.77 13.74 5.03 13.23C5.29 12.72 5.15 12.41 5.15 12C5.15 11.59 5.29 11.28 5.03 10.77C4.77 10.26 3.74 9.49 3.57 8.93C3.4 8.37 3.77 7.85 4.03 7.4C4.29 6.95 4.56 6.37 5.13 6.23C5.7 6.1 6.88 6.61 7.45 6.58C8.02 6.55 8.22 6.27 8.57 6.07C8.93 5.86 9.27 5.83 9.58 5.35C9.89 4.86 10.04 3.59 10.44 3.16C10.85 2.74 11.48 2.8 12 2.8Z"
          :fill="`url(#${id('stone')})`"
        />
        <circle cx="12" cy="12" r="4.2" fill="#FAFAF8" />
        <circle cx="12" cy="12" r="2.2" :fill="`url(#${id('set-core-r')})`" />
      </g>
      <g class="ri-vivid">
        <path
          d="M12 2.8C12.52 2.8 13.15 2.74 13.56 3.16C13.96 3.59 14.11 4.86 14.42 5.35C14.73 5.83 15.07 5.86 15.42 6.07C15.78 6.27 15.98 6.55 16.55 6.58C17.12 6.61 18.3 6.1 18.87 6.23C19.44 6.37 19.71 6.95 19.97 7.4C20.23 7.85 20.6 8.37 20.43 8.93C20.26 9.49 19.23 10.26 18.97 10.77C18.71 11.28 18.85 11.59 18.85 12C18.85 12.41 18.71 12.72 18.97 13.23C19.23 13.74 20.26 14.51 20.43 15.07C20.6 15.63 20.23 16.15 19.97 16.6C19.71 17.05 19.44 17.63 18.87 17.77C18.3 17.9 17.12 17.39 16.55 17.42C15.98 17.45 15.78 17.73 15.42 17.93C15.07 18.14 14.73 18.17 14.42 18.65C14.11 19.14 13.96 20.41 13.56 20.84C13.15 21.26 12.52 21.2 12 21.2C11.48 21.2 10.85 21.26 10.44 20.84C10.04 20.41 9.89 19.14 9.58 18.65C9.27 18.17 8.93 18.14 8.57 17.93C8.22 17.73 8.02 17.45 7.45 17.42C6.88 17.39 5.7 17.9 5.13 17.77C4.56 17.63 4.29 17.05 4.03 16.6C3.77 16.15 3.4 15.63 3.57 15.07C3.74 14.51 4.77 13.74 5.03 13.23C5.29 12.72 5.15 12.41 5.15 12C5.15 11.59 5.29 11.28 5.03 10.77C4.77 10.26 3.74 9.49 3.57 8.93C3.4 8.37 3.77 7.85 4.03 7.4C4.29 6.95 4.56 6.37 5.13 6.23C5.7 6.1 6.88 6.61 7.45 6.58C8.02 6.55 8.22 6.27 8.57 6.07C8.93 5.86 9.27 5.83 9.58 5.35C9.89 4.86 10.04 3.59 10.44 3.16C10.85 2.74 11.48 2.8 12 2.8Z"
          :fill="`url(#${id('set-v1')})`"
        />
        <path
          d="M12 2.8C12.52 2.8 13.15 2.74 13.56 3.16C13.96 3.59 14.11 4.86 14.42 5.35C14.73 5.83 15.07 5.86 15.42 6.07C15.78 6.27 15.98 6.55 16.55 6.58C17.12 6.61 18.3 6.1 18.87 6.23C19.44 6.37 19.71 6.95 19.97 7.4C20.23 7.85 20.6 8.37 20.43 8.93C20.26 9.49 19.23 10.26 18.97 10.77C18.71 11.28 18.85 11.59 18.85 12C18.85 12.41 18.71 12.72 18.97 13.23C19.23 13.74 20.26 14.51 20.43 15.07C20.6 15.63 20.23 16.15 19.97 16.6C19.71 17.05 19.44 17.63 18.87 17.77C18.3 17.9 17.12 17.39 16.55 17.42C15.98 17.45 15.78 17.73 15.42 17.93C15.07 18.14 14.73 18.17 14.42 18.65C14.11 19.14 13.96 20.41 13.56 20.84C13.15 21.26 12.52 21.2 12 21.2C11.48 21.2 10.85 21.26 10.44 20.84C10.04 20.41 9.89 19.14 9.58 18.65C9.27 18.17 8.93 18.14 8.57 17.93C8.22 17.73 8.02 17.45 7.45 17.42C6.88 17.39 5.7 17.9 5.13 17.77C4.56 17.63 4.29 17.05 4.03 16.6C3.77 16.15 3.4 15.63 3.57 15.07C3.74 14.51 4.77 13.74 5.03 13.23C5.29 12.72 5.15 12.41 5.15 12C5.15 11.59 5.29 11.28 5.03 10.77C4.77 10.26 3.74 9.49 3.57 8.93C3.4 8.37 3.77 7.85 4.03 7.4C4.29 6.95 4.56 6.37 5.13 6.23C5.7 6.1 6.88 6.61 7.45 6.58C8.02 6.55 8.22 6.27 8.57 6.07C8.93 5.86 9.27 5.83 9.58 5.35C9.89 4.86 10.04 3.59 10.44 3.16C10.85 2.74 11.48 2.8 12 2.8Z"
          :fill="`url(#${id('set-bevel')})`"
        />
        <circle cx="12" cy="12" r="4.3" fill="#FFFFFF" />
        <circle cx="12" cy="12" r="2.35" :fill="`url(#${id('set-core-v')})`" />
      </g>
    </template>

    <!-- 8. 平台管理 (Faceted Governance Shield) -->
    <template v-else-if="resolvedKind === 'platform-admin'">
      <g class="ri-rest">
        <path
          d="M12 2.65C12.22 2.65 12.44 2.7 12.64 2.79L18.95 5.62C19.59 5.91 20 6.55 20 7.25V11.9C20 16.52 16.82 19.86 12.62 21.25C12.22 21.38 11.78 21.38 11.38 21.25C7.18 19.86 4 16.52 4 11.9V7.25C4 6.55 4.41 5.91 5.05 5.62L11.36 2.79C11.56 2.7 11.78 2.65 12 2.65Z"
          :fill="`url(#${id('stone')})`"
        />
        <path
          d="M12 2.65C12.22 2.65 12.44 2.7 12.64 2.79L18.95 5.62C19.59 5.91 20 6.55 20 7.25V11.9C20 16.52 16.82 19.86 12.62 21.25C12.42 21.32 12.21 21.35 12 21.35V2.65Z"
          :fill="`url(#${id('adm-facet-r')})`"
        />
        <path
          d="M9.15 12.3L11.12 14.25L15.1 10.1"
          stroke="#FFFFFF"
          stroke-width="2"
          stroke-linecap="round"
          stroke-linejoin="round"
        />
      </g>
      <g class="ri-vivid">
        <path
          d="M12 2.65C12.22 2.65 12.44 2.7 12.64 2.79L18.95 5.62C19.59 5.91 20 6.55 20 7.25V11.9C20 16.52 16.82 19.86 12.62 21.25C12.22 21.38 11.78 21.38 11.38 21.25C7.18 19.86 4 16.52 4 11.9V7.25C4 6.55 4.41 5.91 5.05 5.62L11.36 2.79C11.56 2.7 11.78 2.65 12 2.65Z"
          :fill="`url(#${id('adm-v1')})`"
        />
        <path
          d="M12 2.65C12.22 2.65 12.44 2.7 12.64 2.79L18.95 5.62C19.59 5.91 20 6.55 20 7.25V11.9C20 16.52 16.82 19.86 12.62 21.25C12.42 21.32 12.21 21.35 12 21.35V2.65Z"
          :fill="`url(#${id('adm-facet-v')})`"
        />
        <path
          d="M9.15 12.3L11.12 14.25L15.1 10.1"
          stroke="#FFFFFF"
          stroke-width="2.05"
          stroke-linecap="round"
          stroke-linejoin="round"
        />
      </g>
    </template>

    <!-- 9. 工作区 MCP 接入 (Modular Protocol Plug) -->
    <template v-else-if="resolvedKind === 'mcp'">
      <g class="ri-rest" transform="rotate(45 12 12)">
        <rect x="8.05" y="2.6" width="2.35" height="5.1" rx="1.15" :fill="`url(#${id('mcp-prong-r')})`" />
        <rect x="13.6" y="2.6" width="2.35" height="5.1" rx="1.15" :fill="`url(#${id('mcp-prong-r')})`" />
        <rect x="10.8" y="17.2" width="2.4" height="4.4" rx="1.2" :fill="`url(#${id('stone-soft')})`" />
        <rect x="5.4" y="7.1" width="13.2" height="3.3" rx="1.65" :fill="`url(#${id('stone')})`" />
        <path
          d="M6.65 10.1H17.35V13.15C17.35 15.95 15.05 18.1 12 18.1C8.95 18.1 6.65 15.95 6.65 13.15V10.1Z"
          :fill="`url(#${id('stone')})`"
        />
        <rect x="5.4" y="7.1" width="13.2" height="2.7" rx="1.35" :fill="`url(#${id('spec-soft')})`" />
        <circle cx="12" cy="13.65" r="1.8" :fill="`url(#${id('mcp-core-r')})`" />
      </g>
      <g class="ri-vivid" transform="rotate(45 12 12)">
        <rect x="8.05" y="2.6" width="2.35" height="5.1" rx="1.15" :fill="`url(#${id('mcp-prong-v')})`" />
        <rect x="13.6" y="2.6" width="2.35" height="5.1" rx="1.15" :fill="`url(#${id('mcp-prong-v')})`" />
        <rect x="10.8" y="17.2" width="2.4" height="4.4" rx="1.2" :fill="`url(#${id('mcp-prong-v')})`" />
        <rect x="5.4" y="7.1" width="13.2" height="3.3" rx="1.65" :fill="`url(#${id('mcp-v1')})`" />
        <path
          d="M6.65 10.1H17.35V13.15C17.35 15.95 15.05 18.1 12 18.1C8.95 18.1 6.65 15.95 6.65 13.15V10.1Z"
          :fill="`url(#${id('mcp-v1')})`"
        />
        <rect x="5.4" y="7.1" width="13.2" height="2.7" rx="1.35" :fill="`url(#${id('spec')})`" />
        <circle cx="12" cy="13.65" r="1.85" :fill="`url(#${id('mcp-core-v')})`" />
      </g>
    </template>

    <!-- 11. Projects -->
    <template v-else-if="resolvedKind === 'projects'">
      <g class="ri-rest">
        <path
          d="M3.2 7.2C3.2 5.65 4.45 4.4 6 4.4H9.65C10.32 4.4 10.96 4.7 11.38 5.22L12.5 6.6H18C19.55 6.6 20.8 7.85 20.8 9.4V10.6H3.2V7.2Z"
          :fill="`url(#${id('proj-tab-r')})`"
        />
        <rect x="3.2" y="8.6" width="17.6" height="11.2" rx="2.8" :fill="`url(#${id('stone')})`" />
        <rect x="3.2" y="8.6" width="17.6" height="4.2" rx="2.4" :fill="`url(#${id('spec-soft')})`" />
        <rect x="6.5" y="13.2" width="11" height="1.8" rx="0.9" fill="#FFFFFF" fill-opacity="0.88" />
      </g>
      <g class="ri-vivid">
        <path
          d="M3.2 7.2C3.2 5.65 4.45 4.4 6 4.4H9.65C10.32 4.4 10.96 4.7 11.38 5.22L12.5 6.6H18C19.55 6.6 20.8 7.85 20.8 9.4V10.6H3.2V7.2Z"
          :fill="`url(#${id('proj-tab-v')})`"
        />
        <rect x="3.2" y="8.6" width="17.6" height="11.2" rx="2.8" :fill="`url(#${id('proj-v1')})`" />
        <rect x="3.2" y="8.6" width="17.6" height="4.4" rx="2.4" :fill="`url(#${id('spec')})`" />
        <rect x="6.5" y="13.2" width="11" height="1.8" rx="0.9" fill="#FFFFFF" fill-opacity="0.95" />
      </g>
    </template>

    <!-- 12. IM Channels -->
    <template v-else-if="resolvedKind === 'channels'">
      <g class="ri-rest">
        <circle cx="17.4" cy="6.6" r="3.1" :fill="`url(#${id('ch-node-r')})`" />
        <path
          d="M5.2 6.8H13.2C14.8 6.8 16.1 8.1 16.1 9.7V15.1C16.1 16.7 14.8 18 13.2 18H8.1L4.6 20.1C4.22 20.32 3.76 19.98 3.88 19.55L4.52 17.35C3.6 16.72 3 15.68 3 14.5V9.7C3 8.1 4.02 6.8 5.2 6.8Z"
          :fill="`url(#${id('stone')})`"
        />
        <rect x="6.2" y="11" width="6.8" height="1.65" rx="0.82" fill="#FFFFFF" fill-opacity="0.9" />
        <rect x="6.2" y="13.9" width="4.5" height="1.65" rx="0.82" fill="#FFFFFF" fill-opacity="0.72" />
      </g>
      <g class="ri-vivid">
        <circle cx="17.4" cy="6.6" r="3.1" :fill="`url(#${id('ch-node-v')})`" />
        <path
          d="M5.2 6.8H13.2C14.8 6.8 16.1 8.1 16.1 9.7V15.1C16.1 16.7 14.8 18 13.2 18H8.1L4.6 20.1C4.22 20.32 3.76 19.98 3.88 19.55L4.52 17.35C3.6 16.72 3 15.68 3 14.5V9.7C3 8.1 4.02 6.8 5.2 6.8Z"
          :fill="`url(#${id('ch-v1')})`"
        />
        <rect x="6.2" y="11" width="6.8" height="1.65" rx="0.82" fill="#FFFFFF" fill-opacity="0.96" />
        <rect x="6.2" y="13.9" width="4.5" height="1.65" rx="0.82" fill="#FFFFFF" fill-opacity="0.82" />
      </g>
    </template>

    <!-- 10. 联系我们 (KIKO Community Connection) -->
    <template v-else>
      <g class="ri-rest">
        <circle cx="16.1" cy="8.4" r="2.75" :fill="`url(#${id('com-back-r')})`" />
        <path
          d="M15.45 13.15C18.55 13.2 21.2 15.18 21.2 18.22C21.2 19.1 20.48 19.8 19.6 19.8H16.05C16.55 19.12 16.85 18.25 16.85 17.28C16.85 15.58 16.28 14.12 15.45 13.15Z"
          :fill="`url(#${id('com-back-r')})`"
        />
        <circle cx="9.2" cy="7.6" r="3.45" :fill="`url(#${id('stone')})`" />
        <circle cx="9.2" cy="7.6" r="3.45" :fill="`url(#${id('spec-soft')})`" />
        <path
          d="M2.8 18.42C2.8 15.12 5.58 12.92 9.2 12.92C12.82 12.92 15.6 15.12 15.6 18.42C15.6 19.4 14.8 20.2 13.82 20.2H4.58C3.6 20.2 2.8 19.4 2.8 18.42Z"
          :fill="`url(#${id('stone')})`"
        />
      </g>
      <g class="ri-vivid">
        <circle cx="16.1" cy="8.4" r="2.75" :fill="`url(#${id('com-back-v')})`" />
        <path
          d="M15.45 13.15C18.55 13.2 21.2 15.18 21.2 18.22C21.2 19.1 20.48 19.8 19.6 19.8H16.05C16.55 19.12 16.85 18.25 16.85 17.28C16.85 15.58 16.28 14.12 15.45 13.15Z"
          :fill="`url(#${id('com-back-v')})`"
        />
        <circle cx="9.2" cy="7.6" r="3.45" :fill="`url(#${id('com-v1')})`" />
        <circle cx="9.2" cy="7.6" r="3.45" :fill="`url(#${id('spec')})`" />
        <path
          d="M2.8 18.42C2.8 15.12 5.58 12.92 9.2 12.92C12.82 12.92 15.6 15.12 15.6 18.42C15.6 19.4 14.8 20.2 13.82 20.2H4.58C3.6 20.2 2.8 19.4 2.8 18.42Z"
          :fill="`url(#${id('com-v1')})`"
        />
      </g>
    </template>
  </svg>
</template>

<style scoped>
.rail-nav-icon {
  display: block;
  width: 23px;
  height: 23px;
  overflow: visible;
  transition: transform 200ms cubic-bezier(0.22, 1, 0.36, 1), filter 200ms cubic-bezier(0.22, 1, 0.36, 1);
}

.ri-rest {
  opacity: calc(1 - var(--rail-icon-vivid, 0));
  transition: opacity 200ms cubic-bezier(0.22, 1, 0.36, 1);
}

.ri-vivid {
  opacity: var(--rail-icon-vivid, 0);
  transition: opacity 200ms cubic-bezier(0.22, 1, 0.36, 1);
}

.rail-nav-icon.is-active .ri-rest {
  opacity: 0;
}

.rail-nav-icon.is-active .ri-vivid {
  opacity: 1;
}

@media (prefers-reduced-motion: reduce) {
  .rail-nav-icon,
  .ri-rest,
  .ri-vivid {
    transition: none;
  }
}
</style>
