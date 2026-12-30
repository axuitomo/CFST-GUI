param(
    [string]$Base = "",
    [switch]$GateOnly,
    [switch]$TestsOnly
)

# 秒级报错闭环：按变更区域跑最小门禁/受影响测试（测试与门禁可经 -GateOnly / -TestsOnly 解耦）。
# 全量测试仍用 check.ps1；纯不变量门禁可用 gate.ps1。

. (Join-Path $PSScriptRoot "../lib/common.ps1")

Assert-CfstCommand "go"
Assert-CfstCommand "node"
Assert-CfstCommand "git"

$script:FastTimings = [ordered]@{}
$script:FastFailures = @()
$script:FastTotal = [System.Diagnostics.Stopwatch]::StartNew()
$script:FastTemp = Join-Path ([System.IO.Path]::GetTempPath()) "cfst-fast-$PID"
New-Item -ItemType Directory -Force -Path $script:FastTemp | Out-Null

function Add-FastTiming([string]$Name, [double]$Seconds) {
    $script:FastTimings[$Name] = $Seconds
}

# Windows 的 PATH 里 bash 往往指向 WSL 桩（C:\WINDOWS\system32\bash.exe），没有发行版时
# 直接报 execvpe 失败。优先用 Git for Windows 自带 bash，其次才用 PATH 里的 bash，且必须实测可用。
function Resolve-FastBash {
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

function Add-FastFailure([string]$Name, [string]$Detail) {
    $script:FastFailures += $Name
    Write-Host "`n[fast] FAILED: $Name" -ForegroundColor Red
    if ($Detail) { Write-Host $Detail }
}

function Invoke-FastGo([string]$Name, [string[]]$GoArgs) {
    $sw = [System.Diagnostics.Stopwatch]::StartNew()
    Push-Location $script:CfstRoot
    try {
        $output = & go @GoArgs 2>&1 | Out-String
        $code = $LASTEXITCODE
    }
    finally { Pop-Location }
    $sw.Stop()
    Add-FastTiming $Name $sw.Elapsed.TotalSeconds
    if ($code -ne 0) { Add-FastFailure $Name $output }
    elseif ($output -match 'no tests to run') { Add-FastFailure $Name "boundary gate ran nothing: $output" }
    else { Write-Host ("[fast] {0} ok ({1:N1}s)" -f $Name, $sw.Elapsed.TotalSeconds) }
    return $code
}

# 前端三件套并行：Start-Process 直调 node，避免 pwsh job/pnpm 壳开销。
function Start-FastNode([string]$Name, [string[]]$NodeArgs, [string]$WorkDir) {
    $outFile = Join-Path $script:FastTemp "$Name.out"
    $errFile = Join-Path $script:FastTemp "$Name.err"
    $proc = Start-Process -FilePath "node" -ArgumentList $NodeArgs -WorkingDirectory $WorkDir `
        -RedirectStandardOutput $outFile -RedirectStandardError $errFile -NoNewWindow -PassThru
    return [pscustomobject]@{ Name = $Name; Proc = $proc; Out = $outFile; Err = $errFile }
}

function Wait-FastNode([object[]]$Jobs, [string]$TimingName) {
    $sw = [System.Diagnostics.Stopwatch]::StartNew()
    foreach ($j in $Jobs) { $j.Proc.WaitForExit() }
    $sw.Stop()
    Add-FastTiming $TimingName $sw.Elapsed.TotalSeconds
    foreach ($j in $Jobs) {
        if ($j.Proc.ExitCode -ne 0) {
            $detail = (Get-Content -LiteralPath $j.Out -Raw -ErrorAction SilentlyContinue) + "`n" + (Get-Content -LiteralPath $j.Err -Raw -ErrorAction SilentlyContinue)
            Add-FastFailure $j.Name $detail
        }
        else { Write-Host ("[fast] {0} ok" -f $j.Name) }
    }
}

