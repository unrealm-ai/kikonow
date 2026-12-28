<script setup lang="ts">
import { computed, inject, onUnmounted, ref, watch } from 'vue';
import { NAlert, NButton, NDynamicTags, NForm, NFormItem, NSelect, NSwitch, useMessage } from 'naive-ui';
import { D2ApiError } from '../../api/client';
import { pluginsApi, type PluginAccount } from '../../api/capabilities';
import { workspaceSettings } from '../../api/workspace-settings';
import {
  normalizeProjectPermissions,
  projectsApi,
  type ProjectDetail,
  type ProjectPermissions,
} from '../../api/projects';
import { t } from '../../i18n';

const props = defineProps<{
  workspace: string;
  project: ProjectDetail;
}>();

const emit = defineEmits<{
  updated: [project: ProjectDetail];
  reload: [];
}>();

const message = useMessage();

const form = ref<ProjectPermissions>(normalizeProjectPermissions(props.project.permissions));
const baseline = ref(JSON.stringify(form.value));
const saving = ref(false);
const error = ref('');
const versionConflict = ref(false);
const members = ref<{ id: string; name: string; email?: string; role: string; status: string }[]>([]);
const sharedAuths = ref<PluginAccount[]>([]);
const membersError = ref('');
const authsError = ref('');

let saveGeneration = 0;
let catalogGeneration = 0;
let catalogController = new AbortController();

function syncFromProject(project: ProjectDetail) {
  const normalized = normalizeProjectPermissions(project.permissions);
  form.value = normalized;
  baseline.value = JSON.stringify(normalized);
  error.value = '';
  versionConflict.value = false;
}

watch(
  () => [props.project.id, props.project.version, JSON.stringify(props.project.permissions)],
  () => {
    syncFromProject(props.project);
  },
  { immediate: true },
);

async function loadWorkspaceCatalog() {
  const g = ++catalogGeneration;
  catalogController.abort();
  catalogController = new AbortController();
  const signal = catalogController.signal;
  const ws = props.workspace;
  membersError.value = '';
  authsError.value = '';

  const [memberRes, authRes] = await Promise.allSettled([
    (async () => {
      const collected: { id: string; name: string; email?: string; role: string; status: string }[] = [];
      const seen = new Set<string>();
      for (let page = 1; page <= 20; page++) {
        const res = await workspaceSettings.members(ws, page, signal);
        if (signal.aborted || g !== catalogGeneration || ws !== props.workspace) return collected;
        for (const row of res.items) {
          if (!seen.has(row.id)) {
            seen.add(row.id);
            collected.push(row);
          }
        }
        if (!res.items.length || collected.length >= res.total) break;
      }
      return collected;
    })(),
    pluginsApi.shared(ws),
  ]);

  if (g !== catalogGeneration || ws !== props.workspace || signal.aborted) return;

  if (memberRes.status === 'fulfilled') {
    members.value = memberRes.value;
  } else {
    membersError.value =
      memberRes.reason instanceof Error ? memberRes.reason.message : t('projects.permissions.membersLoadFailed');
  }

  if (authRes.status === 'fulfilled') {
    sharedAuths.value = authRes.value.items || [];
  } else {
    authsError.value =
      authRes.reason instanceof Error ? authRes.reason.message : t('projects.permissions.authsLoadFailed');
  }
}

watch(() => props.workspace, () => { void loadWorkspaceCatalog(); }, { immediate: true });

const canManage = computed(() => props.project.can_manage);
const dirty = computed(() => JSON.stringify(form.value) !== baseline.value);

const memberModeOptions = computed(() => [
  { label: t('projects.permissions.memberMode.workspace'), value: 'workspace' },
  { label: t('projects.permissions.memberMode.allowlist'), value: 'allowlist' },
  { label: t('projects.permissions.memberMode.denylist'), value: 'denylist' },
]);

const toolModeOptions = computed(() => [
  { label: t('projects.permissions.toolMode.allow_all'), value: 'allow_all' },
  { label: t('projects.permissions.toolMode.read_only'), value: 'read_only' },
  { label: t('projects.permissions.toolMode.allowlist'), value: 'allowlist' },
  { label: t('projects.permissions.toolMode.denylist'), value: 'denylist' },
]);

const memberOptions = computed(() => {
  const known = new Map<string, string>();
  for (const m of members.value) {
    known.set(m.id, m.email ? `${m.name} (${m.email})` : m.name);
  }
  for (const id of [...form.value.member_access.allow_user_ids, ...form.value.member_access.deny_user_ids]) {
    if (!known.has(id)) known.set(id, id);
  }
  return Array.from(known, ([value, label]) => ({ value, label }));
});

