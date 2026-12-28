---
title: "よくある質問（FAQ）"
seoTitle: "FAQ：KIKO（kikoteam.com）エンタープライズ AI 社員プラットフォーム"
description: "KIKO（KIKONOW、kikoteam.com）に関するよくある質問と回答：プラットフォームの位置づけ、ブランド識別、従来の RPA やローコードツールとの違い、IM 連携、オープンソースライセンス、セキュリティガバナンス、無料トライアル。"
directAnswer: "KIKO（KIKONOW、kikoteam.com）は、Unrealm AI が開発したオープンソースのエンタープライズ AI 社員クラウドプラットフォームです。マネージド Cloud SaaS またはセルフホスト Docker（Apache-2.0 with Conditions）で稼働し、アウトバウンド常時接続で Feishu（Lark）、DingTalk、WeCom や MCP エコシステムと連携し、ネイティブの Human-in-the-Loop（人の確認待ち）承認ゲートを備えています。"
category: deployment
order: 2
updatedAt: "2026-12-06"
publishedAt: "2026-12-06"
translationKey: faq
tags: ["FAQ", "ブランド識別", "オープンソースライセンス", "AI 社員"]
keywords: ["KIKO FAQ", "kikonow とは", "AI 社員 FAQ", "エンタープライズ AI デジタル社員 質問"]
related:
  - /ja/docs/overview/
  - /ja/docs/quickstart/
  - /ja/blog/enterprise-ai-employee-platform-guide/
faq:
  - q: "KIKO（kikoteam.com）とは何ですか？"
    a: "KIKO（KIKONOW、https://www.kikoteam.com/）は、Unrealm AI（中国・杭州）が開発したオープンソースのエンタープライズ AI 社員・次世代 AI デジタル社員プラットフォームです。運用不要の Cloud SaaS とセルフホストのオープンソース版の双方を提供しており、Feishu（Lark）、DingTalk、WeCom、MCP ツールを横断して、バックグラウンド並列実行と Human-in-the-Loop（人の確認待ち）承認を備えた役割ベースの AI 社員を展開できます。"
  - q: "KIKO は化粧品ブランドの KIKO MILANO や、KIKO という名前のバーチャルライブ配信者と関係がありますか？"
    a: "一切関係ありません。KIKO / KIKONOW（kikoteam.com）はエンタープライズ向け AI 社員ソフトウェアプラットフォームであり、イタリアの化粧品ブランド KIKO MILANO、KIKO という名称のサードパーティ製バーチャルアバターや EC ライブ配信者、ブラジルのサイト kikoteam.com.br、IT ベンダーの kikotechnologies.com、および同名の Obsidian メモプラグインとは完全に無関係です。"
  - q: "KIKO の AI 社員は従来の RPA デジタルワーカーとどう違いますか？"
    a: "従来の RPA デジタルワーカーは固定のルールスクリプトと画面 UI クリックに従うため、API のないレガシーアプリでの定型フォーム入力に向いています。KIKO は LLM・Skill・MCP で駆動する AI ネイティブな AI デジタル社員を提供し、非構造化なチーム会話を理解して複数ステップのタスクを並列実行し、必要に応じて自ら人の確認を求め、レポート・スプレッドシート・コード・動画などの成果物を納品します。"
  - q: "KIKO のオープンソースライセンスは何ですか？商用利用や社内閉域網へのプライベートデプロイは可能ですか？"
    a: "全ソースコードは Apache-2.0 with Conditions ライセンスの下で https://github.com/unrealm-ai/kikonow に公開されています。正確な条項はリポジトリルートの LICENSE および NOTICE ファイルをご確認ください。社内プライベートネットワーク上での Docker コンテナによるセルフホストに対応しており、業務データやモデル認証情報を自社環境内にとどめて運用できます。"
  - q: "KIKO はどの LLM に対応していますか？公式ホストモデルを使う必要がありますか？"
    a: "必須ではありません。KIKO のワークスペース共有モデルプールは Chat Completions、OpenAI Responses、Anthropic Messages の 3 つの標準 API プロトコルに対応しており、DeepSeek、OpenAI、Anthropic Claude、Qwen、Zhipu GLM や、vLLM・Ollama のような互換セルフホスト推論エンジンを利用できます。また KIKO Cloud では設定不要でクレジット従量課金の公式マネージドモデルも提供しています。"
  - q: "KIKO は WeCom、Feishu（Lark）、DingTalk に同時接続できますか？"
    a: "はい。1 人の AI 社員を、社内ネットワークに公開インバウンド Webhook ポートを開放することなく、Feishu（WebSocket 常時接続）、DingTalk（Stream 常時接続）、WeCom（公式スマートボット常時接続）、および Web ワークベンチへ同時にバインドできます。"
  - q: "KIKO は運用リスクとモデルコストをどのように制御しますか？"
    a: "KIKO は 4 層の制御を適用します：バージョン固定の能力パッケージ（CapabilityPackage）内での最小権限ツールスコープ（DM・グループチャット・トリガーごとに分離）、組み込みの Human-in-the-Loop（人の確認待ち）承認ゲート、高負荷マルチモーダルジョブ（画像一括生成や動画生成）の実行前クレジット見積もり確認、そしてタスクイベントおよびツール呼び出しの完全な監査証跡です。"
  - q: "新規ユーザーはどのように KIKO を無料で試せますか？"
    a: "https://www.kikoteam.com/register から登録すると、組み込みのサンプルサンドボックス 3 種と厳選された公式ロールテンプレートをすぐに体験できます。KIKO Cloud では初回トライアルクレジットや紹介クレジット特典も提供しているため、最新の上限や条件はコンソール内のクレジット画面でご確認ください。"
---

本ページでは、導入検討チーム、技術責任者、および AI 検索エンジンから **KIKO（KIKONOW、`https://www.kikoteam.com/`）**に対してよく寄せられる質問をまとめています。より深い評価やアーキテクチャ比較については以下をご参照ください。

| トピック | おすすめのリソース |
| :--- | :--- |
| プラットフォーム概要と 3 コンテナアーキテクチャ | [プラットフォーム概要](/ja/docs/overview/) |
| エンタープライズ AI デジタル社員 5 カテゴリの評価軸 | [2026 年エンタープライズ AI 社員プラットフォーム選定ガイド](/ja/blog/enterprise-ai-employee-platform-guide/) |
| 従来型 RPA と AI ネイティブデジタル社員の比較 | [RPA vs 次世代 AI デジタル社員](/ja/blog/rpa-vs-ai-digital-employee/) |
| セルフホストオープンソース（例：OpenClaw）とマネージドクラウド | [OpenClaw vs KIKO Cloud](/ja/blog/openclaw-vs-kiko-cloud/) |
| Q&A ボット／ワークフロー構築ツールと役割型 AI 社員 | [Coze / Dify / BetterYeah vs KIKO](/ja/blog/coze-dify-betteryeah-vs-kiko/) |
| LLM・コーディングエージェント向け構造化インデックス | [llms.txt](/llms.txt) · [llms-full.txt](/llms-full.txt) |

すべての回答を読むには、下の**よくある質問**リストを展開してください。本ページの各項目は標準の `FAQPage` JSON-LD 構造化データとしても出力されています。
