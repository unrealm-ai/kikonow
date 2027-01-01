package repository

import (
	"context"
	"errors"
	"fmt"
	"testing"
	"testing/synctest"
	"time"

	"github.com/jackc/pgx/v5/pgconn"
)

func TestRetrySessionTransactionClassification(t *testing.T) {
	for _, code := range []string{"40P01", "40001", "23505", "08006"} {
		t.Run(code, func(t *testing.T) {
			synctest.Test(t, func(t *testing.T) {
				start := time.Now()
				calls := 0
				failure := &pgconn.PgError{Code: code}
				err := new(Store).retrySessionTransaction(t.Context(), func() error { calls++; return fmt.Errorf("wrapped: %w", failure) })
				want := 1
				var delay time.Duration
				if code == "40P01" {
					want = 3
					delay = 30 * time.Millisecond
				}
				if elapsed := time.Since(start); elapsed != delay {
					t.Fatalf("retry delay=%v want %v", elapsed, delay)
				}
				if calls != want || !errors.Is(err, failure) {
					t.Fatalf("calls=%d err=%v", calls, err)
				}
			})
		})
	}
	synctest.Test(t, func(t *testing.T) {
		calls := 0
		err := new(Store).retrySessionTransaction(t.Context(), func() error {
			calls++
			if calls == 1 {
				return &pgconn.PgError{Code: "40P01"}
			}
			return nil
		})
		if err != nil || calls != 2 {
			t.Fatalf("calls=%d err=%v", calls, err)
		}
	})
}
func TestRetrySessionTransactionCancellation(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		ctx, cancel := context.WithTimeout(t.Context(), 5*time.Millisecond)
		defer cancel()
		start := time.Now()
		calls := 0
		err := new(Store).retrySessionTransaction(ctx, func() error { calls++; return &pgconn.PgError{Code: "40P01"} })
		if !errors.Is(err, context.DeadlineExceeded) || calls != 1 || time.Since(start) != 5*time.Millisecond {
			t.Fatalf("calls=%d elapsed=%s err=%v", calls, time.Since(start), err)
		}
	})
	synctest.Test(t, func(t *testing.T) {
		ctx, cancel := context.WithCancel(t.Context())
		calls := 0
		done := make(chan error, 1)
		go func() {
			done <- new(Store).retrySessionTransaction(ctx, func() error { calls++; return &pgconn.PgError{Code: "40P01"} })
		}()
		synctest.Wait()
		cancel()
		if err := <-done; !errors.Is(err, context.Canceled) || calls != 1 {
			t.Fatalf("calls=%d err=%v", calls, err)
		}
	})
}

func TestRetrySessionResultOnlyPublishesCommittedValue(t *testing.T) {
	store := new(Store)
	synctest.Test(t, func(t *testing.T) {
		attempts := 0
		result, err := store.retrySessionResult(t.Context(), func() ([]int, error) {
			attempts++
			if attempts == 1 {
				return []int{1}, &pgconn.PgError{Code: "40P01"}
			}
			return []int{2}, nil
		})
		if err != nil || attempts != 2 || len(result) != 1 || result[0] != 2 {
			t.Fatalf("result=%v attempts=%d err=%v", result, attempts, err)
		}
		failure := errors.New("commit failed")
		result, err = store.retrySessionResult(t.Context(), func() ([]int, error) { return []int{3}, failure })
		if result != nil || !errors.Is(err, failure) {
			t.Fatalf("result=%v err=%v", result, err)
		}
	})
}
