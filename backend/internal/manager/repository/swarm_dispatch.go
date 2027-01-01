package repository

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"

	"github.com/unrealm-ai/kikonow/backend/internal/manager/service"
	"github.com/unrealm-ai/kikonow/contracts/environment"
)

func (s *Store) DispatchSwarmSteps(ctx context.Context, w, actor, taskID string, in service.DispatchStepsInput) ([]service.TaskStepRun, error) {
	tx, err := s.DB.BeginTx(ctx, nil)
	if err != nil {
		return nil, err
	}
	defer func() { _ = tx.Rollback() }() //nolint:errcheck // Commit owns success.
	if actor != "" {
		if err = lockWorkspaceRole(ctx, tx, w, actor, false); err != nil {
			return nil, err
		}
	}
	var conversationID, agentID, sourceChatInputID string
	var edition int
	var agentVersion, admissionEpoch int64
	var agentName, agentRole, agentInstruction, agentHarness string
	var modelProfileID, platformModelID sql.NullString
	var modelVersion sql.NullInt64
	err = tx.QueryRowContext(ctx, `SELECT COALESCE(k.conversation_id::text,''),k.agent_id,COALESCE(k.source_chat_input_id::text,''),k.card_edition,
 a.version,a.admission_epoch,a.name,a.role,a.instruction,a.harness,a.model_profile_id,a.platform_model_id,
 (SELECT mp.version FROM platform_model_profiles mp WHERE mp.id=a.model_profile_id)
 FROM manager_tasks k JOIN platform_agents a ON a.id=k.agent_id
 WHERE k.workspace_id=$1 AND k.id=$2 AND a.enabled FOR UPDATE OF k`, w, taskID).
		Scan(&conversationID, &agentID, &sourceChatInputID, &edition, &agentVersion, &admissionEpoch,
			&agentName, &agentRole, &agentInstruction, &agentHarness, &modelProfileID, &platformModelID, &modelVersion)
	if err != nil {
		return nil, visibleError(err)
	}
	var planVersionID string
	var planVersion int
	err = tx.QueryRowContext(ctx, `SELECT id,plan_version FROM manager_task_plan_versions
 WHERE task_id=$1 AND edition=$2 ORDER BY plan_version DESC LIMIT 1`, taskID, edition).Scan(&planVersionID, &planVersion)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, service.Fail("plan_required", 409, "请先保存任务计划版本后再按步骤派活")
	}
	if err != nil {
		return nil, err
	}
	batchID := service.NewID()
	runs := make([]service.TaskStepRun, 0, len(in.Steps))
	for _, spec := range in.Steps {
		run, stepErr := s.dispatchOneSwarmStepTx(ctx, tx, swarmDispatchCtx{
			workspaceID: w, actor: actor, taskID: taskID, conversationID: conversationID,
			agentID: agentID, agentName: agentName, agentVersion: agentVersion, admissionEpoch: admissionEpoch,
			agentInstruction: agentInstruction, agentHarness: agentHarness,
			modelProfileID: modelProfileID, platformModelID: platformModelID, modelVersion: modelVersion,
			edition: edition, planVersionID: planVersionID, planVersion: planVersion,
			batchID: batchID, originInputID: firstNonEmpty(in.OriginInputID, sourceChatInputID),
		}, spec)
		if stepErr != nil {
			return nil, stepErr
		}
		runs = append(runs, run)
	}
	if err = cardVersion(ctx, tx, cardBinding{ID: taskID}); err != nil {
		return nil, err
	}
	return runs, tx.Commit()
}

type swarmDispatchCtx struct {
	workspaceID, actor, taskID, conversationID string
	agentID, agentName, agentInstruction       string
	agentHarness, planVersionID, batchID       string
	originInputID                              string
	edition, planVersion                       int
	agentVersion, admissionEpoch               int64
	modelProfileID, platformModelID            sql.NullString
	modelVersion                               sql.NullInt64
}

func firstNonEmpty(values ...string) string {
	for _, v := range values {
		if v != "" {
			return v
		}
	}
	return ""
}

