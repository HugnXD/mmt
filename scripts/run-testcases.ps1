# Chạy tự động 20 testcase của Module 1 (TC01-TC20) và in PASS/FAIL.
#
# Cách dùng (mở PowerShell tại thư mục gốc dự án, Docker Desktop đang chạy):
#   docker compose up -d
#   powershell -ExecutionPolicy Bypass -File scripts\run-testcases.ps1
#   powershell -ExecutionPolicy Bypass -File scripts\run-testcases.ps1 -Only TC01,TC06
#
# Kết quả được lưu vào testcases\ket-qua-kiem-thu.csv (mở bằng Excel).
# Script tự sửa rồi khôi phục m1_mock_module3\sites.json và tự bật lại các container đã tắt.

param([string[]]$Only = @(), [string]$ProxyUrl = "http://localhost")

$ErrorActionPreference = "Continue"
$Root = Split-Path -Parent $PSScriptRoot
Set-Location $Root

$P = $ProxyUrl.TrimEnd("/")
$M2 = "http://localhost:8194"
$FLARE = "http://localhost:8196"
$CSS = "http%3A%2F%2Fm1_mock_cdn%3A8080%2Fassets%2Fapp.css"
$SitesFile = Join-Path $Root "m1_mock_module3\sites.json"
$Utf8NoBom = New-Object System.Text.UTF8Encoding $false
$OriginalSites = [IO.File]::ReadAllText($SitesFile)
$Results = New-Object System.Collections.ArrayList

# ---------------------------------------------------------------- helpers

function Invoke-Http {
    param([string]$Url, [string]$Method = "GET", [string[]]$Headers = @(), [string]$Data = "")
    $cargs = @("-s", "-i", "--max-time", "30", "-X", $Method)
    foreach ($h in $Headers) { $cargs += @("-H", $h) }
    if ($Data) { $cargs += @("-d", $Data) }
    $cargs += $Url
    $sw = [Diagnostics.Stopwatch]::StartNew()
    $raw = (& curl.exe @cargs) -join "`n"
    $sw.Stop()
    $idx = $raw.IndexOf("`n`n")
    if ($idx -ge 0) { $head = $raw.Substring(0, $idx); $body = $raw.Substring($idx + 2) }
    else { $head = $raw; $body = "" }
    $status = 0
    if ($head -match "^HTTP/\S+\s+(\d{3})") { $status = [int]$Matches[1] }
    return @{ Status = $status; Headers = $head; Body = $body; Seconds = $sw.Elapsed.TotalSeconds }
}

function Invoke-Download {
    param([string]$Url)
    $tmp = [IO.Path]::GetTempFileName()
    $size = & curl.exe -s --max-time 60 -D $tmp -o NUL -w "%{size_download}" $Url
    $head = Get-Content $tmp -Raw
    Remove-Item $tmp -Force
    $status = 0
    if ($head -match "^HTTP/\S+\s+(\d{3})") { $status = [int]$Matches[1] }
    return @{ Status = $status; Headers = $head; Size = [int64]$size }
}

function Get-Json([string]$Url) { return ((& curl.exe -s --max-time 10 $Url) -join "`n") | ConvertFrom-Json }

function Invoke-Quiet([string]$Command) { cmd /c "$Command >NUL 2>&1" | Out-Null }

function Expect([bool]$Cond, [string]$What) {
    if ($Cond) { [void]$script:Notes.Add($What) } else { [void]$script:Fails.Add($What) }
}

function Expect-Status($R, [int]$Code, [string]$Label = "") {
    Expect ($R.Status -eq $Code) "$Label HTTP $Code (thực tế: $($R.Status))".Trim()
}

function Get-HeaderValue($R, [string]$Name) {
    $m = [regex]::Match($R.Headers, "(?im)^" + [regex]::Escape($Name) + ":\s*(.*?)\s*$")
    if ($m.Success) { return $m.Groups[1].Value } else { return "" }
}

function Expect-Header($R, [string]$Name, [string]$Value) {
    $actual = Get-HeaderValue $R $Name
    Expect ($actual -eq $Value) "$Name`: $Value (thực tế: '$actual')"
}

