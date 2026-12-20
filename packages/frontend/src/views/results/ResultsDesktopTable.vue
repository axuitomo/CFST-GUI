<script setup vapor lang="ts">
import { computed, nextTick, onBeforeUnmount, onMounted, ref, useTemplateRef, watch } from "vue";
import { PhCopy, PhGlobeHemisphereWest, PhRocketLaunch } from "@phosphor-icons/vue";
import { formatColoCountry, type ColoCountryFormat } from "../../lib/results/coloCountry";
import { visibleResultDisplayColumnCount, type ResultDisplayColumns } from "../../lib/results/columns";
import { formatResultCopyTarget, type ResultCopyFormatOptions } from "../../lib/results/copy";
import type { ResultDisplayRow } from "../../lib/results/history";
import { computeTableWindow } from "../../lib/results/tableViewport";
import { L } from "../../lib/i18n";
import { formatMetric, formatPort, formatSpeed, resultRowKey, resultStageStatusLabel, visibleMobileMetricKeys } from "./helpers";

const props = defineProps<{
  canRerunTask: boolean;
  copyFormat: ResultCopyFormatOptions;
  countryFormat: ColoCountryFormat;
  countryFormatHint: string;
  displayColumns: ResultDisplayColumns;
  loading: boolean;
  resultRows: ResultDisplayRow[];
  rowsSignature: string;
  startActionLabel: string;
}>();

defineEmits<{
  (event: "copy-address", address: string): void;
  (event: "cycle-country-format"): void;
  (event: "go-sources"): void;
  (event: "rerun-address", address: string): void;
}>();

const visibleDesktopColumnCount = computed(() => 2 + visibleResultDisplayColumnCount(props.displayColumns));
const visibleMobileMetricsCount = computed(() => visibleMobileMetricKeys(props.displayColumns).length);

// 桌面表格窗口化：历史范围一次可能上万行，全量进 DOM 会锁死 WebView；只渲染滚动窗口内的行，用上下占位行撑起滚动高度。
// 数据量不超过窗口行数时不启用内部纵向裁剪，让少量 IP 在外层空间足够时完整展开。
const DESKTOP_ROW_HEIGHT_FALLBACK = 57;
const DESKTOP_WINDOW_ROWS = 40;
const DESKTOP_OVERSCAN = 8;
const desktopScrollContainer = useTemplateRef<HTMLDivElement>("desktopScrollContainer");
const desktopScrollTop = ref(0);
const desktopHeaderHeight = ref(0);
const desktopRowHeight = ref(DESKTOP_ROW_HEIGHT_FALLBACK);
const isDesktopVirtualized = computed(() => props.resultRows.length > DESKTOP_WINDOW_ROWS);
const desktopWindow = computed(() =>
  computeTableWindow({
    headerHeight: desktopHeaderHeight.value,
    overscan: DESKTOP_OVERSCAN,
    rowHeight: desktopRowHeight.value,
    scrollTop: isDesktopVirtualized.value ? desktopScrollTop.value : 0,
    total: props.resultRows.length,
    windowRows: DESKTOP_WINDOW_ROWS,
  }),
);
const visibleDesktopRows = computed(() => (isDesktopVirtualized.value ? props.resultRows.slice(desktopWindow.value.start, desktopWindow.value.start + DESKTOP_WINDOW_ROWS) : props.resultRows));

function onDesktopScroll(event: Event) {
  desktopScrollTop.value = (event.currentTarget as HTMLDivElement).scrollTop || 0;
}

// 列内容都是 nowrap，行高一致，量一次真实行高即可；容器尺寸或数据量变化时重新测量。
function measureDesktopTable() {
  const container = desktopScrollContainer.value;
  if (!container) {
    return;
  }
  const headerHeight = container.querySelector<HTMLTableSectionElement>("thead")?.getBoundingClientRect().height ?? 0;
  if (headerHeight > 0) {
    desktopHeaderHeight.value = headerHeight;
  }
  const rowHeight = container.querySelector<HTMLTableRowElement>("tbody tr.desktop-data-row")?.getBoundingClientRect().height ?? 0;
  if (rowHeight > 0) {
    desktopRowHeight.value = rowHeight;
  }
}

let tableResizeObserver: ResizeObserver | null = null;
function syncTableResizeObserver() {
  if (typeof ResizeObserver === "undefined") {
    return;
  }
  tableResizeObserver?.disconnect();
  tableResizeObserver = new ResizeObserver(() => {
    measureDesktopTable();
  });
  if (desktopScrollContainer.value) {
    tableResizeObserver.observe(desktopScrollContainer.value);
    const table = desktopScrollContainer.value.querySelector("table");
    if (table) {
      tableResizeObserver.observe(table);
    }
  }
}

