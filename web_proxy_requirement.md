# Yêu cầu

## Cấu trúc thự mục

PROXY\_SYSTEM/ ├── .env.global # Biến môi trường dùng chung (Domain, Timezone, Reg istry URL...)

│ ├── m1\_proxy/ # Nhóm 1: proxy

│ ├── docker-compose.yml │ ├── container\_name\_1 # Chứa các file cấu hình, dữ liệu, log,... của cont ainer 1

│ ├── container\_name\_2 # Chứa các file cấu hình, dữ liệu, log,... của cont ainer 2

│ └── README.md │

├── m2\_contract/ # Nhóm 2: Quản lý hợp đồng, gói cước, khách hàng │ ├── docker-compose.yml

│ ├── container\_name\_1 # Chứa các file cấu hình, dữ liệu, log,... của cont ainer 1

│ ├── container\_name\_2 # Chứa các file cấu hình, dữ liệu, log,... của cont ainer 2

│ └── README.md │

├── m3\_web/ # Nhóm 3: Giao diện quản trị & Portal khách hàng │ ├── docker-compose.yml

│ ├── container\_name\_1 # Chứa các file cấu hình, dữ liệu, log,... của cont ainer 1

│ ├── container\_name\_2 # Chứa các file cấu hình, dữ liệu, log,... của cont ainer 2

│ └── README.md │

├── m4\_ids/ # Nhóm 4: Intrusion Detection System (Phát hiện xâm nhập)

│ ├── docker-compose.yml │ ├── container\_name\_1 # Chứa các file cấu hình, dữ liệu, log,... của cont ainer 1

│ ├── container\_name\_2 # Chứa các file cấu hình, dữ liệu, log,... của cont ainer 2

│ └── README.md │

```
└── m5_quota/                     # Nhóm 5: Kiểm soát băng thông, hạn ngạch & Rate limit
    ├── docker-compose.yml
    ├── container_name_1          # Chứa các file cấu hình, dữ liệu, log,... của container 1
    ├── container_name_2          # Chứa các file cấu hình, dữ liệu, log,... của container 2
    └── README.md
```

## Quy định kỹ thuật

### 2.1. Quy hoạch Port & Định danh Container

- **Tiền tố đặt tên (Naming Prefix):** Tên `container_name` và `service` bắt buộc phải bắt đầu bằng mã của module ( `m1_` , `m2_` , `m3_` , `m4_` , `m5_` ) để tránh xung đột trên toàn hệ thống.

    - _Ví dụ:_ `m1_proxy_core` , `m2_contract_db` , `m5_quota_redis` .

- **Giao tiếp nội bộ (Internal Communication):** Các module giao tiếp với nhau thông qua tên service và cổng nội bộ trên mạng ảo `proxy_system` (ví dụ: `http://m2_contract_api:8080` , `redi` `s://m5_quota_redis:6379` ). Tuyệt đối **không** dùng `localhost` hoặc IP tĩnh của máy chủ.
- **Quy hoạch dải Port ra máy Host:** Hạn chế tối đa việc mở port ( `ports:` ) ra ngoài máy chủ (đặc biệt với Database/Redis chỉ dùng `expose:` ). Nếu bắt buộc phải map port để phục vụ traffic hoặc debug, các nhóm phải tuân thủ dải port được phân bổ sau:

    - `m1_proxy` **:** `80` , `443` , và dải `8100 - 8199`
    - `m2_contract` **:** Dải `8200 - 8299`
    - `m3_web` **:** Dải `8300 - 8399`
    - `m4_ids` **:** Dải `8400 - 8499`
    - `m5_quota` **:** Dải `8500 - 8599`

### 2.2. Stateless Container & Quản lý Volume

- **Container không lưu trạng thái:** Container chỉ đóng vai trò là môi trường thực thi (Runtime). Toàn bộ dữ liệu sinh ra và file cấu hình phải nằm bên ngoài container.
- **Bind Mount đường dẫn tương đối:** Bắt buộc sử dụng đường dẫn tương đối ( `./config` , `./data` , `./logs` ) trỏ vào các thư mục con bên trong thư mục module của nhóm. **Cấm** sử dụng Docker Named Volume hoặc mount ra ngoài phạm vi thư mục của module.
- **Chế độ Read-Only cho cấu hình:** Thư mục chứa file cấu hình ( `./config` ) bắt buộc phải mount với cờ `:ro` (ví dụ: `./config:/app/config:ro` ) để ngăn chặn tiến trình bên trong container vô tình ghi đè làm sai lệch cấu hình.
- **Phân quyền file (File Permissions):** Đảm bảo user chạy tiến trình trong container (UID/GID) tương thích với user trên máy chủ để các file sinh ra trong `./data` và `./logs` không bị khóa quyền `root` .

### 2.3. Quản lý Phiên bản (Version Pinning)

- **Cấm sử dụng tag** `:latest` **:** Mọi Docker image (bao gồm cả base image hệ điều hành, ngôn ngữ lập trình, database, cache...) đều phải chỉ định rõ phiên bản cụ thể (Explicit Version Tag).

    - _Không hợp lệ:_ `postgres:latest` , `redis:alpine`
    - _Hợp lệ:_ `postgres:16.4-alpine3.20` , `redis:7.4.1-alpine3.20`

- **Đánh phiên bản cho Image tự build:** Image của từng module khi đóng gói phải gắn tag theo chuẩn Semantic Versioning ( `v1.0.0` ) hoặc mã commit Git ( `sha-xxxxxxx` ).
- **Khóa thư viện phụ thuộc:** Trong quá trình build image, bắt buộc sử dụng file lock ( `package-lock.` `json` , `go.sum` , `requirements.txt` có ghim version) để đảm bảo tính đồng nhất giữa các lần build.

### 2.4. Vận hành, Bảo mật & Tài nguyên

- **Kiểm tra sức khỏe (Healthcheck):** Mọi container đều phải khai báo block `healthcheck` trong `d` `ocker-compose.yml` . Các service phụ thuộc lẫn nhau phải dùng `depends_on` kèm điều kiện `condit` `ion: service_healthy` .
- **Giới hạn tài nguyên (Resource Limits):** Bắt buộc cấu hình giới hạn CPU và RAM ( `deploy.resou` `rces.limits` ) cho từng container để ngăn chặn tình trạng một module gặp sự cố (memory leak, loop) làm ảnh hưởng đến toàn bộ hệ thống.
- **Chính sách khởi động lại:** Thiết lập `restart: unless-stopped` cho tất cả các service để hệ thống tự phục hồi khi container gặp lỗi hoặc khi máy chủ khởi động lại.
- **Quản lý thông tin nhạy cảm (Secrets):** Tuyệt đối không hardcode mật khẩu, API key, token vào `d` `ocker-compose.yml` hay các file trong `./config` . Toàn bộ thông tin này phải được khai báo qua file `.env` (và cập nhật tên biến vào `.env.example` ).
- **Giới hạn dung lượng Log hệ thống:** Cấu hình driver `json-file` với `max-size` (ví dụ `10m` ) và `m` `ax-file` (ví dụ ☐`3` ) cho stdout/stderr của Docker để tránh đầy ổ cứng máy chủ.
