<#
.SYNOPSIS
    Builds Shelf into .\dist\ (Windows app by default; add -Android or -All for APK & CLI).
#>
param(
    [switch]$Android,
    [switch]$All
)

$ErrorActionPreference = "Stop"

$root = Split-Path -Parent $PSScriptRoot
$dist = Join-Path $root "dist"
New-Item -ItemType Directory -Force -Path $dist | Out-Null
Push-Location $root
try {

# Stop running Shelf.exe so Windows doesn't lock dist\Shelf.exe (which creates Shelf.exe~).
$running = Get-Process -Name "Shelf" -ErrorAction SilentlyContinue | Where-Object { $_.Path -like "$dist*" }
if ($running) {
    Write-Host "Stopping running dist\Shelf.exe..." -ForegroundColor Yellow
    $running | Stop-Process -Force -ErrorAction SilentlyContinue
    Start-Sleep -Milliseconds 300
}
Remove-Item (Join-Path $dist "Shelf.exe~") -Force -ErrorAction SilentlyContinue

Write-Host "Building Shelf.exe (Windows desktop app)..." -ForegroundColor Cyan
go build -ldflags="-s -w -H windowsgui" -o (Join-Path $dist "Shelf.exe") ./cmd/shelf-desktop
if ($LASTEXITCODE -ne 0) { exit $LASTEXITCODE }

Write-Host "Exporting Shelf.ico..." -ForegroundColor Cyan
& (Join-Path $dist "Shelf.exe") -dump-icon (Join-Path $dist "Shelf.ico")
if ($LASTEXITCODE -ne 0) { exit $LASTEXITCODE }

if ($Android -or $All) {
    Write-Host "Building Shelf.apk (Android app)..." -ForegroundColor Cyan
    if (-not $env:JAVA_HOME -and (Test-Path "C:\Program Files\Android\Android Studio\jbr")) {
        $env:JAVA_HOME = "C:\Program Files\Android\Android Studio\jbr"
    }
    Push-Location (Join-Path $root "android")
    try {
        .\gradlew.bat assembleRelease --no-daemon
        if ($LASTEXITCODE -ne 0) { exit $LASTEXITCODE }
    } finally {
        Pop-Location
    }
    Copy-Item (Join-Path $root "android\app\build\outputs\apk\release\app-release.apk") (Join-Path $dist "Shelf.apk") -Force
}

if ($All) {
    Write-Host "Installing 'shelf' CLI (go install ./cmd/shelf)..." -ForegroundColor Cyan
    go install ./cmd/shelf
    if ($LASTEXITCODE -ne 0) { exit $LASTEXITCODE }
}

Write-Host "`nDone! Artifacts in .\dist\:" -ForegroundColor Green
Get-ChildItem $dist | Select-Object Name, @{N="Size";E={"{0:N1} MB" -f ($_.Length/1MB)}}
if ($All) {
    $gobin = go env GOPATH
    Write-Host "CLI installed to: $(Join-Path $gobin 'bin\shelf.exe')" -ForegroundColor Gray
}
} finally {
    Pop-Location
}
