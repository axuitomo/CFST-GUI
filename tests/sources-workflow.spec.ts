import { expect, test } from "@playwright/test";
import { normalizeSourceConfig } from "../packages/frontend/src/lib/bridge/config";
import { sourceBackend } from "./helpers/source-backend";

for (const mobile of [false, true]) {
  test(`adds typed sources, checks locally and reuses the group (${mobile ? "mobile" : "desktop"})`, async ({
    page,
  }) => {
    if (mobile) await page.setViewportSize({ width: 390, height: 844 });
    const backend = await sourceBackend(page);
    await page.goto("/");
    await page.getByRole("button", { name: mobile ? "来源" : "输入源", exact: true }).click();
    await page.getByRole("button", { name: "展开输入组设置" }).click();
    await page.getByRole("button", { name: "添加输入源" }).first().click();
    await page.getByRole("menuitem", { name: /手动输入/ }).click();
    const content = page.locator("textarea");
    await expect(content).toBeVisible();
    await expect(
      page.getByText("请粘贴 IP、CIDR 或域名，每行一条。", { exact: true }),
    ).toHaveCount(0);
    await content.fill("1.1.1.1\nbad");
    await page.getByRole("button", { name: "检查并预览", exact: true }).click();
    await expect(page.getByText("已读取 1 条候选。", { exact: false })).toBeVisible();
    await expect(
      page.getByText("忽略 1 条非法输入，请检查原始名单。", { exact: true }),
    ).toBeVisible();
    await content.fill("1.0.0.1");
    await expect(page.getByText("内容已填写，尚未检查。", { exact: false })).toHaveCount(0);
    await expect(page.getByText("已读取 1 条候选。", { exact: false })).toHaveCount(0);

    await page.getByRole("combobox", { name: "输入组 IP 模式" }).selectOption("mcis");
    await page.getByRole("button", { name: "添加输入源" }).first().click();
    await page.getByRole("menuitem", { name: "URL 列表" }).click();
    const url = page.getByPlaceholder("https://example.com/ips.txt 或 example.com/ips.txt");
    await url.fill("ftp://example.com/ips");
    await expect(
      page.getByText("链接必须是有效的 HTTP 或 HTTPS 地址。", { exact: true }),
    ).toBeVisible();
    await expect(
      url.locator("xpath=ancestor::article").getByRole("button", { name: "检查并预览" }),
    ).toBeDisabled();
    await url.fill("https://unavailable.example/ips.txt");
    await url
      .locator("xpath=ancestor::article")
      .getByRole("button", { name: "检查并预览" })
      .click();
    await expect(page.getByText("来源服务器返回 503", { exact: false })).toBeVisible();
    await url.fill("example.com/ips.txt");
    await expect(page.getByText("来源服务器返回 503", { exact: false })).toHaveCount(0);

    await page.getByRole("button", { name: "复制当前组并编辑" }).click();
    await expect.poll(() => backend.profiles.items.length).toBe(2);
    await expect.poll(() => backend.profiles.active_profile_id).not.toBe("original");
    expect(backend.profiles.items[0].sources).toHaveLength(2);
    expect(backend.profiles.items[0].sources.every((source) => source.ip_mode === "mcis")).toBe(
      true,
    );
    await expect(page.getByRole("combobox", { name: "输入组 IP 模式" })).toHaveValue("mcis");
    await expect.poll(() => backend.snapshot().source_ip_mode).toBe("mcis");
    await page.getByRole("button", { name: "添加输入源" }).first().click();
    await page.getByRole("menuitem", { name: "本地文件" }).click();
    const filePath = page.getByPlaceholder("/data/cfips/ip.txt");
    await expect(filePath).toBeVisible();
    await filePath.fill("copy-only.txt");
    await page.getByRole("button", { name: "展开输入组管理", exact: true }).click();
    await page.getByRole("button", { name: "更新并保存当前输入组" }).click();
    await expect.poll(() => backend.profiles.items[1].sources.length).toBe(3);
    expect(backend.profiles.items[0].sources).toHaveLength(2);
    expect(backend.profiles.items[1].sources[2].ip_mode).toBe("mcis");
    await page.screenshot({
      path: `test-results/sources-${mobile ? "mobile" : "desktop"}.png`,
      fullPage: true,
    });
  });
}

