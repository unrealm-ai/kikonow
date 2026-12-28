package repository

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"slices"

	"github.com/unrealm-ai/kikonow/backend/internal/platform/service"
)

type ProjectStore struct {
	DB *sql.DB
}

func NewProjectStore(db *sql.DB) *ProjectStore { return &ProjectStore{DB: db} }

func (s *ProjectStore) WithWorkspace(ctx context.Context, workspace string, fn func(service.ProjectTx) error) error {
	return (&ModelStore{DB: s.DB}).WithWorkspace(ctx, workspace, func(t service.ModelTx) error {
		return fn(&projectTx{model: t.(*modelTx)})
	})
}

func (s *ProjectStore) RuntimeProject(ctx context.Context, workspace, projectID, employee string) (service.ProjectRuntimeSnapshot, error) {
	var out service.ProjectRuntimeSnapshot
	tx, err := s.DB.BeginTx(ctx, &sql.TxOptions{ReadOnly: true})
	if err != nil {
		return out, err
	}
	defer func() { _ = tx.Rollback() }() //nolint:errcheck // Read-only transaction.
	out, err = loadProjectRuntimeSnapshot(ctx, tx, workspace, projectID, employee)
	if err != nil {
		return out, err
	}
	return out, tx.Commit()
}

func loadProjectRuntimeSnapshot(ctx context.Context, tx *sql.Tx, workspace, projectID, employee string) (service.ProjectRuntimeSnapshot, error) {
	out := service.ProjectRuntimeSnapshot{
		ProjectID: projectID,
		Plugins:   []service.ProjectPluginPin{},
	}
	var permRaw []byte
	err := tx.QueryRowContext(ctx, `SELECT status,version,permissions FROM platform_projects WHERE workspace_id=$1 AND id=$2`, workspace, projectID).
		Scan(&out.Status, &out.Version, &permRaw)
	if errors.Is(err, sql.ErrNoRows) {
		return out, service.Fail("project_unavailable", 403, "项目不存在或不可用")
	}
	if err != nil {
		return out, err
	}
	out.Permissions = service.DefaultProjectPermissions()
	if err = json.Unmarshal(permRaw, &out.Permissions); err != nil {
		return out, err
	}
	if employee != "" {
		if err = tx.QueryRowContext(ctx, `SELECT EXISTS(
 SELECT 1 FROM platform_project_agents pa
 JOIN platform_agents a ON a.workspace_id=pa.workspace_id AND a.id=pa.agent_id
 WHERE pa.workspace_id=$1 AND pa.project_id=$2 AND pa.agent_id=$3 AND pa.enabled AND a.enabled)`, workspace, projectID, employee).
			Scan(&out.AgentAssigned); err != nil {
			return out, err
		}
	}
	rows, err := tx.QueryContext(ctx, `SELECT pp.plugin_id,pp.version_id,pp.authorization_id IS NOT NULL,
 COALESCE(
   pp.authorization_id::text,
   (SELECT c.authorization_id::text FROM platform_plugin_effective_connections c
    WHERE c.workspace_id=pp.workspace_id AND c.agent_id IS NULL
      AND c.plugin_id=pp.plugin_id AND c.plugin_version_id=pp.version_id
      AND c.default_connection AND c.enabled AND c.validated
    ORDER BY c.id LIMIT 1),
   ''
 ),
 pp.tool_grants
 FROM platform_project_plugins pp
 JOIN platform_plugins p ON p.id=pp.plugin_id
 JOIN platform_plugin_versions v ON v.id=pp.version_id AND v.plugin_id=pp.plugin_id
 WHERE pp.workspace_id=$1 AND pp.project_id=$2 AND pp.enabled
   AND p.enabled AND p.archived_at IS NULL AND v.execution_kind<>'cli'
 ORDER BY pp.plugin_id`, workspace, projectID)
	if err != nil {
		return out, err
	}
	defer func() { _ = rows.Close() }() //nolint:errcheck // Iteration errors checked below.
	for rows.Next() {
		var pin service.ProjectPluginPin
		var grants []byte
		if err = rows.Scan(&pin.PluginID, &pin.VersionID, &pin.ExplicitAuthorization, &pin.AuthorizationID, &grants); err != nil {
			return out, err
		}
		if len(grants) > 0 {
			if err = json.Unmarshal(grants, &pin.ToolGrants); err != nil {
				return out, err
			}
		}
		out.Plugins = append(out.Plugins, pin)
	}
	return out, rows.Err()
}

