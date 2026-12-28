<script setup lang="ts">
import { computed, nextTick, onMounted, onUnmounted, ref, watch } from 'vue';
import { NAlert, NButton, NInput, NModal, NSkeleton } from 'naive-ui';
import WorkspaceMcpChats from '../components/WorkspaceMcpChats.vue';
import TraceEntryActions from '../components/TraceEntryActions.vue';
import ProjectFileTree from '../components/ProjectFileTree.vue';
import ProjectDraftFiles from '../components/ProjectDraftFiles.vue';
import {useProjectDraft} from '../composables/useProjectDraft';
import D2EmployeeAvatar from '../components/D2EmployeeAvatar.vue';
import ConversationControlIcon from '../components/ConversationControlIcon.vue';
import { assistantApi, type AssistantCard, type AssistantEntry } from '../api/assistant';
import ManagerSessionPanel from '../components/ManagerSessionPanel.vue';
import SessionTaskInspector from '../components/SessionTaskInspector.vue';
import { provideSubSessionActivity } from '../composables/useSubSessionActivity';
import { useWorkbenchFullscreen } from '../composables/useWorkbenchFullscreen';
import TaskDetailPanel from '../components/TaskDetailPanel.vue';
import { activeWorkspaceId, D2ApiError } from '../api/client';
import { agentsApi, type Agent } from '../api/agents';
import { channelLabels, type ChannelProvider } from '../api/channels';
import { managerApi, type Conversation, type ManagerSession } from '../api/manager';
import { taskApi, type TaskRecord } from '../api/tasks';
import { useI18n, type MessageKey } from '../i18n';
import { taskCardState, sessionStatus, workItemProgress, type TaskNavigationTarget } from '../utils/session-presentation';
const { t } = useI18n();
const workbenchFullscreen = useWorkbenchFullscreen();
type ErrorState = { key: MessageKey } | { raw: string } | null;
class LocalizedViewError extends Error {
  readonly key: MessageKey;
  constructor(key: MessageKey) {
    super(t(key));
    this.key = key;
  }
}
function toErrorState(e: unknown, fallback: MessageKey): ErrorState {
  if (e instanceof LocalizedViewError) return { key: e.key };
  return e instanceof Error ? { raw: e.message } : { key: fallback };
}
const props = defineProps<{ accountId?: string | undefined; canConfigureModels?: boolean; canTrace?: boolean; selectedEmployeeId?: string | undefined; selectedConversationId?: string | undefined; assistantEntry?: AssistantEntry | undefined; assistantOpenRequest?: number | undefined;
 assistantDemo?: {card: AssistantCard; workspace: string; agent: string; key: string} | undefined }>();
const emit = defineEmits<{configureModels: []; demoConsumed: [key: string]; selectConversation: [conversation: Conversation]; selectEmployee: [id: string, direct?: boolean]; navigate: [view: string, param?: string, targetId?: string, extraType?: string]}>();
const modelRequired = ref(false);
function requireModel() { modelRequired.value = true; errorState.value = null; }
function showSendError(e: unknown, fallback: MessageKey) {
  if (e instanceof D2ApiError && e.code === 'assistant_model_required') requireModel();
  else errorState.value = toErrorState(e, fallback);
}
const demoCards = computed(() => props.assistantEntry?.agent_id === selected.value && !props.selectedConversationId ? props.assistantEntry?.cards || [] : []);
const agents = ref<Agent[]>([]), startedIds = ref<string[]>([]), selected = ref(''), search = ref(''), listErrorState = ref<ErrorState>(null), loading = ref(false);
const listError = computed(() => !listErrorState.value ? '' : 'key' in listErrorState.value ? t(listErrorState.value.key) : listErrorState.value.raw);
const newChatOpen = ref(false), modalSearch = ref('');
const conversation = ref<Conversation | null>(null), chatID = ref(''), taskID = ref(''), tasks = ref<TaskRecord[]>([]), taskCursor = ref<string | null>(null);
const errorState = ref<ErrorState>(null), tasksErrorState = ref<ErrorState>(null), firstText = ref(''), sending = ref(false), opening = ref(false);
// A draft staged from the homepage prefills the composer once, whether or not the chat already started.
const sessionDraft = ref('');
const error = computed(() => !errorState.value ? '' : 'key' in errorState.value ? t(errorState.value.key) : errorState.value.raw);
const tasksError = computed(() => !tasksErrorState.value ? '' : 'key' in tasksErrorState.value ? t(tasksErrorState.value.key) : tasksErrorState.value.raw);
const showFiles=ref(false),treeMounted=ref(false),tree=ref<InstanceType<typeof ProjectFileTree>>(),dragDepth=ref(0),chatSending=ref(false);
const filesAvailable=computed(()=>!!conversation.value&&(!!conversation.value.web_user_id||!props.selectedConversationId));
const draft=useProjectDraft(()=>({workspace:activeWorkspaceId.value,conversation:conversation.value?.id||''}),()=>{void tree.value?.refresh();},true);
const locked=computed(()=>sending.value||chatSending.value||conversation.value?.lifecycle!=='active'||!employee.value?.enabled);
const showTasks = ref(false), mobileChat = ref(false), taskFullscreen = ref(false);
const detailTaskID = ref(''), detailTurnID = ref('');
const chatPanel = ref<InstanceType<typeof ManagerSessionPanel>>();
const inspector = ref<InstanceType<typeof SessionTaskInspector>>();
const inspectDetails = ref(false);
let autoSelect = true;
let followNewCards = true;
const rightTab = ref<'files' | 'tasks'>('files');
const rightDrawerOpen = computed(() => showFiles.value || showTasks.value);
function closeRightDrawer() {
  followNewCards = false;
  autoSelect = false;
  showFiles.value = false;
  showTasks.value = false;
  taskFullscreen.value = false;
}
function switchRightTab(tab: 'files' | 'tasks') {
  followNewCards = false;
  if (tab === 'files' && filesAvailable.value) {
    rightTab.value = 'files';
    treeMounted.value = true;
    showFiles.value = true;
    showTasks.value = false;
  } else {
    rightTab.value = 'tasks';
    showTasks.value = true;
    showFiles.value = false;
  }
}
function toggleRightDrawer() {
  if (rightDrawerOpen.value) {
    closeRightDrawer();
    return;
  }
  switchRightTab(rightTab.value === 'files' && filesAvailable.value ? 'files' : 'tasks');
}
function dragFiles(e:DragEvent){return !!e.dataTransfer?.types.includes('Files')&&filesAvailable.value&&!locked.value;}
function dragEnter(e:DragEvent){if(dragFiles(e)){e.preventDefault();dragDepth.value++;}}
function dropFiles(e:DragEvent){dragDepth.value=0;if(!dragFiles(e))return;e.preventDefault();void draft.enqueue(Array.from(e.dataTransfer!.files));}
let lastTaskRefresh = 0, loadedTaskPages = 1;
let taskRefreshTimer: ReturnType<typeof setTimeout> | undefined;
let refreshAfterRequest = false;
let cardTargets: TaskNavigationTarget[] = [];
const olderCards = ref<TaskRecord[]>([]);
const cardTasks = computed(()=>[...tasks.value,...olderCards.value]);
provideSubSessionActivity(cardTasks);

