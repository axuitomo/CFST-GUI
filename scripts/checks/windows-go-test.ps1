# Copyright (C) 2026 axuitomo
# SPDX-License-Identifier: GPL-3.0-only

# Go 1.27.5 在 windows/amd64 上有已知运行时缺陷（golang/go#81238）：异常恢复会写到
# goroutine 栈底以下，AMX 主机上以 "exception dispatched below goroutine stack bottom"
# 致命错误退出，随后 tracebackHexdump 再触发 "unsafe.Slice: len out of range"。
# 修复计划随 Go 1.27.6 发布；在此之前只对这条已知签名重试一次，其他失败原样失败。
# 移除条件：CI 升级到包含 golang/go CL 828724 的 Go 版本后删除本脚本并恢复直接 go test。

param(
    [Parameter(Mandatory = $true)]
    [string[]]$GoArgs,
    [int]$MaxAttempts = 2
)

Set-StrictMode -Version Latest

$knownRuntimeBug = "exception dispatched below goroutine stack bottom"

for ($attempt = 1; $attempt -le $MaxAttempts; $attempt++) {
    # 流式逐行输出并缓存，避免全量缓冲导致运行期无日志、卡死时无法定位测试包或用例。
    $lines = [System.Collections.Generic.List[string]]::new()
    & go test @GoArgs 2>&1 | ForEach-Object {
        $line = "$_"
        Write-Host $line
        $lines.Add($line)
    }
    $code = $LASTEXITCODE
    if ($code -eq 0) {
        exit 0
    }
    $isKnownBug = ($lines -join "`n").Contains($knownRuntimeBug)
    if (-not $isKnownBug -or $attempt -ge $MaxAttempts) {
        exit $code
    }
    Write-Host "[windows-go-test] Go 运行时已知缺陷（golang/go#81238），重试第 $($attempt + 1) 次。"
}
