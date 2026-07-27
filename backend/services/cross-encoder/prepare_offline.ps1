# 本地预下载脚本 (Windows PowerShell)
# (实际上只是简单调用 Python 脚本
Write-Host "===============================================" -ForegroundColor Cyan
Write-Host "  开始预下载离线包" -ForegroundColor Cyan
Write-Host "===============================================" -ForegroundColor Cyan

$ScriptDir = Split-Path -Parent $MyInvocation.MyCommand.Path
$PythonScript = Join-Path $ScriptDir "prepare_offline.py"

Write-Host "`n调用 Python 脚本..."
python $PythonScript

if ($LASTEXITCODE -eq 0) {
    Write-Host "`n预下载成功!" -ForegroundColor Green
} else {
    Write-Host "`n预下载失败!" -ForegroundColor Red
    exit $LASTEXITCODE
}
