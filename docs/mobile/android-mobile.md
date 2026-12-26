# Android Mobile Architecture

桌面端继续使用 Wails。Android 端使用 Vue + Capacitor `9.2.1` + Cordova Android `15.1.0` + AGP 9 内置 Kotlin（顶层 KGP classpath 固定 `2.5.0`）+ gomobile AAR，并通过 `apps/android/bridge/mobileapi`（导出 Java 包 `mobileapi`）复用 Go 探测核心。

Android 端要求 Android System WebView 111+（Huawei WebView 沿用 Capacitor 默认的最低主版本 10）；启动时会检查当前 WebView 主版本，低于要求时弹出原生更新提示并跳转应用商店。

移动端切换底部导航页面时，新页面从顶部显示；重复点击当前页面不会重置滚动位置。
Android 页面切换不使用整页快照过渡，以减少 WebView 绘制负担；桌面端的页面过渡保持不变。
展开/收起不做过渡：容器高度瞬时到位，内容不淡入也不位移。淡入（`opacity`）与位移会跟同一帧的布局变化叠成一次闪烁，比硬跳更刺眼；逐帧改高度的过渡又会触发布局、不进合成层。所以折叠面板接受一次瞬时位移，换取不闪。
设置页不再区分普通/高级模式：所有分区默认展示，折叠的分区首次展开时才构建表单内容。配置中的 `ui.settings_mode` 仍写入 `advanced`，旧配置的 `basic` 值读取时忽略。
软键盘弹出时窗口由 Native `insetHost` 父容器（`MainActivity` 对 `WebView` 的父容器设 `padding`，严禁直接对 `bridge.webView` 设 `padding`）统一承担系统栏安全区与 IME 的物理避让；Capacitor 内置 `SystemBars` 插件配置为 `insetsHandling: "disable"`、`Keyboard` 配置为 `resize: "none"` 且 `resizeOnFullScreen: false`，前端 `html[data-cfst-android="true"]` 将 `--cfst-safe-*` 归零并通过 Flex `height: 100%` 占据安全可用视口，彻底消除双重留白与双重缩容。横屏 914×411 视口弹出键盘时剩余高度仅约 124 CSS px，因此仍需在判定为键盘打开时通过 `html[data-cfst-android-keyboard="open"]` 收起底部导航（并在极矮横屏高度下收起移动标题栏），并在底部选择抽屉定位时通过 `getBoundingClientRect()` 按需执行无动画 `scrollIntoView({ behavior: "auto", block: "center", inline: "nearest" })`（`packages/frontend/src/composables/useAndroidSelectPicker.ts`），保证输入中的字段可见且不引入逐帧布局重排或触摸取消后的假死。
WebView 的 renderer 优先级由 `MainActivity.applyWebViewRendererPolicy()` 在启动时设置为 `RENDERER_PRIORITY_IMPORTANT` + `waivedWhenNotVisible`：可见时保持正常优先级，切到后台后把回收优先级让给系统的内存压力判断，减少被整进程 low-memory kill 的概率。它只影响不可见时的回收顺序，不暂停 JS，探测进度与通知照常；renderer 真被回收时仍走 `onRenderProcessGone` 的 WebView 重建路径。

Android 原生层已从单体 Java plugin 迁移为 Kotlin。Capacitor 入口仍是 `CfstPlugin.kt`，但 SAF、导入导出、存储迁移、更新下载、通知权限、前台任务和调度等职责拆分到同目录下的 `Android*` Kotlin 文件，并配套迁移为 Kotlin 单元测试。

## Android Studio 真机调试

Android Studio 运行配置（`.run/APP.run.xml`）未随仓库提交。首次调试按以下顺序准备，并在第 5 步自行新建名为 `APP` 的运行配置：

