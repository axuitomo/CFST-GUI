import { describe, expect, it } from "vitest";
import { maxLossRateToPercent, parseClampedFallbackSpeed, parseClampedInt, parseLossPercentToRate, parseNonNegativeInt, parseNonNegativeSpeed } from "./probeFieldLimits";

describe("probeFieldLimits", () => {
  it("clamps integer inputs to bounds and ignores blank or non-finite values", () => {
    expect(parseClampedInt("", 1, 65535)).toBeNull();
    expect(parseClampedInt("abc", 1, 65535)).toBeNull();
    expect(parseClampedInt("0", 1, 65535)).toBe(1);
    expect(parseClampedInt("70000", 1, 65535)).toBe(65535);
    expect(parseClampedInt("443.4", 1, 65535)).toBe(443);
  });

  it("parses non-negative integers and preserves decimal speed precision", () => {
    expect(parseNonNegativeInt("")).toBeNull();
    expect(parseNonNegativeInt("-3")).toBe(0);
    expect(parseNonNegativeInt("12.6")).toBe(13);

    expect(parseNonNegativeSpeed("")).toBe(0);
    expect(parseNonNegativeSpeed("-1.5")).toBe(0);
    expect(parseNonNegativeSpeed("1.25")).toBe(1.25);

    expect(parseClampedFallbackSpeed("20", 15)).toBe(15);
    expect(parseClampedFallbackSpeed("15", 15)).toBe(15);
    expect(parseClampedFallbackSpeed("6.5", 15)).toBe(6.5);
    expect(parseClampedFallbackSpeed("5", 0)).toBe(0);
    expect(parseClampedFallbackSpeed("-1", 15)).toBe(0);
    expect(parseClampedFallbackSpeed("", 15)).toBe(0);
  });

  it("rounds loss rate percentage consistently in both directions", () => {
    expect(maxLossRateToPercent(0.15)).toBe(15);
    expect(maxLossRateToPercent(1.4)).toBe(100);
    expect(parseLossPercentToRate("12.5")).toBe(0.13);
    expect(parseLossPercentToRate("-5")).toBe(0);
    expect(parseLossPercentToRate("120")).toBe(1);
    expect(parseLossPercentToRate("")).toBeNull();
  });
});
