<script setup lang="ts">
import {onUnmounted,ref,watch} from 'vue';
import {NAlert,NButton,NDrawer,NDrawerContent} from 'naive-ui';
import {activeWorkspaceId} from '../api/client';
import {pluginsApi,type Plugin,type PluginAccount} from '../api/capabilities';
import PlatformPluginAccount from './PlatformPluginAccount.vue';
import { t } from '../i18n';
const props=defineProps<{plugin?:Plugin|undefined}>();
const emit=defineEmits<{close:[]}>();
const items=ref<PluginAccount[]>([]), target=ref<Plugin>(),error=ref(''),loading=ref(true);
const selectedAuthorization = ref<string>();
const creatingAuthorization = ref(false);
const accountBusy = ref(false);
let epoch=0;
let selectionEpoch = 0;
function openNew() {
  ++selectionEpoch;
  error.value = '';
  target.value = props.plugin;
  selectedAuthorization.value = undefined;
  creatingAuthorization.value = true;
}
function accountChanged(account?: PluginAccount) {
  if (account?.authorization_id) {
    selectedAuthorization.value = account.authorization_id;
    creatingAuthorization.value = false;
  }
  void load();
}
async function load(){
 const current=++epoch;loading.value=true;error.value='';
 try{const result=await pluginsApi.shared(activeWorkspaceId.value);if(current===epoch)items.value=props.plugin ? result.items.filter(account => account.plugin_id===props.plugin?.id) : result.items}
 catch(e){if(current===epoch)error.value=e instanceof Error?e.message:t('resources.sharedConnections.error.loadFailed')}
 finally{if(current===epoch)loading.value=false}
}
async function edit(account: PluginAccount) {
  const selection = ++selectionEpoch;
  error.value = '';
  try {
    const versions = await pluginsApi.versions(activeWorkspaceId.value, account.plugin_id);
    if (selection !== selectionEpoch) return;
    target.value = versions.items.find(p => p.version_id === account.plugin_version_id);
    selectedAuthorization.value = account.authorization_id;
    creatingAuthorization.value = false;
  } catch (e) {
    if (selection === selectionEpoch) {
      error.value = e instanceof Error ? e.message : t('resources.sharedConnections.error.versionFailed');
    }
  }
}
watch(() => [activeWorkspaceId.value, props.plugin], () => {
  ++selectionEpoch;
  target.value = undefined;
  accountBusy.value = false;
  selectedAuthorization.value = undefined;
  creatingAuthorization.value = false;
  items.value = [];
  void load();
}, { immediate: true });
onUnmounted(() => { ++epoch; ++selectionEpoch; });
</script>
<template>
<NDrawer :show="true" :width="'min(580px,95vw)'" :mask-closable="!accountBusy" :close-on-esc="!accountBusy"
  @update:show="show => { if (!show && !accountBusy) emit('close') }">
<NDrawerContent :title="t('resources.sharedConnections.title')" :closable="!accountBusy">
<NAlert v-if="error" type="error">{{error}}</NAlert>
<template v-if="target"><h3>{{target.name}} · {{ t('common.unit.version', { version: target.version }) }}</h3>
<PlatformPluginAccount :key="`${target.version_id}:${creatingAuthorization ? 'new' : selectedAuthorization || ''}`" employee-id="" :plugin="target" :version-id="target.version_id" :can-manage="true" :authorization-id="selectedAuthorization" :create-authorization="creatingAuthorization" @account="accountChanged" @busy="accountBusy=$event"/>
<NButton :disabled="accountBusy" @click="target=undefined">{{ t('resources.sharedConnections.back') }}</NButton></template>
<template v-else>
<NButton v-if="props.plugin && props.plugin.auth_type!=='none'" type="primary" size="small" @click="openNew">{{ t('resources.sharedConnections.create') }}</NButton>
<p v-if="loading">{{ t('resources.sharedConnections.loading') }}</p><p v-else-if="!items.length">{{ t('resources.sharedConnections.empty') }}</p>
<div v-for="a in items" :key="a.id" class="resource-detail-row">
<strong>{{a.name}}</strong><span>{{ a.enabled && a.validated ? t('common.state.connected') : t('resources.common.pendingConnection') }} · {{ t('resources.sharedConnections.agentCount', { count: a.agent_count || 0 }) }}</span><NButton size="small" @click="edit(a)">{{ t('common.action.manage') }}</NButton></div></template>
</NDrawerContent></NDrawer></template>
