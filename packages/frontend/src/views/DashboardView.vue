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
import DashboardActivityCard from "./dashboard/DashboardActivityCard.vue";
import DashboardExportCard from "./dashboard/DashboardExportCard.vue";
import DashboardPortCard from "./dashboard/DashboardPortCard.vue";
import DashboardSpeedCard from "./dashboard/DashboardSpeedCard.vue";
import { actionButtonClass, formatDuration, mcisEstimatedRemainingMS as estimateMcisRemainingMS, toneDotClass } from "./dashboard/helpers";
import type { ActivityEntry, DownloadSpeedState, ProcessEntry, ProbeConfigSummary, SummaryStats, TaskState, TimestampFormatOptions } from "./dashboard/types";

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

function mcisEstimatedRemainingMS() {
  return estimateMcisRemainingMS(mcisProgress);
}

function formatTimestampLabel(value: string, options?: TimestampFormatOptions) {
  return formatTimestamp(value, options);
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

    <DashboardPortCard :current-speed-test-url="currentSpeedTestURL" platform="desktop" :probe-config="probeConfig" :task-snapshot="taskSnapshot" />

    <DashboardSpeedCard :download-speed-concurrency="downloadSpeedConcurrency" :download-speed-rows="downloadSpeedRows" :download-speed-state="downloadSpeedState" platform="desktop" :show-download-speed-table="showDownloadSpeedTable" />

    <TaskProcessView :entries="processTrace" :format-timestamp="formatTimestamp" :title="L('实时测试进程', 'Live Probe Process')" @clear="emit('clear-process')" />

    <div class="grid gap-5 xl:grid-cols-2">
      <DashboardActivityCard :activity-feed="activityFeed" :format-timestamp-label="formatTimestampLabel" />

      <DashboardExportCard :export-history="exportHistory" :format-timestamp-label="formatTimestampLabel" @open-history-target="emit('open-history-target', $event)" />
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

    <DashboardPortCard :current-speed-test-url="currentSpeedTestURL" platform="mobile" :probe-config="probeConfig" :task-snapshot="taskSnapshot" />

    <DashboardSpeedCard :download-speed-concurrency="downloadSpeedConcurrency" :download-speed-rows="downloadSpeedRows" :download-speed-state="downloadSpeedState" platform="mobile" :show-download-speed-table="showDownloadSpeedTable" />

    <TaskProcessView :entries="processTrace" :format-timestamp="formatTimestamp" mobile :title="L('实时测试进程', 'Live Probe Process')" @clear="emit('clear-process')" />
  </section>
</template>
