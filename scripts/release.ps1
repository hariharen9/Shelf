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

$localExists = [bool](git tag -l $tag)
$remoteExists = [bool](git ls-remote --tags origin "refs/tags/$tag")
$retag = $false
if ($localExists -or $remoteExists) {
    $ans = Read-Host "Tag $tag already exists. Retag and force-push? (y/N)"
    if ($ans -notmatch '^(y|yes)$') {
        Write-Host "Aborted." -ForegroundColor Yellow
        exit 0
    }
    $retag = $true
}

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
git diff --cached --quiet
if ($LASTEXITCODE -ne 0) {
    git commit -m "chore: bump release version to $tag"
    if ($LASTEXITCODE -ne 0) { exit $LASTEXITCODE }
}

if ($retag) {
    git tag -f $tag
    if ($LASTEXITCODE -ne 0) { exit $LASTEXITCODE }
    git push origin master
    if ($LASTEXITCODE -ne 0) { exit $LASTEXITCODE }
    git push --force origin $tag
    if ($LASTEXITCODE -ne 0) { exit $LASTEXITCODE }
} else {
    git tag $tag
    if ($LASTEXITCODE -ne 0) { exit $LASTEXITCODE }
    git push origin master
    if ($LASTEXITCODE -ne 0) { exit $LASTEXITCODE }
    git push origin $tag
    if ($LASTEXITCODE -ne 0) { exit $LASTEXITCODE }
}

Write-Host "Released $tag! GitHub Actions is now building all platform artifacts." -ForegroundColor Green
