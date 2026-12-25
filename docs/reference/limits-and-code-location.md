# 已知限制与代码定位

> 本页属于 [参考文档](./README.md) 的一部分，汇总当前已知限制与注意事项，并提供按主题定位源码的参考表。

## 1. 已知限制与注意事项

| 项目 | 当前状态 |
| --- | --- |
| REST API | 桌面 Wails 不开放 HTTP 端口；Linux WebUI 提供 `/api/health`、`/api/command/{command}`、`/api/platform/{command}`、`/api/events/probe`、`/api/files/*` |
| DNS 推送 | DNS 读取区只读；同页的 DNS 平台自检（`dns.selftest`）只在 `cfst-selftest.<推送记录名>` 上临时写入并清理；手动结果推送、定时任务和测速后自动推送会按所选平台真实创建、更新和删除匹配记录 |
| 暂停/终止/恢复 | `probe.pause` 在可恢复安全点进入暂停等待；`probe.cancel` 取消整条任务上下文并最终发出唯一的 `probe.cancelled`；`probe.resume` 仅能唤醒可恢复暂停任务 |
| 冷却/重试 | 重试退避和连续失败冷却均响应终止；暂停会冻结剩余等待时间，恢复后继续计时；阶段 3 仍会在单 IP 时长内自动续连短文件完成或临时断流 |
| 任务历史 | 桌面、WebUI 和 Android 都会持久化任务快照和结果，并在启动时恢复最新任务；只有仍绑定当前进程/Android 原生服务的运行态可以继续，失联快照会标为 `failed/persisted_only` |
| 配置敏感信息 | JSON/ZIP 导出、WebDAV 备份和本地备份可能包含完整 Cloudflare Token、WebDAV 凭据和本地路径 |
| WebUI 文件访问 | 只能访问 `/data`、`storageRoot()` 和 `CFST_WEBUI_ALLOWED_ROOTS` 指定的受限根目录 |
| Android 导出 | Android 文件选择、导入和结果保存依赖系统 SAF；在线更新需要新旧 APK 使用同一签名 |
| Wails 生成代码 | `packages/frontend/bindings` 可能需要通过 `wails3 generate bindings -d packages/frontend/bindings ./apps/desktop` 生成 |
| 发行版平台 | GitHub Release 发布 Windows amd64 EXE（安装器与便携版）、macOS amd64/arm64 `.app.zip`、Android arm64-v8a Release APK 与 ad-hoc 签名 iOS arm64 `.ipa`（附 AltStore / SideStore `cfst-gui-ios-source.json`）；Linux amd64/arm64 WebUI 通过 GHCR 镜像发布 |
| Go 工具链 | `go.mod` 固定 `go 1.27.5`，本地与 CI/CD 均要求 Go 1.27.5 |
| 速度单位 | 后端 `downloadSpeedMb` 按 MB/s 计算；前端文案展示为 MB/s，旧字段名 `download_mbps` 仅作兼容保留 |
| 追踪延迟 | 阶段 2 GET `/cdn-cgi/trace` 的耗时会进入 `traceDelayMs`，当前结果页展示，CSV 保持旧列格式 |
| 403 / 1034 拒绝 | 403 / 1034 一律直接淘汰，不重试、不计冷却，也不会产生结果行：阶段 3 没有 `validMeasurement` 就走 `speedSet` 的丢弃分支，因此不占 `download_success_limit` 配额、不写进 CSV、不参与 `print_num` 截断。两种情况都不进结果，`stage.reject` 事件带 `reason=edge_ip_restricted` / `forbidden`、`note` 与恒为 true 的 `ignored` 字段，并按 250 ms 合并窗口批量下发不受 debug 开关约束的 `probe.edge_rejected` 界面事件（`internal/kernel/appcore/taskstate/probe_edge_rejections.go` 的 `EdgeRejectionBatchWindow`，明细在 `items` 里）。阶段 2 追踪读到 403 正文里的 1034 标记就提前淘汰，不必等到文件测速；文件测速用 GET 读正文的前 8 KB，按 1034 标记（`error code: 1034`、`Edge IP Restricted`、`errorCode: 1034`，大小写不敏感）区分 1034 与普通 403——纯文本短句与品牌错误页两种形态都要认出来 |
| IPv6 去重 | 候选池按 `/64` 去重，同一 `/64` 只保留最先出现的那个地址作为代表；主机位不同的地址视为同一网络，测速不再区分 |
| IPv6 前缀输入 | `2001:db8:1:2::/64` 这类前缀按网段基址展开，`/64` 内的主机位不参与候选生成；不带前缀的单个 IPv6 保留原地址 |
| 多端口分组 | 一条任务按 `port_policy` 拆成多个端口分组，`stage2_limit`/`stage3_limit` 对每组分别生效，因此实测样本总量可达到配置值的分组数倍；分组被取消或遇到系统性失败时不导出前面分组的结果 |
| 输入源读取并发 | 阶段 0 同时读取的输入源数量上限为 4（`internal/kernel/appcore/sources/sources.go` 的 `sourcePrepareConcurrency`）：源之间没有依赖，串行会让阶段 0 的耗时变成各源之和；限流是为了避免同 host 的多个源并发触发 429。读取完成后仍按输入源顺序合并，条目、警告与 fatal 错误的顺序和串行实现一致。并发只按总槽位限制、不区分 host：若日志里出现同 host 的 429，先把常量降到 2，仍不够再引入按 host 的串行。任务取消时阶段 0 立即返回，不等在途源跑完（单个源 HTTP 超时默认 30 秒），在途源自行退出且不再发进度。单个源内 panic 只让该源失败（`读取异常中断`），不会拖垮整进程 |
| 输入源预览 | 预览不占用任务通道，可以在有任务运行时执行；预览不写入任务历史，不取消正在运行的任务。MICS 预览有 5 分钟内部超时，普通预览受输入源 HTTP 超时约束 |
| 输入源 DoH | 仅查询 A/AAAA 和 HTTPS RR，单次查询超时 4 秒；端点必须是 `https://`，固定 TCP，仅跟随显式配置的 `HTTPS_PROXY`/`NO_PROXY` 环境变量（不读 Windows 系统代理）。DoH 端点自身的主机名仍由系统 DNS 解析（bootstrap），有效 NXDOMAIN 不会回退系统 DNS |
| 输入源 ECH | 受 `ech`（默认 `true`）控制，关闭后既不查 HTTPS RR 也不尝试 ECH；配置来源优先用手填的 `ech_config`，留空才用 `doh_url` 的 HTTPS RR 自动获取：先查来源主机自己的记录，主机没有 `ech` 参数时用 `ech_domain`（默认 `cloudflare-ech.com`）的记录，该记录每次任务只查一次（自动路径只能读直接携带的 `ech` 参数，不跟随别名模式的 Target），每个主机每次任务也只取一次配置、不按 TTL 刷新（输入源是并发读取的，同一主机首次触达时可能有多次并发查询，随后即命中缓存）。ECH 被拒绝、或因服务端忽略扩展而返回公开名证书/告警时回落到普通 TLS 重试一次，同一主机后续不再尝试；纯网络失败（拨号、读写超时）不会重试，避免把不可达主机的耗时翻倍 |

