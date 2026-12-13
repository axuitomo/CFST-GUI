import { L } from "../i18n";
import { formatColoChineseCountry } from "./coloCountry";

// 结果页「一键复制 IP」的 Top-N 设置（复用 localStorage 偏好层）与复制队列生成。
export const RESULT_COPY_SETTINGS_KEY = "cfst.result.copySettings.v1";
export const RESULT_COPY_CUSTOM_MAX = 9999;

export type ResultCopyTopMode = "all" | "5" | "10" | "15" | "custom";
export type ResultCopySpeedSource = "max" | "avg";

export const RESULT_COPY_TOP_OPTIONS: Array<{ label: string; value: ResultCopyTopMode }> = [
  { label: "不限", value: "all" },
  { label: "Top 5", value: "5" },
  { label: "Top 10", value: "10" },
  { label: "Top 15", value: "15" },
  { label: "自定义", value: "custom" },
];

export function resultCopyTopOptions(): Array<{ label: string; value: ResultCopyTopMode }> {
  return [
    { label: L("不限", "All"), value: "all" },
    { label: "Top 5", value: "5" },
    { label: "Top 10", value: "10" },
    { label: "Top 15", value: "15" },
    { label: L("自定义", "Custom"), value: "custom" },
  ];
}

export interface ResultCopyFormatOptions {
  includeChineseCountry: boolean;
  includeColo: boolean;
  includePort: boolean;
  includeSpeed: boolean;
  speedSource: ResultCopySpeedSource;
}

export interface ResultCopySettings extends ResultCopyFormatOptions {
  customCount: number;
  mode: ResultCopyTopMode;
}

export interface ResultCopyRow {
  address: string;
  colo?: string | null;
  download_mbps?: number | null;
  max_download_mbps?: number | null;
  source_port?: number | null;
  test_port?: number | null;
}

const DEFAULT_FORMAT_OPTIONS: ResultCopyFormatOptions = {
  includeChineseCountry: false,
  includeColo: false,
  includePort: true,
  includeSpeed: false,
  speedSource: "max",
};

const DEFAULT_SETTINGS: ResultCopySettings = {
  customCount: 10,
  mode: "all",
  ...DEFAULT_FORMAT_OPTIONS,
};

function normalizeMode(value: unknown): ResultCopyTopMode {
  return RESULT_COPY_TOP_OPTIONS.some((option) => option.value === value) ? (value as ResultCopyTopMode) : DEFAULT_SETTINGS.mode;
}

function normalizeSpeedSource(value: unknown): ResultCopySpeedSource {
  return value === "avg" ? "avg" : "max";
}

export function normalizeCopyFormatOptions(value?: boolean | Partial<ResultCopyFormatOptions> | null): ResultCopyFormatOptions {
  if (typeof value === "boolean") {
    return { ...DEFAULT_FORMAT_OPTIONS, includePort: value };
  }
  const source = value ?? {};
  return {
    includeChineseCountry: typeof source.includeChineseCountry === "boolean" ? source.includeChineseCountry : DEFAULT_FORMAT_OPTIONS.includeChineseCountry,
    includeColo: typeof source.includeColo === "boolean" ? source.includeColo : DEFAULT_FORMAT_OPTIONS.includeColo,
    includePort: typeof source.includePort === "boolean" ? source.includePort : DEFAULT_FORMAT_OPTIONS.includePort,
    includeSpeed: typeof source.includeSpeed === "boolean" ? source.includeSpeed : DEFAULT_FORMAT_OPTIONS.includeSpeed,
    speedSource: normalizeSpeedSource(source.speedSource),
  };
}

export function normalizeCopyCount(value: unknown): number {
  const parsed = Number.parseInt(String(value ?? ""), 10);
  if (!Number.isFinite(parsed) || parsed < 1) {
    return DEFAULT_SETTINGS.customCount;
  }
  return Math.min(parsed, RESULT_COPY_CUSTOM_MAX);
}

export function readResultCopySettings(): ResultCopySettings {
  try {
    const raw = window.localStorage.getItem(RESULT_COPY_SETTINGS_KEY);
    if (!raw) {
      return { ...DEFAULT_SETTINGS };
    }
    const parsed = JSON.parse(raw) as Partial<ResultCopySettings>;
    return {
      customCount: normalizeCopyCount(parsed.customCount),
      mode: normalizeMode(parsed.mode),
      ...normalizeCopyFormatOptions(parsed),
    };
  } catch {
    return { ...DEFAULT_SETTINGS };
  }
}

