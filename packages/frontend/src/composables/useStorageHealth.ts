// 存储健康域：从 App.vue 原样迁出。
import { ref } from "vue";
import { checkStorageHealth, cleanupStorage, openPath, type StorageStatus, type TaskTone } from "../lib/bridge";
import { pruneDashboardCache } from "../lib/results/dashboardCache";
import { pruneCorruptLegacyResultHistory } from "../lib/results/history";
import { L } from "../lib/i18n";
import { asRecord, asString } from "../lib/app/valueCoerce";
import type { ToastTone } from "../lib/app/types";

const LEGACY_BROWSER_CACHE_KEYS = ["cfst.settings.expandedSections.v1", "cfst-source-group-expanded"];
export interface UseStorageHealthDeps {
  appendLog: (event: string, payload: unknown) => void;
  showToast: (message: string, tone?: ToastTone) => void;
  setStatus: (next: { title: string; detail: string; tone: TaskTone }) => void;
  commandDiagnosticPayload: (result: { code?: string; data?: unknown; message?: string; warnings?: string[] }) => unknown;
}
export function useStorageHealth(deps: UseStorageHealthDeps) {
  const { appendLog, showToast, setStatus, commandDiagnosticPayload } = deps;
  const storageStatus = ref<StorageStatus | null>(null);
  const cleaningStorage = ref(false);

  function formatFreedBytes(bytes: number) {
    if (!Number.isFinite(bytes) || bytes <= 0) return "0 B";
    if (bytes < 1024) return `${Math.trunc(bytes)} B`;
    if (bytes < 1024 * 1024) return `${(bytes / 1024).toFixed(1)} KB`;
    return `${(bytes / (1024 * 1024)).toFixed(2)} MB`;
  }

  function applyStorageStatus(value: unknown) {
    const source = asRecord(value);
    if (Object.keys(source).length === 0) {
      return;
    }
    storageStatus.value = {
      backend: (asString(source.backend) || undefined) as StorageStatus["backend"],
      bootstrap_path: asString(source.bootstrap_path || source.bootstrapPath),
      current_dir: asString(source.current_dir || source.currentDir),
      default_dir: asString(source.default_dir || source.defaultDir),
      display_name: asString(source.display_name || source.displayName),
      health: asRecord(source.health) as unknown as StorageStatus["health"],
      last_sync_at: asString(source.last_sync_at || source.lastSyncAt),
      last_sync_error: asString(source.last_sync_error || source.lastSyncError),
      log_uri: asString(source.log_uri || source.logUri),
      permission_ok: source.permission_ok !== false && source.permissionOk !== false,
      portable_mode: Boolean(source.portable_mode || source.portableMode),
      runtime_dir: asString(source.runtime_dir || source.runtimeDir),
      setup_completed: Boolean(source.setup_completed || source.setupCompleted),
      setup_required: Boolean(source.setup_required || source.setupRequired),
      storage_uri: asString(source.storage_uri || source.storageUri),
      writable: source.writable !== false,
    };
  }

  function storageContextDetail(storage: StorageStatus | null | undefined) {
    if (!storage) {
      return "";
    }
    const details: string[] = [];
    const current = storage.current_dir?.trim() || "";
    const runtime = storage.runtime_dir?.trim() || "";

    if (current) {
      details.push(L("应用数据目录：{dir}", "App data directory: {dir}", { dir: current }));
    }

    if (runtime && runtime !== current) {
      details.push(L("运行时目录：{dir}", "Runtime directory: {dir}", { dir: runtime }));
    }

    return details.join(L("；", "; "));
  }

  function statusDetailWithStorage(message: string, storage: StorageStatus | null | undefined) {
    return [message.trim(), storageContextDetail(storage)].filter(Boolean).join(" ");
  }

  function storageStatusTone(storage: StorageStatus | null | undefined, fallback: TaskTone = "idle"): TaskTone {
    if (!storage) {
      return fallback;
    }
    if (storage.permission_ok === false || storage.writable === false) {
      return "failed";
    }
    if ((storage.last_sync_error || "").trim()) {
      return "warning";
    }
    return fallback;
  }

  async function checkCurrentStorageHealth() {
    try {
      const result = await checkStorageHealth({ path: storageStatus.value?.current_dir || "" });
      appendLog("bridge.storage_health", commandDiagnosticPayload(result));
      if (!result.ok) {
        const message = result.message || L("应用数据目录健康检查失败", "App data directory health check failed");
        setStatus({
          detail: statusDetailWithStorage(message, storageStatus.value),
          title: L("应用数据目录健康检查失败", "App Data Health Check Failed"),
          tone: "failed",
        });
        showToast(message, "error");
        return;
      }
      applyStorageStatus(asRecord(asRecord(result.data).storage));
      const health = asRecord(asRecord(result.data).health);
      const message = asString(health.message) || result.message || L("应用数据目录健康检查完成", "App data directory health check complete");
      setStatus({
        detail: statusDetailWithStorage(message, storageStatus.value),
        title: storageStatusTone(storageStatus.value) === "failed" ? L("应用数据目录异常", "App Data Directory Error") : storageStatusTone(storageStatus.value) === "warning" ? L("存储状态异常", "Storage Warning") : L("应用数据目录已检查", "App Data Directory Checked"),
        tone: storageStatusTone(storageStatus.value),
      });
      showToast(message, storageStatusTone(storageStatus.value) === "failed" ? "error" : storageStatusTone(storageStatus.value) === "warning" ? "info" : "success");
    } catch (error) {
      showToast(error instanceof Error ? error.message : L("应用数据目录健康检查失败", "App data directory health check failed"), "error");
    }
  }

  async function openStorageDirectory() {
    const target = storageStatus.value?.current_dir || "";
    if (!target) {
      showToast(L("尚未读取应用数据目录", "App data directory not loaded yet"), "info");
      return;
    }
    try {
      await openPath(target);
    } catch (error) {
      showToast(error instanceof Error ? error.message : L("打开应用数据目录失败", "Failed to open app data directory"), "error");
    }
  }

  function cleanupBrowserLocalCache() {
    let freedBytes = pruneDashboardCache() + pruneCorruptLegacyResultHistory();
    if (typeof window !== "undefined") {
      try {
        for (const key of LEGACY_BROWSER_CACHE_KEYS) {
          const raw = window.localStorage?.getItem(key);
          if (raw !== null && raw !== undefined) {
            freedBytes += raw.length;
            window.localStorage.removeItem(key);
          }
        }
      } catch {
        // 隐私模式或禁用本地存储时不阻塞后端整理。
      }
    }
    return freedBytes;
  }

  async function cleanupStorageNow(policy: { task_archive_retention_days: number; backup_retention_days: number; backup_max_files: number; backup_max_total_mb: number }) {
    if (cleaningStorage.value) {
      return;
    }
    cleaningStorage.value = true;
    try {
      const browserFreedBytes = cleanupBrowserLocalCache();
      const result = await cleanupStorage({ diagnostic_retention_days: 7, ...policy });
      appendLog("bridge.storage_cleanup", commandDiagnosticPayload(result));
      if (!result.ok) {
        const message = result.message || L("整理配置包数据失败", "Failed to clean config package data");
        setStatus({ detail: statusDetailWithStorage(message, storageStatus.value), title: L("配置包整理失败", "Config Cleanup Failed"), tone: "failed" });
        showToast(message, "error");
        return;
      }
      const data = asRecord(result.data);
      const deletedBackups = Number(data.deleted_backups || 0);
      const deletedTasks = Number(data.deleted_tasks || 0);
      const deletedDiagnostics = Number(data.deleted_diagnostics || 0);
      const compactedFiles = Number(data.compacted_config_files || 0);
      const freedBytes = Number(data.freed_bytes || 0) + browserFreedBytes;
      const errors = Array.isArray(data.errors) ? data.errors.map((item) => asString(item)).filter(Boolean) : [];
      const parts: string[] = [];
      if (deletedBackups > 0) parts.push(L("备份 {count} 份", "{count} backup(s)", { count: deletedBackups }));
      if (deletedTasks > 0) parts.push(L("归档任务 {count} 条", "{count} archived task(s)", { count: deletedTasks }));
      if (deletedDiagnostics > 0) parts.push(L("诊断 {count} 份", "{count} diagnostic(s)", { count: deletedDiagnostics }));
      if (compactedFiles > 0) parts.push(L("配置文件 {count} 个", "{count} config file(s)", { count: compactedFiles }));
      if (browserFreedBytes > 0) parts.push(L("本地缓存残留", "stale local cache"));
      const message =
        parts.length === 0
          ? L("配置包数据已处于整洁状态，无需清理。", "Config package data is already clean.")
          : L("已整理：{items}，释放 {freed}。", "Cleaned: {items}, freed {freed}.", {
              items: parts.join(L("、", ", ")),
              freed: formatFreedBytes(freedBytes),
            });
      const detail = errors.length > 0 ? `${message} ${L("部分项目清理失败：{err}", "Some items failed: {err}", { err: errors[0] })}` : message;
      setStatus({
        detail: statusDetailWithStorage(detail, storageStatus.value),
        title: errors.length > 0 ? L("配置包已部分整理", "Config Partially Cleaned") : L("配置包整理完成", "Config Cleanup Complete"),
        tone: errors.length > 0 ? "warning" : "idle",
      });
      showToast(detail, errors.length > 0 ? "info" : "success");
      try {
        const refreshed = await checkStorageHealth({ path: storageStatus.value?.current_dir || "", refresh: true });
        if (refreshed.ok) {
          applyStorageStatus(asRecord(asRecord(refreshed.data).storage));
        }
      } catch {
        // 清理已成功，静默忽略紧随其后的健康检查刷新失败。
      }
    } catch (error) {
      const message = error instanceof Error ? error.message : L("整理配置包数据失败", "Failed to clean config package data");
      showToast(message, "error");
    } finally {
      cleaningStorage.value = false;
    }
  }

  return { storageStatus, cleaningStorage, applyStorageStatus, storageContextDetail, statusDetailWithStorage, storageStatusTone, checkCurrentStorageHealth, cleanupStorageNow, openStorageDirectory };
}
