<script setup lang="ts">
import { computed, onUnmounted, ref } from 'vue';
import { NAlert, NButton, NCheckbox, NModal } from 'naive-ui';
import { feishuPermissionManagementUrl, feishuSetupApi, feishuVerificationURL, type FeishuPermissionSupplement } from '../../api/feishu-setup';
import { t } from '../../i18n';

const props = defineProps<{workspaceId: string; employeeId: string; appId: string}>();
const show = ref(false);
const busy = ref(false);
const failed = ref(false);
const result = ref<FeishuPermissionSupplement>();
const requested = ref<string[]>([]);
const checked = ref(false);
const allEmployees = ref(false);
const preparedAllEmployees = ref(false);
const availabilityPending = computed(() => ['waiting_permission', 'applying'].includes(result.value?.availability_status || ''));
const managementLink = computed(() => checked.value && result.value?.missing.length ? feishuPermissionManagementUrl(props.appId) : undefined);
const now = ref(Date.now());
let request: AbortController | undefined;
const tick = setInterval(() => { if (show.value) now.value = Date.now(); }, 1000);
const expired = computed(() => !!result.value?.expires_at && Date.parse(result.value.expires_at) <= now.value);
const link = computed(() => {
  const url = feishuVerificationURL(result.value?.verification_url);
  if (!url || expired.value || allEmployees.value !== preparedAllEmployees.value) return '';
  const parsed = new URL(url);
  return parsed.searchParams.get('clientID') === props.appId && parsed.searchParams.get('createOnly') !== 'true' ? url : '';
});
const granted = computed(() => {
  const state = result.value;
  return !!state && requested.value.length > 0 && requested.value.every(scope =>
    !state.missing.includes(scope) && !state.awaiting.includes(scope) && !state.unconfirmed.includes(scope));
});
function reset() {
  request?.abort();
  request = undefined;
  busy.value = false;
}
onUnmounted(() => { reset(); clearInterval(tick); });
function close(value: boolean) {
  show.value = value;
  if (value) return;
  reset();
  result.value = undefined;
  requested.value = [];
  allEmployees.value = false;
  preparedAllEmployees.value = false;
  checked.value = false;
  failed.value = false;
}
async function load(prepare: boolean) {
  if (busy.value || !props.workspaceId || !props.appId) return;
  show.value = true;
  if (prepare) {
    result.value = undefined;
    checked.value = false;
  }
  failed.value = false;
  const current = new AbortController();
  request = current;
  busy.value = true;
  try {
    const selected = allEmployees.value;
    const state = await feishuSetupApi.supplement(props.workspaceId, props.employeeId, prepare, current.signal, selected);
    if (request !== current || current.signal.aborted) return;
    result.value = state;
    checked.value = !prepare;
    now.value = Date.now();
    if (prepare) {
      preparedAllEmployees.value = selected;
      requested.value = state.verification_url ? state.missing : [];
      failed.value = state.missing.length > 0 && !link.value;
    }
  } catch {
    if (request === current && !current.signal.aborted) failed.value = true;
  } finally {
    if (request === current) reset();
  }
}
</script>

<template>
  <NButton size="tiny" secondary :loading="busy" @click="load(true)">{{ t('workforce.channels.permissionSupplementAction') }}</NButton>
  <NModal :show="show" preset="card" :title="t('workforce.channels.permissionSupplementTitle')"
    style="width:min(600px,94vw)" @update:show="close">
    <div class="supplement">
      <p>{{ t('workforce.channels.permissionSupplementExplain') }}</p>
      <NCheckbox v-model:checked="allEmployees" :disabled="busy">
        {{ t('workforce.channels.feishuAllEmployees') }}
      </NCheckbox>
      <p v-if="allEmployees">{{ t('workforce.channels.feishuAllEmployeesNote') }}</p>
      <NAlert v-if="availabilityPending" type="info">{{ t('workforce.channels.feishuAvailabilityPending') }}</NAlert>
      <NAlert v-if="result?.availability_status === 'applied'" type="success">{{ t('workforce.channels.feishuAvailabilityApplied') }}</NAlert>
      <NAlert v-if="result?.availability_status === 'failed' || result?.availability_status === 'uncertain'" type="warning">
        {{ t('workforce.channels.feishuAvailabilityNotConfirmed') }}
      </NAlert>
      <NAlert v-if="failed" type="error">{{ t('workforce.channels.permissionSupplementError') }}</NAlert>
      <template v-if="result">
        <NAlert v-if="granted" type="success">{{ t('workforce.channels.permissionSupplementGranted') }}</NAlert>
        <template v-if="result.missing.length">
          <strong>{{ t('workforce.channels.permissionSupplementMissing', {count: result.missing.length}) }}</strong>
          <ul><li v-for="scope in result.missing" :key="scope"><code>{{ scope }}</code></li></ul>
          <p v-if="managementLink">
            {{ t('workforce.channels.permissionSupplementStillMissing') }}
            <a :href="managementLink" target="_blank" rel="noopener noreferrer">{{ t('workforce.channels.permissionSupplementManage') }}</a>
          </p>
        </template>
        <p v-else-if="!granted">{{ t('workforce.channels.permissionSupplementNoMissing') }}</p>
        <details v-if="result.awaiting.length">
          <summary>{{ t('workforce.channels.permissionSupplementAwaiting', {count: result.awaiting.length}) }}</summary>
          <ul><li v-for="scope in result.awaiting" :key="scope"><code>{{ scope }}</code></li></ul>
        </details>
        <p v-if="result.unconfirmed.length">{{ t('workforce.channels.permissionSupplementUnknown', {count: result.unconfirmed.length}) }}</p>
        <p v-if="expired">{{ t('workforce.channels.permissionSupplementExpired') }}</p>
      </template>
      <div class="supplement-actions">
        <NButton v-if="link" tag="a" :href="link" target="_blank" rel="noopener noreferrer" type="primary">
          {{ t('workforce.channels.permissionSupplementGo') }}
        </NButton>
        <NButton v-else-if="failed || result?.missing.length || (allEmployees && !availabilityPending)" secondary :loading="busy" @click="load(true)">
          {{ t(allEmployees ? 'workforce.channels.feishuAvailabilityRequest' : 'workforce.channels.permissionSupplementRegenerate') }}
        </NButton>
        <NButton v-if="result" secondary :loading="busy" @click="load(false)">{{ t('workforce.channels.permissionSupplementCheck') }}</NButton>
      </div>
    </div>
  </NModal>
</template>

<style scoped>
.supplement { display:grid; gap:12px; }
.supplement p, .supplement ul { margin:0; }
.supplement ul { max-height:240px; overflow:auto; overflow-wrap:anywhere; padding-inline-start:24px; }
.supplement-actions { display:flex; flex-wrap:wrap; gap:8px; }
</style>