1. 安装 JDK 25，并在 Android Studio 的 `Settings > Build, Execution, Deployment > Build Tools > Gradle` 中把 Gradle JDK 设为 JDK 25。
2. 使用 SDK Manager 安装 Android SDK Platform 37、Build Tools 37.0.0、NDK 30.0.16248370 和 Android SDK Platform-Tools。
3. 在仓库根目录执行 `pnpm --dir packages/frontend install`，再执行 `go install golang.org/x/mobile/cmd/gomobile@v0.0.0-20261202152028-1141fba19917` 和 `gomobile init`。
4. 在仓库根目录执行 `bash scripts/build/build-android-mobile.sh`。此命令会生成 Android Studio 构建所需但不提交仓库的 Web assets 和 `apps/android/app/libs/mobileapi.aar`。
5. Android Studio 只打开 `apps/android` 目录，等待 Gradle Sync 完成，然后新建并选择名为 `APP` 的运行配置。
6. 手机启用“开发者选项”和“USB 调试”，连接后执行 `adb devices` 确认状态为 `device`；在设备列表选择该手机，点击 Run 或 Debug。

真机必须是 `arm64-v8a`。`APP` 使用 debug 签名，不需要配置 Release keystore 环境变量。更改 Kotlin/Android 资源后可以直接从 Android Studio 重跑；更改 Go、前端或 Capacitor 配置后，先重新执行 `bash scripts/build/build-android-mobile.sh` 再运行。若 Android Studio 提示找不到 `mobileapi.aar` 或 Web assets，说明第 4 步尚未完成。

## Build

```powershell
go install golang.org/x/mobile/cmd/gomobile@v0.0.0-20261202152028-1141fba19917
gomobile init
bash scripts/build/build-android-mobile.sh
```

调试构建脚本会执行：

1. `packages/frontend` 生产构建。
2. `pnpm exec cap sync android` 同步 Web assets 和 Capacitor 生成文件到 `apps/android`。
3. `scripts/checks/check-android-fileprovider-resources.sh` 检查 `@xml/file_paths` 唯一、`res/raw/keep.xml` 保留规则有效，且 FileProvider 只暴露私有 `update_downloads/`。
4. `gomobile bind -target=android/arm64 -androidapi 21 -ldflags '-linkmode external -extldflags "-Wl,-z,max-page-size=16384 -Wl,-z,common-page-size=16384"'` 对 `github.com/axuitomo/CFST-GUI/apps/android/bridge/mobileapi` 生成 `apps/android/app/libs/mobileapi.aar`。默认 `CGO_ENABLED=0`。
5. `apps/android/gradlew assembleDebug` 输出 ARM64 APK。
6. 每次 bind 前后清理系统临时目录中的 `gomobile-*` 残留；gomobile 超时默认 1800 秒，可通过 `CFST_GOMOBILE_TIMEOUT_SECONDS` 覆盖。

`CFST_GOMOBILE_CGO_ENABLED` 可设置为 `1` 以显式启用 CGO。

Release 发行包由仓库根目录的统一脚本生成：

```powershell
$env:CFST_ANDROID_KEYSTORE = 'C:\path\to\release.jks'
$env:CFST_ANDROID_KEYSTORE_PASSWORD = '...'
$env:CFST_ANDROID_KEY_ALIAS = '...'
$env:CFST_ANDROID_KEY_PASSWORD = '...'
bash scripts/build/build-release.sh
```

也可以只构建 Android 资产：`bash scripts/build/build-release.sh android`。完整 GitHub Release 由 `.github/workflows/release.yml` 分平台构建桌面和 Android 资产，再集中生成 `cfst-gui-update-manifest.json`。

Release 签名只从环境变量读取，不把 keystore 或密码写入仓库。

Android Release 和 Debug 均默认开启探测调试日志（`probe.debug: true`），使用现有结构化详细日志和诊断导出。该默认值适用于首次启动及缺少此字段的配置；已保存的显式 `false` 会保留，用户仍可在设置中关闭日志。日志在运行探测时生成。

