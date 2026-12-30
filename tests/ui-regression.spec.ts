import { expect, test, type Page } from "@playwright/test";
import { normalizeSourceConfig } from "../packages/frontend/src/lib/bridge/config";
import { taskActionLabels } from "../packages/frontend/src/lib/app/labels";
import { sourceBackend } from "./helpers/source-backend";

const sourceURL = "https://example.com/regression-ips.txt";
const sections = [
  { id: "dashboard", desktop: "任务看板", mobile: "看板", title: "任务看板" },
  { id: "results", desktop: "当前结果", mobile: "结果", title: "当前测速结果" },
  { id: "sources", desktop: "输入源", mobile: "来源", title: "输入源" },
  { id: "settings", desktop: "系统配置", mobile: "配置", title: "系统配置" },
  { id: "dns", desktop: "DNS 读取", mobile: "DNS", title: "DNS 记录读取" },
] as const;

test.afterEach(async ({ page }) => {
  expect(await page.pageErrors(), "The page must not report uncaught runtime errors").toEqual([]);
});

async function navigate(page: Page, id: (typeof sections)[number]["id"], mobile: boolean) {
  const section = sections.find((item) => item.id === id)!;
  await page
    .getByRole("navigation")
    .getByRole("button", { name: mobile ? section.mobile : section.desktop, exact: true })
    .click();
  await expect(page.locator("header")).toContainText(section.title);
  await expect(page.locator(".theme-shell")).toHaveCount(1);
}

/**
 * 与字体无关的布局断言。之前这里用整页像素比对,但两端 Segoe UI 版本不同、字形本身就有差异
 * (手机设置页实测 2.3%,与真实界面改动的 2.5% 量级重合),所以改成断言几何关系:
 * 不出现横向溢出、可见控件不被压成 0 尺寸、内容区有高度、主题底色方向正确。
 * 元素是否还在、文案与语义结构由同文件的 Aria 快照和下面的角色断言锁定。
 */
async function expectSectionLayout(page: Page, theme: "light" | "dark") {
  const viewport = page.viewportSize();
  const probe = await page.evaluate(() => {
    const canvas = document.createElement("canvas");
    canvas.width = 1;
    canvas.height = 1;
    const context = canvas.getContext("2d")!;
    // 底色可能是 oklab / color-mix 这类现代颜色(Tailwind v4 输出 oklab),交给画布归一成
    // sRGB 再算亮度,避免自己实现颜色解析。alpha 用来跳过透明祖先。
    const sample = (color: string) => {
      context.fillStyle = "#000000";
      context.fillStyle = color;
      context.fillRect(0, 0, 1, 1);
      const [red, green, blue, alpha] = context.getImageData(0, 0, 1, 1).data;
      return { alpha, luminance: (0.2126 * red + 0.7152 * green + 0.0722 * blue) / 255 };
    };
    let backgroundLuminance = 1;
    for (let node: Element | null = document.querySelector("main"); node; node = node.parentElement) {
      const sampled = sample(getComputedStyle(node).backgroundColor);
      if (sampled.alpha > 127) {
        backgroundLuminance = sampled.luminance;
        break;
      }
    }
    const controls = [...document.querySelectorAll("button, select, input, textarea")].filter((element) => {
      const style = getComputedStyle(element);
      return style.visibility !== "hidden" && style.display !== "none";
    });
    return {
      backgroundLuminance,
      collapsedControls: controls.filter((element) => {
        const box = element.getBoundingClientRect();
        return box.width > 0 && (box.width < 8 || box.height < 8);
      }).length,
      contentHeight: document.querySelector("main")!.getBoundingClientRect().height,
      horizontalOverflow: document.documentElement.scrollWidth - window.innerWidth,
    };
  });
  expect(probe.horizontalOverflow, "页面不应出现横向溢出").toBeLessThanOrEqual(2);
  expect(probe.collapsedControls, "可见控件不应被压成 0 尺寸").toBe(0);
  expect(probe.contentHeight).toBeGreaterThan((viewport?.height ?? 600) * 0.2);
  if (theme === "dark") {
    expect(probe.backgroundLuminance, "深色主题底色应为暗色").toBeLessThan(0.4);
  } else {
    expect(probe.backgroundLuminance, "浅色主题底色应为亮色").toBeGreaterThan(0.6);
  }
}

