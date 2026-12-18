import { afterEach, beforeEach, describe, expect, it } from "vitest";
import { appDialogState, requestChoice, requestConfirm, requestPrompt, resolveAppDialog, setAppDialogMounted } from "./useAppDialog";

describe("useAppDialog", () => {
  beforeEach(() => {
    setAppDialogMounted(true);
  });

  afterEach(() => {
    setAppDialogMounted(false);
  });

  it("requestChoice 按队列展示并精确返回 confirm / secondary / cancel / dismiss", async () => {
    const first = requestChoice({ confirmText: "主选", message: "请选择", secondaryText: "次选", cancelText: "取消", title: "第一条" });
    const second = requestChoice({ message: "第二条", title: "第二条" });

    expect(appDialogState.open).toBe(true);
    expect(appDialogState.kind).toBe("choice");
    expect(appDialogState.title).toBe("第一条");

    resolveAppDialog("secondary");
    await expect(first).resolves.toBe("secondary");

    expect(appDialogState.open).toBe(true);
    expect(appDialogState.title).toBe("第二条");

    resolveAppDialog("dismiss");
    await expect(second).resolves.toBe("dismiss");
    expect(appDialogState.open).toBe(false);
  });

  it("支持 requestConfirm 与 requestPrompt 输入传值及取消返回 null", async () => {
    const confirmPromise = requestConfirm({ message: "确认删除？", tone: "danger" });
    expect(appDialogState.tone).toBe("danger");
    resolveAppDialog(true);
    await expect(confirmPromise).resolves.toBe(true);

    const promptPromise = requestPrompt({ defaultValue: "CFST1:abc", title: "导入口令" });
    expect(appDialogState.inputValue).toBe("CFST1:abc");
    appDialogState.inputValue = "CFST1:edited";
    resolveAppDialog(true);
    await expect(promptPromise).resolves.toBe("CFST1:edited");

    const canceledPrompt = requestPrompt({ title: "再次输入" });
    resolveAppDialog(false);
    await expect(canceledPrompt).resolves.toBeNull();
  });

  it("queued prompt keeps defaultValue separate from placeholder", async () => {
    const first = requestChoice({ message: "先关闭", title: "第一条" });
    const second = requestPrompt({ defaultValue: "default-token", placeholder: "输入口令", title: "第二条" });

    resolveAppDialog("confirm");
    await expect(first).resolves.toBe("confirm");
    expect(appDialogState.kind).toBe("prompt");
    expect(appDialogState.inputValue).toBe("default-token");
    expect(appDialogState.placeholder).toBe("输入口令");

    resolveAppDialog(true);
    await expect(second).resolves.toBe("default-token");
  });
  it("宿主卸载时以安全默认值结束挂起弹窗并清空队列", async () => {
    const pendingChoice = requestChoice({ message: "挂起选择" });
    const queuedConfirm = requestConfirm({ message: "挂起确认" });

    setAppDialogMounted(false);
    await expect(pendingChoice).resolves.toBe("dismiss");
    await expect(queuedConfirm).resolves.toBe(false);
    expect(appDialogState.open).toBe(false);
  });
});