const inspected = computed(() => cardTasks.value.find(task => task.task_id===detailTaskID.value && task.card));
function rememberTask(id: string) {
  if (conversation.value) window.sessionStorage.setItem('kiko:current-task:'+conversation.value.id,id);
}
function reviseSelected(file?: string) {
  if (!inspected.value) return;
  if (window.innerWidth <= 1200) closeRightDrawer();
  chatPanel.value?.revise(inspected.value, file);
}
async function loadOlderCard(w: string, conversationID: string, target: TaskNavigationTarget, signal: AbortSignal): Promise<TaskRecord | undefined> {
  try {
    let id = target.id;
    if (target.kind === 'session') {
      const known = olderCards.value.find(task => task.session_id === id);
      if (known) {
        id = known.task_id;
      } else {
        const session = await managerApi.session(w, id, signal);
        if (session.id !== target.id || session.conversation_id !== conversationID || session.mode !== 'task' || !session.task_id) return;
        id = session.task_id;
      }
    }
    const record = await taskApi.detail(w, id, signal);
    if (record.task_id === id && record.conversation_id === conversationID &&
        (target.kind !== 'session' || record.session_id === target.id)) return record;
  } catch (e) {
    if (!(e instanceof D2ApiError && [403, 404].includes(e.status))) throw e;
  }
}
let taskOpenGeneration = 0;
let generation = 0, controller = new AbortController(), listController = new AbortController(), timer: ReturnType<typeof setInterval> | null = null, taskBusy = false;
let firstRequest: { paths:string[]; ids:string[]; text: string; key: string; inputKey: string } | null = null;
const employee = computed(() => agents.value.find(a => a.id === selected.value));
const sidebarAgents = computed(() => {
  const byId = new Map(agents.value.map(a => [a.id, a]));
  return startedIds.value.flatMap(id => { const agent = byId.get(id); return agent ? [agent] : []; });
});
const filtered = computed(() => sidebarAgents.value.filter(a => `${a.name} ${a.role}`.toLowerCase().includes(search.value.toLowerCase())));
const modalAgents = computed(() => {
  const q = modalSearch.value.trim().toLowerCase();
  const started = new Set(startedIds.value);
  const matching = agents.value.filter(a => !q || `${a.name} ${a.role}`.toLowerCase().includes(q));
  return [
    ...matching.filter(a => !started.has(a.id)),
    ...matching.filter(a => started.has(a.id)),
  ];
});
const unstartedCount = computed(() => agents.value.filter(a => !startedIds.value.includes(a.id)).length);
const runningTasksCount = computed(() => tasks.value.filter(t => ['running', 'queued', 'stopping'].includes(t.execution.state)).length);
const assistantChat = computed(() => !props.selectedConversationId && (
  employee.value?.is_assistant === true || !!employee.value && props.assistantEntry?.agent_id === employee.value.id
));
const superAgentConnectedChannels = computed(() => {
  const list = props.assistantEntry?.connected_channels ?? [];
  return list
    .filter(item => item.enabled || item.connected)
    .map(item => ({
      provider: item.provider,
      label: (['feishu', 'dingtalk', 'wecom'] as readonly string[]).includes(item.provider)
        ? channelLabels[item.provider as ChannelProvider]
        : item.provider,
      connected: item.connected,
    }));
});
const assistantBusy = computed(() => sending.value || chatSending.value || tasks.value.some(t => ['running', 'stopping'].includes(t.execution.state)));
function storageKey(w: string) { return `kiko:started-chats:v2:${props.accountId}:${w}`; }
function readStoredStarted(w: string): string[] {
  try {
    if (typeof localStorage === 'undefined' || !props.accountId || !w) return [];
    const raw = localStorage.getItem(storageKey(w));
    const parsed = raw ? JSON.parse(raw) : [];
    return Array.isArray(parsed) ? parsed.filter((id): id is string => typeof id === 'string') : [];
  } catch { return []; }
}
function persistStarted(w: string, ids: string[]) {
  try {
    if (typeof localStorage !== 'undefined' && props.accountId && w) localStorage.setItem(storageKey(w), JSON.stringify(ids));
  } catch { /* ignore storage quota/privacy failures */ }
}
function markStarted(agentId: string) {
  if (!agentId || startedIds.value.includes(agentId)) return;
  const next = [agentId, ...startedIds.value];
  startedIds.value = next;
  persistStarted(activeWorkspaceId.value, next);
}
function selectDirectEmployee(agentId: string) {
  emit('selectEmployee', agentId, true);
  selected.value = agentId;
  mobileChat.value = true;
}
function startAgentChat(agentId: string) {
  markStarted(agentId);
  selectDirectEmployee(agentId);
  newChatOpen.value = false;
  modalSearch.value = '';
}
async function loadAgents() {
  listController.abort(); listController = new AbortController(); const signal = listController.signal, w = activeWorkspaceId.value;
  loading.value = true; listErrorState.value = null; agents.value = []; startedIds.value = [];
  try {
    const convPromise = managerApi.conversations(w, '', signal).catch(() => null);
    const all: Agent[] = []; const seen = new Set<string>();
    for (let page = 1; ; page++) {
      const result = await agentsApi.list(w, page, signal); if (signal.aborted || w !== activeWorkspaceId.value) return;
      if (result.page !== page || result.items.some(a => seen.has(a.id))) throw new LocalizedViewError('chat.platform.error.agentPageDuplicate');
      result.items.forEach(a => seen.add(a.id)); all.push(...result.items);
      if (!result.items.length || all.length >= result.total) break;
    }
    const convPage = await convPromise;
    if (signal.aborted || w !== activeWorkspaceId.value) return;
    const validIds = new Set(all.map(a => a.id));
    const fromBackend = Array.isArray(convPage?.items)
      ? convPage.items.filter(c => c.chat_session_id && validIds.has(c.agent_id)).map(c => c.agent_id)
      : [];
    const merged = [...new Set([
      ...fromBackend,
      ...readStoredStarted(w).filter(id => validIds.has(id)),
    ])];
    startedIds.value = merged;
    persistStarted(w, merged);
    agents.value = all;
    const requested = props.selectedEmployeeId && validIds.has(props.selectedEmployeeId) ? props.selectedEmployeeId : '';
    selected.value = requested || merged[0] || all[0]?.id || '';
    if (requested) mobileChat.value = true;
  } catch (e) { if (!signal.aborted) listErrorState.value = toErrorState(e, 'chat.platform.error.loadAgentsFailed'); }
  finally { if (!signal.aborted) loading.value = false; }
}
async function refreshTasks(more = false) {
  if (!conversation.value || document.hidden) return;
  if (taskBusy) { refreshAfterRequest = true; return; }
  const delay = 1000 - (Date.now() - lastTaskRefresh);
  if (!more && delay > 0) {
    taskRefreshTimer ??= setTimeout(() => { taskRefreshTimer = undefined; void refreshTasks(); }, delay);
    return;
  }
  clearTimeout(taskRefreshTimer);
  taskRefreshTimer = undefined;
  lastTaskRefresh = Date.now();
  const g = generation, w = activeWorkspaceId.value, c = conversation.value.id, signal = controller.signal;
  taskBusy = true;
  try {
    const items: TaskRecord[] = [];
    const cursors = new Set<string>();
    const requestedPages = loadedTaskPages + (more ? 1 : 0);
    let cursor: string | null = null;
    let pages = 0;
    do {
      const page = await taskApi.list(w, { conversation_id: c }, cursor || '', signal);
      if (g !== generation) return;
      items.push(...page.items);
      pages++;
      cursor = page.next_cursor;
      if (cursor && cursors.has(cursor)) throw new LocalizedViewError('chat.platform.error.taskCursorDuplicate');
      if (cursor) cursors.add(cursor);
    } while (cursor && pages < requestedPages);

    const missing = new Map<string, TaskNavigationTarget>();
    if (cursor) {
      const known = new Set(items.flatMap(task => ['task:' + task.task_id, 'session:' + task.session_id]));
      const selectedID=detailTaskID.value || window.sessionStorage.getItem('kiko:current-task:'+c);
      const targets=selectedID ? [...cardTargets,{kind:'task' as const,id:selectedID}] : cardTargets;
      for (const target of targets) {
        const key = target.kind + ':' + target.id;
        if (!known.has(key)) missing.set(key, target);
      }
    }
    const other = await Promise.all([...missing.values()].map(target => loadOlderCard(w, c, target, signal)));
    if (g !== generation) return;
    olderCards.value = other.filter((item): item is TaskRecord => !!item);
    const previous = new Map(tasks.value.map(t=>[t.task_id,t]));
    tasks.value = [...new Map(items.map(task => {
      const prior=previous.get(task.task_id);
      return [task.task_id,prior?.card && task.card && BigInt(prior.card.version)>BigInt(task.card.version) ? prior : task] as const;
    })).values()];
    if(autoSelect && cardTasks.value.some(t=>t.card)){
      autoSelect=false;
      const saved=window.sessionStorage.getItem('kiko:current-task:'+c);
      const current=cardTasks.value.find(t=>t.task_id===saved && t.card) || cardTasks.value.find(t=>t.card)!;
      detailTaskID.value=current.task_id; taskID.value=current.task_id;
      if (!showFiles.value) {
        rightTab.value = 'tasks';
        if (window.innerWidth > 1200) showTasks.value = true;
      }
    }
    taskCursor.value = cursor;
    loadedTaskPages = pages;
    tasksErrorState.value = null;
  } catch (e) {
    if (g !== generation) return;
    if (e instanceof D2ApiError && [401, 403, 404].includes(e.status)) {
      tasks.value = [];
      olderCards.value = [];
    }
    tasksErrorState.value = toErrorState(e, 'chat.platform.error.loadTasksFailed');
  } finally {
    if (g === generation) {
      taskBusy = false;
      if (refreshAfterRequest) { refreshAfterRequest = false; void refreshTasks(); }
    }
  }
}
async function open() {
  modelRequired.value=false;draft.reset();showFiles.value=false;treeMounted.value=false;rightTab.value=showTasks.value?'tasks':'files';dragDepth.value=0;chatSending.value=false;
  const g = ++generation; controller.abort(); controller = new AbortController();
  clearTimeout(taskRefreshTimer); taskRefreshTimer = undefined; refreshAfterRequest = false;
  autoSelect=true; followNewCards=true; inspectDetails.value=false; detailTaskID.value=''; conversation.value = null; chatID.value = ''; taskID.value = ''; taskFullscreen.value = false; tasks.value = []; taskCursor.value = null; taskBusy = false; lastTaskRefresh = 0; loadedTaskPages = 1; cardTargets=[]; olderCards.value=[];
  opening.value = false; firstText.value = ''; sessionDraft.value = ''; firstRequest = null; errorState.value = null; tasksErrorState.value = null; sending.value = false;
  if (!selected.value || !activeWorkspaceId.value) return;
  opening.value = true;
  const trialKey='kiko:template-trial:'+activeWorkspaceId.value+':'+selected.value;
  firstText.value=typeof sessionStorage==='undefined'?'':sessionStorage.getItem(trialKey)||'';
  try { const c = props.selectedConversationId && selected.value === props.selectedEmployeeId ? await managerApi.conversation(activeWorkspaceId.value, props.selectedConversationId, controller.signal) : await managerApi.direct(activeWorkspaceId.value, selected.value, controller.signal); if (g !== generation) return; if (c.agent_id !== selected.value) throw new LocalizedViewError('chat.platform.error.conversationAgentMismatch'); conversation.value = c; chatID.value = c.chat_session_id || ''; if (c.chat_session_id) { markStarted(c.agent_id); sessionDraft.value = firstText.value; firstText.value = ''; } if(typeof sessionStorage!=='undefined')sessionStorage.removeItem(trialKey); void refreshTasks(); }
  catch (e) { if (g === generation) errorState.value = toErrorState(e, 'chat.platform.error.loadConversationFailed'); }
  finally { if (g === generation) opening.value = false; }
}
function onFirstEnter(event: KeyboardEvent) { if (event.isComposing || event.keyCode === 229) return; event.preventDefault(); void firstSend(); }
async function firstSend() {
  if (!conversation.value || conversation.value.lifecycle !== 'active' || sending.value || draft.unreserved.value || (!firstText.value.trim()&&!draft.paths.value.length&&!draft.attachmentIds.value.length)) return;
  const g = generation, w = activeWorkspaceId.value, cid = conversation.value.id, signal = controller.signal;
  if (!firstRequest || firstRequest.text !== firstText.value || JSON.stringify(firstRequest.paths)!==JSON.stringify(draft.paths.value) || JSON.stringify(firstRequest.ids)!==JSON.stringify(draft.attachmentIds.value)) firstRequest = { paths:[...draft.paths.value], ids:[...draft.attachmentIds.value], text: firstText.value, key: crypto.randomUUID(), inputKey: crypto.randomUUID() };
  const request = firstRequest; sending.value = true; errorState.value = null;
  try {
    let session: ManagerSession;
    try { session = await managerApi.createChat(w, cid, request.text, request.key, signal, request.paths, request.ids); }
    catch (e) {
      if (g !== generation) return;
      if (!(e instanceof D2ApiError) || e.code !== 'chat_session_exists') throw e;
      const c = await managerApi.conversation(w, cid, signal); if (g !== generation) return; if (!c.chat_session_id) throw new LocalizedViewError('chat.platform.error.chatNotReadable');
      await managerApi.input(w, c.chat_session_id, request.text, request.inputKey, signal,'steer',request.paths,request.ids);
      if (g !== generation) return;
      session = await managerApi.session(w, c.chat_session_id, signal);
    }
    if (g !== generation) return; modelRequired.value = false; chatID.value = session.id; markStarted(selected.value); firstText.value = ''; draft.clearSent(); firstRequest = null;
  } catch (e) { if (g === generation) showSendError(e, 'chat.platform.error.sendUnknown'); }
  finally { if (g === generation) sending.value = false; }
}
async function sendDemo(card: AssistantCard, key: string) {
  if (!demoCards.value.some(item => item.key === card.key && item.input === card.input) || !conversation.value || locked.value) return;
  const g = generation, w = activeWorkspaceId.value, cid = conversation.value.id, signal = controller.signal;
  sending.value = true;
  errorState.value = null;
  try {
    const live = await assistantApi.entry(w, signal);
    if (g !== generation) return;
    if (live.agent_id !== selected.value || !live.cards.some(item => item.key === card.key && item.input === card.input)) {
      throw new LocalizedViewError('chat.platform.error.demoChanged');
    }
    if (chatID.value) {
      await managerApi.input(w, chatID.value, card.input, key, signal, 'queue');
      if (g === generation) modelRequired.value = false;
      return;
    }
    let session: ManagerSession;
    try { session = await managerApi.createChat(w, cid, card.input, key, signal); }
    catch (e) {
      if (g !== generation) return;
      if (!(e instanceof D2ApiError) || e.code !== 'chat_session_exists') throw e;
      const c = await managerApi.conversation(w, cid, signal);
      if (!c.chat_session_id || g !== generation) return;
      await managerApi.input(w, c.chat_session_id, card.input, key, signal, 'queue');
      session = await managerApi.session(w, c.chat_session_id, signal);
    }
    if (g === generation) { modelRequired.value = false; chatID.value = session.id; markStarted(selected.value); }
  } catch (e) {
    if (g === generation) showSendError(e, 'chat.platform.error.demoSendUnconfirmed');
  } finally {
    if (g === generation) sending.value = false;
  }
}
watch([() => props.assistantDemo, conversation, selected, demoCards, locked], ([req, conv]) => {
  if (!req || !conv || locked.value || conv.agent_id !== req.agent || selected.value !== req.agent || activeWorkspaceId.value !== req.workspace || !demoCards.value.length) return;
  emit('demoConsumed', req.key);
  void sendDemo(req.card, req.key);
});

