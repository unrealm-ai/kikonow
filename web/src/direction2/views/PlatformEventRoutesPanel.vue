<script setup lang="ts">
import { computed, onUnmounted, reactive, ref, watch } from 'vue';
import { NAlert, NButton, NInput, NSelect, NSkeleton, NSwitch, NTag, useMessage } from 'naive-ui';
import { activeWorkspaceId } from '../api/client';
import { allPages } from '../api/capabilities';
import { agentsApi, type Agent } from '../api/agents';
import {
  eventRoutesApi,
  type EventMatchOp,
  type EventSourceKind,
  type WorkspaceEventDelivery,
  type WorkspaceEventRoute,
} from '../api/event-routes';
import { copyText } from '../utils/clipboard';
import { formatDateTime, t } from '../i18n';

const message = useMessage();
const loading = ref(false);
const saving = ref(false);
const error = ref('');
const routes = ref<WorkspaceEventRoute[]>([]);
const deliveries = ref<WorkspaceEventDelivery[]>([]);
const agents = ref<Agent[]>([]);

const draft = reactive({
  name: '',
  source_kind: 'webhook' as EventSourceKind,
  event_type: '',
  rule_path: '',
  rule_op: 'eq' as EventMatchOp,
  rule_value: '',
  target_agent_id: '',
  prompt_template: '',
  secret: '',
});

let controller: AbortController | undefined;

const webhookURL = computed(() => {
  const ws = activeWorkspaceId.value;
  if (!ws || typeof window === 'undefined') return '';
  return `${window.location.origin}/api/v1/webhooks/workspaces/${ws}/events`;
});

const sourceOptions = computed(() => [
  { label: t('resources.events.sourceWebhook'), value: 'webhook' },
  { label: t('resources.events.sourceGithub'), value: 'github' },
  { label: t('resources.events.sourceGitlab'), value: 'gitlab' },
  { label: t('resources.events.sourceFeishu'), value: 'feishu' },
  { label: t('resources.events.sourceDingtalk'), value: 'dingtalk' },
  { label: t('resources.events.sourceCustom'), value: 'custom' },
]);

const opOptions = computed(() => [
  { label: t('resources.events.opEq'), value: 'eq' },
  { label: t('resources.events.opNeq'), value: 'neq' },
  { label: t('resources.events.opContains'), value: 'contains' },
  { label: t('resources.events.opPrefix'), value: 'prefix' },
  { label: t('resources.events.opExists'), value: 'exists' },
]);

const agentOptions = computed(() => agents.value.map(a => ({ label: a.name, value: a.id })));

async function load() {
  const ws = activeWorkspaceId.value;
  if (!ws) return;
  controller?.abort();
  controller = new AbortController();
  loading.value = true;
  error.value = '';
  try {
    const [routesRes, deliveriesRes, agentList] = await Promise.all([
      eventRoutesApi.listRoutes(ws, controller.signal),
      eventRoutesApi.listDeliveries(ws, 20, controller.signal),
      allPages(page => agentsApi.list(ws, page, controller?.signal)),
    ]);
    routes.value = routesRes.items;
    deliveries.value = deliveriesRes.items;
    agents.value = agentList;
  } catch (e) {
    if (e instanceof Error && e.name === 'AbortError') return;
    error.value = e instanceof Error ? e.message : t('resources.events.loadFailed');
  } finally {
    loading.value = false;
  }
}

watch(
  () => activeWorkspaceId.value,
  () => { void load(); },
  { immediate: true },
);

onUnmounted(() => {
  controller?.abort();
});

async function copyEndpoint() {
  if (!webhookURL.value) return;
  await copyText(webhookURL.value);
  message.success(t('resources.events.endpointCopied'));
}

async function createRoute() {
  const ws = activeWorkspaceId.value;
  if (!ws || saving.value) return;
  if (!draft.name.trim() || !draft.target_agent_id) {
    message.warning(t('resources.events.requiredFields'));
    return;
  }
  saving.value = true;
  error.value = '';
  try {
    const rules = draft.rule_path.trim()
      ? [{ path: draft.rule_path.trim(), op: draft.rule_op, value: draft.rule_value.trim() }]
      : [];
    await eventRoutesApi.createRoute(ws, {
      name: draft.name.trim(),
      source_kind: draft.source_kind,
      event_type: draft.event_type.trim(),
      match_rules: rules,
      target_agent_id: draft.target_agent_id,
      prompt_template: draft.prompt_template.trim(),
      ...(draft.secret.trim() ? { secret: draft.secret.trim() } : {}),
    });
    draft.name = '';
    draft.event_type = '';
    draft.rule_path = '';
    draft.rule_value = '';
    draft.prompt_template = '';
    draft.secret = '';
    message.success(t('resources.events.routeCreated'));
    await load();
  } catch (e) {
    error.value = e instanceof Error ? e.message : t('resources.events.saveFailed');
  } finally {
    saving.value = false;
  }
}

