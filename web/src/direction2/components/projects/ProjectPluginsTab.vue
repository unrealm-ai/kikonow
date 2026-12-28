<script setup lang="ts">
import { computed, inject, onUnmounted, ref, watch } from 'vue';
import { NAlert, NButton, NCheckbox, NCheckboxGroup, NEmpty, NSelect, NSwitch, NTag, useMessage } from 'naive-ui';
import { D2ApiError } from '../../api/client';
import {
  allPages,
  pluginsApi,
  type AuthType,
  type Plugin,
  type PluginAccount,
  type PluginToolGrant,
} from '../../api/capabilities';
import {
  projectsApi,
  type ProjectDetail,
  type ProjectEffectivePluginStatus,
  type ProjectPluginDiscoveredTool,
  type ProjectPluginWriteInput,
} from '../../api/projects';
import { t } from '../../i18n';

interface DraftPluginRow {
  plugin_id: string;
  plugin_name: string;
  plugin_scope?: 'workspace' | 'official' | undefined;
  plugin_enabled: boolean;
  version_id: string;
  version_label?: string | undefined;
  auth_type: AuthType;
  authorization_id: string | null;
  authorization_name?: string | null | undefined;
  authorization_valid?: boolean | undefined;
  restrict_tools: boolean;
  selected_tool_names: string[];
  discovered_tools: ProjectPluginDiscoveredTool[];
  effective_tools: string[];
  effective_status: ProjectEffectivePluginStatus;
  enabled: boolean;
}

const props = defineProps<{
  workspace: string;
  project: ProjectDetail;
}>();

const emit = defineEmits<{
  updated: [project: ProjectDetail];
  reload: [];
  openSharedAuth: [];
}>();

const message = useMessage();

const rows = ref<DraftPluginRow[]>([]);
const baseline = ref('');
const catalog = ref<Plugin[]>([]);
const sharedAuths = ref<PluginAccount[]>([]);
const catalogError = ref('');
const selectedPluginId = ref<string | null>(null);
const saving = ref(false);
const error = ref('');
const versionConflict = ref(false);

let saveGeneration = 0;
let catalogGeneration = 0;
let catalogController = new AbortController();

function serializeWriteRows(list: DraftPluginRow[]): ProjectPluginWriteInput[] {
  return list.map(row => {
    let toolGrants: PluginToolGrant[] | null = null;
    if (row.restrict_tools) {
      const byName = new Map(row.discovered_tools.map(tool => [tool.name, tool.schema_digest]));
      toolGrants = row.selected_tool_names.map(name => ({
        name,
        schema_digest: byName.get(name) || '',
      }));
    }
    return {
      plugin_id: row.plugin_id,
      version_id: row.version_id,
      authorization_id: row.auth_type === 'none' ? null : row.authorization_id || null,
      tool_grants: toolGrants,
      enabled: row.enabled,
    };
  });
}

function syncFromProject(project: ProjectDetail) {
  rows.value = project.plugins.map(p => ({
    plugin_id: p.plugin_id,
    plugin_name: p.plugin_name,
    plugin_scope: p.plugin_scope,
    plugin_enabled: p.plugin_enabled,
    version_id: p.version_id,
    version_label: p.version_label,
    auth_type: p.auth_type,
    authorization_id: p.authorization_id ?? null,
    authorization_name: p.authorization_name,
    authorization_valid: p.authorization_valid,
    restrict_tools: Array.isArray(p.tool_grants),
    selected_tool_names: Array.isArray(p.tool_grants) ? p.tool_grants.map(g => g.name) : [],
    discovered_tools: [...(p.discovered_tools || [])],
    effective_tools: [...(p.effective_tools || [])],
    effective_status: p.effective_status,
    enabled: p.enabled,
  }));
  baseline.value = JSON.stringify(serializeWriteRows(rows.value));
  error.value = '';
  versionConflict.value = false;
}

watch(
  () => [props.project.id, props.project.version, JSON.stringify(props.project.plugins)],
  () => {
    syncFromProject(props.project);
  },
  { immediate: true },
);

async function loadCatalog() {
  const g = ++catalogGeneration;
  catalogController.abort();
  catalogController = new AbortController();
  const signal = catalogController.signal;
  const ws = props.workspace;
  catalogError.value = '';
  try {
    const [plugins, shared] = await Promise.all([
      allPages(page => pluginsApi.list(ws, page, signal, 'all')),
      pluginsApi.shared(ws),
    ]);
    if (g !== catalogGeneration || ws !== props.workspace || signal.aborted) return;
    catalog.value = plugins;
    sharedAuths.value = shared.items || [];
  } catch (e) {
    if (g === catalogGeneration && !signal.aborted) {
      catalogError.value = e instanceof Error ? e.message : t('projects.plugins.catalogLoadFailed');
    }
  }
}

