import { commandResult } from "../../bridge/command";
import { MAX_CONFIG_ARCHIVE_BYTES, MAX_CONFIG_JSON_BYTES, MAX_INLINE_SOURCE_BYTES } from "../../bridge/config/defaults";
import type { CommandResult, PathSelectionPayload } from "../../bridge/types";
import { toStringValue } from "../../bridge/values";
import { L } from "../../i18n";
import { browseWebUIDirectory as pickWebUIDirectory, type WebUIFileList } from "./directoryPicker";
import { ensureWebUIToken, webUIFetch, webUIJSON } from "./transport";

function arrayBufferToBase64(buffer: ArrayBuffer) {
  const bytes = new Uint8Array(buffer);
  let binary = "";
  const chunkSize = 0x8000;
  for (let index = 0; index < bytes.length; index += chunkSize) {
    const chunk = bytes.subarray(index, index + chunkSize);
    binary += String.fromCharCode(...chunk);
  }
  return btoa(binary);
}

function triggerBlobDownload(fileName: string, blob: Blob) {
  const link = document.createElement("a");
  const objectURL = URL.createObjectURL(blob);
  link.href = objectURL;
  link.download = fileName || "download";
  document.body.appendChild(link);
  link.click();
  link.remove();
  // Defer revocation so browsers do not abort large downloads before reading the Blob.
  globalThis.setTimeout(() => URL.revokeObjectURL(objectURL), 1000);
}

function base64ToUint8Array(contentBase64: string) {
  const binary = atob(contentBase64);
  const bytes = new Uint8Array(binary.length);
  for (let index = 0; index < binary.length; index += 1) {
    bytes[index] = binary.charCodeAt(index);
  }
  return bytes;
}

export function downloadBase64File(fileName: string, contentBase64: string, mimeType = "application/octet-stream") {
  triggerBlobDownload(fileName, new Blob([base64ToUint8Array(contentBase64)], { type: mimeType }));
}

export function downloadBlobFile(fileName: string, content: string, mimeType = "application/octet-stream") {
  triggerBlobDownload(fileName, new Blob([content], { type: mimeType }));
}

async function selectBrowserFile(mode: string): Promise<CommandResult<PathSelectionPayload>> {
  const input = document.createElement("input");
  input.type = "file";
  input.accept = mode === "config_archive_import" ? ".zip,.json,application/zip,application/json" : ".txt,.csv,text/plain,text/csv,*/*";
  const file = await new Promise<File | null>((resolve) => {
    input.onchange = () => resolve(input.files?.[0] || null);
    input.click();
  });
  if (!file) {
    return commandResult("PATH_SELECTION_CANCELED", { canceled: true, mode }, { message: L("已取消选择文件。", "File selection canceled.") });
  }
  if (mode === "config_archive_import") {
    const isJSON = file.name.toLowerCase().endsWith(".json") || file.type === "application/json";
    const maxBytes = isJSON ? MAX_CONFIG_JSON_BYTES : MAX_CONFIG_ARCHIVE_BYTES;
    if (file.size > maxBytes) {
      const limitMiB = maxBytes / (1024 * 1024);
      return commandResult(
        "CONFIG_ARCHIVE_TOO_LARGE",
        { canceled: false, mode },
        {
          message: isJSON ? L(`配置文件超过 ${limitMiB} MiB 上限。`, `Config file exceeds ${limitMiB} MiB limit.`) : L(`配置压缩包超过 ${limitMiB} MiB 上限。`, `Config archive exceeds ${limitMiB} MiB limit.`),
          ok: false,
        },
      );
    }
    return commandResult(
      "PATH_SELECTED",
      {
        canceled: false,
        content_base64: arrayBufferToBase64(await file.arrayBuffer()),
        display_name: file.name,
        file_name: file.name,
        mode,
        path: `browser-upload:${file.name}`,
      },
      { message: L("已选择配置压缩包。", "Selected configuration archive.") },
    );
  }
  if (file.size > MAX_INLINE_SOURCE_BYTES) {
    return commandResult(
      "SOURCE_FILE_TOO_LARGE",
      { canceled: false, mode },
      {
        message: L(`浏览器内联输入源超过 ${MAX_INLINE_SOURCE_BYTES / (1024 * 1024)} MiB 上限，请改用 URL 来源或服务端本地文件。`, `Inline source exceeds ${MAX_INLINE_SOURCE_BYTES / (1024 * 1024)} MiB limit; use a URL source or server-side local file instead.`),
        ok: false,
      },
    );
  }
  return commandResult(
    "PATH_SELECTED",
    {
      canceled: false,
      content: await file.text(),
      display_name: file.name,
      file_name: file.name,
      mode,
      path: `browser-upload:${file.name}`,
    },
    { message: L("已选择输入源文件。", "Selected source file.") },
  );
}

async function fetchWebUIFileList(path: string): Promise<WebUIFileList> {
  const query = path ? `?path=${encodeURIComponent(path)}` : "";
  const response = await webUIFetch(`/api/files/list${query}`, { method: "GET" });
  return (await webUIJSON(response)) as WebUIFileList;
}

// 薄调用：实现与样式在 adapters/webui/directoryPicker（S2 字符串代码歼灭），
// 这里只注入带令牌与重试的目录列表读取器。
function browseWebUIDirectory(startPath: string, title: string) {
  return pickWebUIDirectory(startPath, title, fetchWebUIFileList);
}

export async function selectWebUIPath(payload: Record<string, unknown>) {
  const mode = toStringValue(payload.mode ?? payload.kind).trim() || "source_file";
  const title = toStringValue(payload.title);
  const defaultFileName = toStringValue(payload.default_file_name ?? payload.defaultFileName).trim() || "result.csv";
  if (mode === "source_file" || mode === "config_archive_import" || mode === "config_import" || mode === "import_config") {
    return selectBrowserFile(mode === "config_archive_import" || mode === "config_import" || mode === "import_config" ? "config_archive_import" : mode);
  }
  if (mode === "config_archive_export" || mode === "config_export" || mode === "save_file") {
    return commandResult<PathSelectionPayload>(
      "PATH_SELECTED",
      {
        canceled: false,
        file_name: defaultFileName,
        mode,
        target_uri: `browser-download:${defaultFileName}`,
      },
      { message: L("已选择浏览器下载。", "Selected browser download.") },
    );
  }
  const selected = await browseWebUIDirectory(toStringValue(payload.current_path ?? payload.currentPath), title || L("选择服务端目录", "Select Server Directory"));
  if (!selected) {
    return commandResult<PathSelectionPayload>("PATH_SELECTION_CANCELED", { canceled: true, mode }, { message: L("已取消选择目录。", "Directory selection canceled.") });
  }
  return commandResult<PathSelectionPayload>(
    "PATH_SELECTED",
    {
      canceled: false,
      directory: selected,
      mode,
      path: selected,
    },
    { message: L("已选择服务端目录。", "Selected server directory.") },
  );
}

export async function openWebUIPath(targetPath: string) {
  if (/^https?:\/\//i.test(targetPath)) {
    window.open(targetPath, "_blank", "noopener,noreferrer");
    return;
  }
  try {
    await fetchWebUIFileList(targetPath);
    await browseWebUIDirectory(targetPath, L("浏览服务端目录", "Browse Server Directory"));
    return;
  } catch {
    const token = await ensureWebUIToken();
    window.open(`/api/files/download?path=${encodeURIComponent(targetPath)}${token ? `&token=${encodeURIComponent(token)}` : ""}`, "_blank", "noopener,noreferrer");
  }
}
