import { expect, test } from "@playwright/test";
import { normalizeSourceConfig } from "../packages/frontend/src/lib/bridge/config";
import { sourceBackend } from "./helpers/source-backend";

const schemaVersion = "phase1-bridge-v1";
const isApiRoute = (url: URL) => url.pathname.startsWith("/api/");

test.beforeEach(async ({ page }) => {
  await page.route(isApiRoute, async (route) => {
    const url = new URL(route.request().url());
    if (url.pathname === "/api/health") {
      // 必须带上服务自述字段：前端用 service=cfst-webui 认定这是 CFST WebUI 服务（并据此
      // 决定要不要提示访问令牌）。缺这个字段会被当成普通静态页面：通道仍走 WebUI，但带
      // 令牌的部署无法弹出令牌输入。
      await route.fulfill({ json: { auth_required: false, ok: true, service: "cfst-webui" } });
      return;
    }
    if (url.pathname === "/api/events/probe") {
      await route.fulfill({
        body: ": connected\n\n",
        contentType: "text/event-stream",
        headers: { "Cache-Control": "no-cache" },
      });
      return;
    }

    const method = decodeURIComponent(url.pathname.slice("/api/app/".length));
    const data =
      method === "GetAppInfo"
        ? {
            current_version: "1.8.9-test",
            install_mode: "webui",
            platform: "webui",
            release_url: "",
          }
        : {};
    await route.fulfill({
      json: {
        code: "TEST_OK",
        data,
        message: "",
        ok: true,
        schema_version: schemaVersion,
        task_id: null,
        warnings: [],
      },
    });
  });
});

test("loads the WebUI and navigates its primary sections", async ({ page }) => {
  await page.goto("/");

  await expect(page).toHaveTitle("CFST-GUI");
  await expect(
    page.getByRole("navigation", { name: "桌面导航" }),
  ).toBeVisible();

  const sections = [
    ["任务看板", "任务看板"],
    ["当前结果", "当前测速结果"],
    ["输入源", "输入源"],
    ["系统配置", "系统配置"],
    ["DNS 读取", "DNS 记录读取"],
  ];
  for (const [buttonName, heading] of sections) {
    await page.getByRole("button", { name: buttonName, exact: true }).click();
    await expect(page.locator("header h1")).toHaveText(heading);
  }
});

for (const platform of ["android", "webui"] as const) {
  test(`uses the expected navigation transition on ${platform}`, async ({ page }) => {
    await page.route("**/api/platform/GetAppInfo", async (route) => {
      await route.fulfill({
        json: {
          code: "TEST_OK",
          data: {
            current_version: "test",
            install_mode: "webui",
            platform,
            release_url: "",
          },
          message: "",
          ok: true,
          schema_version: schemaVersion,
          task_id: null,
          warnings: [],
        },
      });
    });
    await page.addInitScript(() => {
      Object.defineProperty(document, "startViewTransition", {
        configurable: true,
        value: (callback: () => void) => {
          document.documentElement.dataset.transitionCalled = "true";
          callback();
          return { finished: Promise.resolve() };
        },
      });
    });
    const appInfo = page.waitForResponse((response) => response.url().includes("/api/platform/GetAppInfo"));
    await page.goto("/");
    await appInfo;
    await page.getByRole("button", { name: "当前结果", exact: true }).click();
    await expect(page.locator("header h1")).toHaveText("当前测速结果");
    await expect(page.locator("html")).not.toHaveAttribute("data-transition-called", "true");
    await page.getByRole("button", { name: "系统配置", exact: true }).click();
    await expect(page.locator("header h1")).toHaveText("系统配置");
    await expect(page.getByRole("switch", { name: "高级设置" })).toHaveCount(0);
    for (const domain of ["通用设置", "数据与存储", "网络与任务", "自动化与导出", "安全与诊断", "关于"]) {
      await expect(page.getByRole("heading", { name: `${domain} 查看说明`, exact: true })).toBeVisible();
    }
  });
}

test("builds settings section content on first expand", async ({ page }) => {
  await page.goto("/");
  await page.getByRole("button", { name: "系统配置", exact: true }).click();
  await expect(page.getByRole("heading", { name: "通用设置" })).toBeVisible();
  const sectionContent = page.locator(".settings-view-root details > div");
  expect(await sectionContent.count()).toBe(0);
  await page.locator(".settings-view-root summary").first().click();
  await expect.poll(() => sectionContent.count()).toBeGreaterThan(0);
});