统一 Android 发布构建同时生成 Release 和 Debug APK，共用同一次前端构建与 gomobile AAR。主 Release 与 Android Release Resubmit 工作流额外上传 `android-debug` CI artifact，其中包含 `cfst-gui-android-arm64-v8a-debug.apk`；在 Actions 对应运行的 Artifacts 中下载。构建会校验两个 APK 的版本、ABI、manifest 和 16KB 对齐，并要求 Debug APK 带有 `application-debuggable` 标志。

Debug APK 使用 Gradle debug 签名，支持 adb / Android Studio 附加调试及 WebView 调试。Debug 的 applicationId 为 `io.github.axuitomo.cfstgui.debug`，Release 保持 `io.github.axuitomo.cfstgui`，两者可以共存安装，互不覆盖；Debug 数据与 Release 数据相互隔离。GitHub Release 和自动更新 manifest 继续使用正式签名的 Release APK。

Android 原生库要求同时满足两件事：

- `libgojni.so` 的 ELF `LOAD` 段按 16KB (`0x4000`) 对齐，保证 Android 15/16 的 16KB 页设备不落入兼容模式。
- APK 继续保持标准 `zipalign` 对齐，这样 16KB 原生库依然兼容 4KB 页设备。

当前仓库通过 `-Wl,-z,max-page-size=16384` 与 `-Wl,-z,common-page-size=16384` 一起实现这一点；`common-page-size=16384` 不能删除，否则 16KB / 4KB 双兼容会退化。每次 Debug / Release 构建结束后，脚本会检查 ARM64 APK：

```bash
bash scripts/checks/check-android.sh \
  apps/android/app/libs/mobileapi.aar \
  apps/android/app/build/outputs/apk/debug/app-arm64-v8a-debug.apk
```

验收重点是：

- `llvm-readelf -l` 看到 `libgojni.so` 的 `LOAD` 段 `Align` 为 `0x4000`
- `zipalign -c -P 16 -v 4` 校验 APK 通过
- `aapt` 校验 APK 内最终 manifest 中的 SDK、通知权限、dataSync / specialUse 前台服务、FileProvider 和更新清理 receiver 声明

## Outputs

Debug APK 输出在：

- `apps/android/app/build/outputs/apk/debug/app-arm64-v8a-debug.apk`
- `build/artifacts/release/android/cfst-gui-android-arm64-v8a-debug.apk`（统一发布构建额外复制，CI artifact 为 `android-debug`）

发行版只保留 ARM64 Android APK，并参与统一更新 manifest：

- `build/artifacts/release/android/cfst-gui-android-arm64-v8a-release.apk`
- `build/artifacts/release/cfst-gui-update-manifest.json`

`arm64-v8a` 是当前 Android 构建唯一支持的 ABI。

Android 在线更新会直连 GitHub 官方 HTTPS 地址读取 Releases latest 和 `cfst-gui-update-manifest.json`，重定向也只允许 GitHub 官方主机，不通过第三方加速服务读取元数据。整条元数据请求链限时 8 秒，响应上限为 2 MiB。根据当前 ABI 选择 APK；没有 manifest 或可匹配条目时，ARM64 设备优先选择当前 ARM64 资产，也兼容旧通用包，并使用官方 Release 资产的 SHA256 digest。缺少有效可信 SHA256 时拒绝自动安装，可改从官方发布页下载。只有 APK 文件下载会竞速 GitHub 加速候选链（`ghproxy.vip`、`gh.3w.pm`、`gh.ddlc.top` 和原始地址），全程不读取环境代理；每个候选写入独立 `.part` 文件，最快完成且通过可信 SHA256 校验的候选才原子替换到应用私有 `files/update_downloads/`，再通过 FileProvider content URI 拉起系统安装确认。`downloaded_path` 返回 `应用内更新/<apk-name>`；`file_paths.xml` 仅暴露私有更新目录。配置、运行时、导出和 WebDAV 目录不受影响，新旧 APK 必须使用同一签名证书。
SQLite gomobile 前置验证可单独执行（需要 Android API 21、NDK 和已下载依赖）：

