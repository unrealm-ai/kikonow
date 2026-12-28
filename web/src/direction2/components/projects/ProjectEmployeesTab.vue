<script setup lang="ts">
import { computed, inject, onUnmounted, ref, watch } from 'vue';
import { NAlert, NButton, NEmpty, NSelect, NSwitch, NTag, useMessage } from 'naive-ui';
import D2EmployeeAvatar from '../D2EmployeeAvatar.vue';
import { D2ApiError } from '../../api/client';
import { agentsApi, type Agent } from '../../api/agents';
import { projectsApi, type ProjectAgentSummary, type ProjectDetail } from '../../api/projects';
import { t } from '../../i18n';

const props = defineProps<{
  workspace: string;
  project: ProjectDetail;
}>();

const emit = defineEmits<{
  updated: [project: ProjectDetail];
  reload: [];
  openEmployee: [agentId: string];
}>();

const message = useMessage();

const rows = ref<ProjectAgentSummary[]>([]);
const baseline = ref('');
const allAgents = ref<Agent[]>([]);
const loadError = ref('');
const selectedAgentId = ref<string | null>(null);
const saving = ref(false);
const error = ref('');
const versionConflict = ref(false);

let saveGeneration = 0;
let listGeneration = 0;
let listController = new AbortController();

function serialize(list: ProjectAgentSummary[]) {
  return list.map(item => ({ agent_id: item.agent_id, enabled: item.enabled }));
}

function syncFromProject(project: ProjectDetail) {
  rows.value = project.agents.map(a => ({ ...a }));
  baseline.value = JSON.stringify(serialize(rows.value));
  error.value = '';
  versionConflict.value = false;
}

watch(
  () => [props.project.id, props.project.version, JSON.stringify(props.project.agents)],
  () => {
    syncFromProject(props.project);
  },
  { immediate: true },
);

async function loadWorkspaceAgents() {
  const g = ++listGeneration;
  listController.abort();
  listController = new AbortController();
  const signal = listController.signal;
  const ws = props.workspace;
  loadError.value = '';
  try {
    const collected: Agent[] = [];
    const seen = new Set<string>();
    for (let page = 1; page <= 50; page++) {
      const res = await agentsApi.list(ws, page, signal);
      if (g !== listGeneration || ws !== props.workspace || signal.aborted) return;
      for (const item of res.items) {
        if (!seen.has(item.id)) {
          seen.add(item.id);
          collected.push(item);
        }
      }
      if (!res.items.length || collected.length >= res.total) break;
    }
    allAgents.value = collected;
  } catch (e) {
    if (g === listGeneration && !signal.aborted) {
      loadError.value = e instanceof Error ? e.message : t('projects.employees.loadFailed');
    }
  }
}

watch(() => props.workspace, () => { void loadWorkspaceAgents(); }, { immediate: true });

const canManage = computed(() => props.project.can_manage);
const dirty = computed(() => JSON.stringify(serialize(rows.value)) !== baseline.value);

const addableAgentOptions = computed(() => {
  const bound = new Set(rows.value.map(r => r.agent_id));
  return allAgents.value
    .filter(agent => !agent.is_assistant && !bound.has(agent.id))
    .map(agent => ({
      value: agent.id,
      label: agent.role ? `${agent.name} · ${agent.role}` : agent.name,
    }));
});

function addSelectedEmployee() {
  if (!canManage.value || !selectedAgentId.value) return;
  const target = allAgents.value.find(a => a.id === selectedAgentId.value && !a.is_assistant);
  if (!target || rows.value.some(r => r.agent_id === target.id)) return;
  rows.value.push({
    agent_id: target.id,
    name: target.name,
    role: target.role,
    avatar: target.avatar,
    agent_enabled: target.enabled,
    enabled: true,
  });
  selectedAgentId.value = null;
}

function removeEmployee(agentId: string) {
  if (!canManage.value) return;
  rows.value = rows.value.filter(r => r.agent_id !== agentId);
}

async function save(): Promise<boolean> {
  if (!canManage.value || saving.value || !dirty.value) return false;
  const g = ++saveGeneration;
  const ws = props.workspace;
  const projectId = props.project.id;
  saving.value = true;
  error.value = '';
  versionConflict.value = false;
  try {
    const updated = await projectsApi.replaceAgents(ws, projectId, {
      version: props.project.version,
      agents: serialize(rows.value),
    });
    if (g !== saveGeneration || ws !== props.workspace || projectId !== props.project.id) return false;
    message.success(t('projects.employees.savedToast'));
    emit('updated', updated);
    return true;
  } catch (e) {
    if (g !== saveGeneration) return false;
    if (e instanceof D2ApiError && (e.status === 409 || e.code === 'project_version_conflict')) {
      versionConflict.value = true;
      error.value = t('projects.error.versionConflict');
    } else {
      error.value = e instanceof Error ? e.message : t('projects.error.saveFailed');
    }
    return false;
  } finally {
    if (g === saveGeneration) saving.value = false;
  }
}

const draftHandler = {
  hasUnsaved: () => dirty.value,
  save: () => save(),
  discard: () => syncFromProject(props.project),
  getLabel: () => t('projects.tabs.employees'),
};
const guard = inject<{ register: (h: typeof draftHandler) => void; unregister: (h: typeof draftHandler) => void } | undefined>(
  'd2DraftGuard',
  undefined,
);
guard?.register(draftHandler);
onUnmounted(() => {
  saveGeneration++;
  listGeneration++;
  listController.abort();
  guard?.unregister(draftHandler);
});
</script>

