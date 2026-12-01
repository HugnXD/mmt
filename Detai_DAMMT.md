## MODULE 1: CORE PROXY & DYNAMIC ROUTER ENGINE

Đầu ra Module: Giải pháp + Plugin Go cho Traefik

## Multi-Site Routing & Asset Proxy Engineer:

- o Viết Router trong Go Plugin nhận biết Request thuộc site_id nào dựa trên Path Prefix (/google, /github) hoặc Host Header, hoặc dựa trên port kết nối.

- o Xây dựng bộ lọc /__proxy_asset để tải các tài nguyên CSS, JS, Ảnh từ CDN ngoài và tự động xử lý CORS headers.

- Interception & Contract A Client Engineer:

- o Đọc rule cấu hình (được Module 3 cung cấp qua REST API).

- o Thu thập Request/Response data, gọi sang Module 2 qua chuẩn Contract A (gRPC/HTTP). Nhận lại data đã sửa và gửi về cho Client.

- Config Poller & Performance Engineer:

- o Viết module tự động gọi API sang Module 3 mỗi 5 giây (hoặc qua WebSocket) để đồng bộ danh sách Site và Rules mới nhất vào bộ nhớ RAM, hỗ trợ cập nhật cấu hình mà không cần reload lại hệ thống.

- o Tối ưu hóa Buffer RAM khi nhận các response dung lượng lớn.

- o Cấu hình kết hợp Flaresolverr

## MODULE 2: SCRIPT EXECUTION ENGINE & ENGINE SANDBOX

Đầu ra Module: Microservice (Python / PHP / NodeJS) nhận dữ liệu từ Module 1, chạy script và trả lại dữ liệu. Tạo môi trường Docker Compose tổng hợp cho toàn hệ thống

- Contract A Server / Processor API Developer:

- o Xây dựng gRPC / REST API Server tiếp nhận Contract A từ Module 1.

- o Thiết kế định dạng trả về bao gồm: modified_headers, modified_body, status_code.

- Multi-Language Runner & Sandbox:

- o Viết bộ nạp script động (Script Runner): Tự đọc file .py hoặc .php hoặc .js từ thư mục dùng chung (hoặc lấy từ Module 3 qua Contract B).

- o Cô lập môi trường thực thi script (thông qua Docker container), thiết lập Timeout (ví dụ: script chạy quá 2 giây tự động cancel để tránh làm treo Proxy).

## HTML/Asset Rewriter Engine:

- o Xây dựng thư viện tiêu chuẩn trong Python/PHP/NodeJS giúp người viết script dễ dàng, ví dụ:

- rewrite_cdn_links(body, proxy_base_url): Tñ tìm các -°Ýng d«n domain khác trong HTML và sửa thành link qua Proxy.

- inject_js_css(body, custom_code): Chèn thêm script/style vào th» <head> ho·c <body>.

- o Tích hợp các module với nhau: Định nghĩa file docker-compose.yml duy nhất đóng gói tất cả Module.

- o Xây dựng kịch bản Test tích hợp: Giả lập gửi request qua Proxy, kiểm tra xem Module 1 có kết nối đúng Module 2 và đọc đúng Config của Module 3 hay không.


## MODULE 3: CENTRAL CONFIG SERVER, WEB UI & CENTRALIZED IDENTITY & ACCESS MANAGEMENT

Đầu ra Module: 1 Web UI + Central Management API Server (Docker container) + Plugin Auth.

## Central Config & Contract B API Developer:

- Phát triÃn Backend Server (Node.js/Go/Python) -Ã qu£n lý l°u trï File c¥u hình Multi-Site (YAML/JSON) và các File Script (.py, .php) trong các tạo ra, cho phép quản lý version để rollback khi gặp lỗi.

- Qu£n lý các Contract

## Frontend Web UI & Live Traffic Inspector:

- Xây dñng Web Dashboard: Cho phép thêm/sía/xóa Site c¥u hình, Upload file script Python/PHP.

- Xây dñng màn hình Live Traffic Inspector (k¿t nÑi WebSocket tÛi Module 1) ‐Ã soi chi ti¿t Header/Body gốc vs Header/Body sau khi bị Module 2 sửa.

## Auth Middleware Engineer - Go/Traefik:

- Vi¿t Plugin Auth cho Traefik: B¯t mÍi request tÛi các site yêu c§u b£o m­t.

- N¿u ng°Ýi dùng ch°a ng nh­p, tñ Ùng chuyÃn h°Ûng (Redirect) vÁ trang Login cça Proxy.

- KiÃm tra và gi£i mã JWT/Session Token të Cookie/Header cça Client trên m×i request.

## Identity Provider & OAuth2/SSO Developer:

- Vi¿t Identity Server (Node.js/Python/Go) h× trã ‐‐ng nh­p qua Username/Password, OAuth2 (Google, GitHub) hoặc OTP/2FA.

- Qu£n lý phân quyÁn dña trên vai trò (Role-Based Access Control - RBAC): KiÃm tra xem User A có quyền truy cập vào Site X hoặc Endpoint Y hay không.

## Credential Injection & Session Bridge Engineer:

- Xây dñng tính n ng Credential Injection: Khi ng°Ýi dùng –ã qua lÛp Auth cça Proxy, Module tự động chèn Session/Basic Auth/API Key hợp lệ của trang web đích vào Header trước khi gửi đi, giúp người dùng không cần đăng nhập lại ở trang đích.


## MODULE 4: LOG-BASED INTRUSION DETECTION SYSTEM - IDS

Đầu ra Module: Giải pháp phân tích toàn bộ file log (Access Log) và lưu lượng đi qua Proxy theo thời gian thực để phát hiện các cuộc tấn công mạng (SQL Injection, XSS, Path Traversal, Brute Force) và tự động phản ứng (chặn IP).

- Log Pipeline & Parser Engineer:

- o Cấu hình Traefik xuất Access Log dạng JSON chuẩn hóa.

- o Xây dựng đường ống thu thập log thời gian thực (Real-time Log Pipeline) sử dụng Logstash đẩy về máy phân tích.

- Detection Engine & Pattern Matcher:

- o Viết Engine phân tích log bằng Python/Go: Sử dụng bộ luật RegEx (ModSecurity CRS Rules) kết hợp thuật toán thống kê để phát hiện các chuỗi độc hại trong URL, User-Agent, Payload, và Query Parameters.

- o Phát hiện tấn công dò quét mật khẩu (Brute-force) và Rate Anomaly (gửi quá nhiều request thất bại trong thời gian ngắn).

- Active Response & Dashboard Developer:

- o Xây dựng cơ chế Auto-Block (Fail2ban style): Khi phát hiện IP độc hại, tự động gọi API cập nhật danh sách đen (Blacklist IP) trên Module 1 để chặn truy cập ngay tại tầng Proxy.

- o Xây dựng Dashboard cảnh báo an ninh thời gian thực (hiển thị bản đồ IP tấn công, loại hình tấn công, danh sách IP đang bị block).

## MODULE 5: TRAFFIC SHAPING, RATE LIMITING & QUOTA MANAGEMENT

Đầu ra Module: Giải pháp kiểm soát lưu lượng mạng để tránh một người dùng hoặc bot xài hết tài nguyên hệ thống (DDoS protection), phân phối băng thông hợp lý cho từng trang web đích.

- Rate Limiter Engine Developer:

- o Phát triển Middleware giới hạn tần suất truy cập dựa trên thuật toán Leaky Bucket hoặc Token Bucket.

- o Hỗ trợ đặt luật đa dạng: Giới hạn theo IP, theo User ID (sau khi Auth ở Module 4), hoặc theo từng Endpoint cụ thể (/api/* tối đa 10 req/s, /static/* tối đa 100 req/s).

- Bandwidth Control & Quotas Management:

- o Tích hợp tính năng tính dung lượng (Quota): Giới hạn mỗi User chỉ được download/upload tối đa (x GB/tháng, y GB/tuần, z GB/ngày) qua Proxy.

- o Trả về phản hồi chuẩn HTTP 429 Too Many Requests kèm Header Retry-After khi người dùng vượt quá ngưỡng cho phép.


## Tham khảo ví dụ giao tiếp giữa module 1 và module 2 (cần tìm hiểu và thiết kế thêm để đáp ứng yêu cầu của hệ thống)

## Request Payload (Module 1 gửi sang Module 2):

```
{
"site_id": "site_google",
"script_name": "modify_google.py",
"request": {
"url": "https://www.google.com/search?q=traefik",
"method": "GET",
"headers": { "User-Agent": "Mozilla/5.0..." }
},
"response": {
"status_code": 200,
"headers": { "Content-Type": "text/html; charset=UTF-8" },
"body_base64": "PGh0bWw+R29vZ2xlPC9odG1sPg=="
}
}
```

## Response Payload (Module 2 trả lại cho Module 1):

```
{
"status": "success",
"modified_response": {
"status_code": 200,
"headers": {
"Content-Type": "text/html; charset=UTF-8",
"X-Proxied-By": "My-MultiSite-Proxy"
},
"body_base64": "PGh0bWw+TXkgUHJveHkgU2l0ZTwvaHRtbD4="
}
}
```

[Tham khảo: https://doc.traefik.io/traefik/v3.2/](https://doc.traefik.io/traefik/v3.2/)
