<script setup lang="ts">
import { computed, inject, onUnmounted, provide, reactive, ref, watch } from 'vue';
import {
  NAlert,
  NButton,
  NEmpty,
  NForm,
  NFormItem,
  NInput,
  NModal,
  NSkeleton,
  NTabPane,
  NTabs,
  NTag,
  useDialog,
  useMessage,
} from 'naive-ui';
import D2PageHeader from '../components/D2PageHeader.vue';
import ProjectOverviewTab from '../components/projects/ProjectOverviewTab.vue';
import ProjectPermissionsTab from '../components/projects/ProjectPermissionsTab.vue';
import ProjectPluginsTab from '../components/projects/ProjectPluginsTab.vue';
import ProjectEmployeesTab from '../components/projects/ProjectEmployeesTab.vue';
import ProjectTasksTab from '../components/projects/ProjectTasksTab.vue';
import { D2ApiError } from '../api/client';
import {
  projectsApi,
  type ProjectDetail,
  type ProjectStatusFilter,
  type ProjectSummary,
} from '../api/projects';
import { listSeparator, t } from '../i18n';

type ProjectTabKey = 'overview' | 'permissions' | 'plugins' | 'employees' | 'tasks';
const VALID_TABS = new Set<ProjectTabKey>(['overview', 'permissions', 'plugins', 'employees', 'tasks']);

function normalizeTab(tab?: string): ProjectTabKey {
  return tab && VALID_TABS.has(tab as ProjectTabKey) ? (tab as ProjectTabKey) : 'overview';
}

const props = defineProps<{
  workspace: string;
  selectedProjectId?: string | undefined;
  initialTab?: string | undefined;
  canManageWorkspace?: boolean;
  canTrace?: boolean;
  assistantAgentId?: string | undefined;
}>();

const emit = defineEmits<{
  navigate: [view: string, param?: string, targetId?: string, extraType?: string];
  selectProject: [projectId: string, tab: ProjectTabKey];
  chatWithProject: [project: ProjectDetail];
}>();

const message = useMessage();
const dialog = useDialog();

type ChildDraft = {
  hasUnsaved: () => boolean;
  save: () => Promise<boolean>;
  discard: () => void;
  getLabel?: () => string;
};
const childDrafts = reactive(new Set<ChildDraft>());
const hasChildDrafts = () => [...childDrafts].some(child => child.hasUnsaved());
function discardChildDrafts() {
  for (const child of childDrafts) child.discard();
}
provide('d2DraftGuard', {
  register: (child: ChildDraft) => childDrafts.add(child),
  unregister: (child: ChildDraft) => childDrafts.delete(child),
});

const parentGuard = inject<{ register: (h: ChildDraft) => void; unregister: (h: ChildDraft) => void } | undefined>('d2DraftGuard', undefined);
const shellDraftHandler: ChildDraft = {
  hasUnsaved: () => hasChildDrafts(),
  save: async () => {
    for (const child of childDrafts) {
      if (child.hasUnsaved() && !(await child.save())) return false;
    }
    return true;
  },
  discard: () => discardChildDrafts(),
  getLabel: () => {
    const labels = [...childDrafts]
      .filter(c => c.hasUnsaved())
      .map(c => c.getLabel?.() || t('projects.draft.unsavedLabel'));
    return labels.length ? labels.join(listSeparator()) : t('projects.draft.unsavedLabel');
  },
};
parentGuard?.register(shellDraftHandler);

const projects = ref<ProjectSummary[]>([]);
const listLoading = ref(false);
const listError = ref('');
const statusFilter = ref<ProjectStatusFilter>('active');
const searchQuery = ref('');
const selectedId = ref(props.selectedProjectId || '');
const activeTab = ref<ProjectTabKey>(normalizeTab(props.initialTab));

const detail = ref<ProjectDetail | null>(null);
const detailLoading = ref(false);
const detailError = ref('');

