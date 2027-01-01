package repository

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"strconv"
	"time"

	"github.com/unrealm-ai/kikonow/backend/internal/manager/service"
	"github.com/unrealm-ai/kikonow/contracts/prompts"
)

func loadPlanNodesAndEdges(ctx context.Context, tx *sql.Tx, versionID string) ([]service.TaskPlanNode, []service.TaskPlanEdge, error) {
	nRows, err := tx.QueryContext(ctx, `SELECT n.id,n.node_key,n.title,n.node_kind,n.worker_archetype,n.target_employee_id,COALESCE(a.name,''),n.status,n.sandbox_policy,n.capability_lease_spec,n.ordinal
 FROM manager_task_plan_nodes n LEFT JOIN platform_agents a ON a.id=n.target_employee_id
 WHERE n.plan_version_id=$1 ORDER BY n.ordinal,n.node_key`, versionID)
	if err != nil {
		return nil, nil, err
	}
	defer func() { _ = nRows.Close() }() //nolint:errcheck // Explicit close checked below.
	nodes := []service.TaskPlanNode{}
	for nRows.Next() {
		var n service.TaskPlanNode
		if err = nRows.Scan(&n.ID, &n.NodeKey, &n.Title, &n.NodeKind, &n.WorkerArchetype, &n.TargetEmployeeID, &n.TargetEmployeeName, &n.Status, &n.SandboxPolicy, &n.CapabilityLeaseSpec, &n.Ordinal); err != nil {
			return nil, nil, errors.Join(err, nRows.Close())
		}
		nodes = append(nodes, n)
	}
	if err = errors.Join(nRows.Err(), nRows.Close()); err != nil {
		return nil, nil, err
	}

	eRows, err := tx.QueryContext(ctx, `SELECT from_node_key,to_node_key,edge_kind
 FROM manager_task_plan_edges WHERE plan_version_id=$1 ORDER BY edge_kind,from_node_key,to_node_key`, versionID)
	if err != nil {
		return nil, nil, err
	}
	defer func() { _ = eRows.Close() }() //nolint:errcheck // Explicit close checked below.
	edges := []service.TaskPlanEdge{}
	for eRows.Next() {
		var e service.TaskPlanEdge
		if err = eRows.Scan(&e.FromNodeKey, &e.ToNodeKey, &e.EdgeKind); err != nil {
			return nil, nil, errors.Join(err, eRows.Close())
		}
		edges = append(edges, e)
	}
	return nodes, edges, errors.Join(eRows.Err(), eRows.Close())
}

func loadTaskStepRuns(ctx context.Context, tx *sql.Tx, w, taskID string, edition int) ([]service.TaskStepRun, error) {
	rows, err := tx.QueryContext(ctx, `SELECT r.id,r.workspace_id,r.task_id,r.edition,r.plan_version,r.node_key,r.attempt,
 r.session_role,r.worker_archetype,r.agent_id,COALESCE(a.name,''),r.session_id,r.sandbox_id,r.sandbox_attachment_id,
 r.capability_lease_id,r.batch_id,r.status,r.output_summary,r.output_artifacts,r.git_branch,r.git_commit,
 r.blocker_code,r.blocker_detail,r.review_verdict,r.review_comments,r.human_request_id,r.started_at,r.finished_at
 FROM manager_task_step_runs r LEFT JOIN platform_agents a ON a.id=r.agent_id
 WHERE r.workspace_id=$1 AND r.task_id=$2 AND r.edition=$3
 ORDER BY r.started_at DESC,r.attempt DESC,r.id DESC LIMIT 200`, w, taskID, edition)
	if err != nil {
		return nil, err
	}
	defer func() { _ = rows.Close() }() //nolint:errcheck // Explicit close checked below.
	out := []service.TaskStepRun{}
	for rows.Next() {
		var r service.TaskStepRun
		var rawArtifacts, rawComments []byte
		if err = rows.Scan(&r.ID, &r.WorkspaceID, &r.TaskID, &r.Edition, &r.PlanVersion, &r.NodeKey, &r.Attempt,
			&r.SessionRole, &r.WorkerArchetype, &r.AgentID, &r.AgentName, &r.SessionID, &r.SandboxID, &r.SandboxAttachmentID,
			&r.CapabilityLeaseID, &r.BatchID, &r.Status, &r.OutputSummary, &rawArtifacts, &r.GitBranch, &r.GitCommit,
			&r.BlockerCode, &r.BlockerDetail, &r.ReviewVerdict, &rawComments, &r.HumanRequestID, &r.StartedAt, &r.FinishedAt); err != nil {
			return nil, errors.Join(err, rows.Close())
		}
		if r.OutputArtifacts, err = unmarshalStringSlice(rawArtifacts); err != nil {
			return nil, errors.Join(err, rows.Close())
		}
		r.ReviewComments = []service.ReviewIssue{}
		if len(rawComments) > 0 {
			if err = json.Unmarshal(rawComments, &r.ReviewComments); err != nil {
				return nil, errors.Join(err, rows.Close())
			}
		}
		out = append(out, r)
	}
	return out, errors.Join(rows.Err(), rows.Close())
}

