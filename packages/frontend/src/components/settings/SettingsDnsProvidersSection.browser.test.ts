import { afterEach, beforeEach, expect, test, vi } from "vitest";
import { page, userEvent } from "vitest/browser";
import { createVaporApp, nextTick, reactive } from "vue";
import SettingsDnsProvidersSection from "./SettingsDnsProvidersSection.vue";
import type { SettingsSectionController } from "./types";
import { createDefaultSettingsForm } from "../../lib/config/settingsForm";
import { createDnsProviderForm } from "../../lib/dns/providerForm";
import { applyLanguagePreference, setSystemLocaleForTest } from "../../lib/i18n";
import "../../styles.css";

let unmount: (() => void) | undefined;
const host = document.createElement("div");
document.body.append(host);

beforeEach(() => {
  localStorage.clear();
  applyLanguagePreference("auto");
  setSystemLocaleForTest("zh-CN");
});

afterEach(() => {
  unmount?.();
  unmount = undefined;
  host.replaceChildren();
  localStorage.clear();
  applyLanguagePreference("auto");
  setSystemLocaleForTest(null);
});

function makeSections(open = true): SettingsSectionController {
  return {
    isMounted: () => open,
    open: vi.fn(),
    isOpen: () => open,
    pinnedHelpSection: null,
    syncOpen: vi.fn(),
    toggleHelp: vi.fn(),
  };
}

function mountSection() {
  const settings = reactive(createDefaultSettingsForm());
  const dnshe = createDnsProviderForm("dnshe", 0);
  dnshe.id = "he-1";
  dnshe.maskedKey = "cfsd_***";
  dnshe.maskedSecret = "***";
  settings.dnsProviders = [dnshe];

  const props = reactive({
    dnsSubdomainErrors: {} as Record<string, string>,
    dnsSubdomains: {
      "he-1": [
        { full_domain: "alpha.free.hr", id: 1, rootdomain: "free.hr", status: "active", subdomain: "alpha" },
        { full_domain: "beta.free.hr", id: 2, rootdomain: "free.hr", status: "pending", subdomain: "beta" },
      ],
    },
    dnsSubdomainsLoading: {} as Record<string, boolean>,
    sections: makeSections(true),
    settings,
  });

  const onChange = vi.fn();
  host.addEventListener("change", onChange);

  const app = createVaporApp(SettingsDnsProvidersSection, { $: [() => props] });
  app.mount(host);
  unmount = () => {
    host.removeEventListener("change", onChange);
    app.unmount();
  };

  return { dnshe, onChange, props, settings };
}

test("DNSHE 子域名使用 Vue 浮层渲染远端联想并支持筛选与选择，不使用原生 datalist", async () => {
  const { dnshe, onChange } = mountSection();
  await nextTick();

  // 展开 DNSHE 卡片
  await page.getByRole("button", { name: /展开 DNSHE/ }).click();
  await nextTick();

  expect(host.querySelector("datalist")).toBeNull();
  const input = host.querySelector<HTMLInputElement>("#dns-provider-subdomain-he-1");
  expect(input).not.toBeNull();
  expect(input?.getAttribute("list")).toBeNull();

  // 聚焦输入框展开 Vue 建议浮层
  const subdomainInput = page.getByRole("combobox", { name: "子域名（可选）" });
  await subdomainInput.click();
  await nextTick();

  const listbox = page.getByRole("listbox", { name: "DNSHE 子域名建议" });
  await expect.element(listbox).toBeVisible();
  const options = document.querySelectorAll('[role="option"]');
  expect(options).toHaveLength(2);
  expect(options[0].textContent).toContain("alpha.free.hr");
  expect(options[0].textContent).toContain("active");

  // 输入关键字过滤建议列表
  await userEvent.type(subdomainInput, "be");
  await nextTick();
  const filtered = document.querySelectorAll('[role="option"]');
  expect(filtered).toHaveLength(1);
  expect(filtered[0].textContent).toContain("beta.free.hr");

  // 点击建议项写回表单、触发 change 并关闭浮层
  await page.getByRole("option", { name: /beta\.free\.hr/ }).click();
  await nextTick();

  expect(dnshe.subdomain).toBe("beta");
  expect(onChange).toHaveBeenCalled();
  expect(document.querySelector('[role="listbox"]')).toBeNull();
  expect(host.textContent).toContain("beta.free.hr");
});

test("DNSHE 子域名浮层支持键盘上下键选择与 Escape 关闭", async () => {
  const { dnshe } = mountSection();
  await nextTick();

  await page.getByRole("button", { name: /展开 DNSHE/ }).click();
  await nextTick();

  await page.getByRole("combobox", { name: "子域名（可选）" }).click();
  await nextTick();
  await expect.element(page.getByRole("listbox", { name: "DNSHE 子域名建议" })).toBeVisible();

  await userEvent.keyboard("{Escape}");
  await nextTick();
  expect(document.querySelector('[role="listbox"]')).toBeNull();
  expect(dnshe.subdomain).toBe("");

  await userEvent.keyboard("{ArrowDown}{Enter}");
  await nextTick();
  expect(dnshe.subdomain).toBe("alpha");
  expect(document.querySelector('[role="listbox"]')).toBeNull();
});

test("删除 DNS 平台需经危险确认弹窗，取消不删除也不触发保存，确认后才移除并触发 change", async () => {
  const { onChange, settings } = mountSection();
  await nextTick();

  await page.getByRole("button", { name: "删除" }).click();
  await nextTick();

  const dialog = page.getByRole("dialog", { name: "删除 DNS 平台" });
  await expect.element(dialog).toBeVisible();
  expect(settings.dnsProviders).toHaveLength(1);
  expect(onChange).not.toHaveBeenCalled();

  await dialog.getByRole("button", { name: "取消" }).click();
  await nextTick();
  await expect.element(dialog).not.toBeInTheDocument();
  expect(settings.dnsProviders).toHaveLength(1);
  expect(onChange).not.toHaveBeenCalled();

  await page.getByRole("button", { name: "删除" }).click();
  await nextTick();
  await page.getByRole("dialog", { name: "删除 DNS 平台" }).getByRole("button", { name: "删除" }).click();
  await nextTick();

  expect(settings.dnsProviders).toHaveLength(0);
  expect(onChange).toHaveBeenCalledTimes(1);
});
