package repository

import (
	"context"
	"database/sql"
	"encoding/json"

	"github.com/unrealm-ai/kikonow/backend/internal/manager/service"
)

// TaskDetailEvents uses the same event records as Web. The SQL target comes
// only from the grant, never from browser-supplied Session or Turn IDs, and
// requires an authenticated workspace member authorized to view the task.
func (s *Store) TaskDetailEvents(ctx context.Context, grant service.TaskDetailGrant, actor string, filter service.EventFilter) ([]json.RawMessage, int64, error) {
	tx, err := s.DB.BeginTx(ctx, &sql.TxOptions{ReadOnly: true, Isolation: sql.LevelRepeatableRead})
	if err != nil {
		return nil, 0, err
	}
	defer func() { _ = tx.Rollback() }() //nolint:errcheck // Preserve the read failure.
	g, err := s.readTaskDetailGrant(ctx, tx, grant.ID, false)
	if err != nil {
		return nil, 0, err
	}
	allowed, err := taskDetailActorAllowed(ctx, tx, g, actor)
	if err != nil {
		return nil, 0, err
	}
	if !allowed {
		return nil, 0, service.Fail("task_detail_access_denied", 403, "当前账号无权查看此任务的执行过程与产物")
	}
	filter.Turn = ""
	filter.SharedDetail = true
	items, high, err := readSessionEvents(ctx, tx, g.WorkspaceID, g.SessionID, filter)
	if err != nil {
		return nil, 0, err
	}
	if err = tx.Commit(); err != nil {
		return nil, 0, err
	}
	return items, high, nil
}
