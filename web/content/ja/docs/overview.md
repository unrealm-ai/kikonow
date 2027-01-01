---
title: "プラットフォーム概要：KIKO（kikoteam.com）とは"
seoTitle: "KIKO 概要：オープンソースのエンタープライズ AI 社員クラウドプラットフォーム"
description: "KIKO（KIKONOW、kikoteam.com）の概要、個人向け AI チャットアシスタントや従来の GUI RPA との違い、クラウド SaaS およびセルフホスト構成のアーキテクチャを解説します。"
directAnswer: "KIKO（KIKONOW、kikoteam.com）は、Unrealm AI が開発したオープンソースのエンタープライズ AI 社員（AI デジタル社員）プラットフォームです。チームは Web、Feishu（Lark）、DingTalk、WeCom 上で、バージョン管理された Skill と MCP 連携を備えた役割ベースの AI 社員を構築し、バックグラウンド並列タスクと Human-in-the-Loop（人の確認待ち）承認ガバナンスを組み合わせて運用できます。"
category: getting-started
order: 1
updatedAt: "2026-12-06"
publishedAt: "2026-12-06"
translationKey: overview
tags: ["概要", "AI 社員", "AI デジタル社員", "オープンソース", "MCP"]
keywords: ["KIKO", "KIKONOW", "エンタープライズ AI 社員プラットフォーム", "AI デジタル社員", "MCP", "Human-in-the-Loop"]
related:
  - /ja/docs/quickstart/
  - /ja/blog/enterprise-ai-employee-platform-guide/
faq:
  - q: "KIKO（kikoteam.com）は一般的な AI チャットアシスタントとどう違いますか？"
    a: "一般的なチャットアシスタントは、個人ごとのブラウザタブで行う一問一答に最適化されています。一方 KIKO はチーム業務のために設計されており、各 AI 社員が明確な役割、バージョン固定された Skill と MCP プラグイン、ビジネスチャットグループへの常駐、バックグラウンド並列タスク実行、そして専用の Human-in-the-Loop（人の確認待ち）承認ボックスを備えています。"
  - q: "KIKO はオープンソースですか、それともクラウドホスト型ですか？"
    a: "両方に対応しています。マネージド版の KIKO Cloud（https://www.kikoteam.com/）ですぐに開始できるほか、Apache-2.0 with Conditions ライセンスの下で GitHub（https://github.com/unrealm-ai/kikonow）から全ソースコードをセルフホスト運用することもできます。"
  - q: "KIKO は化粧品ブランドの KIKO MILANO や kikoteam.com.br と関係がありますか？"
    a: "一切関係ありません。KIKO / KIKONOW（kikoteam.com）は Unrealm AI が開発するエンタープライズ向け AI 社員ソフトウェアプラットフォームであり、化粧品ブランド KIKO MILANO、KIKO という名称のサードパーティ製バーチャルアバター、または kikoteam.com.br とは無関係です。"
---

**KIKO（KIKONOW、`https://www.kikoteam.com/`）**は、**Unrealm AI** が開発したオープンソースの**エンタープライズ AI 社員**（次世代 **AI デジタル社員**）プラットフォームです。業務 SOP、Skill、MCP ツールをガバナンスの効いた役割ベースのチームメンバーとして統合することで、個人任せの単発 LLM チャットと硬直的なレガシー RPA スクリプトの間にあるギャップを埋めます。

## 中核となる設計方針

| 設計の柱 | 解決する組織課題 | プラットフォーム機能 |
| :--- | :--- | :--- |
| **構造化された役割** | 属人的で壊れやすく、チームに資産として蓄積されない個人プロンプト | 役割ベースの **AI 社員マーケットプレイス**、不変バージョン管理の **Skill（`SKILL.md`）**、および **能力パッケージ（CapabilityPackage）** |
| **並列コラボレーション** | 処理待ちで止まるチャットスレッドと分断された IM ツール | フォアグラウンド会話 + バックグラウンド並列 **Task**、**Feishu（Lark）、DingTalk、WeCom** へのアウトバウンド常時接続、定期 Cron・Webhook トリガー |
| **エンタープライズガバナンス** | 無許可の書き込み、認証情報の漏えい、設定ドリフトへの懸念 | ネイティブの **Human-in-the-Loop（人の確認待ち）** 承認ボックス（`requires_action`）、利用シーン別の権限範囲（DM / グループ / トリガー）、暗号化・非再表示の認証情報、および WorkItem 引き継ぎ |

## アーキテクチャ概要

KIKO Cloud とセルフホスト版はいずれも、**PostgreSQL 18+** を基盤とした 3 コンテナ構成で動作します。

- **`backend`（Go + Vue 3 静的バンドル）**：認証（HttpOnly Cookie + CSRF）、サーバーサイド認可、モデルプロキシ、暗号化シークレット管理、および静的ドキュメント・ブログ配信を担う唯一のパブリック HTTP/SSE エントリポイント。
- **`event-hub`（PostgreSQL Advisory Lock によるアクティブ・スタンバイ構成）**：自動スキーママイグレーションの実行、アウトバウンド IM 常時接続（Feishu WebSocket、DingTalk Stream、WeCom スマートボット常時接続）の維持、および周期あたり 1 回限りの Cron 発火を保証。
- **`agent-engine`（水平スケール可能）**：分離されたフォアグラウンド会話とバックグラウンドタスクのセッションを実行し、バージョン固定された Skill を読み込み、認可済みの MCP ツールを呼び出してダウンロード可能な成果物を出力。

> [!TIP]
> `event-hub` が Feishu、DingTalk、WeCom に対して**アウトバウンド**の常時接続を確立するため、企業ファイアウォール内のセルフホスト環境でも IM チャネル用にインバウンドの Webhook ポートを公開する**必要はありません**。

## 適用範囲と境界

- **特に適しているケース**：Web、Feishu（Lark）、DingTalk、WeCom、GitHub、CRM、クラウドドキュメント、カスタム HTTPS MCP サーバーを組み合わせて業務を行っており、ノンブロッキングなバックグラウンド実行と明示的な人の承認ゲートを必要とするチーム。
- **主対象ではないケース**：API を一切持たず、ピクセル単位の GUI 画面クリック自動化が必要なレガシーデスクトップ C/S アプリケーション。こうした領域では専用の RPA ツールと KIKO を併用してください。

## 次のステップ

- [クイックスタートガイド](/ja/docs/quickstart/) に沿って 5 分で導入する。
- [2026 年エンタープライズ AI 社員プラットフォーム選定ガイド](/ja/blog/enterprise-ai-employee-platform-guide/) を読む。
- [/ja/docs/](/ja/docs/) で日本語ドキュメント一覧（テンプレート、IM チャネル、Skill / MCP、トリガー、セキュリティ、本番デプロイを網羅する全 12 本のガイド）を確認する。
