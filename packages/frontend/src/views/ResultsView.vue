<script setup vapor lang="ts">
import { computed, nextTick, onBeforeUnmount, onMounted, ref, useTemplateRef, watch } from "vue";
import { PhArrowsClockwise, PhCloud, PhCopy, PhFileCsv, PhGlobeHemisphereWest, PhRocketLaunch, PhTable } from "@phosphor-icons/vue";
import type { ProbeResultIPFilter, ProbeResultOrder, ProbeResultSortBy, TaskSnapshot } from "../lib/bridge";
import { formatColoCountry, readColoCountryFormat, saveColoCountryFormat, type ColoCountryFormat } from "../lib/results/coloCountry";
import ResultToolbar from "../components/ResultToolbar.vue";
import { readResultDisplayColumns, saveResultDisplayColumns, visibleResultDisplayColumnCount, type ResultDisplayColumns } from "../lib/results/columns";
import { formatResultCopyTarget, normalizeCopyFormatOptions, readResultCopySettings, type ResultCopyFormatOptions } from "../lib/results/copy";
import { type ResultCountryOption, type ResultDisplayRow, type ResultTimeRange } from "../lib/results/history";
import { computeTableWindow } from "../lib/results/tableViewport";
import { taskActionLabels, taskSessionLabel, taskStageLabel, taskStatusLabel } from "../lib/app/labels";
import { isComposingInputEvent } from "../lib/app/ime";
import { L } from "../lib/i18n";
import { registerAndroidBackHandler } from "../composables/useAndroidBackHandler";

interface SummaryStats {
  exported: number;
  failed: number;
  passed: number;
  processed: number;
  total: number;
}

interface TaskState {
  exportPath: string;
  stage: string;
  taskId: string;
}

interface TimestampFormatOptions {
  fallback?: string;
  includeDate?: boolean;
  includeOffset?: boolean;
  includeSeconds?: boolean;
}

type CloudflarePushRecordType = "ALL" | "A" | "AAAA";

interface CloudflarePushSettings {
  providerId: string;
  recordName: string;
  recordType: CloudflarePushRecordType;
  topN: number;
}

interface DnsPushTarget {
  id: string;
  label: string;
  recordTarget?: boolean;
}

const props = defineProps<{
  canRerunTask: boolean;
  cloudflarePushing: boolean;
  cloudflarePushSettings: CloudflarePushSettings;
  cloudflareRoutingActive: boolean;
  cloudflareRoutingRuleCount: number;
  csvExporting: boolean;
  dnsPushTargets: DnsPushTarget[];
  formatTimestamp: (value: string, options?: TimestampFormatOptions) => string;
  githubExporting: boolean;
  githubTopN: number;
  hasActiveTask: boolean;
  loading: boolean;
  mergeDuplicateIps: boolean;
  platform: "desktop" | "mobile";
  resultCountryFilter: string;
  resultCountryFilterOptions: ResultCountryOption[];
  resultIpFilter: ProbeResultIPFilter;
  resultIpFilterOptions: Array<{ label: string; value: ProbeResultIPFilter }>;
  resultOrder: ProbeResultOrder;
  resultRows: ResultDisplayRow[];
  resultTimeRange: ResultTimeRange;
  resultsTotalCount?: number;
  resultSortBy: ProbeResultSortBy;
  resultSortOptions: Array<{ label: string; value: ProbeResultSortBy }>;
  resultsLoading: boolean;
  summary: SummaryStats;
  task: TaskState;
  taskSnapshot: TaskSnapshot | null;
}>();

// 空状态里引用的按钮名必须和屏幕上那串字一致：桌面是"启动任务"，移动端是"启动"。
const startActionLabel = computed(() => (props.platform === "mobile" ? taskActionLabels.start.verb : taskActionLabels.start.button));

const emit = defineEmits<{
  (event: "copy-address", address: string): void;
  (event: "export-current-results-csv"): void;
  (event: "export-github"): void;
  (event: "go-sources"): void;
  (event: "push-cloudflare"): void;
  (event: "refresh-results"): void;
  (event: "load-more-results"): void;
  (event: "rerun-address", address: string): void;
  (event: "update-cloudflare-push-settings", settings: Partial<CloudflarePushSettings>): void;
  (event: "update-github-top-n", value: number): void;
  (event: "update-ip-filter", filter: ProbeResultIPFilter): void;
  (event: "update-order", order: ProbeResultOrder): void;
  (event: "update-sort", sortBy: ProbeResultSortBy): void;
  (event: "update-country-filter", value: string): void;
  (event: "update-merge-duplicates", value: boolean): void;
  (event: "update-time-range", range: ResultTimeRange): void;
}>();

