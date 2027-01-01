package repository

import (
	"context"
	"database/sql"
	"errors"
	"fmt"

	"github.com/unrealm-ai/kikonow/backend/internal/manager/service"
)

type WatchdogSummary struct {
	TimedOutSteps         int
	RemindedConfirmations int
	TimedOutConfirmations int
	DueTasks              int
}

// RunProactiveWatchdogPass scans for stalled Swarm/Reviewer step runs, pending
// human confirmations requiring reminder or escalation, and overdue task card
// deadlines, waking the owning AI employee via bounded Orchestrator Wake.
func (s *Store) RunProactiveWatchdogPass(ctx context.Context) (WatchdogSummary, error) {
	var summary WatchdogSummary
	var allErr error
	n, err := s.patrolTimedOutSteps(ctx)
	summary.TimedOutSteps = n
	allErr = errors.Join(allErr, err)

	reminded, expired, err := s.patrolHumanConfirmations(ctx)
	summary.RemindedConfirmations = reminded
	summary.TimedOutConfirmations = expired
	allErr = errors.Join(allErr, err)

	due, err := s.patrolDueTasks(ctx)
	summary.DueTasks = due
	allErr = errors.Join(allErr, err)

	return summary, allErr
}

func (s *Store) patrolTimedOutSteps(ctx context.Context) (int, error) {
	rows, err := s.DB.QueryContext(ctx, `SELECT id,workspace_id,task_id,plan_version,node_key,attempt,session_role,timeout_seconds
 FROM manager_task_step_runs
 WHERE status='running' AND watchdog_notified_at IS NULL
 AND now() >= started_at + make_interval(secs => timeout_seconds)
 ORDER BY started_at ASC LIMIT 20`)
	if err != nil {
		return 0, err
	}
	defer func() { _ = rows.Close() }() //nolint:errcheck // Explicit close checked below.
	type candidate struct {
		id, workspaceID, taskID, nodeKey, role string
		planVersion, attempt, timeoutSecs      int
	}
	var list []candidate
	for rows.Next() {
		var c candidate
		if err = rows.Scan(&c.id, &c.workspaceID, &c.taskID, &c.planVersion, &c.nodeKey, &c.attempt, &c.role, &c.timeoutSecs); err != nil {
			return 0, errors.Join(err, rows.Close())
		}
		list = append(list, c)
	}
	if err = errors.Join(rows.Err(), rows.Close()); err != nil {
		return 0, err
	}
	notified := 0
	for _, c := range list {
		tx, txErr := s.DB.BeginTx(ctx, nil)
		if txErr != nil {
			return notified, txErr
		}
		var locked string
		scanErr := tx.QueryRowContext(ctx, `SELECT id FROM manager_task_step_runs
 WHERE id=$1 AND status='running' AND watchdog_notified_at IS NULL FOR UPDATE SKIP LOCKED`, c.id).Scan(&locked)
		if errors.Is(scanErr, sql.ErrNoRows) {
			_ = tx.Rollback() //nolint:errcheck // Claimed by another worker.
			continue
		}
		if scanErr != nil {
			_ = tx.Rollback() //nolint:errcheck // Return original scan error.
			return notified, scanErr
		}
		if _, err = tx.ExecContext(ctx, `UPDATE manager_task_step_runs SET watchdog_notified_at=now() WHERE id=$1`, c.id); err != nil {
			_ = tx.Rollback() //nolint:errcheck // Return update error.
			return notified, err
		}
		if _, err = enqueueOrchestratorWakeTx(ctx, tx, c.workspaceID, c.taskID, nil, service.OrchestratorWakePayload{
			Kind:        "step_timeout",
			PlanVersion: c.planVersion,
			Steps: []service.OrchestratorWakeStepItem{{
				StepRunID:     c.id,
				NodeKey:       c.nodeKey,
				Attempt:       c.attempt,
				SessionRole:   c.role,
				Status:        "running",
				BlockerCode:   "step_timeout",
				BlockerDetail: fmt.Sprintf("步骤运行已超过 %d 秒仍未提交成果，请检查状态、重试或上报人类", c.timeoutSecs),
			}},
		}); err != nil {
			_ = tx.Rollback() //nolint:errcheck // Return wake error.
			return notified, err
		}
		if err = tx.Commit(); err != nil {
			return notified, err
		}
		notified++
	}
	return notified, nil
}

