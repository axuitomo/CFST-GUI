<script setup vapor lang="ts">
import { computed, onBeforeUnmount, ref } from "vue";
import { PhArrowsClockwise, PhCheck, PhDotsSixVertical, PhPlus, PhTrash } from "@phosphor-icons/vue";
import { DEFAULT_BACKUP_FILE_TEST_URL, DEFAULT_FILE_TEST_URL, DEFAULT_FILE_TEST_URLS, reorderFileTestURLs, type SettingsForm } from "../../lib/config/settingsForm";

const props = defineProps<{
  isAndroidApp: boolean;
  settings: SettingsForm;
}>();

const newDownloadURLDraft = ref("");
const newDownloadURLError = ref("");
const urlListRef = ref<HTMLUListElement | null>(null);
const draggingIndex = ref<number | null>(null);
const isDraggingActive = ref(false);
let dragStartY = 0;
let activePointerId: number | null = null;

const downloadURLList = computed(() => {
  const merged: string[] = [];
  const seen = new Set<string>();
  const active = props.settings.probeURL.trim();
  for (const item of props.settings.probeDownloadURLs) {
    const trimmed = item.trim();
    if (!trimmed || seen.has(trimmed)) continue;
    seen.add(trimmed);
    merged.push(trimmed);
  }
  if (active && !seen.has(active)) {
    merged.unshift(active);
  }
  if (merged.length === 0) {
    merged.push(...DEFAULT_FILE_TEST_URLS);
  }
  return merged;
});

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
  if (url === DEFAULT_FILE_TEST_URL) return "默认主地址";
  if (url === DEFAULT_BACKUP_FILE_TEST_URL) return "默认备用地址";
  return "";
}

function syncPrimaryURLIntoList() {
  const active = props.settings.probeURL.trim();
  if (!active || !isValidHTTPProbeURL(active)) return;
  if (!props.settings.probeDownloadURLs.some((item) => item.trim() === active)) {
    props.settings.probeDownloadURLs = [active, ...downloadURLList.value.filter((item) => item !== active)];
  }
}

function selectPrimaryDownloadURL(url: string) {
  props.settings.probeURL = url;
  if (!props.settings.probeDownloadURLs.some((item) => item.trim() === url)) {
    props.settings.probeDownloadURLs = [...downloadURLList.value];
  }
}

function addDownloadURL() {
  const candidate = newDownloadURLDraft.value.trim();
  if (!candidate) {
    newDownloadURLError.value = "";
    return;
  }
  if (!isValidHTTPProbeURL(candidate)) {
    newDownloadURLError.value = "请输入以 https:// 或 http:// 开头的有效测速地址。";
    return;
  }
  if (downloadURLList.value.includes(candidate)) {
    newDownloadURLError.value = "该测速地址已在列表中。";
    return;
  }
  props.settings.probeDownloadURLs = [...downloadURLList.value, candidate];
  newDownloadURLDraft.value = "";
  newDownloadURLError.value = "";
}

function removeDownloadURL(url: string) {
  const current = downloadURLList.value;
  if (current.length <= 1) return;
  const next = current.filter((item) => item !== url);
  props.settings.probeDownloadURLs = next;
  if (props.settings.probeURL.trim() === url && next.length > 0) {
    props.settings.probeURL = next[0];
  }
}

function restoreDefaultDownloadURLs() {
  const merged = [...downloadURLList.value];
  for (const builtin of DEFAULT_FILE_TEST_URLS) {
    if (!merged.includes(builtin)) {
      merged.push(builtin);
    }
  }
  props.settings.probeDownloadURLs = merged;
}

function reorderDownloadURL(fromIndex: number, toIndex: number) {
  const current = downloadURLList.value;
  if (fromIndex === toIndex || fromIndex < 0 || toIndex < 0 || fromIndex >= current.length || toIndex >= current.length) {
    return;
  }
  const next = reorderFileTestURLs(current, fromIndex, toIndex);
  props.settings.probeDownloadURLs = next;
  if ((fromIndex === 0 || toIndex === 0) && next[0]) {
    props.settings.probeURL = next[0];
  }
}

