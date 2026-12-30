<script setup lang="ts">
import { computed, onMounted, onUnmounted, ref } from 'vue';
import HomeRoleCards from './HomeRoleCards.vue';
import { useI18n, type MessageKey } from '../../i18n';
import type { HomeTemplate, ScenarioKey } from '../../api/home';
import { isWarmPeachAvatar, resolveD2AvatarUrl, resolveDistinctTemplateAvatars, resolveTemplateAvatarPreset } from '../../types';

export interface HeroOrbitEmployee {
  id: string;
  name: string;
  fullName: string;
  avatar: string;
  template?: HomeTemplate | undefined;
  scenario?: ScenarioKey | undefined;
  hirePrompt?: string | undefined;
}

const props = defineProps<{
  templates: readonly HomeTemplate[];
  deck?: boolean;
  paused?: boolean;
}>();

const emit = defineEmits<{
  preview: [employee: HeroOrbitEmployee];
  hire: [employee: HeroOrbitEmployee];
}>();

const { t, locale } = useI18n();

const CONSTELLATION_COUNT = 12;

/** Short English display labels so floating badges stay crisp without clipping. */
const EN_SHORT_LABEL: Record<string, MessageKey> = {
  'business-analyst': 'home.orbit.short.businessAnalyst',
  'market-reporter': 'home.orbit.short.marketReporter',
  'meeting-coordinator': 'home.orbit.short.meetingCoordinator',
  'content-editor': 'home.orbit.short.contentEditor',
  'customer-followup': 'home.orbit.short.customerFollowup',
  'feedback-analyst': 'home.orbit.short.feedbackAnalyst',
  'release-assistant': 'home.orbit.short.releaseAssistant',
};

interface CuratedRole {
  id: string;
  avatar: string;
  nameKey: MessageKey;
  hirePromptKey: MessageKey;
  scenario?: ScenarioKey;
}

const CURATED_ROLES: readonly CuratedRole[] = [
  { id: 'support-agent', avatar: 'v3-016', nameKey: 'home.orbit.role.support', hirePromptKey: 'home.orbit.prompt.support', scenario: 'complaints' },
  { id: 'finance-ops', avatar: 'v3-019', nameKey: 'home.orbit.role.finance', hirePromptKey: 'home.orbit.prompt.finance' },
  { id: 'sre-oncall', avatar: 'v3-042', nameKey: 'home.orbit.role.sre', hirePromptKey: 'home.orbit.prompt.sre', scenario: 'incident' },
  { id: 'legal-reviewer', avatar: 'v3-057', nameKey: 'home.orbit.role.legal', hirePromptKey: 'home.orbit.prompt.legal' },
  { id: 'project-ops', avatar: 'v3-070', nameKey: 'home.orbit.role.ops', hirePromptKey: 'home.orbit.prompt.ops', scenario: 'meeting' },
];

function shortName(item: HomeTemplate): string {
  const shortKey = item.key ? EN_SHORT_LABEL[item.key] : undefined;
  if ((locale.value === 'en-US' || locale.value === 'ja-JP' || locale.value === 'ar-SA' || locale.value === 'vi-VN') && shortKey) return t(shortKey);
  return item.name;
}

function alternateByTone(items: HeroOrbitEmployee[]): HeroOrbitEmployee[] {
  const peach: HeroOrbitEmployee[] = [];
  const mint: HeroOrbitEmployee[] = [];
  for (const item of items) {
    if (isWarmPeachAvatar(item.avatar)) peach.push(item);
    else mint.push(item);
  }
  const ordered: HeroOrbitEmployee[] = [];
  while (peach.length || mint.length) {
    if (peach.length) ordered.push(peach.shift()!);
    if (mint.length) ordered.push(mint.shift()!);
  }
  return ordered;
}

