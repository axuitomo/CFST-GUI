import { describe, expect, it } from "vitest";
import { applyCanaryOpsPreset, canaryOpsPolicySummary, detectCanaryOpsPreset, formatCanaryInterval } from "./canaryOpsPresets";
import { createDefaultSettingsForm } from "./settingsForm";

describe("canary ops presets", () => {
  it("applies each preset and detects it back", () => {
    for (const presetId of ["light", "balanced", "scheduled"] as const) {
      const settings = createDefaultSettingsForm();
      applyCanaryOpsPreset(settings, presetId);
      expect(detectCanaryOpsPreset(settings)).toBe(presetId);
    }
  });

  it("marks tweaked settings as custom", () => {
    const settings = createDefaultSettingsForm();
    applyCanaryOpsPreset(settings, "balanced");
    settings.canaryLevel1IntervalMinutes = 15;
    expect(detectCanaryOpsPreset(settings)).toBe("custom");
  });

  it("ignores daily time order when detecting presets", () => {
    const settings = createDefaultSettingsForm();
    applyCanaryOpsPreset(settings, "balanced");
    settings.canaryLevel2DailyTimes = "18:00\n06:00";
    expect(detectCanaryOpsPreset(settings)).toBe("balanced");
  });

  it("summarizes the active rules in one sentence", () => {
    const settings = createDefaultSettingsForm();
    settings.schedulerEnabled = true;
    applyCanaryOpsPreset(settings, "balanced");
    const summary = canaryOpsPolicySummary(settings, 2);
    expect(summary).toContain("托管 2 个平台");
    expect(summary).toContain("10 分钟");
    expect(summary).toContain("06:00、18:00");
    expect(summary).toContain("19:30–01:00");
  });

  it("formats whole-hour intervals", () => {
    expect(formatCanaryInterval(360)).toBe("6 小时");
    expect(formatCanaryInterval(10)).toBe("10 分钟");
  });
});
