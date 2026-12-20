<script setup vapor lang="ts">
import { computed, nextTick, onBeforeUnmount, onMounted, ref, useTemplateRef, watch } from "vue";
import { PhArrowsClockwise, PhCopy, PhRocketLaunch } from "@phosphor-icons/vue";
import type { ColoCountryFormat } from "../../lib/results/coloCountry";
import { visibleResultDisplayColumnCount, type ResultDisplayColumns } from "../../lib/results/columns";
import { formatResultCopyTarget, type ResultCopyFormatOptions } from "../../lib/results/copy";
import type { ResultDisplayRow } from "../../lib/results/history";
import { L } from "../../lib/i18n";
import { formatMetricNumber, hasMetricValue, mobileMetaText, mobileMetricCellClassFor, mobileMetricGridClassFor, mobileSpeedToneClass, resultRowKey, resultStageStatusLabel, resultStatusDotClass, visibleMobileMetricKeys } from "./helpers";

const props = defineProps<{
  canRerunTask: boolean;
  copyFormat: ResultCopyFormatOptions;
  countryFormat: ColoCountryFormat;
  displayColumns: ResultDisplayColumns;
  loading: boolean;
  resultRows: ResultDisplayRow[];
  resultsLoading: boolean;
  resultsTotalCount: number;
  rowsSignature: string;
}>();

defineEmits<{
  (event: "copy-address", address: string): void;
  (event: "load-more-results"): void;
  (event: "rerun-address", address: string): void;
}>();

const visibleMobileMetrics = computed(() => visibleMobileMetricKeys(props.displayColumns));
const visibleDesktopColumnCount = computed(() => 2 + visibleResultDisplayColumnCount(props.displayColumns));
const mobileMetricGridClass = computed(() => mobileMetricGridClassFor(visibleMobileMetrics.value));

function mobileMetricCellClass(key: (typeof visibleMobileMetrics.value)[number]) {
  return mobileMetricCellClassFor(visibleMobileMetrics.value, key);
}

const MOBILE_ROW_HEIGHT_FALLBACK = 204;
const MOBILE_CARD_GAP = 12;
const MOBILE_WINDOW_BASE_ROWS = 12;
const MOBILE_OVERSCAN = 6;
const MOBILE_WINDOW_ROWS = MOBILE_WINDOW_BASE_ROWS + MOBILE_OVERSCAN * 2;
const mobileScrollContainer = useTemplateRef<HTMLDivElement>("mobileScrollContainer");
const mobileScrollTop = ref(0);
const mobileRowHeight = ref(MOBILE_ROW_HEIGHT_FALLBACK);
const isMobileVirtualized = computed(() => props.resultRows.length > MOBILE_WINDOW_ROWS);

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
    measureMobileList();
  });
  if (mobileScrollContainer.value) {
    tableResizeObserver.observe(mobileScrollContainer.value);
  }
}

onMounted(() => {
  void nextTick().then(() => {
    measureMobileList();
    syncTableResizeObserver();
  });
});

onBeforeUnmount(() => {
  tableResizeObserver?.disconnect();
  tableResizeObserver = null;
});

watch(
  () => [props.resultRows.length, isMobileVirtualized.value, visibleDesktopColumnCount.value, visibleMobileMetrics.value.length] as const,
  async () => {
    await nextTick();
    measureMobileList();
    syncTableResizeObserver();
  },
);

watch(
  () => props.rowsSignature,
  async () => {
    mobileScrollTop.value = 0;
    await nextTick();
    if (mobileScrollContainer.value) {
      mobileScrollContainer.value.scrollTop = 0;
    }
  },
);

watch(
  () => [props.resultRows.length, mobileTotalHeight.value] as const,
  async () => {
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
  <div class="space-y-3">
    <div ref="mobileScrollContainer" :class="isMobileVirtualized ? 'max-h-[68dvh] overflow-y-auto overscroll-y-contain' : ''" @scroll="onMobileScroll">
      <div :style="isMobileVirtualized ? { height: `${mobileTotalHeight}px`, position: 'relative' } : undefined">
        <div :style="isMobileVirtualized ? { transform: `translateY(${mobileWindowOffset}px)` } : undefined" class="space-y-3">
          <article v-for="item in visibleMobileRows" :key="resultRowKey(item.row, item.index)" class="ui-card px-4 pt-3.5 pb-2.5">
            <div class="flex items-start justify-between gap-3">
              <div class="min-w-0 flex-1">
                <p class="truncate font-mono text-base font-semibold tracking-tight tabular-nums text-slate-800">{{ item.row.address }}</p>
                <div class="mt-1 flex min-w-0 items-center gap-1.5 text-xs text-slate-500">
                  <span :class="resultStatusDotClass(item.row.stage_status)" class="h-1.5 w-1.5 shrink-0 rounded-full" :title="resultStageStatusLabel(item.row.stage_status)" aria-hidden="true"></span>
                  <span class="sr-only">{{ resultStageStatusLabel(item.row.stage_status) }}</span>
                  <span class="truncate font-mono">{{ mobileMetaText(item.row, displayColumns, countryFormat) }}</span>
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
</template>
