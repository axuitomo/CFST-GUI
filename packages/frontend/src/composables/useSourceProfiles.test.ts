// useSourceProfiles 行为锁定：档案应用/签名/更新期变更保护/切换守卫。
import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";
import { ref } from "vue";
import { useSourceProfiles, type SourceProfilesDeps } from "./useSourceProfiles";
import type { SourceDraft } from "./useSources";
import type { SourceGroupIPMode } from "../lib/sources/groups";
import type { ColoFilterMode } from "../lib/bridge";

const { bridge, dialog } = vi.hoisted(() => ({
  bridge: {
    deleteSourceProfile: vi.fn(),
    saveSourceProfile: vi.fn(),
    switchSourceProfile: vi.fn(),
    updateCurrentSourceProfile: vi.fn(),
  },
  dialog: {
    requestConfirm: vi.fn(async () => true),
    requestPrompt: vi.fn(async () => null),
  },
}));
vi.mock("../lib/bridge", async (importOriginal) => {
  const actual = await importOriginal<typeof import("../lib/bridge")>();
  return { ...actual, ...bridge };
});
vi.mock("./useAppDialog", () => dialog);

const STORE = {
  active_profile_id: "p1",
  items: [
    {
      id: "p1",
      name: "组一",
      ip_mode: "mcis",
      colo_filter: "LAX",
      colo_filter_mode: "deny",
      sources: [{ id: "s1", kind: "url", url: "https://a.example", enabled: true, name: "A", content: "", path: "", colo_filter: "", colo_filter_mode: "allow", ip_mode: "mcis", ip_limit: -1, last_fetched_at: "", last_fetched_count: 0, status_text: " " }],
      created_at: "",
      updated_at: "",
    },
  ],
  schema_version: "1",
  updated_at: "",
};

function makeDeps(overrides: Partial<SourceProfilesDeps> = {}) {
  const sources = ref<SourceDraft[]>([]);
  const sourceGroupIPMode = ref<SourceGroupIPMode>("traverse");
  const sourceGroupColoFilter = ref("");
  const sourceGroupColoFilterMode = ref<ColoFilterMode | "">("allow");
  const configPath = ref("");
  const logs: string[] = [];
  const toasts: Array<{ message: string; tone?: string }> = [];
  const baselines: string[] = [];
  const deps: SourceProfilesDeps = {
    sources,
    sourceGroupIPMode,
    sourceGroupColoFilter,
    sourceGroupColoFilterMode,
    sourcePayloads: () => [],
    currentSourceSignature: () => "sig",
    sourcePageHasUnsavedChanges: () => false,
    autoSaveSourcePage: vi.fn(async () => true),
    selectedView: () => "sources",
    configPath,
    appendLog: (event) => logs.push(event),
    showToast: (message, tone) => toasts.push({ message, tone }),
    setLastSavedSourceProfileSignature: (sig) => baselines.push(sig),
    ...overrides,
  };
  return { deps, sources, sourceGroupIPMode, sourceGroupColoFilter, sourceGroupColoFilterMode, configPath, logs, toasts, baselines };
}

beforeEach(() => {
  for (const fn of Object.values(bridge)) fn.mockReset();
  vi.stubGlobal("window", { confirm: vi.fn(() => true) });
});
afterEach(() => {
  vi.unstubAllGlobals();
});

