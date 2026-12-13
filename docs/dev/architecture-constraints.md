# 架构约束

本文档定义 CFST-GUI 的仓库分层、代码归位和跨端契约约束。新增模块、移动代码、修改配置或桥接接口前，应先确认本文件中的边界。

目标命名、当前结构映射、依赖方向和渐进迁移路线见[仓库结构目标与迁移路线](repository-structure-target.md)。本文描述当前生效边界；目标文档不要求立即搬迁或批量改名。

## 分层边界

仓库采用“薄入口 + 平台适配 + 后端共享内核（应用编排/领域能力/基础设施）”的分层。

| 层级 | 目录 | 职责 |
| --- | --- | --- |
| 启动入口 | `apps/desktop`、`apps/webui`、`build/`（`buildassets`）、`packages/frontend/assets.go`（`frontendassets`） | 只负责资源注入、embed 包装与调用 `internal/adapters/{desktop,webui}.Run`。 |
| 应用与平台适配 | `internal/adapters/{host,desktop,webui}`、`apps/installer` | `host` 承载共享存储根/更新/COLO/CLI 守卫；`desktop` 承载 Wails 窗口/托盘/通知/事件；`webui` 承载 HTTP/SSE/文件受限访问；`apps/installer` 承载 Windows 安装器；更新规则由 `internal/kernel/domain/updatecore` 提供；业务命令统一转发到共享内核。 |
| 跨端应用核心（L3） | `internal/kernel/appcore` | 唯一有状态 `Service`，持有配置仓库、`ProbeRuntime`、任务存储、调度状态和事件发布器，并按内部子包组织三端共享业务。 |
| 领域能力（L2） | `internal/kernel/domain/...`（`config`、`probe/{probecore,task,mcis,colodict}`、`dns/{alidnscore,cloudflarecore,dnshecore,dnspodcore,dnspush,doh}`、`archivecore`、`github/{githubcore,githubdownload}`、`sourceparse`、`updatecore`） | 可测试、可复用、无 UI/平台依赖的业务领域能力与实例化探测引擎；仅供本仓库内部使用，不作为公共 API。 |
| 基础设施（L1） | `internal/kernel/infra/{fileio,httpcfg,httpclient,jsoncompat,runtimecleanup,sqliteprobe,utils}` | 纯技术底座（原子文件 IO、HTTP/TLS、代理、JSON 兼容解码、运行时清理、SQLite 驱动验证、CSV/脱敏/调试日志/精度工具），零业务语义。 |
| Android Go bridge | `apps/android/bridge/{mobileapi,sqlitegate}` | gomobile 薄传输外壳，只公开 `NewService`、`Initialize`、`SetEventSink` 和 `Invoke`，并持有一个 `appcore.Service`。 |
| Android 原生壳 | `apps/android` | Capacitor、Kotlin Plugin、前台服务、权限、SAF 文件访问和 Gradle 工程。 |
| 前端 | `packages/frontend/src` | Vue UI、协议契约与编解码（`src/lib/bridge/*`）、平台无关客户端（`src/lib/client/*`）与显式三端适配器（`src/lib/adapters/{desktop,webui,android}`）。 |

`internal/adapters` 和 `apps/android/bridge/mobileapi` 只能做传输与平台能力适配，不应复制探测、配置迁移、上传或调度规则。跨端共享行为必须先进入 `internal/kernel/appcore` 或更底层的 `internal/kernel/domain/...` 包，再由平台层调用。

## Go 代码归位

新增 Go 代码按职责放置：

- 跨平台业务规则、配置转换、上传筛选和归档能力优先放入 `internal/kernel/appcore` 及其内部子包。
- 探测配置、阶段流程、结果裁剪和输入源构建优先放入 `internal/kernel/domain/probe/probecore`。
- HTTP 协议、请求 profile、原子文件与兼容 JSON 解码等基础设施放入 `internal/kernel/infra/{fileio,httpcfg,httpclient,jsoncompat}`；DNS、GitHub、归档、COLO 字典等领域能力放入 `internal/kernel/domain/` 对应包。
- Wails/WebUI 独有生命周期与平台交互留在 `internal/adapters/{host,desktop,webui}`；Android 前台服务、WorkManager、SAF、权限和安装能力留在 `apps/android`，gomobile 传输留在 `apps/android/bridge/mobileapi`。
- CFST TCP、trace、下载测速和重试策略留在实例化的 `internal/kernel/domain/probe/task.Engine`；不得把任务配置、取消 Hook、输出路径或筛选条件放回包级可变状态。
- CSV、调试日志、进度、精度等通用内部工具留在 `internal/kernel/infra/utils`。

不要在仓库根目录新增可 import 的 Go 包。应用入口与资源包装分别留在 `apps/*`、`build/` 与 `packages/frontend/`。

