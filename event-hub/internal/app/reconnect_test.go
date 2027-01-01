package app

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"io"
	"log/slog"
	"net"
	"net/http"
	"sync/atomic"
	"testing"
	"testing/fstest"
	"time"

	"github.com/unrealm-ai/kikonow/event-hub/internal/election"
	"github.com/unrealm-ai/kikonow/event-hub/internal/testpg"
)

type reconnectWork struct {
	started    chan *election.Session
	stopping   chan struct{}
	finish     <-chan struct{}
	cleanupErr error
}

func (*reconnectWork) Recover(context.Context, *election.Session) error { return nil }
func (w *reconnectWork) Run(ctx context.Context, s *election.Session) error {
	w.started <- s
	<-ctx.Done()
	close(w.stopping)
	if w.finish != nil {
		<-w.finish
	}
	return w.cleanupErr
}

func newReconnectWork(finish <-chan struct{}, cleanupErr error) *reconnectWork {
	return &reconnectWork{started: make(chan *election.Session, 1), stopping: make(chan struct{}), finish: finish, cleanupErr: cleanupErr}
}

func terminateLeader(t *testing.T, ctx context.Context, db *sql.DB, session *election.Session) {
	t.Helper()
	var terminated bool
	if err := db.QueryRowContext(ctx, "SELECT pg_terminate_backend($1)", session.PID()).Scan(&terminated); err != nil || !terminated {
		t.Fatalf("terminate leader: terminated=%v err=%v", terminated, err)
	}
}

func TestReconnectJoinsOldWorkBeforeNewTermAndMigratesOnce(t *testing.T) {
	dsn, db := testpg.New(t)
	ctx, cancel := context.WithTimeout(t.Context(), 10*time.Second)
	defer cancel()
	finish := make(chan struct{}, 1)
	defer func() {
		select {
		case finish <- struct{}{}:
		default:
		}
	}()
	created := make(chan *reconnectWork, 3)
	var calls atomic.Int32
	factory := func(*slog.Logger) (Work, error) {
		var wait <-chan struct{}
		if calls.Add(1) == 1 {
			wait = finish
		}
		w := newReconnectWork(wait, nil)
		created <- w
		return w, nil
	}
	files := fstest.MapFS{"000001_init.sql": {Data: []byte("-- +goose Up\nCREATE TABLE migrated (id integer);\nINSERT INTO migrated VALUES (42);")}}
	done := make(chan error, 1)
	go func() { done <- Run(ctx, config(dsn), files, factory, testLogger()) }()
	old := receiveHubTestValue(t, ctx, created, done)
	oldSession := receiveHubTestValue(t, ctx, old.started, done)
	terminateLeader(t, ctx, db, oldSession)
	receiveHubTestValue(t, ctx, old.stopping, done)
	select {
	case <-created:
		t.Fatal("created replacement before old worker cleanup")
	case err := <-done:
		t.Fatalf("exited during cleanup: %v", err)
	case <-time.After(100 * time.Millisecond):
	}
	finish <- struct{}{}
	fresh := receiveHubTestValue(t, ctx, created, done)
	newSession := receiveHubTestValue(t, ctx, fresh.started, done)
	if oldSession.PID() == newSession.PID() || old == fresh || calls.Load() != 2 {
		t.Fatal("old work/session was reused")
	}
	var oldPresent, held bool
	if err := db.QueryRowContext(ctx, `SELECT EXISTS (SELECT FROM pg_stat_activity WHERE pid=$1), EXISTS (SELECT FROM pg_locks WHERE pid=$2 AND locktype='advisory' AND granted)`, oldSession.PID(), newSession.PID()).Scan(&oldPresent, &held); err != nil || oldPresent || !held {
		t.Fatalf("session ownership: old=%v new held=%v err=%v", oldPresent, held, err)
	}
	var count int
	if err := db.QueryRowContext(ctx, "SELECT count(*) FROM migrated").Scan(&count); err != nil || count != 1 {
		t.Fatalf("migration replayed: count=%d err=%v", count, err)
	}
	cancel()
	if err := <-done; err != nil {
		t.Fatal(err)
	}
}

