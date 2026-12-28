package repository

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"strings"
	"unicode/utf8"

	"github.com/unrealm-ai/kikonow/backend/internal/manager/service"
	platform "github.com/unrealm-ai/kikonow/backend/internal/platform/service"
)

func projectWorkTool(ctx context.Context, tx *sql.Tx, src workSource, op string, arg service.WorkArguments) (any, error) {
	if src.role != "chat" {
		return nil, service.Fail("work_tool_forbidden", 403, "仅对话模式可查询项目")
	}
	if op == "list_projects" {
		return listWorkProjects(ctx, tx, src, arg)
	}
	return getWorkProject(ctx, tx, src, arg)
}

func workCallerIdentity(ctx context.Context, tx *sql.Tx, inputID string) (webUserID string, isChannel bool, err error) {
	var submittedBy, principalID sql.NullString
	err = tx.QueryRowContext(ctx, `SELECT submitted_by::text,channel_principal_id::text FROM manager_inputs WHERE id=$1`, inputID).Scan(&submittedBy, &principalID)
	if err != nil {
		return "", false, err
	}
	if principalID.Valid && principalID.String != "" {
		return "", true, nil
	}
	return submittedBy.String, false, nil
}

func authorizeWorkProjectAccess(ctx context.Context, tx *sql.Tx, src workSource, projectID string) error {
	webUserID, isChannel, err := workCallerIdentity(ctx, tx, src.input)
	if err != nil {
		return err
	}
	var allowed bool
	if isChannel {
		err = tx.QueryRowContext(ctx, `SELECT EXISTS(
 SELECT 1 FROM platform_projects pj
 WHERE pj.workspace_id=$1 AND pj.id=$2 AND pj.status='active'
   AND COALESCE((pj.permissions->'member_access'->>'allow_channel_principals')::boolean,true)
 )`, src.workspace, projectID).Scan(&allowed)
	} else {
		if webUserID == "" {
			return service.Fail("project_access_denied", 403, "缺少项目访问身份")
		}
		err = tx.QueryRowContext(ctx, `SELECT platform_project_member_allowed($1,$2,$3::uuid)`, src.workspace, projectID, webUserID).Scan(&allowed)
	}
	if err != nil {
		return err
	}
	if !allowed {
		return service.Fail("project_access_denied", 403, "项目不存在、已归档或无访问权限")
	}
	return nil
}