test("retains mixed legacy modes until the user unifies them", async ({ page }) => {
  const backend = await sourceBackend(page, [
    normalizeSourceConfig({ id: "a", kind: "inline", content: "1.1.1.1", ip_mode: "mcis" }, 0),
    normalizeSourceConfig({ id: "b", kind: "inline", content: "1.0.0.1", ip_mode: "traverse" }, 1),
  ]);
  await page.goto("/");
  await page.getByRole("button", { name: "输入源", exact: true }).click();
  await page.getByRole("button", { name: "展开输入组设置" }).click();
  await expect(page.getByText("旧配置中的来源模式不同", { exact: false })).toBeVisible();
  expect(backend.profiles.items[0].sources.map((source) => source.ip_mode)).toEqual([
    "mcis",
    "traverse",
  ]);
  await page.getByRole("combobox", { name: "输入组 IP 模式" }).selectOption("traverse");
  await page.getByRole("button", { name: "展开输入组管理", exact: true }).click();
  await page.getByRole("button", { name: "更新并保存当前输入组" }).click();
  await expect
    .poll(() => backend.profiles.items[0].sources.map((source) => source.ip_mode))
    .toEqual(["traverse", "traverse"]);
  await expect(page.getByText("旧配置中的来源模式不同", { exact: false })).toHaveCount(0);
});

test("applies COLO filtering from the input group to source previews", async ({ page }) => {
  const backend = await sourceBackend(page);
  await page.goto("/");
  await expect(page.locator(".ui-toast").filter({ hasText: "配置已加载。" })).toBeVisible();
  await page.getByRole("button", { name: "输入源", exact: true }).click();
  await page.getByRole("button", { name: "展开输入组设置" }).click();
  await page.getByPlaceholder("JP,HKG,NRT,US,UK").first().fill("JP,HKG");
  await page.getByRole("button", { name: "黑名单", exact: true }).first().click();
  await expect(page.getByRole("button", { name: "黑名单", exact: true }).first()).toHaveClass(
    /bg-white/,
  );
  await page.getByRole("button", { name: "添加输入源" }).first().click();
  await page.getByRole("menuitem", { name: /手动输入/ }).click();
  await page.locator("textarea").first().fill("1.1.1.1");
  await expect(page.getByRole("button", { name: "黑名单", exact: true }).first()).toHaveClass(
    /bg-white/,
  );
  await page.getByRole("button", { name: "检查并预览", exact: true }).first().click();
  await expect.poll(() => backend.preview()?.colo_filter).toBe("JP,HKG");
  expect(backend.preview()?.colo_filter_mode).toBe("deny");
  await expect.poll(() => backend.profiles.items[0].colo_filter).toBe("JP,HKG");
  expect(backend.profiles.items[0].colo_filter_mode).toBe("deny");
});

test("retains empty-group edits when an older config save completes", async ({ page }) => {
  const backend = await sourceBackend(page);
  await page.goto("/");
  await expect(page.locator(".ui-toast").filter({ hasText: "配置已加载。" })).toBeVisible();
  await page.getByRole("button", { name: "输入源", exact: true }).click();
  await page.getByRole("button", { name: "展开输入组设置" }).click();

  let releaseSave: () => void = () => {};
  const heldSave = new Promise<void>((resolve) => {
    releaseSave = resolve;
  });
  let requested = false;
  await page.route(
    "**/api/command/config.save",
    async (route) => {
      const data = {
        config_snapshot: route.request().postDataJSON().config_snapshot,
        source_profiles: structuredClone(backend.profiles),
      };
      requested = true;
      await heldSave;
      await route.fulfill({ json: { ok: true, code: "TEST_OK", data } });
    },
    { times: 1 },
  );
  try {
    await page.getByPlaceholder("JP,HKG,NRT,US,UK").fill("JP,HKG");
    await page.getByRole("combobox", { name: "输入组 IP 模式" }).focus();
    await page.getByRole("combobox", { name: "输入组 IP 模式" }).selectOption("mcis");
    await page.getByRole("button", { name: "白名单", exact: true }).click();
    await expect.poll(() => requested).toBe(true);
    await page.getByRole("button", { name: "黑名单", exact: true }).click();
    const completed = page.waitForResponse((response) => response.url().endsWith("/config.save"));
    releaseSave();
    await completed;
    await page.getByRole("button", { name: "添加输入源" }).first().click();
    await page.getByRole("menuitem", { name: /手动输入/ }).click();
    await page.locator("textarea").fill("1.1.1.1");
    await expect(page.getByRole("button", { name: "黑名单", exact: true })).toHaveClass(/bg-white/);
    await page.getByRole("button", { name: "检查并预览", exact: true }).click();
    await expect.poll(() => backend.preview()?.colo_filter_mode).toBe("deny");
    expect(backend.preview()?.colo_filter).toBe("JP,HKG");
    await expect.poll(() => backend.profiles.items[0]?.colo_filter_mode).toBe("deny");
    expect(backend.profiles.items[0]?.colo_filter).toBe("JP,HKG");
  } finally {
    releaseSave();
  }
});

