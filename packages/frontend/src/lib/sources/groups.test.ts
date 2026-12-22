import { afterEach, describe, expect, it } from "vitest";
import { applyLanguagePreference, setSystemLocaleForTest } from "../i18n";
import { normalizeConfigSnapshot, normalizeSourceConfig, normalizeSourceProfileStore } from "../bridge/config";
import { duplicateSourceUrlIds, localizeBuiltinSourceProfileName, resolveSourceGroupIPMode, sourceInputIssue, sourcePreviewKey } from "./groups";

const source = (input = {}) => normalizeSourceConfig(input, 0);

describe("source groups", () => {
  it("inherits a group mode and retains it for an empty group", () => {
    const snapshot = normalizeConfigSnapshot({ source_ip_mode: "mcis", sources: [{ ip_mode: "traverse" }] });
    expect(snapshot.source_ip_mode).toBe("mcis");
    expect(snapshot.sources[0].ip_mode).toBe("mcis");
    expect(normalizeConfigSnapshot({ source_ip_mode: "mcis", sources: [] }).source_ip_mode).toBe("mcis");
  });

  it("infers uniform legacy modes without silently changing mixed sources", () => {
    expect(resolveSourceGroupIPMode(undefined, [])).toBe("traverse");
    expect(resolveSourceGroupIPMode(undefined, [source({ ip_mode: "mcis" })])).toBe("mcis");
    const mixed = normalizeConfigSnapshot({ sources: [{ ip_mode: "mcis" }, { ip_mode: "traverse" }] });
    expect(mixed.source_ip_mode).toBe("");
    expect(mixed.sources.map((entry) => entry.ip_mode)).toEqual(["mcis", "traverse"]);
    const profile = normalizeSourceProfileStore({ items: [{ ip_mode: "mcis", sources: [{ ip_mode: "traverse" }] }] }).items[0];
    expect(profile.ip_mode).toBe("mcis");
    expect(profile.sources[0].ip_mode).toBe("mcis");
  });

  it("reports missing content for the chosen type and rejects unusable URLs", () => {
    for (const kind of ["inline", "file", "url"]) expect(sourceInputIssue(source({ kind }))).not.toBe("");
    expect(sourceInputIssue(source({ kind: "inline", content: "1.1.1.1" }))).toBe("");
    expect(sourceInputIssue(source({ kind: "file", path: "ip.txt" }))).toBe("");
    for (const url of ["example.com/ips.txt", "//example.com/ips.txt", "https://[::1]/ips"]) {
      expect(sourceInputIssue(source({ url }))).toBe("");
    }
    for (const url of ["ftp://example.com/ips", "https://", "bad address"]) {
      expect(sourceInputIssue(source({ url }))).not.toBe("");
    }
    expect(sourceInputIssue(source({ url: "sub://sub.cmliussss.net#CM" }))).toContain("节点订阅链接");
  });

  it("flags only the later source when two sources share a link", () => {
    const ids = (list: { kind?: string; url: string }[]) => [...duplicateSourceUrlIds(list.map((entry, index) => source({ id: `s${index}`, kind: "url", ...entry })))];
    expect(ids([{ url: "https://example.com/ips.txt" }, { url: "example.com/ips.txt/" }])).toEqual(["s1"]);
    expect(ids([{ url: "https://example.com/ips.txt" }, { url: "//example.com/ips.txt#WeTest" }])).toEqual(["s1"]);
    expect(ids([{ url: "https://090227.pages.dev/bestcf/?isp=ct&ips=50" }, { url: "090227.pages.dev/bestcf?isp=ct&ips=50" }])).toEqual(["s1"]);
    expect(ids([{ url: "https://090227.pages.dev/bestcf?isp=ct&ips=50" }, { url: "https://090227.pages.dev/bestcf?isp=cu&ips=50" }])).toEqual([]);
    expect(ids([{ url: "https://example.com/ips.txt" }, { url: "https://example.com/other.txt" }])).toEqual([]);
    expect(ids([{ url: "" }, { url: "" }])).toEqual([]);
    expect(ids([{ url: "https://example.com/ips.txt" }, { kind: "inline", url: "" }])).toEqual([]);
  });

  it("invalidates previews on content, mode and filter changes", () => {
    const original = source({ kind: "inline", content: "1.1.1.1" });
    for (const change of [{ content: "1.0.0.1" }, { ip_mode: "mcis" }, { colo_filter: "JP" }, { colo_filter_mode: "deny" }]) {
      expect(sourcePreviewKey(source({ ...original, ...change }))).not.toBe(sourcePreviewKey(original));
    }
    expect(sourcePreviewKey({ ...original, name: "renamed" })).toBe(sourcePreviewKey(original));
  });

  it("normalizes uniform legacy COLO filters to the group and preserves mixed legacy filters", () => {
    const uniform = normalizeSourceProfileStore({
      items: [
        {
          id: "group",
          sources: [
            { colo_filter: "JP,HKG", colo_filter_mode: "deny" },
            { colo_filter: "JP,HKG", colo_filter_mode: "deny" },
          ],
        },
      ],
    }).items[0];
    expect(uniform.colo_filter).toBe("JP,HKG");
    expect(uniform.colo_filter_mode).toBe("deny");

    const mixed = normalizeSourceProfileStore({
      items: [
        {
          id: "legacy",
          sources: [
            { colo_filter: "JP", colo_filter_mode: "allow" },
            { colo_filter: "US", colo_filter_mode: "deny" },
          ],
        },
      ],
    }).items[0];
    expect(mixed.colo_filter_mode).toBe("");
    expect(mixed.sources.map((entry) => entry.colo_filter)).toEqual(["JP", "US"]);
  });

  it("invalidates previews when group COLO settings change", () => {
    const original = source({ kind: "inline", content: "1.1.1.1" });
    expect(sourcePreviewKey(original, "JP", "allow")).not.toBe(sourcePreviewKey(original, "US", "allow"));
    expect(sourcePreviewKey(original, "JP", "allow")).not.toBe(sourcePreviewKey(original, "JP", "deny"));
  });

  it("localizes built-in source profile names without overriding custom user names", () => {
    setSystemLocaleForTest("en-US");
    applyLanguagePreference("auto");
    expect(localizeBuiltinSourceProfileName("source-profile-default-v4", "默认组V4")).toBe("Default Group V4");
    expect(localizeBuiltinSourceProfileName("source-profile-default-v6", "默认组V6")).toBe("Default Group V6");
    expect(localizeBuiltinSourceProfileName("source-profile-recent-run", "最近运行输入源")).toBe("Recent Run Sources");
    expect(localizeBuiltinSourceProfileName("source-profile-default", "默认输入源")).toBe("Default Sources");
    expect(localizeBuiltinSourceProfileName("source-profile-default-v4", "My Custom V4")).toBe("My Custom V4");

    const normalized = normalizeSourceProfileStore({
      active_profile_id: "source-profile-default-v4",
      items: [
        { id: "source-profile-default-v4", name: "默认组V4", sources: [] },
        { id: "source-profile-default-v6", name: "默认组V6", sources: [] },
        { id: "custom-1", name: "My Group", sources: [] },
      ],
    });
    expect(normalized.items.map((item) => item.name)).toEqual(["Default Group V4", "Default Group V6", "My Group"]);

    applyLanguagePreference("zh-CN");
    expect(localizeBuiltinSourceProfileName("source-profile-default-v4", "Default Group V4")).toBe("默认组V4");
  });

  it("keeps only the active field for each source kind during normalization", () => {
    expect(source({ kind: "inline", content: "1.1.1.1", path: "/data/a.txt", url: "https://example.com/a.txt" })).toMatchObject({
      kind: "inline",
      content: "1.1.1.1",
      path: "",
      url: "",
    });
    expect(source({ kind: "file", content: "1.1.1.1", path: "/data/a.txt", url: "https://example.com/a.txt" })).toMatchObject({
      kind: "file",
      content: "",
      path: "/data/a.txt",
      url: "",
    });
    expect(source({ kind: "url", content: "1.1.1.1", path: "/data/a.txt", url: "https://example.com/a.txt" })).toMatchObject({
      kind: "url",
      content: "",
      path: "",
      url: "https://example.com/a.txt",
    });
  });
});

afterEach(() => {
  setSystemLocaleForTest(null);
  applyLanguagePreference("auto");
});
