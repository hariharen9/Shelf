<#
.SYNOPSIS
    All-in-one Windows installer & updater for Shelf (Desktop app, CLI, and Android APK).
.EXAMPLE
    irm https://raw.githubusercontent.com/hariharen9/Shelf/master/scripts/getShelf.ps1 | iex
#>
param(
    [switch]$NoStartup,
    [switch]$Desktop,
    [switch]$NoLaunch
)

$ErrorActionPreference = "Stop"
$ProgressPreference = "SilentlyContinue"
[Net.ServicePointManager]::SecurityProtocol = [Net.SecurityProtocolType]::Tls12

$repo = "hariharen9/Shelf"
$installDir = Join-Path $env:LOCALAPPDATA "Programs\Shelf"
$binDir = Join-Path $installDir "bin"

Write-Host ""
Write-Host "  Shelf Installer" -ForegroundColor DarkYellow
Write-Host "  Zero-cloud, pull-first Wi-Fi dropbox" -ForegroundColor DarkGray
Write-Host ""

# 1. Resolve latest release tag (graceful fallback if API rate-limited)
$tag = "latest"
$baseDl = "https://github.com/$repo/releases/latest/download"
try {
    $rel = Invoke-RestMethod -Uri "https://api.github.com/repos/$repo/releases/latest" -Headers @{ "User-Agent" = "Shelf-Installer" } -TimeoutSec 10
    if ($rel.tag_name) {
        $tag = $rel.tag_name
        $baseDl = "https://github.com/$repo/releases/download/$tag"
    }
} catch {}

Write-Host "  [1/4] Fetching Shelf ($tag)..." -ForegroundColor Cyan

# Stop running Shelf instances before replacing binaries
Get-Process -Name "Shelf" -ErrorAction SilentlyContinue | Stop-Process -Force -ErrorAction SilentlyContinue
Get-Process -Name "shelf" -ErrorAction SilentlyContinue | Stop-Process -Force -ErrorAction SilentlyContinue
Start-Sleep -Milliseconds 300

New-Item -ItemType Directory -Force -Path $installDir | Out-Null
New-Item -ItemType Directory -Force -Path $binDir | Out-Null

$exeDst = Join-Path $installDir "Shelf.exe"
$cliDst = Join-Path $binDir "shelf.exe"
$apkDst = Join-Path $installDir "Shelf.apk"
$icoDst = Join-Path $installDir "Shelf.ico"
$uninstDst = Join-Path $installDir "uninstall.ps1"

function Get-Asset($url, $dest, [switch]$Optional) {
    $tmp = "$dest.tmp"
    try {
        Invoke-WebRequest -Uri $url -OutFile $tmp -UseBasicParsing
        Move-Item -Force $tmp $dest
        return $true
    } catch {
        Remove-Item $tmp -Force -ErrorAction SilentlyContinue
        if ($Optional) { return $false }
        throw
    }
}

Write-Host "  [2/4] Downloading Desktop app, CLI & Android APK..." -ForegroundColor Cyan
Get-Asset "$baseDl/Shelf.exe" $exeDst | Out-Null
$hasApk = Get-Asset "$baseDl/Shelf.apk" $apkDst -Optional
$hasCli = Get-Asset "$baseDl/shelf-cli-windows-amd64.exe" $cliDst -Optional

# Extract Shelf.ico from Shelf.exe
try {
    & $exeDst -dump-icon $icoDst | Out-Null
} catch {}

# Download uninstall.ps1 for clean removal
Get-Asset "https://raw.githubusercontent.com/$repo/master/scripts/uninstall.ps1" $uninstDst -Optional | Out-Null

Write-Host "  [3/4] Configuring shortcuts, PATH & Windows startup..." -ForegroundColor Cyan

