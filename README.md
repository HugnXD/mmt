# m1_proxy – Module 1: Core Proxy & Dynamic Router Engine

Plugin Go cho **Traefik v3.2** đóng vai trò proxy đa site:

- **Định tuyến đa site**: nhận biết request thuộc `site_id` nào theo Path Prefix (`/google`, `/github`), Host header (`github.local`) hoặc port.
- **Asset Proxy** `/__proxy_asset`: tải CSS/JS/ảnh từ CDN ngoài, tự thêm CORS header, chặn host không nằm trong allowlist.
- **Contract A**: gửi request/response sang Module 2 để chỉnh sửa, nhận lại dữ liệu đã sửa và trả cho client. Nếu Module 2 lỗi hoặc chậm thì trả response gốc (fail-open).
- **Config Poller**: cứ 5 giây lấy danh sách site từ Module 3 và cập nhật vào RAM, không cần restart.
- **Tối ưu bộ nhớ**: response lớn được stream qua buffer 32 KiB, không đọc hết vào RAM.
- **FlareSolverr**: các site được bật cờ sẽ đi qua FlareSolverr để vượt Cloudflare challenge.
- **Access log JSON** tại `m1_proxy_core/logs/access.log`, có kèm `site_id`, để Module 4 (IDS) phân tích.

Trong repo này, Module 2, Module 3, các website đích, CDN và FlareSolverr đều có **bản giả lập (mock)** viết bằng Python. Chúng nằm trong profile `mock`, giúp Module 1 chạy và kiểm thử độc lập trước khi tích hợp với các nhóm khác.

---

## 1. Yêu cầu cài đặt

