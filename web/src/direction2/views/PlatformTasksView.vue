<script setup lang="ts">
import { computed, onMounted, onUnmounted, ref, watch } from 'vue';
import {
  NButton,
  NDrawer,
  NDrawerContent,
  NInput,
  NSelect,
  NSkeleton,
} from 'naive-ui';
import { activeWorkspaceId, D2ApiError } from '../api/client';
import { useTaskEmployees } from '../composables/useTaskEmployees';
import { projectsApi, type ProjectSummary } from '../api/projects';
import { taskApi, type CardBusinessState, type TaskRecord, type TaskFilters } from '../api/tasks';
import TaskDetailPanel from '../components/TaskDetailPanel.vue';
import D2EmployeeAvatar from '../components/D2EmployeeAvatar.vue';
import { copyText } from '../utils/clipboard';
import { sessionStatus, taskCardState, taskDisplayTitle, taskOriginLabel } from '../utils/session-presentation';
import { formatDateTime, t } from '../i18n';
const props = defineProps<{
  canTrace?: boolean;
  selectedTaskId?: string | undefined;
  selectedEmployeeId?: string | undefined;
}>();
const emit = defineEmits<{
  navigate: [
    view: string,
    param?: string,
    targetId?: string,
    extraType?: string,
  ];
}>();
const counts = ref<Record<string, number>>({});
const { agents, agentError, loadAgents } = useTaskEmployees(activeWorkspaceId);
const projectOptions = ref<{ label: string; value: string }[]>([]);
let projectListController = new AbortController();
let projectListGen = 0;
async function loadProjects() {
  const g = ++projectListGen;
  projectListController.abort();
  projectListController = new AbortController();
  const ws = activeWorkspaceId.value;
  if (!ws) {
    projectOptions.value = [];
    return;
  }
  try {
    const res = await projectsApi.list(ws, { status: 'all', page: 1, page_size: 100 }, projectListController.signal);
    if (g !== projectListGen || ws !== activeWorkspaceId.value || projectListController.signal.aborted) return;
    projectOptions.value = res.items.map((p: ProjectSummary) => ({
      value: p.id,
      label: p.status === 'archived' ? `${p.name} (${t('tasks.shared.projectArchived')})` : p.name,
    }));
  } catch {
    if (g === projectListGen) projectOptions.value = [];
  }
}
const q = ref(''),
  employee = ref(props.selectedEmployeeId || ''),
  project = ref(''),
  state = ref(''),
  relation = ref(''),
  result = ref(''),
  lifecycle = ref('');
const view = ref<'list' | 'kanban'>('list');
const tasks = ref<TaskRecord[]>([]),
  loading = ref(false),
  error = ref('');
const selected = ref(props.selectedTaskId || ''),
  drawerFullscreen = ref(false),
  copiedTaskId = ref(''),
  cursor = ref(''),
  next = ref<string | null>(null),
  previous = ref<string[]>([]);
let copyTimer: ReturnType<typeof setTimeout> | undefined;
let generation = 0,
  controller = new AbortController(),
  timer: ReturnType<typeof setInterval> | undefined,
  debounce: ReturnType<typeof setTimeout> | undefined,
  busy = false;