test("displays about section with contact links, legal viewers, and tech stack", async ({ page }) => {
  await page.goto("/");
  await page.getByRole("button", { name: "系统配置", exact: true }).click();
  await expect(page.getByRole("heading", { name: "关于 查看说明", exact: true })).toBeVisible();

  const aboutDetails = page.locator("details").filter({ has: page.getByRole("heading", { name: "关于 CFST-GUI", exact: true }) });
  await aboutDetails.locator("summary").click();

  await expect(aboutDetails).toContainText("https://t.me/axuitomo_pindao?direct");
  await expect(aboutDetails).toContainText("https://t.me/CFSTGUI");
  await expect(aboutDetails).toContainText("GNU General Public License v3.0");
  await expect(aboutDetails).toContainText("THIRD-PARTY-NOTICES.md");
  await expect(aboutDetails).toContainText("Vue (Vapor Mode)");
  await expect(aboutDetails).toContainText("Wails");
  await expect(aboutDetails).toContainText("Capacitor");

  await aboutDetails.getByRole("button", { name: "查看许可证全文" }).click();
  const licenseDialog = page.getByRole("dialog", { name: "项目许可证 (GNU GPL v3.0)" });
  await expect(licenseDialog).toBeVisible();
  await expect(licenseDialog.locator("pre")).toContainText("GNU GENERAL PUBLIC LICENSE");
  await licenseDialog.getByRole("button", { name: "关闭" }).click();
  await expect(licenseDialog).toHaveCount(0);

  await aboutDetails.getByRole("button", { name: "查看第三方许可证" }).click();
  const noticesDialog = page.getByRole("dialog", { name: "第三方许可证声明" });
  await expect(noticesDialog).toBeVisible();
  await expect(noticesDialog.locator("pre")).toContainText("Frontend and Capacitor Packages");
  await noticesDialog.getByPlaceholder("按包名、模块名或协议关键字筛选").fill("quic-go");
  await expect(noticesDialog.locator("pre")).toContainText("quic-go");
  await expect(noticesDialog).toContainText(/匹配 \d+ 行/);
  await noticesDialog.getByRole("button", { name: "关闭" }).click();
  await expect(noticesDialog).toHaveCount(0);
});
test("adds sources from the group header and remembers collapsed group settings", async ({
  page,
}) => {
  await page.emulateMedia({ reducedMotion: "reduce" });
  await page.goto("/");
  await page.getByRole("button", { name: "输入源", exact: true }).click();
  await expect(page.locator("header h1")).toHaveText("输入源");

  const expandGroup = page.getByRole("button", { name: "展开输入组设置" });
  await expect(expandGroup).toHaveAttribute("aria-expanded", "false");
  await expandGroup.click();
  await expect(page.getByLabel("输入组 IP 模式")).toBeVisible();
  await page.getByRole("button", { name: "折叠输入组设置" }).click();
  await page.reload();
  await page.getByRole("button", { name: "输入源", exact: true }).click();
  await expect(page.locator("header h1")).toHaveText("输入源");
  await expect(page.getByRole("button", { name: "展开输入组设置" })).toHaveAttribute(
    "aria-expanded",
    "false",
  );

  await page.getByRole("button", { name: "添加输入源" }).first().click();
  await page.getByRole("menuitem", { name: /手动输入/ }).click();
  await expect(page.locator("textarea")).toBeVisible();
});

for (const reducedMotion of ["no-preference", "reduce"] as const) {
  test(`resets mobile scroll on navigation (${reducedMotion})`, async ({ page }) => {
    await page.setViewportSize({ width: 390, height: 500 });
    await page.emulateMedia({ reducedMotion });
    await page.goto("/");
    await page.getByRole("button", { name: "配置", exact: true }).click();
    const main = page.locator(".mobile-main");
    await expect(page.getByRole("heading", { name: "通用设置" })).toBeVisible();
    await main.evaluate((element) => {
      element.scrollTop = 600;
    });
    await expect.poll(() => main.evaluate((element) => element.scrollTop)).toBeGreaterThan(0);
    await page.getByRole("button", { name: "配置", exact: true }).click();
    await expect.poll(() => main.evaluate((element) => element.scrollTop)).toBeGreaterThan(0);
    await page.getByRole("button", { name: "来源", exact: true }).click();
    await expect(page.getByRole("heading", { name: "输入组" })).toBeVisible();
    await expect.poll(() => main.evaluate((element) => element.scrollTop)).toBe(0);
  });
}

