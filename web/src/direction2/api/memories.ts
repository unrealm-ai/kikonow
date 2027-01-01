import { platformRequest } from './platform';

export type MemoryKind = 'episodic' | 'org' | 'task_card';

export interface EmployeeMemory {
  id: string;
  workspace_id: string;
  agent_id: string;
  memory_kind: MemoryKind;
  subject_key?: string;
  title: string;
  content: string;
  structured_facts?: Record<string, unknown>;
  source_ref?: Record<string, unknown>;
  confidence: number;
  valid_until?: string | null;
  created_by?: string | null;
  created_at: string;
  updated_at: string;
}

export interface RememberMemoryInput {
  memory_kind: MemoryKind;
  subject_key?: string;
  title: string;
  content: string;
  confidence?: number;
  ttl_hours?: number;
}

export interface TaskMemoryRecord {
  task_id: string;
  title: string;
  edition: number;
  state: string;
  requirements?: string;
  result?: string;
  latest_plan_version: number;
  plan_summary?: string;
  review_verdict?: string;
  review_summary?: string;
  updated_at: string;
}

export interface OrgPersonItem {
  binding_id: string;
  provider: string;
  user_id: string;
  display_name: string;
  department_ids: string[];
  direct_manager_id?: string | null;
  direct_manager_name?: string;
  aliases: string[];
}

export interface OrgDepartmentItem {
  binding_id: string;
  provider: string;
  department_id: string;
  display_name: string;
  parent_id?: string;
  leader_ids: string[];
  leader_names: string[];
}

export interface OrgEmployeeItem {
  agent_id: string;
  name: string;
  role: string;
  enabled: boolean;
}

export interface OrgLookupResult {
  people: OrgPersonItem[];
  departments: OrgDepartmentItem[];
  employees: OrgEmployeeItem[];
}

export const memoriesApi = {
  list(workspaceId: string, agentId: string, params: { q?: string; kind?: string; limit?: number } = {}, signal?: AbortSignal) {
    const query = new URLSearchParams();
    if (params.q) query.set('q', params.q);
    if (params.kind) query.set('kind', params.kind);
    if (params.limit) query.set('limit', String(params.limit));
    const suffix = query.toString() ? `?${query.toString()}` : '';
    return platformRequest<{ items: EmployeeMemory[] }>(
      `/workspaces/${workspaceId}/agents/${agentId}/memories${suffix}`,
      signal ? { signal } : {},
    );
  },
  upsert(workspaceId: string, agentId: string, body: RememberMemoryInput) {
    return platformRequest<EmployeeMemory>(
      `/workspaces/${workspaceId}/agents/${agentId}/memories`,
      {
        method: 'POST',
        body: JSON.stringify(body),
      },
    );
  },
  remove(workspaceId: string, agentId: string, memoryId: string) {
    return platformRequest<{ deleted: boolean }>(
      `/workspaces/${workspaceId}/agents/${agentId}/memories/${memoryId}`,
      { method: 'DELETE' },
    );
  },
  recallTasks(workspaceId: string, agentId: string, q = '', signal?: AbortSignal) {
    const suffix = q ? `?q=${encodeURIComponent(q)}` : '';
    return platformRequest<{ items: TaskMemoryRecord[] }>(
      `/workspaces/${workspaceId}/agents/${agentId}/memory-tasks${suffix}`,
      signal ? { signal } : {},
    );
  },
  orgLookup(workspaceId: string, agentId: string, q = '', signal?: AbortSignal) {
    const suffix = q ? `?q=${encodeURIComponent(q)}` : '';
    return platformRequest<OrgLookupResult>(
      `/workspaces/${workspaceId}/agents/${agentId}/org-lookup${suffix}`,
      signal ? { signal } : {},
    );
  },
};