| Phần mềm | Dùng để | Bắt buộc |
|---|---|---|
| Docker + Docker Compose **v2.20 trở lên** | Chạy hệ thống | Có |
| `curl` (Windows: `curl.exe`, có sẵn trên Windows 10/11) | Gửi request thử | Có |
| PowerShell (có sẵn trên Windows) | Chạy script testcase | Khi chạy testcase |
| [Go](https://go.dev/dl/) 1.22 trở lên | Chạy unit test của plugin | Khi chạy unit test |

---

## 2. Chạy trên máy cá nhân

Chạy các lệnh trong **PowerShell**, tại thư mục gốc của dự án.

```powershell
# 1. Tạo mạng chung (chỉ làm một lần; trên server thầy đã tạo sẵn)
docker network create proxy_system

# 2. Tạo file cấu hình môi trường từ file mẫu (chỉ làm một lần)
Copy-Item .env.example .env

# 3. Khởi động và chờ tất cả container healthy
docker compose up -d --wait

# 4. Kiểm tra
docker compose ps
curl.exe -s -D - "http://localhost/google/search?q=traefik"
```

Kết quả đúng: `HTTP/1.1 200 OK`, có header `X-Module1-Site-Id: site_google` và `X-Module1-Interception: processed`.

Tắt hệ thống:

```powershell
docker compose down
```

### Các cổng (port)

Theo quy định, m1_proxy chỉ được dùng các cổng 80, 443 và dải 8100–8199. Các cổng debug chỉ mở cho `127.0.0.1`, tức là chỉ truy cập được ngay trên máy đang chạy.

| Địa chỉ | Dịch vụ | Mở cho |
|---|---|---|
| http://localhost | **Proxy (m1_proxy_core)**: mọi request đều gửi vào đây | Mọi nơi |
| http://localhost:8100 | Dashboard Traefik | Chỉ máy chủ |
| http://localhost:8193/api/sites | Mock Module 3: danh sách site | Chỉ máy chủ |
| http://localhost:8194/stats | Mock Module 2: số lần Contract A được gọi | Chỉ máy chủ |
| http://localhost:8195 | Mock CDN | Chỉ máy chủ |
| http://localhost:8196/stats | Mock FlareSolverr | Chỉ máy chủ |
| http://localhost:8191 | FlareSolverr thật (profile `real-flare`) | Chỉ máy chủ |

Có thể đổi các cổng này trong file `.env`.

---

## 3. Thử các chức năng bằng tay

> Trên Windows phải gõ `curl.exe`, **không** gõ `curl`. Tham số `-D -` in thêm header của response.

```powershell
# Định tuyến theo Path Prefix
curl.exe -s -D - "http://localhost/google/search?q=traefik"

# Định tuyến theo Host header
curl.exe -s -D - -H "Host: github.local" "http://localhost/repos/demo"

# Site không bật intercept (không gọi Module 2)
curl.exe -s -D - "http://localhost/docs/guide"

# Asset Proxy: tải CSS từ CDN qua proxy
curl.exe -s -D - "http://localhost/__proxy_asset?site_id=site_google&url=http%3A%2F%2Fm1_mock_cdn%3A8080%2Fassets%2Fapp.css"

# Site dùng FlareSolverr
curl.exe -s -D - "http://localhost/flare/challenge?page=1"

# Response lớn 5 MiB (stream, không dồn vào RAM)
curl.exe -s -D - -o NUL "http://localhost/docs/large?bytes=5242880"
```

Các header do Module 1 thêm vào response:

| Header | Ý nghĩa |
|---|---|
| `X-Module1-Site-Id` | Site được chọn |
| `X-Module1-Match-Type` | Cách nhận diện site: `path`, `host` hoặc `port` |
| `X-Module1-Interception` | `processed` (Module 2 đã sửa), `disabled` (site không intercept), `fallback` (Module 2 lỗi nên trả response gốc), `skipped-size-limit` (body quá 1 MiB) |
| `X-Module1-Flaresolverr` | `used` hoặc `bypass` |

---

## 4. Chạy kiểm thử

### 4.1. 20 testcase của nhóm (TC01–TC20)

Danh sách testcase xem ở [testcases/TESTCASES_MODULE1.md](testcases/TESTCASES_MODULE1.md) hoặc [testcases/Testcase_Module1.xlsx](testcases/Testcase_Module1.xlsx).

| Thành viên | Phần phụ trách | Testcase |
|---|---|---|
| TV1 | Multi-Site Router | TC01–TC05 |
| TV2 | Asset Proxy & CORS | TC06–TC10 |
| TV3 | Interception & Contract A | TC11–TC15 |
| TV4 | Config Poller, Performance & FlareSolverr | TC16–TC20 |

Cần hệ thống đang chạy với `COMPOSE_PROFILES=mock` (xem mục 2):

```powershell
# Chạy cả 20 testcase
powershell -ExecutionPolicy Bypass -File scripts\run-testcases.ps1

# Chỉ chạy một số testcase
powershell -ExecutionPolicy Bypass -File scripts\run-testcases.ps1 -Only TC06,TC07,TC08
```

- Với mỗi testcase, script in từng điều kiện đã kiểm tra (`[ok]` hoặc `[X]`) và kết luận **PASS/FAIL**.
- Kết quả được lưu vào `testcases\ket-qua-kiem-thu.csv`, mở được bằng Excel.
- Cả lượt chạy mất khoảng 2–3 phút.
- Script tự sửa rồi khôi phục `m1_mock_module3\sites.json`, tự tắt và bật lại mock Module 2/3 khi testcase cần. **Không sửa `sites.json` trong lúc script đang chạy.**

### 4.2. Unit test Go (không cần Docker)

```powershell
cd plugin
go test -v ./...
```

### 4.3. Script E2E

```powershell
powershell -ExecutionPolicy Bypass -File scripts\test-e2e.ps1
```

---

## 5. Cấu hình

### 5.1. File `.env`: địa chỉ module khác, port, profile

Tạo từ [.env.example](.env.example). File `.env` **không** được đưa lên GitHub.

| Biến | Mặc định | Ý nghĩa |
|---|---|---|
| `COMPOSE_PROFILES` | `mock` | `mock`: chạy kèm các mock. Để trống: chỉ chạy proxy (khi đã có Module 2/3 thật). Thêm `real-flare` để chạy FlareSolverr thật |
| `M1_UID`, `M1_GID` | `1000` | User chạy container. Trên server đặt bằng kết quả lệnh `id -u` và `id -g` |
| `M1_HTTP_PORT` | `80` | Cổng proxy |
| `M1_CONFIG_URL` | `http://m1_mock_module3:8080/api/sites` | API danh sách site của Module 3 |
| `M1_CONTRACT_A_URL` | `http://m1_mock_module2:8080/contract-a/process` | API Contract A của Module 2 |
| `M1_FLARESOLVERR_URL` | `http://m1_mock_flaresolverr:8080/v1` | API FlareSolverr (FlareSolverr thật: `http://m1_flaresolverr:8191/v1`) |
| `M1_ASSET_ALLOWED_HOSTS` | `m1_mock_cdn` | Các host CDN được phép tải qua asset proxy, cách nhau bởi dấu phẩy |
| `M1_DEBUG` | `true` | Thêm header và log debug |

Sửa `.env` xong thì chạy `docker compose up -d` để áp dụng.

### 5.2. Danh sách site: `m1_mock_module3/sites.json`

File này đóng vai trò dữ liệu của Module 3 giả lập. Sửa và lưu lại thì proxy tự áp dụng trong vòng **5 giây**, không cần restart.

```json
{
  "site_id": "site_google",
  "enabled": true,
  "upstream": "http://m1_mock_google:8080",
  "path_prefix": "/google",
  "strip_path_prefix": true,
  "hosts": ["google.local"],
  "ports": [],
  "script_name": "modify_google.py",
  "intercept": true,
  "asset_proxy_enabled": true,
  "flaresolverr_enabled": false,
  "flaresolverr_max_timeout_ms": 5000
}
```

| Trường | Ý nghĩa |
|---|---|
| `site_id` | Mã site, không được trùng |
| `enabled` | Bật/tắt site |
| `upstream` | Địa chỉ website đích |
| `path_prefix`, `hosts`, `ports` | Điều kiện nhận diện site. Ưu tiên lần lượt: path, host, port |
| `strip_path_prefix` | Cắt `path_prefix` trước khi gửi lên upstream (`/google/search` thành `/search`) |
| `intercept`, `script_name` | Gửi response sang Module 2 qua Contract A, kèm tên script cần chạy |
| `asset_proxy_enabled` | Cho phép site dùng `/__proxy_asset` |
| `flaresolverr_enabled` | Đi qua FlareSolverr (chỉ áp dụng cho GET) |

Nếu cấu hình mới bị lỗi (sai cú pháp JSON hoặc trùng `site_id`), proxy **giữ cấu hình hợp lệ gần nhất**.

Khi tích hợp, Module 3 thật phải trả về JSON có cùng cấu trúc: `{"version": "...", "sites": [ ... ]}`.

### 5.3. Cấu hình Traefik: `m1_proxy_core/config/`

- `traefik.yml`: cấu hình tĩnh, gồm entrypoint, access log JSON, ping và khai báo plugin. Sửa file này thì phải chạy `docker compose restart m1_proxy_core`.
- `dynamic.yml`: router và tham số plugin. Các địa chỉ module khác được đọc từ `.env`, nên thường không cần sửa file này.

---

## 6. Triển khai lên server chung

Thầy đã tạo sẵn thư mục `~/PROXY_SYSTEM/m1_proxy` và mạng `proxy_system` trên server.

```bash
# 1. Đưa code vào đúng thư mục của nhóm
cd ~/PROXY_SYSTEM
git clone https://github.com/tranvuduchoang/mmt.git m1_proxy_tmp
cp -r m1_proxy_tmp/. m1_proxy/ && rm -rf m1_proxy_tmp
cd m1_proxy

# 2. Tạo .env và đặt UID/GID đúng user trên server
cp .env.example .env
sed -i "s/^M1_UID=.*/M1_UID=$(id -u)/; s/^M1_GID=.*/M1_GID=$(id -g)/" .env
nano .env        # đổi M1_CONFIG_URL, M1_CONTRACT_A_URL nếu đã có Module 2/3 thật

# 3. Khởi động
docker compose up -d --wait
docker compose ps

# 4. Kiểm tra
curl -s -D - "http://localhost/google/search?q=traefik"
```

**Khi tích hợp với các nhóm khác**, sửa `.env`:

```bash
COMPOSE_PROFILES=                                         # tắt mock
M1_CONFIG_URL=http://<service-api-cua-m3>:<port>/api/sites
M1_CONTRACT_A_URL=http://<service-api-cua-m2>:<port>/contract-a/process
```

Sau đó chạy `docker compose up -d --remove-orphans` để tắt các mock và áp dụng địa chỉ mới.

### Đối chiếu với quy định triển khai

| Quy định | Cách đáp ứng |
|---|---|
| Tên service/container có tiền tố `m1_` | `m1_proxy_core`, `m1_mock_*`, `m1_flaresolverr` |
| Giao tiếp qua tên service trên mạng `proxy_system` | Mạng `proxy_system` khai báo `external`. URL module khác dùng tên service, cấu hình trong `.env` |
| Port: 80, 443, 8100–8199 | Proxy dùng 80. Dashboard và các mock dùng 8100–8199 và chỉ bind `127.0.0.1` |
| Bind mount đường dẫn tương đối, không dùng named volume | `./m1_proxy_core/config`, `./m1_proxy_core/logs`, `./plugin`, `./m1_mock_*` |
| Thư mục cấu hình mount `:ro` | `./m1_proxy_core/config:/etc/traefik:ro`, plugin và mock đều `:ro` |
| UID/GID tương thích với máy chủ | Mọi container chạy bằng `user: ${M1_UID}:${M1_GID}` (không phải root). Proxy lắng nghe cổng 8000 bên trong, map ra cổng 80 |
| Không dùng tag `:latest` | `traefik:v3.2.5`, `python:3.12.8-alpine3.21`, `flaresolverr:v3.3.21` |
| Khóa thư viện phụ thuộc | Plugin không dùng thư viện ngoài nên không cần `go.sum`. Mock chỉ dùng thư viện chuẩn của Python |
| Healthcheck + `depends_on: service_healthy` | Mọi container đều có healthcheck. Proxy chờ mock Module 2/3 healthy |
| Giới hạn CPU/RAM | `deploy.resources.limits` cho từng container |
| `restart: unless-stopped` | Tất cả container |
| Không hardcode secret | Cấu hình qua `.env`, mẫu ở `.env.example`. Hiện chưa có secret nào |
| Giới hạn log Docker | `json-file`, `max-size: 10m`, `max-file: 3` |

---

## 7. Cấu trúc thư mục

```
m1_proxy/
├── docker-compose.yml          # Toàn bộ service của nhóm m1
├── .env.example                # Mẫu biến môi trường (copy thành .env)
├── README.md
├── m1_proxy_core/              # Container Traefik + plugin
│   ├── config/
│   │   ├── traefik.yml         # Cấu hình tĩnh: entrypoint, access log JSON, plugin
│   │   └── dynamic.yml         # Router + tham số plugin (đọc biến từ .env)
│   └── logs/                   # access.log (JSON) cho Module 4
├── plugin/                     # Mã nguồn plugin Module 1 (Go)
│   ├── module1proxy.go         # Điểm vào của middleware
│   ├── resolver.go             # Nhận diện site theo path / host / port
│   ├── poller.go               # Lấy cấu hình từ Module 3 theo chu kỳ
│   ├── config_cache.go         # Lưu cấu hình trong RAM, an toàn khi nhiều luồng truy cập
│   ├── reverse_proxy.go        # Chuyển tiếp request, intercept response
│   ├── contract_a.go           # Client Contract A gọi Module 2
│   ├── asset_proxy.go          # Endpoint /__proxy_asset và CORS
│   ├── flaresolverr.go         # Client FlareSolverr
│   ├── stream.go               # Stream bằng buffer pool 32 KiB
│   └── *_test.go               # Unit test
├── m1_mock_module2/            # Mock Module 2 (Contract A server)
├── m1_mock_module3/            # Mock Module 3 (API cấu hình + sites.json)
├── m1_mock_upstream/           # Mock website đích (dùng chung cho google/github/docs)
├── m1_mock_cdn/                # Mock CDN chứa CSS/JS/SVG
├── m1_mock_flaresolverr/       # Mock FlareSolverr
├── scripts/
│   ├── run-testcases.ps1       # Chạy 20 testcase TC01–TC20
│   └── test-e2e.ps1            # Script E2E
└── testcases/                  # Danh sách testcase và kết quả kiểm thử
```

---

## 8. Xử lý lỗi thường gặp

| Hiện tượng | Cách xử lý |
|---|---|
| `network proxy_system declared as external, but could not be found` | Chạy `docker network create proxy_system` |
| `error during connect ... dockerDesktopLinuxEngine` | Docker Desktop chưa chạy. Mở Docker Desktop và chờ *Engine running* |
| `depends_on ... required` báo lỗi | Docker Compose quá cũ, cần v2.20 trở lên (`docker compose version`) |
| Port 80 đã bị dùng | Đổi `M1_HTTP_PORT` trong `.env`, ví dụ `8180` |
| Proxy trả `503 configuration is not ready` | Plugin chưa lấy được cấu hình từ Module 3. Kiểm tra `M1_CONFIG_URL` trong `.env` và `docker compose ps` |
| Proxy trả `404 no site matched request` | URL không khớp site nào trong danh sách site |
| Không ghi được `logs/access.log` trên server | Thư mục `m1_proxy_core/logs` phải thuộc user có UID là `M1_UID`: `chown -R $(id -u):$(id -g) m1_proxy_core/logs` |
| Sửa code Go hoặc `traefik.yml` nhưng không thấy thay đổi | `docker compose restart m1_proxy_core` |
| Script báo *running scripts is disabled* | Chạy kèm `-ExecutionPolicy Bypass` |
| Xem log | `docker compose logs -f m1_proxy_core` |
