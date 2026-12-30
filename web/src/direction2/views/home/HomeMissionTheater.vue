<script setup lang="ts">
import { computed, reactive, ref } from 'vue';
import D2EmployeeAvatar from '../../components/D2EmployeeAvatar.vue';
import { useI18n } from '../../i18n';
import { SCENARIO_KEYS, type ScenarioKey } from '../../api/home';

const props = defineProps<{ guest: boolean; collapsible?: boolean }>();
const emit = defineEmits<{ runReal: [scenario: ScenarioKey] }>();
const { t } = useI18n();

const COLLAPSE_KEY = 'kiko:home-theater-collapsed';
const readCollapsed = () => { try { return localStorage.getItem(COLLAPSE_KEY) === '1'; } catch { return false; } };
const collapsed = ref(props.collapsible === true && readCollapsed());
function setCollapsed(value: boolean) {
  collapsed.value = value;
  try { localStorage.setItem(COLLAPSE_KEY, value ? '1' : '0'); } catch { /* storage unavailable */ }
}

const current = ref<ScenarioKey>('complaints');
const approved = reactive<Record<ScenarioKey, boolean>>({ complaints: false, meeting: false, incident: false });
const owner = ref<'A' | 'B'>('A');
const ownerShort = computed(() => owner.value === 'A' ? t('home.theater.meeting.ownerA') : t('home.theater.meeting.ownerB'));
const approveLabel = computed(() => current.value === 'incident' ? t('home.theater.incident.approve') : t('home.theater.complaints.approve'));
const avatarFor: Record<ScenarioKey, string> = { complaints: 'v3-016', meeting: 'v3-032', incident: 'v3-042' };
const done = computed(() => approved[current.value]);

function approve(choice?: 'A' | 'B') {
  if (choice) owner.value = choice;
  approved[current.value] = true;
}
function reset() { approved[current.value] = false; }
function focusScenario(key: ScenarioKey) { current.value = key; setCollapsed(false); }
defineExpose({ focusScenario });
</script>

