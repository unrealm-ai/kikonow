---
title: "AI 社員マーケットプレイスと公式テンプレート"
seoTitle: "AI 社員マーケットプレイス：公式ロールテンプレートとカスタム仕様"
description: "KIKO（KIKONOW、kikoteam.com）の AI 社員マーケットプレイスが提供する公式厳選テンプレート（オープンソース標準の 7 職種＋クラウド版 EC 向け 4 職種）、カテゴリ・業種フィルタ、および 12 項目のカスタムテンプレート仕様を解説します。"
directAnswer: "KIKO（KIKONOW、kikoteam.com）の AI 社員マーケットプレイスでは、公式テンプレートとワークスペーステンプレートの両方を利用できます。オープンソースリポジトリには 7 つの主要ロールテンプレートが標準搭載されており、KIKO Cloud ではさらに 4 つの EC 専門テンプレート（EC デザイナー、EC 運用エンジニア、EC グロースエンジニア、EC カスタマーサポート担当）を加えた計 11 種の公式厳選テンプレートを 3 ステップウィザードで即座に立ち上げられます。"
category: marketplace
order: 1
updatedAt: "2026-12-11"
publishedAt: "2026-12-06"
translationKey: employee-market
tags: ["AI 社員マーケットプレイス", "ロールテンプレート", "EC 向け AI 社員", "テンプレート仕様"]
keywords: ["AI 社員テンプレート", "デジタル社員ロール", "AI ビジネスデータアナリスト", "AI 開発デリバリーアシスタント", "EC AI 社員"]
related:
  - /ja/docs/quickstart/
  - /ja/docs/skills-and-mcp/
  - /ja/blog/ai-employee-workflow-cases/
faq:
  - q: "オープンソースのセルフホスト版が 7 テンプレートなのに対し、KIKO Cloud が 11 テンプレートなのはなぜですか？"
    a: "オープンソース版の template-catalog では、業種横断で使える 7 つの基盤テンプレートがデフォルトでシードされます。マネージド版の kikoteam.com マーケットプレイスでは業種特化型のロールテンプレートを継続的に拡充しており、2026 年 12 月には 4 つの公式 EC テンプレートを追加して計 11 種類となりました。"
  - q: "テンプレートから AI 社員を作成した後に、指示内容やツールをカスタマイズできますか？"
    a: "はい。作成時にプリセットの能力パッケージ（CapabilityPackage）が読み取り専用でプレビューされ、新しい AI 社員へクリーンに複製されます。作成後はテンプレートから完全に切り離されるため、ワークスペースのオーナーおよび管理者はいつでも役割指示の編集、モデルの差し替え、能力パッケージの追加・削除、IM チャネルの紐づけを行えます。"
  - q: "うまく調整できた AI 社員を他のワークスペースメンバーと共有するにはどうすればよいですか？"
    a: "AI 社員マーケットプレイス > ワークスペーステンプレート を開き、実績のある AI 社員を {{parameter}} プレースホルダー付きの標準テンプレートとしてパッケージ化できます。テンプレートの複製には外部アカウントのプライベート認証情報やチャネル ID マッピングは一切含まれないため、安全に再利用できます。"
---

**AI 社員マーケットプレイス**は、**KIKO（KIKONOW、`kikoteam.com`）**へサインインした直後に表示されるデフォルトのホーム画面です。実績のある業務 SOP をワンクリックで再利用可能なテンプレートとして提供するため、チームがゼロからプロンプトを書き起こしツールを接続する手間を省けます。

テンプレートは 2 階層の**業種・専門領域**分類（主要 6 業種：`E-Commerce`、`Software Dev`、`Content & Marketing`、`Enterprise Services`、`Finance & Research`、`General Office`、および拡張 3 業種：`Manufacturing`、`Healthcare`、`Education`。例：`E-Commerce - Visual Design`、`E-Commerce - Operations`、`Software Dev - Full-Stack Engineer`）と、3 つの軸（`Capabilities`、`Collaboration`、`Tools & Readiness`）からなる**統制された多次元タグライブラリ**（公開時に最低 2 軸以上にわたり 1 テンプレートあたり 2〜5 タグを付与。同軸内は OR、異軸間は AND で絞り込み）で整理されています。

## 1. 主要公式テンプレート 7 種（クラウド版・オープンソース版共通）

