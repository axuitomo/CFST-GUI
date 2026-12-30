import { afterEach, describe, expect, it, vi } from "vitest";
import { MAX_CONFIG_JSON_BYTES } from "../../bridge/config/defaults";
import { downloadBase64File, selectWebUIPath } from "./files";
import { sha256HexFallback } from "./sha256";

type MockEl = {
  accept: string;
  children: MockEl[];
  className: string;
  disabled: boolean;
  hidden: boolean;
  onclick: null | (() => void);
  ondblclick: null | (() => void);
  onchange: null | (() => void);
  oncancel: null | (() => void);
  files?: unknown[];
  tag: string;
  textContent: string;
  type: string;
  value: string;
  classList: {
    add: (cls: string) => void;
    remove: (cls: string) => void;
  };
  append: (...items: MockEl[]) => void;
  appendChild: (item: MockEl) => MockEl;
  click: () => void;
  querySelectorAll: (selector: string) => MockEl[];
  remove: () => void;
  replaceChildren: (...items: MockEl[]) => void;
};

function makeMockElement(tag: string, onClick?: (el: MockEl) => void): MockEl {
  const classes = new Set<string>();
  const el: MockEl = {
    accept: "",
    children: [],
    className: "",
    disabled: false,
    hidden: false,
    onclick: null,
    ondblclick: null,
    onchange: null,
    oncancel: null,
    tag,
    textContent: "",
    type: "",
    value: "",
    classList: {
      add(cls: string) {
        classes.add(cls);
        el.className = Array.from(classes).join(" ");
      },
      remove(cls: string) {
        classes.delete(cls);
        el.className = Array.from(classes).join(" ");
      },
    },
    append(...items: MockEl[]) {
      el.children.push(...items);
    },
    appendChild(item: MockEl) {
      el.children.push(item);
      return item;
    },
    click() {
      if (onClick) {
        onClick(el);
        return;
      }
      el.onchange?.();
      el.onclick?.();
    },
    querySelectorAll(selector: string) {
      const target = selector.replace(/^\./, "");
      const out: MockEl[] = [];
      const walk = (node: MockEl) => {
        if (node.className.split(/\s+/).includes(target)) {
          out.push(node);
        }
        node.children.forEach(walk);
      };
      walk(el);
      return out;
    },
    remove() {},
    replaceChildren(...items: MockEl[]) {
      el.children = [...items];
    },
  };
  return el;
}

function findButtonByClass(root: MockEl, cls: string): MockEl | undefined {
  if (root.className.split(/\s+/).includes(cls)) {
    return root;
  }
  for (const child of root.children) {
    const found = findButtonByClass(child, cls);
    if (found) {
      return found;
    }
  }
  return undefined;
}

