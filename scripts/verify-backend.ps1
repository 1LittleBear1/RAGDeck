$ErrorActionPreference = 'Stop'
Push-Location (Join-Path $PSScriptRoot '../backend')
try {
    go vet ./...
    if ($LASTEXITCODE) { exit $LASTEXITCODE }
    go test -short ./...
    if ($LASTEXITCODE) { exit $LASTEXITCODE }
    go test -count=3 ./cmd/rag-mcp-server/...
    if ($LASTEXITCODE) { exit $LASTEXITCODE }
    $packages = @(go list ./internal/...)
    if ($LASTEXITCODE) { exit $LASTEXITCODE }
    $domains = @($packages | Where-Object { $_ -match '/domain(/|$)' })
    if (!$domains.Count) { throw 'No domain packages found' }
    $external = @(go list -deps -f '{{if not .Standard}}{{.ImportPath}}{{end}}' @domains)
    if ($LASTEXITCODE) { exit $LASTEXITCODE }
    $forbidden = @($external | Where-Object { $_ -and $_ -notin $domains })
    if ($forbidden.Count) { throw "Unexpected domain dependencies: $forbidden" }
    Write-Output "Domain dependency check passed ($($domains.Count) packages)"
} finally {
    Pop-Location
}
