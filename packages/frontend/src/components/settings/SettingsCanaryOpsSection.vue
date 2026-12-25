<script setup vapor lang="ts">
import { computed, onBeforeUnmount, ref, watch } from "vue";
import { PhCaretDown, PhGauge, PhLightning } from "@phosphor-icons/vue";
import type { AppInfo, SchedulerStatus } from "../../lib/bridge";
import type { CanaryLevel1TriggerMode, CanaryLevel2TriggerMode, SchedulerTriggerMode, SettingsForm } from "../../lib/config/settingsForm";
import { applyCanaryOpsPreset, canaryOpsPolicySummary, canaryOpsPresetLabel, canaryOpsPresetOptions, detectCanaryOpsPreset, formatCanaryInterval, type CanaryOpsBuiltinPresetId } from "../../lib/config/canaryOpsPresets";
import { currentLocalMinutes, formatLocalTimeZoneLabel } from "../../lib/app/time";
import { schedulerDailyTimesFromText } from "../../lib/app/valueCoerce";
import { L } from "../../lib/i18n";
import CanaryTimeListInput from "./CanaryTimeListInput.vue";
import { canaryProviderDisplayTitle, canaryProviderTags, isMaskedSecretValue, schedulerMessageText, statusText, workflowLabel, type SettingsSectionController, type SettingsTimestampFormatOptions } from "./types";

const props = defineProps<{
  appInfo: AppInfo;
  formatTimestamp: (value: string, options?: SettingsTimestampFormatOptions) => string;
  runningLevel?: string | null;
  schedulerStatus: SchedulerStatus | null;
  sections: SettingsSectionController;
  settings: SettingsForm;
}>();

defineEmits<{
  (event: "run-scheduler-level", level: string): void;
  (event: "scheduler-daily-times-blur"): void;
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
const policySummary = computed(() => canaryOpsPolicySummary(props.settings, selectedEnabledProviders.value.length));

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

onBeforeUnmount(stopStatusTickTimer);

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

const statusPillTone = computed(() => {
  if (!props.settings.schedulerEnabled) return "ui-pill-subtle";
  if (FAILED_WORKFLOW_STAGES.has(props.schedulerStatus?.workflow_stage || "")) return "ui-pill-danger";
  if (cooldownRemainingMinutes.value > 0) return "ui-pill-warning";
  if (alertActive.value) return "ui-pill-danger";
  return "ui-pill-subtle";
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
    return L("Android 使用系统 WorkManager 调度；触发时间可能受省电策略影响，建议放行电池优化。", "Uses Android WorkManager; disable battery optimization for reliable timing.");
  }
  if (isWebUIDesktopShell.value) {
    return L("WebUI 服务进程常驻时生效；关闭浏览器后仍由 Docker 服务调度。", "Runs in the Docker WebUI service even after closing the browser.");
  }
  return L("应用进程和托盘常驻时生效；窗口关闭后仍由桌面进程调度。", "Runs while the desktop app or tray process is active, even when the window is closed.");
});

const timeZoneLabel = computed(() => formatLocalTimeZoneLabel());

const peakHoursActive = computed(() => {
  if (!props.settings.canaryDisableLevel3DuringPeakHours) return false;
  const minutes = currentLocalMinutes();
  return minutes >= 19 * 60 + 30 || minutes < 60;
});

const observedAbnormalIPs = computed(() => {
  const counts = props.schedulerStatus?.level1_fail_counts || {};
  return Object.entries(counts)
    .filter(([, count]) => count > 0)
    .sort((a, b) => b[1] - a[1]);
});

const levelTimeline = computed(() => {
  const status = props.schedulerStatus;
  return [
    { key: "level1", label: L("快速巡检", "Fast Check"), lastAt: status?.level1_last_run_at || "", nextAt: status?.level1_next_run_at || "" },
    { key: "level2", label: L("线上测速", "Live Speed Test"), lastAt: status?.level2_last_run_at || "", nextAt: status?.level2_next_run_at || "" },
    { key: "level3", label: L("全量补货", "Full Replenish"), lastAt: status?.level3_last_run_at || "", nextAt: status?.level3_next_run_at || "" },
  ];
});

const githubConfigured = computed(() => {
  const s = props.settings;
  const token = s.githubToken.trim();
  return Boolean(s.githubOwner.trim() && s.githubRepo.trim() && s.githubBranch.trim() && s.githubPathTemplate.trim() && token && !isMaskedSecretValue(token));
});

const level2EffectiveMinSpeed = computed(() => Math.max(props.settings.canaryLevel2MinDownloadMBs || 0, props.settings.minDownloadMBs || 0));

