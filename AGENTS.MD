# AGENTS.MD

> Scope: Project-level entrypoint for AI coding agents in this repository. Keep it compact; detailed rules live in `docs/dev/agent-*.md` and should be read only when relevant.

## Core Principles

1. Preserve correctness, stability, and backward compatibility across desktop, WebUI, Android, CLI, and config data unless the task explicitly asks for a breaking change and migration path.
2. Prefer KISS / YAGNI. Make the smallest change that solves the real current problem.
3. Reuse shared capabilities before adding local one-off logic. Common behavior should prefer `internal/kernel/appcore`, `internal/kernel/domain/...`, `internal/kernel/infra/...`, `packages/frontend/src/lib`, or another existing shared module.
4. After code changes, decide whether user or developer documentation must also change. Update `README.md` or `docs/` when behavior, commands, config, APIs, builds, or platform support change.
5. Never expose or commit tokens, secrets, private keys, credentials, real user data, or private local paths.

## Read-On-Demand Index

| Task type | Read first | Trigger |
| --- | --- | --- |
| Architecture, code placement, shared package reuse | [`docs/dev/agent-code-architecture.md`](docs/dev/agent-code-architecture.md) | Before adding modules, moving logic, touching cross-platform behavior, or introducing abstractions |
| Implementation choices and trade-offs | [`docs/dev/agent-decision-method.md`](docs/dev/agent-decision-method.md) | Before non-trivial edits, cross-file changes, config/API changes, or when multiple approaches are plausible |
| Edit workflow, validation, and documentation sync | [`docs/dev/agent-workflow-validation.md`](docs/dev/agent-workflow-validation.md) | Before modifying files and again before final handoff |
| Diagnosing a run, reading logs, adding or changing debug events | [`docs/dev/agent-log-observation.md`](docs/dev/agent-log-observation.md) | When a task fails or returns unexpected results, or when log sinks, events, fields, or log volume change |

## Always-On Rules

- Follow existing project style and ownership boundaries; avoid unrelated refactors, generated churn, and broad formatting sweeps.
- Use PowerShell 7 (`pwsh`) from the real Windows drive as the preferred repository environment; fall back to Windows PowerShell only when unavailable or compatibility requires it. Read [`docs/dev/agent-workflow-validation.md`](docs/dev/agent-workflow-validation.md) for command and toolchain details.
- Keep functions focused, names accurate, control flow clear, and core logic testable.
- Configuration schema, CLI arguments, API response shapes, bridge fields, and mobile behavior require explicit compatibility handling when changed.
- Ordinary product docs, deployment docs, API docs, and release notes must not trigger edits to this file. Modify `AGENTS.MD` only when agent collaboration rules themselves change.
- After every code edit, run `pnpm check:fast` and fix reported errors before handoff; use `scripts/checks/check.ps1` and `scripts/checks/lint.ps1` (or CI Quality) for broader handoff/architecture validation. If validation cannot be run, state why and list the remaining risk.
- Never assemble structured data, configs, URLs, scripts, or HTML/CSS/JS via manual string concatenation; use typed serializers, dedicated source/template files, or build-time bundling/embedding.
- Never hand-edit generated files or build artifacts; update the source of truth and regenerate them through the project toolchain.

## Priority

1. System, developer, and current user instructions.
2. The nearest applicable project instruction file.
3. This entrypoint.
4. Routed `docs/dev/agent-*.md` details.

When rules appear to conflict, keep safety and compatibility first, then choose the simpler maintainable path that best fits the existing codebase.
