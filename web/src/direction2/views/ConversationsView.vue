<script setup lang="ts">
import { computed, onMounted, ref, watch } from 'vue';
import { NButton, NEmpty, NInput, NSkeleton, useMessage } from 'naive-ui';
import D2EmployeeAvatar from '../components/D2EmployeeAvatar.vue';
import EmployeeSingleChatBox from '../components/EmployeeSingleChatBox.vue';
import { chatApi } from '../api';
import { useI18n, type MessageKey } from '../i18n';
import { useWorkbenchFullscreen } from '../composables/useWorkbenchFullscreen';
import type { DigitalEmployee, EmployeeConversationSession, ChatEmployeeSummaryItem } from '../types';

const { t } = useI18n();
const workbenchFullscreen = useWorkbenchFullscreen();

const props = defineProps<{
  selectedEmployeeId?: string | undefined;
}>();

const emit = defineEmits<{
  navigate: [target: string, param?: string, targetId?: string];
}>();

const message = useMessage();
const searchQuery = ref('');
const chatEntries = ref<ChatEmployeeSummaryItem[]>([]);
const activeEmployeeId = ref<string>(props.selectedEmployeeId || '');
const mobileActivePane = ref<'list' | 'chat'>(props.selectedEmployeeId ? 'chat' : 'list');
const isLoading = ref(false);
const hasLoadedOnce = ref(false);
const loadErrorState = ref<{ key: MessageKey } | { raw: string } | null>(null);
const loadError = computed<string | null>(() => !loadErrorState.value ? null : 'key' in loadErrorState.value ? t(loadErrorState.value.key) : loadErrorState.value.raw);

async function loadChatDirectory() {
  isLoading.value = true;
  loadErrorState.value = null;
  try {
    const list = await chatApi.listChatEmployeesSummary();
    chatEntries.value = list;
    if (props.selectedEmployeeId && list.some(item => item.employee.id === props.selectedEmployeeId)) {
      activeEmployeeId.value = props.selectedEmployeeId;
      mobileActivePane.value = 'chat';
    } else if (!activeEmployeeId.value && list.length > 0) {
      activeEmployeeId.value = list[0]!.employee.id;
    }
    hasLoadedOnce.value = true;
  } catch (err) {
    loadErrorState.value = err instanceof Error ? { raw: err.message } : { key: 'chat.conversations.error.loadDirectoryFailed' };
    if (hasLoadedOnce.value && loadError.value) {
      message.error(loadError.value);
    }
  } finally {
    isLoading.value = false;
  }
}

onMounted(loadChatDirectory);

watch(
  () => props.selectedEmployeeId,
  id => {
    if (id) {
      activeEmployeeId.value = id;
      mobileActivePane.value = 'chat';
    }
  },
  { immediate: true }
);

const employees = computed(() => chatEntries.value.map(item => item.employee));

const filteredEmployees = computed(() => {
  const q = searchQuery.value.trim().toLowerCase();
  if (!q) return employees.value;
  return employees.value.filter(
    e => e.name.toLowerCase().includes(q) || e.role.toLowerCase().includes(q)
  );
});

const selectedEmployee = computed<DigitalEmployee | undefined>(() => {
  return (
    employees.value.find(e => e.id === activeEmployeeId.value) ||
    employees.value[0]
  );
});

function selectEmployee(emp: DigitalEmployee) {
  activeEmployeeId.value = emp.id;
  mobileActivePane.value = 'chat';
}

function onTurnCompleted(updatedSession: EmployeeConversationSession) {
  const idx = chatEntries.value.findIndex(item => item.employee.id === updatedSession.employeeId);
  if (idx >= 0) {
    const last = updatedSession.messages[updatedSession.messages.length - 1];
    chatEntries.value[idx]!.sessionSummary = {
      id: updatedSession.id,
      employeeId: updatedSession.employeeId,
      title: updatedSession.title,
      updatedAt: updatedSession.updatedAt,
      lastMessagePreview: last?.content || '',
      lastMessageTime: last?.time || updatedSession.updatedAt,
      totalMessages: updatedSession.totalMessages ?? updatedSession.messages.length,
      sessionTasksCount: updatedSession.sessionTasks.length,
      activeExecutionId: updatedSession.activeExecutionId
    };
  }
}
</script>

