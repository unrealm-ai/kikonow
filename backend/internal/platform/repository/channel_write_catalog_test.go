package repository

import (
	"database/sql"
	"errors"
	"slices"
	"strings"
	"testing"

	managerrepo "github.com/unrealm-ai/kikonow/backend/internal/manager/repository"
	manager "github.com/unrealm-ai/kikonow/backend/internal/manager/service"
	"github.com/unrealm-ai/kikonow/backend/internal/platform/service"
)

func openChannelCatalogTask(t *testing.T, db *sql.DB, w, actor, employee string) func() (string, *service.ExecutionCapabilities) {
	t.Helper()
	ctx := t.Context()
	store := &managerrepo.Store{DB: db, SnapshotCapabilities: SnapshotCapabilities}
	mgr := &manager.Service{Store: store}
	conv, err := mgr.CreateConversation(ctx, w, actor, manager.CreateConversation{AgentID: employee})
	if err != nil {
		t.Fatal(err)
	}
	return func() (string, *service.ExecutionCapabilities) {
		t.Helper()
		public, _, err := mgr.CreateSession(ctx, w, actor, "", manager.CreateSession{ConversationID: conv.ID, Mode: "task"})
		if err != nil {
			t.Fatal(err)
		}
		session, err := store.Session(ctx, w, actor, public.ID)
		if err != nil {
			t.Fatal(err)
		}
		snapshot := session.Configuration.Capabilities
		if snapshot == nil {
			t.Fatal("task has no capability snapshot")
		}
		return session.ID, snapshot
	}
}

func TestCustomFeishuChannelPackageDoesNotRestoreBotMCPOrDefaultCLI(t *testing.T) {
	db, _, _, w, actor, employee, _ := managerFixture(t)
	ctx := t.Context()
	rt := runtimeCapabilityServices(t, db)
	rt.Channels = &service.ChannelService{Store: NewChannelStore(db), Secret: []byte(strings.Repeat("f", 32))}
	rt.Plugins.Probe = channelPluginProbe(func(service.Plugin, string) []service.MCPTool {
		t.Fatal("customized package must not probe a retired bot MCP")
		return nil
	})
	catalog, err := service.BuiltinCatalog()
	if err != nil {
		t.Fatal(err)
	}
	if err := SyncCatalog(ctx, db, catalog, rt.Skills.Assets); err != nil {
		t.Fatal(err)
	}
	credential := "fixture-bot-secret"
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

	open := openChannelCatalogTask(t, db, w, actor, employee)
	_, defaults := open()
	i := slices.IndexFunc(defaults.Accounts, func(a service.RuntimeAccountPin) bool {
		return a.ChannelDefault && a.Source == service.ChannelPluginSource &&
			a.ChannelBindingID == b.ID && a.PluginID == service.CatalogID("plugin", "feishu-tasks")
	})
	if i == -1 {
		t.Fatal("verified default binding must be eligible for CLI before customizing")
	}
	preCLI := defaults.Accounts[i]
	legacy := service.NewChannelBusinessPackage(b)
	legacy.Version, legacy.Name = 2, "Previously customized package"
	legacy.Plugins = []service.PackagePlugin{{PluginID: preCLI.PluginID, VersionID: preCLI.PluginVersionID}}
	if err := rt.Packages.Store.WithWorkspace(ctx, w, func(tx service.PackageTx) error { return tx.Save(ctx, legacy, true) }); err != nil {
		t.Fatal(err)
	}
	session, admitted := open()
	if len(admitted.Accounts) != 0 {
		t.Fatalf("legacy package acquired a default CLI or MCP account: %+v", admitted.Accounts)
	}
	if !slices.ContainsFunc(admitted.Packages, func(p service.CapabilityPackage) bool {
		return p.ID == legacy.ID && p.Version == legacy.Version
	}) {
		t.Fatal("customized package was not retained")
	}
	preCLI.ChannelDefault = false
	stale := *admitted
	stale.Accounts = []service.RuntimeAccountPin{preCLI}
	for _, snapshot := range []*service.ExecutionCapabilities{admitted, &stale} {
		if got, err := rt.ResolveCatalog(ctx, w, actor, employee, snapshot, session); err != nil || len(got.Plugins) != 0 {
			t.Fatalf("customized package must not restore a retired bot MCP: %v %v", err, got.Problems)
		}
	}
}

