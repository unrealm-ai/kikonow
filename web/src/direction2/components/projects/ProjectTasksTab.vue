<script setup lang="ts">
import { computed, onUnmounted, ref, watch } from 'vue';
import {
  NAlert,
  NButton,
  NCheckbox,
  NDrawer,
  NDrawerContent,
  NEmpty,
  NForm,
  NFormItem,
  NInput,
  NModal,
  NSelect,
  NSkeleton,
  NTag,
  useMessage,
} from 'naive-ui';
import D2EmployeeAvatar from '../D2EmployeeAvatar.vue';
import TaskDetailPanel from '../TaskDetailPanel.vue';
import { taskApi, type TaskRecord } from '../../api/tasks';
import { projectsApi, type CreateProjectTaskInput, type ProjectDetail } from '../../api/projects';
import { taskCardState, taskDisplayTitle } from '../../utils/session-presentation';
import { formatDateTime, t } from '../../i18n';

const props = defineProps<{
  workspace: string;
  project: ProjectDetail;
  canTrace?: boolean;
}>();

const emit = defineEmits<{
  navigate: [view: string, param?: string, targetId?: string, extraType?: string];
  taskCreated: [];
}>();

const message = useMessage();

const tasks = ref<TaskRecord[]>([]);
const loading = ref(false);
const error = ref('');
const cursor = ref('');
const nextCursor = ref<string | null>(null);
const previousCursors = ref<string[]>([]);
const selectedTaskId = ref('');
const drawerFullscreen = ref(false);

const createModalOpen = ref(false);
const title = ref('');
const goal = ref('');
const agentId = ref<string | null>(null);
const needsAcceptance = ref(false);
const creating = ref(false);
const createError = ref('');
let pendingTaskRequest: { key: string; signature: string } | null = null;

let generation = 0;
let controller = new AbortController();

const activeProjectEmployees = computed(() =>
  props.project.agents
    .filter(a => a.enabled && a.agent_enabled)
    .map(a => ({
      value: a.agent_id,
      label: a.role ? `${a.name} · ${a.role}` : a.name,
    })),
);

const canCreateTask = computed(() => props.project.status === 'active' && activeProjectEmployees.value.length > 0);
const canSubmitCreate = computed(
  () => canCreateTask.value && !creating.value && !!title.value.trim() && !!goal.value.trim() && !!agentId.value,
);

async function loadTasks() {
  const g = ++generation;
  controller.abort();
  controller = new AbortController();
  const signal = controller.signal;
  const ws = props.workspace;
  const projectId = props.project.id;
  loading.value = true;
  error.value = '';
  try {
    const page = await taskApi.list(ws, { project_id: projectId, cards_only: 'true' }, cursor.value, signal);
    if (g !== generation || ws !== props.workspace || projectId !== props.project.id || signal.aborted) return;
    if (page.next_cursor && page.next_cursor === cursor.value) {
      throw new Error(t('tasks.shared.duplicateTaskCursor'));
    }
    tasks.value = page.items;
    nextCursor.value = page.next_cursor;
  } catch (e) {
    if (g === generation && !signal.aborted) {
      error.value = e instanceof Error ? e.message : t('projects.tasks.loadFailed');
    }
  } finally {
    if (g === generation) loading.value = false;
  }
}

function resetAndLoad() {
  cursor.value = '';
  nextCursor.value = null;
  previousCursors.value = [];
  selectedTaskId.value = '';
  drawerFullscreen.value = false;
  void loadTasks();
}

watch(() => [props.workspace, props.project.id], resetAndLoad, { immediate: true });

function paginate(forward: boolean) {
  if (loading.value) return;
  if (forward && nextCursor.value) {
    previousCursors.value.push(cursor.value);
    cursor.value = nextCursor.value;
    void loadTasks();
  } else if (!forward && previousCursors.value.length) {
    cursor.value = previousCursors.value.pop() || '';
    void loadTasks();
  }
}

function openCreateModal() {
  title.value = '';
  goal.value = '';
  agentId.value = activeProjectEmployees.value.length === 1 ? activeProjectEmployees.value[0]!.value : null;
  needsAcceptance.value = false;
  createError.value = '';
  pendingTaskRequest = null;
  createModalOpen.value = true;
}

