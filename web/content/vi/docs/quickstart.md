---
title: "Bắt đầu trong 5 phút với KIKO Cloud hoặc Docker"
seoTitle: "Khởi chạy nền tảng nhân viên AI KIKO trong 5 phút"
description: "Dùng thử KIKO Cloud hoặc tự khởi chạy KIKO cục bộ với Docker Compose và ./start.sh."
directAnswer: "Đăng ký tại kikoteam.com/register để dùng thử ba tình huống tương tác trên KIKO Cloud. Nếu muốn tự triển khai, hãy sao chép kho github.com/unrealm-ai/kikonow và chạy ./start.sh với Docker Compose v2. Sau vài phút, bạn có thể truy cập hệ thống tại http://localhost:18080."
category: getting-started
order: 2
updatedAt: "2026-12-06"
publishedAt: "2026-12-06"
translationKey: quickstart
tags: ["Bắt đầu nhanh", "Docker", "Tự triển khai", "MCP"]
keywords: ["Bắt đầu nhanh KIKO", "cài đặt KIKONOW", "tự lưu trữ nhân viên AI", "đồng nghiệp AI mã nguồn mở Docker"]
related:
  - /vi/docs/overview/
  - /vi/blog/enterprise-ai-employee-platform-guide/
steps:
  - name: "Chọn KIKO Cloud hoặc sao chép kho mã nguồn mở"
    text: "Đăng ký tại https://www.kikoteam.com/register để sử dụng đám mây không cần tự vận hành hoặc chạy git clone https://github.com/unrealm-ai/kikonow.git và thực thi ./start.sh."
  - name: "Tạo tài khoản quản trị ban đầu"
    text: "Đăng ký bằng email và mật khẩu tại http://localhost:18080. Tài khoản đăng nhập thành công đầu tiên sẽ tự động trở thành quản trị viên nền tảng."
  - name: "Cấu hình và kiểm tra kết nối LLM"
    text: "Trong Tài nguyên -> Mô hình, thêm mô hình bằng giao thức Chat Completions, OpenAI Responses hoặc Anthropic Messages, chạy Kiểm tra kết nối và lưu."
  - name: "Khởi tạo nhân viên AI từ mẫu"
    text: "Mở Kho nhân viên AI, chọn mẫu đã tuyển chọn và hoàn thành trình hướng dẫn 3 bước (thiết lập vai trò, mô hình & tích hợp, xác nhận)."
  - name: "Giao tác vụ nền chạy song song"
    text: "Giao việc gồm nhiều bước trong cuộc trò chuyện trên bàn làm việc. Bạn có thể tiếp tục trò chuyện trong khi tác vụ tạo các tệp kết quả để tải xuống."
faq:
  - q: "Các điều kiện tiên quyết cho Docker tự triển khai cục bộ là gì?"
    a: "macOS 13.3+ hoặc Linux (Ubuntu 22.04+ / Debian 11+), Git, Docker Engine và Docker Compose v2 với ít nhất 2 lõi CPU, RAM 4 GB và dung lượng ổ đĩa trống 10 GB."
  - q: "Tôi có cần máy chủ thư SMTP để kiểm tra cục bộ không?"
    a: "Không. Bản cài đặt mới cho phép đăng ký email + mật khẩu trực tiếp (8–72 UTF-8 byte) mà không cần SMTP. Bạn có thể tùy chọn định cấu hình và kiểm tra SMTP sau trong Quản trị nền tảng."
  - q: "KIKO hỗ trợ giao thức API LLM nào?"
    a: "KIKO hỗ trợ Chat Completions (OpenAI, DeepSeek, Qwen, vLLM, tương thích với Ollama), API OpenAI Responses và API Anthropic Messages."
---

Chọn **KIKO Cloud** (không cần thiết lập) hoặc **bản mã nguồn mở chạy trên Docker** để khởi chạy tác vụ nền đầu tiên với **KIKO (KIKONOW, `kikoteam.com`)** trong khoảng 5 phút.

## Cách 1. Dùng KIKO Cloud mà không cần tự vận hành

1. Đăng ký tại [https://www.kikoteam.com/register](/register?lang=vi).
2. Mở **Kho nhân viên AI** và thử **3 mẫu môi trường thử nghiệm tích hợp**:
   - Phân loại khiếu nại khách hàng song song
   - Theo dõi việc cần làm sau cuộc họp
   - Khắc phục sự cố cảnh báo thanh toán tự động
3. Hoặc chọn bất kỳ mẫu chính thức được tuyển chọn nào và nhấp vào **Tạo từ mẫu** để ra mắt một đồng đội trực tiếp.

## Cách 2. Tự triển khai cục bộ với Docker Compose

### 1. Điều kiện tiên quyết

- macOS 13.3+ hoặc Linux (khuyên dùng Ubuntu 22.04+ / Debian 11+)
- Git, **Docker Engine** và **Docker Compose v2**
- Tối thiểu **2 vCPU, RAM 4 GB, ổ đĩa 10 GB**

### 2. Sao chép và bắt đầu

```sh
git clone https://github.com/unrealm-ai/kikonow.git
cd kikonow
./start.sh
```

Trong lần chạy đầu tiên, `./start.sh` tạo tệp `.env` với quyền `0600` để lưu thông tin bí mật (`KIKO_AUTH_SECRET`, thông tin xác thực DB), xây dựng các container, khởi động PostgreSQL 18.7, áp dụng di chuyển qua `event-hub`, chạy `template-catalog` để tạo **7 mẫu vai trò tích hợp sẵn, 15 Skill chính thức, 3 plugin CLI và plugin MCP chính thức**, đồng thời khởi chạy `agent-engine`.

Khi hệ thống sẵn sàng, hãy mở địa chỉ sau.

```text
http://localhost:18080
```

> [!IMPORTANT]
> **Tài khoản đầu tiên đăng ký và đăng nhập** sẽ là quản trị viên nền tảng (`is_platform_admin`). Sau khi khởi tạo, đừng tùy tiện thay đổi `KIKO_AUTH_SECRET` vì hệ thống dùng khóa này để mã hóa thông tin xác thực của mô hình và plugin.

### 3. Thêm hồ sơ mô hình

1. Điều hướng đến **Tài nguyên → Mô hình** và nhấp vào **Thêm mô hình**.
2. Chọn một giao thức (`Chat Completions`, `Responses` hoặc `Anthropic Messages`), cung cấp URL cơ sở, ID mô hình và khóa API.
3. Nhấp vào **Kiểm tra kết nối**. KIKO kết nối thử từ backend và chỉ cho phép lưu sau khi phép thử văn bản thành công.

### 4. Lưu ý khi triển khai chính thức

Khi triển khai chính thức sau Nginx, Caddy hoặc Kubernetes Ingress, chỉ mở `backend:8080` qua HTTPS và **chặn các đường dẫn nội bộ** (`/api/internal/v1/` và điểm cuối `/mcp/*` nội bộ) ở lớp proxy. Xem hướng dẫn kho lưu trữ đầy đủ tại [docs/deployment.md](https://github.com/unrealm-ai/kikonow/blob/main/docs/deployment.md) hoặc [Hướng dẫn tự triển khai](/vi/docs/self-hosted-deployment/).
