package service

import (
	"context"
	"slices"
	"strings"
	"time"
)

// ProjectRef is a lightweight project summary embedded on agents and tasks.
type ProjectRef struct {
	ID     string `json:"id"`
	Name   string `json:"name"`
	Status string `json:"status"`
}

type ProjectMemberAccess struct {
	Mode                   string   `json:"mode"`
	AllowUserIDs           []string `json:"allow_user_ids"`
	DenyUserIDs            []string `json:"deny_user_ids"`
	AllowChannelPrincipals bool     `json:"allow_channel_principals"`
}

type ProjectToolPolicy struct {
	Mode                         string   `json:"mode"`
	AllowedTools                 []string `json:"allowed_tools"`
	DeniedTools                  []string `json:"denied_tools"`
	RequireExplicitAuthorization bool     `json:"require_explicit_authorization"`
}

type ProjectExecutionPolicy struct {
	AllowHandoffWithinProject         bool `json:"allow_handoff_within_project"`
	RequireHumanConfirmationForWrites bool `json:"require_human_confirmation_for_writes"`
}

type ProjectPermissions struct {
	MemberAccess                  ProjectMemberAccess    `json:"member_access"`
	ToolPolicy                    ProjectToolPolicy      `json:"tool_policy"`
	EnforceAuthorizationWhitelist bool                   `json:"enforce_authorization_whitelist"`
	AllowedAuthorizationIDs       []string               `json:"allowed_authorization_ids"`
	ExecutionPolicy               ProjectExecutionPolicy `json:"execution_policy"`
}

func DefaultProjectPermissions() ProjectPermissions {
	return ProjectPermissions{
		MemberAccess: ProjectMemberAccess{
			Mode:                   "workspace",
			AllowUserIDs:           []string{},
			DenyUserIDs:            []string{},
			AllowChannelPrincipals: true,
		},
		ToolPolicy: ProjectToolPolicy{
			Mode:                         "allow_all",
			AllowedTools:                 []string{},
			DeniedTools:                  []string{},
			RequireExplicitAuthorization: false,
		},
		EnforceAuthorizationWhitelist: false,
		AllowedAuthorizationIDs:       []string{},
		ExecutionPolicy: ProjectExecutionPolicy{
			AllowHandoffWithinProject:         true,
			RequireHumanConfirmationForWrites: false,
		},
	}
}

type ProjectSummary struct {
	ID          string             `json:"id"`
	WorkspaceID string             `json:"workspace_id"`
	Name        string             `json:"name"`
	Description string             `json:"description"`
	Status      string             `json:"status"`
	Version     int64              `json:"version"`
	CanManage   bool               `json:"can_manage"`
	AgentCount  int                `json:"agent_count"`
	PluginCount int                `json:"plugin_count"`
	TaskCount   int                `json:"task_count"`
	Permissions ProjectPermissions `json:"permissions"`
	CreatedBy   string             `json:"created_by"`
	CreatedAt   time.Time          `json:"created_at"`
	UpdatedAt   time.Time          `json:"updated_at"`
}

type ProjectAgent struct {
	AgentID      string    `json:"agent_id"`
	Name         string    `json:"name"`
	Role         string    `json:"role"`
	Avatar       string    `json:"avatar"`
	AgentEnabled bool      `json:"agent_enabled"`
	Enabled      bool      `json:"enabled"`
	CreatedAt    time.Time `json:"created_at"`
}

type ProjectDiscoveredTool struct {
	Name         string `json:"name"`
	Description  string `json:"description"`
	SchemaDigest string `json:"schema_digest"`
	ReadOnly     bool   `json:"read_only,omitempty"`
}

type ProjectPlugin struct {
	PluginID          string                  `json:"plugin_id"`
	PluginName        string                  `json:"plugin_name"`
	PluginScope       string                  `json:"plugin_scope"`
	PluginEnabled     bool                    `json:"plugin_enabled"`
	VersionID         string                  `json:"version_id"`
	VersionLabel      string                  `json:"version_label"`
	Endpoint          string                  `json:"-"`
	AuthType          string                  `json:"auth_type"`
	AuthorizationID   string                  `json:"authorization_id,omitempty"`
	AuthorizationName string                  `json:"authorization_name,omitempty"`
	AuthorizationOK   bool                    `json:"authorization_valid"`
	ToolGrants        *[]PluginToolGrant      `json:"tool_grants"`
	DiscoveredTools   []ProjectDiscoveredTool `json:"discovered_tools"`
	EffectiveTools    []string                `json:"effective_tools"`
	EffectiveStatus   string                  `json:"effective_status"`
	Enabled           bool                    `json:"enabled"`
	// Internal fields used for server-side effective_status evaluation.
	ResolvedAuthID   string    `json:"-"`
	ConnectionProbed bool      `json:"-"`
	RawTools         []MCPTool `json:"-"`
}

