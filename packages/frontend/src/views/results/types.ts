export interface SummaryStats {
  exported: number;
  failed: number;
  passed: number;
  processed: number;
  total: number;
}

export interface TaskState {
  exportPath: string;
  stage: string;
  taskId: string;
}

export interface TimestampFormatOptions {
  fallback?: string;
  includeDate?: boolean;
  includeOffset?: boolean;
  includeSeconds?: boolean;
}

export type CloudflarePushRecordType = "ALL" | "A" | "AAAA";

export interface CloudflarePushSettings {
  providerId: string;
  recordName: string;
  recordType: CloudflarePushRecordType;
  topN: number;
}

export interface DnsPushTarget {
  id: string;
  label: string;
  recordTarget?: boolean;
}

export type MobileMetricKey = "tcp" | "trace" | "avgSpeed" | "maxSpeed";
