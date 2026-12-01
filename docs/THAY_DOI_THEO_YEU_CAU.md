# Các thay đổi theo yêu cầu triển khai lên server chung

Tài liệu này liệt kê những gì nhóm m1_proxy đã sửa để đáp ứng **yêu cầu triển khai lên server chung** (`web_proxy_requirement.md`) và **email làm rõ của thầy**.

Kết quả kiểm tra sau khi sửa: 8/8 container **healthy**, **20/20 testcase PASS** (`scripts/run-testcases.ps1`), script E2E PASS, unit test Go PASS.

---

## 1. Cấu trúc thư mục

**Yêu cầu:** mỗi nhóm đặt phần của mình trong `~/PROXY_SYSTEM/m<x>_.../`, gồm `docker-compose.yml`, `README.md` và mỗi container một thư mục con chứa cấu hình, dữ liệu, log.

**Đã sửa:** gốc repo chính là thư mục `m1_proxy`. Mỗi container có thư mục riêng, tên trùng với tên container.

| Trước | Sau |
|---|---|
| `traefik/traefik.yml`, `traefik/dynamic.yml` | `m1_proxy_core/config/traefik.yml`, `m1_proxy_core/config/dynamic.yml` |
| (không có) | `m1_proxy_core/logs/`: access log |
| `mock-module2/` | `m1_mock_module2/` |
| `mock-module3/` | `m1_mock_module3/` |
| `mock-upstream/` | `m1_mock_upstream/` |
| `mock-cdn/` | `m1_mock_cdn/` |
| `mock-flaresolverr/` | `m1_mock_flaresolverr/` |

---

## 2. Quy hoạch port và định danh container (mục 2.1)

### Tiền tố `m1_`

| Trước | Sau |
|---|---|
| `traefik` / `module1-traefik` | `m1_proxy_core` |
| `mock-module3` / `module1-mock-module3` | `m1_mock_module3` |
| `mock-module2` / `module1-mock-module2` | `m1_mock_module2` |
| `mock-google`, `mock-github`, `mock-docs` | `m1_mock_google`, `m1_mock_github`, `m1_mock_docs` |
| `mock-cdn` | `m1_mock_cdn` |
| `mock-flaresolverr` | `m1_mock_flaresolverr` |
| `flaresolverr` | `m1_flaresolverr` |
| `whoami` | **Bỏ** (không cần nữa) |

Service name và `container_name` giống nhau.

### Mạng chung `proxy_system`

| Trước | Sau |
|---|---|
| Mạng riêng `module1-net` | Mạng chung `proxy_system`, khai báo `external: true` |
| Địa chỉ Module 2/3 ghi cứng trong `dynamic.yml` | Đọc từ file `.env` bằng tên service, không dùng `localhost` hay IP |

Khi tích hợp, chỉ cần sửa `.env`:

```bash
M1_CONFIG_URL=http://<service-cua-m3>:<port>/api/sites
M1_CONTRACT_A_URL=http://<service-cua-m2>:<port>/contract-a/process
```

### Port

Theo quy định, m1 được dùng cổng 80, 443 và dải 8100–8199. Theo email của thầy, các thành phần không public ra ngoài, nên các cổng debug chỉ mở cho `127.0.0.1`, tức là chỉ truy cập được trên chính máy chủ.

| Dịch vụ | Trước | Sau | Mở cho |
|---|---|---|---|
| Proxy | `8080` | **`80`** | Ngoài máy chủ |
| Dashboard Traefik | `8081` | `8100` | Chỉ `127.0.0.1` |
| Mock Module 3 | `8090` | `8193` | Chỉ `127.0.0.1` |
| Mock Module 2 | `8091` | `8194` | Chỉ `127.0.0.1` |
| Mock CDN | `8092` | `8195` | Chỉ `127.0.0.1` |
| Mock FlareSolverr | `8192` | `8196` | Chỉ `127.0.0.1` |
| FlareSolverr thật | `8191` | `8191` | Chỉ `127.0.0.1` |
| Website mock (google/github/docs) | Không mở | Không mở | — |

> **Cần hỏi thầy:** email ghi chỉ port web của nhóm 3 được public. Nếu proxy cũng không được mở cổng 80 ra ngoài, đổi `M1_HTTP_PORT` trong `.env` hoặc bind về `127.0.0.1`.

---

## 3. Container không lưu trạng thái và volume (mục 2.2)

| Yêu cầu | Trước | Sau |
|---|---|---|
| Bind mount đường dẫn tương đối, không dùng named volume | Đã dùng đường dẫn tương đối | Giữ nguyên, không có named volume |
| Thư mục cấu hình mount `:ro` | Mount từng file `traefik.yml`, `dynamic.yml` | Mount cả thư mục: `./m1_proxy_core/config:/etc/traefik:ro` |
| | `mock-module3` mount **không** `:ro` | Mọi mock đều mount `:ro` |
| Log nằm ngoài container | Không có file log | `./m1_proxy_core/logs:/logs`: access log JSON |
| UID/GID tương thích máy chủ | Container chạy bằng `root` | Mọi container chạy bằng `user: ${M1_UID}:${M1_GID}` (mặc định 1000) |

Vì không chạy bằng root nên Traefik không mở được cổng 80 bên trong container. Traefik được đổi sang lắng nghe cổng **8000** bên trong, và docker-compose map cổng 80 của máy chủ vào đó.

