# UI 切换重影与跨端工具链隐患修复清单

> 状态：已完成本地修复与双端单元/回归验证（待触发 `.github/workflows/release.yml` `verify_only: true` 跑干净 CI Runner 双端全量包）
> 日期：2026-12-03

本文档整理已确认的 12 项问题（UI 切换直接问题 1–4，以及跨端与工具链关联隐患 5、7–13）的可执行修复清单、双向钢人论证与验证门禁。

---

## 执行总览 Checklist

- [x] **Phase 1：前端 UI 切换与并发竞态（1–5）**
  - [x] 1. 主内容区重影：隔离 `root` 过渡、消除 `page-content` 交叉叠影并补 `nextTick` / `skipTransition`
  - [x] 2. 顶部标题叠字且滞后：移除顶栏在 `root` 组中的 250ms 延迟交叉淡入，与主体同帧同步
  - [x] 3. 侧边栏高亮错位：移除侧栏在 `root` 组中的残留淡出，保证激活态同帧切换
  - [x] 4. 滚动条引发横跳：补齐 `scrollbar-gutter: stable both-edges` 并对齐宽窄容器切页抖动处理
  - [x] 5. 高频切换竞态：补导航序列号防串页、DNS/分页异步请求令牌守卫及桌面端切页 `scrollTop` 复位
- [x] **Phase 2：跨端隔离、DPI 与在线更新（8, 9）**
  - [x] 8. 在线更新平台错配：单请求检查阶段校验 Release 资产适用性、对齐 APK 默认命名并补前端降级提示
  - [x] 9. 端隔离与高 DPI 漂移：Android 端隐藏「UI 尺寸设置」，校准 Windows 多屏高 DPI 窗口与视口口径
- [x] **Phase 3：Android targetSDK 37 原生生命周期与安全存储（7, 11, 12）**
  - [x] 7. Android 手势与全面屏：同步前置预测性返回拦截状态（含 Tab 回退）并改用纯 CSS `safe-area-inset` 固定占位
  - [x] 11. 前台服务与假状态：补 `ProbeForegroundService.onTimeout`、`ForegroundServiceStartNotAllowedException` 捕获及切回前台状态重对账
  - [x] 12. SAF 与应用内安装：收敛 `FileProvider` 目录越界调用、补 `canRequestPackageInstalls` 与 `onResume` 续接安装、清理过期 SAF 授权
- [ ] **Phase 4：16KB 页对齐检测与前沿工具链门禁（10, 13）**
  - [x] 10. AAR 16KB 页对齐：修复脚本只匹配单个 `LOAD` 段的假阳性，全量校验 APK 内所有 `.so`
  - [ ] 13. 前沿工具链回归：已核对 `detekt` JVM 目标并补充版本边界注释、补齐 Wails v3 绑定导出与 arity 契约测试（`adapter.test.ts`）；尚待在 GitHub Actions 触发 `release.yml`（`verify_only: true`）验证双端发布产物完整性

---

## Phase 1：前端 UI 切换与并发竞态（1–5）

### 1–3. 主内容区重影、顶部标题叠字滞后、侧边栏高亮错位

#### 现状定位

- 桌面端未使用 `<Transition>` 包裹主视图，而是通过 [useNavigation.ts](../../../packages/frontend/src/composables/useNavigation.ts) 调用 `document.startViewTransition(...)`。
- [styles.css](../../../packages/frontend/src/styles.css) 仅给 `.page-transition-content` 配置了 `view-transition-name: page-content`（旧页 60ms 淡出、新页 80ms 淡入并发叠加造成重影），而 [DesktopShell.vue](../../../packages/frontend/src/components/layout/DesktopShell.vue) 的 `<aside>` 侧边栏与 `<header><h1>{{ routeTitle }}</h1></header>` 未隔离出 `root` 组，仍走浏览器默认 `250ms` 交叉融合动画，导致标题叠字且滞后于主内容 170ms、侧边栏高亮短暂停留旧项。
- `startViewTransition` 回调内同步写入 `selectedView.value`，未 `await nextTick()` 等待 Vue 3.6 Vapor DOM 补丁落定，且连续切页未中断前一个 `ViewTransition`。

#### 修改 Checklist

