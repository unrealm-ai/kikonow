<script setup lang="ts">
import { computed, onUnmounted, reactive, ref, watch } from 'vue';
import { NAlert, NButton, NSelect, NSkeleton, NSwitch, NTag, useMessage } from 'naive-ui';
import { activeWorkspaceId } from '../api/client';
import {
  resourcePolicyApi,
  type EmployeePoolCapabilities,
  type EmployeeResourcePolicy,
  type ResourcePoolPolicyMode,
} from '../api/resource-policy';
import { allPages, pluginsApi, skillsApi, type Plugin, type Skill } from '../api/capabilities';
import { sandboxesApi, type WorkspaceSandbox } from '../api/sandboxes';
import { agentsApi, type Agent } from '../api/agents';
import { t } from '../i18n';

const props = defineProps<{
  employeeId: string;
  canManage: boolean;
}>();

const message = useMessage();
const loading = ref(false);
const saving = ref(false);
const error = ref('');

const skillsCatalog = ref<Skill[]>([]);
const pluginsCatalog = ref<Plugin[]>([]);
const sandboxesCatalog = ref<WorkspaceSandbox[]>([]);
const agentsCatalog = ref<Agent[]>([]);
const poolCapabilities = ref<EmployeePoolCapabilities | null>(null);

const draft = reactive({
  skill_policy: 'all_workspace' as ResourcePoolPolicyMode,
  skill_ids: [] as string[],
  plugin_policy: 'all_workspace' as ResourcePoolPolicyMode,
  plugin_ids: [] as string[],
  allow_ephemeral: true,
  default_access_mode: 'rw' as 'rw' | 'ro',
  allowed_persistent_sandbox_ids: [] as string[],
  require_review_before_plugins: [] as string[],
  require_human_gate_before_plugins: [] as string[],
  allowed_reviewer_ids: [] as string[],
});

let controller: AbortController | undefined;

function hydrateDraft(policy: EmployeeResourcePolicy) {
  draft.skill_policy = policy.skill_policy;
  draft.skill_ids = [...policy.skill_ids];
  draft.plugin_policy = policy.plugin_policy;
  draft.plugin_ids = Object.keys(policy.plugin_tool_ceilings || {});
  draft.allow_ephemeral = policy.sandbox_policy.allow_ephemeral;
  draft.default_access_mode = policy.sandbox_policy.default_access_mode;
  draft.allowed_persistent_sandbox_ids = [...policy.sandbox_policy.allowed_persistent_sandbox_ids];
  draft.require_review_before_plugins = [...policy.separation_of_duties.require_review_before_plugins];
  draft.require_human_gate_before_plugins = [...policy.separation_of_duties.require_human_gate_before_plugins];
  draft.allowed_reviewer_ids = [...policy.separation_of_duties.allowed_reviewer_ids];
}

async function load() {
  const workspaceId = activeWorkspaceId.value;
  if (!workspaceId || !props.employeeId) return;
  controller?.abort();
  controller = new AbortController();
  loading.value = true;
  error.value = '';
  try {
    const [policy, pool, skillsList, pluginsList, sandboxesRes, agentsList] = await Promise.all([
      resourcePolicyApi.getPolicy(workspaceId, props.employeeId, controller.signal),
      resourcePolicyApi.listPoolCapabilities(workspaceId, props.employeeId, controller.signal),
      allPages(page => skillsApi.list(workspaceId, page, controller?.signal)),
      allPages(page => pluginsApi.list(workspaceId, page, controller?.signal)),
      sandboxesApi.listSandboxes(workspaceId, false, controller.signal),
      allPages(page => agentsApi.list(workspaceId, page, controller?.signal)),
    ]);
    hydrateDraft(policy);
    poolCapabilities.value = pool;
    skillsCatalog.value = skillsList;
    pluginsCatalog.value = pluginsList;
    sandboxesCatalog.value = sandboxesRes.items.filter(sb => sb.lifecycle_kind === 'persistent' && sb.lifecycle === 'active');
    agentsCatalog.value = agentsList.filter(agent => agent.id !== props.employeeId);
  } catch (e) {
    if (e instanceof Error && e.name === 'AbortError') return;
    error.value = e instanceof Error ? e.message : t('workforce.resourcePolicy.loadFailed');
  } finally {
    loading.value = false;
  }
}

watch(
  () => [activeWorkspaceId.value, props.employeeId],
  () => { void load(); },
  { immediate: true },
);

onUnmounted(() => {
  controller?.abort();
});

const policyModeOptions = computed(() => [
  { label: t('workforce.resourcePolicy.modeAll'), value: 'all_workspace' },
  { label: t('workforce.resourcePolicy.modeAllowlist'), value: 'allowlist' },
  { label: t('workforce.resourcePolicy.modeDenylist'), value: 'denylist' },
]);