const showCreateModal = ref(false);
const createName = ref('');
const createDesc = ref('');
const creating = ref(false);
const createError = ref('');

let listGeneration = 0;
let listController = new AbortController();
let detailGeneration = 0;
let detailController = new AbortController();
let searchTimer: ReturnType<typeof setTimeout> | undefined;

const statusFilters = computed<{ value: ProjectStatusFilter; label: string }[]>(() => [
  { value: 'active', label: t('projects.status.active') },
  { value: 'archived', label: t('projects.status.archived') },
  { value: 'all', label: t('projects.status.all') },
]);

const canCreate = computed(() => props.canManageWorkspace === true);

async function loadList(preserveSelection = true) {
  const g = ++listGeneration;
  listController.abort();
  listController = new AbortController();
  const signal = listController.signal;
  const ws = props.workspace;
  listLoading.value = true;
  listError.value = '';
  try {
    const res = await projectsApi.list(
      ws,
      {
        q: searchQuery.value.trim(),
        status: statusFilter.value,
        page: 1,
        page_size: 100,
      },
      signal,
    );
    if (g !== listGeneration || ws !== props.workspace || signal.aborted) return;
    projects.value = res.items;

    const preferred = props.selectedProjectId || (preserveSelection ? selectedId.value : '');
    if (preferred && res.items.some(p => p.id === preferred)) {
      if (selectedId.value !== preferred || !detail.value || detail.value.id !== preferred) {
        selectedId.value = preferred;
        void loadDetail(preferred);
      }
    } else if (preferred && props.selectedProjectId === preferred) {
      selectedId.value = preferred;
      void loadDetail(preferred);
    } else if (res.items.length > 0) {
      const firstId = res.items[0]!.id;
      selectedId.value = firstId;
      void loadDetail(firstId);
    } else {
      selectedId.value = '';
      detail.value = null;
      detailError.value = '';
    }
  } catch (e) {
    if (g === listGeneration && !signal.aborted) {
      listError.value = e instanceof Error ? e.message : t('projects.error.loadListFailed');
      if (e instanceof D2ApiError && [401, 403, 404].includes(e.status)) {
        projects.value = [];
        detail.value = null;
      }
    }
  } finally {
    if (g === listGeneration) listLoading.value = false;
  }
}

async function loadDetail(projectId: string) {
  if (!projectId) {
    detail.value = null;
    detailError.value = '';
    return;
  }
  const g = ++detailGeneration;
  detailController.abort();
  detailController = new AbortController();
  const signal = detailController.signal;
  const ws = props.workspace;
  detailLoading.value = true;
  detailError.value = '';
  try {
    const data = await projectsApi.get(ws, projectId, signal);
    if (g !== detailGeneration || ws !== props.workspace || signal.aborted) return;
    detail.value = data;
    syncSummaryFromDetail(data);
  } catch (e) {
    if (g === detailGeneration && !signal.aborted) {
      detail.value = null;
      detailError.value = e instanceof Error ? e.message : t('projects.error.loadDetailFailed');
    }
  } finally {
    if (g === detailGeneration) detailLoading.value = false;
  }
}

function syncSummaryFromDetail(updated: ProjectDetail) {
  const idx = projects.value.findIndex(item => item.id === updated.id);
  const summary: ProjectSummary = {
    id: updated.id,
    workspace_id: updated.workspace_id,
    name: updated.name,
    description: updated.description,
    status: updated.status,
    version: updated.version,
    can_manage: updated.can_manage,
    agent_count: updated.agents.length,
    plugin_count: updated.plugins.length,
    task_count: updated.task_count,
    permissions: updated.permissions,
    ...(updated.created_by ? { created_by: updated.created_by } : {}),
    created_at: updated.created_at,
    updated_at: updated.updated_at,
  };
  if (idx >= 0) {
    projects.value.splice(idx, 1, summary);
  }
}

