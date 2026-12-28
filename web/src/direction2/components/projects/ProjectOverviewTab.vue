<script setup lang="ts">
import { computed, inject, onUnmounted, ref, watch } from 'vue';
import { NAlert, NButton, NForm, NFormItem, NInput, NTag, useDialog, useMessage } from 'naive-ui';
import { D2ApiError } from '../../api/client';
import { projectsApi, type ProjectDetail } from '../../api/projects';
import { formatDateTime, t } from '../../i18n';

const props = defineProps<{
  workspace: string;
  project: ProjectDetail;
}>();

const emit = defineEmits<{
  updated: [project: ProjectDetail];
  reload: [];
  chatWithProject: [project: ProjectDetail];
  openTab: [tab: 'permissions' | 'plugins' | 'employees' | 'tasks'];
}>();

const message = useMessage();
const dialog = useDialog();

const name = ref('');
const description = ref('');
const saving = ref(false);
const error = ref('');
const versionConflict = ref(false);
let generation = 0;

function syncFromProject(project: ProjectDetail) {
  name.value = project.name;
  description.value = project.description || '';
  error.value = '';
  versionConflict.value = false;
}

watch(
  () => [props.project.id, props.project.version, props.project.name, props.project.description, props.project.status],
  () => {
    syncFromProject(props.project);
  },
  { immediate: true },
);

const canManage = computed(() => props.project.can_manage);
const dirty = computed(
  () => name.value.trim() !== props.project.name || description.value !== (props.project.description || ''),
);
const canSave = computed(
  () =>
    canManage.value &&
    !saving.value &&
    dirty.value &&
    name.value.trim().length > 0 &&
    name.value.trim().length <= 120 &&
    description.value.length <= 2000,
);

const effectiveToolsCount = computed(() =>
  props.project.plugins.reduce((sum, p) => sum + (p.effective_tools?.length ?? 0), 0),
);

const toolModeLabel = computed(() => t(`projects.permissions.toolMode.${props.project.permissions.tool_policy.mode}`));
const memberModeLabel = computed(() =>
  t(`projects.permissions.memberMode.${props.project.permissions.member_access.mode}`),
);

async function saveBasics(): Promise<boolean> {
  if (!canSave.value) return false;
  const g = ++generation;
  const ws = props.workspace;
  const projectId = props.project.id;
  saving.value = true;
  error.value = '';
  versionConflict.value = false;
  try {
    const updated = await projectsApi.update(ws, projectId, {
      version: props.project.version,
      name: name.value.trim(),
      description: description.value,
    });
    if (g !== generation || ws !== props.workspace || projectId !== props.project.id) return false;
    message.success(t('projects.draft.savedToast'));
    emit('updated', updated);
    return true;
  } catch (e) {
    if (g !== generation) return false;
    if (e instanceof D2ApiError && (e.status === 409 || e.code === 'project_version_conflict')) {
      versionConflict.value = true;
      error.value = t('projects.error.versionConflict');
    } else {
      error.value = e instanceof Error ? e.message : t('projects.error.saveFailed');
    }
    return false;
  } finally {
    if (g === generation) saving.value = false;
  }
}

function toggleArchiveStatus() {
  if (!canManage.value || saving.value) return;
  const nextStatus = props.project.status === 'active' ? 'archived' : 'active';
  const archiving = nextStatus === 'archived';
  const ws = props.workspace;
  const projectId = props.project.id;
  const version = props.project.version;
  dialog.warning({
    title: archiving ? t('projects.overview.archiveConfirmTitle') : t('projects.overview.restoreConfirmTitle'),
    content: archiving ? t('projects.overview.archiveConfirmBody') : t('projects.overview.restoreConfirmBody'),
    positiveText: archiving ? t('projects.action.archive') : t('projects.action.restore'),
    negativeText: t('projects.action.cancel'),
    onPositiveClick: async () => {
      const g = ++generation;
      saving.value = true;
      error.value = '';
      versionConflict.value = false;
      try {
        const updated = await projectsApi.update(ws, projectId, { version, status: nextStatus });
        if (g !== generation || ws !== props.workspace || projectId !== props.project.id) return;
        message.success(t('projects.draft.savedToast'));
        emit('updated', updated);
      } catch (e) {
        if (g !== generation) return;
        if (e instanceof D2ApiError && (e.status === 409 || e.code === 'project_version_conflict')) {
          versionConflict.value = true;
          error.value = t('projects.error.versionConflict');
        } else {
          error.value = e instanceof Error ? e.message : t('projects.error.saveFailed');
        }
      } finally {
        if (g === generation) saving.value = false;
      }
    },
  });
}

