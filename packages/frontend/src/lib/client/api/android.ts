import { getPlatformAdapter } from "../../adapters/registry";
import { commandResult } from "../../bridge/command";
import type { AndroidBatteryStatus, AndroidKeepAliveStatus, AndroidNotificationPermissionStatus, AndroidRuntimeStatus } from "../../bridge/types";
import { L } from "../../i18n";

async function invokeAndroidCommand<T>(method: string, args: unknown[] | null, code: string, unsupportedMessage: string, nonAndroidMessage = L("当前不是 Android 原生运行环境。", "Not running in an Android native environment.")) {
  const nativeCapabilities = getPlatformAdapter().native;
  if (!nativeCapabilities) {
    return commandResult<T | null>(code, null, { message: nonAndroidMessage, ok: false });
  }
  return nativeCapabilities.invokeCommand<T>(method, args, code, unsupportedMessage);
}

export async function getAndroidRuntimeStatus() {
  return invokeAndroidCommand<AndroidRuntimeStatus>("GetAndroidRuntimeStatus", null, "ANDROID_RUNTIME_UNSUPPORTED", L("当前环境不支持 Android 运行时状态查询。", "Android runtime status query is not supported here."));
}

export async function checkBatteryOptimization() {
  return invokeAndroidCommand<AndroidBatteryStatus>("CheckBatteryOptimization", [{}], "ANDROID_BATTERY_UNSUPPORTED", L("当前环境不支持省电策略检测。", "Battery optimization check is not supported here."));
}

export async function checkKeepAliveStatus() {
  return invokeAndroidCommand<AndroidKeepAliveStatus>("CheckKeepAliveStatus", [{}], "ANDROID_KEEP_ALIVE_UNSUPPORTED", L("当前环境不支持通知栏保活状态检测。", "Keep-alive status check is not supported here."));
}

export async function setKeepAliveEnabled(enabled: boolean) {
  return invokeAndroidCommand<AndroidKeepAliveStatus>("SetKeepAliveEnabled", [{ enabled }], "ANDROID_KEEP_ALIVE_UNSUPPORTED", L("当前环境不支持通知栏保活设置。", "Keep-alive setting is not supported here."));
}

/** 把当前主题同步给原生窗口与 WebView 底色（Android / iOS）；其他运行环境直接跳过。 */
export async function setNativeSurfaceTheme(dark: boolean, followSystem?: boolean): Promise<void> {
  try {
    await getPlatformAdapter().native?.setSurfaceTheme(dark, followSystem);
  } catch {
    // 主题底色同步属于尽力而为，原生桥异常不得打断启动或主题切换。
  }
}

/** 同步 Android 预测性返回拦截开关，仅在有浮层/非首页时开启。 */
export async function setAndroidBackIntercept(enabled: boolean): Promise<void> {
  try {
    await getPlatformAdapter().native?.setBackIntercept?.(enabled);
  } catch {
    // 返回拦截同步属于尽力而为，原生桥异常不得打断导航。
  }
}

/** 同步系统常亮/息屏计时器开关：任务运行期间保持屏幕常亮，结束后恢复自动锁屏；其他环境跳过。 */
export async function setNativeIdleTimerDisabled(enabled: boolean): Promise<void> {
  try {
    await getPlatformAdapter().native?.setIdleTimerDisabled?.(enabled);
  } catch {
    // 保持常亮属于尽力而为，原生桥异常不得打断任务流程。
  }
}

/** 把应用当前解析语言同步给原生层，让通知、前台服务和系统弹窗跟随应用内语言。 */
export async function setNativeLanguage(locale: string): Promise<void> {
  try {
    await getPlatformAdapter().native?.setLanguage?.(locale);
  } catch {
    // 原生语言同步属于尽力而为，失败时回退到原生默认文案。
  }
}

export async function openBatteryOptimizationSettings(mode = "request") {
  return invokeAndroidCommand<AndroidBatteryStatus>("OpenBatteryOptimizationSettings", [{ mode }], "ANDROID_BATTERY_UNSUPPORTED", L("当前环境不支持打开省电策略设置。", "Opening battery optimization settings is not supported here."));
}

export async function checkNotificationPermission() {
  return invokeAndroidCommand<AndroidNotificationPermissionStatus>("CheckNotificationPermission", [{}], "ANDROID_NOTIFICATION_UNSUPPORTED", L("当前环境不支持通知权限检测。", "Notification permission check is not supported here."));
}

export async function requestNotificationPermission() {
  return invokeAndroidCommand<AndroidNotificationPermissionStatus>("RequestNotificationPermission", [{}], "ANDROID_NOTIFICATION_UNSUPPORTED", L("当前环境不支持申请通知权限。", "Requesting notification permission is not supported here."));
}

export async function showAndroidNotification(title: string, body: string) {
  const nativeCapabilities = getPlatformAdapter().native;
  if (nativeCapabilities) {
    return nativeCapabilities.showNotification(title, body);
  }
  return commandResult("ANDROID_NOTIFICATION_UNSUPPORTED", null, { message: L("当前环境不支持 Android 通知。", "Android notifications are not supported here."), ok: false });
}

export async function openNotificationSettings() {
  return invokeAndroidCommand<AndroidNotificationPermissionStatus>("OpenNotificationSettings", [{}], "ANDROID_NOTIFICATION_UNSUPPORTED", L("当前环境不支持打开通知权限设置。", "Opening notification settings is not supported here."));
}
