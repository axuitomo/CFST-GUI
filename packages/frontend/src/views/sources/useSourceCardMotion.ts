import { ref, type Ref } from "vue";

export function useSourceCardMotion(state: { sectionRef: Ref<HTMLElement | null>; leavingSourceIds: Ref<Set<string>>; pendingScrollSourceId: Ref<string | null> }) {
  const { sectionRef, leavingSourceIds, pendingScrollSourceId } = state;
  const collapseCushionPx = ref(0);
  let collapseCushionTimer: ReturnType<typeof setTimeout> | undefined;
  let pendingCollapseAnchor: {
    beforeScrollTop: number;
    beforeTop: number;
    scrollParent: HTMLElement;
    sourceId: string;
    wasNearBottom: boolean;
  } | null = null;

  function clearCollapseCushion() {
    if (collapseCushionTimer !== undefined) {
      clearTimeout(collapseCushionTimer);
      collapseCushionTimer = undefined;
    }
    collapseCushionPx.value = 0;
  }

  function findSourceCardElement(sourceId: string): HTMLElement | null {
    const container = sectionRef.value;
    if (!container) {
      return null;
    }
    return Array.from(container.querySelectorAll<HTMLElement>("[data-source-id]")).find((el) => el.dataset.sourceId === sourceId) || null;
  }

  function captureCollapseAnchor(sourceId: string) {
    const cardEl = findSourceCardElement(sourceId);
    const scrollParent = cardEl?.closest<HTMLElement>(".mobile-main, .desktop-content-scroll") || null;
    if (!cardEl || !scrollParent || scrollParent.scrollTop <= 0) {
      pendingCollapseAnchor = null;
      return;
    }
    const beforeTop = cardEl.getBoundingClientRect().top;
    const beforeScrollTop = scrollParent.scrollTop;
    const wasNearBottom = scrollParent.scrollHeight - (scrollParent.scrollTop + scrollParent.clientHeight) < 120;
    pendingCollapseAnchor = {
      beforeScrollTop,
      beforeTop,
      scrollParent,
      sourceId,
      wasNearBottom,
    };
  }

  function applyCollapseAnchor() {
    const anchor = pendingCollapseAnchor;
    if (!anchor) {
      return;
    }
    const cardEl = findSourceCardElement(anchor.sourceId);
    if (!cardEl) {
      pendingCollapseAnchor = null;
      return;
    }
    const afterTop = cardEl.getBoundingClientRect().top;
    const drift = afterTop - anchor.beforeTop;
    if (drift > 2) {
      const targetScroll = Math.max(0, anchor.scrollParent.scrollTop + drift);
      const maxScroll = Math.max(0, anchor.scrollParent.scrollHeight - anchor.scrollParent.clientHeight);
      if (targetScroll <= maxScroll) {
        anchor.scrollParent.scrollTop = targetScroll;
      } else if (anchor.wasNearBottom) {
        const cushion = Math.min(480, Math.round(drift));
        collapseCushionPx.value = Math.max(collapseCushionPx.value, cushion);
        if (collapseCushionTimer !== undefined) {
          clearTimeout(collapseCushionTimer);
        }
        collapseCushionTimer = setTimeout(() => {
          clearCollapseCushion();
        }, 1800);
      }
    }
    if (!leavingSourceIds.value.has(anchor.sourceId)) {
      pendingCollapseAnchor = null;
    }
  }

  function hasPendingCollapseAnchorFor(sourceId: string) {
    return pendingCollapseAnchor?.sourceId === sourceId;
  }

  function isSourceBodyLeaving(sourceId: string) {
    return leavingSourceIds.value.has(sourceId);
  }

  function handleRevealBeforeLeave(el: Element) {
    if (!(el instanceof HTMLElement)) {
      return;
    }
    const height = el.getBoundingClientRect().height;
    el.style.height = `${height}px`;
  }

  function handleRevealLeave(el: Element) {
    if (!(el instanceof HTMLElement)) {
      return;
    }
    void el.offsetHeight;
    window.requestAnimationFrame(() => {
      el.style.height = "";
    });
  }

  function handleRevealAfterLeave(el: Element) {
    if (el instanceof HTMLElement) {
      el.style.height = "";
    }
  }

  function handleSourceBodyBeforeLeave(sourceId: string, el: Element) {
    handleRevealBeforeLeave(el);
    markSourceBodyLeaving(sourceId, true);
  }

  function handleSourceBodyAfterLeave(sourceId: string, el: Element) {
    handleRevealAfterLeave(el);
    markSourceBodyLeaving(sourceId, false);
  }

  function handleSourceBodyLeaveCancelled(sourceId: string, el: Element) {
    handleRevealAfterLeave(el);
    markSourceBodyLeaving(sourceId, false);
  }

  function markSourceBodyLeaving(sourceId: string, leaving: boolean) {
    const next = new Set(leavingSourceIds.value);
    if (leaving) {
      next.add(sourceId);
    } else {
      next.delete(sourceId);
    }
    leavingSourceIds.value = next;
    if (!leaving) {
      if (pendingCollapseAnchor?.sourceId === sourceId) {
        applyCollapseAnchor();
        pendingCollapseAnchor = null;
      }
      if (next.size === 0 && pendingScrollSourceId.value) {
        scrollSourceCardIntoView(pendingScrollSourceId.value);
        pendingScrollSourceId.value = null;
      }
    }
  }

  function scrollSourceCardIntoView(sourceId: string) {
    const target = findSourceCardElement(sourceId);
    if (!target) {
      return;
    }
    const scrollParent = target.closest(".mobile-main, .desktop-content-scroll") as HTMLElement | null;
    const availableHeight = scrollParent ? scrollParent.clientHeight : window.innerHeight;
    const block: ScrollLogicalPosition = target.offsetHeight > availableHeight - 128 ? "start" : "nearest";
    const behavior: ScrollBehavior = window.matchMedia?.("(prefers-reduced-motion: reduce)").matches ? "auto" : "smooth";
    target.scrollIntoView({ behavior, block });
  }

  function handleSourceBodyAfterEnter(sourceId: string) {
    if (pendingScrollSourceId.value === sourceId) {
      scrollSourceCardIntoView(sourceId);
      pendingScrollSourceId.value = null;
    }
  }

  function handleWindowScroll(event: Event) {
    const target = event.target;
    if (collapseCushionPx.value > 0 && target instanceof Element && target.matches(".mobile-main, .desktop-content-scroll")) {
      clearCollapseCushion();
    }
  }

  return {
    applyCollapseAnchor,
    captureCollapseAnchor,
    clearCollapseCushion,
    collapseCushionPx,
    handleRevealAfterLeave,
    handleRevealBeforeLeave,
    handleRevealLeave,
    handleSourceBodyAfterEnter,
    handleSourceBodyAfterLeave,
    handleSourceBodyBeforeLeave,
    handleSourceBodyLeaveCancelled,
    handleWindowScroll,
    hasPendingCollapseAnchorFor,
    isSourceBodyLeaving,
    markSourceBodyLeaving,
    scrollSourceCardIntoView,
  };
}
