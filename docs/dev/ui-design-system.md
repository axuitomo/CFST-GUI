# UI Design System (Single Source of Truth)

Read this document before adding or modifying any UI under `packages/frontend/src/views/` or `packages/frontend/src/components/`.

All four platforms (Desktop Wails, WebUI, Android Capacitor, iOS Capacitor) share the same Vue 3.6 **Vapor Mode** frontend and Tailwind CSS v4 (`@tailwindcss/vite`).

## 1. Visual Language

- **Aesthetic**: Restrained tool console — crisp hairline borders, low-noise card elevation (`--shadow-card`), tabular numbers (`tabular-nums`) for metrics/ports/speeds/rates, and clear `:focus-visible` outlines.
- **Brand color**: Indigo (`--primary` / `text-primary` / `bg-primary`) is the single global accent for navigation, primary CTAs, active tabs, segmented switches, and progress indicators.
- **Cloudflare accent**: `--cf-accent` (`text-cf` / `bg-cf` / `UiButton variant="cf"`) is reserved strictly for explicit Cloudflare-branded actions.
- **Geometry**: Cards use `rounded-card` (`12px` / `0.75rem`); controls (buttons, inputs, selects, chips, segmented controls) use `rounded-control` (`8px` / `0.5rem`); status badges, switches, and dots use `rounded-full`.
- **Dual density**: Responsive sizing lives inside the shared base classes (`styles.css`): comfortable touch targets on `<64rem` (mobile/tablet), compact spacing on `>=64rem` (desktop). Keep the iOS WKWebView `16px` input anti-zoom rule and safe-area insets intact.

## 2. Semantic Tokens (`packages/frontend/src/styles.css`)

Use semantic Tailwind utilities (`@theme inline`) or CSS custom properties instead of raw `bg-white`, `text-slate-*`, `border-slate-*`, `#hex`, or static inline color styles. Both light and dark modes resolve automatically with zero `!important`.

| Role | Tailwind Utility | CSS Variable |
| --- | --- | --- |
| Card / panel surface | `bg-surface` | `--app-panel-bg` |
| Elevated overlay surface | `bg-surface-elevated` | `--app-elevated-bg` |
| Soft nested surface | `bg-surface-soft` | `--app-soft-bg` |
| Muted pill / track surface | `bg-surface-muted` | `--app-muted-bg` |
| Hover surface | `bg-surface-hover` | `--hover-bg` |
| Primary text | `text-ink` | `--text-primary` |
| Secondary text | `text-ink-secondary` | `--text-secondary` |
| Muted / label text | `text-ink-muted` | `--text-muted` |
| Faint / placeholder text | `text-ink-faint` | `--text-faint` |
| Default border | `border-line` | `--border-default` |
| Subtle divider | `border-line-subtle` | `--border-subtle` |
| Strong border | `border-line-strong` | `--border-strong` |
| Success / Warning / Danger / Info text | `text-success`, `text-warning`, `text-danger`, `text-info` | `--success-text`, `--warning-text`, `--danger-text`, `--info-text` |
| Tone surfaces & borders | `bg-{tone}-surface`, `border-{tone}-line` | `--{tone}-bg`, `--{tone}-border` |
| Radii | `rounded-card`, `rounded-control` | `--radius-card` (`12px`), `--radius-control` (`8px`) |

## 3. Shared Vapor Primitives (`packages/frontend/src/components/ui/`)

Always reuse these native `<script setup vapor lang="ts">` primitives before writing custom control markup:

| Component | Key Props | Replaces |
| --- | --- | --- |
| `UiButton.vue` | `variant` (`primary\|secondary\|ghost\|success\|warning\|danger\|cf`), `size` (`sm\|md\|lg`), `block`, `type`, `disabled` | Raw `<button class="ui-button ...">`, `.console-btn` |
| `UiCard.vue` | `as` (`div\|section\|article`), `tone` (`default\|subtle\|success\|warning\|danger\|info`), `padding` (`none\|sm\|md`) | Ad-hoc `rounded-2xl border bg-white` / `bg-amber-50` cards |
| `UiBadge.vue` | `tone` (`neutral\|info\|success\|warning\|danger`), `dot`, `pulse` | Custom status pills and inline-styled status dots |
| `UiInput.vue` | `modelValue`, `type`, `unit`, `size` (`sm\|md`), `invalid`, `tabular`, `min/max/step`, `ariaLabel` | Raw `<input class="ui-field">` and `.ui-input-unit` wrappers |
| `UiChip.vue` | `active`, `pressed`, `size` (`sm\|md`), `disabled` | `.probe-chip`, ad-hoc preset/filter pills |
| `UiSegmented.vue` | `modelValue`, `options` (`{ value, label, disabled? }[]`), `size` (`sm\|md`), `block`, `ariaLabel` | `.console-seg-group` / `.console-seg-btn` |
| `UiSwitch.vue` | `modelValue`, `disabled`, `ariaLabel`, `id` | Hand-rolled toggle switches |
| `UiEmptyState.vue` | `title`, `description`, `compact`, `#actions` slot | Scattered centered gray empty text |

Existing shared overlays & domain widgets remain in `components/ui/` and should be reused as-is: `AppDialog.vue`, `UiPopover.vue`, `ToastStack.vue`, `DesktopSelectPopover.vue`, `AndroidSelectSheet.vue`, `RegionTokenInput.vue`, `RegionPresetChips.vue`, `SaveStatus.vue`, `TaskProcessView.vue`.

