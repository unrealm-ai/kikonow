<script setup lang="ts">
import { ref, computed, watch, onUnmounted } from 'vue';
import {
  NAlert, NButton, NDrawer, NDrawerContent, NEmpty, NForm, NFormItem, NInput,
  NInputNumber, NPopconfirm, NSelect, NSkeleton, NSwitch, NTag, useMessage,
} from 'naive-ui';
import { activeWorkspaceId, D2ApiError } from '../api/client';
import { platformRequest } from '../api/platform';
import {
  sandboxesApi,
  type SandboxTemplate,
  type WorkspaceSandbox,
} from '../api/sandboxes';
import { formatDateTime, t } from '../i18n';

const message = useMessage();
const role = ref('');
const canManage = computed(() => ['owner', 'admin'].includes(role.value));
const loading = ref(false);
const error = ref('');
const includeAll = ref(false);
const sandboxes = ref<WorkspaceSandbox[]>([]);
const templates = ref<SandboxTemplate[]>([]);

const showCreate = ref(false);
const showTemplates = ref(false);
const showDetail = ref(false);
const detailLoading = ref(false);
const detail = ref<WorkspaceSandbox | null>(null);
const busy = ref(false);

const createForm = ref({
  name: '',
  lifecycle_kind: 'persistent' as 'persistent' | 'ephemeral',
  repo_kind: 'git' as 'git' | 'plain',
  template_id: null as string | null,
  keep_alive: false,
  idle_ttl_seconds: null as number | null,
});

const templateForm = ref({
  name: '',
  description: '',
  image_ref: '',
  memory_mb: 2048,
  pids_limit: 256,
  network_policy: 'private' as 'private' | 'none',
});

let loadController: AbortController | undefined;
let detailController: AbortController | undefined;

const lifecycleOptions = computed(() => [
  { label: t('resources.sandboxes.kind.persistent'), value: 'persistent' },
  { label: t('resources.sandboxes.kind.ephemeral'), value: 'ephemeral' },
]);

const repoOptions = computed(() => [
  { label: t('resources.sandboxes.repo.git'), value: 'git' },
  { label: t('resources.sandboxes.repo.plain'), value: 'plain' },
]);

const networkOptions = computed(() => [
  { label: t('resources.sandboxes.templates.networkPrivate'), value: 'private' },
  { label: t('resources.sandboxes.templates.networkNone'), value: 'none' },
]);

const templateSelectOptions = computed(() =>
  templates.value.map((tpl) => ({ label: tpl.name, value: tpl.id })),
);

watch(() => createForm.value.lifecycle_kind, (kind) => {
  if (kind === 'ephemeral') createForm.value.keep_alive = false;
});

function sandboxDisplayName(item: WorkspaceSandbox): string {
  if (item.name.trim()) return item.name;
  return `${t('resources.sandboxes.unnamed')} (${item.id.slice(0, 8)})`;
}

function stateLabel(state: WorkspaceSandbox['state']): string {
  return t(`resources.sandboxes.state.${state}`);
}

function stateType(state: WorkspaceSandbox['state']): 'success' | 'warning' | 'error' | 'default' {
  if (state === 'ready') return 'success';
  if (state === 'preparing' || state === 'stopping') return 'warning';
  if (state === 'unknown') return 'error';
  return 'default';
}

function ownerLabel(kind: WorkspaceSandbox['ownership_kind']): string {
  return t(`resources.sandboxes.owner.${kind}`);
}

function networkLabel(policy: SandboxTemplate['network_policy']): string {
  return policy === 'none'
    ? t('resources.sandboxes.templates.networkNone')
    : t('resources.sandboxes.templates.networkPrivate');
}

function isolationLabel(mode: 'shared' | 'git_worktree' | 'dir_lock'): string {
  if (mode === 'git_worktree') return t('resources.sandboxes.attachments.isolationWorktree');
  if (mode === 'dir_lock') return t('resources.sandboxes.attachments.isolationDirLock');
  return t('resources.sandboxes.attachments.isolationShared');
}