type projectTx struct {
	model *modelTx
}

func (t *projectTx) Member(ctx context.Context, actor string) (service.Member, error) {
	return t.model.Member(ctx, actor)
}

func (t *projectTx) ActiveMembersExist(ctx context.Context, userIDs []string) (bool, error) {
	var count int
	err := t.model.tx.QueryRowContext(ctx, `SELECT count(*) FROM platform_members WHERE workspace_id=$1 AND status='active' AND user_id=ANY($2::uuid[])`, t.model.workspace, userIDs).Scan(&count)
	return count == len(userIDs), err
}

func (t *projectTx) SharedAuthorizationsExist(ctx context.Context, authIDs []string) (bool, error) {
	var count int
	err := t.model.tx.QueryRowContext(ctx, `SELECT count(*) FROM platform_plugin_authorizations WHERE workspace_id=$1 AND agent_id IS NULL AND id=ANY($2::uuid[])`, t.model.workspace, authIDs).Scan(&count)
	return count == len(authIDs), err
}

func (t *projectTx) AssistantAgentID(ctx context.Context) (string, error) {
	var id string
	err := t.model.tx.QueryRowContext(ctx, `SELECT COALESCE(assistant_agent_id::text,'') FROM platform_workspaces WHERE id=$1`, t.model.workspace).Scan(&id)
	return id, err
}

func (t *projectTx) AgentsExist(ctx context.Context, agentIDs []string) (bool, error) {
	var count int
	err := t.model.tx.QueryRowContext(ctx, `SELECT count(*) FROM platform_agents WHERE workspace_id=$1 AND id=ANY($2::uuid[])`, t.model.workspace, agentIDs).Scan(&count)
	return count == len(agentIDs), err
}

func (t *projectTx) ResolvePluginInput(ctx context.Context, in service.ProjectPluginInput) (service.ProjectPluginInput, error) {
	var resolvedVersion, executionKind string
	var err error
	if in.VersionID == "" {
		err = t.model.tx.QueryRowContext(ctx, `SELECT v.id,v.execution_kind
 FROM platform_plugins p JOIN platform_plugin_versions v ON v.id=p.current_version_id
 WHERE p.id=$1 AND (p.workspace_id=$2 OR p.workspace_id IS NULL) AND p.archived_at IS NULL AND v.distribution='manual'`, in.PluginID, t.model.workspace).
			Scan(&resolvedVersion, &executionKind)
	} else {
		err = t.model.tx.QueryRowContext(ctx, `SELECT v.id,v.execution_kind
 FROM platform_plugins p JOIN platform_plugin_versions v ON v.plugin_id=p.id AND v.id=$3
 WHERE p.id=$1 AND (p.workspace_id=$2 OR p.workspace_id IS NULL) AND p.archived_at IS NULL AND v.distribution='manual'`, in.PluginID, t.model.workspace, in.VersionID).
			Scan(&resolvedVersion, &executionKind)
	}
	if errors.Is(err, sql.ErrNoRows) {
		return in, service.Fail("project_plugin_invalid", 422, "插件或插件版本不存在或不可用")
	}
	if err != nil {
		return in, err
	}
	if executionKind == "cli" || service.IsCLIPlugin(in.PluginID) {
		return in, service.Fail("project_plugin_invalid", 422, "项目暂不支持绑定 CLI 类型插件")
	}
	in.VersionID = resolvedVersion
	if in.AuthorizationID != "" {
		var ok bool
		if err = t.model.tx.QueryRowContext(ctx, `SELECT EXISTS(
 SELECT 1 FROM platform_plugin_authorizations
 WHERE workspace_id=$1 AND plugin_id=$2 AND id=$3 AND agent_id IS NULL)`, t.model.workspace, in.PluginID, in.AuthorizationID).Scan(&ok); err != nil {
			return in, err
		}
		if !ok {
			return in, service.Fail("project_authorization_invalid", 422, "指定的插件授权不存在或不属于当前工作区共享授权")
		}
	}
	return in, nil
}

