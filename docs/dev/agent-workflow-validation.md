# Agent Workflow and Validation

Read this document before editing files and again before final handoff. For the complete command catalog (Android builds, Release targets, audit flags, toolchain versions), see [`commands.md`](commands.md).

## Repository Environment

- Prefer PowerShell 7 (`pwsh`) for editing, navigation, `rg`/`fd`, Go, `pnpm`, Wails, tests, validation, and nested PowerShell processes. Fall back to Windows PowerShell (`powershell.exe`) only when `pwsh` is unavailable or compatibility requires it.
- Run commands from the real Windows drive working directory using explicit Windows paths; do not rely on WSL paths, UNC translations, or an installed WSL distribution.
- Prefer native PowerShell cmdlets and Windows-native toolchains for packaging, signing, WebView2, SignTool, and package-manager work.
- Do not use WSL or Bash for ordinary work; use Bash only for a targeted Bash-only script or release flow with no PowerShell-native equivalent.
- Line endings are LF repository-wide (`.gitattributes` pins `* text=auto eol=lf` and `.editorconfig` sets `end_of_line = lf`). If a local `core.autocrlf=true` checkout causes formatting checks to flag hundreds of untouched files, do **not** run `oxfmt --write` or `gofmt -w` over the tree; refresh the index with `git add --renormalize .` and re-check `git status`.

## Modification Flow

1. Read the relevant code, tests, and documentation before naming the edit.
2. Apply [`agent-decision-method.md`](agent-decision-method.md) for non-trivial work; prefer shared packages when behavior is reusable.
3. Make the smallest necessary change and avoid unrelated refactors.
4. Add or update tests when behavior changes or risk warrants it.
5. Decide whether documentation must be updated and keep it in sync.
6. Review the final diff for secrets, unrelated formatting, generated files, and accidental churn.

## Validation Gates

Run the narrowest useful automatic validation, then broaden for handoff when scope warrants it:

- **Pure invariant gate (decoupled from tests & formatting)**: `pnpm gate` (`scripts/run-script.mjs` dispatches to `scripts/checks/gate.ps1` on Windows and its bash twin `scripts/checks/gate.sh` on macOS/Linux; pass `-All` / `--all` for whole-tree). Runs only deterministic, zero-network core invariants in parallel:
  - Go shared-core dependency boundary + `go vet` on affected packages.
  - Frontend `oxlint`, `tsc --runExternalCode --noEmit` (`@vue/content-mapper`), `vapor-mode.mjs`, and `frontend-boundary`.
  - Cross-stack static invariants (`no-string-code.mjs`, `dns-provider-kinds.mjs`) and shell syntax/lint on changed `scripts/*.sh`.
  - Excludes unit tests, formatting sweeps, Vite bundling, and external network audits.
- **Fast loop (default after every code edit)**: `pnpm check:fast` (`scripts/run-script.mjs` dispatches to `scripts/checks/fast.ps1` on Windows and its bash twin `scripts/checks/fast.sh` on macOS/Linux; supports `-GateOnly` / `-TestsOnly`):
  - Runs the restrained invariants plus affected-only unit tests: Go `-short` tests on changed packages and `vitest related` on changed frontend files (falling back to full `vitest run` on clean trees or shared config edits).
  - Checks `oxfmt --check` only on changed frontend files instead of blocking unrelated Go/Android edits.
- **Full handoff & CI gates**:
  - `pnpm check:tests` (`scripts/run-script.mjs` dispatches to `scripts/checks/check.ps1 -TestsOnly` on Windows and `scripts/checks/check.sh --tests-only` on macOS/Linux) runs full test suites (`go test`, adapter tests, `vitest`, `test:worker`) without re-running gates or bundling; `scripts/checks/check.ps1` runs invariants + tests + single-pass `pnpm build` (avoiding duplicate `tsc`); `scripts/checks/lint.ps1` runs full static lints.
  - `scripts/checks/ci-local.ps1` (Windows) / `scripts/checks/ci-local.sh` (Linux) combine format, lint, check, and generated-artifact verification (`verify-generated`, reusing the build from `check` without rebuilding twice). Dependency/vulnerability audits (`scripts/dev/audit`) are decoupled into opt-in (`-IncludeAudit` / `--with-audit`) and the scheduled `.github/workflows/security-audit.yml` workflow so external network registries never block PRs or releases.
  - **Single CI gate definition**: `.github/actions/quality-gate/action.yml` (toolchains + `doctor.sh --strict` + `ci-local.sh`) is shared by both `Quality` and `Release` workflows so tag pushes never run untested checks. Modify gate steps, tool versions, or `CFST_REQUIRE_*` overrides only there—never patch them in individual workflow callers.
