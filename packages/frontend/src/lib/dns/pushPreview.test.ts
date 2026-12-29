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
});
