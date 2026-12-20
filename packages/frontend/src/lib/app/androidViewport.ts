/**
 * Android 键盘状态与按需聚焦滚动判定。
 *
 * 原生 insetHost 父容器已承担系统栏安全区与 IME 物理避让，WebView 始终只占可用区域。
 * 本模块不再写入任何像素高度到 body/#app，仅维护：
 * 1. 基于可用视口与无键盘基线的键盘开关状态（横竖屏/宽度变化时重置基线，防止分屏或旋转后误判）；
 * 2. 视口尺寸稳定后基于 getBoundingClientRect() 的按需聚焦滚动判定。
 */

export interface AndroidViewportSample {
  /** window.innerHeight */
  innerHeight: number;
  /** window.innerWidth，用于识别横竖屏或分屏宽度切换 */
  innerWidth?: number;
  /** visualViewport.height，不可用时传 0 */
  visualHeight: number;
  /** visualViewport.offsetTop，不可用时传 0 */
  visualTop: number;
  /** 当前焦点是否落在文本输入控件上（此时键盘可能弹出，基线不能被压低） */
  editing: boolean;
}

export interface AndroidViewportBaseline {
  height: number;
  width: number;
}

export interface AndroidViewportState {
  keyboardOpen: boolean;
  /** 下一次计算要传回的基线高度 */
  baselineHeight: number;
  /** 下一次计算要传回的基线宽度 */
  baselineWidth: number;
}

export interface FocusVisibilityBounds {
  top: number;
  bottom: number;
}

/** 判定阈值：小于这个高度差视为系统栏微调或抖动，不算键盘。 */
export const ANDROID_KEYBOARD_DETECT_THRESHOLD_PX = 48;

/** 聚焦控件距离可视滚动边缘的安全舒适边距。 */
export const ANDROID_FOCUS_SCROLL_MARGIN_PX = 16;

export function computeAndroidViewportState(previous: number | AndroidViewportBaseline, sample: AndroidViewportSample): AndroidViewportState {
  const previousHeight = typeof previous === "number" ? previous : previous.height;
  const previousWidth = typeof previous === "number" ? 0 : previous.width;
  const currentWidth = Number.isFinite(sample.innerWidth) && (sample.innerWidth ?? 0) > 0 ? Math.round(sample.innerWidth ?? 0) : 0;
  const visualHeight = Number.isFinite(sample.visualHeight) && sample.visualHeight > 0 ? sample.visualHeight : sample.innerHeight;
  const visualTop = Number.isFinite(sample.visualTop) && sample.visualTop > 0 ? sample.visualTop : 0;
  const viewportHeight = visualHeight > 0 ? visualHeight : sample.innerHeight;

  const widthChanged = previousWidth > 0 && currentWidth > 0 && Math.abs(currentWidth - previousWidth) > ANDROID_KEYBOARD_DETECT_THRESHOLD_PX;
  // 首次采样或旋转/分屏宽度发生变化时重置基线，避免把旧方向高度带入新方向。
  const hasBaseline = previousHeight > 0 && !widthChanged;
  const baselineHeight = sample.editing && hasBaseline ? Math.max(previousHeight, viewportHeight) : viewportHeight;
  const baselineWidth = currentWidth > 0 ? currentWidth : previousWidth;
  const occluded = Math.round(baselineHeight - viewportHeight - visualTop);

  return {
    baselineHeight,
    baselineWidth,
    keyboardOpen: occluded > ANDROID_KEYBOARD_DETECT_THRESHOLD_PX,
  };
}

/**
 * 仅在聚焦控件贴边或被可视容器上下边缘裁切时触发无动画滚动补偿。
 */
export function shouldScrollFocusedControl(controlRect: FocusVisibilityBounds, containerRect: FocusVisibilityBounds, marginPx = ANDROID_FOCUS_SCROLL_MARGIN_PX): boolean {
  if (!Number.isFinite(controlRect.top) || !Number.isFinite(controlRect.bottom) || !Number.isFinite(containerRect.top) || !Number.isFinite(containerRect.bottom)) {
    return false;
  }
  if (controlRect.bottom <= controlRect.top || containerRect.bottom <= containerRect.top) {
    return false;
  }
  const visibleHeight = containerRect.bottom - containerRect.top;
  const effectiveMargin = Math.min(Math.max(0, marginPx), Math.floor(visibleHeight / 4));
  return controlRect.top < containerRect.top + effectiveMargin || controlRect.bottom > containerRect.bottom - effectiveMargin;
}

export interface VisibleViewportBounds {
  bottom: number;
  top: number;
}

/**
 * 计算当前真正可见的视口上下边界。iOS 键盘覆盖在 WebView 上时布局视口不变，需结合
 * visualViewport 与原生注入的键盘高度读取可见区域；Android 由原生宿主直接缩小 WebView。
 */
export function computeVisibleViewportBounds(sample: { innerHeight: number; visualHeight?: number; visualTop?: number }): VisibleViewportBounds {
  const innerHeight = Number.isFinite(sample.innerHeight) && sample.innerHeight > 0 ? sample.innerHeight : 0;
  const visualHeight = Number.isFinite(sample.visualHeight) && (sample.visualHeight ?? 0) > 0 ? sample.visualHeight! : 0;
  const visualTop = Number.isFinite(sample.visualTop) && (sample.visualTop ?? 0) > 0 ? sample.visualTop! : 0;
  if (visualHeight <= 0) {
    return { bottom: Math.max(0, innerHeight), top: 0 };
  }
  const bottom = Math.max(0, Math.min(innerHeight > 0 ? innerHeight : visualTop + visualHeight, visualTop + visualHeight));
  return { bottom, top: Math.min(visualTop, bottom) };
}
