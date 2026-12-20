import { useViewport } from "../composables/useViewport";
import { useAndroidSelectPicker } from "../composables/useAndroidSelectPicker";
import { useDownloadSpeed } from "../composables/useDownloadSpeed";
import { useAndroidRuntime } from "../composables/useAndroidRuntime";
import type { AppRuntime } from "./appContext";

export function useAppPlatformServices(runtime: AppRuntime) {
  const { appendLog, showToast, isAndroidApp, isIOSApp, clearDownloadSpeedTraceEntries } = runtime;

  const { applyViewportPreset, desktopLayout, ensureAdaptiveViewportOnStartup, isViewportRuntimeSupported, scheduleViewportSizeRefresh, stopViewportResizeTimer, viewportAdaptiveActive, viewportSize, viewportSwitching } = useViewport({ appendLog, showToast });
  const { androidSelectPicker, chooseAndroidSelectOption, chooseDesktopSelectOption, closeAndroidSelectPicker, closeDesktopSelectPicker, desktopSelectPicker, installAndroidViewportTracking, installDesktopSelectTracking, uninstallAndroidViewportTracking, uninstallDesktopSelectTracking } = useAndroidSelectPicker({
    isAndroidApp: () => isAndroidApp.value,
    isIOSApp: () => isIOSApp.value,
  });
  const {
    activeDownloadConcurrency,
    activeDownloadEnabled,
    activeDownloadSampleIntervalMs,
    activeDownloadURL,
    activeMinDownloadMBs,
    captureDownloadSpeedTaskConfig,
    downloadSpeedRows,
    downloadSpeedState,
    ensureDownloadSpeedRowPruneTimer,
    isDownloadSpeedTaskConfigCaptured,
    resetDownloadSpeedState,
    stopDownloadSpeedRowPruneTimer,
  } = useDownloadSpeed({
    clearDownloadSpeedTraceEntries,
  });
  const {
    androidBatteryStatus,
    androidKeepAliveStatus,
    androidNotificationStatus,
    handleAndroidNotificationVisibilityChange,
    handleAndroidNotificationWindowFocus,
    openAndroidNotificationSettings,
    refreshAndroidBatteryStatus,
    refreshAndroidKeepAliveStatus,
    refreshAndroidNotificationStatus,
    requestAndroidNotificationPermission,
    requestBatteryOptimizationExemption,
    toggleAndroidKeepAlive,
  } = useAndroidRuntime({ appendLog, isAndroidApp: () => isAndroidApp.value, showToast });

  Object.assign(runtime, {
    applyViewportPreset,
    desktopLayout,
    ensureAdaptiveViewportOnStartup,
    isViewportRuntimeSupported,
    scheduleViewportSizeRefresh,
    stopViewportResizeTimer,
    viewportAdaptiveActive,
    viewportSize,
    viewportSwitching,
    androidSelectPicker,
    chooseAndroidSelectOption,
    chooseDesktopSelectOption,
    closeAndroidSelectPicker,
    closeDesktopSelectPicker,
    desktopSelectPicker,
    installAndroidViewportTracking,
    installDesktopSelectTracking,
    uninstallAndroidViewportTracking,
    uninstallDesktopSelectTracking,
    activeDownloadConcurrency,
    activeDownloadEnabled,
    activeDownloadSampleIntervalMs,
    activeDownloadURL,
    activeMinDownloadMBs,
    captureDownloadSpeedTaskConfig,
    downloadSpeedRows,
    downloadSpeedState,
    ensureDownloadSpeedRowPruneTimer,
    isDownloadSpeedTaskConfigCaptured,
    resetDownloadSpeedState,
    stopDownloadSpeedRowPruneTimer,
    androidBatteryStatus,
    androidKeepAliveStatus,
    androidNotificationStatus,
    handleAndroidNotificationVisibilityChange,
    handleAndroidNotificationWindowFocus,
    openAndroidNotificationSettings,
    refreshAndroidBatteryStatus,
    refreshAndroidKeepAliveStatus,
    refreshAndroidNotificationStatus,
    requestAndroidNotificationPermission,
    requestBatteryOptimizationExemption,
    toggleAndroidKeepAlive,
  });
}
