import { platformRequest } from './platform';

export type EventSourceKind = 'webhook' | 'github' | 'gitlab' | 'feishu' | 'dingtalk' | 'custom';
export type EventMatchOp = 'eq' | 'neq' | 'contains' | 'prefix' | 'exists';

export interface EventMatchRule {
  path: string;
  op: EventMatchOp;
  value?: string;
}

export interface WorkspaceEventRoute {
  id: string;
  workspace_id: string;
  name: string;
  source_kind: EventSourceKind;
  event_type: string;
  match_rules: EventMatchRule[];
  target_agent_id: string;
  target_agent_name?: string;
  prompt_template: string;
  has_secret: boolean;
  enabled: boolean;
  created_by?: string | null;
  created_at: string;
  updated_at: string;
}

export interface WorkspaceEventRouteCreate {
  name: string;
  source_kind: EventSourceKind;
  event_type?: string;
  match_rules?: EventMatchRule[];
  target_agent_id: string;
  prompt_template?: string;
  secret?: string;
  enabled?: boolean;
}

export interface WorkspaceEventRoutePatch {
  name?: string;
  source_kind?: EventSourceKind;
  event_type?: string;
  match_rules?: EventMatchRule[];
  target_agent_id?: string;
  prompt_template?: string;
  secret?: string;
  clear_secret?: boolean;
  enabled?: boolean;
}

export interface WorkspaceEventDelivery {
  id: string;
  workspace_id: string;
  route_id?: string | null;
  route_name?: string;
  external_event_id?: string;
  source_kind: string;
  event_type: string;
  payload: unknown;
  status: 'accepted' | 'matched' | 'unmatched' | 'failed';
  dispatched_session_id?: string | null;
  dispatched_input_id?: string | null;
  error_message?: string;
  received_at: string;
}

export const eventRoutesApi = {
  listRoutes(workspaceId: string, signal?: AbortSignal) {
    return platformRequest<{ items: WorkspaceEventRoute[] }>(
      `/workspaces/${workspaceId}/event-routes`,
      signal ? { signal } : {},
    );
  },
  createRoute(workspaceId: string, body: WorkspaceEventRouteCreate) {
    return platformRequest<WorkspaceEventRoute>(
      `/workspaces/${workspaceId}/event-routes`,
      { method: 'POST', body: JSON.stringify(body) },
    );
  },
  updateRoute(workspaceId: string, routeId: string, body: WorkspaceEventRoutePatch) {
    return platformRequest<WorkspaceEventRoute>(
      `/workspaces/${workspaceId}/event-routes/${routeId}`,
      { method: 'PATCH', body: JSON.stringify(body) },
    );
  },
  deleteRoute(workspaceId: string, routeId: string) {
    return platformRequest<{ deleted: boolean }>(
      `/workspaces/${workspaceId}/event-routes/${routeId}`,
      { method: 'DELETE' },
    );
  },
  listDeliveries(workspaceId: string, limit = 30, signal?: AbortSignal) {
    return platformRequest<{ items: WorkspaceEventDelivery[] }>(
      `/workspaces/${workspaceId}/event-deliveries?limit=${limit}`,
      signal ? { signal } : {},
    );
  },
};
