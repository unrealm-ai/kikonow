import { platformRequest } from './platform';

export type PlanNodeKind = 'swarm_agent' | 'employee_review' | 'human_gate' | 'planned_wave';
export type PlanNodeStatus =
  | 'pending'
  | 'ready'
  | 'running'
  | 'passed'
  | 'rejected'
  | 'blocked'
  | 'waiting_human'
  | 'skipped'
  | 'canceled';

export interface TaskPlanNode {
  id?: string;
  node_key: string;
  title: string;
  node_kind: PlanNodeKind;
  worker_archetype?: string;
  target_employee_id?: string | null;
  target_employee_name?: string;
  status: PlanNodeStatus;
  ordinal: number;
}

export interface TaskPlanEdge {
  from_node_key: string;
  to_node_key: string;
  edge_kind: 'depends_on' | 'reject_return';
}

export interface TaskPlanDiff {
  added_nodes: string[];
  removed_nodes: string[];
  changed_nodes: string[];
  added_edges: number;
  removed_edges: number;
}

export interface TaskPlanVersion {
  id: string;
  task_id: string;
  edition: number;
  plan_version: number;
  parent_version?: number | null;
  change_reason: string;
  summary: string;
  created_by_turn_id?: string | null;
  created_at: string;
  nodes: TaskPlanNode[];
  edges: TaskPlanEdge[];
  diff?: TaskPlanDiff | null;
}

export interface ReviewIssue {
  file?: string;
  line?: number;
  severity: 'critical' | 'major' | 'minor' | 'info' | string;
  comment: string;
}

export interface TaskStepRun {
  id: string;
  workspace_id: string;
  task_id: string;
  edition: number;
  plan_version: number;
  node_key: string;
  attempt: number;
  session_role: 'swarm_worker' | 'reviewer';
  worker_archetype?: string;
  agent_id: string;
  agent_name?: string;
  session_id?: string | null;
  sandbox_id?: string | null;
  sandbox_attachment_id?: string | null;
  capability_lease_id?: string | null;
  batch_id?: string | null;
  status: 'running' | 'passed' | 'rejected' | 'blocked' | 'failed' | 'canceled';
  output_summary?: string;
  output_artifacts: string[];
  git_branch?: string;
  git_commit?: string;
  blocker_code?: string;
  blocker_detail?: string;
  review_verdict?: '' | 'approved' | 'rejected';
  review_comments: ReviewIssue[];
  human_request_id?: string | null;
  started_at: string;
  finished_at?: string | null;
}

export interface TaskPlanDetail {
  task_id: string;
  edition: number;
  auto_wake_count: number;
  auto_wake_budget: number;
  current_version?: TaskPlanVersion | null;
  versions: TaskPlanVersion[];
  step_runs: TaskStepRun[];
}

export const taskPlanApi = {
  get(workspaceId: string, taskId: string, signal?: AbortSignal) {
    return platformRequest<TaskPlanDetail>(
      `/workspaces/${workspaceId}/tasks/${taskId}/plan`,
      signal ? { signal } : {},
    );
  },
};