# Add bin\ to User PATH (idempotent)
if ($hasCli) {
    $userPath = [Environment]::GetEnvironmentVariable("Path", "User")
    $parts = @()
    if ($userPath) { $parts = $userPath.Split(";") | Where-Object { $_ -and $_.TrimEnd("\") -ne $binDir.TrimEnd("\") } }
    $newPath = ($parts + $binDir) -join ";"
    [Environment]::SetEnvironmentVariable("Path", $newPath, "User")
    if ($env:Path -notlike "*$binDir*") { $env:Path = "$binDir;$env:Path" }
}

$ws = New-Object -ComObject WScript.Shell

# Start Menu shortcut
$startMenu = Join-Path $env:APPDATA "Microsoft\Windows\Start Menu\Programs\Shelf.lnk"
$sc = $ws.CreateShortcut($startMenu)
$sc.TargetPath = $exeDst
$sc.WorkingDirectory = $installDir
if (Test-Path $icoDst) { $sc.IconLocation = $icoDst }
$sc.Description = "Shelf local-network portal"
$sc.Save()

# Explorer "Send to -> Shelf"
$sendToDir = Join-Path $env:APPDATA "Microsoft\Windows\SendTo"
if (Test-Path $sendToDir) {
    $st = $ws.CreateShortcut((Join-Path $sendToDir "Shelf.lnk"))
    $st.TargetPath = $exeDst
    $st.WorkingDirectory = $installDir
    $st.Arguments = "-send"
    if (Test-Path $icoDst) { $st.IconLocation = $icoDst }
    $st.Description = "Send files or folders to Shelf"
    $st.Save()
}

# Desktop shortcut (optional)
if ($Desktop) {
    $desk = Join-Path ([Environment]::GetFolderPath("Desktop")) "Shelf.lnk"
    $dsc = $ws.CreateShortcut($desk)
    $dsc.TargetPath = $exeDst
    $dsc.WorkingDirectory = $installDir
    if (Test-Path $icoDst) { $dsc.IconLocation = $icoDst }
    $dsc.Description = "Shelf local-network portal"
    $dsc.Save()
}

# Start with Windows (enabled by default; -NoStartup to opt out)
$runKey = "HKCU:\Software\Microsoft\Windows\CurrentVersion\Run"
if (-not $NoStartup) {
    New-Item -Path $runKey -Force | Out-Null
    Set-ItemProperty -Path $runKey -Name "Shelf" -Value "`"$exeDst`" -minimized"
} else {
    Remove-ItemProperty -Path $runKey -Name "Shelf" -ErrorAction SilentlyContinue
}

# Register in Windows Settings -> Installed Apps
$uninstKey = "HKCU:\Software\Microsoft\Windows\CurrentVersion\Uninstall\Shelf"
New-Item -Path $uninstKey -Force | Out-Null
Set-ItemProperty -Path $uninstKey -Name "DisplayName" -Value "Shelf"
Set-ItemProperty -Path $uninstKey -Name "Publisher" -Value "Hariharen"
Set-ItemProperty -Path $uninstKey -Name "DisplayVersion" -Value ($tag.TrimStart("v"))
Set-ItemProperty -Path $uninstKey -Name "InstallLocation" -Value $installDir
if (Test-Path $icoDst) { Set-ItemProperty -Path $uninstKey -Name "DisplayIcon" -Value $icoDst }
Set-ItemProperty -Path $uninstKey -Name "UninstallString" -Value "powershell.exe -NoProfile -ExecutionPolicy Bypass -File `"$uninstDst`""
Set-ItemProperty -Path $uninstKey -Name "NoModify" -Value 1 -Type DWord
Set-ItemProperty -Path $uninstKey -Name "NoRepair" -Value 1 -Type DWord

Write-Host "  [4/4] Finishing up..." -ForegroundColor Cyan
if (-not $NoLaunch) {
    Start-Process -FilePath $exeDst -WorkingDirectory $installDir
}

Write-Host ""
Write-Host "  Shelf ($tag) installed to $installDir" -ForegroundColor Green
Write-Host "  - Desktop app : Start Menu + Send to -> Shelf" -ForegroundColor Gray
if (-not $NoStartup) { Write-Host "  - Startup     : Enabled (minimized in tray)" -ForegroundColor Gray }
if ($hasCli) { Write-Host "  - CLI         : 'shelf' added to User PATH (open a new terminal)" -ForegroundColor Gray }
if ($hasApk) { Write-Host "  - Android APK : Bundled for instant LAN download at /Shelf.apk" -ForegroundColor Gray }
Write-Host "  - Hotkey      : Press Ctrl+Alt+V anywhere to paste clipboard to Shelf" -ForegroundColor Gray
Write-Host ""
