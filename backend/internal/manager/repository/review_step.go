package repository

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"slices"

	"github.com/unrealm-ai/kikonow/backend/internal/manager/service"
	"github.com/unrealm-ai/kikonow/contracts/environment"
)

func (s *Store) DispatchReviewStep(ctx context.Context, w, actor, taskID string, in service.DispatchReviewStepInput) (service.TaskStepRun, error) {
	var out service.TaskStepRun
	tx, err := s.DB.BeginTx(ctx, nil)
	if err != nil {
		return out, err
	}
	defer func() { _ = tx.Rollback() }() //nolint:errcheck // Commit owns success.
	if actor != "" {
		if err = lockWorkspaceRole(ctx, tx, w, actor, false); err != nil {
			return out, err
		}
	}
	// Lock the task card without transferring ownership away from the Dev employee.
	var devAgentID, conversationID, sourceChatInputID string
	var edition int
	err = tx.QueryRowContext(ctx, `SELECT k.agent_id,COALESCE(k.conversation_id::text,''),COALESCE(k.source_chat_input_id::text,''),k.card_edition
 FROM manager_tasks k WHERE k.workspace_id=$1 AND k.id=$2 FOR UPDATE OF k`, w, taskID).
		Scan(&devAgentID, &conversationID, &sourceChatInputID, &edition)
	if err != nil {
		return out, visibleError(err)
	}
	// Separation of Duties: independent Reviewer MUST be a distinct AI employee.
	if in.TargetEmployeeID == devAgentID {
		return out, service.Fail("reviewer_must_be_independent", 403, "独立审核须由不同于当前开发员工的 Reviewer 员工执行")
	}
	devPolicy, err := loadEmployeeResourcePolicyTx(ctx, tx, w, devAgentID)
	if err != nil {
		return out, err
	}
	if len(devPolicy.SeparationOfDuties.AllowedReviewerIDs) > 0 && !slices.Contains(devPolicy.SeparationOfDuties.AllowedReviewerIDs, in.TargetEmployeeID) {
		return out, service.Fail("reviewer_not_allowed", 403, "目标员工不在当前员工允许的独立 Reviewer 名单内")
	}
	// Load Reviewer employee configuration (independent identity & model!).
	var revName, revInstruction, revHarness string
	var revVersion, revEpoch int64
	var revModelProfile, revPlatformModel sql.NullString
	var revModelVersion sql.NullInt64
	err = tx.QueryRowContext(ctx, `SELECT a.name,a.instruction,a.harness,a.version,a.admission_epoch,
 a.model_profile_id,a.platform_model_id,(SELECT mp.version FROM platform_model_profiles mp WHERE mp.id=a.model_profile_id)
 FROM platform_agents a WHERE a.workspace_id=$1 AND a.id=$2 AND a.enabled FOR SHARE`, w, in.TargetEmployeeID).
		Scan(&revName, &revInstruction, &revHarness, &revVersion, &revEpoch, &revModelProfile, &revPlatformModel, &revModelVersion)
	if errors.Is(err, sql.ErrNoRows) {
		return out, service.Fail("reviewer_unavailable", 404, "目标独立 Reviewer 员工不存在或已停用")
	}
	if err != nil {
		return out, err
	}
	// Validate current plan version and node_kind == 'employee_review'.
	var planVersionID, nodeTitle, nodeKind string
	var planVersion int
	err = tx.QueryRowContext(ctx, `SELECT v.id,v.plan_version,n.title,n.node_kind
 FROM manager_task_plan_versions v JOIN manager_task_plan_nodes n ON n.plan_version_id=v.id
 WHERE v.task_id=$1 AND v.edition=$2 AND n.node_key=$3
 ORDER BY v.plan_version DESC LIMIT 1 FOR UPDATE OF n`, taskID, edition, in.NodeKey).
		Scan(&planVersionID, &planVersion, &nodeTitle, &nodeKind)
	if errors.Is(err, sql.ErrNoRows) {
		return out, service.Fail("plan_node_not_found", 404, "当前任务计划中不存在审核节点 "+in.NodeKey)
	}
	if err != nil {
		return out, err
	}
	if nodeKind != service.PlanNodeEmployeeReview {
		return out, service.Fail("invalid_node_kind", 409, "节点 "+in.NodeKey+" 不是独立审核节点 (employee_review)")
	}
	var attempt int
	if err = tx.QueryRowContext(ctx, `SELECT COALESCE(MAX(attempt),0)+1 FROM manager_task_step_runs
 WHERE task_id=$1 AND edition=$2 AND node_key=$3`, taskID, edition, in.NodeKey).Scan(&attempt); err != nil {
		return out, err
	}
	runID := service.NewID()
	sessionID := service.NewID()
	originInputID := firstNonEmpty(in.OriginInputID, sourceChatInputID)

	// Synthesize Reviewer's read-only capability lease (ro_no_bash) under Reviewer's OWN resource policy!
	leaseID, synthCaps, err := s.synthesizeStepLeaseTx(ctx, tx, stepLeaseRequest{
		WorkspaceID:    w,
		TaskID:         taskID,
		Edition:        edition,
		StepRunID:      runID,
		SessionID:      sessionID,
		GrantorAgentID: devAgentID,
		TargetAgentID:  in.TargetEmployeeID,
		OriginInputID:  originInputID,
		BuiltinProfile: service.BuiltinProfileRONoBash,
		SkillIDs:       in.LeaseSkillIDs,
		MCPTools:       in.LeaseMCPTools,
	})
	if err != nil {
		return out, err
	}

	cfg := service.Configuration{
		AgentVersion:    revVersion,
		ModelProfileID:  revModelProfile.String,
		PlatformModelID: revPlatformModel.String,
		ModelVersion:    revModelVersion.Int64,
		Harness:         revHarness,
		Instruction:     fmt.Sprintf("[独立审核 Reviewer · 只读验收 · 节点 %s]\n%s", nodeTitle, revInstruction),
		Capabilities:    synthCaps,
	}
	cfgBytes, err := json.Marshal(cfg)
	if err != nil {
		return out, err
	}
	subBy, chanPrin, chanG, err := resolveStepOriginActorTx(ctx, tx, w, originInputID, actor)
	if err != nil {
		return out, err
	}
	reviewerConvID, err := resolveReviewerConversationTx(ctx, tx, w, in.TargetEmployeeID, subBy)
	if err != nil {
		return out, err
	}
	title := fmt.Sprintf("[Reviewer] %s #%d", nodeTitle, attempt)
	if _, err = tx.ExecContext(ctx, `INSERT INTO manager_sessions(
 id,workspace_id,agent_id,conversation_id,task_id,created_by,channel_created_by,mode,title,configuration,card_handoff_execution,session_role,step_run_id,last_input_seq)
 VALUES($1,$2,$3,$4,$5,$6,$7,'task',$8,$9,true,'reviewer',$10,1)`,
		sessionID, w, in.TargetEmployeeID, reviewerConvID, taskID, subBy, chanPrin, title, cfgBytes, runID); err != nil {
		return out, err
	}

	// Resolve target sandbox to attach in READ-ONLY mode (never transferring ownership).
	sandboxID, attachmentID, err := attachReviewerSandboxROTx(ctx, tx, w, taskID, edition, conversationID, sessionID, in.TargetEmployeeID, in.SandboxID)
	if err != nil {
		return out, err
	}
	if err = insertStepLeaseRowTx(ctx, tx, leaseID, w, taskID, runID, sessionID, devAgentID, in.TargetEmployeeID, originInputID, service.BuiltinProfileRONoBash, in.LeaseSkillIDs, in.LeaseMCPTools, synthCaps); err != nil {
		return out, err
	}

	// Enqueue initial review input for Reviewer session.
	inputID := service.NewID()
	if _, err = tx.ExecContext(ctx, `INSERT INTO manager_inputs(
 id,workspace_id,session_id,seq,text,submitted_by,admission_epoch,channel_principal_id,channel_generation,
 status,delivery_mode,source_kind,report_enabled,trigger_agent_loop,focus_task_id)
 VALUES($1,$2,$3,1,$4,$5,$6,$7,$8,'queued','queue','system',false,true,$9)`,
		inputID, w, sessionID, in.Instructions, subBy, revEpoch, chanPrin, chanG, taskID); err != nil {
		return out, err
	}
	if _, err = tx.ExecContext(ctx, `UPDATE manager_sessions SET initial_input_id=$2 WHERE id=$1`, sessionID, inputID); err != nil {
		return out, err
	}
	if _, err = tx.ExecContext(ctx, `UPDATE manager_task_plan_nodes SET status='running',target_employee_id=$3 WHERE plan_version_id=$1 AND node_key=$2`, planVersionID, in.NodeKey, in.TargetEmployeeID); err != nil {
		return out, err
	}
	err = tx.QueryRowContext(ctx, `INSERT INTO manager_task_step_runs(
 id,workspace_id,task_id,edition,plan_version,node_key,attempt,session_role,worker_archetype,agent_id,session_id,sandbox_id,sandbox_attachment_id,capability_lease_id,status)
 VALUES($1,$2,$3,$4,$5,$6,$7,'reviewer','reviewer',$8,$9,$10,$11,$12,'running')
 RETURNING started_at`,
		runID, w, taskID, edition, planVersion, in.NodeKey, attempt, in.TargetEmployeeID, sessionID, sandboxID, attachmentID, leaseID).Scan(&out.StartedAt)
	if err != nil {
		return out, err
	}
	if err = cardVersion(ctx, tx, cardBinding{ID: taskID}); err != nil {
		return out, err
	}
	if _, err = tx.ExecContext(ctx, `SELECT pg_notify('kiko_runtime_input_v1', $1)`, sessionID); err != nil {
		return out, err
	}
	out.ID, out.WorkspaceID, out.TaskID, out.Edition, out.PlanVersion = runID, w, taskID, edition, planVersion
	out.NodeKey, out.Attempt, out.SessionRole, out.WorkerArchetype = in.NodeKey, attempt, service.SessionRoleReviewer, "reviewer"
	out.AgentID, out.AgentName, out.Status = in.TargetEmployeeID, revName, "running"
	out.SessionID, out.SandboxID, out.SandboxAttachmentID = &sessionID, sandboxID, attachmentID
	out.CapabilityLeaseID = &leaseID
	out.OutputArtifacts = []string{}
	out.ReviewComments = []service.ReviewIssue{}
	return out, tx.Commit()
}

