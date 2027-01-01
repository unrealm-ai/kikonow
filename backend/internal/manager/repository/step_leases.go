package repository

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"slices"

	"github.com/unrealm-ai/kikonow/backend/internal/manager/service"
	platform "github.com/unrealm-ai/kikonow/backend/internal/platform/service"
)

type stepLeaseRequest struct {
	WorkspaceID    string
	TaskID         string
	Edition        int
	StepRunID      string
	SessionID      string
	GrantorAgentID string
	TargetAgentID  string
	OriginInputID  string
	BuiltinProfile string
	SkillIDs       []string
	MCPTools       []service.StepLeaseMCPTool
}

func loadEmployeeResourcePolicyTx(ctx context.Context, tx *sql.Tx, w, agentID string) (service.EmployeeResourcePolicy, error) {
	out := service.DefaultEmployeeResourcePolicy(w, agentID)
	var rawSkillIDs, rawCeilings, rawSandbox, rawSoD []byte
	var updatedBy sql.NullString
	var updatedAt sql.NullTime
	err := tx.QueryRowContext(ctx, `SELECT skill_policy,COALESCE(to_jsonb(skill_ids),'[]'::jsonb),plugin_policy,
 plugin_tool_ceilings,sandbox_policy,separation_of_duties,updated_by,updated_at
 FROM platform_workspace_employee_resource_policies
 WHERE workspace_id=$1 AND agent_id=$2`, w, agentID).
		Scan(&out.SkillPolicy, &rawSkillIDs, &out.PluginPolicy, &rawCeilings, &rawSandbox, &rawSoD, &updatedBy, &updatedAt)
	if errors.Is(err, sql.ErrNoRows) {
		return out, nil
	}
	if err != nil {
		return out, err
	}
	if out.SkillIDs, err = unmarshalStringSlice(rawSkillIDs); err != nil {
		return out, err
	}
	if len(rawCeilings) > 0 {
		if err = json.Unmarshal(rawCeilings, &out.PluginToolCeilings); err != nil {
			return out, err
		}
	}
	if out.PluginToolCeilings == nil {
		out.PluginToolCeilings = map[string]service.PluginToolCeiling{}
	}
	if len(rawSandbox) > 0 {
		if err = json.Unmarshal(rawSandbox, &out.SandboxPolicy); err != nil {
			return out, err
		}
	}
	if out.SandboxPolicy.AllowedPersistentSandboxIDs == nil {
		out.SandboxPolicy.AllowedPersistentSandboxIDs = []string{}
	}
	if len(rawSoD) > 0 {
		if err = json.Unmarshal(rawSoD, &out.SeparationOfDuties); err != nil {
			return out, err
		}
	}
	if out.SeparationOfDuties.RequireReviewBeforePlugins == nil {
		out.SeparationOfDuties.RequireReviewBeforePlugins = []string{}
	}
	if out.SeparationOfDuties.RequireHumanGateBeforePlugins == nil {
		out.SeparationOfDuties.RequireHumanGateBeforePlugins = []string{}
	}
	if out.SeparationOfDuties.AllowedReviewerIDs == nil {
		out.SeparationOfDuties.AllowedReviewerIDs = []string{}
	}
	if updatedBy.Valid {
		v := updatedBy.String
		out.UpdatedBy = &v
	}
	if updatedAt.Valid {
		t := updatedAt.Time
		out.UpdatedAt = &t
	}
	return out, nil
}

func (s *Store) GetEmployeeResourcePolicy(ctx context.Context, w, actor, agentID string) (service.EmployeeResourcePolicy, error) {
	var out service.EmployeeResourcePolicy
	tx, err := s.DB.BeginTx(ctx, &sql.TxOptions{ReadOnly: true})
	if err != nil {
		return out, err
	}
	defer func() { _ = tx.Rollback() }() //nolint:errcheck // Read-only transaction.
	if actor != "" {
		if err = checkWorkspaceRole(ctx, tx, w, actor, false, false); err != nil {
			return out, err
		}
	}
	var exists bool
	if err = tx.QueryRowContext(ctx, `SELECT EXISTS(SELECT 1 FROM platform_agents WHERE workspace_id=$1 AND id=$2)`, w, agentID).Scan(&exists); err != nil {
		return out, err
	}
	if !exists {
		return out, service.Fail("resource_not_found", 404, "员工不存在")
	}
	return loadEmployeeResourcePolicyTx(ctx, tx, w, agentID)
}

