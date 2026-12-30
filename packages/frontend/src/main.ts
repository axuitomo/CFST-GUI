import { createVaporApp, vaporInteropPlugin } from "vue";
import App from "./App.vue";
import { resolveBridgeMode } from "./lib/bridge";
import { initI18n } from "./lib/i18n";
import "./styles.css";

// 全树 Vapor：根组件经 @vitejs/plugin-vue 的 features.vapor 编译为 Vapor 组件，
// 运行时来自裸 `vue` 的默认入口（runtime.esm-bundler，Vue 3.6.0-rc.13 起同时导出
// VDOM 与 Vapor 运行时，由打包器按引用裁剪）。
// vaporInteropPlugin 让 Vapor 组件树能够渲染仍基于 VDOM 的第三方组件
// （如 @phosphor-icons/vue 图标）。
// 先定通道再挂载：Wails 宿主的运行时是导航完成后才注入的，若在就绪前挂载，首批调用会
// 误判成没有宿主（历史上表现为桌面端右下角弹出「WebUI 请求失败 (404)」，版本号停在占位
// 值）。通道判定只在 Wails 宿主页面上等一次运行时注入，其余页面立即挂载且不发起网络请求。
// index.html 内联的首帧启动画面：挂载完成后淡出移除，失败时由 index.html 的兜底超时移除。
function dismissBootScreen(): void {
  const boot = document.getElementById("cfst-boot");
  if (!boot) {
    return;
  }
  const hide = () => {
    boot.dataset.hidden = "true";
    // 与 index.html 的 opacity 过渡（0.12s）对齐：多留 40ms 给过渡收尾，避免提前抽掉节点露白。
    window.setTimeout(() => boot.remove(), 160);
  };
  // 等两帧让挂载后的真实看板完成首次布局与绘制，再淡出启动骨架。
  if (typeof window.requestAnimationFrame === "function") {
    window.requestAnimationFrame(() => window.requestAnimationFrame(hide));
    return;
  }
  hide();
}

initI18n();

void resolveBridgeMode()
  .catch(() => undefined)
  .then(() => {
    createVaporApp(App).use(vaporInteropPlugin).mount("#app");
    dismissBootScreen();
  });