const employees = computed<HeroOrbitEmployee[]>(() => {
  const list: HeroOrbitEmployee[] = [];
  const usedAvatars = new Set<string>();
  const slice = props.templates.slice(0, CONSTELLATION_COUNT);
  const resolvedAvatars = resolveDistinctTemplateAvatars(
    slice,
    item => item.avatar,
    item => item.key || item.id,
  );

  for (let i = 0; i < slice.length; i++) {
    const item = slice[i]!;
    const avatar = resolvedAvatars[i]!;
    list.push({
      id: item.key || item.id,
      name: shortName(item),
      fullName: item.name,
      avatar,
      template: avatar === item.avatar ? item : { ...item, avatar },
    });
    usedAvatars.add(avatar);
  }

  for (const role of CURATED_ROLES) {
    if (list.length >= CONSTELLATION_COUNT) break;
    const avatar = resolveTemplateAvatarPreset(role.avatar, role.id, usedAvatars);
    const label = t(role.nameKey);
    list.push({
      id: role.id,
      name: label,
      fullName: label,
      avatar,
      scenario: role.scenario,
      hirePrompt: t(role.hirePromptKey),
    });
    usedAvatars.add(avatar);
  }

  return alternateByTone(list);
});

// ---------- 3D depth-layered floating constellation ----------
type DepthTier = 'near' | 'mid' | 'far';

interface ConstellationSlot {
  /** Normalized position within the centered 1360x760 constellation field. */
  nx: number;
  ny: number;
  depth: DepthTier;
  scale: number;
  ampX: number;
  ampY: number;
  freqX: number;
  freqY: number;
  phaseX: number;
  phaseY: number;
  parallax: number;
}

/**
 * Asymmetrical 3-plane depth canopy inspired by Skydive's spatial agent canvas:
 * all 12 employees hover gently in the upper sky and upper-mid flanks with independent micro-motion,
 * leaving the lower canvas completely open beneath the floating command composer.
 */
const SLOTS: readonly ConstellationSlot[] = [
  // Top sky tier (6 employees across near / mid / far depth planes)
  { nx: 0.10, ny: 0.16, depth: 'mid', scale: 0.92, ampX: 4.5, ampY: 6.5, freqX: 0.44, freqY: 0.59, phaseX: 1.5, phaseY: 3.2, parallax: 7 },
  { nx: 0.25, ny: 0.14, depth: 'near', scale: 1.06, ampX: 5.0, ampY: 8.0, freqX: 0.42, freqY: 0.68, phaseX: 0.4, phaseY: 1.1, parallax: 12 },
  { nx: 0.41, ny: 0.11, depth: 'far', scale: 0.82, ampX: 3.0, ampY: 5.0, freqX: 0.35, freqY: 0.56, phaseX: 2.1, phaseY: 0.3, parallax: 4 },
  { nx: 0.575, ny: 0.135, depth: 'mid', scale: 0.93, ampX: 4.0, ampY: 6.5, freqX: 0.48, freqY: 0.62, phaseX: 3.7, phaseY: 2.4, parallax: 7 },
  { nx: 0.735, ny: 0.125, depth: 'near', scale: 1.07, ampX: 5.0, ampY: 8.0, freqX: 0.39, freqY: 0.72, phaseX: 5.1, phaseY: 4.0, parallax: 12 },
  { nx: 0.895, ny: 0.175, depth: 'mid', scale: 0.92, ampX: 4.5, ampY: 6.5, freqX: 0.41, freqY: 0.64, phaseX: 3.3, phaseY: 0.8, parallax: 7 },

  // Second upper-mid tier (6 employees framing the upper flanks & inner depth pockets; none at the bottom)
  { nx: 0.175, ny: 0.365, depth: 'near', scale: 1.05, ampX: 5.0, ampY: 7.5, freqX: 0.46, freqY: 0.66, phaseX: 2.9, phaseY: 5.2, parallax: 11 },
  { nx: 0.32, ny: 0.325, depth: 'far', scale: 0.80, ampX: 3.0, ampY: 5.0, freqX: 0.33, freqY: 0.52, phaseX: 4.4, phaseY: 1.8, parallax: 4 },
  { nx: 0.67, ny: 0.33, depth: 'far', scale: 0.80, ampX: 3.0, ampY: 5.0, freqX: 0.36, freqY: 0.54, phaseX: 5.6, phaseY: 3.9, parallax: 4 },
  { nx: 0.83, ny: 0.375, depth: 'near', scale: 1.05, ampX: 5.0, ampY: 7.5, freqX: 0.43, freqY: 0.70, phaseX: 1.9, phaseY: 4.7, parallax: 11 },
  { nx: 0.085, ny: 0.56, depth: 'mid', scale: 0.91, ampX: 4.0, ampY: 6.0, freqX: 0.37, freqY: 0.61, phaseX: 0.9, phaseY: 2.7, parallax: 6 },
  { nx: 0.915, ny: 0.55, depth: 'mid', scale: 0.91, ampX: 4.0, ampY: 6.0, freqX: 0.38, freqY: 0.58, phaseX: 4.8, phaseY: 1.5, parallax: 6 },
];

