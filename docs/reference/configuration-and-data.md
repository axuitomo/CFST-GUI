# 配置与数据结构

> 本页属于 [参考文档](./README.md) 的一部分，说明配置文件位置、配置快照字段、输入源结构、配置归档和结果 CSV 列。更完整的字段默认值与旧配置兼容说明见 [配置详解](../guide/configuration.md)。

## 1. 配置文件位置

配置目录由 Go 的 `os.UserConfigDir()` 决定，并追加 `CFST-GUI` 子目录。若设置 `CFST_GUI_PORTABLE_ROOT`，实际数据目录为 `${CFST_GUI_PORTABLE_ROOT}/data`；若可执行文件同目录存在 `portable.json`，则使用 `<exe-dir>/data`。

| 文件或目录 | 说明 |
| --- | --- |
| `storage.json` | 储存 bootstrap，位于默认配置目录；旧 `storage_dir` 只用于一次性迁移 |
| `desktop-config.json` | 桌面 GUI / WebUI 主要配置快照，位于固定应用数据目录 |
| `mobile-config.json` | Android app 私有目录中的当前配置快照，结构与桌面快照同构 |
| `config.json` | 兼容旧版配置结构 |
| `source-profiles.json` | 输入组，包含 `active_profile_id` 和 `items[].sources` |
| `desktop-draft.json` | 桌面草稿，结构同 `desktop-config.json`，用于恢复未正式保存的设置 |
| `tasks/*.json`、`tasks/*-results.json` | 持久化任务快照和结果（紧凑 JSON）；`task.results` 对流式 JSON/CSV 做筛选分页，结果 JSON 超过 16MiB 会失败。三端启动时可读取最新快照，活动状态失去对应运行时后会归一化为 `failed/persisted_only`，不会伪装成可继续任务 |
| `result-history.json` | 结果页跨批次历史(近 30 天、最多 12000 条,超出按测速时间保留最新,紧凑 JSON 且省略空值字段,上限 12MiB):`history.merge_batch` 写入探测行、`history.import` 接收旧版 `localStorage` 历史、`history.query` 读取;合并键为「批次 + IP + 端口 + 阶段」,过期记录只在写入时物理清理。桌面与 WebUI 读写同一份后端数据,Android 用自己私有目录的那份;不再存在浏览器 `localStorage` 里 |
| `logs/cfip-log.txt` | 调试日志，位于数据目录 `logs/`，开启 debug 后写入 |
| `exports/`、`imports/`、`backups/` | 导出、导入和本地备份目录 |

### 调试日志事件

`logs/cfip-log.txt` 默认 JSONL，每行至少带 `ts`、`level`、`event`，多数事件还带 `task_id`、`stage`、`reason`、`counts`。`stage.reject` 与 `stage.detail` 的 `reason` 是有限词表，聚合查询优先打在 `reason` 上。

| event | 说明 |
| --- | --- |
| `probe.start` / `probe.complete` / `probe.failed` | 任务边界；`probe.failed` 同时写入 `error-log.txt` |
| `probe.export` | 结果导出 |
| `stage.start` / `stage.complete` | 阶段边界与计数 |
| `stage.reject` | 逐 IP 淘汰，`reason` 说明淘汰原因 |
| `stage.detail` | 非淘汰类明细，按 `reason` 区分：`stage_source`（输入源级抓取与解析）、`stage_progress`（阶段进度，每阶段约 10 条）、`stage_distribution`（阶段指标分位数）、`stage_sample`（逐 IP 抽样，最多 10 条）、`stage_limit_dropped`（阶段间或结果排序截断流失） |
| `stage.fallback` / `stage.cooldown` | 追踪兜底与退避 |

`simple` 粒度只写 `probe.start`、`stage.complete`、`probe.export`、`probe.complete`、`probe.failed`；排障需要 `detailed` 才能看到逐 IP 明细与上述 `stage.detail` 子类。下钻顺序、症状到字段的对照和日志体积上限见 [日志观察规则](../dev/agent-log-observation.md)。

