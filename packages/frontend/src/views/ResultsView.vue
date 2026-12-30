<script setup vapor lang="ts">
import { computed, nextTick, onBeforeUnmount, onMounted, ref, useTemplateRef, watch } from "vue";
import IconPhArrowDownBold from "~icons/ph/arrow-down-bold";
import IconPhArrowUpBold from "~icons/ph/arrow-up-bold";
import IconPhArrowsClockwise from "~icons/ph/arrows-clockwise";
import IconPhCheckSquareFill from "~icons/ph/check-square-fill";
import IconPhCloudFill from "~icons/ph/cloud-fill";
import IconPhCopy from "~icons/ph/copy";
import IconPhFileCsv from "~icons/ph/file-csv";
import IconPhGlobeHemisphereWest from "~icons/ph/globe-hemisphere-west";
import IconPhRocketLaunch from "~icons/ph/rocket-launch";
import IconPhSquare from "~icons/ph/square";
import IconPhTable from "~icons/ph/table";
import IconPhX from "~icons/ph/x";
import type { ProbeResultIPFilter, ProbeResultOrder, ProbeResultSortBy, TaskSnapshot } from "../lib/bridge";
import { coloCountryCode, formatColoCountry, readColoCountryFormat, saveColoCountryFormat, type ColoCountryFormat } from "../lib/results/coloCountry";
import ResultToolbar from "../components/ResultToolbar.vue";
import { readResultDisplayColumns, saveResultDisplayColumns, visibleResultDisplayColumnCount, type ResultDisplayColumns } from "../lib/results/columns";
import { formatResultCopyTarget, normalizeCopyFormatOptions, readResultCopySettings, type ResultCopyFormatOptions } from "../lib/results/copy";
import { type ResultCountryOption, type ResultDisplayRow, type ResultTimeRange } from "../lib/results/history";
import { computeTableWindow } from "../lib/results/tableViewport";
import { taskActionLabels, taskSessionLabel, taskStageLabel, taskStatusLabel } from "../lib/app/labels";
import { L } from "../lib/i18n";
import UiBadge from "../components/ui/UiBadge.vue";
import UiButton from "../components/ui/UiButton.vue";
import UiCard from "../components/ui/UiCard.vue";
import UiChip from "../components/ui/UiChip.vue";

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
  csvExporting: boolean;
  dnsPushTargets: DnsPushTarget[];
  formatTimestamp: (value: string, options?: TimestampFormatOptions) => string;
  githubExporting: boolean;
  hasActiveTask: boolean;
  loading: boolean;
  loadedResultsCount?: number;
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
  (event: "go-sources"): void;
  (event: "push-cloudflare"): void;
  (event: "refresh-results"): void;
  (event: "load-more-results"): void;
  (event: "rerun-address", address: string): void;
  (event: "update-ip-filter", filter: ProbeResultIPFilter): void;
  (event: "update-order", order: ProbeResultOrder): void;
  (event: "update-sort", sortBy: ProbeResultSortBy): void;
  (event: "update-country-filter", value: string): void;
  (event: "update-merge-duplicates", value: boolean): void;
  (event: "update-time-range", range: ResultTimeRange): void;
}>();

const selectedRowKeys = ref(new Set<string>());
const displayRows = computed<ResultDisplayRow[]>(() => props.resultRows);
const effectiveLoadedCount = computed(() => props.loadedResultsCount ?? props.resultRows.length);

function rowSelectionKey(row: ResultDisplayRow): string {
  return `${row.address}|${row.source_port ?? ""}|${row.test_port ?? ""}`;
}

watch(
  () => [props.task.taskId, props.resultTimeRange] as const,
  () => {
    if (selectedRowKeys.value.size > 0) {
      selectedRowKeys.value = new Set();
    }
  },
);

watch(displayRows, (rows) => {
  if (selectedRowKeys.value.size === 0) return;
  const validKeys = new Set(rows.map(rowSelectionKey));
  let changed = false;
  const next = new Set<string>();
  for (const key of selectedRowKeys.value) {
    if (validKeys.has(key)) next.add(key);
    else changed = true;
  }
  if (changed) selectedRowKeys.value = next;
});

const selectedRows = computed(() => displayRows.value.filter((row) => selectedRowKeys.value.has(rowSelectionKey(row))));
const allVisibleSelected = computed(() => displayRows.value.length > 0 && displayRows.value.every((row) => selectedRowKeys.value.has(rowSelectionKey(row))));

function toggleRowSelection(row: ResultDisplayRow) {
  const key = rowSelectionKey(row);
  const next = new Set(selectedRowKeys.value);
  if (next.has(key)) next.delete(key);
  else next.add(key);
  selectedRowKeys.value = next;
}

