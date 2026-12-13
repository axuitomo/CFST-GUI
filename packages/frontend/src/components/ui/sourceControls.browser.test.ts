import { afterEach, beforeEach, expect, test, vi } from "vitest";
import { page } from "vitest/browser";
import { createVaporApp, nextTick, reactive, vaporInteropPlugin } from "vue";
import SourceAddMenu from "./SourceAddMenu.vue";
import SourceFeedback from "./SourceFeedback.vue";
import SourceGroupControls from "./SourceGroupControls.vue";
import ResultToolbar from "../ResultToolbar.vue";
import { normalizeSourceConfig } from "../../lib/bridge/config";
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
  host.replaceChildren();
  delete document.documentElement.dataset.theme;
  localStorage.clear();
  applyLanguagePreference("auto");
  setSystemLocaleForTest(null);
});

test("reactively replaces source feedback without leaving stale live regions", async () => {
  const props = reactive({
    source: normalizeSourceConfig({ kind: "inline", content: "1.1.1.1", enabled: true }, 0),
    busy: false,
    error: "",
    preview: undefined as { totalCount: number; invalidCount: number } | undefined,
  });
  const app = createVaporApp(SourceFeedback, { $: [() => props] }).use(vaporInteropPlugin);
  app.mount(host);
  unmount = () => app.unmount();
  await expect.element(page.getByRole("status")).not.toBeInTheDocument();

  props.busy = true;
  await expect.element(page.getByRole("status")).toHaveTextContent("正在读取并检查来源…");
  props.busy = false;
  props.error = "来源服务器返回 503";
  await expect.element(page.getByRole("status")).toHaveTextContent("来源服务器返回 503 请检查来源内容或地址后重试。");
  props.error = "";
  props.preview = { totalCount: 2, invalidCount: 1 };
  await expect.element(page.getByRole("status")).toHaveTextContent("已读取 2 条候选。 忽略 1 条非法输入，请检查原始名单。");
  expect(host.querySelectorAll('[role="status"]')).toHaveLength(1);
  props.preview = undefined;
  await expect.element(page.getByRole("status")).not.toBeInTheDocument();
  props.source.enabled = false;
  await expect.element(page.getByRole("status")).not.toBeInTheDocument();
});

test("hides empty issue when untouched or collapsed while still showing format errors", async () => {
  const props = reactive({
    source: normalizeSourceConfig({ kind: "url", url: "", enabled: true }, 0),
    busy: false,
    collapsed: false,
    untouched: true,
    error: "",
    preview: undefined as { totalCount: number; invalidCount: number } | undefined,
  });
  const app = createVaporApp(SourceFeedback, { $: [() => props] }).use(vaporInteropPlugin);
  app.mount(host);
  unmount = () => app.unmount();
  await expect.element(page.getByRole("status")).not.toBeInTheDocument();

  props.untouched = false;
  await expect.element(page.getByRole("status")).toHaveTextContent("请填写来源链接，例如 https://example.com/ips.txt。");

  props.collapsed = true;
  await expect.element(page.getByRole("status")).not.toBeInTheDocument();

  props.source.url = "ftp://example.com/ips";
  await expect.element(page.getByRole("status")).toHaveTextContent("链接必须是有效的 HTTP 或 HTTPS 地址。");
});

test("opens the add menu popover so the same source type can be added twice", async () => {
  const onAdd = vi.fn();
  const app = createVaporApp(SourceAddMenu, { compact: true, onAdd: () => onAdd }).use(vaporInteropPlugin);
  app.mount(host);
  unmount = () => app.unmount();
  const trigger = page.getByRole("button", { name: "添加输入源" });
  const bounds = host.querySelector("button")!.getBoundingClientRect();
  expect(bounds.width).toBe(36);
  expect(bounds.height).toBe(36);

  await trigger.click();
  await page.getByRole("menuitem", { name: /URL 列表/ }).click();
  await expect.element(page.getByRole("menu", { name: "添加输入源" })).not.toBeInTheDocument();

  await trigger.click();
  await page.getByRole("menuitem", { name: /URL 列表/ }).click();
  expect(onAdd.mock.calls).toEqual([["url"], ["url"]]);
});

