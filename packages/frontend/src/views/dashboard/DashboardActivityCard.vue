<script setup vapor lang="ts">
import { L } from "../../lib/i18n";
import type { ActivityEntry, TimestampFormatOptions } from "./types";

defineProps<{
  activityFeed: ActivityEntry[];
  formatTimestampLabel: (value: string, options?: TimestampFormatOptions) => string;
}>();
</script>

<template>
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
</template>
