// 配置持久化编排（重构计划 §4.2）：保存/草稿/自动保存/签名基线。
// 从 App.vue 原样迁出；跨域回调与共享 ref 经 deps 注入。
import type { Ref } from "vue";
import type { ConfigSnapshot, TaskTone } from "../lib/bridge";
import { createSettingsAutoSaver } from "../lib/config/settingsAutoSave";
import { applyConfigSnapshotFrom } from "../lib/config/snapshotApply";
import { snapshotSignature } from "../lib/config/snapshotBuild";
import type { buildConfigSnapshot as buildConfigSnapshotFrom } from "../lib/config/snapshotBuild";
import type { SettingsForm } from "../lib/config/settingsForm";
import type { SourceDraft } from "./useSources";
import type { SourceGroupIPMode } from "../lib/sources/groups";
import type { ToastTone, ViewName } from "../lib/app/types";
import { createConfigDraftPersistence } from "./configDraftPersistence";
import { createConfigSavePersistence } from "./configSavePersistence";

export type { PersistConfigOptions } from "./configSavePersistence";

export interface ConfigPersistenceDeps {
  settings: SettingsForm;
  loading: Ref<boolean>;
  probeWarnings: Ref<string[]>;
  configPath: Ref<string>;
  sources: Ref<SourceDraft[]>;
  sourceGroupIPMode: Ref<SourceGroupIPMode>;
  buildConfigSnapshot: () => ReturnType<typeof buildConfigSnapshotFrom>;
  currentSourceSignature: () => string;
  markSourceSaveBaselines: () => void;
  applySourceProfileStore: (value: unknown, options?: { keepGroupColoFilter?: boolean }) => void;
  applyStorageStatus: (value: unknown) => void;
  refreshSchedulerStatus: () => Promise<void>;
  applyDNSProvidersFromSnapshot: (normalized: ConfigSnapshot) => void;
  isTaskActive: () => boolean;
  hasActiveTask: () => boolean;
  isDownloadSpeedTaskConfigCaptured: () => boolean;
  captureDownloadSpeedTaskConfig: (snapshot: ConfigSnapshot) => void;
  appendLog: (event: string, payload: unknown) => void;
  showToast: (message: string, tone?: ToastTone) => void;
  pushActivity: (title: string, detail: string) => void;
  setStatus: (next: { title: string; detail: string; tone: TaskTone }) => void;
  applyNavigation: (view: ViewName) => void;
  confirm?: (message: string) => Promise<boolean>;
  isUnpersistedEmptySource?: (source: SourceDraft) => boolean;
}

