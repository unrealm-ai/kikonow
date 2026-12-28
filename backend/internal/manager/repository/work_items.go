package repository

import (
	"context"
	"database/sql"
	"errors"
	"strings"
	"time"

	"github.com/unrealm-ai/kikonow/backend/internal/manager/service"
)

type workSource struct {
	workspace, session, agent, input, authority, turn, role string
	assignment, submission, focusedCard                     string
	stopRev                                                 int64
}

type workItem struct {
	id, root, rootTurn, authority, space, title, goal, criteria, status string
	assignment, submission, summary, additions                          string
	version, rootStop, requirementsVersion                              int64
}

const workColumns = `w.id,w.root_session_id,w.root_turn_id,w.authority_input_id,w.task_space_id,w.title,w.goal,w.criteria,w.status,w.version,w.root_stop_revision,
 COALESCE(w.current_assignment_id::text,''),COALESCE(w.current_submission_id::text,''),COALESCE(a.summary,''),w.requirements_version,
 COALESCE((SELECT string_agg('- '||m.content,E'\n' ORDER BY m.requirements_version) FROM manager_work_amendments m WHERE m.work_item_id=w.id),'')`

func scanWorkItem(r scanner) (w workItem, err error) {
	err = r.Scan(&w.id, &w.root, &w.rootTurn, &w.authority, &w.space, &w.title, &w.goal, &w.criteria, &w.status, &w.version, &w.rootStop, &w.assignment, &w.submission, &w.summary, &w.requirementsVersion, &w.additions)
	return
}

// This already joins h from the issued Input. A continuation is scoped to
// that approved card and edition, never to the entire original conversation.
const approvedCardWorkInput = `(h.resume_input_id=i.id AND h.state='approved'
 AND h.card_task_id=i.focus_task_id AND h.stop_revision=s.stop_revision
 AND manager_task_card_confirmation_current(h,s))`

// The main WHERE clause already calls manager_input_actor_allowed. Expand
// just the non-authorization part of manager_ordinary_chat_input so an
// ordinary chat turn does not evaluate the same ACL a second time.
func lockWorkSource(ctx context.Context, tx *sql.Tx, scoped service.WorkScope) (workSource, error) {
	v := workSource{session: scoped.Identity.SessionID, input: scoped.InputID}
	id := scoped.Identity
	err := tx.QueryRowContext(ctx, `SELECT s.workspace_id,s.agent_id,t.id,s.stop_revision,COALESCE(h.authority_input_id,i.id),
 COALESCE(i.work_assignment_id::text,''),COALESCE(b.id::text,''),
 CASE WHEN `+webCardCommentInput+` OR `+processCompletionCardInput+` OR (s.mode='chat' AND `+approvedCardWorkInput+`) THEN i.focus_task_id::text ELSE '' END,
 CASE WHEN s.mode='chat' THEN 'chat'
 WHEN i.work_assignment_id IS NOT NULL THEN 'assignee'
 WHEN r.id IS NOT NULL THEN 'review'
 WHEN EXISTS(SELECT 1 FROM manager_work_items w WHERE w.root_session_id=s.id AND w.status IN ('working','awaiting_acceptance','blocked')) THEN ''
 ELSE 'ordinary' END
 FROM manager_sessions s JOIN manager_turns t ON t.id=s.active_turn_id
 JOIN manager_inputs i ON i.id=t.input_id AND i.session_id=s.id
 JOIN platform_agents a ON a.id=s.agent_id AND a.workspace_id=s.workspace_id
 LEFT JOIN manager_human_requests h ON h.id=i.human_request_id
 LEFT JOIN manager_inputs authority ON authority.id=h.authority_input_id
 LEFT JOIN manager_work_boundaries b ON b.id=COALESCE(i.work_submission_id,authority.work_submission_id)
 LEFT JOIN manager_work_items r ON r.id=b.work_item_id AND r.root_session_id=s.id AND r.current_submission_id=b.id AND r.status IN ('awaiting_acceptance','completed')
 LEFT JOIN manager_conversations c ON c.id=s.conversation_id LEFT JOIN manager_task_spaces p ON p.id=s.task_space_id
 WHERE s.id=$1 AND s.engine_id=$2 AND s.assignment_id=$3 AND s.generation=$4 AND i.id=$5
 AND t.assignment_id=$3 AND t.generation=$4 AND t.status='running' AND i.status='started'
 AND (s.mode='task' OR (s.mode='chat' AND i.source_kind='user' AND i.trigger_agent_loop
 AND NOT EXISTS(SELECT FROM manager_human_chat_inputs x WHERE x.input_id=i.id)) OR `+webCardCommentInput+` OR `+processCompletionCardInput+` OR `+approvedCardWorkInput+` OR (s.mode='chat' AND (manager_followup_chat_source(i.id) IS NOT NULL OR i.notification_id IS NOT NULL AND i.source_kind='task_report') AND NOT EXISTS(SELECT FROM manager_human_chat_inputs x WHERE x.input_id=i.id))) AND s.lifecycle='active' AND COALESCE(c.lifecycle,p.lifecycle)='active'
 AND s.stop_revision=s.applied_stop_revision AND a.enabled AND manager_execution_epoch_matches(i.id,a.admission_epoch)
 AND manager_runtime_input_actor_allowed(i.id) FOR UPDATE OF s`, id.SessionID, id.EngineID, id.AssignmentID, id.Generation, scoped.InputID).
		Scan(&v.workspace, &v.agent, &v.turn, &v.stopRev, &v.authority, &v.assignment, &v.submission, &v.focusedCard, &v.role)
	if errors.Is(err, sql.ErrNoRows) || err == nil && v.role == "" {
		return v, service.Fail("work_tool_forbidden", 403, "当前执行无事项工具权限")
	}
	return v, err
}