const projectSummaryCols = `pj.id,pj.workspace_id,pj.name,pj.description,pj.status,pj.version,pj.permissions,pj.created_by,pj.created_at,pj.updated_at,
 (SELECT count(*) FROM platform_project_agents pa WHERE pa.workspace_id=pj.workspace_id AND pa.project_id=pj.id AND pa.enabled),
 (SELECT count(*) FROM platform_project_plugins pp WHERE pp.workspace_id=pj.workspace_id AND pp.project_id=pj.id AND pp.enabled),
 (SELECT count(*) FROM manager_tasks mt WHERE mt.workspace_id=pj.workspace_id AND mt.project_id=pj.id)`

func scanProjectSummary(row scanner, canManage bool) (service.ProjectSummary, error) {
	var p service.ProjectSummary
	var permRaw []byte
	err := row.Scan(&p.ID, &p.WorkspaceID, &p.Name, &p.Description, &p.Status, &p.Version, &permRaw, &p.CreatedBy, &p.CreatedAt, &p.UpdatedAt, &p.AgentCount, &p.PluginCount, &p.TaskCount)
	if err != nil {
		return p, workspaceDBError(err)
	}
	p.CanManage = canManage
	p.Permissions = service.DefaultProjectPermissions()
	if err = json.Unmarshal(permRaw, &p.Permissions); err != nil {
		return p, err
	}
	return p, nil
}

func (t *projectTx) List(ctx context.Context, actor string, isAdmin bool, filter service.ProjectListFilter, page, pageSize int) ([]service.ProjectSummary, int, error) {
	const where = `WHERE pj.workspace_id=$1
 AND ($2='all' OR pj.status=$2)
 AND ($3='' OR strpos(lower(pj.name),lower($3))>0 OR strpos(lower(pj.description),lower($3))>0)
 AND ($4='' OR EXISTS(SELECT 1 FROM platform_project_agents pa WHERE pa.workspace_id=pj.workspace_id AND pa.project_id=pj.id AND pa.agent_id=NULLIF($4,'')::uuid AND pa.enabled))
 AND ($5 OR platform_project_member_readable(pj.workspace_id,pj.id,$6::uuid))`
	var total int
	if err := t.model.tx.QueryRowContext(ctx, `SELECT count(*) FROM platform_projects pj `+where,
		t.model.workspace, filter.Status, filter.Query, filter.AgentID, isAdmin, actor).Scan(&total); err != nil {
		return nil, 0, err
	}
	rows, err := t.model.tx.QueryContext(ctx, `SELECT `+projectSummaryCols+` FROM platform_projects pj `+where+` ORDER BY pj.created_at DESC,pj.id DESC LIMIT $7 OFFSET $8`,
		t.model.workspace, filter.Status, filter.Query, filter.AgentID, isAdmin, actor, pageSize, (page-1)*pageSize)
	if err != nil {
		return nil, 0, err
	}
	defer func() { _ = rows.Close() }() //nolint:errcheck // Iteration errors checked below.
	items := []service.ProjectSummary{}
	for rows.Next() {
		item, scanErr := scanProjectSummary(rows, isAdmin)
		if scanErr != nil {
			return nil, 0, scanErr
		}
		items = append(items, item)
	}
	return items, total, rows.Err()
}

func (t *projectTx) Get(ctx context.Context, actor string, isAdmin bool, projectID string) (service.ProjectDetail, error) {
	var out service.ProjectDetail
	summary, err := scanProjectSummary(t.model.tx.QueryRowContext(ctx, `SELECT `+projectSummaryCols+` FROM platform_projects pj
 WHERE pj.workspace_id=$1 AND pj.id=$2 AND ($3 OR platform_project_member_readable(pj.workspace_id,pj.id,$4::uuid))`,
		t.model.workspace, projectID, isAdmin, actor), isAdmin)
	if err != nil {
		return out, err
	}
	out.ProjectSummary = summary
	out.Agents, err = t.listProjectAgents(ctx, projectID)
	if err != nil {
		return out, err
	}
	out.Plugins, err = t.listProjectPlugins(ctx, projectID)
	return out, err
}

