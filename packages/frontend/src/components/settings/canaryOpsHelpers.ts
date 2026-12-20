import { L } from "../../lib/i18n";
import { workflowLabel } from "./types";

export const INTERVAL_CHIPS = [5, 10, 15, 30, 60, 360];
export const LEVEL2_TIME_SUGGESTIONS = ["06:00", "18:00"];
export const LEVEL3_TIME_SUGGESTIONS = ["09:00", "21:30"];

export function shortLevelLabel(level?: string) {
  if (level === "level1") return L("快速巡检", "Fast Check");
  if (level === "level2") return L("线上测速", "Live Speed Test");
  if (level === "level3") return L("全量补货", "Full Replenish");
  return level ? workflowLabel(level) : L("已计划", "Scheduled");
}

export function clampMinInt(value: number, minValue: number, fallback: number) {
  if (!Number.isFinite(value) || value < minValue) return fallback;
  return Math.trunc(value);
}

export function clampMinNumber(value: number, minValue = 0) {
  if (!Number.isFinite(value) || value < minValue) return minValue;
  return value;
}