<template>
  <section class="proj-emp-stack">
    <div class="proj-section-intro">
      <h3>{{ t('projects.employees.title') }}</h3>
      <p>{{ t('projects.employees.subtitle') }}</p>
    </div>

    <NAlert type="info">{{ t('projects.employees.superAgentExcludedHint') }}</NAlert>
    <NAlert v-if="error" type="error" role="alert">
      <div class="proj-alert-row">
        <span>{{ error }}</span>
        <NButton v-if="versionConflict" size="tiny" secondary @click="emit('reload')">
          {{ t('projects.action.reload') }}
        </NButton>
      </div>
    </NAlert>
    <NAlert v-if="loadError" type="warning">{{ loadError }}</NAlert>

    <div v-if="canManage" class="proj-add-bar">
      <NSelect
        v-model:value="selectedAgentId"
        filterable
        clearable
        class="proj-add-select"
        :options="addableAgentOptions"
        :placeholder="t('projects.employees.addPlaceholder')"
        :disabled="saving || !addableAgentOptions.length"
      />
      <NButton size="small" type="primary" :disabled="!selectedAgentId || saving" @click="addSelectedEmployee">
        {{ t('projects.employees.addAction') }}
      </NButton>
    </div>

    <NEmpty v-if="!rows.length" :description="t('projects.employees.empty')" />

    <div v-else class="proj-emp-list">
      <article v-for="emp in rows" :key="emp.agent_id" class="proj-emp-row" :data-agent-id="emp.agent_id">
        <div class="proj-emp-identity">
          <D2EmployeeAvatar :name="emp.name" :preset="emp.avatar" :identity-key="emp.agent_id" size="sm" />
          <div class="proj-emp-meta">
            <div class="proj-emp-name-line">
              <strong>{{ emp.name }}</strong>
              <NTag v-if="!emp.agent_enabled" size="small" :bordered="false" type="warning">
                {{ t('projects.employees.agentDisabledBadge') }}
              </NTag>
            </div>
            <span v-if="emp.role" class="proj-emp-role">{{ emp.role }}</span>
          </div>
        </div>
        <div class="proj-emp-actions">
          <label class="proj-inline-toggle">
            <span>{{ t('projects.employees.enabledInProject') }}</span>
            <NSwitch v-model:value="emp.enabled" size="small" :disabled="!canManage || saving" />
          </label>
          <NButton size="tiny" secondary @click="emit('openEmployee', emp.agent_id)">
            {{ t('projects.action.openEmployee') }}
          </NButton>
          <NButton v-if="canManage" size="tiny" quaternary type="error" :disabled="saving" @click="removeEmployee(emp.agent_id)">
            {{ t('projects.action.remove') }}
          </NButton>
        </div>
      </article>
    </div>

    <div v-if="canManage" class="proj-emp-footer">
      <NButton v-if="dirty" size="small" :disabled="saving" @click="syncFromProject(project)">
        {{ t('projects.action.cancel') }}
      </NButton>
      <NButton
        size="small"
        type="primary"
        data-testid="save-project-employees"
        :loading="saving"
        :disabled="!dirty || saving"
        @click="save"
      >
        {{ t('projects.action.save') }}
      </NButton>
    </div>
  </section>
</template>

<style scoped>
.proj-emp-stack {
  display: flex;
  flex-direction: column;
  gap: 14px;
}
.proj-section-intro h3 {
  margin: 0 0 4px;
  font-size: 15px;
  font-weight: 600;
  color: var(--id-text-primary);
}
.proj-section-intro p {
  margin: 0;
  font-size: 13px;
  color: var(--id-text-secondary);
}
.proj-alert-row {
  display: flex;
  align-items: center;
  justify-content: space-between;
  gap: 10px;
  flex-wrap: wrap;
}
.proj-add-bar {
  display: flex;
  align-items: center;
  gap: 10px;
  flex-wrap: wrap;
}
.proj-add-select {
  flex: 1 1 280px;
}
.proj-emp-list {
  display: flex;
  flex-direction: column;
  gap: 10px;
}
.proj-emp-row {
  display: flex;
  align-items: center;
  justify-content: space-between;
  gap: 12px;
  flex-wrap: wrap;
  padding: 12px 14px;
  background: var(--id-bg-surface);
  border: 1px solid var(--id-border-subtle);
  border-radius: var(--id-radius-lg);
}
.proj-emp-identity {
  display: flex;
  align-items: center;
  gap: 10px;
  min-width: 0;
}
.proj-emp-meta {
  display: flex;
  flex-direction: column;
  gap: 2px;
  min-width: 0;
}
.proj-emp-name-line {
  display: flex;
  align-items: center;
  gap: 8px;
  flex-wrap: wrap;
}
.proj-emp-name-line strong {
  font-size: 14px;
  color: var(--id-text-primary);
}
.proj-emp-role {
  font-size: 12px;
  color: var(--id-text-secondary);
}
.proj-emp-actions {
  display: flex;
  align-items: center;
  gap: 10px;
  flex-wrap: wrap;
}
.proj-inline-toggle {
  display: inline-flex;
  align-items: center;
  gap: 6px;
  font-size: 12px;
  color: var(--id-text-secondary);
}
.proj-emp-footer {
  display: flex;
  justify-content: flex-end;
  gap: 8px;
}
</style>