function toggleSelectAllVisible() {
  if (allVisibleSelected.value) {
    selectedRowKeys.value = new Set();
    return;
  }
  selectedRowKeys.value = new Set(displayRows.value.map(rowSelectionKey));
}

function clearRowSelection() {
  selectedRowKeys.value = new Set();
}

function selectTopOnePerRegion() {
  const seen = new Set<string>();
  const next = new Set<string>();
  for (const row of displayRows.value) {
    const region = coloCountryCode(row.colo) || (row.colo || "").trim().toUpperCase() || "-";
    if (seen.has(region)) continue;
    seen.add(region);
    next.add(rowSelectionKey(row));
  }
  selectedRowKeys.value = next;
}

function copySelectedRows() {
  if (selectedRows.value.length === 0) return;
  const payload = selectedRows.value.map((row) => formatResultCopyTarget(row, copyFormat.value)).join("\n");
  emit("copy-address", payload);
}

function toggleColumnSort(sortBy: ProbeResultSortBy) {
  if (props.resultSortBy === sortBy) {
    emit("update-order", props.resultOrder === "asc" ? "desc" : "asc");
    return;
  }
  emit("update-sort", sortBy);
}

function toggleCountryChip(colo: string | undefined | null) {
  const code = coloCountryCode(colo);
  if (!code) return;
  emit("update-country-filter", props.resultCountryFilter === code ? "" : code);
}

