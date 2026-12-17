<script setup lang="ts">
import { computed } from 'vue';
import { t } from '../../i18n';
import { NSelect } from 'naive-ui';
import { employeeHarnessOptions, harnessLabel, type EmployeeHarness } from '../../api/models';
import type { ModelProtocol } from '../../types';

const props = defineProps<{ protocol: ModelProtocol; value: EmployeeHarness; platformModel?: boolean; hasKey?: boolean }>();
const emit = defineEmits<{ 'update:value': [value: EmployeeHarness] }>();
const singleOptionHint = computed(() => {
  if (props.protocol === 'codex_local') return 'workforce.employees.codexLocalOnly';
  if (props.protocol === 'anthropic_messages') return 'workforce.employees.claudeCodeWorkspaceKeyRequired';
  return 'workforce.employees.piProtocolOnly';
});
const options = computed(() => employeeHarnessOptions(props.protocol, props.platformModel ? "platform" : "workspace", props.hasKey));
</script>

<template>
  <div style="width: 100%;">
    <NSelect v-if="options.length > 1" :value="value" :options="options"
      :input-props="{ 'aria-label': t('workforce.employees.engineLabel') }"
      @update:value="v => emit('update:value', v)" />
    <span v-else>{{ harnessLabel(options[0]?.value) }}（{{ t(singleOptionHint) }}）</span>
    <p>{{ t('workforce.employees.engineLockedHint') }}</p>
  </div>
</template>
