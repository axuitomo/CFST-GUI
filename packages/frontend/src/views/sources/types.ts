import type { ColoFilterMode } from "../../lib/bridge";
import type { SourceGroupIPMode } from "../../lib/sources/groups";

export interface SourceEntry {
  colo_filter: string;
  colo_filter_mode: "allow" | "deny";
  content: string;
  enabled: boolean;
  id: string;
  ip_limit: number;
  ip_mode: "traverse" | "mcis";
  kind: "inline" | "file" | "url";
  last_fetched_at: string;
  last_fetched_count: number;
  name: string;
  path: string;
  status_text: string;
  url: string;
}

export interface PreviewState {
  action: string;
  entries: string[];
  invalidCount: number;
  portSummary: Record<string, unknown> | null;
  totalCount: number;
  updatedAt: string;
  warnings: string[];
}

export interface SourceProfileItem {
  created_at: string;
  id: string;
  name: string;
  colo_filter: string;
  colo_filter_mode: ColoFilterMode | "";
  ip_mode: SourceGroupIPMode;
  sources: SourceEntry[];
  updated_at: string;
}

export interface SourceProfileStore {
  active_profile_id: string;
  items: SourceProfileItem[];
  schema_version: string;
  updated_at: string;
}

export interface TimestampFormatOptions {
  fallback?: string;
  includeDate?: boolean;
  includeOffset?: boolean;
  includeSeconds?: boolean;
}
