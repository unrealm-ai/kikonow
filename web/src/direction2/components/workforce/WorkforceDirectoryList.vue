<script setup lang="ts">
import { computed } from 'vue';
import { NButton, NEmpty, NInput, NSpace, useMessage } from 'naive-ui';
import D2PageHeader from '../D2PageHeader.vue';
import D2EmployeeAvatar from '../D2EmployeeAvatar.vue';
import D2ChannelLogo from '../D2ChannelLogo.vue';
import EmployeeCreateModal from './EmployeeCreateModal.vue';
import WorkforceProjectBadges from './WorkforceProjectBadges.vue';
import type { AgentStatusCounts } from '../../api/agents';
import { realPlatform } from '../../api/platform';
import { getEmployeeStatusMeta, getExecutionEngineMeta } from '../../utils/presentation';
import type { DigitalEmployee, EmployeeModelOption } from '../../types';
import { t } from '../../i18n';

const props = withDefaults(defineProps<{
  page?: number; total?: number; statusCounts?: AgentStatusCounts | undefined; loading?: boolean;
  canManage?: boolean;
  employees: DigitalEmployee[];
  filteredEmployees: DigitalEmployee[];
  searchQuery: string;
  selectedFilter: string;
  modelsCatalog: EmployeeModelOption[];
  showCreateModal: boolean;
}>(), {canManage:true});

const emit = defineEmits<{
  'update:searchQuery': [value: string];
  'update:selectedFilter': [value: string];
  'update:showCreateModal': [value: boolean];
  'open-detail': [emp: DigitalEmployee, tab?: string];
  'open-project': [projectId: string];
  'start-chat': [emp: DigitalEmployee];
  created: [emp: DigitalEmployee];
  page:[page:number];
  'load-models':[];
  'from-template':[];
}>();

const filters = computed(() => {
  if (realPlatform) {
    const counts = props.statusCounts;
    return [
      {value: 'all', label: t('workforce.directory.filterAll'), count: counts && counts.enabled + counts.disabled},
      {value: 'active', label: t('common.state.enabled'), count: counts?.enabled},
      {value: 'disabled', label: t('common.state.disabled'), count: counts?.disabled}
    ];
  }
  return [
    {value: 'all', label: t('workforce.directory.filterAll'), count: props.employees.length},
    ...([
      ['active', t('workforce.directory.filterActive')],
      ['pending_setup', t('workforce.directory.filterPendingSetup')],
      ['warning', t('workforce.directory.filterWarning')],
      ['disabled', t('common.state.disabled')]
    ] as const).map(([value, label]) => ({
      value, label, count: props.employees.filter(emp => emp.status === value).length
    }))
  ];
});

const cards = computed(() => props.filteredEmployees.map(emp => {
  const summary = emp.cardResources;
  const channels = realPlatform
    ? summary?.channels?.map(platform => ({platform, title: undefined}))
    : emp.channels.map(ch => ({platform: ch.platform, title: t('workforce.directory.channelTooltip', { platform: ch.platformName, status: ch.statusText, count: ch.boundGroups.length })}));
  return {
    emp, channels,
    packageCount: realPlatform ? summary?.packageCount : emp.capabilityPackages.length,
    triggerCount: realPlatform ? summary?.triggerCount : emp.triggers.length
  };
}));

const message = useMessage();
function openCreateModal() {
  if (!props.canManage) {
    message.warning(t('workforce.create.memberRequired'));
    return;
  }
  emit('update:showCreateModal', true);
}

defineExpose({ openCreateModal });
</script>

