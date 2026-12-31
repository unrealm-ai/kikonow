<script setup lang="ts">
import { computed, onUnmounted } from 'vue';
import { NRadio, NRadioGroup, NSpace, useDialog } from 'naive-ui';
import type { SharingSettings } from '../api/sharing';
import { t } from '../i18n';

const props = defineProps<{ settings: SharingSettings; disabled: boolean }>();
const emit = defineEmits<{ change: [settings: SharingSettings] }>();
const dialog = useDialog();
const options = computed(() => [
  { mode: 'public', label: t('workforce.sharing.public'), note: t('workforce.sharing.publicNote') },
  { mode: 'custom', label: t('workforce.sharing.custom'), note: t('workforce.sharing.customNote') },
  { mode: 'isolated', label: t('workforce.sharing.isolated'), note: t('workforce.sharing.isolatedNote') },
] as const);
let active = true;
onUnmounted(() => { active = false; });
function change(value: string) {
  const option = options.value.find(item => item.mode === value);
  if (!option || props.disabled || props.settings.mode === value) return;
  const original = props.settings;
  dialog.warning({
    title: option.label, content: option.note,
    positiveText: t('common.action.saveChanges'), negativeText: t('common.action.cancel'),
    onPositiveClick: () => {
      if (active && !props.disabled && props.settings === original)
        emit('change', { mode: option.mode, version: original.version });
    },
  });
}
</script>

<template>
  <div class="sharing-scope">
    <strong>{{ t('workforce.sharing.scope') }}</strong>
    <NRadioGroup :value="settings.mode" :disabled="disabled" :aria-label="t('workforce.sharing.scope')" @update:value="change">
      <NSpace wrap><NRadio v-for="item in options" :key="item.mode" :value="item.mode">{{ item.label }}</NRadio></NSpace>
    </NRadioGroup>
    <p>{{ options.find(item => item.mode === settings.mode)?.note }}</p>
  </div>
</template>

<style scoped>
.sharing-scope { display: flex; flex-direction: column; gap: 10px; padding-block: 12px; }
.sharing-scope p { margin: 0; font-size: 13px; line-height: 1.6; color: var(--n-text-color, inherit); }
</style>