- [ ] 在 [styles.css](../../../packages/frontend/src/styles.css) 禁用 `::view-transition-group(root)` / `old(root)` / `new(root)` 默认 250ms 交叉动画（`animation: none` / `animation-duration: 0s`），仅对内容区做单向无叠影过渡（先退后进或纯入场 + `mix-blend-mode: normal`）。
- [ ] 检查 [DesktopShell.vue](../../../packages/frontend/src/components/layout/DesktopShell.vue) 侧栏按钮与顶栏标题过渡类名，移除导致激活态延迟的冗长颜色过渡，确保顶栏标题、侧栏激活态与主内容同一帧切换。
- [ ] 在 [useNavigation.ts](../../../packages/frontend/src/composables/useNavigation.ts) 维护 `activeTransition` 引用，新导航到来先调用 `skipTransition()`，并在 `startViewTransition` 回调内 `await nextTick()`。
- [ ] 更新并验证 [useNavigation.test.ts](../../../packages/frontend/src/composables/useNavigation.test.ts)。

#### 双向钢人论证

- **正方钢人（保留并修好 View Transitions API）**：View Transitions 为原生合成器级快照过渡，不增加多余包装节点，不与 Vapor `v-if` 卸载冲突，也符合 `useNavigation.test.ts` 现有测试契约。只要关掉 `root` 默认过渡、`await nextTick()` 并用 `skipTransition()` 防连点，即可一次根治 1–3 三个现象。
- **反方钢人（彻底移除 View Transitions，改为直切或单节点 CSS 入场）**：`startViewTransition` 截图期间会短暂阻断输入响应，且内容高度/宽度差异在 WebView2 下易产生快照几何拉伸；对桌面工具软件，直切或仅对新节点做 60ms 纯入场动画永远不存在新旧图层重影与状态异步。
- **裁决**：优先按正方方案最小改动修复并守住测试契约；若后续在 WebView2 缩放下仍出现快照几何闪跳，立即降级为反方方案（移除 `startViewTransition` 与 `view-transition-name`）。

---

### 4. 滚动条引发横跳

#### 现状定位

- [DesktopShell.vue](../../../packages/frontend/src/components/layout/DesktopShell.vue) 的 `.desktop-content-scroll` 与 [styles.css](../../../packages/frontend/src/styles.css) 的 `.mobile-main` 等虽已声明 `scrollbar-gutter: stable`，但全局 `* { scrollbar-width: none; }` 与 `*::-webkit-scrollbar { display: none; width: 0; height: 0; }` 使滚动条宽度为 0。
- 对于使用 `margin-inline: auto` 居中的 `.app-content`（1680px）和 `.app-content-wide`（1760px），单侧 `stable` 在非零滚动条环境下仍会让居中基准线偏移；且宽窄容器切页时的几何变化会放大视觉横跳。

#### 修改 Checklist

- [ ] 将 [DesktopShell.vue](../../../packages/frontend/src/components/layout/DesktopShell.vue) 中 `.desktop-content-scroll` 的 `scrollbar-gutter: stable` 升级为 `scrollbar-gutter: stable both-edges`。
- [ ] 核查 [styles.css](../../../packages/frontend/src/styles.css) 中其它 `overflow-y: auto` 居中滚动容器是否需要同步 `both-edges`。

#### 双向钢人论证

- **正方钢人**：`margin-inline: auto` 居中容器在单侧 `stable` 下会导致可用宽变化使中心轴左移半个滚动条宽度，补全 `both-edges` 才能在任何滚动条策略下保持绝对水平居中不抖动。
- **反方钢人**：当前全局隐藏了滚动条（宽为 0），`both-edges` 在隐藏态下同样占 0px，而视觉横跳主要来自 `results`/`dns`（1760px）与其它页面（1680px）的刻意宽窄差异以及 `ViewTransition` 几何插值。
- **裁决**：保留 `.app-content` 与 `.app-content-wide` 各自宽度以维持宽表展示空间，同时在 `.desktop-content-scroll` 补全 `stable both-edges` 作为零成本防御，配合第 1 项修复 `ViewTransition` 几何插值。

---

### 5. 高频切换竞态

#### 现状定位

- [useNavigation.ts](../../../packages/frontend/src/composables/useNavigation.ts) 对离开 `settings` 时的 `await deps.autoSaveSettings("navigation")` 缺少并发与最新目标护栏，连点可能使旧导航在 `await` 后倒挂覆盖新页。
- [useDnsRecords.ts](../../../packages/frontend/src/composables/useDnsRecords.ts) 的 `fetchDnsRecords()` 与 `loadDnsProviderSubdomains()` 无请求令牌/过期抛弃校验，切换平台或切离 `dns` 页后旧响应仍会回写 `dnsRecords` 与全局状态。
- [useResults.ts](../../../packages/frontend/src/composables/useResults.ts) 的 `loadMoreResults()` 无并发锁及切离页面/切换 `taskId` 校验。
- [DesktopShell.vue](../../../packages/frontend/src/components/layout/DesktopShell.vue) 未在 `selectedView` 变更时将 `.desktop-content-scroll` 复位 `scrollTop = 0`（而 [MobileShell.vue](../../../packages/frontend/src/components/layout/MobileShell.vue) 已处理）。