<template>
  <div class="workforce-list-container">
    <D2PageHeader :title="t('workforce.directory.pageTitle')">
      <template #actions>
        <NSpace align="center" :size="8">
          <NButton v-if="realPlatform" size="small" class="wf-header-secondary-btn" @click="emit('from-template')">{{ t('workforce.directory.fromTemplate') }}</NButton>
          <NButton color="#18181B" size="small" class="wf-header-primary-btn" @click="openCreateModal">{{ t('workforce.directory.createButton') }}</NButton>
        </NSpace>
      </template>
    </D2PageHeader>

    <!-- 筛选与搜索 -->
    <div class="list-filter-bar">
      <div class="filter-pills">
        <button
          v-for="filter in filters" :key="filter.value" class="pill-btn"
          :class="{ active: selectedFilter === filter.value }"
          :aria-pressed="selectedFilter === filter.value"
          @click="emit('update:selectedFilter', filter.value)"
        >{{ filter.label }}<template v-if="filter.count !== undefined"> ({{ filter.count }})</template></button>
      </div>
      <NInput
        :value="searchQuery"
        :placeholder="t('workforce.directory.searchPlaceholder')"
        size="small"
        clearable
        class="list-search-input"
        v-bind="realPlatform ? {maxlength: 2000} : {}"
        @update:value="v => emit('update:searchQuery', v)"
      >
        <template #prefix>
          <svg width="14" height="14" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2" stroke-linecap="round" stroke-linejoin="round" style="opacity: 0.6;">
            <circle cx="11" cy="11" r="8"/><path d="m21 21-4.3-4.3"/>
          </svg>
        </template>
      </NInput>
    </div>

    <div v-if="filteredEmployees.length === 0" class="empty-filter-card">
      <NEmpty :description="loading ? t('workforce.directory.loading') : t('workforce.directory.empty')">
        <template #extra>
          <NSpace v-if="!loading">
            <NButton
              v-if="selectedFilter !== 'all' || searchQuery"
              size="small"
              @click="emit('update:selectedFilter', 'all'); emit('update:searchQuery', '')"
            >
              {{ t('workforce.directory.resetFilters') }}
            </NButton>
            <NButton color="#18181B" size="small" class="wf-header-primary-btn" @click="openCreateModal">{{ t('workforce.directory.createButton') }}</NButton>
          </NSpace>
        </template>
      </NEmpty>
    </div>

    <!-- 员工卡片列表 -->
    <div v-else class="employee-cards-grid">
      <article
        v-for="{ emp, channels, packageCount, triggerCount } in cards"
        :key="emp.id"
        class="emp-card"
        :class="{
          'needs-config': emp.status === 'pending_setup',
          'emp-disabled': emp.status === 'disabled'
        }"
        tabindex="0"
        @click="emit('open-detail', emp, 'overview')"
        @keydown.enter.self.prevent="emit('open-detail', emp, 'overview')"
      >
        <div class="ec-body">
          <div class="ec-top">
            <D2EmployeeAvatar :name="emp.name" :preset="emp.avatar" :identity-key="emp.id" :assistant="emp.isAssistant" size="md" />
            <div class="ec-meta">
              <div class="ec-title-row">
                <h3 class="ec-name" :title="emp.name">{{ emp.name }}</h3>
                <span
                  class="engine-label"
                  :title="t('workforce.directory.engineTooltip', { engine: getExecutionEngineMeta(emp.executionEngine).label })"
                >
                  {{ getExecutionEngineMeta(emp.executionEngine).shortLabel }}
                </span>
              </div>
              <span class="ec-code" :title="emp.code">{{ realPlatform && emp.code.length > 16 ? emp.code.slice(0, 8) + '…' + emp.code.slice(-4) : emp.code }}</span>
            </div>
            <span
              class="wf-status-pill"
              :class="{
                'is-success': emp.status === 'active',
                'is-info': emp.status === 'pending_setup',
                'is-warning': emp.status === 'warning',
              }"
            >
              <span class="wf-status-dot" />
              {{ realPlatform && emp.status === 'active' ? t('common.state.enabled') : getEmployeeStatusMeta(emp.status).label }}
            </span>
          </div>

          <p class="ec-role">{{ emp.role }}</p>
          <WorkforceProjectBadges mode="chips" :projects="emp.projects" @open-project="id => emit('open-project', id)" />
          <div class="ec-resources-row">
            <div class="ec-channel-logos">
              <D2ChannelLogo
                v-for="ch in channels"
                :key="ch.platform"
                :platform="ch.platform"
                :size="18"
                :title="ch.title"
              />
              <span v-if="channels?.length === 0" class="ch-empty-note">
                <svg class="ch-empty-icon" width="14" height="14" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2" stroke-linecap="round" stroke-linejoin="round" aria-hidden="true">
                  <path d="m18.84 12.25 1.72-1.71h-.02a5.004 5.004 0 0 0-.12-7.07 5.006 5.006 0 0 0-6.95 0l-1.72 1.71"/>
                  <path d="m5.17 11.75-1.71 1.71a5.004 5.004 0 0 0 .12 7.07 5.006 5.006 0 0 0 6.95 0l1.71-1.71"/>
                  <line x1="8" y1="2" x2="8" y2="5"/>
                  <line x1="2" y1="8" x2="5" y2="8"/>
                  <line x1="16" y1="19" x2="16" y2="22"/>
                  <line x1="19" y1="16" x2="22" y2="16"/>
                </svg>
                <span>{{ t('workforce.directory.noChannels') }}</span>
              </span>
            </div>
            <span v-if="packageCount !== undefined" class="ec-package-pill">
              {{ t('workforce.directory.packageCount', { count: packageCount }) }}<template v-if="triggerCount != null">{{ t('workforce.directory.triggerCountSuffix', { count: triggerCount }) }}</template>
            </span>
            <span v-else class="ch-empty-note">{{ t('workforce.directory.summaryUnavailable') }}</span>
          </div>
        </div>

        <div class="ec-card-footer">
          <p
            class="ec-context"
            :class="{
              'is-attention': emp.status === 'pending_setup',
              'is-warning': emp.status === 'warning',
            }"
            :title="emp.canManage === false ? undefined : emp.modelAvailable === false ? t('workforce.directory.modelUnavailable') : emp.status === 'pending_setup' ? t('workforce.directory.pendingChannelTooltip') : `${getExecutionEngineMeta(emp.executionEngine).shortLabel} · ${emp.modelName}`"
          >
            <span
              class="ec-context-dot"
              :class="{
                'is-active': emp.status === 'active',
                'is-pending': emp.status === 'pending_setup',
                'is-warning': emp.status === 'warning',
              }"
              aria-hidden="true"
            />
            {{
              emp.canManage === false ? (emp.status === 'disabled' ? t('workforce.directory.disabledHistoryOnly') : t('workforce.directory.pageTitle')) : emp.modelAvailable === false ? t('workforce.directory.modelUnavailable') : emp.status === 'disabled'
                ? t('workforce.directory.disabledHistoryOnly')
                : emp.status === 'warning'
                  ? t('workforce.directory.channelWarning')
                  : emp.status === 'pending_setup'
                    ? t('workforce.directory.pendingChannel')
                    : `${getExecutionEngineMeta(emp.executionEngine).shortLabel} · ${emp.modelName.replace(/\s*\(.*?\)\s*/g, '')}`
            }}
          </p>
          <div class="ec-footer-actions">
            <NButton
              size="small"
              v-if="emp.status === 'disabled' || emp.canChat !== false"
              v-bind="emp.status === 'disabled' ? { class: 'wf-card-secondary-btn' } : { color: '#18181B', class: 'wf-card-primary-btn' }"
              @click.stop="emit('start-chat', emp)"
            >
              {{ emp.status === 'disabled' ? t('workforce.directory.viewHistoryChat') : t('workforce.directory.startChat') }}
            </NButton>
            <NButton size="small" class="wf-card-secondary-btn" @click.stop="emit('open-detail', emp, 'overview')">
              {{ emp.canManage === false ? t('workforce.directory.viewOverview') : t('workforce.directory.manageConfig') }}
            </NButton>
          </div>
        </div>
      </article>
    </div>

    <NSpace v-if="realPlatform && total && total > 20" align="center" justify="end" :aria-label="t('workforce.directory.paginationAria')">
      <NButton size="small" :disabled="loading || (page || 1) <= 1" @click="emit('page', (page || 1) - 1)">{{ t('common.action.prevPage') }}</NButton>
      <span>{{ t('workforce.directory.paginationSummary', { page: page ?? '', total }) }}</span>
      <NButton size="small" :disabled="loading || (page || 1) * 20 >= total" @click="emit('page', (page || 1) + 1)">{{ t('common.action.nextPage') }}</NButton>
    </NSpace>

    <EmployeeCreateModal
      :show-create-modal="showCreateModal" :models-catalog="modelsCatalog" :can-manage="canManage"
      @update:show-create-modal="v => emit('update:showCreateModal', v)"
      @load-models="emit('load-models')" @created="emp => emit('created', emp)"
    />
  </div>