async function flushAsync() {
  for (let i = 0; i < 10; i += 1) {
    await new Promise((resolve) => setTimeout(resolve, 0));
  }
}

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

  it("selectWebUIPath rejects oversized .json config before reading", async () => {
    const arrayBuffer = vi.fn();
    const mockFile = { name: "big.json", type: "application/json", size: MAX_CONFIG_JSON_BYTES + 1, arrayBuffer };
    const input = makeMockElement("input");
    input.files = [mockFile];
    vi.stubGlobal("document", { createElement: vi.fn(() => input) });

    const jsonResult = await selectWebUIPath({ mode: "config_archive_import" });
    expect(jsonResult.ok).toBe(false);
    expect(jsonResult.code).toBe("CONFIG_ARCHIVE_TOO_LARGE");
    expect(arrayBuffer).not.toHaveBeenCalled();
  });

  it("selectWebUIPath resolves as canceled when browser file dialog emits oncancel", async () => {
    const input = makeMockElement("input");
    input.click = () => {
      input.oncancel?.();
    };
    vi.stubGlobal("document", { createElement: vi.fn(() => input) });

    const result = await selectWebUIPath({ mode: "config_archive_import" });
    expect(result.ok).toBe(true);
    expect(result.code).toBe("PATH_SELECTION_CANCELED");
    expect(result.data?.canceled).toBe(true);
  });

  it("selectWebUIPath allows selecting an existing host file without returning inline content", async () => {
    const body = makeMockElement("body");
    vi.stubGlobal("document", {
      body,
      createElement: vi.fn((tag: string) => makeMockElement(tag)),
    });
    const fetchMock = vi.fn(async (url: string) => {
      if (url === "/api/health") {
        return new Response(JSON.stringify({ service: "cfst-webui", auth_required: false }), { headers: { "content-type": "application/json" } });
      }
      if (url.startsWith("/api/files/list")) {
        return new Response(
          JSON.stringify({
            path: "/data",
            roots: ["/data"],
            entries: [{ is_dir: false, name: "ips.txt", path: "/data/ips.txt", size: 12 }],
          }),
          { headers: { "content-type": "application/json" } },
        );
      }
      throw new Error(`unexpected fetch: ${url}`);
    });
    vi.stubGlobal("fetch", fetchMock);

    const pending = selectWebUIPath({ mode: "source_file" });
    await flushAsync();
    const overlay = body.children[0];
    const fileRow = findButtonByClass(overlay, "cfst-dir-picker__entry--file");
    expect(fileRow?.disabled).toBe(false);
    expect(fileRow?.textContent).toContain("12 B");
    fileRow?.onclick?.();
    const chooseBtn = findButtonByClass(overlay, "cfst-dir-picker__choose");
    chooseBtn?.onclick?.();

    const result = await pending;
    expect(result.ok).toBe(true);
    expect(result.code).toBe("PATH_SELECTED");
    expect(result.data?.path).toBe("/data/ips.txt");
    expect(result.data?.content).toBeUndefined();
  });

  it("selectWebUIPath blocks confirming a directory in file mode and keeps entries on navigation error", async () => {
    const body = makeMockElement("body");
    vi.stubGlobal("document", {
      body,
      createElement: vi.fn((tag: string) => makeMockElement(tag)),
    });
    const fetchMock = vi.fn(async (url: string) => {
      if (url === "/api/health") {
        return new Response(JSON.stringify({ service: "cfst-webui", auth_required: false }), { headers: { "content-type": "application/json" } });
      }
      if (url.includes("path=%2Fbad")) {
        return new Response(JSON.stringify({ ok: false, message: "目录不存在" }), { status: 400, headers: { "content-type": "application/json" } });
      }
      if (url.startsWith("/api/files/list")) {
        return new Response(
          JSON.stringify({
            path: "/data",
            roots: ["/data"],
            entries: [
              { is_dir: true, name: "sub", path: "/data/sub", size: 0 },
              { is_dir: false, name: "ips.txt", path: "/data/ips.txt", size: 24 },
            ],
          }),
          { headers: { "content-type": "application/json" } },
        );
      }
      throw new Error(`unexpected fetch: ${url}`);
    });
    vi.stubGlobal("fetch", fetchMock);

    const pending = selectWebUIPath({ mode: "source_file" });
    await flushAsync();
    const overlay = body.children[0];
    const dirRow = findButtonByClass(overlay, "cfst-dir-picker__entry--dir");
    const chooseBtn = findButtonByClass(overlay, "cfst-dir-picker__choose");
    const statusBar = findButtonByClass(overlay, "cfst-dir-picker__status");
    dirRow?.onclick?.();
    chooseBtn?.onclick?.();
    expect(statusBar?.hidden).toBe(false);
    expect(statusBar?.textContent).toContain("文件");

    const input = findButtonByClass(overlay, "cfst-dir-picker__input");
    const goBtn = findButtonByClass(overlay, "cfst-dir-picker__go");
    if (input) input.value = "/bad";
    goBtn?.onclick?.();
    await flushAsync();
    expect(statusBar?.textContent).toContain("目录不存在");
    // Existing directory entries remain visible after failed navigation.
    expect(findButtonByClass(overlay, "cfst-dir-picker__entry--file")?.textContent).toContain("ips.txt");

    const actionRow = findButtonByClass(overlay, "cfst-dir-picker__actions");
    const cancelBtn = actionRow?.children.filter((el) => el.className.includes("cfst-dir-picker__secondary"))[1];
    cancelBtn?.onclick?.();
    const result = await pending;
    expect(result.data?.canceled).toBe(true);
  });

  it("selectWebUIPath announces fallback directory and supports window focus cancel fallback", async () => {
    vi.useFakeTimers();
    const listeners = new Map<string, Array<() => void>>();
    vi.stubGlobal("window", {
      addEventListener: (event: string, fn: () => void) => {
        const list = listeners.get(event) || [];
        list.push(fn);
        listeners.set(event, list);
      },
      removeEventListener: (event: string, fn: () => void) => {
        listeners.set(
          event,
          (listeners.get(event) || []).filter((item) => item !== fn),
        );
      },
    });
    const body = makeMockElement("body");
    vi.stubGlobal("document", {
      body,
      createElement: vi.fn((tag: string) => {
        const el = makeMockElement(tag);
        if (tag === "input") {
          el.click = () => {
            // Simulate older browser that fires window focus instead of input.oncancel.
            (listeners.get("focus") || []).forEach((fn) => fn());
          };
        }
        return el;
      }),
    });
    const fetchMock = vi.fn(async (url: string) => {
      if (url === "/api/health") {
        return new Response(JSON.stringify({ service: "cfst-webui", auth_required: false }), { headers: { "content-type": "application/json" } });
      }
      if (url.includes("missing")) {
        return new Response(JSON.stringify({ ok: false, message: "not found" }), { status: 404, headers: { "content-type": "application/json" } });
      }
      if (url.startsWith("/api/files/list")) {
        return new Response(JSON.stringify({ path: "/data", roots: ["/data"], entries: [] }), { headers: { "content-type": "application/json" } });
      }
      throw new Error(`unexpected fetch: ${url}`);
    });
    vi.stubGlobal("fetch", fetchMock);

    const pending = selectWebUIPath({ mode: "source_file", current_path: "/missing/file.txt" });
    await vi.runAllTimersAsync();
    const overlay = body.children[0];
    const statusBar = findButtonByClass(overlay, "cfst-dir-picker__status");
    expect(statusBar?.textContent).toContain("已回退到");

    const uploadBtn = findButtonByClass(overlay, "cfst-dir-picker__upload");
    const actionRow = findButtonByClass(overlay, "cfst-dir-picker__actions");
    const cancelBtn = actionRow?.children.filter((el) => el.className.includes("cfst-dir-picker__secondary"))[1];
    uploadBtn?.onclick?.();
    expect(cancelBtn?.disabled).toBe(false);
    expect(cancelBtn?.textContent).toBe("中止上传");

    await vi.advanceTimersByTimeAsync(400);
    expect(cancelBtn?.textContent).toBe("取消");
    expect(uploadBtn?.disabled).toBe(false);

    cancelBtn?.onclick?.();
    const result = await pending;
    expect(result.data?.canceled).toBe(true);
  });

  it("selectWebUIPath uploads browser source file with SHA-256 verification and returns host path", async () => {
    const bytes = new TextEncoder().encode("1.1.1.1\n104.16.0.0/16\n");
    const expectedHash = sha256HexFallback(bytes);
    const mockFile = {
      name: "browser-ips.txt",
      size: bytes.byteLength,
      arrayBuffer: vi.fn(async () => bytes.buffer),
    };
    const body = makeMockElement("body");
    vi.stubGlobal("document", {
      body,
      createElement: vi.fn((tag: string) => {
        const el = makeMockElement(tag);
        if (tag === "input") {
          el.files = [mockFile];
        }
        return el;
      }),
    });
    const fetchMock = vi.fn(async (url: string, init?: RequestInit) => {
      if (url === "/api/health") {
        return new Response(JSON.stringify({ service: "cfst-webui", auth_required: false }), { headers: { "content-type": "application/json" } });
      }
      if (url.startsWith("/api/files/list")) {
        return new Response(JSON.stringify({ path: "/data", roots: ["/data"], entries: [] }), { headers: { "content-type": "application/json" } });
      }
      if (url.startsWith("/api/files/upload")) {
        const headers = new Headers(init?.headers);
        expect(headers.get("Content-Type")).toBe("application/octet-stream");
        expect(headers.get("X-Content-SHA256")).toBe(expectedHash);
        return new Response(
          JSON.stringify({
            ok: true,
            path: `/data/imports/browser-ips-${expectedHash.slice(0, 12)}.txt`,
            file_name: `browser-ips-${expectedHash.slice(0, 12)}.txt`,
            display_name: "browser-ips.txt",
            size: bytes.byteLength,
            sha256: expectedHash,
            verified: true,
            deduplicated: false,
          }),
          { headers: { "content-type": "application/json" } },
        );
      }
      throw new Error(`unexpected fetch: ${url}`);
    });
    vi.stubGlobal("fetch", fetchMock);

    const pending = selectWebUIPath({ mode: "source_file" });
    await flushAsync();
    const overlay = body.children[0];
    const uploadBtn = findButtonByClass(overlay, "cfst-dir-picker__upload");
    uploadBtn?.onclick?.();

    const result = await pending;
    expect(result.ok).toBe(true);
    expect(result.data?.path).toBe(`/data/imports/browser-ips-${expectedHash.slice(0, 12)}.txt`);
    expect(result.data?.sha256).toBe(expectedHash);
    expect(result.data?.verified).toBe(true);
    expect(result.data?.content).toBeUndefined();
  });

  it("selectWebUIPath rejects upload when server returns a mismatched SHA-256", async () => {
    const bytes = new TextEncoder().encode("1.0.0.1\n");
    const mockFile = {
      name: "bad.txt",
      size: bytes.byteLength,
      arrayBuffer: vi.fn(async () => bytes.buffer),
    };
    const body = makeMockElement("body");
    vi.stubGlobal("document", {
      body,
      createElement: vi.fn((tag: string) => {
        const el = makeMockElement(tag);
        if (tag === "input") {
          el.files = [mockFile];
        }
        return el;
      }),
    });
    const fetchMock = vi.fn(async (url: string) => {
      if (url === "/api/health") {
        return new Response(JSON.stringify({ service: "cfst-webui", auth_required: false }), { headers: { "content-type": "application/json" } });
      }
      if (url.startsWith("/api/files/list")) {
        return new Response(JSON.stringify({ path: "/data", roots: ["/data"], entries: [] }), { headers: { "content-type": "application/json" } });
      }
      if (url.startsWith("/api/files/upload")) {
        return new Response(
          JSON.stringify({
            ok: true,
            path: "/data/imports/bad-000000000000.txt",
            file_name: "bad-000000000000.txt",
            display_name: "bad.txt",
            size: bytes.byteLength,
            sha256: "0".repeat(64),
            verified: true,
          }),
          { headers: { "content-type": "application/json" } },
        );
      }
      throw new Error(`unexpected fetch: ${url}`);
    });
    vi.stubGlobal("fetch", fetchMock);

    const pending = selectWebUIPath({ mode: "source_file" });
    await flushAsync();
    const overlay = body.children[0];
    findButtonByClass(overlay, "cfst-dir-picker__upload")?.onclick?.();
    await flushAsync();

    const statusBar = findButtonByClass(overlay, "cfst-dir-picker__status");
    expect(statusBar?.hidden).toBe(false);
    expect(statusBar?.textContent).toContain("校验不一致");

    // Cancel button is the second secondary button (first is Up).
    const actionRow = findButtonByClass(overlay, "cfst-dir-picker__actions");
    const cancelBtn = actionRow?.children.filter((el) => el.className.includes("cfst-dir-picker__secondary"))[1];
    cancelBtn?.onclick?.();
    const result = await pending;
    expect(result.data?.canceled).toBe(true);
  });

  it("openWebUIPath keeps window.open for external URLs and uses Authorization header + Blob download for /api/files/download", async () => {
    vi.resetModules();
    const { openWebUIPath: openFresh } = await import("./files");
    const windowOpen = vi.fn();
    const createObjectURL = vi.fn(() => "blob:dl");
    const revokeObjectURL = vi.fn();
    const link = { href: "", download: "", click: vi.fn(), remove: vi.fn() };
    vi.stubGlobal("window", { open: windowOpen });
    vi.stubGlobal("localStorage", { getItem: () => "secret-tok", setItem: vi.fn(), removeItem: vi.fn() });
    vi.stubGlobal("URL", { createObjectURL, revokeObjectURL });
    vi.stubGlobal("document", { createElement: vi.fn(() => link), body: { appendChild: vi.fn(() => link) } });

    await openFresh("https://example.com/release");
    expect(windowOpen).toHaveBeenCalledWith("https://example.com/release", "_blank", "noopener,noreferrer");
    windowOpen.mockClear();

    const fetchMock = vi.fn(async (url: string, init?: RequestInit) => {
      if (url === "/api/health") {
        return new Response(JSON.stringify({ service: "cfst-webui", auth_required: true }), { headers: { "content-type": "application/json" } });
      }
      if (url.startsWith("/api/files/list")) {
        return new Response(JSON.stringify({ ok: false, message: "not a directory" }), { status: 400, headers: { "content-type": "application/json" } });
      }
      if (url.startsWith("/api/files/download")) {
        expect(url).not.toContain("token=");
        expect(new Headers(init?.headers).get("Authorization")).toBe("Bearer secret-tok");
        return new Response("csv-body", { headers: { "content-disposition": 'attachment; filename="out.csv"' } });
      }
      throw new Error(`unexpected fetch: ${url}`);
    });
    vi.stubGlobal("fetch", fetchMock);

    await openFresh("/data/out.csv");
    expect(windowOpen).not.toHaveBeenCalled();
    expect(createObjectURL).toHaveBeenCalledTimes(1);
    expect(link.download).toBe("out.csv");
    expect(link.click).toHaveBeenCalledTimes(1);
  });

  it("browseWebUIPath preserves Windows drive root on fallback and drops stale render responses", async () => {
    const body = makeMockElement("body");
    vi.stubGlobal("document", { body, createElement: vi.fn((tag: string) => makeMockElement(tag)) });
    let resolveSlow!: (value: Response) => void;
    const fetchMock = vi.fn((url: string) => {
      if (url === "/api/health") {
        return Promise.resolve(new Response(JSON.stringify({ service: "cfst-webui", auth_required: false }), { headers: { "content-type": "application/json" } }));
      }
      if (url.includes("path=C%3A%5Cfoo")) {
        return Promise.resolve(new Response(JSON.stringify({ ok: false, message: "missing" }), { status: 400, headers: { "content-type": "application/json" } }));
      }
      if (url.includes("path=C%3A%5C")) {
        return Promise.resolve(new Response(JSON.stringify({ path: "C:\\", roots: ["C:\\"], entries: [] }), { headers: { "content-type": "application/json" } }));
      }
      if (url.includes("path=%2Fslow")) {
        return new Promise<Response>((resolve) => {
          resolveSlow = resolve;
        });
      }
      if (url.includes("path=%2Ffast")) {
        return Promise.resolve(new Response(JSON.stringify({ path: "/fast", roots: ["/"], entries: [{ is_dir: false, name: "new.txt", path: "/fast/new.txt", size: 1 }] }), { headers: { "content-type": "application/json" } }));
      }
      return Promise.resolve(new Response(JSON.stringify({ path: "/", roots: ["/"], entries: [] }), { headers: { "content-type": "application/json" } }));
    });
    vi.stubGlobal("fetch", fetchMock);

    const pending = selectWebUIPath({ mode: "source_file", current_path: "C:\\foo" });
    await flushAsync();
    const overlay = body.children[0];
    const input = findButtonByClass(overlay, "cfst-dir-picker__input")!;
    expect(input.value).toBe("C:\\");

    const goBtn = findButtonByClass(overlay, "cfst-dir-picker__go")!;
    input.value = "/slow";
    goBtn.onclick?.();
    input.value = "/fast";
    goBtn.onclick?.();
    await flushAsync();
    expect(input.value).toBe("/fast");

    resolveSlow(new Response(JSON.stringify({ path: "/slow", roots: ["/"], entries: [{ is_dir: false, name: "stale.txt", path: "/slow/stale.txt", size: 1 }] }), { headers: { "content-type": "application/json" } }));
    await flushAsync();
    expect(input.value).toBe("/fast");
    expect(findButtonByClass(overlay, "cfst-dir-picker__entry--file")?.textContent).toContain("new.txt");

    const actionRow = findButtonByClass(overlay, "cfst-dir-picker__actions");
    const cancelBtn = actionRow?.children.filter((el) => el.className.includes("cfst-dir-picker__secondary"))[1];
    cancelBtn?.onclick?.();
    await pending;
  });
});
