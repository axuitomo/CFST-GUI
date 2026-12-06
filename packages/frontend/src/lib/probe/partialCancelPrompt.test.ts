import { describe, expect, it, vi } from "vitest";
import { createPartialCancelPushHandler, type PartialCancelChoiceResult, type PartialCancelPromptDeps } from "./partialCancelPrompt";

function makeDeps(overrides: Partial<PartialCancelPromptDeps> = {}) {
  const deps: PartialCancelPromptDeps = {
    reconcileTaskData: vi.fn(async () => {}),
    hasEnabledDNSProviders: () => false,
    hasGitHubUploadConfigured: () => false,
    requestChoice: vi.fn(async (): Promise<PartialCancelChoiceResult> => "dismiss"),
    requestConfirm: vi.fn(async () => false),
    pushDNS: vi.fn(async () => {}),
    exportGitHub: vi.fn(async () => {}),
    exportCSV: vi.fn(async () => {}),
    ...overrides,
  };
  return deps;
}

const sampleInfo = { exportPath: "C:/out/partial.csv", payload: {}, resultCount: 3, taskId: "task-cancel-1" };

describe("createPartialCancelPushHandler", () => {
  it("去重同一任务提前截止回调并切换结果页对账", async () => {
    const deps = makeDeps({ hasEnabledDNSProviders: () => true, requestConfirm: vi.fn(async () => false) });
    const handler = createPartialCancelPushHandler(deps);
    await handler(sampleInfo);
    await handler(sampleInfo);
    expect(deps.reconcileTaskData).toHaveBeenCalledTimes(1);
    expect(deps.reconcileTaskData).toHaveBeenCalledWith("task-cancel-1", { switchToResultsOnData: true });
    expect(deps.requestConfirm).toHaveBeenCalledTimes(1);
  });

  it("同时配置 DNS 与 GitHub 时提供三选一，分别触发推送、上传或取消", async () => {
    const requestChoice = vi.fn<() => Promise<PartialCancelChoiceResult>>().mockResolvedValueOnce("confirm").mockResolvedValueOnce("secondary").mockResolvedValueOnce("dismiss");
    const deps = makeDeps({
      hasEnabledDNSProviders: () => true,
      hasGitHubUploadConfigured: () => true,
      requestChoice,
    });
    const handler = createPartialCancelPushHandler(deps);

    await handler({ ...sampleInfo, taskId: "t-dns" });
    expect(deps.pushDNS).toHaveBeenCalledTimes(1);
    expect(deps.exportGitHub).not.toHaveBeenCalled();

    await handler({ ...sampleInfo, taskId: "t-gh" });
    expect(deps.exportGitHub).toHaveBeenCalledTimes(1);

    await handler({ ...sampleInfo, taskId: "t-dismiss" });
    expect(deps.pushDNS).toHaveBeenCalledTimes(1);
    expect(deps.exportGitHub).toHaveBeenCalledTimes(1);
  });

  it("复用已有 reconcilePromise 时不重复触发 reconcileTaskData 且等待其完成后再弹窗", async () => {
    let releaseReconcile: () => void = () => {};
    const reconcilePromise = new Promise<void>((resolve) => {
      releaseReconcile = resolve;
    });
    const deps = makeDeps({ hasEnabledDNSProviders: () => true, requestConfirm: vi.fn(async () => true) });
    const handler = createPartialCancelPushHandler(deps);
    const pending = handler({ ...sampleInfo, reconcilePromise, taskId: "task-reuse-reconcile" });

    await Promise.resolve();
    expect(deps.reconcileTaskData).not.toHaveBeenCalled();
    expect(deps.requestConfirm).not.toHaveBeenCalled();

    releaseReconcile();
    await pending;
    expect(deps.requestConfirm).toHaveBeenCalledTimes(1);
    expect(deps.pushDNS).toHaveBeenCalledTimes(1);
  });

  it("仅配置 GitHub 或均未配置且未自动落盘时分别询问上传或导出 CSV", async () => {
    const ghDeps = makeDeps({ hasGitHubUploadConfigured: () => true, requestConfirm: vi.fn(async () => true) });
    await createPartialCancelPushHandler(ghDeps)(sampleInfo);
    expect(ghDeps.exportGitHub).toHaveBeenCalledTimes(1);

    const csvDeps = makeDeps({ requestConfirm: vi.fn(async () => true) });
    await createPartialCancelPushHandler(csvDeps)({ ...sampleInfo, exportPath: "" });
    expect(csvDeps.exportCSV).toHaveBeenCalledTimes(1);

    const alreadyExportedDeps = makeDeps({ requestConfirm: vi.fn(async () => true) });
    await createPartialCancelPushHandler(alreadyExportedDeps)(sampleInfo);
    expect(alreadyExportedDeps.requestConfirm).not.toHaveBeenCalled();
    expect(alreadyExportedDeps.exportCSV).not.toHaveBeenCalled();
  });
});
