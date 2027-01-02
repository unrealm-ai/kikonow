import { availableParallelism, release, totalmem } from 'node:os';
import { DeviceError, type Capability, type Grant, type Operation, type Result, type SessionOptions } from './types.js';

export function isUUID(value: unknown): value is string {
  return typeof value === 'string' && /^[0-9a-f]{8}-(?:[0-9a-f]{4}-){3}[0-9a-f]{12}$/i.test(value);
}

export function isObject(value: unknown): value is Record<string, unknown> {
  return value !== null && typeof value === 'object' && !Array.isArray(value);
}

export function validTime(value: unknown): value is string {
  // Go deadlines keep the backend's local UTC offset. Reject invalid calendar
  // dates too, since Date.parse normalizes e.g. February 30 into March.
  if (typeof value !== 'string' ||
      !/^\d{4}-\d\d-\d\dT(?:[01]\d|2[0-3]):[0-5]\d:[0-5]\d(?:\.\d{1,9})?(?:Z|[+-](?:[01]\d|2[0-3]):[0-5]\d)$/.test(value) ||
      !Number.isFinite(Date.parse(value))) return false;
  const date = value.slice(0, 10);
  return new Date(date + 'T00:00:00Z').toISOString().slice(0, 10) === date;
}

function label(value: unknown, max = 256): value is string {
  return typeof value === 'string' && !!value.trim() && [...value].length <= max && !/[\p{Cc}\p{Cf}\p{Cs}]/u.test(value);
}

function capabilities(value: unknown): value is Capability[] {
  return Array.isArray(value) && value.length > 0 && value.length <= 4 && new Set(value).size === value.length &&
    value.every(v => ['read', 'create', 'count-lines', 'window'].includes(v));
}

export function pairingRequest(options: SessionOptions) {
  const { name, agentId, executor } = options;
  const os = process.platform === 'darwin' ? 'macos' : process.platform;
  const requested = [...executor.capabilities].sort();
  if (!label(name, 80) || (agentId !== undefined && !isUUID(agentId)) || !capabilities(requested) ||
      !['macos', 'linux'].includes(os) || (os !== 'macos' && requested.includes('window'))) {
    throw new DeviceError('invalid_policy');
  }
  return {
    name, agent_id: agentId?.toLowerCase(), capabilities: requested, protocol_version: 'v1',
    environment: {
      os, os_version: release(), arch: process.arch === 'x64' ? 'x86_64' : process.arch,
      cpu_count: availableParallelism(), memory_bytes: totalmem(), client_version: '1.0.0',
    },
  };
}

// Copy only the public fields. Exchange replies also contain the device credential.
export function validateGrant(value: unknown): Grant {
  if (!isObject(value) || !isUUID(value.grant_id) || !isUUID(value.device_id) || !isUUID(value.workspace_id) ||
      !label(value.workspace_name) || !label(value.owner_name) || !validTime(value.expires_at) ||
      !capabilities(value.capabilities) || (value.mode !== 'single' && value.mode !== 'any') ||
      (value.mode === 'single' ? !isUUID(value.agent_id) : value.agent_id !== undefined || value.agent_name !== undefined) ||
      (value.agent_name !== undefined && !label(value.agent_name))) throw new DeviceError('invalid_response');
  const grant: Grant = {
    grant_id: value.grant_id, device_id: value.device_id, workspace_id: value.workspace_id,
    workspace_name: value.workspace_name, owner_name: value.owner_name, mode: value.mode,
    capabilities: [...value.capabilities], expires_at: value.expires_at,
  };
  if (isUUID(value.agent_id)) grant.agent_id = value.agent_id.toLowerCase();
  if (typeof value.agent_name === 'string') grant.agent_name = value.agent_name;
  return grant;
}

export function parseOperation(value: unknown): Operation {
  if (!isObject(value) || value.kind !== 'operation' || !isUUID(value.operation_id) ||
      !validTime(value.expires_at) || typeof value.tool !== 'string' || !isObject(value.arguments) ||
      Object.values(value.arguments).some(v => typeof v !== 'string')) throw new DeviceError('invalid_response');
  return Object.freeze({
    operation_id: value.operation_id.toLowerCase(), tool: value.tool, expires_at: value.expires_at,
    arguments: Object.freeze(value.arguments as Record<string, string>),
  });
}