func resolveStepOriginActorTx(ctx context.Context, tx *sql.Tx, w, originInputID, actor string) (subBy, chanPrin, chanG any, err error) {
	if originInputID != "" {
		scanErr := tx.QueryRowContext(ctx, `SELECT submitted_by,channel_principal_id,channel_generation FROM manager_inputs WHERE id=$1`, originInputID).
			Scan(&subBy, &chanPrin, &chanG)
		if scanErr != nil && !errors.Is(scanErr, sql.ErrNoRows) {
			return nil, nil, nil, scanErr
		}
	}
	if subBy == nil && chanPrin == nil && actor != "" {
		subBy = actor
	}
	if subBy == nil && chanPrin == nil {
		var ownerID string
		if err = tx.QueryRowContext(ctx, `SELECT user_id::text FROM platform_members WHERE workspace_id=$1 AND role='owner' AND status='active' LIMIT 1`, w).Scan(&ownerID); err != nil {
			return nil, nil, nil, err
		}
		subBy = ownerID
	}
	if subBy != nil && chanPrin != nil {
		// Satisfy manager_session_creator exclusive-or invariant.
		subBy = nil
	}
	return subBy, chanPrin, chanG, nil
}

func (s *Store) dispatchOneSwarmStepTx(ctx context.Context, tx *sql.Tx, d swarmDispatchCtx, spec service.DispatchStepSpec) (service.TaskStepRun, error) {
	var out service.TaskStepRun
	var nodeTitle, nodeKind string
	err := tx.QueryRowContext(ctx, `SELECT title,node_kind FROM manager_task_plan_nodes
 WHERE plan_version_id=$1 AND node_key=$2 FOR UPDATE`, d.planVersionID, spec.NodeKey).Scan(&nodeTitle, &nodeKind)
	if errors.Is(err, sql.ErrNoRows) {
		return out, service.Fail("plan_node_not_found", 404, "计划中不存在步骤节点 "+spec.NodeKey)
	}
	if err != nil {
		return out, err
	}
	if nodeKind != service.PlanNodeSwarmAgent && nodeKind != service.PlanNodePlannedWave {
		return out, service.Fail("invalid_node_kind", 409, "节点 "+spec.NodeKey+" 不是可派发给 Swarm 的执行节点")
	}
	var attempt int
	if err = tx.QueryRowContext(ctx, `SELECT COALESCE(MAX(attempt),0)+1 FROM manager_task_step_runs
 WHERE task_id=$1 AND edition=$2 AND node_key=$3`, d.taskID, d.edition, spec.NodeKey).Scan(&attempt); err != nil {
		return out, err
	}
	runID := service.NewID()
	sessionID := service.NewID()

	// Build step session configuration (synthesizing ephemeral step capability lease if Phase 3 hook is wired).
	cfg := service.Configuration{
		AgentVersion:    d.agentVersion,
		ModelProfileID:  d.modelProfileID.String,
		PlatformModelID: d.platformModelID.String,
		ModelVersion:    d.modelVersion.Int64,
		Harness:         d.agentHarness,
		Instruction:     fmt.Sprintf("[Swarm Worker · %s · 节点 %s]\n%s", spec.Archetype, nodeTitle, d.agentInstruction),
	}
	var leaseID *string
	if len(spec.LeaseSkillIDs) > 0 || len(spec.LeaseMCPTools) > 0 || spec.BuiltinProfile != service.BuiltinProfileRWFull {
		lid, synthCaps, leaseErr := s.synthesizeStepLeaseTx(ctx, tx, stepLeaseRequest{
			WorkspaceID: d.workspaceID, TaskID: d.taskID, Edition: d.edition, StepRunID: runID, SessionID: sessionID,
			GrantorAgentID: d.agentID, TargetAgentID: d.agentID, OriginInputID: d.originInputID,
			BuiltinProfile: spec.BuiltinProfile, SkillIDs: spec.LeaseSkillIDs, MCPTools: spec.LeaseMCPTools,
		})
		if leaseErr != nil {
			return out, leaseErr
		}
		if lid != "" {
			leaseID = &lid
		}
		if synthCaps != nil {
			cfg.Capabilities = synthCaps
		}
	}
	cfgBytes, err := json.Marshal(cfg)
	if err != nil {
		return out, err
	}
	var convArg any
	if d.conversationID != "" {
		convArg = d.conversationID
	}
	subBy, chanPrin, chanG, err := resolveStepOriginActorTx(ctx, tx, d.workspaceID, d.originInputID, d.actor)
	if err != nil {
		return out, err
	}
	title := fmt.Sprintf("[%s] %s #%d", spec.Archetype, nodeTitle, attempt)
	if _, err = tx.ExecContext(ctx, `INSERT INTO manager_sessions(
 id,workspace_id,agent_id,conversation_id,task_id,created_by,channel_created_by,mode,title,configuration,session_role,step_run_id,last_input_seq)
 VALUES($1,$2,$3,$4,$5,$6,$7,'task',$8,$9,'swarm_worker',$10,1)`,
		sessionID, d.workspaceID, d.agentID, convArg, d.taskID, subBy, chanPrin, title, cfgBytes, runID); err != nil {
		return out, err
	}

	// Bind sandbox attachment (ephemeral or persistent + git_worktree / dir_lock).
	sandboxID, attachmentID, err := s.bindStepSandboxTx(ctx, tx, d, sessionID, spec)
	if err != nil {
		return out, err
	}

	// Persist step lease record after session exists (satisfies FK).
	if leaseID != nil {
		if err = s.persistStepLeaseRowTx(ctx, tx, *leaseID, d, runID, sessionID, spec, cfg.Capabilities); err != nil {
			return out, err
		}
	}

	// Enqueue initial worker input.
	inputID := service.NewID()
	if _, err = tx.ExecContext(ctx, `INSERT INTO manager_inputs(
 id,workspace_id,session_id,seq,text,submitted_by,admission_epoch,channel_principal_id,channel_generation,
 status,delivery_mode,source_kind,report_enabled,trigger_agent_loop,focus_task_id)
 VALUES($1,$2,$3,1,$4,$5,$6,$7,$8,'queued','queue','system',false,true,$9)`,
		inputID, d.workspaceID, sessionID, spec.Instructions, subBy, d.admissionEpoch, chanPrin, chanG, d.taskID); err != nil {
		return out, err
	}
	if _, err = tx.ExecContext(ctx, `UPDATE manager_sessions SET initial_input_id=$2 WHERE id=$1`, sessionID, inputID); err != nil {
		return out, err
	}
	if _, err = tx.ExecContext(ctx, `UPDATE manager_task_plan_nodes SET status='running',node_kind=CASE WHEN node_kind='planned_wave' THEN 'swarm_agent' ELSE node_kind END WHERE plan_version_id=$1 AND node_key=$2`, d.planVersionID, spec.NodeKey); err != nil {
		return out, err
	}
	err = tx.QueryRowContext(ctx, `INSERT INTO manager_task_step_runs(
 id,workspace_id,task_id,edition,plan_version,node_key,attempt,session_role,worker_archetype,agent_id,session_id,sandbox_id,sandbox_attachment_id,capability_lease_id,batch_id,status)
 VALUES($1,$2,$3,$4,$5,$6,$7,'swarm_worker',$8,$9,$10,$11,$12,$13,$14,'running')
 RETURNING started_at`,
		runID, d.workspaceID, d.taskID, d.edition, d.planVersion, spec.NodeKey, attempt, spec.Archetype, d.agentID, sessionID, sandboxID, attachmentID, leaseID, d.batchID).Scan(&out.StartedAt)
	if err != nil {
		return out, err
	}
	if _, err = tx.ExecContext(ctx, `SELECT pg_notify('kiko_runtime_input_v1', $1)`, sessionID); err != nil {
		return out, err
	}
	out.ID, out.WorkspaceID, out.TaskID, out.Edition, out.PlanVersion = runID, d.workspaceID, d.taskID, d.edition, d.planVersion
	out.NodeKey, out.Attempt, out.SessionRole, out.WorkerArchetype = spec.NodeKey, attempt, service.SessionRoleSwarmWorker, spec.Archetype
	out.AgentID, out.AgentName, out.Status = d.agentID, d.agentName, "running"
	out.SessionID, out.SandboxID, out.SandboxAttachmentID, out.CapabilityLeaseID = &sessionID, sandboxID, attachmentID, leaseID
	bID := d.batchID
	out.BatchID = &bID
	out.OutputArtifacts = []string{}
	out.ReviewComments = []service.ReviewIssue{}
	return out, nil
}

