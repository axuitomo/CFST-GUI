# Docker 与环境变量

本文档集中说明 CFST-GUI 在 WebUI、Docker Compose、构建脚本、Android 签名和 GitHub Actions 中使用的环境变量。

## WebUI 运行时

| 变量 | 默认值 | 使用位置 | 说明 |
| --- | --- | --- | --- |
| `CFST_WEBUI_ADDR` | `127.0.0.1:34115` | `internal/adapters/webui/server.go` | WebUI HTTP Server 监听地址；默认只绑定本机回环地址。 |
| `CFST_WEBUI_TOKEN` | 空 | `internal/adapters/webui/server.go` | WebUI 访问令牌；绑定回环地址时为空即免鉴权，绑定非回环地址时为空会拒绝启动。 |
| `CFST_GUI_PORTABLE_ROOT` | 空 | `internal/adapters/host/storage.go` | 便携数据根目录；实际数据目录为 `${CFST_GUI_PORTABLE_ROOT}/data`。 |
| `CFST_WEBUI_ALLOWED_ROOTS` | 空 | `internal/adapters/webui/server.go` | WebUI 文件列表和下载允许访问的根目录，支持逗号或系统路径列表分隔符（Linux 为冒号，Windows 为分号），保留 Windows 盘符中的冒号。 |
| `CFST_HTTP_PROTOCOL` | `auto` | `internal/kernel/infra/httpclient/client.go` | 默认 HTTP 协议，可用 `auto`、`tcp`、`h1`、`h2`、`h3`。 |
| `CFST_RUNTIME_DIAGNOSTICS` | 空 | `internal/kernel/infra/runtimecleanup` | 运行时诊断开关；设为 `1`/`true` 后可读取内存、goroutine 和最近清理摘要。 |
| `CFST_RUNTIME_DIAGNOSTICS_REMOTE` | 空 | `internal/kernel/infra/runtimecleanup` | 远程运行时诊断开关；仅在同时配置 `CFST_WEBUI_TOKEN` 时允许非本机回环请求读取诊断。 |

WebUI 文件访问根目录默认包含 `/data` 和当前 `storageRoot()`。如果设置 `CFST_WEBUI_ALLOWED_ROOTS`，其路径会追加到允许列表，而不是替换默认值。

桌面端、Linux WebUI、Docker Compose 和 Android mobileapi 都会启动同一套运行时清理器。默认每 8 小时执行一次周期清理，并按 8 小时限频执行 Go 重回收；任务运行中只做轻量清理，避免影响测速。任务完成后的 30 秒延迟清理只释放 idle 连接、过期缓存和内存快照引用，不删除任务结果 JSON 或 CSV 文件，因此“当前结果”仍可从持久化结果或 CSV 回填。

## Docker Compose

Linux WebUI 发行包内的 `docker-compose.yml` 默认使用：

| 变量 | 默认值 | 说明 |
| --- | --- | --- |
| `CFST_WEBUI_PORT` | `34115` | 宿主机端口映射，映射到容器 `34115`。 |
| `CFST_WEBUI_TOKEN` | 无默认值，必填 | Compose 必填令牌；为空时 `docker compose` 直接报错拒绝启动，用 `openssl rand -hex 24` 生成。 |
| `CFST_VERSION` | `latest` 或脚本版本 | Compose 镜像标签变量；`.env.example` 中由构建脚本写入当前版本。 |
| `CFST_DATA_VOLUME` | `cfst-webui-data` | Docker named volume 的实际名称，用于迁移、备份或多实例隔离。 |
| `TZ` | `Asia/Shanghai` | 容器时区；影响 WebUI 内每日定时任务的本地时间计算，以及 Telegram / Webhook / 邮件上传通知里「时间」行的显示。 |

生成的 Compose 服务会在容器内设置：

```yaml
environment:
  TZ: ${TZ:-Asia/Shanghai}
  CFST_WEBUI_ADDR: 0.0.0.0:34115
  CFST_WEBUI_TOKEN: ${CFST_WEBUI_TOKEN:?CFST_WEBUI_TOKEN is required, generate one with openssl rand -hex 24}
  CFST_GUI_PORTABLE_ROOT: /data
  CFST_WEBUI_ALLOWED_ROOTS: /data
```

数据 volume 默认挂载到 `/data`。因为 `CFST_GUI_PORTABLE_ROOT=/data` 会让应用数据目录解析为 `/data/data`，所以备份 volume 时需要保留整个 `/data` 挂载内容。定时任务、Cloudflare DNS 自动推送、GitHub 自动导出和上传筛选策略均通过 WebUI 保存到该数据目录；Docker 环境变量只负责运行时端口、鉴权、时区和数据挂载。

