package app

import (
	"context"
	"encoding/json"
	"errors"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"sync/atomic"
	"testing"
	"testing/fstest"
	"time"

	"github.com/unrealm-ai/kikonow/event-hub/internal/channel"
	"github.com/unrealm-ai/kikonow/event-hub/internal/election"
	"github.com/unrealm-ai/kikonow/event-hub/internal/testpg"
)

type observedChannelTerm struct {
	*channel.Supervisor
	runPID chan int
}

func (w observedChannelTerm) Run(ctx context.Context, s *election.Session) error {
	w.runPID <- s.PID()
	return w.Supervisor.Run(ctx, s)
}

func TestHubChannelClaimFailuresKeepIngressUntilRealLeaderLoss(t *testing.T) {
	dsn, db := testpg.New(t)
	binding := channel.Binding{
		ID: "test-binding", Enabled: true, Provider: "feishu", Revision: 1, Generation: 1, RulesVersion: 1,
		Credentials: channel.Credentials{AppID: "test-app", AppSecret: "not-a-credential"},
	}
	retry := map[string]*atomic.Int32{
		"/api/internal/v1/channel-deliveries/claim": {},
		"/api/internal/v1/channel-history/claim":    {},
		"/api/internal/v1/channel-groups/claim":     {},
	}
	failed := make(chan string, len(retry))
	recovered := make(chan string, len(retry))
	var inboxes atomic.Int32
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if v := retry[r.URL.Path]; v != nil {
			switch v.Add(1) {
			case 1:
				http.Error(w, "test-only unavailable", http.StatusServiceUnavailable)
				failed <- r.URL.Path
				return
			case 2:
				recovered <- r.URL.Path
			}
		}
		var body any = map[string]any{"items": []any{}}
		switch r.URL.Path {
		case "/api/internal/v1/channel-bindings":
			body = channel.Snapshot{Revision: 1, Items: []channel.Binding{binding}}
		case "/api/internal/v1/channel-inbox":
			inboxes.Add(1)
			body = map[string]string{"id": "11111111-1111-4111-8111-111111111111", "status": "accepted"}
		}
		if err := json.NewEncoder(w).Encode(body); err != nil && r.Context().Err() == nil {
			t.Error(err)
		}
	}))
	defer srv.Close()

	b, err := channel.NewBackend(srv.URL, "test-only")
	if err != nil {
		t.Fatal(err)
	}
	logger := testLogger()
	s := channel.NewSupervisor(b, "127.0.0.1:0", time.Second, logger)
	incoming := make(chan struct{}, 1)
	forwarded := make(chan error, 1)
	disconnected := make(chan struct{}, 1)
	var connected atomic.Int32
	s.Connect = func(ctx context.Context, _ channel.Binding, b *channel.Backend) error {
		connected.Add(1)
		defer func() { disconnected <- struct{}{} }()
		for {
			select {
			case <-ctx.Done():
				return ctx.Err()
			case <-incoming:
				forwarded <- b.Inbound(ctx, channel.Inbound{BindingID: binding.ID})
			}
		}
	}

	ctx, cancel := context.WithTimeout(t.Context(), 30*time.Second)
	defer cancel()
	w := observedChannelTerm{s, make(chan int, 1)}
	files := fstest.MapFS{"000001_init.sql": {Data: []byte("-- +goose Up\nCREATE TABLE migrated (id integer);")}}
	// This integration test is about worker isolation, not subsecond
	// heartbeat deadlines. Leave room for a loaded local Docker database.
	cfg := config(dsn)
	cfg.Election.HeartbeatInterval = 500 * time.Millisecond
	cfg.Election.HeartbeatTimeout = 5 * time.Second
	cfg.ShutdownTimeout = 8 * time.Second
	done := make(chan error, 1)
	go func() { done <- runSingleTerm(ctx, cfg, files, WorkGroup{w}, logger) }()

	pid := receiveHubTestValue(t, ctx, w.runPID, done)
	for range retry {
		receiveHubTestValue(t, ctx, failed, done)
	}
	incoming <- struct{}{}
	if err := receiveHubTestValue(t, ctx, forwarded, done); err != nil {
		t.Fatalf("ingress did not survive sibling claim errors: %v", err)
	}
	for range retry {
		receiveHubTestValue(t, ctx, recovered, done)
	}
	if connected.Load() != 1 || inboxes.Load() != 1 {
		t.Fatalf("expected the original connection to forward exactly once, connects=%d inboxes=%d", connected.Load(), inboxes.Load())
	}
	var held bool
	if err := db.QueryRowContext(ctx, "SELECT EXISTS (SELECT 1 FROM pg_locks WHERE pid=$1 AND locktype='advisory' AND granted)", pid).Scan(&held); err != nil || !held {
		t.Fatalf("transient channel errors lost the term: held=%v error=%v", held, err)
	}
	if _, err := db.ExecContext(ctx, "SELECT pg_terminate_backend($1)", pid); err != nil {
		t.Fatal(err)
	}
	if err := receiveHubTestValue(t, ctx, done, nil); !errors.Is(err, election.ErrLost) {
		t.Fatalf("real leader loss must stop the term, got %v", err)
	}
	select {
	case <-disconnected:
	default:
		t.Fatal("Hub returned before joining the provider connection")
	}
}