async function load() {
  const workspace = activeWorkspaceId.value;
  if (!workspace) return;
  loadController?.abort();
  const controller = new AbortController();
  loadController = controller;
  loading.value = true;
  error.value = '';
  try {
    const [ws, listRes, tplRes] = await Promise.all([
      platformRequest<{ role?: string }>(`/workspaces/${workspace}`, { signal: controller.signal }).catch(() => ({ role: '' })),
      sandboxesApi.listSandboxes(workspace, includeAll.value, controller.signal),
      sandboxesApi.listTemplates(workspace, controller.signal),
    ]);
    if (controller.signal.aborted || workspace !== activeWorkspaceId.value) return;
    role.value = ws.role || '';
    sandboxes.value = listRes.items || [];
    templates.value = tplRes.items || [];
  } catch (err) {
    if (controller.signal.aborted) return;
    error.value = err instanceof D2ApiError ? err.message : t('resources.panel.loadFailed', { label: t('resources.tabs.sandboxes') });
  } finally {
    if (loadController === controller) loading.value = false;
  }
}

async function openDetail(item: WorkspaceSandbox) {
  const workspace = activeWorkspaceId.value;
  if (!workspace) return;
  detailController?.abort();
  const controller = new AbortController();
  detailController = controller;
  showDetail.value = true;
  detailLoading.value = true;
  detail.value = item;
  try {
    const full = await sandboxesApi.getSandbox(workspace, item.id, controller.signal);
    if (controller.signal.aborted || workspace !== activeWorkspaceId.value) return;
    detail.value = full;
  } catch (err) {
    if (!controller.signal.aborted) {
      message.error(err instanceof D2ApiError ? err.message : t('resources.common.actionFailed'));
    }
  } finally {
    if (detailController === controller) detailLoading.value = false;
  }
}

async function submitCreate() {
  const workspace = activeWorkspaceId.value;
  if (!workspace || !createForm.value.name.trim()) return;
  busy.value = true;
  try {
    await sandboxesApi.createSandbox(workspace, {
      name: createForm.value.name.trim(),
      lifecycle_kind: createForm.value.lifecycle_kind,
      repo_kind: createForm.value.repo_kind,
      template_id: createForm.value.template_id || null,
      keep_alive: createForm.value.lifecycle_kind === 'persistent' ? createForm.value.keep_alive : false,
      idle_ttl_seconds: createForm.value.idle_ttl_seconds || null,
    });
    message.success(t('resources.sandboxes.toast.created'));
    showCreate.value = false;
    createForm.value = {
      name: '',
      lifecycle_kind: 'persistent',
      repo_kind: 'git',
      template_id: null,
      keep_alive: false,
      idle_ttl_seconds: null,
    };
    await load();
  } catch (err) {
    message.error(err instanceof D2ApiError ? err.message : t('resources.common.saveFailed'));
  } finally {
    busy.value = false;
  }
}

async function toggleKeepAlive(item: WorkspaceSandbox) {
  const workspace = activeWorkspaceId.value;
  if (!workspace) return;
  busy.value = true;
  try {
    await sandboxesApi.updateSandbox(workspace, item.id, { keep_alive: !item.keep_alive });
    message.success(t('resources.sandboxes.toast.updated'));
    await load();
  } catch (err) {
    message.error(err instanceof D2ApiError ? err.message : t('resources.common.updateFailed'));
  } finally {
    busy.value = false;
  }
}

async function destroySandbox(item: WorkspaceSandbox) {
  const workspace = activeWorkspaceId.value;
  if (!workspace) return;
  busy.value = true;
  try {
    await sandboxesApi.destroySandbox(workspace, item.id);
    message.success(t('resources.sandboxes.toast.destroyed'));
    if (detail.value?.id === item.id) showDetail.value = false;
    await load();
  } catch (err) {
    message.error(err instanceof D2ApiError ? err.message : t('resources.common.actionFailed'));
  } finally {
    busy.value = false;
  }
}

async function releaseAttachment(sandboxId: string, attachmentId: string) {
  const workspace = activeWorkspaceId.value;
  if (!workspace) return;
  busy.value = true;
  try {
    await sandboxesApi.releaseAttachment(workspace, sandboxId, attachmentId);
    message.success(t('resources.sandboxes.toast.attachmentReleased'));
    const full = await sandboxesApi.getSandbox(workspace, sandboxId);
    detail.value = full;
    await load();
  } catch (err) {
    message.error(err instanceof D2ApiError ? err.message : t('resources.common.actionFailed'));
  } finally {
    busy.value = false;
  }
}