#### 修改 Checklist

- [ ] 在 [useNavigation.ts](../../../packages/frontend/src/composables/useNavigation.ts) 增加递增 `navigationSeq`，`await` 离页保存完成后校验序号未过期才执行 `applyNavigation`。
- [ ] 在 [useDnsRecords.ts](../../../packages/frontend/src/composables/useDnsRecords.ts) 为 `fetchDnsRecords` 和 `loadDnsProviderSubdomains` 加上请求递增 ID 及上下文一致性校验，过期响应直接丢弃。
- [ ] 在 [useResults.ts](../../../packages/frontend/src/composables/useResults.ts) 为 `loadMoreResults` 加并发锁，并在写入前校验 `taskId` 未变且当前仍在有效工作区。
- [ ] 在 [DesktopShell.vue](../../../packages/frontend/src/components/layout/DesktopShell.vue) 监听 `selectedView` 变化复位 `.desktop-content-scroll` 的 `scrollTop = 0`（维持当前 `v-if` 销毁重建，不引入 `<KeepAlive>`）。
- [ ] 补充导航连点与 DNS/分页竞态单元测试。

#### 双向钢人论证

- **正方钢人**：Vue 3.6 RC Vapor 下 `<KeepAlive>` 与 `Transition` 钩子叠加易产生失活组件监听器与内存残留；维持 `v-if` 并通过轻量 `seq/token` 抛弃过期回写 + `scrollTop = 0`，改动最小且彻底杜绝串页与假数据。
- **反方钢人**：前端丢弃结果并不能中止 Go 后端正在运行的 HTTP/DNS 请求；且切去「看板」再回「结果」时重置 `scrollTop = 0` 会丢失原浏览位置。
- **裁决**：鉴于当前跨端桥接为单次命令调用模型，先以「前端 `seq/token` 护栏 + 切页 `scrollTop = 0`」消除串页回写；不引入 `<KeepAlive>`，后续如有滚动记忆诉求可用轻量 `Map<ViewName, number>` 单独恢复。

---

## Phase 2：跨端隔离、DPI 与在线更新（8, 9）

### 8. 在线更新平台错配与资产命名一致

#### 现状定位

- [.github/workflows/release.yml](../../../.github/workflows/release.yml) 仅发布 Windows 与 Android 产物及 GHCR 镜像，无 Linux tar.gz 资产，导致 [build-release.sh](../../../scripts/build/build-release.sh) 生成的 `cfst-gui-update-manifest.json` 不含 `linux/amd64` 条目。
- [host.go](../../../internal/adapters/host/host.go) 的 `CheckForUpdates()` 仅靠 [update.go](../../../internal/adapters/host/update.go) 对比 `tag_name` 返回 `update_available: true`，不检查当前平台是否有可下载资产，导致 `linux/amd64` 用户点击下载后才报错失败。
- [updatecore/update.go](../../../internal/kernel/domain/updatecore/update.go) 中 `DefaultReleaseAssetName("android", "arm64")` 返回 `"cfst-gui-android-release.apk"`，与实际产物 `"cfst-gui-android-arm64-v8a-release.apk"` 不一致。

#### 修改 Checklist

- [ ] 在 [update.go](../../../internal/kernel/domain/updatecore/update.go) 修正 `DefaultReleaseAssetName("android", "arm64")` 为 `"cfst-gui-android-arm64-v8a-release.apk"`，与 `build/artifacts/release/android/` 命名对齐。
- [ ] 在 [update.go](../../../internal/adapters/host/update.go) 保持 `checkGitHubReleaseForUpdate` **仅请求 1 次 `/releases/latest` API**（守住 [update_test.go](../../../internal/adapters/host/update_test.go) 的 `TestCheckGitHubReleaseForUpdate` 断言），利用响应自带的 `release.Assets` 名称列表及 `installMode` 判定当前平台是否在发行清单内，补充平台支持状态字段与降级提示文案。
- [ ] 在 [useAppUpdate.ts](../../../packages/frontend/src/composables/useAppUpdate.ts) 与 [SettingsGeneralDomain.vue](../../../packages/frontend/src/components/settings/SettingsGeneralDomain.vue) 处理非发行平台降级提示：禁用「下载并安装」按钮并引导前往发行页或使用 Docker 镜像更新。
- [ ] 核对 [build-release.sh](../../../scripts/build/build-release.sh) 默认 `CFST_RELEASE_TARGETS` 与 CI 发布范围说明一致性；补 Go 单元测试覆盖 `linux/amd64` 检查降级场景。

