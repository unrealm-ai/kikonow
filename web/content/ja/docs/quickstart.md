---
title: "5 分クイックスタート（クラウド版・Docker セルフホスト）"
seoTitle: "クイックスタート：5 分で KIKO エンタープライズ AI 社員プラットフォームを起動"
description: "KIKO Cloud で KIKO（KIKONOW、kikoteam.com）をすぐ始める方法、または Docker Compose と ./start.sh でローカルに完全なセルフホスト環境を起動する手順を解説します。"
directAnswer: "kikoteam.com/register から KIKO Cloud に登録すれば 3 つの対話型サンドボックスをすぐに体験できます。あるいは github.com/unrealm-ai/kikonow をクローンし、Docker Compose v2 で ./start.sh を実行するだけで、数分以内に http://localhost:18080 で完全なローカル環境を起動できます。"
category: getting-started
order: 2
updatedAt: "2026-12-06"
publishedAt: "2026-12-06"
translationKey: quickstart
tags: ["クイックスタート", "Docker", "セルフホスト", "MCP"]
keywords: ["KIKO クイックスタート", "KIKONOW インストール", "セルフホスト AI 社員", "オープンソース AI 社員 Docker"]
related:
  - /ja/docs/overview/
  - /ja/blog/enterprise-ai-employee-platform-guide/
steps:
  - name: "クラウド版を選択するかオープンソースリポジトリをクローンする"
    text: "運用不要のクラウド版は https://www.kikoteam.com/register から登録します。ローカル起動の場合は git clone https://github.com/unrealm-ai/kikonow.git を実行し、./start.sh を起動してください。"
  - name: "初期管理者アカウントを作成する"
    text: "http://localhost:18080 でメールアドレスとパスワードを入力して登録します。最初にログインへ成功したアカウントが自動的にプラットフォーム管理者になります。"
  - name: "LLM エンドポイントを設定し接続テストを行う"
    text: "リソース > モデル から Chat Completions、OpenAI Responses、または Anthropic Messages プロトコルでモデルを追加し、接続テストを実行してから保存します。"
  - name: "テンプレートから AI 社員を作成する"
    text: "AI 社員マーケットプレイスを開き、公式テンプレートを選択して 3 ステップウィザード（役割設定、モデルと連携、作成確認）を完了します。"
  - name: "バックグラウンド並列タスクを依頼する"
    text: "会話ワークベンチで複数ステップの業務を送信します。タスクがダウンロード可能な成果物を生成している間も、フォアグラウンドで会話を続けられます。"
faq:
  - q: "ローカルで Docker セルフホストを行うための前提条件は何ですか？"
    a: "macOS 13.3 以降または Linux（Ubuntu 22.04 以降 / Debian 11 以降）、Git、Docker Engine、および Docker Compose v2 が必要です。ハードウェア要件は最低 2 CPU コア、4 GB RAM、10 GB の空きディスク容量です。"
  - q: "ローカル検証に SMTP メールサーバーは必要ですか？"
    a: "いいえ。新規セルフホスト環境では、SMTP なしでもメールアドレス＋パスワードによる直接登録（8〜72 UTF-8 バイト）が可能です。後からプラットフォーム管理画面で必要に応じて SMTP を設定・テストできます。"
  - q: "KIKO はどの LLM API プロトコルに対応していますか？"
    a: "KIKO は Chat Completions（OpenAI、DeepSeek、Qwen、vLLM、Ollama 互換）、OpenAI Responses API、および Anthropic Messages API に対応しています。"
---

**マネージド版 KIKO Cloud**（セットアップ不要）または**オープンソースのローカル Docker** のいずれかを選び、約 5 分で最初の **KIKO（KIKONOW、`kikoteam.com`）** バックグラウンドタスクを実行しましょう。

## オプション 1：KIKO Cloud（運用不要）

1. [https://www.kikoteam.com/register](/register?lang=ja) からアカウントを登録します。
2. **AI 社員マーケットプレイス**を開き、**組み込みのサンプルサンドボックス 3 種**を体験します。
   - 顧客クレームの並列仕分け
   - 会議後のアクションアイテム追跡
   - 決済アラート障害の自律トラブルシューティング
3. あるいは公式厳選テンプレートを選び、**テンプレートから作成**をクリックして実際のチームメンバーをすぐに立ち上げます。

## オプション 2：Docker Compose によるローカルセルフホスト

### 1. 前提条件

- macOS 13.3 以降または Linux（Ubuntu 22.04 以降 / Debian 11 以降推奨）
- Git、**Docker Engine**、および **Docker Compose v2**
- 最低 **2 vCPU、4 GB RAM、10 GB ディスク空き容量**

### 2. クローンと起動

```sh
git clone https://github.com/unrealm-ai/kikonow.git
cd kikonow
./start.sh
```

初回実行時に `./start.sh` は、`0600` パーミッションの `.env` シークレット（`KIKO_AUTH_SECRET`、DB 認証情報）を自動生成し、コンテナをビルドして PostgreSQL 16.6 を起動します。続いて `event-hub` によるマイグレーション適用、`template-catalog` による**組み込みロールテンプレート 7 種・公式 Skill 15 種・CLI プラグイン 3 種・公式 MCP プラグイン**のシード投入を行い、`agent-engine` を起動します。

準備が完了したら、以下の URL にアクセスします。

```text
http://localhost:18080
```

> [!IMPORTANT]
> **最初に登録・ログインしたアカウント**がインスタンスのプラットフォーム管理者（`is_platform_admin`）として初期化されます。保存されたモデルやプラグインの認証情報は `KIKO_AUTH_SECRET` で暗号化されるため、初期化後に不用意にローテーションしないでください。

### 3. モデルプロファイルの追加

1. **リソース > モデル** へ移動し、**モデルを追加**をクリックします。
2. プロトコル（`Chat Completions`、`Responses`、または `Anthropic Messages`）を選択し、Base URL、Model ID、API Key を入力します。
3. **接続テスト**をクリックします。KIKO はバックエンドからエンドポイントを疎通検証し、テキストプローブの通過レシートが得られた後にのみ保存を許可します。

### 4. 本番デプロイ時の注意点

Nginx、Caddy、または Kubernetes Ingress の配下で本番運用へ移行する際は、HTTPS 経由で `backend:8080` のみを公開し、リバースプロキシ層で**内部パス**（`/api/internal/v1/` および内部向け `/mcp/*` エンドポイント）を**必ず遮断**してください。詳細はリポジトリ内の [docs/deployment.md](https://github.com/unrealm-ai/kikonow/blob/main/docs/deployment.md) または [セルフホスト・本番デプロイガイド](/ja/docs/self-hosted-deployment/) を参照してください。
