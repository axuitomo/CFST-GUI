import { expect, test } from "@playwright/test";

const schemaVersion = "phase1-bridge-v1";

test("keeps every concurrent IP row inside the Android 200ms throttle window", async ({ page }) => {
  test.setTimeout(30000);

  // 必须同时 stub 健康检查与 platform 自述：前端据此选择 WebUI 通道，并按 platform=android
  // 打开 200ms 进度节流。只写 /api/app/GetAppInfo 不会命中真实端点，测试会退化成桌面路径。
  await page.route((url) => url.pathname.startsWith("/api/"), async (route) => {
    const request = route.request();
    const url = new URL(request.url());
    if (url.pathname === "/api/health") {
      await route.fulfill({ json: { auth_required: false, ok: true, service: "cfst-webui" } });
      return;
    }
    if (url.pathname === "/api/platform/GetAppInfo") {
      await route.fulfill({
        json: {
          code: "TEST_OK",
          data: {
            current_version: "test",
            install_mode: "webui",
            platform: "android",
            release_url: "",
          },
          message: "",
          ok: true,
          schema_version: schemaVersion,
          task_id: null,
          warnings: [],
        },
      });
      return;
    }
    if (url.pathname === "/api/command/config.load") {
      await route.fulfill({
        json: {
          code: "TEST_OK",
          data: {
            config_snapshot: {
              probe: {
                concurrency: { stage1: 200, stage2: 6, stage3: 4 },
                download_speed_sample_interval_ms: 1000,
                strategy: "full",
                thresholds: { min_download_mb_s: 10 },
              },
            },
          },
          message: "",
          ok: true,
          schema_version: schemaVersion,
          task_id: null,
          warnings: [],
        },
      });
      return;
    }
    await route.fulfill({
      json: { code: "TEST_OK", data: {}, message: "", ok: true, schema_version: schemaVersion, task_id: null, warnings: [] },
    });
  });

  const sample = (seq: number, ip: string, port: number, colo: string, speed: number) =>
    JSON.stringify({
      event: "probe.speed",
      payload: {
        average_ready: true,
        average_speed_mb_s: speed,
        bytes_read: 1024,
        colo,
        current_ready: true,
        current_speed_mb_s: speed,
        elapsed_ms: 1000,
        ip,
        measured_bytes: 1024,
        measured_elapsed_ms: 1000,
        port,
        sample_bytes: 1024,
        sample_elapsed_ms: 1000,
        stage: "stage3_get",
        transfer_complete: false,
      },
      schema_version: schemaVersion,
      seq,
      task_id: "task-speed-1",
      ts: "2026-11-19T10:00:00.000Z",
    });

  const frames = [
    JSON.stringify({
      event: "probe.progress",
      payload: { failed: 0, passed: 0, processed: 1, qualified_target: 50, stage: "stage3_get", total: 53 },
      schema_version: schemaVersion,
      seq: 1,
      task_id: "task-speed-1",
      ts: "2026-11-19T09:59:58.000Z",
    }),
    sample(2, "1.1.1.1", 443, "LAX", 12),
    sample(3, "2.2.2.2", 8443, "SJC", 5),
    sample(4, "3.3.3.3", 2053, "HKG", 4.9),
    sample(5, "4.4.4.4", 443, "NRT", 15),
  ];
  const laterProgress = JSON.stringify({
    event: "probe.progress",
    payload: { failed: 1, passed: 2, processed: 3, qualified_target: 50, stage: "stage3_get", total: 53 },
    schema_version: schemaVersion,
    seq: 6,
    task_id: "task-speed-1",
    ts: "2026-11-19T10:00:01.000Z",
  });

  // 用假 EventSource 在同一 tick 内推四条采样，复现安卓 200ms 节流窗口；
  // 真 SSE 在这里只会让测试多等一次连接建立，和被测逻辑无关。
  await page.addInitScript(
    ({ payloads, nextProgress }: { payloads: string[]; nextProgress: string }) => {
      class FakeEventSource {
        onerror: (() => void) | null = null;
        onmessage: ((message: { data: string }) => void) | null = null;

        constructor(_url: string) {
          window.setTimeout(() => {
            for (const payload of payloads) {
              this.onmessage?.({ data: payload });
            }
          }, 2000);
          window.setTimeout(() => {
            this.onmessage?.({ data: nextProgress });
          }, 2300);
        }

        close() {
          // no-op
        }
      }

      Object.defineProperty(window, "EventSource", {
        configurable: true,
        value: FakeEventSource,
      });
    },
    { payloads: frames, nextProgress: laterProgress },
  );

  await page.goto("/");

  // 表格逐采样更新，不受 200ms 节流影响：同一 tick 的四颗 IP 必须四行都在。
  const table = page.getByRole("table", { name: "实时测速详情" });
  await expect(table).toBeVisible();
  await expect(page.getByText("并发 4", { exact: true })).toBeVisible();
  await expect(table.locator("tbody tr")).toHaveCount(4);
  for (const ip of ["1.1.1.1", "2.2.2.2", "3.3.3.3", "4.4.4.4"]) {
    await expect(table).toContainText(ip);
  }
  for (const [ip, port, colo] of [
    ["1.1.1.1", 443, "LAX"],
    ["2.2.2.2", 8443, "SJC"],
    ["3.3.3.3", 2053, "HKG"],
    ["4.4.4.4", 443, "NRT"],
  ] as const) {
    await expect(table.getByText(ip, { exact: true })).toBeVisible();
    await expect(table.getByText(`${ip}:${port}`)).toHaveCount(0);
    await expect(table.getByText(colo, { exact: true })).toBeVisible();
  }

  // 第三阶段进行中在穿插实时速度与后续进度后仍只保留一栏，且实时进程详情仅显示速度 >= 最低下载速度/2 (5.00 MB/s) 的条目。
  const processPanel = page.locator(".task-process-scroll");
  await expect(processPanel.getByText("文件测速，已处理 3/53，通过 2，失败 1，目标 2/50。", { exact: true })).toBeVisible();
  await expect(processPanel.getByText("第三阶段进行中", { exact: true })).toHaveCount(1);
  await expect(processPanel.getByText("1.1.1.1:443#LAX 12.00 MB/s", { exact: true })).toHaveCount(1);
  await expect(processPanel.getByText("2.2.2.2:8443#SJC 5.00 MB/s", { exact: true })).toHaveCount(1);
  await expect(processPanel.getByText("4.4.4.4:443#NRT 15.00 MB/s", { exact: true })).toHaveCount(1);
  await expect(processPanel.getByText("3.3.3.3:2053#HKG 4.90 MB/s", { exact: true })).toHaveCount(0);
});

