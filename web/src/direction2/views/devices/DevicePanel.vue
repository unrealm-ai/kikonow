<script setup lang="ts">
import { computed, onUnmounted, ref, shallowRef, watch } from 'vue';
import { NAlert, NButton, NEmpty, NInput, NModal, NPagination, NSelect, NSkeleton } from 'naive-ui';
import { devicesApi, deviceStates, type Device, type DeviceScope, type DeviceStatus } from '../../api/devices';
import { formatNumber, formatTime, t } from '../../i18n';
import { actionName, deviceTime, operationError, requestError } from './labels';
import { useDeviceDirectory } from './useDeviceDirectory';
import DevicePairing from './DevicePairing.vue';

const props = defineProps<{ scope: DeviceScope }>();
const { page, status, query, snapshot, loading, refreshedAt, problem, blocked, refresh, filter } =
  useDeviceDirectory(props.scope);
const search = ref('');
const expanded = ref<string>();
const summary = ['online', 'busy', 'offline', 'pending', 'error'] as const;
const currentDevices = computed(() => {
  const counts = snapshot.value?.counts;
  return counts ? formatNumber(counts.total - counts.revoked - counts.expired) : '—';
});
const stateLabel = (state: DeviceStatus | 'total') => state === 'total'
  ? t('settings.devices.total', { count: snapshot.value ? formatNumber(snapshot.value.counts.total) : '—' })
  : t(`settings.devices.${state}`);
const states = computed(() => (['total', ...deviceStates] as const).map(value => ({
  value, label: stateLabel(value),
})));
const pairing = ref(false);
const revokeTarget = shallowRef<Device>();
const revoking = ref(false);
const revokeError = shallowRef<unknown>();
const notice = ref<{ name: string; pendingGrant?: string }>();
const lifetime = new AbortController();

function select(value: DeviceStatus | 'total') {
  expanded.value = undefined;
  filter(value, search.value);
}
function resetFilter() {
  search.value = '';
  select('total');
}
function paired(name: string, grantId: string) {
  pairing.value = false;
  notice.value = { name, pendingGrant: grantId };
  resetFilter();
}
function employee(row: Device) {
  if (row.mode === 'single') return row.agent_name || row.agent_id || t('common.state.unknown');
  return t(props.scope.kind === 'platform' ? 'settings.devices.ownerAny' : 'settings.devices.any');
}
function hardware(env: Device['environment']) {
  return t('settings.devices.hardware', {
    cores: formatNumber(env.cpu_count), memory: formatNumber(env.memory_bytes / 2 ** 30, { maximumFractionDigits: 1 }),
  });
}
function canRevoke(row: Device) {
  return row.status !== 'revoked' && row.status !== 'expired';
}
function confirmRevoke(row: Device) {
  revokeError.value = undefined;
  notice.value = undefined;
  revokeTarget.value = row;
}
async function revoke() {
  const row = revokeTarget.value;
  if (!row || revoking.value) return;
  revoking.value = true;
  revokeError.value = undefined;
  try {
    await devicesApi.revoke(props.scope, row, lifetime.signal);
    if (lifetime.signal.aborted || blocked.value) return;
    revokeTarget.value = undefined;
    notice.value = { name: row.name };
    await refresh();
  } catch (error) {
    if (!lifetime.signal.aborted) revokeError.value = error;
  } finally {
    revoking.value = false;
  }
}
watch(snapshot, result => {
  if (notice.value?.pendingGrant && result?.items.some(row =>
    row.grant_id === notice.value?.pendingGrant && row.status !== 'pending')) notice.value = undefined;
  if (!result?.items.some(row => row.grant_id === expanded.value)) expanded.value = undefined;
  if (!revoking.value && !result?.items.some(row => row.grant_id === revokeTarget.value?.grant_id && canRevoke(row))) {
    revokeTarget.value = undefined;
  }
});
watch(blocked, denied => {
  if (denied) {
    pairing.value = false;
    revokeTarget.value = undefined;
    notice.value = undefined;
  }
});
onUnmounted(() => lifetime.abort());
</script>