- **Go core & adapters**:
  - Use filtered package enumeration rather than bare `go test ./...` so `packages/frontend/node_modules` is excluded:
    `$goPackages = @(go list ./... | Where-Object { $_ -notmatch '/packages/frontend/node_modules(?:/|$)' }); go test $goPackages`
  - WebUI or `internal/adapters/{host,desktop,webui}` changes: also run `go test ./internal/adapters/...` and verify `./apps/desktop` and `./apps/webui` build cleanly.
  - Concurrency-dense packages (`internal/kernel/domain/probe/task`, `internal/kernel/appcore`, `internal/kernel/domain/probe/probecore`, `internal/adapters/...`): run affected packages with `-race` locally before handing off worker-pool, event-stream, or task-runtime changes.
- **Frontend & Vapor invariants**:
  - Every own SFC uses `<script setup vapor lang="ts">`; `packages/frontend/vite.config.ts` keeps `features.vapor: true` with the bare `vue` entry (Vue `>= 3.6.0-rc.13`, pinned in `packages/frontend/package.json`), and icons compile to native Vapor components via `unplugin-icons` (`compiler: "vue-vapor"`, `@iconify-json/ph`) so `packages/frontend/src/main.ts` stays pure Vapor without `vaporInteropPlugin`. Vapor forbids string-form `<component :is="...">`, `h()`, and JSX—use imported component objects and templates. Tailwind v4 runs solely via `@tailwindcss/vite` (no PostCSS/autoprefixer setup). Enforced by `pnpm check:vapor` (`scripts/checks/vapor-mode.mjs`).
  - After frontend changes, verify `pnpm typecheck`, `pnpm lint`, `pnpm build`, and `pnpm exec playwright test tests/webui-smoke.spec.ts --project=chromium` (plus Firefox/WebKit when installed) when UI/runtime behavior is touched.
- **UI layout & Aria regression**:
  - `pnpm test:layout` (`@layout` tests in `tests/ui-regression.spec.ts`) asserts font-independent geometry (no horizontal overflow, non-zero visible control sizes, content height, theme surface luminance direction, view-specific visible control) plus `tests/__aria__/` semantic snapshots.
  - Whole-page pixel baselines are intentionally retired (Windows font glyph differences across environments overlap real UI diff sizes); do **not** commit PNG baselines. After intentional semantic structure changes, update Aria snapshots with `pnpm exec playwright test tests/ui-regression.spec.ts --project=chromium --grep-invert @layout --update-snapshots` and review the diff.
- **No-string-code invariant**:
  - HTML/CSS/JS/config files must be real source files or templates assembled by tooling (`go:embed`, Vite, `sed`/templates), never manual string assembly.
  - Enforced across `packages/frontend/src`, non-test `*.go`, and `scripts/build/*.sh` by `pnpm check:stringcode` (`scripts/checks/no-string-code.mjs`, which holds the exact scanner rules and registered exemptions).
- **DNS provider & dependency notices**:
  - Adding or renaming a DNS provider kind requires updating Go constants, frontend union type, and frontend registry together (`pnpm check:kinds`).
  - Changing dependencies requires running `pnpm build` followed by `pnpm check:notices` to ensure `THIRD-PARTY-NOTICES.md` stays in sync.
- **Android / build scripts**:
  - For Android native/bridge changes, run the Gradle unit/lint checks and `bash scripts/checks/android-doctor.sh` as detailed in [`commands.md`](commands.md).
  - For build or release scripts, run the smallest affected script target, or explain why a full run was not possible.
- **Documentation-only changes**:
  - Run `pnpm lint:md` (`rumdl`) and `node scripts/checks/docs-check.mjs` (cross-platform; `bash scripts/checks/docs-check.sh` wraps it on POSIX shells).

If validation fails or cannot run, record what was attempted, the exact failure or blocker, and the remaining risk.

## Performance Baselines and PGO

Claim performance wins only with the stage-0 benchmarks, quoting `B/op` and `allocs/op` rather than wall clock (`ns/op` swings ±50% under machine load; run with `-count=5` and compare minimums):

- `go test ./internal/kernel/domain/sourceparse/ -bench ParseFlatIPs -benchmem`
- `go test ./internal/kernel/domain/probe/probecore/ -bench . -benchmem`

PGO is opt-in via `default.pgo` at the repo root (`go build` uses it automatically when present; deleting it reverts). Generate it with `task pgo`, which runs `./apps/desktop` with `CFST_CPU_PROFILE` (`internal/adapters/host`): complete one full probe in the GUI, then close it (synthetic benchmark profiles miss the network hot path).

## Documentation Sync

After code changes, actively decide whether docs need updates when changes affect:

- Runtime commands, build commands, or environment variables.
- Config fields, defaults, migration compatibility, or storage paths.
- GUI, WebUI, or Android user-visible behavior.
- APIs, events, bridge contracts, import/export behavior, DNS, WebDAV, or GitHub export behavior.
- Release artifacts, update manifests, or supported platforms.

Purely internal refactors with unchanged behavior, commands, config, and interfaces may skip product doc updates—state why.

## `AGENTS.MD` Change Boundary

Do not edit `AGENTS.MD` for ordinary product, deployment, API, or release-note updates. Edit `AGENTS.MD` only when repository collaboration rules, agent behavior, or maintenance conventions themselves change.