<template>
  <section class="theater" :aria-label="t('home.theater.title')">
    <div v-if="collapsed" class="theater-collapsed">
      <span>{{ t('home.theater.collapsed') }}</span>
      <button type="button" class="link-mint" @click="setCollapsed(false)">{{ t('home.theater.expand') }}</button>
    </div>
    <div v-else class="theater-card">
      <header class="theater-head">
        <div>
          <h2>{{ t('home.theater.title') }}</h2>
          <p>{{ t('home.theater.sub') }}</p>
        </div>
        <div class="theater-head-actions">
          <div class="seg" role="tablist" :aria-label="t('home.theater.tabsAria')">
            <button
              v-for="key in SCENARIO_KEYS" :key="key" type="button" role="tab" class="seg-btn"
              :aria-selected="current === key" @click="current = key"
            >{{ t(`home.theater.tab.${key}`) }}</button>
          </div>
          <button v-if="collapsible" type="button" class="link-muted" @click="setCollapsed(true)">{{ t('home.theater.collapse') }}</button>
        </div>
      </header>

      <div class="theater-body">
        <div class="theater-chat">
          <div class="bubble-row user">
            <div class="bubble" :class="{ alert: current === 'incident' }">{{ t(`home.theater.${current}.user`) }}</div>
          </div>
          <div class="agent-row">
            <D2EmployeeAvatar still :name="t('home.theater.agentAlt')" :preset="avatarFor[current]" size="sm" class="agent-avatar" />
            <div class="agent-col">
              <p class="agent-text">{{ t(`home.theater.${current}.agent`) }}</p>
              <div v-if="!done" class="approval">
                <div class="approval-head">
                  <span>{{ t('home.theater.waiting') }} · {{ t(`home.theater.${current}.approvalTitle`) }}</span>
                  <span v-if="current === 'complaints'" class="approval-meta">{{ t('home.theater.complaints.approvalMeta') }}</span>
                </div>
                <p>{{ t(`home.theater.${current}.approvalText`) }}</p>
                <div class="approval-actions">
                  <template v-if="current === 'meeting'">
                    <button type="button" class="btn-amber" @click="approve('A')">{{ t('home.theater.meeting.approveA') }}</button>
                    <button type="button" class="btn-amber-outline" @click="approve('B')">{{ t('home.theater.meeting.approveB') }}</button>
                  </template>
                  <button v-else type="button" class="btn-amber" @click="approve()">{{ approveLabel }}</button>
                </div>
              </div>
              <div v-else class="done-card">
                <div class="done-head">✓ {{ current === 'meeting' ? t('home.theater.meeting.doneTitle', { owner: ownerShort }) : t(`home.theater.${current}.doneTitle`) }}</div>
                <p>{{ current === 'meeting' ? t('home.theater.meeting.doneBody', { owner: ownerShort }) : t(`home.theater.${current}.doneBody`) }}</p>
              </div>
            </div>
          </div>
          <footer class="theater-foot">
            <span>{{ done ? t(`home.theater.${current}.hintDone`) : t(`home.theater.${current}.hintPending`) }}</span>
            <div class="theater-foot-actions">
              <button type="button" class="link-muted" @click="reset">{{ t('home.theater.reset') }}</button>
              <button type="button" class="btn-mint" @click="emit('runReal', current)">{{ guest ? t('home.theater.runRealGuest') : t('home.theater.runReal') }}</button>
            </div>
          </footer>
        </div>

        <div class="theater-tasks">
          <template v-if="current === 'complaints'">
            <div class="tasks-head"><strong>{{ t('home.theater.tasksTitle') }}</strong></div>
            <div class="task">
              <div class="task-head"><span>{{ t('home.theater.complaints.task1') }}</span><span class="ok">{{ t('home.theater.done') }}</span></div>
              <p>{{ t('home.theater.complaints.task1Body') }}</p>
            </div>
            <div class="task" :class="done ? 'is-done' : 'is-waiting'">
              <div class="task-head"><span>{{ t('home.theater.complaints.task2') }}</span><span :class="done ? 'ok' : 'wait'">{{ done ? t('home.theater.done') : t('home.theater.waiting') }}</span></div>
              <ol>
                <li>✓ {{ t('home.theater.complaints.step1') }}</li>
                <li>✓ {{ t('home.theater.complaints.step2') }}</li>
                <li :class="done ? 'ok' : 'wait'">{{ done ? '✓ ' + t('home.theater.complaints.step3Done') : '● ' + t('home.theater.complaints.step3Pending') }}</li>
              </ol>
            </div>
            <div class="artifact">
              <div><div class="mono">{{ t('home.theater.complaints.artifact') }}</div><div class="muted">{{ t('home.theater.complaints.artifactDesc') }}</div></div>
            </div>
          </template>
          <template v-else-if="current === 'meeting'">
            <div class="tasks-head"><strong>{{ t('home.theater.tasksTitle') }}</strong></div>
            <div class="task"><div class="task-head"><span>{{ t('home.theater.meeting.task1') }}</span><span class="ok">✓</span></div><p>{{ t('home.theater.meeting.task1Body') }}</p></div>
            <div class="task"><div class="task-head"><span>{{ t('home.theater.meeting.task2') }}</span><span class="ok">✓</span></div><p>{{ t('home.theater.meeting.task2Body') }}</p></div>
            <div class="task" :class="done ? 'is-done' : 'is-waiting'">
              <div class="task-head"><span>{{ t('home.theater.meeting.task3') }}</span><span :class="done ? 'ok' : 'wait'">{{ done ? '✓' : '●' }}</span></div>
              <p>{{ done ? t('home.theater.meeting.task3Done', { owner: ownerShort }) : t('home.theater.meeting.task3Pending') }}</p>
            </div>
          </template>
          <template v-else>
            <div class="tasks-head">
              <strong>{{ t('home.theater.incident.metric') }}</strong>
              <span class="mono" :class="done ? 'ok' : 'bad'">{{ done ? t('home.theater.incident.metricOk') : t('home.theater.incident.metricBad') }}</span>
            </div>
            <div class="chart">
              <svg viewBox="0 0 320 110" fill="none" role="img" :aria-label="t('home.theater.incident.metric')">
                <line x1="0" y1="24" x2="320" y2="24" style="stroke: var(--home-line)" stroke-dasharray="4 4" />
                <line x1="0" y1="74" x2="320" y2="74" style="stroke: var(--home-danger-grid)" stroke-dasharray="4 4" />
                <text x="4" y="88" style="fill: var(--home-danger-label)" font-size="11">{{ t('home.theater.incident.threshold') }}</text>
                <path d="M12 24 L84 25 L112 24 L132 82 L175 88 L205 84" style="stroke: var(--home-danger)" stroke-width="2.5" stroke-linecap="round" stroke-linejoin="round" />
                <path class="recovery" :class="{ on: done }" d="M205 84 L228 32 L258 24 L310 22" stroke="#2bcf99" stroke-width="2.8" stroke-linecap="round" stroke-linejoin="round" />
                <circle :cx="done ? 310 : 205" :cy="done ? 22 : 84" r="4" :fill="done ? '#2bcf99' : '#ff6b6b'" />
              </svg>
            </div>
            <div class="log mono">
              <div>{{ t('home.theater.incident.log1') }}</div>
              <div>{{ t('home.theater.incident.log2') }}</div>
              <div :class="done ? 'ok' : 'wait'">{{ done ? t('home.theater.incident.log3Done') : t('home.theater.incident.log3Pending') }}</div>
            </div>
          </template>
        </div>
      </div>
    </div>
  </section>