</template>

<style scoped>
@import './workforce-shared.css';

.workforce-list-container {
  display: flex;
  flex-direction: column;
  gap: 18px;
}

.wf-header-secondary-btn,
.wf-card-secondary-btn {
  --n-color: #FFFFFF !important;
  --n-color-hover: #FAF9F7 !important;
  --n-color-pressed: #F3F2EE !important;
  --n-color-focus: #FFFFFF !important;
  --n-border: 1px solid rgba(28, 25, 23, 0.13) !important;
  --n-border-hover: 1px solid rgba(28, 25, 23, 0.24) !important;
  --n-border-pressed: 1px solid rgba(28, 25, 23, 0.30) !important;
  --n-border-focus: 1px solid rgba(28, 25, 23, 0.26) !important;
  --n-text-color: #1C1917 !important;
  --n-text-color-hover: #1C1917 !important;
  --n-text-color-pressed: #1C1917 !important;
  --n-text-color-focus: #1C1917 !important;
  --n-border-radius: 9px !important;
  font-weight: 500;
  box-shadow: 0 1px 2px rgba(28, 25, 23, 0.03);
}

.wf-header-secondary-btn {
  height: 32px;
  padding: 0 13px;
}

.wf-header-primary-btn {
  height: 32px;
  padding: 0 14px;
  --n-border-radius: 9px !important;
  font-weight: 500;
  box-shadow: 0 1px 2px rgba(24, 24, 27, 0.12);
}

