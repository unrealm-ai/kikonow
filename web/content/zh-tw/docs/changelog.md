---
title: "更新日誌（Changelog）"
seoTitle: "更新日誌：KIKO（kikoteam.com）版本演進與能力上新"
description: "記錄 KIKO（KIKONOW，kikoteam.com）近期核心產品迭代、官方 MCP 外掛與 AI 員工市場範本上新，以及站點文件與部落格基礎設施建設。"
directAnswer: "本頁依時間倒序記錄 KIKO（KIKONOW，kikoteam.com）的公開演進里程碑，涵蓋官方文件與部落格上線、電商 4 大官方職務範本、微信公眾號草稿外掛、統一任務與協同中心以及官方模型點數體系。"
category: deployment
order: 3
updatedAt: "2026-12-06"
publishedAt: "2026-12-06"
translationKey: changelog
tags: ["更新日誌", "Changelog", "版本發布"]
keywords: ["KIKO更新日誌", "KIKONOW Changelog", "AI員工新功能"]
related:
  - /zh-tw/docs/overview/
  - /zh-tw/docs/employee-market/
  - /zh-tw/docs/skills-and-mcp/
faq:
  - q: "在哪裡查看最細粒度的原始碼提交紀錄？"
    a: "完整開源提交紀錄與 Release 說明均託管於 https://github.com/unrealm-ai/kikonow，歡迎透過 GitHub Issues 提交需求或問題回饋。"
---

本頁記錄 **KIKO（KIKONOW，`kikoteam.com`）** 面向使用者與自託管維運的關鍵里程碑。更細粒度的程式碼變更請查閱 [GitHub 儲存庫提交歷史](https://github.com/unrealm-ai/kikonow)。

## 2026-12

- **公開文件中心與部落格上線（`/docs/`、`/blog/`、`/en/docs/`、`/en/blog/`）**
  - 上線零 JS 相依的靜態預渲染文件站與部落格站，全面涵蓋快速上手、核心概念、範本市場、IM 長連線、Skill/MCP、人工確認治理與生產部署；
  - 每篇公開頁面同步生成 `.md` 純文字鏡像、標準 JSON-LD（`TechArticle`/`HowTo`/`BlogPosting`/`FAQPage`/`BreadcrumbList`）、`hreflang`、RSS 2.0 訂閱源，以及自動更新的 `sitemap.xml`、`llms.txt` 與 `llms-full.txt`。
- **SEO / GEO / AEO 技術地基**
  - 新增 `robots.txt`、Social Open Graph 卡片（`1200×630`）、統一實體消歧 Schema；收斂後端未知路徑 Soft 404，對未知路徑回傳真實 HTTP `404`。
- **雲端 AI 員工市場新增 4 個電商官方精選範本（7 → 11）**
  - 上架 `EC-01 電商設計師`、`EC-02 電商營運工程師`、`EC-03 電商增長工程師`、`EC-04 電商客服`（均附帶清晰交付物與 HITL 人工確認邊界）。
- **微信公眾號官方草稿外掛與外部 Agent MCP**
  - 官方外掛目錄新增微信公眾號草稿箱能力，支援依能力套件設定多個公眾號帳號與私有社群媒體帳號統一管理；
  - 新增面向外部 Agent 的工作區 MCP 存取能力；
  - 對話任務卡新增即時子工作階段活動展示。

## 2026-11

- **任務與協同中心升級（2026-11-20）**
  - 左側「任務」導覽統一整合為 **任務紀錄、協作事項看板、待人工確認、任務空間** 四個視圖；強化人工確認權限隔離（僅指定確認人或具備來源任務權限的成員可見完整詳情與回覆）。
- **AI 員工市場與官方模型點數上線（2026-11-18）**
  - 推出「AI 員工市場」作為主導覽預設入口，支援官方精選與工作區範本三步驟建立；
  - 推出平台官方託管模型代理（`modelproxy`）與統一點數帳單管理；
  - 完成統一人員／群組選擇器（`PlatformIdentityPicker`）、員工統一使用設定（`usage-config`）、TaskSpace 工作目錄授權及自動化觸發器通知群組安全解析。
- **Web 固定私訊與可靠 SSE 事件流（2026-11-17）**
  - 上線基於可靠事件序號的 SSE 續讀與訊息／工具快照歸併，支援任務執行期間前台持續對話不阻塞，內建 6 類任務委派卡與安全 Markdown 渲染。