func (s *Store) PutEmployeeResourcePolicy(ctx context.Context, w, actor, agentID string, in service.EmployeeResourcePolicyInput) (service.EmployeeResourcePolicy, error) {
	var out service.EmployeeResourcePolicy
	tx, err := s.DB.BeginTx(ctx, nil)
	if err != nil {
		return out, err
	}
	defer func() { _ = tx.Rollback() }() //nolint:errcheck // Commit owns success.
	if err = lockWorkspaceRole(ctx, tx, w, actor, true); err != nil {
		return out, err
	}
	var exists bool
	if err = tx.QueryRowContext(ctx, `SELECT EXISTS(SELECT 1 FROM platform_agents WHERE workspace_id=$1 AND id=$2 FOR SHARE)`, w, agentID).Scan(&exists); err != nil {
		return out, err
	}
	if !exists {
		return out, service.Fail("resource_not_found", 404, "员工不存在")
	}
	skillIDsJSON, err := json.Marshal(in.SkillIDs)
	if err != nil {
		return out, err
	}
	ceilingsJSON, err := json.Marshal(in.PluginToolCeilings)
	if err != nil {
		return out, err
	}
	sandboxJSON, err := json.Marshal(in.SandboxPolicy)
	if err != nil {
		return out, err
	}
	sodJSON, err := json.Marshal(in.SeparationOfDuties)
	if err != nil {
		return out, err
	}
	_, err = tx.ExecContext(ctx, `INSERT INTO platform_workspace_employee_resource_policies(
 workspace_id,agent_id,skill_policy,skill_ids,plugin_policy,plugin_tool_ceilings,sandbox_policy,separation_of_duties,updated_by,updated_at)
 VALUES($1,$2,$3,ARRAY(SELECT (jsonb_array_elements_text($4::jsonb))::uuid),$5,$6,$7,$8,$9,now())
 ON CONFLICT (workspace_id,agent_id) DO UPDATE SET
 skill_policy=EXCLUDED.skill_policy,
 skill_ids=EXCLUDED.skill_ids,
 plugin_policy=EXCLUDED.plugin_policy,
 plugin_tool_ceilings=EXCLUDED.plugin_tool_ceilings,
 sandbox_policy=EXCLUDED.sandbox_policy,
 separation_of_duties=EXCLUDED.separation_of_duties,
 updated_by=EXCLUDED.updated_by,
 updated_at=now()`,
		w, agentID, in.SkillPolicy, skillIDsJSON, in.PluginPolicy, ceilingsJSON, sandboxJSON, sodJSON, nullID(actor))
	if err != nil {
		return out, err
	}
	out, err = loadEmployeeResourcePolicyTx(ctx, tx, w, agentID)
	if err != nil {
		return out, err
	}
	return out, tx.Commit()
}

func skillAllowedByPolicy(policy service.EmployeeResourcePolicy, skillID string) bool {
	switch policy.SkillPolicy {
	case service.ResourcePoolPolicyAllowlist:
		return slices.Contains(policy.SkillIDs, skillID)
	case service.ResourcePoolPolicyDenylist:
		return !slices.Contains(policy.SkillIDs, skillID)
	default:
		return true
	}
}

func pluginAllowedByPolicy(policy service.EmployeeResourcePolicy, pluginID, toolName string) bool {
	ceiling, hasCeiling := policy.PluginToolCeilings[pluginID]
	switch policy.PluginPolicy {
	case service.ResourcePoolPolicyAllowlist:
		if !hasCeiling {
			return false
		}
		if len(ceiling.ToolNames) > 0 && toolName != "" && !slices.Contains(ceiling.ToolNames, toolName) {
			return false
		}
		return true
	case service.ResourcePoolPolicyDenylist:
		if !hasCeiling {
			return true
		}
		if len(ceiling.ToolNames) == 0 {
			return false
		}
		return toolName == "" || !slices.Contains(ceiling.ToolNames, toolName)
	default:
		if hasCeiling && len(ceiling.ToolNames) > 0 && toolName != "" {
			return slices.Contains(ceiling.ToolNames, toolName)
		}
		return true
	}
}

