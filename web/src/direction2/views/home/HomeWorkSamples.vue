<script setup lang="ts">
import { computed, ref } from 'vue';
import type { HomeTemplate } from '../../api/home';
import { useI18n } from '../../i18n';
import { resolveD2AvatarUrl } from '../../types';

const props = defineProps<{ templates: HomeTemplate[] }>();
const emit = defineEmits<{ preview: [template: HomeTemplate] }>();
const { t } = useI18n();
const selectedId = ref('');
const samples = computed(() => props.templates.flatMap(template => {
  const example = template.examples.find(item => item.text && item.output);
  return example ? [{ template, example }] : [];
}).slice(0, 7));
const current = computed(() => samples.value.find(item => item.template.id === selectedId.value) ?? samples.value[0]);
</script>

<template>
  <section v-if="current" id="home-samples" class="section samples">
    <div>
      <h2>{{ t('home.landing.samples') }}</h2>
      <div class="choices" role="group" :aria-label="t('home.drawer.examples')">
        <button v-for="{ template } in samples" :key="template.id" type="button"
          :aria-pressed="template.id === current.template.id" @click="selectedId = template.id">
          <img loading="lazy" :src="resolveD2AvatarUrl(template.avatar, true)" alt="" width="36" height="36" />
          {{ template.name }}
        </button>
      </div>
    </div>
    <div class="desk">
      <article aria-live="polite">
        <h3>{{ current.template.name }}</h3>
        <p class="request">{{ current.example.text }}</p>
        <strong>{{ t('home.drawer.exampleOutput') }}</strong>
        <p>{{ current.example.output }}</p>
        <button type="button" class="btn-mint" @click="emit('preview', current.template)">{{ t('home.landing.details') }}</button>
      </article>
    </div>
  </section>
</template>

<style scoped>
.samples { display: grid; grid-template-columns: minmax(0, 2fr) minmax(0, 3fr); gap: 6%; align-items: center; }
h2 { margin: 0 0 30px; font-weight: 740; letter-spacing: -.035em; font-size: clamp(27px, 2.65vw, 40px); line-height: 1.24; }
.choices { display: flex; flex-wrap: wrap; gap: 10px; }
.choices button {
  display: inline-flex; align-items: center; gap: 10px; border-radius: 40px; max-width: 100%;
  padding: 5px 16px 5px 5px !important; border: 1px solid var(--home-line-2) !important;
  font-size: 14px; font-weight: 570; text-align: start; overflow-wrap: anywhere;
}
.choices button:hover { border-color: var(--home-accent-text) !important; }
.choices button[aria-pressed=true] { background: var(--home-invert-bg) !important; color: var(--home-invert-text) !important; }
.choices img { border-radius: 50%; }
.desk {
  position: relative; isolation: isolate; border-radius: 28px; padding: 52px 11%; min-width: 0;
  background: radial-gradient(circle, #37674c33 .9px, transparent 1px) 0 0 / 16px 16px, #ffdbac;
}
[data-theme=dark] .desk { background-color: #142a2b; background-image: radial-gradient(circle, #acffdb33 .9px, transparent 1px); }
article { position: relative; padding: clamp(24px, 3vw, 42px); border-radius: 16px; background: var(--home-surface); box-shadow: 0 16px 34px -15px #1c302a40; overflow-wrap: anywhere; }
article::before { content: ''; position: absolute; inset: 0; transform: rotate(-4deg); z-index: -1; border-radius: inherit; background: #51dba6; box-shadow: 0 12px 24px -16px #00140980; }
article::after { content: ''; width: 95px; height: 28px; position: absolute; top: -13px; left: calc(50% - 47px); background: #e7d9ffda; transform: rotate(3deg); }
h3 { font-size: 21px; margin: 0; letter-spacing: -.03em; }
strong { display: block; font-size: 13px; color: var(--home-accent-text); }
p { margin: 6px 0 22px; font-size: 15px; line-height: 1.72; white-space: pre-line; }
.request { color: var(--home-text-3); padding-bottom: 18px; border-bottom: 1px dashed var(--home-line-2); }
.btn-mint { padding: 11px 20px !important; font-size: 14px; font-weight: 650; border-radius: 32px; background: var(--home-mint) !important; color: var(--home-on-mint) !important; }
.btn-mint:hover { background: var(--home-mint-hover) !important; }
@media (max-width: 900px) {
  .samples { grid-template-columns: minmax(0, 1fr); gap: 26px; }
  h2 { margin-bottom: 20px; }
  .desk { padding: 36px 7%; }
  .choices { gap: 7px; }
  .choices button { font-size: 12px; gap: 6px; padding: 4px 10px 4px 4px !important; }
  .choices img { width: 27px; height: 27px; }
}
</style>