const accessModeOptions = computed(() => [
  { label: t('workforce.resourcePolicy.accessRW'), value: 'rw' },
  { label: t('workforce.resourcePolicy.accessRO'), value: 'ro' },
]);

const skillOptions = computed(() => skillsCatalog.value.map(s => ({ label: s.name, value: s.id })));
const pluginOptions = computed(() => pluginsCatalog.value.map(p => ({ label: p.name, value: p.id })));
const sandboxOptions = computed(() => sandboxesCatalog.value.map(sb => ({ label: sb.name || sb.id, value: sb.id })));
const reviewerOptions = computed(() => agentsCatalog.value.map(a => ({ label: a.name, value: a.id })));

async function save() {
  const workspaceId = activeWorkspaceId.value;
  if (!workspaceId || !props.employeeId || !props.canManage || saving.value) return;
  saving.value = true;
  error.value = '';
  try {
    const ceilings: Record<string, { tool_names: string[]; allow_workspace_connection: boolean }> = {};
    for (const pluginId of draft.plugin_ids) {
      ceilings[pluginId] = { tool_names: [], allow_workspace_connection: true };
    }
    const updated = await resourcePolicyApi.putPolicy(workspaceId, props.employeeId, {
      skill_policy: draft.skill_policy,
      skill_ids: draft.skill_policy === 'all_workspace' ? [] : draft.skill_ids,
      plugin_policy: draft.plugin_policy,
      plugin_tool_ceilings: draft.plugin_policy === 'all_workspace' ? {} : ceilings,
      sandbox_policy: {
        allow_ephemeral: draft.allow_ephemeral,
        allowed_persistent_sandbox_ids: draft.allowed_persistent_sandbox_ids,
        default_access_mode: draft.default_access_mode,
      },
      separation_of_duties: {
        require_review_before_plugins: draft.require_review_before_plugins,
        require_human_gate_before_plugins: draft.require_human_gate_before_plugins,
        allowed_reviewer_ids: draft.allowed_reviewer_ids,
      },
    });
    hydrateDraft(updated);
    poolCapabilities.value = await resourcePolicyApi.listPoolCapabilities(workspaceId, props.employeeId);
    message.success(t('workforce.resourcePolicy.saved'));
  } catch (e) {
    error.value = e instanceof Error ? e.message : t('workforce.resourcePolicy.saveFailed');
  } finally {
    saving.value = false;
  }
}
</script>

