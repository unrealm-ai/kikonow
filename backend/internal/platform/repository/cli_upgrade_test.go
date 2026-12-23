package repository

import (
	"testing"

	"github.com/unrealm-ai/kikoteam/backend/internal/platform/service"
)

func TestCLIUpgradePreservesRevision23(t *testing.T) {
	const last = "000172_official_cli.sql"
	db := workspaceTestDBThrough(t, last)
	ctx := t.Context()
	tx, err := db.BeginTx(ctx, nil)
	if err != nil {
		t.Fatal(err)
	}
	defer tx.Rollback() //nolint:errcheck // Rollback is a no-op after commit.
	store := &pluginTx{model: &modelTx{tx: tx}}
	// Original immutable IDs and payload formats, independent of future releases.
	fixtures := []struct{ key, id, cmd, auth, skill, kind string }{
		{"ffmpeg", "74e832ac-70a0-844d-8256-327ccacea100", "ffmpeg", "none", "ffmpeg-media", "none"},
		{"github-cli", "103ba444-0fad-8fef-bceb-1bb4829c04bd", "gh", "bearer", "github-files", "token"},
		{"feishu-cli", "a4147d41-6d19-8e13-8820-b45a930b3371", "lark-cli", "bearer", "feishu-bot", "custom"},
	}
	for _, f := range fixtures {
		p := service.Plugin{ID: service.CatalogID("plugin", f.key), VersionID: f.id, Version: 1, Enabled: true, Name: f.key, Endpoint: "cli://" + f.cmd, AuthType: f.auth}
		if err = store.Save(ctx, p, true, true); err != nil {
			t.Fatal(err)
		}
		if _, err = tx.ExecContext(ctx, "UPDATE platform_plugin_versions SET execution_kind='cli' WHERE id=$1", f.id); err != nil {
			t.Fatal(err)
		}
		if _, err = tx.ExecContext(ctx, "UPDATE platform_plugins SET builtin_key=$1 WHERE id=$2", f.key, p.ID); err != nil {
			t.Fatal(err)
		}
	}
	if err = tx.Commit(); err != nil {
		t.Fatal(err)
	}
	applyTestMigrations(t, ctx, db, last, "")
	catalog, err := service.BuiltinCatalog()
	if err != nil {
		t.Fatal(err)
	}
	assets := runtimeCapabilityServices(t, db).Skills.Assets
	for range 2 {
		if err = SyncCatalog(ctx, db, catalog, assets); err != nil {
			t.Fatal(err)
		}
	}
	for _, f := range fixtures {
		p, err := scanPlugin(db.QueryRowContext(ctx, "SELECT "+pluginVersionCols+" FROM platform_plugins p JOIN platform_plugin_versions v ON p.id=v.plugin_id WHERE p.workspace_id IS NULL AND v.id=$2", "", f.id))
		if err != nil || p.CLI == nil || len(p.CLI.Pins) != 1 || p.CLI.Pins[0].SkillID != service.CatalogID("skill", f.skill) || p.CLI.Auth.Type != f.kind || p.VersionID != f.id {
			t.Fatalf("%s missing previous definition: %v", f.key, err)
		}
	}
}