function confirmDiscardIfDirty(proceed: () => void) {
  if (!hasChildDrafts()) {
    proceed();
    return;
  }
  dialog.warning({
    title: t('shell.unsaved.title'),
    content: t('shell.unsaved.bodyDefault'),
    positiveText: t('shell.unsaved.discard'),
    negativeText: t('common.confirm.stay'),
    onPositiveClick: () => {
      discardChildDrafts();
      proceed();
    },
  });
}

function selectProject(projectId: string) {
  if (projectId === selectedId.value && detail.value?.id === projectId) return;
  confirmDiscardIfDirty(() => {
    selectedId.value = projectId;
    emit('selectProject', projectId, activeTab.value);
    void loadDetail(projectId);
  });
}

function beforeTabLeave() {
  if (!hasChildDrafts()) return true;
  return new Promise<boolean>(resolve => {
    dialog.warning({
      title: t('shell.unsaved.title'),
      content: t('shell.unsaved.bodyDefault'),
      positiveText: t('shell.unsaved.discard'),
      negativeText: t('common.confirm.stay'),
      onPositiveClick: () => {
        discardChildDrafts();
        resolve(true);
      },
      onNegativeClick: () => resolve(false),
      onClose: () => resolve(false),
    });
  });
}

function handleTabUpdate(tab: string) {
  const next = normalizeTab(tab);
  activeTab.value = next;
  if (selectedId.value) {
    emit('selectProject', selectedId.value, next);
  }
}

function handleProjectUpdated(updated: ProjectDetail) {
  detail.value = updated;
  syncSummaryFromDetail(updated);
}

function openCreateModal() {
  createName.value = '';
  createDesc.value = '';
  createError.value = '';
  showCreateModal.value = true;
}

async function submitCreateProject() {
  if (!canCreate.value || creating.value || !createName.value.trim()) return;
  const ws = props.workspace;
  creating.value = true;
  createError.value = '';
  try {
    const created = await projectsApi.create(ws, {
      name: createName.value.trim(),
      description: createDesc.value.trim(),
    });
    if (ws !== props.workspace) return;
    showCreateModal.value = false;
    message.success(t('projects.create.success'));
    if (statusFilter.value === 'archived') {
      statusFilter.value = 'active';
    }
    selectedId.value = created.id;
    detail.value = created;
    activeTab.value = 'overview';
    emit('selectProject', created.id, 'overview');
    await loadList(true);
  } catch (e) {
    createError.value = e instanceof Error ? e.message : t('projects.error.createFailed');
  } finally {
    creating.value = false;
  }
}

watch(
  () => props.workspace,
  () => {
    listGeneration++;
    detailGeneration++;
    listController.abort();
    detailController.abort();
    projects.value = [];
    detail.value = null;
    selectedId.value = props.selectedProjectId || '';
    activeTab.value = normalizeTab(props.initialTab);
    void loadList(false);
  },
  { immediate: true },
);

watch(
  () => props.selectedProjectId,
  nextId => {
    if (nextId && nextId !== selectedId.value) {
      selectedId.value = nextId;
      void loadDetail(nextId);
    }
  },
);

watch(
  () => props.initialTab,
  tab => {
    activeTab.value = normalizeTab(tab);
  },
);

watch(statusFilter, () => {
  void loadList(true);
});

watch(searchQuery, () => {
  if (searchTimer) clearTimeout(searchTimer);
  searchTimer = setTimeout(() => {
    void loadList(true);
  }, 250);
});

onUnmounted(() => {
  listGeneration++;
  detailGeneration++;
  listController.abort();
  detailController.abort();
  if (searchTimer) clearTimeout(searchTimer);
  parentGuard?.unregister(shellDraftHandler);
});
</script>

