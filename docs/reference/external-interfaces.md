# 外部接口与输入输出

> 本页属于 [参考文档](./README.md) 的一部分，说明主程序对外部 HTTP 与第三方 API 的调用，以及整体输入、输出形态。WebUI HTTP API 见 [接口契约](./api-contracts.md#2-webui-http-api)。

## 1. 外部 HTTP 与第三方 API

### 1.1 主程序外部 HTTP 请求

| 用途 | 方法 | 地址 | 调用位置 |
| --- | --- | --- | --- |
| 版本检查 | `GET` | `https://api.github.com/repos/axuitomo/CFST-GUI/releases/latest`，直连 GitHub API，不使用环境代理 | `internal/adapters/host/host.go`、`internal/adapters/host/update.go` |
| 更新 manifest | `GET` | 仅直连 GitHub 官方 HTTPS 地址（`github.com` / `api.github.com` / `*.githubusercontent.com`）与同系列官方重定向，不使用加速镜像和环境代理 | `internal/adapters/host/update.go`、`apps/android/app/src/main/java/io/github/axuitomo/cfstgui/AndroidUpdateRelease.kt` |
| 更新包下载 | `GET` | GitHub Release 资产下载地址；直连并发尝试 GitHub 加速候选链，不使用环境代理，强制校验官方 64 位 SHA256 | `internal/adapters/host/update_download.go` |
| 输入源 URL 读取 | `GET` | 用户配置的输入源 URL；GitHub Raw 可兜底到 `https://cdn.jsdelivr.net/gh/...`；预览、抓取和测速任务准备阶段属于 IP 池阶段，读取时跟随系统代理（Windows Internet 设置中的手动代理与绕过列表，未配置时回退 `HTTP_PROXY`/`HTTPS_PROXY` 等环境变量），并固定走 TCP（不尝试 HTTP/3） | `internal/kernel/appcore/sources/source_content.go`、`internal/kernel/appcore/probe_sources.go` |
| 输入源 DNS 解析 | `POST` / `GET` | 默认把 A/AAAA 查询发给 `probe.doh_url`（默认 `https://dns.alidns.com/dns-query`，RFC 8484，`application/dns-message`）；固定 TCP，仅跟随显式配置的 `HTTPS_PROXY`/`NO_PROXY` 环境变量（不读 Windows 系统代理）；端点失败时回退系统 DNS。同一端点还查询 HTTPS RR（类型 65），把 `ech` 参数用于来源 HTTPS 请求的 ECH（RFC 9849）：先查来源主机自己的记录，没有时查 `probe.ech_domain`（默认 `cloudflare-ech.com`，每次任务一次）；手填 `probe.ech_config` 时改用该配置、不发这些 HTTPS RR 查询，期间不额外连接第三方 | `internal/kernel/domain/dns/doh/`、`internal/kernel/appcore/sources/source_http.go`、`internal/kernel/infra/httpclient/client.go` |
| 阶段 2 追踪探测 | `GET` | 默认从文件测速URL派生 `/cdn-cgi/trace`，可由 `trace_url` 覆盖；`trace_url` 也可指向自建探针（[`apps/probe-worker`](../../apps/probe-worker/README.md)）的 `/trace`，只依赖其中的 `colo=` 行 | `internal/kernel/domain/probe/task/head.go`、`colo.go` |
| 下载测速 | `GET` | 默认 Cloudflare 官方端点 `https://speed.cloudflare.com/__down?bytes=99999999`（`bytes` ≥ `100000000` 会被 403 拒绝），可由桌面配置覆盖，阶段 3 不再访问 `/cdn-cgi/trace` | `internal/kernel/domain/probe/task/download.go` |
| MICS抽样探测 | `HEAD` | `https://<target-host>/cdn-cgi/trace` 或解析后的路径 | `internal/kernel/domain/probe/mcis/probe/trace.go` |
| Cloudflare DNS | `GET`/`POST`/`PUT`/`DELETE` | `https://api.cloudflare.com/client/v4/zones/{zone_id}/dns_records`；直连，不跟随系统代理 | `internal/kernel/appcore/cloudflare_service.go`、`internal/kernel/domain/dns/cloudflarecore/` |
| WebDAV 备份 | `HEAD`/`PUT`/`GET` | 用户配置的 WebDAV URL + `remote_path`；直连，不跟随系统代理 | `internal/kernel/appcore/archive_service.go`、`internal/kernel/domain/archivecore/` |
| COLO 字典更新 | `GET` | 默认 geofeed URL 或用户传入 `source_url`；locations/country 辅助映射源走 GitHub 直连加速候选链，并合并 `https://www.baipiao.eu.org/cloudflare/locations` 作为备用命名源（Ashburn、Dallas 这类城市名），按 `国家+城市` 去重、主源优先，失败只产生告警 | `internal/adapters/host/colo_dictionary.go`、`apps/android/bridge/mobileapi/colo_dictionary.go` |

说明：

- 桌面 Wails 模式不提供本地 HTTP 端口；WebUI 入口（`apps/webui/`）会启动 `/api/*` HTTP API。
- Wails bridge 不是 HTTP REST API，而是桌面运行时内的 JS 到 Go 调用；WebUI API 见 [接口契约](./api-contracts.md#2-webui-http-api)。
- 追踪探测、下载测速和 MICS抽样会通过自定义 Dial 目标让请求命中指定 IP。
- 后端 HTTP 出口统一走 `internal/kernel/infra/httpclient`；默认优先尝试 HTTP/3，失败后回退到 TCP 上的 HTTP/1.1/2，非安全写操作不做跨协议重试。探测按 IP 建立一次性客户端，因此 HTTP/3 失败状态按进程共享：任一来源的 QUIC 失败会把 H3 暂停 30 秒，期间新建的客户端不再创建 QUIC 传输，直接走 TCP；只有 30 秒窗口到期才恢复，已在途的 H3 成功不会提前解除暂停（否则 UDP 仍然不通时每个新客户端又会先付一次握手）。Linux ARM 和 Android 上 `auto` 会直接使用 TCP，避免首个 IP 先付一次 QUIC 握手超时。追踪探测与来源抓取一样固定走 TCP：都是小文本请求，HTTP/3 没有收益，QUIC 握手失败却会吃满追踪超时，让 TCP 回退拿到的 context 已经过期。
- 阶段 3 测速 GET 会追加随机测速参数，并设置 `Cache-Control: no-store` / `Pragma: no-cache`；同时校验响应长度、Range 与可用的 Digest/MD5/SHA256 头。文件测速仅跟随同源重定向，并通过 Content-Type 与内容嗅探拒绝 HTML 默认页、nginx 管理面板或登录页。Cloudflare DNS、GitHub Release、更新包下载和签名 URL 不追加随机参数。
- Host Header、SNI、User-Agent、TLS 校验和调试抓包目标由 `internal/kernel/infra/httpcfg` 统一处理；抓包目标仅在调试开启且 `debug_capture_enabled=true` 时覆盖拨号地址。`verify_tls_certificate` 默认关闭，只作用于追踪和文件测速；远端来源抓取、更新包、COLO 词典下载和 Cloudflare DNS API 客户端始终校验证书，更新包的 SHA256 因此不会来自可被中间人伪造的通道。

### 1.2 DNS API

当前产品通过 GUI/WebUI/Android 的 DNS 读取页直接调用所选平台的 DNS 列表 API（Cloudflare、DNSHE、阿里云 DNS、DNSPod），不再维护外置示例脚本入口。DNS 读取页只执行查询；创建、更新和删除由手动结果推送、定时任务 DNS 推送和测速后自动推送按所选平台触发，下表只列出 Cloudflare 的接口地址。

| 用途 | 方法 | 地址 | 调用位置 |
| --- | --- | --- | --- |
| 查询 DNS 记录 | `GET` | `https://api.cloudflare.com/client/v4/zones/{ZONE_ID}/dns_records` | `internal/kernel/appcore/cloudflare_service.go`、`internal/kernel/domain/dns/cloudflarecore/` |
| 创建 DNS 记录 | `POST` | `https://api.cloudflare.com/client/v4/zones/{ZONE_ID}/dns_records` | `internal/kernel/appcore/cloudflare_service.go`、`internal/kernel/domain/dns/cloudflarecore/` |
| 更新 DNS 记录 | `PUT` | `https://api.cloudflare.com/client/v4/zones/{ZONE_ID}/dns_records/{DNS_RECORD_ID}` | `internal/kernel/appcore/cloudflare_service.go`、`internal/kernel/domain/dns/cloudflarecore/` |
| 删除 DNS 记录 | `DELETE` | `https://api.cloudflare.com/client/v4/zones/{ZONE_ID}/dns_records/{DNS_RECORD_ID}` | `internal/kernel/appcore/cloudflare_service.go`、`internal/kernel/domain/dns/cloudflarecore/` |

## 2. 输入与输出

### 2.1 输入

| 输入类型 | 说明 |
| --- | --- |
| 桌面输入源 | URL、本地文件、手动输入，支持 `traverse` 和 `mcis` |
| 桌面/WebUI 配置 | `desktop-config.json` 中的 `probe`、`export`、`backup`、`cloudflare`、`sources`、`ui` |
| Android 配置 | `mobile-config.json`，结构与桌面配置快照保持同构 |
| 配置归档 | JSON 或 ZIP 配置包，包含配置快照和 source profiles |
| IP 列表文件 | 默认 `ip.txt`，也支持 `ipv6.txt` 或自定义文件 |
| WebUI 请求 | `/api/command/{command}` JSON payload、`/api/platform/{command}`、SSE 订阅和受限文件路径 |

### 2.2 输出

| 输出类型 | 说明 |
| --- | --- |
| GUI 任务看板 | 展示任务状态、进度、警告、过程追踪和导出历史 |
| 当前结果页 | 展示本次测速结果、排序过滤、单条重测和导出位置 |
| Wails/SSE/Capacitor 事件 | `probe:event` 推送预处理、进度、导出、完成、终止、失败和暂停等待事件 |
| CSV 文件 | 默认 `result.csv`，可通过桌面配置修改 |
| 配置文件和归档 | `desktop-config.json`、`source-profiles.json`、JSON 导出和 ZIP 归档 |
| 调试日志 | 开启调试时写入 `cfip-log.txt`，默认 JSONL，可选自由格式文本 |
| Cloudflare DNS | DNS 页可读取线上记录；手动结果推送、定时任务和测速后自动推送可覆盖匹配记录 |
| 发行版安装包 | GitHub Release 输出 Windows、macOS（`darwin-amd64` / `darwin-arm64`）、Android 和 ad-hoc 签名 iOS（`cfst-gui-ios-arm64.ipa` 与 `cfst-gui-ios-source.json`）资产及 `cfst-gui-update-manifest.json`；清单每个资产带 `min_os_version`，iOS Source JSON 的版本条目带 `minOSVersion`，各平台最低支持版本见 [deployment.md](../guide/deployment.md) 的「平台最低要求」 |

结构化调试日志每行是一条 JSON 事件，固定包含 `ts`、`level`、`event`，并在探测任务中携带 `task_id` 和阶段字段。自由格式日志使用 `debug_log_format` 中的 `{field}` 占位符从同一份脱敏后的顶层事件字段渲染文本行，默认模板为 `{ts} [{level}] {event} task={task_id} stage={stage} {message}`。`debug_log_verbosity=detailed` 保持现有完整事件，核心事件为 `probe.start`、`stage.start`、`stage.complete`、`probe.export`、`probe.complete`、`probe.failed`，并可包含 `stage.detail` 中间细节；`debug_log_verbosity=simple` 只记录 `probe.start`、`stage.complete`、`probe.export`、`probe.complete`、`probe.failed`。

常见字段包括 `stage`、`message`、`duration_ms`、`counts`、`config`、`source`、`ip`、`colo`、`tcp`、`head`、`get`、`reason`、`error`。日志会脱敏 API Token、Telegram Bot Token、Authorization、Cookie、密码、Secret 以及 URL query 中疑似 token/signature/auth 的参数；调试日志和诊断包导出也会再次清理历史日志中嵌入 URL 路径的 Telegram Bot Token，诊断配置摘要不会包含 Telegram Bot Token 或聊天 ID。

当前产品不会生成外置示例脚本文件；导出结果、配置归档和调试日志均通过 GUI/WebUI/Android 流程管理。