func currentWorkItem(ctx context.Context, tx *sql.Tx, src workSource) (workItem, error) {
	if src.role == "ordinary" {
		return workItem{}, nil
	}
	return scanWorkItem(tx.QueryRowContext(ctx, `SELECT `+workColumns+` FROM manager_work_items w
 LEFT JOIN manager_work_assignments a ON a.id=w.current_assignment_id
 WHERE ($2='review' AND w.root_session_id=$1 AND w.current_submission_id=NULLIF($3,'')::uuid)
 OR ($2='assignee' AND a.session_id=$1 AND a.id=NULLIF($4,'')::uuid AND w.status='working') FOR UPDATE OF w`,
		src.session, src.role, src.submission, src.assignment))
}

func currentCardOperation(op string) bool {
	switch op {
	case "get_card", "finish_task", "artifact_publish":
		return true
	default:
		return false
	}
}

func cardScopedWorkOperation(op, task string) bool {
	switch op {
	case "get_card", "list_task_cards", "create_task", "list_projects", "get_project":
		return true
	case "finish_task", "read_task_artifact", "artifact_publish", "stop_card", "supplement_card":
		return service.ValidID(task)
	default:
		return false
	}
}

func (s *Store) WorkTool(ctx context.Context, scope service.WorkScope, op string, arg service.WorkArguments) (any, error) {
	if op == "file_materialize" {
		if arg.File == nil || !arg.File.Valid() || arg.FileID != "" || arg.Path != "" || arg.File.Kind == service.FileProject {
			return nil, service.Fail("invalid_file_ref", 400, "请提供有效的用户附件、产物或交接文件引用")
		}
		if arg.File.Kind == service.FileInput {
			if arg.TaskID != "" {
				return nil, service.Fail("invalid_file_ref", 400, "用户附件不传 task_id")
			}
			return s.materializeInputReference(ctx, scope, *arg.File)
		}
		arg.FileID = arg.File.ID
		op = "read_task_artifact"
	}
	if err := normalizeCardArgs(op, &arg); err != nil {
		return nil, err
	}
	timing := service.TaskCardTimingFrom(ctx)
	tx, cleanup, commit, err := s.beginWorkToolTx(ctx, timing)
	if err != nil {
		return nil, err
	}
	defer cleanup()
	scopeStart := time.Now()
	src, err := lockWorkSource(ctx, tx, scope)
	if timing != nil {
		timing.Scope = time.Since(scopeStart)
	}
	if err != nil {
		return nil, err
	}
	if err = prepareWorkToolScope(ctx, tx, src, op, &arg); err != nil {
		return nil, err
	}
	if op == "list_projects" || op == "get_project" {
		return projectWorkTool(ctx, tx, src, op, arg)
	}
	background, err := backgroundCardCreation(ctx, tx, src, op)
	if err != nil {
		return nil, err
	}
	if background {
		out, err := s.createBackgroundCard(ctx, tx, src, scope, arg)
		if err != nil {
			return nil, err
		}
		return out, commit()
	}
	if src.focusedCard != "" {
		if arg.TaskID != src.focusedCard {
			return nil, cardConflict()
		}
		if op == "get_card" {
			return readCardExecutionReceipt(ctx, tx, src, arg.TaskID)
		}
		if op != "finish_task" && op != "read_task_artifact" && op != "artifact_publish" {
			return nil, cardConflict()
		}
	}

	switch op {
	case "supplement_card", "stop_card":
		out, err := s.controlChatCard(ctx, tx, src, op, arg)
		if err != nil {
			return nil, err
		}
		return out, commit()
	case "get_card":
		return s.getCardWorkTool(ctx, tx, src, arg)
	case "create_task", "revise_task", "read_task_artifact", "begin_task", "finish_task", "list_task_cards":
		started := time.Now()
		out, cardErr := s.cardOperation(ctx, tx, src, op, arg)
		if timing != nil {
			timing.CardOperation = time.Since(started)
		}
		if cardErr != nil {
			return nil, cardErr
		}
		return out, commit()
	}
	if src.role == "chat" && op != "artifact_publish" {
		return nil, service.Fail("work_tool_forbidden", 403, "此操作需要任务角色")
	}
	if op == "artifact_publish" {
		return s.publishArtifactWorkTool(ctx, tx, src, arg, commit)
	}
	return nil, service.Fail("invalid_work_operation", 400, "任务卡工具操作无效")
}