test("keeps layout transitions disabled on phone and expands group settings without a fade", async ({ page }) => {
  await page.setViewportSize({ width: 390, height: 844 });
  await page.goto("/");
  await page.getByRole("button", { name: "来源", exact: true }).click();
  await expect(page.getByRole("heading", { name: "输入组" })).toBeVisible();

  await page.getByRole("button", { name: "添加输入源" }).first().click();
  await page.getByRole("menuitem", { name: /手动输入/ }).click();
  const content = page.locator("textarea");
  await expect(content).toBeVisible();
  await content.fill("1.1.1.1");
  await expect(page.getByText(/内容已填写，尚未检查/)).toHaveCount(0);

  const transitionDurations = await page.locator("body").evaluate((body) => {
    const general = document.createElement("div");
    general.className = "ui-reveal-enter-active";
    const group = document.createElement("div");
    group.className = "source-group-enter-active";
    body.append(general, group);
    const durations = [getComputedStyle(general).transitionDuration, getComputedStyle(group).transitionDuration];
    general.remove();
    group.remove();
    return durations;
  });
  expect(transitionDurations[0]).toBe("0s");
  expect(transitionDurations[1]).toBe("0s");
  const scrollbar = await page.locator("html").evaluate((element) => getComputedStyle(element).scrollbarWidth);
  expect(scrollbar).toBe("none");
  await expect(page.locator(".mobile-main")).toHaveCSS("overflow-y", "auto");
  await expect(page.locator("html")).toHaveJSProperty("scrollWidth", 390);
});


test("keeps navigation available when config hydration fails", async ({ page }) => {
  await page.unroute(isApiRoute);
  await page.route(isApiRoute, async (route) => {
    const url = new URL(route.request().url());
    // 健康检查仍然可用：本用例覆盖的是业务命令失败后导航不受影响，而不是后端整体不可达。
    if (url.pathname === "/api/health") {
      await route.fulfill({ json: { auth_required: false, ok: true, service: "cfst-webui" } });
      return;
    }
    await route.fulfill({
      json: { message: "WebUI unavailable", ok: false },
      status: 404,
    });
  });

  await page.goto("/");
  await page.getByRole("button", { name: "输入源", exact: true }).click();
  await expect(page.locator("header h1")).toHaveText("输入源");

  await page.getByRole("button", { name: "系统配置", exact: true }).click();
  await expect(page.locator("header h1")).toHaveText("系统配置");
});


test("restores task events after an initial subscription failure", async ({ page }) => {
  let subscriptions = 0;
  await page.route("**/api/health", async (route) => {
    await route.fulfill({ json: { auth_required: true, ok: true, service: "cfst-webui" } });
  });
  await page.route("**/api/events/probe?*", async (route) => {
    subscriptions++;
    await route.fulfill({ body: ": connected\n\n", contentType: "text/event-stream" });
  });
  await page.goto("/");
  const promptDialog = page.getByRole("dialog", { name: "请输入 CFST WebUI 访问令牌" });
  await expect(promptDialog).toBeVisible();
  await promptDialog.getByPlaceholder("访问令牌").fill("fixture");
  await promptDialog.getByRole("button", { name: "确认" }).click();
  await expect(promptDialog).toHaveCount(0);
  await expect.poll(() => subscriptions).toBe(1);
  await page.getByRole("button", { name: "输入源", exact: true }).click();
  await expect(page.locator("header h1")).toHaveText("输入源");
  expect(subscriptions).toBe(1);
});