### Docker 一键启动【推荐】

如果只是想直接运行最新 WebUI 镜像，可以一条命令启动。该命令会使用 GHCR 多架构镜像，创建可自动重启的容器，并把 `/data` 挂到 Docker named volume `cfst-webui-data`，因此升级或重建容器时配置、任务、导出、备份和测速结果都会保留。

```bash
TOKEN="$(openssl rand -hex 24)"; echo "CFST_WEBUI_TOKEN=$TOKEN"
docker run -d \
  --name cfst-webui \
  --restart unless-stopped \
  -p 34115:34115 \
  -e TZ=Asia/Shanghai \
  -e CFST_WEBUI_ADDR=0.0.0.0:34115 \
  -e CFST_WEBUI_TOKEN="$TOKEN" \
  -e CFST_GUI_PORTABLE_ROOT=/data \
  -e CFST_WEBUI_ALLOWED_ROOTS=/data \
  -v cfst-webui-data:/data \
  ghcr.io/axuitomo/cfst-gui:latest
```

启动后访问：

```text
http://<宿主机 IP>:34115
```

首次部署前必须先用 `openssl rand -hex 24` 生成随机令牌并写入 `CFST_WEBUI_TOKEN`，发行包不再带默认令牌。容器内应用数据实际写入 `/data/data`，宿主机侧由 `cfst-webui-data` 这个 Docker volume 持久化。查看 volume 名称或备份时，不要只备份容器文件系统，应备份整个 named volume。

更推荐把服务写成 `docker-compose.yml`，后续升级、查看日志和备份都更稳定：

```yaml
services:
  cfst-webui:
    image: ghcr.io/axuitomo/cfst-gui:latest
    container_name: cfst-webui
    restart: unless-stopped
    environment:
      TZ: Asia/Shanghai
      CFST_WEBUI_ADDR: 0.0.0.0:34115
      CFST_WEBUI_TOKEN: ${CFST_WEBUI_TOKEN:?CFST_WEBUI_TOKEN is required, generate one with openssl rand -hex 24}
      CFST_GUI_PORTABLE_ROOT: /data
      CFST_WEBUI_ALLOWED_ROOTS: /data
    ports:
      - "34115:34115"
    volumes:
      - cfst-webui-data:/data
    healthcheck:
      test: ["CMD", "/app/cfst-webui", "--healthcheck"]
      interval: 30s
      timeout: 5s
      start_period: 10s
      retries: 3

volumes:
  cfst-webui-data:
    name: cfst-webui-data
```

启动和查看状态：

```bash
docker compose up -d
docker compose ps
docker compose logs -f cfst-webui
```

热更新建议交给 Watchtower：它会定时检查 `ghcr.io/axuitomo/cfst-gui:latest`，发现新镜像后拉取并重建 `cfst-webui` 容器。因为数据在 `cfst-webui-data` volume 中，镜像热更新不会丢失 WebUI 配置和历史结果。

```yaml
services:
  cfst-webui:
    image: ghcr.io/axuitomo/cfst-gui:latest
    container_name: cfst-webui
    restart: unless-stopped
    environment:
      TZ: Asia/Shanghai
      CFST_WEBUI_ADDR: 0.0.0.0:34115
      CFST_WEBUI_TOKEN: ${CFST_WEBUI_TOKEN:?CFST_WEBUI_TOKEN is required, generate one with openssl rand -hex 24}
      CFST_GUI_PORTABLE_ROOT: /data
      CFST_WEBUI_ALLOWED_ROOTS: /data
    ports:
      - "34115:34115"
    volumes:
      - cfst-webui-data:/data

  watchtower:
    image: containrrr/watchtower:latest
    container_name: cfst-watchtower
    restart: unless-stopped
    volumes:
      - /var/run/docker.sock:/var/run/docker.sock
    environment:
      TZ: Asia/Shanghai
    command:
      - --cleanup
      - --interval
      - "1800"
      - cfst-webui

volumes:
  cfst-webui-data:
    name: cfst-webui-data
```

这里的“热更新”指容器镜像自动拉取并滚动重建；WebUI 中保存的任务、Cloudflare、GitHub 导出等配置会写入 `/data/data` 并立即持久化。端口、令牌、时区这类 Docker 环境变量仍由容器启动时读取，修改后需要执行 `docker compose up -d` 让容器重建生效。

如需在 Docker 中查看运行时诊断，给 Compose 服务额外设置 `CFST_RUNTIME_DIAGNOSTICS=1`，然后从容器内部或本机回环访问 WebUI 诊断接口。通过宿主机浏览器访问容器映射端口通常会被服务端视为非回环请求；此时必须同时设置 `CFST_RUNTIME_DIAGNOSTICS_REMOTE=1` 和 `CFST_WEBUI_TOKEN`。诊断接口不会默认对公网开放；清理器本身不依赖诊断开关，未开启诊断时也会正常执行。