const draftHandler = {
  hasUnsaved: () => dirty.value,
  save: () => saveBasics(),
  discard: () => syncFromProject(props.project),
  getLabel: () => t('projects.tabs.overview'),
};
const guard = inject<{ register: (h: typeof draftHandler) => void; unregister: (h: typeof draftHandler) => void } | undefined>(
  'd2DraftGuard',
  undefined,
);
guard?.register(draftHandler);
onUnmounted(() => {
  generation++;
  guard?.unregister(draftHandler);
});
</script>

<template>
  <section class="proj-tab-stack">
    <NAlert v-if="project.status === 'archived'" type="warning" data-testid="project-archived-alert">
      {{ t('projects.overview.archivedNotice') }}
    </NAlert>
    <NAlert v-if="error" type="error" role="alert">
      <div class="proj-alert-row">
        <span>{{ error }}</span>
        <NButton v-if="versionConflict" size="tiny" secondary @click="emit('reload')">
          {{ t('projects.action.reload') }}
        </NButton>
      </div>
    </NAlert>

    <div class="proj-kpi-grid">
      <button type="button" class="proj-kpi-card" @click="emit('openTab', 'employees')">
        <span class="proj-kpi-label">{{ t('projects.overview.kpiEmployees') }}</span>
        <strong class="proj-kpi-value">{{ project.agents.length }}</strong>
      </button>
      <button type="button" class="proj-kpi-card" @click="emit('openTab', 'plugins')">
        <span class="proj-kpi-label">{{ t('projects.overview.kpiPlugins') }}</span>
        <strong class="proj-kpi-value">{{ project.plugins.length }}</strong>
      </button>
      <button type="button" class="proj-kpi-card" @click="emit('openTab', 'plugins')">
        <span class="proj-kpi-label">{{ t('projects.overview.kpiEffectiveTools') }}</span>
        <strong class="proj-kpi-value">{{ effectiveToolsCount }}</strong>
      </button>
      <button type="button" class="proj-kpi-card" @click="emit('openTab', 'tasks')">
        <span class="proj-kpi-label">{{ t('projects.overview.kpiTasks') }}</span>
        <strong class="proj-kpi-value">{{ project.task_count }}</strong>
      </button>
    </div>

    <div class="proj-surface-card">
      <div class="proj-card-head">
        <h3>{{ t('projects.overview.policySummary') }}</h3>
        <div class="proj-head-actions">
          <NButton
            v-if="project.status === 'active'"
            size="small"
            secondary
            type="primary"
            @click="emit('chatWithProject', project)"
          >
            {{ t('projects.action.chatWithAssistant') }}
          </NButton>
        </div>
      </div>
      <div class="proj-policy-pills">
        <NTag size="small" round :bordered="false">{{ memberModeLabel }}</NTag>
        <NTag size="small" round :bordered="false" type="info">{{ toolModeLabel }}</NTag>
        <NTag
          v-if="project.permissions.enforce_authorization_whitelist"
          size="small"
          round
          :bordered="false"
          type="warning"
        >
          {{ t('projects.permissions.enforceAuthWhitelist') }}
        </NTag>
        <NTag
          v-if="project.permissions.execution_policy.require_human_confirmation_for_writes"
          size="small"
          round
          :bordered="false"
          type="warning"
        >
          {{ t('projects.permissions.requireHumanConfirmationForWrites') }}
        </NTag>
      </div>
    </div>

    <div class="proj-surface-card">
      <div class="proj-card-head">
        <h3>{{ t('projects.overview.basicTitle') }}</h3>
        <span class="proj-meta-caption">
          {{ t('projects.badge.version', { version: project.version }) }} · {{ formatDateTime(project.updated_at) }}
        </span>
      </div>

      <NForm label-placement="top" :disabled="!canManage || saving">
        <NFormItem :label="t('projects.overview.nameLabel')">
          <NInput v-model:value="name" :maxlength="120" :placeholder="t('projects.create.namePlaceholder')" />
        </NFormItem>
        <NFormItem :label="t('projects.overview.descLabel')">
          <NInput
            v-model:value="description"
            type="textarea"
            :rows="3"
            :maxlength="2000"
            :placeholder="t('projects.create.descPlaceholder')"
          />
        </NFormItem>
      </NForm>

      <div v-if="canManage" class="proj-form-footer">
        <div class="proj-footer-left">
          <NButton size="small" secondary :type="project.status === 'active' ? 'warning' : 'success'" :disabled="saving" @click="toggleArchiveStatus">
            {{ project.status === 'active' ? t('projects.action.archive') : t('projects.action.restore') }}
          </NButton>
        </div>
        <div class="proj-footer-right">
          <NButton v-if="dirty" size="small" :disabled="saving" @click="syncFromProject(project)">
            {{ t('projects.action.cancel') }}
          </NButton>
          <NButton size="small" type="primary" :loading="saving" :disabled="!canSave" @click="saveBasics">
            {{ t('projects.action.save') }}
          </NButton>
        </div>
      </div>
    </div>
  </section>
