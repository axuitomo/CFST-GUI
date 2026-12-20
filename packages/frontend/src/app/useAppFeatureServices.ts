import { SOURCE_INTERACTION_AUTO_SAVE_DELAY_MS, useSourceAutoSave } from "../composables/useSourceAutoSave";
import { useSources } from "../composables/useSources";
import { useSourceProfiles } from "../composables/useSourceProfiles";
import { useConfigPersistence } from "../composables/useConfigPersistence";
import { useStorageHealth } from "../composables/useStorageHealth";
import { useColoDictionary } from "../composables/useColoDictionary";
import { useScheduler } from "../composables/useScheduler";
import { useFileExport } from "../composables/useFileExport";
import { useWebDAV } from "../composables/useWebDAV";
import type { AppRuntime } from "./appContext";

export function useAppFeatureServices(runtime: AppRuntime) {
  const { settings, selectedView, configPath, loading, probeWarnings, appendLog, showToast, setStatus, pushActivity, commandDiagnosticPayload, buildConfigSnapshot, applyNavigation, applyDNSProvidersFromSnapshot, hasActiveTask, task, isDownloadSpeedTaskConfigCaptured, captureDownloadSpeedTaskConfig } = runtime;

  const sourcesApi = useSources({
    appendLog,
    showToast,
    autoDetectSourceName: () => settings.sourceAutoDetectName,
    buildConfigSnapshot,
    commandDiagnosticPayload,
    currentSourceProfileSignature: () => sourceProfilesApi.currentSourceProfileSignature(),
    activeSourceProfileSourceSignature: () => sourceProfilesApi.activeSourceProfileSourceSignature(),
    onSourceMutated: (reason) => scheduleSourceAutoSave(reason, SOURCE_INTERACTION_AUTO_SAVE_DELAY_MS),
  });
  const {
    sources,
    sourceGroupIPMode,
    sourceGroupColoFilter,
    sourceGroupColoFilterMode,
    sourcePreviewStates,
    sourcePreviewErrors,
    sourceRequestStates,
    sourcePayloads,
    preparedSources,
    noSources,
    pendingEmptySourceIds,
    isUnpersistedEmptySource,
    clearAllPendingEmptySources,
    addSource,
    setSourceGroupIPMode,
    setSourceGroupColoFilter,
    setSourceGroupColoFilterMode,
    removeSource,
    refreshDroppedSources,
    applyDetectedSourceName,
    syncDetectedSourceName,
    markSourceNameEdited,
    applySourceStatuses,
    inspectSource,
    currentSourceSignature,
    markSourceSaveBaselines,
    sourcePageHasUnsavedChanges,
  } = sourcesApi;
  const sourceProfilesApi = useSourceProfiles({
    sources,
    sourceGroupIPMode,
    sourceGroupColoFilter,
    sourceGroupColoFilterMode,
    sourcePayloads: () => sourcePayloads.value,
    currentSourceSignature,
    sourcePageHasUnsavedChanges,
    autoSaveSourcePage: (reason) => sourceAutoSaveApi.autoSaveSourcePage(reason),
    selectedView: () => selectedView.value,
    configPath,
    appendLog,
    showToast,
    markSourceSaveBaselines,
    setLastSavedSourceProfileSignature: sourcesApi.setLastSavedSourceProfileSignature,
    syncSavedSnapshotSignature: () => setLastSavedSnapshotSignature(currentSnapshotSignature()),
    cancelScheduledSourceAutoSave: () => sourceAutoSaveApi.cancelScheduledSourceAutoSave(),
    clearPendingEmptySources: clearAllPendingEmptySources,
    isUnpersistedEmptySource,
  });
  const { sourceProfiles, applySourceProfileStore, saveCurrentSourceProfile, copyCurrentSourceProfile, shareSourceProfile, importSharedSourceGroup, updateActiveSourceProfile, updateActiveSourceProfileQuietly, switchToSourceProfile, removeSourceProfile } = sourceProfilesApi;
  const sourceAutoSaveApi = useSourceAutoSave({
    persistConfig: (options) => configPersistenceApi.persistConfig(options),
    currentSourceSignature,
    currentSourceProfileSignature: sourceProfilesApi.currentSourceProfileSignature,
    activeSourceProfileSourceSignature: sourceProfilesApi.activeSourceProfileSourceSignature,
    sourcePageHasUnsavedChanges,
    lastSavedSourceSignature: sourcesApi.lastSavedSourceSignature,
    lastSavedSourceProfileSignature: sourcesApi.lastSavedSourceProfileSignature,
    markSourceSaveBaselines,
    updateActiveSourceProfile,
    updateActiveSourceProfileQuietly,
    configHydrated: () => configPersistenceApi.configHydrated(),
    draftRestoring: () => configPersistenceApi.draftRestoring(),
    appendLog,
    showToast,
    markPending: () => {
      if (saveState.value !== "saving") {
        markSaveState("pending");
      }
    },
    markSaving: () => {
      if (saveState.value !== "saving") {
        markSaveState("saving");
      }
    },
    markSaved: () => {
      if (saveState.value === "saving") {
        markSaveState("saved");
      }
    },
    markError: () => {
      if (saveState.value === "saving") {
        markSaveState("error");
      }
    },
    markIdle: () => {
      if (saveState.value === "pending") {
        markSaveState("idle");
      }
    },
  });
  const { autoSaveSourcePage, cancelScheduledSourceAutoSave, saveSourcePageBeforeLeave, scheduleSourceAutoSave } = sourceAutoSaveApi;
  const storageHealthApi = useStorageHealth({ appendLog, showToast, setStatus, commandDiagnosticPayload });
  const { storageStatus, applyStorageStatus, statusDetailWithStorage, checkCurrentStorageHealth, openStorageDirectory } = storageHealthApi;
  const coloDictionaryApi = useColoDictionary({ appendLog, showToast, setStatus });
  const { coloDictionaryStatus, coloDictionaryProcessing, coloDictionaryUpdating, refreshColoDictionaryStatus, refreshColoDictionary, processLocalColoDictionary } = coloDictionaryApi;
  const schedulerApi = useScheduler({ settings, appendLog, showToast, pushActivity, flushDraftSave: () => configPersistenceApi.flushDraftSave(), persistCurrentConfig: (options) => configPersistenceApi.persistCurrentConfig(options) });
  const { schedulerStatus, runningCanaryLevel, refreshSchedulerStatus, handleSchedulerDailyTimesBlur, runCanaryLevel } = schedulerApi;
  const configPersistenceApi = useConfigPersistence({
    settings,
    loading,
    probeWarnings,
    configPath,
    sources,
    sourceGroupIPMode,
    buildConfigSnapshot,
    currentSourceSignature,
    markSourceSaveBaselines,
    applySourceProfileStore,
    applyStorageStatus,
    refreshSchedulerStatus,
    applyDNSProvidersFromSnapshot,
    isTaskActive: () => task.active,
    hasActiveTask: () => hasActiveTask.value,
    isDownloadSpeedTaskConfigCaptured,
    captureDownloadSpeedTaskConfig,
    appendLog,
    showToast,
    pushActivity,
    setStatus,
    applyNavigation,
    isUnpersistedEmptySource,
  });
  const { applyConfigSnapshot, autoSaveSettings, cancelPersistenceTimers, currentSnapshotSignature, flushDraftSave, flushPendingSettingsSave, markSaveState, maybeRestoreDraft, saveState, scheduleDraftSave, markConfigHydrated, setLastSavedSnapshotSignature, lastSavedSnapshotSignature, lastDraftSnapshotSignature } =
    configPersistenceApi;
  const fileExportApi = useFileExport({ settings, sources, configPath, storageStatus, isAndroidApp: () => runtime.isAndroidApp.value, buildConfigSnapshot, applyConfigSnapshot, applySourceProfileStore, markSourceSaveBaselines, applyStorageStatus, applyNavigation, appendLog, showToast, setStatus });
  const { selectSourceFile, selectExportTarget, importConfigFromFile, exportCurrentDebugLog, exportCurrentDiagnosticPackage, openCurrentLogDirectory, exportConfigToFile } = fileExportApi;
  const webdavApi = useWebDAV({ settings, buildConfigSnapshot, applyImportedConfigData: fileExportApi.applyImportedConfigData, applyNavigation, appendLog, showToast });
  const { testWebDAVSettings, backupToWebDAV, restoreFromWebDAV } = webdavApi;

  function handleAddSource(kind: Parameters<typeof addSource>[0]) {
    addSource(kind);
  }

  function handleRemoveSource(sourceId: string) {
    const { wasPendingEmpty } = removeSource(sourceId);
    if (!wasPendingEmpty) {
      scheduleSourceAutoSave("remove_source", SOURCE_INTERACTION_AUTO_SAVE_DELAY_MS);
    }
  }

  function handleGroupModeChange(mode: Parameters<typeof setSourceGroupIPMode>[0]) {
    setSourceGroupIPMode(mode);
    scheduleSourceAutoSave("group_mode", SOURCE_INTERACTION_AUTO_SAVE_DELAY_MS);
  }

  function handleGroupColoFilterChange(filter: string) {
    setSourceGroupColoFilter(filter);
    scheduleSourceAutoSave("group_colo_filter");
  }

  function handleGroupColoFilterModeChange(mode: Parameters<typeof setSourceGroupColoFilterMode>[0]) {
    setSourceGroupColoFilterMode(mode);
    scheduleSourceAutoSave("group_colo_mode", SOURCE_INTERACTION_AUTO_SAVE_DELAY_MS);
  }

  function handleBeforeUnload(event: BeforeUnloadEvent) {
    cancelScheduledSourceAutoSave();
    void autoSaveSettings("beforeunload");
    void autoSaveSourcePage("beforeunload");
    void flushDraftSave();
    if (currentSnapshotSignature() !== lastSavedSnapshotSignature() && currentSnapshotSignature() !== lastDraftSnapshotSignature()) {
      event.preventDefault();
      event.returnValue = "";
    }
  }

  Object.assign(runtime, {
    sources,
    sourceGroupIPMode,
    sourceGroupColoFilter,
    sourceGroupColoFilterMode,
    sourcePreviewStates,
    sourcePreviewErrors,
    sourceRequestStates,
    sourcePayloads,
    preparedSources,
    noSources,
    pendingEmptySourceIds,
    isUnpersistedEmptySource,
    clearAllPendingEmptySources,
    addSource,
    setSourceGroupIPMode,
    setSourceGroupColoFilter,
    setSourceGroupColoFilterMode,
    removeSource,
    refreshDroppedSources,
    applyDetectedSourceName,
    syncDetectedSourceName,
    markSourceNameEdited,
    applySourceStatuses,
    inspectSource,
    currentSourceSignature,
    markSourceSaveBaselines,
    sourcePageHasUnsavedChanges,
    sourceProfiles,
    applySourceProfileStore,
    saveCurrentSourceProfile,
    copyCurrentSourceProfile,
    shareSourceProfile,
    importSharedSourceGroup,
    updateActiveSourceProfile,
    updateActiveSourceProfileQuietly,
    switchToSourceProfile,
    removeSourceProfile,
    autoSaveSourcePage,
    cancelScheduledSourceAutoSave,
    saveSourcePageBeforeLeave,
    scheduleSourceAutoSave,
    storageStatus,
    applyStorageStatus,
    statusDetailWithStorage,
    checkCurrentStorageHealth,
    openStorageDirectory,
    coloDictionaryStatus,
    coloDictionaryProcessing,
    coloDictionaryUpdating,
    refreshColoDictionaryStatus,
    refreshColoDictionary,
    processLocalColoDictionary,
    schedulerStatus,
    runningCanaryLevel,
    refreshSchedulerStatus,
    handleSchedulerDailyTimesBlur,
    runCanaryLevel,
    configPersistenceApi,
    applyConfigSnapshot,
    autoSaveSettings,
    cancelPersistenceTimers,
    currentSnapshotSignature,
    flushDraftSave,
    flushPendingSettingsSave,
    markSaveState,
    maybeRestoreDraft,
    saveState,
    scheduleDraftSave,
    markConfigHydrated,
    setLastSavedSnapshotSignature,
    lastSavedSnapshotSignature,
    lastDraftSnapshotSignature,
    fileExportApi,
    selectSourceFile,
    selectExportTarget,
    importConfigFromFile,
    exportCurrentDebugLog,
    exportCurrentDiagnosticPackage,
    openCurrentLogDirectory,
    exportConfigToFile,
    testWebDAVSettings,
    backupToWebDAV,
    restoreFromWebDAV,
    handleAddSource,
    handleRemoveSource,
    handleGroupModeChange,
    handleGroupColoFilterChange,
    handleGroupColoFilterModeChange,
    handleBeforeUnload,
  });
}