// A trigger report has no human speaker and its source-space path creates
// a real independent background execution instead of an inline chat card.
func backgroundCardCreation(ctx context.Context, tx *sql.Tx, src workSource, op string) (bool, error) {
	if op != "create_task" {
		return false, nil
	}
	if src.role == "ordinary" {
		return true, nil
	}
	if src.role != "chat" {
		return false, nil
	}
	var triggerReport bool
	err := tx.QueryRowContext(ctx, `SELECT notification_id IS NOT NULL AND source_kind='task_report' FROM manager_inputs WHERE id=$1`, src.input).Scan(&triggerReport)
	return triggerReport, err
}

func normalizeCardArgs(op string, arg *service.WorkArguments) error {
	if op == "create_task" {
		if !arg.DeferStart && len(arg.Files)+len(arg.AttachmentIDs)+len(arg.AttachmentPaths) > 0 {
			return service.Fail("invalid_card", 400, "只可为新建的待办保存附件")
		}
		return normalizeCardFiles(arg)
	}
	if op != "supplement_card" {
		return nil
	}
	if arg.Changes != "" {
		if arg.Goal != "" {
			return service.Fail("invalid_card", 400, "本次变化只填 changes")
		}
		arg.Goal, arg.Changes = arg.Changes, ""
	}
	if arg.Deliverables != nil {
		if arg.RestartEdition > 0 && strings.TrimSpace(arg.Goal) == "" {
			return service.Fail("invalid_card", 400, "重开任务需要填写本次变化")
		}
		if err := arg.PrepareDeliverables(); err != nil {
			return err
		}
		for _, selector := range arg.RequiredFiles {
			if !cardHandoffText(selector, 240) {
				return service.Fail("invalid_deliverable", 400, "交付文件名称或媒体类型无效")
			}
		}
	}
	return normalizeCardFiles(arg)
}

