import { computed, onBeforeUnmount, watch } from "vue";

import { setAndroidBackIntercept, setNativeIdleTimerDisabled, setNativeLanguage, setWebUITokenPromptHandler } from "../lib/bridge";
import { applyLanguagePreference, currentLocale } from "../lib/i18n";
import { androidBackLayerVersion, canInterceptAndroidBack as canInterceptAndroidBackState, dispatchAndroidBack, installAndroidBackBridge } from "../composables/useAndroidBackHandler";
import { useStartupSync } from "../composables/useStartupSync";
import { dnsViewImport, resultsViewImport, settingsViewImport, sourcesViewImport } from "./appViewComponents";
import type { AppRuntime } from "./appContext";

export function useAppLifecycle(runtime: AppRuntime) {
  const {
    settings,
    sources,
    sourceGroupIPMode,
    sourceGroupColoFilter,
    sourceGroupColoFilterMode,
    selectedView,
    androidSelectPicker,
    isAndroidApp,
    isIOSApp,
    applyThemeMode,
    scheduleDraftSave,
    applyNavigation,
    navigateTo,
    closeAndroidSelectPicker,
    uninstallAndroidViewportTracking,
    uninstallDesktopSelectTracking,
    installAndroidViewportTracking,
    installDesktopSelectTracking,
    task,
    clearCurrentTaskResultWorkspace,
    refreshResultDisplayNow,
    resultTimeRange,
    resultRows,
    taskSnapshot,
    summary,
    refreshTaskData,
    refreshResultHistory,
    loading,
    probeWarnings,
    configPath,
    appInfo,
    status,
    startupSyncing,
    taskSessionState,
    hasActiveTask,
    taskActionInFlight,
    finishTaskAction,
    activityFeed,
    pushActivity,
    showToast,
    setStatus,
    appendLog,
    commandDiagnosticPayload,
    applyTaskSnapshot,
    reconcileTaskData,
    summarizeFailureSummary,
    applyProbeEvent,
    handleBeforeUnload,
    refreshAppInfo,
    applyStorageStatus,
    statusDetailWithStorage,
    storageStatus,
    applyConfigSnapshot,
    maybeRestoreDraft,
    markConfigHydrated,
    setLastSavedSnapshotSignature,
    currentSnapshotSignature,
    flushPendingSettingsSave,
    cancelPersistenceTimers,
    flushDraftSave,
    applySourceProfileStore,
    markSourceSaveBaselines,
    refreshDroppedSources,
    updateHistory,
    hydrateResultPushSettings,
    migrateResultHistory,
    androidBatteryStatus,
    androidKeepAliveStatus,
    refreshAndroidBatteryStatus,
    refreshAndroidNotificationStatus,
    refreshAndroidKeepAliveStatus,
    handleAndroidNotificationWindowFocus,
    handleAndroidNotificationVisibilityChange,
    refreshColoDictionaryStatus,
    refreshSchedulerStatus,
    ensureAdaptiveViewportOnStartup,
    scheduleViewportSizeRefresh,
    stopViewportResizeTimer,
    installThemeTracking,
    detachThemeMediaListener,
    stopThemeRefreshTimer,
    stopDownloadSpeedRowPruneTimer,
    autoCheckForUpdatesOnStartup,
  } = runtime;

  watch(
    () => settings.language,
    (mode) => {
      applyLanguagePreference(mode);
    },
    { immediate: true },
  );

  watch(
    currentLocale,
    (locale) => {
      void setNativeLanguage(locale);
    },
    { immediate: true },
  );

  watch(
    () => [settings.themeMode, settings.themeLightStart, settings.themeDarkStart],
    () => {
      applyThemeMode();
    },
  );

  watch(
    [settings, sources, sourceGroupIPMode, sourceGroupColoFilter, sourceGroupColoFilterMode],
    () => {
      scheduleDraftSave();
    },
    { deep: true },
  );

  let uninstallAndroidBackBridge: (() => void) | null = null;

  const canInterceptAndroidBack = computed(() => {
    if (!isAndroidApp.value) {
      return false;
    }
    void androidBackLayerVersion.value;
    return canInterceptAndroidBackState({
      activeView: selectedView.value,
      selectPickerOpen: androidSelectPicker.open,
    });
  });

  watch(
    canInterceptAndroidBack,
    (enabled) => {
      if (!isAndroidApp.value) {
        return;
      }
      void setAndroidBackIntercept(enabled);
    },
    { immediate: true },
  );

  watch(
    [isAndroidApp, isIOSApp],
    ([android, ios]) => {
      const mobileNative = android || ios;
      if (!mobileNative) {
        uninstallAndroidViewportTracking();
        uninstallAndroidBackBridge?.();
        uninstallAndroidBackBridge = null;
        installDesktopSelectTracking();
        return;
      }
      uninstallDesktopSelectTracking();
      installAndroidViewportTracking();
      if (!android) {
        uninstallAndroidBackBridge?.();
        uninstallAndroidBackBridge = null;
        return;
      }
      void setAndroidBackIntercept(canInterceptAndroidBack.value);
      if (!uninstallAndroidBackBridge) {
        uninstallAndroidBackBridge = installAndroidBackBridge(() =>
          dispatchAndroidBack({
            activeView: selectedView.value,
            selectPickerOpen: androidSelectPicker.open,
            closeSelectPicker: closeAndroidSelectPicker,
            fallbackToDashboard: () => {
              void navigateTo("dashboard");
            },
          }),
        );
      }
    },
    { immediate: true },
  );

  watch(
    [() => task.active, isAndroidApp, isIOSApp],
    ([active, android, ios]) => {
      if (!android && !ios) {
        return;
      }
      void setNativeIdleTimerDisabled(active);
    },
    { immediate: true },
  );

  onBeforeUnmount(() => {
    setWebUITokenPromptHandler(null);
    uninstallDesktopSelectTracking();
    uninstallAndroidBackBridge?.();
    uninstallAndroidBackBridge = null;
    if (isAndroidApp.value || isIOSApp.value) {
      void setNativeIdleTimerDisabled(false);
    }
  });

  watch(
    () => settings.hideDnsView,
    (hidden) => {
      if (hidden && selectedView.value === "dns") {
        applyNavigation("dashboard");
      }
    },
  );

  watch(selectedView, (view, previousView) => {
    if (previousView === "results" && view !== "results") {
      clearCurrentTaskResultWorkspace({ preserveSnapshot: true });
    }
    if (view === "results") {
      refreshResultDisplayNow();
      const activeTaskId = task.taskId.trim() || taskSnapshot.value?.task_id?.trim() || "";
      const needsCurrentRows = resultTimeRange.value === "current" || task.active || summary.passed > 0 || summary.exported > 0;
      if (previousView && previousView !== "results" && resultRows.value.length === 0 && needsCurrentRows && (activeTaskId || task.exportPath.trim())) {
        void refreshTaskData(activeTaskId);
      }
      if (resultTimeRange.value !== "current") {
        void refreshResultHistory();
      }
    }
  });

  const { startupTimedOut, retryStartupSync } = useStartupSync({
    loading,
    probeWarnings,
    configPath,
    appInfo,
    status,
    summary,
    task,
    taskSnapshot,
    startupSyncing,
    taskSessionState,
    hasActiveTask,
    isTaskActionInFlight: () => taskActionInFlight.value,
    finishTaskAction,
    activityFeed,
    pushActivity,
    showToast,
    navigateTo,
    setStatus,
    appendLog,
    commandDiagnosticPayload,
    applyTaskSnapshot,
    refreshTaskData,
    reconcileTaskData,
    summarizeFailureSummary,
    applyProbeEvent,
    handleBeforeUnload,
    prefetchViews: () => {
      void Promise.all([resultsViewImport(), sourcesViewImport(), settingsViewImport(), dnsViewImport()]);
    },
    refreshAppInfo,
    applyStorageStatus,
    statusDetailWithStorage,
    storageStatus,
    applyConfigSnapshot,
    maybeRestoreDraft,
    markConfigHydrated,
    setLastSavedSnapshotSignature,
    currentSnapshotSignature,
    flushPendingSettingsSave,
    cancelPersistenceTimers,
    flushDraftSave,
    applySourceProfileStore,
    markSourceSaveBaselines,
    refreshDroppedSources,
    updateHistory,
    hydrateResultPushSettings,
    migrateResultHistory,
    androidBatteryStatus,
    androidKeepAliveStatus,
    refreshAndroidBatteryStatus,
    refreshAndroidNotificationStatus,
    refreshAndroidKeepAliveStatus,
    handleAndroidNotificationWindowFocus,
    handleAndroidNotificationVisibilityChange,
    refreshColoDictionaryStatus,
    refreshSchedulerStatus,
    ensureAdaptiveViewportOnStartup,
    scheduleViewportSizeRefresh,
    stopViewportResizeTimer,
    uninstallAndroidViewportTracking,
    installThemeTracking,
    detachThemeMediaListener,
    stopThemeRefreshTimer,
    stopDownloadSpeedRowPruneTimer,
    autoCheckForUpdatesOnStartup,
  });

  Object.assign(runtime, { startupTimedOut, retryStartupSync });
}
