<script setup vapor lang="ts">
import { computed } from "vue";
import { PhCaretDown, PhGauge } from "@phosphor-icons/vue";
import type { AppInfo, SchedulerStatus } from "../../lib/bridge";
import type { CanaryLevel2TriggerMode, DnsProviderForm, SchedulerTriggerMode, SettingsForm } from "../../lib/config/settingsForm";
import { statusText, workflowLabel, type SettingsSectionController, type SettingsTimestampFormatOptions } from "./types";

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

const canarySummaryLabel = computed(() => {
  if (!schedulerAvailable.value) return "移动端隐藏";
  if (!props.settings.schedulerEnabled) return "未启用";
  if (props.schedulerStatus?.next_run_at) {
    const levelLabel = props.schedulerStatus.next_run_level ? workflowLabel(props.schedulerStatus.next_run_level) : "已计划";
    return `${levelLabel} · 已计划`;
  }
  return "已启用 · 待保存";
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
  },
});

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

function providerDisplayTitle(entry: DnsProviderForm) {
  const name = entry.label.trim() || entry.provider.toUpperCase();
  const target = entry.recordName.trim() || entry.subdomain.trim();
  const routeCount = entry.routingEnabled ? entry.routingRules.filter((rule) => rule.enabled && rule.recordName.trim()).length : 0;
  const suffix = routeCount > 0 ? ` + ${routeCount} 条分流` : "";
  return target ? `${name}（${target}${suffix}）` : `${name}${suffix}`;
}
</script>