func (t *projectTx) listProjectAgents(ctx context.Context, projectID string) ([]service.ProjectAgent, error) {
	rows, err := t.model.tx.QueryContext(ctx, `SELECT pa.agent_id,a.name,a.role,a.avatar,a.enabled,pa.enabled,pa.created_at
 FROM platform_project_agents pa
 JOIN platform_agents a ON a.workspace_id=pa.workspace_id AND a.id=pa.agent_id
 WHERE pa.workspace_id=$1 AND pa.project_id=$2
 ORDER BY a.name,pa.agent_id`, t.model.workspace, projectID)
	if err != nil {
		return nil, err
	}
	defer func() { _ = rows.Close() }() //nolint:errcheck // Iteration errors checked below.
	out := []service.ProjectAgent{}
	for rows.Next() {
		var a service.ProjectAgent
		if err = rows.Scan(&a.AgentID, &a.Name, &a.Role, &a.Avatar, &a.AgentEnabled, &a.Enabled, &a.CreatedAt); err != nil {
			return nil, err
		}
		out = append(out, a)
	}
	return out, rows.Err()
}

func (t *projectTx) listProjectPlugins(ctx context.Context, projectID string) ([]service.ProjectPlugin, error) {
	rows, err := t.model.tx.QueryContext(ctx, `SELECT pp.plugin_id,v.name,
 CASE WHEN p.workspace_id IS NULL THEN 'official' ELSE 'workspace' END,
 (p.enabled AND p.archived_at IS NULL),
 pp.version_id,v.version,v.endpoint,v.auth_type,
 COALESCE(pp.authorization_id::text,''),pp.tool_grants,pp.enabled,
 COALESCE(conn.authorization_id::text,''),COALESCE(conn.name,''),
 COALESCE(conn.enabled AND conn.validated,false),
 (conn.id IS NOT NULL),COALESCE(conn.tools,'[]'::jsonb)
 FROM platform_project_plugins pp
 JOIN platform_plugins p ON p.id=pp.plugin_id
 JOIN platform_plugin_versions v ON v.id=pp.version_id AND v.plugin_id=pp.plugin_id
 LEFT JOIN LATERAL (
   SELECT c.id,c.authorization_id,c.name,c.enabled,c.validated,c.tools
   FROM platform_plugin_effective_connections c
   WHERE c.workspace_id=pp.workspace_id AND c.plugin_id=pp.plugin_id AND c.plugin_version_id=pp.version_id AND c.agent_id IS NULL
     AND ((pp.authorization_id IS NOT NULL AND c.authorization_id=pp.authorization_id)
       OR (pp.authorization_id IS NULL AND c.default_connection))
   ORDER BY (c.enabled AND c.validated) DESC,c.default_connection DESC,c.id
   LIMIT 1
 ) conn ON true
 WHERE pp.workspace_id=$1 AND pp.project_id=$2
 ORDER BY v.name,pp.plugin_id`, t.model.workspace, projectID)
	if err != nil {
		return nil, err
	}
	defer func() { _ = rows.Close() }() //nolint:errcheck // Iteration errors checked below.
	out := []service.ProjectPlugin{}
	for rows.Next() {
		var item service.ProjectPlugin
		var versionNum int64
		var grantsRaw, toolsRaw []byte
		if err = rows.Scan(&item.PluginID, &item.PluginName, &item.PluginScope, &item.PluginEnabled,
			&item.VersionID, &versionNum, &item.Endpoint, &item.AuthType,
			&item.AuthorizationID, &grantsRaw, &item.Enabled,
			&item.ResolvedAuthID, &item.AuthorizationName, &item.AuthorizationOK,
			&item.ConnectionProbed, &toolsRaw); err != nil {
			return nil, err
		}
		item.VersionLabel = fmt.Sprintf("v%d", versionNum)
		if len(grantsRaw) > 0 {
			if err = json.Unmarshal(grantsRaw, &item.ToolGrants); err != nil {
				return nil, err
			}
		}
		if len(toolsRaw) > 0 {
			if err = json.Unmarshal(toolsRaw, &item.RawTools); err != nil {
				return nil, err
			}
		}
		item.DiscoveredTools = make([]service.ProjectDiscoveredTool, 0, len(item.RawTools))
		for _, tool := range item.RawTools {
			item.DiscoveredTools = append(item.DiscoveredTools, service.ProjectDiscoveredTool{
				Name:         tool.Name,
				Description:  tool.Description,
				SchemaDigest: tool.SchemaDigest,
				ReadOnly:     tool.ReadOnly,
			})
		}
		out = append(out, item)
	}
	return out, rows.Err()
}

