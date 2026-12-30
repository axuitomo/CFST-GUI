import { describe, expect, it } from "vitest";
import type { DnsRecordSnapshot, ProbeResult } from "../bridge";
import type { DnsProviderForm } from "../config/settingsForm";
import { buildDnsPushDiff, evaluateRoutingRuleHits } from "./pushPreview";

function makeRow(address: string, colo: string): ProbeResult {
  return {
    address,
    colo,
    download_mbps: 20,
    export_status: "pending",
    max_download_mbps: 25,
    stage_status: "passed",
    tcp_latency_ms: 40,
    test_port: 443,
    trace_latency_ms: 55,
  };
}

function makeProvider(overrides: Partial<DnsProviderForm> = {}): DnsProviderForm {
  return {
    allowCNAME: false,
    apiKey: "",
    apiSecret: "",
    apiToken: "tok",
    enabled: true,
    id: "cf-1",
    label: "CF",
    maskedKey: "",
    maskedSecret: "",
    maskedToken: "",
    provider: "cloudflare",
    recordName: "edge.example.com",
    recordType: "A",
    routingEnabled: false,
    routingRules: [],
    subdomain: "",
    subdomainId: 0,
    topN: 2,
    ttl: 60,
    zoneId: "z",
    ...overrides,
  };
}

describe("pushPreview", () => {
  const rows = [makeRow("1.1.1.1", "HKG"), makeRow("1.1.1.2", "NRT"), makeRow("2606:4700::1", "LAX")];

  it("evaluates routing rule hits by region, record type, and topN", () => {
    const preview = evaluateRoutingRuleHits(rows, {
      filterMode: "allow",
      filterTokens: "JP,HKG",
      recordType: "A",
      topN: 1,
    });
    expect(preview.totalMatched).toBe(2);
    expect(preview.selected.map((item) => item.address)).toEqual(["1.1.1.1"]);
  });

  it("computes add/update/delete/unchanged diff accurately", () => {
    const liveRecords: DnsRecordSnapshot[] = [
      { comment: "", content: "1.1.1.1", id: "1", name: "edge.example.com", proxied: false, ttl: 60, type: "A" },
      { comment: "", content: "9.9.9.9", id: "2", name: "edge.example.com", proxied: false, ttl: 60, type: "A" },
    ];
    const diff = buildDnsPushDiff({ liveRecords, provider: makeProvider(), rows });
    expect(diff.unchanged).toBe(1);
    expect(diff.update).toBe(1);
    expect(diff.add).toBe(0);
    expect(diff.delete).toBe(0);
  });

  it("flags CNAME conflicts when allowCNAME is disabled", () => {
    const liveRecords: DnsRecordSnapshot[] = [{ comment: "", content: "alias.example.net", id: "c1", name: "edge.example.com", proxied: false, ttl: 60, type: "CNAME" }];
    const diff = buildDnsPushDiff({ liveRecords, provider: makeProvider({ allowCNAME: false }), rows });
    expect(diff.blockedCname).toBe(1);
    expect(diff.items[0].action).toBe("blocked_cname");
  });

  it("deduplicates CNAME block/delete entries across ALL (A + AAAA) plans", () => {
    const liveRecords: DnsRecordSnapshot[] = [{ comment: "", content: "alias.example.net", id: "c1", name: "edge.example.com", proxied: false, ttl: 60, type: "CNAME" }];
    const blocked = buildDnsPushDiff({ liveRecords, provider: makeProvider({ allowCNAME: false, recordType: "ALL", topN: 0 }), rows });
    expect(blocked.blockedCname).toBe(1);
    expect(new Set(blocked.items.map((item) => item.key)).size).toBe(blocked.items.length);

    const allowed = buildDnsPushDiff({ liveRecords, provider: makeProvider({ allowCNAME: true, recordType: "ALL", topN: 0 }), rows });
    expect(allowed.delete).toBe(1);
    expect(new Set(allowed.items.map((item) => item.key)).size).toBe(allowed.items.length);
  });

  it("composes DNSHE subdomain + recordName, merges overlapping rules, and rejects invalid IPv6", () => {
    const dnshe = makeProvider({ provider: "dnshe", recordName: "example.com", subdomain: "sub", recordType: "A", topN: 1 });
    const diff = buildDnsPushDiff({ liveRecords: [], provider: dnshe, rows });
    expect(diff.items[0].recordName).toBe("sub.example.com");

    const overlapping = makeProvider({
      recordName: "edge.example.com",
      recordType: "A",
      topN: 0,
      routingEnabled: true,
      routingRules: [
        { enabled: true, filterMode: "allow", filterTokens: "HKG", id: "r1", name: "HK", recordName: "edge.example.com", recordType: "A", topN: 1 },
        { enabled: true, filterMode: "allow", filterTokens: "NRT", id: "r2", name: "JP", recordName: "edge.example.com", recordType: "A", topN: 1 },
      ],
    });
    const merged = buildDnsPushDiff({ liveRecords: [], provider: overlapping, rows: [makeRow("1.1.1.1", "HKG"), makeRow("1.1.1.2", "NRT")] });
    expect(merged.add).toBe(2);

    expect(evaluateRoutingRuleHits([makeRow("not:ipv6", "HKG"), makeRow("::ffff:192.0.2.1", "HKG")], { filterMode: "allow", filterTokens: "", recordType: "AAAA", topN: 0 }).selected.map((r) => r.address)).toEqual(["::ffff:192.0.2.1"]);
  });
});
