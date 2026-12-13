package repository

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"slices"
	"strings"
	"testing"
	"time"

	managerrepo "github.com/unrealm-ai/kikoteam/backend/internal/manager/repository"
	manager "github.com/unrealm-ai/kikoteam/backend/internal/manager/service"
	"github.com/unrealm-ai/kikoteam/backend/internal/platform/controller"
	"github.com/unrealm-ai/kikoteam/backend/internal/platform/service"
)

type channelPluginProbe func(service.Plugin, string) []service.MCPTool

func (p channelPluginProbe) Probe(_ context.Context, def service.Plugin, credential string) ([]service.MCPTool, error) {
	return p(def, credential), nil
}

func TestFeishuChannelUsesBoundRobotForCLIOnly(t *testing.T) {
	db, _, _, w, actor, employee, _ := managerFixture(t)
	ctx := t.Context()
	rt := runtimeCapabilityServices(t, db)
	rt.Channels = &service.ChannelService{Store: NewChannelStore(db), Secret: []byte(strings.Repeat("c", 32))}
	catalog, err := service.BuiltinCatalog()
	if err != nil {
		t.Fatal(err)
	}
	if err = SyncCatalog(ctx, db, catalog, rt.Skills.Assets); err != nil {
		t.Fatal(err)
	}
	_, err = rt.Packages.Create(ctx, w, actor, employee, service.PackageCreate{
		Name: "Independent Feishu package", Plugins: []service.PackagePlugin{{PluginID: service.CatalogID("plugin", "feishu")}},
	})
	if err != nil {
		t.Fatal(err)
	}
	if _, err = rt.Channels.EnsureBusinessPackage(ctx, w, actor, employee, "feishu"); err == nil {
		t.Fatal("package was created without a channel binding")
	}
	const oldSecret = "synthetic-robot-only"
	secret := oldSecret
	app := map[string]string{"feishu": "cli_channel_package", "dingtalk": "ding_channel_package", "wecom": "wecom_channel_package"}
	var feishu service.ChannelBinding
	for _, provider := range []string{"feishu", "dingtalk", "wecom"} {
		b, e := rt.Channels.PutProvider(ctx, w, actor, employee, provider, service.ChannelPut{
			AppID: app[provider], AppSecret: &secret, Enabled: true, History: service.ChannelHistory{Limit: 20}, Access: service.ChannelAccess{Mode: "all"},
		})
		if e != nil {
			t.Fatal(e)
		}
		if pkg, e := rt.Packages.Get(ctx, w, actor, employee, service.ChannelPackageID(w, employee, provider, b.IdentityEpoch)); e == nil {
			t.Fatalf("%s still has an auto-generated package: %+v", provider, pkg)
		}
		_, e = rt.Channels.EnsureBusinessPackage(ctx, w, actor, employee, provider)
		var denied *service.Error
		if !errors.As(e, &denied) || denied.Status != http.StatusConflict {
			t.Fatalf("%s manual package creation should return conflict: %v", provider, e)
		}
		if provider == "feishu" {
			feishu = b
		}
	}
	if err = rt.Channels.Apply(ctx, feishu.ID, service.ChannelApplied{
		Generation: feishu.Generation, Revision: feishu.Revision, RulesVersion: feishu.RulesVersion, Status: "connected", ObservedTenantID: "tenant-synthetic", ObservedBotID: "ou_employee_bot",
	}); err != nil {
		t.Fatal(err)
	}
	rt.Plugins.Probe = channelPluginProbe(func(service.Plugin, string) []service.MCPTool {
		t.Fatal("retired Feishu bot MCP must not be probed")
		return nil
	})
	store := &managerrepo.Store{DB: db, SnapshotCapabilities: SnapshotCapabilities}
	managerSvc := &manager.Service{Store: store}
	conv, err := managerSvc.CreateConversation(ctx, w, actor, manager.CreateConversation{AgentID: employee})
	if err != nil {
		t.Fatal(err)
	}
	open := func() (string, *service.ExecutionCapabilities) {
		t.Helper()
		public, _, err := managerSvc.CreateSession(ctx, w, actor, "", manager.CreateSession{ConversationID: conv.ID, Mode: "task"})
		if err != nil {
			t.Fatal(err)
		}
		session, err := store.Session(ctx, w, actor, public.ID)
		if err != nil {
			t.Fatal(err)
		}
		snapshot := session.Configuration.Capabilities
		raw, err := json.Marshal(snapshot)
		if err != nil || len(snapshot.Accounts) != len(service.ChannelBusinessPlugins("feishu")) || slices.ContainsFunc(snapshot.Accounts, func(p service.RuntimeAccountPin) bool { return p.ChannelBindingID != feishu.ID || !p.ChannelDefault }) || strings.Contains(string(raw), secret) {
			t.Fatal("incorrect or unsafe credential reference")
		}
		var count int
		if err = db.QueryRowContext(ctx, `SELECT count(*) FROM platform_plugin_connections WHERE workspace_id=$1 AND plugin_id=$2`, w, snapshot.Accounts[0].PluginID).Scan(&count); err != nil || count != 0 {
			t.Fatalf("channel login duplicated plugin credentials: %d %v", count, err)
		}
		return session.ID, snapshot
	}
	original, snapshot := open()
	documentPlugin := service.CatalogID("plugin", "feishu")
	// Historical default packages can migrate into the same direct fallback.
	legacy := service.NewChannelBusinessPackage(feishu)
	for _, pin := range snapshot.Accounts {
		legacy.Plugins = append(legacy.Plugins, service.PackagePlugin{PluginID: pin.PluginID, VersionID: pin.PluginVersionID})
	}
	if err := rt.Packages.Store.WithWorkspace(ctx, w, func(tx service.PackageTx) error { return tx.Save(ctx, legacy, true) }); err != nil {
		t.Fatal(err)
	}
	_, pristine := open()
	if slices.ContainsFunc(pristine.Packages, func(p service.CapabilityPackage) bool { return p.ID == legacy.ID }) {
		t.Fatal("pristine Feishu package did not become a direct default")
	}
	if got, err := rt.ResolveCatalog(ctx, w, actor, employee, snapshot, original); err != nil || len(got.Plugins) != 0 {
		t.Fatalf("default Feishu bot still entered the MCP catalogue: %v", err)
	}
	if got, err := rt.Resolve(ctx, w, actor, employee, snapshot.ForPlugin(documentPlugin), original, true); err != nil || len(got.Plugins) != 0 {
		t.Fatalf("old bot MCP call still resolves: %v", err)
	}
	bound, credential, err := rt.Channels.FeishuCLIBinding(ctx, w, employee, nil)
	if err != nil || credential != "" || !rt.FeishuCLIEligible(ctx, w, employee, bound) {
		t.Fatalf("verified Feishu bot did not become eligible for CLI: %v", err)
	}
	if _, credential, err := rt.Channels.FeishuCLIBinding(ctx, w, employee, &bound); err != nil || credential != oldSecret {
		t.Fatal("CLI relay did not resolve the original bot", err)
	}
	secret = "synthetic-rotated-robot"
	updated, err := rt.Channels.Put(ctx, w, actor, employee, service.ChannelPut{
		Version: feishu.Revision, AppID: feishu.AppID, AppSecret: &secret, Enabled: true, History: service.ChannelHistory{Limit: 20}, Access: service.ChannelAccess{Mode: "all"},
	})
	if err != nil {
		t.Fatal(err)
	}
	if _, _, err = rt.Channels.FeishuCLIBinding(ctx, w, employee, &bound); err == nil {
		t.Fatal("old CLI binding used rotated credentials")
	}
	_, pinned := open()
	next, _, err := rt.Channels.FeishuCLIBinding(ctx, w, employee, nil)
	if err != nil || next.Generation == bound.Generation {
		t.Fatal("rotation did not invalidate the previous CLI generation", err)
	}
	if _, credential, err := rt.Channels.FeishuCLIBinding(ctx, w, employee, &next); err != nil || credential != secret {
		t.Fatal("new CLI authorization did not use the current credentials", err)
	}
	_, err = rt.Channels.Put(ctx, w, actor, employee, service.ChannelPut{
		Version: updated.Revision, AppID: updated.AppID, Enabled: false, History: service.ChannelHistory{Limit: 20}, Access: service.ChannelAccess{Mode: "all"},
	})
	if err != nil {
		t.Fatal(err)
	}
	if _, _, err = rt.Channels.FeishuCLIBinding(ctx, w, employee, &next); err == nil {
		t.Fatal("disabled robot remained usable")
	}
	current, err := rt.Channels.Get(ctx, w, actor, employee)
	if err != nil {
		t.Fatal(err)
	}
	oldID := service.ChannelPackageID(w, employee, "feishu", feishu.IdentityEpoch)
	oldPackage, err := rt.Packages.Get(ctx, w, actor, employee, oldID)
	if err != nil || !oldPackage.Enabled || oldPackage.ChannelRetired {
		t.Fatal("disabling a binding changed the package itself", err)
	}
	oldName := "Old private test package"
	turnOffTrigger := false
	if _, err = rt.Packages.Update(ctx, w, actor, employee, oldID, service.PackagePatch{
		Version: oldPackage.Version, Name: &oldName, TriggerScope: &service.PackageTriggerScope{Mode: "all", Enabled: &turnOffTrigger},
	}); err != nil {
		t.Fatal(err)
	}
	secret = "synthetic-new-app"
	newBinding, err := rt.Channels.Put(ctx, w, actor, employee, service.ChannelPut{
		Version: current.Revision, AppID: "cli_new_bot", AppSecret: &secret, Enabled: true,
		History: service.ChannelHistory{Limit: 20}, Access: service.ChannelAccess{Mode: "all"},
	})
	if err != nil {
		t.Fatal(err)
	}
	newID := service.ChannelPackageID(w, employee, "feishu", newBinding.IdentityEpoch)
	oldPackage, err = rt.Packages.Get(ctx, w, actor, employee, oldID)
	if err != nil || oldPackage.Enabled || !oldPackage.ChannelRetired || oldPackage.Name != oldName {
		t.Fatal("rebind failed to retire and preserve the old package", err)
	}
	turnedOn := true
	if _, err = rt.Packages.Update(ctx, w, actor, employee, oldID, service.PackagePatch{Version: oldPackage.Version, Enabled: &turnedOn}); err == nil {
		t.Fatal("retired package could be enabled again")
	}
	if _, err := rt.Packages.Get(ctx, w, actor, employee, newID); err == nil || newID == oldID ||
		newBinding.ID != feishu.ID || newBinding.IdentityEpoch != feishu.IdentityEpoch+1 {
		t.Fatal("new identity created a package or failed to rotate the identity", err)
	}
	if err = rt.Channels.Apply(ctx, newBinding.ID, service.ChannelApplied{
		Generation: newBinding.Generation, RulesVersion: newBinding.RulesVersion, Revision: newBinding.Revision,
		Status: "connected", ObservedTenantID: "tenant-synthetic", ObservedBotID: "ou_replacement_bot",
	}); err != nil {
		t.Fatal(err)
	}
	if _, _, err = rt.Channels.FeishuCLIBinding(ctx, w, employee, &next); err == nil {
		t.Fatal("old CLI request silently switched to a replacement robot")
	}
	for _, pin := range pinned.Accounts {
		if pin.SourceRevision == newBinding.IdentityEpoch {
			t.Fatal("old snapshot acquired a new bot")
		}
	}
}

