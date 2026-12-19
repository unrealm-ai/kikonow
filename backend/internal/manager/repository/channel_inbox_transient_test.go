package repository

import (
	"context"
	"errors"
	"fmt"
	"testing"

	"github.com/jackc/pgx/v5/pgconn"
)

func TestIsTransientInboxError(t *testing.T) {
	for _, err := range []error{
		context.DeadlineExceeded,
		fmt.Errorf("submit timed out: %w", context.DeadlineExceeded),
		&pgconn.PgError{Code: "55P03"},
		&pgconn.PgError{Code: "40P01"},
		&pgconn.PgError{Code: "40001"},
		&pgconn.PgError{Code: "57014"},
	} {
		if !isTransientInboxError(err) {
			t.Fatalf("expected transient inbox error for %v", err)
		}
	}
	for _, err := range []error{
		nil,
		errors.New("permanent failure"),
		&pgconn.PgError{Code: "23505"},
		&pgconn.PgError{Code: "22P02"},
	} {
		if isTransientInboxError(err) {
			t.Fatalf("unexpected transient inbox classification for %v", err)
		}
	}
}
