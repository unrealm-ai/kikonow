<script setup lang="ts">
import { computed, onUnmounted, ref, watch } from 'vue';
import { NAlert, NButton, NDrawer, NDrawerContent, NEmpty, NInput, NSelect, NSwitch } from 'naive-ui';
import {
  adminSessionsApi,
  type AdminSessionDetail,
  type AdminSessionMode,
  type AdminSessionSource,
  type AdminSessionStatusFilter,
  type AdminSessionSummary,
  type AdminSessionTurnStatus,
} from '../api/admin-sessions';
import { mergeEvents, projectEvents, type SessionEvent } from '../api/manager';
import SessionMarkdown from '../components/SessionMarkdown.vue';
import SessionToolCall from '../components/SessionToolCall.vue';
import { copyText } from '../utils/clipboard';
import { eventText } from '../utils/session-presentation';
import { formatDateTime, listSeparator, t } from '../i18n';

const props = defineProps<{
  accountFilter?: { id: string; name: string } | undefined;
}>();
const emit = defineEmits<{
  'clear-account-filter': [];
}>();

const items = ref<AdminSessionSummary[]>([]);
const nextCursor = ref('');
let appliedListQuery = new URLSearchParams();
const loading = ref(false);
const error = ref('');

const q = ref('');
const mode = ref<AdminSessionMode | null>(null);
const source = ref<AdminSessionSource | null>(null);
const status = ref<AdminSessionStatusFilter | null>(null);
const from = ref('');
const to = ref('');

let listController: AbortController | undefined;
let detailController: AbortController | undefined;
let eventsController: AbortController | undefined;

const activeSessionId = ref('');
const detail = ref<AdminSessionDetail | null>(null);
const detailLoading = ref(false);
const detailError = ref('');
const events = ref<SessionEvent[]>([]);
const eventsNextCursor = ref('');
const eventsLoading = ref(false);
const eventsError = ref('');
const selectedTurnId = ref<string>('');
const showToolsAndStatus = ref(true);
const copyNotice = ref('');
let copyNoticeTimer: ReturnType<typeof setTimeout> | undefined;

const modeLabels = computed<Record<AdminSessionMode, string>>(() => ({
  chat: t('settings.sessions.mode.chat'),
  task: t('settings.sessions.mode.task'),
}));

const sourceLabels = computed<Record<AdminSessionSource, string>>(() => ({
  web: t('settings.sessions.source.web'),
  web_group: t('settings.sessions.source.webGroup'),
  feishu: t('settings.sessions.source.feishu'),
  dingtalk: t('settings.sessions.source.dingtalk'),
  wecom: t('settings.sessions.source.wecom'),
  trigger: t('settings.sessions.source.trigger'),
  debug: t('settings.sessions.source.debug'),
  workspace_mcp: t('settings.sessions.source.workspaceMcp'),
  task_space: t('settings.sessions.source.taskSpace'),
}));

const statusLabels = computed<Record<AdminSessionTurnStatus | 'error' | 'idle', string>>(() => ({
  error: t('settings.sessions.status.error'),
  running: t('settings.sessions.status.running'),
  stopping: t('settings.sessions.status.stopping'),
  completed: t('settings.sessions.status.completed'),
  failed: t('settings.sessions.status.failed'),
  interrupted: t('settings.sessions.status.interrupted'),
  canceled: t('settings.sessions.status.canceled'),
  idle: t('settings.sessions.status.idle'),
}));

const modeOptions = computed(() =>
  (['chat', 'task'] as const).map(value => ({ value, label: modeLabels.value[value] })),
);

const sourceOptions = computed(() =>
  (['web', 'web_group', 'feishu', 'dingtalk', 'wecom', 'trigger', 'debug', 'workspace_mcp', 'task_space'] as const).map(
    value => ({ value, label: sourceLabels.value[value] }),
  ),
);

const statusOptions = computed(() =>
  (['error', 'running', 'completed', 'failed', 'interrupted', 'canceled'] as const).map(value => ({
    value,
    label: statusLabels.value[value],
  })),
);

function statusTone(latest: AdminSessionTurnStatus | null, hasError: boolean): string {
  if (hasError || latest === 'failed' || latest === 'interrupted') return 'warning';
  if (latest === 'completed') return 'success';
  if (latest === 'running' || latest === 'stopping') return 'info';
  return 'muted';
}

