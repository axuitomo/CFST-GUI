import { computed, nextTick, onBeforeUnmount, onMounted, ref, watch, type Ref } from "vue";
import { registerAndroidBackHandler } from "../../composables/useAndroidBackHandler";
import { closePopover, getActivePopoverId, nextPopoverId, openPopover } from "../../composables/usePopoverLayer";
import { duplicateSourceUrlIds } from "../../lib/sources/groups";
import { sourcePreviewButtonLabel, sourcePreviewSummary as sourcePreviewSummaryText } from "./helpers";
import type { PreviewState, SourceEntry, SourceProfileStore } from "./types";
import { useSourceCardMotion } from "./useSourceCardMotion";

type SourceCardsEmit = {
  (event: "preview-request", sourceId: string): void;
  (event: "remove", sourceId: string): void;
};

export function useSourceCards(
  props: {
    previewStates: Record<string, PreviewState | undefined>;
    requestStates: Record<string, string | undefined>;
    selectOverlayOpen?: boolean;
    sourceProfiles: SourceProfileStore;
    sources: SourceEntry[];
  },
  emit: SourceCardsEmit,
  editing: { touchedSourceIds: Ref<Set<string>>; pruneInlineSummaryCache: (knownIds: Set<string>) => void; markSourceTouched: (sourceId: string) => void },
  sectionRef: Ref<HTMLElement | null>,
) {
  // 输入源页每次进入都自动收起上次打开的输入组管理与设置面板；清理旧版持久化状态。
  try {
    if (typeof window !== "undefined") {
      window.localStorage.removeItem("cfst-source-group-expanded");
    }
  } catch {
    // Ignore storage failures so source editing remains available.
  }
  const sourceGroupExpanded = ref(false);
  const sourceProfilesExpanded = ref(false);
  const expandedSourceIds = ref(new Set<string>());
  const leavingSourceIds = ref(new Set<string>());
  const visiblePreviewSourceIds = ref(new Set<string>());
  const openMenuId = ref<string | null>(null);
  const openMenuAnchor = ref<HTMLElement | null>(null);
  const cardMenuPopoverId = nextPopoverId("source-card-menu");
  const activePopoverId = getActivePopoverId();
  const pendingScrollSourceId = ref<string | null>(null);
  const duplicateSourceIds = computed(() => duplicateSourceUrlIds(props.sources));
  const openMenuSource = computed(() => (openMenuId.value ? props.sources.find((source) => source.id === openMenuId.value) || null : null));
  let knownActiveProfileId = props.sourceProfiles.active_profile_id;
  let knownSourceIds = new Set(props.sources.map((source) => source.id));
  const motion = useSourceCardMotion({ sectionRef, leavingSourceIds, pendingScrollSourceId });

  watch(activePopoverId, (id) => {
    if (openMenuId.value && id !== cardMenuPopoverId) {
      openMenuId.value = null;
      openMenuAnchor.value = null;
    }
  });

  function sourcePreviewState(sourceId: string) {
    return props.previewStates[sourceId];
  }

  function sourceRequestState(sourceId: string) {
    return props.requestStates[sourceId] || "";
  }

  function isSourcePreviewVisible(sourceId: string) {
    return visiblePreviewSourceIds.value.has(sourceId);
  }

  function setSourcePreviewVisible(sourceId: string, visible: boolean) {
    const next = new Set(visiblePreviewSourceIds.value);
    if (visible) {
      next.add(sourceId);
    } else {
      next.delete(sourceId);
    }
    visiblePreviewSourceIds.value = next;
  }

  function previewButtonLabel(sourceId: string) {
    return sourcePreviewButtonLabel(sourceRequestState(sourceId), Boolean(sourcePreviewState(sourceId)), isSourcePreviewVisible(sourceId));
  }

  function sourcePreviewSummary(sourceId: string) {
    return sourcePreviewSummaryText(sourcePreviewState(sourceId));
  }

  function toggleSourcePreview(sourceId: string) {
    editing.markSourceTouched(sourceId);
    if (sourceRequestState(sourceId)) {
      return;
    }

    if (sourcePreviewState(sourceId)) {
      setSourcePreviewVisible(sourceId, !isSourcePreviewVisible(sourceId));
      return;
    }

    setSourcePreviewVisible(sourceId, true);
    emit("preview-request", sourceId);
  }

  function closeAllSourceMenus() {
    openMenuId.value = null;
    openMenuAnchor.value = null;
    closePopover(cardMenuPopoverId);
  }

  function toggleSourceMenu(sourceId: string, event: MouseEvent) {
    if (openMenuId.value === sourceId) {
      closeAllSourceMenus();
      return;
    }
    openMenuId.value = sourceId;
    openMenuAnchor.value = event.currentTarget instanceof HTMLElement ? event.currentTarget : null;
    openPopover(cardMenuPopoverId);
  }

  function toggleSourceGroupExpanded() {
    closeAllSourceMenus();
    sourceGroupExpanded.value = !sourceGroupExpanded.value;
  }

  function toggleSourceProfilesExpanded() {
    closeAllSourceMenus();
    sourceProfilesExpanded.value = !sourceProfilesExpanded.value;
  }

  function isSourceExpanded(sourceId: string) {
    return expandedSourceIds.value.has(sourceId);
  }

  function setSourceExpanded(sourceId: string, expanded: boolean) {
    closeAllSourceMenus();
    if (!expanded && expandedSourceIds.value.has(sourceId)) {
      motion.captureCollapseAnchor(sourceId);
    }
    const next = new Set(expandedSourceIds.value);
    if (expanded) {
      motion.clearCollapseCushion();
      next.add(sourceId);
    } else {
      next.delete(sourceId);
    }
    expandedSourceIds.value = next;
    if (!expanded && motion.hasPendingCollapseAnchorFor(sourceId)) {
      void nextTick().then(() => {
        if (motion.hasPendingCollapseAnchorFor(sourceId)) {
          motion.applyCollapseAnchor();
        }
      });
    }
  }

  function toggleSourceExpanded(sourceId: string) {
    setSourceExpanded(sourceId, !isSourceExpanded(sourceId));
  }

  function removeSource(sourceId: string) {
    closeAllSourceMenus();
    setSourceExpanded(sourceId, false);
    setSourcePreviewVisible(sourceId, false);
    emit("remove", sourceId);
  }

  function closeLastOpenDetails(): boolean {
    const container = sectionRef.value;
    if (!container) {
      return false;
    }
    const openDetails = Array.from(container.querySelectorAll<HTMLDetailsElement>("details[open]"));
    const target = openDetails[openDetails.length - 1];
    if (!target) {
      return false;
    }
    target.open = false;
    return true;
  }

  function handleSourcesAndroidBack(): boolean {
    if (openMenuId.value) {
      closeAllSourceMenus();
      return true;
    }
    if (closeLastOpenDetails()) {
      return true;
    }
    if (expandedSourceIds.value.size > 0) {
      const expandedList = [...expandedSourceIds.value];
      const lastId = expandedList[expandedList.length - 1];
      if (lastId) {
        setSourceExpanded(lastId, false);
        return true;
      }
    }
    if (visiblePreviewSourceIds.value.size > 0) {
      visiblePreviewSourceIds.value = new Set();
      return true;
    }
    if (sourceGroupExpanded.value) {
      sourceGroupExpanded.value = false;
      return true;
    }
    if (sourceProfilesExpanded.value) {
      sourceProfilesExpanded.value = false;
      return true;
    }
    return false;
  }

  let unregisterAndroidBack: (() => void) | null = null;

  onMounted(() => {
    window.addEventListener("scroll", motion.handleWindowScroll, true);
    unregisterAndroidBack = registerAndroidBackHandler("sources", handleSourcesAndroidBack);
  });

  onBeforeUnmount(() => {
    unregisterAndroidBack?.();
    unregisterAndroidBack = null;
    motion.clearCollapseCushion();
    closeAllSourceMenus();
    window.removeEventListener("scroll", motion.handleWindowScroll, true);
  });

  watch(
    () => props.selectOverlayOpen,
    (open) => {
      if (open) {
        closeAllSourceMenus();
      }
    },
  );

  watch([() => props.sourceProfiles.active_profile_id, () => props.sources.map((source) => source.id)], async ([activeProfileId, sourceIds]) => {
    const profileSwitched = activeProfileId !== knownActiveProfileId;
    knownActiveProfileId = activeProfileId;
    const nextKnownSourceIds = new Set(sourceIds);
    const nextExpandedSourceIds = new Set(expandedSourceIds.value);
    const addedSourceIds = sourceIds.filter((sourceId) => !knownSourceIds.has(sourceId));
    let newlyAddedId: string | null = null;

    if (!profileSwitched && addedSourceIds.length === 1 && sourceIds.length > knownSourceIds.size) {
      newlyAddedId = addedSourceIds[0];
      nextExpandedSourceIds.add(newlyAddedId);
      pendingScrollSourceId.value = newlyAddedId;
      closeAllSourceMenus();
    }

    for (const sourceId of nextExpandedSourceIds) {
      if (!nextKnownSourceIds.has(sourceId)) {
        nextExpandedSourceIds.delete(sourceId);
      }
    }

    const nextLeavingSourceIds = new Set(leavingSourceIds.value);
    for (const sourceId of nextLeavingSourceIds) {
      if (!nextKnownSourceIds.has(sourceId)) {
        nextLeavingSourceIds.delete(sourceId);
      }
    }

    const nextVisiblePreviewSourceIds = new Set(visiblePreviewSourceIds.value);
    for (const sourceId of nextVisiblePreviewSourceIds) {
      if (!nextKnownSourceIds.has(sourceId)) {
        nextVisiblePreviewSourceIds.delete(sourceId);
      }
    }

    const nextTouchedSourceIds = new Set(editing.touchedSourceIds.value);
    for (const sourceId of nextTouchedSourceIds) {
      if (!nextKnownSourceIds.has(sourceId)) {
        nextTouchedSourceIds.delete(sourceId);
      }
    }

    editing.pruneInlineSummaryCache(nextKnownSourceIds);

    if (openMenuId.value && !nextKnownSourceIds.has(openMenuId.value)) {
      closeAllSourceMenus();
    }

    knownSourceIds = nextKnownSourceIds;
    expandedSourceIds.value = nextExpandedSourceIds;
    leavingSourceIds.value = nextLeavingSourceIds;
    visiblePreviewSourceIds.value = nextVisiblePreviewSourceIds;
    editing.touchedSourceIds.value = nextTouchedSourceIds;

    if (newlyAddedId) {
      await nextTick();
      motion.scrollSourceCardIntoView(newlyAddedId);
      if (leavingSourceIds.value.size === 0) {
        pendingScrollSourceId.value = null;
      }
    }
  });

  return {
    cardMenuPopoverId,
    clearCollapseCushion: motion.clearCollapseCushion,
    closeAllSourceMenus,
    collapseCushionPx: motion.collapseCushionPx,
    duplicateSourceIds,
    handleRevealAfterLeave: motion.handleRevealAfterLeave,
    handleRevealBeforeLeave: motion.handleRevealBeforeLeave,
    handleRevealLeave: motion.handleRevealLeave,
    handleSourceBodyAfterEnter: motion.handleSourceBodyAfterEnter,
    handleSourceBodyAfterLeave: motion.handleSourceBodyAfterLeave,
    handleSourceBodyBeforeLeave: motion.handleSourceBodyBeforeLeave,
    handleSourceBodyLeaveCancelled: motion.handleSourceBodyLeaveCancelled,
    isSourceBodyLeaving: motion.isSourceBodyLeaving,
    isSourceExpanded,
    isSourcePreviewVisible,
    markSourceBodyLeaving: motion.markSourceBodyLeaving,
    openMenuAnchor,
    openMenuId,
    openMenuSource,
    previewButtonLabel,
    removeSource,
    sourceGroupExpanded,
    sourceProfilesExpanded,
    sourcePreviewState,
    sourcePreviewSummary,
    sourceRequestState,
    toggleSourceExpanded,
    toggleSourceGroupExpanded,
    toggleSourceMenu,
    toggleSourceProfilesExpanded,
    toggleSourcePreview,
  };
}
