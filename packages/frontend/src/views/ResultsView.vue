<script setup vapor lang="ts">
import { computed, onBeforeUnmount, onMounted, ref } from "vue";
import { PhArrowsClockwise, PhFileCsv, PhGlobeHemisphereWest, PhTable } from "@phosphor-icons/vue";
import type { ProbeResultIPFilter, ProbeResultOrder, ProbeResultSortBy, TaskSnapshot } from "../lib/bridge";
import ResultToolbar from "../components/ResultToolbar.vue";
import { type ResultCountryOption, type ResultDisplayRow, type ResultTimeRange } from "../lib/results/history";
import { taskActionLabels } from "../lib/app/labels";
import { L } from "../lib/i18n";
import { registerAndroidBackHandler } from "../composables/useAndroidBackHandler";
import { resultRowKey } from "./results/helpers";
import { useResultViewPreferences } from "./results/useResultViewPreferences";
import type { CloudflarePushSettings, DnsPushTarget, SummaryStats, TaskState, TimestampFormatOptions } from "./results/types";
import ResultsCloudflarePushPanel from "./results/ResultsCloudflarePushPanel.vue";
import ResultsDesktopTable from "./results/ResultsDesktopTable.vue";
import ResultsMobileList from "./results/ResultsMobileList.vue";
import ResultsTaskDetails from "./results/ResultsTaskDetails.vue";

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
const { copyFormat, countryFormat, countryFormatHint, cycleCountryFormat, displayColumns } = useResultViewPreferences();

function formatTimestampLabel(value: string, options?: TimestampFormatOptions) {
  return props.formatTimestamp(value, options);
}

const showRecoveringState = computed(() => props.platform === "mobile" && props.resultRows.length === 0 && props.resultsLoading && ["completed", "cooling", "no_results"].includes(props.taskSnapshot?.status || props.task.stage));

const rowsSignature = computed(() => {
  const first = props.resultRows[0];
  const last = props.resultRows[props.resultRows.length - 1];
  return [props.task.taskId, props.resultIpFilter, props.resultSortBy, props.resultOrder, props.resultTimeRange, props.mergeDuplicateIps, props.resultCountryFilter, props.resultRows.length, first ? resultRowKey(first, 0) : "", last ? resultRowKey(last, props.resultRows.length - 1) : ""].join("::");
});

let unregisterAndroidBack: (() => void) | null = null;

onMounted(() => {
  unregisterAndroidBack = registerAndroidBackHandler("results", () => {
    if (cloudflarePanelOpen.value) {
      cloudflarePanelOpen.value = false;
      return true;
    }
    return false;
  });
});

onBeforeUnmount(() => {
  unregisterAndroidBack?.();
  unregisterAndroidBack = null;
});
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

      <ResultsCloudflarePushPanel
        v-if="cloudflarePanelOpen"
        platform="desktop"
        :cloudflare-pushing="cloudflarePushing"
        :cloudflare-push-disabled="cloudflarePushDisabled"
        :cloudflare-push-preview-count="cloudflarePushPreviewCount"
        :cloudflare-push-settings="cloudflarePushSettings"
        :cloudflare-routing-active="cloudflareRoutingActive"
        :cloudflare-routing-rule-count="cloudflareRoutingRuleCount"
        :dns-push-targets="dnsPushTargets"
        :selected-push-target-label="selectedPushTargetLabel"
        @push-cloudflare="$emit('push-cloudflare')"
        @update-cloudflare-push-settings="$emit('update-cloudflare-push-settings', $event)"
      />

      <ResultsTaskDetails :format-timestamp-label="formatTimestampLabel" :task="task" :task-snapshot="taskSnapshot" />

      <ResultsDesktopTable
        :can-rerun-task="canRerunTask"
        :copy-format="copyFormat"
        :country-format="countryFormat"
        :country-format-hint="countryFormatHint"
        :display-columns="displayColumns"
        :loading="loading"
        :result-rows="resultRows"
        :rows-signature="rowsSignature"
        :start-action-label="startActionLabel"
        @copy-address="$emit('copy-address', $event)"
        @cycle-country-format="cycleCountryFormat"
        @go-sources="$emit('go-sources')"
        @rerun-address="$emit('rerun-address', $event)"
      />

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

      <ResultsCloudflarePushPanel
        v-if="cloudflarePanelOpen"
        platform="mobile"
        :cloudflare-pushing="cloudflarePushing"
        :cloudflare-push-disabled="cloudflarePushDisabled"
        :cloudflare-push-preview-count="cloudflarePushPreviewCount"
        :cloudflare-push-settings="cloudflarePushSettings"
        :cloudflare-routing-active="cloudflareRoutingActive"
        :cloudflare-routing-rule-count="cloudflareRoutingRuleCount"
        :dns-push-targets="dnsPushTargets"
        :selected-push-target-label="selectedPushTargetLabel"
        @push-cloudflare="$emit('push-cloudflare')"
        @update-cloudflare-push-settings="$emit('update-cloudflare-push-settings', $event)"
      />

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

    <ResultsMobileList
      v-else
      :can-rerun-task="canRerunTask"
      :copy-format="copyFormat"
      :country-format="countryFormat"
      :display-columns="displayColumns"
      :loading="loading"
      :result-rows="resultRows"
      :results-loading="resultsLoading"
      :results-total-count="resultsTotalCount || 0"
      :rows-signature="rowsSignature"
      @copy-address="$emit('copy-address', $event)"
      @load-more-results="$emit('load-more-results')"
      @rerun-address="$emit('rerun-address', $event)"
    />
  </section>
</template>