<template>
  <div class="d2-conversations-page">
    <div v-if="isLoading && !hasLoadedOnce" class="conversations-layout skeleton-conv-layout">
      <div class="chat-employee-sidebar skeleton-sidebar">
        <div class="sidebar-header">
          <NSkeleton text style="width: 60%; height: 18px;" />
          <NSkeleton text style="width: 100%; height: 30px; border-radius: 999px; margin-top: 8px;" />
        </div>
        <div class="sidebar-emp-list">
          <div v-for="i in 3" :key="i" class="skeleton-emp-item">
            <NSkeleton circle style="width: 36px; height: 36px; flex-shrink: 0;" />
            <div style="flex: 1; display: flex; flex-direction: column; gap: 6px;">
              <NSkeleton text style="width: 65%; height: 14px;" />
              <NSkeleton text style="width: 90%; height: 12px;" />
            </div>
          </div>
        </div>
      </div>
      <div class="conv-main-slot skeleton-chat-slot">
        <div class="skeleton-chat-head">
          <NSkeleton text style="width: 220px; height: 36px; border-radius: 999px; margin: 0 auto;" />
        </div>
        <div class="skeleton-chat-body">
          <NSkeleton text style="width: 56%; height: 54px; border-radius: 18px;" />
          <NSkeleton text style="width: 42%; height: 42px; border-radius: 18px; align-self: flex-end;" />
          <NSkeleton text style="width: 64%; height: 64px; border-radius: 18px;" />
        </div>
      </div>
    </div>

    <div v-else-if="loadError && !hasLoadedOnce" class="error-state-card">
      <div class="error-state-title">{{ t('chat.conversations.error.title') }}</div>
      <div class="error-state-desc">{{ loadError }}</div>
      <NButton type="primary" round size="small" :loading="isLoading" @click="loadChatDirectory()">
        {{ t('chat.conversations.error.retry') }}
      </NButton>
    </div>

    <div v-else class="conversations-layout" :class="`mobile-pane-${mobileActivePane}`">
      <aside class="chat-employee-sidebar">
        <div class="sidebar-header">
          <div
            v-if="selectedEmployee || workbenchFullscreen?.isFullscreen.value"
            class="sh-top"
            :class="{ 'is-exit-only': !selectedEmployee }"
          >
            <button
              v-if="selectedEmployee"
              type="button"
              class="gb-manage-btn"
              :title="t('chat.conversations.manageCurrentEmployee')"
              @click="emit('navigate', 'employees', 'overview', selectedEmployee?.id)"
            >
              {{ t('chat.conversations.manageCurrentEmployee') }}
            </button>
            <button
              v-if="workbenchFullscreen?.isFullscreen.value"
              type="button"
              class="sh-fullscreen-exit-btn"
              :aria-label="t('shell.workbench.exit')"
              :title="t('shell.workbench.exitHint')"
              @click="workbenchFullscreen.setFullscreen(false)"
            >
              <svg width="15" height="15" viewBox="0 0 20 20" fill="none" stroke="currentColor" stroke-width="1.65" stroke-linecap="round" stroke-linejoin="round" aria-hidden="true">
                <path d="M7.5 3.5v2.3a1.7 1.7 0 0 1-1.7 1.7H3.5" />
                <path d="M16.5 7.5h-2.3a1.7 1.7 0 0 1-1.7-1.7V3.5" />
                <path d="M12.5 16.5v-2.3a1.7 1.7 0 0 1 1.7-1.7h2.3" />
                <path d="M3.5 12.5h2.3a1.7 1.7 0 0 1 1.7 1.7v2.3" />
              </svg>
            </button>
          </div>
          <NInput
            v-model:value="searchQuery"
            size="small"
            class="gb-sidebar-search"
            :placeholder="t('chat.conversations.sidebar.searchPlaceholder')"
            clearable
          >
            <template #prefix>
              <svg width="13.5" height="13.5" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2" stroke-linecap="round" stroke-linejoin="round" class="sidebar-search-icon" aria-hidden="true">
                <circle cx="11" cy="11" r="8" /><path d="m21 21-4.3-4.3" />
              </svg>
            </template>
          </NInput>
        </div>

        <div class="sidebar-emp-list">
          <div v-if="filteredEmployees.length === 0" class="sidebar-empty">
            <NEmpty :description="t('chat.conversations.sidebar.empty')" size="small" />
          </div>
          <button
            v-for="emp in filteredEmployees"
            :key="emp.id"
            type="button"
            class="sidebar-emp-item"
            :class="{ active: emp.id === selectedEmployee?.id }"
            :title="emp.name"
            @click="selectEmployee(emp)"
          >
            <D2EmployeeAvatar :name="emp.name" :preset="emp.avatar" :identity-key="emp.id" size="sm" />
            <span class="emp-item-name-text">{{ emp.name }}</span>
          </button>
        </div>
      </aside>

      <div class="conv-main-slot">
        <EmployeeSingleChatBox
          v-if="selectedEmployee"
          :employee="selectedEmployee"
          @turn-completed="onTurnCompleted"
          @back-to-list="mobileActivePane = 'list'"
        />
        <div v-else class="conv-empty-slot">
          <NEmpty :description="t('chat.conversations.emptySlot')">
            <template #extra>
              <NButton type="primary" round size="small" @click="emit('navigate', 'employees', 'create')">
                {{ t('chat.conversations.createEmployee') }}
              </NButton>
              <NButton v-if="workbenchFullscreen?.isFullscreen.value" round size="small" style="margin-left: 8px;" @click="workbenchFullscreen.setFullscreen(false)">
                {{ t('shell.workbench.exitShort') }}
              </NButton>
            </template>
          </NEmpty>
        </div>
      </div>
    </div>
  </div>
