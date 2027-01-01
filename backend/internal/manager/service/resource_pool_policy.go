package service

import (
	"context"
	"slices"
	"strings"
	"time"

	"github.com/unrealm-ai/kikonow/contracts/environment"
)

const (
	ResourcePoolPolicyAll       = "all_workspace"
	ResourcePoolPolicyAllowlist = "allowlist"
	ResourcePoolPolicyDenylist  = "denylist"
)

type PluginToolCeiling struct {
	ToolNames                []string `json:"tool_names"`
	AllowWorkspaceConnection bool     `json:"allow_workspace_connection"`
}

type EmployeeSandboxPolicy struct {
	AllowEphemeral              bool     `json:"allow_ephemeral"`
	AllowedPersistentSandboxIDs []string `json:"allowed_persistent_sandbox_ids"`
	DefaultAccessMode           string   `json:"default_access_mode"`
}

type SeparationOfDutiesPolicy struct {
	RequireReviewBeforePlugins    []string `json:"require_review_before_plugins"`
	RequireHumanGateBeforePlugins []string `json:"require_human_gate_before_plugins"`
	AllowedReviewerIDs            []string `json:"allowed_reviewer_ids"`
}

type EmployeeResourcePolicy struct {
	WorkspaceID        string                       `json:"workspace_id"`
	AgentID            string                       `json:"agent_id"`
	SkillPolicy        string                       `json:"skill_policy"`
	SkillIDs           []string                     `json:"skill_ids"`
	PluginPolicy       string                       `json:"plugin_policy"`
	PluginToolCeilings map[string]PluginToolCeiling `json:"plugin_tool_ceilings"`
	SandboxPolicy      EmployeeSandboxPolicy        `json:"sandbox_policy"`
	SeparationOfDuties SeparationOfDutiesPolicy     `json:"separation_of_duties"`
	UpdatedBy          *string                      `json:"updated_by,omitempty"`
	UpdatedAt          *time.Time                   `json:"updated_at,omitempty"`
}

type EmployeeResourcePolicyInput struct {
	SkillPolicy        string                       `json:"skill_policy"`
	SkillIDs           []string                     `json:"skill_ids"`
	PluginPolicy       string                       `json:"plugin_policy"`
	PluginToolCeilings map[string]PluginToolCeiling `json:"plugin_tool_ceilings"`
	SandboxPolicy      *EmployeeSandboxPolicy       `json:"sandbox_policy,omitempty"`
	SeparationOfDuties *SeparationOfDutiesPolicy    `json:"separation_of_duties,omitempty"`
}

type PoolSkillItem struct {
	ID          string `json:"id"`
	VersionID   string `json:"version_id"`
	Name        string `json:"name"`
	Description string `json:"description"`
	Scope       string `json:"scope"`
}

type PoolPluginToolItem struct {
	Name         string `json:"name"`
	SchemaDigest string `json:"schema_digest,omitempty"`
	ReadOnly     bool   `json:"read_only,omitempty"`
}

type PoolPluginItem struct {
	ID                 string               `json:"id"`
	VersionID          string               `json:"version_id"`
	Name               string               `json:"name"`
	Description        string               `json:"description"`
	Scope              string               `json:"scope"`
	ConnectionReady    bool                 `json:"connection_ready"`
	RequiresReviewGate bool                 `json:"requires_review_gate"`
	RequiresHumanGate  bool                 `json:"requires_human_gate"`
	Tools              []PoolPluginToolItem `json:"tools"`
}

type PoolSandboxItem struct {
	ID            string `json:"id"`
	Name          string `json:"name"`
	LifecycleKind string `json:"lifecycle_kind"`
	RepoKind      string `json:"repo_kind"`
	State         string `json:"state"`
}

