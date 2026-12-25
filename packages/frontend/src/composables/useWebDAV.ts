// WebDAV 备份/还原域：从 App.vue 原样迁出。
import { backupConfigToWebDAV, normalizeConfigSnapshot, restoreConfigFromWebDAV, testWebDAV, type ConfigSnapshot } from "../lib/bridge";
import { asRecord } from "../lib/app/valueCoerce";
import { L } from "../lib/i18n";
import { requestConfirm } from "./useAppDialog";
import type { SettingsForm } from "../lib/config/settingsForm";
import type { ToastTone, ViewName } from "../lib/app/types";
import { snapshotSignature, type buildConfigSnapshot as buildConfigSnapshotFrom } from "../lib/config/snapshotBuild";
export interface WebDAVDeps {
  settings: SettingsForm;
  buildConfigSnapshot: () => ReturnType<typeof buildConfigSnapshotFrom>;
  applyConfigSnapshot?: (snapshot: ConfigSnapshot) => void;
  applyImportedConfigData: (value: unknown) => void;
  markPersistedFromBackend?: () => void;
  applyNavigation: (view: ViewName) => void;
  appendLog: (event: string, payload: unknown) => void;
  showToast: (message: string, tone?: ToastTone) => void;
  flushDraftSave?: () => Promise<void>;
  validateCanSave?: () => boolean;
  refreshSchedulerStatus?: () => Promise<void>;
}
export function useWebDAV(deps: WebDAVDeps) {
  const { settings, buildConfigSnapshot, applyConfigSnapshot, applyImportedConfigData, markPersistedFromBackend, applyNavigation, appendLog, showToast, flushDraftSave, validateCanSave, refreshSchedulerStatus } = deps;
  async function testWebDAVSettings() {
    try {
      const result = await testWebDAV({ config_snapshot: buildConfigSnapshot() });
      appendLog("bridge.test_webdav", result);
      showToast(result.message || (result.ok ? L("WebDAV 连接可用", "WebDAV connection works") : L("WebDAV 测试失败", "WebDAV test failed")), result.ok ? "success" : "error");
    } catch (error) {
      showToast(error instanceof Error ? error.message : L("WebDAV 测试失败", "WebDAV test failed"), "error");
    }
  }

  async function backupToWebDAV() {
    const confirmed = await requestConfirm({
      cancelText: L("取消", "Cancel"),
      confirmText: L("继续备份", "Continue Backup"),
      message: L("WebDAV 备份会覆盖远端配置压缩包，并包含完整 Cloudflare Token 和 WebDAV 凭据。确认继续？", "WebDAV backup overwrites the remote archive and includes full API tokens and WebDAV credentials. Continue?"),
      title: L("WebDAV 备份", "WebDAV Backup"),
      tone: "warning",
    });
    if (!confirmed) {
      return;
    }
    if (validateCanSave && !validateCanSave()) {
      return;
    }
    await flushDraftSave?.();
    try {
      const requestedSnapshot = buildConfigSnapshot();
      const requestedSignature = snapshotSignature(requestedSnapshot);
      const result = await backupConfigToWebDAV({ config_snapshot: requestedSnapshot });
      appendLog("bridge.backup_config_webdav", result);
      if (!result.ok) {
        showToast(result.message || L("WebDAV 备份失败", "WebDAV backup failed"), "error");
        return;
      }
      const data = asRecord(result.data);
      const returnedSnapshot = asRecord(data.config_snapshot || data.configSnapshot);
      const currentMatchesRequest = snapshotSignature(buildConfigSnapshot()) === requestedSignature;
      if (Object.keys(returnedSnapshot).length > 0 && applyConfigSnapshot) {
        if (currentMatchesRequest) {
          applyConfigSnapshot(normalizeConfigSnapshot(returnedSnapshot));
          markPersistedFromBackend?.();
        }
      } else {
        settings.webdavLastBackupAt = new Date().toISOString();
      }
      await refreshSchedulerStatus?.();
      showToast(result.message || L("已备份到 WebDAV", "Backed up to WebDAV"), "success");
    } catch (error) {
      showToast(error instanceof Error ? error.message : L("WebDAV 备份失败", "WebDAV backup failed"), "error");
    }
  }

  async function restoreFromWebDAV() {
    const confirmed = await requestConfirm({
      cancelText: L("取消", "Cancel"),
      confirmText: L("继续还原", "Continue Restore"),
      message: L("从 WebDAV 还原会替换当前配置，当前配置会先自动备份到本地。确认继续？", "Restoring from WebDAV replaces your current configuration (a local backup is created first). Continue?"),
      title: L("从 WebDAV 还原", "Restore from WebDAV"),
      tone: "warning",
    });
    if (!confirmed) {
      return;
    }
    try {
      const result = await restoreConfigFromWebDAV({
        config_snapshot: buildConfigSnapshot(),
        current_config_snapshot: buildConfigSnapshot(),
      });
      appendLog("bridge.restore_config_webdav", result);
      if (!result.ok) {
        showToast(result.message || L("WebDAV 还原失败", "WebDAV restore failed"), "error");
        return;
      }
      applyImportedConfigData(result.data);
      applyNavigation("settings");
      showToast(result.message || L("已从 WebDAV 还原配置", "Configuration restored from WebDAV"), "success");
    } catch (error) {
      showToast(error instanceof Error ? error.message : L("WebDAV 还原失败", "WebDAV restore failed"), "error");
    }
  }

  return { testWebDAVSettings, backupToWebDAV, restoreFromWebDAV };
}