func (s *Store) ListEmployeePoolCapabilities(ctx context.Context, w, actor, agentID string) (service.EmployeePoolCapabilities, error) {
	out := service.EmployeePoolCapabilities{
		AgentID:   agentID,
		Skills:    []service.PoolSkillItem{},
		Plugins:   []service.PoolPluginItem{},
		Sandboxes: []service.PoolSandboxItem{},
	}
	tx, err := s.DB.BeginTx(ctx, &sql.TxOptions{ReadOnly: true})
	if err != nil {
		return out, err
	}
	defer func() { _ = tx.Rollback() }() //nolint:errcheck // Read-only transaction.
	if actor != "" {
		if err = checkWorkspaceRole(ctx, tx, w, actor, false, false); err != nil {
			return out, err
		}
	}
	policy, err := loadEmployeeResourcePolicyTx(ctx, tx, w, agentID)
	if err != nil {
		return out, err
	}
	out.Policy = policy
	// 1. Enabled workspace & official skills filtered by employee ceiling.
	sRows, err := tx.QueryContext(ctx, `SELECT id,current_version_id,name,description,CASE WHEN workspace_id IS NULL THEN 'official' ELSE 'workspace' END
 FROM platform_skills WHERE (workspace_id=$1 OR (workspace_id IS NULL AND listed)) AND enabled AND archived_at IS NULL
 ORDER BY created_at DESC,id`, w)
	if err != nil {
		return out, err
	}
	defer func() { _ = sRows.Close() }() //nolint:errcheck // Explicit close checked below.
	for sRows.Next() {
		var item service.PoolSkillItem
		if err = sRows.Scan(&item.ID, &item.VersionID, &item.Name, &item.Description, &item.Scope); err != nil {
			return out, errors.Join(err, sRows.Close())
		}
		if skillAllowedByPolicy(policy, item.ID) {
			out.Skills = append(out.Skills, item)
		}
	}
	if err = errors.Join(sRows.Err(), sRows.Close()); err != nil {
		return out, err
	}

	// 2. Enabled workspace & official MCP plugins + effective connection tools filtered by ceiling.
	pRows, err := tx.QueryContext(ctx, `SELECT p.id,v.id,v.name,v.description,
 CASE WHEN p.workspace_id IS NULL THEN 'official' ELSE 'workspace' END,
 COALESCE((SELECT c.tools FROM platform_plugin_effective_connections c
   WHERE c.workspace_id=$1 AND c.plugin_id=p.id AND c.plugin_version_id=v.id
   AND (c.agent_id IS NULL OR c.agent_id=$2) AND c.enabled AND (c.validated OR v.auth_type='none')
   ORDER BY (c.agent_id=$2) DESC,c.default_connection DESC,c.id LIMIT 1),'[]'::jsonb),
 EXISTS(SELECT 1 FROM platform_plugin_effective_connections c
   WHERE c.workspace_id=$1 AND c.plugin_id=p.id AND c.plugin_version_id=v.id
   AND (c.agent_id IS NULL OR c.agent_id=$2) AND c.enabled AND (c.validated OR v.auth_type='none'))
 FROM platform_plugins p JOIN platform_plugin_versions v ON v.id=p.current_version_id
 WHERE (p.workspace_id=$1 OR (p.workspace_id IS NULL AND p.listed)) AND p.enabled AND p.archived_at IS NULL AND v.distribution='manual'
 ORDER BY p.created_at DESC,p.id`, w, agentID)
	if err != nil {
		return out, err
	}
	defer func() { _ = pRows.Close() }() //nolint:errcheck // Explicit close checked below.
	for pRows.Next() {
		var item service.PoolPluginItem
		var rawTools []byte
		if err = pRows.Scan(&item.ID, &item.VersionID, &item.Name, &item.Description, &item.Scope, &rawTools, &item.ConnectionReady); err != nil {
			return out, errors.Join(err, pRows.Close())
		}
		if !pluginAllowedByPolicy(policy, item.ID, "") {
			continue
		}
		item.RequiresReviewGate = slices.Contains(policy.SeparationOfDuties.RequireReviewBeforePlugins, item.ID)
		item.RequiresHumanGate = slices.Contains(policy.SeparationOfDuties.RequireHumanGateBeforePlugins, item.ID)
		var discovered []struct {
			Name         string `json:"name"`
			SchemaDigest string `json:"schema_digest"`
			ReadOnly     bool   `json:"read_only"`
		}
		if len(rawTools) > 0 {
			if err = json.Unmarshal(rawTools, &discovered); err != nil {
				return out, errors.Join(err, pRows.Close())
			}
		}
		item.Tools = []service.PoolPluginToolItem{}
		for _, t := range discovered {
			if t.Name != "" && pluginAllowedByPolicy(policy, item.ID, t.Name) {
				item.Tools = append(item.Tools, service.PoolPluginToolItem{Name: t.Name, SchemaDigest: t.SchemaDigest, ReadOnly: t.ReadOnly})
			}
		}
		out.Plugins = append(out.Plugins, item)
	}
	if err = errors.Join(pRows.Err(), pRows.Close()); err != nil {
		return out, err
	}

	// 3. Active workspace persistent sandboxes permitted by sandbox policy.
	bRows, err := tx.QueryContext(ctx, `SELECT id,name,lifecycle_kind,repo_kind,state
 FROM manager_conversation_sandboxes
 WHERE workspace_id=$1 AND pool_managed AND lifecycle='active' AND lifecycle_kind='persistent'
 ORDER BY created_at DESC,id`, w)
	if err != nil {
		return out, err
	}
	defer func() { _ = bRows.Close() }() //nolint:errcheck // Explicit close checked below.
	for bRows.Next() {
		var sb service.PoolSandboxItem
		if err = bRows.Scan(&sb.ID, &sb.Name, &sb.LifecycleKind, &sb.RepoKind, &sb.State); err != nil {
			return out, errors.Join(err, bRows.Close())
		}
		if len(policy.SandboxPolicy.AllowedPersistentSandboxIDs) == 0 || slices.Contains(policy.SandboxPolicy.AllowedPersistentSandboxIDs, sb.ID) {
			out.Sandboxes = append(out.Sandboxes, sb)
		}
	}
	return out, errors.Join(bRows.Err(), bRows.Close())
}

