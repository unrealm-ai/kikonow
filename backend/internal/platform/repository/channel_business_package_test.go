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

func TestChannelBusinessPackagesUseBoundRobot(t *testing.T) {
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
	manual, err := rt.Packages.Create(ctx, w, actor, employee, service.PackageCreate{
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
		pkg, e := rt.Packages.Get(ctx, w, actor, employee, service.ChannelPackageID(w, employee, provider, b.IdentityEpoch))
		if provider != "feishu" {
			if e == nil {
				t.Fatalf("%s still has an auto-generated package: %+v", provider, pkg)
			}
			_, e = rt.Channels.EnsureBusinessPackage(ctx, w, actor, employee, provider)
			var denied *service.Error
			if !errors.As(e, &denied) || denied.Status != http.StatusConflict {
				t.Fatalf("%s manual package creation should return conflict: %v", provider, e)
			}
			continue
		}
		if e != nil || pkg.ChannelProvider != provider || pkg.ID == manual.ID || !pkg.ConversationScope.Private.Enabled || !pkg.ConversationScope.Group.Enabled || pkg.TriggerScope.Enabled != nil && !*pkg.TriggerScope.Enabled {
			t.Fatalf("%s failed default package: %+v %v", provider, pkg, e)
		}
		if len(pkg.Plugins) != len(service.ChannelBusinessPlugins(provider)) {
			t.Fatalf("%s default contains incompatible plugins: %+v", provider, pkg.Plugins)
		}
		reopened, e := rt.Channels.EnsureBusinessPackage(ctx, w, actor, employee, provider)
		if e != nil || reopened.Created || reopened.ID != pkg.ID {
			t.Fatalf("%s button duplicated existing package: %+v %v", provider, reopened, e)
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
	seen := 0
	rt.Plugins.Probe = channelPluginProbe(func(def service.Plugin, credential string) []service.MCPTool {
		seen++
		var parsed map[string]string
		if err := json.Unmarshal([]byte(credential), &parsed); err != nil || parsed["app_id"] != app["feishu"] || parsed["app_secret"] != secret || def.ID != service.CatalogID("plugin", "feishu") {
			t.Fatal("connector did not receive the pinned binding's synthetic credentials")
		}
		return append([]service.MCPTool{
			{Name: "fetch-doc", InputSchema: json.RawMessage(`{"type":"object"}`), SchemaDigest: "read-synthetic"},
			{Name: "delete-doc", InputSchema: json.RawMessage(`{"type":"object"}`), SchemaDigest: "not-allowed"},
		}, def.ChannelBusinessTools...)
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
		if err != nil || len(snapshot.Accounts) != len(service.ChannelBusinessPlugins("feishu")) || slices.ContainsFunc(snapshot.Accounts, func(p service.RuntimeAccountPin) bool { return p.ChannelBindingID != feishu.ID }) || strings.Contains(string(raw), secret) {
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
	got, err := rt.ResolveCatalog(ctx, w, actor, employee, snapshot, original)
	doc := slices.IndexFunc(got.Plugins, func(v service.RuntimePlugin) bool { return v.PluginID == documentPlugin })
	if err != nil || len(got.Plugins) != len(service.ChannelBusinessPlugins("feishu")) || doc < 0 || seen != 1 {
		t.Fatalf("eligible binding failed to load the document plugin: %d %v", seen, err)
	}
	assertChannelDocumentTools(t, got.Plugins[doc].Tools)
	if _, err = rt.ResolveCatalog(ctx, w, actor, employee, snapshot, original); err != nil || seen != 1 {
		t.Fatalf("unchanged channel catalogue triggered a second upstream probe: %d %v", seen, err)
	}
	if _, err = rt.Resolve(ctx, w, actor, employee, snapshot.ForPlugin(documentPlugin), original, true); err != nil || seen != 2 {
		t.Fatalf("relay failed to verify tool before sending: %d %v", seen, err)
	}
	secret = "synthetic-rotated-robot"
	updated, err := rt.Channels.Put(ctx, w, actor, employee, service.ChannelPut{
		Version: feishu.Revision, AppID: feishu.AppID, AppSecret: &secret, Enabled: true, History: service.ChannelHistory{Limit: 20}, Access: service.ChannelAccess{Mode: "all"},
	})
	if err != nil {
		t.Fatal(err)
	}
	got, err = rt.Resolve(ctx, w, actor, employee, snapshot, original, true)
	if err != nil || len(got.Plugins) != 0 || seen != 2 {
		t.Fatalf("old capability used rotated credentials: %d %v", seen, err)
	}
	next, pinned := open()
	got, err = rt.ResolveCatalog(ctx, w, actor, employee, pinned, next)
	if err != nil || len(got.Plugins) != len(service.ChannelBusinessPlugins("feishu")) || seen != 3 {
		t.Fatalf("new capability did not use current credentials: %d %v", seen, err)
	}
	_, err = rt.Channels.Put(ctx, w, actor, employee, service.ChannelPut{
		Version: updated.Revision, AppID: updated.AppID, Enabled: false, History: service.ChannelHistory{Limit: 20}, Access: service.ChannelAccess{Mode: "all"},
	})
	if err != nil {
		t.Fatal(err)
	}
	got, err = rt.Resolve(ctx, w, actor, employee, pinned, next, true)
	if err != nil || len(got.Plugins) != 0 || seen != 3 {
		t.Fatalf("disabled robot remained usable: %d %v", seen, err)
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
	newPackage, err := rt.Packages.Get(ctx, w, actor, employee, newID)
	if err != nil || newID == oldID || newBinding.ID != feishu.ID || newBinding.IdentityEpoch != feishu.IdentityEpoch+1 ||
		!newPackage.Enabled || newPackage.ChannelRetired || newPackage.Name == oldName ||
		newPackage.TriggerScope.Enabled != nil && !*newPackage.TriggerScope.Enabled {
		t.Fatal("new identity failed to get a separate default package", err)
	}
	reopened, err := rt.Channels.EnsureBusinessPackage(ctx, w, actor, employee, "feishu")
	if err != nil || reopened.ID != newID || reopened.Created {
		t.Fatal("button did not return the new identity's package", err)
	}
	if err = rt.Channels.Apply(ctx, newBinding.ID, service.ChannelApplied{
		Generation: newBinding.Generation, RulesVersion: newBinding.RulesVersion, Revision: newBinding.Revision,
		Status: "connected", ObservedTenantID: "tenant-synthetic", ObservedBotID: "ou_replacement_bot",
	}); err != nil {
		t.Fatal(err)
	}
	got, err = rt.Resolve(ctx, w, actor, employee, pinned, next, true)
	if err != nil || len(got.Plugins) != 0 || seen != 3 {
		t.Fatal("old execution silently switched to the replacement robot", err)
	}

}

func assertChannelDocumentTools(t *testing.T, tools []service.MCPTool) {
	t.Helper()
	want := []string{
		"fetch-doc", "feishu_create_document", "feishu_get_document_metadata",
		"feishu_list_document_blocks", "feishu_append_document_text", "feishu_update_document_text",
	}
	seen := make([]string, 0, len(tools))
	for _, tool := range tools {
		seen = append(seen, tool.Name)
	}
	slices.Sort(seen)
	slices.Sort(want)
	if !slices.Equal(seen, want) {
		t.Fatalf("expected only the allowed remote and pinned authored tools, got %v", seen)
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
		if r.Code != http.StatusOK {
			t.Fatalf("button failed: %d %s", r.Code, r.Body.String())
		}
		var out service.ChannelPackageResult
		if json.Unmarshal(r.Body.Bytes(), &out) != nil || out.Empty || out.ID != service.ChannelPackageID(b.WorkspaceID, b.AgentID, "feishu", b.IdentityEpoch) {
			t.Fatal("button did not fill the expected binding's package")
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
