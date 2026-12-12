package repository

import (
	"encoding/json"
	"slices"
	"strings"
	"testing"

	managerrepo "github.com/unrealm-ai/kikoteam/backend/internal/manager/repository"
	manager "github.com/unrealm-ai/kikoteam/backend/internal/manager/service"
	"github.com/unrealm-ai/kikoteam/backend/internal/platform/service"
)

func TestChannelCatalogueWriteUpgradePreservesOldAdmission(t *testing.T) {
	db, _, _, w, actor, employee, _ := managerFixture(t)
	ctx := t.Context()
	rt := runtimeCapabilityServices(t, db)
	rt.Channels = &service.ChannelService{Store: NewChannelStore(db), Secret: []byte(strings.Repeat("f", 32))}
	rt.Plugins.Probe = channelPluginProbe(func(service.Plugin, string) []service.MCPTool {
		return []service.MCPTool{{Name: "fetch-doc", InputSchema: json.RawMessage(`{"type":"object"}`), SchemaDigest: "synthetic"}}
	})
	catalog, err := service.BuiltinCatalog()
	if err != nil {
		t.Fatal(err)
	}
	if len(service.ChannelBusinessPlugins("wecom")) != 0 {
		t.Fatal("publisher must not grant standalone WeCom write plugins through a channel binding")
	}
	index := slices.IndexFunc(catalog.Plugins, func(p service.CatalogPlugin) bool { return p.Key == "feishu-tasks" })
	if index < 0 {
		t.Fatal("missing Feishu task adapter")
	}
	current := catalog.Plugins[index]
	reads := []string{"feishu_list_tasks", "feishu_get_task"}
	old := current
	old.Tools = reads
	old.PublicTools = slices.DeleteFunc(slices.Clone(current.PublicTools), func(tool service.MCPTool) bool {
		return !slices.Contains(reads, tool.Name)
	})
	if len(old.PublicTools) != len(reads) || !slices.Contains(current.Tools, "feishu_create_task") ||
		!slices.Contains(current.Tools, "feishu_update_task") {
		t.Fatal("expected a newer task plugin with read and write tools")
	}
	previous := catalog
	previous.Revision--
	previous.Plugins = slices.Clone(catalog.Plugins)
	previous.Plugins[index] = old
	if err := SyncCatalog(ctx, db, previous, rt.Skills.Assets); err != nil {
		t.Fatal(err)
	}
	manual, err := rt.Packages.Create(ctx, w, actor, employee, service.PackageCreate{
		Name:    "Independent task plugin",
		Plugins: []service.PackagePlugin{{PluginID: old.Ref().ID}},
	})
	if err != nil {
		t.Fatal(err)
	}
	credential := "synthetic-channel-write-catalogue"
	b, err := rt.Channels.PutProvider(ctx, w, actor, employee, "feishu", service.ChannelPut{
		AppID: "cli_write_catalogue", AppSecret: &credential, Enabled: true,
		History: service.ChannelHistory{Limit: 20}, Access: service.ChannelAccess{Mode: "all"},
	})
	if err != nil {
		t.Fatal(err)
	}
	if err := rt.Channels.Apply(ctx, b.ID, service.ChannelApplied{
		Generation: b.Generation, Revision: b.Revision, RulesVersion: b.RulesVersion,
		Status: "connected", ObservedTenantID: "tenant-synthetic", ObservedBotID: "ou_write_catalogue",
	}); err != nil {
		t.Fatal(err)
	}
	legacy := service.NewChannelBusinessPackage(b)
	legacy.Version, legacy.Name = 2, "Previously customized package"
	legacy.Plugins = []service.PackagePlugin{{PluginID: old.Ref().ID, VersionID: old.Ref().VersionID}}
	if err := rt.Packages.Store.WithWorkspace(ctx, w, func(tx service.PackageTx) error { return tx.Save(ctx, legacy, true) }); err != nil {
		t.Fatal(err)
	}
	store := &managerrepo.Store{DB: db, SnapshotCapabilities: SnapshotCapabilities}
	mgr := &manager.Service{Store: store}
	conv, err := mgr.CreateConversation(ctx, w, actor, manager.CreateConversation{AgentID: employee})
	if err != nil {
		t.Fatal(err)
	}
	open := func() (string, *service.ExecutionCapabilities) {
		t.Helper()
		public, _, err := mgr.CreateSession(ctx, w, actor, "", manager.CreateSession{ConversationID: conv.ID, Mode: "task"})
		if err != nil {
			t.Fatal(err)
		}
		session, err := store.Session(ctx, w, actor, public.ID)
		if err != nil {
			t.Fatal(err)
		}
		return session.ID, session.Configuration.Capabilities
	}
	readCatalog := func(session string, admitted *service.ExecutionCapabilities, version string, want []string) {
		t.Helper()
		got, err := rt.ResolveCatalog(ctx, w, actor, employee, admitted, session)
		if err != nil {
			t.Fatal(err)
		}
		for _, def := range got.Plugins {
			if def.PluginID != current.Ref().ID {
				continue
			}
			names := make([]string, 0, len(def.Tools))
			for _, tool := range def.Tools {
				names = append(names, tool.Name)
			}
			slices.Sort(names)
			want = slices.Clone(want)
			slices.Sort(want)
			if def.VersionID != version || def.Source != service.ChannelPluginSource ||
				def.ChannelBindingID != b.ID || !slices.Equal(names, want) {
				t.Fatalf("unexpected task catalogue version/source/tools: %s %s %v", def.VersionID, def.Source, names)
			}
			return
		}
		t.Fatal("task plugin not available")
	}
	first, admitted := open()
	if len(admitted.Accounts) != 1 || admitted.Accounts[0].ChannelDefault {
		t.Fatalf("custom Feishu package must not become a direct default: %+v", admitted.Accounts)
	}
	readCatalog(first, admitted, old.Ref().VersionID, reads)
	if err := SyncCatalog(ctx, db, catalog, rt.Skills.Assets); err != nil {
		t.Fatal(err)
	}
	beforeUpgrade, pinned := open()
	readCatalog(beforeUpgrade, pinned, old.Ref().VersionID, reads)
	upgrade := service.ResourceUpgrade{
		Kind: "plugin", ResourceID: current.Ref().ID, FromVersionID: old.Ref().VersionID,
		ToVersionID: current.Ref().VersionID, PackageID: manual.ID,
	}
	if err := rt.Packages.Upgrade(ctx, w, actor, employee, upgrade); err == nil {
		t.Fatal("standalone package was upgraded with channel credentials")
	}
	upgrade.PackageID = service.ChannelPackageID(w, employee, "feishu", b.IdentityEpoch)
	if err := rt.Packages.Upgrade(ctx, w, actor, employee, upgrade); err != nil {
		t.Fatal(err)
	}
	if err := rt.Packages.Upgrade(ctx, w, actor, employee, upgrade); err != nil {
		t.Fatal("retrying a completed upgrade was not idempotent", err)
	}
	next, err := rt.Packages.Get(ctx, w, actor, employee, upgrade.PackageID)
	if err != nil {
		t.Fatal(err)
	}
	renamed := "Updated Feishu channel package"
	if _, err := rt.Packages.Update(ctx, w, actor, employee, next.ID, service.PackagePatch{Version: next.Version, Name: &renamed}); err != nil {
		t.Fatal(err)
	}
	manual, err = rt.Packages.Get(ctx, w, actor, employee, manual.ID)
	if err != nil || len(manual.Plugins) != 1 || manual.Plugins[0].VersionID != old.Ref().VersionID {
		t.Fatal("channel upgrade modified a standalone package", err)
	}
	readCatalog(first, admitted, old.Ref().VersionID, reads)
	afterUpgrade, upgraded := open()
	readCatalog(afterUpgrade, upgraded, current.Ref().VersionID, current.Tools)
}