.wf-card-primary-btn,
.wf-card-secondary-btn {
  --n-border-radius: 8px !important;
}

.list-filter-bar {
  display: flex;
  justify-content: space-between;
  align-items: center;
  gap: 12px;
  flex-wrap: wrap;
  background: transparent;
  padding: 0 0 14px;
  border: 0;
  border-bottom: 1px solid var(--id-border-hairline);
  border-radius: 0;
}

.filter-pills {
  display: flex;
  gap: 4px;
  flex-wrap: wrap;
}

.list-search-input {
  max-width: 268px;
  width: 100%;
}

.list-search-input :deep(.n-input) {
  border-radius: 10px !important;
  --n-border-radius: 10px !important;
  --n-height: 34px !important;
  --n-color: #FFFFFF !important;
  --n-color-focus: #FFFFFF !important;
  --n-border: 1px solid rgba(28, 25, 23, 0.11) !important;
  --n-border-hover: 1px solid rgba(28, 25, 23, 0.20) !important;
  --n-border-focus: 1px solid rgba(28, 25, 23, 0.34) !important;
  --n-box-shadow-focus: 0 0 0 2px rgba(28, 25, 23, 0.06) !important;
}

.pill-btn {
  background: transparent;
  border: 1px solid transparent;
  padding: 5px 11px;
  border-radius: 8px;
  font-family: inherit;
  font-size: 13px;
  font-weight: 500;
  font-variant-numeric: tabular-nums;
  color: var(--id-text-muted);
  cursor: pointer;
  transition: background-color var(--id-transition-fast), color var(--id-transition-fast), border-color var(--id-transition-fast);
}

.pill-btn:hover {
  background: rgba(28, 25, 23, 0.045);
  color: var(--id-text-primary);
}

.pill-btn:focus-visible {
  outline: none;
  box-shadow: var(--id-focus-ring);
}

.pill-btn.active {
  background: var(--id-text-primary);
  color: var(--id-bg-surface);
  border-color: var(--id-text-primary);
  font-weight: 500;
}

.empty-filter-card {
  padding: 56px 16px;
  background: var(--id-bg-surface);
  border: 1px solid rgba(28, 25, 23, 0.09);
  border-radius: 14px;
}

.employee-cards-grid {
  display: grid;
  grid-template-columns: repeat(3, minmax(0, 1fr));
  gap: 18px;
}

@media (max-width: 1180px) {
  .employee-cards-grid {
    grid-template-columns: repeat(2, minmax(0, 1fr));
  }
}

@media (max-width: 760px) {
  .employee-cards-grid {
    grid-template-columns: 1fr;
    gap: 14px;
  }

  .list-filter-bar {
    padding: 0 0 12px;
  }

  .list-search-input {
    max-width: none;
  }

  .ec-card-footer {
    flex-wrap: wrap;
  }
}

.emp-card {
  min-width: 0;
  border: 1px solid rgba(28, 25, 23, 0.09);
  border-radius: 14px;
  background: var(--id-bg-surface);
  box-shadow: 0 1px 2px rgba(28, 25, 23, 0.025);
  overflow: hidden;
  display: flex;
  flex-direction: column;
  cursor: pointer;
  transition: border-color var(--id-transition-fast), box-shadow var(--id-transition-fast), transform var(--id-transition-fast);
}

