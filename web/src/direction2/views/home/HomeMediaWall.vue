<script setup lang="ts">
import { computed } from 'vue';
import D2EmployeeAvatar from '../../components/D2EmployeeAvatar.vue';
import { useI18n, type MessageKey } from '../../i18n';
import type { HomeMediaAction } from '../../api/home';

const emit = defineEmits<{ action: [action: HomeMediaAction] }>();
const { t } = useI18n();

type CardTone = 'done' | 'approval' | 'running' | 'scheduled';
type CellTone = 'ok' | 'wait' | 'muted';
type ChannelKind = 'feishu' | 'dingtalk' | 'wecom' | 'github';

interface BaseCard {
  id: string;
  avatar: string;
  channel: ChannelKind;
  tone: CardTone;
  roleKey: MessageKey;
  channelKey: MessageKey;
  statusKey: MessageKey;
  titleKey: MessageKey;
  footKey: MessageKey;
  action: HomeMediaAction;
}

type WorkCard =
  | (BaseCard & {
      kind: 'table';
      rows: { label: MessageKey; value: MessageKey; delta: MessageKey; tone: CellTone }[];
    })
  | (BaseCard & {
      kind: 'code';
      lines: { text: MessageKey; tone: CellTone }[];
    })
  | (BaseCard & {
      kind: 'approval';
      noteKey: MessageKey;
      primaryKey: MessageKey;
      secondaryKey: MessageKey;
    })
  | (BaseCard & {
      kind: 'checklist';
      items: { text: MessageKey; meta: MessageKey; state: 'done' | 'open' | 'warn' }[];
    })
  | (BaseCard & {
      kind: 'chart';
      metricKey: MessageKey;
      subKey: MessageKey;
      curve: 'up' | 'incident';
    })
  | (BaseCard & {
      kind: 'bars';
      bars: { label: MessageKey; pct: number }[];
    })
  | (BaseCard & {
      kind: 'doc';
      summaryKey: MessageKey;
      chips: { text: MessageKey; warn?: boolean }[];
    });

