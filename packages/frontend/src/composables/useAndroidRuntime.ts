// Android 运行时状态：电池优化 / 通知权限 / 通知栏保活。
// 从 App.vue 原样迁出；restoreAndroidRuntimeState 因耦合任务恢复编排仍留在 App。
import { ref } from "vue";
import { checkBatteryOptimization, checkKeepAliveStatus, checkNotificationPermission, openBatteryOptimizationSettings, openNotificationSettings, requestNotificationPermission, setKeepAliveEnabled, type AndroidBatteryStatus, type AndroidKeepAliveStatus, type AndroidNotificationPermissionStatus } from "../lib/bridge";
import type { ToastTone } from "../lib/app/types";
import { L } from "../lib/i18n";

export interface AndroidRuntimeDeps {
  appendLog: (event: string, payload: unknown) => void;
  isAndroidApp: () => boolean;
  showToast: (message: string, tone?: ToastTone) => void;
}

export function useAndroidRuntime(deps: AndroidRuntimeDeps) {
  const androidBatteryStatus = ref<AndroidBatteryStatus | null>(null);
  const androidKeepAliveStatus = ref<AndroidKeepAliveStatus | null>(null);
  const androidNotificationStatus = ref<AndroidNotificationPermissionStatus | null>(null);
  let androidNotificationSettingsRefreshPending = false;
  let androidNotificationSettingsRefreshInFlight = false;
  let batteryRequestSeq = 0;
  let notificationRequestSeq = 0;
  let keepAliveRequestSeq = 0;

  async function refreshAndroidBatteryStatus() {
    if (!deps.isAndroidApp()) {
      batteryRequestSeq += 1;
      androidBatteryStatus.value = null;
      return;
    }
    const seq = ++batteryRequestSeq;
    try {
      const result = await checkBatteryOptimization();
      deps.appendLog("bridge.check_battery_optimization", result);
      if (seq === batteryRequestSeq && result.ok && result.data) {
        androidBatteryStatus.value = result.data;
      }
    } catch (error) {
      deps.appendLog("bridge.check_battery_optimization.failed", error instanceof Error ? error.message : String(error));
    }
  }

  async function refreshAndroidNotificationStatus() {
    if (!deps.isAndroidApp()) {
      notificationRequestSeq += 1;
      androidNotificationStatus.value = null;
      return;
    }
    const seq = ++notificationRequestSeq;
    try {
      const result = await checkNotificationPermission();
      deps.appendLog("bridge.check_notification_permission", result);
      if (seq === notificationRequestSeq && result.ok && result.data) {
        androidNotificationStatus.value = result.data;
      }
    } catch (error) {
      deps.appendLog("bridge.check_notification_permission.failed", error instanceof Error ? error.message : String(error));
    }
  }

  async function refreshAndroidKeepAliveStatus() {
    if (!deps.isAndroidApp()) {
      keepAliveRequestSeq += 1;
      androidKeepAliveStatus.value = null;
      return;
    }
    const seq = ++keepAliveRequestSeq;
    try {
      const result = await checkKeepAliveStatus();
      deps.appendLog("bridge.check_keep_alive_status", result);
      if (seq === keepAliveRequestSeq && result.ok && result.data) {
        androidKeepAliveStatus.value = result.data;
      }
    } catch (error) {
      deps.appendLog("bridge.check_keep_alive_status.failed", error instanceof Error ? error.message : String(error));
    }
  }

  async function refreshAndroidNotificationStatusAfterSettingsReturn() {
    if (!androidNotificationSettingsRefreshPending || androidNotificationSettingsRefreshInFlight || !deps.isAndroidApp()) {
      return;
    }
    if (typeof document !== "undefined" && document.visibilityState === "hidden") {
      return;
    }
    androidNotificationSettingsRefreshPending = false;
    androidNotificationSettingsRefreshInFlight = true;
    try {
      await refreshAndroidNotificationStatus();
      await refreshAndroidKeepAliveStatus();
    } finally {
      androidNotificationSettingsRefreshInFlight = false;
    }
  }

  function handleAndroidNotificationVisibilityChange() {
    if (document.visibilityState === "visible") {
      void refreshAndroidNotificationStatusAfterSettingsReturn();
    }
  }

  function handleAndroidNotificationWindowFocus() {
    void refreshAndroidNotificationStatusAfterSettingsReturn();
  }

  async function requestBatteryOptimizationExemption(mode: "request" | "settings" | "details" = "request") {
    try {
      const result = await openBatteryOptimizationSettings(mode);
      deps.appendLog("bridge.open_battery_optimization_settings", result);
      if (!result.ok) {
        deps.showToast(result.message || L("打开省电策略设置失败", "Failed to open battery settings"), "error");
        return;
      }
      deps.showToast(mode === "request" ? L("已打开系统电池优化豁免页", "Opened battery optimization prompt") : L("已打开电池与后台运行相关设置", "Opened battery & background settings"), "info");
      await refreshAndroidBatteryStatus();
    } catch (error) {
      deps.showToast(error instanceof Error ? error.message : L("打开省电策略设置失败", "Failed to open battery settings"), "error");
    }
  }

  async function requestAndroidNotificationPermission() {
    const seq = ++notificationRequestSeq;
    try {
      const result = await requestNotificationPermission();
      deps.appendLog("bridge.request_notification_permission", result);
      if (seq === notificationRequestSeq && result.data) {
        androidNotificationStatus.value = result.data;
      }
      deps.showToast(result.message || (result.ok ? L("通知权限已允许", "Notification permission granted") : L("通知权限未允许", "Notification permission denied")), result.ok ? "success" : "error");
      if (seq === notificationRequestSeq) {
        await refreshAndroidNotificationStatus();
        await refreshAndroidKeepAliveStatus();
      }
    } catch (error) {
      deps.showToast(error instanceof Error ? error.message : L("申请通知权限失败", "Failed to request notification permission"), "error");
    }
  }

  async function openAndroidNotificationSettings() {
    const seq = ++notificationRequestSeq;
    try {
      const result = await openNotificationSettings();
      deps.appendLog("bridge.open_notification_settings", result);
      if (seq === notificationRequestSeq && result.data) {
        androidNotificationStatus.value = result.data;
      }
      if (!result.ok) {
        deps.showToast(result.message || L("打开通知权限设置失败", "Failed to open notification settings"), "error");
        return;
      }
      androidNotificationSettingsRefreshPending = true;
      deps.showToast(result.message || L("已打开通知权限设置", "Opened notification settings"), "info");
    } catch (error) {
      deps.showToast(error instanceof Error ? error.message : L("打开通知权限设置失败", "Failed to open notification settings"), "error");
    }
  }

  async function toggleAndroidKeepAlive(enabled: boolean) {
    const seq = ++keepAliveRequestSeq;
    try {
      const result = await setKeepAliveEnabled(enabled);
      deps.appendLog("bridge.set_keep_alive_enabled", result);
      if (seq === keepAliveRequestSeq && result.data) {
        androidKeepAliveStatus.value = result.data;
      }
      if (!result.ok) {
        deps.showToast(result.message || L("更新通知栏保活失败", "Failed to update keep-alive service"), "error");
        return;
      }
      deps.showToast(result.message || (enabled ? L("通知栏保活已开启", "Keep-alive notification enabled") : L("通知栏保活已关闭", "Keep-alive notification disabled")), "success");
      if (seq === keepAliveRequestSeq) {
        await refreshAndroidKeepAliveStatus();
      }
    } catch (error) {
      deps.showToast(error instanceof Error ? error.message : L("更新通知栏保活失败", "Failed to update keep-alive service"), "error");
    }
  }

  return {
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
  };
}
