<script setup vapor lang="ts">
const props = withDefaults(
  defineProps<{
    compact?: boolean;
    description?: string;
    title: string;
  }>(),
  {
    compact: false,
    description: "",
  },
);
</script>

<template>
  <div class="flex flex-col items-center justify-center rounded-card border border-dashed border-line bg-surface-soft text-center" :class="props.compact ? 'px-3 py-3' : 'px-4 py-6'">
    <p class="text-sm font-medium text-ink-secondary">{{ props.title }}</p>
    <p v-if="props.description" class="mt-1 max-w-md text-xs text-ink-muted">{{ props.description }}</p>
    <div v-if="$slots.actions" class="mt-3 flex flex-wrap items-center justify-center gap-2">
      <slot name="actions" />
    </div>
  </div>
</template>