<template>
  <div class="d2-projects-view">
    <D2PageHeader :title="t('projects.page.title')">
      <template #actions>
        <NButton size="small" secondary @click="loadList(true)">{{ t('projects.action.refresh') }}</NButton>
        <NButton
          v-if="canCreate"
          size="small"
          type="primary"
          data-testid="create-project-btn"
          @click="openCreateModal"
        >
          {{ t('projects.action.create') }}
        </NButton>
      </template>
    </D2PageHeader>
    <p class="projects-subtitle">{{ t('projects.page.subtitle') }}</p>

    <div class="projects-layout">
      <aside class="projects-list-pane" :aria-label="t('projects.page.title')">
        <div class="projects-list-controls">
          <NInput
            v-model:value="searchQuery"
            size="small"
            clearable
            :maxlength="200"
            :placeholder="t('projects.search.placeholder')"
            :aria-label="t('projects.search.aria')"
          />
          <div class="projects-status-chips" role="group">
            <button
              v-for="item in statusFilters"
              :key="item.value"
              type="button"
              class="proj-filter-chip"
              :class="{ active: statusFilter === item.value }"
              :aria-pressed="statusFilter === item.value"
              @click="statusFilter = item.value"
            >
              {{ item.label }}
            </button>
          </div>
        </div>

        <NAlert v-if="listError" type="error" role="alert">{{ listError }}</NAlert>
        <NSkeleton v-if="listLoading && !projects.length" text :repeat="4" />

        <div v-else-if="!projects.length" class="projects-empty-box">
          <NEmpty :description="t('projects.empty.list')">
            <template #extra>
              <p class="empty-hint">{{ t('projects.empty.listHint') }}</p>
              <NButton v-if="canCreate" size="small" type="primary" @click="openCreateModal">
                {{ t('projects.action.create') }}
              </NButton>
            </template>
          </NEmpty>
        </div>

        <div v-else class="projects-card-list">
          <button
            v-for="proj in projects"
            :key="proj.id"
            type="button"
            class="project-list-card"
            :class="{ selected: selectedId === proj.id, archived: proj.status === 'archived' }"
            :data-project-id="proj.id"
            @click="selectProject(proj.id)"
          >
            <div class="plc-top">
              <strong class="plc-name">{{ proj.name }}</strong>
              <NTag
                size="tiny"
                round
                :bordered="false"
                :type="proj.status === 'active' ? 'success' : 'default'"
              >
                {{ proj.status === 'active' ? t('projects.status.active') : t('projects.status.archived') }}
              </NTag>
            </div>
            <p v-if="proj.description" class="plc-desc">{{ proj.description }}</p>
            <div class="plc-metrics">
              <span>{{ t('projects.badge.agentCount', { count: proj.agent_count }) }}</span>
              <span>{{ t('projects.badge.pluginCount', { count: proj.plugin_count }) }}</span>
              <span>{{ t('projects.badge.taskCount', { count: proj.task_count }) }}</span>
            </div>
          </button>
        </div>
      </aside>

      <section class="projects-detail-pane">
        <NAlert v-if="detailError" type="error" role="alert">
          <div class="proj-alert-row">
            <span>{{ detailError }}</span>
            <NButton v-if="selectedId" size="tiny" secondary @click="loadDetail(selectedId)">
              {{ t('projects.action.reload') }}
            </NButton>
          </div>
        </NAlert>
        <NSkeleton v-else-if="detailLoading && !detail" text :repeat="6" />
        <div v-else-if="!detail" class="projects-empty-detail">
          <NEmpty :description="t('projects.empty.selectTitle')">
            <template #extra>
              <p class="empty-hint">{{ t('projects.empty.selectHint') }}</p>
            </template>
          </NEmpty>
        </div>
        <template v-else>
          <header class="project-detail-header">
            <div class="pdh-title-group">
              <h2>{{ detail.name }}</h2>
              <NTag
                size="small"
                round
                :bordered="false"
                :type="detail.status === 'active' ? 'success' : 'default'"
              >
                {{ detail.status === 'active' ? t('projects.status.active') : t('projects.status.archived') }}
              </NTag>
              <NTag v-if="!detail.can_manage" size="small" round :bordered="false">
                {{ t('projects.badge.readOnly') }}
              </NTag>
            </div>
            <div class="pdh-actions">
              <NButton size="small" secondary @click="loadDetail(detail.id)">
                {{ t('projects.action.refresh') }}
              </NButton>
            </div>
          </header>

          <NTabs
            :value="activeTab"
            type="line"
            :on-before-leave="beforeTabLeave"
            @update:value="handleTabUpdate"
          >
            <NTabPane name="overview" :tab="t('projects.tabs.overview')">
              <ProjectOverviewTab
                :workspace="workspace"
                :project="detail"
                @updated="handleProjectUpdated"
                @reload="loadDetail(detail.id)"
                @chat-with-project="proj => emit('chatWithProject', proj)"
                @open-tab="tab => handleTabUpdate(tab)"
              />
            </NTabPane>
            <NTabPane name="permissions" :tab="t('projects.tabs.permissions')">
              <ProjectPermissionsTab
                :workspace="workspace"
                :project="detail"
                @updated="handleProjectUpdated"
                @reload="loadDetail(detail.id)"
              />
            </NTabPane>
            <NTabPane name="plugins" :tab="t('projects.tabs.plugins')">
              <ProjectPluginsTab
                :workspace="workspace"
                :project="detail"
                @updated="handleProjectUpdated"
                @reload="loadDetail(detail.id)"
                @open-shared-auth="emit('navigate', 'resources', 'mcp')"
              />
            </NTabPane>
            <NTabPane name="employees" :tab="t('projects.tabs.employees')">
              <ProjectEmployeesTab
                :workspace="workspace"
                :project="detail"
                @updated="handleProjectUpdated"
                @reload="loadDetail(detail.id)"
                @open-employee="agentId => emit('navigate', 'employees', 'overview', agentId)"
              />
            </NTabPane>
            <NTabPane name="tasks" :tab="t('projects.tabs.tasks')">
              <ProjectTasksTab
                :workspace="workspace"
                :project="detail"
                :can-trace="canTrace"
                @navigate="(...args) => emit('navigate', ...args)"
                @task-created="loadDetail(detail.id)"
              />
            </NTabPane>
          </NTabs>
        </template>
      </section>
    </div>

    <NModal
      v-model:show="showCreateModal"
      preset="card"
      :title="t('projects.create.title')"
      style="width: min(480px, 94vw);"
    >
      <NAlert v-if="createError" type="error" style="margin-bottom: 12px;">{{ createError }}</NAlert>
      <NForm label-placement="top" :disabled="creating">
        <NFormItem :label="t('projects.create.nameLabel')">
          <NInput
            v-model:value="createName"
            :maxlength="120"
            data-testid="create-project-name-input"
            :placeholder="t('projects.create.namePlaceholder')"
          />
        </NFormItem>
        <NFormItem :label="t('projects.create.descLabel')">
          <NInput
            v-model:value="createDesc"
            type="textarea"
            :rows="3"
            :maxlength="2000"
            :placeholder="t('projects.create.descPlaceholder')"
          />
        </NFormItem>
      </NForm>
      <template #footer>
        <div class="proj-modal-footer">
          <NButton size="small" :disabled="creating" @click="showCreateModal = false">
            {{ t('projects.action.cancel') }}
          </NButton>
          <NButton
            size="small"
            type="primary"
            data-testid="submit-create-project-btn"
            :loading="creating"
            :disabled="!createName.trim() || creating"
            @click="submitCreateProject"
          >
            {{ t('projects.create.submit') }}
          </NButton>
        </div>
      </template>
    </NModal>
  </div>