func (t *projectTx) Create(ctx context.Context, project service.ProjectSummary, agents []service.ProjectAgentInput, plugins []service.ProjectPluginInput) error {
	permRaw, err := json.Marshal(project.Permissions)
	if err != nil {
		return err
	}
	if _, err = t.model.tx.ExecContext(ctx, `INSERT INTO platform_projects(id,workspace_id,name,description,status,permissions,version,created_by)
 VALUES($1,$2,$3,$4,$5,$6,$7,$8)`,
		project.ID, t.model.workspace, project.Name, project.Description, project.Status, permRaw, project.Version, project.CreatedBy); err != nil {
		return err
	}
	if err = t.insertProjectAgents(ctx, project.ID, agents); err != nil {
		return err
	}
	return t.insertProjectPlugins(ctx, project.ID, plugins)
}

func (t *projectTx) Update(ctx context.Context, project service.ProjectSummary, expectedVersion int64) error {
	permRaw, err := json.Marshal(project.Permissions)
	if err != nil {
		return err
	}
	res, err := t.model.tx.ExecContext(ctx, `UPDATE platform_projects
 SET name=$3,description=$4,status=$5,permissions=$6,version=version+1,updated_at=now()
 WHERE workspace_id=$1 AND id=$2 AND version=$7`,
		t.model.workspace, project.ID, project.Name, project.Description, project.Status, permRaw, expectedVersion)
	if err != nil {
		return err
	}
	n, err := res.RowsAffected()
	if err != nil {
		return err
	}
	if n != 1 {
		return service.Fail("project_version_conflict", 409, "项目已被其他人修改，请刷新后重试")
	}
	return nil
}

func (t *projectTx) ReplaceAgents(ctx context.Context, projectID string, expectedVersion int64, agents []service.ProjectAgentInput) error {
	if err := t.bumpProjectVersion(ctx, projectID, expectedVersion); err != nil {
		return err
	}
	if _, err := t.model.tx.ExecContext(ctx, `DELETE FROM platform_project_agents WHERE workspace_id=$1 AND project_id=$2`, t.model.workspace, projectID); err != nil {
		return err
	}
	return t.insertProjectAgents(ctx, projectID, agents)
}

func (t *projectTx) ReplacePlugins(ctx context.Context, projectID string, expectedVersion int64, plugins []service.ProjectPluginInput) error {
	if err := t.bumpProjectVersion(ctx, projectID, expectedVersion); err != nil {
		return err
	}
	if _, err := t.model.tx.ExecContext(ctx, `DELETE FROM platform_project_plugins WHERE workspace_id=$1 AND project_id=$2`, t.model.workspace, projectID); err != nil {
		return err
	}
	return t.insertProjectPlugins(ctx, projectID, plugins)
}

func (t *projectTx) bumpProjectVersion(ctx context.Context, projectID string, expectedVersion int64) error {
	res, err := t.model.tx.ExecContext(ctx, `UPDATE platform_projects SET version=version+1,updated_at=now() WHERE workspace_id=$1 AND id=$2 AND version=$3`,
		t.model.workspace, projectID, expectedVersion)
	if err != nil {
		return err
	}
	n, err := res.RowsAffected()
	if err != nil {
		return err
	}
	if n != 1 {
		return service.Fail("project_version_conflict", 409, "项目已被其他人修改，请刷新后重试")
	}
	return nil
}

