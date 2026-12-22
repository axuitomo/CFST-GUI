# CFST-GUI — Cloudflare CDN 优选 IP 测速与 DNS 自动推送工具

[![Wails](https://img.shields.io/badge/Wails-v3.2.0--nightly.20261205-f36f45?style=flat-square)](https://wails.io/)
[![Go Version](https://img.shields.io/github/go-mod/go-version/axuitomo/CFST-GUI?style=flat-square&label=Go&color=00ADD8&logo=go)](go.mod)
[![Release](https://img.shields.io/github/v/release/axuitomo/CFST-GUI?style=flat-square&label=Release&logo=github&color=00ADD8)](https://github.com/axuitomo/CFST-GUI/releases/latest)
[![License](https://img.shields.io/github/license/axuitomo/CFST-GUI?style=flat-square&label=License)](LICENSE)
[![Telegram](https://img.shields.io/badge/Telegram-TG%E7%BE%A4%E7%BB%84-26A5E4?style=flat-square&logo=telegram&logoColor=white)](https://t.me/CFSTGUI)

**简体中文** | [English](README.en.md)

**CFST-GUI** 是一款跨平台 **Cloudflare / CDN 优选 IP 测速工具**（CloudflareSpeedTest GUI），基于 **Wails + Vue 3 + Capacitor** 构建，覆盖 **Windows / macOS 桌面 GUI、Linux WebUI（HTTP 服务）与 Android / iOS 移动应用**。内置四阶段漏斗测速（IP 池 → TCP 延迟 → Trace / COLO 追踪 → 文件测速）与 **MICS 抽样**，提供可视化输入源管理、DoH/ECH 解析、结果导出、WebDAV 同步、三级金丝雀运维、DNS 记录读取自检以及 Cloudflare / 阿里云 DNS / DNSPod / DNSHE 自动推送能力。

同一套 Vue 前端与 Go 共享内核（`internal/kernel/appcore`、`internal/kernel/domain/...`、`internal/kernel/infra/...`）通过多端适配器统一驱动桌面端、WebUI 与 Android / iOS。

<img width="640" height="360" alt="桌面" src="https://github.com/user-attachments/assets/07745332-578d-4df6-b72c-dfe715d0f5dc" />
<img width="360" height="640" alt="photo_2026-11-28_15-20-18" src="https://github.com/user-attachments/assets/a9823272-4d80-46b3-bdad-55f93da1025f" />

## 新手教程

首次使用建议先按以下文档快速完成基础配置（5 分钟内跑出真实可用的优选 IP）：

- **[CFST-GUI 新手入门教程（推荐）](docs/guide/CFST-GUI入门教程.md)**：从 COLO 地理词典、输入源添加、MICS 抽样、Error 1034 原理排查到三大阶段参数与启动测速的完整教程。
- **[四步快速上手](docs/guide/quick-start.md)**：只覆盖一次测速前的核心四步——设置导出目录、处理 COLO 词典、设置输入源、启动测速。
- **[产品定位与安装建议](docs/guide/介绍产品.md)**：了解 Windows / Android / WebUI 各平台发行资产与适用场景。

## 测速地址与输入源

测速地址：

- <https://st.net24.de5.net/512m>
- <https://st.net64.loc.cc/512m>
- <https://speed.cloudflare.com/__down?bytes=99999999>

搭建测速地址项目：<https://github.com/cmliu/CF-Workers-SpeedTestURL>

输入源（第三方源导入口令，包括：MJZ Mia LZ ZhiXuan MingYu CM3）：

```text
CFST1:ztZFPS8MwGIe_Sum5S7qtdOhxE2HiYCf_bJSRtmmb2aa1Sbq2pwmCevOwg3gTPPgFPCn4ZTbmvoVMJ85WYQheAoE8v1-e9-1XFVWR5eUxfb5ZjK_a3fnT-ez6Ulb6fVWRPc4jtg2h5YChoLmHKTjNc0BCaGLGByRigKdcVuTOXk96PZssxreyoWxGDszhGjyfPE5f7grw8qnlgAi5mAEbJzAlNCMcUbcOSZRonzxBBTBGI-AS7glTMBxbIeWYcmCFAfTDBFdyHkDLIRGMscOgh5HNYIAILVrt__Kvv8aLcv6PQyt55x5JBaIjRN138UpI_YxEq5ieR44EooUQZNsxZgwzFBGgbqm1WgOkWQ5JBKq61tD05e2Llmb3F_PJw8amWZAJIWC7u9MseTYx463dlcbamqh7LKR2N9H-oUUvtegbt1iBTwQ8DOMTHB_4mLEaE2ap79tAP8paHakuG4bxBg
```

## 当前状态

- 桌面端 Wails v3.2.0-nightly.20261205 + Go 1.27.5，默认原生桌面 GUI
- 前端 Vue 3 + Vite 8 + Tailwind CSS 4 + TypeScript（`vue-tsc` + 独立 `tsc`）+ Phosphor Icons
- Android Capacitor 9.1.1 WebView + Kotlin Plugin（前台服务、WorkManager、SAF、权限、安装更新）+ gomobile AAR；发布基线 JDK 25、AGP 9.5.3、Gradle 9.9.3、SDK/target 37、Build Tools 37.0.0、NDK 30.0.16248370
- iOS Capacitor 9.2.0 WKWebView + Swift Plugin（`apps/ios`、`CfstPlugin.swift`）+ `Mobileapi.xcframework`（gomobile bind `-target=ios`），CI 输出 ad-hoc 签名 `cfst-gui-ios-arm64.ipa` 与 AltStore / SideStore 官方 Source JSON `cfst-gui-ios-source.json`
- GitHub Release 发布 Windows、macOS（`darwin-amd64` / `darwin-arm64`）、Android 和 iOS（ad-hoc 签名 `.ipa` 与 `cfst-gui-ios-source.json`）资产及 `cfst-gui-update-manifest.json`，统一输出到 `build/artifacts/release/`；Linux / Docker 镜像通过 GHCR 发布

## 最低系统要求

| 平台 | 最低支持版本 | 说明 |
| --- | --- | --- |
| Windows | Windows 10 1809（10.0.17763） | x64，需要 WebView2 Runtime |
| macOS | 12.0（Monterey） | amd64 / arm64 |
| Linux WebUI | Docker Engine + Docker Compose | amd64 / arm64，镜像基于 scratch，无 glibc 依赖 |
| Android | 8.0（API 26） | arm64；需要 Android System WebView 111 及以上 |
| iOS | 16.4 | arm64，ad-hoc 签名 IPA，需重签安装（TrollStore / AltStore / SideStore 等） |

## 功能概览

| 能力 | 说明 |
| --- | --- |
| 桌面测速 | 固定 4 阶段：IP 池 → TCP 延迟 → 追踪探测 → 文件测速。默认使用完整模式执行全部四阶段；极速模式只跑前三个阶段。支持丢包率上限（默认 15%，最高 100%）、地区码和下载速度阈值过滤，结果页可排序、分页、按 IPv4/IPv6 与国家/地区筛选，本地保留 30 天测速历史（跨批次默认按 IP 去重取最新），并支持 Top-N 复制 IP。 |
| 任务控制 | 运行中或暂停中的任务可显式终止，终止会中断输入源加载、网络探测、重试等待和测速后推送，并以「已终止」状态结束，不计为失败或完成。暂停覆盖输入源准备、探测、重试/冷却、CSV 导出、推送和结果持久化；不可回滚的外部写操作会先完成当前安全步骤。 |
| 输入源 | 来自远程 URL、本地文件或手动输入。按行清洗，跳过空行与 `#` 注释，解析 IP/CIDR 与域名（域名用系统本地 DNS 解析）。候选处理支持 `traverse` 与 MICS 抽样，候选总量由 `probe.source_pool_limit`（默认 65536）统一约束。桌面用系统文件对话框，Android 用 SAF 选择器（导入文件复制到 app 私有目录，持久授权仅用于导出目录）。 |
| 探测策略 | 设置页把三个阶段与 MICS 抽样折叠成四行摘要，展开后编辑并发、超时、有效状态码、地区码白黑名单、测速时长与速率依据等；单位内联在输入框右侧，`0` 显示为「不限制」，区间冲突给红框提示，阶段 1 超时小于延迟上限时给黄色警告并可一键同步。完整口径见[配置详解](docs/guide/configuration.md)和[行为基线](docs/dev/behavior-baseline.md)。 |
| 结果与导出 | CSV 导出默认文件名 `result.csv`；桌面/WebUI 写入导出目录，Android 写入持久化授权的 SAF 导出目录。文件测速默认用 4 个 HTTP Range GET 分片，服务端不支持 Range 时回退完整流式 GET。 |
| DNS | DNS 读取页只经 Cloudflare 官方 API 只读记录，可按 Zone 全量、配置中的记录名或指定子域名读取，并筛选 A/AAAA。推送在定时任务与「测速后自动推送」中执行，支持 Cloudflare（API Token + Zone ID + 分流规则）、DNSHE、阿里云 DNS 和 DNSPod 并列配置；IPv4 写 A，IPv6 写 AAAA。 |
| 配置与同步 | 以当前 `config_snapshot` schema 为准。ZIP 配置包固定包含 `cfst-gui-config.json`，另支持 WebDAV 测试/备份/还原、`source-profiles.json` 输入组、GitHub 结果 CSV 导出；旧配置读取时补齐默认值、迁移旧字段别名，落盘时写成当前规范格式。 |
| 在线更新 | 设置页直连 GitHub Releases，按 `cfst-gui-update-manifest.json` 匹配平台资产，下载走加速候选链、全程不读环境代理，并用 SHA256 校验。 |

配置导出、ZIP 归档、WebDAV 备份和本地备份文件可能包含 Cloudflare Token、WebDAV 凭据、导出路径和输入源路径，请只保存到可信位置。

## 文档入口

更完整的使用、部署和接口说明在 [`docs/`](docs/index.md)：

| 场景 | 文档 |
| --- | --- |
| 新手入门：从添加输入源、处理 COLO 与设置 trace，到启动测速 | [docs/guide/CFST-GUI入门教程.md](docs/guide/CFST-GUI入门教程.md) |
| 首次使用：导出目录、COLO 词典、输入源和测速 | [docs/guide/quick-start.md](docs/guide/quick-start.md) |
| 产品定位、发行资产和安装建议 | [docs/guide/介绍产品.md](docs/guide/介绍产品.md) |
| 运行、部署、构建与签名 | [docs/guide/deployment.md](docs/guide/deployment.md) |
| 配置目录、字段默认值和旧配置兼容 | [docs/guide/configuration.md](docs/guide/configuration.md) |
| 全部开发、检查与发版命令 | [docs/dev/commands.md](docs/dev/commands.md) |
| 跨端命令、事件、配置与任务行为基线 | [docs/dev/behavior-baseline.md](docs/dev/behavior-baseline.md) |
| 功能接口契约、配置结构和代码定位 | [docs/reference/README.md](docs/reference/README.md) |
| 浏览器组件测试与截图基线 | [docs/dev/browser-tests.md](docs/dev/browser-tests.md) |
| WebUI、Docker、Android 和 Actions 环境变量 | [docs/guide/docker-env.md](docs/guide/docker-env.md) |
| Android 架构、SAF 文件访问和移动端桥接 | [docs/mobile/android-mobile.md](docs/mobile/android-mobile.md) |
| Cloudflare DNS Token 最小权限 | [docs/integration/cloudflare-api-token.md](docs/integration/cloudflare-api-token.md) |
| GitHub 结果导出 PAT 最小权限 | [docs/integration/github-pat.md](docs/integration/github-pat.md) |
| Telegram Bot 上传通知配置和排错 | [docs/integration/telegram-bot.md](docs/integration/telegram-bot.md) |
| 上传筛选和自动推送口径 | [docs/integration/upload-design.md](docs/integration/upload-design.md) |
| 版本更新日志 | [CHANGELOG.md](CHANGELOG.md) |
| 全部历史版本发布说明 | [docs/release-notes/README.md](docs/release-notes/README.md) |

## 配置与数据

配置根目录由 Go 的 `os.UserConfigDir()` 决定并追加 `CFST-GUI`；桌面端固定使用应用数据目录，Android 使用 `/storage/emulated/0/Android/data/<包名>/files`。设置页不再提供自定义储存目录，仍可用 `CFST_GUI_PORTABLE_ROOT` / `portable.json` 启用便携数据目录。

主要文件：

- `storage.json`：储存 bootstrap，旧版自定义 `storage_dir` 只用于一次性迁移
- `desktop-config.json` / `mobile-config.json`：桌面 GUI / WebUI 与 Android 的当前配置快照，结构同构；`config.json` 兼容旧桥接结构
- `source-profiles.json`：输入组（`items[].sources`）
- `cfip-log.txt`：调试日志，默认 JSONL，可切换自由格式和记录粒度
- `exports/`、`imports/`、`backups/`：结果导出、导入文件和导入前备份

旧配置缺少的字段在读取时补当前默认值，未知字段不会导致读取失败，但保存、导入、WebDAV 写回或切换档案后会被清理为规范格式。字段级说明见[配置详解](docs/guide/configuration.md)。

## 注意事项

- 默认文件测速 URL 为 `https://speed.cloudflare.com/__down?bytes=99999999`（该端点拒绝 ≥ `100000000`），内置备用地址 `https://st.net24.de5.net/512m` 并默认开启 429 轮换模式（遇到 429 自动切换下一个测速地址并立即重测，支持添加多个地址与快捷切换）；旧版本的默认地址在配置归一化时自动跟随，自定义地址不受影响。
- HTTP 出口统一使用共享客户端，文件测速默认优先 HTTP/3，失败回退 TCP 上的 HTTP/1.1/2；来源抓取与追踪探测固定走 TCP，不让 QUIC 握手吃掉抓取或追踪超时；测速 GET 带 `no-store`/`no-cache` 并校验长度、Range 与 Digest/MD5/SHA256 响应头。TLS 证书校验默认关闭，可在「网络与任务 → TLS 证书校验」开启；远端来源抓取和更新包始终校验。
- 测速结果会受代理、运营商、路由器策略和本地网络状态影响；追踪探测、文件测速与大规模扫描可能触发远端或网络侧限制。
- DNS 读取页不会修改线上记录；定时任务和测速后自动推送会真实创建、更新或删除记录，启用前请先读取并确认记录名与分流规则。
- 配置和归档文件可能包含敏感凭据，不要提交到公开仓库或公开分享。

## 联系方式

Telegram 群组：<https://t.me/CFSTGUI>

Telegram 频道私信：<https://t.me/axuitomo_pindao?direct>

## 致谢与参考

- [XIU2/CloudflareSpeedTest](https://github.com/XIU2/CloudflareSpeedTest)：最初的核心测速逻辑基础（上游 GPLv3 归属见 [第三方许可清单](THIRD-PARTY-NOTICES.md)）
- [Leo-Mu/montecarlo-ip-searcher](https://github.com/Leo-Mu/montecarlo-ip-searcher)：MICS 抽样搜索思路
- [cmliu/CF-Workers-SpeedTestURL](https://github.com/cmliu/CF-Workers-SpeedTestURL)：测速 URL 相关参考
- [Netrvin/cloudflare-colo-list](https://github.com/Netrvin/cloudflare-colo-list)：Cloudflare COLO 数据来源参考
- [baipiao.eu.org cloudflare locations](https://www.baipiao.eu.org/cloudflare/locations)：COLO 词典备用城市命名源（参考自 [PoemMisty/CFData-WEB](https://github.com/PoemMisty/CFData-WEB)）
- [Cloudflare local IP ranges](https://api.cloudflare.com/local-ip-ranges.csv)：Cloudflare 本地 IP 段数据来源
- [xiaolin-007/CloudFlareScan](https://github.com/xiaolin-007/CloudFlareScan)：Cloudflare 扫描工具相关参考

## 友情链接

- [LINUX DO](https://linux.do)
- [NodeSeek](https://www.nodeseek.com)
- [NodeLoc](https://www.nodeloc.com)

## License

Copyright (C) 2026 axuitomo.

本项目采用 GNU GPL 第 3 版（SPDX：GPL-3.0-only），完整许可文本见 [LICENSE](LICENSE)。`LICENSE` 是 FSF 原文的逐字副本，请勿在其中追加项目名、版权行、注释或第三方声明，也不要合并其它协议，否则 GitHub 等平台会把许可判为无法识别；`pnpm check:license` 会校验这一点。

随发行物分发的第三方组件、原始许可证文本和归属清单见 [THIRD-PARTY-NOTICES.md](THIRD-PARTY-NOTICES.md)。
