<script setup lang="ts">
import { computed } from 'vue';
import { useI18n } from '../../i18n';
import { pickText, type HomeMediaAction, type HomeMediaTile } from '../../api/home';

const props = defineProps<{ rows: HomeMediaTile[][] }>();
const emit = defineEmits<{ action: [action: HomeMediaAction] }>();
const { t, locale } = useI18n();

// Each row is rendered twice so the CSS marquee can loop seamlessly.
const loops = computed(() => props.rows.slice(0, 2).map((row, index) => ({ index, tiles: [...row, ...row] })));

function activate(tile: HomeMediaTile) {
  if (tile.action) emit('action', tile.action);
}
</script>

<template>
  <div class="media-wall" :aria-label="t('home.media.wallAria')" role="group">
    <div v-for="row in loops" :key="row.index" class="mq-row" :data-row="row.index">
      <div class="mq-track" :class="row.index % 2 ? 'is-right' : 'is-left'">
        <component
          :is="tile.action ? 'button' : 'div'"
          v-for="(tile, i) in row.tiles"
          :key="`${tile.id}-${i}`"
          class="mq-tile"
          :type="tile.action ? 'button' : undefined"
          :tabindex="i >= row.tiles.length / 2 ? -1 : undefined"
          :aria-hidden="i >= row.tiles.length / 2 ? 'true' : undefined"
          :aria-label="pickText(tile.label, locale)"
          @click="activate(tile)"
        >
          <video v-if="tile.type === 'video'" :src="tile.src" :poster="tile.poster" muted loop autoplay playsinline preload="metadata" />
          <img v-else :src="tile.src" alt="" loading="eager" decoding="async" />
          <span class="mq-label">{{ pickText(tile.label, locale) }}</span>
        </component>
      </div>
    </div>
  </div>
</template>

<style scoped>
.media-wall { display: flex; flex-direction: column; gap: 14px; }
.mq-row { overflow: hidden; width: 100%; }
.mq-track { display: flex; gap: 14px; width: max-content; will-change: transform; }
.mq-track.is-left { animation: home-mq-left 90s linear infinite; }
.mq-track.is-right { animation: home-mq-right 105s linear infinite; }
.mq-row:hover .mq-track, .mq-row:focus-within .mq-track { animation-play-state: paused; }
@keyframes home-mq-left { from { transform: translateX(0); } to { transform: translateX(-50%); } }
@keyframes home-mq-right { from { transform: translateX(-50%); } to { transform: translateX(0); } }
.mq-tile {
  position: relative; flex: none; height: var(--home-tile-h, 250px); padding: 0; border: 0;
  border-radius: 18px; overflow: hidden; background: var(--home-media-bg, #111); color: inherit; font: inherit;
}
button.mq-tile { cursor: pointer; }
.mq-tile img, .mq-tile video {
  display: block; height: 100%; width: auto;
  filter: var(--home-tile-filter, brightness(0.5) saturate(0.9));
  transition: filter 260ms var(--home-ease), transform 400ms var(--home-ease);
}
.mq-tile:hover img, .mq-tile:hover video, .mq-tile:focus-visible img, .mq-tile:focus-visible video { filter: none; transform: scale(1.03); }
.mq-tile:focus-visible { outline: 2px solid var(--home-mint); outline-offset: 2px; }
.mq-label {
  position: absolute; left: 12px; bottom: 12px; padding: 5px 11px; border-radius: 999px;
  background: var(--home-tile-label-bg); border: 1px solid var(--home-tile-label-line);
  backdrop-filter: blur(10px); -webkit-backdrop-filter: blur(10px);
  font-size: 13px; font-weight: 600; color: var(--home-tile-label-text); white-space: nowrap;
  transition: opacity 200ms var(--home-ease), background-color 200ms var(--home-ease), color 200ms var(--home-ease);
}
.mq-row[data-row="1"] .mq-label { opacity: 0; }
.mq-tile:hover .mq-label, .mq-tile:focus-visible .mq-label { opacity: 1; background: var(--home-mint); color: var(--home-on-mint); border-color: transparent; }
@media (max-width: 767px) { .mq-label { display: none; } }
@media (prefers-reduced-motion: reduce) {
  .mq-track.is-left, .mq-track.is-right { animation: none; }
  .mq-tile img, .mq-tile video { transition: none; }
}
</style>
