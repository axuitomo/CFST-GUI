<script setup vapor lang="ts">
import { computed, onBeforeUnmount, ref, watch } from "vue";
import IconPhArrowDownBold from "~icons/ph/arrow-down-bold";
import IconPhArrowUpBold from "~icons/ph/arrow-up-bold";
import IconPhArrowsClockwise from "~icons/ph/arrows-clockwise";
import IconPhCaretDown from "~icons/ph/caret-down";
import IconPhCopy from "~icons/ph/copy";
import IconPhFileCsv from "~icons/ph/file-csv";
import type { ProbeResultIPFilter, ProbeResultOrder, ProbeResultSortBy } from "../lib/bridge";
import { copyTextToClipboard } from "../lib/app/clipboard";
import { readNumberInput } from "../lib/app/valueCoerce";
import { L } from "../lib/i18n";
import UiButton from "./ui/UiButton.vue";
import { buildCopyQueue, normalizeCopyCount, normalizeCopyFormatOptions, readResultCopySettings, RESULT_COPY_CUSTOM_MAX, resultCopyTopOptions, saveResultCopySettings, type ResultCopyFormatOptions, type ResultCopyRow, type ResultCopySettings, type ResultCopyTopMode } from "../lib/results/copy";
import { normalizeResultDisplayColumns, readResultDisplayColumns, saveResultDisplayColumns, type ResultDisplayColumns } from "../lib/results/columns";
import { resultTimeRangeOptions, type ResultCountryOption, type ResultTimeRange } from "../lib/results/history";
import ResultColumnsMenu from "./ResultColumnsMenu.vue";
import ResultCopyOptionsMenu from "./ResultCopyOptionsMenu.vue";

// 结果页工具栏：窄屏四行（数据源 / IP+国家 / 排序+导出 / 复制与复制选项），桌面（lg+）两行（数据源+筛选 / 排序+复制+导出）。控件不带上行标签，
// 语义交给控件自身文案、分段按钮，以及 aria-label / title。
const props = withDefaults(
  defineProps<{
    csvExporting: boolean;
    displayColumns?: Partial<ResultDisplayColumns> | null;
    exportDisabled: boolean;
    mergeDuplicateIps: boolean;
    resultCountryFilter: string;
    resultCountryFilterOptions: ResultCountryOption[];
    resultIpFilter: ProbeResultIPFilter;
    resultIpFilterOptions: Array<{ label: string; value: ProbeResultIPFilter }>;
    resultOrder: ProbeResultOrder;
    resultRows: ResultCopyRow[];
    resultSortBy: ProbeResultSortBy;
    resultSortOptions: Array<{ label: string; value: ProbeResultSortBy }>;
    resultTimeRange: ResultTimeRange;
    resultsLoading: boolean;
    copyFormat?: Partial<ResultCopyFormatOptions> | null;
  }>(),
  {
    copyFormat: null,
    displayColumns: null,
  },
);

const emit = defineEmits<{
  (event: "export-csv"): void;
  (event: "refresh"): void;
  (event: "update-copy-format", value: ResultCopyFormatOptions): void;
  (event: "update-country-filter", value: string): void;
  (event: "update-display-columns", value: ResultDisplayColumns): void;
  (event: "update-ip-filter", filter: ProbeResultIPFilter): void;
  (event: "update-merge-duplicates", value: boolean): void;
  (event: "update-order", order: ProbeResultOrder): void;
  (event: "update-sort", sortBy: ProbeResultSortBy): void;
  (event: "update-time-range", range: ResultTimeRange): void;
}>();

// 胶囊里只放最少的字形，完整含义由 optionLabel 生成的 title 承担。
const ipFilterSegments = computed<Array<{ label: string; value: ProbeResultIPFilter }>>(() => [
  { label: L("全部", "All"), value: "all" },
  { label: "v4", value: "ipv4" },
  { label: "v6", value: "ipv6" },
]);

const countryFilterOptions = computed(() => [{ label: L("全部国家", "All Countries"), value: "" }, ...props.resultCountryFilterOptions]);
const sortByModel = computed({
  get: () => props.resultSortBy,
  set: (value) => emit("update-sort", value as ProbeResultSortBy),
});
const orderLabel = computed(() => (props.resultOrder === "asc" ? L("升序（点击切到降序）", "Ascending (click for descending)") : L("降序（点击切到升序）", "Descending (click for ascending)")));
// 本次结果只含当前任务数据，没有跨批次重复，去重开关此时无意义。
const mergeDuplicatesDisabled = computed(() => props.resultTimeRange === "current");
const mergeDuplicatesHint = computed(() =>
  mergeDuplicatesDisabled.value
    ? L("本次结果不做跨批次去重；切到历史范围后可合并同一 IP", "Current run is not deduplicated across batches; switch to a history range to merge by IP")
    : L("跨批次范围下按 IP 保留最新一次测速记录；关闭后展示全部原始记录", "Keep the latest speed record per IP across batches; disable to show all raw entries"),
);