检测到旧版自定义 `storage_dir` 时，后端会尝试迁移 `desktop-config.json`、`config.json`、`cfip-log.txt`、地区数据、`source-profiles.json`、`exports/`、`imports/` 和 `backups/` 等已知文件或目录；旧目录不会自动删除。

## 2. 桌面配置快照

`desktop-config.json` 写入磁盘时外层包含 `config_snapshot`、`saved_at`、`schema_version`；`config_snapshot` 由前端维护，主要包含：

| 顶层字段 | 说明 |
| --- | --- |
| `dns_providers` | DNS 推送平台数组，每条选择 `cloudflare`、`dnshe`、`aliyun` 或 `dnspod`，独立保存凭据、目标记录、TTL 和 Top N |
| `cloudflare` | 兼容段：DNS 读取页与历史调用链使用的 Cloudflare 配置，保存时由第一条 Cloudflare 平台派生 |
| `github` | GitHub 结果导出配置（含自定义 `api_base_url`） |
| `export` | 本地 CSV 导出配置；旧 `export.github` 兼容镜像仍保留 |
| `post_probe_push` | 手动测速完成后的自动推送勾选项 |
| `backup.webdav` | WebDAV 配置备份和还原 |
| `probe` | 探测策略和高级参数 |
| `sources` | 输入源数组（支持无状态 `CFST1:` 压缩口令分享与导入） |
| `scheduler` | 自动调度偏好 |
| `ui` | UI 行为偏好（含仅稳定版本自动更新检查 `auto_check_updates` 与 `skipped_update_version`） |

`dns_providers` 字段（顺序即推送顺序）：

| 字段 | 说明 |
| --- | --- |
| `id` | 平台条目标识，结果页手动推送用 `provider_id` 指定 |
| `provider` | `cloudflare`、`dnshe`、`aliyun` 或 `dnspod`（`alidns`/`dndps`/`tencentcloud` 为读取别名） |
| `name` | 备注名，通知与结果页显示用；空值回退为「平台名 (记录名)」 |
| `enabled` | 是否参与推送；凭据或目标不完整时不推送 |
| `record_name` | Cloudflare 记录名；DNSHE、阿里云、DNSPod 填完整域名，按最长后缀匹配所属域名/子域名；DNSHE 可留空并在 `subdomain` 中选子域名 |
| `record_type` | `A`、`AAAA`、`ALL` |
| `ttl` | Cloudflare 仅 60/300/600；DNSHE 由 `≤0` 回退到 600；阿里云与 DNSPod 由 `<60` 回退到 600 |
| `top_n` | 该平台 Top N，默认 5；`0` 表示不限 |
| `api_token`、`zone_id` | Cloudflare 专用 |
| `routing_enabled`、`routing_rules` | 所有平台通用：共享筛选后按规则拆分记录名、记录类型和规则 Top N |
| `api_key`、`api_secret` | DNSHE / 阿里云 / DNSPod 共用：分别是 API Key+Secret、AccessKey ID+Secret、SecretId+SecretKey |
| `subdomain` | 仅 DNSHE；子域名标签（如 `test`）或完整域名，优先级高于 `subdomain_id` 和 `record_name`；同名多根时报歧义 |
| `subdomain_id` | 仅 DNSHE 的兼容字段；`0` 时按 `subdomain` / `record_name` 自动解析 |
| `allow_cname` | 四个平台通用；默认 `false`，目标记录名已有 CNAME 时拒绝推送且不删除别名；为 `true` 时才覆盖 CNAME |

`cloudflare` 兼容字段：