async function submitTemplate() {
  const workspace = activeWorkspaceId.value;
  if (!workspace || !templateForm.value.name.trim()) return;
  busy.value = true;
  try {
    await sandboxesApi.createTemplate(workspace, {
      name: templateForm.value.name.trim(),
      description: templateForm.value.description.trim(),
      image_ref: templateForm.value.image_ref.trim(),
      memory_mb: templateForm.value.memory_mb,
      pids_limit: templateForm.value.pids_limit,
      network_policy: templateForm.value.network_policy,
    });
    message.success(t('resources.sandboxes.toast.templateCreated'));
    templateForm.value = {
      name: '',
      description: '',
      image_ref: '',
      memory_mb: 2048,
      pids_limit: 256,
      network_policy: 'private',
    };
    await load();
  } catch (err) {
    message.error(err instanceof D2ApiError ? err.message : t('resources.common.saveFailed'));
  } finally {
    busy.value = false;
  }
}

async function deleteTemplate(id: string) {
  const workspace = activeWorkspaceId.value;
  if (!workspace) return;
  busy.value = true;
  try {
    await sandboxesApi.deleteTemplate(workspace, id);
    message.success(t('resources.sandboxes.toast.templateDeleted'));
    await load();
  } catch (err) {
    message.error(err instanceof D2ApiError ? err.message : t('resources.common.actionFailed'));
  } finally {
    busy.value = false;
  }
}

watch([activeWorkspaceId, includeAll], () => { void load(); }, { immediate: true });
onUnmounted(() => {
  loadController?.abort();
  detailController?.abort();
});
</script>