function statusDisplay(latest: AdminSessionTurnStatus | null, hasError: boolean): string {
  if (latest) return statusLabels.value[latest] || latest;
  if (hasError) return statusLabels.value.error;
  return statusLabels.value.idle;
}

const formatTimestamp = (value: string) =>
  formatDateTime(value, { dateStyle: 'medium', timeStyle: 'short' }, value);

function buildListQuery(): URLSearchParams {
  const params = new URLSearchParams({ limit: '20' });
  if (props.accountFilter?.id) params.set('account_id', props.accountFilter.id);
  if (q.value.trim()) params.set('q', q.value.trim());
  if (mode.value) params.set('mode', mode.value);
  if (source.value) params.set('source', source.value);
  if (status.value) params.set('status', status.value);
  if (from.value) params.set('from', new Date(from.value + 'T00:00:00').toISOString());
  if (to.value) {
    const end = new Date(to.value + 'T00:00:00');
    end.setDate(end.getDate() + 1);
    params.set('to', end.toISOString());
  }
  return params;
}

async function loadList(cursor = '') {
  listController?.abort();
  const active = (listController = new AbortController());
  const signal = active.signal;
  loading.value = true;
  error.value = '';
  if (!cursor) {
    items.value = [];
    nextCursor.value = '';
  }
  try {
    // A cursor belongs to the filters that produced it, even if the form has since changed.
    const query = cursor ? new URLSearchParams(appliedListQuery) : buildListQuery();
    if (cursor) query.set('cursor', cursor);
    const page = await adminSessionsApi.list(query, signal);
    if (signal.aborted) return;
    if (!cursor) appliedListQuery = query;
    if (cursor && page.next_cursor && page.next_cursor === cursor) {
      throw new Error(t('settings.sessions.cursorStuck'));
    }
    items.value = cursor ? [...items.value, ...page.items] : page.items;
    nextCursor.value = page.next_cursor || '';
  } catch (e) {
    if (!signal.aborted) {
      error.value = e instanceof Error ? e.message : t('settings.sessions.loadFailed');
    }
  } finally {
    if (!signal.aborted) loading.value = false;
  }
}

function resetFilters() {
  q.value = '';
  mode.value = null;
  source.value = null;
  status.value = null;
  from.value = '';
  to.value = '';
  if (props.accountFilter) {
    emit('clear-account-filter');
  } else {
    void loadList();
  }
}

async function loadSessionEvents(sessionId: string, cursor = '') {
  eventsController?.abort();
  const active = (eventsController = new AbortController());
  const signal = active.signal;
  eventsLoading.value = true;
  eventsError.value = '';
  if (!cursor) {
    events.value = [];
    eventsNextCursor.value = '';
  }
  try {
    const params = new URLSearchParams({ direction: 'backward', limit: '80' });
    if (selectedTurnId.value) params.set('turn_id', selectedTurnId.value);
    if (cursor) params.set('cursor', cursor);
    const page = await adminSessionsApi.events(sessionId, params, signal);
    if (signal.aborted || activeSessionId.value !== sessionId) return;
    if (cursor && page.next_cursor && page.next_cursor === cursor) {
      throw new Error(t('settings.sessions.cursorStuck'));
    }
    events.value = mergeEvents(cursor ? events.value : [], page.items, sessionId);
    eventsNextCursor.value = page.next_cursor || '';
  } catch (e) {
    if (!signal.aborted && activeSessionId.value === sessionId) {
      eventsError.value = e instanceof Error ? e.message : t('settings.sessions.loadFailed');
    }
  } finally {
    if (!signal.aborted && activeSessionId.value === sessionId) eventsLoading.value = false;
  }
}

async function openSession(sessionId: string) {
  detailController?.abort();
  eventsController?.abort();
  activeSessionId.value = sessionId;
  selectedTurnId.value = '';
  detail.value = null;
  detailError.value = '';
  events.value = [];
  eventsNextCursor.value = '';
  eventsError.value = '';
  const active = (detailController = new AbortController());
  const signal = active.signal;
  detailLoading.value = true;
  const eventsPromise = loadSessionEvents(sessionId);
  try {
    const loaded = await adminSessionsApi.get(sessionId, signal);
    if (signal.aborted || activeSessionId.value !== sessionId) return;
    detail.value = loaded;
  } catch (e) {
    if (!signal.aborted && activeSessionId.value === sessionId) {
      detailError.value = e instanceof Error ? e.message : t('settings.sessions.loadFailed');
    }
  } finally {
    if (!signal.aborted && activeSessionId.value === sessionId) detailLoading.value = false;
  }
  await eventsPromise;
}

