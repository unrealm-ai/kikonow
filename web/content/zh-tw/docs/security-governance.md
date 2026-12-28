---
title: "安全、權限與企業級治理"
seoTitle: "安全與權限治理：RBAC、能力套件隔離、憑證加密與私網防護"
description: "全面了解 KIKO（KIKONOW，kikoteam.com）的安全架構：工作區 RBAC、分場景授權、金鑰加密儲存、管道身分核驗、任務連結防外洩與 SSRF／私網白名單。"
directAnswer: "KIKO（KIKONOW，kikoteam.com）將所有權限裁決收斂在 Backend 伺服器端：提供工作區 owner/admin/member 三級角色、能力套件版本鎖定與三場景授權（私訊／群組對話／觸發器）、憑證加密不回顯、Cookie+CSRF 防護、邀請／任務連結 no-referrer 防外洩及 MCP 私網白名單。"
category: governance
order: 2
updatedAt: "2026-12-29"
publishedAt: "2026-12-06"
translationKey: security-governance
tags: ["安全", "權限", "RBAC", "治理", "隱私"]
keywords: ["AI員工安全", "企業AI權限治理", "數位員工合規", "KIKO安全架構", "MCP安全"]
related:
  - /zh-tw/docs/human-in-the-loop/
  - /zh-tw/docs/im-channels/
  - /zh-tw/docs/self-hosted-deployment/
faq:
  - q: "一般成員（member）可以查看或匯出工作區的模型 API Key 與外掛金鑰嗎？"
    a: "不能。不僅 member 為唯讀角色，連 owner/admin 在儲存模型、SMTP、OAuth 或 MCP 金鑰後，介面與 API 都絕不回顯明文憑證；所有金鑰均使用 KIKO_AUTH_SECRET 加密存於資料庫。"
  - q: "為什麼 KIKO 預設全域保留 Referrer-Policy: no-referrer？"
    a: "KIKO 的任務分享連結（/tasks/<token>）與邀請連結（/invite/<token>）可能攜帶敏感 bearer 憑證。未登入開啟任務分享連結僅回傳任務狀態與已發布的回報摘要，完整執行過程與產出物須登入有權限的帳號；同時維持 no-referrer、no-store 與 X-Robots-Tag: noindex, nofollow, noarchive 可防止憑證透過外鏈跳轉標頭或搜尋引擎索引外洩。"
  - q: "企業如何防止內部 MCP 設定被濫用於 SSRF 探測本機連接埠？"
    a: "自託管預設拒絕存取私有網段位址；僅當維運人員在 MCP 私網存取設定顯式加入可信私有網段白名單時才放行，且迴路位址（loopback）與連結本機位址（link-local）永不允許存取。"
---

面向真實企業組織，KIKO（KIKONOW，`kikoteam.com`）遵循 **「預設拒絕、最小權限、伺服器端裁決、狀態誠實」** 四項安全工程原則。前端僅依據伺服器端回傳的可執行操作渲染介面，所有鑑權與邊界校驗均由 `backend` 在執行前強制實施。

## 一、身分驗證與角色權限（RBAC）

| 層級 | 角色 | 核心權限範圍 |
| :--- | :--- | :--- |
| **執行個體級** | `is_platform_admin`（平台管理員） | 管理平台官方範本、官方模型與點數、SMTP 電子郵件與註冊策略、GitHub 外掛 OAuth、公開落地頁及使用者平台角色 |
| **工作區級** | `owner` / `admin` | 管理工作區設定、成員邀請與啟停、共享模型池、Skill/MCP 資源庫、AI 員工設定、能力套件授權、IM 管道綁定與觸發器 |
| **工作區級** | `member` | 在獲授權範圍內與 AI 員工對話、委派任務、查看本人或獲授權任務紀錄與產物、回覆指派給本人的人工確認；設定頁面唯讀 |

- **工作階段機制**：真實模式嚴格使用 **HttpOnly Cookie**（HTTPS 下自動啟用 `Secure`），不使用 `localStorage` 儲存工作階段 Bearer；所有寫入操作皆校驗 **CSRF 防護標頭**。
- **樂觀並行控制（CAS）**：工作區設定、成員角色、模型、員工設定、使用範圍與落地頁皆攜帶資源 `version`，避免多人同時修改時發生靜默覆蓋。

## 二、四層獨立授權矩陣

在 KIKO 中，一次跨管道工具呼叫必須同時通過 **4 道獨立防線**：

1. **員工使用範圍**：該成員／部門／群組是否在員工的「統一使用設定」白名單內，且未被黑名單命中（**拒絕優先**）；
2. **能力套件場景範圍**：該能力套件是否對目前來源場景（`私訊` / `群組對話` / `觸發器`）放行；
3. **工具操作子集**：目前要執行的 MCP Tool 是否屬於該能力套件顯式勾選的操作清單；
4. **群組歷史共享策略**：如需讀取其他群組上下文，是否命中顯式設定的互通組或單向同步規則。

> [!NOTE]
> **外部身分代次綁定**：每個 IM 外部主體皆記錄 `binding_id` 與 `identity_epoch`。更換機器人憑證後，舊代次身分參照自動失效；未解析的舊 ID 會保留在介面供管理員顯式清理，絕不依同名靜默替換為新帳號。

## 三、憑證與金鑰保護

- **加密寫入、永不回顯**：大型語言模型 API Key、MCP 外掛金鑰、IM 機器人 Secret、SMTP 密碼與 OAuth Client Secret 均基於 32 位元組以上高熵 `KIKO_AUTH_SECRET` 加密儲存，編輯介面留空即沿用原密文，更換目標位址／協定時強制重新測試並替換，防止舊金鑰誤發給新主機。
- **一次性 Webhook 金鑰**：新建外部事件觸發器時，金鑰僅在瀏覽器記憶體顯示一次，關閉面板即刻清除。
- **模型連通回執防竄改**：設定模型時必須先由 Backend 完成真實連通測試並簽發短期回執；修改任意位址或憑證即作廢回執，儲存時伺服器端進行二次核驗。

## 四、連結與網路邊界防護

| 防護對象 | 平台內建措施 | 部署側配合建議 |
| :--- | :--- | :--- |
| `/tasks/<token>` 任務分享連結 | 未登入僅回傳標題、狀態與已確認送達的回報摘要，完整執行過程、產出物下載與任務操作須登入具備存取權的帳號；同時強制 `Cache-Control: no-store`、`Referrer-Policy: no-referrer`、`X-Robots-Tag: noindex, nofollow, noarchive` | Nginx/CDN/WAF 必須關閉該路徑原始 URI 日誌（詳見 [開源部署指南](/zh-tw/docs/self-hosted-deployment/)） |
| `/invite/<token>` 工作區邀請 | 讀取後立即從網址列移除、僅存頁面記憶體、不寫入 Storage／日誌、具備上述同級安全回應標頭 | 避免在反向代理存取日誌中記錄完整邀請 URL |
| 內部協作與內部 MCP 路徑 | 僅限內部 `KIKO_ENGINE_TOKEN` / `KIKO_HUB_TOKEN` 呼叫 | 必須在公網反向代理層回傳 `403` 攔截 `/api/internal/v1/` 及 6 個內部 `/mcp/*` 前綴 |
| 遠端 MCP 對外請求 | 預設阻斷私有網路、永久禁止 loopback 與 link-local | 如需存取企業內網 MCP，僅在「平台管理 → 外掛整合」設定精確 CIDR |
| Markdown 渲染 | 工作階段與靜態文件皆停用原始 HTML，攔截 `javascript:`/`data:` 協定，外部連結隔離於新視窗開啟 | — |