export function useConfigPersistence(deps: ConfigPersistenceDeps) {
  const { settings, loading, probeWarnings, configPath, sources, sourceGroupIPMode, buildConfigSnapshot, currentSourceSignature, markSourceSaveBaselines, applySourceProfileStore, applyStorageStatus, refreshSchedulerStatus, appendLog, showToast, pushActivity, setStatus, applyNavigation } = deps;
  let lastSavedSnapshotSignature = "";
  let lastSettingsAutoSaveSkippedSignature = "";

  function applyConfigSnapshot(snapshot: ConfigSnapshot) {
    applyConfigSnapshotFrom(snapshot, {
      settings,
      sourceGroupIPMode,
      sources,
      applyDNSProvidersFromSnapshot: deps.applyDNSProvidersFromSnapshot,
      isTaskActive: deps.isTaskActive,
      isDownloadSpeedTaskConfigCaptured: deps.isDownloadSpeedTaskConfigCaptured,
      captureDownloadSpeedTaskConfig: deps.captureDownloadSpeedTaskConfig,
    });
  }

  function currentSnapshotSignature() {
    return snapshotSignature(buildConfigSnapshot());
  }

  const draftPersistence = createConfigDraftPersistence({
    appendLog,
    applyConfigSnapshot,
    buildConfigSnapshot,
    confirm: deps.confirm ? (message) => deps.confirm?.(message) ?? Promise.resolve(false) : undefined,
    currentSnapshotSignature,
    hasActiveTask: () => deps.hasActiveTask(),
    lastSavedSnapshotSignature: () => lastSavedSnapshotSignature,
    pushActivity,
    showToast,
  });

  const savePersistence = createConfigSavePersistence({
    appendLog,
    applyConfigSnapshot,
    applyNavigation,
    applySourceProfileStore,
    applyStorageStatus,
    buildConfigSnapshot,
    clearDraftTimerAfterSave: draftPersistence.clearDraftTimerAfterConfigSave,
    configPath,
    currentSourceSignature,
    getLastSavedSnapshotSignature: () => lastSavedSnapshotSignature,
    isUnpersistedEmptySource: deps.isUnpersistedEmptySource ? (source) => Boolean(deps.isUnpersistedEmptySource?.(source)) : undefined,
    loading,
    markSourceSaveBaselines,
    probeWarnings,
    pushActivity,
    refreshSchedulerStatus,
    resetLastDraftSnapshotSignature: draftPersistence.resetLastDraftSnapshotSignature,
    setLastSavedSnapshotSignature: (signature) => {
      lastSavedSnapshotSignature = signature;
    },
    setStatus,
    settings,
    showToast,
    sources,
  });

  const settingsAutoSaver = createSettingsAutoSaver(() => {
    void runAutoSaveSettings("interaction");
  });

  async function autoSaveSettings(reason: string) {
    if (reason === "interaction") {
      settingsAutoSaver.schedule(reason);
      return true;
    }
    settingsAutoSaver.takePending();
    return runAutoSaveSettings(reason);
  }

  async function runAutoSaveSettings(reason: string) {
    if (!draftPersistence.configHydrated() || draftPersistence.draftRestoring()) {
      return true;
    }
    while (currentSnapshotSignature() !== lastSavedSnapshotSignature) {
      const saved = await savePersistence.persistConfig({
        redirectOnMaskedToken: false,
        silentFailure: true,
        silentMaskedToken: true,
        silentSuccess: true,
        skipIfUnchanged: true,
      });
      if (!saved) {
        const skippedSignature = currentSnapshotSignature();
        if (skippedSignature !== lastSettingsAutoSaveSkippedSignature) {
          appendLog("settings.auto_save.skipped", { reason });
          lastSettingsAutoSaveSkippedSignature = skippedSignature;
        }
        return false;
      }
    }
    lastSettingsAutoSaveSkippedSignature = "";
    return true;
  }

  // Android WebView 未必触发 beforeunload，挂起的合并保存要在 pagehide/隐藏时补发。
  function flushPendingSettingsSave() {
    if (settingsAutoSaver.takePending()) void runAutoSaveSettings("pagehide");
  }

  function cancelPersistenceTimers() {
    savePersistence.cancelSaveStateTimer();
    draftPersistence.cancelDraftTimer();
  }

  return {
    applyConfigSnapshot,
    autoSaveSettings,
    cancelPersistenceTimers,
    currentSnapshotSignature,
    flushDraftSave: draftPersistence.flushDraftSave,
    flushPendingSettingsSave,
    markSaveState: savePersistence.markSaveState,
    maybeRestoreDraft: draftPersistence.maybeRestoreDraft,
    persistConfig: savePersistence.persistConfig,
    persistCurrentConfig: savePersistence.persistCurrentConfig,
    saveState: savePersistence.saveState,
    scheduleDraftSave: draftPersistence.scheduleDraftSave,
    configHydrated: draftPersistence.configHydrated,
    draftRestoring: draftPersistence.draftRestoring,
    markConfigHydrated: draftPersistence.markConfigHydrated,
    lastSavedSnapshotSignature: () => lastSavedSnapshotSignature,
    lastDraftSnapshotSignature: draftPersistence.lastDraftSnapshotSignature,
    setLastSavedSnapshotSignature: (signature: string) => {
      lastSavedSnapshotSignature = signature;
    },
  };
}
