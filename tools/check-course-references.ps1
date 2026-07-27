param(
    [string]$CourseRoot = "docs/course"
)

$ErrorActionPreference = "Stop"
$repoRoot = (Resolve-Path (Join-Path $PSScriptRoot "..")).Path
$coursePath = (Resolve-Path (Join-Path $repoRoot $CourseRoot)).Path
$files = Get-ChildItem -LiteralPath $coursePath -Recurse -File -Filter "*.md"

$removedPrefixes = @(
    "backend/internal/milvus/evaluation/",
    "backend/internal/service/kb/eval_execution.go",
    "backend/internal/rag/experiment/",
    "backend/internal/rag/release/",
    "backend/internal/rag/phase3/",
    "backend/internal/rag/phase3admin/"
)

$errors = [System.Collections.Generic.List[string]]::new()
$warnings = [System.Collections.Generic.List[string]]::new()
$pathMentions = 0
$contextMentions = 0

function Add-ReferenceError {
    param([string]$File, [int]$Line, [string]$Message)
    $relative = $File.Substring($repoRoot.Length).TrimStart([char]92, [char]47).Replace([char]92, [char]47)
    $errors.Add("${relative}:${Line}: $Message")
}

foreach ($file in $files) {
    $lines = Get-Content -LiteralPath $file.FullName -Encoding UTF8
    $mermaidFenceCount = 0

    for ($index = 0; $index -lt $lines.Count; $index++) {
        $line = $lines[$index]
        $lineNumber = $index + 1

        if ($line -match '^```mermaid\s*$') {
            $mermaidFenceCount++
        }
        if ($line -match 'backend/internal/contexts/') {
            $contextMentions++
        }

        foreach ($prefix in $removedPrefixes) {
            if ($line.IndexOf($prefix, [System.StringComparison]::OrdinalIgnoreCase) -ge 0) {
                Add-ReferenceError $file.FullName $lineNumber "Removed pre-DDD path is still referenced: $prefix"
            }
        }

        # Validate repository file paths with explicit roots and file extensions.
        # Routes, external examples, and teaching pseudo-paths are intentionally excluded.
        $matches = [regex]::Matches($line, '(?<![A-Za-z0-9_./-])(?<path>(?:backend|admin|deploy|tools)/[A-Za-z0-9_./\-]+\.(?:go|ya?ml|json|md|sh|ps1|sql|proto|ts|tsx))(?![A-Za-z0-9_.-])')
        foreach ($match in $matches) {
            $pathMentions++
            $relativePath = $match.Groups['path'].Value.Replace('/', [System.IO.Path]::DirectorySeparatorChar)
            $absolutePath = Join-Path $repoRoot $relativePath
            if (-not (Test-Path -LiteralPath $absolutePath -PathType Leaf)) {
                Add-ReferenceError $file.FullName $lineNumber "Repository file does not exist: $($match.Groups['path'].Value)"
            }
        }

        # Resolve local Markdown links from the directory containing the document.
        $linkMatches = [regex]::Matches($line, '\[[^\]]+\]\((?<target>[^)]+)\)')
        foreach ($match in $linkMatches) {
            $target = $match.Groups['target'].Value.Trim().Trim('<', '>')
            if ($target -match '^(?:https?://|mailto:|#)' -or $target -eq '') {
                continue
            }
            $targetPath = ($target -split '#', 2)[0]
            if ($targetPath -eq '') {
                continue
            }
            $resolvedTarget = Join-Path $file.DirectoryName ([uri]::UnescapeDataString($targetPath).Replace('/', [System.IO.Path]::DirectorySeparatorChar))
            if (-not (Test-Path -LiteralPath $resolvedTarget)) {
                Add-ReferenceError $file.FullName $lineNumber "Local Markdown link does not exist: $target"
            }
        }
    }

    if ($mermaidFenceCount -lt 2) {
        $relative = $file.FullName.Substring($repoRoot.Length).TrimStart([char]92, [char]47).Replace([char]92, [char]47)
        $warnings.Add("${relative}: Mermaid diagram count is $mermaidFenceCount; course guidance recommends at least 2")
    }
}

Write-Host "Course files: $($files.Count)"
Write-Host "Repository path mentions checked: $pathMentions"
Write-Host "DDD context mention lines: $contextMentions"
Write-Host "Warnings: $($warnings.Count)"
foreach ($warning in $warnings) {
    Write-Warning $warning
}

if ($errors.Count -gt 0) {
    Write-Host "Errors: $($errors.Count)" -ForegroundColor Red
    foreach ($item in $errors) {
        Write-Host $item -ForegroundColor Red
    }
    exit 1
}

Write-Host "Errors: 0" -ForegroundColor Green
Write-Host "Course reference check passed." -ForegroundColor Green