const filters = computed<TaskFilters>(() => ({
  cards_only: 'true',
  q: q.value.trim(),
  agent_id: employee.value,
  project_id: project.value,
  business_state: state.value,
  relation: relation.value,
  latest_turn_status: result.value,
  lifecycle: lifecycle.value,
}));
const stateOptions = computed(() => [
  { label: t('tasks.list.filter.allStates'), value: '' },
  ...(['planned', 'working', 'confirmation', 'review', 'blocked', 'stopping', 'completed', 'canceled'] as const).map((s) => ({
    label: t(`tasks.business.${s}`),
    value: s,
  })),
]);
const resultOptions = computed(() => [
  { label: t('tasks.list.filter.allResults'), value: '' },
  ...['running', 'completed', 'failed', 'interrupted', 'canceled'].map((s) => ({
    label: sessionStatus(s),
    value: s,
  })),
]);
const businessStates: CardBusinessState[] = [
  'planned',
  'working',
  'confirmation',
  'review',
  'blocked',
  'stopping',
  'completed',
  'canceled',
];
function taskBoardState(task: TaskRecord): CardBusinessState {
  const business = task.card?.business_state;
  if (business && businessStates.includes(business)) return business;
  if (task.planning_state === 'planned') return 'planned';
  if (task.planning_state === 'canceled') return 'canceled';
  if (task.lifecycle === 'archived') return 'completed';
  const current = taskCardState(task).state;
  if (['blocked', 'waiting_confirmation', 'waiting_for_action', 'failed'].includes(current)) return 'blocked';
  if (current === 'confirmation') return 'confirmation';
  if (current === 'review') return 'review';
  if (current === 'stopping') return 'stopping';
  if (current === 'planned') return 'planned';
  if (['completed', 'success', 'delivered'].includes(current)) return 'completed';
  if (['canceled', 'cancelled', 'stopped'].includes(current)) return 'canceled';
  return 'working';
}
const boardLanes = computed(() => {
  const hasCounts = Object.keys(counts.value).length > 0;
  const lanes: { key: string; title: string; empty: string; states: CardBusinessState[] }[] = [
    {
      key: 'pending',
      title: t('tasks.list.lane.pending'),
      empty: t('tasks.list.lane.pendingEmpty'),
      states: ['planned'],
    },
    {
      key: 'active',
      title: t('tasks.list.lane.active'),
      empty: t('tasks.list.lane.activeEmpty'),
      states: ['working', 'stopping'],
    },
    {
      key: 'waiting',
      title: t('tasks.list.lane.waiting'),
      empty: t('tasks.list.lane.waitingEmpty'),
      states: ['confirmation', 'review'],
    },
    {
      key: 'blocked',
      title: t('tasks.list.lane.blocked'),
      empty: t('tasks.list.lane.blockedEmpty'),
      states: ['blocked'],
    },
    {
      key: 'closed',
      title: t('tasks.list.lane.closed'),
      empty: t('tasks.list.lane.closedEmpty'),
      states: ['completed', 'canceled'],
    },
  ];
  return lanes.map((lane) => {
    const items = tasks.value.filter((task) => lane.states.includes(taskBoardState(task)));
    const count = hasCounts
      ? lane.states.reduce((sum, item) => sum + (counts.value[item] ?? 0), 0)
      : items.length;
    return { ...lane, items, count };
  });
});
async function load(silent = false) {
  if (busy || document.hidden) return;
  busy = true;
  const g = generation;
  if (!silent) loading.value = true;
  try {
    const page = await taskApi.list(
      activeWorkspaceId.value,
      filters.value,
      cursor.value,
      controller.signal,
      true,
    );
    if (g !== generation) return;
    if (page.next_cursor && page.next_cursor === cursor.value)
      throw new Error(t('tasks.shared.duplicateTaskCursor'));
    counts.value = page.status_counts || {};
    tasks.value = page.items;
    next.value = page.next_cursor;
    error.value = '';
  } catch (e) {
    if (g === generation) {
      error.value = e instanceof Error ? e.message : t('tasks.list.error.loadFailed');
      if (e instanceof D2ApiError && [401, 403, 404].includes(e.status)) {
        counts.value = {};
        tasks.value = [];
        selected.value = '';
      }
    }
  } finally {
    if (g === generation) {
      busy = false;
      loading.value = false;
    }
  }
}
function restart() {
  generation++;
  controller.abort();
  controller = new AbortController();
  busy = false;
  cursor.value = '';
  next.value = null;
  previous.value = [];
  counts.value = {};
  tasks.value = [];
  void load();
}
function page(forward: boolean) {
  if (busy) return;
  if (forward && next.value) {
    previous.value.push(cursor.value);
    cursor.value = next.value;
  } else if (!forward && previous.value.length)
    cursor.value = previous.value.pop() || '';
  void load();
}
function open(id: string) {
  drawerFullscreen.value = false;
  selected.value = id;
  emit('navigate', 'tasks', 'tasks', id, 'task');
}
function close() {
  drawerFullscreen.value = false;
  selected.value = '';
  emit('navigate', 'tasks', 'tasks');
}
function visibility() {
  if (!document.hidden) void load(true);
}
watch([employee, project, state, relation, result, lifecycle], restart);
watch(q, () => {
  if (debounce) clearTimeout(debounce);
  debounce = setTimeout(restart, 300);
});
watch(
  () => props.selectedTaskId,
  (id) => {
    selected.value = id || '';
  },
);
watch(
  () => props.selectedEmployeeId,
  (id) => {
    employee.value = id || '';
  },
);
watch(activeWorkspaceId, () => {
  selected.value = '';
  project.value = '';
  void loadProjects();
  restart();
});
onMounted(() => {
  void loadProjects();
  void load();
  timer = setInterval(() => {
    void load(true);
  }, 5000);
  document.addEventListener('visibilitychange', visibility);
});
onUnmounted(() => {
  generation++;
  projectListGen++;
  controller.abort();
  projectListController.abort();
  if (timer) clearInterval(timer);
  if (debounce) clearTimeout(debounce);
  if (copyTimer) clearTimeout(copyTimer);
  document.removeEventListener('visibilitychange', visibility);
});
defineExpose({ refresh: load });
function taskStatusTone(task: TaskRecord) {
  switch (task.card?.business_state) {
    case 'completed': return 'success';
    case 'blocked': case 'confirmation': case 'review': return 'warning';
    case 'working': case 'stopping': return 'info';
    case 'planned': case 'canceled': return 'neutral';
  }
  const execution = task.execution;
  if (task.planning_state === 'planned' || task.planning_state === 'canceled') return 'neutral';
  if (execution.state === 'blocked' || execution.required_actions?.length) return 'warning';
  if (execution.state === 'queued' || execution.state === 'running' || execution.state === 'stopping' ||
      (execution.state === 'idle' && (execution.background_process_count ?? 0) > 0)) return 'info';
  if (execution.state !== 'idle') return 'neutral';
  if (task.latest_turn?.status === 'completed') return 'success';
  if (task.latest_turn?.status === 'failed') return 'danger';
  return 'neutral';
}
const rowDotClass = { info: 'running', warning: 'blocked', success: 'completed', danger: 'failed', neutral: '' };
function elapsed(task: TaskRecord) {
  const turn = task.latest_turn;
  if (!turn?.finished_at) return '—';
  const seconds =
    (Date.parse(turn.finished_at) - Date.parse(turn.started_at)) / 1000;
  return seconds >= 0 ? seconds.toFixed(1) + 's' : '—';
}
function boardStatusLine(task: TaskRecord) {
  const status = task.latest_turn
    ? sessionStatus(task.latest_turn.status)
    : task.latest_input
      ? sessionStatus(task.latest_input.status)
      : t('tasks.list.notStarted');
  const parts = [t('tasks.shared.latestStatus', { status })];
  if (task.execution.queued_input_count) {
    parts.push(t('tasks.list.queuedInputs', { count: task.execution.queued_input_count }));
  }
  if (task.execution.block_reason) parts.push(sessionStatus(task.execution.block_reason));
  return parts.join(' · ');
}
async function copyTaskId(id: string) {
  try {
    await copyText(id);
    copiedTaskId.value = id;
    if (copyTimer) clearTimeout(copyTimer);
    copyTimer = setTimeout(() => {
      if (copiedTaskId.value === id) copiedTaskId.value = '';
    }, 1800);
  } catch { /* clipboard unavailable */ }
}
</script>
<template>
  <section class="tasks-table-container" :aria-label="t('tasks.list.aria.section')">
    <div class="tasks-filter-bar">
      <div class="filter-left">
        <span class="lbl">{{ t('tasks.list.filter.stateLabel') }}</span>
        <button
          v-for="opt in stateOptions"
          :key="opt.value"
          type="button"
          class="filter-chip"
          :class="{ active: state === opt.value }"
          :aria-pressed="state === opt.value"
          @click="state = opt.value"
        >
          {{ opt.value ? opt.label : t('common.state.all')
          }}<template v-if="!loading && !error">
            ({{
              opt.value
                ? counts[opt.value] || 0
                : Object.values(counts).reduce((a, b) => a + b, 0)
            }})</template
          >
        </button>
      </div>
      <div class="filter-right">
        <div class="view-switch" role="group" :aria-label="t('tasks.list.view.aria')">
          <button
            type="button"
            class="view-option"
            :class="{ active: view === 'list' }"
            :aria-pressed="view === 'list'"
            @click="view = 'list'"
          >
            {{ t('tasks.list.view.list') }}
          </button>
          <button
            type="button"
            class="view-option"
            :class="{ active: view === 'kanban' }"
            :aria-pressed="view === 'kanban'"
            @click="view = 'kanban'"
          >
            {{ t('tasks.list.view.kanban') }}
          </button>
        </div>
        <NSelect
          v-model:value="relation"
          size="small"
          class="task-filter-select"
          :aria-label="t('tasks.audience.relation')"
          :options="[
            { label: t('tasks.audience.all'), value: '' },
            { label: t('tasks.audience.created'), value: 'created' },
            { label: t('tasks.audience.following'), value: 'following' },
          ]"
        />
        <NInput
          v-model:value="q"
          clearable
          size="small"
          class="task-filter-input"
          maxlength="200"
          :placeholder="t('tasks.list.filter.searchPlaceholder')"
          :aria-label="t('tasks.list.filter.searchAria')"
        />
        <NSelect
          v-model:value="employee"
          filterable
          size="small"
          class="task-filter-select"
          :options="[{ label: t('tasks.list.filter.allEmployees'), value: '' }, ...agents]"
          :aria-label="t('tasks.list.filter.employeeAria')"
        />
        <NSelect
          v-if="projectOptions.length"
          v-model:value="project"
          filterable
          size="small"
          class="task-filter-select"
          data-testid="task-project-filter"
          :options="[{ label: t('tasks.list.filter.allProjects'), value: '' }, ...projectOptions]"
          :aria-label="t('tasks.list.filter.projectAria')"
        />
        <NSelect
          v-model:value="result"
          size="small"
          class="task-filter-select"
          :options="resultOptions"
          :aria-label="t('tasks.list.filter.resultAria')"
        />
        <NSelect
          v-model:value="lifecycle"
          size="small"
          class="task-filter-select"
          :options="[
            { label: t('tasks.list.filter.allRecords'), value: '' },
            { label: t('tasks.list.filter.activeRecords'), value: 'active' },
            { label: t('common.state.archived'), value: 'archived' },
          ]"
          :aria-label="t('tasks.list.filter.lifecycleAria')"
        />
      </div>
    </div>
    <p v-if="agentError" class="error">
      {{ agentError }}
      <NButton size="tiny" @click="loadAgents">{{ t('tasks.shared.retryAgentFilter') }}</NButton>
    </p>
    <p v-if="error" role="alert" class="error">{{ error }}</p>
    <NSkeleton v-if="loading && !tasks.length" text :repeat="6" />
    <div
      v-else-if="view === 'kanban'"
      class="task-kanban-board"
      :aria-label="t('tasks.list.aria.board')"
    >
      <section v-for="lane in boardLanes" :key="lane.key" class="task-kanban-lane" :data-state="lane.key">
        <div class="lane-header">
          <span class="lane-title">{{ lane.title }}</span>
          <span class="lane-count">{{ loading ? '…' : lane.count }}</span>
        </div>
        <div class="lane-body">
          <div v-if="!lane.items.length" class="empty-lane-placeholder">
            {{ lane.count ? t('tasks.list.lane.pageEmpty') : lane.empty }}
          </div>
          <template v-else>
            <article
              v-for="task in lane.items"
              :key="task.task_id"
              class="task-board-card"
              @click="open(task.task_id)"
            >
              <div class="board-card-top">
                <button
                  type="button"
                  class="task-id-code"
                  :title="t('tasks.list.copyIdTitle', { id: task.task_id })"
                  @click.stop="copyTaskId(task.task_id)"
                >
                  {{
                    copiedTaskId === task.task_id
                      ? t('common.action.copied')
                      : '#' + task.task_id.slice(0, 8)
                  }}
                </button>
                <span class="status-pill" :class="taskStatusTone(task)"
                  ><span class="status-dot" />{{ taskCardState(task).label }}</span
                >
              </div>
              <button
                type="button"
                class="task-title board-card-title"
                @click.stop="open(task.task_id)"
              >
                {{ taskDisplayTitle(task) }}
              </button>
              <p v-if="task.reported_progress?.summary" class="board-card-summary">
                {{ task.reported_progress.summary }}
              </p>
              <div class="board-card-meta">
                <span class="agent">
                  <D2EmployeeAvatar
                    :name="task.agent.name"
                    :preset="task.agent.avatar"
                    :identity-key="task.agent.id"
                    size="sm"
                  /><span class="emp-cell-name">{{ task.agent.name }}</span>
                </span>
                <span v-if="task.lifecycle === 'archived'" class="lifecycle-chip">
                  {{ t('common.state.archived') }}
                </span>
                <button
                  v-if="task.project"
                  type="button"
                  class="project-pill-btn"
                  @click.stop="emit('navigate', 'projects', 'overview', task.project.id, 'project')"
                >
                  {{ t('tasks.shared.projectTag', { name: task.project.name }) }}
                </button>
                <span v-if="task.card?.shared_only" class="lifecycle-chip">
                  {{ t('tasks.audience.readOnly') }}
                </span>
              </div>
              <small class="board-card-status">{{ boardStatusLine(task) }}</small>
              <div class="board-card-footer">
                <span>{{ taskOriginLabel(task) }}</span>
                <time class="time">{{ formatDateTime(task.created_at) }}</time>
              </div>
            </article>
          </template>
        </div>
      </section>
    </div>
    <div v-else class="tasks-table-card">
      <table class="custom-d2-table">
        <thead>
          <tr>
            <th>{{ t('tasks.list.col.taskCard') }}</th>
            <th>{{ t('tasks.list.col.stageAndStatus') }}</th>
            <th>{{ t('tasks.list.col.employee') }}</th>
            <th>{{ t('tasks.list.col.source') }}</th>
            <th class="col-right">{{ t('tasks.list.col.elapsedAndActions') }}</th>
          </tr>
        </thead>
        <tbody>
          <tr
            v-for="task in tasks"
            :key="task.task_id"
            class="task-row-clickable"
            @click="open(task.task_id)"
          >
            <td>
              <div class="task-title-line">
                <span
                  class="row-dot"
                  :class="rowDotClass[taskStatusTone(task)]"
                  aria-hidden="true"
                />
                <button class="task-title" @click.stop="open(task.task_id)">
                  {{ taskDisplayTitle(task) }}
                </button>
                <span v-if="task.lifecycle === 'archived'" class="lifecycle-chip"
                  >{{ t('common.state.archived') }}</span
                >
                <button
                  v-if="task.project"
                  type="button"
                  class="project-pill-btn"
                  @click.stop="emit('navigate', 'projects', 'overview', task.project.id, 'project')"
                >
                  {{ t('tasks.shared.projectTag', { name: task.project.name }) }}
                </button>
              </div>
              <div v-if="task.reported_progress?.summary" class="task-summary">{{ task.reported_progress.summary }}</div>
              <div class="task-sub-meta">
                <button
                  type="button"
                  class="task-id-code"
                  :title="t('tasks.list.copyIdTitle', { id: task.task_id })"
                  @click.stop="copyTaskId(task.task_id)"
                >
                  {{
                    copiedTaskId === task.task_id
                      ? t('common.action.copied')
                      : '#' + task.task_id.slice(0, 8)
                  }}
                </button>
                <span v-if="task.card?.creator">{{ t('tasks.audience.creator') }} {{ task.card.creator }}</span>
                <span v-if="task.card?.confirmer">{{ t('tasks.audience.confirmer') }} {{ task.card.confirmer }}</span>
                <span v-if="task.card?.shared_only">{{ t('tasks.audience.readOnly') }}</span>
              </div>
            </td>
            <td>
              <span
                class="status-pill"
                :class="taskStatusTone(task)"
                ><span class="status-dot" />{{
                  taskCardState(task).label
                }}</span
              >
              <small v-if="!task.card?.shared_only" class="stage-subline">
                {{
                  t('tasks.shared.latestStatus', {
                    status: task.latest_turn
                      ? sessionStatus(task.latest_turn.status)
                      : task.latest_input
                        ? sessionStatus(task.latest_input.status)
                        : t('tasks.list.notStarted'),
                  })
                }}<template v-if="task.latest_turn?.has_unknown_tool_results">
                  · {{ t('tasks.list.unknownToolResults') }}</template
                ><template v-if="task.execution.queued_input_count">
                  · {{ t('tasks.list.queuedInputs', { count: task.execution.queued_input_count }) }}</template
                ><template
                  v-if="
                    task.execution.background_process_count === null ||
                    task.execution.background_process_count
                  "
                >
                  ·
                  {{
                    task.execution.background_process_count === null
                      ? t('tasks.shared.backgroundCheckPending')
                      : t('tasks.list.backgroundProcesses', { count: task.execution.background_process_count })
                  }}</template
                ><template v-if="task.execution.block_reason">
                  · {{ sessionStatus(task.execution.block_reason) }}</template
                >
              </small>
            </td>
            <td>
              <span class="agent"
                ><D2EmployeeAvatar
                  :name="task.agent.name"
                  :preset="task.agent.avatar"
                  :identity-key="task.agent.id"
                  size="sm"
                /><span class="emp-cell-name">{{ task.agent.name }}</span></span
              >
            </td>
            <td>
              <div class="source-work-col">
                <button
                  v-if="task.source.kind !== 'trigger' && task.source.chat_session_id && task.conversation_id"
                  class="text-link"
                  @click.stop="
                    emit(
                      'navigate',
                      'chat',
                      task.conversation_id,
                      task.agent.id,
                      'employee',
                    )
                  "
                >
                  {{ t('tasks.list.source.mainChatLink') }}</button
                ><span v-else class="source-muted">{{
                  taskOriginLabel(task)
                }}</span>
              </div>
            </td>
            <td class="col-right">
              <div class="time-action-cell">
                <div class="time-meta">
                  <span class="mono-num">{{ elapsed(task) }}</span>
                  <small class="time">{{
                    formatDateTime(task.created_at)
                  }}</small>
                </div>
                <NButton size="tiny" secondary @click.stop="open(task.task_id)"
                  >{{ t('tasks.list.action.logsAndArtifacts') }}</NButton
                >
              </div>
            </td>
          </tr>
        </tbody>
      </table>
      <p v-if="!tasks.length && !error" class="empty">
        {{ t('tasks.list.empty') }}
      </p>
    </div>
    <footer class="task-page-nav">
      <span>{{ t('tasks.list.footer.scopeHint') }}</span
      ><NButton v-if="previous.length" size="small" @click="restart"
        >{{ t('tasks.list.footer.latest') }}</NButton
      ><NButton
        size="small"
        :disabled="!previous.length || loading"
        @click="page(false)"
        >{{ t('common.action.prevPage') }}</NButton
      ><NButton size="small" :disabled="!next || loading" @click="page(true)"
        >{{ t('common.action.nextPage') }}</NButton
      >
    </footer>
    <NDrawer
      :show="!!selected"
      :width="drawerFullscreen ? '100vw' : 'min(920px, 95vw)'"
      @update:show="
        (v) => {
          if (!v) close();
        }
      "
      ><NDrawerContent
        :native-scrollbar="false"
        body-content-style="padding:0;height:100%"
        ><TaskDetailPanel
          v-if="selected"
          :key="selected"
          v-model:fullscreen="drawerFullscreen"
          :workspace-id="activeWorkspaceId"
          :task-id="selected"
          presentation="drawer"
          task-center
          :can-trace="!!canTrace"
          task-record-actions
          @close="close"
          @task-changed="load(true)"
          @open-project="id => emit('navigate', 'projects', 'overview', id, 'project')"
          @open-source-conversation="
            (agent, conversation) =>
              emit('navigate', 'chat', conversation, agent, 'employee')
          " /></NDrawerContent
    ></NDrawer>
  </section>