const WORK_ROWS: readonly (readonly WorkCard[])[] = [
  [
    {
      id: 'analyst', avatar: 'cn-v2-01', channel: 'feishu', tone: 'done', kind: 'table',
      roleKey: 'home.wall.analyst.role', channelKey: 'home.wall.analyst.channel', statusKey: 'home.wall.analyst.status',
      titleKey: 'home.wall.analyst.title', footKey: 'home.wall.analyst.foot',
      rows: [
        { label: 'home.wall.analyst.r1Label', value: 'home.wall.analyst.r1Val', delta: 'home.wall.analyst.r1Delta', tone: 'ok' },
        { label: 'home.wall.analyst.r2Label', value: 'home.wall.analyst.r2Val', delta: 'home.wall.analyst.r2Delta', tone: 'wait' },
        { label: 'home.wall.analyst.r3Label', value: 'home.wall.analyst.r3Val', delta: 'home.wall.analyst.r3Delta', tone: 'ok' },
      ],
      action: { type: 'template', target: 'business-analyst' },
    },
    {
      id: 'release', avatar: 'cn-v2-06', channel: 'github', tone: 'done', kind: 'code',
      roleKey: 'home.wall.release.role', channelKey: 'home.wall.release.channel', statusKey: 'home.wall.release.status',
      titleKey: 'home.wall.release.title', footKey: 'home.wall.release.foot',
      lines: [
        { text: 'home.wall.release.l1', tone: 'ok' },
        { text: 'home.wall.release.l2', tone: 'wait' },
        { text: 'home.wall.release.l3', tone: 'muted' },
      ],
      action: { type: 'template', target: 'release-assistant' },
    },
    {
      id: 'approval', avatar: 'cn-v2-05', channel: 'wecom', tone: 'approval', kind: 'approval',
      roleKey: 'home.wall.approval.role', channelKey: 'home.wall.approval.channel', statusKey: 'home.wall.approval.status',
      titleKey: 'home.wall.approval.title', noteKey: 'home.wall.approval.note',
      primaryKey: 'home.wall.approval.primary', secondaryKey: 'home.wall.approval.secondary',
      footKey: 'home.wall.approval.foot',
      action: { type: 'scenario', target: 'complaints' },
    },
    {
      id: 'meeting', avatar: 'cn-v2-02', channel: 'feishu', tone: 'done', kind: 'checklist',
      roleKey: 'home.wall.meeting.role', channelKey: 'home.wall.meeting.channel', statusKey: 'home.wall.meeting.status',
      titleKey: 'home.wall.meeting.title', footKey: 'home.wall.meeting.foot',
      items: [
        { text: 'home.wall.meeting.i1', meta: 'home.wall.meeting.i1Meta', state: 'done' },
        { text: 'home.wall.meeting.i2', meta: 'home.wall.meeting.i2Meta', state: 'open' },
        { text: 'home.wall.meeting.i3', meta: 'home.wall.meeting.i3Meta', state: 'warn' },
      ],
      action: { type: 'template', target: 'meeting-coordinator' },
    },
    {
      id: 'market', avatar: 'cn-v2-20', channel: 'dingtalk', tone: 'scheduled', kind: 'chart', curve: 'up',
      roleKey: 'home.wall.market.role', channelKey: 'home.wall.market.channel', statusKey: 'home.wall.market.status',
      titleKey: 'home.wall.market.title', metricKey: 'home.wall.market.metric', subKey: 'home.wall.market.sub',
      footKey: 'home.wall.market.foot',
      action: { type: 'template', target: 'market-reporter' },
    },
    {
      id: 'customer', avatar: 'cn-v2-04', channel: 'wecom', tone: 'done', kind: 'checklist',
      roleKey: 'home.wall.customer.role', channelKey: 'home.wall.customer.channel', statusKey: 'home.wall.customer.status',
      titleKey: 'home.wall.customer.title', footKey: 'home.wall.customer.foot',
      items: [
        { text: 'home.wall.customer.i1', meta: 'home.wall.customer.i1Meta', state: 'done' },
        { text: 'home.wall.customer.i2', meta: 'home.wall.customer.i2Meta', state: 'open' },
        { text: 'home.wall.customer.i3', meta: 'home.wall.customer.i3Meta', state: 'warn' },
      ],
      action: { type: 'template', target: 'customer-followup' },
    },
  ],
  [
    {
      id: 'incident', avatar: 'cn-v2-06', channel: 'feishu', tone: 'approval', kind: 'chart', curve: 'incident',
      roleKey: 'home.wall.incident.role', channelKey: 'home.wall.incident.channel', statusKey: 'home.wall.incident.status',
      titleKey: 'home.wall.incident.title', metricKey: 'home.wall.incident.metric', subKey: 'home.wall.incident.sub',
      footKey: 'home.wall.incident.foot',
      action: { type: 'scenario', target: 'incident' },
    },
    {
      id: 'feedback', avatar: 'cn-v2-05', channel: 'dingtalk', tone: 'done', kind: 'bars',
      roleKey: 'home.wall.feedback.role', channelKey: 'home.wall.feedback.channel', statusKey: 'home.wall.feedback.status',
      titleKey: 'home.wall.feedback.title', footKey: 'home.wall.feedback.foot',
      bars: [
        { label: 'home.wall.feedback.b1', pct: 34 },
        { label: 'home.wall.feedback.b2', pct: 21 },
        { label: 'home.wall.feedback.b3', pct: 14 },
      ],
      action: { type: 'template', target: 'feedback-analyst' },
    },
    {
      id: 'content', avatar: 'cn-v2-03', channel: 'wecom', tone: 'done', kind: 'doc',
      roleKey: 'home.wall.content.role', channelKey: 'home.wall.content.channel', statusKey: 'home.wall.content.status',
      titleKey: 'home.wall.content.title', summaryKey: 'home.wall.content.summary', footKey: 'home.wall.content.foot',
      chips: [
        { text: 'home.wall.content.c1' },
        { text: 'home.wall.content.c2' },
        { text: 'home.wall.content.c3' },
      ],
      action: { type: 'template', target: 'content-editor' },
    },
    {
      id: 'finance', avatar: 'cn-v2-01', channel: 'feishu', tone: 'running', kind: 'table',
      roleKey: 'home.wall.finance.role', channelKey: 'home.wall.finance.channel', statusKey: 'home.wall.finance.status',
      titleKey: 'home.wall.finance.title', footKey: 'home.wall.finance.foot',
      rows: [
        { label: 'home.wall.finance.r1Label', value: 'home.wall.finance.r1Val', delta: 'home.wall.finance.r1Delta', tone: 'ok' },
        { label: 'home.wall.finance.r2Label', value: 'home.wall.finance.r2Val', delta: 'home.wall.finance.r2Delta', tone: 'wait' },
        { label: 'home.wall.finance.r3Label', value: 'home.wall.finance.r3Val', delta: 'home.wall.finance.r3Delta', tone: 'muted' },
      ],
      action: { type: 'template', target: 'business-analyst' },
    },
    {
      id: 'legal', avatar: 'cn-v2-04', channel: 'dingtalk', tone: 'done', kind: 'doc',
      roleKey: 'home.wall.legal.role', channelKey: 'home.wall.legal.channel', statusKey: 'home.wall.legal.status',
      titleKey: 'home.wall.legal.title', summaryKey: 'home.wall.legal.summary', footKey: 'home.wall.legal.foot',
      chips: [
        { text: 'home.wall.legal.c1', warn: true },
        { text: 'home.wall.legal.c2' },
        { text: 'home.wall.legal.c3' },
      ],
      action: { type: 'section', target: 'templates' },
    },
    {
      id: 'ops', avatar: 'cn-v2-02', channel: 'feishu', tone: 'running', kind: 'checklist',
      roleKey: 'home.wall.ops.role', channelKey: 'home.wall.ops.channel', statusKey: 'home.wall.ops.status',
      titleKey: 'home.wall.ops.title', footKey: 'home.wall.ops.foot',
      items: [
        { text: 'home.wall.ops.i1', meta: 'home.wall.ops.i1Meta', state: 'done' },
        { text: 'home.wall.ops.i2', meta: 'home.wall.ops.i2Meta', state: 'done' },
        { text: 'home.wall.ops.i3', meta: 'home.wall.ops.i3Meta', state: 'warn' },
      ],
      action: { type: 'scenario', target: 'meeting' },
    },
  ],
];