function resolveDropTargetIndex(clientY: number, currentIndex: number): number {
  const listEl = urlListRef.value;
  if (!listEl) return currentIndex;
  const rows = Array.from(listEl.children) as HTMLElement[];
  for (let i = 0; i < currentIndex; i += 1) {
    const rect = rows[i].getBoundingClientRect();
    if (clientY < rect.top + rect.height / 2) {
      return i;
    }
  }
  for (let i = rows.length - 1; i > currentIndex; i -= 1) {
    const rect = rows[i].getBoundingClientRect();
    if (clientY > rect.top + rect.height / 2) {
      return i;
    }
  }
  return currentIndex;
}

function stopPointerDrag() {
  window.removeEventListener("pointermove", handlePointerMove);
  window.removeEventListener("pointerup", stopPointerDrag);
  window.removeEventListener("pointercancel", stopPointerDrag);
  draggingIndex.value = null;
  isDraggingActive.value = false;
  activePointerId = null;
}

function handlePointerMove(event: PointerEvent) {
  if (activePointerId !== null && event.pointerId !== activePointerId) return;
  const currentIdx = draggingIndex.value;
  if (currentIdx === null) return;
  if (!isDraggingActive.value) {
    if (Math.abs(event.clientY - dragStartY) < 4) return;
    isDraggingActive.value = true;
  }
  event.preventDefault();
  const targetIdx = resolveDropTargetIndex(event.clientY, currentIdx);
  if (targetIdx !== currentIdx) {
    reorderDownloadURL(currentIdx, targetIdx);
    draggingIndex.value = targetIdx;
  }
}

function startPointerDrag(index: number, event: PointerEvent, fromHandle: boolean) {
  if (downloadURLList.value.length <= 1) return;
  if (event.button !== 0 && event.pointerType === "mouse") return;
  if (!fromHandle) {
    if (event.pointerType !== "mouse") return;
    const target = event.target as HTMLElement | null;
    if (target?.closest("button, input, a, select, textarea")) return;
  }
  stopPointerDrag();
  draggingIndex.value = index;
  isDraggingActive.value = false;
  dragStartY = event.clientY;
  activePointerId = event.pointerId;
  window.addEventListener("pointermove", handlePointerMove, { passive: false });
  window.addEventListener("pointerup", stopPointerDrag);
  window.addEventListener("pointercancel", stopPointerDrag);
}

onBeforeUnmount(() => {
  stopPointerDrag();
});
</script>