function visibility() { if (!document.hidden) void refreshTasks(); }
function cardCreated(id: string) {
  if (followNewCards && window.innerWidth > 1200) void openTask({kind:'task', id}, '', true);
}
async function openActivity(id: string) {
  await openTask({kind:'task', id});
  await nextTick();
  if (detailTaskID.value === id) inspector.value?.openLive();
}
async function openTask(target: TaskNavigationTarget, turn = '', automatic = false) {
  if (!automatic) followNewCards = false;
  const g = generation, w = activeWorkspaceId.value, attempt = ++taskOpenGeneration;
  if (!conversation.value) return;
  try {
    const known = cardTasks.value.find(task => (target.kind === 'task' ? task.task_id : task.session_id) === target.id);
    const task = known || await loadOlderCard(w, conversation.value.id, target, controller.signal);
    if (!task || g !== generation || attempt !== taskOpenGeneration || task.conversation_id !== conversation.value?.id) return;
    if (!cardTasks.value.some(item => item.task_id === task.task_id)) olderCards.value.push(task);
    if (detailTaskID.value !== task.task_id) taskFullscreen.value = false;
    autoSelect=false; inspectDetails.value=false; rememberTask(task.task_id); taskID.value = task.task_id; detailTaskID.value = task.task_id; detailTurnID.value = turn; rightTab.value = 'tasks'; showTasks.value = true; showFiles.value = false;
  } catch (e) { if (g === generation && attempt === taskOpenGeneration) tasksErrorState.value = toErrorState(e, 'chat.platform.error.taskDetailUnavailable'); }
}
function closeTaskDetails() {
  taskFullscreen.value = false;
  if (inspected.value) inspectDetails.value = false;
  else taskID.value = '';
}
watch(selected, id => { if (id) emit('selectEmployee', id); });
watch([selected, () => props.selectedConversationId], () => { void open(); }, { flush: 'post' });
watch(showTasks, visible => { if (!visible) { taskOpenGeneration++; taskFullscreen.value = false; } });
watch(taskID, id => { if (!id) { taskOpenGeneration++; taskFullscreen.value = false; } });
watch(() => props.selectedEmployeeId, id => { if (id && agents.value.some(a => a.id === id)) { selected.value = id; mobileChat.value = true; } });
watch(() => props.assistantOpenRequest, () => {
  if (assistantChat.value) mobileChat.value = true;
}, { flush: 'post' });
watch([activeWorkspaceId, () => props.accountId], () => { selected.value = ''; newChatOpen.value = false; modalSearch.value = ''; void loadAgents(); });
onMounted(() => { void loadAgents(); timer = setInterval(() => { void refreshTasks(); }, 5000); document.addEventListener('visibilitychange', visibility); });
onUnmounted(() => { generation++; controller.abort(); listController.abort(); if (timer) clearInterval(timer); clearTimeout(taskRefreshTimer); document.removeEventListener('visibilitychange', visibility); });
</script>
<template>
  <div class="conversation-workspace" :class="{ 'mobile-chat': mobileChat }">
    <aside class="employee-list">
      <div class="sidebar-top">
        <div
          v-if="agents.length || workbenchFullscreen?.isFullscreen.value"
          class="sidebar-action-row"
          :class="{ 'is-exit-only': !agents.length }"
        >
          <button
            v-if="agents.length"
            type="button"
            class="gb-new-chat-btn"
            @click="newChatOpen = true"
          >
            <svg width="14" height="14" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2" stroke-linecap="round" stroke-linejoin="round" aria-hidden="true">
              <path d="M12 5v14M5 12h14" />
            </svg>
            <span>{{ t('chat.platform.sidebar.newChat') }}</span>
          </button>
          <button
            v-if="workbenchFullscreen?.isFullscreen.value"
            type="button"
            class="drawer-icon-btn sidebar-fullscreen-exit-btn"
            :aria-label="t('shell.workbench.exit')"
            :title="t('shell.workbench.exitHint')"
            @click="workbenchFullscreen.setFullscreen(false)"
          >
            <svg width="15" height="15" viewBox="0 0 20 20" fill="none" stroke="currentColor" stroke-width="1.65" stroke-linecap="round" stroke-linejoin="round" aria-hidden="true">
              <path d="M7.5 3.5v2.3a1.7 1.7 0 0 1-1.7 1.7H3.5" />
              <path d="M16.5 7.5h-2.3a1.7 1.7 0 0 1-1.7-1.7V3.5" />
              <path d="M12.5 16.5v-2.3a1.7 1.7 0 0 1 1.7-1.7h2.3" />
              <path d="M3.5 12.5h2.3a1.7 1.7 0 0 1 1.7 1.7v2.3" />
            </svg>
          </button>
        </div>
        <NInput v-model:value="search" size="small" clearable class="gb-sidebar-search" :placeholder="t('chat.platform.sidebar.searchPlaceholder')">
          <template #prefix>
            <svg width="13.5" height="13.5" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2" stroke-linecap="round" stroke-linejoin="round" class="sidebar-search-icon" aria-hidden="true">
              <circle cx="11" cy="11" r="8" /><path d="m21 21-4.3-4.3" />
            </svg>
          </template>
        </NInput>
      </div>
      <p v-if="listError" class="error gb-sidebar-error">{{ listError }} <NButton size="tiny" round @click="loadAgents">{{ t('common.action.retry') }}</NButton></p>
      <div v-if="loading" class="gb-sidebar-skeleton"><NSkeleton text :repeat="4" /></div>
      <div class="sidebar-items">
        <WorkspaceMcpChats :workspace="activeWorkspaceId" :selected="selectedConversationId" @select="c => emit('selectConversation',c)" />
        <button v-for="agent in filtered" :key="agent.id" class="employee" :class="{ selected: selected === agent.id }" :title="agent.name" @click="selectDirectEmployee(agent.id)">
          <span class="gb-emp-avatar-wrap">
            <D2EmployeeAvatar :name="agent.name" :preset="agent.avatar" :identity-key="agent.id" :assistant="agent.is_assistant" size="sm" />
            <span v-if="selected === agent.id && runningTasksCount > 0" class="gb-avatar-corner-dot" aria-hidden="true" />
          </span>
          <span class="emp-meta">
            <strong>{{ agent.name }}</strong>
            <small v-if="selected === agent.id && runningTasksCount > 0" class="emp-running-tag">{{ t('chat.platform.sidebar.runningTasks', { count: runningTasksCount }) }}</small>
          </span>
        </button>
        <div v-if="!loading && !filtered.length" class="sidebar-empty">
          <p class="muted">{{ t('chat.platform.sidebar.empty') }}</p>
          <button v-if="unstartedCount > 0" type="button" class="sidebar-empty-btn" @click="newChatOpen = true">{{ t('chat.platform.sidebar.startFromList') }}</button>
        </div>
      </div>
    </aside>

    <main class="chat-area">
      <div class="panels">
        <div class="chat-column" @dragenter="dragEnter" @dragover="dragFiles($event)&&$event.preventDefault()" @dragleave="dragDepth=Math.max(0,dragDepth-1)" @drop="dropFiles">
          <header v-if="!chatID" class="unified-fallback-header">
            <div class="fallback-leading">
              <NButton class="back" size="small" round secondary @click="mobileChat = false">{{ t('chat.platform.header.backToList') }}</NButton>
            </div>
            <div class="fallback-center-pill" :class="{ 'has-avatar': !!employee }" :title="employee?.name || t('chat.platform.header.selectEmployee')">
              <D2EmployeeAvatar v-if="employee" :name="employee.name" :preset="employee.avatar" :identity-key="employee.id" :assistant="employee.is_assistant || assistantChat" :assistant-busy="assistantChat ? assistantBusy : undefined" size="xs" />
              <strong class="fallback-title">{{ employee?.name || t('chat.platform.header.selectEmployee') }}</strong>
            </div>
            <div class="fallback-actions">
              <button
                v-if="conversation"
                type="button"
                class="drawer-toggle-btn"
                :class="{ active: rightDrawerOpen }"
                :aria-label="t('chat.platform.drawer.toggleLabel')"
                :aria-expanded="rightDrawerOpen"
                @click="toggleRightDrawer"
              >
                <svg width="14" height="14" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2" stroke-linecap="round" stroke-linejoin="round" aria-hidden="true"><rect width="18" height="18" x="3" y="3" rx="2"/><path d="M15 3v18"/></svg>
                <span>{{ t('chat.platform.drawer.toggleLabel') }}</span>
                <span v-if="tasks.length" class="drawer-toggle-count">{{ t('chat.platform.drawer.taskCount', { count: `${tasks.length}${taskCursor ? '+' : ''}` }) }}</span>
              </button>
              <button
                v-if="workbenchFullscreen?.isFullscreen.value"
                type="button"
                class="drawer-toggle-btn workbench-fullscreen-btn"
                :class="{ 'compact-with-drawer': rightDrawerOpen }"
                :aria-label="t('shell.workbench.exit')"
                :title="t('shell.workbench.exitHint')"
                :aria-pressed="true"
                data-testid="chat-workbench-fullscreen-toggle"
                @click="workbenchFullscreen.setFullscreen(false)"
              >
                <svg width="15" height="15" viewBox="0 0 20 20" fill="none" stroke="currentColor" stroke-width="1.65" stroke-linecap="round" stroke-linejoin="round" aria-hidden="true">
                  <path d="M7.5 3.5v2.3a1.7 1.7 0 0 1-1.7 1.7H3.5" />
                  <path d="M16.5 7.5h-2.3a1.7 1.7 0 0 1-1.7-1.7V3.5" />
                  <path d="M12.5 16.5v-2.3a1.7 1.7 0 0 1 1.7-1.7h2.3" />
                  <path d="M3.5 12.5h2.3a1.7 1.7 0 0 1 1.7 1.7v2.3" />
                </svg>
                <span class="workbench-fullscreen-label">{{ t('shell.workbench.exitShort') }}</span>
              </button>
            </div>
          </header>
          <p v-if="conversation && conversation.lifecycle !== 'active'" class="muted archived-banner" role="status">{{ t('chat.platform.archivedBanner') }}</p>
          <div
            v-if="assistantChat && (superAgentConnectedChannels.length > 0 || props.assistantEntry?.project_count !== undefined)"
            class="super-agent-context-strip"
            data-testid="super-agent-context-strip"
          >
            <span class="sa-strip-badge">{{ t('chat.superAgent.badge') }}</span>
            <div class="sa-strip-pills">
              <button type="button" class="sa-strip-pill" @click="emit('navigate', 'channels')">
                <span>{{ t('chat.superAgent.connectedChannels') }}</span>
                <strong>{{ t('chat.superAgent.channelWeb') }}</strong>
                <strong v-for="ch in superAgentConnectedChannels" :key="ch.provider">{{ ch.label }}</strong>
              </button>
              <button
                v-if="props.assistantEntry?.project_count !== undefined"
                type="button"
                class="sa-strip-pill"
                @click="emit('navigate', 'projects')"
              >
                <span>{{ t('chat.superAgent.projectsCount', { count: props.assistantEntry.project_count }) }}</span>
              </button>
            </div>
          </div>
          <NAlert v-if="modelRequired" class="assistant-model-required" type="warning" :title="t('chat.platform.modelRequired.title')">
            <p>{{ t('chat.platform.modelRequired.body') }}</p>
            <NButton v-if="canConfigureModels" text type="primary" @click="emit('configureModels')">{{ t('chat.platform.modelRequired.action') }}</NButton>
            <span v-else>{{ t('chat.platform.modelRequired.contactAdmin') }}</span>
          </NAlert>
          <p v-if="error" class="error gb-chat-error" role="alert">{{ error }} <NButton v-if="!conversation" size="tiny" round @click="open">{{ t('chat.session.reload') }}</NButton></p>
          <div v-if="opening" class="gb-opening-skeleton"><NSkeleton text :repeat="4" /></div>
          <template v-else-if="conversation">
            <ManagerSessionPanel
              v-if="chatID" ref="chatPanel" docked-tasks
              :key="chatID"
              :workspace="activeWorkspaceId"
              :session-id="chatID"
              :composer-draft="sessionDraft"
              :read-only="conversation.lifecycle !== 'active'"
              :title="employee?.name || t('chat.platform.header.defaultChatTitle')"
              :subtitle="employee?.role || t('chat.platform.header.defaultSubtitle')"
              :agent-avatar="employee?.avatar"
              :agent-id="employee?.id"
              :assistant-avatar="employee?.is_assistant || assistantChat"
              :assistant-avatar-busy="assistantChat ? assistantBusy : undefined"
              :tasks="cardTasks"
              @task-targets="cardTargets = $event"
              @card-created="cardCreated"
              @open-activity="openActivity"
              :attachment-paths="draft.paths.value"
              :attachment-ids="draft.attachmentIds.value"
              :attachment-pending="draft.unreserved.value"
              :attachment-lookup="filesAvailable"
              :uploaded-attachments="draft.uploadedAttachments.value"
              @sending="chatSending=$event"
              @sent="modelRequired = false; draft.clearSent()"
              @assistant-model-required="requireModel"
              @report="tree?.refresh()"
              @changed="refreshTasks()"
              @open-task="openTask"
            >
              <template #header-prefix>
                <NButton class="back" size="small" round secondary @click="mobileChat = false">{{ t('chat.platform.header.backToList') }}</NButton>
              </template>
              <template #header-actions>
                <TraceEntryActions v-if="canTrace && conversation" :workspace="activeWorkspaceId" kind="conversation" :id="conversation.id" :label="t('chat.platform.header.traceConversationLabel')" />
                <button
                  v-if="conversation"
                  type="button"
                  class="drawer-toggle-btn"
                  :class="{ active: rightDrawerOpen }"
                  :aria-label="t('chat.platform.drawer.toggleLabel')"
                  :aria-expanded="rightDrawerOpen"
                  @click="toggleRightDrawer"
                >
                  <svg width="14" height="14" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2" stroke-linecap="round" stroke-linejoin="round" aria-hidden="true"><rect width="18" height="18" x="3" y="3" rx="2"/><path d="M15 3v18"/></svg>
                  <span>{{ t('chat.platform.drawer.toggleLabel') }}</span>
                  <span v-if="tasks.length" class="drawer-toggle-count">{{ t('chat.platform.drawer.taskCount', { count: `${tasks.length}${taskCursor ? '+' : ''}` }) }}</span>
                </button>
                <button
                  v-if="workbenchFullscreen?.isFullscreen.value"
                  type="button"
                  class="drawer-toggle-btn workbench-fullscreen-btn"
                  :class="{ 'compact-with-drawer': rightDrawerOpen }"
                  :aria-label="t('shell.workbench.exit')"
                  :title="t('shell.workbench.exitHint')"
                  :aria-pressed="true"
                  data-testid="chat-workbench-fullscreen-toggle"
                  @click="workbenchFullscreen.setFullscreen(false)"
                >
                  <svg width="15" height="15" viewBox="0 0 20 20" fill="none" stroke="currentColor" stroke-width="1.65" stroke-linecap="round" stroke-linejoin="round" aria-hidden="true">
                    <path d="M7.5 3.5v2.3a1.7 1.7 0 0 1-1.7 1.7H3.5" />
                    <path d="M16.5 7.5h-2.3a1.7 1.7 0 0 1-1.7-1.7V3.5" />
                    <path d="M12.5 16.5v-2.3a1.7 1.7 0 0 1 1.7-1.7h2.3" />
                    <path d="M3.5 12.5h2.3a1.7 1.7 0 0 1 1.7 1.7v2.3" />
                  </svg>
                  <span class="workbench-fullscreen-label">{{ t('shell.workbench.exitShort') }}</span>
                </button>
              </template>
              <template #attachments>
                <ProjectDraftFiles v-if="filesAvailable" :draft="draft" :disabled="locked" />
              </template>
            </ManagerSessionPanel>
            <section v-else-if="conversation.lifecycle === 'active'" class="new-chat">
              <div class="new-chat-body">
                <div class="welcome-card">
                  <div class="welcome-avatar-halo">
                    <D2EmployeeAvatar v-if="employee" :name="employee.name" :preset="employee.avatar" :identity-key="employee.id" :assistant="employee.is_assistant || assistantChat" :assistant-busy="assistantChat ? assistantBusy : undefined" size="lg" />
                  </div>
                  <h3>{{ t('chat.platform.welcome.title', { name: employee?.name ?? '' }) }}</h3>
                  <p class="muted">{{ employee?.role ? t('chat.platform.welcome.descWithRole', { role: employee.role, name: employee?.name ?? '' }) : t('chat.platform.welcome.desc', { name: employee?.name ?? '' }) }}</p>
                  <div v-if="!modelRequired" class="quick-prompts">
                    <button type="button" class="prompt-chip" @click="firstText = t('chat.platform.quickPrompt.progressText')">{{ t('chat.platform.quickPrompt.progressLabel') }}</button>
                    <button type="button" class="prompt-chip" @click="firstText = t('chat.platform.quickPrompt.filesText')">{{ t('chat.platform.quickPrompt.filesLabel') }}</button>
                  </div>
                </div>
              </div>
              <footer class="new-chat-footer">
                <div class="composer-card">
                  <NInput v-model:value="firstText" type="textarea" :bordered="false" :autosize="{ minRows: 1, maxRows: 6 }" :disabled="sending || !employee?.enabled" :placeholder="t('chat.platform.firstPlaceholder')" @keydown.enter.exact="onFirstEnter" />
                  <div class="composer-actions">
                    <div v-if="filesAvailable" class="composer-attachments">
                      <ProjectDraftFiles :draft="draft" :disabled="locked" />
                    </div>
                    <div class="composer-right-controls">
                      <NButton size="small" type="primary" circle class="send-exec-btn" :title="error ? t('chat.session.send.retry') : t('common.action.send')" :aria-label="error ? t('chat.session.send.retry') : t('common.action.send')" :loading="sending" :disabled="draft.unreserved.value || (!firstText.trim() && !draft.paths.value.length && !draft.attachmentIds.value.length) || sending || !employee?.enabled" @click="firstSend"><template #icon><ConversationControlIcon kind="send" /></template></NButton>
                    </div>
                  </div>
                </div>
              </footer>
            </section>
          </template>
          <div v-if="dragDepth>0" class="drop-hint" role="status"><span>↑</span><strong>{{ t('chat.platform.drop.title') }}</strong><small>{{ t('chat.platform.drop.hint') }}</small></div>
        </div>
        <div v-if="conversation" v-show="rightDrawerOpen" class="collab-drawer" :class="{ 'has-task-detail': showTasks && !!taskID && !!detailTaskID }">
          <header v-if="!(taskFullscreen && showTasks && !!taskID && !!detailTaskID)" class="collab-drawer-header">
            <div class="collab-drawer-tabs" role="tablist" :aria-label="t('chat.platform.drawer.tabsAria')">
              <button
                v-if="filesAvailable"
                type="button"
                role="tab"
                class="collab-tab"
                :class="{ active: showFiles }"
                :aria-selected="showFiles"
                @click="switchRightTab('files')"
              >
                {{ t('chat.files.title') }}
              </button>
              <button
                type="button"
                role="tab"
                class="collab-tab"
                :class="{ active: showTasks }"
                :aria-selected="showTasks"
                @click="switchRightTab('tasks')"
              >
                {{ t('chat.platform.drawer.tasksTab', { count: tasks.length }) }}
              </button>
            </div>
            <div class="collab-drawer-actions">
              <button
                v-if="showFiles"
                type="button"
                class="drawer-icon-btn"
                :disabled="tree?.busy"
                :aria-label="t('chat.files.refreshAria')"
                :title="t('chat.files.refreshAria')"
                @click="tree?.refresh()"
              >
                ↻
              </button>
              <button
                v-if="workbenchFullscreen?.isFullscreen.value"
                type="button"
                class="drawer-icon-btn drawer-fullscreen-exit-btn"
                :aria-label="t('shell.workbench.exit')"
                :title="t('shell.workbench.exitHint')"
                @click="workbenchFullscreen.setFullscreen(false)"
              >
                <svg width="15" height="15" viewBox="0 0 20 20" fill="none" stroke="currentColor" stroke-width="1.65" stroke-linecap="round" stroke-linejoin="round" aria-hidden="true">
                  <path d="M7.5 3.5v2.3a1.7 1.7 0 0 1-1.7 1.7H3.5" />
                  <path d="M16.5 7.5h-2.3a1.7 1.7 0 0 1-1.7-1.7V3.5" />
                  <path d="M12.5 16.5v-2.3a1.7 1.7 0 0 1 1.7-1.7h2.3" />
                  <path d="M3.5 12.5h2.3a1.7 1.7 0 0 1 1.7 1.7v2.3" />
                </svg>
              </button>
              <button
                type="button"
                class="drawer-icon-btn"
                :aria-label="showFiles ? t('chat.files.collapseAria') : t('chat.platform.drawer.collapseTasksAria')"
                :title="showFiles ? t('chat.files.collapseAria') : t('chat.platform.drawer.collapseTasksAria')"
                @click="closeRightDrawer()"
              >
                ›
              </button>
            </div>
          </header>
          <ProjectFileTree v-if="treeMounted&&filesAvailable" v-show="showFiles" ref="tree" :key="conversation.id" :workspace="activeWorkspaceId" :conversation="conversation.id" :read-only="locked" embedded @close="closeRightDrawer()" @reference="draft.reference" />
          <aside v-if="showTasks" class="tasks" :class="{ 'has-detail': taskID, 'is-fullscreen': taskFullscreen && !!taskID && !!detailTaskID }">
            <div class="task-list-heading">
              <div class="task-heading-row">
                <h3>{{ taskID ? t('chat.inspector.aria') : t('chat.platform.tasks.sessionTitle') }}</h3>
                <NButton v-if="taskID" size="tiny" round secondary @click="followNewCards = false; taskID = ''">{{ t('chat.platform.tasks.switchTask') }}</NButton>
              </div>
              <p v-if="tasksError" class="error">{{ tasksError }}</p>
            </div>
            <div v-show="!taskID" class="task-list">
              <button v-for="task in tasks" :key="task.task_id" :class="['task', { selected: !!taskID && detailTaskID === task.task_id }]" @click="openTask({kind:'task',id:task.task_id})">
                <strong>{{ task.title || t('chat.session.defaultTaskTitle') }}</strong>
                <small>{{ task.card ? taskCardState(task).label : workItemProgress(task.execution) || (task.execution.required_actions?.length ? t('chat.platform.tasks.pendingConfirm') : sessionStatus(task.execution.state)) }} · {{ sessionStatus(task.lifecycle) }}</small>
              </button>
              <p v-if="!tasks.length" class="muted">{{ t('chat.platform.tasks.empty') }}</p>
              <NButton v-if="taskCursor" size="small" round secondary @click="refreshTasks(true)">{{ t('chat.platform.tasks.loadMore') }}</NButton>
            </div>
            <div v-if="taskID && detailTaskID" class="task-detail">
              <SessionTaskInspector ref="inspector" v-if="inspected && !inspectDetails" :key="inspected.task_id" :workspace="activeWorkspaceId" :task="inspected" :can-revise="!locked" @revise="reviseSelected" @changed="refreshTasks()" @details="$event ? openTask({kind:'task',id:$event}) : inspectDetails=true" @open-project="id => emit('navigate', 'projects', 'overview', id, 'project')" />
              <TaskDetailPanel v-else :key="detailTaskID" v-model:fullscreen="taskFullscreen" :workspace-id="activeWorkspaceId" :task-id="detailTaskID" :can-trace="!!canTrace" :initial-turn-id="detailTurnID" presentation="sidebar" @task-changed="refreshTasks()" @close="closeTaskDetails" @open-source-conversation="taskFullscreen = false" @open-project="id => emit('navigate', 'projects', 'overview', id, 'project')" />
            </div>
          </aside>
        </div>
      </div>
    </main>

    <NModal v-model:show="newChatOpen" preset="card" :title="t('chat.platform.newChatModal.title')" style="width: min(440px, 94vw)">
      <div class="new-chat-modal-body">
        <NInput v-model:value="modalSearch" size="small" clearable class="modal-agent-search" :placeholder="t('chat.platform.newChatModal.searchPlaceholder')" />
        <div class="modal-agent-list">
          <button v-for="agent in modalAgents" :key="agent.id" type="button" class="modal-agent-item" :title="agent.name" @click="startAgentChat(agent.id)">
            <D2EmployeeAvatar :name="agent.name" :preset="agent.avatar" :identity-key="agent.id" :assistant="agent.is_assistant" size="sm" />
            <div class="modal-agent-info">
              <strong>{{ agent.name }}</strong>
            </div>
            <span class="modal-agent-cue">{{ startedIds.includes(agent.id) ? t('chat.platform.newChatModal.openChat') : t('chat.platform.newChatModal.startChat') }}</span>
          </button>
          <p v-if="!modalAgents.length" class="muted" style="text-align:center;padding:16px 0">{{ t('chat.platform.newChatModal.empty') }}</p>
        </div>
      </div>
    </NModal>
  </div>