function closeDrawer() {
  detailController?.abort();
  eventsController?.abort();
  activeSessionId.value = '';
  detail.value = null;
  events.value = [];
  eventsNextCursor.value = '';
  selectedTurnId.value = '';
  detailError.value = '';
  eventsError.value = '';
}

function selectTurn(turnId: string) {
  if (!activeSessionId.value || selectedTurnId.value === turnId) return;
  selectedTurnId.value = turnId;
  void loadSessionEvents(activeSessionId.value);
}

async function copyId(value: string) {
  try {
    await copyText(value);
    copyNotice.value = t('settings.sessions.copiedNotice');
    if (copyNoticeTimer) clearTimeout(copyNoticeTimer);
    copyNoticeTimer = setTimeout(() => {
      copyNotice.value = '';
    }, 2000);
  } catch {
    copyNotice.value = '';
  }
}

const projectedRows = computed(() => {
  const projected = projectEvents(events.value);
  return projected.filter(row => {
    if (row.type === 'user.message' || row.type === 'input.updated' || row.type === 'agent.message') return true;
    if (row.type === 'session.error') return true;
    if (row.type === 'turn.updated') {
      return row.status === 'failed' || row.status === 'interrupted' || !!row.error;
    }
    if (!showToolsAndStatus.value) return false;
    return (
      row.type === 'agent.tool_use' ||
      row.type === 'agent.tool_result' ||
      row.type === 'agent.thinking' ||
      row.type === 'work_item.notice' ||
      row.type === 'session.requires_action'
    );
  });
});

function isInputRow(row: SessionEvent): boolean {
  return row.type === 'user.message' || row.type === 'input.updated';
}

function isUserInputRow(row: SessionEvent): boolean {
  if (!isInputRow(row)) return false;
  const kind = typeof row.source_kind === 'string' ? row.source_kind : 'user';
  return kind === '' || kind === 'user';
}

function isToolRow(row: SessionEvent): boolean {
  return row.type === 'agent.tool_use' || row.type === 'agent.tool_result';
}

function attachmentNames(row: SessionEvent): string {
  if (!row.attachments?.length) return '';
  return row.attachments
    .map(a => a.name || a.path || '')
    .filter(Boolean)
    .join(listSeparator());
}

const selectedTurnError = computed(() => {
  const turns = detail.value?.turns || [];
  if (selectedTurnId.value) {
    return turns.find(item => item.id === selectedTurnId.value && item.error) || null;
  }
  for (let i = turns.length - 1; i >= 0; i -= 1) {
    if (turns[i]?.error) return turns[i]!;
  }
  return null;
});

watch(
  () => props.accountFilter?.id || '',
  () => {
    void loadList();
  },
  { immediate: true },
);

onUnmounted(() => {
  listController?.abort();
  detailController?.abort();
  eventsController?.abort();
  if (copyNoticeTimer) clearTimeout(copyNoticeTimer);
});
</script>

