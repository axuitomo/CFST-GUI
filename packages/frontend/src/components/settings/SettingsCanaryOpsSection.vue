<script setup vapor lang="ts">
import { computed, nextTick, onBeforeUnmount, reactive, ref, watch } from "vue";
import IconPhCaretDown from "~icons/ph/caret-down";
import IconPhGauge from "~icons/ph/gauge";
import IconPhLightning from "~icons/ph/lightning";
import type { AppInfo, SchedulerStatus } from "../../lib/bridge";
import { isGitHubConfigured, type CanaryLevel1TriggerMode, type CanaryLevel2TriggerMode, type SchedulerTriggerMode, type SettingsForm } from "../../lib/config/settingsForm";
import { applyCanaryOpsPreset, CANARY_PEAK_HOURS_LABEL, canaryOpsPresetLabel, canaryOpsPresetOptions, detectCanaryOpsPreset, formatCanaryInterval, isCanaryPeakHours, type CanaryOpsBuiltinPresetId } from "../../lib/config/canaryOpsPresets";
import { currentLocalMinutes, formatLocalTimeZoneLabel } from "../../lib/app/time";
import { readNumberInput, schedulerDailyTimesFromText } from "../../lib/app/valueCoerce";
import { L } from "../../lib/i18n";
import CanaryTimeListInput from "./CanaryTimeListInput.vue";
import UiSegmented, { type UiSegmentedOption } from "../ui/UiSegmented.vue";
import UiSwitch from "../ui/UiSwitch.vue";
import UiBadge, { type UiBadgeTone } from "../ui/UiBadge.vue";
import UiButton from "../ui/UiButton.vue";
import UiChip from "../ui/UiChip.vue";
import UiInput from "../ui/UiInput.vue";
import { canaryProviderDisplayTitle, canaryProviderTags, schedulerMessageText, statusText, workflowLabel, type SettingsSectionController, type SettingsTimestampFormatOptions } from "./types";

const props = defineProps<{
  appInfo: AppInfo;
  formatTimestamp: (value: string, options?: SettingsTimestampFormatOptions) => string;
  runningLevel?: string | null;
  schedulerStatus: SchedulerStatus | null;
  sections: SettingsSectionController;
  settings: SettingsForm;
}>();

const emit = defineEmits<{
  (event: "run-scheduler-level", level: string): void;
  (event: "scheduler-daily-times-blur", level?: "level2" | "level3"): void;
}>();

const INTERVAL_CHIPS = [5, 10, 15, 30, 60, 360];
const LEVEL2_TIME_SUGGESTIONS = ["06:00", "18:00"];
const LEVEL3_TIME_SUGGESTIONS = ["09:00", "21:30"];

const isDockerWebUI = computed(() => props.appInfo.install_mode === "docker_compose");
const isAndroidApp = computed(() => props.appInfo.platform === "android");
const isWebUIDesktopShell = computed(() => isDockerWebUI.value);
const schedulerAvailable = computed(() => {
  const runtimePlatform = props.appInfo.platform.trim();
  return runtimePlatform === "" || runtimePlatform === "android" || runtimePlatform.includes("/") || isDockerWebUI.value;
});

const enabledDnsProviders = computed(() => props.settings.dnsProviders.filter((entry) => entry.enabled));
const enabledProviderCards = computed(() => enabledDnsProviders.value.map((provider) => ({ provider, tags: canaryProviderTags(provider) })));
const selectedEnabledProviders = computed(() => enabledDnsProviders.value.filter((entry) => isProviderSelected(entry.id)));
const allProvidersSelected = computed(() => enabledDnsProviders.value.length > 0 && selectedEnabledProviders.value.length === enabledDnsProviders.value.length);
const hasCnameSkippedProviders = computed(() => selectedEnabledProviders.value.some((entry) => !entry.allowCNAME));

const presetId = computed(() => detectCanaryOpsPreset(props.settings));
const presetLabel = computed(() => canaryOpsPresetLabel(presetId.value));
const presetOptions = computed(() => canaryOpsPresetOptions());
const presetSegmentedOptions = computed<UiSegmentedOption[]>(() => presetOptions.value.map((preset) => ({ value: preset.id, label: preset.label })));
function onSelectPreset(value: string) {
  const matched = presetOptions.value.find((preset) => preset.id === value);
  if (matched) applyPreset(matched.id);
}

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

const trialMenuOpen = ref(false);
const trialMenuRef = ref<HTMLElement | null>(null);
const trialOptions = computed(() => [
  { key: "level1", label: L("快速巡检", "Fast Check") },
  { key: "level2", label: L("线上测速", "Live Speed Test") },
  { key: "level3", label: L("全量补货", "Full Replenish") },
]);

function closeTrialMenu() {
  trialMenuOpen.value = false;
}

function handleTrialDocumentPointerDown(event: PointerEvent) {
  if (!trialMenuRef.value) return;
  const target = event.target as Node | null;
  if (target && !trialMenuRef.value.contains(target)) {
    closeTrialMenu();
  }
}

function getTrialMenuItems(): HTMLButtonElement[] {
  if (!trialMenuRef.value) return [];
  return Array.from(trialMenuRef.value.querySelectorAll<HTMLButtonElement>('[role="menuitem"]:not(:disabled)'));
}

function handleTrialDocumentKeydown(event: KeyboardEvent) {
  if (event.key === "Escape") {
    event.preventDefault();
    closeTrialMenu();
    trialMenuRef.value?.querySelector<HTMLButtonElement>("button[aria-haspopup='menu']")?.focus();
    return;
  }
  if (event.key === "ArrowDown" || event.key === "ArrowUp" || event.key === "Home" || event.key === "End") {
    const items = getTrialMenuItems();
    if (items.length === 0) return;
    event.preventDefault();
    const currentIndex = items.indexOf(document.activeElement as HTMLButtonElement);
    if (event.key === "Home") {
      items[0].focus();
    } else if (event.key === "End") {
      items[items.length - 1].focus();
    } else if (event.key === "ArrowDown") {
      items[currentIndex < 0 ? 0 : (currentIndex + 1) % items.length].focus();
    } else {
      items[currentIndex <= 0 ? items.length - 1 : currentIndex - 1].focus();
    }
  }
}

function detachTrialMenuListeners() {
  if (typeof document === "undefined") return;
  document.removeEventListener("pointerdown", handleTrialDocumentPointerDown);
  document.removeEventListener("keydown", handleTrialDocumentKeydown);
}

watch(trialMenuOpen, async (open) => {
  if (typeof document === "undefined") return;
  if (open) {
    document.addEventListener("pointerdown", handleTrialDocumentPointerDown);
    document.addEventListener("keydown", handleTrialDocumentKeydown);
    await nextTick();
    getTrialMenuItems()[0]?.focus();
  } else {
    detachTrialMenuListeners();
  }
});

function toggleTrialMenu() {
  if (props.runningLevel) return;
  trialMenuOpen.value = !trialMenuOpen.value;
}

function runTrialLevel(level: string) {
  closeTrialMenu();
  emit("run-scheduler-level", level);
}

