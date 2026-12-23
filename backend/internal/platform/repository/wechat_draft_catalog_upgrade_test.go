package repository

import (
	"slices"
	"testing"

	"github.com/unrealm-ai/kikoteam/backend/internal/platform/service"
)

func TestWechatDraftCatalogUpgradesExistingRelease(t *testing.T) {
	db := workspaceTestDBThrough(t, "000129_workspace_mcp.sql")
	ctx := t.Context()
	current, err := service.BuiltinCatalog()
	if err != nil {
		t.Fatal(err)
	}
	previous := current
	previous.Revision = 16
	// Schema 129 predates CLI support.
	manual := slices.DeleteFunc(slices.Clone(current.Plugins), func(p service.CatalogPlugin) bool { return p.ExecutionKind == "cli" })
	previousCount := len(manual)
	previous.Plugins = slices.DeleteFunc(manual, func(p service.CatalogPlugin) bool {
		return p.Key == "wechat-official-drafts"
	})
	if len(previous.Plugins) != previousCount-1 {
		t.Fatal("expected exactly one WeChat draft plugin")
	}
	// Revision 16's release assistant used the then-current read-only GitHub
	// MCP, not the modern GitHub write contract or GitHub CLI.
	github := service.CatalogPlugin{
		Key:         "github",
		Name:        "GitHub",
		Description: "使用个人访问令牌（PAT）或 GitHub 网页授权，只读访问获准仓库的 PR、Issue、差异和提交记录。",
		Endpoint:    "https://api.githubcopilot.com/mcp/readonly",
		Auth:        "bearer",
		Tools:       []string{"list_pull_requests", "pull_request_read", "list_issues", "issue_read", "list_commits", "get_commit"},
	}
	githubIndex := slices.IndexFunc(previous.Plugins, func(p service.CatalogPlugin) bool { return p.Key == "github" })
	if githubIndex == -1 {
		t.Fatal("expected historic GitHub MCP")
	}
	previous.Plugins[githubIndex] = github
	previous.Entries = slices.Clone(current.Entries)
	releaseIndex := slices.IndexFunc(previous.Entries, func(entry service.CatalogEntry) bool { return entry.Key == "release-assistant" })
	if releaseIndex == -1 {
		t.Fatal("expected release assistant template")
	}
	release := &previous.Entries[releaseIndex].Content
	resourceIndex := slices.IndexFunc(release.Resources, func(ref service.TemplateResource) bool { return ref.Key == "github" })
	packageIndex := slices.IndexFunc(release.Packages, func(pkg service.TemplatePackage) bool { return pkg.Key == "github" })
	if resourceIndex == -1 || packageIndex == -1 {
		t.Fatal("expected GitHub MCP binding in the release assistant template")
	}
	release.Resources = slices.Clone(release.Resources)
	release.Resources[resourceIndex] = github.Ref()
	release.Packages = slices.Clone(release.Packages)
	release.Packages[packageIndex].Description = github.Description
	release.Packages[packageIndex].Plugins = []service.TemplatePluginPin{{ResourceKey: github.Key}}

	assets := runtimeCapabilityServices(t, db).Skills.Assets
	if err = SyncCatalog(ctx, db, previous, assets); err != nil {
		t.Fatal(err)
	}
	applyTestMigrations(t, ctx, db, "000129_workspace_mcp.sql", "")
	for i := 0; i < 2; i++ {
		if err = SyncCatalog(ctx, db, current, assets); err != nil {
			t.Fatal(err)
		}
	}
	var revision int64
	var count int
	err = db.QueryRowContext(ctx, `SELECT revision, (SELECT count(*) FROM platform_plugins WHERE builtin_key='wechat-official-drafts') FROM platform_template_catalog_state WHERE singleton`).Scan(&revision, &count)
	if err != nil || revision != current.Revision || count != 1 {
		t.Fatalf("catalog revision=%d plugin count=%d: %v", revision, count, err)
	}
}
