import { platformRequest } from './platform';

export interface SandboxTemplate {
  id: string;
  workspace_id: string;
  name: string;
  description: string;
  image_ref: string;
  memory_mb: number;
  pids_limit: number;
  network_policy: 'private' | 'none';
  created_by?: string;
  created_at: string;
  updated_at: string;
}

export interface SandboxTemplateCreateInput {
  name: string;
  description?: string;
  image_ref?: string;
  memory_mb?: number;
  pids_limit?: number;
  network_policy?: 'private' | 'none';
}

export interface SandboxAttachment {
  id: string;
  workspace_id: string;
  sandbox_id: string;
  session_id: string;
  agent_id: string;
  agent_name?: string;
  access_mode: 'rw' | 'ro';
  isolation_mode: 'shared' | 'git_worktree' | 'dir_lock';
  worktree_rel_path?: string;
  worktree_branch?: string;
  write_scopes: string[];
  state: 'active' | 'released';
  created_at: string;
  released_at?: string;
}

export interface WorkspaceSandbox {
  id: string;
  workspace_id: string;
  name: string;
  pool_managed: boolean;
  ownership_kind: 'conversation' | 'session' | 'legacy_task' | 'workspace';
  lifecycle_kind: 'ephemeral' | 'persistent';
  repo_kind: 'plain' | 'git';
  template_id?: string;
  template_name?: string;
  sandbox_mode: 'process' | 'podman';
  state: 'preparing' | 'ready' | 'stopping' | 'stopped' | 'unknown';
  lifecycle: 'active' | 'archived' | 'destroyed';
  keep_alive: boolean;
  idle_ttl_seconds?: number;
  conversation_id?: string;
  session_id?: string;
  engine_id?: string;
  host_id?: string;
  active_attachments: number;
  attachments?: SandboxAttachment[];
  created_by?: string;
  created_at: string;
  destroyed_at?: string;
}

export interface WorkspaceSandboxCreateInput {
  name: string;
  lifecycle_kind: 'ephemeral' | 'persistent';
  repo_kind: 'plain' | 'git';
  template_id?: string | null;
  keep_alive?: boolean;
  idle_ttl_seconds?: number | null;
}

export interface WorkspaceSandboxUpdateInput {
  name?: string;
  repo_kind?: 'plain' | 'git';
  keep_alive?: boolean;
  idle_ttl_seconds?: number | null;
  clear_idle_ttl?: boolean;
}

export const sandboxesApi = {
  listTemplates(workspaceId: string, signal?: AbortSignal) {
    return platformRequest<{ items: SandboxTemplate[] }>(`/workspaces/${workspaceId}/sandbox-templates`, signal ? { signal } : {});
  },
  createTemplate(workspaceId: string, body: SandboxTemplateCreateInput) {
    return platformRequest<SandboxTemplate>(`/workspaces/${workspaceId}/sandbox-templates`, {
      method: 'POST',
      body: JSON.stringify(body),
    });
  },
  deleteTemplate(workspaceId: string, templateId: string) {
    return platformRequest<{ deleted: boolean }>(`/workspaces/${workspaceId}/sandbox-templates/${templateId}`, {
      method: 'DELETE',
    });
  },
  listSandboxes(workspaceId: string, includeAll = false, signal?: AbortSignal) {
    const query = includeAll ? '?include_all=1' : '';
    return platformRequest<{ items: WorkspaceSandbox[] }>(`/workspaces/${workspaceId}/sandboxes${query}`, signal ? { signal } : {});
  },
  createSandbox(workspaceId: string, body: WorkspaceSandboxCreateInput) {
    return platformRequest<WorkspaceSandbox>(`/workspaces/${workspaceId}/sandboxes`, {
      method: 'POST',
      body: JSON.stringify(body),
    });
  },
  getSandbox(workspaceId: string, sandboxId: string, signal?: AbortSignal) {
    return platformRequest<WorkspaceSandbox>(`/workspaces/${workspaceId}/sandboxes/${sandboxId}`, signal ? { signal } : {});
  },
  updateSandbox(workspaceId: string, sandboxId: string, body: WorkspaceSandboxUpdateInput) {
    return platformRequest<WorkspaceSandbox>(`/workspaces/${workspaceId}/sandboxes/${sandboxId}`, {
      method: 'PATCH',
      body: JSON.stringify(body),
    });
  },
  destroySandbox(workspaceId: string, sandboxId: string) {
    return platformRequest<WorkspaceSandbox>(`/workspaces/${workspaceId}/sandboxes/${sandboxId}/destroy`, {
      method: 'POST',
    });
  },
  releaseAttachment(workspaceId: string, sandboxId: string, attachmentId: string) {
    return platformRequest<SandboxAttachment>(
      `/workspaces/${workspaceId}/sandboxes/${sandboxId}/attachments/${attachmentId}/release`,
      { method: 'POST' },
    );
  },
};
