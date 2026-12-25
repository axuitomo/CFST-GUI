# CFST-GUI Documentation Index

[简体中文](./index.md) | **English**

The README is the quick entry point; this index lists the in-depth documents under `docs/`. The beginner guide is available in English; the remaining documents are currently Chinese-only.

## Index

| Scenario | Document | Notes |
| --- | --- | --- |
| Beginner guide | [Beginner Guide](./guide/beginner-guide.en.md) | Install notes, 4-step quick start, COLO dictionary, sources, Error 1034, parameters, and troubleshooting |
| Project overview | [README](../README.en.md) | Product positioning, run modes, feature summary, minimum requirements, and data files |
| Deployment & build | [Deployment & Build](./guide/deployment.md) | Dev setup, desktop/WebUI/Docker/Android/iOS builds, signing, and releases |
| Config reference (SSOT) | [Configuration Reference](./guide/configuration.md) | Directories, field defaults, legacy aliases, sanitization, and canary ops settings |
| Env vars & secrets | [Docker & Environment Variables](./guide/docker-env.md) | `CFST_WEBUI_*`, `CFST_GUI_PORTABLE_ROOT`, `CFST_VERSION`, signing vars, and Actions secrets |
| Architecture boundaries | [Architecture Constraints](./dev/architecture-constraints.md) | Repo layers, Go/frontend/Android boundaries, cross-platform contracts, and checks |
| Agent architecture rules | [Agent Code Architecture Rules](./dev/agent-code-architecture.md) | L1–L4 one-way dependencies and file placement rules |
| Agent decision method | [Agent Decision Method](./dev/agent-decision-method.md) | Trade-off weights and checks for non-trivial changes |
| Agent workflow & gates | [Agent Workflow & Validation](./dev/agent-workflow-validation.md) | Edit flow, `pnpm gate` / `check:fast` / Vapor / docs checks, and sync rules |
| Target structure | [Repository Structure Target](./dev/repository-structure-target.md) | Responsibility mapping, dependency direction, and incremental migration checklist |
| Cross-platform baseline | [Behavior Baseline](./dev/behavior-baseline.md) | Shared golden coverage, allowed platform differences, and contract update rules |
| Command catalog | [Run, Verify & Release Commands](./dev/commands.md) | Run modes, frontend/Go/Android checks, and release commands |
| Browser regression | [Browser Regression Tests](./dev/browser-tests.md) | Vitest Browser Mode, Playwright E2E, Aria snapshots, and layout assertions |
| Log diagnosis | [Log Observation Rules](./dev/agent-log-observation.md) | Log sinks, event/`reason` vocabulary, drill-down order, and volume limits |
| Reference entry | [Reference Documentation](./reference/README.md) | Navigation to flows, API contracts, file layout/CSV, external interfaces, and code locations |
| Upload pipeline | [Upload Pipeline Design](./integration/upload-design.md) | Three-stage filtering, multi-provider routing/reconciliation, auto push, and notifications |
| Cloudflare integration | [Cloudflare API Token Permissions](./integration/cloudflare-api-token.md) | Least-privilege token, Zone ID, errors, and security boundaries |
| GitHub integration | [GitHub PAT Permissions](./integration/github-pat.md) | Fine-grained PAT least privilege, path templates, and errors |
| Telegram integration | [Telegram Bot Notifications](./integration/telegram-bot.md) | Bot Token, Chat ID, proxy rules, and errors |
| Android architecture | [Android Mobile Architecture](./mobile/android-mobile.md) | Capacitor + gomobile, SAF, online updates, 16KB alignment, and bridge design |
| Android debugging | [Android Debug & Log Reading](./mobile/android-debug.md) | Device debug install, CDP relay, Logcat, and diagnostic bundle capture |
| Release notes | [Release Notes Index](./release-notes/README.md) | All formal release notes (latest: [v2.3.5](./release-notes/v2.3.5.md)) |

## Minimal Startup

```bash
go install github.com/wailsapp/wails/v3/cmd/wails3@v3.2.0
pnpm install
wails3 dev
```

Running without arguments starts the desktop GUI (equivalent to `--gui`). CLI mode and CFST-compatible flags have been removed (passing `--cli` or other flags exits with status code 2; passing only a file path imports it as drag-and-drop). Linux WebUI bundles are built via `bash scripts/build/build-release.sh linux`; see [Deployment & Build](./guide/deployment.md).

## Sources of Truth

These documents are compiled from `apps/desktop/`, `apps/webui/`, `apps/android/`, `apps/ios/`, `internal/adapters/{host,desktop,webui}/`, `internal/kernel/appcore/`, `internal/kernel/domain/`, `internal/kernel/infra/`, `packages/frontend/src/`, `scripts/build/`, `.github/workflows/`, and `mise.toml`.