func (s *Store) synthesizeStepLeaseTx(ctx context.Context, tx *sql.Tx, req stepLeaseRequest) (string, *platform.ExecutionCapabilities, error) {
	targetPolicy, err := loadEmployeeResourcePolicyTx(ctx, tx, req.WorkspaceID, req.TargetAgentID)
	if err != nil {
		return "", nil, err
	}
	grantorPolicy := targetPolicy
	if req.GrantorAgentID != "" && req.GrantorAgentID != req.TargetAgentID {
		grantorPolicy, err = loadEmployeeResourcePolicyTx(ctx, tx, req.WorkspaceID, req.GrantorAgentID)
		if err != nil {
			return "", nil, err
		}
	}
	leaseID := service.NewID()
	pack := platform.CapabilityPackage{
		ID:          leaseID,
		AgentID:     req.TargetAgentID,
		Name:        "step-lease",
		Description: "Ephemeral step-level capability lease",
		Enabled:     true,
		Version:     1,
		Skills:      []platform.PackageSkill{},
		Plugins:     []platform.PackagePlugin{},
	}
	accounts := []platform.RuntimeAccountPin{}
	for _, skillID := range req.SkillIDs {
		if !skillAllowedByPolicy(targetPolicy, skillID) {
			return "", nil, service.Fail("lease_skill_exceeds_ceiling", 403, "请求的 Skill 超出该员工的工作区资源池权限上限")
		}
		var versionID string
		err = tx.QueryRowContext(ctx, `SELECT current_version_id FROM platform_skills
 WHERE id=$1 AND (workspace_id=$2 OR workspace_id IS NULL) AND enabled AND archived_at IS NULL FOR SHARE`, skillID, req.WorkspaceID).Scan(&versionID)
		if errors.Is(err, sql.ErrNoRows) {
			return "", nil, service.Fail("lease_skill_unavailable", 404, "请求的 Skill 不存在或已停用")
		}
		if err != nil {
			return "", nil, err
		}
		pack.Skills = append(pack.Skills, platform.PackageSkill{SkillID: skillID, VersionID: versionID})
	}
	for _, mp := range req.MCPTools {
		if err = checkPluginSoDGatesTx(ctx, tx, req, grantorPolicy, targetPolicy, mp.PluginID); err != nil {
			return "", nil, err
		}
		for _, toolName := range mp.ToolNames {
			if !pluginAllowedByPolicy(targetPolicy, mp.PluginID, toolName) {
				return "", nil, service.Fail("lease_plugin_exceeds_ceiling", 403, "请求的 MCP 工具超出该员工的工作区资源池权限上限")
			}
		}
		pin, accPin, err := resolveLeasedPluginPinTx(ctx, tx, req.WorkspaceID, req.TargetAgentID, mp)
		if err != nil {
			return "", nil, err
		}
		pack.Plugins = append(pack.Plugins, pin)
		if accPin != nil {
			accounts = append(accounts, *accPin)
		}
	}
	caps := &platform.ExecutionCapabilities{
		ID:       leaseID,
		Packages: []platform.CapabilityPackage{pack},
		Accounts: accounts,
	}
	return leaseID, caps, nil
}

