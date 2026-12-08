param([switch]$SkipInstall)

. (Join-Path $PSScriptRoot "../lib/common.ps1")

Assert-CfstCommand "gofmt"
Assert-CfstCommand "node"
Assert-CfstCommand "git"
Install-CfstFrontend -Skip:$SkipInstall

& node (Join-Path $PSScriptRoot "format-check.mjs")
if ($LASTEXITCODE -ne 0) { exit $LASTEXITCODE }
