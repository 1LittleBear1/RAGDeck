<#
.SYNOPSIS
  UTF-8 编码校验入口脚本（Windows PowerShell 版）。
.DESCRIPTION
  任务包要求 scripts/check-utf8.ps1 命名入口；实际校验逻辑复用同目录
  check-encoding.ps1，避免重复实现与维护两份代码。
  检查 backend 与 admin 下的 .go/.ts/.tsx 文件是否为 UTF-8 编码，
  非 UTF-8 文件以错误列出并返回非零退出码（防止乱码文件回退）。
.EXAMPLE
  pwsh -File scripts/check-utf8.ps1
#>
param()

$ErrorActionPreference = 'Stop'
$scriptDir = Split-Path -Parent $MyInvocation.MyCommand.Path
$encodingScript = Join-Path $scriptDir 'check-encoding.ps1'

if (-not (Test-Path -LiteralPath $encodingScript)) {
  Write-Host "错误：未找到编码校验实现 $encodingScript" -ForegroundColor Red
  exit 2
}

# 同进程调用实现脚本，透传退出码（兼容 Windows PowerShell 5.1 与 PowerShell 7+）
& $encodingScript
exit $LASTEXITCODE
