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
