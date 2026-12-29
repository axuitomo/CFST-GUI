import { describe, expect, it } from "vitest";
import { matchesRegionTokens, normalizeRegionToken, normalizeRegionTokenList } from "./regionTokens";

describe("regionTokens", () => {
  it("normalizes UK to GB and deduplicates tokens", () => {
    expect(normalizeRegionToken("uk")).toBe("GB");
    expect(normalizeRegionTokenList("jp, hkg, UK, gb, NRT")).toEqual(["JP", "HKG", "GB", "NRT"]);
  });

  it("matches by COLO or country code in allow/deny modes", () => {
    expect(matchesRegionTokens("NRT", "allow", "JP")).toBe(true);
    expect(matchesRegionTokens("LHR", "allow", "UK")).toBe(true);
    expect(matchesRegionTokens("SJC", "allow", "HKG,JP")).toBe(false);
    expect(matchesRegionTokens("SJC", "deny", "HKG,JP")).toBe(true);
    expect(matchesRegionTokens("HKG", "deny", "HKG,JP")).toBe(false);
  });

  it("treats empty token list as matching everything", () => {
    expect(matchesRegionTokens("FRA", "allow", "")).toBe(true);
    expect(matchesRegionTokens("FRA", "deny", "  ")).toBe(true);
  });
});
