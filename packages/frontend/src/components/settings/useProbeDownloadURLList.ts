import { computed, nextTick, onBeforeUnmount, ref, type Ref } from "vue";
import { DEFAULT_FILE_TEST_URLS, reorderFileTestURLs, type SettingsForm } from "../../lib/config/settingsForm";
import { isImeComposing } from "../../lib/app/ime";
import { L } from "../../lib/i18n";
import { downloadURLHintLabel, isValidHTTPProbeURL } from "./probeDownloadURLs";

export function useProbeDownloadURLList(props: { settings: SettingsForm }, urlListRef: Ref<HTMLUListElement | null>) {
  const newDownloadURLDraft = ref("");
  const newDownloadURLError = ref("");
  const draggingIndex = ref<number | null>(null);
  const isDraggingActive = ref(false);
  const dragPreviewList = ref<string[] | null>(null);
  const draggedURL = ref("");
  const dragGhostRect = ref<{ left: number; width: number } | null>(null);
  const dragGhostTop = ref(0);
  const isReorderingTransition = ref(false);
  let dragStartY = 0;
  let dragGhostPointerOffsetY = 0;
  let activePointerId: number | null = null;
  let activePointerTarget: HTMLElement | null = null;
  let didReorderDuringDrag = false;
  let reorderUnlockTimer: number | undefined;
  const flipCleanupTimers = new WeakMap<HTMLElement, number>();

  const committedDownloadURLList = computed(() => {
    const merged: string[] = [];
    const seen = new Set<string>();
    const active = props.settings.probeURL.trim();
    if (active && isValidHTTPProbeURL(active)) {
      seen.add(active);
      merged.push(active);
    }
    for (const item of props.settings.probeDownloadURLs) {
      const trimmed = item.trim();
      if (!trimmed || seen.has(trimmed)) continue;
      seen.add(trimmed);
      merged.push(trimmed);
    }
    if (merged.length === 0) {
      merged.push(...DEFAULT_FILE_TEST_URLS);
    }
    return merged;
  });

  const downloadURLList = computed(() => dragPreviewList.value ?? committedDownloadURLList.value);

  const hasMissingDefaultDownloadURL = computed(() => DEFAULT_FILE_TEST_URLS.some((item) => !downloadURLList.value.includes(item)));

  function emitListChange() {
    urlListRef.value?.dispatchEvent(new Event("change", { bubbles: true }));
  }

  function measureRowTops(): Map<string, number> {
    const tops = new Map<string, number>();
    const listEl = urlListRef.value;
    if (!listEl) return tops;
    for (const child of Array.from(listEl.children) as HTMLElement[]) {
      const url = child.dataset.url;
      if (url) {
        tops.set(url, child.getBoundingClientRect().top);
      }
    }
    return tops;
  }

  function clearFlipStyles(child: HTMLElement) {
    const timer = flipCleanupTimers.get(child);
    if (timer !== undefined) {
      window.clearTimeout(timer);
      flipCleanupTimers.delete(child);
    }
    child.style.transition = "";
    child.style.transform = "";
    child.style.pointerEvents = "";
  }

  function animateListFLIP(prevTops: Map<string, number>, skipURL?: string) {
    if (prevTops.size === 0) return;
    if (typeof window !== "undefined" && window.matchMedia?.("(prefers-reduced-motion: reduce)").matches) {
      return;
    }
    const listEl = urlListRef.value;
    if (!listEl) return;
    const animated: HTMLElement[] = [];
    for (const child of Array.from(listEl.children) as HTMLElement[]) {
      const url = child.dataset.url;
      if (!url || url === skipURL) continue;
      const prevTop = prevTops.get(url);
      if (prevTop === undefined) continue;
      clearFlipStyles(child);
      const nextTop = child.getBoundingClientRect().top;
      const deltaY = prevTop - nextTop;
      if (Math.abs(deltaY) < 1) continue;
      child.style.transition = "none";
      child.style.transform = `translate3d(0, ${deltaY}px, 0)`;
      child.style.pointerEvents = "none";
      animated.push(child);
    }
    if (animated.length === 0) return;
    void listEl.offsetHeight;
    requestAnimationFrame(() => {
      for (const child of animated) {
        child.style.transition = "transform 180ms cubic-bezier(0.22, 1, 0.36, 1)";
        child.style.transform = "translate3d(0, 0, 0)";
        const cleanup = () => {
          clearFlipStyles(child);
          child.removeEventListener("transitionend", cleanup);
        };
        child.addEventListener("transitionend", cleanup, { once: true });
        flipCleanupTimers.set(child, window.setTimeout(cleanup, 220));
      }
    });
  }

  function lockReorderingBriefly() {
    if (reorderUnlockTimer !== undefined) {
      window.clearTimeout(reorderUnlockTimer);
    }
    isReorderingTransition.value = true;
    reorderUnlockTimer = window.setTimeout(() => {
      isReorderingTransition.value = false;
      reorderUnlockTimer = undefined;
    }, 190);
  }

  function syncPrimaryURLIntoList() {
    const active = props.settings.probeURL.trim();
    if (!active || !isValidHTTPProbeURL(active)) return;
    props.settings.probeURL = active;
    const currentCommitted = committedDownloadURLList.value;
    const next = [active, ...currentCommitted.filter((item) => item !== active)];
    const current = props.settings.probeDownloadURLs.map((item) => item.trim()).filter(Boolean);
    if (next.length !== current.length || next.some((item, idx) => item !== current[idx])) {
      const prevTops = measureRowTops();
      props.settings.probeDownloadURLs = next;
      void nextTick(() => animateListFLIP(prevTops));
    }
  }

  function selectPrimaryDownloadURL(url: string, event?: MouseEvent) {
    if (isReorderingTransition.value || isDraggingActive.value) return;
    const trimmed = url.trim();
    if (!trimmed || props.settings.probeURL.trim() === trimmed) return;
    if (event?.currentTarget instanceof HTMLButtonElement) {
      event.currentTarget.blur();
    }
    const prevTops = measureRowTops();
    const current = committedDownloadURLList.value;
    lockReorderingBriefly();
    props.settings.probeURL = trimmed;
    props.settings.probeDownloadURLs = [trimmed, ...current.filter((item) => item !== trimmed)];
    void nextTick(() => animateListFLIP(prevTops));
  }

  function addDownloadURL() {
    const candidate = newDownloadURLDraft.value.trim();
    if (!candidate) {
      newDownloadURLError.value = "";
      return;
    }
    if (!isValidHTTPProbeURL(candidate)) {
      newDownloadURLError.value = L("请输入以 https:// 或 http:// 开头的有效测速地址。", "Enter a valid URL starting with https:// or http://.");
      return;
    }
    if (committedDownloadURLList.value.includes(candidate)) {
      newDownloadURLError.value = L("该测速地址已在列表中。", "This speedtest URL is already in the list.");
      return;
    }
    props.settings.probeDownloadURLs = [...committedDownloadURLList.value, candidate];
    newDownloadURLDraft.value = "";
    newDownloadURLError.value = "";
    emitListChange();
  }

  function handleNewDownloadURLEnter(event: KeyboardEvent) {
    if (isImeComposing(event)) return;
    event.preventDefault();
    addDownloadURL();
  }

  function removeDownloadURL(url: string) {
    const current = committedDownloadURLList.value;
    if (current.length <= 1) return;
    const next = current.filter((item) => item !== url);
    props.settings.probeDownloadURLs = next;
    if (props.settings.probeURL.trim() === url && next.length > 0) {
      props.settings.probeURL = next[0];
    }
  }

  function restoreDefaultDownloadURLs() {
    const merged = [...committedDownloadURLList.value];
    for (const builtin of DEFAULT_FILE_TEST_URLS) {
      if (!merged.includes(builtin)) {
        merged.push(builtin);
      }
    }
    props.settings.probeDownloadURLs = merged;
  }

  function reorderDownloadURL(fromIndex: number, toIndex: number, notifyChange = false) {
    const current = committedDownloadURLList.value;
    if (fromIndex === toIndex || fromIndex < 0 || toIndex < 0 || fromIndex >= current.length || toIndex >= current.length) {
      return;
    }
    const prevTops = measureRowTops();
    const next = reorderFileTestURLs(current, fromIndex, toIndex);
    props.settings.probeDownloadURLs = next;
    if ((fromIndex === 0 || toIndex === 0) && next[0]) {
      props.settings.probeURL = next[0];
    }
    void nextTick(() => animateListFLIP(prevTops));
    if (notifyChange) {
      emitListChange();
    }
  }

  function reorderDownloadURLByOffset(url: string, offset: number, notifyChange = false) {
    const current = committedDownloadURLList.value;
    const fromIndex = current.indexOf(url);
    if (fromIndex < 0) return;
    reorderDownloadURL(fromIndex, fromIndex + offset, notifyChange);
  }

  function resolveDropTargetIndex(clientY: number, currentIndex: number): number {
    const listEl = urlListRef.value;
    if (!listEl) return currentIndex;
    const pointerY = clientY - listEl.getBoundingClientRect().top;
    const rows = Array.from(listEl.children) as HTMLElement[];
    for (let i = 0; i < currentIndex; i += 1) {
      const row = rows[i];
      if (pointerY < row.offsetTop + row.offsetHeight / 2) {
        return i;
      }
    }
    for (let i = rows.length - 1; i > currentIndex; i -= 1) {
      const row = rows[i];
      if (pointerY > row.offsetTop + row.offsetHeight / 2) {
        return i;
      }
    }
    return currentIndex;
  }

  function stopPointerDrag() {
    window.removeEventListener("pointermove", handlePointerMove);
    window.removeEventListener("pointerup", stopPointerDrag);
    window.removeEventListener("pointercancel", stopPointerDrag);
    if (activePointerTarget && activePointerId !== null) {
      try {
        if (activePointerTarget.hasPointerCapture?.(activePointerId)) {
          activePointerTarget.releasePointerCapture(activePointerId);
        }
      } catch {
        // Ignore pointer capture release errors on detached elements.
      }
    }
    activePointerTarget = null;
    const reordered = didReorderDuringDrag;
    const finalPreview = dragPreviewList.value;
    didReorderDuringDrag = false;
    draggingIndex.value = null;
    isDraggingActive.value = false;
    dragPreviewList.value = null;
    draggedURL.value = "";
    dragGhostRect.value = null;
    activePointerId = null;
    if (reordered && finalPreview && finalPreview.length > 0) {
      props.settings.probeDownloadURLs = finalPreview;
      if (finalPreview[0] && finalPreview[0] !== props.settings.probeURL.trim()) {
        props.settings.probeURL = finalPreview[0];
      }
      emitListChange();
    }
  }

  function handlePointerMove(event: PointerEvent) {
    if (activePointerId !== null && event.pointerId !== activePointerId) return;
    const currentIdx = draggingIndex.value;
    if (currentIdx === null) return;
    if (!isDraggingActive.value) {
      if (Math.abs(event.clientY - dragStartY) < 4) return;
      const listEl = urlListRef.value;
      const rowEl = listEl?.children[currentIdx] as HTMLElement | undefined;
      if (rowEl) {
        clearFlipStyles(rowEl);
        const rect = rowEl.getBoundingClientRect();
        dragGhostRect.value = { left: rect.left, width: rect.width };
        dragGhostPointerOffsetY = dragStartY - rect.top;
      } else {
        dragGhostPointerOffsetY = 24;
      }
      dragPreviewList.value = [...committedDownloadURLList.value];
      draggedURL.value = committedDownloadURLList.value[currentIdx] ?? "";
      isDraggingActive.value = true;
    }
    event.preventDefault();
    dragGhostTop.value = event.clientY - dragGhostPointerOffsetY;
    const preview = dragPreviewList.value;
    if (!preview) return;
    const targetIdx = resolveDropTargetIndex(event.clientY, currentIdx);
    if (targetIdx !== currentIdx) {
      const prevTops = measureRowTops();
      const skipURL = draggedURL.value;
      dragPreviewList.value = reorderFileTestURLs(preview, currentIdx, targetIdx);
      draggingIndex.value = targetIdx;
      didReorderDuringDrag = true;
      void nextTick(() => animateListFLIP(prevTops, skipURL));
    }
  }

  function startPointerDrag(url: string, event: PointerEvent, fromHandle: boolean) {
    const index = committedDownloadURLList.value.indexOf(url);
    if (index < 0 || committedDownloadURLList.value.length <= 1) return;
    if (event.button !== 0 && event.pointerType === "mouse") return;
    if (!fromHandle) {
      if (event.pointerType !== "mouse") return;
      const target = event.target as HTMLElement | null;
      if (target?.closest("button, input, a, select, textarea")) return;
    }
    stopPointerDrag();
    draggingIndex.value = index;
    isDraggingActive.value = false;
    didReorderDuringDrag = false;
    dragStartY = event.clientY;
    activePointerId = event.pointerId;
    activePointerTarget = event.currentTarget instanceof HTMLElement ? event.currentTarget : null;
    try {
      activePointerTarget?.setPointerCapture?.(event.pointerId);
    } catch {
      // Ignore pointer capture failures on synthetic or unsupported pointer events.
    }
    window.addEventListener("pointermove", handlePointerMove, { passive: false });
    window.addEventListener("pointerup", stopPointerDrag);
    window.addEventListener("pointercancel", stopPointerDrag);
  }

  onBeforeUnmount(() => {
    stopPointerDrag();
    if (reorderUnlockTimer !== undefined) {
      window.clearTimeout(reorderUnlockTimer);
      reorderUnlockTimer = undefined;
    }
  });

  return {
    addDownloadURL,
    downloadURLHintLabel,
    downloadURLList,
    dragGhostRect,
    dragGhostTop,
    draggedURL,
    draggingIndex,
    handleNewDownloadURLEnter,
    hasMissingDefaultDownloadURL,
    isDraggingActive,
    isReorderingTransition,
    newDownloadURLDraft,
    newDownloadURLError,
    removeDownloadURL,
    reorderDownloadURLByOffset,
    restoreDefaultDownloadURLs,
    selectPrimaryDownloadURL,
    startPointerDrag,
    syncPrimaryURLIntoList,
    urlListRef,
  };
}