test("ignores a preview response after its input changes", async ({ page }) => {
  await sourceBackend(page);
  let releasePreview: () => void = () => {};
  const holdPreview = new Promise<void>((resolve) => {
    releasePreview = resolve;
  });
  let requested = false;
  await page.route("**/api/command/source.preview", async (route) => {
    requested = true;
    await holdPreview;
    await route.fulfill({
      json: {
        ok: true,
        data: { summary: { total_count: 999, invalid_count: 0 }, preview_entries: ["1.1.1.1"] },
      },
    });
  });
  await page.goto("/");
  await page.getByRole("button", { name: "输入源", exact: true }).click();
  await page.getByRole("button", { name: "添加输入源" }).first().click();
  await page.getByRole("menuitem", { name: /手动输入/ }).click();
  await page.locator("textarea").fill("1.1.1.1");
  await page.getByRole("button", { name: "检查并预览", exact: true }).click();
  await expect.poll(() => requested).toBe(true);
  await page.locator("textarea").fill("1.0.0.1");
  const completed = page.waitForResponse((response) => response.url().endsWith("/source.preview"));
  releasePreview();
  await completed;
  await expect(page.getByRole("button", { name: "检查并预览", exact: true })).toBeEnabled();
  await expect(page.getByText("内容已填写，尚未检查。", { exact: false })).toHaveCount(0);
  await expect(page.getByText("已读取 999", { exact: false })).toHaveCount(0);
});

test("keeps source header visible and avoids bounce when toggling cards and group panel", async ({
  page,
}) => {
  await sourceBackend(page, [
    normalizeSourceConfig({ id: "s1", name: "源一", kind: "url", url: "https://a.example/1.txt" }, 0),
    normalizeSourceConfig({ id: "s2", name: "源二", kind: "url", url: "https://b.example/2.txt" }, 1),
  ]);
  await page.goto("/");
  await page.getByRole("button", { name: "输入源", exact: true }).click();

  const card1 = page.locator("article[data-source-id='s1']");
  const card2 = page.locator("article[data-source-id='s2']");
  const heading1 = card1.getByRole("heading", { name: "源一" });

  // P0-1: 连续快速展开/收起 5 次，头部标题栏全程可见且不塌缩
  for (let i = 0; i < 5; i += 1) {
    await card1.getByRole("button", { name: "展开", exact: true }).click();
    await expect(heading1).toBeVisible();
    await card1.getByRole("button", { name: "收起", exact: true }).click();
    await expect(heading1).toBeVisible();
  }

  // 验证单次收起过程中下方卡片只单调上移，无先上跳再下弹或反向位移
  await card1.getByRole("button", { name: "展开", exact: true }).click();
  await expect(card1.getByPlaceholder("https://example.com/ips.txt 或 example.com/ips.txt")).toBeVisible();
  await page.waitForTimeout(320);
  await page.evaluate(() => {
    const win = window as unknown as { __card2Ys?: number[]; __tracking?: boolean };
    win.__card2Ys = [];
    win.__tracking = true;
    const sample = () => {
      const el = document.querySelector("article[data-source-id='s2']");
      if (el) win.__card2Ys!.push(el.getBoundingClientRect().top);
      if (win.__tracking) requestAnimationFrame(sample);
    };
    requestAnimationFrame(sample);
  });
  await card1.getByRole("button", { name: "收起", exact: true }).click();
  await page.waitForTimeout(300);
  const card2Ys = await page.evaluate(() => {
    const win = window as unknown as { __card2Ys?: number[]; __tracking?: boolean };
    win.__tracking = false;
    return win.__card2Ys || [];
  });
  expect(card2Ys.length).toBeGreaterThan(1);
  for (let i = 1; i < card2Ys.length; i += 1) {
    expect(card2Ys[i]).toBeLessThanOrEqual(card2Ys[i - 1] + 0.5);
  }
  await expect(card2).toBeVisible();

  // P0-2: 收起「输入组」面板时，下方第一张输入源卡片 Y 坐标单调向上移动
  await page.getByRole("button", { name: "展开输入组设置" }).click();
  await expect(page.getByRole("combobox", { name: "输入组 IP 模式" })).toBeVisible();
  await page.waitForTimeout(320);
  await page.evaluate(() => {
    const win = window as unknown as { __card1Ys?: number[]; __trackingGroup?: boolean };
    win.__card1Ys = [];
    win.__trackingGroup = true;
    const sample = () => {
      const el = document.querySelector("article[data-source-id='s1']");
      if (el) win.__card1Ys!.push(el.getBoundingClientRect().top);
      if (win.__trackingGroup) requestAnimationFrame(sample);
    };
    requestAnimationFrame(sample);
  });
  await page.getByRole("button", { name: "折叠输入组设置" }).click();
  await page.waitForTimeout(150);
  const card1Ys = await page.evaluate(() => {
    const win = window as unknown as { __card1Ys?: number[]; __trackingGroup?: boolean };
    win.__trackingGroup = false;
    return win.__card1Ys || [];
  });
  expect(card1Ys.length).toBeGreaterThan(1);
  for (let i = 1; i < card1Ys.length; i += 1) {
    expect(card1Ys[i]).toBeLessThanOrEqual(card1Ys[i - 1] + 0.5);
  }
});

