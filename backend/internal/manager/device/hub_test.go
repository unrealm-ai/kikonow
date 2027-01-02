package device

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"slices"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/unrealm-ai/kikonow/backend/internal/manager/service"
)

func testBridge(t *testing.T) (*Hub, *share, Scope) {
	t.Helper()
	h := New(func(_ context.Context, _, _, _, _ string) (Access, error) {
		return Access{OwnerName: "Owner", WorkspaceName: "Shared", DBTime: time.Now()}, nil
	}, slog.New(slog.NewTextHandler(io.Discard, nil)))
	ctx := t.Context()
	codes, err := h.pairDevice(PairRequest{Protocol: "v1", Name: "Test", Capabilities: []string{"read", "create", "count-lines"},
		Environment: Environment{"linux", "1.0", "arm64", 4, 8192, "test"}})
	if err != nil {
		t.Fatal(err)
	}
	if x, e := h.exchangeToken(codes.DeviceCode); e != nil || x != nil {
		t.Fatal("exchanged before approval")
	}
	s := Scope{WorkspaceID: service.NewID(), OwnerID: service.NewID(), AgentID: service.NewID(), TurnID: service.NewID(), InputID: service.NewID(), AssignmentID: service.NewID(), Generation: 1}
	approval := approval{UserCode: strings.ToLower(codes.UserCode)}
	if _, err = h.approve(ctx, s.WorkspaceID, s.OwnerID, "", approval, false); err != nil {
		t.Fatal(err)
	}
	if _, err = h.approve(ctx, s.WorkspaceID, service.NewID(), "", approval, false); err == nil {
		t.Fatal("pairing claimed twice")
	}
	x, err := h.exchangeToken(codes.DeviceCode)
	if err != nil || x == nil {
		t.Fatal(err)
	}
	if _, err = h.exchangeToken(codes.DeviceCode); err == nil {
		t.Fatal("device code replay")
	}
	s.GrantID = x.GrantID
	g, err := h.authenticate(x.GrantID, x.Token, false)
	if err != nil {
		t.Fatal(err)
	}
	if err = h.activate(ctx, g); err != nil {
		t.Fatal(err)
	}
	s.InputCreatedAt = g.activatedAt.Add(time.Microsecond)
	return h, g, s
}

func liveCheck(ctx context.Context) error { return ctx.Err() }
func expectCode(t *testing.T, err error, code string) {
	t.Helper()
	var e *Error
	if !errors.As(err, &e) || e.Code != code {
		t.Fatalf("got %v, want %s", err, code)
	}
}

const createArgs = `{"path":"report.txt","text":"ok"}`

func createSuccess() receipt {
	return receipt{Status: "succeeded", Result: json.RawMessage(`{"path":"report.txt","bytes":2}`)}
}
func dispatchCreate(t *testing.T, ctx context.Context, h *Hub, g *share, s Scope, check func(context.Context) error) (string, <-chan error) {
	t.Helper()
	done := make(chan error, 1)
	go func() {
		_, err := h.Call(ctx, s, "device_create_text", json.RawMessage(createArgs), "key", check)
		done <- err
	}()
	wait, cancel := context.WithTimeout(t.Context(), 2*time.Second)
	defer cancel()
	o, err := h.poll(wait, g)
	if err != nil || o == nil || string(o.Args) != createArgs {
		t.Fatalf("no operation: %v %v", o, err)
	}
	return o.ID, done
}

