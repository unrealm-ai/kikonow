import { computed, onMounted, onUnmounted, ref, shallowRef, watch } from 'vue';
import { D2ApiError } from '../../api/client';
import { devicesApi, type DeviceList, type DeviceScope, type DeviceStatus } from '../../api/devices';

// Each instance is keyed by its signed-in user and workspace. A late response must
// never replace a newer search or show a previous account's devices.
export function useDeviceDirectory(scope: DeviceScope) {
  const page = ref(1);
  const status = ref<DeviceStatus | 'total'>('total');
  const query = ref('');
  const snapshot = shallowRef<DeviceList>();
  const refreshedAt = ref<number>();
  const loading = ref(false);
  const problem = shallowRef<unknown>();
  const blocked = computed(() => problem.value instanceof D2ApiError &&
    [401, 403, 404].includes(problem.value.status));
  let request: AbortController | undefined;
  let timer: ReturnType<typeof setTimeout> | undefined;
  let failures = 0;
  let disposed = false;

  function cancel() {
    clearTimeout(timer);
    request?.abort();
    loading.value = false;
  }
  async function refresh() {
    if (disposed) return;
    cancel();
    const active = request = new AbortController();
    loading.value = true;
    try {
      const next = await devicesApi.list(scope, page.value, query.value, status.value, active.signal);
      if (active.signal.aborted) return;
      const lastPage = Math.max(1, Math.ceil(next.total / next.page_size));
      if (page.value > lastPage) {
        page.value = lastPage;
        return;
      }
      snapshot.value = next;
      refreshedAt.value = Date.now();
      problem.value = undefined;
      failures = 0;
    } catch (error) {
      if (active.signal.aborted) return;
      problem.value = error;
      failures++;
      if (blocked.value) {
        snapshot.value = undefined;
        refreshedAt.value = undefined;
      }
    } finally {
      if (!active.signal.aborted) {
        loading.value = false;
        const retry = problem.value instanceof D2ApiError ? problem.value.retryAfterSeconds || 0 : 0;
        const backoff = Math.min(60, 5 * (2 ** Math.min(failures, 4)));
        if (!document.hidden && !blocked.value) {
          timer = setTimeout(refresh, Math.min(3600, Math.max(backoff, retry)) * 1000);
        }
      }
    }
  }

  function filter(newStatus: DeviceStatus | 'total', q: string) {
    const next = q.trim();
    if (page.value === 1 && next === query.value && status.value === newStatus) {
      void refresh();
      return;
    }
    page.value = 1;
    query.value = next;
    status.value = newStatus;
  }
  watch([page, status, query], () => {
    snapshot.value = undefined;
    refreshedAt.value = undefined;
    problem.value = undefined;
    void refresh();
  });
  function visibilityChanged() {
    if (document.hidden) cancel();
    else if (!blocked.value) void refresh();
  }
  onMounted(() => {
    document.addEventListener('visibilitychange', visibilityChanged);
    if (!document.hidden) void refresh();
  });
  onUnmounted(() => {
    disposed = true;
    document.removeEventListener('visibilitychange', visibilityChanged);
    cancel();
  });
  return { page, status, query, snapshot, refreshedAt, loading, problem, blocked, refresh, filter };
}
