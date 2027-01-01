package repository

import (
	"context"
	"errors"
	"time"

	"github.com/jackc/pgx/v5/pgconn"
)

// Only a PostgreSQL-declared deadlock is known to have aborted the transaction.
// Never retry connection failures or an ambiguous commit result.
// Return only committed results. Each attempt owns its result, even if commit fails.
func (s *Store) retrySessionResult[T any](ctx context.Context, attempt func() (T, error)) (T, error) {
	var zero T
	for n := 0; ; n++ {
		if err := ctx.Err(); err != nil {
			return zero, err
		}
		result, err := attempt()
		if err == nil {
			return result, nil
		}
		if pg, ok := errors.AsType[*pgconn.PgError](err); n == 2 || !ok || pg.Code != "40P01" {
			return zero, err
		}
		timer := time.NewTimer(time.Duration(n+1) * 10 * time.Millisecond)
		select {
		case <-ctx.Done():
			timer.Stop()
			return zero, ctx.Err()
		case <-timer.C:
		}
	}
}

func (s *Store) retrySessionTransaction(ctx context.Context, attempt func() error) error {
	_, err := s.retrySessionResult(ctx, func() (struct{}, error) { return struct{}{}, attempt() })
	return err
}