const cloudflarePanelOpen = ref(false);
const resultActionDisabled = computed(() => props.loading || props.csvExporting || props.githubExporting || props.cloudflarePushing || props.hasActiveTask || props.resultRows.length === 0);
const selectedPushTarget = computed(() => props.dnsPushTargets.find((item) => item.id === props.cloudflarePushSettings.providerId) ?? props.dnsPushTargets[0]);
const cloudflarePushDisabled = computed(() => resultActionDisabled.value || (!props.cloudflareRoutingActive && !props.cloudflarePushSettings.recordName.trim() && !selectedPushTarget.value?.recordTarget));
const selectedPushTargetLabel = computed(() => selectedPushTarget.value?.label || L("DNS 平台", "DNS Provider"));
const cloudflarePushPreviewCount = computed(() => {
  const topN = Math.max(0, Number(props.cloudflarePushSettings.topN) || 0);
  return topN > 0 ? Math.min(topN, props.resultRows.length) : props.resultRows.length;
});
const countryFormatOptions = computed<Array<{ label: string; value: ColoCountryFormat }>>(() => [
  { label: L("国家名称", "Country Name"), value: "name" },
  { label: L("地区代码", "Region Code"), value: "code" },
]);
// 国家列的显示口径是纯展示偏好，跟着浏览器配置走，不进后端配置。
const countryFormat = ref<ColoCountryFormat>(readColoCountryFormat());
watch(countryFormat, (value) => saveColoCountryFormat(value));
const copyFormat = ref<ResultCopyFormatOptions>(normalizeCopyFormatOptions(readResultCopySettings()));
const displayColumns = ref<ResultDisplayColumns>(readResultDisplayColumns());
watch(displayColumns, (value) => saveResultDisplayColumns(value), { deep: true });
const visibleDesktopColumnCount = computed(() => 2 + visibleResultDisplayColumnCount(displayColumns.value));

type MobileMetricKey = "tcp" | "trace" | "avgSpeed" | "maxSpeed";
const visibleMobileMetrics = computed<MobileMetricKey[]>(() => {
  const keys: MobileMetricKey[] = [];
  if (displayColumns.value.tcp) {
    keys.push("tcp");
  }
  if (displayColumns.value.trace) {
    keys.push("trace");
  }
  if (displayColumns.value.avgSpeed) {
    keys.push("avgSpeed");
  }
  if (displayColumns.value.maxSpeed) {
    keys.push("maxSpeed");
  }
  return keys;
});

const mobileMetricGridClass = computed(() => {
  const count = visibleMobileMetrics.value.length;
  if (count <= 1) {
    return "mt-3 grid grid-cols-1 border-t border-slate-100";
  }
  if (count === 2) {
    return "mt-3 grid grid-cols-2 border-t border-slate-100 sm:grid-cols-2";
  }
  if (count === 3) {
    return "mt-3 grid grid-cols-2 border-t border-slate-100 sm:grid-cols-3";
  }
  return "mt-3 grid grid-cols-2 border-t border-slate-100 sm:grid-cols-4";
});

function mobileMetricCellClass(key: MobileMetricKey) {
  const metrics = visibleMobileMetrics.value;
  const idx = metrics.indexOf(key);
  const total = metrics.length;
  if (idx < 0 || total <= 1) {
    return "min-w-0 py-2.5";
  }
  const classes = ["min-w-0 py-2.5"];
  if (idx % 2 === 0 && idx + 1 < total) {
    classes.push("border-r border-slate-100 pr-3");
  } else if (idx % 2 === 1) {
    classes.push("pl-3");
  }
  if (total > 2 && idx < 2) {
    classes.push("border-b border-slate-100 sm:border-b-0");
  }
  if (idx < total - 1) {
    classes.push("sm:border-r sm:border-slate-100");
  } else {
    classes.push("sm:border-r-0");
  }
  if (idx === 0) {
    classes.push("sm:pl-0 sm:pr-3");
  } else if (idx === total - 1) {
    classes.push("sm:pl-3 sm:pr-0");
  } else {
    classes.push("sm:px-3");
  }
  return classes.join(" ");
}

const countryFormatLabel = computed(() => optionLabel(countryFormatOptions.value, countryFormat.value));
const countryFormatHint = computed(() => L("切换国家/地区显示格式（当前：{format}）", "Switch country/region display format (current: {format})", { format: countryFormatLabel.value }));
function cycleCountryFormat() {
  countryFormat.value = countryFormat.value === "name" ? "code" : "name";
}

function optionLabel<T extends string>(options: Array<{ label: string; value: T }>, value: T) {
  return options.find((option) => option.value === value)?.label || value;
}

function inputValue(event: Event) {
  return (event.currentTarget as HTMLInputElement).value;
}

function selectValue(event: Event) {
  return (event.currentTarget as HTMLSelectElement).value;
}

function numberInputValue(event: Event) {
  const value = Number.parseInt(inputValue(event) || "0", 10);
  return Number.isFinite(value) ? value : 0;
}

function updateCloudflarePushProvider(event: Event) {
  emit("update-cloudflare-push-settings", { providerId: inputValue(event) });
}

function updateCloudflareRecordName(event: Event) {
  if (isComposingInputEvent(event)) return;
  emit("update-cloudflare-push-settings", { recordName: inputValue(event) });
}

function updateCloudflareRecordType(event: Event) {
  emit("update-cloudflare-push-settings", { recordType: selectValue(event) as CloudflarePushRecordType });
}

function updateCloudflareTopN(event: Event) {
  emit("update-cloudflare-push-settings", { topN: numberInputValue(event) });
}

function resultStatusDotClass(stageStatus: string) {
  if (stageStatus.includes("failed")) {
    return "bg-rose-500";
  }

  if (stageStatus.includes("passed") || stageStatus === "completed") {
    return "bg-emerald-500";
  }

  return "bg-slate-400";
}

function hasMetricValue(value: number | null | undefined): value is number {
  return typeof value === "number" && Number.isFinite(value);
}

function formatMetricNumber(value: number | null | undefined) {
  return hasMetricValue(value) ? value.toFixed(2) : "-";
}

function mobileSpeedToneClass(row: ResultDisplayRow) {
  if (!hasMetricValue(row.download_mbps)) {
    return "text-slate-400";
  }

  if (row.stage_status.includes("failed")) {
    return "text-rose-500";
  }

  return "text-cf";
}

