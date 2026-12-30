<script setup vapor lang="ts">
import { computed } from "vue";
import IconPhCaretRight from "~icons/ph/caret-right";
import IconPhGearSix from "~icons/ph/gear-six";
import type { TaskTone } from "../../lib/bridge";
import type { SettingsForm } from "../../lib/config/settingsForm";
import { L } from "../../lib/i18n";
import { FUNNEL_STAGE_ORDER, type FunnelStageKey, type StageFunnelEntry, type StageFunnelState } from "../../lib/probe/stageFunnel";

const props = withDefaults(
  defineProps<{
    activeStage: string;
    funnel: StageFunnelState;
    mobile?: boolean;
    railMode: "progress" | "stage";
    selectedStage?: FunnelStageKey | null;
    settings?: SettingsForm | null;
    statusTone?: TaskTone;
    taskActive?: boolean;
  }>(),
  {
    mobile: false,
    selectedStage: null,
    settings: null,
    statusTone: "idle",
    taskActive: false,
  },
);

const emit = defineEmits<{
  (event: "select-stage", key: FunnelStageKey): void;
}>();

const stageMeta: Record<FunnelStageKey, { index: string; short: string }> = {
  get stage0_pool() {
    return { index: "0", short: L("IP 池", "IP Pool") };
  },
  get stage1_tcp() {
    return { index: "1", short: L("TCP 筛选", "TCP Filter") };
  },
  get stage2_trace() {
    return { index: "2", short: L("追踪探测", "Trace / COLO") };
  },
  get stage3_get() {
    return { index: "3", short: L("文件测速", "Speed Test") };
  },
};

const isTaskRunning = computed(() => props.taskActive && (props.statusTone === "running" || props.statusTone === "preparing"));
const isTaskPaused = computed(() => props.taskActive && props.statusTone === "cooling");
const isTaskCancelled = computed(() => props.statusTone === "cancelled");
const isTaskFailed = computed(() => props.statusTone === "failed");

function matchesActiveStage(key: FunnelStageKey): boolean {
  const active = props.activeStage.trim().toLowerCase();
  if (key === "stage0_pool") return active === "stage0_pool" || active === "stage0_mcis";
  if (key === "stage2_trace") return active === "stage2_trace" || active === "stage2_head";
  return active === key;
}

function isStageFastSkipped(key: FunnelStageKey): boolean {
  return key === "stage3_get" && props.settings?.probeStrategy === "fast";
}

function isStagePulsing(entry: StageFunnelEntry): boolean {
  if (!isTaskRunning.value) return false;
  return entry.status === "running" || matchesActiveStage(entry.key);
}

function isStageHalted(entry: StageFunnelEntry): boolean {
  if (entry.status === "stopped") return true;
  if (isTaskCancelled.value && entry.status === "running") return true;
  return false;
}

function isStageFailed(entry: StageFunnelEntry): boolean {
  if (entry.status === "failed") return true;
  if (isTaskFailed.value && entry.status === "running") return true;
  return false;
}

function hasData(entry: StageFunnelEntry): boolean {
  return entry.input > 0 || entry.passed > 0 || entry.failed > 0;
}

function isStageWarning(entry: StageFunnelEntry): boolean {
  if (isStageFastSkipped(entry.key) || isStageFailed(entry) || isStagePulsing(entry)) return false;
  if (isStageHalted(entry)) return true;
  if (isTaskPaused.value && matchesActiveStage(entry.key)) return true;
  return entry.status === "empty" && entry.input > 0;
}

function isStageSkipped(entry: StageFunnelEntry): boolean {
  return isStageFastSkipped(entry.key) || (entry.status === "skipped" && !hasData(entry));
}

function isStagePending(entry: StageFunnelEntry): boolean {
  return !isStageSkipped(entry) && !isStagePulsing(entry) && !isStageWarning(entry) && !isStageFailed(entry) && !hasData(entry);
}

function dropTotal(entry: StageFunnelEntry): number {
  if (entry.failed > 0) return entry.failed;
  const reasonSum = entry.reasons.reduce((sum, item) => sum + item.count, 0);
  if (reasonSum > 0) return reasonSum;
  return Math.max(0, entry.input - entry.passed);
}

function stageRatePercent(entry: StageFunnelEntry): number | null {
  if (isStageSkipped(entry) || isStagePending(entry)) return null;
  const base = entry.status === "running" && entry.processed > 0 ? entry.processed : entry.input;
  if (base <= 0) return null;
  return Math.min(100, Math.max(0, Math.round((entry.passed / base) * 100)));
}

