// 金丝雀运维策略预设与一句话摘要：把三级调度配置折叠成可读的策略。
import { L } from "../i18n";
import { schedulerDailyTimesFromText } from "../app/valueCoerce";
import type { SettingsForm } from "./settingsForm";

export type CanaryOpsPresetId = "light" | "balanced" | "scheduled" | "custom";
export type CanaryOpsBuiltinPresetId = Exclude<CanaryOpsPresetId, "custom">;

export const CANARY_PEAK_HOURS_START_MINUTES = 19 * 60 + 30;
export const CANARY_PEAK_HOURS_END_MINUTES = 60;
export const CANARY_PEAK_HOURS_LABEL = "19:30–01:00";

export function isCanaryPeakHours(minutesOfDay: number) {
  return minutesOfDay >= CANARY_PEAK_HOURS_START_MINUTES || minutesOfDay < CANARY_PEAK_HOURS_END_MINUTES;
}

export interface CanaryOpsPresetDefinition {
  description: string;
  id: CanaryOpsBuiltinPresetId;
  label: string;
}

export function canaryOpsPresetOptions(): CanaryOpsPresetDefinition[] {
  return [
    {
      id: "light",
      label: L("轻量防掉线", "Light Guard"),
      description: L("5 分钟快速巡检（拦截与失联检测），有效 IP 不足时自动补货", "Fast 5-minute interception & reachability check with auto replenish when IPs run low"),
    },
    {
      id: "balanced",
      label: L("均衡推荐", "Balanced"),
      description: L("10 分钟快速巡检 + 每日两次线上测速，晚高峰免全量补货", "10-minute checks + two daily live speed tests, no full replenish during peak hours"),
    },
    {
      id: "scheduled",
      label: L("定时全量更新", "Scheduled Full"),
      description: L("关闭快速巡检与线上测速，仅按固定间隔全量补货并更新 DNS", "Fast Check and Live Speed Test off; periodic full replenish and DNS update only"),
    },
  ];
}

export function formatCanaryInterval(minutes: number) {
  if (minutes >= 60 && minutes % 60 === 0) {
    return L("{hours} 小时", "{hours} h", { hours: minutes / 60 });
  }
  return L("{minutes} 分钟", "{minutes} min", { minutes });
}

export function applyCanaryOpsPreset(settings: SettingsForm, presetId: CanaryOpsBuiltinPresetId) {
  settings.canaryLevel1FailThreshold = 3;
  settings.canaryMinKeepIPs = 1;
  settings.canaryCooldownMinutes = 30;

  if (presetId === "light") {
    settings.canaryLevel1TriggerMode = "interval";
    settings.canaryLevel1IntervalMinutes = 5;
    settings.canaryLevel2TriggerMode = "disabled";
    settings.canaryLevel2IntervalMinutes = 0;
    settings.canaryLevel2DailyTimes = "";
    settings.schedulerTriggerMode = "disabled";
    settings.schedulerIntervalMinutes = 0;
    settings.schedulerDailyTimes = "";
    settings.canaryDisableLevel3DuringPeakHours = false;
    return;
  }

  if (presetId === "balanced") {
    settings.canaryLevel1TriggerMode = "interval";
    settings.canaryLevel1IntervalMinutes = 10;
    settings.canaryLevel2TriggerMode = "daily";
    settings.canaryLevel2IntervalMinutes = 0;
    settings.canaryLevel2DailyTimes = "06:00\n18:00";
    settings.schedulerTriggerMode = "disabled";
    settings.schedulerIntervalMinutes = 0;
    settings.schedulerDailyTimes = "";
    settings.canaryDisableLevel3DuringPeakHours = true;
    return;
  }

  settings.canaryLevel1TriggerMode = "disabled";
  settings.canaryLevel1IntervalMinutes = 0;
  settings.canaryLevel2TriggerMode = "disabled";
  settings.canaryLevel2IntervalMinutes = 0;
  settings.canaryLevel2DailyTimes = "";
  settings.schedulerTriggerMode = "interval";
  settings.schedulerIntervalMinutes = 60;
  settings.schedulerDailyTimes = "";
  settings.canaryDisableLevel3DuringPeakHours = false;
}

