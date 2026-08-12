<#
.SYNOPSIS
  统一 lint 串联脚本（Windows PowerShell 版）。
.DESCRIPTION
  串联检查项（DOC-01 / ARCH-03 / ARCH-05 配套）：
    1. go vet ./...                      后端基础静态检查
    2. revive -config revive.toml ./...   后端导出符号 / package 注释 lint（DOC-01）
    3. next lint / npx eslint             前端 ESLint（探测式启用 jsdoc/require-jsdoc，需 eslint-plugin-jsdoc，DOC-01）
    4. check-comment-language.ps1         注释语言校验（中文，DOC-01）
    5. check-utf8.ps1                     UTF-8 编码校验（防乱码，DOC-01）
  灰度策略：
    - 默认灰度模式：go vet/revive/eslint/注释语言 失败仅告警不阻断（exit 0）；
      仅 UTF-8 编码失败视为硬错误 exit 1（乱码必须阻断）。
    - -Strict 模式：任一 lint 项失败都 exit 1，用于存量清理完成后转为 CI 硬门禁。
    - 工具未安装时跳过对应步骤并提示，不视为失败。
.PARAMETER Strict
  严格模式开关，任一 lint 项失败即返回非零退出码。
.EXAMPLE
  pwsh -File scripts/lint-all.ps1
.EXAMPLE
  pwsh -File scripts/lint-all.ps1 -Strict
#>
[CmdletBinding()]
param(
  [switch]$Strict
)

$ErrorActionPreference = 'Continue'
$repoRoot = Split-Path -Parent (Split-Path -Parent $MyInvocation.MyCommand.Path)
$scriptsDir = Join-Path $repoRoot 'scripts'
$backendDir = Join-Path $repoRoot 'backend'
$adminDir = Join-Path $repoRoot 'admin'

$lintFailures = 0
$utf8Failed = 0
$skipped = New-Object System.Collections.Generic.List[string]

function Invoke-Step {
  param([string]$Name, [scriptblock]$Action)
  Write-Host "==============================" -ForegroundColor Cyan
  Write-Host "[lint-all] 步骤：$Name" -ForegroundColor Cyan
  Write-Host "==============================" -ForegroundColor Cyan
  & $Action
  $rc = $LASTEXITCODE
  if ($rc -ne 0) {
    Write-Host "[lint-all] ⚠ 步骤 [$Name] 返回非零退出码 $rc" -ForegroundColor Yellow
  }
  return $rc
}

# ---------- 步骤 1：go vet ----------
$goCmd = Get-Command go -ErrorAction SilentlyContinue
if ($goCmd -and (Test-Path -LiteralPath $backendDir)) {
  $rc = Invoke-Step 'go vet' { Push-Location $backendDir; go vet ./...; Pop-Location }
  if ($rc -eq 0) { Write-Host '[lint-all] go vet 通过' -ForegroundColor Green }
  else { $lintFailures++ }
} else {
  $skipped.Add('go vet（未安装 go 或无 backend 目录）')
}

# ---------- 步骤 2：revive ----------
$reviveCmd = Get-Command revive -ErrorAction SilentlyContinue
$reviveToml = Join-Path $backendDir 'revive.toml'
if ($reviveCmd -and (Test-Path -LiteralPath $reviveToml)) {
  $rc = Invoke-Step 'revive' { Push-Location $backendDir; revive -config revive.toml ./...; Pop-Location }
  if ($rc -eq 0) { Write-Host '[lint-all] revive 通过' -ForegroundColor Green }
  else { $lintFailures++ }
} else {
  $skipped.Add('revive（未安装 revive 或无 revive.toml；安装：go install github.com/mgechev/revive@latest）')
}

# ---------- 步骤 3：ESLint（next lint） ----------
$nodeModules = Join-Path $adminDir 'node_modules'
$npxCmd = Get-Command npx -ErrorAction SilentlyContinue
if ((Test-Path -LiteralPath $nodeModules) -and $npxCmd) {
  $rc = Invoke-Step 'eslint (next lint)' { Push-Location $adminDir; npx --no-install next lint; Pop-Location }
  if ($rc -eq 0) { Write-Host '[lint-all] ESLint 通过' -ForegroundColor Green }
  else { $lintFailures++ }
} else {
  $skipped.Add('eslint（admin 依赖未安装或无 npx；安装：cd admin && npm install）')
}

# ---------- 步骤 4：注释语言校验 ----------
$commentScript = Join-Path $scriptsDir 'check-comment-language.ps1'
if (Test-Path -LiteralPath $commentScript) {
  # 注释语言脚本始终 exit 0（warning 不阻断），同进程调用兼容 PS 5.1 / PS 7+
  Invoke-Step '注释语言校验' { & $commentScript }
  Write-Host '[lint-all] 注释语言校验完成（warning 不阻断）' -ForegroundColor Green
} else {
  $skipped.Add('注释语言校验（缺 scripts/check-comment-language.ps1）')
}

# ---------- 步骤 5：UTF-8 编码校验 ----------
$utf8Script = Join-Path $scriptsDir 'check-utf8.ps1'
if (Test-Path -LiteralPath $utf8Script) {
  $rc = Invoke-Step 'UTF-8 编码校验' { & $utf8Script }
  if ($rc -eq 0) { Write-Host '[lint-all] UTF-8 编码校验通过' -ForegroundColor Green }
  else { $utf8Failed = 1 }
} else {
  $skipped.Add('UTF-8 编码校验（缺 scripts/check-utf8.ps1）')
}

# ---------- 汇总 ----------
Write-Host ''
Write-Host '==============================' -ForegroundColor Cyan
Write-Host '[lint-all] 汇总' -ForegroundColor Cyan
Write-Host '==============================' -ForegroundColor Cyan
if ($skipped.Count -gt 0) {
  Write-Host '跳过的步骤：'
  foreach ($s in $skipped) { Write-Host "  - $s" }
}
Write-Host "lint 项失败数（go vet/revive/eslint）：$lintFailures"
Write-Host "UTF-8 编码失败：$utf8Failed"

if ($utf8Failed -eq 1) {
  Write-Host '[lint-all] ✘ UTF-8 编码校验失败，视为硬错误，exit 1（即使灰度模式也阻断）' -ForegroundColor Red
  exit 1
}

if ($Strict -and $lintFailures -gt 0) {
  Write-Host "[lint-all] ✘ 严格模式下 lint 项失败 $lintFailures 个，exit 1" -ForegroundColor Red
  exit 1
}

if (-not $Strict -and $lintFailures -gt 0) {
  Write-Host '[lint-all] ⚠ 灰度模式：lint 项存在失败但不阻断（待存量清理后改 -Strict 转硬门禁）' -ForegroundColor Yellow
} else {
  Write-Host '[lint-all] ✓ 全部通过' -ForegroundColor Green
}
exit 0