#### 双向钢人论证

- **正方钢人**：利用 `/releases/latest` 响应已携带的 `release.Assets` 判断平台可用性，既能在「检查更新」阶段立即给 `linux/amd64` 等非发行平台准确降级提示，又严格维持 1 次 HTTP 请求，不破坏 `update_test.go` 契约与 GitHub API 限流预算。
- **反方钢人**：真正权威的平台资产表在 `cfst-gui-update-manifest.json` 中，仅看文件名列表不够严谨；或者干脆把 Linux WebUI tar.gz 也纳入 CI Release 发布。
- **裁决**：不越权修改 CI 发布资产范围，采用正方方案「单请求基于 `release.Assets` + `installMode` 的降级判定 + 前端按钮禁用引导」，同时对齐 `DefaultReleaseAssetName` 兜底命名。

---

### 9. 端隔离与高 DPI 漂移

#### 现状定位

- [SettingsGeneralDomain.vue](../../../packages/frontend/src/components/settings/SettingsGeneralDomain.vue) 的「UI尺寸设置」折叠块未在 Android 端隐藏。
- [wails.exe.manifest](../../../build/windows/wails.exe.manifest) 启用 `permonitorv2`，而 [useViewport.ts](../../../packages/frontend/src/composables/useViewport.ts) 同时混用 Wails `Width()/Height()`（[runtime.ts](../../../packages/frontend/src/lib/adapters/desktop/runtime.ts)）与 `window.innerWidth/innerHeight`，跨屏或高 DPI 缩放下非客户区边框与 DPI 换算偏差易引发预设匹配失准或位置偏移。

#### 修改 Checklist

- [ ] 在 [SettingsGeneralDomain.vue](../../../packages/frontend/src/components/settings/SettingsGeneralDomain.vue) 中对「UI尺寸设置」增加 `v-if="appInfo.platform !== 'android' && platform !== 'mobile'"` 端隔离，并同步 [useSettingsSections.ts](../../../packages/frontend/src/components/settings/useSettingsSections.ts) 返回键闭合逻辑（跳过未挂载项）。
- [ ] 在 [useViewport.ts](../../../packages/frontend/src/composables/useViewport.ts) 与桌面宿主适配层实测并统一 `SetSize` / `Width` / `Height` 与 `window.innerWidth` 在 100%/125%/150% 多屏缩放下的数值口径，增加 `devicePixelRatio` 诊断记录及预设匹配容差。

#### 双向钢人论证

- **正方钢人**：Android 端视口由系统全权控制，隐藏「UI 尺寸设置」符合平台隔离原则；Windows 多屏不同缩放下显式校准窗口尺寸与 CSS 视口，能防止预设反复切换失败或居中跑偏。
- **反方钢人**：Wails v3 底层已经针对 `permonitorv2` 做了 DIP 转换，如果在前端自行按 `devicePixelRatio` 乘除，反而可能造成双重缩放；移动版保留只读视口信息偶尔便于排查折叠屏宽度。
- **裁决**：Android 端按明确需求**直接隐藏「UI 尺寸设置」**（保留上方版本/平台一行信息即可）；Windows 高 DPI 修复**严禁前端盲目乘除 DPR**，先确认 Wails `Width()/SetSize()` 返回口径，再对非客户区边框差做容差匹配与居中后二次校对。

---

## Phase 3：Android targetSDK 37 原生生命周期与安全存储（7, 11, 12）

### 7. Android 预测性返回拦截与纯 CSS Edge-to-Edge 安全区

#### 现状定位