<template>
  <section class="resource-policy-panel">
    <header class="policy-header">
      <div>
        <h3>{{ t('workforce.resourcePolicy.heading') }}</h3>
        <p class="policy-desc">{{ t('workforce.resourcePolicy.subtitle') }}</p>
      </div>
      <NButton v-if="canManage" type="primary" size="small" :loading="saving" :disabled="loading" @click="save()">
        {{ t('workforce.resourcePolicy.saveAction') }}
      </NButton>
    </header>

    <NAlert v-if="error" type="error" :show-icon="false">
      {{ error }}
    </NAlert>

    <NSkeleton v-if="loading" text :repeat="6" />

    <template v-else>
      <div v-if="poolCapabilities" class="policy-summary-strip">
        <NTag size="small" type="info">
          {{ t('workforce.resourcePolicy.summarySkills', { count: poolCapabilities.skills.length }) }}
        </NTag>
        <NTag size="small" type="info">
          {{ t('workforce.resourcePolicy.summaryPlugins', { count: poolCapabilities.plugins.length }) }}
        </NTag>
        <NTag size="small" type="success">
          {{ t('workforce.resourcePolicy.summarySandboxes', { count: poolCapabilities.sandboxes.length }) }}
        </NTag>
      </div>

      <div class="policy-grid">
        <article class="policy-card">
          <h4>{{ t('workforce.resourcePolicy.sectionSkills') }}</h4>
          <p class="field-hint">{{ t('workforce.resourcePolicy.sectionSkillsHint') }}</p>
          <NSelect
            v-model:value="draft.skill_policy"
            :options="policyModeOptions"
            :disabled="!canManage"
            size="small"
          />
          <NSelect
            v-if="draft.skill_policy !== 'all_workspace'"
            v-model:value="draft.skill_ids"
            multiple
            filterable
            :options="skillOptions"
            :disabled="!canManage"
            :placeholder="t('workforce.resourcePolicy.selectSkillsPlaceholder')"
            size="small"
          />
        </article>

        <article class="policy-card">
          <h4>{{ t('workforce.resourcePolicy.sectionPlugins') }}</h4>
          <p class="field-hint">{{ t('workforce.resourcePolicy.sectionPluginsHint') }}</p>
          <NSelect
            v-model:value="draft.plugin_policy"
            :options="policyModeOptions"
            :disabled="!canManage"
            size="small"
          />
          <NSelect
            v-if="draft.plugin_policy !== 'all_workspace'"
            v-model:value="draft.plugin_ids"
            multiple
            filterable
            :options="pluginOptions"
            :disabled="!canManage"
            :placeholder="t('workforce.resourcePolicy.selectPluginsPlaceholder')"
            size="small"
          />
        </article>

        <article class="policy-card">
          <h4>{{ t('workforce.resourcePolicy.sectionSandboxes') }}</h4>
          <p class="field-hint">{{ t('workforce.resourcePolicy.sectionSandboxesHint') }}</p>
          <div class="switch-row">
            <span>{{ t('workforce.resourcePolicy.allowEphemeralLabel') }}</span>
            <NSwitch v-model:value="draft.allow_ephemeral" :disabled="!canManage" size="small" />
          </div>
          <label class="field-label">{{ t('workforce.resourcePolicy.defaultAccessLabel') }}</label>
          <NSelect
            v-model:value="draft.default_access_mode"
            :options="accessModeOptions"
            :disabled="!canManage"
            size="small"
          />
          <label class="field-label">{{ t('workforce.resourcePolicy.allowedSandboxesLabel') }}</label>
          <NSelect
            v-model:value="draft.allowed_persistent_sandbox_ids"
            multiple
            filterable
            clearable
            :options="sandboxOptions"
            :disabled="!canManage"
            :placeholder="t('workforce.resourcePolicy.allowedSandboxesPlaceholder')"
            size="small"
          />
        </article>

        <article class="policy-card">
          <h4>{{ t('workforce.resourcePolicy.sectionSoD') }}</h4>
          <p class="field-hint">{{ t('workforce.resourcePolicy.sectionSoDHint') }}</p>
          <label class="field-label">{{ t('workforce.resourcePolicy.requireReviewPluginsLabel') }}</label>
          <NSelect
            v-model:value="draft.require_review_before_plugins"
            multiple
            filterable
            clearable
            :options="pluginOptions"
            :disabled="!canManage"
            :placeholder="t('workforce.resourcePolicy.selectGatedPluginsPlaceholder')"
            size="small"
          />
          <label class="field-label">{{ t('workforce.resourcePolicy.requireHumanPluginsLabel') }}</label>
          <NSelect
            v-model:value="draft.require_human_gate_before_plugins"
            multiple
            filterable
            clearable
            :options="pluginOptions"
            :disabled="!canManage"
            :placeholder="t('workforce.resourcePolicy.selectGatedPluginsPlaceholder')"
            size="small"
          />
          <label class="field-label">{{ t('workforce.resourcePolicy.allowedReviewersLabel') }}</label>
          <NSelect
            v-model:value="draft.allowed_reviewer_ids"
            multiple
            filterable
            clearable
            :options="reviewerOptions"
            :disabled="!canManage"
            :placeholder="t('workforce.resourcePolicy.allowedReviewersPlaceholder')"
            size="small"
          />
        </article>
      </div>
    </template>
  </section>
</template>

<style scoped>
.resource-policy-panel {
  display: flex;
  flex-direction: column;
  gap: 14px;
}

.policy-header {
  display: flex;
  align-items: flex-start;
  justify-content: space-between;
  gap: 12px;
  flex-wrap: wrap;
}

.policy-header h3 {
  margin: 0;
  font-size: 16px;
  font-weight: 600;
}

.policy-desc {
  margin: 4px 0 0;
  font-size: 13px;
  color: var(--d2-text-secondary, #6b7280);
}

.policy-summary-strip {
  display: flex;
  align-items: center;
  gap: 8px;
  flex-wrap: wrap;
}

.policy-grid {
  display: grid;
  grid-template-columns: repeat(auto-fit, minmax(280px, 1fr));
  gap: 14px;
}

.policy-card {
  padding: 14px 16px;
  border-radius: 12px;
  border: 1px solid var(--d2-border-subtle, #e5e7eb);
  background: var(--d2-surface-card, #ffffff);
  display: flex;
  flex-direction: column;
  gap: 10px;
}

.policy-card h4 {
  margin: 0;
  font-size: 14px;
  font-weight: 600;
}

.field-hint {
  margin: 0;
  font-size: 12px;
  color: var(--d2-text-secondary, #6b7280);
  line-height: 1.45;
}

.field-label {
  font-size: 12px;
  font-weight: 500;
  color: var(--d2-text-secondary, #4b5563);
}

.switch-row {
  display: flex;
  align-items: center;
  justify-content: space-between;
  font-size: 13px;
}
</style>
