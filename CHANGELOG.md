# 更新日志

本文件记录 CFST-GUI 的用户可见变更，格式参考 [Keep a Changelog](https://keepachangelog.com/zh-CN/1.1.0/)，版本号遵循语义化版本。每个版本更完整的验证命令和发行资产见 [`docs/release-notes/`](docs/release-notes/README.md)。

## [Unreleased]

## [2.4.0] - 2026-12-31

本版汇总 `v2.3.6-preview.1` 至 `v2.3.6-preview.5` 及后续修复，主要包含测速控制台与语义设计系统重构、纯 Vapor 模式与 TypeScript 7.1 工具链迁移、第二速度阈值与待自动补货调度、全端冷启动首帧优化、安全边界全面加固及 CI 门禁稳定性改进。

### 新增

- **按宿主动态加载平台适配器并抽取纯 IP 校验工具**：新增 `packages/frontend/src/lib/adapters/desktop/detect.ts`（零 `@wailsio/runtime` 依赖的宿主检测），重构 `packages/frontend/src/lib/adapters/registry.ts`（附 `registry.test.ts`）改为按宿主动态加载平台适配器以减少跨端首屏副作用；新增 `packages/frontend/src/lib/app/ip.ts` 统一 IPv4/IPv6 字面量纯校验供 `packages/frontend/src/lib/sources/inlineInspect.ts` 与 `packages/frontend/src/lib/dns/pushPreview.ts` 复用；新增 `packages/frontend/src/lib/app/time.test.ts`、`internal/kernel/appcore/notify/notification_webhook_test.go` 与 `internal/kernel/appcore/scheduler/scheduler_test.go` 补充回归测试。
- **新增桌面端冷启动窗口底色主题判定**：新增 `internal/adapters/desktop/{startup_theme,startup_theme_windows,startup_theme_other,startup_theme_test}.go` 并在 `internal/adapters/desktop/gui.go` 接入 `resolveStartupBackgroundColour`，按配置与 Windows 注册表 `AppsUseLightTheme` 在首帧前对齐 `--app-bg`（`#F5F7FC` / `#09090B`），补充 `TestResolveStartupBackgroundColour`。
- **新增弱网异步视图加载骨架与看板输入源组摘要缓存**：新增 `packages/frontend/src/components/ui/ViewLoadingPlaceholder.vue` 供 `packages/frontend/src/App.vue` 异步视图兜底并通过 `__asyncLoader` 在首帧后并行预解析；`packages/frontend/src/lib/results/dashboardCache.ts`（附 `dashboardCache.test.ts`）新增 `sourceProfileChips` 摘要缓存读写，`packages/frontend/src/lib/startup/dashboardCacheSync.ts` 按摘要签名监听 `sourceProfiles` 避免 deep watch 遍历大列表；`packages/frontend/src/composables/startupSyncDeps.ts` 新增可选 `sourceProfiles`；`packages/frontend/src/composables/useConfigPersistence.ts` 将 `configHydrated` 改为响应式 `ref` 并导出 `configHydratedRef` 防止冷启动误闪“无输入源”。

- **新增文件测速第二速度阈值（补足下限 `fallback_min_download_mb_s`）**：`internal/kernel/domain/probe/task/engine.go` 新增 `Config.FallbackMinSpeed`，`download.go` 新增 `downloadFallbackActive`、`effectiveDownloadGiveUpMinSpeed`、`SelectDownloadSpeedResults`、`downloadResultReasonWithFallback`（原因 `download_fallback_candidate` 及诊断字段 `fallback_min_speed_mb_s`/`fallback_eligible`），仅在 `download_success_limit > 0` 且 `0 < fallback_min_download_mb_s < 主门槛` 时不提前淘汰 `[第二阈值, 主门槛)` 候补并在主门槛不足时按速率、延迟、IP 稳定补足（`download_measurement.go` 同步改用 `effectiveDownloadGiveUpMinSpeed`）；`internal/kernel/domain/probe/probecore/{probe_config,config_snapshot,config_snapshot_compat,config_snapshot_mapping}.go` 新增字段、负值归零、默认 `0`、兼容别名 `fallbackMinDownloadMBs`/`fallbackMinDownloadMbs` 与 `fast` 策略清零；`internal/kernel/appcore/probe/probe_engine.go` 与 `probe_events.go` 透传并记录诊断摘要；`internal/kernel/appcore/canary_ops_service.go` 的 `executeCanaryLevel2Probe` 在 2 级巡检禁用提前停止并复用 `SelectDownloadSpeedResults` 保留全部达主门槛的线上 IP；前端 `packages/frontend/src/lib/bridge/types/probe.ts`、`lib/bridge/config/snapshot.ts`、`lib/config/{settingsForm,snapshotApply,snapshotBuild}.ts`、`components/settings/{SettingsProbeStage3,SettingsCanaryOpsSection}.vue` 接入配置项与提示（2 级门槛说明仅在 `probeStrategy === "full"` 时纳入全局门槛与补足提示）；补充 `download_giveup_test.go`（`TestDownloadLowSpeedGiveUpUsesFallbackOnlyWhenTargetPositive`）、`engine_test.go`（`TestDownloadFallbackBackfillAndUnlimitedDisable`）、`config_snapshot_test.go`、`canary_ops_service_test.go`（`TestCanaryLevel2AppliesFallbackWithoutEarlyStopAndKeepsAllPrimary`）、`lib/bridge/config.test.ts` 与 `lib/config/settingsForm.test.ts` 用例。
- **新增金丝雀待自动补货状态 `level3_wakeup_pending` 与冷却/高峰顺延调度**：`internal/kernel/appcore/scheduler/scheduler.go` 新增 `SchedulerStatus.Level3WakeupPending`，`ComputeCanarySchedule` 在 `!cfg.HasAnySchedule()` 时提前返回、将已计划 3 级时间钳制到 `cooldownUntil` 之后，并在 `Level3WakeupPending` 为真时按 `max(now, cooldownUntil, skippedAt+1m)` 取更早时间且命中晚高峰时顺延至 `01:00`；`internal/kernel/appcore/canary_ops_service.go` 在低于 `min_keep_ips` 遇冷却期或完成时刻 `finishNow` 落入晚高峰时置 `Level3WakeupPending = true`，自动唤醒或无读写失败完成时清除并持久化（禁用或无下次运行时间时清零）；`internal/kernel/appcore/scheduler_service.go` 在禁用或无规则时清零，将到期且非手动的 `prevPending` 视为 `deferredWakeup` 强制写 DNS，遇到 `PROBE_ALREADY_RUNNING` 撞车时恢复 `prevPending` 并避免误发通知；`internal/adapters/host/scheduler.go` 在 `UpdateSchedulerStatus` 内按最新状态重算 `NextCanaryRunFromStatus` 并更新 `next`（新增 `formatHostOptionalRFC3339`）；前端 `packages/frontend/src/lib/bridge/types/config.ts` 与 `components/settings/SettingsCanaryOpsSection.vue` 展示“冷却后自动补货”/“高峰后自动补货”/“待自动补货”；补充 `scheduler_test.go`、`scheduler_service_test.go` 与 `canary_ops_service_test.go` 对应回归测试。
- **新增看板测速控制台、四阶段漏斗与诊断/参数抽屉**：`packages/frontend/src/views/DashboardView.vue` 重构为测速控制台并新增 `components/dashboard/{PipelineFunnel.vue,PipelineStageDrawer.vue,console-theme.css}` 与 `lib/probe/stageFunnel.ts`（附 `stageFunnel.test.ts`），支持实时查看 `stage0_pool`/`stage1_tcp`/`stage2_trace`/`stage3_get` 转化率、淘汰明细并就地切换输入源组与调整核心参数；`lib/probe/eventApply/{stage0,summary,terminal,types}.ts`、`composables/{startupSyncDeps,useProbeTask,useStartupSync}.ts`、`lib/results/dashboardCache.ts`（附 `dashboardCache.test.ts`，读取缓存时将遗留 `running` 降级为 `stopped`）、`lib/startup/dashboardCacheSync.ts` 与 `App.vue` 接入 `stageFunnel` 实时更新及持久化（移除 `DashboardView` 冗余 `activityFeed`/`exportHistory`/`openHistoryTarget` 传入）。
- **新增 DNS 只读推送 Diff 演练、输入源内联估算与结果页地区码标签化**：新增 `packages/frontend/src/components/dns/DnsPushDiffPanel.vue`、`lib/dns/pushPreview.ts`（附 `pushPreview.test.ts`）与 `lib/results/regionTokens.ts`（附 `regionTokens.test.ts`），`DnsView.vue` 与 `App.vue` 接入基于线上快照与当前结果的本地只读推送差异预览（覆盖新增/替换/删除/不变/CNAME 拦截）；新增 `lib/sources/inlineInspect.ts`（附 `inlineInspect.test.ts`）并接入 `SourcesView.vue` 与 `App.vue`（传入 `poolLimit`），边输入边估算 IP/CIDR/域名/非法行与候选池上限占比；新增 `components/ui/RegionTokenInput.vue`（联动 `RegionPresetChips.vue`）并接入 `ResultsView.vue` 与 `SettingsProbeStage2.vue`。
- **新增设置页可视图样参考轴与一次性引导开关**：新增 `packages/frontend/src/composables/useVisualGuides.ts`（附 `useVisualGuides.test.ts`，持久化于 `cfst.ui.visualGuides.v1`）、`components/settings/{Stage1LatencyAxis,Stage3SpeedAxis,Stage3WindowAxis,VisualGuidesPrompt,VisualGuidesSample}.vue`（附 `VisualGuides.browser.test.ts`），`SettingsGeneralDomain.vue` 新增“可视图样”折叠项（`useSettingsSections.ts` 与 `components/settings/types.ts` 新增 `visualGuides` 分区）；抽取共享边界/解析工具 `lib/config/probeFieldLimits.ts`（附 `probeFieldLimits.test.ts`）供测速控制台抽屉与探测设置共用。
- **新增共享 Vapor UI 基础原语与 UI 一致性棘轮守卫**：新增 `packages/frontend/src/components/ui/Ui{Badge,Button,Card,Chip,EmptyState,Input,Segmented,Switch}.vue` 与 `scripts/checks/{ui-consistency.mjs,ui-consistency-baseline.json}`（`package.json` 新增 `check:ui` 并接入 `scripts/checks/{fast,gate}.{ps1,sh}`），禁止生产 Vue/CSS 新增 `!important`、硬编码十六进制色值、原始调色板类、旧版 console/probe 类、静态 inline color、非对齐圆角、`[var(--...)]` 与手写开关/分段按钮，基线清空为 0 违例。
- **新增工作区 `PreInvocation` 方法论守卫 Hook**：新增 `.agents/hooks.json` 与 `.agents/hooks/methodology-guard.mjs`，按触发条件在回合首步按需提醒 `AGENTS.MD` 核心原则 6–9 并按提示哈希与会话去重。

### 修复

- **为 Windows `Quality` 测试增加流式日志、超时与 `go test -timeout`**：`scripts/checks/windows-go-test.ps1` 将全量缓冲 `$output = & go test @GoArgs 2>&1` 改为逐行流式输出并缓存以便定位卡死包/用例；`.github/workflows/quality.yml` 为 `windows-compat` job 补充 `timeout-minutes: 25` 并为 `go test` / `-race` 显式传入 `-timeout 5m` / `-timeout 8m`，避免 `golang/go#81238` 或 runner 失联导致默认挂满 6 小时。
- **升级 `glob` 与 `ws` 安全覆盖并临时容忍 CodeQL 对 Kotlin 2.5.0 的未支持错误**：`pnpm-workspace.yaml` 与 `pnpm-lock.yaml` 将 `glob` 覆盖由 `>=9.0.0 <14.0.8: ^14.0.8` 升至 `>=9.0.0 <15.0.14: ^15.0.14`（解析为 `15.0.20`，修复 `GHSA-c2rc-mfgr-7g6v`/`GHSA-ph72-6qx5-m2gq`/`GHSA-w4g8-mp59-hhc3` 并移除冗余 `lru-cache`/`minipass`），新增 `ws@>=8.0.0 <8.23.4: ^8.23.4`（解析为 `8.23.4`，修复 `GHSA-rx28-c24h-x234`/`GHSA-w7p6-25gg-jppr`/`GHSA-8862-65x6-997w`/`GHSA-25qv-j4h4-x525`），同时推动 GitHub Dependency Graph 重新解析已升至 `minimatch@11.0.31` 的锁文件；`.github/workflows/codeql.yml` 在上游 `github/codeql#23167`/`#23511` 合并前，仅当 `Build Android project for CodeQL` 唯一失败任务为 `:app:compileDebugKotlin` 且报错精确匹配 `Kotlin version X.Y.Z is too recent` 时告警并跳过上传，避免掩盖其他失败且保持 Kotlin `2.5.0` 基线。
- **加固 WebUI 服务端边界防御与敏感文件下载拦截**：`internal/adapters/webui/server.go` 拒绝携带 `Forwarded`/`X-Forwarded-For`/`X-Real-IP` 的 loopback 判定、新增请求并发槽位控制（`acquireWebUIRequestSlot`）、为命令与平台请求体读取设置 `webUICommandReadTimeout`、并新增 `sensitiveWebUIConfigFiles`/`isSensitiveWebUIDownload` 禁止直接下载敏感配置与 `backups/` 文件；`internal/adapters/webui/event_hub.go` 新增 `trySubscribeAfter` 限制 SSE 并发订阅数；同步更新 `internal/adapters/webui/{app,file_upload,server_test}.go`。
- **加固更新下载重定向、压缩包符号链接越界校验与解压逻辑**：`internal/adapters/host/update.go` 限制更新包重定向仅允许 HTTPS、禁止 URL userinfo 且上限 10 次；`internal/adapters/host/update_archive.go` 校验解压符号链接目标不越界并改为延迟创建，Linux 包优先选取 `cfst-gui`；同步加固 `internal/adapters/host/{update_download,update_install}.go` 并补充 `internal/adapters/host/update_test.go`。
- **加固 HTTP 客户端 TLS/重定向、SMTP/Webhook/DNS 安全边界与分享口令解压上限**：`internal/kernel/infra/httpclient/{client,endpoint_guard,redirect}.go`（附测试）克隆 TLS 配置并补齐 `ServerName`、导出 `BlockDisallowedEndpointControl`、`SameHostRedirect` 拒绝 HTTPS 降级；`internal/kernel/appcore/notify/{email_notification,notification_webhook,upload_selection}.go` 为 SMTP 接入受限/链路本地地址拦截，企业微信 token/查询/发送补齐 HTTP 状态校验、错误收集与凭据脱敏；`internal/kernel/domain/dns/alidnscore/alidns.go` 改用加密随机 `SignatureNonce`、保留非默认线路并限制响应体 4 MiB；同步加固 `internal/kernel/domain/dns/{cloudflarecore,dnshecore,dnspodcore,dnspush}`、`internal/kernel/domain/github/githubcore` 并补充对应单测；`packages/frontend/src/lib/sources/shareToken.ts`（附 `shareToken.test.ts`）对解压流强制 4 MiB 安全上限。
- **修复宿主调度跳过热旋、存储维护并发覆盖与探测/桥接边界问题**：`internal/adapters/host/scheduler.go`（附 `scheduler_test.go`）在 `SCHEDULER_RUN_SKIPPED` 时增加 5s 退避等待；`internal/kernel/appcore/{storage_cleanup_plan,storage_maintenance}.go`（附 `storage_service_test.go`）写入/删除前复核文件大小、修改时间及草稿状态防止并发覆盖；`internal/kernel/appcore/taskstate/{hot_store,task_snapshot}.go`（附 `task_snapshot_test.go`）过滤 `*-results.json` 并修复纯文件名 `splitTaskExportPath`；`apps/android/bridge/mobileapi/trace.go` 将 gzip 压缩与归档清理移出 `bridgeTraceMu` 到独立 `bridgeTraceCompressMu`；`apps/installer/{folder_windows,shortcut_windows}.go` 改用 `browseInfo` 结构体与 `runtime.KeepAlive` 并完善 COM 错误处理；同步修复 `apps/probe-worker/worker.js`（附 `worker.test.mjs`）及 `internal/kernel/domain/probe/{probecore,task}` 多处边界与测试。
- **补齐前端弹窗焦点陷阱与受控弹窗能力**：`packages/frontend/src/components/ui/AppDialog.vue` 与 `packages/frontend/src/components/settings/AboutLegalDialog.vue` 新增 `Tab`/`Shift+Tab` 焦点陷阱（`trapTabKey`）并完善受控/非受控弹窗生命周期与无障碍属性。
- **修复全端冷启动首帧闪烁、主题色对齐与异步状态覆盖**：`apps/android/app/src/main/java/io/github/axuitomo/cfstgui/MainActivity.kt` 接入 `installSplashScreen()`（`SPLASH_MAX_HOLD_MS = 800L`）、在 `onPageLoaded`/`onPageCommitVisible` 刷新表面色、切换显式 `.Light`/`.Dark` 样式并改为 `onConfigurationChanged` 应用 `AppTheme.NoActionBar.{Light,Dark}` 及主线程直调 `refreshSurfaceColors`；更新 `apps/android/app/src/main/res/{values,values-night,values-v29,values-night-v29}/styles.xml` 并新增 `values-v27/styles.xml` 与 `values-night-v27/styles.xml` 拆分启动/运行期主题并补齐 API 27+ 系统栏图标明暗；`apps/ios/App/App/Assets.xcassets/LaunchBackground.colorset/Contents.json` 与 `CapacitorView.swift` 底色对齐 `#F5F7FC` / `#09090B`，`CfstPlugin.swift` 按 `traitCollection.userInterfaceStyle` 解析 `resolvedDark`；`packages/frontend/index.html` 内联首帧底色、`color-scheme` 与 `theme-color` meta 并重构 `#cfst-boot` 为控制台四阶段漏斗骨架；`packages/frontend/src/main.ts` 的 `dismissBootScreen` 等待双 `requestAnimationFrame` 首帧绘制后再淡出骨架；`packages/frontend/src/composables/useStartupSync.ts`（附 `useStartupSync.test.ts`）与 `lib/startup/{configRefresh,taskRestore}.ts` 让位首帧后并行预取视图、取消冷启动成功 toast（仅存储异常提示）并在无任务快照前保留缓存的非空闲状态（同步更新 `tests/sources-workflow.spec.ts` 改为等待 `config.load`）；`packages/frontend/src/components/ui/ToastStack.vue` 与 `packages/frontend/src/styles.css` 调整移动端顶距、点击关闭并改用实底叠加 `background-image`；`packages/frontend/src/components/layout/MobileShell.vue` 移除底部导航按钮冗余 `transition`。

- **统一全端自动调度配置来源为正式配置 `saved`**：`internal/kernel/domain/probe/probecore/config_snapshot.go`（`DefaultSchedulerConfigSource`）、`internal/adapters/host/host.go`（`defaultSchedulerConfigSource`）、`packages/frontend/src/lib/bridge/config/snapshot.ts`（`normalizeConfigSnapshot`）与 `packages/frontend/src/lib/config/snapshotBuild.ts`（`canary_ops.config_source`、`scheduler.config_source`）统一将默认值由 `draft_preferred` 改为 `saved`；`internal/kernel/appcore/scheduler_service.go` 的 `selectSchedulerRunConfig` 在未显式传入 `ConfigSource` 时固定读取 `saved`，`invokeSchedulerRefresh` 在未显式传入快照且 `status.ConfigSource != "saved"` 时规范化为 `saved`（外部命令显式传入时仍兼容 `draft`、`draft_preferred`、`payload`）；同步更新 `packages/frontend/src/lib/config/snapshotBuild.test.ts`。
- **修复共享核心调度失败状态保留、完成时间锚定与取消传播**：`internal/kernel/appcore/scheduler_service.go` 的 `invokeSchedulerRefresh` 支持解析 `failure_message`/`failureMessage` 与 `failure_stage`/`failureStage`（仅允许 `skipped`，其余收敛为 `start_failed`），在非活跃阶段写入 `LastProbeStatus`（`skipped`/`failed`）、`WorkflowStage` 与 `LastMessage`；`RefreshSchedulerStatus` 禁用运维时清空 `WorkflowStage`，启用运维时仅在 `WorkflowStage` 为空、为 `load_config_failed` 或 `LastMessage` 为空时重置提示，避免刷新覆盖既有运行/失败状态；`RunScheduledProbe` 读取配置失败（`load_config_failed`）时同步置 `Enabled = false` 并清空 `NextRunAt`/`Level1NextRunAt`/`Level2NextRunAt`/`Level3NextRunAt`；`runCanaryLevel3` 监听 `ctx.Done()` 自动调用 `CancelProbe` 传播取消，并将冷却截止、告警时间及各级别上次/下次运行时间锚定到任务结束时刻 `finishNow := s.now()`；`internal/kernel/appcore/canary_ops_service.go` 的 `runCanaryInspection` 各失败、跳过、冷却、高峰期跳过与完成分支同样改用 `finishNow := s.now()`；`internal/kernel/appcore/scheduler_service_test.go` 新增 `TestServiceSchedulerRefreshUsesSavedOnlyAndPreservesStatusMessages`、`TestServiceSchedulerRunLoadConfigFailedClearsEnabledAndNextRunTimes`、`TestServiceImportArchiveRefreshesSchedulerAndCallsSavedHook` 与 `TestServiceSchedulerLevel3UsesFinishTimeAndCancelsOnContextDone`。
- **统一配置保存、归档导入与 WebDAV 备份后的调度刷新与钩子回调**：`internal/kernel/appcore/config.go` 抽取 `finishConfigSaved` 统一执行 `RefreshSchedulerStatus`、回填 `data["scheduler_status"]` 并调用 `ConfigSavedHook`；`internal/kernel/appcore/archive_service.go` 的 `importConfigArchiveBytes` 与 `invokeWebDAVBackup` 接入 `finishConfigSaved`，其中 `invokeWebDAVBackup` 保存配置后丢弃旧草稿并返回 `config_snapshot` 与 `scheduler_status`（`archive_service_test.go` 补充对应断言）；前端 `packages/frontend/src/composables/useConfigPersistence.ts` 抽取并导出 `validateCanSave`，`useWebDAV.ts`（附 `useWebDAV.test.ts`）在 `backupToWebDAV` 确认后先执行 `validateCanSave` 与 `flushDraftSave` 并在备份成功后调用 `refreshSchedulerStatus`，`useFileExport.ts`（附 `useFileExport.test.ts`）的 `applyImportedConfigData` 新增可选 `refreshSchedulerStatus` 回调，`packages/frontend/src/App.vue` 接入上述依赖。
- **修复桌面/WebUI 宿主调度循环异常处理与迟到状态覆盖**：`internal/adapters/host/scheduler.go` 在 `ReloadSchedulerFromDisk` 失败、禁用收敛与无下一次运行时间时同步清空 `NextRunLevel`/`Level1NextRunAt`/`Level2NextRunAt`/`Level3NextRunAt`（无下一次运行时间时同步置 `Enabled = false`）；`schedulerLoop` 收到 `SCHEDULER_RUN_FAILED` 且 `WorkflowStage == "load_config_failed"` 时清除待执行状态并退出循环防止反复重试；迟到失败结果仅在 `schedulerGen == gen` 未变化时写入 `LastMessage`，防止覆盖重载后的新状态；移除未使用的 `parseSchedulerTimestamp`；`internal/adapters/host/scheduler_test.go` 新增 `TestSchedulerLoopStopsOnLoadConfigFailed` 与 `TestLateFailedScheduledRunDoesNotClobberReloadedStatus`。
- **新增 WebUI 信号优雅停机**：`internal/adapters/webui/server.go` 的 `runWebUI` 改用 `signal.NotifyContext` 监听 `os.Interrupt`/`syscall.SIGTERM` 并设置 `http.Server.BaseContext`，抽取 `serveHTTPWithContext` 在收到退出信号时以 10 秒超时执行 `server.Shutdown` 并取消长连接请求上下文；`internal/adapters/webui/server_test.go` 新增 `TestServeHTTPWithContextShutsDownGracefully`。
- **修复 Android 后台定时任务调度、重排保护、手动试跑与电池豁免权限**：`apps/android/app/src/main/AndroidManifest.xml` 声明 `android.permission.REQUEST_IGNORE_BATTERY_OPTIMIZATIONS` 以支持设置页“申请豁免”直达弹窗；`AndroidProbeStart.kt` 新增 `startScheduledProbe`，`CfstPlugin.kt` 将 `scheduler.run` 改走前台服务异步启动（复用排队防重与 `FOREGROUND_SERVICE_START_NOT_ALLOWED` 错误转换），并对 `config.save`/`archive.import`/`webdav.backup`/`webdav.restore` 直接调用 `SchedulerWorker.scheduleFromStatus(context, response, requireOk = true)` 重排 WorkManager（替代原 `config.save` 额外触发的 `SchedulerWorker.refresh`）；`CfstRuntime.kt` 新增 `initializedRuntimeDir` 守卫跳过同一运行时目录重复初始化；`ProbeForegroundService.kt` 扩展 `startScheduledIntent` 支持可选 `payload` 与 `manual`（手动触发可消费 `pendingStart` 并透传载荷），重叠跳过以 `skipped` 阶段上报，前台提升失败、空响应或异常以 `start_failed` 阶段上报并按至少 `60s`（`FAILURE_RETRY_MIN_DELAY_MS`）退避重排，运行完成或重排后发送合成事件 `scheduler.updated`，`ServiceRuntime.scheduleFromStatus` 增加 `minDelayMs` 默认参数；`SchedulerWorker.kt` 抽取 `SchedulePlan`（`Cancel`/`Keep`/`Delay`）、`resolveSchedulePlan` 与 `enqueue`，支持直接/嵌套 `scheduler_status`、`OffsetDateTime.parse`（兼容 API 26–33 偏移量格式）、`requireOk` 与 `minDelayMs`，空/失败响应、缺失 `scheduler_status`、`JSONException` 及未知异常均保持既有任务不误取消，`doWork` 初始化本地化并在 `runtimeInitialized` 后将后台启动拦截（含 Android 15+ 当日 `dataSync` 配额提示）、非法状态、权限拒绝与一般异常通过 `failureRefreshPayload` 写入 `start_failed` 并按至少 `60s` 退避重排；更新 `ProbeForegroundServiceTest.kt`（断言 `skipped` 上报，新增 `manualScheduledRunForwardsPayloadAndRearmsWithBackoffOnException`）并新增 `SchedulerWorkerTest.kt`。
- **补齐前端调度事件同步、前台恢复刷新与失败状态展示**：`packages/frontend/src/lib/probe/eventApply.ts` 与 `packages/frontend/src/lib/probe/eventApply/types.ts`（附 `eventApply.test.ts`）新增 `scheduler.updated` 事件分派与 `onSchedulerUpdated` 回调，仅通知刷新调度状态而不扰动 `task.lastSeq` 或当前任务态，`packages/frontend/src/App.vue` 接入 `refreshSchedulerStatus`；`packages/frontend/src/composables/useScheduler.ts`（附 `useScheduler.test.ts`）在 `runCanaryLevel` 返回 `PROBE_ACCEPTED` 时不提前刷新状态；`packages/frontend/src/composables/useStartupSync.ts` 新增 `refreshSchedulerOnForeground` 并在页面恢复可见或窗口聚焦时刷新调度状态（含启动期跳过与并发防重）；`packages/frontend/src/components/settings/SettingsCanaryOpsSection.vue` 新增按需启停的 30 秒 `nowTick` 定时器实时更新冷却倒计时与 24 小时告警态（卸载时清理），并新增 `FAILED_WORKFLOW_STAGES`（`start_failed`/`probe_failed`/`dns_read_failed`/`load_config_failed`/`upload_selection_failed`）优先以危险色展示失败阶段标签；`packages/frontend/src/components/settings/types.ts`（附 `types.test.ts`）的 `workflowLabel` 新增 `start_failed`（`后台启动被拦截` / `Background start blocked`）。
- **拦截保存/备份请求中的脱敏凭据占位符并保护运行态回写 `saved_at`**：`internal/kernel/appcore/config.go` 新增 `maskedConfigSecretField` 与 `maskedConfigSecretResult`（覆盖 `dns_providers`、`cloudflare.api_token`、`github.token`、`export.github.token`、`backup.webdav.password`、`notifications.telegram.bot_token`、`notifications.webhook.{dingtalk_secret,wecom_secret}`、`notifications.email.password`），在 `config.save` 与 `internal/kernel/appcore/archive_service.go` 的 `invokeWebDAVBackup` 中拒绝写入脱敏占位符；`config.go` 抽取 `saveConfigPreservingSavedAtLocked`；`internal/kernel/appcore/github_service.go` 新增 `persistGitHubLastExportAt` 仅在正式配置存在时持久化 `github.last_export_at` 与 `export.github.last_export_at` 并保留原 `saved_at`（手动导出写失败仅追加警告，定时导出不因本地回写失败中断）；`internal/kernel/appcore/probe_sources.go` 的 `PersistSourceStatuses` 改用 `saveConfigPreservingSavedAtLocked` 并新增 `syncActiveSourceProfileStatusesLocked` 将抓源状态同步到活动输入组；`internal/kernel/appcore/invoke_test.go` 补充脱敏占位符与 `TestPersistGitHubLastExportAtPreservesSavedAtAndSkipsMissingConfig`，`internal/kernel/appcore/probe_service_test.go` 补充草稿新旧判定保留与输入组状态同步断言。
- **统一活动输入组变更后的 `ColoFilter` 同步、草稿清理、钩子与 Android 调度重排**：`internal/kernel/appcore/sources/profiles.go` 的 `ActiveSourceProfileSources` 与 `internal/kernel/appcore/source_profiles_service.go` 的 `SwitchSourceProfile` 同步 `ColoFilter`/`ColoFilterMode`；`source_profiles_service.go` 的 `SaveSourceProfile`/`UpdateCurrentSourceProfile`/`SwitchSourceProfile`/`DeleteSourceProfile` 抽取 `saveActiveSourceProfileConfigLocked` 与 `finishActiveSourceProfileSave`，提前释放 `configMu` 并在涉及活动输入组时清理草稿、执行 `finishConfigSaved`（`source_profiles_service_test.go` 新增 `TestSwitchSourceProfileSyncsColoFilterDiscardsDraftAndRunsHook`）；`apps/android/app/src/main/java/io/github/axuitomo/cfstgui/CfstPlugin.kt` 在 `source_profiles.update_current`/`switch` 成功后调用 `SchedulerWorker.scheduleFromStatus(..., requireOk = true)` 重排 WorkManager，在 `source_profiles.save`/`delete` 成功后调用 `SchedulerWorker.refresh`。
- **新增 WebUI `config.updated` 实时同步 SSE 事件与安全回灌**：`internal/adapters/webui/app.go` 在 `OnConfigSaved` 发射 `config.updated` 事件，`internal/adapters/webui/event_hub.go` 的 `appendHistoryLocked` 跳过该事件避免写入重放历史（新增 `event_hub_test.go` 的 `TestWebUIEventHubSkipsConfigUpdatedHistory`），`internal/adapters/webui/server.go` 的 `handleWebUIProbeEvents` 在 `TaskID` 为空时省略 `id:` 行以免覆盖客户端 `EventSource.lastEventId`（新增 `server_test.go` 的 `TestWebUIProbeEventsOmitsIDForEmptyTaskID`）；前端 `packages/frontend/src/lib/probe/eventApply.ts` 与 `eventApply/types.ts` 新增 `config.updated` 分派与 `onConfigUpdated` 回调，`packages/frontend/src/App.vue` 接入 `reloadConfigFromBackendIfClean`（在未完成水合、草稿恢复中、保存中、存在活跃任务或本地存在未保存修改时跳过回灌）。
- **修复前端配置持久化基线、WebDAV/导入/导出同步与表单状态清理**：`packages/frontend/src/composables/useConfigPersistence.ts`（附 `useConfigPersistence.test.ts`）改为对比归一化后的请求与响应快照避免误触发回灌，并新增导出 `markPersistedFromBackend`、`syncSavedSourceSnapshotSignature`（仅更新 `sources`/`source_ip_mode` 并保留未保存非输入源设置脏基线及重新触发草稿保存）与 `flushBeforeUnload`（未保存且未通过校验或保存失败时兜底保存草稿）；`packages/frontend/src/composables/useFileExport.ts`（附 `useFileExport.test.ts`）新增 `onExportTargetSelected`（选中导出目录/SAF URI 后触发保存）与 `markPersistedFromBackend`；`packages/frontend/src/composables/useWebDAV.ts`（附 `useWebDAV.test.ts`）的 `backupToWebDAV` 仅在无并发本地编辑时应用服务端返回快照并调用 `markPersistedFromBackend`，缺少快照时保持时间戳回退而不误标脏改动为已持久化；`packages/frontend/src/composables/useSources.ts`（附 `useSources.test.ts`）新增 `stripSourceStatusFieldsFromSignature`，脏检测忽略 `last_fetched_at`/`last_fetched_count`/`status_text` 运行态字段；`packages/frontend/src/composables/useResultExport.ts`、`packages/frontend/src/lib/results/export/github.ts` 与 `types.ts` 接入 `isConfigClean`/`syncSavedSnapshotSignature`，手动导出 GitHub 成功后若配置干净则同步保存基线；`packages/frontend/src/components/settings/SettingsAutomationDomain.vue` 为“选择目录”按钮添加 `@click.stop` 防止事件冒泡；`packages/frontend/src/components/settings/SettingsCanaryOpsSection.vue`、`lib/config/{canaryOpsPresets,settingsForm,snapshotApply,snapshotBuild}.ts` 及对应测试移除 `SettingsForm` 冗余的 `canaryLevel{1,2}IntervalMinutesDraft`/`schedulerIntervalMinutesDraft` 并下沉为组件内 `intervalDrafts`（随 props `watch` 同步）；`packages/frontend/src/lib/bridge/config.ts` 与 `packages/frontend/src/lib/app/valueCoerce.ts`（附 `valueCoerce.test.ts`）复用 `normalizeSchedulerDailyTime`/`normalizeSchedulerDailyTimes` 并移除重复实现及未使用的 `schedulerTriggerModeFromSnapshot`；`packages/frontend/src/lib/bridge/config/snapshot.ts` 支持将 `wecom_urls`/`wecom_mobiles` 字符串按换行、逗号或分号拆分。
- **修复 `dns_providers` 归一化并保留 `routing_rules` 未知/嵌套字段**：`internal/kernel/domain/probe/probecore/config_snapshot_compat.go` 的 `sanitizeConfigSnapshotMap` 显式处理 `[]any` 分支以保留 `routing_rules` 等嵌套数组，新增 `sanitizeConfigSnapshotDNSProviders` 对平台别名（`alidns`/`ali`→`aliyun`、`dndps`/`tencent`/`tencentcloud`→`dnspod`、空值→`cloudflare`）、缺省 `id`、`record_type`、`top_n`、按平台默认 `ttl`、`allow_cname`、`enabled` 进行归一化并保留未知扩展字段；`config_snapshot_test.go` 新增 `TestSanitizeConfigSnapshotPreservesRoutingRulesAndFiltersInvalidDNSProviders`。
- **修复金丝雀 2 级临时 429 重试后残留 `traceIgnored`、手动试跑阻塞与冷却/高峰边界**：`internal/kernel/appcore/canary_ops_service.go` 的 `executeCanaryLevel2Probe` 返回 `traceIgnored` 并在 `traceData` 成功后移除对应 IP，`runCanaryInspection` 仅在 `passed`/`edgeRejected`/`traceIgnored` 均为空时判定 `skipped`、保护 `(passed || traceIgnored) && !edgeRejected` 的 IP，并以 `finishNow` 重新计算 `finishInPeakHours`；`internal/kernel/appcore/scheduler_service.go` 的 `invokeSchedulerRefresh` 在 `failureStage == "skipped"` 时写入 `st.LastRunAt`，`RunScheduledProbe` 手动指定 `Level` 时改用 `schedulerRunMu.TryLock()` 忙碌即返回 `SCHEDULER_RUN_SKIPPED`，`runCanaryLevel3` 手动触发跳过晚高峰限制、冷却跳过不再推进 `Level3LastRunAt`、仅在 `wokenUp || (manual && pushDNS)` 时清除 `Level3WakeupPending`；同步更新 `canary_ops_service_test.go` 与 `scheduler_service_test.go`。
- **修复金丝雀运维预设检测受每日时间顺序影响**：`packages/frontend/src/lib/config/canaryOpsPresets.ts` 在比较预设前先对 `level2DailyTimes`/`level3DailyTimes` 排序；`canaryOpsPresets.test.ts` 补充对应断言。
- **修复 Android 手动试跑重叠误触发 `skipped` 重排、`start_failed` 退避缺失与冗余 API 26 判断**：`apps/android/app/src/main/java/io/github/axuitomo/cfstgui/ProbeForegroundService.kt` 的 `handleRejectedStart` 接收 `manual`，手动重叠不再重排 `skipped`，自动重叠按 `FAILURE_RETRY_MIN_DELAY_MS` 退避；`SchedulerWorker.kt` 内联 `extractStatusObject`，在 `workflow_stage == START_FAILED_STAGE` 且 `minDelayMs == 0L` 时强制至少 `FAILURE_RETRY_MIN_DELAY_MS` 退避；`AndroidUpdateInstaller.kt` 与 `CfstPlugin.kt` 移除冗余 `SDK_INT < O`/`>= O` 判断；`AndroidUpdateIntegrity.kt` 的 `bytesToHex` 改用标准库 `ByteArray.toHexString()` 并移除 `apps/android/app/detekt-baseline-debug.xml` 中对应 `0xff` 豁免；更新 `ProbeForegroundServiceTest.kt` 与 `SchedulerWorkerTest.kt`。
- **修复第三方许可生成与校验脚本在 Windows 下硬依赖 `pwsh`**：`scripts/build/generate-third-party-notices.mjs` 与 `scripts/build/legal-assets.test.mjs` 优先通过 `process.env.npm_execpath` 直接调用当前 pnpm，缺失时在 Windows 回退 `shell: true`。
- **Android 通知栏保活迁移至 `specialUse` 前台服务并支持 Android 15+ 及状态摘要**：`apps/android/app/src/main/AndroidManifest.xml` 声明 `FOREGROUND_SERVICE_SPECIAL_USE`、将 `.AndroidKeepAliveForegroundService` 的 `foregroundServiceType` 由 `dataSync` 改为 `specialUse` 并添加非空 `android.app.PROPERTY_SPECIAL_USE_FGS_SUBTYPE`；`AndroidKeepAliveForegroundService.kt` 用 `notificationLock` 保护 `running`/通知更新、新增 `refreshIfRunning` 与 `BigTextStyle`、在 `onTimeout` 解绑上传通知监听器并处理 `intent == null` 系统粘性重启（校验开关与权限并捕获 `IllegalStateException`），API 34+ 使用 `FOREGROUND_SERVICE_TYPE_SPECIAL_USE`；`AndroidKeepAliveState.kt` 将 `supported()` 设为常真、持久化 `scheduler_enabled`/`next_run_at`/`next_run_level`（`recordSchedulerStatus` 在锁外调用 `refreshIfRunning`）并格式化下次运行与最近上传摘要；`AndroidUploadNotificationState.kt` 新增 `hasRecordedUpload`；`SchedulerWorker.kt` 同步记录调度状态并在 `requireOk && enabled` 时尝试拉起保活，`startFailureRetries` 改同步读写且清零使用 `commit()`，抽取 `extractSchedulerStatus` 与 `effectiveNextRunAtForStatus`；`CfstPlugin.kt` 改经 `CfstRuntime.hasService` 检查服务并新增 `updateExecutor` 将 `DownloadAndInstallUpdate` 与 `CheckForUpdates`（移至 `sourceExecutor`）与主执行器隔离、补齐通知管理器空值校验与 `RESULTS_CHANNEL_ID`、`SetLocale` 时刷新保活通知；`CfstRuntime.kt` 新增 `hasService`；`ProbeForegroundService.kt` 以 `taskStateLock`/`wakeLockLock` 保护任务态与唤醒锁、`onTimeout` 注销辅助监听器、`updateNotification` 检查 `foregroundRunning`；更新 `apps/android/app/detekt-baseline-debug.xml`、`AndroidKeepAliveStateTest.kt`、`ProbeForegroundServiceTest.kt`、`SchedulerWorkerTest.kt`；`scripts/checks/{android-doctor,check-android-apk-manifest,check-android-device-smoke}.sh` 同步改为按服务精确校验 `dataSync`/`specialUse` 及非空 `PROPERTY_SPECIAL_USE_FGS_SUBTYPE`。
- **修复 Android 更新下载取消阻塞与 iOS 并发/原子写入/超时缺陷**：`apps/android/app/src/main/java/io/github/axuitomo/cfstgui/AndroidUpdateDownloads.kt` 移除 `shutdownNow()` 后最多 5s 的 `awaitTermination` 阻塞并在打开输入流前检查中断；`apps/ios/App/App/CapacitorView.swift` 为安全区与键盘高度 JS 注入增加 `safeAreaEvalGeneration`/`keyboardEvalGeneration` 防过期回调覆盖；`apps/ios/App/App/CfstPlugin.swift` 将 `probe.pause`/`probe.cancel` 拆分至独立 `controlExecutor`、加 `initLock` 保护初始化、新增 `updateInFlight` 返回 `UPDATE_IN_PROGRESS`、临时与导入文件前缀改用 `UUID` 并以 `FileManager.replaceItemAt` 原子替换，为 `fetchLatestRelease`/`downloadUpdate` 配置 `ephemeral` 会话与显式超时。
- **修复桌面端启动失败退出码、宿主更新/调度健壮性与 WebUI 读写超时**：`internal/adapters/desktop/{gui,run}.go` 在 `host.VerifyEmbeddedFrontend` 失败时返回错误并写 `stderr`、调用 `stopProfile()` 后以退出码 `1` 退出；`internal/adapters/host/frontend_serve.go` 为无扩展名页面路径返回 `no-cache` 并为 `gzipResponseWriter` 实现 `Unwrap()`；`internal/adapters/host/host.go` 在 `!info.PlatformSupported` 时拒绝更新并返回 `UPDATE_PLATFORM_UNSUPPORTED`；`internal/adapters/host/scheduler.go` 为 `StopScheduler()` 增加 `schedulerStopTimeout = 15s` 上限并在重算后无下次时间时清理状态与停循环；`internal/adapters/host/storage.go` 的 `copyFile` 在写或关失败时清理目标文件；`internal/adapters/host/update.go` 限制元数据响应为 `4 MiB`（`maxUpdateMetadataBytes`）且不可更新或平台不支持时提前返回；`internal/adapters/host/update_download.go` 移除重复 SHA-256 校验、仅在非 `manual` 时删除失败产物、改用 `claimMu`+`won` 胜出立即返回并防进度晚发；`internal/adapters/host/update_install.go`（同步 `update_test.go`）为 Unix/macOS 替换脚本传入 `ownerPID` 等待旧进程退出（最多 15s）并为 Unix 增加备份与 `mv` 失败回滚；`internal/adapters/webui/server.go` 调整 `NewApp()` 与 `app.startup(ctx)` 时序、新增 `IdleTimeout: 60s`、`webUIStatusRecorder.Unwrap()`、SPA `Cache-Control: no-cache` 及命令/上传/SSE 读写超时辅助函数；`internal/adapters/webui/file_upload.go` 为上传体复制设置 120s 读超时并通过 `os.Root` 枚举去重；`internal/adapters/webui/healthcheck.go` 复用 `defaultWebUIAddr`。
- **统一脱敏凭据判定并加固归档、通知、导出、COLO、DNS 推送与调度核心**：新增共享函数 `internal/kernel/infra/utils/secret.go`（`IsMaskedSecret`），`internal/kernel/domain/dns/cloudflarecore/dns.go` 与 `internal/kernel/domain/github/githubcore/github.go` 改用共享实现；`internal/kernel/domain/archivecore/archive.go`（同步 `archive_test.go`）在 `WebDAVRequest` 拒绝脱敏密码并扩展 `SensitiveArchiveWarnings`；`internal/kernel/appcore/archive_service.go` 的导出改用 `fileio.WriteFileAtomic(..., 0o600)` 并在导入时拦截脱敏占位符；`internal/kernel/appcore/diagnostic_service.go` 诊断导出改用 `fileio.WriteFileAtomic(..., 0o600)`、检查序列化错误并抽取 `redactTelegramSection`/`redactNotificationSection` 覆盖单复数与顶层节；`internal/kernel/appcore/config.go` 在 `DiscardDraft()` 前收集警告并将丢弃草稿错误降级为警告；`internal/kernel/appcore/notify/email_notification.go` 与 `notification_webhook.go` 拦截脱敏密码/密钥并修复企业微信请求/解码错误检查；`internal/kernel/appcore/notification_service.go` 将上传通知与失败通知按波次并发发送并保持警告顺序；`internal/kernel/appcore/cloudflare_service.go` 修正错误载荷键 `records_before`→`records_after` 并把组合推送超时提至 2m；`internal/kernel/appcore/dns_provider_service.go`（同步 `dns_provider_service_test.go`）在显式指定已停用/缺失 `provider_id` 时严格过滤并返回 `DNS_INPUT_EMPTY` 而非回退推送全部启用平台；`internal/kernel/appcore/canary_ops_service.go`（同步 `canary_ops_service_test.go`）改用 `s.ColoPaths()` 并把 `hasActiveProbeRuntime()` 纳入 `l3Blocked`；`internal/kernel/appcore/colo_service.go`、`internal/kernel/domain/probe/colodict/{dictionary,fetch}.go` 校验 `sourceURL`、增加 `BlockLinkLocal` / `ResponseHeaderTimeout: 30s` / `maxUpdateBodyBytes = 64 MiB` 与子请求取消；`internal/kernel/domain/probe/probecore/config_snapshot_compat.go` 把空 `canary_ops` 对象视为缺省以便兼容迁移旧 `scheduler`；`internal/kernel/domain/probe/task/download.go` 对齐 `stage.detail` 字面量排版；`internal/kernel/appcore/probe_group.go` 改用 `s.ColoPaths()`、在导出失败时发出 `probe.export_failed` 并在部分导出取消时保留输出路径；`internal/kernel/appcore/probe_service.go` 为取消后通知加 20s 超时、记录 `probe.post_push_cancelled` 并透传 `persist_failed`；`internal/kernel/appcore/scheduler_service.go` 统一使用 `TryLock()` 跳过并发运行、跳过路径不推进 3 级上次运行时间、仅在 `pushDNS` 且非告警完成时清除 `Level3WakeupPending`、补充输入源配置更新失败警告并在 DNS/GitHub 失败时返回 `SCHEDULER_RUN_FAILED`；`internal/kernel/appcore/taskstate/{hot_store,task_store}.go` 引入代次守卫防止过期读回写覆盖缓存，`probe_runtime.go` 的 `WaitStopped` 改用 `done` 通道等待；`internal/kernel/infra/runtimecleanup/cleanup.go` 在 `TriggerDelayed` 与状态采样中解耦锁并校验 `runID` 防止 `Stop`/`Start` 跨周期误清状态或误触发轻清理；`internal/kernel/infra/utils/debug_logger.go` 将日志压缩与清理移出锁外并修复解锁期间 panic 导致 `defer Unlock` 二次解锁的风险。
- **修复前端状态竞态、重连对账、GitHub 配置判定与安全/设置文案**：`packages/frontend/src/lib/config/{settingsForm,snapshotApply,snapshotBuild}.ts`（同步 `settingsForm.test.ts`）移除冗余 `githubExportEnabled`、新增 `isGitHubConfigured`（`App.vue`、`SettingsCanaryOpsSection.vue`、`SettingsNetworkDomain.vue` 复用）、始终输出 `export.file_name`/`export.file_name_template` 并复用 `MAX_TELEGRAM_NOTIFICATION_TOP_N`（`lib/bridge/config.ts` re-export）；`packages/frontend/src/lib/bridge/config/scalars.ts` 的 `isMaskedTokenValue` 先 `trim()`，并由 `components/settings/types.ts` re-export 为 `isMaskedSecretValue`；`packages/frontend/src/lib/bridge/config/snapshot.ts` 空 `canary_ops` 不再视为有效对象、`provider_ids` 去重并限制邮件端口上限 `65535`；`packages/frontend/src/composables/useConfigPersistence.ts` 按 `dnsProviderSpec(entry.provider).tokenOnly` 判定脱敏拦截；`packages/frontend/src/composables/useFileExport.ts` 持久化 Android 日志导出目录 URI（`cfst-android-log-export-target-uri`）；`packages/frontend/src/composables/useResults.ts` 立即复位加载态并用 `epoch` 保护收尾；`packages/frontend/src/composables/useAndroidRuntime.ts` 与 `useScheduler.ts` 增加请求序号防乱序覆盖；`packages/frontend/src/composables/useStartupSync.ts` 补齐定时器/空闲回调卸载清理并订阅传输恢复对账；`packages/frontend/src/lib/adapters/types.ts`、`lib/adapters/webui/adapter.ts` 与 `lib/client/events.ts` 增加 `resetEventCursor`、按令牌重置 SSE 游标、指数退避重连（`2s`–`30s`，最多 `8` 次）与 `onTransportRecovery`；`packages/frontend/src/lib/probe/eventApply.ts` 处理 `upload.notification` 并推进 `task.lastSeq`；`packages/frontend/src/components/settings/{SettingsCanaryOpsSection,SettingsProbeStage3,SettingsSecurityDomain}.vue` 调整冷却失去焦点默认值 `0`→`30`、更新 Android 保活提示、2 级补足下限提示与安全卡片 Go 核心文案。
- **修复 `v2.3.6-preview.1` CI 质量门禁三处失败**：`scripts/build/generate-ios-source.test.mjs` 改为读取受版本控制的 `packages/frontend/capacitor.config.ts` 校验 `appId`（避免 CI 缺失被 gitignore 忽略的 `apps/ios/App/App/capacitor.config.json`）；`internal/adapters/host/update_download.go` 的 `downloadFileWithProgress` 在胜出替换或失败返回前恢复 `drainLosers()`（保留 `claimMu`/`won` 与 `tracker.complete()`），消除输家异步删除 `.part` 导致的 `TestDownloadFileSkipsChecksumMismatch` 临时文件残留竞态；按 `ktfmt` 规则格式化 `apps/android/app/src/main/java/io/github/axuitomo/cfstgui/AndroidKeepAliveState.kt` 与 `apps/android/app/src/test/java/io/github/axuitomo/cfstgui/{AndroidKeepAliveStateTest,ProbeForegroundServiceTest}.kt`。
- **修复第二速度阈值高于第一速度下限的越界问题**：`internal/kernel/domain/probe/probecore/probe_config.go` 的 `NormalizeProbeConfig` 在 `FallbackMinSpeedMB > MinSpeedMB` 时钳制为 `MinSpeedMB` 并记录告警（`probe_config_test.go` 补充断言）；前端 `packages/frontend/src/lib/config/snapshotBuild.ts` 与 `lib/config/probeFieldLimits.ts` 同步限制 `0 <= fallback <= primary`。

### 变更

- **切换纯 Vapor 模式、TypeScript 7.1 类型检查与 Iconify 编译期图标**：`packages/frontend/package.json`、`package.json`、`packages/frontend/src/main.ts`、`packages/frontend/vite.config.ts`、`packages/frontend/tsconfig.json`、`scripts/checks/{check,fast,gate}.{ps1,sh}`、`scripts/checks/vapor-mode.mjs`、`README.md`、`README.en.md` 与 `docs/` 移除 `vaporInteropPlugin`，从 `@phosphor-icons/vue` 迁移至 `unplugin-icons` + `@iconify-json/ph`（全站视图与组件改用编译期原生 Vapor 图标），从 `vue-tsc` 迁移至 `typescript ~7.1.2` + `@vue/content-mapper 4.0.0-alpha.20`（`tsc --runExternalCode --noEmit`）；`pnpm-workspace.yaml` 与 `pnpm-lock.yaml` 升级安全覆盖 `brace-expansion 5.1.6`、`minimatch ^11.0.25`、`tar ^8.2.1` 并更新 `picomatch` 豁免说明。
- **清理未使用的 Go/Android 依赖、死代码与旧样式**：`go.mod`/`go.sum` 移除 `github.com/cheggaaa/pb/v3`、`github.com/fatih/color` 及其传递依赖，删除 `internal/kernel/infra/utils/{color,progress}.go`；`apps/android/{build.gradle,app/build.gradle}` 移除未使用的 `google-services` 插件；重新生成 `THIRD-PARTY-NOTICES.md`；`packages/frontend/src/styles.css` 清理未使用的 `.ui-surface*`、`.cf-push-*`、`.ui-text-muted`、`.ui-divider`、`.ui-pill-subtle`、`.theme-subheader` 与 `.terminal-scroll` 样式；同步更新 `tests/__aria__/*.aria.yml`、`tests/dns-workflow.spec.ts`、`tests/i18n-locale.spec.ts` 与前端单测/浏览器测试。
- **统一看板诊断抽屉折叠动画与测速地址展示位置**：`packages/frontend/src/styles.css` 将 `.ui-collapse-panel` 与 `details.ui-collapse::details-content` 合并共用 `260ms cubic-bezier(0.2, 0.8, 0.2, 1)` 高度过渡及媒体查询禁用规则；`packages/frontend/src/components/dashboard/PipelineStageDrawer.vue` 改用 `.ui-collapse-panel` 复用与“测速端口与策略”相同的展开/收回动画（关闭期间通过 `displayedStageKey`/`displayedEntry` 保留上次阶段内容避免闪切并设置 `aria-hidden`/`inert`），支持展示 `cachedProfiles` 缓存输入源组摘要；`packages/frontend/src/views/DashboardView.vue` 将诊断抽屉改为默认收起且收起时清空 `selectedStage`，在桌面与移动端移除“测速端口与策略”卡片中的测速地址字段，并将“实时测速详情”卡片改为始终显示 `currentSpeedTestURL || "-"`（合并表格与单卡模式头部）；同步更新 `tests/__aria__/{desktop-dashboard,phone-dashboard}.aria.yml` 与 `tests/ui-regression.spec.ts`（补充抽屉默认收起、动画参数一致、测速地址展示位置断言）。

- **调整默认探测并发、设置模式与导出默认值**：`internal/kernel/domain/probe/task/head.go` 导出 `DefaultHeadRoutines = 6`；`internal/kernel/domain/probe/probecore/probe_config.go` 与 `config_snapshot.go` 将 `stage2` 并发默认值改为 `DefaultHeadRoutines`（`6`）、`stage_limits.stage3` 默认值由 `100` 改为 `10`、`ui.settings_mode` 默认值改为 `advanced`（`packages/frontend/src/lib/bridge/config/snapshot.ts` 同步将 `settings_mode` 统一归一化为 `advanced`）；`packages/frontend/src/lib/config/settingsForm.ts`（附 `settingsForm.test.ts`）清空默认 `githubOwner`/`githubRepo` 并将 `schedulerAutoGithubExport` 默认值改为 `true`；`packages/frontend/src/lib/config/snapshotBuild.ts` 补齐 `export.format: "csv"` 并移除顶层 `cloudflare.allow_cname`（已下沉到 `dns_providers`）。
- **升级 Wails、Node/pnpm、Capacitor、Gradle、AndroidX 与前端工具链并移除未使用的 `motion-v`**：`go.mod`/`go.sum` 将 `github.com/wailsapp/wails/v3` 升至稳定版 `v3.2.0`、`github.com/quic-go/quic-go` 升至 `v0.67.0`；`mise.toml` 更新 `node` `26.15.1`、`pnpm` `12.30.1`、`golangci-lint` `2.16.0`、`lefthook` `2.3.3`、`rumdl` `0.4.4`；`package.json`、`packages/frontend/package.json`、`pnpm-workspace.yaml`、`pnpm-lock.yaml` 将 `@wailsio/runtime` 升至 `3.2.0`、`@capacitor/{core,android,cli,ios}` 统一升至 `9.2.1`、`vite` `8.4.6`、`@vitejs/plugin-vue` `6.1.2`、`vue-tsc` `3.4.4`、`typescript` `~7.1.2`、`oxlint` `1.99.0`、`oxfmt` `0.84.0`、`@playwright/test`/`playwright` `1.66.1`、`@types/node` `26.6.12`、`lefthook` `2.3.3`、`rumdl` `0.4.4`，移除 `motion-v`（同步删除 `packages/frontend/src/components/settings/aboutMetadata.ts`、`src/vite-env.d.ts`、`vite.config.ts` 中 `motionV` 字段与关于页文案），适配 pnpm 12.30.1 将 `auditConfig.ignoreGhsas` 改为 `audit.ignore` 并清理冗余 `overrides`（`fast-uri`、`katex`、`re2js`、`smol-toml`、`uuid`）；`apps/android/{build.gradle,app/build.gradle,variables.gradle,capacitor.settings.gradle,gradle/wrapper/gradle-wrapper.properties}` 升级 Gradle Wrapper `9.9.4`、`ktlint` `15.0.1`、`ktfmt` `0.29.0`（同步格式化 `SchedulerWorker.kt`）、`detekt` `2.0.0-alpha.8`（移除不再需要的 `jvmTarget = "17"` 覆盖）、`androidx.activity` `1.13.1`、`androidx.coordinatorlayout` `1.4.0`、`androidx.core` `1.20.0`、`androidx.fragment` `1.9.2`、`jsonTestVersion` `20261213`；`.github/actions/quality-gate/action.yml`、`.github/workflows/{android-release-resubmit,codeql,container,quality,release,security-audit,upload-results-template}.yml`、`scripts/checks/{android-doctor,doctor,release-preflight}.sh`、`scripts/dev/bootstrap.sh` 同步更新版本校验基线；`scripts/build/generate-third-party-notices.mjs` 将 `@wailsio/runtime` 回退许可版本更新为 `3.2.0` 并重新生成 `THIRD-PARTY-NOTICES.md` 与 `scripts/build/licenses/android-release-runtime.json`（含新增 `androidx.window*` `1.5.1`）。
- **桌面端系统托盘迁移到 Wails v3 原生 `SystemTray` 并移除 `getlantern/systray` 依赖链**：`internal/adapters/desktop/{tray_systray,tray,tray_stub,app,gui}.go` 改为在 `wailsApp.Run()` 前调用 `app.initTray(wailsApp)` 注册原生托盘与菜单，移除 `trayStartOnce`/`trayStopOnce`/`trayIsAvailable` 与独立 `systray` goroutine，语言切换调用 `menus.menu.Update()`；`go.mod`/`go.sum` 移除 `github.com/getlantern/systray` 及其传递依赖（`getlantern/*`、`cespare/xxhash/v2`、`go-logr/*`、`go-stack/stack`、`oxtoacart/bpool`、`go.opentelemetry.io/*`、`go.uber.org/*`），并重新生成 `THIRD-PARTY-NOTICES.md`。
- **更新 Android Gradle、前端工具链、校验/审计脚本与 Playwright 配置**：`apps/android/app/build.gradle` 将 `aaptOptions` 迁至 `androidResources`；`package.json` 新增 `test:scripts`，`scripts/checks/{check.ps1,check.sh}` 在 `-TestsOnly`/`-SkipBuild` 下仅跑不依赖 `dist/` 的 6 个脚本单测，完整模式执行全量 `pnpm run test:scripts`；`scripts/dev/{audit.ps1,audit.sh}` 新增 `pnpm audit signatures` 并改用 `pnpm outdated -r --include-github-actions`；`packages/frontend/.oxlintrc.json` 启用 `["typescript", "unicorn", "oxc", "vue"]`；`packages/frontend/tsconfig.json` 将 `target`/`lib` 升至 `ES2022` 并移除冗余 `useDefineForClassFields` 与 `src/**/*.tsx`，`tsconfig.node.json` 增加 `tsBuildInfoFile`、移除 `allowSyntheticDefaultImports` 并纳入 `capacitor.config.ts`/`vitest*.config.ts`；`packages/frontend/vite.config.ts` 开启 `optionsAPI: false` 并移除冗余 `resolve.tsconfigPaths`；`playwright.config.ts` 为 `firefox`/`webkit` 标记 `default: false`。
- **按 Go 新版本标准库简化全仓代码（行为不变）**：替换为 `maps.Copy`、`slices.Contains`/`slices.Backward`、`min`/`max`、`errors.AsType`、`strings.SplitSeq`/`FieldsSeq`、`wg.Go`、`t.Context()`、`atomic.Int32`、`strings.Builder`、内嵌字段直写并移除冗余循环变量拷贝，涉及 `apps/android/bridge/mobileapi/trace_security_test.go`、`internal/adapters/host/{frontend_serve,update_download,update_test}.go`、`internal/adapters/webui/{command_paths,event_hub,file_upload_test,server_test}.go`、`internal/kernel/appcore/{dependency_boundary_test,dns_provider_aliyun,dns_provider_dnshe,dns_provider_dnspod,dns_provider_modules,probe_events,probe_service,service,source_runtime_test}.go`、`internal/kernel/appcore/diagnostics/{trace_diagnostics,trace_diagnostics_test}.go`、`internal/kernel/appcore/notify/upload_notification.go`、`internal/kernel/appcore/probe/probe.go`、`internal/kernel/appcore/sources/source_mcis.go`、`internal/kernel/appcore/storage/storage_migration.go`、`internal/kernel/domain/config/value.go`、`internal/kernel/domain/dns/{alidnscore/alidns,dnshecore/dnshe,dnspodcore/dnspod,dnspush/dnspush,doh/doh,doh/doh_test}.go`、`internal/kernel/domain/probe/colodict/{fetch,geofeed_map}.go`、`internal/kernel/domain/probe/mcis/{bandit/head,engine/engine,probe/trace}.go`、`internal/kernel/domain/probe/probecore/{ports,probe_config,stage_workflow_observability_test}.go`、`internal/kernel/domain/probe/task/{download,download_attempt,download_integrity,download_measurement,engine_test,ip,probe_strategy_test}.go`、`internal/kernel/domain/sourceparse/sourceparse.go`、`internal/kernel/domain/updatecore/update.go`、`internal/kernel/infra/httpclient/sysproxy_windows.go`、`internal/kernel/infra/runtimecleanup/cleanup_test.go`、`internal/kernel/infra/utils/{csv,debuglog_test}.go`。
- **全站迁移至统一语义设计系统并优化设置页与文案**：清理 `packages/frontend/src/styles.css` 旧版兼容样式并删除 `components/settings/settings-theme.css`，统一 `components/layout/{DesktopShell,MobileShell}.vue`、`components/ui/{AppDialog,SaveStatus,SourceAddMenu,SourceFeedback,SourceGroupControls,TaskProcessView,ToastStack,UiPopover}.vue`、`components/{DnsSelfTestPanel,ResultColumnsMenu,ResultCopyOptionsMenu,ResultToolbar}.vue`、`components/settings/{AboutLegalDialog,CanaryTimeListInput,SettingsAboutDomain,SettingsAutomationDomain,SettingsCanaryOpsSection,SettingsDnsProvidersSection,SettingsGeneralDomain,SettingsNetworkDomain,SettingsNotifyDomain,SettingsProbeDownloadURLs,SettingsProbeSection,SettingsProbeStage2,SettingsProbeStage3,SettingsSecurityDomain,SettingsStorageDomain,settings-layout.css}`、`lib/adapters/webui/directoryPicker.css` 与 `views/{DashboardView,DnsView,ResultsView,SettingsView,SourcesView}.vue` 使用语义 token 与 `Ui*` 原语；阶段 3 直接展开全部测速与结果参数（取消折叠二级面板）；将“金丝雀运维 / 1·2·3 级”界面文案统一调整为“自动运维 / 快速巡检 / 线上测速 / 全量补货”（`components/settings/{types.ts,types.test.ts}`、`composables/useScheduler.ts`、`lib/config/canaryOpsPresets.ts`）；`components/ui/sourceControls.browser.test.ts` 新增明暗主题对比度与滑块轨道语义色断言；同步更新 `tests/__aria__/{desktop-dashboard,desktop-results,phone-dashboard}.aria.yml` 与 `tests/{dns-workflow,sources-workflow,ui-regression,webui-smoke}.spec.ts`。
- **替换全端应用图标与启动图并更新背景色**：更新 `build/{appicon.png,darwin/icons.icns,windows/icon.ico}`、`packages/frontend/public/favicon.png`、`apps/android/app/src/main/res/drawable-{mdpi,hdpi,xhdpi,xxhdpi,xxxhdpi}/{ic_launcher_foreground,ic_launcher_monochrome,splash_icon}.png`、`apps/android/app/src/main/res/values/ic_launcher_background.xml`（`#FFFFFF` → `#5B4FE9`）与 `apps/ios/App/App/Assets.xcassets/{AppIcon.appiconset/AppIcon-512@2x.png,Splash.imageset/splash-{112,224,336}.png}`。

### 文档

- 同步更新 `docs/guide/configuration.md` 与 `docs/reference/configuration-and-data.md`，将 `config_source` 默认值说明更新为 `saved`（外部命令显式传入时仍兼容 `draft`、`draft_preferred`、`payload`）。
- 同步更新 `docs/mobile/android-mobile.md`，补充 Android 直接重排策略、`OffsetDateTime.parse`、`start_failed` 状态保留与 `REQUEST_IGNORE_BATTERY_OPTIMIZATIONS` 权限说明。
- 同步更新 `docs/guide/configuration.md`，将 `stage_limits.stage3` 默认值说明更新为 `10`。
- 同步更新 `README.md`、`README.en.md`、`docs/dev/commands.md`、`docs/guide/deployment.md`、`docs/index.md`、`docs/index.en.md`、`docs/mobile/android-mobile.md`、`docs/reference/README.md` 中的 Wails `v3.2.0`、Node `26.15.1`、pnpm `12.30.1`、Capacitor `9.2.1`、Gradle `9.9.4`、`detekt` `2.0.0-alpha.8` 与 TypeScript `7.1.2` 版本说明。
- 同步更新 `docs/guide/configuration.md`（补充 `thresholds.fallback_min_download_mb_s` 与 `cooldown_minutes` 冷却/晚高峰待补货顺延说明）与 `docs/dev/commands.md`（补充 `pnpm test:scripts` 及 `check.ps1`/`check.sh` 脚本单测说明）。
- 同步更新 `docs/mobile/android-mobile.md`，说明 Android 通知栏保活改用 `specialUse`（含 `PROPERTY_SPECIAL_USE_FGS_SUBTYPE`）支持 Android 15+、通知摘要展示下次运行与最近上传、以及 `source_profiles.{update_current,switch,save,delete}` 联动调度同步。
- 新增 `docs/dev/ui-design-system.md`（语义 token、Vapor 原语与 `pnpm check:ui` 规则单一事实来源），同步更新 `docs/reference/capabilities-and-flows.md`（说明阶段 3 直接展开全部参数及摘要指标），并在 `AGENTS.MD` 补充核心原则 6–9、设计系统索引与 `PreInvocation` Hook 说明。

## [2.3.5] - 2026-12-23

本版修复 DNS 推送记录类型过滤与配额、文件测速计量与完整性、延迟区间过滤、结果页推送偏好同步以及移动端结果页滚动溢出问题。

### 修复

- **修复 DNS 推送记录类型过滤晚于 Top N 截断并统一全平台 `ALL` 记录类型**：`internal/kernel/appcore/cloudflare_service.go` 的 Cloudflare 单目标与组合推送、`internal/kernel/appcore/dns_provider_service.go` 的 DNSHE 与 Zone 平台推送、`internal/kernel/appcore/dns_provider_routing.go` 的主目标推送及 `internal/kernel/appcore/notify/upload_selection.go` 的 Cloudflare 分流目标统一改为先按记录类型过滤再按 `top_n` 截断，避免双栈结果中另一地址族挤占名额；前端 `packages/frontend/src/lib/dns/providerRegistry.ts` 为 DNSHE、阿里云 DNS、DNSPod 开放 `ALL` 记录类型，`packages/frontend/src/lib/dns/providerForm.ts` 保留 `ALL` 快照值，`packages/frontend/src/lib/config/snapshotBuild.ts` 为 Cloudflare 主平台补齐 `record_type`；补充 `cloudflare_record_type_test.go`（`TestCloudflarePushFiltersRecordTypeBeforeTopN`）、`providerForm.test.ts` 与 `providerRegistry.test.ts` 用例。
- **修复 DNS 推送上传计数、多目标 `records_after` 汇总与已停用平台 `provider_id` 回退**：`cloudflare_service.go`、`dns_provider_routing.go`、`dns_provider_service.go` 的 `upload_count` 与半成功判定统一改用 `normalizeDNSPushIPsForCount(probeRowsIPList(...))` 统计去重归一化后的 IP 数；`dns_provider_routing.go` 的 `records_after` 改为 `append` 合并全部目标记录而非被最后一个目标覆盖；`dns_provider_service.go` 仅在 `provider.Enabled` 为真时匹配 `provider_id`，已停用平台的残留 ID 不再导致所有已启用平台被跳过，并补充 `dns_provider_service_test.go` 断言。
- **修复文件测速连接超时被判为外部中断及单次尝试预算过短**：`internal/kernel/domain/probe/task/download_attempt.go` 将单次尝试上下文超时由 `connectBudget+Timeout` 提升为 `2*connectBudget+Timeout`，`probeDownloadRange` 阶段 `probeCtx` 独立超时改为返回可重试的 `get_error` 而非 `download_interrupted`，并在 `rejectedOutcome()` 已有有效测量时不再提前判失败。
- **修复文件测速预热边界计量与峰值速率被预热期突发流量污染**：`internal/kernel/domain/probe/task/download_measurement.go` 的 `addBytes` 对跨越预热结束边界的读取按时间占比折算纳入测量的字节数，`emitSample` 仅在采样窗口完全越过预热期后更新 `maxSampleSpeed`，强制收尾采样时若峰值为 0 回退平均速率；`download_giveup_test.go` 新增 `TestDownloadAddBytesProratesWarmupBoundaryRead`。
- **修复文件测速 206 分片响应完整性校验误报与重复哈希头项**：`internal/kernel/domain/probe/task/download_integrity.go` 对 `206 Partial Content` 跳过 `Content-MD5`/`SHA-256`/`Digest` 整对象摘要校验，`downloadHashChecks` 移除会被 `http.Header.Get` 大小写不敏感重复命中的 `X-Checksum-Sha256`/`X-Content-Sha256` 条目；`download_giveup_test.go` 新增 `TestDownloadIntegritySkipsHashesOnPartialContentAndDedupesHeaders`。
- **修复文件测速并发分片在 429 / 403 下继续空转与空响应误判完成**：`internal/kernel/domain/probe/task/download_workers.go` 在无有效测量时遇到 429 或 Cloudflare 403/1034 拒绝后调用 `measurement.giveUp()` 中止同 IP 其余分片，全量下载遇到 `Content-Length` 为 0 或零字节且无有效测量时记录 `empty_response` 并退出，不再标记传输完成。
- **修复延迟区间过滤误杀高丢包低延迟 IP 与越界上限失效**：`internal/kernel/infra/utils/csv.go` 的 `FilterPingDelay` 将 `MaxDelay` 超出默认上限与 `MinDelay` 低于默认下限改为各自独立跳过，延迟超过上限时改用 `continue` 而非 `break`（`PingDelaySet` 先按丢包率再按延迟排序，提前跳出会漏掉后续合格 IP）；`csv_test.go` 新增 `TestFilterPingDelayDoesNotDropLowerDelayHigherLossIPs`。
- **修复取消测速后部分结果快捷推送沿用旧缓存配置**：`packages/frontend/src/App.vue` 的 `handleCancelledWithPartialResults` 调用 DNS 推送与 GitHub 导出时传入 `{ useSettingsConfig: true }`；`packages/frontend/src/lib/results/export/cloudflare.ts`、`github.ts`、`composables/useResultExport.ts` 与 `lib/results/export/types.ts` 新增 `useSettingsConfig` 运行选项，按设置页记录名、记录类型、`top_n` 与 `uploadGitHubTopN` 推送且不读写结果页本地覆盖；多启用平台时省略 `provider_id` 推送全部平台并区分部分完成/半成功状态与提示，启用分流或设置页配置时保留全部候选行交由后端按目标与分流规则筛选，DNSHE 子域场景记录名回退展示子域名。
- **修复结果页推送偏好缓存覆盖设置页新值与切换平台不同步**：`packages/frontend/src/lib/results/export/pushSettings.ts` 在 `cfst.result.cloudflarePushSettings.v1` 中记录 `baseRecordName`/`baseRecordType`/`baseTopN`，仅当设置页目标未变化时沿用本地覆盖；切换 `providerId` 时同步记录名、记录类型与 `top_n`，未知 ID 回退当前有效平台；`cfst.result.githubTopN.v1` 改为 `{baseTopN, topN}` 并在 `settings.uploadGitHubTopN` 变化时失效；新增设置页目标与 `uploadGitHubTopN` 的 `watch` 实时同步；`useResultExport.test.ts` 新增 5 组用例覆盖。
- **修复移动端结果页底部导航被滚出视口**：`packages/frontend/src/components/layout/MobileShell.vue` 为 `<main>` 与 `packages/frontend/src/views/ResultsView.vue` 为移动结果卡片元信息行补充 `relative`，约束 `sr-only` 绝对定位元素不逃逸滚动容器撑高文档根节点；`tests/results-virtualization.spec.ts` 新增根节点滚动高度与底栏位置断言。
- **修复 `probe.speed` 占用移动端进度节流槽与 `seq=0` 覆盖事件序号**：`packages/frontend/src/lib/probe/eventApply.ts` 将 `probe.speed` 移出 `progressStage` 判定不再触发进度节流刷新，仅在 `event.seq > 0` 时更新 `task.lastSeq`；`eventApply.test.ts` 新增对应断言。
- **升级 `plist` 传递依赖修复二进制属性列表解析递归 DoS 漏洞（CVE-2026-124078）**：`pnpm-workspace.yaml` 的 `overrides` 新增 `plist: ^5.0.1` 并重新生成 `pnpm-lock.yaml`，将 `@capacitor/cli`、`native-run` 与 `xcode`（`simple-plist`）传递引入的 `plist@3.1.1` 统一升级到修复版 `5.2.2`（漏洞范围 `< 5.0.1`，首个修补版本 `5.0.1`，GHSA-rwwr-mcmf-whxp），消除 Dependabot 告警。

### 文档

- 同步更新 `docs/guide/configuration.md` 与 `docs/reference/configuration-and-data.md`，说明 `record_type` 在全部 DNS 平台均支持 `A`、`AAAA`、`ALL`。

## [2.3.4] - 2026-12-22

本版汇总 `v2.3.3-preview.1` 的全端输入源互斥、流式上传与存储契约收敛改动，并收紧阶段 2 追踪软通过规则、补齐诊断字段、删除历史死分支及统一前后端固定追踪状态码 `200`。

### 新增

- **新增 WebUI 流式文件上传与 SHA-256 校验去重**：`internal/adapters/webui/file_upload.go`（附 `file_upload_test.go`）与 `server.go` 新增 `POST /api/files/upload`，流式写入 `<storageRoot>/imports/` 并经 `X-Content-SHA256` 常量时间校验与跨文件名去重复用（拒绝空文件、超 32 MiB、符号链接与目录）；前端 `packages/frontend/src/lib/adapters/webui/{directoryPicker.ts,directoryPicker.css,files.ts}` 扩展为 `browseWebUIPath` 支持文件选择、父目录/根目录回退、导航错误保留与可取消上传，新增纯 JS SHA-256 回退 `sha256.ts`（附 `sha256.test.ts`）兼容非安全 HTTP 局域网源；补充 `files.test.ts`、`server_test.go` 用例。
- **新增统一存储清理规划、层级占用估算与跨端契约守卫**：新增 `internal/kernel/appcore/storage_cleanup_plan.go` 统一驱动 `storage_maintenance.go` 的 `storage.cleanup` 与 `storage.health` 回收估算（覆盖已归档任务及配套 `*-results.json`、孤儿结果文件、未引用 `imports/`、`.corrupt-*` 历史、超时 `.tmp-*`/`.upload-*.tmp`、已迁完的 `.v1.bak`、过期轮转日志与可压紧的配置/输入组文件，保留 `saved_at`）；`contracts/contracts.go` 与 `host.go` 接入 `StorageHealthReport`（按保留策略独立缓存 5 分钟，返回 `tiers`/`total_used_bytes`/`estimated_reclaimable_bytes`/`migration_errors`）；Android `mobileapi/{service,storage,trace}.go` 接入报告并在启动时异步清理备份、将 SAF `imports/` 迁入运行时目录；前端 `App.vue`、`views/SettingsView.vue`、`components/settings/SettingsStorageDomain.vue`、`composables/useStorageHealth.ts`、`lib/app/labels.ts`、`lib/bridge/types/core.ts` 展示层级占用、可回收体积、迁移错误与忙碌态；新增 `scripts/checks/cross-platform-contracts.mjs`（附 `cross-platform-contracts.test.mjs`、`package.json` 的 `check:contracts`）并接入 `scripts/checks/{check,fast,gate}.{ps1,sh}`；补充 `storage_service_test.go`、`useStorageHealth.test.ts`、`labels.test.ts` 用例。

### 修复

- **收紧阶段 2 追踪软通过、补齐诊断字段并清理死分支**：`internal/kernel/domain/probe/task/head.go` 的 `traceSoftPassAllowedFor` 移除 `traceFailureRequest`（`trace_error`），禁止请求失败的 IP 软通过进入第三阶段（改为正常触发 `stage.reject` 淘汰并计入失败冷却），`trace_soft_pass` 事件补充 `error` 字段并优先记录实际失败的 `probe.url`（为空时回退 `e.config.TraceURL`）；移除已失效的 `canFallbackToTCPCandidates`、`traceFallbackAllowedFor`、`fallbackResults`/`fallbackPassed`/`fallbackCount` 及 `trace_transport_all_failed` 回退块；`internal/kernel/domain/probe/task/trace_filter.go` 抽取 `expectedTraceStatusCode()`（`0` 或越界回退 `DefaultTraceStatusCode = 200`）供 `isAcceptedTraceStatusCode` 复用，移除 `TraceStatusCode == 0` 接受任意状态码的历史分支；`internal/kernel/domain/probe/task/head_request.go` 的 `status_mismatch` 拒绝载荷改用 `e.expectedTraceStatusCode()`；`internal/kernel/appcore/probe_events.go` 移除已废除的 `trace_transport_all_failed` 标签映射；补充与更新 `probe_strategy_test.go` 断言。
- **锁定前端 `normalizeHTTPStatusCode` 为 `200` 并消除重复常量**：`packages/frontend/src/lib/bridge/config/scalars.ts` 的 `normalizeHTTPStatusCode` 直接返回 `DEFAULT_HTTPING_STATUS_CODE`（`200`）并移除不再使用的 `toInteger` 导入；`packages/frontend/src/lib/config/settingsForm.ts` 改为从 `../bridge/config` re-export `DEFAULT_HTTPING_STATUS_CODE` 消除重复定义；`packages/frontend/src/lib/bridge/config.test.ts` 新增旧值 `0`/`204`/`302` 均归一化为 `200` 的断言。
- **严格隔离 `inline`/`file`/`url` 输入源互斥字段**：`internal/kernel/appcore/sources/profiles.go`、`internal/kernel/domain/probe/probecore/config_snapshot_compat.go`、`internal/kernel/appcore/export/archive.go`、`config_export_service.go` 与前端 `lib/bridge/config/sources.ts`、`lib/sources/groups.ts`、`composables/useSources.ts`、`composables/useFileExport.ts`、`views/SourcesView.vue` 确保三类输入源严格互斥并清空其余两项（兼容旧 `type` 别名），`useFileExport.ts` 不再将浏览器文件转为 `inline` 正文，`SourcesView.vue` 在 `file` 输入源下展示状态文本；`internal/adapters/webui/command_paths.go` 对非 `file` 输入源跳过路径校验；补充 `sources_test.go`、`config_snapshot_test.go`、`config_export_service_test.go`、`command_paths_test.go`、`useFileExport.test.ts`、`groups.test.ts` 用例。
- **全端对齐存储体积上限、紧凑 JSON 与强压缩 ZIP 备份**：`internal/kernel/domain/archivecore/archive.go`、`internal/kernel/appcore/{archive_service,config,config_export_service,result_history,scheduler_repository}.go`、`internal/kernel/appcore/history/records.go`、`internal/kernel/appcore/storage/storage_migration.go`、`internal/kernel/appcore/taskstate/{hot_store,task_store}.go`、`internal/kernel/domain/probe/colodict/fetch.go`、Android `AndroidPrivateFiles.kt`、iOS `CfstPlugin.swift` 与前端 `lib/bridge/config/defaults.ts`、`lib/bridge/types/history.ts` 统一配置 JSON/ZIP 归档/输入源正文上限为 `32 MiB`、结果 JSON `16 MiB`、历史 JSON `12 MiB`（`omitempty`），WebUI 命令请求体上限调至 `34 MiB`（`archive.import` 保持 `52 MiB`）、`/api/platform/*` 上限 `20 MiB`；生产 Go 持久化文件全面改为紧凑 `json.Marshal`，ZIP 导出与备份改用 Deflate `BestCompression` 及带毫秒防冲突命名；`scheduler_service.go` 复用匹配输入组避免重复复制；补充 `archive_service_test.go`、`result_history_test.go`、`scheduler_test.go`、`storage_migration_test.go`、`task_store_test.go`、`AndroidPrivateFilesTest.kt` 用例。
- **压缩轮转日志、新增 JSON gzip 阈值并隔离 `sqliteprobe`**：`internal/kernel/infra/utils/{debug_logger,debuglog}.go` 将 `cfip-log.txt` 收敛为 `5 MiB × 2` 个 `.txt.gz`（启动仅 `>=1 MiB` 或跨天轮转），`error-log.txt` 改为 `5 MiB × 5` 个 `.txt.gz` 并加锁防并发轮转，Android `bridge-debug.log` 改为 `2 MiB` 并 gzip 归档；`internal/kernel/appcore/diagnostic_service.go` 的 `readFileTailLimited` 拒绝 `.gz` 归档并在截断时跳过首行残片；`internal/adapters/host/frontend_serve.go` 为 JSON gzip 增加 `1024 B` 阈值与 `BestSpeed` writer pool；`internal/kernel/infra/sqliteprobe/{sqliteprobe,sqliteprobe_test}.go` 与 `apps/android/bridge/sqlitegate/mobile.go` 添加 `//go:build sqliteprobe` 标签从默认构建隔离；补充 `debuglog_test.go`、`diagnostic_service_test.go`、`frontend_serve_test.go` 用例。

### 文档

- 同步更新 `docs/dev/{agent-log-observation,behavior-baseline}.md`、`docs/guide/configuration.md`、`docs/mobile/{android-debug,android-mobile}.md`、`docs/reference/{api-contracts,configuration-and-data}.md`（含 `trace_soft_pass` 诊断字段说明及移除已废除的 `trace_transport_all_failed`）。

## [2.3.3] - 2026-12-21

本版聚焦配置包与存储体积管控、全端导入/导出上限、WebUI 响应压缩与慢请求诊断，以及启动/解析热路径瘦身，修复竞速下载排空缺陷与 WebUI 大文件下载中断风险。

### 新增

- **新增本地配置备份保留策略与「立即整理配置包数据」入口**：`internal/kernel/domain/probe/probecore/{config_snapshot,config_snapshot_compat}.go` 新增 `maintenance.backup_retention_days`（默认 `30`）、`maintenance.backup_max_files`（默认 `5`）、`maintenance.backup_max_total_mb`（默认 `16`）及 camelCase 兼容别名与正整数归一化；`internal/kernel/appcore/{storage_maintenance,storage_maintenance_commands,runtime_service,archive_service,config_export_service}.go` 与 `internal/adapters/host/host.go` 在写入备份、启动准备、定期轻清理及 `storage.cleanup` 时自动裁剪旧备份（始终保留最新 1 份未过期备份与 `protectPath`），`runStorageCleanup` 触发 `RuntimeCleanupHook`、跳过空 `ColdDiagnosticsDir`、压紧可缩减的配置/输入组文件并清除过期草稿，`storageHealth` 新增 `backups` / `updates` 层级统计并跳过空路径层级；前端 `lib/bridge.ts`、`lib/client/api/config.ts`、`lib/bridge/config/{defaults,snapshot}.ts`、`lib/bridge/types/config.ts`、`lib/config/{settingsForm,snapshotApply,snapshotBuild}.ts`、`composables/useStorageHealth.ts`、`App.vue`、`views/SettingsView.vue`、`components/settings/SettingsStorageDomain.vue` 接入配置项与一键整理按钮（联动清理过期本地缓存键 `cfst.settings.expandedSections.v1`/`cfst-source-group-expanded`、异常看板缓存和损坏旧历史键，汇总释放字节数并刷新健康检查）；补充 `config_snapshot_test.go`、`archive_service_test.go`、`storage_service_test.go`、`settingsForm.test.ts` 与 `useStorageHealth.test.ts` 用例。
- **WebUI 命令接口接入 JSON gzip 压缩与慢请求诊断**：`internal/adapters/host/frontend_serve.go` 抽取 `serveWithGzip` 并新增 `WithJSONCompression`（仅压缩 200 `application/json` 响应并附加 `Vary: Accept-Encoding`）；`internal/adapters/webui/server.go` 为 `/api/command/` 接入 gzip 压缩，`webUIRequestLog` 记录耗时与响应字节数并在耗时 `>=200ms` 时输出慢请求日志；补充 `frontend_serve_test.go` 与 `server_test.go` 用例。

### 修复

- **全端统一配置导入/导出体积上限与请求体保护**：`internal/kernel/domain/archivecore/archive.go` 新增 `MaxInlineSourceBytes`（1 MiB）与 `MaxWebDAVErrorBodyBytes`（64 KiB），`ArchivePayloadBytes` 对纯 JSON `content` 改为 8 MiB 上限，`WebDAVRequest` 对成功 GET 强制校验 32 MiB 上限并将非 GET/错误响应体限制为 64 KiB；`internal/kernel/appcore/export/archive.go` 与 `config_export_service.go` 改用紧凑 JSON 序列化、校验 8 MiB JSON / 32 MiB ZIP 上限，`config.export` 指定 `target_path` 落盘时不再在响应体重复返回 `content`；`internal/adapters/desktop/app.go` 的 `SelectPath` 先 `os.Stat` 校验体积上限且不再整包读入内存；`internal/adapters/webui/server.go` 将命令请求体限制为 32 MiB（`archive.import` 为 52 MiB 以容纳 base64 编码），超限返回 HTTP `413`；Android `AndroidPathSelectionResults.kt`、`AndroidPrivateFiles.kt`、`AndroidUpdateDownloads.kt` 与 iOS `CfstPlugin.swift` 统一校验 JSON 8 MiB / 归档 32 MiB 并限制更新错误响应体为 64 KiB；前端 `lib/adapters/webui/files.ts` 在读取前校验 JSON 8 MiB / 归档 32 MiB / 浏览器内联输入源 1 MiB；补充 `archive_test.go`、`config_export_service_test.go`、`server_test.go`、`AndroidPrivateFilesTest.kt` 与新增 `files.test.ts` 用例。
- **清理非 `inline` 输入源残留正文、截断超长状态文本并防止日志与缓存膨胀**：`internal/kernel/domain/probe/probecore/config_snapshot_compat.go`、`internal/kernel/appcore/sources/{profiles,sources}.go`、`internal/kernel/appcore/export/archive.go`、`config_export_service.go` 与前端 `lib/bridge/config/sources.ts`、`lib/config/snapshotBuild.ts`、`composables/useSources.ts`、`lib/sources/groups.ts` 在归一化、保存、预览、导出与归档时自动清空非 `inline` 输入源残留 `content`（不修改调用方原对象），并对失败/异常中断的 `status_text` 按最多 512 字符截断；`internal/kernel/appcore/diagnostic_service.go` 新增 `readFileTailLimited`（诊断日志尾读 2 MiB、`debug.export` 尾读 10 MiB）、改用紧凑 JSON 并按修改时间倒序仅读取打包最近终态任务快照；前端 `composables/useAppTrace.ts` 新增 `sanitizeLogPayload`（截断超 4096 字符字符串、限制递归深度 3 并省略 `content`/`content_base64`/`config_snapshot`/`source_profiles`/`results`/`rows`/`csv`）；`lib/results/dashboardCache.ts` 新增 64 KiB 上限与 `pruneDashboardCache()`（写入超限时丢弃 `taskSnapshot`）；`lib/results/history.ts` 新增 `pruneCorruptLegacyResultHistory()` 清理损坏或空数组的旧历史键；补充 `source_groups_test.go`、`sources_test.go`、`diagnostic_service_test.go`、`snapshotBuild.test.ts`、`useSources.test.ts`、`useAppTrace.test.ts`、`dashboardCache.test.ts` 与 `history.test.ts` 用例。
- **清理全端过期更新与导出临时文件并修复竞速下载排空缺陷**：`internal/adapters/host/update_download.go` 新增 `cleanupStaleUpdateFiles`（托管 `updates/` 目录中临时分片/脚本超过 1 小时、更新包超过 24 小时自动删除），SHA256 校验或启动安装失败时删除残留文件，并将 `downloadFileWithProgress` 的候选排空逻辑改为 `drainLosers()` 按实际 `received` 计数完整回收所有候选临时文件；`update_install.go` 在 Linux/macOS 启动替换脚本失败时同步清理 `scriptPath` 与 `extractDir`；Android `CfstPlugin.kt` / `AndroidPrivateFiles.kt` 启动时调用 `cleanupExportCache` 清理过期缓存导出文件；iOS `CfstPlugin.swift` 启动时调用 `cleanupStaleExportTempFiles` 并对 `debug.export`/`diagnostics.export` 使用 `defer` 清理临时文件；`internal/kernel/appcore/archive_service.go` 导入归档成功后调用 `DiscardDraft()` 丢弃旧草稿；补充 `update_test.go`、`archive_service_test.go` 与 `AndroidPrivateFilesTest.kt` 用例。
- **WebUI 大文件下载改用 Blob Object URL**：`packages/frontend/src/lib/adapters/webui/files.ts` 的 `downloadBase64File` 由 `data:` URI 改为经 `triggerBlobDownload` 使用 Blob Object URL 并延迟 1 秒释放，避免浏览器下载大文件失败或过早撤销 URL 中断下载；新增 `files.test.ts` 断言。

### 优化

- **减少 `config.load`、WebDAV 还原与输入源解析的重复读盘和序列化开销**：`internal/kernel/appcore/{config,draft,source_profiles_service,service}.go` 使 `config.load` 复用已加载快照与输入组、通过 `archiveStorageStateNoProbe()` 跳过写入探测，并在 `draft_status` 中仅对较新草稿回传 `config_snapshot`；`archive_service.go` 抽取 `importConfigArchiveBytes` 使 WebDAV 还原直传原始字节流避免额外 base64 编解码，移除 `export/archive.go` 中未使用的 `WriteLocalArchiveBackup`；`internal/kernel/appcore/sources/profiles.go` 的 `SourcesFromAny` 与 `internal/kernel/domain/probe/probecore/config_snapshot_values.go` 的 `configSnapshotSlice` 增加类型/map 快路径（含重复大小写键与类型不匹配安全回退）；补充 `service_test.go` 与 `sources_test.go` 用例。

### 文档

- 同步更新 `docs/reference/configuration-and-data.md` 与 `docs/guide/configuration.md`，补充配置导入/导出体积上限、非 `inline` 输入源残留清空、错误状态截断、诊断日志尾读、`maintenance.backup_retention_days` / `backup_max_files` / `backup_max_total_mb` 策略及「立即整理配置包数据」说明。

## [2.3.2] - 2026-12-20

本版新增第一阶段 TCP 单次抖动阈值与发包策略明示，补齐 iOS / Android 安全区、异形屏及软键盘适配，修复移动端输入法联想组合输入与 iOS 键盘聚焦滚动/浮层定位问题。

### 新增

- **新增第一阶段 TCP 单次抖动阈值**：`internal/kernel/domain/probe/probecore/probe_config.go`、`config_snapshot.go`、`config_snapshot_compat.go`、`config_snapshot_mapping.go` 与 `internal/kernel/domain/probe/task/engine.go`、`tcping.go` 新增 `max_tcp_jitter_ms` / `TCPJitterThresholdMS`（默认 20ms），按成功样本相对平均延迟的绝对偏差判定，任一成功样本超阈即淘汰该 IP，仅用于阶段 1 单次样本判定；`internal/kernel/appcore/probe/probe_engine.go`、`probe_events.go` 透传阈值并新增 `tcp_jitter_exceeded` 淘汰原因标签；前端 `lib/bridge/types/probe.ts`、`lib/bridge/config/{defaults,snapshot}.ts`、`lib/config/{settingsForm,snapshotBuild,snapshotApply}.ts` 与 `components/settings/SettingsProbeSection.vue` 接入该配置并补充 `probecore/config_snapshot_test.go`、`task/probe_strategy_test.go`、`lib/bridge/config.test.ts`、`lib/config/{settingsForm,snapshotBuild}.test.ts` 用例。

### 修复

- **明确 TCP 发包策略展示并统一配置归一化**：`SettingsProbeSection.vue` 将「TCP 发包次数」改为「TCP 发包策略」，明示共发 `ping_times + 1` 包、先丢弃 1 个首包后以剩余 `ping_times` 个有效样本统计，保持后端 `ping_times=4` + `skip_first_latency_sample=true` 语义不变；`lib/bridge/config/snapshot.ts` 与 `lib/bridge/config/defaults.ts` 移除与 Go 冲突的 10000ms 上限与 0→1 归一化，改为非法/非正数回落默认 20ms，并补齐 `maxTcpJitterMs`、`tcp_jitter_ms`、`tcpJitterMs`、`tcpJitterThresholdMs`、`tcpJitterThresholdMS` 旧别名迁移；Go 端补齐对应旧键映射并复用 `defaultTCPJitterThreshold`。
- **补齐 iOS / Android 安全区、异形屏与软键盘适配**：`packages/frontend/src/styles.css` 新增 `.safe-overlay-pad` 并统一弹窗/浮层/选择抽屉四边安全区与键盘避让，`index.html` 为启动骨架补充左右安全区，`AppDialog.vue`、`AboutLegalDialog.vue`、`DesktopShell.vue` 改用安全区约束；`apps/ios/App/App/CapacitorView.swift` 监听系统键盘通知并向 WebView 注入 `--cfst-native-keyboard-height` 与 `cfst-native-keyboard` 事件；`lib/app/androidViewport.ts` 新增 `computeVisibleViewportBounds`，`composables/useAndroidSelectPicker.ts` 与 `usePopoverLayer.ts` 以 `visualViewport`、`--cfst-keyboard-inset` 与原生安全区统一计算聚焦滚动可见区和浮层定位，新增 `androidViewport.test.ts`、`usePopoverLayer.test.ts` 与浏览器回归用例。
- **修复 iOS 原生键盘聚焦滚动与浮层跟随**：`useAndroidSelectPicker.ts` 在聚焦回退定时器触发后仍保留仍聚焦的 `pendingFocusTarget`，使晚到的 iOS 键盘事件继续触发滚动补偿，并补充 `visualViewport` 的 `scroll` 监听与卸载清理；视口状态更新后派发 `cfst-viewport-state` 事件，`UiPopover.vue` 监听后重新定位，且锚点输入框/文本域/可编辑元素处于聚焦时只重排不因滚动关闭浮层。
- **修复移动端输入法联想组合输入兼容**：新增 `packages/frontend/src/lib/app/ime.ts`（`isImeComposing`、`isComposingInputEvent`）及 `ime.test.ts`；`AppDialog.vue`、`AboutLegalDialog.vue`、`UiPopover.vue`、`DesktopSelectPopover.vue`、`SettingsView.vue`、`SettingsProbeDownloadURLs.vue`、`SettingsProbeStage2.vue`、`SettingsDnsProvidersSection.vue`、`SourceGroupControls.vue`、`SourcesView.vue`、`ResultsView.vue` 的 keydown/回车/输入处理统一跳过组合输入态，`AppDialog.vue` 阻止候选未确认时提交；`SettingsProbeStage2.vue` 在组合输入期间继续同步草稿但延后分隔符提交。
- **修复 DNS 推送与 GitHub 客户端跨主机重定向泄露凭据**：`internal/kernel/infra/httpclient/redirect.go` 新增 `SameHostRedirect`，限制仅同主机重定向且最多 10 跳；DNSHE、阿里云 DNS、Cloudflare、DNSPod 与 GitHub 客户端在 `NewClientWithOptions` 中接入，避免 `X-API-Key`、`Authorization` 或查询串签名被转发到第三方主机；新增 `httpclient/redirect_test.go` 覆盖跨主机拦截与同主机放行。
- **修复升级启动时旧配置与调度状态迁移竞态**：`internal/kernel/appcore/storage/storage_migration.go` 将 `config`、`draft`、`scheduler`、`source_profiles` 迁移移入 `RunStorageMigration` 同步段，确保桌面/WebUI 随后执行的 `ReloadSchedulerFromDisk` 读取到迁移结果；`storage_maintenance.go` 的存储健康结果增加 `migration_errors` 字段；删除无行为的 `task-data` 迁移、`DirTaskData`/`WarmTaskDataDir`/`TaskDataPath` 与 `storage_maintenance.go` 空循环，并移除未引用的 `scripts/checks/changed-check.sh`、`update-deps-report.sh`、`validate-results.sh`；`internal/adapters/host/host.go` 的 `GetHealth.ConfigPath` 改为实际 `StorageLayout().ConfigPath()`。
- **定时调度与时间显示改用系统真实时区**：移除 `ui.utc_offset_minutes` 的前端设置字段、快照类型/构建/应用/归一化与后端 `CanaryOpsConfig` 解析、兼容别名和默认值；`internal/kernel/appcore/scheduler/scheduler.go` 直接按传入时间的位置（生产为系统本地时区）计算每日定时与 19:30–01:00 高峰窗口，`packages/frontend/src/lib/app/time.ts`、`useAppTrace.ts`、`useTheme.ts`、`SettingsCanaryOpsSection.vue` 改用浏览器/系统本地时区，`SettingsGeneralDomain.vue` 仅只读展示系统时区；旧配置中的 `utc_offset_minutes` 读入时被静默忽略；同步调整 `scheduler_test.go`、`useAppTrace.test.ts`、`useTheme.test.ts` 与 `settingsForm.test.ts`。
- **修复首页/全屏白屏**：拆分 `App.vue` 时 `useAppRuntime` 漏调 `useAppPlatformServices`，导致 `desktopLayout`、视口/选择器与 Android 运行时服务未注入，`useAppLifecycle` 的立即监听在 `uninstallAndroidViewportTracking` 处抛错并中断挂载；现已补上平台服务初始化，并新增 `packages/frontend/src/App.browser.test.ts` 挂载冒烟测试防止回归。
- **修复前端启动与输入源的细节回归**：`packages/frontend/index.html` 启动阶段主题兜底改用系统本地时钟，移除写死的 UTC+8 偏移；`packages/frontend/src/views/sources/useSourceCards.ts` 恢复进入输入源页时清理旧版 `cfst-source-group-expanded` 本地存储的行为。
- **修复冷启动看板缓存命中后跳过任务恢复**：`packages/frontend/src/lib/startup/taskRestore.ts` 移除缓存 `taskId` 相等即返回的短路，始终以后端最新任务快照为准；`packages/frontend/src/composables/useStartupSync.ts` 移除 `taskSnapshot` 依赖；新增 `packages/frontend/src/lib/startup/taskRestore.test.ts`。
- **修复测速后置推送未按启用开关过滤**：`internal/kernel/appcore/post_probe_push.go` 在 Cloudflare/DNS/GitHub 自动上传全部关闭时直接返回，零结果分支仅枚举已启用平台，避免误发通知与误列跳过平台；`internal/kernel/appcore/upload_notification_test.go` 新增 `TestProcessPostProbePushNoRowsRespectsProviderSwitches`。
- **修复 WebUI SSE 历史与缓冲丢失终态事件**：`internal/adapters/webui/event_hub.go` 改为按任务保留事件历史（最多 16 个任务、每任务 512 条），订阅缓冲满时保留 `probe.cancelled`/`probe.completed`/`probe.failed` 并优先丢弃非终态事件；`internal/adapters/webui/event_hub_test.go` 新增对应用例。
- **修复 DNSHE 分流规则跨子域推送失败**：`internal/kernel/appcore/dns_provider_routing.go` 在生成分流目标时清空继承自主目标的 `Subdomain`/`SubdomainID`，按规则 `record_name` 解析所属子域；`internal/kernel/appcore/dns_provider_service_test.go` 新增 `TestPushDNSProvidersRoutesDNSHETargetAcrossSubdomains`。
- **修复 GitHub 手动导出只给 CSV 路径时绕过上传筛选与 Top N**：`internal/kernel/appcore/github_service.go` 将纯路径与行数据导出统一经过 `BuildUploadSelectionWithColoPaths` 与 `EncodeProbeRowsForGitHub`，并补充 `half_success`/`target_count`；`internal/kernel/appcore/github_service_test.go` 新增 `TestServiceInvokeGitHubExportFromCSVAppliesSelectionAndTopN`。
- **修复启动探测失败 Toast 被状态判断短路**：`packages/frontend/src/composables/probeTaskLaunch.ts` 无条件显示启动失败提示；`packages/frontend/src/composables/useProbeTask.test.ts` 补充断言。
- **修复无运行任务时取消探测不发布事件**：`internal/kernel/appcore/task_service.go` 在排队取消分支发布 `probe.cancelled`；`internal/kernel/appcore/task_service_test.go` 新增 `TestServiceCancelProbeQueuedEmitsCancelledEvent`。
- **修复并发刷新任务数据排队调用提前返回**：`packages/frontend/src/composables/useTaskSync.ts` 共享同一刷新 Promise，排队调用等待本次刷新完成；`packages/frontend/src/composables/useTaskSync.test.ts` 更新并发断言。
- **修复任务事件状态映射与快照写入节流表不清理历史**：`internal/kernel/appcore/service.go` 的 `resetProbeEventState` 重置 `eventSeq`、`terminalEvents` 并清理快照写入节流表，`task_service.go` 新增 `clearTaskSnapshotWrites`；`internal/kernel/appcore/task_service_test.go` 新增 `TestServiceResetProbeEventStatePrunesPreviousTasks`。
- **统一配置导出默认文件名与 UI 回归测试的系统本地时钟，并同步设置页 E2E / Aria 快照**：`packages/frontend/src/lib/app/time.ts` 新增 `formatLocalDateCompact`，`packages/frontend/src/composables/useFileExport.ts` 的配置压缩包默认文件名改用系统本地日期而非 UTC；`tests/ui-regression.spec.ts` 移除固定 `timezoneId: "UTC"` 并将 `page.clock.setFixedTime` 改为系统本地正午；`tests/__aria__/desktop-settings.aria.yml` 与 `tests/__aria__/phone-settings.aria.yml` 同步 UTC 偏移正则与「手动测速后推送」标题；`tests/dns-workflow.spec.ts` 对齐「手动测速后推送」及重构后的「自动运维」预设、三级触发规则、排障详情与高级保护设置交互断言。

### 重构

- **拆分超过 400 行的生产源码**：将 32 个 Go 生产文件按职责拆为同包新文件（`internal/kernel/appcore/*`、`scheduler`、`contracts`、`domain/dns/*`、`probecore`、`task`、`mcis`、`sourceparse`、`infra/*`、`adapters/*`、`apps/installer`），并将 12 个前端生产文件拆为同目录 composable / 子组件 / 数据模块（`App.vue`、`SourcesView.vue`、`ResultsView.vue`、`DashboardView.vue`、`SettingsCanaryOpsSection.vue`、`SettingsDnsProvidersSection.vue`、`SettingsProbeDownloadURLs.vue`、`useSources.ts`、`useAndroidSelectPicker.ts`、`useSourceProfiles.ts`、`useConfigPersistence.ts`、`coloCountry.ts`），拆分后所有生产文件均不超过 400 行；补充 `useResultDisplay.test.ts` 覆盖历史刷新合并与国家筛选重置。
- **回退 400 行源码拆分并移除重构计划**：将上述 32 个 Go 与 12 个前端生产文件恢复为拆分前的合并单文件实现（保留 `useResultDisplay.test.ts`、DNS 重定向防护、时区统一、迁移竞态修复与首页白屏修复），删除拆分新增的同包/同目录模块与 `docs/dev/refactor-plan.md`，并移除 `scripts/checks/fast.*` 的 >400 行拆分红线警告及相关文档与 pre-commit 引用。

### 文档

- 同步更新 `docs/guide/configuration.md`、`docs/reference/configuration-and-data.md` 与 `docs/dev/agent-log-observation.md`，补充 TCP 发包策略、`thresholds.max_tcp_jitter_ms` 字段说明与 `tcp_jitter_exceeded` 日志枚举。
- 同步更新 `docs/guide/configuration.md`、`docs/reference/configuration-and-data.md`，将调试日志路径修正为数据目录下的 `logs/cfip-log.txt`；`docs/dev/refactor-plan.md` 标注 §0.1 测试基线为 2026-11-21 审计快照。

## [2.3.1] - 2026-12-19

本版修复 iOS / Android 原生启动、常亮、本地化与分发兼容，重构自动运维设置页并修复三级金丝雀调度，完成全平台兼容性扫描修复并统一声明最低系统要求。

### 修复

- **重构金丝雀运维设置页并统一 3 级补货的托管平台范围**：后端 `internal/kernel/appcore/canary_ops_service.go` 新增 `canarySelectedProviderIDs` 统一去重勾选平台 ID；`scheduler_service.go` 的 3 级全量补货 DNS 回写改为仅在勾选平台非空时执行，并在 `PushDNSProviders` payload 传入 `provider_ids`，未勾选任何平台时跳过 DNS 回写并追加告警；`dns_provider_service.go` 的 `pushDNSProvidersContext` 按 `provider_ids` 过滤目标平台（未传该字段时保留原有 `onlyID` 行为）；`canary_ops_service_test.go` 新增 `TestCanaryLevel3DNSWriteFollowsSelectedProviders` 与 `TestCanaryLevel3SkipsDNSWriteWhenNoProviderSelected`，`scheduler_service_test.go` 的终止状态用例补充勾选平台夹具。前端新增 `packages/frontend/src/lib/config/canaryOpsPresets.ts`（轻量防掉线 / 均衡推荐 / 定时全量更新三个预设、自定义识别、间隔格式化与一句话策略摘要，附 `canaryOpsPresets.test.ts`）与 `components/settings/CanaryTimeListInput.vue`（每日时间 chips + 时间选择器 + 快捷建议）；重写 `SettingsCanaryOpsSection.vue`：总开关关闭时折叠全部参数、折叠态摘要胶囊显示预设与下次计划/告警、托管平台紧凑卡片与 CNAME 跳过提示、预设行与策略摘要、三级规则紧凑行与间隔快捷胶囊、每日时间改用 `CanaryTimeListInput`、运行状态卡片展示三级上次/下次时间与冷却/高峰期/观察中异常 IP/最近告警（排障详情与高级保护设置默认折叠，2 级最低速度显示实际生效门槛 `max(此值, 全局测速门槛)`，GitHub 未配置时置灰）、新增三级试跑按钮接入 `scheduler.run`；`SettingsAutomationDomain.vue` 将原「DNS自动推送」卡片更名为「手动测速后推送」并补充与自动运维的分工说明；`useScheduler.ts` 新增 `runningCanaryLevel` 与 `runCanaryLevel`（保存后调用 `runScheduler` 并刷新状态）；`types.ts` / `useSettingsSections.ts` 新增 `canaryProviderTags` 与 `sections.open`；`SettingsStorageDomain.vue` 新增任务保留天数输入；`settingsForm.ts` 默认关闭自动运维与 GitHub 自动导出；`snapshotApply.ts` 按 `canary_ops` 三级规则推导触发模式并在编辑中保留每日模式；同步更新 `settingsForm.test.ts`、`snapshotBuild.test.ts`、`snapshotApply.test.ts` 与 `SettingsDnsProvidersSection.browser.test.ts` 夹具。
- **修复自动运维「立即试跑」按钮级别参数不被后端识别**：`SettingsCanaryOpsSection.vue` 原先向 `scheduler.run` 发送 `canary_level1/2/3`，而 `scheduler.ResolveDueCanaryLevel` 仅识别 `level1/2/3` 或 `1/2/3`，导致点击任一按钮实际按到期级别回退执行；现改为发送 `level1/2/3` 并同步 `isRunningLevel` 与时间线 key，`useScheduler.test.ts` 新增 `runCanaryLevel` 断言。
- **修复自动运维早于计划触发时回退执行非到期级别**：`scheduler.ResolveDueCanaryLevel` 在三级 `level1/2/3_next_run_at` 均已计算且都未到期时返回空级别，`scheduler_service.go` 的 `RunScheduledProbe` 据此返回 `SCHEDULER_RUN_SKIPPED` 且不改写运行状态与下次计划（桌面 host 循环与 Android WorkManager 下一次唤醒会按新状态重新排期），避免手动试跑后残留的旧定时器提前触发时误跑默认级别；`scheduler_test.go` 新增 `TestResolveDueCanaryLevelIgnoresEarlyWakeWhenNextRunInFuture`，`scheduler_service_test.go` 新增 `TestServiceSchedulerRunSkipsEarlyWakeWhenNextRunInFuture`。
- **iOS 更新包支持一键交给 TrollStore 安装**：`apps/ios/App/App/CfstPlugin.swift` 的 `DownloadAndInstallUpdate` 在下载并校验 IPA 后检测 `apple-magnifier` 深链，已安装 TrollStore 时直接打开 `apple-magnifier://install?url=<本地路径>` 并将 `install_started` / `next_action` 置为已启动状态，未安装时回退到手动安装提示；`apps/ios/App/App/Info.plist` 新增 `LSApplicationQueriesSchemes` 声明 `apple-magnifier`；`scripts/checks/release-preflight.sh` 增加对应基线断言。
- **修复 iOS IPA 缺少代码签名段导致自签工具无法安装或重签**：`scripts/build/build-release.sh` 的 `build_ios()` 在 `ditto` 出 `Payload/App.app` 后、`zip` 打包前新增 `codesign --force --deep --sign -` ad-hoc 签名并用 `codesign --verify --deep --strict` 校验，使主二进制 Mach-O 携带 `LC_CODE_SIGNATURE`；打包后再解包 `Payload/App.app/App` 用 `otool -l` 断言该段存在，缺失则构建失败。`.github/workflows/release.yml` 的 iOS 校验步骤同步加入 `LC_CODE_SIGNATURE` 断言，并将 `Build iOS unsigned IPA` / `Verify iOS unsigned IPA` 更名为 ad-hoc 签名表述。`scripts/checks/release-preflight.sh` 增加 ad-hoc 签名命令、签名段断言与工作流断言的基线检查。SideStore / AltStore 报 `bundle ID "io.github.axuitomo.cfstgui" does not match the one specified by the source ("cfst-gui-ios-arm64.i")` 属于调用方把 IPA 文件名当成 `bundleIdentifier`，改用本地 IPA 导入即可绕过。
- **恢复 CodeQL 的 Java/Kotlin 扫描（Kotlin 2.5.0）**：`.github/workflows/codeql.yml` 的 `github/codeql-action/init` 增加 `tools: ${{ matrix.language == 'java-kotlin' && 'nightly' || '' }}`，仅 `java-kotlin` 使用 CodeQL 2.28 夜间版以支持 Kotlin 2.5.0，其余语言保持稳定通道；同步更新 `apps/android/build.gradle` 中关于 Kotlin 版本上限的注释。稳定版支持 Kotlin 2.5.0 后移除该覆盖。
- **修复 CI 回归（WebUI E2E 与安装器测试）及 CodeQL URL 子串告警**：`tests/ui-regression.spec.ts` 的「keeps an explicit theme…」用例在 `page.reload()` 后直接查找 `主题模式` 下拉框，但设置页每次进入都会自动收起分区、折叠分区不挂载表单，改为抽出 `openAppearance()` 并在两次进入设置页后调用；`apps/installer/installer_test.go` 的 `TestRenderUIFillsEveryPlaceholder` 固定 `CFST_INSTALLER_LANG=zh` 并补充英文文案断言，修复英文 runner 上按中文徽章文案断言必然失败的问题；`scripts/build/patch-android-gradle-warnings.mjs` 的 GCS 镜像幂等判断改用注入标记注释而非 URL 子串匹配，消除 `js/incomplete-url-substring-sanitization` 告警（`patch-android-gradle-warnings.test.mjs` 同步更新断言正则）。同时记录：CodeQL 夜间版仍只支持 Kotlin < 2.4.30，`java-kotlin` 任务继续失败，暂按现状保留。
- **修复 `semver` 传递依赖的 ReDoS 漏洞（CVE-2026-137201）**：`pnpm-workspace.yaml` 的 `overrides` 新增 `semver: ^7.8.6` 并重新生成 `pnpm-lock.yaml`，将 `@capacitor/cli` 传递引入的 `semver@7.8.5` 升级到修复版 `7.8.6`（范围解析性能修复）。替代并解决 Dependabot 告警 GHSA-rfgr-cjwv-66j6。
- **修复下载完整性头测试在 race 检测下偶发失败**：`internal/kernel/domain/probe/task/probe_strategy_test.go` 的 `TestDownloadHandlerAcceptsIntegrityHeaders` 将 `config.Timeout` 从 30ms 放宽到 250ms，避免范围探测在 race/慢 runner 上先超时导致 `speed = 0` 误报失败。
- **为 Windows CI 的 Go 运行时已知缺陷加定向重试**：Go 1.27.5 在 windows/amd64 上存在上游运行时缺陷（golang/go#81238，CL 828724 计划随 Go 1.27.6 修复），AMX 主机上会以 `fatal error: exception dispatched below goroutine stack bottom` 崩溃并连带 `unsafe.Slice: len out of range`。新增 `scripts/checks/windows-go-test.ps1`，仅对该已知签名重试一次、其他失败原样退出；`.github/workflows/quality.yml` 的 Windows「Run Go tests」与「Run Go tests with race detector」改为经该脚本调用。Go 升级到包含修复的版本后删除该脚本并恢复直接 `go test`。
- **增强 iOS 运行时与分发兼容性**：`apps/ios/App/App/CapacitorView.swift` 的 `CfstBridgeViewController` 覆写 `instanceDescriptor()`，当 `Bundle.main` 找不到 `public`（如 LiveContainer 等以 `dlopen` 加载 App 二进制的容器将主 bundle 指向宿主）时改按本类所在 bundle 解析 `public` 与 `capacitor.config.json`，避免 Capacitor `fatalLoadError()` 直接 `exit(1)`。新增 `scripts/build/generate-ios-source.mjs`（附 `generate-ios-source.test.mjs`）在 `build_ios()` 打包后生成 AltStore / SideStore Source JSON `build/artifacts/release/ios/cfst-gui-ios-source.json`，固定正确的 `bundleIdentifier`（`io.github.axuitomo.cfstgui`）、`downloadURL` 与 `size`；`.github/workflows/release.yml` 校验、上传并发布该 JSON，`scripts/checks/release-preflight.sh` 增加对应基线断言。
- **修复 iOS 原生桥接的四处兼容性细节**：`apps/ios/App/App/CfstPlugin.swift` 注册并实现 `SetLanguage`（按 `locale` 更新 `localizedText` 语言，带锁保护），让前端启动与切换语言时 iOS 原生提示文案跟随应用内语言；`OpenPath` / `OpenLogDirectory` 移除在缺少 `LSApplicationQueriesSchemes` 声明时必然返回 false 的 `canOpenURL("shareddocuments://")` 守卫，改为直接 `UIApplication.shared.open`，并在打开日志目录时实际跳转「文件」应用；`appVersion()` 优先读取 `Bundle(for: CfstPlugin.self)` 的 `CFBundleShortVersionString`，在非主 bundle 容器下不再误读宿主版本号；更新下载完成提示由「未签名 IPA」更正为「ad-hoc 签名 IPA」。
- **修复 iOS 文件导出、更新下载与移动端默认并发细节**：`apps/ios/App/App/CfstPlugin.swift` 的 `downloadFile` 改为在 `URLSession.downloadTask` 完成回调内立即移动临时文件到目标路径，避免回调返回后系统清理临时文件导致更新包丢失；导出目录书签改用 `.withoutUI` 解析并在 `stale` 时刷新保存；`OpenPath` 打开目录时若目标位于应用 `Documents` 内则直接定位该子目录（如 `Exports` / `Updates`），否则回退到 `Documents` 根目录。`internal/kernel/domain/probe/task/tcping.go` 的 `defaultRoutinesForPlatform` 将 iOS 与 Android 一并限制为默认 `64` 并发（`routines_default_test.go` 同步补充 iOS 用例），`internal/kernel/domain/probe/probecore/config_snapshot.go` 注释与 `docs/guide/configuration.md` 的 `concurrency.stage1` 默认值/参考区间同步补充 iOS。
- **修复调试日志轮转竞态与敏感信息脱敏遗漏**：`internal/kernel/infra/utils/debug_logger.go` 的 `Event` 不再为每次超限事件启动 goroutine 调用 `Rotate`，改为持锁同步 `rotateLocked`，避免并发轮转风暴、重复轮转新文件和日志丢失；`Rotate` 失败时重新打开旧日志文件继续写入；`SetRotationConfig` 对未设置的 `MaxFileSize`/`MaxFileCount`/`FlushInterval`/`BufferSize` 补齐默认值，避免 `time.NewTicker(0)` panic。`debuglog.go` 的 `RedactSensitiveText` 补充 Basic Authorization、URL 查询参数（`token`/`api_key`/`api_secret` 等）与 JSON 敏感字段脱敏，`isSensitiveDebugKey` 按去下划线键名识别 camelCase/snake_case 密钥字段；`internal/kernel/appcore/diagnostic_service.go` 的 `redactDiagnosticConfigSnapshot` 同步清理 `apiToken`/`apiSecret`/`apiKey`、`dnsProviders` 及 `dingtalkSecret`/`wecomSecret`/`dingtalkUrl`/`wecomUrls` 等字段；补充 `debuglog_test.go` 与 `diagnostic_service_test.go` 回归用例。
- **修复数据目录健康检查并发误报与 WebUI 输出文件越界**：`internal/adapters/host/storage.go` 拆分 `resolveStorageStateWithProbe`，`storageRoot()` 只读解析不再反复创建/删除 `.cfst-gui-write-test`，显式健康检查改用唯一临时文件并串行化存储状态迁移；`apps/android/bridge/mobileapi/storage.go` 同步改为唯一临时文件；`internal/adapters/webui/command_paths.go` 的 `validateWebUIConfigSnapshot` 对 `probe.output_file`/`outputFile` 的裸文件名按允许的导出根目录解析校验，并拒绝 `.`/`..`，防止相对进程 CWD 越界写入；新增 `storage_test.go` 与 `command_paths_test.go` 用例。
- **修复前端弹窗队列、合并保存反馈与定时时间保存顺序**：`packages/frontend/src/composables/useAppDialog.ts` 为 `PendingDialog` 增加 `defaultValue` 并在队列出队时用它初始化 `inputValue`，`placeholder` 不再被默认值覆盖（`useAppDialog.test.ts` 补充队列用例）；`useConfigPersistence.ts` 合并并发保存时按调用方合并 `silent*`/`redirectOnMaskedToken` 选项，使手动保存加入静默自动保存时仍能提示成功/失败（`useConfigPersistence.test.ts` 补充两条用例）；`useScheduler.ts` 将 `flushDraftSave()` 移到每日时间校验通过之后，非法时间不再把空时间草稿写入（`useScheduler.test.ts` 增加断言）。
- **修复 Android 检查脚本基线、Windows 工具探测、发布资产校验与静默安装器错误路径**：`scripts/checks/android-doctor.sh` 对齐 AGP `9.5.3`、KGP `2.5.0`、Gradle `9.9.3` 基线，`SchedulerWorker` 的 `setForegroundAsync` 断言改为反向检查，并在 Windows 上兼容 `sdkmanager.bat`/`adb.exe`/`zipalign.exe`/`llvm-readelf.exe`/`llvm-readobj.exe`；`scripts/checks/check-android-device-smoke.sh` 回退查找 `adb.exe`；`scripts/checks/artifact-inspect.sh` 将 macOS 两个 `.app.zip`、iOS `.ipa` 与 `cfst-gui-ios-source.json` 纳入必需资产并把 `ios/` 加入清单本地校验目录；`.github/workflows/android-release-resubmit.yml` 重新生成清单前下载 Windows/macOS/iOS 全部必需资产；`apps/installer/main.go` 在 `/S`、`/silent`、`--silent` 下参数错误直接输出 stderr 并以非零退出，不再弹出阻塞 `MessageBoxW`（`installer_test.go` 增加解析用例）。
- **修复全平台兼容性扫描发现的问题（P1/P2/P3）**：`scripts/lib/common.sh` 新增 `cfst_require_bash4`、`cfst_version_ge`、`cfst_file_size_bytes`、`cfst_format_bytes` 与 `cfst_run_with_timeout`（`timeout` → `gtimeout` → 直接执行），`scripts/checks/*.sh`、`scripts/dev/*.sh`、`scripts/build/bundle-report.sh` 等移除 GNU 工具依赖并显式检查 bash 4，`scripts/build/build-release.sh` 与 `scripts/build/build-android-mobile.sh` 的 gomobile 超时改用共享 helper；`build-release.sh` 新增 `resolve_linux_ca_cert_bundle` / `resolve_linux_ca_cert_copyright` 支持 `CFST_CA_CERT_BUNDLE`、`SSL_CERT_FILE` 与多路径回退，非 Linux 主机默认跳过 Linux 产物并告警，`write_manifest` 增加 `CFST_MANIFEST_INCLUDE_LINUX`（默认 1），`.github/workflows/release.yml` 的 manifest 步骤设为 `0`，`scripts/checks/release-preflight.sh` 增加对应断言并在 `docs/guide/deployment.md` 补充说明；iOS 最低版本统一抬到 16.4（`common.sh`、`apps/ios/App/App.xcodeproj/project.pbxproj`、`scripts/build/generate-ios-source.mjs`、`release-preflight.sh`、文档），新增 `apps/ios/App/App/en.lproj/InfoPlist.strings` 与 `zh-Hans.lproj/InfoPlist.strings` 并在 pbxproj 注册、`Info.plist` 默认值改为英文；Android `packages/frontend/capacitor.config.ts` 设置 `minWebViewVersion: 111`，新增 `AndroidWebViewSupport.kt`（附 `AndroidWebViewSupportTest.kt`），`MainActivity.kt` 在 WebView 版本不满足时显示原生升级提示，`AndroidLocalization.kt` / `SchedulerWorker.kt` 清理注释与重复初始化；新增 `scripts/run-script.mjs`（附 `scripts/run-script.test.mjs`）统一 `gate`/`check:gate`/`check:fast`/`check:tests`/`lint`/`ensure-dir`/`go-test`/`pgo` 分发，`package.json` 与 `Taskfile.yml` 移除 `pwsh` 硬编码；`packages/frontend/src/composables/probeTaskLaunch.ts` 的 `copyAddress` 改用 `packages/frontend/src/lib/app/clipboard.ts` 回退并新增 `clipboard.test.ts`；`internal/adapters/host/update_install.go` 的 macOS 替换改为 `ditto` 到 staging + backup + 失败回滚脚本，`ensureWritableTarget` 改为检查父目录，`update_test.go` 新增断言；`internal/adapters/webui/command_paths.go` 的裸文件名判定改用 `filepath.VolumeName` + `/\` 并新增 Unix 冒号测试，`internal/kernel/infra/i18n/locale_unix.go` 补充 iOS locale 同步注释；工程卫生方面补齐 `.gitattributes` 二进制规则、为 3 个 `.ps1` 补 UTF-8 BOM、更新 `apps/installer/install_windows.go` 包注释、归一若干文件行尾、为 shebang 脚本补可执行位，并同步更新 `docs/dev/commands.md` 与 `docs/dev/agent-workflow-validation.md`。
- **修复 iOS / Android 原生启动体验与桌面端本地化**：`apps/ios/App/App/CapacitorView.swift` 的 `CfstBridgeViewController` 覆写 `router()` 将空路径归一化为 `/`，修复 `gomobile` 初始化切换工作目录后 `capacitor://localhost` 初始请求无法命中 `public/index.html` 导致的启动白屏；`CfstPlugin.swift` 与 `CapacitorView.swift` 补齐任务期间 `SetIdleTimerDisabled`、中英双语文案、导出/日志目录契约、主题与安全区变量重注入，并替换深色启动闪白资源；Android 替换 15 张启动图、在页面导航完成后重注入 `--cfst-native-safe-*` 安全区变量、为 `ProbeForegroundService` 增加带超时释放的 `PARTIAL_WAKE_LOCK`，新增 `AndroidLocalization.kt` / `AndroidNotificationChannels.kt` 统一 Kotlin 原生层与通知渠道双语；`internal/adapters/desktop/gui.go` 显式设置 Wails 主窗口浅色 `BackgroundColour`，`apps/installer` 新增 `i18n_windows.go` 按系统 UI 语言或 `CFST_INSTALLER_LANG=zh|en` 切换中英双语；`useSettingsSections.ts` 与 `SourcesView.vue` 移除设置分区与输入组面板展开状态的持久化，每次进入输入源页或系统配置页自动收起并清理旧键。

### 文档

- **全平台最低系统要求统一声明并在发布时强制校验**：`scripts/lib/common.sh` 新增 `CFST_MIN_*` 各平台最低版本常量，`scripts/build/build-release.sh` 在 `cfst-gui-update-manifest.json` 每个资产写入 `min_os_version` 并用常量驱动 gomobile `-iosversion`；`scripts/build/version-bump.sh` 的发布说明模板新增 `## 最低系统要求` 小节；`.github/workflows/release.yml` 与 `scripts/checks/release-preflight.sh` 要求发布说明必须包含该小节与 Windows / macOS / Linux / Android / iOS 全部平台；`internal/kernel/domain/updatecore/update.go` 的 `ManifestAsset` 增加 `MinOSVersion` 字段；`README.md`、`README.en.md`、`docs/guide/deployment.md`、`docs/guide/介绍产品.md` 与 `docs/release-notes/` 同步补全全平台最低版本表与 iOS TrollStore 说明。
- **明确 iOS 产物为 ad-hoc 签名并说明 LiveContainer 不受支持**：`docs/guide/deployment.md` 的 iOS 小节标题改为「iOS 构建（ad-hoc 签名 IPA）」，补充分步签名与 `LC_CODE_SIGNATURE` 断言说明、真机仍需个人/免费 7 天/企业证书重签、SideStore 本地导入路径，以及 LiveContainer 因 `gomobile` 静态 Go 运行时与 `MH_EXECUTE → MH_DYLIB` + `dlopen()` 共进程模型冲突而不予支持的结论；`README.md`、`docs/guide/docker-env.md`、`docs/reference/external-interfaces.md`、`docs/reference/limits-and-code-location.md` 同步将「未签名 IPA」表述改为 ad-hoc 签名。
- **补充 iOS 官方 Source 与运行时回退说明**：`docs/guide/deployment.md` 的 iOS 小节新增官方 AltStore / SideStore Source 地址（`https://github.com/axuitomo/CFST-GUI/releases/latest/download/cfst-gui-ios-source.json`）与 `CapacitorView.swift` 资源回退说明；`README.md`、`README.en.md`、`docs/reference/external-interfaces.md`、`docs/reference/limits-and-code-location.md` 同步登记 `cfst-gui-ios-source.json` 并把英文文档中的「unsigned iOS」表述更正为 ad-hoc 签名。

## [2.3.0] - 2026-12-13

本版新增全端中英双语国际化、macOS（`darwin-amd64` / `darwin-arm64`）与 iOS（未签名 `.ipa`）发布构建、设置「关于」页面与结果「复制选项」弹窗，全面修复金丝雀运维全链路隐患及 MCIS / 下载并发稳健性，同步完成 GitHub Actions 安全加固、CodeQL / Dependabot 漏洞修复与 Android / 前端工具链对齐升级。

### 新增

- **全端中英双语国际化（i18n）与系统语言自动检测**：Go 后端新增 `internal/kernel/infra/i18n`（覆盖 `appcore`、`domain`、`desktop`/`webui`/`host` 适配器与 `mobileapi` 桥接响应/事件/日志），前端新增 `packages/frontend/src/lib/i18n` 并在「常规设置」提供语言切换（支持跟随系统自动识别、即时生效与 `tests/i18n-locale.spec.ts` 验证）。
- **macOS 与 iOS（未签名 IPA）跨端构建与发布流水线**：新增 `apps/ios` Capacitor iOS 工程与 `CfstPlugin.swift` 原生桥接、`build/darwin/icons.icns` 与 `scripts/build/templates/darwin/Info.plist`，在 `scripts/build/build-release.sh`、`updatecore` 与 `.github/workflows/release.yml` 集成 `darwin-amd64` / `darwin-arm64`（支持签名公证与 ad-hoc 回退）及 `ios-arm64` 未签名 `.ipa` 产物构建与发布清单生成。
- **设置「关于」页面与结果「复制选项」弹窗**：新增 `SettingsAboutDomain.vue` 与 `aboutMetadata.ts`（展示应用版本、当前平台、构建技术栈摘要、社区入口以及 `LICENSE` / `THIRD-PARTY-NOTICES.md` 关键词检索查看）；`ResultsView.vue` 与 `lib/results/copy.ts` 新增「复制选项」弹窗，支持自定义复制格式与端口/COLO 组合复制。
- **结果页「列表显示」列开关与 DNS `域名来源` 追踪**：`ResultToolbar.vue` 新增可折叠的「列表显示」弹窗（`ResultColumnsMenu.vue` 与 `lib/results/columns.ts`，通过 `localStorage` 持久化 9 项字段显隐，`域名来源` 默认隐藏、其余 8 项默认显示）；`sourceparse`、`probecore` 与 `appcore` 仅对通过 DNS 解析得到的 IP 透传并持久化 `source_domain`（平铺 IP 热路径保持零额外分配），开启后桌面端于 `IP 地址` 左侧展示「域名来源」列、移动端于卡片 `TPE` 左侧展示来源域名。

### 安全

- **修复 CodeQL 分配大小溢出与 URL 子串匹配告警**：`internal/kernel/domain/probe/probecore/probe_config.go`（`normalizeFileTestURLList`）与 `internal/kernel/domain/probe/task/download_helpers.go`（`buildEngineDownloadURLList`）改用无加法运算的 `max(len(rawURLs), ...)` 初始化容量，消除 `go/allocation-size-overflow`；`packages/frontend/src/lib/sources/names.ts` 新增 `isHostOrSubdomain` 精确域名后缀判定，替代 `wetest.vip` / `uouin.com` 的宽松 `endsWith` 子串匹配，修复 `js/incomplete-url-substring-sanitization` 并补充 `names.test.ts` 回归用例。
- **GitHub Actions 工作流安全加固与审计门禁接入**：全量工作流（`.github/workflows/{android-release-resubmit,codeql,container,quality,release,security-audit,upload-results-template}.yml`）为 `actions/checkout` 添加 `persist-credentials: false`，将 `container.yml` 与 `release.yml` 的写权限收窄到对应 job，并通过 `env:` 传递 `${{ ... }}` 变量消除模板注入风险；新增 `.github/zizmor.yml`、`pnpm lint:actions` 与 `.github/actions/quality-gate/action.yml` / `scripts/checks/lint.{ps1,sh}` 的 `zizmor` 安全审计步骤。
- **Dependabot `minimatch` 与三端依赖升级**：`pnpm-workspace.yaml` 与 `pnpm-lock.yaml` 将 `minimatch` 覆盖升至 `^11.0.11`（修复 `GHSA-3924-r96c-gp9w` / `CVE-2026-141514`），同步升级 `brace-expansion`、`glob`、`tar` 等前端传递依赖及 Go 侧 `quic-go`、`modernc.org/sqlite`、`golang.org/x/crypto`、`golang.org/x/mobile` 等依赖，并刷新 `THIRD-PARTY-NOTICES.md` 与 `scripts/build/licenses/android-release-runtime.json`。

### 修复

- **修复输入源静默自动保存后状态停留在「保存中…」及 WebUI E2E 回归**：`packages/frontend/src/composables/useSourceAutoSave.ts` 新增 `markSaved` / `markError` 回调并由 `packages/frontend/src/App.vue` 接入，当 `updateActiveSourceProfileQuietly` 已完成保存并同步基线而跳过冗余 `config.save` 时正确推进保存状态（补充 `useSourceAutoSave.test.ts` 单测）；同步更新 `tests/sources-workflow.spec.ts` 中空输入组并发竞态与保存状态流转用例拦截 `source_profiles.update_current`，修复 `WebUI smoke test` 失败。
- **修复金丝雀运维全链路隐患与 MCIS / 下载并发稳健性**：`internal/kernel/appcore/canary_ops_service.go` 拆分 DNS 读写与探测超时上下文、新增 `acquireCanaryProbeLock` 防止金丝雀与主探测互斥撞车、按巡检级别独立更新 `lastRun` 与状态重臂、修复 DNS 读取全失败与 2 级失败状态判定并动态计算 2 级超时；`internal/kernel/domain/probe/mcis/engine/engine.go` 补齐暂停等待、非零默认随机种子、`worker` panic 恢复与完成计数；`internal/kernel/domain/probe/task/download_helpers.go` 与 `download_workers.go` 修复主备测速地址去重顺序并在分片 worker 内增加 panic 恢复。
- **修复 iOS / Android 原生桥接与发布预检基线**：`apps/android/bridge/mobileapi/service.go` 将 `Init` 重命名为 `Initialize`（同步更新 `CfstPlugin.swift` / `CfstPlugin.kt` / `CfstRuntime.kt`）避免 Objective-C `init:` ARC 编译冲突，`apps/ios/App/App.xcodeproj/project.pbxproj` 链接 `-lresolv` 修复 `gomobile` 静态库符号缺失；对齐 `.github/workflows/release.yml` 的 `gomobile` 版本，在 `.github/workflows/codeql.yml` 与 `apps/android/build.gradle` 标注 CodeQL Kotlin 上限，并同步 `scripts/checks/release-preflight.sh` 的 Android/Capacitor 版本断言。
- **优化前端结果页、导出目录占位符及设置交互**：`packages/frontend/src/views/ResultsView.vue` 将桌面端「阶段状态」列精简为「地区」列与状态指示点，重构移动端结果卡片为紧凑操作图标按钮与四格指标布局（同步更新 `tests/__aria__/desktop-results.aria.yml`）；`packages/frontend/src/components/settings/SettingsAutomationDomain.vue` 为导出目录输入框补充 `exportTargetPlaceholder` 占位提示；`SettingsDnsProvidersSection.vue`、`SettingsNotifyDomain.vue`、`SettingsProbeDownloadURLs.vue`、`SettingsCanaryOpsSection.vue`、`SourceGroupControls.vue` 与 `useAndroidSelectPicker.ts` 同步优化表单校验与标签定位。
- **修复 iOS 启动白屏**：移除 `apps/ios/App/App/AppDelegate.swift` 中的 `application(_:configurationForConnecting:options:)` 重写，避免空的 `SceneDelegate` 取代 SwiftUI 的窗口场景代理，交回 SwiftUI 管理窗口生命周期；URL 与通用链接仍由 `App.swift` 的 `.onOpenURL` / `.onContinueUserActivity` 路由到 `SceneDelegateProxy.shared`。
- **修复 iOS 启动白屏根因（gomobile 改动工作目录触发 Capacitor Router 空路径缺陷）**：`apps/ios/App/App/CapacitorView.swift` 在 `CfstBridgeViewController` 覆写 `router()` 返回 `CfstRouter`，在调用 `URL(fileURLWithPath:)` 前把空路径归一化为 `/`，修复 `gomobile` iOS 静态库初始化把进程工作目录切到 `App.app` 后，`CapacitorRouter` 对初始 `capacitor://localhost` 空路径请求误返回 `public` 目录、无法命中 `public/index.html` 导致启动白屏的问题。
- **补齐 iOS 原生主题、安全区与移动端布局适配**：`apps/ios/App/App/CapacitorView.swift` 新增 `CfstSurfaceThemeStore` 持久化主题并同步状态栏样式、原生底色与 `WKWebView` 滚动行为（关闭内容内边距自动调整与回弹，注入 `--cfst-native-safe-*` 变量），`App.swift` 通过 `.preferredColorScheme` 驱动 SwiftUI 外观，`CfstPlugin.swift` 更新主题后刷新状态栏；`packages/frontend/src/styles.css`、`components/layout/MobileShell.vue`、`components/ui/ToastStack.vue` 补全左右安全区与 iOS 输入框 16px 字号（防止 WKWebView 自动放大）、`-webkit-overflow-scrolling`/点击高亮与键盘弹出布局规则，补充 `-apple-system` 字体与半透明表面色回退；`views/ResultsView.vue` 移动端滚动区改用 `68dvh` 并限制滚动链，`components/settings/SettingsProbeDownloadURLs.vue` 拖拽排序补充 pointer capture 防止触屏丢失指针。
- **将原生适配器由 Android 专用泛化为 Android / iOS 共用**：`packages/frontend/src/lib/adapters/android/{adapter,plugin}.ts` 重命名为 `adapters/native/`，`androidAdapter` / `PlatformAdapter.android` / `AndroidPlatformCapabilities` 更名为 `nativeAdapter` / `native` / `NativePlatformCapabilities`，移除 `isAndroidNativePlatform` / `isIOSNativePlatform`，`setAndroidSurfaceTheme` 更名为 `setNativeSurfaceTheme`（同步 `bridge.ts`、`lib/client/api/android.ts`、`lib/app/surfaceTheme.ts` 与相关测试，以及 `scripts/checks/frontend-architecture.mjs` 与 `docs/dev/{architecture-constraints,bridge-trace-ddd-design}.md`）；`useAndroidSelectPicker.ts`、`useAppUpdate.ts`、`App.vue` 接入 `isIOSApp`，iOS 下标记 `data-cfst-ios` / `data-cfst-ios-keyboard` 复用底部选择抽屉与软键盘视口跟踪，仅 Android 安装返回拦截桥，`uninstallAndroidViewportTracking` 始终清理残留平台标记，移除 `index.html` 与 `main.ts` 中原先提前写入的 `cfstAndroid` 标记（补充 `useAndroidSelectPicker.browser.test.ts` 用例）。
- **提升追踪并发上限至 100 并统一前后端归一化**：`packages/frontend/src/lib/bridge/config/snapshot.ts`、`lib/config/{settingsForm,snapshotApply,snapshotBuild}.ts` 与 `components/settings/SettingsProbeStage2.vue` 将阶段 2 追踪并发上限由 30 调整为 100、默认 6，并补充 `lib/bridge/config.test.ts` 边界用例；同步更新 `docs/guide/configuration.md`、`docs/reference/{capabilities-and-flows,configuration-and-data}.md`。
- **改进 DNSHE 子域名选择交互并在设置页自动读取**：`packages/frontend/src/components/settings/SettingsDnsProvidersSection.vue` 以 `UiPopover` 浮层 combobox 替换原生 `datalist`，支持按关键字筛选、上下键/回车/Escape 键盘操作与 ARIA 属性，并在卡片折叠、移除或卸载时关闭浮层；`composables/useDnsRecords.ts` 在进入设置页时自动为已填写凭据的启用 DNSHE 提供商拉取子域名并跳过缺凭据项（补充 `useDnsRecords.test.ts` 与新增 `SettingsDnsProvidersSection.browser.test.ts`）。
- **修复 iOS 任务期间自动锁屏与进度刷新节流缺失**：`apps/ios/App/App/CfstPlugin.swift` 新增 `SetIdleTimerDisabled` 插件方法，通过 `UIApplication.shared.isIdleTimerDisabled` 在任务运行时保持屏幕常亮；`packages/frontend/src/lib/adapters/{types.ts,native/plugin.ts,native/adapter.ts}`、`lib/client/api/android.ts` 与 `lib/bridge.ts` 暴露 `setNativeIdleTimerDisabled`，`App.vue` 监听 `task.active` 与 `isIOSApp` 并在卸载时复位；`composables/useAppTrace.ts` 将进度刷新节流扩展到 iOS（`AppTraceDeps` 新增可选 `isIOSApp`，`App.vue` 传入），并补充 `useAppTrace.test.ts` 的 iOS 节流用例。
- **统一 iOS 导出 / 日志目录契约与平台文案**：`apps/ios/App/App/CfstPlugin.swift` 为 `OpenLogDirectory` 补充 `path` / `directory` 字段，在 `handleExportCommand` 中捕获写入失败并返回 `EXPORT_WRITE_FAILED`，同时在 `tryCopyToSavedExportBookmark` 返回值中保留复制到所选目录的结果与失败原因（成功回填 `target_uri` / `saved_to_target`，失败追加告警与消息提示）并规范化导出文件名；`packages/frontend/src/composables/useFileExport.ts` 与 `components/settings/SettingsAutomationDomain.vue` 按 Android / iOS 区分 SAF 与普通导出目录提示。
- **修复 iOS 深色启动闪白、默认 Capacitor 启动图与安全区注入时机**：`apps/ios/App/App/Base.lproj/LaunchScreen.storyboard` 改为居中 CFST 圆角图标并接入自适应 `LaunchBackground` 颜色资源（新增 `Assets.xcassets/LaunchBackground.colorset`，浅色 `#F8FAFC` / 深色 `#0F172A` 对齐原生窗口底色），替换 `Splash.imageset` 的 2732 白底 Capacitor logo 为 112/224/336 应用图标；`apps/ios/App/App/CapacitorView.swift` 监听 `WKWebView.isLoading`，在导航完成后清空安全区缓存并重新注入 `--cfst-native-safe-*`，同时跳过加载中与 `about:` 文档。
- **修复 iOS SPM 依赖路径与原生硬编码 Android / 中文文案**：`apps/ios/App/CapApp-SPM/Package.swift` 将失效的 `../../../node_modules/@capacitor/ios` 改为 Capacitor CLI 生成的 `symlinks/capacitor-ios`；`apps/android/bridge/mobileapi/service.go` 初始化响应文案改为平台中性的「移动端 API 已初始化。」；`apps/ios/App/App/CfstPlugin.swift` 按系统首选语言输出中英双语文案，覆盖全部命令响应、错误描述与导出告警。
- **修复 Android 启动图深色闪白与安全区变量重注入时机**：`apps/android/app/src/main/res` 移除 15 张白底 Capacitor `splash.png`，新增按密度生成的 CFST 圆角图标 `drawable-*/splash_icon.png` 与自适应 `drawable/splash.xml` / `drawable/splash_dark.xml`，并将 `values/styles.xml`、`values-night/styles.xml`、`values-night-v29/styles.xml` 的启动背景与 `windowSplashScreenAnimatedIcon` 指向品牌底色与图标；`MainActivity.kt` 为 `WebViewListener` 补充 `onPageStarted` / `onPageCommitVisible` / `onPageLoaded` 与错误回调，在导航完成后重新注入 `--cfst-native-safe-*` 变量并跳过 `about:`/`data:`/`javascript:` 页面。
- **补齐 Android 任务常亮 / WakeLock、原生层中英双语与 Gradle 依赖路径稳定性**：`MainActivity.kt` 与 `CfstPlugin.kt` 新增 `SetIdleTimerDisabled` 与 `FLAG_KEEP_SCREEN_ON` 控制，`ProbeForegroundService.kt` 在探测任务前台化后持有带 6 小时超时的 `PARTIAL_WAKE_LOCK` 并在结束/销毁/异常路径释放；新增 `AndroidLocalization.kt` / `AndroidNotificationChannels.kt` 并将 Android Kotlin 原生层全部用户可见文案与通知渠道改为随前端语言同步的中英双语（`SetLanguage`，未同步前默认中文）；`apps/android/settings.gradle` 将 `:capacitor-android` 的项目目录优先重定向到稳定的 `node_modules/@capacitor/android/capacitor` 路径；前端 `lib/adapters/{types.ts,native/plugin.ts,native/adapter.ts}`、`lib/client/api/android.ts`、`lib/bridge.ts` 与 `App.vue` 接入语言同步及 Android 常亮监听。
- **修复桌面端窗口首帧底色与 Windows 安装器中文本地化**：`internal/adapters/desktop/gui.go` 为 Wails 主窗口显式设置 `BackgroundColour` 为浅色主题底色 `#F8FAFC`，避免 WebView2 首帧前显示默认黑色/透明背景；`apps/installer` 新增 `i18n_windows.go` 按 Windows 系统 UI 语言（支持 `CFST_INSTALLER_LANG=zh|en` 覆盖）选择中英双语，`embed.go` 与 `ui/index.html` / `ui/installer.js` 注入并应用 `{{T_*}}` / `window.__CFST_I18N__` 文案，`main.go`、`install_windows.go`、`safety_windows.go`、`app_running_windows.go`、`folder_windows.go`、`precheck_windows.go`、`shortcut_windows.go` 的全部错误、进度、对话框与提示双语文案化。
- **统一输入源页与系统配置页的面板自动收起行为**：`packages/frontend/src/components/settings/useSettingsSections.ts` 移除设置分区展开状态对 `localStorage` 的读取与写入并在每次进入设置页时清理旧版 `cfst.settings.expandedSections.v1` 记录，设置页所有分区（含「在线更新」）默认收起；`packages/frontend/src/views/SourcesView.vue` 移除输入组设置面板 `cfst-source-group-expanded` 的持久化并在进入输入源页时清理旧键，使输入组管理与输入组设置在每次进入输入源页时自动关闭（新增 `useSettingsSections.test.ts` 覆盖）；该行为全平台一致且仅作用于输入源页与系统配置页。

### 变更

- **Android 与工程化工具链对齐升级**：
  - Android 工程同步升级至 Capacitor `9.1.1`、Cordova Android `15.1.0`、AGP `9.5.3`、Gradle `9.9.3`、KGP `2.5.0`、`androidx.core` `1.19.1`、`detekt` `2.0.0-alpha.7`、`ktlint` 插件 `15.0.0` 与 `gomobile` `v0.0.0-20261202152028-1141fba19917`；引入 `ktfmt`（`0.28.0`）与 `ktlintTestSourceSetCheck` 格式化 `apps/android/app/src/{main,test}` Kotlin 源码并更新 detekt baseline，移除不再使用的 `capacitor-cordova-android-plugins` 模块引用。
  - 前端样式与文档检查精简统一：以 `packages/frontend/src/styles.css` 原生 `@theme` 替代已删除的 `tailwind.config.cjs`；移除 `stylelint`（`.stylelintrc.json`）与 `markdownlint-cli2`（`.markdownlint-cli2.jsonc`），改用 `rumdl`（`.rumdl.toml`）检查 Markdown；升级 Vite `8.4.1`、Vue `3.6.0-rc.17`、Playwright `1.65.2`、`oxlint` `1.97.0`、`oxfmt` `0.82.0` 与 `golangci-lint` `v2.15.0`。
  - 跨平台检查与本地开发环境脚本统一：新增 `scripts/checks/format-check.mjs`、`scripts/checks/frontend-boundary.mjs`、`lefthook.yml`（`pnpm hooks:install`）与 `mise.toml`，并更新 `.githooks/pre-commit` 与 `scripts/checks/{doctor.sh,format-check.*,frontend-boundary.*,gate.ps1,lint.*}`、`scripts/dev/{bootstrap.sh,format.sh}`。
- **全量文档审计与基线同步**：更新 `README.md`、`README.en.md`、`docs/dev/{agent-workflow-validation,architecture-constraints,browser-tests,commands}.md`、`docs/guide/deployment.md` 与 `docs/mobile/{android-debug,android-mobile}.md`，同步 Wails 徽标版本（`v3.2.0-nightly.20261205`）、`gomobile` 版本、Android/前端工具链基线，移除 Stylelint 过时说明并补充 `rumdl`、`zizmor`、`ktfmt`、`lefthook`、`mise.toml` 验证入口。
- **新增英文版新手引导文档**：新增 `docs/guide/CFST-GUI入门教程.en.md`、`docs/guide/quick-start.en.md`、`docs/guide/介绍产品.en.md` 与 `docs/index.en.md`，四篇中文文档及 `docs/index.md` 顶部加入中英切换链接，`README.en.md` 的入门与文档目录改指向对应英文版。

## [2.2.8] - 2026-12-07

本版默认开启完整四阶段下载测速与多测速地址 429 自动轮换，增强 HTML 输入源提取与名称自动同步能力，并将默认主题模式调整为随本地时间切换，同时全面修复桌面端、WebUI 与 Android 端「跟随系统」主题同步、首帧防闪屏与下拉选择自动保存问题。

### 新增

- **多测速地址管理与 429 自动轮换**：新增 `probe.download_urls`（默认内置 `https://speed.cloudflare.com/__down?bytes=99999999` 与备用 `https://st.net24.de5.net/512m`）与 `probe.download_url_rotation_on_429`（默认开启）；第三阶段遇到 HTTP 429 限流时并发安全地轮换至下一个备用地址并立即重测当前 IP（不消耗同地址重试次数），前端设置页新增 `SettingsProbeDownloadURLs` 组件支持增删、快捷设为主地址与拖拽排序，任务看板与实时测速详情展示当前测速地址（`probe.url_rotated`、`probe.progress`、`probe.speed` 透传 `url`）。
- **HTML 输入源网页提取**：`sourceparse.Parse` 支持识别 HTML 网页响应，自动跳过 `<script>`、`<style>`、`<head>` 与静态资源链接，仅提取正文表格/文本中的 IP/CIDR/端口候选并给出告警提示。
- **输入源名称自动识别扩充与联动同步**：扩充内置优选域名/IP/网站映射规则，`useSources` 与 `SourcesView` 在输入源 URL 变更时实时同步自动识别名称，同时保留用户手动编辑过的名称。

### 变更

- **默认探测策略改为完整模式**：`probecore.DefaultConfigSnapshot` 与前端默认设置将 `probe.strategy` 调整为 `full`（`disable_download: false`），默认执行包含下载测速的四阶段流程。
- **默认主题模式调整为随本地时间切换**：`ui.theme_mode` 默认值由 `auto_system_time` 改为 `auto_time`（默认按 UTC+8 的 `07:00`–`19:00` 浅色/其余时段深色窗口切换），并同步更新配置文档、Android `AndroidSurfaceTheme` 默认跟随策略与前后端默认快照。
- **文档与依赖更新**：将 Wails 升级至 `v3.2.0-nightly.20261205`（同步 Go 模块、`@wailsio/runtime`、CI 工作流与 `THIRD-PARTY-NOTICES.md`），在 `README.md`、`README.en.md` 添加 GitHub Release 徽标并更新新手引导与默认策略说明，更新 `docs/guide/configuration.md` 字段默认值，并在 `pnpm-workspace.yaml` 将 `minimatch` 覆盖版本升级至 `^11.0.10`。

### 修复

- **全端「跟随系统」主题同步与首帧闪烁修复**：桌面端（Wails）通过 `System.IsDarkMode()` 与 `common:ThemeChanged` 事件直连原生系统深浅色；Android 端通过 `MainActivity`、`CfstPlugin`（`GetSystemTheme` / `system:theme_changed`）、`DayNight` 主题与 `AndroidSurfaceTheme.followSystem` 修复 `FORCE_DARK_OFF` 下 `matchMedia` 失效及冷启动/配置变更沿用旧缓存的问题；`useTheme` 增加 `pageshow` 刷新并在 Wails 运行时延迟就绪后重装追踪；`index.html` 与 `surfaceTheme.ts` 同步缓存 `cfst.theme-mode` 并对齐 `styles.css` 的 Tailwind `dark:` 变体。
- **设置页下拉选择器自动保存修复**：为 `SettingsView` 补充 `@change="$emit('auto-save')"`，修复桌面/WebUI（`DesktopSelectPopover`）与 Android（`AndroidSelectSheet`）通过弹层选择主题模式等 `<select>` 控件后未触发自动保存的问题。
- **输入源 URL 规范去重边界补齐**：输入源重复链接判定补充忽略 `//` 协议相对前缀与 `#fragment`。

## [2.2.7] - 2026-12-06

本版新增结果页「复制带端口」开关与剪贴板兼容回退、输入组 `CFST1:` 无状态分享与导入、CSV 导出端口策略配置、DNS/GitHub「半成功」状态通知与有界并发 DNS 推送、GitHub 自定义 API Base URL、启动自动检测稳定版更新、第三阶段提前终止保存与推送询问以及金丝雀高峰期关闭 3 级补货控制；同步修复输入源预览保留 CIDR 防卡死、金丝雀每日固定时间与 UTC 偏移唤醒、实时测速详情/进程展示、视图切换闪烁与质量门禁解耦等系列问题。

### 新增

- **结果页复制「带端口」开关**：结果页工具栏新增「带端口」复选框（默认开启并持久化至 `localStorage`），单条与批量复制优先附带 `test_port`（其次 `source_port`），支持 IPv4/IPv6 端口格式化与已含端口防重复拼接。
- **输入组无状态分享与导入**：新增 `CFST1:` 无状态分享口令（短元组结构瘦身 + `deflate-raw` 压缩 + Base64URL 编码），支持剪贴板自动复制/弹窗回退，导入后自动重命名新建输入组并切换为当前组。
- **GitHub 上传自定义 API Base URL**：支持配置 `github.api_base_url`（兼容 `apiBaseUrl`/`apiHost` 旧别名），服务 GitHub Enterprise Server 与反向代理场景，并在后端校验协议与主机后透传路径前缀。
- **自动检测更新（仅稳定版）**：新增启动自动检查更新（`ui.auto_check_updates`），仅识别非草稿、非预发布的稳定正式版，弹窗提供「跳到发行版更新」「跳过当前版本（`ui.skipped_update_version`）」「不再推送更新」三选一操作。
- **第三阶段提前截止导出与推送询问**：手动提前终止第三阶段下载测速时保留已测结果、立即落盘 CSV 并持久化任务快照（未落盘时不写入虚构导出记录），前端对账后弹窗询问推送 DNS、上传 GitHub 或导出 CSV。
- **第三阶段实时测速详情展示**：`probe.speed` 事件透传 `port`/`test_port`，任务看板与实时进程详情展示 `IP:端口#地区码 速率`，按 `>= 最低下载速度 / 2` 过滤低速噪声样本且不受进度节流窗口吞并。
- **CSV 导出端口策略与结果工具栏优化**：在「自动化与导出」新增 `export.port_policy` 配置（支持 `separate_column` 独立「测速端口」列与 `same_column` 与 IP 同列 `IP:端口`/`[IP]:端口`，覆盖本地 CSV 追加对齐与 GitHub CSV 导出）；结果页工具栏重构为窄屏四行/桌面两行分区排版，并将勾选文案明确为「复制带端口」。
- **DNS / GitHub 推送「半成功」状态与并发目标锁**：当推送成功条数大于 `0` 但低于设定目标（`top_n`、阶段 3 下载目标或金丝雀最低保留数）时记为 `half_success`（通知显示 `🟡 半成功`，不触发失败告警）；跨平台 DNS、Cloudflare 分流规则及非 CNAME 记录变更支持有界并发执行（上限 4），并引入同目标互斥锁防止并发写冲突。
- **金丝雀高峰期关闭 3 级补货控制**：新增 `canary_ops.disable_level3_during_peak_hours` 开关（本地时间当天 19:30 至次日 01:00 仅保留 1·2 级巡检与剔除，跳过 3 级全量测速与自动补货）；扩展 3 级强制冷却与告警判定，测速有结果但过滤或分流后无可用 IP 时同样触发冷却与失败告警。

### 修复

- **输入源检查预览保留 CIDR 与防卡死**：预览阶段启用 `PreserveCIDR` 直接保留 CIDR 不展开全部主机；补充后端 12s 与前端 15s 超时控制、Android 独立 `sourceExecutor` 双线程隔离，并将离页未保存改用后台异步保存去重，避免切换页面被阻塞。
- **金丝雀二/三阶段每日固定时间与定时触发修复**：修复切换「每日固定时间」时旧间隔未清零、未启用总开关时失焦不校验保存时间、以及自动保存回水合覆盖正在编辑的多行草稿的问题；为调度器接入 `ui.utc_offset_minutes` 并修复宿主 `timer.C` 亚毫秒提前唤醒导致跳过整点触发的问题。
- **测试目录污染与质量门禁解耦**：修复 `appcore` 单测未隔离存储根目录导致生成 `logs/error-log.txt` 的问题；拆分解耦核心不变量门禁（`pnpm gate` / `pre-commit`）与测试套件（`pnpm check:tests` / `fast -GateOnly|-TestsOnly`），修复 `format-check.ps1` Windows 命令行长度超限，并将外网依赖审计迁至独立工作流 `security-audit.yml`；同步更新 `README.md` 社区链接与研发文档。
- **移动端实时测速详情与进程面板修复**：补齐移动端「实时测速详情」表格与单并发卡片在 IP 右侧显示测速端口（`IP:端口`）；实时测试进程改为按 `key` 去重使「第三阶段进行中」仅保留一栏，并在冷却/取消/完成/切换 IP 时保留达标（`>= 最低下载速度 / 2`）的 `IP:测速端口#地区码 速度` 详情记录；将「任务进入冷却」的 `cancel requested` 原因改为中文「取消请求」；移除移动端 `MobileShell` 与 `SourcesView` 多余底部占位消除进程面板下方空白区域。
- **保存与切换视图抖动闪烁修复**：移除 `useNavigation` 与 `styles.css` 中的 `ViewTransition` 淡入闪白并改为离开设置页即时切页、后台异步保存；`saveSourcePageBeforeLeave` 补充 `silentSuccess` 避免离页后目标页按钮禁用闪烁与重复 Toast；`useConfigPersistence` 在返回快照与本地一致时跳过重复回写，并补齐输入组切换/更新/删除后的保存基线与 `SourcesView` 切组防误展开滚动。
- **剪贴板兼容性回退、输入组分享优化与看板纯 IP 恢复**：新增共享 `copyTextToClipboard` 工具（支持 WebView 与非 HTTPS 局域网环境的 `textarea` + `execCommand("copy")` 回退）；修复 `deflate-raw` 压缩/解压大容量内联 IP 列表时先写后读可能引发的流阻塞，空输入组禁止分享，生成口令后始终弹出可见结果弹窗并优化输入组控制栏与管理卡片的桌面/移动端防折行排版；任务看板实时测速速率行恢复仅显示纯 IP。

## [2.2.6] - 2026-12-03

本版聚焦桌面/移动视图切换无叠影与并发竞态治理、跨端在线更新平台校验与高 DPI 端隔离、Android targetSDK 37 原生生命周期与存储安全加固，以及构建与 CI 工具链稳健性提升。

### 修复

- **视图切换重影与并发竞态修复**：隔离 `ViewTransition` 的 `root` 组默认交叉动画并仅保留内容区单向无叠影过渡，切页前中断未完成过渡并等待 `nextTick` 落定 DOM；为 `useNavigation` 增加递增序列号防止离页自动保存后倒挂覆盖目标页，桌面端切页自动复位滚动区 `scrollTop` 并升级 `scrollbar-gutter: stable both-edges`；为 DNS 记录/子域名查询与结果页分页加载补齐请求令牌与并发锁。
- **跨端在线更新适配与端隔离**：修正 `updatecore.DefaultReleaseAssetName("android", "arm64")` 为 `cfst-gui-android-arm64-v8a-release.apk`；在单次 `/releases/latest` 检查中根据资产列表标记当前平台是否受支持（`platform_supported`），对 Linux/Docker 等非直装资产平台在前端禁用直装按钮并引导前往发布页或 Docker 镜像更新；Android 端隐藏「UI 尺寸设置」面板并跳过对应返回键折叠，同时校准桌面高 DPI 视口同步口径。
- **Android 生命周期、手势返回与存储安全加固**：同步维护前端 `canInterceptBack` 状态驱动 `OnBackPressedCallback.isEnabled`（含非首页 Tab 回退至看板），改用纯 CSS `safe-area-inset`（辅以原生 dp 兜底）处理全面屏安全区；`ProbeForegroundService` 实现 `onTimeout` 与 `onDestroy` 终态事件补发，捕获 `ForegroundServiceStartNotAllowedException`，并在前端切回前台时与原生运行态对账消除假运行状态；收敛 `AndroidTargetOpener.openLocalDirectory` 避免越界触发 `FileProvider`，为应用内 APK 安装补齐 `canRequestPackageInstalls()` 引导与 `MainActivity.onResume()` 一次性续接，并在持久化新 SAF 目录授权时释放过期旧授权。
- **16KB 页对齐检测与 CI 构建重试**：修复 `check-android-page-alignment.sh` 仅匹配单个 `LOAD` 段的假阳性问题并扫描 APK 内全部原生 `.so`；Android Gradle 仓库与许可报告脚本优先接入 Google Maven Central GCS 镜像，构建脚本统一通过 `cfst_run_gradlew_with_retry` 对瞬态网络与 429 限流执行指数退避重试。

## [2.2.5] - 2026-12-03

本版上线三级金丝雀运维调度、默认 IPv4/IPv6 输入组、CSV 测速端口列与在线更新进度反馈，并对输入源管理交互、全站浮层与弹窗一致性、并发保存竞态以及 Android 返回手势与软键盘避让进行了全面重构与加固。

### 新增

- **三级金丝雀运维（Canary Ops）**：在「自动化与导出」置顶金丝雀运维面板并收编原定时任务，提供 1 级轻量边缘巡检（`403`/`1034` 连续失败防抖剔除）、2 级线上 IP 完整测速淘汰与 3 级全量补货闭环保护，支持按平台选择维护范围与 `allowCNAME` 替换策略。
- **配置与跨端体验增强**：新增隐藏 DNS 页面开关、结果页地区码快捷预置芯片、默认 IPv4/IPv6 优选输入组拆分、导出 CSV 测速端口列，以及应用内更新下载进度显示。
- **统一非阻塞弹窗、浮层与删除撤销**：全站使用 `AppDialog` 与 `UiPopover` / `DesktopSelectPopover` 替代原生 `window.confirm` / `window.prompt` 与桌面风格割裂的 `<select>`；输入源删除改为即时移除配 4.5 秒 Toast「撤销」缓冲。

### 修复

- **输入源页交互与保存竞态修复**：移除输入组标题栏重复 `+` 按钮并补齐面板激活态高亮；新建空源延迟错误校验且不提前落盘，防抖合并交互自动保存并对配置组切换与后端配置文件读写加锁/纪元校验；测速引擎自动跳过无有效内容的启用空源；优化折行目标摘要、卡片折叠动画与底部卡片收起防误触滚回。
- **跨端视图与返回拦截修复**：全局滚动容器启用 `scrollbar-gutter: stable` 消除滚动条闪现横移；桌面顶栏 `SaveStatus` 补充 `no-drag` 与固定宽度避免挤压拖动区；Telegram 通知固定跟随系统代理；Android 接入全局层及页面内部折叠态返回手势拦截，并为手动输入 `<textarea>` 增加软键盘底部防遮挡缓冲。
- **文档与链路修复**：修正部分设计文档相对链接路径，保持全仓文档检查与依赖安全审计通过。

## [2.2.2] - 2026-12-02

本版聚焦移动端下拉选择器交互稳定性、结果页历史展示边界与依赖安全加固：修复 Android 底部弹出选择器点击闪退问题、完善跨批次历史过滤与切页恢复边界，并覆盖升级构建依赖修复 CI 安全审计门禁。

### 修复

- 修复 Android 端 `AndroidSelectSheet` 底部选择弹窗在触摸点击后约 0.1 秒闪退关闭的问题：`pointerdown` 阶段仅屏蔽原生聚焦与 `mousedown`，统一在 `click` 阶段挂载弹窗，避免抬手合成 `click` 落到新挂载的遮罩层触发关闭。
- 修复结果页跨批次历史的边界问题：历史范围过滤当前批次失败行并校验时间窗起点，将同批次排除由整批剔除改为行级覆盖（`address + source_port + test_port`），统一多端口去重端口回退口径，切回结果页按需自动恢复任务结果且跳过空结果集历史合并。
- 覆盖升级 `cross-spawn`、`glob` 与 `tar` 依赖版本以通过 CI 安全审计门禁。

## [2.2.1] - 2026-12-01

本版聚焦测速精度、跨端界面稳定性与安全性加固：重命名下载速度阈值字段 `min_download_mb_s`、调整单 IP 下载并发默认值与 Stage 2/3 超时窗口、修复 Android WebView 系统栏与软键盘避让残留及少量 IP 虚拟表格高度塌陷，并修补 WebUI 路径沙箱与更新校验等缺陷。

### 修复

- Stage 2 追踪超时默认值调整为 `1200` ms，并修复主请求超时后回退请求复用已过期 `context` 导致立即超时及 `trace_soft_pass` 重复记录拒绝事件的问题。
- Stage 3 单 IP GET 并发（`download_get_concurrency`）默认值调整为 `1`（保留用户已保存自定义值），拆分建连预算与有效测速计时窗口，修复高 RTT/慢首包链路下有效测量时长少算约 1 秒的问题并适配合适的读缓冲配置。
- 将 `min_download_mbps` 统一重命名为 `min_download_mb_s`（保持 `MB/s` 语义与默认数值），旧配置与环境变量继续兼容回退读取，导出与保存仅写入新字段名。
- 加固出站端点安全校验（阻断云元数据与链路本地地址、WebDAV 直连不跟随系统代理），修复 WebUI 路径白名单漏检 `source_profiles.save_store`（`items` 字段）及配置压缩包导入/WebDAV 还原内部路径的问题，并拒绝无 manifest 回退分支中的畸形官方 SHA-256 摘要。
- 采用原生 `insetHost` 单一事实源重做 Android 系统栏与 IME 物理避让，消除软键盘收起残高；修复 Android 前台服务重入竞态与调度状态竞争，对齐 Stage 3 的 `processed`/`skipped`/`failed` 统计口径，并修复结果页少量结果下虚拟表格/卡片高度塌陷。

## [2.2.0] - 2026-11-27

结果页新增本地历史、跨批 IP 去重、国家/地区筛选与 Top-N 复制；Telegram 通知支持自定义 API 地址；上传通知改成带图标的状态、测速漏斗、本地时间和总耗时，任务看板每个阶段结束给出淘汰原因汇总；同时完成核心包收拢至 `internal/kernel` 与前端 `bridge`/`adapters`/`client` 模块拆分。

### 新增

- 结果页把每次测速的有效结果自动写入后端存储的结果历史（`result-history.json`，桌面与 WebUI 共用同一份、Android 用自己私有目录的那份），保留最近 30 天、最多 12000 条，写入时清理过期记录，并按「批次 + IP + 端口 + 阶段」与已存结果合并（分页、筛选、排序只补充子集，不会覆盖已有记录）；旧版存在浏览器 `localStorage`（`cfst.result.history.v1`）的历史会在首次启动时一次性迁移到后端并删除旧键，迁移失败则留待下次启动重试；顶部工具栏可切「本次结果 / 近 1 天 / 近 7 天 / 近 15 天 / 近 30 天 / 全部（30 天）」，桌面结果表格与移动端结果卡片都改为滚动窗口渲染，只保留可视区域附近的行，上万条历史也不会拖慢界面。
- 跨批次范围默认按 IP 去重（多端口场景按 `IP:Port`）保留最新一次测速记录，行内附「所选周期测速 N 次」提示；关闭「合并重复 IP」即展示全部原始记录。
- 「国家/地区」筛选器替换原筛选栏的显示格式下拉，选项按当前时间范围去重后的数据动态生成并标注命中数量；显示格式改为桌面表格列头（移动端为卡片标题旁）的 SVG 图标循环切换，口径仍存浏览器 `localStorage`。
- 结果页新增「复制 IP」按钮与 Top-N 选择器（全部 / Top 5 / Top 10 / Top 15 / 自定义 1~9999），档位与自定义数量持久化；复制按当前筛选与排序逐行输出并去重，成功后就地显示「已复制 (N 条)」2 秒，结果为空时按钮禁用。
- 结果页工具栏新增「导出 CSV」入口，导出与复制共用同一份筛选结果，历史范围同样可导出。
- Telegram 通知新增「API 地址」设置（`notifications.telegram.api_base_url`）：`api.telegram.org` 无法直连时，可改填自建反代或 Bot API 网关，请求路径仍为 `/bot<TOKEN>/sendMessage`；留空使用官方地址，省略协议头按 `https` 处理，末尾 `/` 忽略。旧配置别名 `apiBaseUrl`、`apiHost` 同样兼容。
- 上传通知（Telegram、Webhook、邮件、桌面系统通知共用同一套文案）状态细分为 `✅ 成功`、`⚠️ 部分成功`、`⏭️ 跳过`、`❌ 失败`、`🚫 熔断/终止`、`❓ 暂不支持`；新增 `aborted` 状态，用于任务被终止或冷却熔断、上传链路没跑完的情况，不再和「没有可上传结果」共用「跳过」。
- 上传通知正文新增「漏斗：扫描 → 候选 → 通过 → 达标」一行（`funnel` 字段）和「耗时」（`duration_ms` 字段，取测速总时长）；「时间」改按本机时区显示并带时区缩写，机器可读的 `created_at` 仍是 RFC3339。
- 任务看板在每个探测阶段结束时新增一条「阶段汇总」（新事件 `probe.stage_summary`）：给出输入、通过、淘汰条数、耗时，并按原因聚合淘汰明细（TCP 无响应、延迟/丢包超限、状态码不匹配、限流、403/1034 等，已翻译成中文），关掉调试日志也有；汇总同时把看板数字对齐到该阶段最终计数。
- Android 常驻通知同样显示阶段汇总：阶段结束时先出「漏斗 + 淘汰原因 + 耗时」标题行（与 WebUI/桌面同口径）、随后作为「上一阶段：…」第二行挂在进度与测速通知上，展开通知即可回看，阶段之间的毫秒级切换不会再让汇总一闪而过。

### 修复

- 邮件通知的 `Subject` / `From` / `To` 改为按 RFC 2047 编码非 ASCII 内容(纯 ASCII 值不变),并补齐 `MIME-Version: 1.0` 与 `Content-Transfer-Encoding: 8bit`:带中文显示名或 emoji 状态图标时,严格 SMTP 服务器和按 Latin-1 解码的客户端不再出现乱码或拒收;SMTP 信封(`MAIL FROM` / `RCPT TO`)只取裸地址,`发件人` 填 `名字 <a@b>` 形式的显示名也能正常投递。
- 结果页「国家/地区」列头不再把显示格式按钮的文案并进列头名:读屏现在只读「国家/地区」,按钮仍单独朗读「切换国家/地区显示格式(当前:国家名称)」。
- 视觉回归改为与字体无关的布局断言(`@layout`):删除 20 张 Windows 像素基线。两端 Segoe UI 版本不同会让同一份代码渲染出不同字形,整页像素差异约 2%,与真实界面改动同量级,基线无法在本机生成;现在断言横向溢出、控件尺寸、内容区高度、主题底色方向与每页专属控件。

## [2.1.9] - 2026-11-23

本版把输入源名称规则按主流优选清单重建，并禁止同一链接出现多个输入源。

### 新增

- 输入源名称规则按 [bestcf 优选清单](https://bestcf.pages.dev/) 的「优选IP BestIP」「优选网站」重建，覆盖 CM / 天诚 / ZhiXuan / WeTest / HostMonit / IRCF 等 40 余条名称映射；规则按优先级匹配，`CM`、`CM 1`、`CM API`、`天诚 1`–`天诚 5` 这类同系列名称先匹配更具体的链接特征。
- 同一链接只保留一个输入源：判定忽略协议前缀、末尾斜杠与大小写差异，第一个出现的来源保留，后续重复项在输入源页标出重复提示，预览与保存一并被阻止；空链接与内联来源不参与判定。
- 自动保存（脱敏 Token 静默模式）遇到重复项只标红不弹 toast，手动保存给出「保存被阻止」的状态提示并写入活动记录。

### 修复

- 通用来源命名跳过 `ipv4`/`ipv6`/`all`/`best`/`ips`/`txt` 这类排序与格式片段，`/ircf/ipv4.txt` 这类镜像链接取到来源名而不是 `Ipv4`。
- 暗色主题补齐输入源页新增提示用到的语义色映射：成功/危险/警告的 `50`–`80` 底色与 `100`/`200` 描边、`text-rose-600`/`text-red-600`/`text-amber-800`/`text-amber-900` 与 `sky` 系列，以及 `hover:bg-rose-50`、`hover:bg-slate-100`；显式校验失败描边改用高饱和的 `danger-text`，不再半透明。

## [2.1.8] - 2026-11-23

本版给结果 CSV 加了「国家/地区」列，文件测速配额进度改按成功 IP 目标算，并修掉阶段 0 过滤口径与通知邮件头部注入。

### 新增

- 结果 CSV 在「地区码」之后新增「国家/地区」列，写中文国家/地区名（如 `中国香港`、`日本`、`美国`），未知地区码写 `N/A`。任务自写的 `result.csv` 与结果页「导出 CSV」/GitHub 导出同步变成 11 列，口径与结果页的国家/地区列一致。
- 追加写入缺少该列的旧 CSV 时，导出会先把整份文件补齐（表头插入新列，历史行按各自的 `地区码` 补国家名，其余列与 BOM、文件权限保持不变）再追加，新旧行列因此始终对齐；无法解析的旧文件保持原样不动。
- 文件测速设了「达到成功 IP 数后停止」时，`probe.progress` 额外携带 `qualified_target`，进度条按 `passed / qualified_target` 计算；进程日志同时给出「已处理 / 候选总数」与「目标 passed/downloadTarget」，配额已满足而候选还没跑完时不再看起来像卡住。

### 修复

- 阶段 0「过滤」把单个输入源内部的重复候选（含 IPv6 `/64` 去重）也算进来，`#端口` 跟随保留下来的那条候选；此前同类重复只让候选数变少，过滤计数不动。
- 上传通知邮件的 `From`/`To`/`Subject` 在拼装前过滤 CR/LF 与空字节，配置里带换行时不能再拼出额外的 SMTP 头；新增 `TestEmailNotificationStripsHeaderInjection` 锁定该行为。
- 暗色主题下设置页取值胶囊的选中态改用靛蓝底色，不再白底白字。

### 变更

- 进度日志的判断迁到 `ProbeRuntime.ShouldLogProgress`，按十分位档位前进触发，节流后零散落盘的 processed 也能让每个阶段落到约 10 条进度日志。
- CodeQL 的 Go 分析增加 Windows 一条以覆盖 `//go:build windows` 源码，并按规则 ID 关闭 `go/path-injection`、`go/command-injection`、`go/email-injection` 三条规则，关闭理由与重开条件写在 `.github/codeql/codeql-config.yml`。

## [2.1.7] - 2026-11-21

本版修复设置页在标准模式下「追踪 URL 看起来丢失」，并把追踪有效状态码固定为 `200`。

### 修复

- 修复切换 COLO 获取模式后追踪 URL 为空：切到「追踪URL」而地址为空时自动填入从文件测速URL派生的 `/cdn-cgi/trace`；已有地址在两种模式之间切换、保存与重启后都原样保留。
- 标准模式不再把追踪 URL 降级成灰显的「备用端点」：字段两种模式都可编辑、都写配置，标准模式用它决定追踪请求的 Host/SNI 并作为备用端点，`trace_colo_mode=trace_url` 时只请求该地址本身；新增 `TestSanitizeConfigSnapshotKeepsTraceURLInStandardMode` 锁定该行为。

### 变更

- 追踪有效状态码固定 `200`：界面只显示不可修改的「200（固定）」，删除 `200`/`204`/「不限制」选项；后端归一化与配置快照读写把非 `200` 值一律改写为 `200`，拦截页与限流页不再可能被当成有效追踪。连带效果是只在状态码为 `0` 时触发的整批 TCP 回退不再生效。

## [2.1.6] - 2026-11-21

本版把 DNS 平台接入从「散落在多处 switch 的判断」收敛成一张注册表，新增平台只需一个描述符文件；用户侧新增 DNS 读取的分流作用域与一级子域名补全，结果页新增国家/地区列。

### 新增

- DNS 读取页「当前配置记录」卡片新增读取来源切换：主记录名 / 分流规则记录名，选择写入 `localStorage` 并在重启后保持。Cloudflare 分流只需配置规则、不填记录名也能读取，优先级为记录名称 > 第一个启用的分流域名。
- 新增 `routes` 读取作用域：一次读取所选平台全部启用分流规则的记录名（去重）并在整域记录上本地过滤，四类平台一致。
- 指定子域名支持一级子域名模糊匹配：输入 `test` 时按当前 Zone 补全为 `test.<ZONE>` 并匹配对应记录；读取结果回报 `zone_name` 供页面显示完整记录名。
- 当前结果表格在「阶段状态」右侧新增「国家/地区」列，按 COLO 机场码映射国家，默认中文名称（如 中国香港），可切换为 ISO 地区代码（如 HK），口径持久化在 `localStorage`；移动端结果卡片同步显示。

### 重构

- DNS 平台接入改为注册表：每个平台一个 `internal/appcore/dns_provider_<kind>.go`，集中声明展示名、默认 TTL、TTL 归一、配置缺项文案、推送、读记录和平台自检适配器；推送、读记录、自检三处派发与配置解析改为查表，行为与字段不变。前端同构为 `frontend/src/lib/dnsProviderRegistry.ts`，`SettingsView` 与 `dnsProviderForm` 共用同一份平台名、默认 TTL、凭据文案与完成判定，删掉两处重复的 `dnsProviderPlatformLabel`。新增平台从「改 6 处 Go switch + 5 个前端文件」降到「一个描述符文件 + 一行注册」。

### 修复

- 修复 DNS 读取作用域卡片只有标题文字可点：按钮改为撑满卡片剩余高度，整张卡（切换器本身除外）都能选中读取作用域。
- 修复 Code scanning 报出的 `js/bad-tag-filter`：`scripts/checks/no-string-code.mjs` 与 `scripts/checks/vapor-mode.mjs` 提取 `<script>` 块时也会匹配 `</script >` 这类带空白的结束标签。
- 修复 Android 明文 HTTP 口径：`http://` 文件测速在 Android 上实际不会被平台策略拦截（该策略只作用于 Java/WebView 网络栈，测速引擎走原生 socket），配置归一化 warning、设置页提示与文档统一改为建议 `https://`，行为不变。
- 质量门禁新增明文策略断言：`check-android-apk-manifest.sh` 与 `android-doctor.sh` 拒绝 `usesCleartextTraffic` 或 `networkSecurityConfig` 出现在清单中，避免依赖合并后无人察觉地放行明文。
- 质量门禁新增前后端 DNS 平台 kind 一致性守卫 `scripts/checks/dns-provider-kinds.mjs`：Go 常量表、前端 `DNSProviderKind` 联合类型与平台注册表三处集合或顺序不一致时直接失败，避免「UI 少一个平台」或「配置里的平台被后端丢弃」拖到用户发现。
- 质量门禁补充 Android 清单明文断言与 DNS 平台一致性守卫后，`check:fast`、`check.ps1`、`ci-local` 三处入口同步接入。
- 修复 Windows 静默安装建快捷方式偶发失败：`createShortcut` 走的 WScript.Shell 是 STA COM，goroutine 在调用之间可能被调度到别的线程，`CreateShortcut` 因此偶发返回 `Exception occurred`；现在整段调用前后 `LockOSThread` / `UnlockOSThread`。
- 修复 `internal/app` 测试的临时目录清理竞态：COLO 词典预热是启动后的后台 goroutine，测试结束时间早于写完时 `TempDir` 的 `RemoveAll` 会报「目录非空」；存储隔离改用容忍失败的清理。

## [2.1.5] - 2026-11-21

本版是一次修复与工程收口版本：修掉阶段 2 追踪在受限网络上的整批淘汰，并把分支与发布两条 CI 路径的质量门禁合并成一份定义。

### 修复

- 修复第二阶段追踪在 UDP/443 被封或被代理截走的网络上几乎全部淘汰：追踪请求此前沿用 `auto`，先做一次 QUIC 握手，失败耗时可达 1.5 秒以上，吃满 `stage2_timeout_ms`（默认 1000 ms）后 TCP 回退已无预算，全部 IP 按 `context deadline exceeded` 超时淘汰；现在与来源抓取一致固定走 TCP，并新增用例锁定该行为。
- 修复 `pnpm check:fast` 对 shell 脚本只做 `bash -n` 语法检查：本机装有 `shellcheck` 时改为跑 `shellcheck -x`，SC2221/SC2222 这类规则不会再等到发布门禁才第一次报出。
- `scripts/checks/doctor.sh` 新增 `shellcheck >= 0.10.0` 断言：本机旧版本会以 `mismatch` 提示升级，避免静默放过 CI 会报的规则。

### 变更

- 质量门禁收敛为 `.github/actions/quality-gate` 单一 composite action（工具链版本、`doctor.sh --strict`、`ci-local.sh` 与 `CFST_REQUIRE_*` 覆盖都在这里）：`Quality` 与 `Release` 两个工作流都 `uses` 它，tag 推送不会再跑分支推送没跑过的检查。
- 前端格式检查不再按改动集裁剪：`format-check.ps1` / `format-check.sh` 固定用 `git ls-files --cached --others --exclude-standard` 列全量文件，`.gitignore` 自动生效，`CFST_FORMAT_SCOPE` 变量随之移除。

### 版本与构建

- 默认版本统一为 `2.1.5`，Android `versionName` 为 `2.1.5`、`versionCode` 提升为 `20105`。
- 发布脚本、安装器默认版本与 Release/Container/Android 工作流的版本输入同步到 `2.1.5`。

## [2.1.4] - 2026-11-21

本版以工程结构收敛和质量门禁为主。原计划单独发布的 `2.1.3` 未打标签发版，其多平台 DNS 读取、分流推送与平台自检等变更随本版首次发布，完整内容见本文件 2.1.3 段。

### 新增

- 新增 `pnpm check:fast`（`scripts/checks/fast.ps1`，bash twin `fast.sh`）：按变更区域只跑受影响的 Go 包 `-short` 与前端检查（oxlint/vitest/vue-tsc 并行），无改动时回退为最小全量扫描；pre-commit、`check.ps1`/`check.sh`、CI 与 `pnpm` 均已接线。
- 新增 `pnpm check:stringcode`（`scripts/checks/no-string-code.mjs`）：词法级扫描前端 TS 与 `.vue` script 块、Go 生产代码和构建脚本，禁止 `innerHTML`/`outerHTML`/`cssText`/`eval`/`new Function`、raw string 含 HTML 与 `Sprintf` 拼 JSON 等字符串拼装写法；当前前端 154 个文件、Go 178 个文件、5 个构建脚本全部通过。
- Go 依赖方向用 depguard 固化为四层（入口/应用/领域/基础），补齐根入口与 `cmd` 的分层盲区，契约测试豁免显式化。

### 变更

- 前端 `App.vue` 按职责拆出主题、导航、视口、Toast/活动流、下载速率、Android 运行时与选择器、配置持久化、输入源与档案、自动保存、DNS 平台/记录/自检、结果工作区与导出、WebDAV、应用更新、存储健康、COLO 词典、调度、任务同步、启动同步和探测任务等 composables；`bridge` 类型与配置按域拆成子模块并保留门面导出，对外导出集合逐一比对一致。
- `probeEventApply`、`useResultExport`、`useStartupSync`、`useProbeTask` 按域二次拆分到 `lib/probeEventApply/`、`lib/resultExport/`、`lib/startup/` 与 launch/control/deps 子模块，并补齐 characterization 测试。
- 运行时代码不再拼接 HTML/CSS/JS/SQL/JSON：安装器 UI 拆为 `index.html` + `installer.css` + `installer.js`，以 `go:embed all:ui` 提供静态路由；WebUI bundle 的 Docker/Compose/README 模板外置到 `scripts/build/templates/webui-bundle/`；`sqliteprobe` 四条 SQL 外置到 `queries/*.sql` 并用 `go:embed` 注入；动画预览样式按 16 个分区拆分。
- `vue-tsc` 改为增量编译（稳态 7.7s → 5.8s）；Go 定时器与退避类测试加 `-short` 守卫，单包重负载测试 ≤3s。
- `docs/plan` 维护记录按年月归档并新增索引；Android WebView 性能文档迁入 `docs/mobile/performance/`；README 与命令文档同步 `scripts/checks/` 路径。

### 修复

- 修复 Android gomobile 桥接边界未捕获 panic 直接终止应用进程：命令处理的 panic 现在收回为 `COMMAND_PANIC` 失败信封并记录 `bridge.panic` 事件，前端可显示原因并保留任务现场。
- 修复 Kotlin `normalizeJSON` 对字符串内控制字符的处理：字符串内 0x20 以下字符转义为 `\uXXXX`，字符串外只保留 JSON 允许的空白，避免 Go `encoding/json` 拒绝整条响应，也避免错误信息里的换行被静默丢弃。
- `mobileapi` 的 JSON 编码失败兜底不再手工拼接 JSON 文本，全部经 `json.Marshal` 生成，避免引号或反斜杠漏转义。
- 修复 `fast.ps1` 在 WSL 桩环境下 `bash -n` 假失败：优先解析 Git Bash。
- 同步 DNS 多平台读取与自检的 e2e aria 基线，测试不再因可访问名称变化而失败。
- `LICENSE` 恢复为 GPL-3.0 逐字原文：移除文件头的项目名、版权行、SPDX 标识和多余空行。GitHub 等平台的许可证识别按整段文本比对，这些附加内容会让整份文件被判为“无法识别”；项目版权与 SPDX 标识保留在 `README.md`，第三方归属仍在 `THIRD-PARTY-NOTICES.md`。
- 新增 `pnpm check:license`（`scripts/build/check-canonical-license.mjs`）：按整文件哈希校验 `LICENSE` 未被追加注释、版权附加文字或第三方声明，也未合并其它协议；quality 工作流与法律文件测试同时守住这条约束。

### 版本与构建

- 默认版本统一为 `2.1.4`，Android `versionName` 为 `2.1.4`、`versionCode` 提升为 `20104`。
- 发布脚本、安装器默认版本与 Release/Container/Android 工作流的版本输入同步到 `2.1.4`。

## [2.1.3] - 2026-11-20

### 新增

- DNS 平台新增「允许修改 CNAME」开关（Cloudflare、DNSHE、阿里云 DNS、DNSPod 通用，默认关闭）。关闭时目标记录名存在 CNAME 会拒绝本次推送并返回 `DNS_CNAME_PROTECTED`，不会删除别名；开启后才按覆盖语义先删除 CNAME 再写入 A/AAAA。该开关随平台配置保存，自检会按当前值验证“拒绝并保留 CNAME”或“删除后替换”。
- 设置页新增 DNSHE「读取子域名」：可拉取账号下的子域名并在输入框中联想选择，显示完整域名与状态；「子域 ID（可选）」改为「子域名（可选）」，支持填 `test` 这类标签或完整域名，留空时仍按完整域名自动匹配。

### 变更

- DNSHE「子域名」填裸标签时的解释改为 `<标签>.<完整域名>`：账号下没有同名子域时（例如 `test` + `axuitomo.l.cd`）解析为 `test.axuitomo.l.cd` 并写入该名称，不再报「找不到子域名 test」；账号下存在同名子域或填写完整域名时仍按子域选择处理。推送、DNS 读取页与设置页「当前目标」预览使用同一套规则；DNSHE 平台自检固定落在主域名（子域 zone 顶点）下的 `cfst-selftest.<主域名>`，不跟随推送记录名。
- DNS 推送默认不再替换同名 CNAME：四个平台的既有配置升级后 `allow_cname` 均为 `false`，目标记录名存在 CNAME 时推送会失败而不是删除别名；需要替换请在设置页对应平台勾选「允许修改 CNAME」。
- DNS 分流设置对所有平台开放：Cloudflare、DNSHE、阿里云 DNS、DNSPod 都能在共享筛选后按规则拆分记录名、记录类型和规则 Top N；结果页按当前选中平台显示分流状态。
- DNS 平台备注名默认跟随平台名称：新增 Cloudflare / DNSHE / 阿里云 DNS / DNSPod 平台时自动填入对应平台名，读取旧配置时备注名为空的条目也回填平台名；仍可手动改成「主域名」「备用」等备注。
- DNS 页面新增「DNS 平台自检」：选择已启用的 Cloudflare / DNSHE / 阿里云 DNS / DNSPod 平台，在专用测试记录名（默认 `cfst-selftest.<推送记录名>`）上依次验证读取、上传 A/AAAA、幂等重推、换血、TTL 属性更新与 CNAME 拦截/替换（按平台「允许修改 CNAME」设置），跑完自动清理；不跑公网解析与测速。测试记录名必须带 `cfst-selftest` 前缀且不能等于推送记录名，TXT/MX 等非托管记录在终态按指纹复核。平台不允许创建 CNAME 时标记为跳过，不判整体失败。
- DNS 记录读取新增「读取平台」选择：可切换到设置页已保存的任一平台（Cloudflare、DNSHE、阿里云 DNS、DNSPod）读取记录，不再只能读 Cloudflare。未补全凭据或记录名的平台会给出配置错误提示，读取仍为只读、不写记录。
- 界面术语统一：输入组 IP 模式的「随机抽查」改为「MICS 抽样」，并同步到输入组摘要、任务阶段标签、Dashboard 抽样进度标题和入门文档。配置键与 `mcis` 模式值、后端行为均未变。
- 依赖与工具链同步到最新稳定版：前端 `@vitejs/plugin-vue` 6.0.11、Vitest 5.1.1、Playwright 1.65、oxlint 1.94、oxfmt 0.79、Stylelint 18（配 `stylelint-config-standard` 41）、Capacitor 8.6.2、motion-v 2.13；Go 侧 quic-go 0.65、modernc sqlite 1.62、`golang.org/x/*` 系列；Android 升到 AGP 9.5.1、Gradle 9.9.1、顶层 KGP 2.4.21。Vue 3.6 与 Wails 3.2 只有 RC/夜版，没有可切的稳定版，保持原有钉住版本。
- 「实时测速详情」在并发测速 IP 数大于 1 时改为每个在用 IP 一行，展示 IP、COLO、实时速率与平均速率；采样停止后自动移除该行。单并发仍保留原来的四格卡片布局。并发数、采样间隔、是否启用表格与行 TTL 都按任务启动时的配置快照固定，运行中修改设置不会改变当前任务的展示口径。
- 极速策略会跳过下载测速，此时不再显示空的并发表；实时测试进程按 IP 各保留一条测速日志，测速表改为语义化 `table`，读屏软件可以把速率与表头关联起来。

### 修复

- 修复 DNS 读取页在 DNSHE 平台选择「当前域名全部记录」却只返回子域顶点的问题：空记录名现在按整个子域返回全部记录，配置的目标记录名与裸子域标签仍按解析后的记录名过滤。
- 修复 DNSHE 只填子域名、不填记录名时自检在预检阶段报「没有填写推送记录名」的问题：自检入口先按 `subdomain > subdomain_id > record_name` 解析完整域名作为测试基准，DNSHE 适配器也按同一优先级选择子域，避免测到与推送不同的目标。
- DNSHE 客户端遇到 429 会按 `Retry-After` 或指数退避重试（最多 3 次）；自检客户端固定 2 秒请求间隔并把子域解析结果缓存到阶段内，避免单次自检超过 DNSHE 默认 30 请求/分钟而中途失败或残留测试记录。
- DNS 平台自检增加进程内单飞锁，重复执行返回 `DNS_SELFTEST_BUSY`，避免两个窗口同时清理同一测试记录名；`wrote_records` 只在本次实际创建或更新记录后为真，不再把清理旧残留计为“已写入”。
- 修复 DNSHE 主域名记录识别：`dnspush.AbsoluteName` 在记录名恰好等于子域名的顶点场景会把完整域名再拼一次（`axuitomo.l.cd.axuitomo.l.cd`），导致 DNS 页按配置名过滤后主域名记录消失。顶点现在原样返回，相对记录名按 `@` 处理。
- 修复 DNSHE 分流推送在只填子域名、不填记录名时跳过主目标的问题；分流目标可覆盖记录名，但必须属于所选子域名，跨子域写入会被拒绝。
- 前端配置归一化把 `probe.concurrency.stage3` 固定写回 1，导致设置页保存或重新加载后「并发测速 IP 数」总是变回 1、实际任务始终串行下载。现在按保存值归一化，并保持 1-16 的既有范围。此前被自动写回 1 的配置需要重新设置一次。
- 安卓端的 200ms 进度节流此前会连 `probe.speed` 一起拦掉：同一秒内并发采样的多颗 IP 只有第一颗能进 UI，实时测速表看起来仍只有一行。现在节流只限制状态文案与进程日志，每个 IP 的实时行逐采样更新。
- DNS 推送的 Cloudflare 入口在缺少探测结果、只带 `ipsRaw` 时会绕过记录类型过滤直接写 A/AAAA。现在该入口直接返回 `DNS_INPUT_EMPTY` 且不发起任何请求；core 仍按输入 IP 池管理 A 与 AAAA，类型筛选由推送调用方负责，并已用注释与测试固定这一契约。

## [2.1.2] - 2026-11-18

### 变更

- Windows 安装器从 NSIS 改为自绘的 Go 安装器（Wails v3 + WebView2）：560×380 无边框窗口、深色单色版式、等宽字体展示路径与版本号，安装进度在同一窗口内以日志控制台 + 2px 进度条就地切换。安装与卸载界面均为简体中文。安装器不再依赖 NSIS 工具链，发布脚本改为编译 `cmd/installer` 并签名。
- 安装器保留 `/S`、`/D=` 静默参数与 winget/choco 批量部署能力，新增 `--no-desktop`、`--no-launch`；卸载器改为安装器自身副本，卸载界面与安装器一致。
- Windows 发布签名默认允许自签证书：本地缺少证书时生成临时自签 PFX，CI 在缺少签名 Secret 时按 `windows_self_signed` 输入生成临时证书；`SignTool` 警告只记录日志、不再中断构建。设置 `CFST_WINDOWS_ALLOW_SELF_SIGNED=0` 可恢复强制受信任证书链。
- 许可明确为 GPL-3.0-only 并补齐版权声明：新增 `THIRD-PARTY-NOTICES.md` 与可复现的第三方清单生成、校验脚本；前端产物、安装目录、Linux/macOS 发行包、GitHub Release 与 APK 均携带 `LICENSE` 与第三方声明，Android Release 另校验签名身份与法律资产。
- 安装器新增“查看许可证”入口：安装前即可在窗内阅读 GPL-3.0 原文与第三方声明，文本直接读取安装包内嵌的 `LICENSE` / `THIRD-PARTY-NOTICES.md`（只读 `/api/legal` 接口）。
- 安装成功后安装器自动关闭：完成日志与进度条停留约 1 秒后退出；失败或取消仍保留窗口供排查。
- 安装器界面、状态栏与安装日志全部为简体中文；安装或卸载前检测目标目录里的 `cfst-gui.exe` 是否正在运行，界面先询问是否关闭应用并继续，确认后再结束进程，静默安装则提示先退出应用。

### 修复

- 修复选择旧 NSIS 安装目录时被误判为“非空且非已有安装”的问题：卸载项缺少 `InstallLocation` 时从 `UninstallString` / `DisplayIcon` 还原目录，并识别 `icon.ico`、`LICENSE` 与 `THIRD-PARTY-NOTICES.md` 等应用自有文件。
- 修复安装器可卸载任意目录、升级中断损坏已有程序等风险：校验注册安装位置，仅删除自有文件，使用原子替换和失败回滚，并在安装期间安全取消。
- 修复诊断 ZIP 泄露通知密码、Webhook 密钥与鉴权信息；导出副本脱敏，不改写持久化配置。
- WebUI 写入统一校验同源请求与 JSON Content-Type，无令牌 API 拒绝非回环 Host；修复首次事件订阅失败后的启动恢复。
- 修复 Linux 构建误包含 Windows 安装器；恢复发布脚本 ShellCheck，并将 Windows 安装版与便携版签名验收改为哈希、时间戳和签名身份一致性校验。
- 修复邮件通知忽略 TLS 配置与取消信号的问题，增加发送总超时；修复 DNS 替换 CNAME 失败时残留地址记录，并在响应丢失后重新读取服务端状态进行回滚。
- Android 更新元数据仅接受官方 HTTPS 来源及受控重定向，限制读取时长与大小；APK 必须通过可信 SHA256 校验，缺少 manifest 时兼容官方资产 digest，避免选择不兼容架构。
- 修复新 Windows 安装器在含空格路径下卸载后留下 `uninstall.exe` 的问题；兼容清理旧 NSIS 版在公共桌面、公共开始菜单创建的快捷方式。
- 回退 2.1.1 引入的「启动同步链让到首帧之后」。它把 `loadConfig` 推到首帧之后，启动同步因此可能在用户已经点过界面之后才落地，并覆盖刚选中的 COLO 过滤模式（`tests/sources-workflow.spec.ts` 的「applies COLO filtering from the input group to source previews」抓到的就是竞态）。冷启动收益保留首包裁剪与启动屏淡出两处，这一处让位撤销。

## [2.1.1] - 2026-11-15

### 优化

- 冷启动收尾更快：升级到 Vue 3.6.0-rc.15 并改用裸 `vue` 的默认入口（该版本起 `runtime.esm-bundler` 同时导出 VDOM 与 Vapor 运行时），打包器可以按实际引用裁剪，首屏 `app.js` 从 502 KB 降到 486 KB（gzip 159 → 153 KB）。同时把启动画面淡出从 0.18s/240ms 压到 0.12s/160ms，并让启动同步链等首帧画完再跑：慢机上用户更早看到用缓存回填的看板，而不是在骨架屏后面等配置与任务快照读完。
- 文件测速的「最低下载速度」现在同时是提前收工线：预热结束再留两个采样窗口后，累计峰值仍低于下限的 IP 会立刻结束测量，不再跑满整个测量窗口。这类 IP 本来就会被下限淘汰，结果不受影响；下限为 0（默认）时行为不变。
- 阶段 1 的 TCP 采样改为并发发出（`internal/task/tcping.go`）。此前每颗 IP 要串行做完跳首包 + `ping_times` 次建连，一次真实跑法里 13863 颗候选有 11948 颗全超时，光这一阶段就花了 122 秒；并发后每颗 IP 的墙钟成本从「N × 超时」回到「1 × 超时」，同一跑法的阶段 1 预期压到 30~45 秒。丢包率与平均延迟的口径不变（仍是 `ping_times` 个独立样本）；代价是同时在飞连接数从 `routines` 变成 `routines × ping_times`，暂停与终止只在一批采样的边界生效。
- 追踪阶段并发上限从 30 提升到 100（`MaxTraceRoutines`）。同一跑法里 1915 颗候选在 30 并发下被 2 秒超时拖成 100 秒，抬到 100 后预期约 30 秒；每颗 IP 打的是不同边缘节点，429 仍按既有退避处理。已在配置里显式写过阶段 2 并发的用户保持自己的值，不受此改动影响。
- 连续失败冷却不再把「候选本身不通」算进去（`internal/task/retry.go`）。此前每颗超时的死 IP 都推进一次连续失败计数，实测一次 13863 颗候选的跑法触发了 1051 次 2500ms 冷却，而每次只让一个 worker 停一下、另外 199 个照常探测，等于纯损失约 11% 的阶段 1 墙钟时间。现在只有耗时不到该阶段超时预算 1/10 的失败（路由不可达、端口耗尽这类链路异常）和 worker 崩溃才计入冷却；文件测速阶段的失败全部按候选侧处理。`cooldown_policy` 的字段与默认值不变，配置为 0 仍然等于关闭。

### 修复

- Android 设置页点开输入框时页面像卡死：软键盘以 `adjustResize` 压缩窗口后，固定标题栏与底部导航占满整条视口，横屏下内容区整片空白、竖屏下聚焦的字段被标题栏盖住。键盘态此前用 `innerHeight - visualViewport.height` 判定，而这两个高度随窗口同步缩小、差值恒为 0，标志位永远停在「关闭」；现在改为与「无键盘时的视口高度」基线比较（基线只在焦点不在文本控件时刷新，`frontend/src/lib/androidViewport.ts`），键盘打开时收起标题栏与底部导航，并把 `.mobile-main` 为标题栏预留的 `padding-top` 归零。

## [2.1.0] - 2026-11-15

### 变更

- 移除 CLI 模式与 CFST 兼容参数：`internal/app` 只保留 GUI 和 WebUI 健康检查两条启动路径，传入 `--cli` 或旧参数会打印提示并以状态码 2 退出；Windows 发布产物只保留桌面 `cfst-gui.exe`，不再构建命令行版。
- 移除 HTTPing 延迟测速模式：探测固定走 TCP 延迟 + 追踪 + 文件测速，`probe.httping` 与 `strategy=http-colo` 不再生效；追踪阶段的有效状态码与地区码过滤保留在 `trace_status_code`、`trace_cf_colo`、`trace_cf_colo_mode`。
- 桌面端支持把输入文件拖到 exe 上：文件作为本地输入源加入列表（不自动写盘），保存配置后生效；应用已运行时拖放会转发给现有窗口。
- 移除「屏蔽 403」「屏蔽 1034」两个开关：403 / 1034 一律直接淘汰该 IP，不重试、不计入连续失败冷却（等同原先两个开关都打开）。`probe.ignore_403`、`probe.ignore_1034` 不再读取，旧配置里的这两个键会被忽略；`stage.reject` 与 `probe.edge_rejected` 的 `ignored` 字段保留，值恒为 `true`。
- 阶段 2 追踪也识别 1034：追踪响应是 403 且正文含 `error code: 1034` 时，`internal/task/head.go` 当场淘汰该 IP，不再浪费一次文件测速；`probe.edge_rejected` 事件的 `stage` 因此可能是 `stage2_trace`。1034 是 zone 级响应，默认追踪地址所在的 Cloudflare 官方 zone（`speed.cloudflare.com`）不会返回它，所以这条拦截只有把 `trace_url` 换成自己站点的 `/cdn-cgi/trace` 才可能命中；设置页在追踪域名为 Cloudflare 官方 zone 时给出醒目提示，说明默认端点筛不出 1034。
- 设置页「探测策略」三个阶段的桌面排版收口，不再留半行空白：第一阶段把 TCP 延迟区间从独占整行压到两列，与丢包率同排，于是 8 个字段整齐占满三行（原来丢包率一行只占 1/3）；第三阶段的「输入上限」从「底层调优」上移到「核心目标」，与结果展示数量并排，底层调优因此从 7 项变成 6 项、正好两行，末尾不再空两格；单 IP 测量窗口的「预热 / 正式测速」两个输入改为等分撑满整行（原来右侧空出一大块）；同时「阶段1 TCP 超时」改称「第一阶段 TCP 超时」，与阶段标题一致。字段、配置键与后端行为均未变。
- 「DNS 推送平台」新增阿里云 DNS 与 DNSPod（腾讯云）两个平台，与 Cloudflare、DNSHE 并列：阿里云走云解析 RPC 接口（AccessKey ID/Secret，`SignatureVersion 1.0` + HMAC-SHA1），DNSPod 走腾讯云 API 3.0（SecretId/SecretKey，`TC3-HMAC-SHA256`），两者都先用完整域名在账号下按最长后缀匹配所属域名，再按 A/AAAA + TTL 覆盖同步；域名不在账号下时直接报错、不写入任何记录。`dns_providers[].provider` 增加 `aliyun`、`dnspod`，`alidns` / `dndps` / `tencentcloud` 作为读取别名，旧配置与旧键不受影响。
- 「DNS 推送平台」的每张平台卡片默认折叠：标题行显示平台名、记录名和「已就绪 / 待补全 / 已停用」状态，点标题展开字段，新添加的平台自动展开；添加按钮从 2 个扩到 4 个（Cloudflare / DNSHE / 阿里云 DNS / DNSPod）。

### 修复

- 403 / 1034 的屏蔽与放行边界：放行的 403 / 1034 不会产生结果行，屏蔽的 403 / 1034 不再计入连续失败冷却。两种情况的 `stage.reject` 与 `probe.edge_rejected` 事件都带 `note` 和 `ignored` 字段，放行的也能在界面里认出来。
- 403 / 1034 的正文嗅探从 64 字节放宽到 512 字节（`Range: bytes=0-511`），避免 1034 标记靠后时被误判成普通 403、落回 403 开关的行为。

## [2.0.7] - 2026-11-14

### 变更

- 设置页「探测策略」的三个阶段与 MICS 抽样改为可折叠：折叠时摘要行直接显示关键取值（第一阶段 端口/并发/延迟区间/丢包上限，第二阶段 并发/有效状态码/地区码白黑名单，第三阶段 并发/单 IP 时长/速率依据/结果条数，MICS 抽样 预算/并发），展开后才显示该块字段；展开区内的字段改为按「测量方式 → 阈值 → 并发与规模」成对排列，长说明字段（TCP 并发线程、追踪 URL、最终地区码筛选）独占整行。MICS 标题写明「仅 MICS 来源」，原来的「独立参数」徽章随之去掉。极速模式下第三阶段整块收起并标注「已跳过」，不再渲染 14 个不生效的下载参数。字段、配置键与后端行为均未变。

- 「探测策略」展开区按低端 WebView 约束重做：单位改为输入框内的静态后缀（ms、%、MB/s、KiB、秒），值为 0 表示不限制的字段显示「不限制」徽标；丢包率改为整数百分比输入（配置仍存 0~1）；TCP 延迟上下限合并为一行区间，下限不小于上限时标红；阶段1 超时小于延迟上限时给出警告条与一键同步；端口策略切到「输入源端口优先」后「测速端口」改称「回退测速端口」；TCP 并发线程提供 128/200/384 胶囊，平台建议收进字段级 ? 提示。第二阶段按「阶段准入与 COLO 策略 → 追踪请求配置 → 最终地区码过滤」三段重排，地区码改为标签容器（回车或逗号批量添加、点 × 删除、可套用亚太优选/美西），有效状态码提供 200/204/不限制 胶囊且选「不限制」时禁用输入，追踪 URL 在标准模式下降级为备用端点。第三阶段改为核心目标、异常过滤、底层调优三层，底层 7 项默认不渲染；最低下载速度旁显示约合 Mbps 并提供 5/15/50 胶囊，预热与正式测速合并为串联组。MICS 抽样面板在自动模式下隐藏输入框、改为显示推导结果（预算为第一阶段候选池上限×3，并发同步第一阶段 TCP 并发），切到手动时预填该值，摘要行同时显示「手动(值)」；底部大段说明与字段名一并移除。移除底部跨阶段脚注，说明改由字段级 ? 提示承载；折叠与提示均不使用高度过渡，靠原生 details 与 v-show 瞬时切换。
- 桌面端 WebView2 profile 从漫游的 `%APPDATA%\CFST-GUI\webview2` 迁到本机缓存目录 `%LOCALAPPDATA%\CFST-GUI\webview2`：域账号或开启配置漫游的部署不再在登录/注销时同步一份浏览器缓存。首次启动自动搬迁旧目录，localStorage 与缓存保留。
- `probe.edge_rejected` 界面事件改为按 250 ms 窗口批量下发（明细在 `items`、条数在 `count`）：一条几千 IP 源被 403/1034 拒绝时不再逐颗过一次桥。旧形态的单条字段仍然照最后一条保留。同时把该事件的快照落盘并入已有的每秒节流，去掉每次拒绝一次带 fsync 的重写。
- Android 端 WebView renderer 改为 `waivedWhenNotVisible`：切到后台后把回收优先级让给系统内存压力，减少被 low-memory kill 的概率；JS 与探测进度不受影响。
- 桌面端、WebUI 与 Android 每次启动检查 COLO 词典：三份本地 COLO 文件（综合 / IPv4 / IPv6）有任何一份缺失或读不出来时自动补一份（本地已有 GEOFEED 就只重建、不联网），后台异步执行不阻塞启动。失败只写 `colo.dictionary.warmup` 调试事件，并在下一次测速结果的提示里说明，不影响测速本身。运行中切换数据目录（Android 旧版 self-hosted 存储的迁移路径）会立刻对新目录再检查一次；手动「更新 / 处理词典」成功后旧提示立即失效，切换目录后旧目录迟到的失败结论也不会覆盖新目录。CLI 不参与启动自检。

### 修复

- 追踪阶段的诊断统计（`trace_diagnostics` 的 `reason_counts`、`status_counts`、`samples`）此前由多个追踪 worker 并发写入同一批 map 与切片且未加锁：竞态下日志、失败提示和结果里的诊断数字会静默失真，极端情况还能触发 Go 的 `concurrent map write` 直接终止进程。现在写入与读取共用一把互斥锁。
- 文件测速的并发 range 请求共享同一个 HTTP 客户端，重定向回调会并发写“最后一次重定向目标”；`go test -race` 可复现，调试日志里的重定向目标可能与实际请求对不上。改为加锁记录。
- 探测 worker 异常退出（panic）此前只写调试日志，关掉 debug 时表现为“某个 IP 莫名其妙没有结果”。现在引擎会计数，并在本次探测结果的 `warnings` 里说明异常退出数量；对应 IP 仍按失败处理，其余 IP 照常跑完。

## [2.0.5] - 2026-11-12

### 变更

- 输入组统一管理 IP 模式和 COLO 筛选并保存在组档案中；新增可自托管的 Cloudflare Worker 追踪探针，并改进 COLO 地点词典的名称匹配。

- 事件节流 `probe.event_throttle_ms` 现在真正生效：运行前按该值下发进度节流，`probe.progress` 事件与阶段日志共用同一个节流窗口。此前该设置只写进调试摘要，运行时固定 100 ms。
- 追踪阶段字段改名：`probe.httping_status_code` → `trace_status_code`、`probe.httping_cf_colo` → `trace_cf_colo`、`probe.httping_cf_colo_mode` → `trace_cf_colo_mode`（对应 Go 字段 `TraceStatusCode` / `TraceCFColo` / `TraceCFColoMode`）。旧键继续兼容读取，保存时只写新键；`httping` 仍是只对 CLI `-httping` 生效的 HTTPing 模式开关。
- `stage_limits.stage3 = 0` 现在按文档默认值 `100` 处理，不再回落到旧隐藏值 `10`；`-1` 仍表示不限制（CLI 使用）。
- 自定义 Host/SNI 取消总开关 `probe.custom_host_sni`：四个字段非空即生效，留空时 Host 与 SNI 跟随 URL。旧配置显式写 `false` 时迁移会清空这四个字段，保持"关闭即不生效"的既有行为。

### 移除

- 移除无效字段 `probe.download_count` / `testCount`（Go `TestCount`）与 `probe.download_speed_sample_interval_seconds`：它们从未被运行时读取。旧 `download_count` / `testCount` 仅在迁移时作为 `stage_limits.stage3` 的兼容来源。
- 移除 `probe.thresholds.max_http_latency_ms`（`HeadMaxDelayMS`）：归一化阶段本来就会丢弃该值，运行时固定不限制。
- 移除 `probe.timeouts.stage3_ms`：文件测速超时一直由 `download_time_seconds` 决定。旧配置只有 `stage3_ms` 时按秒迁移到 `download_time_seconds`。

### 修复

- 展开输入组、输入源卡片或设置页分区时右侧会突然探出滚动条：这条滚动条占掉 15px 宽度，居中的内容整体左移、卡片里的文字重新换行，看起来整页抖一下。桌面外壳的内容滚动区改为常驻滚动条槽（`scrollbar-gutter: stable`），宽度不再随滚动条出现或消失而变化。

## [2.0.4] - 2026-10-29

2.0.3 的 GitHub Release 已撤回（原 Release 转为 draft），代码与 `v2.0.3` 标签保留在仓库中。撤回原因是文件测速实时速率读数异常（0 与尖峰交替、收尾显示 `-`），修复见下文「修复」一节，随后以 2.0.4 重新发布。

### 新增

- DNS 设置从「系统配置 → 高级 → 网络与任务 → 第一阶段」的普通字段抽成独立卡片「网络与任务 → DNS 与 ECH」，集中放 DoH 地址（含三个预设与自定义）、ECH 开关、ECH 域名和 ECH 配置；折叠标题显示当前 DoH 预设，修改沿用设置页的自动保存。
- 新增 `doh.test` 命令与「测试 DoH」按钮：用当前配置的端点解析测试主机并报告 IPv4/IPv6 数量，再按手填配置、来源主机 HTTPS RR、ECH 域名的顺序报告 ECHConfigList 来源与字节数。测试路径不回退系统 DNS，端点故障会明确报错；合法 NXDOMAIN 视为端点可用；非法 ECH 域名或 base64 配置降级为自动获取并给出警告。
- 文件测速 URL 从「探测策略 → 第三阶段」的高级专属区域提到「探测策略」顶部，普通设置里也能直接改；字段只有一份，高级设置看到的是同一处。追踪 URL 留空时仍由该地址派生 `/cdn-cgi/trace`。
- 403 与 1034 拆成两个独立开关：「屏蔽 403」（`probe.ignore_403` / `-ignore-403`，默认开启）与「屏蔽 1034」（`probe.ignore_1034` / `-ignore-1034`）分别决定两类响应的处理。屏蔽即跳过：不重试、不计入连续失败冷却；不屏蔽则按普通失败处理：按 `retry_policy` 重试并计入冷却。1034 判定优先于 403，屏蔽 403 不会连带屏蔽 1034。阶段 1 HTTPing 遇到 403 会补一次小范围 GET 读正文来区分 1034 和普通 403。
- 两种开关设置下，没测到速率的 IP 都不会进入结果：403 / 1034 只是被拒绝的原因，不是保留理由。日志里用 `reason=edge_ip_restricted` / `forbidden` 加 `note` 字段标出是哪一类，`cfip-log.txt` 打开 debug 后可按 reason 筛出这些 IP。
- 新增 `probe.edge_rejected` 事件：403 / 1034 淘汰会同时发一条不受调试开关约束的界面事件，进程面板直接显示「边缘 IP 受限 1034」或「HTTP 403 拒绝」。此前只能打开调试日志写 `cfip-log.txt` 才能在 `stage.reject` 里看到 1034 标识。

### 变更

- `probe.ignore_1034` 默认值从 `true` 改为 `false`：边缘 IP 受限不再默认跳过，而是按普通失败处理（重试并计入冷却）。旧配置里显式写入的值继续保留；升级后如需维持「不重试」的旧行为，请在设置页勾选「屏蔽 1034」或传 `-ignore-1034`。
- 结果 CSV 统一为 10 列：`IP 地址、已发送、已接收、丢包率、TCP延迟(ms)、平均速率(MB/s)、最高速率(MB/s)、地区码、追踪延迟(ms)、备注`。任务自写的 `result.csv` 与结果页「导出 CSV」从此是同一个形状（此前前者 8 列、后者 9 列且末列不同）。旧文件仍可按表头读取；追加模式下新写入的行会比旧表头多列。
- 阶段 1 HTTPing 的 403 淘汰改用 `reason=forbidden`（此前与其它状态码不匹配共用 `status_mismatch`），这样两类边缘拒绝在 `stage.reject`、`probe.edge_rejected` 和文档里用同一套名词；非 403 的状态码不匹配仍是 `status_mismatch`。
- 自定义 Host / SNI 改为默认关闭：新增 `probe.custom_host_sni` 开关，关闭时 `host_header`、`sni`、`download_host_header`、`download_sni` 一律不生效，Host 与 SNI 自动跟随 URL（追踪阶段跟随 `trace_url`），行为与只填 URL 完全一致；设置页四个输入框在开关关闭时置灰。旧配置没有该字段时，只要填过任一字段就按开启处理，升级前后请求身份不变；CLI 的 `-host` / `-sni` 传入即自动开启。

### 修复

- 设置页第一次展开或收起卡片会整页抖一下：展开动效首次开启时给所有 `.settings-mode-enter` 元素（包含全部折叠卡片）挂了 `block-size: 0 → auto` 动画，卡片会一起塌到 0 再长回来；现在这张动画只作用于切换普通/高级时新出现的分区，卡片本身只用 `::details-content` 的高度过渡，并且该过渡常开，第一次 toggle 也能平滑推开而不再硬跳。内容淡入也改为只跟随被点击的那张卡片。
- 文件测速实时速率改为最近 1 秒滑动窗口，刷新节奏与窗口对齐（`download_speed_sample_interval_ms` 默认改为 `1000`，更小的值按 1 秒执行）；读数不再在 0 与尖峰之间跳动，收尾采样也不再显示 `-`，最高速率同样取窗口速率且不会低于平均速率。

## [2.0.3] - 2026-10-29（已撤回）

### 新增

- DoH 输入源解析：新增 `probe.doh_url`（RFC 8484），同时解析输入源域名与来源 URL 主机名，A/AAAA 并行查询、4 秒预算、IPv4 优先；端点失败回退系统 DNS，合法 NXDOMAIN 不回退。DoH 客户端直连并固定 TCP；端点必须是 `https://`，非法值清空并给出配置警告。设置页提供阿里 / DoH.pub / Cloudflare 预设，CLI 为 `-doh`（留空即默认阿里 DoH）。
- 来源请求 ECH：按主机维护 TCP 传输，从同一 DoH 端点查询 HTTPS RR 的 `ech` 参数并挂到 TLS 握手，来源主机自有记录优先；无记录或被拒时回退普通传输并仍校验真实证书。新增 `probe.ech`、`probe.ech_config`、`probe.ech_domain`，CLI 为 `-ech`、`-ech-config`、`-ech-domain`。
- 新增 `probe.source_pool_limit`（默认 `65536`，上限 `1000000`）与 CLI `-pool-limit`，负 `ip_limit` 改为“展开到上限为止”。
- 下载测速并发上限从 1 提升到 16（默认仍为 1），设置页新增“并发测速 IP 数”。

### 变更

- 任务快照写盘按任务合并为每秒至多一次；结果页缓存已解码行，文件未变时不重复读取与排序。
- COLO 词典改为索引查询；HTTP/3 失效路径在进程内暂停 30 秒，避免每次探测重付 QUIC 握手代价。
- 候选池有界展开并在 stage 0 直接汇总候选、逐个来源上报进度；域名解析按次数（`limit × 4`，钳制 `1024..20000`）和 30 秒累计时长设预算，超限告警并标出截断。
- 结果页精简并默认按平均速度排序；仪表盘启动回退限定在乐观窗口内；前端只挂载当前 shell，进程条目改用稳定 key；设置页分区展开状态持久化。

### 修复

- 远端来源只走 TCP，避免慢 QUIC 握手吃满 30 秒来源超时后用过期的请求上下文回退。
- 来源遇到 429/5xx 重试一次并继续切换候选 URL；失败只更新状态文案，不再清空上一次成功读取的时间与数量；全部来源失败时补充直连提示。
- 探测阶段在后置检查通过后才计入 `completed_stages`。
- 调度器 `skip_if_active` 窗口内的 `PROBE_ALREADY_RUNNING` 记为跳过，不再让历史与下游 DNS/GitHub 状态显示失败。
- 配置写入串行化；来源状态就地更新，未知字段不丢失，缺少 `enabled` 键的来源视为启用。
- 移除事件发射器遗留的调试输出；恢复展开或重新进入设置页不再触发整页淡入。
- 桌面端上传结论的系统通知恢复发送：前端此前调用 Wails v2 的 `window.runtime` 接口，在 v3 宿主下必然抛错并只留下 `notification.desktop_failed` 日志；现在改由 Go 侧在 `upload.notification` 事件上调用 Wails v3 通知服务，主窗口隐藏在托盘时同样能收到。通知初始化失败只写 `error-log.txt`，不影响启动与测速。
- Windows 发行构建与 `task build` 补齐 Wails v3 的 `production` 标签（macOS 的 `wails3 build` 原本就会自动追加）。缺少该标签时发行包会编入 Vite 反代路径与调试开关。

## 更早版本

| 版本 | 日期 | 摘要 |
| --- | --- | --- |
| [v2.0.2](docs/release-notes/v2.0.2.md) | 2026-10-09 | 多渠道上传通知（Telegram、Webhook、钉钉、企业微信、Email）、MICS 抽样预算与下载成功数上限、Windows 系统代理、HTTP/2 超时修复、oxlint + oxfmt。 |
| [v2.0.1](docs/release-notes/v2.0.1.md) | 2026-09-20 | 修复 Android WebView 渲染进程被回收导致的进程终止，消除冷启动白屏，清理 CodeQL 告警。 |
| [v2.0.0-fix](docs/release-notes/v2.0.0-fix.md) | 2026-09-19 | 修复 bridge 通道判定、Windows WebView2 数据目录与移动端帮助提示。 |
| [v2.0.0](docs/release-notes/v2.0.0.md) | 2026-09-19 | 设置页分区帮助、前端缓存策略、启动诊断、桌面/CLI 启动模式拆分、质量门禁与文档拆分。 |

全部历史版本见 [`docs/release-notes/README.md`](docs/release-notes/README.md)。