describe("applySourceProfileStore", () => {
  it("mirrors active profile colo settings into group refs", () => {
    const { deps, sourceGroupColoFilter, sourceGroupColoFilterMode } = makeDeps();
    const api = useSourceProfiles(deps);
    api.applySourceProfileStore(STORE);
    expect(api.sourceProfiles.value.active_profile_id).toBe("p1");
    expect(sourceGroupColoFilter.value).toBe("LAX");
    expect(sourceGroupColoFilterMode.value).toBe("deny");
    api.applySourceProfileStore({ active_profile_id: "missing", items: [] });
    expect(sourceGroupColoFilter.value).toBe("");
    expect(sourceGroupColoFilterMode.value).toBe("allow");
  });

  it("can keep the group colo refs while a stale store is applied", () => {
    const { deps, sourceGroupColoFilter, sourceGroupColoFilterMode } = makeDeps();
    const api = useSourceProfiles(deps);
    sourceGroupColoFilter.value = "HKG";
    sourceGroupColoFilterMode.value = "deny";
    api.applySourceProfileStore(STORE, { keepGroupColoFilter: true });
    // 输入组列表照返回值更新,但组级筛选保留内存里的新值(输入组写入可能还没完成)。
    expect(api.sourceProfiles.value.active_profile_id).toBe("p1");
    expect(sourceGroupColoFilter.value).toBe("HKG");
    expect(sourceGroupColoFilterMode.value).toBe("deny");
  });

  it("activeSourceProfileSourceSignature normalizes status_text", () => {
    const { deps } = makeDeps();
    const api = useSourceProfiles(deps);
    api.applySourceProfileStore(STORE);
    const sig = api.activeSourceProfileSourceSignature();
    expect(sig).toContain('"status_text":""');
    expect(sig).toContain('"ip_mode":"mcis"');
  });
});

describe("updateActiveSourceProfile", () => {
  it("replaces sources from response and records baseline on success", async () => {
    bridge.updateCurrentSourceProfile.mockResolvedValue({ ok: true, data: { source_profiles: STORE, sources: STORE.items[0].sources }, message: "" });
    const { deps, sources, toasts, baselines } = makeDeps();
    const api = useSourceProfiles(deps);
    api.applySourceProfileStore(STORE);
    const ok = await api.updateActiveSourceProfile();
    expect(ok).toBe(true);
    expect(sources.value).toHaveLength(1);
    expect(sources.value[0].status_text).toBe(" ");
    expect(baselines).toHaveLength(1);
    expect(toasts[toasts.length - 1]).toEqual({ message: "输入组已更新并保存", tone: "success" });
  });

  it("preserves latest colo filter when sources changed during save", async () => {
    bridge.updateCurrentSourceProfile.mockResolvedValue({ ok: true, data: { source_profiles: STORE, sources: STORE.items[0].sources }, message: "" });
    let call = 0;
    const { deps, sourceGroupColoFilter, sourceGroupColoFilterMode, sources } = makeDeps({
      currentSourceSignature: () => (call++ === 0 ? "before" : "after"),
    });
    const api = useSourceProfiles(deps);
    api.applySourceProfileStore(STORE);
    sourceGroupColoFilter.value = "SJC";
    sourceGroupColoFilterMode.value = "allow";
    const ok = await api.updateActiveSourceProfile();
    expect(ok).toBe(true);
    expect(sourceGroupColoFilter.value).toBe("SJC");
    expect(sourceGroupColoFilterMode.value).toBe("allow");
    expect(sources.value).toHaveLength(0);
  });

  it("quiet variant logs failure instead of toasting", async () => {
    bridge.updateCurrentSourceProfile.mockResolvedValue({ ok: false, message: "后端拒绝" });
    const { deps, logs, toasts } = makeDeps();
    const api = useSourceProfiles(deps);
    const ok = await api.updateActiveSourceProfileQuietly();
    expect(ok).toBe(false);
    expect(logs).toContain("source.profile_quiet_save.failed");
    expect(toasts).toHaveLength(0);
  });
});

