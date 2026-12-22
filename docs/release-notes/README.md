# 发布说明索引

本目录按版本归档 CFST-GUI 的发布说明。每个文件包含对应版本的变更摘要、验证方式、最低系统要求和发行资产；[v2.0.3](./v2.0.3.md) 的 GitHub Release 已撤回（代码与标签保留），缺陷修复随 [v2.0.4](./v2.0.4.md) 重新发布，当前最新版本为 [v2.3.4](./v2.3.4.md)。每次发布的 Release 正文必须包含 `## 最低系统要求` 小节并列出 Windows / macOS / Linux / Android / iOS 的最低支持版本。

| 版本 | 变更摘要 |
| --- | --- |
| [v2.3.4](./v2.3.4.md) | 汇总预览版并收紧追踪探测：严格隔离 `inline`/`file`/`url` 输入源并新增 WebUI 流式上传与 SHA-256 去重；对齐全端 32 MiB/16 MiB/12 MiB 体积上限、紧凑 JSON 与强压缩 ZIP 备份；新增统一存储清理规划、层级占用估算与跨端契约守卫；压缩轮转日志并隔离 `sqliteprobe`；禁止 `trace_error` 软通过进入第三阶段，补齐 `trace_soft_pass` 诊断字段并统一前后端固定状态码 `200`。 |
| [v2.3.3-preview.1](./v2.3.3-preview.1.md)（预览版） | 严格隔离 `inline`/`file`/`url` 输入源并新增 WebUI 流式上传与 SHA-256 去重；对齐全端 32 MiB 配置/输入源上限、16 MiB 结果上限与 12 MiB 历史上限并统一紧凑 JSON 与强压缩 ZIP 备份；新增统一存储清理规划与层级占用估算及跨端契约守卫；压缩轮转日志、新增 JSON gzip 1 KiB 阈值并隔离 `sqliteprobe` 构建标签。 |
| [v2.3.3](./v2.3.3.md) | 新增本地配置备份保留策略与「立即整理配置包数据」入口，WebUI `/api/command/` 接入 JSON gzip 与慢请求日志，统一全端导入/导出体积上限，清理非 `inline` 输入源残留正文、过期更新/导出临时文件及旧缓存/日志膨胀，修复竞速下载排空缺陷与 WebUI 大文件下载方式，并优化 `config.load` / `SourcesFromAny` 热路径。 |
| [v2.3.2](./v2.3.2.md) | 汇总预览版及后续改动：新增第一阶段 TCP 单次抖动阈值与发包策略明示，补齐 iOS / Android 安全区、键盘与输入法兼容，修复重定向凭据泄露、启动迁移竞态、首页白屏与运行链路审计 9 处问题，并将调度、时间显示与配置导出文件名统一为系统真实时区。 |
| [v2.3.2-preview.5](./v2.3.2-preview.5.md)（预览版） | 在 preview.4 基础上修复运行链路审计发现的 9 处问题（冷启动任务恢复、后置推送开关过滤、WebUI 终态事件保留、DNSHE 子域分流、GitHub 导出筛选、启动失败提示、取消事件、并发刷新与事件状态清理），并包含源码拆分回退与残留引用清理。 |
| [v2.3.2-preview.4](./v2.3.2-preview.4.md)（预览版） | 在 preview.3 基础上修复启动主题兜底时区与输入源旧存储键清理遗漏，完整包含首页白屏修复及前序审计修复。 |
| [v2.3.2-preview.3](./v2.3.2-preview.3.md)（预览版） | 修复拆分 `App.vue` 后遗漏平台服务初始化导致的首页/全屏白屏，补充根组件挂载浏览器冒烟测试。 |
| [v2.3.2-preview.2](./v2.3.2-preview.2.md)（预览版） | 修复 DNS/GitHub 客户端跨主机重定向凭据泄露与启动迁移竞态，统一调度与时间显示为系统真实时区并移除 `ui.utc_offset_minutes` 维护，拆分全部超过 400 行的 Go/前端生产源码，补充结果展示测试与文档修正。 |
| [v2.3.2-preview.1](./v2.3.2-preview.1.md)（预览版） | 新增第一阶段 TCP 单次抖动阈值与发包策略明示，补齐 iOS / Android 安全区、异形屏及软键盘适配，修复移动端输入法联想组合输入与 iOS 键盘聚焦滚动/浮层定位问题。 |
| [v2.3.1](./v2.3.1.md) | 汇总预览版改动：修复 iOS / Android 原生启动、常亮、本地化与分发兼容，重构自动运维设置页并修复三级金丝雀调度，完成全平台兼容性扫描修复（macOS 脚本、Linux CA/manifest、Android WebView 111、跨平台分发器、剪贴板回退、macOS ditto 更新）并统一声明最低系统要求。 |
| [v2.3.1-preview.3](./v2.3.1-preview.3.md)（预览版） | 重构自动运维设置页与 3 级补货托管平台范围，修复立即试跑与提前唤醒调度；支持 iOS TrollStore 一键安装；完成全平台兼容性扫描修复（macOS 脚本、Linux CA/manifest、Android WebView 111、跨平台分发器、剪贴板回退、macOS ditto 更新）并统一声明最低系统要求。 |
| [v2.3.1-preview.2](./v2.3.1-preview.2.md)（预览版） | 为 iOS IPA 补 ad-hoc 签名与 `LC_CODE_SIGNATURE` 校验并新增 AltStore/SideStore Source JSON；补齐 iOS 运行时、下载临时文件、书签与 64 并发默认值；集中修复日志脱敏、存储健康检查、WebUI 输出路径、前端弹窗/保存/定时、Android 检查脚本、发布资产校验与静默安装器问题。 |
| [v2.3.1-preview.1](./v2.3.1-preview.1.md)（预览版） | 修复 iOS 启动白屏根因与深色启动闪白，补齐 iOS/Android 任务常亮、Android 安全区重注入、启动图与原生层中英双语、桌面端窗口首帧底色与 Windows 安装器双语本地化，并统一输入源页与系统配置页的面板自动收起。 |
| [v2.3.0](./v2.3.0.md) | 新增全端中英双语国际化、macOS 与 iOS（未签名 `.ipa`）发布构建、设置「关于」页面与结果「复制选项」弹窗；修复金丝雀运维全链路隐患、MCIS/下载并发稳健性、CodeQL/Dependabot/Actions 安全问题与输入源静默保存状态卡死；升级 Android/Capacitor 9 与前端工具链并同步全量文档与结果页排版。 |
| [v2.2.8](./v2.2.8.md) | 默认开启完整下载测速与主备多测速地址 429 自动轮换、支持从 HTML 网页提取输入源并随链接实时同步自动命名、主题模式默认改为随本地时间切换并全面修复桌面端/WebUI/Android 跟随系统主题、首帧防闪烁与下拉选择自动保存。 |
| [v2.2.7](./v2.2.7.md) | 新增结果页复制带端口与剪贴板回退、CSV 导出端口策略（`export.port_policy`）、输入组 `CFST1:` 无状态分享与导入、并发 DNS 推送与「半成功」通知、金丝雀高峰期关闭 3 级补货、GitHub 自定义 API 地址与稳定版自动检查更新，并修复 CIDR 预览卡死、每日定时唤醒、实时进程展示与视图切换闪烁。 |
| [v2.2.6](./v2.2.6.md) | 修复视图切换重影与高频导航/DNS/分页并发竞态、对齐跨端更新平台检测与 Android 端隔离、加固 Android 预测性返回/Edge-to-Edge 安全区/前台服务/应用内安装与 SAF 权限生命周期，并完善 16KB 页对齐全量校验与 Gradle 镜像重试。 |
| [v2.2.5](./v2.2.5.md) | 上线三级金丝雀运维（替代独立定时任务与重复 DNS 推送策略）、默认 V4/V6 输入组、CSV 测速端口列与更新进度条，并全面重构输入源交互、全站浮层/弹窗一致性、并发保存防竞态与 Android 返回手势/软键盘避让。 |
| [v2.2.2](./v2.2.2.md) | 修复 Android 底部选择弹窗触摸点击闪退、完善结果页跨批次历史失败行过滤/时间窗/行级覆盖与切页恢复边界，并覆盖升级 `cross-spawn` 与 `glob`。 |
| [v2.2.1](./v2.2.1.md) | 测速字段 `min_download_mb_s` 正名与兼容、`download_get_concurrency` 默认改 `1`、Stage 2 超时 `1200ms` 与回退上下文修复、Stage 3 高 BDP 窗口修复、Android 视口避让与前台服务加固、WebUI 沙箱与安全校验修复。 |
| [v2.2.0](./v2.2.0.md) | 结果页新增后端持久化本地历史、跨批 IP 去重、国家/地区筛选与 Top-N 复制/导出；Telegram 通知支持自定义 API 地址；上传通知与任务看板新增测速漏斗与阶段淘汰原因汇总；邮件 RFC 2047 编码修复；核心包收拢至 `internal/kernel` 与前端模块拆分。 |
| [v2.1.9](./v2.1.9.md) | 输入源名称规则按 bestcf 优选清单重建（40 余条名称映射）；同一链接只保留一个输入源，重复项标出并阻止预览与保存；通用来源命名跳过格式片段；暗色主题补齐输入源页语义色映射。 |
| [v2.1.8](./v2.1.8.md) | 结果 CSV 在「地区码」之后新增「国家/地区」列（新旧文件追加前自动补齐）；文件测速配额进度改按成功 IP 目标计算；阶段 0「过滤」计入输入源内部重复候选；通知邮件头部过滤 CR/LF；修复暗色主题取值胶囊白底白字。 |
| [v2.1.7](./v2.1.7.md) | 修复设置页切换 COLO 获取模式后追踪 URL 为空、标准模式把追踪 URL 降级为灰显备用项的问题；追踪有效状态码固定 `200`，界面不可改，旧配置的 `0`/`204` 读入即归一化为 `200`。 |
| [v2.1.6](./v2.1.6.md) | DNS 平台接入收敛为注册表（新增平台只需一个描述符文件）；DNS 读取新增分流记录名作用域与一级子域名按 Zone 补全；结果页新增国家/地区列；新增前后端 DNS 平台 kind 一致性守卫与 Android 清单明文断言。 |
| [v2.1.5](./v2.1.5.md) | 修复阶段 2 追踪在 UDP/443 被封或被代理截走的网络上整批超时淘汰：追踪与来源抓取一致固定走 TCP，不再让 QUIC 握手吃满 `stage2_timeout_ms`；质量门禁收敛为 `.github/actions/quality-gate`，Quality 与 Release 共用一份定义，前端格式检查改为全量。 |
| [v2.1.4](./v2.1.4.md) | 前端 App.vue/composables 与 bridge 按域拆分，运行时代码去字符串化；新增 check:fast、no-string-code 与 depguard 依赖方向门禁；修复 Android 桥接 panic 与 Kotlin JSON 控制字符处理。v2.1.3 的多平台 DNS 读取、CNAME 保护与平台自检随本版首发。 |
| [v2.1.3](./v2.1.3.md) | 多平台 DNS 读取与分流推送；DNSHE 子域名标签按 `<标签>.<完整域名>` 解析、平台自检固定主域名；新增 CNAME 覆盖开关并默认拒绝；修复 stage3 并发归一化与安卓实时测速行节流。 |
| [v2.1.2](./v2.1.2.md) | Windows 安装器改为 Go/Wails 自绘界面并新增查看许可证；GPL-3.0 与第三方声明随产物分发；安装器安全加固、WebUI/诊断 ZIP/邮件与 Android 更新校验修复；回退 2.1.1 启动同步链改动。 |
| [v2.1.1](./v2.1.1.md) | 探测吞吐优化（阶段 1 TCP 采样并发、追踪并发 30→100、冷却只算链路侧异常、文件测速最低速提前收工）；修复 Android 软键盘弹出时设置页像卡死；前端冷启动收尾（Vue 3.6.0-rc.15 默认入口、启动屏淡出 120ms、启动链让到首帧之后，该启动链改动已在 v2.1.2 回退）。 |
| [v2.1.0](./v2.1.0.md) | 新增阿里云 DNS 与 DNSPod 平台并与 Cloudflare/DNSHE 并列推送，平台卡片默认折叠；移除 CLI 模式、HTTPing 模式与「屏蔽 403/1034」开关，403/1034 一律淘汰；探测策略三阶段桌面排版收口；桌面支持拖放输入文件。 |
| [v2.0.7](./v2.0.7.md) | 探测策略界面改为折叠行并按低端 WebView 约束重做表单（单位内嵌、0 值语义、地区码标签、第三阶段三层结构、MICS 自动推导值）；WebView2 profile 迁到本地缓存；COLO 词典启动自检；修复追踪诊断与下载重定向竞态、worker panic 静默。 |
| [v2.0.6](./v2.0.6.md) | 输入组/来源交互与页面动画优化，浅深色主题统一；配置保存并发保护；Windows 签名时间戳和浏览器回归测试。 |
| [v2.0.5](./v2.0.5.md) | 新增输入组级 IP/COLO 配置与档案、自托管 Cloudflare Worker 探针；启用配置节流并兼容迁移追踪字段与旧配置，移除失效字段，修复展开时滚动跳动。 |
| [v2.0.4](./v2.0.4.md) | 修复 2.0.3 撤回的文件测速实时速率读数缺陷（改为 1 秒滑动窗口）；403/1034 一律不留在结果里、两处 CSV 统一为 10 列、新增 `probe.edge_rejected` 界面事件（1034 无需开 debug 即可见）；新增「DNS 与 ECH」设置卡片与 `doh.test`、403/1034 双开关、`custom_host_sni` 总开关、测速 URL 前移。 |
| [v2.0.3](./v2.0.3.md)（已撤回） | 新增 DoH 输入源解析与来源请求 ECH（含设置页预设与 CLI `-doh`/`-ech*`）；下载测速并发上限提升到 16；新增 `source_pool_limit` 候选池上限；快照写盘合并、结果行缓存、COLO 词典索引与 HTTP/3 失效暂停；修复来源超时回退、阶段完成判定、调度撞车跳过、配置写入与来源状态丢失，以及前端双 shell 挂载。 |
| [v2.0.2](./v2.0.2.md) | 新增多渠道上传通知（Telegram、Webhook、钉钉、企业微信、Email）与 MICS 抽样预算/并发、下载成功数上限配置；Windows 新增系统代理支持；修复 HTTP/2 握手超时、Android 通知权限判断与冷启动任务动作误触；以 oxlint + oxfmt 取代 ESLint + Prettier。 |
| [v2.0.1](./v2.0.1.md) | 修复 Android WebView 渲染进程被系统回收后进程被终止的问题，并消除冷启动、重建期间的白色过渡；原生窗口与 WebView 底色跟随应用主题、Android 12+ 启动窗口改用应用图标；清理 CodeQL Code Scanning 告警；Android `versionCode` 提升为 `20002`。 |
| [v2.0.0-fix](./v2.0.0-fix.md) | 修复 bridge 通道判定与健康探测阻塞、Windows WebView2 数据目录、移动端帮助提示；修复 Quality/CodeQL Android SDK 初始化和 Windows 异步迁移测试；Android `versionCode` 提升为 `20001`。 |
| [v2.0.0](./v2.0.0.md) | 设置页新增分区帮助说明并收紧布局；前端静态资源缓存策略统一（入口 `index.html` no-cache、带哈希资产 immutable）；启动时标注前端来源、缺失前端产物时给出明确修复指引；Windows 桌面/CLI 启动模式拆分随 2.0.0 正式纳入发行资产；新增 vapor-mode 与 frontend-boundary 质量门禁；`wails3 dev` 默认桌面开发配置与孤儿 Vite 端口清理；`docs/reference` 拆分为五个聚焦文档。 |
| [v1.9.8](./v1.9.8.md) | Windows 发行形态改为 NSIS 安装器（桌面版与 CLI 版拆分、代码签名、PE 版本资源）；WebUI 默认只绑定回环地址并强制令牌；`wails3 dev` 默认拉起原生桌面窗口；修复 WebUI 误走桌面 IPC 通道；Android 前台服务修复；工具链基线统一升级（JDK 25、AGP 9.3.2、NDK r30、Wails beta.20、pnpm 12.3.4、vite 8.3.0）。 |
| [v1.9.7](./v1.9.7.md) | Android 在线更新改用安全版本比较；更新响应要求 GitHub Release 提供 `tag_name`；前端 bridge 归一化非对象响应；发布构建目录和脚本按 build/checks/dev 分类。 |
| [v1.9.6](./v1.9.6.md) | 强化代码质量与静态检查体系：新增 golangci-lint、actionlint、stylelint、markdownlint、根目录 ESLint 以及 Android ktlint/detekt 检查，配套补充 `.editorconfig`、`.golangci.yml`、`.markdownlint-cli2.jsonc`、`eslint.config.mjs`、`detekt-baseline.xml` 等配置文件。 |
| [v1.9.5](./v1.9.5.md) | 修复 Android 文件选择、目录授权与持久化存储访问，并收紧更新文件的 FileProvider 暴露范围。 |
| [v1.9.4](./v1.9.4.md) | 迁移桌面端 Wails 集成至 Wails v3 beta.16。 |
| [v1.9.3](./v1.9.3.md) | 修复 Go 间接依赖版本并刷新前端锁文件。 |
| [v1.9.2](./v1.9.2.md) | 优化 MCIS 候选结果复用与探测流程，减少重复 TCP 测量并保留 MCIS 诊断数据。 |
| [v1.9.1](./v1.9.1.md) | MCIS 探针流程支持独立的阶段限制、并发执行与实时进度展示，前端任务状态和暂停、恢复、取消交互同步完善。 |
| [v1.9.0](./v1.9.0.md) | MCIS 搜索探针改用 `GET` 获取 Cloudflare trace，并恢复 TLS 证书校验、`TraceURL` 目标选择和 COLO allow/deny 过滤，失败探针不再进入 Top N。 |
| [v1.8.9](./v1.8.9.md) | Cloudflare DNS 推送区分“无可上传 IP”“全部目标失败”和“部分完成”：分流或组合推送全部目标失败时返回失败状态，部分目标成功时保留 `partial`，定时任务状态、上传通知和 Telegram 通知不再把这些结果改写为普通完成。 |
| [v1.8.8](./v1.8.8.md) | 新增上传结果 Telegram 通知：手动上传、测速后自动上传、定时任务和策略管道自动上传会生成统一通知摘要，支持在设置页配置 Bot Token / Chat ID 并发送测试通知。 |
| [v1.8.7](./v1.8.7.md) | 修复 Windows 安装前 WebView2 Runtime 检测：缺失运行时时先提示并安装依赖，避免安装后首次启动直接失败。 |
| [v1.8.6](./v1.8.6.md) | 修复 Android 前台探测服务重复启动路径：重复手动启动或定时启动不再停止正在运行的前台服务，任务结束时会使用最新 `startId` 正确收尾，避免误杀当前任务或留下残留服务。 |
| [v1.8.5](./v1.8.5.md) | 设置页与输入源页改为自动保存：交互、切页和关闭页面前会尝试静默保存，输入组切换/删除当前输入组前会先补齐当前变更，减少手动保存丢失配置的概率。 |
| [v1.8.4](./v1.8.4.md) | 前端包管理迁移到 pnpm workspace：新增根目录 `package.json`、`pnpm-workspace.yaml`、`.npmrc` 和 `pnpm-lock.yaml`，移除 `frontend/package-lock.json`，CI、脚本、文档和 Release workflow 全部改用 pnpm。 |
| [v1.8.3](./v1.8.3.md) | 前端工具链同步到 Vite 8、Tailwind CSS 4、TypeScript 6、`@vitejs/plugin-vue` 6 和 `vue-tsc` 3；Tailwind 改由 `@tailwindcss/vite` 接入，PostCSS 配置只保留 Autoprefixer，并刷新 `frontend/dist` hashed assets。 |
| [v1.8.2](./v1.8.2.md) | 修复 Android WebView 中输入框被软键盘遮挡的问题：Activity 使用 `adjustResize`，前端按 `visualViewport` 同步可视高度，并在键盘打开时隐藏底部导航。 |
| [v1.8.1](./v1.8.1.md) | 全端应用图标替换为蓝底白色闪电图标，覆盖桌面主图标、托盘图标、Windows 安装器图标、前端 favicon 和 Android 启动器图标。 |
| [v1.8.0](./v1.8.0.md) | 新增桌面、WebUI、Android 共用的运行时清理链路，周期性释放 idle 连接、过期缓存和内存快照，并避免在任务运行中执行重清理。 |
| [v1.7.9](./v1.7.9.md) | 在线更新检查改为只读取 GitHub Releases latest 版本信息，发现新版本后不再在检查阶段拉取更新 manifest 和匹配安装包，降低设置页“检查更新”的等待时间。 |
| [v1.7.8](./v1.7.8.md) | 移除 Go 1.24+ 下已 deprecated 且无效的 `rand.Seed` 初始化，依赖 Go 1.20+ `math/rand` 顶层随机源自动播种，保持现有 IP 取样逻辑不变。 |
| [v1.7.7](./v1.7.7.md) | 工作流运行时按职责拆分 DAG、节点执行、payload 解析和 runtime 状态文件，降低策略管道维护成本。 |
| [v1.7.6](./v1.7.6.md) | DNS 页面拆分为只读记录查询入口，支持按 Zone、当前配置记录名或自定义名称读取 Cloudflare A/AAAA 记录，避免误触发线上记录修改。 |
| [v1.7.5](./v1.7.5.md) | 工作流画布补齐输入源组配置：可从当前绑定配置或已有输入组选择输入源，并支持“全部启用输入源”和自定义勾选两种模式。 |
| [v1.7.4](./v1.7.4.md) | 聚焦发行阻塞收口与三端发布面同步，确保桌面端、Android 手机端、Linux WebUI / Docker Compose bundle 和 GHCR 多架构镜像统一发布到 `1.7.4`。 |
| [v1.7.3](./v1.7.3.md) | 聚焦发行前维护体系、质量门禁和 Docker/GHCR 发布链路收口，确保桌面端、Linux WebUI、Android 与容器镜像的默认版本面统一到 `1.7.3`。 |
| [v1.7.2](./v1.7.2.md) | 主要聚焦桌面端与 WebUI 的异步任务链路收口、配置时间显示与保存体验修复，以及发布面默认版本同步。 |
| [v1.7.1](./v1.7.1.md) | 主要聚焦 Android 启动探测闪退修复、在线更新 APK 选择链路加固，以及发布面版本同步。 |
| [v1.7](./v1.7.md) | 以 `v1.6` 为基准，重点收敛 Android 长任务稳定性、任务恢复/结果落盘链路、桌面端与移动端设置页信息架构，以及 Linux WebUI / Docker 与多架构发布面的统一。 |
| [v1.6](./v1.6.md) | 以 `v1.5` 为基准，重点收敛统一上传筛选、输入组与共享核心，增强更新下载链路，并把桌面端、Linux WebUI/Docker Compose 与 Android 的公开版本面统一提升到 `1.6`。 |
| [v1.5](./v1.5.md) | 以 `v1.4` 为基准，重点补齐桌面端、Linux WebUI/Docker 和 Android 三端发布链路，新增自动调度、GitHub 结果导出、CSV 编码控制、配置兼容净化和更完整的文档说明。 |
| [v1.4](./v1.4.md) | 以 `v1.3` 为基准，重点修复 Android 版本号显示异常，并补齐桌面端与安卓端共用的测速参数、设置页和发布元数据一致性。 |
| [v1.3](./v1.3.md) | 相比 `v1.2` 重点提升测速准确性、配置迁移和移动端体验：文件测速新增 HTTP Range 分片并发、自动续连、HTTP/3 优先与协议回退，输入源支持 IP/CIDR/域名混合解析、注释清洗、MICS 抽样和输入组；新增配置压缩包导入导出、本地备份/还原、WebDAV 备份/还原和储存目录健康检查。 |

> 说明：本索引由 `docs/release-notes/` 下的版本文件整理而成，按版本号从新到旧排列；完整变更、验证命令和发行资产见各版本文件。
