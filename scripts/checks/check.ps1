param(
    [switch]$SkipInstall,
    [switch]$SkipWailsGenerate,
    [switch]$TestsOnly,
    [switch]$SkipBuild
)

. (Join-Path $PSScriptRoot "../lib/common.ps1")

Assert-CfstCommand "go"
Assert-CfstCommand "pnpm"
Invoke-CfstWailsGenerate -Skip:$SkipWailsGenerate

Write-CfstStep "Running Go tests"
$goPackages = @(Get-CfstGoPackages)
Push-Location $script:CfstRoot
try {
    go test @goPackages
    Assert-CfstLastExit "go test"
    # 确保 desktop 与 webui 两端适配层与入口均能编译通过。
    Write-CfstStep "Running Go adapter tests"
    go test ./internal/adapters/...
    Assert-CfstLastExit "go test adapters"
}
finally {
    Pop-Location
}

Install-CfstFrontend -Skip:$SkipInstall
if (-not $TestsOnly) {
    & (Join-Path $PSScriptRoot "frontend-boundary.ps1")
    if ($LASTEXITCODE -ne 0) { throw "Frontend boundary check failed" }
    Write-CfstStep "Running frontend Vapor mode check"
    node (Join-Path $PSScriptRoot "vapor-mode.mjs")
    Assert-CfstLastExit "vapor mode check"
    Write-CfstStep "Running no-string-code check"
    node (Join-Path $PSScriptRoot "no-string-code.mjs")
    Assert-CfstLastExit "no-string-code check"
    Write-CfstStep "Running DNS provider kind consistency check"
    node (Join-Path $PSScriptRoot "dns-provider-kinds.mjs")
    Assert-CfstLastExit "DNS provider kind consistency check"
    Write-CfstStep "Running cross-platform contract check"
    node (Join-Path $PSScriptRoot "cross-platform-contracts.mjs")
    Assert-CfstLastExit "cross-platform contract check"
}
Push-Location $script:CfstFrontend
try {
    Write-CfstStep "Running frontend unit tests"
    pnpm run test
    Assert-CfstLastExit "pnpm test"
    if ($TestsOnly -or $SkipBuild) {
        if (-not $TestsOnly) {
            Write-CfstStep "Running frontend typecheck"
            pnpm run typecheck
            Assert-CfstLastExit "pnpm typecheck"
        }
    }
    else {
        # pnpm build already executes tsc --runExternalCode --noEmit && vite build; avoid duplicate typecheck pass.
        Write-CfstStep "Running frontend typecheck and production build"
        pnpm run build
        Assert-CfstLastExit "pnpm build"
    }
}
finally {
    Pop-Location
}

Write-CfstStep "Running Cloudflare probe worker tests"
Push-Location $script:CfstRoot
try {
    pnpm run test:worker
    Assert-CfstLastExit "pnpm test:worker"
    Write-CfstStep "Running script unit tests"
    if ($TestsOnly -or $SkipBuild) {
        # legal-assets.test.mjs verifies packages/frontend/dist/{LICENSE,THIRD-PARTY-NOTICES.md}.
        node --test scripts/run-script.test.mjs scripts/checks/cross-platform-contracts.test.mjs scripts/checks/verify-android-release.test.mjs scripts/build/generate-ios-source.test.mjs scripts/build/inline-license-notices.test.mjs scripts/build/patch-android-gradle-warnings.test.mjs
        Assert-CfstLastExit "script unit tests"
    }
    else {
        pnpm run test:scripts
        Assert-CfstLastExit "pnpm test:scripts"
    }
}
finally {
    Pop-Location
}

Write-CfstStep "Project checks completed"
