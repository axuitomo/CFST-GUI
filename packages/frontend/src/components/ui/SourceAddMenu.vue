<script setup vapor lang="ts">
import { computed, ref } from "vue";
import { PhCaretDown, PhFileText, PhGlobe, PhListBullets, PhPlus } from "@phosphor-icons/vue";
import { closePopover, getActivePopoverId, nextPopoverId, togglePopover } from "../../composables/usePopoverLayer";
import type { SourceKind } from "../../lib/bridge";
import { L } from "../../lib/i18n";
import UiButton, { type UiButtonInstance } from "./UiButton.vue";
import UiPopover from "./UiPopover.vue";

const props = defineProps<{ compact?: boolean }>();
const emit = defineEmits<{ (event: "add", kind: SourceKind): void }>();

const triggerRef = ref<UiButtonInstance | null>(null);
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
      <PhPlus size="16" weight="bold" />
      <template v-if="!props.compact">
        <span>{{ L("添加输入源", "Add Source") }}</span>
        <PhCaretDown size="14" class="opacity-80" />
      </template>
    </UiButton>

    <UiPopover :open="isMenuOpen()" :anchor-el="triggerRef?.el ?? null" :popover-id="popoverId" :aria-label="L('添加输入源', 'Add source')" align="end" :min-width="220" role="menu" @close="closePopover(popoverId)">
      <div class="flex flex-col gap-0.5 py-0.5">
        <button v-for="item in options" :key="item.kind" type="button" role="menuitem" class="ui-select-option flex w-full items-start gap-2.5 rounded-control px-2.5 py-2 text-left transition" @click="chooseKind(item.kind)">
          <PhListBullets v-if="item.kind === 'inline'" size="16" class="mt-0.5 shrink-0 text-ink-muted" />
          <PhGlobe v-else-if="item.kind === 'url'" size="16" class="mt-0.5 shrink-0 text-ink-muted" />
          <PhFileText v-else size="16" class="mt-0.5 shrink-0 text-ink-muted" />
          <span class="min-w-0 flex-1">
            <span class="block text-sm font-medium text-ink">{{ item.label }}</span>
            <span class="block text-xs text-ink-muted">{{ item.description }}</span>
          </span>
        </button>
      </div>
    </UiPopover>
  </div>
</template>