## 前端边界

前端按「视图编排 + 共享桥接核心 + 三端平台适配器」组织，新增代码遵循以下约束：

- `packages/frontend/src/views` 只做页面级编排、状态连接和视图组织。
- `packages/frontend/src/components` 放可复用 UI 组件；组件不要直接复制 bridge 调用和业务规则。
- `packages/frontend/src/lib/bridge.ts` 是视图、组件与 composables 的唯一对外门面；`packages/frontend/src/lib/bridge/*` 放纯平台无关的命令信封、数据归一化与配置契约，`packages/frontend/src/lib/client/*` 放跨平台 RPC/事件/文件/能力客户端（`api/*`）；`packages/frontend/src/lib/{app,config,dns,probe,results,sources,startup}/*` 按业务域划分共享纯前端逻辑，禁止向上导入 `views` / `components` / `composables`。
- `packages/frontend/src/lib/adapters/{desktop,webui,android}` 与 `registry.ts` 是平台运行时与平台通道代码的**唯一允许区**，各自实现统一 `PlatformAdapter` 接口：`@wailsio/runtime`、`window.wails`、`window['wails']`、`_wails`、`wailsjs/`、`@capacitor/`、`Capacitor` 等运行时引用，以及 `/api/...` 端点、`wails.localhost`、`protocol === "wails:"` 等通道引用，都不得出现在 `views`、`components`、`composables` 或适配器外的共享 `lib` 中；该规则由 `.githooks/pre-commit`、`lefthook.yml` 与 `scripts/checks/frontend-boundary.mjs`（Shell/PowerShell 入口为同名 `.sh` / `.ps1`）强制。
- `packages/frontend/src/composables` 放跨页面复用的 Vue 状态逻辑；桌面窗口控制、运行时就绪钩子与拖放事件等平台能力统一通过 `lib/bridge.ts` 访问。

## 平台通道与控件收敛

三端共用同一份 Vue 代码，`packages/frontend/src/lib/bridge.ts` 经 `packages/frontend/src/lib/adapters/registry.ts` 与三端 `PlatformAdapter` 分发，任何平台专属行为都必须在挂载前定好，而不是在调用点临时判断。

### 通道判定

- 通道判定只有 `resolveBridgeMode()` 一个入口，由 `packages/frontend/src/main.ts` 在挂载前调用一次，且只按宿主身份判断：Capacitor 原生壳 → `native`（`androidAdapter`）；Wails 运行时已注入 → `wails`（`desktopAdapter`）；页面由 Wails 资源服务托管（`wails.localhost` / `wails:`）→ 等运行时注入后 `wails`；其余 → `webui`（`webUIAdapter`）。挂载路径上不得发起网络请求，也不得为非宿主页面等待宿主：`wails3 dev` 的页面地址同样是 `wails.localhost:<port>`（assetserver 反代 Vite），不会被误判，等下去只会白屏。
- `GET /api/health` 的 `service: "cfst-webui"` 自述字段只用于认定「这是 CFST WebUI 服务」并决定要不要提示访问令牌，不决定通道；探测必须带超时（`AbortSignal.timeout`），否则「接受连接却不回包」的代理会让首个请求永久挂起。静态兜底页不算 WebUI 服务：生产 Wails 资产服务对未知路径直接回 404，dev 下它反代 Vite、Vite 回 200 + `text/html`，普通静态托管也可能如此，只看 HTTP 状态会给出错误的令牌结论。
- Wails 宿主的运行时（`window._wails.environment`）是在 `navigationCompleted` 之后才注入的（wails v3 `internal/runtime/runtime.go` 的 `runtimeConfigReady`），启动瞬间 `isWailsRuntimeAvailable()` 必然为 false。**不要**把「没有宿主」当成 WebUI：桌面端会因此打到只有 `webui` 适配器才有的 `/api/command/{command}` 并弹出 404 提示，版本号也会停在占位值。
- 平台差异仅在 `adapters/registry.ts` 经由 `PlatformAdapter` 收口；业务与域 API 层直接调用 `getPlatformAdapter()`，不得在视图里就地判断 `location`、`navigator` 或宿主对象。

### 控件与文案

- 同一组件跨端复用时，平台差异只由共享平台字段驱动：`appInfo.platform`、`appInfo.install_mode`、`props.platform`（`desktop` / `mobile`）。不要按窗口宽度猜端，也不要在共享组件里假设「当前一定是桌面」。
- 尺寸与间距差异用响应式断点表达，并同时确认桌面断点（Tailwind `lg:`）与移动壳（`sm:` 以下，Android WebView 通常 360~430px）都符合预期：默认类只作用于窄屏，`sm:`/`lg:` 才覆盖桌面。
- 两端行为不同的文案必须由平台条件渲染（`v-if` / `v-else-if`）或平台映射表给出，禁止在共享文案里写死某一个端的说法（例如在 Windows 上显示 WebUI/Docker 部署步骤）。
- 触屏与鼠标的交互差异按能力判断：悬停揭示类交互放在 `@media (hover: hover) and (pointer: fine)` 内，触屏上用显式的展开状态（如 `pinned`），否则 `:hover` / `:focus-within` 会粘在最后一次点击上，导致「再点一次收不起来」。