function Expect-Body($R, [string]$Text) {
    Expect ($R.Body.Contains($Text)) "body chứa $Text"
}

function Expect-NoBody($R, [string]$Text) {
    Expect (-not $R.Body.Contains($Text)) "body KHÔNG chứa $Text"
}

function Wait-Until([scriptblock]$Cond, [int]$TimeoutSec = 15) {
    $deadline = (Get-Date).AddSeconds($TimeoutSec)
    while ((Get-Date) -lt $deadline) {
        if (& $Cond) { return $true }
        Start-Sleep -Milliseconds 500
    }
    return $false
}

function Update-Sites([scriptblock]$Mutate) {
    $doc = $OriginalSites | ConvertFrom-Json
    & $Mutate $doc
    [IO.File]::WriteAllText($SitesFile, ($doc | ConvertTo-Json -Depth 10), $Utf8NoBom)
}

function Restore-Sites {
    [IO.File]::WriteAllText($SitesFile, $OriginalSites, $Utf8NoBom)
    Start-Sleep -Seconds 6   # chờ poller (5 s) nạp lại cấu hình gốc
}

function Get-TraefikMemMiB {
    $usage = (& docker stats m1_proxy_core --no-stream --format "{{.MemUsage}}") -join ""
    if ($usage -match "^([\d.]+)\s*([KMG]i?B)") {
        $v = [double]::Parse($Matches[1], [Globalization.CultureInfo]::InvariantCulture)
        switch -regex ($Matches[2]) { "^K" { return $v / 1024 } "^G" { return $v * 1024 } default { return $v } }
    }
    return -1
}

function Run-TC {
    param([string]$Id, [string]$Owner, [string]$Title, [scriptblock]$Body, [scriptblock]$Cleanup = $null)
    if ($Only.Count -gt 0 -and $Only -notcontains $Id) { return }

    Write-Host "`n[$Id] ($Owner) $Title" -ForegroundColor Cyan
    $script:Fails = New-Object System.Collections.ArrayList
    $script:Notes = New-Object System.Collections.ArrayList
    $sw = [Diagnostics.Stopwatch]::StartNew()
    try { & $Body }
    catch { [void]$script:Fails.Add("Lỗi khi chạy: $($_.Exception.Message)") }
    finally {
        if ($Cleanup) {
            try { & $Cleanup } catch { Write-Host "  (lỗi khi dọn dẹp: $($_.Exception.Message))" -ForegroundColor Yellow }
        }
    }
    $sw.Stop()

    foreach ($n in $script:Notes) { Write-Host "  [ok] $n" -ForegroundColor DarkGreen }
    foreach ($f in $script:Fails) { Write-Host "  [X]  $f" -ForegroundColor Red }
    $passed = $script:Fails.Count -eq 0
    if ($passed) { Write-Host "  => PASS" -ForegroundColor Green } else { Write-Host "  => FAIL" -ForegroundColor Red }

    $detail = if ($passed) { $script:Notes -join "; " } else { "SAI: " + ($script:Fails -join "; ") }
    [void]$Results.Add([pscustomobject]@{
        "Mã TC"            = $Id
        "Người phụ trách"  = $Owner
        "Tên testcase"     = $Title
        "Trạng thái"       = if ($passed) { "PASS" } else { "FAIL" }
        "Kết quả thực tế"  = $detail
        "Thời gian (s)"    = [math]::Round($sw.Elapsed.TotalSeconds, 1)
    })
}

# ---------------------------------------------------------------- kiểm tra môi trường

Write-Host "=== MODULE 1 - CHẠY 20 TESTCASE ===" -ForegroundColor Cyan
$ready = Wait-Until { (& curl.exe -s -o NUL -w "%{http_code}" "$P/docs/guide") -eq "200" } 30
if (-not $ready) {
    Write-Host "Proxy chưa sẵn sàng tại $P. Hãy bật Docker Desktop và chạy: docker compose up -d" -ForegroundColor Red
    exit 1
}

# ================================================================ TV1 - Router

