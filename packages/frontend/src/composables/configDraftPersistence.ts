// 配置持久化：桌面草稿保存、恢复与 hydration/restoring 状态。
import { discardDraft, normalizeConfigSnapshot, saveDraft, type ConfigSnapshot } from "../lib/bridge";
import { snapshotSignature } from "../lib/config/snapshotBuild";
import type { buildConfigSnapshot as buildConfigSnapshotFrom } from "../lib/config/snapshotBuild";
import { L } from "../lib/i18n";
import { asRecord } from "../lib/app/valueCoerce";
import type { ToastTone } from "../lib/app/types";
import { requestConfirm } from "./useAppDialog";

export interface ConfigDraftPersistenceDeps {
  buildConfigSnapshot: () => ReturnType<typeof buildConfigSnapshotFrom>;
  currentSnapshotSignature: () => string;
  lastSavedSnapshotSignature: () => string;
  applyConfigSnapshot: (snapshot: ConfigSnapshot) => void;
  hasActiveTask: () => boolean;
  confirm?: (message: string) => Promise<boolean>;
  appendLog: (event: string, payload: unknown) => void;
  showToast: (message: string, tone?: ToastTone) => void;
  pushActivity: (title: string, detail: string) => void;
}

export function createConfigDraftPersistence(deps: ConfigDraftPersistenceDeps) {
  let draftSaveTimer: number | undefined;
  let configHydrated = false;
  let draftRestoring = false;
  let lastDraftSnapshotSignature = "";

  function scheduleDraftSave() {
    if (!configHydrated || draftRestoring || deps.hasActiveTask()) {
      return;
    }
    if (draftSaveTimer !== undefined) {
      window.clearTimeout(draftSaveTimer);
    }
    draftSaveTimer = window.setTimeout(() => {
      draftSaveTimer = undefined;
      const signature = deps.currentSnapshotSignature();
      if (signature === deps.lastSavedSnapshotSignature() || signature === lastDraftSnapshotSignature) {
        return;
      }
      void saveDraftNow();
    }, 500);
  }

  async function saveDraftNow() {
    if (!configHydrated || draftRestoring) {
      return;
    }
    const snapshot = deps.buildConfigSnapshot();
    const signature = snapshotSignature(snapshot);
    if (signature === deps.lastSavedSnapshotSignature() || signature === lastDraftSnapshotSignature) {
      return;
    }
    try {
      const result = await saveDraft({ config_snapshot: snapshot });
      deps.appendLog("bridge.save_desktop_draft", result);
      if (result.ok) {
        lastDraftSnapshotSignature = signature;
      }
    } catch (error) {
      deps.appendLog("bridge.save_desktop_draft.failed", error instanceof Error ? error.message : String(error));
    }
  }

  async function flushDraftSave() {
    if (draftSaveTimer !== undefined) {
      window.clearTimeout(draftSaveTimer);
      draftSaveTimer = undefined;
    }
    await saveDraftNow();
  }

  async function maybeRestoreDraft(statusValue: unknown) {
    const statusRecord = asRecord(statusValue);
    if (!statusRecord.exists || !statusRecord.is_newer_than_saved) {
      return;
    }
    const snapshot = asRecord(statusRecord.config_snapshot);
    if (Object.keys(snapshot).length === 0) {
      return;
    }
    const restore = deps.confirm
      ? await deps.confirm(L("检测到比正式配置更新的未保存草稿，是否恢复？取消将保留正式配置并丢弃草稿。", "A newer unsaved draft was found. Restore it? Cancelling keeps the saved config and discards the draft."))
      : await requestConfirm({
          cancelText: L("丢弃草稿", "Discard Draft"),
          confirmText: L("恢复草稿", "Restore Draft"),
          message: L("检测到比正式配置更新的未保存草稿，是否恢复？取消将保留正式配置并丢弃草稿。", "A newer unsaved draft was found. Restore it? Cancelling keeps the saved config and discards the draft."),
          title: L("恢复未保存草稿", "Restore Unsaved Draft"),
          tone: "primary",
        });
    if (!restore) {
      const discarded = await discardDraft();
      deps.appendLog("bridge.discard_desktop_draft", discarded);
      if (discarded.ok) {
        lastDraftSnapshotSignature = "";
      }
      return;
    }
    draftRestoring = true;
    deps.applyConfigSnapshot(normalizeConfigSnapshot(snapshot));
    draftRestoring = false;
    lastDraftSnapshotSignature = deps.currentSnapshotSignature();
    deps.pushActivity(L("草稿已恢复", "Draft Restored"), L("已恢复上次未保存的桌面配置草稿。", "Restored your unsaved configuration draft."));
    deps.showToast(L("已恢复未保存草稿", "Unsaved draft restored"), "success");
  }

  function clearDraftTimerAfterConfigSave() {
    if (draftSaveTimer !== undefined) {
      window.clearTimeout(draftSaveTimer);
      draftSaveTimer = undefined;
    }
  }

  function resetLastDraftSnapshotSignature() {
    lastDraftSnapshotSignature = "";
  }

  function cancelDraftTimer() {
    if (draftSaveTimer !== undefined) {
      window.clearTimeout(draftSaveTimer);
    }
  }

  return {
    scheduleDraftSave,
    flushDraftSave,
    maybeRestoreDraft,
    clearDraftTimerAfterConfigSave,
    resetLastDraftSnapshotSignature,
    cancelDraftTimer,
    configHydrated: () => configHydrated,
    draftRestoring: () => draftRestoring,
    markConfigHydrated: () => {
      configHydrated = true;
    },
    lastDraftSnapshotSignature: () => lastDraftSnapshotSignature,
  };
}