type EmployeePoolCapabilities struct {
	AgentID   string                 `json:"agent_id"`
	Policy    EmployeeResourcePolicy `json:"policy"`
	Skills    []PoolSkillItem        `json:"skills"`
	Plugins   []PoolPluginItem       `json:"plugins"`
	Sandboxes []PoolSandboxItem      `json:"sandboxes"`
}

type ResourcePoolPolicyStore interface {
	GetEmployeeResourcePolicy(context.Context, string, string, string) (EmployeeResourcePolicy, error)
	PutEmployeeResourcePolicy(context.Context, string, string, string, EmployeeResourcePolicyInput) (EmployeeResourcePolicy, error)
	ListEmployeePoolCapabilities(context.Context, string, string, string) (EmployeePoolCapabilities, error)
}

func DefaultEmployeeResourcePolicy(workspaceID, agentID string) EmployeeResourcePolicy {
	return EmployeeResourcePolicy{
		WorkspaceID:        workspaceID,
		AgentID:            agentID,
		SkillPolicy:        ResourcePoolPolicyAll,
		SkillIDs:           []string{},
		PluginPolicy:       ResourcePoolPolicyAll,
		PluginToolCeilings: map[string]PluginToolCeiling{},
		SandboxPolicy: EmployeeSandboxPolicy{
			AllowEphemeral:              true,
			AllowedPersistentSandboxIDs: []string{},
			DefaultAccessMode:           environment.AccessReadWrite,
		},
		SeparationOfDuties: SeparationOfDutiesPolicy{
			RequireReviewBeforePlugins:    []string{},
			RequireHumanGateBeforePlugins: []string{},
			AllowedReviewerIDs:            []string{},
		},
	}
}

func validPoolPolicyMode(mode string) bool {
	return mode == ResourcePoolPolicyAll || mode == ResourcePoolPolicyAllowlist || mode == ResourcePoolPolicyDenylist
}

func validateUUIDSlice(ids []string, label string) ([]string, error) {
	out := make([]string, 0, len(ids))
	for _, raw := range ids {
		id := strings.TrimSpace(raw)
		if !ValidID(id) {
			return nil, Fail("invalid_argument", 400, label+"包含无效标识")
		}
		if !slices.Contains(out, id) {
			out = append(out, id)
		}
	}
	return out, nil
}

