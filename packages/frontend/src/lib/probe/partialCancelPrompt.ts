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
    const summaryPrefix = `已提前保留并整理 ${info.resultCount} 条第三阶段下载测速结果${info.exportPath ? `（已导出至 ${info.exportPath}）` : ""}。`;

    if (hasDns && hasGithub) {
      const decision = await deps.requestChoice({
        cancelText: "暂不推送",
        confirmText: "推送到 DNS",
        message: `${summaryPrefix}是否立即将部分结果推送到已启用的 DNS 平台或上传到 GitHub？`,
        secondaryText: "上传到 GitHub",
        title: "提前终止并推送结果",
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
        cancelText: "暂不推送",
        confirmText: "推送到 DNS",
        message: `${summaryPrefix}是否立即推送到已启用的 DNS 平台？`,
        title: "提前终止并推送结果",
        tone: "primary",
      });
      if (confirmed) {
        await deps.pushDNS();
      }
      return;
    }

    if (hasGithub) {
      const confirmed = await deps.requestConfirm({
        cancelText: "暂不推送",
        confirmText: "上传到 GitHub",
        message: `${summaryPrefix}是否立即上传到 GitHub 仓库？`,
        title: "提前终止并上传结果",
        tone: "primary",
      });
      if (confirmed) {
        await deps.exportGitHub();
      }
      return;
    }

    if (!info.exportPath) {
      const confirmed = await deps.requestConfirm({
        cancelText: "暂不导出",
        confirmText: "导出 CSV",
        message: `${summaryPrefix}是否立即导出 CSV 文件？`,
        title: "提前导出阶段测速结果",
        tone: "primary",
      });
      if (confirmed) {
        await deps.exportCSV();
      }
    }
  };
}
