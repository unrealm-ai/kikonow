export type Capability = 'read' | 'create' | 'count-lines' | 'window';

export interface Grant {
  grant_id: string;
  device_id: string;
  workspace_id: string;
  workspace_name: string;
  owner_name: string;
  agent_id?: string;
  agent_name?: string;
  mode: 'single' | 'any';
  capabilities: Capability[];
  expires_at: string;
}

export interface Operation {
  operation_id: string;
  tool: string;
  arguments: Record<string, string>;
  expires_at: string;
}

export type Result = Record<string, unknown>;
export type Status = 'succeeded' | 'failed' | 'cancelled' | 'unknown';

// Only stable, non-sensitive codes may cross the process boundary.
export class DeviceError extends Error {
  constructor(readonly code: string, readonly status?: number, readonly requestId?: string) {
    super(code);
  }
}

export interface Executor {
  readonly capabilities: readonly Capability[];
  validateLedgerLocation(directory: string): void;
  validate(operation: Operation): void;
  execute(operation: Operation, signal: AbortSignal): Promise<Result>;
  close(): void | Promise<void>;
}

export type SessionEvent =
  | { event: 'pairing'; user_code: string; expires_at: string }
  | { event: 'online'; grant: Grant }
  | { event: 'reconnecting'; attempt: number }
  | { event: 'executing'; operation_id: string; tool: string }
  | { event: 'operation_finished'; operation_id: string; status: Status; error_code?: string };

export interface SessionOptions {
  server: string;
  name: string;
  agentId?: string;
  stateDir: string;
  executor: Executor;
  signal: AbortSignal;
  onEvent(event: SessionEvent): void;
  confirm(grant: Grant, signal: AbortSignal): Promise<boolean>;
}