func (t *projectTx) insertProjectAgents(ctx context.Context, projectID string, agents []service.ProjectAgentInput) error {
	for _, a := range agents {
		if _, err := t.model.tx.ExecContext(ctx, `INSERT INTO platform_project_agents(workspace_id,project_id,agent_id,enabled) VALUES($1,$2,$3,$4)`,
			t.model.workspace, projectID, a.AgentID, a.Enabled); err != nil {
			return err
		}
	}
	return nil
}

func (t *projectTx) insertProjectPlugins(ctx context.Context, projectID string, plugins []service.ProjectPluginInput) error {
	for _, p := range plugins {
		var grants any
		if p.ToolGrants != nil {
			raw, err := json.Marshal(p.ToolGrants)
			if err != nil {
				return err
			}
			grants = raw
		}
		if _, err := t.model.tx.ExecContext(ctx, `INSERT INTO platform_project_plugins(workspace_id,project_id,plugin_id,version_id,authorization_id,tool_grants,enabled)
 VALUES($1,$2,$3,$4,NULLIF($5,'')::uuid,$6,$7)`,
			t.model.workspace, projectID, p.PluginID, p.VersionID, p.AuthorizationID, grants, p.Enabled); err != nil {
			return err
		}
	}
	return nil
}

// snapshotProjectCapabilities builds ExecutionCapabilities scoped exclusively to
// Project plugins ∩ Project permissions, while retaining employee skills.
func snapshotProjectCapabilities(ctx context.Context, tx *sql.Tx, w, actor, employee, projectID string) (service.ExecutionCapabilities, error) {
	out := service.ExecutionCapabilities{
		ID:       service.NewID(),
		Packages: []service.CapabilityPackage{},
		Accounts: []service.RuntimeAccountPin{},
	}
	live, err := loadProjectRuntimeSnapshot(ctx, tx, w, projectID, employee)
	if err != nil {
		return out, err
	}
	if live.Status != "active" {
		return out, service.Fail("project_unavailable", 403, "项目已归档或不可用")
	}
	if !live.AgentAssigned {
		return out, service.Fail("project_agent_not_assigned", 403, "该 AI 员工未配置在当前项目中")
	}
	if err = authorizeProjectCaller(ctx, tx, w, projectID, actor, live.Permissions); err != nil {
		return out, err
	}

	// Retain employee skills from enabled packages, strictly stripping all non-project plugins.
	evaluator := &packageTx{model: &modelTx{tx: tx, workspace: w}}
	packs, err := loadEmployeeSkillOnlyPackages(ctx, evaluator, employee)
	if err != nil {
		return out, err
	}
	out.Packages = packs

	pinScope := &service.ProjectCapabilityPin{
		ProjectID:      projectID,
		ProjectVersion: live.Version,
		Permissions:    live.Permissions,
		Plugins:        []service.ProjectPluginPin{},
	}
	if err = resolveProjectSnapshotPlugins(ctx, tx, w, live, pinScope, &out.Accounts); err != nil {
		return out, err
	}
	out.ProjectScope = pinScope
	return out, nil
}

func authorizeProjectCaller(ctx context.Context, tx *sql.Tx, w, projectID, actor string, perms service.ProjectPermissions) error {
	if _, work := service.WorkExecutionFrom(ctx); work {
		return nil
	}
	if _, channel := service.ChannelExecutionFrom(ctx); channel {
		if !perms.MemberAccess.AllowChannelPrincipals {
			return service.Fail("project_access_denied", 403, "当前项目不允许 IM 渠道成员调用")
		}
		return nil
	}
	if actor == "" {
		return service.Fail("project_access_denied", 403, "缺少项目访问身份")
	}
	var allowed bool
	if err := tx.QueryRowContext(ctx, `SELECT platform_project_member_allowed($1,$2,$3)`, w, projectID, actor).Scan(&allowed); err != nil {
		return err
	}
	if !allowed {
		return service.Fail("project_access_denied", 403, "当前成员无权访问此项目")
	}
	return nil
}