test("mobile dashboard shows pure IP in speed table and port in process trace across cancel cooling", async ({ page }) => {
  test.setTimeout(30000);
  await page.setViewportSize({ width: 390, height: 844 });

  await page.route((url) => url.pathname.startsWith("/api/"), async (route) => {
    const url = new URL(route.request().url());
    if (url.pathname === "/api/health") {
      await route.fulfill({ json: { auth_required: false, ok: true, service: "cfst-webui" } });
      return;
    }
    if (url.pathname === "/api/platform/GetAppInfo") {
      await route.fulfill({
        json: {
          code: "TEST_OK",
          data: { current_version: "test", install_mode: "webui", platform: "android", release_url: "" },
          message: "",
          ok: true,
          schema_version: schemaVersion,
          task_id: null,
          warnings: [],
        },
      });
      return;
    }
    if (url.pathname === "/api/command/config.load") {
      await route.fulfill({
        json: {
          code: "TEST_OK",
          data: {
            config_snapshot: {
              probe: {
                concurrency: { stage1: 200, stage2: 6, stage3: 2 },
                download_speed_sample_interval_ms: 1000,
                strategy: "full",
                thresholds: { min_download_mb_s: 10 },
              },
            },
          },
          message: "",
          ok: true,
          schema_version: schemaVersion,
          task_id: null,
          warnings: [],
        },
      });
      return;
    }
    await route.fulfill({
      json: { code: "TEST_OK", data: {}, message: "", ok: true, schema_version: schemaVersion, task_id: null, warnings: [] },
    });
  });

  await page.addInitScript((version: string) => {
    class FakeEventSource {
      onerror: (() => void) | null = null;
      onmessage: ((message: { data: string }) => void) | null = null;

      constructor(_url: string) {
        const push = (event: string, seq: number, payload: Record<string, unknown>) => {
          this.onmessage?.({
            data: JSON.stringify({ event, payload, schema_version: version, seq, task_id: "task-mobile-1", ts: "2026-11-19T10:00:00.000Z" }),
          });
        };
        window.setTimeout(() => {
          push("probe.speed", 1, {
            average_ready: true,
            average_speed_mb_s: 8,
            bytes_read: 1024,
            colo: "NRT",
            current_ready: true,
            current_speed_mb_s: 11,
            elapsed_ms: 1000,
            ip: "1.1.1.1",
            port: 8443,
            stage: "stage3_get",
          });
        }, 1200);
        window.setTimeout(() => {
          push("probe.cooling", 2, { reason: "cancel requested", recoverable: false });
        }, 1800);
      }

      close() {
        // no-op
      }
    }

    Object.defineProperty(window, "EventSource", { configurable: true, value: FakeEventSource });
  }, schemaVersion);

  await page.goto("/");

  const table = page.getByRole("table", { name: "实时测速详情" });
  await expect(table.getByText("1.1.1.1", { exact: true })).toBeVisible();
  await expect(table.getByText("1.1.1.1:8443")).toHaveCount(0);
  await expect(page.getByText("任务进入冷却", { exact: true })).toBeVisible();
  await expect(page.getByText("取消请求", { exact: true })).toBeVisible();
  await expect(page.getByText("cancel requested", { exact: true })).toHaveCount(0);
  await expect(page.getByText("1.1.1.1:8443#NRT 11.00 MB/s", { exact: true })).toBeVisible();
});