</template>
<style scoped>
.conversation-workspace {
  display: flex;
  gap: 0;
  height: 100%;
  min-height: 540px;
  color: var(--gb-text-primary);
  background: var(--gb-bg-pane);
}

/* 1. Grok Bot Cool-Neutral Roster Sidebar (#F5F5F5) */
.employee-list {
  width: 256px;
  flex-shrink: 0;
  border: 0;
  border-right: 1px solid var(--gb-border-tertiary);
  border-radius: 0;
  background: var(--gb-bg-sidebar);
  display: flex;
  flex-direction: column;
  overflow: hidden;
}
.sidebar-top {
  padding: 12px 12px 10px;
  background: var(--gb-bg-sidebar);
  display: flex;
  flex-direction: column;
  gap: 8px;
}
.sidebar-action-row {
  display: flex;
  align-items: center;
  gap: 6px;
}
.sidebar-action-row.is-exit-only {
  display: none;
}
.gb-new-chat-btn {
  flex: 1;
  min-width: 0;
  height: 36px;
  padding: 0 12px;
  border-radius: 10px;
  border: 1px solid var(--gb-border-secondary);
  background: var(--gb-bg-elevated);
  color: var(--gb-text-primary);
  font-family: inherit;
  font-size: 13.5px;
  font-weight: 500;
  letter-spacing: -0.01em;
  display: inline-flex;
  align-items: center;
  justify-content: center;
  gap: 6px;
  box-shadow: var(--gb-shadow-active-item);
  cursor: pointer;
  transition: background-color 150ms var(--gb-ease-out), border-color 150ms var(--gb-ease-out), box-shadow 150ms var(--gb-ease-out), transform 140ms var(--gb-ease-out);
}
.gb-new-chat-btn svg {
  color: var(--gb-text-secondary);
  flex-shrink: 0;
  transition: color 150ms var(--gb-ease-out);
}
.gb-new-chat-btn:hover {
  background: var(--gb-bg-elevated-hover);
  border-color: var(--gb-border-primary);
  box-shadow: var(--gb-shadow-card);
}
.gb-new-chat-btn:hover svg {
  color: var(--gb-text-primary);
}
.gb-new-chat-btn:active {
  transform: scale(0.99);
  background: var(--gb-bg-elevated-hover);
}
.sidebar-search-icon {
  color: var(--gb-text-quaternary);
  flex-shrink: 0;
}
.gb-sidebar-search :deep(.n-input) {
  border-radius: 10px !important;
  --n-border-radius: 10px !important;
  --n-color: var(--gb-bg-sidebar-input) !important;
  --n-color-focus: var(--gb-bg-sidebar-input-focus) !important;
  --n-border: 1px solid var(--gb-border-tertiary) !important;
  --n-border-hover: 1px solid var(--gb-border-secondary) !important;
  --n-border-focus: 1px solid var(--gb-border-primary) !important;
  --n-box-shadow-focus: var(--gb-shadow-active-item) !important;
  --n-text-color: var(--gb-text-primary) !important;
  --n-placeholder-color: var(--gb-text-quaternary) !important;
}
.gb-sidebar-error,
.gb-sidebar-skeleton {
  padding: 0 12px 8px;
}
h3 { font-size: 14px; margin: 0; }
.sidebar-items {
  flex: 1;
  overflow-y: auto;
  padding: 2px 10px 20px;
  display: flex;
  flex-direction: column;
  gap: 2px;
}
.sidebar-empty {
  padding: 28px 12px;
  text-align: center;
  display: flex;
  flex-direction: column;
  align-items: center;
  gap: 8px;
}
.sidebar-empty-btn {
  height: 30px;
  padding: 0 12px;
  border-radius: 8px;
  border: 1px solid var(--gb-border-secondary);
  background: var(--gb-bg-elevated);
  color: var(--gb-text-primary);
  font-family: inherit;
  font-size: 12.5px;
  font-weight: 500;
  cursor: pointer;
  box-shadow: var(--gb-shadow-active-item);
  transition: border-color 140ms ease, box-shadow 140ms ease;
}
.sidebar-empty-btn:hover {
  border-color: var(--gb-border-primary);
  box-shadow: var(--gb-shadow-card);
}

