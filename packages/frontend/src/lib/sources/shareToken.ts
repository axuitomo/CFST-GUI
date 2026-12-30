// 无状态输入源分享口令编解码：结构瘦身（短元组 + 省略默认值）+ deflate-raw 压缩 + Base64URL。
import type { ColoFilterMode, SourceConfig, SourceIPMode } from "../bridge/types";
import { L } from "../i18n";
import type { SourceGroupIPMode } from "./groups";

const SHARE_PREFIX = "CFST1:";
const SHARE_VERSION = 1;
const MAX_DECOMPRESSED_BYTES = 4 * 1024 * 1024;

export interface SourceSharePayload {
  coloFilter: string;
  coloFilterMode: ColoFilterMode | "";
  groupName?: string;
  ipMode: SourceGroupIPMode;
  sources: SourceConfig[];
}

export interface DecodedSourceSharePayload {
  coloFilter: string;
  coloFilterMode: ColoFilterMode;
  groupName: string;
  ipMode: SourceIPMode;
  sources: SourceConfig[];
}

type CompactSourceTuple = [number, string, string?, number?, string?, number?];
type CompactGroupTuple = [number, number, string, number, string, CompactSourceTuple[]];

function encodeKind(kind: SourceConfig["kind"]): number {
  if (kind === "inline") return 1;
  if (kind === "file") return 2;
  return 0;
}

function decodeKind(code: unknown): SourceConfig["kind"] {
  if (code === 1) return "inline";
  if (code === 2) return "file";
  return "url";
}

function sourceTarget(source: SourceConfig): string {
  if (source.kind === "inline") return (source.content || "").trim();
  if (source.kind === "file") return (source.path || "").trim();
  return (source.url || "").trim();
}

function trimTupleTail<T extends unknown[]>(tuple: T, defaults: unknown[]): unknown[] {
  let end = tuple.length;
  while (end > 2 && tuple[end - 1] === defaults[end - 1]) {
    end -= 1;
  }
  return tuple.slice(0, end);
}