生成的镜像和 Compose 服务都使用内置健康检查：

```yaml
healthcheck:
  test: ["CMD", "/app/cfst-webui", "--healthcheck"]
```

`--healthcheck` 会从容器内请求 `http://127.0.0.1:34115/api/health`，不依赖 `curl` 或 `wget`，因此适配 `scratch` 镜像。

默认网络模式为 Docker bridge，并通过 `CFST_WEBUI_PORT` 发布端口。需要 host 网络时使用发行包内的 override：

```bash
docker compose -f docker-compose.yml -f docker-compose.host.yml up -d --build
```

如果宿主机 shell 已设置代理变量，但本次 Compose 构建和启动不希望使用这些代理，可临时清除当前命令环境中的代理变量：

```bash
env -u HTTP_PROXY -u HTTPS_PROXY -u ALL_PROXY -u NO_PROXY \
  -u http_proxy -u https_proxy -u all_proxy -u no_proxy \
  docker compose up -d --build
```

该命令只影响当前 `docker compose` 进程；如果 Docker daemon 或 Docker Desktop 已单独配置代理，需要在对应 Docker 设置中关闭。

## Linux 本地运行脚本

Linux bundle 内新增 `run-local.sh`，默认会设置：

| 变量 | 默认值 | 说明 |
| --- | --- | --- |
| `CFST_GUI_PORTABLE_ROOT` | `<bundle>/portable` | 让本地运行时的数据跟随 bundle 落盘到 `portable/data`。 |
| `CFST_WEBUI_ADDR` | `127.0.0.1:34115` | 默认只监听本机回环地址；如需局域网访问可自行覆盖。 |

`run-local.sh` 不会默认注入 `CFST_WEBUI_TOKEN`，因为默认只监听回环地址。如果覆盖 `CFST_WEBUI_ADDR` 暴露到非本机地址，必须同时设置访问令牌，否则服务拒绝启动。

## Release 构建

| 变量 | 默认值 | 使用位置 | 说明 |
| --- | --- | --- | --- |
| `CFST_VERSION` | `2.3.2` | `scripts/build/build-release.sh`、Android Gradle、`apps/installer` | 发行版本号；脚本会写入 Go `github.com/axuitomo/CFST-GUI/internal/adapters/host.version` 与安装器的 `main.version`。 |
| `GOMOBILE_BIN` | `$(go env GOPATH)/bin/gomobile` | Android 构建脚本 | gomobile 可执行文件路径。 |
| `ANDROID_HOME` | 自动推导 | Android 构建脚本 | Android SDK 目录。 |
| `ANDROID_SDK_ROOT` | 自动推导 | Android 构建脚本 | Android SDK 目录，优先级与 `ANDROID_HOME` 互相兼容。 |
| `ANDROID_NDK_HOME` | `<sdk>/ndk/30.0.16248370` | Android 构建脚本 | Android NDK 目录。 |
| `CFST_ANDROID_TOOLCHAIN_DIR` | `$XDG_CACHE_HOME/cfst-gui/android-toolchain` | `scripts/build/build-android-mobile.sh` | Debug 构建时自动推导 SDK/NDK 的工具链根目录。 |
| `CFST_REQUIRE_MACOS_SIGNING` | `0` | `scripts/build/build-release.sh` | 设为 `1` 时强制 macOS 签名、公证和 stapling；未设置时使用 ad-hoc 签名。 |
| `CFST_MACOS_SIGNING_IDENTITY` | 空 | 本地或 CI macOS 构建 | Developer ID Application 身份；设置后即启用签名和公证。 |
| `CFST_APPLE_ID` | 空 | 本地或 CI macOS 构建 | Apple 公证账号。 |
| `CFST_APPLE_APP_PASSWORD` | 空 | 本地或 CI macOS 构建 | Apple ID app-specific password。 |
| `CFST_APPLE_TEAM_ID` | 空 | 本地或 CI macOS 构建 | Apple Developer Team ID。 |

更新联网策略：桌面端与 Android 端检查 GitHub Releases 及读取 `cfst-gui-update-manifest.json`（含其重定向）时仅直连 GitHub 官方 HTTPS 地址，不走第三方镜像、不读取环境代理；下载更新包时会直连并发尝试 GitHub 加速候选链（`ghproxy.vip`、`gh.3w.pm`、`gh.ddlc.top` 和原始 GitHub Release 下载地址），并强制校验官方提供的 64 位 SHA256 摘要（缺失或校验失败均拒绝自动安装）。