/* Compact Single-Line Roster Row */
.employee {
  display: flex;
  align-items: center;
  gap: 10px;
  width: 100%;
  min-height: 44px;
  padding: 6px 9px;
  text-align: left;
  cursor: pointer;
  background: transparent;
  border: 0;
  border-radius: 10px;
  color: var(--gb-text-primary);
  transition: background-color 140ms ease, box-shadow 140ms ease;
}
.employee :deep(.d2-emp-avatar--sm) {
  width: 32px;
  height: 32px;
}
.employee:hover {
  background: var(--gb-bg-hover);
}
.employee.selected {
  background: var(--gb-bg-elevated);
  box-shadow: var(--gb-shadow-active-item);
}
.gb-emp-avatar-wrap {
  position: relative;
  display: inline-flex;
  flex-shrink: 0;
}
.gb-avatar-corner-dot {
  position: absolute;
  right: -1px;
  bottom: -1px;
  width: 9px;
  height: 9px;
  border-radius: 9999px;
  background: var(--gb-accent);
  box-shadow: 0 0 0 2px var(--gb-bg-elevated);
  animation: gb-pulse-ring 1.6s ease-in-out infinite;
}
.emp-meta {
  flex: 1;
  min-width: 0;
  display: flex;
  flex-direction: column;
  gap: 1px;
}
.employee strong {
  display: block;
  font-size: 13.5px;
  font-weight: 500;
  line-height: 1.35;
  color: var(--gb-text-primary);
  overflow: hidden;
  text-overflow: ellipsis;
  white-space: nowrap;
}
.employee.selected strong {
  font-weight: 600;
}
.employee small {
  display: block;
  font-size: 11.5px;
  color: var(--gb-text-tertiary);
  overflow: hidden;
  text-overflow: ellipsis;
  white-space: nowrap;
}
.emp-running-tag {
  color: var(--gb-accent-text) !important;
  font-weight: 500;
}

