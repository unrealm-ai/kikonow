<script setup lang="ts">
import { computed, ref, watch } from 'vue';
import { NAlert, NButton, NTag } from 'naive-ui';
import { readWecomPermissionHealth, wecomPermissionCapabilities, type WecomPermissionHealth, type WecomPermissionStatus } from '../../api/wecom-permission-health';
import { WECOM_BOT_MANAGEMENT_URL } from '../../api/wecom-registration';
import { formatDateTime, t } from '../../i18n';

const props=defineProps<{workspace:string;employee:string;binding?:string|undefined;generation?:number|undefined;revision?:number|undefined;eligible:boolean}>();
const data=ref<WecomPermissionHealth|null>(null);
const loading=ref(false);
const failed=ref(false);
let refreshCurrent: (()=>Promise<void>)|undefined;
const statusText=(status:WecomPermissionStatus)=>t(`workforce.wecom.health.status.${status}`);
const rows=computed(()=>wecomPermissionCapabilities.map(key=>({key,result:data.value?.results[key]??{status:'not_checked' as const}})));
const needsAuthorization=computed(()=>rows.value.some(row=>row.result.status==='expired'||row.result.status==='denied'));
const color=(status:WecomPermissionStatus)=>status==='available'?'success':status==='expired'||status==='denied'?'warning':'default';

watch(()=>[props.workspace,props.employee,props.binding,props.generation,props.revision,props.eligible] as const,
  ([workspace,employee,binding,generation,revision,eligible],_,onCleanup)=>{
    data.value=null;failed.value=false;loading.value=false;refreshCurrent=undefined;
    if(!workspace||!employee||!binding||generation===undefined||revision===undefined||!eligible)return;
    const ctrl=new AbortController();
    let timer:ReturnType<typeof setTimeout>|undefined;
    onCleanup(()=>{ctrl.abort();if(timer)clearTimeout(timer);refreshCurrent=undefined;});
    async function load(refresh=false){
      if(ctrl.signal.aborted||loading.value)return;
      if(timer)clearTimeout(timer);
      loading.value=true;
      try{
        const value=await readWecomPermissionHealth(workspace,employee,ctrl.signal,refresh);
        if(ctrl.signal.aborted)return;
        if(value.binding_id!==binding||value.connection_generation!==generation||value.config_revision!==revision){
          data.value=null;failed.value=true;
        }else{data.value=value;failed.value=false;}
      }catch{if(!ctrl.signal.aborted)failed.value=true;}
      finally{
        if(!ctrl.signal.aborted){
          loading.value=false;
          timer=setTimeout(()=>{void load();},data.value?.checking?3000:60000);
        }
      }
    }
    refreshCurrent=()=>load(true);
    void load();
  },{immediate:true});
</script>

<template>
  <section class="wecom-health" :aria-label="t('workforce.wecom.health.title')">
    <div class="wecom-health-heading">
      <strong>{{t('workforce.wecom.health.title')}}</strong>
      <NButton size="tiny" secondary :loading="loading || data?.checking === true" :disabled="!eligible || data?.checking === true || loading" @click="refreshCurrent?.()">
        {{t('workforce.wecom.health.refresh')}}
      </NButton>
    </div>
    <NAlert v-if="needsAuthorization" type="warning" :show-icon="true">
      <div class="wecom-health-authorization">
        <span>{{t('workforce.wecom.health.reauthorize')}}</span>
        <a :href="WECOM_BOT_MANAGEMENT_URL" target="_blank" rel="noopener noreferrer">{{t('workforce.wecom.health.authorizeAction')}}</a>
      </div>
    </NAlert>
    <p v-if="failed" class="field-note" role="status">{{t('workforce.wecom.health.requestFailed')}}</p>
    <p v-if="data?.checking" class="field-note" role="status">{{t('workforce.wecom.health.checking')}}</p>
    <div class="wecom-health-rows">
      <div v-for="row in rows" :key="row.key" class="wecom-health-row">
        <span>{{t(`workforce.wecom.health.capability.${row.key}`)}}</span>
        <NTag size="small" :type="color(row.result.status)" :title="row.result.provider_error_code ? String(row.result.provider_error_code) : undefined">{{statusText(row.result.status)}}</NTag>
        <small v-if="row.result.checked_at">{{formatDateTime(row.result.checked_at)}}</small>
        <small v-if="row.result.last_check_failed_at">{{statusText('unavailable')}} · {{formatDateTime(row.result.last_check_failed_at)}}</small>
      </div>
    </div>
    <p class="field-note">{{t('workforce.wecom.health.scope')}}</p>
  </section>
</template>

<style scoped>
.wecom-health{display:flex;flex-direction:column;gap:8px;padding:12px 0;}
.wecom-health-heading{display:flex;align-items:center;justify-content:space-between;gap:12px;}
.wecom-health-authorization{display:flex;align-items:baseline;flex-wrap:wrap;gap:4px 12px;}
.wecom-health-authorization a{color:inherit;text-decoration:underline;}
.wecom-health-rows{display:grid;grid-template-columns:repeat(auto-fit,minmax(240px,1fr));gap:8px 16px;}
.wecom-health-row{display:flex;align-items:center;gap:8px;flex-wrap:wrap;min-width:0;}
.wecom-health-row small{opacity:.7;font-size:11px;}
</style>
