import { Application, Events, Window } from "@wailsio/runtime";
import type { WindowControls } from "../types";
import { isWailsDesktopHost, isWailsRuntimeAvailable, waitForWailsRuntime } from "./detect";

export { isWailsDesktopHost, isWailsRuntimeAvailable, waitForWailsRuntime };

let mainWindow: ReturnType<typeof Window.Get> | undefined;

// 惰性获取主窗口：窗口 API 一旦被调用就会向 Wails 宿主发起 IPC 请求，而
// WebUI/浏览器没有 Wails 宿主（见 isWailsRuntimeAvailable）。这里延迟到真正
// 调用窗口 API 时才初始化，WebUI 下这些函数不会被调用，也就不会产生请求。
function getMainWindow() {
  if (!mainWindow) {
    mainWindow = Window.Get("main");
  }
  return mainWindow;
}

export const WindowCenter = () => getMainWindow().Center();
export const WindowGetSize = async () => {
  const w = await getMainWindow().Width();
  const h = await getMainWindow().Height();
  return { w, h };
};
export const WindowIsMaximised = () => getMainWindow().IsMaximised();
export const WindowMaximise = () => getMainWindow().Maximise();
export const WindowSetSize = (width: number, height: number) => getMainWindow().SetSize(width, height);
export const WindowUnfullscreen = () => getMainWindow().Restore();
export const WindowUnmaximise = () => getMainWindow().Restore();
export const WindowMinimise = () => getMainWindow().Minimise();
export const WindowToggleMaximise = async () => {
  if (await getMainWindow().IsMaximised()) {
    return getMainWindow().Restore();
  }
  return getMainWindow().Maximise();
};
export const Quit = () => Application.Quit();

export const desktopWindowControls: WindowControls = {
  isAvailable: () => isWailsRuntimeAvailable(),
  center: WindowCenter,
  getSize: WindowGetSize,
  isMaximised: WindowIsMaximised,
  maximise: WindowMaximise,
  minimise: WindowMinimise,
  quit: Quit,
  setSize: WindowSetSize,
  toggleMaximise: WindowToggleMaximise,
  unfullscreen: WindowUnfullscreen,
  unmaximise: WindowUnmaximise,
};

// 桌面通知不在这里发：Wails v3 没有 v2 的 window.runtime，且托盘常驻时窗口可能是隐藏的。
// 上传结论的系统通知由 Go 侧 internal/app/desktop_notify.go 在 upload.notification 事件上补发。
export function EventsOn(eventName: string, callback: (payload: unknown) => void) {
  return Events.On(eventName, (event) => callback(event.data));
}
