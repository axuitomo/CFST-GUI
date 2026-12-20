<script setup vapor lang="ts">
import { computed, nextTick, onBeforeUnmount, onMounted, ref, watch } from "vue";
import { PhCheck, PhCopy, PhMagnifyingGlass, PhX } from "@phosphor-icons/vue";
import { registerAndroidGlobalLayer } from "../../composables/useAndroidBackHandler";
import { copyTextToClipboard } from "../../lib/app/clipboard";
import { isImeComposing } from "../../lib/app/ime";
import { L } from "../../lib/i18n";
import { filterLegalLines, LICENSE_METADATA, type LegalDocumentKind } from "./aboutMetadata";

const props = defineProps<{
  kind: LegalDocumentKind;
  open: boolean;
}>();

const emit = defineEmits<{
  (event: "close"): void;
}>();

const searchInputRef = ref<HTMLInputElement | null>(null);
const closeBtnRef = ref<HTMLButtonElement | null>(null);
const searchQuery = ref("");
const loading = ref(false);
const errorMessage = ref("");
const copied = ref(false);
const documents = ref<Partial<Record<LegalDocumentKind, string>>>({});

let previousFocus: HTMLElement | null = null;
let unregisterAndroidBack: (() => void) | null = null;
let copyResetTimer: ReturnType<typeof setTimeout> | null = null;

const documentTitle = computed(() => (props.kind === "license" ? L("项目许可证 (GNU GPL v3.0)", "Project License (GNU GPL v3.0)") : L("第三方许可证声明", "Third-Party Notices")));
const documentPath = computed(() => (props.kind === "license" ? LICENSE_METADATA.licensePath : LICENSE_METADATA.noticesPath));
const rawText = computed(() => documents.value[props.kind] || "");
const filtered = computed(() => {
  if (props.kind !== "notices") {
    return { matchCount: null, text: rawText.value };
  }
  return filterLegalLines(rawText.value, searchQuery.value);
});

async function loadDocument(force = false) {
  const kind = props.kind;
  if (!force && documents.value[kind]) {
    errorMessage.value = "";
    return;
  }
  loading.value = true;
  errorMessage.value = "";
  try {
    const response = await fetch(documentPath.value, { cache: "no-cache" });
    if (!response.ok) {
      throw new Error(`HTTP ${response.status}`);
    }
    const text = await response.text();
    documents.value = {
      ...documents.value,
      [kind]: text,
    };
  } catch (error) {
    errorMessage.value = error instanceof Error ? error.message : String(error);
  } finally {
    loading.value = false;
  }
}

async function copyCurrentDocument() {
  if (!rawText.value) {
    return;
  }
  const ok = await copyTextToClipboard(rawText.value);
  if (!ok) {
    return;
  }
  copied.value = true;
  if (copyResetTimer) {
    clearTimeout(copyResetTimer);
  }
  copyResetTimer = setTimeout(() => {
    copied.value = false;
  }, 2000);
}

function syncBackLayer(isOpen: boolean) {
  if (isOpen) {
    if (!unregisterAndroidBack) {
      unregisterAndroidBack = registerAndroidGlobalLayer(() => {
        if (!props.open) {
          return false;
        }
        emit("close");
        return true;
      });
    }
    return;
  }
  unregisterAndroidBack?.();
  unregisterAndroidBack = null;
}

watch(
  () => [props.open, props.kind] as const,
  async ([isOpen]) => {
    syncBackLayer(isOpen);
    copied.value = false;
    searchQuery.value = "";
    if (!isOpen) {
      if (previousFocus && previousFocus.isConnected) {
        previousFocus.focus({ preventScroll: true });
      }
      previousFocus = null;
      return;
    }
    previousFocus = document.activeElement instanceof HTMLElement ? document.activeElement : null;
    void loadDocument();
    await nextTick();
    if (props.kind === "notices") {
      searchInputRef.value?.focus();
    } else {
      closeBtnRef.value?.focus();
    }
  },
);

function handleKeydown(event: KeyboardEvent) {
  if (!props.open || isImeComposing(event)) {
    return;
  }
  if (event.key === "Escape") {
    event.preventDefault();
    event.stopPropagation();
    emit("close");
  }
}

