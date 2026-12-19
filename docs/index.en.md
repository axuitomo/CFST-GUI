# CFST-GUI Documentation Index

[简体中文](./index.md) | **English**

The README is the quick entry point for the project; this index maps the in-depth documentation under `docs/` for finding details on running, deployment, configuration, interfaces, and mobile.

The beginner guides (Beginner Guide, Quick Start, Product Overview) are available in English; the remaining documents are currently Chinese-only.

## Quick Links

| Scenario | Document |
| --- | --- |
| Beginner walkthrough: input sources, COLO and trace parameters, starting a probe, in order | [Beginner Guide](./guide/CFST-GUI入门教程.en.md) |
| First use: export directory, COLO dictionary, input sources, and speed test | [Quick Start](./guide/quick-start.en.md) |
| Quickly learn project capabilities, run modes, and data files | [README](../README.md) |
| Product positioning, release assets, and installation advice for end users | [Product Overview](./guide/介绍产品.en.md) |
| Understand repository layering, code placement, and cross-platform contract constraints | [Architecture Constraints](./dev/architecture-constraints.md) |
| Cross-platform commands, events, configuration, and task behavior baseline | [Behavior Baseline](./dev/behavior-baseline.md) |
| Advance local directory migration by target responsibility | [Repository Structure Target & Migration Route](./dev/repository-structure-target.md) |
| View GUI, validation, and release commands | [Run, Verify & Release Commands](./dev/commands.md) |
| Diagnose a probe task, read logs, add or adjust debug events | [Log Observation Rules](./dev/agent-log-observation.md) |
| Prepare the dev environment and build desktop, WebUI, Android, and releases | [Deployment & Build](./guide/deployment.md) |
| Understand config directories, field defaults, legacy config compatibility, and field sanitization | [Configuration Reference](./guide/configuration.md) |
| Configure least-privilege Cloudflare DNS read/push API Tokens and troubleshoot | [Cloudflare API Token Permissions](./integration/cloudflare-api-token.md) |
| Configure least-privilege fine-grained PAT for GitHub result export and troubleshoot | [GitHub PAT Permissions](./integration/github-pat.md) |
| Configure Telegram Bot upload notifications, Chat ID, and common troubleshooting | [Telegram Bot Notifications](./integration/telegram-bot.md) |
| View WebUI, Docker, Android, and Actions environment variables | [Docker & Environment Variables](./guide/docker-env.md) |
| Understand Android architecture, SAF file access, build outputs, and bridge mechanism | [Android Mobile Architecture](./mobile/android-mobile.md) |
| Install Android debug builds on real devices, debug in Android Studio, and read logs | [Android Debug & Log Reading](./mobile/android-debug.md) |
| Android WebView performance investigation (v2.0.6 bilingual snapshot) | [Android Frontend Performance Investigation](./mobile/performance/android-webview-2.0.6.md) |
| View unified upload filtering and Cloudflare/GitHub result upload design | [Upload Pipeline Design](./integration/upload-design.md) |
| Reference entry: capabilities and flows, API contracts, config structures, external interfaces, and code locations | [Reference Documentation](./reference/README.md) |
| Repository cleanup and periodic audit records | [Maintenance Records](./plan/README.md) |
| View v2.3.1's automation settings redesign, iOS distribution, and cross-platform compatibility fixes | [v2.3.1 Release Notes](./release-notes/v2.3.1.md) |
| View release notes for all historical versions | [Release Notes Index](./release-notes/README.md) |

## Minimal Startup

For desktop development, install Wails and the frontend dependencies first:

```bash
go install github.com/wailsapp/wails/v3/cmd/wails3@v3.2.0-nightly.20261205
pnpm install
wails3 dev
```

Running without arguments enters the desktop GUI by default; `--gui` can also be passed explicitly:

```bash
go run ./apps/desktop
go run ./apps/desktop --gui
```

CLI mode and CFST-compatible arguments have been removed: passing `--cli` or other flags exits with status code 2 and prints a notice when run in a terminal; passing only a file path is treated as drag-and-drop import. On desktop you can drag a file onto the exe; the file is added to the list as a local input source and takes effect after saving the configuration. The Windows release ships a single desktop binary `cfst-gui.exe`, and double-clicking does not open a console window.

The Linux WebUI bundle is produced by the unified release script and can be used with Docker Compose or run locally directly:

```bash
bash scripts/build/build-release.sh linux
bash scripts/build/build-release.sh linux-amd64
bash scripts/build/build-release.sh linux-arm64
```

## Documentation Map

`docs/guide/CFST-GUI入门教程.md` walks through first-time use in the order of adding input sources, processing COLO and setting up trace, and starting a probe.

