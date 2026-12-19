#!/usr/bin/env bash
set -euo pipefail

# shellcheck source=scripts/lib/common.sh
source "$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)/../lib/common.sh"

cfst_require_cmd gofmt
cfst_require_cmd node
cfst_require_cmd git
cfst_prepare_frontend

exec node "$ROOT_DIR/scripts/checks/format-check.mjs"
