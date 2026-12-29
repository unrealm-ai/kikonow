package repository

import (
	"context"
	"database/sql"
	"errors"
	"time"

	"github.com/unrealm-ai/kikonow/backend/internal/manager/service"
)

// Only the public event snapshot and the bounded result enter the destination
// chat. In particular do not send the Hook body or its execution credentials.
type triggerReportSource struct {
	Kind        string     `json:"kind"`
	Name        string     `json:"name"`
	OccurredAt  *time.Time `json:"occurred_at,omitempty"`
	DisplayTime string     `json:"display_time,omitempty"`
	Event       string     `json:"event,omitempty"`
}

func (s *Store) advanceTriggerReports(ctx context.Context) error {
	// Do not let a long running chat consume a worker slot on every sweep.
	return s.processTriggerNotices(ctx, `status='reporting' AND (context_input_id IS NULL OR EXISTS(
 SELECT FROM manager_inputs i LEFT JOIN manager_turns t ON t.id=i.turn_id WHERE i.id=context_input_id
 AND (i.status IN ('rejected','canceled') OR t.status IN ('completed','failed','canceled','interrupted'))))`, s.advanceTriggerReport)
}

func (s *Store) advanceTriggerReport(ctx context.Context, id string) error {
	tx, err := s.DB.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer func() { _ = tx.Rollback() }() //nolint:errcheck // Commit owns success.
	var target service.Target
	var input *string
	err = tx.QueryRowContext(ctx, `SELECT c.workspace_id,c.id,n.context_input_id FROM manager_trigger_notifications n
 JOIN manager_conversations c ON c.id=n.conversation_id WHERE n.id=$1 AND n.status='reporting' FOR UPDATE OF n SKIP LOCKED`, id).Scan(&target.Workspace, &target.Conversation, &input)
	if errors.Is(err, sql.ErrNoRows) {
		return nil
	}
	if err != nil {
		return err
	}
	allowed, err := noticeAllowed(ctx, tx, id)
	if err != nil {
		return err
	}
	switch {
	case !allowed:
		err = cancelTriggerReport(ctx, tx, id, "access_revoked")
	case input == nil:
		err = s.admitTriggerReport(ctx, tx, id, target)
	default:
		err = finishTriggerReport(ctx, tx, id, *input)
	}
	if err != nil {
		return err
	}
	return tx.Commit()
}

func cancelTriggerReport(ctx context.Context, tx *sql.Tx, id, reason string) error {
	_, err := tx.ExecContext(ctx, `UPDATE manager_trigger_notifications SET status='cancelled',error_code=$2,context_status='suppressed',updated_at=now() WHERE id=$1`, id, reason)
	return err
}

func (s *Store) admitTriggerReport(ctx context.Context, tx *sql.Tx, id string, target service.Target) error {
	chat, missing, locked, err := lockNotificationChatSession(ctx, tx, target.Conversation, true)
	if err != nil {
		return err
	}
	if missing {
		return cancelTriggerReport(ctx, tx, id, "target_archived")
	}
	if !locked {
		return nil
	}
	target.Session = chat
	t := &sessionTx{ctx: ctx, tx: tx, store: s, target: target}
	if err = t.refresh(); err != nil {
		return err
	}
	if t.state.TriggerQueueFull() || t.state.StopRevision != t.state.AppliedStopRevision {
		return nil
	}

	src := reportSource{workspace: target.Workspace, target: chat}
	var result service.TaskResult
	if err = loadTriggerReport(ctx, tx, id, &src, &result); err != nil {
		return err
	}
	if err = loadReportCard(ctx, tx, &src); err != nil {
		return err
	}
	// Only the bounded, redacted result is exposed to the admitted group.
	src.cardResult = redactNoticeText(src.cardResult)
	out := service.TaskReport{ID: service.NewID()}
	_, err = tx.ExecContext(ctx, `INSERT INTO manager_task_reports(id,workspace_id,source_input_id,source_turn_id,target_session_id,status)
 VALUES($1,$2,$3,$4,$5,'received')`, out.ID, src.workspace, src.input, nullID(result.TurnID), chat)
	if err != nil {
		return err
	}
	if err = queueTaskReport(ctx, t, src, result, &out, &id); err != nil {
		return err
	}
	_, err = tx.ExecContext(ctx, `UPDATE manager_trigger_notifications SET context_input_id=$2,context_status='admitted',updated_at=now() WHERE id=$1`, id, out.TargetInputID)
	return err
}

// Only the finished report turn may release this group's outbox entry. Web
// and IM use the same stored reply for sending and subsequent card queries.
func finishTriggerReport(ctx context.Context, tx *sql.Tx, id, input string) error {
	var provider, status, text string
	var live bool
	err := tx.QueryRowContext(ctx, `SELECT n.target->>'provider',COALESCE(t.status,i.status),COALESCE(t.result_summary,''),manager_runtime_input_actor_allowed(i.id)
 FROM manager_inputs i JOIN manager_trigger_notifications n ON n.id=i.notification_id
 LEFT JOIN manager_turns t ON t.id=i.turn_id AND t.input_id=i.id
 WHERE i.id=$2 AND n.id=$1 AND i.source_kind='task_report'`, id, input).Scan(&provider, &status, &text, &live)
	if err != nil {
		return err
	}
	if !live || status == "rejected" || status == "canceled" {
		return cancelTriggerReport(ctx, tx, id, "report_unavailable")
	}
	body, format := taskReplyContent(provider, status, redactNoticeText(text))
	_, err = tx.ExecContext(ctx, `UPDATE manager_trigger_notifications SET status='pending',text=$2,content_format=$3,updated_at=now() WHERE id=$1`, id, body, format)
	return err
}