onMounted(() => {
  void nextTick().then(() => {
    measureDesktopTable();
    syncTableResizeObserver();
  });
});

onBeforeUnmount(() => {
  tableResizeObserver?.disconnect();
  tableResizeObserver = null;
});

watch(
  () => [props.resultRows.length, isDesktopVirtualized.value, visibleDesktopColumnCount.value, visibleMobileMetricsCount.value] as const,
  async () => {
    await nextTick();
    measureDesktopTable();
    syncTableResizeObserver();
  },
);

watch(
  () => props.rowsSignature,
  async () => {
    desktopScrollTop.value = 0;
    await nextTick();
    if (desktopScrollContainer.value) {
      desktopScrollContainer.value.scrollTop = 0;
    }
  },
);

watch(
  () => [props.resultRows.length, desktopRowHeight.value, desktopHeaderHeight.value] as const,
  async () => {
    await nextTick();
    const container = desktopScrollContainer.value;
    if (!container) {
      return;
    }
    if (!isDesktopVirtualized.value) {
      desktopScrollTop.value = 0;
      container.scrollTop = 0;
      return;
    }
    const desktopTotalHeight = desktopHeaderHeight.value + props.resultRows.length * desktopRowHeight.value;
    const maxScrollTop = Math.max(0, desktopTotalHeight - container.clientHeight);
    if (desktopScrollTop.value > maxScrollTop) {
      desktopScrollTop.value = maxScrollTop;
      container.scrollTop = maxScrollTop;
    }
  },
);
</script>

