<script setup vapor lang="ts">
import { computed } from "vue";
import { PhCaretDown, PhGauge } from "@phosphor-icons/vue";
import type { AppInfo, SchedulerStatus } from "../../lib/bridge";
import type { CanaryLevel1TriggerMode, CanaryLevel2TriggerMode, SchedulerTriggerMode, SettingsForm } from "../../lib/config/settingsForm";
import { L } from "../../lib/i18n";
import { canaryProviderDisplayTitle, canaryProviderScopeSummary, schedulerMessageText, statusText, workflowLabel, type SettingsSectionController, type SettingsTimestampFormatOptions } from "./types";

const props = defineProps<{
  appInfo: AppInfo;
  formatTimestamp: (value: string, options?: SettingsTimestampFormatOptions) => string;
  schedulerStatus: SchedulerStatus | null;
  sections: SettingsSectionController;
  settings: SettingsForm;
}>();

defineEmits<{
  (event: "scheduler-daily-times-blur"): void;
}>();

const isDockerWebUI = computed(() => props.appInfo.install_mode === "docker_compose");
const isAndroidApp = computed(() => props.appInfo.platform === "android");
const isWebUIDesktopShell = computed(() => isDockerWebUI.value);

const schedulerAvailable = computed(() => {
  const runtimePlatform = props.appInfo.platform.trim();
  return runtimePlatform === "" || runtimePlatform === "android" || runtimePlatform.includes("/") || isDockerWebUI.value;
});

const enabledDnsProviders = computed(() => props.settings.dnsProviders.filter((entry) => entry.enabled));
const selectedEnabledProviders = computed(() => enabledDnsProviders.value.filter((entry) => isProviderSelected(entry.id)));

const hasConfiguredSchedule = computed(() => {
  const s = props.settings;
  if (s.canaryLevel1TriggerMode === "interval" && s.canaryLevel1IntervalMinutes > 0) return true;
  if (s.canaryLevel2TriggerMode === "interval" && s.canaryLevel2IntervalMinutes > 0) return true;
  if (s.canaryLevel2TriggerMode === "daily" && s.canaryLevel2DailyTimes.trim() !== "") return true;
  if (s.schedulerTriggerMode === "interval" && s.schedulerIntervalMinutes > 0) return true;
  if (s.schedulerTriggerMode === "daily" && s.schedulerDailyTimes.trim() !== "") return true;
  return false;
});

const canarySummaryLabel = computed(() => {
  if (!schedulerAvailable.value) return L("移动端隐藏", "Hidden on Mobile");
  if (!props.settings.schedulerEnabled) return L("未启用", "Disabled");
  if (props.schedulerStatus?.next_run_at) {
    const levelLabel = props.schedulerStatus.next_run_level ? workflowLabel(props.schedulerStatus.next_run_level) : L("已计划", "Scheduled");
    return L("{level} · 已计划", "{level} · Scheduled", { level: levelLabel });
  }
  return hasConfiguredSchedule.value ? L("已启用 · 待保存", "Enabled · Unsaved") : L("已启用 · 无可用规则", "Enabled · No active schedule");
});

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

function syncPositiveDraft(value: number, apply: (next: number) => void) {
  if (Number.isFinite(value) && value > 0) {
    apply(Math.trunc(value));
  }
}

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
</script>

