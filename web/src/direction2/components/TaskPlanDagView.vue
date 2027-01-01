<script setup lang="ts">
import { computed, onUnmounted, ref, watch } from 'vue';
import { NButton, NTag } from 'naive-ui';
import {
  taskPlanApi,
  type PlanNodeKind,
  type PlanNodeStatus,
  type TaskPlanDetail,
  type TaskPlanNode,
  type TaskPlanVersion,
} from '../api/task-plan';
import { formatDateTime, t } from '../i18n';

const props = defineProps<{
  workspaceId: string;
  taskId: string;
  refreshKey?: number | string | undefined;
}>();

const loading = ref(false);
const error = ref('');
const plan = ref<TaskPlanDetail | null>(null);
const selectedVersionNo = ref<number | null>(null);
let controller: AbortController | undefined;

async function load() {
  if (!props.workspaceId || !props.taskId) return;
  controller?.abort();
  controller = new AbortController();
  loading.value = true;
  error.value = '';
  try {
    const data = await taskPlanApi.get(props.workspaceId, props.taskId, controller.signal);
    plan.value = data;
    const latestNo = data.current_version?.plan_version ?? data.versions[data.versions.length - 1]?.plan_version ?? null;
    if (selectedVersionNo.value === null || !data.versions.some(v => v.plan_version === selectedVersionNo.value)) {
      selectedVersionNo.value = latestNo;
    }
  } catch (e) {
    if (e instanceof Error && e.name === 'AbortError') return;
    error.value = e instanceof Error ? e.message : t('tasks.planDag.loadFailed');
  } finally {
    loading.value = false;
  }
}

watch(
  () => [props.workspaceId, props.taskId, props.refreshKey],
  () => { void load(); },
  { immediate: true },
);

onUnmounted(() => {
  controller?.abort();
});

const selectedVersion = computed<TaskPlanVersion | null>(() => {
  if (!plan.value || plan.value.versions.length === 0) return null;
  return (
    plan.value.versions.find(v => v.plan_version === selectedVersionNo.value)
    ?? plan.value.current_version
    ?? plan.value.versions[plan.value.versions.length - 1]
    ?? null
  );
});

const dagLayers = computed<TaskPlanNode[][]>(() => {
  const ver = selectedVersion.value;
  if (!ver || ver.nodes.length === 0) return [];
  const depth = new Map<string, number>();
  const parents = new Map<string, string[]>();
  for (const node of ver.nodes) {
    depth.set(node.node_key, 0);
    parents.set(node.node_key, []);
  }
  for (const edge of ver.edges) {
    if (edge.edge_kind !== 'depends_on') continue;
    const list = parents.get(edge.to_node_key);
    if (list) list.push(edge.from_node_key);
  }
  for (let pass = 0; pass < ver.nodes.length; pass++) {
    let changed = false;
    for (const node of ver.nodes) {
      const pList = parents.get(node.node_key) ?? [];
      let nextDepth = depth.get(node.node_key) ?? 0;
      for (const p of pList) {
        const candidate = (depth.get(p) ?? 0) + 1;
        if (candidate > nextDepth) nextDepth = candidate;
      }
      if (nextDepth !== depth.get(node.node_key)) {
        depth.set(node.node_key, nextDepth);
        changed = true;
      }
    }
    if (!changed) break;
  }
  const maxDepth = Math.max(0, ...depth.values());
  const layers: TaskPlanNode[][] = Array.from({ length: maxDepth + 1 }, () => []);
  for (const node of [...ver.nodes].sort((a, b) => a.ordinal - b.ordinal)) {
    const col = depth.get(node.node_key) ?? 0;
    layers[col]?.push(node);
  }
  return layers.filter(layer => layer.length > 0);
});

const returnEdges = computed(() => {
  const ver = selectedVersion.value;
  if (!ver) return [];
  const titleByKey = new Map(ver.nodes.map(n => [n.node_key, n.title]));
  return ver.edges
    .filter(e => e.edge_kind === 'reject_return')
    .map(e => ({
      key: `${e.from_node_key}:${e.to_node_key}`,
      fromTitle: titleByKey.get(e.from_node_key) || e.from_node_key,
      toTitle: titleByKey.get(e.to_node_key) || e.to_node_key,
    }));
});

