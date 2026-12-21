// configSnapshotBuild 特征测试（先锁输入→输出再动刀）。
// 锁定默认值映射、github 启用门控、masked token 拒绝、webhook 拆分、
// scheduler interval 的 draft 回退、签名键序无关性。
import { describe, expect, it } from "vitest";
import { buildConfigSnapshot, canaryLevel1IntervalMinutesForSnapshot, schedulerIntervalMinutesForSnapshot, snapshotSignature, stableSnapshotValue, type ConfigSnapshotInput } from "./snapshotBuild";
import { createDefaultSettingsForm } from "./settingsForm";

function makeInput<S extends { status_text: string } = { status_text: string }>(overrides: Partial<ConfigSnapshotInput<S>> = {}): ConfigSnapshotInput<S> {
  return {
    settings: createDefaultSettingsForm(),
    dnsProviderSnapshots: [],
    primaryCloudflareSnapshot: null,
    sourceIPMode: "",
    sources: [] as S[],
    ...overrides,
  };
}

describe("stableSnapshotValue / snapshotSignature", () => {
  it("sorts object keys recursively, keeps array order", () => {
    expect(stableSnapshotValue({ b: 1, a: { d: 2, c: 3 } })).toEqual({ a: { c: 3, d: 2 }, b: 1 });
    expect(snapshotSignature({ a: 1, b: 2 })).toBe(snapshotSignature({ b: 2, a: 1 }));
    expect(snapshotSignature([1, 2])).not.toBe(snapshotSignature([2, 1]));
    expect(snapshotSignature({ a: 1 })).not.toBe(snapshotSignature({ a: 2 }));
  });
});

describe("schedulerIntervalMinutesForSnapshot", () => {
  it("falls back to draft when committed value invalid; disabled uses nonNegative", () => {
    const settings = createDefaultSettingsForm();
    // defaults: schedulerIntervalMinutes 0, draft 60
    expect(schedulerIntervalMinutesForSnapshot(settings, true)).toBe(60);
    expect(schedulerIntervalMinutesForSnapshot(settings, false)).toBe(60);
    settings.schedulerIntervalMinutes = 30;
    expect(schedulerIntervalMinutesForSnapshot(settings, true)).toBe(30);
    settings.schedulerIntervalMinutes = -5;
    expect(schedulerIntervalMinutesForSnapshot(settings, true)).toBe(60);
  });
});

describe("buildConfigSnapshot defaults", () => {
  it("locks probe/cloudflare/github/ui/scheduler defaults", () => {
    const snap = buildConfigSnapshot(makeInput());
    expect(snap.probe.strategy).toBe("full");
    expect(snap.probe.disable_download).toBe(false);
    expect(snap.probe.tcp_port).toBe(443);
    expect(snap.probe.ping_times).toBe(4);
    expect(snap.probe.thresholds.max_tcp_jitter_ms).toBe(20);
    expect(snap.probe.source_pool_limit).toBe(65536);
    expect(snap.probe.user_agent.length).toBeGreaterThan(0);
    expect(snap.probe.skip_first_latency_sample).toBe(true);
    expect(snap.probe.test_all).toBe(false);
    expect(snap.probe.download_url_rotation_on_429).toBe(true);
    expect(snap.probe.download_urls).toEqual(["https://speed.cloudflare.com/__down?bytes=99999999", "https://st.net24.de5.net/512m", "https://st.net64.loc.cc/512m"]);
    expect(snap.cloudflare.enabled).toBe(false);
    expect(snap.cloudflare.ttl).toBe(300);
    expect(snap.cloudflare.proxied).toBe(false);
    expect(snap.github.enabled).toBe(false);
    expect(snap.github.branch).toBe("main");
    expect(snap.github.path_template).toBe("cfst-results/{date}/{time}-{task_id}.csv");
    expect(snap.github.commit_message_template).toBe("CFST results {date} {time}");
    expect(snap.ui.settings_mode).toBe("advanced");
    expect(snap.ui.hide_dns_view).toBe(false);
    expect(snap.ui.theme_dark_start).toBe("19:00");
    expect(snap.ui.theme_light_start).toBe("07:00");
    expect(snap.scheduler.config_source).toBe("draft_preferred");
    expect(snap.scheduler.interval_minutes).toBe(0);
    expect(snap.scheduler.daily_times).toEqual([]);
    expect(snap.backup.webdav.remote_path).toBe("cfst-gui-config.zip");
    expect(snap.backup.webdav.timeout_seconds).toBe(30);
  });

  it("trims source status_text and passes ip mode through", () => {
    const snap = buildConfigSnapshot(
      makeInput({
        sourceIPMode: "ipv4",
        sources: [{ id: "s1", status_text: "  就绪  " }],
      }),
    );
    expect(snap.source_ip_mode).toBe("ipv4");
    expect(snap.sources).toEqual([{ id: "s1", status_text: "就绪" }]);
  });

  it("promotes probeURL to index 0 of probe.download_urls", () => {
    const settings = createDefaultSettingsForm();
    settings.probeURL = "https://st.net64.loc.cc/512m";
    settings.probeDownloadURLs = ["https://speed.cloudflare.com/__down?bytes=99999999", "https://st.net24.de5.net/512m", "https://st.net64.loc.cc/512m"];
    const snap = buildConfigSnapshot(makeInput({ settings }));
    expect(snap.probe.download_urls).toEqual(["https://st.net64.loc.cc/512m", "https://speed.cloudflare.com/__down?bytes=99999999", "https://st.net24.de5.net/512m"]);
  });

  it("splits webhook urls / wecom urls / mobiles / email to on separators", () => {
    const settings = createDefaultSettingsForm();
    settings.webhookURLs = "https://a.example\nhttps://b.example,;https://c.example";
    settings.webhookWeComURLs = "https://w1\nhttps://w2";
    settings.webhookWeComMobiles = "138x;139y,";
    settings.emailTo = "a@x.com\nb@y.com";
    const snap = buildConfigSnapshot(makeInput({ settings }));
    expect(snap.notifications.webhook.urls).toEqual(["https://a.example", "https://b.example", "https://c.example"]);
    expect(snap.notifications.webhook.wecom_urls).toEqual(["https://w1", "https://w2"]);
    expect(snap.notifications.webhook.wecom_mobiles).toEqual(["138x", "139y"]);
    expect(snap.notifications.email.to).toEqual(["a@x.com", "b@y.com"]);
  });
});