// Top-N、自定义数量与复制附加选项都是纯展示偏好，和 coloCountry 一样存 localStorage，不进后端配置。
const storedCopySettings = readResultCopySettings();
const copyTopMode = ref<ResultCopyTopMode>(storedCopySettings.mode);
const copyCustomCount = ref(storedCopySettings.customCount);
const copyFormatState = ref<ResultCopyFormatOptions>(normalizeCopyFormatOptions(props.copyFormat ?? storedCopySettings));
const displayColumnsState = ref<ResultDisplayColumns>(normalizeResultDisplayColumns(props.displayColumns ?? readResultDisplayColumns()));

watch(
  () => props.copyFormat,
  (value) => {
    if (!value) {
      return;
    }
    const next = normalizeCopyFormatOptions(value);
    const current = copyFormatState.value;
    if (next.includePort !== current.includePort || next.includeSpeed !== current.includeSpeed || next.speedSource !== current.speedSource || next.includeColo !== current.includeColo || next.includeChineseCountry !== current.includeChineseCountry) {
      copyFormatState.value = next;
    }
  },
  { deep: true },
);

watch(
  () => props.displayColumns,
  (value) => {
    if (!value) {
      return;
    }
    const next = normalizeResultDisplayColumns(value);
    const current = displayColumnsState.value;
    if (
      next.sourceDomain !== current.sourceDomain ||
      next.sourcePort !== current.sourcePort ||
      next.testPort !== current.testPort ||
      next.colo !== current.colo ||
      next.country !== current.country ||
      next.tcp !== current.tcp ||
      next.trace !== current.trace ||
      next.avgSpeed !== current.avgSpeed ||
      next.maxSpeed !== current.maxSpeed
    ) {
      displayColumnsState.value = next;
    }
  },
  { deep: true },
);

watch(displayColumnsState, (columns) => saveResultDisplayColumns(columns), { deep: true });

const copySettings = computed<ResultCopySettings>(() => ({
  customCount: normalizeCopyCount(copyCustomCount.value),
  mode: copyTopMode.value,
  ...copyFormatState.value,
}));

watch([copyTopMode, copyCustomCount, copyFormatState], ([mode, count, format]) =>
  saveResultCopySettings({
    customCount: normalizeCopyCount(count),
    mode,
    ...format,
  }),
);

const sampleCopyRow = computed<ResultCopyRow>(
  () =>
    props.resultRows[0] ?? {
      address: "1.1.1.1",
      colo: "HKG",
      download_mbps: 18.2,
      max_download_mbps: 24.68,
      test_port: 443,
    },
);

const copyQueue = computed(() => buildCopyQueue(props.resultRows, copySettings.value));
const copyDisabled = computed(() => copyQueue.value.length === 0);
const copiedCount = ref(0);
const copyFailed = ref(false);
const copyButtonLabel = computed(() => {
  if (copyFailed.value) {
    return L("复制失败", "Copy failed");
  }
  return copiedCount.value > 0 ? L("已复制 {count} 条", "Copied {count}", { count: copiedCount.value }) : L("复制 IP ({count})", "Copy IP ({count})", { count: copyQueue.value.length });
});
let copyResetTimer: ReturnType<typeof setTimeout> | undefined;

onBeforeUnmount(() => {
  if (copyResetTimer) {
    clearTimeout(copyResetTimer);
  }
});

function normalizeCopyCountInput() {
  copyCustomCount.value = normalizeCopyCount(copyCustomCount.value);
}

async function copyAllAddresses() {
  const addresses = copyQueue.value;
  if (addresses.length === 0) {
    return;
  }
  const copied = await copyTextToClipboard(addresses.join("\n"));
  if (copied) {
    copyFailed.value = false;
    copiedCount.value = addresses.length;
  } else {
    copyFailed.value = true;
    copiedCount.value = 0;
  }
  if (copyResetTimer) {
    clearTimeout(copyResetTimer);
  }
  copyResetTimer = setTimeout(() => {
    copiedCount.value = 0;
    copyFailed.value = false;
  }, 2000);
}

function optionLabel<T extends string>(options: Array<{ label: string; value: T }>, value: T) {
  return options.find((option) => option.value === value)?.label || value;
}

