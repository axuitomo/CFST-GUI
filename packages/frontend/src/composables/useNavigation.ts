// 视图导航（重构计划 §4.2）：从 App.vue 原样迁出。
// 离开 sources / settings 时先无阻塞切换视图再后台落盘，避免截图过渡与阻塞保存引发切页抖动闪烁。
import type { Ref } from "vue";
import type { ViewName } from "../lib/app/types";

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

  function applyNavigation(view: ViewName) {
    const resolvedView: ViewName = deps.isViewHidden?.(view) ? "dashboard" : view;
    if (resolvedView === deps.selectedView.value) {
      return;
    }
    deps.selectedView.value = resolvedView;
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
      applyNavigation(nextTarget);
      if (!sourceLeaveSaveInFlight) {
        sourceLeaveSaveInFlight = true;
        void deps
          .saveSourcePageBeforeLeave()
          .catch(() => false)
          .finally(() => {
            sourceLeaveSaveInFlight = false;
          });
      }
      return true;
    }

    const leavingSettings = deps.selectedView.value === "settings" && nextTarget !== "settings";
    applyNavigation(nextTarget);
    if (leavingSettings) {
      void deps.autoSaveSettings("navigation").catch(() => false);
    }
    return true;
  }

  function changeSingleView(nextView: ViewName) {
    void navigateTo(nextView);
  }

  return { applyNavigation, changeSingleView, navigateTo };
}
