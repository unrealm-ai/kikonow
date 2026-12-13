package service

import "slices"

const feishuOpenEndpoint = "https://open.feishu.cn/open-apis"
const feishuBotHeader = "X-Lark-MCP-TAT"

type ChannelBusinessAdapter struct {
	Key, Provider, Endpoint, Header string
	// Builtin is true for a KIKO-owned MCP contract backed by an official API.
	Builtin, BotDefault bool
	Tools               []string
}

var channelBusinessAdapters = []ChannelBusinessAdapter{
	{"feishu", "feishu", "https://mcp.feishu.cn/mcp", feishuBotHeader, false, true, []string{"fetch-doc", "list-docs", "feishu_create_document", "feishu_get_document_metadata", "feishu_list_document_blocks", "feishu_append_document_text", "feishu_update_document_text"}},
	{"feishu-workbooks", "feishu", feishuOpenEndpoint, feishuBotHeader, true, true, []string{"feishu_list_spreadsheet_sheets", "feishu_read_spreadsheet_range", "feishu_list_bitable_tables", "feishu_list_bitable_records", "feishu_create_spreadsheet", "feishu_update_spreadsheet_values", "feishu_create_bitable", "feishu_create_bitable_record", "feishu_update_bitable_record"}},
	{"feishu-wiki", "feishu", feishuOpenEndpoint, feishuBotHeader, true, true, []string{"feishu_list_wiki_spaces", "feishu_list_wiki_nodes", "feishu_create_wiki_page", "feishu_rename_wiki_page"}},
	{"feishu-minutes", "feishu", feishuOpenEndpoint, feishuBotHeader, true, true, []string{"feishu_get_minutes", "feishu_get_minutes_transcript"}},
	{"feishu-meetings", "feishu", feishuOpenEndpoint, feishuBotHeader, true, true, []string{"feishu_get_meeting"}},
	{"feishu-tasks", "feishu", feishuOpenEndpoint, feishuBotHeader, true, true, []string{"feishu_list_tasks", "feishu_get_task", "feishu_create_task", "feishu_update_task"}},
	{"feishu-approvals", "feishu", feishuOpenEndpoint, feishuBotHeader, true, true, []string{"feishu_get_approval_status"}},
	{"feishu-calendar", "feishu", feishuOpenEndpoint, feishuBotHeader, true, true, []string{"feishu_list_calendars", "feishu_list_calendar_events", "feishu_create_calendar_event", "feishu_update_calendar_event"}},
	{"wecom-docs", "wecom", "https://qyapi.weixin.qq.com/cli", "X-Kiko-Wecom-Bot", true, false, []string{"wecom_search_documents", "wecom_get_document", "wecom_create_document", "wecom_append_document", "wecom_rename_document"}},
	{"wecom-workbooks", "wecom", "https://qyapi.weixin.qq.com/cli", "X-Kiko-Wecom-Bot", true, false, []string{"wecom_list_spreadsheet_sheets", "wecom_read_spreadsheet_range", "wecom_list_smart_sheet_tables", "wecom_list_smart_sheet_records", "wecom_create_spreadsheet_tab", "wecom_set_spreadsheet_cell", "wecom_create_smart_sheet", "wecom_add_smart_sheet_record", "wecom_update_smart_sheet_record"}},
	{"wecom-smartpages", "wecom", "https://qyapi.weixin.qq.com/cli", "X-Kiko-Wecom-Bot", true, false, []string{"wecom_get_smart_page", "wecom_create_smart_page", "wecom_rename_smart_page"}},
	{"wecom-meetings", "wecom", "https://qyapi.weixin.qq.com/cli", "X-Kiko-Wecom-Bot", true, false, []string{"wecom_get_meeting", "wecom_create_meeting"}},
	{"wecom-tasks", "wecom", "https://qyapi.weixin.qq.com/cli", "X-Kiko-Wecom-Bot", true, false, []string{"wecom_list_todos", "wecom_get_todo", "wecom_create_todo", "wecom_update_todo"}},
	{"wecom-calendar", "wecom", "https://qyapi.weixin.qq.com/cli", "X-Kiko-Wecom-Bot", true, false, []string{"wecom_list_calendar_events", "wecom_create_calendar_event", "wecom_update_calendar_event"}},
	{"dingtalk-approvals", "dingtalk", "https://api.dingtalk.com", "X-Kiko-DingTalk-App", true, false, []string{"dingtalk_get_approval_status"}},
	{"dingtalk-meetings", "dingtalk", "https://api.dingtalk.com", "X-Kiko-DingTalk-App", true, false, []string{"dingtalk_get_meeting"}},
	{"dingtalk", "dingtalk", "https://mcp-gw.dingtalk.com/mserver", "X-Kiko-Connection", false, false, []string{"get_user_todos_in_current_org", "get_todo_detail", "list_sub_tasks", "create_personal_todo", "create_personal_sub_todo", "update_todo_task", "update_todo_done_status"}},
	{"dingtalk-docs", "dingtalk", "https://mcp-gw.dingtalk.com/mserver", "X-Kiko-Connection", false, false, []string{"search_documents", "get_document_info", "get_document_content", "list_nodes", "create_document", "update_document", "insert_document_block", "update_document_block", "rename_document"}},
	{"dingtalk-sheets", "dingtalk", "https://mcp-gw.dingtalk.com/mserver", "X-Kiko-Connection", false, false, []string{"get_all_sheets", "get_cell_infos", "create_workspace_sheet", "create_sheet", "update_sheet", "set_cell_range"}},
	{"dingtalk-aitable", "dingtalk", "https://mcp-gw.dingtalk.com/mserver", "X-Kiko-Connection", false, false, []string{"get_tables", "get_fields", "query_records", "create_base", "update_base", "create_table", "update_table", "create_fields", "update_field", "create_records", "update_records"}},
	{"dingtalk-calendar", "dingtalk", "https://mcp-gw.dingtalk.com/mserver", "X-Kiko-Connection", false, false, []string{"list_calendars", "list_calendar_events", "get_calendar_detail", "create_calendar_event", "update_calendar_event"}},
	{"dingtalk-wiki", "dingtalk", "https://mcp-gw.dingtalk.com/mserver", "X-Kiko-Connection", false, false, []string{"search_wikiSpaces", "get_wikiSpace", "create_wikiSpace"}},
	{"dingtalk-minutes", "dingtalk", "https://mcp-gw.dingtalk.com/mserver", "X-Kiko-Connection", false, false, []string{"list_by_keyword_and_time_range", "get_minutes_basic_info", "get_minutes_ai_summary", "get_minutes_transcription", "update_minutes_title", "update_minutes_summary", "replace_minutes_text"}},
}

