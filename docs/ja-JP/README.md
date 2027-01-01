<h1 align="center">
  <a href="https://www.kikoteam.com/?lang=ja"><img src="../../web/public/brand/mark.svg" alt="KIKO" height="40" valign="middle" /></a>&nbsp; KIKO · KIKONOW
</h1>

<p align="center">
  オープンソースでセルフホスト可能なエンタープライズ向け AI 社員プラットフォーム。クラウドサンドボックスの Harness 実行、長時間タスクの自律的な推進、ERP・CRM・ビジネスチャットとのワンクリック連携を実現します。
</p>

<p align="center">
  <a href="https://github.com/unrealm-ai/kikonow/stargazers"><img src="https://img.shields.io/github/stars/unrealm-ai/kikonow?style=flat&amp;label=%E2%98%85&amp;color=159F73" alt="GitHub Stars" /></a>
  <a href="https://github.com/unrealm-ai/kikonow/actions/workflows/images.yml"><img src="https://img.shields.io/github/actions/workflow/status/unrealm-ai/kikonow/images.yml?style=flat&amp;label=images&amp;logo=githubactions&amp;logoColor=white" alt="Container Images CI" /></a>
  <a href="../../LICENSE"><img src="https://img.shields.io/badge/license-Apache_2.0_with_Conditions-159F73?style=flat" alt="License: Apache 2.0 with Conditions" /></a>
  <a href="../../backend/go.mod"><img src="https://img.shields.io/badge/Go-1.27+-00ADD8?style=flat&amp;logo=go&amp;logoColor=white" alt="Go 1.27+" /></a>
  <a href="../../web/package.json"><img src="https://img.shields.io/badge/Vue-3.5-4FC08D?style=flat&amp;logo=vuedotjs&amp;logoColor=white" alt="Vue 3.5" /></a>
  <img src="https://img.shields.io/badge/macOS%20%7C%20Linux%20%7C%20Docker-24292F?style=flat" alt="Supported platforms: macOS, Linux, Docker" />
</p>

<p align="center">
  <a href="../../README.md">English</a> ·
  <a href="../zh-CN/README.md">简体中文</a> ·
  <a href="../zh-TW/README.md">繁體中文</a> ·
  <b>日本語</b> ·
  <a href="../ko-KR/README.md">한국어</a> ·
  <a href="../ar-SA/README.md">العربية</a> ·
  <a href="../vi-VN/README.md">Tiếng Việt</a>
</p>

<p align="center">
  <a href="https://www.kikoteam.com/?lang=ja">クラウド版を試す</a> ·
  <a href="#クイックスタート">クイックスタート</a> ·
  <a href="https://www.kikoteam.com/ja/templates/">テンプレート</a> ·
  <a href="https://www.kikoteam.com/ja/docs/">ドキュメント</a> ·
  <a href="../deployment.md">デプロイガイド</a> ·
  <a href="https://github.com/unrealm-ai/kikonow/issues">Issues</a>
</p>

<p align="center">
  <img src="../assets/readme/preview-carousel-en.webp" alt="KIKONOW 画面プレビュー：統合依頼ホーム、クラウドサンドボックスワークベンチ、長時間タスクの承認フロー、AI 社員広場、エンタープライズ MCP プラグイン、利用シーン別の権限パッケージ、複数ビジネスチャット連携" width="100%" />
</p>


## 主な機能

