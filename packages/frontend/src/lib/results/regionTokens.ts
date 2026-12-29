// 统一地区码 / 国家码匹配规则：与后端口径一致（ISO 3166-1 alpha-2，UK 兼容为 GB，机场三字码直匹）。
import type { ColoFilterMode } from "../bridge";
import { coloCountryCode } from "./coloCountry";
import { parseRegionCodes } from "./regionPresets";

export function normalizeRegionToken(raw: string): string {
  const token = raw.trim().toUpperCase();
  return token === "UK" ? "GB" : token;
}

export function normalizeRegionTokenList(raw: string): string[] {
  return [...new Set(parseRegionCodes(raw).map((code) => (code === "UK" ? "GB" : code)))];
}

export function matchesRegionTokens(colo: string | undefined | null, mode: ColoFilterMode, rawTokens: string): boolean {
  const tokens = normalizeRegionTokenList(rawTokens);
  if (tokens.length === 0) {
    return true;
  }
  const normalizedColo = (colo || "").trim().toUpperCase();
  const country = coloCountryCode(normalizedColo);
  const matched = Boolean(normalizedColo && tokens.includes(normalizedColo)) || Boolean(country && tokens.includes(country));
  return mode === "deny" ? !matched : matched;
}
