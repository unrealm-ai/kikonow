import catalog from '../../../content/templates.json';
import type { LocaleCode } from '../i18n';
import type { AgentTemplate } from './templates';
import { localizedTemplateContent } from './template-display';

/** Demo scenarios shared by the static theater and the KIKO assistant demo cards. */
export type ScenarioKey = 'complaints' | 'meeting' | 'incident';
export const SCENARIO_KEYS: readonly ScenarioKey[] = ['complaints', 'meeting', 'incident'];
export const isScenarioKey = (value: unknown): value is ScenarioKey =>
  typeof value === 'string' && (SCENARIO_KEYS as readonly string[]).includes(value);

export interface HomeTemplatePackage { key: string; name: string; description: string; onboarding: 'required' | 'deferred' }
export interface HomeTemplateExample { key: string; title: string; text: string; output: string }
export interface HomeTemplate {
  /** Stable card id: the official catalog key for guests, the template id once signed in. */
  id: string;
  /** Official catalog key, empty for workspace templates. */
  key: string;
  source: 'official' | 'workspace';
  name: string;
  role: string;
  avatar: string;
  industry: string;
  category: string;
  tags: string[];
  audience: string;
  deliverables: string;
  modelRequirements: string;
  packages: HomeTemplatePackage[];
  examples: HomeTemplateExample[];
  /** Server template, present only for signed-in users; creation goes through it. */
  template?: AgentTemplate;
}

interface CatalogCopy {
  name: string; role: string; tags?: string[]; audience?: string; deliverables?: string; model_requirements?: string;
  packages?: { key: string; name: string; description: string; onboarding?: string }[];
  examples?: { key: string; title: string; text?: string; output?: string }[];
}
interface CatalogTemplate { key: string; rank: number; category: string; industry: string; avatar: string; zh: CatalogCopy; en: CatalogCopy }
interface Catalog { templates: CatalogTemplate[]; skills: Record<string, unknown>; plugins: Record<string, unknown> }

const officialCatalog = catalog as unknown as Catalog;

const onboarding = (value: unknown): 'required' | 'deferred' => value === 'deferred' ? 'deferred' : 'required';

/** Published official templates bundled with the release, used where no session exists. */
export function officialCatalogTemplates(locale: LocaleCode): HomeTemplate[] {
  return [...officialCatalog.templates]
    .sort((a, b) => b.rank - a.rank)
    .map(item => {
      const copy = locale === 'zh-CN' ? item.zh : item.en;
      return {
        id: item.key,
        key: item.key,
        source: 'official',
        name: copy.name,
        role: copy.role,
        avatar: item.avatar,
        industry: item.industry,
        category: item.category,
        tags: copy.tags ?? [],
        audience: copy.audience ?? '',
        deliverables: copy.deliverables ?? '',
        modelRequirements: copy.model_requirements ?? '',
        packages: (copy.packages ?? []).map(p => ({ key: p.key, name: p.name, description: p.description, onboarding: onboarding(p.onboarding) })),
        examples: (copy.examples ?? []).map(e => ({ key: e.key, title: e.title, text: e.text ?? '', output: e.output ?? '' })),
      };
    });
}

export const officialCatalogCounts = () => ({
  skills: Object.keys(officialCatalog.skills ?? {}).length,
  plugins: Object.keys(officialCatalog.plugins ?? {}).length,
});

export function fromAgentTemplate(template: AgentTemplate, locale: LocaleCode): HomeTemplate {
  const display = localizedTemplateContent(template, locale);
  return {
    id: template.id,
    key: template.builtin_key ?? '',
    source: template.scope === 'official' ? 'official' : 'workspace',
    name: display.name,
    role: display.role,
    avatar: display.avatar,
    industry: display.industry ?? '',
    category: display.category,
    tags: display.tags ?? [],
    audience: display.audience,
    deliverables: display.deliverables,
    modelRequirements: display.model_requirements,
    packages: display.packages.map(p => ({ key: p.package_key, name: p.name, description: p.description, onboarding: onboarding(p.onboarding_requirement) })),
    examples: display.examples.map(e => ({ key: e.key, title: e.title, text: e.text, output: e.output })),
    template,
  };
}

/** Template opened from the homepage in the full template page. */
export interface HomeTemplateLaunch { templateId: string; official: boolean; action: 'detail' | 'create' }

