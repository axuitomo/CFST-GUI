import { L } from "../i18n";

// 手动提前截止第三阶段后：去重对账，并按当前配置的推送能力询问导出 CSV / 推送 DNS / 上传 GitHub。
export type PartialCancelChoiceResult = "cancel" | "confirm" | "dismiss" | "secondary";

export interface PartialCancelPromptDeps {
  reconcileTaskData: (taskID: string, options?: { switchToResultsOnData?: boolean }) => Promise<void>;
  hasEnabledDNSProviders: () => boolean;
  hasGitHubUploadConfigured: () => boolean;
  requestChoice: (options: { cancelText?: string; confirmText?: string; message: string; secondaryText?: string; title?: string; tone?: "danger" | "primary" | "warning" }) => Promise<PartialCancelChoiceResult>;
  requestConfirm: (options: { cancelText?: string; confirmText?: string; message: string; title?: string; tone?: "danger" | "primary" | "warning" }) => Promise<boolean>;
  pushDNS: () => Promise<unknown>;
  exportGitHub: () => Promise<unknown>;
  exportCSV: () => Promise<unknown>;
}

export interface CancelledPartialResultsInfo {
  exportPath: string;
  payload: Record<string, unknown>;
  reconcilePromise?: Promise<void>;
  resultCount: number;
  taskId: string;
}

export function createPartialCancelPushHandler(deps: PartialCancelPromptDeps) {
  const handledTaskIds = new Set<string>();

  return async function handleCancelledWithPartialResults(info: CancelledPartialResultsInfo) {
    const dedupKey = info.taskId || `cancelled-${info.resultCount}`;
    if (handledTaskIds.has(dedupKey)) {
      return;
    }
    handledTaskIds.add(dedupKey);
    await (info.reconcilePromise ?? deps.reconcileTaskData(info.taskId, { switchToResultsOnData: true }));
    const hasDns = deps.hasEnabledDNSProviders();
    const hasGithub = deps.hasGitHubUploadConfigured();
    const summaryPrefix = L(`已提前保留并整理 ${info.resultCount} 条第三阶段下载测速结果${info.exportPath ? `（已导出至 ${info.exportPath}）` : ""}。`, `Kept and organized ${info.resultCount} Stage 3 download result(s)${info.exportPath ? ` (exported to ${info.exportPath})` : ""}. `);

    if (hasDns && hasGithub) {
      const decision = await deps.requestChoice({
        cancelText: L("暂不推送", "Skip"),
        confirmText: L("推送到 DNS", "Push to DNS"),
        message: L(`${summaryPrefix}是否立即将部分结果推送到已启用的 DNS 平台或上传到 GitHub？`, `${summaryPrefix}Push partial results to enabled DNS providers or upload to GitHub now?`),
        secondaryText: L("上传到 GitHub", "Upload to GitHub"),
        title: L("提前终止并推送结果", "Stopped Early — Push Results?"),
        tone: "primary",
      });
      if (decision === "confirm") {
        await deps.pushDNS();
      } else if (decision === "secondary") {
        await deps.exportGitHub();
      }
      return;
    }

    if (hasDns) {
      const confirmed = await deps.requestConfirm({
        cancelText: L("暂不推送", "Skip"),
        confirmText: L("推送到 DNS", "Push to DNS"),
        message: L(`${summaryPrefix}是否立即推送到已启用的 DNS 平台？`, `${summaryPrefix}Push to enabled DNS providers now?`),
        title: L("提前终止并推送结果", "Stopped Early — Push Results?"),
        tone: "primary",
      });
      if (confirmed) {
        await deps.pushDNS();
      }
      return;
    }

    if (hasGithub) {
      const confirmed = await deps.requestConfirm({
        cancelText: L("暂不推送", "Skip"),
        confirmText: L("上传到 GitHub", "Upload to GitHub"),
        message: L(`${summaryPrefix}是否立即上传到 GitHub 仓库？`, `${summaryPrefix}Upload to GitHub repository now?`),
        title: L("提前终止并上传结果", "Stopped Early — Upload Results?"),
        tone: "primary",
      });
      if (confirmed) {
        await deps.exportGitHub();
      }
      return;
    }

    if (!info.exportPath) {
      const confirmed = await deps.requestConfirm({
        cancelText: L("暂不导出", "Skip"),
        confirmText: L("导出 CSV", "Export CSV"),
        message: L(`${summaryPrefix}是否立即导出 CSV 文件？`, `${summaryPrefix}Export results to CSV now?`),
        title: L("提前导出阶段测速结果", "Export Partial Results?"),
        tone: "primary",
      });
      if (confirmed) {
        await deps.exportCSV();
      }
    }
  };
}
