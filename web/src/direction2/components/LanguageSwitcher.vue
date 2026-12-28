<script setup lang="ts">
import { computed } from 'vue';
import { useI18n, type LocaleCode } from '../i18n';

const props = withDefaults(
  defineProps<{
    variant?: 'pill' | 'ghost' | 'menu';
    compact?: boolean;
  }>(),
  {
    variant: 'pill',
    compact: false,
  },
);

const { locale, availableLocales, setLocale, t } = useI18n();

const isBinary = computed(() => availableLocales.value.length <= 2);

const nextOption = computed(() => {
  const list = availableLocales.value;
  const idx = list.findIndex((item) => item.code === locale.value);
  return list[(idx + 1) % list.length] ?? list[0];
});

function select(code: LocaleCode) {
  setLocale(code, { persist: true, syncUrl: true });
}

function handleSelectChange(event: Event) {
  const target = event.target as HTMLSelectElement | null;
  if (target?.value) {
    select(target.value);
  }
}
</script>

<template>
  <div
    class="kiko-lang-switcher"
    :class="[`kiko-lang-switcher--${props.variant}`, { 'kiko-lang-switcher--compact': props.compact }]"
    data-testid="language-switcher"
  >
    <button
      v-if="isBinary && props.variant === 'ghost' && nextOption"
      type="button"
      class="kiko-lang-btn kiko-lang-btn--single"
      :aria-label="t('common.lang.switchTo', { label: nextOption.label })"
      :title="t('common.lang.switchTo', { label: nextOption.label })"
      @click="select(nextOption.code)"
    >
      <svg
        class="kiko-lang-globe"
        width="14"
        height="14"
        viewBox="0 0 24 24"
        fill="none"
        stroke="currentColor"
        stroke-width="1.8"
        stroke-linecap="round"
        stroke-linejoin="round"
        aria-hidden="true"
      >
        <circle cx="12" cy="12" r="9.5" />
        <path d="M2.8 12h18.4" />
        <path d="M12 2.5a14.5 14.5 0 0 1 3.8 9.5 14.5 14.5 0 0 1-3.8 9.5 14.5 14.5 0 0 1-3.8-9.5A14.5 14.5 0 0 1 12 2.5Z" />
      </svg>
      <span>{{ props.compact ? nextOption.shortLabel : nextOption.label }}</span>
    </button>

    <div
      v-else-if="isBinary"
      class="kiko-lang-segmented"
      role="group"
      :aria-label="t('common.lang.label')"
    >
      <button
        v-for="opt in availableLocales"
        :key="opt.code"
        type="button"
        class="kiko-lang-seg-btn"
        :class="{ 'is-active': locale === opt.code }"
        :aria-pressed="locale === opt.code"
        :aria-label="t('common.lang.switchTo', { label: opt.label })"
        :data-locale="opt.code"
        @click="select(opt.code)"
      >
        {{ props.compact || props.variant === 'pill' ? opt.shortLabel : opt.label }}
      </button>
    </div>

    <label v-else class="kiko-lang-select-wrap">
      <span class="kiko-lang-sr">{{ t('common.lang.label') }}</span>
      <svg
        class="kiko-lang-globe kiko-lang-select-globe"
        width="14"
        height="14"
        viewBox="0 0 24 24"
        fill="none"
        stroke="currentColor"
        stroke-width="1.8"
        stroke-linecap="round"
        stroke-linejoin="round"
        aria-hidden="true"
      >
        <circle cx="12" cy="12" r="9.5" />
        <path d="M2.8 12h18.4" />
        <path d="M12 2.5a14.5 14.5 0 0 1 3.8 9.5 14.5 14.5 0 0 1-3.8 9.5 14.5 14.5 0 0 1-3.8-9.5A14.5 14.5 0 0 1 12 2.5Z" />
      </svg>
      <select
        class="kiko-lang-select"
        :value="locale"
        :aria-label="t('common.lang.label')"
        @change="handleSelectChange"
      >
        <option v-for="opt in availableLocales" :key="opt.code" :value="opt.code">
          {{ opt.label }}
        </option>
      </select>
      <svg
        class="kiko-lang-chevron"
        width="12"
        height="12"
        viewBox="0 0 24 24"
        fill="none"
        stroke="currentColor"
        stroke-width="2"
        stroke-linecap="round"
        stroke-linejoin="round"
        aria-hidden="true"
      >
        <path d="m6 9 6 6 6-6" />
      </svg>
    </label>
  </div>
</template>

<style scoped>
.kiko-lang-switcher {
  display: inline-flex;
  align-items: center;
  flex-shrink: 0;
}

