<script setup lang="ts">
import { computed, ref } from 'vue';
import type { HeroOrbitEmployee } from './HomeEmployeeOrbit.vue';
import { useI18n } from '../../i18n';
import { resolveD2AvatarUrl } from '../../types';

const props = defineProps<{ employees: HeroOrbitEmployee[] }>();
const emit = defineEmits<{ preview: [employee: HeroOrbitEmployee]; hire: [employee: HeroOrbitEmployee] }>();
const { t } = useI18n();
const selection = ref(2);
const activeId = ref('');
function activate(id: string) {
  activeId.value = matchMedia('(prefers-reduced-motion: reduce)').matches ? '' : id;
}
const cards = computed(() => {
  const list = props.employees;
  return [-2, -1, 0, 1, 2].map(offset => {
    const index = (selection.value + offset + list.length) % list.length;
    return { employee: list[index]!, index, offset };
  });
});
function step(direction: number) {
  activeId.value = '';
  const count = props.employees.length;
  selection.value = (selection.value + direction + count) % count;
}
let startX = 0;
function startSwipe(event: TouchEvent) {
  startX = event.touches[0]!.clientX;
}
function swipe(event: TouchEvent) {
  const distance = startX - event.changedTouches[0]!.clientX;
  if (Math.abs(distance) > 40) step(Math.sign(distance));
}
</script>

<template>
  <div class="roles deck" role="group" :aria-label="t('home.hot.title')">
    <button type="button" class="turn prev" :aria-label="t('home.hot.prev')" @click="step(-1)" />
    <div id="home-hot-rail" class="roles-track" @touchstart.passive="startSwipe" @touchend.passive="swipe">
      <article v-for="{ employee, index, offset } in cards" :key="employee.id" class="orbit-card"
        :class="['color-' + index % 5, { outer: Math.abs(offset) === 2 }]" @mouseenter="activate(employee.id)" @mouseleave="activeId = ''"
        @focusin="activate(employee.id)" @focusout="activeId = ''"
        :style="{ '--offset': offset, '--distance': Math.abs(offset) }">
        <button type="button" class="portrait" :aria-label="t('home.orbit.previewAria', { name: employee.fullName })"
          :title="employee.fullName" @click="emit('preview', employee)">
          <span class="signature" aria-hidden="true"><b>KIKO</b><i /></span>
          <img :src="resolveD2AvatarUrl(employee.avatar, activeId !== employee.id)" :alt="employee.fullName" width="180" height="180" draggable="false" />
          <strong>{{ employee.name }}</strong>
        </button>
        <button type="button" class="hire" :aria-label="t('home.orbit.hireAria', { name: employee.fullName })" @click="emit('hire', employee)">
          {{ t('home.orbit.hire') }}
        </button>
      </article>
    </div>
    <button type="button" class="turn next" :aria-label="t('home.hot.next')" @click="step(1)" />
  </div>
</template>

