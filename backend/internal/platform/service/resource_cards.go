package service

import "strings"

// ResourceCard is release-owned display copy. It is independent of immutable skill and plugin versions.
type ResourceCard struct {
	Category     string `json:"category"`
	SummaryZH    string `json:"summary_zh"`
	SummaryEN    string `json:"summary_en"`
	SummaryJA    string `json:"summary_ja,omitempty"`
	Highlights   string `json:"highlights"`
	HighlightsEN string `json:"highlights_en,omitempty"`
	HighlightsJA string `json:"highlights_ja,omitempty"`
}

var cardCopy = map[string]map[string]*ResourceCard{
	"skill": {
		"tavily-search": {
			Category:     "research",
			SummaryZH:    "用已授权的 Tavily 工具查找近期资讯、核对原文，并在回答中引用来源。",
			SummaryEN:    "Use the connected Tavily tools to find recent news, check original pages, and cite sources.",
			SummaryJA:    "接続済みの Tavily ツールで最新情報を検索し、原文を確認して出典付きで回答します。",
			Highlights:   "时效检索、原文核实、来源引用",
			HighlightsEN: "Live web search, source verification, citations",
			HighlightsJA: "最新検索・原文確認・出典引用",
		},
		"status-report": {
			Category:     "office",
			SummaryZH:    "从进展、阻塞和待办中提炼本周变化，标出需要决策的风险。",
			SummaryEN:    "Turn project updates, blockers, and next steps into a weekly report with risks that need a decision.",
			SummaryJA:    "進捗・ブロッカー・ToDo から今週の変化を抽出し、意思決定が必要なリスクを明示します。",
			Highlights:   "项目周报、风险清单",
			HighlightsEN: "Weekly status reports, risk logs",
			HighlightsJA: "週次進捗レポート・リスク一覧",
		},
		"market-close": {
			Category:     "market",
			SummaryZH:    "将带时间戳的行情整理为收盘简报，标明交易日、数据来源与缺失项。",
			SummaryEN:    "Turn timestamped quotes into a market-close brief that identifies the trading date, sources, and missing data.",
			SummaryJA:    "タイムスタンプ付きの市況データを大引けブリーフに整理し、取引日・出典・欠損項目を明記します。",
			Highlights:   "收盘简报",
			HighlightsEN: "Market-close briefs",
			HighlightsJA: "大引け市況ブリーフ",
		},
		"code-review": {
			Category:     "dev",
			SummaryZH:    "阅读代码差异，按影响程度整理问题、证据与修改建议。",
			SummaryEN:    "Review code changes and organize findings, evidence, and suggested fixes by impact.",
			SummaryJA:    "コード差分を読み解き、影響度順に課題・根拠・修正案を整理します。",
			Highlights:   "PR 评审意见",
			HighlightsEN: "PR review findings",
			HighlightsJA: "PR レビュー指摘",
		},
		"minimax-xlsx": {
			Category:     "market",
			SummaryZH:    "合并工作表，核验公式和关键数值，整理需要复核的单元格。",
			SummaryEN:    "Merge worksheets, validate formulas and key values, and flag cells for review.",
			SummaryJA:    "ワークシートを統合し、数式や主要数値を検証して確認が必要なセルを抽出します。",
			Highlights:   "合并工作簿、校验清单",
			HighlightsEN: "Merged workbooks, audit checklists",
			HighlightsJA: "統合ブック・検証チェックリスト",
		},
		"synthesize-research": {
			Category:     "research",
			SummaryZH:    "按主题归纳反馈，保留代表性原话和需要跟进的问题。",
			SummaryEN:    "Group feedback by theme, keeping representative quotes and questions for follow-up.",
			SummaryJA:    "フィードバックをテーマ別に整理し、代表的な原文と追跡すべき論点を残します。",
			Highlights:   "反馈主题摘要",
			HighlightsEN: "Feedback theme summaries",
			HighlightsJA: "フィードバック要約",
		},
		"pptx-generator": {
			Category:     "editor",
			SummaryZH:    "将材料组织成面向汇报对象的演示文稿，突出结论及依据。",
			SummaryEN:    "Turn source material into a presentation tailored to its audience, highlighting conclusions and evidence.",
			SummaryJA:    "報告先に合わせて資料をプレゼンテーション化し、結論と根拠を明確に構成します。",
			Highlights:   "汇报演示文稿",
			HighlightsEN: "Executive slide decks",
			HighlightsJA: "報告用スライド資料",
		},
		"reconciliation": {
			Category:     "market",
			SummaryZH:    "逐项比对账表，定位差额和未匹配记录。",
			SummaryEN:    "Compare financial records and locate discrepancies and unmatched entries.",
			SummaryJA:    "帳票を項目ごとに突合し、差額や未一致レコードを特定します。",
			Highlights:   "对账差异表",
			HighlightsEN: "Reconciliation variance sheets",
			HighlightsJA: "突合差異一覧",
		},
		"kb-article": {
			Category:     "sales",
			SummaryZH:    "将重复咨询和已确认答复整理为可复用的知识条目。",
			SummaryEN:    "Turn recurring questions and verified answers into reusable support articles.",
			SummaryJA:    "繰り返される問い合わせと確定済み回答を再利用可能なナレッジ記事に整理します。",
			Highlights:   "FAQ 条目",
			HighlightsEN: "FAQ knowledge articles",
			HighlightsJA: "FAQ ナレッジ記事",
		},
		"competitive-brief": {
			Category:     "research",
			SummaryZH:    "比较竞品变化和行业动态，整理可追溯的结论。",
			SummaryEN:    "Compare competitor changes and industry developments in a source-backed brief.",
			SummaryJA:    "競合の変化や業界動向を比較し、出典をたどれるブリーフにまとめます。",
			Highlights:   "行业简报",
			HighlightsEN: "Competitive & industry briefs",
			HighlightsJA: "競合・業界ブリーフ",
		},
		"draft-content": {
			Category:     "editor",
			SummaryZH:    "根据受众和渠道调整同一主题的写法，生成可编辑初稿。",
			SummaryEN:    "Adapt a topic for different audiences and channels in editable drafts.",
			SummaryJA:    "同じテーマをターゲット層と配信チャネルに合わせて書き分け、編集可能な初稿を作成します。",
			Highlights:   "多渠道文案",
			HighlightsEN: "Multi-channel copy drafts",
			HighlightsJA: "マルチチャネル文案",
		},
		"video-editing": {
			Category:     "editor",
			SummaryZH:    "剪辑视频片段，将图片和音频合成为可下载的 MP4。",
			SummaryEN:    "Trim video clips and combine them with stills and audio into a downloadable MP4.",
			SummaryJA:    "動画クリップをカット編集し、画像や音声と組み合わせてダウンロード可能な MP4 を生成します。",
			Highlights:   "视频剪辑、素材合成、配乐",
			HighlightsEN: "Clip trimming, asset assembly, audio mixing",
			HighlightsJA: "動画カット・素材合成・音声ミックス",
		},
	},
	"plugin": {
		"tavily": {
			Category:     "research",
			SummaryZH:    "使用 Tavily API Key 搜索网页、提取正文和检索站点内容。",
			SummaryEN:    "Use a Tavily API key to search the web, extract pages, and explore websites.",
			SummaryJA:    "Tavily API Key を使って Web 検索、本文抽出、サイト内探索を行います。",
			Highlights:   "网页搜索、正文提取、站点地图与抓取",
			HighlightsEN: "Web search, content extraction, sitemaps & crawling",
			HighlightsJA: "Web検索・本文抽出・サイト巡回",
		},
		"stock": {
			Category:     "market",
			SummaryZH:    "查询上证、深证、创业板指数和个股快照，附报价时间。",
			SummaryEN:    "Look up the three major mainland China stock indices and individual stock quotes with timestamps.",
			SummaryJA:    "中国本土の主要3指数（上海・深セン・創業板）と個別銘柄スナップショットを時刻付きで照会します。",
			Highlights:   "三大指数、个股行情快照",
			HighlightsEN: "Major indices, stock quote snapshots",
			HighlightsJA: "主要3指数・個別銘柄スナップショット",
		},
		"github": {
			Category:     "dev",
			SummaryZH:    "使用个人访问令牌（PAT）或 GitHub 网页授权。查询 PR、Issue 和提交；有写权限时可建 Issue、评论、创建分支与 PR、推送工作分支。",
			SummaryEN:    "Connect with a personal access token (PAT) or GitHub OAuth to read pull requests, issues, and commits in authorized repositories. With write permission, create issues, add comments, create branches, open pull requests, and push to work branches.",
			SummaryJA:    "個人アクセストークン（PAT）または GitHub OAuth で連携し、許可済みリポジトリの PR・Issue・コミットを参照します。書き込み権限があれば Issue 作成、コメント、ブランチ・PR 作成、作業ブランチへのプッシュが可能です。",
			Highlights:   "PR 与 Issue 查询、建单、评论、创建 PR",
			HighlightsEN: "PR & issue lookup, issue creation, comments, opening PRs",
			HighlightsJA: "PR・Issue照会、起票、コメント、PR作成",
		},
		"feishu": {
			Category:     "office",
			SummaryZH:    "读取飞书云文档；有写权限时可创建新版文档、追加和编辑指定纯文本块。",
			SummaryEN:    "Read Feishu Docs. With write permission, create Docx documents and append or edit plain-text blocks.",
			SummaryJA:    "Feishu Docs を読み取ります。書き込み権限があれば Docx 作成や指定プレーンテキストブロックの追記・編集が可能です。",
			Highlights:   "文档读取、创建、编辑正文",
			HighlightsEN: "Read, create & edit documents",
			HighlightsJA: "ドキュメント閲覧・作成・本文編集",
		},
		"feishu-workbooks": {
			Category:     "office",
			SummaryZH:    "读取和创建已授权电子表格和多维表格，写入明确的单元格区域或记录。",
			SummaryEN:    "With permission, read and create spreadsheets and Bases; edit explicit cell ranges or records.",
			SummaryJA:    "許可範囲内でスプレッドシートや Base を閲覧・作成し、指定セル範囲やレコードを編集します。",
			Highlights:   "表格读取、创建、单元格及记录编辑",
			HighlightsEN: "Workbook lookup, creation, cell & record edits",
			HighlightsJA: "シート照会・作成・セルおよびレコード編集",
		},
		"feishu-wiki": {
			Category:     "office",
			SummaryZH:    "浏览应用可见的知识空间和目录；有写权限时可建页面和改标题。",
			SummaryEN:    "Browse Wiki spaces and nodes. With write permission, create pages and edit titles.",
			SummaryJA:    "アプリから参照可能な Wiki スペースと階層を閲覧します。書き込み権限があればページ作成やタイトル変更が可能です。",
			Highlights:   "知识库浏览、建页、改标题",
			HighlightsEN: "Wiki browsing, page creation, title edits",
			HighlightsJA: "Wiki閲覧・ページ作成・タイトル編集",
		},
		"feishu-minutes": {
			Category:     "office",
			SummaryZH:    "读取指定妙记的资料和转写。",
			SummaryEN:    "Read metadata and a transcript for an authorized Minutes recording.",
			SummaryJA:    "許可された Feishu Minutes 録画のメタデータと文字起こしを読み取ります。",
			Highlights:   "飞书妙记只读",
			HighlightsEN: "Feishu Minutes (read-only)",
			HighlightsJA: "Feishu Minutes（読み取り専用）",
		},
		"feishu-meetings": {
			Category:     "office",
			SummaryZH:    "读取应用权限范围内的指定会议。",
			SummaryEN:    "Read a specified meeting within the app’s permissions.",
			SummaryJA:    "アプリの権限範囲内で指定した会議情報を読み取ります。",
			Highlights:   "飞书会议只读",
			HighlightsEN: "Feishu Meetings (read-only)",
			HighlightsJA: "Feishu 会議（読み取り専用）",
		},
		"feishu-tasks": {
			Category:     "office",
			SummaryZH:    "查看、创建和编辑应用获准的待办，不分派成员或添加提醒。",
			SummaryEN:    "Read, create and edit authorized to-dos without assignment or reminders.",
			SummaryJA:    "許可されたタスクの閲覧・作成・編集を行います（担当割り当てやリマインダー設定は対象外）。",
			Highlights:   "待办列表、创建、编辑",
			HighlightsEN: "List, create & edit to-dos",
			HighlightsJA: "タスク一覧・作成・編集",
		},
		"feishu-approvals": {
			Category:     "office",
			SummaryZH:    "按单号只读查询审批状态，不返回表单和附件。",
			SummaryEN:    "Read approval status by instance code without form data or attachments.",
			SummaryJA:    "申請番号から承認ステータスのみを読み取り専用で照会します（フォーム内容・添付は返却しません）。",
			Highlights:   "飞书审批只读",
			HighlightsEN: "Feishu Approvals (read-only)",
			HighlightsJA: "Feishu 承認（読み取り専用）",
		},
		"feishu-calendar": {
			Category:     "office",
			SummaryZH:    "查看日历和日程；有写权限时可创建和编辑日程，不添加参与人或发送通知。",
			SummaryEN:    "Browse calendars and events. Create and edit authorized events without adding attendees or sending updates.",
			SummaryJA:    "カレンダーと予定を参照します。書き込み権限があれば参加者追加や通知送信なしで予定を作成・編集できます。",
			Highlights:   "日历查询、日程创建与编辑",
			HighlightsEN: "Calendar lookup, event creation & edits",
			HighlightsJA: "カレンダー照会・予定作成・編集",
		},
		"wecom-docs": {
			Category:     "office",
			SummaryZH:    "读取授权文档，并从已有素材新建、追加正文或改名。",
			SummaryEN:    "Read authorized documents, import new documents from existing media, append text or rename.",
			SummaryJA:    "許可されたドキュメントを読み取り、既存素材からの新規取り込み・本文追記・名称変更を行います。",
			Highlights:   "企微文档",
			HighlightsEN: "WeCom Documents",
			HighlightsJA: "WeCom ドキュメント",
		},
		"wecom-workbooks": {
			Category:     "office",
			SummaryZH:    "查询在线表格与智能表格，新增子表、设置单元格、新建智能表格或写入记录。",
			SummaryEN:    "Read workbooks and smart sheets, add tabs, set cells, create smart sheets or write records.",
			SummaryJA:    "オンライン表・スマートシートを照会し、シート追加・セル設定・新規作成・レコード書き込みを行います。",
			Highlights:   "企微表格",
			HighlightsEN: "WeCom Workbooks",
			HighlightsJA: "WeCom ワークブック",
		},
		"wecom-smartpages": {
			Category:     "office",
			SummaryZH:    "读取、新建智能文档或修改页面名称，不等同于知识库。",
			SummaryEN:    "Read or create smart documents and rename pages. Not a knowledge-base connector.",
			SummaryJA:    "スマートドキュメントの閲覧・新規作成・ページ名変更を行います（ナレッジベース連携ではありません）。",
			Highlights:   "企微智能文档",
			HighlightsEN: "WeCom Smart Documents",
			HighlightsJA: "WeCom スマートドキュメント",
		},
		"wecom-meetings": {
			Category:     "office",
			SummaryZH:    "查询会议与获准纪要，或预约不邀请参会人的单次线上会议。",
			SummaryEN:    "Read meetings and authorized notes or schedule a single online meeting without guests.",
			SummaryJA:    "会議や許可済み議事録を照会し、参加者招待なしの単発オンライン会議を予約します。",
			Highlights:   "企微会议与纪要",
			HighlightsEN: "WeCom Meetings & Notes",
			HighlightsJA: "WeCom 会議・議事録",
		},
		"wecom-tasks": {
			Category:     "office",
			SummaryZH:    "查询、新建待办或修改标题与描述。",
			SummaryEN:    "Read or create to-dos and edit their titles and descriptions.",
			SummaryJA:    "ToDo の照会・新規作成およびタイトル・説明の編集を行います。",
			Highlights:   "企微待办",
			HighlightsEN: "WeCom To-dos",
			HighlightsJA: "WeCom ToDo",
		},
		"wecom-calendar": {
			Category:     "office",
			SummaryZH:    "查询日程，创建或编辑授权人无参会人的私人单次日程。",
			SummaryEN:    "Read calendar events and create or edit private, single events with no attendees.",
			SummaryJA:    "予定を照会し、参加者なしの個人向け単発予定を作成・編集します。",
			Highlights:   "企微日程",
			HighlightsEN: "WeCom Calendar",
			HighlightsJA: "WeCom カレンダー",
		},
		WechatDraftKey: {
			Category:     "office",
			SummaryZH:    "将图文保存到已绑定公众号的草稿箱，不发表、不群发。",
			SummaryEN:    "Save articles to the linked WeChat Official Account draft box without publishing or broadcasting.",
			SummaryJA:    "連携済みの WeChat 公式アカウントの下書き箱へ記事を保存します（公開・一斉配信は行いません）。",
			Highlights:   "图文草稿、封面和配图",
			HighlightsEN: "Article drafts, cover and inline images",
			HighlightsJA: "記事下書き・カバーおよび本文画像",
		},
		"hithink": {
			Category:     "market",
			SummaryZH:    "查询 A 股现价、历史走势和财务指标，供行情简报引用。",
			SummaryEN:    "Retrieve current A-share prices, historical quotes, and financial indicators for market reports.",
			SummaryJA:    "中国 A 株の現在値・過去推移・財務指標を取得し、市況レポート作成に引用します。",
			Highlights:   "行情快照、历史行情、财务指标",
			HighlightsEN: "Quote snapshots, price history, financial metrics",
			HighlightsJA: "市況スナップショット・過去推移・財務指標",
		},
		"tencent_meeting": {
			Category:     "office",
			SummaryZH:    "按会议查找录制、转写和智能纪要，回溯讨论内容。",
			SummaryEN:    "Find recordings, transcripts, and AI minutes for completed Tencent Meetings.",
			SummaryJA:    "完了した Tencent Meeting の録画・文字起こし・AI 議事録を検索して議論内容を確認します。",
			Highlights:   "会议记录、转写与纪要",
			HighlightsEN: "Meeting logs, transcripts & AI minutes",
			HighlightsJA: "会議記録・文字起こし・AI議事録",
		},
		"exa": {
			Category:     "research",
			SummaryZH:    "检索公开网页并返回来源，方便核对引用。",
			SummaryEN:    "Search public web pages and return source links for verification.",
			SummaryJA:    "公開 Web ページを検索し、検証可能な出典リンク付きで返却します。",
			Highlights:   "公开网页检索",
			HighlightsEN: "Public web search",
			HighlightsJA: "公開Web検索",
		},
		"zhipu": {
			Category:     "research",
			SummaryZH:    "检索公开网络资料，为待核实的问题寻找最新来源。",
			SummaryEN:    "Search the public web for current sources to check a claim.",
			SummaryJA:    "公開 Web 情報を検索し、事実確認のための最新ソースを収集します。",
			Highlights:   "联网搜索",
			HighlightsEN: "Online web search",
			HighlightsJA: "オンラインWeb検索",
		},
		"dingtalk": {
			Category:     "office",
			SummaryZH:    "使用钉钉授权账号开放的全部待办工具。",
			SummaryEN:    "Use all DingTalk To-dos tools exposed to the authorized account.",
			SummaryJA:    "認可済み DingTalk アカウントに公開されているすべての ToDo ツールを利用します。",
			Highlights:   "钉钉待办官方 MCP",
			HighlightsEN: "DingTalk To-dos MCP",
			HighlightsJA: "DingTalk ToDo 公式 MCP",
		},
		"dingtalk-docs": {
			Category:     "office",
			SummaryZH:    "使用钉钉授权账号开放的全部文档工具。",
			SummaryEN:    "Use all DingTalk Documents tools exposed to the authorized account.",
			SummaryJA:    "認可済み DingTalk アカウントに公開されているすべてのドキュメントツールを利用します。",
			Highlights:   "钉钉文档官方 MCP",
			HighlightsEN: "DingTalk Documents MCP",
			HighlightsJA: "DingTalk ドキュメント公式 MCP",
		},
		"dingtalk-sheets": {
			Category:     "office",
			SummaryZH:    "使用钉钉授权账号开放的全部表格工具。",
			SummaryEN:    "Use all DingTalk Sheets tools exposed to the authorized account.",
			SummaryJA:    "認可済み DingTalk アカウントに公開されているすべてのスプレッドシートツールを利用します。",
			Highlights:   "钉钉表格官方 MCP",
			HighlightsEN: "DingTalk Sheets MCP",
			HighlightsJA: "DingTalk シート公式 MCP",
		},
		"dingtalk-aitable": {
			Category:     "office",
			SummaryZH:    "使用钉钉授权账号开放的全部AI 表格工具。",
			SummaryEN:    "Use all DingTalk AI Tables tools exposed to the authorized account.",
			SummaryJA:    "認可済み DingTalk アカウントに公開されているすべての AI テーブルツールを利用します。",
			Highlights:   "钉钉AI 表格官方 MCP",
			HighlightsEN: "DingTalk AI Tables MCP",
			HighlightsJA: "DingTalk AI テーブル公式 MCP",
		},
		"dingtalk-calendar": {
			Category:     "office",
			SummaryZH:    "使用钉钉授权账号开放的全部日历工具。",
			SummaryEN:    "Use all DingTalk Calendar tools exposed to the authorized account.",
			SummaryJA:    "認可済み DingTalk アカウントに公開されているすべてのカレンダーツールを利用します。",
			Highlights:   "钉钉日历官方 MCP",
			HighlightsEN: "DingTalk Calendar MCP",
			HighlightsJA: "DingTalk カレンダー公式 MCP",
		},
		"dingtalk-wiki": {
			Category:     "office",
			SummaryZH:    "使用钉钉授权账号开放的全部知识库工具。",
			SummaryEN:    "Use all DingTalk Wiki tools exposed to the authorized account.",
			SummaryJA:    "認可済み DingTalk アカウントに公開されているすべてのナレッジベースツールを利用します。",
			Highlights:   "钉钉知识库官方 MCP",
			HighlightsEN: "DingTalk Wiki MCP",
			HighlightsJA: "DingTalk Wiki 公式 MCP",
		},
		"dingtalk-minutes": {
			Category:     "office",
			SummaryZH:    "使用钉钉授权账号开放的全部闪记工具。",
			SummaryEN:    "Use all DingTalk Minutes tools exposed to the authorized account.",
			SummaryJA:    "認可済み DingTalk アカウントに公開されているすべての議事録（Minutes）ツールを利用します。",
			Highlights:   "钉钉闪记官方 MCP",
			HighlightsEN: "DingTalk Minutes MCP",
			HighlightsJA: "DingTalk Minutes 公式 MCP",
		},
		"dingtalk-approvals": {
			Category:     "office",
			SummaryZH:    "按单号查询工作流审批状态，不读取审批表单。",
			SummaryEN:    "Read approval state by instance ID without retrieving the approval form.",
			SummaryJA:    "申請 ID からワークフロー承認ステータスのみを照会します（フォーム内容は取得しません）。",
			Highlights:   "钉钉应用审批只读",
			HighlightsEN: "DingTalk App Approvals (read-only)",
			HighlightsJA: "DingTalk 承認（読み取り専用）",
		},
		"dingtalk-meetings": {
			Category:     "office",
			SummaryZH:    "读取指定会议的基本信息，不返回入会链接或人员资料。",
			SummaryEN:    "Read meeting metadata without joining links or participant details.",
			SummaryJA:    "指定した会議の基本メタデータを読み取ります（参加リンクや参加者情報は返却しません）。",
			Highlights:   "钉钉应用会议只读",
			HighlightsEN: "DingTalk App Meetings (read-only)",
			HighlightsJA: "DingTalk 会議（読み取り専用）",
		},
		"fxiaoke": {
			Category:     "sales",
			SummaryZH:    "查询授权范围内的客户、商机和跟进记录。",
			SummaryEN:    "Look up customers, sales opportunities, and follow-up records within the connected account’s scope.",
			SummaryJA:    "連携アカウントの権限範囲内で顧客・商談・フォロー履歴を照会します。",
			Highlights:   "客户与商机查询、跟进记录",
			HighlightsEN: "Account & opportunity lookup, follow-up logs",
			HighlightsJA: "顧客・商談照会、フォロー履歴",
		},
		"amap": {
			Category:     "sales",
			SummaryZH:    "查询门店位置、距离及驾车路线，安排客户拜访。",
			SummaryEN:    "Find store locations, distances, and driving routes to plan customer visits.",
			SummaryJA:    "店舗位置・距離・車でのルートを検索し、顧客訪問計画を立案します。",
			Highlights:   "地点查询、距离与路线",
			HighlightsEN: "Place search, distances & routes",
			HighlightsJA: "地点検索・距離・ルート",
		},
	},
}

