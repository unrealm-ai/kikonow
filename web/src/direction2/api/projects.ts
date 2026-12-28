import { platformRequest, post } from './platform';
import type { AuthType, Page, PluginToolGrant } from './capabilities';
import type { TaskRecord } from './tasks';

export type ProjectStatus = 'active' | 'archived';
export type ProjectStatusFilter = ProjectStatus | 'all';
export type ProjectMemberAccessMode = 'workspace' | 'allowlist' | 'denylist';
export type ProjectToolPolicyMode = 'allow_all' | 'read_only' | 'allowlist' | 'denylist';
export type ProjectEffectivePluginStatus =
  | 'ready'
  | 'disabled'
  | 'plugin_disabled'
  | 'authorization_required'
  | 'authorization_blocked_by_policy'
  | 'all_tools_filtered_by_policy'
  | 'unprobed';

export interface ProjectMemberAccess {
  mode: ProjectMemberAccessMode;
  allow_user_ids: string[];
  deny_user_ids: string[];
  allow_channel_principals: boolean;
}

export interface ProjectToolPolicy {
  mode: ProjectToolPolicyMode;
  allowed_tools: string[];
  denied_tools: string[];
  require_explicit_authorization: boolean;
}

export interface ProjectExecutionPolicy {
  allow_handoff_within_project: boolean;
  require_human_confirmation_for_writes: boolean;
}

export interface ProjectPermissions {
  member_access: ProjectMemberAccess;
  tool_policy: ProjectToolPolicy;
  enforce_authorization_whitelist: boolean;
  allowed_authorization_ids: string[];
  execution_policy: ProjectExecutionPolicy;
}

export interface ProjectAgentSummary {
  agent_id: string;
  name: string;
  role: string;
  avatar: string;
  agent_enabled: boolean;
  enabled: boolean;
  created_at?: string;
}

export interface ProjectPluginDiscoveredTool {
  name: string;
  description?: string;
  schema_digest: string;
  read_only?: boolean;
}

export interface ProjectPluginSummary {
  plugin_id: string;
  plugin_name: string;
  plugin_scope?: 'workspace' | 'official';
  plugin_enabled: boolean;
  version_id: string;
  version_label?: string;
  auth_type: AuthType;
  authorization_id?: string | null;
  authorization_name?: string | null;
  authorization_valid?: boolean;
  tool_grants?: PluginToolGrant[] | null;
  discovered_tools?: ProjectPluginDiscoveredTool[];
  effective_tools: string[];
  effective_status: ProjectEffectivePluginStatus;
  enabled: boolean;
}

export interface ProjectSummary {
  id: string;
  workspace_id: string;
  name: string;
  description: string;
  status: ProjectStatus;
  version: number;
  can_manage: boolean;
  agent_count: number;
  plugin_count: number;
  task_count: number;
  permissions?: ProjectPermissions;
  created_by?: string;
  created_at: string;
  updated_at: string;
}

export interface ProjectEffectiveSummary {
  ready_plugin_count: number;
  total_plugin_count: number;
  effective_tool_count: number;
  enabled_agent_count: number;
}

export interface ProjectDetail extends ProjectSummary {
  permissions: ProjectPermissions;
  agents: ProjectAgentSummary[];
  plugins: ProjectPluginSummary[];
  effective_summary?: ProjectEffectiveSummary;
}

export interface ProjectListFilter {
  q?: string;
  status?: ProjectStatusFilter;
  agent_id?: string;
  page?: number;
  page_size?: number;
}

export interface ProjectPluginWriteInput {
  plugin_id: string;
  version_id?: string;
  authorization_id?: string | null;
  tool_grants?: PluginToolGrant[] | null;
  enabled: boolean;
}

export interface CreateProjectInput {
  name: string;
  description?: string;
  permissions?: ProjectPermissions;
  agent_ids?: string[];
  plugins?: ProjectPluginWriteInput[];
}

export interface UpdateProjectInput {
  version: number;
  name?: string;
  description?: string;
  status?: ProjectStatus;
  permissions?: ProjectPermissions;
}

export interface ReplaceProjectAgentsInput {
  version: number;
  agents: { agent_id: string; enabled: boolean }[];
}

export interface ReplaceProjectPluginsInput {
  version: number;
  plugins: ProjectPluginWriteInput[];
}

export interface CreateProjectTaskInput {
  title: string;
  goal: string;
  agent_id: string;
  needs_acceptance?: boolean;
}

export function defaultProjectPermissions(): ProjectPermissions {
  return {
    member_access: {
      mode: 'workspace',
      allow_user_ids: [],
      deny_user_ids: [],
      allow_channel_principals: true,
    },
    tool_policy: {
      mode: 'allow_all',
      allowed_tools: [],
      denied_tools: [],
      require_explicit_authorization: false,
    },
    enforce_authorization_whitelist: false,
    allowed_authorization_ids: [],
    execution_policy: {
      allow_handoff_within_project: true,
      require_human_confirmation_for_writes: false,
    },
  };
}

