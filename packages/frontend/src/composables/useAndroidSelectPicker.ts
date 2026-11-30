// Android select 仿真 + 视口键盘状态与按需聚焦补偿。
// Native insetHost 已统一处理系统栏与 IME 物理避让，此处不写入 pixel height，
// 仅同步 keyboardOpen 状态、按需将贴边/被遮挡的输入框滚入可视区，并在触摸/焦点打断时复位状态。
import { reactive } from "vue";
import { computeAndroidViewportState, shouldScrollFocusedControl, type AndroidViewportBaseline, type AndroidViewportState } from "../lib/app/androidViewport";

export interface AndroidSelectOption {
  disabled: boolean;
  label: string;
  selected: boolean;
  value: string;
}

const VIEWPORT_SETTLE_DELAY_MS = 80;
const FOCUS_SETTLE_FALLBACK_MS = 180;

export function useAndroidSelectPicker(deps: { isAndroidApp: () => boolean }) {
  const androidSelectPicker = reactive({
    open: false,
    options: [] as AndroidSelectOption[],
    title: "选择",
    value: "",
  });
  let androidViewportFrame: number | undefined;
  let focusScrollTimer: number | undefined;
  let focusScrollFallbackTimer: number | undefined;
  let androidViewportTrackingInstalled = false;
  let androidViewportState: AndroidViewportState | null = null;
  let androidViewportBaseline: AndroidViewportBaseline = { height: 0, width: 0 };
  let androidSelectElement: HTMLSelectElement | null = null;
  let activeSelectGesture = false;
  let pendingFocusTarget: HTMLElement | null = null;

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

  function applyAndroidViewportState() {
    if (typeof window === "undefined" || !deps.isAndroidApp()) {
      return;
    }
    const visualViewport = window.visualViewport;
    const nextState = computeAndroidViewportState(androidViewportBaseline, {
      editing: focusedTextControl() !== null,
      innerHeight: window.innerHeight,
      innerWidth: window.innerWidth,
      visualHeight: visualViewport?.height ?? 0,
      visualTop: visualViewport?.offsetTop ?? 0,
    });
    androidViewportBaseline = {
      height: nextState.baselineHeight,
      width: nextState.baselineWidth,
    };
    document.documentElement.dataset.cfstAndroid = "true";
    if (androidViewportState?.keyboardOpen !== nextState.keyboardOpen) {
      document.documentElement.dataset.cfstAndroidKeyboard = nextState.keyboardOpen ? "open" : "closed";
    }
    androidViewportState = nextState;
  }

  function runSettledFocusCompensation() {
    clearFocusScrollTimers();
    const target = pendingFocusTarget;
    pendingFocusTarget = null;
    if (!target || !target.isConnected || !deps.isAndroidApp()) {
      return;
    }
    if (typeof document === "undefined" || document.visibilityState === "hidden") {
      return;
    }
    if (focusedTextControl() !== target) {
      return;
    }
    applyAndroidViewportState();
    const targetRect = target.getBoundingClientRect();
    const scrollContainer = target.closest(".mobile-main");
    const containerRect = scrollContainer ? scrollContainer.getBoundingClientRect() : { top: 0, bottom: window.innerHeight };
    const visibleBounds = {
      top: Math.max(0, containerRect.top),
      bottom: Math.min(window.innerHeight, containerRect.bottom),
    };
    if (shouldScrollFocusedControl({ top: targetRect.top, bottom: targetRect.bottom }, visibleBounds)) {
      target.scrollIntoView({ behavior: "auto", block: "center", inline: "nearest" });
    }
  }

  function closeAndroidSelectPicker() {
    activeSelectGesture = false;
    androidSelectPicker.open = false;
    androidSelectPicker.options = [];
    androidSelectPicker.value = "";
    androidSelectElement = null;
  }

  function androidSelectTitle(selectElement: HTMLSelectElement) {
    const labelElement = selectElement.closest("label");
    const labelText = labelElement?.querySelector(".ui-label")?.textContent || "";
    return labelText.trim() || selectElement.getAttribute("aria-label") || selectElement.name || "选择";
  }

  function openAndroidSelectPicker(selectElement: HTMLSelectElement) {
    if (selectElement.disabled) {
      return;
    }
    androidSelectElement = selectElement;
    androidSelectPicker.title = androidSelectTitle(selectElement);
    androidSelectPicker.value = selectElement.value;
    androidSelectPicker.options = Array.from(selectElement.options).map((option) => ({
      disabled: option.disabled,
      label: option.label || option.textContent?.trim() || option.value,
      selected: option.selected,
      value: option.value,
    }));
    androidSelectPicker.open = true;
  }

  function handleAndroidSelectPointerDown(event: PointerEvent) {
    if (!deps.isAndroidApp()) {
      return;
    }
    const target = event.target;
    if (!(target instanceof Element)) {
      return;
    }
    const selectElement = target.closest("select");
    if (!(selectElement instanceof HTMLSelectElement)) {
      return;
    }
    event.preventDefault();
    event.stopPropagation();
    selectElement.blur();
    if (!selectElement.disabled) {
      activeSelectGesture = true;
    }
    openAndroidSelectPicker(selectElement);
  }

  function handleAndroidSelectClick(event: MouseEvent) {
    if (!deps.isAndroidApp()) {
      return;
    }
    activeSelectGesture = false;
    const target = event.target;
    if (!(target instanceof Element)) {
      return;
    }
    const selectElement = target.closest("select");
    if (!(selectElement instanceof HTMLSelectElement)) {
      return;
    }
    event.preventDefault();
    event.stopPropagation();
    openAndroidSelectPicker(selectElement);
  }

  function handleAndroidGestureEnd() {
    activeSelectGesture = false;
  }

  function handleAndroidGestureCancel() {
    const hadActiveGesture = activeSelectGesture;
    activeSelectGesture = false;
    pendingFocusTarget = null;
    clearFocusScrollTimers();
    if (hadActiveGesture) {
      closeAndroidSelectPicker();
    }
    scheduleAndroidViewportState();
  }

  function chooseAndroidSelectOption(option: AndroidSelectOption) {
    const selectElement = androidSelectElement;
    if (!selectElement || option.disabled) {
      return;
    }
    selectElement.value = option.value;
    selectElement.dispatchEvent(new Event("input", { bubbles: true }));
    selectElement.dispatchEvent(new Event("change", { bubbles: true }));
    closeAndroidSelectPicker();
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
    if (!target || !deps.isAndroidApp()) {
      pendingFocusTarget = null;
      clearFocusScrollTimers();
      return;
    }
    pendingFocusTarget = target;
    clearFocusScrollTimers();
    focusScrollFallbackTimer = window.setTimeout(runSettledFocusCompensation, FOCUS_SETTLE_FALLBACK_MS);
  }

  function handleAndroidControlBlur() {
    pendingFocusTarget = null;
    clearFocusScrollTimers();
    scheduleAndroidViewportState();
  }

  function handleAndroidWindowBlur() {
    activeSelectGesture = false;
    pendingFocusTarget = null;
    clearFocusScrollTimers();
  }

  function handleAndroidVisibilityChange() {
    if (document.visibilityState === "hidden") {
      activeSelectGesture = false;
      pendingFocusTarget = null;
      clearFocusScrollTimers();
      return;
    }
    scheduleAndroidViewportState();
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
    document.addEventListener("visibilitychange", handleAndroidVisibilityChange);
    document.addEventListener("pointerdown", handleAndroidSelectPointerDown, true);
    document.addEventListener("pointerup", handleAndroidGestureEnd, true);
    document.addEventListener("pointercancel", handleAndroidGestureCancel, true);
    document.addEventListener("touchend", handleAndroidGestureEnd, true);
    document.addEventListener("touchcancel", handleAndroidGestureCancel, true);
    document.addEventListener("click", handleAndroidSelectClick, true);
    document.addEventListener("keydown", handleAndroidSelectKeydown);
    window.visualViewport?.addEventListener("resize", handleAndroidViewportResize);
  }

  function uninstallAndroidViewportTracking() {
    if (!androidViewportTrackingInstalled || typeof window === "undefined") {
      return;
    }
    androidViewportTrackingInstalled = false;
    window.removeEventListener("resize", handleAndroidViewportResize);
    window.removeEventListener("focusin", handleAndroidControlFocus);
    window.removeEventListener("focusout", handleAndroidControlBlur);
    window.removeEventListener("focus", scheduleAndroidViewportState);
    window.removeEventListener("blur", handleAndroidWindowBlur);
    document.removeEventListener("visibilitychange", handleAndroidVisibilityChange);
    document.removeEventListener("pointerdown", handleAndroidSelectPointerDown, true);
    document.removeEventListener("pointerup", handleAndroidGestureEnd, true);
    document.removeEventListener("pointercancel", handleAndroidGestureCancel, true);
    document.removeEventListener("touchend", handleAndroidGestureEnd, true);
    document.removeEventListener("touchcancel", handleAndroidGestureCancel, true);
    document.removeEventListener("click", handleAndroidSelectClick, true);
    document.removeEventListener("keydown", handleAndroidSelectKeydown);
    window.visualViewport?.removeEventListener("resize", handleAndroidViewportResize);
    if (androidViewportFrame !== undefined) {
      window.cancelAnimationFrame(androidViewportFrame);
      androidViewportFrame = undefined;
    }
    clearFocusScrollTimers();
    pendingFocusTarget = null;
    activeSelectGesture = false;
    androidViewportState = null;
    androidViewportBaseline = { height: 0, width: 0 };
    delete document.documentElement.dataset.cfstAndroid;
    delete document.documentElement.dataset.cfstAndroidKeyboard;
    closeAndroidSelectPicker();
  }

  return {
    androidSelectPicker,
    chooseAndroidSelectOption,
    closeAndroidSelectPicker,
    installAndroidViewportTracking,
    uninstallAndroidViewportTracking,
  };
}
