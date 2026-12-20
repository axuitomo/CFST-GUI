<script setup vapor lang="ts">
import { computed } from "vue";
import { PhCaretDown, PhCaretUp, PhDotsThreeVertical, PhEye, PhFolderOpen, PhTrash } from "@phosphor-icons/vue";
import { sourceInputIssue } from "../../lib/sources/groups";
import { sourceUrlCdnSwitch } from "../../lib/sources/urls";
import SourceFeedback from "../../components/ui/SourceFeedback.vue";
import { L } from "../../lib/i18n";
import { sourceFieldLabel, sourceTypeLabel } from "./helpers";
import type { PreviewState, SourceEntry } from "./types";

const props = defineProps<{
  duplicate: boolean;
  error: string | undefined;
  expanded: boolean;
  leaving: boolean;
  menuOpen: boolean;
  previewButtonLabel: string;
  previewState: PreviewState | undefined;
  previewSummary: string;
  previewVisible: boolean;
  requestState: string;
  source: SourceEntry;
  targetSummary: string;
  untouched: boolean;
}>();

const emit = defineEmits<{
  (event: "body-after-enter"): void;
  (event: "body-after-leave", el: Element): void;
  (event: "body-before-leave", el: Element): void;
  (event: "body-enter"): void;
  (event: "body-leave", el: Element): void;
  (event: "body-leave-cancelled", el: Element): void;
  (event: "field-blur"): void;
  (event: "kind-change"): void;
  (event: "name-blur"): void;
  (event: "name-input", inputEvent: Event): void;
  (event: "pointer-leave"): void;
  (event: "remove"): void;
  (event: "select-file"): void;
  (event: "text-input", inputEvent: Event): void;
  (event: "toggle-cdn"): void;
  (event: "toggle-enabled"): void;
  (event: "toggle-expanded"): void;
  (event: "toggle-menu", mouseEvent: MouseEvent): void;
  (event: "toggle-preview"): void;
}>();

const previewDisabled = computed(() => Boolean(props.requestState) || Boolean(sourceInputIssue(props.source)) || props.duplicate);

function sourceCdnSwitch(source: SourceEntry) {
  if (source.kind !== "url") {
    return null;
  }
  return sourceUrlCdnSwitch(source.url);
}

function onBodyBeforeLeave(el: Element) {
  emit("body-before-leave", el);
}

function onBodyLeave(el: Element) {
  emit("body-leave", el);
}

function onBodyAfterLeave(el: Element) {
  emit("body-after-leave", el);
}

function onBodyLeaveCancelled(el: Element) {
  emit("body-leave-cancelled", el);
}
</script>

