---
title: "セルフホスト・本番デプロイガイド"
seoTitle: "セルフホスト・本番デプロイガイド（Docker / Nginx / 環境変数）"
description: "KIKO（KIKONOW、kikoteam.com）をセルフホストで本番運用するためのリファレンス：3 コンテナ構成、必須の Nginx 内部パス遮断、主要環境変数、ローリングアップグレード、バックアップチェックリストを解説します。"
directAnswer: "本番環境の KIKO（KIKONOW、kikoteam.com）は 3 つのコンテナイメージ（backend、event-hub、agent-engine）と PostgreSQL 18+ で構成されます。backend:8080 へ向かう単一の HTTPS ドメインのみを公開し、リバースプロキシで /api/internal/v1/ および 6 つの内部 /mcp/* パスに HTTP 403 を返却し、ベアラートークン漏えい防止のため /tasks/ のアクセスログを無効化してください。"
category: deployment
order: 1
updatedAt: "2026-12-06"
publishedAt: "2026-12-06"
translationKey: self-hosted-deployment
tags: ["セルフホスト", "デプロイ", "Docker", "Nginx", "PostgreSQL"]
keywords: ["KIKO デプロイ", "オープンソース AI 社員 セルフホスト", "プライベートデプロイ デジタル社員", "KIKONOW Docker"]
related:
  - /ja/docs/quickstart/
  - /ja/docs/security-governance/
  - /ja/blog/openclaw-vs-kiko-cloud/
faq:
  - q: "3 つのサービスのうち、複数レプリカで水平スケールできるのはどれですか？"
    a: "backend（ステートレスな HTTP/SSE および静的 Web アセット）と agent-engine（セッション実行。各インスタンスに一意かつ固定の KIKO_ENGINE_HOST_ID を割り当て）の双方が複数レプリカでの水平スケールに対応しています。event-hub はグローバルなアクティブ・スタンバイモデルであり、ホットスタンバイインスタンスを複数起動しておくと PostgreSQL Advisory Lock によりアクティブリーダーが自動選出されます。"
  - q: "S3 互換オブジェクトストレージを有効にした場合でも、共有ローカルボリュームは必要ですか？"
    a: "はい。S3（KIKO_STORAGE_S3_* で有効化）は不変の Skill アセットとバージョン固定された成果物ファイルを保存します。サンドボックスの作業ディレクトリとネイティブのセッション履歴には引き続き POSIX ファイルシステムが必要なため、複数レプリカの本番環境では backend と agent-engine の双方に同一のロック対応永続ボリュームを /mnt/kikonow へマウントしてください。"
  - q: "新バージョンへアップグレードする際の推奨手順は何ですか？"
    a: "まず PostgreSQL、.env、および永続ボリュームをバックアップします。次に旧 event-hub をグレースフル停止して Advisory Lock を解放し、新バージョンを起動して SQL マイグレーションを自動適用します。続いて単発の backend sync-catalog ジョブを実行して組み込みカタログ項目を更新し、最後に backend と agent-engine をローリング更新します（stop_grace_period は最低 90 秒に設定）。"
---

