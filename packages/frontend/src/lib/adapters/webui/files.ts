import { formatByteSize } from "../../app/labels";
import { commandResult } from "../../bridge/command";
import { MAX_CONFIG_ARCHIVE_BYTES, MAX_CONFIG_JSON_BYTES, MAX_SOURCE_CONTENT_BYTES } from "../../bridge/config/defaults";
import type { CommandResult, PathSelectionPayload } from "../../bridge/types";
import { isObject, toStringValue } from "../../bridge/values";
import { L } from "../../i18n";
import { browseWebUIPath, browseWebUIDirectory as pickWebUIDirectory, type WebUIFileList, type WebUIPickerResult } from "./directoryPicker";
import { sha256Hex } from "./sha256";
import { webUIFetch, webUIJSON, WebUIRequestError } from "./transport";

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

function pickBrowserFile(accept: string, signal?: AbortSignal): Promise<File | null> {
  const input = document.createElement("input");
  input.type = "file";
  input.accept = accept;
  return new Promise<File | null>((resolve) => {
    let settled = false;
    let focusTimer: ReturnType<typeof setTimeout> | null = null;
    const finish = (file: File | null) => {
      if (settled) {
        return;
      }
      settled = true;
      if (focusTimer !== null) {
        clearTimeout(focusTimer);
        focusTimer = null;
      }
      if (typeof window !== "undefined") {
        window.removeEventListener?.("focus", handleFocus);
      }
      signal?.removeEventListener?.("abort", handleAbort);
      resolve(file);
    };
    // Fallback for browsers/WebViews that do not emit input.oncancel when dismissing the OS picker.
    const handleFocus = () => {
      if (focusTimer !== null) {
        clearTimeout(focusTimer);
      }
      focusTimer = setTimeout(() => {
        if (!settled && !input.files?.[0]) {
          finish(null);
        }
      }, 350);
    };
    const handleAbort = () => finish(null);
    input.onchange = () => finish(input.files?.[0] || null);
    input.oncancel = () => finish(null);
    signal?.addEventListener?.("abort", handleAbort);
    if (typeof window !== "undefined") {
      window.addEventListener?.("focus", handleFocus);
    }
    input.click();
  });
}

