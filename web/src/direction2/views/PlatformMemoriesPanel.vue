<script setup lang="ts">
import { computed, onUnmounted, reactive, ref, watch } from 'vue';
import { NAlert, NButton, NInput, NSelect, NSkeleton, NTag, useMessage } from 'naive-ui';
import { activeWorkspaceId } from '../api/client';
import {
  memoriesApi,
  type EmployeeMemory,
  type MemoryKind,
  type OrgLookupResult,
  type TaskMemoryRecord,
} from '../api/memories';
import { formatDateTime, t } from '../i18n';

const props = defineProps<{
  employeeId: string;
  canManage: boolean;
}>();

const message = useMessage();
const loading = ref(false);
const saving = ref(false);
const error = ref('');
const searchQuery = ref('');
const kindFilter = ref<string>('');
const memories = ref<EmployeeMemory[]>([]);
const taskMemories = ref<TaskMemoryRecord[]>([]);
const orgSummary = ref<OrgLookupResult | null>(null);

const draft = reactive({
  memory_kind: 'episodic' as MemoryKind,
  subject_key: '',
  title: '',
  content: '',
});

let controller: AbortController | undefined;

const kindFilterOptions = computed(() => [
  { label: t('workforce.memories.kindAll'), value: '' },
  { label: t('workforce.memories.kindEpisodic'), value: 'episodic' },
  { label: t('workforce.memories.kindOrg'), value: 'org' },
  { label: t('workforce.memories.kindTaskCard'), value: 'task_card' },
]);

const createKindOptions = computed(() => [
  { label: t('workforce.memories.kindEpisodic'), value: 'episodic' },
  { label: t('workforce.memories.kindOrg'), value: 'org' },
  { label: t('workforce.memories.kindTaskCard'), value: 'task_card' },
]);

function kindLabel(kind: MemoryKind): string {
  switch (kind) {
    case 'episodic':
      return t('workforce.memories.kindEpisodic');
    case 'org':
      return t('workforce.memories.kindOrg');
    case 'task_card':
      return t('workforce.memories.kindTaskCard');
  }
}

async function load() {
  const workspaceId = activeWorkspaceId.value;
  if (!workspaceId || !props.employeeId) return;
  controller?.abort();
  controller = new AbortController();
  loading.value = true;
  error.value = '';
  try {
    const q = searchQuery.value.trim();
    const [memRes, taskRes, orgRes] = await Promise.all([
      memoriesApi.list(
        workspaceId,
        props.employeeId,
        {
          ...(q ? { q } : {}),
          ...(kindFilter.value ? { kind: kindFilter.value } : {}),
          limit: 30,
        },
        controller.signal,
      ),
      memoriesApi.recallTasks(workspaceId, props.employeeId, q, controller.signal),
      memoriesApi.orgLookup(workspaceId, props.employeeId, q, controller.signal),
    ]);
    memories.value = memRes.items;
    taskMemories.value = taskRes.items;
    orgSummary.value = orgRes;
  } catch (e) {
    if (e instanceof Error && e.name === 'AbortError') return;
    error.value = e instanceof Error ? e.message : t('workforce.memories.loadFailed');
  } finally {
    loading.value = false;
  }
}

watch(
  () => [activeWorkspaceId.value, props.employeeId, kindFilter.value],
  () => { void load(); },
  { immediate: true },
);

onUnmounted(() => {
  controller?.abort();
});

async function createMemory() {
  const workspaceId = activeWorkspaceId.value;
  if (!workspaceId || !props.employeeId || !props.canManage || saving.value) return;
  if (!draft.title.trim() || !draft.content.trim()) {
    message.warning(t('workforce.memories.requiredFields'));
    return;
  }
  saving.value = true;
  error.value = '';
  try {
    await memoriesApi.upsert(workspaceId, props.employeeId, {
      memory_kind: draft.memory_kind,
      ...(draft.subject_key.trim() ? { subject_key: draft.subject_key.trim() } : {}),
      title: draft.title.trim(),
      content: draft.content.trim(),
    });
    draft.subject_key = '';
    draft.title = '';
    draft.content = '';
    message.success(t('workforce.memories.saved'));
    await load();
  } catch (e) {
    error.value = e instanceof Error ? e.message : t('workforce.memories.saveFailed');
  } finally {
    saving.value = false;
  }
}