/* 2. Pure White Main Chat Pane & Floating Fallback Header */
.chat-area {
  flex: 1;
  min-width: 0;
  display: flex;
  flex-direction: column;
  gap: 0;
  overflow: hidden;
  background: var(--gb-bg-pane);
}
.panels {
  position: relative;
  display: flex;
  gap: 0;
  flex: 1;
  min-height: 0;
  min-width: 0;
}
.chat-column {
  position: relative;
  display: flex;
  flex-direction: column;
  flex: 1;
  min-width: 0;
  min-height: 0;
  background: var(--gb-bg-pane);
}
.chat-column > :deep(.session-panel) {
  height: auto;
  min-height: 0;
  border: 0;
  border-radius: 0;
}
.unified-fallback-header {
  position: relative;
  z-index: 10;
  display: grid;
  grid-template-columns: minmax(0, 1fr) minmax(0, auto) minmax(max-content, 1fr);
  align-items: center;
  gap: 8px;
  min-height: 60px;
  padding: 10px 16px;
  background: var(--gb-bg-pane);
}
.fallback-leading {
  display: flex;
  align-items: center;
  min-width: 0;
}
.fallback-center-pill {
  display: inline-flex;
  align-items: center;
  gap: 8px;
  min-height: 36px;
  max-width: min(360px, 50vw);
  padding: 4px 14px;
  border-radius: 9999px;
  background: var(--gb-bg-elevated);
  box-shadow: var(--gb-shadow-pill-resting);
}
.fallback-center-pill.has-avatar {
  padding-left: 6px;
}
.fallback-title {
  font-size: 13.5px;
  font-weight: 600;
  letter-spacing: -0.01em;
  color: var(--gb-text-primary);
  overflow: hidden;
  text-overflow: ellipsis;
  white-space: nowrap;
}
.fallback-actions {
  display: flex;
  align-items: center;
  justify-content: flex-end;
  gap: 8px;
}

