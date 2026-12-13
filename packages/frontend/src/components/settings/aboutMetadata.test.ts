import { describe, expect, it } from "vitest";
import { buildTechStackGroups, COMMUNITY_LINKS, filterLegalLines, formatPlatformLabel, LICENSE_METADATA } from "./aboutMetadata";

describe("aboutMetadata", () => {
  it("exposes verified Telegram community and license metadata", () => {
    expect(COMMUNITY_LINKS.directMessageUrl).toBe("https://t.me/axuitomo_pindao?direct");
    expect(COMMUNITY_LINKS.telegramGroupUrl).toBe("https://t.me/CFSTGUI");
    expect(LICENSE_METADATA.spdxId).toBe("GPL-3.0-only");
    expect(LICENSE_METADATA.licensePath).toBe("/LICENSE");
    expect(LICENSE_METADATA.noticesPath).toBe("/THIRD-PARTY-NOTICES.md");
  });

  it("injects non-empty build tech stack versions across all runtime layers", () => {
    const groups = buildTechStackGroups();
    expect(groups.map((group) => group.id)).toEqual(["core", "frontend", "desktopWeb", "mobile"]);

    const items = groups.flatMap((group) => group.items);
    const byName = new Map(items.map((item) => [item.name, item.version]));

    expect(byName.get("Go")).toMatch(/^\d+\.\d+/);
    expect(byName.get("Vue (Vapor Mode)")).toContain("3.6");
    expect(byName.get("Wails")).toContain("v3.");
    expect(byName.get("Capacitor")).toContain("Core ");
    expect(byName.get("Kotlin & AGP")).toContain("Kotlin ");
  });

  it("filters legal notice lines case-insensitively", () => {
    const sample = ["| vue | 3.6.0-rc.17 | MIT |", "| quic-go | v0.66.0 | MIT |", "| modernc.org/sqlite | v1.64.0 | BSD-3-Clause |"].join("\n");

    expect(filterLegalLines(sample, "")).toEqual({ matchCount: null, text: sample });
    expect(filterLegalLines(sample, "QUIC-GO")).toEqual({
      matchCount: 1,
      text: "| quic-go | v0.66.0 | MIT |",
    });
    expect(filterLegalLines(sample, "nonexistent")).toEqual({
      matchCount: 0,
      text: "",
    });
  });

  it("formats platform labels cleanly", () => {
    expect(formatPlatformLabel("desktop")).toBe("桌面端 (Desktop)");
    expect(formatPlatformLabel("webui")).toBe("WebUI");
    expect(formatPlatformLabel("android")).toBe("Android");
    expect(formatPlatformLabel("ios")).toBe("iOS");
  });
});