function progressPercent(entry: StageFunnelEntry): number {
  if (entry.input > 0 && entry.processed > 0) {
    return Math.min(100, Math.max(0, Math.round((entry.processed / entry.input) * 100)));
  }
  if (entry.status === "done" || (entry.status === "empty" && entry.input > 0)) {
    return 100;
  }
  return 0;
}

function railPercent(entry: StageFunnelEntry): number {
  if (isStageSkipped(entry) || isStagePending(entry)) return 0;
  if (props.railMode === "progress") {
    return progressPercent(entry);
  }
  return stageRatePercent(entry) ?? 0;
}

function stageRailColor(entry: StageFunnelEntry): string {
  if (isStageFailed(entry)) return "var(--danger-text)";
  if (isStagePulsing(entry)) return "var(--primary)";
  if (isStageWarning(entry)) return "var(--warning-text)";
  if (entry.status === "done") return "var(--success-text)";
  return "transparent";
}

function stageEdgeColor(entry: StageFunnelEntry): string | null {
  if (isStageFailed(entry)) return "var(--danger-text)";
  if (isStagePulsing(entry)) return "var(--primary)";
  if (isStageWarning(entry)) return "var(--warning-text)";
  if (props.selectedStage === entry.key) return "var(--primary)";
  return null;
}

function stageCellClasses(entry: StageFunnelEntry): string[] {
  const classes = ["console-stage-cell", "console-t-smooth"];
  if (isStageWarning(entry)) classes.push("is-warning");
  if (isStageFailed(entry)) classes.push("is-failed");
  if (props.selectedStage === entry.key) classes.push("is-selected");
  if (isStageSkipped(entry)) classes.push("is-skipped");
  else if (isStagePending(entry)) classes.push("is-pending");
  return classes;
}

function outputTextClass(entry: StageFunnelEntry): string {
  if (isStageFailed(entry)) return "text-danger";
  if (isStageWarning(entry)) return "text-warning";
  return "text-ink";
}

function rateTextClass(entry: StageFunnelEntry): string {
  if (isStageFailed(entry)) return "text-danger";
  if (isStageWarning(entry)) return "text-warning";
  return "text-ink-secondary";
}

function stageRateLabel(entry: StageFunnelEntry): string {
  const pct = stageRatePercent(entry);
  return pct === null ? "—" : `${pct}%`;
}

function stageFootnote(entry: StageFunnelEntry): string {
  if (isStageFastSkipped(entry.key)) return L("极速模式已跳过", "Skipped in Fast mode");
  if (isStageFailed(entry)) return L("阶段异常中止", "Stopped with error");
  if (isStageHalted(entry)) {
    const dropped = dropTotal(entry);
    return dropped > 0 ? L("已终止 · 淘汰 {count}", "Stopped · Drop {count}", { count: dropped }) : L("已终止", "Stopped");
  }
  if (isTaskPaused.value && matchesActiveStage(entry.key)) return L("暂停 / 冷却中", "Paused / Cooling");
  if (entry.reasons.length > 0) {
    const first = entry.reasons[0];
    const totalDrop = dropTotal(entry);
    const rest = Math.max(0, totalDrop - first.count);
    if (entry.reasons.length === 1 && rest === 0) {
      return `${first.label} ${first.count}`;
    }
    if (entry.reasons.length >= 2 && first.label.length <= 4 && entry.reasons[1].label.length <= 4 && rest === entry.reasons[1].count) {
      return `${first.label} ${first.count} · ${entry.reasons[1].label} ${entry.reasons[1].count}`;
    }
    return rest > 0 ? `${first.label} ${first.count} · ${L("余 {rest}", "+{rest}", { rest })}` : `${first.label} ${first.count}`;
  }
  if (entry.failed > 0) return L("淘汰 {count}", "Drop {count}", { count: entry.failed });
  if (entry.status === "skipped") return L("未执行", "Skipped");
  if (isStagePulsing(entry)) return L("处理中…", "Running...");
  if (entry.status === "done") return L("全部通过", "All passed");
  return L("等待上游输入", "Waiting for input");
}

function stageTooltip(entry: StageFunnelEntry): string {
  const parts: string[] = [];
  if (entry.reasons.length > 0) {
    parts.push(entry.reasons.map((item) => `${item.label} ${item.count}`).join(" · "));
  }
  parts.push(props.settings ? L("点击切换下方诊断与参数", "Click to inspect diagnostics and parameters below") : L("点击查看下方诊断明细", "Click to inspect diagnostics below"));
  return parts.join(" | ");
}
</script>

