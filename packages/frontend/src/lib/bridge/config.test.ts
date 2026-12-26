import { describe, expect, it } from "vitest";
import { normalizeConfigSnapshot } from "../bridge/config";

describe("normalizeConfigSnapshot dns_providers", () => {
  it("derives one Cloudflare platform from the legacy cloudflare block", () => {
    const snapshot = normalizeConfigSnapshot({
      cloudflare: { api_token: "token-1", enabled: true, record_name: "edge.example.com", record_type: "AAAA", ttl: 60, zone_id: "zone-1" },
    });
    expect(snapshot.dns_providers).toHaveLength(1);
    const provider = snapshot.dns_providers[0];
    expect(provider.provider).toBe("cloudflare");
    expect(provider.id).toBe("cloudflare");
    expect(provider.enabled).toBe(true);
    expect(provider.record_name).toBe("edge.example.com");
    expect(provider.record_type).toBe("AAAA");
    expect(provider.ttl).toBe(60);
    expect(provider.zone_id).toBe("zone-1");
    expect(provider.allow_cname).toBe(false);
  });

  it("keeps cloudflare and dnshe entries with their own credentials", () => {
    const snapshot = normalizeConfigSnapshot({
      dns_providers: [
        { allow_cname: true, enabled: true, id: "cf", name: "主站", provider: "cloudflare", api_token: "token-1", zone_id: "zone-1", record_name: "edge.example.com", record_type: "A", ttl: 300, top_n: 3 },
        { api_key: "key-1", api_secret: "s1", id: "he", provider: "dnshe", record_name: "api.example.com", ttl: 0 },
      ],
    });
    expect(snapshot.dns_providers).toHaveLength(2);
    expect(snapshot.dns_providers[0]).toMatchObject({ id: "cf", name: "主站", top_n: 3, ttl: 300, allow_cname: true });
    expect(snapshot.dns_providers[1]).toMatchObject({ api_key: "key-1", api_secret: "s1", enabled: true, provider: "dnshe", record_name: "api.example.com", subdomain_id: 0, ttl: 600, allow_cname: false });
    expect(snapshot.dns_providers[1].api_token).toBeUndefined();
  });

  it("keeps dnshe subdomain and routing rules for non-cloudflare platforms", () => {
    const snapshot = normalizeConfigSnapshot({
      dns_providers: [
        {
          api_key: "key-1",
          api_secret: "s1",
          allowCNAME: true,
          id: "he",
          provider: "dnshe",
          subdomain: "edge",
          subdomain_id: 9,
          routing_enabled: true,
          routing_rules: [{ enabled: true, filter_tokens: "LAX", name: "洛杉矶", record_name: "lax.edge.example.com", record_type: "A", top_n: 2 }],
        },
        {
          api_key: "LTAI",
          api_secret: "a1",
          id: "ali",
          provider: "aliyun",
          routing_enabled: true,
          routing_rules: [{ enabled: true, filter_tokens: "NRT", name: "东京", record_name: "nrt.example.com", record_type: "A", top_n: 3 }],
        },
      ],
    });
    expect(snapshot.dns_providers[0]).toMatchObject({ provider: "dnshe", subdomain: "edge", subdomain_id: 9, routing_enabled: true, allow_cname: true });
    expect(snapshot.dns_providers[0].routing_rules?.[0]).toMatchObject({ filter_tokens: "LAX", record_name: "lax.edge.example.com" });
    expect(snapshot.dns_providers[1]).toMatchObject({ provider: "aliyun", routing_enabled: true });
    expect(snapshot.dns_providers[1].routing_rules?.[0]).toMatchObject({ filter_tokens: "NRT", top_n: 3 });
  });

  it("keeps aliyun and dnspod entries with their own credentials and TTL defaults", () => {
    const snapshot = normalizeConfigSnapshot({
      dns_providers: [
        { api_key: "LTAI", api_secret: "a1", id: "ali", provider: "alidns", record_name: "api.example.com", ttl: 10 },
        { api_key: "i2", api_secret: "s2", id: "dp", provider: "dndps", record_name: "edge.example.com", record_type: "AAAA", ttl: 1200 },
        { api_key: "AKID", api_secret: "t1", id: "tc", provider: "tencentcloud", record_name: "www.example.com" },
      ],
    });
    expect(snapshot.dns_providers).toHaveLength(3);
    expect(snapshot.dns_providers[0]).toMatchObject({ api_key: "LTAI", api_secret: "a1", provider: "aliyun", ttl: 600 });
    expect(snapshot.dns_providers[1]).toMatchObject({ id: "dp", provider: "dnspod", record_type: "AAAA", ttl: 1200 });
    expect(snapshot.dns_providers[2]).toMatchObject({ provider: "dnspod", ttl: 600 });
    expect(snapshot.dns_providers[0].subdomain_id).toBeUndefined();
  });
});