test("updates group controls and renders actual light/dark OKLab styles on phone", async () => {
  const props = reactive({ mode: "traverse" as "traverse" | "mcis", canCopy: false, coloFilter: "", coloFilterMode: "allow" as const });
  const onModeChange = vi.fn((mode: "traverse" | "mcis") => {
    props.mode = mode;
  });
  const app = createVaporApp(SourceGroupControls, { $: [() => props], "onMode-change": () => onModeChange });
  app.mount(host);
  unmount = () => app.unmount();
  await expect.element(page.getByRole("button", { name: "复制当前组并编辑" })).toBeDisabled();
  await page.getByRole("combobox", { name: "输入组 IP 模式" }).selectOptions("mcis");
  expect(onModeChange).toHaveBeenCalledWith("mcis");
  await expect.element(page.getByText("本组所有来源先按 MICS 抽样筛选候选", { exact: false })).toBeVisible();

  const field = host.querySelector("select")!;
  expect(CSS.supports("color", "oklab(0.5 0 0)")).toBe(true);
  const light = getComputedStyle(field).backgroundColor;
  document.documentElement.dataset.theme = "dark";
  await nextTick();
  await expect.poll(() => getComputedStyle(field).backgroundColor).not.toBe(light);
  await expect.poll(() => getComputedStyle(field).backgroundColor).toBe("oklab(0.273936 0.0015127 -0.0052642)");
  expect(getComputedStyle(document.documentElement).colorScheme).toBe("dark");
  const transitionProbe = document.createElement("div");
  transitionProbe.className = "ui-reveal-enter-active";
  host.append(transitionProbe);
  expect(getComputedStyle(transitionProbe).transitionDuration).toBe("0s");
  expect(document.documentElement.scrollWidth).toBe(390);
  document.documentElement.dataset.theme = "light";
  await expect.poll(() => getComputedStyle(field).backgroundColor).toBe(light);
});

test("SourceGroupControls wires share and import actions cleanly", async () => {
  const onShare = vi.fn();
  const onImportShare = vi.fn();
  const props = reactive({ mode: "traverse" as const, canCopy: false, coloFilter: "", coloFilterMode: "allow" as const });
  const app = createVaporApp(SourceGroupControls, {
    $: [() => props],
    onShare: () => onShare,
    "onImport-share": () => onImportShare,
  });
  app.mount(host);
  unmount = () => app.unmount();

  await expect.element(page.getByRole("button", { name: "分享", exact: true })).toBeDisabled();
  await page.getByRole("button", { name: "导入", exact: true }).click();
  expect(onImportShare).toHaveBeenCalledTimes(1);

  props.canCopy = true;
  await nextTick();
  await expect.element(page.getByRole("button", { name: "分享", exact: true })).toBeEnabled();
  await page.getByRole("button", { name: "分享", exact: true }).click();
  expect(onShare).toHaveBeenCalledTimes(1);
});

test("SourceGroupControls aligns IP mode select and colo filter input horizontally on desktop", async () => {
  await page.viewport(1024, 768);
  host.style.width = "840px";
  const props = reactive({ mode: "traverse" as const, canCopy: true, coloFilter: "", coloFilterMode: "allow" as const });
  const app = createVaporApp(SourceGroupControls, { $: [() => props] });
  app.mount(host);
  unmount = () => {
    host.style.width = "";
    app.unmount();
  };

  await nextTick();
  const selectEl = host.querySelector<HTMLSelectElement>("#source-group-ip-mode")!;
  const inputEl = host.querySelector<HTMLInputElement>("#source-group-colo-filter")!;
  expect(selectEl).not.toBeNull();
  expect(inputEl).not.toBeNull();

  const selectRect = selectEl.getBoundingClientRect();
  const inputRect = inputEl.getBoundingClientRect();
  expect(Math.abs(selectRect.top - inputRect.top)).toBeLessThanOrEqual(1);
  expect(Math.abs(selectRect.height - inputRect.height)).toBeLessThanOrEqual(1);
});

