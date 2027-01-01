---
title: "開源自託管與生產部署指南"
seoTitle: "開源自託管與生產多執行個體部署指南（Docker / Nginx / 環境變數）"
description: "面向維運與自託管團隊的 KIKO（KIKONOW，kikoteam.com）生產部署參考：三映像檔拓撲、Nginx 必須攔截的內部路徑、核心環境變數、平滑升級與備份清單。"
directAnswer: "KIKO（KIKONOW，kikoteam.com）生產環境由 backend、event-hub、agent-engine 三個容器映像檔加 PostgreSQL 18+ 組成。公網僅需暴露單一 HTTPS 網域指向 backend:8080，並在反向代理層攔截 /api/internal/v1/ 與 6 個內部 /mcp/* 路徑，同時關閉 /tasks/ 存取日誌以防 bearer 外洩。"
category: deployment
order: 1
updatedAt: "2026-12-06"
publishedAt: "2026-12-06"
translationKey: self-hosted-deployment
tags: ["開源部署", "自託管", "Docker", "Nginx", "PostgreSQL"]
keywords: ["KIKO部署", "開源AI員工自託管", "企業私有化部署數位員工", "KIKONOW Docker"]
related:
  - /zh-tw/docs/quickstart/
  - /zh-tw/docs/security-governance/
  - /zh-tw/blog/openclaw-vs-kiko-cloud/
faq:
  - q: "三個服務中哪些支援水平擴展多副本？"
    a: "backend（無狀態 HTTP/SSE 與 Web 靜態資源）與 agent-engine（工作階段執行，須為每個執行個體設定唯一穩定的 KIKO_ENGINE_HOST_ID）均支援多執行個體水平擴展；event-hub 為全域單活架構（可部署熱備執行個體，透過 PostgreSQL Advisory Lock 自動選主）。"
  - q: "啟用 S3 物件儲存後，還需要掛載共享本機目錄嗎？"
    a: "需要。S3（透過 KIKO_STORAGE_S3_* 啟用）用於存放不可變 Skill 資產與固定交付檔案版本；沙盒工作目錄與原生工作階段歷史仍仰賴 POSIX 檔案系統，因此多副本生產部署中 backend 與 agent-engine 須將同一份支援檔案鎖的持久磁碟區掛載至 /mnt/kikonow。"
  - q: "升級新版本時需要注意什麼順序？"
    a: "先完整備份 PostgreSQL、.env 與持久磁碟區；再優雅停止舊版 event-hub（釋放 Advisory Lock）並啟動新版自動執行 SQL 遷移；隨後執行一次性 backend sync-catalog 同步內建目錄；最後滾動更新 backend 與 agent-engine（建議設定 90 秒以上 stop_grace_period）。"
---

