<script setup vapor lang="ts">
import { computed, nextTick, onBeforeUnmount, onMounted, ref, watch } from "vue";
import { appDialogState, resolveAppDialog, setAppDialogMounted } from "../../composables/useAppDialog";
import { registerAndroidGlobalLayer } from "../../composables/useAndroidBackHandler";
import { isImeComposing } from "../../lib/app/ime";
import UiButton, { type UiButtonInstance, type UiButtonVariant } from "./UiButton.vue";
import UiCard from "./UiCard.vue";

const props = withDefaults(
  defineProps<{
    cancelText?: string;
    confirmText?: string;
    controlled?: boolean;
    message?: string;
    open?: boolean;
    secondaryText?: string;
    title?: string;
    tone?: "danger" | "primary" | "warning";
  }>(),
  {
    cancelText: undefined,
    confirmText: undefined,
    controlled: false,
    message: undefined,
    open: false,
    secondaryText: undefined,
    title: undefined,
    tone: "primary",
  },
);

const emit = defineEmits<{
  (event: "cancel"): void;
  (event: "confirm"): void;
  (event: "secondary"): void;
}>();

const overlayRef = ref<HTMLElement | null>(null);
const inputRef = ref<HTMLInputElement | null>(null);
const confirmBtnRef = ref<UiButtonInstance | null>(null);
const composingInput = ref(false);
let previousFocus: HTMLElement | null = null;
let unregisterAndroidBack: (() => void) | null = null;

const isControlled = computed(() => props.controlled);
const dialogOpen = computed(() => (isControlled.value ? props.open : appDialogState.open));
const dialogKind = computed(() => (isControlled.value ? "confirm" : appDialogState.kind));
const dialogTitle = computed(() => (isControlled.value ? (props.title ?? "") : appDialogState.title));
const dialogMessage = computed(() => (isControlled.value ? (props.message ?? "") : appDialogState.message));
const dialogConfirmText = computed(() => (isControlled.value ? (props.confirmText ?? "") : appDialogState.confirmText));
const dialogCancelText = computed(() => (isControlled.value ? (props.cancelText ?? "") : appDialogState.cancelText));
const dialogSecondaryText = computed(() => (isControlled.value ? (props.secondaryText ?? "") : appDialogState.secondaryText));
const dialogTone = computed(() => (isControlled.value ? props.tone : appDialogState.tone));

const confirmButtonVariant = computed<UiButtonVariant>(() => {
  if (dialogTone.value === "danger") {
    return "danger";
  }
  if (dialogTone.value === "warning") {
    return "warning";
  }
  return "primary";
});

function closeWithResult(result: boolean | "cancel" | "secondary") {
  if (isControlled.value) {
    if (result === true) emit("confirm");
    else if (result === "secondary") emit("secondary");
    else emit("cancel");
    return;
  }
  resolveAppDialog(result);
}

function getFocusableElements(): HTMLElement[] {
  const dialogEl = overlayRef.value?.querySelector<HTMLElement>('[role="dialog"]');
  if (!dialogEl) return [];
  const candidates = dialogEl.querySelectorAll<HTMLElement>('a[href], button:not([disabled]), input:not([disabled]), select:not([disabled]), textarea:not([disabled]), [tabindex]:not([tabindex="-1"])');
  return Array.from(candidates).filter((el) => el.offsetParent !== null || el === document.activeElement);
}

function trapTabKey(event: KeyboardEvent) {
  const focusables = getFocusableElements();
  if (focusables.length === 0) {
    event.preventDefault();
    return;
  }
  const first = focusables[0];
  const last = focusables[focusables.length - 1];
  const active = document.activeElement as HTMLElement | null;
  const dialogEl = overlayRef.value?.querySelector<HTMLElement>('[role="dialog"]');
  if (!active || !dialogEl?.contains(active)) {
    event.preventDefault();
    (event.shiftKey ? last : first).focus();
    return;
  }
  if (event.shiftKey && active === first) {
    event.preventDefault();
    last.focus();
  } else if (!event.shiftKey && active === last) {
    event.preventDefault();
    first.focus();
  }
}

