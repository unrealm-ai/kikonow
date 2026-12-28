package repository

import (
	"context"
	"database/sql"
	"errors"

	"github.com/unrealm-ai/kikonow/backend/internal/platform/service"
)

type HostedAssistantStore struct {
	DB *sql.DB
}

// ProvisionNext retries technical failures without leaving partially created employees or packages.
func (s *HostedAssistantStore) ProvisionNext(ctx context.Context) (bool, error) {
	tx, err := s.DB.BeginTx(ctx, nil)
	if err != nil {
		return false, err
	}
	defer tx.Rollback() //nolint:errcheck // Commit owns success.
	var w string
	err = tx.QueryRowContext(ctx, `SELECT workspace_id FROM platform_assistant_provisioning WHERE status='pending'
 AND next_attempt_at<=now() ORDER BY next_attempt_at,workspace_id LIMIT 1 FOR UPDATE SKIP LOCKED`).Scan(&w)
	if errors.Is(err, sql.ErrNoRows) {
		return s.bindWaitingAssistant(ctx, tx)
	}
	if err != nil {
		return false, err
	}
	if _, err = tx.ExecContext(ctx, "SAVEPOINT assistant_attempt"); err != nil {
		return false, err
	}
	status, err := s.provision(ctx, tx, w)
	if err != nil {
		if _, restoreErr := tx.ExecContext(ctx, "ROLLBACK TO assistant_attempt"); restoreErr != nil {
			return false, errors.Join(err, restoreErr)
		}
		if _, retryErr := tx.ExecContext(ctx, `UPDATE platform_assistant_provisioning SET attempts=attempts+1,
 status=CASE WHEN attempts+1>=5 THEN 'failed' ELSE 'pending' END,
 next_attempt_at=now()+(15*(attempts+1)*interval '1 second') WHERE workspace_id=$1`, w); retryErr != nil {
			return false, errors.Join(err, retryErr)
		}
		return false, errors.Join(err, tx.Commit())
	}
	if _, err = tx.ExecContext(ctx, "UPDATE platform_assistant_provisioning SET status=$2 WHERE workspace_id=$1", w, status); err != nil {
		return false, err
	}
	return true, tx.Commit()
}

func (s *HostedAssistantStore) provision(ctx context.Context, tx *sql.Tx, w string) (string, error) {
	return s.provisionWorkspaceAssistant(ctx, tx, w)
}

func (s *HostedAssistantStore) provisionWorkspaceAssistant(ctx context.Context, tx *sql.Tx, w string) (string, error) {
	var existing, owner string
	if err := tx.QueryRowContext(ctx, `SELECT COALESCE(assistant_agent_id::text,'') FROM platform_workspaces
 WHERE id=$1 FOR UPDATE`, w).Scan(&existing); err != nil || existing != "" {
		return "provisioned", err
	}
	err := tx.QueryRowContext(ctx, `SELECT user_id FROM platform_members
 WHERE workspace_id=$1 AND role='owner' AND status='active' FOR SHARE`, w).Scan(&owner)
	if err != nil {
		return "", err
	}
	m := &modelTx{tx: tx, workspace: w}
	at := &agentTx{model: m}
	a := service.Agent{ID: service.NewID(), Name: "KIKO 助手", Role: "体验 AI 员工工作方式，帮你配置自己的 AI 员工。",
		Instruction: "你是 KIKO 助手。根据用户需要推进任务；样例工具不代表真实业务操作。", IsAssistant: true,
		Enabled: true, Version: 1, ConfigVersion: 1, AdmissionEpoch: 1}
	if err = selectAssistantModel(ctx, tx, w, &a); err != nil {
		return "", err
	}
	if err = at.Create(ctx, a, owner); err != nil {
		return "", err
	}
	if err = (&packageTx{model: m}).Save(ctx, service.NewAssistantDemoPackage(a.ID), true); err != nil {
		return "", err
	}

	_, err = tx.ExecContext(ctx, "UPDATE platform_workspaces SET assistant_agent_id=$2 WHERE id=$1", w, a.ID)
	return "provisioned", err
}