const nowTick = ref(Date.now());
let statusTickTimer: ReturnType<typeof setInterval> | null = null;

function stopStatusTickTimer() {
  if (statusTickTimer !== null) {
    clearInterval(statusTickTimer);
    statusTickTimer = null;
  }
}

watch(
  () => [props.schedulerStatus?.cooldown_until, props.schedulerStatus?.last_alert_at] as const,
  ([cooldownUntil, lastAlertAt]) => {
    stopStatusTickTimer();
    nowTick.value = Date.now();
    const cooldownEnd = cooldownUntil ? Date.parse(cooldownUntil) : NaN;
    const alertEnd = lastAlertAt ? Date.parse(lastAlertAt) + 24 * 60 * 60 * 1000 : NaN;
    if ((Number.isFinite(cooldownEnd) && cooldownEnd > nowTick.value) || (Number.isFinite(alertEnd) && alertEnd > nowTick.value)) {
      statusTickTimer = setInterval(() => {
        nowTick.value = Date.now();
        const stillCooling = Number.isFinite(cooldownEnd) && cooldownEnd > nowTick.value;
        const stillAlerting = Number.isFinite(alertEnd) && alertEnd > nowTick.value;
        if (!stillCooling && !stillAlerting) stopStatusTickTimer();
      }, 30_000);
    }
  },
  { immediate: true },
);

onBeforeUnmount(() => {
  stopStatusTickTimer();
  detachTrialMenuListeners();
});

const cooldownRemainingMinutes = computed(() => {
  const raw = props.schedulerStatus?.cooldown_until;
  if (!raw) return 0;
  const until = Date.parse(raw);
  if (!Number.isFinite(until)) return 0;
  return Math.max(0, Math.ceil((until - nowTick.value) / 60000));
});

const alertActive = computed(() => {
  const status = props.schedulerStatus;
  if (!status?.last_alert_message) return false;
  const at = Date.parse(status.last_alert_at || "");
  return Number.isFinite(at) && nowTick.value - at < 24 * 60 * 60 * 1000;
});

const FAILED_WORKFLOW_STAGES = new Set(["start_failed", "probe_failed", "dns_read_failed", "load_config_failed", "upload_selection_failed"]);

const statusPillTone = computed<UiBadgeTone>(() => {
  if (!props.settings.schedulerEnabled) return "info";
  if (FAILED_WORKFLOW_STAGES.has(props.schedulerStatus?.workflow_stage || "")) return "danger";
  if (cooldownRemainingMinutes.value > 0) return "warning";
  if (alertActive.value) return "danger";
  return "info";
});

function shortLevelLabel(level?: string) {
  if (level === "level1") return L("快速巡检", "Fast Check");
  if (level === "level2") return L("线上测速", "Live Speed Test");
  if (level === "level3") return L("全量补货", "Full Replenish");
  return level ? workflowLabel(level) : L("已计划", "Scheduled");
}

const statusPill = computed(() => {
  if (!props.settings.schedulerEnabled) return L("未开启", "Off");
  const stage = props.schedulerStatus?.workflow_stage || "";
  if (FAILED_WORKFLOW_STAGES.has(stage)) return workflowLabel(stage);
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
    return L("Android 使用系统 WorkManager 调度，开启「通知栏保活」后自动运维可常驻通知栏；触发时间仍可能受省电策略影响，建议放行电池优化。", "Uses Android WorkManager; enable Persistent Keep-Alive to keep automation in the notification bar. Disable battery optimization for reliable timing.");
  }
  if (isWebUIDesktopShell.value) {
    return L("WebUI 服务进程常驻时生效；关闭浏览器后仍由 Docker 服务调度。", "Runs in the Docker WebUI service even after closing the browser.");
  }
  return L("应用进程和托盘常驻时生效；窗口关闭后仍由桌面进程调度。", "Runs while the desktop app or tray process is active, even when the window is closed.");
});

const timeZoneLabel = computed(() => formatLocalTimeZoneLabel());

const peakHoursActive = computed(() => {
  if (!props.settings.canaryDisableLevel3DuringPeakHours) return false;
  return isCanaryPeakHours(currentLocalMinutes());
});

const observedAbnormalIPs = computed(() => {
  const counts = props.schedulerStatus?.level1_fail_counts || {};
  return Object.entries(counts)
    .filter(([, count]) => count > 0)
    .sort((a, b) => b[1] - a[1]);
});

const level3PendingLabel = computed(() => {
  if (!props.schedulerStatus?.level3_wakeup_pending) return "";
  if (cooldownRemainingMinutes.value > 0) return L("冷却后自动补货", "Queued after cooldown");
  if (peakHoursActive.value) return L("高峰后自动补货", "Queued after peak hours");
  return L("待自动补货", "Replenish queued");
});

const levelTimeline = computed(() => {
  const status = props.schedulerStatus;
  return [
    { key: "level1", label: L("快速巡检", "Fast Check"), lastAt: status?.level1_last_run_at || "", nextAt: status?.level1_next_run_at || "", pendingLabel: "" },
    { key: "level2", label: L("线上测速", "Live Speed Test"), lastAt: status?.level2_last_run_at || "", nextAt: status?.level2_next_run_at || "", pendingLabel: "" },
    { key: "level3", label: L("全量补货", "Full Replenish"), lastAt: status?.level3_last_run_at || "", nextAt: status?.level3_next_run_at || "", pendingLabel: level3PendingLabel.value },
  ];
});

const githubConfigured = computed(() => isGitHubConfigured(props.settings));
const liveSpeedEnabled = computed(() => props.settings.canaryLevel2TriggerMode !== "disabled");
const githubExportDisabled = computed(() => !githubConfigured.value || !props.settings.schedulerAutoDnsPush);

const level2GlobalMinSpeed = computed(() => (props.settings.probeStrategy === "full" ? props.settings.minDownloadMBs || 0 : 0));
const level2GlobalFallbackSpeed = computed(() => (props.settings.probeStrategy === "full" ? props.settings.fallbackMinDownloadMBs || 0 : 0));
const level2EffectiveMinSpeed = computed(() => Math.max(props.settings.canaryLevel2MinDownloadMBs || 0, level2GlobalMinSpeed.value));
const level2FallbackActive = computed(() => props.settings.probeDownloadSuccessLimit > 0 && level2GlobalFallbackSpeed.value > 0 && level2GlobalFallbackSpeed.value < level2EffectiveMinSpeed.value);
const level2FallbackInactiveHint = computed(() => {
  if (props.settings.probeStrategy !== "full") {
    return L("第二速度复用第三阶段（极速模式不启用）", "Second speed reuses Stage 3 (inactive in Fast mode)");
  }
  if (props.settings.probeDownloadSuccessLimit <= 0) {
    return L("第二速度复用第三阶段（需设目标 IP 数 > 0 才生效）", "Second speed reuses Stage 3 (requires Stop After Successes > 0)");
  }
  if (level2GlobalFallbackSpeed.value <= 0) {
    return L("第二速度复用第三阶段（当前为 0，未开启补足）", "Second speed reuses Stage 3 (currently 0, backfill off)");
  }
  return L("第二速度复用第三阶段（须小于 {speed} MB/s 才生效）", "Second speed reuses Stage 3 (must be below {speed} MB/s)", { speed: level2EffectiveMinSpeed.value });
});