/* Grok Bot Frosted Pill Drawer Toggle Button */
.drawer-toggle-btn {
  height: 34px;
  padding: 0 12px;
  border-radius: 9999px;
  border: 0;
  background: var(--gb-bg-glass-btn);
  backdrop-filter: blur(12px);
  -webkit-backdrop-filter: blur(12px);
  box-shadow: var(--gb-shadow-pill-resting);
  color: var(--gb-text-primary);
  font-size: 12.5px;
  font-weight: 500;
  display: inline-flex;
  align-items: center;
  gap: 6px;
  white-space: nowrap;
  flex-shrink: 0;
  cursor: pointer;
  transition: background-color 140ms ease, box-shadow 140ms ease, color 140ms ease;
}
.drawer-toggle-btn:hover {
  background: var(--gb-bg-elevated-hover);
}
.drawer-toggle-btn.active {
  background: var(--gb-bg-primary);
  box-shadow: none;
  color: var(--gb-text-on-primary);
}
.drawer-toggle-count {
  font-size: 11px;
  font-family: var(--gb-font-mono);
  font-variant-numeric: tabular-nums;
  padding: 0 6px;
  border-radius: 9999px;
  background: var(--gb-bg-secondary);
  color: var(--gb-text-secondary);
  font-weight: 600;
}
.drawer-toggle-btn.active .drawer-toggle-count {
  background: rgba(128, 128, 128, 0.24);
  color: var(--gb-text-on-primary);
}
.workbench-fullscreen-btn {
  padding: 0 12px;
  border-radius: 10px;
  background: var(--gb-bg-glass-btn-strong);
  color: var(--gb-text-primary);
  box-shadow: var(--gb-shadow-pill-resting);
}
.workbench-fullscreen-btn svg {
  color: var(--gb-text-tertiary);
  transition: color 140ms ease;
}
.workbench-fullscreen-btn:hover {
  background: var(--gb-bg-glass-btn-hover);
  box-shadow: var(--gb-shadow-pill);
}
.workbench-fullscreen-btn:hover svg {
  color: var(--gb-text-primary);
}

.archived-banner {
  margin: 8px 22px 0;
  padding: 8px 14px;
  border-radius: 12px;
  background: var(--gb-bg-quaternary);
  box-shadow: inset 0 0 0 0.5px var(--gb-border-tertiary);
}
.gb-chat-error,
.gb-opening-skeleton {
  padding: 12px 24px;
}

/* Grok Bot Drag-and-Drop Overlay (exact sand-chat-drop-overlay) */
.drop-hint {
  pointer-events: none;
  position: absolute;
  z-index: 20;
  inset: 10px;
  padding: 32px;
  display: flex;
  flex-direction: column;
  align-items: center;
  justify-content: center;
  gap: 6px;
  border: 1.5px dashed var(--gb-accent);
  border-radius: 16px;
  background-color: var(--gb-bg-drop-overlay);
  background-image: linear-gradient(var(--gb-accent-soft), var(--gb-accent-soft));
  backdrop-filter: blur(12px);
  -webkit-backdrop-filter: blur(12px);
  color: var(--gb-accent-text);
  animation: gb-overlay-fade 120ms ease-out;
}
.drop-hint span { font-size: 28px; line-height: 1; }
.drop-hint strong { font-size: 16px; font-weight: 600; }
.drop-hint small { color: var(--gb-text-secondary); }

/* 3. Minimalist Grok Bot Welcome / New Chat Stage */
.new-chat {
  flex: 1;
  border: 0;
  border-radius: 0;
  background: var(--gb-bg-pane);
  display: flex;
  flex-direction: column;
  overflow: hidden;
  min-height: 0;
}
.new-chat-body {
  flex: 1;
  display: flex;
  align-items: center;
  justify-content: center;
  padding: 24px;
  background: var(--gb-bg-pane);
  overflow: auto;
}
.welcome-card {
  max-width: 480px;
  text-align: center;
  display: flex;
  flex-direction: column;
  align-items: center;
  gap: 10px;
}
.welcome-avatar-halo {
  padding: 4px;
  border-radius: 9999px;
  background: var(--gb-bg-elevated);
  box-shadow: var(--gb-shadow-island);
}
.welcome-card h3 {
  font-size: 20px;
  font-weight: 600;
  letter-spacing: -0.015em;
  color: var(--gb-text-primary);
  margin-top: 6px;
}
.welcome-card p {
  margin: 0;
  font-size: 14px;
  line-height: 1.6;
  color: var(--gb-text-tertiary);
}
.quick-prompts {
  display: flex;
  flex-wrap: wrap;
  justify-content: center;
  gap: 8px;
  margin-top: 10px;
}
.prompt-chip {
  border: 0;
  background: var(--gb-bg-elevated);
  box-shadow: var(--gb-shadow-pill-resting);
  color: var(--gb-text-secondary);
  border-radius: 9999px;
  padding: 8px 15px;
  font-size: 13px;
  font-weight: 500;
  cursor: pointer;
  transition: background-color 140ms ease, color 140ms ease, box-shadow 140ms ease, transform 140ms var(--gb-ease-out);
}
.prompt-chip:hover {
  background: var(--gb-bg-elevated-hover);
  color: var(--gb-text-primary);
  box-shadow: var(--gb-shadow-pill);
  transform: translateY(-1px);
}
.new-chat-footer {
  padding: 12px clamp(16px, 4vw, 36px) 18px;
  background: var(--gb-bg-pane);
  border-top: 0;
}
.composer-card {
  width: 100%;
  max-width: 720px;
  margin: 0 auto;
  background: var(--gb-bg-elevated);
  border: 0;
  border-radius: 24px;
  padding: 11px 12px 9px 16px;
  box-shadow: var(--gb-shadow-island);
  transition: box-shadow 180ms var(--gb-ease-out);
}
.composer-card:focus-within {
  box-shadow: var(--gb-shadow-island-focus);
}
.composer-attachments { flex: 1 1 auto; min-width: 0; }
.composer-card :deep(.n-input) {
  --n-border: none !important;
  --n-border-hover: none !important;
  --n-border-focus: none !important;
  --n-border-disabled: none !important;
  --n-box-shadow-focus: none !important;
  --n-color: transparent !important;
  --n-color-focus: transparent !important;
  --n-color-disabled: transparent !important;
  --n-text-color: var(--gb-text-primary) !important;
  --n-placeholder-color: var(--gb-text-quaternary) !important;
  --n-caret-color: var(--gb-text-primary) !important;
  --n-font-size: 15px !important;
}
.composer-card :deep(.n-input__textarea-el) {
  padding: 2px 2px;
  line-height: 22px;
  font-size: 15px;
}
.composer-card :deep(.n-input__textarea-el::placeholder),
.composer-card :deep(.n-input__placeholder) {
  white-space: nowrap;
  overflow: hidden;
  text-overflow: ellipsis;
}
.composer-actions {
  display: flex;
  align-items: center;
  justify-content: space-between;
  gap: 8px;
  margin-top: 6px;
  padding-top: 2px;
  flex-wrap: wrap;
}
.composer-right-controls {
  margin-left: auto;
  display: flex;
  align-items: center;
  gap: 7px;
  flex-shrink: 0;
}
.send-exec-btn {
  width: 32px !important;
  height: 32px !important;
  --n-color: var(--gb-bg-primary) !important;
  --n-color-hover: var(--gb-bg-primary-hover) !important;
  --n-color-pressed: var(--gb-bg-primary-pressed) !important;
  --n-color-disabled: var(--gb-bg-primary-disabled) !important;
  --n-border: none !important;
  --n-border-hover: none !important;
  --n-border-pressed: none !important;
  --n-border-disabled: none !important;
  --n-text-color: var(--gb-text-on-primary) !important;
  --n-text-color-disabled: var(--gb-text-on-primary-disabled) !important;
}

/* 4. Grok Bot Right Info Pane / Task Thread Drawer */
.collab-drawer {
  width: clamp(310px, 26vw, 384px);
  flex-shrink: 0;
  background: var(--gb-bg-drawer);
  border-left: 1px solid var(--gb-border-tertiary);
  display: flex;
  flex-direction: column;
  min-height: 0;
  overflow: hidden;
}
.collab-drawer.has-task-detail {
  width: clamp(380px, 34vw, 480px);
}
.collab-drawer-header {
  height: 60px;
  flex-shrink: 0;
  padding: 0 14px;
  border-bottom: 1px solid var(--gb-border-quaternary);
  background: var(--gb-bg-drawer);
  display: flex;
  align-items: center;
  justify-content: space-between;
  gap: 8px;
}
.collab-drawer-tabs {
  background: var(--gb-bg-secondary);
  padding: 3px;
  border-radius: 9999px;
  display: inline-flex;
  align-items: center;
  gap: 2px;
}
.collab-tab {
  height: 28px;
  padding: 0 12px;
  border-radius: 9999px;
  border: 0;
  background: transparent;
  font-size: 12.5px;
  font-weight: 500;
  color: var(--gb-text-tertiary);
  cursor: pointer;
  white-space: nowrap;
  transition: background-color 140ms ease, color 140ms ease, box-shadow 140ms ease;
}
.collab-tab:hover { color: var(--gb-text-primary); }
.collab-tab.active {
  background: var(--gb-bg-elevated);
  color: var(--gb-text-primary);
  font-weight: 600;
  box-shadow: var(--gb-shadow-active-item);
}
.collab-drawer-actions {
  display: flex;
  align-items: center;
  gap: 4px;
  flex-shrink: 0;
}
.drawer-icon-btn {
  width: 28px;
  height: 28px;
  border: 0;
  border-radius: 9999px;
  background: transparent;
  color: var(--gb-text-tertiary);
  font-size: 14px;
  cursor: pointer;
  display: inline-flex;
  align-items: center;
  justify-content: center;
  transition: background-color 140ms ease, color 140ms ease;
}
.drawer-icon-btn:hover:not(:disabled) {
  background: var(--gb-bg-hover);
  color: var(--gb-text-primary);
}
.drawer-icon-btn:disabled { opacity: 0.4; cursor: default; }
.drawer-icon-btn.sidebar-fullscreen-exit-btn,
.drawer-icon-btn.drawer-fullscreen-exit-btn {
  display: none;
}

