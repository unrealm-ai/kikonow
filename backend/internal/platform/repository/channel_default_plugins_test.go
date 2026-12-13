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

func TestBoundChannelDefaultsDoNotCreatePackagesAndUseOnlyVerifiedBot(t *testing.T) {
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
	// Only one supported tool is exposed by the synthetic official discovery.
	doc := service.CatalogID("plugin", "wecom-docs")
	var probeCalls int
	rt.Plugins.Probe = channelPluginProbe(func(def service.Plugin, credential string) []service.MCPTool {
		probeCalls++
		var parsed map[string]string
		if err := json.Unmarshal([]byte(credential), &parsed); err != nil || parsed["app_id"] != "ww_bound_test" || parsed["app_secret"] != "bound-wecom-only" {
			t.Fatal("discovery did not get the exact bound bot credentials")
		}
		if def.ID == doc {
			return []service.MCPTool{
				def.ChannelBusinessTools[0],
				{Name: "wecom_not_in_contract", InputSchema: json.RawMessage(`{"type":"object"}`), SchemaDigest: "synthetic"},
			}
		}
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
	const want = 6 // Only WeCom exposes bound-channel MCP plugins.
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
	v, err := rt.ResolveCatalog(ctx, w, actor, employee, &snapshot, session.ID)
	var wecomDoc *service.RuntimePlugin
	for i := range v.Plugins {
		if v.Plugins[i].PluginID == doc {
			wecomDoc = &v.Plugins[i]
		}
	}
	if err != nil || wecomDoc == nil || len(wecomDoc.Tools) != 1 || wecomDoc.Tools[0].Name == "wecom_not_in_contract" ||
		len(v.Plugins) != 1 || len(v.PackageSummaries) != 0 {
		t.Fatalf("incorrect vendor-filtered tool catalogue: %v, %d plugins, %v", err, len(v.Plugins), v.Problems)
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
	if plugin, err := rt.Resolve(ctx, w, actor, employee, snapshot.ForPlugin(doc), session.ID, true); err != nil || len(plugin.Plugins) != 1 {
		t.Fatalf("direct relay could not rediscover its pinned tool: %v %v", err, plugin.Problems)
	}
	if probeCalls != len(service.ChannelDefaultBusinessPlugins("wecom"))+1 {
		t.Fatalf("unexpected number of WeCom probes: %d", probeCalls)
	}
	reviewExec(t, db, `UPDATE platform_channel_bindings SET enabled=false WHERE id=$1`, wecom.ID)
	if plugin, err := rt.Resolve(ctx, w, actor, employee, snapshot.ForPlugin(doc), session.ID, true); err != nil || len(plugin.Plugins) != 0 {
		t.Fatal("old direct pin remained usable after disabling the binding", err)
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
	if old, err := rt.Resolve(ctx, w, actor, employee, &snapshot, session.ID, true); err != nil || len(old.Plugins) != 0 {
		t.Fatal("old direct snapshot borrowed the replacement binding", err)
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
