<script setup lang="ts">
import { computed, onUnmounted, ref, watch } from 'vue';
import {
  NAlert,
  NButton,
  NForm,
  NFormItem,
  NInput,
  NSkeleton,
  NSwitch,
  NTag,
  useDialog,
  useMessage,
} from 'naive-ui';
import D2PageHeader from '../components/D2PageHeader.vue';
import D2ChannelLogo from '../components/D2ChannelLogo.vue';
import D2EmployeeAvatar from '../components/D2EmployeeAvatar.vue';
import PlatformFeishuRegistration from './PlatformFeishuRegistration.vue';
import PlatformDingTalkRegistration from './PlatformDingTalkRegistration.vue';
import PlatformWecomRegistration from './PlatformWecomRegistration.vue';
import { D2ApiError } from '../api/client';
import {
  channelLabels,
  workspaceChannelsApi,
  type ChannelProvider,
  type WorkspaceChannelsResponse,
  type WorkspaceChannelSummary,
} from '../api/channels';
import type { FeishuBinding } from '../api/feishu';
import type { WeComRegistrationCredentials } from '../api/wecom-registration';
import { t } from '../i18n';

const props = defineProps<{
  workspace: string;
}>();

const emit = defineEmits<{
  navigate: [view: string, param?: string, targetId?: string, extraType?: string];
  superAgentActivated: [agentId: string];
}>();

const message = useMessage();
const dialog = useDialog();

const PROVIDERS: readonly ChannelProvider[] = ['feishu', 'dingtalk', 'wecom'];

const overview = ref<WorkspaceChannelsResponse | null>(null);
const loading = ref(false);
const error = ref('');
const activating = ref(false);

const selectedProvider = ref<ChannelProvider | null>(null);
const setupMode = ref<'manual' | 'qr'>('manual');
const binding = ref<FeishuBinding | null>(null);
const detailLoading = ref(false);
const detailError = ref('');

const appId = ref('');
const appSecret = ref('');
const enabled = ref(true);
const testing = ref(false);
const testNotice = ref('');
const testReceipt = ref('');
const saving = ref(false);
const qrBusy = ref(false);

let overviewGeneration = 0;
let overviewController = new AbortController();
let detailGeneration = 0;
let detailController = new AbortController();

const canManage = computed(() => overview.value?.can_manage === true);
const superAgent = computed(() => overview.value?.super_agent ?? null);

const channelRows = computed<WorkspaceChannelSummary[]>(() => {
  const byProvider = new Map((overview.value?.channels ?? []).map(item => [item.provider, item]));
  return PROVIDERS.map(provider => {
    const found = byProvider.get(provider);
    if (found) return found;
    return {
      provider,
      enabled: false,
      configured: false,
      connected: false,
    };
  });
});

function channelStatusKey(row: WorkspaceChannelSummary): 'connected' | 'configured' | 'disabled' | 'unbound' {
  if (row.connected) return 'connected';
  if (row.configured || row.app_id) return row.enabled ? 'configured' : 'disabled';
  return 'unbound';
}

function statusTagType(key: 'connected' | 'configured' | 'disabled' | 'unbound'): 'success' | 'info' | 'warning' | 'default' {
  if (key === 'connected') return 'success';
  if (key === 'configured') return 'info';
  if (key === 'disabled') return 'warning';
  return 'default';
}

const fieldLabels = computed(() => {
  if (selectedProvider.value === 'dingtalk') {
    return {
      appId: t('channels.workspace.fieldClientId'),
      appSecret: t('channels.workspace.fieldClientSecret'),
    };
  }
  if (selectedProvider.value === 'wecom') {
    return {
      appId: t('channels.workspace.fieldBotId'),
      appSecret: t('channels.workspace.fieldBotSecret'),
    };
  }
  return {
    appId: t('channels.workspace.fieldAppId'),
    appSecret: t('channels.workspace.fieldAppSecret'),
  };
});