<template>
  <div ref="desktopScrollContainer" :class="['table-scroll desktop-data-table-scroll', isDesktopVirtualized ? 'max-h-[70vh] overflow-y-auto' : '']" @scroll="onDesktopScroll">
    <table class="desktop-data-table desktop-results-table text-sm">
      <thead class="sticky top-0 z-10 text-left text-slate-500">
        <tr>
          <th v-if="displayColumns.sourceDomain" class="whitespace-nowrap px-4 py-2.5 font-semibold">{{ L("域名来源", "Domain Source") }}</th>
          <th class="whitespace-nowrap px-4 py-2.5 font-semibold">{{ L("IP 地址", "IP Address") }}</th>
          <th v-if="displayColumns.sourcePort" class="whitespace-nowrap px-4 py-2.5 font-semibold">{{ L("输入源端口", "Source Port") }}</th>
          <th v-if="displayColumns.testPort" class="whitespace-nowrap px-4 py-2.5 font-semibold">{{ L("实际测速端口", "Test Port") }}</th>
          <th v-if="displayColumns.colo" class="whitespace-nowrap px-4 py-2.5 font-semibold">{{ L("地区", "Region") }}</th>
          <!-- 列头里嵌了显示格式切换按钮:aria-label 让列头的可访问名只保留「国家/地区」,
               否则按钮文案会被并进列头名称,读屏时整行表头都读成「国家/地区 切换国家/地区显示格式」。 -->
          <th v-if="displayColumns.country" class="whitespace-nowrap px-4 py-2.5 font-semibold" :aria-label="L('国家/地区', 'Country/Region')">
            <span class="inline-flex items-center gap-1">
              {{ L("国家/地区", "Country/Region") }}
              <button type="button" class="rounded text-slate-400 transition-colors hover:text-primary focus-visible:text-primary focus-visible:outline-none" :title="countryFormatHint" :aria-label="countryFormatHint" @click="$emit('cycle-country-format')">
                <PhGlobeHemisphereWest size="15" />
              </button>
            </span>
          </th>
          <th v-if="displayColumns.tcp" class="whitespace-nowrap px-4 py-2.5 font-semibold">TCP</th>
          <th v-if="displayColumns.trace" class="whitespace-nowrap px-4 py-2.5 font-semibold">{{ L("追踪", "Trace") }}</th>
          <th v-if="displayColumns.avgSpeed" class="whitespace-nowrap px-4 py-2.5 font-semibold">{{ L("平均速率", "Avg Speed") }}</th>
          <th v-if="displayColumns.maxSpeed" class="whitespace-nowrap px-4 py-2.5 font-semibold">{{ L("最高速率", "Max Speed") }}</th>
          <th class="whitespace-nowrap px-4 py-2.5 font-semibold">{{ L("操作", "Actions") }}</th>
        </tr>
      </thead>
      <tbody class="divide-y divide-slate-100">
        <tr v-if="desktopWindow.topSpacer > 0" aria-hidden="true">
          <td :colspan="visibleDesktopColumnCount" :style="{ borderWidth: 0, height: `${desktopWindow.topSpacer}px`, padding: 0 }"></td>
        </tr>
        <tr v-for="(row, index) in visibleDesktopRows" :key="resultRowKey(row, desktopWindow.start + index)" class="desktop-data-row">
          <td v-if="displayColumns.sourceDomain" class="max-w-[12rem] px-4 py-3 font-mono text-sm text-slate-600">
            <span class="block truncate" :title="row.source_domain || undefined">{{ row.source_domain || "-" }}</span>
          </td>
          <td class="max-w-[12rem] px-4 py-3 font-mono text-sm tabular-nums text-slate-700">
            <span class="block truncate">{{ row.address }}</span>
            <span v-if="(row.batch_count ?? 1) > 1" class="mt-0.5 block truncate font-sans text-[11px] text-slate-400">{{ L("所选周期测速 {count} 次", "{count} tests in period", { count: row.batch_count ?? 1 }) }}</span>
          </td>
          <td v-if="displayColumns.sourcePort" class="whitespace-nowrap px-4 py-3 font-mono text-sm tabular-nums text-slate-600">{{ formatPort(row.source_port) }}</td>
          <td v-if="displayColumns.testPort" class="whitespace-nowrap px-4 py-3 font-mono text-sm tabular-nums text-slate-600">{{ formatPort(row.test_port) }}</td>
          <td v-if="displayColumns.colo" class="whitespace-nowrap px-4 py-3 text-slate-600">
            <span class="inline-flex items-center gap-1.5">
              <span v-if="row.stage_status.includes('failed')" class="h-1.5 w-1.5 shrink-0 rounded-full bg-rose-500" :title="resultStageStatusLabel(row.stage_status)"></span>
              <span>{{ row.colo || (row.stage_status.includes("failed") ? resultStageStatusLabel(row.stage_status) : "-") }}</span>
            </span>
            <span v-if="row.note" class="ui-pill ui-pill-subtle ml-2">{{ row.note }}</span>
          </td>
          <td v-if="displayColumns.country" class="whitespace-nowrap px-4 py-3 text-slate-600">{{ formatColoCountry(row.colo, countryFormat) }}</td>
          <td v-if="displayColumns.tcp" class="whitespace-nowrap px-4 py-3 text-slate-600">{{ formatMetric(row.tcp_latency_ms) }}</td>
          <td v-if="displayColumns.trace" class="whitespace-nowrap px-4 py-3 text-slate-600">{{ formatMetric(row.trace_latency_ms) }}</td>
          <td v-if="displayColumns.avgSpeed" class="whitespace-nowrap px-4 py-3 text-slate-600">{{ formatSpeed(row.download_mbps) }}</td>
          <td v-if="displayColumns.maxSpeed" class="whitespace-nowrap px-4 py-3 text-slate-600">{{ formatSpeed(row.max_download_mbps) }}</td>
          <td class="px-4 py-3">
            <div class="flex items-center gap-1.5 whitespace-nowrap">
              <button type="button" class="ui-button ui-button-ghost px-2.5 py-1.5 text-xs" @click="$emit('copy-address', formatResultCopyTarget(row, copyFormat))">
                <PhCopy size="14" />
                {{ L("复制", "Copy") }}
              </button>
              <button type="button" class="ui-button ui-button-secondary px-2.5 py-1.5 text-xs" :disabled="loading || !canRerunTask" @click="$emit('rerun-address', row.address)">
                <PhRocketLaunch size="14" />
                {{ L("重测", "Rerun") }}
              </button>
            </div>
          </td>
        </tr>
        <tr v-if="desktopWindow.bottomSpacer > 0" aria-hidden="true">
          <td :colspan="visibleDesktopColumnCount" :style="{ borderWidth: 0, height: `${desktopWindow.bottomSpacer}px`, padding: 0 }"></td>
        </tr>
        <tr v-if="resultRows.length === 0">
          <td :colspan="visibleDesktopColumnCount" class="px-4 py-8 text-center text-sm text-slate-400">
            <p>{{ L("还没有测速结果。", "No probe results yet.") }}</p>
            <p class="mt-1">{{ L("先添加输入源，再回到任务看板点击“{action}”。", 'Add an input source first, then return to Dashboard and click "{action}".', { action: startActionLabel }) }}</p>
            <button type="button" class="ui-button ui-button-primary mt-3 px-4 py-2" @click="$emit('go-sources')">{{ L("去添加输入源", "Add Input Source") }}</button>
          </td>
        </tr>
      </tbody>
    </table>
  </div>
</template>
