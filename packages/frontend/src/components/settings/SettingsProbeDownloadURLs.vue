<script setup vapor lang="ts">
import { computed, nextTick, onBeforeUnmount, ref } from "vue";
import IconPhArrowsClockwise from "~icons/ph/arrows-clockwise";
import IconPhDotsSixVertical from "~icons/ph/dots-six-vertical";
import IconPhPlus from "~icons/ph/plus";
import IconPhTrash from "~icons/ph/trash";
import { DEFAULT_BACKUP_FILE_TEST_URL, DEFAULT_FILE_TEST_URL, DEFAULT_FILE_TEST_URLS, DEFAULT_SECONDARY_BACKUP_FILE_TEST_URL, reorderFileTestURLs, type SettingsForm } from "../../lib/config/settingsForm";
import { isImeComposing } from "../../lib/app/ime";
import { L } from "../../lib/i18n";
import UiButton from "../ui/UiButton.vue";
import UiChip from "../ui/UiChip.vue";

const props = defineProps<{
  isAndroidApp: boolean;
  settings: SettingsForm;
}>();

const newDownloadURLDraft = ref("");
const newDownloadURLError = ref("");
const urlListRef = ref<HTMLUListElement | null>(null);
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

function isValidHTTPProbeURL(raw: string): boolean {
  try {
    const parsed = new URL(raw);
    return (parsed.protocol === "https:" || parsed.protocol === "http:") && Boolean(parsed.host);
  } catch {
    return false;
  }
}

function downloadURLHintLabel(url: string): string {
  if (url === DEFAULT_FILE_TEST_URL) return L("默认主地址", "Default Primary");
  if (url === DEFAULT_BACKUP_FILE_TEST_URL || url === DEFAULT_SECONDARY_BACKUP_FILE_TEST_URL) return L("默认备用地址", "Default Backup");
  return "";
}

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

function handlePointerUp() {
  stopPointerDrag({ commit: true });
}

function handlePointerCancel() {
  stopPointerDrag({ commit: false });
}

