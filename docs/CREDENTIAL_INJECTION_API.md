# API Credential Injection (Module 1 → Module 2)

> Trạng thái: **bản đề xuất**, chờ nhóm Module 2 và Module 3 xác nhận.
> Định dạng giữ cùng phong cách với Contract A (JSON qua HTTP POST, nội bộ mạng `proxy_system`, không xác thực giữa các module).

## 1. Luồng xử lý

```
Client ──► [Auth middleware + RBAC của Module 3] ──► [Module 1] ──► Website đích
                     │                                    │
                     │ gắn thông tin user vào header      │ (1) gọi Module 2: inject credential
                     ▼                                    ▼
              X-Auth-User-Id, ...            Module 2 ──► Module 3 (lấy credential của user cho site)
                                                  │
                                                  └──► trả request đã chèn credential cho Module 1
```

1. Request của người dùng đi qua auth middleware và RBAC của Module 3 trước. Nếu hợp lệ, middleware gắn thông tin người dùng vào header (mục 5).
2. Module 1 xác định site. Nếu site bật `credential_injection`, Module 1 gửi request **trước khi chuyển tới website đích** sang Module 2.
3. Module 2 lấy credential của người dùng cho site đó (giai đoạn đầu từ file mock, khi báo cáo thì từ API của Module 3), chèn vào request rồi trả lại.
4. Module 1 gửi request đã chèn credential tới website đích.

## 2. Endpoint

```
POST http://<service-module-2>:<port>/credential-injection/inject
Content-Type: application/json
```

Module 1 cấu hình URL này bằng biến `M1_CREDENTIAL_INJECTION_URL`, nên Module 2 có thể đổi đường dẫn, chỉ cần báo lại.

Timeout phía Module 1: **2 giây**.

## 3. Request (Module 1 gửi sang Module 2)

```json
{
  "request_id": "7f3c2a9e-5b1d-4c8e-9a6f-2e4b8d1c0a37",
  "site_id": "site_github",
  "user": {
    "user_id": "u_1024",
    "username": "alice",
    "roles": ["member"]
  },
  "request": {
    "method": "GET",
    "url": "https://github.com/settings/profile?tab=account",
    "headers": {
      "Accept": "text/html",
      "User-Agent": "Mozilla/5.0 ...",
      "Cookie": "theme=dark"
    }
  }
}
```

| Trường | Kiểu | Ý nghĩa |
|---|---|---|
| `request_id` | string | Mã của request, dùng để đối chiếu log giữa các module |
| `site_id` | string | Site mà Module 1 đã xác định (giống `site_id` trong cấu hình của Module 3) |
| `user.user_id` | string | Mã người dùng, lấy từ header `X-Auth-User-Id` do Module 3 gắn |
| `user.username` | string | Tên đăng nhập, lấy từ `X-Auth-Username`. Có thể rỗng |
| `user.roles` | string[] | Danh sách vai trò, lấy từ `X-Auth-Roles` (phân tách bằng dấu phẩy). Có thể rỗng |
| `request.method` | string | Phương thức HTTP |
| `request.url` | string | URL đầy đủ **của website đích**, đã cắt `path_prefix` |
| `request.headers` | object | Header sẽ gửi tới website đích. Nhiều giá trị cùng tên được nối bằng `, ` (riêng `Cookie` nối bằng `; `) |

Không gửi body của request, vì credential chỉ chèn vào header, cookie hoặc query.

## 4. Response (Module 2 trả về Module 1)

### Thành công: đã chèn credential

```json
{
  "status": "success",
  "modified_request": {
    "url": "https://github.com/settings/profile?tab=account",
    "headers": {
      "Accept": "text/html",
      "User-Agent": "Mozilla/5.0 ...",
      "Cookie": "theme=dark; user_session=abc123",
      "Authorization": "Bearer ghp_xxx"
    }
  }
}
```

| Trường | Ý nghĩa |
|---|---|
| `status` | `success`, `skipped` hoặc `error` |
| `modified_request.headers` | **Toàn bộ** header sau khi chèn. Module 1 dùng nguyên bộ này thay cho header cũ |
| `modified_request.url` | Không bắt buộc. Chỉ gửi khi credential phải chèn vào query (ví dụ `?api_key=...`). Scheme, host và port **phải giữ nguyên**; nếu khác, Module 1 bỏ qua trường này |

### Không có credential cho user/site này

```json
{ "status": "skipped", "message": "no credential for user u_1024 on site_github" }
```

Module 1 gửi request gốc, không chèn gì.

### Lỗi

```json
{ "status": "error", "message": "module 3 unreachable" }
```

HTTP status nên là 200 cho `success`/`skipped`, và 4xx/5xx cho `error`.

## 5. Header thông tin người dùng (cần Module 3 xác nhận)

Auth middleware của Module 3 gắn các header sau sau khi xác thực thành công:

| Header | Ví dụ |
|---|---|
| `X-Auth-User-Id` | `u_1024` |
| `X-Auth-Username` | `alice` |
| `X-Auth-Roles` | `member,editor` |

Module 1 **xóa các header này trước khi gửi tới website đích**, để không lộ thông tin nội bộ ra ngoài.

## 6. Hành vi của Module 1

| Tình huống | Module 1 xử lý | Header trên response trả cho client |
|---|---|---|
| Site không bật `credential_injection` | Không gọi Module 2 | `X-Module1-Credential: disabled` |
| Không có `X-Auth-User-Id` (chưa đăng nhập) | Không gọi Module 2, gửi request gốc | `X-Module1-Credential: no-user` |
| Module 2 trả `success` | Gửi request đã chèn credential | `X-Module1-Credential: injected` |
| Module 2 trả `skipped` | Gửi request gốc | `X-Module1-Credential: skipped` |
| Module 2 lỗi, sai định dạng hoặc quá 2 giây | Gửi request gốc (fail-open) | `X-Module1-Credential: fallback` |

Header `Authorization` hoặc `Cookie` đã chèn **không** được trả về cho client hay ghi ra access log.

## 7. Cấu hình site (Module 3 bổ sung trường)

```json
{
  "site_id": "site_github",
  "credential_injection": true
}
```

## 8. Thử nhanh endpoint của Module 2

```bash
curl -s -X POST http://<service-module-2>:<port>/credential-injection/inject \
  -H "Content-Type: application/json" \
  -d '{"request_id":"test-1","site_id":"site_github","user":{"user_id":"u_1024","username":"alice","roles":["member"]},"request":{"method":"GET","url":"https://github.com/settings/profile","headers":{"Accept":"text/html"}}}'
```