async function deleteMemory(id: string) {
  const workspaceId = activeWorkspaceId.value;
  if (!workspaceId || !props.employeeId || !props.canManage) return;
  try {
    await memoriesApi.remove(workspaceId, props.employeeId, id);
    memories.value = memories.value.filter(item => item.id !== id);
    message.success(t('workforce.memories.deleted'));
  } catch (e) {
    error.value = e instanceof Error ? e.message : t('workforce.memories.deleteFailed');
  }
}
</script>

<template>
  <section class="memories-panel">
    <header class="memories-header">
      <div>
        <h3>{{ t('workforce.memories.heading') }}</h3>
        <p class="memories-subtitle">{{ t('workforce.memories.subtitle') }}</p>
      </div>
      <div class="memories-toolbar">
        <NInput
          v-model:value="searchQuery"
          size="small"
          clearable
          :placeholder="t('workforce.memories.searchPlaceholder')"
          @keyup.enter="load()"
        />
        <NSelect
          v-model:value="kindFilter"
          size="small"
          :options="kindFilterOptions"
          style="width: 150px;"
        />
        <NButton size="small" :loading="loading" @click="load()">
          {{ t('common.action.refresh') }}
        </NButton>
      </div>
    </header>

    <NAlert v-if="error" type="error" :show-icon="false">{{ error }}</NAlert>

    <article v-if="canManage" class="memory-composer">
      <h4>{{ t('workforce.memories.composerHeading') }}</h4>
      <div class="composer-row">
        <NSelect v-model:value="draft.memory_kind" size="small" :options="createKindOptions" style="width: 160px;" />
        <NInput v-model:value="draft.subject_key" size="small" :placeholder="t('workforce.memories.subjectKeyPlaceholder')" />
        <NInput v-model:value="draft.title" size="small" :placeholder="t('workforce.memories.titlePlaceholder')" />
      </div>
      <NInput
        v-model:value="draft.content"
        type="textarea"
        :autosize="{ minRows: 2, maxRows: 5 }"
        size="small"
        :placeholder="t('workforce.memories.contentPlaceholder')"
      />
      <div class="composer-actions">
        <NButton type="primary" size="small" :loading="saving" @click="createMemory()">
          {{ t('workforce.memories.addAction') }}
        </NButton>
      </div>
    </article>

    <NSkeleton v-if="loading" text :repeat="5" />

    <template v-else>
      <div class="memories-section">
        <h4>{{ t('workforce.memories.listHeading', { count: memories.length }) }}</h4>
        <p v-if="memories.length === 0" class="empty-note">{{ t('workforce.memories.empty') }}</p>
        <div v-else class="memory-cards">
          <article v-for="item in memories" :key="item.id" class="memory-card">
            <div class="memory-card-head">
              <div class="memory-card-title">
                <NTag size="tiny" type="info">{{ kindLabel(item.memory_kind) }}</NTag>
                <strong>{{ item.title }}</strong>
                <span v-if="item.subject_key" class="subject-pill">{{ item.subject_key }}</span>
              </div>
              <div class="memory-card-actions">
                <span class="memory-time">{{ formatDateTime(item.updated_at) }}</span>
                <NButton v-if="canManage" size="tiny" quaternary type="error" @click="deleteMemory(item.id)">
                  {{ t('common.action.delete') }}
                </NButton>
              </div>
            </div>
            <p class="memory-body">{{ item.content }}</p>
          </article>
        </div>
      </div>

      <div v-if="taskMemories.length" class="memories-section">
        <h4>{{ t('workforce.memories.taskRecallHeading', { count: taskMemories.length }) }}</h4>
        <div class="memory-cards">
          <article v-for="task in taskMemories" :key="task.task_id" class="memory-card">
            <div class="memory-card-head">
              <div class="memory-card-title">
                <strong>{{ task.title }}</strong>
                <NTag size="tiny">{{ task.state }}</NTag>
                <NTag v-if="task.latest_plan_version > 0" size="tiny" type="info">
                  {{ t('workforce.memories.planVersion', { version: task.latest_plan_version }) }}
                </NTag>
                <NTag v-if="task.review_verdict" size="tiny" :type="task.review_verdict === 'approved' ? 'success' : 'error'">
                  {{ task.review_verdict }}
                </NTag>
              </div>
              <span class="memory-time">{{ formatDateTime(task.updated_at) }}</span>
            </div>
            <p v-if="task.plan_summary" class="memory-body">{{ task.plan_summary }}</p>
            <p v-if="task.result" class="memory-body">{{ task.result }}</p>
          </article>
        </div>
      </div>

      <div v-if="orgSummary" class="memories-section">
        <h4>{{ t('workforce.memories.orgHeading') }}</h4>
        <div class="org-summary-strip">
          <NTag size="small">{{ t('workforce.memories.orgPeopleCount', { count: orgSummary.people.length }) }}</NTag>
          <NTag size="small">{{ t('workforce.memories.orgDepartmentsCount', { count: orgSummary.departments.length }) }}</NTag>
          <NTag size="small" type="success">{{ t('workforce.memories.orgEmployeesCount', { count: orgSummary.employees.length }) }}</NTag>
        </div>
      </div>
    </template>
  </section>
