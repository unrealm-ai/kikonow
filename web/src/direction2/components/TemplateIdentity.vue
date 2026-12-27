<script setup lang="ts">
import { computed } from 'vue';
import D2EmployeeAvatar from './D2EmployeeAvatar.vue';
import type { AgentTemplate } from '../api/templates';
import { localizedTemplateContent } from '../api/template-display';
import { normalizeIndustryKey } from '../constants/market-taxonomy';
import { resolveTemplateAvatarPreset } from '../types';
import { useI18n } from '../i18n';

const props = defineProps<{ template: AgentTemplate; avatar?: string | undefined; category?: string | undefined; industry?: string | undefined }>();
const { locale, t } = useI18n();
const display = computed(() => localizedTemplateContent(props.template, locale.value));
const resolvedAvatar = computed(() => props.avatar ?? resolveTemplateAvatarPreset(display.value.avatar, props.template.id));
const industryKey = computed(() => normalizeIndustryKey(display.value.industry, display.value.category));
</script>

<template>
  <div class="identity" :data-industry="industryKey || undefined" :data-category="display.category || undefined">
    <D2EmployeeAvatar
      aria-hidden="true"
      :name="display.name"
      :preset="resolvedAvatar"
      :identity-key="template.id"
      size="xl"
    />
    <div class="identity-text">
      <div v-if="industry || category" class="identity-meta">
        <span v-if="industry" class="industry">{{ industry }}</span>
        <span v-if="industry && category" class="meta-sep" aria-hidden="true">-</span>
        <span v-if="category" class="category">{{ category }}</span>
      </div>
      <h2>{{ display.name || t('market.identity.unnamed') }}</h2>
    </div>
  </div>
</template>

<style scoped>
.identity {
  --tint: #edf1f6;
  --ink: #425773;
  display: flex;
  align-items: center;
  gap: 16px;
  padding: 20px;
  background: linear-gradient(115deg, var(--tint), var(--id-bg-surface, #fff) 120%);
}
.identity[data-category="analytics"] { --tint: #e3f3ef; --ink: #286454; }
.identity[data-category="office"] { --tint: #eaeefb; --ink: #455e99; }
.identity[data-category="sales"] { --tint: #faeee3; --ink: #82552b; }
.identity[data-category="marketing"] { --tint: #f7e9f1; --ink: #86446f; }
.identity[data-category="engineering"] { --tint: #eeebfa; --ink: #63518d; }
.identity[data-industry="ecommerce"] { --tint: #faeee3; --ink: #8a4b1f; }
.identity[data-industry="software"] { --tint: #eeebfa; --ink: #5a468c; }
.identity[data-industry="content_marketing"] { --tint: #f7e9f1; --ink: #86446f; }
.identity[data-industry="enterprise_service"] { --tint: #e8f2fc; --ink: #25588a; }
.identity[data-industry="finance"] { --tint: #e3f3ef; --ink: #256354; }
.identity[data-industry="general"] { --tint: #eaeefb; --ink: #455e99; }
.identity[data-industry="manufacturing"] { --tint: #ecf0f4; --ink: #3f556b; }
.identity[data-industry="healthcare"] { --tint: #e6f5f0; --ink: #246858; }
.identity[data-industry="education"] { --tint: #f7f1e1; --ink: #7d5b1f; }
.identity :deep(.d2-emp-avatar) { border: 3px solid var(--id-bg-surface, #fff); box-shadow: var(--id-shadow-sm, 0 2px 7px #20364014); }
.identity-text { min-width: 0; }
.identity-meta { display: flex; align-items: center; gap: 6px; flex-wrap: wrap; }
.industry { color: var(--ink); font-size: 12px; font-weight: 600; }
.meta-sep { color: var(--ink); opacity: 0.45; font-size: 12px; font-weight: 600; }
.category {
  font-size: 11px;
  font-weight: 500;
  line-height: 1.2;
  padding: 2px 7px;
  border-radius: 999px;
  color: var(--ink);
  background: rgba(255, 255, 255, 0.78);
  border: 1px solid rgba(15, 23, 42, 0.08);
}
h2 { color: var(--id-text-primary, #1d2939); font-size: 20px; line-height: 1.35; margin: 4px 0 0; overflow-wrap: anywhere; }
:root[data-theme='dark'] .identity { --tint: #23252C; --ink: #C5C4BE; }
:root[data-theme='dark'] .identity[data-category="analytics"],
:root[data-theme='dark'] .identity[data-industry="finance"],
:root[data-theme='dark'] .identity[data-industry="healthcare"] { --tint: rgba(43, 207, 153, 0.14); --ink: #5EEAD4; }
:root[data-theme='dark'] .identity[data-category="office"],
:root[data-theme='dark'] .identity[data-industry="general"],
:root[data-theme='dark'] .identity[data-industry="enterprise_service"],
:root[data-theme='dark'] .identity[data-industry="manufacturing"] { --tint: rgba(96, 165, 250, 0.14); --ink: #93C5FD; }
:root[data-theme='dark'] .identity[data-category="engineering"],
:root[data-theme='dark'] .identity[data-industry="software"] { --tint: rgba(167, 139, 250, 0.14); --ink: #C4B5FD; }
:root[data-theme='dark'] .identity[data-category="sales"],
:root[data-theme='dark'] .identity[data-industry="ecommerce"],
:root[data-theme='dark'] .identity[data-industry="education"] { --tint: rgba(251, 191, 36, 0.13); --ink: #FCD34D; }
:root[data-theme='dark'] .identity[data-category="marketing"],
:root[data-theme='dark'] .identity[data-industry="content_marketing"] { --tint: rgba(244, 114, 182, 0.13); --ink: #F9A8D4; }
:root[data-theme='dark'] .category {
  background: rgba(255, 255, 255, 0.08);
  border-color: rgba(255, 255, 255, 0.12);
}
</style>
