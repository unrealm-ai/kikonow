---
title: "Một nhân viên AI kết nối nhóm khách hàng trên WeCom, nhóm kỹ thuật trên Feishu và khâu phê duyệt trên DingTalk"
seoTitle: "Hướng dẫn kết nối WeCom, Feishu (Lark) và DingTalk với nhân viên AI"
description: "Dùng một nhân viên AI để kết nối WeCom, Feishu và DingTalk, phân quyền theo nhóm và chia sẻ thông tin một chiều."
directAnswer: "Nhiều doanh nghiệp trao đổi với khách hàng qua WeCom, lưu tài liệu kỹ thuật trên Feishu và duyệt công việc trên DingTalk. KIKO cho phép một nhân viên AI kết nối đồng thời với cả ba qua các kết nối lâu dài từ bên trong ra ngoài. Chia sẻ tùy chỉnh hỗ trợ quyền đọc một chiều."
category: practice
order: 6
diagram: cross-im
publishedAt: "2026-12-06"
updatedAt: "2026-12-31"
translationKey: cross-im-wecom-feishu-dingtalk
tags: ["Cộng tác qua IM", "WeCom", "Feishu", "DingTalk", "Cẩm nang"]
keywords: ["kết nối WeCom và Feishu", "chéo IM nhân viên AI", "Tích hợp Feishu DingTalk WeCom", "Trợ lý AI WeCom", "quy trình làm việc đa IM dành cho doanh nghiệp", "KIKO", "KIKONOW"]
related:
  - /vi/docs/im-channels/
  - /vi/docs/human-in-the-loop/
  - /vi/docs/security-governance/
faq:
  - q: "Nếu nhóm khách hàng WeCom và nhóm kỹ thuật Feishu (Lark) nội bộ kết nối với cùng một nhân viên AI, khách hàng có thể xem tin nhắn nội bộ không?"
    a: "Theo mặc định, nhóm khách hàng có thể tra cứu tin nhắn nội bộ. Trước khi kết nối, chọn Chia sẻ tùy chỉnh để chỉ cho nhóm nội bộ đọc nhóm khách hàng, hoặc chọn Chỉ nhóm hiện tại."
  - q: "WeCom không hiển thị toàn bộ cây tổ chức cho bot của chúng tôi — làm cách nào để quản trị viên hạn chế những người có thể gọi nhân viên AI?"
    a: "Trong Tài nguyên -> Xác minh danh mục & danh mục kênh trong KIKO, quản trị viên tìm kiếm địa chỉ liên hệ WeCom theo từ khóa và chia sẻ mã xác minh để hoàn tất liên kết. Chỉ ID gọi lại đã được xác minh mới có thể được thêm vào phạm vi được ủy quyền của nhân viên AI; ID tìm kiếm chưa được xác minh không thể được cấp quyền truy cập."
  - q: "Việc kết nối cả ba nền tảng IM có yêu cầu máy chủ chuyển tiếp riêng hay mở các cổng vào công cộng không?"
    a: "Không. Trung tâm sự kiện của KIKO sử dụng các giao thức tồn tại lâu dài bên ngoài chính thức - Feishu WebSocket, DingTalk Stream và kết nối tồn tại lâu dài của bot thông minh WeCom. Máy chủ mạng nội bộ chỉ cần truy cập internet bên ngoài tiêu chuẩn để duy trì kết nối với cả ba."
---

Hãy hỏi COO hoặc Phó Giám đốc Kỹ thuật tại một công ty có quy mô 50–500 người ở Trung Quốc xem họ sử dụng nền tảng trò chuyện nào tại nơi làm việc và câu trả lời trung thực hiếm khi là "chỉ một". Hầu hết chạy **cả ba**:

- **WeCom** dành cho khách hàng WeChat bên ngoài, đối tác kênh và nhóm hỗ trợ sau bán hàng;
- **Feishu (Lark)** dành cho PRD sản phẩm, tài liệu đám mây và cộng tác kỹ thuật;
- **DingTalk** để tham dự, phê duyệt tài chính, việc cần làm kế thừa hoặc các chủ đề của nhóm mẹ/chuỗi cung ứng.

Vì AI gốc của mỗi nền tảng bị khóa bên trong hệ sinh thái riêng nên việc truyền thông tin theo cách thủ công giữa các ứng dụng trở thành một trong những khoản thuế năng suất tiềm ẩn lớn nhất của nhóm.

## Phân tích Cross-IM điển hình: 6 lần chuyển giao thủ công cho một lỗi khách hàng

Nếu không có nhân viên AI cross-IM, quá trình nâng cấp hỗ trợ định kỳ thường kéo dài qua sáu bước nhảy thủ công:

1. Một khách hàng báo cáo sự cố về đơn đặt hàng hoặc tính năng trong **nhóm hỗ trợ WeCom** trên mười tin nhắn rời rạc.
2. Nhóm hỗ trợ/CSM chụp ảnh màn hình và dán thủ công chuỗi này vào **nhóm kỹ thuật Feishu (Lark)** để hỏi xem đó có phải là lỗi không.
3. Các kỹ sư tranh luận bên trong Feishu, dán liên kết **GitHub PR** và đưa ra bản sửa lỗi.
4. Người quản lý dự án chuyển sang **DingTalk To-Do** để cập nhật các mốc quan trọng và chỉnh sửa ghi chú theo cách thủ công trong **Fxiaoke CRM**.
5. Ngày hôm sau, bộ phận hỗ trợ nhận ra không có ai theo dõi và `@mentions` lại tiếp tục kỹ thuật Feishu để xác nhận trạng thái.
6. Cuối cùng, ai đó sẽ soạn thảo thủ công một lời xin lỗi và ghi chú giải quyết rồi gửi lại cho **nhóm khách hàng WeCom**.

## Xây dựng vòng lặp ba IM được quản lý với KIKO (`kikoteam.com`)

Trong **KIKO (KIKONOW, `kikoteam.com`)**, một định nghĩa vai trò và Gói năng lực có thể kết nối đồng thời với cả ba kênh IM tồn tại lâu dài và các plugin MCP (Giao thức bối cảnh mô hình) — với **các ranh giới bảo mật rõ ràng ở mỗi bước nhảy**:

| Sân khấu | Kênh / Plugin | Hành động được thực hiện bởi Nhân viên AI | Ranh giới quyền và bảo mật |
| :--- | :--- | :--- | :--- |
| **1. Số lượng phát hành** | WeCom (kết nối lâu dài) | Ghi lại các tin nhắn gần đây của khách hàng, lọc tiếng ồn và trích xuất tên khách hàng, các triệu chứng, manh mối khiển trách và mức độ nghiêm trọng | Chỉ được kích hoạt bởi nhân viên hỗ trợ/CSM được ủy quyền; không bao giờ gửi câu trả lời không được chấp thuận cho khách hàng |
| **2. Đồng bộ hóa giữa các nhóm** | Feishu (Lark) (WebSocket + Feishu Tài liệu đám mây MCP) | Đăng thẻ vấn đề có cấu trúc trong nhóm R&D nội bộ bằng cách sử dụng **quy tắc đọc một chiều** và tìm kiếm các Câu hỏi thường gặp/tài liệu hiện có | **Đồng bộ một chiều**: nhóm nội bộ đọc tóm tắt khách hàng; nhóm khách hàng không bao giờ có thể đọc các chủ đề nội bộ |
| **3. Phân loại kỹ thuật** | GitHub MCP + DingTalk Việc cần làm MCP | Liên kết các PR/cam kết gần đây, đưa ra các đầu mối gỡ lỗi và dự thảo các nhiệm vụ tiếp theo | Gói năng lực có phạm vi chỉ đọc cho mỗi nhóm; viết và tạo vé yêu cầu các khoản trợ cấp riêng |
| **4. Xác nhận của con người** | Web / DM đang chờ xác nhận của con người | Soạn thảo phản hồi của khách hàng bên ngoài cộng với đề xuất bồi thường/ETA, nhập `requires_action` để xem xét CSM | Chỉ những người phê duyệt được chỉ định mới có thể xem toàn bộ bối cảnh và đăng xuất |
| **5. Tổng hợp kiến thức** | `kb-article` Skill + Fxiaoke CRM MCP | Sau khi đóng, hãy tạo mục Câu hỏi thường gặp tiêu chuẩn và chuẩn bị thẻ theo dõi khách hàng CRM | Các phiên bản Skill bất biến giữ cấu trúc Câu hỏi thường gặp nhất quán |

## 3 chi tiết triển khai quan trọng

1. **Nhận dạng kênh không bao giờ bị trộn lẫn**: Feishu `open_id`, ID thành viên DingTalk, WeCom `callback ID` đã được xác minh và các tài khoản Web đều mang nguồn gốc kênh và `identity_epoch`. Việc xoay vòng thông tin xác thực của bất kỳ bot nào sẽ tự động làm mất hiệu lực các ủy quyền cũ, ngăn ngừa tình trạng nhầm lẫn danh tính của nhiều bên thuê.
2. **Tôn trọng ranh giới của tệp đính kèm gửi đến hiện tại**: Văn bản đa dạng thức, bố cục văn bản/hình ảnh hỗn hợp và văn bản được trích dẫn trên Feishu (Lark), DingTalk và WeCom giữ nguyên thứ tự ban đầu, trong khi **hình ảnh và tin nhắn thoại gửi đến độc lập hiện bị bỏ qua với phần giữ chỗ**. Khi phân tích các bảng tính có lỗi đầy đủ hoặc video quay màn hình, hãy tải tệp lên trong **Web DM** hoặc **DingTalk DM**.
3. **Sử dụng Web bàn làm việc làm nhiệm vụ kiểm soát nhiệm vụ**: Bất kể nhóm IM nào đưa ra yêu cầu, quản trị viên và đồng đội được ủy quyền đều có thể theo dõi quá trình thực thi từ đầu đến cuối trên Web bàn làm việc của KIKO (**Nhiệm vụ / Bảng WorkItem / Đang chờ xác nhận của con người**) thay vì tìm hiểu kỹ ba ứng dụng trò chuyện riêng biệt.

Để thiết lập từng bước và chẩn đoán quyền, hãy đọc hướng dẫn chính thức: [Tích hợp kênh IM: Feishu (Lark), DingTalk & WeCom](/vi/docs/im-channels/).