test.describe("android touch select sheets", () => {
  test.use({ hasTouch: true, viewport: { width: 390, height: 844 } });

  test("keeps results page bottom sheets open after touch tap", async ({ page }) => {
    await page.route("**/api/platform/GetAppInfo", async (route) => {
      await route.fulfill({
        json: {
          code: "TEST_OK",
          data: {
            current_version: "test",
            install_mode: "android",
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
    });

    const appInfo = page.waitForResponse((response) => response.url().includes("/api/platform/GetAppInfo"));
    await page.goto("/");
    await appInfo;

    await page.getByRole("button", { name: "结果", exact: true }).tap();
    await expect(page.getByRole("heading", { name: "当前测速结果" })).toBeVisible();

    for (const label of ["排序", "国家/地区", "时间范围"]) {
      await page.getByLabel(label, { exact: true }).tap();
      const dialog = page.getByRole("dialog", { name: label });
      await expect(dialog).toBeVisible();
      await page.waitForTimeout(200);
      await expect(dialog).toBeVisible();
      await dialog.getByRole("button", { name: "关闭" }).tap();
      await expect(dialog).toHaveCount(0);
    }

    await page.getByLabel("排序", { exact: true }).tap();
    const sortDialog = page.getByRole("dialog", { name: "排序" });
    await expect(sortDialog).toBeVisible();
    await sortDialog.getByRole("option", { name: "追踪延迟" }).tap();
    await expect(sortDialog).toHaveCount(0);
    await expect(page.getByLabel("排序", { exact: true })).toHaveValue("trace");
  });
});

test("reloads current task results when returning to the results view", async ({ page }) => {
  const snapshot = {
    completed_at: "2026-12-01T12:00:00Z",
    current_stage: "completed",
    progress: { failed: 0, passed: 1, processed: 1, qualified_target: 1, total: 1 },
    runtime_attached: false,
    session_state: "persisted_only",
    started_at: "2026-12-01T11:59:00Z",
    status: "completed",
    task_id: "task-restore-1",
    updated_at: "2026-12-01T12:00:00Z",
  };
  await page.route("**/api/command/task.list", async (route) => {
    await route.fulfill({
      json: {
        code: "TEST_OK",
        data: { items: [snapshot] },
        message: "",
        ok: true,
        schema_version: schemaVersion,
        task_id: snapshot.task_id,
        warnings: [],
      },
    });
  });
  await page.route("**/api/command/task.get", async (route) => {
    await route.fulfill({
      json: {
        code: "TEST_OK",
        data: snapshot,
        message: "",
        ok: true,
        schema_version: schemaVersion,
        task_id: snapshot.task_id,
        warnings: [],
      },
    });
  });
  await page.route("**/api/command/task.results", async (route) => {
    await route.fulfill({
      json: {
        code: "TEST_OK",
        data: {
          count: 1,
          results: [
            {
              address: "1.1.1.1",
              colo: "HKG",
              download_mbps: 42.5,
              export_status: "exported",
              max_download_mbps: 60.0,
              source_port: null,
              stage_status: "completed",
              tcp_latency_ms: 15.2,
              test_port: 443,
              trace_latency_ms: 28.4,
            },
          ],
          total_count: 1,
        },
        message: "",
        ok: true,
        schema_version: schemaVersion,
        task_id: "task-restore-1",
        warnings: [],
      },
    });
  });

  await page.goto("/");
  await page.getByRole("button", { name: "当前结果", exact: true }).click();
  await expect(page.locator("tbody tr.desktop-data-row")).toHaveCount(1);

  await page.getByRole("button", { name: "系统配置", exact: true }).click();
  await expect(page.locator("header h1")).toHaveText("系统配置");

  await page.getByRole("button", { name: "当前结果", exact: true }).click();
  await expect(page.locator("header h1")).toHaveText("当前测速结果");
  await expect(page.locator("tbody tr.desktop-data-row")).toHaveCount(1);
});

test("shows generated share token dialog and keeps source group actions unwrapped on mobile", async ({ page }) => {
  await sourceBackend(page, [
    normalizeSourceConfig({ id: "src-1", name: "手动源", kind: "inline", content: "1.1.1.1", enabled: true }, 0),
  ]);

  await page.setViewportSize({ width: 390, height: 844 });
  await page.goto("/");
  await page.getByRole("button", { name: "来源", exact: true }).click();

  // 打开输入组设置并点击分享：即使在剪贴板受限环境也必须弹出包含 CFST1: 口令的可见结果窗口
  await page.getByRole("button", { name: "展开输入组设置" }).click();
  await expect(page.getByLabel("节点筛选（可选）")).toBeVisible();
  await page.getByRole("button", { name: "分享", exact: true }).click();

  const shareDialog = page.getByRole("dialog", { name: /分享输入组/ });
  await expect(shareDialog).toBeVisible();
  await expect(shareDialog.locator("input")).toHaveValue(/^CFST1:/);
  await shareDialog.getByRole("button", { name: "关闭" }).click();

  // 打开输入组管理并确认「切换」按钮保持单行不折成两行
  await page.getByRole("button", { name: "展开输入组管理" }).click();
  const switchBtn = page.getByRole("button", { name: "切换", exact: true }).first();
  await expect(switchBtn).toBeVisible();
  const switchBox = await switchBtn.boundingBox();
  expect(switchBox).not.toBeNull();
  expect(switchBox!.height).toBeLessThanOrEqual(40);
  await expect.poll(() => page.evaluate(() => document.documentElement.scrollWidth <= window.innerWidth)).toBe(true);
});

test("reorders download speedtest URLs via vertical drag and drop", async ({ page }) => {
  await sourceBackend(page, [
    normalizeSourceConfig({ id: "src-1", name: "手动源", kind: "inline", content: "1.1.1.1", enabled: true }, 0),
  ]);

  await page.setViewportSize({ width: 1280, height: 900 });
  await page.goto("/");
  await page.getByRole("button", { name: "系统配置", exact: true }).click();
  await page.getByRole("heading", { name: "探测策略" }).click();

  await page.getByPlaceholder("添加新的测速地址，例如 https://example.com/512m").fill("https://third.example.com/512m");
  await page.getByRole("button", { name: "添加地址" }).click();

  const handles = page.getByRole("button", { name: "上下拖动排序（可用方向键上下调整）" });
  await expect(handles).toHaveCount(4);
  const urlTexts = page.locator("ul li p.font-mono");
  await expect(urlTexts).toHaveText([
    "https://speed.cloudflare.com/__down?bytes=99999999",
    "https://st.net24.de5.net/512m",
    "https://st.net64.loc.cc/512m",
    "https://third.example.com/512m",
  ]);

  const firstHandleBox = await handles.nth(0).boundingBox();
  const fourthHandleBox = await handles.nth(3).boundingBox();
  expect(firstHandleBox).not.toBeNull();
  expect(fourthHandleBox).not.toBeNull();

  await page.mouse.move(firstHandleBox!.x + firstHandleBox!.width / 2, firstHandleBox!.y + firstHandleBox!.height / 2);
  await page.mouse.down();
  await page.mouse.move(fourthHandleBox!.x + fourthHandleBox!.width / 2, fourthHandleBox!.y + fourthHandleBox!.height + 8, { steps: 10 });
  await page.mouse.up();

  await expect(urlTexts).toHaveText([
    "https://st.net24.de5.net/512m",
    "https://st.net64.loc.cc/512m",
    "https://third.example.com/512m",
    "https://speed.cloudflare.com/__down?bytes=99999999",
  ]);
  await expect(page.getByLabel("当前测速地址（主用 URL）")).toHaveValue("https://st.net24.de5.net/512m");

  // 把 #4 拖回 #1，主用地址同步切换为新的 #1
  const updatedFirstBox = await handles.nth(0).boundingBox();
  const updatedFourthBox = await handles.nth(3).boundingBox();
  expect(updatedFirstBox).not.toBeNull();
  expect(updatedFourthBox).not.toBeNull();

  await page.mouse.move(updatedFourthBox!.x + updatedFourthBox!.width / 2, updatedFourthBox!.y + updatedFourthBox!.height / 2);
  await page.mouse.down();
  await page.mouse.move(updatedFirstBox!.x + updatedFirstBox!.width / 2, Math.max(0, updatedFirstBox!.y - 8), { steps: 10 });
  await page.mouse.up();

  await expect(urlTexts).toHaveText([
    "https://speed.cloudflare.com/__down?bytes=99999999",
    "https://st.net24.de5.net/512m",
    "https://st.net64.loc.cc/512m",
    "https://third.example.com/512m",
  ]);
  await expect(page.getByLabel("当前测速地址（主用 URL）")).toHaveValue("https://speed.cloudflare.com/__down?bytes=99999999");

  // 点击「设为当前」后，选中地址应同时置顶到 #1 并更新主用 URL
  await page.locator("ul li").nth(2).getByRole("button", { name: "设为当前" }).click();
  await expect(urlTexts).toHaveText([
    "https://st.net64.loc.cc/512m",
    "https://speed.cloudflare.com/__down?bytes=99999999",
    "https://st.net24.de5.net/512m",
    "https://third.example.com/512m",
  ]);
  await expect(page.getByLabel("当前测速地址（主用 URL）")).toHaveValue("https://st.net64.loc.cc/512m");
});

test("applies collapsed copy options to both batch copy and row copy", async ({ page }) => {
  const snapshot = {
    completed_at: "2026-12-01T12:00:00Z",
    current_stage: "completed",
    progress: { failed: 0, passed: 1, processed: 1, qualified_target: 1, total: 1 },
    runtime_attached: false,
    session_state: "persisted_only",
    started_at: "2026-12-01T11:59:00Z",
    status: "completed",
    task_id: "task-copy-1",
    updated_at: "2026-12-01T12:00:00Z",
  };
  await page.addInitScript(() => {
    const copied: string[] = [];
    (window as unknown as { __copiedTexts?: string[] }).__copiedTexts = copied;
    Object.defineProperty(navigator, "clipboard", {
      configurable: true,
      value: {
        writeText: async (text: string) => {
          copied.push(text);
        },
      },
    });
  });

  await page.route("**/api/command/task.list", async (route) => {
    await route.fulfill({
      json: {
        code: "TEST_OK",
        data: { items: [snapshot] },
        message: "",
        ok: true,
        schema_version: schemaVersion,
        task_id: snapshot.task_id,
        warnings: [],
      },
    });
  });
  await page.route("**/api/command/task.get", async (route) => {
    await route.fulfill({
      json: {
        code: "TEST_OK",
        data: snapshot,
        message: "",
        ok: true,
        schema_version: schemaVersion,
        task_id: snapshot.task_id,
        warnings: [],
      },
    });
  });
  await page.route("**/api/command/task.results", async (route) => {
    await route.fulfill({
      json: {
        code: "TEST_OK",
        data: {
          count: 1,
          results: [
            {
              address: "1.1.1.1",
              colo: "HKG",
              download_mbps: 18.25,
              export_status: "exported",
              max_download_mbps: 24.68,
              source_port: 80,
              stage_status: "completed",
              tcp_latency_ms: 15.2,
              test_port: 443,
              trace_latency_ms: 28.4,
            },
          ],
          total_count: 1,
        },
        message: "",
        ok: true,
        schema_version: schemaVersion,
        task_id: snapshot.task_id,
        warnings: [],
      },
    });
  });

  await page.goto("/");
  await page.getByRole("button", { name: "当前结果", exact: true }).click();
  await expect(page.locator("tbody tr.desktop-data-row")).toHaveCount(1);

  await expect(page.getByRole("checkbox", { name: "复制带端口" })).toHaveCount(0);
  await page.getByRole("button", { name: "复制选项" }).click();
  await page.getByRole("checkbox", { name: "复制带速度" }).check();
  await page.getByRole("checkbox", { name: "复制带地区码" }).check();
  await page.getByRole("checkbox", { name: "复制带备注：中文国家" }).check();

  await page.getByRole("button", { name: "复制 IP (1)" }).click();
  await page.locator("tbody tr.desktop-data-row").getByRole("button", { name: "复制", exact: true }).click();

  await page.getByRole("button", { name: "复制选项" }).click();
  await page.getByRole("dialog", { name: "复制选项" }).getByRole("button", { name: "平均速率", exact: true }).click();
  await page.getByRole("checkbox", { name: "复制带端口" }).uncheck();
  await page.locator("tbody tr.desktop-data-row").getByRole("button", { name: "复制", exact: true }).click();

  const copied = await page.evaluate(() => (window as unknown as { __copiedTexts?: string[] }).__copiedTexts ?? []);
  expect(copied).toEqual([
    "1.1.1.1:443#HKG-中国香港-24.68MB/s",
    "1.1.1.1:443#HKG-中国香港-24.68MB/s",
    "1.1.1.1#HKG-中国香港-18.25MB/s",
  ]);
});

test("toggles result display columns and shows DNS-resolved source domain left of IP on desktop and left of TPE on mobile", async ({ page }) => {
  const snapshot = {
    completed_at: "2026-04-12T10:00:10Z",
    current_stage: "stage3_get",
    progress: { failed: 0, passed: 2, processed: 2, stage: "stage3_get", total: 2 },
    started_at: "2026-04-12T10:00:00Z",
    status: "completed",
    task_context: { current_test_port: 443, global_tcp_port: 443, port_policy: "fixed_global", source_port_values: [] },
    task_id: "task-columns-1",
    updated_at: "2026-04-12T10:00:10Z",
  };
  await page.route("**/api/command/task.list", async (route) => {
    await route.fulfill({
      json: { code: "TEST_OK", data: { items: [snapshot] }, message: "", ok: true, schema_version: schemaVersion, task_id: snapshot.task_id, warnings: [] },
    });
  });
  await page.route("**/api/command/task.get", async (route) => {
    await route.fulfill({
      json: { code: "TEST_OK", data: snapshot, message: "", ok: true, schema_version: schemaVersion, task_id: snapshot.task_id, warnings: [] },
    });
  });
  await page.route("**/api/command/task.results", async (route) => {
    await route.fulfill({
      json: {
        code: "TEST_OK",
        data: {
          count: 2,
          results: [
            {
              address: "203.0.113.10",
              colo: "TPE",
              download_mbps: 25.5,
              export_status: "exported",
              max_download_mbps: 31.2,
              source_domain: "edge.example.com",
              source_port: null,
              stage_status: "completed",
              tcp_latency_ms: 14.0,
              test_port: 443,
              trace_latency_ms: 26.0,
            },
            {
              address: "1.1.1.1",
              colo: "TPE",
              download_mbps: 18.25,
              export_status: "exported",
              max_download_mbps: 22.0,
              source_domain: null,
              source_port: null,
              stage_status: "completed",
              tcp_latency_ms: 16.0,
              test_port: 443,
              trace_latency_ms: 28.0,
            },
          ],
          total_count: 2,
        },
        message: "",
        ok: true,
        schema_version: schemaVersion,
        task_id: snapshot.task_id,
        warnings: [],
      },
    });
  });

  await page.setViewportSize({ width: 1280, height: 900 });
  await page.goto("/");
  await page.getByRole("button", { name: "当前结果", exact: true }).click();
  await expect(page.locator("tbody tr.desktop-data-row")).toHaveCount(2);

  // 默认隐藏域名来源
  await expect(page.locator("thead th", { hasText: "域名来源" })).toHaveCount(0);
  await page.getByRole("button", { name: "列表显示" }).click();
  await page.getByRole("checkbox", { name: "域名来源" }).check();

  // 桌面端最左列为多选复选框，「域名来源」在「IP 地址」左侧
  const headers = await page.locator("thead th").allInnerTexts();
  expect(headers.findIndex((text) => text.includes("域名来源"))).toBe(1);
  expect(headers.findIndex((text) => text.includes("IP 地址"))).toBe(2);
  await expect(page.locator("tbody tr.desktop-data-row").nth(0).locator("td").nth(1)).toHaveText("edge.example.com");
  await expect(page.locator("tbody tr.desktop-data-row").nth(1).locator("td").nth(1)).toHaveText("-");

  // 关闭 TCP 列并检查
  await page.getByRole("checkbox", { name: "TCP" }).uncheck();
  await expect(page.locator("thead th", { hasText: "TCP" })).toHaveCount(0);

  // 恢复默认后切到手机端验证（域名来源默认隐藏；开启后仅域名解析行在 TPE 左侧显示）
  await page.getByRole("button", { name: "恢复默认" }).click();
  await page.setViewportSize({ width: 390, height: 844 });
  const cards = page.locator("article.ui-card").filter({ has: page.locator("p.font-mono") });
  await expect(cards).toHaveCount(2);
  await expect(cards.nth(0)).toContainText("TPE · 中国台湾 · 443");
  await expect(cards.nth(0)).not.toContainText("edge.example.com");

  await page.getByRole("button", { name: "列表显示" }).click();
  await page.getByRole("checkbox", { name: "域名来源" }).check();
  await expect(cards.nth(0)).toContainText("edge.example.com · TPE · 中国台湾 · 443");
  await expect(cards.nth(1)).toContainText("TPE · 中国台湾 · 443");
  await expect(cards.nth(1)).not.toContainText("edge.example.com");
});