<template>
  <section class="inspector">
    <header class="inspector-header">
      <div class="inspector-title-copy">
        <h2 class="inspector-title">{{ t('settings.sessions.title') }}</h2>
        <p class="sub-desc">{{ t('settings.sessions.desc') }}</p>
      </div>
      <NButton size="small" secondary :loading="loading" @click="loadList()">{{ t('common.action.refresh') }}</NButton>
    </header>

    <div v-if="accountFilter" class="account-filter-banner">
      <span>{{ t('settings.sessions.filterAccountNotice', { name: accountFilter.name }) }}</span>
      <NButton size="tiny" secondary @click="emit('clear-account-filter')">{{ t('settings.sessions.clearAccountFilter') }}</NButton>
    </div>

    <div class="settings-card inspector-toolbar-card">
      <div class="inspector-search-row">
        <NInput
          v-model:value="q"
          size="small"
          clearable
          :placeholder="t('settings.sessions.searchPlaceholder')"
          @keyup.enter="loadList()"
          @clear="q = ''; loadList()"
        />
        <NButton size="small" type="primary" :loading="loading" @click="loadList()">{{ t('settings.sessions.filterApply') }}</NButton>
        <NButton size="small" secondary :disabled="loading" @click="resetFilters">{{ t('settings.sessions.filterReset') }}</NButton>
      </div>
      <div class="inspector-filters-row">
        <NSelect v-model:value="mode" size="small" clearable :placeholder="t('settings.sessions.filterAllModes')" :options="modeOptions" />
        <NSelect v-model:value="source" size="small" clearable :placeholder="t('settings.sessions.filterAllSources')" :options="sourceOptions" />
        <NSelect v-model:value="status" size="small" clearable :placeholder="t('settings.sessions.filterAllStatuses')" :options="statusOptions" />
        <label class="date-filter-field">
          <span>{{ t('settings.sessions.filterStartDate') }}</span>
          <input v-model="from" type="date" class="date-input">
        </label>
        <label class="date-filter-field">
          <span>{{ t('settings.sessions.filterEndDate') }}</span>
          <input v-model="to" type="date" class="date-input">
        </label>
      </div>
    </div>

    <NAlert v-if="error" type="error">{{ error }}</NAlert>

    <div v-if="loading && !items.length" class="settings-card inspector-empty-card">
      <p class="sub-desc">{{ t('settings.sessions.loading') }}</p>
    </div>
    <div v-else-if="!items.length && !error" class="settings-card inspector-empty-card">
      <NEmpty :description="t('settings.sessions.empty')" />
    </div>
    <div v-else class="sessions-list">
      <article v-for="item in items" :key="item.id" class="session-row-card" @click="openSession(item.id)">
        <div class="session-row-top">
          <div class="session-badges">
            <span class="neutral-pill">{{ modeLabels[item.mode] }}</span>
            <span class="neutral-pill">{{ sourceLabels[item.source] }}</span>
            <span class="status-pill" :class="'status-pill--' + statusTone(item.latest_turn_status, item.has_error)">
              <span class="status-dot" :class="'dot--' + statusTone(item.latest_turn_status, item.has_error)"></span>
              <span>{{ statusDisplay(item.latest_turn_status, item.has_error) }}</span>
            </span>
            <span class="neutral-pill tabular-num">{{ t('settings.sessions.turnCount', { count: item.turn_count }) }}</span>
          </div>
          <div class="session-row-actions">
            <span class="mono-text tabular-num muted-text">{{ formatTimestamp(item.last_activity_at) }}</span>
            <NButton size="tiny" secondary @click.stop="openSession(item.id)">{{ t('settings.sessions.actionInspect') }}</NButton>
          </div>
        </div>

        <div class="session-row-heading">
          <strong class="session-row-title">{{ item.title || t('settings.sessions.untitled') }}</strong>
          <span class="session-meta-inline">
            {{ item.agent_name }} · {{ item.model_name || t('settings.sessions.unknownModel') }} · {{ item.workspace_name }}
          </span>
        </div>

        <div class="session-row-actor">
          <template v-if="item.account_name || item.account_contact">
            <span>{{ item.account_name || item.account_contact }}</span>
            <span v-if="item.account_name && item.account_contact" class="mono-text muted-text">{{ item.account_contact }}</span>
          </template>
          <span v-else class="muted-text">{{ t('settings.sessions.externalActor') }}</span>
        </div>

        <div class="session-preview-box">
          <p v-if="item.preview_input" class="session-preview-line">
            <span class="preview-tag preview-tag--input">{{ t('settings.sessions.previewInputLabel') }}</span>
            <span class="preview-text">{{ item.preview_input }}</span>
          </p>
          <p v-if="item.preview_reply" class="session-preview-line">
            <span class="preview-tag preview-tag--reply">{{ t('settings.sessions.previewReplyLabel') }}</span>
            <span class="preview-text">{{ item.preview_reply }}</span>
          </p>
          <p v-if="!item.preview_input && !item.preview_reply" class="sub-desc">{{ t('settings.sessions.previewEmpty') }}</p>
        </div>
      </article>
    </div>

    <div v-if="nextCursor" class="inspector-load-more">
      <NButton secondary :loading="loading" @click="loadList(nextCursor)">{{ t('settings.shared.loadMore') }}</NButton>
    </div>

    <NDrawer :show="!!activeSessionId" :width="'min(1040px, 96vw)'" @update:show="show => { if (!show) closeDrawer(); }">
      <NDrawerContent :title="detail?.session.title || t('settings.sessions.drawerTitle')" closable>
        <div class="drawer-stack">
          <div class="drawer-actions-bar">
            <div class="drawer-id-actions">
              <NButton v-if="activeSessionId" size="tiny" secondary @click="copyId(activeSessionId)">{{ t('settings.sessions.copySessionId') }}</NButton>
              <NButton v-if="detail?.session.conversation_id" size="tiny" secondary @click="copyId(detail.session.conversation_id)">{{ t('settings.sessions.copyConversationId') }}</NButton>
              <span v-if="copyNotice" class="copy-notice">{{ copyNotice }}</span>
            </div>
            <div class="drawer-right-controls">
              <label class="tools-toggle">
                <NSwitch v-model:value="showToolsAndStatus" size="small" />
                <span>{{ t('settings.sessions.showToolsAndStatus') }}</span>
              </label>
              <NButton size="tiny" secondary :loading="detailLoading || eventsLoading" @click="activeSessionId && openSession(activeSessionId)">{{ t('common.action.refresh') }}</NButton>
            </div>
          </div>

          <NAlert v-if="detailError" type="error">{{ detailError }}</NAlert>

          <div v-if="detail" class="drawer-meta-grid">
            <div class="meta-cell">
              <span class="meta-label">{{ t('settings.sessions.metaUser') }}</span>
              <strong>{{ detail.session.account_name || detail.session.account_contact || t('settings.sessions.externalActor') }}</strong>
              <span v-if="detail.session.account_name && detail.session.account_contact" class="mono-text muted-text">{{ detail.session.account_contact }}</span>
            </div>
            <div class="meta-cell">
              <span class="meta-label">{{ t('settings.sessions.metaEmployee') }}</span>
              <strong>{{ detail.session.agent_name }}</strong>
              <span class="muted-text">{{ detail.session.workspace_name }}</span>
            </div>
            <div class="meta-cell">
              <span class="meta-label">{{ t('settings.sessions.metaSource') }}</span>
              <strong>{{ modeLabels[detail.session.mode] }} · {{ sourceLabels[detail.session.source] }}</strong>
              <span class="muted-text">{{ t(`settings.sessions.lifecycle.${detail.session.lifecycle}`) }}</span>
            </div>
            <div class="meta-cell">
              <span class="meta-label">{{ t('settings.sessions.metaModel') }}</span>
              <strong>{{ detail.session.model_name || t('settings.sessions.unknownModel') }}</strong>
              <span class="mono-text muted-text">{{ detail.session.harness }}</span>
            </div>
            <div class="meta-cell">
              <span class="meta-label">{{ t('settings.sessions.metaActivity') }}</span>
              <strong class="mono-text tabular-num">{{ formatTimestamp(detail.session.last_activity_at) }}</strong>
              <span class="mono-text muted-text">{{ detail.session.id }}</span>
            </div>
          </div>

          <div v-if="detail && detail.related_sessions.length > 1" class="drawer-strip">
            <span class="strip-label">{{ t('settings.sessions.relatedSessionsLabel', { count: detail.related_sessions.length }) }}</span>
            <div class="strip-buttons">
              <NButton
                v-for="rel in detail.related_sessions"
                :key="rel.id"
                size="tiny"
                :type="rel.id === activeSessionId ? 'primary' : rel.has_error ? 'warning' : 'default'"
                :secondary="rel.id !== activeSessionId"
                @click="rel.id !== activeSessionId && openSession(rel.id)"
              >
                {{ rel.mode === 'chat' ? t('settings.sessions.relatedChatLabel') : (rel.title || t('settings.sessions.relatedTaskLabel')) }}
                · {{ t('settings.sessions.turnCount', { count: rel.turn_count }) }}
              </NButton>
            </div>
          </div>

          <div v-if="detail && detail.turns.length > 0" class="drawer-strip">
            <span class="strip-label">{{ t('settings.sessions.turnsLabel') }}</span>
            <div class="strip-buttons">
              <NButton
                size="tiny"
                :type="selectedTurnId === '' ? 'primary' : 'default'"
                :secondary="selectedTurnId !== ''"
                @click="selectTurn('')"
              >
                {{ t('settings.sessions.allTurns') }}
              </NButton>
              <NButton
                v-for="turn in detail.turns"
                :key="turn.id"
                size="tiny"
                :type="selectedTurnId === turn.id ? 'primary' : (turn.status === 'failed' || turn.status === 'interrupted') ? 'warning' : 'default'"
                :secondary="selectedTurnId !== turn.id"
                @click="selectTurn(turn.id)"
              >
                {{ t('settings.sessions.turnChip', { no: turn.turn_no }) }} · {{ statusLabels[turn.status] || turn.status }}
              </NButton>
            </div>
          </div>

          <NAlert v-if="selectedTurnError" type="warning">
            <strong>{{ t('settings.sessions.turnFailedBanner', { status: statusLabels[selectedTurnError.status] || selectedTurnError.status }) }}</strong>
            <p class="error-detail-copy">{{ [selectedTurnError.error?.code, selectedTurnError.error?.message].filter(Boolean).join(' · ') }}</p>
          </NAlert>

          <NAlert v-if="eventsError" type="error">{{ eventsError }}</NAlert>

          <div v-if="eventsNextCursor" class="load-earlier-bar">
            <NButton size="small" secondary :loading="eventsLoading" @click="loadSessionEvents(activeSessionId, eventsNextCursor)">
              {{ t('settings.sessions.loadEarlier') }}
            </NButton>
          </div>

          <div v-if="(detailLoading || eventsLoading) && !projectedRows.length" class="inspector-empty-card">
            <p class="sub-desc">{{ t('settings.sessions.loadingDetail') }}</p>
          </div>
          <div v-else-if="!projectedRows.length && !eventsError" class="inspector-empty-card">
            <NEmpty :description="t('settings.sessions.emptyEvents')" />
          </div>
          <div v-else class="timeline">
            <article
              v-for="row in projectedRows"
              :key="`${row.type}:${row.seq}`"
              class="timeline-item"
              :class="{
                'timeline-item--user': isUserInputRow(row),
                'timeline-item--system': isInputRow(row) && !isUserInputRow(row),
                'timeline-item--assistant': row.type === 'agent.message',
                'timeline-item--error': row.type === 'session.error' || row.type === 'turn.updated',
              }"
            >
              <header class="timeline-head">
                <strong class="timeline-role">
                  <template v-if="isUserInputRow(row)">{{ t('settings.sessions.roleUser') }}</template>
                  <template v-else-if="isInputRow(row)">{{ t('settings.sessions.roleSystemInput') }}</template>
                  <template v-else-if="row.type === 'agent.message'">{{ t('settings.sessions.roleAssistant') }}</template>
                  <template v-else-if="row.type === 'agent.thinking'">{{ t('settings.sessions.roleThinking') }}</template>
                  <template v-else-if="row.type === 'session.error' || row.type === 'turn.updated'">{{ t('settings.sessions.roleError') }}</template>
                  <template v-else-if="!isToolRow(row)">{{ t('settings.sessions.roleNotice') }}</template>
                </strong>
                <span class="mono-text tabular-num muted-text">{{ formatTimestamp(row.occurred_at) }}</span>
              </header>

              <template v-if="isToolRow(row)">
                <SessionToolCall :event="row" />
              </template>
              <template v-else-if="row.type === 'agent.message'">
                <SessionMarkdown :text="eventText(row)" />
              </template>
              <template v-else-if="row.type === 'agent.thinking'">
                <details class="thinking-box">
                  <summary>{{ t('settings.sessions.thinkingSummary') }}</summary>
                  <pre class="plain-text-body">{{ eventText(row) }}</pre>
                </details>
              </template>
              <template v-else-if="row.type === 'session.error' || row.type === 'turn.updated'">
                <p class="error-detail-copy">{{ eventText(row) }}</p>
              </template>
              <template v-else-if="row.type === 'session.requires_action'">
                <p class="plain-text-body">{{ row.action?.title || '' }} {{ row.action?.message || '' }}</p>
              </template>
              <template v-else>
                <pre class="plain-text-body">{{ eventText(row) }}</pre>
                <p v-if="attachmentNames(row)" class="attachment-note">{{ t('settings.sessions.attachmentsLabel', { names: attachmentNames(row) }) }}</p>
              </template>
            </article>
          </div>
        </div>
      </NDrawerContent>
    </NDrawer>
  </section>