</template>

<style scoped>
.proj-tab-stack {
  display: flex;
  flex-direction: column;
  gap: 16px;
}
.proj-alert-row {
  display: flex;
  align-items: center;
  justify-content: space-between;
  gap: 10px;
  flex-wrap: wrap;
}
.proj-kpi-grid {
  display: grid;
  grid-template-columns: repeat(auto-fit, minmax(150px, 1fr));
  gap: 12px;
}
.proj-kpi-card {
  display: flex;
  flex-direction: column;
  align-items: flex-start;
  gap: 6px;
  padding: 14px 16px;
  background: var(--id-bg-surface);
  border: 1px solid var(--id-border-subtle);
  border-radius: var(--id-radius-lg);
  cursor: pointer;
  text-align: start;
  transition: border-color var(--id-transition-fast), background-color var(--id-transition-fast);
}
.proj-kpi-card:hover {
  border-color: var(--id-border-strong);
  background: var(--id-bg-muted);
}
.proj-kpi-label {
  font-size: 12px;
  color: var(--id-text-muted);
}
.proj-kpi-value {
  font-size: 22px;
  font-weight: 600;
  color: var(--id-text-primary);
  font-variant-numeric: tabular-nums;
}
.proj-surface-card {
  display: flex;
  flex-direction: column;
  gap: 12px;
  padding: 18px;
  background: var(--id-bg-surface);
  border: 1px solid var(--id-border-subtle);
  border-radius: var(--id-radius-lg);
}
.proj-card-head {
  display: flex;
  align-items: center;
  justify-content: space-between;
  gap: 12px;
  flex-wrap: wrap;
}
.proj-card-head h3 {
  margin: 0;
  font-size: 15px;
  font-weight: 600;
  color: var(--id-text-primary);
}
.proj-meta-caption {
  font-size: 12px;
  color: var(--id-text-muted);
}
.proj-policy-pills {
  display: flex;
  flex-wrap: wrap;
  gap: 8px;
}
.proj-form-footer {
  display: flex;
  align-items: center;
  justify-content: space-between;
  gap: 12px;
  flex-wrap: wrap;
  padding-top: 8px;
  border-top: 1px solid var(--id-border-subtle);
}
.proj-footer-left,
.proj-footer-right {
  display: flex;
  align-items: center;
  gap: 8px;
}
</style>
