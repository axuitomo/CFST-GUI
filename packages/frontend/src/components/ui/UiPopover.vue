<script setup vapor lang="ts">
import { computed, nextTick, onBeforeUnmount, onMounted, ref, watch } from "vue";
import { registerAndroidGlobalLayer } from "../../composables/useAndroidBackHandler";
import { closePopover, computePopoverLayout, getActivePopoverId, readNativeSafeAreaInsets, type PopoverLayout } from "../../composables/usePopoverLayer";
import { isImeComposing } from "../../lib/app/ime";

const props = withDefaults(
  defineProps<{
    align?: "end" | "start";
    anchorEl: HTMLElement | null;
    matchAnchorWidth?: boolean;
    minWidth?: number;
    open: boolean;
    popoverId: string;
    preferredPlacement?: "bottom" | "top";
    role?: string;
    ariaLabel?: string;
  }>(),
  {
    align: "end",
    ariaLabel: undefined,
    matchAnchorWidth: false,
    minWidth: 160,
    preferredPlacement: "bottom",
    role: "menu",
  },
);

const emit = defineEmits<{
  (event: "close"): void;
}>();

const panelRef = ref<HTMLElement | null>(null);
const layout = ref<PopoverLayout>({
  left: -9999,
  maxHeight: 320,
  minWidth: props.minWidth,
  placement: "bottom",
  top: -9999,
});
const positioned = ref(false);
const activePopoverId = getActivePopoverId();
let resizeObserver: ResizeObserver | null = null;
let rafId: number | undefined;
let unregisterAndroidBack: (() => void) | null = null;
let anchorTopAtOpen = 0;
let anchorLeftAtOpen = 0;

const panelStyle = computed(() => ({
  left: `${layout.value.left}px`,
  maxHeight: `${layout.value.maxHeight}px`,
  minWidth: `${layout.value.minWidth}px`,
  top: `${layout.value.top}px`,
  visibility: positioned.value ? ("visible" as const) : ("hidden" as const),
}));

function updatePosition() {
  if (!props.open || !props.anchorEl || !panelRef.value) {
    return;
  }
  const anchorRect = props.anchorEl.getBoundingClientRect();
  if (anchorRect.width === 0 && anchorRect.height === 0) {
    return;
  }
  anchorTopAtOpen = anchorRect.top;
  anchorLeftAtOpen = anchorRect.left;
  const panelRect = panelRef.value.getBoundingClientRect();
  const measuredWidth = Math.max(props.minWidth, panelRect.width || props.minWidth);
  const measuredHeight = Math.max(40, panelRef.value.scrollHeight || panelRect.height || 160);
  layout.value = computePopoverLayout(anchorRect, measuredWidth, measuredHeight, {
    align: props.align,
    matchAnchorWidth: props.matchAnchorWidth,
    preferredPlacement: props.preferredPlacement,
    safeArea: readNativeSafeAreaInsets(),
  });
  positioned.value = true;
}

function schedulePositionUpdate() {
  if (rafId !== undefined) {
    window.cancelAnimationFrame(rafId);
  }
  rafId = window.requestAnimationFrame(() => {
    rafId = undefined;
    updatePosition();
  });
}

function closeSelf() {
  closePopover(props.popoverId);
  emit("close");
}

function handlePointerDown(event: PointerEvent) {
  if (!props.open) {
    return;
  }
  const target = event.target;
  if (target instanceof Node) {
    if (panelRef.value?.contains(target) || props.anchorEl?.contains(target)) {
      return;
    }
  }
  closeSelf();
}

function handleKeydown(event: KeyboardEvent) {
  if (props.open && event.key === "Escape" && !isImeComposing(event)) {
    event.preventDefault();
    event.stopPropagation();
    closeSelf();
  }
}

function handleScroll(event: Event) {
  if (!props.open) {
    return;
  }
  const target = event.target;
  if (target instanceof Node && panelRef.value?.contains(target)) {
    return;
  }
  const activeEl = document.activeElement;
  const editingAnchor = Boolean(props.anchorEl) && activeEl === props.anchorEl && (activeEl instanceof HTMLInputElement || activeEl instanceof HTMLTextAreaElement || (activeEl instanceof HTMLElement && activeEl.isContentEditable));
  if (editingAnchor) {
    schedulePositionUpdate();
    return;
  }
  // 触发按钮在视口外被点击时，浏览器可能在 click 之后下一帧派发滞后的 scrollIntoView 事件；
  // 仅当锚点相对打开瞬间确实发生位移时才收起，避免刚点开就被滞后 scroll 秒关。
  if (props.anchorEl) {
    const rect = props.anchorEl.getBoundingClientRect();
    if (Math.abs(rect.top - anchorTopAtOpen) <= 2 && Math.abs(rect.left - anchorLeftAtOpen) <= 2) {
      return;
    }
  }
  closeSelf();
}

function handleResize() {
  if (props.open) {
    schedulePositionUpdate();
  }
}

watch(activePopoverId, (id) => {
  if (props.open && id !== props.popoverId) {
    emit("close");
  }
});

function syncPopoverBackLayer(open: boolean) {
  if (open) {
    if (!unregisterAndroidBack) {
      unregisterAndroidBack = registerAndroidGlobalLayer(() => {
        if (!props.open) {
          return false;
        }
        closeSelf();
        return true;
      });
    }
    return;
  }
  unregisterAndroidBack?.();
  unregisterAndroidBack = null;
}

watch(
  () => [props.open, props.anchorEl] as const,
  async ([open]) => {
    syncPopoverBackLayer(open);
    if (!open) {
      positioned.value = false;
      resizeObserver?.disconnect();
      return;
    }
    positioned.value = false;
    await nextTick();
    updatePosition();
    schedulePositionUpdate();
    if (panelRef.value && typeof ResizeObserver !== "undefined") {
      resizeObserver?.disconnect();
      resizeObserver = new ResizeObserver(() => schedulePositionUpdate());
      resizeObserver.observe(panelRef.value);
    }
  },
  { immediate: true },
);

onMounted(() => {
  window.addEventListener("pointerdown", handlePointerDown, true);
  window.addEventListener("keydown", handleKeydown, true);
  window.addEventListener("scroll", handleScroll, true);
  window.addEventListener("resize", handleResize);
  window.addEventListener("cfst-viewport-state", handleResize);
  syncPopoverBackLayer(props.open);
});

onBeforeUnmount(() => {
  unregisterAndroidBack?.();
  unregisterAndroidBack = null;
  resizeObserver?.disconnect();
  resizeObserver = null;
  if (rafId !== undefined) {
    window.cancelAnimationFrame(rafId);
  }
  window.removeEventListener("pointerdown", handlePointerDown, true);
  window.removeEventListener("keydown", handleKeydown, true);
  window.removeEventListener("scroll", handleScroll, true);
  window.removeEventListener("resize", handleResize);
  window.removeEventListener("cfst-viewport-state", handleResize);
});
</script>

<template>
  <Teleport to="body">
    <div v-if="open" ref="panelRef" :role="role" :aria-label="ariaLabel" :data-popover-id="popoverId" :style="panelStyle" class="ui-popover fixed z-[75] overflow-y-auto rounded-card border border-line bg-surface-elevated p-1 shadow-panel">
      <slot />
    </div>
  </Teleport>
</template>
