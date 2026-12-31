import { t } from '../i18n';
import { platformRequest, post } from './platform';
import type { ExecutionEngine, ModelProtocol } from '../types';

export type EmployeeHarness = ExecutionEngine;
const harnessOptions = [{label:"Pi",value:"pi"},{label:"Codex",value:"codex"},{label:"Claude Code",value:"claude_code"}] as const;
export const isEmployeeHarness = (value: unknown): value is EmployeeHarness => harnessOptions.some(option => option.value === value);
export const harnessLabel = (h?: EmployeeHarness) => harnessOptions.find(o => o.value === h)?.label ?? "Pi";

export interface CodexReasoning {options: string[]; default: string; configured_default?: string}
export const effectiveCodexDefault = (catalog: CodexReasoning) => catalog.configured_default || catalog.default;
export const codexEffortOptions = (catalog: CodexReasoning) => [
  {label: t('api.models.codexDefaultEffort', { name: effectiveCodexDefault(catalog) }), value:''},
  ...catalog.options.map(value => ({label:value,value}))
];

export const piThinkingLevels = ['off', 'minimal', 'low', 'medium', 'high', 'xhigh', 'max'] as const;
export type PiThinkingLevel = typeof piThinkingLevels[number];
export const isPiThinkingLevel = (value: string): value is PiThinkingLevel =>
  (piThinkingLevels as readonly string[]).includes(value);
export const piEffortOptions = () => [
  { label: t('api.models.piDefaultEffort'), value: '' },
  { label: t('api.models.piEffortOff'), value: 'off' },
  { label: t('api.models.piEffortMinimal'), value: 'minimal' },
  { label: t('api.models.piEffortLow'), value: 'low' },
  { label: t('api.models.piEffortMedium'), value: 'medium' },
  { label: t('api.models.piEffortHigh'), value: 'high' },
  { label: t('api.models.piEffortXhigh'), value: 'xhigh' },
  { label: t('api.models.piEffortMax'), value: 'max' },
];

export const claudeCodeThinkingLevels = ['low', 'medium', 'high', 'xhigh', 'max'] as const;
export type ClaudeCodeThinkingLevel = typeof claudeCodeThinkingLevels[number];
export const isClaudeCodeThinkingLevel = (value: string): value is ClaudeCodeThinkingLevel =>
  (claudeCodeThinkingLevels as readonly string[]).includes(value);

export const apiCodexThinkingLevels = ['low', 'medium', 'high', 'xhigh'] as const;
export type ApiCodexThinkingLevel = typeof apiCodexThinkingLevels[number];
export const isApiCodexThinkingLevel = (value: string): value is ApiCodexThinkingLevel =>
  (apiCodexThinkingLevels as readonly string[]).includes(value);

export const isHarnessReasoningEffort = (harness: EmployeeHarness, value: string): boolean => {
  if (harness === 'claude_code') return isClaudeCodeThinkingLevel(value);
  if (harness === 'codex') return isApiCodexThinkingLevel(value);
  return isPiThinkingLevel(value);
};

export const harnessEffortOptions = (harness: EmployeeHarness) => {
  if (harness === 'claude_code') {
    return [
      { label: t('api.models.claudeCodeDefaultEffort'), value: '' },
      { label: t('api.models.piEffortLow'), value: 'low' },
      { label: t('api.models.piEffortMedium'), value: 'medium' },
      { label: t('api.models.piEffortHigh'), value: 'high' },
      { label: t('api.models.piEffortXhigh'), value: 'xhigh' },
      { label: t('api.models.piEffortMax'), value: 'max' },
    ];
  }
  if (harness === 'codex') {
    return [
      { label: t('api.models.apiCodexDefaultEffort'), value: '' },
      { label: t('api.models.piEffortLow'), value: 'low' },
      { label: t('api.models.piEffortMedium'), value: 'medium' },
      { label: t('api.models.piEffortHigh'), value: 'high' },
      { label: t('api.models.piEffortXhigh'), value: 'xhigh' },
    ];
  }
  return piEffortOptions();
};

export interface ModelPrices {
  input: string; output: string; cache_read: string | null; cache_write: string | null;
}
export interface ModelProfile {
  id: string; name: string; description: string; protocol: ModelProtocol;
  base_url: string; model_id: string; version: number; has_key: boolean;
  vision_status: 'passed' | 'unsupported' | 'unknown'; enabled: boolean;
  is_default: boolean; tested_at: string; validated?: boolean; codex_reasoning?: CodexReasoning;
}
export type ModelChoice = (ModelProfile & {source?: 'workspace'; prices?: undefined}) | {
  id: string; name: string; protocol: ModelProtocol; source: 'platform';
  enabled: boolean; validated: boolean; is_default: boolean; prices: ModelPrices;
};
export const modelProtocols = [
  { label: 'Chat Completions', value: 'chat_completions' },
  { label: 'OpenAI Responses', value: 'openai_responses' },
  { label: 'Anthropic Messages', value: 'anthropic_messages' },
  { get label() { return t('api.models.localCodex'); }, value: 'codex_local' }
] satisfies {label:string;value:ModelProtocol}[];
export const modelProtocolLabel = (protocol: ModelProtocol) => modelProtocols.find(p => p.value === protocol)?.label ?? protocol;
export const defaultEmployeeHarness = (protocol?: ModelProtocol): EmployeeHarness => protocol === 'codex_local' ? 'codex' : 'pi';
export function supportsEmployeeHarness(protocol: ModelProtocol, harness: string): boolean {
  if (harness === 'claude_code') return protocol === 'anthropic_messages';
  return protocol === 'openai_responses' ? harness === 'pi' || harness === 'codex' : harness === defaultEmployeeHarness(protocol);
}
export const employeeHarnessOptions = (protocol: ModelProtocol, source?: ModelChoice["source"], hasKey = false) => harnessOptions.filter(o=>supportsEmployeeHarness(protocol,o.value) && (o.value !== "claude_code" || (source === "platform" || hasKey)));
export const canRunModel = (m: ModelChoice, harness?: EmployeeHarness) =>
  m.enabled && !!m.validated && (!harness || employeeHarnessOptions(m.protocol, m.source, m.source !== "platform" && m.has_key).some(o => o.value === harness));
