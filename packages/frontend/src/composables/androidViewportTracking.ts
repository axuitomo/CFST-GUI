// Android/iOS WebView 视口、键盘遮挡与文本控件聚焦补偿。
import { computeAndroidViewportState, computeVisibleViewportBounds, shouldScrollFocusedControl, type AndroidViewportBaseline, type AndroidViewportState } from "../lib/app/androidViewport";

const VIEWPORT_SETTLE_DELAY_MS = 80;
const FOCUS_SETTLE_FALLBACK_MS = 180;
const TEXTAREA_ACTION_BUFFER_PX = 56;

export interface AndroidViewportTrackingDeps {
  isAndroidApp: () => boolean;
  isIOSApp?: () => boolean;
}

export function createAndroidViewportTracker(deps: AndroidViewportTrackingDeps) {
  let androidViewportFrame: number | undefined;
  let focusScrollTimer: number | undefined;
  let focusScrollFallbackTimer: number | undefined;
  let androidViewportState: AndroidViewportState | null = null;
  let androidViewportBaseline: AndroidViewportBaseline = { height: 0, width: 0 };
  let pendingFocusTarget: HTMLElement | null = null;

  function isMobileNativeApp() {
    return deps.isAndroidApp() || Boolean(deps.isIOSApp?.());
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

  function handleAndroidGestureCancel() {
    pendingFocusTarget = null;
    clearFocusScrollTimers();
    scheduleAndroidViewportState();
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

  function resetAndroidViewportTracking() {
    if (androidViewportFrame !== undefined) {
      window.cancelAnimationFrame(androidViewportFrame);
      androidViewportFrame = undefined;
    }
    clearFocusScrollTimers();
    pendingFocusTarget = null;
    androidViewportState = null;
    androidViewportBaseline = { height: 0, width: 0 };
  }

  return {
    applyAndroidViewportState,
    handleAndroidControlBlur,
    handleAndroidControlFocus,
    handleAndroidGestureCancel,
    handleAndroidTextareaInput,
    handleAndroidViewportResize,
    handleAndroidVisibilityChange,
    handleAndroidWindowBlur,
    resetAndroidViewportTracking,
    scheduleAndroidViewportState,
  };
}
