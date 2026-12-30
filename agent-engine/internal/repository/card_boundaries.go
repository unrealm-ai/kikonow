package repository

import (
	"context"
	"database/sql"
)

// AdvanceCardBoundaries is called by the current Session worker after Runner
// confirms there are no unconfined local effects outstanding. The original
// prompt already ended and closed its tool window before its Turn committed.
func (s *Store) AdvanceCardBoundaries(ctx context.Context, w Work) error {
	return s.transaction(ctx, w, func(tx *sql.Tx) error {
		var changed int
		err := tx.QueryRowContext(ctx, `
WITH candidates AS (
 SELECT h.id,h.task_id,h.edition,h.source_turn_id AS turn_id,h.source_stop_revision AS stop_revision,false AS confirmation
 FROM manager_task_card_handoffs h WHERE h.source_session_id=$1 AND h.state='preparing' AND h.fenced_at IS NOT NULL
 UNION ALL
 SELECT r.id,r.card_task_id,r.card_edition,r.turn_id,r.stop_revision,true
 FROM manager_human_requests r WHERE r.session_id=$1 AND r.state='preparing' AND r.card_task_id IS NOT NULL
 AND r.card_gate_released_at IS NULL AND r.fenced_at IS NOT NULL
), resolved AS (
 SELECT b.id,b.confirmation,s.stop_revision<>b.stop_revision AS cancelled
 FROM candidates b JOIN manager_sessions s ON s.id=$1
 JOIN manager_turns origin ON origin.id=b.turn_id AND origin.session_id=s.id
 WHERE s.active_turn_id IS NULL AND s.lifecycle='active' AND s.stop_revision=s.applied_stop_revision
 AND (s.stop_revision<>b.stop_revision OR (
   origin.status='interrupted' AND origin.finished_at IS NOT NULL
   AND origin.error->>'code'=CASE WHEN b.confirmation THEN 'awaiting_confirmation' ELSE 'awaiting_work_commit' END
   AND (NOT origin.has_unknown_tool_results OR (
     EXISTS(SELECT FROM manager_capability_calls c WHERE c.turn_id=origin.id)
     AND NOT EXISTS(SELECT FROM manager_session_events e WHERE e.session_id=s.id
       AND e.event->>'turn_id'=origin.id::text AND e.event->>'type'='agent.tool_result' AND e.event->>'status'='unknown')))
   AND NOT EXISTS(SELECT FROM manager_capability_calls c JOIN manager_turns t ON t.id=c.turn_id
     WHERE c.session_id=s.id AND t.turn_no<=origin.turn_no AND c.status IN ('authorized','unknown'))
   AND NOT EXISTS(
     SELECT FROM platform_video_generations g JOIN manager_inputs i ON i.id=g.input_id
     JOIN manager_turns t ON t.id=i.turn_id
     WHERE g.session_id=s.id AND t.turn_no<=origin.turn_no AND NOT g.notified
     AND (g.card_task_id IS NULL OR g.card_task_id=b.task_id AND g.card_edition=b.edition))
 ))
), handed AS (
 UPDATE manager_task_card_handoffs h SET state=CASE WHEN b.cancelled THEN 'cancelled' ELSE 'safe' END
 FROM resolved b WHERE NOT b.confirmation AND h.id=b.id AND h.state='preparing'
 RETURNING h.id
), confirmed AS (
 UPDATE manager_human_requests r SET state=CASE WHEN b.cancelled THEN 'cancelled' ELSE 'pending' END
 FROM resolved b, manager_sessions s WHERE b.confirmation AND r.id=b.id AND r.state='preparing'
 AND r.card_gate_released_at IS NULL AND s.id=r.session_id
 AND (b.cancelled OR manager_task_card_confirmation_current(r,s))
 RETURNING r.id
)
SELECT (SELECT count(*) FROM handed)+(SELECT count(*) FROM confirmed)`, w.SessionID).Scan(&changed)
		if err != nil || changed == 0 {
			return err
		}
		return snapshot(ctx, tx, w)
	})
}