func loadEmployeeSkillOnlyPackages(ctx context.Context, t *packageTx, employee string) ([]service.CapabilityPackage, error) {
	rows, err := t.model.tx.QueryContext(ctx, `SELECT v.snapshot FROM platform_capability_packages p
 JOIN platform_capability_package_versions v ON v.workspace_id=p.workspace_id AND v.package_id=p.id AND v.version=p.version
 WHERE p.workspace_id=$1 AND p.agent_id=$2 AND p.enabled ORDER BY p.id`, t.model.workspace, employee)
	if err != nil {
		return nil, err
	}
	defer func() { _ = rows.Close() }() //nolint:errcheck // Explicit close checked below.
	packs := []service.CapabilityPackage{}
	for rows.Next() {
		var raw []byte
		if err = rows.Scan(&raw); err != nil {
			return nil, err
		}
		var p service.CapabilityPackage
		if err = json.Unmarshal(raw, &p); err != nil {
			return nil, err
		}
		p.Skills = []service.PackageSkill{}
		p.Plugins = []service.PackagePlugin{}
		p.WechatBindingIDs = nil
		p.XiaohongshuBindingIDs = nil
		packs = append(packs, p)
	}
	if err = errors.Join(rows.Err(), rows.Close()); err != nil {
		return nil, err
	}
	if len(packs) == 0 {
		return packs, nil
	}
	ids := make([]string, 0, len(packs))
	byID := make(map[string]*service.CapabilityPackage, len(packs))
	for i := range packs {
		ids = append(ids, packs[i].ID)
		byID[packs[i].ID] = &packs[i]
	}
	skillRows, err := t.model.tx.QueryContext(ctx, `SELECT b.package_id,b.skill_id,b.version_id
 FROM platform_capability_package_skills b
 JOIN platform_skills s ON s.id=b.skill_id
 JOIN platform_skill_versions v ON v.id=b.version_id AND v.skill_id=s.id
 WHERE b.workspace_id=$1 AND b.package_id=ANY($2::uuid[])
   AND (s.workspace_id=$1 OR s.workspace_id IS NULL) AND s.enabled AND s.archived_at IS NULL
 ORDER BY b.package_id,b.skill_id FOR SHARE OF s`, t.model.workspace, ids)
	if err != nil {
		return nil, err
	}
	defer func() { _ = skillRows.Close() }() //nolint:errcheck // Iteration errors checked below.
	for skillRows.Next() {
		var packID, skillID, versionID string
		if err = skillRows.Scan(&packID, &skillID, &versionID); err != nil {
			return nil, err
		}
		if p := byID[packID]; p != nil {
			p.Skills = append(p.Skills, service.PackageSkill{SkillID: skillID, VersionID: versionID})
		}
	}
	return packs, skillRows.Err()
}

func (t *modelTx) AuthorizeProjectExecution(ctx context.Context, g service.ProjectExecution, actor, employee string) error {
	if g.ProjectID == "" || actor == "" {
		return service.Fail("project_access_denied", 403, "项目运行身份无效")
	}
	var allowed bool
	err := t.tx.QueryRowContext(ctx, `SELECT platform_project_member_allowed($1,$2,$3)
 AND ($4='' OR EXISTS(
   SELECT 1 FROM platform_project_agents pa
   JOIN platform_agents a ON a.workspace_id=pa.workspace_id AND a.id=pa.agent_id
   WHERE pa.workspace_id=$1 AND pa.project_id=$2 AND pa.agent_id=NULLIF($4,'')::uuid AND pa.enabled AND a.enabled
 ))`, t.workspace, g.ProjectID, actor, employee).Scan(&allowed)
	if err != nil {
		return err
	}
	if !allowed {
		return service.Fail("project_access_denied", 403, "项目访问或员工配置权限已变更")
	}
	return nil
}

func (t *skillTx) AuthorizeProjectExecution(ctx context.Context, g service.ProjectExecution, actor, employee string) error {
	return t.model.AuthorizeProjectExecution(ctx, g, actor, employee)
}