.kiko-lang-segmented {
  display: inline-flex;
  align-items: center;
  gap: 2px;
  padding: 2px;
  border-radius: 999px;
  border: 1px solid var(--kiko-lang-border, var(--id-border-subtle, #E5E3DC));
  background: var(--kiko-lang-bg, var(--id-bg-muted, #F2F1EC));
}

.kiko-lang-switcher--menu .kiko-lang-segmented {
  width: 100%;
  border-radius: 8px;
}

.kiko-lang-seg-btn {
  appearance: none;
  border: 0;
  background: transparent;
  color: var(--kiko-lang-text, var(--id-text-secondary, #54514C));
  font-size: 12px;
  font-weight: 500;
  line-height: 1;
  padding: 5px 9px;
  border-radius: 999px;
  cursor: pointer;
  transition: background-color 150ms cubic-bezier(0.22, 1, 0.36, 1), color 150ms cubic-bezier(0.22, 1, 0.36, 1), box-shadow 150ms cubic-bezier(0.22, 1, 0.36, 1);
  white-space: nowrap;
}

.kiko-lang-switcher--menu .kiko-lang-seg-btn {
  flex: 1;
  border-radius: 6px;
  padding: 6px 8px;
}

.kiko-lang-switcher--compact .kiko-lang-seg-btn {
  font-size: 12px;
  padding: 5px 8px;
}

.kiko-lang-seg-btn:hover {
  color: var(--kiko-lang-text-hover, var(--id-text-primary, #181715));
}

.kiko-lang-seg-btn.is-active {
  background: var(--kiko-lang-active-bg, var(--id-bg-surface, #FFFFFF));
  color: var(--kiko-lang-text-hover, var(--id-text-primary, #181715));
  box-shadow: 0 1px 2px rgba(24, 23, 21, 0.08);
  font-weight: 600;
}

.kiko-lang-btn--single {
  appearance: none;
  display: inline-flex;
  align-items: center;
  justify-content: center;
  gap: 5px;
  height: var(--kiko-lang-height, 32px);
  border: 1px solid var(--kiko-lang-border, var(--id-border-subtle, #E5E3DC)) !important;
  background: var(--kiko-lang-bg, transparent) !important;
  color: var(--kiko-lang-text, var(--id-text-secondary, #54514C)) !important;
  font-size: 13px;
  font-weight: 500;
  line-height: 1;
  padding: 0 12px !important;
  border-radius: 999px;
  cursor: pointer;
  white-space: nowrap;
  transition: border-color 160ms cubic-bezier(0.22, 1, 0.36, 1), color 160ms cubic-bezier(0.22, 1, 0.36, 1), background-color 160ms cubic-bezier(0.22, 1, 0.36, 1);
}

.kiko-lang-btn--single:hover {
  color: var(--kiko-lang-text-hover, var(--id-text-primary, #181715)) !important;
  border-color: var(--kiko-lang-border-hover, var(--id-border-strong, #D3D0C8)) !important;
  background: var(--kiko-lang-bg-hover, var(--id-bg-muted, #F2F1EC)) !important;
}

.kiko-lang-globe {
  width: 14px;
  height: 14px;
  display: block;
  flex-shrink: 0;
  opacity: 0.85;
}

.kiko-lang-select-wrap {
  position: relative;
  display: inline-flex;
  align-items: center;
  color: var(--kiko-lang-text, var(--id-text-secondary, #54514C));
}

.kiko-lang-switcher--menu .kiko-lang-select-wrap {
  width: 100%;
}

.kiko-lang-select-globe {
  position: absolute;
  inset-inline-start: 11px;
  pointer-events: none;
  color: inherit;
}

.kiko-lang-chevron {
  position: absolute;
  inset-inline-end: 10px;
  width: 12px;
  height: 12px;
  display: block;
  pointer-events: none;
  opacity: 0.72;
  color: inherit;
}

.kiko-lang-select {
  appearance: none;
  -webkit-appearance: none;
  height: var(--kiko-lang-height, 30px);
  border: 1px solid var(--kiko-lang-border, var(--id-border-subtle, #E5E3DC));
  background: var(--kiko-lang-bg, var(--id-bg-surface, #FFFFFF));
  color: var(--kiko-lang-text, var(--id-text-secondary, #54514C));
  font-family: inherit;
  font-size: 13px;
  font-weight: 500;
  line-height: 1;
  border-radius: 999px;
  padding-block: 0;
  padding-inline: 30px 28px;
  cursor: pointer;
  white-space: nowrap;
  transition: border-color 160ms cubic-bezier(0.22, 1, 0.36, 1), color 160ms cubic-bezier(0.22, 1, 0.36, 1), background-color 160ms cubic-bezier(0.22, 1, 0.36, 1), box-shadow 160ms cubic-bezier(0.22, 1, 0.36, 1);
}

.kiko-lang-switcher--compact .kiko-lang-select {
  font-size: 12px;
  padding-block: 0;
  padding-inline: 28px 24px;
}

.kiko-lang-switcher--compact .kiko-lang-select-globe {
  inset-inline-start: 9px;
}

.kiko-lang-switcher--compact .kiko-lang-chevron {
  inset-inline-end: 8px;
}

.kiko-lang-switcher--menu .kiko-lang-select {
  width: 100%;
  height: 32px;
  border-radius: 8px;
  font-size: 12.5px;
  background: var(--kiko-lang-active-bg, var(--id-bg-surface, #FFFFFF));
  color: var(--kiko-lang-text-hover, var(--id-text-primary, #181715));
}

.kiko-lang-select-wrap:hover {
  color: var(--kiko-lang-text-hover, var(--id-text-primary, #181715));
}

.kiko-lang-select:hover {
  border-color: var(--kiko-lang-border-hover, var(--id-border-strong, #D3D0C8));
  background: var(--kiko-lang-bg-hover, var(--id-bg-muted, #F2F1EC));
  color: var(--kiko-lang-text-hover, var(--id-text-primary, #181715));
}

.kiko-lang-select:focus-visible {
  outline: none;
  border-color: var(--id-accent-primary-border, rgba(10, 131, 92, 0.34));
  box-shadow: var(--id-focus-ring, 0 0 0 2.5px rgba(10, 131, 92, 0.24));
}

.kiko-lang-select option {
  background: var(--kiko-lang-active-bg, var(--id-bg-surface, #FFFFFF));
  color: var(--kiko-lang-text-hover, var(--id-text-primary, #181715));
}

.kiko-lang-sr {
  position: absolute;
  width: 1px;
  height: 1px;
  overflow: hidden;
  clip: rect(0, 0, 0, 0);
  white-space: nowrap;
}
</style>
