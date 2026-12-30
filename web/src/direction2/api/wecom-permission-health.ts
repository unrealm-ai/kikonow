import { platformRequest } from './platform';
export const wecomPermissionCapabilities = ['groups','messages','contacts','documents','meetings','calendar','todos'] as const;
export type WecomPermissionCapability = typeof wecomPermissionCapabilities[number];
export type WecomPermissionStatus = 'not_checked'|'available'|'expired'|'denied'|'unsupported'|'authentication_failed'|'unavailable';
export interface WecomPermissionResult { status: WecomPermissionStatus; provider_error_code?: number; checked_at?: string; last_check_failed_at?: string }
export interface WecomPermissionHealth {
  binding_id: string; connection_generation: number; config_revision: number; checking: boolean;
  results: Partial<Record<WecomPermissionCapability, WecomPermissionResult>>;
}
export function readWecomPermissionHealth(w:string,a:string,signal:AbortSignal,refresh=false) {
  const path = `/workspaces/${encodeURIComponent(w)}/agents/${encodeURIComponent(a)}/channels/wecom/permission-health`;
  return platformRequest<WecomPermissionHealth>(path,refresh?{method:'POST',body:'{}',signal}:{signal});
}