test("closes the card action menu on outside click, Escape, group toggle, and scroll", async ({
  page,
}) => {
  await sourceBackend(page, [
    normalizeSourceConfig({ id: "m1", name: "菜单源一", kind: "url", url: "https://a.example/1.txt" }, 0),
    normalizeSourceConfig({ id: "m2", name: "菜单源二", kind: "url", url: "https://b.example/2.txt" }, 1),
    normalizeSourceConfig({ id: "m3", name: "菜单源三", kind: "url", url: "https://c.example/3.txt" }, 2),
    normalizeSourceConfig({ id: "m4", name: "菜单源四", kind: "url", url: "https://d.example/4.txt" }, 3),
    normalizeSourceConfig({ id: "m5", name: "菜单源五", kind: "url", url: "https://e.example/5.txt" }, 4),
    normalizeSourceConfig({ id: "m6", name: "菜单源六", kind: "url", url: "https://f.example/6.txt" }, 5),
  ]);
  await page.setViewportSize({ width: 1280, height: 520 });
  await page.goto("/");
  await page.getByRole("button", { name: "输入源", exact: true }).click();

  await page.getByLabel("菜单源一 更多操作").click();
  await expect(page.getByRole("menuitem", { name: "检查并预览", exact: true })).toHaveCount(1);

  // 打开另一个卡片菜单时前一个自动关闭
  await page.getByLabel("菜单源二 更多操作").click();
  await expect(page.getByRole("menuitem", { name: "检查并预览", exact: true })).toHaveCount(1);

  // Escape 关闭
  await page.keyboard.press("Escape");
  await expect(page.getByRole("menuitem", { name: "检查并预览", exact: true })).toHaveCount(0);

  // 点击空白处关闭
  await page.getByLabel("菜单源一 更多操作").click();
  await expect(page.getByRole("menuitem", { name: "检查并预览", exact: true })).toHaveCount(1);
  await page.locator("header").click({ position: { x: 20, y: 20 } });
  await expect(page.getByRole("menuitem", { name: "检查并预览", exact: true })).toHaveCount(0);

  // 展开输入组设置时关闭
  await page.getByLabel("菜单源一 更多操作").click();
  await expect(page.getByRole("menuitem", { name: "检查并预览", exact: true })).toHaveCount(1);
  await page.getByRole("button", { name: "展开输入组设置" }).click();
  await expect(page.getByRole("menuitem", { name: "检查并预览", exact: true })).toHaveCount(0);

  // 列表滚动时关闭
  await page.getByLabel("菜单源一 更多操作").click();
  await expect(page.getByRole("menuitem", { name: "检查并预览", exact: true })).toHaveCount(1);
  await page.locator(".desktop-content-scroll").evaluate((el) => {
    el.scrollTop = 120;
    el.dispatchEvent(new Event("scroll"));
  });
  await expect(page.getByRole("menuitem", { name: "检查并预览", exact: true })).toHaveCount(0);
});