type ProjectEffectiveSummary struct {
	ReadyPluginCount   int `json:"ready_plugin_count"`
	TotalPluginCount   int `json:"total_plugin_count"`
	EffectiveToolCount int `json:"effective_tool_count"`
	EnabledAgentCount  int `json:"enabled_agent_count"`
}

type ProjectDetail struct {
	ProjectSummary
	Agents           []ProjectAgent          `json:"agents"`
	Plugins          []ProjectPlugin         `json:"plugins"`
	EffectiveSummary ProjectEffectiveSummary `json:"effective_summary"`
}

type ProjectCreate struct {
	Name        string               `json:"name"`
	Description string               `json:"description,omitempty"`
	Permissions *ProjectPermissions  `json:"permissions,omitempty"`
	AgentIDs    []string             `json:"agent_ids,omitempty"`
	Plugins     []ProjectPluginInput `json:"plugins,omitempty"`
}

type ProjectPatch struct {
	Version     int64               `json:"version"`
	Name        *string             `json:"name,omitempty"`
	Description *string             `json:"description,omitempty"`
	Status      *string             `json:"status,omitempty"`
	Permissions *ProjectPermissions `json:"permissions,omitempty"`
}

type ProjectAgentInput struct {
	AgentID string `json:"agent_id"`
	Enabled bool   `json:"enabled"`
}

type ProjectAgentsReplace struct {
	Version int64               `json:"version"`
	Agents  []ProjectAgentInput `json:"agents"`
}

type ProjectPluginInput struct {
	PluginID        string             `json:"plugin_id"`
	VersionID       string             `json:"version_id,omitempty"`
	AuthorizationID string             `json:"authorization_id,omitempty"`
	ToolGrants      *[]PluginToolGrant `json:"tool_grants,omitempty"`
	Enabled         bool               `json:"enabled"`
}

type ProjectPluginsReplace struct {
	Version int64                `json:"version"`
	Plugins []ProjectPluginInput `json:"plugins"`
}

type ProjectListFilter struct {
	Query   string
	Status  string
	AgentID string
}

type ProjectPage struct {
	Items    []ProjectSummary `json:"items"`
	Total    int              `json:"total"`
	Page     int              `json:"page"`
	PageSize int              `json:"page_size"`
}

// ProjectCapabilityPin is embedded in ExecutionCapabilities for Project-scoped execution.
type ProjectCapabilityPin struct {
	ProjectID      string             `json:"project_id"`
	ProjectVersion int64              `json:"project_version"`
	Permissions    ProjectPermissions `json:"permissions"`
	Plugins        []ProjectPluginPin `json:"plugins"`
}

type ProjectPluginPin struct {
	PluginID              string             `json:"plugin_id"`
	VersionID             string             `json:"version_id"`
	AuthorizationID       string             `json:"authorization_id,omitempty"`
	ExplicitAuthorization bool               `json:"-"`
	ToolGrants            *[]PluginToolGrant `json:"tool_grants,omitempty"`
}

// ProjectRuntimeSnapshot holds live Project state for runtime intersection and revocation checks.
type ProjectRuntimeSnapshot struct {
	ProjectID     string
	Status        string
	Version       int64
	AgentAssigned bool
	Permissions   ProjectPermissions
	Plugins       []ProjectPluginPin
}

type ProjectRuntimeStore interface {
	RuntimeProject(ctx context.Context, workspace, projectID, employee string) (ProjectRuntimeSnapshot, error)
}

type ProjectTx interface {
	Member(ctx context.Context, actor string) (Member, error)
	ActiveMembersExist(ctx context.Context, userIDs []string) (bool, error)
	SharedAuthorizationsExist(ctx context.Context, authIDs []string) (bool, error)
	AssistantAgentID(ctx context.Context) (string, error)
	AgentsExist(ctx context.Context, agentIDs []string) (bool, error)
	ResolvePluginInput(ctx context.Context, in ProjectPluginInput) (ProjectPluginInput, error)
	List(ctx context.Context, actor string, isAdmin bool, filter ProjectListFilter, page, pageSize int) ([]ProjectSummary, int, error)
	Get(ctx context.Context, actor string, isAdmin bool, projectID string) (ProjectDetail, error)
	Create(ctx context.Context, project ProjectSummary, agents []ProjectAgentInput, plugins []ProjectPluginInput) error
	Update(ctx context.Context, project ProjectSummary, expectedVersion int64) error
	ReplaceAgents(ctx context.Context, projectID string, expectedVersion int64, agents []ProjectAgentInput) error
	ReplacePlugins(ctx context.Context, projectID string, expectedVersion int64, plugins []ProjectPluginInput) error
}

