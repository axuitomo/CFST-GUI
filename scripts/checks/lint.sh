#!/usr/bin/env bash
set -euo pipefail

# shellcheck source=scripts/lib/common.sh
source "$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)/../lib/common.sh"
cfst_require_bash4

cfst_log "Running go vet"
mapfile -t go_packages < <(cfst_go_packages)
(cd "$ROOT_DIR" && go vet "${go_packages[@]}")

if command -v golangci-lint >/dev/null 2>&1; then
  cfst_log "Running golangci-lint (errcheck/staticcheck/ineffassign/unused/revive/goimports)"
  (cd "$ROOT_DIR" && golangci-lint run)
else
  if [[ "${CFST_REQUIRE_GOLANGCI:-0}" == "1" ]]; then
    printf 'golangci-lint is required because CFST_REQUIRE_GOLANGCI=1\n' >&2
    exit 1
  fi
  cfst_warn "golangci-lint not found; skipping Go lint"
fi

if command -v shellcheck >/dev/null 2>&1; then
  cfst_log "Running shellcheck"
  mapfile -t shell_files < <(find "$ROOT_DIR/scripts" -type f -name '*.sh' | sort)
  if ((${#shell_files[@]} > 0)); then
    shellcheck "${shell_files[@]}"
  fi
else
  if [[ "${CFST_REQUIRE_SHELLCHECK:-0}" == "1" ]]; then
    printf 'shellcheck is required because CFST_REQUIRE_SHELLCHECK=1\n' >&2
    exit 1
  fi
  cfst_warn "shellcheck not found; skipping shell lint"
fi

if command -v actionlint >/dev/null 2>&1; then
  cfst_log "Running actionlint (GitHub Actions workflows)"
  (cd "$ROOT_DIR" && actionlint -color)
else
  if [[ "${CFST_REQUIRE_ACTIONLINT:-0}" == "1" ]]; then
    printf 'actionlint is required because CFST_REQUIRE_ACTIONLINT=1\n' >&2
    exit 1
  fi
  cfst_warn "actionlint not found; skipping workflow lint"
fi

if command -v zizmor >/dev/null 2>&1; then
  cfst_log "Running zizmor (GitHub Actions security audit)"
  (cd "$ROOT_DIR" && zizmor .github/)
else
  if [[ "${CFST_REQUIRE_ZIZMOR:-0}" == "1" ]]; then
    printf 'zizmor is required because CFST_REQUIRE_ZIZMOR=1\n' >&2
    exit 1
  fi
  cfst_warn "zizmor not found; skipping GitHub Actions security audit"
fi

cfst_prepare_frontend

cfst_log "Running frontend Oxlint"
(cd "$FRONTEND_DIR" && pnpm run lint)

cfst_log "Running Markdown lint (rumdl)"
(cd "$ROOT_DIR" && pnpm exec rumdl check .)

cfst_log "Running root Oxlint (Playwright config and E2E tests)"
(cd "$ROOT_DIR" && pnpm exec oxlint --deny-warnings playwright.config.ts tests)

cfst_log "Running Android ktfmt, ktlint, and detekt"
android_sdk_home=""
for candidate in "${ANDROID_HOME:-}" "${ANDROID_SDK_ROOT:-}" "$HOME/Library/Android/sdk" "${LOCALAPPDATA:-}/Android/Sdk"; do
  if [[ -n "$candidate" && -d "$candidate" ]]; then
    android_sdk_home="$candidate"
    break
  fi
done
if [[ ! -x "$ROOT_DIR/apps/android/gradlew" && ! -f "$ROOT_DIR/apps/android/gradlew.bat" ]]; then
  cfst_warn "Android Gradle wrapper not found; skipping Android lint"
elif [[ -z "$android_sdk_home" ]]; then
  if [[ "${CFST_REQUIRE_ANDROID_LINT:-0}" == "1" ]]; then
    printf 'Android lint is required because CFST_REQUIRE_ANDROID_LINT=1, but the Android SDK was not found\n' >&2
    exit 1
  fi
  cfst_warn "Android SDK not found; skipping Android lint"
elif [[ ! -f "$ROOT_DIR/apps/android/app/libs/mobileapi.aar" ]]; then
  # Gradle 校验 debug/release 变体时会解析 mobileapi.aar（gomobile bind 产物，不随仓库提交）。
  # 缺少该产物时直接跳过：Android Kotlin 检查由 quality 工作流的专用 Android 任务与 Android 构建负责。
  if [[ "${CFST_REQUIRE_ANDROID_LINT:-0}" == "1" ]]; then
    printf 'Android lint is required because CFST_REQUIRE_ANDROID_LINT=1, but apps/android/app/libs/mobileapi.aar is missing (run scripts/build/build-android-mobile.sh)\n' >&2
    exit 1
  fi
  cfst_warn "mobileapi.aar not found; skipping Android lint (run scripts/build/build-android-mobile.sh first)"
else
  if [[ ! -f "$ROOT_DIR/apps/android/app/src/main/assets/capacitor.config.json" ]]; then
    cfst_log "Generating Capacitor Android plugins"
    cfst_generate_wails_module_if_possible
    (cd "$FRONTEND_DIR" && pnpm run build && pnpm exec cap sync android)
  fi
  (
    cd "$ROOT_DIR/apps/android"
    bash ./gradlew ktfmtCheck ktlintMainSourceSetCheck ktlintTestSourceSetCheck detektDebug detektDebugUnitTest --console=plain
  )
fi

cfst_log "Lint checks completed"
