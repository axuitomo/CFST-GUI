# 功能与运行链路

> 本页属于 [参考文档](./README.md) 的一部分，说明 CFST-GUI 的功能总览和主要运行链路。接口契约、配置结构等见参考文档入口的文档地图。

## 1. 功能总览

### 1.1 桌面 GUI

无参数运行时，程序启动 Wails 桌面 GUI。前端由 Vue 3 + Vite + Tailwind CSS 构建，后端由 Go 绑定 `App` 实例给 Wails。

桌面端主要页面如下：

| 页面 | 功能 |
| --- | --- |
| 任务看板 | 启动探测任务、展示进度、事件过程、警告和导出历史 |
| 当前结果 | 展示当前测速任务的结果表格、移动端结果卡片、排序过滤和导出位置；顶部工具栏可切「本次结果 / 近 1 / 7 / 15 / 30 天 / 全部」，每次结果落地都会写入后端存储的结果历史（`result-history.json`：保留 30 天、最多 12000 条，写入时滚动清理，同批次按行合并；桌面与 WebUI 共用同一份，Android 用自己私有目录的那份），跨批次范围默认按 IP（多端口场景按 IP:Port）保留最新一次记录，可关掉「合并重复 IP」看原始明细；「国家/地区」筛选器按当前范围去重后的数据集动态生成选项并标注命中数，与 IP 版本、排序条件取交集。表格「国家/地区」列头的 SVG 按钮循环切换中文名称/地区代码，口径同样存 `localStorage`；工具栏「复制 IP」支持全部 / Top 5 / 10 / 15 / 自定义条数（设置持久化），按当前筛选与排序逐行输出并去重，CSV 导出也走同一份筛选结果 |
| 输入源 | 管理 URL、本地文件、手动输入三类 IP 来源 |
| 系统配置 | 保存 Cloudflare、导出、探测策略、DNS 解析与 ECH、高级 HTTP 和调试参数 |
| DNS 读取 | 通过所选平台（Cloudflare、DNSHE、阿里云 DNS、DNSPod）的 API 读取当前域名、当前配置记录或指定子域名记录；页面本身不执行推送。输入源解析用的 `probe.doh_url` 与 ECH 三项在「系统配置 → 高级 → 网络与任务 → DNS 与 ECH」维护，并可就地测试端点解析与 ECH 获取结果 |

### 1.2 桌面测速

桌面、WebUI 和 Android 均由 `internal/kernel/appcore.Service` 持有任务运行时，并通过 `internal/kernel/domain/probe/probecore.RunProbeStages` 执行阶段 1/2/3 的共享编排。输入源准备、事件、任务持久化、上传和普通文件生成均由共享核心负责；平台层只负责传输、桌面路径交互和 Android SAF 发布。