| 字段 | 说明 |
| --- | --- |
| `api_token` | Cloudflare API Token，DNS 读取和推送会真实使用该 Token |
| `zone_id` | Cloudflare Zone ID |
| `enabled` | 是否启用 Cloudflare 配置；测速后自动推送需要开启 |
| `record_name` | 当前配置记录读取和默认推送目标使用的 DNS 记录名 |
| `record_type` | 默认记录类型；新版推送按 IP 自动识别 A/AAAA，分流规则可覆盖 |
| `ttl` | TTL，仅支持 60、300、600 秒，默认 300 秒 |
| `allow_cname` | 是否允许覆盖同名 CNAME，默认 `false` |
| `proxied` | 是否开启 Cloudflare 代理 |
| `comment` | 备注 |
| `top_n` | Cloudflare 推送 Top N，默认 5；`0` 表示不限 |
| `routing_enabled`、`routing_rules` | Cloudflare 分流规则开关和规则数组 |

`export` 字段：

| 字段 | 说明 |
| --- | --- |
| `file_name` | 导出文件名，默认 `result.csv` |
| `file_name_template` | 文件名模板，支持 `{date}`、`{time}`、`{profile}`、`{task_id}` |
| `target_dir` | 桌面/WebUI 导出目录，空值表示默认导出目录 |
| `target_uri` | Android SAF 导出目录 URI，桌面端通常为空 |
| `format` | 预留字段，当前按 CSV 输出 |
| `overwrite` | `append` 时追加写入；其他值按任务开始时替换目标文件处理 |
| `github` | GitHub 结果导出配置，包含 owner、repo、branch、path_template、api_base_url、token 等字段 |

`target_dir` 和 `target_uri` 是当前设备本地导出目标。配置压缩包导入和 WebDAV 还原会保留当前设备已有值，不用远端值覆盖，避免 Android SAF URI 与桌面文件路径跨平台互相污染。

`backup.webdav` 字段：

| 字段 | 说明 |
| --- | --- |
| `enabled` | 是否启用 WebDAV 备份入口 |
| `server_url` | WebDAV 服务地址，必须以 `http://` 或 `https://` 开头 |
| `username`、`password` | WebDAV Basic Auth 凭据 |
| `remote_path` | 远端配置包相对路径，默认 `cfst-gui-config.zip`，不能填写完整 URL |
| `timeout_seconds` | WebDAV 请求超时，默认 30 秒 |
| `last_backup_at`、`last_restore_at` | 最近 WebDAV 备份/还原时间，由后端写回配置 |

`canary_ops` 字段（旧 `scheduler` 自动平滑迁移并保持镜像兼容）：

| 字段 | 说明 |
| --- | --- |
| `enabled` | 是否启用金丝雀运维 |
| `provider_ids` | 1·2 级巡检勾选的已启用 DNS 解析平台 ID 列表 |
| `level1_interval_minutes` / `level1_fail_threshold` | 1 级边缘巡检间隔（分钟）与连续 `403 (1034)` 防抖阈值（默认 3） |
| `level2_interval_minutes` / `level2_daily_times` / `level2_min_download_mb_s` | 2 级线上 IP 完整测速间隔、每日时间与最低下载速度（MB/s） |
| `level3_interval_minutes` / `level3_daily_times` | 3 级全量补货间隔（分钟）与每日固定触发时间列表 |
| `disable_level3_during_peak_hours` | 高峰期（19:30 至次日 01:00）关闭 3 级补货及 3 级定时模式，默认 `false` |
| `min_keep_ips` / `cooldown_minutes` | 单域名最低保留有效 IP 数（默认 1）与 3 级冷却时间（默认 30 分钟） |
| `skip_if_active` | 当前已有任务运行时是否跳过本次调度；判定与启动之间若被其他探测抢占，本次同样按跳过记录，不标记为失败 |
| `auto_dns_push` | 3 级任务完成后是否自动执行 DNS 推送 |
| `auto_github_export` | 3 级任务完成后是否自动执行 GitHub 结果导出 |
| `config_source` | 调度配置来源，默认 `saved`（全端自动排期统一只认正式配置；外部显式传入时仍兼容 `draft`、`draft_preferred`、`payload`） |
| `post_run_source_profile_action` | 3 级任务完成后记录最近运行输入组（若已有完全一致的输入组则直接复用，不再复制进 `source-profile-recent-run`） |