const level1TriggerModeModel = computed({
  get: () => props.settings.canaryLevel1TriggerMode,
  set: (mode: CanaryLevel1TriggerMode) => {
    props.settings.canaryLevel1TriggerMode = mode;
    if (mode === "interval") {
      if (!Number.isFinite(props.settings.canaryLevel1IntervalMinutesDraft) || props.settings.canaryLevel1IntervalMinutesDraft <= 0) {
        props.settings.canaryLevel1IntervalMinutesDraft = props.settings.canaryLevel1IntervalMinutes > 0 ? props.settings.canaryLevel1IntervalMinutes : 5;
      }
      if (!Number.isFinite(props.settings.canaryLevel1IntervalMinutes) || props.settings.canaryLevel1IntervalMinutes <= 0) {
        props.settings.canaryLevel1IntervalMinutes = props.settings.canaryLevel1IntervalMinutesDraft;
      }
      return;
    }
    if (Number.isFinite(props.settings.canaryLevel1IntervalMinutes) && props.settings.canaryLevel1IntervalMinutes > 0) {
      props.settings.canaryLevel1IntervalMinutesDraft = props.settings.canaryLevel1IntervalMinutes;
    }
    props.settings.canaryLevel1IntervalMinutes = 0;
  },
});

const level2TriggerModeModel = computed({
  get: () => props.settings.canaryLevel2TriggerMode,
  set: (mode: CanaryLevel2TriggerMode) => {
    props.settings.canaryLevel2TriggerMode = mode;
    if (mode === "interval") {
      props.settings.canaryLevel2DailyTimes = "";
      if (!Number.isFinite(props.settings.canaryLevel2IntervalMinutesDraft) || props.settings.canaryLevel2IntervalMinutesDraft <= 0) {
        props.settings.canaryLevel2IntervalMinutesDraft = props.settings.canaryLevel2IntervalMinutes > 0 ? props.settings.canaryLevel2IntervalMinutes : 60;
      }
      if (!Number.isFinite(props.settings.canaryLevel2IntervalMinutes) || props.settings.canaryLevel2IntervalMinutes <= 0) {
        props.settings.canaryLevel2IntervalMinutes = props.settings.canaryLevel2IntervalMinutesDraft;
      }
      return;
    }
    if (mode === "disabled") {
      props.settings.canaryLevel2IntervalMinutes = 0;
      props.settings.canaryLevel2DailyTimes = "";
      return;
    }
    if (Number.isFinite(props.settings.canaryLevel2IntervalMinutes) && props.settings.canaryLevel2IntervalMinutes > 0) {
      props.settings.canaryLevel2IntervalMinutesDraft = props.settings.canaryLevel2IntervalMinutes;
    }
    props.settings.canaryLevel2IntervalMinutes = 0;
  },
});

