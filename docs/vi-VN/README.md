<h1 align="center">
  <a href="https://www.kikoteam.com/?lang=vi"><img src="../../web/public/brand/mark.svg" alt="KIKO" height="40" valign="middle" /></a>&nbsp; KIKONOW
</h1>

<p align="center">
  KIKONOW là nền tảng nhân viên AI mã nguồn mở mà doanh nghiệp có thể tự triển khai. Nhân viên AI chạy trong môi trường cách ly trên đám mây, chủ động theo dõi công việc dài ngày và kết nối với ERP, CRM cùng các ứng dụng nhắn tin nội bộ chỉ bằng một cú nhấp chuột.
</p>

<p align="center">
  <a href="https://github.com/unrealm-ai/kikonow/stargazers"><img src="https://img.shields.io/github/stars/unrealm-ai/kikonow?style=flat&amp;label=%E2%98%85&amp;color=159F73" alt="Số sao trên GitHub" /></a>
  <a href="https://github.com/unrealm-ai/kikonow/actions/workflows/images.yml"><img src="https://img.shields.io/github/actions/workflow/status/unrealm-ai/kikonow/images.yml?style=flat&amp;label=images&amp;logo=githubactions&amp;logoColor=white" alt="Trạng thái bản dựng ảnh container" /></a>
  <a href="../../LICENSE"><img src="https://img.shields.io/badge/license-Apache_2.0_with_Conditions-159F73?style=flat" alt="Giấy phép Apache 2.0 kèm điều kiện bổ sung" /></a>
  <a href="../../backend/go.mod"><img src="https://img.shields.io/badge/Go-1.27+-00ADD8?style=flat&amp;logo=go&amp;logoColor=white" alt="Go 1.27+" /></a>
  <a href="../../web/package.json"><img src="https://img.shields.io/badge/Vue-3.5-4FC08D?style=flat&amp;logo=vuedotjs&amp;logoColor=white" alt="Vue 3.5" /></a>
  <img src="https://img.shields.io/badge/macOS%20%7C%20Linux%20%7C%20Docker-24292F?style=flat" alt="Nền tảng được hỗ trợ gồm macOS, Linux, Docker" />
</p>

<p align="center">
  <a href="../../README.md">English</a> ·
  <a href="../zh-CN/README.md">简体中文</a> ·
  <a href="../zh-TW/README.md">繁體中文</a> ·
  <a href="../ja-JP/README.md">日本語</a> ·
  <a href="../ko-KR/README.md">한국어</a> ·
  <a href="../ar-SA/README.md">العربية</a> ·
  <b>Tiếng Việt</b>
</p>

<p align="center">
  <a href="https://www.kikoteam.com/?lang=vi">Dùng thử trên đám mây</a> ·
  <a href="#bắt-đầu-nhanh">Bắt đầu nhanh</a> ·
  <a href="https://www.kikoteam.com/vi/templates/">Mẫu nhân viên</a> ·
  <a href="https://www.kikoteam.com/vi/docs/">Tài liệu</a> ·
  <a href="../deployment.md">Triển khai</a> ·
  <a href="https://github.com/unrealm-ai/kikonow/issues">Báo lỗi và đề xuất</a>
</p>

<p align="center">
  <img src="../assets/readme/preview-carousel-en.webp" alt="Xem trước KIKONOW với trang chủ giao việc, bàn làm việc cách ly trên đám mây, quy trình phê duyệt công việc dài ngày, chợ nhân viên AI, tiện ích MCP cho doanh nghiệp, phân quyền theo ngữ cảnh và các kênh nhắn tin" width="100%" />
</p>

## Tính năng chính