func checkPluginSoDGatesTx(ctx context.Context, tx *sql.Tx, req stepLeaseRequest, grantorPolicy, targetPolicy service.EmployeeResourcePolicy, pluginID string) error {
	needReview := slices.Contains(grantorPolicy.SeparationOfDuties.RequireReviewBeforePlugins, pluginID) ||
		slices.Contains(targetPolicy.SeparationOfDuties.RequireReviewBeforePlugins, pluginID)
	if needReview {
		var approved bool
		if err := tx.QueryRowContext(ctx, `SELECT EXISTS(
 SELECT 1 FROM manager_task_step_runs
 WHERE workspace_id=$1 AND task_id=$2 AND edition=$3
 AND session_role='reviewer' AND review_verdict='approved' AND agent_id<>$4)`,
			req.WorkspaceID, req.TaskID, req.Edition, req.TargetAgentID).Scan(&approved); err != nil {
			return err
		}
		if !approved {
			return service.Fail("review_gate_required", 403, "该 MCP 插件受职责分离保护，须先由独立 Reviewer 审核通过后才能调配")
		}
	}
	needHuman := slices.Contains(grantorPolicy.SeparationOfDuties.RequireHumanGateBeforePlugins, pluginID) ||
		slices.Contains(targetPolicy.SeparationOfDuties.RequireHumanGateBeforePlugins, pluginID)
	if needHuman {
		var approved bool
		if err := tx.QueryRowContext(ctx, `SELECT EXISTS(
 SELECT 1 FROM manager_human_requests
 WHERE workspace_id=$1 AND card_task_id=$2 AND card_edition=$3 AND state='approved')`,
			req.WorkspaceID, req.TaskID, req.Edition).Scan(&approved); err != nil {
			return err
		}
		if !approved {
			return service.Fail("human_gate_required", 403, "该 MCP 插件受上线门禁保护，须先经过人工确认批准后才能调配")
		}
	}
	return nil
}