```bash
HTTP_PROXY=http://127.0.0.1:7890 HTTPS_PROXY=http://127.0.0.1:7890 ALL_PROXY=http://127.0.0.1:7890 \
  CGO_ENABLED=0 gomobile bind -tags sqliteprobe -androidapi 21 -target=android/arm64 \
  -o /tmp/cfst-sqlite-aar/sqlitegate.aar \
  github.com/axuitomo/CFST-GUI/apps/android/bridge/sqlitegate
```

该门禁会编译 `modernc.org/sqlite` 的 ARM64 AAR（默认构建已通过 `sqliteprobe` build tag 隔离，主端不再编译或链接该驱动），并通过 `scripts/checks/check-android-page-alignment.sh` 检查 `libgojni.so` 的 16KB 对齐。`sqlitegate` 的桌面 CRUD 与 200 并发写测试位于 `internal/kernel/infra/sqliteprobe`（需传 `-tags sqliteprobe` 运行）；真机 CRUD 仍需在 Android 测试宿主中执行。

## Validation

Android 原生层迁移或工具链升级后，至少运行：

```bash
cd apps/android
./gradlew buildEnvironment
./gradlew testDebugUnitTest
./gradlew lintDebug
./gradlew assembleDebug
cd ../..
bash scripts/checks/android-doctor.sh
bash scripts/checks/check-android.sh \
  apps/android/app/libs/mobileapi.aar \
  apps/android/app/build/outputs/apk/debug/app-arm64-v8a-debug.apk
bash scripts/checks/release-preflight.sh 2.3.5 --allow-dirty
```

`scripts/checks/check-android.sh` 对显式传入的 AAR/APK 同时检查 16KB ELF/zipalign 和 APK 内最终 manifest：SDK 版本、Android 13 通知权限、Android 14 dataSync / specialUse 前台服务（含 `PROPERTY_SPECIAL_USE_FGS_SUBTYPE`）、FileProvider authority、更新清理 receiver、私有 `files/update_downloads/` 更新包路径、APK 安装权限、WorkManager 合并组件和敏感组件导出状态。

`scripts/build/build-android-mobile.sh` 和 `scripts/build/build-release.sh android` 会重新构建前端并执行 `pnpm exec cap sync android`；当工作树存在无关前端改动时，优先使用上面的 Gradle 与显式 AAR/APK 检查，避免把前端状态同步进 Android 产物。

`scripts/checks/android-doctor.sh` 还会检查 AGP 内置 Kotlin 使用的 KGP buildscript classpath、Android 13 通知权限、Android 14 dataSync / specialUse 前台服务声明、WorkManager/安装权限、FileProvider authority、应用内更新下载目录、镜像竞速下载实现和更新清理 receiver。

连接真机或可用 AVD 后，先运行设备 smoke：

```bash
bash scripts/checks/android-doctor.sh --device-smoke \
  --device-smoke-apk apps/android/app/build/outputs/apk/debug/app-arm64-v8a-debug.apk
```

设备 smoke 会安装 APK、读取设备侧 `dumpsys package`、验证通知/前台服务/WorkManager/FileProvider/receiver 信号，并启动 launcher Activity。随后仍需手测 SAF 目录授权、输入源/配置导入复制、CSV/日志/配置导出、Android 13+ 通知权限弹窗和拒绝后的系统通知设置跳转、前台服务任务、WorkManager 定时任务、GitHub 更新通过软件内镜像竞速下载到应用私有更新目录、SHA256 校验、系统 APK 安装确认，以及安装确认页返回后输入框聚焦不闪烁、状态栏仍可见。

## Bridge

前端统一调用 `packages/frontend/src/lib/bridge.ts`：

- Wails bridge 存在时优先走桌面端 `window.go.desktop.App` / `window.go.app.App`，并兼容旧生成物的 `window.go.main.App`。
- Android native 环境且无 Wails bridge 时走 Capacitor `Cfst` plugin。