`probe` 字段中当前会实际映射到后端测速逻辑的配置：

| 字段 | 映射到 | 说明 |
| --- | --- | --- |
| `strategy` | `ProbeConfig.Strategy` | `fast` 或 `full` |
| `concurrency.stage1` | `Routines` | TCP并发线程 |
| `concurrency.stage2` | `HeadRoutines` | 追踪并发线程，归一化后最大为 100 |
| `ping_times` | `PingTimes` | 单 IP 延迟测速次数，最少为 2 |
| `timeouts.stage1_ms` | `Stage1TimeoutMS` | 阶段 1 单次 TCP 连接超时，单位毫秒 |
| `timeouts.stage2_ms` | `Stage2TimeoutMS` | 阶段 2 单次追踪请求超时，单位毫秒，默认 1200 |
| `retry_policy.max_attempts` | `RetryMaxAttempts` | TCP、追踪和下载探测失败后的额外重试次数；`0` 表示不额外重试 |
| `retry_policy.backoff_ms` | `RetryBackoffMS` | 普通重试间隔；服务端 `Retry-After` 仍优先按限流退避处理 |
| `cooldown_policy.consecutive_failures` | `CooldownFailures` | 同一阶段连续失败达到该次数后进入冷却；`0` 关闭冷却 |
| `cooldown_policy.cooldown_ms` | `CooldownMS` | 连续失败冷却时长；暂停和终止均可中断等待 |
| `source_pool_limit` | `DefaultSourcePoolLimit` | 单个输入源候选池上限，默认 65536，最大 1000000；`ip_limit` 负值按该上限展开；COLO 预筛解析预算为该上限的 8 倍，聚合候选池另有 `MaxSourcePoolLimit` 绝对上限 |
| `doh_url` | `DefaultDoHURL` | 默认 `https://dns.alidns.com/dns-query`；留空或非 `https://` 值都归一化为该默认端点并（非法值时）告警，用于输入源域名与来源 URL 主机解析，失败时回退系统 DNS；同时提供 HTTPS RR 查询以启用 ECH |
| `ech` | `ECH` | 默认 `true`；对来源 URL 请求启用 ECH，关闭后不查 HTTPS RR、不尝试 ECH |
| `ech_domain` | `DefaultECHDomain` | 默认 `cloudflare-ech.com`；ECH 配置来源域名，也是 ECH 外层 SNI。先查来源主机自己的 HTTPS RR，主机没有 `ech` 参数时回退该域名的记录（每次任务只查一次）；只接受裸域名，非法值归一化为默认值并告警 |
| `ech_config` | `ECHConfigList` | 空；手填 base64 `ECHConfigList`，优先于 `ech_domain` 与来源主机的 HTTPS RR 自动获取，非法 base64 会清空并告警 |
| `stage_limits.stage2` | `HeadTestCount` | 阶段 1 结果按 TCP RTT 升序后进入阶段 2 的候选上限；`0` 不限制 |
| `stage_limits.stage3` | `Stage3Limit` | 阶段 2 结果按追踪延迟 `HeadDelay` 升序后，限制进入文件测速的候选数；旧 `download_count` / `testCount` 仅作兼容读取 |
| `download_time_seconds` | `DownloadTimeSeconds` | 单 IP 下载测速时长，单位秒，默认 4，不设置最大值 |
| `download_warmup_seconds` | `DownloadWarmupSeconds` | 下载预热时间，单位秒，默认 1，最低 0 |
| `download_get_concurrency` | `DownloadGetConcurrency` | 单 IP 内部 Range GET worker 数，默认 1，范围 1-32 |
| `download_buffer_kb` | `DownloadBufferKB` | 下载读取缓冲，默认 256 KiB，范围 64-4096 KiB |
| `download_http_protocol` | `DownloadHTTPProtocol` | 下载协议，支持 `auto`、`tcp`、`h1`、`h2`、`h3`；`auto` 在 Linux ARM 和 Android 上回退到 `tcp` |
| `tcp_port` | `TCPPort` | 测速端口 |
| `port_policy` | 任务上下文 | 默认 `fixed_global`，第一阶段固定使用全局测速端口；显式设置 `source_override_global` 时输入源端口优先 |
| `url` | `URL` | 文件测速URL |
| `trace_url` | `TraceURL` | 追踪 URL；留空时从 `url` 派生 `/cdn-cgi/trace`；标准模式用它决定追踪请求的 Host/SNI 并作为备用端点，`trace_url` 模式只请求该地址 |
| `user_agent` | `UserAgent` | 请求 User-Agent |
| `host_header` | `HostHeader` | 覆盖追踪请求 Host；非空即生效 |
| `sni` | `SNI` | 覆盖追踪请求 TLS SNI；非空即生效 |
| `download_host_header` | `DownloadHostHeader` | 覆盖文件测速 Host；非空即生效，留空时同主机端口继承追踪 Host，否则跟随下载 URL |
| `download_sni` | `DownloadSNI` | 覆盖文件测速 TLS SNI；非空即生效，留空时同主机端口继承追踪 SNI，否则跟随下载 URL |
| `verify_tls_certificate` | `VerifyTLSCertificate` | 严格校验证书链以及证书域名是否与各阶段实际使用的 SNI 匹配，默认关闭；远端输入源抓取、更新检查、COLO 词典与 Cloudflare DNS 始终校验 |
| `request_headers` | `RequestHeaders` | 追踪探测和文件测速的多行请求头；保留头会被忽略 |
| `trace_status_code` | `TraceStatusCode` | 追踪有效 HTTP 状态码，固定 200；配置里的 0/204 读入时归一化为 200；旧键 `httping_status_code` 兼容读取 |
| `trace_cf_colo` | `TraceCFColo` | 追踪阶段地区码过滤；旧键 `httping_cf_colo` 兼容读取 |
| `trace_cf_colo_mode` | `TraceCFColoMode` | 地区码过滤模式（`allow` / `deny`）；旧键 `httping_cf_colo_mode` 兼容读取 |
| `thresholds.max_tcp_latency_ms` | `MaxDelayMS` | TCP 平均延迟上限 |
| `thresholds.max_tcp_jitter_ms` | `TCPJitterThresholdMS` | TCP 单次抖动阈值，单位毫秒，默认 20；任一成功样本相对平均延迟的偏差超阈即淘汰该 IP，不用于汇总抖动统计 |
| `min_delay_ms` | `MinDelayMS` | 平均延迟下限 |
| `max_loss_rate` | `MaxLossRate` | 丢包率上限，默认 0.15，最大 1 |
| `thresholds.min_download_mb_s` | `MinSpeedMB` | 下载速度下限（单位 MB/s；兼容旧键 `min_download_mbps`） |
| `download_speed_metric` | `DownloadSpeedMetric` | 下载速率依据，`average` 或 `max`；影响最低下载速度阈值和最终 Top N 评分 |
| `print_num` | `PrintNum` | 最终结果显示数量；0 不限制，正数按 30% 延迟 + 70% 下载速率的归一化加权评分筛选 Top N，速率依据同 `download_speed_metric` |
| `debug` | `Debug` | 是否写调试日志 |
| `debug_capture_enabled` | `DebugCaptureEnabled` | 是否启用调试拨号目标；旧配置只填 `debug_capture_address` 时会自动兼容为启用 |
| `debug_capture_address` | `DebugCaptureAddress` | 调试拨号目标 |
| `debug_log_mode` | `DebugLogMode` | 调试日志模式，`structured` 默认写 JSONL，`freeform` 写自由格式文本 |
| `debug_log_format` | `DebugLogFormat` | 自由格式模板，支持 `{field}` 占位符，未知字段输出为空 |
| `debug_log_verbosity` | `DebugLogVerbosity` | 调试日志粒度，`detailed` 保持完整事件，`simple` 只保留阶段摘要 |

