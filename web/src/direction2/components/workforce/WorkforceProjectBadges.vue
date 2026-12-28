<script setup lang="ts">
import { NAlert, NButton } from 'naive-ui';
import { t } from '../../i18n';

defineProps<{
  mode: 'chips' | 'overview' | 'channels-notice';
  projects?: { id: string; name: string; status: 'active' | 'archived' }[] | undefined;
}>();

const emit = defineEmits<{
  openProject: [projectId: string];
  openProjects: [];
  openChannels: [];
}>();
</script>

<template>
  <div v-if="mode === 'chips' && projects?.length" class="wfp-chips-row">
    <button
      v-for="proj in projects"
      :key="proj.id"
      type="button"
      class="wfp-chip"
      @click.stop="emit('openProject', proj.id)"
    >
      {{ proj.name }}
    </button>
  </div>

  <div v-else-if="mode === 'overview'" class="wfp-overview-card">
    <div class="wfp-overview-head">
      <h4 class="wfp-overview-title">{{ t('workforce.projects.heading') }}</h4>
      <NButton size="tiny" secondary @click="emit('openProjects')">
        {{ t('workforce.projects.openProjects') }}
      </NButton>
    </div>
    <div v-if="projects?.length" class="wfp-tags">
      <button
        v-for="proj in projects"
        :key="proj.id"
        type="button"
        class="wfp-tag-btn"
        @click="emit('openProject', proj.id)"
      >
        {{ proj.name }}
      </button>
    </div>
    <p v-else class="wfp-empty">{{ t('workforce.projects.empty') }}</p>
  </div>

  <NAlert v-else-if="mode === 'channels-notice'" type="info" class="wfp-channels-alert">
    <div class="wfp-channels-row">
      <span>{{ t('workforce.channels.centralizedHint') }}</span>
      <NButton size="tiny" secondary @click="emit('openChannels')">
        {{ t('workforce.channels.openWorkspaceChannels') }}
      </NButton>
    </div>
  </NAlert>
</template>

<style scoped>
.wfp-chips-row {
  display: flex;
  flex-wrap: wrap;
  gap: 6px;
  margin-bottom: 8px;
}
.wfp-chip {
  border: 1px solid var(--id-border-subtle);
  background: var(--id-bg-muted);
  color: var(--id-text-secondary);
  border-radius: 999px;
  padding: 2px 8px;
  font-size: 11px;
  font-weight: 500;
  cursor: pointer;
}
.wfp-chip:hover {
  color: var(--id-accent-primary);
  border-color: var(--id-accent-primary);
}
.wfp-overview-card {
  display: flex;
  flex-direction: column;
  gap: 10px;
  padding: 14px 16px;
  margin-bottom: 14px;
  background: var(--id-bg-surface);
  border: 1px solid var(--id-border-subtle);
  border-radius: var(--id-radius-lg);
}
.wfp-overview-head,
.wfp-channels-row {
  display: flex;
  align-items: center;
  justify-content: space-between;
  gap: 10px;
  flex-wrap: wrap;
}
.wfp-overview-title {
  margin: 0;
  font-size: 14px;
  font-weight: 600;
  color: var(--id-text-primary);
}
.wfp-tags {
  display: flex;
  flex-wrap: wrap;
  gap: 8px;
}
.wfp-tag-btn {
  border: 1px solid var(--id-border-subtle);
  background: var(--id-bg-muted);
  color: var(--id-text-primary);
  border-radius: 999px;
  padding: 4px 10px;
  font-size: 12px;
  font-weight: 500;
  cursor: pointer;
}
.wfp-tag-btn:hover {
  color: var(--id-accent-primary);
  border-color: var(--id-accent-primary);
}
.wfp-empty {
  margin: 0;
  font-size: 12px;
  color: var(--id-text-muted);
}
.wfp-channels-alert {
  margin-bottom: 14px;
}
</style>
