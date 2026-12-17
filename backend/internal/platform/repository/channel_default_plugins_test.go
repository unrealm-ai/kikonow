package repository

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"strings"
	"testing"

	managerrepo "github.com/unrealm-ai/kikoteam/backend/internal/manager/repository"
	manager "github.com/unrealm-ai/kikoteam/backend/internal/manager/service"
	"github.com/unrealm-ai/kikoteam/backend/internal/platform/service"
)

func TestWecomChannelUsesBoundRobotForCLIOnly(t *testing.T) {
	db, _, _, w, actor, employee, _ := managerFixture(t)
	rt := runtimeCapabilityServices(t, db)
	rt.Channels = &service.ChannelService{Store: NewChannelStore(db), Secret: []byte(strings.Repeat("k", 32))}
	ctx := t.Context()
	catalog, err := service.BuiltinCatalog()
	if err != nil {
		t.Fatal(err)
	}
	if err = SyncCatalog(ctx, db, catalog, rt.Skills.Assets); err != nil {
		t.Fatal(err)
	}
	doc := service.CatalogID("plugin", "wecom-docs")
	rt.Plugins.Probe = channelPluginProbe(func(service.Plugin, string) []service.MCPTool {
		t.Fatal("default bot binding must not probe a business MCP")
		return nil
	})
	bind := func(provider, app, secret string) service.ChannelBinding {
		t.Helper()
		b, err := rt.Channels.PutProvider(ctx, w, actor, employee, provider, service.ChannelPut{
			AppID: app, AppSecret: &secret, Enabled: true, History: service.ChannelHistory{Limit: 20}, Access: service.ChannelAccess{Mode: "all"},
		})
		if err != nil {
			t.Fatal(err)
		}
		return b
	}
	ding := bind("dingtalk", "ding_direct_default", "bound-ding-only")
	wecom := bind("wecom", "ww_bound_test", "bound-wecom-only")
	if got := takeChannelDefaultSnapshot(t, db, ctx, w, actor, employee); len(got.Accounts) != 0 {
		t.Fatalf("an unverified binding had business tool grants: %+v", got.Accounts)
	}
	for _, b := range []service.ChannelBinding{ding, wecom} {
		reviewExec(t, db, `UPDATE platform_channel_bindings SET external_tenant_id=app_id,bot_open_id=app_id,identity_verified_generation=connection_generation WHERE id=$1`, b.ID)
	}
	snapshot := takeChannelDefaultSnapshot(t, db, ctx, w, actor, employee)
	const want = 6 // Keep WeCom binding pins so the current harness can authorize CLI.
	if len(snapshot.Accounts) != want || len(snapshot.Packages) != 1 || snapshot.Packages[0].ChannelProvider != "" {
		t.Fatalf("channel defaults must not be capability packages: %+v", snapshot)
	}
	for _, a := range snapshot.Accounts {
		if a.Source != service.ChannelPluginSource || !a.ChannelDefault || a.ChannelBindingID != wecom.ID {
			t.Fatalf("not an exact direct bound-channel pin: %+v", a)
		}
	}
	raw, err := json.Marshal(snapshot)
	if err != nil || strings.Contains(string(raw), "bound-ding-only") || strings.Contains(string(raw), "bound-wecom-only") {
		t.Fatal("secret escaped to capability snapshot", err)
	}
	managerSvc := &manager.Service{Store: &managerrepo.Store{DB: db, SnapshotCapabilities: SnapshotCapabilities}}
	conv, err := managerSvc.CreateConversation(ctx, w, actor, manager.CreateConversation{AgentID: employee})
	if err != nil {
		t.Fatal(err)
	}
	session, _, err := managerSvc.CreateSession(ctx, w, actor, "", manager.CreateSession{ConversationID: conv.ID, Mode: "task"})
	if err != nil {
		t.Fatal(err)
	}
	if v, err := rt.ResolveCatalog(ctx, w, actor, employee, &snapshot, session.ID); err != nil || len(v.Plugins) != 0 || len(v.Problems) != 0 || len(v.PackageSummaries) != 0 {
		t.Fatalf("binding unexpectedly mounted a business MCP: %v, %d plugins, %v", err, len(v.Plugins), v.Problems)
	}
	cliPin := snapshot.Accounts[0]
	credential, err := rt.Channels.WecomCLIBotCredential(ctx, w, employee, cliPin)
	var robot map[string]string
	if err != nil || json.Unmarshal([]byte(credential), &robot) != nil || robot["app_id"] != "ww_bound_test" || robot["app_secret"] != "bound-wecom-only" {
		t.Fatal("wecom CLI did not receive the exact admitted bot credential")
	}
	for _, key := range []string{"dingtalk-approvals", "dingtalk-meetings"} {
		id := service.CatalogID("plugin", key)
		var ver string
		if err := db.QueryRowContext(ctx, `SELECT current_version_id FROM platform_plugins WHERE id=$1`, id).Scan(&ver); err != nil {
			t.Fatal(err)
		}
		pin := service.ChannelPluginPin(ding.ID, ding.Generation, ding.IdentityEpoch, service.PackagePlugin{PluginID: id, VersionID: ver})
		pin.ChannelDefault = true
		past := service.ExecutionCapabilities{Accounts: []service.RuntimeAccountPin{pin}}
		if v, err := rt.ResolveCatalog(ctx, w, actor, employee, &past, session.ID); err != nil || len(v.Plugins) != 0 {
			t.Fatalf("old DingTalk binding pin remained available: %v %v", err, v.Problems)
		}
	}
	if plugin, err := rt.Resolve(ctx, w, actor, employee, snapshot.ForPlugin(doc), session.ID, true); err != nil || len(plugin.Plugins) != 0 {
		t.Fatalf("old direct relay continued to resolve the retired MCP: %v", err)
	}
	reviewExec(t, db, `UPDATE platform_channel_bindings SET enabled=false WHERE id=$1`, wecom.ID)
	if _, err := rt.Channels.WecomCLIBotCredential(ctx, w, employee, cliPin); err == nil {
		t.Fatal("old CLI pin remained usable after disabling the binding")
	}

	// A previously disabled channel package must never be bypassed by fallback.
	reviewExec(t, db, `UPDATE platform_channel_bindings SET enabled=true WHERE id=$1`, wecom.ID)
	legacy := service.NewChannelBusinessPackage(wecom)
	legacy.Enabled, legacy.Version = false, 2
	if err = rt.Packages.Store.WithWorkspace(ctx, w, func(tx service.PackageTx) error {
		return tx.Save(ctx, legacy, true)
	}); err != nil {
		t.Fatal(err)
	}
	if got := takeChannelDefaultSnapshot(t, db, ctx, w, actor, employee); len(got.Accounts) != 0 {
		t.Fatalf("disabled legacy package was bypassed: %+v", got.Accounts)
	}
	if denied, denyErr := rt.Resolve(ctx, w, service.NewID(), employee, &snapshot, session.ID, true); denyErr == nil && len(denied.Plugins) != 0 {
		t.Fatal("unauthorized reader was granted a channel plugin")
	}
	newSecret := "bound-wecom-replacement"
	rebound, err := rt.Channels.PutProvider(ctx, w, actor, employee, "wecom", service.ChannelPut{
		Version: wecom.Revision, AppID: "ww_replacement_default", AppSecret: &newSecret,
		Enabled: true, History: service.ChannelHistory{Limit: 20}, Access: service.ChannelAccess{Mode: "all"},
	})
	if err != nil || rebound.IdentityEpoch == wecom.IdentityEpoch {
		t.Fatal("replacement binding did not establish a separate identity", err)
	}
	reviewExec(t, db, `UPDATE platform_channel_bindings SET external_tenant_id=app_id,bot_open_id=app_id,identity_verified_generation=connection_generation WHERE id=$1`, rebound.ID)
	if got := takeChannelDefaultSnapshot(t, db, ctx, w, actor, employee); len(got.Accounts) != want || len(got.Packages) != 1 {
		t.Fatalf("replacement created a package or did not pick up new default tools: %+v", got)
	}
	if _, err := rt.Channels.WecomCLIBotCredential(ctx, w, employee, cliPin); err == nil {
		t.Fatal("old CLI pin borrowed the replacement binding")
	}

	// A separately installed plugin still mounts with its own authorization,
	// even when the same employee has a verified WeCom CLI binding.
	var version string
	if err = db.QueryRowContext(ctx, `SELECT current_version_id FROM platform_plugins WHERE id=$1`, doc).Scan(&version); err != nil {
		t.Fatal(err)
	}
	standalone := `{"app_id":"ww_independent","app_secret":"test-independent-only"}`
	rt.Plugins.Probe = channelPluginProbe(func(def service.Plugin, credential string) []service.MCPTool {
		if def.ID != doc || credential != standalone {
			t.Fatal("independent plugin did not use its own credentials")
		}
		return def.ChannelBusinessTools
	})
	account, err := rt.Plugins.PutAccount(ctx, w, actor, employee, doc, service.PluginAccountPut{
		Name: "Independent WeCom connection", PluginVersionID: version, Secret: &standalone,
	})
	if err != nil {
		t.Fatal(err)
	}
	if _, err = rt.Packages.Create(ctx, w, actor, employee, service.PackageCreate{
		Name: "Independent WeCom MCP", Plugins: []service.PackagePlugin{{PluginID: doc}},
	}); err != nil {
		t.Fatal(err)
	}
	admitted := takeChannelDefaultSnapshot(t, db, ctx, w, actor, employee)
	got, err := rt.Resolve(ctx, w, actor, employee, &admitted, session.ID, true)
	if err != nil || len(got.Plugins) != 1 || got.Plugins[0].PluginID != doc ||
		got.Plugins[0].AccountID != account.ID || len(got.Plugins[0].Tools) == 0 {
		t.Fatalf("standalone WeCom plugin not resolved: %v, %v", err, got.Problems)
	}
}

