---
title: "Kết nối Feishu (Lark), DingTalk và WeCom"
seoTitle: "Hướng dẫn thiết lập kết nối lâu dài với Feishu, DingTalk và WeCom"
description: "Thiết lập Feishu, DingTalk và WeCom, kiểm soát quyền và chia sẻ ngữ cảnh giữa các nhóm trong KIKO."
directAnswer: "Dịch vụ event-hub kết nối với Feishu qua WebSocket, DingTalk qua Stream và WeCom qua kết nối lâu dài của bot thông minh. Các kết nối đều bắt đầu từ bên trong nên không cần mở cổng webhook công khai. Mặc định cho phép tra cứu giữa các nhóm. Tin nhắn riêng luôn được tách biệt."
category: channels
order: 1
updatedAt: "2026-12-31"
publishedAt: "2026-12-06"
translationKey: im-channels
tags: ["Feishu", "Lark", "DingTalk", "WeCom", "Kết nối lâu dài", "Nhóm chéo"]
keywords: ["Feishu nhân viên AI", "Robot AI Lark", "DingTalk nhân viên AI", "WeCom nhân viên AI", "Feishu WebSocket", "Luồng DingTalk"]
related:
  - /vi/docs/automation-triggers/
  - /vi/docs/security-governance/
  - /vi/blog/cross-im-wecom-feishu-dingtalk/
faq:
  - q: "Tôi có cần IP công cộng hoặc mở các cổng vào để kết nối Feishu, DingTalk hoặc WeCom trên mạng riêng tự triển khai không?"
    a: "Không. Trung tâm sự kiện của KIKO bắt đầu các kết nối gửi đi bằng cách sử dụng Feishu WebSocket, DingTalk Stream và giao thức tồn tại lâu dài của bot thông minh WeCom. Miễn là máy chủ có thể thực hiện các yêu cầu HTTPS/WSS gửi đi tới các miền nền tảng chính thức, thì tin nhắn sẽ được truyền theo cả hai cách."
  - q: "Nếu tôi thêm cùng một nhân viên AI vào nhiều cuộc trò chuyện nhóm, liệu các tin nhắn bí mật từ Nhóm A có thể bị rò rỉ vào Nhóm B không?"
    a: "Trong cùng không gian làm việc, các nhóm và cuộc trò chuyện riêng được phép dùng nhân viên này có thể tra cứu lịch sử mọi nhóm mà nhân viên đọc được, kể cả ở kênh khác. Tin nhắn riêng luôn được tách biệt."
  - q: "Việc thay đổi hoặc hủy bỏ thông tin đăng nhập của bot có khiến các quyền cũ liên kết chéo với các tài khoản không phù hợp không?"
    a: "Không. Trước khi lưu liên kết lại thông tin xác thực, giao diện người dùng sẽ liệt kê tất cả danh sách cho phép/danh sách từ chối bị ảnh hưởng, ánh xạ danh tính và quy tắc chia sẻ nhóm. Sau khi được xác nhận, các tham chiếu danh tính bên ngoài gắn với kỷ nguyên thông tin xác thực trước đó sẽ tự động bị vô hiệu hóa trong quá trình ủy quyền thời gian chạy để ngăn chặn tình trạng leo thang giữa các bên thuê."
---

Trong **KIKO (KIKONOW, `kikoteam.com`)**, một nhân viên AI duy nhất có thể hoạt động đồng thời trong **Web bàn làm việc, Feishu (Lark), DingTalk và WeCom** trong khi chia sẻ một bộ hướng dẫn vai trò, Gói năng lực và bản ghi tác vụ.

## 1. So sánh kênh IM và Bàn làm việc trên web

Đi tới **Nhân viên AI → chọn nhân viên → Kênh** để liên kết từng kênh một cách độc lập:

| Kênh | Giao thức vận chuyển | Phương pháp giới thiệu | Khả năng tương tác và thư mục |
| :--- | :--- | :--- | :--- |
| **Feishu (Lark)** | Kết nối lâu dài WebSocket chính thức | **Tạo ứng dụng mã QR** hoặc ID ứng dụng / Bí mật ứng dụng thủ công | DM, trình kích hoạt `@` / từ khóa / biểu thức chính quy nhóm, **trả lời chuỗi tại chỗ**, phân tích văn bản đa dạng thức (`post`), phản ứng Markdown và biểu tượng cảm xúc, đồng bộ hóa ảnh chụp nhanh thư mục bộ phận/thành viên, lịch sử nhóm gần đây và chia sẻ giữa các nhóm |
| **DingTalk** | Dòng chính thức kết nối lâu dài | **Đăng ký mã QR** hoặc thủ công ID khách hàng / Bí mật khách hàng | DM (bao gồm tệp đính kèm), trình kích hoạt `@` nhóm, văn bản đa dạng thức gửi đến (các mục phụ văn bản `richText`), trả lời Markdown, đồng bộ hóa ảnh chụp nhanh thư mục bộ phận/thành viên |
| **WeCom** | Kết nối lâu dài của bot thông minh chính thức | Ủy quyền chính thức hoặc thủ công Bot ID / Bot Secret (danh tính được xác nhận trên tin nhắn đáng tin cậy đầu tiên) | DM, trình kích hoạt nhóm `@`, phương tiện hỗn hợp (các mục con văn bản `mixed`) và phân tích cú pháp văn bản được trích dẫn, cửa sổ lịch sử nhóm gần đây, tìm kiếm từ khóa liên hệ & **ánh xạ mã xác minh do quản trị viên chuyển tiếp** |
| **Bàn làm việc trên web** | HTTP + SSE có cùng nguồn gốc | Được bật theo mặc định khi tạo nhân viên | DM cố định liên tục, trò chuyện nhóm trên web nhiều người dùng, nhiều nhân viên, cây tệp dự án DM và tải lên bằng cách kéo và thả, thẻ tiến độ nhiệm vụ trực tiếp |