func TestChannelBusinessPackageLegacyButtonAndRelayRevocation(t *testing.T) {
	api, b, actor, refs := sharingFixture(t)
	db := api.Store.(*GroupSharingStore).DB
	ctx := t.Context()
	rt := runtimeCapabilityServices(t, db)
	rt.Channels = &service.ChannelService{Store: NewChannelStore(db), Secret: []byte(strings.Repeat("d", 32))}
	catalog, err := service.BuiltinCatalog()
	if err != nil {
		t.Fatal(err)
	}
	if err = SyncCatalog(ctx, db, catalog, rt.Skills.Assets); err != nil {
		t.Fatal(err)
	}
	path := "/api/v1/workspaces/" + b.WorkspaceID + "/agents/" + b.AgentID + "/channels/feishu/capability-package"
	const sessionKey = "business-package-http"
	auth := &AuthStore{DB: db}
	if err := auth.CreateSession(ctx, service.HashToken(sessionKey), actor, time.Now().Add(time.Hour)); err != nil {
		t.Fatal(err)
	}
	server := (&controller.Server{Auth: &service.AuthService{Store: auth}, Channels: rt.Channels}).Handler()
	req := func(withCSRF bool) *httptest.ResponseRecorder {
		t.Helper()
		r := httptest.NewRequest(http.MethodPost, path, nil)
		r.AddCookie(&http.Cookie{Name: "kiko_session", Value: sessionKey})
		if withCSRF {
			r.Header.Set("X-CSRF-Protection", "1")
		}
		resp := httptest.NewRecorder()
		server.ServeHTTP(resp, r)
		return resp
	}
	if r := req(false); r.Code != http.StatusForbidden {
		t.Fatalf("missing CSRF accepted: %d", r.Code)
	}
	for range 2 {
		r := req(true)
		if r.Code != http.StatusConflict || !strings.Contains(r.Body.String(), "channel_package_unavailable") {
			t.Fatalf("deprecated button did not return conflict: %d %s", r.Code, r.Body.String())
		}
	}
	id, input := sharingTask(t, db, b, refs[0])
	store := &managerrepo.Store{DB: db}
	var version string
	plugin := service.CatalogID("plugin", "feishu")
	if err = db.QueryRowContext(ctx, `SELECT current_version_id FROM platform_plugins WHERE id=$1`, plugin).Scan(&version); err != nil {
		t.Fatal(err)
	}
	digest := "fixture-schema"
	call := manager.CapabilityCall{
		ID: service.NewID(), NativeID: "relay:approved", InputID: input, PluginID: plugin, VersionID: &version,
		AccountID: &b.ID, AccountVersion: &b.Generation, SourceRevision: b.IdentityEpoch, SchemaDigest: &digest,
		Tool: "fetch-doc", Status: "authorized", Source: service.ChannelPluginSource,
	}
	if err = store.RecordCapabilityCall(ctx, id, call); err != nil {
		t.Fatal(err)
	}
	if err = store.FinishRelayCall(ctx, id, call.ID, "succeeded"); err != nil {
		t.Fatal(err)
	}
	reviewExec(t, db, `UPDATE platform_channel_bindings SET enabled=false WHERE id=$1`, b.ID)
	call.ID, call.NativeID = service.NewID(), "relay:revoked"
	if err = store.RecordCapabilityCall(ctx, id, call); err == nil {
		t.Fatal("last-step relay accepted a revoked bot reference")
	}
}