type ProjectStore interface {
	WithWorkspace(ctx context.Context, workspace string, fn func(ProjectTx) error) error
}

// ApplyProjectToolPolicy filters tools according to a Project's tool policy.
// Deny rules always win; read_only is fail-closed for unannotated tools.
func ApplyProjectToolPolicy(plugin RuntimePlugin, tools []MCPTool, policy ProjectToolPolicy) []MCPTool {
	out := make([]MCPTool, 0, len(tools))
	for _, tool := range tools {
		if matchesProjectToolRule(plugin.PluginID, tool.Name, policy.DeniedTools) {
			continue
		}
		switch policy.Mode {
		case "read_only":
			if !plugin.ReadOnlyTool(tool.Name) {
				continue
			}
		case "allowlist":
			if !matchesProjectToolRule(plugin.PluginID, tool.Name, policy.AllowedTools) {
				continue
			}
		case "denylist", "allow_all", "":
			// Already applied DeniedTools above.
		default:
			continue
		}
		out = append(out, tool)
	}
	return out
}

func matchesProjectToolRule(pluginID, toolName string, rules []string) bool {
	qualified := pluginID + ":" + toolName
	for _, rule := range rules {
		if rule == toolName || rule == qualified {
			return true
		}
	}
	return false
}

// EvaluateProjectPlugin populates EffectiveStatus and EffectiveTools on a ProjectPlugin
// using the exact Project plugins ∩ Project permissions semantics.
func EvaluateProjectPlugin(p *ProjectPlugin, perms ProjectPermissions) {
	p.EffectiveTools = []string{}
	if p.DiscoveredTools == nil {
		p.DiscoveredTools = []ProjectDiscoveredTool{}
	}
	if !p.Enabled {
		p.EffectiveStatus = "disabled"
		return
	}
	if !p.PluginEnabled {
		p.EffectiveStatus = "plugin_disabled"
		return
	}
	if p.AuthType != "none" {
		if perms.ToolPolicy.RequireExplicitAuthorization && p.AuthorizationID == "" {
			p.EffectiveStatus = "authorization_required"
			return
		}
		if !p.AuthorizationOK || p.ResolvedAuthID == "" {
			p.EffectiveStatus = "authorization_required"
			return
		}
		if perms.EnforceAuthorizationWhitelist && !slices.Contains(perms.AllowedAuthorizationIDs, p.ResolvedAuthID) {
			p.EffectiveStatus = "authorization_blocked_by_policy"
			return
		}
	}
	if len(p.RawTools) == 0 && !p.ConnectionProbed {
		p.EffectiveStatus = "unprobed"
		return
	}
	granted := authorizedPluginTools(p.RawTools, p.ToolGrants)
	rt := RuntimePlugin{PluginID: p.PluginID, Endpoint: p.Endpoint, Tools: p.RawTools}
	effective := ApplyProjectToolPolicy(rt, granted, perms.ToolPolicy)
	for _, tool := range effective {
		p.EffectiveTools = append(p.EffectiveTools, tool.Name)
	}
	if len(p.EffectiveTools) == 0 {
		if len(p.RawTools) == 0 {
			p.EffectiveStatus = "unprobed"
			return
		}
		p.EffectiveStatus = "all_tools_filtered_by_policy"
		return
	}
	p.EffectiveStatus = "ready"
}

func cleanToolRuleList(items []string, field string) ([]string, error) {
	if len(items) > 200 {
		return nil, Fail("project_permissions_invalid", 422, field+" 最多包含 200 项")
	}
	out := make([]string, 0, len(items))
	seen := make(map[string]bool, len(items))
	for _, raw := range items {
		v := strings.TrimSpace(raw)
		if v == "" || len([]rune(v)) > 200 || strings.ContainsRune(v, '\x00') {
			return nil, Fail("project_permissions_invalid", 422, field+" 包含无效的工具名")
		}
		if !seen[v] {
			seen[v] = true
			out = append(out, v)
		}
	}
	return out, nil
}