test("scrolls newly added source into view above mobile nav and avoids duplicate type badge", async ({
  page,
}) => {
  await page.setViewportSize({ width: 390, height: 664 });
  await sourceBackend(page, [
    normalizeSourceConfig({ id: "x1", name: "现有源一", kind: "url", url: "https://a.example/1.txt" }, 0),
    normalizeSourceConfig({ id: "x2", name: "现有源二", kind: "url", url: "https://b.example/2.txt" }, 1),
    normalizeSourceConfig({ id: "x3", name: "现有源三", kind: "url", url: "https://c.example/3.txt" }, 2),
    normalizeSourceConfig({ id: "x4", name: "现有源四", kind: "url", url: "https://d.example/4.txt" }, 3),
  ]);
  await page.goto("/");
  await page.getByRole("button", { name: "来源", exact: true }).click();

  // P2-6: 展开编辑态时类型标签在卡片内仅出现一次
  await page.locator("article[data-source-id='x1']").getByRole("button", { name: "展开", exact: true }).click();
  await expect(page.locator("article[data-source-id='x1'] .ui-pill").filter({ hasText: "URL 列表" })).toHaveCount(1);
  await expect(page.locator("article[data-source-id='x1']").locator("p, span").filter({ hasText: /^URL 列表$/ })).toHaveCount(1);
  await expect(page.locator("article[data-source-id='x1']").getByText("任务启动时参与读取", { exact: true })).toBeVisible();
  await page.locator("article[data-source-id='x1']").getByRole("button", { name: "收起", exact: true }).click();

  // P1-5: 移动端新增输入源后自动滚动，标题与输入框完整位于底部导航栏上方
  await page.getByRole("button", { name: "添加输入源" }).first().click();
  await page.getByRole("menuitem", { name: /手动输入/ }).click();
  const textarea = page.locator("textarea");
  await expect(textarea).toBeVisible();
  await expect
    .poll(async () => {
      return await page.evaluate(() => {
        const nav = document.querySelector("nav.theme-nav")?.getBoundingClientRect();
        const ta = document.querySelector("textarea")?.getBoundingClientRect();
        if (!nav || !ta) return false;
        return ta.top >= 0 && ta.bottom <= nav.top;
      });
    })
    .toBe(true);
});

test("shows immediate pending feedback and fast save status transitions on source edits", async ({
  page,
}) => {
  await sourceBackend(page, [
    normalizeSourceConfig({ id: "s-save", name: "保存测试源", kind: "inline", content: "1.1.1.1" }, 0),
  ]);
  let releaseSave: () => void = () => {};
  let holdNextSave = false;
  let saveReached = false;
  await page.route("**/api/command/config.save", async (route) => {
    if (holdNextSave) {
      holdNextSave = false;
      saveReached = true;
      await new Promise<void>((resolve) => {
        releaseSave = resolve;
      });
    }
    const body = route.request().postDataJSON();
    await route.fulfill({
      json: { ok: true, code: "TEST_OK", data: { config_snapshot: body.config_snapshot } },
    });
  });

  await page.goto("/");
  await page.getByRole("button", { name: "输入源", exact: true }).click();
  await page.locator("article[data-source-id='s-save']").getByRole("button", { name: "展开", exact: true }).click();

  holdNextSave = true;
  saveReached = false;
  const textarea = page.locator("textarea");
  await textarea.fill("1.0.0.1");
  // 防抖等待期内立即显示「待保存…」
  await expect(page.getByText("待保存…", { exact: true })).toBeVisible();
  // <1s 后进入「保存中…」，等待 config.save 请求到达后放行
  await expect(page.getByText("保存中…", { exact: true })).toBeVisible({ timeout: 2000 });
  await expect.poll(() => saveReached).toBe(true);
  releaseSave();
  await expect(page.getByText("已保存", { exact: true })).toBeVisible();

  // 开关切换合并防抖触发保存
  await page.getByRole("switch", { name: "停用输入源" }).click();
  await expect(page.getByText("已保存", { exact: true })).toBeVisible({ timeout: 2000 });
});

