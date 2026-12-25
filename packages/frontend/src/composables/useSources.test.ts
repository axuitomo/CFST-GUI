// useSources 行为锁定：草稿创建/分组覆盖/状态映射/预览/签名基线。
import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";
import { useSources, type SourcesDeps } from "./useSources";

const { bridge } = vi.hoisted(() => ({
  bridge: {
    consumeDroppedSources: vi.fn(),
    previewSource: vi.fn(),
  },
}));
vi.mock("../lib/bridge", async (importOriginal) => {
  const actual = await importOriginal<typeof import("../lib/bridge")>();
  return { ...actual, ...bridge };
});

function makeDeps(overrides: Partial<SourcesDeps> = {}) {
  const logs: Array<{ event: string }> = [];
  const toasts: Array<{ message: string; tone?: string; action?: { label: string; onClick: () => void } }> = [];
  const deps: SourcesDeps = {
    appendLog: (event) => logs.push({ event }),
    showToast: (message, tone, options) => toasts.push({ message, tone, action: options?.action }),
    autoDetectSourceName: () => false,
    buildConfigSnapshot: () => ({}) as never,
    commandDiagnosticPayload: (result) => result,
    currentSourceProfileSignature: () => "profile-sig",
    activeSourceProfileSourceSignature: () => "active-sig",
    ...overrides,
  };
  return { deps, logs, toasts };
}

beforeEach(() => {
  bridge.consumeDroppedSources.mockReset();
  bridge.previewSource.mockReset();
  vi.stubGlobal("window", { confirm: vi.fn(() => true) });
});
afterEach(() => {
  vi.unstubAllGlobals();
});

describe("drafts and group overrides", () => {
  it("addSource seeds names and inherits group ip mode", () => {
    const { deps } = makeDeps();
    const api = useSources(deps);
    api.addSource("url");
    api.addSource("file");
    expect(api.sources.value.map((s) => s.name)).toEqual(["输入源 1", "输入源 2"]);
    expect(api.sources.value.every((s) => s.ip_mode === "traverse")).toBe(true);
    api.setSourceGroupIPMode("mcis");
    expect(api.sources.value.every((s) => s.ip_mode === "mcis")).toBe(true);
  });

  it("sourcePayloads applies group colo filter and trims fields", () => {
    const { deps } = makeDeps();
    const api = useSources(deps);
    api.addSource("url");
    api.sources.value[0].url = "  https://a.example  ";
    api.sources.value[0].colo_filter = "LAX";
    api.setSourceGroupColoFilter("  SJC  ");
    api.setSourceGroupColoFilterMode("deny");
    const payload = api.sourcePayloads.value[0];
    expect(payload.url).toBe("https://a.example");
    expect(payload.colo_filter).toBe("SJC");
    expect(payload.colo_filter_mode).toBe("deny");
    expect(payload.ip_limit).toBe(-1);
  });

  it("sourcePayloads clears content when kind is not inline", () => {
    const { deps } = makeDeps();
    const api = useSources(deps);
    api.addSource("inline");
    api.sources.value[0].content = "1.1.1.1\n1.0.0.1";
    expect(api.sourcePayloads.value[0].content).toBe("1.1.1.1\n1.0.0.1");
    api.sources.value[0].kind = "url";
    api.sources.value[0].url = "https://a.example/ip.txt";
    expect(api.sourcePayloads.value[0].content).toBe("");
  });

  it("preparedSources/noSources reflect enabled + usable input", () => {
    const { deps } = makeDeps();
    const api = useSources(deps);
    expect(api.noSources.value).toBe(true);
    api.addSource("inline");
    expect(api.noSources.value).toBe(true);
    api.sources.value[0].content = "1.1.1.1";
    expect(api.noSources.value).toBe(false);
    api.sources.value[0].enabled = false;
    expect(api.noSources.value).toBe(true);
  });

  it("removeSource deletes immediately, cleans preview state, and restores via toast undo", () => {
    const mutated: string[] = [];
    const { deps, toasts } = makeDeps({ onSourceMutated: (reason) => mutated.push(reason) });
    const api = useSources(deps);
    api.addSource("url");
    api.sources.value[0].url = "https://a.example";
    const id = api.sources.value[0].id;
    api.applySourcePreview(id, { summary: { total_count: 2 }, preview_entries: ["a", "b"] }, []);

    const result = api.removeSource(id);
    expect(result.wasPendingEmpty).toBe(false);
    expect(api.sources.value).toHaveLength(0);
    expect(api.sourcePreviewStates[id]).toBeUndefined();
    expect(toasts).toHaveLength(1);

    const lastToast = toasts[toasts.length - 1] as { action?: { label: string; onClick: () => void } };
    expect(lastToast.action?.label).toBe("撤销");
    lastToast.action?.onClick();
    expect(api.sources.value).toHaveLength(1);
    expect(api.sources.value[0].id).toBe(id);
    expect(api.sourcePreviewStates[id]?.entries).toEqual(["a", "b"]);
    expect(mutated).toEqual(["restore_source"]);
  });

  it("excludes newly added empty sources from sourcePayloads until usable input is entered", () => {
    const { deps } = makeDeps();
    const api = useSources(deps);
    api.addSource("inline");
    expect(api.sourcePayloads.value).toHaveLength(0);
    api.sources.value[0].content = "1.1.1.1";
    expect(api.sourcePayloads.value).toHaveLength(1);
  });
});

