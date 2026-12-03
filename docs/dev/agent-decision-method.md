# Agent Decision Method

Read this document before non-trivial implementation work, cross-file changes, config/API changes, or whenever multiple approaches are plausible. Skip formal option comparison for straightforward single-path fixes.

## Decision Priorities

When multiple implementations are plausible, compare the main options concisely against these weighted criteria (use weights to resolve trade-offs and break ties, not as mandatory arithmetic on every edit):

| Criterion | Weight | Question |
| --- | ---: | --- |
| Correctness and compatibility | 30 | Does it preserve current behavior and handle old configs, old platforms, and invalid input? |
| Shared reuse | 20 | Does it reuse shared packages (`internal/kernel/**`, `packages/frontend/src/lib/**`) and prevent cross-platform drift? |
| Simplicity | 15 | Does it solve the real problem with few concepts and little over-design? |
| Maintainability | 15 | Can future maintainers understand, locate, and modify it cleanly? |
| Testing and validation | 10 | Can it be verified with existing gates (`check:fast`, `contracttest`, unit/E2E tests)? |
| Documentation sync | 10 | Are user-visible or developer-facing docs updated where needed? |

Default to the option that best satisfies the higher-weight criteria. If a lower-scoring option is chosen (e.g., temporary local isolation), state why and how the compatibility or duplication risk is bounded.

## Shared Reuse Bias

If a task involves cross-platform, cross-module, or reusable business rules, prefer the shared-package option (`internal/kernel/appcore`, `internal/kernel/domain/...`, or `packages/frontend/src/lib/...`). Choose a local implementation only when sharing would clearly distort package boundaries, hurt performance, or couple unrelated lifecycles.

## Option Comparison Template

```markdown
Option A: reuse or extend a shared package
Pros: reduces duplication; keeps desktop/WebUI/Android behavior consistent; centralizes tests.
Cons: may require package-boundary adjustment; touches more files up front.
Conclusion: preferred unless package boundaries would be blurred.

Option B: implement locally in the current module
Pros: smaller immediate diff; narrow blast radius.
Cons: risks duplicating rules or causing desktop/WebUI/Android divergence.
Conclusion: use only for genuinely one-off, platform-local behavior.
```

## Socratic Checks

Use these checks before and after coding:

1. Is this solving a real current problem, or over-designing for a hypothetical case?
2. What is the smallest viable change that stays clean?
3. Does an existing shared package already provide this capability or contract?
4. Will this affect desktop, WebUI, Android, old config snapshots, or `internal/contracttest` baselines?
5. If this touches a cross-layer contract (such as DNS providers, schemas, or events), are all checked sources kept in sync (e.g., `pnpm check:kinds`, `pnpm check:vapor`, `pnpm check:stringcode`)?
6. Are there failure paths, old data formats, or edge cases that break the approach?
7. Do user docs, developer docs, or release notes need to change?
