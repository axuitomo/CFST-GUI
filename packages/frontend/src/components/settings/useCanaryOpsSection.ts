import { computed } from "vue";
import type { AppInfo, SchedulerStatus } from "../../lib/bridge";
import type { SettingsForm } from "../../lib/config/settingsForm";
import { applyCanaryOpsPreset, canaryOpsPresetLabel, detectCanaryOpsPreset } from "../../lib/config/canaryOpsPresets";
import { schedulerDailyTimesFromText } from "../../lib/app/valueCoerce";
import { L } from "../../lib/i18n";
import { shortLevelLabel } from "./canaryOpsHelpers";
import type { SettingsSectionController, SettingsTimestampFormatOptions } from "./types";

export function useCanarySchedulerShell(props: { appInfo: AppInfo; formatTimestamp: (value: string, options?: SettingsTimestampFormatOptions) => string; schedulerStatus: SchedulerStatus | null; sections: SettingsSectionController; settings: SettingsForm }) {
  const isDockerWebUI = computed(() => props.appInfo.install_mode === "docker_compose");
  const isAndroidApp = computed(() => props.appInfo.platform === "android");
  const isWebUIDesktopShell = computed(() => isDockerWebUI.value);
  const schedulerAvailable = computed(() => {
    const runtimePlatform = props.appInfo.platform.trim();
    return runtimePlatform === "" || runtimePlatform === "android" || runtimePlatform.includes("/") || isDockerWebUI.value;
  });

  const presetId = computed(() => detectCanaryOpsPreset(props.settings));
  const presetLabel = computed(() => canaryOpsPresetLabel(presetId.value));

  const hasAnyRule = computed(() => {
    const s = props.settings;
    return (
      (s.canaryLevel1TriggerMode === "interval" && s.canaryLevel1IntervalMinutes > 0) ||
      (s.canaryLevel2TriggerMode === "interval" && s.canaryLevel2IntervalMinutes > 0) ||
      (s.canaryLevel2TriggerMode === "daily" && schedulerDailyTimesFromText(s.canaryLevel2DailyTimes).length > 0) ||
      (s.schedulerTriggerMode === "interval" && s.schedulerIntervalMinutes > 0) ||
      (s.schedulerTriggerMode === "daily" && schedulerDailyTimesFromText(s.schedulerDailyTimes).length > 0)
    );
  });

  const cooldownRemainingMinutes = computed(() => {
    const raw = props.schedulerStatus?.cooldown_until;
    if (!raw) return 0;
    const until = Date.parse(raw);
    if (!Number.isFinite(until)) return 0;
    return Math.max(0, Math.ceil((until - Date.now()) / 60000));
  });

  const alertActive = computed(() => {
    const status = props.schedulerStatus;
    if (!status?.last_alert_message) return false;
    const at = Date.parse(status.last_alert_at || "");
    return Number.isFinite(at) && Date.now() - at < 24 * 60 * 60 * 1000;
  });

  const statusPillTone = computed(() => {
    if (!props.settings.schedulerEnabled) return "ui-pill-subtle";
    if (cooldownRemainingMinutes.value > 0) return "ui-pill-warning";
    if (alertActive.value) return "ui-pill-danger";
    return "ui-pill-subtle";
  });

  const statusPill = computed(() => {
    if (!props.settings.schedulerEnabled) return L("未开启", "Off");
    if (cooldownRemainingMinutes.value > 0) return L("冷却中 · 剩余 {minutes} 分钟", "Cooling down · {minutes} min left", { minutes: cooldownRemainingMinutes.value });
    if (alertActive.value) return L("告警", "Alert");
    const status = props.schedulerStatus;
    if (status?.next_run_at) {
      return `${presetLabel.value} · ${shortLevelLabel(status.next_run_level)} ${props.formatTimestamp(status.next_run_at, { includeDate: false, includeSeconds: false })}`;
    }
    if (hasAnyRule.value) return `${presetLabel.value} · ${L("计算中…", "Calculating…")}`;
    return L("已启用 · 无可用规则", "Enabled · No active rule");
  });

  const schedulerPlatformHint = computed(() => {
    if (isAndroidApp.value) {
      return L("Android 使用系统 WorkManager 调度；触发时间可能受省电策略影响，建议放行电池优化。", "Uses Android WorkManager; disable battery optimization for reliable timing.");
    }
    if (isWebUIDesktopShell.value) {
      return L("WebUI 服务进程常驻时生效；关闭浏览器后仍由 Docker 服务调度。", "Runs in the Docker WebUI service even after closing the browser.");
    }
    return L("应用进程和托盘常驻时生效；窗口关闭后仍由桌面进程调度。", "Runs while the desktop app or tray process is active, even when the window is closed.");
  });

  function toggleSchedulerEnabled() {
    const next = !props.settings.schedulerEnabled;
    props.settings.schedulerEnabled = next;
    if (next && !hasAnyRule.value) {
      applyCanaryOpsPreset(props.settings, "balanced");
    }
  }

  return { alertActive, schedulerAvailable, schedulerPlatformHint, statusPill, statusPillTone, toggleSchedulerEnabled };
}