async function enableSystemThemeMode(page: Page, mobile: boolean) {
  await navigate(page, "settings", mobile);
  const appearance = page
    .locator("details")
    .filter({ has: page.getByRole("heading", { name: "外观与自动主题", exact: true }) });
  if ((await appearance.getAttribute("open")) === null) {
    await appearance.locator("summary").click();
  }
  const mode = page.getByRole("combobox", { name: "主题模式" });
  const savedSystemTheme = page.waitForResponse(
    (response) =>
      response.url().endsWith("/config.save") &&
      response.request().postDataJSON()?.config_snapshot?.ui?.theme_mode === "auto_system_time",
  );
  await mode.selectOption("auto_system_time");
  await savedSystemTheme;
}

for (const mobile of [false, true]) {
  const layout = mobile ? "phone" : "desktop";
  test.describe(layout, () => {
    test.use({
      viewport: mobile ? { width: 390, height: 844 } : { width: 1280, height: 900 },
      colorScheme: "light",
      reducedMotion: "reduce",
      locale: "zh-CN",
    });
    test.beforeEach(async ({ page }) => {
      // useTheme 与 index.html 启动兜底均使用系统本地时钟，
      // 固定到系统本地正午以保持默认 auto_time 主题为浅色。
      await page.clock.setFixedTime(new Date(2026, 10, 13, 12, 0, 0));
      await sourceBackend(page, [
        normalizeSourceConfig(
          {
            id: "url-regression",
            name: "回归测试远程源",
            kind: "url",
            url: sourceURL,
            enabled: true,
          },
          0,
        ),
      ]);
      await page.goto("/");
      await expect(page.locator("#cfst-boot")).toHaveCount(0);
      await expect(page.locator("html")).toHaveAttribute("data-theme", "light");
      // 启动同步结束前任务动作是禁用的：先等它恢复，再等「配置已加载」这类瞬时 toast 消失。
      // 只等 toast 会漏掉「检查时还没出现、截图前才冒出来」的竞态，而本地与 CI 的启动耗时
      // 不同，这个竞态会直接变成基线抖动。
      await expect(
        page.getByRole("button", {
          name: mobile ? taskActionLabels.start.verb : taskActionLabels.start.button,
          exact: true,
        }),
      ).toBeEnabled();
      await expect(page.locator(".ui-toast")).toHaveCount(0);
    });

    for (const theme of ["light", "dark"] as const) {
      test(`@layout keeps every section laid out in ${theme}`, async ({ page }) => {
        if (theme === "dark") {
          await enableSystemThemeMode(page, mobile);
        }
        await page.emulateMedia({ colorScheme: theme });
        await expect(page.locator("html")).toHaveAttribute("data-theme", theme);
        for (const section of sections) {
          await test.step(section.id, async () => {
            await navigate(page, section.id, mobile);
            // 每个页面挑一个只在它上面出现的控件:元素缺失、布局塌陷、控件被挤没都会在这里失败。
            // 文案来自 DOM,与字体无关;具体的语义结构由同文件的 Aria 快照锁定。
            if (section.id === "dashboard") {
              await expect(
                page.getByRole("button", {
                  name: mobile ? taskActionLabels.start.verb : taskActionLabels.start.button,
                  exact: true,
                }),
              ).toBeVisible();
            }
            if (section.id === "results") {
              await expect(page.getByRole("combobox", { name: "时间范围" })).toBeVisible();
            }
            if (section.id === "sources") {
              await expect(page.getByRole("button", { name: "添加输入源" }).first()).toBeVisible();
            }
            if (section.id === "settings") {
              await expect(page.getByRole("heading", { name: /数据与存储/ })).toBeVisible();
            }
            if (section.id === "dns") {
              await expect(
                page.getByRole("button", { name: mobile ? "读取" : "读取记录", exact: true }),
              ).toBeVisible();
            }
            await expectSectionLayout(page, theme);
          });
        }
      });
    }

    test("preserves page semantics across navigation and live theme changes", async ({ page }) => {
      for (const section of sections) {
        await navigate(page, section.id, mobile);
        await expect(page.locator("#app")).toMatchAriaSnapshot({
          name: `${layout}-${section.id}.aria.yml`,
        });
      }
      await enableSystemThemeMode(page, mobile);
      for (const section of sections) {
        await navigate(page, section.id, mobile);
        const panel = page
          .locator(
            section.id === "settings" ? ".settings-domain .bg-surface" : ".ui-card, .ui-card-subtle",
          )
          .first();
        await expect(panel).toBeVisible();
        const light = await panel.evaluate((element) => getComputedStyle(element).backgroundColor);
        await page.emulateMedia({ colorScheme: "dark" });
        await expect(page.locator("html")).toHaveClass(/dark/);
        await expect
          .poll(() => panel.evaluate((element) => getComputedStyle(element).backgroundColor))
          .not.toBe(light);
        await expect
          .poll(() => page.evaluate(() => localStorage.getItem("cfst.surface-theme")))
          .toBe("dark");
        await page.emulateMedia({ colorScheme: "light" });
        await expect(page.locator("html")).not.toHaveClass(/dark/);
        await expect
          .poll(() => panel.evaluate((element) => getComputedStyle(element).backgroundColor))
          .toBe(light);
        await expect(page.locator(".theme-shell")).toHaveCount(1);
        if (mobile) await expect(page.locator("html")).toHaveJSProperty("scrollWidth", 390);
      }
    });

    test("keeps diagnostics drawer collapsed by default and clears stage selection when collapsed", async ({
      page,
    }) => {
      const funnel = page.getByRole("list", { name: "测速阶段漏斗" });
      const drawer = page.getByRole("region", { name: "诊断与参数" });
      const expandBtn = drawer.getByRole("button", { name: "展开诊断与参数" });
      const collapseBtn = drawer.getByRole("button", { name: "收起诊断与参数" });

      await expect(expandBtn).toHaveAttribute("aria-expanded", "false");
      await expect(drawer.getByRole("tab", { selected: true })).toHaveCount(0);
      await expect(funnel.locator("[aria-pressed='true']")).toHaveCount(0);

      await funnel.getByRole("listitem").nth(1).click();
      await expect(collapseBtn).toHaveAttribute("aria-expanded", "true");
      await expect(funnel.getByRole("listitem").nth(1)).toHaveAttribute("aria-pressed", "true");
      await expect(drawer.getByRole("tab", { name: "1 TCP 筛选" })).toHaveAttribute(
        "aria-selected",
        "true",
      );

      await collapseBtn.click();
      await expect(expandBtn).toHaveAttribute("aria-expanded", "false");
      await expect(drawer.getByRole("tab", { selected: true })).toHaveCount(0);
      await expect(funnel.locator("[aria-pressed='true']")).toHaveCount(0);

      await drawer.getByRole("tab", { name: "2 追踪探测" }).click();
      await expect(collapseBtn).toHaveAttribute("aria-expanded", "true");
      await expect(funnel.getByRole("listitem").nth(2)).toHaveAttribute("aria-pressed", "true");
      await expect(drawer.getByRole("tab", { name: "2 追踪探测" })).toHaveAttribute(
        "aria-selected",
        "true",
      );

      await funnel.getByRole("listitem").nth(2).click();
      await expect(expandBtn).toHaveAttribute("aria-expanded", "false");
      await expect(drawer.getByRole("tab", { selected: true })).toHaveCount(0);
      await expect(funnel.locator("[aria-pressed='true']")).toHaveCount(0);

      await expandBtn.click();
      await expect(collapseBtn).toHaveAttribute("aria-expanded", "true");
      await expect(funnel.getByRole("listitem").nth(0)).toHaveAttribute("aria-pressed", "true");
      await expect(drawer.getByRole("tab", { name: "0 IP 池" })).toHaveAttribute(
        "aria-selected",
        "true",
      );

      const panel = drawer.locator(".ui-collapse-panel");
      await expect(panel).toHaveClass(/is-open/);
      await expect(panel).toHaveAttribute("aria-hidden", "false");
      await collapseBtn.click();
      await expect(panel).not.toHaveClass(/is-open/);
      await expect(panel).toHaveAttribute("aria-hidden", "true");

      const portCard = page.locator("details.dashboard-port-card");
      await portCard.locator("summary").click();
      await expect(portCard).toHaveAttribute("open", "");
      await expect(portCard).not.toContainText("当前测速地址");

      const speedCard = page.locator("details.dashboard-speed-card");
      await expect(speedCard).toContainText("当前测速地址：");
    });

    test("hides collapsed URLs and updates the existing editor without losing its draft", async ({
      page,
    }) => {
      await enableSystemThemeMode(page, mobile);
      await navigate(page, "sources", mobile);
      const card = page
        .locator("article")
        .filter({ has: page.getByRole("heading", { name: "回归测试远程源" }) });
      await expect(card).not.toContainText(sourceURL);
      await expect(page.locator(`input[value="${sourceURL}"]`)).toHaveCount(0);
      await card.getByRole("button", { name: "展开", exact: true }).click();
      const field = page.getByPlaceholder("https://example.com/ips.txt 或 example.com/ips.txt");
      await expect(field).toHaveValue(sourceURL);
      await expect(page.getByRole("heading", { name: "回归测试远程源" })).toHaveCount(1);
      await expect(page.getByRole("button", { name: "删除输入源" })).toBeVisible();
      const enabled = page.getByRole("switch", { name: "停用输入源" });
      await expect(enabled).toBeChecked();
      await enabled.uncheck();
      await expect(page.getByRole("switch", { name: "启用输入源" })).not.toBeChecked();
      await page.getByRole("switch", { name: "启用输入源" }).check();
      await expect(field.locator("xpath=ancestor::article")).toMatchAriaSnapshot({
        name: `${layout}-source-editor.aria.yml`,
      });
      await field.fill(`${sourceURL}?draft=1`);
      await field.evaluate((element) => {
        element.dataset.regressionDraft = "kept";
      });
      await page.emulateMedia({ colorScheme: "dark" });
      await expect(page.locator("html")).toHaveAttribute("data-theme", "dark");
      await expect(field).toHaveValue(`${sourceURL}?draft=1`);
      await expect(field).toHaveAttribute("data-regression-draft", "kept");
      await page.getByRole("button", { name: "收起", exact: true }).click();
      await expect(field).toHaveCount(0);
      await expect(page.getByRole("heading", { name: "回归测试远程源" })).toHaveCount(1);
      await expect(page.locator("article").filter({ hasText: "回归测试远程源" })).not.toContainText(
        sourceURL,
      );
    });

    test("keeps an explicit theme when the system changes and restores it after reload", async ({
      page,
    }) => {
      await navigate(page, "settings", mobile);
      const appearance = page
        .locator("details")
        .filter({ has: page.getByRole("heading", { name: "外观与自动主题", exact: true }) });
      // 设置页每次进入都会收起上次的分区，折叠的分区不挂载表单内容，所以进页后要先展开再取控件。
      const openAppearance = async () => {
        if ((await appearance.getAttribute("open")) === null) {
          await appearance.locator("summary").click();
        }
      };
      await openAppearance();
      const mode = page.getByRole("combobox", { name: "主题模式" });
      const savedTheme = page.waitForResponse(
        (response) =>
          response.url().endsWith("/config.save") &&
          response.request().postDataJSON()?.config_snapshot?.ui?.theme_mode === "dark",
      );
      await mode.focus();
      await mode.selectOption("dark");
      await mode.blur();
      await expect(page.locator("html")).toHaveAttribute("data-theme", "dark");
      await page.emulateMedia({ colorScheme: "light" });
      await expect(page.locator("html")).toHaveAttribute("data-theme", "dark");
      await savedTheme;
      await page.reload();
      await expect(page.locator("html")).toHaveAttribute("data-theme", "dark");
      await navigate(page, "settings", mobile);
      await openAppearance();
      await expect(mode).toHaveValue("dark");
      const savedAuto = page.waitForResponse(
        (response) =>
          response.url().endsWith("/config.save") &&
          response.request().postDataJSON()?.config_snapshot?.ui?.theme_mode === "auto_system_time",
      );
      if (!mobile) {
        await mode.click();
        const listbox = page.getByRole("listbox", { name: "主题模式" });
        await expect(listbox).toBeVisible();
        await listbox.getByRole("option", { name: "跟随系统，失败时按时间" }).click();
      } else {
        await mode.selectOption("auto_system_time");
      }
      await savedAuto;
      await expect(page.locator("html")).toHaveAttribute("data-theme", "light");
    });
  });
}