Run-TC "TC01" "TV1" "Định tuyến theo Path Prefix và cắt prefix" {
    $r = Invoke-Http "$P/google/search?q=traefik"
    Expect-Status $r 200
    Expect-Header $r "X-Module1-Site-Id" "site_google"
    Expect-Header $r "X-Module1-Match-Type" "path"
    Expect-Body $r '"upstream": "mock-google"'
    Expect-Body $r '"path": "/search"'
    Expect-Body $r '"query": "q=traefik"'
}

Run-TC "TC02" "TV1" "Định tuyến theo Host Header" {
    $r = Invoke-Http "$P/repos/demo" -Headers @("Host: github.local")
    Expect-Status $r 200
    Expect-Header $r "X-Module1-Site-Id" "site_github"
    Expect-Header $r "X-Module1-Match-Type" "host"
    Expect-Body $r '"upstream": "mock-github"'
    Expect-Body $r '"path": "/repos/demo"'
}

Run-TC "TC03" "TV1" "Định tuyến theo Port" {
    Update-Sites { param($d) ($d.sites | Where-Object { $_.site_id -eq "site_docs" }).ports = @(9090) }
    $ok = Wait-Until { (Get-HeaderValue (Invoke-Http "$P/guide" -Headers @("Host: unknown.local:9090")) "X-Module1-Site-Id") -eq "site_docs" }
    Expect $ok "cấu hình ports=[9090] được nạp trong 15 s"
    $r = Invoke-Http "$P/guide" -Headers @("Host: unknown.local:9090")
    Expect-Status $r 200
    Expect-Header $r "X-Module1-Site-Id" "site_docs"
    Expect-Header $r "X-Module1-Match-Type" "port"
} { Restore-Sites }

Run-TC "TC04" "TV1" "Thứ tự ưu tiên: Path Prefix thắng Host Header" {
    $r = Invoke-Http "$P/docs/guide" -Headers @("Host: github.local")
    Expect-Status $r 200
    Expect-Header $r "X-Module1-Site-Id" "site_docs"
    Expect-Header $r "X-Module1-Match-Type" "path"
}

Run-TC "TC05" "TV1" "Ranh giới prefix và request không khớp site nào" {
    foreach ($path in @("/googlefoo", "/unknown")) {
        $r = Invoke-Http "$P$path"
        Expect-Status $r 404 $path
        Expect-Body $r "module1: no site matched request"
    }
}

# ================================================================ TV2 - Asset Proxy

Run-TC "TC06" "TV2" "Tải CSS từ CDN ngoài qua /__proxy_asset" {
    $r = Invoke-Http "$P/__proxy_asset?site_id=site_google&url=$CSS"
    Expect-Status $r 200
    Expect-Header $r "Content-Type" "text/css; charset=utf-8"
    Expect-Header $r "X-Module1-Asset-Proxy" "active"
    Expect-Header $r "X-Module1-Asset-Site-Id" "site_google"
    Expect-Header $r "X-Module1-Asset-Source" "m1_mock_cdn"
    Expect-Header $r "Access-Control-Allow-Origin" "*"
    Expect-Header $r "Etag" '"module1-demo"'
    Expect-Body $r ".module1 { display: block; }"
}

Run-TC "TC07" "TV2" "CORS preflight (OPTIONS)" {
    $r = Invoke-Http "$P/__proxy_asset" -Method OPTIONS -Headers @("Origin: http://example.com")
    Expect-Status $r 204
    Expect-Header $r "Access-Control-Allow-Origin" "*"
    Expect-Header $r "Access-Control-Allow-Methods" "GET, HEAD, OPTIONS"
    Expect-Header $r "Access-Control-Max-Age" "600"
}

Run-TC "TC08" "TV2" "Chặn host không nằm trong allowlist (chống SSRF)" {
    foreach ($u in @("http%3A%2F%2Fevil.example%2Fx.js", "http%3A%2F%2Fm1_mock_module3%3A8080%2Fapi%2Fsites")) {
        $r = Invoke-Http "$P/__proxy_asset?site_id=site_google&url=$u"
        Expect-Status $r 400 ([uri]::UnescapeDataString($u))
        Expect-Body $r "module1: asset host is not allowed"
    }
}