本ガイドは、専用サーバーや社内プライベートネットワーク上で **KIKO（KIKONOW、`kikoteam.com`）**を本番運用するエンジニアリング・運用チーム向けに、リポジトリのデプロイリファレンス [docs/deployment.md](https://github.com/unrealm-ai/kikonow/blob/main/docs/deployment.md) の要点をまとめたものです。

## 1. 本番コンテナトポロジ

| サービス | コンテナイメージ | デフォルトポート | スケーリングモデル | 責務 |
| :--- | :--- | :--- | :--- | :--- |
| `backend` | `ghcr.io/unrealm-ai/kikonow/backend` | `8080` | **水平スケール可能** | 唯一のパブリック通信エントリポイント（API、SSE、Web 静的バンドル、`/docs`、`/blog`、`/healthz`、`/readyz`） |
| `event-hub` | `ghcr.io/unrealm-ai/kikonow/event-hub` | `8081`（プローブ）/ `8082`（内部） | **グローバルアクティブ・スタンバイ** | PostgreSQL Advisory Lock によるリーダー選出、自動スキーママイグレーション、アウトバウンド IM 常時接続維持、Cron トリガースケジューリング |
| `agent-engine` | `ghcr.io/unrealm-ai/kikonow/agent-engine` | `8083`（ローカルプローブ） | **水平スケール可能** | 一意かつ固定の `KIKO_ENGINE_HOST_ID` が必須。`KIKO_ENGINE_CAPACITY`（デフォルト `100`）でホストあたりの同時セッション数を制限 |
| `postgres` | `postgres:18.7` | `5432` | プライマリ・レプリカ HA / マネージド PG | ドメイン事実、設定バージョン、暗号化認証情報参照、信頼性のあるセッションイベントを格納 |

PostgreSQL 16 からのアップグレード時は書き込みを停止し、データベース、設定、永続ストレージをバックアップします。ダンプを `/var/lib/postgresql` にマウントした PostgreSQL 18 の新しいボリュームに復元し、ロールバック用に旧ボリュームを残してください。`./start.sh` は旧ボリュームを検出すると、稼働中のサービスを停止する前に終了します。

> [!CAUTION]
> **`event-hub`、`agent-engine`、`postgres` のポートは絶対にパブリックインターネットへ公開しないでください。** 単一の公開 HTTPS ドメインのみを `backend:8080` へルーティングしてください。

## 2. Nginx リバースプロキシと必須の内部パス遮断

`backend:8080` は公開ルートとサービス間内部エンドポイントの双方を提供しているため、**公開リバースプロキシでは以下のプレフィックスに対して必ず HTTP `403` を返却してください**。

- `/api/internal/v1/`
- `/mcp/task-delegation`
- `/mcp/platform-plugins/`
- `/mcp/task-space-history`
- `/mcp/task-progress`
- `/mcp/human-confirmations/`
- `/mcp/work-items/`

Nginx サーバーブロックのリファレンス設定：

```nginx
server {
    listen 443 ssl http2;
    server_name kiko.example.com;

    # 1. 内部連携 API および内部 MCP エンドポイントへの外部アクセスを遮断
    location ~ ^/(api/internal/v1|mcp/(task-delegation|task-space-history|task-progress|human-confirmations|work-items|platform-plugins))(/|$) {
        return 403;
    }

    # 2. /tasks/<token> はベアラートークンを含むため、生 URI やエラー詳細をログ出力しない
    location ^~ /tasks/ {
        access_log off;
        error_log /dev/null crit;
        proxy_pass http://kiko_backend;
        proxy_http_version 1.1;
        proxy_set_header Host $host;
        proxy_set_header X-Forwarded-Proto $scheme;
        proxy_cache off;
    }

    # 3. リアルタイム SSE イベントストリームではバッファリングを無効化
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

    # 4. その他の公開ルート（SPA ワークベンチ、/docs/、/blog/、/llms.txt など）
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

## 3. 主要環境変数リファレンス

| 環境変数 | 対象サービス | 必須 | 説明 |
| :--- | :--- | :---: | :--- |
| `DATABASE_URL` | `backend` / `agent-engine` | はい | PostgreSQL 18+ 接続 DSN（`event-hub` は `EVENT_HUB_DATABASE_URL` を使用） |
| `KIKO_AUTH_SECRET` | `backend` | はい | セッション署名および DB 認証情報暗号化用の高エントロピーランダム鍵（**32 バイト以上**）。**初期化後に不用意にローテーションしないでください** |
| `KIKO_PUBLIC_ORIGIN` | `backend` | はい | 外部ブラウザからのオリジン URL（例：`https://kiko.example.com`、末尾 `/` なし） |
| `KIKO_ENGINE_TOKEN` | `backend` / `agent-engine` | はい | サービス間共通認証トークン（**32 バイト以上**、両サービスで一致させる） |
| `KIKO_HUB_TOKEN` | `backend` / `event-hub` | はい | サービス間共通認証トークン（**32 バイト以上**、両サービスで一致させる） |
| `KIKO_STORAGE_LOCAL_ROOT` | `backend` / `agent-engine` | いいえ | 永続ストレージのルートディレクトリ（コンテナデフォルト：`/mnt/kikonow`） |
| `KIKO_STORAGE_S3_*` | `backend` / `agent-engine` | いいえ | いずれかの変数を設定すると S3 互換ストレージが有効化。設定が不完全な場合は起動時に即時エラー終了（ローカルディスクへのサイレントフォールバックなし） |
| `KIKO_TRUSTED_PROXY_CIDRS` | `backend` | いいえ | 信頼するリバースプロキシのサブネット（カンマ区切り CIDR） |
| `KIKO_MCP_PRIVATE_CIDRS` | `backend` | いいえ | レガシー初期取り込み専用。初期化後はプラットフォーム管理 > 連携設定からプライベート MCP アクセスを管理でき、再起動不要 |
| `KIKO_ALLOW_HTTP_IP_ORIGIN` | `backend` | いいえ | 信頼済みプライベートネットワークで平文 HTTP + IP アクセスを行う場合にのみ明示的に `true` を設定 |

## 4. バックアップ必須の 3 大アセット（障害復旧・アップグレード）

1. **PostgreSQL フルダンプ**（`pg_dump` または整合性のあるボリュームスナップショット）
2. **設定ファイルとシークレット**：`.env`（特に `KIKO_AUTH_SECRET`）および `.kiko-local/`
3. **永続ストレージおよびオブジェクトストレージ**：`KIKO_STORAGE_LOCAL_ROOT`（プロジェクトファイル、セッション履歴、アップロードレシート）と、ローカルまたは S3 上の不変 Skill パッケージおよび成果物
