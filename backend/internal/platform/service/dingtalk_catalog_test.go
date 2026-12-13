package service

import "testing"

func TestDingTalkBusinessCatalogRemainsManual(t *testing.T) {
	if got := ChannelDefaultBusinessPlugins("dingtalk"); len(got) != 0 {
		t.Fatalf("DingTalk binding must not mount business plugins: %v", got)
	}
	if got := ChannelBusinessPlugins("dingtalk"); len(got) != 0 {
		t.Fatalf("legacy DingTalk binding must not mount business plugins: %v", got)
	}
	catalog, err := BuiltinCatalog()
	if err != nil {
		t.Fatal(err)
	}
	plugins := make(map[string]CatalogPlugin)
	for _, p := range catalog.Plugins {
		plugins[p.Key] = p
	}
	for _, key := range []string{"dingtalk-approvals", "dingtalk-meetings"} {
		p := plugins[key]
		a, ok := BusinessAdapter(p.Definition().ID)
		if !ok || a.SupportsChannelBinding() || len(p.PublicTools) != 1 || !a.AuthoredTool(p.PublicTools[0].Name) {
			t.Errorf("%s must remain an independently installed application plugin", key)
		}
	}
	for key, names := range map[string][]string{
		"dingtalk":          {"get_todo_detail", "create_personal_todo", "update_todo_task"},
		"dingtalk-docs":     {"get_document_content", "create_document", "update_document"},
		"dingtalk-sheets":   {"get_cell_infos", "create_workspace_sheet", "set_cell_range"},
		"dingtalk-aitable":  {"query_records", "create_records", "update_records"},
		"dingtalk-calendar": {"list_calendar_events", "create_calendar_event", "update_calendar_event"},
		"dingtalk-wiki":     {"get_wikiSpace", "create_wikiSpace"},
		"dingtalk-minutes":  {"get_minutes_ai_summary", "update_minutes_title", "update_minutes_summary"},
	} {
		p := plugins[key]
		a, ok := BusinessAdapter(p.Definition().ID)
		if !ok || a.SupportsChannelBinding() || p.Auth != "api_key" || p.Header != "X-Kiko-Connection" ||
			p.Endpoint != "https://mcp-gw.dingtalk.com/mserver" || len(p.PublicTools) != 0 {
			t.Errorf("%s must use a separately authorized official hosted MCP URL and schema", key)
		}
		for _, name := range names {
			if !a.AllowsTool(name) || a.AuthoredTool(name) {
				t.Errorf("%s must expose upstream tool %s", key, name)
			}
		}
	}
}