// An assistant without a binding must not run against a changing implicit default.
// Pick the platform default first, otherwise the first usable workspace model.
const assistantModelCandidates = `SELECT local_id, official_id, protocol FROM (
 SELECT '' AS local_id,id::text AS official_id,protocol,0 AS priority,created_at
 FROM platform_proxy_models WHERE enabled AND validated AND is_default
 UNION ALL SELECT id::text,'',protocol,1,created_at FROM platform_model_profiles
 WHERE workspace_id=w.id AND enabled AND validated AND (protocol<>'codex_local' OR
 EXISTS (SELECT FROM platform_developer_mode_settings WHERE singleton AND enabled))
 ) candidates ORDER BY priority,created_at,COALESCE(NULLIF(local_id,''),official_id) LIMIT 1`

func selectAssistantModel(ctx context.Context, tx *sql.Tx, w string, a *service.Agent) error {
	var protocol string
	err := tx.QueryRowContext(ctx, `SELECT c.* FROM platform_workspaces w CROSS JOIN LATERAL (`+assistantModelCandidates+`) c WHERE w.id=$1`, w).
		Scan(&a.ModelProfileID, &a.PlatformModelID, &protocol)
	if errors.Is(err, sql.ErrNoRows) {
		return nil
	}
	if err == nil {
		a.Harness, err = service.NormalizeEmployeeHarness("", protocol)
	}
	return err
}

func (s *HostedAssistantStore) bindWaitingAssistant(ctx context.Context, tx *sql.Tx) (bool, error) {
	var w string
	err := tx.QueryRowContext(ctx, `SELECT w.id FROM platform_workspaces w JOIN platform_agents a ON a.id=w.assistant_agent_id
 CROSS JOIN LATERAL (`+assistantModelCandidates+`) c WHERE a.follows_default_model
 ORDER BY w.id LIMIT 1 FOR UPDATE OF w SKIP LOCKED`).Scan(&w)
	if errors.Is(err, sql.ErrNoRows) {
		return false, nil
	}
	if err != nil {
		return false, err
	}
	if err = (&modelTx{tx: tx, workspace: w}).bindUnconfiguredAssistant(ctx); err != nil {
		return false, err
	}
	return true, tx.Commit()
}

// Caller holds the workspace row lock, shared by model saves and provisioning.
func (t *modelTx) bindUnconfiguredAssistant(ctx context.Context) error {
	a := service.Agent{IsAssistant: true}
	if err := selectAssistantModel(ctx, t.tx, t.workspace, &a); err != nil {
		return err
	}
	if a.ModelProfileID == "" && a.PlatformModelID == "" {
		return nil
	}
	err := t.tx.QueryRowContext(ctx, `UPDATE platform_agents SET
 model_profile_id=NULLIF($2,'')::uuid,platform_model_id=NULLIF($3,'')::uuid,harness=$4,follows_default_model=false,
 version=version+1,config_version=config_version+1,updated_at=now()
 WHERE workspace_id=$1 AND id=(SELECT assistant_agent_id FROM platform_workspaces WHERE id=$1) AND follows_default_model
 RETURNING id,name,role,avatar,instruction,config_version`, t.workspace, a.ModelProfileID, a.PlatformModelID, a.Harness).
		Scan(&a.ID, &a.Name, &a.Role, &a.Avatar, &a.Instruction, &a.ConfigVersion)
	if errors.Is(err, sql.ErrNoRows) {
		return nil
	}
	if err != nil {
		return err
	}
	return (&agentTx{model: t}).saveVersion(ctx, a)
}

