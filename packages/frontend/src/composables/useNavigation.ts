// 视图导航（重构计划 §4.2）：从 App.vue 原样迁出。
// 离开 sources 页先静默保存（并发去重），离开 settings 页先自动保存；
// 桌面端非 Android 且未开减弱动效时走 View Transition 切视图。
import { nextTick, type Ref } from "vue";
import type { ViewName } from "../lib/app/types";

interface ActiveViewTransition {
  finished?: Promise<unknown>;
  skipTransition?: () => void;
}

export interface NavigationDeps {
  autoSaveSettings: (reason: string) => Promise<boolean>;
  configHydrated: () => boolean;
  draftRestoring: () => boolean;
  isAndroidApp: () => boolean;
  isViewHidden?: (view: ViewName) => boolean;
  saveSourcePageBeforeLeave: () => Promise<boolean>;
  selectedView: Ref<ViewName>;
  sourcePageHasUnsavedChanges: () => boolean;
}

export function useNavigation(deps: NavigationDeps) {
  let sourceLeaveSaveInFlight = false;
  let sourceLeaveSaveTarget: ViewName | null = null;
  let navigationSeq = 0;
  let activeTransition: ActiveViewTransition | null = null;

  function cancelActiveTransition() {
    if (!activeTransition) {
      return;
    }
    try {
      activeTransition.skipTransition?.();
    } catch {
      // Ignore AbortError / detached document errors when cancelling an in-flight transition.
    }
    activeTransition = null;
  }

  function applyNavigation(view: ViewName) {
    navigationSeq += 1;
    const resolvedView: ViewName = deps.isViewHidden?.(view) ? "dashboard" : view;
    if (deps.isAndroidApp() || resolvedView === deps.selectedView.value || window.matchMedia("(prefers-reduced-motion: reduce)").matches || typeof document.startViewTransition !== "function") {
      cancelActiveTransition();
      deps.selectedView.value = resolvedView;
      return;
    }
    cancelActiveTransition();
    const transition = document.startViewTransition(async () => {
      deps.selectedView.value = resolvedView;
      await nextTick();
    }) as ActiveViewTransition;
    activeTransition = transition;
    void transition.finished
      ?.catch(() => {})
      .finally(() => {
        if (activeTransition === transition) {
          activeTransition = null;
        }
      });
  }

  function shouldSaveSourcesBeforeNavigation(target: ViewName) {
    if (!deps.configHydrated() || deps.draftRestoring()) {
      return false;
    }
    if (deps.selectedView.value !== "sources") {
      return false;
    }
    if (target === "sources") {
      return false;
    }
    return deps.sourcePageHasUnsavedChanges();
  }

  async function navigateTo(nextTarget: ViewName) {
    if (shouldSaveSourcesBeforeNavigation(nextTarget)) {
      sourceLeaveSaveTarget = nextTarget;
      if (sourceLeaveSaveInFlight) {
        return false;
      }

      const seq = ++navigationSeq;
      sourceLeaveSaveInFlight = true;
      try {
        const saved = await deps.saveSourcePageBeforeLeave();
        if (saved && sourceLeaveSaveTarget && seq === navigationSeq) {
          applyNavigation(sourceLeaveSaveTarget);
        }
        return saved;
      } finally {
        sourceLeaveSaveInFlight = false;
        sourceLeaveSaveTarget = null;
      }
    }

    const seq = ++navigationSeq;
    if (deps.selectedView.value === "settings" && nextTarget !== "settings") {
      await deps.autoSaveSettings("navigation");
      if (seq !== navigationSeq) {
        return false;
      }
    }

    applyNavigation(nextTarget);
    return true;
  }

  function changeSingleView(nextView: ViewName) {
    void navigateTo(nextView);
  }

  return { applyNavigation, changeSingleView, navigateTo };
}