Run-TC "TC09" "TV2" "Từ chối URL asset sai định dạng" {
    $cases = @(
        @("&url=file%3A%2F%2F%2Fetc%2Fpasswd", "asset url must use http or https"),
        @("&url=http%3A%2F%2Fadmin%40m1_mock_cdn%3A8080%2Fassets%2Fapp.css", "asset url userinfo is not allowed"),
        @("", "missing asset url")
    )
    foreach ($c in $cases) {
        $r = Invoke-Http "$P/__proxy_asset?site_id=site_google$($c[0])"
        Expect-Status $r 400 $c[1]
        Expect-Body $r $c[1]
    }
}

Run-TC "TC10" "TV2" "Kiểm tra site_id và cờ asset_proxy_enabled" {
    $r = Invoke-Http "$P/__proxy_asset?url=$CSS"
    Expect-Status $r 400 "thiếu site_id:"
    Expect-Body $r "missing site_id"
    $r = Invoke-Http "$P/__proxy_asset?site_id=site_unknown&url=$CSS"
    Expect-Status $r 404 "site_unknown:"
    Expect-Body $r "unknown or disabled site_id"
    $r = Invoke-Http "$P/__proxy_asset?site_id=site_flare&url=$CSS"
    Expect-Status $r 403 "site_flare:"
    Expect-Body $r "asset proxy disabled for site"
}

# ================================================================ TV3 - Contract A

Run-TC "TC11" "TV3" "Response được Module 2 xử lý qua Contract A" {
    $r = Invoke-Http "$P/google/search?q=traefik"
    Expect-Status $r 200
    Expect-Header $r "X-Module1-Interception" "processed"
    Expect-Header $r "X-Proxied-By" "My-MultiSite-Proxy"
    Expect-Header $r "X-Contract-A-Script" "modify_google.py"
    Expect-Body $r '"contract_a"'
    Expect-Body $r '"site_id": "site_google"'
    Expect-Body $r '"request_method": "GET"'
    Expect-Body $r '"request_url": "http://m1_mock_google:8080/search?q=traefik"'
    Expect-Body $r ('"proxy_base_url": "' + $P + '"')
}

Run-TC "TC12" "TV3" "Site tắt intercept thì không gọi Module 2" {
    $before = (Get-Json "$M2/stats").contract_a_calls
    $r = Invoke-Http "$P/docs/guide"
    $after = (Get-Json "$M2/stats").contract_a_calls
    Expect-Status $r 200
    Expect-Header $r "X-Module1-Interception" "disabled"
    Expect-NoBody $r '"contract_a"'
    Expect ($before -eq $after) "contract_a_calls không đổi ($before -> $after)"
}

Run-TC "TC13" "TV3" "Fail-open khi Module 2 ngừng hoạt động" {
    Invoke-Quiet "docker compose stop m1_mock_module2"
    $r = Invoke-Http "$P/google/search?q=down"
    Expect-Status $r 200
    Expect-Header $r "X-Module1-Interception" "fallback"
    Expect-Body $r '"upstream": "mock-google"'
    Expect-NoBody $r '"contract_a"'
    Expect ((Get-HeaderValue $r "X-Proxied-By") -eq "") "không có header X-Proxied-By"
} {
    Invoke-Quiet "docker compose start m1_mock_module2"
    [void](Wait-Until { (& curl.exe -s -o NUL -w "%{http_code}" "$M2/health") -eq "200" } 20)
}

Run-TC "TC14" "TV3" "Ngưỡng timeout khi gọi Module 2 (10 s)" {
    [void](Invoke-Http "$M2/control/delay?ms=6000" -Method POST)
    $r = Invoke-Http "$P/google/search?q=slow6"
    Expect-Header $r "X-Module1-Interception" "processed"
    Expect ($r.Seconds -ge 5.5 -and $r.Seconds -lt 9) ("Module 2 chậm 6 s: mất {0:N1} s" -f $r.Seconds)

    [void](Invoke-Http "$M2/control/delay?ms=11000" -Method POST)
    $r = Invoke-Http "$P/google/search?q=slow11"
    Expect-Header $r "X-Module1-Interception" "fallback"
    Expect ($r.Seconds -ge 9 -and $r.Seconds -lt 12.5) ("Module 2 chậm 11 s: bị cắt sau {0:N1} s" -f $r.Seconds)
} {
    [void](Invoke-Http "$M2/control/delay?ms=0" -Method POST)
}