| 機能 | 概要 | ドキュメント |
| --- | --- | --- |
| **クラウド Harness サンドボックス** | エンタープライズ水準の Harness 分離環境で安全・信頼性を確保し、個人の業務用 PC なしでクラウド上にて 24 時間 365 日稼働 | [コアコンセプト](https://www.kikoteam.com/ja/docs/core-concepts/) · [実行モード](../../sandbox-runner/docs/execution-modes.md) |
| **複数の組み込み Harness** | Pi、Codex、Claude Code、AGY、WorkBuddy など主要な Harness エンジンをネイティブサポート | [組み込み Harness](../../agent-engine/docs/builtin-claude-code.md) · [Skills &amp; MCP](https://www.kikoteam.com/ja/docs/skills-and-mcp/) |
| **長時間タスクの自律的な推進** | タスクカードの引き継ぎとフォローアップにより、複数日・複数人・複数システムにまたがる業務を完了まで推進 | [Human-in-the-Loop](https://www.kikoteam.com/ja/docs/human-in-the-loop/) · [連携ガイド](../guides/channels-and-collaboration.md) |
| **複数のビジネスチャット連携** | Feishu（Lark）、DingTalk、WeCom などのエンタープライズ IM と常時接続で連携し、DM・グループ・複数グループ横断の協業に対応 | [IM チャネル](https://www.kikoteam.com/ja/docs/im-channels/) · [チャネルガイド](../guides/channels-and-collaboration.md) |
| **すぐに使える業種別ソリューション** | 事業運営、コンテンツ運用、営業フォロー、開発デリバリー、EC などの現場向けロールテンプレートを標準搭載 | [テンプレート](https://www.kikoteam.com/ja/templates/) · [機能設定ガイド](../guides/employees-and-capabilities.md) |
| **利用シーン別の権限管理とツール境界** | DM・グループチャット・トリガーごとに社員の能力パッケージと権限範囲を分離し、全工程の Trace リプレイに対応 | [セキュリティとガバナンス](https://www.kikoteam.com/ja/docs/security-governance/) · [SECURITY.md](../../SECURITY.md) |



## クイックスタート

### 方法 1：ローカル起動（macOS / Linux）

```bash
git clone https://github.com/unrealm-ai/kikonow.git
cd kikonow
./start.sh
```

### 方法 2：サーバーデプロイ

```bash
./start.sh --host
```

<details>
<summary>よく使う <code>./start.sh</code> コマンド、デプロイ詳細、GHCR イメージ一覧</summary>

| コマンド | 説明 |
| --- | --- |
| `./start.sh` / `./start.sh up` | 最新の検証済みリリースイメージを取得して起動 |
| `./start.sh --version v1.2.3` | 指定したリリースタグまたは完全な Git SHA に固定して起動 |
| `./start.sh --host` | サーバーモードで起動（手動で管理者登録、Podman サンドボックスを使用） |
| `./start.sh up --build` | 開発用にローカルソースからイメージをビルドして起動 |
| `./start.sh status` | 各コンテナの稼働状態とヘルスチェック結果を表示 |
| `./start.sh logs` | 終了コード、OOM 状態、再起動回数、エラー分類、サービスログを表示 |
| `./start.sh down` | コンテナを停止（データベースボリュームと `~/.kiko` データディレクトリは保持） |

**マルチアーキテクチャ GHCR イメージ（`linux/amd64` + `linux/arm64`）：**

| イメージ | 内容 |
| --- | --- |
| `ghcr.io/unrealm-ai/kikonow/backend` | Backend サービスおよび同梱された Web フロントエンド静的アセット |
| `ghcr.io/unrealm-ai/kikonow/event-hub` | Event Hub サービスおよび組み込み PostgreSQL マイグレーション |
| `ghcr.io/unrealm-ai/kikonow/agent-engine` | Agent Engine、Pi / Codex / Claude Code ランタイム、管理対象 `kiko` CLI、rootless Podman、Sandbox Runner |
| `ghcr.io/unrealm-ai/kikonow/sandbox` | Podman モード用の独立 Sandbox Runner および builtin-mcp イメージ |
| `ghcr.io/unrealm-ai/kikonow/xhs-runtime` | オプションの Xiaohongshu ランタイムイメージ（オンデマンド起動） |

リリースタグと公開仕様の詳細は [docs/spec/tagged-multiarch-release.md](../spec/tagged-multiarch-release.md) を参照してください。

</details>

---

## システムアーキテクチャ
![KIKONOW システムアーキテクチャ図](../architecture/assets/architecture-en.png)

> 詳細な設計ドキュメント：[アーキテクチャ概要](../architecture/README.md) · [ドメインモデル](../architecture/domain-model.md) · [会話ライフサイクル](../architecture/conversation-lifecycle.md) · [機能ステータスとロードマップ](../README.md#功能状态)

---

## コミュニティとサポート

- **リンク**：[kikoteam.com](https://www.kikoteam.com/?lang=ja) · [オンラインドキュメント](https://www.kikoteam.com/ja/docs/) · [ブログ](https://www.kikoteam.com/ja/blog/) · [リポジトリドキュメント一覧](../README.md) · [Angel エンタープライズ共創プログラム](https://www.kikoteam.com/ja/angel/)
- **フィードバック**：バグ報告や機能要望は **[GitHub Issues](https://github.com/unrealm-ai/kikonow/issues)** からお寄せください。
- **ユーザーグループ**：WeChat または WeCom で以下の QR コードを読み取り、**KIKONOW 公式ユーザーグループ 1** に参加できます（セルフホスト環境では **プラットフォーム管理 → サイト設定** から QR コードと連絡先をカスタマイズ可能です）。

<details>
<summary>KIKONOW 公式ユーザーグループ QR コードを表示</summary>

<p align="center">
  <img src="../../web/public/brand/community-group-qr.jpg" alt="KIKONOW 公式ユーザーグループ 1（WeChat または WeCom でスキャン）" width="260" />
</p>

</details>

<a href="https://github.com/unrealm-ai/kikonow/graphs/contributors">
  <img src="https://contrib.rocks/image?repo=unrealm-ai/kikonow" alt="KIKONOW コントリビューター" />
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

## ライセンス

本プロジェクトは **[KIKO Open Source License（商用追加条件付き Apache License 2.0）](../../LICENSE)** の下で公開されています。個人の学習・研究、企業内部でのセルフホスト運用、および単一顧客の社内利用を目的としたプライベートデプロイは無償で許可されます。書面による許諾なく、本プロジェクトまたはその派生物をマルチテナント SaaS / マネージドクラウドサービスとして商用提供すること、ならびに `KIKO`（`KIKONOW`）のブランド表記や著作権表示を削除・改変することは禁止されています。サードパーティ帰属表記は [NOTICE](../../NOTICE) をご覧ください。
