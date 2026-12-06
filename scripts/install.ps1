<#
.SYNOPSIS
    Builds and installs Shelf as a dedicated Windows app (Start Menu, Installed Apps, optional Desktop/Startup).
#>
param(
    [switch]$Desktop,
    [switch]$Startup,
    [switch]$SkipBuild,
    [switch]$Launch = $true
)

$ErrorActionPreference = "Stop"
$root = Split-Path -Parent $PSScriptRoot
$dist = Join-Path $root "dist"
$exeSrc = Join-Path $dist "Shelf.exe"

# Stop running Shelf.exe first so both dist\ and Programs\Shelf\ can be updated cleanly.
Get-Process -Name "Shelf" -ErrorAction SilentlyContinue | Stop-Process -Force -ErrorAction SilentlyContinue
Start-Sleep -Milliseconds 300

if (-not $SkipBuild -or -not (Test-Path $exeSrc)) {
    & (Join-Path $PSScriptRoot "build.ps1")
    if ($LASTEXITCODE -ne 0) { exit $LASTEXITCODE }
}

$installDir = Join-Path $env:LOCALAPPDATA "Programs\Shelf"
New-Item -ItemType Directory -Force -Path $installDir | Out-Null

$exeDst = Join-Path $installDir "Shelf.exe"
$icoDst = Join-Path $installDir "Shelf.ico"
$uninstDst = Join-Path $installDir "uninstall.ps1"

Copy-Item $exeSrc $exeDst -Force
Copy-Item (Join-Path $dist "Shelf.ico") $icoDst -Force
Copy-Item (Join-Path $PSScriptRoot "uninstall.ps1") $uninstDst -Force

# Start Menu shortcut
$startMenu = Join-Path $env:APPDATA "Microsoft\Windows\Start Menu\Programs\Shelf.lnk"
$ws = New-Object -ComObject WScript.Shell
$sc = $ws.CreateShortcut($startMenu)
$sc.TargetPath = $exeDst
$sc.WorkingDirectory = $installDir
$sc.IconLocation = $icoDst
$sc.Description = "Shelf local-network portal"
$sc.Save()

# Explorer "Send to -> Shelf" shortcut
$sendToDir = Join-Path $env:APPDATA "Microsoft\Windows\SendTo"
if (Test-Path $sendToDir) {
    $st = $ws.CreateShortcut((Join-Path $sendToDir "Shelf.lnk"))
    $st.TargetPath = $exeDst
    $st.WorkingDirectory = $installDir
    $st.Arguments = "-send"
    $st.IconLocation = $icoDst
    $st.Description = "Send files or folders to Shelf"
    $st.Save()
}

if ($Desktop) {
    $desk = Join-Path ([Environment]::GetFolderPath("Desktop")) "Shelf.lnk"
    $dsc = $ws.CreateShortcut($desk)
    $dsc.TargetPath = $exeDst
    $dsc.WorkingDirectory = $installDir
    $dsc.IconLocation = $icoDst
    $dsc.Description = "Shelf local-network portal"
    $dsc.Save()
}

if ($Startup) {
    $runKey = "HKCU:\Software\Microsoft\Windows\CurrentVersion\Run"
    New-Item -Path $runKey -Force | Out-Null
    Set-ItemProperty -Path $runKey -Name "Shelf" -Value "`"$exeDst`" -minimized"
}

# Register in Windows Settings -> Installed Apps
$uninstKey = "HKCU:\Software\Microsoft\Windows\CurrentVersion\Uninstall\Shelf"
New-Item -Path $uninstKey -Force | Out-Null
Set-ItemProperty -Path $uninstKey -Name "DisplayName" -Value "Shelf"
Set-ItemProperty -Path $uninstKey -Name "DisplayIcon" -Value $icoDst
Set-ItemProperty -Path $uninstKey -Name "Publisher" -Value "Hariharen"
Set-ItemProperty -Path $uninstKey -Name "URLInfoAbout" -Value "https://hariharen.space"
Set-ItemProperty -Path $uninstKey -Name "InstallLocation" -Value $installDir
Set-ItemProperty -Path $uninstKey -Name "NoModify" -Value 1 -Type DWord
Set-ItemProperty -Path $uninstKey -Name "NoRepair" -Value 1 -Type DWord
Set-ItemProperty -Path $uninstKey -Name "UninstallString" -Value "powershell.exe -NoProfile -ExecutionPolicy Bypass -File `"$uninstDst`""

Write-Host "`nShelf installed to $installDir" -ForegroundColor Green
Write-Host "Registered in Start Menu & Windows Installed Apps." -ForegroundColor Gray

if ($Launch) {
    Start-Process $exeDst
}
