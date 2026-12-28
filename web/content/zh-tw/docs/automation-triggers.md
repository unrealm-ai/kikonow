---
title: "自動化觸發：排程任務與 Webhook"
seoTitle: "自動化觸發指南：Cron 排程任務、固定提醒與 Webhook"
description: "介紹如何在 KIKO（KIKONOW，kikoteam.com）中設定 Cron 排程計畫、固定提醒、GitHub / GitLab 與通用事件 Webhook，以及冪等去重與權限隔離規則。"
directAnswer: "KIKO（KIKONOW，kikoteam.com）支援透過 Cron 排程任務、固定提醒與外部 Webhook（通用事件、GitHub Issue、GitLab 簽章）自動在後台發起 AI 員工任務並推播結果至指定群組對話。event-hub 透過資料庫鎖定確保同週期嚴格單次觸發，且外部事件依穩定 ID 自動冪等去重。"
category: channels
order: 2
updatedAt: "2026-12-06"
publishedAt: "2026-12-06"
translationKey: automation-triggers
tags: ["自動化", "Cron", "Webhook", "GitHub", "GitLab"]
keywords: ["AI員工排程任務", "Webhook觸發Agent", "GitHub事件自動化", "KIKO觸發器"]
related:
  - /zh-tw/docs/im-channels/
  - /zh-tw/docs/human-in-the-loop/
  - /zh-tw/docs/core-concepts/
faq:
  - q: "服務重啟或停機期間錯過的排程任務會集中補跑嗎？"
    a: "不會。event-hub 持有 PostgreSQL 工作階段級 Advisory Lock 統一排程，滾動重啟期間同一期計畫嚴格只觸發一次；停機期間已經過期的歷史計畫會自動跳過，避免凌晨告警或日報重複洗版。"
  - q: "外部 Webhook 的金鑰在哪裡查看？以後還能再看嗎？"
    a: "建立或輪替觸發器憑證時，金鑰僅在目前瀏覽器記憶體中一次性顯示並提供複製按鈕，關閉對話方塊後立即清除，伺服器端也不回顯明文。若遺失可撤銷舊憑證並重新簽發。"
  - q: "觸發器自動執行的任務能隨意呼叫 AI 員工的所有外掛嗎？"
    a: "不能。每個能力套件（CapabilityPackage）都需要單獨設定允許哪些觸發器 ID 呼叫（支援黑白名單且拒絕優先）；未顯式授權的能力套件在自動任務中不可呼叫。"
---

除了在對話中手動 `@` 委派，KIKO（KIKONOW，`kikoteam.com`）也支援透過 **自動化任務（觸發器）** 讓 AI 員工依時間表或外部業務事件主動執行工作，例如收盤後自動推播 A 股簡報、每週五彙整研發週報，或在收到 GitHub/GitLab 新 Issue 時自動分診。

## 支援的觸發器類型

進入「**AI 員工 → 選擇員工 → 自動化任務**」即可設定：

| 類型 | 典型場景 | 關鍵設定項目 | 冪等與安全保障 |
| :--- | :--- | :--- | :--- |
| **Cron 排程任務** | 每日收盤簡報、晨會經營彙整、週報巡檢 | 執行週期、顯式 **IANA 時區**（如 `Asia/Shanghai`）、業務鍵模式（空／固定／自然週期：分／時／日／週一起算的週／月／年）、提示詞、結果接收群組 | `event-hub` 單活持鎖排程，同週期僅觸發一次；停機過期不補跑 |
| **固定提醒** | 節點催辦、例會提醒、截止日跟進 | 固定觸發時間、時區、必填通知目標群組 | 投遞狀態與任務執行狀態分開記錄 |
| **接收外部事件（Webhook）** | GitHub Issue/PR、GitLab 事件、監控告警、CRM 變更 | 回呼 URL `POST /api/triggers/events/{trigger_id}`、簽章／一次性憑證、處理提示詞、選填結果群組 | 簽章驗證 + 速率限制 + **穩定事件 ID 自動冪等去重** |

**GitHub Issue 自動訂閱**：選擇 GitHub Issue 觸發器，填寫儲存庫（owner/repo 或 GitHub 儲存庫網址）與具備該儲存庫 Webhooks 寫入權限的存取權杖。可[建立 Fine-grained PAT](https://github.com/settings/personal-access-tokens/new)，選擇目標儲存庫並在 Repository permissions 中將 Webhooks 設為 Read and write。KIKO 使用公開 HTTPS 位址自動設定 Issues Webhook，只處理新建 Issue。權杖僅用於本次設定，不會儲存；程式碼讀寫須另行授權 GitHub 能力套件。設定失敗會保留暫停中的觸發器，編輯同一觸發器並重新填寫權杖即可重試。

> [!TIP]
> **GitLab 簽章模式**：建立時預設以**暫停（paused）**狀態開啟，方便管理員先複製回呼 URL、匯入 GitLab Signing Token 後再一鍵啟用。

## 通知目標群組的安全解析

選擇結果接收群組時，介面透過帶簽章游標的分頁介面載入候選群組（涵蓋員工所在 Web 群組與可信觀測 IM 群組；飛書額外支援顯式即時已加群組查詢，候選有效期 5 分鐘）。

- 選中候選群組後由伺服器端解析並回傳內部 `conversation_id`，前端**絕不直接拼接第三方群組 ID**；
- 同名群組會同時顯示管道識別、候選 ID 與觀測依據，避免發錯群組；
- 管理員設定通知群組時不要求管理員本人加入該 Web 群組，但也不因此獲得讀取該群組訊息的權限。

## 最小權限授權檢核清單

啟用一條自動觸發器前，建議核對以下 4 項：

1. **能力套件觸發器範圍**：在員工「能力套件與授權」中僅向該 `trigger_id` 開放必需工具（例如唯讀查詢，禁止無人值守寫入）。
2. **TaskSpace 業務鍵**：如需讓同一週／同一月的排程任務共用工作目錄，請選擇對應的日曆週期業務鍵。
3. **高風險節點加人工確認**：若自動任務可能觸發對外發送訊息、改價或修改線上設定，請在職務指令中強制要求先發起 [待人工確認](/zh-tw/docs/human-in-the-loop/)。
4. **區分受理、執行與送達**：觸發紀錄分別顯示「事件已受理」「任務執行狀態」與「群組訊息投遞回執」；若因網路波動導致群組投遞失敗，仍可在任務中心下載完整產物。
