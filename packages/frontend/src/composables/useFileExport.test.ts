import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";
import { ref } from "vue";

const mocks = vi.hoisted(() => ({
  selectPath: vi.fn(),
  importConfigArchive: vi.fn(),
  exportConfigArchive: vi.fn(),
  exportDebugLog: vi.fn(),
  exportDiagnosticPackage: vi.fn(),
  openLogDirectory: vi.fn(),
  openPath: vi.fn(),
}));

vi.mock("../lib/bridge", async (importOriginal) => {
  const actual = await importOriginal<typeof import("../lib/bridge")>();
  return { ...actual, ...mocks };
});

import { createDefaultSettingsForm } from "../lib/config/settingsForm";
import type { SourceDraft } from "./useSources";
import { useFileExport, type FileExportDeps } from "./useFileExport";

function makeDeps() {
  const settings = createDefaultSettingsForm();
  const sources = ref<SourceDraft[]>([{ id: "s1", kind: "file", path: "C:/a.txt", content: "", status_text: "" } as SourceDraft]);
  const deps: FileExportDeps = {
    settings,
    sources,
    configPath: ref("C:/cfg.json"),
    storageStatus: ref(null),
    isAndroidApp: () => false,
    buildConfigSnapshot: () => ({}) as never,
    applyConfigSnapshot: vi.fn(),
    applySourceProfileStore: vi.fn(),
    markSourceSaveBaselines: vi.fn(),
    applyStorageStatus: vi.fn(),
    refreshSchedulerStatus: vi.fn(async () => undefined),
    applyNavigation: vi.fn(),
    appendLog: vi.fn(),
    showToast: vi.fn(),
    setStatus: vi.fn(),
  };
  return { deps, settings, sources };
}