<template>
  <section class="space-y-3">
    <div class="flex flex-wrap items-center justify-between gap-2">
      <span class="ui-label mb-0">文件测速 URL 与 429 轮换列表</span>
      <div class="flex flex-wrap items-center gap-2">
        <button type="button" class="probe-chip inline-flex items-center gap-1.5" :class="settings.probeDownloadURLRotationOn429 ? 'probe-chip-active' : ''" @click="settings.probeDownloadURLRotationOn429 = !settings.probeDownloadURLRotationOn429">
          <PhArrowsClockwise size="13" />
          429 轮换模式：{{ settings.probeDownloadURLRotationOn429 ? "已开启" : "已关闭" }}
        </button>
        <button v-if="hasMissingDefaultDownloadURL" type="button" class="ui-button ui-button-ghost px-2.5 py-1 text-xs" @click="restoreDefaultDownloadURLs">补全默认地址</button>
      </div>
    </div>

    <label class="block">
      <span class="mb-1 block text-xs font-medium text-slate-600">当前测速地址（主用 URL）</span>
      <input v-model="settings.probeURL" type="url" class="ui-field font-mono" @blur="syncPrimaryURLIntoList" />
    </label>

    <div class="space-y-2 rounded-xl border border-slate-200 bg-slate-50/70 p-3">
      <div class="flex flex-wrap items-center justify-between gap-2 text-xs text-slate-500">
        <span>快捷切换与备用地址池（共 {{ downloadURLList.length }} 个）</span>
        <span>支持上下拖动排序（#1 默认为主地址）· 429 按顺序轮换</span>
      </div>

      <ul ref="urlListRef" class="space-y-2">
        <li
          v-for="(urlItem, idx) in downloadURLList"
          :key="urlItem"
          class="flex flex-wrap items-center justify-between gap-2 rounded-lg border bg-white px-3 py-2 transition"
          :class="[settings.probeURL.trim() === urlItem ? 'border-primary/40 bg-primary/5' : 'border-slate-200', isDraggingActive && draggingIndex === idx ? 'relative z-10 scale-[1.01] shadow-md ring-2 ring-primary/40 select-none' : '']"
          @pointerdown="startPointerDrag(idx, $event, false)"
        >
          <div class="flex min-w-0 flex-1 items-start gap-2">
            <button
              type="button"
              class="mt-0.5 shrink-0 cursor-grab touch-none rounded p-1 text-slate-400 transition hover:bg-slate-100 hover:text-slate-600 active:cursor-grabbing disabled:cursor-not-allowed disabled:opacity-40"
              :disabled="downloadURLList.length <= 1"
              aria-label="上下拖动排序（可用方向键上下调整）"
              title="按住上下拖动排序，或聚焦后按 ↑/↓ 调整顺序"
              @pointerdown.stop="startPointerDrag(idx, $event, true)"
              @keydown.up.prevent="reorderDownloadURL(idx, idx - 1)"
              @keydown.down.prevent="reorderDownloadURL(idx, idx + 1)"
            >
              <PhDotsSixVertical size="16" />
            </button>
            <div class="min-w-0 flex-1">
              <div class="flex flex-wrap items-center gap-1.5">
                <span class="ui-pill ui-pill-subtle text-[11px]">#{{ idx + 1 }}</span>
                <span v-if="settings.probeURL.trim() === urlItem" class="ui-pill bg-emerald-100 text-[11px] text-emerald-700">当前测速地址</span>
                <span v-if="downloadURLHintLabel(urlItem)" class="ui-pill ui-pill-subtle text-[11px]">{{ downloadURLHintLabel(urlItem) }}</span>
              </div>
              <p class="mt-1 break-all font-mono text-xs text-slate-700">{{ urlItem }}</p>
            </div>
          </div>
          <div class="flex shrink-0 items-center gap-1.5">
            <button type="button" class="ui-button px-2.5 py-1 text-xs" :class="settings.probeURL.trim() === urlItem ? 'ui-button-primary' : 'ui-button-ghost'" :disabled="settings.probeURL.trim() === urlItem" @click="selectPrimaryDownloadURL(urlItem)">
              <PhCheck v-if="settings.probeURL.trim() === urlItem" size="13" />
              {{ settings.probeURL.trim() === urlItem ? "当前使用" : "设为当前" }}
            </button>
            <button type="button" class="ui-button ui-button-ghost px-2 py-1 text-xs text-rose-600 disabled:opacity-40" :disabled="downloadURLList.length <= 1" aria-label="移除测速地址" @click="removeDownloadURL(urlItem)">
              <PhTrash size="14" />
            </button>
          </div>
        </li>
      </ul>

      <div class="flex flex-wrap items-center gap-2 pt-1">
        <input v-model="newDownloadURLDraft" type="url" placeholder="添加新的测速地址，例如 https://example.com/512m" class="ui-field min-w-0 flex-1 font-mono text-xs" @keydown.enter.prevent="addDownloadURL" />
        <button type="button" class="ui-button ui-button-secondary px-3 py-2 text-xs" @click="addDownloadURL">
          <PhPlus size="14" />
          添加地址
        </button>
      </div>
      <p v-if="newDownloadURLError" class="text-xs text-rose-600">{{ newDownloadURLError }}</p>
    </div>

    <p class="text-xs text-slate-500">开启 429 轮换后，下载测速遇到 429 限流会自动切换到列表中的下一个地址并立即重测当前 IP（不依赖「重试最大次数」），后续 IP 沿用切换后的地址。追踪 URL 留空时从当前测速地址派生 /cdn-cgi/trace，因此不要把 /cdn-cgi/trace 填入测速列表。</p>
    <p v-if="isAndroidApp" class="text-xs text-amber-600">Android 上 http:// 不会被拦截，但明文易被劫持，建议使用 https://。</p>
  </section>
</template>
