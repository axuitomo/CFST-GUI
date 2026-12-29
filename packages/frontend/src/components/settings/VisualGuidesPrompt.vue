<script setup vapor lang="ts">
import { L } from "../../lib/i18n";
import { dismissVisualGuidesPrompt, setVisualGuidesEnabled, visualGuidesPrompted } from "../../composables/useVisualGuides";
import UiButton from "../ui/UiButton.vue";
import UiCard from "../ui/UiCard.vue";
import VisualGuidesSample from "./VisualGuidesSample.vue";
</script>

<template>
  <UiCard v-if="!visualGuidesPrompted" tone="info" padding="sm" class="space-y-3" role="region" :aria-label="L('可视图样引导', 'Visual guides prompt')">
    <div class="space-y-1">
      <p class="text-sm font-semibold text-ink">{{ L("是否开启可视图样？", "Enable visual guides?") }}</p>
      <p class="text-xs leading-relaxed text-ink-secondary">
        {{
          L(
            "下方为可直接拖动的交互示例：开启后会在延迟时间轴、测量窗口和速度阈值区间中显示色带与滑块。此询问仅显示一次，之后不再弹出，可随时在「设置 → 外观与主题 → 可视图样」中切换。",
            "Try the interactive sample below: enabling shows zone bars and sliders on latency axis and speed/window ranges. Shown once only; change anytime under Settings → Appearance → Visual Guides.",
          )
        }}
      </p>
    </div>

    <VisualGuidesSample />

    <div class="flex flex-wrap items-center justify-end gap-2">
      <UiButton variant="ghost" size="sm" @click="dismissVisualGuidesPrompt">{{ L("保持精简（不再提示）", "Keep compact (don't ask again)") }}</UiButton>
      <UiButton variant="primary" size="sm" @click="setVisualGuidesEnabled(true)">{{ L("开启可视图样", "Enable visual guides") }}</UiButton>
    </div>
  </UiCard>
</template>
