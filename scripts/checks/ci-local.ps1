param([switch]$IncludeAudit)

. (Join-Path $PSScriptRoot "../lib/common.ps1")

Install-CfstFrontend
$previousSkipInstall = $env:CFST_SKIP_PNPM_INSTALL
$previousSkipFrontendBuild = $env:CFST_SKIP_FRONTEND_BUILD
$env:CFST_SKIP_PNPM_INSTALL = "1"
try {
    & (Join-Path $PSScriptRoot "format-check.ps1") -SkipInstall
    & (Join-Path $PSScriptRoot "lint.ps1") -SkipInstall
    & (Join-Path $PSScriptRoot "check.ps1") -SkipInstall
    # check.ps1 already ran pnpm run build; reuse dist output and only verify embed/bindings drift.
    $env:CFST_SKIP_FRONTEND_BUILD = "1"
    & (Join-Path $PSScriptRoot "verify-generated.ps1") -SkipInstall
    if ($IncludeAudit) {
        & (Join-Path $PSScriptRoot "..\dev\audit.ps1") -SkipInstall
    }
}
finally {
    $env:CFST_SKIP_PNPM_INSTALL = $previousSkipInstall
    $env:CFST_SKIP_FRONTEND_BUILD = $previousSkipFrontendBuild
}

Write-CfstStep "Local CI completed"