const stageRef = ref<HTMLElement>();
const stageWidth = ref(1360);
const stageHeight = ref(760);
const hoveredId = ref<string | null>(null);
const pointerX = ref(0);
const pointerY = ref(0);
// Per-card integrated clock and damped scale so hover glides cards forward and coasts them to rest.
const cardClocks = ref<number[]>(SLOTS.map(() => 0));
const cardScales = ref<number[]>(SLOTS.map(slot => slot.scale));

const isCompact = computed(() => stageWidth.value < 1120);

const placedEmployees = computed(() => {
  const list = employees.value;
  const w = stageWidth.value;
  const h = stageHeight.value;
  // Cap the constellation field width so ultrawide monitors keep the team framed tightly around the center.
  const fieldW = Math.min(1380, w);
  const offsetX = (w - fieldW) / 2;
  const px = pointerX.value;
  const py = pointerY.value;
  const clocks = cardClocks.value;
  const scales = cardScales.value;

  return list.map((employee, index) => {
    const slotIndex = index % SLOTS.length;
    const slot = SLOTS[slotIndex]!;
    const hovered = hoveredId.value === employee.id;
    const tSec = clocks[slotIndex] ?? 0;
    const baseX = offsetX + slot.nx * fieldW;
    const baseY = slot.ny * h;
    const dx = Math.sin(tSec * slot.freqX + slot.phaseX) * slot.ampX + px * slot.parallax;
    const dy = Math.cos(tSec * slot.freqY + slot.phaseY) * slot.ampY + py * slot.parallax * 0.7;
    return {
      employee,
      depth: slot.depth,
      hovered,
      x: baseX + dx,
      y: baseY + dy,
      scale: scales[slotIndex] ?? slot.scale,
    };
  });
});

let rafId = 0;
let lastFrame = 0;
let targetPointerX = 0;
let targetPointerY = 0;
let reducedMotion = false;
let observer: ResizeObserver | undefined;
let mediaQuery: MediaQueryList | undefined;
let hostHero: HTMLElement | null = null;
const cardSpeeds = SLOTS.map(() => 1);

