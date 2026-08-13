<#
.SYNOPSIS
  注释语言校验脚本（Windows PowerShell 版）。
.DESCRIPTION
  扫描 .go/.ts/.tsx 文档注释的"块首行"，若该行不含任何 CJK 字符，
  且含 >=2 个连续英文单词，且这些单词不全在技术术语白名单内，则告警。
  告警为 warning 级别，始终返回 0（不阻断），供开发者人工确认。
  排除 node_modules / vendor / 测试文件。
.PARAMETER Roots
  待扫描的顶层目录（相对仓库根），默认 backend、admin。
.EXAMPLE
  pwsh -File scripts/check-comment-language.ps1
#>
[CmdletBinding()]
param(
  [string[]]$Roots = @('backend', 'admin')
)

$ErrorActionPreference = 'SilentlyContinue'

# 技术术语白名单（比较时统一转大写）
$Whitelist = @(
  'API','SDK','HTTP','HTTPS','JSON','JWT','BM25','RRF','OAUTH','URL','ID','UUID',
  'SQL','DB','REDIS','MILVUS','GORM','CSP','XSS','CSRF','CSS','HTML','JS','TS','TSX',
  'CPU','MEM','QPS','TPS','P99','P95','ETCD','GRPC','RPC','TCP','UDP','TLS','SSL',
  'CDN','DNS','VPN','SSH','RAM','GC','TTL','LRU','MRU','BIO','NIO','IO','FS','OS',
  'K8S','CRD','CRON','TOML','YAML','XML','CSV','PDF','PNG','JPG','JPEG','GIF','SVG',
  'POST','GET','PUT','DELETE','PATCH','REST','EOF','PID','UID','GID','JWT','WAF'
) | Sort-Object -Unique

# CJK 统一表意字符范围
$cjkPattern = '[\u4e00-\u9fff]'
$wordPattern = '[A-Za-z][A-Za-z0-9''-]*'

$repoRoot = Split-Path -Parent $PSScriptRoot
$warnings = New-Object System.Collections.Generic.List[object]
$scanned = 0

# 提取一个文件中每个注释块的"首行"文本（已去除注释符号）
function Get-CommentFirstLines {
  param([string]$Path)
  $lines = Get-Content -LiteralPath $Path -Encoding UTF8
  $result = New-Object System.Collections.Generic.List[string]
  $prevSlash = $false
  $inBlock = $false
  foreach ($raw in $lines) {
    $t = $raw.TrimStart()
    if ($t.StartsWith('//')) {
      if (-not $prevSlash) {
        $c = $t -replace '^//\s?', ''
        $result.Add($c)
      }
      $prevSlash = $true
      continue
    }
    $prevSlash = $false
    if ($t.StartsWith('/*')) {
      $c = $t -replace '^/\*+\s?', ''
      $c = $c -replace '\*+/\s*$', ''
      if ($c -ne '') { $result.Add($c) }
      $inBlock = -not ($t -match '\*/')
      continue
    }
    if ($inBlock) {
      if ($t -match '\*/') { $inBlock = $false }
      continue
    }
  }
  return $result
}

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
    $firstLines = Get-CommentFirstLines -Path $f.FullName
    foreach ($fl in $firstLines) {
      $scanned++
      # 含 CJK 字符则视为中文注释，放行
      if ($fl -match $cjkPattern) { continue }
      $words = [regex]::Matches($fl, $wordPattern) | ForEach-Object { $_.Value }
      if ($words.Count -lt 2) { continue }
      # 全部单词都在白名单则放行
      $allWhite = $true
      foreach ($w in $words) {
        if ($Whitelist -notcontains $w.ToUpper()) { $allWhite = $false; break }
      }
      if ($allWhite) { continue }
      $warnings.Add([PSCustomObject]@{
        File = $f.FullName.Substring($repoRoot.Length + 1)
        Line = $fl
      })
    }
  }
}

if ($warnings.Count -gt 0) {
  Write-Host "注释语言告警（warning，不阻断）：以下文档注释首行疑似为英文，建议改为中文：" -ForegroundColor Yellow
  foreach ($w in $warnings) {
    Write-Host ("  {0}: {1}" -f $w.File, $w.Line) -ForegroundColor Yellow
  }
  Write-Host "共 $($warnings.Count) 条告警（扫描 $scanned 条注释首行）。" -ForegroundColor Yellow
} else {
  Write-Host "注释语言校验通过（扫描 $scanned 条注释首行）。" -ForegroundColor Green
}
# 告警不阻断，始终返回 0
exit 0