func (s *Store) GetTaskPlan(ctx context.Context, w, actor, taskID string) (service.TaskPlanDetail, error) {
	var out service.TaskPlanDetail
	tx, err := s.DB.BeginTx(ctx, &sql.TxOptions{ReadOnly: true})
	if err != nil {
		return out, err
	}
	defer func() { _ = tx.Rollback() }() //nolint:errcheck // Read-only transaction.
	if err = checkWorkspaceRole(ctx, tx, w, actor, false, false); err != nil {
		return out, err
	}
	err = tx.QueryRowContext(ctx, `SELECT id,card_edition,auto_wake_count,auto_wake_budget
 FROM manager_tasks WHERE workspace_id=$1 AND id=$2`, w, taskID).
		Scan(&out.TaskID, &out.Edition, &out.AutoWakeCount, &out.AutoWakeBudget)
	if err != nil {
		return out, visibleError(err)
	}
	rows, err := tx.QueryContext(ctx, `SELECT id,task_id,edition,plan_version,parent_version,change_reason,summary,created_by_turn_id,created_at
 FROM manager_task_plan_versions WHERE workspace_id=$1 AND task_id=$2 AND edition=$3
 ORDER BY plan_version ASC`, w, taskID, out.Edition)
	if err != nil {
		return out, err
	}
	defer func() { _ = rows.Close() }() //nolint:errcheck // Explicit close checked below.
	versions := []service.TaskPlanVersion{}
	for rows.Next() {
		var v service.TaskPlanVersion
		if err = rows.Scan(&v.ID, &v.TaskID, &v.Edition, &v.PlanVersion, &v.ParentVersion, &v.ChangeReason, &v.Summary, &v.CreatedByTurnID, &v.CreatedAt); err != nil {
			return out, errors.Join(err, rows.Close())
		}
		versions = append(versions, v)
	}
	if err = errors.Join(rows.Err(), rows.Close()); err != nil {
		return out, err
	}
	for i := range versions {
		versions[i].Nodes, versions[i].Edges, err = loadPlanNodesAndEdges(ctx, tx, versions[i].ID)
		if err != nil {
			return out, err
		}
		if i > 0 {
			versions[i].Diff = service.ComputePlanDiff(versions[i-1], versions[i])
		}
	}
	out.Versions = versions
	if len(versions) > 0 {
		latest := versions[len(versions)-1]
		out.CurrentVersion = &latest
	}
	out.StepRuns, err = loadTaskStepRuns(ctx, tx, w, taskID, out.Edition)
	return out, err
}

