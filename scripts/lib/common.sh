#!/usr/bin/env bash

SCRIPT_DIR="$(cd "$(dirname "${BASH_SOURCE[0]}")/.." && pwd)"
ROOT_DIR="$(cd "$SCRIPT_DIR/.." && pwd)"
FRONTEND_DIR="$ROOT_DIR/packages/frontend"
ANDROID_DIR="$ROOT_DIR/apps/android"
WAILS_BINDINGS_JS="$FRONTEND_DIR/bindings/github.com/axuitomo/CFST-GUI/internal/adapters/desktop/app.js"

cfst_log() {
  printf '\n==> %s\n' "$*"
}

cfst_warn() {
  printf 'warning: %s\n' "$*" >&2
}

cfst_require_cmd() {
  local cmd="$1"
  if ! command -v "$cmd" >/dev/null 2>&1; then
    printf 'required command not found: %s\n' "$cmd" >&2
    exit 1
  fi
}

cfst_require_wails_bindings() {
  if [[ ! -f "$WAILS_BINDINGS_JS" ]]; then
    printf 'Wails bindings missing after generation: %s\n' "$WAILS_BINDINGS_JS" >&2
    exit 1
  fi
}

cfst_prepare_frontend() {
  if [[ "${CFST_SKIP_PNPM_INSTALL:-0}" == "1" ]]; then
    cfst_log "Skipping frontend pnpm install because CFST_SKIP_PNPM_INSTALL=1"
    return
  fi

  cfst_log "Installing frontend dependencies with pnpm"
  (cd "$FRONTEND_DIR" && pnpm install --frozen-lockfile)
}

cfst_generate_wails_module_if_possible() {
  if [[ "${CFST_SKIP_WAILS_GENERATE:-0}" == "1" ]]; then
    cfst_log "Skipping Wails module generation because CFST_SKIP_WAILS_GENERATE=1"
    cfst_require_wails_bindings
    return
  fi

  if command -v wails3 >/dev/null 2>&1; then
    cfst_log "Generating Wails frontend bridge"
    (cd "$ROOT_DIR" && wails3 generate bindings -d packages/frontend/bindings ./apps/desktop)
    cfst_require_wails_bindings
    return
  fi

  if [[ -f "$WAILS_BINDINGS_JS" ]]; then
    cfst_warn "wails3 command not found; using existing packages/frontend/bindings"
    return
  fi

  printf 'packages/frontend/bindings missing: wails3 command not found and packages/frontend/bindings is missing. Install Wails or run with CFST_SKIP_WAILS_GENERATE=1 only when bridge files already exist.\n' >&2
  exit 1
}

cfst_go_packages() {
  (cd "$ROOT_DIR" && go list ./... | awk '$0 !~ /\/node_modules(\/|$)/')
}

cfst_default_version() {
  # shellcheck disable=SC2016
  sed -n 's/^VERSION="${CFST_VERSION:-\([^}"]*\)}".*/\1/p' "$ROOT_DIR/scripts/build/build-release.sh" | head -n 1
}

cfst_android_default_version_code() {
  sed -n 's/.*cfstAndroidVersionCode = .* ? \([0-9][0-9]*\) : .*/\1/p' "$ANDROID_DIR/app/build.gradle" | head -n 1
}

cfst_sha256() {
  local path="$1"
  if command -v sha256sum >/dev/null 2>&1; then
    sha256sum "$path" | awk '{print $1}'
    return
  fi
  shasum -a 256 "$path" | awk '{print $1}'
}

cfst_human_size() {
  local path="$1"
  if command -v numfmt >/dev/null 2>&1; then
    stat -c '%s' "$path" | numfmt --to=iec --suffix=B
    return
  fi
  stat -c '%s' "$path"
}

cfst_run_gradlew_with_retry() {
  local max_attempts="${CFST_GRADLE_MAX_ATTEMPTS:-3}"
  local retry_delay="${CFST_GRADLE_RETRY_DELAY_SECONDS:-15}"
  local tmp_root="${TMPDIR:-${TEMP:-/tmp}}"
  local attempt=1
  local exit_code=0
  local log_file
  local -a extra_args=()

  while true; do
    log_file="$(mktemp "${tmp_root}/cfst-gradle.XXXXXX")"
    set +e
    bash ./gradlew "${extra_args[@]}" "$@" 2>&1 | tee "$log_file"
    exit_code=${PIPESTATUS[0]}
    set -e
    if ((exit_code == 0)); then
      rm -f "$log_file"
      return 0
    fi
    local transient=0
    if grep -qE '429|Too Many Requests|Could not (GET|HEAD)|Connection reset|Read timed out|Connect timed out|UnknownHostException' "$log_file"; then
      transient=1
    elif grep -qF 'Could not find ' "$log_file" && grep -qE 'https?://(repo\.maven\.apache\.org|plugins\.gradle\.org|maven-central\.storage-download\.googleapis\.com|dl\.google\.com)/' "$log_file"; then
      transient=1
      extra_args=(--refresh-dependencies)
    fi
    if ((attempt >= max_attempts)) || ((transient == 0)); then
      rm -f "$log_file"
      return "$exit_code"
    fi
    rm -f "$log_file"
    cfst_warn "gradlew failed with a transient network/rate-limit error (attempt ${attempt}/${max_attempts}); retrying in ${retry_delay}s"
    sleep "$retry_delay"
    attempt=$((attempt + 1))
    retry_delay=$((retry_delay * 2))
  done
}
