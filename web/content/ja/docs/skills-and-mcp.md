---
title: "能力パッケージ、Skill、CLI および MCP プラグイン"
seoTitle: "Skill・プラグインガイド（15 の Skill、3 つの CLI、12 の MCP プラグイン）"
description: "KIKO（KIKONOW、kikoteam.com）に標準搭載された 15 の Skill、3 つの CLI プラグイン、12 の公式 MCP プラグイン（WeChat 公式アカウント、Feishu Docs、DingTalk To-Do、Fxiaoke CRM、GitHub など）と、カスタム Skill のインポート方法およびリモート HTTPS MCP 連携を解説します。"
directAnswer: "KIKO（KIKONOW、kikoteam.com）には 15 の公式 Skill、3 つの CLI プラグイン、12 の公式 MCP プラグインが標準搭載されており、ZIP・公開 GitHub リポジトリ・Markdown によるカスタム Skill インポートや、任意のリモート HTTPS MCP サーバー接続（認証なし、API Key / Bearer、OAuth 2.0）に対応しています。すべてのアセットは能力パッケージ（CapabilityPackage）内でバージョン固定されたうえで AI 社員へ割り当てられます。"
category: capabilities
order: 1
updatedAt: "2026-12-22"
publishedAt: "2026-12-06"
translationKey: skills-and-mcp
tags: ["MCP", "Skill", "能力パッケージ", "Feishu MCP", "Fxiaoke CRM", "GitHub"]
keywords: ["MCP プラグイン", "Feishu MCP", "DingTalk MCP", "Fxiaoke CRM MCP", "Skill パッケージ", "KIKO プラグイン"]
related:
  - /ja/docs/core-concepts/
  - /ja/docs/employee-market/
  - /ja/docs/security-governance/
faq:
  - q: "社内で独自開発した内部 MCP サーバーを KIKO に接続できますか？"
    a: "はい。リソース > プラグイン を開き、プラグインを追加をクリックしてリモート HTTP/HTTPS MCP エンドポイントと認証方式を指定します。セルフホスト環境では、プラットフォーム管理 > 連携設定でプライベートネットワークのサブネットを明示的に許可してください。なお、ループバックおよびリンクローカルアドレスは恒久的にブロックされます。"
  - q: "Skill を更新すると、実行中のタスクの動作が突然変わってしまいますか？"
    a: "いいえ。Skill を公開すると常に不変のバージョンディレクトリが生成されます。割り当て済みの能力パッケージ（CapabilityPackage）はバインド済みバージョンに固定されたまま維持されるため、過去および実行中のセッションは元のスナップショットを保持します。管理者が明示的にパッケージをアップグレードして保存した場合にのみ、以降のタスクへ新バージョンが適用されます。"
  - q: "MCP プラグインの認証情報はワークスペース全体で共有することも、AI 社員ごとに分離することもできますか？"
    a: "両方に対応しています。KIKO はワークスペース共有接続と AI 社員専用アカウントの両方を提供します。認証情報はライブの initialize および tools/list プローブで検証した後に暗号化保存され、保存後に平文で再表示されることはありません。"
---

**KIKO（KIKONOW、`kikoteam.com`）**では、**Skill** が業務を「どのように」遂行するか（基準・チェックリスト・スクリプト）を定義し、**MCP プラグイン**が「どの外部システム」へアクセスできるかを提供し、**能力パッケージ（CapabilityPackage）**が両者を不変バージョンで固定したうえで AI 社員へシーン別の利用権限を付与します。

## 1. 標準搭載の公式 Skill 15 種

各 Skill はトップレベルの `SKILL.md` を起点とする標準ディレクトリ構造であり、任意で `scripts/`（Python、Bash など）、`templates/`、`references/` を同梱できます。

