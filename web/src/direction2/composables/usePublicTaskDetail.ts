import { computed, onScopeDispose, ref, shallowRef } from 'vue';
import { eventTypes, mergeEvents, projectEvents, type SessionEvent } from '../api/manager';
import { D2ApiError } from '../api/client';
import { parseTaskSnapshot, publicTaskApi, type PublicTask, type TaskArtifact } from '../api/public-task';
import { t, type MessageKey } from '../i18n';

type SSEFrame = { id: string; event: string; data: string };

export async function readTaskStream(response: Response, apply: (frame: SSEFrame) => void) {
  if (!response.body || !response.headers.get('Content-Type')?.startsWith('text/event-stream')) throw new Error(t('tasks.publicStream.error.notEstablished'));
  const reader = response.body.pipeThrough(new TextDecoderStream()).getReader();
  let buffer = '', id = '', event = '', data: string[] = [], dataSize = 0;
  try {
    for (;;) {
      const next = await reader.read();
      if (next.done) return;
      buffer += next.value;
      let end: number;
      while ((end = buffer.indexOf('\n')) >= 0) {
        const line = buffer.slice(0, end).replace(/\r$/, '');
        buffer = buffer.slice(end + 1);
        if (!line) {
          if (data.length) apply({ id, event, data: data.join('\n') });
          id = ''; event = ''; data = []; dataSize = 0;
          continue;
        }
        if (line.startsWith(':')) continue;
        const split = line.indexOf(':');
        const field = split < 0 ? line : line.slice(0, split);
        const value = split < 0 ? '' : line.slice(split + 1).replace(/^ /, '');
        if (field === 'id') id = value;
        else if (field === 'event') event = value;
        else if (field === 'data') {
          dataSize += value.length + 1;
          data.push(value);
        }
        if (dataSize > 4_194_304) throw new Error(t('tasks.publicStream.error.eventTooLarge'));
      }
      if (buffer.length > 4_194_304) throw new Error(t('tasks.publicStream.error.eventTooLarge'));
    }
  } finally {
    await reader.cancel().catch(() => {});
    reader.releaseLock();
  }
}

function isLoginRequired(error: unknown) {
  return error instanceof D2ApiError && error.code === 'login_required';
}

function isAccessDenied(error: unknown) {
  return error instanceof D2ApiError && error.code === 'task_detail_access_denied';
}

function isLinkUnavailable(error: unknown) {
  if (!(error instanceof D2ApiError)) return false;
  if (isLoginRequired(error) || isAccessDenied(error)) return false;
  if ([404, 410].includes(error.status)) return true;
  if (error.status === 401) return true;
  return ['invalid_token', 'token_expired', 'token_revoked', 'task_link_invalid', 'task_detail_unavailable', 'task_detail_link_unavailable', 'unauthenticated'].includes(error.code);
}

function streamErrorStatus(code: string) {
  if (code === 'task_detail_link_unavailable') return 404;
  if (code === 'login_required') return 401;
  if (code === 'task_detail_access_denied') return 403;
  return 0;
}

function requestKey() {
  return Array.from(crypto.getRandomValues(new Uint8Array(16)), n => n.toString(16).padStart(2, '0')).join('');
}

