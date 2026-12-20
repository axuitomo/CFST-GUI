// 跨端 select 仿真 + Android 视口键盘状态与按需聚焦补偿。
// Android 端由底部抽屉（AndroidSelectSheet）接管，桌面/WebUI 由浮动列表（DesktopSelectPopover）接管，
// 避免 WebView2 深色模式与高 DPI 下原生 <select> 弹出菜单样式割裂。
import { reactive } from "vue";
import { computeAndroidViewportState, computeVisibleViewportBounds, shouldScrollFocusedControl, type AndroidViewportBaseline, type AndroidViewportState } from "../lib/app/androidViewport";
import { L } from "../lib/i18n";
import { closePopover, openPopover } from "./usePopoverLayer";

export interface AndroidSelectOption {
  disabled: boolean;
  label: string;
  selected: boolean;
  value: string;
}

const VIEWPORT_SETTLE_DELAY_MS = 80;
const FOCUS_SETTLE_FALLBACK_MS = 180;
const TEXTAREA_ACTION_BUFFER_PX = 56;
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

  let androidViewportFrame: number | undefined;
  let focusScrollTimer: number | undefined;
  let focusScrollFallbackTimer: number | undefined;
  let androidViewportTrackingInstalled = false;
  let desktopSelectTrackingInstalled = false;
  let androidViewportState: AndroidViewportState | null = null;
  let androidViewportBaseline: AndroidViewportBaseline = { height: 0, width: 0 };
  let androidSelectElement: HTMLSelectElement | null = null;
  let desktopSelectElement: HTMLSelectElement | null = null;
  let pendingFocusTarget: HTMLElement | null = null;
  let suppressNextDesktopClickToggle = false;

  function isIOSNativeApp() {
    return Boolean(deps.isIOSApp?.());
  }

  function isMobileNativeApp() {
    return deps.isAndroidApp() || isIOSNativeApp();
  }

  function focusedTextControl(): HTMLElement | null {
    const active = document.activeElement;
    if (active instanceof HTMLTextAreaElement) {
      return active;
    }
    if (active instanceof HTMLInputElement) {
      return ["button", "checkbox", "file", "radio", "reset", "submit"].includes(active.type) ? null : active;
    }
    return active instanceof HTMLElement && active.isContentEditable ? active : null;
  }

  function clearFocusScrollTimers() {
    if (focusScrollTimer !== undefined) {
      window.clearTimeout(focusScrollTimer);
      focusScrollTimer = undefined;
    }
    if (focusScrollFallbackTimer !== undefined) {
      window.clearTimeout(focusScrollFallbackTimer);
      focusScrollFallbackTimer = undefined;
    }
  }

  function readNativeKeyboardHeight(): number {
    if (typeof document === "undefined") {
      return 0;
    }
    const value = Number.parseFloat(document.documentElement.style.getPropertyValue("--cfst-native-keyboard-height"));
    return Number.isFinite(value) && value > 0 ? value : 0;
  }
  function readKeyboardInset(): number {
    if (typeof document === "undefined") {
      return 0;
    }
    const value = Number.parseFloat(document.documentElement.style.getPropertyValue("--cfst-keyboard-inset"));
    return Number.isFinite(value) && value > 0 ? value : 0;
  }

  function applyAndroidViewportState() {
    if (typeof window === "undefined" || !isMobileNativeApp()) {
      return;
    }
    const visualViewport = window.visualViewport;
    const visualHeight = visualViewport?.height ?? 0;
    const visualTop = visualViewport?.offsetTop ?? 0;
    const baseState = computeAndroidViewportState(androidViewportBaseline, {
      editing: focusedTextControl() !== null,
      innerHeight: window.innerHeight,
      innerWidth: window.innerWidth,
      visualHeight,
      visualTop,
    });
    androidViewportBaseline = {
      height: baseState.baselineHeight,
      width: baseState.baselineWidth,
    };
    const nativeKeyboardHeight = readNativeKeyboardHeight();
    const keyboardOpen = baseState.keyboardOpen || nativeKeyboardHeight > 0;
    const visualOcclusion = visualHeight > 0 ? Math.max(0, Math.round(window.innerHeight - visualHeight - visualTop)) : 0;
    // Android WebView 已被原生宿主缩小，只有 iOS 需要把键盘遮挡高度传给 CSS 浮层。
    const layoutShrink = Math.max(0, baseState.baselineHeight - window.innerHeight);
    const keyboardInset = deps.isAndroidApp() ? 0 : Math.max(nativeKeyboardHeight - layoutShrink, visualOcclusion);
    const nextState: AndroidViewportState = { ...baseState, keyboardOpen };
    document.documentElement.style.setProperty("--cfst-keyboard-inset", `${keyboardOpen ? Math.round(keyboardInset) : 0}px`);
    const keyboardChanged = androidViewportState?.keyboardOpen !== nextState.keyboardOpen;
    if (deps.isAndroidApp()) {
      delete document.documentElement.dataset.cfstIos;
      delete document.documentElement.dataset.cfstIosKeyboard;
      document.documentElement.dataset.cfstAndroid = "true";
      if (keyboardChanged) {
        document.documentElement.dataset.cfstAndroidKeyboard = nextState.keyboardOpen ? "open" : "closed";
      }
    } else {
      delete document.documentElement.dataset.cfstAndroid;
      delete document.documentElement.dataset.cfstAndroidKeyboard;
      document.documentElement.dataset.cfstIos = "true";
      if (keyboardChanged) {
        document.documentElement.dataset.cfstIosKeyboard = nextState.keyboardOpen ? "open" : "closed";
      }
    }
    androidViewportState = nextState;
    window.dispatchEvent(new Event("cfst-viewport-state"));
  }

  function scrollTargetWithActionBuffer(target: HTMLElement) {
    const targetRect = target.getBoundingClientRect();
    const keyboardInset = readKeyboardInset();
    const viewportBounds = computeVisibleViewportBounds({
      innerHeight: window.innerHeight,
      visualHeight: window.visualViewport?.height ?? 0,
      visualTop: window.visualViewport?.offsetTop ?? 0,
    });
    const effectiveViewportBottom = Math.min(viewportBounds.bottom, window.innerHeight - keyboardInset);
    const scrollContainer = target.closest<HTMLElement>(".mobile-main");
    const containerRect = scrollContainer ? scrollContainer.getBoundingClientRect() : { top: viewportBounds.top, bottom: effectiveViewportBottom };
    const visibleBounds = {
      top: Math.max(viewportBounds.top, containerRect.top),
      bottom: Math.min(effectiveViewportBottom, containerRect.bottom),
    };
    if (visibleBounds.bottom <= visibleBounds.top) {
      return;
    }
    const isTextarea = target instanceof HTMLTextAreaElement;
    const effectiveBottom = isTextarea ? targetRect.bottom + TEXTAREA_ACTION_BUFFER_PX : targetRect.bottom;
    if (!shouldScrollFocusedControl({ top: targetRect.top, bottom: effectiveBottom }, visibleBounds)) {
      return;
    }
    const keyboardOccludesViewport = keyboardInset > 0 || viewportBounds.bottom < window.innerHeight - 1 || viewportBounds.top > 1;
    if (scrollContainer && (isTextarea || keyboardOccludesViewport)) {
      const overflowBottom = effectiveBottom - visibleBounds.bottom;
      if (overflowBottom > 0) {
        const maxAdjust = Math.max(0, targetRect.top - visibleBounds.top - 12);
        scrollContainer.scrollTop += Math.min(overflowBottom + 12, maxAdjust);
        return;
      }
      if (targetRect.top < visibleBounds.top + 12) {
        scrollContainer.scrollTop -= visibleBounds.top + 12 - targetRect.top;
        return;
      }
    }
    target.scrollIntoView({ behavior: "auto", block: "center", inline: "nearest" });
  }

  function runSettledFocusCompensation() {
    clearFocusScrollTimers();
    const target = pendingFocusTarget;
    if (!target || !target.isConnected || !isMobileNativeApp()) {
      pendingFocusTarget = null;
      return;
    }
    if (typeof document === "undefined" || document.visibilityState === "hidden") {
      return;
    }
    if (focusedTextControl() !== target) {
      pendingFocusTarget = null;
      return;
    }
    applyAndroidViewportState();
    scrollTargetWithActionBuffer(target);
  }

  function extractSelectOptions(selectElement: HTMLSelectElement): AndroidSelectOption[] {
    return Array.from(selectElement.options)
      .filter((option) => !(option.disabled && option.value === ""))
      .map((option) => ({
        disabled: option.disabled,
        label: option.label || option.textContent?.trim() || option.value,
        selected: option.selected,
        value: option.value,
      }));
  }

  function selectTitle(selectElement: HTMLSelectElement) {
    const labelElement = selectElement.closest("label") ?? selectElement.labels?.[0] ?? null;
    const labelText = labelElement?.querySelector(".ui-label")?.textContent || (labelElement && !labelElement.contains(selectElement) ? labelElement.textContent : "") || "";
    return labelText.trim() || selectElement.getAttribute("aria-label") || selectElement.name || L("选择", "Select");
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

  function targetSelectElement(event: Event): HTMLSelectElement | null {
    const target = event.target;
    if (!(target instanceof Element)) {
      return null;
    }
    const selectElement = target.closest("select");
    return selectElement instanceof HTMLSelectElement ? selectElement : null;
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

  function handleAndroidGestureCancel() {
    pendingFocusTarget = null;
    clearFocusScrollTimers();
    scheduleAndroidViewportState();
  }

  function applyChosenOption(selectElement: HTMLSelectElement | null, option: AndroidSelectOption, closeFn: () => void) {
    if (!selectElement || option.disabled) {
      return;
    }
    selectElement.value = option.value;
    selectElement.dispatchEvent(new Event("input", { bubbles: true }));
    selectElement.dispatchEvent(new Event("change", { bubbles: true }));
    closeFn();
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

  function scheduleAndroidViewportState() {
    if (androidViewportFrame !== undefined) {
      window.cancelAnimationFrame(androidViewportFrame);
    }
    androidViewportFrame = window.requestAnimationFrame(() => {
      androidViewportFrame = undefined;
      applyAndroidViewportState();
    });
  }

  function handleAndroidViewportResize() {
    scheduleAndroidViewportState();
    if (pendingFocusTarget !== null) {
      if (focusScrollFallbackTimer !== undefined) {
        window.clearTimeout(focusScrollFallbackTimer);
        focusScrollFallbackTimer = undefined;
      }
      if (focusScrollTimer !== undefined) {
        window.clearTimeout(focusScrollTimer);
      }
      focusScrollTimer = window.setTimeout(runSettledFocusCompensation, VIEWPORT_SETTLE_DELAY_MS);
    }
  }

  function handleAndroidControlFocus() {
    scheduleAndroidViewportState();
    const target = focusedTextControl();
    if (!target || !isMobileNativeApp()) {
      pendingFocusTarget = null;
      clearFocusScrollTimers();
      return;
    }
    pendingFocusTarget = target;
    clearFocusScrollTimers();
    focusScrollFallbackTimer = window.setTimeout(runSettledFocusCompensation, FOCUS_SETTLE_FALLBACK_MS);
  }

  function handleAndroidTextareaInput(event: Event) {
    if (!isMobileNativeApp()) {
      return;
    }
    const target = event.target;
    if (target instanceof HTMLTextAreaElement && focusedTextControl() === target) {
      scrollTargetWithActionBuffer(target);
    }
  }

  function handleAndroidControlBlur() {
    pendingFocusTarget = null;
    clearFocusScrollTimers();
    scheduleAndroidViewportState();
  }

  function handleAndroidWindowBlur() {
    pendingFocusTarget = null;
    clearFocusScrollTimers();
  }

  function handleAndroidVisibilityChange() {
    if (document.visibilityState === "hidden") {
      pendingFocusTarget = null;
      clearFocusScrollTimers();
      return;
    }
    scheduleAndroidViewportState();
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
    if (androidViewportFrame !== undefined) {
      window.cancelAnimationFrame(androidViewportFrame);
      androidViewportFrame = undefined;
    }
    clearFocusScrollTimers();
    pendingFocusTarget = null;
    androidViewportState = null;
    androidViewportBaseline = { height: 0, width: 0 };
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