</template>

<style scoped>
.memories-panel {
  display: flex;
  flex-direction: column;
  gap: 14px;
}

.memories-header {
  display: flex;
  align-items: flex-start;
  justify-content: space-between;
  gap: 12px;
  flex-wrap: wrap;
}

.memories-header h3 {
  margin: 0;
  font-size: 16px;
  font-weight: 600;
}

.memories-subtitle {
  margin: 4px 0 0;
  font-size: 13px;
  color: var(--d2-text-secondary, #6b7280);
}

.memories-toolbar {
  display: flex;
  align-items: center;
  gap: 8px;
  flex-wrap: wrap;
}

.memory-composer {
  padding: 14px 16px;
  border-radius: 12px;
  border: 1px solid var(--d2-border-subtle, #e5e7eb);
  background: var(--d2-surface-card, #ffffff);
  display: flex;
  flex-direction: column;
  gap: 10px;
}

.memory-composer h4,
.memories-section h4 {
  margin: 0;
  font-size: 14px;
  font-weight: 600;
}

.composer-row {
  display: grid;
  grid-template-columns: 160px 1fr 1fr;
  gap: 8px;
}

.composer-actions {
  display: flex;
  justify-content: flex-end;
}

.memories-section {
  display: flex;
  flex-direction: column;
  gap: 8px;
}

.memory-cards {
  display: flex;
  flex-direction: column;
  gap: 8px;
}

.memory-card {
  padding: 12px 14px;
  border-radius: 10px;
  border: 1px solid var(--d2-border-subtle, #e5e7eb);
  background: var(--d2-surface-card, #ffffff);
  display: flex;
  flex-direction: column;
  gap: 6px;
}

.memory-card-head {
  display: flex;
  align-items: center;
  justify-content: space-between;
  gap: 8px;
  flex-wrap: wrap;
}

.memory-card-title {
  display: flex;
  align-items: center;
  gap: 6px;
  flex-wrap: wrap;
  font-size: 13px;
}

.memory-card-actions {
  display: flex;
  align-items: center;
  gap: 8px;
}

.subject-pill {
  font-family: ui-monospace, SFMono-Regular, Menlo, monospace;
  font-size: 11px;
  padding: 1px 6px;
  border-radius: 6px;
  background: var(--d2-surface-muted, #f3f4f6);
  color: var(--d2-text-secondary, #4b5563);
}

.memory-time,
.empty-note {
  margin: 0;
  font-size: 12px;
  color: var(--d2-text-secondary, #6b7280);
}

.memory-body {
  margin: 0;
  font-size: 13px;
  line-height: 1.5;
  white-space: pre-wrap;
}

.org-summary-strip {
  display: flex;
  align-items: center;
  gap: 8px;
  flex-wrap: wrap;
}
</style>
