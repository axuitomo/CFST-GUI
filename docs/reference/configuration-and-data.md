# 配置与数据结构

> 本页属于 [参考文档](./README.md) 的一部分，只保留**文件布局、调试日志事件、配置归档约束和结果 CSV 列定义**。所有配置快照字段、默认值、兼容别名与迁移规则统一以唯一权威字典 [配置详解](../guide/configuration.md) 为准，不再双份维护。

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
| `result-history.json` | 结果页跨批次历史（近 30 天、最多 12000 条，超出按测速时间保留最新，紧凑 JSON 且省略空值字段，上限 12MiB）：`history.merge_batch` 写入探测行、`history.import` 接收旧版 `localStorage` 历史、`history.query` 读取；合并键为「批次 + IP + 端口 + 阶段」，过期记录只在写入时物理清理。桌面与 WebUI 读写同一份后端数据，Android 用自己私有目录的那份 |
| `logs/cfip-log.txt` | 调试日志，位于数据目录 `logs/`，开启 debug 后写入 |
| `exports/`、`imports/`、`backups/` | 导出、导入和本地备份目录 |

检测到旧版自定义 `storage_dir` 时，后端会尝试迁移 `desktop-config.json`、`config.json`、`cfip-log.txt`、地区数据、`source-profiles.json`、`exports/`、`imports/` 和 `backups/` 等已知文件或目录；旧目录不会自动删除。

### 调试日志事件

`logs/cfip-log.txt` 默认 JSONL，每行至少带 `ts`、`level`、`event`，多数事件还带 `task_id`、`stage`、`reason`、`counts`。`stage.reject` 与 `stage.detail` 的 `reason` 是有限词表，聚合查询优先打在 `reason` 上。

| event | 说明 |
| --- | --- |
| `probe.start` / `probe.complete` / `probe.failed` | 任务边界；`probe.failed` 同时写入 `logs/error-log.txt` |
| `probe.export` | 结果导出 |
| `stage.start` / `stage.complete` | 阶段边界与计数 |
| `stage.reject` | 逐 IP 淘汰，`reason` 说明淘汰原因 |
| `stage.detail` | 非淘汰类明细，按 `reason` 区分：`stage_source`（输入源级抓取与解析）、`stage_progress`（阶段进度，每阶段约 10 条）、`stage_distribution`（阶段指标分位数）、`stage_sample`（逐 IP 抽样，最多 10 条）、`stage_limit_dropped`（阶段间或结果排序截断流失）、`trace_soft_pass`（追踪遇瞬态错误软通过；`trace_error` 仍会淘汰） |
| `stage.fallback` / `stage.cooldown` | 追踪兜底与退避 |

`simple` 粒度只写 `probe.start`、`stage.complete`、`probe.export`、`probe.complete`、`probe.failed`；排障需要 `detailed`。下钻顺序、症状到字段的对照和日志体积上限见 [日志观察规则](../dev/agent-log-observation.md)。

## 2. 配置快照字段与输入源

`desktop-config.json` / `mobile-config.json` 的外层信封（`cfst-gui-config-v2`）、`config_snapshot` 顶层字段（`dns_providers`、`cloudflare`、`github`、`export`、`post_probe_push`、`backup.webdav`、`maintenance`、`probe`、`source_ip_mode`、`sources`、`canary_ops` / `scheduler`、`ui`）、默认值、输入源结构与旧字段迁移规则统一见 [配置详解](../guide/configuration.md)。

## 3. 配置归档和敏感信息

配置 JSON 导出包含 `app_version`、`schema_version`、`exported_at`、`config_snapshot`、`source_profiles` 和 `storage`（紧凑 JSON 序列化；指定 `target_path` 落盘时响应体不再重复返回 `content`）。ZIP 配置归档固定包含 `cfst-gui-config.json`，用于本地下载、`config.backup` 手动备份、WebDAV 备份、Android SAF 导出和跨端还原（仅在导出 ZIP、备份与上传 WebDAV 时使用 Deflate `BestCompression` 压缩，本地配置保持无压缩紧凑 JSON）。

体积上限：

- JSON 与 ZIP 归档导出/导入共用 **32 MiB** 上限。
- WebUI 本地文件上传 `POST /api/files/upload` 经 SHA-256 校验写入 `<storageRoot>/imports/`，上限 **32 MiB**（相同内容自动去重复用，不再转为 `inline` 正文）。
- WebUI 命令请求体上限为 **34 MiB**（`archive.import` 为 **52 MiB** 以容纳 base64 编码），`/api/platform/*` 请求体上限为 **20 MiB**，超限均返回 HTTP `413`。