async function loadOverview() {
  const g = ++overviewGeneration;
  overviewController.abort();
  overviewController = new AbortController();
  const signal = overviewController.signal;
  const ws = props.workspace;
  loading.value = true;
  error.value = '';
  try {
    const res = await workspaceChannelsApi.list(ws, signal);
    if (g !== overviewGeneration || ws !== props.workspace || signal.aborted) return;
    overview.value = res;
  } catch (e) {
    if (g === overviewGeneration && !signal.aborted) {
      error.value = e instanceof Error ? e.message : t('channels.workspace.loadFailed');
    }
  } finally {
    if (g === overviewGeneration) loading.value = false;
  }
}

async function activateSuperAgent() {
  if (!canManage.value || activating.value) return;
  const ws = props.workspace;
  activating.value = true;
  error.value = '';
  try {
    const res = await workspaceChannelsApi.ensureSuperAgent(ws);
    if (ws !== props.workspace) return;
    message.success(t('channels.workspace.superAgentActivated'));
    emit('superAgentActivated', res.agent_id);
    await loadOverview();
  } catch (e) {
    if (ws === props.workspace) {
      error.value = e instanceof Error ? e.message : t('channels.workspace.ensureFailed');
    }
  } finally {
    activating.value = false;
  }
}

async function openChannelConfig(provider: ChannelProvider) {
  selectedProvider.value = provider;
  setupMode.value = 'manual';
  testNotice.value = '';
  testReceipt.value = '';
  detailError.value = '';
  binding.value = null;

  if (!superAgent.value?.agent_id) {
    appId.value = '';
    appSecret.value = '';
    enabled.value = true;
    return;
  }

  const g = ++detailGeneration;
  detailController.abort();
  detailController = new AbortController();
  const signal = detailController.signal;
  const ws = props.workspace;
  detailLoading.value = true;
  try {
    const res = await workspaceChannelsApi.get(ws, provider, signal, true);
    if (g !== detailGeneration || ws !== props.workspace || selectedProvider.value !== provider || signal.aborted) {
      return;
    }
    binding.value = res;
    appId.value = res.app_id || '';
    appSecret.value = '';
    enabled.value = res.enabled;
  } catch (e) {
    if (g !== detailGeneration || signal.aborted) return;
    if (e instanceof D2ApiError && e.status === 404 && e.code === 'channel_not_configured') {
      binding.value = null;
      appId.value = '';
      appSecret.value = '';
      enabled.value = true;
    } else {
      detailError.value = e instanceof Error ? e.message : t('channels.workspace.detailLoadFailed');
    }
  } finally {
    if (g === detailGeneration) detailLoading.value = false;
  }
}

function invalidateTestReceipt() {
  testReceipt.value = '';
  testNotice.value = '';
}

async function runTestConnection() {
  const provider = selectedProvider.value;
  if (!provider || !canManage.value || testing.value || !superAgent.value?.agent_id) return;
  const trimmedId = appId.value.trim();
  const trimmedSecret = appSecret.value.trim();
  if (!trimmedId) {
    detailError.value = t('channels.workspace.appIdRequired');
    return;
  }
  if (!trimmedSecret) {
    detailError.value = t('channels.workspace.appSecretRequired');
    return;
  }
  const ws = props.workspace;
  testing.value = true;
  detailError.value = '';
  testNotice.value = '';
  try {
    const res = await workspaceChannelsApi.testConnection(ws, provider, {
      version: binding.value?.config_revision ?? 0,
      app_id: trimmedId,
      app_secret: trimmedSecret,
    });
    if (ws !== props.workspace || selectedProvider.value !== provider) return;
    testReceipt.value = res.receipt || '';
    testNotice.value =
      res.credential_status === 'verified'
        ? t('channels.workspace.testPassed')
        : t('channels.workspace.testFormatOnly');
  } catch (e) {
    if (ws === props.workspace && selectedProvider.value === provider) {
      detailError.value = e instanceof Error ? e.message : t('channels.workspace.testFailed');
    }
  } finally {
    testing.value = false;
  }
}

