import { ref } from "vue";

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
    viewportHeight?: number;
    viewportWidth?: number;
  } = {},
): PopoverLayout {
  const viewportWidth = options.viewportWidth ?? (typeof window !== "undefined" ? window.innerWidth : 1280);
  const rawViewportHeight = options.viewportHeight ?? (typeof window !== "undefined" ? window.innerHeight : 720);
  // 移动端底栏（theme-nav）存在时扣除底栏高度，避免浮层被导航栏盖住。
  const navEl = typeof document !== "undefined" ? document.querySelector<HTMLElement>("nav.theme-nav") : null;
  const navTop = navEl && navEl.offsetHeight > 0 ? navEl.getBoundingClientRect().top : rawViewportHeight;
  const bottomLimit = Math.min(rawViewportHeight, navTop) - VIEWPORT_MARGIN;
  const topLimit = VIEWPORT_MARGIN;

  const minWidth = options.matchAnchorWidth ? Math.max(anchorRect.width, panelWidth) : panelWidth;
  const effectiveWidth = Math.min(minWidth, Math.max(120, viewportWidth - VIEWPORT_MARGIN * 2));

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
  const maxLeft = Math.max(VIEWPORT_MARGIN, viewportWidth - effectiveWidth - VIEWPORT_MARGIN);
  const left = Math.min(Math.max(VIEWPORT_MARGIN, rawLeft), maxLeft);

  return {
    left: Math.round(left),
    maxHeight: Math.floor(availableHeight),
    minWidth: Math.round(minWidth),
    placement,
    top: Math.round(top),
  };
}
