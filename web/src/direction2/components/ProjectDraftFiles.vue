<script setup lang="ts">
import { computed, ref } from 'vue';
import type { useProjectDraft } from '../composables/useProjectDraft';
import { useI18n } from '../i18n';
const { t } = useI18n();
const props = defineProps<{ draft: ReturnType<typeof useProjectDraft>; disabled: boolean; addDisabled?: boolean; directory?: string }>();
const pickDisabled = computed(() => props.disabled || props.addDisabled || (props.directory !== undefined && props.draft.pending.value));
const picker = ref<HTMLInputElement>();
</script>
<template>
  <div class="attachment-bar">
    <button
      type="button"
      class="pick"
      :aria-label="directory === undefined ? t('chat.draft.addAttachmentAria') : t('chat.draft.uploadFileAria')"
      :title="directory === undefined ? t('chat.draft.addAttachmentAria') : t('chat.draft.uploadToDirTitle', { dir: directory })"
      :disabled="pickDisabled"
      @click="picker?.click()"
    >
      <svg
        v-if="directory === undefined"
        width="14.5"
        height="14.5"
        viewBox="0 0 24 24"
        fill="none"
        stroke="currentColor"
        stroke-width="1.85"
        stroke-linecap="round"
        stroke-linejoin="round"
        class="pick-icon"
        aria-hidden="true"
      >
        <path d="m21.44 11.05-9.19 9.19a6 6 0 0 1-8.49-8.49l8.57-8.57A4 4 0 1 1 18 8.84l-8.59 8.57a2 2 0 0 1-2.83-2.83l8.49-8.48" />
      </svg>
      <svg
        v-else
        width="14.5"
        height="14.5"
        viewBox="0 0 24 24"
        fill="none"
        stroke="currentColor"
        stroke-width="1.85"
        stroke-linecap="round"
        stroke-linejoin="round"
        class="pick-icon"
        aria-hidden="true"
      >
        <path d="M21 15v4a2 2 0 0 1-2 2H5a2 2 0 0 1-2-2v-4" />
        <polyline points="17 8 12 3 7 8" />
        <line x1="12" y1="3" x2="12" y2="15" />
      </svg>
      <span>{{ directory === undefined ? t('chat.draft.addAttachmentButton') : t('chat.draft.uploadFileButton') }}</span>
    </button>
    <input
      ref="picker"
      type="file"
      multiple
      hidden
      :disabled="pickDisabled"
      @change="
        if (!pickDisabled) draft.enqueue(Array.from(picker?.files || []), directory);
        if (picker) picker.value = '';
      "
    />
    <div v-for="f in [...draft.items.value, ...draft.uploads.value]" :key="f.key" class="chip" :title="f.path || f.name">
      <span>{{ f.name }}</span>
      <span v-if="f.status === 'reserving'" role="status">{{ t('chat.draft.preparing') }}</span>
      <span v-if="f.status === 'uploading'" role="status">{{ f.percent }}%</span>
      <template v-if="f.status === 'failed'">
        <span role="alert">{{ f.errorKey ? t(f.errorKey) : f.error }}</span>
        <button v-if="!f.terminal" type="button" :disabled="disabled" @click="draft.retry(f)">{{ t('common.action.retry') }}</button>
      </template>
      <button
        v-if="draft.items.value.some((item) => item.key === f.key)"
        type="button"
        :disabled="disabled"
        :aria-label="t('chat.draft.removeAria', { name: f.name })"
        @click="draft.remove(f.key)"
      >
        ×
      </button>
    </div>
  </div>
</template>
<style scoped>
.attachment-bar,
.chip {
  display: flex;
  align-items: center;
  gap: 6px;
  flex-wrap: wrap;
}
.attachment-bar {
  margin: 0;
}
.pick {
  border: 1px solid transparent;
  background: transparent;
  color: var(--gb-text-secondary, var(--id-text-secondary));
  border-radius: 8px;
  height: 30px;
  padding: 0 9px;
  font-family: inherit;
  font-size: 13px;
  font-weight: 500;
  cursor: pointer;
  display: inline-flex;
  align-items: center;
  gap: 5px;
  transition: background-color 140ms ease, border-color 140ms ease, color 140ms ease;
}
.pick-icon {
  flex-shrink: 0;
  opacity: 0.78;
  transition: opacity 140ms ease;
}
.pick:hover:not(:disabled) {
  background: var(--gb-bg-hover, rgba(28, 25, 23, 0.045));
  color: var(--gb-text-primary, #1C1C1C);
}
.pick:hover:not(:disabled) .pick-icon {
  opacity: 1;
}
.pick:active:not(:disabled) {
  background: var(--gb-bg-active, rgba(28, 25, 23, 0.08));
}
.pick:focus-visible {
  outline: 2px solid var(--gb-focus-ring, #1E86FC);
  outline-offset: 1px;
}
.pick:disabled {
  opacity: 0.45;
  cursor: not-allowed;
}
.chip {
  border: 0;
  background: var(--gb-bg-elevated, #FFFFFF);
  box-shadow: inset 0 0 0 0.5px var(--gb-border-secondary, rgba(28, 28, 28, 0.12)), 0 1px 2px rgba(28, 28, 28, 0.04);
  color: var(--gb-text-primary, #1C1C1C);
  border-radius: 10px;
  padding: 4px 9px;
  font-size: 12px;
  font-weight: 500;
  overflow-wrap: anywhere;
}
.chip [role='alert'] {
  color: var(--gb-danger-text, var(--id-status-danger));
}
.chip [role='status'] {
  color: var(--gb-accent-text, var(--id-accent-primary));
  font-family: var(--gb-font-mono, var(--id-font-mono));
  font-variant-numeric: tabular-nums;
}
.chip button {
  background: transparent;
  border: 0;
  color: var(--gb-text-tertiary, var(--id-text-muted));
  cursor: pointer;
  padding: 0 3px;
  border-radius: 9999px;
  transition: background-color 120ms ease, color 120ms ease;
}
.chip button:hover:not(:disabled) {
  background: var(--gb-bg-secondary, rgba(28, 28, 28, 0.06));
  color: var(--gb-text-primary, #1C1C1C);
}
</style>