func resolveReviewerConversationTx(ctx context.Context, tx *sql.Tx, w, reviewerAgentID string, subBy any) (string, error) {
	var convID string
	err := tx.QueryRowContext(ctx, `SELECT id::text FROM manager_conversations
 WHERE workspace_id=$1 AND agent_id=$2 AND lifecycle='active' AND web_group_id IS NULL AND channel_binding_id IS NULL
 ORDER BY created_at ASC LIMIT 1`, w, reviewerAgentID).Scan(&convID)
	if err == nil && convID != "" {
		return convID, nil
	}
	if err != nil && !errors.Is(err, sql.ErrNoRows) {
		return "", err
	}
	creator := subBy
	if creator == nil {
		var ownerID string
		if err = tx.QueryRowContext(ctx, `SELECT user_id::text FROM platform_members WHERE workspace_id=$1 AND role='owner' AND status='active' LIMIT 1`, w).Scan(&ownerID); err != nil {
			return "", err
		}
		creator = ownerID
	}
	convID = service.NewID()
	if _, err = tx.ExecContext(ctx, `INSERT INTO manager_conversations(id,workspace_id,agent_id,created_by,title)
 VALUES($1,$2,$3,$4,'Independent Review')`, convID, w, reviewerAgentID, creator); err != nil {
		return "", err
	}
	return convID, nil
}