function mobileMetaText(row: ResultDisplayRow) {
  const parts: string[] = [];
  if (displayColumns.value.sourceDomain && row.source_domain?.trim()) {
    parts.push(row.source_domain.trim());
  }
  const coloPart = displayColumns.value.colo && row.colo ? row.colo : "";
  const countryPart = displayColumns.value.country && row.colo ? formatColoCountry(row.colo, countryFormat.value) : "";
  if (coloPart && countryPart && countryPart !== "-") {
    parts.push(`${coloPart} · ${countryPart}`);
  } else if (coloPart) {
    parts.push(coloPart);
  } else if (countryPart && countryPart !== "-") {
    parts.push(countryPart);
  }
  if (row.note?.trim()) {
    parts.push(row.note.trim());
  }
  if (displayColumns.value.sourcePort && typeof row.source_port === "number" && Number.isFinite(row.source_port) && row.source_port > 0) {
    parts.push(L("源 {port}", "Src {port}", { port: row.source_port }));
  }
  if (displayColumns.value.testPort && typeof row.test_port === "number" && Number.isFinite(row.test_port) && row.test_port > 0) {
    parts.push(String(row.test_port));
  }
  if (parts.length === 0) {
    return resultStageStatusLabel(row.stage_status);
  }
  return parts.join(" · ");
}

function resultStageStatusLabel(stageStatus: string) {
  const status = stageStatus.trim();
  if (!status) {
    return "-";
  }

  if (status === "pending") {
    return L("待处理", "Pending");
  }

  if (status === "completed") {
    return L("已完成", "Completed");
  }

  if (status.endsWith("_passed")) {
    return L("{stage}通过", "{stage} passed", { stage: taskStageLabel(status.replace(/_passed$/, "")) });
  }

  if (status.endsWith("_failed")) {
    return L("{stage}失败", "{stage} failed", { stage: taskStageLabel(status.replace(/_failed$/, "")) });
  }

  return taskStageLabel(status);
}

function formatMetric(value: number | null | undefined, suffix = "ms") {
  return typeof value === "number" && Number.isFinite(value) ? `${value.toFixed(2)}${suffix}` : "-";
}

function formatSpeed(value: number | null | undefined) {
  return typeof value === "number" && Number.isFinite(value) ? `${value.toFixed(2)} MB/s` : "-";
}

function formatPort(value: number | null | undefined) {
  return typeof value === "number" && Number.isFinite(value) && value > 0 ? String(value) : "-";
}

function formatTimestampLabel(value: string, options?: TimestampFormatOptions) {
  return props.formatTimestamp(value, options);
}

function taskContextNumber(snapshot: TaskSnapshot | null, key: string) {
  const value = snapshot?.task_context?.[key];
  const numeric = Number(value);
  return Number.isFinite(numeric) && numeric > 0 ? numeric : null;
}

function taskContextPorts(snapshot: TaskSnapshot | null) {
  const value = snapshot?.task_context?.source_port_values;
  if (!Array.isArray(value)) {
    return [];
  }
  return value.map((entry) => Number(entry)).filter((entry) => Number.isFinite(entry) && entry > 0);
}

function taskGroupedPorts(snapshot: TaskSnapshot | null) {
  const value = snapshot?.task_context?.grouped_ports;
  if (!Array.isArray(value)) {
    return [];
  }
  return value.map((entry) => Number(entry)).filter((entry) => Number.isFinite(entry) && entry > 0);
}

function taskCurrentPortLabel(snapshot: TaskSnapshot | null) {
  const policy = String(snapshot?.task_context?.port_policy || "").trim();
  const currentPort = taskContextNumber(snapshot, "current_test_port");
  if (currentPort) {
    return String(currentPort);
  }
  const groupedPorts = taskGroupedPorts(snapshot);
  if (groupedPorts.length > 1) {
    return L("按端口分组 {ports}", "Grouped by port {ports}", { ports: groupedPorts.join(" / ") });
  }
  if (groupedPorts.length === 1) {
    return String(groupedPorts[0]);
  }
  if (policy === "source_override_global" && taskContextPorts(snapshot).length > 0) {
    return L("源端口 {ports}", "Source port {ports}", { ports: taskContextPorts(snapshot).join(" / ") });
  }
  const globalPort = taskContextNumber(snapshot, "global_tcp_port");
  return globalPort ? String(globalPort) : "-";
}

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

const MOBILE_ROW_HEIGHT_FALLBACK = 204;
const MOBILE_CARD_GAP = 12;
const MOBILE_WINDOW_BASE_ROWS = 12;
const MOBILE_OVERSCAN = 6;
const MOBILE_WINDOW_ROWS = MOBILE_WINDOW_BASE_ROWS + MOBILE_OVERSCAN * 2;
const mobileScrollContainer = useTemplateRef<HTMLDivElement>("mobileScrollContainer");
const mobileScrollTop = ref(0);
const mobileRowHeight = ref(MOBILE_ROW_HEIGHT_FALLBACK);
const isMobileVirtualized = computed(() => props.platform === "mobile" && props.resultRows.length > MOBILE_WINDOW_ROWS);

const visibleMobileRows = computed(() => {
  if (!isMobileVirtualized.value) {
    return props.resultRows.map((row, index) => ({ row, index }));
  }
  const stepHeight = Math.max(1, mobileRowHeight.value);
  const start = Math.max(0, Math.floor(mobileScrollTop.value / stepHeight) - MOBILE_OVERSCAN);
  return props.resultRows.slice(start, start + MOBILE_WINDOW_ROWS).map((row, index) => ({ row, index: start + index }));
});