async function performSave(confirmedImpact = false) {
  const provider = selectedProvider.value;
  if (!provider || !canManage.value || saving.value || !superAgent.value?.agent_id) return;
  const trimmedId = appId.value.trim();
  const trimmedSecret = appSecret.value.trim();
  if (!trimmedId) {
    detailError.value = t('channels.workspace.appIdRequired');
    return;
  }
  const replacingApp = Boolean(binding.value?.app_id && binding.value.app_id !== trimmedId);
  if ((!binding.value?.has_secret || replacingApp) && !trimmedSecret) {
    detailError.value = t('channels.workspace.appSecretRequired');
    return;
  }
  const impact = binding.value?.rebind_impact;
  if (replacingApp && !confirmedImpact && impact && (impact.allow_entries > 0 || impact.deny_entries > 0)) {
    dialog.warning({
      title: t('channels.workspace.rebindConfirmTitle'),
      content: t('channels.workspace.rebindConfirmBody', {
        allow: impact.allow_entries,
        deny: impact.deny_entries,
      }),
      positiveText: t('channels.workspace.rebindConfirmOk'),
      negativeText: t('common.action.cancel'),
      onPositiveClick: () => performSave(true),
    });
    return;
  }

  const ws = props.workspace;
  saving.value = true;
  detailError.value = '';
  try {
    const saved = await workspaceChannelsApi.save(ws, provider, {
      version: binding.value?.config_revision ?? 0,
      app_id: trimmedId,
      ...(trimmedSecret ? { app_secret: trimmedSecret } : {}),
      enabled: enabled.value,
      ...(testReceipt.value ? { test_receipt: testReceipt.value } : {}),
      ...(confirmedImpact ? { confirmed_impact: true } : {}),
    });
    if (ws !== props.workspace || selectedProvider.value !== provider) return;
    binding.value = saved;
    appSecret.value = '';
    testReceipt.value = '';
    testNotice.value = '';
    message.success(t('channels.workspace.savedSuccess', { channel: channelLabels[provider] }));
    await loadOverview();
  } catch (e) {
    if (ws === props.workspace && selectedProvider.value === provider) {
      detailError.value = e instanceof Error ? e.message : t('channels.shared.saveFailed');
    }
  } finally {
    saving.value = false;
  }
}

async function handleQrSaved() {
  message.success(t('channels.workspace.qrSavedNotice'));
  await loadOverview();
  if (selectedProvider.value) {
    await openChannelConfig(selectedProvider.value);
  }
}

function handleWecomQrCredentials(creds: WeComRegistrationCredentials) {
  appId.value = creds.botId;
  appSecret.value = creds.secret;
  enabled.value = true;
  setupMode.value = 'manual';
  invalidateTestReceipt();
}

watch(
  () => props.workspace,
  () => {
    overviewGeneration++;
    detailGeneration++;
    overviewController.abort();
    detailController.abort();
    overview.value = null;
    selectedProvider.value = null;
    binding.value = null;
    void loadOverview();
  },
  { immediate: true },
);

onUnmounted(() => {
  overviewGeneration++;
  detailGeneration++;
  overviewController.abort();
  detailController.abort();
});
</script>

