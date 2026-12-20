<script setup vapor lang="ts">
import { reactive } from "vue";

import { useAppRuntime } from "./app/useAppRuntime";
import AppViews from "./app/AppViews.vue";
import DesktopShell from "./components/layout/DesktopShell.vue";
import MobileShell from "./components/layout/MobileShell.vue";
import AndroidSelectSheet from "./components/ui/AndroidSelectSheet.vue";
import AppDialog from "./components/ui/AppDialog.vue";
import DesktopSelectPopover from "./components/ui/DesktopSelectPopover.vue";
import ToastStack from "./components/ui/ToastStack.vue";

const runtime = useAppRuntime();
const ctx = reactive(runtime);
const { selectedView, desktopLayout, routeTitles, saveState, visibleViews, changeSingleView, appInfo, androidSelectPicker, desktopSelectPicker, toasts, dismissToast, chooseAndroidSelectOption, closeAndroidSelectPicker, chooseDesktopSelectOption, closeDesktopSelectPicker } = runtime;
</script>

<template>
  <DesktopShell v-if="desktopLayout" :current-version="appInfo.current_version" :route-title="routeTitles[selectedView]" :save-state="saveState" :selected-view="selectedView" :views="visibleViews" @change-view="changeSingleView">
    <AppViews platform="desktop" :ctx="ctx" />
  </DesktopShell>

  <MobileShell v-else :route-title="routeTitles[selectedView]" :save-state="saveState" :selected-view="selectedView" :views="visibleViews" @change-view="changeSingleView">
    <AppViews platform="mobile" :ctx="ctx" />
  </MobileShell>

  <AndroidSelectSheet :open="androidSelectPicker.open" :options="androidSelectPicker.options" :title="androidSelectPicker.title" :value="androidSelectPicker.value" @choose="chooseAndroidSelectOption" @close="closeAndroidSelectPicker" />

  <DesktopSelectPopover
    :open="desktopSelectPicker.open"
    :anchor-el="desktopSelectPicker.anchorEl"
    :options="desktopSelectPicker.options"
    :popover-id="desktopSelectPicker.popoverId"
    :title="desktopSelectPicker.title"
    :value="desktopSelectPicker.value"
    @choose="chooseDesktopSelectOption"
    @close="closeDesktopSelectPicker"
  />

  <AppDialog />

  <ToastStack :toasts="toasts" @dismiss="dismissToast" />
</template>
