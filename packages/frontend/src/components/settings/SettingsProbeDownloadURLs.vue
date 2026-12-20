<script setup vapor lang="ts">
import { ref } from "vue";
import { PhArrowsClockwise, PhCheck, PhDotsSixVertical, PhPlus, PhTrash } from "@phosphor-icons/vue";
import type { SettingsForm } from "../../lib/config/settingsForm";
import { L } from "../../lib/i18n";
import { useProbeDownloadURLList } from "./useProbeDownloadURLList";

const props = defineProps<{
  isAndroidApp: boolean;
  settings: SettingsForm;
}>();

const urlListRef = ref<HTMLUListElement | null>(null);

const {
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
} = useProbeDownloadURLList(props, urlListRef);
</script>

<template>
  <section class="space-y-3">
    <div class="flex flex-wrap items-center justify-between gap-2">
      <span class="ui-label mb-0">{{ L("文件测速 URL 与 429 轮换列表", "Download Speedtest URLs & 429 Rotation") }}</span>
      <div class="flex flex-wrap items-center gap-2">
        <button type="button" class="probe-chip inline-flex items-center gap-1.5" :class="settings.probeDownloadURLRotationOn429 ? 'probe-chip-active' : ''" @click="settings.probeDownloadURLRotationOn429 = !settings.probeDownloadURLRotationOn429">
          <PhArrowsClockwise size="13" />
          {{ L("429 轮换模式：", "429 Rotation: ") }}{{ settings.probeDownloadURLRotationOn429 ? L("已开启", "On") : L("已关闭", "Off") }}
        </button>
        <button v-if="hasMissingDefaultDownloadURL" type="button" class="ui-button ui-button-ghost px-2.5 py-1 text-xs" @click="restoreDefaultDownloadURLs">{{ L("补全默认地址", "Restore Defaults") }}</button>
      </div>
    </div>

    <label class="block">
      <span class="mb-1 block text-xs font-medium text-slate-600">{{ L("当前测速地址（主用 URL）", "Active Speedtest URL (Primary)") }}</span>
      <input v-model="settings.probeURL" type="url" class="ui-field font-mono" @blur="syncPrimaryURLIntoList" />
    </label>

    <div class="space-y-2 rounded-xl border border-slate-200 bg-slate-50/70 p-3">
      <div class="flex flex-wrap items-center justify-between gap-2 text-xs text-slate-500">
        <span>{{ L("快捷切换与备用地址池（共 {count} 个）", "Quick Switch & Backup Pool ({count} total)", { count: downloadURLList.length }) }}</span>
        <span>{{ L("支持上下拖动排序（#1 默认为主地址）· 429 按顺序轮换", "Drag to reorder (#1 is primary) · Rotates sequentially on 429") }}</span>
      </div>

      <ul ref="urlListRef" class="relative space-y-2" :class="isReorderingTransition ? 'pointer-events-none' : ''">
        <li
          v-for="(urlItem, idx) in downloadURLList"
          :key="urlItem"
          :data-url="urlItem"
          class="relative z-0 flex flex-wrap items-center justify-between gap-2 rounded-lg border px-3 py-2 transition-colors duration-150"
          :class="[isDraggingActive && draggingIndex === idx ? 'border-dashed border-primary/60 bg-primary/5 select-none' : settings.probeURL.trim() === urlItem ? 'border-primary/40 bg-primary/5' : 'border-slate-200 bg-white']"
          @pointerdown="startPointerDrag(urlItem, $event, false)"
        >
          <div class="flex min-w-0 flex-1 items-start gap-2" :class="isDraggingActive && draggingIndex === idx ? 'opacity-25' : ''">
            <button
              type="button"
              class="mt-0.5 shrink-0 cursor-grab touch-none rounded p-1 text-slate-400 transition-colors hover:bg-slate-100 hover:text-slate-600 active:cursor-grabbing disabled:cursor-not-allowed disabled:opacity-40"
              :disabled="downloadURLList.length <= 1"
              :aria-label="L('上下拖动排序（可用方向键上下调整）', 'Drag to reorder (or use arrow keys)')"
              :title="L('按住上下拖动排序，或聚焦后按 ↑/↓ 调整顺序', 'Drag to reorder, or focus and press Up/Down')"
              @pointerdown.stop="startPointerDrag(urlItem, $event, true)"
              @keydown.up.prevent="reorderDownloadURLByOffset(urlItem, -1, true)"
              @keydown.down.prevent="reorderDownloadURLByOffset(urlItem, 1, true)"
            >
              <PhDotsSixVertical size="16" />
            </button>
            <div class="min-w-0 flex-1">
              <div class="flex flex-wrap items-center gap-1.5">
                <span class="ui-pill ui-pill-subtle text-[11px]">#{{ idx + 1 }}</span>
                <span v-if="settings.probeURL.trim() === urlItem" class="ui-pill bg-emerald-100 text-[11px] text-emerald-700">{{ L("当前测速地址", "Active URL") }}</span>
                <span v-if="downloadURLHintLabel(urlItem)" class="ui-pill ui-pill-subtle text-[11px]">{{ downloadURLHintLabel(urlItem) }}</span>
              </div>
              <p class="mt-1 break-all font-mono text-xs text-slate-700">{{ urlItem }}</p>
            </div>
          </div>
          <div class="flex shrink-0 items-center gap-1.5" :class="isDraggingActive && draggingIndex === idx ? 'opacity-25' : ''">
            <button type="button" class="ui-button px-2.5 py-1 text-xs" :class="settings.probeURL.trim() === urlItem ? 'ui-button-primary' : 'ui-button-ghost'" :disabled="settings.probeURL.trim() === urlItem" @click="selectPrimaryDownloadURL(urlItem, $event)">
              <PhCheck v-if="settings.probeURL.trim() === urlItem" size="13" />
              {{ settings.probeURL.trim() === urlItem ? L("当前使用", "Active") : L("设为当前", "Set Active") }}
            </button>
            <button type="button" class="ui-button ui-button-ghost px-2 py-1 text-xs text-rose-600 disabled:opacity-40" :disabled="downloadURLList.length <= 1" :aria-label="L('移除测速地址', 'Remove URL')" @click="removeDownloadURL(urlItem)">
              <PhTrash size="14" />
            </button>
          </div>
        </li>
      </ul>

      <div
        v-if="isDraggingActive && draggedURL && dragGhostRect"
        aria-hidden="true"
        class="pointer-events-none fixed z-50 flex flex-wrap items-center justify-between gap-2 rounded-lg border border-primary/50 bg-white px-3 py-2 opacity-95 shadow-xl ring-2 ring-primary/25 select-none"
        :style="{ left: `${dragGhostRect.left}px`, top: `${dragGhostTop}px`, width: `${dragGhostRect.width}px` }"
      >
        <div class="flex min-w-0 flex-1 items-start gap-2">
          <span class="mt-0.5 shrink-0 rounded p-1 text-primary">
            <PhDotsSixVertical size="16" />
          </span>
          <div class="min-w-0 flex-1">
            <div class="flex flex-wrap items-center gap-1.5">
              <span class="ui-pill ui-pill-subtle text-[11px]">#{{ (draggingIndex ?? 0) + 1 }}</span>
              <span v-if="settings.probeURL.trim() === draggedURL" class="ui-pill bg-emerald-100 text-[11px] text-emerald-700">{{ L("当前测速地址", "Active URL") }}</span>
              <span v-else-if="draggingIndex === 0" class="ui-pill bg-primary/10 text-[11px] text-primary">{{ L("松手设为主地址", "Drop to set primary") }}</span>
              <span v-if="downloadURLHintLabel(draggedURL)" class="ui-pill ui-pill-subtle text-[11px]">{{ downloadURLHintLabel(draggedURL) }}</span>
            </div>
            <p class="mt-1 break-all font-mono text-xs text-slate-700">{{ draggedURL }}</p>
          </div>
        </div>
        <div class="flex shrink-0 items-center gap-1.5 opacity-80">
          <span class="ui-button px-2.5 py-1 text-xs" :class="settings.probeURL.trim() === draggedURL || draggingIndex === 0 ? 'ui-button-primary' : 'ui-button-ghost'">
            <PhCheck v-if="settings.probeURL.trim() === draggedURL" size="13" />
            {{ settings.probeURL.trim() === draggedURL ? L("当前使用", "Active") : draggingIndex === 0 ? L("设为主地址", "Set Primary") : L("设为当前", "Set Active") }}
          </span>
          <span class="ui-button ui-button-ghost px-2 py-1 text-xs text-rose-600">
            <PhTrash size="14" />
          </span>
        </div>
      </div>

      <div class="flex flex-wrap items-center gap-2 pt-1">
        <input v-model="newDownloadURLDraft" type="url" :placeholder="L('添加新的测速地址，例如 https://example.com/512m', 'Add new speedtest URL, e.g. https://example.com/512m')" class="ui-field min-w-0 flex-1 font-mono text-xs" @keydown.enter="handleNewDownloadURLEnter($event)" />
        <button type="button" class="ui-button ui-button-secondary px-3 py-2 text-xs" @click="addDownloadURL">
          <PhPlus size="14" />
          {{ L("添加地址", "Add URL") }}
        </button>
      </div>
      <p v-if="newDownloadURLError" class="text-xs text-rose-600">{{ newDownloadURLError }}</p>
    </div>

    <p class="text-xs text-slate-500">
      {{
        L(
          "开启 429 轮换后，下载测速遇到 429 限流会自动切换到列表中的下一个地址并立即重测当前 IP（不依赖「重试最大次数」），后续 IP 沿用切换后的地址。追踪 URL 留空时从当前测速地址派生 /cdn-cgi/trace，因此不要把 /cdn-cgi/trace 填入测速列表。",
          "When 429 rotation is enabled, HTTP 429 immediately switches to the next URL and retries the current IP. Leave Trace URL blank to derive /cdn-cgi/trace from the active URL.",
        )
      }}
    </p>
    <p v-if="isAndroidApp" class="text-xs text-amber-600">{{ L("Android 上 http:// 不会被拦截，但明文易被劫持，建议使用 https://。", "http:// is permitted on Android, though https:// is recommended against interception.") }}</p>
  </section>
</template>
