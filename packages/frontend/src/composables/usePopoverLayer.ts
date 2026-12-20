import { ref } from "vue";
import { computeVisibleViewportBounds } from "../lib/app/androidViewport";

const activePopoverId = ref<string | null>(null);
let popoverSeed = 0;

export function nextPopoverId(prefix = "popover"): string {
  popoverSeed += 1;
  return `${prefix}-${popoverSeed}`;
}

export function getActivePopoverId() {
  return activePopoverId;
}

export function openPopover(id: string) {
  activePopoverId.value = id;
}

export function closePopover(id?: string) {
  if (!id || activePopoverId.value === id) {
    activePopoverId.value = null;
  }
}

export function togglePopover(id: string) {
  activePopoverId.value = activePopoverId.value === id ? null : id;
}

export interface PopoverLayout {
  left: number;
  maxHeight: number;
  minWidth: number;
  placement: "bottom" | "top";
  top: number;
}
export interface SafeAreaInsets {
  bottom: number;
  left: number;
  right: number;
  top: number;
}

function readCssPx(name: string): number {
  if (typeof document === "undefined") {
    return 0;
  }
  const value = Number.parseFloat(document.documentElement.style.getPropertyValue(name));
  return Number.isFinite(value) && value > 0 ? value : 0;
}

export function readNativeSafeAreaInsets(): SafeAreaInsets {
  return {
    bottom: readCssPx("--cfst-native-safe-bottom"),
    left: readCssPx("--cfst-native-safe-left"),
    right: readCssPx("--cfst-native-safe-right"),
    top: readCssPx("--cfst-native-safe-top"),
  };
}

const VIEWPORT_MARGIN = 8;
const POPOVER_GAP = 6;

export function computePopoverLayout(
  anchorRect: DOMRect,
  panelWidth: number,
  panelHeight: number,
  options: {
    align?: "end" | "start";
    matchAnchorWidth?: boolean;
    preferredPlacement?: "bottom" | "top";
    safeArea?: Partial<SafeAreaInsets>;
    viewportHeight?: number;
    viewportTop?: number;
    viewportWidth?: number;
  } = {},
): PopoverLayout {
  const visualViewport = typeof window !== "undefined" ? window.visualViewport : null;
  const visibleViewport = computeVisibleViewportBounds({
    innerHeight: typeof window !== "undefined" ? window.innerHeight : 720,
    visualHeight: visualViewport?.height ?? 0,
    visualTop: visualViewport?.offsetTop ?? 0,
  });
  const viewportWidth = options.viewportWidth ?? (typeof window !== "undefined" ? window.innerWidth : 1280);
  const rawViewportHeight = options.viewportHeight ?? visibleViewport.bottom;
  const viewportTop = options.viewportTop ?? (options.viewportHeight !== undefined ? 0 : visibleViewport.top);
  const keyboardInset = options.viewportHeight === undefined && typeof window !== "undefined" ? readCssPx("--cfst-keyboard-inset") : 0;
  const viewportBottom = options.viewportHeight !== undefined || typeof window === "undefined" ? rawViewportHeight : Math.min(rawViewportHeight, window.innerHeight - keyboardInset);
  const safeTop = Math.max(0, options.safeArea?.top ?? 0);
  const safeBottom = Math.max(0, options.safeArea?.bottom ?? 0);
  const safeLeft = Math.max(0, options.safeArea?.left ?? 0);
  const safeRight = Math.max(0, options.safeArea?.right ?? 0);
  const leftLimit = Math.max(VIEWPORT_MARGIN, safeLeft);
  const rightLimit = Math.max(VIEWPORT_MARGIN, safeRight);
  const topLimit = viewportTop + Math.max(VIEWPORT_MARGIN, safeTop);
  // 移动端底栏（theme-nav）存在时扣除底栏高度，避免浮层被导航栏盖住。
  const navEl = typeof document !== "undefined" ? document.querySelector<HTMLElement>("nav.theme-nav") : null;
  const navVisible = Boolean(navEl && navEl.offsetHeight > 0);
  const visualOccluded = options.viewportHeight === undefined && typeof window !== "undefined" && visibleViewport.bottom < window.innerHeight - 1;
  const bottomMargin = navVisible || keyboardInset > 0 || visualOccluded ? VIEWPORT_MARGIN : Math.max(VIEWPORT_MARGIN, safeBottom);
  const bottomLimit = Math.min(viewportBottom, navVisible ? navEl!.getBoundingClientRect().top : viewportBottom) - bottomMargin;

  const minWidth = options.matchAnchorWidth ? Math.max(anchorRect.width, panelWidth) : panelWidth;
  const effectiveWidth = Math.min(minWidth, Math.max(120, viewportWidth - leftLimit - rightLimit));

  const spaceBelow = Math.max(0, bottomLimit - (anchorRect.bottom + POPOVER_GAP));
  const spaceAbove = Math.max(0, anchorRect.top - POPOVER_GAP - topLimit);
  const preferred = options.preferredPlacement ?? "bottom";

  let placement: "bottom" | "top" = preferred;
  if (preferred === "bottom" && panelHeight > spaceBelow && spaceAbove > spaceBelow) {
    placement = "top";
  } else if (preferred === "top" && panelHeight > spaceAbove && spaceBelow > spaceAbove) {
    placement = "bottom";
  }

  const availableHeight = Math.max(120, placement === "bottom" ? spaceBelow : spaceAbove);
  const clampedHeight = Math.min(panelHeight, availableHeight);
  const top = placement === "bottom" ? anchorRect.bottom + POPOVER_GAP : Math.max(topLimit, anchorRect.top - POPOVER_GAP - clampedHeight);

  const rawLeft = options.align === "start" ? anchorRect.left : anchorRect.right - effectiveWidth;
  const maxLeft = Math.max(leftLimit, viewportWidth - rightLimit - effectiveWidth);
  const left = Math.min(Math.max(leftLimit, rawLeft), maxLeft);

  return {
    left: Math.round(left),
    maxHeight: Math.floor(availableHeight),
    minWidth: Math.round(minWidth),
    placement,
    top: Math.round(top),
  };
}
