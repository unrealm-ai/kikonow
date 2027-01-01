---
title: "Tự triển khai KIKO trên hệ thống chính thức"
seoTitle: "Hướng dẫn triển khai KIKO với Docker, Nginx và các biến môi trường"
description: "Hướng dẫn triển khai KIKO với ba container, bảo vệ đường dẫn nội bộ trên Nginx, cấu hình biến môi trường, nâng cấp và sao lưu."
directAnswer: "KIKO chạy ba container backend, event-hub và agent-engine cùng PostgreSQL 18 trở lên. Chỉ mở một tên miền HTTPS trỏ tới backend:8080. Tại proxy ngược, trả HTTP 403 cho /api/internal/v1/ và cả sáu đường dẫn nội bộ /mcp/*. Tắt nhật ký truy cập /tasks/ để tránh lộ mã Bearer."
category: deployment
order: 1
updatedAt: "2026-12-06"
publishedAt: "2026-12-06"
translationKey: self-hosted-deployment
tags: ["Tự triển khai", "Triển khai", "Docker", "Nginx", "PostgreSQL"]
keywords: ["Triển khai KIKO", "tự lưu trữ mã nguồn mở nhân viên AI", "nhân viên kỹ thuật số triển khai riêng", "Docker KIKONOW"]
related:
  - /vi/docs/quickstart/
  - /vi/docs/security-governance/
  - /vi/blog/openclaw-vs-kiko-cloud/
faq:
  - q: "Dịch vụ nào trong ba dịch vụ có thể được mở rộng theo chiều ngang trên nhiều bản sao?"
    a: "Cả backend (HTTP/SSE không trạng thái và nội dung Web tĩnh) và agent-engine (thực thi phiên; chỉ định mỗi phiên bản một KIKO_ENGINE_HOST_ID duy nhất, ổn định) chia tỷ lệ theo chiều ngang trên nhiều bản sao. event-hub sử dụng mô hình dự phòng hoạt động toàn cầu — bạn có thể chạy các phiên bản dự phòng nóng và Khóa tư vấn PostgreSQL sẽ tự động chọn người lãnh đạo hoạt động."
  - q: "Nếu tôi bật tính năng lưu trữ đối tượng tương thích với S3, tôi có còn cần ổ đĩa cục bộ dùng chung không?"
    a: "Đúng. S3 (được kích hoạt qua KIKO_STORAGE_S3_*) lưu trữ nội dung Skill bất biến và ghim các phiên bản tệp có thể phân phối. Các thư mục làm việc của môi trường thử nghiệm và lịch sử phiên gốc vẫn yêu cầu hệ thống tệp POSIX, do đó, việc triển khai sản xuất nhiều bản sao phải gắn cùng một ổ đĩa liên tục có khả năng khóa tại /mnt/kikonow cho backend và agent-engine."
  - q: "Thứ tự khuyến nghị khi nâng cấp lên phiên bản mới là gì?"
    a: "Trước tiên, sao lưu PostgreSQL, tệp .env và các ổ đĩa lưu trữ lâu dài. Dừng event-hub cũ đúng quy trình để giải phóng khóa PostgreSQL. Khởi động event-hub mới để tự động cập nhật cấu trúc dữ liệu SQL. Sau đó chạy tác vụ backend sync-catalog một lần để cập nhật danh mục tích hợp. Cuối cùng, nâng cấp lần lượt backend và agent-engine, đặt stop_grace_period ít nhất 90 giây."
---