func attachReviewerSandboxROTx(ctx context.Context, tx *sql.Tx, w, taskID string, edition int, conversationID, sessionID, reviewerAgentID, requestedSandboxID string) (*string, *string, error) {
	sandboxID := requestedSandboxID
	if sandboxID == "" {
		if err := tx.QueryRowContext(ctx, `SELECT sandbox_id::text FROM manager_task_step_runs
 WHERE workspace_id=$1 AND task_id=$2 AND edition=$3 AND session_role='swarm_worker' AND sandbox_id IS NOT NULL
 ORDER BY started_at DESC,id DESC LIMIT 1`, w, taskID, edition).Scan(&sandboxID); err != nil && !errors.Is(err, sql.ErrNoRows) {
			return nil, nil, err
		}
	}
	if sandboxID == "" && conversationID != "" {
		if err := tx.QueryRowContext(ctx, `SELECT id::text FROM manager_conversation_sandboxes WHERE workspace_id=$1 AND conversation_id=$2 LIMIT 1`, w, conversationID).Scan(&sandboxID); err != nil && !errors.Is(err, sql.ErrNoRows) {
			return nil, nil, err
		}
	}
	if sandboxID == "" {
		return nil, nil, nil
	}
	var sbLifecycle string
	err := tx.QueryRowContext(ctx, `SELECT `+sandboxLifecycle+`
 FROM manager_conversation_sandboxes b
 LEFT JOIN manager_conversations c ON c.id=b.conversation_id
 LEFT JOIN manager_sessions owner ON owner.id=b.session_id
 LEFT JOIN manager_task_spaces p ON p.id=owner.task_space_id
 WHERE b.workspace_id=$1 AND b.id=$2 FOR SHARE OF b`, w, sandboxID).Scan(&sbLifecycle)
	if err != nil {
		return nil, nil, visibleError(err)
	}
	if sbLifecycle != "active" {
		return nil, nil, service.Fail("sandbox_archived", 409, "待验收沙箱已归档或已销毁")
	}
	attID := service.NewID()
	if _, err = tx.ExecContext(ctx, `INSERT INTO manager_sandbox_attachments(
 id,workspace_id,sandbox_id,session_id,agent_id,access_mode,isolation_mode,worktree_rel_path,worktree_branch,write_scopes)
 VALUES($1,$2,$3,$4,$5,$6,$7,'','','{}'::text[])`,
		attID, w, sandboxID, sessionID, reviewerAgentID, environment.AccessReadOnly, environment.IsolationShared); err != nil {
		return nil, nil, err
	}
	return &sandboxID, &attID, nil
}

