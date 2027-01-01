package repository

import (
	"errors"
	"net/http"
	"slices"
	"testing"

	managerrepo "github.com/unrealm-ai/kikonow/backend/internal/manager/repository"
	manager "github.com/unrealm-ai/kikonow/backend/internal/manager/service"
	"github.com/unrealm-ai/kikonow/backend/internal/platform/integration"
	"github.com/unrealm-ai/kikonow/backend/internal/platform/service"
)

func TestCLISkillConflictIsTransactionalAndIsolated(t *testing.T) {
	ctx := t.Context()
	db, models, w, actor := modelFixture(t)
	model := saveTestModel(t, models, w, actor)
	employee, err := (&service.AgentService{Store: NewAgentStore(db)}).Create(ctx, w, actor, service.AgentCreate{Name: "CLI", ModelProfileID: model.ID})
	if err != nil {
		t.Fatal(err)
	}
	agent := employee.ID
	rt := runtimeCapabilityServices(t, db)
	rt.Plugins.CLIProviders = integration.CLIProviders(&http.Client{Transport: &cliFixture{}})
	rt.Plugins.Probe = &runtimeProbe{}
	catalog, err := service.BuiltinCatalog()
	if err != nil {
		t.Fatal(err)
	}
	if err = SyncCatalog(ctx, db, catalog, rt.Skills.Assets); err != nil {
		t.Fatal(err)
	}
	official := func(key string) service.PackagePlugin {
		t.Helper()
		p, e := rt.Plugins.Get(ctx, w, actor, service.CatalogID("plugin", key))
		if e != nil {
			t.Fatal(e)
		}
		return service.PackagePlugin{PluginID: p.ID, VersionID: p.VersionID}
	}
	gh, media := official("github-cli"), official("ffmpeg")
	mcp, err := rt.Plugins.Create(ctx, w, actor, service.PluginCreate{Name: "Remote", Endpoint: "https://example.test/mcp", AuthType: "bearer"})
	if err != nil {
		t.Fatal(err)
	}
	connect := func(p service.PackagePlugin, version int64) error {
		t.Helper()
		secret := fakePAT
		_, e := rt.Plugins.PutAccount(ctx, w, actor, agent, p.PluginID, service.PluginAccountPut{Name: "Account", PluginVersionID: p.VersionID, Secret: &secret, Version: version})
		return e
	}
	remote := service.PackagePlugin{PluginID: mcp.ID, VersionID: mcp.VersionID}
	for _, pin := range []service.PackagePlugin{gh, remote} {
		if err = connect(pin, 0); err != nil {
			t.Fatal(err)
		}
	}
	publish := func(name string, prev service.Skill) service.Skill {
		t.Helper()
		imp, e := rt.Skills.Import(ctx, w, actor, service.SkillImportRequest{Source: "manual", Name: name, Description: "Local files", Body: "Local"})
		if e != nil {
			t.Fatal(e)
		}
		req := service.SkillPublish{ImportID: imp.ID, Version: prev.Version}
		if prev.ID == "" {
			req.Name = "Local"
		}
		s, e := rt.Skills.Publish(ctx, w, actor, prev.ID, req)
		if e != nil {
			t.Fatal(e)
		}
		return s
	}
	conflict := func(e error) {
		t.Helper()
		if p, ok := errors.AsType[*service.Error](e); !ok || p.Code != "cli_skill_conflict" || p.Status != 409 {
			t.Fatalf("expected CLI Skill conflict, got %v", e)
		}
	}
	v1 := publish("local-files", service.Skill{})
	local, err := rt.Packages.Create(ctx, w, actor, agent, service.PackageCreate{Name: "Local", Skills: []service.PackageSkill{{SkillID: v1.ID, VersionID: v1.CurrentVersionID}}})
	if err != nil {
		t.Fatal(err)
	}
	plugins := service.PackageCreate{Name: "Tools", Plugins: []service.PackagePlugin{gh, media, remote}}
	if _, err = rt.Packages.Create(ctx, w, actor, agent, plugins); err != nil {
		t.Fatal(err)
	}
	v2 := publish("github-files", v1)
	conflict(rt.Packages.Upgrade(ctx, w, actor, agent, service.ResourceUpgrade{Kind: "skill", ResourceID: v1.ID, FromVersionID: v1.CurrentVersionID, ToVersionID: v2.CurrentVersionID}))
	current, err := rt.Packages.Get(ctx, w, actor, agent, local.ID)
	if err != nil || current.Version != local.Version || current.Skills[0].VersionID != v1.CurrentVersionID {
		t.Fatal("upgrade did not roll back", err)
	}
	// Simulate a historical binding that predates write-time validation.
	if _, err = db.ExecContext(ctx, "UPDATE platform_capability_package_skills SET version_id=$2 WHERE package_id=$1", local.ID, v2.CurrentVersionID); err != nil {
		t.Fatal(err)
	}
	conflict(connect(gh, 1))
	_, err = rt.Packages.Create(ctx, w, actor, agent, service.PackageCreate{Name: "Duplicate", Plugins: []service.PackagePlugin{gh}})
	conflict(err)
	store := &managerrepo.Store{DB: db, SnapshotCapabilities: SnapshotCapabilities}
	svc := &manager.Service{Store: store}
	c, err := svc.CreateConversation(ctx, w, actor, manager.CreateConversation{AgentID: agent})
	if err != nil {
		t.Fatal(err)
	}
	task, _, err := svc.CreateSession(ctx, w, actor, "", manager.CreateSession{ConversationID: c.ID, Mode: "task"})
	if err != nil {
		t.Fatal(err)
	}
	session, err := store.Session(ctx, w, actor, task.ID)
	if err != nil {
		t.Fatal(err)
	}
	out, err := rt.Resolve(ctx, w, actor, agent, session.Configuration.Capabilities, task.ID, true)
	if err != nil || len(out.CLIAccounts) != 0 || len(out.Plugins) != 1 || out.Plugins[0].PluginID != mcp.ID ||
		!slices.Equal(out.Problems, []string{"cli_skill_conflict:" + gh.PluginID}) || len(out.Skills) != 2 ||
		!slices.ContainsFunc(out.Skills, func(s service.RuntimeSkill) bool { return s.VersionID == v2.CurrentVersionID }) ||
		!slices.ContainsFunc(out.Skills, func(s service.RuntimeSkill) bool { return s.Name == "ffmpeg-media" }) {
		t.Fatalf("skills=%d accounts=%d mcp=%d problems=%v err=%v", len(out.Skills), len(out.CLIAccounts), len(out.Plugins), out.Problems, err)
	}

	// Pin the older version under its different technical name. The Skill ID
	// alone must still prevent mixing versions, including between bundles.
	pinBundle := func(plugin service.PackagePlugin, skill service.Skill) {
		t.Helper()
		_, e := db.ExecContext(ctx, `UPDATE platform_plugin_versions SET cli_definition=jsonb_set(cli_definition,'{pins}',
			jsonb_build_array(jsonb_build_object('skill_id',$2::text,'version_id',$3::text))) WHERE id=$1`, plugin.VersionID, skill.ID, skill.CurrentVersionID)
		if e != nil {
			t.Fatal(e)
		}
	}
	pinBundle(gh, v1)
	conflict(connect(gh, 1))
	enabled := false
	disabled, err := rt.Packages.Update(ctx, w, actor, agent, local.ID, service.PackagePatch{Version: local.Version, Enabled: &enabled})
	if err != nil {
		t.Fatal(err)
	}
	enabled = true
	_, err = rt.Packages.Update(ctx, w, actor, agent, local.ID, service.PackagePatch{Version: disabled.Version, Enabled: &enabled})
	conflict(err)
	pinBundle(media, v2)
	out, err = rt.Resolve(ctx, w, actor, agent, session.Configuration.Capabilities, task.ID, true)
	if err != nil || len(out.Plugins) != 1 || len(out.CLIAccounts)+len(out.Skills) != 0 ||
		!slices.Contains(out.Problems, "cli_skill_conflict:"+gh.PluginID) || !slices.Contains(out.Problems, "cli_skill_conflict:"+media.PluginID) {
		t.Fatalf("conflicting bundles were not both isolated: %v %v", out.Problems, err)
	}
}