test("mounts only one shell while resizing across the desktop breakpoint", async ({ page }) => {
  await sourceBackend(page);
  await page.goto("/");
  for (const width of [1023, 1024, 390, 1280]) {
    await page.setViewportSize({ width, height: 844 });
    await expect(page.locator(".theme-shell")).toHaveCount(1);
    await expect(
      page.locator(width >= 1024 ? "nav[aria-label='桌面导航']" : "nav.theme-nav"),
    ).toBeVisible();
    await expect(page.locator(".dashboard-workbench")).toHaveCount(1);
    await expect(page.getByRole("navigation").getByRole("button")).toHaveCount(5);
  }
});

test("uses the same collapse transition on diagnostics drawer as port policy card", async ({
  page,
}) => {
  await page.setViewportSize({ width: 1280, height: 900 });
  await page.emulateMedia({ reducedMotion: "no-preference" });
  await sourceBackend(page);
  await page.goto("/");
  await expect(page.locator("#cfst-boot")).toHaveCount(0);

  const timings = await page.evaluate(() => {
    const portCard = document.querySelector("details.dashboard-port-card");
    const drawerPanel = document.querySelector(".ui-collapse-panel");
    if (!portCard || !drawerPanel) return null;
    const portStyle = getComputedStyle(portCard, "::details-content");
    const drawerStyle = getComputedStyle(drawerPanel);
    return {
      portDuration: portStyle.transitionDuration,
      portTiming: portStyle.transitionTimingFunction,
      portProperty: portStyle.transitionProperty,
      drawerDuration: drawerStyle.transitionDuration,
      drawerTiming: drawerStyle.transitionTimingFunction,
      drawerProperty: drawerStyle.transitionProperty,
    };
  });
  expect(timings).not.toBeNull();
  expect(timings!.drawerDuration).toBe(timings!.portDuration);
  expect(timings!.drawerTiming).toBe(timings!.portTiming);
  expect(timings!.drawerProperty).toBe(timings!.portProperty);

  const drawer = page.getByRole("region", { name: "诊断与参数" });
  const panel = drawer.locator(".ui-collapse-panel");
  await expect.poll(() => panel.evaluate((el) => el.getBoundingClientRect().height)).toBe(0);
  await drawer.getByRole("button", { name: "展开诊断与参数" }).click();
  await expect
    .poll(() => panel.evaluate((el) => el.getBoundingClientRect().height))
    .toBeGreaterThan(80);
  const openHeight = await panel.evaluate((el) => el.getBoundingClientRect().height);
  await drawer.getByRole("button", { name: "收起诊断与参数" }).click();
  await expect
    .poll(() => panel.evaluate((el) => el.getBoundingClientRect().height))
    .toBeLessThan(openHeight);
  await expect.poll(() => panel.evaluate((el) => el.getBoundingClientRect().height)).toBe(0);
});