<template>
  <div class="d2-channels-view">
    <D2PageHeader :title="t('channels.workspace.title')">
      <template #actions>
        <NButton size="small" secondary @click="loadOverview">{{ t('common.action.refresh') }}</NButton>
      </template>
    </D2PageHeader>
    <p class="channels-subtitle">{{ t('channels.workspace.subtitle') }}</p>

    <NAlert v-if="error" type="error" role="alert">{{ error }}</NAlert>
    <NSkeleton v-if="loading && !overview" text :repeat="5" />

    <template v-else-if="overview">
      <!-- Super Agent Banner -->
      <section class="super-agent-banner" data-testid="super-agent-channel-banner">
        <div class="sab-identity">
          <D2EmployeeAvatar
            :name="superAgent?.name || t('channels.workspace.superAgentTitle')"
            :preset="superAgent?.avatar || ''"
            :identity-key="superAgent?.agent_id || 'super-agent'"
            assistant
            size="md"
          />
          <div class="sab-meta">
            <div class="sab-title-row">
              <strong>{{ superAgent?.name || t('channels.workspace.superAgentTitle') }}</strong>
              <NTag
                size="small"
                round
                :bordered="false"
                :type="superAgent?.agent_id ? (superAgent.ready ? 'success' : 'info') : 'warning'"
              >
                {{
                  superAgent?.agent_id
                    ? superAgent.ready
                      ? t('channels.workspace.superAgentReady')
                      : t('channels.workspace.superAgentPending')
                    : t('channels.workspace.superAgentMissing')
                }}
              </NTag>
            </div>
            <p v-if="!superAgent?.agent_id" class="sab-desc">
              {{ t('channels.workspace.superAgentMissingDesc') }}
            </p>
          </div>
        </div>
        <div class="sab-actions">
          <NButton
            v-if="!superAgent?.agent_id && canManage"
            size="small"
            type="primary"
            data-testid="activate-super-agent-btn"
            :loading="activating"
            @click="activateSuperAgent"
          >
            {{ activating ? t('channels.workspace.activatingSuperAgent') : t('channels.workspace.activateSuperAgent') }}
          </NButton>
          <template v-else-if="superAgent?.agent_id">
            <NButton size="small" type="primary" @click="emit('navigate', 'chat', undefined, superAgent.agent_id)">
              {{ t('channels.workspace.openSuperAgentChat') }}
            </NButton>
            <NButton
              v-if="canManage"
              size="small"
              secondary
              @click="emit('navigate', 'employees', 'rules', superAgent.agent_id)"
            >
              {{ t('channels.workspace.configureAccessRules') }}
            </NButton>
          </template>
        </div>
      </section>

      <NAlert v-if="!canManage" type="info">{{ t('channels.workspace.readOnlyNotice') }}</NAlert>

      <NAlert v-if="overview.legacy_agent_binding_count > 0" type="info" data-testid="legacy-bindings-notice">
        <div class="legacy-alert-row">
          <span>{{ t('channels.workspace.legacyNotice', { count: overview.legacy_agent_binding_count }) }}</span>
          <NButton size="tiny" secondary @click="emit('navigate', 'employees')">
            {{ t('channels.workspace.openEmployees') }}
          </NButton>
        </div>
      </NAlert>

      <!-- Channels Grid -->
      <div class="channels-cards-grid">
        <!-- Built-in Web channel -->
        <article class="channel-hub-card is-web" data-channel-provider="web">
          <header class="chc-head">
            <D2ChannelLogo platform="web" :size="24" show-label :label-text="t('channels.workspace.webTitle')" />
            <NTag size="small" round :bordered="false" type="success">
              {{ t('channels.workspace.webBadge') }}
            </NTag>
          </header>
          <p class="chc-desc">{{ t('channels.workspace.webDesc') }}</p>
          <footer class="chc-footer">
            <NButton
              v-if="superAgent?.agent_id"
              size="small"
              secondary
              @click="emit('navigate', 'chat', undefined, superAgent.agent_id)"
            >
              {{ t('channels.workspace.openSuperAgentChat') }}
            </NButton>
          </footer>
        </article>

        <!-- IM Provider Cards -->
        <article
          v-for="row in channelRows"
          :key="row.provider"
          class="channel-hub-card"
          :class="{ selected: selectedProvider === row.provider }"
          :data-channel-provider="row.provider"
        >
          <header class="chc-head">
            <D2ChannelLogo :platform="row.provider" :size="24" show-label />
            <NTag size="small" round :bordered="false" :type="statusTagType(channelStatusKey(row))">
              {{ t(`channels.workspace.status.${channelStatusKey(row)}`) }}
            </NTag>
          </header>
          <div class="chc-meta">
            <span v-if="row.app_id" class="chc-app-id">{{ t('channels.shared.appIdPill', { id: row.app_id }) }}</span>
            <span v-if="row.applied_error || row.error_code" class="chc-error">{{ t('channels.shared.registrationError', { code: row.applied_error || row.error_code || '' }) }}</span>
          </div>
          <footer class="chc-footer">
            <NButton
              v-if="canManage"
              size="small"
              :type="selectedProvider === row.provider ? 'primary' : 'default'"
              secondary
              :data-testid="`configure-channel-${row.provider}`"
              @click="openChannelConfig(row.provider)"
            >
              {{ t('channels.workspace.configureAction') }}
            </NButton>
          </footer>
        </article>
      </div>

      <!-- Provider Config Panel -->
      <section v-if="selectedProvider && canManage" class="channel-config-panel" data-testid="channel-config-panel">
        <header class="ccp-head">
          <div class="ccp-title">
            <D2ChannelLogo :platform="selectedProvider" :size="20" />
            <h3>{{ t('channels.workspace.panelTitle', { channel: channelLabels[selectedProvider] }) }}</h3>
          </div>
          <div class="ccp-head-actions">
            <NButton
              size="tiny"
              :type="setupMode === 'manual' ? 'primary' : 'default'"
              secondary
              :disabled="qrBusy"
              @click="setupMode = 'manual'"
            >
              {{ t('channels.workspace.modeManual') }}
            </NButton>
            <NButton
              size="tiny"
              :type="setupMode === 'qr' ? 'primary' : 'default'"
              secondary
              :disabled="!superAgent?.agent_id"
              @click="setupMode = 'qr'"
            >
              {{ t('channels.workspace.modeQr') }}
            </NButton>
            <NButton size="tiny" quaternary :disabled="saving || testing || qrBusy" @click="selectedProvider = null">
              {{ t('common.action.close') }}
            </NButton>
          </div>
        </header>

        <NAlert v-if="!superAgent?.agent_id" type="warning">
          {{ t('channels.workspace.noSuperAgentForConfig') }}
        </NAlert>
        <NSkeleton v-else-if="detailLoading" text :repeat="4" />
        <template v-else>
          <NAlert v-if="detailError" type="error" role="alert">{{ detailError }}</NAlert>
          <NAlert v-if="testNotice" type="success" role="status">{{ testNotice }}</NAlert>

          <template v-if="setupMode === 'qr'">
            <PlatformFeishuRegistration
              v-if="selectedProvider === 'feishu'"
              :workspace="workspace"
              :employee-id="superAgent.agent_id"
              :identity="`${workspace}:${superAgent.agent_id}:feishu`"
              :configured="Boolean(binding?.app_id)"
              :disabled="saving"
              @changed="handleQrSaved"
              @busy="v => { qrBusy = v; }"
            />
            <PlatformDingTalkRegistration
              v-else-if="selectedProvider === 'dingtalk'"
              :workspace="workspace"
              :employee-id="superAgent.agent_id"
              :identity="`${workspace}:${superAgent.agent_id}:dingtalk`"
              :employee-name="superAgent.name || ''"
              :configured="Boolean(binding?.app_id)"
              :disabled="saving"
              @changed="handleQrSaved"
              @busy="v => { qrBusy = v; }"
            />
            <PlatformWecomRegistration
              v-else
              :context="`${workspace}:${superAgent.agent_id}:wecom`"
              :employee-name="superAgent.name || ''"
              :existing-binding="Boolean(binding?.app_id)"
              :disabled="saving"
              @credentials="handleWecomQrCredentials"
              @busy-changed="v => { qrBusy = v; }"
            />
          </template>

          <NForm v-else label-placement="top" :disabled="saving || testing">
            <NFormItem :label="fieldLabels.appId">
              <NInput
                v-model:value="appId"
                :maxlength="256"
                data-testid="channel-app-id-input"
                @update:value="invalidateTestReceipt"
              />
            </NFormItem>
            <NFormItem :label="fieldLabels.appSecret">
              <NInput
                v-model:value="appSecret"
                type="password"
                autocomplete="new-password"
                :maxlength="4096"
                data-testid="channel-app-secret-input"
                :placeholder="binding?.has_secret ? t('channels.workspace.secretKeepHint') : ''"
                @update:value="invalidateTestReceipt"
              />
            </NFormItem>
            <div class="ccp-switch-row">
              <span>{{ t('channels.workspace.enabledLabel') }}</span>
              <NSwitch v-model:value="enabled" :disabled="saving || testing" />
            </div>
            <div class="ccp-form-actions">
              <NButton
                size="small"
                secondary
                data-testid="channel-test-btn"
                :loading="testing"
                :disabled="saving || !appId.trim() || !appSecret.trim()"
                @click="runTestConnection"
              >
                {{ testing ? t('channels.workspace.testingConnection') : t('channels.workspace.testConnection') }}
              </NButton>
              <NButton
                size="small"
                type="primary"
                data-testid="channel-save-btn"
                :loading="saving"
                :disabled="testing || !appId.trim()"
                @click="performSave(false)"
              >
                {{ t('channels.workspace.saveConfig') }}
              </NButton>
            </div>
          </NForm>
        </template>
      </section>
    </template>
  </div>