const resultActionDisabled = computed(() => props.loading || props.csvExporting || props.githubExporting || props.cloudflarePushing || props.hasActiveTask || displayRows.value.length === 0);
const selectedPushTarget = computed(() => props.dnsPushTargets.find((item) => item.id === props.cloudflarePushSettings.providerId) ?? props.dnsPushTargets[0]);
const cloudflarePushDisabled = computed(() => resultActionDisabled.value || (!props.cloudflareRoutingActive && !props.cloudflarePushSettings.recordName.trim() && !selectedPushTarget.value?.recordTarget));
const selectedPushTargetLabel = computed(() => selectedPushTarget.value?.label || L("DNS 平台", "DNS Provider"));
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
const visibleDesktopColumnCount = computed(() => 3 + visibleResultDisplayColumnCount(displayColumns.value));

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
    return "mt-3 grid grid-cols-1 border-t border-line-subtle";
  }
  if (count === 2) {
    return "mt-3 grid grid-cols-2 border-t border-line-subtle sm:grid-cols-2";
  }
  if (count === 3) {
    return "mt-3 grid grid-cols-2 border-t border-line-subtle sm:grid-cols-3";
  }
  return "mt-3 grid grid-cols-2 border-t border-line-subtle sm:grid-cols-4";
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
    classes.push("border-r border-line-subtle pr-3");
  } else if (idx % 2 === 1) {
    classes.push("pl-3");
  }
  if (total > 2 && idx < 2) {
    classes.push("border-b border-line-subtle sm:border-b-0");
  }
  if (idx < total - 1) {
    classes.push("sm:border-r sm:border-line-subtle");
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

function resultStatusDotClass(stageStatus: string) {
  if (stageStatus.includes("failed")) {
    return "bg-rose-500";
  }

  if (stageStatus.includes("passed") || stageStatus === "completed") {
    return "bg-emerald-500";
  }

  return "bg-ink-faint";
}

function hasMetricValue(value: number | null | undefined): value is number {
  return typeof value === "number" && Number.isFinite(value);
}

function formatMetricNumber(value: number | null | undefined) {
  return hasMetricValue(value) ? value.toFixed(2) : "-";
}

function mobileSpeedToneClass(row: ResultDisplayRow) {
  if (!hasMetricValue(row.download_mbps)) {
    return "text-ink-faint";
  }

  if (row.stage_status.includes("failed")) {
    return "text-danger";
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
const isDesktopVirtualized = computed(() => displayRows.value.length > DESKTOP_WINDOW_ROWS);
const desktopWindow = computed(() =>
  computeTableWindow({
    headerHeight: desktopHeaderHeight.value,
    overscan: DESKTOP_OVERSCAN,
    rowHeight: desktopRowHeight.value,
    scrollTop: isDesktopVirtualized.value ? desktopScrollTop.value : 0,
    total: displayRows.value.length,
    windowRows: DESKTOP_WINDOW_ROWS,
  }),
);
const visibleDesktopRows = computed(() => (isDesktopVirtualized.value ? displayRows.value.slice(desktopWindow.value.start, desktopWindow.value.start + DESKTOP_WINDOW_ROWS) : displayRows.value));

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
const isMobileVirtualized = computed(() => props.platform === "mobile" && displayRows.value.length > MOBILE_WINDOW_ROWS);

const visibleMobileRows = computed(() => {
  if (!isMobileVirtualized.value) {
    return displayRows.value.map((row, index) => ({ row, index }));
  }
  const stepHeight = Math.max(1, mobileRowHeight.value);
  const start = Math.max(0, Math.floor(mobileScrollTop.value / stepHeight) - MOBILE_OVERSCAN);
  return displayRows.value.slice(start, start + MOBILE_WINDOW_ROWS).map((row, index) => ({ row, index: start + index }));
});

const mobileWindowOffset = computed(() => {
  if (!isMobileVirtualized.value) {
    return 0;
  }
  const stepHeight = Math.max(1, mobileRowHeight.value);
  return Math.max(0, Math.floor(mobileScrollTop.value / stepHeight) - MOBILE_OVERSCAN) * stepHeight;
});

const mobileTotalHeight = computed(() => displayRows.value.length * Math.max(1, mobileRowHeight.value));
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

onMounted(() => {
  void nextTick().then(() => {
    measureDesktopTable();
    measureMobileList();
    syncTableResizeObserver();
  });
});

onBeforeUnmount(() => {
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
    <UiCard as="article" padding="none" class="overflow-hidden">
      <div class="flex flex-wrap items-start justify-between gap-3 border-b border-line bg-surface-soft px-5 py-3">
        <div class="min-w-0">
          <h3 class="flex items-center text-base font-semibold text-ink">
            <IconPhTable class="mr-2 text-primary" width="20" height="20" aria-hidden="true" />
            {{ L("当前测速结果", "Current Probe Results") }}
          </h3>
          <p class="mt-1 text-sm text-ink-muted">
            {{ resultTimeRange === "current" ? L("新任务或单条重测会清空这里，仅展示当前任务结果。", "Cleared by a new task or single-IP rerun; shows only the current task results.") : L("当前展示本地保存的历史测速记录，最长保留 30 天。", "Showing locally saved historical probe records (retained up to 30 days).") }}
          </p>
        </div>
        <div v-if="dnsPushTargets.length > 0" class="flex shrink-0 flex-wrap items-center gap-2">
          <UiButton size="sm" class="h-8 gap-1.5" variant="primary" :disabled="cloudflarePushDisabled" :title="selectedPushTargetLabel" @click="$emit('push-cloudflare')">
            <IconPhCloudFill width="14" height="14" aria-hidden="true" />
            <span>{{ cloudflarePushing ? L("推送中", "Pushing") : L("推送 DNS", "Push DNS") }}</span>
          </UiButton>
        </div>
      </div>

      <div class="border-b border-line px-5 py-2.5">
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
          :result-rows="displayRows"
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

      <div class="border-b border-line px-5 py-2.5 text-xs text-ink-muted">
        <div class="flex flex-wrap items-center gap-x-4 gap-y-1">
          <span class="overflow-safe">{{ L("状态：{status}", "Status: {status}", { status: taskStatusLabel(taskSnapshot?.status) }) }}</span>
          <span class="overflow-safe">{{ L("阶段：{stage}", "Stage: {stage}", { stage: taskStageLabel(taskSnapshot?.current_stage || task.stage) }) }}</span>
          <span class="overflow-safe">{{ L("更新：{ts}", "Updated: {ts}", { ts: taskSnapshot?.updated_at ? formatTimestampLabel(taskSnapshot.updated_at) : "-" }) }}</span>
        </div>
        <details class="mt-1.5">
          <summary class="cursor-pointer font-medium text-ink-secondary">{{ L("任务详情", "Task Details") }}</summary>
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

      <div v-if="displayRows.length > 0 || resultCountryFilter" class="flex flex-wrap items-center justify-between gap-2 border-b border-line bg-surface-soft px-5 py-2 text-xs">
        <div class="flex flex-wrap items-center gap-2">
          <UiButton v-if="displayRows.length > 0" variant="ghost" size="sm" class="h-7" @click="selectTopOnePerRegion">{{ L("每地区留 Top 1", "Top 1 / Region") }}</UiButton>
          <UiChip v-if="resultCountryFilter" active class="gap-1" @click="emit('update-country-filter', '')">
            <span>{{ L("地区：", "Region: ") }}{{ resultCountryFilter }}</span>
            <IconPhX width="11" height="11" aria-hidden="true" />
          </UiChip>
        </div>
        <div v-if="selectedRows.length > 0" class="flex flex-wrap items-center gap-2">
          <span class="font-semibold text-primary">{{ L("已选 {count} 条", "{count} selected", { count: selectedRows.length }) }}</span>
          <UiButton variant="primary" size="sm" class="h-7 gap-1" @click="copySelectedRows">
            <IconPhCopy width="13" height="13" aria-hidden="true" />
            {{ L("复制所选", "Copy Selected") }}
          </UiButton>
          <UiButton variant="ghost" size="sm" class="h-7 px-2" @click="clearRowSelection">{{ L("取消", "Clear") }}</UiButton>
        </div>
      </div>

      <div ref="desktopScrollContainer" :class="['table-scroll desktop-data-table-scroll', isDesktopVirtualized ? 'max-h-[70vh] overflow-y-auto' : '']" @scroll="onDesktopScroll">
        <table class="desktop-data-table desktop-results-table text-sm">
          <thead class="sticky top-0 z-10 text-left text-ink-muted">
            <tr>
              <th class="w-10 px-3 py-2.5 text-center">
                <button type="button" class="inline-flex items-center justify-center rounded text-ink-faint transition hover:text-primary" :aria-label="allVisibleSelected ? L('取消全选', 'Deselect all') : L('全选当前结果', 'Select all')" @click="toggleSelectAllVisible">
                  <IconPhCheckSquareFill v-if="allVisibleSelected" width="16" height="16" class="text-primary" aria-hidden="true" />
                  <IconPhSquare v-else width="16" height="16" aria-hidden="true" />
                </button>
              </th>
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
                  <button type="button" class="rounded text-ink-faint transition-colors hover:text-primary focus-visible:text-primary focus-visible:outline-none" :title="countryFormatHint" :aria-label="countryFormatHint" @click="cycleCountryFormat">
                    <IconPhGlobeHemisphereWest width="15" height="15" aria-hidden="true" />
                  </button>
                </span>
              </th>
              <th v-if="displayColumns.tcp" class="whitespace-nowrap px-4 py-2.5 font-semibold">
                <button type="button" class="inline-flex items-center gap-1 transition hover:text-primary" :class="resultSortBy === 'tcp' ? 'text-primary' : ''" @click="toggleColumnSort('tcp')">
                  <span>TCP</span>
                  <template v-if="resultSortBy === 'tcp'">
                    <IconPhArrowUpBold v-if="resultOrder === 'asc'" width="12" height="12" aria-hidden="true" />
                    <IconPhArrowDownBold v-else width="12" height="12" aria-hidden="true" />
                  </template>
                </button>
              </th>
              <th v-if="displayColumns.trace" class="whitespace-nowrap px-4 py-2.5 font-semibold">
                <button type="button" class="inline-flex items-center gap-1 transition hover:text-primary" :class="resultSortBy === 'trace' ? 'text-primary' : ''" @click="toggleColumnSort('trace')">
                  <span>{{ L("追踪", "Trace") }}</span>
                  <template v-if="resultSortBy === 'trace'">
                    <IconPhArrowUpBold v-if="resultOrder === 'asc'" width="12" height="12" aria-hidden="true" />
                    <IconPhArrowDownBold v-else width="12" height="12" aria-hidden="true" />
                  </template>
                </button>
              </th>
              <th v-if="displayColumns.avgSpeed" class="whitespace-nowrap px-4 py-2.5 font-semibold">
                <button type="button" class="inline-flex items-center gap-1 transition hover:text-primary" :class="resultSortBy === 'download' ? 'text-primary' : ''" @click="toggleColumnSort('download')">
                  <span>{{ L("平均速率", "Avg Speed") }}</span>
                  <template v-if="resultSortBy === 'download'">
                    <IconPhArrowUpBold v-if="resultOrder === 'asc'" width="12" height="12" aria-hidden="true" />
                    <IconPhArrowDownBold v-else width="12" height="12" aria-hidden="true" />
                  </template>
                </button>
              </th>
              <th v-if="displayColumns.maxSpeed" class="whitespace-nowrap px-4 py-2.5 font-semibold">
                <button type="button" class="inline-flex items-center gap-1 transition hover:text-primary" :class="resultSortBy === 'max_download' ? 'text-primary' : ''" @click="toggleColumnSort('max_download')">
                  <span>{{ L("最高速率", "Max Speed") }}</span>
                  <template v-if="resultSortBy === 'max_download'">
                    <IconPhArrowUpBold v-if="resultOrder === 'asc'" width="12" height="12" aria-hidden="true" />
                    <IconPhArrowDownBold v-else width="12" height="12" aria-hidden="true" />
                  </template>
                </button>
              </th>
              <th class="whitespace-nowrap px-4 py-2.5 font-semibold">{{ L("操作", "Actions") }}</th>
            </tr>
          </thead>
          <tbody class="divide-y divide-line-subtle">
            <tr v-if="desktopWindow.topSpacer > 0" aria-hidden="true">
              <td :colspan="visibleDesktopColumnCount" :style="{ borderWidth: 0, height: `${desktopWindow.topSpacer}px`, padding: 0 }"></td>
            </tr>
            <tr v-for="(row, index) in visibleDesktopRows" :key="resultRowKey(row, desktopWindow.start + index)" class="desktop-data-row" :class="selectedRowKeys.has(rowSelectionKey(row)) ? 'bg-selected' : ''">
              <td class="w-10 px-3 py-3 text-center">
                <button
                  type="button"
                  class="inline-flex items-center justify-center rounded text-ink-faint transition hover:text-primary"
                  :aria-label="selectedRowKeys.has(rowSelectionKey(row)) ? L('取消选择 {ip}', 'Deselect {ip}', { ip: row.address }) : L('选择 {ip}', 'Select {ip}', { ip: row.address })"
                  @click="toggleRowSelection(row)"
                >
                  <IconPhCheckSquareFill v-if="selectedRowKeys.has(rowSelectionKey(row))" width="16" height="16" class="text-primary" aria-hidden="true" />
                  <IconPhSquare v-else width="16" height="16" aria-hidden="true" />
                </button>
              </td>
              <td v-if="displayColumns.sourceDomain" class="max-w-[12rem] px-4 py-3 font-mono text-sm text-ink-secondary">
                <span class="block truncate" :title="row.source_domain || undefined">{{ row.source_domain || "-" }}</span>
              </td>
              <td class="max-w-[12rem] px-4 py-3 font-mono text-sm tabular-nums text-ink-secondary">
                <span class="block truncate">{{ row.address }}</span>
                <span v-if="(row.batch_count ?? 1) > 1" class="mt-0.5 block truncate font-sans text-[11px] text-ink-faint">{{ L("所选周期测速 {count} 次", "{count} tests in period", { count: row.batch_count ?? 1 }) }}</span>
              </td>
              <td v-if="displayColumns.sourcePort" class="whitespace-nowrap px-4 py-3 font-mono text-sm tabular-nums text-ink-secondary">{{ formatPort(row.source_port) }}</td>
              <td v-if="displayColumns.testPort" class="whitespace-nowrap px-4 py-3 font-mono text-sm tabular-nums text-ink-secondary">{{ formatPort(row.test_port) }}</td>
              <td v-if="displayColumns.colo" class="whitespace-nowrap px-4 py-3 text-ink-secondary">
                <button v-if="coloCountryCode(row.colo)" type="button" class="inline-flex items-center gap-1.5 rounded px-1 -mx-1 transition hover:bg-selected hover:text-primary" :title="L('点击按该国家/地区筛选', 'Click to filter by region')" @click="toggleCountryChip(row.colo)">
                  <span v-if="row.stage_status.includes('failed')" class="h-1.5 w-1.5 shrink-0 rounded-full bg-rose-500" :title="resultStageStatusLabel(row.stage_status)"></span>
                  <span>{{ row.colo }}</span>
                </button>
                <span v-else class="inline-flex items-center gap-1.5">
                  <span v-if="row.stage_status.includes('failed')" class="h-1.5 w-1.5 shrink-0 rounded-full bg-rose-500" :title="resultStageStatusLabel(row.stage_status)"></span>
                  <span>{{ row.colo || (row.stage_status.includes("failed") ? resultStageStatusLabel(row.stage_status) : "-") }}</span>
                </span>
                <UiBadge v-if="row.note" tone="info" class="ml-2">{{ row.note }}</UiBadge>
              </td>
              <td v-if="displayColumns.country" class="whitespace-nowrap px-4 py-3 text-ink-secondary">
                <button v-if="coloCountryCode(row.colo)" type="button" class="rounded px-1 -mx-1 transition hover:bg-selected hover:text-primary" :title="L('点击按该国家/地区筛选', 'Click to filter by country')" @click="toggleCountryChip(row.colo)">{{ formatColoCountry(row.colo, countryFormat) }}</button>
                <span v-else>{{ formatColoCountry(row.colo, countryFormat) }}</span>
              </td>
              <td v-if="displayColumns.tcp" class="whitespace-nowrap px-4 py-3 text-ink-secondary">{{ formatMetric(row.tcp_latency_ms) }}</td>
              <td v-if="displayColumns.trace" class="whitespace-nowrap px-4 py-3 text-ink-secondary">{{ formatMetric(row.trace_latency_ms) }}</td>
              <td v-if="displayColumns.avgSpeed" class="whitespace-nowrap px-4 py-3 text-ink-secondary">{{ formatSpeed(row.download_mbps) }}</td>
              <td v-if="displayColumns.maxSpeed" class="whitespace-nowrap px-4 py-3 text-ink-secondary">{{ formatSpeed(row.max_download_mbps) }}</td>
              <td class="px-4 py-3">
                <div class="flex items-center gap-1.5 whitespace-nowrap">
                  <UiButton variant="ghost" size="sm" @click="$emit('copy-address', formatResultCopyTarget(row, copyFormat))">
                    <IconPhCopy width="14" height="14" aria-hidden="true" />
                    {{ L("复制", "Copy") }}
                  </UiButton>
                  <UiButton variant="secondary" size="sm" :disabled="loading || !canRerunTask" @click="$emit('rerun-address', row.address)">
                    <IconPhRocketLaunch width="14" height="14" aria-hidden="true" />
                    {{ L("重测", "Rerun") }}
                  </UiButton>
                </div>
              </td>
            </tr>
            <tr v-if="desktopWindow.bottomSpacer > 0" aria-hidden="true">
              <td :colspan="visibleDesktopColumnCount" :style="{ borderWidth: 0, height: `${desktopWindow.bottomSpacer}px`, padding: 0 }"></td>
            </tr>
            <tr v-if="displayRows.length === 0">
              <td :colspan="visibleDesktopColumnCount" class="px-4 py-8 text-center text-sm text-ink-faint">
                <p>{{ L("还没有测速结果。", "No probe results yet.") }}</p>
                <p class="mt-1">{{ L("先添加输入源，再回到任务看板点击“{action}”。", 'Add an input source first, then return to Dashboard and click "{action}".', { action: startActionLabel }) }}</p>
                <UiButton variant="primary" class="mt-3 px-4 py-2" @click="emit('go-sources')">{{ L("去添加输入源", "Add Input Source") }}</UiButton>
              </td>
            </tr>
          </tbody>
        </table>
      </div>

      <div v-if="(resultsTotalCount || 0) > effectiveLoadedCount" class="border-t border-line px-5 py-2.5">
        <UiButton variant="ghost" block class="px-3 py-2 text-sm" :disabled="resultsLoading" @click="$emit('load-more-results')">
          <IconPhArrowsClockwise width="14" height="14" aria-hidden="true" />
          {{ resultsLoading ? L("加载中", "Loading") : L("继续加载 ({loaded}/{total})", "Load More ({loaded}/{total})", { loaded: effectiveLoadedCount, total: resultsTotalCount || 0 }) }}
        </UiButton>
      </div>
    </UiCard>
  </section>

  <section v-else class="space-y-4">
    <UiCard as="article" padding="none" class="p-4">
      <div class="flex flex-wrap items-center justify-between gap-2">
        <div class="flex min-w-0 items-center">
          <IconPhFileCsv class="mr-2 text-primary" width="18" height="18" aria-hidden="true" />
          <h3 class="text-sm font-semibold text-ink">{{ L("当前测速结果", "Current Probe Results") }}</h3>
          <button type="button" class="ml-1 rounded text-ink-faint transition-colors hover:text-primary" :title="countryFormatHint" :aria-label="countryFormatHint" @click="cycleCountryFormat">
            <IconPhGlobeHemisphereWest width="16" height="16" aria-hidden="true" />
          </button>
        </div>
        <div v-if="dnsPushTargets.length > 0" class="flex shrink-0 items-center gap-1.5">
          <UiButton size="sm" class="h-7 gap-1 px-2" variant="primary" :disabled="cloudflarePushDisabled" :title="selectedPushTargetLabel" @click="$emit('push-cloudflare')">
            <IconPhCloudFill width="13" height="13" aria-hidden="true" />
            <span>{{ cloudflarePushing ? L("推送中", "Pushing") : L("推送 DNS", "Push DNS") }}</span>
          </UiButton>
        </div>
      </div>

      <div v-if="resultTimeRange === 'current'" class="mt-4 grid grid-cols-3 gap-3 text-center">
        <div class="min-w-0 rounded-card border border-line bg-surface-soft p-3">
          <p class="text-xs text-ink-muted">{{ L("结果", "Results") }}</p>
          <strong class="mt-1 block text-xl text-ink">{{ resultRows.length }}</strong>
        </div>
        <div class="min-w-0 rounded-card border border-line bg-surface-soft p-3">
          <p class="text-xs text-ink-muted">{{ L("通过", "Passed") }}</p>
          <strong class="mt-1 block text-xl text-success">{{ summary.passed }}</strong>
        </div>
        <div class="min-w-0 rounded-card border border-line bg-surface-soft p-3">
          <p class="text-xs text-ink-muted">{{ L("失败", "Failed") }}</p>
          <strong class="mt-1 block text-xl text-danger">{{ summary.failed }}</strong>
        </div>
      </div>
      <div v-else class="mt-4 grid grid-cols-2 gap-3 text-center">
        <div class="min-w-0 rounded-card border border-line bg-surface-soft p-3">
          <p class="text-xs text-ink-muted">{{ L("已加载", "Loaded") }}</p>
          <strong class="mt-1 block text-xl tabular-nums text-ink">{{ effectiveLoadedCount }}</strong>
        </div>
        <div class="min-w-0 rounded-card border border-line bg-surface-soft p-3">
          <p class="text-xs text-ink-muted">{{ L("总记录", "Total") }}</p>
          <strong class="mt-1 block text-xl tabular-nums text-ink">{{ resultsTotalCount ?? effectiveLoadedCount }}</strong>
        </div>
      </div>
    </UiCard>

    <UiCard as="article" padding="none" class="p-2">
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
        :result-rows="displayRows"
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
    </UiCard>

    <div v-if="selectedRows.length > 0" class="flex items-center justify-between gap-2 rounded-card border border-primary/30 bg-selected px-3 py-2 text-xs">
      <span class="font-semibold text-primary">{{ L("已选 {count} 条", "{count} selected", { count: selectedRows.length }) }}</span>
      <div class="flex items-center gap-1.5">
        <UiButton variant="primary" size="sm" class="h-7 gap-1" @click="copySelectedRows">
          <IconPhCopy width="12" height="12" aria-hidden="true" />
          {{ L("复制所选", "Copy") }}
        </UiButton>
        <UiButton variant="ghost" size="sm" class="h-7 px-2" @click="clearRowSelection">{{ L("取消", "Clear") }}</UiButton>
      </div>
    </div>

    <UiCard v-if="displayRows.length === 0" padding="none" class="p-8 text-center text-sm text-ink-faint">
      <template v-if="showRecoveringState">{{ L("正在恢复测速结果，请稍候…", "Restoring probe results, please wait…") }}</template>
      <template v-else>
        <p>{{ L("还没有测速结果。", "No probe results yet.") }}</p>
        <p class="mt-1">{{ L("先添加输入源，再回到任务看板点击“{action}”。", 'Add an input source first, then return to Dashboard and tap "{action}".', { action: startActionLabel }) }}</p>
        <UiButton variant="primary" class="mt-3" @click="emit('go-sources')">{{ L("去添加输入源", "Add Input Source") }}</UiButton>
      </template>
    </UiCard>

    <div v-else class="space-y-3">
      <div ref="mobileScrollContainer" :class="isMobileVirtualized ? 'max-h-[68dvh] overflow-y-auto overscroll-y-contain' : ''" @scroll="onMobileScroll">
        <div :style="isMobileVirtualized ? { height: `${mobileTotalHeight}px`, position: 'relative' } : undefined">
          <div :style="isMobileVirtualized ? { transform: `translateY(${mobileWindowOffset}px)` } : undefined" class="space-y-3">
            <UiCard v-for="item in visibleMobileRows" :key="resultRowKey(item.row, item.index)" as="article" padding="none" class="px-4 pt-3.5 pb-2.5" :class="selectedRowKeys.has(rowSelectionKey(item.row)) ? 'border-primary/50 bg-selected' : ''">
              <div class="flex items-start justify-between gap-3">
                <div class="flex min-w-0 flex-1 items-start gap-2.5">
                  <button type="button" class="mt-0.5 shrink-0 text-ink-faint transition hover:text-primary" :aria-label="selectedRowKeys.has(rowSelectionKey(item.row)) ? L('取消选择', 'Deselect') : L('选择', 'Select')" @click="toggleRowSelection(item.row)">
                    <IconPhCheckSquareFill v-if="selectedRowKeys.has(rowSelectionKey(item.row))" width="18" height="18" class="text-primary" aria-hidden="true" />
                    <IconPhSquare v-else width="18" height="18" aria-hidden="true" />
                  </button>
                  <div class="min-w-0 flex-1">
                    <p class="truncate font-mono text-base font-semibold tracking-tight tabular-nums text-ink">{{ item.row.address }}</p>
                    <div class="relative mt-1 flex min-w-0 items-center gap-1.5 text-xs text-ink-muted">
                      <span :class="resultStatusDotClass(item.row.stage_status)" class="h-1.5 w-1.5 shrink-0 rounded-full" :title="resultStageStatusLabel(item.row.stage_status)" aria-hidden="true"></span>
                      <span class="sr-only">{{ resultStageStatusLabel(item.row.stage_status) }}</span>
                      <button v-if="coloCountryCode(item.row.colo)" type="button" class="truncate font-mono transition hover:text-primary" @click="toggleCountryChip(item.row.colo)">{{ mobileMetaText(item.row) }}</button>
                      <span v-else class="truncate font-mono">{{ mobileMetaText(item.row) }}</span>
                    </div>
                  </div>
                </div>
                <div class="flex shrink-0 items-center gap-1.5">
                  <button
                    type="button"
                    class="inline-flex h-8 w-8 items-center justify-center rounded-lg border border-line text-ink-muted transition-colors hover:bg-surface-hover hover:text-ink focus-visible:outline-none focus-visible:ring-2 focus-visible:ring-primary/30"
                    :title="L('复制', 'Copy')"
                    :aria-label="L('复制', 'Copy')"
                    @click="$emit('copy-address', formatResultCopyTarget(item.row, copyFormat))"
                  >
                    <IconPhCopy width="15" height="15" aria-hidden="true" />
                  </button>
                  <button
                    type="button"
                    class="inline-flex h-8 w-8 items-center justify-center rounded-lg border border-line text-ink-muted transition-colors hover:bg-surface-hover hover:text-ink focus-visible:outline-none focus-visible:ring-2 focus-visible:ring-primary/30 disabled:cursor-not-allowed disabled:opacity-45"
                    :disabled="loading || !canRerunTask"
                    :title="L('单条重测', 'Rerun Single IP')"
                    :aria-label="L('单条重测', 'Rerun Single IP')"
                    @click="$emit('rerun-address', item.row.address)"
                  >
                    <IconPhRocketLaunch width="15" height="15" aria-hidden="true" />
                  </button>
                </div>
              </div>

              <div v-if="visibleMobileMetrics.length > 0" :class="mobileMetricGridClass">
                <div v-if="displayColumns.tcp" :class="mobileMetricCellClass('tcp')">
                  <p class="text-[11px] font-medium text-ink-faint">TCP</p>
                  <p class="mt-1 flex items-baseline font-mono tabular-nums">
                    <strong class="text-lg leading-none font-bold tracking-tight text-ink">{{ formatMetricNumber(item.row.tcp_latency_ms) }}</strong>
                    <span v-if="hasMetricValue(item.row.tcp_latency_ms)" class="ml-1 text-[11px] font-medium text-ink-faint">ms</span>
                  </p>
                </div>
                <div v-if="displayColumns.trace" :class="mobileMetricCellClass('trace')">
                  <p class="text-[11px] font-medium text-ink-faint">{{ L("追踪", "Trace") }}</p>
                  <p class="mt-1 flex items-baseline font-mono tabular-nums">
                    <strong class="text-lg leading-none font-bold tracking-tight text-ink">{{ formatMetricNumber(item.row.trace_latency_ms) }}</strong>
                    <span v-if="hasMetricValue(item.row.trace_latency_ms)" class="ml-1 text-[11px] font-medium text-ink-faint">ms</span>
                  </p>
                </div>
                <div v-if="displayColumns.avgSpeed" :class="mobileMetricCellClass('avgSpeed')">
                  <p class="text-[11px] font-medium text-ink-faint">{{ L("平均速率", "Avg Speed") }}</p>
                  <p class="mt-1 flex items-baseline font-mono tabular-nums">
                    <strong :class="mobileSpeedToneClass(item.row)" class="text-lg leading-none font-bold tracking-tight">{{ formatMetricNumber(item.row.download_mbps) }}</strong>
                    <span v-if="hasMetricValue(item.row.download_mbps)" class="ml-1 text-[11px] font-medium text-ink-faint">MB/s</span>
                  </p>
                </div>
                <div v-if="displayColumns.maxSpeed" :class="mobileMetricCellClass('maxSpeed')">
                  <p class="text-[11px] font-medium text-ink-faint">{{ L("最高速率", "Max Speed") }}</p>
                  <p class="mt-1 flex items-baseline font-mono tabular-nums">
                    <strong class="text-lg leading-none font-bold tracking-tight text-ink">{{ formatMetricNumber(item.row.max_download_mbps) }}</strong>
                    <span v-if="hasMetricValue(item.row.max_download_mbps)" class="ml-1 text-[11px] font-medium text-ink-faint">MB/s</span>
                  </p>
                </div>
              </div>
            </UiCard>
          </div>
        </div>
      </div>

      <UiButton v-if="(resultsTotalCount || 0) > effectiveLoadedCount" variant="ghost" block class="px-3 py-2 text-sm" :disabled="resultsLoading" @click="$emit('load-more-results')">
        <IconPhArrowsClockwise width="14" height="14" aria-hidden="true" />
        {{ resultsLoading ? L("加载中", "Loading") : L("继续加载 ({loaded}/{total})", "Load More ({loaded}/{total})", { loaded: effectiveLoadedCount, total: resultsTotalCount || 0 }) }}
      </UiButton>
    </div>
  </section>
</template>
