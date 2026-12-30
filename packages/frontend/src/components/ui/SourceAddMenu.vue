<script setup vapor lang="ts">
import { computed, nextTick, ref, watch } from "vue";
import IconPhCaretDown from "~icons/ph/caret-down";
import IconPhFileText from "~icons/ph/file-text";
import IconPhGlobe from "~icons/ph/globe";
import IconPhListBullets from "~icons/ph/list-bullets";
import IconPhPlusBold from "~icons/ph/plus-bold";
import { closePopover, getActivePopoverId, nextPopoverId, togglePopover } from "../../composables/usePopoverLayer";
import type { SourceKind } from "../../lib/bridge";
import { L } from "../../lib/i18n";
import UiButton, { type UiButtonInstance } from "./UiButton.vue";
import UiPopover from "./UiPopover.vue";

const props = defineProps<{ compact?: boolean }>();
const emit = defineEmits<{ (event: "add", kind: SourceKind): void }>();

const triggerRef = ref<UiButtonInstance | null>(null);
const menuRef = ref<HTMLElement | null>(null);
const popoverId = nextPopoverId("source-add");
const activePopoverId = getActivePopoverId();

const options = computed<Array<{ description: string; kind: SourceKind; label: string }>>(() => [
  { description: L("粘贴 IP、CIDR 或域名列表", "Paste IP, CIDR, or domain list"), kind: "inline", label: L("手动输入 IP / CIDR / 域名", "Manual IP / CIDR / Domain") },
  { description: L("从远程 HTTP(S) 链接拉取", "Fetch from a remote HTTP(S) URL"), kind: "url", label: L("URL 列表", "URL List") },
  { description: L("读取本地文本文件", "Read a local text file"), kind: "file", label: L("本地文件", "Local File") },
]);

function isMenuOpen() {
  return activePopoverId.value === popoverId;
}

watch(
  () => activePopoverId.value === popoverId,
  async (open) => {
    if (!open) return;
    await nextTick();
    menuRef.value?.querySelector<HTMLButtonElement>('[role="menuitem"]:not(:disabled)')?.focus();
  },
);

function handleMenuKeydown(event: KeyboardEvent) {
  if (!menuRef.value) return;
  if (event.key !== "ArrowDown" && event.key !== "ArrowUp" && event.key !== "Home" && event.key !== "End") return;
  const items = Array.from(menuRef.value.querySelectorAll<HTMLButtonElement>('[role="menuitem"]:not(:disabled)'));
  if (items.length === 0) return;
  event.preventDefault();
  const idx = items.indexOf(document.activeElement as HTMLButtonElement);
  if (event.key === "Home") items[0].focus();
  else if (event.key === "End") items[items.length - 1].focus();
  else if (event.key === "ArrowDown") items[idx < 0 ? 0 : (idx + 1) % items.length].focus();
  else items[idx <= 0 ? items.length - 1 : idx - 1].focus();
}

function handleToggle() {
  togglePopover(popoverId);
}

function chooseKind(kind: SourceKind) {
  closePopover(popoverId);
  emit("add", kind);
}
</script>

<template>
  <div class="inline-flex">
    <UiButton
      ref="triggerRef"
      :variant="props.compact ? 'ghost' : 'primary'"
      :class="props.compact ? 'h-9 w-9 p-0' : 'h-10 px-3.5'"
      :title="props.compact ? L('添加输入源', 'Add source') : undefined"
      :aria-label="L('添加输入源', 'Add source')"
      aria-haspopup="menu"
      :aria-expanded="isMenuOpen()"
      @click.stop="handleToggle"
    >
      <IconPhPlusBold width="16" height="16" aria-hidden="true" />
      <template v-if="!props.compact">
        <span>{{ L("添加输入源", "Add Source") }}</span>
        <IconPhCaretDown width="14" height="14" class="opacity-80" aria-hidden="true" />
      </template>
    </UiButton>

    <UiPopover :open="isMenuOpen()" :anchor-el="triggerRef?.el ?? null" :popover-id="popoverId" :aria-label="L('添加输入源', 'Add source')" align="end" :min-width="220" role="menu" @close="closePopover(popoverId)">
      <div ref="menuRef" class="flex flex-col gap-0.5 py-0.5" @keydown="handleMenuKeydown">
        <button v-for="item in options" :key="item.kind" type="button" role="menuitem" class="ui-select-option flex w-full items-start gap-2.5 rounded-control px-2.5 py-2 text-left transition" @click="chooseKind(item.kind)">
          <IconPhListBullets v-if="item.kind === 'inline'" width="16" height="16" class="mt-0.5 shrink-0 text-ink-muted" aria-hidden="true" />
          <IconPhGlobe v-else-if="item.kind === 'url'" width="16" height="16" class="mt-0.5 shrink-0 text-ink-muted" aria-hidden="true" />
          <IconPhFileText v-else width="16" height="16" class="mt-0.5 shrink-0 text-ink-muted" aria-hidden="true" />
          <span class="min-w-0 flex-1">
            <span class="block text-sm font-medium text-ink">{{ item.label }}</span>
            <span class="block text-xs text-ink-muted">{{ item.description }}</span>
          </span>
        </button>
      </div>
    </UiPopover>
  </div>
</template>