describe("github enable gating", () => {
  it("requires owner/repo/branch/pathTemplate and unmasked token", () => {
    const settings = createDefaultSettingsForm();
    settings.githubOwner = "me";
    settings.githubRepo = "repo";
    settings.githubBranch = "main";
    settings.githubPathTemplate = "p/{date}.csv";
    settings.githubToken = "ghp_realtoken";
    expect(buildConfigSnapshot(makeInput({ settings })).github.enabled).toBe(true);
    settings.githubToken = "ghp_***";
    expect(buildConfigSnapshot(makeInput({ settings })).github.enabled).toBe(false);
    settings.githubToken = "****";
    expect(buildConfigSnapshot(makeInput({ settings })).github.enabled).toBe(false);
    settings.githubToken = "ghp_realtoken";
    settings.githubOwner = "  ";
    expect(buildConfigSnapshot(makeInput({ settings })).github.enabled).toBe(false);
  });
});

describe("strategy / scheduler mode mapping", () => {
  it("fast strategy disables download; daily mode emits daily_times and zero interval", () => {
    const settings = createDefaultSettingsForm();
    settings.probeStrategy = "fast";
    settings.schedulerTriggerMode = "daily";
    settings.schedulerDailyTimes = "07:30\n19:00";
    const snap = buildConfigSnapshot(makeInput({ settings }));
    expect(snap.probe.strategy).toBe("fast");
    expect(snap.probe.disable_download).toBe(true);
    expect(snap.scheduler.interval_minutes).toBe(0);
    expect(snap.scheduler.daily_times).toEqual(["07:30", "19:00"]);
  });

  it("canaryLevel1IntervalMinutesForSnapshot writes 0 when disabled and falls back to draft when interval", () => {
    const settings = createDefaultSettingsForm();
    expect(canaryLevel1IntervalMinutesForSnapshot(settings)).toBe(0);
    settings.canaryLevel1TriggerMode = "interval";
    expect(canaryLevel1IntervalMinutesForSnapshot(settings)).toBe(5);
    settings.canaryLevel1IntervalMinutes = 0;
    settings.canaryLevel1IntervalMinutesDraft = 15;
    expect(canaryLevel1IntervalMinutesForSnapshot(settings)).toBe(15);
    settings.canaryLevel1IntervalMinutes = 10;
    expect(canaryLevel1IntervalMinutesForSnapshot(settings)).toBe(10);
    settings.canaryLevel1TriggerMode = "disabled";
    expect(canaryLevel1IntervalMinutesForSnapshot(settings)).toBe(0);
  });
});

describe("custom github api base url & startup auto-update preferences", () => {
  it("serializes github.api_base_url, ui.auto_check_updates, and ui.skipped_update_version", () => {
    const settings = createDefaultSettingsForm();
    settings.githubAPIBaseURL = " https://github.enterprise.local/api/v3/ ";
    settings.autoCheckUpdates = false;
    settings.skippedUpdateVersion = " 2.4.0 ";
    const snap = buildConfigSnapshot(makeInput({ settings }));
    expect(snap.github.api_base_url).toBe("https://github.enterprise.local/api/v3/");
    expect(snap.ui.auto_check_updates).toBe(false);
    expect(snap.ui.skipped_update_version).toBe("2.4.0");
  });
});

describe("buildConfigSnapshot source content stripping", () => {
  it("clears stale content on non-inline sources while keeping inline content", () => {
    const snap = buildConfigSnapshot(
      makeInput({
        sources: [
          { id: "s1", name: "url", enabled: true, kind: "url", url: "https://example.com/a.txt", path: "", content: "stale-url-content", ip_limit: -1, ip_mode: "traverse", colo_filter: "", colo_filter_mode: "allow", last_fetched_at: "", last_fetched_count: 0, status_text: " ok " },
          { id: "s2", name: "inline", enabled: true, kind: "inline", url: "", path: "", content: "1.1.1.1", ip_limit: -1, ip_mode: "traverse", colo_filter: "", colo_filter_mode: "allow", last_fetched_at: "", last_fetched_count: 0, status_text: "" },
        ],
      }),
    );
    expect(snap.sources[0].content).toBe("");
    expect(snap.sources[0].status_text).toBe("ok");
    expect(snap.sources[1].content).toBe("1.1.1.1");
  });
});