func (s *HostedAssistantStore) Entry(ctx context.Context, workspace, actor string) (service.AssistantEntry, error) {
	out := service.AssistantEntry{Cards: []service.AssistantCard{}}
	err := s.DB.QueryRowContext(ctx, `SELECT a.id FROM platform_workspaces w
 JOIN platform_agents a ON a.workspace_id=w.id AND a.id=w.assistant_agent_id AND a.enabled
 WHERE w.id=$1 AND platform_agent_web_allowed(w.id,a.id,$2)`, workspace, actor).Scan(&out.AgentID)
	if errors.Is(err, sql.ErrNoRows) {
		err = s.DB.QueryRowContext(ctx, `SELECT EXISTS(SELECT FROM platform_assistant_provisioning p
 JOIN platform_members m ON m.workspace_id=p.workspace_id AND m.user_id=$2 AND m.status='active'
 WHERE p.workspace_id=$1 AND p.status='pending')`, workspace, actor).Scan(&out.Pending)
		return out, err
	}
	if err != nil {
		return out, err
	}
	ok, err := s.ToolAllowed(ctx, workspace, actor, out.AgentID, "demo", nil)
	if err != nil {
		return out, err
	}
	if ok {
		out.Cards = service.AssistantCards()
	}
	err = s.DB.QueryRowContext(ctx, `SELECT s.reset_version, COALESCE(a.market_onboarding_collapsed_version >= s.reset_version, false)
 FROM platform_market_onboarding_settings s
 JOIN platform_accounts a ON a.id=$1
 WHERE s.singleton`, actor).Scan(&out.OnboardingResetVersion, &out.OnboardingCollapsed)
	if err != nil {
		return out, err
	}
	if err = s.loadAssistantOverview(ctx, workspace, actor, &out); err != nil {
		return out, err
	}
	return out, nil
}

func (s *HostedAssistantStore) loadAssistantOverview(ctx context.Context, workspace, actor string, out *service.AssistantEntry) error {
	rows, err := s.DB.QueryContext(ctx, `SELECT provider,enabled,
 (enabled AND applied_status='running' AND applied_generation=connection_generation AND applied_revision=config_revision)
 FROM platform_channel_bindings
 WHERE workspace_id=$1 AND agent_id=$2
 ORDER BY provider`, workspace, out.AgentID)
	if err != nil {
		return err
	}
	defer func() { _ = rows.Close() }() //nolint:errcheck // Iteration errors checked below.
	channels := []service.AssistantChannelStatus{}
	for rows.Next() {
		var c service.AssistantChannelStatus
		if err = rows.Scan(&c.Provider, &c.Enabled, &c.Connected); err != nil {
			return err
		}
		channels = append(channels, c)
	}
	if err = rows.Err(); err != nil {
		return err
	}
	out.ConnectedChannels = channels
	return s.DB.QueryRowContext(ctx, `SELECT count(*) FROM platform_projects
 WHERE workspace_id=$1 AND status='active' AND platform_project_member_allowed($1,id,$2::uuid)`, workspace, actor).Scan(&out.ProjectCount)
}

