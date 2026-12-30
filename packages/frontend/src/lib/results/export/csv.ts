// 当前测速结果 CSV 导出（含 Android SAF 目标与文件名回退）。
import type { Ref } from "vue";
import { currentBridgeMode, exportResultsCSV, type ProbeResult, type TaskTone } from "../../bridge";
import type { SettingsForm } from "../../config/settingsForm";
import { asCount, asRecord, asString } from "../../app/valueCoerce";
import type { ToastTone, ViewName } from "../../app/types";
import type { buildConfigSnapshot as buildConfigSnapshotFrom } from "../../config/snapshotBuild";
import { L } from "../../i18n";

export interface CsvExportOptions {
  settings: SettingsForm;
  task: { exportPath: string; taskId: string };
  isAndroidApp: () => boolean;
  pathLeafName: (rawPath: string) => string;
  buildConfigSnapshot: () => ReturnType<typeof buildConfigSnapshotFrom>;
  currentVisibleResultRows: () => ProbeResult[];
  navigateTo: (view: ViewName) => void;
  appendLog: (event: string, payload: unknown) => void;
  showToast: (message: string, tone?: ToastTone) => void;
  setStatus: (next: { title: string; detail: string; tone: TaskTone }) => void;
  pushActivity: (title: string, detail: string) => void;
  csvExporting: Ref<boolean>;
}

export function defaultResultsCSVFileName(options: CsvExportOptions) {
  const { settings, task, pathLeafName } = options;
  return pathLeafName(task.exportPath) || settings.exportFileName.trim() || "result.csv";
}

export async function exportCurrentResultsCSV(options: CsvExportOptions) {
  const { settings, task, isAndroidApp, buildConfigSnapshot, currentVisibleResultRows, navigateTo, appendLog, showToast, setStatus, pushActivity, csvExporting } = options;
  if (csvExporting.value) {
    return;
  }
  const visibleRows = currentVisibleResultRows();
  if (visibleRows.length === 0) {
    void navigateTo("results");
    showToast(L("没有可导出的测速结果", "No probe results to export"), "error");
    return;
  }

  csvExporting.value = true;
  try {
    const defaultFileName = defaultResultsCSVFileName(options);
    const configuredTargetUri = settings.exportTargetUri.trim();
    const targetDir = settings.exportTargetDir.trim();
    if (isAndroidApp() && !configuredTargetUri) {
      showToast(L("请先选择 Android SAF 导出目录", "Select an Android SAF export directory first"), "error");
      return;
    }
    const targetUri = configuredTargetUri || (!isAndroidApp() && !targetDir && currentBridgeMode() === "webui" ? `browser-download:${defaultFileName}` : "");

    const result = await exportResultsCSV({
      config: buildConfigSnapshot(),
      file_name: defaultFileName,
      results: visibleRows,
      task_id: task.taskId,
      ...(targetDir ? { target_dir: targetDir } : {}),
      ...(targetUri ? { target_uri: targetUri } : {}),
    });
    appendLog("bridge.export_results_csv", result);
    const data = asRecord(result.data);
    if (!result.ok) {
      setStatus({
        detail: result.message || L("导出当前测速结果 CSV 失败。", "Failed to export probe results CSV."),
        title: L("CSV 导出失败", "CSV export failed"),
        tone: "failed",
      });
      pushActivity(L("CSV 导出失败", "CSV export failed"), result.message || L("未能写入导出目标。", "Could not write to export destination."));
      showToast(L("CSV 导出失败", "CSV export failed"), "error");
      return;
    }

    const writtenCount = asCount(data.written_count || data.writtenCount) || visibleRows.length;
    const resolvedFileName = asString(data.file_name || data.fileName).trim() || defaultFileName;
    const resolvedPath = asString(data.path).trim();
    const resolvedTargetURI = asString(data.target_uri || data.targetUri).trim();
    const targetLabel = resolvedPath || resolvedTargetURI || resolvedFileName;
    setStatus({
      detail: targetLabel ? L(`已导出 ${writtenCount} 条结果到 ${targetLabel}。`, `Exported ${writtenCount} result(s) to ${targetLabel}.`) : result.message || L(`已导出 ${writtenCount} 条结果。`, `Exported ${writtenCount} result(s).`),
      title: L("CSV 导出完成", "CSV export completed"),
      tone: "completed",
    });
    pushActivity(L("CSV 导出完成", "CSV export completed"), targetLabel ? L(`已导出 ${writtenCount} 条结果到 ${targetLabel}。`, `Exported ${writtenCount} result(s) to ${targetLabel}.`) : L(`已导出 ${writtenCount} 条结果。`, `Exported ${writtenCount} result(s).`));
    showToast(L("已导出当前测速结果 CSV", "Exported probe results CSV"), "success");
  } catch (error) {
    setStatus({
      detail: error instanceof Error ? error.message : L("导出当前测速结果 CSV 失败。", "Failed to export probe results CSV."),
      title: L("CSV 导出失败", "CSV export failed"),
      tone: "failed",
    });
    showToast(error instanceof Error ? error.message : L("CSV 导出失败", "CSV export failed"), "error");
  } finally {
    csvExporting.value = false;
  }
}
