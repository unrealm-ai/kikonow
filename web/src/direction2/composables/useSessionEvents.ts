import { computed, onScopeDispose, ref, shallowRef, watch, type Ref } from 'vue';
import { D2ApiError } from '../api/client';
import { eventTypes, managerApi, mergeEvents, projectEvents, type ManagerSession, type SessionEvent } from '../api/manager';
import { t, type MessageKey } from '../i18n';

type LocalizedText = { key: MessageKey } | { raw: string } | null;

class LocalizedStreamError extends Error {
  readonly key: MessageKey;
  constructor(key: MessageKey) {
    super(t(key));
    this.key = key;
  }
}

export function useSessionEvents(workspace: Ref<string>, sessionID: Ref<string>, changed?: (event: SessionEvent) => void, turnID?: Ref<string | undefined>, live?: Ref<boolean>) {
  const events = shallowRef<SessionEvent[]>([]);
  const session = shallowRef<ManagerSession | null>(null);
  const loading = ref(false), loadingOlder = ref(false);
  const errorState = ref<LocalizedText>(null);
  const olderError = ref<LocalizedText>(null);
  const connectionState = ref<LocalizedText>(null);
  const error = computed(() => {
    const state = errorState.value ?? olderError.value;
    return !state ? '' : 'key' in state ? t(state.key) : state.raw;
  });
  const connection = computed(() => !connectionState.value ? '' : 'key' in connectionState.value ? t(connectionState.value.key) : connectionState.value.raw);
  const olderCursor = ref<string | null>(null);
  let reconnectDelay = 2000;
  let refreshAgain = false;
  let generation = 0, controller: AbortController | null = null, source: EventSource | null = null;
  let retry: ReturnType<typeof setTimeout> | null = null, refreshPending = false;
  function setError(e: unknown, fallback: MessageKey, target = errorState) {
    target.value = e instanceof LocalizedStreamError
      ? { key: e.key }
      : e instanceof Error
        ? { raw: e.message }
        : { key: fallback };
  }
  let failures = 0, badArgument = false;
  function close() {
    generation++;
    controller?.abort(); controller = null;
    source?.close(); source = null;
    if (retry !== null) clearTimeout(retry);
    retry = null; refreshPending = false; refreshAgain = false;
    loading.value = loadingOlder.value = false;
  }
  function clearHistory() { events.value = []; session.value = null; olderCursor.value = null; olderError.value = null; }
  function stop(e: unknown, clear = false) {
    close();
    if (clear) clearHistory();
    setError(e, 'chat.stream.error.cannotRecover');
    connectionState.value = { key: 'chat.stream.stopped' };
  }
  function schedule(g: number, run: () => void, reason?: unknown, polling = false) {
    if (retry !== null || g !== generation) return;
    const after = reason instanceof D2ApiError ? (reason.retryAfterSeconds || 0) * 1000 : 0;
    const delay = polling ? 30000 : reconnectDelay;
    reconnectDelay = Math.min(delay * 2, 30000);
    retry = setTimeout(() => {
      retry = null;
      if (g === generation) run();
    }, Math.max(after, delay + Math.floor(Math.random() * 80)));
  }
  function protocolError(e: unknown, invalidArgument = false, history = false) {
    close();
    if (invalidArgument && badArgument) { stop(e); return; }
    badArgument ||= invalidArgument;
    failures++;
    console.warn('session.stream.invalid', sessionID.value, invalidArgument ? 'invalid_argument' : history ? 'history' : 'event');
    if (history && failures >= 3) { stop(e); return; }
    setError(e, 'chat.stream.error.invalidEventFormat');
    connectionState.value = { key: 'chat.stream.reconnecting' };
    schedule(generation, () => void load(true, true));
  }
  function failed(e: unknown, run: () => void, history = false) {
    if (e instanceof LocalizedStreamError || (e instanceof D2ApiError && e.code === 'INVALID_JSON_RESPONSE')) {
      protocolError(e, false, history); return;
    }
    if (e instanceof D2ApiError) {
      if (e.code === 'invalid_cursor' && ![401,403,404].includes(e.status)) { protocolError(e, false, history); return; }
      if (e.status < 500 && ![408,429].includes(e.status)) { stop(e, [401,403,404].includes(e.status)); return; }
    }
    setError(e, 'chat.stream.error.cannotRecover');
    connectionState.value = { key: 'chat.stream.reconnecting' };
    schedule(generation, run, e);
  }
  function validActions(actions: unknown) {
    return actions == null || (Array.isArray(actions) && actions.every(action => typeof action?.type === 'string'));
  }
  function validSession(value: ManagerSession, id: string) {
    if (value?.id !== id || !value.execution || typeof value.execution !== 'object' || !validActions(value.execution.required_actions)) throw new LocalizedStreamError('chat.stream.error.invalidEventFormat');
    return value;
  }
  function validate(items: SessionEvent[], id: string) {
    if (!Array.isArray(items) || items.some(e => e?.session_id !== id || typeof e.seq !== 'string' ||
      !/^[1-9]\d*$/.test(e.seq) || !eventTypes.includes(e.type) ||
      (e.content != null && (!Array.isArray(e.content) || e.content.some(p => !p || typeof p.type !== 'string' || (p.type === 'text' && typeof p.text !== 'string')))) ||
      !validActions(e.required_actions))) {
      throw new LocalizedStreamError('chat.stream.error.invalidEventFormat');
    }
  }
  async function refresh() {
    const g = generation, id = sessionID.value;
    if (!id || !controller) return;
    if (refreshPending) { refreshAgain = true; return; }
    refreshPending = true;
    try {
      const value = await managerApi.session(workspace.value, id, controller.signal);
      if (g === generation) session.value = validSession(value, id);
    } catch (e) {
      if (g === generation) failed(e, () => void load(true, true));
    } finally {
      if (g === generation) {
        refreshPending = false;
        if (refreshAgain) { refreshAgain = false; void refresh(); }
      }
    }
  }
  function open(cursor: string, g: number, w: string, id: string) {
    if (g !== generation || live?.value === false) return;
    source?.close();
    const stream = new EventSource(managerApi.streamURL(w, id, cursor, turnID?.value || ''), { withCredentials: true });
    source = stream;
    const active = () => g === generation && source === stream;
    let last = cursor;
    stream.onopen = () => {
      if (!active()) return;
      connectionState.value = { key: 'common.state.connected' };
      if (!failures) { errorState.value = null; reconnectDelay = 2000; }
    };
    function reconnect(message: LocalizedText = { key: 'chat.stream.reconnecting' }) {
      if (!active()) return;
      close();
      const next = generation;
      controller = new AbortController();
      connectionState.value = message;
      async function check() {
        try {
          const current = await managerApi.session(w, id, controller!.signal);
          if (next !== generation) return;
          session.value = validSession(current, id);
          schedule(next, () => open(last, next, w, id));
        } catch (e) { if (next === generation) failed(e, () => void check(), true); }
      }
      void check();
    }
    stream.onerror = () => reconnect();
    for (const type of eventTypes) stream.addEventListener(type, raw => {
      if (!active()) return;
      const event = raw as MessageEvent<string>;
      let value: SessionEvent;
      try {
        if (!event.lastEventId?.trim()) throw new LocalizedStreamError('chat.stream.error.missingEventCursor');
        value = JSON.parse(event.data);
        validate([value], id);
        if (value.type !== type) throw new LocalizedStreamError('chat.stream.error.invalidEventFormat');
        const latest = events.value.at(-1);
        if (latest && BigInt(value.seq) <= BigInt(latest.seq)) return;
        // EventSource inherits the preceding ID if a frame omitted its own.
        if (event.lastEventId === last) throw new LocalizedStreamError('chat.stream.error.missingEventCursor');
        const merged = mergeEvents(events.value, [value], id);
        last = event.lastEventId;
        events.value = merged;
      } catch (e) {
        protocolError(e instanceof LocalizedStreamError ? e : new LocalizedStreamError('chat.stream.error.invalidEventFormat'));
        return;
      }
      failures = 0; badArgument = false; reconnectDelay = 2000;
      errorState.value = null;
      if (value.type === 'task.progress_updated') return;
      if ((value.type.endsWith('.updated') && value.type !== 'task.card_updated') || value.type === 'session.requires_action') void refresh();
      try { changed?.(value); } catch (e) { setError(e, 'chat.stream.error.refreshFailed'); }
    });
    stream.addEventListener('stream.error', raw => {
      if (!active()) return;
      try {
        const { code, message } = JSON.parse((raw as MessageEvent<string>).data);
        if (['unauthorized','forbidden','access_revoked','not_found','session_not_found'].includes(code)) {
          stop(new Error(message || t('chat.stream.error.interrupted')), true);
          return;
        }
        if (code === 'invalid_cursor' || code === 'invalid_argument') {
          protocolError(new Error(message || t('chat.stream.error.interrupted')), code === 'invalid_argument'); return;
        }
        reconnect(message ? { raw: message } : undefined);
      } catch { protocolError(new LocalizedStreamError('chat.stream.error.invalidEventFormat')); }
    });
  }
  async function load(keepHistory = false, recovering = false) {
    close();
    if (!recovering) { failures = 0; badArgument = false; reconnectDelay = 2000; }
    if (!keepHistory) { clearHistory(); errorState.value = null; connectionState.value = null; }
    const g = generation, w = workspace.value, id = sessionID.value, turn = turnID?.value || '';
    if (!w || !id) return;
    controller = new AbortController();
    const signal = controller.signal;
    loading.value = !keepHistory || !session.value;
    try {
      const page = await managerApi.history(w, id, '', signal, turn);
      if (g !== generation) return;
      validate(page?.items, id);
      const resource = await managerApi.session(w, id, signal);
      if (g !== generation) return;
      const resume = page.resume_cursor;
      if (live?.value !== false && (typeof resume !== 'string' || !resume.trim())) throw new LocalizedStreamError('chat.stream.error.missingHistoryCursor');
      session.value = validSession(resource, id);
      const previous = events.value, cursor = olderCursor.value;
      const overlaps = page.items.some(item => item.seq === previous.at(-1)?.seq);
      events.value = mergeEvents(overlaps ? previous : [], page.items, id);
      if (!overlaps) {
        olderCursor.value = page.next_cursor;
        olderError.value = null;
      }
      errorState.value = null; connectionState.value = null;
      if (live?.value !== false && resume) {
        if (failures >= 3) {
          errorState.value = { key: 'chat.stream.polling' };
          schedule(g, () => void load(true, true), undefined, true);
        } else open(resume, g, w, id);
      }
      if (!overlaps && previous.length && olderCursor.value) void older(previous, cursor);
    } catch (e) {
      if (g === generation) failed(e, () => void load(true, true), true);
    } finally { if (g === generation) loading.value = false; }
  }
  async function older(previous: SessionEvent[] = [], previousCursor: string|null = null) {
    const g = generation, id = sessionID.value;
    if (!olderCursor.value || loadingOlder.value || !controller) return;
    loadingOlder.value = true;
    const seen = new Set<string>();
    try {
      while (olderCursor.value) {
        const cursor = olderCursor.value;
        seen.add(cursor);
        const page = await managerApi.history(workspace.value, id, cursor, controller.signal, turnID?.value || '');
        if (g !== generation) return;
        validate(page?.items, id);
        if (page.next_cursor && seen.has(page.next_cursor)) {
          olderCursor.value = null;
          throw new LocalizedStreamError('chat.stream.error.duplicatePageCursor');
        }
        events.value = mergeEvents(events.value, page.items, id);
        olderCursor.value = page.next_cursor;
        olderError.value = null;
        if (!previous.length) break;
        if (page.items.some(item => item.seq === previous.at(-1)?.seq)) {
          events.value = mergeEvents(previous, events.value, id);
          olderCursor.value = previousCursor; break;
        }
      }
    } catch (e) {
      if (g !== generation) return;
      if (e instanceof D2ApiError && [401,403,404].includes(e.status)) stop(e, true);
      else setError(e, 'chat.stream.error.loadOlderFailed', olderError);
    } finally { if (g === generation) loadingOlder.value = false; }
  }
  watch(turnID ? [workspace, sessionID, turnID] : [workspace, sessionID], () => { void load(); }, { immediate: true });
  if (live) watch(live, () => { void load(true); });
  onScopeDispose(close);
  return { events, rows: computed(() => projectEvents(events.value)), session, loading, loadingOlder, error, connection, olderCursor, older: () => older(), reload: () => load(), refresh };
}
