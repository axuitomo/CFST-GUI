param(
    [string]$Base = "",
    [switch]$All
)

# 极简高置信核心不变量门禁（测试与门禁解耦：只跑零网络、确定性高的架构/类型/规则守卫，不跑测试与打包）。

. (Join-Path $PSScriptRoot "../lib/common.ps1")

Assert-CfstCommand "go"
Assert-CfstCommand "node"
Assert-CfstCommand "git"

$script:GateTimings = [ordered]@{}
$script:GateFailures = @()
$script:GateTotal = [System.Diagnostics.Stopwatch]::StartNew()
$script:GateTemp = Join-Path ([System.IO.Path]::GetTempPath()) "cfst-gate-$PID"
New-Item -ItemType Directory -Force -Path $script:GateTemp | Out-Null

function Add-GateTiming([string]$Name, [double]$Seconds) {
    $script:GateTimings[$Name] = $Seconds
}

function Add-GateFailure([string]$Name, [string]$Detail) {
    $script:GateFailures += $Name
    Write-Host "`n[gate] FAILED: $Name" -ForegroundColor Red
    if ($Detail) { Write-Host $Detail }
}

function Resolve-GateBash {
    $candidates = @()
    $gitBash = Join-Path $env:ProgramFiles "Git\bin\bash.exe"
    if (Test-Path -LiteralPath $gitBash) { $candidates += $gitBash }
    $cmd = Get-Command bash -ErrorAction SilentlyContinue
    if ($cmd) { $candidates += $cmd.Source }
    foreach ($c in $candidates) {
        & $c -c "exit 0" 2>$null | Out-Null
        if ($LASTEXITCODE -eq 0) { return $c }
    }
    return $null
}

function Start-GateNode([string]$Name, [string[]]$NodeArgs, [string]$WorkDir) {
    $outFile = Join-Path $script:GateTemp "$Name.out"
    $errFile = Join-Path $script:GateTemp "$Name.err"
    $proc = Start-Process -FilePath "node" -ArgumentList $NodeArgs -WorkingDirectory $WorkDir `
        -RedirectStandardOutput $outFile -RedirectStandardError $errFile -NoNewWindow -PassThru
    return [pscustomobject]@{ Name = $Name; Proc = $proc; Out = $outFile; Err = $errFile }
}

function Start-GateGo([string]$Name, [string[]]$GoArgs) {
    $outFile = Join-Path $script:GateTemp "$Name.out"
    $errFile = Join-Path $script:GateTemp "$Name.err"
    $proc = Start-Process -FilePath "go" -ArgumentList $GoArgs -WorkingDirectory $script:CfstRoot `
        -RedirectStandardOutput $outFile -RedirectStandardError $errFile -NoNewWindow -PassThru
    return [pscustomobject]@{ Name = $Name; Proc = $proc; Out = $outFile; Err = $errFile }
}

function Wait-GateJobs([object[]]$Jobs, [string]$TimingName, [switch]$CheckNoTestsToRun) {
    if (-not $Jobs -or $Jobs.Count -eq 0) { return }
    $sw = [System.Diagnostics.Stopwatch]::StartNew()
    foreach ($j in $Jobs) { $j.Proc.WaitForExit() }
    $sw.Stop()
    Add-GateTiming $TimingName $sw.Elapsed.TotalSeconds
    foreach ($j in $Jobs) {
        $detail = (Get-Content -LiteralPath $j.Out -Raw -ErrorAction SilentlyContinue) + "`n" + (Get-Content -LiteralPath $j.Err -Raw -ErrorAction SilentlyContinue)
        if ($j.Proc.ExitCode -ne 0) {
            Add-GateFailure $j.Name $detail
        }
        elseif ($CheckNoTestsToRun -and $detail -match 'no tests to run') {
            Add-GateFailure $j.Name "boundary gate ran nothing: $detail"
        }
        else {
            Write-Host ("[gate] {0} ok" -f $j.Name)
        }
    }
}

