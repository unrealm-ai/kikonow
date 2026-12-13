package repository

import (
	"encoding/json"
	"testing"

	"github.com/unrealm-ai/kikoteam/backend/internal/platform/service"
)

func TestDingTalkHostedMCPRespectsCapabilityPackageScope(t *testing.T) {
	db, w, actor, employee, trigger := triggerRuntimeFixture(t)
	ctx := t.Context()
	rt := runtimeCapabilityServices(t, db)
	catalog, err := service.BuiltinCatalog()
	if err != nil {
		t.Fatal(err)
	}
	if err := SyncCatalog(ctx, db, catalog, rt.Skills.Assets); err != nil {
		t.Fatal(err)
	}
	var plugin service.CatalogPlugin
	for _, entry := range catalog.Plugins {
		if entry.Key == "dingtalk-calendar" {
			plugin = entry
			break
		}
	}
	def := plugin.Definition()
	const newTool = "new_upstream_calendar_tool"
	url := "https://mcp-gw.dingtalk.com/server/calendar?key=fixture-secret"
	rt.Plugins.Probe = channelPluginProbe(func(p service.Plugin, secret string) []service.MCPTool {
		if p.ID != def.ID || secret != url {
			t.Fatal("discovery did not use the manually configured, product-specific authority")
		}
		return []service.MCPTool{{Name: newTool, Description: "Provider supplied", InputSchema: json.RawMessage(`{"type":"object"}`), SchemaDigest: "fixture-digest"}}
	})
	account, err := rt.Plugins.PutAccount(ctx, w, actor, employee, def.ID, service.PluginAccountPut{
		Name: "DingTalk Calendar", Secret: &url, PluginVersionID: def.VersionID,
	})
	if err != nil {
		t.Fatal(err)
	}
	tctx := service.WithTriggerExecution(ctx, trigger)
	if got := takeChannelDefaultSnapshot(t, db, tctx, w, "", employee); len(got.Accounts) != 0 {
		t.Fatal("connection alone exposed a tool without a package")
	}
	allowed := true
	pack, err := rt.Packages.Create(ctx, w, actor, employee, service.PackageCreate{
		Name: "Calendar for this trigger", Plugins: []service.PackagePlugin{{PluginID: def.ID}},
		TriggerScope: &service.PackageTriggerScope{Mode: "allowlist", Enabled: &allowed, AllowTriggerIDs: []string{trigger.TriggerID}},
	})
	if err != nil {
		t.Fatal(err)
	}
	admitted := takeChannelDefaultSnapshot(t, db, tctx, w, "", employee)
	if len(admitted.Accounts) != 1 || admitted.Accounts[0].ID != account.ID || admitted.Accounts[0].ChannelDefault {
		t.Fatalf("authorized trigger did not receive the exact independent connection: %+v", admitted.Accounts)
	}
	var session string
	if err := db.QueryRowContext(ctx, `SELECT session_id FROM manager_inputs WHERE id=$1`, trigger.InputID).Scan(&session); err != nil {
		t.Fatal(err)
	}
	got, err := rt.ResolveCatalog(tctx, w, "", employee, &admitted, session)
	if err != nil || len(got.Plugins) != 1 || len(got.Plugins[0].Tools) != 1 || got.Plugins[0].Tools[0].Name != newTool {
		t.Fatalf("authorized conversation did not receive the upstream tool: %v %v", err, got.Problems)
	}
	allowed = false
	if _, err := rt.Packages.Update(ctx, w, actor, employee, pack.ID, service.PackagePatch{
		Version: pack.Version, TriggerScope: &service.PackageTriggerScope{Mode: "all", Enabled: &allowed},
	}); err != nil {
		t.Fatal(err)
	}
	if got := takeChannelDefaultSnapshot(t, db, tctx, w, "", employee); len(got.Accounts) != 0 {
		t.Fatal("a trigger outside the package scope still acquired the connection")
	}
	got, err = rt.ResolveCatalog(tctx, w, "", employee, &admitted, session)
	if err != nil || len(got.Plugins) != 0 {
		t.Fatalf("old discovery bypassed the package's current scope: %v %v", err, got.Problems)
	}
}
