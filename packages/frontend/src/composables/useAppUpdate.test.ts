import { beforeEach, describe, expect, it, vi } from "vitest";

const { checkForUpdates, downloadAndInstallUpdate, getAppInfo, openReleasePage, requestChoice } = vi.hoisted(() => ({
  checkForUpdates: vi.fn(),
  downloadAndInstallUpdate: vi.fn(),
  getAppInfo: vi.fn(),
  openReleasePage: vi.fn(),
  requestChoice: vi.fn(),
}));

vi.mock("../lib/bridge", async (importOriginal) => {
  const actual = await importOriginal<typeof import("../lib/bridge")>();
  return { ...actual, checkForUpdates, downloadAndInstallUpdate, getAppInfo, openReleasePage };
});

vi.mock("./useAppDialog", () => ({
  requestChoice,
}));

import { useAppUpdate, type AppUpdateDeps } from "./useAppUpdate";

function makeDeps() {
  const deps: AppUpdateDeps = { appendLog: vi.fn(), showToast: vi.fn() };
  return deps;
}

describe("useAppUpdate", () => {
  beforeEach(() => {
    vi.clearAllMocks();
    getAppInfo.mockResolvedValue({ ok: true, message: "", warnings: [], data: { current_version: "2.0", platform: "android", release_url: "https://rel" } });
    checkForUpdates.mockResolvedValue({ ok: true, message: "", warnings: [], data: { latest_version: "2.1", update_available: true } });
    downloadAndInstallUpdate.mockResolvedValue({ ok: true, message: "", warnings: [], data: { downloaded_path: "C:/up.zip", install_started: true } });
    openReleasePage.mockResolvedValue({ ok: true, message: "", warnings: [], data: null });
  });

  it("refreshAppInfo：回填版本与平台，isAndroidApp 派生", async () => {
    const api = useAppUpdate(makeDeps());
    expect(api.isAndroidApp.value).toBe(false);
    await api.refreshAppInfo();
    expect(api.appInfo.value.current_version).toBe("2.0");
    expect(api.isAndroidApp.value).toBe(true);
    expect(api.updateState.releaseUrl).toBe("https://rel");
  });

  it("checkOnlineUpdate：发现新版本走 available 与 info 提示", async () => {
    const deps = makeDeps();
    const api = useAppUpdate(deps);
    await api.checkOnlineUpdate();
    expect(api.updateState.status).toBe("available");
    expect(api.updateState.latestVersion).toBe("2.1");
    expect(api.updateState.platformSupported).toBe(true);
    expect(deps.showToast).toHaveBeenCalledWith("发现新版本", "info");
  });

  it("checkOnlineUpdate：非发行平台降级提示并标记 platformSupported=false", async () => {
    checkForUpdates.mockResolvedValue({
      ok: true,
      message: "发现新版本 2.3.0，但当前发行包未提供 linux/amd64 压缩包；请拉取 Docker 镜像。",
      warnings: [],
      data: { latest_version: "2.3.0", update_available: true, platform_supported: false, docker_image: "ghcr.io/axuitomo/cfst-gui:2.3.0", install_mode: "docker_compose" },
    });
    const deps = makeDeps();
    const api = useAppUpdate(deps);
    await api.checkOnlineUpdate();
    expect(api.updateState.status).toBe("available");
    expect(api.updateState.platformSupported).toBe(false);
    expect(api.updateState.dockerImage).toBe("ghcr.io/axuitomo/cfst-gui:2.3.0");
    expect(deps.showToast).toHaveBeenCalledWith("发现新版本（当前平台需手动或 Docker 更新）", "info");
  });

  it("checkOnlineUpdate：已是最新走 latest；失败走 failed", async () => {
    checkForUpdates.mockResolvedValue({ ok: true, message: "", warnings: [], data: { update_available: false } });
    const deps = makeDeps();
    const api = useAppUpdate(deps);
    await api.checkOnlineUpdate();
    expect(api.updateState.status).toBe("latest");
    expect(deps.showToast).toHaveBeenCalledWith("当前已是最新版本", "success");
    checkForUpdates.mockResolvedValue({ ok: false, message: "网络错误", warnings: [], data: null });
    await api.checkOnlineUpdate();
    expect(api.updateState.status).toBe("failed");
    expect(deps.showToast).toHaveBeenCalledWith("网络错误", "error");
  });

  it("installOnlineUpdate：记录下载路径并复位 installing", async () => {
    const deps = makeDeps();
    const api = useAppUpdate(deps);
    await api.installOnlineUpdate();
    expect(api.updateState.status).toBe("ready");
    expect(api.updateState.downloadPath).toBe("C:/up.zip");
    expect(api.updateState.progressPercent).toBe(100);
    expect(api.updateState.installing).toBe(false);
    expect(deps.showToast).toHaveBeenCalledWith("更新安装流程已启动", "success");
  });

  it("applyUpdateProgress：下载中更新字节数与百分比，空闲时忽略", () => {
    const api = useAppUpdate(makeDeps());
    api.applyUpdateProgress({ bytes_read: 512, total_bytes: 1024, percent: 50 });
    expect(api.updateState.progressPercent).toBe(0);
    api.updateState.installing = true;
    api.applyUpdateProgress({ bytes_read: 512, total_bytes: 1024, percent: 50 });
    expect(api.updateState.bytesDownloaded).toBe(512);
    expect(api.updateState.totalBytes).toBe(1024);
    expect(api.updateState.progressPercent).toBe(50);
    expect(api.updateState.message).toBe("正在下载更新包（50%）。");
  });

  it("openOnlineReleasePage：失败提示错误", async () => {
    openReleasePage.mockResolvedValue({ ok: false, message: "无浏览器", warnings: [], data: null });
    const deps = makeDeps();
    const api = useAppUpdate(deps);
    await api.openOnlineReleasePage();
    expect(deps.showToast).toHaveBeenCalledWith("无浏览器", "error");
  });

  it("autoCheckForUpdatesOnStartup：支持跳过当前版本、关闭推送与跳转发行页", async () => {
    const settings = { autoCheckUpdates: true, skippedUpdateVersion: "" };
    const persistUpdatePreferences = vi.fn(async () => true);
    requestChoice.mockResolvedValueOnce("secondary");
    const api1 = useAppUpdate({ ...makeDeps(), settings, persistUpdatePreferences });
    await expect(api1.autoCheckForUpdatesOnStartup()).resolves.toBe(true);
    expect(settings.skippedUpdateVersion).toBe("2.1");
    expect(persistUpdatePreferences).toHaveBeenCalledTimes(1);

    // 同一版本再次检查会被静默跳过，不弹窗。
    const apiSkipped = useAppUpdate({ ...makeDeps(), settings, persistUpdatePreferences });
    await expect(apiSkipped.autoCheckForUpdatesOnStartup()).resolves.toBe(false);
    expect(requestChoice).toHaveBeenCalledTimes(1);

    // 清除跳过并测试「不再推送更新」
    settings.skippedUpdateVersion = "";
    requestChoice.mockResolvedValueOnce("cancel");
    const api2 = useAppUpdate({ ...makeDeps(), settings, persistUpdatePreferences });
    await expect(api2.autoCheckForUpdatesOnStartup()).resolves.toBe(true);
    expect(settings.autoCheckUpdates).toBe(false);
    expect(persistUpdatePreferences).toHaveBeenCalledTimes(2);

    // 「跳到发行版更新」打开发行页
    settings.autoCheckUpdates = true;
    requestChoice.mockResolvedValueOnce("confirm");
    const api3 = useAppUpdate({ ...makeDeps(), settings, persistUpdatePreferences });
    await expect(api3.autoCheckForUpdatesOnStartup()).resolves.toBe(true);
    expect(openReleasePage).toHaveBeenCalledTimes(1);

    // 临时关闭弹窗（Esc / 遮罩 -> "dismiss"）不持久化跳过版本或关闭推送
    requestChoice.mockResolvedValueOnce("dismiss");
    const apiDismiss = useAppUpdate({ ...makeDeps(), settings, persistUpdatePreferences });
    await expect(apiDismiss.autoCheckForUpdatesOnStartup()).resolves.toBe(false);
    expect(settings.skippedUpdateVersion).toBe("");
    expect(settings.autoCheckUpdates).toBe(true);
    expect(persistUpdatePreferences).toHaveBeenCalledTimes(2);

    // 关闭自动检测时不发起更新检查请求
    checkForUpdates.mockClear();
    settings.autoCheckUpdates = false;
    const apiDisabled = useAppUpdate({ ...makeDeps(), settings, persistUpdatePreferences });
    await expect(apiDisabled.autoCheckForUpdatesOnStartup()).resolves.toBe(false);
    expect(checkForUpdates).not.toHaveBeenCalled();
  });
});