| 役割名 | 業種 - 領域 | 主な担当業務 | 主な成果物 | 代表的なプリセット能力 |
| :--- | :--- | :--- | :--- | :--- |
| **ビジネスデータアナリスト** | E-Commerce - Growth & Analytics | Excel 統合、数式検証、入金照合、編集可能な経営ブリーフィング作成 | SKU 別内訳、KPI サマリー、朝会向け要点メモ | `Excel Merge & Formula Check`（`minimax-xlsx`）、`Ledger Reconciliation`（`reconciliation`） |
| **マーケットブリーフィングアナリスト** | Finance & Research - Market Briefings | 最新営業日のリアルタイムデータから A 株指数・ウォッチ銘柄の市況ブリーフを作成 | 取引日・タイムスタンプ・出典付き市況レポート | `A-Share Market Close Brief`（`market-close`）、`A-Share Quick Quote`、`10jqka A-Share Market Data` |
| **会議フォローアップ担当** | General Office - Meeting & Collaboration | 議事録・ToDo から決定事項、期限、担当者を原文引用付きで抽出 | 決定事項ログ、アクションアイテム一覧表、担当者未定タスク一覧 | コアデリバリー能力パッケージ |
| **コンテンツ運用エディター** | Content & Marketing - Content Operations | 公開情報に基づく競合比較、WeChat / WeCom / メール向け下書き作成、ショート動画編集 | グループ告知文、WeChat 紹介記事、コピー案バリエーション、MP4 編集動画 | `Multi-Channel Content Draft`（`draft-content`）、`Competitive & Industry Brief`（`competitive-brief`）、`Video Editing & Assembly`（`video-editing`） |
| **顧客フォローアシスタント** | Enterprise Services - Sales & Follow-up | 顧客フォロー用ブリーフの作成、停滞案件の検知、訪問ルートの計画 | 顧客カード、メッセージ下書き、未確認チェック項目 | `Fxiaoke CRM`（紛享銷客 CRM）、`Amap`（高徳地図） |
| **ユーザーフィードバックアナリスト** | Software Dev - Product & Research | サポートログから頻出課題を統合し、解決済み事例を標準 FAQ へ変換 | エビデンス一覧表、クラスタリングされた要望テーマ、インタビューガイド | `User Feedback Synthesis`（`synthesize-research`）、`Support FAQ Authoring`（`kb-article`） |
| **開発デリバリーアシスタント** | Software Dev - Release & Delivery | Diff とテスト出力から PR レビュー、リスク一覧、週次リリース報告を生成 | 変更サマリー、テストカバレッジ表、引き継ぎチェックリスト | `GitHub PR Review`（`code-review`）、`GitHub`、`Weekly Status & Risk Report`（`status-report`） |

## 2. EC 向け公式テンプレート 4 種（KIKO Cloud 提供）

`2026-12-06` より、公式 `kikoteam.com` クラウドマーケットプレイスにリテール・EC 専門の 4 職種が追加されました。いずれも明示的な Human-in-the-Loop（人の確認待ち）承認境界が組み込まれています。

| ID | 役割名 | 業種 - 領域 | 主な担当業務と成果物 | 主な Human-in-the-Loop（HITL）境界 |
| :--- | :--- | :--- | :--- | :--- |
| `EC-01` | **EC デザイナー** | E-Commerce - Visual Design | 商品メイン画像・ライフスタイル画像の制作、レタッチ、モデル着せ替え、EC 向け MP4 ショート動画制作 | 一括画像生成（4 枚以上）や動画生成の前に、枚数・動画尺および想定クレジットの確認を必須化 |
| `EC-02` | **EC 運用エンジニア** | E-Commerce - Operations | 標準化された出品シート（Excel / CSV）作成およびストア全体のカタログ監査（リンク切れ、画像欠損、価格異常、禁止語句、重複 SKU）。リモート MCP 経由でのストア連携に対応 | **本番公開、価格変更、在庫一括更新、出品停止は人の承認が必須。デフォルトは下書き保存** |
| `EC-03` | **EC グロースエンジニア** | E-Commerce - Growth & Analytics | 競合比較マトリクス、売れ筋 SKU スコアカード、GMV・コンバージョンファネル・ROI 再計算ワークブック（Excel）、振り返り用 PPT 資料 | 価格調整、広告予算配分の変更、新商品投入の意思決定は運用責任者の承認が必要 |
| `EC-04` | **EC カスタマーサポート担当** | E-Commerce - Customer Support | 購入前問い合わせの回答下書き、問い合わせチケットの並列トリアージ表、一次沈静化返信、複雑案件の担当者エスカレーション、FAQ 整備。ネイティブ IM およびリモートチケット管理 MCP に対応 | **返金、再発送、補償金支払い、住所・注文内容の変更、ポリシー外の約束は人の承認が必須** |

> [!TIP]
> `EC-02`（EC 運用エンジニア）と `EC-04`（EC カスタマーサポート担当）は、標準化されたスプレッドシート、下書き、ナレッジベースを使って L1 レベルですぐに稼働します。Shopify、Youzan、Douyin Shop などの特定ストアフロントや独自 OMS・チケット管理システムと直接連携したい場合は、**リソース > プラグイン**からリモート HTTPS MCP サーバーを接続してください。

## 3. 3 ステップウィザードとカスタムテンプレート仕様

どのテンプレートからでも、**役割設定（名前・ミッション・パラメータ） > モデルと連携 > 作成確認**の 3 ステップで AI 社員を作成できます。

**ワークスペーステンプレート**で再利用可能なテンプレートを作成する際、標準テンプレートは **12 の構造化フィールド**を定義します。

1. 役割名
2. 役割サマリー
3. 主業種
4. 専門領域（サブカテゴリ）
5. 多次元タグ（公開時に最低 2 軸以上にわたり 2〜5 タグ）
6. 対象ユーザー・チーム
7. 主な成果物
8. 役割指示（`{{parameter}}` テンプレート変数に対応）
9. 役割パラメータ
10. プリセット能力（能力パッケージ）
11. モデルおよび連携要件
12. サンプルプロンプトと成果物（任意）

> [!IMPORTANT]
> **テンプレートに機密認証情報は一切含まれません**：ワークスペーステンプレートおよび公式テンプレートが保存するのは能力パッケージの構造とツール権限範囲の宣言のみであり、元の AI 社員の外部アカウントトークンや IM グループ許可リストは一切保存されません。テンプレート複製後、対象ワークスペースの管理者が認証情報の認可とグループ選択を完了します。