const advancedSummary = computed(() => {
  const fail = clampMinInt(props.settings.canaryLevel1FailThreshold, 1, 3);
  const keep = clampMinInt(props.settings.canaryMinKeepIPs, 1, 1);
  const cooldown = clampMinInt(props.settings.canaryCooldownMinutes, 0, 30);
  const base = L("{fail}次剔除 · 保留{keep}个 · 冷却{cooldown}m", "{fail}x prune · keep {keep} · {cooldown}m cooldown", {
    cooldown,
    fail,
    keep,
  });
  return props.settings.canaryDisableLevel3DuringPeakHours ? `${base} · ${L("晚高峰静默", "Peak pause")}` : base;
});

const intervalDrafts = reactive({ level1: 5, level2: 60, level3: 60 });

function rememberIntervalDraft(target: "level1" | "level2" | "level3", value: number) {
  if (Number.isFinite(value) && value > 0) {
    intervalDrafts[target] = value;
  }
}

function resolveIntervalDraft(target: "level1" | "level2" | "level3", current: number) {
  rememberIntervalDraft(target, current);
  return Number.isFinite(current) && current > 0 ? current : intervalDrafts[target];
}

watch(
  () => [props.settings.canaryLevel1IntervalMinutes, props.settings.canaryLevel2IntervalMinutes, props.settings.schedulerIntervalMinutes] as const,
  ([l1, l2, l3]) => {
    rememberIntervalDraft("level1", l1);
    rememberIntervalDraft("level2", l2);
    rememberIntervalDraft("level3", l3);
  },
  { immediate: true },
);

const level1TriggerModeModel = computed({
  get: () => props.settings.canaryLevel1TriggerMode,
  set: (mode: CanaryLevel1TriggerMode) => {
    props.settings.canaryLevel1TriggerMode = mode;
    if (mode === "interval") {
      props.settings.canaryLevel1IntervalMinutes = resolveIntervalDraft("level1", props.settings.canaryLevel1IntervalMinutes);
      return;
    }
    rememberIntervalDraft("level1", props.settings.canaryLevel1IntervalMinutes);
    props.settings.canaryLevel1IntervalMinutes = 0;
  },
});

const level2TriggerModeModel = computed({
  get: () => props.settings.canaryLevel2TriggerMode,
  set: (mode: CanaryLevel2TriggerMode) => {
    props.settings.canaryLevel2TriggerMode = mode;
    if (mode === "interval") {
      props.settings.canaryLevel2DailyTimes = "";
      props.settings.canaryLevel2IntervalMinutes = resolveIntervalDraft("level2", props.settings.canaryLevel2IntervalMinutes);
      return;
    }
    if (mode === "disabled") {
      props.settings.canaryLevel2IntervalMinutes = 0;
      props.settings.canaryLevel2DailyTimes = "";
      return;
    }
    rememberIntervalDraft("level2", props.settings.canaryLevel2IntervalMinutes);
    props.settings.canaryLevel2IntervalMinutes = 0;
  },
});

const schedulerTriggerModeModel = computed({
  get: () => props.settings.schedulerTriggerMode,
  set: (mode: SchedulerTriggerMode) => {
    props.settings.schedulerTriggerMode = mode;
    if (mode === "interval") {
      props.settings.schedulerDailyTimes = "";
      props.settings.schedulerIntervalMinutes = resolveIntervalDraft("level3", props.settings.schedulerIntervalMinutes);
      return;
    }
    if (mode === "disabled") {
      props.settings.schedulerIntervalMinutes = 0;
      props.settings.schedulerDailyTimes = "";
      return;
    }
    rememberIntervalDraft("level3", props.settings.schedulerIntervalMinutes);
    props.settings.schedulerIntervalMinutes = 0;
  },
});

function clampMinInt(value: number, minValue: number, fallback: number) {
  if (!Number.isFinite(value) || value < minValue) return fallback;
  return Math.trunc(value);
}

function clampMinNumber(value: number, minValue = 0) {
  if (!Number.isFinite(value) || value < minValue) return minValue;
  return value;
}

function isProviderSelected(providerId: string) {
  return props.settings.canaryProviderIds.includes(providerId);
}

function toggleProviderSelection(providerId: string) {
  const index = props.settings.canaryProviderIds.indexOf(providerId);
  if (index >= 0) {
    props.settings.canaryProviderIds.splice(index, 1);
  } else {
    props.settings.canaryProviderIds.push(providerId);
  }
}

function toggleAllProviders() {
  if (allProvidersSelected.value) {
    props.settings.canaryProviderIds = props.settings.canaryProviderIds.filter((id) => !enabledDnsProviders.value.some((entry) => entry.id === id));
    return;
  }
  const next = new Set(props.settings.canaryProviderIds);
  for (const provider of enabledDnsProviders.value) {
    next.add(provider.id);
  }
  props.settings.canaryProviderIds = [...next];
}

function openDnsProviders() {
  props.sections.open("cloudflare");
  if (typeof document === "undefined") return;
  document.getElementById("settings-section-cloudflare")?.scrollIntoView({ behavior: "smooth", block: "start" });
}

function syncIntervalBlur(event: Event, value: number) {
  const target = event.currentTarget as HTMLInputElement | null;
  if (target && target.value !== String(value)) target.value = String(value);
}

function toggleSchedulerEnabled() {
  const next = !props.settings.schedulerEnabled;
  props.settings.schedulerEnabled = next;
  if (next && !hasAnyRule.value) {
    applyCanaryOpsPreset(props.settings, "balanced");
  }
}

function applyPreset(preset: CanaryOpsBuiltinPresetId) {
  applyCanaryOpsPreset(props.settings, preset);
}

function setIntervalMinutes(target: "level1" | "level2" | "level3", minutes: number) {
  intervalDrafts[target] = minutes;
  if (target === "level1") {
    props.settings.canaryLevel1IntervalMinutes = minutes;
    return;
  }
  if (target === "level2") {
    props.settings.canaryLevel2IntervalMinutes = minutes;
    return;
  }
  props.settings.schedulerIntervalMinutes = minutes;
}
</script>