func TestReconnectNeverStartsAnotherTermAfterCleanupFailure(t *testing.T) {
	for _, mode := range []string{"timeout", "error"} {
		t.Run(mode, func(t *testing.T) {
			dsn, db := testpg.New(t)
			ctx, cancel := context.WithTimeout(t.Context(), 10*time.Second)
			defer cancel()
			finish := make(chan struct{})
			var cleanupErr error
			var wait <-chan struct{}
			if mode == "timeout" {
				wait = finish
			} else {
				cleanupErr = errors.New("old connection cleanup failed")
			}
			var calls atomic.Int32
			w := newReconnectWork(wait, cleanupErr)
			cfg := config(dsn)
			cfg.ShutdownTimeout = 200 * time.Millisecond
			done := make(chan error, 1)
			go func() {
				done <- Run(ctx, cfg, fstest.MapFS{}, func(*slog.Logger) (Work, error) { calls.Add(1); return w, nil }, testLogger())
			}()
			session := receiveHubTestValue(t, ctx, w.started, done)
			t.Cleanup(func() {
				close(finish)
				cleanup, stop := context.WithTimeout(context.Background(), 3*time.Second)
				defer stop()
				_ = session.Close(cleanup)
			})
			terminateLeader(t, ctx, db, session)
			err := receiveHubTestValue(t, ctx, done, nil)
			if calls.Load() != 1 || mode == "timeout" && !errors.Is(err, ErrShutdownTimeout) || mode == "error" && !errors.Is(err, cleanupErr) {
				t.Fatalf("mode=%s term count=%d err=%v", mode, calls.Load(), err)
			}
		})
	}
}

func TestReconnectYieldsToStandbyAndDoesNotStartSecondLeader(t *testing.T) {
	dsn, db := testpg.New(t)
	ctx, cancel := context.WithTimeout(t.Context(), 10*time.Second)
	defer cancel()
	leaderCfg := config(dsn)
	leaderCfg.Election.RetryInterval = 500 * time.Millisecond
	old := newReconnectWork(nil, nil)
	fresh := newReconnectWork(nil, nil)
	var calls atomic.Int32
	leaderDone := make(chan error, 1)
	go func() {
		leaderDone <- Run(ctx, leaderCfg, fstest.MapFS{}, func(*slog.Logger) (Work, error) {
			if calls.Add(1) == 1 {
				return old, nil
			}
			return fresh, nil
		}, testLogger())
	}()
	session := receiveHubTestValue(t, ctx, old.started, leaderDone)
	standbyCtx, stopStandby := context.WithCancel(ctx)
	defer stopStandby()
	standby := newReconnectWork(nil, nil)
	standbyDone := make(chan error, 1)
	go func() {
		standbyDone <- Run(standbyCtx, config(dsn), fstest.MapFS{}, func(*slog.Logger) (Work, error) { return standby, nil }, testLogger())
	}()
	// While the old session is held, the standby cannot start any worker.
	select {
	case <-standby.started:
		t.Fatal("second active leader")
	case <-time.After(100 * time.Millisecond):
	}
	terminateLeader(t, ctx, db, session)
	second := receiveHubTestValue(t, ctx, standby.started, standbyDone)
	if second.PID() == session.PID() {
		t.Fatal("standby retained old session")
	}
	select {
	case <-fresh.started:
		t.Fatal("reconnecting Hub ignored standby's held lock")
	case err := <-leaderDone:
		t.Fatalf("old Hub did not stay alive: %v", err)
	case <-time.After(time.Second):
	}
	stopStandby()
	if err := <-standbyDone; err != nil {
		t.Fatal(err)
	}
	third := receiveHubTestValue(t, ctx, fresh.started, leaderDone)
	if third.PID() == second.PID() {
		t.Fatal("reconnected old process reused standby session")
	}
	cancel()
	if err := <-leaderDone; err != nil {
		t.Fatal(err)
	}
}

func TestReconnectKeepsMigrationFailureFatal(t *testing.T) {
	dsn, _ := testpg.New(t)
	ctx, cancel := context.WithTimeout(t.Context(), 5*time.Second)
	defer cancel()
	var calls atomic.Int32
	files := fstest.MapFS{"000001_bad.sql": {Data: []byte("-- +goose Up\nSELECT 1/0;")}}
	err := Run(ctx, config(dsn), files, func(*slog.Logger) (Work, error) { calls.Add(1); return nil, nil }, testLogger())
	if err == nil || calls.Load() != 1 {
		t.Fatalf("migration error retried or ignored: count=%d err=%v", calls.Load(), err)
	}
}