async function toggleEnabled(route: WorkspaceEventRoute, enabled: boolean) {
  const ws = activeWorkspaceId.value;
  if (!ws) return;
  try {
    const updated = await eventRoutesApi.updateRoute(ws, route.id, { enabled });
    routes.value = routes.value.map(item => (item.id === route.id ? updated : item));
  } catch (e) {
    error.value = e instanceof Error ? e.message : t('resources.events.saveFailed');
  }
}

async function deleteRoute(id: string) {
  const ws = activeWorkspaceId.value;
  if (!ws) return;
  try {
    await eventRoutesApi.deleteRoute(ws, id);
    routes.value = routes.value.filter(item => item.id !== id);
    message.success(t('resources.events.routeDeleted'));
  } catch (e) {
    error.value = e instanceof Error ? e.message : t('resources.events.deleteFailed');
  }
}
</script>

<template>
  <section class="event-routes-panel">
    <header class="events-header">
      <div>
        <h3>{{ t('resources.events.heading') }}</h3>
        <p class="events-subtitle">{{ t('resources.events.subtitle') }}</p>
      </div>
      <div class="events-endpoint-box">
        <code class="endpoint-code">{{ webhookURL }}</code>
        <NButton size="small" @click="copyEndpoint()">{{ t('resources.events.copyEndpoint') }}</NButton>
        <NButton size="small" quaternary :loading="loading" @click="load()">{{ t('common.action.refresh') }}</NButton>
      </div>
    </header>

    <NAlert v-if="error" type="error" :show-icon="false">{{ error }}</NAlert>

    <article class="route-composer">
      <h4>{{ t('resources.events.createHeading') }}</h4>
      <div class="route-form-grid">
        <NInput v-model:value="draft.name" size="small" :placeholder="t('resources.events.namePlaceholder')" />
        <NSelect v-model:value="draft.source_kind" size="small" :options="sourceOptions" />
        <NInput v-model:value="draft.event_type" size="small" :placeholder="t('resources.events.eventTypePlaceholder')" />
        <NSelect
          v-model:value="draft.target_agent_id"
          size="small"
          filterable
          :options="agentOptions"
          :placeholder="t('resources.events.targetAgentPlaceholder')"
        />
      </div>
      <div class="route-form-grid">
        <NInput v-model:value="draft.rule_path" size="small" :placeholder="t('resources.events.rulePathPlaceholder')" />
        <NSelect v-model:value="draft.rule_op" size="small" :options="opOptions" />
        <NInput v-model:value="draft.rule_value" size="small" :placeholder="t('resources.events.ruleValuePlaceholder')" />
        <NInput v-model:value="draft.secret" type="password" size="small" :placeholder="t('resources.events.secretPlaceholder')" />
      </div>
      <NInput
        v-model:value="draft.prompt_template"
        type="textarea"
        :autosize="{ minRows: 2, maxRows: 4 }"
        size="small"
        :placeholder="t('resources.events.promptPlaceholder')"
      />
      <div class="composer-actions">
        <NButton type="primary" size="small" :loading="saving" @click="createRoute()">
          {{ t('resources.events.createAction') }}
        </NButton>
      </div>
    </article>

    <NSkeleton v-if="loading" text :repeat="5" />

    <template v-else>
      <div class="events-section">
        <h4>{{ t('resources.events.routesListHeading', { count: routes.length }) }}</h4>
        <p v-if="routes.length === 0" class="empty-note">{{ t('resources.events.routesEmpty') }}</p>
        <div v-else class="event-cards">
          <article v-for="route in routes" :key="route.id" class="event-card">
            <div class="event-card-head">
              <div class="event-card-title">
                <strong>{{ route.name }}</strong>
                <NTag size="tiny" type="info">{{ route.source_kind }}</NTag>
                <NTag v-if="route.event_type" size="tiny">{{ route.event_type }}</NTag>
                <NTag v-if="route.has_secret" size="tiny" type="success">{{ t('resources.events.secretEnabled') }}</NTag>
              </div>
              <div class="event-card-actions">
                <span class="agent-pill">{{ route.target_agent_name || route.target_agent_id }}</span>
                <NSwitch :value="route.enabled" size="small" @update:value="val => toggleEnabled(route, val)" />
                <NButton size="tiny" quaternary type="error" @click="deleteRoute(route.id)">
                  {{ t('common.action.delete') }}
                </NButton>
              </div>
            </div>
            <div v-if="route.match_rules.length" class="rules-strip">
              <NTag v-for="(rule, idx) in route.match_rules" :key="idx" size="tiny" type="warning">
                {{ rule.path }} {{ rule.op }} {{ rule.value || '' }}
              </NTag>
            </div>
          </article>
        </div>
      </div>

      <div class="events-section">
        <h4>{{ t('resources.events.deliveriesHeading', { count: deliveries.length }) }}</h4>
        <p v-if="deliveries.length === 0" class="empty-note">{{ t('resources.events.deliveriesEmpty') }}</p>
        <div v-else class="event-cards">
          <article v-for="del in deliveries" :key="del.id" class="event-card">
            <div class="event-card-head">
              <div class="event-card-title">
                <NTag size="tiny" :type="del.status === 'matched' ? 'success' : del.status === 'failed' ? 'error' : 'default'">
                  {{ del.status }}
                </NTag>
                <span>{{ del.source_kind }} · {{ del.event_type || t('resources.events.anyEventType') }}</span>
                <span v-if="del.route_name" class="agent-pill">{{ del.route_name }}</span>
              </div>
              <span class="event-time">{{ formatDateTime(del.received_at) }}</span>
            </div>
          </article>
        </div>
      </div>
    </template>
  </section>
