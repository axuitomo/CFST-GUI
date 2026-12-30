<script setup vapor lang="ts">
import type { Component } from "vue";
import { computed, onBeforeUnmount, onMounted, ref, watch } from "vue";
import IconPhCaretLeftBold from "~icons/ph/caret-left-bold";
import IconPhCaretRightBold from "~icons/ph/caret-right-bold";
import IconPhDatabase from "~icons/ph/database";
import IconPhDatabaseFill from "~icons/ph/database-fill";
import IconPhGear from "~icons/ph/gear";
import IconPhGearFill from "~icons/ph/gear-fill";
import IconPhGlobeHemisphereWest from "~icons/ph/globe-hemisphere-west";
import IconPhGlobeHemisphereWestFill from "~icons/ph/globe-hemisphere-west-fill";
import IconPhMinusBold from "~icons/ph/minus-bold";
import IconPhSquaresFour from "~icons/ph/squares-four";
import IconPhSquaresFourFill from "~icons/ph/squares-four-fill";
import IconPhSquareBold from "~icons/ph/square-bold";
import IconPhTable from "~icons/ph/table";
import IconPhTableFill from "~icons/ph/table-fill";
import IconPhXBold from "~icons/ph/x-bold";
import { getDesktopWindowControls, onBridgeRuntimeReady } from "../../lib/bridge";
import { L } from "../../lib/i18n";
import SaveStatus from "../ui/SaveStatus.vue";
import type { ViewName } from "../../lib/app/types";

const SIDEBAR_COLLAPSED_STORAGE_KEY = "cfst.desktop.sidebarCollapsed.v1";

interface RouteItem {
  copy: string;
  id: ViewName;
  shortLabel: string;
  title: string;
}

const { currentVersion, routeTitle, saveState, selectedView, views } = defineProps<{
  currentVersion: string;
  routeTitle: string;
  saveState: "error" | "idle" | "pending" | "saved" | "saving";
  selectedView: ViewName;
  views: RouteItem[];
}>();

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

const desktopContentScroll = ref<HTMLElement | null>(null);
watch(
  () => selectedView,
  () => {
    if (desktopContentScroll.value) {
      desktopContentScroll.value.scrollTop = 0;
    }
  },
);

const sidebarCollapsed = ref(loadSidebarCollapsed());
const appVersionLabel = computed(() => formatAppVersion(currentVersion));
// 窗口控制（最小化/切换/关闭）仅桌面宿主环境有效；浏览器/WebUI 模式没有桌面窗口，
// 渲染这些按钮会触发无效的桌面窗口 IPC 调用。
//
// 桌面宿主运行时标记可能晚于 Vue 首帧，而它是非响应式全局：这里先按首帧值初始化，
// 并订阅宿主的运行时就绪事件；浏览器/WebUI 下该事件不会触发，按钮保持隐藏。
const isWindowControlsAvailable = () => Boolean(getDesktopWindowControls()?.isAvailable());
const showWindowControls = ref(isWindowControlsAvailable());
let stopRuntimeReadyListener: (() => void) | undefined;

onMounted(() => {
  showWindowControls.value = isWindowControlsAvailable();
  if (showWindowControls.value) return;
  stopRuntimeReadyListener = onBridgeRuntimeReady(() => {
    if (isWindowControlsAvailable()) {
      showWindowControls.value = true;
      stopRuntimeReadyListener?.();
      stopRuntimeReadyListener = undefined;
    }
  });
});

onBeforeUnmount(() => {
  stopRuntimeReadyListener?.();
  stopRuntimeReadyListener = undefined;
});

watch(sidebarCollapsed, (collapsed) => {
  try {
    window.localStorage.setItem(SIDEBAR_COLLAPSED_STORAGE_KEY, collapsed ? "true" : "false");
  } catch {
    // Ignore storage failures so the sidebar remains usable in restricted runtimes.
  }
});

function contentClass(view: ViewName) {
  return view === "results" || view === "dns" ? "app-content-wide" : "app-content";
}

function loadSidebarCollapsed() {
  try {
    return window.localStorage.getItem(SIDEBAR_COLLAPSED_STORAGE_KEY) === "true";
  } catch {
    return false;
  }
}

