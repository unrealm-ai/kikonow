<h1 align="center">
  <a href="https://www.kikoteam.com/?lang=zh-tw"><img src="../../web/public/brand/mark.svg" alt="KIKO" height="40" valign="middle" /></a>&nbsp; KIKO · KIKONOW
</h1>

<p align="center">
  開源自託管的企業級 AI 員工平台，具備雲端沙盒 Harness 執行、主動推進長週期任務，並支援一鍵串接企業 ERP、CRM 與 IM 等系統。
</p>

<p align="center">
  <a href="https://github.com/unrealm-ai/kikonow/stargazers"><img src="https://img.shields.io/github/stars/unrealm-ai/kikonow?style=flat&amp;label=%E2%98%85&amp;color=159F73" alt="GitHub Stars" /></a>
  <a href="https://github.com/unrealm-ai/kikonow/actions/workflows/images.yml"><img src="https://img.shields.io/github/actions/workflow/status/unrealm-ai/kikonow/images.yml?style=flat&amp;label=images&amp;logo=githubactions&amp;logoColor=white" alt="Container Images CI" /></a>
  <a href="../../LICENSE"><img src="https://img.shields.io/badge/license-Apache_2.0_with_Conditions-159F73?style=flat" alt="License: Apache 2.0 with Conditions" /></a>
  <a href="../../backend/go.mod"><img src="https://img.shields.io/badge/Go-1.27+-00ADD8?style=flat&amp;logo=go&amp;logoColor=white" alt="Go 1.27+" /></a>
  <a href="../../web/package.json"><img src="https://img.shields.io/badge/Vue-3.5-4FC08D?style=flat&amp;logo=vuedotjs&amp;logoColor=white" alt="Vue 3.5" /></a>
  <img src="https://img.shields.io/badge/macOS%20%7C%20Linux%20%7C%20Docker-24292F?style=flat" alt="支援平台：macOS、Linux、Docker" />
</p>

<p align="center">
  <a href="../../README.md">English</a> ·
  <a href="../zh-CN/README.md">简体中文</a> ·
  <b>繁體中文</b> ·
  <a href="../ja-JP/README.md">日本語</a> ·
  <a href="../ko-KR/README.md">한국어</a> ·
  <a href="../ar-SA/README.md">العربية</a> ·
  <a href="../vi-VN/README.md">Tiếng Việt</a>
</p>

<p align="center">
  <a href="https://www.kikoteam.com/?lang=zh-tw">線上體驗</a> ·
  <a href="#快速開始">快速開始</a> ·
  <a href="https://www.kikoteam.com/zh-tw/templates/">員工範本</a> ·
  <a href="https://www.kikoteam.com/zh-tw/docs/">線上文件</a> ·
  <a href="../deployment.md">部署指南</a> ·
  <a href="https://github.com/unrealm-ai/kikonow/issues">Issues</a>
</p>

<p align="center">
  <img src="../assets/readme/preview-carousel-zh.webp" alt="KIKONOW 介面預覽：統一派活首頁、雲端沙盒全螢幕工作台、長週期任務簽核、AI 員工廣場、企業 MCP 外掛生態、分場景權限能力套件與多端企業 IM 串接" width="100%" />
</p>


## 核心能力