onMounted(() => {
  window.addEventListener("keydown", handleKeydown, true);
  syncBackLayer(props.open);
});

onBeforeUnmount(() => {
  if (copyResetTimer) {
    clearTimeout(copyResetTimer);
  }
  unregisterAndroidBack?.();
  unregisterAndroidBack = null;
  window.removeEventListener("keydown", handleKeydown, true);
});
</script>

<template>
  <Teleport to="body">
    <div v-if="open" class="safe-overlay-pad fixed inset-0 z-[100] flex items-center justify-center bg-slate-950/50 backdrop-blur-[1px]" role="presentation" @pointerdown.self="$emit('close')">
      <section class="ui-card shadow-panel flex max-h-full w-full max-w-3xl flex-col overflow-hidden rounded-2xl" role="dialog" aria-modal="true" :aria-label="documentTitle">
        <header class="flex items-start justify-between gap-3 border-b border-[var(--border-default)] px-4 py-3.5 sm:px-5">
          <div class="min-w-0">
            <h2 class="text-base font-semibold text-[var(--text-primary)]">{{ documentTitle }}</h2>
            <p class="mt-0.5 font-mono text-xs text-[var(--text-muted)]">{{ documentPath.slice(1) }}</p>
          </div>
          <div class="flex shrink-0 items-center gap-2">
            <button type="button" class="ui-button ui-button-ghost px-3 py-1.5 text-xs" :disabled="loading || !rawText" @click="copyCurrentDocument">
              <PhCheck v-if="copied" size="15" />
              <PhCopy v-else size="15" />
              {{ copied ? L("已复制", "Copied") : L("复制全文", "Copy All") }}
            </button>
            <button ref="closeBtnRef" type="button" class="ui-button ui-button-ghost px-2.5 py-1.5 text-xs" :aria-label="L('关闭', 'Close')" @click="$emit('close')">
              <PhX size="16" />
              {{ L("关闭", "Close") }}
            </button>
          </div>
        </header>

        <div v-if="kind === 'notices' && rawText" class="border-b border-[var(--border-subtle)] px-4 py-2.5 sm:px-5">
          <div class="relative flex items-center">
            <PhMagnifyingGlass class="pointer-events-none absolute left-3 text-[var(--text-faint)]" size="15" />
            <input ref="searchInputRef" v-model="searchQuery" type="search" class="ui-field pl-9" :placeholder="L('按包名、模块名或协议关键字筛选（如 vue / go / MIT）...', 'Filter by package, module, or license...')" />
          </div>
          <p v-if="filtered.matchCount !== null" class="mt-1.5 text-xs text-[var(--text-muted)]">
            {{ L("匹配 {count} 行", "{count} matching line(s)", { count: filtered.matchCount }) }}
          </p>
        </div>

        <div class="min-h-0 flex-1 overflow-auto p-4 sm:p-5">
          <p v-if="loading" class="py-8 text-center text-sm text-[var(--text-muted)]">{{ L("正在读取许可证文本...", "Loading license text...") }}</p>
          <div v-else-if="errorMessage" class="ui-tone-card-danger rounded-xl border p-4 text-sm">
            <p class="ui-tone-text-danger font-medium">{{ L("读取失败：{error}", "Failed to load: {error}", { error: errorMessage }) }}</p>
            <button type="button" class="ui-button ui-button-ghost mt-3 px-3 py-1.5 text-xs" @click="loadDocument(true)">{{ L("重试", "Retry") }}</button>
          </div>
          <p v-else-if="filtered.matchCount === 0" class="py-8 text-center text-sm text-[var(--text-muted)]">{{ L("没有匹配的记录。", "No matching entries.") }}</p>
          <pre v-else class="overflow-x-auto whitespace-pre-wrap break-words rounded-xl border border-[var(--border-default)] bg-[var(--code-bg)] p-3.5 font-mono text-xs leading-relaxed text-[var(--code-text)]">{{ filtered.text }}</pre>
        </div>
      </section>
    </div>
  </Teleport>
</template>
