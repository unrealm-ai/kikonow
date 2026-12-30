<script setup lang="ts">
import { useI18n } from '../../i18n';

const { docsUrl, t } = useI18n();
const guides = [
  { topic: 'chat', slug: 'im-channels' },
  { topic: 'tools', slug: 'skills-and-mcp' },
  { topic: 'schedule', slug: 'automation-triggers' },
  { topic: 'approval', slug: 'human-in-the-loop' },
] as const;
</script>

<template>
  <section class="section connections" id="home-connections">
    <h2>{{ t('home.landing.connect') }}</h2>
    <div class="guides">
      <a v-for="{ topic, slug } in guides" :key="topic" :href="docsUrl(slug + '/')" :class="topic">
        <div class="illustration" aria-hidden="true">
          <template v-if="topic === 'chat'">
            <img v-for="channel in ['feishu', 'dingtalk', 'wecom']" :key="channel" width="62" height="62" alt="" :src="'/channel-logos/' + channel + '.png'" />
          </template>
          <template v-else-if="topic === 'tools'"><b>GitHub</b><i /><b>MCP</b></template>
          <template v-else-if="topic === 'schedule'"><b>08</b><em>:</em><b>30</b></template>
          <template v-else><i /><b>✓</b></template>
        </div>
        <h3>{{ t(`home.landing.${topic}`) }}</h3>
        <p>{{ t(`home.landing.${topic}Body`) }}</p>
      </a>
    </div>
  </section>
</template>

<style scoped>
h2 { margin: 0 0 30px; font-size: clamp(27px, 2.65vw, 40px); line-height: 1.25; letter-spacing: -.035em; }
.guides { display: grid; grid-template-columns: repeat(4, minmax(0, 1fr)); gap: clamp(16px, 1.8vw, 30px); }
a { display: block; color: inherit; text-decoration: none; }
h3 { margin: 20px 0 8px; font-size: 20px; line-height: 1.3; letter-spacing: -.02em; }
p { margin: 0; font-size: 15px; color: var(--home-text-3); line-height: 1.75; }
.illustration {
  display: flex; justify-content: center; align-items: center; direction: ltr;
  height: clamp(145px, 13vw, 195px); border-radius: 21px; overflow: hidden; color: #151a1d;
  background: linear-gradient(140deg, #ffffff47, transparent), var(--tile);
}
.chat { --tile: #b7ddff; }
.tools { --tile: #c7b9fe; }
.schedule { --tile: #ffca7e; }
.approval { --tile: #95edc4; }
[data-theme=dark] .illustration { background: radial-gradient(ellipse at 50% 105%, color-mix(in srgb, var(--tile) 32%, transparent), transparent 84%), var(--home-surface); border: 1px solid var(--home-line); }
img, b, .approval i {
  background: white; border-radius: 17px; padding: 9px; box-shadow: inset 0 -4px #21302e0a, 0 6px 1px -2px #0a1f2033, 0 12px 22px -8px #1627445c;
  transition: translate .24s ease;
}
a:hover h3 { color: var(--home-accent-text); }
a:is(:hover,:focus-visible) :is(b,img):last-child { translate: 0 -6px; }
img:first-child { transform: rotate(-12deg) translate(2px, 4px); }
img:nth-child(2) { transform: translateY(-11px); z-index: 1; }
img:last-child { transform: rotate(12deg) translate(-2px, 4px); }
.tools b { padding: 14px; font-size: 18px; letter-spacing: -.04em; transform: rotate(-6deg); }
.tools b:last-child { transform: rotate(7deg); background: #151a1d; color: white; }
.tools i { width: 18%; border-top: 3px dashed #8873c0; }
.schedule b { background: linear-gradient(#292931 49%, #111 50%, #383841 51%); color: white; font: 650 40px/1.18 var(--home-font); letter-spacing: -.03em; }
.schedule em { font: 750 36px/1 var(--home-font); margin-inline: 6px; color: #955726; }
.approval i { display: block; width: 104px; height: 81px; transform: rotate(-9deg); background: repeating-linear-gradient(#b4c7c3 0 4px, transparent 4px 14px) center / 62px 34px no-repeat, white; }
.approval b { color: white; background: #087857; border-radius: 50%; font-size: 30px; margin: 36px 0 0 -30px; width: 56px; height: 56px; text-align: center; line-height: 38px; transform: rotate(10deg); }
@media (max-width: 1000px) { .guides { grid-template-columns: repeat(2, minmax(0, 1fr)); row-gap: 32px; } }
@media (max-width: 600px) {
  .guides { grid-template-columns: minmax(0, 1fr); gap: 26px; }
  a { display: grid; gap: 6px 14px; grid-template-columns: 32% 1fr; align-items: start; }
  h3 { margin: 0; font-size: 17px; }
  p { font-size: 14px; line-height: 1.6; }
  .illustration { grid-row: span 2; height: 100%; min-height: 100px; border-radius: 14px; }
  img { width: 30%; height: auto; border-radius: 9px; padding: 4px; }
  .tools b { font-size: 10px; padding: 6px 4px; border-radius: 6px; }
  .tools i { width: 10%; border-width: 2px; }
  .schedule b { padding: 4px; font-size: 17px; border-radius: 6px; }
  .schedule em { font-size: 16px; margin-inline: 3px; }
  .approval i { width: 50px; height: 52px; background-size: 32px 20px; border-radius: 8px; }
  .approval b { font-size: 18px; width: 30px; height: 30px; margin: 25px 0 0 -17px; line-height: 30px; padding: 0; }
}
@media (prefers-reduced-motion: reduce) { b, img { transition: none; } }
</style>