func listWorkProjects(ctx context.Context, tx *sql.Tx, src workSource, arg service.WorkArguments) (any, error) {
	q := strings.TrimSpace(arg.Query)
	if utf8.RuneCountInString(q) > 100 || strings.ContainsRune(q, '\x00') {
		return nil, service.Fail("invalid_argument", 400, "项目搜索关键词无效")
	}
	limit := arg.Limit
	if limit == 0 {
		limit = 20
	}
	if limit < 1 || limit > 50 {
		return nil, service.Fail("invalid_argument", 400, "返回项目数量上限应为 1 至 50")
	}
	webUserID, isChannel, err := workCallerIdentity(ctx, tx, src.input)
	if err != nil {
		return nil, err
	}
	var rows *sql.Rows
	if isChannel {
		rows, err = tx.QueryContext(ctx, `SELECT pj.id,pj.name,pj.description,
 COALESCE(pj.permissions->'tool_policy'->>'mode','allow_all'),
 (SELECT count(*) FROM platform_project_agents pa JOIN platform_agents a ON a.workspace_id=pa.workspace_id AND a.id=pa.agent_id WHERE pa.workspace_id=pj.workspace_id AND pa.project_id=pj.id AND pa.enabled AND a.enabled),
 (SELECT count(*) FROM platform_project_plugins pp WHERE pp.workspace_id=pj.workspace_id AND pp.project_id=pj.id AND pp.enabled),
 COALESCE((SELECT jsonb_agg(jsonb_build_object('id',a.id,'name',a.name,'role',a.role) ORDER BY a.name,a.id)
   FROM platform_project_agents pa JOIN platform_agents a ON a.workspace_id=pa.workspace_id AND a.id=pa.agent_id
   WHERE pa.workspace_id=pj.workspace_id AND pa.project_id=pj.id AND pa.enabled AND a.enabled),'[]'::jsonb)
 FROM platform_projects pj
 WHERE pj.workspace_id=$1 AND pj.status='active'
   AND COALESCE((pj.permissions->'member_access'->>'allow_channel_principals')::boolean,true)
   AND ($2='' OR strpos(lower(pj.name),lower($2))>0 OR strpos(lower(pj.description),lower($2))>0)
 ORDER BY pj.created_at DESC,pj.id DESC LIMIT $3`, src.workspace, q, limit)
	} else {
		if webUserID == "" {
			return map[string]any{"items": []any{}}, nil
		}
		rows, err = tx.QueryContext(ctx, `SELECT pj.id,pj.name,pj.description,
 COALESCE(pj.permissions->'tool_policy'->>'mode','allow_all'),
 (SELECT count(*) FROM platform_project_agents pa JOIN platform_agents a ON a.workspace_id=pa.workspace_id AND a.id=pa.agent_id WHERE pa.workspace_id=pj.workspace_id AND pa.project_id=pj.id AND pa.enabled AND a.enabled),
 (SELECT count(*) FROM platform_project_plugins pp WHERE pp.workspace_id=pj.workspace_id AND pp.project_id=pj.id AND pp.enabled),
 COALESCE((SELECT jsonb_agg(jsonb_build_object('id',a.id,'name',a.name,'role',a.role) ORDER BY a.name,a.id)
   FROM platform_project_agents pa JOIN platform_agents a ON a.workspace_id=pa.workspace_id AND a.id=pa.agent_id
   WHERE pa.workspace_id=pj.workspace_id AND pa.project_id=pj.id AND pa.enabled AND a.enabled),'[]'::jsonb)
 FROM platform_projects pj
 WHERE pj.workspace_id=$1 AND pj.status='active'
   AND platform_project_member_allowed(pj.workspace_id,pj.id,$2::uuid)
   AND ($3='' OR strpos(lower(pj.name),lower($3))>0 OR strpos(lower(pj.description),lower($3))>0)
 ORDER BY pj.created_at DESC,pj.id DESC LIMIT $4`, src.workspace, webUserID, q, limit)
	}
	if err != nil {
		return nil, err
	}
	defer func() { _ = rows.Close() }() //nolint:errcheck // Iteration errors checked below.
	items := []map[string]any{}
	for rows.Next() {
		var id, name, desc, toolMode string
		var empCount, plugCount int
		var empRaw []byte
		if err = rows.Scan(&id, &name, &desc, &toolMode, &empCount, &plugCount, &empRaw); err != nil {
			return nil, err
		}
		var emps []map[string]string
		if err = json.Unmarshal(empRaw, &emps); err != nil {
			return nil, err
		}
		items = append(items, map[string]any{
			"project_id":       id,
			"name":             name,
			"description":      desc,
			"employee_count":   empCount,
			"plugin_count":     plugCount,
			"tool_policy_mode": toolMode,
			"employees":        emps,
		})
	}
	return map[string]any{"items": items}, rows.Err()
}

func getWorkProject(ctx context.Context, tx *sql.Tx, src workSource, arg service.WorkArguments) (any, error) {
	if !service.ValidID(arg.ProjectID) {
		return nil, service.Fail("invalid_argument", 400, "项目标识无效")
	}
	if err := authorizeWorkProjectAccess(ctx, tx, src, arg.ProjectID); err != nil {
		return nil, err
	}
	var id, name, desc string
	var permRaw []byte
	err := tx.QueryRowContext(ctx, `SELECT id,name,description,permissions FROM platform_projects WHERE workspace_id=$1 AND id=$2 AND status='active'`, src.workspace, arg.ProjectID).
		Scan(&id, &name, &desc, &permRaw)
	if err != nil {
		return nil, visibleError(err)
	}
	perms := platform.DefaultProjectPermissions()
	if err = json.Unmarshal(permRaw, &perms); err != nil {
		return nil, err
	}
	employees, err := loadWorkProjectEmployees(ctx, tx, src.workspace, arg.ProjectID)
	if err != nil {
		return nil, err
	}
	plugins, err := loadWorkProjectPlugins(ctx, tx, src.workspace, arg.ProjectID, perms)
	if err != nil {
		return nil, err
	}
	return map[string]any{
		"project_id":                            id,
		"name":                                  name,
		"description":                           desc,
		"tool_policy_mode":                      perms.ToolPolicy.Mode,
		"allow_handoff_within_project":          perms.ExecutionPolicy.AllowHandoffWithinProject,
		"require_human_confirmation_for_writes": perms.ExecutionPolicy.RequireHumanConfirmationForWrites,
		"employees":                             employees,
		"plugins":                               plugins,
	}, nil
}

