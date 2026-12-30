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

  const cards = page.locator("div.flex.flex-col.rounded-card.border.text-left");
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
    has: page.getByRole("heading", { name: "手动测速后推送", exact: true }),
  });
  const githubSection = page.locator("details").filter({
    has: page.getByRole("heading", { name: "GitHub 配置", exact: true }),
  });

  await expect(providersSection).toBeVisible();
  await expect(postPushSection.locator("summary")).toContainText("已启用 DNS");
  await expect(page.getByRole("heading", { name: "DNS推送策略", exact: true })).toHaveCount(0);
  await expect(githubSection.locator("summary")).toContainText("配置未完整");

  // 展开「手动测速后推送」并切换勾选，检查右侧概述实时变化。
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
    .locator("div.rounded-card.border div.rounded-card.border")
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
  await expect(denyBtn).toHaveClass(/is-active/);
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
    has: page.getByRole("heading", { name: "自动运维", exact: true }),
  });
  const canarySummary = canarySection.locator("> summary");
  await expect(canarySection).toBeVisible();
  await expect(canarySummary).toContainText("未开启");

  await canarySummary.click();
  const enableSwitch = canarySection.getByRole("switch", { name: /开启自动运维/ });
  await expect(enableSwitch).toHaveAttribute("aria-checked", "false");
  await enableSwitch.click();
  await expect(enableSwitch).toHaveAttribute("aria-checked", "true");
  await expect(canarySummary).toContainText("均衡推荐");

  await expect(canarySection.getByRole("group", { name: "策略预设" })).toBeVisible();
  await expect(canarySection.getByText("触发规则")).toBeVisible();
  await expect(canarySection.getByText("运行状态")).toBeVisible();
  await expect(canarySection.getByRole("button", { name: "手动试跑" })).toBeVisible();

  // 状态枚举与旧文案映射：不暴露原始英文 probe 或「定时任务未启用。」
  await expect(canarySection.getByText("自动运维未启用。")).toBeVisible();
  await canarySection.getByText("排障详情", { exact: true }).click();
  await expect(canarySection.getByText("运行阶段：全量补货测速")).toBeVisible();

  // 均衡推荐预设默认开启快速巡检（10 分钟）、线上测速（每日）与晚高峰暂停全量补货，全量补货默认关闭
  await expect(canarySection.getByLabel("快速巡检间隔（分钟）")).toHaveValue("10");
  await expect(canarySection.getByLabel("线上测速触发方式")).toHaveValue("daily");
  await expect(canarySection.getByLabel("全量补货间隔（分钟）")).toHaveCount(0);

  // 切到「轻量防掉线」预设后线上测速与全量补货关闭；验证联动禁用态
  await canarySection.getByRole("button", { name: "轻量防掉线", exact: true }).click();
  await expect(canarySection.getByLabel("快速巡检间隔（分钟）")).toHaveValue("5");
  await expect(canarySection.getByLabel("线上测速触发方式")).toHaveCount(0);

  const advancedSection = canarySection.locator("details").filter({ hasText: "高级保护与输出设置" });
  await expect(advancedSection.locator("summary")).toContainText("3次剔除 · 保留1个 · 冷却30m");
  await advancedSection.locator("summary").click();
  await expect(advancedSection.getByLabel("线上测速淘汰阈值（MB/s）")).toBeDisabled();

  await canarySection.getByLabel("线上测速", { exact: true }).check();
  await expect(canarySection.getByLabel("线上测速触发方式")).toHaveValue("interval");
  await expect(canarySection.getByLabel("线上测速间隔（分钟）")).toHaveValue("60");
  await expect(advancedSection.getByLabel("线上测速淘汰阈值（MB/s）")).toBeEnabled();

  await canarySection.getByLabel("全量补货", { exact: true }).check();
  await expect(canarySection.getByLabel("全量补货间隔（分钟）")).toHaveValue("60");
  await canarySection.getByLabel("全量补货", { exact: true }).uncheck();
  await expect(canarySection.getByLabel("全量补货间隔（分钟）")).toHaveCount(0);

  await expect(advancedSection.getByText("连续异常几次后剔除")).toBeVisible();
  await expect(advancedSection.getByText("测速成功后自动推送 DNS 记录")).toBeVisible();
  await expect(advancedSection.getByText("DNS 推送后自动导出 GitHub")).toBeVisible();
  const peakCheckbox = advancedSection.getByRole("checkbox", { name: /晚高峰暂停全量补货/ });
  await expect(peakCheckbox).toBeVisible();
  await expect(peakCheckbox).not.toBeChecked();
  await expect(advancedSection.getByText("19:30–01:00", { exact: true })).toBeVisible();

  // 在「域名解析平台配置」启用 Cloudflare 并开启允许修改 CNAME，验证托管平台卡片与未勾选提示
  const providersSection = page.locator("details").filter({
    has: page.getByRole("heading", { name: "域名解析平台配置", exact: true }),
  });
  await providersSection.locator("summary").click();
  await providersSection.getByRole("button", { name: /展开 Cloudflare/ }).click();
  await providersSection.getByLabel("启用", { exact: true }).first().check();
  await providersSection.getByLabel("记录名称").first().fill("emby.example.com");
  await providersSection.getByLabel("允许修改 CNAME").first().check();

  await expect(canarySection.getByText("未勾选任何维护平台，快速巡检、线上测速与 DNS 回写都不会生效。")).toBeVisible();
  await expect(canarySection.getByText("Cloudflare（emby.example.com）")).toBeVisible();
  await expect(canarySection.getByText("仅主域名", { exact: true })).toBeVisible();
  await expect(canarySection.getByText("替换 CNAME", { exact: true })).toBeVisible();

  // 窄屏与宽屏下自动运维面板无横向溢出
  await page.setViewportSize({ width: 390, height: 844 });
  await expect
    .poll(() => page.evaluate(() => document.documentElement.scrollWidth <= window.innerWidth))
    .toBe(true);
  await page.setViewportSize({ width: 1280, height: 800 });
  await expect
    .poll(() => page.evaluate(() => document.documentElement.scrollWidth <= window.innerWidth))
    .toBe(true);
});