func TestDeviceExclusiveExecutionAndReplay(t *testing.T) {
	h, g, s := testBridge(t)
	ctx := t.Context()
	id, done := dispatchCreate(t, ctx, h, g, s, liveCheck)
	if again, e := h.poll(ctx, g); e != nil || again.ID != id {
		t.Fatal("lost poll caused a new operation")
	}
	if e := h.complete(g, id, createSuccess()); e == nil {
		t.Fatal("accepted unstarted work")
	}
	if e := h.permit(ctx, g, id, true); e == nil {
		t.Fatal("renewal started new work")
	}
	var wg sync.WaitGroup
	for i := range 80 {
		wg.Go(func() {
			scope := s
			if i%2 == 0 {
				scope.TurnID = service.NewID()
				scope.AgentID = service.NewID()
			}
			out, e := h.Call(ctx, scope, "device_create_text", json.RawMessage(createArgs), "key", liveCheck)
			if i%2 == 0 {
				if e == nil || e.Error() != "device_busy" {
					t.Errorf("admitted competing agent %v", e)
				}
			} else if e != nil || !strings.Contains(string(out), "pending") {
				t.Errorf("incorrect duplicate receipt %s %v", out, e)
			}
		})
	}
	wg.Wait()
	if _, e := h.Call(ctx, s, "device_create_text", json.RawMessage("{}"), "key", liveCheck); e == nil {
		t.Fatal("different arguments accepted")
	}
	if e := h.permit(ctx, g, id, false); e != nil {
		t.Fatal(e)
	}
	if e := h.permit(ctx, g, id, true); e != nil {
		t.Fatal(e)
	}
	if e := h.complete(g, id, createSuccess()); e != nil {
		t.Fatal(e)
	}
	if e := <-done; e != nil {
		t.Fatal(e)
	}
	if e := h.complete(g, id, createSuccess()); e != nil {
		t.Fatalf("retry after lost receipt failed %v", e)
	}
	expectCode(t, h.complete(g, id, receipt{Status: "failed"}), "receipt_conflict")
	for _, tool := range []string{"device_operation_status", "device_create_text"} {
		out, e := h.Call(ctx, s, tool, json.RawMessage(createArgs), "key", liveCheck)
		if e != nil || !strings.Contains(string(out), "succeeded") || strings.Contains(string(out), "report.txt") {
			t.Fatalf("unexpected replay %s %v", out, e)
		}
	}
	s.TurnID = service.NewID()
	_, e := h.Call(ctx, s, "device_operation_status", nil, "key", liveCheck)
	expectCode(t, e, "operation_not_found")
	if g.OperationCount != 1 || g.current != nil || len(g.receipts) != 1 || g.receipts[id].Args != nil || g.receipts[id].outcome.Result != nil || g.receipts[id].ctx != nil {
		t.Fatal("leaked operation state")
	}
}

func TestDeviceRevokeDuringAccessCheck(t *testing.T) {
	h, g, s := testBridge(t)
	ctx := t.Context()
	entered, release := make(chan struct{}), make(chan struct{})
	var calls atomic.Int32
	id, done := dispatchCreate(t, ctx, h, g, s, func(context.Context) error {
		if calls.Add(1) == 2 {
			close(entered)
			<-release
		}
		return nil
	})
	started := make(chan error, 1)
	go func() { started <- h.permit(ctx, g, id, false) }()
	<-entered
	h.mu.Lock()
	h.closeLocked(g, "revoked")
	h.mu.Unlock()
	close(release)
	expectCode(t, <-started, "operation_inactive")
	expectCode(t, <-done, "grant_closed")
	if g.receipts[id].started {
		t.Fatal("revoked operation started")
	}
}

func TestDeviceInterruptedReceiptAndStop(t *testing.T) {
	for _, started := range []bool{false, true} {
		t.Run(fmt.Sprintf("started=%t", started), func(t *testing.T) {
			h, g, s := testBridge(t)
			ctx, cancel := context.WithCancel(t.Context())
			defer cancel()
			id, done := dispatchCreate(t, ctx, h, g, s, liveCheck)
			if started {
				if e := h.permit(ctx, g, id, false); e != nil {
					t.Fatal(e)
				}
			}
			cancel()
			e := <-done
			if !started {
				expectCode(t, e, "operation_timeout")
				expectCode(t, h.permit(t.Context(), g, id, false), "operation_inactive")
				if e = h.complete(g, id, receipt{Status: "failed", ErrorCode: "device_unavailable"}); e != nil {
					t.Fatal(e)
				}
				return
			}
			expectCode(t, e, "operation_unknown")
			if e = h.complete(g, id, createSuccess()); e != nil {
				t.Fatal(e)
			}
			if g.receipts[id].outcome.Status != "unknown" {
				t.Fatal("late result reopened an uncertain operation")
			}
			_, e = h.Call(t.Context(), s, "device_create_text", json.RawMessage(createArgs), "other", liveCheck)
			expectCode(t, e, "operation_unknown")
		})
	}
}