func (t *pluginTx) AuthorizeProjectExecution(ctx context.Context, g service.ProjectExecution, actor, employee string) error {
	return t.model.AuthorizeProjectExecution(ctx, g, actor, employee)
}

func (t *packageTx) AuthorizeProjectExecution(ctx context.Context, g service.ProjectExecution, actor, employee string) error {
	return t.model.AuthorizeProjectExecution(ctx, g, actor, employee)
}

func resolveProjectSnapshotPlugins(ctx context.Context, tx *sql.Tx, w string, live service.ProjectRuntimeSnapshot, pinScope *service.ProjectCapabilityPin, accounts *[]service.RuntimeAccountPin) error {
	for _, pin := range live.Plugins {
		var authType string
		if err := tx.QueryRowContext(ctx, `SELECT auth_type FROM platform_plugin_versions WHERE plugin_id=$1 AND id=$2`, pin.PluginID, pin.VersionID).Scan(&authType); err != nil {
			if errors.Is(err, sql.ErrNoRows) {
				continue
			}
			return err
		}
		if authType == "none" {
			if err := ensureWorkspaceAnonymousConnection(ctx, tx, w, pin.PluginID, pin.VersionID); err != nil {
				return err
			}
		} else if live.Permissions.ToolPolicy.RequireExplicitAuthorization && !pin.ExplicitAuthorization {
			continue
		}
		acc, found, err := lookupProjectSharedConnection(ctx, tx, w, pin, authType)
		if err != nil {
			return err
		}
		if !found {
			continue
		}
		if authType != "none" && live.Permissions.EnforceAuthorizationWhitelist && !slices.Contains(live.Permissions.AllowedAuthorizationIDs, acc.AuthorizationID) {
			continue
		}
		resolvedPin := pin
		resolvedPin.AuthorizationID = acc.AuthorizationID
		pinScope.Plugins = append(pinScope.Plugins, resolvedPin)
		*accounts = append(*accounts, acc)
	}
	return nil
}

func ensureWorkspaceAnonymousConnection(ctx context.Context, tx *sql.Tx, workspace, pluginID, versionID string) error {
	if err := installPublicConnection(ctx, tx, workspace, pluginID, versionID); err != nil {
		return err
	}
	_, err := tx.ExecContext(ctx, `INSERT INTO platform_plugin_connections(id,workspace_id,agent_id,plugin_id,plugin_version_id,name,version,enabled,validated,tools,credential,validated_at,auth_method)
 SELECT $1,$2,NULL,v.plugin_id,v.id,v.name,1,true,false,'[]',''::bytea,now(),'none'
 FROM platform_plugin_versions v
 WHERE v.id=$3 AND v.plugin_id=$4 AND v.auth_type='none'
 ON CONFLICT DO NOTHING`, service.NewID(), workspace, versionID, pluginID)
	return err
}

func lookupProjectSharedConnection(ctx context.Context, tx *sql.Tx, workspace string, pin service.ProjectPluginPin, authType string) (service.RuntimeAccountPin, bool, error) {
	var acc service.RuntimeAccountPin
	err := tx.QueryRowContext(ctx, `SELECT c.plugin_id,c.id,c.version,c.plugin_version_id,COALESCE(c.authorization_id::text,'')
 FROM platform_plugin_effective_connections c
 WHERE c.workspace_id=$1 AND c.agent_id IS NULL AND c.plugin_id=$2 AND c.plugin_version_id=$3
   AND (($4<>'' AND c.authorization_id=NULLIF($4,'')::uuid) OR ($4='' AND c.default_connection))
   AND c.enabled AND (c.validated OR $5='none')
 ORDER BY c.default_connection DESC,c.id LIMIT 1`,
		workspace, pin.PluginID, pin.VersionID, pin.AuthorizationID, authType).
		Scan(&acc.PluginID, &acc.ID, &acc.Version, &acc.PluginVersionID, &acc.AuthorizationID)
	if errors.Is(err, sql.ErrNoRows) {
		return acc, false, nil
	}
	if err != nil {
		return acc, false, err
	}
	acc.Source = "project"
	return acc, true, nil
}
