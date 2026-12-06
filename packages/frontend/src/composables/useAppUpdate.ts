// 应用信息与在线更新域（重构计划 §4.2）：从 App.vue 原样迁出。
import { computed, reactive, ref } from "vue";
import { checkForUpdates, downloadAndInstallUpdate, getAppInfo, openReleasePage, type AppInfo, type UpdateInfo } from "../lib/bridge";
import { requestChoice } from "./useAppDialog";
import { asBoolean, asCount, asRecord, asString } from "../lib/app/valueCoerce";
import type { SettingsForm } from "../lib/config/settingsForm";
import type { ToastTone } from "../lib/app/types";

export interface AppUpdateDeps {
  appendLog: (event: string, payload: unknown) => void;
  persistUpdatePreferences?: () => Promise<boolean>;
  settings?: Pick<SettingsForm, "autoCheckUpdates" | "skippedUpdateVersion">;
  showToast: (message: string, tone?: ToastTone) => void;
}

export function normalizeUpdateVersion(raw: string): string {
  return (raw || "").trim().replace(/^[vV]/, "").toLowerCase();
}

export function useAppUpdate(deps: AppUpdateDeps) {
  const { appendLog, showToast } = deps;
  const appInfo = ref<AppInfo>({
    current_version: "1.0",
    install_mode: "",
    platform: "",
    release_url: "",
  });
  const isAndroidApp = computed(() => appInfo.value.platform === "android");
  const updateState = reactive({
    assetName: "",
    bytesDownloaded: 0,
    checkedAt: "",
    dockerImage: "",
    downloadPath: "",
    installStarted: false,
    installMode: "",
    installing: false,
    latestVersion: "",
    message: "尚未检查更新。",
    nextAction: "",
    platformSupported: true,
    progressPercent: 0,
    releaseUrl: "",
    status: "idle" as "idle" | "checking" | "available" | "latest" | "installing" | "ready" | "failed",
    totalBytes: 0,
    updateAvailable: false,
  });

  function applyAppInfo(value: unknown) {
    const source = asRecord(value);
    appInfo.value = {
      current_version: asString(source.current_version || source.currentVersion || "1.0"),
      install_mode: asString(source.install_mode || source.installMode),
      platform: asString(source.platform),
      release_url: asString(source.release_url || source.releaseUrl),
    };
    if (!updateState.releaseUrl) {
      updateState.releaseUrl = appInfo.value.release_url;
    }
  }

  function applyUpdateInfo(value: unknown) {
    const source = asRecord(value) as Partial<UpdateInfo> & Record<string, unknown>;
    updateState.assetName = asString(source.asset_name || source.assetName);
    updateState.checkedAt = new Date().toISOString();
    updateState.dockerImage = asString(source.docker_image || source.dockerImage || updateState.dockerImage);
    updateState.installStarted = asBoolean(source.install_started || source.installStarted, false);
    updateState.installMode = asString(source.install_mode || source.installMode);
    updateState.latestVersion = asString(source.latest_version || source.latestVersion);
    updateState.nextAction = asString(source.next_action || source.nextAction);
    updateState.platformSupported = source.platform_supported !== false && source.platformSupported !== false;
    updateState.releaseUrl = asString(source.release_url || source.releaseUrl || appInfo.value.release_url);
    updateState.updateAvailable = source.update_available === true || source.updateAvailable === true;
  }

  async function refreshAppInfo() {
    try {
      const result = await getAppInfo();
      appendLog("bridge.get_app_info", result);
      if (result.ok && result.data) {
        applyAppInfo(result.data);
      }
    } catch (error) {
      appendLog("bridge.get_app_info.failed", error instanceof Error ? error.message : String(error));
    }
  }

  async function checkOnlineUpdate() {
    updateState.status = "checking";
    updateState.message = "正在检查 GitHub Releases。";
    try {
      const result = await checkForUpdates({});
      appendLog("bridge.check_updates", result);
      if (!result.ok) {
        updateState.status = "failed";
        updateState.message = result.message || "检查更新失败。";
        showToast(updateState.message, "error");
        return;
      }
      applyUpdateInfo(result.data || {});
      if (updateState.updateAvailable) {
        updateState.status = "available";
        if (!updateState.platformSupported) {
          updateState.message = result.message || `发现新版本 ${updateState.latestVersion}，当前平台请前往发行页或使用 Docker 镜像更新。`;
          showToast("发现新版本（当前平台需手动或 Docker 更新）", "info");
        } else {
          updateState.message = result.message || `发现新版本 ${updateState.latestVersion}。`;
          showToast("发现新版本", "info");
        }
      } else {
        updateState.status = "latest";
        updateState.message = result.message || "当前已是最新版本。";
        showToast("当前已是最新版本", "success");
      }
    } catch (error) {
      updateState.status = "failed";
      updateState.message = error instanceof Error ? error.message : "检查更新失败。";
      showToast(updateState.message, "error");
    }
  }

  function applyUpdateProgress(payload: Record<string, unknown>) {
    if (!updateState.installing && updateState.status !== "installing") {
      return;
    }
    const bytesRead = asCount(payload.bytes_read ?? payload.bytesRead, 0);
    const totalBytes = asCount(payload.total_bytes ?? payload.totalBytes, 0);
    const rawPercent = payload.percent;
    const percent = typeof rawPercent === "number" && Number.isFinite(rawPercent) ? Math.trunc(rawPercent) : totalBytes > 0 ? Math.min(100, Math.round((bytesRead / totalBytes) * 100)) : -1;
    updateState.bytesDownloaded = bytesRead;
    updateState.totalBytes = totalBytes;
    updateState.progressPercent = totalBytes > 0 ? Math.max(0, Math.min(100, percent)) : -1;
    if (bytesRead > 0) {
      updateState.message = totalBytes > 0 ? `正在下载更新包（${updateState.progressPercent}%）。` : "正在下载更新包。";
    }
  }

  async function installOnlineUpdate() {
    updateState.status = "installing";
    updateState.installing = true;
    updateState.bytesDownloaded = 0;
    updateState.totalBytes = 0;
    updateState.progressPercent = 0;
    updateState.message = "正在下载更新包。";
    try {
      const result = await downloadAndInstallUpdate({});
      appendLog("bridge.download_update", result);
      if (!result.ok) {
        updateState.status = "failed";
        updateState.message = result.message || "下载或安装更新失败。";
        showToast(updateState.message, "error");
        return;
      }
      applyUpdateInfo(result.data || {});
      updateState.downloadPath = asString(asRecord(result.data).downloaded_path || asRecord(result.data).downloadedPath);
      updateState.status = "ready";
      updateState.progressPercent = 100;
      if (updateState.totalBytes > 0) {
        updateState.bytesDownloaded = updateState.totalBytes;
      }
      const installStarted = asBoolean(asRecord(result.data).install_started || asRecord(result.data).installStarted, false);
      updateState.message = result.message || (installStarted ? "更新安装流程已启动。" : "更新包已下载，请按当前平台说明手动部署。");
      showToast(installStarted ? "更新安装流程已启动" : "更新包已下载", "success");
    } catch (error) {
      updateState.status = "failed";
      updateState.message = error instanceof Error ? error.message : "下载或安装更新失败。";
      showToast(updateState.message, "error");
    } finally {
      updateState.installing = false;
    }
  }

  async function openOnlineReleasePage() {
    try {
      const result = await openReleasePage();
      appendLog("bridge.open_release_page", result);
      if (!result.ok) {
        showToast(result.message || "打开发行页失败", "error");
      }
    } catch (error) {
      showToast(error instanceof Error ? error.message : "打开发行页失败", "error");
    }
  }

  let startupAutoUpdateChecked = false;

  async function autoCheckForUpdatesOnStartup(): Promise<boolean> {
    if (startupAutoUpdateChecked || !deps.settings?.autoCheckUpdates) {
      return false;
    }
    startupAutoUpdateChecked = true;
    try {
      const result = await checkForUpdates({});
      appendLog("bridge.check_updates.auto", result);
      if (!result.ok || !result.data) {
        return false;
      }
      applyUpdateInfo(result.data);
      if (!updateState.updateAvailable) {
        updateState.status = "latest";
        updateState.message = result.message || "当前已是最新版本。";
        return false;
      }
      updateState.status = "available";
      updateState.message = result.message || `发现新版本 ${updateState.latestVersion}。`;
      const skipped = normalizeUpdateVersion(deps.settings.skippedUpdateVersion);
      const latest = normalizeUpdateVersion(updateState.latestVersion);
      if (skipped && latest && skipped === latest) {
        appendLog("update.auto_check.skipped_version", { latestVersion: updateState.latestVersion });
        return false;
      }
      const action = await requestChoice({
        cancelText: "不再推送更新",
        confirmText: "跳到发行版更新",
        message: `检测到新的稳定版本 ${updateState.latestVersion}（当前版本 ${appInfo.value.current_version || "1.0"}）。请选择操作：`,
        secondaryText: "跳过当前版本",
        title: "发现新版本",
        tone: "primary",
      });
      if (action === "confirm") {
        await openOnlineReleasePage();
        return true;
      }
      if (action === "secondary") {
        deps.settings.skippedUpdateVersion = updateState.latestVersion.trim();
        await deps.persistUpdatePreferences?.();
        showToast(`已跳过版本 ${deps.settings.skippedUpdateVersion}`, "info");
        return true;
      }
      if (action === "cancel") {
        deps.settings.autoCheckUpdates = false;
        await deps.persistUpdatePreferences?.();
        showToast("已关闭自动更新推送，可在设置页重新开启", "info");
        return true;
      }
      return false;
    } catch (error) {
      appendLog("bridge.check_updates.auto.failed", error instanceof Error ? error.message : String(error));
      return false;
    }
  }

  return { appInfo, isAndroidApp, updateState, applyAppInfo, applyUpdateInfo, applyUpdateProgress, refreshAppInfo, checkOnlineUpdate, autoCheckForUpdatesOnStartup, installOnlineUpdate, openOnlineReleasePage };
}
