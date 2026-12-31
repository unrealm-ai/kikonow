import { onUnmounted, ref, watch } from 'vue';
import { useMessage } from 'naive-ui';
import { activeWorkspaceId } from '../api/client';
import { realPlatform } from '../api/platform';
import { workforcePlatformResources } from '../api/workforce-platform-resources';
import { t } from '../i18n';
import type { EmployeeModelOption } from '../types';

export function useWorkforceModels() {
  const message = useMessage();
  const modelsCatalog = ref<EmployeeModelOption[]>([]);
  let modelRequest: AbortController | undefined;

  async function loadCreateModels() {
    if (!realPlatform) return;
    const workspace = activeWorkspaceId.value;
    modelRequest?.abort();
    modelRequest = new AbortController();
    const { signal } = modelRequest;
    const current = () => !signal.aborted && workspace === activeWorkspaceId.value;
    try {
      const rows = await workforcePlatformResources.listModels(workspace, signal);
      if (current()) modelsCatalog.value = rows.map(m => ({ ...m, enabled: m.selectable }));
    } catch (e) {
      if (current()) message.warning(e instanceof Error ? e.message : t('workforce.view.modelsLoadFailed'));
    }
  }

  watch(activeWorkspaceId, () => {
    if (!realPlatform) return;
    modelRequest?.abort();
    modelsCatalog.value = [];
  });
  onUnmounted(() => modelRequest?.abort());

  return { modelsCatalog, loadCreateModels };
}
