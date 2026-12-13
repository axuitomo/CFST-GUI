import { L } from "../../lib/i18n";

export type LegalDocumentKind = "license" | "notices";

export const COMMUNITY_LINKS = {
  defaultReleaseUrl: "https://github.com/axuitomo/CFST-GUI/releases/latest",
  directMessageUrl: "https://t.me/axuitomo_pindao?direct",
  telegramGroupUrl: "https://t.me/CFSTGUI",
} as const;

export const LICENSE_METADATA = {
  copyright: "Copyright (C) 2026 axuitomo",
  licensePath: "/LICENSE",
  noticesPath: "/THIRD-PARTY-NOTICES.md",
  spdxId: "GPL-3.0-only",
  title: "GNU General Public License v3.0",
} as const;

export interface TechStackItem {
  detail: string;
  name: string;
  version: string;
}

export interface TechStackGroup {
  id: string;
  items: TechStackItem[];
  title: string;
}

const EMPTY_TECH_STACK = {
  agp: "",
  androidMinSdk: "",
  androidTargetSdk: "",
  capacitorAndroid: "",
  capacitorCore: "",
  capacitorIos: "",
  go: "",
  kotlin: "",
  mobileShellLabel: "Mobile Runtime",
  motionV: "",
  phosphorIcons: "",
  quicGo: "",
  sqlite: "",
  tailwindcss: "",
  typescript: "",
  vite: "",
  vue: "",
  vueTsc: "",
  wails: "",
};

export function readBuildTechStack() {
  return typeof __APP_TECH_STACK__ === "object" && __APP_TECH_STACK__ !== null ? __APP_TECH_STACK__ : EMPTY_TECH_STACK;
}

export function buildTechStackGroups(): TechStackGroup[] {
  const stack = readBuildTechStack();
  const androidSdkRange = stack.androidMinSdk && stack.androidTargetSdk ? `SDK ${stack.androidMinSdk}-${stack.androidTargetSdk}` : "Android SDK";
  const mobileShellVersions = [stack.capacitorCore ? `Core ${stack.capacitorCore}` : "", stack.capacitorAndroid ? `Android ${stack.capacitorAndroid}` : "", stack.capacitorIos ? `iOS ${stack.capacitorIos}` : ""].filter(Boolean).join(" · ");

  return [
    {
      id: "core",
      items: [
        {
          detail: L("并发测速引擎、DoH/ECH 解析与跨平台共享内核", "Concurrent probe engine, DoH/ECH resolver, and shared core"),
          name: "Go",
          version: stack.go || "1.27+",
        },
        {
          detail: L("HTTP/3 下载测速传输栈", "HTTP/3 download speedtest transport stack"),
          name: "quic-go",
          version: stack.quicGo || "-",
        },
        {
          detail: L("纯 Go 嵌入式 SQLite 历史与任务持久化", "Pure-Go embedded SQLite storage for history and tasks"),
          name: "modernc.org/sqlite",
          version: stack.sqlite || "-",
        },
      ],
      title: L("核心引擎与网络", "Core Engine & Networking"),
    },
    {
      id: "frontend",
      items: [
        {
          detail: L("全树 Vapor Mode 无虚拟 DOM 响应式 UI 框架", "Full-tree Vapor Mode reactive UI framework without VDOM"),
          name: "Vue (Vapor Mode)",
          version: stack.vue || "3.6",
        },
        {
          detail: L("前端构建打包与开发服务器", "Frontend bundler and dev server"),
          name: "Vite",
          version: stack.vite || "8",
        },
        {
          detail: L("原子化样式引擎与深浅色主题令牌", "Utility-first styling and light/dark theme tokens"),
          name: "Tailwind CSS",
          version: stack.tailwindcss || "4",
        },
        {
          detail: L("全前端静态类型检查", "Static type checking for Vue & TypeScript"),
          name: "TypeScript / vue-tsc",
          version: [stack.typescript, stack.vueTsc].filter(Boolean).join(" / ") || "-",
        },
        {
          detail: L("矢量图标库与微交互动效", "Vector icon library and motion primitives"),
          name: "Phosphor Icons & motion-v",
          version: [stack.phosphorIcons, stack.motionV].filter(Boolean).join(" / ") || "-",
        },
      ],
      title: L("前端界面", "Frontend UI"),
    },
    {
      id: "desktopWeb",
      items: [
        {
          detail: L("跨平台原生桌面窗口、系统托盘与本地桥接", "Native desktop shell, system tray, and local bridge"),
          name: "Wails",
          version: stack.wails || "v3",
        },
        {
          detail: L("单文件嵌入式 WebUI 控制台与 SSE 实时事件流", "Single-binary embedded WebUI server and live SSE stream"),
          name: "Go net/http + go:embed + SSE",
          version: stack.go ? `Go ${stack.go}` : "Go stdlib",
        },
      ],
      title: L("桌面端与 WebUI", "Desktop & WebUI"),
    },
    {
      id: "mobile",
      items: [
        {
          detail: L("跨平台移动端容器与原生插件桥接", "Cross-platform mobile runtime and native plugin bridge"),
          name: stack.mobileShellLabel || "Mobile Runtime",
          version: mobileShellVersions || "-",
        },
        {
          detail: L("Android 前台保活服务、WorkManager 与系统权限集成", "Android foreground keep-alive service, WorkManager, and permissions"),
          name: "Kotlin & AGP",
          version: [stack.kotlin ? `Kotlin ${stack.kotlin}` : "", stack.agp ? `AGP ${stack.agp}` : "", androidSdkRange].filter(Boolean).join(" · "),
        },
        {
          detail: L("将 Go 核心直接编译嵌入 Android 与 iOS 原生运行时", "Compiles Go core into Android AAR and iOS XCFramework"),
          name: "gomobile",
          version: "AAR / XCFramework",
        },
      ],
      title: L("移动端（Android / iOS）", "Mobile (Android / iOS)"),
    },
  ];
}

export function filterLegalLines(rawText: string, query: string): { matchCount: number | null; text: string } {
  const normalized = query.trim().toLowerCase();
  if (!normalized) {
    return { matchCount: null, text: rawText };
  }
  const matched = rawText.split(/\r?\n/).filter((line) => line.toLowerCase().includes(normalized));
  return {
    matchCount: matched.length,
    text: matched.join("\n"),
  };
}

export function formatPlatformLabel(platform: string): string {
  const normalized = platform.trim().toLowerCase();
  if (normalized === "desktop") return L("桌面端 (Desktop)", "Desktop");
  if (normalized === "webui") return "WebUI";
  if (normalized === "android") return "Android";
  if (normalized === "ios") return "iOS";
  return platform.trim() || L("未知", "Unknown");
}
