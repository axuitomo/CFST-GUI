<script setup vapor lang="ts">
import { computed } from "vue";
import { PhActivity, PhPause, PhPlay, PhPlayCircle, PhStopCircle } from "@phosphor-icons/vue";
import { taskActionLabels } from "../lib/app/labels";
import { L } from "../lib/i18n";
import type { TaskTone } from "../lib/bridge";
import type { DownloadSpeedRow } from "../lib/results/downloadSpeedRows";
import type { MCISProgressState } from "../composables/useProbeTask";
import type { TaskSnapshot } from "../lib/bridge";
import type { HistoryEntry } from "../lib/app/types";
import TaskProcessView from "../components/ui/TaskProcessView.vue";

interface ActivityEntry {
  count: number;
  detail: string;
  title: string;
  ts: string;
}

interface SummaryStats {
  accepted: number;
  downloadTarget: number;
  exported: number;
  failed: number;
  filtered: number;
  invalid: number;
  passed: number;
  processed: number;
  total: number;
}

interface ProcessEntry {
  detail: string;
  id: number;
  stage: string;
  title: string;
  tone: "success" | "error" | "running" | "info" | "warning";
  ts: string;
}

interface TaskState {
  active: boolean;
  exportPath: string;
  stage: string;
  taskId: string;
}

interface ProbeConfigSummary {
  portPolicy: "source_override_global" | "fixed_global";
  tcpPort: number;
  url?: string;
}

interface DownloadSpeedState {
  active: boolean;
  averageSpeedMbS: number | null;
  bytesRead: number;
  colo: string;
  currentSpeedMbS: number | null;
  elapsedMs: number;
  ip: string;
  port?: number;
  url?: string;
}

interface TimestampFormatOptions {
  fallback?: string;
  includeDate?: boolean;
  includeOffset?: boolean;
  includeSeconds?: boolean;
}

const {
  activityFeed,
  canCancelTask,
  canPauseTask,
  canResumeTask,
  canStartTask,
  downloadSpeedConcurrency,
  downloadSpeedEnabled,
  downloadSpeedRows,
  downloadSpeedState,
  activeDownloadURL = "",
  exportHistory,
  formatTimestamp,
  loading,
  mcisProgress,
  platform,
  processTrace,
  probeConfig,
  progressPercent,
  startupTimedOut,
  statusLabel,
  statusTone,
  summary,
  task,
  taskSnapshot,
} = defineProps<{
  activityFeed: ActivityEntry[];
  canCancelTask: boolean;
  canPauseTask: boolean;
  canResumeTask: boolean;
  canStartTask: boolean;
  downloadSpeedConcurrency: number;
  downloadSpeedEnabled: boolean;
  downloadSpeedRows: DownloadSpeedRow[];
  downloadSpeedState: DownloadSpeedState;
  activeDownloadURL?: string;
  exportHistory: HistoryEntry[];
  formatTimestamp: (value: string, options?: TimestampFormatOptions) => string;
  hasActiveTask: boolean;
  loading: boolean;
  mcisProgress: MCISProgressState;
  /** 没有任何已启用的输入源：启动按钮此刻一定是禁用的，直接把下一步摆在旁边。 */
  noSources: boolean;
  platform: "desktop" | "mobile";
  processTrace: ProcessEntry[];
  probeConfig: ProbeConfigSummary;
  progressPercent: number;
  statusLabel: string;
  statusTone: TaskTone;
  summary: SummaryStats;
  /** 冷启动乐观 UI：看板展示的是上次缓存的状态，真实状态还在读取。 */
  startupTimedOut: boolean;
  task: TaskState;
  taskSnapshot: TaskSnapshot | null;
}>();

const emit = defineEmits<{
  (event: "clear-process"): void;
  (event: "cancel"): void;
  (event: "open-history-target", targetPath: string): void;
  (event: "pause"): void;
  (event: "resume"): void;
  (event: "start"): void;
  (event: "go-sources"): void;
  (event: "retry-startup"): void;
}>();

// 极速策略会跳过下载测速；空闲或不在文件测速阶段时也没有实时数据可展示。
const showDownloadSpeedTable = computed(() => downloadSpeedEnabled && downloadSpeedConcurrency > 1 && task.active && task.stage === "stage3_get");
const currentSpeedTestURL = computed(() => downloadSpeedState.url?.trim() || activeDownloadURL.trim() || probeConfig.url?.trim() || "");

function toneDotClass(tone: TaskTone) {
  if (tone === "completed" || tone === "partial") {
    return "bg-emerald-500";
  }

  if (tone === "failed") {
    return "bg-rose-500";
  }

  if (tone === "cooling" || tone === "warning") {
    return "bg-amber-400";
  }

  if (tone === "running" || tone === "preparing") {
    return "bg-primary";
  }

  return "bg-slate-400";
}