</template>

<style scoped>
.theater-card {
  border-radius: 24px;
  background: var(--home-surface);
  border: 1px solid var(--home-line);
  box-shadow: 0 1px 2px rgba(24, 23, 21, 0.03), 0 14px 36px -24px var(--home-shadow);
  overflow: hidden;
}
.theater-collapsed { display: flex; justify-content: space-between; align-items: center; gap: 16px; padding: 14px 20px; border-radius: 16px; background: var(--home-surface-1); border: 1px solid var(--home-line); color: var(--home-text-2); font-size: 14px; }
.theater-head { display: flex; flex-wrap: wrap; justify-content: space-between; align-items: center; gap: 16px; padding: 24px 32px 20px; border-bottom: 1px solid var(--home-divider); }
.theater-head h2 { margin: 0; font-size: clamp(20px, 2vw, 26px); font-weight: 700; letter-spacing: -0.01em; line-height: 1.3; }
.theater-head p { margin: 4px 0 0; color: var(--home-muted); font-size: 14px; }
.theater-head-actions { display: flex; align-items: center; gap: 12px; flex-wrap: wrap; max-width: 100%; }
.seg { display: inline-flex; gap: 2px; padding: 4px; border-radius: 999px; background: var(--home-surface-2); border: 1px solid var(--home-line); overflow-x: auto; max-width: 100%; scrollbar-width: none; }
.seg::-webkit-scrollbar { display: none; }
.seg-btn { padding: 7px 15px; border-radius: 999px; font-size: 13px; font-weight: 500; color: var(--home-muted); white-space: nowrap; transition: background-color 160ms var(--home-ease), color 160ms var(--home-ease); }
.seg-btn:hover { color: var(--home-text); }
.seg-btn[aria-selected="true"] { background: var(--home-mint); color: var(--home-on-mint); font-weight: 700; }
.theater-body { display: grid; grid-template-columns: minmax(0, 7fr) minmax(0, 5fr); }
.theater-chat { padding: 28px 32px; border-right: 1px solid var(--home-divider); display: flex; flex-direction: column; gap: 16px; }
.theater-tasks { padding: 28px; background: var(--home-inset); display: flex; flex-direction: column; gap: 14px; }
.bubble-row { display: flex; justify-content: flex-end; }
.bubble { max-width: 88%; padding: 12px 16px; border-radius: 16px 4px 16px 16px; background: var(--home-surface-2); border: 1px solid var(--home-line-2); color: var(--home-text-1); font-size: 14px; line-height: 1.65; }
.bubble.alert { background: var(--home-danger-bg); border-color: var(--home-danger-line); color: var(--home-danger-text); }
.agent-row { display: flex; gap: 12px; align-items: flex-start; }
.agent-avatar { box-shadow: 0 0 0 2px var(--home-mint-line); border-radius: 999px; }
.agent-col { flex: 1; min-width: 0; display: flex; flex-direction: column; gap: 12px; }
.agent-text { margin: 0; color: var(--home-text-2); font-size: 14px; line-height: 1.65; }
.approval { border-radius: 16px; background: var(--home-amber-bg); border: 1px solid var(--home-amber-line); padding: 16px; display: flex; flex-direction: column; gap: 12px; }
.approval-head { display: flex; justify-content: space-between; gap: 8px; flex-wrap: wrap; font-size: 13px; font-weight: 700; color: var(--home-amber-text); }
.approval-meta { font-weight: 500; color: var(--home-amber-meta); }
.approval p { margin: 0; color: var(--home-amber-body); font-size: 13px; line-height: 1.6; }
.approval-actions { display: flex; flex-wrap: wrap; gap: 10px; }
.btn-amber, .btn-amber-outline { height: 36px; padding: 0 16px; border-radius: 999px; font-size: 13px; font-weight: 700; transition: background-color 160ms var(--home-ease); }
.btn-amber { background: var(--home-amber); color: #0a0a0a; }
.btn-amber:hover { background: #ffc657; }
.btn-amber-outline { border: 1px solid var(--home-amber-line); color: var(--home-amber-outline-text); }
.btn-amber-outline:hover { background: var(--home-hover); }
.done-card { border-radius: 16px; background: var(--home-done-bg); border: 1px solid var(--home-mint-line); padding: 16px; }
.done-head { font-size: 13px; font-weight: 700; color: var(--home-accent-text); }
.done-card p { margin: 8px 0 0; padding: 12px; border-radius: 12px; background: var(--home-inset); border: 1px solid var(--home-line); color: var(--home-text-1); font-size: 13px; line-height: 1.65; }
.theater-foot { margin-top: auto; padding-top: 16px; border-top: 1px solid var(--home-divider); display: flex; flex-wrap: wrap; justify-content: space-between; align-items: center; gap: 12px; font-size: 13px; color: var(--home-muted); }
.theater-foot-actions { display: flex; align-items: center; gap: 14px; flex-wrap: wrap; }
.btn-mint {
  display: inline-flex;
  align-items: center;
  justify-content: center;
  gap: 6px;
  height: 36px;
  padding: 0 18px !important;
  border-radius: 999px;
  background: var(--home-mint) !important;
  color: var(--home-on-mint) !important;
  font-size: 13px;
  font-weight: 700;
  white-space: nowrap;
  transition: background-color 160ms var(--home-ease), transform 160ms var(--home-ease), box-shadow 160ms var(--home-ease);
}
.btn-mint:hover {
  background: var(--home-mint-hover) !important;
  box-shadow: 0 6px 18px -8px rgba(43, 207, 153, 0.55);
}
.btn-mint:active { transform: scale(0.98); }
.link-muted {
  color: var(--home-muted) !important;
  font-size: 13px;
  font-weight: 500;
  padding: 4px 2px !important;
  transition: color 160ms var(--home-ease);
}
.link-muted:hover { color: var(--home-text) !important; }
.link-mint {
  color: var(--home-accent-text) !important;
  font-size: 13px;
  font-weight: 600;
  transition: opacity 160ms var(--home-ease);
}
.link-mint:hover { opacity: 0.82; }
.tasks-head { display: flex; justify-content: space-between; align-items: center; gap: 8px; font-size: 14px; }
.task { border-radius: 12px; background: var(--home-surface-1); border: 1px solid var(--home-line); padding: 14px; }
.task.is-waiting { border-color: var(--home-amber-line); }
.task.is-done { border-color: var(--home-mint-line); }
.task-head { display: flex; justify-content: space-between; gap: 8px; font-size: 13px; font-weight: 600; }
.task p { margin: 6px 0 0; font-size: 12px; color: var(--home-muted); line-height: 1.55; }
.task ol { margin: 8px 0 0; padding: 0; list-style: none; display: flex; flex-direction: column; gap: 6px; font-size: 12px; color: var(--home-text-3); }
.artifact { border-radius: 12px; background: var(--home-inset); border: 1px solid var(--home-line); padding: 14px; font-size: 12px; }
.chart { border-radius: 12px; background: var(--home-inset); border: 1px solid var(--home-line); padding: 16px; }
.chart svg { width: 100%; height: 128px; display: block; }
.recovery { stroke-dasharray: 240; stroke-dashoffset: 240; transition: stroke-dashoffset 850ms var(--home-ease); }
.recovery.on { stroke-dashoffset: 0; }
.log { border-radius: 12px; background: var(--home-surface-1); border: 1px solid var(--home-line); padding: 14px; font-size: 12px; color: var(--home-text-3); display: flex; flex-direction: column; gap: 6px; overflow-wrap: anywhere; }
.ok { color: var(--home-accent-text); }
.wait { color: var(--home-amber-text); }
.bad { color: var(--home-danger); }
.muted { color: var(--home-muted); }
.mono { font-family: ui-monospace, 'SF Mono', Menlo, Consolas, monospace; font-variant-numeric: tabular-nums; }
@media (max-width: 1023px) {
  .theater-body { grid-template-columns: 1fr; }
  .theater-chat { border-right: 0; border-bottom: 1px solid var(--home-divider); }
}
@media (max-width: 640px) {
  .theater-head, .theater-chat, .theater-tasks { padding: 20px; }
}
@media (prefers-reduced-motion: reduce) { .recovery { transition: none; } }
</style>
