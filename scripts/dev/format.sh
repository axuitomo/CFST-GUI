#!/usr/bin/env bash
set -euo pipefail

# shellcheck source=scripts/lib/common.sh
source "$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)/../lib/common.sh"
cfst_require_bash4

cfst_log "Formatting Go files"
mapfile -t go_files < <(
  find "$ROOT_DIR" -type f -name '*.go' \
    -not -path "$ROOT_DIR/build/*" \
    -not -path "$ROOT_DIR/node_modules/*" \
    -not -path "$ROOT_DIR/.pnpm-store/*" \
    -not -path "$ROOT_DIR/.codegraph/*" \
    -not -path "$ROOT_DIR/.git/*" \
    -not -path "$ROOT_DIR/.tmp/*" \
    -not -path "$ROOT_DIR/packages/frontend/node_modules/*" \
    -not -path "$ROOT_DIR/apps/android/.gradle/*" \
    -not -path "$ROOT_DIR/apps/android/app/build/*" \
    -not -path "$ROOT_DIR/apps/android/build/*"
)

if ((${#go_files[@]} > 0)); then
  gofmt -w "${go_files[@]}"
fi

cfst_prepare_frontend

cfst_log "Formatting frontend files"
(cd "$FRONTEND_DIR" && pnpm run format)

if [[ -f "$ROOT_DIR/apps/android/app/libs/mobileapi.aar" && ( -n "${ANDROID_HOME:-}" || -n "${ANDROID_SDK_ROOT:-}" ) ]]; then
  cfst_log "Formatting Android Kotlin files (ktfmt)"
  (cd "$ROOT_DIR/apps/android" && bash ./gradlew ktfmtFormat --console=plain)
fi

cfst_log "Formatting completed"
