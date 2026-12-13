import { L } from "../i18n";

// 结果页「列表显示」列可见性设置（纯展示偏好，存 localStorage，不进后端配置）。
export const RESULT_DISPLAY_COLUMNS_KEY = "cfst.result.columns.v1";

export type ResultDisplayColumnKey = "sourceDomain" | "sourcePort" | "testPort" | "colo" | "country" | "tcp" | "trace" | "avgSpeed" | "maxSpeed";

export interface ResultDisplayColumns {
  avgSpeed: boolean;
  colo: boolean;
  country: boolean;
  maxSpeed: boolean;
  sourceDomain: boolean;
  sourcePort: boolean;
  tcp: boolean;
  testPort: boolean;
  trace: boolean;
}

const DEFAULT_DISPLAY_COLUMNS: ResultDisplayColumns = {
  avgSpeed: true,
  colo: true,
  country: true,
  maxSpeed: true,
  sourceDomain: false,
  sourcePort: true,
  tcp: true,
  testPort: true,
  trace: true,
};

export function defaultResultDisplayColumns(): ResultDisplayColumns {
  return { ...DEFAULT_DISPLAY_COLUMNS };
}

export function normalizeResultDisplayColumns(value?: Partial<ResultDisplayColumns> | null): ResultDisplayColumns {
  const source = value ?? {};
  return {
    avgSpeed: typeof source.avgSpeed === "boolean" ? source.avgSpeed : DEFAULT_DISPLAY_COLUMNS.avgSpeed,
    colo: typeof source.colo === "boolean" ? source.colo : DEFAULT_DISPLAY_COLUMNS.colo,
    country: typeof source.country === "boolean" ? source.country : DEFAULT_DISPLAY_COLUMNS.country,
    maxSpeed: typeof source.maxSpeed === "boolean" ? source.maxSpeed : DEFAULT_DISPLAY_COLUMNS.maxSpeed,
    sourceDomain: typeof source.sourceDomain === "boolean" ? source.sourceDomain : DEFAULT_DISPLAY_COLUMNS.sourceDomain,
    sourcePort: typeof source.sourcePort === "boolean" ? source.sourcePort : DEFAULT_DISPLAY_COLUMNS.sourcePort,
    tcp: typeof source.tcp === "boolean" ? source.tcp : DEFAULT_DISPLAY_COLUMNS.tcp,
    testPort: typeof source.testPort === "boolean" ? source.testPort : DEFAULT_DISPLAY_COLUMNS.testPort,
    trace: typeof source.trace === "boolean" ? source.trace : DEFAULT_DISPLAY_COLUMNS.trace,
  };
}

export function resultDisplayColumnOptions(): Array<{ key: ResultDisplayColumnKey; label: string }> {
  return [
    { key: "sourceDomain", label: L("域名来源", "Domain Source") },
    { key: "sourcePort", label: L("输入源端口", "Source Port") },
    { key: "testPort", label: L("实际测速端口", "Test Port") },
    { key: "colo", label: L("地区", "Region") },
    { key: "country", label: L("国家/地区", "Country/Region") },
    { key: "tcp", label: "TCP" },
    { key: "trace", label: L("追踪", "Trace") },
    { key: "avgSpeed", label: L("平均速率", "Avg Speed") },
    { key: "maxSpeed", label: L("最高速率", "Max Speed") },
  ];
}

export function visibleResultDisplayColumnCount(columns: ResultDisplayColumns): number {
  return resultDisplayColumnOptions().filter((option) => columns[option.key]).length;
}

export function isDefaultResultDisplayColumns(columns: ResultDisplayColumns): boolean {
  return resultDisplayColumnOptions().every((option) => columns[option.key] === DEFAULT_DISPLAY_COLUMNS[option.key]);
}

function getStorage(): Storage | null {
  try {
    return typeof window === "undefined" ? null : window.localStorage;
  } catch {
    return null;
  }
}

export function readResultDisplayColumns(): ResultDisplayColumns {
  const store = getStorage();
  if (!store) {
    return defaultResultDisplayColumns();
  }
  let raw: string | null = null;
  try {
    raw = store.getItem(RESULT_DISPLAY_COLUMNS_KEY);
  } catch {
    return defaultResultDisplayColumns();
  }
  if (!raw) {
    return defaultResultDisplayColumns();
  }
  try {
    const parsed = JSON.parse(raw);
    if (!parsed || typeof parsed !== "object" || Array.isArray(parsed)) {
      return defaultResultDisplayColumns();
    }
    return normalizeResultDisplayColumns(parsed as Partial<ResultDisplayColumns>);
  } catch {
    return defaultResultDisplayColumns();
  }
}

export function saveResultDisplayColumns(columns: ResultDisplayColumns): void {
  const store = getStorage();
  if (!store) {
    return;
  }
  try {
    store.setItem(RESULT_DISPLAY_COLUMNS_KEY, JSON.stringify(normalizeResultDisplayColumns(columns)));
  } catch {
    // 隐私模式或配额受限时保留当前会话状态。
  }
}