func (s *Store) bindStepSandboxTx(ctx context.Context, tx *sql.Tx, d swarmDispatchCtx, sessionID string, spec service.DispatchStepSpec) (*string, *string, error) {
	if spec.SandboxBinding == nil {
		return nil, nil, nil
	}
	b := spec.SandboxBinding
	accessMode := environment.AccessReadWrite
	if spec.BuiltinProfile == service.BuiltinProfileRONoBash {
		accessMode = environment.AccessReadOnly
	}
	var sandboxID string
	if b.Mode == environment.LifecycleEphemeral {
		sandboxID = service.NewID()
		var tplID any
		if b.TemplateID != "" {
			tplID = b.TemplateID
		}
		var createdBy any
		if d.actor != "" {
			createdBy = d.actor
		}
		if _, err := tx.ExecContext(ctx, `INSERT INTO manager_conversation_sandboxes(
 id,workspace_id,pool_managed,name,lifecycle_kind,repo_kind,template_id,keep_alive,state,lifecycle,created_by)
 VALUES($1,$2,true,$3,'ephemeral','plain',$4,false,'stopped','active',$5)`,
			sandboxID, d.workspaceID, "step-"+spec.NodeKey+"-"+sessionID[:8], tplID, createdBy); err != nil {
			return nil, nil, err
		}
	} else {
		sandboxID = b.SandboxID
		if sandboxID == "" && d.conversationID != "" {
			if err := tx.QueryRowContext(ctx, `SELECT id FROM manager_conversation_sandboxes WHERE workspace_id=$1 AND conversation_id=$2`, d.workspaceID, d.conversationID).Scan(&sandboxID); err != nil && !errors.Is(err, sql.ErrNoRows) {
				return nil, nil, err
			}
		}
		if sandboxID == "" {
			return nil, nil, service.Fail("sandbox_required", 400, "持久沙箱模式请提供有效的 sandbox_id")
		}
	}
	attIn := service.SandboxAttachmentCreate{
		SessionID:       sessionID,
		AccessMode:      accessMode,
		IsolationMode:   b.IsolationMode,
		WorktreeRelPath: b.WorktreeRelPath,
		WorktreeBranch:  b.WorktreeBranch,
		WriteScopes:     b.WriteScopes,
	}
	if attIn.IsolationMode == "" {
		attIn.IsolationMode = environment.IsolationShared
	}
	if attIn.IsolationMode == environment.IsolationGitWorktree {
		if attIn.WorktreeRelPath == "" {
			attIn.WorktreeRelPath = environment.WorktreeRootSubdir + "/step-" + spec.NodeKey + "-" + sessionID[:8]
		}
		if attIn.WorktreeBranch == "" {
			attIn.WorktreeBranch = "kiko/step-" + spec.NodeKey + "-" + sessionID[:8]
		}
	}
	if attIn.WriteScopes == nil {
		attIn.WriteScopes = []string{}
	}
	// Lock sandbox & verify worktree/dir_lock conflicts.
	var sbLifecycle, repoKind string
	err := tx.QueryRowContext(ctx, `SELECT `+sandboxLifecycle+`,b.repo_kind
 FROM manager_conversation_sandboxes b
 LEFT JOIN manager_conversations c ON c.id=b.conversation_id
 LEFT JOIN manager_sessions owner ON owner.id=b.session_id
 LEFT JOIN manager_task_spaces p ON p.id=owner.task_space_id
 WHERE b.workspace_id=$1 AND b.id=$2 FOR UPDATE OF b`, d.workspaceID, sandboxID).Scan(&sbLifecycle, &repoKind)
	if err != nil {
		return nil, nil, visibleError(err)
	}
	if sbLifecycle != "active" {
		return nil, nil, service.Fail("sandbox_archived", 409, "目标沙箱已归档或已销毁")
	}
	if attIn.IsolationMode == environment.IsolationGitWorktree && repoKind != environment.RepoGit {
		return nil, nil, service.Fail("sandbox_git_required", 409, "Git Worktree 隔离要求持久沙箱仓库类型为 git")
	}
	if err = checkSandboxAttachmentConflicts(ctx, tx, sandboxID, attIn); err != nil {
		return nil, nil, err
	}
	attID := service.NewID()
	scopesJSON, err := json.Marshal(attIn.WriteScopes)
	if err != nil {
		return nil, nil, err
	}
	if _, err = tx.ExecContext(ctx, `INSERT INTO manager_sandbox_attachments(
 id,workspace_id,sandbox_id,session_id,agent_id,access_mode,isolation_mode,worktree_rel_path,worktree_branch,write_scopes)
 VALUES($1,$2,$3,$4,$5,$6,$7,$8,$9,ARRAY(SELECT jsonb_array_elements_text($10::jsonb)))`,
		attID, d.workspaceID, sandboxID, sessionID, d.agentID, attIn.AccessMode, attIn.IsolationMode, attIn.WorktreeRelPath, attIn.WorktreeBranch, scopesJSON); err != nil {
		return nil, nil, err
	}
	return &sandboxID, &attID, nil
}