<template>
  <section class="device-panel">
    <header class="device-heading">
      <div>
        <h2>{{ t(scope.kind === 'platform' ? 'settings.devices.platformList' : 'settings.devices.myList') }}</h2>
        <p>{{ t(scope.kind === 'platform' ? 'settings.devices.allWorkspaces' : 'settings.devices.myShares') }}</p>
      </div>
      <NButton v-if="scope.kind === 'owner' && !blocked" type="primary" @click="pairing = true; notice = undefined">
        {{ t('settings.devices.pair') }}
      </NButton>
    </header>

    <div v-if="!blocked" class="device-counts" role="group" :aria-label="t('settings.devices.filter')">
      <div class="device-total">
        <span>{{ t('settings.devices.current') }}</span>
        <strong>{{ currentDevices }}</strong>
      </div>
      <button v-for="item in summary" :key="item" type="button" :aria-pressed="status === item"
        @click="select(status === item ? 'total' : item)">
        <span><i class="status-dot" :data-status="item"></i>{{ item === 'pending' ? t('settings.devices.pendingShort') : stateLabel(item) }}</span>
        <strong>{{ snapshot ? formatNumber(snapshot.counts[item]) : '—' }}</strong>
      </button>
    </div>
    <NAlert v-if="notice" closable type="success" @close="notice = undefined">
      {{ t(notice.pendingGrant ? 'settings.devices.authorized' : 'settings.devices.revokedNotice', { name: notice.name }) }}
    </NAlert>
    <NAlert v-if="problem" :type="snapshot ? 'warning' : 'error'">
      <span v-if="snapshot">{{ t('settings.devices.stale') }} </span>
      {{ requestError(problem) }}
      <NButton text :disabled="loading" @click="refresh">{{ t('common.action.retry') }}</NButton>
    </NAlert>
    <section v-if="!blocked" class="device-directory">
      <div class="device-toolbar">
        <form @submit.prevent="select(status)">
          <NInput v-model:value="search" size="small" clearable :maxlength="100"
            :placeholder="t('settings.devices.search')" :input-props="{ 'aria-label': t('settings.devices.search') }"
            @clear="search = ''; select(status)" />
          <NButton size="small" attr-type="submit" secondary>{{ t('common.action.search') }}</NButton>
        </form>
        <NSelect size="small" :options="states" :value="status" :aria-label="t('settings.devices.filter')" @update:value="select" />
        <div class="device-refresh">
          <span v-if="refreshedAt">{{ t('settings.devices.refreshAt', { time: formatTime(refreshedAt) }) }}</span>
          <NButton size="small" secondary :disabled="loading" @click="refresh">{{ t('common.action.refresh') }}</NButton>
        </div>
      </div>
      <div v-if="!snapshot && loading" class="device-empty" role="status" :aria-label="t('common.state.loading')">
        <NSkeleton text :repeat="3" />
      </div>
      <template v-else-if="snapshot">
        <div v-if="!snapshot.items.length" class="device-empty">
          <NEmpty :description="query || status !== 'total' ? t('settings.devices.noMatch') : t('settings.devices.empty')" />
          <NButton v-if="query || status !== 'total'" text type="primary" @click="resetFilter">{{ t('common.action.reset') }}</NButton>
        </div>
        <template v-else>
          <div class="device-grid device-columns" aria-hidden="true">
            <span>{{ t('settings.devices.device') }}</span>
            <span>{{ t('settings.shared.colStatus') }}</span>
            <span>{{ t('settings.devices.scope') }}</span>
            <span>{{ t('settings.devices.activity') }}</span>
            <span>{{ t('settings.shared.colActions') }}</span>
          </div>
          <article v-for="row in snapshot.items" :key="row.grant_id" class="device-row">
            <div class="device-grid">
              <div class="device-identity">
                <div class="device-icon">
                  <svg width="20" height="20" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="1.7" stroke-linecap="round" aria-hidden="true">
                    <rect x="2.5" y="4" width="19" height="13" rx="2" /><path d="M12 17v3m-4 0h8" />
                  </svg>
                </div>
                <div>
                  <strong>{{ row.name }}</strong>
                  <small>{{ row.environment.os }} {{ row.environment.os_version }} · {{ row.environment.arch }}</small>
                </div>
              </div>
              <div>
                <span class="device-status"><i class="status-dot" :data-status="row.status"></i>{{ stateLabel(row.status) }}</span>
                <small v-if="row.last_error" class="problem">{{ operationError(row.last_error) }}</small>
              </div>
              <div>
                {{ employee(row) }}
                <small v-if="scope.kind === 'platform'">{{ row.owner_name }} · {{ row.workspace_name }}</small>
                <small v-else>{{ t('settings.devices.expiresAt') }} · {{ deviceTime(row.expires_at) }}</small>
              </div>
              <div>
                {{ row.last_tool ? actionName(row.last_tool) : t('settings.devices.noActivity') }}
                <small v-if="row.last_operation_at">{{ deviceTime(row.last_operation_at) }}</small>
              </div>
              <div class="device-actions">
                <NButton size="small" secondary :aria-expanded="expanded === row.grant_id"
                  @click="expanded = expanded === row.grant_id ? undefined : row.grant_id">
                  {{ expanded === row.grant_id ? t('common.action.collapse') : t('common.action.viewDetails') }}
                </NButton>
                <NButton v-if="canRevoke(row)" size="small" secondary type="error" :disabled="revoking" @click="confirmRevoke(row)">
                  {{ t('settings.devices.revoke') }}
                </NButton>
              </div>
            </div>
            <dl v-if="expanded === row.grant_id" class="device-details">
              <div><dt>{{ t('settings.devices.environment') }}</dt><dd>{{ hardware(row.environment) }}</dd></div>
              <div><dt>{{ t('settings.devices.clientVersion') }}</dt><dd>{{ row.environment.client_version }}</dd></div>
              <div><dt>{{ t('settings.devices.deviceId') }}</dt><dd class="id">{{ row.device_id }}</dd></div>
              <div><dt>{{ t('settings.devices.createdAt') }}</dt><dd>{{ deviceTime(row.created_at) }}</dd></div>
              <div><dt>{{ t('settings.devices.seenAt') }}</dt><dd>{{ deviceTime(row.last_seen_at) }}</dd></div>
              <div><dt>{{ t('settings.devices.expiresAt') }}</dt><dd>{{ deviceTime(row.expires_at) }}</dd></div>
              <div><dt>{{ t('settings.devices.owner') }}</dt><dd>{{ row.owner_name }} · {{ row.workspace_name }}</dd></div>
              <div><dt>{{ t('settings.devices.activityCount') }}</dt><dd>{{ formatNumber(row.operation_count) }}</dd></div>
              <div><dt>{{ t('settings.devices.lastError') }}</dt>
                <dd>{{ row.last_error || (row.status === 'error' ? t('settings.devices.errorUnknown') : t('common.state.none')) }}</dd>
              </div>
              <div class="device-caps">
                <dt>{{ t('settings.devices.capabilities') }}</dt>
                <dd><span v-for="cap of row.capabilities" :key="cap">{{ actionName(cap) }}</span></dd>
              </div>
            </dl>
          </article>
        </template>
        <footer v-if="snapshot.total > snapshot.page_size || query || status !== 'total'">
          <span>{{ t('settings.devices.matched', { count: formatNumber(snapshot.total) }) }}</span>
          <NPagination v-if="snapshot.total > snapshot.page_size" v-model:page="page" size="small"
            :page-size="snapshot.page_size" :item-count="snapshot.total" :page-slot="5" />
        </footer>
      </template>
    </section>

    <DevicePairing v-if="pairing && scope.kind === 'owner'" :workspace="scope.workspaceId" :workspace-name="scope.workspaceName"
      @paired="paired" @close="pairing = false" />
    <NModal v-if="revokeTarget" :show="true" preset="card" style="width: min(440px, 94vw)"
      :title="t('settings.devices.confirmRevoke', { name: revokeTarget.name })"
      :mask-closable="!revoking" :close-on-esc="!revoking" :closable="!revoking"
      @update:show="show => { if (!show) revokeTarget = undefined; }">
      <p>{{ revokeTarget.owner_name }} · {{ revokeTarget.workspace_name }}</p>
      <p>{{ t('settings.devices.revokeInfo') }}</p>
      <NAlert v-if="revokeError" type="error">{{ requestError(revokeError, true) }}</NAlert>
      <template #footer>
        <div class="device-actions">
          <NButton :disabled="revoking" @click="revokeTarget = undefined">{{ t('common.action.cancel') }}</NButton>
          <NButton type="error" :loading="revoking" @click="revoke">{{ t('settings.devices.revoke') }}</NButton>
        </div>
      </template>
    </NModal>
  </section>
</template>

<style scoped src="./devices.css"></style>