func ValidateEmployeeResourcePolicyInput(in *EmployeeResourcePolicyInput) error {
	if in.SkillPolicy == "" {
		in.SkillPolicy = ResourcePoolPolicyAll
	}
	if in.PluginPolicy == "" {
		in.PluginPolicy = ResourcePoolPolicyAll
	}
	if !validPoolPolicyMode(in.SkillPolicy) || !validPoolPolicyMode(in.PluginPolicy) {
		return Fail("invalid_argument", 400, "资源池授权策略必须为 all_workspace、allowlist 或 denylist")
	}
	var err error
	if in.SkillIDs, err = validateUUIDSlice(in.SkillIDs, "Skill 列表"); err != nil {
		return err
	}
	cleanCeilings := make(map[string]PluginToolCeiling, len(in.PluginToolCeilings))
	for pid, ceiling := range in.PluginToolCeilings {
		if !ValidID(pid) {
			return Fail("invalid_argument", 400, "MCP 插件上限策略包含无效插件标识")
		}
		names := make([]string, 0, len(ceiling.ToolNames))
		for _, tn := range ceiling.ToolNames {
			tn = strings.TrimSpace(tn)
			if tn == "" || len(tn) > 128 {
				return Fail("invalid_argument", 400, "MCP 工具名称无效")
			}
			if !slices.Contains(names, tn) {
				names = append(names, tn)
			}
		}
		ceiling.ToolNames = names
		cleanCeilings[pid] = ceiling
	}
	in.PluginToolCeilings = cleanCeilings
	if in.SandboxPolicy == nil {
		in.SandboxPolicy = &EmployeeSandboxPolicy{
			AllowEphemeral:              true,
			AllowedPersistentSandboxIDs: []string{},
			DefaultAccessMode:           environment.AccessReadWrite,
		}
	}
	if in.SandboxPolicy.DefaultAccessMode == "" {
		in.SandboxPolicy.DefaultAccessMode = environment.AccessReadWrite
	}
	if in.SandboxPolicy.DefaultAccessMode != environment.AccessReadWrite && in.SandboxPolicy.DefaultAccessMode != environment.AccessReadOnly {
		return Fail("invalid_argument", 400, "默认沙箱访问模式必须为 rw 或 ro")
	}
	if in.SandboxPolicy.AllowedPersistentSandboxIDs, err = validateUUIDSlice(in.SandboxPolicy.AllowedPersistentSandboxIDs, "持久沙箱列表"); err != nil {
		return err
	}
	if in.SeparationOfDuties == nil {
		in.SeparationOfDuties = &SeparationOfDutiesPolicy{
			RequireReviewBeforePlugins:    []string{},
			RequireHumanGateBeforePlugins: []string{},
			AllowedReviewerIDs:            []string{},
		}
	}
	if in.SeparationOfDuties.RequireReviewBeforePlugins, err = validateUUIDSlice(in.SeparationOfDuties.RequireReviewBeforePlugins, "需审核门禁插件列表"); err != nil {
		return err
	}
	if in.SeparationOfDuties.RequireHumanGateBeforePlugins, err = validateUUIDSlice(in.SeparationOfDuties.RequireHumanGateBeforePlugins, "需人工确认门禁插件列表"); err != nil {
		return err
	}
	if in.SeparationOfDuties.AllowedReviewerIDs, err = validateUUIDSlice(in.SeparationOfDuties.AllowedReviewerIDs, "允许的 Reviewer 列表"); err != nil {
		return err
	}
	return nil
}

func (s *Service) resourcePoolPolicyStore() (ResourcePoolPolicyStore, error) {
	store, ok := s.Store.(ResourcePoolPolicyStore)
	if !ok {
		return nil, Fail("resource_policy_unavailable", 503, "工作区资源池策略服务不可用")
	}
	return store, nil
}

func (s *Service) GetEmployeeResourcePolicy(ctx context.Context, w, actor, agentID string) (EmployeeResourcePolicy, error) {
	if !ValidID(w) || !ValidID(agentID) {
		return EmployeeResourcePolicy{}, Fail("invalid_argument", 400, "工作区或员工标识无效")
	}
	store, err := s.resourcePoolPolicyStore()
	if err != nil {
		return EmployeeResourcePolicy{}, err
	}
	return store.GetEmployeeResourcePolicy(ctx, w, actor, agentID)
}

func (s *Service) PutEmployeeResourcePolicy(ctx context.Context, w, actor, agentID string, in EmployeeResourcePolicyInput) (EmployeeResourcePolicy, error) {
	if !ValidID(w) || !ValidID(agentID) {
		return EmployeeResourcePolicy{}, Fail("invalid_argument", 400, "工作区或员工标识无效")
	}
	if err := ValidateEmployeeResourcePolicyInput(&in); err != nil {
		return EmployeeResourcePolicy{}, err
	}
	store, err := s.resourcePoolPolicyStore()
	if err != nil {
		return EmployeeResourcePolicy{}, err
	}
	return store.PutEmployeeResourcePolicy(ctx, w, actor, agentID, in)
}

func (s *Service) ListEmployeePoolCapabilities(ctx context.Context, w, actor, agentID string) (EmployeePoolCapabilities, error) {
	if !ValidID(w) || !ValidID(agentID) {
		return EmployeePoolCapabilities{}, Fail("invalid_argument", 400, "工作区或员工标识无效")
	}
	store, err := s.resourcePoolPolicyStore()
	if err != nil {
		return EmployeePoolCapabilities{}, err
	}
	return store.ListEmployeePoolCapabilities(ctx, w, actor, agentID)
}
