<script setup vapor lang="ts">
import { computed } from "vue";
import type { SourceConfig } from "../../lib/bridge";
import { L } from "../../lib/i18n";
import { duplicateSourceUrlIssueText, sourceInputIssue } from "../../lib/sources/groups";

const props = defineProps<{
  source: SourceConfig;
  busy: boolean;
  collapsed?: boolean;
  duplicate?: boolean;
  error?: string;
  preview?: { totalCount: number; invalidCount: number };
  untouched?: boolean;
}>();

function hasAnySourceText(source: SourceConfig) {
  if (source.kind === "inline") return Boolean(source.content.trim());
  if (source.kind === "file") return Boolean(source.path.trim());
  return Boolean(source.url.trim());
}

const issue = computed(() => {
  const rawIssue = sourceInputIssue(props.source);
  if (!rawIssue) {
    return "";
  }
  const empty = !hasAnySourceText(props.source);
  if (empty && (props.untouched || props.collapsed)) {
    return "";
  }
  return rawIssue;
});
</script>

<template>
  <div v-if="issue || duplicate || busy || error || preview" class="mt-3 text-sm" role="status" aria-live="polite">
    <p v-if="issue" class="text-amber-700">{{ issue }}</p>
    <p v-else-if="duplicate" class="text-amber-700">{{ duplicateSourceUrlIssueText() }}</p>
    <p v-else-if="busy" class="text-slate-500">{{ L("正在读取并检查来源…", "Loading and checking source…") }}</p>
    <p v-else-if="error" class="break-words text-red-600">{{ error }} {{ L("请检查来源内容或地址后重试。", "Check the source content or URL and try again.") }}</p>
    <p v-else-if="preview" :class="preview.totalCount === 0 || preview.invalidCount > 0 ? 'text-amber-700' : 'text-emerald-700'">
      {{ preview.totalCount > 0 ? L("已读取 {count} 条候选。", "Loaded {count} candidates.", { count: preview.totalCount }) : L("未找到可用候选，请检查来源内容或筛选条件。", "No usable candidates found. Check source content or filters.") }}
      <span v-if="preview.invalidCount > 0">{{ L("忽略 {count} 条非法输入，请检查原始名单。", "Ignored {count} invalid entries; check the source list.", { count: preview.invalidCount }) }}</span>
    </p>
  </div>
</template>
