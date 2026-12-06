<#
.SYNOPSIS
    Regenerates the PWA icons from assets/icon-nobg.png.
#>
param(
    [string]$Source = (Join-Path $PSScriptRoot "..\assets\icon-nobg.png")
)

$ErrorActionPreference = "Stop"
Add-Type -AssemblyName System.Drawing

$script:src = [System.Drawing.Image]::FromFile((Resolve-Path $Source))

function Save-Icon {
    param([int]$Size, [string]$Path, [string]$Backdrop, [double]$Scale = 1.0)

    $bmp = New-Object System.Drawing.Bitmap($Size, $Size)
    $g = [System.Drawing.Graphics]::FromImage($bmp)
    try {
        $g.InterpolationMode = [System.Drawing.Drawing2D.InterpolationMode]::HighQualityBicubic
        $g.SmoothingMode = [System.Drawing.Drawing2D.SmoothingMode]::HighQuality
        $g.PixelOffsetMode = [System.Drawing.Drawing2D.PixelOffsetMode]::HighQuality
        $g.Clear([System.Drawing.ColorTranslator]::FromHtml($Backdrop))

        $inner = [int][Math]::Round($Size * $Scale)
        $off = [int](($Size - $inner) / 2)
        $g.DrawImage($script:src, $off, $off, $inner, $inner)
    } finally {
        $g.Dispose()
    }
    $bmp.Save($Path, [System.Drawing.Imaging.ImageFormat]::Png)
    $bmp.Dispose()
    Write-Host ("wrote {0} ({1}x{1})" -f (Split-Path $Path -Leaf), $Size)
}

try {
    $pwaDir = Join-Path $PSScriptRoot "..\web\pwa"
    New-Item -ItemType Directory -Force -Path $pwaDir | Out-Null

    Save-Icon -Size 192 -Path (Join-Path $pwaDir "icon-192.png") -Backdrop "#0b0b0a"
    Save-Icon -Size 512 -Path (Join-Path $pwaDir "icon-512.png") -Backdrop "#0b0b0a"
    # Maskable icons must keep their content inside the central 80% safe zone.
    Save-Icon -Size 512 -Path (Join-Path $pwaDir "icon-maskable-512.png") -Backdrop "#0b0b0a" -Scale 0.78
    # iOS ignores manifest icons and wants a 180px apple-touch-icon without alpha.
    Save-Icon -Size 180 -Path (Join-Path $pwaDir "apple-touch-icon.png") -Backdrop "#0b0b0a"
} finally {
    $script:src.Dispose()
}