const authOptions = computed(() => {
  const known = new Map<string, string>();
  for (const acc of sharedAuths.value) {
    if (!acc.authorization_id) continue;
    const authId = acc.authorization_id;
    known.set(authId, acc.external_account ? `${acc.name} (${acc.external_account})` : acc.name);
  }
  for (const id of form.value.allowed_authorization_ids) {
    if (!known.has(id)) known.set(id, id);
  }
  return Array.from(known, ([value, label]) => ({ value, label }));
});

function sanitizeTools(values: string[]): string[] {
  return Array.from(new Set(values.map(v => v.trim()).filter(Boolean))).slice(0, 200);
}

async function save(): Promise<boolean> {
  if (!canManage.value || saving.value || !dirty.value) return false;
  const g = ++saveGeneration;
  const ws = props.workspace;
  const projectId = props.project.id;
  saving.value = true;
  error.value = '';
  versionConflict.value = false;
  const payload: ProjectPermissions = {
    member_access: {
      mode: form.value.member_access.mode,
      allow_user_ids: Array.from(new Set(form.value.member_access.allow_user_ids)),
      deny_user_ids: Array.from(new Set(form.value.member_access.deny_user_ids)),
      allow_channel_principals: form.value.member_access.allow_channel_principals,
    },
    tool_policy: {
      mode: form.value.tool_policy.mode,
      allowed_tools: sanitizeTools(form.value.tool_policy.allowed_tools),
      denied_tools: sanitizeTools(form.value.tool_policy.denied_tools),
      require_explicit_authorization: form.value.tool_policy.require_explicit_authorization,
    },
    enforce_authorization_whitelist: form.value.enforce_authorization_whitelist,
    allowed_authorization_ids: Array.from(new Set(form.value.allowed_authorization_ids)),
    execution_policy: {
      allow_handoff_within_project: form.value.execution_policy.allow_handoff_within_project,
      require_human_confirmation_for_writes: form.value.execution_policy.require_human_confirmation_for_writes,
    },
  };
  try {
    const updated = await projectsApi.update(ws, projectId, {
      version: props.project.version,
      permissions: payload,
    });
    if (g !== saveGeneration || ws !== props.workspace || projectId !== props.project.id) return false;
    message.success(t('projects.permissions.savedToast'));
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
  getLabel: () => t('projects.tabs.permissions'),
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
  <section class="proj-perm-stack">
    <div class="proj-section-intro">
      <h3>{{ t('projects.permissions.title') }}</h3>
      <p>{{ t('projects.permissions.subtitle') }}</p>
    </div>

    <NAlert v-if="error" type="error" role="alert">
      <div class="proj-alert-row">
        <span>{{ error }}</span>
        <NButton v-if="versionConflict" size="tiny" secondary @click="emit('reload')">
          {{ t('projects.action.reload') }}
        </NButton>
      </div>
    </NAlert>
    <NAlert v-if="membersError" type="warning">{{ membersError }}</NAlert>
    <NAlert v-if="authsError" type="warning">{{ authsError }}</NAlert>

    <NForm label-placement="top" :disabled="!canManage || saving">
      <div class="proj-perm-card">
        <h4>{{ t('projects.permissions.memberSection') }}</h4>
        <NFormItem :label="t('projects.permissions.memberModeLabel')">
          <NSelect
            v-model:value="form.member_access.mode"
            :options="memberModeOptions"
            data-testid="project-member-mode"
          />
        </NFormItem>
        <NFormItem v-if="form.member_access.mode === 'allowlist'" :label="t('projects.permissions.allowUsersLabel')">
          <NSelect
            v-model:value="form.member_access.allow_user_ids"
            multiple
            filterable
            :options="memberOptions"
            :placeholder="t('projects.permissions.allowUsersPlaceholder')"
          />
        </NFormItem>
        <NFormItem
          v-if="form.member_access.mode === 'allowlist' || form.member_access.mode === 'denylist'"
          :label="t('projects.permissions.denyUsersLabel')"
        >
          <NSelect
            v-model:value="form.member_access.deny_user_ids"
            multiple
            filterable
            :options="memberOptions"
            :placeholder="t('projects.permissions.denyUsersPlaceholder')"
          />
        </NFormItem>
        <div class="proj-switch-row">
          <div class="proj-switch-meta">
            <strong>{{ t('projects.permissions.allowChannelPrincipals') }}</strong>
            <span>{{ t('projects.permissions.allowChannelPrincipalsHint') }}</span>
          </div>
          <NSwitch v-model:value="form.member_access.allow_channel_principals" :disabled="!canManage || saving" />
        </div>
      </div>

      <div class="proj-perm-card">
        <h4>{{ t('projects.permissions.toolSection') }}</h4>
        <NFormItem :label="t('projects.permissions.toolModeLabel')">
          <NSelect
            v-model:value="form.tool_policy.mode"
            :options="toolModeOptions"
            data-testid="project-tool-mode"
          />
        </NFormItem>
        <NAlert v-if="form.tool_policy.mode === 'read_only'" type="info" style="margin-bottom: 12px;">
          {{ t('projects.permissions.readOnlyHint') }}
        </NAlert>
        <NFormItem v-if="form.tool_policy.mode === 'allowlist'" :label="t('projects.permissions.allowedToolsLabel')">
          <NDynamicTags
            v-model:value="form.tool_policy.allowed_tools"
            :disabled="!canManage || saving"
            :input-props="{ placeholder: t('projects.permissions.allowedToolsPlaceholder') }"
          />
        </NFormItem>
        <NFormItem :label="t('projects.permissions.deniedToolsLabel')">
          <NDynamicTags
            v-model:value="form.tool_policy.denied_tools"
            :disabled="!canManage || saving"
            :input-props="{ placeholder: t('projects.permissions.deniedToolsPlaceholder') }"
          />
        </NFormItem>
        <div class="proj-switch-row">
          <div class="proj-switch-meta">
            <strong>{{ t('projects.permissions.requireExplicitAuth') }}</strong>
            <span>{{ t('projects.permissions.requireExplicitAuthHint') }}</span>
          </div>
          <NSwitch v-model:value="form.tool_policy.require_explicit_authorization" :disabled="!canManage || saving" />
        </div>
      </div>

      <div class="proj-perm-card">
        <h4>{{ t('projects.permissions.authWhitelistSection') }}</h4>
        <div class="proj-switch-row">
          <div class="proj-switch-meta">
            <strong>{{ t('projects.permissions.enforceAuthWhitelist') }}</strong>
            <span>{{ t('projects.permissions.enforceAuthWhitelistHint') }}</span>
          </div>
          <NSwitch v-model:value="form.enforce_authorization_whitelist" :disabled="!canManage || saving" />
        </div>
        <NFormItem v-if="form.enforce_authorization_whitelist" :label="t('projects.permissions.allowedAuthIdsLabel')">
          <NSelect
            v-model:value="form.allowed_authorization_ids"
            multiple
            filterable
            :options="authOptions"
            :placeholder="t('projects.permissions.allowedAuthIdsPlaceholder')"
          />
        </NFormItem>
      </div>

      <div class="proj-perm-card">
        <h4>{{ t('projects.permissions.executionSection') }}</h4>
        <div class="proj-switch-row">
          <div class="proj-switch-meta">
            <strong>{{ t('projects.permissions.allowHandoffWithinProject') }}</strong>
            <span>{{ t('projects.permissions.allowHandoffWithinProjectHint') }}</span>
          </div>
          <NSwitch v-model:value="form.execution_policy.allow_handoff_within_project" :disabled="!canManage || saving" />
        </div>
        <div class="proj-switch-row">
          <div class="proj-switch-meta">
            <strong>{{ t('projects.permissions.requireHumanConfirmationForWrites') }}</strong>
            <span>{{ t('projects.permissions.requireHumanConfirmationForWritesHint') }}</span>
          </div>
          <NSwitch
            v-model:value="form.execution_policy.require_human_confirmation_for_writes"
            :disabled="!canManage || saving"
          />
        </div>
      </div>
    </NForm>

    <div v-if="canManage" class="proj-perm-actions">
      <NButton v-if="dirty" size="small" :disabled="saving" @click="syncFromProject(project)">
        {{ t('projects.action.cancel') }}
      </NButton>
      <NButton
        size="small"
        type="primary"
        data-testid="save-project-permissions"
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
.proj-perm-stack {
  display: flex;
  flex-direction: column;
  gap: 16px;
}
.proj-section-intro h3 {
  margin: 0 0 4px;
  font-size: 15px;
  font-weight: 600;
  color: var(--id-text-primary);
}
.proj-section-intro p {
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
.proj-perm-card {
  display: flex;
  flex-direction: column;
  gap: 12px;
  padding: 16px 18px;
  margin-bottom: 14px;
  background: var(--id-bg-surface);
  border: 1px solid var(--id-border-subtle);
  border-radius: var(--id-radius-lg);
}
.proj-perm-card h4 {
  margin: 0;
  font-size: 14px;
  font-weight: 600;
  color: var(--id-text-primary);
}
.proj-switch-row {
  display: flex;
  align-items: flex-start;
  justify-content: space-between;
  gap: 16px;
  padding: 6px 0;
}
.proj-switch-meta {
  display: flex;
  flex-direction: column;
  gap: 2px;
  min-width: 0;
}
.proj-switch-meta strong {
  font-size: 13px;
  font-weight: 500;
  color: var(--id-text-primary);
}
.proj-switch-meta span {
  font-size: 12px;
  color: var(--id-text-muted);
  line-height: 1.5;
}
.proj-perm-actions {
  display: flex;
  justify-content: flex-end;
  gap: 8px;
}
</style>
