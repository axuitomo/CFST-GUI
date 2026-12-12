import { expect, test } from "@playwright/test";
import { normalizeSourceConfig } from "../packages/frontend/src/lib/bridge/config";
import { sourceBackend } from "./helpers/source-backend";

// DNS 读取作用域卡片：整张卡都要可点，只有右侧的读取来源切换器例外。
test("applies the DNS scope card from any blank area click", async ({ page }) => {
  await sourceBackend(page, [
    normalizeSourceConfig({ id: "url-1", name: "回归测试远程源", kind: "url", url: "https://example.com/regression-ips.txt", enabled: true }, 0),
  ]);
  await page.goto("/");
  await page.getByRole("navigation").getByRole("button", { name: "DNS 读取", exact: true }).click();

  const cards = page.locator("div.flex.flex-col.rounded-xl.border");
  await expect(cards).toHaveCount(3);
  const [zoneCard, configuredCard, customCard] = [cards.nth(0), cards.nth(1), cards.nth(2)];

  // 标题文字下方的空白区域（切换器左侧）也要能选中卡片。
  await zoneCard.click({ position: { x: 10, y: 100 } });
  await expect(zoneCard).toHaveClass(/border-primary/);

  await configuredCard.click({ position: { x: 10, y: 100 } });
  await expect(configuredCard).toHaveClass(/border-primary/);

  // 切换读取来源不应该丢掉卡片选中态，也不能反过来把卡片切回另一个作用域。
  await configuredCard.getByRole("button", { name: "分流记录名" }).click();
  await expect(configuredCard).toHaveClass(/border-primary/);
  await expect(configuredCard.getByRole("button", { name: "分流记录名" })).toHaveAttribute("aria-pressed", "true");

  await customCard.click({ position: { x: 10, y: 20 } });
  await expect(customCard).toHaveClass(/border-primary/);
  await expect(configuredCard).not.toHaveClass(/border-primary/);

  // 键盘仍然走卡片里的按钮：Enter 冒泡到卡片容器完成选中。
  await page.getByRole("button", { name: /当前配置记录/ }).focus();
  await page.keyboard.press("Enter");
  await expect(configuredCard).toHaveClass(/border-primary/);
});

test("uses updated DNS settings labels, ALL routing default, capsule filter mode, and dynamic summaries", async ({
  page,
}) => {
  await sourceBackend(page);
  await page.goto("/");
  await page.getByRole("navigation").getByRole("button", { name: "系统配置", exact: true }).click();

  const providersSection = page.locator("details").filter({
    has: page.getByRole("heading", { name: "域名解析平台配置", exact: true }),
  });
  const postPushSection = page.locator("details").filter({
    has: page.getByRole("heading", { name: "DNS自动推送", exact: true }),
  });
  const githubSection = page.locator("details").filter({
    has: page.getByRole("heading", { name: "GitHub 配置", exact: true }),
  });

  await expect(providersSection).toBeVisible();
  await expect(postPushSection.locator("summary")).toContainText("已启用 DNS");
  await expect(page.getByRole("heading", { name: "DNS推送策略", exact: true })).toHaveCount(0);
  await expect(githubSection.locator("summary")).toContainText("配置未完整");

  // 展开「DNS自动推送」并切换勾选，检查右侧概述实时变化。
  await postPushSection.locator("summary").click();
  const pushGithubCheckbox = postPushSection.getByLabel("测速完成后推送 GitHub");
  const pushDnsCheckbox = postPushSection.getByLabel("测速完成后推送 DNS 记录");
  await pushGithubCheckbox.check();
  await expect(postPushSection.locator("summary")).toContainText("DNS + GitHub");
  await pushDnsCheckbox.uncheck();
  await expect(postPushSection.locator("summary")).toContainText("已启用 GitHub");
  await pushGithubCheckbox.uncheck();
  await expect(postPushSection.locator("summary")).toContainText("未启用");

  // 展开「域名解析平台配置」并新增分流规则，校验默认记录类型为 ALL 及白名单/黑名单胶囊切换。
  await providersSection.locator("summary").click();
  await providersSection.getByRole("button", { name: /展开 Cloudflare/ }).click();
  await providersSection.getByRole("button", { name: "新增规则", exact: true }).click();

  const ruleCard = providersSection
    .locator("div.rounded-xl.border div.rounded-xl.border")
    .filter({ has: page.getByLabel("规则名称") })
    .first();
  await expect(ruleCard.getByRole("combobox", { name: "记录类型" })).toHaveValue("ALL");

  const allowBtn = ruleCard.getByRole("button", { name: "白名单", exact: true });
  const denyBtn = ruleCard.getByRole("button", { name: "黑名单", exact: true });
  await expect(allowBtn).toHaveAttribute("aria-pressed", "true");
  await expect(denyBtn).toHaveAttribute("aria-pressed", "false");
  await expect(ruleCard).toContainText("白名单：只上传匹配项");

  await denyBtn.click();
  await expect(denyBtn).toHaveAttribute("aria-pressed", "true");
  await expect(denyBtn).toHaveClass(/bg-white/);
  await expect(allowBtn).toHaveAttribute("aria-pressed", "false");
  await expect(ruleCard).toContainText("黑名单：排除匹配项");
});

