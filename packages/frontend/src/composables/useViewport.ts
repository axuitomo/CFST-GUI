// 视口尺寸与验收预设（重构计划 §4.2）：从 App.vue 原样迁出。
// 桌面端通过窗口适配器读取原生窗口尺寸并支持固定验收预设；浏览器 / WebUI 回退 innerWidth/innerHeight。
import { reactive, ref } from "vue";
import type { ToastTone, ViewportPreset, ViewportSize } from "../lib/app/types";
import { L } from "../lib/i18n";
import { getDesktopWindowControls } from "../lib/bridge";

export const VIEWPORT_PRESETS: ViewportPreset[] = [
  {
    get description() {
      return L("最大化到当前屏幕可用区域，作为默认 UI 尺寸。", "Maximize to available screen area as the default UI size.");
    },
    id: "adaptive",
    get label() {
      return L("自适应", "Adaptive");
    },
    mode: "adaptive",
    shell: "desktop",
  },
  {
    get description() {
      return L("小屏移动端，验证底部导航和触控安全区。", "Small mobile viewport for verifying bottom nav and safe areas.");
    },
    height: 844,
    id: "phone390",
    label: "390x844",
    mode: "fixed",
    shell: "mobile",
    width: 390,
  },
  {
    get description() {
      return L("平板竖屏，验证移动壳表单和卡片布局。", "Tablet portrait viewport for verifying mobile forms and cards.");
    },
    height: 1024,
    id: "tablet768",
    label: "768x1024",
    mode: "fixed",
    shell: "mobile",
    width: 768,
  },
  {
    get description() {
      return L("桌面断点起点，验证侧栏和桌面壳切换。", "Desktop breakpoint start for sidebar and desktop shell layout.");
    },
    height: 768,
    id: "desktop1024",
    label: "1024x768",
    mode: "fixed",
    shell: "desktop",
    width: 1024,
  },
  {
    get description() {
      return L("常见 Windows 工作窗口，验证首屏信息密度。", "Common Windows workspace size for verifying initial density.");
    },
    height: 768,
    id: "desktop1366",
    label: "1366x768",
    mode: "fixed",
    shell: "desktop",
    width: 1366,
  },
  {
    get description() {
      return L("全高清桌面，验证阅读宽度和表格可读性。", "Full HD desktop for verifying reading width and table legibility.");
    },
    height: 1080,
    id: "desktop1920",
    label: "1920x1080",
    mode: "fixed",
    shell: "desktop",
    width: 1920,
  },
  {
    get description() {
      return L("大屏桌面，验证最大宽度约束和留白。", "Large desktop for verifying max-width constraints and spacing.");
    },
    height: 1440,
    id: "desktop2560",
    label: "2560x1440",
    mode: "fixed",
    shell: "desktop",
    width: 2560,
  },
];

export function viewportPresets(): ViewportPreset[] {
  return VIEWPORT_PRESETS.map((preset) => ({
    ...preset,
    description: preset.description,
    label: preset.label,
  }));
}

export interface ViewportDeps {
  appendLog: (event: string, payload: unknown) => void;
  showToast: (message: string, tone?: ToastTone) => void;
}

