# Agent Code Architecture Rules

Read this document before changing architecture, adding files, choosing where code belongs, or touching behavior shared by desktop, WebUI, Android, or config compatibility.

- Full boundary rules: [`architecture-constraints.md`](architecture-constraints.md)
- Target structure and progressive migration roadmap: [`repository-structure-target.md`](repository-structure-target.md)

## Required Boundary Check

- Keep app entrypoints (`apps/desktop/`, `apps/webui/`, `apps/installer/`) as thin entry/resource adapters; shared embedded asset packages live in `build/` (`package buildassets`) and `packages/frontend/assets.go` (`package frontendassets`). Do not add new root Go packages unless a public module boundary is explicitly intended.
- Put cross-platform business behavior in `internal/kernel/appcore` (or its subpackages) or a focused `internal/kernel/domain/...` package before wiring it through `internal/adapters/{host,desktop,webui}` or `apps/android/bridge/mobileapi`.
- Keep CFST probe stage/config workflow in `internal/kernel/domain/probe/probecore` and the instantiated probe execution engine in `internal/kernel/domain/probe/task`; keep internal technical primitives in `internal/kernel/infra/...`. All `internal/kernel/**` packages are internal implementation details, not public APIs.
- Keep frontend pages (`packages/frontend/src/views`) as orchestration; shared UI-independent logic belongs in `packages/frontend/src/lib/` (facade `bridge.ts`, pure contracts/codecs `bridge/*`, platform-agnostic RPC clients `client/*`, domain helpers including `i18n/`) or `packages/frontend/src/composables`, and platform-specific runtime/channel implementations live solely in `packages/frontend/src/lib/adapters/`.
- Treat config schema, bridge fields, API shapes, event payloads, storage paths, release assets, and update manifests as compatibility contracts.

## Go Layered Dependencies

Go dependencies follow a strict one-way hierarchy: `L4 Platform Shells -> L3 Application Orchestration -> L2 Domain Capabilities -> L1 Infrastructure`. Reverse imports are forbidden.

| Layer | Directories |
| --- | --- |
| L4 Platform shells / transport adapters | `apps/desktop`, `apps/webui`, `apps/installer`, `internal/adapters/{host,desktop,webui}`, `apps/android/bridge/{mobileapi,sqlitegate}` |
| L3 Application orchestration | `internal/kernel/appcore` (including its subpackages) |
| L2 Domain capabilities | `internal/kernel/domain/**` (`archivecore`, `config`, `dns/*`, `github/*`, `probe/*`, `sourceparse`, `updatecore`) |
| L1 Infrastructure | `internal/kernel/infra/**` (`fileio`, `httpcfg`, `httpclient`, `i18n`, `jsoncompat`, `runtimecleanup`, `sqliteprobe`, `utils`) |

- Every new Go package must belong to a layer: `internal/kernel/infra/**` (L1) and `internal/kernel/domain/**` (L2) are covered automatically by directory-prefix globs in `.golangci.yml`. Adding a non-`kernel/` package under `internal/` (outside `adapters` and `contracttest`) fails `internal/kernel/appcore/dependency_boundary_test.go`; new L4 shell packages must also be registered in `.golangci.yml` `depguard` rules.
- Go layered dependencies are enforced by `.golangci.yml` (`depguard`). Never bypass a violation by removing rules or adding `//nolint:depguard`; each `deny` entry's `desc` specifies the fix (sink shared types downward, inject interfaces/callbacks, or orchestrate from a higher layer).
- Platform entrypoints (`apps/desktop/**`, `apps/webui/**`, `apps/installer/**`) and `apps/android/bridge/sqlitegate/**` have dedicated `depguard` rules, backed by the repo-wide `mobileapi-isolation` rule (`**/*.go`, because `depguard` requires a `**/` prefix) so nothing outside `apps/android/bridge/mobileapi/**` can import `mobileapi`.
- `internal/contracttest` is the cross-platform contract test support package; it currently contains only `_test.go` files and must drive both desktop and Android bridges, so `.golangci.yml` excludes it from `depguard`. If non-test code is ever added there, register its layer and remove the exemption.

## Decision Bias

Prefer the smallest maintainable change that preserves existing desktop, WebUI, Android, and config behavior. Reuse established shared packages instead of copying rules into platform adapters or UI components.

## Validation

Run targeted validation from the repository root in PowerShell (`pwsh`):

- Fast loop (includes `appcore` dependency boundary tests, `frontend-boundary`, `vapor-mode`, `no-string-code`, `dns-provider-kinds`, and `oxfmt`): `pnpm check:fast`
- Go architectural boundary enforcement (`depguard` + static analysis): `golangci-lint run` or `& .\scripts\checks\lint.ps1`
- Frontend boundary & acyclic layer check: `& .\scripts\checks\frontend-boundary.ps1`
- Full Go + frontend tests/build (only when broader scope warrants it):

```powershell
$goPackages = @(go list ./... | Where-Object { $_ -notmatch '/packages/frontend/node_modules(?:/|$)' })
go test $goPackages
pnpm typecheck
pnpm build
```

For documentation-only changes, run `pnpm lint:md` and `node scripts/checks/docs-check.mjs` (or `bash scripts/checks/docs-check.sh` on POSIX shells).