function toggleSidebarCollapsed() {
  sidebarCollapsed.value = !sidebarCollapsed.value;
}

function formatAppVersion(version: string) {
  const value = version.trim();
  if (!value) {
    return "V1.0";
  }
  return value.toLowerCase().startsWith("v") ? `V${value.slice(1)}` : `V${value}`;
}

function minimiseWindow() {
  const controls = getDesktopWindowControls();
  if (!controls?.isAvailable()) {
    return;
  }
  controls.minimise();
}

function toggleMaximiseWindow() {
  const controls = getDesktopWindowControls();
  if (!controls?.isAvailable()) {
    return;
  }
  void controls.toggleMaximise();
}

function closeWindow() {
  const controls = getDesktopWindowControls();
  if (!controls?.isAvailable()) {
    return;
  }
  controls.quit();
}
</script>

<template>
  <main class="theme-shell app-screen hidden overflow-hidden lg:flex">
    <aside class="theme-sidebar app-screen desktop-shell-sidebar sticky top-0 flex shrink-0 flex-col transition-[width] duration-200 ease-out" :class="sidebarCollapsed ? 'w-20' : 'w-56'">
      <div class="relative flex h-14 items-center border-b border-sidebar-line" :class="sidebarCollapsed ? 'justify-center px-3' : 'justify-between px-5'">
        <div class="flex min-w-0 items-center" :class="sidebarCollapsed ? 'justify-center' : ''">
          <img src="/favicon.png" alt="" class="h-6 w-6 shrink-0 rounded-md" :class="sidebarCollapsed ? '' : 'mr-2.5'" />
          <span v-if="!sidebarCollapsed" class="truncate text-base font-bold tracking-wide text-ink-inverse">CFST-GUI</span>
        </div>
        <button
          type="button"
          class="desktop-sidebar-toggle desktop-no-drag"
          :class="sidebarCollapsed ? 'absolute right-1' : ''"
          :aria-label="sidebarCollapsed ? L('展开侧边栏', 'Expand sidebar') : L('折叠侧边栏', 'Collapse sidebar')"
          :title="sidebarCollapsed ? L('展开侧边栏', 'Expand sidebar') : L('折叠侧边栏', 'Collapse sidebar')"
          @click="toggleSidebarCollapsed"
        >
          <IconPhCaretRightBold v-if="sidebarCollapsed" width="17" height="17" aria-hidden="true" />
          <IconPhCaretLeftBold v-else width="17" height="17" aria-hidden="true" />
        </button>
      </div>

      <nav class="desktop-nav-scroll flex-1 space-y-1 overflow-y-auto px-2.5 py-4" :aria-label="L('桌面导航', 'Desktop sections')">
        <button
          v-for="view in views"
          :key="view.id"
          :class="['flex w-full items-center rounded-control text-left', selectedView === view.id ? 'bg-primary text-ink-inverse' : 'text-sidebar-ink hover:bg-sidebar-hover hover:text-ink-inverse', sidebarCollapsed ? 'h-14 justify-center px-0' : 'px-3 py-2.5']"
          type="button"
          :aria-current="selectedView === view.id ? 'page' : undefined"
          :aria-label="view.title"
          :title="sidebarCollapsed ? view.title : undefined"
          @click="emit('change-view', view.id)"
        >
          <component :is="selectedView === view.id ? iconMap[view.id].fill : iconMap[view.id].regular" class="shrink-0" :class="sidebarCollapsed ? '' : 'mr-2.5'" width="19" height="19" aria-hidden="true" />
          <div v-if="!sidebarCollapsed" class="min-w-0">
            <p class="truncate text-sm font-medium">{{ view.title }}</p>
            <p class="mt-0.5 text-xs text-sidebar-muted">{{ view.copy }}</p>
          </div>
        </button>
      </nav>

      <div class="border-t border-sidebar-line px-3 py-3 text-xs">
        <div v-if="sidebarCollapsed" class="flex items-center justify-center">
          <span class="truncate text-[11px] font-semibold text-sidebar-muted" :title="L('桌面版 {ver}', 'Desktop {ver}', { ver: appVersionLabel })">{{ appVersionLabel }}</span>
        </div>
        <div v-else class="flex items-center justify-between">
          <div class="flex items-center" :class="sidebarCollapsed ? 'justify-center' : ''">
            <span class="ui-dot ui-pulse-dot mr-2 text-success"></span>
            <span>{{ L("服务已连接", "Connected") }}</span>
          </div>
          <span class="shrink-0 text-xs text-sidebar-muted">{{ L("桌面版 {ver}", "Desktop {ver}", { ver: appVersionLabel }) }}</span>
        </div>
      </div>
    </aside>

    <section class="desktop-shell-main flex min-w-0 flex-1 flex-col overflow-hidden">
      <header class="theme-header desktop-drag-region sticky top-0 z-20 flex h-14 items-center justify-between border-b px-6 shadow-sm">
        <div class="flex min-w-0 items-center gap-4">
          <h1 class="min-w-0 truncate text-lg font-semibold text-ink">{{ routeTitle }}</h1>
        </div>

        <div class="flex shrink-0 items-center gap-3">
          <div class="desktop-no-drag flex min-w-[5rem] items-center justify-end">
            <SaveStatus :state="saveState" />
          </div>
          <div v-if="showWindowControls" class="desktop-no-drag flex items-center gap-1.5">
            <button type="button" class="desktop-window-control" :aria-label="L('最小化', 'Minimize')" :title="L('最小化', 'Minimize')" @click="minimiseWindow">
              <IconPhMinusBold width="22" height="22" aria-hidden="true" />
            </button>
            <button type="button" class="desktop-window-control" :aria-label="L('切换窗口大小', 'Maximize / Restore')" :title="L('切换窗口大小', 'Maximize / Restore')" @click="toggleMaximiseWindow">
              <IconPhSquareBold width="19" height="19" aria-hidden="true" />
            </button>
            <button type="button" class="desktop-window-control" :aria-label="L('关闭', 'Close')" :title="L('关闭', 'Close')" @click="closeWindow">
              <IconPhXBold width="22" height="22" aria-hidden="true" />
            </button>
          </div>
        </div>
      </header>

      <div ref="desktopContentScroll" class="desktop-content-scroll min-h-0 flex-1 overflow-y-auto px-6 py-5 2xl:px-8 2xl:py-6">
        <div class="page-transition-content" :class="contentClass(selectedView)">
          <slot />
        </div>
      </div>
    </section>
  </main>