async function submitCreateTask() {
  if (!canSubmitCreate.value || !agentId.value) return;
  const body: CreateProjectTaskInput = {
    title: title.value.trim(),
    goal: goal.value.trim(),
    agent_id: agentId.value,
    needs_acceptance: needsAcceptance.value,
  };
  const signature = JSON.stringify(body);
  if (!pendingTaskRequest || pendingTaskRequest.signature !== signature) {
    pendingTaskRequest = { key: crypto.randomUUID(), signature };
  }
  const ws = props.workspace;
  const projectId = props.project.id;
  creating.value = true;
  createError.value = '';
  try {
    const created = await projectsApi.createTask(ws, projectId, body, pendingTaskRequest.key);
    if (ws !== props.workspace || projectId !== props.project.id) return;
    pendingTaskRequest = null;
    createModalOpen.value = false;
    message.success(t('projects.tasks.createSuccess'));
    emit('taskCreated');
    cursor.value = '';
    previousCursors.value = [];
    await loadTasks();
    if (created.task_id) selectedTaskId.value = created.task_id;
  } catch (e) {
    createError.value = e instanceof Error ? e.message : t('projects.tasks.createFailed');
  } finally {
    creating.value = false;
  }
}

onUnmounted(() => {
  generation++;
  controller.abort();
});
</script>

<template>
  <section class="proj-tasks-stack">
    <div class="proj-tasks-head">
      <div>
        <h3>{{ t('projects.tasks.title') }}</h3>
        <p>{{ t('projects.tasks.subtitle') }}</p>
      </div>
      <div class="proj-tasks-actions">
        <NButton size="small" secondary @click="loadTasks">{{ t('projects.action.refresh') }}</NButton>
        <NButton size="small" secondary @click="emit('navigate', 'tasks', 'tasks')">
          {{ t('projects.action.viewAllTasks') }}
        </NButton>
        <NButton
          size="small"
          type="primary"
          data-testid="new-project-task-btn"
          :disabled="!canCreateTask"
          @click="openCreateModal"
        >
          {{ t('projects.action.newTask') }}
        </NButton>
      </div>
    </div>

    <NAlert v-if="project.status === 'archived'" type="warning">
      {{ t('projects.tasks.archivedCreateDisabled') }}
    </NAlert>
    <NAlert v-else-if="!activeProjectEmployees.length" type="info">
      {{ t('projects.tasks.noActiveEmployees') }}
    </NAlert>
    <NAlert v-if="error" type="error" role="alert">{{ error }}</NAlert>

    <NSkeleton v-if="loading && !tasks.length" text :repeat="4" />
    <NEmpty v-else-if="!tasks.length" :description="t('projects.tasks.empty')" />

    <div v-else class="proj-task-list">
      <article
        v-for="task in tasks"
        :key="task.task_id"
        class="proj-task-row"
        :data-task-id="task.task_id"
        @click="selectedTaskId = task.task_id"
      >
        <div class="proj-task-main">
          <div class="proj-task-title-row">
            <button type="button" class="proj-task-link" @click.stop="selectedTaskId = task.task_id">
              {{ taskDisplayTitle(task) }}
            </button>
            <NTag size="small" round :bordered="false" type="info">{{ taskCardState(task).label }}</NTag>
          </div>
          <p v-if="task.reported_progress?.summary" class="proj-task-summary">
            {{ task.reported_progress.summary }}
          </p>
        </div>
        <div class="proj-task-meta">
          <span class="proj-task-agent">
            <D2EmployeeAvatar :name="task.agent.name" :preset="task.agent.avatar" :identity-key="task.agent.id" size="xs" />
            <span>{{ task.agent.name }}</span>
          </span>
          <time class="proj-task-time">{{ formatDateTime(task.created_at) }}</time>
        </div>
      </article>
    </div>

    <div v-if="previousCursors.length || nextCursor" class="proj-tasks-pager">
      <NButton size="small" :disabled="loading || !previousCursors.length" @click="paginate(false)">
        {{ t('projects.tasks.prevPage') }}
      </NButton>
      <NButton size="small" :disabled="loading || !nextCursor" @click="paginate(true)">
        {{ t('projects.tasks.nextPage') }}
      </NButton>
    </div>

    <NModal
      v-model:show="createModalOpen"
      preset="card"
      :title="t('projects.tasks.createModalTitle')"
      style="width: min(520px, 94vw);"
    >
      <NAlert v-if="createError" type="error" style="margin-bottom: 12px;">{{ createError }}</NAlert>
      <NForm label-placement="top" :disabled="creating">
        <NFormItem :label="t('projects.tasks.fieldTitle')">
          <NInput v-model:value="title" :maxlength="200" :placeholder="t('projects.tasks.fieldTitlePlaceholder')" />
        </NFormItem>
        <NFormItem :label="t('projects.tasks.fieldAgent')">
          <NSelect
            v-model:value="agentId"
            :options="activeProjectEmployees"
            :placeholder="t('projects.tasks.fieldAgentPlaceholder')"
          />
        </NFormItem>
        <NFormItem :label="t('projects.tasks.fieldGoal')">
          <NInput
            v-model:value="goal"
            type="textarea"
            :rows="4"
            :maxlength="4000"
            :placeholder="t('projects.tasks.fieldGoalPlaceholder')"
          />
        </NFormItem>
        <NCheckbox v-model:checked="needsAcceptance">
          {{ t('projects.tasks.fieldNeedsAcceptance') }}
        </NCheckbox>
      </NForm>
      <template #footer>
        <div class="proj-modal-footer">
          <NButton size="small" :disabled="creating" @click="createModalOpen = false">
            {{ t('projects.action.cancel') }}
          </NButton>
          <NButton
            size="small"
            type="primary"
            data-testid="submit-project-task-btn"
            :loading="creating"
            :disabled="!canSubmitCreate"
            @click="submitCreateTask"
          >
            {{ t('projects.tasks.createSubmit') }}
          </NButton>
        </div>
      </template>
    </NModal>

    <NDrawer
      :show="!!selectedTaskId"
      :width="drawerFullscreen ? '100vw' : 'min(760px, 100vw)'"
      @update:show="v => { if (!v) { selectedTaskId = ''; drawerFullscreen = false; } }"
    >
      <NDrawerContent :native-scrollbar="false" body-content-style="padding: 0; height: 100%;">
        <TaskDetailPanel
          v-if="selectedTaskId"
          :key="workspace + ':' + selectedTaskId"
          v-model:fullscreen="drawerFullscreen"
          :workspace-id="workspace"
          :task-id="selectedTaskId"
          :can-trace="canTrace"
          task-center
          presentation="drawer"
          @close="selectedTaskId = ''; drawerFullscreen = false"
          @task-changed="loadTasks"
          @open-source-conversation="(agent, conv) => emit('navigate', 'chat', conv, agent, 'employee')"
        />
      </NDrawerContent>
    </NDrawer>
  </section>
