<script setup vapor lang="ts">
import { ref } from "vue";
import Stage3SpeedAxis from "./Stage3SpeedAxis.vue";

const previewPrimary = ref(15);
const previewFallback = ref(5);
</script>

<template>
  <Stage3SpeedAxis preview :primary-mbs="previewPrimary" :fallback-mbs="previewFallback" :success-limit="3" @update:primary-mbs="previewPrimary = $event" @update:fallback-mbs="previewFallback = $event" />
</template>