function nodeKindLabel(kind: PlanNodeKind): string {
  switch (kind) {
    case 'swarm_agent':
      return t('tasks.planDag.kind.swarmAgent');
    case 'employee_review':
      return t('tasks.planDag.kind.employeeReview');
    case 'human_gate':
      return t('tasks.planDag.kind.humanGate');
    case 'planned_wave':
      return t('tasks.planDag.kind.plannedWave');
  }
}

function statusLabel(status: PlanNodeStatus | string): string {
  const map: Record<string, string> = {
    pending: t('tasks.planDag.status.pending'),
    ready: t('tasks.planDag.status.ready'),
    running: t('tasks.planDag.status.running'),
    passed: t('tasks.planDag.status.passed'),
    rejected: t('tasks.planDag.status.rejected'),
    blocked: t('tasks.planDag.status.blocked'),
    waiting_human: t('tasks.planDag.status.waitingHuman'),
    skipped: t('tasks.planDag.status.skipped'),
    canceled: t('tasks.planDag.status.canceled'),
    failed: t('tasks.planDag.status.failed'),
  };
  return map[status] || status;
}

function statusTagType(status: string): 'default' | 'info' | 'success' | 'warning' | 'error' {
  switch (status) {
    case 'passed':
      return 'success';
    case 'running':
      return 'info';
    case 'waiting_human':
    case 'blocked':
      return 'warning';
    case 'rejected':
    case 'failed':
      return 'error';
    default:
      return 'default';
  }
}
</script>

