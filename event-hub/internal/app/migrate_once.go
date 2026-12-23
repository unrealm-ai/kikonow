package app

import (
	"context"
	"database/sql"
	"errors"
	"io/fs"
	"log/slog"

	"github.com/unrealm-ai/kikoteam/event-hub/database/postgres"
	"github.com/unrealm-ai/kikoteam/event-hub/internal/election"
)

// MigrateOnce applies the embedded migrations under the same elected lock as
// the regular Hub, without starting channel recovery or requiring Backend.
func MigrateOnce(ctx context.Context, cfg Config, files fs.FS, logger *slog.Logger) (retErr error) {
	if err := cfg.Validate(); err != nil {
		return err
	}
	if files == nil {
		return errors.New("migration filesystem is required")
	}
	if _, err := postgres.ValidateFiles(files); err != nil {
		return err
	}
	// Bound election as well as migration when an old Hub has not stopped.
	deadline, cancel := context.WithTimeout(ctx, cfg.MigrationTimeout)
	defer cancel()
	session, err := election.Acquire(deadline, cfg.Election, func(string) {})
	if err != nil {
		return err
	}
	defer func() {
		closeCtx, stop := context.WithTimeout(context.WithoutCancel(ctx), cfg.ShutdownTimeout)
		defer stop()
		retErr = errors.Join(retErr, session.Close(closeCtx))
	}()
	return session.Do(deadline, cfg.MigrationTimeout, func(op context.Context, conn *sql.Conn) error {
		return postgres.Migrate(op, conn, files, logger)
	})
}