$changed = @()
if (-not $All) {
    Push-Location $script:CfstRoot
    try {
        if ($Base) { $changed += @(git diff --name-only --diff-filter=ACMR "$Base...HEAD") }
        $changed += @(git diff --name-only --diff-filter=ACMR HEAD)
        $changed += @(git ls-files --others --exclude-standard)
        $changed = @($changed | Where-Object { $_ } | Sort-Object -Unique)
    }
    finally { Pop-Location }
}

$fullScope = $All -or ($changed.Count -eq 0)
$goChanged = @($changed | Where-Object { $_ -match '\.go$' -or $_ -eq 'go.mod' -or $_ -eq 'go.sum' })
$frontendChanged = $fullScope -or (@($changed | Where-Object { $_ -like 'packages/frontend/*' }).Count -gt 0)
$goNeeded = $fullScope -or ($goChanged.Count -gt 0)
$scriptChanged = @(if ($fullScope) {
    $allScripts = @(Get-ChildItem (Join-Path $script:CfstRoot "scripts") -Recurse -File -Filter "*.sh" | Sort-Object FullName | ForEach-Object { $_.FullName.Substring($script:CfstRoot.Length + 1) -replace '\\', '/' })
    if (Test-Path -LiteralPath (Join-Path $script:CfstRoot ".githooks/pre-commit")) { $allScripts += ".githooks/pre-commit" }
    $allScripts
} else {
    $changed | Where-Object { $_ -like 'scripts/*.sh' -or $_ -eq '.githooks/pre-commit' }
})
$dnsKindNeeded = $fullScope -or (@($changed | Where-Object {
    $_ -match '^internal/kernel/(appcore|domain)/dns' -or $_ -match '^packages/frontend/src/lib/(dns|bridge)'
}).Count -gt 0)
$stringCodeNeeded = $fullScope -or $frontendChanged -or $goNeeded -or ($scriptChanged.Count -gt 0)

$jobs = @()
if ($frontendChanged) {
    if (-not (Test-Path -LiteralPath (Join-Path $script:CfstFrontend "node_modules/@vue/content-mapper"))) {
        throw "packages/frontend/node_modules missing: run pnpm install --frozen-lockfile from repo root first"
    }
    $jobs += Start-GateNode "oxlint" @("node_modules/oxlint/bin/oxlint", "--deny-warnings", "src", "vite.config.ts", "capacitor.config.ts", "vitest.config.ts", "vitest.browser.config.ts") $script:CfstFrontend
    $jobs += Start-GateNode "tsc" @("node_modules/typescript/bin/tsc", "--runExternalCode", "--noEmit") $script:CfstFrontend
    $jobs += Start-GateNode "vapor-mode" @("scripts/checks/vapor-mode.mjs") $script:CfstRoot
    $jobs += Start-GateNode "ui-consistency" @("scripts/checks/ui-consistency.mjs") $script:CfstRoot
}
if ($stringCodeNeeded) {
    $jobs += Start-GateNode "no-string-code" @("scripts/checks/no-string-code.mjs") $script:CfstRoot
}
if ($dnsKindNeeded) {
    $jobs += Start-GateNode "dns-provider-kinds" @("scripts/checks/dns-provider-kinds.mjs") $script:CfstRoot
}
if ($stringCodeNeeded) {
    $jobs += Start-GateNode "cross-platform-contracts" @("scripts/checks/cross-platform-contracts.mjs") $script:CfstRoot
}

