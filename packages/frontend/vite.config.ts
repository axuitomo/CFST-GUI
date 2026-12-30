import { existsSync, readFileSync } from "node:fs";
import { fileURLToPath, URL } from "node:url";
import { defineConfig } from "vite";
import tailwindcss from "@tailwindcss/vite";
import vue from "@vitejs/plugin-vue";
import Icons from "unplugin-icons/vite";

function readRepoFile(relativePath: string): string {
  const url = new URL(relativePath, import.meta.url);
  return existsSync(url) ? readFileSync(url, "utf8") : "";
}

function readPackageVersion(name: string, fallbackSpec: string): string {
  const installedPath = `./node_modules/${name}/package.json`;
  const raw = readRepoFile(installedPath);
  if (raw) {
    try {
      const parsed = JSON.parse(raw) as { version?: string };
      if (parsed.version) {
        return parsed.version;
      }
    } catch {
      // Fall back to declared spec below.
    }
  }
  return fallbackSpec.replace(/^[~^]/, "");
}

function matchVersion(source: string, pattern: RegExp, fallback = ""): string {
  const match = source.match(pattern);
  return match?.[1]?.trim() || fallback;
}

function readTechStackInfo() {
  const pkgRaw = readRepoFile("./package.json");
  const pkg = pkgRaw ? (JSON.parse(pkgRaw) as { dependencies?: Record<string, string>; devDependencies?: Record<string, string> }) : {};
  const deps = { ...pkg.dependencies, ...pkg.devDependencies };
  const goMod = readRepoFile("../../go.mod");
  const androidGradle = readRepoFile("../../apps/android/build.gradle");
  const androidVars = readRepoFile("../../apps/android/variables.gradle");

  return {
    agp: matchVersion(androidGradle, /com\.android\.tools\.build:gradle:([^\s'"]+)/),
    androidMinSdk: matchVersion(androidVars, /minSdkVersion\s*=\s*(\d+)/),
    androidTargetSdk: matchVersion(androidVars, /targetSdkVersion\s*=\s*(\d+)/),
    capacitorAndroid: readPackageVersion("@capacitor/android", deps["@capacitor/android"] || ""),
    capacitorCore: readPackageVersion("@capacitor/core", deps["@capacitor/core"] || ""),
    capacitorIos: readPackageVersion("@capacitor/ios", deps["@capacitor/ios"] || ""),
    go: matchVersion(goMod, /^go\s+([0-9.]+)/m),
    kotlin: matchVersion(androidGradle, /org\.jetbrains\.kotlin:kotlin-gradle-plugin:([^\s'"]+)/),
    mobileShellLabel: "Capacitor",
    phosphorIcons: readPackageVersion("@iconify-json/ph", deps["@iconify-json/ph"] || ""),
    quicGo: matchVersion(goMod, /github\.com\/quic-go\/quic-go\s+(\S+)/),
    sqlite: matchVersion(goMod, /modernc\.org\/sqlite\s+(\S+)/),
    tailwindcss: readPackageVersion("tailwindcss", deps.tailwindcss || ""),
    typescript: readPackageVersion("typescript", deps.typescript || ""),
    vite: readPackageVersion("vite", deps.vite || ""),
    vue: readPackageVersion("vue", deps.vue || ""),
    vueContentMapper: readPackageVersion("@vue/content-mapper", deps["@vue/content-mapper"] || ""),
    wails: matchVersion(goMod, /github\.com\/wailsapp\/wails\/v3\s+(\S+)/),
  };
}

// Vue 3.6 Vapor：从 3.6.0-rc.13 起，裸 `vue` 的默认入口（runtime.esm-bundler）同时
// 再导出 `@vue/runtime-dom` 与 `@vue/runtime-vapor`，Vapor SFC 的编译产物可以直接从
// 裸 `vue` 导入 defineVaporComponent / createVaporApp 等 API，不必再别名到预构建的
// esm-browser 包。走默认入口还有两个好处：打包器能按实际引用摇掉未用到的运行时（预构建
// 包是整块交付），dev / build / Vitest 也统一到同一个入口，冷启动少解析约 35 KB。
// 升级 vue 时必须确认该入口仍导出 Vapor API，否则 Vapor SFC 会在运行时拿到 undefined
// （scripts/checks/vapor-mode.mjs 守这条不变量）。

export default defineConfig(() => ({
  define: {
    __APP_TECH_STACK__: JSON.stringify(readTechStackInfo()),
  },
  // features.vapor：强制所有 <script setup> SFC 以 Vapor 模式编译
  plugins: [
    vue({ features: { vapor: true, optionsAPI: false } }),
    Icons({
      compiler: "vue-vapor",
      collectionsNodeResolvePath: fileURLToPath(new URL(".", import.meta.url)),
      scale: 1,
    }),
    tailwindcss(),
    {
      name: "distribution-legal-files",
      configureServer(server) {
        server.middlewares.use((req, res, next) => {
          const pathname = (req.url ?? "").split("?")[0];
          if (pathname === "/LICENSE" || pathname === "/THIRD-PARTY-NOTICES.md") {
            const fileName = pathname.slice(1);
            res.setHeader("Content-Type", "text/plain; charset=utf-8");
            res.end(readFileSync(new URL(`../../${fileName}`, import.meta.url), "utf8"));
            return;
          }
          next();
        });
      },
      generateBundle() {
        for (const fileName of ["LICENSE", "THIRD-PARTY-NOTICES.md"]) {
          this.emitFile({ type: "asset", fileName, source: readFileSync(new URL(`../../${fileName}`, import.meta.url), "utf8") });
        }
      },
    },
  ],
  clearScreen: false,
  build: {
    rolldownOptions: {
      input: {
        app: fileURLToPath(new URL("./index.html", import.meta.url)),
        animationPreview: fileURLToPath(new URL("./animation-preview.html", import.meta.url)),
      },
    },
    chunkSizeWarningLimit: 4096,
  },
  server: {
    // wails3 dev 会导出 WAILS_VITE_PORT 并把 FRONTEND_DEVSERVER_URL 指向同一个
    // 端口；桌面开发模式下的原生窗口正是通过该环境变量代理到 Vite 的。直接运行
    // pnpm dev 时该变量为空，回退到 34117，Playwright 也依赖这个默认端口。
    host: "127.0.0.1",
    port: Number(process.env.WAILS_VITE_PORT) || 34117,
    strictPort: true,
  },
}));