</template>

<style scoped>
.d2-projects-view {
  display: flex;
  flex-direction: column;
  gap: 14px;
}
.projects-subtitle {
  margin: -6px 0 0;
  font-size: 13px;
  color: var(--id-text-secondary);
}
.projects-layout {
  display: grid;
  grid-template-columns: minmax(260px, 320px) minmax(0, 1fr);
  gap: 18px;
  align-items: start;
}
.projects-list-pane {
  display: flex;
  flex-direction: column;
  gap: 12px;
  padding: 14px;
  background: var(--id-bg-surface);
  border: 1px solid var(--id-border-subtle);
  border-radius: var(--id-radius-lg);
}
.projects-list-controls {
  display: flex;
  flex-direction: column;
  gap: 8px;
}
.projects-status-chips {
  display: flex;
  flex-wrap: wrap;
  gap: 6px;
}
.proj-filter-chip {
  border: 1px solid var(--id-border-subtle);
  background: var(--id-bg-muted);
  color: var(--id-text-secondary);
  border-radius: 999px;
  padding: 3px 10px;
  font-size: 12px;
  cursor: pointer;
  transition: background-color var(--id-transition-fast), color var(--id-transition-fast), border-color var(--id-transition-fast);
}
.proj-filter-chip.active {
  background: var(--id-bg-surface);
  color: var(--id-text-primary);
  border-color: var(--id-border-strong);
  font-weight: 600;
}
.projects-card-list {
  display: flex;
  flex-direction: column;
  gap: 8px;
}
.project-list-card {
  display: flex;
  flex-direction: column;
  gap: 6px;
  width: 100%;
  padding: 12px;
  text-align: start;
  background: var(--id-bg-canvas);
  border: 1px solid var(--id-border-subtle);
  border-radius: var(--id-radius-md);
  cursor: pointer;
  transition: border-color var(--id-transition-fast), background-color var(--id-transition-fast);
}
.project-list-card:hover {
  border-color: var(--id-border-strong);
}
.project-list-card.selected {
  background: var(--id-bg-surface);
  border-color: var(--id-accent-primary);
}
.project-list-card.archived {
  opacity: 0.78;
}
.plc-top {
  display: flex;
  align-items: center;
  justify-content: space-between;
  gap: 8px;
}
.plc-name {
  font-size: 14px;
  font-weight: 600;
  color: var(--id-text-primary);
  overflow-wrap: anywhere;
}
.plc-desc {
  margin: 0;
  font-size: 12px;
  color: var(--id-text-secondary);
  line-height: 1.45;
  display: -webkit-box;
  -webkit-line-clamp: 2;
  -webkit-box-orient: vertical;
  overflow: hidden;
}
.plc-metrics {
  display: flex;
  flex-wrap: wrap;
  gap: 8px;
  font-size: 11px;
  color: var(--id-text-muted);
}
.projects-detail-pane {
  display: flex;
  flex-direction: column;
  gap: 14px;
  min-width: 0;
  padding: 18px 20px;
  background: var(--id-bg-surface);
  border: 1px solid var(--id-border-subtle);
  border-radius: var(--id-radius-lg);
}
.project-detail-header {
  display: flex;
  align-items: center;
  justify-content: space-between;
  gap: 12px;
  flex-wrap: wrap;
}
.pdh-title-group {
  display: flex;
  align-items: center;
  gap: 10px;
  flex-wrap: wrap;
}
.pdh-title-group h2 {
  margin: 0;
  font-size: 18px;
  font-weight: 600;
  color: var(--id-text-primary);
}
.projects-empty-box,
.projects-empty-detail {
  padding: 28px 12px;
}
.empty-hint {
  margin: 0 0 10px;
  font-size: 12px;
  color: var(--id-text-muted);
  text-align: center;
}
.proj-alert-row {
  display: flex;
  align-items: center;
  justify-content: space-between;
  gap: 10px;
  flex-wrap: wrap;
}
.proj-modal-footer {
  display: flex;
  justify-content: flex-end;
  gap: 8px;
}
@media (max-width: 900px) {
  .projects-layout {
    grid-template-columns: 1fr;
  }
}
</style>