Shared CSS-only patterns in `styles.css`: `.ui-tags` / `.ui-tag` / `.ui-tag-input`, `.ui-progress-track` / `.ui-progress-fill`, `.ui-collapse`, `.ui-reveal-*`.

## 4. Rules & Automated Guard (`pnpm check:ui`)

`scripts/checks/ui-consistency.mjs` runs inside `pnpm gate` and `pnpm check:fast`.

- **Banned in all new files and migrated/strict files** (ceiling = `0`):
  - `!important` in CSS
  - Hardcoded hex colors (`#rgb` / `#rrggbb` / `#rrggbbaa`)
  - Raw palette utility classes (`bg-white`, `bg-slate-*`, `text-slate-*`, `border-slate-*`, `bg-gray-*`, `bg-zinc-*`, `bg-[#...]`)
  - Legacy console dialect (`--console-*`, `console-btn`, `console-seg-*`)
  - Legacy probe chip/tag classes (`probe-chip`, `probe-tags`)
  - Static inline color styles (`style="color: ..."`, `style="background-color: ..."`)
  - Unaligned radii (`rounded-2xl`, `rounded-xl` — use `rounded-card` / `rounded-control`)
  - Arbitrary CSS-var utilities (`[var(--...)]` — use semantic `@theme inline` utilities like `bg-surface`, `text-ink`, `border-line`, `bg-input`, `border-input-line`, `bg-code`)
  - Hand-rolled switches (`bg-toggle-off`) and ad-hoc pill-toggle groups (use `<UiSwitch>` / `<UiSegmented>`)
  - Raw primitive classes (`.ui-button*`, `.ui-pill*`, `.ui-chip*`, `.ui-card*`, `.ui-input-unit`) in non-primitive Vue `<template>` blocks (use `<UiButton>`, `<UiBadge>`, `<UiChip>`, `<UiCard>`, `<UiInput>`)
- **Legacy ratchet**: Unmigrated files have per-file ceilings in `scripts/checks/ui-consistency-baseline.json`. Counts may only go **down**. After migrating a file, add it to `STRICT_PATTERNS` in `scripts/checks/ui-consistency.mjs` and run `node scripts/checks/ui-consistency.mjs --update-baseline`.
- **Vapor invariant**: Every SFC must keep `<script setup vapor lang="ts">` (`pnpm check:vapor`). Do not install VDOM-heavy component libraries.

## 5. Migration Status

All production Vue/CSS files under `packages/frontend/src/` (excluding `animation-preview/` and test files) are now strictly enforced at **0 violations** by `pnpm check:ui`.

| View / Area | Status | Notes |
| --- | --- | --- |
| `styles.css` + `components/ui/*` + `components/layout/*` + `directoryPicker.css` | **Migrated (strict, 0 violations)** | Removed legacy Tailwind `!important` compat block (~500 lines) and hex selectors |
| `DashboardView.vue` + `components/dashboard/*` | **Migrated (strict, 0 violations)** | Pilot template (`console-theme.css`: 583 → 257 lines, 0 `!important`, 0 hex) |
| `DnsView.vue` + `components/dns/*` + `DnsSelfTestPanel.vue` | **Migrated (strict, 0 violations)** | Generic DNS actions unified to `UiButton variant="primary"` |
| `ResultsView.vue` + `components/results/*` + `Result*.vue` | **Migrated (strict, 0 violations)** | Semantic surface/ink/line/tone tokens |
| `SourcesView.vue` + `components/ui/Source*.vue` | **Migrated (strict, 0 violations)** | `SourceGroupControls.vue` migrated to `UiSegmented` / `UiButton` |
| `SettingsView.vue` + `components/settings/*` | **Migrated (strict, 0 violations)** | Deleted `settings-theme.css`; removed `.probe-chip` / `.probe-tags` / `zinc-*`; unified 9 switches & 10 pill toggles to `UiSwitch` / `UiSegmented` |

Note: `packages/frontend/src/animation-preview/` is a standalone animation showcase page excluded from production UI enforcement. All raw `.ui-button` / `.ui-pill` / `.ui-chip` / `.ui-card` / `.ui-input-unit` usages in non-`Ui*` production SFC templates have been converted to `<Ui*>` tags and are enforced by `pnpm check:ui` (only `ResultsView.vue` retains the script-side `querySelector("article.ui-card")` hook, and `settings-layout.css` retains `.settings-summary .ui-pill` overrides targeting `<UiBadge>`).

## 6. Prompt Template for Driving Future UI Migrations

Use this short prompt when asking an AI agent to migrate the next page or build a new UI feature:

```text
遵循 docs/dev/ui-design-system.md，把 <目标视图/组件> 迁移到统一设计系统：
1. 仅使用 semantic token（bg-surface / text-ink / border-line / rounded-card / rounded-control）和 components/ui/Ui*.vue 原语；
2. 禁止新增 !important、#hex、bg-white / *-slate-*、静态 inline color 或 legacy console/probe class；
3. 保持 Vapor 模式、双端响应式密度与现有 aria/test 契约不变；
4. 迁完后把文件加入 scripts/checks/ui-consistency.mjs 的 STRICT_PATTERNS，跑 --update-baseline 和 pnpm check:fast / pnpm check:ui。
```