<template>
  <details v-if="schedulerAvailable" :open="sections.isOpen('canaryOps')" class="border-b border-slate-200 last:border-b-0" @toggle="sections.syncOpen('canaryOps', $event)">
    <summary class="settings-summary flex cursor-pointer items-center justify-between gap-3 bg-slate-50/70 px-4 py-2.5 transition hover:bg-slate-100/70 sm:px-5 sm:py-3 lg:px-5 lg:py-2.5">
      <h3 class="flex min-w-0 items-center text-sm font-semibold text-slate-800 sm:text-lg">
        <PhGauge class="mr-2 shrink-0 text-cf" size="20" />
        {{ L("金丝雀运维", "Canary Ops") }}
      </h3>
      <div class="flex shrink-0 items-center gap-3">
        <span class="ui-pill ui-pill-subtle">{{ canarySummaryLabel }}</span>
        <PhCaretDown class="text-slate-400 transition" :class="sections.isOpen('canaryOps') ? 'rotate-180' : ''" size="18" />
      </div>
    </summary>
    <div v-if="sections.isMounted('canaryOps')" class="space-y-4 border-t border-slate-100 p-3 sm:p-4 lg:p-4">
      <button type="button" class="flex w-full items-center justify-between gap-4 rounded-xl border border-slate-200 bg-slate-50/70 px-4 py-3 text-left" @click="settings.schedulerEnabled = !settings.schedulerEnabled">
        <span class="min-w-0">
          <span class="block text-sm font-medium text-slate-700">{{ L("启用金丝雀运维（含原定时任务）", "Enable Canary Ops (including scheduled runs)") }}</span>
          <span class="text-xs text-slate-500">
            {{
              isAndroidApp
                ? L("Android 使用系统 WorkManager 调度；触发时间可能受省电策略影响，建议放行电池优化。", "Uses Android WorkManager; disable battery optimization for reliable timing.")
                : isWebUIDesktopShell
                  ? L("WebUI 服务进程常驻时生效；关闭浏览器后仍由 Docker 服务调度。", "Runs in the Docker WebUI service even after closing the browser.")
                  : L("应用进程和托盘常驻时生效；窗口关闭后仍由桌面进程调度。", "Runs while the desktop app or tray process is active, even when the window is closed.")
            }}
          </span>
        </span>
        <span class="relative inline-flex h-6 w-11 shrink-0 items-center rounded-full transition" :class="settings.schedulerEnabled ? 'bg-primary' : 'bg-slate-300'">
          <span class="absolute left-[2px] top-[2px] h-5 w-5 rounded-full bg-white shadow transition" :class="settings.schedulerEnabled ? 'translate-x-5' : 'translate-x-0'"></span>
        </span>
      </button>

      <div class="rounded-xl border border-slate-200 bg-slate-50/70 p-4 transition-opacity" :class="{ 'opacity-60': !settings.schedulerEnabled }">
        <div class="flex flex-wrap items-center justify-between gap-2">
          <span class="text-sm font-semibold text-slate-700">{{ L("维护的 DNS 解析平台", "Managed DNS Providers") }}</span>
          <span class="text-xs text-slate-500">{{ L("已勾选 {count} 个", "{count} selected", { count: selectedEnabledProviders.length }) }}</span>
        </div>
        <p class="mt-1 text-xs text-slate-500">
          {{
            L(
              "勾选平台后，1·2 级巡检会检查所选平台的主域名及已启用分流规则对应的线上 A/AAAA 记录；未开启「允许修改 CNAME」的纯 CNAME 域名会严格跳过，3 级补货则按各平台配置回写。",
              "Level 1/2 checks live A/AAAA records for selected providers and active routing rules (skipping CNAME unless overwrite is enabled); Level 3 writes replacements.",
            )
          }}
        </p>
        <div v-if="enabledDnsProviders.length === 0" class="mt-3 rounded-lg border border-dashed border-slate-300 bg-white px-3 py-2 text-xs text-slate-500">
          {{ L("暂无已启用的 DNS 解析平台，请先在「网络与任务 → 域名解析平台配置」中启用平台。", "No enabled DNS providers. Enable one under Network & Tasks -> DNS Providers.") }}
        </div>
        <div v-else class="mt-3 grid gap-2 sm:grid-cols-2">
          <label v-for="provider in enabledDnsProviders" :key="provider.id" class="flex items-start gap-3 rounded-xl border border-slate-200 bg-white px-4 py-3 text-sm text-slate-700">
            <input :checked="isProviderSelected(provider.id)" type="checkbox" class="mt-1 h-4 w-4 shrink-0 rounded border-slate-300 text-primary focus:ring-primary" @change="toggleProviderSelection(provider.id)" />
            <span class="min-w-0">
              <span class="block break-all text-sm font-medium text-slate-700">{{ canaryProviderDisplayTitle(provider) }}</span>
              <span class="block text-xs text-slate-500">{{ canaryProviderScopeSummary(provider) }}</span>
            </span>
          </label>
        </div>
        <p v-if="settings.schedulerEnabled && selectedEnabledProviders.length === 0" class="mt-2 text-xs text-amber-600">{{ L("未勾选任何维护平台，1·2 级巡检不会对线上记录生效。", "No providers selected; Level 1/2 checks will not modify live DNS records.") }}</p>
      </div>

      <div class="grid gap-3 rounded-xl border border-slate-200 bg-slate-50/70 p-4 transition-opacity md:grid-cols-2" :class="{ 'opacity-60': !settings.schedulerEnabled }">
        <div class="md:col-span-2">
          <p class="text-sm font-semibold text-slate-700">{{ L("1 级：轻量边缘巡检（仅第二阶段探测）", "Level 1: Light Edge Check (Stage 2 only)") }}</p>
          <p class="text-xs text-slate-500">{{ L("仅对当前线上 A/AAAA 记录走第二阶段探测，不测下载速度；连续命中 403 (1034) 达到防抖次数后剔除异常 IP。", "Probes live A/AAAA records with Stage 2 trace only; prunes IPs returning 403/1034 after consecutive threshold hits.") }}</p>
        </div>
        <label class="md:col-span-2">
          <span class="ui-label">{{ L("1 级触发方式", "Level 1 Trigger") }}</span>
          <select v-model="level1TriggerModeModel" class="ui-field">
            <option value="disabled">{{ L("关闭", "Disabled") }}</option>
            <option value="interval">{{ L("固定间隔", "Fixed Interval") }}</option>
          </select>
        </label>
        <template v-if="settings.canaryLevel1TriggerMode === 'interval'">
          <label>
            <span class="ui-label">{{ L("1 级巡检间隔（分钟）", "Level 1 Interval (min)") }}</span>
            <input
              v-model.number="settings.canaryLevel1IntervalMinutes"
              min="1"
              type="number"
              class="ui-field"
              @input="syncPositiveDraft(settings.canaryLevel1IntervalMinutes, (v) => (settings.canaryLevel1IntervalMinutesDraft = v))"
              @blur="settings.canaryLevel1IntervalMinutes = clampMinInt(settings.canaryLevel1IntervalMinutes, 1, settings.canaryLevel1IntervalMinutesDraft || 5)"
            />
          </label>
          <label>
            <span class="ui-label">{{ L("连续失败防抖次数", "Consecutive Fail Threshold") }}</span>
            <input v-model.number="settings.canaryLevel1FailThreshold" min="1" type="number" class="ui-field" @blur="settings.canaryLevel1FailThreshold = clampMinInt(settings.canaryLevel1FailThreshold, 1, 3)" />
            <p class="mt-1 text-xs text-slate-500">{{ L("默认 3 次，避免单次网络抖动误删记录。", "Default 3 consecutive failures to avoid pruning on transient glitches.") }}</p>
          </label>
        </template>
      </div>

      <div class="grid gap-3 rounded-xl border border-slate-200 bg-slate-50/70 p-4 transition-opacity md:grid-cols-2" :class="{ 'opacity-60': !settings.schedulerEnabled }">
        <div class="md:col-span-2">
          <p class="text-sm font-semibold text-slate-700">{{ L("2 级：线上 IP 完整测速（含 1 级能力）", "Level 2: Live IP Full Probe (includes Level 1)") }}</p>
          <p class="text-xs text-slate-500">{{ L("仅针对当前域名解析出的线上 IP 执行完整测速，按阶段策略与下方最低下载速度淘汰低速或 403 (1034) IP。", "Runs full probe against live DNS IPs and prunes slow or 403/1034 entries below the minimum download speed.") }}</p>
        </div>
        <label class="md:col-span-2">
          <span class="ui-label">{{ L("2 级触发方式", "Level 2 Trigger") }}</span>
          <select v-model="level2TriggerModeModel" class="ui-field">
            <option value="disabled">{{ L("关闭", "Disabled") }}</option>
            <option value="interval">{{ L("固定间隔", "Fixed Interval") }}</option>
            <option value="daily">{{ L("每日固定时间", "Daily Times") }}</option>
          </select>
        </label>
        <template v-if="settings.canaryLevel2TriggerMode !== 'disabled'">
          <label v-if="settings.canaryLevel2TriggerMode === 'interval'">
            <span class="ui-label">{{ L("2 级执行间隔（分钟）", "Level 2 Interval (min)") }}</span>
            <input
              v-model.number="settings.canaryLevel2IntervalMinutes"
              min="1"
              type="number"
              class="ui-field"
              @input="syncPositiveDraft(settings.canaryLevel2IntervalMinutes, (v) => (settings.canaryLevel2IntervalMinutesDraft = v))"
              @blur="settings.canaryLevel2IntervalMinutes = clampMinInt(settings.canaryLevel2IntervalMinutes, 1, settings.canaryLevel2IntervalMinutesDraft || 60)"
            />
          </label>
          <label v-else class="md:col-span-2">
            <span class="ui-label">{{ L("2 级每日固定时间", "Level 2 Daily Times") }}</span>
            <textarea v-model="settings.canaryLevel2DailyTimes" class="ui-field min-h-20 font-mono" placeholder="06:00&#10;18:00" spellcheck="false" @blur="$emit('scheduler-daily-times-blur')"></textarea>
            <p class="mt-1 text-xs text-slate-500">{{ L("支持多个 HH:mm 或 HH:mm:ss 时间点，每行、逗号或顿号分隔。", "Supports multiple HH:mm or HH:mm:ss times separated by newlines or commas.") }}</p>
          </label>
          <label :class="settings.canaryLevel2TriggerMode === 'daily' ? 'md:col-span-2' : ''">
            <span class="ui-label">{{ L("2 级最低下载速度（MB/s）", "Level 2 Min Download Speed (MB/s)") }}</span>
            <input v-model.number="settings.canaryLevel2MinDownloadMBs" min="0" step="0.5" type="number" class="ui-field" @blur="settings.canaryLevel2MinDownloadMBs = clampMinNumber(settings.canaryLevel2MinDownloadMBs, 0)" />
            <p class="mt-1 text-xs text-slate-500">{{ L("0 表示不限制最低速度。", "0 means no minimum speed limit.") }}</p>
          </label>
        </template>
      </div>

      <div class="grid gap-3 rounded-xl border border-slate-200 bg-slate-50/70 p-4 transition-opacity md:grid-cols-2" :class="{ 'opacity-60': !settings.schedulerEnabled }">
        <div class="md:col-span-2">
          <p class="text-sm font-semibold text-slate-700">{{ L("3 级：全量补货与定时任务", "Level 3: Full Replenish & Schedule") }}</p>
          <p class="text-xs text-slate-500">{{ L("从输入源全量测速并按各平台配置回写 DNS（及可选 GitHub 导出）；当 1·2 级剔除后有效 IP 低于保留阈值时也会自动唤醒 3 级。", "Runs full source probe and updates DNS/GitHub; also triggered automatically when healthy IPs drop below the minimum keep count.") }}</p>
        </div>
        <label class="md:col-span-2">
          <span class="ui-label">{{ L("3 级触发方式", "Level 3 Trigger") }}</span>
          <select v-model="schedulerTriggerModeModel" class="ui-field">
            <option value="disabled">{{ L("关闭（仅由 1·2 级自动唤醒）", "Disabled (Level 1/2 wake-up only)") }}</option>
            <option value="interval">{{ L("固定间隔", "Fixed Interval") }}</option>
            <option value="daily">{{ L("每日固定时间", "Daily Times") }}</option>
          </select>
        </label>
        <template v-if="settings.schedulerTriggerMode !== 'disabled'">
          <label v-if="settings.schedulerTriggerMode === 'interval'" class="md:col-span-2">
            <span class="ui-label">{{ L("3 级执行间隔（分钟）", "Level 3 Interval (min)") }}</span>
            <input
              v-model.number="settings.schedulerIntervalMinutes"
              min="1"
              type="number"
              class="ui-field"
              @input="syncPositiveDraft(settings.schedulerIntervalMinutes, (v) => (settings.schedulerIntervalMinutesDraft = v))"
              @blur="settings.schedulerIntervalMinutes = clampMinInt(settings.schedulerIntervalMinutes, 1, settings.schedulerIntervalMinutesDraft || 60)"
            />
          </label>
          <label v-else class="md:col-span-2">
            <span class="ui-label">{{ L("3 级每日固定时间", "Level 3 Daily Times") }}</span>
            <textarea v-model="settings.schedulerDailyTimes" class="ui-field min-h-20 font-mono" placeholder="09:00&#10;21:30" spellcheck="false" @blur="$emit('scheduler-daily-times-blur')"></textarea>
            <p class="mt-1 text-xs text-slate-500">{{ L("支持多个 HH:mm 或 HH:mm:ss 时间点，每行、逗号或顿号分隔。", "Supports multiple HH:mm or HH:mm:ss times separated by newlines or commas.") }}</p>
          </label>
        </template>
        <label class="flex items-start gap-3 rounded-xl border border-slate-200 bg-white px-4 py-3">
          <input v-model="settings.schedulerAutoDnsPush" type="checkbox" class="mt-1 h-4 w-4 rounded border-slate-300 text-primary focus:ring-primary" />
          <span class="min-w-0">
            <span class="block text-sm font-medium text-slate-700">{{ L("测速成功后自动推送 DNS 记录", "Auto-Push DNS After Probe") }}</span>
            <span class="text-xs text-slate-500">{{ L("写入「域名解析平台配置」中全部已启用平台。", "Writes to all enabled DNS providers.") }}</span>
          </span>
        </label>
        <label class="flex items-start gap-3 rounded-xl border border-slate-200 bg-white px-4 py-3">
          <input v-model="settings.schedulerAutoGithubExport" type="checkbox" class="mt-1 h-4 w-4 rounded border-slate-300 text-primary focus:ring-primary" />
          <span class="min-w-0">
            <span class="block text-sm font-medium text-slate-700">{{ L("DNS 推送后自动导出 GitHub", "Auto-Export to GitHub After DNS") }}</span>
            <span class="text-xs text-slate-500">{{ L("失败仅记录状态，不影响已完成的 DNS 推送结果。", "Failures are logged without affecting completed DNS pushes.") }}</span>
          </span>
        </label>
        <label class="flex items-start gap-3 rounded-xl border border-slate-200 bg-white px-4 py-3 md:col-span-2">
          <input v-model="settings.canaryDisableLevel3DuringPeakHours" type="checkbox" class="mt-1 h-4 w-4 rounded border-slate-300 text-primary focus:ring-primary" />
          <span class="min-w-0">
            <span class="block text-sm font-medium text-slate-700">{{ L("高峰期关闭 3 级补货及 3 级模式", "Pause Level 3 During Peak Hours") }}</span>
            <span class="text-xs text-slate-500">{{ L("高峰期时间段：当天 19:30 至次日 01:00（本地时间）。开启后，此时段内仅保留 1·2 级巡检与剔除，跳过 3 级全量测速与自动补货；默认取消勾选。", "Peak hours: 19:30 to 01:00 local time. Keeps only Level 1/2 checks and pruning during this window.") }}</span>
          </span>
        </label>
      </div>

      <div class="grid gap-3 rounded-xl border border-slate-200 bg-slate-50/70 p-4 transition-opacity md:grid-cols-2" :class="{ 'opacity-60': !settings.schedulerEnabled }">
        <div class="md:col-span-2">
          <p class="text-sm font-semibold text-slate-700">{{ L("闭环保护与全局控制", "Loop Protection & Global Controls") }}</p>
          <p class="text-xs text-slate-500">{{ L("配置最低有效 IP 兜底阈值、3 级冷却保护、并发防重与历史任务保留策略。", "Configure minimum healthy IP threshold, Level 3 cooldown, overlap guard, and task retention.") }}</p>
        </div>
        <label>
          <span class="ui-label">{{ L("最低保留有效 IP 数", "Minimum Healthy IPs") }}</span>
          <input v-model.number="settings.canaryMinKeepIPs" min="1" type="number" class="ui-field" @blur="settings.canaryMinKeepIPs = clampMinInt(settings.canaryMinKeepIPs, 1, 1)" />
          <p class="mt-1 text-xs text-slate-500">{{ L("单域名有效 A/AAAA 数量低于此阈值时自动唤醒 3 级补货（默认 1）。", "Triggers Level 3 replenish when a domain's valid A/AAAA count drops below this threshold (default 1).") }}</p>
        </label>
        <label>
          <span class="ui-label">{{ L("3 级冷却期（分钟）", "Level 3 Cooldown (min)") }}</span>
          <input v-model.number="settings.canaryCooldownMinutes" min="0" type="number" class="ui-field" @blur="settings.canaryCooldownMinutes = clampMinInt(settings.canaryCooldownMinutes, 0, 0)" />
          <p class="mt-1 text-xs text-slate-500">{{ L("补货完成或全量不合格后进入冷却期，防止反复唤醒死循环。", "Cooldown after replenish or zero-pass run to prevent rapid retry loops.") }}</p>
        </label>
        <label class="md:col-span-2 flex items-start gap-3 rounded-xl border border-slate-200 bg-white px-4 py-3">
          <input v-model="settings.schedulerSkipIfActive" type="checkbox" class="mt-1 h-4 w-4 rounded border-slate-300 text-primary focus:ring-primary" />
          <span class="min-w-0">
            <span class="block text-sm font-medium text-slate-700">{{ L("已有任务运行时自动跳过本次运维任务", "Skip if Another Task Is Running") }}</span>
            <span class="text-xs text-slate-500">{{ L("避免后台运维与手动测速争用同一套任务状态。", "Prevents background Canary runs from colliding with manual probes.") }}</span>
          </span>
        </label>
        <label class="md:col-span-2">
          <span class="ui-label">{{ L("任务保留天数", "Task Retention (days)") }}</span>
          <input v-model.number="settings.maintenanceCompletedTaskRetentionDays" min="1" type="number" class="ui-field" @blur="settings.maintenanceCompletedTaskRetentionDays = clampMinInt(settings.maintenanceCompletedTaskRetentionDays, 1, 7)" />
          <p class="mt-1 text-xs text-slate-500">{{ L("自动清理超过保留天数的已完成终态任务（默认 7 天）。", "Automatically removes completed tasks older than this many days (default 7).") }}</p>
        </label>
      </div>

      <div class="grid gap-3 rounded-xl border border-slate-200 bg-white p-4 text-sm text-slate-600 md:grid-cols-2">
        <div class="md:col-span-2">
          <p class="text-sm font-semibold text-slate-700">{{ L("运行状态", "Runtime Status") }}</p>
        </div>
        <div class="md:col-span-2">
          <p class="text-xs font-semibold text-slate-500">{{ L("上次任务", "Last Task") }}</p>
          <p class="mt-2 break-all font-mono text-xs text-slate-700">{{ schedulerStatus?.last_task_id || "-" }}</p>
          <p v-if="schedulerStatus?.last_run_level" class="mt-1 text-xs text-slate-500">{{ workflowLabel(schedulerStatus.last_run_level) }}</p>
        </div>
        <div>
          <p class="text-xs font-semibold text-slate-500">{{ L("下次运行", "Next Run") }}</p>
          <p class="mt-2 break-all font-mono text-xs text-slate-700">{{ schedulerStatus?.next_run_at ? formatTimestamp(schedulerStatus.next_run_at) : L("保存后计算", "Computed after save") }}</p>
          <p v-if="schedulerStatus?.next_run_level" class="mt-1 text-xs text-slate-500">{{ workflowLabel(schedulerStatus.next_run_level) }}</p>
        </div>
        <div>
          <p class="text-xs font-semibold text-slate-500">{{ L("3 级冷却截止", "Level 3 Cooldown Until") }}</p>
          <p class="mt-2 break-all font-mono text-xs text-slate-700">{{ schedulerStatus?.cooldown_until ? formatTimestamp(schedulerStatus.cooldown_until) : L("未冷却", "Not in cooldown") }}</p>
        </div>
        <div>
          <p class="text-xs font-semibold text-slate-500">{{ L("巡检 / 剔除 / 唤醒", "Checked / Pruned / Wake-up") }}</p>
          <p class="mt-2 text-xs text-slate-700">{{ schedulerStatus?.last_inspected_count ?? 0 }} / {{ schedulerStatus?.last_pruned_count ?? 0 }} / {{ schedulerStatus?.last_wakeup_triggered ? L("已唤醒 3 级", "Level 3 Triggered") : L("未唤醒", "Not Triggered") }}</p>
        </div>
        <div>
          <p class="text-xs font-semibold text-slate-500">{{ L("执行 / DNS / GitHub", "Probe / DNS / GitHub") }}</p>
          <p class="mt-2 text-xs text-slate-700">
            {{ statusText(schedulerStatus?.last_probe_status || "") }} / {{ statusText(schedulerStatus?.last_dns_status || "") }} /
            {{ statusText(schedulerStatus?.last_github_status || "") }}
          </p>
        </div>
        <div>
          <p class="text-xs font-semibold text-slate-500">{{ L("运行阶段", "Workflow Stage") }}</p>
          <p class="mt-2 text-xs text-slate-700">{{ workflowLabel(schedulerStatus?.workflow_stage || "") }}</p>
        </div>
        <div class="md:col-span-2">
          <p class="text-xs font-semibold text-slate-500">{{ L("最近消息", "Last Message") }}</p>
          <p class="mt-2 text-xs text-slate-700">{{ schedulerMessageText(schedulerStatus?.last_message) }}</p>
          <p v-if="schedulerStatus?.last_alert_message" class="mt-1 text-xs text-rose-600">{{ L("告警：", "Alert: ") }}{{ schedulerStatus.last_alert_message }}</p>
        </div>
      </div>
    </div>
  </details>
</template>