| 功能 | 当前行为 | 关键代码 |
| --- | --- | --- |
| 阶段 0 IP池 | 读取输入源、清洗并展开候选 IP/CIDR/域名，并推送 `probe.preprocessed` | `internal/kernel/appcore/source_service.go`、`source_entries.go` |
| 阶段 1 TCP测延迟 | 强制执行 TCP 建连测速，`delayMs` 定义为 TCP 平均延迟 | `internal/kernel/domain/probe/task/tcping.go`、`internal/kernel/domain/probe/probecore/stage_workflow.go` |
| 阶段 2 追踪探测 | 对 TCP 通过候选执行 GET `/cdn-cgi/trace`，默认并发 6，最大并发 100，用于筛选和地区码 | `internal/kernel/domain/probe/task/head.go`、`internal/kernel/domain/probe/task/colo.go` |
| 阶段 3 文件测速 | `full` 策略追加文件下载测速，可按配置使用受限并发；下载时间按单 IP 生效 | `internal/kernel/domain/probe/task/download.go`、`internal/kernel/domain/probe/probecore/stage_workflow.go` |
| 阈值过滤 | 支持 TCP 延迟上限/下限、丢包率上限（硬上限 100%，默认 15%）、下载速度下限 | `internal/kernel/domain/probe/probecore/probe_config.go`、`stage_workflow.go` |
| 地区码识别 | 追踪响应 body `colo=XXX` 优先，`CF-RAY` 正则备用，并兼容 CloudFront、Fastly、Gcore、CDN77、Bunny 响应头 | `internal/kernel/domain/probe/task/colo.go` |
| 403 / 1034 处理 | 没有开关：阶段 2 追踪与阶段 3 文件测速遇到 403 一律直接淘汰该 IP，不重试、不计入连续失败冷却，也不会进结果。阶段 2 读到 403 正文里的 1034 标记（`error code: 1034`、`Edge IP Restricted`、`errorCode: 1034`，大小写不敏感，Cloudflare 边缘 IP 受限）会提前淘汰，不再进入文件测速——但 1034 是 zone 级响应，默认追踪 URL 落在 Cloudflare 官方 zone，该 zone 不返回 1034，只有把 `trace_url` 填成自己站点的 `/cdn-cgi/trace` 时阶段 2 才可能命中；阶段 3 打的是 `url`，同样要指向真实站点才可能看到 1034。日志用 `reason=edge_ip_restricted` / `forbidden` 加 `note` 区分，界面进程面板另外收到 `probe.edge_rejected` 事件（不需要打开调试日志），该事件按 250 ms 窗口合并、明细在 `items` 里 | `internal/kernel/domain/probe/task/head.go`、`trace_filter.go`、`download.go`、`internal/kernel/infra/utils/csv.go` |
| CSV 导出 | 默认导出 `result.csv`，可配置目标目录和文件名；任务自写文件与结果页导出/GitHub 导出共用同一套表头（默认 `separate_column` 为 12 列含「测速端口」，`same_column` 为 11 列），列定义见 [配置与数据结构](configuration-and-data.md#4-结果-csv) | `internal/kernel/infra/utils/csv.go`、`internal/kernel/domain/github/githubcore/github.go`、`internal/kernel/appcore/probe_service.go` |
| 请求身份 | 支持自定义 User-Agent；Host Header / SNI 四个字段非空即生效，留空时 Host 与 SNI 自动跟随 URL；调试拨号目标可单独启用/关闭 | `internal/kernel/infra/httpcfg/profile.go`、`internal/kernel/domain/probe/task/request_profile.go` |

### 1.3 输入源管理

输入源随桌面配置保存，每个来源可独立设置启用状态、类型和 IP 处理模式（候选数量不再按来源设限，统一由 `probe.source_pool_limit` 约束）。内容会按行清洗，跳过空行和 `#` 注释；行内 `#` 后的备注会被丢弃，再从主体内容中提取 IP/CIDR 或域名。域名默认用系统本地 DNS、配置 `probe.doh_url` 后改用 DoH 解析为 A/AAAA 后参与测速；域名查询有次数预算（按候选池上限×4 推导，1024~20000）与累计耗时预算（默认 30 秒），用尽后跳过剩余域名并在警告中说明，避免大份失效域名让阶段 0 长时间无响应。

| 输入源类型 | 字段 | 读取方式 |
| --- | --- | --- |
| `url` | `url` | 使用 HTTP GET 读取远程 IP 列表；可省略协议，默认按 `https://` 处理 |
| `file` | `path` | 使用本地文件路径读取 IP 列表 |
| `inline` | `content` | 使用文本框中的手动输入内容 |

候选 IP 处理模式：

| 模式 | 行为 |
| --- | --- |
| `traverse` | 解析 IP/CIDR/域名，按顺序展开 CIDR，并按候选池上限截断；单源候选池上限由 `probe.source_pool_limit` 决定，默认 65536，最大 1000000 |
| `mcis` | 界面显示为 MICS抽样，将 IP/CIDR/域名解析后的候选转换为 CIDR 输入，先通过内置抽样搜索引擎和可选 IATA COLO 白名单筛选候选，再交给 CFST 做最终测速 |

### 1.4 探测策略

桌面端配置中有两个主要策略：

| 策略 | 说明 |
| --- | --- |
| `fast` | 执行阶段 0/1/2：IP池、TCP测延迟、追踪探测，跳过文件测速 |
| `full` | 默认策略，执行阶段 0/1/2/3：在追踪通过后追加文件测速 |

设置页把三个阶段和 MICS 抽样各折叠成一行摘要：收起时读得到端口、并发、延迟区间、丢包上限、有效状态码、地区码白黑名单、单 IP 测速时长、速率依据、目标 IP 数、展示数量、第一/第二速率，以及 MICS 的预算与并发（自动显示推导值、手动显示具体数值）；展开才出现该块字段。展开区内单位以内嵌后缀呈现，0 值字段显示「不限制」；丢包率按整数百分比填写（配置仍存 0~1 小数）；延迟上下限合并为区间并在下限不小于上限时标红；阶段1 超时小于延迟上限时给出警告条。第二阶段按准入与 COLO 策略、追踪请求配置、地区码过滤三段排列，地区码为标签容器（回车/逗号添加、点 × 删除、可套用预设）；追踪有效状态码固定显示 200，不再提供 0/204 选项。第三阶段直接展开全部测速与结果参数（按行分组并以留白和分割线隔开，不再折叠「底层调优」二级面板）。极速模式下第三阶段整块不渲染，摘要标注「已跳过」。字段与配置键未变。
阶段 1 TCP 默认发包 4 次，启用跳过首包时首包不计入平均延迟和丢包统计。当前结果页、前端 `tcp_latency_ms` 和 CSV 延迟列只展示 TCP 平均延迟；阶段 2 追踪延迟通过 `traceDelayMs` / `trace_latency_ms` 提供给 UI，CSV 保持旧列格式。

阶段 2 追踪探测使用独立并发闸门，默认并发为 6，可设 1 到 100。旧配置中 `concurrency.stage2` 超过 100 时会归一化为 100。阶段 3 文件测速只在 `full` 策略运行，外层文件测速并发由 `concurrency.stage3` 控制，默认 1、最大 16（默认值保证测量口径，调大会在对大列表缩短总耗时的同时让并发下载互相抢带宽）；单 IP 内部默认使用 4 个 HTTP Range GET 分片聚合测速，服务端不支持 Range 时回退完整流式 GET。文件测速在单 IP 时长内遇到 EOF、短文件完成或临时断流时会自动对同一 IP 续连，并累计预热后的有效测量窗口。下载协议 `auto` 在 Linux ARM 和 Android 上会回退到 `tcp`；Android 的明文策略仅作用于 Java/WebView 网络栈，Go 原生测速引擎仍可访问明文 `http://`，但配置归一化会给出建议 warning（建议改用 `https://`）。

高级参数包括 TCP并发线程、测速上限、单 IP 下载测速时间、下载预热时间、GET 分片并发、下载协议、下载缓冲、端口、追踪 URL、User-Agent、自定义 Host/SNI 四个字段、通用请求 Headers、地区码过滤、调试抓包开关和目标等；追踪有效状态码固定 200 不再可调。文件测速 URL 在「探测策略」里同样可改。旧配置中的 `download_count` 仅作为 `stage_limits.stage3` 的兼容读取来源；`stage_limits.stage3` 仍是完整模式进入文件测速的候选上限。

### 1.5 DNS 读取页与推送链路

系统配置中提供独立 Cloudflare 配置卡片，包含启用开关、API Token、Zone ID、记录名、TTL、代理开关、备注、Top N 和分流规则；旧配置中的记录类型字段继续兼容读取。

当前实现行为：

- 桌面和移动端通过后端读取 DNS 记录：不传 `provider_id` 时沿用旧路径，只读顶层 Cloudflare 配置；传 `provider_id` 时可切换到设置页已保存的任一平台（Cloudflare、DNSHE、阿里云 DNS、DNSPod），凭据与记录名未补全的平台会返回配置错误而不是空结果。
- `listDnsRecords()` 可读取所选平台的域名全部记录、当前配置记录名、全部分流规则记录名，或指定子域名/记录名，并可按 A/AAAA 类型筛选后返回 `DnsRecordSnapshot`；平台支持服务端筛选时下推条件，其余平台在本地按记录名与类型过滤。`scope` 取 `zone`、`configured`、`routes`、`custom`。
- 「当前配置记录」卡片自带读取来源切换（主记录名 / 分流规则记录名），选择写入浏览器 `localStorage`，重启后保持。`configured` 的优先级是记录名称 > 第一个启用的分流域名：记录名称为空时退回第一条启用规则的记录名，所以只配了分流规则的 Cloudflare 配置也能读取；`routes` 一次读取全部启用规则的记录名（去重），在整域记录上本地过滤。
- 指定子域名支持只填一级子域名：例如输入 `test`，按当前 Zone 模糊匹配 `test.<ZONE>`。读取结果会回报 `zone_name`，页面据此显示补全后的完整记录名；Zone 未知时（例如刚切换平台还没读过）只提示按记录名精确匹配。
- DNS 读取页只调用读取接口，不创建、更新或删除记录。
- `pushDnsRecords()` 用于手动结果推送、定时任务和测速后自动推送；它会将输入 IP 归一化并按地址族分组，IPv4 覆盖同步 A 记录，IPv6 覆盖同步 AAAA 记录。
- TTL 仅支持 60、300、600 秒三档，默认 300 秒；旧配置中的自动 TTL `1` 会归一化为 300 秒。
- 推送操作不是 dry run；启用前应确认记录名、TTL、代理开关、备注、分流规则和 Top N，避免覆盖生产记录。

### 1.6 配置、档案与更新

系统配置页同时承担应用信息、应用数据目录状态、导出目录、备份还原、在线更新和高级探测参数管理。

| 功能 | 当前行为 | 关键代码 |
| --- | --- | --- |
| 应用数据目录 | 默认使用 `os.UserConfigDir()/CFST-GUI`，旧 `storage_dir` 只用于一次性迁移；支持 `CFST_GUI_PORTABLE_ROOT` 便携模式 | `internal/adapters/host/storage.go` |
| 输入组 | `source-profiles.json` 保存输入组，切换档案会写回当前输入源配置 | `internal/kernel/appcore/source_profiles_service.go`、`sources/profiles.go` |
| 配置导入导出 | JSON 导出包含配置快照、source profiles、storage 状态；ZIP 归档内固定包含 `cfst-gui-config.json` | `internal/kernel/appcore/config_export_service.go`、`archive_service.go` |
| WebDAV 备份 | 使用 `HEAD` 测试连接、`PUT` 覆盖远端配置包、`GET` 拉取并导入配置包 | `internal/kernel/appcore/archive_service.go`、`internal/kernel/domain/archivecore/` |
| COLO 字典 | 界面入口在“设置 → 通用设置 → COLO 词典”，支持查看字典状态、拉取 Cloudflare geofeed 原始数据和辅助映射源（GitHub 主源 + 备用城市命名源，合并去重），再本地处理，供输入源 COLO 过滤和 MICS抽样使用；只按城市名命中的结果会用 colo 所在国家校验，避免同名城市跨国家误配；辅助映射源复用在线更新的直连加速候选链；桌面端、WebUI 与 Android 启动时若三份本地 COLO 文件（综合 / IPv4 / IPv6）有任何一份缺失或读不出来会自动补一份（本地已有 GEOFEED 时只重建、不下载），失败只写日志并在下一次测速提示里说明 | `internal/adapters/host/colo_dictionary.go`、`internal/kernel/appcore/colo_warmup.go`、`internal/kernel/domain/probe/colodict/` |
| 在线更新 | 直连 GitHub 官方 HTTPS 地址检查 GitHub Releases latest 并读取 `cfst-gui-update-manifest.json`（禁止元数据走第三方镜像或跳转到非官方主机）；按平台资产下载更新包时可直连并发尝试 GitHub 加速候选链（`ghproxy.vip`、`gh.3w.pm`、`gh.ddlc.top` 和原始 GitHub Release 地址），全程不读取环境代理，并强制通过官方提供的 64 位 SHA256 校验后才允许自动下载或安装 | `internal/adapters/host/update.go` |

## 2. 运行链路

### 2.1 GUI 启动链路

```text
apps/desktop/main.go main()
  -> desktop.Run(os.Args[1:], runtimeResources())
  -> runGUI()
  -> wails.Run(...)
  -> Bind: App
  -> frontend 通过 App.Invoke / WebUI command API / Capacitor Invoke 调用共享命令
```

关键点：

- `apps/desktop/main.go` 是桌面薄入口，`packages/frontend/assets.go` 与 `build/assets*.go` 分别提供嵌入静态界面和图标资源，维持 `//go:embed` 可用路径。
- `internal/adapters/desktop/run.go` 初始化宿主资源后直接进入 `runGUI()`；WebUI 则由独立入口 `apps/webui/main.go` 经 `internal/adapters/webui/run.go` 启动 `--healthcheck` 或 `runWebUI()`。
- `internal/adapters/desktop/gui.go` 接收注入的 `packages/frontend/dist` 资源，并把 `desktop.App` 绑定给 Wails。
- 前端通过 `packages/frontend/src/lib/bridge.ts` 与 `packages/frontend/src/lib/adapters/desktop/` 封装 Wails 调用和事件监听，优先使用 `window.go.desktop.App` / `window.go.app.App`，并兼容 `window.go.main.App`。

### 2.2 桌面探测链路

```text
App.vue launchProbe()
  -> bridge.startProbe(payload)
  -> App.Invoke("probe.start", payloadJSON)
  -> appcore.Service.StartProbe(...)
  -> appcore.Service 准备输入源
  -> emitter: probe.preprocessed(stage0_pool)
  -> appcore.Service.RunProbe()
  -> stage1_tcp: task.NewPing().Run().FilterDelay().FilterLossRate()，丢包率默认 <=15%，最高可配置到 <=100%
  -> stage2_trace: task.TestTraceAvailability()
  -> stage3_get: task.TestDownloadSpeed(...) 仅 full 策略运行
  -> appcore.Service 生成 CSV、结果与任务快照
  -> emitter: probe.partial_export
  -> 测速后 Cloudflare/GitHub 推送与通知（启用时）
  -> emitter: probe.completed
  -> bridge 缓存 taskSnapshots / taskResults
  -> App.vue 刷新看板、当前结果页和自动推送/导出状态
```

MICS 抽样使用 TCP 上的 HTTPS 探测，并保留 `TotalMS`、`ConnectMS`、`TLSMS`、`TTFBMS`、COLO 和前缀成功统计。全局测速端口为 443 时，主流程直接把这些结果作为阶段 1 测量，按 `TotalMS` 初排并跳过同一候选的重复 TCP 测速；自定义端口仍执行对应端口的 TCP 测速。普通 IP 池和 MICS 候选均对 IPv6 按 `/64` 去重，每个 `/64` 只保留一个候选；被去掉的候选数（含单个输入源内部的重复）计入阶段 0 的「过滤」，`#端口` 跟随保留下来的那条候选。若 TCP 阶段没有可用候选，流程会在 `stage1_tcp` 明确结束；若追踪阶段没有候选，则在 `stage2_trace` 结束且不启动文件测速。

任务从输入源准备开始持有同一个可取消上下文。前端调用 `stopProbe({mode: "cancel"})` 后，URL/DNS/MICS 输入准备、TCP/追踪/下载请求、重试与冷却等待、CSV 导出、测速后推送都会观察终止信号；终止路径发出 `probe.cancelled`，不会继续发出 `probe.completed` 或按 `probe.failed` 发送失败通知。`mode=pause` 会在输入源、探测、导出、推送提供方、结果持久化和终态提交的安全点阻塞，重试与冷却的剩余等待时间在暂停期间不会继续消耗；Cloudflare 覆盖推送等不可回滚写操作会完成当前安全步骤后再进入暂停。

### 2.3 输入源预览和抓取链路

```text
App.vue inspectSource()
  -> previewSource()
  -> Invoke("source.preview")
  -> appcore.Service.inspectSource()
  -> appcore.LoadSourceContentContext()
  -> appcore.BuildSourceEntriesWithConfig()
  -> 可选 MICS抽样搜索
  -> 返回 preview_entries、source_status、summary
```

共享命令仍保留 `source.fetch`：它会持久化 `last_fetched_at`、`last_fetched_count` 和 `status_text`。当前前端只暴露“预览”入口（`previewSource()`），`source.fetch` 保留给外部调用与后续 UI；`preview` 请求里 `persist_state` 为真时同样会持久化这组状态。

远程 URL 输入源在预览、抓取和测速任务准备阶段都会读取，而这属于 IP 池阶段，因此跟随系统代理：优先使用 Windows Internet 设置中的手动代理与绕过列表，未配置时回退 `HTTP_PROXY`、`HTTPS_PROXY` 或 `NO_PROXY` 等环境代理变量；TCP 测延迟、追踪探测、文件测速、MICS 抽样，以及 Cloudflare / DNSHE 推送、WebDAV 备份、GitHub 上传等非 IP 池阶段一律直连，不跟随系统代理。来源读取与追踪探测固定走 TCP（两者都是小文本请求，HTTP/3 没有收益，QUIC 握手却可能吃满整个抓取或追踪超时）。来源主机名默认由 `probe.doh_url`（默认 `https://dns.alidns.com/dns-query`）解析，DoH 请求只跟随显式配置的 `HTTPS_PROXY` 与 `NO_PROXY` 环境变量，不跟随 Windows 系统代理，并从 HTTPS RR 读取 `ech` 参数对来源请求启用 ECH：先查来源主机自己的记录，主机未发布时改用 `probe.ech_domain`（默认 `cloudflare-ech.com`）的记录（手填 `probe.ech_config` 时直接用该配置）；服务端拒绝 ECH、忽略扩展或未发布配置时回落到普通 TLS，`probe.ech` 关闭后既不查 HTTPS RR 也不尝试 ECH。GitHub Raw 地址可在输入源卡片中切换为 jsDelivr CDN；Raw 在发生网络错误、读取错误、`429` 或 `5xx` 时会自动改用等价的 jsDelivr 地址，其它远程 URL 在最后一个候选地址上遇到 `429` 或 `5xx` 时会等待 1 秒就地重试一次；传输层错误（含超时）和 `4xx` 不重试，避免把死链源的最坏耗时翻倍。重试后仍失败则只记录状态并跳过该输入源；所有启用的输入源全部读取失败时，警告里会额外提示输入源读取跟随系统代理。本地文件和远程 HTTP 输入源都按 32MiB 上限读取，超出后直接失败而不是截断。

预览和抓取的主要区别：

| 操作 | 是否持久化状态 | 典型用途 |
| --- | --- | --- |
| 预览 | 默认不持久化，除非 `persist_state` 为真 | 检查来源是否可读、候选是否正确 |
| 抓取 | 成功时持久化 `last_fetched_at`、`last_fetched_count`、`status_text`；失败时只更新 `status_text` | 更新输入源读取状态 |