`scripts/build/build-release.sh linux` 会一次生成 `amd64` 和 `arm64` 两种 Linux WebUI bundle；`linux-amd64` 与 `linux-arm64` 可按架构单独构建。脚本会用 `CFST_VERSION` 写入每个 bundle 的 `.env.example`，并生成 Docker context 与 `run-local.sh`。

## macOS 签名与公证

当配置了 Developer ID Application 证书与上述签名/公证环境变量（本地或 GitHub Actions Secrets）时，脚本会依次执行 hardened runtime 签名、`codesign --verify`、`xcrun notarytool submit --wait`、`xcrun stapler staple` 和 `stapler validate`；完成后才生成最终 ZIP，因此解压后的 `.app` 可由 Gatekeeper 离线验证公证票据。未配置上述签名凭据时，CI 与本地构建会使用 ad-hoc 签名并打包 `cfst-gui-darwin-{amd64,arm64}.app.zip`。

## Android 签名

Release APK 签名只从环境变量读取，不把 keystore 或密码写入仓库：

| 变量 | 是否必需 | 说明 |
| --- | --- | --- |
| `CFST_ANDROID_KEYSTORE` | Release 必需 | release keystore 文件路径。 |
| `CFST_ANDROID_KEYSTORE_PASSWORD` | Release 必需 | keystore 密码。 |
| `CFST_ANDROID_KEY_ALIAS` | Release 必需 | key alias。 |
| `CFST_ANDROID_KEY_PASSWORD` | Release 必需 | key 密码。 |
| `CFST_ANDROID_VERSION_CODE` | 可选 | Android `versionCode`；默认 `20302`。 |
| `CFST_VERSION` | 可选 | Android `versionName`；默认 `2.3.2`，前缀 `v` 会被去掉。 |

本地 Release 构建示例：

```powershell
$env:CFST_ANDROID_KEYSTORE = 'C:\path\to\release.jks'
$env:CFST_ANDROID_KEYSTORE_PASSWORD = '...'
$env:CFST_ANDROID_KEY_ALIAS = '...'
$env:CFST_ANDROID_KEY_PASSWORD = '...'
$env:CFST_VERSION = '2.3.2'
bash scripts/build/build-release.sh android
```

## GitHub Actions Secret

`.github/workflows/release.yml` 需要以下平台 Secrets。Android Release 使用：

| Secret | 说明 |
| --- | --- |
| `CFST_ANDROID_KEYSTORE_BASE64` | Base64 编码后的 release keystore。 |
| `CFST_ANDROID_KEYSTORE_PASSWORD` | keystore 密码。 |
| `CFST_ANDROID_KEY_ALIAS` | key alias。 |
| `CFST_ANDROID_KEY_PASSWORD` | key 密码。 |

工作流会把 `CFST_ANDROID_KEYSTORE_BASE64` 解码到 runner 临时目录，再通过 `CFST_ANDROID_KEYSTORE` 传给 Gradle。

macOS 与 iOS 均在 `.github/workflows/release.yml` 的 `macos-15` runner 上构建：iOS 固定输出 ad-hoc 签名的 `cfst-gui-ios-arm64.ipa`（不需要 iOS 签名证书 Secret）；macOS 在未配置签名 Secret 时自动使用 ad-hoc 签名，如需开启正式 Developer ID 签名与公证，可按需配置 `CFST_MACOS_CERTIFICATE_BASE64`、`CFST_MACOS_CERTIFICATE_PASSWORD`、`CFST_MACOS_SIGNING_IDENTITY`、`CFST_APPLE_ID`、`CFST_APPLE_APP_PASSWORD`、`CFST_APPLE_TEAM_ID`。

## GHCR 镜像发布

`.github/workflows/container.yml` 使用 GitHub `GITHUB_TOKEN` 登录 GHCR，并发布：

```text
ghcr.io/axuitomo/cfst-gui:<version>
ghcr.io/axuitomo/cfst-gui:v<version>
ghcr.io/axuitomo/cfst-gui:latest
```

该工作流由主 Release workflow 在 GitHub Release 成功后调用，也支持手动触发补发镜像，输入 `version` 默认 `2.3.2`。它会先分别运行 `scripts/build/build-release.sh linux-amd64` 与 `scripts/build/build-release.sh linux-arm64` 生成 Docker context，再用 Docker Buildx 合并发布单一多架构 tag，覆盖 `linux/amd64` 与 `linux/arm64`。版本 tag 是固定引用；预览版本只发布版本 tag，不会更新 `latest`，只有正式版本会更新 `latest`。