async function selectBrowserFile(mode: string): Promise<CommandResult<PathSelectionPayload>> {
  const file = await pickBrowserFile(".zip,.json,application/zip,application/json");
  if (!file) {
    return commandResult("PATH_SELECTION_CANCELED", { canceled: true, mode }, { message: L("已取消选择文件。", "File selection canceled.") });
  }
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
    { message: isJSON ? L("已选择配置文件。", "Selected configuration file.") : L("已选择配置压缩包。", "Selected configuration archive.") },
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

async function uploadBrowserSourceFile(onStatus: (text: string) => void, signal?: AbortSignal): Promise<WebUIPickerResult | null> {
  const file = await pickBrowserFile(".txt,.csv,text/plain,text/csv,*/*", signal);
  if (!file || signal?.aborted) {
    return null;
  }
  if (file.size === 0) {
    throw new Error(L("不能上传空文件。", "Cannot upload an empty file."));
  }
  if (file.size > MAX_SOURCE_CONTENT_BYTES) {
    const limitMiB = MAX_SOURCE_CONTENT_BYTES / (1024 * 1024);
    throw new Error(L(`输入源文件超过 ${limitMiB} MiB 上限。`, `Source file exceeds ${limitMiB} MiB limit.`));
  }
  const sizeLabel = formatByteSize(file.size);
  onStatus(L("正在计算 SHA-256 校验值（{size}）...", "Calculating SHA-256 checksum ({size})...", { size: sizeLabel }));
  const buffer = await file.arrayBuffer();
  if (signal?.aborted) {
    return null;
  }
  const expectedSHA256 = (
    await sha256Hex(
      buffer,
      (ratio) => {
        if (ratio < 1) {
          const pct = Math.max(0, Math.min(99, Math.floor(ratio * 100)));
          onStatus(L("正在计算 SHA-256 校验值：{pct}%（{size}）...", "Calculating SHA-256 checksum: {pct}% ({size})...", { pct, size: sizeLabel }));
        }
      },
      signal,
    )
  ).toLowerCase();
  if (signal?.aborted) {
    return null;
  }

  onStatus(L("正在上传并校验：{name}（{size}）...", "Uploading and verifying: {name} ({size})...", { name: file.name, size: sizeLabel }));
  const response = await webUIFetch(`/api/files/upload?name=${encodeURIComponent(file.name)}`, {
    body: buffer,
    headers: {
      "Content-Type": "application/octet-stream",
      "X-Content-SHA256": expectedSHA256,
    },
    method: "POST",
    signal,
  });
  const payload = await webUIJSON<unknown>(response);
  if (!isObject(payload) || payload.ok !== true) {
    const message = isObject(payload) && payload.message ? toStringValue(payload.message) : L("上传输入源文件失败。", "Failed to upload source file.");
    throw new Error(message);
  }
  const actualSHA256 = toStringValue(payload.sha256).trim().toLowerCase();
  const actualSize = Number(payload.size);
  const hostPath = toStringValue(payload.path).trim();
  if (!hostPath || payload.verified !== true || actualSHA256 !== expectedSHA256 || actualSize !== buffer.byteLength) {
    throw new Error(L("上传后哈希或大小校验不一致，已放弃使用该路径。", "Post-upload hash or size verification mismatch; path rejected."));
  }
  return {
    deduplicated: Boolean(payload.deduplicated),
    display_name: toStringValue(payload.display_name).trim() || file.name,
    file_name: toStringValue(payload.file_name).trim() || file.name,
    path: hostPath,
    sha256: actualSHA256,
    size: actualSize,
    verified: true,
  };
}

export async function selectWebUIPath(payload: Record<string, unknown>) {
  const mode = toStringValue(payload.mode ?? payload.kind).trim() || "source_file";
  const title = toStringValue(payload.title);
  const defaultFileName = toStringValue(payload.default_file_name ?? payload.defaultFileName).trim() || "result.csv";
  if (mode === "config_archive_import" || mode === "config_import" || mode === "import_config") {
    return selectBrowserFile(mode);
  }
  if (mode === "source_file") {
    const selected = await browseWebUIPath({
      allowFiles: true,
      fetchList: fetchWebUIFileList,
      onUploadFile: uploadBrowserSourceFile,
      startPath: toStringValue(payload.current_path ?? payload.currentPath),
      title: title || L("选择服务端文件", "Select Server File"),
    });
    if (!selected) {
      return commandResult<PathSelectionPayload>("PATH_SELECTION_CANCELED", { canceled: true, mode }, { message: L("已取消选择文件。", "File selection canceled.") });
    }
    const message = selected.verified ? (selected.deduplicated ? L("已复用并校验宿主机文件。", "Reused and verified host file.") : L("已上传并校验到宿主机磁盘。", "Uploaded and verified on host disk.")) : L("已选择服务端文件。", "Selected server file.");
    return commandResult<PathSelectionPayload>(
      "PATH_SELECTED",
      {
        canceled: false,
        deduplicated: selected.deduplicated,
        display_name: selected.display_name,
        file_name: selected.file_name,
        mode,
        path: selected.path,
        sha256: selected.sha256,
        size: selected.size,
        verified: selected.verified,
      },
      { message },
    );
  }
  if (mode === "config_archive_export" || mode === "config_export" || mode === "export_file" || mode === "save_file") {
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

function fileNameFromContentDisposition(header: string | null): string {
  if (!header) {
    return "";
  }
  const utf8Match = header.match(/filename\*=UTF-8''([^;]+)/i);
  if (utf8Match?.[1]) {
    try {
      return decodeURIComponent(utf8Match[1].trim());
    } catch {
      return utf8Match[1].trim();
    }
  }
  const quotedMatch = header.match(/filename="([^"]+)"/i);
  if (quotedMatch?.[1]) {
    return quotedMatch[1].trim();
  }
  const bareMatch = header.match(/filename=([^;]+)/i);
  return bareMatch?.[1]?.trim() || "";
}

function leafNameOfPath(path: string): string {
  const parts = path
    .replace(/[\\/]+$/, "")
    .split(/[\\/]/)
    .filter(Boolean);
  return parts[parts.length - 1] || "download";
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
  } catch (error) {
    if (!(error instanceof WebUIRequestError) || error.status !== 400) {
      throw error;
    }
    const response = await webUIFetch(`/api/files/download?path=${encodeURIComponent(targetPath)}`, { method: "GET" });
    const blob = await response.blob();
    const fileName = fileNameFromContentDisposition(response.headers.get("content-disposition")) || leafNameOfPath(targetPath);
    triggerBlobDownload(fileName, blob);
  }
}
