import { platformRequest } from './platform';
import type { SessionEvent } from './manager';

export type AdminSessionMode = 'chat' | 'task';
export type AdminSessionSource =
  | 'web'
  | 'web_group'
  | 'feishu'
  | 'dingtalk'
  | 'wecom'
  | 'trigger'
  | 'debug'
  | 'workspace_mcp'
  | 'task_space';
export type AdminSessionTurnStatus = 'running' | 'stopping' | 'completed' | 'failed' | 'canceled' | 'interrupted';
export type AdminSessionStatusFilter = 'running' | 'completed' | 'failed' | 'interrupted' | 'canceled' | 'error';

export interface AdminSessionSummary {
  id: string;
  workspace_id: string;
  workspace_name: string;
  agent_id: string;
  agent_name: string;
  conversation_id: string | null;
  task_id: string | null;
  task_space_id: string | null;
  mode: AdminSessionMode;
  source: AdminSessionSource;
  title: string;
  lifecycle: 'active' | 'archived';
  account_id: string | null;
  account_name: string;
  account_contact: string;
  harness: string;
  model_name: string;
  turn_count: number;
  input_count: number;
  latest_turn_status: AdminSessionTurnStatus | null;
  has_error: boolean;
  preview_input: string;
  preview_reply: string;
  created_at: string;
  last_activity_at: string;
}

export interface AdminRelatedSession {
  id: string;
  mode: AdminSessionMode;
  task_id: string | null;
  title: string;
  lifecycle: 'active' | 'archived';
  turn_count: number;
  latest_turn_status: AdminSessionTurnStatus | null;
  has_error: boolean;
  created_at: string;
  last_activity_at: string;
}

export interface AdminSessionTurn {
  id: string;
  input_id: string;
  turn_no: string;
  status: AdminSessionTurnStatus;
  result_summary: string | null;
  error: { code?: string; message?: string } | null;
  has_unknown_tool_results: boolean;
  started_at: string;
  finished_at: string | null;
}

export interface AdminSessionDetail {
  session: AdminSessionSummary;
  related_sessions: AdminRelatedSession[];
  turns: AdminSessionTurn[];
}

export interface AdminSessionPage {
  items: AdminSessionSummary[];
  next_cursor: string | null;
}

export interface AdminSessionEventsPage {
  items: SessionEvent[];
  next_cursor: string | null;
}

export const adminSessionsApi = {
  list: (query: URLSearchParams, signal?: AbortSignal) => {
    const qs = query.toString();
    return platformRequest<AdminSessionPage>(
      `/platform/sessions${qs ? `?${qs}` : ''}`,
      signal ? { signal } : {},
    );
  },
  get: (sessionId: string, signal?: AbortSignal) =>
    platformRequest<AdminSessionDetail>(
      `/platform/sessions/${encodeURIComponent(sessionId)}`,
      signal ? { signal } : {},
    ),
  events: (sessionId: string, query: URLSearchParams, signal?: AbortSignal) => {
    const qs = query.toString();
    return platformRequest<AdminSessionEventsPage>(
      `/platform/sessions/${encodeURIComponent(sessionId)}/events${qs ? `?${qs}` : ''}`,
      signal ? { signal } : {},
    );
  },
};
