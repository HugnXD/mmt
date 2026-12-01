$ErrorActionPreference = "Stop"


function Wait-HttpReady {
    param(
        [string]$Name,
        [string]$Url,
        [int]$TimeoutSeconds = 15
    )

    $deadline = (Get-Date).AddSeconds($TimeoutSeconds)

    while ((Get-Date) -lt $deadline) {
        $statusCode = curl.exe -s -o NUL -w "%{http_code}" $Url

        if (($LASTEXITCODE -eq 0) -and ($statusCode -eq "200")) {
            Write-Host "[PASS] $Name ready" -ForegroundColor Green
            return
        }

        Start-Sleep -Milliseconds 250
    }

    Write-Host "[FAIL] $Name did not become ready within $TimeoutSeconds seconds" -ForegroundColor Red
    exit 1
}

function Require-Contains {
    param(
        [string]$Name,
        [string]$Text,
        [string]$Expected
    )

    if ($Text -notmatch [regex]::Escape($Expected)) {
        Write-Host "[FAIL] $Name" -ForegroundColor Red
        Write-Host "Expected: $Expected"
        Write-Host $Text
        exit 1
    }

    Write-Host "[PASS] $Name" -ForegroundColor Green
}

Write-Host "=== MODULE 1 FINAL E2E ===" -ForegroundColor Cyan

Write-Host "`n[1] Validate Docker Compose"
docker compose config | Out-Null
if ($LASTEXITCODE -ne 0) {
    Write-Host "[FAIL] docker compose config" -ForegroundColor Red
    exit 1
}
Write-Host "[PASS] docker compose config" -ForegroundColor Green

Write-Host "`n[2] Start services"
docker compose up -d
if ($LASTEXITCODE -ne 0) {
    Write-Host "[FAIL] docker compose up -d" -ForegroundColor Red
    exit 1
}
Start-Sleep -Seconds 3

Write-Host "`n[3] Dynamic config / Module 3"
$m3 = curl.exe -s http://localhost:8193/api/sites
Require-Contains "Module 3 config document" $m3 '"sites"'

Write-Host "`n[4] Path routing"
$google = curl.exe -s -D - -o NUL "http://localhost/google/search?q=traefik"
Require-Contains "Google site" $google "X-Module1-Site-Id: site_google"
Require-Contains "Google path match" $google "X-Module1-Match-Type: path"

Write-Host "`n[5] Host routing"
$hostRoute = curl.exe -s -D - -o NUL -H "Host: github.local" "http://localhost/repos/openai"
Require-Contains "GitHub host site" $hostRoute "X-Module1-Site-Id: site_github"
Require-Contains "Host match" $hostRoute "X-Module1-Match-Type: host"

Write-Host "`n[6] Contract A"
$contract = curl.exe -s -D - -o NUL "http://localhost/google/search?q=traefik"
Require-Contains "Contract A processed" $contract "X-Module1-Interception: processed"
Require-Contains "Module 2 modified response" $contract "X-Proxied-By: My-MultiSite-Proxy"
$contractBody = curl.exe -s "http://localhost/google/search?q=traefik"
Require-Contains "Contract A proxy_base_url" $contractBody '"proxy_base_url": "http://localhost"' 

Write-Host "`n[7] Asset Proxy / CORS"
$asset = curl.exe -s -D - -o NUL "http://localhost/__proxy_asset?site_id=site_google&url=http%3A%2F%2Fm1_mock_cdn%3A8080%2Fassets%2Fapp.css"
Require-Contains "Asset Proxy" $asset "X-Module1-Asset-Proxy: active"
Require-Contains "Asset CORS" $asset "Access-Control-Allow-Origin: *"

$preflight = curl.exe -s -D - -o NUL -X OPTIONS "http://localhost/__proxy_asset"
Require-Contains "CORS preflight" $preflight "204 No Content"

Write-Host "`n[8] Large response / performance"
$large = curl.exe -s -D - -o NUL "http://localhost/google/large?bytes=2097152"
Require-Contains "Large intercepted response" $large "X-Module1-Interception: skipped-size-limit"

$largeDocs = curl.exe -s -D - -o NUL "http://localhost/docs/large?bytes=5242880"
Require-Contains "5 MiB response" $largeDocs "Content-Length: 5242880"
Require-Contains "Docs interception disabled" $largeDocs "X-Module1-Interception: disabled"

Write-Host "`n[9] FlareSolverr"
$flare = curl.exe -s -D - -o NUL "http://localhost/flare/challenge?page=1"
Require-Contains "FlareSolverr used" $flare "X-Module1-Flaresolverr: used"
Require-Contains "Flare site" $flare "X-Module1-Site-Id: site_flare"

$docs = curl.exe -s -D - -o NUL "http://localhost/docs/guide"
Require-Contains "Normal site bypasses FlareSolverr" $docs "X-Module1-Flaresolverr: bypass"

Write-Host "`n[10] Contract A fail-open"
docker compose stop m1_mock_module2 | Out-Null
Start-Sleep -Seconds 1
$fallback = curl.exe -s -D - -o NUL "http://localhost/google/search?q=traefik"
Require-Contains "Module 2 fail-open" $fallback "X-Module1-Interception: fallback"
docker compose start m1_mock_module2 | Out-Null
Wait-HttpReady "Module 2" "http://localhost:8194/health" 15

Write-Host "`n[11] Contract A timeout boundary"
$delay6 = curl.exe -sS -X POST "http://localhost:8194/control/delay?ms=6000"
Require-Contains "Set Module 2 delay to 6s" $delay6 '"delay_ms": 6000'
$slowProcessed = curl.exe -s -D - -o NUL "http://localhost/google/search?q=slow6"
Require-Contains "6s Module 2 response is processed" $slowProcessed "X-Module1-Interception: processed"

$delay11 = curl.exe -sS -X POST "http://localhost:8194/control/delay?ms=11000"
Require-Contains "Set Module 2 delay to 11s" $delay11 '"delay_ms": 11000'
$slowFallback = curl.exe -s -D - -o NUL "http://localhost/google/search?q=slow11"
Require-Contains "11s Module 2 response times out and falls back" $slowFallback "X-Module1-Interception: fallback"

curl.exe -sS -X POST "http://localhost:8194/control/delay?ms=0" | Out-Null

Write-Host "`n=== ALL MODULE 1 E2E CHECKS PASSED ===" -ForegroundColor Green
