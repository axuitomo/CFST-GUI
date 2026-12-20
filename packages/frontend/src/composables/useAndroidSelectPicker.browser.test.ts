import { afterEach, expect, test, vi } from "vitest";
import { page, userEvent } from "vitest/browser";
import { createVaporApp, vaporInteropPlugin } from "vue";
import AndroidSelectSheet from "../components/ui/AndroidSelectSheet.vue";
import { useAndroidSelectPicker } from "./useAndroidSelectPicker";
import "../styles.css";

let cleanup: (() => void) | undefined;
const host = document.createElement("div");
document.body.append(host);

function makeSelect(options: Array<{ disabled?: boolean; label: string; value: string }>, selectedValue: string) {
  const label = document.createElement("label");
  const span = document.createElement("span");
  span.className = "ui-label";
  span.textContent = "区域";
  const select = document.createElement("select");
  select.name = "region";
  for (const option of options) {
    const element = document.createElement("option");
    element.value = option.value;
    element.textContent = option.label;
    element.disabled = option.disabled ?? false;
    element.selected = option.value === selectedValue;
    select.append(element);
  }
  select.value = selectedValue;
  label.append(span, select);
  host.append(label);
  return select;
}

function setup(android = true) {
  const picker = useAndroidSelectPicker({ isAndroidApp: () => android });
  picker.installAndroidViewportTracking();
  cleanup = () => {
    picker.uninstallAndroidViewportTracking();
    host.replaceChildren();
  };
  return picker;
}

afterEach(() => {
  cleanup?.();
  cleanup = undefined;
  delete document.documentElement.dataset.cfstAndroid;
  delete document.documentElement.dataset.cfstAndroidKeyboard;
  delete document.documentElement.dataset.cfstIos;
  delete document.documentElement.dataset.cfstIosKeyboard;
});

test("install 标记 Android 视口，pointerdown 仅屏蔽原生交互，click 打开仿真面板并映射选项", () => {
  const picker = setup();
  expect(document.documentElement.dataset.cfstAndroid).toBe("true");
  const select = makeSelect(
    [
      { label: "全部", value: "all" },
      { label: "电信", value: "ct" },
      { disabled: true, label: "禁用项", value: "off" },
    ],
    "all",
  );
  const pointerDown = new PointerEvent("pointerdown", { bubbles: true, cancelable: true });
  select.dispatchEvent(pointerDown);
  expect(pointerDown.defaultPrevented).toBe(true);
  expect(picker.androidSelectPicker.open).toBe(false);

  const clickEvent = new MouseEvent("click", { bubbles: true, cancelable: true });
  select.dispatchEvent(clickEvent);
  expect(clickEvent.defaultPrevented).toBe(true);
  expect(picker.androidSelectPicker.open).toBe(true);
  expect(picker.androidSelectPicker.title).toBe("区域");
  expect(picker.androidSelectPicker.value).toBe("all");
  expect(picker.androidSelectPicker.options).toEqual([
    { disabled: false, label: "全部", selected: true, value: "all" },
    { disabled: false, label: "电信", selected: false, value: "ct" },
    { disabled: true, label: "禁用项", selected: false, value: "off" },
  ]);
});

test("挂载 AndroidSelectSheet 后真实点击 select 不会穿透触发遮罩关闭，选完选项写回并关闭", async () => {
  const picker = useAndroidSelectPicker({ isAndroidApp: () => true });
  picker.installAndroidViewportTracking();
  const sheetHost = document.createElement("div");
  document.body.append(sheetHost);
  const app = createVaporApp(AndroidSelectSheet, {
    open: () => picker.androidSelectPicker.open,
    options: () => picker.androidSelectPicker.options,
    title: () => picker.androidSelectPicker.title,
    value: () => picker.androidSelectPicker.value,
    onChoose: () => picker.chooseAndroidSelectOption,
    onClose: () => picker.closeAndroidSelectPicker,
  }).use(vaporInteropPlugin);
  app.mount(sheetHost);
  cleanup = () => {
    app.unmount();
    sheetHost.remove();
    picker.uninstallAndroidViewportTracking();
    host.replaceChildren();
  };

  const select = makeSelect(
    [
      { label: "全部", value: "all" },
      { label: "电信", value: "ct" },
    ],
    "all",
  );
  const events: string[] = [];
  select.addEventListener("input", () => events.push("input"));
  select.addEventListener("change", () => events.push("change"));

  await userEvent.click(select);
  const dialog = page.getByRole("dialog", { name: "区域" });
  await expect.element(dialog).toBeVisible();
  expect(picker.androidSelectPicker.open).toBe(true);

  await userEvent.click(dialog.getByRole("option", { name: "电信" }));
  await expect.element(dialog).not.toBeInTheDocument();
  expect(select.value).toBe("ct");
  expect(events).toEqual(["input", "change"]);
  expect(picker.androidSelectPicker.open).toBe(false);
  expect(picker.androidSelectPicker.options).toEqual([]);

  await userEvent.click(select);
  await expect.element(dialog).toBeVisible();
  const overlay = document.body.querySelector(".android-select-overlay") as HTMLElement;
  expect(overlay.parentElement).toBe(document.body);
  overlay.click();
  await expect.element(dialog).not.toBeInTheDocument();
});