func (s *HostedAssistantStore) WorkspaceChannels(ctx context.Context, workspace, actor string) (service.WorkspaceChannelsOverview, error) {
	out := service.WorkspaceChannelsOverview{Channels: []service.WorkspaceChannelSummary{}}
	var role string
	err := s.DB.QueryRowContext(ctx, `SELECT role FROM platform_members WHERE workspace_id=$1 AND user_id=$2 AND status='active'`, workspace, actor).Scan(&role)
	if errors.Is(err, sql.ErrNoRows) {
		return out, service.Fail("workspace_forbidden", 403, "没有工作区访问权限")
	}
	if err != nil {
		return out, err
	}
	out.CanManage = role == "owner" || role == "admin"
	var agentID, name, avatar string
	var enabled, pending bool
	err = s.DB.QueryRowContext(ctx, `SELECT COALESCE(a.id::text,''),COALESCE(a.name,''),COALESCE(a.avatar,''),COALESCE(a.enabled,false),
 COALESCE((SELECT p.status='pending' FROM platform_assistant_provisioning p WHERE p.workspace_id=w.id),false)
 FROM platform_workspaces w LEFT JOIN platform_agents a ON a.workspace_id=w.id AND a.id=w.assistant_agent_id
 WHERE w.id=$1`, workspace).Scan(&agentID, &name, &avatar, &enabled, &pending)
	if errors.Is(err, sql.ErrNoRows) {
		return out, service.Fail("not_found", 404, "工作区不存在")
	}
	if err != nil {
		return out, err
	}
	out.SuperAgent = service.WorkspaceSuperAgentSummary{
		AgentID: agentID,
		Name:    name,
		Avatar:  avatar,
		Ready:   agentID != "" && enabled,
		Pending: agentID == "" && pending,
	}
	byProvider := map[string]service.WorkspaceChannelSummary{}
	if agentID != "" {
		rows, qErr := s.DB.QueryContext(ctx, `SELECT provider,enabled,
 (enabled AND applied_status='running' AND applied_generation=connection_generation AND applied_revision=config_revision),
 applied_status,applied_error,app_id
 FROM platform_channel_bindings
 WHERE workspace_id=$1 AND agent_id=$2`, workspace, agentID)
		if qErr != nil {
			return out, qErr
		}
		defer func() { _ = rows.Close() }() //nolint:errcheck // Iteration errors checked below.
		for rows.Next() {
			var c service.WorkspaceChannelSummary
			c.Configured = true
			var appID string
			if err = rows.Scan(&c.Provider, &c.Enabled, &c.Connected, &c.AppliedStatus, &c.AppliedError, &appID); err != nil {
				return out, err
			}
			if out.CanManage {
				c.AppID = appID
			}
			byProvider[c.Provider] = c
		}
		if err = rows.Err(); err != nil {
			return out, err
		}
	}
	for _, provider := range []string{"feishu", "dingtalk", "wecom"} {
		if item, ok := byProvider[provider]; ok {
			out.Channels = append(out.Channels, item)
		} else {
			out.Channels = append(out.Channels, service.WorkspaceChannelSummary{Provider: provider})
		}
	}
	if err = s.DB.QueryRowContext(ctx, `SELECT count(*) FROM platform_channel_bindings
 WHERE workspace_id=$1 AND enabled AND (NULLIF($2,'')::uuid IS NULL OR agent_id<>NULLIF($2,'')::uuid)`, workspace, agentID).Scan(&out.LegacyAgentBindingCount); err != nil {
		return out, err
	}
	return out, nil
}

func (s *HostedAssistantStore) EnsureWorkspaceAssistant(ctx context.Context, workspace, actor string) (service.EnsureSuperAgentResult, error) {
	var out service.EnsureSuperAgentResult
	tx, err := s.DB.BeginTx(ctx, nil)
	if err != nil {
		return out, err
	}
	defer func() { _ = tx.Rollback() }() //nolint:errcheck // Commit owns success.
	var role string
	err = tx.QueryRowContext(ctx, `SELECT role FROM platform_members WHERE workspace_id=$1 AND user_id=$2 AND status='active' FOR SHARE`, workspace, actor).Scan(&role)
	if errors.Is(err, sql.ErrNoRows) || err == nil && role != "owner" && role != "admin" {
		return out, service.Fail("forbidden", 403, "只有工作区管理员可初始化 AI 助手")
	}
	if err != nil {
		return out, err
	}
	var existing string
	err = tx.QueryRowContext(ctx, `SELECT COALESCE(assistant_agent_id::text,'') FROM platform_workspaces WHERE id=$1 FOR UPDATE`, workspace).Scan(&existing)
	if errors.Is(err, sql.ErrNoRows) {
		return out, service.Fail("not_found", 404, "工作区不存在")
	}
	if err != nil {
		return out, err
	}
	if existing == "" {
		if _, err = s.provisionWorkspaceAssistant(ctx, tx, workspace); err != nil {
			return out, err
		}
		if _, err = tx.ExecContext(ctx, `INSERT INTO platform_assistant_provisioning(workspace_id,status) VALUES($1,'provisioned')
 ON CONFLICT(workspace_id) DO UPDATE SET status='provisioned'`, workspace); err != nil {
			return out, err
		}
		out.Created = true
	}
	if err = tx.QueryRowContext(ctx, `SELECT a.id,a.name FROM platform_workspaces w
 JOIN platform_agents a ON a.workspace_id=w.id AND a.id=w.assistant_agent_id
 WHERE w.id=$1`, workspace).Scan(&out.AgentID, &out.Name); err != nil {
		return out, err
	}
	return out, tx.Commit()
}

