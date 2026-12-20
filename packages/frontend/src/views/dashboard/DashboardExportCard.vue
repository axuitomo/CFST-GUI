<script setup vapor lang="ts">
import type { HistoryEntry } from "../../lib/app/types";
import { L } from "../../lib/i18n";
import type { TimestampFormatOptions } from "./types";

defineProps<{
  exportHistory: HistoryEntry[];
  formatTimestampLabel: (value: string, options?: TimestampFormatOptions) => string;
}>();

defineEmits<{
  (event: "open-history-target", targetPath: string): void;
}>();
</script>

<template>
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
            <button type="button" class="ui-button ui-button-ghost px-3 py-2 text-xs" :disabled="!entry.targetPath" @click="$emit('open-history-target', entry.targetPath)">{{ L("打开路径", "Open Path") }}</button>
            <button v-if="entry.debugLogPath" type="button" class="ui-button ui-button-ghost px-3 py-2 text-xs" @click="$emit('open-history-target', entry.debugLogTarget || entry.debugLogPath || '')">{{ L("打开日志", "Open Log") }}</button>
          </div>
        </div>
      </li>
      <li v-if="exportHistory.length === 0" class="ui-card border-dashed p-5 text-center text-sm text-slate-400">{{ L("当前还没有导出记录。", "No export records yet.") }}</li>
    </ul>
  </article>
</template>
