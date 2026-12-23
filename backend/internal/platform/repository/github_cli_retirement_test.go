package repository

import (
	"testing"

	"github.com/unrealm-ai/kikoteam/backend/internal/platform/service"
)

func TestRetiredGitHubMCPMigration(t *testing.T) {
	ctx := t.Context()
	const base = "000175_plugin_authorizations.sql"
	db, models, workspace, actor := modelFixtureThrough(t, base)
	model := saveTestModel(t, models, workspace, actor)
	employee, err := (&service.AgentService{Store: NewAgentStore(db)}).Create(ctx, workspace, actor, service.AgentCreate{Name: "Existing GitHub user", ModelProfileID: model.ID})
	if err != nil {
		t.Fatal(err)
	}
	id := service.CatalogID("plugin", "github")
	version := service.NewID()
	tx, err := db.BeginTx(ctx, nil)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = tx.Rollback() }() //nolint:errcheck // A committed transaction needs no rollback.
	if err = (&pluginTx{model: &modelTx{tx: tx}}).Save(ctx, service.Plugin{ID: id, VersionID: version, Version: 1, Enabled: true, Name: "GitHub", Endpoint: "https://api.githubcopilot.com/mcp/readonly", AuthType: "bearer"}, true, true); err != nil {
		t.Fatal(err)
	}
	if _, err = tx.ExecContext(ctx, "UPDATE platform_plugins SET builtin_key='github',listed=true WHERE id=$1", id); err != nil {
		t.Fatal(err)
	}
	if err = tx.Commit(); err != nil {
		t.Fatal(err)
	}
	rt := runtimeCapabilityServices(t, db)
	_, err = rt.Packages.Create(ctx, workspace, actor, employee.ID, service.PackageCreate{Name: "Legacy", Plugins: []service.PackagePlugin{{PluginID: id, VersionID: version}}})
	if err != nil {
		t.Fatal(err)
	}
	grant, connection := service.NewID(), service.NewID()
	reviewExec(t, db, `INSERT INTO platform_plugin_authorizations(id,workspace_id,plugin_id,agent_id,definition_version_id,auth_target,name,auth_method,version,credential_revision,enabled,validated,credential,granted_scopes,external_account)
 VALUES($1,$2,$3,$4,$5,'{"endpoint":"https://api.githubcopilot.com/mcp/readonly","method":"bearer","header":""}','legacy','bearer',1,1,true,true,$6,'','')`, grant, workspace, id, employee.ID, version, []byte("fixture-ciphertext"))
	reviewExec(t, db, `INSERT INTO platform_plugin_connections(id,workspace_id,plugin_id,agent_id,plugin_version_id,authorization_id,name,version,enabled,validated,credential,auth_method,validated_at)
 VALUES($1,$2,$3,$4,$5,$6,'legacy',1,true,true,''::bytea,'bearer',now())`, connection, workspace, id, employee.ID, version, grant)
	before := employeeBindings(t, db, workspace)
	applyTestMigrations(t, ctx, db, base, "")
	if before != employeeBindings(t, db, workspace) {
		t.Fatal("migration changed existing employee, package or connection bindings")
	}
	var preserved []byte
	if err = db.QueryRowContext(ctx, "SELECT credential FROM platform_plugin_authorizations WHERE id=$1", grant).Scan(&preserved); err != nil || string(preserved) != "fixture-ciphertext" {
		t.Fatal("legacy credential not preserved", err)
	}

	catalog, err := service.BuiltinCatalog()
	if err != nil {
		t.Fatal(err)
	}
	if err = SyncCatalog(ctx, db, catalog, runtimeCapabilityServices(t, db).Skills.Assets); err != nil {
		t.Fatal(err)
	}
	var enabled, listed bool
	var pinned string
	if err = db.QueryRowContext(ctx, "SELECT enabled,listed,current_version_id FROM platform_plugins WHERE id=$1", id).Scan(&enabled, &listed, &pinned); err != nil || enabled || listed || pinned != version {
		t.Fatalf("retired MCP changed history or remained active: %v", err)
	}
	if err = db.QueryRowContext(ctx, "SELECT enabled,listed FROM platform_plugins WHERE id=$1", service.CatalogID("plugin", "github-cli")).Scan(&enabled, &listed); err != nil || !enabled || !listed {
		t.Fatalf("GitHub CLI missing: %v", err)
	}
}