> [!WARNING]
> **Ranh giới văn bản đa dạng thức và tệp đính kèm hiện tại**: Trên cả ba kênh IM, văn bản đa dạng thức và tin nhắn hỗn hợp giữ nguyên tiêu đề, văn bản, liên kết, đề cập `@`, khối mã và văn bản được trích dẫn theo thứ tự ban đầu. **Các hình ảnh và tin nhắn thoại gửi đến độc lập hiện bị bỏ qua dưới dạng phần giữ chỗ** và không được tải xuống hoặc gửi tới mô hình. Để phân tích tài liệu, bảng tính hoặc tệp video, hãy tải tệp đính kèm lên qua **Web DM** hoặc **DingTalk DM**.

## 2. Các cách kết nối chính

1. **Ba tín hiệu trạng thái độc lập**: Thẻ kênh báo cáo riêng biệt **Đã lưu cấu hình**, **Thông tin xác thực đã được xác minh**, **Kết nối trực tuyến** và dấu thời gian gửi/nhận chính hãng mới nhất — việc lưu thông tin xác thực không bao giờ bị nhầm lẫn với kết nối đang hoạt động.
2. **Chẩn đoán quyền Feishu**: Các ứng dụng được tạo thông qua khả năng hiển thị thư mục yêu cầu quét QR của Feishu theo mặc định. Giao diện người dùng đọc bảng quan sát quyền trực tiếp cho kỷ nguyên thông tin xác thực đang hoạt động và cung cấp liên kết ủy quyền lại bằng một cú nhấp chuột bất cứ khi nào thiếu phạm vi.
3. **Ảnh chụp nhanh thư mục**: Feishu (Lark) và DingTalk hỗ trợ truy sâu vào cây tổ chức và đệ quy **bao gồm các phòng ban**, với các ảnh chụp nhanh mới có hiệu lực trong **24 giờ**. Vì WeCom không hiển thị API cây tổ chức cho hoạt động tích hợp này nên hãy tìm kiếm người liên hệ trong **Tài nguyên → Xác minh danh tính và thư mục kênh** và hoàn tất liên kết mã xác minh — **không thể thêm trực tiếp ID tìm kiếm chưa được ánh xạ vào danh sách cho phép**.
4. **Cấu hình sử dụng thống nhất**: Danh sách cho phép/danh sách từ chối của người dùng, bộ phận và nhóm (từ chối được ưu tiên), cùng với các quy tắc kích hoạt từ khóa và biểu thức chính quy trên tất cả các kênh, được quản lý tập trung trong **Cấu hình sử dụng thống nhất** của nhân viên; biểu mẫu thông tin xác thực chỉ xử lý các khóa và bật/tắt các nút chuyển đổi.
5. **Các công cụ kinh doanh bị ràng buộc**: Các bot Feishu và WeCom đã được xác minh có thể sử dụng trực tiếp các công cụ kinh doanh đủ điều kiện của chúng trong các cuộc trò chuyện và trình kích hoạt được ủy quyền mà không cần có thông tin xác thực gói năng lực hoặc trùng lặp. Các công cụ kinh doanh Feishu sử dụng CLI của bot bị ràng buộc ở cả chế độ xử lý và chế độ Podman mà không cần dự phòng MCP tự động. WeCom chỉ hiển thị các công cụ được cấp cho bot đó. DingTalk không tự động gắn kết phê duyệt hoặc tra cứu cuộc họp. Các tài liệu, bảng tính, Wiki, Lịch, Biên bản và Việc cần làm của nó sử dụng các URL MCP được lưu trữ trên DingTalk được ủy quyền riêng. Các hạn chế của gói hiện tại vẫn có hiệu lực. Việc gửi tin nhắn và tệp đính kèm không thay đổi.

## 3. Cách ly lịch sử nhóm & chia sẻ giữa các nhóm

**Tất cả nhóm (mặc định)** Trong cùng không gian làm việc, các nhóm và cuộc trò chuyện riêng được phép dùng nhân viên này có thể tra cứu lịch sử mọi nhóm mà nhân viên đọc được, kể cả ở kênh khác. Tin nhắn riêng luôn được tách biệt. Nhân viên đã có quy tắc sẽ tiếp tục dùng chia sẻ tùy chỉnh sau khi nâng cấp. Chọn Chỉ nhóm hiện tại để tắt tra cứu giữa các nhóm. Chia sẻ tùy chỉnh hỗ trợ hai loại quy tắc.

1. **Nhóm dự án chia sẻ (Hai chiều)**: Đặt các nhóm liên quan cho cùng một dự án vào một tập hợp được kết nối với nhau để các lệnh gọi được ủy quyền có thể đọc ngữ cảnh gần đây từ các nhóm anh chị em theo chính sách;
2. **Đồng bộ hóa thông tin trực tiếp (Một chiều)**: Cấp cho các thành viên hoặc nhóm mục tiêu được chỉ định **quyền truy cập đọc một chiều** vào lịch sử gần đây từ các nhóm nguồn được chỉ định, ngăn chặn các cuộc thảo luận nội bộ bị rò rỉ ngược.

> [!IMPORTANT]
> **Chọn một nhóm trong giao diện người dùng**, **quyền gọi nhân viên**, **quyền sử dụng CapabilityPackage** và **quyền đọc lịch sử của nhóm khác** là **4 quyền hoàn toàn độc lập**. `backend` xác minh từng cái một trước khi thực hiện.