func mapDAGStatusToLegacyStep(status string) string {
	switch status {
	case "running", "waiting_human":
		return "in_progress"
	case "passed":
		return "done"
	case "skipped", "canceled":
		return "skipped"
	default:
		return "pending"
	}
}

func (s *Store) SaveTaskPlan(ctx context.Context, w, actor, taskID string, in service.SaveTaskPlanInput) (service.TaskPlanVersion, error) {
	var out service.TaskPlanVersion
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
	var edition int
	err = tx.QueryRowContext(ctx, `SELECT card_edition FROM manager_tasks WHERE workspace_id=$1 AND id=$2 FOR UPDATE`, w, taskID).Scan(&edition)
	if err != nil {
		return out, visibleError(err)
	}
	var currentVersion int
	err = tx.QueryRowContext(ctx, `SELECT COALESCE(MAX(plan_version),0) FROM manager_task_plan_versions WHERE task_id=$1 AND edition=$2`, taskID, edition).Scan(&currentVersion)
	if err != nil {
		return out, err
	}
	if in.BasePlanVersion != currentVersion {
		return out, service.Fail("plan_version_conflict", 409, "任务计划已被更新，请基于最新 plan_version 重新提交")
	}
	nextVersion := currentVersion + 1
	versionID := service.NewID()
	snap, err := json.Marshal(map[string]any{"nodes": in.Nodes, "edges": in.Edges, "summary": in.Summary, "change_reason": in.ChangeReason})
	if err != nil {
		return out, err
	}
	var parent *int
	if currentVersion > 0 {
		parent = &currentVersion
	}
	var turnID any
	if service.ValidID(in.CreatedByTurnID) {
		turnID = in.CreatedByTurnID
	}
	var createdAt time.Time
	err = tx.QueryRowContext(ctx, `INSERT INTO manager_task_plan_versions(id,workspace_id,task_id,edition,plan_version,parent_version,change_reason,summary,created_by_turn_id,snapshot)
 VALUES($1,$2,$3,$4,$5,$6,$7,$8,$9,$10) RETURNING created_at`,
		versionID, w, taskID, edition, nextVersion, parent, in.ChangeReason, in.Summary, turnID, snap).Scan(&createdAt)
	if err != nil {
		return out, err
	}
	for i := range in.Nodes {
		n := &in.Nodes[i]
		n.ID = service.NewID()
		sbPolicy := n.SandboxPolicy
		if len(sbPolicy) == 0 {
			sbPolicy = json.RawMessage(`{}`)
		}
		leaseSpec := n.CapabilityLeaseSpec
		if len(leaseSpec) == 0 {
			leaseSpec = json.RawMessage(`{}`)
		}
		var targetEmp any
		if n.TargetEmployeeID != nil && *n.TargetEmployeeID != "" {
			targetEmp = *n.TargetEmployeeID
		}
		if _, err = tx.ExecContext(ctx, `INSERT INTO manager_task_plan_nodes(id,plan_version_id,node_key,title,node_kind,worker_archetype,target_employee_id,status,sandbox_policy,capability_lease_spec,ordinal)
 VALUES($1,$2,$3,$4,$5,$6,$7,$8,$9,$10,$11)`,
			n.ID, versionID, n.NodeKey, n.Title, n.NodeKind, n.WorkerArchetype, targetEmp, n.Status, sbPolicy, leaseSpec, n.Ordinal); err != nil {
			return out, err
		}
	}
	for _, e := range in.Edges {
		if _, err = tx.ExecContext(ctx, `INSERT INTO manager_task_plan_edges(plan_version_id,from_node_key,to_node_key,edge_kind)
 VALUES($1,$2,$3,$4) ON CONFLICT DO NOTHING`, versionID, e.FromNodeKey, e.ToNodeKey, e.EdgeKind); err != nil {
			return out, err
		}
	}
	// Keep legacy manager_task_card_editions.progress synchronized for existing TaskCard views.
	legacySteps := make([]service.ProgressStep, 0, min(len(in.Nodes), 12))
	for i := 0; i < len(in.Nodes) && i < 12; i++ {
		label := in.Nodes[i].Title
		if len([]rune(label)) > 80 {
			label = string([]rune(label)[:80])
		}
		legacySteps = append(legacySteps, service.ProgressStep{
			ID:     in.Nodes[i].NodeKey,
			Label:  label,
			Status: mapDAGStatusToLegacyStep(in.Nodes[i].Status),
		})
	}
	legacySummary := in.Summary
	if len([]rune(legacySummary)) > 200 {
		legacySummary = string([]rune(legacySummary)[:200])
	}
	legacyProg, err := json.Marshal(map[string]any{
		"plan_version": strconv.Itoa(nextVersion),
		"summary":      legacySummary,
		"steps":        legacySteps,
		"occurred_at":  createdAt.UTC().Format(time.RFC3339),
	})
	if err != nil {
		return out, err
	}
	if _, err = tx.ExecContext(ctx, `UPDATE manager_task_card_editions SET progress=COALESCE(progress,'{}'::jsonb)||$3::jsonb
 WHERE task_id=$1 AND edition=$2`, taskID, edition, legacyProg); err != nil {
		return out, err
	}
	if err = cardVersion(ctx, tx, cardBinding{ID: taskID}); err != nil {
		return out, err
	}
	out = service.TaskPlanVersion{
		ID:            versionID,
		TaskID:        taskID,
		Edition:       edition,
		PlanVersion:   nextVersion,
		ParentVersion: parent,
		ChangeReason:  in.ChangeReason,
		Summary:       in.Summary,
		CreatedAt:     createdAt,
		Nodes:         in.Nodes,
		Edges:         in.Edges,
	}
	if out.Edges == nil {
		out.Edges = []service.TaskPlanEdge{}
	}
	return out, tx.Commit()
}