/** Han bigrams plus Latin words, so Chinese and English queries both match template copy. */
export function matchTokens(text: string): string[] {
  const lower = text.toLowerCase();
  const tokens = new Set<string>();
  for (const word of lower.match(/[a-z0-9][a-z0-9+#.-]*/g) ?? []) if (word.length >= 2) tokens.add(word);
  for (const run of lower.match(/[\u4e00-\u9fff]+/g) ?? []) {
    if (run.length === 1) tokens.add(run);
    for (let i = 0; i + 1 < run.length; i++) tokens.add(run.slice(i, i + 2));
  }
  return [...tokens];
}

/** Ranks templates for a free-text work description; returns only templates with some overlap. */
export function matchTemplates(query: string, templates: readonly HomeTemplate[], limit = 3): HomeTemplate[] {
  const tokens = matchTokens(query);
  if (!tokens.length) return [];
  const score = (t: HomeTemplate) => {
    const fields: [string, number][] = [
      [t.name, 3], [t.role, 2], [t.deliverables, 2], [t.tags.join(' '), 2], [t.audience, 1],
      [t.examples.map(e => `${e.title} ${e.text}`).join(' '), 1], [t.packages.map(p => `${p.name} ${p.description}`).join(' '), 1],
    ];
    let total = 0;
    for (const [text, weight] of fields) {
      const hay = text.toLowerCase();
      for (const token of tokens) if (hay.includes(token)) total += weight;
    }
    return total;
  };
  return templates
    .map((t, index) => ({ t, index, s: score(t) }))
    .filter(entry => entry.s > 0)
    .sort((a, b) => b.s - a.s || a.index - b.index)
    .slice(0, limit)
    .map(entry => entry.t);
}

export type LocalizedText = Partial<Record<LocaleCode, string>>;
export type HomeMediaAction =
  | { type: 'section'; target: 'templates' | 'theater' | 'selfhost' | 'gallery' }
  | { type: 'scenario'; target: ScenarioKey }
  | { type: 'template'; target: string };
export interface HomeMediaTile { id: string; type: 'image' | 'video'; src: string; poster?: string; label: LocalizedText; action?: HomeMediaAction }
export interface HomeGalleryItem { id: string; src: string; title: LocalizedText; caption: LocalizedText; template: string }
export interface HomeMedia { rows: HomeMediaTile[][]; gallery: HomeGalleryItem[] }

const SECTIONS = new Set(['templates', 'theater', 'selfhost', 'gallery']);
const isRecord = (value: unknown): value is Record<string, unknown> => typeof value === 'object' && value !== null && !Array.isArray(value);
/** Same-origin absolute paths only: the wall must not hotlink third-party media. */
const isLocalPath = (value: unknown): value is string => typeof value === 'string' && /^\/(?!\/)[\w./-]+$/.test(value);
function localized(value: unknown): LocalizedText | undefined {
  if (!isRecord(value)) return undefined;
  const out: LocalizedText = {};
  for (const [code, text] of Object.entries(value)) if (typeof text === 'string' && text.trim()) out[code] = text.trim();
  return Object.keys(out).length ? out : undefined;
}
function mediaAction(value: unknown): HomeMediaAction | undefined {
  if (!isRecord(value) || typeof value.target !== 'string') return undefined;
  if (value.type === 'section' && SECTIONS.has(value.target)) return { type: 'section', target: value.target as 'templates' | 'theater' | 'selfhost' | 'gallery' };
  if (value.type === 'scenario' && isScenarioKey(value.target)) return { type: 'scenario', target: value.target };
  if (value.type === 'template' && /^[a-z0-9-]+$/.test(value.target)) return { type: 'template', target: value.target };
  return undefined;
}

/** Validates the replaceable media manifest; malformed entries are dropped instead of breaking the page. */
export function parseHomeMedia(raw: unknown): HomeMedia {
  if (!isRecord(raw)) return { rows: [], gallery: [] };
  const rows = (Array.isArray(raw.rows) ? raw.rows : []).map(row => (Array.isArray(row) ? row : []).flatMap((item): HomeMediaTile[] => {
    if (!isRecord(item) || typeof item.id !== 'string' || !isLocalPath(item.src)) return [];
    const type = item.type === 'video' ? 'video' : 'image';
    const label = localized(item.label);
    if (!label) return [];
    const tile: HomeMediaTile = { id: item.id, type, src: item.src, label };
    if (isLocalPath(item.poster)) tile.poster = item.poster;
    const action = mediaAction(item.action);
    if (action) tile.action = action;
    return [tile];
  })).filter(row => row.length > 0);
  const gallery = (Array.isArray(raw.gallery) ? raw.gallery : []).flatMap((item): HomeGalleryItem[] => {
    if (!isRecord(item) || typeof item.id !== 'string' || !isLocalPath(item.src)) return [];
    const title = localized(item.title), caption = localized(item.caption);
    if (!title || !caption) return [];
    return [{ id: item.id, src: item.src, title, caption, template: typeof item.template === 'string' ? item.template : '' }];
  });
  return { rows, gallery };
}

export const HOME_MEDIA_URL = '/home-media/manifest.json';
export async function loadHomeMedia(signal: AbortSignal): Promise<HomeMedia> {
  const res = await fetch(HOME_MEDIA_URL, { signal, credentials: 'same-origin' });
  if (!res.ok) throw new Error(`home media manifest ${res.status}`);
  return parseHomeMedia(await res.json());
}

export const pickText = (text: LocalizedText | undefined, locale: LocaleCode): string =>
  text?.[locale] ?? text?.['en-US'] ?? text?.['zh-CN'] ?? '';

/** Cover art for a template: the wall tile that links to it, otherwise a stable pick from the wall. */
export function templateCover(media: HomeMedia, template: Pick<HomeTemplate, 'key' | 'id'>): string {
  const tiles = media.rows.flat().filter(tile => tile.type === 'image');
  const linked = template.key ? tiles.find(tile => tile.action?.type === 'template' && tile.action.target === template.key) : undefined;
  if (linked) return linked.src;
  if (!tiles.length) return '';
  const hash = Array.from(template.id).reduce((n, c) => ((n * 31) + (c.codePointAt(0) || 0)) >>> 0, 0);
  return tiles[hash % tiles.length]?.src ?? '';
}

/** Work a visitor started before signing in; restored once by the signed-in homepage. */
export type HomeIntent =
  | { kind: 'hire'; templateKey: string }
  | { kind: 'task'; prompt: string; templateKey?: string }
  | { kind: 'scenario'; scenario: ScenarioKey };
const INTENT_KEY = 'kiko:home-intent';
const INTENT_TTL_MS = 30 * 60 * 1000;

function sessionStore(): Storage | null {
  try { return typeof sessionStorage === 'undefined' ? null : sessionStorage; } catch { return null; }
}

export function saveHomeIntent(intent: HomeIntent, now = Date.now()): void {
  try { sessionStore()?.setItem(INTENT_KEY, JSON.stringify({ ...intent, at: now })); } catch { /* storage unavailable */ }
}

export function takeHomeIntent(now = Date.now()): HomeIntent | undefined {
  const store = sessionStore();
  if (!store) return undefined;
  let raw: string | null = null;
  try { raw = store.getItem(INTENT_KEY); store.removeItem(INTENT_KEY); } catch { return undefined; }
  if (!raw) return undefined;
  let value: unknown;
  try { value = JSON.parse(raw); } catch { return undefined; }
  if (!isRecord(value) || typeof value.at !== 'number' || now - value.at > INTENT_TTL_MS || value.at > now) return undefined;
  if (value.kind === 'hire' && typeof value.templateKey === 'string' && value.templateKey) return { kind: 'hire', templateKey: value.templateKey };
  if (value.kind === 'task' && typeof value.prompt === 'string' && value.prompt.trim()) {
    const prompt = value.prompt.trim().slice(0, 2000);
    return typeof value.templateKey === 'string' && value.templateKey ? { kind: 'task', prompt, templateKey: value.templateKey } : { kind: 'task', prompt };
  }
  if (value.kind === 'scenario' && isScenarioKey(value.scenario)) return { kind: 'scenario', scenario: value.scenario };
  return undefined;
}

/** Prefills the employee chat composer; read once by the conversation view. */
export function stageChatDraft(workspace: string, agentId: string, text: string): void {
  if (!workspace || !agentId || !text.trim()) return;
  try { sessionStore()?.setItem(`kiko:template-trial:${workspace}:${agentId}`, text.trim()); } catch { /* storage unavailable */ }
}

export const SELF_HOST_COMMAND = 'git clone https://github.com/unrealm-ai/kikoteam.git && cd kikoteam && ./start.sh';

/** Side-by-side preview routes for the redesigned homepage alongside live "/". */
export type HomePreviewRoute = '/new' | '/new1';
export type HomeHeroVariant = 'wall' | 'backdrop';

export function parseHomePreviewRoute(path: string): HomePreviewRoute | '' {
  if (/^\/new\/?$/.test(path)) return '/new';
  if (/^\/new1\/?$/.test(path)) return '/new1';
  return '';
}

/** Remembers which preview route started sign-in so authentication returns there instead of /. */
const RETURN_KEY = 'kiko:home-return';

export function markHomePreviewReturn(route: HomePreviewRoute = '/new'): void {
  try { sessionStore()?.setItem(RETURN_KEY, route); } catch { /* storage unavailable */ }
}

export function takeHomePreviewReturn(): HomePreviewRoute | '' {
  const store = sessionStore();
  if (!store) return '';
  try {
    const value = store.getItem(RETURN_KEY);
    store.removeItem(RETURN_KEY);
    if (value === '/new1') return '/new1';
    if (value === '/new' || value === '1') return '/new';
    return '';
  } catch {
    return '';
  }
}

export function clearHomePreviewReturn(): void {
  try { sessionStore()?.removeItem(RETURN_KEY); } catch { /* storage unavailable */ }
}

/** Homepage colour theme. Light is the default; an explicit choice is remembered on this device. */
export type HomeTheme = 'dark' | 'light';
const THEME_KEY = 'kiko:home-theme';

export function readHomeTheme(): HomeTheme {
  try { return typeof localStorage !== 'undefined' && localStorage.getItem(THEME_KEY) === 'dark' ? 'dark' : 'light'; } catch { return 'light'; }
}

export function saveHomeTheme(theme: HomeTheme): void {
  try { localStorage.setItem(THEME_KEY, theme); } catch { /* storage unavailable */ }
}