test("uses custom dialogs, toast undo, upward menu flip, and custom select popover", async ({
  page,
}) => {
  let nativeDialogTriggered = false;
  page.on("dialog", () => {
    nativeDialogTriggered = true;
  });

  await sourceBackend(page, [
    normalizeSourceConfig({ id: "u1", name: "源一", kind: "url", url: "https://a.example/1.txt" }, 0),
    normalizeSourceConfig({ id: "u2", name: "源二", kind: "url", url: "https://b.example/2.txt" }, 1),
    normalizeSourceConfig({ id: "u3", name: "源三", kind: "url", url: "https://c.example/3.txt" }, 2),
    normalizeSourceConfig({ id: "u4", name: "源四", kind: "url", url: "https://d.example/4.txt" }, 3),
    normalizeSourceConfig({ id: "u5", name: "源五", kind: "url", url: "https://e.example/5.txt" }, 4),
    normalizeSourceConfig({ id: "u6", name: "末位源", kind: "inline", content: "" }, 5),
  ]);
  await page.setViewportSize({ width: 1280, height: 520 });
  await page.goto("/");
  await page.getByRole("button", { name: "输入源", exact: true }).click();

  // 1. 桌面端点击原生 <select> 打开自定义浮层而非系统下拉
  await page.getByRole("button", { name: "展开输入组设置" }).click();
  const modeSelect = page.getByRole("combobox", { name: "输入组 IP 模式" });
  await modeSelect.click();
  const listbox = page.getByRole("listbox", { name: "输入组 IP 模式" });
  await expect(listbox).toBeVisible();
  await listbox.getByRole("option", { name: "MICS 抽样" }).click();
  await expect(modeSelect).toHaveValue("mcis");

  // 2. 重命名输入组走异步 PromptDialog，不触发 window.prompt
  await page.getByRole("button", { name: "展开输入组管理" }).click();
  await page.getByRole("button", { name: "重命名" }).first().click();
  const renameDialog = page.getByRole("dialog", { name: "重命名输入组" });
  await expect(renameDialog).toBeVisible();
  await renameDialog.getByPlaceholder("输入组名称").fill("主力分组");
  await renameDialog.getByRole("button", { name: "保存名称" }).click();
  await expect(renameDialog).toHaveCount(0);

  // 3. 末位卡片 ⋮ 菜单靠近视口底部时自动向上翻转，空源禁用预览且展开态不重复显示「编辑/删除」
  await expect(page.locator(".ui-reveal-enter-active")).toHaveCount(0);
  const lastMenuBtn = page.getByLabel("末位源 更多操作");
  await lastMenuBtn.evaluate((el) => {
    const scroller = el.closest(".desktop-content-scroll");
    if (scroller) {
      const rect = el.getBoundingClientRect();
      scroller.scrollTop += rect.bottom - (window.innerHeight - 16);
    }
  });
  await lastMenuBtn.click();
  const menu = page.getByRole("menu", { name: "末位源 更多操作" });
  await expect(menu).toBeVisible();
  await expect(menu.getByRole("menuitem", { name: "检查并预览" })).toBeDisabled();
  await expect(menu.getByRole("menuitem", { name: "编辑" })).toHaveCount(0);
  const flipped = await page.evaluate(() => {
    const btnRect = document.querySelector("[aria-label='末位源 更多操作']")?.getBoundingClientRect();
    const menuRect = document.querySelector("[role='menu'][aria-label='末位源 更多操作']")?.getBoundingClientRect();
    if (!btnRect || !menuRect) return false;
    return menuRect.bottom <= btnRect.top && menuRect.bottom <= window.innerHeight;
  });
  expect(flipped).toBe(true);

  // 4. 删除输入源不阻塞原生 confirm，且支持 Toast 撤销恢复
  await menu.getByRole("menuitem", { name: "删除" }).click();
  await expect(page.locator("article[data-source-id='u6']")).toHaveCount(0);
  await page.getByRole("button", { name: "撤销", exact: true }).click();
  await expect(page.locator("article[data-source-id='u6']")).toHaveCount(1);
  expect(nativeDialogTriggered).toBe(false);
});
