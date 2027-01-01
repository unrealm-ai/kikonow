---
title: "5 分鐘快速上手"
seoTitle: "5 分鐘快速上手：雲端體驗與 Docker 本機一鍵啟動"
description: "指導你在 5 分鐘內透過 kikoteam.com 雲端版體驗範例沙盒，或使用 Docker Compose 在本機一鍵啟動開源 KIKO（KIKONOW）並跑通首個 AI 員工後台任務。"
directAnswer: "體驗 KIKO（KIKONOW，kikoteam.com）有兩條路徑：雲端版註冊登入後可直接開啟 3 個互動式範例沙盒或從市場建立 AI 員工；開源自託管只需複製 github.com/unrealm-ai/kikonow 並執行 ./start.sh，前往 http://localhost:18080 完成首個管理員註冊與模型測試即可。"
category: getting-started
order: 2
updatedAt: "2026-12-06"
publishedAt: "2026-12-06"
translationKey: quickstart
tags: ["快速上手", "Docker", "部署", "新手指南"]
keywords: ["KIKO快速上手", "AI員工教學", "Docker部署AI員工", "KIKONOW安裝"]
related:
  - /zh-tw/docs/overview/
  - /zh-tw/docs/employee-market/
  - /zh-tw/docs/self-hosted-deployment/
steps:
  - name: "選擇雲端版或取得開源原始碼"
    text: "直接前往 https://www.kikoteam.com/ 註冊帳號，或在本機執行 git clone https://github.com/unrealm-ai/kikonow.git 與 ./start.sh 啟動容器。"
  - name: "註冊帳號並初始化工作區"
    text: "使用電子郵件與密碼註冊（本機自託管首個成功註冊登入的帳號將自動成為平台管理員），系統自動建立個人工作區。"
  - name: "設定或選擇大型語言模型"
    text: "雲端版可直接使用官方託管模型；自託管版在「資源庫 → 模型」新增 API Key，選擇 Chat Completions / Responses / Anthropic Messages 協定並點擊測試連線。"
  - name: "從 AI 員工市場建立員工"
    text: "在「AI 員工市場」挑選官方精選範本，依「職務設定 → 模型與串接 → 確認建立」三步驟完成建立。"
  - name: "發起對話並委派首個後台任務"
    text: "在對話工作台傳送多步驟任務指令，系統在前台保持可對話的同時，於後台執行任務並產出可下載的交付物。"
faq:
  - q: "本機自託管需要預先安裝 Python 或 Node.js 嗎？"
    a: "不需要。Docker Compose 部署只需 Git、Docker Engine 與 Docker Compose v2；若本機尚未安裝 Docker，./start.sh 會偵測系統版本並提供互動式官方安裝引導，不會靜默提權。"
  - q: "如何取得自託管執行個體的平台管理員權限？"
    a: "整個執行個體中第一個成功註冊並登入的帳號會自動初始化為平台管理員（is_platform_admin），後續可在「設定 → 平台管理 → 使用者管理」中為其他成員授予或撤銷該角色。"
  - q: "本機啟動後需要設定 SMTP 電子郵件才能註冊嗎？"
    a: "不需要。全新本機部署預設未開啟 SMTP 時支援電子郵件密碼直接註冊（密碼 8–72 個 UTF-8 位元組）；如需開啟電子郵件驗證碼登入與定向邀請郵件，可在平台管理中設定並測試 SMTP。"
---

無論你想先快速體驗雲端產品，或是在本機電腦／內網伺服器啟動完整開源架構，都可以依本指南在 **5 分鐘左右** 跑通 KIKO（KIKONOW，`kikoteam.com`）的第一條 AI 員工後台任務。

## 路徑一：雲端線上體驗（零部署）