const mobileWindowOffset = computed(() => {
  if (!isMobileVirtualized.value) {
    return 0;
  }
  const stepHeight = Math.max(1, mobileRowHeight.value);
  return Math.max(0, Math.floor(mobileScrollTop.value / stepHeight) - MOBILE_OVERSCAN) * stepHeight;
});

const mobileTotalHeight = computed(() => props.resultRows.length * Math.max(1, mobileRowHeight.value));
const showRecoveringState = computed(() => props.platform === "mobile" && props.resultRows.length === 0 && props.resultsLoading && ["completed", "cooling", "no_results"].includes(props.taskSnapshot?.status || props.task.stage));

function onMobileScroll(event: Event) {
  mobileScrollTop.value = (event.currentTarget as HTMLDivElement).scrollTop || 0;
}

function measureMobileList() {
  const container = mobileScrollContainer.value;
  if (!container) {
    return;
  }
  const cardHeight = container.querySelector<HTMLElement>("article.ui-card")?.getBoundingClientRect().height ?? 0;
  if (cardHeight > 0) {
    mobileRowHeight.value = Math.round(cardHeight + MOBILE_CARD_GAP);
  }
}

let tableResizeObserver: ResizeObserver | null = null;
function syncTableResizeObserver() {
  if (typeof ResizeObserver === "undefined") {
    return;
  }
  tableResizeObserver?.disconnect();
  tableResizeObserver = new ResizeObserver(() => {
    if (props.platform === "desktop") {
      measureDesktopTable();
    } else {
      measureMobileList();
    }
  });
  if (desktopScrollContainer.value) {
    tableResizeObserver.observe(desktopScrollContainer.value);
    const table = desktopScrollContainer.value.querySelector("table");
    if (table) {
      tableResizeObserver.observe(table);
    }
  }
  if (mobileScrollContainer.value) {
    tableResizeObserver.observe(mobileScrollContainer.value);
  }
}

let unregisterAndroidBack: (() => void) | null = null;

onMounted(() => {
  unregisterAndroidBack = registerAndroidBackHandler("results", () => {
    if (cloudflarePanelOpen.value) {
      cloudflarePanelOpen.value = false;
      return true;
    }
    return false;
  });
  void nextTick().then(() => {
    measureDesktopTable();
    measureMobileList();
    syncTableResizeObserver();
  });
});

onBeforeUnmount(() => {
  unregisterAndroidBack?.();
  unregisterAndroidBack = null;
  tableResizeObserver?.disconnect();
  tableResizeObserver = null;
});

watch(
  () => [props.platform, props.resultRows.length, isDesktopVirtualized.value, isMobileVirtualized.value, visibleDesktopColumnCount.value, visibleMobileMetrics.value.length] as const,
  async () => {
    await nextTick();
    if (props.platform === "desktop") {
      measureDesktopTable();
    } else {
      measureMobileList();
    }
    syncTableResizeObserver();
  },
);

// 结果行的 key 必须是复合键：同一 IP 会按输入源端口/实际测速端口出现在不同分组里，
// 只用 address 会在桌面表格里撞 key（Vue 复用错行、切换排序后行内容错位）。
function resultRowKey(row: ResultDisplayRow, index: number) {
  return [row.address, row.source_port ?? "", row.test_port ?? "", row.stage_status || "", index].join("|");
}

function rowsSignature() {
  const first = props.resultRows[0];
  const last = props.resultRows[props.resultRows.length - 1];
  return [props.task.taskId, props.resultIpFilter, props.resultSortBy, props.resultOrder, props.resultTimeRange, props.mergeDuplicateIps, props.resultCountryFilter, props.resultRows.length, first ? resultRowKey(first, 0) : "", last ? resultRowKey(last, props.resultRows.length - 1) : ""].join("::");
}

watch(rowsSignature, async () => {
  if (props.platform === "desktop") {
    desktopScrollTop.value = 0;
    await nextTick();
    if (desktopScrollContainer.value) {
      desktopScrollContainer.value.scrollTop = 0;
    }
    return;
  }
  mobileScrollTop.value = 0;
  await nextTick();
  if (mobileScrollContainer.value) {
    mobileScrollContainer.value.scrollTop = 0;
  }
});