本指南提煉自開源儲存庫 [docs/deployment.md](https://github.com/unrealm-ai/kikonow/blob/main/docs/deployment.md)，面向希望在自有伺服器或企業內網生產部署 **KIKO（KIKONOW，`kikoteam.com`）** 的研發與維運團隊。

## 一、生產容器拓撲

| 服務 | 映像檔 | 預設連接埠 | 副本策略 | 職責說明 |
| :--- | :--- | :--- | :--- | :--- |
| `backend` | `ghcr.io/unrealm-ai/kikonow/backend` | `8080` | **可多副本擴展** | 唯一對外接收公網流量的服務（API、SSE、Web 靜態資源、`/docs`、`/blog`、`/healthz`、`/readyz`） |
| `event-hub` | `ghcr.io/unrealm-ai/kikonow/event-hub` | `8081`（探針）<br>`8082`（內部） | **全域單活（可熱備）** | PostgreSQL Advisory Lock 自動選主；自動執行資料庫遷移、維護 IM 長連線與排程觸發 |
| `agent-engine` | `ghcr.io/unrealm-ai/kikonow/agent-engine` | `8083`（本機探針） | **可多執行個體擴展** | 須設定唯一穩定 `KIKO_ENGINE_HOST_ID`，透過 `KIKO_ENGINE_CAPACITY`（預設 `100`）控制單機並行工作階段上限 |
| `postgres` | `postgres:18.7` | `5432` | 主從 HA / 託管 PG | 儲存業務事實、設定版本、加密憑證參照與可靠工作階段事件 |

從 PostgreSQL 16 升級時，請先停止寫入，備份資料庫、設定和持久儲存空間。將備份還原至掛載於 `/var/lib/postgresql` 的 PostgreSQL 18 新磁碟區，保留舊磁碟區以便回復。`./start.sh` 偵測到舊磁碟區時會在停止現有服務前結束。

> [!CAUTION]
> **切勿將 `event-hub`、`agent-engine` 或 `postgres` 的連接埠暴露到公網。** 公網只需將單一 HTTPS 網域轉發至 `backend:8080`。

## 二、Nginx 反向代理與必須攔截的內部路徑

`backend:8080` 同時承載公網路由與內部元件協作端點，**公網入口必須回傳 `403` 拒絕外部存取以下前綴**：

- `/api/internal/v1/`
- `/mcp/task-delegation`
- `/mcp/platform-plugins/`
- `/mcp/task-space-history`
- `/mcp/task-progress`
- `/mcp/human-confirmations/`
- `/mcp/work-items/`

核心 Nginx 設定片段範例：

```nginx
server {
    listen 443 ssl http2;
    server_name kiko.example.com;

    # 1. 嚴禁公網存取內部協作 API 與內部 MCP 端點
    location ~ ^/(api/internal/v1|mcp/(task-delegation|task-space-history|task-progress|human-confirmations|work-items|platform-plugins))(/|$) {
        return 403;
    }

    # 2. /tasks/<token> 包含 bearer，嚴禁記錄原始 URI 與錯誤詳情
    location ^~ /tasks/ {
        access_log off;
        error_log /dev/null crit;
        proxy_pass http://kiko_backend;
        proxy_http_version 1.1;
        proxy_set_header Host $host;
        proxy_set_header X-Forwarded-Proto $scheme;
        proxy_cache off;
    }

    # 3. 即時 SSE 事件流關閉緩衝
    location ~ ^/api/v1/.*/events/stream$ {
        proxy_pass http://kiko_backend;
        proxy_http_version 1.1;
        proxy_set_header Connection "";
        proxy_set_header Host $host;
        proxy_set_header X-Forwarded-Proto $scheme;
        proxy_buffering off;
        proxy_cache off;
        proxy_read_timeout 3600s;
    }

    # 4. 其餘公開路由（含 SPA 工作台、/docs/、/blog/、/llms.txt 等）
    location / {
        proxy_pass http://kiko_backend;
        proxy_http_version 1.1;
        proxy_set_header Host $host;
        proxy_set_header X-Real-IP $remote_addr;
        proxy_set_header X-Forwarded-For $proxy_add_x_forwarded_for;
        proxy_set_header X-Forwarded-Proto $scheme;
        client_max_body_size 100m;
    }
}
```

## 三、關鍵環境變數速查

| 變數名稱 | 所屬服務 | 必填 | 說明 |
| :--- | :--- | :---: | :--- |
| `DATABASE_URL` | `backend` / `agent-engine` | 是 | PostgreSQL 18+ 連線 DSN（`event-hub` 使用 `EVENT_HUB_DATABASE_URL`） |
| `KIKO_AUTH_SECRET` | `backend` | 是 | **≥32 位元組**高熵隨機金鑰，用於工作階段簽章與資料庫憑證加密；**初始化後嚴禁隨意更換** |
| `KIKO_PUBLIC_ORIGIN` | `backend` | 是 | 外部存取 Origin（如 `https://kiko.example.com`，結尾不帶 `/`） |
| `KIKO_ENGINE_TOKEN` | `backend` / `agent-engine` | 是 | **≥32 位元組**內部認證金鑰（兩端一致） |
| `KIKO_HUB_TOKEN` | `backend` / `event-hub` | 是 | **≥32 位元組**內部認證金鑰（兩端一致） |
| `KIKO_STORAGE_LOCAL_ROOT` | `backend` / `agent-engine` | 否 | 持久儲存根目錄，容器預設 `/mnt/kikonow` |
| `KIKO_STORAGE_S3_*` | `backend` / `agent-engine` | 否 | 任一非空即啟用 S3 相容儲存；設定不完整會直接拒絕啟動（不靜默回退至本機） |
| `KIKO_TRUSTED_PROXY_CIDRS` | `backend` | 否 | 可信反向代理網段（以逗號分隔的 CIDR） |
| `KIKO_MCP_PRIVATE_CIDRS` | `backend` | 否 | 僅首次匯入舊白名單；之後在「平台管理 → 外掛整合」設定 MCP 私網存取，無須重啟。 |
| `KIKO_ALLOW_HTTP_IP_ORIGIN` | `backend` | 否 | 僅可信內網純 HTTP + IP 存取時顯式設為 `true` |

## 四、災難復原與升級必須備份的三項資產

1. **PostgreSQL 完整傾印**（`pg_dump` 或一致性磁碟區快照）；
2. **設定檔與金鑰**：`.env`（尤其 `KIKO_AUTH_SECRET`）與 `.kiko-local/`；
3. **持久化目錄與物件儲存**：`KIKO_STORAGE_LOCAL_ROOT`（專案檔案、工作階段歷史、上傳回執）以及本機／S3 不可變 Skill 與交付檔案。