</template>

<style scoped>
.inspector {
  display: flex;
  flex-direction: column;
  gap: 14px;
  min-width: 0;
}
.inspector-header {
  display: flex;
  align-items: flex-start;
  justify-content: space-between;
  flex-wrap: wrap;
  gap: 12px 16px;
}
.inspector-title-copy {
  display: flex;
  flex-direction: column;
  gap: 4px;
  min-width: 0;
}
.inspector-title {
  margin: 0;
  font-size: 18px;
  font-weight: 600;
  color: var(--id-text-primary);
}
.account-filter-banner {
  display: flex;
  align-items: center;
  justify-content: space-between;
  gap: 12px;
  flex-wrap: wrap;
  padding: 10px 14px;
  border-radius: var(--id-radius-md);
  background: var(--id-bg-subtle);
  border: 1px solid var(--id-border-subtle);
  font-size: 13px;
  color: var(--id-text-primary);
}
.inspector-toolbar-card {
  padding: 14px 16px;
  display: flex;
  flex-direction: column;
  gap: 10px;
}
.inspector-search-row {
  display: flex;
  align-items: center;
  gap: 8px;
  flex-wrap: wrap;
}
.inspector-search-row > :first-child {
  flex: 1 1 260px;
  min-width: 0;
}
.inspector-filters-row {
  display: flex;
  align-items: center;
  flex-wrap: wrap;
  gap: 10px;
}
.inspector-filters-row :deep(.n-select) {
  width: 152px;
}
.date-filter-field {
  display: inline-flex;
  align-items: center;
  gap: 6px;
  font-size: 12px;
  color: var(--id-text-secondary);
}
.date-input {
  height: 28px;
  padding: 0 8px;
  border: 1px solid var(--id-border-subtle);
  border-radius: var(--id-radius-md);
  background: var(--id-bg-surface);
  color: var(--id-text-primary);
  font-size: 12px;
  font-family: var(--id-font-sans);
  outline: none;
}
.inspector-empty-card {
  padding: 36px 20px;
  display: flex;
  align-items: center;
  justify-content: center;
}
.sessions-list {
  display: flex;
  flex-direction: column;
  gap: 10px;
}
.session-row-card {
  background: var(--id-bg-surface);
  border: 1px solid var(--id-border-subtle);
  border-radius: var(--id-radius-lg);
  padding: 14px 16px;
  display: flex;
  flex-direction: column;
  gap: 8px;
  cursor: pointer;
  transition: border-color 0.15s ease, background-color 0.15s ease;
}
.session-row-card:hover {
  border-color: var(--id-border-strong);
  background: var(--id-bg-canvas);
}
.session-row-top {
  display: flex;
  align-items: center;
  justify-content: space-between;
  gap: 10px;
  flex-wrap: wrap;
}
.session-badges,
.session-row-actions {
  display: flex;
  align-items: center;
  gap: 8px;
  flex-wrap: wrap;
}
.session-row-heading {
  display: flex;
  align-items: baseline;
  justify-content: space-between;
  gap: 12px;
  flex-wrap: wrap;
}
.session-row-title {
  font-size: 14px;
  font-weight: 600;
  color: var(--id-text-primary);
}
.session-meta-inline {
  font-size: 12px;
  color: var(--id-text-secondary);
}
.session-row-actor {
  display: flex;
  align-items: center;
  gap: 8px;
  flex-wrap: wrap;
  font-size: 12px;
  color: var(--id-text-secondary);
}
.session-preview-box {
  background: var(--id-bg-subtle);
  border: 1px solid var(--id-border-hairline);
  border-radius: var(--id-radius-md);
  padding: 10px 12px;
  display: flex;
  flex-direction: column;
  gap: 6px;
}
.session-preview-line {
  margin: 0;
  display: flex;
  align-items: baseline;
  gap: 8px;
  font-size: 13px;
  line-height: 1.5;
  color: var(--id-text-primary);
}
.preview-tag {
  flex: none;
  font-size: 11px;
  font-weight: 600;
  padding: 1px 6px;
  border-radius: 4px;
}
.preview-tag--input {
  background: var(--id-bg-muted);
  color: var(--id-text-secondary);
}
.preview-tag--reply {
  background: rgba(21, 159, 115, 0.12);
  color: var(--id-accent-primary);
}
.preview-text {
  min-width: 0;
  overflow: hidden;
  display: -webkit-box;
  -webkit-line-clamp: 2;
  -webkit-box-orient: vertical;
  overflow-wrap: anywhere;
}
.inspector-load-more,
.load-earlier-bar {
  display: flex;
  justify-content: center;
}
.drawer-stack {
  display: flex;
  flex-direction: column;
  gap: 14px;
}
.drawer-actions-bar {
  display: flex;
  align-items: center;
  justify-content: space-between;
  gap: 10px;
  flex-wrap: wrap;
}
.drawer-id-actions,
.drawer-right-controls {
  display: flex;
  align-items: center;
  gap: 8px;
  flex-wrap: wrap;
}
.copy-notice {
  font-size: 12px;
  color: var(--id-status-success);
}
.tools-toggle {
  display: inline-flex;
  align-items: center;
  gap: 6px;
  font-size: 12px;
  color: var(--id-text-secondary);
  cursor: pointer;
}
.drawer-meta-grid {
  display: grid;
  grid-template-columns: repeat(auto-fit, minmax(175px, 1fr));
  gap: 10px;
  padding: 12px 14px;
  border-radius: var(--id-radius-md);
  background: var(--id-bg-subtle);
  border: 1px solid var(--id-border-subtle);
}
.meta-cell {
  display: flex;
  flex-direction: column;
  gap: 2px;
  min-width: 0;
  font-size: 12px;
}
.meta-cell strong {
  color: var(--id-text-primary);
  overflow-wrap: anywhere;
}
.meta-label {
  color: var(--id-text-muted);
  font-size: 11px;
}
.drawer-strip {
  display: flex;
  flex-direction: column;
  gap: 6px;
}
.strip-label {
  font-size: 12px;
  font-weight: 500;
  color: var(--id-text-secondary);
}
.strip-buttons {
  display: flex;
  align-items: center;
  gap: 6px;
  flex-wrap: wrap;
}
.timeline {
  display: flex;
  flex-direction: column;
  gap: 12px;
}
.timeline-item {
  border: 1px solid var(--id-border-subtle);
  border-radius: var(--id-radius-md);
  padding: 12px 14px;
  background: var(--id-bg-surface);
  display: flex;
  flex-direction: column;
  gap: 8px;
}
.timeline-item--user {
  background: var(--id-bg-subtle);
}
.timeline-item--system {
  background: var(--id-bg-canvas);
}
.timeline-item--error {
  border-color: var(--id-status-danger);
}
.timeline-head {
  display: flex;
  align-items: center;
  justify-content: space-between;
  gap: 8px;
  font-size: 12px;
}
.timeline-role {
  color: var(--id-text-secondary);
  font-weight: 600;
}
.plain-text-body {
  margin: 0;
  white-space: pre-wrap;
  overflow-wrap: anywhere;
  font-family: var(--id-font-sans);
  font-size: 13.5px;
  line-height: 1.6;
  color: var(--id-text-primary);
}
.attachment-note {
  margin: 0;
  font-size: 12px;
  color: var(--id-text-secondary);
}
.error-detail-copy {
  margin: 4px 0 0;
  font-size: 13px;
  color: var(--id-status-danger);
  overflow-wrap: anywhere;
}
.thinking-box summary {
  cursor: pointer;
  font-size: 12px;
  color: var(--id-text-secondary);
}
.thinking-box .plain-text-body {
  margin-top: 8px;
  font-size: 12.5px;
  color: var(--id-text-secondary);
}

@media (max-width: 760px) {
  .inspector-filters-row :deep(.n-select),
  .date-filter-field {
    width: 100%;
  }
  .date-input {
    flex: 1;
  }
}
</style>

<style scoped src="../components/workspace-settings-shared.css"></style>