export function saveResultCopySettings(settings: ResultCopySettings) {
  try {
    const format = normalizeCopyFormatOptions(settings);
    window.localStorage.setItem(
      RESULT_COPY_SETTINGS_KEY,
      JSON.stringify({
        customCount: normalizeCopyCount(settings.customCount),
        ...format,
        mode: normalizeMode(settings.mode),
      }),
    );
  } catch {
    // 隐私模式或存储被禁用时只保留本次会话的选择。
  }
}

/** 0 表示不限制条数。 */
export function resolveCopyLimit(settings: Pick<ResultCopySettings, "customCount" | "mode">): number {
  if (settings.mode === "all") {
    return 0;
  }
  if (settings.mode === "custom") {
    return normalizeCopyCount(settings.customCount);
  }
  return Number(settings.mode);
}

export function normalizeCopyPort(port?: number | null): number | null {
  return typeof port === "number" && Number.isFinite(port) && port > 0 ? Math.trunc(port) : null;
}

export function formatAddressWithPort(address: string, port?: number | null): string {
  const trimmed = (address || "").trim();
  if (!trimmed) {
    return "";
  }
  const normalizedPort = normalizeCopyPort(port);
  if (normalizedPort === null) {
    return trimmed;
  }
  if (/\]:\d+$/.test(trimmed)) {
    return trimmed;
  }
  const firstColon = trimmed.indexOf(":");
  if (firstColon !== -1 && firstColon === trimmed.lastIndexOf(":") && /:\d+$/.test(trimmed)) {
    return trimmed;
  }
  if (trimmed.startsWith("[")) {
    return trimmed.includes("]") ? `${trimmed}:${normalizedPort}` : `[${trimmed}]:${normalizedPort}`;
  }
  if (trimmed.includes(":")) {
    return `[${trimmed}]:${normalizedPort}`;
  }
  return `${trimmed}:${normalizedPort}`;
}

function formatBaseTarget(row: ResultCopyRow, includePort: boolean): string {
  const address = (row.address || "").trim();
  if (!address) {
    return "";
  }
  if (!includePort) {
    return address;
  }
  const port = normalizeCopyPort(row.test_port) ?? normalizeCopyPort(row.source_port);
  return formatAddressWithPort(address, port);
}

function normalizeCopyColo(colo?: string | null): string {
  const trimmed = (colo || "").trim().toUpperCase();
  return trimmed && trimmed !== "N/A" ? trimmed : "";
}

function formatCopySpeed(row: ResultCopyRow, speedSource: ResultCopySpeedSource): string {
  const raw = speedSource === "avg" ? row.download_mbps : (row.max_download_mbps ?? row.download_mbps);
  return typeof raw === "number" && Number.isFinite(raw) && raw > 0 ? `${raw.toFixed(2)}MB/s` : "";
}

export function formatResultCopyTarget(row: ResultCopyRow, options: boolean | Partial<ResultCopyFormatOptions> = true): string {
  const format = normalizeCopyFormatOptions(options);
  const baseTarget = formatBaseTarget(row, format.includePort);
  if (!baseTarget) {
    return "";
  }
  const remarkParts: string[] = [];
  if (format.includeColo) {
    const colo = normalizeCopyColo(row.colo);
    if (colo) {
      remarkParts.push(colo);
    }
  }
  if (format.includeChineseCountry) {
    const country = formatColoChineseCountry(row.colo);
    if (country) {
      remarkParts.push(country);
    }
  }
  if (format.includeSpeed) {
    const speed = formatCopySpeed(row, format.speedSource);
    if (speed) {
      remarkParts.push(speed);
    }
  }
  return remarkParts.length > 0 ? `${baseTarget}#${remarkParts.join("-")}` : baseTarget;
}

/** 按当前展示顺序截取，同一目标地址只输出一次，一行一个。 */
export function buildCopyQueue(rows: ResultCopyRow[], settings: Pick<ResultCopySettings, "customCount" | "mode"> & Partial<ResultCopyFormatOptions>): string[] {
  const format = normalizeCopyFormatOptions(settings);
  const limit = resolveCopyLimit(settings);
  const queue: string[] = [];
  const seen = new Set<string>();
  for (const row of rows) {
    const dedupeKey = formatBaseTarget(row, format.includePort);
    if (!dedupeKey || seen.has(dedupeKey)) {
      continue;
    }
    const target = formatResultCopyTarget(row, format);
    if (!target) {
      continue;
    }
    seen.add(dedupeKey);
    queue.push(target);
    if (limit > 0 && queue.length >= limit) {
      break;
    }
  }
  return queue;
}
