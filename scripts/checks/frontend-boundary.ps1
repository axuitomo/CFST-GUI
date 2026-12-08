param()

$ErrorActionPreference = 'Stop'
& node (Join-Path $PSScriptRoot "frontend-boundary.mjs")
if ($LASTEXITCODE -ne 0) { exit $LASTEXITCODE }
