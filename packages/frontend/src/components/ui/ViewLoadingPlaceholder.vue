<script setup vapor lang="ts">
import UiCard from "./UiCard.vue";
</script>

<template>
  <div class="space-y-4" aria-busy="true">
    <UiCard padding="md" class="space-y-3">
      <div class="h-4 w-32 animate-pulse rounded-full bg-surface-muted"></div>
      <div class="h-3 w-64 max-w-full animate-pulse rounded-full bg-surface-muted"></div>
    </UiCard>
    <UiCard padding="md" class="space-y-3">
      <div class="h-9 w-full animate-pulse rounded-control bg-surface-muted"></div>
      <div class="h-20 w-full animate-pulse rounded-control bg-surface-muted"></div>
      <div class="h-20 w-full animate-pulse rounded-control bg-surface-muted"></div>
    </UiCard>
  </div>
</template>
