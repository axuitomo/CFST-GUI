import { describe, expect, it } from "vitest";
import { appendRegionPresetCodes, parseRegionCodes, REGION_CODE_PRESETS } from "./regionPresets";

describe("regionPresets", () => {
  it("parses and deduplicates uppercase codes", () => {
    expect(parseRegionCodes("jp, hkg  nrt,JP")).toEqual(["JP", "HKG", "NRT"]);
  });

  it("appends preset codes without duplicates", () => {
    expect(appendRegionPresetCodes("jp, hkg", REGION_CODE_PRESETS[0].codes)).toBe("JP,HKG,SG,TW,KR");
    expect(appendRegionPresetCodes("", ["nrt", "kix"])).toBe("NRT,KIX");
  });
});