func receiveHubTestValue[T any](t *testing.T, ctx context.Context, in <-chan T, stopped <-chan error) (zero T) {
	t.Helper()
	select {
	case v := <-in:
		return v
	case err := <-stopped:
		t.Fatalf("Hub stopped before the test event: %v", err)
	case <-ctx.Done():
		t.Fatalf("waiting for Hub test event: %v", ctx.Err())
	}
	return zero
}

type failingAuxWork struct {
	runs atomic.Int32
	seen chan int32
}

func (*failingAuxWork) Recover(context.Context, *election.Session) error { return nil }
func (w *failingAuxWork) Run(ctx context.Context, _ *election.Session) error {
	n := w.runs.Add(1)
	select {
	case w.seen <- n:
	default:
	}
	if n == 1 {
		return errors.New("unexpected non-retryable failure")
	}
	<-ctx.Done()
	return nil
}

func TestSuperviseRestartsAuxiliaryWorkerWithoutStoppingSibling(t *testing.T) {
	ctx, cancel := context.WithTimeout(t.Context(), 5*time.Second)
	defer cancel()
	aux := &failingAuxWork{seen: make(chan int32, 4)}
	siblingReady := make(chan struct{})
	siblingStopped := make(chan struct{})
	sibling := WorkFunc{
		run: func(ctx context.Context, _ *election.Session) error {
			close(siblingReady)
			<-ctx.Done()
			close(siblingStopped)
			return nil
		},
	}
	group := WorkGroup{sibling, Supervise("aux", aux, testLogger())}
	done := make(chan error, 1)
	go func() { done <- group.Run(ctx, nil) }()
	<-siblingReady
	if first := receiveHubTestValue(t, ctx, aux.seen, done); first != 1 {
		t.Fatalf("expected first aux run, got %d", first)
	}
	if second := receiveHubTestValue(t, ctx, aux.seen, done); second != 2 {
		t.Fatalf("expected local restart of aux worker, got %d", second)
	}
	select {
	case <-siblingStopped:
		t.Fatal("sibling worker was cancelled by auxiliary worker failure")
	default:
	}
	cancel()
	if err := <-done; err != nil {
		t.Fatalf("unexpected group shutdown error: %v", err)
	}
}

type WorkFunc struct {
	run func(context.Context, *election.Session) error
}

func (WorkFunc) Recover(context.Context, *election.Session) error { return nil }
func (w WorkFunc) Run(ctx context.Context, s *election.Session) error {
	return w.run(ctx, s)
}