func TestStandaloneFeishuTaskPluginUpgradePreservesAdmittedTools(t *testing.T) {
	db, _, _, w, actor, employee, _ := managerFixture(t)
	ctx := t.Context()
	rt := runtimeCapabilityServices(t, db)
	catalog, err := service.BuiltinCatalog()
	if err != nil {
		t.Fatal(err)
	}
	index := slices.IndexFunc(catalog.Plugins, func(p service.CatalogPlugin) bool { return p.Key == "feishu-tasks" })
	if index == -1 {
		t.Fatal("missing Feishu task plugin")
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
	oldRef, newRef := old.Ref(), current.Ref()
	previous := catalog
	previous.Revision--
	previous.Plugins = slices.Clone(catalog.Plugins)
	previous.Plugins[index] = old
	if err := SyncCatalog(ctx, db, previous, rt.Skills.Assets); err != nil {
		t.Fatal(err)
	}

	creds := map[string]string{oldRef.VersionID: "standalone-v1-secret", newRef.VersionID: "standalone-v2-secret"}
	rt.Plugins.Probe = channelPluginProbe(func(def service.Plugin, credential string) []service.MCPTool {
		want, ok := creds[def.VersionID]
		if !ok || def.ID != oldRef.ID || credential != want {
			t.Fatal("MCP discovery did not use the independently configured credential for the pinned version")
		}
		return def.ChannelBusinessTools
	})
	connect := func(version string) service.PluginAccount {
		t.Helper()
		secret := creds[version]
		account, err := rt.Plugins.PutAccount(ctx, w, actor, employee, oldRef.ID, service.PluginAccountPut{
			Name: "Independent Feishu connection", PluginVersionID: version, Secret: &secret,
		})
		if err != nil {
			t.Fatal(err)
		}
		return account
	}
	oldAccount := connect(oldRef.VersionID)
	if _, err := rt.Packages.Create(ctx, w, actor, employee, service.PackageCreate{
		Name: "Independent task plugin", Plugins: []service.PackagePlugin{{PluginID: oldRef.ID}},
	}); err != nil {
		t.Fatal(err)
	}
	open := openChannelCatalogTask(t, db, w, actor, employee)
	check := func(session string, admitted *service.ExecutionCapabilities, account service.PluginAccount, want []string) {
		t.Helper()
		got, err := rt.Resolve(ctx, w, actor, employee, admitted, session, true)
		if err != nil || len(got.Plugins) != 1 {
			t.Fatalf("independent task plugin unavailable: %v %v", err, got.Problems)
		}
		def := got.Plugins[0]
		names := make([]string, 0, len(def.Tools))
		for _, tool := range def.Tools {
			names = append(names, tool.Name)
		}
		slices.Sort(names)
		want = slices.Clone(want)
		slices.Sort(want)
		if def.VersionID != account.PluginVersionID || def.AccountID != account.ID ||
			def.Source != "agent" || def.ChannelBindingID != "" || !slices.Equal(names, want) {
			t.Fatalf("incorrect independent plugin version, account or tools: %s %s %v", def.VersionID, def.Source, names)
		}
	}
	first, admitted := open()
	check(first, admitted, oldAccount, reads)

	if err := SyncCatalog(ctx, db, catalog, rt.Skills.Assets); err != nil {
		t.Fatal(err)
	}
	upgrade := service.ResourceUpgrade{Kind: "plugin", ResourceID: oldRef.ID, FromVersionID: oldRef.VersionID, ToVersionID: newRef.VersionID}
	{
		err := rt.Packages.Upgrade(ctx, w, actor, employee, upgrade)
		if issue, ok := errors.AsType[*service.Error](err); !ok || issue.Code != "plugin_account_required" {
			t.Fatalf("upgrade must require an independent target-version connection: %v", err)
		}
	}
	before, pinned := open()
	check(before, pinned, oldAccount, reads)

	newAccount := connect(newRef.VersionID)
	if err := rt.Packages.Upgrade(ctx, w, actor, employee, upgrade); err != nil {
		t.Fatal(err)
	}
	check(first, admitted, oldAccount, reads)
	after, upgraded := open()
	check(after, upgraded, newAccount, reads)
}