</template>
<style scoped src="../styles/task-center.css"></style>
<style scoped>
/* 2. Tasks Table */
.tasks-table-container {
  display: flex;
  flex-direction: column;
  gap: 12px;
}
.tasks-filter-bar {
  display: flex;
  justify-content: space-between;
  align-items: center;
  gap: 12px;
  background: var(--id-bg-surface);
  padding: 10px 14px;
  border: 1px solid var(--id-border-subtle);
  border-radius: var(--id-radius-lg);
}
.tasks-table-card {
  background: var(--id-bg-surface);
  border: 1px solid var(--id-border-subtle);
  border-radius: var(--id-radius-lg);
  overflow-x: auto;
}
.view-switch {
  display: inline-flex;
  align-items: center;
  gap: 2px;
  padding: 2px;
  border: 1px solid var(--id-border-subtle);
  border-radius: var(--id-radius-md);
  background: var(--id-bg-muted);
}
.view-option {
  border: 0;
  background: transparent;
  padding: 3px 10px;
  border-radius: var(--id-radius-sm);
  font-size: 12px;
  font-weight: 500;
  color: var(--id-text-secondary);
  cursor: pointer;
  transition:
    background-color var(--id-transition-fast),
    color var(--id-transition-fast);
}
.view-option:hover {
  color: var(--id-text-primary);
}
.view-option:focus-visible {
  outline: none;
  box-shadow: var(--id-focus-ring);
}
.view-option.active {
  background: var(--id-bg-surface);
  color: var(--id-text-primary);
  box-shadow: var(--id-shadow-sm);
}
.task-kanban-board {
  display: grid;
  grid-template-columns: repeat(5, minmax(220px, 1fr));
  gap: 14px;
  align-items: stretch;
  overflow-x: auto;
  padding-bottom: 4px;
}
.task-kanban-lane {
  background: var(--id-bg-subtle);
  border: 1px solid var(--id-border-subtle);
  border-radius: var(--id-radius-lg);
  display: flex;
  flex-direction: column;
  min-height: 420px;
}
.task-kanban-lane .lane-header {
  display: flex;
  justify-content: space-between;
  align-items: center;
  gap: 8px;
  padding: 10px 14px;
  border-bottom: 1px solid var(--id-border-subtle);
  background: var(--id-bg-surface);
  border-radius: var(--id-radius-lg) var(--id-radius-lg) 0 0;
}
.task-kanban-lane .lane-title {
  font-size: 13px;
  font-weight: 600;
  color: var(--id-text-primary);
}
.task-kanban-lane .lane-count {
  background: var(--id-bg-muted);
  border: 1px solid var(--id-border-subtle);
  color: var(--id-text-secondary);
  font-size: 12px;
  font-weight: 600;
  font-variant-numeric: tabular-nums;
  padding: 1px 8px;
  border-radius: var(--id-radius-pill);
  font-family: var(--id-font-mono);
}
.task-kanban-lane .lane-body {
  padding: 12px;
  display: flex;
  flex-direction: column;
  gap: 10px;
  flex: 1;
}
.task-kanban-lane .empty-lane-placeholder {
  display: flex;
  align-items: center;
  justify-content: center;
  text-align: center;
  color: var(--id-text-muted);
  font-size: 12px;
  padding: 24px 8px;
  min-height: 120px;
}
.task-board-card {
  background: var(--id-bg-surface);
  border: 1px solid var(--id-border-subtle);
  border-radius: var(--id-radius-md);
  padding: 12px 14px;
  cursor: pointer;
  transition:
    border-color var(--id-transition-fast),
    background-color var(--id-transition-fast);
  display: flex;
  flex-direction: column;
  gap: 8px;
}
.task-board-card:hover {
  border-color: var(--id-border-strong);
}
.task-board-card:focus-within {
  box-shadow: var(--id-focus-ring);
  border-color: var(--id-accent-primary);
}
.board-card-top {
  display: flex;
  justify-content: space-between;
  align-items: center;
  gap: 8px;
}
.task-title.board-card-title {
  font-size: 13px;
  font-weight: 600;
  line-height: 1.45;
  color: var(--id-text-primary);
}
.task-title.board-card-title:hover {
  color: var(--id-accent-primary);
}
.board-card-summary {
  margin: 0;
  font-size: 12px;
  line-height: 1.5;
  color: var(--id-text-secondary);
  overflow-wrap: anywhere;
}
.board-card-meta {
  display: flex;
  align-items: center;
  flex-wrap: wrap;
  gap: 6px;
}
.board-card-status {
  margin: 0;
  font-size: 11px;
  line-height: 1.45;
  color: var(--id-text-muted);
}
.board-card-footer {
  display: flex;
  justify-content: space-between;
  align-items: center;
  gap: 8px;
  font-size: 12px;
  color: var(--id-text-muted);
  border-top: 1px solid var(--id-border-hairline);
  padding-top: 8px;
  margin-top: auto;
}
.board-card-footer .time {
  font-family: var(--id-font-mono);
  font-variant-numeric: tabular-nums;
  white-space: nowrap;
  flex-shrink: 0;
}
.custom-d2-table {
  width: 100%;
  border-collapse: collapse;
  font-size: 13px;
  text-align: left;
}
.custom-d2-table th {
  background: var(--id-bg-subtle);
  padding: 10px 14px;
  font-size: 12px;
  font-weight: 500;
  color: var(--id-text-secondary);
  border-bottom: 1px solid var(--id-border-subtle);
  white-space: nowrap;
}
.custom-d2-table td {
  padding: 12px 14px;
  border-bottom: 1px solid var(--id-border-hairline);
  color: var(--id-text-primary);
  vertical-align: middle;
}
.custom-d2-table tbody tr {
  transition: background-color var(--id-transition-fast);
}
.custom-d2-table tbody tr:hover td {
  background: var(--id-bg-subtle);
}
.custom-d2-table tbody tr:last-child td {
  border-bottom: none;
}
.table-empty-cell {
  padding: 36px 0;
}
.task-id-code {
  font-family: var(--id-font-mono);
  font-variant-numeric: tabular-nums;
  font-size: 11px;
  background: var(--id-bg-muted);
  border: 1px solid var(--id-border-subtle);
  padding: 1px 6px;
  border-radius: var(--id-radius-sm);
  color: var(--id-text-secondary);
  white-space: nowrap;
  cursor: pointer;
  transition: border-color var(--id-transition-fast), color var(--id-transition-fast);
}
.task-id-code:hover {
  border-color: var(--id-border-strong);
  color: var(--id-text-primary);
}
.task-title-line {
  display: flex;
  align-items: center;
  gap: 8px;
}
.row-dot {
  width: 7px;
  height: 7px;
  border-radius: 50%;
  flex-shrink: 0;
  background: var(--id-text-muted);
}
.row-dot.running { background: var(--id-status-info-dot); }
.row-dot.blocked { background: var(--id-status-warning-dot); }
.row-dot.completed { background: var(--id-status-success-dot); }
.row-dot.failed { background: var(--id-status-danger-dot); }
.lifecycle-chip {
  font-size: 11px;
  padding: 1px 6px;
  border-radius: var(--id-radius-sm);
  background: var(--id-bg-muted);
  border: 1px solid var(--id-border-subtle);
  color: var(--id-text-muted);
  white-space: nowrap;
}
.task-sub-meta {
  display: flex;
  align-items: center;
  gap: 8px;
  margin-top: 5px;
  padding-left: 15px;
  font-size: 11px;
  color: var(--id-text-muted);
}
.stage-subline {
  margin-top: 5px;
}
.source-work-col {
  display: flex;
  flex-direction: column;
  align-items: flex-start;
  gap: 5px;
}
.source-muted {
  font-size: 12px;
  color: var(--id-text-secondary);
}
.col-right {
  text-align: right;
}
.time-action-cell {
  display: flex;
  align-items: center;
  justify-content: flex-end;
  gap: 12px;
}
.time-meta {
  display: flex;
  flex-direction: column;
  align-items: flex-end;
}
.time-meta .mono-num {
  font-family: var(--id-font-mono);
  font-variant-numeric: tabular-nums;
  font-size: 12px;
  font-weight: 500;
  color: var(--id-text-primary);
}
.time-meta .time {
  margin-top: 2px;
}
.emp-cell-name {
  font-weight: 500;
  color: var(--id-text-primary);
  white-space: nowrap;
}
.jump-work-item-btn {
  background: var(--id-bg-surface);
  border: 1px solid var(--id-border-subtle);
  border-radius: var(--id-radius-sm);
  padding: 3px 8px;
  font-size: 12px;
  color: var(--id-text-primary);
  cursor: pointer;
  transition:
    background-color var(--id-transition-fast),
    border-color var(--id-transition-fast);
}
.jump-work-item-btn:hover {
  background: var(--id-bg-hover);
  border-color: var(--id-border-strong);
}
.filter-left, .filter-right, .tasks-filter-bar {
  flex-wrap: wrap;
}
.task-summary { max-width: 36ch; white-space: nowrap; overflow: hidden; text-overflow: ellipsis; font-size: 12px; color: var(--id-text-secondary); }
.task-row-clickable {
  cursor: pointer;
}
.task-title,
.text-link {
  background: none;
  border: 0;
  padding: 0;
  text-align: left;
  color: var(--id-accent-primary);
  font: inherit;
  cursor: pointer;
}
.agent {
  display: inline-flex;
  align-items: center;
  gap: 6px;
}
small {
  display: block;
  font-size: 11px;
  margin-top: 5px;
  color: var(--id-text-muted);
  overflow-wrap: anywhere;
}
.empty {
  padding: 32px;
  text-align: center;
}
.error {
  color: var(--id-status-danger);
}
footer {
  font-size: 12px;
  color: var(--id-text-secondary);
}
@media (max-width: 760px) {
  .task-kanban-board {
    grid-template-columns: 1fr;
  }
  .task-kanban-lane {
    min-height: 180px;
  }
  .custom-d2-table {
    min-width: 850px;
  }
  .filter-right {
    width: 100%;
  }
  .task-filter-select,
  .task-filter-input {
    flex: 1 1 140px;
  }
}
.project-pill-btn {
  border: 1px solid var(--id-border-subtle);
  background: var(--id-bg-muted);
  color: var(--id-text-secondary);
  border-radius: 999px;
  padding: 1px 8px;
  font-size: 11px;
  font-weight: 500;
  cursor: pointer;
  white-space: nowrap;
}
.project-pill-btn:hover {
  color: var(--id-accent-primary);
  border-color: var(--id-accent-primary);
}
</style>
