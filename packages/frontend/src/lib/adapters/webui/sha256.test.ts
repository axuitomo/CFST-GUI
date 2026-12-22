import { afterEach, describe, expect, it, vi } from "vitest";
import { sha256Hex, sha256HexFallback } from "./sha256";

describe("webui sha256 helper", () => {
  afterEach(() => {
    vi.unstubAllGlobals();
  });

  it("matches FIPS 180-4 test vectors with pure-JS fallback", () => {
    const enc = new TextEncoder();
    expect(sha256HexFallback(new Uint8Array())).toBe("e3b0c44298fc1c149afbf4c8996fb92427ae41e4649b934ca495991b7852b855");
    expect(sha256HexFallback(enc.encode("abc"))).toBe("ba7816bf8f01cfea414140de5dae2223b00361a396177a9cb410ff61f20015ad");
    expect(sha256HexFallback(enc.encode("abcdbcdecdefdefgefghfghighijhijkijkljklmklmnlmnomnopnopq"))).toBe("248d6a61d20638b8e5c026930c3e6039a33ce45964ff2167f6ecedd419db06c1");
  });

  it("matches WebCrypto SHA-256 across block-boundary lengths and subarrays", async () => {
    const subtle = globalThis.crypto.subtle;
    for (const length of [55, 56, 63, 64, 65, 119, 120, 128, 200]) {
      const backing = new Uint8Array(length + 7);
      for (let i = 0; i < backing.length; i += 1) {
        backing[i] = (i * 31 + 17) & 0xff;
      }
      const slice = backing.subarray(3, 3 + length);
      const expected = Array.from(new Uint8Array(await subtle.digest("SHA-256", slice)))
        .map((b) => b.toString(16).padStart(2, "0"))
        .join("");
      expect(sha256HexFallback(slice)).toBe(expected);
    }
  });

  it("falls back automatically when crypto.subtle is unavailable (plain HTTP LAN)", async () => {
    const enc = new TextEncoder();
    vi.stubGlobal("crypto", undefined);
    const data = enc.encode("abc").buffer;
    const progress: number[] = [];
    expect(await sha256Hex(data, (ratio) => progress.push(ratio))).toBe("ba7816bf8f01cfea414140de5dae2223b00361a396177a9cb410ff61f20015ad");
    expect(progress[progress.length - 1]).toBe(1);
  });

  it("honors AbortSignal during pure-JS async hashing", async () => {
    vi.stubGlobal("crypto", undefined);
    const controller = new AbortController();
    controller.abort();
    const data = new Uint8Array(128).buffer;
    await expect(sha256Hex(data, undefined, controller.signal)).rejects.toMatchObject({ name: "AbortError" });
  });
});
