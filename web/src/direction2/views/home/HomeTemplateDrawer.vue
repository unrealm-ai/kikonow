<script setup lang="ts">
import { computed, ref, watch } from 'vue';
import D2EmployeeAvatar from '../../components/D2EmployeeAvatar.vue';
import { useI18n } from '../../i18n';
import { getIndustryDef } from '../../constants/market-taxonomy';
import type { HomeTemplate, HomeTheme } from '../../api/home';

const props = defineProps<{ template: HomeTemplate | null; guest: boolean; canCreate: boolean; theme: HomeTheme }>();
const emit = defineEmits<{ close: []; create: [template: HomeTemplate]; try: [template: HomeTemplate, prompt: string] }>();
const { t } = useI18n();

const prompt = ref('');
watch(() => props.template, template => { prompt.value = template?.examples.find(e => e.text)?.text ?? ''; }, { immediate: true });
const industry = computed(() => {
  const def = getIndustryDef(props.template?.industry, props.template?.category);
  return def ? t(def.labelKey) : '';
});
</script>

<template>
  <Teleport to="body">
    <div class="home-drawer-root" :class="{ open: !!template }" :data-theme="theme">
      <div class="backdrop" @click="emit('close')" />
      <aside class="drawer" role="dialog" aria-modal="true" :aria-label="t('home.drawer.aria')" :aria-hidden="template ? undefined : 'true'" @keydown.esc="emit('close')">
        <template v-if="template">
          <div class="cover">
            <button type="button" class="close" :aria-label="t('home.drawer.close')" @click="emit('close')">
              <svg width="16" height="16" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2" stroke-linecap="round" aria-hidden="true">
                <path d="M18 6 6 18M6 6l12 12" />
              </svg>
            </button>
          </div>
          <div class="identity">
            <D2EmployeeAvatar :name="template.name" :preset="template.avatar" :identity-key="template.id" size="xl" rounded="square" class="avatar" />
            <div class="identity-text">
              <h3>{{ template.name }}</h3>
              <p>{{ [industry, template.source === 'official' ? t('home.market.scopeOfficial') : t('home.market.scopeWorkspace')].filter(Boolean).join(' · ') }}</p>
            </div>
          </div>
          <div class="body">
            <p class="role">{{ template.role }}</p>
            <dl class="facts">
              <template v-if="template.deliverables"><dt>{{ t('home.drawer.deliverables') }}</dt><dd>{{ template.deliverables }}</dd></template>
              <template v-if="template.audience"><dt>{{ t('home.drawer.audience') }}</dt><dd>{{ template.audience }}</dd></template>
              <dt>{{ t('home.drawer.model') }}</dt><dd>{{ template.modelRequirements || t('home.drawer.modelDefault') }}</dd>
            </dl>

            <section v-if="template.examples.length" class="block">
              <h4>{{ t('home.drawer.examples') }}</h4>
              <article v-for="example in template.examples" :key="example.key" class="example">
                <strong>{{ example.title }}</strong>
                <template v-if="example.text"><span class="label">{{ t('home.drawer.exampleTask') }}</span><p>{{ example.text }}</p></template>
                <template v-if="example.output"><span class="label">{{ t('home.drawer.exampleOutput') }}</span><p class="output">{{ example.output }}</p></template>
              </article>
            </section>

            <section class="block">
              <h4>{{ t('home.drawer.tryTitle') }}</h4>
              <div class="try">
                <textarea v-model="prompt" rows="3" :aria-label="t('home.drawer.tryTitle')" />
                <div class="try-foot">
                  <span>{{ guest ? t('home.drawer.tryHintGuest') : t('home.drawer.tryHintAuth') }}</span>
                  <button type="button" class="btn-mint" :disabled="!prompt.trim()" @click="emit('try', template, prompt)">{{ guest ? t('home.drawer.tryGuest') : t('home.drawer.tryAuth') }}</button>
                </div>
              </div>
            </section>

            <section v-if="template.packages.length" class="block">
              <h4>{{ t('home.drawer.packages') }}</h4>
              <ul class="packages">
                <li v-for="pkg in template.packages" :key="pkg.key">
                  <div><strong>{{ pkg.name }}</strong><p>{{ pkg.description }}</p></div>
                  <span :class="pkg.onboarding === 'deferred' ? 'muted' : 'mint'">{{ pkg.onboarding === 'deferred' ? t('home.drawer.deferred') : t('home.drawer.required') }}</span>
                </li>
              </ul>
            </section>
          </div>
          <footer class="foot">
            <span>{{ t('home.drawer.footnote') }}</span>
            <button type="button" class="btn-mint" :disabled="!guest && !canCreate" @click="emit('create', template)">{{ guest ? t('home.drawer.createGuest') : t('home.drawer.create') }}</button>
          </footer>
        </template>
      </aside>
    </div>
  </Teleport>
</template>

