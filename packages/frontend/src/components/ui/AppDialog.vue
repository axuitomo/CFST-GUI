<script setup vapor lang="ts">
import { computed, nextTick, onBeforeUnmount, onMounted, ref, watch } from "vue";
import { appDialogState, resolveAppDialog, setAppDialogMounted } from "../../composables/useAppDialog";
import { registerAndroidGlobalLayer } from "../../composables/useAndroidBackHandler";
import { isImeComposing } from "../../lib/app/ime";
import UiButton, { type UiButtonInstance, type UiButtonVariant } from "./UiButton.vue";
import UiCard from "./UiCard.vue";

const inputRef = ref<HTMLInputElement | null>(null);
const confirmBtnRef = ref<UiButtonInstance | null>(null);
const composingInput = ref(false);
let previousFocus: HTMLElement | null = null;
let unregisterAndroidBack: (() => void) | null = null;

const confirmButtonVariant = computed<UiButtonVariant>(() => {
  if (appDialogState.tone === "danger") {
    return "danger";
  }
  if (appDialogState.tone === "warning") {
    return "warning";
  }
  return "primary";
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
    <div v-if="appDialogState.open" class="safe-overlay-pad fixed inset-0 z-[100] flex items-center justify-center bg-scrim backdrop-blur-[1px]" role="presentation" @pointerdown.self="resolveAppDialog(false)">
      <UiCard as="section" padding="none" class="shadow-panel max-h-full w-full max-w-md overflow-y-auto p-5" role="dialog" aria-modal="true" :aria-label="appDialogState.title">
        <h2 class="text-base font-semibold text-ink">{{ appDialogState.title }}</h2>
        <p v-if="appDialogState.message" class="mt-2 whitespace-pre-line text-sm leading-6 text-ink-secondary">
          {{ appDialogState.message }}
        </p>

        <form v-if="appDialogState.kind === 'prompt'" class="mt-4" @submit.prevent="handleSubmit">
          <input ref="inputRef" v-model="appDialogState.inputValue" :type="appDialogState.inputType" :placeholder="appDialogState.placeholder" class="ui-field h-11" autocomplete="off" @compositionstart="composingInput = true" @compositionend="composingInput = false" />
          <div class="mt-5 flex justify-end gap-2">
            <UiButton variant="ghost" @click="resolveAppDialog(false)">
              {{ appDialogState.cancelText }}
            </UiButton>
            <UiButton type="submit" :variant="confirmButtonVariant">
              {{ appDialogState.confirmText }}
            </UiButton>
          </div>
        </form>

        <div v-else class="mt-5 flex flex-wrap justify-end gap-2">
          <UiButton variant="ghost" @click="resolveAppDialog('cancel')">
            {{ appDialogState.cancelText }}
          </UiButton>
          <UiButton v-if="appDialogState.secondaryText" variant="secondary" @click="resolveAppDialog('secondary')">
            {{ appDialogState.secondaryText }}
          </UiButton>
          <UiButton ref="confirmBtnRef" :variant="confirmButtonVariant" @click="resolveAppDialog(true)">
            {{ appDialogState.confirmText }}
          </UiButton>
        </div>
      </UiCard>
    </div>
  </Teleport>
</template>