func (s *HostedAssistantStore) ResolveWorkspaceAssistant(ctx context.Context, workspace, actor string) (string, error) {
	var role string
	err := s.DB.QueryRowContext(ctx, `SELECT role FROM platform_members WHERE workspace_id=$1 AND user_id=$2 AND status='active'`, workspace, actor).Scan(&role)
	if errors.Is(err, sql.ErrNoRows) || err == nil && role != "owner" && role != "admin" {
		return "", service.Fail("forbidden", 403, "只有工作区管理员可配置工作区渠道")
	}
	if err != nil {
		return "", err
	}
	var agentID string
	err = s.DB.QueryRowContext(ctx, `SELECT COALESCE(assistant_agent_id::text,'') FROM platform_workspaces WHERE id=$1`, workspace).Scan(&agentID)
	if errors.Is(err, sql.ErrNoRows) {
		return "", service.Fail("not_found", 404, "工作区不存在")
	}
	if err != nil {
		return "", err
	}
	if agentID == "" {
		return "", service.Fail("super_agent_not_provisioned", 409, "当前工作区尚未初始化 AI 助手，请先启用 AI 助手")
	}
	return agentID, nil
}

func (s *HostedAssistantStore) ToolAllowed(ctx context.Context, w, actor, agent, key string, snapshot *service.ExecutionCapabilities) (bool, error) {
	var allowed bool
	if key != "demo" && key != "platform" {
		return false, nil
	}
	err := (&ModelStore{DB: s.DB}).WithWorkspace(ctx, w, func(raw service.ModelTx) error {
		m := raw.(*modelTx)
		id, err := assistantToolPackageID(ctx, m.tx, w, agent, key)
		if errors.Is(err, sql.ErrNoRows) {
			return nil
		}
		if err != nil {
			return err
		}
		if err = authorizeSnapshotSource(ctx, m.tx, w, actor, agent); err != nil {
			return err
		}
		t := &packageTx{model: m}
		if snapshot != nil {
			found := false
			for _, old := range snapshot.Packages {
				if old.ID == id && old.AssistantToolSet == key {
					found = true
					break
				}
			}
			if !found {
				return nil
			}
		}
		p, err := t.Get(ctx, agent, id)
		if err != nil {
			return err
		}
		allowed, err = t.PackageScopeAllows(ctx, p, actor)
		return err
	})
	return allowed, err
}

func assistantToolPackageID(ctx context.Context, tx *sql.Tx, w, agent, key string) (string, error) {
	var id string
	err := tx.QueryRowContext(ctx, `SELECT p.id FROM platform_capability_packages p
 JOIN platform_workspaces w ON w.id=p.workspace_id AND w.assistant_agent_id=p.agent_id
 JOIN platform_agents a ON a.id=p.agent_id AND a.enabled
 WHERE p.workspace_id=$1 AND p.agent_id=$2 AND p.assistant_tool_set=$3 AND p.enabled`, w, agent, key).Scan(&id)
	return id, err
}
