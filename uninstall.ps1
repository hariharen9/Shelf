<#
.SYNOPSIS
    Uninstalls Shelf from the current user profile.
#>
param(
    [switch]$PurgeData
)

$ErrorActionPreference = "SilentlyContinue"

Get-Process -Name "Shelf" | Stop-Process -Force
Start-Sleep -Milliseconds 300

Remove-Item (Join-Path $env:APPDATA "Microsoft\Windows\Start Menu\Programs\Shelf.lnk") -Force
Remove-Item (Join-Path ([Environment]::GetFolderPath("Desktop")) "Shelf.lnk") -Force
Remove-Item (Join-Path $env:APPDATA "Microsoft\Windows\SendTo\Shelf.lnk") -Force

Remove-ItemProperty -Path "HKCU:\Software\Microsoft\Windows\CurrentVersion\Run" -Name "Shelf"
Remove-Item -Path "HKCU:\Software\Microsoft\Windows\CurrentVersion\Uninstall\Shelf" -Recurse -Force

$installDir = Join-Path $env:LOCALAPPDATA "Programs\Shelf"
if (Test-Path $installDir) {
    Remove-Item $installDir -Recurse -Force
}

if ($PurgeData) {
    $dataDir = Join-Path $env:APPDATA "Shelf"
    if (Test-Path $dataDir) {
        Remove-Item $dataDir -Recurse -Force
    }
}

Write-Host "Shelf has been uninstalled." -ForegroundColor Yellow