<template>
  <section v-if="plan && plan.versions.length > 0" class="plan-dag-card">
    <header class="plan-dag-header">
      <div class="plan-dag-title-group">
        <h4>{{ t('tasks.planDag.heading') }}</h4>
        <span class="plan-wake-pill">
          {{ t('tasks.planDag.wakeBudget', { count: plan.auto_wake_count, budget: plan.auto_wake_budget }) }}
        </span>
      </div>
      <div class="plan-version-switcher">
        <button
          v-for="ver in plan.versions"
          :key="ver.id"
          type="button"
          class="version-pill"
          :class="{ active: selectedVersion?.plan_version === ver.plan_version }"
          @click="selectedVersionNo = ver.plan_version"
        >
          {{ t('tasks.planDag.versionTag', { version: ver.plan_version }) }}
        </button>
        <NButton size="tiny" quaternary :loading="loading" @click="load()">
          {{ t('common.action.refresh') }}
        </NButton>
      </div>
    </header>

    <p v-if="error" class="plan-dag-error" role="alert">{{ error }}</p>

    <div v-if="selectedVersion" class="plan-version-meta">
      <p class="plan-summary">{{ selectedVersion.summary }}</p>
      <p v-if="selectedVersion.change_reason" class="plan-reason">
        {{ t('tasks.planDag.changeReason', { reason: selectedVersion.change_reason }) }}
      </p>
      <div
        v-if="selectedVersion.diff && (selectedVersion.diff.added_nodes.length || selectedVersion.diff.changed_nodes.length || selectedVersion.diff.removed_nodes.length)"
        class="plan-diff-strip"
      >
        <NTag v-if="selectedVersion.diff.added_nodes.length" size="tiny" type="success">
          {{ t('tasks.planDag.diffAdded', { count: selectedVersion.diff.added_nodes.length }) }}
        </NTag>
        <NTag v-if="selectedVersion.diff.changed_nodes.length" size="tiny" type="info">
          {{ t('tasks.planDag.diffChanged', { count: selectedVersion.diff.changed_nodes.length }) }}
        </NTag>
        <NTag v-if="selectedVersion.diff.removed_nodes.length" size="tiny" type="warning">
          {{ t('tasks.planDag.diffRemoved', { count: selectedVersion.diff.removed_nodes.length }) }}
        </NTag>
      </div>
    </div>

    <div v-if="dagLayers.length" class="dag-stage-grid">
      <div v-for="(layer, stageIndex) in dagLayers" :key="stageIndex" class="dag-column">
        <div class="dag-column-head">
          {{ t('tasks.planDag.stageLabel', { index: stageIndex + 1 }) }}
        </div>
        <article
          v-for="node in layer"
          :key="node.node_key"
          class="dag-node"
          :class="[`kind-${node.node_kind}`, `status-${node.status}`]"
        >
          <div class="dag-node-top">
            <span class="dag-node-title">{{ node.title }}</span>
            <NTag size="tiny" :type="statusTagType(node.status)">
              {{ statusLabel(node.status) }}
            </NTag>
          </div>
          <div class="dag-node-meta">
            <span class="dag-kind-badge">{{ nodeKindLabel(node.node_kind) }}</span>
            <span v-if="node.worker_archetype" class="dag-arch-badge">{{ node.worker_archetype }}</span>
            <span v-if="node.target_employee_name" class="dag-emp-badge">{{ node.target_employee_name }}</span>
          </div>
        </article>
      </div>
    </div>

    <div v-if="returnEdges.length" class="dag-return-list">
      <span v-for="edge in returnEdges" :key="edge.key" class="dag-return-pill">
        {{ t('tasks.planDag.rejectReturnEdge', { from: edge.fromTitle, to: edge.toTitle }) }}
      </span>
    </div>

    <div v-if="plan.step_runs.length" class="step-runs-section">
      <h5>{{ t('tasks.planDag.stepRunsHeading', { count: plan.step_runs.length }) }}</h5>
      <div class="step-runs-list">
        <article v-for="run in plan.step_runs" :key="run.id" class="step-run-item">
          <div class="step-run-head">
            <span class="step-run-node">{{ run.node_key }} #{{ run.attempt }}</span>
            <NTag size="tiny" :type="run.session_role === 'reviewer' ? 'warning' : 'info'">
              {{ run.session_role === 'reviewer' ? t('tasks.planDag.roleReviewer') : t('tasks.planDag.roleSwarm') }}
            </NTag>
            <NTag size="tiny" :type="statusTagType(run.status)">
              {{ statusLabel(run.status) }}
            </NTag>
            <span v-if="run.agent_name" class="step-run-agent">{{ run.agent_name }}</span>
            <span class="step-run-time">{{ formatDateTime(run.started_at) }}</span>
          </div>
          <p v-if="run.output_summary" class="step-run-summary">{{ run.output_summary }}</p>
          <p v-if="run.git_branch" class="step-run-meta">
            {{ t('tasks.planDag.gitBranch', { branch: run.git_branch }) }}
          </p>
          <p v-if="run.blocker_code" class="step-run-blocker">
            {{ t('tasks.planDag.blockerSummary', { code: run.blocker_code, detail: run.blocker_detail || '' }) }}
          </p>
          <ul v-if="run.review_comments.length" class="review-issues-list">
            <li v-for="(issue, idx) in run.review_comments" :key="idx">
              <NTag size="tiny" :type="issue.severity === 'critical' || issue.severity === 'major' ? 'error' : 'warning'">
                {{ issue.severity }}
              </NTag>
              <span v-if="issue.file" class="issue-file">{{ issue.file }}{{ issue.line ? `:${issue.line}` : '' }}</span>
              <span>{{ issue.comment }}</span>
            </li>
          </ul>
        </article>
      </div>
    </div>
  </section>
</template>