function Invoke-FastFrontend([string[]]$FrontendChangedFiles, [bool]$RunGate, [bool]$RunTests) {
    if (-not (Test-Path -LiteralPath (Join-Path $script:CfstFrontend "node_modules/@vue/content-mapper"))) {
        throw "packages/frontend/node_modules missing: run pnpm install --frozen-lockfile from repo root first"
    }
    $jobs = @()
    if ($RunGate) {
        $jobs += Start-FastNode "oxlint" @("node_modules/oxlint/bin/oxlint", "--deny-warnings", "src", "vite.config.ts", "capacitor.config.ts", "vitest.config.ts", "vitest.browser.config.ts") $script:CfstFrontend
        $jobs += Start-FastNode "tsc" @("node_modules/typescript/bin/tsc", "--runExternalCode", "--noEmit") $script:CfstFrontend
    }
    if ($RunTests) {
        $configChanged = @($FrontendChangedFiles | Where-Object {
            $_ -match '^(package\.json|tsconfig.*\.json|vitest\.config\.ts|vite\.config\.ts)$'
        }).Count -gt 0
        $relatedInputs = @($FrontendChangedFiles | Where-Object {
            $_ -match '^src/.*\.(ts|js|vue|css)$' -and $_ -notmatch '\.browser\.test\.ts$'
        })
        if ($FrontendChangedFiles.Count -gt 0 -and -not $configChanged -and $relatedInputs.Count -le 24) {
            if ($relatedInputs.Count -gt 0) {
                $jobs += Start-FastNode "vitest(related)" (@("node_modules/vitest/vitest.mjs", "related") + $relatedInputs + @("--run")) $script:CfstFrontend
            }
        } else {
            $jobs += Start-FastNode "vitest" @("node_modules/vitest/vitest.mjs", "run") $script:CfstFrontend
        }
    }
    return $jobs
}

function Complete-FastFrontend([object[]]$Jobs, [bool]$RunGate) {
    if ($Jobs.Count -gt 0) {
        Wait-FastNode $Jobs "frontend(parallel)"
    }
    if ($RunGate) {
        $sw = [System.Diagnostics.Stopwatch]::StartNew()
        Push-Location $script:CfstRoot
        try { node scripts/checks/vapor-mode.mjs } finally { Pop-Location }
        if ($LASTEXITCODE -ne 0) { Add-FastFailure "vapor-mode" "see output above" }
        Push-Location $script:CfstRoot
        try { node scripts/checks/ui-consistency.mjs } finally { Pop-Location }
        if ($LASTEXITCODE -ne 0) { Add-FastFailure "ui-consistency" "see output above" }
        & (Join-Path $PSScriptRoot "frontend-boundary.ps1")
        if ($LASTEXITCODE -ne 0) { Add-FastFailure "frontend-boundary" "see output above" }
        $sw.Stop()
        Add-FastTiming "vapor+boundary" $sw.Elapsed.TotalSeconds
    }
}

function Start-FastBoundary {
    $outFile = Join-Path $script:FastTemp "appcore-boundary.out"
    $errFile = Join-Path $script:FastTemp "appcore-boundary.err"
    $proc = Start-Process -FilePath "go" -ArgumentList @(
        "test", "./internal/kernel/appcore/", "-count=1", "-run",
        "TestSharedCorePackagesDoNotTransitivelyImportPlatform|TestSharedInternalPackagesDoNotImportPlatformAdapters|TestPlatformInvokeDoesNotReimplementSharedCommands"
    ) -WorkingDirectory $script:CfstRoot -RedirectStandardOutput $outFile -RedirectStandardError $errFile -NoNewWindow -PassThru
    return [pscustomobject]@{ Proc = $proc; Out = $outFile; Err = $errFile }
}

function Complete-FastBoundary([object]$Job) {
    $sw = [System.Diagnostics.Stopwatch]::StartNew()
    $Job.Proc.WaitForExit()
    $sw.Stop()
    Add-FastTiming "appcore-boundary(parallel)" $sw.Elapsed.TotalSeconds
    $output = (Get-Content -LiteralPath $Job.Out -Raw -ErrorAction SilentlyContinue) + "`n" + (Get-Content -LiteralPath $Job.Err -Raw -ErrorAction SilentlyContinue)
    if ($Job.Proc.ExitCode -ne 0) { Add-FastFailure "appcore-boundary" $output }
    elseif ($output -match 'no tests to run') { Add-FastFailure "appcore-boundary" "boundary gate ran nothing: $output" }
    else { Write-Host "[fast] appcore-boundary ok" }
}

# ---- 变更集 ----
$swChanged = [System.Diagnostics.Stopwatch]::StartNew()
Push-Location $script:CfstRoot
try {
    $changed = @()
    if ($Base) { $changed += @(git diff --name-only --diff-filter=ACMR "$Base...HEAD") }
    $changed += @(git diff --name-only --diff-filter=ACMR HEAD)
    $changed += @(git ls-files --others --exclude-standard)
    $changed = @($changed | Where-Object { $_ } | Sort-Object -Unique)
}
finally { Pop-Location }
$swChanged.Stop()
Add-FastTiming "changed-set" $swChanged.Elapsed.TotalSeconds