func TestDeviceAccessAndTimeBoundaries(t *testing.T) {
	h, g, s := testBridge(t)
	ctx := t.Context()
	names := h.Available(ctx, s)
	if len(names) != 5 || slices.Contains(names, "device_press") {
		t.Fatalf("wrong tool set %v", names)
	}
	before := s
	before.InputCreatedAt = g.activatedAt
	if len(h.Available(ctx, before)) != 0 {
		t.Fatal("pre-activation tool exposure")
	}
	wrong := s
	wrong.OwnerID = service.NewID()
	if len(h.Available(ctx, wrong)) != 0 {
		t.Fatal("wrong owner")
	}
	_, e := h.Call(ctx, s, "device_set_text", nil, "a", liveCheck)
	expectCode(t, e, "capability_forbidden")
	_, e = h.Call(ctx, s, "device_status", nil, "", nil)
	expectCode(t, e, "window_closed")
	now := g.LastSeenAt.Add(offlineAfter + 1)
	h.now = func() time.Time { return now }
	if _, ok := h.Binding(s.WorkspaceID, s.OwnerID, s.AgentID); ok {
		t.Fatal("offline device advertised")
	}
	_, e = h.Call(ctx, s, "device_status", nil, "", liveCheck)
	expectCode(t, e, "device_offline")
	now = g.ExpiresAt
	h.cleanupLocked()
	if g.Status != "expired" {
		t.Fatal("grant did not expire")
	}
	now = now.Add(keepHistory)
	h.cleanupLocked()
	if len(h.grants) > 0 || len(h.pairs) > 0 {
		t.Fatal("expired records not purged")
	}
}

func TestDeviceShutdownAndPollCleanup(t *testing.T) {
	h, g, _ := testBridge(t)
	for range 20 {
		ctx, cancel := context.WithCancel(t.Context())
		cancel()
		if _, err := h.poll(ctx, g); !errors.Is(err, context.Canceled) || g.polling {
			t.Fatal("canceled poll still bound")
		}
	}
	stop, cancel := context.WithCancel(t.Context())
	defer cancel()
	finished := make(chan struct{})
	go func() { h.Run(stop); close(finished) }()
	done := make(chan error, 1)
	go func() { _, e := h.poll(t.Context(), g); done <- e }()
	until := time.Now().Add(time.Second)
	for {
		h.mu.Lock()
		polling := g.polling
		h.mu.Unlock()
		if polling {
			break
		}
		if time.Now().After(until) {
			t.Fatal("blocked poll never started")
		}
		time.Sleep(time.Millisecond)
	}
	_, e := h.poll(t.Context(), g)
	expectCode(t, e, "poll_in_progress")
	cancel()
	<-finished
	expectCode(t, <-done, "grant_closed")
	if g.polling || !h.stopped {
		t.Fatal("shutdown did not unblock poll")
	}
}

func TestDeviceCancelRevokeCompletionRace(t *testing.T) {
	for range 50 {
		h, g, s := testBridge(t)
		ctx, cancel := context.WithCancel(t.Context())
		id, done := dispatchCreate(t, ctx, h, g, s, liveCheck)
		if e := h.permit(ctx, g, id, false); e != nil {
			cancel()
			t.Fatal(e)
		}
		var wg sync.WaitGroup
		wg.Go(func() { h.mu.Lock(); h.closeLocked(g, "revoked"); h.mu.Unlock() })
		wg.Go(cancel)
		wg.Go(func() {
			if e := h.complete(g, id, createSuccess()); e != nil && !canceled(e) {
				t.Error(e)
			}
		})
		wg.Go(func() {
			if e := h.permit(t.Context(), g, id, true); e != nil && !canceled(e) {
				t.Error(e)
			}
		})
		wg.Wait()
		if e := <-done; e != nil && !canceled(e) && !errors.Is(e, context.Canceled) {
			t.Fatal(e)
		}
		if len(g.receipts) != 1 || g.current != nil || g.Status != "revoked" || g.receipts[id].outcome.Result != nil {
			t.Fatal("inconsistent terminal state")
		}
	}
}
