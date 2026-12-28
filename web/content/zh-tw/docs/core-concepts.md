---
title: "核心概念與物件模型"
seoTitle: "核心概念：AI 員工、能力套件、Conversation、Task 與 TaskSpace"
description: "系統梳理 KIKO（KIKONOW，kikoteam.com）的核心業務物件：Agent、CapabilityPackage、Skill、MCP Plugin、Conversation、Task、WorkItem 與 TaskSpace。"
directAnswer: "在 KIKO（KIKONOW，kikoteam.com）中，AI 員工（Agent）不直接零散綁定工具，而是透過版本化的能力套件（CapabilityPackage）封裝 Skill 與 MCP 外掛並分場景授權；執行期一個主對話（Conversation）可並行委派多個獨立後台任務（Task），跨員工協作透過事項（WorkItem）與任務空間（TaskSpace）隔離推進。"
category: getting-started
order: 3
updatedAt: "2026-12-06"
publishedAt: "2026-12-06"
translationKey: core-concepts
tags: ["核心概念", "架構", "能力套件", "TaskSpace"]
keywords: ["KIKO核心概念", "AI員工架構", "CapabilityPackage", "TaskSpace", "WorkItem"]
related:
  - /zh-tw/docs/overview/
  - /zh-tw/docs/skills-and-mcp/
  - /zh-tw/docs/human-in-the-loop/
faq:
  - q: "停止主對話（chat）會同時停止正在執行的後台任務（Task）嗎？"
    a: "不會。主對話與每個後台任務擁有各自獨立的 Session（工作階段）。停止主對話不會中斷後台任務；停止或封存某條任務也只作用於該任務本身。"
  - q: "為什麼 KIKO 要引入「能力套件（CapabilityPackage）」而不是直接為員工勾選工具？"
    a: "能力套件同時解決版本穩定與最小權限兩個問題：加入能力套件的 Skill 與 MCP 定義會鎖定版本號，避免上游靜默更新破壞生產環境職務；同時可依私訊、群組對話、觸發器三種場景獨立限定誰能觸發哪些工具子集。"
  - q: "同一位 AI 員工的 Web 私訊為什麼沒有「新增對話」按鈕？"
    a: "在 KIKO 中，同一工作區、同一成員與同一 AI 員工共用唯一一條固定 Web 私訊（Conversation），模擬真實同事的長期溝通關係；具體耗時工作則拆分為多條可追蹤、可封存的後台任務（Task）。"
---

理解 KIKO（KIKONOW，`kikoteam.com`）的 **8 個核心物件**，有助於你像建置真實業務部門一樣，清楚劃分 AI 數位員工的職責、工具權限與協作邊界。

## 一、設定層：如何定義一位 AI 員工

```mermaid
flowchart LR
    Agent["AI 員工 (Agent)"] --> Model["模型設定 (ModelProfile)"]
    Agent --> Prompt["職務指令 (systemPrompt)"]
    Agent --> Scope["員工級使用範圍"]
    Agent --> PkgA["能力套件 A (如：日常報表)"]
    Agent --> PkgB["能力套件 B (如：程式碼發布)"]

    PkgA --> Skill1["Skill (鎖定版本目錄)"]
    PkgA --> Plugin1["MCP 外掛 + 允許操作子集"]
    PkgA --> PkgScope["場景授權：私訊 / 群組對話 / 觸發器"]

    Agent --> Auth["外掛帳號授權 (PluginAuth)"]
    Plugin1 -.->|"同員工跨套件共用帳號"| Auth
```

| 物件 | 說明 | 關鍵特性 |
| :--- | :--- | :--- |
| **Workspace（工作區）** | 組織與資料隔離邊界 | 成員分 `owner` / `admin` / `member` 三級角色；模型、員工、任務、範本均歸屬工作區 |
| **Agent（AI 員工）** | 職務化協作主體 | 擁有名稱、頭像、職務指令、模型參照與管道綁定；每次儲存產生可追蹤的 `config_version` |
| **ModelProfile（模型設定）** | 工作區共享大型語言模型連線 | 支援 `Chat Completions` / `Responses` / `Anthropic Messages`；經實測回執通過後方可儲存 |
| **CapabilityPackage（能力套件）** | 能力與授權的最小單元 | 打包固定版本的 Skill 與 MCP 工具子集，並獨立設定**私訊／群組對話／觸發器**使用範圍 |
| **Skill（技能套件）** | 標準化 SOP 工作方法目錄 | 以 `SKILL.md` 為入口，可附帶 `scripts/`、`templates/`、`references/`，以不可變版本儲存 |
| **MCP Plugin（外掛）** | 外部業務系統連接器 | 基於遠端 HTTP/HTTPS MCP 協定；支援免認證、API Key/Bearer 與 OAuth 2.0 |

> [!NOTE]
> **跨套件共用帳號、獨立限定工具**：如果同一位 AI 員工的兩個能力套件都掛載了 GitHub MCP，它們共用同一份帳號憑證（`PluginAuth`），但 A 套件可僅開放唯讀查詢 PR，B 套件才允許在指定發布群組建立 Issue。

## 二、執行層：對話與任務如何並行

| 物件 | 說明 | 生命週期邊界 |
| :--- | :--- | :--- |
| **Conversation（主對話）** | 與員工的持續溝通串流 | 同一工作區／成員／員工共用唯一 Web 私訊；群組對話與飛書話題（Thread）各自上下文隔離 |
| **Task（後台任務）** | 獨立的多步驟執行單元 | 關聯唯一 `Session`，支援進度卡、補充輸入、停止、封存與固定產物下載 |
| **HumanRequest（人工確認）** | 人機協作簽核節點 | 任務發起確認後進入 `requires_action` 並安全暫停等待，確認人回覆後在**原 Task/Session 原位續跑** |
| **WorkItem（協作事項）** | 跨員工任務接力單 | 將目標、進展與獲准移交的固定檔案打包為 `Assignment` 派給下游員工，**不共享私有工作階段與憑證** |
| **TaskSpace（任務空間）** | 圍繞業務鍵隔離的工作目錄 | 依顯式授權（Grant）決定哪些 AI 員工可在同一業務鍵空間內執行任務 |

## 三、即時串流與狀態語意

KIKO 前端透過同網域 **SSE（Server-Sent Events）** 訂閱可靠事件流，並依嚴格順序歸併訊息與工具快照，遵循三項反誤導原則：

1. **已受理 ≠ 已完成**：觸發器接收 Webhook、發起停止指令或 Turn 結束，均不會冒充業務任務已完成；
2. **執行結果 ≠ 管道送達**：後台任務報告生成完成但 IM 群組投遞暫時失敗時，兩者狀態分開顯示，產物仍可在任務中心下載；
3. **設定儲存 ≠ 連線線上**：管道卡片分別展示「設定已儲存」「憑證已驗證」「連線線上」與真實收發時間。