</template>

<style scoped>
.d2-channels-view {
  display: flex;
  flex-direction: column;
  gap: 16px;
}
.channels-subtitle {
  margin: -6px 0 0;
  font-size: 13px;
  color: var(--id-text-secondary);
}
.super-agent-banner {
  display: flex;
  align-items: center;
  justify-content: space-between;
  gap: 16px;
  flex-wrap: wrap;
  padding: 16px 20px;
  background: var(--id-bg-surface);
  border: 1px solid var(--id-border-subtle);
  border-radius: var(--id-radius-lg);
}
.sab-identity {
  display: flex;
  align-items: center;
  gap: 12px;
  min-width: 0;
}
.sab-meta {
  display: flex;
  flex-direction: column;
  gap: 4px;
  min-width: 0;
}
.sab-title-row {
  display: flex;
  align-items: center;
  gap: 8px;
  flex-wrap: wrap;
}
.sab-title-row strong {
  font-size: 15px;
  color: var(--id-text-primary);
}
.sab-desc {
  margin: 0;
  font-size: 12px;
  color: var(--id-text-secondary);
}
.sab-actions {
  display: flex;
  align-items: center;
  gap: 8px;
  flex-wrap: wrap;
}
.legacy-alert-row {
  display: flex;
  align-items: center;
  justify-content: space-between;
  gap: 10px;
  flex-wrap: wrap;
}
.channels-cards-grid {
  display: grid;
  grid-template-columns: repeat(auto-fit, minmax(240px, 1fr));
  gap: 14px;
}
.channel-hub-card {
  display: flex;
  flex-direction: column;
  gap: 12px;
  padding: 16px 18px;
  background: var(--id-bg-surface);
  border: 1px solid var(--id-border-subtle);
  border-radius: var(--id-radius-lg);
  transition: border-color var(--id-transition-fast);
}
.channel-hub-card.selected {
  border-color: var(--id-accent-primary);
}
.chc-head {
  display: flex;
  align-items: center;
  justify-content: space-between;
  gap: 8px;
  flex-wrap: wrap;
}
.chc-desc {
  margin: 0;
  font-size: 12px;
  color: var(--id-text-secondary);
  line-height: 1.55;
}
.chc-meta {
  display: flex;
  flex-direction: column;
  gap: 4px;
  min-height: 20px;
}
.chc-app-id {
  font-size: 12px;
  color: var(--id-text-muted);
  overflow-wrap: anywhere;
}
.chc-error {
  font-size: 12px;
  color: var(--id-status-error, #dc2626);
}
.chc-footer {
  margin-top: auto;
  display: flex;
  justify-content: flex-end;
}
.channel-config-panel {
  display: flex;
  flex-direction: column;
  gap: 14px;
  padding: 18px 20px;
  background: var(--id-bg-surface);
  border: 1px solid var(--id-border-subtle);
  border-radius: var(--id-radius-lg);
}
.ccp-head {
  display: flex;
  align-items: center;
  justify-content: space-between;
  gap: 12px;
  flex-wrap: wrap;
}
.ccp-title {
  display: flex;
  align-items: center;
  gap: 8px;
}
.ccp-title h3 {
  margin: 0;
  font-size: 15px;
  font-weight: 600;
  color: var(--id-text-primary);
}
.ccp-head-actions {
  display: flex;
  align-items: center;
  gap: 6px;
  flex-wrap: wrap;
}
.ccp-switch-row {
  display: flex;
  align-items: center;
  justify-content: space-between;
  gap: 12px;
  margin-bottom: 14px;
  font-size: 13px;
  color: var(--id-text-primary);
}
.ccp-form-actions {
  display: flex;
  justify-content: flex-end;
  gap: 8px;
  flex-wrap: wrap;
}
</style>