function tick(now: number) {
  if (!lastFrame) lastFrame = now;
  const dt = Math.min(0.05, (now - lastFrame) / 1000);
  lastFrame = now;

  if (!isCompact.value) {
    const list = employees.value;
    const damp = Math.min(1, dt * 4.5);
    const hoverEase = Math.min(1, dt * 9.5);

    if (!reducedMotion) {
      pointerX.value += (targetPointerX - pointerX.value) * damp;
      pointerY.value += (targetPointerY - pointerY.value) * damp;
    }

    const nextClocks = cardClocks.value.slice();
    const nextScales = cardScales.value.slice();
    let changed = false;

    for (let i = 0; i < SLOTS.length; i++) {
      const slot = SLOTS[i]!;
      const emp = list[i];
      const hovered = Boolean(emp && hoveredId.value === emp.id);

      if (!reducedMotion) {
        const targetSpeed = props.paused || hovered ? 0 : 1;
        cardSpeeds[i] = (cardSpeeds[i] ?? 1) + (targetSpeed - (cardSpeeds[i] ?? 1)) * hoverEase;
        if ((cardSpeeds[i] ?? 0) > 0.002) {
          nextClocks[i] = (nextClocks[i] ?? 0) + dt * (cardSpeeds[i] ?? 0);
          changed = true;
        }
      }

      const targetScale = hovered ? Math.max(slot.scale + 0.09, 1.09) : slot.scale;
      const prevScale = nextScales[i] ?? slot.scale;
      if (Math.abs(targetScale - prevScale) > 0.0005) {
        nextScales[i] = prevScale + (targetScale - prevScale) * hoverEase;
        changed = true;
      } else if (prevScale !== targetScale) {
        nextScales[i] = targetScale;
        changed = true;
      }
    }

    if (changed) {
      cardClocks.value = nextClocks;
      cardScales.value = nextScales;
    }
  }
  rafId = requestAnimationFrame(tick);
}

function updateStageSize() {
  const el = stageRef.value;
  if (!el) return;
  const rect = el.getBoundingClientRect();
  if (rect.width > 0) stageWidth.value = rect.width;
  if (rect.height > 0) stageHeight.value = rect.height;
}

function onHeroPointerMove(event: MouseEvent) {
  if (reducedMotion || isCompact.value || !hostHero) return;
  const rect = hostHero.getBoundingClientRect();
  if (!rect.width || !rect.height) return;
  targetPointerX = ((event.clientX - rect.left) / rect.width - 0.5) * 2;
  targetPointerY = ((event.clientY - rect.top) / rect.height - 0.5) * 2;
}

function onHeroPointerLeave() {
  targetPointerX = 0;
  targetPointerY = 0;
}

function onMotionChange(event: MediaQueryListEvent) {
  reducedMotion = event.matches;
  if (reducedMotion) {
    targetPointerX = 0;
    targetPointerY = 0;
    pointerX.value = 0;
    pointerY.value = 0;
  }
}

onMounted(() => {
  if (props.deck) return;
  updateStageSize();
  if (typeof ResizeObserver !== 'undefined' && stageRef.value) {
    observer = new ResizeObserver(updateStageSize);
    observer.observe(stageRef.value);
  }
  hostHero = stageRef.value?.closest('section') ?? null;
  hostHero?.addEventListener('mousemove', onHeroPointerMove, { passive: true });
  hostHero?.addEventListener('mouseleave', onHeroPointerLeave, { passive: true });
  if (typeof matchMedia === 'function') {
    mediaQuery = matchMedia('(prefers-reduced-motion: reduce)');
    reducedMotion = mediaQuery.matches;
    mediaQuery.addEventListener?.('change', onMotionChange);
  }
  rafId = requestAnimationFrame(tick);
});

onUnmounted(() => {
  if (rafId) cancelAnimationFrame(rafId);
  observer?.disconnect();
  hostHero?.removeEventListener('mousemove', onHeroPointerMove);
  hostHero?.removeEventListener('mouseleave', onHeroPointerLeave);
  mediaQuery?.removeEventListener?.('change', onMotionChange);
});
</script>

