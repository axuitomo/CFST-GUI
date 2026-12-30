// 结果工作区域：从 App.vue 原样迁出。
import { computed, ref, type Ref } from "vue";
import { listTaskResults, mergeResultHistoryBatch, type ProbeResult, type ProbeResultIPFilter, type ProbeResultOrder, type ProbeResultSortBy, type TaskSnapshot } from "../lib/bridge";
import { L } from "../lib/i18n";
import { asCount } from "../lib/app/valueCoerce";

export interface ResultsDeps {
  task: { exportPath: string; taskId: string };
  taskSnapshot: Ref<TaskSnapshot | null>;
  buildResultFileFallbackPayload: (exportPath: string, snapshot?: TaskSnapshot | null) => { path: string };
  refreshTaskData: (taskId?: string) => Promise<void>;
  appendLog: (event: string, payload: unknown) => void;
  /** 历史批次写入后端后通知调用方刷新本地镜像(历史范围才有意义,current 由调用方自行短路)。 */
  refreshResultHistory: () => void;
}

export function useResults(deps: ResultsDeps) {
  const resultIpFilter = ref<ProbeResultIPFilter>("all");
  const resultOrder = ref<ProbeResultOrder>("desc");
  const resultRows = ref<ProbeResult[]>([]);
  const taskResultCSVPath = ref("");
  const resultWorkspaceTaskId = ref("");
  const resultSortBy = ref<ProbeResultSortBy>("download");
  const resultsLoading = ref(false);
  const resultsPageLimit = ref(200);
  const resultsTotalCount = ref(0);
  let resultsEpoch = 0;

  const resultIpFilterOptions = computed<Array<{ label: string; value: ProbeResultIPFilter }>>(() => [
    { label: L("全部 IP", "All IPs"), value: "all" },
    { label: L("仅 IPv4", "IPv4 Only"), value: "ipv4" },
    { label: L("仅 IPv6", "IPv6 Only"), value: "ipv6" },
  ]);
  const resultSortOptions = computed<Array<{ label: string; value: ProbeResultSortBy }>>(() => [
    { label: L("TCP 延迟", "TCP Latency"), value: "tcp" },
    { label: L("追踪延迟", "Trace Latency"), value: "trace" },
    { label: L("平均速率", "Avg Speed"), value: "download" },
    { label: L("最高速率", "Peak Speed"), value: "max_download" },
  ]);

  function clearCurrentTaskResultWorkspace(options: { preserveSnapshot?: boolean } = {}) {
    resultsEpoch += 1;
    resultsLoading.value = false;
    resultRows.value = [];
    taskResultCSVPath.value = "";
    resultsTotalCount.value = 0;
    resultWorkspaceTaskId.value = "";
    if (!options.preserveSnapshot) {
      deps.taskSnapshot.value = null;
    }
  }

  function applyCurrentTaskResultWorkspace(taskId: string, rows: ProbeResult[], totalCount: number) {
    resultsEpoch += 1;
    resultsLoading.value = false;
    const normalizedTaskId = taskId.trim();
    resultWorkspaceTaskId.value = normalizedTaskId;
    resultRows.value = rows;
    resultsTotalCount.value = asCount(totalCount, rows.length);
    recordHistory(normalizedTaskId, rows);
  }

  function rowIdentityKey(row: ProbeResult): string {
    return `${(row.address || "").trim()}|${row.source_port ?? ""}|${row.test_port ?? ""}`;
  }

  // 结果落地即写进后端历史:同批次按行合并,分页与筛选只会补充子集;仍用快照时间,避免旧结果被当成新测速。
  // 历史写入失败不能影响结果页本身,所以是 fire-and-forget,只留一条日志。
  function recordHistory(batchId: string, rows: ProbeResult[]) {
    if (rows.length === 0) {
      return;
    }
    const batchTime = Date.parse(deps.taskSnapshot.value?.updated_at || "");
    if (!Number.isFinite(batchTime)) {
      return;
    }
    void mergeResultHistoryBatch(batchId, rows, batchTime)
      .then((result) => {
        deps.appendLog("bridge.result_history.merge", result);
        if (result.ok) {
          deps.refreshResultHistory();
        }
      })
      .catch((error: unknown) => {
        deps.appendLog("bridge.result_history.merge.failed", error instanceof Error ? error.message : String(error));
      });
  }

  function resetCurrentResultPage() {
    resultsEpoch += 1;
    resultsLoading.value = false;
    resultRows.value = [];
    resultsTotalCount.value = 0;
  }

  function updateResultSort(sortBy: ProbeResultSortBy) {
    if (resultSortBy.value === sortBy) {
      resultOrder.value = resultOrder.value === "asc" ? "desc" : "asc";
    } else {
      resultSortBy.value = sortBy;
      resultOrder.value = sortBy === "download" || sortBy === "max_download" ? "desc" : "asc";
    }

    resetCurrentResultPage();
    void deps.refreshTaskData();
  }

  function updateResultIpFilter(filter: ProbeResultIPFilter) {
    if (resultIpFilter.value === filter) {
      return;
    }
    resultIpFilter.value = filter;
    resetCurrentResultPage();
    void deps.refreshTaskData();
  }

  function updateResultOrder(order: ProbeResultOrder) {
    if (resultOrder.value === order) {
      return;
    }
    resultOrder.value = order;
    resetCurrentResultPage();
    void deps.refreshTaskData();
  }

  function currentVisibleResultRows() {
    return [...resultRows.value];
  }

  function refreshCurrentTaskData() {
    void deps.refreshTaskData();
  }

  async function loadMoreResults() {
    const normalizedTaskId = deps.task.taskId.trim();
    if (resultsLoading.value || !normalizedTaskId || resultRows.value.length >= resultsTotalCount.value) {
      return;
    }
    const epoch = resultsEpoch;
    const activeWorkspaceTaskId = resultWorkspaceTaskId.value.trim();
    resultsLoading.value = true;
    try {
      const result = await listTaskResults(normalizedTaskId, resultSortBy.value, resultOrder.value, deps.buildResultFileFallbackPayload(deps.task.exportPath, deps.taskSnapshot.value), resultIpFilter.value, {
        limit: resultsPageLimit.value,
        offset: resultRows.value.length,
      });
      if (epoch !== resultsEpoch || deps.task.taskId.trim() !== normalizedTaskId) {
        return;
      }
      if (activeWorkspaceTaskId && resultWorkspaceTaskId.value.trim() !== activeWorkspaceTaskId) {
        return;
      }
      deps.appendLog("bridge.list_task_results.more", result);
      if (!result.ok || !result.data) {
        return;
      }
      const nextRows = Array.isArray(result.data.results) ? result.data.results : [];
      const seen = new Set(resultRows.value.map(rowIdentityKey));
      const uniqueNextRows = nextRows.filter((row) => {
        const key = rowIdentityKey(row);
        if (seen.has(key)) {
          return false;
        }
        seen.add(key);
        return true;
      });
      resultWorkspaceTaskId.value = normalizedTaskId;
      resultRows.value = [...resultRows.value, ...uniqueNextRows];
      recordHistory(normalizedTaskId, uniqueNextRows);
      resultsTotalCount.value = asCount(result.data.total_count, resultRows.value.length);
    } finally {
      if (epoch === resultsEpoch) {
        resultsLoading.value = false;
      }
    }
  }

  return {
    resultIpFilter,
    resultOrder,
    resultRows,
    taskResultCSVPath,
    resultWorkspaceTaskId,
    resultSortBy,
    resultsLoading,
    resultsPageLimit,
    resultsTotalCount,
    resultIpFilterOptions,
    resultSortOptions,
    clearCurrentTaskResultWorkspace,
    applyCurrentTaskResultWorkspace,
    resetCurrentResultPage,
    updateResultSort,
    updateResultIpFilter,
    updateResultOrder,
    currentVisibleResultRows,
    refreshCurrentTaskData,
    loadMoreResults,
  };
}