func TestHubReconnectRefetchesBindingsAndStartsOneFreshConnection(t *testing.T) {
	dsn, db := testpg.New(t)
	var revision atomic.Int64
	revision.Store(1)
	var inboxes atomic.Int32
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var body any = map[string]any{"items": []any{}}
		switch r.URL.Path {
		case "/api/internal/v1/channel-bindings":
			v := revision.Load()
			body = channel.Snapshot{Revision: v, Items: []channel.Binding{{ID: "test-binding", Enabled: true, Provider: "feishu", Revision: v, Generation: v, RulesVersion: v, Credentials: channel.Credentials{AppID: "test-app", AppSecret: "test-only"}}}}
		case "/api/internal/v1/channel-inbox":
			inboxes.Add(1)
			body = map[string]string{"id": "11111111-1111-4111-8111-111111111111", "status": "accepted"}
		}
		if err := json.NewEncoder(w).Encode(body); err != nil && r.Context().Err() == nil {
			t.Error(err)
		}
	}))
	defer srv.Close()
	created := make(chan observedChannelTerm, 2)
	connected := make(chan int64, 2)
	disconnected := make(chan int64, 2)
	incoming := make(chan struct{}, 1)
	forwarded := make(chan error, 2)
	var active atomic.Int32
	factory := func(logger *slog.Logger) (Work, error) {
		b, err := channel.NewBackend(srv.URL, "test-token")
		if err != nil {
			return nil, err
		}
		s := channel.NewSupervisor(b, "127.0.0.1:0", time.Second, logger)
		s.Connect = func(ctx context.Context, v channel.Binding, b *channel.Backend) error {
			if active.Add(1) != 1 {
				t.Error("old provider worker still active while replacement starts")
			}
			defer func() { active.Add(-1); disconnected <- v.Generation }()
			connected <- v.Generation
			for {
				select {
				case <-ctx.Done():
					return ctx.Err()
				case <-incoming:
					forwarded <- b.Inbound(ctx, channel.Inbound{BindingID: v.ID})
				}
			}
		}
		w := observedChannelTerm{s, make(chan int, 1)}
		created <- w
		return WorkGroup{w}, nil
	}
	ctx, cancel := context.WithTimeout(t.Context(), 10*time.Second)
	defer cancel()
	cfg := config(dsn)
	cfg.Election.HeartbeatInterval = 100 * time.Millisecond
	cfg.Election.HeartbeatTimeout = 2 * time.Second
	done := make(chan error, 1)
	go func() { done <- Run(ctx, cfg, fstest.MapFS{}, factory, testLogger()) }()
	old := receiveHubTestValue(t, ctx, created, done)
	pid := receiveHubTestValue(t, ctx, old.runPID, done)
	if v := receiveHubTestValue(t, ctx, connected, done); v != 1 {
		t.Fatalf("initial generation=%d", v)
	}
	incoming <- struct{}{}
	if err := receiveHubTestValue(t, ctx, forwarded, done); err != nil {
		t.Fatal(err)
	}
	revision.Store(2)
	if _, err := db.ExecContext(ctx, "SELECT pg_terminate_backend($1)", pid); err != nil {
		t.Fatal(err)
	}
	if v := receiveHubTestValue(t, ctx, disconnected, done); v != 1 {
		t.Fatalf("closed generation=%d", v)
	}
	fresh := receiveHubTestValue(t, ctx, created, done)
	if fresh.Supervisor == old.Supervisor {
		t.Fatal("reused old supervisor")
	}
	if v := receiveHubTestValue(t, ctx, connected, done); v != 2 {
		t.Fatalf("recovered stale generation=%d", v)
	}
	if inboxes.Load() != 1 {
		t.Fatal("replayed prior inbound on reconnect")
	}
	incoming <- struct{}{}
	if err := receiveHubTestValue(t, ctx, forwarded, done); err != nil {
		t.Fatal(err)
	}
	cancel()
	if err := <-done; err != nil {
		t.Fatal(err)
	}
	if active.Load() != 0 || inboxes.Load() != 2 {
		t.Fatalf("unexpected provider/inbox state: active=%d inboxes=%d", active.Load(), inboxes.Load())
	}
}