func normalizeCardFiles(arg *service.WorkArguments) error {
	if arg.Files != nil {
		if len(arg.AttachmentIDs)+len(arg.AttachmentPaths) != 0 {
			return service.Fail("invalid_file_ref", 400, "不要同时使用新旧文件字段")
		}
		ids, paths, err := service.SplitInputFiles(arg.Files)
		if err != nil {
			return err
		}
		arg.AttachmentIDs, arg.AttachmentPaths, arg.Files = ids, paths, nil
	}
	return nil
}

func (s *Store) beginWorkToolTx(ctx context.Context, timing *service.TaskCardTiming) (*sql.Tx, func(), func() error, error) {
	var conn *sql.Conn
	var tx *sql.Tx
	var err error
	if timing == nil {
		tx, err = s.DB.BeginTx(ctx, nil)
	} else {
		timing.TransactionObserved = true
		start := time.Now()
		conn, err = s.DB.Conn(ctx)
		timing.Connection = time.Since(start)
		if err != nil {
			return nil, nil, nil, err
		}
		start = time.Now()
		tx, err = conn.BeginTx(ctx, nil)
		timing.Begin = time.Since(start)
		if err != nil {
			_ = conn.Close() //nolint:errcheck // Returning the transaction begin error.
			return nil, nil, nil, err
		}
	}
	if err != nil {
		return nil, nil, nil, err
	}
	cleanup := func() {
		_ = tx.Rollback() //nolint:errcheck // Commit or the operational error owns the result.
		if conn != nil {
			_ = conn.Close() //nolint:errcheck // Returning connection to the pool after rollback/commit.
		}
	}
	commit := func() error {
		if timing == nil {
			return tx.Commit()
		}
		timing.CommitStarted = true
		started := time.Now()
		out := tx.Commit()
		timing.Commit = time.Since(started)
		return out
	}
	return tx, cleanup, commit, nil
}

func prepareWorkToolScope(ctx context.Context, tx *sql.Tx, src workSource, op string, arg *service.WorkArguments) error {
	if op == "read_task_artifact" && arg.File != nil {
		if err := bindMaterializeTask(ctx, tx, src, arg); err != nil {
			return err
		}
	}
	if src.role != "chat" && arg.TaskID == "" && currentCardOperation(op) {
		taskID, err := currentCardTaskID(ctx, tx, src.session)
		if err != nil {
			return err
		}
		arg.TaskID = taskID
	}
	check := ensureTurnToolCallsOpen
	if cardScopedWorkOperation(op, arg.TaskID) {
		check = ensureExplicitCardTool
	}
	if err := check(ctx, tx, src.turn); err != nil {
		return err
	}
	if op == "create_task" || op == "revise_task" {
		if op == "create_task" && arg.TaskID != "" || op == "revise_task" && !service.ValidID(arg.TaskID) {
			return service.Fail("invalid_card", 400, "创建新任务时省略 task_id，修订时须指定原任务")
		}
		if err := arg.PrepareDeliverables(); err != nil {
			return err
		}
	}
	return nil
}

func (s *Store) getCardWorkTool(ctx context.Context, tx *sql.Tx, src workSource, arg service.WorkArguments) (any, error) {
	if !service.ValidID(arg.TaskID) {
		return nil, service.Fail("invalid_card", 400, "请指定任务卡")
	}
	if src.role == "chat" {
		return s.cardOperation(ctx, tx, src, "list_task_cards", arg)
	}
	var allowed bool
	if err := tx.QueryRowContext(ctx, `SELECT EXISTS(SELECT FROM manager_sessions WHERE id=$1 AND task_id=$2 AND card_released_at IS NULL)`, src.session, arg.TaskID).Scan(&allowed); err != nil {
		return nil, err
	}
	if !allowed {
		return nil, cardConflict()
	}
	return readCardExecutionReceipt(ctx, tx, src, arg.TaskID)
}