- [AndroidManifest.xml](../../../apps/android/app/src/main/AndroidManifest.xml) 未显式协调预测性返回策略；[MainActivity.kt](../../../apps/android/app/src/main/java/io/github/axuitomo/cfstgui/MainActivity.kt) 通过 `OnBackPressedCallback` 异步调用 `webView.evaluateJavascript` 再切换 `isEnabled` 透传系统返回，破坏预测性返回动画连续性；且 [useAndroidBackHandler.ts](../../../packages/frontend/src/composables/useAndroidBackHandler.ts) 缺少 Tab 级返回拦截（非 `dashboard` 页按返回直接退后台/退出）。
- [MainActivity.kt](../../../apps/android/app/src/main/java/io/github/axuitomo/cfstgui/MainActivity.kt) 与 [AndroidWindowInsets.kt](../../../apps/android/app/src/main/java/io/github/axuitomo/cfstgui/AndroidWindowInsets.kt) 对父容器设置了 `systemBars` padding 并把 `Insets.NONE` 传给 WebView，同时 [styles.css](../../../packages/frontend/src/styles.css) 与 [index.html](../../../packages/frontend/index.html) 把 `html[data-cfst-android="true"]` 下的 `--cfst-safe-*` 强行置为 `0px`。

#### 修改 Checklist

- [ ] **Tab 返回与预测性返回同步**：
  - [ ] 在 [App.vue](../../../packages/frontend/src/App.vue) / [useAndroidBackHandler.ts](../../../packages/frontend/src/composables/useAndroidBackHandler.ts) 增加 Tab 级兜底：非 `dashboard` 且无浮层/子层消耗时，切回 `dashboard` 并返回 `true`。
  - [ ] 在 [CfstPlugin.kt](../../../apps/android/app/src/main/java/io/github/axuitomo/cfstgui/CfstPlugin.kt) 与 [MainActivity.kt](../../../apps/android/app/src/main/java/io/github/axuitomo/cfstgui/MainActivity.kt) 增加前端同步写入的 `canInterceptBack` 状态（由 `watch` 在弹窗/子层/`selectedView !== 'dashboard'` 变化时即时同步），直接驱动 `backCallback.isEnabled`，在根页无浮层时完全交还系统预测性返回手势。
- [ ] **纯 CSS `safe-area-inset` Edge-to-Edge**：
  - [ ] 改造 [MainActivity.kt](../../../apps/android/app/src/main/java/io/github/axuitomo/cfstgui/MainActivity.kt)：移除对 `insetHost` 应用 `systemBars | displayCutout` 的原生 `setPadding` 及将 `systemBarTypes` 归零的拦截，仅保留必要 Edge-to-Edge 透明栏配置与软键盘 IME 兼容。
  - [ ] 移除 [styles.css](../../../packages/frontend/src/styles.css) 与 [index.html](../../../packages/frontend/index.html) 中 `html[data-cfst-android="true"]` 对 `--cfst-safe-*` 的 `0px` 覆盖，统一由 `env(safe-area-inset-*, 0px)` 固定占位（若检测到老版本 WebView `env()` 为 0，补充原生 dp 兜底变量）。

#### 双向钢人论证

- **正方钢人**：前置同步 `backCallback.isEnabled` 是 targetSDK 37 下唯一不破坏系统预测性返回预览动画的做法；让 WebView 真正全屏绘制并用 CSS `safe-area-inset` 为顶栏/底栏占位，背景色能自然延伸至状态栏与手势条下，消除原生 padding 状态机抖动。
- **反方钢人**：原 `AndroidWindowInsetsState` 专门解决了旧 Android WebView 横屏/失焦/IME 叠加 Bug；部分定制 ROM WebView 在无原生 padding 时可能出现 `env(safe-area-inset-bottom)` 返回 `0px` 或键盘弹出时底栏顶起异常。
- **裁决**：**采纳正方方案**，但保留**安全垫**：① 仅取消 `systemBars` 的原生 padding 与拦截，保留 IME 避让检查；② 若 `env(safe-area-inset-*)` 在特定 ROM 返回 `0`，允许注入原生安全区 `dp` 作为 `max(env(...), var(--cfst-native-safe-*))` 兜底。

---

### 11. 前台服务与假状态

#### 现状定位

- [SchedulerWorker.kt](../../../apps/android/app/src/main/java/io/github/axuitomo/cfstgui/SchedulerWorker.kt) 在后台 Worker 直接调用 `startForegroundService`；[ProbeForegroundService.kt](../../../apps/android/app/src/main/java/io/github/axuitomo/cfstgui/ProbeForegroundService.kt) 与 [AndroidProbeStart.kt](../../../apps/android/app/src/main/java/io/github/axuitomo/cfstgui/AndroidProbeStart.kt) 未专门捕获 `ForegroundServiceStartNotAllowedException`，且 `ProbeForegroundService` 未重写 `onTimeout(startId, fgsType)`（Android 15+ `dataSync` 超 6h 会触发系统异常强杀）。
- [useStartupSync.ts](../../../packages/frontend/src/composables/useStartupSync.ts) 仅在 `onMounted` 调用 `restoreAndroidRuntime()`；若 `ProbeForegroundService` 在后台被系统杀掉或超时销毁（`onDestroy` 未发终态事件），前端切回前台时仍残留 [dashboardCacheSync.ts](../../../packages/frontend/src/lib/startup/dashboardCacheSync.ts) 或内存中的「测速中/运行中」状态。