if ($GateOnly -and $TestsOnly) {
    throw "-GateOnly and -TestsOnly are mutually exclusive"
}
$runGate = -not $TestsOnly
$runTests = -not $GateOnly

$goChanged = @($changed | Where-Object { $_ -match '\.go$' -or $_ -eq 'go.mod' -or $_ -eq 'go.sum' })
$frontendChangedFiles = @($changed | Where-Object { $_ -like 'packages/frontend/*' } | ForEach-Object { $_ -replace '^packages/frontend/', '' })
$frontendChanged = $frontendChangedFiles.Count -gt 0
$frontendFormatFiles = @($frontendChangedFiles | Where-Object { $_ -match '^(src/.*|[^/]+\.(ts|json))$' -and $_ -match '\.(ts|vue|css|json)$' })
$scriptChanged = @($changed | Where-Object { $_ -like 'scripts/*.sh' -or $_ -eq '.githooks/pre-commit' })

$frontendJobs = @()
$boundaryJob = $null
if ($changed.Count -eq 0) {
    Write-CfstStep "No changed files: minimal full sweep"
    $frontendJobs = Invoke-FastFrontend @() $runGate $runTests
    if ($runTests) {
        $pkgs = Get-CfstGoPackages
        Invoke-FastGo "go-test-short(all)" (@("test", "-short", "-count=1") + $pkgs) | Out-Null
    }
    elseif ($runGate) {
        $boundaryJob = Start-FastBoundary
        Complete-FastBoundary $boundaryJob
    }
    Complete-FastFrontend $frontendJobs $runGate
}
else {
    Write-Host ("[fast] changed files: {0}" -f $changed.Count)

    # 前端先启动（非阻塞），与 Go 阶段并行。
    if ($frontendChanged) { $frontendJobs = Invoke-FastFrontend $frontendChangedFiles $runGate $runTests }

    if ($goChanged.Count -gt 0) {
        $pkgs = @()
        if (($changed -contains 'go.mod') -or ($changed -contains 'go.sum')) {
            $pkgs = Get-CfstGoPackages
        }
        else {
            # 直接按目录映射包路径（省去 go list 全量扫描的 1-2s）；testdata 不是包，跳过。
            $dirs = @($goChanged | ForEach-Object { (Split-Path $_ -Parent) -replace '\\', '/' } | Sort-Object -Unique)
            foreach ($d in $dirs) {
                if (($d -split '/') -contains 'testdata') { continue }
                $pkgs += if ($d -eq '' -or $d -eq '.') { '.' } else { "./$d" }
            }
            $pkgs = @($pkgs | Sort-Object -Unique)
            if ($pkgs.Count -gt 0) {
                # 排除仅含 build tag（如 tools.go、非当前 OS 文件）的目录，避免 go test [setup failed]
                Push-Location $script:CfstRoot
                try {
                    $listed = @(& go list -e -f '{{.ImportPath}}|{{if .Error}}{{.Error.Err}}{{end}}' @pkgs 2>$null)
                    $listCode = $LASTEXITCODE
                }
                finally { Pop-Location }
                if ($listCode -eq 0 -and $listed.Count -eq $pkgs.Count) {
                    $pkgs = @(
                        foreach ($entry in $listed) {
                            $parts = $entry -split '\|', 2
                            if ($parts.Count -eq 2 -and $parts[1] -like '*build constraints exclude all Go files*') { continue }
                            $parts[0]
                        }
                    )
                }
            }
            if ($pkgs.Count -eq 0) { Write-CfstWarning "changed Go files map to no testable package; skipping go test" }
        }
        if ($pkgs.Count -gt 0) {
            if ($runGate) {
                $appcoreHit = @($pkgs | Where-Object { $_ -match 'internal/kernel/appcore/?$' }).Count -gt 0
                if (-not $appcoreHit) { $boundaryJob = Start-FastBoundary }
            }
            if ($runTests) {
                Invoke-FastGo "go-test-short" (@("test", "-short", "-count=1") + $pkgs) | Out-Null
            }
            elseif ($runGate) {
                Invoke-FastGo "go-vet" (@("vet") + $pkgs) | Out-Null
            }
            if ($boundaryJob) { Complete-FastBoundary $boundaryJob }
        }
    }

    if ($frontendChanged) { Complete-FastFrontend $frontendJobs $runGate }

    if ($runGate -and $scriptChanged.Count -gt 0) {
        $sw = [System.Diagnostics.Stopwatch]::StartNew()
        $shellcheck = Get-Command shellcheck -ErrorAction SilentlyContinue
        $bashExe = Resolve-FastBash
        # 有 shellcheck 就跑它：bash -n 只看语法，SC2221/SC2222 这类规则正是发布门禁红过的原因。
        # 本机版本低于 CI 时仍会漏报，scripts/checks/doctor.sh 会按最低版本提示升级。
        if ($shellcheck) {
            Push-Location $script:CfstRoot
            try {
                foreach ($s in $scriptChanged) {
                    $out = (& shellcheck -x $s 2>&1 | Out-String)
                    if ($LASTEXITCODE -ne 0) { Add-FastFailure "shellcheck $s" $out }
                }
            }
            finally { Pop-Location }
            $sw.Stop(); Add-FastTiming "shellcheck" $sw.Elapsed.TotalSeconds
        }
        elseif ($bashExe) {
            foreach ($s in $scriptChanged) { & $bashExe -n (Join-Path $script:CfstRoot $s); if ($LASTEXITCODE -ne 0) { Add-FastFailure "bash -n $s" "" } }
            $sw.Stop(); Add-FastTiming "bash -n" $sw.Elapsed.TotalSeconds
        }
        else {
            $sw.Stop()
            Write-CfstWarning "shellcheck and bash not found; shell syntax check skipped (CI covers it)"
        }
    }
}

