// GitHub 导出与连通性测试（结果页快捷推送）。
import type { Ref } from "vue";
import { exportResultsToGitHub, normalizeConfigSnapshot, testGitHubExport, type ProbeResult, type TaskTone } from "../../bridge";
import type { SettingsForm } from "../../config/settingsForm";
import { asBoolean, asRecord, asString, nonNegativeCount } from "../../app/valueCoerce";
import type { ToastTone, ViewName } from "../../app/types";
import type { buildConfigSnapshot as buildConfigSnapshotFrom } from "../../config/snapshotBuild";
import { L } from "../../i18n";

export interface GithubExportOptions {
  settings: SettingsForm;
  task: { exportPath: string; taskId: string };
  buildConfigSnapshot: () => ReturnType<typeof buildConfigSnapshotFrom>;
  currentVisibleResultRows: () => ProbeResult[];
  navigateTo: (view: ViewName) => void;
  appendLog: (event: string, payload: unknown) => void;
  showToast: (message: string, tone?: ToastTone) => void;
  setStatus: (next: { title: string; detail: string; tone: TaskTone }) => void;
  pushActivity: (title: string, detail: string) => void;
  resultGitHubTopN: Ref<number>;
  githubTesting: Ref<boolean>;
  githubExporting: Ref<boolean>;
  isConfigClean?: () => boolean;
  syncSavedSnapshotSignature?: () => void;
}

export async function testGitHubExportSettings(options: GithubExportOptions) {
  const { buildConfigSnapshot, appendLog, showToast, pushActivity, githubTesting } = options;
  if (githubTesting.value) {
    return;
  }
  githubTesting.value = true;
  try {
    const result = await testGitHubExport({ config: buildConfigSnapshot() });
    appendLog("bridge.test_github_export", result);
    showToast(result.message || (result.ok ? L("GitHub 仓库访问可用", "GitHub repository access is ready") : L("GitHub 导出测试失败", "GitHub export test failed")), result.ok ? "success" : "error");
    if (!result.ok) {
      pushActivity(L("GitHub 导出测试失败", "GitHub export test failed"), result.message || L("请检查 owner、repo、branch 与 PAT 权限。", "Check owner, repo, branch, and PAT permissions."));
      return;
    }
    pushActivity(L("GitHub 导出测试通过", "GitHub export test passed"), result.message || L("目标仓库 Contents 权限可用。", "Target repository Contents permission verified."));
  } catch (error) {
    showToast(error instanceof Error ? error.message : L("GitHub 导出测试失败", "GitHub export test failed"), "error");
  } finally {
    githubTesting.value = false;
  }
}

export interface GithubExportRunOptions {
  useSettingsConfig?: boolean;
}

export async function exportCurrentResultsToGitHub(options: GithubExportOptions, runOptions?: GithubExportRunOptions) {
  const { settings, task, buildConfigSnapshot, currentVisibleResultRows, navigateTo, appendLog, showToast, setStatus, pushActivity, resultGitHubTopN, githubExporting } = options;
  if (githubExporting.value) {
    return;
  }
  const useSettingsConfig = Boolean(runOptions?.useSettingsConfig);
  const visibleRows = currentVisibleResultRows();
  if (visibleRows.length === 0) {
    void navigateTo("results");
    showToast(L("没有可导出的测速结果", "No probe results to export"), "error");
    return;
  }

  const githubTopN = useSettingsConfig ? nonNegativeCount(settings.uploadGitHubTopN, 0) : nonNegativeCount(resultGitHubTopN.value, 0);

  githubExporting.value = true;
  try {
    const config = normalizeConfigSnapshot(buildConfigSnapshot());
    config.github.top_n = githubTopN;
    config.upload.github.top_n = githubTopN;
    const result = await exportResultsToGitHub({
      config,
      export_path: task.exportPath,
      notification_trigger: "manual_push",
      results: visibleRows,
      task_id: task.taskId,
    });
    const data = asRecord(result.data);
    appendLog("bridge.export_results_github", result);
    if (!result.ok) {
      setStatus({
        detail: result.message || L("导出到 GitHub 失败。", "Failed to export to GitHub."),
        title: L("GitHub 导出失败", "GitHub export failed"),
        tone: "failed",
      });
      pushActivity(L("GitHub 导出失败", "GitHub export failed"), result.message || L("未能写入目标仓库。", "Could not write to target repository."));
      showToast(L("GitHub 导出失败", "GitHub export failed"), "error");
      return;
    }

    const wasClean = Boolean(options.isConfigClean?.());
    settings.githubLastExportAt = asString(data.exported_at || data.exportedAt).trim() || new Date().toISOString();
    if (wasClean) {
      options.syncSavedSnapshotSignature?.();
    }
    const halfSuccess = asBoolean(data.half_success || data.halfSuccess, false);
    const targetPath = asString(data.path).trim();
    const htmlURL = asString(data.html_url || data.htmlURL).trim();
    const title = halfSuccess ? L("GitHub 导出半成功", "GitHub export partial success") : L("GitHub 导出完成", "GitHub export completed");
    setStatus({
      detail: targetPath ? L(`已写入 GitHub：${targetPath}`, `Written to GitHub: ${targetPath}`) : result.message || L("测速结果已导出到 GitHub。", "Probe results exported to GitHub."),
      title,
      tone: halfSuccess ? "partial" : "completed",
    });
    pushActivity(title, htmlURL || targetPath || result.message || L("测速结果 CSV 已写入目标仓库。", "Probe results CSV written to target repository."));
    showToast(halfSuccess ? L("已导出到 GitHub（低于目标数量）", "Exported to GitHub (below target count)") : L("已导出到 GitHub", "Exported to GitHub"), halfSuccess ? "info" : "success");
  } finally {
    githubExporting.value = false;
  }
}