<template>
  <details v-if="schedulerAvailable" :open="sections.isOpen('canaryOps')" class="border-b border-slate-200 last:border-b-0" @toggle="sections.syncOpen('canaryOps', $event)">
    <summary class="settings-summary flex cursor-pointer items-center justify-between gap-3 bg-slate-50/70 px-4 py-2.5 transition hover:bg-slate-100/70 sm:px-5 sm:py-3 lg:px-5 lg:py-2.5">
      <h3 class="flex min-w-0 items-center text-sm font-semibold text-slate-800 sm:text-lg">
        <PhGauge class="mr-2 shrink-0 text-cf" size="20" />
        金丝雀运维
      </h3>
      <div class="flex shrink-0 items-center gap-3">
        <span class="ui-pill ui-pill-subtle">{{ canarySummaryLabel }}</span>
        <PhCaretDown class="text-slate-400 transition" :class="sections.isOpen('canaryOps') ? 'rotate-180' : ''" size="18" />
      </div>
    </summary>
    <div v-if="sections.isMounted('canaryOps')" class="grid gap-4 border-t border-slate-100 p-3 sm:p-4 md:grid-cols-2 lg:p-4">
      <button type="button" class="md:col-span-2 flex items-center justify-between gap-4 rounded-xl border border-slate-200 bg-slate-50/70 px-4 py-3 text-left" @click="settings.schedulerEnabled = !settings.schedulerEnabled">
        <span class="min-w-0">
          <span class="block text-sm font-medium text-slate-700">启用金丝雀运维（含原定时任务）</span>
          <span class="text-xs text-slate-500">
            {{ isAndroidApp ? "Android 使用系统 WorkManager 调度；触发时间可能受省电策略影响，建议放行电池优化。" : isWebUIDesktopShell ? "WebUI 服务进程常驻时生效；关闭浏览器后仍由 Docker 服务调度。" : "应用进程和托盘常驻时生效；窗口关闭后仍由桌面进程调度。" }}
          </span>
        </span>
        <span class="relative inline-flex h-6 w-11 shrink-0 items-center rounded-full transition" :class="settings.schedulerEnabled ? 'bg-primary' : 'bg-slate-300'">
          <span class="absolute left-[2px] top-[2px] h-5 w-5 rounded-full bg-white shadow transition" :class="settings.schedulerEnabled ? 'translate-x-5' : 'translate-x-0'"></span>
        </span>
      </button>

      <div class="md:col-span-2 rounded-xl border border-slate-200 bg-slate-50/70 p-4">
        <div class="flex flex-wrap items-center justify-between gap-2">
          <span class="text-sm font-semibold text-slate-700">维护的 DNS 解析平台</span>
          <span class="text-xs text-slate-500">已勾选 {{ settings.canaryProviderIds.length }} 个</span>
        </div>
        <p class="mt-1 text-xs text-slate-500">选中平台后，1·2 级巡检会自动覆盖其主域名和已启用的分流规则域名；未开启「允许修改 CNAME」的纯 CNAME 域名会严格跳过。</p>
        <div v-if="enabledDnsProviders.length === 0" class="mt-3 rounded-lg border border-dashed border-slate-300 bg-white px-3 py-2 text-xs text-slate-500">暂无已启用的 DNS 解析平台，请先在「网络与任务 → 域名解析平台配置」中启用平台。</div>
        <div v-else class="mt-3 grid gap-2 sm:grid-cols-2">
          <label v-for="provider in enabledDnsProviders" :key="provider.id" class="flex items-start gap-2.5 rounded-lg border border-slate-200 bg-white px-3 py-2 text-sm text-slate-700">
            <input :checked="isProviderSelected(provider.id)" type="checkbox" class="mt-0.5 h-4 w-4 rounded border-slate-300 text-primary focus:ring-primary" @change="toggleProviderSelection(provider.id)" />
            <span class="min-w-0 break-all text-xs font-medium text-slate-700">{{ providerDisplayTitle(provider) }}</span>
          </label>
        </div>
      </div>

      <div class="md:col-span-2 grid gap-3 rounded-xl border border-slate-200 bg-slate-50/70 p-4 md:grid-cols-2">
        <div class="md:col-span-2">
          <p class="text-sm font-semibold text-slate-700">1 级：轻量边缘巡检（仅第二阶段探测）</p>
          <p class="text-xs text-slate-500">仅对当前线上 A/AAAA 记录走第二阶段探测，不测下载速度；连续命中 403 (1034) 达到防抖次数后剔除异常 IP。</p>
        </div>
        <label>
          <span class="ui-label">1 级巡检间隔（分钟）</span>
          <input v-model.number="settings.canaryLevel1IntervalMinutes" min="0" type="number" class="ui-field" />
          <p class="mt-1 text-xs text-slate-500">0 表示关闭 1 级巡检。</p>
        </label>
        <label>
          <span class="ui-label">连续失败防抖次数</span>
          <input v-model.number="settings.canaryLevel1FailThreshold" min="1" type="number" class="ui-field" />
          <p class="mt-1 text-xs text-slate-500">默认 3 次，避免单次网络抖动误删记录。</p>
        </label>
      </div>

      <div class="md:col-span-2 grid gap-3 rounded-xl border border-slate-200 bg-slate-50/70 p-4 md:grid-cols-2">
        <div class="md:col-span-2">
          <p class="text-sm font-semibold text-slate-700">2 级：线上 IP 完整测速（含 1 级能力）</p>
          <p class="text-xs text-slate-500">仅针对当前域名解析出的线上 IP 执行完整测速，按阶段策略与下方最低下载速度淘汰低速或 403 (1034) IP。</p>
        </div>
        <label>
          <span class="ui-label">2 级触发方式</span>
          <select v-model="level2TriggerModeModel" class="ui-field">
            <option value="disabled">关闭</option>
            <option value="interval">固定间隔</option>
            <option value="daily">每日固定时间</option>
          </select>
        </label>
        <label>
          <span class="ui-label">2 级最低下载速度 (MB/s)</span>
          <input v-model.number="settings.canaryLevel2MinDownloadMBs" min="0" step="0.5" type="number" class="ui-field" />
        </label>
        <label v-if="settings.canaryLevel2TriggerMode === 'interval'" class="md:col-span-2">
          <span class="ui-label">2 级间隔分钟</span>
          <input v-model.number="settings.canaryLevel2IntervalMinutes" min="1" type="number" class="ui-field" @input="settings.canaryLevel2IntervalMinutesDraft = settings.canaryLevel2IntervalMinutes" />
        </label>
        <label v-else-if="settings.canaryLevel2TriggerMode === 'daily'" class="md:col-span-2">
          <span class="ui-label">2 级每日固定时间</span>
          <textarea v-model="settings.canaryLevel2DailyTimes" class="ui-field min-h-20 font-mono" placeholder="06:00&#10;18:00" spellcheck="false" @blur="$emit('scheduler-daily-times-blur')"></textarea>
        </label>
      </div>

      <div class="md:col-span-2 grid gap-3 rounded-xl border border-slate-200 bg-slate-50/70 p-4 md:grid-cols-2">
        <div class="md:col-span-2">
          <p class="text-sm font-semibold text-slate-700">3 级：全量补货与定时任务</p>
          <p class="text-xs text-slate-500">从输入源全量测速并按各平台配置回写 DNS（及可选 GitHub 导出）；当 1·2 级剔除后有效 IP 低于保留阈值时也会自动唤醒 3 级。</p>
        </div>
        <label class="md:col-span-2">
          <span class="ui-label">3 级触发方式</span>
          <select v-model="schedulerTriggerModeModel" class="ui-field">
            <option value="disabled">仅由 1·2 级自动唤醒</option>
            <option value="interval">固定间隔</option>
            <option value="daily">每日固定时间</option>
          </select>
        </label>
        <label v-if="settings.schedulerTriggerMode === 'interval'" class="md:col-span-2">
          <span class="ui-label">3 级间隔分钟</span>
          <input v-model.number="settings.schedulerIntervalMinutes" min="1" type="number" class="ui-field" @input="settings.schedulerIntervalMinutesDraft = settings.schedulerIntervalMinutes" />
        </label>
        <label v-else-if="settings.schedulerTriggerMode === 'daily'" class="md:col-span-2">
          <span class="ui-label">3 级每日固定时间</span>
          <textarea v-model="settings.schedulerDailyTimes" class="ui-field min-h-20 font-mono" placeholder="09:00&#10;21:30" spellcheck="false" @blur="$emit('scheduler-daily-times-blur')"></textarea>
          <p class="mt-1 text-xs text-slate-500">支持多个 HH:mm 或 HH:mm:ss 时间点，每行、逗号或顿号分隔。</p>
        </label>
        <label class="flex items-start gap-3 rounded-xl border border-slate-200 bg-white px-4 py-3">
          <input v-model="settings.schedulerAutoDnsPush" type="checkbox" class="mt-1 h-4 w-4 rounded border-slate-300 text-primary focus:ring-primary" />
          <span class="min-w-0">
            <span class="block text-sm font-medium text-slate-700">测速成功后自动推送 DNS 记录</span>
            <span class="text-xs text-slate-500">写入「域名解析平台配置」中全部已启用平台。</span>
          </span>
        </label>
        <label class="flex items-start gap-3 rounded-xl border border-slate-200 bg-white px-4 py-3">
          <input v-model="settings.schedulerAutoGithubExport" type="checkbox" class="mt-1 h-4 w-4 rounded border-slate-300 text-primary focus:ring-primary" />
          <span class="min-w-0">
            <span class="block text-sm font-medium text-slate-700">DNS 推送后自动导出 GitHub</span>
            <span class="text-xs text-slate-500">失败只记录状态，不回滚测速或 DNS 推送结果。</span>
          </span>
        </label>
        <label class="md:col-span-2 flex items-start gap-3 rounded-xl border border-slate-200 bg-white px-4 py-3">
          <input v-model="settings.schedulerSkipIfActive" type="checkbox" class="mt-1 h-4 w-4 rounded border-slate-300 text-primary focus:ring-primary" />
          <span class="min-w-0">
            <span class="block text-sm font-medium text-slate-700">已有任务运行或暂停时跳过本次运维任务</span>
            <span class="text-xs text-slate-500">避免后台运维与手动测速争用同一套任务状态。</span>
          </span>
        </label>
      </div>

      <label>
        <span class="ui-label">最低保留有效 IP 数</span>
        <input v-model.number="settings.canaryMinKeepIPs" min="0" type="number" class="ui-field" />
        <p class="mt-1 text-xs text-slate-500">单域名有效 A/AAAA 数量低于此阈值时自动唤醒 3 级补货（默认 1）。</p>
      </label>
      <label>
        <span class="ui-label">3 级冷却时间（分钟）</span>
        <input v-model.number="settings.canaryCooldownMinutes" min="0" type="number" class="ui-field" />
        <p class="mt-1 text-xs text-slate-500">补货完成或全量不合格后进入冷却期，防止反复唤醒死循环。</p>
      </label>

      <div class="md:col-span-2 grid gap-3 rounded-xl border border-slate-200 bg-white p-4 text-sm text-slate-600 md:grid-cols-4">
        <div>
          <p class="text-xs font-semibold text-slate-500">下次运行</p>
          <p class="mt-2 break-all font-mono text-xs text-slate-700">{{ schedulerStatus?.next_run_at ? formatTimestamp(schedulerStatus.next_run_at) : "保存后计算" }}</p>
          <p v-if="schedulerStatus?.next_run_level" class="mt-1 text-xs text-slate-500">{{ workflowLabel(schedulerStatus.next_run_level) }}</p>
        </div>
        <div>
          <p class="text-xs font-semibold text-slate-500">上次任务</p>
          <p class="mt-2 break-all font-mono text-xs text-slate-700">{{ schedulerStatus?.last_task_id || "-" }}</p>
          <p v-if="schedulerStatus?.last_run_level" class="mt-1 text-xs text-slate-500">{{ workflowLabel(schedulerStatus.last_run_level) }}</p>
        </div>
        <div>
          <p class="text-xs font-semibold text-slate-500">巡检 / 剔除 / 唤醒</p>
          <p class="mt-2 text-xs text-slate-700">{{ schedulerStatus?.last_inspected_count ?? 0 }} / {{ schedulerStatus?.last_pruned_count ?? 0 }} / {{ schedulerStatus?.last_wakeup_triggered ? "已唤醒 3 级" : "未唤醒" }}</p>
        </div>
        <div>
          <p class="text-xs font-semibold text-slate-500">3 级冷却截止</p>
          <p class="mt-2 break-all font-mono text-xs text-slate-700">{{ schedulerStatus?.cooldown_until ? formatTimestamp(schedulerStatus.cooldown_until) : "未冷却" }}</p>
        </div>
        <div>
          <p class="text-xs font-semibold text-slate-500">执行 / DNS / GitHub</p>
          <p class="mt-2 text-xs text-slate-700">
            {{ statusText(schedulerStatus?.last_probe_status || "") }} / {{ statusText(schedulerStatus?.last_dns_status || "") }} /
            {{ statusText(schedulerStatus?.last_github_status || "") }}
          </p>
        </div>
        <div>
          <p class="text-xs font-semibold text-slate-500">运行阶段</p>
          <p class="mt-2 text-xs text-slate-700">{{ workflowLabel(schedulerStatus?.workflow_stage || "") }}</p>
        </div>
        <div class="md:col-span-2">
          <p class="text-xs font-semibold text-slate-500">最近消息</p>
          <p class="mt-2 text-xs text-slate-700">{{ schedulerStatus?.last_message || "尚无运维记录" }}</p>
          <p v-if="schedulerStatus?.last_alert_message" class="mt-1 text-xs text-rose-600">告警：{{ schedulerStatus.last_alert_message }}</p>
        </div>
      </div>

      <label class="md:col-span-2">
        <span class="ui-label">任务保留天数</span>
        <input v-model.number="settings.maintenanceCompletedTaskRetentionDays" min="0" type="number" class="ui-field" />
        <p class="mt-2 text-xs text-slate-500">0 表示不自动清理已完成任务；终态任务默认保留 7 天。</p>
      </label>
    </div>
  </details>
</template>