三种输入源严格互斥，归一化、保存、输入组持久化、归档与配置导出时只保留当前类型的字段并清空其余两项（避免 `file` / `url` 泄漏进 `inline` 正文）：

- `inline`：仅保留正文 `content`（清空 `path` / `url`），配置始终自包含且必须保留。
- `url`：仅保留远程地址 `url`（清空 `content` / `path`），配置必须保留。
- `file`：仅保留本地/宿主机路径 `path`（清空 `content` / `url`），不会转为 `inline` 正文；允许目标文件缺失（读取失败仅记警告与状态文本，不阻塞其余输入源与配置读写）。

配置与导出不再使用 `content_ref` 去重引用，始终保持自包含并兼容 `v2.3.3` 及以下旧端导入。输入源失败或中断原因写入 `status_text` 前按最多 512 个字符截断；诊断包仅打包活跃明文日志（单份取末尾 2 MiB 并跳过截断的首行残片，排除 `.gz` 归档），任务快照按修改时间倒序仅打包最近的终态记录。

导入归档前，后端会先把当前配置写入 `backups/` 作为 `pre-import` ZIP 备份（`config.backup` 同样统一写入带毫秒与防冲突后缀的 ZIP，仍兼容管理旧 `.json` 备份），导入成功后丢弃旧草稿；导入包缺少 `source_profiles` 时，会从导入快照中的 `sources` 生成默认输入组。`backups/` 会在每次写入备份、启动准备（含 Android 异步轻清理）、定期清理与 `storage.cleanup` 时自动裁剪，保留策略见 [配置详解 · `maintenance`](../guide/configuration.md#maintenance)。`storage.cleanup` 还会清理已归档任务（联动删除对应 `*-results.json`）、孤儿 `*-results.json`、未引用且超宽限期的 `imports/`、超期 `.corrupt-*`（留最新 1 份）、超 1h 的 `.tmp-*` 与 `imports/.upload-*.tmp`、已迁完的 `.v1.bak`、过期日志归档、临时更新残留与失效草稿，并压紧可缩减的配置/输入组文件（保留原 `saved_at`）。桌面/WebUI 托管的 `updates/` 临时分片与脚本会在超过 1 小时后自动清理，已下载更新包超过 24 小时自动清理；Android 与 iOS 启动时会清理过期的导出临时文件。

配置导出、ZIP 归档和 WebDAV 备份可能包含完整 API Token、WebDAV 密码、导出路径和输入源路径，必须只保存到可信位置。

## 4. 结果 CSV

任务自写的 `result.csv`（`internal/kernel/infra/utils.CSVWriter`）与结果页「导出 CSV」/GitHub 导出（`internal/kernel/domain/github/githubcore.EncodeProbeRowsCSV`）共用 `utils.CSVHeaders(portPolicy)`：

- 默认 `export.port_policy = "separate_column"`：**12 列**（含独立的 `测速端口` 列）。
- `export.port_policy = "same_column"`：**11 列**（`IP:端口` 与 IP 同列，IPv6 为 `[IP]:端口`，无独立 `测速端口` 列）。

| #（默认 12 列） | 列名 | 说明 |
| --- | --- | --- |
| 1 | `IP 地址` | 候选地址（`same_column` 时为 `IP:端口`） |
| 2 | `测速端口` | 仅 `separate_column` 输出 |
| 3 | `已发送` | 探测发包数 |
| 4 | `已接收` | 收到响应的样本数 |
| 5 | `丢包率` | `(已发送 − 已接收) / 已发送`，保留两位小数 |
| 6 | `TCP延迟(ms)` | 平均 TCP 延迟 |
| 7 | `平均速率(MB/s)` | 按 `download_speed_metric` 选定的速率 |
| 8 | `最高速率(MB/s)` | 窗口最高速率，不低于平均速率 |
| 9 | `地区码` | 缺失时为 `N/A` |
| 10 | `国家/地区` | 按 `地区码` 映射的中文国家/地区名（英文界面为英文表头），未知地区码为 `N/A` |
| 11 | `追踪延迟(ms)` | 阶段 2 追踪延迟 |
| 12 | `备注` | 保留槽位；探测流程不写入，只在读回历史或手改的 CSV 时原样带出 |

读取侧按表头名取列，因此旧文件即使列数不同也能读。追加写入时如果已有文件缺少 `测速端口` 或 `国家/地区` 列，导出会先把历史行补齐再追加新行；无法解析的旧文件不会被重写，仍按原样追加。