Hướng dẫn này tóm tắt tài liệu tham khảo triển khai kho lưu trữ tại [docs/deployment.md](https://github.com/unrealm-ai/kikonow/blob/main/docs/deployment.md) dành cho các nhóm kỹ thuật và vận hành triển khai **KIKO (KIKONOW, `kikoteam.com`)** trong sản xuất trên các máy chủ chuyên dụng hoặc mạng công ty riêng.

## 1. Kiến trúc container trong môi trường vận hành

| Dịch vụ | Hình ảnh container | Cổng mặc định | Mô hình chia tỷ lệ | Trách nhiệm |
| :--- | :--- | :--- | :--- | :--- |
| `backend` | `ghcr.io/unrealm-ai/kikonow/backend` | `8080` | **Có thể mở rộng theo chiều ngang** | Điểm truy cập lưu lượng truy cập công cộng duy nhất (API, SSE, gói tĩnh Web, `/docs`, `/blog`, `/healthz`, `/readyz`) |
| `event-hub` | `ghcr.io/unrealm-ai/kikonow/event-hub` | `8081` (đầu dò) / `8082` (bên trong) | **Chế độ chờ hoạt động toàn cầu** | Bầu cử lãnh đạo thông qua Khóa tư vấn PostgreSQL; chạy di chuyển lược đồ tự động, duy trì các kết nối IM gửi đi và lên lịch trình kích hoạt Cron |
| `agent-engine` | `ghcr.io/unrealm-ai/kikonow/agent-engine` | `8083` (đầu dò cục bộ) | **Có thể mở rộng theo chiều ngang** | Yêu cầu `KIKO_ENGINE_HOST_ID` độc đáo, ổn định; giới hạn các phiên đồng thời trên mỗi máy chủ với `KIKO_ENGINE_CAPACITY` (`100` mặc định) |
| `postgres` | `postgres:18.7` | `5432` | HA bản sao chính / PG được quản lý | Lưu trữ thông tin về miền, phiên bản cấu hình, tham chiếu thông tin xác thực được mã hóa và các sự kiện phiên đáng tin cậy |

Khi nâng cấp từ PostgreSQL 16, hãy dừng ghi và sao lưu cơ sở dữ liệu, cấu hình và bộ nhớ lâu dài. Khôi phục bản sao lưu vào ổ đĩa mới của PostgreSQL 18 gắn tại `/var/lib/postgresql`. Giữ lại ổ đĩa cũ để có thể quay lại phiên bản trước. Nếu phát hiện ổ đĩa cũ, `./start.sh` sẽ thoát trước khi dừng các dịch vụ đang chạy.

> [!CAUTION]
> **Không bao giờ để các cổng `event-hub`, `agent-engine` hoặc `postgres` tiếp cận với Internet công cộng.** Chỉ định tuyến một miền HTTPS công khai duy nhất tới `backend:8080`.

## 2. Proxy ngược Nginx & Chặn đường dẫn nội bộ bắt buộc

Vì `backend:8080` phục vụ cả các tuyến công cộng và điểm cuối liên dịch vụ nội bộ, **proxy ngược công khai của bạn phải trả về HTTP `403` cho các tiền tố sau**:

- `/api/internal/v1/`
- `/mcp/task-delegation`
- `/mcp/platform-plugins/`
- `/mcp/task-space-history`
- `/mcp/task-progress`
- `/mcp/human-confirmations/`
- `/mcp/work-items/`

Khối máy chủ Nginx tham khảo:

```nginx
server {
    listen 443 ssl http2;
    server_name kiko.example.com;

    # 1. Block public access to internal collaboration APIs and internal MCP endpoints
    location ~ ^/(api/internal/v1|mcp/(task-delegation|task-space-history|task-progress|human-confirmations|work-items|platform-plugins))(/|$) {
        return 403;
    }

    # 2. /tasks/<token> carries a bearer token — never log raw URIs or error details
    location ^~ /tasks/ {
        access_log off;
        error_log /dev/null crit;
        proxy_pass http://kiko_backend;
        proxy_http_version 1.1;
        proxy_set_header Host $host;
        proxy_set_header X-Forwarded-Proto $scheme;
        proxy_cache off;
    }

    # 3. Disable buffering for real-time SSE event streams
    location ~ ^/api/v1/.*/events/stream$ {
        proxy_pass http://kiko_backend;
        proxy_http_version 1.1;
        proxy_set_header Connection "";
        proxy_set_header Host $host;
        proxy_set_header X-Forwarded-Proto $scheme;
        proxy_buffering off;
        proxy_cache off;
        proxy_read_timeout 3600s;
    }

    # 4. All other public routes (SPA workbench, /docs/, /blog/, /llms.txt, etc.)
    location / {
        proxy_pass http://kiko_backend;
        proxy_http_version 1.1;
        proxy_set_header Host $host;
        proxy_set_header X-Real-IP $remote_addr;
        proxy_set_header X-Forwarded-For $proxy_add_x_forwarded_for;
        proxy_set_header X-Forwarded-Proto $scheme;
        client_max_body_size 100m;
    }
}
```

## 3. Tham chiếu các biến môi trường cốt lõi

| Biến | (Các) dịch vụ | Bắt buộc | Mô tả |
| :--- | :--- | :---: | :--- |
| `DATABASE_URL` | `backend` / `agent-engine` | Có | PostgreSQL 18+ kết nối DSN (`event-hub` sử dụng `EVENT_HUB_DATABASE_URL`) |
| `KIKO_AUTH_SECRET` | `backend` | Có | Khóa ngẫu nhiên có entropy cao (** ≥32 byte**) để ký phiên và mã hóa thông tin xác thực cơ sở dữ liệu; **không bao giờ xoay bất cẩn sau khi khởi tạo** |
| `KIKO_PUBLIC_ORIGIN` | `backend` | Có | Nguồn gốc trình duyệt bên ngoài (ví dụ: `https://kiko.example.com`, không có `/` ở cuối) |
| `KIKO_ENGINE_TOKEN` | `backend` / `agent-engine` | Có | Mã thông báo xác thực được chia sẻ nội bộ (** ≥32 byte**, phải khớp trên cả hai dịch vụ) |
| `KIKO_HUB_TOKEN` | `backend` / `event-hub` | Có | Mã thông báo xác thực được chia sẻ nội bộ (** ≥32 byte**, phải khớp trên cả hai dịch vụ) |
| `KIKO_STORAGE_LOCAL_ROOT` | `backend` / `agent-engine` | Không | Thư mục gốc để lưu trữ liên tục (mặc định container: `/mnt/kikonow`) |
| `KIKO_STORAGE_S3_*` | `backend` / `agent-engine` | Không | Việc đặt bất kỳ biến nào sẽ cho phép lưu trữ tương thích với S3; cấu hình không đầy đủ không thành công nhanh khi khởi động (không có dự phòng im lặng cho đĩa cục bộ) |
| `KIKO_TRUSTED_PROXY_CIDRS` | `backend` | Không | Mạng con proxy ngược đáng tin cậy (CIDR được phân tách bằng dấu phẩy) |
| `KIKO_MCP_PRIVATE_CIDRS` | `backend` | Không | Chỉ nhập kế thừa. Sau khi khởi tạo, hãy quản lý quyền truy cập MCP riêng tư trong Quản trị nền tảng → Tích hợp; không cần khởi động lại. |
| `KIKO_ALLOW_HTTP_IP_ORIGIN` | `backend` | Không | Chỉ đặt rõ ràng thành `true` để truy cập HTTP + IP đơn giản trên các mạng riêng đáng tin cậy |

## 4. Ba tài sản thiết yếu cần sao lưu (DR & Nâng cấp)

1. **Kết xuất PostgreSQL đầy đủ** (`pg_dump` hoặc ảnh chụp nhanh khối lượng nhất quán);
2. **Tệp cấu hình & bí mật**: `.env` (đặc biệt là `KIKO_AUTH_SECRET`) và `.kiko-local/`;
3. **Lưu trữ liên tục và lưu trữ đối tượng**: `KIKO_STORAGE_LOCAL_ROOT` (tệp dự án, lịch sử phiên, biên nhận tải lên) cùng với các sản phẩm và gói Skill bất biến cục bộ hoặc S3.
