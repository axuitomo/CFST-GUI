import { describe, expect, it } from "vitest";
import { decodeSourceShareToken, encodeSourceShareToken } from "./shareToken";

describe("source share token", () => {
  it("支持紧凑编码、压缩与无损还原多个输入源及分组策略", async () => {
    const token = await encodeSourceShareToken({
      coloFilter: "HKG,NRT",
      coloFilterMode: "deny",
      groupName: "亚洲节点",
      ipMode: "mcis",
      sources: [
        {
          colo_filter: "HKG,NRT",
          colo_filter_mode: "deny",
          content: "",
          enabled: true,
          id: "s1",
          ip_limit: -1,
          ip_mode: "mcis",
          kind: "url",
          last_fetched_at: "2026-01-01T00:00:00Z",
          last_fetched_count: 100,
          name: "主列表",
          path: "",
          status_text: "ok",
          url: "https://example.com/ips.txt",
        },
        {
          colo_filter: "SJC",
          colo_filter_mode: "allow",
          content: "1.1.1.1\n104.16.0.0/16",
          enabled: false,
          id: "s2",
          ip_limit: 50,
          ip_mode: "mcis",
          kind: "inline",
          last_fetched_at: "",
          last_fetched_count: 0,
          name: "手动备用",
          path: "",
          status_text: "",
          url: "",
        },
      ],
    });

    expect(token.startsWith("CFST1:")).toBe(true);
    const decoded = await decodeSourceShareToken(token);
    expect(decoded.groupName).toBe("亚洲节点");
    expect(decoded.ipMode).toBe("mcis");
    expect(decoded.coloFilter).toBe("HKG,NRT");
    expect(decoded.coloFilterMode).toBe("deny");
    expect(decoded.sources).toHaveLength(2);
    expect(decoded.sources[0]).toMatchObject({
      colo_filter: "HKG,NRT",
      colo_filter_mode: "deny",
      enabled: true,
      ip_limit: -1,
      ip_mode: "mcis",
      kind: "url",
      name: "主列表",
      url: "https://example.com/ips.txt",
    });
    expect(decoded.sources[1]).toMatchObject({
      colo_filter: "SJC",
      colo_filter_mode: "allow",
      content: "1.1.1.1\n104.16.0.0/16",
      enabled: false,
      ip_limit: 50,
      ip_mode: "mcis",
      kind: "inline",
      name: "手动备用",
    });
  });

  it("拒绝非法口令格式", async () => {
    await expect(decodeSourceShareToken("bad-token")).rejects.toThrow("CFST1:");
    await expect(decodeSourceShareToken("CFST1:x123")).rejects.toThrow("不受支持");
    await expect(decodeSourceShareToken("CFST1:r" + btoa('{"not":"array"}'))).rejects.toThrow("结构无效");
    const emptySourcesRaw = btoa(JSON.stringify([1, 0, "", 0, "", []]))
      .replace(/\+/g, "-")
      .replace(/\//g, "_")
      .replace(/=+$/g, "");
    await expect(decodeSourceShareToken(`CFST1:r${emptySourcesRaw}`)).rejects.toThrow("不包含有效输入源");
  });

  it("支持 file 类型、CFST1:r 裸编码、空名称回退以及源级 allow 覆盖组级 deny", async () => {
    const filePayload = {
      coloFilter: "HKG,NRT",
      coloFilterMode: "deny" as const,
      groupName: "",
      ipMode: "traverse" as const,
      sources: [
        {
          colo_filter: "",
          colo_filter_mode: "allow" as const,
          content: "",
          enabled: true,
          id: "s-file",
          ip_limit: 0,
          ip_mode: "traverse" as const,
          kind: "file" as const,
          last_fetched_at: "",
          last_fetched_count: 0,
          name: "",
          path: "/data/ips.txt",
          status_text: "",
          url: "",
        },
      ],
    };
    // 禁用 CompressionStream 验证 CFST1:r 未压缩分支也能完整往返
    const originalCS = globalThis.CompressionStream;
    Object.defineProperty(globalThis, "CompressionStream", { configurable: true, value: undefined });
    try {
      const rawToken = await encodeSourceShareToken(filePayload);
      expect(rawToken.startsWith("CFST1:r")).toBe(true);
      const decoded = await decodeSourceShareToken(rawToken);
      expect(decoded.coloFilter).toBe("HKG,NRT");
      expect(decoded.coloFilterMode).toBe("deny");
      expect(decoded.sources[0]).toMatchObject({
        colo_filter: "HKG,NRT",
        colo_filter_mode: "allow",
        kind: "file",
        name: "导入源 1",
        path: "/data/ips.txt",
      });
    } finally {
      Object.defineProperty(globalThis, "CompressionStream", { configurable: true, value: originalCS });
    }
  });

  it("支持大容量内联 IP 列表压缩解码以及缺失可选字段的安全编码", async () => {
    const bigIPs = Array.from({ length: 1200 }, (_, i) => `104.16.${Math.floor(i / 256)}.${i % 256}`).join("\n");
    const token = await encodeSourceShareToken({
      coloFilter: "",
      coloFilterMode: "",
      groupName: "大体积测试",
      ipMode: "traverse",
      sources: [
        {
          kind: "inline",
          content: bigIPs,
        } as Parameters<typeof encodeSourceShareToken>[0]["sources"][number],
      ],
    });
    expect(token.startsWith("CFST1:")).toBe(true);
    const decoded = await decodeSourceShareToken(token);
    expect(decoded.groupName).toBe("大体积测试");
    expect(decoded.sources[0].content).toBe(bigIPs);
  });

  it("拒绝解压后超过 4 MiB 的压缩炸弹口令", async () => {
    const huge = new Uint8Array(4 * 1024 * 1024 + 1024);
    huge.fill(65);
    const stream = new CompressionStream("deflate-raw");
    const bufferPromise = new Response(stream.readable).arrayBuffer();
    const writer = stream.writable.getWriter();
    await writer.write(huge);
    await writer.close();
    const compressed = new Uint8Array(await bufferPromise);
    let binary = "";
    for (let i = 0; i < compressed.length; i += 0x8000) {
      binary += String.fromCharCode(...compressed.subarray(i, i + 0x8000));
    }
    const base64Url = btoa(binary).replace(/\+/g, "-").replace(/\//g, "_").replace(/=+$/g, "");
    await expect(decodeSourceShareToken(`CFST1:z${base64Url}`)).rejects.toThrow("4 MiB");
  });
});