<template>
  <div class="d2-sandbox-pool">
    <div class="sandbox-toolbar">
      <div class="sandbox-hint">
        <strong>{{ t('resources.sandboxes.hintLead') }}</strong>{{ t('resources.sandboxes.hintBody') }}
      </div>
      <div class="sandbox-actions">
        <div class="sandbox-filter-toggle">
          <span>{{ includeAll ? t('resources.sandboxes.filter.includeAll') : t('resources.sandboxes.filter.poolOnly') }}</span>
          <NSwitch v-model:value="includeAll" size="small" />
        </div>
        <NButton size="small" :loading="loading" @click="load">
          {{ t('resources.sandboxes.action.refresh') }}
        </NButton>
        <NButton size="small" @click="showTemplates = true">
          {{ t('resources.sandboxes.action.templates') }}
        </NButton>
        <NButton v-if="canManage" type="primary" size="small" @click="showCreate = true">
          {{ t('resources.sandboxes.action.add') }}
        </NButton>
      </div>
    </div>

    <NAlert v-if="!loading && role && !canManage" type="info" :bordered="false">
      {{ t('resources.sandboxes.readonlyNotice') }}
    </NAlert>
    <NAlert v-if="error" type="error" :bordered="false">{{ error }}</NAlert>

    <div v-if="loading && !sandboxes.length" class="sandbox-grid">
      <NSkeleton text :repeat="4" />
    </div>
    <NEmpty v-else-if="!sandboxes.length" :description="t('resources.sandboxes.empty')" />

    <div v-else class="sandbox-grid">
      <div v-for="item in sandboxes" :key="item.id" class="sandbox-card">
        <div class="sandbox-card-head">
          <div class="sandbox-card-title-group">
            <span class="sandbox-card-title">{{ sandboxDisplayName(item) }}</span>
            <div class="sandbox-badges">
              <NTag size="small" :type="stateType(item.state)" :bordered="false">{{ stateLabel(item.state) }}</NTag>
              <NTag size="small" :bordered="false">{{ t(`resources.sandboxes.kind.${item.lifecycle_kind}`) }}</NTag>
              <NTag size="small" :bordered="false">{{ t(`resources.sandboxes.repo.${item.repo_kind}`) }}</NTag>
              <NTag size="small" :bordered="false">{{ ownerLabel(item.ownership_kind) }}</NTag>
              <NTag v-if="item.keep_alive" size="small" type="info" :bordered="false">{{ t('resources.sandboxes.badge.keepAlive') }}</NTag>
              <NTag v-if="item.lifecycle !== 'active'" size="small" type="warning" :bordered="false">
                {{ t(`resources.sandboxes.lifecycle.${item.lifecycle}`) }}
              </NTag>
            </div>
          </div>
          <div class="sandbox-card-ops">
            <NButton size="tiny" secondary @click="openDetail(item)">
              {{ t('resources.sandboxes.action.inspect') }}
            </NButton>
            <NButton
              v-if="canManage && item.pool_managed && item.lifecycle === 'active' && item.lifecycle_kind === 'persistent'"
              size="tiny"
              quaternary
              :disabled="busy"
              @click="toggleKeepAlive(item)"
            >
              {{ item.keep_alive ? t('resources.sandboxes.action.disableKeepAlive') : t('resources.sandboxes.action.enableKeepAlive') }}
            </NButton>
            <NPopconfirm
              v-if="canManage && item.pool_managed && item.lifecycle === 'active'"
              :positive-text="t('resources.sandboxes.action.confirmDestroy')"
              @positive-click="destroySandbox(item)"
            >
              <template #trigger>
                <NButton size="tiny" quaternary type="error" :disabled="busy">
                  {{ t('resources.sandboxes.action.destroy') }}
                </NButton>
              </template>
              {{ t('resources.sandboxes.confirmDestroyBody', { name: sandboxDisplayName(item) }) }}
            </NPopconfirm>
          </div>
        </div>

        <div class="sandbox-meta-grid">
          <div class="sandbox-meta-item">
            <span class="sandbox-meta-label">{{ t('resources.sandboxes.field.template') }}</span>
            <span>{{ item.template_name || t('resources.sandboxes.field.templateDefault') }}</span>
          </div>
          <div class="sandbox-meta-item">
            <span class="sandbox-meta-label">{{ t('resources.sandboxes.field.attachments') }}</span>
            <span>{{ t('resources.sandboxes.field.attachmentsCount', { count: item.active_attachments }) }}</span>
          </div>
          <div class="sandbox-meta-item">
            <span class="sandbox-meta-label">{{ t('resources.sandboxes.field.host') }}</span>
            <span>{{ item.host_id || t('resources.sandboxes.field.unassigned') }}</span>
          </div>
          <div class="sandbox-meta-item">
            <span class="sandbox-meta-label">{{ t('resources.sandboxes.field.createdAt') }}</span>
            <span>{{ formatDateTime(item.created_at) }}</span>
          </div>
        </div>
      </div>
    </div>

    <NDrawer v-model:show="showCreate" :width="460">
      <NDrawerContent :title="t('resources.sandboxes.drawer.createTitle')" closable>
        <NForm label-placement="top">
          <NFormItem :label="t('resources.sandboxes.form.name')" required>
            <NInput
              v-model:value="createForm.name"
              :placeholder="t('resources.sandboxes.form.namePlaceholder')"
              maxlength="120"
            />
          </NFormItem>
          <NFormItem :label="t('resources.sandboxes.form.lifecycleKind')">
            <NSelect v-model:value="createForm.lifecycle_kind" :options="lifecycleOptions" />
          </NFormItem>
          <NFormItem :label="t('resources.sandboxes.form.repoKind')">
            <NSelect v-model:value="createForm.repo_kind" :options="repoOptions" />
          </NFormItem>
          <NFormItem :label="t('resources.sandboxes.form.template')">
            <NSelect
              v-model:value="createForm.template_id"
              :options="templateSelectOptions"
              clearable
              :placeholder="t('resources.sandboxes.field.templateDefault')"
            />
          </NFormItem>
          <NFormItem :label="t('resources.sandboxes.form.keepAlive')">
            <NSwitch
              v-model:value="createForm.keep_alive"
              :disabled="createForm.lifecycle_kind === 'ephemeral'"
            />
          </NFormItem>
          <NFormItem :label="t('resources.sandboxes.form.idleTTL')">
            <NInputNumber
              v-model:value="createForm.idle_ttl_seconds"
              :min="60"
              :max="2592000"
              clearable
              :placeholder="t('resources.sandboxes.form.idleTTLPlaceholder')"
              style="width: 100%"
            />
          </NFormItem>
          <NButton
            type="primary"
            block
            :loading="busy"
            :disabled="!createForm.name.trim()"
            @click="submitCreate"
          >
            {{ t('resources.sandboxes.action.create') }}
          </NButton>
        </NForm>
      </NDrawerContent>
    </NDrawer>

    <NDrawer v-model:show="showDetail" :width="540">
      <NDrawerContent :title="t('resources.sandboxes.drawer.detailTitle')" closable>
        <NSkeleton v-if="detailLoading" text :repeat="5" />
        <div v-else-if="detail" class="sandbox-detail">
          <div class="sandbox-detail-head">
            <strong>{{ sandboxDisplayName(detail) }}</strong>
            <div class="sandbox-badges">
              <NTag size="small" :type="stateType(detail.state)" :bordered="false">{{ stateLabel(detail.state) }}</NTag>
              <NTag size="small" :bordered="false">{{ t(`resources.sandboxes.kind.${detail.lifecycle_kind}`) }}</NTag>
              <NTag size="small" :bordered="false">{{ t(`resources.sandboxes.repo.${detail.repo_kind}`) }}</NTag>
            </div>
          </div>

          <h4 class="sandbox-section-title">{{ t('resources.sandboxes.attachments.title') }}</h4>
          <NEmpty
            v-if="!detail.attachments?.length"
            :description="t('resources.sandboxes.attachments.empty')"
          />
          <div v-else class="sandbox-attachment-list">
            <div v-for="att in detail.attachments" :key="att.id" class="sandbox-attachment-row">
              <div class="sandbox-attachment-info">
                <div class="sandbox-badges">
                  <strong>{{ att.agent_name || att.agent_id.slice(0, 8) }}</strong>
                  <NTag size="tiny" :type="att.access_mode === 'ro' ? 'warning' : 'success'" :bordered="false">
                    {{ att.access_mode === 'ro' ? t('resources.sandboxes.attachments.accessRo') : t('resources.sandboxes.attachments.accessRw') }}
                  </NTag>
                  <NTag size="tiny" :bordered="false">{{ isolationLabel(att.isolation_mode) }}</NTag>
                  <NTag size="tiny" :type="att.state === 'active' ? 'info' : 'default'" :bordered="false">
                    {{ att.state === 'active' ? t('resources.sandboxes.attachments.stateActive') : t('resources.sandboxes.attachments.stateReleased') }}
                  </NTag>
                </div>
                <div class="sandbox-attachment-sub">
                  <span>{{ att.session_id.slice(0, 8) }}</span>
                  <span v-if="att.worktree_branch">{{ t('resources.sandboxes.attachments.branch', { branch: att.worktree_branch }) }}</span>
                  <span v-if="att.write_scopes?.length">{{ t('resources.sandboxes.attachments.scopes', { scopes: att.write_scopes.join(', ') }) }}</span>
                </div>
              </div>
              <NButton
                v-if="att.state === 'active'"
                size="tiny"
                secondary
                :disabled="busy"
                @click="releaseAttachment(detail.id, att.id)"
              >
                {{ t('resources.sandboxes.action.releaseAttachment') }}
              </NButton>
            </div>
          </div>
        </div>
      </NDrawerContent>
    </NDrawer>

    <NDrawer v-model:show="showTemplates" :width="520">
      <NDrawerContent :title="t('resources.sandboxes.drawer.templatesTitle')" closable>
        <div class="sandbox-templates">
          <NForm v-if="canManage" label-placement="top" class="sandbox-template-form">
            <NFormItem :label="t('resources.sandboxes.templates.name')" required>
              <NInput
                v-model:value="templateForm.name"
                :placeholder="t('resources.sandboxes.templates.namePlaceholder')"
                maxlength="120"
              />
            </NFormItem>
            <NFormItem :label="t('resources.sandboxes.templates.description')">
              <NInput
                v-model:value="templateForm.description"
                :placeholder="t('resources.sandboxes.templates.descriptionPlaceholder')"
                maxlength="1000"
              />
            </NFormItem>
            <NFormItem :label="t('resources.sandboxes.templates.imageRef')">
              <NInput
                v-model:value="templateForm.image_ref"
                :placeholder="t('resources.sandboxes.templates.imageRefPlaceholder')"
                maxlength="512"
              />
            </NFormItem>
            <div class="sandbox-form-row">
              <NFormItem :label="t('resources.sandboxes.templates.memoryMB')">
                <NInputNumber v-model:value="templateForm.memory_mb" :min="256" :max="65536" :step="256" />
              </NFormItem>
              <NFormItem :label="t('resources.sandboxes.templates.pidsLimit')">
                <NInputNumber v-model:value="templateForm.pids_limit" :min="32" :max="4096" :step="32" />
              </NFormItem>
            </div>
            <NFormItem :label="t('resources.sandboxes.templates.networkPolicy')">
              <NSelect v-model:value="templateForm.network_policy" :options="networkOptions" />
            </NFormItem>
            <NButton
              type="primary"
              block
              :loading="busy"
              :disabled="!templateForm.name.trim()"
              @click="submitTemplate"
            >
              {{ t('resources.sandboxes.action.addTemplate') }}
            </NButton>
          </NForm>

          <NEmpty v-if="!templates.length" :description="t('resources.sandboxes.templates.empty')" />
          <div v-else class="sandbox-template-list">
            <div v-for="tpl in templates" :key="tpl.id" class="sandbox-attachment-row">
              <div class="sandbox-attachment-info">
                <strong>{{ tpl.name }}</strong>
                <div v-if="tpl.description" class="sandbox-attachment-sub">{{ tpl.description }}</div>
                <div class="sandbox-attachment-sub">
                  {{ t('resources.sandboxes.templates.specSummary', { memory: tpl.memory_mb, pids: tpl.pids_limit, network: networkLabel(tpl.network_policy) }) }}
                </div>
                <div v-if="tpl.image_ref" class="sandbox-attachment-sub">{{ tpl.image_ref }}</div>
              </div>
              <NButton
                v-if="canManage"
                size="tiny"
                quaternary
                type="error"
                :disabled="busy"
                @click="deleteTemplate(tpl.id)"
              >
                {{ t('resources.sandboxes.action.deleteTemplate') }}
              </NButton>
            </div>
          </div>
        </div>
      </NDrawerContent>
    </NDrawer>
  </div>