func (s *Store) publishArtifactWorkTool(ctx context.Context, tx *sql.Tx, src workSource, arg service.WorkArguments, commit func() error) (any, error) {
	card, err := boundCard(ctx, tx, src, arg.TaskID)
	if err != nil {
		return nil, err
	}
	if src.role == "chat" && card.ID == "" {
		return nil, service.Fail("card_required", 409, "保存产物需要任务卡；仅把文件发回当前对话时用 reply_with_files")
	}
	if arg.Purpose == "supporting_material" {
		if !service.ValidID(arg.TaskID) || card.ID == "" {
			return nil, service.Fail("card_required", 409, "补充材料需要指定任务卡")
		}
		note, err := s.recordCardMaterial(ctx, tx, src, card, arg.Path)
		if err != nil {
			return nil, err
		}
		return note, commit()
	}
	if arg.Purpose != "" && arg.Purpose != "deliverable" {
		return nil, service.Fail("invalid_file_purpose", 400, "附件用途无效")
	}
	if card.ID != "" {
		if err = ensureCardNotWaiting(ctx, tx, card.ID); err != nil {
			return nil, err
		}
	}
	a, err := s.publishArtifact(ctx, tx, src, arg.Path, card)
	if err != nil {
		return nil, err
	}
	if err = attachCardArtifact(ctx, tx, card, a.ID); err != nil {
		return nil, err
	}
	if card.ID != "" {
		var ready bool
		if err = tx.QueryRowContext(ctx, `SELECT state='working' AND cardinality(required_files)>0 AND `+filesReady+` FROM manager_task_card_editions e WHERE task_id=$1 AND edition=$2`, card.ID, card.Edition).Scan(&ready); err != nil {
			return nil, err
		}
		if ready {
			a.NextAction = "本版登记的文件已齐。完成内容核验后调用当前任务的交付工具提交本版，再告知用户可验收。"
		}
	}
	return a, commit()
}

func workReceiverReady(protocolParam string) string {
	return `a.enabled AND a.harness='pi' AND (
 EXISTS(SELECT 1 FROM platform_model_profiles p WHERE p.id=a.model_profile_id AND p.workspace_id=a.workspace_id AND p.enabled AND p.validated AND p.protocol=ANY(` + protocolParam + `::text[]))
 OR EXISTS(SELECT FROM platform_proxy_models p LEFT JOIN platform_agent_model_keys k ON k.agent_id=a.id WHERE p.id=a.platform_model_id AND p.enabled AND p.validated AND p.protocol=ANY(` + protocolParam + `::text[]) AND (k.agent_id IS NOT NULL OR EXISTS(SELECT FROM platform_workspaces w WHERE w.id=a.workspace_id AND w.assistant_agent_id=a.id))))`
}

func (s *Store) workHarness(ctx context.Context, cfg *service.HarnessConfig) error {
	if cfg.Mode != "task" {
		return nil
	}
	return s.DB.QueryRowContext(ctx, `SELECT COALESCE(COALESCE(a.id,card.id)::text,''),COALESCE(COALESCE(a.source_agent_id,card.source_agent_id)::text,''),
 CASE WHEN a.id IS NOT NULL THEN 'assignee'
 WHEN w.id IS NOT NULL THEN 'review'
 WHEN EXISTS(SELECT 1 FROM manager_work_items root WHERE root.root_session_id=i.session_id AND root.status IN ('working','awaiting_acceptance','blocked')) THEN ''
 ELSE 'ordinary' END
 FROM manager_inputs i
 LEFT JOIN manager_work_assignments a ON a.id=i.work_assignment_id AND a.session_id=i.session_id
 LEFT JOIN manager_task_card_handoffs card ON card.id=i.card_handoff_id AND card.destination_session_id=i.session_id
 LEFT JOIN manager_human_requests h ON h.id=i.human_request_id LEFT JOIN manager_inputs original ON original.id=h.authority_input_id
 LEFT JOIN manager_work_boundaries b ON b.id=COALESCE(i.work_submission_id,original.work_submission_id)
 LEFT JOIN manager_work_items w ON w.id=b.work_item_id AND w.root_session_id=i.session_id AND w.current_submission_id=b.id
 AND w.status IN ('awaiting_acceptance','completed') WHERE i.id=$1 AND i.session_id=$2`, cfg.InputID, cfg.SessionID).
		Scan(&cfg.WorkAssignmentID, &cfg.WorkSourceAgentID, &cfg.WorkRole)
}