describe("switch / remove guards", () => {
  it("switch cancels when auto-save fails on unsaved sources page", async () => {
    const { deps, toasts } = makeDeps({
      sourcePageHasUnsavedChanges: () => true,
      autoSaveSourcePage: vi.fn(async () => false),
    });
    const api = useSourceProfiles(deps);
    await api.switchToSourceProfile("p2");
    expect(bridge.switchSourceProfile).not.toHaveBeenCalled();
    expect(toasts[toasts.length - 1]).toEqual({ message: "输入源保存失败，已取消切换", tone: "error" });
  });

  it("switch applies store, sources, baselines and config path on success", async () => {
    bridge.switchSourceProfile.mockResolvedValue({ ok: true, data: { source_profiles: STORE, sources: STORE.items[0].sources, config_snapshot: {}, configPath: "/new/config.json" }, message: "" });
    const markSourceSaveBaselines = vi.fn();
    const syncSavedSnapshotSignature = vi.fn();
    const { deps, sources, sourceGroupIPMode, configPath } = makeDeps({ markSourceSaveBaselines, syncSavedSnapshotSignature });
    const api = useSourceProfiles(deps);
    await api.switchToSourceProfile("p1");
    expect(sources.value).toHaveLength(1);
    expect(sourceGroupIPMode.value).toBe("mcis");
    expect(configPath.value).toBe("/new/config.json");
    expect(markSourceSaveBaselines).toHaveBeenCalledTimes(1);
    expect(syncSavedSnapshotSignature).toHaveBeenCalledTimes(1);
  });

  it("switch falls back to activeProfile.sources when response omits data.sources", async () => {
    bridge.switchSourceProfile.mockResolvedValue({ ok: true, data: { source_profiles: STORE }, message: "" });
    const { deps, sources } = makeDeps();
    const api = useSourceProfiles(deps);
    await api.switchToSourceProfile("p1");
    expect(sources.value.map((s) => s.id)).toEqual(["s1"]);
  });

  it("respects confirm callback before deleting", async () => {
    const confirm = vi.fn(async () => false);
    const { deps } = makeDeps({ confirm });
    const api = useSourceProfiles(deps);
    await api.removeSourceProfile("p1");
    expect(confirm).toHaveBeenCalledTimes(1);
    expect(bridge.deleteSourceProfile).not.toHaveBeenCalled();
  });

  it("drops stale profile update response after switchToSourceProfile", async () => {
    let resolveUpdate!: (value: unknown) => void;
    bridge.updateCurrentSourceProfile.mockReturnValue(
      new Promise((resolve) => {
        resolveUpdate = resolve;
      }),
    );
    const switchedStore = {
      ...STORE,
      active_profile_id: "p2",
      items: [
        ...STORE.items,
        {
          id: "p2",
          name: "组二",
          ip_mode: "traverse",
          colo_filter: "",
          colo_filter_mode: "allow",
          sources: [{ id: "s2", kind: "inline", content: "1.0.0.1", enabled: true, name: "B", path: "", url: "", colo_filter: "", colo_filter_mode: "allow", ip_mode: "traverse", ip_limit: -1, last_fetched_at: "", last_fetched_count: 0, status_text: "" }],
          created_at: "",
          updated_at: "",
        },
      ],
    };
    bridge.switchSourceProfile.mockResolvedValue({
      ok: true,
      data: { source_profiles: switchedStore, sources: switchedStore.items[1].sources },
      message: "",
    });
    const cancelScheduledSourceAutoSave = vi.fn();
    const { deps, sources } = makeDeps({ cancelScheduledSourceAutoSave });
    const api = useSourceProfiles(deps);
    api.applySourceProfileStore(STORE);

    const quietSave = api.updateActiveSourceProfileQuietly();
    const switchCall = api.switchToSourceProfile("p2");
    resolveUpdate({ ok: true, data: { source_profiles: STORE, sources: STORE.items[0].sources }, message: "" });
    await Promise.all([quietSave, switchCall]);

    expect(cancelScheduledSourceAutoSave).toHaveBeenCalled();
    expect(api.sourceProfiles.value.active_profile_id).toBe("p2");
    expect(sources.value.map((s) => s.id)).toEqual(["s2"]);
  });
});