---

## 4. Quản lý phiên bản (mục 2.3)

| Image | Trước | Sau |
|---|---|---|
| Traefik | `traefik:v3.2` | `traefik:v3.2.5` |
| Python (các mock) | `python:3.12-alpine` | `python:3.12.8-alpine3.21` |
| FlareSolverr | `ghcr.io/flaresolverr/flaresolverr:latest` | `ghcr.io/flaresolverr/flaresolverr:v3.3.21` |
| whoami | `traefik/whoami:v1.12.0` | Bỏ |

**Khóa thư viện:** plugin Go không dùng thư viện ngoài (chỉ thư viện chuẩn) nên không có `go.sum`. Các mock Python cũng chỉ dùng thư viện chuẩn.

**Image tự build:** nhóm không tự build image. Plugin được Traefik nạp trực tiếp từ mã nguồn trong `./plugin`.

---

## 5. Vận hành, bảo mật và tài nguyên (mục 2.4)

| Yêu cầu | Trước | Sau |
|---|---|---|
| Healthcheck cho mọi container | Không có | Proxy: `traefik healthcheck --ping`. Mock: gọi HTTP vào `/health` |
| `depends_on` với `condition: service_healthy` | `depends_on` thường | Proxy chờ mock Module 2 và Module 3 healthy |
| Giới hạn CPU/RAM | Không có | Proxy 1 CPU / 256 MB, mock 0.25–0.5 CPU / 64–128 MB, FlareSolverr thật 1 CPU / 1 GB |
| `restart: unless-stopped` | Chỉ FlareSolverr thật | Tất cả container |
| Không hardcode secret, dùng `.env` | Cấu hình ghi trong `dynamic.yml` | Cấu hình qua `.env`, mẫu ở `.env.example`. `.env` nằm trong `.gitignore`. Hiện chưa có secret nào |
| Giới hạn log Docker | Không có | `json-file`, `max-size: 10m`, `max-file: 3` |

---

## 6. Các thay đổi khác

### Access log JSON (phục vụ Module 4 – IDS)

Đề bài Module 4 yêu cầu Traefik xuất access log dạng JSON. Đã bật trong `m1_proxy_core/config/traefik.yml`:

- File: `m1_proxy_core/logs/access.log`, mỗi request một dòng JSON, ghi ngay không qua bộ đệm.
- Có IP client, method, path, status, thời gian xử lý, User-Agent, và `site_id` / trạng thái intercept của Module 1.

Ví dụ một dòng log (rút gọn):

```json
{"ClientHost":"172.18.0.1","RequestMethod":"GET","RequestPath":"/google/search?q=log",
 "DownstreamStatus":200,"Duration":6342641,"request_User-Agent":"curl/8.23.0",
 "downstream_X-Module1-Site-Id":"site_google","downstream_X-Module1-Interception":"processed"}
```

### Bỏ service `whoami`

Router của Traefik bắt buộc phải có service, nhưng plugin Module 1 tự chuyển tiếp mọi request nên service đó không bao giờ được gọi. Container `whoami` được thay bằng một service khai báo trong `dynamic.yml`, không chạy container nào.

### Mock nằm trong profile `mock`

Đặt `COMPOSE_PROFILES=mock` trong `.env` thì chạy kèm mock. Khi tích hợp với Module 2/3 thật, để trống biến này để chỉ chạy `m1_proxy_core`.

### Mã nguồn plugin

Chỉ đổi 4 giá trị mặc định trong `plugin/module1proxy.go` và phần `testData` trong `plugin/.traefik.yml` sang tên `m1_mock_*`. **Logic xử lý không thay đổi.**

### Script và tài liệu

- `scripts/run-testcases.ps1`, `scripts/test-e2e.ps1`: cập nhật port và tên container mới.
- `testcases/`: cập nhật lệnh trong 20 testcase.
- `README.md`: thêm mục triển khai lên server.

---

## 7. Theo email làm rõ của thầy

| Nội dung email | Ảnh hưởng tới Module 1 | Trạng thái |
|---|---|---|
| Credential injection do Module 2 làm. Module 1 gọi Module 2 qua endpoint mới, sau bước auth/RBAC của Module 3 | Module 1 cần gọi thêm API của Module 2 trước khi gửi request tới website đích | Đã soạn bản đề xuất API: [CREDENTIAL_INJECTION_API.md](CREDENTIAL_INJECTION_API.md). **Chờ Module 2 và Module 3 xác nhận**, chưa viết code |
| Không yêu cầu xác thực giữa các module | Gọi Module 2/3 bằng HTTP thường, không cần token | Đúng như hiện tại |
| Các thành phần không public ra ngoài | Cổng debug chỉ mở cho `127.0.0.1` | Đã làm. Cổng 80 của proxy cần hỏi lại thầy |
| Dữ liệu, cấu hình, log để ngoài container | | Đã làm (mục 3) |

---

## 8. Cách chạy sau khi sửa

```powershell
docker network create proxy_system      # chỉ lần đầu; trên server thầy đã tạo sẵn
Copy-Item .env.example .env             # chỉ lần đầu (Linux: cp .env.example .env)
docker compose up -d --wait
powershell -ExecutionPolicy Bypass -File scripts\run-testcases.ps1
```

Chi tiết xem [README.md](../README.md).