</template>

<style scoped>
/* 滚动条槽常驻：展开输入组这类折叠块时页面变高，滚动条一旦出现就把内容区
   压窄十几像素，居中的内容整体左移、卡片里的文字跟着重排，看起来整页抖一下。
   居中主内容区补齐 both-edges，在任何滚动条策略下保持绝对水平居中不抖动。 */
.desktop-content-scroll {
  scrollbar-gutter: stable both-edges;
}

.desktop-nav-scroll {
  scrollbar-gutter: stable;
}
.desktop-sidebar-toggle {
  display: inline-flex;
  height: 1.25rem;
  width: 1.25rem;
  flex-shrink: 0;
  align-items: center;
  justify-content: center;
  border: 0;
  border-radius: 0.375rem;
  background: transparent;
  color: var(--sidebar-text-muted);
  transition:
    background-color 0.18s ease,
    color 0.18s ease,
    transform 0.18s ease;
}

.desktop-sidebar-toggle:hover {
  background: var(--sidebar-hover-bg);
  color: var(--text-inverse);
}

.desktop-sidebar-toggle:active {
  transform: scale(0.96);
}

.desktop-sidebar-toggle:focus-visible {
  outline: 2px solid var(--focus-ring);
  outline-offset: 2px;
}

.desktop-window-control {
  display: inline-flex;
  height: 2.5rem;
  width: 2.5rem;
  align-items: center;
  justify-content: center;
  border: 0;
  border-radius: 0.875rem;
  background: transparent;
  color: var(--button-ghost-text);
  transition:
    background-color 0.18s ease,
    color 0.18s ease,
    transform 0.18s ease;
}

.desktop-window-control:hover {
  background: var(--button-ghost-hover);
}

.desktop-window-control:active {
  transform: scale(0.96);
}

.desktop-window-control:focus-visible {
  outline: 2px solid var(--focus-ring);
  outline-offset: 2px;
}
</style>