## 2. 代码定位参考

| 主题 | 文件 |
| --- | --- |
| 应用启动入口 | `apps/desktop/main.go` + `internal/adapters/desktop/run.go`；`apps/webui/main.go` + `internal/adapters/webui/run.go` |
| 资源注入与嵌入 | `apps/desktop/resources.go`、`apps/webui/resources.go`、`packages/frontend/assets.go`、`build/assets*.go`、`internal/adapters/host/resources.go` |
| Wails 窗口和绑定 | `internal/adapters/desktop/gui.go`、`internal/adapters/desktop/app.go` |
| Linux WebUI API | `internal/adapters/webui/server.go`、`internal/adapters/webui/event_hub.go`、`internal/adapters/webui/app.go` |
| 共享业务命令与有状态 Service | `internal/kernel/appcore/service.go`、`internal/kernel/appcore/invoke.go` |
| 配置归档和 WebDAV | `internal/kernel/appcore/archive_service.go`、`internal/kernel/domain/archivecore/` |
| 储存布局和档案 | `internal/kernel/appcore/contracts/storage_layout.go`、`internal/kernel/appcore/sources/profiles.go` |
| 输入源读取和 MICS抽样 | `internal/kernel/appcore/source_service.go`、`internal/kernel/appcore/sources/source_entries.go`、`internal/kernel/appcore/sources/source_mcis.go` |
| 输入源 DoH / ECH 解析 | `internal/kernel/domain/dns/doh/`、`internal/kernel/appcore/sources/source_http.go`、`internal/kernel/infra/httpclient/client.go` |
| COLO 字典 | `internal/adapters/host/colo_dictionary.go`、`internal/kernel/domain/probe/colodict/` |
| 共享事件与双端传输 | `internal/kernel/appcore/contracts/events.go`、`internal/adapters/desktop/probe_events.go`、`internal/adapters/webui/probe_events.go` |
| 前端 bridge 与适配器 | `packages/frontend/src/lib/bridge.ts`、`packages/frontend/src/lib/bridge/`、`packages/frontend/src/lib/client/`、`packages/frontend/src/lib/adapters/` |
| 前端页面编排 | `packages/frontend/src/App.vue` |
| 任务看板 UI | `packages/frontend/src/views/DashboardView.vue` |
| 输入源 UI | `packages/frontend/src/views/SourcesView.vue` |
| 系统配置 UI | `packages/frontend/src/views/SettingsView.vue`、`packages/frontend/src/components/settings/` |
| DNS 读取页 UI | `packages/frontend/src/views/DnsView.vue` |
| HTTP 请求配置 | `internal/kernel/infra/httpcfg/profile.go`、`internal/kernel/domain/probe/task/request_profile.go` |
| TCPing | `internal/kernel/domain/probe/task/tcping.go` |
| 追踪探测 | `internal/kernel/domain/probe/task/head.go`、`internal/kernel/domain/probe/task/colo.go` |
| 下载测速 | `internal/kernel/domain/probe/task/download.go` |
| CSV 和结果输出 | `internal/kernel/infra/utils/csv.go` |
| Android / iOS bridge | `apps/android/app/src/main/java/io/github/axuitomo/cfstgui/CfstPlugin.kt`、`apps/ios/App/App/CfstPlugin.swift`、`apps/android/bridge/mobileapi/` |
| 在线更新 | `internal/adapters/host/update.go`、`.github/workflows/release.yml`、`scripts/build/build-release.sh` |