$boundaryJob = $null
$vetJobs = @()
if ($goNeeded) {
    $boundaryJob = Start-GateGo "appcore-boundary" @(
        "test", "./internal/kernel/appcore/", "-count=1", "-run",
        "TestSharedCorePackagesDoNotTransitivelyImportPlatform|TestSharedInternalPackagesDoNotImportPlatformAdapters|TestPlatformInvokeDoesNotReimplementSharedCommands"
    )
    $vetPkgs = @()
    if ($fullScope -or ($changed -contains 'go.mod') -or ($changed -contains 'go.sum')) {
        $vetPkgs = @(Get-CfstGoPackages)
    } else {
        $dirs = @($goChanged | ForEach-Object { (Split-Path $_ -Parent) -replace '\\', '/' } | Sort-Object -Unique)
        foreach ($d in $dirs) {
            if (($d -split '/') -contains 'testdata') { continue }
            $vetPkgs += if ($d -eq '' -or $d -eq '.') { '.' } else { "./$d" }
        }
        $vetPkgs = @($vetPkgs | Sort-Object -Unique)
        if ($vetPkgs.Count -gt 0) {
            Push-Location $script:CfstRoot
            try {
                $listed = @(& go list -e -f '{{.ImportPath}}|{{if .Error}}{{.Error.Err}}{{end}}' @vetPkgs 2>$null)
                if ($LASTEXITCODE -eq 0 -and $listed.Count -eq $vetPkgs.Count) {
                    $vetPkgs = @(foreach ($entry in $listed) {
                        $parts = $entry -split '\|', 2
                        if ($parts.Count -eq 2 -and $parts[1] -like '*build constraints exclude all Go files*') { continue }
                        $parts[0]
                    })
                }
            }
            finally { Pop-Location }
        }
    }
    if ($vetPkgs.Count -gt 0) {
        $vetJobs += Start-GateGo "go-vet" (@("vet") + $vetPkgs)
    }
}

Wait-GateJobs $jobs "static-invariants"
if ($boundaryJob) { Wait-GateJobs @($boundaryJob) "appcore-boundary" -CheckNoTestsToRun }
if ($vetJobs.Count -gt 0) { Wait-GateJobs $vetJobs "go-vet" }

if ($frontendChanged) {
    $swB = [System.Diagnostics.Stopwatch]::StartNew()
    & (Join-Path $PSScriptRoot "frontend-boundary.ps1")
    if ($LASTEXITCODE -ne 0) { Add-GateFailure "frontend-boundary" "see output above" }
    $swB.Stop()
    Add-GateTiming "frontend-boundary" $swB.Elapsed.TotalSeconds
}

if ($scriptChanged.Count -gt 0) {
    $swS = [System.Diagnostics.Stopwatch]::StartNew()
    $shellcheck = Get-Command shellcheck -ErrorAction SilentlyContinue
    $bashExe = Resolve-GateBash
    if ($shellcheck) {
        Push-Location $script:CfstRoot
        try {
            $out = (& $shellcheck.Source -x @scriptChanged 2>&1 | Out-String)
            if ($LASTEXITCODE -ne 0) { Add-GateFailure "shellcheck" $out }
        }
        finally { Pop-Location }
    } elseif ($bashExe) {
        foreach ($s in $scriptChanged) {
            & $bashExe -n (Join-Path $script:CfstRoot $s)
            if ($LASTEXITCODE -ne 0) { Add-GateFailure "bash -n $s" "" }
        }
    }
    $swS.Stop()
    Add-GateTiming "shell-syntax" $swS.Elapsed.TotalSeconds
}

$script:GateTotal.Stop()
Write-Host "`n==> gate timings"
foreach ($k in $script:GateTimings.Keys) { Write-Host ("{0,-30} {1,6:N1}s" -f $k, $script:GateTimings[$k]) }
Write-Host ("{0,-30} {1,6:N1}s" -f "TOTAL", $script:GateTotal.Elapsed.TotalSeconds)
Remove-Item -LiteralPath $script:GateTemp -Recurse -Force -ErrorAction SilentlyContinue
if ($script:GateFailures.Count -gt 0) {
    Write-Host ("`n[gate] FAILED invariants: {0}" -f ($script:GateFailures -join ", ")) -ForegroundColor Red
    exit 1
}
Write-Host "[gate] all core invariants passed" -ForegroundColor Green
exit 0