watch(() => props.workspace, () => { void loadCatalog(); }, { immediate: true });

const canManage = computed(() => props.project.can_manage);
const dirty = computed(() => JSON.stringify(serializeWriteRows(rows.value)) !== baseline.value);

const addablePluginOptions = computed(() => {
  const bound = new Set(rows.value.map(r => r.plugin_id));
  return catalog.value
    .filter(p => !bound.has(p.id) && !p.cli)
    .map(p => ({
      value: p.id,
      label: p.enabled ? p.name : `${p.name} (${t('common.state.disabled')})`,
    }));
});

function authorizationOptionsFor(row: DraftPluginRow) {
  const matches = sharedAuths.value.filter(acc => acc.plugin_id === row.plugin_id);
  const options: { label: string; value: string }[] = [
    { label: t('projects.plugins.authorizationDefault'), value: '' },
  ];
  const seen = new Set<string>();
  for (const acc of matches) {
    if (!acc.authorization_id) continue;
    const authId = acc.authorization_id;
    if (seen.has(authId)) continue;
    seen.add(authId);
    const statusLabel = acc.enabled && acc.validated ? t('common.state.connected') : t('projects.plugins.authorizationInvalid');
    options.push({
      value: authId,
      label: `${acc.name}${acc.external_account ? ` (${acc.external_account})` : ''} · ${statusLabel}`,
    });
  }
  if (row.authorization_id && !seen.has(row.authorization_id)) {
    options.push({
      value: row.authorization_id,
      label: row.authorization_name || row.authorization_id,
    });
  }
  return options;
}

function statusTagType(status: ProjectEffectivePluginStatus): 'success' | 'warning' | 'error' | 'default' | 'info' {
  if (status === 'ready') return 'success';
  if (status === 'disabled' || status === 'plugin_disabled') return 'default';
  if (status === 'unprobed') return 'info';
  if (status === 'authorization_blocked_by_policy' || status === 'authorization_required') return 'error';
  return 'warning';
}

function addSelectedPlugin() {
  if (!canManage.value || !selectedPluginId.value) return;
  const target = catalog.value.find(p => p.id === selectedPluginId.value);
  if (!target || target.cli) return;
  if (rows.value.some(r => r.plugin_id === target.id)) return;
  rows.value.push({
    plugin_id: target.id,
    plugin_name: target.name,
    plugin_scope: target.scope,
    plugin_enabled: target.enabled,
    version_id: target.version_id,
    auth_type: target.auth_type,
    authorization_id: null,
    restrict_tools: false,
    selected_tool_names: [],
    discovered_tools: [],
    effective_tools: [],
    effective_status: target.auth_type === 'none' ? 'unprobed' : 'authorization_required',
    enabled: true,
  });
  selectedPluginId.value = null;
}

function removePlugin(pluginId: string) {
  if (!canManage.value) return;
  rows.value = rows.value.filter(r => r.plugin_id !== pluginId);
}

function toggleRestrictTools(row: DraftPluginRow, restrict: boolean) {
  row.restrict_tools = restrict;
  if (restrict && row.selected_tool_names.length === 0 && row.discovered_tools.length > 0) {
    row.selected_tool_names = row.discovered_tools.map(tool => tool.name);
  }
}

async function save(): Promise<boolean> {
  if (!canManage.value || saving.value || !dirty.value) return false;
  const g = ++saveGeneration;
  const ws = props.workspace;
  const projectId = props.project.id;
  saving.value = true;
  error.value = '';
  versionConflict.value = false;
  try {
    const updated = await projectsApi.replacePlugins(ws, projectId, {
      version: props.project.version,
      plugins: serializeWriteRows(rows.value),
    });
    if (g !== saveGeneration || ws !== props.workspace || projectId !== props.project.id) return false;
    message.success(t('projects.plugins.savedToast'));
    emit('updated', updated);
    return true;
  } catch (e) {
    if (g !== saveGeneration) return false;
    if (e instanceof D2ApiError && (e.status === 409 || e.code === 'project_version_conflict')) {
      versionConflict.value = true;
      error.value = t('projects.error.versionConflict');
    } else {
      error.value = e instanceof Error ? e.message : t('projects.error.saveFailed');
    }
    return false;
  } finally {
    if (g === saveGeneration) saving.value = false;
  }
}