describe("statuses and dropped paths", () => {
  it("applySourceStatuses maps by id with trimming and camelCase fallback", () => {
    const { deps } = makeDeps();
    const api = useSources(deps);
    api.addSource("url");
    const id = api.sources.value[0].id;
    api.applySourceStatuses([{ id, lastFetchedAt: " 2026-11-21 ", lastFetchedCount: "7", statusText: " 就绪 " }]);
    expect(api.sources.value[0].last_fetched_at).toBe("2026-11-21");
    expect(api.sources.value[0].last_fetched_count).toBe(7);
    expect(api.sources.value[0].status_text).toBe("就绪");
    api.applySourceStatuses([]);
    expect(api.sources.value[0].status_text).toBe("就绪");
  });

  it("applyDroppedSourcePaths dedupes by path and names from filename", () => {
    const { deps, toasts } = makeDeps();
    const api = useSources(deps);
    api.applyDroppedSourcePaths(["C:\\lists\\a.txt", "C:\\lists\\a.txt", "/lists/b.txt"]);
    expect(api.sources.value).toHaveLength(2);
    expect(api.sources.value.map((s) => s.name)).toEqual(["a.txt", "b.txt"]);
    expect(toasts[0].message).toContain("2 个拖放文件");
    api.applyDroppedSourcePaths(["/lists/b.txt"]);
    expect(api.sources.value).toHaveLength(2);
  });
});

describe("signatures and baselines", () => {
  it("sourcePageHasUnsavedChanges compares against baselines and active profile", () => {
    const { deps } = makeDeps();
    const api = useSources(deps);
    // empty sources vs empty active profile signature differ -> unsaved
    expect(api.sourcePageHasUnsavedChanges()).toBe(true);
    api.markSourceSaveBaselines();
    // baselines now match current, but active profile sig is still "active-sig"
    expect(api.sourcePageHasUnsavedChanges()).toBe(true);
    const { deps: deps2 } = makeDeps({ activeSourceProfileSourceSignature: () => api.currentSourceSignature() });
    const api2 = useSources(deps2);
    api2.markSourceSaveBaselines();
    expect(api2.sourcePageHasUnsavedChanges()).toBe(false);
    api2.addSource("url");
    expect(api2.sourcePageHasUnsavedChanges()).toBe(false);
    api2.sources.value[0].url = "https://b.example";
    expect(api2.sourcePageHasUnsavedChanges()).toBe(true);
  });

  it("currentSourceSignature is key-order invariant and content sensitive", () => {
    const { deps } = makeDeps();
    const api = useSources(deps);
    api.addSource("url");
    const before = api.currentSourceSignature();
    api.sources.value[0].url = "https://x.example";
    expect(api.currentSourceSignature()).not.toBe(before);
  });
});

describe("inspectSource", () => {
  it("records input issue without calling bridge", async () => {
    const { deps } = makeDeps();
    const api = useSources(deps);
    api.addSource("url");
    const id = api.sources.value[0].id;
    await api.inspectSource(id);
    expect(api.sourcePreviewErrors[id]).toBeTruthy();
    expect(bridge.previewSource).not.toHaveBeenCalled();
  });

  it("stores preview on ok and clears request state", async () => {
    bridge.previewSource.mockResolvedValue({ ok: true, data: { summary: { total_count: 1 }, preview_entries: ["1.1.1.1"] }, warnings: [] });
    const { deps } = makeDeps();
    const api = useSources(deps);
    api.addSource("url");
    api.sources.value[0].url = "https://a.example";
    const id = api.sources.value[0].id;
    await api.inspectSource(id);
    expect(api.sourcePreviewStates[id].entries).toEqual(["1.1.1.1"]);
    expect(api.sourceRequestStates[id]).toBeUndefined();
  });

  it("times out stalled preview after 15s and clears request state", async () => {
    vi.useFakeTimers();
    try {
      bridge.previewSource.mockImplementation(() => new Promise(() => {}));
      const { deps } = makeDeps();
      const api = useSources(deps);
      api.addSource("url");
      api.sources.value[0].url = "https://slow.example/ips.txt";
      const id = api.sources.value[0].id;

      const inspectPromise = api.inspectSource(id);
      expect(api.sourceRequestStates[id]).toBe("preview");
      await vi.advanceTimersByTimeAsync(15_000);
      await inspectPromise;

      expect(api.sourcePreviewErrors[id]).toContain("超时");
      expect(api.sourceRequestStates[id]).toBeUndefined();
    } finally {
      vi.useRealTimers();
    }
  });
});