/** 不可用的动作降为 ghost：四个饱和色按钮并排时，唯一的可用项反而要靠用户自己找。 */
function actionButtonClass(enabled: boolean, variant: string) {
  return enabled ? `ui-button ${variant}` : "ui-button ui-button-ghost";
}

function formatSpeed(value: number | null) {
  return typeof value === "number" && Number.isFinite(value) ? `${value.toFixed(2)} MB/s` : "-";
}

function formatDuration(milliseconds: number) {
  const totalSeconds = Math.max(0, Math.round(milliseconds / 1000));
  const minutes = Math.floor(totalSeconds / 60);
  const seconds = totalSeconds % 60;
  return `${String(minutes).padStart(2, "0")}:${String(seconds).padStart(2, "0")}`;
}

function mcisEstimatedRemainingMS() {
  if (mcisProgress.completed <= 0 || mcisProgress.total <= mcisProgress.completed || mcisProgress.elapsedMs <= 0) {
    return 0;
  }
  return Math.round((mcisProgress.elapsedMs / mcisProgress.completed) * (mcisProgress.total - mcisProgress.completed));
}

function formatTimestampLabel(value: string, options?: TimestampFormatOptions) {
  return formatTimestamp(value, options);
}

function taskContextNumber(key: string) {
  const value = taskSnapshot?.task_context?.[key];
  const numeric = Number(value);
  return Number.isFinite(numeric) && numeric > 0 ? numeric : null;
}

function taskContextString(key: string) {
  const value = taskSnapshot?.task_context?.[key];
  return typeof value === "string" && value.trim() ? value.trim() : "";
}

function taskContextPorts() {
  const value = taskSnapshot?.task_context?.source_port_values;
  if (!Array.isArray(value)) {
    return [];
  }
  return value.map((entry) => Number(entry)).filter((entry) => Number.isFinite(entry) && entry > 0);
}

function taskGroupedPorts() {
  const value = taskSnapshot?.task_context?.grouped_ports;
  if (!Array.isArray(value)) {
    return [];
  }
  return value.map((entry) => Number(entry)).filter((entry) => Number.isFinite(entry) && entry > 0);
}

function taskCurrentPortLabel() {
  const policy = resolvedPortPolicy();
  const currentPort = taskContextNumber("current_test_port");
  if (currentPort) {
    return String(currentPort);
  }
  const groupedPorts = taskGroupedPorts();
  if (groupedPorts.length > 1) {
    return L("按端口分组 {ports}", "Grouped by port {ports}", { ports: groupedPorts.join(" / ") });
  }
  if (groupedPorts.length === 1) {
    return String(groupedPorts[0]);
  }
  if (policy === "source_override_global" && taskContextPorts().length > 0) {
    return L("源端口 {ports}", "Source port {ports}", { ports: taskContextPorts().join(" / ") });
  }
  const globalPort = resolvedGlobalPort();
  return globalPort ? String(globalPort) : "-";
}

function portPolicyLabel(policy: string) {
  if (policy === "fixed_global") {
    return L("固定测速端口", "Fixed Probe Port");
  }
  return policy === "source_override_global" ? L("输入源端口优先", "Prefer Source Port") : policy || "-";
}

function resolvedGlobalPort() {
  return taskContextNumber("global_tcp_port") || normalizedPositivePort(probeConfig.tcpPort);
}

function resolvedPortPolicy() {
  const policy = taskContextString("port_policy");
  return policy || probeConfig.portPolicy || "fixed_global";
}

function normalizedPositivePort(value: number | null | undefined) {
  const numeric = Number(value);
  return Number.isFinite(numeric) && numeric > 0 ? numeric : null;
}
</script>

