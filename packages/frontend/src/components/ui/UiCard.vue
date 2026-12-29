<script setup vapor lang="ts">
import { computed } from "vue";

export type UiCardTone = "default" | "subtle" | "success" | "warning" | "danger" | "info";
export type UiCardPadding = "none" | "sm" | "md";

const props = withDefaults(
  defineProps<{
    as?: "div" | "section" | "article" | "details";
    open?: boolean;
    padding?: UiCardPadding;
    tone?: UiCardTone;
  }>(),
  {
    as: "div",
    open: undefined,
    padding: "md",
    tone: "default",
  },
);

const cardClasses = computed(() => {
  const base = props.tone === "subtle" ? "ui-card-subtle" : props.tone === "default" ? "ui-card" : `ui-card ui-tone-card-${props.tone}`;
  const pad = props.padding === "none" ? "" : props.padding === "sm" ? "p-3" : "p-4 md:p-5";
  return [base, pad];
});
</script>

<template>
  <section v-if="props.as === 'section'" :class="cardClasses">
    <slot />
  </section>
  <article v-else-if="props.as === 'article'" :class="cardClasses">
    <slot />
  </article>
  <details v-else-if="props.as === 'details'" :open="props.open" :class="cardClasses">
    <slot />
  </details>
  <div v-else :class="cardClasses">
    <slot />
  </div>
</template>
