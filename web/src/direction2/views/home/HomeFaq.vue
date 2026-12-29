<script setup lang="ts">
import { computed, onMounted, onUnmounted, watchEffect } from 'vue';
import { useI18n } from '../../i18n';

const { t, docsUrl } = useI18n();
const topics = ['product', 'channels', 'approval', 'deploy'] as const;
const questions = computed(() => topics.map(topic => ({
  question: t(`home.faq.${topic}`),
  answer: t(`home.faq.${topic}Answer`),
})));

// Search engines and readers see the same questions after a language switch.
const schema = document.getElementById('home-faq-schema');
const originalSchema = schema?.textContent;
onMounted(() => {
  if (!schema || !originalSchema) return;
  watchEffect(() => {
    schema.textContent = JSON.stringify({
      ...JSON.parse(originalSchema),
      inLanguage: document.documentElement.lang,
      mainEntity: questions.value.map(({ question, answer }) => ({
        '@type': 'Question', name: question, acceptedAnswer: { '@type': 'Answer', text: answer },
      })),
    });
  });
});
onUnmounted(() => {
  if (schema && originalSchema) schema.textContent = originalSchema;
});
</script>

<template>
  <section class="faq" id="faq">
    <div>
      <h2>{{ t('home.faq.title') }}</h2>
      <a :href="docsUrl('faq/')">{{ t('home.nav.docs') }}</a>
    </div>
    <div>
      <details v-for="({ question, answer }, index) in questions" :key="topics[index]" :open="index === 0">
        <summary>{{ question }}</summary>
        <p>{{ answer }}</p>
      </details>
    </div>
  </section>
</template>

<style scoped>
.faq { display: grid; grid-template-columns: 2fr 3fr; gap: 48px; padding-block: 24px 100px; }
h2 { margin: 0 0 14px; font-size: clamp(26px, 2.4vw, 36px); line-height: 1.25; letter-spacing: -.035em; }
a { font-weight: 600; color: var(--home-accent-text) !important; }
a:hover { text-decoration: underline; }
details { border-top: 1px solid var(--home-line); }
details:last-child { border-bottom: 1px solid var(--home-line); }
summary { display: flex; align-items: center; justify-content: space-between; gap: 24px; padding-block: 22px; cursor: pointer; font-weight: 620; font-size: 18px; list-style: none; }
summary::-webkit-details-marker { display: none; }
summary::after { content: '+'; font: 400 22px/1 var(--home-font); }
details[open] summary::after { content: '−'; }
p { margin: 0; padding: 0 24px 24px 0; color: var(--home-text-3); font-size: 16px; line-height: 1.85; }
@media (max-width: 760px) {
  .faq { grid-template-columns: 1fr; gap: 28px; padding-block: 0 62px; }
  summary { font-size: 16px; }
  p { padding-inline: 0; font-size: 14px; }
}
</style>
