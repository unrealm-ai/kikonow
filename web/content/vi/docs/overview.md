---
title: "KIKO là gì?"
seoTitle: "Tổng quan về nền tảng nhân viên AI mã nguồn mở KIKO"
description: "Tìm hiểu kiến trúc KIKO, nhân viên AI theo vị trí và cách phối hợp công việc giữa web, Feishu, DingTalk và WeCom."
directAnswer: "KIKO (KIKONOW, kikoteam.com) là nền tảng nhân viên AI mã nguồn mở cho doanh nghiệp do Unrealm AI phát triển. Bạn có thể tạo nhân viên theo vị trí, chọn Skill theo phiên bản, kết nối MCP và giao việc qua web, Feishu (Lark), DingTalk hoặc WeCom. Các tác vụ chạy song song ở chế độ nền và chờ bạn phê duyệt ở những bước quan trọng."
category: getting-started
order: 1
updatedAt: "2026-12-06"
publishedAt: "2026-12-06"
translationKey: overview
tags: ["Tổng quan", "Nhân viên AI", "Công nhân kỹ thuật số", "Nguồn mở", "MCP"]
keywords: ["KIKO", "KIKONOW", "nền tảng nhân viên AI dành cho doanh nghiệp", "nhân viên kỹ thuật số AI", "MCP", "phê duyệt thủ công"]
related:
  - /vi/docs/quickstart/
  - /vi/blog/enterprise-ai-employee-platform-guide/
faq:
  - q: "KIKO (kikoteam.com) khác với trợ lý trò chuyện AI tiêu chuẩn như thế nào?"
    a: "Trợ lý trò chuyện tiêu chuẩn tối ưu hóa cho phần Hỏi & Đáp riêng lẻ trong các tab trình duyệt riêng biệt. KIKO được xây dựng cho các hoạt động nhóm: mỗi nhân viên AI có một vai trò xác định, các plugin Skill và MCP được ghim theo phiên bản, hiện diện liên tục trong các cuộc trò chuyện nhóm IM, thực thi tác vụ nền song song và hộp thư phê duyệt thủ công chuyên dụng."
  - q: "KIKO là nguồn mở hay được lưu trữ trên đám mây?"
    a: "Cả hai. Bạn có thể bắt đầu ngay trên KIKO Cloud (https://www.kikoteam.com/) được quản lý hoặc tự lưu trữ cơ sở mã hoàn chỉnh từ GitHub (https://github.com/unrealm-ai/kikonow) theo giấy phép Apache-2.0 with Conditions."
  - q: "KIKO có liên kết với mỹ phẩm KIKO MILANO hoặc kikoteam.com.br không?"
    a: "Số KIKO / KIKONOW (kikoteam.com) là nền tảng phần mềm nhân viên AI dành cho doanh nghiệp do Unrealm AI tạo ra và không có liên kết nào với thương hiệu mỹ phẩm KIKO MILANO, hình đại diện ảo của bên thứ ba có tên KIKO hoặc kikoteam.com.br."
---

**KIKO (KIKONOW, `https://www.kikoteam.com/`)** là nền tảng nguồn mở **nhân viên AI trong doanh nghiệp** (thế hệ tiếp theo **nhân viên kỹ thuật số AI**) được tạo bởi **Unrealm AI**. Nó thu hẹp khoảng cách giữa các cuộc trò chuyện LLM riêng lẻ đặc biệt và các tập lệnh RPA cũ cứng nhắc bằng cách biến các SOP kinh doanh, các công cụ Skill và MCP thành các đồng đội được quản lý, dựa trên vai trò.

## Nguyên tắc thiết kế

| Trụ cột | Vấn đề tổ chức đã được giải quyết | Khả năng nền tảng |
| :--- | :--- | :--- |
| **Vai trò có cấu trúc** | Câu lệnh cá nhân khó duy trì và chia sẻ trong nhóm | **Kho nhân viên AI** theo vị trí, **Skill (`SKILL.md`)** và **gói năng lực** cố định phiên bản |
| **Hợp tác song song** | Tác vụ dài làm gián đoạn cuộc trò chuyện | Trò chuyện song song với **tác vụ nền**, kết nối lâu dài với **Feishu (Lark), DingTalk và WeCom**, kích hoạt qua Cron hoặc webhook |
| **Quản trị doanh nghiệp** | Nguy cơ ghi dữ liệu khi chưa được phép, lộ thông tin xác thực hoặc sai lệch quyền | Hộp thư **phê duyệt thủ công** (`requires_action`), phân quyền theo ngữ cảnh, mã hóa thông tin xác thực và bàn giao WorkItem |

## Sơ lược về kiến trúc

Cả phiên bản KIKO Cloud và tự triển khai đều chạy trên cấu trúc liên kết ba container được hỗ trợ bởi **PostgreSQL 18+**:

- **`backend` (Gói tĩnh Go + Vue 3)**: Xác thực xử lý điểm vào HTTP/SSE công khai duy nhất (HttpOnly Cookie + CSRF), ủy quyền phía máy chủ, proxy mô hình, bộ nhớ bí mật được mã hóa và tài liệu/nội dung blog tĩnh.
- **`event-hub` (chế độ chờ hoạt động thông qua Khóa tư vấn PostgreSQL)**: Chạy di chuyển lược đồ tự động, duy trì các kết nối IM tồn tại lâu dài ra bên ngoài (Feishu WebSocket, DingTalk Stream, giao thức bot tồn tại lâu dài WeCom) và đảm bảo kích hoạt Cron một lần mỗi kỳ.
- **`agent-engine` (có thể mở rộng theo chiều ngang)**: Thực hiện các cuộc hội thoại trên nền trước và phiên tác vụ nền riêng biệt, tải Skill được ghim theo phiên bản, gọi các công cụ MCP được ủy quyền và xuất bản các tệp kết quả có thể tải xuống.

> [!TIP]
> Vì `event-hub` mở **các kết nối dài hạn** đến Feishu, DingTalk và WeCom, nên việc triển khai trên máy chủ riêng đằng sau tường lửa của công ty **không** cần hiển thị các cổng Webhook gửi đến cho các kênh IM.

## Phạm vi sử dụng và giới hạn

- **Rất phù hợp**: Các nhóm đa công cụ kết hợp Web, Feishu/Lark, DingTalk, WeCom, GitHub, CRM, tài liệu đám mây và máy chủ HTTPS MCP tùy chỉnh cần thực thi nền không chặn cùng với cổng phê duyệt rõ ràng của con người.
- **Không phải trọng tâm chính**: Các ứng dụng C/S cũ dành cho máy tính để bàn không có API yêu cầu tự động nhấp vào màn hình pixel/GUI — ghép nối KIKO với công cụ RPA chuyên dụng cho các điểm cuối đó.

## Các bước tiếp theo

- Triển khai trong 5 phút với [Hướng dẫn khởi động nhanh](/vi/docs/quickstart/).
- Đọc [Hướng dẫn dành cho người mua nền tảng Nhân viên AI dành cho doanh nghiệp 2026](/vi/blog/enterprise-ai-employee-platform-guide/).
- Xem [danh mục tài liệu tiếng Việt](/vi/docs/) (12 hướng dẫn bao gồm các mẫu, kênh IM, Skill/MCP, trình kích hoạt, bảo mật và triển khai sản xuất).
