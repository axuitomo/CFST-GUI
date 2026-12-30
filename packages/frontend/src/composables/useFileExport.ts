// 文件导出/导入域：路径选择、日志/诊断包/配置压缩包导出与配置导入。
// 从 App.vue 原样迁出；跨域回调经 deps 注入。
import { ref, type Ref } from "vue";
import { currentBridgeMode, exportConfigArchive, exportDebugLog, exportDiagnosticPackage, importConfigArchive, normalizeConfigSnapshot, openLogDirectory, openPath, selectPath, type PathSelectionPayload, type StorageStatus, type TaskTone } from "../lib/bridge";
import { formatLocalDateCompact } from "../lib/app/time";
import { asRecord, asString } from "../lib/app/valueCoerce";
import { L } from "../lib/i18n";
import { requestConfirm } from "./useAppDialog";
import type { SettingsForm } from "../lib/config/settingsForm";
import type { ToastTone, ViewName } from "../lib/app/types";
import type { buildConfigSnapshot as buildConfigSnapshotFrom } from "../lib/config/snapshotBuild";
import type { SourceDraft } from "./useSources";
export interface FileExportDeps {
  settings: SettingsForm;
  sources: Ref<SourceDraft[]>;
  configPath: Ref<string>;
  storageStatus: Ref<StorageStatus | null>;
  isAndroidApp: () => boolean;
  buildConfigSnapshot: () => ReturnType<typeof buildConfigSnapshotFrom>;
  applyConfigSnapshot: (snapshot: ReturnType<typeof normalizeConfigSnapshot>) => void;
  applySourceProfileStore: (value: unknown) => void;
  markSourceSaveBaselines: () => void;
  applyStorageStatus: (value: unknown) => void;
  refreshSchedulerStatus?: () => Promise<void>;
  markPersistedFromBackend?: () => void;
  onExportTargetSelected?: () => void | Promise<void>;
  onSourceMutated?: (reason: string) => void;
  applyNavigation: (view: ViewName) => void;
  appendLog: (event: string, payload: unknown) => void;
  showToast: (message: string, tone?: ToastTone) => void;
  setStatus: (next: { title: string; detail: string; tone: TaskTone }) => void;
}
const ANDROID_LOG_EXPORT_URI_KEY = "cfst-android-log-export-target-uri";

function readStoredAndroidLogExportTargetUri() {
  if (typeof localStorage === "undefined") {
    return "";
  }
  try {
    return (localStorage.getItem(ANDROID_LOG_EXPORT_URI_KEY) || "").trim();
  } catch {
    return "";
  }
}

function writeStoredAndroidLogExportTargetUri(uri: string) {
  if (typeof localStorage === "undefined") {
    return;
  }
  try {
    if (uri) {
      localStorage.setItem(ANDROID_LOG_EXPORT_URI_KEY, uri);
    } else {
      localStorage.removeItem(ANDROID_LOG_EXPORT_URI_KEY);
    }
  } catch {
    // Ignore storage errors (private mode / quota).
  }
}

