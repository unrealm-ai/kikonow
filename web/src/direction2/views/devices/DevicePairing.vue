<script setup lang="ts">
import { computed, onMounted, onUnmounted, ref, shallowRef } from 'vue';
import { NAlert, NButton, NInput, NModal, NRadio, NRadioGroup, NSelect } from 'naive-ui';
import { agentsApi } from '../../api/agents';
import { devicesApi, type PairingPreview } from '../../api/devices';
import { t } from '../../i18n';
import { actionName, deviceTime, requestError } from './labels';

const props = defineProps<{ workspace: string; workspaceName: string }>();
const emit = defineEmits<{ close: []; paired: [name: string, grantId: string] }>();
const shortCode = ref('');
const code = computed(() => shortCode.value.trim().toUpperCase());
const valid = computed(() => /^[A-Z0-9]{4}-?[A-Z0-9]{4}$/.test(code.value));
const preview = shallowRef<PairingPreview>();
const now = ref(Date.now());
const expired = computed(() => preview.value && now.value >= Date.parse(preview.value.expires_at));
const busy = ref(false);
const error = shallowRef<unknown>();
const mode = ref<'single' | 'any'>('any');
const employee = ref<string | null>(null);
const selected = computed(() => preview.value?.agent_id || (mode.value === 'single' ? employee.value : undefined));
const loadingAgents = ref(false);
const agentError = shallowRef<unknown>();
const agents = shallowRef<Array<{ value: string; label: string }>>();
const lifetime = new AbortController();
let tick: ReturnType<typeof setInterval>;
onMounted(() => { tick = setInterval(() => { now.value = Date.now(); }, 1000); });
onUnmounted(() => { lifetime.abort(); clearInterval(tick); });

async function loadAgents() {
  if (loadingAgents.value || agents.value) return;
  loadingAgents.value = true;
  agentError.value = undefined;
  try {
    const options = new Map<string, string>();
    const read = AbortSignal.any([lifetime.signal, AbortSignal.timeout(15_000)]);
    const seen = new Set<string>();
    for (let page = 1; ; page++) {
      const result = await agentsApi.list(props.workspace, page, read, { enabled: true });
      read.throwIfAborted();
      for (const item of result.items) {
        if (seen.has(item.id)) throw new Error('Duplicate employee');
        seen.add(item.id);
        if (item.enabled && item.can_chat) options.set(item.id, item.name);
      }
      if (!result.items.length || seen.size >= result.total) break;
    }
    agents.value = Array.from(options, ([value, label]) => ({ value, label }));
  } catch (e) {
    if (!lifetime.signal.aborted) agentError.value = e;
  } finally {
    loadingAgents.value = false;
  }
}
function choose(value: 'single' | 'any') {
  mode.value = value;
  if (value === 'single') void loadAgents();
}
function back() {
  preview.value = undefined;
  error.value = undefined;
  shortCode.value = '';
  mode.value = 'any';
  employee.value = null;
}
async function submit() {
  if (busy.value || !valid.value || expired.value || selected.value === null) return;
  busy.value = true;
  error.value = undefined;
  try {
    if (!preview.value) {
      const info = await devicesApi.inspect(props.workspace, code.value, lifetime.signal);
      if (!lifetime.signal.aborted) preview.value = info;
      return;
    }
    const name = preview.value.name;
    const grant = await devicesApi.authorize(props.workspace, code.value, selected.value, lifetime.signal);
    if (!lifetime.signal.aborted) emit('paired', name, grant.grant_id);
  } catch (e) {
    if (!lifetime.signal.aborted) error.value = e;
  } finally {
    busy.value = false;
  }
}
</script>