Android plugin 位于 `apps/android/app/src/main/java/io/github/axuitomo/cfstgui/CfstPlugin.kt`。gomobile 生成的 `mobileapi.Service` 只公开 `Initialize`、`SetEventSink` 和 `Invoke`；Kotlin 对共享业务统一转发 `Invoke(command, payloadJSON)`，只分流前台服务、WorkManager、SAF、权限、电池设置和更新安装等 Android 系统能力。probe 事件通过 `probe:event` 回传给前端。

当前 Android 长任务执行链路已经调整为：

1. 前端提交 `probe.start` 后，Capacitor plugin 启动前台服务并先返回 accepted 响应。
2. `ProbeForegroundService` 同步调用 `probe.run`；它与桌面/WebUI 的异步 `probe.start` 共用 `appcore.Service.RunProbe` 执行路径，并通过 `probe:event` 细粒度更新系统通知。阶段结束后的 `probe.stage_summary` 会先显示成「漏斗 + 淘汰原因 + 耗时」的标题行，随后作为「上一阶段：…」第二行挂在进度与测速通知上（BigTextStyle 展开可见），直到下一段汇总替换它，毫秒级的阶段切换因此不会让汇总一闪而过。
3. 共享 `appcore.Service` 在任务运行过程中持续写入任务快照，任务完成后额外持久化结果行；快照会区分 `active_runtime`、`paused_runtime` 和 `persisted_only`，避免把失联旧会话误判成仍在运行。
4. 前端启动后会先查询 Android 原生运行时状态：若探测任务仍附着在前台服务/Go runtime 上，则自动重新接入当前任务；若只剩快照与已落盘结果，则读取结果行并在看板上提示“当前不可无缝重连”。冷启动一律落在任务看板，不再自动切到结果页。
5. 结果页在移动端优先使用窗口化列表渲染，并结合分页读取结果，而不是一次性把全量结果灌进 WebView。
6. 设置页的“异常保护”区块会展示 Android 电池优化状态，并提供“申请豁免 / 系统电池设置 / 应用详情”入口；“系统电池设置”会先尝试打开常见厂商自启动/后台白名单页面，失败后回退到 Android 标准电池优化设置。
7. Android 默认保存“通知栏保活”偏好：通知权限允许时启动独立的 `AndroidKeepAliveForegroundService`（Android 14 及以上使用 `specialUse` 类型并声明 `PROPERTY_SPECIAL_USE_FGS_SUBTYPE`，Android 13 及以下无类型启动），因此 Android 15 及以上也可常驻通知栏且不占用与真实测速任务（`ProbeForegroundService`）共享的 `dataSync` 6 小时配额。开启自动运维时，常驻通知标题与正文会同步显示下次调度级别/时间及最近上传结论（展开可见两行）；开关只保存在 Android 原生 `SharedPreferences`，不会进入配置、WebDAV 或导入导出链路。
8. Android 自动调度由 `SchedulerWorker` 基于 WorkManager 触发；共享核心负责按正式配置 `saved` 计算计划、运行状态持久化、测速后 DNS/GitHub 动作及 `post_run_source_profile_action`，Kotlin 只负责系统触发和前台服务生命周期。`config.save`、`archive.import`、`webdav.backup`、`webdav.restore`、`source_profiles.update_current`、`source_profiles.switch` 与 `scheduler.run` 直接按返回状态重排 WorkManager（避免重复初始化，缺失 `scheduler_status`、空响应或异常响应时保持现有任务），`source_profiles.save` 与 `source_profiles.delete` 在返回成功时调用 `SchedulerWorker.refresh` 同步调度；时间解析使用 `OffsetDateTime.parse` 兼容 API 26–33 的偏移量格式。后台拉起前台服务被拦截时写入 `start_failed` 状态，且既有运行/失败状态消息会保留到下次运行或关闭运维。Manifest 声明 `REQUEST_IGNORE_BATTERY_OPTIMIZATIONS` 以支持设置页“申请豁免”直达弹窗；受系统省电、厂商后台策略和 Doze 影响，实际触发时间仍可能晚于配置时间。