1. 前往 [https://www.kikoteam.com/register](/register?lang=zh-tw) 註冊帳號並登入（若平台開啟電子郵件驗證，請依提示完成驗證碼校驗）。
2. 進入預設首頁 **AI 員工市場**，頂部可直接開啟 **3 個使用範例資料的互動式沙盒**：
   - **客訴並行推進**：同一對話同時跟進兩筆客訴，核查紀錄並產出報告與應對話術；
   - **會後主動跟進**：萃取會議決議並主動聯繫負責人確認待辦事項；
   - **告警自主排障**：模擬夜間支付成功率告警的排查與恢復流程。
3. 也可點選任意官方精選範本，點擊「**用此範本建立**」，依精靈綁定模型後即可開始真實任務。

> [!NOTE]
> 範例沙盒均基於去識別化範例資料運作；雲端新使用者預設贈送體驗點數（具體額度與官方模型計費標準以平台「我的點數」頁面即時顯示為準）。

## 路徑二：開源本機一鍵啟動（Docker）

### 1. 環境需求

- **作業系統**：macOS 13.3+（Apple Silicon / Intel）或 Linux（建議 Ubuntu 22.04+ / Debian 11+）
- **相依工具**：Git、Docker Engine 與 Docker Compose v2（支援 `docker compose up --wait`）
- **硬體建議**：至少 2 核心 CPU、4 GB 可用記憶體、10 GB 磁碟空間
- **網路需求**：首次啟動需拉取基礎映像檔與建置相依套件；執行任務時需能存取所設定的模型 API

### 2. 複製儲存庫並執行 `./start.sh`

```sh
git clone https://github.com/unrealm-ai/kikonow.git
cd kikonow
./start.sh
```

首次執行 `./start.sh` 會自動完成：

1. 生成權限為 `0600` 的 `.env`（含隨機資料庫密碼與 `KIKO_AUTH_SECRET`）及 `.kiko-local/runtime.env`，並在 `~/.kiko` 初始化持久化目錄；
2. 建置 `web`、`backend`、`event-hub`、`agent-engine` 與 `sandbox-runner` 映像檔；
3. 啟動 `postgres:18.7` 與 `backend`，由 `event-hub` 持有 PostgreSQL Advisory Lock 自動執行資料庫遷移；
4. 執行 `template-catalog` 同步內建官方 AI 員工範本、15 個官方 Skill、3 個 CLI 與官方 MCP 外掛定義；
5. 啟動 `agent-engine` 並向 `backend` 註冊心跳。

終端機印出存取位址後，在瀏覽器開啟：

```text
http://localhost:18080
```

> [!IMPORTANT]
> 整個執行個體中**第一個成功註冊並登入的帳號**會自動取得平台管理員（`is_platform_admin`）權限。請妥善保管該帳號與 `.env` 中的 `KIKO_AUTH_SECRET`（初始化後嚴禁隨意更換）。

### 3. 設定第一個大型語言模型

1. 在左側導覽列開啟「**資源庫 → 模型**」，點擊「**+ 新增模型設定**」。
2. 選擇與服務商相符的協定類型並填寫資訊：
   - `Chat Completions`：DeepSeek、OpenAI、通義千問、智譜、vLLM / Ollama 相容介面
   - `Responses`：OpenAI Responses API 相容服務
   - `Anthropic Messages`：Anthropic Claude 系列及相容閘道
3. 點擊「**測試連線**」。Backend 會並行執行文字與圖文連通探測並回傳去識別化回執；**文字測試通過且回執未過期**後即可儲存（API Key 加密儲存，儲存後不回顯）。

### 4. 建立第一位 AI 員工並委派任務

1. 開啟「**AI 員工市場**」，選擇任一範本（如「行情簡報員」「經營資料分析師」「會議跟進專員」或「研發交付助理」）。
2. 點擊「**用此範本建立**」，完成三步驟精靈：**職務設定 → 模型與串接 → 確認建立**。
3. 進入「**對話**」工作台，嘗試傳送一條需要多步驟處理的指令：

```text
請查詢最近一個交易日的上證指數與滬深 300 表現，
在專案目錄中生成一份附帶交易日期、時間與資料來源的 Markdown 收盤簡報。
```

主對話會立即受理並委派一條**後台任務（Task）**。你可以在任務執行期間繼續在前台提問或補充需求，完成後直接在任務詳情或專案檔案樹下載產物。

## 接下來推薦閱讀

- [串接飛書、釘釘與企業微信長連線](/zh-tw/docs/im-channels/)
- [管理能力套件、Skill 與 MCP 外掛](/zh-tw/docs/skills-and-mcp/)
- [生產多執行個體部署與 Nginx 安全路由](/zh-tw/docs/self-hosted-deployment/)
