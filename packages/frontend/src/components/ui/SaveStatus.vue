<script setup vapor lang="ts">
import { computed } from "vue";
import { L } from "../../lib/i18n";

// 自动保存以前是静默的：用户改完设置不知道有没有落盘，只能反复点一下确认。
const { state } = defineProps<{
  state: "error" | "idle" | "pending" | "saved" | "saving";
}>();

const shown = computed(() => {
  if (state === "pending") return { dot: "text-ink-faint", text: L("待保存…", "Pending…") };
  if (state === "saving") return { dot: "text-warning", text: L("保存中…", "Saving…") };
  if (state === "error") return { dot: "text-danger", text: L("保存失败", "Save failed") };
  if (state === "saved") return { dot: "text-success", text: L("已保存", "Saved") };
  return null;
});
</script>

<template>
  <span v-if="shown" class="desktop-no-drag inline-flex shrink-0 items-center gap-1.5 text-xs text-ink-muted" role="status">
    <span class="ui-dot" :class="shown.dot"></span>
    {{ shown.text }}
  </span>
</template>