.emp-card:hover {
  border-color: rgba(28, 25, 23, 0.18);
  box-shadow: 0 8px 24px -6px rgba(28, 25, 23, 0.08);
  transform: translateY(-1px);
}

.emp-card:focus-visible {
  outline: none;
  box-shadow: var(--id-focus-ring);
}

.emp-card.emp-disabled {
  opacity: 0.74;
}

.ec-body {
  padding: 20px 20px 15px;
  flex: 1;
  display: flex;
  flex-direction: column;
}

.ec-top {
  display: flex;
  align-items: flex-start;
  gap: 11px;
  margin-bottom: 12px;
}

.ec-top .wf-status-pill {
  background: transparent;
  border: 0;
  padding: 2px 0;
  gap: 5px;
  font-size: 12px;
  font-weight: 500;
}

.ec-meta {
  flex: 1;
  min-width: 0;
}

.ec-title-row {
  display: flex;
  align-items: center;
  gap: 6px;
  flex-wrap: nowrap;
  min-width: 0;
}

.ec-name {
  font-size: 14.5px;
  line-height: 20px;
  font-weight: 600;
  letter-spacing: -0.01em;
  color: var(--id-text-primary);
  margin: 0;
  white-space: nowrap;
  overflow: hidden;
  text-overflow: ellipsis;
}

.engine-label {
  flex-shrink: 0;
  font-size: 10.5px;
  line-height: 15px;
  font-weight: 500;
  font-family: var(--id-font-mono);
  border-radius: 5px;
  background: transparent;
  border: 1px solid rgba(28, 25, 23, 0.11);
  color: var(--id-text-muted);
  padding: 0 5px;
}

.ec-code {
  display: inline-block;
  margin-top: 2px;
  font-size: 11.5px;
  line-height: 16px;
  color: #A8A29E;
  background: transparent;
  border: 0;
  padding: 0;
  font-family: var(--id-font-mono);
  font-variant-numeric: tabular-nums;
}

.ec-role {
  min-height: 40px;
  margin: 0 0 16px 0;
  color: var(--id-text-secondary);
  font-size: 13px;
  line-height: 1.55;
  display: -webkit-box;
  -webkit-line-clamp: 2;
  -webkit-box-orient: vertical;
  overflow: hidden;
}

.ec-resources-row {
  display: flex;
  align-items: center;
  justify-content: space-between;
  flex-wrap: wrap;
  gap: 8px;
  margin-top: auto;
  padding-top: 12px;
  border-top: 1px solid var(--id-border-hairline);
  font-size: 12px;
  color: var(--id-text-muted);
}

.ec-channel-logos {
  display: inline-flex;
  align-items: center;
  gap: 7px;
}

.ch-empty-note {
  display: inline-flex;
  align-items: center;
  gap: 5px;
  font-size: 12px;
  line-height: 1;
  color: var(--id-text-muted);
}

.ch-empty-icon {
  flex-shrink: 0;
  display: block;
  opacity: 0.72;
}

.ec-package-pill {
  background: transparent;
  border: 0;
  padding: 0;
  font-size: 12px;
  color: var(--id-text-muted);
  font-variant-numeric: tabular-nums;
}

.ec-card-footer {
  display: flex;
  align-items: center;
  justify-content: space-between;
  gap: 10px;
  padding: 12px 20px 16px;
  background: var(--id-bg-surface);
  border-top: 1px solid #F2F0EB;
  flex-wrap: nowrap;
}

.ec-context {
  margin: 0;
  display: inline-flex;
  align-items: center;
  gap: 6px;
  color: var(--id-text-muted);
  font-size: 12px;
  line-height: 18px;
  flex: 1;
  min-width: 0;
  white-space: nowrap;
  overflow: hidden;
  text-overflow: ellipsis;
}

.ec-context.is-attention {
  color: var(--id-status-info);
  font-weight: 500;
}

.ec-context.is-warning {
  color: var(--id-status-warning);
  font-weight: 500;
}

.ec-context-dot {
  width: 6px;
  height: 6px;
  border-radius: 50%;
  background: var(--id-text-muted);
  flex-shrink: 0;
}

.ec-context-dot.is-active { background: var(--id-status-success-dot); }
.ec-context-dot.is-pending { background: var(--id-status-info-dot); }
.ec-context-dot.is-warning { background: var(--id-status-warning-dot); }

.ec-footer-actions {
  display: flex;
  align-items: center;
  gap: 8px;
  margin-left: auto;
}

</style>