| Tính năng | Mô tả | Tài liệu |
| --- | --- | --- |
| **Môi trường cách ly trên đám mây** | Các bộ điều phối tác tử chạy độc lập và an toàn trên đám mây 24/7, không cần duy trì máy tính cá nhân | [Khái niệm cơ bản](https://www.kikoteam.com/vi/docs/core-concepts/) · [Chế độ thực thi](../../sandbox-runner/docs/execution-modes.md) |
| **Nhiều bộ điều phối tích hợp sẵn** | Hỗ trợ trực tiếp Pi, Codex, Claude Code, AGY và WorkBuddy | [Bộ điều phối tích hợp](../../agent-engine/docs/builtin-claude-code.md) · [Skill và MCP](https://www.kikoteam.com/vi/docs/skills-and-mcp/) |
| **Chủ động theo sát công việc dài ngày** | Dùng thẻ công việc để bàn giao và theo dõi đến khi hoàn tất, kể cả khi công việc kéo dài nhiều ngày, liên quan đến nhiều người và hệ thống | [Con người tham gia quy trình](https://www.kikoteam.com/vi/docs/human-in-the-loop/) · [Hướng dẫn cộng tác](../guides/channels-and-collaboration.md) |
| **Kết nối nhiều ứng dụng nhắn tin doanh nghiệp** | Duy trì kết nối với Feishu (Lark), DingTalk, WeCom và các ứng dụng khác để trao đổi riêng, làm việc nhóm và phối hợp giữa các nhóm | [Kênh nhắn tin](https://www.kikoteam.com/vi/docs/im-channels/) · [Hướng dẫn về kênh](../guides/channels-and-collaboration.md) |
| **Giải pháp theo ngành có thể dùng ngay** | Cung cấp mẫu nhân viên cho các vị trí vận hành, sản xuất nội dung, chăm sóc khách hàng tiềm năng, triển khai kỹ thuật và thương mại điện tử | [Mẫu nhân viên](https://www.kikoteam.com/vi/templates/) · [Hướng dẫn về năng lực](../guides/employees-and-capabilities.md) |
| **Phân quyền theo ngữ cảnh và giới hạn công cụ** | Chọn riêng các gói năng lực cho tin nhắn riêng, trò chuyện nhóm và trình kích hoạt. Có thể xem lại toàn bộ quá trình thực thi | [Bảo mật và quản trị](https://www.kikoteam.com/vi/docs/security-governance/) · [SECURITY.md](../../SECURITY.md) |

## Bắt đầu nhanh

### Cách 1. Chạy trên máy cá nhân (macOS / Linux)

```bash
git clone https://github.com/unrealm-ai/kikonow.git
cd kikonow
./start.sh
```

### Cách 2. Triển khai trên máy chủ

```bash
./start.sh --host
```

<details>
<summary>Các lệnh <code>./start.sh</code> thường dùng, thông tin triển khai và ảnh container trên GHCR</summary>

| Lệnh | Mô tả |
| --- | --- |
| `./start.sh` / `./start.sh up` | Tải xuống và khởi chạy bản phát hành mới nhất đã được xác minh |
| `./start.sh --version v1.2.3` | Cố định phiên bản bằng thẻ phát hành hoặc mã Git SHA đầy đủ |
| `./start.sh --host` | Khởi chạy ở chế độ máy chủ (đăng ký tài khoản quản trị thủ công, dùng Podman để cách ly) |
| `./start.sh up --build` | Tạo ảnh container trực tiếp từ mã nguồn trên máy để phát triển |
| `./start.sh status` | Xem trạng thái container và kết quả kiểm tra tình trạng dịch vụ |
| `./start.sh logs` | Xem mã thoát, tình trạng hết bộ nhớ (OOM), số lần khởi động lại, loại lỗi và nhật ký dịch vụ |
| `./start.sh down` | Dừng các container, giữ lại ổ dữ liệu của cơ sở dữ liệu và thư mục `~/.kiko` |

**Ảnh container đa kiến trúc trên GHCR (`linux/amd64` + `linux/arm64`)**

| Ảnh container | Thành phần |
| --- | --- |
| `ghcr.io/unrealm-ai/kikonow/backend` | Dịch vụ backend và tài nguyên tĩnh của giao diện web |
| `ghcr.io/unrealm-ai/kikonow/event-hub` | Dịch vụ Event Hub và các tập lệnh chuyển đổi lược đồ PostgreSQL tích hợp sẵn |
| `ghcr.io/unrealm-ai/kikonow/agent-engine` | Agent Engine, môi trường chạy Pi / Codex / Claude Code, CLI `kiko` được quản lý, Podman không cần quyền root và Sandbox Runner |
| `ghcr.io/unrealm-ai/kikonow/sandbox` | Ảnh Sandbox Runner độc lập và builtin-mcp cho chế độ Podman |
| `ghcr.io/unrealm-ai/kikonow/xhs-runtime` | Môi trường chạy Xiaohongshu tùy chọn, khởi động khi cần |

Xem [quy trình gắn thẻ bản phát hành](../spec/tagged-multiarch-release.md).

</details>

---

## Kiến trúc

![Sơ đồ kiến trúc hệ thống KIKONOW](../architecture/assets/architecture-en.png)

> Tham khảo thêm [Tổng quan kiến trúc](../architecture/README.md) · [Mô hình miền](../architecture/domain-model.md) · [Vòng đời cuộc trò chuyện](../architecture/conversation-lifecycle.md) · [Tiến độ tính năng và lộ trình](../README.md#功能状态)

---

## Cộng đồng và hỗ trợ

- **Liên kết** [kikoteam.com](https://www.kikoteam.com/?lang=vi) · [Tài liệu trực tuyến](https://www.kikoteam.com/vi/docs/) · [Blog](https://www.kikoteam.com/vi/blog/) · [Mục lục tài liệu trong kho mã](../README.md) · [Chương trình Doanh nghiệp Thiên thần](https://www.kikoteam.com/vi/angel/)
- **Góp ý** Hãy báo lỗi hoặc đề xuất tính năng trên **[GitHub Issues](https://github.com/unrealm-ai/kikonow/issues)**.
- **Nhóm người dùng** Quét mã bên dưới bằng WeChat hoặc WeCom để tham gia **Nhóm người dùng chính thức số 1 của KIKONOW**. Nếu tự triển khai, bạn có thể thay mã QR và thông tin liên hệ trong phần **Cài đặt trang web** của mục **Quản trị nền tảng**.

<details>
<summary>Xem mã QR của nhóm người dùng chính thức KIKONOW</summary>

<p align="center">
  <img src="../../web/public/brand/community-group-qr.jpg" alt="Quét bằng WeChat hoặc WeCom để tham gia nhóm người dùng chính thức số 1 của KIKONOW" width="260" />
</p>

</details>

<a href="https://github.com/unrealm-ai/kikonow/graphs/contributors">
  <img src="https://contrib.rocks/image?repo=unrealm-ai/kikonow" alt="Những người đóng góp cho KIKONOW" />
</a>

<p align="center">
  <a href="https://star-history.com/#unrealm-ai/kikonow&Date">
    <picture>
      <source media="(prefers-color-scheme: dark)" srcset="https://api.star-history.com/svg?repos=unrealm-ai/kikonow&type=Date&theme=dark" />
      <source media="(prefers-color-scheme: light)" srcset="https://api.star-history.com/svg?repos=unrealm-ai/kikonow&type=Date" />
      <img alt="Biểu đồ số sao trên GitHub theo thời gian" src="https://api.star-history.com/svg?repos=unrealm-ai/kikonow&type=Date" width="840" />
    </picture>
  </a>
</p>

## Giấy phép

Dự án được phát hành theo **[Giấy phép nguồn mở KIKO (Giấy phép Apache 2.0 kèm điều kiện thương mại bổ sung)](../../LICENSE)**. Bạn được phép sử dụng cho mục đích học tập và nghiên cứu cá nhân, tự triển khai trong nội bộ doanh nghiệp hoặc triển khai riêng cho nhu cầu nội bộ của một khách hàng duy nhất. Bạn cần có sự cho phép bằng văn bản để vận hành dự án hoặc sản phẩm phái sinh dưới dạng dịch vụ SaaS nhiều bên thuê hay dịch vụ đám mây được quản lý, hoặc để xóa hay thay đổi thương hiệu và thông báo bản quyền của `KIKO` (`KIKONOW`). Xem [NOTICE](../../NOTICE) để biết thông tin ghi công các bên thứ ba.