| スラッグ | 公式名称 | カテゴリ | 主な成果物とユースケース |
| :--- | :--- | :--- | :--- |
| `status-report` | 週次ステータス＆リスクレポート（Weekly Status & Risk Report） | コラボレーション | 進捗、リスク、ブロッカー、翌週計画を整理した構造化週報 |
| `minimax-xlsx` | Excel 統合＆数式チェック（Excel Merge & Formula Check） | マーケット・データ | 複数シート統合、列アライメント、数式検証、経営レポート作成 |
| `reconciliation` | 台帳照合（Ledger Reconciliation） | マーケット・データ | 2 つの明細や台帳を突き合わせ、差異明細とサマリーを出力 |
| `market-close` | A 株大引け市況ブリーフ（A-Share Market Close Brief） | マーケット・データ | リアルタイムの指数・銘柄データから生成するタイムスタンプ付き市況レポート |
| `synthesize-research` | ユーザーフィードバック統合（User Feedback Synthesis） | リサーチ | インタビュー、チケット、レビューから頻出の課題を抽出しニーズをクラスタリング |
| `competitive-brief` | 競合・業界ブリーフ（Competitive & Industry Brief） | リサーチ | 製品ポジショニング、機能変更、公開市場動向の比較分析 |
| `tavily-search` | Tavily Web 検索＆事実検証（Tavily Web Search & Verification） | リサーチ | 複数ソースの公開 Web 検索とクロスソースのファクトチェック |
| `kb-article` | サポート FAQ 作成（Support FAQ Authoring） | 営業・サポート | 単発の Q&A や障害対応ログを標準化されたナレッジベース記事へ変換 |
| `draft-content` | マルチチャネルコンテンツ下書き（Multi-Channel Content Draft） | コンテンツ運用 | WeChat 公式アカウント、コミュニティ、WeCom、メール向けの投稿・文面案を作成 |
| `pptx-generator` | プレゼン資料 PPT 生成（Presentation PPT Builder） | コンテンツ運用 | 構造化され編集可能なスライドデッキを生成 |
| `video-editing` | 動画編集・組み立て（Video Editing & Assembly） | コンテンツ運用 | アップロードされた動画・画像・音声（1 ファイル上限 32 MiB）をトリミング・結合し、ダウンロード可能な MP4 を出力 |
| `ffmpeg-media` | メディア解析・変換（Media inspection and conversion） | コンテンツ | `ffprobe` によるストリーム解析および FFmpeg によるトランスコード |
| `github-files` | GitHub リポジトリファイル操作（GitHub repository files） | エンジニアリング | `gh` を使ってファイルを読み取り、プロジェクト内に保存 |
| `feishu-bot` | Feishu アプリ操作（Feishu app operations） | オフィス | カスタムアプリとしてリクエストをプレビュー・送信 |
| `code-review` | GitHub PR レビュー（GitHub PR Review） | エンジニアリング | Diff を精査し、エッジケース、不具合、規約違反を検出 |

### 能力パッケージで CLI を有効化する

公式 CLI プラグインを AI 社員の能力パッケージへ追加すると、対応する Skill が自動的に含まれます。Skill のみを割り当てた場合は手順指示のみが提供されます。コマンドはサンドボックスのプロジェクトディレクトリ内で実行され、パイプや相対パスに対応します。

- **FFmpeg** はアカウント不要で利用できます。AI 社員に動画の再生時間や音声ストリームの確認などを依頼できます。
- **GitHub CLI** は AI 社員専用の GitHub.com 個人用アクセストークン（PAT）を使用します。ネイティブの `git` と `gh` が同じ PAT を共有するため、対象リポジトリに対して必要最小限の Contents、Issues、Pull requests 権限のみを付与してください。なお GitHub MCP は別個のプラグインとして扱われます。
- **Feishu CLI** はカスタムアプリの App ID と App Secret を使用し、プラットフォームがアプリ用のテナントトークンを取得します。アプリに必要な権限およびドキュメントアクセス権を付与してください。その AI 社員に Feishu チャネルのバインディングもある場合、`lark-cli` は有効な能力パッケージに割り当てられたアプリを使用し、そのターンではチャネルプロキシ付与は省略されます。

複数の能力パッケージから同じ Skill バージョンを参照できます。異なる 2 つの Skill が同一の技術名を共有している場合、または 2 つのパッケージが同じ Skill の異なるバージョンを固定している場合は、AI 社員の有効なパッケージから競合する参照を削除するかバージョンを揃えてください。