export function usePublicTaskDetail(token: string) {
  const task = shallowRef<PublicTask | null>(null), loading = ref(false);
  const errorKey = ref<MessageKey | ''>(''), connectionKey = ref<MessageKey | ''>(''), executionErrorKey = ref<MessageKey | ''>('');
  const error = computed(() => (errorKey.value ? t(errorKey.value) : ''));
  const connection = computed(() => (connectionKey.value ? t(connectionKey.value) : ''));
  const olderFailed = ref(false);
  const executionError = computed(() => {
    if (executionErrorKey.value) return t(executionErrorKey.value);
    return olderFailed.value ? t('tasks.publicStream.message.loadOlderFailed') : '';
  });
  const detailAccess = computed(() => task.value?.detail_access ?? null);
  const events = shallowRef<SessionEvent[]>([]), olderCursor = ref<string | null>(null), loadingOlder = ref(false);
  let executionTimer: ReturnType<typeof setTimeout> | undefined;
  let executionController: AbortController | undefined;
  let executionGeneration = 0;
  let session = '';
  const lifetime = new AbortController();
  let current: AbortController | undefined, timer: ReturnType<typeof setTimeout> | undefined;
  let cursor = '', attemptedCursorRecovery = false, generation = 0, attempts = 0, rechecking = false;
  const mutationKeys = new Map<string, string>();

  function stopExecution() {
    executionGeneration++;
    executionController?.abort();
    executionController = undefined;
    if (executionTimer) clearTimeout(executionTimer);
    executionTimer = undefined;
    events.value = [];
    session = '';
    olderCursor.value = null;
    loadingOlder.value = false;
    olderFailed.value = false;
    executionErrorKey.value = '';
  }

  function startExecution(g: number, parentSignal: AbortSignal) {
    stopExecution();
    if (g !== generation || parentSignal.aborted) return;
    const eg = executionGeneration;
    const controller = executionController = new AbortController();
    parentSignal.addEventListener('abort', () => controller.abort(), { once: true });
    void loadExecution(g, eg, controller.signal);
  }

  function abandon() {
    generation++;
    current?.abort();
    if (timer) clearTimeout(timer);
    timer = undefined;
    stopExecution();
  }

  function deny() {
    abandon();
    task.value = null; loading.value = false; cursor = '';
    connectionKey.value = 'tasks.publicStream.connection.stopped'; errorKey.value = 'tasks.publicStream.message.linkUnavailable';
  }

  function restrictAccess(mode: 'login_required' | 'forbidden') {
    stopExecution();
    if (task.value) {
      const { stop_version: _stopVersion, ...rest } = task.value;
      task.value = {
        ...rest,
        detail_access: mode,
        permission: 'read',
        can_append: false,
        can_stop: false,
        can_continue: false,
        artifacts: [],
      };
    }
    void load();
  }

  function apply(next: PublicTask, eventID = next.cursor) {
    const prevFull = task.value?.detail_access === 'full';
    const nextFull = next.detail_access === 'full';
    if (eventID !== cursor || !task.value) task.value = next;
    cursor = eventID;
    if (prevFull && !nextFull) stopExecution();
    else if (!prevFull && nextFull && current) startExecution(generation, current.signal);
  }

  function onFrame(frame: SSEFrame) {
    if (frame.event === 'task.updated') {
      const snapshot = parseTaskSnapshot(JSON.parse(frame.data));
      if (!frame.id) throw new Error(t('tasks.publicStream.error.missingCursor'));
      apply(snapshot, frame.id);
      attempts = 0; attemptedCursorRecovery = false;
    } else if (frame.event === 'stream.error') {
      const raw = JSON.parse(frame.data);
      const issue = (raw.error || raw) as { status?: number; code?: string; message?: string };
      const code = issue.code || '';
      throw new D2ApiError(issue.status || streamErrorStatus(code), code, issue.message || t('tasks.publicStream.error.streamEnded'));
    }
  }

  async function connect(g: number, signal: AbortSignal) {
    try {
      const response = await publicTaskApi.stream(token, cursor, signal);
      if (g !== generation) return;
      connectionKey.value = 'common.state.connected'; errorKey.value = '';
      await readTaskStream(response, frame => { if (g === generation) onFrame(frame); });
      if (g !== generation) return;
      throw new Error(t('tasks.publicStream.error.interrupted'));
    } catch (err) {
      if (g !== generation) return;
      if (isLinkUnavailable(err)) { deny(); return; }
      if (err instanceof D2ApiError && ['invalid_cursor', 'cursor_expired'].includes(err.code)) {
        if (!attemptedCursorRecovery) { attemptedCursorRecovery = true; await load(false); return; }
        connectionKey.value = 'tasks.publicStream.connection.stopped'; errorKey.value = 'tasks.publicStream.message.cannotResume'; return;
      }
      if (++attempts > 3) {
        connectionKey.value = 'tasks.publicStream.connection.stopped';
        errorKey.value = 'tasks.publicStream.message.cannotReceiveProgress';
        return;
      }
      connectionKey.value = 'tasks.publicStream.connection.reconnecting';
      timer = setTimeout(() => void connect(g, signal), 1000 * attempts);
    }
  }

  function merge(incoming: SessionEvent[]) {
    if (!session && incoming.length) session = incoming[0]!.session_id;
    if (incoming.length && !session) throw new Error(t('tasks.publicStream.error.missingSessionId'));
    events.value = mergeEvents(events.value, incoming, session);
  }

  async function execution(g: number, eg: number, signal: AbortSignal, after: string, retries = 0) {
    try {
      const response = await publicTaskApi.execution(token, after, signal);
      if (g !== generation || eg !== executionGeneration) return;
      executionErrorKey.value = '';
      await readTaskStream(response, frame => {
        if (g !== generation || eg !== executionGeneration) return;
        if (frame.event === 'stream.error') {
          const value = JSON.parse(frame.data).error;
          const code = value?.code || '';
          throw new D2ApiError(streamErrorStatus(code), code, value?.message || t('tasks.publicStream.error.executionInterrupted'));
        }
        if (!eventTypes.includes(frame.event) || !frame.id) throw new Error(t('tasks.publicStream.error.invalidExecutionEvent'));
        const item = JSON.parse(frame.data) as SessionEvent;
        if (item.type !== frame.event) throw new Error(t('tasks.publicStream.error.mismatchedEventType'));
        merge([item]); after = frame.id; retries = 0;
      });
      throw new Error(t('tasks.publicStream.error.executionInterrupted'));
    } catch (err) {
      if (g !== generation || eg !== executionGeneration) return;
      if (isLoginRequired(err)) { restrictAccess('login_required'); return; }
      if (isAccessDenied(err)) { restrictAccess('forbidden'); return; }
      if (isLinkUnavailable(err)) { deny(); return; }
      if (err instanceof D2ApiError && err.code === 'invalid_cursor' && retries < 3) {
        await loadExecution(g, eg, signal, true);
        return;
      }
      if (retries >= 3) { executionErrorKey.value = 'tasks.publicStream.message.executionDisconnected'; return; }
      executionTimer = setTimeout(() => void execution(g, eg, signal, after, retries + 1), 1000 * (retries + 1));
    }
  }

  async function loadExecution(g: number, eg: number, signal: AbortSignal, recover = false) {
    try {
      const page = await publicTaskApi.history(token, '', AbortSignal.any([signal, AbortSignal.timeout(15_000)]));
      if (g !== generation || eg !== executionGeneration) return;
      if (!page.resume_cursor) throw new Error(t('tasks.publicStream.error.historyMissingCursor'));
      if (recover) { events.value = []; session = ''; }
      merge(page.items);
      olderCursor.value = page.next_cursor;
      olderFailed.value = false;
      void execution(g, eg, signal, page.resume_cursor, recover ? 3 : 0);
    } catch (err) {
      if (g !== generation || eg !== executionGeneration) return;
      if (isLoginRequired(err)) restrictAccess('login_required');
      else if (isAccessDenied(err)) restrictAccess('forbidden');
      else if (isLinkUnavailable(err)) deny();
      else executionErrorKey.value = 'tasks.publicStream.message.loadExecutionFailed';
    }
  }

  async function older() {
    const id = olderCursor.value, g = generation, eg = executionGeneration, signal = executionController?.signal;
    if (!id || !signal || loadingOlder.value) return;
    loadingOlder.value = true;
    try {
      const page = await publicTaskApi.history(token, id, AbortSignal.any([signal, AbortSignal.timeout(15_000)]));
      if (g !== generation || eg !== executionGeneration) return;
      if (page.next_cursor === id) throw new Error(t('tasks.publicStream.error.historyDuplicateCursor'));
      merge(page.items);
      olderCursor.value = page.next_cursor;
      olderFailed.value = false;
    } catch (err) {
      if (g !== generation || eg !== executionGeneration) return;
      if (isLoginRequired(err)) restrictAccess('login_required');
      else if (isAccessDenied(err)) restrictAccess('forbidden');
      else if (isLinkUnavailable(err)) deny();
      else olderFailed.value = true;
    } finally { if (g === generation && eg === executionGeneration) loadingOlder.value = false; }
  }

  async function load(reset = true) {
    if (!token || lifetime.signal.aborted) return;
    abandon(); attempts = 0;
    if (reset) attemptedCursorRecovery = false;
    const g = generation, handler = current = new AbortController();
    loading.value = !task.value;
    errorKey.value = ''; executionErrorKey.value = '';
    try {
      const snapshot = await publicTaskApi.snapshot(token, AbortSignal.any([handler.signal, AbortSignal.timeout(15_000)]));
      if (g !== generation) return;
      task.value = snapshot; cursor = snapshot.cursor;
      void connect(g, handler.signal);
      if (snapshot.detail_access === 'full') startExecution(g, handler.signal);
    } catch (err) {
      if (g !== generation) return;
      if (isLinkUnavailable(err)) deny();
      else errorKey.value = 'tasks.publicStream.message.loadFailed';
    } finally { if (g === generation) loading.value = false; }
  }

  async function recheckAccess() {
    if (!token || lifetime.signal.aborted || loading.value || rechecking) return;
    const existing = task.value;
    if (!existing || existing.detail_access === 'full') return;
    rechecking = true;
    try {
      const snapshot = await publicTaskApi.snapshot(token, AbortSignal.any([lifetime.signal, AbortSignal.timeout(10_000)]));
      if (lifetime.signal.aborted) return;
      if (snapshot.detail_access !== existing.detail_access) {
        void load();
      } else if (snapshot.cursor !== cursor) {
        apply(snapshot, snapshot.cursor);
      }
    } catch (err) {
      if (!lifetime.signal.aborted && isLinkUnavailable(err)) deny();
    } finally {
      rechecking = false;
    }
  }

  function onResume() {
    if (typeof document !== 'undefined' && document.hidden) return;
    void recheckAccess();
  }

  async function mutate(op: 'append' | 'continue' | 'stop', payload: Record<string, unknown>) {
    const fingerprint = JSON.stringify([op, payload]);
    const key = mutationKeys.get(fingerprint) || requestKey();
    mutationKeys.set(fingerprint, key);
    try {
      const snapshot = await publicTaskApi.call(token, op, payload, key, AbortSignal.any([lifetime.signal, AbortSignal.timeout(20_000)]));
      mutationKeys.delete(fingerprint);
      // An action response may predate already-applied stream events. Request the current snapshot instead.
      void load();
      return snapshot.input_receipt?.state;
    } catch (err) {
      if (isLoginRequired(err)) { mutationKeys.delete(fingerprint); restrictAccess('login_required'); }
      else if (isAccessDenied(err)) { mutationKeys.delete(fingerprint); restrictAccess('forbidden'); }
      else if (isLinkUnavailable(err)) deny();
      else if (err instanceof D2ApiError && err.status < 500 && ![408, 429].includes(err.status)) { mutationKeys.delete(fingerprint); void load(); }
      throw err;
    }
  }

  async function readArtifact(file: TaskArtifact): Promise<Blob> {
    try {
      const response = await publicTaskApi.artifact(token, file.id, lifetime.signal);
      return await response.blob();
    } catch (err) {
      if (isLoginRequired(err)) restrictAccess('login_required');
      else if (isAccessDenied(err)) restrictAccess('forbidden');
      else if (isLinkUnavailable(err)) deny();
      throw err;
    }
  }

  async function download(file: TaskArtifact) {
    const blob = await readArtifact(file);
    if (lifetime.signal.aborted) return;
    const url = URL.createObjectURL(blob);
    const link = document.createElement('a'); link.href = url; link.download = file.name;
    try { link.click(); } finally { setTimeout(() => URL.revokeObjectURL(url), 0); }
  }

  if (typeof document !== 'undefined') document.addEventListener('visibilitychange', onResume);
  if (typeof window !== 'undefined') window.addEventListener('focus', onResume);
  onScopeDispose(() => {
    if (typeof document !== 'undefined') document.removeEventListener('visibilitychange', onResume);
    if (typeof window !== 'undefined') window.removeEventListener('focus', onResume);
    abandon(); lifetime.abort(); mutationKeys.clear();
  });
  if (token) void load();
  return { task, detailAccess, loading, error, connection, load, mutate, readArtifact, download, rows: computed(() => projectEvents(events.value)), older, olderCursor, loadingOlder, executionError };
}

export type PublicTaskDetailFlow = ReturnType<typeof usePublicTaskDetail>;