export function useViewport(deps: ViewportDeps) {
  const viewportAdaptiveActive = ref(false);
  const viewportSwitching = ref(false);
  const desktopLayout = ref(typeof window === "undefined" ? true : Math.round(window.innerWidth) >= 1024);
  const viewportSize = reactive<ViewportSize>({
    cssHeight: 0,
    cssWidth: 0,
    dpr: 1,
    height: 0,
    updatedAt: "",
    width: 0,
  });
  let viewportResizeTimer: number | undefined;

  function currentDPR() {
    if (typeof window === "undefined") {
      return 1;
    }
    const raw = Number(window.devicePixelRatio);
    return Number.isFinite(raw) && raw > 0 ? raw : 1;
  }

  function isViewportRuntimeSupported() {
    return Boolean(getDesktopWindowControls()?.isAvailable());
  }

  function applyViewportSize(runtimeSize?: { h: number; w: number }) {
    const cssWidth = typeof window === "undefined" ? 0 : Math.round(window.innerWidth);
    desktopLayout.value = cssWidth >= 1024;
    const cssHeight = typeof window === "undefined" ? 0 : Math.round(window.innerHeight);
    viewportSize.cssWidth = cssWidth;
    viewportSize.cssHeight = cssHeight;
    viewportSize.dpr = currentDPR();
    viewportSize.width = runtimeSize ? Math.round(runtimeSize.w) : cssWidth;
    viewportSize.height = runtimeSize ? Math.round(runtimeSize.h) : cssHeight;
    viewportSize.updatedAt = new Date().toISOString();
  }

  async function refreshViewportSize() {
    const controls = getDesktopWindowControls();
    if (!controls?.isAvailable()) {
      applyViewportSize();
      viewportAdaptiveActive.value = true;
      return;
    }

    try {
      const runtimeSize = await controls.getSize();
      applyViewportSize(runtimeSize);
      viewportAdaptiveActive.value = await controls.isMaximised();
    } catch (error) {
      deps.appendLog("runtime.window_size.failed", error instanceof Error ? error.message : String(error));
      viewportAdaptiveActive.value = false;
      applyViewportSize();
    }
  }

  async function maximizeViewportToAdaptive() {
    const controls = getDesktopWindowControls();
    if (!controls) {
      return;
    }
    await Promise.resolve(controls.unfullscreen());
    await Promise.resolve(controls.maximise());
    await new Promise((resolve) => window.setTimeout(resolve, 160));
    await refreshViewportSize();
  }

  async function ensureAdaptiveViewportOnStartup() {
    const controls = getDesktopWindowControls();
    if (!controls?.isAvailable()) {
      await refreshViewportSize();
      return;
    }

    try {
      const maximised = await controls.isMaximised();
      if (maximised) {
        await refreshViewportSize();
        return;
      }
      await maximizeViewportToAdaptive();
    } catch (error) {
      deps.appendLog("runtime.viewport_adaptive_startup.failed", error instanceof Error ? error.message : String(error));
      await refreshViewportSize();
    }
  }

  function scheduleViewportSizeRefresh() {
    applyViewportSize();
    if (viewportResizeTimer !== undefined) {
      window.clearTimeout(viewportResizeTimer);
    }
    viewportResizeTimer = window.setTimeout(() => {
      void refreshViewportSize();
    }, 120);
  }

  function stopViewportResizeTimer() {
    if (viewportResizeTimer !== undefined) {
      window.clearTimeout(viewportResizeTimer);
    }
  }

  async function applyViewportPreset(presetId: string) {
    const preset = VIEWPORT_PRESETS.find((entry) => entry.id === presetId);
    if (!preset) {
      deps.showToast(L("未知的验收尺寸", "Unknown viewport preset"), "error");
      return;
    }

    const controls = getDesktopWindowControls();
    if (!controls?.isAvailable()) {
      await refreshViewportSize();
      if (preset.mode === "adaptive") {
        deps.showToast(L("已刷新浏览器自适应尺寸", "Refreshed adaptive browser viewport"), "success");
        return;
      }
      deps.showToast(L("固定验收尺寸仅 Wails 桌面支持", "Fixed viewport presets are only supported in desktop app"), "error");
      return;
    }

    viewportSwitching.value = true;
    try {
      if (preset.mode === "adaptive") {
        await maximizeViewportToAdaptive();
      } else {
        // Wails v3 Windows 宿主的 SetSize/Width/Height 均已按 DIP 换算，前端不再乘除 DPR；
        // 仅逐项 await 并做一次居中二次校对，避免跨屏/高 DPI 缩放下非客户区边框差与异步居中偏移。
        await Promise.resolve(controls.unfullscreen());
        await Promise.resolve(controls.unmaximise());
        await Promise.resolve(controls.setSize(preset.width, preset.height));
        await Promise.resolve(controls.center());
        await new Promise((resolve) => window.setTimeout(resolve, 160));
        await Promise.resolve(controls.center());
        await refreshViewportSize();
      }
      deps.appendLog("runtime.viewport_preset.applied", {
        cssHeight: viewportSize.cssHeight,
        cssWidth: viewportSize.cssWidth,
        dpr: viewportSize.dpr,
        height: viewportSize.height,
        presetId: preset.id,
        width: viewportSize.width,
      });
      deps.showToast(L("已切换到 {label}", "Switched to {label}", { label: preset.label }), "success");
    } catch (error) {
      const message = error instanceof Error ? error.message : L("切换验收尺寸失败", "Failed to switch viewport preset");
      deps.appendLog("runtime.viewport_preset.failed", { message, preset });
      deps.showToast(message, "error");
    } finally {
      viewportSwitching.value = false;
    }
  }

  return {
    applyViewportPreset,
    desktopLayout,
    ensureAdaptiveViewportOnStartup,
    isViewportRuntimeSupported,
    refreshViewportSize,
    scheduleViewportSizeRefresh,
    stopViewportResizeTimer,
    viewportAdaptiveActive,
    viewportSize,
    viewportSwitching,
  };
}