describe("normalizeConfigSnapshot probe concurrency", () => {
  it("keeps the configured stage3 download concurrency", () => {
    const snapshot = normalizeConfigSnapshot({ probe: { concurrency: { stage3: 6 } } });
    expect(snapshot.probe.concurrency.stage3).toBe(6);
  });

  it("clamps stage2 trace concurrency against the backend cap of 100", () => {
    expect(normalizeConfigSnapshot({ probe: { concurrency: { stage2: 0 } } }).probe.concurrency.stage2).toBe(1);
    expect(normalizeConfigSnapshot({ probe: { concurrency: { stage2: 100 } } }).probe.concurrency.stage2).toBe(100);
    expect(normalizeConfigSnapshot({ probe: { concurrency: { stage2: 101 } } }).probe.concurrency.stage2).toBe(100);
    expect(normalizeConfigSnapshot({ probe: { concurrency: { stage2: 60 } } }).probe.concurrency.stage2).toBe(60);
  });

  it("clamps stage3 download concurrency to 1-16", () => {
    expect(normalizeConfigSnapshot({ probe: { concurrency: { stage3: 0 } } }).probe.concurrency.stage3).toBe(1);
    expect(normalizeConfigSnapshot({ probe: { concurrency: { stage3: 99 } } }).probe.concurrency.stage3).toBe(16);
  });
});

describe("normalizeConfigSnapshot defaults and min_download_mb_s compat", () => {
  it("uses 1 for download_get_concurrency and 1200 for stage2_ms while preserving custom values", () => {
    const defaults = normalizeConfigSnapshot({});
    expect(defaults.probe.download_get_concurrency).toBe(1);
    expect(defaults.probe.timeouts.stage2_ms).toBe(1200);
    expect(defaults.probe.thresholds.min_download_mb_s).toBe(0);
    expect(defaults.probe.thresholds.fallback_min_download_mb_s).toBe(0);
    expect(normalizeConfigSnapshot({ probe: { thresholds: { fallbackMinDownloadMBs: 6.5 } } }).probe.thresholds.fallback_min_download_mb_s).toBe(6.5);
    expect(defaults.probe.thresholds.max_tcp_jitter_ms).toBe(20);
    expect(normalizeConfigSnapshot({ probe: { thresholds: { max_tcp_jitter_ms: 0 } } }).probe.thresholds.max_tcp_jitter_ms).toBe(20);
    expect(normalizeConfigSnapshot({ probe: { thresholds: { tcp_jitter_ms: 35 } } }).probe.thresholds.max_tcp_jitter_ms).toBe(35);
    expect(defaults.canary_ops.level1_fail_threshold).toBe(3);
    expect(defaults.canary_ops.min_keep_ips).toBe(1);
    expect(defaults.canary_ops.cooldown_minutes).toBe(30);

    const custom = normalizeConfigSnapshot({ probe: { download_get_concurrency: 2 } });
    expect(custom.probe.download_get_concurrency).toBe(2);
  });

  it("reads legacy min_download_mbps, prefers min_download_mb_s on coexistence, and migrates scheduler to canary_ops", () => {
    const legacy = normalizeConfigSnapshot({
      probe: { thresholds: { min_download_mbps: 12 } },
      scheduler: { enabled: true, interval_minutes: 45, daily_times: ["09:00"], auto_dns_push: false, skip_if_active: false },
      upload: { shared_filter: { min_download_mbps: 8 } },
    });
    expect(legacy.probe.thresholds.min_download_mb_s).toBe(12);
    expect("min_download_mbps" in legacy.probe.thresholds).toBe(false);
    expect("shared_filter" in legacy.upload).toBe(false);
    expect(legacy.canary_ops.enabled).toBe(true);
    expect(legacy.canary_ops.level3_interval_minutes).toBe(45);
    expect(legacy.canary_ops.level3_daily_times).toEqual(["09:00"]);
    expect(legacy.canary_ops.auto_dns_push).toBe(false);
    expect(legacy.canary_ops.skip_if_active).toBe(false);

    const coexisting = normalizeConfigSnapshot({
      probe: { thresholds: { min_download_mb_s: 0, min_download_mbps: 12 } },
    });
    expect(coexisting.probe.thresholds.min_download_mb_s).toBe(0);
  });

  it("defaults download_urls to 3 built-in URLs and promotes probe.url to index 0", () => {
    const defaults = normalizeConfigSnapshot({});
    expect(defaults.probe.download_urls).toEqual(["https://speed.cloudflare.com/__down?bytes=99999999", "https://st.net24.de5.net/512m", "https://st.net64.loc.cc/512m"]);

    const promoted = normalizeConfigSnapshot({
      probe: {
        url: "https://st.net24.de5.net/512m",
        download_urls: ["https://speed.cloudflare.com/__down?bytes=99999999", "https://st.net24.de5.net/512m", "https://st.net64.loc.cc/512m"],
      },
    });
    expect(promoted.probe.download_urls).toEqual(["https://st.net24.de5.net/512m", "https://speed.cloudflare.com/__down?bytes=99999999", "https://st.net64.loc.cc/512m"]);
  });

  it("locks trace_status_code to 200 regardless of legacy values", () => {
    expect(normalizeConfigSnapshot({ probe: { trace_status_code: 0 } }).probe.trace_status_code).toBe(200);
    expect(normalizeConfigSnapshot({ probe: { trace_status_code: 204 } }).probe.trace_status_code).toBe(200);
    expect(normalizeConfigSnapshot({ probe: { httping_status_code: 302 } }).probe.trace_status_code).toBe(200);
  });
});
