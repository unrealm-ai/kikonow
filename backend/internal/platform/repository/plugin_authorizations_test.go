package repository

import (
	"context"
	"errors"
	"os"
	"strings"
	"testing"

	"github.com/unrealm-ai/kikoteam/backend/internal/platform/service"
)

func TestNamedPluginAuthorizationsKeepEmployeesAndVersionsIndependent(t *testing.T) {
	ctx := context.Background()
	db, models, w, actor := modelFixture(t)
	model := saveTestModel(t, models, w, actor)
	agents := &service.AgentService{Store: NewAgentStore(db)}
	packages := &service.PackageService{Store: NewPackageStore(db)}
	plugins := &service.PluginService{Store: NewPluginStore(db), Secret: []byte(strings.Repeat("x", 40)), Probe: &runtimeProbe{}}
	packages.Plugins = plugins
	p, err := plugins.Create(ctx, w, actor, service.PluginCreate{Name: "Remote", Endpoint: "https://example.test/mcp", AuthType: "bearer"})
	if err != nil {
		t.Fatal(err)
	}
	v1 := p.VersionID
	create := func(name, version string) service.PluginAccount {
		t.Helper()
		key := name + "-fixture-key"
		a, err := plugins.PutAccount(ctx, w, actor, "", p.ID, service.PluginAccountPut{
			Name: name, PluginVersionID: version, Secret: &key, CreateAuthorization: true,
		})
		if err != nil || a.AuthorizationID == "" {
			t.Fatalf("create named authorization: %v", err)
		}
		return a
	}
	team := create("team", v1)
	employees := make([]string, 3)
	for i, name := range []string{"Reviewer", "Publisher", "Unassigned"} {
		employee, err := agents.Create(ctx, w, actor, service.AgentCreate{Name: name, ModelProfileID: model.ID})
		if err != nil {
			t.Fatal(err)
		}
		employees[i] = employee.ID
		if _, err = packages.Create(ctx, w, actor, employee.ID, service.PackageCreate{Name: "Remote", Plugins: []service.PackagePlugin{{PluginID: p.ID}}}); err != nil {
			t.Fatal(err)
		}
		if i < 2 {
			revision := int64(0)
			selected, err := plugins.ConnectionSource(ctx, w, actor, employee.ID, p.ID, v1, "workspace", &revision, team.AuthorizationID)
			if err != nil || selected.Account == nil || selected.Account.ID != team.ID {
				t.Fatalf("assign named authorization: %v", err)
			}
		}
	}
	unassigned, err := plugins.ConnectionSource(ctx, w, actor, employees[2], p.ID, v1, "", nil)
	if err != nil || unassigned.Account != nil {
		t.Fatalf("unassigned employee inherited a named authorization: %v", err)
	}
	description := "second version"
	p, err = plugins.Update(ctx, w, actor, p.ID, service.PluginPatch{Version: p.Version, Description: &description})
	if err != nil {
		t.Fatal(err)
	}
	other := create("other-team", p.VersionID)
	previousVersion, err := plugins.ConnectionSource(ctx, w, actor, employees[2], p.ID, v1, "workspace", &unassigned.Revision, other.AuthorizationID)
	if err != nil || previousVersion.Account == nil || previousVersion.Account.AuthorizationID != other.AuthorizationID || previousVersion.Account.PluginVersionID != v1 {
		t.Fatalf("cannot assign a compatible authorization to an independently pinned version: %v", err)
	}
	if err = packages.Upgrade(ctx, w, actor, employees[0], service.ResourceUpgrade{Kind: "plugin", ResourceID: p.ID, FromVersionID: v1, ToVersionID: p.VersionID}); err != nil {
		t.Fatal(err)
	}
	sel, err := plugins.ConnectionSource(ctx, w, actor, employees[0], p.ID, p.VersionID, "", nil)
	if err != nil || sel.Account == nil || sel.Account.AuthorizationID != team.AuthorizationID || sel.Account.ID == team.ID {
		t.Fatalf("version upgrade overwrote the selected authorization: %v", err)
	}
	// If another request already applied the version, an upgrade retry cannot
	// report that it also changed the shared account.
	stale := service.ResourceUpgrade{Kind: "plugin", ResourceID: p.ID, FromVersionID: v1, ToVersionID: p.VersionID, AuthorizationID: other.AuthorizationID}
	var conflict *service.Error
	if err = packages.Upgrade(ctx, w, actor, employees[0], stale); !errors.As(err, &conflict) || conflict.Code != "capability_version_conflict" {
		t.Fatalf("stale upgrade acknowledged a different account: %v", err)
	}
	accounts, err := plugins.SharedAccounts(ctx, w, actor)
	if err != nil || len(accounts) != 2 {
		t.Fatalf("expected two independent reusable authorizations: %v", err)
	}
	pin := service.RuntimeAccountPin{Source: "workspace", SourceRevision: sel.Revision, PluginID: p.ID,
		PluginVersionID: p.VersionID, ID: sel.Account.ID, Version: sel.Account.Version}
	off, err := plugins.ConnectionSource(ctx, w, actor, employees[0], p.ID, p.VersionID, "none", &sel.Revision)
	if err != nil || off.Account != nil {
		t.Fatalf("remove employee binding: %v", err)
	}
	if _, err = plugins.RuntimePlugin(ctx, w, actor, employees[0], pin, p.VersionID); err == nil {
		t.Fatal("removed employee kept its previous account pin")
	}
	publisher, err := plugins.ConnectionSource(ctx, w, actor, employees[1], p.ID, v1, "", nil)
	if err != nil || publisher.Account == nil || publisher.Account.AuthorizationID != team.AuthorizationID {
		t.Fatalf("removing one employee affected another employee: %v", err)
	}
	if err = packages.Upgrade(ctx, w, actor, employees[1], service.ResourceUpgrade{Kind: "plugin", ResourceID: p.ID, FromVersionID: v1, ToVersionID: p.VersionID, AuthorizationID: other.AuthorizationID}); err != nil {
		t.Fatal(err)
	}
	publisher, err = plugins.ConnectionSource(ctx, w, actor, employees[1], p.ID, p.VersionID, "", nil)
	if err != nil || publisher.Account == nil || publisher.AuthorizationID != other.AuthorizationID {
		t.Fatalf("upgrade did not select the explicitly requested authorization: %v", err)
	}
}