function bytesToBase64Url(bytes: Uint8Array): string {
  let binary = "";
  const chunkSize = 0x8000;
  for (let i = 0; i < bytes.length; i += chunkSize) {
    binary += String.fromCharCode(...bytes.subarray(i, i + chunkSize));
  }
  return btoa(binary).replace(/\+/g, "-").replace(/\//g, "_").replace(/=+$/g, "");
}

function base64UrlToBytes(input: string): Uint8Array {
  const normalized = input.replace(/-/g, "+").replace(/_/g, "/");
  const padding = normalized.length % 4 === 0 ? "" : "=".repeat(4 - (normalized.length % 4));
  const binary = atob(normalized + padding);
  const bytes = new Uint8Array(binary.length);
  for (let i = 0; i < binary.length; i += 1) {
    bytes[i] = binary.charCodeAt(i);
  }
  return bytes;
}

async function compressDeflateRaw(raw: Uint8Array): Promise<Uint8Array | null> {
  if (typeof CompressionStream === "undefined") {
    return null;
  }
  try {
    const stream = new CompressionStream("deflate-raw");
    const readPromise = new Response(stream.readable).arrayBuffer();
    const writer = stream.writable.getWriter();
    await writer.write(new Uint8Array(raw));
    await writer.close();
    const buffer = await readPromise;
    return new Uint8Array(buffer);
  } catch {
    return null;
  }
}

async function decompressDeflateRaw(compressed: Uint8Array): Promise<Uint8Array> {
  if (typeof DecompressionStream === "undefined") {
    throw new Error(L("当前运行环境不支持解压压缩口令。", "Current runtime does not support decompressing compressed share tokens."));
  }
  const stream = new DecompressionStream("deflate-raw");
  const writer = stream.writable.getWriter();
  const reader = stream.readable.getReader();
  const writePromise = writer
    .write(new Uint8Array(compressed))
    .then(() => writer.close())
    .catch((err) => err);
  const chunks: Uint8Array[] = [];
  let totalBytes = 0;
  try {
    while (true) {
      const { done, value } = await reader.read();
      if (done) {
        break;
      }
      if (!value || value.byteLength === 0) {
        continue;
      }
      totalBytes += value.byteLength;
      if (totalBytes > MAX_DECOMPRESSED_BYTES) {
        const error = new Error(L("分享口令解压后超过 4 MiB 安全上限。", "Share token exceeds 4 MiB decompressed size limit."));
        await reader.cancel(error).catch(() => undefined);
        await writer.abort(error).catch(() => undefined);
        throw error;
      }
      chunks.push(value);
    }
  } finally {
    reader.releaseLock();
  }
  const writeErr = await writePromise;
  if (writeErr) {
    throw writeErr;
  }
  const result = new Uint8Array(totalBytes);
  let offset = 0;
  for (const chunk of chunks) {
    result.set(chunk, offset);
    offset += chunk.byteLength;
  }
  return result;
}

export async function encodeSourceShareToken(payload: SourceSharePayload): Promise<string> {
  const groupModeCode = payload.ipMode === "mcis" ? 1 : 0;
  const groupColoFilter = (payload.coloFilter || "").trim();
  const groupColoModeCode = payload.coloFilterMode === "deny" ? 1 : 0;
  const groupName = (payload.groupName || "").trim();
  const compactSources: CompactSourceTuple[] = [];

  for (const source of payload.sources) {
    const target = sourceTarget(source);
    if (!target) {
      continue;
    }
    const flags = (source.enabled !== false ? 1 : 0) | (source.colo_filter_mode === "deny" ? 2 : 0);
    const rawColo = (source.colo_filter || "").trim();
    const sourceColo = rawColo === groupColoFilter ? "" : rawColo;
    const ipLimit = Number.isFinite(source.ip_limit) && source.ip_limit > 0 ? Math.trunc(source.ip_limit) : -1;
    compactSources.push(trimTupleTail([encodeKind(source.kind), target, (source.name || "").trim(), flags, sourceColo, ipLimit], [0, "", "", 1, "", -1]) as CompactSourceTuple);
  }

  if (compactSources.length === 0) {
    throw new Error(L("当前没有可分享的有效输入源。", "No valid sources available to share."));
  }

  const compactGroup: CompactGroupTuple = [SHARE_VERSION, groupModeCode, groupColoFilter, groupColoModeCode, groupName, compactSources];
  const rawBytes = new TextEncoder().encode(JSON.stringify(compactGroup));
  const compressed = await compressDeflateRaw(rawBytes);
  if (compressed && compressed.length < rawBytes.length) {
    return `${SHARE_PREFIX}z${bytesToBase64Url(compressed)}`;
  }
  return `${SHARE_PREFIX}r${bytesToBase64Url(rawBytes)}`;
}

export async function decodeSourceShareToken(token: string): Promise<DecodedSourceSharePayload> {
  const trimmed = (token || "").trim();
  if (!trimmed.startsWith(SHARE_PREFIX)) {
    throw new Error(L("无效的分享口令：缺少 CFST1: 前缀。", "Invalid share token: missing CFST1: prefix."));
  }
  const body = trimmed.slice(SHARE_PREFIX.length);
  if (body.length < 2) {
    throw new Error(L("分享口令内容不完整。", "Incomplete share token."));
  }
  const modeFlag = body[0];
  const encoded = body.slice(1);
  if (modeFlag !== "z" && modeFlag !== "r") {
    throw new Error(L("分享口令格式不受支持。", "Unsupported share token format."));
  }
  const bytes = base64UrlToBytes(encoded);
  const plainBytes = modeFlag === "z" ? await decompressDeflateRaw(bytes) : bytes;
  const parsed = JSON.parse(new TextDecoder().decode(plainBytes)) as unknown;
  if (!Array.isArray(parsed) || parsed.length < 6 || parsed[0] !== SHARE_VERSION) {
    throw new Error(L("分享口令版本或结构无效。", "Invalid share token version or structure."));
  }
  const ipMode: SourceIPMode = parsed[1] === 1 ? "mcis" : "traverse";
  const coloFilter = typeof parsed[2] === "string" ? parsed[2].trim() : "";
  const coloFilterMode: ColoFilterMode = parsed[3] === 1 ? "deny" : "allow";
  const groupName = typeof parsed[4] === "string" ? parsed[4].trim() : "";
  const rawItems = Array.isArray(parsed[5]) ? parsed[5] : [];
  const seed = Date.now();
  const sources: SourceConfig[] = [];
  for (let index = 0; index < rawItems.length; index += 1) {
    const entry = rawItems[index];
    if (!Array.isArray(entry) || entry.length < 2) {
      continue;
    }
    const kind = decodeKind(entry[0]);
    const target = typeof entry[1] === "string" ? entry[1].trim() : "";
    if (!target) {
      continue;
    }
    const name = typeof entry[2] === "string" && entry[2].trim() ? entry[2].trim() : L(`导入源 ${index + 1}`, `Imported Source ${index + 1}`);
    const flags = typeof entry[3] === "number" ? entry[3] : 1;
    const enabled = (flags & 1) !== 0;
    const itemColoMode: ColoFilterMode = (flags & 2) !== 0 ? "deny" : "allow";
    const itemColoFilter = typeof entry[4] === "string" && entry[4].trim() ? entry[4].trim() : coloFilter;
    const ipLimit = typeof entry[5] === "number" && Number.isFinite(entry[5]) && entry[5] > 0 ? Math.trunc(entry[5]) : -1;
    sources.push({
      colo_filter: itemColoFilter,
      colo_filter_mode: itemColoMode,
      content: kind === "inline" ? target : "",
      enabled,
      id: `source-${seed}-${index + 1}`,
      ip_limit: ipLimit,
      ip_mode: ipMode,
      kind,
      last_fetched_at: "",
      last_fetched_count: 0,
      name,
      path: kind === "file" ? target : "",
      status_text: "",
      url: kind === "url" ? target : "",
    });
  }
  if (sources.length === 0) {
    throw new Error(L("分享口令中不包含有效输入源。", "Share token contains no valid sources."));
  }
  return { coloFilter, coloFilterMode, groupName, ipMode, sources };
}