<template>
  <section v-if="platform === 'desktop'" class="dashboard-workbench space-y-5">
    <div class="grid grid-cols-3 gap-4">
      <article class="ui-card dashboard-metric p-4">
        <p class="text-sm font-medium text-slate-500">{{ L("当前状态", "Current Status") }}</p>
        <div class="mt-2 flex items-center">
          <span :class="toneDotClass(statusTone)" class="mr-2 h-3 w-3 rounded-full"></span>
          <strong class="text-xl font-bold text-slate-800">{{ statusLabel }}</strong>
        </div>
      </article>

      <article class="ui-card dashboard-metric p-4">
        <p class="text-sm font-medium text-slate-500">{{ mcisProgress.active ? L("抽样完成", "Sampled") : L("已处理", "Processed") }}</p>
        <strong class="mt-2 block text-xl font-bold text-slate-800">
          {{ mcisProgress.active ? `${mcisProgress.completed} / ${mcisProgress.total || "-"}` : `${summary.processed} / ${summary.total || summary.accepted || "-"}` }}
        </strong>
      </article>

      <article class="ui-card dashboard-metric p-4">
        <p class="text-sm font-medium text-slate-500">{{ mcisProgress.active ? L("当前候选", "Candidates") : L("有效结果", "Passed") }}</p>
        <strong class="mt-2 block text-xl font-bold text-emerald-600">{{ mcisProgress.active ? mcisProgress.candidateCount : summary.passed || summary.exported }}</strong>
      </article>
    </div>

    <article v-if="startupTimedOut" class="rounded-2xl border border-amber-200 bg-amber-50 p-4">
      <p class="text-sm font-semibold text-amber-900">{{ L("读取配置时间较长", "Loading Configuration Took Longer Than Expected") }}</p>
      <p class="mt-1 text-sm text-amber-800">{{ L("应用仍可使用，但最新状态没有及时读回来。你可以重试。", "The app is still usable, though the latest status did not arrive in time. You can retry.") }}</p>
      <button type="button" class="ui-button ui-button-ghost mt-3" @click="emit('retry-startup')">{{ L("重试读取", "Retry") }}</button>
    </article>

    <article class="ui-card dashboard-progress p-5">
      <div class="mb-3 flex flex-wrap items-center justify-between gap-4">
        <div class="min-w-0">
          <h2 class="flex items-center text-base font-semibold text-slate-800">
            <PhActivity class="mr-2 text-primary" size="20" />
            {{ mcisProgress.active ? L("MICS 抽样进度", "MCIS Sampling Progress") : L("测速进度", "Probe Progress") }}
          </h2>
          <p class="mt-1 text-sm text-slate-500">
            {{
              mcisProgress.active
                ? L("{name}正在筛选可用 IP，进度会实时更新。", "{name} is screening available IPs; progress updates in real time.", { name: mcisProgress.sourceName || L("当前输入源", "Current source") })
                : L("实时显示已处理数量、测速进度和可用结果。", "Live view of processed count, probe progress, and available results.")
            }}
          </p>
        </div>

        <div class="flex flex-wrap items-center justify-end gap-2">
          <button type="button" :class="actionButtonClass(!loading && canStartTask, 'ui-button-primary')" :disabled="loading || !canStartTask" @click="emit('start')">
            <PhPlay size="18" weight="fill" />
            {{ taskActionLabels.start.button }}
          </button>
          <button type="button" :class="actionButtonClass(canPauseTask, 'ui-button-warning')" :disabled="!canPauseTask" @click="emit('pause')">
            <PhPause size="18" weight="fill" />
            {{ taskActionLabels.pause.button }}
          </button>
          <button type="button" :class="actionButtonClass(canCancelTask, 'ui-button-danger')" :disabled="!canCancelTask" @click="emit('cancel')">
            <PhStopCircle size="18" weight="fill" />
            {{ taskActionLabels.cancel.button }}
          </button>
          <button type="button" :class="actionButtonClass(!loading && canResumeTask, 'ui-button-success')" :disabled="loading || !canResumeTask" @click="emit('resume')">
            <PhPlayCircle size="18" weight="fill" />
            {{ taskActionLabels.resume.button }}
          </button>
        </div>
      </div>

      <div v-if="noSources && !hasActiveTask" class="mb-3 flex flex-wrap items-center gap-3 rounded-xl border border-dashed border-slate-300 bg-slate-50 px-3 py-2 text-sm text-slate-600">
        <span class="min-w-0">{{ L("还没有可用的输入源，启动前先添加一个。", "No enabled input source yet. Add one before starting.") }}</span>
        <button type="button" class="ui-button ui-button-ghost px-3 py-1.5 text-xs" @click="emit('go-sources')">{{ L("去添加输入源", "Add Input Source") }}</button>
      </div>

      <div class="dashboard-progress-track h-3 overflow-hidden rounded-full">
        <div class="h-full w-full origin-left rounded-full bg-primary transition-transform duration-300" :style="{ transform: `scaleX(${progressPercent / 100})` }"></div>
      </div>
      <div class="mt-2 flex items-center justify-between gap-3 text-xs text-slate-500">
        <span class="overflow-safe">
          {{ mcisProgress.active ? L("{completed} / {total} 次探测", "{completed} / {total} probes", { completed: mcisProgress.completed, total: mcisProgress.total || "-" }) : L("任务 {id}", "Task {id}", { id: task.taskId || L("等待中", "Pending") }) }}
        </span>
        <span>{{ L("{percent}% 完成", "{percent}% complete", { percent: progressPercent }) }}</span>
      </div>
      <div v-if="mcisProgress.active" class="mt-3 grid grid-cols-2 gap-2 border-t border-slate-100 pt-3 text-xs text-slate-500 md:grid-cols-4">
        <span>{{ L("成功响应", "Succeeded") }} <strong class="text-slate-700">{{ mcisProgress.succeeded }}</strong></span>
        <span>{{ L("失败/超时", "Failed/Timeout") }} <strong class="text-slate-700">{{ mcisProgress.failed }}</strong></span>
        <span>{{ L("已用时", "Elapsed") }} <strong class="text-slate-700">{{ formatDuration(mcisProgress.elapsedMs) }}</strong></span>
        <span>{{ L("预计剩余", "ETA") }} <strong class="text-slate-700">{{ mcisEstimatedRemainingMS() > 0 ? formatDuration(mcisEstimatedRemainingMS()) : L("计算中", "Calculating") }}</strong></span>
      </div>
    </article>

    <details class="ui-card dashboard-port-card ui-collapse overflow-hidden">
      <summary class="cursor-pointer px-4 py-3 text-sm font-semibold text-slate-700">{{ L("测速端口与策略", "Probe Port & Policy") }}</summary>
      <div class="p-4">
        <div class="grid grid-cols-2 gap-3 xl:grid-cols-4">
          <div class="min-w-0">
            <p class="text-sm font-medium text-slate-500">{{ L("全局测速端口", "Global Probe Port") }}</p>
            <strong class="mt-1 block truncate text-base font-semibold text-slate-800">{{ resolvedGlobalPort() || "-" }}</strong>
          </div>
          <div class="min-w-0">
            <p class="text-sm font-medium text-slate-500">{{ L("输入源端口", "Source Ports") }}</p>
            <strong class="mt-1 block truncate text-base font-semibold text-slate-800">{{ taskContextPorts().join(" / ") || L("未指定", "Not specified") }}</strong>
          </div>
          <div class="min-w-0">
            <p class="text-sm font-medium text-slate-500">{{ L("当前测试端口", "Current Test Port") }}</p>
            <strong class="mt-1 block text-base font-semibold text-primary break-words">{{ taskCurrentPortLabel() }}</strong>
          </div>
          <div class="min-w-0">
            <p class="text-sm font-medium text-slate-500">{{ L("端口策略", "Port Policy") }}</p>
            <strong class="mt-1 block truncate text-base font-semibold text-slate-800">{{ portPolicyLabel(resolvedPortPolicy()) }}</strong>
          </div>
          <div class="col-span-2 min-w-0 xl:col-span-4">
            <p class="text-sm font-medium text-slate-500">{{ L("当前测速地址", "Current Download URL") }}</p>
            <strong class="mt-1 block break-all font-mono text-sm font-semibold text-slate-800">{{ currentSpeedTestURL || "-" }}</strong>
          </div>
        </div>
      </div>
    </details>

    <details open class="ui-card dashboard-speed-card ui-collapse overflow-hidden">
      <summary class="cursor-pointer px-4 py-3 text-sm font-semibold text-slate-700">
        {{ L("实时测速详情", "Live Speed Details") }}
        <span v-if="showDownloadSpeedTable" class="ml-2 ui-pill ui-pill-subtle">{{ L("并发 {count}", "Concurrency {count}", { count: downloadSpeedConcurrency }) }}</span>
      </summary>
      <div v-if="showDownloadSpeedTable" class="p-4">
        <p v-if="downloadSpeedState.url" class="mb-3 break-all text-xs text-slate-500">{{ L("当前测速地址：", "Current URL: ") }}<span class="font-mono text-slate-700">{{ downloadSpeedState.url }}</span></p>
        <table class="w-full table-fixed text-left" :aria-label="L('实时测速详情', 'Live Speed Details')">
          <colgroup>
            <col class="w-[40%]" />
            <col class="w-[15%]" />
            <col class="w-[22.5%]" />
            <col class="w-[22.5%]" />
          </colgroup>
          <thead>
            <tr class="text-xs font-medium text-slate-500">
              <th scope="col" class="pb-2 pr-3 font-medium">IP</th>
              <th scope="col" class="pb-2 pr-3 font-medium">COLO</th>
              <th scope="col" class="pb-2 pr-3 font-medium">{{ L("实时速率", "Live Speed") }}</th>
              <th scope="col" class="pb-2 font-medium">{{ L("平均速率", "Avg Speed") }}</th>
            </tr>
          </thead>
          <tbody>
            <tr v-for="row in downloadSpeedRows" :key="row.ip" class="align-top">
              <td class="truncate py-1 pr-3 font-mono text-xs text-slate-700" :title="row.ip">{{ row.ip }}</td>
              <td class="truncate py-1 pr-3 text-xs text-slate-600">{{ row.colo || "-" }}</td>
              <td class="whitespace-nowrap py-1 pr-3 text-xs font-semibold tabular-nums text-primary">{{ formatSpeed(row.currentSpeedMbS) }}</td>
              <td class="whitespace-nowrap py-1 text-xs font-semibold tabular-nums text-emerald-600">{{ formatSpeed(row.averageSpeedMbS) }}</td>
            </tr>
          </tbody>
        </table>
        <p v-if="downloadSpeedRows.length === 0" class="py-3 text-center text-xs text-slate-400">{{ L("当前没有正在测速的 IP。", "No IP is currently running a speed test.") }}</p>
        <p class="mt-3 text-xs text-slate-500">{{ L("并发测速时每个 IP 一行；采样停止后会自动移除。", "Shows one row per IP during concurrent speed tests; removed automatically when sampling ends.") }}</p>
      </div>
      <div v-else class="p-4">
        <p v-if="downloadSpeedState.url" class="mb-3 break-all text-xs text-slate-500">{{ L("当前测速地址：", "Current URL: ") }}<span class="font-mono text-slate-700">{{ downloadSpeedState.url }}</span></p>
        <div class="grid grid-cols-2 gap-3 xl:grid-cols-4">
          <div class="min-w-0">
            <p class="text-sm font-medium text-slate-500">IP</p>
            <strong class="mt-1 block truncate text-base font-semibold text-slate-800">{{ downloadSpeedState.active || downloadSpeedState.ip ? downloadSpeedState.ip || "-" : "-" }}</strong>
          </div>
          <div class="min-w-0">
            <p class="text-sm font-medium text-slate-500">COLO</p>
            <strong class="mt-1 block truncate text-base font-semibold text-slate-800">{{ downloadSpeedState.active || downloadSpeedState.colo ? downloadSpeedState.colo || "-" : "-" }}</strong>
          </div>
          <div class="min-w-0">
            <p class="text-sm font-medium text-slate-500">{{ L("实时速率", "Live Speed") }}</p>
            <strong class="mt-1 block truncate text-base font-semibold text-primary">{{ formatSpeed(downloadSpeedState.currentSpeedMbS) }}</strong>
          </div>
          <div class="min-w-0">
            <p class="text-sm font-medium text-slate-500">{{ L("平均速率", "Avg Speed") }}</p>
            <strong class="mt-1 block truncate text-base font-semibold text-emerald-600">{{ formatSpeed(downloadSpeedState.averageSpeedMbS) }}</strong>
          </div>
        </div>
      </div>
    </details>

    <TaskProcessView :entries="processTrace" :format-timestamp="formatTimestamp" :title="L('实时测试进程', 'Live Probe Process')" @clear="emit('clear-process')" />

    <div class="grid gap-5 xl:grid-cols-2">
      <article class="ui-card dashboard-log-card p-5">
        <div class="mb-3 flex items-center justify-between gap-3">
          <div class="min-w-0">
            <h3 class="text-base font-semibold text-slate-800">{{ L("最近活动", "Recent Activity") }}</h3>
            <p class="mt-1 text-sm text-slate-500">{{ L("关键状态变化会在这里滚动保留。", "Key status changes are kept here in reverse order.") }}</p>
          </div>
          <span class="ui-pill ui-pill-subtle">{{ L("{count} 条", "{count}", { count: activityFeed.length }) }}</span>
        </div>

        <ul class="space-y-2.5">
          <li v-for="(entry, index) in activityFeed" :key="`${index}-${entry.ts}-${entry.title}`" class="dashboard-activity-item rounded-xl p-3">
            <div class="flex items-start justify-between gap-2">
              <p class="overflow-safe font-semibold text-slate-800">{{ entry.title }}</p>
              <span v-if="entry.count > 1" class="ui-pill ui-pill-subtle shrink-0">×{{ entry.count }}</span>
            </div>
            <p class="overflow-safe mt-1 text-sm text-slate-500">{{ entry.detail }}</p>
            <p class="overflow-safe mt-2 text-xs text-slate-400">{{ formatTimestampLabel(entry.ts) }}</p>
          </li>
          <li v-if="activityFeed.length === 0" class="ui-card border-dashed p-5 text-center text-sm text-slate-400">{{ L("当前还没有活动记录。", "No activity yet.") }}</li>
        </ul>
      </article>

      <article class="ui-card dashboard-export-card p-5">
        <div class="mb-3 flex items-center justify-between gap-3">
          <div class="min-w-0">
            <h3 class="text-base font-semibold text-slate-800">{{ L("最近导出", "Recent Exports") }}</h3>
            <p class="mt-1 text-sm text-slate-500">{{ L("保留最新的导出路径、数量和失败摘要。", "Keeps recent export paths, counts, and failure summaries.") }}</p>
          </div>
          <span class="ui-pill ui-pill-subtle">{{ L("{count} 条", "{count}", { count: exportHistory.length }) }}</span>
        </div>

        <ul class="space-y-2.5">
          <li v-for="entry in exportHistory" :key="entry.taskId" class="dashboard-export-item rounded-xl border p-3">
            <div class="flex items-start justify-between gap-3">
              <div class="min-w-0">
                <p class="overflow-safe font-semibold text-slate-800">{{ entry.title }}</p>
                <p class="overflow-safe mt-1 text-sm text-slate-500">{{ entry.detail }}</p>
                <p class="mt-2 truncate text-xs text-slate-400">{{ L("任务 {id} · {ts}", "Task {id} · {ts}", { id: entry.taskId, ts: formatTimestampLabel(entry.updatedAt) }) }}</p>
                <p v-if="entry.debugLogPath" class="mt-1 truncate text-xs text-slate-400">LOG {{ entry.debugLogPath }}</p>
                <p v-if="entry.failureSummary" class="overflow-safe mt-1 text-xs text-amber-600">{{ L("异常摘要：{summary}", "Failure summary: {summary}", { summary: entry.failureSummary }) }}</p>
              </div>
              <div class="grid shrink-0 gap-2">
                <button type="button" class="ui-button ui-button-ghost px-3 py-2 text-xs" :disabled="!entry.targetPath" @click="emit('open-history-target', entry.targetPath)">{{ L("打开路径", "Open Path") }}</button>
                <button v-if="entry.debugLogPath" type="button" class="ui-button ui-button-ghost px-3 py-2 text-xs" @click="emit('open-history-target', entry.debugLogTarget || entry.debugLogPath || '')">{{ L("打开日志", "Open Log") }}</button>
              </div>
            </div>
          </li>
          <li v-if="exportHistory.length === 0" class="ui-card border-dashed p-5 text-center text-sm text-slate-400">{{ L("当前还没有导出记录。", "No export records yet.") }}</li>
        </ul>
      </article>
    </div>
  </section>

  <section v-else class="dashboard-workbench space-y-4">
    <article class="ui-card dashboard-mobile-hero flex items-center justify-between gap-3 p-4">
      <div class="min-w-0">
        <p class="text-xs font-medium text-slate-500">{{ L("当前任务状态", "Task Status") }}</p>
        <div class="mt-1 flex items-center">
          <span :class="toneDotClass(statusTone)" class="mr-2 h-3 w-3 rounded-full"></span>
          <strong class="truncate text-xl font-bold text-slate-800">{{ statusLabel }}</strong>
        </div>
      </div>
      <div class="shrink-0 text-right">
        <p class="text-xs font-medium text-slate-500">{{ L("处理进度", "Progress") }}</p>
        <p class="text-xl font-bold text-slate-800">{{ progressPercent }}%</p>
      </div>
    </article>

    <div class="grid grid-cols-2 gap-3">
      <article class="ui-card dashboard-metric p-4">
        <p class="text-xs font-medium text-slate-500">{{ mcisProgress.active ? L("抽样预算", "Sample Budget") : L("总计", "Total") }}</p>
        <strong class="mt-2 block text-2xl font-bold text-slate-800">{{ mcisProgress.active ? mcisProgress.total || "-" : summary.accepted || "-" }}</strong>
      </article>
      <article class="ui-card dashboard-metric p-4">
        <p class="text-xs font-medium text-slate-500">{{ mcisProgress.active ? L("抽样完成", "Sampled") : L("已处理", "Processed") }}</p>
        <strong class="mt-2 block text-2xl font-bold text-primary">{{ mcisProgress.active ? mcisProgress.completed : summary.processed }}</strong>
      </article>
      <article class="ui-card dashboard-metric col-span-2 p-4">
        <p class="text-xs font-medium text-slate-500">{{ mcisProgress.active ? L("当前候选", "Candidates") : L("有效结果", "Passed") }}</p>
        <strong class="mt-2 block text-2xl font-bold text-emerald-500">{{ mcisProgress.active ? mcisProgress.candidateCount : summary.passed }}</strong>
      </article>
    </div>

    <article v-if="startupTimedOut" class="rounded-2xl border border-amber-200 bg-amber-50 p-4">
      <p class="text-sm font-semibold text-amber-900">{{ L("读取配置时间较长", "Loading Configuration Took Longer Than Expected") }}</p>
      <p class="mt-1 text-sm text-amber-800">{{ L("最新状态没有及时读回来，可以重试。", "The latest status did not arrive in time. You can retry.") }}</p>
      <button type="button" class="ui-button ui-button-ghost mt-3" @click="emit('retry-startup')">{{ L("重试读取", "Retry") }}</button>
    </article>

    <article class="ui-card dashboard-progress p-4">
      <div class="dashboard-progress-track mb-4 h-3 overflow-hidden rounded-full">
        <div class="h-full w-full origin-left rounded-full bg-primary transition-transform duration-300" :style="{ transform: `scaleX(${progressPercent / 100})` }"></div>
      </div>
      <div v-if="mcisProgress.active" class="mb-4 flex items-center justify-between gap-3 text-xs text-slate-500">
        <span class="truncate">{{ mcisProgress.sourceName || L("当前输入源", "Current source") }}</span>
        <span class="shrink-0">{{ mcisProgress.completed }}/{{ mcisProgress.total || "-" }} · {{ formatDuration(mcisProgress.elapsedMs) }}</span>
      </div>
      <div v-if="noSources && !hasActiveTask" class="mb-4 flex flex-wrap items-center gap-3 rounded-xl border border-dashed border-slate-300 bg-slate-50 px-3 py-2 text-xs text-slate-600">
        <span class="min-w-0">{{ L("还没有可用的输入源，启动前先添加一个。", "No enabled input source yet. Add one before starting.") }}</span>
        <button type="button" class="ui-button ui-button-ghost px-3 py-1.5 text-xs" @click="emit('go-sources')">{{ L("去添加输入源", "Add Input Source") }}</button>
      </div>

      <div class="grid grid-cols-4 gap-2">
        <button type="button" :class="[actionButtonClass(!loading && canStartTask, 'ui-button-primary'), 'h-12 gap-1 whitespace-nowrap px-1.5 text-sm']" :disabled="loading || !canStartTask" @click="emit('start')">
          <PhPlay class="shrink-0" size="16" weight="fill" />
          {{ taskActionLabels.start.verb }}
        </button>
        <button type="button" :class="[actionButtonClass(canPauseTask, 'ui-button-warning'), 'h-12 gap-1 whitespace-nowrap px-1.5 text-sm']" :disabled="!canPauseTask" @click="emit('pause')">
          <PhPause class="shrink-0" size="16" weight="fill" />
          {{ taskActionLabels.pause.verb }}
        </button>
        <button type="button" :class="[actionButtonClass(canCancelTask, 'ui-button-danger'), 'h-12 gap-1 whitespace-nowrap px-1.5 text-sm']" :disabled="!canCancelTask" @click="emit('cancel')">
          <PhStopCircle class="shrink-0" size="16" weight="fill" />
          {{ taskActionLabels.cancel.verb }}
        </button>
        <button type="button" :class="[actionButtonClass(!loading && canResumeTask, 'ui-button-success'), 'h-12 gap-1 whitespace-nowrap px-1.5 text-sm']" :disabled="loading || !canResumeTask" @click="emit('resume')">
          <PhPlayCircle class="shrink-0" size="16" weight="fill" />
          {{ taskActionLabels.resume.verb }}
        </button>
      </div>
    </article>

    <details class="ui-card dashboard-port-card ui-collapse overflow-hidden">
      <summary class="cursor-pointer px-4 py-3 text-sm font-semibold text-slate-700">{{ L("测速端口与策略", "Probe Port & Policy") }}</summary>
      <div class="p-4">
        <div class="grid grid-cols-2 gap-3">
          <div class="min-w-0">
            <p class="text-xs font-medium text-slate-500">{{ L("全局端口", "Global Port") }}</p>
            <strong class="mt-1 block truncate text-base font-semibold text-slate-800">{{ resolvedGlobalPort() || "-" }}</strong>
          </div>
          <div class="min-w-0">
            <p class="text-xs font-medium text-slate-500">{{ L("实际端口", "Active Port") }}</p>
            <strong class="mt-1 block text-base font-semibold text-primary break-words">{{ taskCurrentPortLabel() }}</strong>
          </div>
          <div class="min-w-0">
            <p class="text-xs font-medium text-slate-500">{{ L("源端口", "Source Ports") }}</p>
            <strong class="mt-1 block truncate text-base font-semibold text-slate-800">{{ taskContextPorts().join(" / ") || L("未指定", "Not specified") }}</strong>
          </div>
          <div class="min-w-0">
            <p class="text-xs font-medium text-slate-500">{{ L("策略", "Policy") }}</p>
            <strong class="mt-1 block truncate text-base font-semibold text-slate-800">{{ portPolicyLabel(resolvedPortPolicy()) }}</strong>
          </div>
          <div class="col-span-2 min-w-0">
            <p class="text-xs font-medium text-slate-500">{{ L("当前测速地址", "Current Download URL") }}</p>
            <strong class="mt-1 block break-all font-mono text-xs font-semibold text-slate-800">{{ currentSpeedTestURL || "-" }}</strong>
          </div>
        </div>
      </div>
    </details>

    <details open class="ui-card dashboard-speed-card ui-collapse overflow-hidden">
      <summary class="cursor-pointer px-4 py-3 text-sm font-semibold text-slate-700">
        {{ L("实时测速详情", "Live Speed Details") }}
        <span v-if="showDownloadSpeedTable" class="ml-2 ui-pill ui-pill-subtle">{{ L("并发 {count}", "Concurrency {count}", { count: downloadSpeedConcurrency }) }}</span>
      </summary>
      <div v-if="showDownloadSpeedTable" class="p-4">
        <p v-if="downloadSpeedState.url" class="mb-3 break-all text-xs text-slate-500">{{ L("当前测速地址：", "Current URL: ") }}<span class="font-mono text-slate-700">{{ downloadSpeedState.url }}</span></p>
        <table class="w-full table-fixed text-left" :aria-label="L('实时测速详情', 'Live Speed Details')">
          <colgroup>
            <col class="w-[44%]" />
            <col class="w-[13%]" />
            <col class="w-[21.5%]" />
            <col class="w-[21.5%]" />
          </colgroup>
          <thead>
            <tr class="text-[11px] font-medium text-slate-500">
              <th scope="col" class="pb-2 pr-1.5 font-medium">IP</th>
              <th scope="col" class="pb-2 pr-1.5 font-medium">COLO</th>
              <th scope="col" class="pb-2 pr-1.5 font-medium">{{ L("实时速率", "Live Speed") }}</th>
              <th scope="col" class="pb-2 font-medium">{{ L("平均速率", "Avg Speed") }}</th>
            </tr>
          </thead>
          <tbody>
            <tr v-for="row in downloadSpeedRows" :key="row.ip" class="align-top">
              <td class="truncate py-1 pr-1.5 font-mono text-xs text-slate-700" :title="row.ip">{{ row.ip }}</td>
              <td class="truncate py-1 pr-1.5 text-xs text-slate-600">{{ row.colo || "-" }}</td>
              <td class="whitespace-nowrap py-1 pr-1.5 text-[11px] font-semibold tabular-nums text-primary">{{ formatSpeed(row.currentSpeedMbS) }}</td>
              <td class="whitespace-nowrap py-1 text-[11px] font-semibold tabular-nums text-emerald-600">{{ formatSpeed(row.averageSpeedMbS) }}</td>
            </tr>
          </tbody>
        </table>
        <p v-if="downloadSpeedRows.length === 0" class="py-3 text-center text-xs text-slate-400">{{ L("当前没有正在测速的 IP。", "No IP is currently running a speed test.") }}</p>
        <p class="mt-3 text-xs text-slate-500">{{ L("并发测速时每个 IP 一行；采样停止后会自动移除。", "Shows one row per IP during concurrent speed tests; removed automatically when sampling ends.") }}</p>
      </div>
      <div v-else class="p-4">
        <p v-if="downloadSpeedState.url" class="mb-3 break-all text-xs text-slate-500">{{ L("当前测速地址：", "Current URL: ") }}<span class="font-mono text-slate-700">{{ downloadSpeedState.url }}</span></p>
        <div class="grid grid-cols-2 gap-3">
          <div class="min-w-0">
            <p class="text-xs font-medium text-slate-500">IP</p>
            <strong class="mt-1 block truncate text-base font-semibold text-slate-800">{{ downloadSpeedState.active || downloadSpeedState.ip ? downloadSpeedState.ip || "-" : "-" }}</strong>
          </div>
          <div class="min-w-0">
            <p class="text-xs font-medium text-slate-500">COLO</p>
            <strong class="mt-1 block truncate text-base font-semibold text-slate-800">{{ downloadSpeedState.active || downloadSpeedState.colo ? downloadSpeedState.colo || "-" : "-" }}</strong>
          </div>
          <div class="min-w-0">
            <p class="text-xs font-medium text-slate-500">{{ L("实时速率", "Live Speed") }}</p>
            <strong class="mt-1 block truncate text-base font-semibold text-primary">{{ formatSpeed(downloadSpeedState.currentSpeedMbS) }}</strong>
          </div>
          <div class="min-w-0">
            <p class="text-xs font-medium text-slate-500">{{ L("平均速率", "Avg Speed") }}</p>
            <strong class="mt-1 block truncate text-base font-semibold text-emerald-600">{{ formatSpeed(downloadSpeedState.averageSpeedMbS) }}</strong>
          </div>
        </div>
      </div>
    </details>

    <TaskProcessView :entries="processTrace" :format-timestamp="formatTimestamp" mobile :title="L('实时测试进程', 'Live Probe Process')" @clear="emit('clear-process')" />
  </section>
</template>
