param([switch]$Force)
$ErrorActionPreference = 'Stop'
$root = Split-Path $PSScriptRoot
$dest = Join-Path $root '.env.lite'
if ((Test-Path -LiteralPath $dest) -and !$Force) { Write-Output '保留已有 .env.lite'; return }
$rng = [Security.Cryptography.RandomNumberGenerator]::Create()
function New-Hex([int]$size) {
    $buf = New-Object byte[] $size
    $rng.GetBytes($buf)
    return [BitConverter]::ToString($buf).Replace('-','').ToLowerInvariant()
}
$tmp = Join-Path $root ('.env.lite.tmp.' + [guid]::NewGuid())
try {
    $lines = foreach ($line in [IO.File]::ReadAllLines((Join-Path $root '.env.lite.example'))) {
        switch -Regex ($line) {
            '^MODEL_CREDENTIAL_ENCRYPTION_KEY=$' { $line + (New-Hex 16); break }
            '^BOOTSTRAP_ADMIN_PASSWORD=$' { $line + 'Aa9' + (New-Hex 24); break }
            '^(JWT_SECRET|RAG_ACCESS_TOKEN|DB_PASSWORD|REDIS_PASSWORD)=$' { $line + (New-Hex 32); break }
            default { $line }
        }
    }
    [IO.File]::WriteAllLines($tmp, [string[]]$lines, [Text.UTF8Encoding]::new($false))
    if ($Force -and [IO.File]::Exists($dest)) { [IO.File]::Replace($tmp,$dest,($tmp+'.bak')); [IO.File]::Delete($tmp+'.bak') }
    else { [IO.File]::Move($tmp,$dest) }
} finally {
    $rng.Dispose()
    [IO.File]::Delete($tmp)
}
Write-Output '请在 .env.lite 填写两组模型凭证，然后执行 docker compose --env-file .env.lite -f docker-compose.lite.yml up -d --build。'