func TestCLIPackageAndConnectionRevocation(t *testing.T) {
	ctx := t.Context()
	db, models, w, actor := modelFixture(t)
	model := saveTestModel(t, models, w, actor)
	employee, err := (&service.AgentService{Store: NewAgentStore(db)}).Create(ctx, w, actor, service.AgentCreate{Name: "CLI", ModelProfileID: model.ID})
	if err != nil {
		t.Fatal(err)
	}
	rt := runtimeCapabilityServices(t, db)
	rt.Plugins.CLIProviders = integration.CLIProviders(&http.Client{Transport: &cliFixture{}})
	catalog, err := service.BuiltinCatalog()
	if err != nil {
		t.Fatal(err)
	}
	if err = SyncCatalog(ctx, db, catalog, rt.Skills.Assets); err != nil {
		t.Fatal(err)
	}
	gh, err := rt.Plugins.Get(ctx, w, actor, service.CatalogID("plugin", "github-cli"))
	if err != nil || gh.CLI == nil || len(gh.CLI.Pins) != 1 || gh.CLI.Auth.Provider != "github_pat" || gh.SharedConnectionState != "" {
		t.Fatal("missing CLI metadata", err)
	}
	pin := service.PackagePlugin{PluginID: gh.ID, VersionID: gh.VersionID}
	create := func(req service.PackageCreate) service.CapabilityPackage {
		t.Helper()
		p, e := rt.Packages.Create(ctx, w, actor, employee.ID, req)
		if e != nil {
			t.Fatal(e)
		}
		return p
	}
	snapshot := func() *service.ExecutionCapabilities {
		t.Helper()
		tx, e := db.BeginTx(ctx, nil)
		if e != nil {
			t.Fatal(e)
		}
		defer func() { _ = tx.Rollback() }() //nolint:errcheck // Read-only fixture.
		snap, e := SnapshotCapabilities(ctx, tx, w, actor, employee.ID)
		if e != nil {
			t.Fatal(e)
		}
		return &snap
	}
	check := func(snap *service.ExecutionCapabilities, skillCount, accountCount int) string {
		t.Helper()
		out, e := rt.ResolveCatalog(ctx, w, actor, employee.ID, snap, service.NewID())
		if e != nil || len(out.Plugins) != 0 || len(out.Skills) != skillCount || len(out.CLIAccounts) != accountCount {
			t.Fatalf("skills=%d accounts=%d mcp=%d err=%v", len(out.Skills), len(out.CLIAccounts), len(out.Plugins), e)
		}
		return service.CLIAccountDigest(out.CLIAccounts)
	}
	a := create(service.PackageCreate{Name: "A", Plugins: []service.PackagePlugin{pin}})
	before := snapshot()
	check(before, 0, 0)
	secret := fakePAT
	account, err := rt.Plugins.PutAccount(ctx, w, actor, employee.ID, gh.ID, service.PluginAccountPut{Name: "GitHub", Secret: &secret, PluginVersionID: gh.VersionID})
	if err != nil {
		t.Fatal(err)
	}
	check(before, 0, 0)
	first := snapshot()
	digest := check(first, 1, 1)
	b := create(service.PackageCreate{Name: "B", Plugins: []service.PackagePlugin{pin}, Skills: gh.CLI.Pins})
	both := snapshot()
	if check(both, 1, 1) != digest {
		t.Fatal("duplicate grant was not merged")
	}
	issue := func(snap *service.ExecutionCapabilities, allowed bool) {
		t.Helper()
		env, e := rt.CLIEnvironment(ctx, w, actor, employee.ID, snap, digest, false)
		if allowed {
			if e != nil || len(env) != 1 || env["GH_TOKEN"] != fakePAT {
				t.Fatalf("unexpected CLI environment: %v", e)
			}
		} else if e == nil || len(env) != 0 {
			t.Fatal("stale authority was used")
		}
	}
	disable := func(p service.CapabilityPackage) {
		t.Helper()
		enabled := false
		if _, e := rt.Packages.Update(ctx, w, actor, employee.ID, p.ID, service.PackagePatch{Version: p.Version, Enabled: &enabled}); e != nil {
			t.Fatal(e)
		}
	}
	issue(before, false)
	issue(first, true)
	// Publish a different bundle while the old connection and package are pinned.
	for i := range catalog.Plugins {
		p := &catalog.Plugins[i]
		if p.Key == "github-cli" {
			p.Description += " v2"
			p.CLI.Skills = nil
			p.CLI.Pins = nil
		}
	}
	catalog.Revision++
	if err = SyncCatalog(ctx, db, catalog, rt.Skills.Assets); err != nil {
		t.Fatal(err)
	}
	resources, err := rt.ResolveCatalog(ctx, w, actor, employee.ID, first, service.NewID())
	if err != nil || len(resources.Skills) != 1 || resources.Skills[0].VersionID != gh.CLI.Pins[0].VersionID || len(resources.Problems) != 0 {
		t.Fatal("old Skill pin did not survive a new CLI release", err)
	}
	issue(first, true)
	disable(a)
	issue(first, false) // B was added after this input's admission.
	issue(both, true)
	if _, err = db.ExecContext(ctx, "UPDATE platform_plugin_versions SET cli_definition=jsonb_set(cli_definition,'{version}','\"incompatible\"') WHERE id=$1", gh.VersionID); err != nil {
		t.Fatal(err)
	}
	issue(both, false)
	resources, err = rt.ResolveCatalog(ctx, w, actor, employee.ID, both, service.NewID())
	if err != nil || len(resources.CLIAccounts) != 0 || len(resources.Problems) != 1 || resources.Problems[0] != "cli_version_incompatible:"+gh.ID {
		t.Fatal("incompatible CLI was not reported", err)
	}
	if _, err = db.ExecContext(ctx, "UPDATE platform_plugin_versions SET cli_definition=jsonb_set(cli_definition,'{version}',to_jsonb($2::text)) WHERE id=$1", gh.VersionID, gh.CLI.Version); err != nil {
		t.Fatal(err)
	}
	if err = rt.Plugins.RevokeAccount(ctx, w, actor, employee.ID, gh.ID, account.Version, gh.VersionID); err != nil {
		t.Fatal(err)
	}
	issue(both, false)
	check(both, 1, 0) // The independent Skill in B remains usable.
	disable(b)
	check(snapshot(), 0, 0)
}
