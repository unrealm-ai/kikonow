package repository

import (
	"context"
	"database/sql"
	"errors"
)

func (s *Store) IsCardHandoff(ctx context.Context, id string) (bool, error) {
	var card bool
	err := s.DB.QueryRowContext(ctx, `SELECT EXISTS(SELECT FROM manager_task_card_handoffs WHERE id=$1)`, id).Scan(&card)
	return card, err
}

func (s *Store) WorkBoundaryToFence(ctx context.Context, w Work, turn string) (string, error) {
	var id string
	err := s.DB.QueryRowContext(ctx, `SELECT h.id FROM manager_task_card_handoffs h JOIN manager_sessions s ON s.id=h.source_session_id
 WHERE h.source_session_id=$1 AND h.source_turn_id=$2 AND h.state='preparing' AND h.fenced_at IS NULL
 AND h.source_stop_revision=s.stop_revision AND s.engine_id=$3 AND s.assignment_id=$4 AND s.generation=$5 AND s.active_turn_id=h.source_turn_id`, w.SessionID, turn, s.EngineID, w.AssignmentID, w.Generation).Scan(&id)
	if errors.Is(err, sql.ErrNoRows) {
		return "", nil
	}
	return id, err
}

func (s *Store) FenceWorkBoundary(ctx context.Context, w Work, turn, id string) error {
	return s.transaction(ctx, w, func(tx *sql.Tx) error {
		var fenced string
		err := tx.QueryRowContext(ctx, `UPDATE manager_task_card_handoffs h SET fenced_at=now() FROM manager_sessions s
 WHERE h.id=$1 AND h.source_session_id=$2 AND h.source_turn_id=$3 AND s.id=h.source_session_id AND s.active_turn_id=h.source_turn_id
 AND h.state='preparing' AND h.source_stop_revision=s.stop_revision AND s.stop_revision=s.applied_stop_revision RETURNING h.id`, id, w.SessionID, turn).Scan(&fenced)
		if errors.Is(err, sql.ErrNoRows) {
			return ErrStale
		}
		return err
	})
}

func settleWorkBoundary(ctx context.Context, tx *sql.Tx, w Work, turn, status, code string) error {
	state := "blocked"
	if status == "canceled" {
		state = "cancelled"
	}
	if code == "awaiting_work_commit" {
		state = "safe"
	}
	// A card boundary retires the turn without adding session-wide required actions.
	_, err := tx.ExecContext(ctx, `UPDATE manager_task_card_handoffs h SET state=CASE WHEN $3='safe' AND (
 h.fenced_at IS NULL OR NOT EXISTS(SELECT FROM manager_sessions s WHERE s.id=$1 AND s.background_process_count=0 AND s.block_reason IS NULL)
 OR EXISTS(SELECT FROM manager_capability_calls c WHERE c.turn_id=h.source_turn_id AND c.status IN ('authorized','unknown')))
 THEN 'blocked' ELSE $3 END WHERE h.source_session_id=$1 AND h.source_turn_id=$2 AND h.state='preparing'`, w.SessionID, turn, state)
	return err
}