func (s *Store) SubmitStepOutput(ctx context.Context, w, sessionID string, in service.StepSubmitOutputInput) (service.TaskStepRun, error) {
	return s.completeStepRun(ctx, w, sessionID, "passed", in.Summary, in.Artifacts, in.GitBranch, in.GitCommit, "", "")
}

func (s *Store) ReportStepBlocker(ctx context.Context, w, sessionID string, in service.StepReportBlockerInput) (service.TaskStepRun, error) {
	return s.completeStepRun(ctx, w, sessionID, "blocked", "", nil, "", "", in.BlockerCode, in.Detail)
}

func (s *Store) completeStepRun(ctx context.Context, w, sessionID, status, summary string, artifacts []string, gitBranch, gitCommit, blockerCode, blockerDetail string) (service.TaskStepRun, error) {
	var out service.TaskStepRun
	tx, err := s.DB.BeginTx(ctx, nil)
	if err != nil {
		return out, err
	}
	defer func() { _ = tx.Rollback() }() //nolint:errcheck // Commit owns success.
	if artifacts == nil {
		artifacts = []string{}
	}
	artJSON, err := json.Marshal(artifacts)
	if err != nil {
		return out, err
	}
	err = tx.QueryRowContext(ctx, `UPDATE manager_task_step_runs SET
 status=$3,output_summary=$4,output_artifacts=$5,git_branch=$6,git_commit=$7,
 blocker_code=$8,blocker_detail=$9,finished_at=now()
 WHERE workspace_id=$1 AND session_id=$2 AND status='running'
 RETURNING id,workspace_id,task_id,edition,plan_version,node_key,attempt,session_role,worker_archetype,agent_id,
 session_id,sandbox_id,sandbox_attachment_id,capability_lease_id,batch_id,status,output_summary,git_branch,git_commit,
 blocker_code,blocker_detail,started_at,finished_at`,
		w, sessionID, status, summary, artJSON, gitBranch, gitCommit, blockerCode, blockerDetail).
		Scan(&out.ID, &out.WorkspaceID, &out.TaskID, &out.Edition, &out.PlanVersion, &out.NodeKey, &out.Attempt,
			&out.SessionRole, &out.WorkerArchetype, &out.AgentID, &out.SessionID, &out.SandboxID, &out.SandboxAttachmentID,
			&out.CapabilityLeaseID, &out.BatchID, &out.Status, &out.OutputSummary, &out.GitBranch, &out.GitCommit,
			&out.BlockerCode, &out.BlockerDetail, &out.StartedAt, &out.FinishedAt)
	if err != nil {
		return out, visibleError(err)
	}
	out.OutputArtifacts = artifacts
	out.ReviewComments = []service.ReviewIssue{}
	// Update node status in the current plan version.
	if _, err = tx.ExecContext(ctx, `UPDATE manager_task_plan_nodes n SET status=$3
 FROM manager_task_plan_versions v
 WHERE v.id=n.plan_version_id AND v.task_id=$1 AND v.edition=$2 AND v.plan_version=$4 AND n.node_key=$5`,
		out.TaskID, out.Edition, status, out.PlanVersion, out.NodeKey); err != nil {
		return out, err
	}

	// Release sandbox attachment (auto-destroying ephemeral sandboxes) & revoke step capability lease.
	if err = releaseStepResourcesTx(ctx, tx, w, out.SandboxID, out.SandboxAttachmentID, out.CapabilityLeaseID); err != nil {
		return out, err
	}
	// Fan-in batching: on 'passed', wait if parallel siblings in the same batch are still running.
	shouldWake := status != "passed"
	if !shouldWake && out.BatchID != nil && *out.BatchID != "" {
		var runningSiblings int
		if err = tx.QueryRowContext(ctx, `SELECT count(*) FROM manager_task_step_runs WHERE batch_id=$1 AND status='running'`, *out.BatchID).Scan(&runningSiblings); err != nil {
			return out, err
		}
		shouldWake = runningSiblings == 0
	} else if !shouldWake {
		shouldWake = true
	}
	if shouldWake {
		items, collectErr := collectWakeBatchItemsTx(ctx, tx, out)
		if collectErr != nil {
			return out, collectErr
		}
		kind := "step_batch_completed"
		if status == "blocked" {
			kind = "step_blocked"
		}
		if _, wakeErr := enqueueOrchestratorWakeTx(ctx, tx, w, out.TaskID, out.BatchID, service.OrchestratorWakePayload{
			Kind:        kind,
			PlanVersion: out.PlanVersion,
			Steps:       items,
		}); wakeErr != nil {
			return out, wakeErr
		}
	}
	if err = cardVersion(ctx, tx, cardBinding{ID: out.TaskID}); err != nil {
		return out, err
	}
	return out, tx.Commit()
}