function stopPointerDrag(options: { commit?: boolean } = {}) {
  const { commit = true } = options;
  window.removeEventListener("pointermove", handlePointerMove);
  window.removeEventListener("pointerup", handlePointerUp);
  window.removeEventListener("pointercancel", handlePointerCancel);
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
  if (commit && reordered && finalPreview && finalPreview.length > 0) {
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
  stopPointerDrag({ commit: false });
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
  window.addEventListener("pointerup", handlePointerUp);
  window.addEventListener("pointercancel", handlePointerCancel);
}

onBeforeUnmount(() => {
  stopPointerDrag({ commit: false });
  if (reorderUnlockTimer !== undefined) {
    window.clearTimeout(reorderUnlockTimer);
    reorderUnlockTimer = undefined;
  }
});
</script>

<template>
  <section class="space-y-3">
    <div class="flex flex-wrap items-center justify-between gap-2">
      <span class="ui-label mb-0 text-ink">{{ L("文件测速 URL 与 429 轮换列表", "Download Speedtest URLs & 429 Rotation") }}</span>
      <div class="flex flex-wrap items-center gap-2">
        <UiChip :active="settings.probeDownloadURLRotationOn429" class="rounded-full px-2.5 py-1 font-medium" @click="settings.probeDownloadURLRotationOn429 = !settings.probeDownloadURLRotationOn429">
          <span class="ui-dot" :class="settings.probeDownloadURLRotationOn429 ? 'text-ink-inverse' : 'text-ink-faint'"></span>
          <IconPhArrowsClockwise width="13" height="13" :class="settings.probeDownloadURLRotationOn429 ? 'text-ink-inverse/90' : 'text-ink-faint'" aria-hidden="true" />
          {{ L("429 轮换模式：", "429 Rotation: ") }}{{ settings.probeDownloadURLRotationOn429 ? L("已开启", "On") : L("已关闭", "Off") }}
        </UiChip>
        <UiButton v-if="hasMissingDefaultDownloadURL" variant="ghost" size="sm" @click="restoreDefaultDownloadURLs">
          {{ L("补全默认地址", "Restore Defaults") }}
        </UiButton>
      </div>
    </div>

    <label class="block">
      <span class="mb-1.5 block text-xs font-medium text-ink-muted">{{ L("当前测速地址（主用 URL）", "Active Speedtest URL (Primary)") }}</span>
      <input v-model="settings.probeURL" type="url" class="ui-field font-mono" @blur="syncPrimaryURLIntoList" />
    </label>

    <div class="overflow-hidden rounded-card border border-line bg-surface">
      <div class="flex flex-wrap items-center justify-between gap-2 border-b border-line bg-surface-soft px-3.5 py-2.5 text-xs text-ink-muted">
        <span>{{ L("快捷切换与备用地址池（共 {count} 个）", "Quick Switch & Backup Pool ({count} total)", { count: downloadURLList.length }) }}</span>
        <span>{{ L("支持上下拖动排序（#1 默认为主地址）· 429 按顺序轮换", "Drag to reorder (#1 is primary) · Rotates sequentially on 429") }}</span>
      </div>

      <ul ref="urlListRef" class="relative divide-y divide-line" :class="isReorderingTransition ? 'pointer-events-none' : ''">
        <li
          v-for="(urlItem, idx) in downloadURLList"
          :key="urlItem"
          :data-url="urlItem"
          class="relative z-0 flex flex-wrap items-center justify-between gap-3 px-3.5 py-3 transition-colors duration-150"
          :class="[isDraggingActive && draggingIndex === idx ? 'select-none border border-dashed border-line-strong bg-surface-soft' : settings.probeURL.trim() === urlItem ? 'border-l-2 border-l-primary bg-selected' : 'border-l-2 border-l-transparent bg-surface hover:bg-surface-soft']"
          @pointerdown="startPointerDrag(urlItem, $event, false)"
        >
          <div class="flex min-w-0 flex-1 items-center gap-2.5" :class="isDraggingActive && draggingIndex === idx ? 'opacity-25' : ''">
            <button
              type="button"
              class="shrink-0 cursor-grab touch-none rounded-control p-1 text-ink-faint transition-colors hover:bg-surface-hover hover:text-ink active:cursor-grabbing disabled:cursor-not-allowed disabled:opacity-35"
              :disabled="downloadURLList.length <= 1"
              :aria-label="L('上下拖动排序（可用方向键上下调整）', 'Drag to reorder (or use arrow keys)')"
              :title="L('按住上下拖动排序，或聚焦后按 ↑/↓ 调整顺序', 'Drag to reorder, or focus and press Up/Down')"
              @pointerdown.stop="startPointerDrag(urlItem, $event, true)"
              @keydown.up.prevent="reorderDownloadURLByOffset(urlItem, -1, true)"
              @keydown.down.prevent="reorderDownloadURLByOffset(urlItem, 1, true)"
            >
              <IconPhDotsSixVertical width="16" height="16" aria-hidden="true" />
            </button>
            <span class="w-6 shrink-0 font-mono text-xs tabular-nums text-ink-faint">#{{ idx + 1 }}</span>
            <div class="min-w-0 flex-1">
              <p class="break-all font-mono text-sm font-medium leading-snug text-ink">{{ urlItem }}</p>
              <p v-if="downloadURLHintLabel(urlItem)" class="mt-0.5 text-[11px] text-ink-muted">{{ downloadURLHintLabel(urlItem) }}</p>
            </div>
          </div>
          <div class="flex shrink-0 items-center gap-2" :class="isDraggingActive && draggingIndex === idx ? 'opacity-25' : ''">
            <span v-if="settings.probeURL.trim() === urlItem" class="inline-flex select-none items-center gap-1.5 px-2.5 py-1 text-xs font-medium text-ink-secondary">
              <span class="ui-dot text-success"></span>
              {{ L("当前使用", "Active") }}
            </span>
            <UiButton v-else variant="ghost" size="sm" @click="selectPrimaryDownloadURL(urlItem, $event)">
              {{ L("设为当前", "Set Active") }}
            </UiButton>
            <button
              type="button"
              class="rounded-control p-1.5 text-ink-faint transition hover:bg-danger-surface hover:text-danger disabled:cursor-not-allowed disabled:opacity-35 disabled:hover:bg-transparent disabled:hover:text-ink-faint"
              :disabled="downloadURLList.length <= 1"
              :aria-label="L('移除测速地址', 'Remove URL')"
              @click="removeDownloadURL(urlItem)"
            >
              <IconPhTrash width="15" height="15" aria-hidden="true" />
            </button>
          </div>
        </li>
      </ul>

      <div
        v-if="isDraggingActive && draggedURL && dragGhostRect"
        aria-hidden="true"
        class="pointer-events-none fixed z-50 flex select-none flex-wrap items-center justify-between gap-3 rounded-control border border-line-strong border-l-2 border-l-primary bg-surface-elevated px-3.5 py-3 opacity-95 shadow-lg"
        :style="{ left: `${dragGhostRect.left}px`, top: `${dragGhostTop}px`, width: `${dragGhostRect.width}px` }"
      >
        <div class="flex min-w-0 flex-1 items-center gap-2.5">
          <span class="shrink-0 rounded-control p-1 text-ink-secondary">
            <IconPhDotsSixVertical width="16" height="16" aria-hidden="true" />
          </span>
          <span class="w-6 shrink-0 font-mono text-xs tabular-nums text-ink-faint">#{{ (draggingIndex ?? 0) + 1 }}</span>
          <div class="min-w-0 flex-1">
            <p class="break-all font-mono text-sm font-medium leading-snug text-ink">{{ draggedURL }}</p>
            <p v-if="downloadURLHintLabel(draggedURL)" class="mt-0.5 text-[11px] text-ink-muted">{{ downloadURLHintLabel(draggedURL) }}</p>
          </div>
        </div>
        <div class="flex shrink-0 items-center gap-2">
          <span v-if="settings.probeURL.trim() === draggedURL" class="inline-flex items-center gap-1.5 px-2.5 py-1 text-xs font-medium text-ink-secondary">
            <span class="ui-dot text-success"></span>
            {{ L("当前使用", "Active") }}
          </span>
          <span v-else-if="draggingIndex === 0" class="inline-flex items-center gap-1.5 px-2.5 py-1 text-xs font-medium text-ink">
            <span class="ui-dot text-success"></span>
            {{ L("松手设为主地址", "Drop to set primary") }}
          </span>
          <span v-else class="rounded-control border border-line px-2.5 py-1 text-xs font-medium text-ink-muted">
            {{ L("设为当前", "Set Active") }}
          </span>
          <span class="rounded-control p-1.5 text-ink-faint">
            <IconPhTrash width="15" height="15" aria-hidden="true" />
          </span>
        </div>
      </div>

      <div class="space-y-1.5 border-t border-line bg-surface-soft p-3">
        <div class="flex flex-wrap items-center gap-2">
          <input v-model="newDownloadURLDraft" type="url" :placeholder="L('添加新的测速地址，例如 https://example.com/512m', 'Add new speedtest URL, e.g. https://example.com/512m')" class="ui-field min-w-0 flex-1 py-2 font-mono text-xs" @keydown.enter="handleNewDownloadURLEnter($event)" />
          <UiButton variant="primary" class="shrink-0" @click="addDownloadURL">
            <IconPhPlus width="14" height="14" aria-hidden="true" />
            {{ L("添加地址", "Add URL") }}
          </UiButton>
        </div>
        <p v-if="newDownloadURLError" class="text-xs text-danger">{{ newDownloadURLError }}</p>
      </div>
    </div>

    <p class="text-xs text-ink-muted">
      {{
        L(
          "开启 429 轮换后，下载测速遇到 429 限流会自动切换到列表中的下一个地址并立即重测当前 IP（不依赖「重试最大次数」），后续 IP 沿用切换后的地址。追踪 URL 留空时从当前测速地址派生 /cdn-cgi/trace，因此不要把 /cdn-cgi/trace 填入测速列表。",
          "When 429 rotation is enabled, HTTP 429 immediately switches to the next URL and retries the current IP. Leave Trace URL blank to derive /cdn-cgi/trace from the active URL.",
        )
      }}
    </p>
    <p v-if="isAndroidApp" class="text-xs font-medium text-ink-secondary">{{ L("Android 上 http:// 不会被拦截，但明文易被劫持，建议使用 https://。", "http:// is permitted on Android, though https:// is recommended against interception.") }}</p>
  </section>
</template>