当前部分预留或弱映射字段：

| 字段 | 当前状态 |
| --- | --- |
| `concurrency.stage3` | 兼容旧配置字段，当前运行时固定为 1 |
| `stage_limits.stage1` | 兼容旧配置字段；新保存配置不主动写入，后端不再按该字段截断 TCP 候选 |
| `test_all` | 共享配置会按快照映射；桌面前端保存时仍写 `false`，旧配置中的该字段不影响正常流程 |

## 3. 输入源结构

前端 `SourceConfig` / Go `appcore.Source` 字段：

| 字段 | 类型 | 说明 |
| --- | --- | --- |
| `id` | `string` | 来源 ID |
| `name` | `string` | 来源名称 |
| `enabled` | `boolean` | 是否启用；缺省视为启用，只有显式 `false` 才停用 |
| `kind` | `inline \| file \| url` | 来源类型 |
| `content` | `string` | 手动输入内容 |
| `path` | `string` | 本地文件路径 |
| `url` | `string` | 远程 URL；省略协议时默认补 `https://`，GitHub Raw 可切换/兜底到 jsDelivr |
| `ip_limit` | `number` | 已废弃：界面不再提供该字段，读取时固定归一为 `-1`（不限量）；实际候选量由 `probe.source_pool_limit` 约束 |
| `ip_mode` | `traverse \| mcis` | 候选处理模式 |
| `last_fetched_at` | `string` | 最近一次成功读取时间；失败时保持不变 |
| `last_fetched_count` | `number` | 最近一次成功读取的候选数量；失败时保持不变 |
| `status_text` | `string` | UI 展示状态；读取失败原因记录在这里 |