describe("useFileExport", () => {
  afterEach(() => {
    vi.unstubAllGlobals();
  });

  beforeEach(() => {
    vi.clearAllMocks();
    vi.stubGlobal("window", { confirm: () => true });
    mocks.selectPath.mockResolvedValue({ ok: true, message: "", warnings: [], data: { canceled: false, path: "C:/sel" } });
    mocks.importConfigArchive.mockResolvedValue({ ok: true, message: "导入成功", warnings: [], data: { config_snapshot: {}, source_profiles: [], storage: { current_dir: "C:/d" }, configPath: "C:/new.json" } });
    mocks.exportConfigArchive.mockResolvedValue({ ok: true, message: "", warnings: [], data: null });
    mocks.exportDebugLog.mockResolvedValue({ ok: true, message: "", warnings: [], data: { path: "C:/log.txt" } });
    mocks.exportDiagnosticPackage.mockResolvedValue({ ok: true, message: "", warnings: [], data: { path: "C:/diag.zip" } });
    mocks.openLogDirectory.mockResolvedValue({ ok: true, message: "", warnings: [], data: { path: "C:/logs" } });
  });

  it("pathLeafName：去查询串/尾分隔符，识别 browser-download 前缀", () => {
    const { deps } = makeDeps();
    const api = useFileExport(deps);
    expect(api.pathLeafName("C:\\dir\\file.csv?x=1")).toBe("file.csv");
    expect(api.pathLeafName("browser-download:sub/result.csv")).toBe("result.csv");
    expect(api.pathLeafName("C:/dir/")).toBe("dir");
    expect(api.pathLeafName("  ")).toBe("");
  });

  it("selectSourceFile：仅返回内联 content 时拒绝把 file 转为 inline", async () => {
    mocks.selectPath.mockResolvedValue({ ok: true, message: "", warnings: [], data: { canceled: false, content: "1.1.1.1\n2.2.2.2", display_name: "ips.txt" } });
    const { deps, sources } = makeDeps();
    sources.value[0].kind = "file";
    sources.value[0].path = "/data/old.txt";
    sources.value[0].content = "";
    const api = useFileExport(deps);
    await api.selectSourceFile("s1");
    expect(sources.value[0]).toMatchObject({ kind: "file", path: "/data/old.txt", content: "" });
    expect(deps.showToast).toHaveBeenCalledWith(expect.stringContaining("不再转为内联正文"), "error");
  });

  it("selectSourceFile：宿主机校验上传路径清空内联正文与 URL 并写入校验状态", async () => {
    const hash = "a1b2c3d4e5f678901234567890abcdef1234567890abcdef1234567890abcdef";
    mocks.selectPath.mockResolvedValue({
      ok: true,
      message: "",
      warnings: [],
      data: {
        canceled: false,
        path: "/data/imports/ips-a1b2c3d4e5f6.txt",
        display_name: "ips.txt",
        sha256: hash,
        size: 16,
        verified: true,
        deduplicated: false,
      },
    });
    const { deps, sources } = makeDeps();
    const onSourceMutated = vi.fn();
    deps.onSourceMutated = onSourceMutated;
    sources.value[0].content = "stale-inline";
    sources.value[0].url = "https://stale.example/ips.txt";
    const api = useFileExport(deps);
    await api.selectSourceFile("s1");
    expect(sources.value[0]).toMatchObject({
      kind: "file",
      path: "/data/imports/ips-a1b2c3d4e5f6.txt",
      content: "",
      url: "",
    });
    expect(sources.value[0].status_text).toContain("a1b2c3d4e5f6");
    expect(onSourceMutated).toHaveBeenCalledWith("select_source_file");
    expect(deps.showToast).toHaveBeenCalledWith("已上传并校验到宿主机磁盘", "success");

    mocks.selectPath.mockResolvedValueOnce({ ok: true, message: "", warnings: [], data: { canceled: false, path: "/data/plain.txt", display_name: "plain.txt" } });
    await api.selectSourceFile("s1");
    expect(onSourceMutated).toHaveBeenCalledTimes(2);
  });

  it("selectExportTarget：SAF uri 与桌面目录分别落位并触发保存回调", async () => {
    mocks.selectPath.mockResolvedValue({ ok: true, message: "", warnings: [], data: { canceled: false, target_uri: "content://saf/dir" } });
    const onExportTargetSelected = vi.fn();
    const { deps, settings } = makeDeps();
    deps.onExportTargetSelected = onExportTargetSelected;
    const api = useFileExport(deps);
    await api.selectExportTarget();
    expect(settings.exportTargetUri).toBe("content://saf/dir");
    expect(settings.exportTargetDir).toBe("");
    expect(onExportTargetSelected).toHaveBeenCalledTimes(1);
    mocks.selectPath.mockResolvedValue({ ok: true, message: "", warnings: [], data: { canceled: false, directory: "C:/out", file_name: "r.csv" } });
    await api.selectExportTarget();
    expect(settings.exportTargetDir).toBe("C:/out");
    expect(settings.exportFileName).toBe("r.csv");
    expect(settings.exportTargetUri).toBe("");
    expect(onExportTargetSelected).toHaveBeenCalledTimes(2);
  });

  it("importConfigFromFile：应用导入数据、同步基线并跳转设置页", async () => {
    const markPersistedFromBackend = vi.fn();
    const { deps } = makeDeps();
    deps.markPersistedFromBackend = markPersistedFromBackend;
    const api = useFileExport(deps);
    await api.importConfigFromFile();
    expect(deps.applyConfigSnapshot).toHaveBeenCalled();
    expect(deps.applySourceProfileStore).toHaveBeenCalled();
    expect(deps.markSourceSaveBaselines).toHaveBeenCalled();
    expect(markPersistedFromBackend).toHaveBeenCalledTimes(1);
    expect(deps.applyStorageStatus).toHaveBeenCalledWith({ current_dir: "C:/d" });
    expect(deps.refreshSchedulerStatus).toHaveBeenCalledTimes(1);
    expect(deps.configPath.value).toBe("C:/new.json");
    expect(deps.applyNavigation).toHaveBeenCalledWith("settings");
    expect(deps.showToast).toHaveBeenCalledWith("导入成功", "success");
  });

  it("exportCurrentDebugLog：Android 未选目录时不发导出请求", async () => {
    mocks.selectPath.mockResolvedValue({ ok: true, message: "", warnings: [], data: { canceled: true } });
    const { deps } = makeDeps();
    deps.isAndroidApp = () => true;
    const api = useFileExport(deps);
    await api.exportCurrentDebugLog();
    expect(mocks.exportDebugLog).not.toHaveBeenCalled();
  });

  it("exportConfigToFile：拒绝确认则不选择路径", async () => {
    vi.stubGlobal("window", { confirm: () => false });
    const { deps } = makeDeps();
    const api = useFileExport(deps);
    await api.exportConfigToFile();
    expect(mocks.selectPath).not.toHaveBeenCalled();
  });

  it("exportCurrentDebugLog 与 exportCurrentDiagnosticPackage：WebUI 模式传 browser-download，桌面模式不传", async () => {
    const { deps } = makeDeps();
    const api = useFileExport(deps);
    await api.exportCurrentDebugLog();
    expect(mocks.exportDebugLog).toHaveBeenCalledWith(expect.objectContaining({ target_uri: "browser-download:cfip-log.txt" }));
    await api.exportCurrentDiagnosticPackage();
    expect(mocks.exportDiagnosticPackage).toHaveBeenCalledWith(expect.objectContaining({ target_uri: "browser-download:cfst-diagnostics.zip" }));

    vi.clearAllMocks();
    vi.stubGlobal("window", { confirm: () => true, _wails: { environment: {} } });
    await api.exportCurrentDebugLog();
    expect(mocks.exportDebugLog.mock.calls[0][0]).not.toHaveProperty("target_uri");
    await api.exportCurrentDiagnosticPackage();
    expect(mocks.exportDiagnosticPackage.mock.calls[0][0]).not.toHaveProperty("target_uri");
  });
});
