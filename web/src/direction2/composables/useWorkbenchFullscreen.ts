import { inject, provide, readonly, ref, type InjectionKey, type Ref } from 'vue';

export interface WorkbenchFullscreenController {
  isFullscreen: Readonly<Ref<boolean>>;
  isPreviewingPopout: Readonly<Ref<boolean>>;
  setFullscreen: (next: boolean) => void;
  setPreviewPopout: (active: boolean) => void;
  toggle: () => void;
}

export const WORKBENCH_FULLSCREEN_KEY: InjectionKey<WorkbenchFullscreenController> = Symbol('d2WorkbenchFullscreen');

export function provideWorkbenchFullscreen(onEnter?: () => void): WorkbenchFullscreenController {
  const state = ref(false);
  const preview = ref(false);

  function setFullscreen(next: boolean) {
    if (next && !state.value) {
      onEnter?.();
    }
    preview.value = false;
    state.value = next;
  }

  function setPreviewPopout(active: boolean) {
    preview.value = active && !state.value;
  }

  function toggle() {
    setFullscreen(!state.value);
  }

  const controller: WorkbenchFullscreenController = {
    isFullscreen: readonly(state),
    isPreviewingPopout: readonly(preview),
    setFullscreen,
    setPreviewPopout,
    toggle,
  };

  provide(WORKBENCH_FULLSCREEN_KEY, controller);
  return controller;
}

export function useWorkbenchFullscreen(): WorkbenchFullscreenController | undefined {
  return inject(WORKBENCH_FULLSCREEN_KEY, undefined);
}
