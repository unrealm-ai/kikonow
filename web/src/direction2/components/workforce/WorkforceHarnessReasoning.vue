<script setup lang="ts">
import { computed } from 'vue';
import { NSelect } from 'naive-ui';
import { harnessEffortOptions, isHarnessReasoningEffort, type EmployeeHarness } from '../../api/models';
import { t } from '../../i18n';

const props = defineProps<{
  harness: EmployeeHarness;
  value?: string | null;
  disabled: boolean;
}>();
const emit = defineEmits<{ 'update:value': [value: string | null] }>();
const options = computed(() => harnessEffortOptions(props.harness));
const selected = computed(() => props.value && isHarnessReasoningEffort(props.harness, props.value) ? props.value : '');
const hint = computed(() => {
  if (props.harness === 'claude_code') return t('workforce.view.claudeCodeReasoningEffectHint');
  if (props.harness === 'codex') return t('workforce.view.apiCodexReasoningEffectHint');
  return t('workforce.view.piReasoningEffectHint');
});
</script>

<template>
  <label>{{ t('workforce.view.thinkingLevelLabel') }}</label>
  <NSelect :value="selected" :disabled="disabled" :options="options" @update:value="value => emit('update:value', value || null)" />
  <p class="field-note">{{ hint }}</p>
</template>
