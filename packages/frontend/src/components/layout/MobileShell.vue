<script setup vapor lang="ts">
import { ref, watch, type Component } from "vue";
import IconPhDatabase from "~icons/ph/database";
import IconPhDatabaseFill from "~icons/ph/database-fill";
import IconPhGear from "~icons/ph/gear";
import IconPhGearFill from "~icons/ph/gear-fill";
import IconPhGlobeHemisphereWest from "~icons/ph/globe-hemisphere-west";
import IconPhGlobeHemisphereWestFill from "~icons/ph/globe-hemisphere-west-fill";
import IconPhSquaresFour from "~icons/ph/squares-four";
import IconPhSquaresFourFill from "~icons/ph/squares-four-fill";
import IconPhTable from "~icons/ph/table";
import IconPhTableFill from "~icons/ph/table-fill";
import SaveStatus from "../ui/SaveStatus.vue";
import { L } from "../../lib/i18n";
import type { ViewName } from "../../lib/app/types";

interface RouteItem {
  copy: string;
  id: ViewName;
  shortLabel: string;
  title: string;
}

const { routeTitle, saveState, selectedView, views } = defineProps<{
  routeTitle: string;
  saveState: "error" | "idle" | "pending" | "saved" | "saving";
  selectedView: ViewName;
  views: RouteItem[];
}>();

const mobileMain = ref<HTMLElement | null>(null);
watch(
  () => selectedView,
  () => {
    if (mobileMain.value) mobileMain.value.scrollTop = 0;
  },
);
const emit = defineEmits<{
  (event: "change-view", view: ViewName): void;
}>();

const iconMap: Record<ViewName, { fill: Component; regular: Component }> = {
  dashboard: { fill: IconPhSquaresFourFill, regular: IconPhSquaresFour },
  dns: { fill: IconPhGlobeHemisphereWestFill, regular: IconPhGlobeHemisphereWest },
  results: { fill: IconPhTableFill, regular: IconPhTable },
  settings: { fill: IconPhGearFill, regular: IconPhGear },
  sources: { fill: IconPhDatabaseFill, regular: IconPhDatabase },
};
</script>

<template>
  <div class="theme-shell app-screen flex flex-col overflow-hidden lg:hidden">
    <header class="theme-header mobile-header z-40 flex shrink-0 flex-col justify-center gap-2 border-b shadow-sm">
      <div class="flex items-center justify-between gap-3">
        <div class="flex min-w-0 items-center">
          <img src="/favicon.png" alt="" class="mr-2 h-6 w-6 shrink-0 rounded-md" />
          <span class="truncate font-bold text-ink">{{ routeTitle }}</span>
        </div>
        <SaveStatus :state="saveState" />
      </div>
    </header>

    <main ref="mobileMain" class="mobile-main no-scrollbar relative min-h-0 flex-1 overflow-y-auto">
      <div class="mx-auto w-full max-w-[52rem] p-4 md:p-5">
        <div class="page-transition-content">
          <slot />
        </div>
      </div>
    </main>

    <nav class="theme-nav pb-safe px-safe z-50 flex min-h-16 shrink-0 items-center justify-around border-t" :aria-label="L('底部导航', 'Mobile navigation')">
      <button v-for="view in views" :key="view.id" :class="selectedView === view.id ? 'text-primary' : 'text-ink-faint'" class="flex min-h-16 flex-1 flex-col items-center justify-center gap-1 py-2" type="button" :aria-current="selectedView === view.id ? 'page' : undefined" @click="emit('change-view', view.id)">
        <component :is="selectedView === view.id ? iconMap[view.id].fill : iconMap[view.id].regular" width="24" height="24" aria-hidden="true" />
        <span class="text-[11px] font-medium">{{ view.shortLabel }}</span>
      </button>
    </nav>
  </div>
</template>

<style scoped></style>
