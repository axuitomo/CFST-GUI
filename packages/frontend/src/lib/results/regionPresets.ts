import { L } from "../i18n";

export interface RegionCodePreset {
  codes: readonly string[];
  label: string;
}

export const REGION_CODE_PRESETS: readonly RegionCodePreset[] = [
  { label: "亚太优选", codes: ["JP", "HKG", "SG", "TW", "KR"] },
  { label: "港澳台", codes: ["HKG", "MFM", "TPE", "KHH"] },
  { label: "日韩", codes: ["NRT", "KIX", "ICN"] },
  { label: "新加坡", codes: ["SIN", "SG"] },
  { label: "美西", codes: ["LAX", "SJC", "SEA"] },
  { label: "美东", codes: ["IAD", "EWR", "MIA", "ATL"] },
  { label: "欧洲", codes: ["FRA", "AMS", "LHR", "CDG"] },
] as const;

export function regionCodePresets(): RegionCodePreset[] {
  return [
    { label: L("亚太优选", "APAC Top"), codes: ["JP", "HKG", "SG", "TW", "KR"] },
    { label: L("港澳台", "HK/MO/TW"), codes: ["HKG", "MFM", "TPE", "KHH"] },
    { label: L("日韩", "JP/KR"), codes: ["NRT", "KIX", "ICN"] },
    { label: L("新加坡", "Singapore"), codes: ["SIN", "SG"] },
    { label: L("美西", "US West"), codes: ["LAX", "SJC", "SEA"] },
    { label: L("美东", "US East"), codes: ["IAD", "EWR", "MIA", "ATL"] },
    { label: L("欧洲", "Europe"), codes: ["FRA", "AMS", "LHR", "CDG"] },
  ];
}

export function parseRegionCodes(value: string): string[] {
  return [
    ...new Set(
      value
        .split(/[\s,]+/)
        .map((code) => code.trim().toUpperCase())
        .filter(Boolean),
    ),
  ];
}

export function appendRegionPresetCodes(current: string, codes: readonly string[]): string {
  const existing = parseRegionCodes(current);
  const additions = codes.map((code) => code.trim().toUpperCase()).filter(Boolean);
  return [...new Set([...existing, ...additions])].join(",");
}
