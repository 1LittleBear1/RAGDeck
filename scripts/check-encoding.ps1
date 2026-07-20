<#
.SYNOPSIS
  编码校验脚本（Windows PowerShell 版）。
.DESCRIPTION
  检查 backend 与 admin 下的 .go/.ts/.tsx 文件是否为 UTF-8 编码。
  非 UTF-8 文件以错误列出并返回非零退出码，防止乱码文件回退。
  兼容 UTF-8（无 BOM）与 UTF-8 with BOM。排除 node_modules / vendor / 测试文件。
.PARAMETER Roots
  待校验的顶层目录（相对仓库根），默认 backend、admin。
.EXAMPLE
  pwsh -File scripts/check-encoding.ps1
#>
[CmdletBinding()]
param(
  [string[]]$Roots = @('backend', 'admin')
)

$ErrorActionPreference = 'Stop'
$exitCode = 0
$bad = New-Object System.Collections.Generic.List[string]
$total = 0

# 用严格模式 UTF8 解码校验字节数据，遇到非法字节抛异常
$utf8Strict = [System.Text.UTF8Encoding]::new($false, $true)

function Test-Utf8 {
  param([string]$Path)
  $bytes = [System.IO.File]::ReadAllBytes($Path)
  if ($bytes.Length -eq 0) { return $true }
  $start = 0
  # 跳过 UTF-8 BOM（EF BB BF）
  if ($bytes.Length -ge 3 -and $bytes[0] -eq 0xEF -and $bytes[1] -eq 0xBB -and $bytes[2] -eq 0xBF) {
    $start = 3
  }
  try {
    $utf8Strict.GetString($bytes, $start, $bytes.Length - $start) | Out-Null
    return $true
  } catch {
    return $false
  }
}

$repoRoot = Split-Path -Parent $PSScriptRoot
foreach ($root in $Roots) {
  $rootPath = Join-Path $repoRoot $root
  if (-not (Test-Path $rootPath)) { continue }
  $files = Get-ChildItem -Path $rootPath -Recurse -File -Include *.go,*.ts,*.tsx -ErrorAction SilentlyContinue |
    Where-Object {
      $_.FullName -notmatch '[\\/]node_modules[\\/]' -and
      $_.FullName -notmatch '[\\/]vendor[\\/]' -and
      $_.Name -notmatch '_test\.go$' -and
      $_.Name -notmatch '\.test\.tsx?$'
    }
  foreach ($f in $files) {
    $total++
    if (-not (Test-Utf8 -Path $f.FullName)) {
      $bad.Add($f.FullName.Substring($repoRoot.Length + 1))
    }
  }
}

if ($bad.Count -gt 0) {
  Write-Host "编码校验失败：以下 $($bad.Count) 个文件不是 UTF-8 编码：" -ForegroundColor Red
  foreach ($p in $bad) { Write-Host "  $p" -ForegroundColor Red }
  $exitCode = 1
} else {
  Write-Host "编码校验通过：$total 个文件均为 UTF-8。" -ForegroundColor Green
}
exit $exitCode