if ($runGate) {
    # ---- no-string-code 守卫（词法级全仓扫描） ----
    $swGuard = [System.Diagnostics.Stopwatch]::StartNew()
    Push-Location $script:CfstRoot
    try { node scripts/checks/no-string-code.mjs } finally { Pop-Location }
    if ($LASTEXITCODE -ne 0) { Add-FastFailure "no-string-code" "see output above" }
    $swGuard.Stop()
    Add-FastTiming "no-string-code" $swGuard.Elapsed.TotalSeconds

    # ---- DNS 平台 kind 一致性守卫（Go 常量 / 前端联合类型 / registry 三处必须一致） ----
    $swKinds = [System.Diagnostics.Stopwatch]::StartNew()
    node (Join-Path $script:CfstRoot "scripts/checks/dns-provider-kinds.mjs")
    if ($LASTEXITCODE -ne 0) { Add-FastFailure "dns-provider-kinds" "see output above" }
    $swKinds.Stop()
    Add-FastTiming "dns-provider-kinds" $swKinds.Elapsed.TotalSeconds

    # ---- 跨端契约守卫（体积上限 / 移动端 imports 目录 / 紧凑 JSON / 文档一致性） ----
    $swContracts = [System.Diagnostics.Stopwatch]::StartNew()
    node (Join-Path $script:CfstRoot "scripts/checks/cross-platform-contracts.mjs")
    if ($LASTEXITCODE -ne 0) { Add-FastFailure "cross-platform-contracts" "see output above" }
    $swContracts.Stop()
    Add-FastTiming "cross-platform-contracts" $swContracts.Elapsed.TotalSeconds
}

# ---- 仅检查本次改动的前端格式（不阻塞 Go/Android 等无关改动；全量格式由 format-check 负责） ----
if (-not $GateOnly -and -not $TestsOnly -and $frontendFormatFiles.Count -gt 0) {
    $swFormat = [System.Diagnostics.Stopwatch]::StartNew()
    Push-Location $script:CfstFrontend
    try {
        if ($frontendFormatFiles.Count -le 60) {
            node node_modules/oxfmt/bin/oxfmt --check @frontendFormatFiles
        }
        else {
            node node_modules/oxfmt/bin/oxfmt --check "src/**/*.{ts,vue,css}" "*.{ts,json}"
        }
    } finally { Pop-Location }
    if ($LASTEXITCODE -ne 0) { Add-FastFailure "format" "see output above" }
    $swFormat.Stop()
    Add-FastTiming "format(changed)" $swFormat.Elapsed.TotalSeconds
}


# ---- 汇总 ----
$script:FastTotal.Stop()
Write-Host "`n==> fast check timings"
foreach ($k in $script:FastTimings.Keys) { Write-Host ("{0,-34} {1,6:N1}s" -f $k, $script:FastTimings[$k]) }
Write-Host ("{0,-34} {1,6:N1}s" -f "TOTAL", $script:FastTotal.Elapsed.TotalSeconds)
Remove-Item -LiteralPath $script:FastTemp -Recurse -Force -ErrorAction SilentlyContinue
if ($script:FastFailures.Count -gt 0) {
    Write-Host ("`n[fast] FAILED steps: {0}" -f ($script:FastFailures -join ", ")) -ForegroundColor Red
    exit 1
}
Write-Host "[fast] all checks passed" -ForegroundColor Green
exit 0