const draftHandler = {
  hasUnsaved: () => dirty.value,
  save: () => save(),
  discard: () => syncFromProject(props.project),
  getLabel: () => t('projects.tabs.plugins'),
};
const guard = inject<{ register: (h: typeof draftHandler) => void; unregister: (h: typeof draftHandler) => void } | undefined>(
  'd2DraftGuard',
  undefined,
);
guard?.register(draftHandler);
onUnmounted(() => {
  saveGeneration++;
  catalogGeneration++;
  catalogController.abort();
  guard?.unregister(draftHandler);
});
</script>

<template>
  <section class="proj-plugins-stack">
    <div class="proj-plugins-header">
      <div>
        <h3>{{ t('projects.plugins.title') }}</h3>
        <p>{{ t('projects.plugins.subtitle') }}</p>
      </div>
      <NButton size="small" secondary @click="emit('openSharedAuth')">
        {{ t('projects.action.manageSharedAuth') }}
      </NButton>
    </div>

    <NAlert type="info">{{ t('projects.plugins.intersectionHint') }}</NAlert>
    <NAlert v-if="error" type="error" role="alert">
      <div class="proj-alert-row">
        <span>{{ error }}</span>
        <NButton v-if="versionConflict" size="tiny" secondary @click="emit('reload')">
          {{ t('projects.action.reload') }}
        </NButton>
      </div>
    </NAlert>
    <NAlert v-if="catalogError" type="warning">{{ catalogError }}</NAlert>

    <div v-if="canManage" class="proj-add-bar">
      <NSelect
        v-model:value="selectedPluginId"
        filterable
        clearable
        class="proj-add-select"
        :options="addablePluginOptions"
        :placeholder="addablePluginOptions.length ? t('projects.plugins.addPlaceholder') : t('projects.plugins.noSelectablePlugins')"
        :disabled="saving || !addablePluginOptions.length"
      />
      <NButton size="small" type="primary" :disabled="!selectedPluginId || saving" @click="addSelectedPlugin">
        {{ t('projects.plugins.addAction') }}
      </NButton>
    </div>
    <p class="proj-cli-note">{{ t('projects.plugins.cliExcludedHint') }}</p>

    <NEmpty v-if="!rows.length" :description="t('projects.plugins.empty')" />

    <div v-else class="proj-plugin-cards">
      <article v-for="row in rows" :key="row.plugin_id" class="proj-plugin-card" :data-plugin-id="row.plugin_id">
        <header class="proj-plugin-head">
          <div class="proj-plugin-title-group">
            <strong>{{ row.plugin_name }}</strong>
            <NTag size="small" round :bordered="false" :type="statusTagType(row.effective_status)">
              {{ t(`projects.plugins.status.${row.effective_status}`) }}
            </NTag>
            <span v-if="row.version_label" class="proj-version-pill">{{ row.version_label }}</span>
          </div>
          <div class="proj-plugin-controls">
            <label class="proj-inline-toggle">
              <span>{{ t('projects.plugins.enabledLabel') }}</span>
              <NSwitch v-model:value="row.enabled" size="small" :disabled="!canManage || saving" />
            </label>
            <NButton v-if="canManage" size="tiny" quaternary type="error" :disabled="saving" @click="removePlugin(row.plugin_id)">
              {{ t('projects.action.remove') }}
            </NButton>
          </div>
        </header>

        <div class="proj-plugin-fields">
          <div class="proj-field-row">
            <span class="proj-field-label">{{ t('projects.plugins.authorizationLabel') }}</span>
            <span v-if="row.auth_type === 'none'" class="proj-muted-val">{{ t('projects.plugins.authorizationNone') }}</span>
            <NSelect
              v-else
              size="small"
              :value="row.authorization_id || ''"
              :options="authorizationOptionsFor(row)"
              :disabled="!canManage || saving"
              @update:value="val => { row.authorization_id = val || null; }"
            />
          </div>

          <div v-if="row.discovered_tools.length" class="proj-field-row">
            <div class="proj-tool-grants-head">
              <span class="proj-field-label">{{ t('projects.plugins.toolGrantsLabel') }}</span>
              <div class="proj-tool-mode-switch">
                <NButton
                  size="tiny"
                  :type="!row.restrict_tools ? 'primary' : 'default'"
                  secondary
                  :disabled="!canManage || saving"
                  @click="toggleRestrictTools(row, false)"
                >
                  {{ t('projects.plugins.toolGrantsAll') }}
                </NButton>
                <NButton
                  size="tiny"
                  :type="row.restrict_tools ? 'primary' : 'default'"
                  secondary
                  :disabled="!canManage || saving"
                  @click="toggleRestrictTools(row, true)"
                >
                  {{ t('projects.plugins.toolGrantsRestrict') }}
                </NButton>
              </div>
            </div>
            <NCheckboxGroup
              v-if="row.restrict_tools"
              v-model:value="row.selected_tool_names"
              :disabled="!canManage || saving"
              class="proj-tool-checkboxes"
            >
              <NCheckbox v-for="tool in row.discovered_tools" :key="tool.name" :value="tool.name">
                <code>{{ tool.name }}</code>
              </NCheckbox>
            </NCheckboxGroup>
          </div>

          <div class="proj-field-row">
            <span class="proj-field-label">
              {{ t('projects.plugins.effectiveToolsLabel') }} ({{ row.effective_tools.length }})
            </span>
            <div v-if="row.effective_tools.length" class="proj-effective-tools">
              <NTag v-for="toolName in row.effective_tools" :key="toolName" size="small" :bordered="false" type="success">
                {{ toolName }}
              </NTag>
            </div>
            <span v-else class="proj-muted-val">{{ t('projects.plugins.effectiveToolsEmpty') }}</span>
          </div>
        </div>
      </article>
    </div>

    <div v-if="canManage" class="proj-plugins-actions">
      <NButton v-if="dirty" size="small" :disabled="saving" @click="syncFromProject(project)">
        {{ t('projects.action.cancel') }}
      </NButton>
      <NButton
        size="small"
        type="primary"
        data-testid="save-project-plugins"
        :loading="saving"
        :disabled="!dirty || saving"
        @click="save"
      >
        {{ t('projects.action.save') }}
      </NButton>
    </div>
  </section>
