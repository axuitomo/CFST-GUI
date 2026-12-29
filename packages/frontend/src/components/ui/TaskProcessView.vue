<script setup vapor lang="ts">
import { computed } from "vue";
import UiButton from "./UiButton.vue";
import UiCard from "./UiCard.vue";
import { PhCheckCircle, PhClockCounterClockwise, PhListChecks, PhSpinnerGap, PhWarningCircle, PhXCircle } from "@phosphor-icons/vue";
import { L } from "../../lib/i18n";

type ProcessTone = "success" | "error" | "running" | "info" | "warning";

interface ProcessEntry {
  detail: string;
  id: number;
  stage: string;
  title: string;
  tone: ProcessTone;
  ts: string;
}

interface TimestampFormatOptions {
  fallback?: string;
  includeDate?: boolean;
  includeOffset?: boolean;
  includeSeconds?: boolean;
}

const {
  emptyText,
  entries,
  formatTimestamp,
  mobile = false,
  title,
} = defineProps<{
  emptyText?: string;
  entries: ProcessEntry[];
  formatTimestamp: (value: string, options?: TimestampFormatOptions) => string;
  mobile?: boolean;
  title?: string;
}>();

defineEmits<{
  (event: "clear"): void;
}>();

const resolvedTitle = computed(() => title ?? L("实时测试进程", "Live Probe Process"));
const resolvedEmptyText = computed(() => emptyText ?? L("等待任务启动...", "Waiting for task to start..."));
const shellClass = computed(() => (mobile ? "rounded-card" : "rounded-card"));

function toneCardClass(tone: ProcessTone) {
  if (tone === "success") {
    return "ui-tone-card-success";
  }
  if (tone === "error") {
    return "ui-tone-card-danger";
  }
  if (tone === "warning") {
    return "ui-tone-card-warning";
  }
  if (tone === "running") {
    return "ui-tone-card-info";
  }
  return "ui-tone-card-neutral";
}

function toneTextClass(tone: ProcessTone) {
  if (tone === "success") {
    return "ui-tone-text-success";
  }
  if (tone === "error") {
    return "ui-tone-text-danger";
  }
  if (tone === "warning") {
    return "ui-tone-text-warning";
  }
  if (tone === "running") {
    return "ui-tone-text-info";
  }
  return "ui-tone-text-neutral";
}

function stageLabel(stage: string) {
  const normalized = stage.trim().toLowerCase();
  if (!normalized) {
    return L("通用", "General");
  }

  const labels: Record<string, string> = {
    accepted: L("提交", "Submitted"),
    cooling: L("冷却", "Cooldown"),
    completed: L("完成", "Completed"),
    export: L("导出", "Export"),
    failed: L("失败", "Failed"),
    preprocessed: L("预处理", "Preprocess"),
    probe: L("探测", "Probe"),
    stage0_pool: L("IP池", "IP Pool"),
    stage1_tcp: L("TCP测延迟", "TCP Latency"),
    stage2_head: L("追踪探测", "Trace Probe"),
    stage2_trace: L("追踪探测", "Trace Probe"),
    stage3_get: L("文件测速", "Speed Test"),
    warning: L("提示", "Notice"),
  };

  return labels[normalized] || stage;
}

function formatTimestampLabel(ts: string) {
  return formatTimestamp(ts, {
    includeDate: !mobile,
    includeSeconds: true,
  });
}

function toneIcon(tone: ProcessTone) {
  if (tone === "success") {
    return PhCheckCircle;
  }
  if (tone === "error") {
    return PhXCircle;
  }
  if (tone === "warning") {
    return PhWarningCircle;
  }
  if (tone === "running") {
    return PhSpinnerGap;
  }
  return PhClockCounterClockwise;
}
</script>

<template>
  <UiCard :class="shellClass" padding="none" class="overflow-hidden shadow-panel">
    <div class="task-process-header flex items-center justify-between gap-3 px-4 py-3">
      <div class="min-w-0 flex items-center gap-2 text-sm font-semibold">
        <PhListChecks :size="mobile ? 16 : 18" />
        <span class="truncate">{{ resolvedTitle }}</span>
      </div>

      <UiButton variant="ghost" size="sm" class="task-process-clear" @click="$emit('clear')">{{ L("清空", "Clear") }}</UiButton>
    </div>

    <div class="task-process-scroll max-h-[26rem] overflow-y-auto p-3 lg:max-h-[22rem]">
      <div v-if="entries.length === 0" class="task-process-empty py-10 text-center text-sm italic">
        {{ resolvedEmptyText }}
      </div>

      <div v-else class="space-y-3 lg:space-y-2.5">
        <article v-for="entry in entries" :key="entry.id" :class="toneCardClass(entry.tone)" class="task-process-entry rounded-card border px-4 py-3 lg:rounded-card lg:px-3 lg:py-2.5">
          <div class="flex items-start justify-between gap-4">
            <div class="overflow-safe">
              <div class="flex flex-wrap items-center gap-2">
                <component :is="toneIcon(entry.tone)" :class="toneTextClass(entry.tone)" :size="18" />
                <p :class="toneTextClass(entry.tone)" class="min-w-0 font-semibold">{{ entry.title }}</p>
                <span class="task-process-stage rounded-full px-2 py-0.5 text-xs">
                  {{ stageLabel(entry.stage) }}
                </span>
              </div>
              <p class="task-process-detail mt-2 text-sm leading-6">{{ entry.detail }}</p>
            </div>
            <p class="task-process-ts shrink-0 break-all text-right text-xs">{{ formatTimestampLabel(entry.ts) }}</p>
          </div>
        </article>
      </div>
    </div>
  </UiCard>
</template>