<template>
  <article :data-source-id="source.id" class="ui-card source-card-scroll-target p-4" @pointerleave="$emit('pointer-leave')">
    <div class="flex min-h-10 items-center gap-2">
      <div class="flex min-w-0 flex-1 items-center gap-2">
        <h3 class="max-w-[7rem] truncate text-sm font-semibold text-slate-800">{{ source.name || L("未命名输入源", "Untitled Source") }}</h3>
        <span class="ui-pill ui-pill-subtle shrink-0">{{ sourceTypeLabel(source.kind) }}</span>
        <span v-if="!expanded && targetSummary" class="min-w-0 flex-1 truncate font-mono text-xs text-slate-500">{{ targetSummary }}</span>
      </div>
      <div class="flex shrink-0 items-center gap-2.5">
        <button type="button" class="relative inline-flex h-10 w-12 shrink-0 items-center justify-center rounded-full" role="switch" :aria-checked="source.enabled" :aria-label="source.enabled ? L('停用输入源', 'Disable source') : L('启用输入源', 'Enable source')" @click="$emit('toggle-enabled')">
          <span class="relative inline-flex h-6 w-11 items-center rounded-full transition" :class="source.enabled ? 'bg-primary' : 'bg-slate-300'">
            <span class="absolute left-[2px] top-[2px] h-5 w-5 rounded-full bg-white shadow transition" :class="source.enabled ? 'translate-x-5' : 'translate-x-0'"></span>
          </span>
        </button>
        <button type="button" class="ui-button ui-button-ghost flex h-10 w-10 items-center justify-center p-0" :aria-expanded="expanded" :aria-label="expanded ? L('收起', 'Collapse') : L('展开', 'Expand')" :title="expanded ? L('收起', 'Collapse') : L('展开', 'Expand')" @click.stop="$emit('toggle-expanded')">
          <PhCaretUp v-if="expanded" size="16" />
          <PhCaretDown v-else size="16" />
        </button>
        <button
          type="button"
          class="ui-button ui-button-ghost flex h-10 w-10 items-center justify-center p-0"
          :aria-label="L('{name} 更多操作', 'More actions for {name}', { name: source.name || L('输入源', 'Source') })"
          :aria-expanded="menuOpen"
          :title="L('更多操作', 'More actions')"
          @click.stop="$emit('toggle-menu', $event)"
        >
          <PhDotsThreeVertical size="20" />
        </button>
      </div>
    </div>

    <div v-if="!expanded && !leaving && previewState && previewVisible" class="mt-2 rounded-lg border border-slate-200 bg-slate-50 px-3 py-2 text-sm text-slate-600">
      <p>{{ previewSummary }}</p>
      <p class="mt-1 truncate font-mono text-xs text-slate-500">{{ (previewState?.entries || []).join(", ") }}</p>
    </div>

    <Transition name="ui-reveal" @before-leave="onBodyBeforeLeave" @leave="onBodyLeave" @after-leave="onBodyAfterLeave" @leave-cancelled="onBodyLeaveCancelled" @enter="$emit('body-enter')" @after-enter="$emit('body-after-enter')">
      <div v-if="expanded" class="mt-3 overflow-hidden">
        <div class="border-t border-slate-100 pt-3">
          <div class="min-w-0">
            <label class="block text-xs text-slate-500">{{ L("名称（可选）", "Name (Optional)") }}</label>
            <input v-model="source.name" type="text" :placeholder="L('输入源名称', 'Source name')" class="ui-field mt-1 h-11" @input="$emit('name-input', $event)" @blur="$emit('name-blur')" />
          </div>

          <div class="mt-4">
            <label class="block text-xs text-slate-500">{{ sourceFieldLabel(source.kind) }}</label>
            <textarea
              v-if="source.kind === 'inline'"
              v-model="source.content"
              rows="5"
              :placeholder="L('# 支持注释和域名\n1.1.1.1 # inline note\nexample.com', '# Supports comments and hostnames\n1.1.1.1 # inline note\nexample.com')"
              class="ui-field mt-1 min-h-28 font-mono"
              @input="$emit('text-input', $event)"
              @blur="$emit('field-blur')"
            />
            <div v-else-if="source.kind === 'file'" class="mt-1 flex gap-2">
              <input v-model="source.path" type="text" placeholder="/data/cfips/ip.txt" class="ui-field h-11 min-w-0 flex-1 font-mono" @input="$emit('text-input', $event)" @blur="$emit('field-blur')" />
              <button type="button" class="ui-button ui-button-ghost h-11 px-3" @click="$emit('select-file')">
                <PhFolderOpen size="18" />
                {{ L("选择", "Choose") }}
              </button>
            </div>
            <div v-else class="mt-1 flex flex-col gap-2 sm:flex-row">
              <input
                v-model="source.url"
                type="text"
                :placeholder="L('https://example.com/ips.txt 或 example.com/ips.txt', 'https://example.com/ips.txt or example.com/ips.txt')"
                class="ui-field h-11 min-w-0 flex-1 font-mono"
                @input="$emit('text-input', $event)"
                @blur="$emit('field-blur')"
                @change="$emit('field-blur')"
              />
              <button v-if="sourceCdnSwitch(source)" type="button" class="ui-button ui-button-ghost h-11 px-3" @click="$emit('toggle-cdn')">
                {{ sourceCdnSwitch(source)?.label }}
              </button>
            </div>
          </div>

          <details class="ui-collapse mt-4 rounded-xl border border-slate-200 bg-slate-50 px-3 py-3">
            <summary class="cursor-pointer text-sm text-slate-600">{{ L("更多设置（类型）", "More Settings (Type)") }}</summary>
            <label class="mt-3 block">
              <span class="ui-label">{{ L("输入源类型", "Source Type") }}</span>
              <select v-model="source.kind" class="ui-field h-11" @change="$emit('kind-change')">
                <option value="inline">{{ L("手动输入", "Inline") }}</option>
                <option value="url">{{ L("URL 列表", "URL List") }}</option>
                <option value="file">{{ L("本地文件", "Local File") }}</option>
              </select>
            </label>
          </details>

          <div class="mt-4 flex items-center justify-between gap-2">
            <button type="button" class="ui-button ui-button-ghost flex-1 px-3" :disabled="previewDisabled" @click="$emit('toggle-preview')">
              <PhEye size="16" />
              {{ previewButtonLabel }}
            </button>
            <button type="button" :aria-label="L('删除输入源', 'Delete source')" :title="L('删除输入源', 'Delete source')" class="ui-button ui-button-ghost h-11 w-11 shrink-0 p-0" @click.stop="$emit('remove')">
              <PhTrash size="18" />
            </button>
          </div>

          <div v-if="previewState && previewVisible" class="mt-4 rounded-xl border border-slate-200 bg-white px-3 py-3">
            <p class="text-xs text-slate-500">{{ L("预览结果 · 共 {count} 条", "Preview · {count} items", { count: previewState?.totalCount || 0 }) }}</p>
            <div class="mt-3 flex flex-wrap gap-2">
              <code v-for="entry in previewState?.entries || []" :key="entry" class="break-all rounded-lg border border-slate-200 bg-slate-50 px-2 py-1 text-xs text-slate-700">
                {{ entry }}
              </code>
            </div>
            <div v-if="(previewState?.warnings || []).length > 0" class="mt-3 space-y-1 text-xs text-amber-600">
              <p v-for="warning in previewState?.warnings || []" :key="warning" class="break-all">{{ warning }}</p>
            </div>
          </div>

          <p class="mt-3 text-xs text-slate-500">{{ source.enabled ? L("任务启动时参与读取", "Included when task starts") : L("任务启动时跳过", "Skipped when task starts") }}</p>
        </div>
      </div>
    </Transition>
    <SourceFeedback :source="source" :collapsed="!expanded" :untouched="untouched" :duplicate="duplicate" :busy="Boolean(requestState)" :error="error" :preview="previewState" />
  </article>
</template>