function selectValue(event: Event) {
  return (event.currentTarget as HTMLSelectElement).value;
}

function onTimeRangeChange(event: Event) {
  emit("update-time-range", selectValue(event) as ResultTimeRange);
}

function onCountryFilterChange(event: Event) {
  emit("update-country-filter", selectValue(event));
}

function onMergeDuplicatesChange(event: Event) {
  emit("update-merge-duplicates", (event.currentTarget as HTMLInputElement).checked);
}

function updateCopyFormat(next: ResultCopyFormatOptions) {
  copyFormatState.value = next;
  emit("update-copy-format", next);
}

function updateDisplayColumns(next: ResultDisplayColumns) {
  displayColumnsState.value = next;
  emit("update-display-columns", next);
}

function toggleOrder() {
  emit("update-order", props.resultOrder === "asc" ? "desc" : "asc");
}
</script>

<template>
  <div class="flex flex-col gap-2 text-xs lg:text-sm">
    <div class="flex flex-col gap-2 lg:flex-row lg:flex-wrap lg:items-center lg:justify-center">
      <div class="flex min-w-0 items-center gap-2">
        <UiButton
          variant="secondary"
          class="h-9 w-9 shrink-0 justify-center gap-1.5 overflow-hidden px-0 py-0 whitespace-nowrap lg:h-8 lg:w-[5.5rem]"
          :disabled="resultsLoading"
          :title="resultsLoading ? L('刷新中', 'Refreshing') : L('刷新结果列表', 'Refresh results')"
          :aria-label="resultsLoading ? L('刷新中', 'Refreshing') : L('刷新结果列表', 'Refresh results')"
          @click="emit('refresh')"
        >
          <IconPhArrowsClockwise :class="{ 'animate-spin': resultsLoading }" width="15" height="15" aria-hidden="true" />
          <span class="hidden lg:inline">{{ resultsLoading ? L("刷新中", "Refreshing") : L("刷新", "Refresh") }}</span>
        </UiButton>
        <select class="ui-field h-9 w-full min-w-0 flex-1 rounded-lg px-2 py-0 lg:h-8 lg:w-32 lg:flex-none" :aria-label="L('时间范围', 'Time range')" :title="L('时间范围', 'Time range')" :value="resultTimeRange" @change="onTimeRangeChange">
          <option v-for="option in resultTimeRangeOptions()" :key="option.value" :value="option.value">{{ option.label }}</option>
        </select>
        <label class="inline-flex h-9 shrink-0 items-center gap-1 rounded-lg border border-input-line bg-input px-1.5 font-semibold text-ink-secondary select-none lg:h-8" :class="mergeDuplicatesDisabled ? 'cursor-not-allowed opacity-50' : 'cursor-pointer'" :title="mergeDuplicatesHint">
          <input type="checkbox" class="h-3.5 w-3.5 accent-primary" :checked="mergeDuplicateIps" :disabled="mergeDuplicatesDisabled" @change="onMergeDuplicatesChange" />
          {{ L("去重", "Dedupe") }}
        </label>
      </div>

      <div class="flex min-w-0 items-center gap-2 lg:border-l lg:border-line lg:pl-2.5">
        <div class="inline-flex h-9 min-w-0 flex-1 items-center gap-0.5 rounded-lg border border-input-line bg-input p-0.5 lg:h-8 lg:flex-none" role="group" :aria-label="L('IP 版本', 'IP version')">
          <button
            v-for="segment in ipFilterSegments"
            :key="segment.value"
            type="button"
            class="min-w-0 flex-1 rounded-md px-1 py-0.5 leading-4 font-semibold whitespace-nowrap transition-colors lg:flex-none"
            :class="segment.value === resultIpFilter ? 'bg-primary text-ink-inverse' : 'text-ink-secondary hover:bg-selected'"
            :aria-pressed="segment.value === resultIpFilter"
            :title="optionLabel(resultIpFilterOptions, segment.value)"
            @click="emit('update-ip-filter', segment.value)"
          >
            {{ segment.label }}
          </button>
        </div>
        <select class="ui-field h-9 w-full min-w-0 flex-1 rounded-lg px-2 py-0 lg:h-8 lg:w-40 lg:flex-none" :aria-label="L('国家/地区', 'Country/Region')" :title="L('国家/地区', 'Country/Region')" :value="resultCountryFilter" @change="onCountryFilterChange">
          <option v-for="option in countryFilterOptions" :key="option.value" :value="option.value">{{ option.label }}</option>
        </select>
      </div>
    </div>

    <div class="flex flex-col gap-2 lg:flex-row lg:flex-wrap lg:items-center lg:justify-center">
      <div class="flex min-w-0 items-center gap-2">
        <!-- 排序与方向合成一个控件：箭头就地切换升降序，右侧保留下拉箭头。 -->
        <div class="relative flex h-9 min-w-[5.25rem] flex-1 items-center lg:h-8 lg:w-32 lg:flex-none">
          <select v-model="sortByModel" class="ui-field h-9 w-full appearance-none rounded-lg py-0 pr-7 pl-1.5 lg:h-8" :aria-label="L('排序', 'Sort by')" :title="L('排序', 'Sort by')">
            <option v-for="option in resultSortOptions" :key="option.value" :value="option.value">{{ option.label }}</option>
          </select>
          <button type="button" class="absolute top-1/2 right-4.5 -translate-y-1/2 rounded px-0.5 text-ink-secondary transition-colors hover:text-primary" :aria-label="orderLabel" :title="orderLabel" @click="toggleOrder">
            <IconPhArrowUpBold v-if="resultOrder === 'asc'" width="12" height="12" aria-hidden="true" />
            <IconPhArrowDownBold v-else width="12" height="12" aria-hidden="true" />
          </button>
          <IconPhCaretDown class="pointer-events-none absolute top-1/2 right-1 -translate-y-1/2 text-ink-secondary" width="12" height="12" aria-hidden="true" />
        </div>
        <ResultColumnsMenu :display-columns="displayColumnsState" @update:display-columns="updateDisplayColumns" />
        <UiButton variant="secondary" class="h-9 shrink-0 justify-center gap-1.5 overflow-hidden px-2.5 py-0 whitespace-nowrap lg:hidden" :disabled="exportDisabled" @click="emit('export-csv')">
          <IconPhFileCsv width="14" height="14" aria-hidden="true" />
          {{ csvExporting ? L("导出中", "Exporting") : L("导出 CSV", "Export CSV") }}
        </UiButton>
      </div>

      <div class="flex min-w-0 items-center gap-1.5 lg:gap-2 lg:border-l lg:border-line lg:pl-2.5">
        <div class="flex min-w-0 flex-1 items-stretch lg:flex-none">
          <select v-model="copyTopMode" class="ui-field h-9 w-16 shrink-0 rounded-l-lg rounded-r-none py-0 pr-1 pl-2 lg:h-8 lg:w-20" :aria-label="L('复制数量', 'Copy limit')" :title="L('复制数量', 'Copy limit')">
            <option v-for="option in resultCopyTopOptions()" :key="option.value" :value="option.value">{{ option.label }}</option>
          </select>
          <input
            v-if="copyTopMode === 'custom'"
            :value="copyCustomCount"
            type="number"
            min="1"
            :max="RESULT_COPY_CUSTOM_MAX"
            class="ui-field h-9 w-11 min-w-0 shrink-0 rounded-none border-x-0 [appearance:textfield] px-0.5 py-0 text-center lg:h-8"
            :aria-label="L('自定义复制条数', 'Custom copy count')"
            :title="L('自定义复制条数', 'Custom copy count')"
            @input="copyCustomCount = readNumberInput($event, copyCustomCount)"
            @change="normalizeCopyCountInput"
          />
          <UiButton variant="primary" class="h-9 min-w-[5.25rem] flex-1 justify-center gap-1 overflow-hidden rounded-l-none rounded-r-control px-2 py-0 whitespace-nowrap tabular-nums lg:h-8 lg:w-36 lg:flex-none lg:gap-1.5 lg:px-2.5" :disabled="copyDisabled" @click="copyAllAddresses">
            <IconPhCopy class="hidden lg:inline" width="14" height="14" aria-hidden="true" />
            {{ copyButtonLabel }}
          </UiButton>
        </div>
        <ResultCopyOptionsMenu :copy-format="copyFormatState" :sample-row="sampleCopyRow" @update:copy-format="updateCopyFormat" />
      </div>

      <div class="hidden lg:flex lg:items-center lg:border-l lg:border-line lg:pl-2.5">
        <UiButton variant="secondary" class="h-8 min-w-24 shrink-0 justify-center gap-1.5 overflow-hidden px-2.5 py-0 whitespace-nowrap" :disabled="exportDisabled" @click="emit('export-csv')">
          <IconPhFileCsv width="14" height="14" aria-hidden="true" />
          {{ csvExporting ? L("导出中", "Exporting") : L("导出 CSV", "Export CSV") }}
        </UiButton>
      </div>
    </div>
  </div>
</template>