### 数据与宿主目录

- 桌面端应用数据目录固定在 `%APPDATA%\CFST-GUI`，由 `internal/adapters/host/storage.go` 的 `defaultStorageDir()` 给出；WebView2 profile 属于本机缓存，单独落在 `%LOCALAPPDATA%\CFST-GUI\webview2`，由 `internal/adapters/desktop/gui.go` 的 `localAppDataDir()` 给出（`os.UserCacheDir()`，不可用时退回应用数据目录）。两者都在 Windows 上用同一个 `CFST-GUI` 目录名但不同根：不要把 profile 塞回漫游目录（域账号会在登录/注销时整份同步缓存），也不要按 exe 名或 exe 所在目录拼路径（Wails 默认值会得到 `%APPDATA%\CFST-GUI.exe`，APPDATA 缺失时还会退化成 exe 自身）。

### 强制入口

- `.githooks/pre-commit` / `lefthook.yml` → `scripts/checks/frontend-boundary.mjs`（`.sh` / `.ps1` 包装）及 `scripts/checks/frontend-architecture.mjs`：平台运行时与通道引用只允许出现在 `packages/frontend/src/lib/adapters/`（及单元测试 mock），并强制 `views/components/composables -> lib/bridge.ts -> lib/client/* & lib/bridge/* -> lib/adapters/*` 以及 `lib/**` 不得反向依赖 `views/components/composables` 的无环单向分层。
- 前端单测 `packages/frontend/src/lib/bridgeChannel.test.ts`、`adapters/registry.test.ts`、`adapters/desktop/runtime.test.ts`：固定通道判定顺序、适配器分发与宿主地址识别。
- `bash scripts/checks/check.sh` / `scripts/checks/check.ps1` 与 CI 会同时跑桌面/WebUI 适配器测试和上面的门禁。

## 跨端契约

以下内容是跨端契约，修改时必须考虑桌面、WebUI、Android、旧配置和发布更新：

- 配置 schema、默认值、字段净化、导入导出、WebDAV 归档和旧版本迁移。
- 共享业务命令使用 snake_case 字段和稳定分域 ID，经 Wails `App.Invoke`、WebUI `POST /api/command/{command}`、gomobile `mobileapi.Service.Invoke` 传输；平台命令不进入业务核心。
- 命令、配置和事件 schema 分别为 `cfst-gui-command-v2`、`cfst-gui-config-v2`、`cfst-gui-event-v2`。
- 业务事件通道固定为 `probe:event`，生命周期事件名使用 `probe.progress`、`probe.completed` 等 snake_case 名称。
- 存储目录、便携模式、结果文件、输入组、调试日志路径，以及结果/输入源读取的大小上限。
- 发布产物名称、版本注入、update manifest 字段和平台安装模式。

变更跨端契约时，应同步更新测试、`README.md` 或 `docs/` 中对应主题文档，并保留旧数据或旧调用方的兼容路径。

`internal/kernel/appcore/dependency_boundary_test.go` 固定依赖方向：`internal/` 下除 `internal/adapters`、`internal/contracttest` 外的全部共享核心包都必须位于 `internal/kernel/` 下，且不得直接或传递导入 Wails、gomobile、`internal/adapters/**` 或 `apps/android/bridge/mobileapi`。直接 import 由文件级扫描检查（覆盖所有构建标签下的文件），传递依赖由 `go list -deps` 检查；新增共享能力或平台壳代码时必须继续满足该测试。

`internal/contracttest` 固定共享命令结果、配置迁移、分端口策略、上传筛选、调度、任务恢复和事件序列。变更这些行为前先核对 [跨端行为基线](behavior-baseline.md)，只有有意修改契约时才同步更新 golden fixture。

## 验证入口

Go 包枚举必须使用项目脚本提供的过滤逻辑，避免裸 `go test ./...` 扫到 `packages/frontend/node_modules` 中依赖自带的 Go 文件。

推荐命令：

```powershell
pnpm install --frozen-lockfile
pnpm typecheck
pnpm build

# 仅运行 Go 测试时
$goPackages = @(go list ./... | Where-Object { $_ -notmatch '/packages/frontend/node_modules(?:/|$)' })
go test $goPackages
```

文档变更运行：

```powershell
rg -n "\[[^]]+\]\([^)]+\)" README.md docs
```

前端变更至少运行：

```powershell
pnpm typecheck
```
