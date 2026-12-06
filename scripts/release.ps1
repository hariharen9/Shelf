<#
.SYNOPSIS
    Cut a new Shelf release: runs checks, bumps fallback versions, commits, tags, and pushes.
.EXAMPLE
    .\scripts\release.ps1 1.1.0
#>
param(
    [Parameter(Mandatory = $true)]
    [ValidatePattern('^\d+\.\d+\.\d+$')]
    [string]$Version
)

$ErrorActionPreference = 'Stop'
$tag = "v$Version"

Write-Host "Running Go checks..." -ForegroundColor Cyan
go vet ./...
if ($LASTEXITCODE -ne 0) { exit $LASTEXITCODE }
go test ./...
if ($LASTEXITCODE -ne 0) { exit $LASTEXITCODE }

Write-Host "Updating fallback version strings to $Version..." -ForegroundColor Cyan
$parts = $Version.Split('.')
$code = [int]$parts[0] * 10000 + [int]$parts[1] * 100 + [int]$parts[2]

$gradlePath = "android\app\build.gradle.kts"
$gradle = Get-Content $gradlePath -Raw
$gradle = $gradle -replace '\?: \d+', "?: $code"
$gradle = $gradle -replace '\?: "\d+\.\d+\.\d+"', "?: `"$Version`""
Set-Content $gradlePath $gradle -NoNewline

$sitePath = "website\index.html"
$site = Get-Content $sitePath -Raw
$site = $site -replace 'v\d+\.\d+\.\d+', "v$Version"
Set-Content $sitePath $site -NoNewline

git add $gradlePath $sitePath
git commit -m "chore: bump release version to $tag"
git tag $tag
git push origin master
git push origin $tag

Write-Host "Released $tag! GitHub Actions is now building Shelf.exe, Shelf.apk, and Shelf-Setup.exe." -ForegroundColor Green