| 能力 | 說明 | 相關文件 |
| --- | --- | --- |
| **雲端 Harness 沙盒** | 企業級 Harness 環境隔離，安全可信，雲端 7×24 小時在崗，無須個人辦公電腦連線 | [核心概念](https://www.kikoteam.com/zh-tw/docs/core-concepts/) · [執行模式](../../sandbox-runner/docs/execution-modes.md) |
| **內建多種 Harness** | 原生內建 Pi、Codex、Claude Code、AGY 與 WorkBuddy 等多種主流 Harness 引擎 | [內建引擎](../../agent-engine/docs/builtin-claude-code.md) · [Skill 與 MCP](https://www.kikoteam.com/zh-tw/docs/skills-and-mcp/) |
| **主動推進長週期任務** | 透過任務卡交接與追蹤，將跨天、跨人、多系統互動的長週期任務推進至完成 | [人機協作](https://www.kikoteam.com/zh-tw/docs/human-in-the-loop/) · [協作指南](../guides/channels-and-collaboration.md) |
| **整合多種企業 IM** | 原生整合飛書（Lark）、釘釘、企業微信等企業 IM，主動長連線串接，支援私訊、群組與跨群協作 | [IM 管道](https://www.kikoteam.com/zh-tw/docs/im-channels/) · [串接指南](../guides/channels-and-collaboration.md) |
| **內建豐富產業解決方案，開箱即用** | 涵蓋營運分析、內容營運、客戶跟進、研發交付、電商等高頻場景的職務範本 | [員工範本](https://www.kikoteam.com/zh-tw/templates/) · [能力設定](../guides/employees-and-capabilities.md) |
| **依場景拆分權限，管住工具邊界** | 員工能力套件依「私訊 / 群組 / 觸發器」分別限定權限範圍，支援完整 Trace 回放 | [安全與治理](https://www.kikoteam.com/zh-tw/docs/security-governance/) · [SECURITY.md](../../SECURITY.md) |



## 快速開始

### 方式一：本機啟動（macOS / Linux）

```bash
git clone https://github.com/unrealm-ai/kikonow.git
cd kikonow
./start.sh
```

### 方式二：伺服器部署

```bash
./start.sh --host
```

<details>
<summary>常用 <code>./start.sh</code> 指令、部署細節與 GHCR 映像檔清單</summary>

| 指令 | 說明 |
| --- | --- |
| `./start.sh` / `./start.sh up` | 拉取最新驗收通過的完整映像檔批次並啟動 |
| `./start.sh --version v1.2.3` | 啟動指定標籤版本（亦支援完整 Git SHA） |
| `./start.sh --host` | 伺服器模式啟動（不自動建立帳號，預設 Podman 沙盒） |
| `./start.sh up --build` | 開發時從目前本機原始碼建置映像檔 |
| `./start.sh status` | 查看各容器運作與健康檢查狀態 |
| `./start.sh logs` | 查看容器結束碼、OOM、重啟次數、錯誤分類與服務日誌 |
| `./start.sh down` | 停止容器（保留資料庫磁碟區與 `~/.kiko` 資料目錄） |

**GHCR 雙架構映像檔（`linux/amd64` + `linux/arm64`）：**

| 映像檔 | 內容 |
| --- | --- |
| `ghcr.io/unrealm-ai/kikonow/backend` | Backend 服務與 Web 前端靜態資源 |
| `ghcr.io/unrealm-ai/kikonow/event-hub` | Event Hub 服務與內嵌 PostgreSQL 遷移 |
| `ghcr.io/unrealm-ai/kikonow/agent-engine` | Agent Engine、Pi / Codex / Claude Code 執行期、`kiko` CLI、rootless Podman 與 Sandbox Runner |
| `ghcr.io/unrealm-ai/kikonow/sandbox` | Podman 模式專用的獨立 Sandbox Runner 與 builtin-mcp 映像檔 |
| `ghcr.io/unrealm-ai/kikonow/xhs-runtime` | 選用的小紅書執行期映像檔（按需啟動） |

版本標籤與發布規範詳見 [docs/spec/tagged-multiarch-release.md](../spec/tagged-multiarch-release.md)。

</details>

---

## 系統架構
![KIKONOW 系統架構圖](../architecture/assets/architecture-zh.png)

> 更多設計文件：[整體架構速覽](../architecture/README.md) · [領域模型](../architecture/domain-model.md) · [工作階段生命週期](../architecture/conversation-lifecycle.md) · [功能狀態與路線圖](../README.md#功能状态)

---

## 社群與支援

- **文件與網站**：[kikoteam.com](https://www.kikoteam.com/?lang=zh-tw) · [線上文件](https://www.kikoteam.com/zh-tw/docs/) · [官方部落格](https://www.kikoteam.com/zh-tw/blog/) · [儲存庫文件索引](../README.md) · [天使企業共創計畫](https://www.kikoteam.com/zh-tw/angel/)
- **問題回報**：Bug 回報與功能建議歡迎直接提交 **[GitHub Issues](https://github.com/unrealm-ai/kikonow/issues)**。
- **使用者交流群**：使用微信掃描 QR Code 加入 **KIKONOW 官方使用者群 1**（自託管執行個體可在 **平台管理 → 站點設定** 中自訂交流群 QR Code 與聯絡方式）：

<details>
<summary>查看 KIKONOW 官方使用者交流群 QR Code</summary>

<p align="center">
  <img src="../../web/public/brand/community-group-qr.jpg" alt="KIKONOW 官方使用者群 1（微信或企業微信掃描加入）" width="260" />
</p>

</details>

<a href="https://github.com/unrealm-ai/kikonow/graphs/contributors">
  <img src="https://contrib.rocks/image?repo=unrealm-ai/kikonow" alt="KIKONOW 貢獻者" />
</a>

<p align="center">
  <a href="https://star-history.com/#unrealm-ai/kikonow&Date">
    <picture>
      <source media="(prefers-color-scheme: dark)" srcset="https://api.star-history.com/svg?repos=unrealm-ai/kikonow&type=Date&theme=dark" />
      <source media="(prefers-color-scheme: light)" srcset="https://api.star-history.com/svg?repos=unrealm-ai/kikonow&type=Date" />
      <img alt="Star History Chart" src="https://api.star-history.com/svg?repos=unrealm-ai/kikonow&type=Date" width="840" />
    </picture>
  </a>
</p>

## 開源授權條款

本專案基於 **[KIKO Open Source License（Apache License 2.0 附加商業限制條款）](../../LICENSE)** 發布：個人學習研究、企業內部自託管，以及為單一客戶內部自用提供私有化部署均免費授權；未經書面授權，禁止將本專案或其衍生版本作為多租戶 SaaS / 託管雲對外商業營運，且禁止移除或竄改 `KIKO`（`KIKONOW`）品牌識別與版權聲明。第三方授權詳見 [NOTICE](../../NOTICE)。