export function normalizeProjectPermissions(raw?: Partial<ProjectPermissions> | null): ProjectPermissions {
  const defaults = defaultProjectPermissions();
  return {
    member_access: {
      mode: raw?.member_access?.mode ?? defaults.member_access.mode,
      allow_user_ids: [...(raw?.member_access?.allow_user_ids ?? [])],
      deny_user_ids: [...(raw?.member_access?.deny_user_ids ?? [])],
      allow_channel_principals: raw?.member_access?.allow_channel_principals ?? defaults.member_access.allow_channel_principals,
    },
    tool_policy: {
      mode: raw?.tool_policy?.mode ?? defaults.tool_policy.mode,
      allowed_tools: [...(raw?.tool_policy?.allowed_tools ?? [])],
      denied_tools: [...(raw?.tool_policy?.denied_tools ?? [])],
      require_explicit_authorization:
        raw?.tool_policy?.require_explicit_authorization ?? defaults.tool_policy.require_explicit_authorization,
    },
    enforce_authorization_whitelist: raw?.enforce_authorization_whitelist ?? defaults.enforce_authorization_whitelist,
    allowed_authorization_ids: [...(raw?.allowed_authorization_ids ?? [])],
    execution_policy: {
      allow_handoff_within_project:
        raw?.execution_policy?.allow_handoff_within_project ?? defaults.execution_policy.allow_handoff_within_project,
      require_human_confirmation_for_writes:
        raw?.execution_policy?.require_human_confirmation_for_writes ??
        defaults.execution_policy.require_human_confirmation_for_writes,
    },
  };
}

const base = (workspace: string) => `/workspaces/${encodeURIComponent(workspace)}/projects`;
const itemPath = (workspace: string, projectId: string) => `${base(workspace)}/${encodeURIComponent(projectId)}`;
const signalOpt = (signal?: AbortSignal): RequestInit => (signal ? { signal } : {});

export const projectsApi = {
  list(workspace: string, filter: ProjectListFilter = {}, signal?: AbortSignal): Promise<Page<ProjectSummary>> {
    const params = new URLSearchParams();
    if (filter.q?.trim()) params.set('q', filter.q.trim());
    if (filter.status) params.set('status', filter.status);
    if (filter.agent_id) params.set('agent_id', filter.agent_id);
    params.set('page', String(filter.page ?? 1));
    params.set('page_size', String(filter.page_size ?? 50));
    return platformRequest<Page<ProjectSummary>>(`${base(workspace)}?${params.toString()}`, signalOpt(signal));
  },
  create(workspace: string, body: CreateProjectInput, signal?: AbortSignal): Promise<ProjectDetail> {
    return platformRequest<ProjectDetail>(base(workspace), { ...post(body), ...signalOpt(signal) });
  },
  get(workspace: string, projectId: string, signal?: AbortSignal): Promise<ProjectDetail> {
    return platformRequest<ProjectDetail>(itemPath(workspace, projectId), signalOpt(signal));
  },
  update(workspace: string, projectId: string, body: UpdateProjectInput, signal?: AbortSignal): Promise<ProjectDetail> {
    return platformRequest<ProjectDetail>(itemPath(workspace, projectId), {
      method: 'PATCH',
      body: JSON.stringify(body),
      ...signalOpt(signal),
    });
  },
  replaceAgents(
    workspace: string,
    projectId: string,
    body: ReplaceProjectAgentsInput,
    signal?: AbortSignal,
  ): Promise<ProjectDetail> {
    return platformRequest<ProjectDetail>(`${itemPath(workspace, projectId)}/agents`, {
      method: 'PUT',
      body: JSON.stringify(body),
      ...signalOpt(signal),
    });
  },
  replacePlugins(
    workspace: string,
    projectId: string,
    body: ReplaceProjectPluginsInput,
    signal?: AbortSignal,
  ): Promise<ProjectDetail> {
    return platformRequest<ProjectDetail>(`${itemPath(workspace, projectId)}/plugins`, {
      method: 'PUT',
      body: JSON.stringify(body),
      ...signalOpt(signal),
    });
  },
  createTask(
    workspace: string,
    projectId: string,
    body: CreateProjectTaskInput,
    idempotencyKey: string,
    signal?: AbortSignal,
  ): Promise<TaskRecord> {
    return platformRequest<TaskRecord>(`${itemPath(workspace, projectId)}/tasks`, {
      ...post(body),
      headers: { 'Idempotency-Key': idempotencyKey },
      ...signalOpt(signal),
    });
  },
};
