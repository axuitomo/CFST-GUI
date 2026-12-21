import { afterEach, describe, expect, it, vi } from "vitest";
import { MAX_CONFIG_JSON_BYTES, MAX_INLINE_SOURCE_BYTES } from "../../bridge/config/defaults";
import { downloadBase64File, selectWebUIPath } from "./files";

describe("webui files", () => {
  afterEach(() => {
    vi.useRealTimers();
    vi.unstubAllGlobals();
    vi.restoreAllMocks();
  });

  it("downloadBase64File uses a Blob object URL and revokes it asynchronously", () => {
    vi.useFakeTimers();
    const createObjectURL = vi.fn(() => "blob:mock-archive");
    const revokeObjectURL = vi.fn();
    vi.stubGlobal("URL", { createObjectURL, revokeObjectURL });
    const click = vi.fn();
    const remove = vi.fn();
    const link = { href: "", download: "", click, remove };
    vi.stubGlobal("document", {
      createElement: vi.fn(() => link),
      body: { appendChild: vi.fn(() => link) },
    });

    downloadBase64File("cfst-gui-config.zip", btoa("zip-data"), "application/zip");

    expect(createObjectURL).toHaveBeenCalledTimes(1);
    expect(link.href).toBe("blob:mock-archive");
    expect(link.href.startsWith("data:")).toBe(false);
    expect(link.download).toBe("cfst-gui-config.zip");
    expect(click).toHaveBeenCalledTimes(1);
    expect(remove).toHaveBeenCalledTimes(1);
    expect(revokeObjectURL).not.toHaveBeenCalled();

    vi.advanceTimersByTime(1000);
    expect(revokeObjectURL).toHaveBeenCalledWith("blob:mock-archive");
  });

  it("selectWebUIPath rejects oversized .json config and inline source before reading", async () => {
    const arrayBuffer = vi.fn();
    const text = vi.fn();
    const mockFile = { name: "big.json", type: "application/json", size: MAX_CONFIG_JSON_BYTES + 1, arrayBuffer, text };
    const input = {
      type: "",
      accept: "",
      files: [mockFile],
      onchange: null as null | (() => void),
      click() {
        this.onchange?.();
      },
    };
    vi.stubGlobal("document", { createElement: vi.fn(() => input) });

    const jsonResult = await selectWebUIPath({ mode: "config_archive_import" });
    expect(jsonResult.ok).toBe(false);
    expect(jsonResult.code).toBe("CONFIG_ARCHIVE_TOO_LARGE");
    expect(arrayBuffer).not.toHaveBeenCalled();

    mockFile.name = "big.txt";
    mockFile.type = "text/plain";
    mockFile.size = MAX_INLINE_SOURCE_BYTES + 1;
    const sourceResult = await selectWebUIPath({ mode: "source_file" });
    expect(sourceResult.ok).toBe(false);
    expect(sourceResult.code).toBe("SOURCE_FILE_TOO_LARGE");
    expect(text).not.toHaveBeenCalled();
  });
});