#### 修改 Checklist

- [ ] 在 [ProbeForegroundService.kt](../../../apps/android/app/src/main/java/io/github/axuitomo/cfstgui/ProbeForegroundService.kt) 实现 `onTimeout(startId, fgsType)` 优雅收尾与落盘；在 `onDestroy()` 中若 `executionActive` 仍为 true 则补发 `probe.failed` 合成事件并释放状态。
- [ ] 在 [AndroidProbeStart.kt](../../../apps/android/app/src/main/java/io/github/axuitomo/cfstgui/AndroidProbeStart.kt)、[ProbeForegroundService.kt](../../../apps/android/app/src/main/java/io/github/axuitomo/cfstgui/ProbeForegroundService.kt) 与 [SchedulerWorker.kt](../../../apps/android/app/src/main/java/io/github/axuitomo/cfstgui/SchedulerWorker.kt) 显式捕获 `ForegroundServiceStartNotAllowedException`（API 31+）/ `IllegalStateException`，给出权限/省电限制提示并在定时 Worker 后台受限时优雅降级或重排。
- [ ] 在 [useStartupSync.ts](../../../packages/frontend/src/composables/useStartupSync.ts) 监听 `visibilitychange`（`visible`）与 `focus`：当 Android 端前端认为 `hasActiveTask` 或处于 `running`/`preparing` 时，立即调用 `restoreAndroidRuntime()` 与 `AndroidRuntimeStatus` 对账，若原生 `foreground_service_running === false` 且 `runtime_attached === false`（排除刚提交任务的短宽限期），立即清除假状态并回写看板缓存。

#### 双向钢人论证

- **正方钢人**：`onTimeout` 是 Android 15+/targetSDK 37 对 `dataSync` FGS 的强制合规要求；`visibilitychange` 按需重对账能直接根治「后台被杀后 UI 假装还在测速」的痛点，且空闲态零额外调用。
- **反方钢人**：`SchedulerWorker` 若后台绕过 FGS 直接跑全量测速会撞 WorkManager 10 分钟限制；且任务刚点启动尚未完成 `onStartCommand` 时，若立刻切屏触发 `visibilitychange` 强行复位可能误伤启动过程。
- **裁决**：`SchedulerWorker` 捕获 `ForegroundServiceStartNotAllowedException` 后仅降级执行轻量或记录受限告警提示开启后台豁免（不盲目替代长测速）；前台对账增加 `taskActionInFlight` 与启动宽限期保护，避免误复位。

---

### 12. SAF 与应用内安装

#### 现状定位

- [file_paths.xml](../../../apps/android/app/src/main/res/xml/file_paths.xml) 仅允许 `files/update_downloads/`（由 [check-android-fileprovider-resources.sh](../../../scripts/checks/check-android-fileprovider-resources.sh) 强制守卫），但 [AndroidTargetOpener.kt](../../../apps/android/app/src/main/java/io/github/axuitomo/cfstgui/AndroidTargetOpener.kt) 的 `openLocalDirectory()` 对任意本地目录调用 `FileProvider.getUriForFile`，存在运行时崩溃隐患。
- [AndroidUpdateInstallFlow.kt](../../../apps/android/app/src/main/java/io/github/axuitomo/cfstgui/AndroidUpdateInstallFlow.kt) 与 [AndroidUpdateInstaller.kt](../../../apps/android/app/src/main/java/io/github/axuitomo/cfstgui/AndroidUpdateInstaller.kt) 未检查 `canRequestPackageInstalls()` 引导授权，且未在 `MainActivity.onResume()` 处理「去设置页授权后返回」或「后台下载完成后切回前台（绕过 BAL 限制）」自动续接拉起 APK 安装器；清理还依赖 `Thread.sleep(10 min)` 守护线程。
- [AndroidPathSelectionResults.kt](../../../apps/android/app/src/main/java/io/github/axuitomo/cfstgui/AndroidPathSelectionResults.kt) 吞掉 `takePersistableUriPermission` 的 `SecurityException`，且未清理旧的持久化 URI 授权。

