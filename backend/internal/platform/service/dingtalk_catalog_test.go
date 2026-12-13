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
	for _, key := range []string{
		"dingtalk", "dingtalk-docs", "dingtalk-sheets", "dingtalk-aitable", "dingtalk-calendar", "dingtalk-wiki", "dingtalk-minutes",
	} {
		p := plugins[key]
		_, filtered := BusinessAdapter(p.Definition().ID)
		if filtered || p.Auth != "api_key" || p.Header != "X-Kiko-Connection" ||
			p.Endpoint != "https://mcp-gw.dingtalk.com/mserver" || len(p.Tools) != 0 || len(p.PublicTools) != 0 {
			t.Errorf("%s must discover all tools from its separately authorized official hosted MCP", key)
		}
	}
}