## 4. 配置归档和敏感信息

配置 JSON 导出包含 `app_version`、`schema_version`、`exported_at`、`config_snapshot`、`source_profiles` 和 `storage`（紧凑 JSON 序列化；指定 `target_path` 落盘时响应体不再重复返回 `content`）。ZIP 配置归档固定包含 `cfst-gui-config.json`，用于本地下载、`config.backup` 手动备份、WebDAV 备份、Android SAF 导出和跨端还原（仅在导出 ZIP、备份与上传 WebDAV 时使用 Deflate `BestCompression` 压缩，本地配置保持无压缩紧凑 JSON）。导出与导入共用同一体积上限：JSON 不超过 32 MiB，ZIP 不超过 32 MiB；WebUI 本地文件输入源支持直接选择宿主机允许根目录内的文件，或将浏览器本地文件通过 `POST /api/files/upload` 经 SHA-256 哈希校验复制到 `<storageRoot>/imports/` 并写入宿主机路径（上限 32 MiB，相同内容自动去重复用，不再转为 `inline` 正文）；WebUI 命令请求体上限为 34 MiB（`archive.import` 为 52 MiB 以容纳 base64 编码），`/api/platform/*` 请求体上限为 20 MiB，超限均返回 HTTP `413`。

三种输入源严格互斥，归一化、保存、输入组持久化、归档与配置导出时只保留当前类型的字段并清空其余两项（避免 `file` / `url` 泄漏进 `inline` 正文）：

- `inline`：仅保留正文 `content`（清空 `path` / `url`），配置始终自包含且必须保留。
- `url`：仅保留远程地址 `url`（清空 `content` / `path`），配置必须保留。
- `file`：仅保留本地/宿主机路径 `path`（清空 `content` / `url`），WebUI/各端均不会将其转为 `inline` 正文；允许目标文件缺失/丢失（读取失败时仅记警告与状态文本，不阻塞其余 `url` / `inline` 输入源及配置读写）。