#### 修改 Checklist

- [ ] 收敛 [AndroidTargetOpener.kt](../../../apps/android/app/src/main/java/io/github/axuitomo/cfstgui/AndroidTargetOpener.kt) 的 `openLocalDirectory()`，不再对私有数据目录调用 `FileProvider.getUriForFile`（改由 SAF 目录或单文件导出/分享入口替代），确保不违反 `check-android-fileprovider-resources.sh` 安全红线。
- [ ] 在 [AndroidUpdateInstaller.kt](../../../apps/android/app/src/main/java/io/github/axuitomo/cfstgui/AndroidUpdateInstaller.kt) / [AndroidUpdateInstallFlow.kt](../../../apps/android/app/src/main/java/io/github/axuitomo/cfstgui/AndroidUpdateInstallFlow.kt) 增加 `canRequestPackageInstalls()` 检查：未授权时保存挂起的 APK 路径并跳转 `Settings.ACTION_MANAGE_UNKNOWN_APP_SOURCES`；若下载完成时 App 不在前台，也记录待安装标记。
- [ ] 在 [MainActivity.kt](../../../apps/android/app/src/main/java/io/github/axuitomo/cfstgui/MainActivity.kt) `onResume()` 检查是否有挂起的待安装 APK（且已获安装权限并处于前台），自动触发一次安装 Intent 并立即清除标记；移除 `Thread.sleep(10min)`，保留启动清理与 `UpdatePackageCleanupReceiver`。
- [ ] 在 [AndroidPathSelectionResults.kt](../../../apps/android/app/src/main/java/io/github/axuitomo/cfstgui/AndroidPathSelectionResults.kt) 持久化新目录 URI 时释放过期旧 Tree URI 授权，失败不再静默忽略；在 [AndroidStorageBridge.kt](../../../apps/android/app/src/main/java/io/github/axuitomo/cfstgui/AndroidStorageBridge.kt) 提供权限失效主动提示。

#### 双向钢人论证

- **正方钢人**：严守 `file_paths.xml` 最小暴露边界是安全合规基线；`canRequestPackageInstalls()` + `onResume` 一次性续接安装能打通高版本 Android 授权/后台下载回前台断链；定期释放旧 SAF URI 授权能防止长期使用耗尽系统配额。
- **反方钢人**：直接在 `file_paths.xml` 暴露私有根目录代码最少；在 `onResume` 自动弹安装器若用户本来是取消授权返回，可能造成二次弹窗干扰。
- **裁决**：**不放开 `file_paths.xml` 宽路径**（从调用侧收敛）；`onResume` 续接严格绑定「刚发起安装/授权流程且当前 `canRequestPackageInstalls() == true`」的一次性状态标记，若用户未授权返回则只清除挂起标记并提示，不死循环弹窗。

---

## Phase 4：16KB 页对齐检测与前沿工具链门禁（10, 13）

### 10. AAR 16KB 页对齐校验加固

#### 现状定位

- [build-release.sh](../../../scripts/build/build-release.sh) 与 [build-android-mobile.sh](../../../scripts/build/build-android-mobile.sh) 已传入 `-Wl,-z,max-page-size=16384 -Wl,-z,common-page-size=16384`；但 [check-android-page-alignment.sh](../../../scripts/checks/check-android-page-alignment.sh) 第 71 行 `awk '/LOAD/ {print $NF}' | grep -qx '0x4000'` 只要有一个 `LOAD` 段是 `0x4000` 即通过，且未遍历校验 APK 内除 `libgojni.so` 之外的其他 `.so`。

#### 修改 Checklist

- [ ] 修改 [check-android-page-alignment.sh](../../../scripts/checks/check-android-page-alignment.sh)：要求 `readelf -l` 输出的**全部** `LOAD` 段对齐值均满足 `16KB` 整倍数（`0x4000` / `0x10000` 等），否则报错退出。
- [ ] 在同一脚本中解压并扫描所有供给 APK 内 `lib/*/*.so`，确保无任何第三方原生库出现 `4KB`（`0x1000`）段对齐。

#### 双向钢人论证

- **正方钢人**：修复 `grep -qx` 的「存在即通过」假阳性漏洞并全量扫 APK `.so`，成本极低却能彻底拦住未来 NDK/第三方库升级造成的 16KB 静默退化。
- **反方钢人**：目前只有 `libgojni.so` 一个原生库且 `zipalign -c -P 16` 已覆盖 ZIP 条目对齐，改造脚本属于防御性加固。
- **裁决**：**必须修复校验脚本假阳性逻辑**，杜绝隐患漏网。