func releaseStepResourcesTx(ctx context.Context, tx *sql.Tx, w string, sandboxID, attachmentID, leaseID *string) error {
	if attachmentID != nil && *attachmentID != "" {
		if _, err := tx.ExecContext(ctx, `UPDATE manager_sandbox_attachments SET state='released',released_at=COALESCE(released_at,now()) WHERE workspace_id=$1 AND id=$2`, w, *attachmentID); err != nil {
			return err
		}
		if sandboxID != nil && *sandboxID != "" {
			var poolManaged bool
			var lifecycleKind, state string
			if err := tx.QueryRowContext(ctx, `SELECT pool_managed,lifecycle_kind,state FROM manager_conversation_sandboxes WHERE workspace_id=$1 AND id=$2 FOR UPDATE`, w, *sandboxID).Scan(&poolManaged, &lifecycleKind, &state); err == nil && poolManaged && lifecycleKind == environment.LifecycleEphemeral {
				var remaining int
				if tx.QueryRowContext(ctx, `SELECT count(*) FROM manager_sandbox_attachments WHERE sandbox_id=$1 AND state='active'`, *sandboxID).Scan(&remaining) == nil && remaining == 0 {
					nextLifecycle := "archived"
					if state == "stopped" {
						nextLifecycle = "destroyed"
					}
					if _, err := tx.ExecContext(ctx, `UPDATE manager_conversation_sandboxes SET lifecycle=$2,destroyed_at=CASE WHEN $2='destroyed' THEN COALESCE(destroyed_at,now()) ELSE destroyed_at END WHERE id=$1 AND lifecycle='active'`, *sandboxID, nextLifecycle); err != nil {
						return err
					}
				}
			}
		}
	}
	if leaseID != nil && *leaseID != "" {
		if _, err := tx.ExecContext(ctx, `UPDATE manager_step_capability_leases SET state='revoked',revoked_at=COALESCE(revoked_at,now()) WHERE workspace_id=$1 AND id=$2 AND state='active'`, w, *leaseID); err != nil {
			return err
		}
	}
	return nil
}

