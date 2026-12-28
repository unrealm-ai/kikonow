package service

import (
	"encoding/json"
	"slices"
	"strings"
	"testing"
)

func TestApplyProjectToolPolicy(t *testing.T) {
	pluginID := NewID()
	readTool := MCPTool{Name: "get_order", ReadOnly: true, SchemaDigest: strings.Repeat("a", 64)}
	writeTool := MCPTool{Name: "refund_order", ReadOnly: false, SchemaDigest: strings.Repeat("b", 64)}
	unannotated := MCPTool{Name: "raw_action", SchemaDigest: strings.Repeat("c", 64)}
	allTools := []MCPTool{readTool, writeTool, unannotated}
	rt := RuntimePlugin{PluginID: pluginID, Tools: allTools}

	t.Run("read_only is fail-closed for write and unannotated tools", func(t *testing.T) {
		got := ApplyProjectToolPolicy(rt, allTools, ProjectToolPolicy{Mode: "read_only"})
		if len(got) != 1 || got[0].Name != "get_order" {
			t.Fatalf("expected only get_order, got %+v", got)
		}
	})

	t.Run("denied_tools always wins over allow_all and allowlist", func(t *testing.T) {
		got := ApplyProjectToolPolicy(rt, allTools, ProjectToolPolicy{
			Mode:        "allow_all",
			DeniedTools: []string{pluginID + ":refund_order", "raw_action"},
		})
		if len(got) != 1 || got[0].Name != "get_order" {
			t.Fatalf("expected only get_order, got %+v", got)
		}
		got = ApplyProjectToolPolicy(rt, allTools, ProjectToolPolicy{
			Mode:         "allowlist",
			AllowedTools: []string{"get_order", "refund_order"},
			DeniedTools:  []string{"refund_order"},
		})
		if len(got) != 1 || got[0].Name != "get_order" {
			t.Fatalf("expected deny to override allowlist, got %+v", got)
		}
	})

	t.Run("allowlist supports qualified plugin_id:tool_name", func(t *testing.T) {
		got := ApplyProjectToolPolicy(rt, allTools, ProjectToolPolicy{
			Mode:         "allowlist",
			AllowedTools: []string{pluginID + ":refund_order"},
		})
		if len(got) != 1 || got[0].Name != "refund_order" {
			t.Fatalf("expected only refund_order, got %+v", got)
		}
	})
}

func TestEvaluateProjectPluginStatuses(t *testing.T) {
	pluginID := NewID()
	authID := NewID()
	readTool := MCPTool{Name: "list_items", ReadOnly: true, SchemaDigest: strings.Repeat("a", 64), InputSchema: json.RawMessage(`{}`)}
	writeTool := MCPTool{Name: "delete_item", ReadOnly: false, SchemaDigest: strings.Repeat("b", 64), InputSchema: json.RawMessage(`{}`)}

	base := ProjectPlugin{
		PluginID:         pluginID,
		PluginEnabled:    true,
		AuthType:         "bearer",
		AuthorizationID:  authID,
		ResolvedAuthID:   authID,
		AuthorizationOK:  true,
		ConnectionProbed: true,
		RawTools:         []MCPTool{readTool, writeTool},
		Enabled:          true,
	}

	p := base
	p.Enabled = false
	EvaluateProjectPlugin(&p, DefaultProjectPermissions())
	if p.EffectiveStatus != "disabled" {
		t.Fatalf("got %q want disabled", p.EffectiveStatus)
	}

	p = base
	p.PluginEnabled = false
	EvaluateProjectPlugin(&p, DefaultProjectPermissions())
	if p.EffectiveStatus != "plugin_disabled" {
		t.Fatalf("got %q want plugin_disabled", p.EffectiveStatus)
	}

	p = base
	p.AuthorizationID = ""
	perms := DefaultProjectPermissions()
	perms.ToolPolicy.RequireExplicitAuthorization = true
	EvaluateProjectPlugin(&p, perms)
	if p.EffectiveStatus != "authorization_required" {
		t.Fatalf("got %q want authorization_required", p.EffectiveStatus)
	}

	p = base
	perms = DefaultProjectPermissions()
	perms.EnforceAuthorizationWhitelist = true
	perms.AllowedAuthorizationIDs = []string{NewID()}
	EvaluateProjectPlugin(&p, perms)
	if p.EffectiveStatus != "authorization_blocked_by_policy" {
		t.Fatalf("got %q want authorization_blocked_by_policy", p.EffectiveStatus)
	}

	p = base
	p.RawTools = []MCPTool{writeTool}
	perms = DefaultProjectPermissions()
	perms.ToolPolicy.Mode = "read_only"
	EvaluateProjectPlugin(&p, perms)
	if p.EffectiveStatus != "all_tools_filtered_by_policy" {
		t.Fatalf("got %q want all_tools_filtered_by_policy", p.EffectiveStatus)
	}

	p = base
	p.RawTools = nil
	p.ConnectionProbed = false
	EvaluateProjectPlugin(&p, DefaultProjectPermissions())
	if p.EffectiveStatus != "unprobed" {
		t.Fatalf("got %q want unprobed", p.EffectiveStatus)
	}

	p = base
	perms = DefaultProjectPermissions()
	perms.ToolPolicy.Mode = "read_only"
	EvaluateProjectPlugin(&p, perms)
	if p.EffectiveStatus != "ready" || !slices.Equal(p.EffectiveTools, []string{"list_items"}) {
		t.Fatalf("got status=%q tools=%v want ready [list_items]", p.EffectiveStatus, p.EffectiveTools)
	}
}

func TestExecutionCapabilitiesForPluginPreservesProjectScope(t *testing.T) {
	p1, p2 := NewID(), NewID()
	snap := &ExecutionCapabilities{
		ID: NewID(),
		Accounts: []RuntimeAccountPin{
			{PluginID: p1, ID: NewID(), Source: "project"},
			{PluginID: p2, ID: NewID(), Source: "project"},
		},
		ProjectScope: &ProjectCapabilityPin{
			ProjectID:      NewID(),
			ProjectVersion: 2,
			Permissions:    DefaultProjectPermissions(),
			Plugins: []ProjectPluginPin{
				{PluginID: p1, VersionID: NewID()},
				{PluginID: p2, VersionID: NewID()},
			},
		},
	}
	filtered := snap.ForPlugin(p1)
	if filtered.ProjectScope == nil || filtered.ProjectScope.ProjectID != snap.ProjectScope.ProjectID {
		t.Fatalf("ForPlugin lost ProjectScope: %+v", filtered)
	}
	if len(filtered.ProjectScope.Plugins) != 1 || filtered.ProjectScope.Plugins[0].PluginID != p1 {
		t.Fatalf("unexpected ProjectScope plugins: %+v", filtered.ProjectScope.Plugins)
	}
	if len(filtered.Accounts) != 1 || filtered.Accounts[0].PluginID != p1 {
		t.Fatalf("unexpected accounts: %+v", filtered.Accounts)
	}
}