配置与导出不再使用 `content_ref` 去重引用，始终保持自包含并兼容 `v2.3.3` 及以下旧端导入。输入源失败或中断原因写入 `status_text` 前按最多 512 个字符截断；诊断包仅打包活跃明文日志（单份取末尾 2 MiB 并跳过截断的首行残片，排除 `.gz` 归档），任务快照按修改时间倒序仅打包最近的终态记录。

导入归档前，后端会先把当前配置写入 `backups/` 作为 `pre-import` ZIP 备份（`config.backup` 同样统一写入带毫秒与防冲突后缀的 ZIP，仍兼容管理旧 `.json` 备份），导入成功后丢弃旧草稿；导入包缺少 `source_profiles` 时，会从导入快照中的 `sources` 生成默认输入组。`backups/` 会在每次写入备份、启动准备（含 Android 异步轻清理）、定期清理与 `storage.cleanup` 时自动裁剪，策略可在“设置 → 应用数据目录”中配置（`maintenance.backup_retention_days` 默认 30 天、`maintenance.backup_max_files` 默认 5 份、`maintenance.backup_max_total_mb` 默认 16 MiB，始终至少保留最新 1 份未过期备份）。该页面也提供“立即整理配置包数据”入口及目录占用/预计可回收体积展示，可立即执行 `storage.cleanup` 清理过期备份、已归档任务（联动删除对应 `*-results.json`）、孤儿 `*-results.json`、未引用且超宽限期的 `imports/`（同时兼容跨平台斜杠路径保护引用中的哈希上传文件）、超期 `.corrupt-*`（留最新 1 份）、超 1h 的 `.tmp-*` 与 `imports/.upload-*.tmp`、已迁完的 `.v1.bak`、过期日志归档、临时更新残留与失效草稿，并压紧可缩减的配置/输入组文件（保留原 `saved_at`）。桌面/WebUI 托管的 `updates/` 临时分片与脚本会在超过 1 小时后自动清理，已下载更新包超过 24 小时自动清理；Android 与 iOS 启动时会清理过期的导出临时文件。

配置导出、ZIP 归档和 WebDAV 备份可能包含完整 Cloudflare API Token、WebDAV 密码、导出路径和输入源路径，必须只保存到可信位置。

## 5. 结果 CSV

任务自写的 `result.csv`（`internal/kernel/infra/utils.CSVWriter`）与结果页「导出 CSV」/GitHub 导出（`internal/kernel/domain/github/githubcore.EncodeProbeRowsCSV`）共用同一组列，顺序固定：

| # | 列名 | 说明 |
| --- | --- | --- |
| 1 | `IP 地址` | 候选地址 |
| 2 | `已发送` | 探测发包数 |
| 3 | `已接收` | 收到响应的样本数 |
| 4 | `丢包率` | `(已发送 − 已接收) / 已发送`，保留两位小数 |
| 5 | `TCP延迟(ms)` | 平均 TCP 延迟 |
| 6 | `平均速率(MB/s)` | 按 `download_speed_metric` 选定的速率 |
| 7 | `最高速率(MB/s)` | 窗口最高速率，不低于平均速率 |
| 8 | `地区码` | 缺失时为 `N/A` |
| 9 | `国家/地区` | 按 `地区码` 映射的中文国家/地区名（如 `中国香港`、`日本`、`美国`），未知地区码为 `N/A` |
| 10 | `追踪延迟(ms)` | 阶段 2 追踪延迟 |
| 11 | `备注` | 保留槽位；探测流程不写入，只在读回历史或手改的 CSV 时原样带出 |

读取侧按表头名取列（`internal/kernel/appcore/probe.go`），因此旧文件即使列数不同也能读。追加写入时如果已有文件缺少 `国家/地区` 列，导出会先把整份文件补齐（表头插入新列，历史行按各自的 `地区码` 补国家名，其余列原样保留、BOM 与文件权限保持不变），再追加新行，所以追加后新旧行列始终对齐；无法解析的旧文件不会被重写，仍按原样追加。