<style scoped>
.home-drawer-root { position: fixed; inset: 0; z-index: 1900; pointer-events: none; font-family: var(--home-font); color: var(--home-text); }
.home-drawer-root.open { pointer-events: auto; }
.backdrop { position: absolute; inset: 0; background: var(--home-backdrop); opacity: 0; transition: opacity 200ms cubic-bezier(0.22, 1, 0.36, 1); }
.open .backdrop { opacity: 1; }
.drawer { position: absolute; top: 0; right: 0; bottom: 0; width: min(620px, 100vw); display: flex; flex-direction: column; background: var(--home-surface); border-left: 1px solid var(--home-line); box-shadow: -30px 0 80px -40px var(--home-shadow); transform: translateX(100%); transition: transform 260ms cubic-bezier(0.22, 1, 0.36, 1); }
.open .drawer { transform: none; }
.cover {
  position: relative; height: 112px; flex: none; border-bottom: 1px solid var(--home-divider);
  background:
    radial-gradient(85% 130% at 100% 0%, var(--home-glow) 0%, transparent 62%),
    radial-gradient(var(--home-stage-dot) 1px, transparent 1px) 0 0 / 16px 16px,
    var(--home-stage-bg);
}
.close {
  position: absolute;
  right: 16px;
  top: 16px;
  width: 34px;
  height: 34px;
  border-radius: 999px;
  display: inline-flex;
  align-items: center;
  justify-content: center;
  background: var(--home-surface);
  border: 1px solid var(--home-line-2);
  color: var(--home-text-2);
  transition: background-color 160ms var(--home-ease), color 160ms var(--home-ease), border-color 160ms var(--home-ease);
}
.close:hover { background: var(--home-surface-2); color: var(--home-text); border-color: var(--home-line-3); }
.identity { display: flex; align-items: flex-end; gap: 16px; padding: 0 24px; margin-top: -40px; position: relative; flex: none; }
.avatar { box-shadow: 0 0 0 4px var(--home-surface); border-radius: 16px; }
.identity-text { min-width: 0; padding-bottom: 4px; }
.identity-text h3 { margin: 0; font-size: 20px; font-weight: 700; }
.identity-text p { margin: 2px 0 0; color: var(--home-muted); font-size: 13px; }
.body { flex: 1; overflow-y: auto; padding: 20px 24px 24px; display: flex; flex-direction: column; gap: 24px; }
.role { margin: 0; color: var(--home-text-2); font-size: 15px; line-height: 1.65; }
.facts { margin: 0; display: grid; grid-template-columns: auto 1fr; gap: 8px 16px; font-size: 14px; }
.facts dt { color: var(--home-muted); }
.facts dd { margin: 0; color: var(--home-text-1); }
.block h4 { margin: 0 0 10px; font-size: 14px; font-weight: 700; }
.example { border-radius: 16px; background: var(--home-surface-2); border: 1px solid var(--home-line); padding: 16px; display: flex; flex-direction: column; gap: 6px; font-size: 14px; }
.example + .example { margin-top: 10px; }
.example .label { color: var(--home-muted); font-size: 13px; margin-top: 4px; }
.example p { margin: 0; color: var(--home-text-1); line-height: 1.65; white-space: pre-wrap; }
.example .output { padding: 10px 12px; border-radius: 12px; background: var(--home-inset); border: 1px solid var(--home-divider); }
.try { border-radius: 16px; background: var(--home-surface-2); border: 1px solid var(--home-line-2); padding: 14px; }
.try:focus-within { border-color: var(--home-mint-line); }
.try textarea { width: 100%; resize: none; border: 0; background: transparent; color: var(--home-text); font: inherit; font-size: 14px; line-height: 1.6; outline: none; }
.try-foot { margin-top: 10px; padding-top: 10px; border-top: 1px solid var(--home-line); display: flex; flex-wrap: wrap; align-items: center; justify-content: space-between; gap: 10px; font-size: 13px; color: var(--home-muted); }
.packages { margin: 0; padding: 0; list-style: none; border-top: 1px solid var(--home-divider); }
.packages li { display: flex; justify-content: space-between; gap: 16px; padding: 12px 0; border-bottom: 1px solid var(--home-divider); font-size: 14px; }
.packages p { margin: 2px 0 0; color: var(--home-muted); font-size: 13px; }
.packages span { flex: none; font-size: 13px; font-weight: 600; }
.mint { color: var(--home-accent-text); }
.muted { color: var(--home-muted); }
.foot { flex: none; display: flex; align-items: center; justify-content: space-between; gap: 16px; padding: 16px 24px; border-top: 1px solid var(--home-divider); background: var(--home-inset); font-size: 13px; color: var(--home-muted); }
.btn-mint { height: 40px; padding: 0 18px; border-radius: 999px; background: var(--home-mint); color: var(--home-on-mint); font-weight: 700; font-size: 14px; flex: none; transition: background-color 160ms ease; }
.btn-mint:hover:not(:disabled) { background: var(--home-mint-hover); }
.btn-mint:disabled { opacity: 0.45; cursor: not-allowed; }
@media (prefers-reduced-motion: reduce) { .backdrop, .drawer { transition: none; } }
</style>