func loadWorkProjectEmployees(ctx context.Context, tx *sql.Tx, workspace, projectID string) ([]map[string]any, error) {
	rows, err := tx.QueryContext(ctx, `SELECT a.id,a.name,a.role,(`+cardHandoffReceiverReady("$3", "$4", "$5")+`)
 FROM platform_project_agents pa
 JOIN platform_agents a ON a.workspace_id=pa.workspace_id AND a.id=pa.agent_id
 WHERE pa.workspace_id=$1 AND pa.project_id=$2 AND pa.enabled
 ORDER BY a.name,a.id`,
		workspace, projectID,
		platform.HarnessProtocols("pi"), platform.HarnessProtocols("codex"), platform.HarnessProtocols("claude_code"))
	if err != nil {
		return nil, err
	}
	defer func() { _ = rows.Close() }() //nolint:errcheck // Iteration errors checked below.
	out := []map[string]any{}
	for rows.Next() {
		var id, name, role string
		var ready bool
		if err = rows.Scan(&id, &name, &role, &ready); err != nil {
			return nil, err
		}
		out = append(out, map[string]any{"id": id, "name": name, "role": role, "ready": ready})
	}
	return out, rows.Err()
}

func loadWorkProjectPlugins(ctx context.Context, tx *sql.Tx, workspace, projectID string, perms platform.ProjectPermissions) ([]map[string]any, error) {
	rows, err := tx.QueryContext(ctx, `SELECT pp.plugin_id,v.name,(p.enabled AND p.archived_at IS NULL),v.endpoint,v.auth_type,
 COALESCE(pp.authorization_id::text,''),pp.tool_grants,pp.enabled,
 COALESCE(conn.authorization_id::text,''),COALESCE(conn.enabled AND conn.validated,false),(conn.id IS NOT NULL),COALESCE(conn.tools,'[]'::jsonb)
 FROM platform_project_plugins pp
 JOIN platform_plugins p ON p.id=pp.plugin_id
 JOIN platform_plugin_versions v ON v.id=pp.version_id AND v.plugin_id=pp.plugin_id
 LEFT JOIN LATERAL (
   SELECT c.id,c.authorization_id,c.enabled,c.validated,c.tools
   FROM platform_plugin_effective_connections c
   WHERE c.workspace_id=pp.workspace_id AND c.plugin_id=pp.plugin_id AND c.plugin_version_id=pp.version_id AND c.agent_id IS NULL
     AND ((pp.authorization_id IS NOT NULL AND c.authorization_id=pp.authorization_id)
       OR (pp.authorization_id IS NULL AND c.default_connection))
   ORDER BY (c.enabled AND c.validated) DESC,c.default_connection DESC,c.id LIMIT 1
 ) conn ON true
 WHERE pp.workspace_id=$1 AND pp.project_id=$2 AND pp.enabled
 ORDER BY v.name,pp.plugin_id`, workspace, projectID)
	if err != nil {
		return nil, err
	}
	defer func() { _ = rows.Close() }() //nolint:errcheck // Iteration errors checked below.
	out := []map[string]any{}
	for rows.Next() {
		var item platform.ProjectPlugin
		var grantsRaw, toolsRaw []byte
		if err = rows.Scan(&item.PluginID, &item.PluginName, &item.PluginEnabled, &item.Endpoint, &item.AuthType,
			&item.AuthorizationID, &grantsRaw, &item.Enabled, &item.ResolvedAuthID, &item.AuthorizationOK, &item.ConnectionProbed, &toolsRaw); err != nil {
			return nil, err
		}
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
		platform.EvaluateProjectPlugin(&item, perms)
		out = append(out, map[string]any{
			"plugin_id":        item.PluginID,
			"name":             item.PluginName,
			"effective_status": item.EffectiveStatus,
		})
	}
	return out, rows.Err()
}