const schedulerTriggerModeModel = computed({
  get: () => props.settings.schedulerTriggerMode,
  set: (mode: SchedulerTriggerMode) => {
    props.settings.schedulerTriggerMode = mode;
    if (mode === "interval") {
      props.settings.schedulerDailyTimes = "";
      if (!Number.isFinite(props.settings.schedulerIntervalMinutesDraft) || props.settings.schedulerIntervalMinutesDraft <= 0) {
        props.settings.schedulerIntervalMinutesDraft = props.settings.schedulerIntervalMinutes > 0 ? props.settings.schedulerIntervalMinutes : 60;
      }
      if (!Number.isFinite(props.settings.schedulerIntervalMinutes) || props.settings.schedulerIntervalMinutes <= 0) {
        props.settings.schedulerIntervalMinutes = props.settings.schedulerIntervalMinutesDraft;
      }
      return;
    }
    if (mode === "disabled") {
      props.settings.schedulerIntervalMinutes = 0;
      props.settings.schedulerDailyTimes = "";
      return;
    }
    if (Number.isFinite(props.settings.schedulerIntervalMinutes) && props.settings.schedulerIntervalMinutes > 0) {
      props.settings.schedulerIntervalMinutesDraft = props.settings.schedulerIntervalMinutes;
    }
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
  if (target === "level1") {
    props.settings.canaryLevel1IntervalMinutes = minutes;
    props.settings.canaryLevel1IntervalMinutesDraft = minutes;
    return;
  }
  if (target === "level2") {
    props.settings.canaryLevel2IntervalMinutes = minutes;
    props.settings.canaryLevel2IntervalMinutesDraft = minutes;
    return;
  }
  props.settings.schedulerIntervalMinutes = minutes;
  props.settings.schedulerIntervalMinutesDraft = minutes;
}

function isRunningLevel(level: string) {
  return props.runningLevel === level;
}
</script>

<template>
  <details v-if="schedulerAvailable" :open="sections.isOpen('canaryOps')" class="border-b border-slate-200 last:border-b-0" @toggle="sections.syncOpen('canaryOps', $event)">
    <summary class="settings-summary flex cursor-pointer items-center justify-between gap-3 bg-slate-50/70 px-4 py-2.5 transition hover:bg-slate-100/70 sm:px-5 sm:py-3 lg:px-5 lg:py-2.5">
      <h3 class="flex shrink-0 items-center whitespace-nowrap text-sm font-semibold text-slate-800 sm:text-lg">
        <PhGauge class="mr-2 shrink-0 text-cf" size="20" />
        {{ L("自动运维", "Automation") }}
      </h3>
      <div class="flex min-w-0 items-center gap-2 sm:gap-3">
        <span class="ui-pill" :class="statusPillTone">{{ statusPill }}</span>
        <PhCaretDown class="shrink-0 text-slate-400 transition" :class="sections.isOpen('canaryOps') ? 'rotate-180' : ''" size="18" />
      </div>
    </summary>
    <div v-if="sections.isMounted('canaryOps')" class="space-y-3 border-t border-slate-100 p-3 sm:space-y-4 sm:p-4 lg:space-y-3 lg:p-4">
      <button type="button" class="flex w-full items-center justify-between gap-4 rounded-xl border border-slate-200 bg-slate-50/70 px-3 py-2.5 text-left sm:px-4 sm:py-3" role="switch" :aria-checked="settings.schedulerEnabled" @click="toggleSchedulerEnabled">
        <span class="min-w-0">
          <span class="block text-sm font-medium text-slate-700">{{ L("开启自动运维（健康巡检 + 定时更新）", "Enable Automation (health checks + scheduled updates)") }}</span>
          <span class="text-xs text-slate-500">{{ schedulerPlatformHint }}</span>
        </span>
        <span class="relative inline-flex h-6 w-11 shrink-0 items-center rounded-full transition" :class="settings.schedulerEnabled ? 'bg-primary' : 'bg-slate-300'">
          <span class="absolute left-[2px] top-[2px] h-5 w-5 rounded-full bg-white shadow transition" :class="settings.schedulerEnabled ? 'translate-x-5' : 'translate-x-0'"></span>
        </span>
      </button>

      <div v-if="schedulerStatus?.last_alert_message" class="break-words rounded-xl border px-3 py-2.5 text-xs sm:px-4 sm:py-3" :class="alertActive ? 'border-rose-200 bg-rose-50 text-rose-700' : 'border-slate-200 bg-slate-50 text-slate-600'">
        <span class="font-medium">{{ L("最近告警：", "Last alert: ") }}</span>{{ schedulerStatus.last_alert_message }}
        <span v-if="schedulerStatus.last_alert_at" class="ml-1 text-slate-400">· {{ formatTimestamp(schedulerStatus.last_alert_at) }}</span>
      </div>

      <template v-if="settings.schedulerEnabled">
        <div class="rounded-xl border border-slate-200 bg-slate-50/70 p-3 sm:p-4">
          <div class="flex flex-wrap items-center justify-between gap-2">
            <span class="text-sm font-semibold text-slate-700">{{ L("托管平台（已选 {selected}/{total}）", "Managed Providers ({selected}/{total} selected)", { selected: selectedEnabledProviders.length, total: enabledDnsProviders.length }) }}</span>
            <div class="flex flex-wrap items-center gap-2 text-xs font-semibold">
              <button v-if="enabledDnsProviders.length > 0" type="button" class="ui-chip max-w-full whitespace-nowrap" @click="toggleAllProviders">
                {{ allProvidersSelected ? L("取消全选", "Clear") : L("全选", "Select All") }}
              </button>
              <button type="button" class="ui-chip max-w-full whitespace-nowrap" @click="openDnsProviders">
                {{ L("去管理 DNS 平台", "Manage DNS Providers") }}
              </button>
            </div>
          </div>
          <p class="mt-1 text-xs text-slate-500">{{ L("1·2 级巡检与 3 级补货都只作用于勾选平台的主域名及已启用分流规则。", "Level 1/2 checks and Level 3 replenishment only touch selected providers' primary domains and active routing rules.") }}</p>
          <div v-if="enabledDnsProviders.length === 0" class="mt-3 rounded-lg border border-dashed border-slate-300 bg-white px-3 py-2 text-xs text-slate-500">
            {{ L("暂无已启用的 DNS 解析平台，请先在「网络与任务 → 域名解析平台配置」中启用平台。", "No enabled DNS providers. Enable one under Network & Tasks -> DNS Providers.") }}
          </div>
          <div v-else class="mt-3 grid gap-2 sm:grid-cols-2">
            <label v-for="card in enabledProviderCards" :key="card.provider.id" class="flex min-w-0 items-start gap-3 rounded-xl border border-slate-200 bg-white px-3 py-2.5 text-sm text-slate-700 sm:px-4 sm:py-3">
              <input :checked="isProviderSelected(card.provider.id)" type="checkbox" class="mt-0.5 h-4 w-4 shrink-0 rounded border-slate-300 text-primary focus:ring-primary" @change="toggleProviderSelection(card.provider.id)" />
              <span class="min-w-0">
                <span class="block break-all text-sm font-medium text-slate-700">{{ canaryProviderDisplayTitle(card.provider) }}</span>
                <span class="mt-1 flex flex-wrap gap-1">
                  <span class="ui-pill ui-pill-subtle max-w-full">{{ card.tags.scopeLabel }}</span>
                  <span class="ui-pill max-w-full" :class="card.tags.cnameOverwrite ? 'ui-pill-warning' : 'ui-pill-subtle'">{{ card.tags.cnameLabel }}</span>
                </span>
              </span>
            </label>
          </div>
          <p v-if="selectedEnabledProviders.length === 0" class="mt-2 text-xs text-amber-600">{{ L("未勾选任何维护平台，1·2 级巡检与 3 级 DNS 回写都不会生效。", "No provider selected; Level 1/2 checks and Level 3 DNS writes will not run.") }}</p>
          <p v-else-if="hasCnameSkippedProviders" class="mt-2 text-xs text-amber-600">{{ L("未开启「允许修改 CNAME」的平台遇到 CNAME 记录会跳过，不会修改。", "Providers without CNAME overwrite skip CNAME records.") }}</p>
        </div>

        <div class="rounded-xl border border-slate-200 bg-slate-50/70 p-3 sm:p-4">
          <div class="flex flex-wrap items-center justify-between gap-2">
            <span class="text-sm font-semibold text-slate-700">{{ L("策略预设", "Strategy Preset") }}</span>
            <span v-if="presetId === 'custom'" class="text-xs text-slate-500">{{ presetLabel }}</span>
          </div>
          <div class="mt-3 inline-flex max-w-full flex-wrap gap-1 rounded-2xl border border-slate-200 bg-slate-100 p-1 text-sm font-semibold lg:text-xs" role="group" :aria-label="L('策略预设', 'Strategy Preset')">
            <button
              v-for="preset in presetOptions"
              :key="preset.id"
              type="button"
              class="min-w-0 max-w-full truncate rounded-full px-4 py-2 transition lg:px-3 lg:py-1.5"
              :class="presetId === preset.id ? 'bg-white text-slate-900 shadow-sm' : 'text-slate-500 hover:text-slate-700'"
              :aria-pressed="presetId === preset.id"
              :title="preset.description"
              @click="applyPreset(preset.id)"
            >
              {{ preset.label }}
            </button>
          </div>
          <p class="mt-2 text-xs text-slate-500">{{ L("选择预设会覆盖下方三级规则与保护参数，可继续手动微调。", "Choosing a preset overwrites the rules and protection values below; you can still tweak them.") }}</p>
          <p class="mt-2 rounded-lg border border-slate-200 bg-white px-3 py-2 text-xs text-slate-600">{{ policySummary }}</p>
        </div>

        <div class="space-y-3 rounded-xl border border-slate-200 bg-slate-50/70 p-3 sm:p-4">
          <span class="block text-sm font-semibold text-slate-700">{{ L("触发规则", "Trigger Rules") }}</span>

          <div class="rounded-xl border border-slate-200 bg-white p-3">
            <label class="flex min-w-0 items-start gap-2 text-sm font-medium text-slate-700 sm:items-center">
              <input :checked="settings.canaryLevel1TriggerMode === 'interval'" type="checkbox" class="mt-0.5 h-4 w-4 shrink-0 rounded border-slate-300 text-primary focus:ring-primary sm:mt-0" @change="level1TriggerModeModel = settings.canaryLevel1TriggerMode === 'interval' ? 'disabled' : 'interval'" />
              <span>{{ L("快速巡检（仅检查是否被拦截，不测速）", "Fast Check (interception only, no speed test)") }}</span>
            </label>
            <div v-if="settings.canaryLevel1TriggerMode === 'interval'" class="mt-2 flex flex-wrap items-center gap-2">
              <span class="text-xs text-slate-500">{{ L("间隔", "Every") }}</span>
              <span class="ui-input-unit w-32 shrink-0 text-sm">
                <input
                  v-model.number="settings.canaryLevel1IntervalMinutes"
                  min="1"
                  type="number"
                  class="ui-field"
                  :aria-label="L('1 级巡检间隔（分钟）', 'Level 1 interval (min)')"
                  @blur="settings.canaryLevel1IntervalMinutes = clampMinInt(settings.canaryLevel1IntervalMinutes, 1, settings.canaryLevel1IntervalMinutesDraft || 5)"
                />
                <span class="ui-input-unit-label">{{ L("分钟", "min") }}</span>
              </span>
              <div class="grid w-full grid-cols-3 gap-1 rounded-2xl border border-slate-200 bg-slate-100 p-1 text-sm font-semibold sm:inline-flex sm:w-auto sm:max-w-full sm:flex-wrap lg:text-xs" role="group" :aria-label="L('快速巡检间隔预设', 'Fast check interval presets')">
                <button
                  v-for="minutes in INTERVAL_CHIPS"
                  :key="minutes"
                  type="button"
                  class="min-w-0 max-w-full truncate rounded-full px-2 py-2 text-center transition sm:px-3 lg:py-1.5"
                  :class="settings.canaryLevel1IntervalMinutes === minutes ? 'bg-white text-slate-900 shadow-sm' : 'text-slate-500 hover:text-slate-700'"
                  :aria-pressed="settings.canaryLevel1IntervalMinutes === minutes"
                  @click="setIntervalMinutes('level1', minutes)"
                >
                  {{ formatCanaryInterval(minutes) }}
                </button>
              </div>
            </div>
          </div>

          <div class="rounded-xl border border-slate-200 bg-white p-3">
            <div class="flex flex-wrap items-center justify-between gap-2">
              <label class="flex min-w-0 items-start gap-2 text-sm font-medium text-slate-700 sm:items-center">
                <input :checked="settings.canaryLevel2TriggerMode !== 'disabled'" type="checkbox" class="mt-0.5 h-4 w-4 shrink-0 rounded border-slate-300 text-primary focus:ring-primary sm:mt-0" @change="level2TriggerModeModel = settings.canaryLevel2TriggerMode === 'disabled' ? 'interval' : 'disabled'" />
                <span>{{ L("线上测速（淘汰变慢或失效的线上 IP）", "Live Speed Test (prune slow or dead live IPs)") }}</span>
              </label>
              <span v-if="settings.canaryLevel2TriggerMode !== 'disabled'" class="block w-full shrink-0 text-sm sm:w-auto">
                <select v-model="level2TriggerModeModel" class="ui-field w-full sm:w-auto" :aria-label="L('2 级触发方式', 'Level 2 trigger')">
                  <option value="interval">{{ L("固定间隔", "Fixed Interval") }}</option>
                  <option value="daily">{{ L("每日固定时间", "Daily Times") }}</option>
                </select>
              </span>
            </div>
            <div v-if="settings.canaryLevel2TriggerMode === 'interval'" class="mt-2 flex flex-wrap items-center gap-2">
              <span class="text-xs text-slate-500">{{ L("间隔", "Every") }}</span>
              <span class="ui-input-unit w-32 shrink-0 text-sm">
                <input
                  v-model.number="settings.canaryLevel2IntervalMinutes"
                  min="1"
                  type="number"
                  class="ui-field"
                  :aria-label="L('2 级执行间隔（分钟）', 'Level 2 interval (min)')"
                  @blur="settings.canaryLevel2IntervalMinutes = clampMinInt(settings.canaryLevel2IntervalMinutes, 1, settings.canaryLevel2IntervalMinutesDraft || 60)"
                />
                <span class="ui-input-unit-label">{{ L("分钟", "min") }}</span>
              </span>
              <div class="grid w-full grid-cols-3 gap-1 rounded-2xl border border-slate-200 bg-slate-100 p-1 text-sm font-semibold sm:inline-flex sm:w-auto sm:max-w-full sm:flex-wrap lg:text-xs" role="group" :aria-label="L('线上测速间隔预设', 'Live speed test interval presets')">
                <button
                  v-for="minutes in INTERVAL_CHIPS"
                  :key="minutes"
                  type="button"
                  class="min-w-0 max-w-full truncate rounded-full px-2 py-2 text-center transition sm:px-3 lg:py-1.5"
                  :class="settings.canaryLevel2IntervalMinutes === minutes ? 'bg-white text-slate-900 shadow-sm' : 'text-slate-500 hover:text-slate-700'"
                  :aria-pressed="settings.canaryLevel2IntervalMinutes === minutes"
                  @click="setIntervalMinutes('level2', minutes)"
                >
                  {{ formatCanaryInterval(minutes) }}
                </button>
              </div>
            </div>
            <div v-else-if="settings.canaryLevel2TriggerMode === 'daily'" class="mt-2">
              <CanaryTimeListInput :model-value="settings.canaryLevel2DailyTimes" :suggestions="LEVEL2_TIME_SUGGESTIONS" @update:model-value="settings.canaryLevel2DailyTimes = $event" @blur="$emit('scheduler-daily-times-blur')" />
            </div>
          </div>

          <div class="rounded-xl border border-slate-200 bg-white p-3">
            <div class="flex flex-wrap items-center justify-between gap-2">
              <label class="flex min-w-0 items-start gap-2 text-sm font-medium text-slate-700 sm:items-center">
                <input :checked="settings.schedulerTriggerMode !== 'disabled'" type="checkbox" class="mt-0.5 h-4 w-4 shrink-0 rounded border-slate-300 text-primary focus:ring-primary sm:mt-0" @change="schedulerTriggerModeModel = settings.schedulerTriggerMode === 'disabled' ? 'interval' : 'disabled'" />
                <span>{{ L("全量补货（重测 IP 池并更新 DNS）", "Full Replenish (re-probe IP pool and update DNS)") }}</span>
              </label>
              <span v-if="settings.schedulerTriggerMode !== 'disabled'" class="block w-full shrink-0 text-sm sm:w-auto">
                <select v-model="schedulerTriggerModeModel" class="ui-field w-full sm:w-auto" :aria-label="L('3 级触发方式', 'Level 3 trigger')">
                  <option value="interval">{{ L("固定间隔", "Fixed Interval") }}</option>
                  <option value="daily">{{ L("每日固定时间", "Daily Times") }}</option>
                </select>
              </span>
            </div>
            <p v-if="settings.schedulerTriggerMode === 'disabled'" class="mt-1 text-xs text-slate-500">{{ L("仅当有效 IP 低于保留阈值时由 1·2 级自动唤醒。", "Only woken up by Level 1/2 when healthy IPs drop below the keep threshold.") }}</p>
            <div v-if="settings.schedulerTriggerMode === 'interval'" class="mt-2 flex flex-wrap items-center gap-2">
              <span class="text-xs text-slate-500">{{ L("间隔", "Every") }}</span>
              <span class="ui-input-unit w-32 shrink-0 text-sm">
                <input
                  v-model.number="settings.schedulerIntervalMinutes"
                  min="1"
                  type="number"
                  class="ui-field"
                  :aria-label="L('3 级执行间隔（分钟）', 'Level 3 interval (min)')"
                  @blur="settings.schedulerIntervalMinutes = clampMinInt(settings.schedulerIntervalMinutes, 1, settings.schedulerIntervalMinutesDraft || 60)"
                />
                <span class="ui-input-unit-label">{{ L("分钟", "min") }}</span>
              </span>
              <span v-if="settings.schedulerIntervalMinutes >= 60" class="text-xs text-slate-500">= {{ formatCanaryInterval(settings.schedulerIntervalMinutes) }}</span>
              <div class="grid w-full grid-cols-3 gap-1 rounded-2xl border border-slate-200 bg-slate-100 p-1 text-sm font-semibold sm:inline-flex sm:w-auto sm:max-w-full sm:flex-wrap lg:text-xs" role="group" :aria-label="L('全量补货间隔预设', 'Full replenish interval presets')">
                <button
                  v-for="minutes in INTERVAL_CHIPS"
                  :key="minutes"
                  type="button"
                  class="min-w-0 max-w-full truncate rounded-full px-2 py-2 text-center transition sm:px-3 lg:py-1.5"
                  :class="settings.schedulerIntervalMinutes === minutes ? 'bg-white text-slate-900 shadow-sm' : 'text-slate-500 hover:text-slate-700'"
                  :aria-pressed="settings.schedulerIntervalMinutes === minutes"
                  @click="setIntervalMinutes('level3', minutes)"
                >
                  {{ formatCanaryInterval(minutes) }}
                </button>
              </div>
            </div>
            <div v-else-if="settings.schedulerTriggerMode === 'daily'" class="mt-2">
              <CanaryTimeListInput :model-value="settings.schedulerDailyTimes" :suggestions="LEVEL3_TIME_SUGGESTIONS" @update:model-value="settings.schedulerDailyTimes = $event" @blur="$emit('scheduler-daily-times-blur')" />
            </div>
          </div>
        </div>

        <div class="rounded-xl border border-slate-200 bg-white p-3 text-sm text-slate-600 sm:p-4">
          <div class="flex flex-wrap items-center justify-between gap-2">
            <span class="text-sm font-semibold text-slate-700">{{ L("运行状态与试跑", "Runtime Status & Test Runs") }}</span>
            <div class="flex flex-wrap gap-2 text-xs font-semibold">
              <button type="button" class="ui-button ui-button-ghost max-w-full whitespace-nowrap px-4 py-2 text-sm lg:px-3 lg:py-1.5 lg:text-xs" :disabled="!!runningLevel" @click="$emit('run-scheduler-level', 'level1')">
                <PhLightning size="14" class="shrink-0" />
                {{ isRunningLevel("level1") ? L("执行中…", "Running…") : L("立即快速巡检", "Run Fast Check") }}
              </button>
              <button type="button" class="ui-button ui-button-ghost max-w-full whitespace-nowrap px-4 py-2 text-sm lg:px-3 lg:py-1.5 lg:text-xs" :disabled="!!runningLevel" @click="$emit('run-scheduler-level', 'level2')">
                <PhLightning size="14" class="shrink-0" />
                {{ isRunningLevel("level2") ? L("执行中…", "Running…") : L("立即线上测速", "Run Live Speed Test") }}
              </button>
              <button type="button" class="ui-button ui-button-ghost max-w-full whitespace-nowrap px-4 py-2 text-sm lg:px-3 lg:py-1.5 lg:text-xs" :disabled="!!runningLevel" @click="$emit('run-scheduler-level', 'level3')">
                <PhLightning size="14" class="shrink-0" />
                {{ isRunningLevel("level3") ? L("执行中…", "Running…") : L("立即补货", "Run Full Replenish") }}
              </button>
            </div>
          </div>
          <div class="mt-3 grid gap-2 sm:grid-cols-3">
            <div v-for="level in levelTimeline" :key="level.key" class="min-w-0 rounded-lg border border-slate-200 bg-slate-50/70 px-3 py-2">
              <p class="text-xs font-semibold text-slate-600">{{ level.label }}</p>
              <p class="mt-1 tabular-nums text-xs text-slate-500">{{ L("上次：", "Last: ") }}{{ level.lastAt ? formatTimestamp(level.lastAt) : L("未运行", "Never") }}</p>
              <p class="tabular-nums text-xs text-slate-500">{{ L("下次：", "Next: ") }}{{ level.nextAt ? formatTimestamp(level.nextAt) : L("未计划", "Not scheduled") }}</p>
            </div>
          </div>
          <div v-if="cooldownRemainingMinutes > 0 || peakHoursActive || observedAbnormalIPs.length > 0" class="mt-3 flex flex-wrap items-center gap-1.5 text-xs">
            <span v-if="cooldownRemainingMinutes > 0" class="ui-pill ui-pill-warning max-w-full">{{ L("冷却中 · 剩余 {minutes} 分钟", "Cooling down · {minutes} min left", { minutes: cooldownRemainingMinutes }) }}</span>
            <span v-if="peakHoursActive" class="ui-pill ui-pill-subtle max-w-full">{{ L("高峰期静默中（19:30–01:00）", "Peak hours (19:30–01:00)") }}</span>
            <template v-if="observedAbnormalIPs.length > 0">
              <span class="text-xs font-medium text-amber-700">{{ L("观察中异常 IP：", "Watching abnormal IPs:") }}</span>
              <span v-for="[ip, count] in observedAbnormalIPs" :key="ip" class="ui-pill ui-pill-warning max-w-full break-all font-mono">{{ ip }}×{{ count }}</span>
            </template>
          </div>
          <p class="mt-3 break-words text-xs text-slate-700">{{ L("最近消息：", "Last message: ") }}{{ schedulerMessageText(schedulerStatus?.last_message) }}</p>
          <p class="mt-1 text-xs text-slate-500">
            {{ L("巡检 / 剔除 / 唤醒：", "Checked / Pruned / Wake-up: ") }}{{ schedulerStatus?.last_inspected_count ?? 0 }} / {{ schedulerStatus?.last_pruned_count ?? 0 }} / {{ schedulerStatus?.last_wakeup_triggered ? L("已唤醒 3 级", "Level 3 triggered") : L("未唤醒", "Not triggered") }}
          </p>
          <details class="mt-3">
            <summary class="cursor-pointer text-xs text-slate-500">{{ L("排障详情", "Troubleshooting Details") }}</summary>
            <div class="mt-2 grid gap-2 text-xs sm:grid-cols-2">
              <p class="break-all"><span class="text-slate-500">{{ L("任务 ID：", "Task ID: ") }}</span><span class="font-mono">{{ schedulerStatus?.last_task_id || "-" }}</span></p>
              <p><span class="text-slate-500">{{ L("运行阶段：", "Workflow stage: ") }}</span>{{ workflowLabel(schedulerStatus?.workflow_stage || "") }}</p>
              <p><span class="text-slate-500">{{ L("上次运行：", "Last run: ") }}</span>{{ schedulerStatus?.last_run_at ? formatTimestamp(schedulerStatus.last_run_at) : "-" }}</p>
              <p><span class="text-slate-500">{{ L("执行 / DNS / GitHub：", "Probe / DNS / GitHub: ") }}</span>{{ statusText(schedulerStatus?.last_probe_status || "") }} / {{ statusText(schedulerStatus?.last_dns_status || "") }} / {{ statusText(schedulerStatus?.last_github_status || "") }}</p>
            </div>
          </details>
        </div>

        <details class="probe-stage rounded-xl border border-slate-200 bg-slate-50/70">
          <summary class="flex cursor-pointer items-center justify-between gap-2 px-3 py-2.5 text-sm font-semibold text-slate-700 sm:px-4 sm:py-3">
            {{ L("高级保护与输出设置", "Advanced Protection & Output") }}
            <PhCaretDown class="probe-stage-caret shrink-0 text-slate-400" size="16" />
          </summary>
          <div class="grid gap-3 border-t border-slate-200 p-3 text-sm sm:p-4 md:grid-cols-2">
            <label class="min-w-0">
              <span class="ui-label">{{ L("连续异常几次后剔除", "Prune After Consecutive Failures") }}</span>
              <input v-model.number="settings.canaryLevel1FailThreshold" min="1" type="number" class="ui-field" @blur="settings.canaryLevel1FailThreshold = clampMinInt(settings.canaryLevel1FailThreshold, 1, 3)" />
              <p class="mt-1 text-xs text-slate-500">{{ L("默认 3 次，避免单次网络抖动误删记录。", "Default 3 to avoid pruning on transient glitches.") }}</p>
            </label>
            <label class="min-w-0">
              <span class="ui-label">{{ L("2 级最低下载速度（MB/s）", "Level 2 Min Download Speed (MB/s)") }}</span>
              <input v-model.number="settings.canaryLevel2MinDownloadMBs" min="0" step="0.5" type="number" class="ui-field" @blur="settings.canaryLevel2MinDownloadMBs = clampMinNumber(settings.canaryLevel2MinDownloadMBs, 0)" />
              <p class="mt-1 text-xs text-slate-500">{{ L("实际生效门槛 = max(此值, 全局测速门槛 {global} MB/s) = {effective} MB/s。", "Effective floor = max(this, global probe floor {global} MB/s) = {effective} MB/s.", { global: settings.minDownloadMBs, effective: level2EffectiveMinSpeed }) }}</p>
            </label>
            <label class="min-w-0">
              <span class="ui-label">{{ L("最低保留有效 IP 数", "Minimum Healthy IPs") }}</span>
              <input v-model.number="settings.canaryMinKeepIPs" min="1" type="number" class="ui-field" @blur="settings.canaryMinKeepIPs = clampMinInt(settings.canaryMinKeepIPs, 1, 1)" />
              <p class="mt-1 text-xs text-slate-500">{{ L("单域名有效 A/AAAA 数量低于此阈值时自动唤醒 3 级补货（默认 1）。", "Triggers Level 3 replenish when a domain's valid A/AAAA count drops below this threshold (default 1).") }}</p>
            </label>
            <label class="min-w-0">
              <span class="ui-label">{{ L("补货后冷静期（分钟）", "Cooldown After Replenish (min)") }}</span>
              <input v-model.number="settings.canaryCooldownMinutes" min="0" type="number" class="ui-field" @blur="settings.canaryCooldownMinutes = clampMinInt(settings.canaryCooldownMinutes, 0, 0)" />
              <p class="mt-1 text-xs text-slate-500">{{ L("补货完成或全量不合格后进入冷却期，防止反复唤醒死循环。", "Cooldown after replenish or zero-pass run to prevent rapid retry loops.") }}</p>
            </label>
            <label class="flex min-w-0 items-start gap-3 rounded-xl border border-slate-200 bg-white px-3 py-2.5 sm:px-4 sm:py-3 md:col-span-2">
              <input v-model="settings.schedulerSkipIfActive" type="checkbox" class="mt-1 h-4 w-4 shrink-0 rounded border-slate-300 text-primary focus:ring-primary" />
              <span class="min-w-0">
                <span class="block text-sm font-medium text-slate-700">{{ L("已有任务运行时自动跳过本次运维任务", "Skip if Another Task Is Running") }}</span>
                <span class="text-xs text-slate-500">{{ L("避免后台运维与手动测速争用同一套任务状态。", "Prevents background runs from colliding with manual probes.") }}</span>
              </span>
            </label>
            <label class="flex min-w-0 items-start gap-3 rounded-xl border border-slate-200 bg-white px-3 py-2.5 sm:px-4 sm:py-3 md:col-span-2">
              <input v-model="settings.canaryDisableLevel3DuringPeakHours" type="checkbox" class="mt-1 h-4 w-4 shrink-0 rounded border-slate-300 text-primary focus:ring-primary" />
              <span class="min-w-0">
                <span class="block text-sm font-medium text-slate-700">{{ L("晚高峰暂停 3 级补货", "Pause Level 3 During Peak Hours") }}</span>
                <span class="text-xs text-slate-500">{{ L("高峰期：每天 19:30 至次日 01:00（本地时间 {zone}）。开启后此时段仅保留 1·2 级巡检与剔除。", "Peak hours: 19:30 to 01:00 next day (local time {zone}). Only Level 1/2 checks and pruning run during this window.", { zone: timeZoneLabel }) }}</span>
              </span>
            </label>
            <label class="flex min-w-0 items-start gap-3 rounded-xl border border-slate-200 bg-white px-3 py-2.5 sm:px-4 sm:py-3">
              <input v-model="settings.schedulerAutoDnsPush" type="checkbox" class="mt-1 h-4 w-4 shrink-0 rounded border-slate-300 text-primary focus:ring-primary" />
              <span class="min-w-0">
                <span class="block text-sm font-medium text-slate-700">{{ L("测速成功后自动推送 DNS 记录", "Auto-Push DNS After Probe") }}</span>
                <span class="text-xs text-slate-500">{{ L("写入上方勾选的托管平台；取消勾选后仅手动推送与 1·2 级自动唤醒的补货会写 DNS。", "Writes to the selected managed providers; when unchecked, only manual pushes and Level 1/2 wake-up replenish write DNS.") }}</span>
              </span>
            </label>
            <label class="flex min-w-0 items-start gap-3 rounded-xl border border-slate-200 bg-white px-3 py-2.5 sm:px-4 sm:py-3" :class="{ 'opacity-60': !githubConfigured }">
              <input v-model="settings.schedulerAutoGithubExport" type="checkbox" class="mt-1 h-4 w-4 shrink-0 rounded border-slate-300 text-primary focus:ring-primary" :disabled="!githubConfigured" />
              <span class="min-w-0">
                <span class="block text-sm font-medium text-slate-700">{{ L("DNS 推送后自动导出 GitHub", "Auto-Export to GitHub After DNS") }}</span>
                <span class="text-xs text-slate-500">{{ githubConfigured ? L("失败仅记录状态，不影响已完成的 DNS 推送结果。", "Failures are logged without affecting completed DNS pushes.") : L("未配置 GitHub（Owner/Repo/Token），暂不可用。", "GitHub is not configured (Owner/Repo/Token); unavailable.") }}</span>
              </span>
            </label>
          </div>
        </details>
      </template>
    </div>
  </details>
</template>