<template>
  <div class="console-pipeline-grid" :class="mobile ? 'is-mobile' : ''" role="list" :aria-label="L('测速阶段漏斗', 'Probe stage funnel')">
    <button v-for="key in FUNNEL_STAGE_ORDER" :key="key" type="button" role="listitem" :class="stageCellClasses(funnel[key])" :aria-pressed="selectedStage === key" :title="stageTooltip(funnel[key])" @click="emit('select-stage', key)">
      <span v-if="stageEdgeColor(funnel[key])" class="console-stage-edge" :style="{ backgroundColor: stageEdgeColor(funnel[key]) || undefined }" aria-hidden="true"></span>

      <!-- 桌面端三层纵向信息栈 -->
      <div v-if="!mobile" class="flex flex-col gap-3">
        <div class="flex items-center justify-between gap-2">
          <div class="flex min-w-0 items-center gap-2">
            <span class="font-mono text-[13px] tabular-nums text-ink-muted">{{ stageMeta[key].index }}</span>
            <span class="truncate text-[15px] font-semibold text-ink">{{ stageMeta[key].short }}</span>
            <span v-if="isStagePulsing(funnel[key])" class="ui-dot ui-pulse-dot text-primary" aria-hidden="true"></span>
            <IconPhGearSix class="console-gear-hint console-t-smooth h-3.5 w-3.5 shrink-0 text-ink-muted" aria-hidden="true" />
          </div>
          <span class="shrink-0 text-[13px] font-medium tabular-nums" :class="rateTextClass(funnel[key])">{{ stageRateLabel(funnel[key]) }}</span>
        </div>

        <div class="flex items-baseline gap-1.5">
          <span v-if="isStagePending(funnel[key])" class="text-[26px] font-semibold leading-none tracking-[-0.025em] tabular-nums text-ink-muted">—</span>
          <span v-else-if="isStageSkipped(funnel[key])" class="text-[15px] font-medium leading-[26px] text-ink-secondary">{{ L("已跳过", "Skipped") }}</span>
          <template v-else>
            <span class="text-[26px] font-semibold leading-none tracking-[-0.025em] tabular-nums" :class="outputTextClass(funnel[key])">{{ funnel[key].passed }}</span>
            <span class="text-[13px] tabular-nums text-ink-muted">/ {{ funnel[key].input || "-" }}</span>
          </template>
        </div>

        <p class="m-0 truncate text-[13px] text-ink-secondary">{{ stageFootnote(funnel[key]) }}</p>
      </div>

      <!-- 移动端双栏紧凑漏斗行 -->
      <div v-else class="flex w-full items-center justify-between gap-3">
        <div class="min-w-0 flex-1">
          <div class="flex items-center gap-2">
            <span class="font-mono text-[13px] tabular-nums text-ink-muted">{{ stageMeta[key].index }}</span>
            <span class="truncate text-[15px] font-semibold text-ink">{{ stageMeta[key].short }}</span>
            <span v-if="isStagePulsing(funnel[key])" class="ui-dot ui-pulse-dot text-primary" aria-hidden="true"></span>
          </div>
          <p class="mt-0.5 truncate pl-5 text-[13px] text-ink-secondary">{{ stageFootnote(funnel[key]) }}</p>
        </div>

        <div class="flex shrink-0 flex-col items-end">
          <div class="flex items-baseline gap-1">
            <span v-if="isStagePending(funnel[key])" class="text-[18px] font-semibold leading-none tracking-[-0.025em] tabular-nums text-ink-muted">—</span>
            <span v-else-if="isStageSkipped(funnel[key])" class="text-[13px] font-medium text-ink-secondary">{{ L("已跳过", "Skipped") }}</span>
            <template v-else>
              <span class="text-[18px] font-semibold leading-none tracking-[-0.025em] tabular-nums" :class="outputTextClass(funnel[key])">{{ funnel[key].passed }}</span>
              <span class="text-[13px] tabular-nums text-ink-muted">/ {{ funnel[key].input || "-" }}</span>
            </template>
          </div>
          <div class="mt-0.5 flex items-center gap-0.5 text-[13px] tabular-nums">
            <span :class="rateTextClass(funnel[key])">{{ stageRateLabel(funnel[key]) }}</span>
            <IconPhCaretRight width="12" height="12" class="text-ink-muted" aria-hidden="true" />
          </div>
        </div>
      </div>

      <!-- 贴底 2px 转化/留存进度轨 -->
      <div class="ui-progress-track pointer-events-none absolute inset-x-0 bottom-0" aria-hidden="true">
        <div class="ui-progress-fill" :style="{ transform: `scaleX(${railPercent(funnel[key]) / 100})`, backgroundColor: stageRailColor(funnel[key]) }"></div>
      </div>
    </button>
  </div>
</template>