test("ResultToolbar collapses copy options into a popover and emits format updates", async () => {
  setSystemLocaleForTest("zh-CN");
  localStorage.clear();
  const onUpdateCopyFormat = vi.fn();
  const app = createVaporApp(ResultToolbar, {
    csvExporting: false,
    exportDisabled: true,
    mergeDuplicateIps: true,
    resultCountryFilter: "",
    resultCountryFilterOptions: [],
    resultIpFilter: "all",
    resultIpFilterOptions: [{ label: "全部", value: "all" }],
    resultOrder: "desc",
    resultRows: [{ address: "1.1.1.1", colo: "HKG", download_mbps: 12.5, max_download_mbps: 24.68, test_port: 443 }],
    resultSortBy: "download",
    resultSortOptions: [{ label: "平均速率", value: "download" }],
    resultTimeRange: "current",
    resultsLoading: false,
    "onUpdate-copy-format": () => onUpdateCopyFormat,
  }).use(vaporInteropPlugin);
  app.mount(host);
  unmount = () => app.unmount();

  const trigger = page.getByRole("button", { name: "复制选项" });
  await expect.element(trigger).toBeVisible();
  await expect.element(page.getByRole("checkbox", { name: "复制带端口" })).not.toBeInTheDocument();

  await trigger.click();
  const portCheckbox = page.getByRole("checkbox", { name: "复制带端口" });
  const speedCheckbox = page.getByRole("checkbox", { name: "复制带速度" });
  const coloCheckbox = page.getByRole("checkbox", { name: "复制带地区码" });
  const countryCheckbox = page.getByRole("checkbox", { name: "复制带备注：中文国家" });
  const peakSpeedBtn = page.getByRole("button", { name: "最高速率" });
  const avgSpeedBtn = page.getByRole("button", { name: "平均速率" });

  await expect.element(portCheckbox).toBeChecked();
  await expect.element(speedCheckbox).not.toBeChecked();
  await expect.element(coloCheckbox).not.toBeChecked();
  await expect.element(countryCheckbox).not.toBeChecked();
  await expect.element(peakSpeedBtn).toHaveAttribute("aria-pressed", "true");
  await expect.element(avgSpeedBtn).toHaveAttribute("aria-pressed", "false");
  await expect.element(page.getByText("示例：1.1.1.1:443")).toBeVisible();

  await coloCheckbox.click();
  await countryCheckbox.click();
  await speedCheckbox.click();
  await expect.element(page.getByText("示例：1.1.1.1:443#HKG-中国香港-24.68MB/s")).toBeVisible();

  await avgSpeedBtn.click();
  await expect.element(page.getByText("示例：1.1.1.1:443#HKG-中国香港-12.50MB/s")).toBeVisible();

  await portCheckbox.click();
  await expect.element(page.getByText("示例：1.1.1.1#HKG-中国香港-12.50MB/s")).toBeVisible();

  expect(onUpdateCopyFormat).toHaveBeenLastCalledWith({
    includeChineseCountry: true,
    includeColo: true,
    includePort: false,
    includeSpeed: true,
    speedSource: "avg",
  });
});

test("ResultToolbar collapses display columns into a popover with sourceDomain hidden by default", async () => {
  setSystemLocaleForTest("zh-CN");
  localStorage.clear();
  const onUpdateDisplayColumns = vi.fn();
  const app = createVaporApp(ResultToolbar, {
    csvExporting: false,
    exportDisabled: true,
    mergeDuplicateIps: true,
    resultCountryFilter: "",
    resultCountryFilterOptions: [],
    resultIpFilter: "all",
    resultIpFilterOptions: [{ label: "全部", value: "all" }],
    resultOrder: "desc",
    resultRows: [{ address: "203.0.113.10", colo: "TPE", download_mbps: 12.5, max_download_mbps: 24.68, source_domain: "edge.example.com", test_port: 443 }],
    resultSortBy: "download",
    resultSortOptions: [{ label: "平均速率", value: "download" }],
    resultTimeRange: "current",
    resultsLoading: false,
    "onUpdate-display-columns": () => onUpdateDisplayColumns,
  }).use(vaporInteropPlugin);
  app.mount(host);
  unmount = () => app.unmount();

  const trigger = page.getByRole("button", { name: "列表显示" });
  await expect.element(trigger).toBeVisible();
  await expect.element(trigger).toHaveTextContent("列表显示8/9");
  await expect.element(page.getByRole("checkbox", { name: "域名来源" })).not.toBeInTheDocument();

  await trigger.click();
  const domainCheckbox = page.getByRole("checkbox", { name: "域名来源" });
  const sourcePortCheckbox = page.getByRole("checkbox", { name: "输入源端口" });
  const tcpCheckbox = page.getByRole("checkbox", { name: "TCP" });

  await expect.element(domainCheckbox).not.toBeChecked();
  await expect.element(sourcePortCheckbox).toBeChecked();
  await expect.element(tcpCheckbox).toBeChecked();

  await domainCheckbox.click();
  await tcpCheckbox.click();
  await expect.element(trigger).toHaveTextContent("列表显示8/9");
  expect(onUpdateDisplayColumns).toHaveBeenLastCalledWith(
    expect.objectContaining({
      sourceDomain: true,
      tcp: false,
    }),
  );

  await page.getByRole("button", { name: "恢复默认" }).click();
  await expect.element(domainCheckbox).not.toBeChecked();
  await expect.element(tcpCheckbox).toBeChecked();
});
