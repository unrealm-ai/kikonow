<script setup lang="ts">
import { onMounted } from 'vue';
import { NAlert, NButton, NForm, NFormItem, NInput } from 'naive-ui';
import { platformSettings, type MCPNetworkSettings } from '../api/platform-settings';
import { useVersionedPlatformSettings } from '../composables/useVersionedPlatformSettings';
import { t } from '../i18n';

const { draft, busy, error, notice, conflict, dirty, edit, load, save, discard } =
  useVersionedPlatformSettings<MCPNetworkSettings, { private_cidrs: string }>({
    read: platformSettings.mcpNetwork,
    write: (d, snapshot, signal) => platformSettings.saveMCPNetwork({
      expected_version: snapshot.version, private_cidrs: d.private_cidrs.trim(),
    }, signal),
    toDraft: s => ({ private_cidrs: s.private_cidrs }),
    validate: d => d.private_cidrs.length > 4096 ? t("settings.mcpNetwork.invalid") : undefined,
    errors: () => ({
      mcp_network_settings_version_conflict: t('settings.shared.errorVersionConflictSimple'),
      invalid_mcp_private_cidrs: t('settings.mcpNetwork.invalid'),
    }),
  });
onMounted(() => void load());
defineExpose({ dirty, save, discard });
</script>

<template>
  <section class="platform-settings-editor" :aria-label="t('settings.mcpNetwork.title')">
    <header class="editor-card-head"><div class="editor-title-block">
      <h2>{{ t('settings.mcpNetwork.title') }}</h2>
      <p class="editor-desc">{{ t('settings.mcpNetwork.desc') }}</p>
    </div></header>
    <NAlert v-if="error" type="error" role="alert">{{ error }}</NAlert>
    <NAlert v-if="notice" type="success" role="status">{{ notice }}</NAlert>
    <NForm v-if="draft" :disabled="Boolean(busy)" label-placement="top" class="editor-form-stack" @submit.prevent="save()">
      <NFormItem :label="t('settings.mcpNetwork.fieldLabel')" for="platform-mcp-private-cidrs">
        <NInput type="textarea" :autosize="{ minRows: 2, maxRows: 6 }" :value="draft.private_cidrs" :input-props="{ id: 'platform-mcp-private-cidrs' }" :placeholder="t('settings.mcpNetwork.fieldPlaceholder')" @update:value="value => edit({ private_cidrs: value })" />
      </NFormItem>
      <footer class="editor-footer">
        <NButton size="small" secondary :loading="busy === 'read'" @click="load(dirty)">{{ t('settings.shared.reloadLatest') }}</NButton>
        <NButton size="small" type="primary" attr-type="submit" :disabled="!dirty || conflict" :loading="busy === 'write'">{{ t('settings.mcpNetwork.saveButton') }}</NButton>
      </footer>
    </NForm>
    <NButton v-else size="small" :loading="busy === 'read'" @click="load()">{{ t('settings.mcpNetwork.loadButton') }}</NButton>
  </section>
</template>
<style scoped src="../components/workspace-settings-shared.css"></style>