func (s *Store) CreateProjectTask(ctx context.Context, workspace, actor, projectID, key, fingerprint string, req service.CreateProjectTask) (service.Task, bool, error) {
	tx, err := s.DB.BeginTx(ctx, nil)
	if err != nil {
		return service.Task{}, false, err
	}
	defer func() { _ = tx.Rollback() }() //nolint:errcheck // Commit owns success.
	if _, err = tx.ExecContext(ctx, `SELECT pg_advisory_xact_lock(hashtextextended($1,0))`, workspace+":"+actor+":project-task:"+projectID+":"+key); err != nil {
		return service.Task{}, false, err
	}
	var memberStatus string
	err = tx.QueryRowContext(ctx, `SELECT status FROM platform_members WHERE workspace_id=$1 AND user_id=$2 FOR SHARE`, workspace, actor).Scan(&memberStatus)
	if errors.Is(err, sql.ErrNoRows) || err == nil && memberStatus != "active" {
		return service.Task{}, false, service.Fail("project_access_denied", 403, "没有工作区访问权限")
	}
	if err != nil {
		return service.Task{}, false, err
	}
	var priorFP, priorSession string
	err = tx.QueryRowContext(ctx, `SELECT fingerprint,session_id FROM manager_input_dedup
 WHERE workspace_id=$1 AND actor_id=$2 AND operation_kind='project_task' AND target=$3 AND request_key=$4`,
		workspace, actor, projectID, key).Scan(&priorFP, &priorSession)
	if err == nil {
		if priorFP != fingerprint {
			return service.Task{}, false, service.Fail("idempotency_conflict", 409, "幂等键已用于其他项目任务")
		}
		var taskID string
		if err = tx.QueryRowContext(ctx, `SELECT task_id FROM manager_sessions WHERE workspace_id=$1 AND id=$2`, workspace, priorSession).Scan(&taskID); err != nil {
			return service.Task{}, false, visibleError(err)
		}
		if err = tx.Commit(); err != nil {
			return service.Task{}, false, err
		}
		detail, getErr := s.Task(ctx, workspace, actor, taskID)
		return detail.Task, true, getErr
	}
	if !errors.Is(err, sql.ErrNoRows) {
		return service.Task{}, false, err
	}

	var projectStatus string
	err = tx.QueryRowContext(ctx, `SELECT status FROM platform_projects WHERE workspace_id=$1 AND id=$2 FOR SHARE`, workspace, projectID).Scan(&projectStatus)
	if errors.Is(err, sql.ErrNoRows) {
		return service.Task{}, false, service.Fail("not_found", 404, "项目不存在")
	}
	if err != nil {
		return service.Task{}, false, err
	}
	if projectStatus != "active" {
		return service.Task{}, false, service.Fail("project_archived", 409, "项目已归档，不能创建新任务")
	}
	var memberAllowed bool
	if err = tx.QueryRowContext(ctx, `SELECT platform_project_member_allowed($1,$2,$3::uuid)`, workspace, projectID, actor).Scan(&memberAllowed); err != nil {
		return service.Task{}, false, err
	}
	if !memberAllowed {
		return service.Task{}, false, service.Fail("project_access_denied", 403, "当前成员无权在此项目创建任务")
	}
	var agentEpoch int64
	err = tx.QueryRowContext(ctx, `SELECT a.admission_epoch
 FROM platform_project_agents pa
 JOIN platform_agents a ON a.workspace_id=pa.workspace_id AND a.id=pa.agent_id
 WHERE pa.workspace_id=$1 AND pa.project_id=$2 AND pa.agent_id=$3 AND pa.enabled AND a.enabled FOR SHARE OF a`,
		workspace, projectID, req.AgentID).Scan(&agentEpoch)
	if errors.Is(err, sql.ErrNoRows) {
		return service.Task{}, false, service.Fail("project_agent_not_assigned", 422, "目标 AI 员工未启用或未分配到此项目")
	}
	if err != nil {
		return service.Task{}, false, err
	}

	spaceID, taskID, sessionID, inputID := service.NewID(), service.NewID(), service.NewID(), service.NewID()
	if _, err = tx.ExecContext(ctx, `INSERT INTO manager_task_spaces(id,workspace_id,created_by,project_id) VALUES($1,$2,$3,$4)`,
		spaceID, workspace, actor, projectID); err != nil {
		return service.Task{}, false, err
	}
	if _, err = tx.ExecContext(ctx, `INSERT INTO manager_task_space_agents(task_space_id,workspace_id,agent_id,status,admission_epoch) VALUES($1,$2,$3,'active',1)`,
		spaceID, workspace, req.AgentID); err != nil {
		return service.Task{}, false, err
	}
	snapCtx := platform.WithProjectExecution(
		platform.WithTaskSpaceExecution(ctx, platform.TaskSpaceExecution{TaskSpaceID: spaceID}),
		platform.ProjectExecution{ProjectID: projectID},
	)
	st := &sessionTx{
		ctx:   snapCtx,
		tx:    tx,
		store: s,
		target: service.Target{
			Workspace:   workspace,
			Actor:       actor,
			Session:     sessionID,
			AgentID:     req.AgentID,
			TaskSpaceID: spaceID,
		},
	}
	st.state.AgentID = req.AgentID
	cfg, err := st.Configuration("task")
	if err != nil {
		return service.Task{}, false, err
	}
	rawCfg, err := json.Marshal(cfg)
	if err != nil {
		return service.Task{}, false, err
	}
	if _, err = tx.ExecContext(ctx, `INSERT INTO manager_tasks(id,workspace_id,task_space_id,agent_id,project_id,card_title,card_goal,card_creator_user_id)
 VALUES($1,$2,$3,$4,$5,$6,$7,$8)`,
		taskID, workspace, spaceID, req.AgentID, projectID, req.Title, req.Goal, actor); err != nil {
		return service.Task{}, false, err
	}
	if _, err = tx.ExecContext(ctx, `INSERT INTO manager_task_card_editions(task_id,edition,requirements,required_files,needs_acceptance,state)
 VALUES($1,1,$2,'{}',$3,'working')`, taskID, req.Goal, req.NeedsAcceptance); err != nil {
		return service.Task{}, false, err
	}
	if _, err = tx.ExecContext(ctx, `INSERT INTO manager_sessions(id,workspace_id,agent_id,task_id,task_space_id,task_space_agent_epoch,created_by,mode,title,configuration,last_input_seq)
 VALUES($1,$2,$3,$4,$5,1,$6,'task',$7,$8,1)`,
		sessionID, workspace, req.AgentID, taskID, spaceID, actor, req.Title, rawCfg); err != nil {
		return service.Task{}, false, err
	}
	if _, err = tx.ExecContext(ctx, `INSERT INTO manager_inputs(id,workspace_id,session_id,submitted_by,admission_epoch,seq,text,source_kind,delivery_mode,focus_task_id,report_enabled)
 VALUES($1,$2,$3,$4,$5,1,$6,'user','queue',$7,false)`,
		inputID, workspace, sessionID, actor, agentEpoch, req.Goal, taskID); err != nil {
		return service.Task{}, false, err
	}
	if _, err = tx.ExecContext(ctx, `INSERT INTO manager_task_card_inputs(input_id,task_id,edition) VALUES($1,$2,1)`, inputID, taskID); err != nil {
		return service.Task{}, false, err
	}
	if err = st.SetInitialInput(inputID); err != nil {
		return service.Task{}, false, err
	}
	if err = st.Event("session.created", nil, nil, map[string]any{"session_id": sessionID, "task_id": taskID}); err != nil {
		return service.Task{}, false, err
	}
	if err = workInputEvent(st, inputID); err != nil {
		return service.Task{}, false, err
	}
	if _, err = tx.ExecContext(ctx, `INSERT INTO manager_input_dedup(workspace_id,actor_id,operation_kind,target,request_key,fingerprint,session_id,input_id)
 VALUES($1,$2,'project_task',$3,$4,$5,$6,$7)`,
		workspace, actor, projectID, key, fingerprint, sessionID, inputID); err != nil {
		return service.Task{}, false, err
	}
	if err = tx.Commit(); err != nil {
		return service.Task{}, false, err
	}
	detail, err := s.Task(ctx, workspace, actor, taskID)
	return detail.Task, false, err
}
