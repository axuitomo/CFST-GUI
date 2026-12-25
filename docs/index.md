# CFST-GUI 文档索引

**简体中文** | [English](./index.en.md)

README 是项目快速入口；本文档索引 `docs/` 下的深入说明。除入门指南提供英文版外，其余文档当前以简体中文为主。

## 文档索引

| 场景 | 文档 | 说明 |
| --- | --- | --- |
| 新手入门 | [入门指南](./guide/beginner-guide.md) | 首次安装提示、四步速览、COLO 词典、输入源、Error 1034、参考参数与常见问题 |
| 项目速览 | [README](../README.md) | 产品定位、运行形态、功能概览、最低系统要求与数据文件 |
| 部署与构建 | [部署与构建](./guide/deployment.md) | 开发环境、桌面/WebUI/Docker/Android/iOS 构建、签名与 Release |
| 配置字典（唯一权威源） | [配置详解](./guide/configuration.md) | 配置目录、字段默认值、兼容别名、字段净化与金丝雀运维配置 |
| 环境变量与 Secrets | [Docker 与环境变量](./guide/docker-env.md) | `CFST_WEBUI_*`、`CFST_GUI_PORTABLE_ROOT`、`CFST_VERSION`、签名环境变量与 Actions Secret |
| 架构与代码归位 | [架构约束](./dev/architecture-constraints.md) | 仓库分层、Go/前端/Android 边界、跨端契约与验证入口 |
| Agent 架构规则 | [Agent 代码架构规则](./dev/agent-code-architecture.md) | L1–L4 单向依赖规则与代码归位速查 |
| Agent 决策方法 | [Agent 决策方法](./dev/agent-decision-method.md) | 非平凡改动的权衡优先级与检查项 |
| Agent 工作流与门禁 | [Agent 工作流与验证](./dev/agent-workflow-validation.md) | 修改流程、`pnpm gate` / `check:fast` / Vapor / 文档检查与同步规则 |
| 目录目标与迁移 | [仓库结构目标与迁移路线](./dev/repository-structure-target.md) | 目标职责映射、依赖方向与渐进迁移清单 |
| 跨端基线 | [跨端行为基线](./dev/behavior-baseline.md) | 共享 golden 覆盖范围、允许的平台差异与契约更新规则 |
| 命令速查 | [运行、验证与发布命令](./dev/commands.md) | 运行模式、前端/Go/Android 检查与 Release 命令 |
| 浏览器回归 | [浏览器回归测试](./dev/browser-tests.md) | Vitest Browser Mode、Playwright E2E / Aria / 布局回归 |
| 调试日志排查 | [日志观察规则](./dev/agent-log-observation.md) | 日志落盘、事件与 `reason` 词表、下钻顺序与体积上限 |
| 参考文档入口 | [参考文档](./reference/README.md) | 导航到功能链路、接口契约、文件布局/CSV、外部接口与代码定位 |
| 上传与推送设计 | [上传链路设计](./integration/upload-design.md) | 三级收敛筛选、四平台分流与同步、自动推送和通知汇总 |
| Cloudflare 集成 | [Cloudflare API Token 权限设置教程](./integration/cloudflare-api-token.md) | 最小权限 Token、Zone ID、常见报错与安全边界 |
| GitHub 集成 | [GitHub PAT 权限设置教程](./integration/github-pat.md) | fine-grained PAT 最小权限、路径模板与常见报错 |
| Telegram 集成 | [Telegram Bot 通知教程](./integration/telegram-bot.md) | Bot Token、Chat ID、代理规则与常见报错 |
| Android 架构 | [Android Mobile Architecture](./mobile/android-mobile.md) | Capacitor + gomobile 架构、SAF、在线更新、16KB 对齐与桥接机制 |
| Android 调试 | [Android Debug 使用与日志读取](./mobile/android-debug.md) | 真机 Debug 包安装、CDP relay、Logcat 与诊断包取证 |
| 版本发布说明 | [发布说明索引](./release-notes/README.md) | 全部正式版本发布说明（当前最新：[v2.3.5](./release-notes/v2.3.5.md)） |

## 最短启动

```bash
go install github.com/wailsapp/wails/v3/cmd/wails3@v3.2.0
pnpm install
wails3 dev
```

无参数运行时默认进入桌面 GUI（与 `--gui` 等价）；CLI 模式与 CFST 兼容参数已移除（传入 `--cli` 或其他 flag 会以状态码 2 退出；只传文件路径按拖放导入处理）。Linux WebUI bundle 由 `bash scripts/build/build-release.sh linux` 生成，详见 [部署与构建](./guide/deployment.md)。

## 事实来源

这些文档基于当前源码整理，主要来源包括 `apps/desktop/`、`apps/webui/`、`apps/android/`、`apps/ios/`、`internal/adapters/{host,desktop,webui}/`、`internal/kernel/appcore/`、`internal/kernel/domain/`、`internal/kernel/infra/`、`packages/frontend/src/`、`scripts/build/`、`.github/workflows/` 与 `mise.toml`。
