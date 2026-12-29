<script setup vapor lang="ts">
import { computed, ref } from "vue";
import { PhPause, PhPlay, PhPlayCircle, PhStopCircle } from "@phosphor-icons/vue";
import { taskActionLabels } from "../lib/app/labels";
import { L } from "../lib/i18n";
import type { SourceProfileStore, TaskSnapshot, TaskTone } from "../lib/bridge";
import type { DownloadSpeedRow } from "../lib/results/downloadSpeedRows";
import type { MCISProgressState } from "../composables/useProbeTask";
import type { SettingsForm } from "../lib/config/settingsForm";
import { createEmptyStageFunnel, type FunnelStageKey, type StageFunnelState } from "../lib/probe/stageFunnel";
import "../components/dashboard/console-theme.css";
import PipelineFunnel from "../components/dashboard/PipelineFunnel.vue";
import PipelineStageDrawer from "../components/dashboard/PipelineStageDrawer.vue";
import TaskProcessView from "../components/ui/TaskProcessView.vue";
import UiBadge, { type UiBadgeTone } from "../components/ui/UiBadge.vue";
import UiButton from "../components/ui/UiButton.vue";
import UiCard from "../components/ui/UiCard.vue";
import UiEmptyState from "../components/ui/UiEmptyState.vue";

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
  canCancelTask,
  canPauseTask,
  canResumeTask,
  canStartTask,
  downloadSpeedConcurrency,
  downloadSpeedEnabled,
  downloadSpeedRows,
  downloadSpeedState,
  activeDownloadURL = "",
  formatTimestamp,
  loading,
  mcisProgress,
  noSources,
  platform,
  processTrace,
  probeConfig,
  progressPercent,
  settings = null,
  sourceProfiles = null,
  stageFunnel = undefined,
  startupTimedOut,
  statusLabel,
  statusTone,
  summary,
  task,
  taskSnapshot,
} = defineProps<{
  canCancelTask: boolean;
  canPauseTask: boolean;
  canResumeTask: boolean;
  canStartTask: boolean;
  downloadSpeedConcurrency: number;
  downloadSpeedEnabled: boolean;
  downloadSpeedRows: DownloadSpeedRow[];
  downloadSpeedState: DownloadSpeedState;
  activeDownloadURL?: string;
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
  settings?: SettingsForm | null;
  sourceProfiles?: SourceProfileStore | null;
  stageFunnel?: StageFunnelState;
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
  (event: "pause"): void;
  (event: "resume"): void;
  (event: "start"): void;
  (event: "go-sources"): void;
  (event: "retry-startup"): void;
  (event: "settings-change"): void;
  (event: "switch-source-profile", profileId: string): void;
}>();

const fallbackFunnel = createEmptyStageFunnel();
const effectiveFunnel = computed(() => stageFunnel ?? fallbackFunnel);
const railMode = ref<"progress" | "stage">("progress");
const selectedStage = ref<FunnelStageKey>("stage0_pool");
const diagnosticsOpen = ref(true);

function selectStage(key: FunnelStageKey) {
  if (diagnosticsOpen.value && selectedStage.value === key) {
    diagnosticsOpen.value = false;
    return;
  }
  selectedStage.value = key;
  diagnosticsOpen.value = true;
}

function toggleDiagnosticsOpen() {
  diagnosticsOpen.value = !diagnosticsOpen.value;
}

// 极速策略会跳过下载测速；空闲或不在文件测速阶段时也没有实时数据可展示。
const showDownloadSpeedTable = computed(() => downloadSpeedEnabled && downloadSpeedConcurrency > 1 && task.active && task.stage === "stage3_get");
const currentSpeedTestURL = computed(() => downloadSpeedState.url?.trim() || activeDownloadURL.trim() || probeConfig.url?.trim() || "");
const validResultCount = computed(() => summary.passed || summary.exported);
const clampedProgressPercent = computed(() => Math.min(100, Math.max(0, Number.isFinite(progressPercent) ? progressPercent : 0)));
const isConsoleRunning = computed(() => statusTone === "running" || statusTone === "preparing");

function statusBadgeTone(tone: TaskTone): UiBadgeTone {
  if (tone === "running" || tone === "preparing") return "info";
  if (tone === "completed" || tone === "partial") return "success";
  if (tone === "failed") return "danger";
  if (tone === "cooling" || tone === "warning") return "warning";
  return "neutral";
}

