<#
Visual regression check for the storefront (local Compose stack).

Compares every page of the live storefront (http://127.0.0.1:3000) with a
frozen baseline build (http://127.0.0.1:3001), screenshotted at the same
moment against the same data, at desktop and mobile widths.

  # 1. Freeze the current look as the baseline (the web image as it is now):
  powershell -File tests\visual-diff.ps1 -SetBaseline
  # 2. Change the storefront, rebuild it:  docker compose up -d --build web
  # 3. Compare:
  powershell -File tests\visual-diff.ps1

The baseline container is recreated before every comparison, so its page
cache holds the same data as the freshly rebuilt candidate. Differences are
written to tmp\visual-diff (report.md, and for each differing page the two
screenshots plus a diff image with changed pixels in red). Exit code 1 when a
page differs. -SignIn admin also covers /seller and /admin; -TrackPath adds a
tracking-link page (/orders/track?t=...).
#>
param(
    [switch]$SetBaseline,
    [ValidateSet("0", "1", "admin")][string]$SignIn = "1",
    [string]$TrackPath = "",
    [string]$OutDir = "tmp\visual-diff"
)
$ErrorActionPreference = "Stop"
$root = Split-Path -Parent $PSScriptRoot
Set-Location $root
$compose = @("--progress", "quiet", "-f", "docker-compose.yml", "-f", "docker-compose.visual.yml", "--profile", "visual")

if ($SetBaseline) {
    docker tag shopclass-web:latest shopclass-web:baseline
    if ($LASTEXITCODE -ne 0) { throw "could not tag shopclass-web:latest (build the web service first)" }
    Write-Host "Baseline set to the current web image."
}
docker image inspect shopclass-web:baseline *> $null
if ($LASTEXITCODE -ne 0) { throw "no baseline image yet: run with -SetBaseline first" }

docker compose @compose up -d --no-build --force-recreate --wait web-baseline | Out-Null
if ($LASTEXITCODE -ne 0) { throw "baseline storefront did not start" }

if (Test-Path $OutDir) { Remove-Item -Recurse -Force $OutDir }
$env:VISUAL_SIGN_IN = $SignIn
$env:VISUAL_TRACK_PATH = $TrackPath
node web\scripts\visual-diff.mjs $OutDir
exit $LASTEXITCODE