func TestVerifiedDingTalkTriggerDoesNotMountBusinessTools(t *testing.T) {
	db, w, actor, employee, g := triggerRuntimeFixture(t)
	ctx := t.Context()
	rt := runtimeCapabilityServices(t, db)
	rt.Channels = &service.ChannelService{Store: NewChannelStore(db), Secret: []byte(strings.Repeat("k", 32))}
	catalog, err := service.BuiltinCatalog()
	if err != nil {
		t.Fatal(err)
	}
	if err = SyncCatalog(ctx, db, catalog, rt.Skills.Assets); err != nil {
		t.Fatal(err)
	}
	secret := "fixture-only"
	b, err := rt.Channels.PutProvider(ctx, w, actor, employee, "dingtalk", service.ChannelPut{
		AppID: "ding_trigger_default", AppSecret: &secret, Enabled: true, History: service.ChannelHistory{Limit: 20}, Access: service.ChannelAccess{Mode: "all"},
	})
	if err != nil {
		t.Fatal(err)
	}
	reviewExec(t, db, `UPDATE platform_channel_bindings SET external_tenant_id=app_id,bot_open_id=app_id,identity_verified_generation=connection_generation WHERE id=$1`, b.ID)
	snap := takeChannelDefaultSnapshot(t, db, service.WithTriggerExecution(ctx, g), w, "", employee)
	if len(snap.Accounts) != 0 {
		t.Fatalf("DingTalk trigger unexpectedly received business tools: %+v", snap.Accounts)
	}
}

func takeChannelDefaultSnapshot(t *testing.T, db *sql.DB, ctx context.Context, w, actor, employee string) service.ExecutionCapabilities {
	t.Helper()
	tx, err := db.BeginTx(ctx, nil)
	if err != nil {
		t.Fatal(err)
	}
	defer func() {
		if err := tx.Rollback(); err != nil && !errors.Is(err, sql.ErrTxDone) {
			t.Error(err)
		}
	}()
	v, err := SnapshotCapabilities(ctx, tx, w, actor, employee)
	if err != nil {
		t.Fatal(err)
	}
	if err = tx.Commit(); err != nil {
		t.Fatal(err)
	}
	return v
}