<template>
  <details v-if="schedulerAvailable" id="settings-section-canaryOps" :open="sections.isOpen('canaryOps')" class="border-b border-line last:border-b-0" @toggle="sections.syncOpen('canaryOps', $event)">
    <summary class="settings-summary flex cursor-pointer items-center justify-between gap-3 bg-surface-soft px-4 py-2.5 transition hover:bg-surface-hover sm:px-5 sm:py-3 lg:px-5 lg:py-2.5">
      <h3 class="flex shrink-0 items-center whitespace-nowrap text-sm font-semibold text-ink sm:text-lg">
        <IconPhGauge class="mr-2 shrink-0 text-cf" width="20" height="20" aria-hidden="true" />
        {{ L("自动运维", "Automation") }}
      </h3>
      <div class="flex min-w-0 items-center gap-2 sm:gap-3">
        <UiBadge :tone="statusPillTone" class="font-mono tabular-nums">{{ statusPill }}</UiBadge>
        <IconPhCaretDown class="shrink-0 text-ink-faint transition" :class="sections.isOpen('canaryOps') ? 'rotate-180' : ''" width="18" height="18" aria-hidden="true" />
      </div>
    </summary>
    <div v-if="sections.isMounted('canaryOps')" class="space-y-6 border-t border-line-subtle p-4 sm:p-5 lg:p-6">
      <div class="flex w-full cursor-pointer items-center justify-between gap-4 py-1 text-left" @click="toggleSchedulerEnabled">
        <span class="min-w-0 space-y-0.5">
          <span class="block text-sm font-semibold text-ink sm:text-base">{{ L("开启自动运维（健康巡检 + 定时更新）", "Enable Automation (health checks + scheduled updates)") }}</span>
          <span class="block text-xs leading-relaxed text-ink-muted">{{ schedulerPlatformHint }}</span>
        </span>
        <UiSwitch :model-value="settings.schedulerEnabled" :aria-label="L('开启自动运维', 'Enable Automation')" @click.stop @update:model-value="toggleSchedulerEnabled" />
      </div>

      <div v-if="!settings.schedulerEnabled && schedulerStatus?.last_alert_message" class="rounded-lg break-words text-xs leading-relaxed" :class="alertActive ? 'border-l-2 border-danger bg-danger-surface px-3.5 py-2.5 text-danger' : 'border border-line bg-surface-soft px-3.5 py-2.5 text-ink-secondary'">
        <span class="font-medium">{{ L("最近告警：", "Last alert: ") }}</span>{{ schedulerStatus.last_alert_message }}
        <span v-if="schedulerStatus.last_alert_at" class="ml-1 font-mono tabular-nums text-ink-faint">· {{ formatTimestamp(schedulerStatus.last_alert_at) }}</span>
      </div>

      <template v-if="settings.schedulerEnabled">
        <section class="space-y-3 rounded-card border border-line bg-surface-soft p-4 text-xs text-ink-secondary">
          <div class="flex flex-wrap items-center justify-between gap-2">
            <div class="flex min-w-0 flex-wrap items-center gap-2">
              <span class="text-sm font-semibold text-ink">{{ L("运行状态", "Runtime Status") }}</span>
              <UiBadge v-if="cooldownRemainingMinutes > 0" tone="warning" class="max-w-full font-mono tabular-nums">{{ L("冷却中 · 剩余 {minutes} 分钟", "Cooling down · {minutes} min left", { minutes: cooldownRemainingMinutes }) }}</UiBadge>
              <UiBadge v-if="peakHoursActive" tone="info" class="max-w-full font-mono tabular-nums">{{ L("高峰期静默（{window}）", "Peak pause ({window})", { window: CANARY_PEAK_HOURS_LABEL }) }}</UiBadge>
            </div>
            <div ref="trialMenuRef" class="relative shrink-0">
              <UiButton variant="ghost" size="sm" class="h-8 gap-1.5 font-medium" :disabled="!!runningLevel" :aria-expanded="trialMenuOpen" aria-haspopup="menu" @click="toggleTrialMenu">
                <IconPhLightning width="13" height="13" class="shrink-0" aria-hidden="true" />
                <span>{{ runningLevel ? L("执行中…", "Running…") : L("手动试跑", "Run Now") }}</span>
                <IconPhCaretDown width="12" height="12" class="shrink-0 transition" :class="trialMenuOpen ? 'rotate-180' : ''" aria-hidden="true" />
              </UiButton>
              <div v-if="trialMenuOpen" role="menu" class="absolute right-0 top-[calc(100%+6px)] z-30 w-40 rounded-card border border-line bg-surface p-1 shadow-lg">
                <button v-for="option in trialOptions" :key="option.key" type="button" role="menuitem" class="flex w-full items-center rounded-lg px-3 py-2 text-left text-xs font-medium text-ink-secondary transition hover:bg-surface-hover hover:text-ink" @click="runTrialLevel(option.key)">
                  {{ option.label }}
                </button>
              </div>
            </div>
          </div>

          <div v-if="schedulerStatus?.last_alert_message" class="break-words rounded-lg text-xs leading-relaxed" :class="alertActive ? 'border-l-2 border-danger bg-danger-surface px-3 py-2 text-danger' : 'text-ink-muted'">
            <span class="font-medium">{{ L("最近告警：", "Last alert: ") }}</span>{{ schedulerStatus.last_alert_message }}
            <span v-if="schedulerStatus.last_alert_at" class="ml-1 font-mono tabular-nums text-ink-faint">· {{ formatTimestamp(schedulerStatus.last_alert_at) }}</span>
          </div>

          <div class="grid gap-3 border-t border-line pt-3 sm:grid-cols-3 sm:gap-4">
            <div v-for="level in levelTimeline" :key="level.key" class="min-w-0 space-y-0.5">
              <p class="text-xs font-semibold text-ink">{{ level.label }}</p>
              <p class="text-xs leading-relaxed text-ink-muted">{{ L("上次：", "Last: ") }}<span class="font-mono tabular-nums">{{ level.lastAt ? formatTimestamp(level.lastAt) : L("未运行", "Never") }}</span></p>
              <p class="text-xs leading-relaxed text-ink-muted">{{ L("下次：", "Next: ") }}<span class="font-mono tabular-nums">{{ level.nextAt ? formatTimestamp(level.nextAt) : L("未计划", "Not scheduled") }}</span></p>
              <p v-if="level.pendingLabel" class="text-xs font-medium text-warning">{{ level.pendingLabel }}</p>
            </div>
          </div>

          <div v-if="observedAbnormalIPs.length > 0" class="flex flex-wrap items-center gap-2 border-t border-line pt-3 text-xs">
            <span class="font-medium text-warning">{{ L("观察中异常 IP：", "Watching abnormal IPs:") }}</span>
            <UiBadge v-for="[ip, count] in observedAbnormalIPs" :key="ip" tone="warning" class="max-w-full break-all font-mono tabular-nums">{{ ip }}×{{ count }}</UiBadge>
          </div>

          <div class="flex flex-wrap items-center justify-between gap-2 border-t border-line pt-3 text-xs">
            <p class="min-w-0 break-words text-ink-secondary">{{ L("最近消息：", "Last message: ") }}{{ schedulerMessageText(schedulerStatus?.last_message) }}</p>
            <p class="shrink-0 text-ink-muted">
              {{ L("巡检 / 剔除 / 唤醒：", "Checked / Pruned / Wake-up: ") }}<span class="font-mono tabular-nums">{{ schedulerStatus?.last_inspected_count ?? 0 }} / {{ schedulerStatus?.last_pruned_count ?? 0 }}</span> /
              {{ schedulerStatus?.last_wakeup_triggered ? L("已唤醒全量补货", "Full Replenish queued") : L("未唤醒", "Not triggered") }}
            </p>
          </div>

          <details class="border-t border-line pt-2.5">
            <summary class="cursor-pointer text-xs text-ink-muted transition hover:text-ink">{{ L("排障详情", "Troubleshooting Details") }}</summary>
            <div class="mt-2.5 grid gap-2 text-xs leading-relaxed sm:grid-cols-2">
              <p class="break-all"><span class="text-ink-muted">{{ L("任务 ID：", "Task ID: ") }}</span><span class="font-mono tabular-nums">{{ schedulerStatus?.last_task_id || "-" }}</span></p>
              <p><span class="text-ink-muted">{{ L("运行阶段：", "Workflow stage: ") }}</span>{{ workflowLabel(schedulerStatus?.workflow_stage || "") }}</p>
              <p><span class="text-ink-muted">{{ L("上次运行：", "Last run: ") }}</span><span class="font-mono tabular-nums">{{ schedulerStatus?.last_run_at ? formatTimestamp(schedulerStatus.last_run_at) : "-" }}</span></p>
              <p><span class="text-ink-muted">{{ L("执行 / DNS / GitHub：", "Probe / DNS / GitHub: ") }}</span>{{ statusText(schedulerStatus?.last_probe_status || "") }} / {{ statusText(schedulerStatus?.last_dns_status || "") }} / {{ statusText(schedulerStatus?.last_github_status || "") }}</p>
            </div>
          </details>
        </section>

        <div class="space-y-3">
          <div class="flex flex-wrap items-center justify-between gap-2">
            <div class="flex items-center">
              <span class="text-sm font-semibold text-ink">{{ L("托管平台（已选 ", "Managed Providers (") }}<span class="font-mono tabular-nums">{{ selectedEnabledProviders.length }}/{{ enabledDnsProviders.length }}</span>{{ L("）", " selected)") }}</span>
              <span class="ui-tip">
                <span tabindex="0" class="ui-tip-trigger" :aria-label="L('托管平台说明', 'Managed providers info')">?</span>
                <span role="tooltip" class="ui-tip-body">{{ L("快速巡检、线上测速与全量补货仅作用于勾选平台的主域名及已启用分流规则。", "Fast Check, Live Speed Test, and Full Replenish only affect selected providers' primary domains and active routing rules.") }}</span>
              </span>
            </div>
            <div class="flex flex-wrap items-center gap-2 text-xs font-medium">
              <UiChip v-if="enabledDnsProviders.length > 0" class="max-w-full whitespace-nowrap" @click="toggleAllProviders">
                {{ allProvidersSelected ? L("取消全选", "Clear") : L("全选", "Select All") }}
              </UiChip>
              <UiChip class="max-w-full whitespace-nowrap" @click="openDnsProviders">
                {{ L("去管理 DNS 平台", "Manage DNS Providers") }}
              </UiChip>
            </div>
          </div>
          <p v-if="enabledDnsProviders.length === 0" class="text-xs leading-relaxed text-ink-muted">
            {{ L("暂无已启用的 DNS 解析平台，请先在「网络与任务 → 域名解析平台配置」中启用平台。", "No enabled DNS providers. Enable one under Network & Tasks -> DNS Providers.") }}
          </p>
          <div v-else class="grid gap-x-6 gap-y-3 sm:grid-cols-2">
            <label v-for="card in enabledProviderCards" :key="card.provider.id" class="flex min-w-0 items-start gap-2.5 py-1 text-sm text-ink-secondary">
              <input :checked="isProviderSelected(card.provider.id)" type="checkbox" class="mt-0.5 h-4 w-4 shrink-0 rounded border-line-strong text-primary focus:ring-primary" @change="toggleProviderSelection(card.provider.id)" />
              <span class="min-w-0 space-y-1">
                <span class="block break-all text-sm font-medium text-ink">{{ canaryProviderDisplayTitle(card.provider) }}</span>
                <span class="flex flex-wrap gap-1.5">
                  <UiBadge tone="info" class="max-w-full">{{ card.tags.scopeLabel }}</UiBadge>
                  <UiBadge :tone="card.tags.cnameOverwrite ? 'warning' : 'info'" class="max-w-full">{{ card.tags.cnameLabel }}</UiBadge>
                </span>
              </span>
            </label>
          </div>
          <p v-if="selectedEnabledProviders.length === 0" class="text-xs leading-relaxed text-warning">{{ L("未勾选任何维护平台，快速巡检、线上测速与 DNS 回写都不会生效。", "No provider selected; Fast Check, Live Speed Test, and DNS writes will not run.") }}</p>
          <p v-else-if="hasCnameSkippedProviders" class="text-xs leading-relaxed text-warning">{{ L("未开启「允许修改 CNAME」的平台遇到 CNAME 记录会跳过，不会修改。", "Providers without CNAME overwrite skip CNAME records.") }}</p>
        </div>

        <section class="space-y-3 border-t border-line-subtle pt-5">
          <div class="flex flex-wrap items-center justify-between gap-3">
            <div class="flex items-center gap-2">
              <span class="text-sm font-semibold text-ink">{{ L("触发规则", "Trigger Rules") }}</span>
              <span v-if="presetId === 'custom'" class="text-xs text-ink-muted">{{ presetLabel }}</span>
            </div>
            <UiSegmented :model-value="presetId" :options="presetSegmentedOptions" :aria-label="L('策略预设', 'Strategy Preset')" size="sm" @update:model-value="onSelectPreset" />
          </div>

          <div class="divide-y divide-line rounded-card border border-line bg-surface">
            <div class="space-y-3 px-4 py-3">
              <div class="flex flex-wrap items-center justify-between gap-2">
                <div class="flex min-w-0 items-center">
                  <label class="flex min-w-0 items-center gap-2.5 text-sm font-medium text-ink">
                    <input :checked="settings.canaryLevel1TriggerMode === 'interval'" type="checkbox" class="h-4 w-4 shrink-0 rounded border-line-strong text-primary focus:ring-primary" @change="level1TriggerModeModel = settings.canaryLevel1TriggerMode === 'interval' ? 'disabled' : 'interval'" />
                    <span>{{ L("快速巡检", "Fast Check") }}</span>
                  </label>
                  <span class="ui-tip">
                    <span tabindex="0" class="ui-tip-trigger" :aria-label="L('快速巡检说明', 'Fast Check info')">?</span>
                    <span role="tooltip" class="ui-tip-body">{{ L("拦截与失联检测，不测速。", "Interception & reachability check, no speed test.") }}</span>
                  </span>
                </div>
                <span v-if="settings.canaryLevel1TriggerMode !== 'interval'" class="text-xs text-ink-faint">{{ L("未启用", "Off") }}</span>
              </div>
              <div v-if="settings.canaryLevel1TriggerMode === 'interval'" class="flex flex-wrap items-center gap-3 pl-6">
                <span class="text-xs text-ink-muted">{{ L("间隔", "Every") }}</span>
                <UiInput
                  :model-value="settings.canaryLevel1IntervalMinutes"
                  min="1"
                  type="number"
                  :unit="L('分钟', 'min')"
                  input-class="font-mono tabular-nums"
                  class="w-32 shrink-0 text-sm"
                  :aria-label="L('快速巡检间隔（分钟）', 'Fast Check interval (min)')"
                  @input="settings.canaryLevel1IntervalMinutes = readNumberInput($event, settings.canaryLevel1IntervalMinutes)"
                  @blur="
                    settings.canaryLevel1IntervalMinutes = clampMinInt(settings.canaryLevel1IntervalMinutes, 1, intervalDrafts.level1 || 5);
                    syncIntervalBlur($event, settings.canaryLevel1IntervalMinutes);
                  "
                />
                <div class="grid w-full grid-cols-3 gap-1 rounded-card border border-line bg-surface-muted p-1 text-xs font-semibold sm:inline-flex sm:w-auto sm:max-w-full sm:flex-wrap" role="group" :aria-label="L('快速巡检间隔预设', 'Fast check interval presets')">
                  <button
                    v-for="minutes in INTERVAL_CHIPS"
                    :key="minutes"
                    type="button"
                    class="min-w-0 max-w-full truncate rounded-full px-3 py-1 text-center font-mono tabular-nums transition"
                    :class="settings.canaryLevel1IntervalMinutes === minutes ? 'bg-primary text-ink-inverse shadow-sm' : 'text-ink-muted hover:text-ink'"
                    :aria-pressed="settings.canaryLevel1IntervalMinutes === minutes"
                    @click="setIntervalMinutes('level1', minutes)"
                  >
                    {{ formatCanaryInterval(minutes) }}
                  </button>
                </div>
              </div>
            </div>

            <div class="space-y-3 px-4 py-3">
              <div class="flex flex-wrap items-center justify-between gap-2">
                <div class="flex min-w-0 items-center">
                  <label class="flex min-w-0 items-center gap-2.5 text-sm font-medium text-ink">
                    <input :checked="settings.canaryLevel2TriggerMode !== 'disabled'" type="checkbox" class="h-4 w-4 shrink-0 rounded border-line-strong text-primary focus:ring-primary" @change="level2TriggerModeModel = settings.canaryLevel2TriggerMode === 'disabled' ? 'interval' : 'disabled'" />
                    <span>{{ L("线上测速", "Live Speed Test") }}</span>
                  </label>
                  <span class="ui-tip">
                    <span tabindex="0" class="ui-tip-trigger" :aria-label="L('线上测速说明', 'Live Speed Test info')">?</span>
                    <span role="tooltip" class="ui-tip-body">{{ L("淘汰变慢或失效的线上 IP。", "Prunes slow or dead live IPs.") }}</span>
                  </span>
                </div>
                <span v-if="settings.canaryLevel2TriggerMode === 'disabled'" class="text-xs text-ink-faint">{{ L("未启用", "Off") }}</span>
                <select v-else v-model="level2TriggerModeModel" class="ui-field w-full shrink-0 text-xs sm:w-auto" :aria-label="L('线上测速触发方式', 'Live Speed Test trigger')">
                  <option value="interval">{{ L("固定间隔", "Fixed Interval") }}</option>
                  <option value="daily">{{ L("每日固定时间", "Daily Times") }}</option>
                </select>
              </div>
              <div v-if="settings.canaryLevel2TriggerMode === 'interval'" class="flex flex-wrap items-center gap-3 pl-6">
                <span class="text-xs text-ink-muted">{{ L("间隔", "Every") }}</span>
                <UiInput
                  :model-value="settings.canaryLevel2IntervalMinutes"
                  min="1"
                  type="number"
                  :unit="L('分钟', 'min')"
                  input-class="font-mono tabular-nums"
                  class="w-32 shrink-0 text-sm"
                  :aria-label="L('线上测速间隔（分钟）', 'Live Speed Test interval (min)')"
                  @input="settings.canaryLevel2IntervalMinutes = readNumberInput($event, settings.canaryLevel2IntervalMinutes)"
                  @blur="
                    settings.canaryLevel2IntervalMinutes = clampMinInt(settings.canaryLevel2IntervalMinutes, 1, intervalDrafts.level2 || 60);
                    syncIntervalBlur($event, settings.canaryLevel2IntervalMinutes);
                  "
                />
                <div class="grid w-full grid-cols-3 gap-1 rounded-card border border-line bg-surface-muted p-1 text-xs font-semibold sm:inline-flex sm:w-auto sm:max-w-full sm:flex-wrap" role="group" :aria-label="L('线上测速间隔预设', 'Live speed test interval presets')">
                  <button
                    v-for="minutes in INTERVAL_CHIPS"
                    :key="minutes"
                    type="button"
                    class="min-w-0 max-w-full truncate rounded-full px-3 py-1 text-center font-mono tabular-nums transition"
                    :class="settings.canaryLevel2IntervalMinutes === minutes ? 'bg-primary text-ink-inverse shadow-sm' : 'text-ink-muted hover:text-ink'"
                    :aria-pressed="settings.canaryLevel2IntervalMinutes === minutes"
                    @click="setIntervalMinutes('level2', minutes)"
                  >
                    {{ formatCanaryInterval(minutes) }}
                  </button>
                </div>
              </div>
              <div v-else-if="settings.canaryLevel2TriggerMode === 'daily'" class="pl-6">
                <CanaryTimeListInput :model-value="settings.canaryLevel2DailyTimes" :suggestions="LEVEL2_TIME_SUGGESTIONS" @update:model-value="settings.canaryLevel2DailyTimes = $event" @blur="$emit('scheduler-daily-times-blur', 'level2')" />
              </div>
            </div>

            <div class="space-y-3 px-4 py-3">
              <div class="flex flex-wrap items-center justify-between gap-2">
                <div class="flex min-w-0 items-center">
                  <label class="flex min-w-0 items-center gap-2.5 text-sm font-medium text-ink">
                    <input :checked="settings.schedulerTriggerMode !== 'disabled'" type="checkbox" class="h-4 w-4 shrink-0 rounded border-line-strong text-primary focus:ring-primary" @change="schedulerTriggerModeModel = settings.schedulerTriggerMode === 'disabled' ? 'interval' : 'disabled'" />
                    <span>{{ L("全量补货", "Full Replenish") }}</span>
                  </label>
                  <span class="ui-tip">
                    <span tabindex="0" class="ui-tip-trigger" :aria-label="L('全量补货说明', 'Full Replenish info')">?</span>
                    <span role="tooltip" class="ui-tip-body">{{ L("重测 IP 池并更新 DNS。", "Re-probes the IP pool and updates DNS.") }}</span>
                  </span>
                </div>
                <span v-if="settings.schedulerTriggerMode === 'disabled'" class="text-xs text-ink-faint">{{ L("仅按需自动唤醒", "Auto wake-up only") }}</span>
                <select v-else v-model="schedulerTriggerModeModel" class="ui-field w-full shrink-0 text-xs sm:w-auto" :aria-label="L('全量补货触发方式', 'Full Replenish trigger')">
                  <option value="interval">{{ L("固定间隔", "Fixed Interval") }}</option>
                  <option value="daily">{{ L("每日固定时间", "Daily Times") }}</option>
                </select>
              </div>
              <div v-if="settings.schedulerTriggerMode === 'interval'" class="flex flex-wrap items-center gap-3 pl-6">
                <span class="text-xs text-ink-muted">{{ L("间隔", "Every") }}</span>
                <UiInput
                  :model-value="settings.schedulerIntervalMinutes"
                  min="1"
                  type="number"
                  :unit="L('分钟', 'min')"
                  input-class="font-mono tabular-nums"
                  class="w-32 shrink-0 text-sm"
                  :aria-label="L('全量补货间隔（分钟）', 'Full Replenish interval (min)')"
                  @input="settings.schedulerIntervalMinutes = readNumberInput($event, settings.schedulerIntervalMinutes)"
                  @blur="
                    settings.schedulerIntervalMinutes = clampMinInt(settings.schedulerIntervalMinutes, 1, intervalDrafts.level3 || 60);
                    syncIntervalBlur($event, settings.schedulerIntervalMinutes);
                  "
                />
                <span v-if="settings.schedulerIntervalMinutes >= 60" class="font-mono text-xs tabular-nums text-ink-muted">= {{ formatCanaryInterval(settings.schedulerIntervalMinutes) }}</span>
                <div class="grid w-full grid-cols-3 gap-1 rounded-card border border-line bg-surface-muted p-1 text-xs font-semibold sm:inline-flex sm:w-auto sm:max-w-full sm:flex-wrap" role="group" :aria-label="L('全量补货间隔预设', 'Full replenish interval presets')">
                  <button
                    v-for="minutes in INTERVAL_CHIPS"
                    :key="minutes"
                    type="button"
                    class="min-w-0 max-w-full truncate rounded-full px-3 py-1 text-center font-mono tabular-nums transition"
                    :class="settings.schedulerIntervalMinutes === minutes ? 'bg-primary text-ink-inverse shadow-sm' : 'text-ink-muted hover:text-ink'"
                    :aria-pressed="settings.schedulerIntervalMinutes === minutes"
                    @click="setIntervalMinutes('level3', minutes)"
                  >
                    {{ formatCanaryInterval(minutes) }}
                  </button>
                </div>
              </div>
              <div v-else-if="settings.schedulerTriggerMode === 'daily'" class="pl-6">
                <CanaryTimeListInput :model-value="settings.schedulerDailyTimes" :suggestions="LEVEL3_TIME_SUGGESTIONS" @update:model-value="settings.schedulerDailyTimes = $event" @blur="$emit('scheduler-daily-times-blur', 'level3')" />
              </div>
            </div>
          </div>
        </section>

        <div class="rounded-card border border-line bg-surface">
          <details class="probe-stage">
            <summary class="settings-summary flex cursor-pointer items-center justify-between gap-3 bg-surface-soft px-4 py-2.5 transition hover:bg-surface-hover">
              <span class="min-w-0 text-sm font-semibold text-ink">{{ L("高级保护与输出设置", "Advanced Protection & Output") }}</span>
              <span class="flex shrink-0 items-center gap-2 sm:gap-3">
                <span class="font-mono text-xs tabular-nums text-ink-muted">{{ advancedSummary }}</span>
                <IconPhCaretDown class="probe-stage-caret shrink-0 text-ink-faint" width="16" height="16" aria-hidden="true" />
              </span>
            </summary>
            <div class="space-y-5 border-t border-line-subtle p-4 sm:p-5">
              <div class="grid gap-x-6 gap-y-4 text-sm md:grid-cols-2">
                <div class="min-w-0 space-y-1.5">
                  <div class="flex items-center">
                    <label for="canary-fail-threshold" class="text-sm font-medium text-ink-secondary">{{ L("连续异常几次后剔除", "Prune After Consecutive Failures") }}</label>
                    <span class="ui-tip">
                      <span tabindex="0" class="ui-tip-trigger" :aria-label="L('连续异常剔除说明', 'Prune threshold info')">?</span>
                      <span role="tooltip" class="ui-tip-body">{{ L("默认 3 次，避免单次网络抖动误删记录。", "Default 3 to avoid pruning on transient glitches.") }}</span>
                    </span>
                  </div>
                  <input
                    id="canary-fail-threshold"
                    :value="settings.canaryLevel1FailThreshold"
                    min="1"
                    type="number"
                    class="ui-field font-mono tabular-nums"
                    @input="settings.canaryLevel1FailThreshold = readNumberInput($event, settings.canaryLevel1FailThreshold)"
                    @blur="settings.canaryLevel1FailThreshold = clampMinInt(settings.canaryLevel1FailThreshold, 1, 3)"
                  />
                </div>

                <div class="min-w-0 space-y-1.5" :class="{ 'opacity-50': !liveSpeedEnabled }">
                  <div class="flex items-center">
                    <label for="canary-live-speed-floor" class="text-sm font-medium text-ink-secondary">{{ L("线上测速淘汰阈值（MB/s）", "Live Speed Test Threshold (MB/s)") }}</label>
                    <span class="ui-tip ui-tip-end">
                      <span tabindex="0" class="ui-tip-trigger" :aria-label="L('线上测速淘汰阈值说明', 'Live speed threshold info')">?</span>
                      <span role="tooltip" class="ui-tip-body">{{
                        L(
                          "仅用于单独抬高 2 级主门槛：实际生效取 max(此值, 探测策略 → 第三阶段的第一速度下限)。第二速度（补足下限）不在此单设，直接复用第三阶段（仅完整模式、目标 IP 数 > 0 且 0 < 第二速度 < 实际生效主门槛时生效；2 级仍测完所有线上 IP 并保留全部达主门槛 IP）。",
                          "Raises only the Level 2 primary floor: effective = max(this value, Stage 3 primary floor). Second speed (backfill) directly reuses Stage 3 (active only in Full Mode when Stop After Successes > 0 and 0 < fallback < effective floor; Level 2 still probes all live IPs and keeps all meeting the primary floor).",
                        )
                      }}</span>
                    </span>
                  </div>
                  <input
                    id="canary-live-speed-floor"
                    :value="settings.canaryLevel2MinDownloadMBs"
                    min="0"
                    step="0.5"
                    type="number"
                    class="ui-field font-mono tabular-nums disabled:cursor-not-allowed disabled:bg-disabled"
                    :disabled="!liveSpeedEnabled"
                    @input="settings.canaryLevel2MinDownloadMBs = readNumberInput($event, settings.canaryLevel2MinDownloadMBs)"
                    @blur="settings.canaryLevel2MinDownloadMBs = clampMinNumber(settings.canaryLevel2MinDownloadMBs, 0)"
                  />
                  <p v-if="!liveSpeedEnabled" class="text-xs text-ink-muted">{{ L("未启用线上测速", "Live Speed Test disabled") }}</p>
                  <p v-else class="text-xs text-ink-muted">
                    {{ L("实际生效：", "Effective: ") }}<span class="font-mono tabular-nums text-ink-secondary">{{ level2EffectiveMinSpeed }} MB/s</span>
                    <template v-if="level2FallbackActive"> · {{ L("补足区间 ", "Backfill ") }}<span class="font-mono tabular-nums">{{ settings.fallbackMinDownloadMBs }}–{{ level2EffectiveMinSpeed }} MB/s</span>{{ L("（复用第三阶段）", " (from Stage 3)") }}</template>
                    <template v-else> · {{ level2FallbackInactiveHint }}</template>
                  </p>
                </div>

                <div class="min-w-0 space-y-1.5">
                  <div class="flex items-center">
                    <label for="canary-min-keep-ips" class="text-sm font-medium text-ink-secondary">{{ L("最低保留有效 IP 数", "Minimum Healthy IPs") }}</label>
                    <span class="ui-tip">
                      <span tabindex="0" class="ui-tip-trigger" :aria-label="L('最低保留 IP 数说明', 'Minimum healthy IPs info')">?</span>
                      <span role="tooltip" class="ui-tip-body">{{ L("单域名有效 A/AAAA 数量低于此阈值时自动唤醒全量补货（默认 1）。", "Triggers Full Replenish when a domain's valid A/AAAA count drops below this threshold (default 1).") }}</span>
                    </span>
                  </div>
                  <input id="canary-min-keep-ips" :value="settings.canaryMinKeepIPs" min="1" type="number" class="ui-field font-mono tabular-nums" @input="settings.canaryMinKeepIPs = readNumberInput($event, settings.canaryMinKeepIPs)" @blur="settings.canaryMinKeepIPs = clampMinInt(settings.canaryMinKeepIPs, 1, 1)" />
                </div>

                <div class="min-w-0 space-y-1.5">
                  <div class="flex items-center">
                    <label for="canary-cooldown-minutes" class="text-sm font-medium text-ink-secondary">{{ L("补货后冷静期（分钟）", "Cooldown After Replenish (min)") }}</label>
                    <span class="ui-tip ui-tip-end">
                      <span tabindex="0" class="ui-tip-trigger" :aria-label="L('补货后冷静期说明', 'Cooldown info')">?</span>
                      <span role="tooltip" class="ui-tip-body">{{ L("补货完成或全量不合格后进入冷却期，防止反复唤醒死循环。", "Cooldown after replenish or zero-pass run to prevent rapid retry loops.") }}</span>
                    </span>
                  </div>
                  <input
                    id="canary-cooldown-minutes"
                    :value="settings.canaryCooldownMinutes"
                    min="0"
                    type="number"
                    class="ui-field font-mono tabular-nums"
                    @input="settings.canaryCooldownMinutes = readNumberInput($event, settings.canaryCooldownMinutes)"
                    @blur="settings.canaryCooldownMinutes = clampMinInt(settings.canaryCooldownMinutes, 0, 30)"
                  />
                </div>
              </div>

              <div class="grid gap-x-8 gap-y-3 border-t border-line-subtle pt-4 md:grid-cols-2">
                <div class="flex min-w-0 items-center md:col-span-2">
                  <label class="flex min-w-0 items-center gap-2.5">
                    <input v-model="settings.canaryDisableLevel3DuringPeakHours" type="checkbox" class="h-4 w-4 shrink-0 rounded border-line-strong text-primary focus:ring-primary" />
                    <span class="text-sm font-medium text-ink">{{ L("晚高峰暂停全量补货", "Pause Full Replenish During Peak Hours") }}</span>
                  </label>
                  <span class="ml-2 font-mono text-xs tabular-nums text-ink-muted">{{ CANARY_PEAK_HOURS_LABEL }}</span>
                  <span class="ui-tip">
                    <span tabindex="0" class="ui-tip-trigger" :aria-label="L('晚高峰说明', 'Peak hours info')">?</span>
                    <span role="tooltip" class="ui-tip-body">{{
                      L("高峰期：每天 {window}（本地时间 {zone}）。开启后此时段仅保留快速巡检、线上测速与剔除。", "Peak hours: {window} daily (local time {zone}). Only Fast Check, Live Speed Test, and pruning run during this window.", { window: CANARY_PEAK_HOURS_LABEL, zone: timeZoneLabel })
                    }}</span>
                  </span>
                </div>

                <div class="flex min-w-0 items-center">
                  <label class="flex min-w-0 items-center gap-2.5">
                    <input v-model="settings.schedulerAutoDnsPush" type="checkbox" class="h-4 w-4 shrink-0 rounded border-line-strong text-primary focus:ring-primary" />
                    <span class="text-sm font-medium text-ink">{{ L("测速成功后自动推送 DNS 记录", "Auto-Push DNS After Probe") }}</span>
                  </label>
                  <span class="ui-tip">
                    <span tabindex="0" class="ui-tip-trigger" :aria-label="L('自动推送 DNS 说明', 'Auto-push DNS info')">?</span>
                    <span role="tooltip" class="ui-tip-body">{{ L("写入上方勾选的托管平台；取消勾选后仅手动推送与自动唤醒的全量补货会写 DNS。", "Writes to the selected managed providers; when unchecked, only manual pushes and auto-triggered Full Replenish write DNS.") }}</span>
                  </span>
                </div>

                <div class="min-w-0 space-y-1" :class="{ 'opacity-50': githubExportDisabled }">
                  <div class="flex min-w-0 items-center">
                    <label class="flex min-w-0 items-center gap-2.5">
                      <input v-model="settings.schedulerAutoGithubExport" type="checkbox" class="h-4 w-4 shrink-0 rounded border-line-strong text-primary focus:ring-primary" :disabled="githubExportDisabled" />
                      <span class="text-sm font-medium text-ink">{{ L("DNS 推送后自动导出 GitHub", "Auto-Export to GitHub After DNS") }}</span>
                    </label>
                    <span class="ui-tip ui-tip-end">
                      <span tabindex="0" class="ui-tip-trigger" :aria-label="L('自动导出 GitHub 说明', 'Auto-export GitHub info')">?</span>
                      <span role="tooltip" class="ui-tip-body">{{ L("失败仅记录状态，不影响已完成的 DNS 推送结果。", "Failures are logged without affecting completed DNS pushes.") }}</span>
                    </span>
                  </div>
                  <p v-if="!githubConfigured" class="pl-6 text-xs text-ink-muted">{{ L("未配置 GitHub（Owner/Repo/Token）", "GitHub not configured (Owner/Repo/Token)") }}</p>
                  <p v-else-if="!settings.schedulerAutoDnsPush" class="pl-6 text-xs text-ink-muted">{{ L("需先开启自动推送 DNS 记录", "Requires auto-push DNS to be enabled") }}</p>
                </div>
              </div>
            </div>
          </details>
        </div>
      </template>
    </div>
  </details>
</template>