function globalBarColor(tone: TaskTone): string {
  if (tone === "completed" || tone === "partial") return "var(--success-text)";
  if (tone === "failed") return "var(--danger-text)";
  if (tone === "cooling" || tone === "warning") return "var(--warning-text)";
  return "var(--primary)";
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
    <UiCard v-if="startupTimedOut" as="article" tone="warning" padding="md">
      <p class="text-sm font-semibold text-warning">{{ L("读取配置时间较长", "Loading Configuration Took Longer Than Expected") }}</p>
      <p class="mt-1 text-sm text-ink-secondary">{{ L("应用仍可使用，但最新状态没有及时读回来。你可以重试。", "The app is still usable, though the latest status did not arrive in time. You can retry.") }}</p>
      <UiButton variant="ghost" class="mt-3" @click="emit('retry-startup')">{{ L("重试读取", "Retry") }}</UiButton>
    </UiCard>

    <div class="dashboard-console">
      <UiCard as="section" padding="none" class="console-card console-t-smooth" :aria-label="mcisProgress.active ? L('MICS 抽样进度', 'MCIS Sampling Progress') : L('测速控制台', 'Probe Console')">
        <div class="px-4 py-4 md:px-5">
          <div class="flex items-center justify-between gap-4">
            <div class="min-w-0 space-y-1">
              <div class="flex items-center gap-2.5">
                <h2 class="text-[15px] font-semibold tracking-tight text-ink">
                  {{ mcisProgress.active ? L("MICS 抽样进度", "MCIS Sampling Progress") : L("测速控制台", "Probe Console") }}
                </h2>
                <UiBadge :tone="statusBadgeTone(statusTone)" dot :pulse="isConsoleRunning">{{ statusLabel }}</UiBadge>
              </div>
              <div class="flex flex-wrap items-center gap-x-2 gap-y-0.5 text-[13px] tabular-nums text-ink-secondary">
                <template v-if="mcisProgress.active">
                  <span>{{ mcisProgress.sourceName || L("当前输入源", "Current source") }}</span>
                  <span aria-hidden="true">·</span>
                  <span>{{ L("抽样 {done} / {total}", "Sampled {done} / {total}", { done: mcisProgress.completed, total: mcisProgress.total || "-" }) }}</span>
                  <span aria-hidden="true">·</span>
                  <span class="font-medium" :class="mcisProgress.candidateCount > 0 ? 'text-success' : 'text-ink'">{{ L("候选 {count}", "Candidates {count}", { count: mcisProgress.candidateCount }) }}</span>
                  <span aria-hidden="true">·</span>
                  <span class="font-mono text-ink-muted">{{ L("{percent}%", "{percent}%", { percent: clampedProgressPercent }) }}</span>
                </template>
                <template v-else>
                  <span>{{ L("已处理 {done} / {total}", "Processed {done} / {total}", { done: summary.processed, total: summary.total || summary.accepted || "-" }) }}</span>
                  <span aria-hidden="true">·</span>
                  <span class="font-medium" :class="validResultCount > 0 ? 'text-success' : 'text-ink'">{{ L("有效 {count}", "Passed {count}", { count: validResultCount }) }}</span>
                  <template v-if="settings">
                    <span aria-hidden="true">·</span>
                    <span>{{ settings.probeStrategy === "fast" ? L("极速模式", "Fast Mode") : L("完整模式", "Full Mode") }}</span>
                  </template>
                  <span aria-hidden="true">·</span>
                  <span class="tabular-nums text-ink-muted">
                    <span v-if="task.taskId" class="font-mono">{{ task.taskId }}</span>
                    <span v-else>{{ L("等待中", "Pending") }}</span>
                    <span class="font-mono"> ({{ clampedProgressPercent }}%)</span>
                  </span>
                </template>
              </div>
            </div>

            <div class="flex shrink-0 flex-wrap items-center justify-end gap-2">
              <UiButton v-if="noSources && !hasActiveTask" variant="primary" @click="emit('go-sources')">
                <PhPlay size="12" weight="fill" aria-hidden="true" />
                {{ L("去添加输入源", "Add Input Source") }}
              </UiButton>
              <template v-else-if="!hasActiveTask">
                <UiButton :variant="!loading && canStartTask ? 'primary' : 'ghost'" :disabled="loading || !canStartTask" @click="emit('start')">
                  <PhPlay size="12" weight="fill" aria-hidden="true" />
                  {{ taskActionLabels.start.button }}
                </UiButton>
                <UiButton v-if="canResumeTask" :variant="!loading && canResumeTask ? 'success' : 'ghost'" :disabled="loading || !canResumeTask" @click="emit('resume')">
                  <PhPlayCircle size="14" weight="fill" aria-hidden="true" />
                  {{ taskActionLabels.resume.button }}
                </UiButton>
              </template>
              <template v-else-if="canResumeTask">
                <UiButton :variant="!loading && canResumeTask ? 'success' : 'ghost'" :disabled="loading || !canResumeTask" @click="emit('resume')">
                  <PhPlayCircle size="14" weight="fill" aria-hidden="true" />
                  {{ taskActionLabels.resume.button }}
                </UiButton>
                <UiButton :variant="canCancelTask ? 'danger' : 'ghost'" :disabled="!canCancelTask" @click="emit('cancel')">
                  <PhStopCircle size="14" weight="fill" aria-hidden="true" />
                  {{ taskActionLabels.cancel.button }}
                </UiButton>
                <UiButton v-if="canStartTask" variant="ghost" :disabled="loading || !canStartTask" @click="emit('start')">
                  <PhPlay size="12" weight="fill" aria-hidden="true" />
                  {{ taskActionLabels.start.verb }}
                </UiButton>
              </template>
              <template v-else>
                <UiButton :variant="canPauseTask ? 'warning' : 'ghost'" :disabled="!canPauseTask" @click="emit('pause')">
                  <PhPause size="14" weight="fill" aria-hidden="true" />
                  {{ taskActionLabels.pause.button }}
                </UiButton>
                <UiButton :variant="canCancelTask ? 'danger' : 'ghost'" :disabled="!canCancelTask" @click="emit('cancel')">
                  <PhStopCircle size="14" weight="fill" aria-hidden="true" />
                  {{ taskActionLabels.cancel.button }}
                </UiButton>
              </template>
            </div>
          </div>

          <div v-if="noSources && !hasActiveTask" class="mt-3 rounded-control border border-dashed border-line px-3 py-2 text-[13px] text-ink-secondary">
            {{ L("还没有可用的输入源，启动前先添加一个。", "No enabled input source yet. Add one before starting.") }}
          </div>

          <div v-if="mcisProgress.active" class="mt-3 grid grid-cols-2 gap-2 border-t border-line pt-3 text-[12px] tabular-nums text-ink-secondary md:grid-cols-4">
            <span>{{ L("成功响应", "Succeeded") }} <strong class="text-ink">{{ mcisProgress.succeeded }}</strong></span>
            <span>{{ L("失败/超时", "Failed/Timeout") }} <strong class="text-ink">{{ mcisProgress.failed }}</strong></span>
            <span>{{ L("已用时", "Elapsed") }} <strong class="text-ink">{{ formatDuration(mcisProgress.elapsedMs) }}</strong></span>
            <span>{{ L("预计剩余", "ETA") }} <strong class="text-ink">{{ mcisEstimatedRemainingMS() > 0 ? formatDuration(mcisEstimatedRemainingMS()) : L("计算中", "Calculating") }}</strong></span>
          </div>
        </div>

        <div class="ui-progress-track" role="progressbar" aria-valuemin="0" aria-valuemax="100" :aria-valuenow="clampedProgressPercent">
          <div class="ui-progress-fill" :style="{ backgroundColor: globalBarColor(statusTone), transform: `scaleX(${clampedProgressPercent / 100})` }"></div>
        </div>

        <PipelineFunnel :active-stage="task.stage" :funnel="effectiveFunnel" :rail-mode="railMode" :selected-stage="diagnosticsOpen ? selectedStage : null" :settings="settings" :status-tone="statusTone" :task-active="hasActiveTask" @select-stage="selectStage" />
      </UiCard>

      <div class="mt-3 flex flex-wrap items-center justify-between gap-2 px-1 text-[13px] text-ink-secondary">
        <div class="flex items-center gap-2">
          <span>{{ L("底轨显示：", "Rail mode:") }}</span>
          <button type="button" class="console-rail-btn console-t-smooth" :class="railMode === 'progress' ? 'is-active' : ''" @click="railMode = 'progress'">{{ L("进度条", "Progress") }}</button>
          <span aria-hidden="true" class="text-ink-muted">|</span>
          <button type="button" class="console-rail-btn console-t-smooth" :class="railMode === 'stage' ? 'is-active' : ''" @click="railMode = 'stage'">{{ L("本阶段转化率", "Stage rate") }}</button>
        </div>
        <span>{{ settings ? L("点击任意阶段切换下方诊断与参数", "Click any stage to switch diagnostics and parameters below") : L("点击任意阶段查看下方诊断明细", "Click any stage to view diagnostics below") }}</span>
      </div>
    </div>

    <div class="dashboard-console">
      <PipelineStageDrawer
        :entry="effectiveFunnel[selectedStage]"
        :loading="loading"
        :open="diagnosticsOpen"
        :settings="settings"
        :source-profiles="sourceProfiles"
        :stage-key="selectedStage"
        :task-active="hasActiveTask"
        @go-sources="emit('go-sources')"
        @select-stage="selectStage"
        @settings-change="emit('settings-change')"
        @switch-source-profile="emit('switch-source-profile', $event)"
        @toggle-open="toggleDiagnosticsOpen"
      />
    </div>

    <UiCard as="details" padding="none" class="dashboard-port-card ui-collapse overflow-hidden">
      <summary class="cursor-pointer px-4 py-3 text-sm font-semibold text-ink-secondary">{{ L("测速端口与策略", "Probe Port & Policy") }}</summary>
      <div class="p-4">
        <div class="grid grid-cols-2 gap-3 xl:grid-cols-4">
          <div class="min-w-0">
            <p class="text-sm font-medium text-ink-muted">{{ L("全局测速端口", "Global Probe Port") }}</p>
            <strong class="mt-1 block truncate text-base font-semibold text-ink">{{ resolvedGlobalPort() || "-" }}</strong>
          </div>
          <div class="min-w-0">
            <p class="text-sm font-medium text-ink-muted">{{ L("输入源端口", "Source Ports") }}</p>
            <strong class="mt-1 block truncate text-base font-semibold text-ink">{{ taskContextPorts().join(" / ") || L("未指定", "Not specified") }}</strong>
          </div>
          <div class="min-w-0">
            <p class="text-sm font-medium text-ink-muted">{{ L("当前测试端口", "Current Test Port") }}</p>
            <strong class="mt-1 block break-words text-base font-semibold text-primary">{{ taskCurrentPortLabel() }}</strong>
          </div>
          <div class="min-w-0">
            <p class="text-sm font-medium text-ink-muted">{{ L("端口策略", "Port Policy") }}</p>
            <strong class="mt-1 block truncate text-base font-semibold text-ink">{{ portPolicyLabel(resolvedPortPolicy()) }}</strong>
          </div>
          <div class="col-span-2 min-w-0 xl:col-span-4">
            <p class="text-sm font-medium text-ink-muted">{{ L("当前测速地址", "Current Download URL") }}</p>
            <strong class="mt-1 block break-all font-mono text-sm font-semibold text-ink">{{ currentSpeedTestURL || "-" }}</strong>
          </div>
        </div>
      </div>
    </UiCard>

    <UiCard as="details" open padding="none" class="dashboard-speed-card ui-collapse overflow-hidden">
      <summary class="cursor-pointer px-4 py-3 text-sm font-semibold text-ink-secondary">
        {{ L("实时测速详情", "Live Speed Details") }}
        <UiBadge v-if="showDownloadSpeedTable" tone="info" class="ml-2">{{ L("并发 {count}", "Concurrency {count}", { count: downloadSpeedConcurrency }) }}</UiBadge>
      </summary>
      <div v-if="showDownloadSpeedTable" class="p-4">
        <p v-if="downloadSpeedState.url" class="mb-3 break-all text-xs text-ink-muted">{{ L("当前测速地址：", "Current URL: ") }}<span class="font-mono text-ink-secondary">{{ downloadSpeedState.url }}</span></p>
        <table class="w-full table-fixed text-left" :aria-label="L('实时测速详情', 'Live Speed Details')">
          <colgroup>
            <col class="w-[40%]" />
            <col class="w-[15%]" />
            <col class="w-[22.5%]" />
            <col class="w-[22.5%]" />
          </colgroup>
          <thead>
            <tr class="text-xs font-medium text-ink-muted">
              <th scope="col" class="pb-2 pr-3 font-medium">IP</th>
              <th scope="col" class="pb-2 pr-3 font-medium">COLO</th>
              <th scope="col" class="pb-2 pr-3 font-medium">{{ L("实时速率", "Live Speed") }}</th>
              <th scope="col" class="pb-2 font-medium">{{ L("平均速率", "Avg Speed") }}</th>
            </tr>
          </thead>
          <tbody>
            <tr v-for="row in downloadSpeedRows" :key="row.ip" class="align-top">
              <td class="truncate py-1 pr-3 font-mono text-xs text-ink-secondary" :title="row.ip">{{ row.ip }}</td>
              <td class="truncate py-1 pr-3 text-xs text-ink-secondary">{{ row.colo || "-" }}</td>
              <td class="whitespace-nowrap py-1 pr-3 text-xs font-semibold tabular-nums text-primary">{{ formatSpeed(row.currentSpeedMbS) }}</td>
              <td class="whitespace-nowrap py-1 text-xs font-semibold tabular-nums text-success">{{ formatSpeed(row.averageSpeedMbS) }}</td>
            </tr>
          </tbody>
        </table>
        <UiEmptyState v-if="downloadSpeedRows.length === 0" compact :title="L('当前没有正在测速的 IP。', 'No IP is currently running a speed test.')" class="mt-2" />
        <p class="mt-3 text-xs text-ink-muted">{{ L("并发测速时每个 IP 一行；采样停止后会自动移除。", "Shows one row per IP during concurrent speed tests; removed automatically when sampling ends.") }}</p>
      </div>
      <div v-else class="p-4">
        <p v-if="downloadSpeedState.url" class="mb-3 break-all text-xs text-ink-muted">{{ L("当前测速地址：", "Current URL: ") }}<span class="font-mono text-ink-secondary">{{ downloadSpeedState.url }}</span></p>
        <div class="grid grid-cols-2 gap-3 xl:grid-cols-4">
          <div class="min-w-0">
            <p class="text-sm font-medium text-ink-muted">IP</p>
            <strong class="mt-1 block truncate text-base font-semibold text-ink">{{ downloadSpeedState.active || downloadSpeedState.ip ? downloadSpeedState.ip || "-" : "-" }}</strong>
          </div>
          <div class="min-w-0">
            <p class="text-sm font-medium text-ink-muted">COLO</p>
            <strong class="mt-1 block truncate text-base font-semibold text-ink">{{ downloadSpeedState.active || downloadSpeedState.colo ? downloadSpeedState.colo || "-" : "-" }}</strong>
          </div>
          <div class="min-w-0">
            <p class="text-sm font-medium text-ink-muted">{{ L("实时速率", "Live Speed") }}</p>
            <strong class="mt-1 block truncate text-base font-semibold text-primary">{{ formatSpeed(downloadSpeedState.currentSpeedMbS) }}</strong>
          </div>
          <div class="min-w-0">
            <p class="text-sm font-medium text-ink-muted">{{ L("平均速率", "Avg Speed") }}</p>
            <strong class="mt-1 block truncate text-base font-semibold text-success">{{ formatSpeed(downloadSpeedState.averageSpeedMbS) }}</strong>
          </div>
        </div>
      </div>
    </UiCard>

    <TaskProcessView :entries="processTrace" :format-timestamp="formatTimestamp" :title="L('实时测试进程', 'Live Probe Process')" @clear="emit('clear-process')" />
  </section>

  <section v-else class="dashboard-workbench space-y-4">
    <UiCard v-if="startupTimedOut" as="article" tone="warning" padding="md">
      <p class="text-sm font-semibold text-warning">{{ L("读取配置时间较长", "Loading Configuration Took Longer Than Expected") }}</p>
      <p class="mt-1 text-sm text-ink-secondary">{{ L("最新状态没有及时读回来，可以重试。", "The latest status did not arrive in time. You can retry.") }}</p>
      <UiButton variant="ghost" class="mt-3" @click="emit('retry-startup')">{{ L("重试读取", "Retry") }}</UiButton>
    </UiCard>

    <div class="dashboard-console">
      <UiCard as="section" padding="none" class="console-card console-t-smooth" :aria-label="mcisProgress.active ? L('MICS 抽样进度', 'MCIS Sampling Progress') : L('测速控制台', 'Probe Console')">
        <div class="flex flex-col gap-1 px-4 py-4">
          <div class="flex items-center justify-between gap-3">
            <UiBadge :tone="statusBadgeTone(statusTone)" dot :pulse="isConsoleRunning">{{ statusLabel }}</UiBadge>
            <span class="shrink-0 text-[18px] font-semibold leading-none tracking-[-0.025em] tabular-nums text-ink">{{ clampedProgressPercent }}%</span>
          </div>
          <div class="flex flex-wrap items-center gap-x-2 text-[13px] tabular-nums text-ink-secondary">
            <template v-if="mcisProgress.active">
              <span>{{ L("抽样 {done} / {total}", "Sampled {done} / {total}", { done: mcisProgress.completed, total: mcisProgress.total || "-" }) }}</span>
              <span aria-hidden="true">·</span>
              <span class="font-medium" :class="mcisProgress.candidateCount > 0 ? 'text-success' : 'text-ink'">{{ L("候选 {count}", "Candidates {count}", { count: mcisProgress.candidateCount }) }}</span>
            </template>
            <template v-else>
              <span>{{ L("已处理 {done} / {total}", "Processed {done} / {total}", { done: summary.processed, total: summary.total || summary.accepted || "-" }) }}</span>
              <span aria-hidden="true">·</span>
              <span class="font-medium" :class="validResultCount > 0 ? 'text-success' : 'text-ink'">{{ L("有效 {count}", "Passed {count}", { count: validResultCount }) }}</span>
              <template v-if="settings">
                <span aria-hidden="true">·</span>
                <span>{{ settings.probeStrategy === "fast" ? L("极速模式", "Fast Mode") : L("完整模式", "Full Mode") }}</span>
              </template>
            </template>
          </div>
          <div v-if="mcisProgress.active" class="mt-1 flex items-center justify-between gap-3 text-[12px] tabular-nums text-ink-muted">
            <span class="truncate">{{ mcisProgress.sourceName || L("当前输入源", "Current source") }}</span>
            <span class="shrink-0">{{ mcisProgress.completed }}/{{ mcisProgress.total || "-" }} · {{ formatDuration(mcisProgress.elapsedMs) }}</span>
          </div>
          <div v-if="noSources && !hasActiveTask" class="mt-2 rounded-control border border-dashed border-line px-3 py-2 text-[12px] text-ink-secondary">
            {{ L("还没有可用的输入源，启动前先添加一个。", "No enabled input source yet. Add one before starting.") }}
          </div>
        </div>

        <div class="ui-progress-track" role="progressbar" aria-valuemin="0" aria-valuemax="100" :aria-valuenow="clampedProgressPercent">
          <div class="ui-progress-fill" :style="{ backgroundColor: globalBarColor(statusTone), transform: `scaleX(${clampedProgressPercent / 100})` }"></div>
        </div>

        <PipelineFunnel :active-stage="task.stage" :funnel="effectiveFunnel" mobile :rail-mode="railMode" :selected-stage="diagnosticsOpen ? selectedStage : null" :settings="settings" :status-tone="statusTone" :task-active="hasActiveTask" @select-stage="selectStage" />

        <div class="flex gap-2 border-t border-line p-3">
          <UiButton v-if="noSources && !hasActiveTask" variant="primary" size="lg" block @click="emit('go-sources')">
            <PhPlay class="shrink-0" size="14" weight="fill" aria-hidden="true" />
            {{ L("去添加输入源", "Add Input Source") }}
          </UiButton>
          <template v-else-if="!hasActiveTask">
            <UiButton :variant="!loading && canStartTask ? 'primary' : 'ghost'" size="lg" class="flex-1" :disabled="loading || !canStartTask" @click="emit('start')">
              <PhPlay class="shrink-0" size="14" weight="fill" aria-hidden="true" />
              {{ taskActionLabels.start.verb }}
            </UiButton>
            <UiButton v-if="canResumeTask" :variant="!loading && canResumeTask ? 'success' : 'ghost'" size="lg" class="flex-1" :disabled="loading || !canResumeTask" @click="emit('resume')">
              <PhPlayCircle class="shrink-0" size="15" weight="fill" aria-hidden="true" />
              {{ taskActionLabels.resume.verb }}
            </UiButton>
          </template>
          <template v-else-if="canResumeTask">
            <UiButton :variant="!loading && canResumeTask ? 'success' : 'ghost'" size="lg" class="flex-1" :disabled="loading || !canResumeTask" @click="emit('resume')">
              <PhPlayCircle class="shrink-0" size="15" weight="fill" aria-hidden="true" />
              {{ taskActionLabels.resume.verb }}
            </UiButton>
            <UiButton :variant="canCancelTask ? 'danger' : 'ghost'" size="lg" class="flex-1" :disabled="!canCancelTask" @click="emit('cancel')">
              <PhStopCircle class="shrink-0" size="15" weight="fill" aria-hidden="true" />
              {{ taskActionLabels.cancel.verb }}
            </UiButton>
          </template>
          <template v-else>
            <UiButton :variant="canPauseTask ? 'warning' : 'ghost'" size="lg" class="flex-1" :disabled="!canPauseTask" @click="emit('pause')">
              <PhPause class="shrink-0" size="15" weight="fill" aria-hidden="true" />
              {{ taskActionLabels.pause.verb }}
            </UiButton>
            <UiButton :variant="canCancelTask ? 'danger' : 'ghost'" size="lg" class="flex-1" :disabled="!canCancelTask" @click="emit('cancel')">
              <PhStopCircle class="shrink-0" size="15" weight="fill" aria-hidden="true" />
              {{ taskActionLabels.cancel.verb }}
            </UiButton>
          </template>
        </div>
      </UiCard>

      <div class="mt-3 flex flex-wrap items-center justify-between gap-2 px-1 text-[13px] text-ink-secondary">
        <div class="flex items-center gap-2">
          <span>{{ L("底轨显示：", "Rail mode:") }}</span>
          <button type="button" class="console-rail-btn console-t-smooth" :class="railMode === 'progress' ? 'is-active' : ''" @click="railMode = 'progress'">{{ L("进度条", "Progress") }}</button>
          <span aria-hidden="true" class="text-ink-muted">|</span>
          <button type="button" class="console-rail-btn console-t-smooth" :class="railMode === 'stage' ? 'is-active' : ''" @click="railMode = 'stage'">{{ L("本阶段转化率", "Stage rate") }}</button>
        </div>
        <span>{{ settings ? L("点击任意阶段切换下方诊断与参数", "Click any stage to switch diagnostics and parameters below") : L("点击任意阶段查看下方诊断明细", "Click any stage to view diagnostics below") }}</span>
      </div>
    </div>

    <div class="dashboard-console">
      <PipelineStageDrawer
        :entry="effectiveFunnel[selectedStage]"
        :loading="loading"
        :open="diagnosticsOpen"
        :settings="settings"
        :source-profiles="sourceProfiles"
        :stage-key="selectedStage"
        :task-active="hasActiveTask"
        @go-sources="emit('go-sources')"
        @select-stage="selectStage"
        @settings-change="emit('settings-change')"
        @switch-source-profile="emit('switch-source-profile', $event)"
        @toggle-open="toggleDiagnosticsOpen"
      />
    </div>

    <UiCard as="details" padding="none" class="dashboard-port-card ui-collapse overflow-hidden">
      <summary class="cursor-pointer px-4 py-3 text-sm font-semibold text-ink-secondary">{{ L("测速端口与策略", "Probe Port & Policy") }}</summary>
      <div class="p-4">
        <div class="grid grid-cols-2 gap-3">
          <div class="min-w-0">
            <p class="text-xs font-medium text-ink-muted">{{ L("全局端口", "Global Port") }}</p>
            <strong class="mt-1 block truncate text-base font-semibold text-ink">{{ resolvedGlobalPort() || "-" }}</strong>
          </div>
          <div class="min-w-0">
            <p class="text-xs font-medium text-ink-muted">{{ L("实际端口", "Active Port") }}</p>
            <strong class="mt-1 block break-words text-base font-semibold text-primary">{{ taskCurrentPortLabel() }}</strong>
          </div>
          <div class="min-w-0">
            <p class="text-xs font-medium text-ink-muted">{{ L("源端口", "Source Ports") }}</p>
            <strong class="mt-1 block truncate text-base font-semibold text-ink">{{ taskContextPorts().join(" / ") || L("未指定", "Not specified") }}</strong>
          </div>
          <div class="min-w-0">
            <p class="text-xs font-medium text-ink-muted">{{ L("策略", "Policy") }}</p>
            <strong class="mt-1 block truncate text-base font-semibold text-ink">{{ portPolicyLabel(resolvedPortPolicy()) }}</strong>
          </div>
          <div class="col-span-2 min-w-0">
            <p class="text-xs font-medium text-ink-muted">{{ L("当前测速地址", "Current Download URL") }}</p>
            <strong class="mt-1 block break-all font-mono text-xs font-semibold text-ink">{{ currentSpeedTestURL || "-" }}</strong>
          </div>
        </div>
      </div>
    </UiCard>

    <UiCard as="details" open padding="none" class="dashboard-speed-card ui-collapse overflow-hidden">
      <summary class="cursor-pointer px-4 py-3 text-sm font-semibold text-ink-secondary">
        {{ L("实时测速详情", "Live Speed Details") }}
        <UiBadge v-if="showDownloadSpeedTable" tone="info" class="ml-2">{{ L("并发 {count}", "Concurrency {count}", { count: downloadSpeedConcurrency }) }}</UiBadge>
      </summary>
      <div v-if="showDownloadSpeedTable" class="p-4">
        <p v-if="downloadSpeedState.url" class="mb-3 break-all text-xs text-ink-muted">{{ L("当前测速地址：", "Current URL: ") }}<span class="font-mono text-ink-secondary">{{ downloadSpeedState.url }}</span></p>
        <table class="w-full table-fixed text-left" :aria-label="L('实时测速详情', 'Live Speed Details')">
          <colgroup>
            <col class="w-[44%]" />
            <col class="w-[13%]" />
            <col class="w-[21.5%]" />
            <col class="w-[21.5%]" />
          </colgroup>
          <thead>
            <tr class="text-[11px] font-medium text-ink-muted">
              <th scope="col" class="pb-2 pr-1.5 font-medium">IP</th>
              <th scope="col" class="pb-2 pr-1.5 font-medium">COLO</th>
              <th scope="col" class="pb-2 pr-1.5 font-medium">{{ L("实时速率", "Live Speed") }}</th>
              <th scope="col" class="pb-2 font-medium">{{ L("平均速率", "Avg Speed") }}</th>
            </tr>
          </thead>
          <tbody>
            <tr v-for="row in downloadSpeedRows" :key="row.ip" class="align-top">
              <td class="truncate py-1 pr-1.5 font-mono text-xs text-ink-secondary" :title="row.ip">{{ row.ip }}</td>
              <td class="truncate py-1 pr-1.5 text-xs text-ink-secondary">{{ row.colo || "-" }}</td>
              <td class="whitespace-nowrap py-1 pr-1.5 text-[11px] font-semibold tabular-nums text-primary">{{ formatSpeed(row.currentSpeedMbS) }}</td>
              <td class="whitespace-nowrap py-1 text-[11px] font-semibold tabular-nums text-success">{{ formatSpeed(row.averageSpeedMbS) }}</td>
            </tr>
          </tbody>
        </table>
        <UiEmptyState v-if="downloadSpeedRows.length === 0" compact :title="L('当前没有正在测速的 IP。', 'No IP is currently running a speed test.')" class="mt-2" />
        <p class="mt-3 text-xs text-ink-muted">{{ L("并发测速时每个 IP 一行；采样停止后会自动移除。", "Shows one row per IP during concurrent speed tests; removed automatically when sampling ends.") }}</p>
      </div>
      <div v-else class="p-4">
        <p v-if="downloadSpeedState.url" class="mb-3 break-all text-xs text-ink-muted">{{ L("当前测速地址：", "Current URL: ") }}<span class="font-mono text-ink-secondary">{{ downloadSpeedState.url }}</span></p>
        <div class="grid grid-cols-2 gap-3">
          <div class="min-w-0">
            <p class="text-xs font-medium text-ink-muted">IP</p>
            <strong class="mt-1 block truncate text-base font-semibold text-ink">{{ downloadSpeedState.active || downloadSpeedState.ip ? downloadSpeedState.ip || "-" : "-" }}</strong>
          </div>
          <div class="min-w-0">
            <p class="text-xs font-medium text-ink-muted">COLO</p>
            <strong class="mt-1 block truncate text-base font-semibold text-ink">{{ downloadSpeedState.active || downloadSpeedState.colo ? downloadSpeedState.colo || "-" : "-" }}</strong>
          </div>
          <div class="min-w-0">
            <p class="text-xs font-medium text-ink-muted">{{ L("实时速率", "Live Speed") }}</p>
            <strong class="mt-1 block truncate text-base font-semibold text-primary">{{ formatSpeed(downloadSpeedState.currentSpeedMbS) }}</strong>
          </div>
          <div class="min-w-0">
            <p class="text-xs font-medium text-ink-muted">{{ L("平均速率", "Avg Speed") }}</p>
            <strong class="mt-1 block truncate text-base font-semibold text-success">{{ formatSpeed(downloadSpeedState.averageSpeedMbS) }}</strong>
          </div>
        </div>
      </div>
    </UiCard>

    <TaskProcessView :entries="processTrace" :format-timestamp="formatTimestamp" mobile :title="L('实时测试进程', 'Live Probe Process')" @clear="emit('clear-process')" />
  </section>
</template>