</template>

<style scoped>
.proj-tasks-stack {
  display: flex;
  flex-direction: column;
  gap: 14px;
}
.proj-tasks-head {
  display: flex;
  align-items: flex-start;
  justify-content: space-between;
  gap: 12px;
  flex-wrap: wrap;
}
.proj-tasks-head h3 {
  margin: 0 0 4px;
  font-size: 15px;
  font-weight: 600;
  color: var(--id-text-primary);
}
.proj-tasks-head p {
  margin: 0;
  font-size: 13px;
  color: var(--id-text-secondary);
}
.proj-tasks-actions {
  display: flex;
  align-items: center;
  gap: 8px;
  flex-wrap: wrap;
}
.proj-task-list {
  display: flex;
  flex-direction: column;
  gap: 10px;
}
.proj-task-row {
  display: flex;
  align-items: center;
  justify-content: space-between;
  gap: 12px;
  flex-wrap: wrap;
  padding: 14px 16px;
  background: var(--id-bg-surface);
  border: 1px solid var(--id-border-subtle);
  border-radius: var(--id-radius-lg);
  cursor: pointer;
  transition: border-color var(--id-transition-fast), background-color var(--id-transition-fast);
}
.proj-task-row:hover {
  border-color: var(--id-border-strong);
  background: var(--id-bg-muted);
}
.proj-task-main {
  display: flex;
  flex-direction: column;
  gap: 4px;
  min-width: 0;
  flex: 1 1 260px;
}
.proj-task-title-row {
  display: flex;
  align-items: center;
  gap: 8px;
  flex-wrap: wrap;
}
.proj-task-link {
  border: 0;
  background: none;
  padding: 0;
  font: inherit;
  font-size: 14px;
  font-weight: 600;
  color: var(--id-text-primary);
  text-align: start;
  cursor: pointer;
}
.proj-task-link:hover {
  color: var(--id-accent-primary);
}
.proj-task-summary {
  margin: 0;
  font-size: 12px;
  color: var(--id-text-secondary);
}
.proj-task-meta {
  display: flex;
  align-items: center;
  gap: 12px;
  flex-wrap: wrap;
}
.proj-task-agent {
  display: inline-flex;
  align-items: center;
  gap: 6px;
  font-size: 12px;
  color: var(--id-text-secondary);
}
.proj-task-time {
  font-size: 12px;
  color: var(--id-text-muted);
}
.proj-tasks-pager,
.proj-modal-footer {
  display: flex;
  justify-content: flex-end;
  gap: 8px;
}
</style>
