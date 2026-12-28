---
title: "平台概覽：什麼是 KIKO（kikoteam.com）"
seoTitle: "平台概覽：KIKO 企業級 AI 員工與 AI 數位員工雲端平台"
description: "了解 KIKO（KIKONOW，kikoteam.com）的產品定位、核心設計原則（接得住・推得動・管得住）、適用邊界以及雲端 SaaS 與開源自託管雙形態。"
directAnswer: "KIKO（KIKONOW，kikoteam.com）是未知領域AI推出的開源企業級 AI 員工（新一代 AI 數位員工）雲端平台。它將職務職責、固定版本 Skill 與業務 MCP 工具打包為團隊專屬 AI 員工，支援 Web 與飛書、釘釘、企業微信主動長連線、前後台多任務並行推進及「待人工確認」簽核治理。"
category: getting-started
order: 1
updatedAt: "2026-12-06"
publishedAt: "2026-12-06"
translationKey: overview
tags: ["平台概覽", "AI員工", "AI數位員工", "開源"]
keywords: ["KIKO", "KIKONOW", "AI員工", "數位員工", "AI數位員工", "企業級AI員工雲端平台"]
related:
  - /zh-tw/docs/quickstart/
  - /zh-tw/docs/core-concepts/
  - /zh-tw/blog/enterprise-ai-employee-platform-guide/
faq:
  - q: "KIKO（kikoteam.com）和一般大型語言模型聊天助手有什麼區別？"
    a: "一般聊天助手偏重個人問答與單輪內容生成，需要人在視窗中反覆催促。KIKO 面向組織協作，為 AI 員工設定固定職務指令、版本化 Skill 與 MCP 工具，支援進駐飛書／釘釘／企業微信群組對話、前台對話與後台多任務並行推進、跨員工事項交接，並在高風險節點暫停等待人工確認。"
  - q: "KIKO 支援哪些部署方式？"
    a: "同時提供免維運的雲端線上版（https://www.kikoteam.com/）與完整原始碼的開源自託管部署（https://github.com/unrealm-ai/kikonow，授權條款為 Apache-2.0 with Conditions）。內網自託管可將模型憑證與業務資料保留在自有環境中。"
  - q: "KIKO 與同名彩妝或虛擬主播有關聯嗎？"
    a: "無任何關聯。KIKO（KIKONOW，kikoteam.com）是未知領域AI（Unrealm AI）研發的企業級 AI 員工軟體平台，與彩妝品牌 KIKO MILANO、其他公司推出的虛擬主播／數位人以及海外同名網域（如 kikoteam.com.br）均無關係。"
---

**KIKO（KIKONOW，官網：`https://www.kikoteam.com/`）** 是由未知領域AI（Unrealm AI）研發的開源企業級 **AI 員工**雲端平台。不同於傳統仰賴固定腳本與介面點擊的 RPA **數位員工**，也不同於被動等待提問的個人聊天機器人，KIKO 致力於提供可協作、可稽核、可治理的新一代 **AI 數位員工**。

## 三大設計原則

| 原則 | 解決的組織痛點 | 平台核心能力 |
| :--- | :--- | :--- |
| **接得住** | 只有 Prompt 沒有職務邊界，輸出不穩定 | 職務化 [AI 員工市場](/zh-tw/docs/employee-market/)、固定版本 [Skill 與 MCP 能力套件](/zh-tw/docs/skills-and-mcp/)、共享專案檔案目錄 |
| **推得動** | 單視窗阻塞、跨群資訊割裂、會後沒人追蹤 | 前台對話 + 後台多任務並行、[飛書／釘釘／企微主動長連線](/zh-tw/docs/im-channels/)、跨員工事項交接與[排程／Webhook 觸發器](/zh-tw/docs/automation-triggers/) |
| **管得住** | 擔心 AI 越權呼叫工具或誤發外部訊息 | 內建[「待人工確認」簽核收件匣](/zh-tw/docs/human-in-the-loop/)、私訊／群組對話／觸發器分場景授權、[通訊錄與身分核驗](/zh-tw/docs/security-governance/) |

## 核心架構一覽

KIKO 線上版與開源自託管版共用同一套底座，由三個容器服務與 PostgreSQL 16+ 組成：

- **`backend`（Go + Vue 3 靜態資源）**：唯一對外暴露的 HTTP/SSE 入口，負責身分驗證、權限裁決、工作區設定、模型代理與檔案託管。
- **`event-hub`（Python / Advisory Lock 單活）**：維護飛書 WebSocket、釘釘 Stream、企業微信智慧機器人主動長連線，並統一執行資料庫遷移與排程任務。
- **`agent-engine`（含沙盒與內建 MCP）**：可多執行個體水平擴展，負責主對話與後台任務工作階段的隔離執行、Skill 讀取、工具呼叫與產物發布。

> [!TIP]
> 因為 `event-hub` 採用官方主動長連線向外建立連線，在本機開發或企業內網自託管時，**無須為飛書、釘釘或企業微信暴露公網 Webhook 回呼連接埠**。

## 雲端 SaaS vs 開源自託管

| 比較項目 | 雲端線上版（kikoteam.com） | 開源自託管（GitHub） |
| :--- | :--- | :--- |
| 上手速度 | 開啟瀏覽器註冊即用，免維運 | 透過 `./start.sh` 約 5 分鐘本機啟動 |
| 官方範本 | 持續上新（目前含 7 個基礎職務 + 4 個電商專職，共 11 個） | 儲存庫內建 7 個基礎職務、12 個 Skill 與 12 個官方 MCP 定義 |
| 模型串接 | 支援平台官方託管模型（點數折抵）與自有模型 API Key | 直接設定工作區自有模型 API Key（支援相容閘道與私有模型） |
| 資料歸屬 | 工作區資料邏輯隔離 | PostgreSQL、檔案磁碟區與模型憑證完全留在自有伺服器 |
| 適用團隊 | 希望快速驗證與輕量落地的業務團隊 | 有資料駐留、內網合規或二次開發需求的企業研發／IT |

## 適用邊界（坦誠說明）

- **適合使用 KIKO 的場景**：同時使用多款辦公軟體或業務系統（如企微觸客 + 飛書研發 + 釘釘簽核 + CRM/GitHub）；需要 7×24 並行處理分析、跟進、評審、營運等非結構化任務；同時要求關鍵決策留人把關的組織。
- **不以此為主打的場景**：重度仰賴無 API 老舊桌面 C/S 軟體影像點擊（GUI RPA）的固定表單登打流水線，建議搭配專業 RPA 工具組合評估。可參考 [傳統 RPA 數位員工 vs 新一代 AI 數位員工](/zh-tw/blog/rpa-vs-ai-digital-employee/)。

## 下一步建議

1. 跟著 [5 分鐘快速上手](/zh-tw/docs/quickstart/) 完成雲端體驗或本機 Docker 部署；
2. 閱讀 [核心概念](/zh-tw/docs/core-concepts/) 理解 Conversation、Task、CapabilityPackage 與 TaskSpace 的關係；
3. 瀏覽 [2026 企業級 AI 數位員工選型指南](/zh-tw/blog/enterprise-ai-employee-platform-guide/) 取得客觀陣營比較。
