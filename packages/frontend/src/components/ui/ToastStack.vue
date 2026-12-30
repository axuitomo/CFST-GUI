<script setup vapor lang="ts">
import type { ToastEntry } from "../../lib/app/types";

const { toasts } = defineProps<{
  toasts: ToastEntry[];
}>();

const emit = defineEmits<{
  (event: "dismiss", id: number): void;
}>();

function handleAction(toast: ToastEntry) {
  toast.action?.onClick();
  emit("dismiss", toast.id);
}

function toneClass(tone: ToastEntry["tone"]) {
  if (tone === "success") {
    return "ui-toast ui-toast-success";
  }

  if (tone === "error") {
    return "ui-toast ui-toast-danger";
  }

  return "ui-toast ui-toast-info";
}
</script>

<template>
  <div class="pointer-events-none fixed left-[max(1rem,var(--cfst-safe-left))] right-[max(1rem,var(--cfst-safe-right))] top-[calc(var(--cfst-mobile-header-height)+0.75rem)] z-[80] flex flex-col gap-2 lg:inset-x-auto lg:right-6 lg:top-auto lg:bottom-6 lg:w-80">
    <TransitionGroup name="toast">
      <div v-for="toast in toasts" :key="toast.id" :class="toneClass(toast.tone)" class="pointer-events-auto flex cursor-pointer items-center justify-between gap-3 rounded-card px-4 py-3 text-sm font-medium" role="status" @click="emit('dismiss', toast.id)">
        <span class="min-w-0 flex-1 break-words">{{ toast.message }}</span>
        <button v-if="toast.action" type="button" class="shrink-0 rounded-control border border-current/25 px-2.5 py-1 text-xs font-semibold transition hover:bg-surface-hover" @click.stop="handleAction(toast)">
          {{ toast.action.label }}
        </button>
      </div>
    </TransitionGroup>
  </div>
</template>

<style scoped>
.toast-enter-active,
.toast-leave-active {
  transition: all 0.25s ease;
}

.toast-enter-from,
.toast-leave-to {
  opacity: 0;
  transform: translateY(-8px);
}

@media (min-width: 1024px) {
  .toast-enter-from,
  .toast-leave-to {
    transform: translateX(20px);
  }
}
</style>
