<script setup vapor lang="ts">
import { computed, nextTick, onBeforeUnmount, onMounted, ref, watch } from "vue";
import { appDialogState, resolveAppDialog, setAppDialogMounted } from "../../composables/useAppDialog";
import { registerAndroidGlobalLayer } from "../../composables/useAndroidBackHandler";
import { isImeComposing } from "../../lib/app/ime";

const inputRef = ref<HTMLInputElement | null>(null);
const confirmBtnRef = ref<HTMLButtonElement | null>(null);
const composingInput = ref(false);
let previousFocus: HTMLElement | null = null;
let unregisterAndroidBack: (() => void) | null = null;

const confirmButtonClass = computed(() => {
  if (appDialogState.tone === "danger") {
    return "ui-button ui-button-danger";
  }
  if (appDialogState.tone === "warning") {
    return "ui-button ui-button-warning";
  }
  return "ui-button ui-button-primary";
});

function syncDialogBackLayer(open: boolean) {
  if (open) {
    if (!unregisterAndroidBack) {
      unregisterAndroidBack = registerAndroidGlobalLayer(() => {
        if (!appDialogState.open) {
          return false;
        }
        resolveAppDialog(false);
        return true;
      });
    }
    return;
  }
  unregisterAndroidBack?.();
  unregisterAndroidBack = null;
}

watch(
  () => appDialogState.open,
  async (open) => {
    syncDialogBackLayer(open);
    composingInput.value = false;
    if (open) {
      previousFocus = document.activeElement instanceof HTMLElement ? document.activeElement : null;
      await nextTick();
      if (appDialogState.kind === "prompt") {
        inputRef.value?.focus();
        inputRef.value?.select();
      } else {
        confirmBtnRef.value?.focus();
      }
      return;
    }
    if (previousFocus && previousFocus.isConnected) {
      previousFocus.focus({ preventScroll: true });
    }
    previousFocus = null;
  },
);

function handleKeydown(event: KeyboardEvent) {
  if (!appDialogState.open || isImeComposing(event)) {
    return;
  }
  if (event.key === "Escape") {
    event.preventDefault();
    event.stopPropagation();
    resolveAppDialog(false);
  }
}

function handleSubmit() {
  if (composingInput.value) {
    return;
  }
  resolveAppDialog(true);
}

onMounted(() => {
  setAppDialogMounted(true);
  window.addEventListener("keydown", handleKeydown, true);
  syncDialogBackLayer(appDialogState.open);
});

onBeforeUnmount(() => {
  unregisterAndroidBack?.();
  unregisterAndroidBack = null;
  window.removeEventListener("keydown", handleKeydown, true);
  setAppDialogMounted(false);
});
</script>

<template>
  <Teleport to="body">
    <div v-if="appDialogState.open" class="safe-overlay-pad fixed inset-0 z-[100] flex items-center justify-center bg-slate-950/45 backdrop-blur-[1px]" role="presentation" @pointerdown.self="resolveAppDialog(false)">
      <section class="ui-card shadow-panel max-h-full w-full max-w-md overflow-y-auto rounded-2xl p-5" role="dialog" aria-modal="true" :aria-label="appDialogState.title">
        <h2 class="text-base font-semibold text-slate-900">{{ appDialogState.title }}</h2>
        <p v-if="appDialogState.message" class="mt-2 whitespace-pre-line text-sm leading-6 text-slate-600">
          {{ appDialogState.message }}
        </p>

        <form v-if="appDialogState.kind === 'prompt'" class="mt-4" @submit.prevent="handleSubmit">
          <input ref="inputRef" v-model="appDialogState.inputValue" :type="appDialogState.inputType" :placeholder="appDialogState.placeholder" class="ui-field h-11" autocomplete="off" @compositionstart="composingInput = true" @compositionend="composingInput = false" />
          <div class="mt-5 flex justify-end gap-2">
            <button type="button" class="ui-button ui-button-ghost" @click="resolveAppDialog(false)">
              {{ appDialogState.cancelText }}
            </button>
            <button type="submit" :class="confirmButtonClass">
              {{ appDialogState.confirmText }}
            </button>
          </div>
        </form>

        <div v-else class="mt-5 flex flex-wrap justify-end gap-2">
          <button type="button" class="ui-button ui-button-ghost" @click="resolveAppDialog('cancel')">
            {{ appDialogState.cancelText }}
          </button>
          <button v-if="appDialogState.secondaryText" type="button" class="ui-button ui-button-secondary" @click="resolveAppDialog('secondary')">
            {{ appDialogState.secondaryText }}
          </button>
          <button ref="confirmBtnRef" type="button" :class="confirmButtonClass" @click="resolveAppDialog(true)">
            {{ appDialogState.confirmText }}
          </button>
        </div>
      </section>
    </div>
  </Teleport>
</template>