<template>
  <HomeRoleCards v-if="deck" :employees="employees"
    @preview="emit('preview', $event)" @hire="emit('hire', $event)" />
  <div v-else ref="stageRef" class="employee-orbit" :class="{ 'is-compact': isCompact, 'is-dimmed': paused }" :aria-label="t('home.orbit.aria')" role="group">
    <div class="orbit-halo" aria-hidden="true" />

    <!-- Desktop: 3D depth-layered floating AI employee constellation -->
    <div v-if="!isCompact" class="orbit-ring">
      <article
        v-for="item in placedEmployees"
        :key="item.employee.id"
        class="orbit-card"
        :class="[`is-${item.depth}`, { 'is-hovered': item.hovered }]"
        :style="{ transform: `translate3d(${item.x.toFixed(1)}px, ${item.y.toFixed(1)}px, 0) translate(-50%, -50%) scale(${item.scale.toFixed(3)})` }"
        @mouseenter="hoveredId = item.employee.id"
        @mouseleave="hoveredId = hoveredId === item.employee.id ? null : hoveredId"
        @focusin="hoveredId = item.employee.id"
        @focusout="hoveredId = hoveredId === item.employee.id ? null : hoveredId"
      >
        <button
          type="button"
          class="orbit-portrait-btn"
          :title="item.employee.fullName"
          :aria-label="t('home.orbit.previewAria', { name: item.employee.fullName })"
          @click="emit('preview', item.employee)"
        >
          <span class="orbit-frame">
            <img :src="resolveD2AvatarUrl(item.employee.avatar, !item.hovered || reducedMotion || paused)" :alt="item.employee.fullName" width="88" height="88" loading="eager" />
          </span>
          <span class="orbit-name">{{ item.employee.name }}</span>
        </button>
        <button
          type="button"
          class="orbit-hire"
          :aria-label="t('home.orbit.hireAria', { name: item.employee.fullName })"
          @click="emit('hire', item.employee)"
        >
          {{ t('home.orbit.hire') }}
        </button>
      </article>
    </div>

    <!-- Tablet / Mobile: clean horizontally swipeable employee showcase directly under the hero -->
    <div v-else class="orbit-strip">
      <article v-for="employee in employees" :key="employee.id" class="orbit-card is-inline">
        <button
          type="button"
          class="orbit-portrait-btn"
          :title="employee.fullName"
          :aria-label="t('home.orbit.previewAria', { name: employee.fullName })"
          @click="emit('preview', employee)"
        >
          <span class="orbit-frame">
            <img :src="resolveD2AvatarUrl(employee.avatar, true)" :alt="employee.fullName" width="80" height="80" loading="lazy" />
          </span>
          <span class="orbit-name">{{ employee.name }}</span>
        </button>
        <button
          type="button"
          class="orbit-hire"
          :aria-label="t('home.orbit.hireAria', { name: employee.fullName })"
          @click="emit('hire', employee)"
        >
          {{ t('home.orbit.hire') }}
        </button>
      </article>
    </div>
  </div>
</template>

<style scoped>
.employee-orbit {
  position: absolute;
  inset: 0;
  pointer-events: none;
  z-index: 1;
  transition: opacity 240ms var(--home-ease);
}
.employee-orbit.is-dimmed .orbit-ring {
  opacity: 0.38;
}
.orbit-halo {
  position: absolute;
  inset: 0;
  pointer-events: none;
  background: var(--home-orbit-halo);
}
.orbit-ring {
  position: relative;
  width: 100%;
  height: 100%;
  transition: opacity 240ms var(--home-ease);
}

.orbit-card {
  position: absolute;
  top: 0;
  left: 0;
  width: 108px;
  display: flex;
  flex-direction: column;
  align-items: center;
  pointer-events: auto;
  will-change: transform;
  transition: opacity 240ms var(--home-ease);
}
.orbit-card.is-far {
  z-index: 2;
  opacity: 0.84;
}
.orbit-card.is-mid {
  z-index: 3;
  opacity: 0.94;
}
.orbit-card.is-near {
  z-index: 5;
  opacity: 1;
}
.orbit-card.is-hovered,
.orbit-card:focus-within {
  z-index: 28;
  opacity: 1;
}

.orbit-portrait-btn {
  display: flex;
  flex-direction: column;
  align-items: center;
  width: 100%;
  text-align: center;
  cursor: pointer;
}