</template>

<style scoped>
.d2-conversations-page {
  display: flex;
  flex-direction: column;
  height: 100%;
  min-height: 0;
  background: var(--gb-bg-pane);
  color: var(--gb-text-primary);
}
.conversations-layout {
  display: flex;
  gap: 0;
  align-items: stretch;
  height: 100%;
  min-height: min(520px, calc(100vh - 156px));
  flex: 1;
  overflow: hidden;
}
.chat-employee-sidebar {
  width: 256px;
  flex-shrink: 0;
  border: 0;
  border-right: 1px solid var(--gb-border-tertiary);
  border-radius: 0;
  display: flex;
  flex-direction: column;
  background: var(--gb-bg-sidebar);
  overflow: hidden;
  height: 100%;
}
@media (max-width: 1180px) {
  .chat-employee-sidebar {
    width: 224px;
  }
}
.sidebar-header {
  padding: 12px 12px 10px;
  background: var(--gb-bg-sidebar);
  display: flex;
  flex-direction: column;
  gap: 8px;
}
.sh-top {
  display: flex;
  align-items: center;
  gap: 6px;
}
.sh-top.is-exit-only {
  display: none;
}
.sh-fullscreen-exit-btn {
  display: none;
  width: 28px;
  height: 28px;
  border: 0;
  border-radius: 9999px;
  background: transparent;
  color: var(--gb-text-tertiary);
  cursor: pointer;
  align-items: center;
  justify-content: center;
  flex-shrink: 0;
}
.sh-fullscreen-exit-btn:hover {
  background: var(--gb-bg-hover);
  color: var(--gb-text-primary);
}
.gb-manage-btn {
  flex: 1;
  min-width: 0;
  height: 36px;
  padding: 0 12px;
  border-radius: 10px;
  border: 1px solid var(--gb-border-secondary);
  background: var(--gb-bg-elevated);
  color: var(--gb-text-primary);
  font-family: inherit;
  font-size: 13px;
  font-weight: 500;
  box-shadow: var(--gb-shadow-active-item);
  cursor: pointer;
  white-space: nowrap;
  overflow: hidden;
  text-overflow: ellipsis;
  transition: border-color 140ms ease, box-shadow 140ms ease;
}
.gb-manage-btn:hover {
  border-color: var(--gb-border-primary);
  box-shadow: var(--gb-shadow-card);
}
.sidebar-search-icon {
  color: var(--gb-text-quaternary);
  flex-shrink: 0;
}
.gb-sidebar-search :deep(.n-input) {
  border-radius: 10px !important;
  --n-border-radius: 10px !important;
  --n-color: var(--gb-bg-sidebar-input) !important;
  --n-color-focus: var(--gb-bg-sidebar-input-focus) !important;
  --n-border: 1px solid var(--gb-border-tertiary) !important;
  --n-border-hover: 1px solid var(--gb-border-secondary) !important;
  --n-border-focus: 1px solid var(--gb-border-primary) !important;
  --n-box-shadow-focus: var(--gb-shadow-active-item) !important;
  --n-text-color: var(--gb-text-primary) !important;
  --n-placeholder-color: var(--gb-text-quaternary) !important;
}
.sidebar-emp-list {
  flex: 1;
  overflow-y: auto;
  padding: 2px 10px 20px;
  display: flex;
  flex-direction: column;
  gap: 2px;
}
.sidebar-empty {
  padding: 36px 12px;
}
.sidebar-emp-item {
  width: 100%;
  text-align: left;
  background: transparent;
  border: 0;
  font: inherit;
  display: flex;
  align-items: center;
  gap: 10px;
  min-height: 44px;
  padding: 6px 9px;
  border-radius: 10px;
  cursor: pointer;
  transition: background-color 140ms ease, box-shadow 140ms ease;
}
.sidebar-emp-item :deep(.d2-emp-avatar--sm) {
  width: 32px;
  height: 32px;
}
.sidebar-emp-item:hover {
  background: var(--gb-bg-hover);
}
.sidebar-emp-item:focus-visible {
  outline: 2px solid var(--gb-focus-ring);
  outline-offset: -2px;
}
.sidebar-emp-item.active {
  background: var(--gb-bg-elevated);
  box-shadow: var(--gb-shadow-active-item);
}
.emp-item-name-text {
  flex: 1;
  min-width: 0;
  font-size: 13.5px;
  font-weight: 500;
  line-height: 1.35;
  color: var(--gb-text-primary);
  overflow: hidden;
  text-overflow: ellipsis;
  white-space: nowrap;
}
.sidebar-emp-item.active .emp-item-name-text {
  font-weight: 600;
}
.conv-main-slot {
  flex: 1;
  min-width: 0;
  height: 100%;
  background: var(--gb-bg-pane);
}
.conv-empty-slot {
  height: 100%;
  display: flex;
  align-items: center;
  justify-content: center;
  background: var(--gb-bg-pane);
}

