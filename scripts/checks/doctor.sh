#!/usr/bin/env bash
set -euo pipefail

# shellcheck source=scripts/lib/common.sh
source "$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)/../lib/common.sh"

strict=0
android=0

usage() {
  cat <<'EOF'
usage: scripts/checks/doctor.sh [--strict] [--android]

Checks the local development toolchain without modifying files.

Options:
  --strict   Treat optional toolchain gaps as failures.
  --android  Include Android-specific tools and paths.
EOF
}

while (($# > 0)); do
  case "$1" in
    --strict)
      strict=1
      ;;
    --android)
      android=1
      ;;
    -h|--help)
      usage
      exit 0
      ;;
    *)
      printf 'unknown option: %s\n' "$1" >&2
      usage >&2
      exit 2
      ;;
  esac
  shift
done

required_missing=0
optional_missing=0

check_cmd() {
  local label="$1"
  local cmd="$2"
  local required="${3:-1}"
  local version_cmd="${4:-}"

  if command -v "$cmd" >/dev/null 2>&1; then
    if [[ -n "$version_cmd" ]]; then
      printf 'ok      %-18s %s\n' "$label" "$(eval "$version_cmd" 2>/dev/null | head -n 1)"
    else
      printf 'ok      %-18s %s\n' "$label" "$(command -v "$cmd")"
    fi
    return
  fi

  if [[ "$required" == "1" ]]; then
    printf 'missing %-18s required command: %s\n' "$label" "$cmd"
    required_missing=$((required_missing + 1))
  else
    printf 'missing %-18s optional command: %s\n' "$label" "$cmd"
    optional_missing=$((optional_missing + 1))
  fi
}

check_path() {
  local label="$1"
  local path="$2"
  local required="${3:-1}"

  if [[ -e "$path" ]]; then
    printf 'ok      %-18s %s\n' "$label" "$path"
    return
  fi

  if [[ "$required" == "1" ]]; then
    printf 'missing %-18s required path: %s\n' "$label" "$path"
    required_missing=$((required_missing + 1))
  else
    printf 'missing %-18s optional path: %s\n' "$label" "$path"
    optional_missing=$((optional_missing + 1))
  fi
}

cfst_log "Checking core toolchain"
check_cmd "git" git 1 "git --version"
check_cmd "go" go 1 "go version"
go_version="$(go version 2>/dev/null | awk '{print $3}')"
if [[ "$go_version" != "go1.27.4" ]]; then
  printf 'mismatch %-18s required Go 1.27.4, found %s\n' "go" "${go_version:-unknown}" >&2
  required_missing=$((required_missing + 1))
fi
node_version="$(node --version 2>/dev/null)"
if [[ "$node_version" != "v26.12.1" ]]; then
  printf 'mismatch %-18s required Node.js 26.12.1, found %s\n' "node" "${node_version:-unknown}" >&2
  required_missing=$((required_missing + 1))
fi
check_cmd "node" node 1 "node --version"
check_cmd "pnpm" pnpm 1 "pnpm --version"
pnpm_version="$(pnpm --version 2>/dev/null)"
if [[ "$pnpm_version" != "12.16.1" ]]; then
  printf 'mismatch %-18s required pnpm 12.16.1, found %s\n' "pnpm" "${pnpm_version:-unknown}" >&2
  required_missing=$((required_missing + 1))
fi
if ((android)); then
  printf 'info    %-18s skipped for Android-only validation\n' "wails3"
else
  check_cmd "wails3" wails3 1 "wails3 version 2>&1"
  wails_version="$(wails3 version 2>&1 | sed -n 's/^v//p' | head -n 1)"
  if [[ "$wails_version" != "3.2.0-nightly.20261205" ]]; then
    printf 'mismatch %-18s required Wails 3.2.0-nightly.20261205, found %s\n' "wails3" "${wails_version:-unknown}" >&2
    required_missing=$((required_missing + 1))
  fi
fi
check_cmd "shellcheck" shellcheck 0 "shellcheck --version"
check_cmd "actionlint" actionlint 0 "actionlint -version"
check_cmd "zizmor" zizmor 0 "zizmor --version"
# CI 的 ubuntu-latest 提供 shellcheck >= 0.10.0。更旧的本机版本会静默放过 SC2221/SC2222 这类
# 新规则，门禁就在发布时才第一次报出来（v2.1.4 因此红过），所以按最低版本断言。
shellcheck_min_version="0.10.0"
shellcheck_version="$(shellcheck --version 2>/dev/null | awk '/^version: /{print $2; exit}')"
if [[ -n "$shellcheck_version" ]] &&
  [[ "$shellcheck_version" != "$(printf '%s\n%s\n' "$shellcheck_min_version" "$shellcheck_version" | sort -V | tail -n 1)" ]]; then
  printf 'mismatch %-18s required shellcheck >= %s, found %s\n' "shellcheck" "$shellcheck_min_version" "$shellcheck_version" >&2
  required_missing=$((required_missing + 1))
fi
check_path "go.mod" "$ROOT_DIR/go.mod" 1
check_path "pnpm lock" "$ROOT_DIR/pnpm-lock.yaml" 1

default_version="$(cfst_default_version)"
android_code="$(cfst_android_default_version_code)"
printf 'info    %-18s %s\n' "release version" "${default_version:-unknown}"
printf 'info    %-18s %s\n' "android code" "${android_code:-unknown}"

if ((android)); then
  cfst_log "Checking Android toolchain"
  check_cmd "java" java 1 "java -version 2>&1"
  check_cmd "gomobile" gomobile 1 "gomobile version"
  check_cmd "sdkmanager" sdkmanager 0 "sdkmanager --version"
  check_cmd "adb" adb 0 "adb version"
  check_path "gradlew" "$ANDROID_DIR/gradlew" 1

  sdk_dir="${ANDROID_SDK_ROOT:-${ANDROID_HOME:-$ROOT_DIR/.android-toolchain/android-sdk}}"
  ndk_dir="${ANDROID_NDK_HOME:-$sdk_dir/ndk/30.0.16248370}"
  if [[ ! -d "$ndk_dir" && -d "$ROOT_DIR/.android-toolchain/android-ndk-r26c" ]]; then
    ndk_dir="$ROOT_DIR/.android-toolchain/android-ndk-r26c"
  fi
  if [[ -n "$sdk_dir" ]]; then
    check_path "android sdk" "$sdk_dir" 1
  else
    printf 'missing %-18s ANDROID_HOME or ANDROID_SDK_ROOT is not set\n' "android sdk"
    required_missing=$((required_missing + 1))
  fi

  if [[ -n "$ndk_dir" ]]; then
    check_path "android ndk" "$ndk_dir" 1
  else
    printf 'missing %-18s ANDROID_NDK_HOME is not set\n' "android ndk"
    required_missing=$((required_missing + 1))
  fi
fi

if ((required_missing > 0)); then
  printf '\nRequired checks failed: %d\n' "$required_missing" >&2
  exit 1
fi

if ((strict && optional_missing > 0)); then
  printf '\nOptional checks failed under --strict: %d\n' "$optional_missing" >&2
  exit 1
fi

cfst_log "Doctor checks completed"
