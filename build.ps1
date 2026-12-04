<#
.SYNOPSIS
    Builds Shelf.exe (Windows tray/desktop app) and shelf-cli.exe into .\dist\
#>
$ErrorActionPreference = "Stop"

$dist = Join-Path $PSScriptRoot "dist"
New-Item -ItemType Directory -Force -Path $dist | Out-Null

Write-Host "Building Shelf.exe (Windows app)..." -ForegroundColor Cyan
go build -ldflags="-s -w -H windowsgui" -o (Join-Path $dist "Shelf.exe") ./cmd/shelf-desktop
if ($LASTEXITCODE -ne 0) { exit $LASTEXITCODE }

Write-Host "Building shelf-cli.exe (CLI / TUI)..." -ForegroundColor Cyan
go build -ldflags="-s -w" -o (Join-Path $dist "shelf-cli.exe") ./cmd/shelf
if ($LASTEXITCODE -ne 0) { exit $LASTEXITCODE }

Write-Host "Exporting Shelf.ico..." -ForegroundColor Cyan
& (Join-Path $dist "Shelf.exe") -dump-icon (Join-Path $dist "Shelf.ico")
if ($LASTEXITCODE -ne 0) { exit $LASTEXITCODE }

Write-Host "`nDone! Output in .\dist\:" -ForegroundColor Green
Get-ChildItem $dist | Select-Object Name, @{N="Size";E={"{0:N1} MB" -f ($_.Length/1MB)}}