/* Skeleton & Error States */
.skeleton-emp-item {
  display: flex;
  align-items: center;
  gap: 10px;
  padding: 10px;
}
.skeleton-chat-slot {
  background: var(--gb-bg-pane);
  display: flex;
  flex-direction: column;
}
.skeleton-chat-head {
  padding: 12px 16px;
  display: flex;
  justify-content: center;
  align-items: center;
}
.skeleton-chat-body {
  flex: 1;
  max-width: 720px;
  width: 100%;
  margin: 0 auto;
  padding: 20px;
  display: flex;
  flex-direction: column;
  gap: 14px;
}
.error-state-card {
  max-width: 440px;
  margin: auto;
  background: var(--gb-bg-elevated);
  box-shadow: var(--gb-shadow-island);
  border-radius: 20px;
  padding: 36px 24px;
  text-align: center;
  display: flex;
  flex-direction: column;
  align-items: center;
  gap: 10px;
}
.error-state-title {
  font-size: 15px;
  font-weight: 600;
  color: var(--gb-text-primary);
}
.error-state-desc {
  font-size: 13px;
  color: var(--gb-text-secondary);
}

@media (max-width: 960px) {
  .sh-top.is-exit-only {
    display: flex;
    justify-content: flex-end;
  }
  .sh-fullscreen-exit-btn {
    display: inline-flex;
  }
  .conversations-layout {
    flex-direction: column;
    height: 100%;
    min-height: 0;
  }
  .conversations-layout.mobile-pane-chat .chat-employee-sidebar {
    display: none;
  }
  .conversations-layout.mobile-pane-list .conv-main-slot {
    display: none;
  }
  .chat-employee-sidebar {
    width: 100%;
    height: 100%;
    border-right: 0;
  }
  .conv-main-slot {
    height: 100%;
    min-height: 0;
  }
}
</style>