<template>
  <NModal :show="true" preset="card" :title="t('settings.devices.pair')" style="width: min(500px, 94vw)"
    :mask-closable="!busy" :close-on-esc="!busy" :closable="!busy" @close="emit('close')"
    @update:show="show => { if (!show) emit('close'); }">
    <form class="pairing" @submit.prevent="submit">
      <template v-if="!preview">
        <p>{{ t('settings.devices.pairHelp') }}</p>
        <label for="device-code">{{ t('settings.devices.code') }}</label>
        <NInput v-model:value="shortCode" :disabled="busy" :maxlength="12"
          :placeholder="t('settings.devices.codeExample')"
          :input-props="{ id: 'device-code', autocomplete: 'off', spellcheck: false }" />
      </template>
      <template v-else>
        <strong>{{ t('settings.devices.verifyScope') }}</strong>
        <section class="pair-summary">
          <strong>{{ preview.name }}</strong>
          <span>{{ preview.environment.os }} {{ preview.environment.os_version }} · {{ preview.environment.arch }}</span>
          <span>{{ workspaceName }}</span>
          <span>{{ t('settings.devices.expiresCode') }} · {{ deviceTime(preview.expires_at) }}</span>
        </section>
        <strong>{{ t('settings.devices.capabilities') }}</strong>
        <div class="capabilities">
          <span v-for="item of preview.capabilities" :key="item">{{ actionName(item) }}</span>
        </div>
        <template v-if="preview.agent_id">
          <strong>{{ t('settings.devices.fixed') }}</strong>
          <div>{{ preview.agent_name || preview.agent_id }}</div>
        </template>
        <template v-else>
          <strong>{{ t('settings.devices.scope') }}</strong>
          <NRadioGroup :value="mode" class="pair-scope" :disabled="busy || expired" @update:value="v => choose(v === 'single' ? 'single' : 'any')">
            <NRadio value="any">{{ t('settings.devices.any') }}</NRadio>
            <NRadio value="single">{{ t('settings.devices.single') }}</NRadio>
          </NRadioGroup>
          <template v-if="mode === 'single'">
            <NAlert v-if="agentError" type="error">
              {{ requestError(agentError) }} <NButton text @click="loadAgents">{{ t('common.action.retry') }}</NButton>
            </NAlert>
            <p v-else-if="agents?.length === 0">{{ t('settings.devices.noAgents') }}</p>
            <NSelect v-else v-model:value="employee" filterable :options="agents || []"
              :loading="loadingAgents" :disabled="busy || expired" :placeholder="t('settings.devices.select')" />
          </template>
        </template>
        <p>{{ t('settings.devices.consent') }}</p>
      </template>
      <NAlert v-if="expired || error" type="error">{{ expired ? t('settings.devices.expiredCode') : requestError(error, !!preview) }}</NAlert>
      <footer>
        <NButton v-if="preview" :disabled="busy" @click="back">{{ t('common.action.back') }}</NButton>
        <NButton v-else :disabled="busy" @click="emit('close')">{{ t('common.action.cancel') }}</NButton>
        <NButton type="primary" attr-type="submit" :loading="busy" :disabled="!valid || expired || selected === null">
          {{ preview ? t('settings.devices.confirmPair') : t('settings.devices.inspect') }}
        </NButton>
      </footer>
    </form>
  </NModal>
</template>

<style scoped>
.pairing, .pair-summary, .pair-scope { display: flex; flex-direction: column; gap: 10px; overflow-wrap: anywhere; }
.pairing { color: var(--id-text-primary); font-size: 13px; }
.pairing p { margin: 0; color: var(--id-text-secondary); line-height: 1.6; }
.pair-summary { padding: 14px 16px; gap: 3px; border-radius: var(--id-radius-md); background: var(--id-bg-subtle); color: var(--id-text-secondary); }
.pair-summary strong { color: var(--id-text-primary); font-size: 15px; }
.capabilities, footer { display: flex; flex-wrap: wrap; gap: 8px; }
.capabilities span { padding: 3px 8px; border-radius: var(--id-radius-sm); background: var(--id-accent-primary-soft); color: var(--id-accent-primary-hover); }
footer { justify-content: flex-end; padding-top: 8px; }
</style>
