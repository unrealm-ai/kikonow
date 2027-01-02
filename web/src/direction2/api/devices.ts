import { platformRequest, post } from './platform';
import { D2ApiError } from './client';
import { t } from '../i18n';

export type DeviceScope =
  | { kind: 'platform' }
  | { kind: 'owner'; workspaceId: string; workspaceName: string };
export const deviceStates = ['online', 'busy', 'offline', 'pending', 'error', 'revoked', 'expired'] as const;
export type DeviceStatus = typeof deviceStates[number];
const capabilities = ['read', 'create', 'count-lines', 'window'] as const;
export type DeviceCapability = typeof capabilities[number];

export interface PairingPreview {
  name: string;
  agent_id?: string;
  agent_name?: string;
  capabilities: DeviceCapability[];
  environment: {
    os: string;
    os_version: string;
    arch: string;
    cpu_count: number;
    memory_bytes: number;
    client_version: string;
  };
  expires_at: string;
}

export interface DeviceGrant {
  device_id: string;
  grant_id: string;
  workspace_id: string;
  workspace_name: string;
  owner_name: string;
  mode: 'single' | 'any';
  agent_id?: string;
  agent_name?: string;
  capabilities: DeviceCapability[];
  expires_at: string;
}

export interface Device extends DeviceGrant, PairingPreview {
  status: DeviceStatus;
  created_at: string;
  last_seen_at?: string;
  last_error?: string;
  last_tool?: string;
  last_operation_at?: string;
  operation_count: number;
}

export interface DeviceList {
  items: Device[];
  counts: Record<DeviceStatus | 'total', number>;
  total: number;
  page: number;
  page_size: number;
}

const workspace = (id: string) => `/workspaces/${encodeURIComponent(id)}`;
const bounded = (signal: AbortSignal) => AbortSignal.any([signal, AbortSignal.timeout(15_000)]);

// A proxy may return a different JSON shape with HTTP 200. Never authorize an
// incomplete preview or replace the last good list with an invalid snapshot.
function check(valid: unknown) {
  if (!valid) throw new D2ApiError(502, 'INVALID_JSON_RESPONSE', t('api.platform.invalidResponseFormat'));
}
function validPreview(item: PairingPreview) {
  return typeof item?.name === 'string' && item.name.trim() &&
    typeof item.environment?.os === 'string' && typeof item.environment.arch === 'string' &&
    Number.isFinite(Date.parse(item.expires_at)) &&
    Array.isArray(item.capabilities) && item.capabilities.length > 0 &&
    item.capabilities.every(cap => capabilities.includes(cap)) &&
    (item.agent_id === undefined || (typeof item.agent_id === 'string' && item.agent_id.length));
}
export const devicesApi = {
  async list(scope: DeviceScope, page: number, q: string, status: DeviceStatus | 'total', signal: AbortSignal) {
    const prefix = scope.kind === 'platform' ? '/platform' : workspace(scope.workspaceId);
    const query = new URLSearchParams({ page: String(page), page_size: '20' });
    if (q) query.set('q', q);
    if (status !== 'total') query.set('status', status);
    const data = await platformRequest<DeviceList>(`${prefix}/devices?${query}`, { signal: bounded(signal) });
    check(data?.page === page && data.page_size === 20 && Number.isInteger(data.total) && data.total >= 0 &&
      Number.isInteger(data.counts?.total) && deviceStates.every(s => Number.isInteger(data.counts[s])) &&
      Array.isArray(data.items) && data.items.every(item =>
        validPreview(item) && item.device_id && item.grant_id && deviceStates.includes(item.status) &&
        (item.mode === 'any' || (item.mode === 'single' && item.agent_id)) &&
        (scope.kind === 'platform' || item.workspace_id === scope.workspaceId)));
    return data;
  },
  async inspect(id: string, userCode: string, signal: AbortSignal) {
    const preview = await platformRequest<PairingPreview>(`${workspace(id)}/device-pairings/inspect`, {
      ...post({ user_code: userCode }), signal: bounded(signal)
    });
    check(validPreview(preview));
    return preview;
  },
  async authorize(id: string, userCode: string, agentId: string | undefined, signal: AbortSignal) {
    const grant = await platformRequest<DeviceGrant>(`${workspace(id)}/device-grants`, {
      ...post({ user_code: userCode, agent_id: agentId, bind_session: true }), signal: bounded(signal)
    });
    check(grant?.grant_id && grant.workspace_id === id && grant.agent_id === agentId &&
      grant.mode === (agentId ? 'single' : 'any'));
    return grant;
  },
  revoke(scope: DeviceScope, device: Device, signal: AbortSignal) {
    const path = scope.kind === 'platform'
      ? `/platform/devices/${encodeURIComponent(device.device_id)}/revoke`
      : `${workspace(scope.workspaceId)}/device-grants/${encodeURIComponent(device.grant_id)}/revoke`;
    return platformRequest<void>(path, { ...post({}), signal: bounded(signal) });
  },
};
