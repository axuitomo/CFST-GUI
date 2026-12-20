<script setup vapor lang="ts">
import { computed } from "vue";
import { PhLightning } from "@phosphor-icons/vue";
import type { SchedulerStatus } from "../../lib/bridge";
import type { SettingsForm } from "../../lib/config/settingsForm";
import { currentLocalMinutes } from "../../lib/app/time";
import { L } from "../../lib/i18n";
import { schedulerMessageText, statusText, workflowLabel, type SettingsTimestampFormatOptions } from "./types";

const props = defineProps<{
  formatTimestamp: (value: string, options?: SettingsTimestampFormatOptions) => string;
  runningLevel?: string | null;
  schedulerStatus: SchedulerStatus | null;
  settings: SettingsForm;
}>();

defineEmits<{
  (event: "run-scheduler-level", level: string): void;
}>();

const cooldownRemainingMinutes = computed(() => {
  const raw = props.schedulerStatus?.cooldown_until;
  if (!raw) return 0;
  const until = Date.parse(raw);
  if (!Number.isFinite(until)) return 0;
  return Math.max(0, Math.ceil((until - Date.now()) / 60000));
});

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

function isRunningLevel(level: string) {
  return props.runningLevel === level;
}
</script>

<template>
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
</template>
