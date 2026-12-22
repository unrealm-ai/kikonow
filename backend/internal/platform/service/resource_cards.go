package service

import "strings"

// ResourceCard is release-owned display copy. It is independent of immutable skill and plugin versions.
type ResourceCard struct {
	Category     string `json:"category"`
	SummaryZH    string `json:"summary_zh"`
	SummaryEN    string `json:"summary_en"`
	Highlights   string `json:"highlights"`
	HighlightsEN string `json:"highlights_en,omitempty"`
}

var cardCopy = map[string]map[string]*ResourceCard{
	"skill": {
		"tavily-search":       {"research", "用已授权的 Tavily 工具查找近期资讯、核对原文，并在回答中引用来源。", "Use the connected Tavily tools to find recent news, check original pages, and cite sources.", "时效检索、原文核实、来源引用", "Live web search, source verification, citations"},
		"status-report":       {"office", "从进展、阻塞和待办中提炼本周变化，标出需要决策的风险。", "Turn project updates, blockers, and next steps into a weekly report with risks that need a decision.", "项目周报、风险清单", "Weekly status reports, risk logs"},
		"market-close":        {"market", "将带时间戳的行情整理为收盘简报，标明交易日、数据来源与缺失项。", "Turn timestamped quotes into a market-close brief that identifies the trading date, sources, and missing data.", "收盘简报", "Market-close briefs"},
		"code-review":         {"dev", "阅读代码差异，按影响程度整理问题、证据与修改建议。", "Review code changes and organize findings, evidence, and suggested fixes by impact.", "PR 评审意见", "PR review findings"},
		"minimax-xlsx":        {"market", "合并工作表，核验公式和关键数值，整理需要复核的单元格。", "Merge worksheets, validate formulas and key values, and flag cells for review.", "合并工作簿、校验清单", "Merged workbooks, audit checklists"},
		"synthesize-research": {"research", "按主题归纳反馈，保留代表性原话和需要跟进的问题。", "Group feedback by theme, keeping representative quotes and questions for follow-up.", "反馈主题摘要", "Feedback theme summaries"},
		"pptx-generator":      {"editor", "将材料组织成面向汇报对象的演示文稿，突出结论及依据。", "Turn source material into a presentation tailored to its audience, highlighting conclusions and evidence.", "汇报演示文稿", "Executive slide decks"},
		"reconciliation":      {"market", "逐项比对账表，定位差额和未匹配记录。", "Compare financial records and locate discrepancies and unmatched entries.", "对账差异表", "Reconciliation variance sheets"},
		"kb-article":          {"sales", "将重复咨询和已确认答复整理为可复用的知识条目。", "Turn recurring questions and verified answers into reusable support articles.", "FAQ 条目", "FAQ knowledge articles"},
		"competitive-brief":   {"research", "比较竞品变化和行业动态，整理可追溯的结论。", "Compare competitor changes and industry developments in a source-backed brief.", "行业简报", "Competitive & industry briefs"},
		"draft-content":       {"editor", "根据受众和渠道调整同一主题的写法，生成可编辑初稿。", "Adapt a topic for different audiences and channels in editable drafts.", "多渠道文案", "Multi-channel copy drafts"},
		"video-editing":       {"editor", "剪辑视频片段，将图片和音频合成为可下载的 MP4。", "Trim video clips and combine them with stills and audio into a downloadable MP4.", "视频剪辑、素材合成、配乐", "Clip trimming, asset assembly, audio mixing"},
	},
	"plugin": {
		"tavily":             {"research", "使用 Tavily API Key 搜索网页、提取正文和检索站点内容。", "Use a Tavily API key to search the web, extract pages, and explore websites.", "网页搜索、正文提取、站点地图与抓取", "Web search, content extraction, sitemaps & crawling"},
		"stock":              {"market", "查询上证、深证、创业板指数和个股快照，附报价时间。", "Look up the three major mainland China stock indices and individual stock quotes with timestamps.", "三大指数、个股行情快照", "Major indices, stock quote snapshots"},
		"github":             {"dev", "使用个人访问令牌（PAT）或 GitHub 网页授权。查询 PR、Issue 和提交；有写权限时可建 Issue、评论、创建分支与 PR、推送工作分支。", "Connect with a personal access token (PAT) or GitHub OAuth to read pull requests, issues, and commits in authorized repositories. With write permission, create issues, add comments, create branches, open pull requests, and push to work branches.", "PR 与 Issue 查询、建单、评论、创建 PR", "PR & issue lookup, issue creation, comments, opening PRs"},
		"feishu":             {"office", "读取飞书云文档；有写权限时可创建新版文档、追加和编辑指定纯文本块。", "Read Feishu Docs. With write permission, create Docx documents and append or edit plain-text blocks.", "文档读取、创建、编辑正文", "Read, create & edit documents"},
		"feishu-workbooks":   {"office", "读取和创建已授权电子表格和多维表格，写入明确的单元格区域或记录。", "With permission, read and create spreadsheets and Bases; edit explicit cell ranges or records.", "表格读取、创建、单元格及记录编辑", "Workbook lookup, creation, cell & record edits"},
		"feishu-wiki":        {"office", "浏览应用可见的知识空间和目录；有写权限时可建页面和改标题。", "Browse Wiki spaces and nodes. With write permission, create pages and edit titles.", "知识库浏览、建页、改标题", "Wiki browsing, page creation, title edits"},
		"feishu-minutes":     {"office", "读取指定妙记的资料和转写。", "Read metadata and a transcript for an authorized Minutes recording.", "飞书妙记只读", "Feishu Minutes (read-only)"},
		"feishu-meetings":    {"office", "读取应用权限范围内的指定会议。", "Read a specified meeting within the app’s permissions.", "飞书会议只读", "Feishu Meetings (read-only)"},
		"feishu-tasks":       {"office", "查看、创建和编辑应用获准的待办，不分派成员或添加提醒。", "Read, create and edit authorized to-dos without assignment or reminders.", "待办列表、创建、编辑", "List, create & edit to-dos"},
		"feishu-approvals":   {"office", "按单号只读查询审批状态，不返回表单和附件。", "Read approval status by instance code without form data or attachments.", "飞书审批只读", "Feishu Approvals (read-only)"},
		"feishu-calendar":    {"office", "查看日历和日程；有写权限时可创建和编辑日程，不添加参与人或发送通知。", "Browse calendars and events. Create and edit authorized events without adding attendees or sending updates.", "日历查询、日程创建与编辑", "Calendar lookup, event creation & edits"},
		"wecom-docs":         {"office", "读取授权文档，并从已有素材新建、追加正文或改名。", "Read authorized documents, import new documents from existing media, append text or rename.", "企微文档", "WeCom Documents"},
		"wecom-workbooks":    {"office", "查询在线表格与智能表格，新增子表、设置单元格、新建智能表格或写入记录。", "Read workbooks and smart sheets, add tabs, set cells, create smart sheets or write records.", "企微表格", "WeCom Workbooks"},
		"wecom-smartpages":   {"office", "读取、新建智能文档或修改页面名称，不等同于知识库。", "Read or create smart documents and rename pages. Not a knowledge-base connector.", "企微智能文档", "WeCom Smart Documents"},
		"wecom-meetings":     {"office", "查询会议与获准纪要，或预约不邀请参会人的单次线上会议。", "Read meetings and authorized notes or schedule a single online meeting without guests.", "企微会议与纪要", "WeCom Meetings & Notes"},
		"wecom-tasks":        {"office", "查询、新建待办或修改标题与描述。", "Read or create to-dos and edit their titles and descriptions.", "企微待办", "WeCom To-dos"},
		"wecom-calendar":     {"office", "查询日程，创建或编辑授权人无参会人的私人单次日程。", "Read calendar events and create or edit private, single events with no attendees.", "企微日程", "WeCom Calendar"},
		WechatDraftKey:       {"office", "将图文保存到已绑定公众号的草稿箱，不发表、不群发。", "Save articles to the linked WeChat Official Account draft box without publishing or broadcasting.", "图文草稿、封面和配图", "Article drafts, cover and inline images"},
		"hithink":            {"market", "查询 A 股现价、历史走势和财务指标，供行情简报引用。", "Retrieve current A-share prices, historical quotes, and financial indicators for market reports.", "行情快照、历史行情、财务指标", "Quote snapshots, price history, financial metrics"},
		"tencent_meeting":    {"office", "按会议查找录制、转写和智能纪要，回溯讨论内容。", "Find recordings, transcripts, and AI minutes for completed Tencent Meetings.", "会议记录、转写与纪要", "Meeting logs, transcripts & AI minutes"},
		"exa":                {"research", "检索公开网页并返回来源，方便核对引用。", "Search public web pages and return source links for verification.", "公开网页检索", "Public web search"},
		"zhipu":              {"research", "检索公开网络资料，为待核实的问题寻找最新来源。", "Search the public web for current sources to check a claim.", "联网搜索", "Online web search"},
		"dingtalk":           {"office", "使用钉钉授权账号开放的全部待办工具。", "Use all DingTalk To-dos tools exposed to the authorized account.", "钉钉待办官方 MCP", "DingTalk To-dos MCP"},
		"dingtalk-docs":      {"office", "使用钉钉授权账号开放的全部文档工具。", "Use all DingTalk Documents tools exposed to the authorized account.", "钉钉文档官方 MCP", "DingTalk Documents MCP"},
		"dingtalk-sheets":    {"office", "使用钉钉授权账号开放的全部表格工具。", "Use all DingTalk Sheets tools exposed to the authorized account.", "钉钉表格官方 MCP", "DingTalk Sheets MCP"},
		"dingtalk-aitable":   {"office", "使用钉钉授权账号开放的全部AI 表格工具。", "Use all DingTalk AI Tables tools exposed to the authorized account.", "钉钉AI 表格官方 MCP", "DingTalk AI Tables MCP"},
		"dingtalk-calendar":  {"office", "使用钉钉授权账号开放的全部日历工具。", "Use all DingTalk Calendar tools exposed to the authorized account.", "钉钉日历官方 MCP", "DingTalk Calendar MCP"},
		"dingtalk-wiki":      {"office", "使用钉钉授权账号开放的全部知识库工具。", "Use all DingTalk Wiki tools exposed to the authorized account.", "钉钉知识库官方 MCP", "DingTalk Wiki MCP"},
		"dingtalk-minutes":   {"office", "使用钉钉授权账号开放的全部闪记工具。", "Use all DingTalk Minutes tools exposed to the authorized account.", "钉钉闪记官方 MCP", "DingTalk Minutes MCP"},
		"dingtalk-approvals": {"office", "按单号查询工作流审批状态，不读取审批表单。", "Read approval state by instance ID without retrieving the approval form.", "钉钉应用审批只读", "DingTalk App Approvals (read-only)"},
		"dingtalk-meetings":  {"office", "读取指定会议的基本信息，不返回入会链接或人员资料。", "Read meeting metadata without joining links or participant details.", "钉钉应用会议只读", "DingTalk App Meetings (read-only)"},
		"fxiaoke":            {"sales", "查询授权范围内的客户、商机和跟进记录。", "Look up customers, sales opportunities, and follow-up records within the connected account’s scope.", "客户与商机查询、跟进记录", "Account & opportunity lookup, follow-up logs"},
		"amap":               {"sales", "查询门店位置、距离及驾车路线，安排客户拜访。", "Find store locations, distances, and driving routes to plan customer visits.", "地点查询、距离与路线", "Place search, distances & routes"},
	},
}

// Keep bilingual CLI copy editable without changing the executable policy or
// the immutable Skill version. Other resource cards retain their existing keys.
func init() {
	var cards map[string]map[string]*ResourceCard
	if err := readCatalogJSON("cli-cards", &cards); err != nil {
		panic(err)
	}
	for kind, items := range cards {
		for key, item := range items {
			if cardCopy[kind] == nil || cardCopy[kind][key] != nil || item == nil || item.SummaryZH == "" || item.SummaryEN == "" || item.Highlights == "" || item.HighlightsEN == "" {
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
		if strings.Contains(strings.ToLower(c.SummaryZH+" "+c.SummaryEN+" "+c.Highlights+" "+c.HighlightsEN), term) {
			keys = append(keys, key)
		}
	}
	return keys
}