.orbit-frame {
  display: block;
  width: 86px;
  height: 86px;
  border-radius: 17px;
  overflow: hidden;
  background: var(--home-surface);
  box-shadow: var(--home-orbit-shadow);
  outline: 1px solid var(--home-orbit-frame-line);
  outline-offset: -1px;
  transition: transform 280ms var(--home-ease), box-shadow 280ms var(--home-ease), outline-color 220ms var(--home-ease);
}
.orbit-card.is-near .orbit-frame {
  box-shadow: var(--home-orbit-shadow-near);
}
.orbit-frame img {
  width: 100%;
  height: 100%;
  object-fit: cover;
  object-position: center 18%;
  display: block;
  transition: transform 360ms var(--home-ease);
}
.orbit-card.is-hovered .orbit-frame,
.orbit-card:hover .orbit-frame,
.orbit-card:focus-within .orbit-frame {
  transform: translateY(-4px);
  box-shadow: var(--home-orbit-shadow-hover);
  outline-color: var(--home-mint-line);
}
.orbit-card.is-hovered .orbit-frame img,
.orbit-card:hover .orbit-frame img {
  transform: scale(1.05);
}

.orbit-name {
  margin-top: 6px;
  max-width: 112px;
  font-size: 12px;
  font-weight: 600;
  line-height: 1.3;
  color: var(--home-text-1);
  white-space: nowrap;
  overflow: hidden;
  text-overflow: ellipsis;
  letter-spacing: -0.01em;
  transition: color 180ms var(--home-ease);
}
.orbit-card.is-hovered .orbit-name,
.orbit-card:hover .orbit-name {
  color: var(--home-text);
}

.orbit-hire {
  margin-top: 5px;
  height: 26px;
  padding: 0 13px !important;
  border-radius: 999px;
  font-size: 12px;
  font-weight: 700;
  line-height: 1;
  white-space: nowrap;
  display: inline-flex;
  align-items: center;
  justify-content: center;
  background: var(--home-orbit-cta-bg) !important;
  color: var(--home-orbit-cta-text) !important;
  border: 1px solid var(--home-orbit-cta-line) !important;
  box-shadow: 0 2px 8px -3px var(--home-shadow);
  transition: background-color 180ms var(--home-ease), color 180ms var(--home-ease), border-color 180ms var(--home-ease), transform 180ms var(--home-ease), box-shadow 180ms var(--home-ease);
}
.orbit-card.is-hovered .orbit-hire,
.orbit-card:hover .orbit-hire,
.orbit-hire:hover,
.orbit-hire:focus-visible {
  background: var(--home-mint) !important;
  color: var(--home-on-mint) !important;
  border-color: var(--home-mint) !important;
  box-shadow: 0 6px 16px -6px rgba(43, 207, 153, 0.55);
}
.orbit-hire:active {
  transform: scale(0.96);
}

/* Compact / mobile mode sits naturally inside hero flow below the quick chips */
.employee-orbit.is-compact {
  position: relative;
  inset: auto;
  pointer-events: auto;
  width: 100%;
  margin-top: 28px;
}
.orbit-strip {
  position: relative;
  z-index: 2;
  display: flex;
  gap: 14px;
  overflow-x: auto;
  scroll-snap-type: x proximity;
  padding: 8px 16px 12px;
  scrollbar-width: none;
  justify-content: safe center;
}
.orbit-strip::-webkit-scrollbar {
  display: none;
}
.orbit-card.is-inline {
  position: relative;
  top: auto;
  left: auto;
  flex: none;
  width: 98px;
  opacity: 1;
  scroll-snap-align: center;
  transform: none;
}
.orbit-card.is-inline .orbit-frame {
  width: 78px;
  height: 78px;
  border-radius: 15px;
}
.orbit-card.is-inline .orbit-name {
  max-width: 98px;
}

@media (max-width: 1259px) {
  .orbit-card:not(.is-inline) {
    width: 98px;
  }
  .orbit-card:not(.is-inline) .orbit-frame {
    width: 76px;
    height: 76px;
    border-radius: 15px;
  }
  .orbit-card:not(.is-inline) .orbit-name {
    max-width: 100px;
    font-size: 12px;
  }
}

@media (prefers-reduced-motion: reduce) {
  .orbit-card,
  .orbit-frame,
  .orbit-frame img,
  .orbit-hire,
  .orbit-name,
  .orbit-ring {
    transition: none;
  }
}
</style>