export function useFileExport(deps: FileExportDeps) {
  const { settings, sources, configPath, storageStatus, isAndroidApp, buildConfigSnapshot, applyConfigSnapshot, applySourceProfileStore, markSourceSaveBaselines, applyStorageStatus, refreshSchedulerStatus, markPersistedFromBackend, onExportTargetSelected, applyNavigation, appendLog, showToast, setStatus } = deps;
  const androidLogExportTargetUri = ref(readStoredAndroidLogExportTargetUri());

  function selectedPathValue(data: PathSelectionPayload) {
    return asString(data.path || data.directory || data.uri || data.target_uri).trim();
  }

  function pathLeafName(rawPath: string) {
    const normalized = rawPath
      .trim()
      .replace(/[?#].*$/, "")
      .replace(/[\\/]+$/, "");
    if (!normalized) {
      return "";
    }
    const browserDownloadPrefix = "browser-download:";
    const value = normalized.startsWith(browserDownloadPrefix) ? normalized.slice(browserDownloadPrefix.length) : normalized;
    const parts = value.split(/[\\/]/).filter(Boolean);
    return parts.length > 0 ? parts[parts.length - 1] : "";
  }

  async function selectAndroidLogExportTarget(defaultFileName: string, title: string): Promise<string | null> {
    try {
      const result = await selectPath({
        current_path: androidLogExportTargetUri.value,
        default_file_name: defaultFileName,
        mode: "export_target",
        title,
      });
      appendLog("bridge.select_log_export_target", result);
      const data = asRecord(result.data) as PathSelectionPayload;
      if (!result.ok) {
        showToast(result.message || L("选择日志导出目录失败", "Failed to choose log export directory"), "error");
        return null;
      }
      if (data.canceled) {
        return null;
      }
      const targetUri = asString(data.target_uri || data.uri || data.androidExportUri).trim();
      if (!targetUri) {
        showToast(L("未获取到日志导出目录", "No log export directory selected"), "error");
        return null;
      }
      androidLogExportTargetUri.value = targetUri;
      writeStoredAndroidLogExportTargetUri(targetUri);
      return targetUri;
    } catch (error) {
      showToast(error instanceof Error ? error.message : L("选择日志导出目录失败", "Failed to choose log export directory"), "error");
      return null;
    }
  }

  async function selectSourceFile(sourceId: string) {
    const source = sources.value.find((entry) => entry.id === sourceId);
    if (!source) {
      return;
    }

    try {
      const result = await selectPath({
        current_path: source.path,
        mode: "source_file",
        title: L("选择输入源文件", "Select Source File"),
      });
      appendLog("bridge.select_source_file", result);
      const data = asRecord(result.data) as PathSelectionPayload;
      if (!result.ok) {
        showToast(result.message || L("选择输入源文件失败", "Failed to select source file"), "error");
        return;
      }
      if (data.canceled) {
        return;
      }

      const path = selectedPathValue(data);
      if (!path) {
        const message = asString(data.content).trim()
          ? L("本地文件输入源仅保存文件路径，不再转为内联正文，请直接选择文件或上传到服务目录。", "File sources store only a file path and are never converted to inline content. Pick a file directly or upload it to the service directory.")
          : L("未获取到文件路径", "No file path returned");
        showToast(message, "error");
        return;
      }
      source.kind = "file";
      source.path = path;
      source.content = "";
      source.url = "";
      const displayName = asString(data.display_name || data.file_name).trim();
      const shortHash = asString(data.sha256).trim().slice(0, 12);
      if (data.verified && shortHash) {
        const label = displayName || pathLeafName(path);
        source.status_text = data.deduplicated
          ? L("已复用并校验文件：{name}（SHA-256: {hash}）", "Reused and verified file: {name} (SHA-256: {hash})", { name: label, hash: shortHash })
          : L("已上传并校验文件：{name}（SHA-256: {hash}）", "Uploaded and verified file: {name} (SHA-256: {hash})", { name: label, hash: shortHash });
        deps.onSourceMutated?.("select_source_file");
        showToast(data.deduplicated ? L("已复用并校验宿主机文件", "Host file reused and verified") : L("已上传并校验到宿主机磁盘", "Uploaded and verified on host disk"), "success");
        return;
      }
      if (displayName) {
        source.status_text = L("已选择文件：{name}", "Selected file: {name}", { name: displayName });
      }
      deps.onSourceMutated?.("select_source_file");
      showToast(L("已选择输入源文件", "Source file selected"), "success");
    } catch (error) {
      showToast(error instanceof Error ? error.message : L("选择输入源文件失败", "Failed to select source file"), "error");
    }
  }

  async function selectExportTarget() {
    try {
      const result = await selectPath({
        current_path: settings.exportTargetUri.trim() || settings.exportTargetDir,
        default_file_name: settings.exportFileName.trim() || "result.csv",
        mode: "export_target",
        title: isAndroidApp() ? L("选择 Android SAF 导出目录", "Select Android SAF Export Directory") : L("选择导出目录", "Select Export Directory"),
      });
      appendLog("bridge.select_export_target", result);
      const data = asRecord(result.data) as PathSelectionPayload;
      if (!result.ok) {
        showToast(result.message || L("选择导出位置失败", "Failed to select export location"), "error");
        return;
      }
      if (data.canceled) {
        return;
      }

      const targetUri = asString(data.target_uri || data.uri).trim();
      if (targetUri) {
        settings.exportTargetUri = targetUri;
        settings.exportTargetDir = "";
        void onExportTargetSelected?.();
        showToast(isAndroidApp() ? L("已选择 Android SAF 导出目录", "Android SAF export directory selected") : L("已选择导出目录", "Export directory selected"), "success");
        return;
      }

      const selected = selectedPathValue(data);
      if (!selected) {
        showToast(L("未获取到导出位置", "No export location selected"), "error");
        return;
      }
      settings.exportTargetDir = asString(data.directory || data.path || selected).trim();
      if (data.file_name) {
        settings.exportFileName = data.file_name;
      }
      settings.exportTargetUri = "";
      void onExportTargetSelected?.();
      showToast(L("已选择导出位置", "Export location selected"), "success");
    } catch (error) {
      showToast(error instanceof Error ? error.message : L("选择导出位置失败", "Failed to select export location"), "error");
    }
  }

  async function importConfigFromFile() {
    try {
      const result = await selectPath({
        current_path: configPath.value,
        mode: "config_archive_import",
        title: L("加载配置压缩包", "Load Config Archive"),
      });
      appendLog("bridge.import_config", result);
      const data = asRecord(result.data) as PathSelectionPayload;
      if (!result.ok) {
        showToast(result.message || L("导入配置失败", "Failed to import configuration"), "error");
        return;
      }
      if (data.canceled) {
        return;
      }

      const imported = await importConfigArchive({
        content: data.content,
        content_base64: data.content_base64,
        current_config_snapshot: buildConfigSnapshot(),
        path: selectedPathValue(data),
      });
      appendLog("bridge.import_config_archive", imported);
      if (!imported.ok) {
        showToast(imported.message || L("导入配置失败", "Failed to import configuration"), "error");
        return;
      }
      applyImportedConfigData(imported.data);
      applyNavigation("settings");
      showToast(imported.message || L("配置已导入，原配置已备份", "Configuration imported; previous config backed up"), "success");
    } catch (error) {
      showToast(error instanceof Error ? error.message : L("导入配置失败", "Failed to import configuration"), "error");
    }
  }

  async function exportCurrentDebugLog() {
    const targetUri = isAndroidApp() ? await selectAndroidLogExportTarget("cfip-log.txt", L("选择日志导出目录", "Select Log Export Directory")) : currentBridgeMode() === "webui" ? "browser-download:cfip-log.txt" : "";
    if (isAndroidApp() && !targetUri) {
      return;
    }
    try {
      const result = await exportDebugLog({
        config: buildConfigSnapshot(),
        ...(targetUri ? { target_uri: targetUri } : {}),
      });
      appendLog("bridge.export_debug_log", result);
      if (!result.ok) {
        showToast(result.message || L("调试日志导出失败", "Failed to export debug log"), "error");
        return;
      }
      const data = asRecord(result.data);
      const target = asString(data.path || data.target_uri || data.targetUri || data.file_name || data.fileName).trim();
      setStatus({
        detail: target ? L("调试日志已导出到 {target}。", "Debug log exported to {target}.", { target }) : result.message || L("调试日志已导出。", "Debug log exported."),
        title: L("调试日志已导出", "Debug Log Exported"),
        tone: "completed",
      });
      showToast(result.message || L("调试日志已导出", "Debug log exported"), "success");
    } catch (error) {
      showToast(error instanceof Error ? error.message : L("调试日志导出失败", "Failed to export debug log"), "error");
    }
  }

  async function exportCurrentDiagnosticPackage() {
    const targetUri = isAndroidApp() ? await selectAndroidLogExportTarget("cfst-diagnostics.zip", L("选择诊断包导出目录", "Select Diagnostic Package Directory")) : currentBridgeMode() === "webui" ? "browser-download:cfst-diagnostics.zip" : "";
    if (isAndroidApp() && !targetUri) {
      return;
    }
    try {
      const result = await exportDiagnosticPackage({
        config: buildConfigSnapshot(),
        ...(targetUri ? { target_uri: targetUri } : {}),
      });
      appendLog("bridge.export_diagnostic_package", result);
      if (!result.ok) {
        showToast(result.message || L("诊断包导出失败", "Failed to export diagnostic package"), "error");
        return;
      }
      const data = asRecord(result.data);
      const target = asString(data.path || data.target_uri || data.targetUri || data.file_name || data.fileName).trim();
      setStatus({
        detail: target ? L("诊断包已导出到 {target}。", "Diagnostic package exported to {target}.", { target }) : result.message || L("诊断包已导出。", "Diagnostic package exported."),
        title: L("诊断包已导出", "Diagnostic Package Exported"),
        tone: "completed",
      });
      showToast(result.message || L("诊断包已导出", "Diagnostic package exported"), "success");
    } catch (error) {
      showToast(error instanceof Error ? error.message : L("诊断包导出失败", "Failed to export diagnostic package"), "error");
    }
  }

  async function openCurrentLogDirectory() {
    if (isAndroidApp()) {
      const targetUri = androidLogExportTargetUri.value;
      if (!targetUri) {
        showToast(L("请先导出调试日志或诊断包以定位日志目录。", "Export a debug log or diagnostic package first to locate the directory."), "info");
        return;
      }
      try {
        await openPath(targetUri);
        setStatus({
          detail: L("Android 日志导出目录：{target}", "Android log export directory: {target}", { target: targetUri }),
          title: L("日志导出目录", "Log Export Directory"),
          tone: "completed",
        });
        showToast(L("已打开 Android 日志导出目录", "Opened Android log export directory"), "success");
      } catch (error) {
        showToast(error instanceof Error ? error.message : L("打开导出目录失败", "Failed to open export directory"), "error");
      }
      return;
    }
    try {
      const result = await openLogDirectory({
        config: buildConfigSnapshot(),
      });
      appendLog("bridge.open_log_directory", result);
      const data = asRecord(result.data);
      const target = asString(data.path || data.directory).trim();
      if (!result.ok) {
        showToast(result.message || L("打开日志目录失败", "Failed to open log directory"), "error");
        return;
      }
      setStatus({
        detail: target ? `${result.message || L("日志目录已定位。", "Log directory located.")} ${target}` : result.message || L("日志目录已定位。", "Log directory located."),
        title: L("日志目录", "Log Directory"),
        tone: "completed",
      });
      showToast(result.message || (target ? L("日志目录：{target}", "Log directory: {target}", { target }) : L("日志目录已定位", "Log directory located")), "success");
    } catch (error) {
      showToast(error instanceof Error ? error.message : L("打开日志目录失败", "Failed to open log directory"), "error");
    }
  }

  async function exportConfigToFile() {
    const confirmed = await requestConfirm({
      cancelText: L("取消", "Cancel"),
      confirmText: L("继续导出", "Continue Export"),
      message: L("导出的配置压缩包包含完整 Cloudflare Token 和 WebDAV 凭据。请确认目标位置可信。", "The exported config archive includes full API tokens and WebDAV credentials. Ensure the destination is trusted."),
      title: L("导出配置压缩包", "Export Config Archive"),
      tone: "warning",
    });
    if (!confirmed) {
      return;
    }
    try {
      const result = await selectPath({
        current_path: storageStatus.value?.current_dir || configPath.value,
        default_file_name: `cfst-gui-config-${formatLocalDateCompact()}.zip`,
        mode: "config_archive_export",
        title: L("导出配置压缩包", "Export Config Archive"),
      });
      appendLog("bridge.select_config_archive_export", result);
      const data = asRecord(result.data) as PathSelectionPayload;
      if (!result.ok || data.canceled) {
        return;
      }
      const targetUri = asString(data.target_uri || data.uri).trim();
      const targetPath = targetUri ? "" : selectedPathValue(data);
      const exported = await exportConfigArchive({
        config_snapshot: buildConfigSnapshot(),
        path: targetPath,
        target_uri: targetUri,
      });
      appendLog("bridge.export_config_archive", exported);
      if (!exported.ok) {
        showToast(exported.message || L("配置导出失败", "Failed to export configuration"), "error");
        return;
      }
      showToast(L("配置压缩包已导出", "Config archive exported"), "success");
    } catch (error) {
      showToast(error instanceof Error ? error.message : L("配置导出失败", "Failed to export configuration"), "error");
    }
  }

  function applyImportedConfigData(value: unknown) {
    const data = asRecord(value);
    applyConfigSnapshot(normalizeConfigSnapshot(data.config_snapshot || data.configSnapshot || {}));
    if (data.source_profiles || data.sourceProfiles) {
      applySourceProfileStore(data.source_profiles || data.sourceProfiles);
    }
    markSourceSaveBaselines();
    markPersistedFromBackend?.();
    if (data.storage) {
      applyStorageStatus(data.storage);
    }
    configPath.value = asString(data.configPath || data.config_path || configPath.value);
    void refreshSchedulerStatus?.();
  }

  return { androidLogExportTargetUri, selectedPathValue, pathLeafName, selectAndroidLogExportTarget, selectSourceFile, selectExportTarget, importConfigFromFile, exportCurrentDebugLog, exportCurrentDiagnosticPackage, openCurrentLogDirectory, exportConfigToFile, applyImportedConfigData };
}
