import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";

const { checkStorageHealth, cleanupStorage, openPath } = vi.hoisted(() => ({ checkStorageHealth: vi.fn(), cleanupStorage: vi.fn(), openPath: vi.fn() }));

vi.mock("../lib/bridge", async (importOriginal) => {
  const actual = await importOriginal<typeof import("../lib/bridge")>();
  return { ...actual, checkStorageHealth, cleanupStorage, openPath };
});

import { useStorageHealth, type UseStorageHealthDeps } from "./useStorageHealth";

function makeDeps() {
  const deps: UseStorageHealthDeps = {
    appendLog: vi.fn(),
    showToast: vi.fn(),
    setStatus: vi.fn(),
    commandDiagnosticPayload: (result) => result,
  };
  return deps;
}

describe("useStorageHealth", () => {
  beforeEach(() => {
    vi.clearAllMocks();
    checkStorageHealth.mockResolvedValue({ ok: true, message: "", warnings: [], data: { storage: { current_dir: "C:/data", writable: true, permission_ok: true }, health: { message: "目录健康" } } });
    cleanupStorage.mockResolvedValue({ ok: true, message: "配置包数据整理完成。", warnings: [], data: { deleted_backups: 2, compacted_config_files: 1, freed_bytes: 2048 } });
    openPath.mockResolvedValue(undefined);
  });

  afterEach(() => {
    vi.unstubAllGlobals();
  });

  it("applyStorageStatus：兼容 snake/camel 字段并归一布尔", () => {
    const api = useStorageHealth(makeDeps());
    api.applyStorageStatus({ currentDir: "C:/data", permissionOk: false, portable_mode: true, writable: false });
    expect(api.storageStatus.value).toMatchObject({ current_dir: "C:/data", permission_ok: false, portable_mode: true, writable: false });
    api.applyStorageStatus({}); // 空对象不覆盖
    expect(api.storageStatus.value?.current_dir).toBe("C:/data");
  });

  it("storageStatusTone：权限/可写失败优先，其次同步错误", () => {
    const api = useStorageHealth(makeDeps());
    expect(api.storageStatusTone(null, "completed")).toBe("completed");
    expect(api.storageStatusTone({ writable: false } as never)).toBe("failed");
    expect(api.storageStatusTone({ last_sync_error: "超时" } as never)).toBe("warning");
  });

  it("statusDetailWithStorage：拼接数据目录与运行时目录", () => {
    const api = useStorageHealth(makeDeps());
    const detail = api.statusDetailWithStorage("检查完成", { current_dir: "C:/data", runtime_dir: "C:/run" } as never);
    expect(detail).toBe("检查完成 应用数据目录：C:/data；运行时目录：C:/run");
  });

  it("健康检查成功：刷新存储状态并透传完整保留天数策略与 refresh", async () => {
    const deps = makeDeps();
    const api = useStorageHealth(deps);
    await api.checkCurrentStorageHealth({
      task_archive_retention_days: 14,
      backup_retention_days: 20,
      backup_max_files: 3,
      backup_max_total_mb: 12,
      refresh: true,
    });
    expect(checkStorageHealth).toHaveBeenCalledWith({
      path: "",
      task_archive_retention_days: 14,
      backup_retention_days: 20,
      backup_max_files: 3,
      backup_max_total_mb: 12,
      refresh: true,
    });
    expect(api.checkingStorageHealth.value).toBe(false);
    expect(api.storageStatus.value?.current_dir).toBe("C:/data");
    expect(deps.setStatus).toHaveBeenCalledWith(expect.objectContaining({ title: "应用数据目录已检查", tone: "idle" }));
    expect(deps.showToast).toHaveBeenCalledWith("目录健康", "success");
  });

  it("打开存储目录：未读取时提示，已读取时调用 openPath", async () => {
    const deps = makeDeps();
    const api = useStorageHealth(deps);
    await api.openStorageDirectory();
    expect(deps.showToast).toHaveBeenCalledWith("尚未读取应用数据目录", "info");
    api.applyStorageStatus({ current_dir: "C:/data" });
    await api.openStorageDirectory();
    expect(openPath).toHaveBeenCalledWith("C:/data");
  });

  it("立即整理配置包数据：调用 cleanupStorage 并汇总释放结果与刷新健康状态", async () => {
    const deps = makeDeps();
    const api = useStorageHealth(deps);
    api.applyStorageStatus({ current_dir: "C:/data" });
    await api.cleanupStorageNow({ task_archive_retention_days: 7, backup_retention_days: 30, backup_max_files: 5, backup_max_total_mb: 16 });
    expect(cleanupStorage).toHaveBeenCalledWith({
      diagnostic_retention_days: 7,
      task_archive_retention_days: 7,
      backup_retention_days: 30,
      backup_max_files: 5,
      backup_max_total_mb: 16,
    });
    expect(deps.showToast).toHaveBeenCalledWith("已整理：备份 2 份、配置文件 1 个，释放 2.0 KB。", "success");
    expect(checkStorageHealth).toHaveBeenCalledWith({
      path: "C:/data",
      refresh: true,
      diagnostic_retention_days: 7,
      task_archive_retention_days: 7,
      backup_retention_days: 30,
      backup_max_files: 5,
      backup_max_total_mb: 16,
    });

    cleanupStorage.mockResolvedValueOnce({ ok: true, message: "ok", warnings: [], data: { deleted_backups: 0, deleted_tasks: 0, deleted_diagnostics: 0, compacted_config_files: 0, freed_bytes: 0 } });
    await api.cleanupStorageNow({ task_archive_retention_days: 7, backup_retention_days: 30, backup_max_files: 5, backup_max_total_mb: 16 });
    expect(deps.showToast).toHaveBeenCalledWith("配置包数据已处于整洁状态，无需清理。", "success");
  });

  it("立即整理配置包数据会顺带清理过期前端缓存键且保留访问令牌", async () => {
    const store = new Map<string, string>([
      ["cfst.settings.expandedSections.v1", "{}"],
      ["cfst-source-group-expanded", "true"],
      ["cfst-webui-token", "keep-token"],
    ]);
    vi.stubGlobal("window", {
      localStorage: {
        getItem: (key: string) => store.get(key) ?? null,
        removeItem: (key: string) => store.delete(key),
      },
    });
    cleanupStorage.mockResolvedValueOnce({ ok: true, message: "ok", warnings: [], data: { deleted_backups: 0, deleted_tasks: 0, deleted_diagnostics: 0, compacted_config_files: 0, freed_bytes: 0 } });
    const deps = makeDeps();
    const api = useStorageHealth(deps);
    await api.cleanupStorageNow({ task_archive_retention_days: 7, backup_retention_days: 30, backup_max_files: 5, backup_max_total_mb: 16 });
    expect(store.has("cfst.settings.expandedSections.v1")).toBe(false);
    expect(store.has("cfst-source-group-expanded")).toBe(false);
    expect(store.get("cfst-webui-token")).toBe("keep-token");
    expect(deps.showToast).toHaveBeenCalledWith("已整理：本地缓存残留，释放 6 B。", "success");
  });
});