// Each row is rendered twice so the CSS marquee loops seamlessly.
const loops = computed(() => WORK_ROWS.map((row, index) => ({ index, tiles: [...row, ...row] })));

function channelLogo(channel: ChannelKind): string | null {
  return channel === 'github' ? null : `/channel-logos/${channel}.png`;
}
</script>

<template>
  <div class="media-wall" :aria-label="t('home.media.wallAria')" role="group">
    <div v-for="row in loops" :key="row.index" class="mq-row" :data-row="row.index">
      <div class="mq-track" :class="row.index % 2 ? 'is-right' : 'is-left'">
        <button
          v-for="(card, i) in row.tiles"
          :key="`${card.id}-${i}`"
          type="button"
          class="mq-tile"
          :tabindex="i >= row.tiles.length / 2 ? -1 : undefined"
          :aria-hidden="i >= row.tiles.length / 2 ? 'true' : undefined"
          :aria-label="`${t(card.roleKey)} · ${t(card.titleKey)}`"
          @click="emit('action', card.action)"
        >
          <div class="wc-head">
            <div class="wc-who">
              <D2EmployeeAvatar :name="t(card.roleKey)" :preset="card.avatar" :identity-key="card.id" size="sm" rounded="square" class="wc-avatar" />
              <div class="wc-id">
                <span class="wc-role">{{ t(card.roleKey) }}</span>
                <span class="wc-channel">
                  <img v-if="channelLogo(card.channel)" :src="channelLogo(card.channel)!" alt="" width="12" height="12" />
                  <svg v-else viewBox="0 0 16 16" width="12" height="12" fill="currentColor" aria-hidden="true">
                    <path d="M8 1.2a6.8 6.8 0 0 0-2.15 13.25c.34.06.46-.15.46-.33v-1.15c-1.88.41-2.28-.9-2.28-.9-.3-.78-.75-.99-.75-.99-.62-.42.05-.41.05-.41.68.05 1.04.7 1.04.7.6 1.04 1.59.74 1.98.56.06-.44.24-.74.43-.91-1.5-.17-3.08-.75-3.08-3.34 0-.74.26-1.34.7-1.82-.07-.17-.3-.86.06-1.79 0 0 .57-.18 1.87.7a6.5 6.5 0 0 1 3.4 0c1.3-.88 1.87-.7 1.87-.7.36.93.13 1.62.06 1.79.44.48.7 1.08.7 1.82 0 2.6-1.58 3.17-3.09 3.33.24.21.46.63.46 1.27v1.88c0 .18.12.4.47.33A6.8 6.8 0 0 0 8 1.2Z" />
                  </svg>
                  <span>{{ t(card.channelKey) }}</span>
                </span>
              </div>
            </div>
            <span class="wc-status" :class="`is-${card.tone}`">
              <span v-if="card.tone === 'approval' || card.tone === 'running'" class="wc-dot" aria-hidden="true" />
              {{ t(card.statusKey) }}
            </span>
          </div>

          <div class="wc-body">
            <div class="wc-title">{{ t(card.titleKey) }}</div>

            <!-- Table / spreadsheet deliverable -->
            <div v-if="card.kind === 'table'" class="wc-table">
              <div v-for="r in card.rows" :key="r.label" class="wc-tr">
                <span class="wc-tl">{{ t(r.label) }}</span>
                <span class="wc-tv tabular">{{ t(r.value) }}</span>
                <span class="wc-td tabular" :class="`t-${r.tone}`">{{ t(r.delta) }}</span>
              </div>
            </div>

            <!-- Code / PR review deliverable -->
            <div v-else-if="card.kind === 'code'" class="wc-code">
              <div v-for="line in card.lines" :key="line.text" class="wc-cline" :class="`t-${line.tone}`">{{ t(line.text) }}</div>
            </div>

            <!-- Human-in-the-loop approval gate -->
            <div v-else-if="card.kind === 'approval'" class="wc-approval">
              <p class="wc-anote">{{ t(card.noteKey) }}</p>
              <div class="wc-abtns" aria-hidden="true">
                <span class="wc-abtn-primary">{{ t(card.primaryKey) }}</span>
                <span class="wc-abtn-sec">{{ t(card.secondaryKey) }}</span>
              </div>
            </div>

            <!-- Action items / follow-up checklist -->
            <div v-else-if="card.kind === 'checklist'" class="wc-list">
              <div v-for="item in card.items" :key="item.text" class="wc-li">
                <span class="wc-mark" :class="`m-${item.state}`" aria-hidden="true">{{ item.state === 'done' ? '✓' : item.state === 'warn' ? '!' : '○' }}</span>
                <span class="wc-lt">{{ t(item.text) }}</span>
                <span class="wc-lm" :class="item.state === 'warn' ? 't-wait' : 't-muted'">{{ t(item.meta) }}</span>
              </div>
            </div>

            <!-- Market brief / telemetry curve -->
            <div v-else-if="card.kind === 'chart'" class="wc-chart">
              <div class="wc-chart-meta">
                <strong class="tabular" :class="card.curve === 'incident' ? 't-wait' : 't-ok'">{{ t(card.metricKey) }}</strong>
                <span>{{ t(card.subKey) }}</span>
              </div>
              <svg v-if="card.curve === 'up'" viewBox="0 0 180 34" fill="none" aria-hidden="true">
                <path d="M4 28 L34 25 L62 27 L92 17 L122 20 L150 11 L176 6" stroke="var(--home-accent-text)" stroke-width="2" stroke-linecap="round" stroke-linejoin="round" />
                <circle cx="176" cy="6" r="3" fill="var(--home-mint)" />
              </svg>
              <svg v-else viewBox="0 0 180 34" fill="none" aria-hidden="true">
                <path d="M4 10 L48 11 L70 28 L104 30 L122 28" stroke="var(--home-danger)" stroke-width="2" stroke-linecap="round" stroke-linejoin="round" />
                <path d="M122 28 L142 12 L176 9" stroke="var(--home-accent-text)" stroke-width="2" stroke-dasharray="3 3" stroke-linecap="round" />
                <circle cx="122" cy="28" r="3" fill="var(--home-danger)" />
              </svg>
            </div>

            <!-- Feedback breakdown bars -->
            <div v-else-if="card.kind === 'bars'" class="wc-bars">
              <div v-for="bar in card.bars" :key="bar.label" class="wc-bar-row">
                <span class="wc-bar-label">{{ t(bar.label) }}</span>
                <span class="wc-bar-track"><span class="wc-bar-fill" :style="{ width: `${bar.pct * 2.2}%` }" /></span>
                <span class="wc-bar-pct tabular">{{ bar.pct }}%</span>
              </div>
            </div>

            <!-- Structured document / contract / messaging pack -->
            <div v-else-if="card.kind === 'doc'" class="wc-doc">
              <p class="wc-dsummary">{{ t(card.summaryKey) }}</p>
              <div class="wc-dchips">
                <span v-for="chip in card.chips" :key="chip.text" class="wc-dchip" :class="{ warn: chip.warn }">{{ t(chip.text) }}</span>
              </div>
            </div>
          </div>

          <div class="wc-foot">
            <span>{{ t(card.footKey) }}</span>
            <span class="wc-arrow" aria-hidden="true">↗</span>
          </div>
        </button>
      </div>
    </div>
  </div>
