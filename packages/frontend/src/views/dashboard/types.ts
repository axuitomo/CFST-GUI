export interface ActivityEntry {
  count: number;
  detail: string;
  title: string;
  ts: string;
}

export interface SummaryStats {
  accepted: number;
  downloadTarget: number;
  exported: number;
  failed: number;
  filtered: number;
  invalid: number;
  passed: number;
  processed: number;
  total: number;
}

export interface ProcessEntry {
  detail: string;
  id: number;
  stage: string;
  title: string;
  tone: "success" | "error" | "running" | "info" | "warning";
  ts: string;
}

export interface TaskState {
  active: boolean;
  exportPath: string;
  stage: string;
  taskId: string;
}

export interface ProbeConfigSummary {
  portPolicy: "source_override_global" | "fixed_global";
  tcpPort: number;
  url?: string;
}

export interface DownloadSpeedState {
  active: boolean;
  averageSpeedMbS: number | null;
  bytesRead: number;
  colo: string;
  currentSpeedMbS: number | null;
  elapsedMs: number;
  ip: string;
  port?: number;
  url?: string;
}

export interface TimestampFormatOptions {
  fallback?: string;
  includeDate?: boolean;
  includeOffset?: boolean;
  includeSeconds?: boolean;
}