func collectWakeBatchItemsTx(ctx context.Context, tx *sql.Tx, current service.TaskStepRun) ([]service.OrchestratorWakeStepItem, error) {
	if current.BatchID == nil || *current.BatchID == "" || current.Status == "blocked" {
		return []service.OrchestratorWakeStepItem{{
			StepRunID:     current.ID,
			NodeKey:       current.NodeKey,
			Attempt:       current.Attempt,
			SessionRole:   current.SessionRole,
			Status:        current.Status,
			OutputSummary: current.OutputSummary,
			Artifacts:     current.OutputArtifacts,
			GitBranch:     current.GitBranch,
			GitCommit:     current.GitCommit,
			BlockerCode:   current.BlockerCode,
			BlockerDetail: current.BlockerDetail,
		}}, nil
	}
	rows, err := tx.QueryContext(ctx, `SELECT id,node_key,attempt,session_role,status,output_summary,output_artifacts,git_branch,git_commit,blocker_code,blocker_detail
 FROM manager_task_step_runs WHERE batch_id=$1 ORDER BY started_at,id`, *current.BatchID)
	if err != nil {
		return nil, err
	}
	defer func() { _ = rows.Close() }() //nolint:errcheck // Explicit close checked below.
	out := []service.OrchestratorWakeStepItem{}
	for rows.Next() {
		var item service.OrchestratorWakeStepItem
		var rawArt []byte
		if err = rows.Scan(&item.StepRunID, &item.NodeKey, &item.Attempt, &item.SessionRole, &item.Status, &item.OutputSummary, &rawArt, &item.GitBranch, &item.GitCommit, &item.BlockerCode, &item.BlockerDetail); err != nil {
			return nil, errors.Join(err, rows.Close())
		}
		if item.Artifacts, err = unmarshalStringSlice(rawArt); err != nil {
			return nil, errors.Join(err, rows.Close())
		}
		out = append(out, item)
	}
	return out, errors.Join(rows.Err(), rows.Close())
}