Run-TC "TC15" "TV3" "Giới hạn kích thước body khi intercept (1 MiB)" {
    $d = Invoke-Download "$P/google/large?bytes=1048576"
    Expect ((Get-HeaderValue $d "X-Module1-Interception") -eq "processed") "đúng 1048576 byte: processed"
    Expect ($d.Size -gt 1048576) "đúng 1048576 byte: body đã được Module 2 sửa ($($d.Size) byte)"

    $before = (Get-Json "$M2/stats").contract_a_calls
    $d = Invoke-Download "$P/google/large?bytes=1048577"
    $after = (Get-Json "$M2/stats").contract_a_calls
    Expect ((Get-HeaderValue $d "X-Module1-Interception") -eq "skipped-size-limit") "1048577 byte: skipped-size-limit"
    Expect ($d.Size -eq 1048577) "1048577 byte: body nguyên vẹn ($($d.Size) byte)"
    Expect ($before -eq $after) "1048577 byte: không gọi Module 2 ($before -> $after)"
}

# ================================================================ TV4 - Config Poller, Performance, FlareSolverr

Run-TC "TC16" "TV4" "Thêm site mới khi đang chạy, không reload Traefik" {
    $startedBefore = (& docker inspect -f "{{.State.StartedAt}}" m1_proxy_core) -join ""
    Update-Sites {
        param($d)
        $d.version = "phase9-v2"
        $d.sites += [pscustomobject]@{
            site_id = "site_new"; enabled = $true; upstream = "http://m1_mock_docs:8080"
            path_prefix = "/new"; strip_path_prefix = $true
        }
    }
    $sw = [Diagnostics.Stopwatch]::StartNew()
    $ok = Wait-Until { (Invoke-Http "$P/new/hello").Status -eq 200 }
    Expect $ok ("site mới được áp dụng sau {0:N1} s" -f $sw.Elapsed.TotalSeconds)
    $r = Invoke-Http "$P/new/hello"
    Expect-Header $r "X-Module1-Site-Id" "site_new"
    Expect-Body $r '"path": "/hello"'
    $startedAfter = (& docker inspect -f "{{.State.StartedAt}}" m1_proxy_core) -join ""
    Expect ($startedBefore -eq $startedAfter) "container Traefik không bị restart"
} {
    Restore-Sites
}

Run-TC "TC17" "TV4" "Module 3 ngừng hoạt động thì giữ cấu hình hợp lệ gần nhất" {
    Invoke-Quiet "docker compose stop m1_mock_module3"
    Start-Sleep -Seconds 7
    $r = Invoke-Http "$P/google/search?q=x"
    Expect-Status $r 200
    Expect-Header $r "X-Module1-Site-Id" "site_google"
    $logs = (& docker logs --since 15s m1_proxy_core 2>&1) -join "`n"
    Expect ($logs.Contains("keeping last valid config")) "log có 'keeping last valid config'"
} {
    Invoke-Quiet "docker compose start m1_mock_module3"
    [void](Wait-Until { (& curl.exe -s -o NUL -w "%{http_code}" "http://localhost:8193/health") -eq "200" } 20)
}

Run-TC "TC18" "TV4" "Từ chối cấu hình không hợp lệ" {
    Update-Sites { param($d) ($d.sites | Where-Object { $_.site_id -eq "site_github" }).site_id = "site_google" }
    Start-Sleep -Seconds 7
    $r = Invoke-Http "$P/github/x"
    Expect-Header $r "X-Module1-Site-Id" "site_github"
    $logs = (& docker logs --since 10s m1_proxy_core 2>&1) -join "`n"
    Expect ($logs.Contains("duplicate site_id")) "site_id trùng: bị từ chối, log có 'duplicate site_id'"

    [IO.File]::WriteAllText($SitesFile, '{ "version": "broken", "sites": [ ', $Utf8NoBom)
    Start-Sleep -Seconds 7
    $r = Invoke-Http "$P/github/x"
    Expect-Header $r "X-Module1-Site-Id" "site_github"
    $logs = (& docker logs --since 10s m1_proxy_core 2>&1) -join "`n"
    Expect ($logs.Contains("decode Module 3 config")) "JSON lỗi: bị từ chối, log có 'decode Module 3 config'"
} {
    Restore-Sites
}