func TestPluginAuthorizationMigrationPreservesExistingCatalogues(t *testing.T) {
	for _, legacy := range []bool{false, true} {
		name := "main"
		if legacy {
			name = "pre-release"
		}
		t.Run(name, func(t *testing.T) { testPluginAuthorizationMigration(t, legacy) })
	}
}
func testPluginAuthorizationMigration(t *testing.T, legacy bool) {
	ctx := context.Background()
	base := "000174_plugin_credential_reuse.sql"
	if legacy {
		base = "000171_zzzz.sql"
	}
	db := workspaceTestDBThrough(t, base)
	if legacy {
		data, err := os.ReadFile("testdata/legacy_000172_plugin_credential_reuse.sql")
		if err != nil {
			t.Fatal(err)
		}
		if _, err = db.ExecContext(ctx, strings.Split(string(data), "-- +goose Down")[0]); err != nil {
			t.Fatal(err)
		}
		// A deployed pre-release has recorded 172 for the alias DDL. The upstream
		// CLI 172 must not be replayed by Goose. 174 repairs that gap explicitly.
		base = "000172_official_cli.sql"
	}
	actor := service.NewID()
	insertWorkspaceAccount(t, db, actor, "authorization-migration@example.test")
	w, err := (&service.WorkspaceService{Store: NewWorkspaceStore(db)}).Create(ctx, actor, "Migration", "")
	if err != nil {
		t.Fatal(err)
	}
	plugin, first, next, root, alias := service.NewID(), service.NewID(), service.NewID(), service.NewID(), service.NewID()
	tx, err := db.BeginTx(ctx, nil)
	if err != nil {
		t.Fatal(err)
	}
	_, err = tx.ExecContext(ctx, `INSERT INTO platform_plugins(id,workspace_id,name,current_version_id,version) VALUES($1,$2,'Remote',$3,2)`, plugin, w.ID, next)
	if err == nil {
		_, err = tx.ExecContext(ctx, `INSERT INTO platform_plugin_versions(id,workspace_id,plugin_id,version,name,description,endpoint,auth_type)
 VALUES($1,$2,$3,1,'Remote','','https://example.test/mcp','bearer'),($4,$2,$3,2,'Remote','','https://example.test/mcp','bearer')`, first, w.ID, plugin, next)
	}
	if err != nil {
		if rollbackErr := tx.Rollback(); rollbackErr != nil {
			t.Log(rollbackErr)
		}
		t.Fatal(err)
	}
	if err = tx.Commit(); err != nil {
		t.Fatal(err)
	}
	reviewExec(t, db, `INSERT INTO platform_plugin_connections(id,workspace_id,plugin_id,plugin_version_id,name,version,enabled,validated,credential,validated_at,auth_method,credential_source_id)
 VALUES($1,$2,$3,$4,'Root',7,true,true,$5,now(),'bearer',NULL),($6,$2,$3,$7,'Alias',1,true,true,''::bytea,now(),'bearer',$1)`, root, w.ID, plugin, first, []byte("fixture-ciphertext"), alias, next)
	applyTestMigrations(t, ctx, db, base, "")
	var cliOK bool
	if err = db.QueryRowContext(ctx, `SELECT EXISTS(SELECT 1 FROM pg_attribute WHERE attrelid='platform_plugin_versions'::regclass AND attname='cli_definition' AND NOT attisdropped) AND EXISTS(SELECT 1 FROM pg_constraint WHERE conrelid='platform_plugin_versions'::regclass AND conname='platform_plugin_versions_check' AND pg_get_constraintdef(oid) LIKE '%cli://%')`).Scan(&cliOK); err != nil || !cliOK {
		t.Fatalf("CLI migrations not reconciled: %v", err)
	}
	for _, pair := range [][2]string{{first, root}, {next, alias}} {
		var id, grant, endpoint string
		var revision int64
		var secret []byte
		err = db.QueryRowContext(ctx, `SELECT id,authorization_id,version,credential,auth_target->>'endpoint'
 FROM platform_plugin_effective_connections WHERE workspace_id=$1 AND plugin_version_id=$2`, w.ID, pair[0]).
			Scan(&id, &grant, &revision, &secret, &endpoint)
		if err != nil || id != pair[1] || grant != root || revision != 7 || string(secret) != "fixture-ciphertext" || endpoint != "https://example.test/mcp" {
			t.Fatalf("migration altered an existing connection: %v", err)
		}
	}
	var count int
	if err = db.QueryRowContext(ctx, `SELECT count(*) FROM platform_plugin_connections WHERE workspace_id=$1 AND octet_length(credential)>0`, w.ID).Scan(&count); err != nil || count != 0 {
		t.Fatalf("credential duplicated in version catalogues: count=%d, err=%v", count, err)
	}
}
