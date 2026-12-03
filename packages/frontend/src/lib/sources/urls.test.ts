import { describe, expect, it } from "vitest";
import { githubRawToJsDelivrUrl, jsDelivrToGithubRawUrl, sourceUrlCdnSwitch } from "./urls";

describe("source URL CDN conversion", () => {
  it("converts GitHub blob URLs for default V4/V6 lists to jsDelivr", () => {
    expect(githubRawToJsDelivrUrl("https://github.com/XIU2/CloudflareSpeedTest/blob/master/ip.txt")).toBe("https://cdn.jsdelivr.net/gh/XIU2/CloudflareSpeedTest@master/ip.txt");
    expect(githubRawToJsDelivrUrl("https://github.com/XIU2/CloudflareSpeedTest/blob/master/ipv6.txt")).toBe("https://cdn.jsdelivr.net/gh/XIU2/CloudflareSpeedTest@master/ipv6.txt");
  });

  it("converts raw.githubusercontent.com URLs and switches bidirectionally", () => {
    const raw = "https://raw.githubusercontent.com/XIU2/CloudflareSpeedTest/master/ip.txt";
    const cdn = "https://cdn.jsdelivr.net/gh/XIU2/CloudflareSpeedTest@master/ip.txt";
    expect(githubRawToJsDelivrUrl(raw)).toBe(cdn);
    expect(jsDelivrToGithubRawUrl(cdn)).toBe(raw);
    expect(sourceUrlCdnSwitch("https://github.com/XIU2/CloudflareSpeedTest/blob/master/ipv6.txt")).toEqual({
      label: "切到 jsDelivr CDN",
      nextUrl: "https://cdn.jsdelivr.net/gh/XIU2/CloudflareSpeedTest@master/ipv6.txt",
    });
  });
});