**信頼できる環境でのみ利用してください。** デフォルトでは、新しく起動された Bash プロセス、そのスクリプト、および子プロセスは付与されたすべての CLI トークンを読み取れます。必要な認証情報が 1 つでも不足している場合、コマンドは開始されません。ローカル作業のみを行う場合は、そのプロセスでの認証情報発行をスキップするよう、AI 社員に `bash_start` で `without_cli_credentials=true` を指定させてください（既存のログインファイルは維持されます）。接続解除を行うと今後の発行はブロックされます。漏えいしたトークンは各プロバイダー側で速やかに失効またはローテーションしてください。

### カスタム Skill をインポートする 4 つの方法

**リソース > Skill** から、ワークスペース管理者は以下の方法で Skill を追加できます。

1. **ZIP アーカイブのアップロード**：ディレクトリ構成（`SKILL.md`、`scripts/`、`templates/`、`references/`）をそのまま保持して取り込みます。
2. **公開 GitHub リポジトリからのインポート**：リポジトリ URL、ブランチ／タグ（`ref`）、サブディレクトリを指定して検証し、不変スナップショットを取得します。
3. **Markdown ファイルのインポート**：単一ファイルの軽量な `SKILL.md` SOP に最適です。
4. **インラインエディタ**：ブラウザ上で直接記述・反復編集します。

## 2. 公式 MCP プラグイン 12 種とカスタム拡張

**リソース > プラグイン**では、標準搭載の公式プラグインが認証不要グループとアカウント連携グループに整理されています。

| グループ | 公式プラグイン | 主な連携用途 |
| :--- | :--- | :--- |
| **認証不要（2）** | `A-Share Quick Quote`、`Exa Public Web Search` | API キー不要ですぐ利用可能。能力パッケージへ追加して権限範囲を設定するだけで稼働 |
| **オフィス・コラボレーション（3）** | `Feishu Docs`、`DingTalk To-Do`、`Tencent Meeting Transcripts` | ドキュメント・Wiki の読み書き、会議文字起こしの取得、プラットフォーム横断のタスク同期 |
| **ビジネス・エンジニアリング（4）** | `Fxiaoke CRM`（紛享銷客 CRM）、`GitHub`、`WeChat Official Account`、`Amap`（高徳地図） | 商談・顧客管理、PR / Issue ワークフロー、WeChat 下書きボックス管理、訪問ルート計画 |
| **データ・検索（3）** | `10jqka A-Share Market Data`、`Zhipu Web Search`、`Tavily Web Search` | 詳細な市況データ照会および複数エンジンによるリアルタイム Web 事実検証 |

> [!TIP]
> **プラットフォーム標準のマルチモーダル機能（KIKO Cloud オプション）**：上記の Skill および MCP プラグインに加えて、KIKO Cloud には**公式テキスト画像生成**と**公式テキスト動画生成**機能が組み込まれています。長時間実行やクレジット消費の大きいマルチモーダルジョブでは、一括生成の前にストーリーボードと想定クレジット消費量を提示して人の確認を求めるよう役割指示へ設定してください。

### リモート HTTPS MCP サーバーの認証モード

| 認証モード | 適した利用シーン |
| :--- | :--- |
| `none` | 認証不要の公開読み取り専用エンドポイント、または統制された社内エンドポイント |
| `api_key` / `bearer` | ワークスペース共有接続または AI 社員専用アカウントに対応。認証情報は保存時に暗号化され、実行時に `backend` が注入 |
| `oauth`（OAuth 2.0） | AI 社員の詳細画面から直接ブラウザ OAuth 認可を行い、トークンを自動更新（例：GitHub） |

## 3. AI 社員へのリソース割り当て手順

1. 対象 AI 社員の**能力パッケージと認可**タブを開き、能力パッケージを作成または編集します（能力パッケージを介さずに個別ツールを直接割り当てることはできません）。
2. 必要な Skill（自動的に最新バージョンへ固定）および MCP プラグインを選択し、必要な**最小限のツールサブセット**のみにチェックを入れます。
3. **DM**、**グループチャット**、**トリガー**の各コンテキストごとに許可リストと拒否リストを個別に設定します（**拒否が優先されます**）。
4. 保存すると新しい会話およびタスクへ即座に反映されます。プラグインアカウントを失効させるとそれを参照するすべての能力パッケージに影響しますが、管理者による能力パッケージ自体の編集や無効化は引き続き可能です。
