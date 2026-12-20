// 跨端 select 仿真 + Android 视口键盘状态与按需聚焦补偿。
// Android 端由底部抽屉（AndroidSelectSheet）接管，桌面/WebUI 由浮动列表（DesktopSelectPopover）接管，
// 避免 WebView2 深色模式与高 DPI 下原生 <select> 弹出菜单样式割裂。
import { reactive } from "vue";
import { L } from "../lib/i18n";
import { closePopover, openPopover } from "./usePopoverLayer";
import { applyChosenOption, extractSelectOptions, selectTitle, targetSelectElement, type AndroidSelectOption } from "./selectPickerDom";
import { createAndroidViewportTracker } from "./androidViewportTracking";

export type { AndroidSelectOption } from "./selectPickerDom";

export const DESKTOP_SELECT_POPOVER_ID = "desktop-select-popover";

export function useAndroidSelectPicker(deps: { isAndroidApp: () => boolean; isIOSApp?: () => boolean }) {
  const androidSelectPicker = reactive({
    open: false,
    options: [] as AndroidSelectOption[],
    title: L("选择", "Select"),
    value: "",
  });
  const desktopSelectPicker = reactive({
    anchorEl: null as HTMLSelectElement | null,
    open: false,
    options: [] as AndroidSelectOption[],
    popoverId: DESKTOP_SELECT_POPOVER_ID,
    title: L("选择", "Select"),
    value: "",
  });

  const { applyAndroidViewportState, handleAndroidControlBlur, handleAndroidControlFocus, handleAndroidGestureCancel, handleAndroidTextareaInput, handleAndroidViewportResize, handleAndroidVisibilityChange, handleAndroidWindowBlur, resetAndroidViewportTracking, scheduleAndroidViewportState } =
    createAndroidViewportTracker(deps);

  let desktopSelectTrackingInstalled = false;
  let androidViewportTrackingInstalled = false;
  let androidSelectElement: HTMLSelectElement | null = null;
  let desktopSelectElement: HTMLSelectElement | null = null;
  let suppressNextDesktopClickToggle = false;

  function isIOSNativeApp() {
    return Boolean(deps.isIOSApp?.());
  }

  function isMobileNativeApp() {
    return deps.isAndroidApp() || isIOSNativeApp();
  }

  function closeAndroidSelectPicker() {
    androidSelectPicker.open = false;
    androidSelectPicker.options = [];
    androidSelectPicker.value = "";
    androidSelectElement = null;
  }

  function openAndroidSelectPicker(selectElement: HTMLSelectElement) {
    if (selectElement.disabled) {
      return;
    }
    androidSelectElement = selectElement;
    androidSelectPicker.title = selectTitle(selectElement);
    androidSelectPicker.value = selectElement.value;
    androidSelectPicker.options = extractSelectOptions(selectElement);
    androidSelectPicker.open = true;
  }

  function closeDesktopSelectPicker() {
    desktopSelectPicker.open = false;
    desktopSelectPicker.anchorEl = null;
    desktopSelectPicker.options = [];
    desktopSelectPicker.value = "";
    desktopSelectElement = null;
    closePopover(DESKTOP_SELECT_POPOVER_ID);
  }

  function openDesktopSelectPicker(selectElement: HTMLSelectElement) {
    if (selectElement.disabled) {
      return;
    }
    const options = extractSelectOptions(selectElement);
    if (options.length === 0) {
      return;
    }
    desktopSelectElement = selectElement;
    desktopSelectPicker.anchorEl = selectElement;
    desktopSelectPicker.title = selectTitle(selectElement);
    desktopSelectPicker.value = selectElement.value;
    desktopSelectPicker.options = options;
    desktopSelectPicker.open = true;
    openPopover(DESKTOP_SELECT_POPOVER_ID);
  }

  function handleAndroidSelectPointerDown(event: PointerEvent) {
    if (!isMobileNativeApp()) {
      return;
    }
    const selectElement = targetSelectElement(event);
    if (!selectElement) {
      return;
    }
    // 仅在按下阶段阻止原生聚焦与 mousedown，不在 pointerdown 提前挂载遮罩；
    // 否则触摸抬起后合成的 click 会落到刚挂载的遮罩或选项上，导致底部弹窗闪退或误选。
    event.preventDefault();
    event.stopPropagation();
    selectElement.blur();
  }

  function handleAndroidSelectClick(event: MouseEvent) {
    if (!isMobileNativeApp()) {
      return;
    }
    const selectElement = targetSelectElement(event);
    if (!selectElement) {
      return;
    }
    event.preventDefault();
    event.stopPropagation();
    selectElement.blur();
    openAndroidSelectPicker(selectElement);
  }

  function handleDesktopSelectMouseDown(event: MouseEvent) {
    if (isMobileNativeApp() || event.button !== 0) {
      return;
    }
    const selectElement = targetSelectElement(event);
    if (!selectElement || selectElement.disabled) {
      return;
    }
    event.preventDefault();
    selectElement.focus({ preventScroll: true });
    if (desktopSelectPicker.open && desktopSelectElement === selectElement) {
      suppressNextDesktopClickToggle = true;
      closeDesktopSelectPicker();
      return;
    }
    suppressNextDesktopClickToggle = false;
  }

  function handleDesktopSelectClick(event: MouseEvent) {
    if (isMobileNativeApp()) {
      return;
    }
    const selectElement = targetSelectElement(event);
    if (!selectElement || selectElement.disabled) {
      return;
    }
    if (suppressNextDesktopClickToggle) {
      suppressNextDesktopClickToggle = false;
      event.preventDefault();
      return;
    }
    // detail === 0 时常见于测试或键盘合成 click：保持在普通 click 时也接管并拦截原生菜单。
    event.preventDefault();
    if (desktopSelectPicker.open && desktopSelectElement === selectElement) {
      closeDesktopSelectPicker();
      return;
    }
    openDesktopSelectPicker(selectElement);
  }

  function handleDesktopSelectKeydown(event: KeyboardEvent) {
    if (isMobileNativeApp()) {
      return;
    }
    const selectElement = targetSelectElement(event);
    if (!selectElement || selectElement.disabled) {
      return;
    }
    if (event.key === " " || event.key === "Enter" || event.key === "ArrowDown" || event.key === "ArrowUp") {
      event.preventDefault();
      openDesktopSelectPicker(selectElement);
    }
  }

  function chooseAndroidSelectOption(option: AndroidSelectOption) {
    applyChosenOption(androidSelectElement, option, closeAndroidSelectPicker);
  }

  function chooseDesktopSelectOption(option: AndroidSelectOption) {
    const target = desktopSelectElement;
    applyChosenOption(target, option, closeDesktopSelectPicker);
    target?.focus({ preventScroll: true });
  }

  function handleAndroidSelectKeydown(event: KeyboardEvent) {
    if (event.key === "Escape" && androidSelectPicker.open) {
      closeAndroidSelectPicker();
    }
  }

  function installDesktopSelectTracking() {
    if (desktopSelectTrackingInstalled || typeof document === "undefined") {
      return;
    }
    desktopSelectTrackingInstalled = true;
    document.addEventListener("mousedown", handleDesktopSelectMouseDown, true);
    document.addEventListener("click", handleDesktopSelectClick, true);
    document.addEventListener("keydown", handleDesktopSelectKeydown, true);
  }

  function uninstallDesktopSelectTracking() {
    if (!desktopSelectTrackingInstalled || typeof document === "undefined") {
      return;
    }
    desktopSelectTrackingInstalled = false;
    document.removeEventListener("mousedown", handleDesktopSelectMouseDown, true);
    document.removeEventListener("click", handleDesktopSelectClick, true);
    document.removeEventListener("keydown", handleDesktopSelectKeydown, true);
    closeDesktopSelectPicker();
  }

  function installAndroidViewportTracking() {
    if (androidViewportTrackingInstalled || typeof window === "undefined") {
      return;
    }
    androidViewportTrackingInstalled = true;
    applyAndroidViewportState();
    window.addEventListener("resize", handleAndroidViewportResize);
    window.addEventListener("focusin", handleAndroidControlFocus);
    window.addEventListener("focusout", handleAndroidControlBlur);
    window.addEventListener("focus", scheduleAndroidViewportState);
    window.addEventListener("blur", handleAndroidWindowBlur);
    document.addEventListener("input", handleAndroidTextareaInput, true);
    document.addEventListener("visibilitychange", handleAndroidVisibilityChange);
    document.addEventListener("pointerdown", handleAndroidSelectPointerDown, true);
    document.addEventListener("pointercancel", handleAndroidGestureCancel, true);
    document.addEventListener("touchcancel", handleAndroidGestureCancel, true);
    document.addEventListener("click", handleAndroidSelectClick, true);
    document.addEventListener("keydown", handleAndroidSelectKeydown);
    window.visualViewport?.addEventListener("resize", handleAndroidViewportResize);
    window.visualViewport?.addEventListener("scroll", handleAndroidViewportResize);
    window.addEventListener("cfst-native-keyboard", handleAndroidViewportResize);
  }

  function uninstallAndroidViewportTracking() {
    if (typeof document !== "undefined") {
      document.documentElement.style.removeProperty("--cfst-keyboard-inset");
      delete document.documentElement.dataset.cfstAndroid;
      delete document.documentElement.dataset.cfstAndroidKeyboard;
      delete document.documentElement.dataset.cfstIos;
      delete document.documentElement.dataset.cfstIosKeyboard;
    }
    if (!androidViewportTrackingInstalled || typeof window === "undefined") {
      return;
    }
    androidViewportTrackingInstalled = false;
    window.removeEventListener("resize", handleAndroidViewportResize);
    window.removeEventListener("focusin", handleAndroidControlFocus);
    window.removeEventListener("focusout", handleAndroidControlBlur);
    window.removeEventListener("focus", scheduleAndroidViewportState);
    window.removeEventListener("blur", handleAndroidWindowBlur);
    document.removeEventListener("input", handleAndroidTextareaInput, true);
    document.removeEventListener("visibilitychange", handleAndroidVisibilityChange);
    document.removeEventListener("pointerdown", handleAndroidSelectPointerDown, true);
    document.removeEventListener("pointercancel", handleAndroidGestureCancel, true);
    document.removeEventListener("touchcancel", handleAndroidGestureCancel, true);
    document.removeEventListener("click", handleAndroidSelectClick, true);
    document.removeEventListener("keydown", handleAndroidSelectKeydown);
    window.visualViewport?.removeEventListener("resize", handleAndroidViewportResize);
    window.visualViewport?.removeEventListener("scroll", handleAndroidViewportResize);
    window.removeEventListener("cfst-native-keyboard", handleAndroidViewportResize);
    resetAndroidViewportTracking();
    delete document.documentElement.dataset.cfstAndroid;
    delete document.documentElement.dataset.cfstAndroidKeyboard;
    delete document.documentElement.dataset.cfstIos;
    delete document.documentElement.dataset.cfstIosKeyboard;
    closeAndroidSelectPicker();
  }

  return {
    androidSelectPicker,
    chooseAndroidSelectOption,
    chooseDesktopSelectOption,
    closeAndroidSelectPicker,
    closeDesktopSelectPicker,
    desktopSelectPicker,
    installAndroidViewportTracking,
    installDesktopSelectTracking,
    uninstallAndroidViewportTracking,
    uninstallDesktopSelectTracking,
  };
}