test("过滤掉 disabled 且 value 为空的占位项，初始打开不高亮任何选项", async () => {
  const picker = useAndroidSelectPicker({ isAndroidApp: () => true });
  picker.installAndroidViewportTracking();
  const sheetHost = document.createElement("div");
  document.body.append(sheetHost);
  const app = createVaporApp(AndroidSelectSheet, {
    open: () => picker.androidSelectPicker.open,
    options: () => picker.androidSelectPicker.options,
    title: () => picker.androidSelectPicker.title,
    value: () => picker.androidSelectPicker.value,
    onChoose: () => picker.chooseAndroidSelectOption,
    onClose: () => picker.closeAndroidSelectPicker,
  }).use(vaporInteropPlugin);
  app.mount(sheetHost);
  cleanup = () => {
    app.unmount();
    sheetHost.remove();
    picker.uninstallAndroidViewportTracking();
    host.replaceChildren();
  };

  const select = makeSelect(
    [
      { disabled: true, label: "＋ 添加输入源…", value: "" },
      { label: "手动输入 IP / CIDR / 域名", value: "inline" },
      { label: "URL 列表", value: "url" },
      { label: "本地文件", value: "file" },
    ],
    "",
  );

  await userEvent.click(select);
  const dialog = page.getByRole("dialog", { name: "区域" });
  await expect.element(dialog).toBeVisible();
  expect(picker.androidSelectPicker.options.map((item) => item.value)).toEqual(["inline", "url", "file"]);
  await expect.element(dialog.getByRole("option", { name: "＋ 添加输入源…" })).not.toBeInTheDocument();
  expect(document.body.querySelectorAll(".android-select-check")).toHaveLength(0);
  expect(document.body.querySelectorAll(".android-select-option-active")).toHaveLength(0);
});

test("禁用选项不写回，Escape 关闭面板", () => {
  const picker = setup();
  const select = makeSelect(
    [
      { label: "全部", value: "all" },
      { disabled: true, label: "禁用项", value: "off" },
    ],
    "all",
  );
  select.dispatchEvent(new MouseEvent("click", { bubbles: true, cancelable: true }));
  picker.chooseAndroidSelectOption(picker.androidSelectPicker.options[1]);
  expect(select.value).toBe("all");
  expect(picker.androidSelectPicker.open).toBe(true);
  document.dispatchEvent(new KeyboardEvent("keydown", { key: "Escape", bubbles: true }));
  expect(picker.androidSelectPicker.open).toBe(false);
});

test("disabled select 与非 Android 环境不打开面板", () => {
  const picker = setup();
  const disabledSelect = makeSelect([{ label: "全部", value: "all" }], "all");
  disabledSelect.disabled = true;
  disabledSelect.dispatchEvent(new MouseEvent("click", { bubbles: true, cancelable: true }));
  expect(picker.androidSelectPicker.open).toBe(false);
  cleanup?.();
  cleanup = undefined;
  host.replaceChildren();

  const desktop = setup(false);
  const select = makeSelect([{ label: "全部", value: "all" }], "all");
  select.dispatchEvent(new MouseEvent("click", { bubbles: true, cancelable: true }));
  expect(desktop.androidSelectPicker.open).toBe(false);
});

test("无 label 时标题回退 aria-label", () => {
  const picker = setup();
  const select = document.createElement("select");
  select.setAttribute("aria-label", "推送平台");
  const option = document.createElement("option");
  option.value = "cf";
  option.textContent = "Cloudflare";
  select.append(option);
  host.append(select);
  select.dispatchEvent(new MouseEvent("click", { bubbles: true, cancelable: true }));
  expect(picker.androidSelectPicker.title).toBe("推送平台");
});

