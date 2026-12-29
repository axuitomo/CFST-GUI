# AGENTS.MD

> Scope: Project-level entrypoint for AI coding agents in this repository. Keep it compact; detailed rules live in `docs/dev/agent-*.md` and should be read only when relevant.

## Core Principles

1. Preserve correctness, stability, and backward compatibility across desktop, WebUI, Android, iOS, and config data unless the task explicitly asks for a breaking change and migration path.
2. Prefer KISS / YAGNI. Make the smallest change that solves the real current problem.
3. Reuse shared capabilities before adding local one-off logic. Common behavior should prefer `internal/kernel/appcore`, `internal/kernel/domain/...`, `internal/kernel/infra/...`, `packages/frontend/src/lib`, or another existing shared module.
4. After code changes, decide whether user or developer documentation must also change. Update `README.md` or `docs/` when behavior, commands, config, APIs, builds, or platform support change.
5. Never expose or commit tokens, secrets, private keys, credentials, real user data, or private local paths.
6. **First Principles (第一性原理)**: Reason from fundamental requirements, data invariants, and verified runtime facts instead of copying legacy patterns or unverified assumptions.
7. **Direct Manipulation (直接操纵)**: In UI/UX and workflows, keep real objects and state visible, let users act on them directly with immediate, reversible feedback, and avoid unnecessary indirection, modal detours, or hidden modes.
8. **Occam's Razor (奥卡姆剃刀)**: Among equally correct explanations or designs, choose the one with the fewest concepts, layers, moving parts, and assumptions; do not add complexity without necessity.
9. **Bidirectional Steelmanning (双向钢人论证)**: For genuine trade-offs, competing designs, breaking/migration decisions, or critiques, construct the strongest defensible case (plus key failure risks) for **both** the proposed option and the strongest alternative/status quo before deciding. Do not refute a strawman, and skip debate for straightforward single-path edits.

## Read-On-Demand Index

| Task type | Read first | Trigger |
| --- | --- | --- |
| Architecture, code placement, shared package reuse | [`docs/dev/agent-code-architecture.md`](docs/dev/agent-code-architecture.md) | Before adding modules, moving logic, touching cross-platform behavior, or introducing abstractions |
| Implementation choices and trade-offs | [`docs/dev/agent-decision-method.md`](docs/dev/agent-decision-method.md) | Before non-trivial edits, cross-file changes, config/API changes, or when multiple approaches are plausible |
| Edit workflow, validation, and documentation sync | [`docs/dev/agent-workflow-validation.md`](docs/dev/agent-workflow-validation.md) | Before modifying files and again before final handoff |
| Diagnosing a run, reading logs, adding or changing debug events | [`docs/dev/agent-log-observation.md`](docs/dev/agent-log-observation.md) | When a task fails or returns unexpected results, or when log sinks, events, fields, or log volume change |
| UI design tokens, Vapor primitives, styling consistency | [`docs/dev/ui-design-system.md`](docs/dev/ui-design-system.md) | Before creating or modifying any view/component/CSS under `packages/frontend/src/` |

## Always-On Rules

- Follow existing project style and ownership boundaries; avoid unrelated refactors, generated churn, and broad formatting sweeps.
- Use PowerShell 7 (`pwsh`) from the real Windows drive as the preferred repository environment; fall back to Windows PowerShell only when unavailable or compatibility requires it. Read [`docs/dev/agent-workflow-validation.md`](docs/dev/agent-workflow-validation.md) for command and toolchain details.
- Keep functions focused, names accurate, control flow clear, and core logic testable.
- Configuration schema, startup arguments, API response shapes, bridge fields, and mobile behavior require explicit compatibility handling when changed.
- Ordinary product docs, deployment docs, API docs, and release notes must not trigger edits to this file. Modify `AGENTS.MD` only when agent collaboration rules themselves change.
- After every code edit, run `pnpm check:fast` and fix reported errors before handoff; use `scripts/checks/check.ps1` and `scripts/checks/lint.ps1` (or CI Quality) for broader handoff/architecture validation. If validation cannot be run, state why and list the remaining risk.
- Never assemble structured data, configs, URLs, scripts, or HTML/CSS/JS via manual string concatenation; use typed serializers, dedicated source/template files, or build-time bundling/embedding.
- Never hand-edit generated files or build artifacts; update the source of truth and regenerate them through the project toolchain.
- Core Principles 6–9 are selectively surfaced by the workspace `PreInvocation` hook [`.agents/hooks.json`](.agents/hooks.json) ([`methodology-guard.mjs`](.agents/hooks/methodology-guard.mjs)): it fires only at turn start (`invocationNum === 0`) when a rule's trigger matches, skips trivial/housekeeping prompts, deduplicates by prompt hash, and injects each rule at most once per conversation unless explicitly named again or the trajectory rewinds.

## Priority

1. System, developer, and current user instructions.
2. The nearest applicable project instruction file.
3. This entrypoint.
4. Routed `docs/dev/agent-*.md` details.

When rules appear to conflict, keep safety and compatibility first, then choose the simpler maintainable path that best fits the existing codebase.

## CHANGELOG & Git Commit Rules

- **事实来源**：更新 `CHANGELOG.md` 前严禁仅凭对话记忆总结，必须先执行：`git status`、`git log $(git describe --tags --abbrev=0 2>/dev/null || echo HEAD~10)..HEAD --stat` 以及排除锁文件的 `git diff --stat -- . ':(exclude)*lock*' ':(exclude)*.sum' ':(exclude)dist/*'`。
- **禁止笼统合并**：必须按改动文件/模块逐条核对独立修复点，禁止使用“修复若干已知问题”“优化稳定性”等泛化描述覆盖具体修复内容。
- **增量追加原则**：编辑 `CHANGELOG.md` 仅允许在当前版本或 `Unreleased` 区块中新增条目，严禁删除、重写或覆盖已有历史条目及未发布的旧条目。
- **推送前自检**：执行 `commit` 和 `push` 前，必须运行 `git diff CHANGELOG.md` 确认没有非预期的删行（`-`），并在回复中列出“改动文件 -> 对应日志条目”的映射核对表。
