import { expect, test } from "@playwright/test";
import { normalizeConfigSnapshot, normalizeSourceConfig } from "../packages/frontend/src/lib/bridge/config";
import { sourceBackend } from "./helpers/source-backend";

test.describe("system locale detection and manual language switching", () => {
  test.use({
    locale: "en-US",
    viewport: { width: 1280, height: 900 },
  });

  test("auto-detects en-US from browser locale, switches to zh-CN and back, and persists across reload", async ({
    page,
  }) => {
    const backend = await sourceBackend(page, [
      normalizeSourceConfig({ id: "url-1", name: "i18n source", kind: "url", url: "https://example.com/ips.txt", enabled: true }, 0),
    ]);
    await page.goto("/");
    await expect(page.locator("#cfst-boot")).toHaveCount(0);

    // 1. Default "auto" mode follows browser locale (en-US)
    await expect(page.locator("html")).toHaveAttribute("lang", "en-US");
    await expect(page.locator("header h1")).toHaveText("Dashboard");
    await expect(page.getByRole("button", { name: "Start Task", exact: true })).toBeVisible();
    const nav = page.getByRole("navigation", { name: "Desktop sections" });
    await expect(nav.getByRole("button", { name: "Settings", exact: true })).toBeVisible();
    await expect(nav.getByRole("button", { name: "Sources", exact: true })).toBeVisible();

    // 2. Open Settings -> General -> Language & Appearance
    await nav.getByRole("button", { name: "Settings", exact: true }).click();
    await expect(page.locator("header h1")).toHaveText("Settings");
    const appearance = page
      .locator("details")
      .filter({ has: page.getByRole("heading", { name: "Language & Appearance", exact: true }) });
    if ((await appearance.getAttribute("open")) === null) {
      await appearance.locator("summary").click();
    }

    const langSelect = page.getByRole("combobox", { name: "Interface Language" });
    await expect(langSelect).toHaveValue("auto");

    // 3. Switch to zh-CN and verify immediate live update + config persistence
    const savedZh = page.waitForResponse(
      (response) =>
        response.url().endsWith("/config.save") &&
        response.request().postDataJSON()?.config_snapshot?.ui?.language === "zh-CN",
    );
    await langSelect.selectOption("zh-CN");
    await savedZh;

    await expect(page.locator("html")).toHaveAttribute("lang", "zh-CN");
    await expect(page.locator("header h1")).toHaveText("系统配置");
    const navZh = page.getByRole("navigation", { name: "桌面导航" });
    await expect(navZh.getByRole("button", { name: "任务看板", exact: true })).toBeVisible();
    expect(backend.snapshot().ui.language).toBe("zh-CN");

    // 4. Reload under en-US browser locale and verify zh-CN override is preserved
    await page.reload();
    await expect(page.locator("#cfst-boot")).toHaveCount(0);
    await expect(page.locator("html")).toHaveAttribute("lang", "zh-CN");
    await expect(page.locator("header h1")).toHaveText("任务看板");
    await expect(page.getByRole("button", { name: "启动任务", exact: true })).toBeVisible();

    // 5. Switch back to "auto" and verify en-US resumes immediately
    await navZh.getByRole("button", { name: "系统配置", exact: true }).click();
    const appearanceZh = page
      .locator("details")
      .filter({ has: page.getByRole("heading", { name: "外观与自动主题", exact: true }) });
    if ((await appearanceZh.getAttribute("open")) === null) {
      await appearanceZh.locator("summary").click();
    }
    const savedAuto = page.waitForResponse(
      (response) =>
        response.url().endsWith("/config.save") &&
        response.request().postDataJSON()?.config_snapshot?.ui?.language === "auto",
    );
    await page.getByRole("combobox", { name: "界面语言" }).selectOption("auto");
    await savedAuto;

    await expect(page.locator("html")).toHaveAttribute("lang", "en-US");
    await expect(page.locator("header h1")).toHaveText("Settings");
    expect(backend.snapshot().ui.language).toBe("auto");
  });

  test("renders all views and settings sections in English without leaked Chinese UI text", async ({ page }) => {
    await sourceBackend(page);
    await page.route("**/config.load", async (route) => {
      await route.fulfill({
        json: {
          ok: true,
          code: "TEST_OK",
          message: "",
          warnings: [],
          data: {
            config_snapshot: normalizeConfigSnapshot({}),
            source_profiles: {
              active_profile_id: "source-profile-default-v4",
              items: [
                {
                  colo_filter: "",
                  colo_filter_mode: "allow",
                  created_at: "",
                  id: "source-profile-default-v4",
                  ip_mode: "traverse",
                  name: "默认组V4",
                  sources: [],
                  updated_at: "",
                },
                {
                  colo_filter: "",
                  colo_filter_mode: "allow",
                  created_at: "",
                  id: "source-profile-default-v6",
                  ip_mode: "traverse",
                  name: "默认组V6",
                  sources: [],
                  updated_at: "",
                },
              ],
              schema_version: "cfst-gui-source-profiles-v1",
              updated_at: "",
            },
          },
        },
      });
    });
    await page.goto("/");
    await expect(page.locator("#cfst-boot")).toHaveCount(0);
    await expect(page.locator("html")).toHaveAttribute("lang", "en-US");

    const collectUnexpectedCjk = async () =>
      page.evaluate(() => {
        const cjk = /[\u4e00-\u9fff]/;
        const hits: string[] = [];
        const walker = document.createTreeWalker(document.body, NodeFilter.SHOW_TEXT);
        while (walker.nextNode()) {
          const node = walker.currentNode;
          const text = (node.textContent ?? "").trim();
          if (!text || !cjk.test(text)) continue;
          const el = node.parentElement;
          if (!el) continue;
          if (el.tagName === "OPTION" && text === "简体中文") continue;
          const style = window.getComputedStyle(el);
          if (style.display === "none" || style.visibility === "hidden") continue;
          hits.push(`${el.tagName}:${text}`);
        }
        for (const el of document.querySelectorAll<HTMLElement>("[placeholder],[aria-label],[title]")) {
          for (const attr of ["placeholder", "aria-label", "title"]) {
            const val = (el.getAttribute(attr) ?? "").trim();
            if (val && cjk.test(val)) {
              hits.push(`${el.tagName}[${attr}]:${val}`);
            }
          }
        }
        return hits;
      });

    const nav = page.getByRole("navigation", { name: "Desktop sections" });

    // Dashboard (including collapsed details)
    await expect(page.locator("header h1")).toHaveText("Dashboard");
    const dashDetails = page.locator("details:not([open]) > summary");
    const dashCount = await dashDetails.count();
    for (let j = 0; j < dashCount; j++) {
      await dashDetails.first().click();
    }
    expect(await collectUnexpectedCjk(), "Dashboard should have no Chinese text in en-US").toEqual([]);

    // Results
    await nav.getByRole("button", { name: "Results", exact: true }).click();
    await expect(page.locator("header h1")).toHaveText("Results");
    expect(await collectUnexpectedCjk(), "Results view should have no Chinese text in en-US").toEqual([]);

    // Sources (including group settings & group management drawers)
    await nav.getByRole("button", { name: "Sources", exact: true }).click();
    await expect(page.locator("header h1")).toHaveText("Sources");
    await page.getByRole("button", { name: "Expand group management", exact: true }).click();
    await page.getByRole("button", { name: "Expand group settings", exact: true }).click();
    await expect(page.getByText("Default Group V4").first()).toBeVisible();
    await expect(page.getByText("Default Group V6").first()).toBeVisible();
    expect(await collectUnexpectedCjk(), "Sources view should have no Chinese text in en-US").toEqual([]);

    // DNS Records
    await nav.getByRole("button", { name: "DNS", exact: true }).click();
    await expect(page.locator("header h1")).toHaveText("DNS Records");
    expect(await collectUnexpectedCjk(), "DNS view should have no Chinese text in en-US").toEqual([]);

    // Settings: switch across all tabs and open all <details> sections
    await nav.getByRole("button", { name: "Settings", exact: true }).click();
    await expect(page.locator("header h1")).toHaveText("Settings");
    const tabButtons = page.locator('[role="tablist"] button[role="tab"]');
    const tabCount = await tabButtons.count();
    for (let i = 0; i < tabCount; i++) {
      await tabButtons.nth(i).click();
      const summaries = page.locator("details:not([open]) > summary");
      const summaryCount = await summaries.count();
      for (let j = 0; j < summaryCount; j++) {
        await summaries.first().click();
      }
      expect(await collectUnexpectedCjk(), `Settings tab ${i} should have no Chinese text in en-US`).toEqual([]);
    }
  });
});