test("外置 label[for] 关联 select 时正确解析标题（Android 与桌面端一致）", () => {
  const picker = useAndroidSelectPicker({ isAndroidApp: () => false });
  picker.installDesktopSelectTracking();
  cleanup = () => {
    picker.uninstallDesktopSelectTracking();
    host.replaceChildren();
  };

  const label = document.createElement("label");
  label.htmlFor = "source-group-ip-mode-test";
  label.className = "ui-label mb-0";
  label.textContent = "输入组 IP 模式";

  const select = document.createElement("select");
  select.id = "source-group-ip-mode-test";
  const option = document.createElement("option");
  option.value = "traverse";
  option.textContent = "逐个检查";
  select.append(option);

  host.append(label, select);
  select.dispatchEvent(new MouseEvent("click", { bubbles: true, cancelable: true }));
  expect(picker.desktopSelectPicker.open).toBe(true);
  expect(picker.desktopSelectPicker.title).toBe("输入组 IP 模式");
});

test("uninstall 清理 dataset 与监听，面板不再响应", () => {
  const picker = setup();
  const select = makeSelect([{ label: "全部", value: "all" }], "all");
  picker.uninstallAndroidViewportTracking();
  expect(document.documentElement.dataset.cfstAndroid).toBeUndefined();
  expect(document.documentElement.dataset.cfstAndroidKeyboard).toBeUndefined();
  select.dispatchEvent(new MouseEvent("click", { bubbles: true, cancelable: true }));
  expect(picker.androidSelectPicker.open).toBe(false);
  cleanup = undefined;
  host.replaceChildren();
});

test("pointercancel 与 touchcancel 不会提前弹出或误关已打开的仿真面板", () => {
  const picker = setup();
  const select = makeSelect([{ label: "全部", value: "all" }], "all");
  select.dispatchEvent(new PointerEvent("pointerdown", { bubbles: true, cancelable: true }));
  document.dispatchEvent(new Event("pointercancel", { bubbles: true }));
  expect(picker.androidSelectPicker.open).toBe(false);

  select.dispatchEvent(new MouseEvent("click", { bubbles: true, cancelable: true }));
  expect(picker.androidSelectPicker.open).toBe(true);
  document.dispatchEvent(new Event("touchcancel", { bubbles: true }));
  expect(picker.androidSelectPicker.open).toBe(true);
});

test("输入框聚焦后在视口稳定时按需无动画滚入可视区，未被遮挡时不冗余滚动", () => {
  vi.useFakeTimers();
  try {
    setup();
    const container = document.createElement("main");
    container.className = "mobile-main";
    container.getBoundingClientRect = () => new DOMRect(0, 64, 390, 420);

    const obscuredInput = document.createElement("input");
    obscuredInput.type = "text";
    obscuredInput.getBoundingClientRect = () => new DOMRect(16, 470, 358, 44);
    const obscuredScrollSpy = vi.fn();
    obscuredInput.scrollIntoView = obscuredScrollSpy;

    const visibleInput = document.createElement("input");
    visibleInput.type = "text";
    visibleInput.getBoundingClientRect = () => new DOMRect(16, 180, 358, 44);
    const visibleScrollSpy = vi.fn();
    visibleInput.scrollIntoView = visibleScrollSpy;

    container.append(obscuredInput, visibleInput);
    host.append(container);

    obscuredInput.focus();
    window.dispatchEvent(new Event("resize"));
    vi.advanceTimersByTime(80);
    expect(obscuredScrollSpy).toHaveBeenCalledWith({ behavior: "auto", block: "center", inline: "nearest" });

    visibleInput.focus();
    vi.advanceTimersByTime(180);
    expect(visibleScrollSpy).not.toHaveBeenCalled();
  } finally {
    vi.useRealTimers();
  }
});