`docs/guide/quick-start.md` explains how to set the export directory, process the COLO dictionary, configure input sources, and start a probe for first-time use.

`docs/dev/commands.md` explains run-mode determination, frontend toolchain verification commands, Go test commands, Android checks, and release build entry points.

`docs/dev/architecture-constraints.md` explains repository layering, Go/frontend/Android code placement, cross-platform contracts, and validation entry constraints.

`docs/dev/repository-structure-target.md` defines responsibility-based placement for new changes, triggers for local migration, dependency direction, and the migration verification checklist; it does not require bulk renaming right away.

`docs/dev/agent-log-observation.md` explains when `cfip-log.txt`, `error-log.txt`, and `bridge-debug.log` are written and rotated, the event and `reason` vocabulary, drill-down order, symptom-to-field mapping, log size limits, and the rules that must be followed when adding debug events.

`docs/dev/behavior-baseline.md` explains shared golden coverage, allowed platform differences, and the rules for updating cross-platform contracts.

`docs/guide/deployment.md` explains the local dev environment, desktop builds, Android Debug/Release, Docker Compose / local runs for Linux WebUI, upgrades, backup, rollback, GitHub Release, and GHCR image publishing.

`docs/guide/configuration.md` explains `storage.json`, `desktop-config.json`, `mobile-config.json`, `source-profiles.json`, `cfip-log.txt`, key configuration fields, defaults, legacy config compatibility, and field sanitization timing.

`docs/integration/cloudflare-api-token.md` explains the least privileges required for Cloudflare DNS read/push API Tokens, how to get the Zone ID, where to fill it in the app, common errors, and security boundaries.

`docs/integration/github-pat.md` explains the least privileges required for a fine-grained PAT for GitHub result export, where to fill it in the app, common errors, and maintainer release permission boundaries.

`docs/integration/telegram-bot.md` explains the Telegram Bot Token, personal/group/channel Chat ID, upload conclusion and Top N notification target configuration, test notifications, and common errors.

`docs/guide/docker-env.md` lists `CFST_WEBUI_*`, `CFST_GUI_PORTABLE_ROOT`, `CFST_VERSION`, Android toolchain/signing variables, and GitHub Actions Secrets.

`docs/mobile/android-mobile.md` explains the Android Capacitor + gomobile architecture, SAF file selection, APK build outputs, online updates, and mobile bridge considerations.

`docs/mobile/performance/android-webview-2.0.6.md` records the v2.0.6 Android WebView performance investigation (English), with the Chinese version at `android-webview-2.0.6.zh-CN.md`.

`docs/dev/bridge-trace-ddd-design.md` explains the diagnostic metadata, deduplication, and persistence boundaries of bridge trace instrumentation.

`docs/dev/refactor-plan.md` is the current "de-stringification, small files, second-level validation" refactor plan; §3.6 is directly referenced by the pre-commit and no-string-code guards.

`docs/plan/README.md` is the maintenance record index, archiving repository cleanup and periodic audits by year and month.

`docs/integration/upload-design.md` explains the current unified upload filtering, Cloudflare/GitHub target Top N, post-probe auto push, and compatibility fields.

`docs/reference/README.md` is the reference entry point; it explains the document boundaries and key entry files and routes by topic to five focused documents: `capabilities-and-flows.md` (capabilities and flows), `api-contracts.md` (backend commands, WebUI API, Bridge, and events), `configuration-and-data.md` (configuration and data structures), `external-interfaces.md` (external interfaces and I/O), and `limits-and-code-location.md` (known limits and code locations).

`docs/release-notes/v2.3.1.md` explains the improvements in this version for the automation settings redesign and 3-tier canary scheduling fixes, iOS/Android native experience and distribution compatibility, cross-platform compatibility fixes, and unified minimum system requirement declarations.

`docs/release-notes/README.md` is the release notes index, listing change summaries for every historical version from newest to oldest; see each version file for full content.

## Sources of Truth

These documents are compiled from the current source code; the main sources include `apps/desktop/`, `apps/webui/`, `internal/adapters/{host,desktop,webui}/`, `internal/kernel/appcore/`, `internal/kernel/domain/probe/probecore/`, `packages/frontend/src/lib/bridge.ts`, `packages/frontend/src/lib/adapters/`, `apps/android/bridge/mobileapi/`, `apps/android/app/src/main/java/io/github/axuitomo/cfstgui/CfstPlugin.kt`, `scripts/build/build-release.sh`, `scripts/build/build-android-mobile.sh`, `.github/workflows/release.yml`, `.github/workflows/container.yml`, `apps/android/app/build.gradle`, and `packages/frontend/package.json`.
