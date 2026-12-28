import { t } from '../i18n';
import { platformRequest, post } from './platform';
import type { FeishuBinding, FeishuConfiguration } from './feishu';
export type ChannelProvider = 'feishu' | 'dingtalk' | 'wecom';
export const channelLabels: Record<ChannelProvider, string> = { get feishu() { return t('common.channel.feishu'); }, get dingtalk() { return t('common.channel.dingtalk'); }, get wecom() { return t('common.channel.wecom'); } };
const path = (w: string, a: string, provider: ChannelProvider) => `/workspaces/${encodeURIComponent(w)}/agents/${encodeURIComponent(a)}/channels/${provider}`;
export const channelsApi = {
  get: (w: string, a: string, provider: ChannelProvider, signal: AbortSignal) => platformRequest<FeishuBinding>(path(w, a, provider), { signal }),
  rebindImpact: (w: string, a: string, provider: ChannelProvider, signal: AbortSignal) => platformRequest<FeishuBinding>(`${path(w, a, provider)}?include_rebind_impact=true`, { signal }),
  save: (w: string, a: string, provider: ChannelProvider, body: Pick<FeishuConfiguration, 'version'|'app_id'|'app_secret'|'enabled'> & { test_receipt?: string; confirmed_impact?: boolean }, signal: AbortSignal) => platformRequest<FeishuBinding>(path(w, a, provider), { method: 'PUT', body: JSON.stringify(body), signal })
};

export interface WorkspaceSuperAgentInfo {
  agent_id?: string | undefined;
  name?: string | undefined;
  avatar?: string | undefined;
  ready: boolean;
  pending?: boolean | undefined;
}

export interface WorkspaceChannelSummary {
  provider: ChannelProvider;
  enabled: boolean;
  configured: boolean;
  connected: boolean;
  applied_status?: string | undefined;
  applied_error?: string | undefined;
  status?: string | undefined;
  app_id?: string | undefined;
  error_code?: string | undefined;
  config_revision?: number | undefined;
  updated_at?: string | undefined;
}

export interface WorkspaceChannelsResponse {
  super_agent: WorkspaceSuperAgentInfo;
  can_manage: boolean;
  channels: WorkspaceChannelSummary[];
  legacy_agent_binding_count: number;
}

export interface EnsureSuperAgentResponse {
  agent_id: string;
  name: string;
  created: boolean;
}

export interface WorkspaceChannelCredentialTest {
  credential_status: 'verified' | 'format_only';
  receipt?: string;
  tested_at: string;
  expires_at?: string;
}

const wsBase = (w: string) => `/workspaces/${encodeURIComponent(w)}`;
const wsChannelPath = (w: string, provider: ChannelProvider) => `${wsBase(w)}/channels/${provider}`;
const optSignal = (signal?: AbortSignal): RequestInit => (signal ? { signal } : {});

export const workspaceChannelsApi = {
  list: (w: string, signal?: AbortSignal) =>
    platformRequest<WorkspaceChannelsResponse>(`${wsBase(w)}/channels`, optSignal(signal)),
  ensureSuperAgent: (w: string, signal?: AbortSignal) =>
    platformRequest<EnsureSuperAgentResponse>(`${wsBase(w)}/super-agent/ensure`, { ...post({}), ...optSignal(signal) }),
  get: (w: string, provider: ChannelProvider, signal?: AbortSignal, includeRebindImpact = false) =>
    platformRequest<FeishuBinding>(
      `${wsChannelPath(w, provider)}${includeRebindImpact ? '?include_rebind_impact=true' : ''}`,
      optSignal(signal),
    ),
  save: (
    w: string,
    provider: ChannelProvider,
    body: Pick<FeishuConfiguration, 'version' | 'app_id' | 'app_secret' | 'enabled'> & {
      test_receipt?: string;
      confirmed_impact?: boolean;
    },
    signal?: AbortSignal,
  ) =>
    platformRequest<FeishuBinding>(wsChannelPath(w, provider), {
      method: 'PUT',
      body: JSON.stringify(body),
      ...optSignal(signal),
    }),
  testConnection: (
    w: string,
    provider: ChannelProvider,
    body: { version: number; app_id: string; app_secret: string },
    signal?: AbortSignal,
  ) =>
    platformRequest<WorkspaceChannelCredentialTest>(`${wsChannelPath(w, provider)}/test-connection`, {
      ...post(body),
      ...optSignal(signal),
    }),
};