describe("share / import source groups", () => {
  it("shareSourceProfile copies token to clipboard or falls back to prompt dialog", async () => {
    const writeText = vi.fn(async () => {});
    vi.stubGlobal("navigator", { clipboard: { writeText } });
    const { deps, sources, sourceGroupIPMode, sourceGroupColoFilter, sourceGroupColoFilterMode, toasts } = makeDeps({
      sourcePayloads: () => [{ ...STORE.items[0].sources[0], colo_filter_mode: "deny" as const, ip_mode: "mcis" as const, kind: "inline" as const, url: "", content: "1.1.1.1" }],
    });
    const api = useSourceProfiles(deps);
    api.applySourceProfileStore(STORE);
    sourceGroupIPMode.value = "mcis";
    sourceGroupColoFilter.value = "HKG";
    sourceGroupColoFilterMode.value = "deny";
    sources.value = [{ ...STORE.items[0].sources[0], colo_filter_mode: "deny" as const, ip_mode: "mcis" as const, kind: "inline" as const, url: "", content: "1.1.1.1" }];

    const token = await api.shareSourceProfile();
    expect(token.startsWith("CFST1:")).toBe(true);
    expect(writeText).toHaveBeenCalledWith(token);
    expect(toasts[toasts.length - 1].tone).toBe("success");
    expect(dialog.requestPrompt).toHaveBeenCalledWith(expect.objectContaining({ defaultValue: token }));

    writeText.mockRejectedValueOnce(new Error("clipboard blocked"));
    const fallbackToken = await api.shareSourceProfile();
    expect(fallbackToken.startsWith("CFST1:")).toBe(true);
    expect(toasts[toasts.length - 1].tone).toBe("info");
    expect(dialog.requestPrompt).toHaveBeenCalledWith(expect.objectContaining({ defaultValue: fallbackToken }));

    const emptyRes = await api.shareSourceProfile("missing-profile");
    expect(emptyRes).toBe("");
    expect(toasts[toasts.length - 1].tone).toBe("error");
  });

  it("importSharedSourceGroup creates a uniquely named new profile, switches to it, and marks baselines", async () => {
    const writeText = vi.fn(async () => {});
    vi.stubGlobal("navigator", { clipboard: { writeText } });
    const markSourceSaveBaselines = vi.fn();
    const { deps, sources, toasts } = makeDeps({
      markSourceSaveBaselines,
      sourcePayloads: () => [{ ...STORE.items[0].sources[0], colo_filter_mode: "deny" as const, ip_mode: "mcis" as const, kind: "inline" as const, url: "", content: "1.1.1.1" }],
    });
    const api = useSourceProfiles(deps);
    api.applySourceProfileStore(STORE);

    const token = await api.shareSourceProfile();
    const importedStore = {
      ...STORE,
      active_profile_id: "p-imported",
      items: [
        ...STORE.items,
        {
          id: "p-imported",
          name: "组一 (2)",
          ip_mode: "mcis",
          colo_filter: "LAX",
          colo_filter_mode: "deny",
          sources: [{ ...STORE.items[0].sources[0], id: "s-imp", kind: "inline", url: "", content: "1.1.1.1" }],
          created_at: "",
          updated_at: "",
        },
      ],
    };
    bridge.saveSourceProfile.mockResolvedValue({ ok: true, data: importedStore, message: "" });

    const ok = await api.importSharedSourceGroup(token);
    expect(ok).toBe(true);
    expect(bridge.saveSourceProfile).toHaveBeenCalledWith(expect.objectContaining({ set_active: true, name: "组一 (2)" }));
    expect(api.sourceProfiles.value.active_profile_id).toBe("p-imported");
    expect(sources.value[0].kind).toBe("inline");
    expect(markSourceSaveBaselines).toHaveBeenCalled();
    expect(toasts[toasts.length - 1]).toEqual({ message: "已导入输入组“组一 (2)”并切换", tone: "success" });

    await expect(api.importSharedSourceGroup("invalid-token")).resolves.toBe(false);
    expect(toasts[toasts.length - 1].tone).toBe("error");
  });
});