</template>

<style scoped>
.d2-sandbox-pool {
  display: flex;
  flex-direction: column;
  gap: 16px;
}
.sandbox-toolbar {
  display: flex;
  flex-wrap: wrap;
  justify-content: space-between;
  align-items: center;
  gap: 12px;
}
.sandbox-hint {
  font-size: 13px;
  color: var(--d2-text-secondary, #64748b);
  max-width: 680px;
}
.sandbox-actions {
  display: flex;
  flex-wrap: wrap;
  align-items: center;
  gap: 10px;
}
.sandbox-filter-toggle {
  display: inline-flex;
  align-items: center;
  gap: 8px;
  font-size: 13px;
  color: var(--d2-text-secondary, #64748b);
}
.sandbox-grid {
  display: flex;
  flex-direction: column;
  gap: 12px;
}
.sandbox-card {
  border: 1px solid var(--d2-border-subtle, #e2e8f0);
  border-radius: 12px;
  padding: 16px;
  background: var(--d2-surface-card, #ffffff);
  display: flex;
  flex-direction: column;
  gap: 12px;
}
.sandbox-card-head {
  display: flex;
  flex-wrap: wrap;
  justify-content: space-between;
  align-items: flex-start;
  gap: 12px;
}
.sandbox-card-title-group {
  display: flex;
  flex-direction: column;
  gap: 6px;
}
.sandbox-card-title {
  font-size: 15px;
  font-weight: 600;
}
.sandbox-badges {
  display: flex;
  flex-wrap: wrap;
  align-items: center;
  gap: 6px;
}
.sandbox-card-ops {
  display: flex;
  align-items: center;
  gap: 8px;
}
.sandbox-meta-grid {
  display: grid;
  grid-template-columns: repeat(auto-fit, minmax(160px, 1fr));
  gap: 10px 16px;
  font-size: 13px;
}
.sandbox-meta-item {
  display: flex;
  flex-direction: column;
  gap: 2px;
}
.sandbox-meta-label {
  font-size: 12px;
  color: var(--d2-text-tertiary, #94a3b8);
}
.sandbox-detail,
.sandbox-templates {
  display: flex;
  flex-direction: column;
  gap: 16px;
}
.sandbox-detail-head {
  display: flex;
  flex-direction: column;
  gap: 8px;
}
.sandbox-section-title {
  margin: 4px 0 0;
  font-size: 14px;
  font-weight: 600;
}
.sandbox-attachment-list,
.sandbox-template-list {
  display: flex;
  flex-direction: column;
  gap: 10px;
}
.sandbox-attachment-row {
  border: 1px solid var(--d2-border-subtle, #e2e8f0);
  border-radius: 10px;
  padding: 12px;
  display: flex;
  justify-content: space-between;
  align-items: flex-start;
  gap: 12px;
}
.sandbox-attachment-info {
  display: flex;
  flex-direction: column;
  gap: 4px;
}
.sandbox-attachment-sub {
  font-size: 12px;
  color: var(--d2-text-secondary, #64748b);
  display: flex;
  flex-wrap: wrap;
  gap: 10px;
}
.sandbox-template-form {
  padding-bottom: 12px;
  border-bottom: 1px solid var(--d2-border-subtle, #e2e8f0);
}
.sandbox-form-row {
  display: grid;
  grid-template-columns: 1fr 1fr;
  gap: 12px;
}
</style>