.tasks {
  flex: 1;
  min-height: 0;
  width: 100%;
  border: 0;
  border-radius: 0;
  background: var(--gb-bg-drawer);
  overflow: hidden;
  display: flex;
  flex-direction: column;
}
.tasks.has-detail { width: 100%; }
.task-list-heading {
  padding: 12px 14px 8px;
  border-bottom: 1px solid var(--gb-border-quaternary);
}
.task-heading-row {
  display: flex;
  align-items: center;
  justify-content: space-between;
  gap: 8px;
}
.task-list-heading p { margin: 4px 0 0; }
.task-list-heading h3 span {
  color: var(--gb-text-tertiary);
  font-size: 11.5px;
  margin-left: 5px;
}
.task-list {
  padding: 10px 12px;
  overflow: auto;
  min-height: 0;
  display: flex;
  flex-direction: column;
  gap: 7px;
}
.has-detail .task-list {
  flex-direction: row;
  flex-wrap: nowrap;
  overflow-x: auto;
  overflow-y: hidden;
  max-height: 54px;
  flex-shrink: 0;
  padding: 8px 10px;
  background: var(--gb-bg-drawer);
  border-bottom: 1px solid var(--gb-border-quaternary);
}
.task {
  display: flex;
  flex-direction: column;
  align-items: flex-start;
  gap: 3px;
  width: 100%;
  padding: 11px 13px;
  text-align: left;
  cursor: pointer;
  border: 0;
  background: var(--gb-bg-elevated);
  box-shadow: var(--gb-shadow-card);
  border-radius: 14px;
  color: var(--gb-text-primary);
  transition: background-color 140ms ease, box-shadow 140ms ease;
}
.task:hover {
  background: var(--gb-bg-elevated-hover);
}
.task.selected {
  background: var(--gb-bg-elevated);
  box-shadow: 0 0 0 1px var(--gb-text-primary), 0 2px 6px rgba(28, 28, 28, 0.08);
}
.task strong {
  display: block;
  width: 100%;
  font-size: 13px;
  font-weight: 600;
  overflow: hidden;
  text-overflow: ellipsis;
  white-space: nowrap;
}
.task small {
  display: block;
  width: 100%;
  font-size: 11.5px;
  color: var(--gb-text-tertiary);
  overflow: hidden;
  text-overflow: ellipsis;
  white-space: nowrap;
}
.has-detail .task {
  width: auto;
  max-width: 190px;
  flex-shrink: 0;
  padding: 5px 11px;
  border-radius: 9999px;
}
.has-detail .task.selected {
  background: var(--gb-bg-primary);
  color: var(--gb-text-on-primary);
  box-shadow: none;
}
.has-detail .task small { display: none; }
.task-detail { flex: 1; min-height: 0; display: flex; }
.task-detail :deep(.session-panel) { border: 0; border-radius: 0; min-height: 340px; }
.task-detail :deep(.messages) { padding: 14px 16px; }

/* Start Chat Modal Items */
.modal-agent-search {
  margin-bottom: 10px;
}
.modal-agent-search :deep(.n-input) {
  border-radius: 10px !important;
  --n-border-radius: 10px !important;
}
.modal-agent-list {
  display: flex;
  flex-direction: column;
  gap: 6px;
  max-height: 320px;
  overflow: auto;
}
.modal-agent-item {
  display: flex;
  align-items: center;
  gap: 10px;
  width: 100%;
  padding: 9px 12px;
  border-radius: 10px;
  border: 1px solid var(--id-border-subtle);
  background: var(--id-bg-surface);
  text-align: left;
  cursor: pointer;
  color: inherit;
  transition: background-color 140ms ease, border-color 140ms ease;
}
.modal-agent-item :deep(.d2-emp-avatar--sm) {
  width: 32px;
  height: 32px;
}
.modal-agent-item:hover {
  background: var(--id-bg-subtle);
  border-color: var(--id-border-strong);
}
.modal-agent-info {
  flex: 1;
  min-width: 0;
  display: flex;
  align-items: center;
}
.modal-agent-info strong {
  font-size: 13.5px;
  font-weight: 500;
  overflow: hidden;
  text-overflow: ellipsis;
  white-space: nowrap;
}
.modal-agent-cue {
  font-size: 12.5px;
  color: var(--gb-accent-text);
  font-weight: 500;
  flex-shrink: 0;
}

.muted { font-size: 12px; color: var(--gb-text-tertiary); }
.assistant-model-required { margin: 12px 16px; }
.assistant-model-required p { margin: 0 0 6px; }
.error { font-size: 13px; color: var(--gb-danger-text); }
.back { display: none; }
button:focus-visible { outline: 2px solid var(--gb-focus-ring); outline-offset: 2px; }

@media (max-width: 1480px) {
  .workbench-fullscreen-btn.compact-with-drawer {
    width: 34px;
    padding: 0;
    justify-content: center;
  }
  .workbench-fullscreen-btn.compact-with-drawer .workbench-fullscreen-label {
    display: none;
  }
}
@media (max-width: 1400px) {
  .employee-list { width: 224px; }
}
@media (max-width: 1320px) {
  .unified-fallback-header {
    display: flex;
    align-items: center;
    justify-content: space-between;
    gap: 10px;
  }
  .fallback-leading:empty { display: none; }
  .fallback-center-pill {
    flex: 0 1 auto;
    min-width: 0;
    max-width: min(380px, 56%);
  }
}
@media (max-width: 1200px) {
  .drawer-icon-btn.drawer-fullscreen-exit-btn {
    display: inline-flex;
  }
  .task-detail :deep(.session-panel) { min-height: 0; }
  .collab-drawer {
    position: absolute;
    top: 0;
    right: 0;
    bottom: 0;
    z-index: 20;
    width: min(384px, 100%);
    max-width: 100%;
    border-left: 1px solid var(--gb-border-tertiary);
    box-shadow: -8px 0 28px rgba(28, 28, 28, 0.10);
  }
  .collab-drawer.has-task-detail { width: min(460px, 100%); }
  .task-list { max-height: none; }
  .task-detail { flex: 1; min-height: 0; }
}
@media (max-width: 760px) {
  .unified-fallback-header {
    display: flex;
    flex-wrap: wrap;
    align-items: center;
    justify-content: space-between;
    gap: 8px;
    min-height: 0;
    padding: 8px 12px;
    border-bottom: 1px solid var(--gb-border-quaternary);
  }
  .fallback-center-pill {
    flex: 1 1 160px;
    max-width: none;
    min-height: 36px;
    padding: 3px 10px 3px 5px;
    box-shadow: none;
    background: var(--gb-bg-quaternary);
  }
}
@media (max-width: 640px) {
  .sidebar-action-row.is-exit-only {
    display: flex;
    justify-content: flex-end;
  }
  .drawer-icon-btn.sidebar-fullscreen-exit-btn {
    display: inline-flex;
  }
  .conversation-workspace { height: 100%; min-height: 0; }
  .employee-list { width: 100%; border-right: 0; }
  .chat-area { display: none; }
  .mobile-chat .employee-list { display: none; }
  .mobile-chat .chat-area { display: flex; }
  .back { display: inline-flex; }
}
.tasks.is-fullscreen {
  position: fixed;
  inset: 0;
  z-index: 1200;
  width: 100vw;
  height: 100dvh;
  max-width: none;
  border: 0;
  border-radius: 0;
  background: var(--gb-bg-pane);
}
.tasks.is-fullscreen .task-list-heading,
.tasks.is-fullscreen .task-list { display: none; }
.tasks.is-fullscreen .task-detail {
  flex: 1;
  height: 100%;
  min-height: 0;
  border-top: 0;
}
.super-agent-context-strip {
  display: flex;
  align-items: center;
  justify-content: space-between;
  gap: 8px 12px;
  flex-wrap: wrap;
  padding: 8px 16px;
  border-bottom: 1px solid var(--id-border-subtle);
  background: var(--id-bg-canvas);
}
.sa-strip-badge {
  font-size: 12px;
  font-weight: 600;
  color: var(--id-text-primary);
}
.sa-strip-pills {
  display: flex;
  align-items: center;
  gap: 8px;
  flex-wrap: wrap;
}
.sa-strip-pill {
  display: inline-flex;
  align-items: center;
  gap: 6px;
  padding: 3px 10px;
  border-radius: 999px;
  border: 1px solid var(--id-border-subtle);
  background: var(--id-bg-surface);
  color: var(--id-text-secondary);
  font-size: 12px;
  cursor: pointer;
  transition: border-color var(--id-transition-fast), color var(--id-transition-fast);
}
.sa-strip-pill strong {
  color: var(--id-text-primary);
  font-weight: 600;
}
.sa-strip-pill:hover {
  border-color: var(--id-accent-primary);
  color: var(--id-accent-primary);
}
</style>