<style scoped>
.orbit-card {
  width: var(--card);
  display: flex;
  flex-direction: column;
  align-items: center;
  border-radius: 21px;
  border: 1px solid var(--home-line);
  transition: transform .4s var(--home-ease), box-shadow .3s;
}
.portrait { width: 100%; display: grid; min-width: 0; }
.portrait img { width: 100%; height: auto; aspect-ratio: 1; border-radius: 14px; object-fit: cover; }
.portrait strong {
  display: block; padding: 14px 2px 10px; overflow: hidden; text-overflow: ellipsis; white-space: nowrap;
  font-size: 15px; line-height: 1.4; letter-spacing: -.02em;
}
.turn {
  width: 42px; height: 42px; position: absolute; inset-block-start: 50%; transform: translateY(-50%); z-index: 9;
  border-radius: 50%; background: var(--home-surface) !important; border: 1px solid var(--home-line) !important;
  box-shadow: 0 6px 16px -6px var(--home-shadow); display: grid; place-items: center;
}
.turn::before { content: ''; width: 8px; aspect-ratio: 1; border-block-start: 2px solid; border-inline-start: 2px solid; transform: rotate(-45deg); }
.prev { inset-inline-start: -14px; }
.next { inset-inline-end: -14px; }
.next::before { transform: rotate(135deg); }
.turn:hover { background: var(--home-mint) !important; color: var(--home-on-mint) !important; }
.deck { position: relative; --card: clamp(172px, min(15.7vw, 24svh), 224px); width: min(100%, calc(var(--card) * 5.4)); margin: 0 auto; }
.deck .roles-track { position: relative; display: block; height: calc(var(--card) * 1.84); overflow: visible; touch-action: pan-y; direction: ltr; }
.color-0 { --ink: #53e4aa; }
.color-1 { --ink: #c8b6ff; }
.color-2 { --ink: #ffbc92; }
.color-3 { --ink: #9bcbff; }
.color-4 { --ink: #ffda64; }
.deck .orbit-card {
  --lift: 0px;
  position: absolute;
  top: 7%; left: 50%;
  z-index: calc(4 - var(--distance));
  transform: translate(calc(-50% + var(--offset) * 89%), calc(var(--distance) * var(--distance) * 3% + var(--lift))) rotate(calc(var(--offset) * 7deg));
  background: linear-gradient(135deg, #ffffff39, transparent 40%), var(--ink);
  border-color: #fff9;
  box-shadow: inset 0 -3px 1px #32274924, 0 2px 2px #29172922, 0 18px 24px -13px #332b355e;
  color: #171815;
  padding: 0 calc(var(--card) * .08) calc(var(--card) * .075);
}
.deck .orbit-card:hover, .deck .orbit-card:focus-within { --lift: -12px; z-index: 6; }
.deck .signature { display: flex; pointer-events: none; align-items: center; height: calc(var(--card) * .18); justify-content: space-between; }
.signature b { font-size: 11px; font-weight: 900; letter-spacing: .06em; }
.signature i { width: 22%; height: 30%; background: repeating-linear-gradient(to right, #191916 0 1px, transparent 1px 3px, #191916 3px 5px, transparent 5px 7px); }
.signature::after { content: ''; position: absolute; top: 5%; left: 42%; width: 16%; height: 2.6%; border-radius: 16px; background: #413b3a; box-shadow: 0 1px 1px #fff, inset 0 2px 4px #000; }
.deck .portrait img { border: 1px solid #32274921; }
.deck .portrait strong { font-size: clamp(15px, 1.23vw, 18px); padding-block: .65em .5em; }
.deck .hire { border-radius: 32px; font-weight: 650; background: #141817 !important; color: #fff !important; font-size: 12px; padding: 4px 18px !important; }
.deck .hire:hover { background: white !important; color: #151515 !important; }
.deck .turn { top: 52%; }
.roles:dir(rtl) .turn::before { transform: rotate(45deg); }
.roles:dir(rtl) .next::before { transform: rotate(-135deg); }
.deck:dir(rtl) .orbit-card { direction: rtl; }
@media (max-width: 990px) {
  .deck { --card: clamp(156px, 18vw, 178px); }
  .deck .turn { top: 94%; }
  .deck .prev { inset-inline-start: 5%; }
  .deck .next { inset-inline-end: 5%; }
}
@media (max-width: 640px) {
  .deck { --card: clamp(143px, 40vw, 168px); margin-block-end: 12px; }
  .deck .outer { display: none; }
  .deck .turn { top: 12%; width: 32px; height: 32px; }
  .deck .prev { inset-inline-start: 8%; }
  .deck .next { inset-inline-end: 8%; }
  .deck .orbit-card {
    transform: translate(calc(-50% + var(--offset) * 83%), calc(var(--distance) * 10% + var(--lift))) rotate(calc(var(--offset) * 9deg)) scale(calc(1 - var(--distance) * .16));
  }
}
@media (prefers-reduced-motion: reduce) {
  .orbit-card { transition: none; }
}
</style>