## Mobile WebView UX

Android 端采用「Native 容器单一事实源」方案适配状态栏、刘海屏/打孔屏、导航栏与软键盘：Activity 启用 edge-to-edge 布局（`LAYOUT_IN_DISPLAY_CUTOUT_MODE_SHORT_EDGES`）并保持状态栏与导航栏可见，由 `MainActivity` 结合 `AndroidWindowInsetsState` 在 `WebView` 的父容器（`insetHost`）上通过 `getInsetsIgnoringVisibility(Type.systemBars() or Type.displayCutout())` 与 `max(navBottom, imeBottom)` 施加离散终态 `padding`（含非多窗口失焦冻结保护、像素级 Diff 去重、API < 30 IME 兜底，以及 `onResume`/`onWindowFocusChanged(true)` 的 `requestApplyInsets` 终态校准），并向 WebView 下发归零后的 `WindowInsetsCompat`；前端只负责在 Android 作用域清零 `--cfst-safe-*`、使用 Flex `height: 100%` 布局与视口稳定后的按需无动画聚焦补偿。

`MainActivity.refreshSurfaceColors()` 会在冷启动、恢复、配置变化与前端主题切换时同步刷新 `window`、`window.decorView`、`insetHost` 与 `WebView` 的背景色及状态栏/导航栏图标明暗（`isAppearanceLightStatusBars` / `isAppearanceLightNavigationBars`），避免键盘收起或下拉通知栏露出白/黑闪条。Android viewport 状态不直接写入像素高度到 `body`/`#app`，也不使用 `WindowInsetsAnimationCompat` 逐帧驱动布局。

Android 原生层会关闭 theme force dark、WebView `FORCE_DARK_OFF` 和 Android 13+ algorithmic darkening，避免 WebView 或系统深色策略把按钮背景自动变淡、把按钮文字改成低对比颜色。

App 长时间留在后台后，系统在内存压力下可能只回收 WebView 渲染进程而保留 app 进程（常驻前台服务会先保住 app 进程）。`MainActivity` 处理 `WebViewClient.onRenderProcessGone` 并返回 true，因为默认行为会在渲染进程被系统杀掉时终止整个 app 进程，正在运行的探测任务会被任务快照标记成 `recovery_required`。原生侧只记录状态，等 app 回到前台时再 `recreate()` Activity，由新的 Capacitor bridge 和 WebView 重新加载前端；Go runtime、运行中的任务和事件序号保持不中断。

重建与冷启动期间的白色由同一底色的三层覆盖，并跟随前端主题。启动窗口底色来自启动主题的 `windowSplashScreenBackground`，它同时是 `Theme.SplashScreen` 里 `android:windowBackground` 的取值来源（`@drawable/compat_splash_screen_no_icon_background`），因此 Activity 窗口自建立起就没有白底；`recreate()` 在 resumed 状态触发，系统按 `preserveWindow` 保留窗口，间隙显示的是被保留窗口的背景而不是新启动窗口；`MainActivity.refreshSurfaceColors()` 在 `onCreate` 和主题切换时把窗口背景与 WebView 底色设为同一颜色，覆盖 index.html 首帧之前的空白。颜色取 `res/values/colors.xml` 的 `app_background`（`#F5F7FC`）与 `app_background_dark`（`#09090B`），与前端 `styles.css` 的 `--app-bg` 同步。主题的真实来源是前端配置：`packages/frontend/src/App.vue` 每次解析出主题后调用 `packages/frontend/src/lib/app/surfaceTheme.ts`，后者把模式写入 `localStorage` 供启动画面读取，并调用原生方法 `SetSurfaceTheme`；原生侧 `AndroidSurfaceTheme` 把模式缓存到 `SharedPreferences`，`MainActivity` 在 `super.onCreate` 之前用缓存值 `setTheme` 选出 `AppTheme.NoActionBarLaunch.Dark`，并在切换时立即刷新窗口与 WebView 底色，不需要重建 Activity。冷启动第一帧的系统启动窗口早于 app 代码运行、读不到前端缓存，只能跟随系统深色模式（`res/values-night/styles.xml` 提供深色版本）：`auto_system_time` 档位下与运行期一致，前端强制浅色而系统为深色时首帧仍可能偏深。Vue 包加载与启动步骤这段时间由 `packages/frontend/index.html` 内联的首帧启动画面覆盖：它不再是一块纯色底加图标，而是按任务看板的形状画骨架（`#cfst-boot` 下的 `.boot-rail` / `.boot-header` / `.boot-card` / `.boot-tabs`，桌面显示侧栏、移动端显示底部导航），跟随 `localStorage` 里记录的主题，挂载后由 `packages/frontend/src/main.ts` 淡出移除，index.html 自带 10s 兜底；桌面端 / WebUI / Android 共用。启动主题同时把 `windowSplashScreenAnimatedIcon` 设为 `@mipmap/ic_launcher`，Android 12 及以上不再显示系统通用图标；未接入 `installSplashScreen()`，Android 11 及以下启动窗口仍只显示背景色。