func (s *Store) SubmitReviewVerdict(ctx context.Context, w, sessionID string, in service.SubmitReviewVerdictInput) (service.TaskStepRun, error) {
	var out service.TaskStepRun
	tx, err := s.DB.BeginTx(ctx, nil)
	if err != nil {
		return out, err
	}
	defer func() { _ = tx.Rollback() }() //nolint:errcheck // Commit owns success.
	issues := in.Issues
	if issues == nil {
		issues = []service.ReviewIssue{}
	}
	issuesJSON, err := json.Marshal(issues)
	if err != nil {
		return out, err
	}
	status := "passed"
	wakeKind := "review_approved"
	if in.Verdict == "rejected" {
		status = "rejected"
		wakeKind = "review_rejected"
	}
	err = tx.QueryRowContext(ctx, `UPDATE manager_task_step_runs SET
 status=$3,review_verdict=$4,review_comments=$5,output_summary=$6,finished_at=now()
 WHERE workspace_id=$1 AND session_id=$2 AND session_role='reviewer' AND status='running'
 RETURNING id,workspace_id,task_id,edition,plan_version,node_key,attempt,session_role,worker_archetype,agent_id,
 session_id,sandbox_id,sandbox_attachment_id,capability_lease_id,batch_id,status,output_summary,review_verdict,started_at,finished_at`,
		w, sessionID, status, in.Verdict, issuesJSON, in.Summary).
		Scan(&out.ID, &out.WorkspaceID, &out.TaskID, &out.Edition, &out.PlanVersion, &out.NodeKey, &out.Attempt,
			&out.SessionRole, &out.WorkerArchetype, &out.AgentID, &out.SessionID, &out.SandboxID, &out.SandboxAttachmentID,
			&out.CapabilityLeaseID, &out.BatchID, &out.Status, &out.OutputSummary, &out.ReviewVerdict, &out.StartedAt, &out.FinishedAt)
	if err != nil {
		return out, visibleError(err)
	}
	out.OutputArtifacts = []string{}
	out.ReviewComments = issues
	// Update node status in current plan version.
	if _, err = tx.ExecContext(ctx, `UPDATE manager_task_plan_nodes n SET status=$3
 FROM manager_task_plan_versions v
 WHERE v.id=n.plan_version_id AND v.task_id=$1 AND v.edition=$2 AND v.plan_version=$4 AND n.node_key=$5`,
		out.TaskID, out.Edition, status, out.PlanVersion, out.NodeKey); err != nil {
		return out, err
	}
	// Release Reviewer's RO sandbox attachment and revoke its ephemeral lease.
	if err = releaseStepResourcesTx(ctx, tx, w, out.SandboxID, out.SandboxAttachmentID, out.CapabilityLeaseID); err != nil {
		return out, err
	}
	// Wake the Dev AI employee in Orchestrator Wake mode with the Reviewer's structured verdict.
	if _, err = enqueueOrchestratorWakeTx(ctx, tx, w, out.TaskID, nil, service.OrchestratorWakePayload{
		Kind:        wakeKind,
		PlanVersion: out.PlanVersion,
		Steps: []service.OrchestratorWakeStepItem{{
			StepRunID:      out.ID,
			NodeKey:        out.NodeKey,
			Attempt:        out.Attempt,
			SessionRole:    out.SessionRole,
			Status:         out.Status,
			OutputSummary:  out.OutputSummary,
			ReviewVerdict:  out.ReviewVerdict,
			ReviewComments: out.ReviewComments,
		}},
	}); err != nil {
		return out, err
	}
	if err = cardVersion(ctx, tx, cardBinding{ID: out.TaskID}); err != nil {
		return out, err
	}
	return out, tx.Commit()
}
