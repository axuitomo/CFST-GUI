<script setup vapor lang="ts">
import type { DownloadSpeedRow } from "../../lib/results/downloadSpeedRows";
import { L } from "../../lib/i18n";
import { formatSpeed } from "./helpers";
import type { DownloadSpeedState } from "./types";

defineProps<{
  downloadSpeedConcurrency: number;
  downloadSpeedRows: DownloadSpeedRow[];
  downloadSpeedState: DownloadSpeedState;
  platform: "desktop" | "mobile";
  showDownloadSpeedTable: boolean;
}>();
</script>

<template>
  <details open class="ui-card dashboard-speed-card ui-collapse overflow-hidden">
    <summary class="cursor-pointer px-4 py-3 text-sm font-semibold text-slate-700">
      {{ L("实时测速详情", "Live Speed Details") }}
      <span v-if="showDownloadSpeedTable" class="ml-2 ui-pill ui-pill-subtle">{{ L("并发 {count}", "Concurrency {count}", { count: downloadSpeedConcurrency }) }}</span>
    </summary>
    <div v-if="showDownloadSpeedTable" class="p-4">
      <p v-if="downloadSpeedState.url" class="mb-3 break-all text-xs text-slate-500">{{ L("当前测速地址：", "Current URL: ") }}<span class="font-mono text-slate-700">{{ downloadSpeedState.url }}</span></p>
      <table v-if="platform === 'desktop'" class="w-full table-fixed text-left" :aria-label="L('实时测速详情', 'Live Speed Details')">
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
      <table v-else class="w-full table-fixed text-left" :aria-label="L('实时测速详情', 'Live Speed Details')">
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
      <div v-if="platform === 'desktop'" class="grid grid-cols-2 gap-3 xl:grid-cols-4">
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
      <div v-else class="grid grid-cols-2 gap-3">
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
</template>