// enqueueOrchestratorWakeTx wakes the AI employee's source chat session in
// bounded Orchestrator Wake mode (with single-card focus, stop fence, auto-wake
// hop budget circuit breaker, and silent-by-default channel delivery).
func enqueueOrchestratorWakeTx(ctx context.Context, tx *sql.Tx, w, taskID string, batchID *string, payload service.OrchestratorWakePayload) (string, error) {
	var chatSessionID, originInputID, cardState string
	var submittedBy, channelPrincipal sql.NullString
	var channelGen sql.NullInt64
	var admissionEpoch int64
	var wakeCount, wakeBudget int
	err := tx.QueryRowContext(ctx, `SELECT COALESCE(k.source_chat_session_id::text,''),COALESCE(k.source_chat_input_id::text,''),
 COALESCE(ed.state,'working'),k.auto_wake_count,k.auto_wake_budget,
 orig.submitted_by,orig.channel_principal_id,orig.channel_generation,COALESCE(orig.admission_epoch,a.admission_epoch)
 FROM manager_tasks k
 JOIN platform_agents a ON a.id=k.agent_id
 LEFT JOIN manager_task_card_editions ed ON ed.task_id=k.id AND ed.edition=k.card_edition
 LEFT JOIN manager_inputs orig ON orig.id=k.source_chat_input_id
 WHERE k.workspace_id=$1 AND k.id=$2 FOR UPDATE OF k`, w, taskID).
		Scan(&chatSessionID, &originInputID, &cardState, &wakeCount, &wakeBudget, &submittedBy, &channelPrincipal, &channelGen, &admissionEpoch)
	if err != nil || chatSessionID == "" || originInputID == "" {
		return "", err
	}
	if cardState == "stopped" || cardState == "delivered" {
		return "", nil
	}
	// Check stop fence & active lifecycle on target chat session.
	var seq int64
	var active bool
	err = tx.QueryRowContext(ctx, `UPDATE manager_sessions SET last_input_seq=last_input_seq+1
 WHERE id=$1 AND workspace_id=$2 AND lifecycle='active' AND stop_revision=applied_stop_revision
 RETURNING last_input_seq, true`, chatSessionID, w).Scan(&seq, &active)
	if errors.Is(err, sql.ErrNoRows) {
		return "", nil
	}
	if err != nil || !active {
		return "", err
	}
	nextCount := wakeCount + 1
	budgetExhausted := nextCount > wakeBudget
	if _, err = tx.ExecContext(ctx, `UPDATE manager_tasks SET auto_wake_count=$2 WHERE id=$1`, taskID, nextCount); err != nil {
		return "", err
	}
	payload.TaskID = taskID
	payload.AutoWakeCount = nextCount
	payload.AutoWakeBudget = wakeBudget
	payload.BudgetExhausted = budgetExhausted
	rawJSON, err := json.Marshal(payload)
	if err != nil {
		return "", err
	}
	body := prompts.Fill("input/orchestrator-wake", map[string]string{"wake_json": string(rawJSON)})
	inputID := service.NewID()
	silent := !budgetExhausted
	var subBy, chanPrin, chanG, bID any
	if submittedBy.Valid {
		subBy = submittedBy.String
	}
	if channelPrincipal.Valid {
		chanPrin = channelPrincipal.String
		chanG = channelGen.Int64
	}
	if batchID != nil && *batchID != "" {
		bID = *batchID
	}
	_, err = tx.ExecContext(ctx, `INSERT INTO manager_inputs(
 id,workspace_id,session_id,seq,text,submitted_by,admission_epoch,channel_principal_id,channel_generation,
 status,delivery_mode,source_kind,report_enabled,trigger_agent_loop,focus_task_id,channel_silent,orchestrator_wake_batch_id)
 VALUES($1,$2,$3,$4,$5,$6,$7,$8,$9,'queued','queue','orchestrator_wake',false,true,$10,$11,$12)`,
		inputID, w, chatSessionID, seq, body, subBy, admissionEpoch, chanPrin, chanG, taskID, silent, bID)
	if err != nil {
		return "", err
	}
	if _, err = tx.ExecContext(ctx, `SELECT pg_notify('kiko_runtime_input_v1', $1)`, chatSessionID); err != nil {
		return "", err
	}
	return inputID, nil
}