---

### 13. 前沿工具链回归与 CI 验证闭环

#### 现状定位

- 仓库使用 `Go 1.27.4`、`Wails v3.2.0-nightly.20261103`、`Vue 3.6.0-rc.15`（全量 Vapor）、`Vite ^8.3.8`、`TS ~6.0.3`、`JDK 25`、`AGP 9.5.1`、`Gradle 9.9.1`、`SDK 37`、`NDK 30`。
- [adapter.ts](../../../packages/frontend/src/lib/adapters/desktop/adapter.ts) 顶部使用 `@ts-expect-error` 跳过生成绑定类型检查；[apps/android/app/build.gradle](../../../apps/android/app/build.gradle) 中 `detekt` 仍配置 `jvmTarget = "17"`（主工程已强制 `VERSION_25`）。

#### 修改 Checklist

- [ ] 核查 [apps/android/app/build.gradle](../../../apps/android/app/build.gradle) 中 `detekt` 的 `jvmTarget` 与 JDK 25 / Kotlin 2.4.21 兼容性，能升则统一或显式注释版本边界原因。
- [ ] 核查 [adapter.ts](../../../packages/frontend/src/lib/adapters/desktop/adapter.ts) 与 `wails3 generate bindings` 生成产物的一致性校验（确认 `verify-generated.sh` 及前端类型检查可捕获绑定签名变更而非被 `@ts-expect-error` 掩盖）。
- [ ] 遵循单一门禁原则（仅在 [.github/actions/quality-gate/action.yml](../../../.github/actions/quality-gate/action.yml) 与 [.github/workflows/release.yml](../../../.github/workflows/release.yml) 维护验证链路），通过 `release.yml`（`verify_only: true`）在干净 CI Runner 中验证最新修改后的 Windows 与 Android 双端产物完整性。

#### 双向钢人论证

- **正方钢人**：多条前沿/nightly 依赖耦合极高，守住「单一门禁 + 绑定契约校验 + 干净 CI 双端完整性验证」能防止工具链暗改导致运行时断链。
- **反方钢人**：把全量 Windows/Android 打包塞进每次分支 `quality` 门禁会拖慢日常反馈循环；精确锁版本本身已隔离外部变更。
- **裁决**：维持**分级门禁**——分支门禁跑轻量生成一致性 + 单测 + lint/typecheck，发布/工具链变更后必跑 `release.yml`（`verify_only: true`）验证双端全量产物。

---

## 整体验证清单

- [x] 代码改动后常规快检：`pnpm check:fast`（已通过）。
- [x] 前端测试与布局：`pnpm --dir packages/frontend test`（Vitest 全过）、`pnpm test:layout`（4 passed）、`tests/ui-regression.spec.ts`（11 passed）、`tests/webui-smoke.spec.ts`（12 passed）、`pnpm check:vapor`、`pnpm check:stringcode`。
- [x] Go 后端测试：`go test -race ./internal/adapters/host/... ./internal/kernel/domain/updatecore/...` 与 `apps/desktop`、`apps/webui` 构建。
- [x] Android 检查：`scripts/checks/check-android-fileprovider-resources.sh`、`check-android-page-alignment.sh` 语法检查、Gradle `testDebugUnitTest` / `ktlintCheck` / `detektDebug` / `detektDebugUnitTest`。
- [x] 文档链接检查：`scripts/checks/docs-check.sh`（103 markdown files passed）。
- [ ] CI 干净验证：`.github/workflows/release.yml`（`verify_only: true`）全量校验 Windows 与 Android 双端产物（需在 GitHub Actions 环境触发）。

> **审计修正注记**：
>
> 1. 第 9 项「UI 尺寸设置」仅按 `appInfo.platform !== 'android'` 隔离，未叠加 `platform !== 'mobile'`，以免桌面端切换 `390x844` / `768x1024` 预览后隐藏该分区并破坏 `phone-settings.aria.yml`。
> 2. 第 8 项保留 `scripts/build/build-release.sh` 默认 `CFST_RELEASE_TARGETS:-windows,linux,android}` 以守住 `scripts/checks/release-preflight.sh` 契约，CI 发布范围与单请求 `release.Assets` 校验已对齐。
> 3. 第 13 项经实测 `dev.detekt:2.0.0-alpha.6` 内嵌 `kotlin-compiler-embeddable:2.1.0` 最高仅支持 JVM 23，故保留 `jvmTarget = "17"` 并补充注释边界说明。