func BusinessAdapter(pluginID string) (ChannelBusinessAdapter, bool) {
	for _, def := range channelBusinessAdapters {
		if CatalogID("plugin", def.Key) == pluginID {
			return def, true
		}
	}
	return ChannelBusinessAdapter{}, false
}

func IsFeishuBusinessPlugin(id string) bool {
	adapter, exists := BusinessAdapter(id)
	return exists && adapter.Provider == "feishu"
}

func (a ChannelBusinessAdapter) AllowsTool(name string) bool {
	return slices.Contains(a.Tools, name)
}

// AuthoredTool means that KIKO owns the input schema and the vendor API
// transport. Feishu Docs keeps its two existing remote read tools while the
// exact remaining allowlisted names are owned locally.
func (a ChannelBusinessAdapter) AuthoredTool(name string) bool {
	return a.AllowsTool(name) && (a.Builtin || a.Key == "feishu" && name != "fetch-doc" && name != "list-docs")
}

func (a ChannelBusinessAdapter) MatchesPlugin(p Plugin) bool {
	return p.Scope == "official" && p.Endpoint == a.Endpoint && p.AuthType == "api_key" && p.HeaderName == a.Header
}

func ChannelBusinessPlugins(provider string) []string {
	var out []string
	for _, def := range channelBusinessAdapters {
		if def.Provider == provider && def.BotDefault {
			out = append(out, CatalogID("plugin", def.Key))
		}
	}
	return out
}

// ChannelDefaultBusinessPlugins are the official business integrations capable
// of using an enabled binding directly. BotDefault describes the previous
// generated-package catalogue; WeCom's bot CLI catalogue is verified live.
func ChannelDefaultBusinessPlugins(provider string) []string {
	var out []string
	for _, def := range channelBusinessAdapters {
		if def.Provider == provider && def.DefaultOnBinding() {
			out = append(out, CatalogID("plugin", def.Key))
		}
	}
	return out
}

func (a ChannelBusinessAdapter) DefaultOnBinding() bool {
	return a.BotDefault || a.Provider == "wecom" && a.Builtin
}

func (a ChannelBusinessAdapter) SupportsChannelBinding() bool {
	return a.DefaultOnBinding()
}