看板本身在冷启动时走乐观 UI 加渐进加载。`packages/frontend/src/lib/results/dashboardCache.ts` 把上一次已知的看板展示状态（`cfst.dashboard.state.v1`：状态、统计、最近动态、任务快照）写进 `localStorage`，`App.vue` 在挂载前同步回填，所以首帧就是有内容的看板而不是初始值；`useProbeTask` 的 `startupSyncing` 在乐观期内把启动 / 暂停 / 终止 / 继续四个动作全部禁用，看板显示「同步中…」标记，缓存里不存运行态，任务号也只从缓存的快照里取，避免用户对着过期状态操作。启动步骤按依赖分批：先串行完成决定桥通道与配置的几步（viewport、`probe.listen`、`app_info`、`config`），其余互不依赖的步骤（Android 电池 / 通知 / 保活、任务状态恢复、colo 字典、调度、结果历史迁移）并行推进，任务状态两步保持原有先后顺序；每个结果一到就更新看板，冷启动等待时间从各步之和变成最慢的一步。`finishStartupSync()` 收尾后任务动作按真实状态重新计算，桥调用永久挂起时由 8 秒兜底结束乐观期。缓存在同步结束后由节流的 watcher 写回。

Android 原生 select 在部分 WebView 中会显示为系统白色大面板；前端会在 Android app 环境拦截 `select` 的 pointer/touch/click 事件，改用应用内底部 picker。该 picker 支持点外关闭、滚动区域选择、Esc 关闭、禁用项和基础 `role=listbox/option` ARIA 状态。

## Notes