test("iOS 原生键盘遮挡时按原生键盘高度计算可见区并滚动", () => {
  vi.useFakeTimers();
  try {
    const picker = useAndroidSelectPicker({ isAndroidApp: () => false, isIOSApp: () => true });
    picker.installAndroidViewportTracking();
    cleanup = () => {
      picker.uninstallAndroidViewportTracking();
      document.documentElement.style.removeProperty("--cfst-native-keyboard-height");
      host.replaceChildren();
    };
    document.documentElement.style.setProperty("--cfst-native-keyboard-height", "300px");
    const viewportHeight = window.innerHeight;
    const container = document.createElement("main");
    container.className = "mobile-main";
    container.style.height = "420px";
    container.style.overflowY = "auto";
    const spacer = document.createElement("div");
    spacer.style.height = "1200px";
    const obscuredInput = document.createElement("input");
    obscuredInput.type = "text";
    obscuredInput.getBoundingClientRect = () => new DOMRect(16, viewportHeight - 100, 358, 44);
    const scrollSpy = vi.fn();
    obscuredInput.scrollIntoView = scrollSpy;
    container.append(spacer, obscuredInput);
    host.append(container);

    obscuredInput.focus();
    window.dispatchEvent(new Event("cfst-native-keyboard"));
    vi.advanceTimersByTime(80);

    expect(container.scrollTop).toBeGreaterThan(0);
    expect(scrollSpy).not.toHaveBeenCalled();
  } finally {
    vi.useRealTimers();
  }
});

test("iOS 键盘在聚焦回退定时器之后到达时仍会补偿滚动并通知浮层更新", () => {
  vi.useFakeTimers();
  try {
    const picker = useAndroidSelectPicker({ isAndroidApp: () => false, isIOSApp: () => true });
    picker.installAndroidViewportTracking();
    cleanup = () => {
      picker.uninstallAndroidViewportTracking();
      document.documentElement.style.removeProperty("--cfst-native-keyboard-height");
      host.replaceChildren();
    };
    const viewportHeight = window.innerHeight;
    const container = document.createElement("main");
    container.className = "mobile-main";
    container.style.height = "420px";
    container.style.overflowY = "auto";
    const spacer = document.createElement("div");
    spacer.style.height = "1200px";
    let inputTop = 300;
    const obscuredInput = document.createElement("input");
    obscuredInput.type = "text";
    obscuredInput.getBoundingClientRect = () => new DOMRect(16, inputTop, 358, 44);
    const scrollSpy = vi.fn();
    obscuredInput.scrollIntoView = scrollSpy;
    container.append(obscuredInput, spacer);
    host.append(container);

    obscuredInput.focus();
    vi.advanceTimersByTime(180);
    expect(container.scrollTop).toBe(0);
    expect(scrollSpy).not.toHaveBeenCalled();

    inputTop = viewportHeight - 100;
    document.documentElement.style.setProperty("--cfst-native-keyboard-height", "300px");
    const viewportEvents = vi.fn();
    window.addEventListener("cfst-viewport-state", viewportEvents);
    window.dispatchEvent(new Event("cfst-native-keyboard"));
    vi.advanceTimersByTime(80);
    window.removeEventListener("cfst-viewport-state", viewportEvents);

    expect(container.scrollTop).toBeGreaterThan(0);
    expect(scrollSpy).not.toHaveBeenCalled();
    expect(viewportEvents).toHaveBeenCalled();
  } finally {
    vi.useRealTimers();
  }
});

test("uninstall 在未安装跟踪时也会清理残留的 Android 标记（避免 iOS 误标）", () => {
  document.documentElement.dataset.cfstAndroid = "true";
  document.documentElement.dataset.cfstAndroidKeyboard = "open";
  const picker = useAndroidSelectPicker({ isAndroidApp: () => false });
  picker.uninstallAndroidViewportTracking();
  expect(document.documentElement.dataset.cfstAndroid).toBeUndefined();
  expect(document.documentElement.dataset.cfstAndroidKeyboard).toBeUndefined();
});

test("iOS 模式标记 cfstIos（不标记 cfstAndroid），接管 select 底部抽屉并清理状态", () => {
  const picker = useAndroidSelectPicker({ isAndroidApp: () => false, isIOSApp: () => true });
  picker.installAndroidViewportTracking();
  cleanup = () => {
    picker.uninstallAndroidViewportTracking();
    host.replaceChildren();
  };

  expect(document.documentElement.dataset.cfstIos).toBe("true");
  expect(document.documentElement.dataset.cfstAndroid).toBeUndefined();

  const select = makeSelect(
    [
      { label: "跟随系统", value: "auto" },
      { label: "固定深色", value: "dark" },
    ],
    "auto",
  );
  select.dispatchEvent(new MouseEvent("click", { bubbles: true, cancelable: true }));
  expect(picker.androidSelectPicker.open).toBe(true);
  expect(picker.desktopSelectPicker.open).toBe(false);
  expect(picker.androidSelectPicker.value).toBe("auto");

  picker.uninstallAndroidViewportTracking();
  expect(document.documentElement.dataset.cfstIos).toBeUndefined();
  expect(document.documentElement.dataset.cfstIosKeyboard).toBeUndefined();
});