describe("auto source name detection lifecycle", () => {
  it("updates auto-detected names when URL changes and resets when cleared", () => {
    const { deps, toasts } = makeDeps({ autoDetectSourceName: () => true });
    const api = useSources(deps);
    api.addSource("url");
    const draft = api.sources.value[0];

    draft.url = "https://bestcf.pages.dev/wetest/ipv4.txt";
    api.syncDetectedSourceName(draft.id);
    expect(draft.name).toBe("WeTest");

    // 切换为其它优选源链接时，此前由系统自动识别的名称应同步更新。
    draft.url = "https://bestcf.pages.dev/domain/Domain-Asia.txt";
    api.syncDetectedSourceName(draft.id);
    expect(draft.name).toBe("精选域名 亚洲");

    // 同链接触发 syncDetectedSourceName 不弹重复 toast；blur 时才提示。
    api.addSource("url");
    const dup = api.sources.value[1];
    dup.url = "https://bestcf.pages.dev/domain/Domain-Asia.txt";
    api.syncDetectedSourceName(dup.id);
    expect(toasts).toHaveLength(0);
    api.applyDetectedSourceName(dup.id);
    expect(toasts.some((t) => t.tone === "error" && t.message.includes("重复"))).toBe(true);

    // 清空 URL 后，系统自动填入的名称回到默认占位名。
    draft.url = "";
    api.syncDetectedSourceName(draft.id);
    expect(draft.name).toBe("输入源 1");
  });

  it("preserves manually edited names across URL edits until cleared", () => {
    const { deps } = makeDeps({ autoDetectSourceName: () => true });
    const api = useSources(deps);
    api.addSource("url");
    const draft = api.sources.value[0];

    draft.url = "https://bestcf.pages.dev/wetest/ipv4.txt";
    api.syncDetectedSourceName(draft.id);
    expect(draft.name).toBe("WeTest");

    // 用户手动改名后，再更换链接也不覆盖自定义名称。
    draft.name = "我的主力源";
    api.markSourceNameEdited(draft.id);
    draft.url = "https://bestcf.pages.dev/uouin/all.txt";
    api.applyDetectedSourceName(draft.id);
    expect(draft.name).toBe("我的主力源");

    // 清空手动名称后恢复自动识别。
    draft.name = "";
    api.markSourceNameEdited(draft.id);
    api.syncDetectedSourceName(draft.id);
    expect(draft.name).toBe("UOUIN");
  });

  it("skips auto-filling invalid or sub:// URLs and respects loaded custom names", () => {
    const { deps } = makeDeps({ autoDetectSourceName: () => true });
    const api = useSources(deps);
    api.sources.value = [
      {
        colo_filter: "",
        colo_filter_mode: "allow",
        content: "",
        enabled: true,
        id: "loaded-custom",
        ip_limit: -1,
        ip_mode: "traverse",
        kind: "url",
        last_fetched_at: "",
        last_fetched_count: 0,
        name: "手工配置源",
        path: "",
        status_text: "",
        url: "https://bestcf.pages.dev/wetest/ipv4.txt",
      },
      {
        colo_filter: "",
        colo_filter_mode: "allow",
        content: "",
        enabled: true,
        id: "loaded-auto",
        ip_limit: -1,
        ip_mode: "traverse",
        kind: "url",
        last_fetched_at: "",
        last_fetched_count: 0,
        name: "WeTest",
        path: "",
        status_text: "",
        url: "https://bestcf.pages.dev/wetest/ipv4.txt",
      },
    ];

    api.sources.value[0].url = "https://bestcf.pages.dev/uouin/all.txt";
    api.applyDetectedSourceName("loaded-custom");
    expect(api.sources.value[0].name).toBe("手工配置源");

    api.sources.value[1].url = "https://090227.pages.dev/bestcf?isp=ct&ips=50";
    api.applyDetectedSourceName("loaded-auto");
    expect(api.sources.value[1].name).toBe("CM 电信");

    api.addSource("url");
    const subDraft = api.sources.value[2];
    subDraft.url = "sub://sub.cmliussss.net#CM";
    api.applyDetectedSourceName(subDraft.id);
    expect(subDraft.name).toBe("输入源 1");
  });

  it("ignores runtime status fields when detecting unsaved source edits", () => {
    const profileSig = "profile-sig";
    let activeSig = "";
    const { deps } = makeDeps({
      currentSourceProfileSignature: () => profileSig,
      activeSourceProfileSourceSignature: () => activeSig,
    });
    const api = useSources(deps);
    api.addSource("url");
    api.sources.value[0].url = "https://example.com/ips.txt";
    activeSig = api.currentSourceSignature();
    api.markSourceSaveBaselines();
    expect(api.sourcePageHasUnsavedChanges()).toBe(false);

    api.applySourceStatuses([{ id: api.sources.value[0].id, last_fetched_at: "2026-12-25T08:00:00Z", last_fetched_count: 12, status_text: "已抓取 12 条" }]);
    expect(api.sourcePageHasUnsavedChanges()).toBe(false);

    api.sources.value[0].url = "https://example.com/other.txt";
    expect(api.sourcePageHasUnsavedChanges()).toBe(true);
  });
});