function canaryPresetFields(settings: SettingsForm) {
  return {
    cooldownMinutes: settings.canaryCooldownMinutes,
    disableLevel3DuringPeakHours: settings.canaryDisableLevel3DuringPeakHours,
    level1FailThreshold: settings.canaryLevel1FailThreshold,
    level1Minutes: settings.canaryLevel1TriggerMode === "interval" ? settings.canaryLevel1IntervalMinutes : 0,
    level1Mode: settings.canaryLevel1TriggerMode,
    level2DailyTimes: settings.canaryLevel2TriggerMode === "daily" ? schedulerDailyTimesFromText(settings.canaryLevel2DailyTimes).sort().join(",") : "",
    level2Minutes: settings.canaryLevel2TriggerMode === "interval" ? settings.canaryLevel2IntervalMinutes : 0,
    level2Mode: settings.canaryLevel2TriggerMode,
    level3DailyTimes: settings.schedulerTriggerMode === "daily" ? schedulerDailyTimesFromText(settings.schedulerDailyTimes).sort().join(",") : "",
    level3Minutes: settings.schedulerTriggerMode === "interval" ? settings.schedulerIntervalMinutes : 0,
    level3Mode: settings.schedulerTriggerMode,
    minKeepIPs: settings.canaryMinKeepIPs,
  };
}

export function detectCanaryOpsPreset(settings: SettingsForm): CanaryOpsPresetId {
  const current = JSON.stringify(canaryPresetFields(settings));
  for (const preset of canaryOpsPresetOptions()) {
    const probe = { ...settings };
    applyCanaryOpsPreset(probe, preset.id);
    if (JSON.stringify(canaryPresetFields(probe)) === current) {
      return preset.id;
    }
  }
  return "custom";
}

export function canaryOpsPresetLabel(presetId: CanaryOpsPresetId) {
  if (presetId === "custom") return L("自定义", "Custom");
  return canaryOpsPresetOptions().find((preset) => preset.id === presetId)?.label || "";
}

export function canaryOpsPolicySummary(settings: SettingsForm, providerCount: number) {
  if (!settings.schedulerEnabled) {
    return L("自动运维未开启。", "Automation is off.");
  }
  const parts: string[] = [providerCount > 0 ? L("托管 {count} 个平台", "Managing {count} provider(s)", { count: providerCount }) : L("尚未勾选托管平台", "No managed provider selected")];
  let ruleCount = 0;
  const level2Times = schedulerDailyTimesFromText(settings.canaryLevel2DailyTimes);
  const level3Times = schedulerDailyTimesFromText(settings.schedulerDailyTimes);

  if (settings.canaryLevel1TriggerMode === "interval" && settings.canaryLevel1IntervalMinutes > 0) {
    ruleCount += 1;
    parts.push(
      L("每 {interval}快速巡检，连续 {threshold} 次异常即剔除", "fast check every {interval}, prune after {threshold} consecutive failures", {
        interval: formatCanaryInterval(settings.canaryLevel1IntervalMinutes),
        threshold: settings.canaryLevel1FailThreshold,
      }),
    );
  }
  if (settings.canaryLevel2TriggerMode === "interval" && settings.canaryLevel2IntervalMinutes > 0) {
    ruleCount += 1;
    parts.push(L("每 {interval}线上测速", "live speed test every {interval}", { interval: formatCanaryInterval(settings.canaryLevel2IntervalMinutes) }));
  } else if (settings.canaryLevel2TriggerMode === "daily" && level2Times.length > 0) {
    ruleCount += 1;
    parts.push(L("每日 {times} 线上测速", "live speed test at {times}", { times: level2Times.join(L("、", ", ")) }));
  }
  if (settings.schedulerTriggerMode === "interval" && settings.schedulerIntervalMinutes > 0) {
    ruleCount += 1;
    parts.push(L("每 {interval}全量补货并更新 DNS", "full replenish and DNS update every {interval}", { interval: formatCanaryInterval(settings.schedulerIntervalMinutes) }));
  } else if (settings.schedulerTriggerMode === "daily" && level3Times.length > 0) {
    ruleCount += 1;
    parts.push(L("每日 {times} 全量补货并更新 DNS", "full replenish and DNS update at {times}", { times: level3Times.join(L("、", ", ")) }));
  }
  if (ruleCount === 0) {
    parts.push(L("尚未配置任何触发规则", "no trigger rule configured"));
  } else {
    parts.push(L("有效 IP 少于 {count} 个时自动补货", "auto replenish when healthy IPs drop below {count}", { count: settings.canaryMinKeepIPs }));
  }
  if (settings.canaryDisableLevel3DuringPeakHours) {
    parts.push(L("晚高峰 {window} 暂停全量补货", "full replenish paused during {window}", { window: CANARY_PEAK_HOURS_LABEL }));
  }
  parts.push(L("补货后冷静 {minutes} 分钟", "cooldown {minutes} min after replenish", { minutes: settings.canaryCooldownMinutes }));
  return parts.join(L("；", "; ")) + L("。", ".");
}
