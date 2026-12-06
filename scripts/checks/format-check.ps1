param([switch]$SkipInstall)

. (Join-Path $PSScriptRoot "../lib/common.ps1")

Assert-CfstCommand "gofmt"
Assert-CfstCommand "pnpm"
Assert-CfstCommand "git"

Write-CfstStep "Checking Go formatting"
$excluded = '[\\/](node_modules|\.pnpm-store|\.codegraph|\.git|\.tmp|\.agents|build|apps[\\/]android[\\/](\.gradle|app[\\/]build|build))[\\/]'
$goFiles = @(Get-ChildItem $script:CfstRoot -Recurse -File -Filter "*.go" | Where-Object { $_.FullName -notmatch $excluded } | ForEach-Object { $_.FullName })
if ($goFiles.Count -gt 0) {
    $unformatted = @(gofmt -l @goFiles)
    Assert-CfstLastExit "gofmt"
    if ($unformatted.Count -gt 0) {
        throw "Go files require gofmt:`n$($unformatted -join "`n")"
    }
}

Install-CfstFrontend -Skip:$SkipInstall
Write-CfstStep "Checking frontend formatting"
Push-Location $script:CfstFrontend
try {
    node node_modules/oxfmt/bin/oxfmt --check "src/**/*.{ts,vue,css}" "*.{ts,json}"
    Assert-CfstLastExit "oxfmt --check"
}
finally {
    Pop-Location
}

Write-CfstStep "Formatting checks completed"