- Android 配置文件实际由 app 私有运行时目录中的 `mobile-config.json` 读取；应用存储不再使用 SAF 存储镜像。
- `storage-bootstrap.json` 保留在内部 `filesDir` 并通过临时文件原子替换；运行时数据默认位于 `getExternalFilesDir(null)`。首次迁移会覆盖目标中的旧副本，完成后不再重放；失败重试只补齐缺失文件，不覆盖外部目录中的当前数据。
- CSV、测速文件和调试日志通过已持久授权的 SAF 导出目录写入；未选择导出目录或权限失效时会明确失败并要求重新选择。
- Android 任务快照和分页结果缓存默认保存在 app 私有运行时目录下的 `tasks/`，用于进程重建后的恢复读取；`task.results` 对流式 JSON/CSV 做筛选分页，结果 JSON 超过 16MiB 会失败。
- 输入源文件和配置导入通过 SAF 文件选择器完成，输入源文件会复制到 app 私有 `imports/` 目录供 Go 侧读取；本地文件和远程 HTTP 输入源都按 32MiB 上限读取。
- Android SAF 持久化权限只用于导出目录，不参与配置读取或应用数据持久化。
- `scripts/checks/android-doctor.sh` 和 `scripts/checks/release-preflight.sh` 会阻塞隐藏 Android 状态栏/系统栏、启用 WebView 自动暗化、`App.vue` 在输入框聚焦时强制居中滚动（`scrollIntoView({ block: "center"`），以及用 `visualViewport` 驱动 app 根高度的改动。
- `probe.failed` / `probe.completed` 事件会携带 `failure_stage` 与 `trace_diagnostics`，便于前端展示更接近真实原因的错误摘要；Android 原生 bridge / storage fallback 会额外写入 `Logcat`，默认 tag 为 `CfstPlugin`。
- Android 调度执行单任务测速；DNS 推送和 GitHub 导出仍可作为测速后的后续动作配置。
- 通知栏保活（`specialUse`）是 best-effort 机制：它不执行网络轮询、不持有 wake lock，不占用 `dataSync` 配额，但也不会绕过用户强停、系统省电或厂商后台限制；Android 13+ 需要通知权限才能显示常驻通知并启动保活服务。服务保留 `onTimeout` 清理逻辑作为防御兜底。
- 暂停与终止分别使用 `probe.pause` 和 `probe.cancel`；TCP、trace、下载、重试与冷却路径均接入共享运行时中断/等待机制，最终状态只提交一次。
- 文件测速协议 `auto` 在 Android 上会回退到 TCP，避免蜂窝网或禁 UDP 网络上的 H3 握手超时；通知栏速度文案会尊重 `current_ready` / `average_ready`，预热期显示“正在测速中”而不是 `0.00 MB/s`。
- Android 新配置的 TCP 探测并发默认值为 `64`（桌面端仍为 `200`），推荐区间 `32-128`；蜂窝网络或省电模式建议 `16-64`，设置页会按平台显示对应区间提示。
- Android 的明文策略（`targetSdk 28+` 默认禁 `http://`）只作用于 Java/WebView 网络栈；测速引擎走原生 socket，`http://` 仍可用，但明文易被劫持，所以配置归一化只给建议 warning，不改写 URL、不报错。
- 结果页不再假定一次性加载全部结果；共享核心对流式 JSON/CSV 做筛选分页，移动端再叠加窗口化列表渲染，以降低大结果集导致的 WebView / JS 内存压力。
- 当前恢复能力仍以“恢复快照、结果、进度语义和暂停/运行状态”为主，还没有做到跨进程无缝重连到底层完整运行时对象；若原生 runtime 已丢失，前端会把该任务标记为 `persisted_only` 并提示重新启动。
- Android 构建要求 JDK 25（当前验证环境为 `25.0.4.1`）；`apps/android/build.gradle` 会强制校验当前 Gradle JVM，并将 Android 子项目 compile options 统一覆盖为 Java 25 bytecode。
- Android 发布基线为 Capacitor `9.2.1`、Cordova Android `15.1.0`、AGP `9.5.3`、Gradle `9.9.4`、AGP 9 内置 Kotlin（顶层 KGP classpath 固定 `2.5.0`）、SDK platform `android-37.0`、Build Tools `37.0.0`、cmdline-tools `20.0` 和 NDK `30.0.16248370`。AGP `9.5.3` 的最低 Gradle 版本为 9.6.0，因此 wrapper 跟着升到当前最新稳定的 `9.9.4`；再升 Gradle 主版本或降回 9.6.0 以下都需要重新验证 AGP 兼容性。
- AndroidX 依赖按最新稳定更新；`androidx.core` 升到 `1.20.0`，因此 compile SDK 同步升到 `android-37.0`。
- `app/capacitor.build.gradle` 等带有 “DO NOT EDIT” 注释的文件由 `pnpm exec cap sync android` 生成；如果模板默认值写 Java 21，不手工编辑生成文件，以顶层 Gradle 的 Java 25 bytecode 覆盖保持一致。AGP 9 已内置 Kotlin 支持，`app/build.gradle` 不再显式应用 `org.jetbrains.kotlin.android`。
