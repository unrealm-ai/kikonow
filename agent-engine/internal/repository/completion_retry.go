package repository

import (
	"context"
	"errors"
	"time"

	"github.com/jackc/pgx/v5/pgconn"
)

// Only an explicit PostgreSQL deadlock proves that this attempt rolled back.
// Never retry a connection error or other ambiguous COMMIT result.
func retryTurnCompletion(ctx context.Context, complete func() error) error {
	for n := 0; ; n++ {
		if err := ctx.Err(); err != nil {
			return err
		}
		err := complete()
		if pg, ok := errors.AsType[*pgconn.PgError](err); err == nil || n == 2 || !ok || pg.Code != "40P01" {
			return err
		}
		timer := time.NewTimer(time.Duration(n+1) * 10 * time.Millisecond)
		select {
		case <-ctx.Done():
			timer.Stop()
			return ctx.Err()
		case <-timer.C:
		}
	}
}