</template>

<style scoped>
.event-routes-panel {
  display: flex;
  flex-direction: column;
  gap: 14px;
}

.events-header {
  display: flex;
  align-items: flex-start;
  justify-content: space-between;
  gap: 12px;
  flex-wrap: wrap;
}

.events-header h3 {
  margin: 0;
  font-size: 16px;
  font-weight: 600;
}

.events-subtitle {
  margin: 4px 0 0;
  font-size: 13px;
  color: var(--d2-text-secondary, #6b7280);
}

.events-endpoint-box {
  display: flex;
  align-items: center;
  gap: 8px;
  flex-wrap: wrap;
}

.endpoint-code {
  font-family: ui-monospace, SFMono-Regular, Menlo, monospace;
  font-size: 12px;
  padding: 4px 8px;
  border-radius: 6px;
  background: var(--d2-surface-muted, #f3f4f6);
}

.route-composer {
  padding: 14px 16px;
  border-radius: 12px;
  border: 1px solid var(--d2-border-subtle, #e5e7eb);
  background: var(--d2-surface-card, #ffffff);
  display: flex;
  flex-direction: column;
  gap: 10px;
}

.route-composer h4,
.events-section h4 {
  margin: 0;
  font-size: 14px;
  font-weight: 600;
}

.route-form-grid {
  display: grid;
  grid-template-columns: repeat(auto-fit, minmax(180px, 1fr));
  gap: 8px;
}

.composer-actions {
  display: flex;
  justify-content: flex-end;
}

.events-section {
  display: flex;
  flex-direction: column;
  gap: 8px;
}

.event-cards {
  display: flex;
  flex-direction: column;
  gap: 8px;
}

.event-card {
  padding: 12px 14px;
  border-radius: 10px;
  border: 1px solid var(--d2-border-subtle, #e5e7eb);
  background: var(--d2-surface-card, #ffffff);
  display: flex;
  flex-direction: column;
  gap: 6px;
}

.event-card-head {
  display: flex;
  align-items: center;
  justify-content: space-between;
  gap: 8px;
  flex-wrap: wrap;
}

.event-card-title,
.event-card-actions,
.rules-strip {
  display: flex;
  align-items: center;
  gap: 6px;
  flex-wrap: wrap;
  font-size: 13px;
}

.agent-pill {
  font-size: 12px;
  padding: 2px 8px;
  border-radius: 999px;
  background: var(--d2-surface-muted, #f3f4f6);
}

.event-time,
.empty-note {
  margin: 0;
  font-size: 12px;
  color: var(--d2-text-secondary, #6b7280);
}
</style>