func TestReconnectHealthStaysLiveAndStopCancelsBackoff(t *testing.T) {
	dsn, db := testpg.New(t)
	ctx, cancel := context.WithTimeout(t.Context(), 8*time.Second)
	defer cancel()
	probe, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	addr := probe.Addr().String()
	if err := probe.Close(); err != nil {
		t.Fatal(err)
	}
	cfg := config(dsn)
	cfg.HealthAddr = addr
	cfg.Election.RetryInterval = 3 * time.Second
	w := newReconnectWork(nil, nil)
	var calls atomic.Int32
	done := make(chan error, 1)
	go func() {
		done <- Run(ctx, cfg, fstest.MapFS{}, func(*slog.Logger) (Work, error) { calls.Add(1); return w, nil }, testLogger())
	}()
	session := receiveHubTestValue(t, ctx, w.started, done)
	terminateLeader(t, ctx, db, session)
	client := &http.Client{Transport: &http.Transport{}, Timeout: time.Second}
	t.Cleanup(client.CloseIdleConnections)
	for {
		req, err := http.NewRequestWithContext(ctx, http.MethodGet, "http://"+addr+"/status", nil)
		if err != nil {
			t.Fatal(err)
		}
		resp, err := client.Do(req)
		if err != nil {
			t.Fatal(err)
		}
		var value snapshot
		err = json.NewDecoder(resp.Body).Decode(&value)
		_ = resp.Body.Close()
		if err != nil {
			t.Fatal(err)
		}
		if value.Phase == "reconnecting" {
			if value.SessionPID != 0 {
				t.Fatal("stale session remains visible")
			}
			break
		}
		select {
		case err := <-done:
			t.Fatalf("process exited instead of waiting: %v", err)
		case <-ctx.Done():
			t.Fatal(ctx.Err())
		case <-time.After(10 * time.Millisecond):
		}
	}
	// A probe can connect without sending a complete request. It cannot
	// keep the process alive once the old term is drained and stop is requested.
	// Use a separate subsequent HTTP connection to ensure the stalled probe
	// has been accepted by the listener before cancellation.
	stalled, err := (&net.Dialer{}).DialContext(ctx, "tcp", addr)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		if err := stalled.Close(); err != nil {
			t.Error(err)
		}
	})
	if _, err := io.WriteString(stalled, "GET /status HTTP/1.1\r\nHost: "+addr+"\r\n"); err != nil {
		t.Fatal(err)
	}
	client.CloseIdleConnections()
	for path, want := range map[string]int{"/livez": 200, "/readyz": 503} {
		req, err := http.NewRequestWithContext(ctx, http.MethodGet, "http://"+addr+path, nil)
		if err != nil {
			t.Fatal(err)
		}
		resp, err := client.Do(req)
		if err != nil {
			t.Fatal(err)
		}
		_, readErr := io.Copy(io.Discard, resp.Body)
		if err := errors.Join(readErr, resp.Body.Close()); err != nil {
			t.Fatal(err)
		}
		if resp.StatusCode != want {
			t.Fatalf("%s got %d want %d", path, resp.StatusCode, want)
		}
	}
	cancel()
	if err := <-done; err != nil || calls.Load() != 1 {
		t.Fatalf("stop during retry: calls=%d err=%v", calls.Load(), err)
	}
	if err := stalled.SetReadDeadline(time.Now().Add(time.Second)); err != nil {
		t.Fatal(err)
	}
	var buf [1]byte
	n, err := stalled.Read(buf[:])
	if netErr, ok := errors.AsType[net.Error](err); n != 0 || err == nil || ok && netErr.Timeout() {
		t.Fatalf("stalled health connection not closed: bytes=%d err=%v", n, err)
	}
}

func TestReconnectKeepsInterruptedMigrationFatal(t *testing.T) {
	dsn, db := testpg.New(t)
	ctx, cancel := context.WithTimeout(t.Context(), 8*time.Second)
	defer cancel()
	var calls atomic.Int32
	done := make(chan error, 1)
	files := fstest.MapFS{"000001_sleep.sql": {Data: []byte("-- +goose Up\nSELECT pg_sleep(20);")}}
	go func() {
		done <- Run(ctx, config(dsn), files, func(*slog.Logger) (Work, error) { calls.Add(1); return nil, nil }, testLogger())
	}()
	for {
		var pid int
		err := db.QueryRowContext(ctx, `SELECT pid FROM pg_stat_activity WHERE application_name='kikonow-event-hub' AND datname=current_database() AND state='active' AND query LIKE '%pg_sleep(20)%'`).Scan(&pid)
		if err == nil {
			var terminated bool
			if err := db.QueryRowContext(ctx, "SELECT pg_terminate_backend($1)", pid).Scan(&terminated); err != nil || !terminated {
				t.Fatalf("terminate migration: %v", err)
			}
			break
		}
		if !errors.Is(err, sql.ErrNoRows) {
			t.Fatal(err)
		}
		select {
		case err := <-done:
			t.Fatalf("migration never entered: %v", err)
		case <-ctx.Done():
			t.Fatal(ctx.Err())
		case <-time.After(10 * time.Millisecond):
		}
	}
	if err := receiveHubTestValue(t, ctx, done, nil); err == nil || calls.Load() != 1 {
		t.Fatalf("interrupted migration retried: calls=%d err=%v", calls.Load(), err)
	}
}