<style scoped>
.plan-dag-card {
  margin: 12px 0;
  padding: 14px 16px;
  border-radius: 12px;
  border: 1px solid var(--d2-border-subtle, #e5e7eb);
  background: var(--d2-surface-card, #ffffff);
  display: flex;
  flex-direction: column;
  gap: 12px;
}

.plan-dag-header {
  display: flex;
  align-items: center;
  justify-content: space-between;
  gap: 10px;
  flex-wrap: wrap;
}

.plan-dag-title-group {
  display: flex;
  align-items: center;
  gap: 8px;
  flex-wrap: wrap;
}

.plan-dag-title-group h4 {
  margin: 0;
  font-size: 14px;
  font-weight: 600;
}

.plan-wake-pill {
  font-size: 12px;
  padding: 2px 8px;
  border-radius: 999px;
  background: var(--d2-surface-muted, #f3f4f6);
  color: var(--d2-text-secondary, #4b5563);
}

.plan-version-switcher {
  display: flex;
  align-items: center;
  gap: 6px;
  flex-wrap: wrap;
}

.version-pill {
  border: 1px solid var(--d2-border-subtle, #d1d5db);
  background: transparent;
  border-radius: 999px;
  padding: 2px 10px;
  font-size: 12px;
  cursor: pointer;
  color: inherit;
}

.version-pill.active {
  background: var(--d2-accent-subtle, #eef2ff);
  border-color: var(--d2-accent, #4f46e5);
  color: var(--d2-accent, #4f46e5);
  font-weight: 600;
}

.plan-dag-error {
  margin: 0;
  color: #dc2626;
  font-size: 12px;
}

.plan-version-meta {
  display: flex;
  flex-direction: column;
  gap: 6px;
}

.plan-summary {
  margin: 0;
  font-size: 13px;
  line-height: 1.5;
}

.plan-reason {
  margin: 0;
  font-size: 12px;
  color: var(--d2-text-secondary, #6b7280);
}

.plan-diff-strip {
  display: flex;
  gap: 6px;
  flex-wrap: wrap;
}

.dag-stage-grid {
  display: flex;
  gap: 12px;
  overflow-x: auto;
  padding-bottom: 4px;
}

.dag-column {
  min-width: 196px;
  flex: 1 0 196px;
  display: flex;
  flex-direction: column;
  gap: 8px;
}

.dag-column-head {
  font-size: 11px;
  font-weight: 600;
  color: var(--d2-text-secondary, #6b7280);
  text-transform: uppercase;
}

.dag-node {
  padding: 10px 12px;
  border-radius: 10px;
  border: 1px solid var(--d2-border-subtle, #e5e7eb);
  background: var(--d2-surface-subtle, #f9fafb);
  display: flex;
  flex-direction: column;
  gap: 6px;
}

.dag-node.kind-employee_review {
  border-color: #c4b5fd;
}

.dag-node.kind-human_gate {
  border-color: #fdba74;
}

.dag-node.kind-planned_wave {
  border-style: dashed;
}

.dag-node-top {
  display: flex;
  align-items: flex-start;
  justify-content: space-between;
  gap: 6px;
}

.dag-node-title {
  font-size: 13px;
  font-weight: 600;
  line-height: 1.35;
}

.dag-node-meta {
  display: flex;
  align-items: center;
  gap: 6px;
  flex-wrap: wrap;
  font-size: 11px;
  color: var(--d2-text-secondary, #6b7280);
}

.dag-kind-badge,
.dag-arch-badge,
.dag-emp-badge {
  padding: 1px 6px;
  border-radius: 6px;
  background: var(--d2-surface-muted, #eceef2);
}

.dag-return-list {
  display: flex;
  flex-wrap: wrap;
  gap: 6px;
}

.dag-return-pill {
  font-size: 12px;
  padding: 3px 10px;
  border-radius: 999px;
  background: #fef2f2;
  color: #b91c1c;
  border: 1px dashed #fca5a5;
}

.step-runs-section h5 {
  margin: 0 0 8px;
  font-size: 13px;
  font-weight: 600;
}

.step-runs-list {
  display: flex;
  flex-direction: column;
  gap: 8px;
}

.step-run-item {
  padding: 10px 12px;
  border-radius: 8px;
  border: 1px solid var(--d2-border-subtle, #e5e7eb);
  display: flex;
  flex-direction: column;
  gap: 4px;
}

.step-run-head {
  display: flex;
  align-items: center;
  gap: 8px;
  flex-wrap: wrap;
  font-size: 12px;
}

.step-run-node {
  font-weight: 600;
}

.step-run-agent,
.step-run-time {
  color: var(--d2-text-secondary, #6b7280);
}

.step-run-summary,
.step-run-meta,
.step-run-blocker {
  margin: 0;
  font-size: 12px;
  line-height: 1.45;
}

.step-run-blocker {
  color: #b45309;
}

.review-issues-list {
  margin: 4px 0 0;
  padding-left: 16px;
  display: flex;
  flex-direction: column;
  gap: 4px;
  font-size: 12px;
}

.review-issues-list li {
  display: flex;
  align-items: center;
  gap: 6px;
  flex-wrap: wrap;
}

.issue-file {
  font-family: ui-monospace, SFMono-Regular, Menlo, monospace;
  font-size: 11px;
  color: var(--d2-text-secondary, #4b5563);
}
</style>