// Keep localized CLI copy editable without changing the executable policy or
// the immutable Skill version. Other resource cards retain their existing keys.
func init() {
	var cards map[string]map[string]*ResourceCard
	if err := readCatalogJSON("cli-cards", &cards); err != nil {
		panic(err)
	}
	for kind, items := range cards {
		for key, item := range items {
			if cardCopy[kind] == nil || cardCopy[kind][key] != nil || item == nil || item.SummaryZH == "" || item.SummaryEN == "" || item.SummaryJA == "" || item.Highlights == "" || item.HighlightsEN == "" || item.HighlightsJA == "" {
				panic("invalid CLI card: " + kind + "/" + key)
			}
			cardCopy[kind][key] = item
		}
	}
}

func BuiltinResourceCard(kind, key string) *ResourceCard {
	return cardCopy[kind][key]
}

func MatchingCardKeys(kind, query string) []string {
	var keys []string
	if query == "" {
		return keys
	}
	term := strings.ToLower(query)
	for key, c := range cardCopy[kind] {
		if strings.Contains(strings.ToLower(c.SummaryZH+" "+c.SummaryEN+" "+c.SummaryJA+" "+c.Highlights+" "+c.HighlightsEN+" "+c.HighlightsJA), term) {
			keys = append(keys, key)
		}
	}
	return keys
}