const tools = new Map<string, [Capability, string[]]>([
  ['device_read_text', ['read', ['path']]],
  ['device_create_text', ['create', ['path', 'text']]],
  ['device_run_action', ['count-lines', ['action', 'path']]],
  ['device_window_snapshot', ['window', []]],
  ['device_set_text', ['window', ['snapshot_id', 'element_id', 'text']]],
  ['device_press', ['window', ['snapshot_id', 'element_id']]],
]);

function hasKeys(value: object, keys: string[]): boolean {
  return Object.keys(value).length === keys.length && keys.every(k => Object.hasOwn(value, k));
}

function text(value: unknown, limit: number): value is string {
  return typeof value === 'string' && Buffer.byteLength(value) <= limit && !/[\0\p{Cs}]/u.test(value);
}

export function validateAction(op: Operation, allowed: readonly Capability[]): void {
  const spec = tools.get(op.tool);
  if (!spec || !allowed.includes(spec[0])) throw new DeviceError('permission_denied');
  const args = op.arguments;
  if (!isObject(args) || !hasKeys(args, spec[1]) || spec[1].some(k => typeof args[k] !== 'string') ||
      ('action' in args && args.action !== 'count-lines') ||
      ('text' in args && !text(args.text, op.tool === 'device_set_text' ? 4096 : 32768)) ||
      ['snapshot_id', 'element_id'].some(k => k in args && (!label(args[k], 128) || Buffer.byteLength(args[k]) > 128))) {
    throw new DeviceError('invalid_arguments');
  }
  if ('path' in args) {
    const parts = args.path.split('/');
    if (!text(args.path, 1024) || /[\\\p{Cc}\p{Cf}]/u.test(args.path) || parts.length > 32 ||
        parts.some(p => !p || p === '.' || p === '..' || Buffer.byteLength(p) > 255)) throw new DeviceError('unsafe_path');
  }
}

function validSnapshot(result: Result): boolean {
  if (!hasKeys(result, ['snapshot_id', 'elements']) || !result.snapshot_id || !text(result.snapshot_id, 128) ||
      !Array.isArray(result.elements) || result.elements.length > 32) return false;
  const seen = new Set<string>();
  for (const e of result.elements) {
    if (!isObject(e) || !hasKeys(e, ['element_id', 'label', 'role', 'actions', ...('value' in e ? ['value'] : [])]) ||
        !e.element_id || !text(e.element_id, 128) || seen.has(e.element_id) || !text(e.label, 4096) ||
        ('value' in e && !text(e.value, 4096)) || !Array.isArray(e.actions) || e.actions.length > 1 ||
        typeof e.role !== 'string' || !['AXButton', 'AXTextField', 'AXStaticText'].includes(e.role) ||
        (e.actions.length && !(e.role === 'AXButton' && e.actions[0] === 'press') &&
          !(e.role === 'AXTextField' && e.actions[0] === 'set_text'))) return false;
    seen.add(e.element_id);
  }
  return true;
}

// Validate a detached snapshot so later host mutations cannot change a retry.
export function checkedResult(op: Operation, raw: Result): Result {
  const result: unknown = structuredClone(raw);
  if (isObject(result)) {
    switch (op.tool) {
      case 'device_read_text':
        if (hasKeys(result, ['text', 'truncated']) && text(result.text, 32768) && typeof result.truncated === 'boolean') return result;
        break;
      case 'device_create_text':
        if (hasKeys(result, ['path', 'bytes']) && result.path === op.arguments.path &&
            result.bytes === Buffer.byteLength(op.arguments.text)) return result;
        break;
      case 'device_run_action':
        if (hasKeys(result, ['exit_code', 'line_count']) && result.exit_code === 0 && typeof result.line_count === 'number' &&
            Number.isInteger(result.line_count) && result.line_count >= 0 && result.line_count <= 16777216) return result;
        break;
      case 'device_window_snapshot':
        if (validSnapshot(result)) return result;
        break;
      case 'device_set_text':
      case 'device_press':
        if (hasKeys(result, ['ok']) && result.ok === true) return result;
        break;
    }
  }
  throw new DeviceError('outcome_unknown');
}