</template>

<style scoped>
.proj-plugins-stack {
  display: flex;
  flex-direction: column;
  gap: 14px;
}
.proj-plugins-header {
  display: flex;
  align-items: flex-start;
  justify-content: space-between;
  gap: 12px;
  flex-wrap: wrap;
}
.proj-plugins-header h3 {
  margin: 0 0 4px;
  font-size: 15px;
  font-weight: 600;
  color: var(--id-text-primary);
}
.proj-plugins-header p {
  margin: 0;
  font-size: 13px;
  color: var(--id-text-secondary);
}
.proj-alert-row {
  display: flex;
  align-items: center;
  justify-content: space-between;
  gap: 10px;
  flex-wrap: wrap;
}
.proj-add-bar {
  display: flex;
  align-items: center;
  gap: 10px;
  flex-wrap: wrap;
}
.proj-add-select {
  flex: 1 1 280px;
}
.proj-cli-note {
  margin: -6px 0 0;
  font-size: 12px;
  color: var(--id-text-muted);
}
.proj-plugin-cards {
  display: flex;
  flex-direction: column;
  gap: 12px;
}
.proj-plugin-card {
  display: flex;
  flex-direction: column;
  gap: 12px;
  padding: 16px;
  background: var(--id-bg-surface);
  border: 1px solid var(--id-border-subtle);
  border-radius: var(--id-radius-lg);
}
.proj-plugin-head {
  display: flex;
  align-items: center;
  justify-content: space-between;
  gap: 12px;
  flex-wrap: wrap;
}
.proj-plugin-title-group {
  display: flex;
  align-items: center;
  gap: 8px;
  flex-wrap: wrap;
}
.proj-plugin-title-group strong {
  font-size: 14px;
  color: var(--id-text-primary);
}
.proj-version-pill {
  font-size: 11px;
  padding: 2px 7px;
  border-radius: 999px;
  background: var(--id-bg-muted);
  color: var(--id-text-secondary);
}
.proj-plugin-controls {
  display: flex;
  align-items: center;
  gap: 12px;
}
.proj-inline-toggle {
  display: inline-flex;
  align-items: center;
  gap: 6px;
  font-size: 12px;
  color: var(--id-text-secondary);
}
.proj-plugin-fields {
  display: flex;
  flex-direction: column;
  gap: 10px;
}
.proj-field-row {
  display: flex;
  flex-direction: column;
  gap: 6px;
}
.proj-field-label {
  font-size: 12px;
  font-weight: 500;
  color: var(--id-text-secondary);
}
.proj-tool-grants-head {
  display: flex;
  align-items: center;
  justify-content: space-between;
  gap: 8px;
  flex-wrap: wrap;
}
.proj-tool-mode-switch {
  display: flex;
  gap: 6px;
}
.proj-tool-checkboxes {
  display: flex;
  flex-wrap: wrap;
  gap: 8px 14px;
}
.proj-effective-tools {
  display: flex;
  flex-wrap: wrap;
  gap: 6px;
}
.proj-muted-val {
  font-size: 12px;
  color: var(--id-text-muted);
}
.proj-plugins-actions {
  display: flex;
  justify-content: flex-end;
  gap: 8px;
}
</style>