func (s *Store) patrolHumanConfirmations(ctx context.Context) (reminded, expired int, retErr error) {
	rows, err := s.DB.QueryContext(ctx, `SELECT r.id,r.workspace_id,r.card_task_id,r.escalation_candidate_id,
 (r.expires_at IS NOT NULL AND now() >= r.expires_at) AS is_expired
 FROM manager_human_requests r
 WHERE r.state='pending' AND r.card_task_id IS NOT NULL
 AND (
   (r.expires_at IS NOT NULL AND now() >= r.expires_at AND (r.last_reminded_at IS NULL OR r.last_reminded_at < r.expires_at))
   OR (r.reminder_interval_seconds IS NOT NULL AND (r.expires_at IS NULL OR now() < r.expires_at)
       AND now() >= COALESCE(r.last_reminded_at, r.created_at) + make_interval(secs => r.reminder_interval_seconds))
 )
 ORDER BY r.created_at ASC LIMIT 20`)
	if err != nil {
		return 0, 0, err
	}
	defer func() { _ = rows.Close() }() //nolint:errcheck // Explicit close checked below.
	type candidate struct {
		id, workspaceID, taskID, escalation string
		isExpired                           bool
	}
	var list []candidate
	for rows.Next() {
		var c candidate
		if err = rows.Scan(&c.id, &c.workspaceID, &c.taskID, &c.escalation, &c.isExpired); err != nil {
			return 0, 0, errors.Join(err, rows.Close())
		}
		list = append(list, c)
	}
	if err = errors.Join(rows.Err(), rows.Close()); err != nil {
		return 0, 0, err
	}
	for _, c := range list {
		tx, txErr := s.DB.BeginTx(ctx, nil)
		if txErr != nil {
			return reminded, expired, txErr
		}
		var locked string
		scanErr := tx.QueryRowContext(ctx, `SELECT id FROM manager_human_requests WHERE id=$1 AND state='pending' FOR UPDATE SKIP LOCKED`, c.id).Scan(&locked)
		if errors.Is(scanErr, sql.ErrNoRows) {
			_ = tx.Rollback() //nolint:errcheck // Already updated or claimed.
			continue
		}
		if scanErr != nil {
			_ = tx.Rollback() //nolint:errcheck // Return original scan error.
			return reminded, expired, scanErr
		}
		if _, err = tx.ExecContext(ctx, `UPDATE manager_human_requests SET last_reminded_at=now(),reminder_count=reminder_count+1 WHERE id=$1`, c.id); err != nil {
			_ = tx.Rollback() //nolint:errcheck // Return update error.
			return reminded, expired, err
		}
		var latestVer int
		if err = tx.QueryRowContext(ctx, `SELECT COALESCE(MAX(plan_version),0) FROM manager_task_plan_versions WHERE task_id=$1`, c.taskID).Scan(&latestVer); err != nil {
			_ = tx.Rollback() //nolint:errcheck // Return query error.
			return reminded, expired, err
		}
		kind := "human_confirmation_reminder"
		reason := "人工确认等待时间较长，请跟进催办"
		if c.isExpired {
			kind = "human_confirmation_timeout"
			reason = "人工确认已超时，请决定是否升级改派或汇报阻塞"
		}
		if c.escalation != "" {
			reason += "（候选升级人：" + c.escalation + "）"
		}
		if _, err = enqueueOrchestratorWakeTx(ctx, tx, c.workspaceID, c.taskID, nil, service.OrchestratorWakePayload{
			Kind:        kind,
			PlanVersion: latestVer,
			HumanReason: reason,
		}); err != nil {
			_ = tx.Rollback() //nolint:errcheck // Return wake error.
			return reminded, expired, err
		}
		if err = tx.Commit(); err != nil {
			return reminded, expired, err
		}
		if c.isExpired {
			expired++
		} else {
			reminded++
		}
	}
	return reminded, expired, nil
}

func (s *Store) patrolDueTasks(ctx context.Context) (int, error) {
	rows, err := s.DB.QueryContext(ctx, `SELECT k.id,k.workspace_id
 FROM manager_tasks k
 LEFT JOIN manager_task_card_editions ed ON ed.task_id=k.id AND ed.edition=k.card_edition
 WHERE k.due_at IS NOT NULL AND k.due_notified_at IS NULL AND now() >= k.due_at
 AND COALESCE(ed.state,'working') NOT IN ('delivered','stopped')
 ORDER BY k.due_at ASC LIMIT 20`)
	if err != nil {
		return 0, err
	}
	defer func() { _ = rows.Close() }() //nolint:errcheck // Explicit close checked below.
	type candidate struct{ taskID, workspaceID string }
	var list []candidate
	for rows.Next() {
		var c candidate
		if err = rows.Scan(&c.taskID, &c.workspaceID); err != nil {
			return 0, errors.Join(err, rows.Close())
		}
		list = append(list, c)
	}
	if err = errors.Join(rows.Err(), rows.Close()); err != nil {
		return 0, err
	}
	notified := 0
	for _, c := range list {
		tx, txErr := s.DB.BeginTx(ctx, nil)
		if txErr != nil {
			return notified, txErr
		}
		var locked string
		scanErr := tx.QueryRowContext(ctx, `SELECT id FROM manager_tasks WHERE id=$1 AND due_notified_at IS NULL FOR UPDATE SKIP LOCKED`, c.taskID).Scan(&locked)
		if errors.Is(scanErr, sql.ErrNoRows) {
			_ = tx.Rollback() //nolint:errcheck // Claimed concurrently.
			continue
		}
		if scanErr != nil {
			_ = tx.Rollback() //nolint:errcheck // Return original scan error.
			return notified, scanErr
		}
		if _, err = tx.ExecContext(ctx, `UPDATE manager_tasks SET due_notified_at=now() WHERE id=$1`, c.taskID); err != nil {
			_ = tx.Rollback() //nolint:errcheck // Return update error.
			return notified, err
		}
		var latestVer int
		if err = tx.QueryRowContext(ctx, `SELECT COALESCE(MAX(plan_version),0) FROM manager_task_plan_versions WHERE task_id=$1`, c.taskID).Scan(&latestVer); err != nil {
			_ = tx.Rollback() //nolint:errcheck // Return query error.
			return notified, err
		}
		if _, err = enqueueOrchestratorWakeTx(ctx, tx, c.workspaceID, c.taskID, nil, service.OrchestratorWakePayload{
			Kind:        "task_due",
			PlanVersion: latestVer,
			HumanReason: "任务卡已到达截止时间，请核查当前进度并主动推进或向人类同步风险",
		}); err != nil {
			_ = tx.Rollback() //nolint:errcheck // Return wake error.
			return notified, err
		}
		if err = tx.Commit(); err != nil {
			return notified, err
		}
		notified++
	}
	return notified, nil
}