Run-TC "TC19" "TV4" "Stream response lớn không bị dồn vào RAM" {
    $base = Get-TraefikMemMiB
    $tmpDir = Join-Path ([IO.Path]::GetTempPath()) ("m1perf_" + [guid]::NewGuid().ToString("N"))
    New-Item -ItemType Directory -Path $tmpDir | Out-Null
    $procs = @()
    for ($i = 1; $i -le 10; $i++) {
        $procs += Start-Process curl.exe -NoNewWindow -PassThru `
            -RedirectStandardOutput (Join-Path $tmpDir "size$i.txt") `
            -ArgumentList @("-s", "--limit-rate", "3M", "-D", (Join-Path $tmpDir "hdr$i.txt"),
                            "-o", "NUL", "-w", "%{size_download}", "$P/docs/large?bytes=16777216")
    }
    $peak = $base
    while (($procs | Where-Object { -not $_.HasExited }).Count -gt 0) {
        $m = Get-TraefikMemMiB
        if ($m -gt $peak) { $peak = $m }
    }
    $sizes = 1..10 | ForEach-Object { [int64]((Get-Content (Join-Path $tmpDir "size$_.txt") -Raw).Trim()) }
    $disabled = (1..10 | Where-Object { (Get-Content (Join-Path $tmpDir "hdr$_.txt") -Raw) -match "(?im)^X-Module1-Interception:\s*disabled" }).Count
    Remove-Item $tmpDir -Recurse -Force

    $full = ($sizes | Where-Object { $_ -eq 16777216 }).Count
    Expect ($full -eq 10) "10/10 lượt tải đủ 16 MiB (thực tế $full/10)"
    Expect ($disabled -eq 10) "10/10 lượt có X-Module1-Interception: disabled"
    $delta = $peak - $base
    Expect ($base -gt 0 -and $delta -lt 50) ("RAM Traefik: nền {0:N1} MiB, đỉnh {1:N1} MiB, tăng {2:N1} MiB khi truyền 160 MiB (ngưỡng < 50 MiB)" -f $base, $peak, $delta)
}

Run-TC "TC20" "TV4" "Site bật FlareSolverr đi qua FlareSolverr, site thường thì không" {
    $before = (Get-Json "$FLARE/stats").request_get_calls
    $r = Invoke-Http "$P/flare/challenge?page=1"
    Expect-Status $r 200
    Expect-Header $r "X-Module1-Flaresolverr" "used"
    Expect-Header $r "X-Module1-Site-Id" "site_flare"
    Expect-Body $r "https://protected.example.test/challenge?page=1"
    $r2 = Invoke-Http "$P/docs/guide"
    Expect-Header $r2 "X-Module1-Flaresolverr" "bypass"
    $after = (Get-Json "$FLARE/stats").request_get_calls
    Expect ($after -eq $before + 1) "FlareSolverr được gọi đúng 1 lần ($before -> $after)"
}

# ---------------------------------------------------------------- tổng kết

[IO.File]::WriteAllText($SitesFile, $OriginalSites, $Utf8NoBom)

$pass = ($Results | Where-Object { $_."Trạng thái" -eq "PASS" }).Count
$total = $Results.Count
Write-Host "`n=== TỔNG KẾT: $pass/$total PASS ===" -ForegroundColor $(if ($pass -eq $total) { "Green" } else { "Red" })
$Results | Format-Table "Mã TC", "Người phụ trách", "Trạng thái", "Thời gian (s)", "Tên testcase" -AutoSize

$csv = Join-Path $Root "testcases\ket-qua-kiem-thu.csv"
$Results | Export-Csv -Path $csv -NoTypeInformation -Encoding UTF8
Write-Host "Đã lưu kết quả: $csv"

if ($pass -ne $total) { exit 1 }