function syncDialogBackLayer(open: boolean) {
  if (open) {
    if (!unregisterAndroidBack) {
      unregisterAndroidBack = registerAndroidGlobalLayer(() => {
        if (!dialogOpen.value) {
          return false;
        }
        closeWithResult(false);
        return true;
      });
    }
    return;
  }
  unregisterAndroidBack?.();
  unregisterAndroidBack = null;
}

watch(dialogOpen, async (open) => {
  syncDialogBackLayer(open);
  composingInput.value = false;
  if (open) {
    previousFocus = document.activeElement instanceof HTMLElement ? document.activeElement : null;
    await nextTick();
    if (dialogKind.value === "prompt") {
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
});

function handleKeydown(event: KeyboardEvent) {
  if (!dialogOpen.value || isImeComposing(event)) {
    return;
  }
  if (event.key === "Escape") {
    event.preventDefault();
    event.stopPropagation();
    closeWithResult(false);
    return;
  }
  if (event.key === "Tab") {
    trapTabKey(event);
  }
}

function handleSubmit() {
  if (composingInput.value) {
    return;
  }
  closeWithResult(true);
}

onMounted(() => {
  if (!isControlled.value) {
    setAppDialogMounted(true);
  }
  window.addEventListener("keydown", handleKeydown, true);
  syncDialogBackLayer(dialogOpen.value);
});

onBeforeUnmount(() => {
  unregisterAndroidBack?.();
  unregisterAndroidBack = null;
  window.removeEventListener("keydown", handleKeydown, true);
  if (!isControlled.value) {
    setAppDialogMounted(false);
  }
});
</script>

<template>
  <Teleport to="body">
    <div v-if="dialogOpen" ref="overlayRef" class="safe-overlay-pad fixed inset-0 z-[100] flex items-center justify-center bg-scrim backdrop-blur-[1px]" role="presentation" @pointerdown.self="closeWithResult(false)">
      <UiCard as="section" padding="none" class="shadow-panel max-h-full w-full max-w-md overflow-y-auto p-5" role="dialog" aria-modal="true" :aria-label="dialogTitle">
        <h2 class="text-base font-semibold text-ink">{{ dialogTitle }}</h2>
        <p v-if="dialogMessage" class="mt-2 whitespace-pre-line text-sm leading-6 text-ink-secondary">
          {{ dialogMessage }}
        </p>

        <form v-if="dialogKind === 'prompt'" class="mt-4" @submit.prevent="handleSubmit">
          <input ref="inputRef" v-model="appDialogState.inputValue" :type="appDialogState.inputType" :placeholder="appDialogState.placeholder" class="ui-field h-11" autocomplete="off" @compositionstart="composingInput = true" @compositionend="composingInput = false" />
          <div class="mt-5 flex justify-end gap-2">
            <UiButton variant="ghost" @click="closeWithResult(false)">
              {{ dialogCancelText }}
            </UiButton>
            <UiButton type="submit" :variant="confirmButtonVariant">
              {{ dialogConfirmText }}
            </UiButton>
          </div>
        </form>

        <div v-else class="mt-5 flex flex-wrap justify-end gap-2">
          <UiButton variant="ghost" @click="closeWithResult('cancel')">
            {{ dialogCancelText }}
          </UiButton>
          <UiButton v-if="dialogSecondaryText" variant="secondary" @click="closeWithResult('secondary')">
            {{ dialogSecondaryText }}
          </UiButton>
          <UiButton ref="confirmBtnRef" :variant="confirmButtonVariant" @click="closeWithResult(true)">
            {{ dialogConfirmText }}
          </UiButton>
        </div>
      </UiCard>
    </div>
  </Teleport>
</template>