export const isPiEmployeeModel = (m: { protocol: ModelProtocol }) => supportsEmployeeHarness(m.protocol,'pi');
export function preferredPiModel(models: ModelChoice[]): ModelChoice | undefined {
  const eligible = models.filter(m => isPiEmployeeModel(m) && canRunModel(m));
  return eligible.find(m => m.is_default) ?? eligible[0];
}
export const choiceValue = (m: ModelChoice) => `${m.source ?? 'workspace'}:${m.id}`;
export function modelSelection(value: string) {
  const [source, id] = value.split(':');
  return source === 'platform' ? { platform_model_id: id! } : { model_profile_id: id! };
}
export function modelOptions(models: ModelChoice[], harness?: EmployeeHarness) {
  return (['platform', 'workspace'] as const).flatMap(source => {
    const children = models.filter(m => (m.source ?? 'workspace') === source && (!harness || employeeHarnessOptions(m.protocol,m.source,m.source !== "platform" && m.has_key).some(o => o.value === harness))).map(m => ({
      label: `${m.name}${m.protocol === 'codex_local' ? t('api.models.localCodexSuffix') : ''}${m.is_default ? t('api.models.defaultSuffix') : ''}${m.prices && m.protocol !== 'codex_local' ? t('api.models.priceSuffix', { input: m.prices.input, output: m.prices.output }) : ''}`,
      value: choiceValue(m), disabled: !canRunModel(m)
    }));
    return children.length ? [{ type: 'group' as const, key: source, label: source === 'platform' ? t('api.models.groupPlatform') : t('api.models.groupWorkspace'), children }] : [];
  });
}
export interface ModelConfiguration {
  name: string; description: string; protocol: ModelProtocol;
  base_url?: string; model_id: string; api_key?: string;
}
export interface ModelCaseResult {
  status: 'passed' | 'failed' | 'unsupported' | 'unknown';
  output: string; issue?: string; duration_ms: number; http_status?: number;
}
export interface ModelTestResult {
  receipt: string; expires_at: string; text: ModelCaseResult; image: ModelCaseResult; codex_reasoning?: CodexReasoning;
}
const base = (workspace: string) => `/workspaces/${encodeURIComponent(workspace)}/model-profiles`;
const resource = (workspace: string, id: string) => `${base(workspace)}/${encodeURIComponent(id)}`;
export interface LocalCodexModel { id: string; is_default?: boolean; reasoning?: CodexReasoning }
export const modelProfilesApi = {
  discoverLocalCodex: (workspace: string, signal: AbortSignal) =>
    platformRequest<{items: LocalCodexModel[]}>(`${base(workspace)}/local-codex/discover`, { ...post({}), signal: AbortSignal.any([signal, AbortSignal.timeout(45000)]) }),
  saveDiscoveredCodex: (workspace: string, model: { model_id: string; name: string; description: string; codex_default_effort?: string }) =>
    platformRequest<ModelProfile>(`${base(workspace)}/local-codex`, { ...post(model), signal: AbortSignal.timeout(55000) }),
  choices: (workspace: string, page = 1, signal?: AbortSignal) => platformRequest<{ items: ModelChoice[]; total: number; page: number; page_size: number }>(
    `${base(workspace)}?include_platform=true&page=${page}&page_size=20`, signal ? { signal } : {}
  ),
  list: (workspace: string, page = 1, signal?: AbortSignal) => platformRequest<{ items: ModelProfile[]; total: number; page: number; page_size: number; developer_mode_enabled?: boolean }>(`${base(workspace)}?page=${page}&page_size=20`, { ...(signal ? { signal } : {}) }),
  test: (workspace: string, config: ModelConfiguration, existing?: { id: string; version: number }, signal?: AbortSignal) => platformRequest<ModelTestResult>(`${base(workspace)}/test`, {
    ...post({ ...config, ...(existing ? { model_profile_id: existing.id, version: existing.version } : {}) }),
    signal: signal ? AbortSignal.any([signal, AbortSignal.timeout(50000)]) : AbortSignal.timeout(50000)
  }),
  save: (workspace: string, config: ModelConfiguration, receipt: string, existing?: { id: string; version: number }, codexDefaultEffort?: string) => platformRequest<ModelProfile>(existing ? resource(workspace, existing.id) : base(workspace), {
    method: existing ? 'PATCH' : 'POST', body: JSON.stringify({ ...config, test_receipt: receipt, ...(codexDefaultEffort ? {codex_default_effort:codexDefaultEffort} : {}), ...(existing ? { version: existing.version } : {}) })
  }),
  status: (workspace: string, profile: ModelProfile) => platformRequest<ModelProfile>(resource(workspace, profile.id), { method: 'PATCH', body: JSON.stringify({ version: profile.version, enabled: !profile.enabled }) }),
  setDefault: (workspace: string, profile: ModelProfile) => platformRequest<ModelProfile>(`${resource(workspace, profile.id)}/set-default`, post({ version: profile.version })),
  revokeKey: (workspace: string, profile: ModelProfile) => platformRequest<ModelProfile>(`${resource(workspace, profile.id)}/revoke-key`, post({ version: profile.version }))
};
