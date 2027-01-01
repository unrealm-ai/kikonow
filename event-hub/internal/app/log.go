package app

import (
	"context"
	"errors"
	"log/slog"
	"os"

	"github.com/jackc/pgx/v5/pgconn"
	"github.com/pressly/goose/v3"
	"github.com/unrealm-ai/kikonow/event-hub/database/postgres"
	"github.com/unrealm-ai/kikonow/event-hub/internal/channel"
	"github.com/unrealm-ai/kikonow/event-hub/internal/election"
)

func NewLogger() *slog.Logger {
	return slog.New(slog.NewJSONHandler(os.Stderr, &slog.HandlerOptions{ReplaceAttr: func(_ []string, a slog.Attr) slog.Attr {
		if a.Key == slog.TimeKey {
			a.Value = slog.TimeValue(a.Value.Time().UTC())
		}
		return a
	}})).With("service", "event-hub")
}

// ErrorAttrs intentionally excludes error messages: drivers and migration errors
// can contain credentials, SQL statements or data values.
func ErrorAttrs(err error) []any {
	code := "operation_failed"
	if errors.Is(err, context.Canceled) {
		code = "canceled"
	}
	if errors.Is(err, context.DeadlineExceeded) {
		code = "timeout"
	}
	if errors.Is(err, election.ErrLost) {
		code = "leader_session_lost"
	}
	if errors.Is(err, ErrShutdownTimeout) {
		code = "shutdown_timeout"
	}
	preparation, preparationOK := errors.AsType[*goose.PreparationError](err)
	if preparationOK {
		code = "migration_parse_failed"
	}
	history, historyOK := errors.AsType[*postgres.HistoryError](err)
	if historyOK {
		code = "migration_history_missing"
	}
	backendCode, status := channel.BackendFailureAttrs(err)
	attrs := []any{"error_code", code}
	if reason := election.RetryReason(err); reason != "" {
		attrs = append(attrs, "leader_loss_reason", reason)
	}
	if failure, ok := errors.AsType[*channel.WorkerFailure](err); ok {
		attrs = append(attrs, "worker", failure.Worker, "operation", failure.Operation)
	}
	if backendCode != "" {
		attrs = append(attrs, "backend_error_code", backendCode)
	}
	if status != 0 {
		attrs = append(attrs, "backend_http_status", status)
	}
	if history != nil {
		attrs = append(attrs, "migration_version", history.Version)
	}
	if preparation != nil {
		attrs = append(attrs, "migration_version", preparation.Version)
	}
	if pg, ok := errors.AsType[*pgconn.PgError](err); ok {
		attrs = append(attrs, "sqlstate", pg.Code)
	}
	if partial, ok := errors.AsType[*goose.PartialError](err); ok && partial.Failed != nil {
		attrs = append(attrs, "migration_version", partial.Failed.Source.Version)
	}
	return attrs
}
