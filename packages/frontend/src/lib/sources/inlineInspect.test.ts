import { describe, expect, it } from "vitest";
import { inspectInlineSource } from "./inlineInspect";

describe("inlineInspect", () => {
  it("counts IPs, CIDRs, domains, comments, and invalid lines", () => {
    const input = ["# comment line", "1.1.1.1", "1.1.1.2:443 # inline note", "[2606:4700::1]:2053", "104.16.0.0/24", "edge.example.com", "not_an_ip!!!"].join("\n");
    const result = inspectInlineSource(input, 200);
    expect(result.commentCount).toBe(1);
    expect(result.ipCount).toBe(3);
    expect(result.cidrCount).toBe(1);
    expect(result.domainCount).toBe(1);
    expect(result.estimatedHosts).toBe(260);
    expect(result.overLimit).toBe(true);
    expect(result.invalidLines).toEqual([{ line: 7, text: "not_an_ip!!!" }]);
  });

  it("validates IPv6 bracket suffixes, rejects leading single colon, and accepts IPv4-mapped IPv6 and Punycode TLDs", () => {
    const input = ["[2606:4700::1]:443", "[2606:4700::1]junk", "[2606:4700::1]:99999", "[2606:4700::1]:0", ":1:2:3:4:5:6:7:8", "::ffff:192.0.2.1", "edge.xn--fiqs8s"].join("\n");
    const result = inspectInlineSource(input, 100);
    expect(result.ipCount).toBe(2);
    expect(result.domainCount).toBe(1);
    expect(result.invalidLines.map((item) => item.line)).toEqual([2, 3, 4, 5]);
  });
});