// ResolvePlanMCPScope verifies an active runtime session & turn for Plan DAG,
// Swarm Worker, or Reviewer MCP calls and extracts orchestrator guardrails.
func (s *Store) ResolvePlanMCPScope(ctx context.Context, scope service.WorkScope) (service.PlanMCPScope, error) {
	var out service.PlanMCPScope
	err := s.DB.QueryRowContext(ctx, `SELECT s.workspace_id,s.agent_id,COALESCE(i.submitted_by::text,i.channel_principal_id::text,''),
 s.id,s.session_role,t.id,i.id,
 (s.mode='chat' AND i.source_kind='orchestrator_wake' AND i.focus_task_id IS NOT NULL),
 COALESCE(i.focus_task_id::text,''),
 (i.source_kind='task_report' OR `+cardOrchestratorWakeBudgetExhausted+`)
 FROM manager_sessions s
 JOIN manager_turns t ON t.id=s.active_turn_id
 JOIN manager_inputs i ON i.id=t.input_id
 WHERE s.id=$1 AND s.engine_id=$2 AND s.assignment_id=$3 AND s.generation=$4
 AND s.lifecycle='active' AND t.status='running' AND s.stop_revision=s.applied_stop_revision`,
		scope.Identity.SessionID, scope.Identity.EngineID, scope.Identity.AssignmentID, scope.Identity.Generation).
		Scan(&out.WorkspaceID, &out.AgentID, &out.ActorID, &out.SessionID, &out.SessionRole, &out.TurnID, &out.InputID,
			&out.OrchestratorWake, &out.FocusTaskID, &out.ReportOnly)
	if err != nil {
		return out, visibleError(err)
	}
	return out, nil
}