func resolveLeasedPluginPinTx(ctx context.Context, tx *sql.Tx, w, agentID string, mp service.StepLeaseMCPTool) (platform.PackagePlugin, *platform.RuntimeAccountPin, error) {
	var versionID, authType string
	err := tx.QueryRowContext(ctx, `SELECT v.id,v.auth_type FROM platform_plugins p
 JOIN platform_plugin_versions v ON v.id=p.current_version_id
 WHERE p.id=$1 AND (p.workspace_id=$2 OR p.workspace_id IS NULL) AND p.enabled AND p.archived_at IS NULL AND v.distribution='manual'
 FOR SHARE OF p`, mp.PluginID, w).Scan(&versionID, &authType)
	if errors.Is(err, sql.ErrNoRows) {
		return platform.PackagePlugin{}, nil, service.Fail("lease_plugin_unavailable", 404, "请求的 MCP 插件不存在或已停用")
	}
	if err != nil {
		return platform.PackagePlugin{}, nil, err
	}
	var connID, ownerType string
	var connVer int64
	var rawTools []byte
	err = tx.QueryRowContext(ctx, `SELECT c.id,c.version,c.owner_type,c.tools
 FROM platform_plugin_effective_connections c
 WHERE c.workspace_id=$1 AND c.plugin_id=$2 AND c.plugin_version_id=$3
 AND (c.agent_id IS NULL OR c.agent_id=$4) AND c.enabled AND (c.validated OR $5='none')
 ORDER BY (c.agent_id=$4) DESC,c.default_connection DESC,c.id LIMIT 1`,
		w, mp.PluginID, versionID, agentID, authType).Scan(&connID, &connVer, &ownerType, &rawTools)
	if errors.Is(err, sql.ErrNoRows) {
		return platform.PackagePlugin{}, nil, service.Fail("plugin_connection_required", 409, "目标 MCP 插件尚未配置可用的工作区或员工连接")
	}
	if err != nil {
		return platform.PackagePlugin{}, nil, err
	}
	var discovered []struct {
		Name         string `json:"name"`
		SchemaDigest string `json:"schema_digest"`
	}
	if len(rawTools) > 0 {
		if err = json.Unmarshal(rawTools, &discovered); err != nil {
			return platform.PackagePlugin{}, nil, err
		}
	}
	digestByName := make(map[string]string, len(discovered))
	for _, t := range discovered {
		if t.Name != "" {
			digestByName[t.Name] = t.SchemaDigest
		}
	}
	grants := make([]platform.PluginToolGrant, 0, len(mp.ToolNames))
	for _, name := range mp.ToolNames {
		digest, ok := digestByName[name]
		if !ok {
			return platform.PackagePlugin{}, nil, service.Fail("lease_tool_not_available", 403, "目标 MCP 连接中未发现已验证的工具 "+name)
		}
		grants = append(grants, platform.PluginToolGrant{Name: name, SchemaDigest: digest})
	}
	pin := platform.PackagePlugin{PluginID: mp.PluginID, VersionID: versionID, ToolGrants: &grants}
	accPin := &platform.RuntimeAccountPin{
		PluginID:        mp.PluginID,
		ID:              connID,
		Version:         connVer,
		PluginVersionID: versionID,
		Source:          ownerType,
	}
	return pin, accPin, nil
}

func (s *Store) persistStepLeaseRowTx(ctx context.Context, tx *sql.Tx, leaseID string, d swarmDispatchCtx, runID, sessionID string, spec service.DispatchStepSpec, caps *platform.ExecutionCapabilities) error {
	return insertStepLeaseRowTx(ctx, tx, leaseID, d.workspaceID, d.taskID, runID, sessionID, d.agentID, d.agentID, d.originInputID, spec.BuiltinProfile, spec.LeaseSkillIDs, spec.LeaseMCPTools, caps)
}

func insertStepLeaseRowTx(ctx context.Context, tx *sql.Tx, leaseID, w, taskID, runID, sessionID, grantorAgentID, targetAgentID, originInputID, builtinProfile string, skillIDs []string, mcpTools []service.StepLeaseMCPTool, caps *platform.ExecutionCapabilities) error {
	if skillIDs == nil {
		skillIDs = []string{}
	}
	if mcpTools == nil {
		mcpTools = []service.StepLeaseMCPTool{}
	}
	if builtinProfile == "" {
		builtinProfile = service.BuiltinProfileRWFull
	}
	skillsJSON, err := json.Marshal(skillIDs)
	if err != nil {
		return err
	}
	pluginsJSON, err := json.Marshal(mcpTools)
	if err != nil {
		return err
	}
	capsJSON := []byte(`{"packages":[]}`)
	if caps != nil {
		if capsJSON, err = json.Marshal(caps); err != nil {
			return err
		}
	}
	_, err = tx.ExecContext(ctx, `INSERT INTO manager_step_capability_leases(
 id,workspace_id,task_id,step_run_id,session_id,granted_by_agent_id,target_agent_id,origin_input_id,
 leased_skills,leased_plugins,builtin_profile,synthesized_capabilities,state)
 VALUES($1,$2,$3,$4,$5,$6,$7,NULLIF($8,'')::uuid,$9,$10,$11,$12,'active')`,
		leaseID, w, taskID, runID, sessionID, grantorAgentID, targetAgentID, originInputID,
		skillsJSON, pluginsJSON, builtinProfile, capsJSON)
	return err
}