watch(
  () => [props.platform, props.resultRows.length, desktopRowHeight.value, desktopHeaderHeight.value] as const,
  async () => {
    if (props.platform !== "desktop") {
      return;
    }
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

watch(
  () => [props.platform, props.resultRows.length, mobileTotalHeight.value] as const,
  async () => {
    if (props.platform !== "mobile") {
      return;
    }
    await nextTick();
    const container = mobileScrollContainer.value;
    if (!container) {
      return;
    }
    if (!isMobileVirtualized.value) {
      mobileScrollTop.value = 0;
      container.scrollTop = 0;
      return;
    }
    const maxScrollTop = Math.max(0, mobileTotalHeight.value - container.clientHeight);
    if (mobileScrollTop.value > maxScrollTop) {
      mobileScrollTop.value = maxScrollTop;
      container.scrollTop = maxScrollTop;
    }
  },
);
</script>

<template>
  <section v-if="platform === 'desktop'" class="space-y-5">
    <div class="grid grid-cols-3 gap-4">
      <article class="ui-card p-4">
        <p class="text-sm font-medium text-slate-500">{{ L("当前结果", "Current Results") }}</p>
        <strong class="mt-2 block text-xl font-bold text-slate-800">{{ resultRows.length }}</strong>
      </article>
      <article class="ui-card p-4">
        <p class="text-sm font-medium text-slate-500">{{ L("有效结果", "Passed") }}</p>
        <strong class="mt-2 block text-xl font-bold text-emerald-600">{{ summary.passed || summary.exported }}</strong>
      </article>
      <article class="ui-card p-4">
        <p class="text-sm font-medium text-slate-500">{{ L("失败结果", "Failed") }}</p>
        <strong class="mt-2 block text-xl font-bold text-rose-500">{{ summary.failed }}</strong>
      </article>
    </div>

    <article class="ui-card overflow-hidden">
      <div class="border-b border-slate-200 bg-slate-50/70 px-5 py-3">
        <h3 class="flex items-center text-base font-semibold text-slate-800">
          <PhTable class="mr-2 text-primary" size="20" />
          {{ L("当前测速结果", "Current Probe Results") }}
        </h3>
        <p class="mt-1 text-sm text-slate-500">
          {{ resultTimeRange === "current" ? L("新任务或单条重测会清空这里，仅展示当前任务结果。", "Cleared by a new task or single-IP rerun; shows only the current task results.") : L("当前展示本地保存的历史测速记录，最长保留 30 天。", "Showing locally saved historical probe records (retained up to 30 days).") }}
        </p>
      </div>

      <div class="border-b border-slate-200 px-5 py-2.5">
        <ResultToolbar
          :copy-format="copyFormat"
          :csv-exporting="csvExporting"
          :display-columns="displayColumns"
          :export-disabled="resultActionDisabled"
          :merge-duplicate-ips="mergeDuplicateIps"
          :result-country-filter="resultCountryFilter"
          :result-country-filter-options="resultCountryFilterOptions"
          :result-ip-filter="resultIpFilter"
          :result-ip-filter-options="resultIpFilterOptions"
          :result-order="resultOrder"
          :result-rows="resultRows"
          :result-sort-by="resultSortBy"
          :result-sort-options="resultSortOptions"
          :result-time-range="resultTimeRange"
          :results-loading="resultsLoading"
          @export-csv="$emit('export-current-results-csv')"
          @refresh="$emit('refresh-results')"
          @update-copy-format="copyFormat = $event"
          @update-country-filter="$emit('update-country-filter', $event)"
          @update-display-columns="displayColumns = $event"
          @update-ip-filter="$emit('update-ip-filter', $event)"
          @update-merge-duplicates="$emit('update-merge-duplicates', $event)"
          @update-order="$emit('update-order', $event)"
          @update-sort="$emit('update-sort', $event)"
          @update-time-range="$emit('update-time-range', $event)"
        />
      </div>

      <div v-if="cloudflarePanelOpen" class="cf-push-panel grid gap-4 border-b px-5 py-4 md:grid-cols-[minmax(0,1fr)_9rem_8rem_auto] md:items-end">
        <div v-if="cloudflareRoutingActive" class="cf-push-routing md:col-span-3 rounded-lg border px-4 py-3 text-sm">
          <span class="cf-push-title block font-semibold">{{ L("目标记录与分流推送", "Target Record & Routing Push") }}</span>
          <span class="cf-push-copy mt-1 block text-xs">{{
            L("会先推送设置页主记录，再按 {count} 条启用分流规则继续推送；阶段测试结果、平台 Top N 和规则 Top N 控制最终数量。", "Pushes the primary record from Settings first, then continues with {count} enabled routing rules; stage results, provider Top N, and rule Top N determine the final count.", {
              count: cloudflareRoutingRuleCount,
            })
          }}</span>
        </div>
        <label v-if="dnsPushTargets.length > 1" class="md:col-span-4">
          <span class="ui-label">{{ L("推送平台", "Push Provider") }}</span>
          <select :value="cloudflarePushSettings.providerId" class="ui-field" @change="updateCloudflarePushProvider">
            <option v-for="target in dnsPushTargets" :key="target.id" :value="target.id">{{ target.label }}</option>
          </select>
        </label>
        <template v-if="!cloudflareRoutingActive">
          <label>
            <span class="ui-label">{{ L("记录名称", "Record Name") }}</span>
            <input :value="cloudflarePushSettings.recordName" type="text" class="ui-field font-mono" placeholder="edge.example.com" @input="updateCloudflareRecordName" />
          </label>
          <label>
            <span class="ui-label">{{ L("记录类型", "Record Type") }}</span>
            <select :value="cloudflarePushSettings.recordType" class="ui-field" @change="updateCloudflareRecordType">
              <option value="ALL">ALL / A + AAAA</option>
              <option value="A">A / IPv4</option>
              <option value="AAAA">AAAA / IPv6</option>
            </select>
          </label>
        </template>
        <label>
          <span class="ui-label">{{ L("推送上限", "Push Limit") }}</span>
          <input :value="cloudflarePushSettings.topN" min="0" type="number" class="ui-field" @input="updateCloudflareTopN" />
        </label>
        <button type="button" class="ui-button ui-button-primary whitespace-nowrap" :disabled="cloudflarePushDisabled" @click="$emit('push-cloudflare')">
          <PhCloud size="16" weight="fill" />
          {{ cloudflarePushing ? L("推送中", "Pushing") : cloudflareRoutingActive ? L("推送目标", "Push Targets") : L("推送 {target}", "Push {target}", { target: selectedPushTargetLabel }) }}
        </button>
        <p class="cf-push-copy md:col-span-4 text-xs">
          <template v-if="cloudflareRoutingActive">{{ L("凭据、TTL 和目标记录名沿用设置页；主目标推送后，当前可见列表会继续交给分流规则筛选。", "Credentials, TTL, and target record name follow Settings; after pushing the primary target, the visible list is filtered by routing rules.") }}</template>
          <template v-else>{{
            L("凭据和 TTL 沿用设置页；本面板只覆盖本次推送目标和数量。0 表示当前可见列表不限数量；本次预计推送 {count} 条。", "Credentials and TTL follow Settings; this panel overrides only this push's target and count. 0 means unlimited for the visible list; estimated {count} records.", {
              count: cloudflarePushPreviewCount,
            })
          }}</template>
        </p>
      </div>

      <div class="border-b border-slate-200 px-5 py-2.5 text-xs text-slate-500">
        <div class="flex flex-wrap items-center gap-x-4 gap-y-1">
          <span class="overflow-safe">{{ L("状态：{status}", "Status: {status}", { status: taskStatusLabel(taskSnapshot?.status) }) }}</span>
          <span class="overflow-safe">{{ L("阶段：{stage}", "Stage: {stage}", { stage: taskStageLabel(taskSnapshot?.current_stage || task.stage) }) }}</span>
          <span class="overflow-safe">{{ L("更新：{ts}", "Updated: {ts}", { ts: taskSnapshot?.updated_at ? formatTimestampLabel(taskSnapshot.updated_at) : "-" }) }}</span>
        </div>
        <details class="mt-1.5">
          <summary class="cursor-pointer font-medium text-slate-600">{{ L("任务详情", "Task Details") }}</summary>
          <div class="mt-1.5 flex flex-wrap gap-x-4 gap-y-1">
            <span class="overflow-safe">{{ L("任务：{id}", "Task: {id}", { id: task.taskId || L("等待中", "Pending") }) }}</span>
            <span class="overflow-safe">{{ L("会话：{session}", "Session: {session}", { session: taskSessionLabel(taskSnapshot?.session_state || "persisted_only") }) }}</span>
            <span class="overflow-safe">{{ L("全局端口：{port}", "Global port: {port}", { port: taskContextNumber(taskSnapshot, "global_tcp_port") || "-" }) }}</span>
            <span class="overflow-safe">{{ L("输入源端口：{ports}", "Source ports: {ports}", { ports: taskContextPorts(taskSnapshot).join(" / ") || L("未指定", "Not specified") }) }}</span>
            <span class="overflow-safe">{{ L("实际测速端口：{port}", "Active test port: {port}", { port: taskCurrentPortLabel(taskSnapshot) }) }}</span>
            <span class="overflow-safe">{{ L("原始状态：{raw}", "Raw status: {raw}", { raw: taskSnapshot?.status || "-" }) }}</span>
          </div>
        </details>
      </div>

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
                  <button type="button" class="rounded text-slate-400 transition-colors hover:text-primary focus-visible:text-primary focus-visible:outline-none" :title="countryFormatHint" :aria-label="countryFormatHint" @click="cycleCountryFormat">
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
                <button type="button" class="ui-button ui-button-primary mt-3 px-4 py-2" @click="emit('go-sources')">{{ L("去添加输入源", "Add Input Source") }}</button>
              </td>
            </tr>
          </tbody>
        </table>
      </div>

      <div v-if="(resultsTotalCount || 0) > resultRows.length" class="border-t border-slate-200 px-5 py-2.5">
        <button type="button" class="ui-button ui-button-ghost w-full px-3 py-2 text-sm" :disabled="resultsLoading" @click="$emit('load-more-results')">
          <PhArrowsClockwise :size="14" />
          {{ resultsLoading ? L("加载中", "Loading") : L("继续加载 ({loaded}/{total})", "Load More ({loaded}/{total})", { loaded: resultRows.length, total: resultsTotalCount || 0 }) }}
        </button>
      </div>
    </article>
  </section>

  <section v-else class="space-y-4">
    <article class="ui-card p-4">
      <div class="flex min-w-0 items-center">
        <PhFileCsv class="mr-2 text-primary" size="18" />
        <h3 class="text-sm font-semibold text-slate-800">{{ L("当前测速结果", "Current Probe Results") }}</h3>
        <button type="button" class="ml-1 rounded text-slate-400 transition-colors hover:text-primary" :title="countryFormatHint" :aria-label="countryFormatHint" @click="cycleCountryFormat">
          <PhGlobeHemisphereWest size="16" />
        </button>
      </div>

      <div v-if="cloudflarePanelOpen" class="cf-push-panel mt-4 grid gap-3 rounded-xl border p-3">
        <div v-if="cloudflareRoutingActive" class="cf-push-routing rounded-lg border px-3 py-2 text-sm">
          <span class="cf-push-title block font-semibold">{{ L("目标记录与分流推送", "Target Record & Routing Push") }}</span>
          <span class="cf-push-copy mt-1 block text-xs">{{ L("先推送设置页主记录，再按 {count} 条启用分流规则继续推送。", "Pushes the primary record from Settings first, then continues with {count} enabled routing rules.", { count: cloudflareRoutingRuleCount }) }}</span>
        </div>
        <label v-if="dnsPushTargets.length > 1">
          <span class="ui-label">{{ L("推送平台", "Push Provider") }}</span>
          <select :value="cloudflarePushSettings.providerId" class="ui-field" @change="updateCloudflarePushProvider">
            <option v-for="target in dnsPushTargets" :key="target.id" :value="target.id">{{ target.label }}</option>
          </select>
        </label>
        <template v-if="!cloudflareRoutingActive">
          <label>
            <span class="ui-label">{{ L("记录名称", "Record Name") }}</span>
            <input :value="cloudflarePushSettings.recordName" type="text" class="ui-field font-mono" placeholder="edge.example.com" @input="updateCloudflareRecordName" />
          </label>
          <div class="grid grid-cols-2 gap-3">
            <label>
              <span class="ui-label">{{ L("记录类型", "Record Type") }}</span>
              <select :value="cloudflarePushSettings.recordType" class="ui-field" @change="updateCloudflareRecordType">
                <option value="ALL">ALL</option>
                <option value="A">A</option>
                <option value="AAAA">AAAA</option>
              </select>
            </label>
          </div>
        </template>
        <label>
          <span class="ui-label">{{ L("推送上限", "Push Limit") }}</span>
          <input :value="cloudflarePushSettings.topN" min="0" type="number" class="ui-field" @input="updateCloudflareTopN" />
        </label>
        <button type="button" class="ui-button ui-button-primary w-full px-3 py-2 text-xs" :disabled="cloudflarePushDisabled" @click="$emit('push-cloudflare')">
          <PhCloud size="14" weight="fill" />
          {{ cloudflarePushing ? L("推送中", "Pushing") : cloudflareRoutingActive ? L("推送目标", "Push Targets") : L("推送 {target}", "Push {target}", { target: selectedPushTargetLabel }) }}
        </button>
        <p class="cf-push-copy text-xs">
          <template v-if="cloudflareRoutingActive">{{ L("凭据、TTL 和目标记录名沿用设置页；主目标推送后继续筛选分流规则。", "Credentials, TTL, and target record name follow Settings; routing rules are filtered after pushing the primary target.") }}</template>
          <template v-else>{{ L("凭据和 TTL 沿用设置页；仅覆盖本次目标和数量。0 表示不限数量；预计推送 {count} 条。", "Credentials and TTL follow Settings; overrides only this push's target and count. 0 means unlimited; estimated {count} records.", { count: cloudflarePushPreviewCount }) }}</template>
        </p>
      </div>

      <div class="mt-4 grid grid-cols-3 gap-3 text-center">
        <div class="min-w-0 rounded-xl border border-slate-200 bg-slate-50 p-3">
          <p class="text-xs text-slate-500">{{ L("结果", "Results") }}</p>
          <strong class="mt-1 block text-xl text-slate-800">{{ resultRows.length }}</strong>
        </div>
        <div class="min-w-0 rounded-xl border border-slate-200 bg-slate-50 p-3">
          <p class="text-xs text-slate-500">{{ L("通过", "Passed") }}</p>
          <strong class="mt-1 block text-xl text-emerald-600">{{ summary.passed }}</strong>
        </div>
        <div class="min-w-0 rounded-xl border border-slate-200 bg-slate-50 p-3">
          <p class="text-xs text-slate-500">{{ L("失败", "Failed") }}</p>
          <strong class="mt-1 block text-xl text-rose-500">{{ summary.failed }}</strong>
        </div>
      </div>
    </article>

    <article class="ui-card p-2">
      <ResultToolbar
        :copy-format="copyFormat"
        :csv-exporting="csvExporting"
        :display-columns="displayColumns"
        :export-disabled="resultActionDisabled"
        :merge-duplicate-ips="mergeDuplicateIps"
        :result-country-filter="resultCountryFilter"
        :result-country-filter-options="resultCountryFilterOptions"
        :result-ip-filter="resultIpFilter"
        :result-ip-filter-options="resultIpFilterOptions"
        :result-order="resultOrder"
        :result-rows="resultRows"
        :result-sort-by="resultSortBy"
        :result-sort-options="resultSortOptions"
        :result-time-range="resultTimeRange"
        :results-loading="resultsLoading"
        @export-csv="$emit('export-current-results-csv')"
        @refresh="$emit('refresh-results')"
        @update-copy-format="copyFormat = $event"
        @update-country-filter="$emit('update-country-filter', $event)"
        @update-display-columns="displayColumns = $event"
        @update-ip-filter="$emit('update-ip-filter', $event)"
        @update-merge-duplicates="$emit('update-merge-duplicates', $event)"
        @update-order="$emit('update-order', $event)"
        @update-sort="$emit('update-sort', $event)"
        @update-time-range="$emit('update-time-range', $event)"
      />
    </article>

    <div v-if="resultRows.length === 0" class="ui-card p-8 text-center text-sm text-slate-400">
      <template v-if="showRecoveringState">{{ L("正在恢复测速结果，请稍候…", "Restoring probe results, please wait…") }}</template>
      <template v-else>
        <p>{{ L("还没有测速结果。", "No probe results yet.") }}</p>
        <p class="mt-1">{{ L("先添加输入源，再回到任务看板点击“{action}”。", 'Add an input source first, then return to Dashboard and tap "{action}".', { action: startActionLabel }) }}</p>
        <button type="button" class="ui-button ui-button-primary mt-3" @click="emit('go-sources')">{{ L("去添加输入源", "Add Input Source") }}</button>
      </template>
    </div>

    <div v-else class="space-y-3">
      <div ref="mobileScrollContainer" :class="isMobileVirtualized ? 'max-h-[68dvh] overflow-y-auto overscroll-y-contain' : ''" @scroll="onMobileScroll">
        <div :style="isMobileVirtualized ? { height: `${mobileTotalHeight}px`, position: 'relative' } : undefined">
          <div :style="isMobileVirtualized ? { transform: `translateY(${mobileWindowOffset}px)` } : undefined" class="space-y-3">
            <article v-for="item in visibleMobileRows" :key="resultRowKey(item.row, item.index)" class="ui-card px-4 pt-3.5 pb-2.5">
              <div class="flex items-start justify-between gap-3">
                <div class="min-w-0 flex-1">
                  <p class="truncate font-mono text-base font-semibold tracking-tight tabular-nums text-slate-800">{{ item.row.address }}</p>
                  <div class="relative mt-1 flex min-w-0 items-center gap-1.5 text-xs text-slate-500">
                    <span :class="resultStatusDotClass(item.row.stage_status)" class="h-1.5 w-1.5 shrink-0 rounded-full" :title="resultStageStatusLabel(item.row.stage_status)" aria-hidden="true"></span>
                    <span class="sr-only">{{ resultStageStatusLabel(item.row.stage_status) }}</span>
                    <span class="truncate font-mono">{{ mobileMetaText(item.row) }}</span>
                  </div>
                </div>
                <div class="flex shrink-0 items-center gap-1.5">
                  <button
                    type="button"
                    class="inline-flex h-8 w-8 items-center justify-center rounded-lg border border-slate-200 text-slate-500 transition-colors hover:bg-slate-100 hover:text-slate-800 focus-visible:outline-none focus-visible:ring-2 focus-visible:ring-primary/30"
                    :title="L('复制', 'Copy')"
                    :aria-label="L('复制', 'Copy')"
                    @click="$emit('copy-address', formatResultCopyTarget(item.row, copyFormat))"
                  >
                    <PhCopy size="15" />
                  </button>
                  <button
                    type="button"
                    class="inline-flex h-8 w-8 items-center justify-center rounded-lg border border-slate-200 text-slate-500 transition-colors hover:bg-slate-100 hover:text-slate-800 focus-visible:outline-none focus-visible:ring-2 focus-visible:ring-primary/30 disabled:cursor-not-allowed disabled:opacity-45"
                    :disabled="loading || !canRerunTask"
                    :title="L('单条重测', 'Rerun Single IP')"
                    :aria-label="L('单条重测', 'Rerun Single IP')"
                    @click="$emit('rerun-address', item.row.address)"
                  >
                    <PhRocketLaunch size="15" />
                  </button>
                </div>
              </div>

              <div v-if="visibleMobileMetrics.length > 0" :class="mobileMetricGridClass">
                <div v-if="displayColumns.tcp" :class="mobileMetricCellClass('tcp')">
                  <p class="text-[11px] font-medium text-slate-400">TCP</p>
                  <p class="mt-1 flex items-baseline font-mono tabular-nums">
                    <strong class="text-lg leading-none font-bold tracking-tight text-slate-800">{{ formatMetricNumber(item.row.tcp_latency_ms) }}</strong>
                    <span v-if="hasMetricValue(item.row.tcp_latency_ms)" class="ml-1 text-[11px] font-medium text-slate-400">ms</span>
                  </p>
                </div>
                <div v-if="displayColumns.trace" :class="mobileMetricCellClass('trace')">
                  <p class="text-[11px] font-medium text-slate-400">{{ L("追踪", "Trace") }}</p>
                  <p class="mt-1 flex items-baseline font-mono tabular-nums">
                    <strong class="text-lg leading-none font-bold tracking-tight text-slate-800">{{ formatMetricNumber(item.row.trace_latency_ms) }}</strong>
                    <span v-if="hasMetricValue(item.row.trace_latency_ms)" class="ml-1 text-[11px] font-medium text-slate-400">ms</span>
                  </p>
                </div>
                <div v-if="displayColumns.avgSpeed" :class="mobileMetricCellClass('avgSpeed')">
                  <p class="text-[11px] font-medium text-slate-400">{{ L("平均速率", "Avg Speed") }}</p>
                  <p class="mt-1 flex items-baseline font-mono tabular-nums">
                    <strong :class="mobileSpeedToneClass(item.row)" class="text-lg leading-none font-bold tracking-tight">{{ formatMetricNumber(item.row.download_mbps) }}</strong>
                    <span v-if="hasMetricValue(item.row.download_mbps)" class="ml-1 text-[11px] font-medium text-slate-400">MB/s</span>
                  </p>
                </div>
                <div v-if="displayColumns.maxSpeed" :class="mobileMetricCellClass('maxSpeed')">
                  <p class="text-[11px] font-medium text-slate-400">{{ L("最高速率", "Max Speed") }}</p>
                  <p class="mt-1 flex items-baseline font-mono tabular-nums">
                    <strong class="text-lg leading-none font-bold tracking-tight text-slate-800">{{ formatMetricNumber(item.row.max_download_mbps) }}</strong>
                    <span v-if="hasMetricValue(item.row.max_download_mbps)" class="ml-1 text-[11px] font-medium text-slate-400">MB/s</span>
                  </p>
                </div>
              </div>
            </article>
          </div>
        </div>
      </div>

      <button v-if="(resultsTotalCount || 0) > resultRows.length" type="button" class="ui-button ui-button-ghost w-full px-3 py-2 text-sm" :disabled="resultsLoading" @click="$emit('load-more-results')">
        <PhArrowsClockwise size="14" />
        {{ resultsLoading ? L("加载中", "Loading") : L("继续加载 ({loaded}/{total})", "Load More ({loaded}/{total})", { loaded: resultRows.length, total: resultsTotalCount || 0 }) }}
      </button>
    </div>
  </section>
</template>
