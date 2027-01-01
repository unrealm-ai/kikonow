import { platformRequest } from './platform';

export type ResourcePoolPolicyMode = 'all_workspace' | 'allowlist' | 'denylist';

export interface PluginToolCeiling {
  tool_names: string[];
  allow_workspace_connection: boolean;
}

export interface EmployeeSandboxPolicy {
  allow_ephemeral: boolean;
  allowed_persistent_sandbox_ids: string[];
  default_access_mode: 'rw' | 'ro';
}

export interface SeparationOfDutiesPolicy {
  require_review_before_plugins: string[];
  require_human_gate_before_plugins: string[];
  allowed_reviewer_ids: string[];
}

export interface EmployeeResourcePolicy {
  workspace_id: string;
  agent_id: string;
  skill_policy: ResourcePoolPolicyMode;
  skill_ids: string[];
  plugin_policy: ResourcePoolPolicyMode;
  plugin_tool_ceilings: Record<string, PluginToolCeiling>;
  sandbox_policy: EmployeeSandboxPolicy;
  separation_of_duties: SeparationOfDutiesPolicy;
  updated_by?: string | null;
  updated_at?: string | null;
}

export interface EmployeeResourcePolicyInput {
  skill_policy: ResourcePoolPolicyMode;
  skill_ids: string[];
  plugin_policy: ResourcePoolPolicyMode;
  plugin_tool_ceilings: Record<string, PluginToolCeiling>;
  sandbox_policy: EmployeeSandboxPolicy;
  separation_of_duties: SeparationOfDutiesPolicy;
}

export interface PoolSkillItem {
  id: string;
  version_id: string;
  name: string;
  description: string;
  scope: string;
}

export interface PoolPluginToolItem {
  name: string;
  schema_digest?: string;
  read_only?: boolean;
}

export interface PoolPluginItem {
  id: string;
  version_id: string;
  name: string;
  description: string;
  scope: string;
  connection_ready: boolean;
  requires_review_gate: boolean;
  requires_human_gate: boolean;
  tools: PoolPluginToolItem[];
}

export interface PoolSandboxItem {
  id: string;
  name: string;
  lifecycle_kind: 'ephemeral' | 'persistent';
  repo_kind: 'plain' | 'git';
  state: string;
}

export interface EmployeePoolCapabilities {
  agent_id: string;
  policy: EmployeeResourcePolicy;
  skills: PoolSkillItem[];
  plugins: PoolPluginItem[];
  sandboxes: PoolSandboxItem[];
}

export const resourcePolicyApi = {
  getPolicy(workspaceId: string, agentId: string, signal?: AbortSignal) {
    return platformRequest<EmployeeResourcePolicy>(
      `/workspaces/${workspaceId}/agents/${agentId}/resource-policy`,
      signal ? { signal } : {},
    );
  },
  putPolicy(workspaceId: string, agentId: string, body: EmployeeResourcePolicyInput) {
    return platformRequest<EmployeeResourcePolicy>(
      `/workspaces/${workspaceId}/agents/${agentId}/resource-policy`,
      {
        method: 'PUT',
        body: JSON.stringify(body),
      },
    );
  },
  listPoolCapabilities(workspaceId: string, agentId: string, signal?: AbortSignal) {
    return platformRequest<EmployeePoolCapabilities>(
      `/workspaces/${workspaceId}/agents/${agentId}/pool-capabilities`,
      signal ? { signal } : {},
    );
  },
};