</template>

<style scoped>
.media-wall { display: flex; flex-direction: column; gap: 14px; }
.mq-row {
  overflow: hidden; width: 100%;
  -webkit-mask-image: linear-gradient(90deg, transparent 0%, #000 4%, #000 96%, transparent 100%);
  mask-image: linear-gradient(90deg, transparent 0%, #000 4%, #000 96%, transparent 100%);
}
.mq-track { display: flex; gap: 14px; width: max-content; will-change: transform; padding: 3px 0; }
.mq-track.is-left { animation: home-mq-left 100s linear infinite; }
.mq-track.is-right { animation: home-mq-right 114s linear infinite; }
.mq-row:hover .mq-track, .mq-row:focus-within .mq-track { animation-play-state: paused; }
@keyframes home-mq-left { from { transform: translateX(0); } to { transform: translateX(-50%); } }
@keyframes home-mq-right { from { transform: translateX(-50%); } to { transform: translateX(0); } }

.mq-tile {
  position: relative; flex: none; width: var(--home-tile-w, 330px); height: var(--home-tile-h, 206px);
  padding: 13px 14px 11px !important; border-radius: 16px; text-align: left;
  display: flex; flex-direction: column; gap: 9px; overflow: hidden; cursor: pointer;
  background: var(--home-wall-card-bg) !important; border: 1px solid var(--home-wall-card-line) !important;
  box-shadow: 0 10px 28px -18px var(--home-shadow);
  opacity: var(--home-wall-card-opacity, 0.88);
  transition: opacity 220ms var(--home-ease), border-color 220ms var(--home-ease), transform 260ms var(--home-ease), box-shadow 260ms var(--home-ease);
}
.mq-tile:hover, .mq-tile:focus-visible {
  opacity: 1; border-color: var(--home-mint-line) !important;
  transform: translateY(-2px); box-shadow: 0 16px 36px -20px var(--home-shadow);
}
.mq-tile:focus-visible { outline: 2px solid var(--home-mint); outline-offset: 2px; }

.wc-head { display: flex; align-items: center; justify-content: space-between; gap: 8px; flex: none; }
.wc-who { display: flex; align-items: center; gap: 9px; min-width: 0; }
.wc-avatar { flex: none; }
.wc-id { display: flex; flex-direction: column; min-width: 0; line-height: 1.25; }
.wc-role { font-size: 13px; font-weight: 700; color: var(--home-text); overflow: hidden; text-overflow: ellipsis; white-space: nowrap; }
.wc-channel { display: inline-flex; align-items: center; gap: 4px; font-size: 11px; color: var(--home-muted); margin-top: 1px; }
.wc-channel img { width: 12px; height: 12px; border-radius: 3px; object-fit: contain; background: #fff; padding: 1px; flex: none; }
.wc-channel svg { flex: none; opacity: 0.75; }

.wc-status {
  flex: none; display: inline-flex; align-items: center; gap: 5px;
  padding: 2px 8px; border-radius: 999px; font-size: 11px; font-weight: 600; white-space: nowrap;
}
.wc-status.is-done { background: var(--home-mint-soft); color: var(--home-accent-text); }
.wc-status.is-approval { background: var(--home-chip-amber-bg); color: var(--home-amber-text); border: 1px solid var(--home-chip-amber-line); }
.wc-status.is-running { background: var(--home-status-run-bg); color: var(--home-status-run-text); }
.wc-status.is-scheduled { background: var(--home-surface-2); color: var(--home-text-3); }
.wc-dot { width: 5px; height: 5px; border-radius: 999px; background: currentColor; flex: none; }

.wc-body {
  flex: 1; min-height: 0; padding: 9px 11px; border-radius: 11px;
  background: var(--home-wall-card-sub); border: 1px solid var(--home-divider);
  display: flex; flex-direction: column; gap: 6px; overflow: hidden;
}
.wc-title {
  flex: none; font-size: 12px; font-weight: 700; color: var(--home-text-1);
  overflow: hidden; text-overflow: ellipsis; white-space: nowrap;
}

/* Table */
.wc-table { display: flex; flex-direction: column; gap: 4px; font-size: 11px; }
.wc-tr { display: grid; grid-template-columns: minmax(0, 1fr) auto auto; gap: 8px; align-items: center; }
.wc-tl { color: var(--home-muted); overflow: hidden; text-overflow: ellipsis; white-space: nowrap; }
.wc-tv { color: var(--home-text-1); font-weight: 600; }
.wc-td { font-weight: 600; min-width: 44px; text-align: right; }

/* Code / PR */
.wc-code { display: flex; flex-direction: column; gap: 4px; font-family: ui-monospace, 'SF Mono', Menlo, Consolas, monospace; font-size: 11px; }
.wc-cline { overflow: hidden; text-overflow: ellipsis; white-space: nowrap; }

/* Approval */
.wc-approval { display: flex; flex-direction: column; gap: 7px; }
.wc-anote { margin: 0; font-size: 11px; color: var(--home-text-2); line-height: 1.45; overflow: hidden; text-overflow: ellipsis; white-space: nowrap; }
.wc-abtns { display: flex; gap: 6px; }
.wc-abtn-primary { padding: 3px 10px; border-radius: 999px; font-size: 11px; font-weight: 700; background: var(--home-amber); color: #0a0a0a; }
.wc-abtn-sec { padding: 3px 9px; border-radius: 999px; font-size: 11px; font-weight: 600; border: 1px solid var(--home-amber-line); color: var(--home-amber-text); }

/* Checklist */
.wc-list { display: flex; flex-direction: column; gap: 4px; font-size: 11px; }
.wc-li { display: flex; align-items: center; gap: 6px; min-width: 0; }
.wc-mark { flex: none; width: 13px; text-align: center; font-size: 11px; font-weight: 700; }
.wc-mark.m-done { color: var(--home-accent-text); }
.wc-mark.m-open { color: var(--home-muted); }
.wc-mark.m-warn { color: var(--home-amber-text); }
.wc-lt { flex: 1; min-width: 0; color: var(--home-text-2); overflow: hidden; text-overflow: ellipsis; white-space: nowrap; }
.wc-lm { flex: none; font-size: 11px; font-weight: 600; }

/* Chart */
.wc-chart { display: flex; flex-direction: column; gap: 4px; }
.wc-chart-meta { display: flex; align-items: baseline; justify-content: space-between; gap: 8px; font-size: 11px; }
.wc-chart-meta strong { font-size: 12px; font-weight: 700; white-space: nowrap; }
.wc-chart-meta span { color: var(--home-muted); overflow: hidden; text-overflow: ellipsis; white-space: nowrap; }
.wc-chart svg { width: 100%; height: 32px; display: block; }

/* Bars */
.wc-bars { display: flex; flex-direction: column; gap: 5px; font-size: 11px; }
.wc-bar-row { display: grid; grid-template-columns: minmax(0, 1.2fr) minmax(0, 1fr) 30px; gap: 8px; align-items: center; }
.wc-bar-label { color: var(--home-text-2); overflow: hidden; text-overflow: ellipsis; white-space: nowrap; }
.wc-bar-track { height: 6px; border-radius: 999px; background: var(--home-surface-2); overflow: hidden; }
.wc-bar-fill { display: block; height: 100%; border-radius: 999px; background: var(--home-mint); }
.wc-bar-pct { color: var(--home-muted); font-weight: 600; text-align: right; }

/* Doc */
.wc-doc { display: flex; flex-direction: column; gap: 7px; }
.wc-dsummary { margin: 0; font-size: 11px; color: var(--home-text-2); line-height: 1.45; display: -webkit-box; -webkit-line-clamp: 2; -webkit-box-orient: vertical; overflow: hidden; }
.wc-dchips { display: flex; flex-wrap: nowrap; gap: 5px; overflow: hidden; }
.wc-dchip { padding: 2px 7px; border-radius: 6px; font-size: 10px; font-weight: 600; white-space: nowrap; background: var(--home-surface-2); color: var(--home-text-2); border: 1px solid var(--home-line); }
.wc-dchip.warn { background: var(--home-chip-amber-bg); color: var(--home-amber-text); border-color: var(--home-chip-amber-line); }

/* Shared tones & footer */
.t-ok { color: var(--home-accent-text); }
.t-wait { color: var(--home-amber-text); }
.t-muted { color: var(--home-muted); }
.tabular { font-variant-numeric: tabular-nums; }
.wc-foot {
  display: flex; align-items: center; justify-content: space-between; gap: 8px; flex: none;
  font-size: 11px; color: var(--home-muted);
}
.wc-foot > span:first-child { overflow: hidden; text-overflow: ellipsis; white-space: nowrap; }
.wc-arrow { flex: none; font-size: 12px; color: var(--home-faint); transition: color 180ms var(--home-ease), transform 180ms var(--home-ease); }
.mq-tile:hover .wc-arrow { color: var(--home-accent-text); transform: translate(2px, -2px); }

@media (max-width: 767px) {
  .mq-tile { padding: 10px 11px 9px !important; gap: 6px; border-radius: 14px; }
  .wc-body { padding: 7px 9px; gap: 4px; }
  .wc-tr:nth-child(n + 3), .wc-cline:nth-child(n + 3), .wc-li:nth-child(n + 3), .wc-bar-row:nth-child(n + 3) { display: none; }
  .wc-foot { display: none; }
}
@media (prefers-reduced-motion: reduce) {
  .mq-track.is-left, .mq-track.is-right { animation: none; }
  .mq-tile, .wc-arrow { transition: none; }
}
</style>