test("renders Canary Ops panel on supported runtime and persists 3-tier settings", async ({ page }) => {
  await sourceBackend(page);
  await page.route("**/api/platform/GetAppInfo", async (route) => {
    await route.fulfill({
      json: {
        ok: true,
        code: "OK",
        message: "",
        warnings: [],
        data: { current_version: "test", platform: "linux/amd64", install_mode: "docker_compose", release_url: "" },
      },
    });
  });
  await page.route("**/api/command/scheduler.status", async (route) => {
    await route.fulfill({
      json: {
        ok: true,
        code: "SCHEDULER_STATUS_READY",
        message: "",
        warnings: [],
        data: {
          enabled: false,
          last_task_id: "scheduled-20261119-033910",
          last_run_at: "",
          last_run_level: "level3",
          last_probe_status: "completed",
          last_dns_status: "skipped",
          last_github_status: "skipped",
          last_message: "定时任务未启用。",
          next_run_at: "",
          workflow_stage: "probe",
        },
      },
    });
  });

  await page.goto("/");
  await page.getByRole("navigation").getByRole("button", { name: "系统配置", exact: true }).click();

  const canarySection = page.locator("details").filter({
    has: page.getByRole("heading", { name: "金丝雀运维", exact: true }),
  });
  await expect(canarySection).toBeVisible();
  await expect(canarySection.locator("summary")).toContainText("未启用");

  await canarySection.locator("summary").click();
  await expect(canarySection.getByText("1 级：轻量边缘巡检（仅第二阶段探测）")).toBeVisible();
  await expect(canarySection.getByText("2 级：线上 IP 完整测速（含 1 级能力）")).toBeVisible();
  await expect(canarySection.getByText("3 级：全量补货与定时任务")).toBeVisible();
  await expect(canarySection.getByText("闭环保护与全局控制")).toBeVisible();
  await expect(canarySection.getByText("运行状态")).toBeVisible();

  // 状态枚举与旧文案映射：不暴露原始英文 probe 或「定时任务未启用。」
  await expect(canarySection.getByText("3 级全量测速", { exact: true })).toBeVisible();
  await expect(canarySection.getByText("金丝雀运维未启用。")).toBeVisible();

  // 关闭态条件显隐：1 级和 2 级默认关闭时不展示子参数；开启 1 级后自动填充正整数间隔
  await expect(canarySection.getByLabel("1 级巡检间隔（分钟）")).toHaveCount(0);
  await expect(canarySection.getByLabel("2 级最低下载速度（MB/s）")).toHaveCount(0);
  await canarySection.getByLabel("1 级触发方式").selectOption("interval");
  await expect(canarySection.getByLabel("1 级巡检间隔（分钟）")).toHaveValue("5");
  await expect(canarySection.getByLabel("连续失败防抖次数")).toBeVisible();

  await canarySection.getByLabel("2 级触发方式").selectOption("interval");
  await expect(canarySection.getByLabel("2 级执行间隔（分钟）")).toHaveValue("60");
  await expect(canarySection.getByLabel("2 级最低下载速度（MB/s）")).toBeVisible();
  await expect(canarySection.getByText("0 表示不限制最低速度。")).toBeVisible();

  await canarySection.getByLabel("3 级触发方式").selectOption("interval");
  await expect(canarySection.getByLabel("3 级执行间隔（分钟）")).toHaveValue("60");
  await canarySection.getByLabel("3 级触发方式").selectOption("disabled");
  await expect(canarySection.getByLabel("3 级执行间隔（分钟）")).toHaveCount(0);
  await expect(canarySection.getByLabel("3 级每日固定时间")).toHaveCount(0);
  await expect(canarySection.getByText("测速成功后自动推送 DNS 记录")).toBeVisible();
  await expect(canarySection.getByText("DNS 推送后自动导出 GitHub")).toBeVisible();
  const peakCheckbox = canarySection.getByRole("checkbox", { name: /高峰期关闭 3 级补货及 3 级模式/ });
  await expect(peakCheckbox).toBeVisible();
  await expect(peakCheckbox).not.toBeChecked();
  await expect(canarySection.getByText(/当天 19:30 至次日 01:00/)).toBeVisible();

  // 总开关开启且未勾选平台时展示内联提示
  await canarySection.getByRole("button", { name: /启用金丝雀运维/ }).click();
  await expect(canarySection.locator("summary")).toContainText("已启用");
  await expect(canarySection.getByText("未勾选任何维护平台，1·2 级巡检不会对线上记录生效。")).toBeVisible();

  // 在「域名解析平台配置」启用 Cloudflare 并开启允许修改 CNAME，验证维护范围卡片副标题
  const providersSection = page.locator("details").filter({
    has: page.getByRole("heading", { name: "域名解析平台配置", exact: true }),
  });
  await providersSection.locator("summary").click();
  await providersSection.getByRole("button", { name: /展开 Cloudflare/ }).click();
  await providersSection.getByLabel("启用", { exact: true }).first().check();
  await providersSection.getByLabel("记录名称").first().fill("emby.example.com");
  await providersSection.getByLabel("允许修改 CNAME").first().check();

  await expect(canarySection.getByText("Cloudflare（emby.example.com）")).toBeVisible();
  await expect(canarySection.getByText("仅主域名 · 已开启允许修改 CNAME，遇 CNAME 触发 3 级替换")).toBeVisible();

  // 窄屏与宽屏下金丝雀运维面板无横向溢出
  await page.setViewportSize({ width: 390, height: 844 });
  await expect
    .poll(() => page.evaluate(() => document.documentElement.scrollWidth <= window.innerWidth))
    .toBe(true);
  await page.setViewportSize({ width: 1280, height: 800 });
  await expect
    .poll(() => page.evaluate(() => document.documentElement.scrollWidth <= window.innerWidth))
    .toBe(true);
});
