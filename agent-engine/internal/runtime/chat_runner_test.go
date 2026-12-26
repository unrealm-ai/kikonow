package runtime

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"slices"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/unrealm-ai/kikonow/agent-engine/internal/integration"
	"github.com/unrealm-ai/kikonow/agent-engine/internal/repository"
)

func TestChatSandboxCatalogDoesNotWaitForRunner(t *testing.T) {
	var runnerRequests atomic.Int32
	var server *httptest.Server
	server = httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		runnerRequests.Add(1)
		w.Header().Set("Content-Type", "application/json")
		switch {
		case strings.HasSuffix(r.URL.Path, "/prepare"):
			if _, err := fmt.Fprintf(w, `{"url":%q,"token":"builtin-token"}`, server.URL+"/mcp"); err != nil {
				t.Error(err)
			}
		case strings.HasSuffix(r.URL.Path, "/execution-window"):
			if _, err := io.WriteString(w, `{}`); err != nil {
				t.Error(err)
			}
		case r.URL.Path == "/mcp":
			if r.Header.Get("Authorization") != "Bearer builtin-token" {
				t.Error("unexpected tool credential")
			}
			if _, err := io.WriteString(w, `{"jsonrpc":"2.0","id":1,"result":{"content":[{"type":"text","text":"fixture-read"}]}}`); err != nil {
				t.Error(err)
			}
		default:
			t.Errorf("unexpected downstream path %s", r.URL.Path)
			w.WriteHeader(http.StatusNotFound)
		}
	}))
	defer server.Close()
	bridge, err := newChatToolBridge(t.Context())
	if err != nil {
		t.Fatal(err)
	}
	defer bridge.close()
	ctx, cancel := context.WithCancel(t.Context())
	defer cancel()
	waiting := make(chan struct{}, 1)
	unblock := make(chan struct{})
	phase := &chatToolPhase{ctx: ctx, cancel: cancel, bearer: "old", check: func(context.Context) error { return nil },
		waitRunner: func(ctx context.Context) (*integration.Runner, error) {
			waiting <- struct{}{}
			select {
			case <-unblock:
				return &integration.Runner{URL: server.URL, Token: "runner-token", HTTP: server.Client()}, nil
			case <-ctx.Done():
				return nil, ctx.Err()
			}
		}}
	bridge.configure(phase)
	rpc := func(token, method string) (int, string, error) {
		req, err := http.NewRequestWithContext(t.Context(), http.MethodPost, bridge.url, strings.NewReader(
			fmt.Sprintf(`{"jsonrpc":"2.0","id":1,"method":%q,"params":{"name":"read","arguments":{"path":"fixture.txt"}}}`, method)))
		if err != nil {
			return 0, "", err
		}
		req.Header.Set("Authorization", "Bearer "+token)
		resp, err := server.Client().Do(req)
		if err != nil {
			return 0, "", err
		}
		defer func() { _ = resp.Body.Close() }()
		raw, err := io.ReadAll(resp.Body)
		return resp.StatusCode, string(raw), err
	}
	status, payload, err := rpc("old", "tools/list")
	if err != nil || status != http.StatusOK || runnerRequests.Load() != 0 || len(waiting) != 0 {
		t.Fatalf("catalogue touched Runner: status=%d err=%v", status, err)
	}
	var catalog struct {
		Result struct{ Tools []struct{ Name string } }
	}
	if err := json.Unmarshal([]byte(payload), &catalog); err != nil {
		t.Fatal(err)
	}
	names := make([]string, 0, len(catalog.Result.Tools))
	for _, spec := range catalog.Result.Tools {
		names = append(names, spec.Name)
	}
	want := slices.Clone(chatBuiltinNames)
	slices.Sort(want)
	slices.Sort(names)
	if !slices.Equal(want, names) {
		t.Fatalf("wrong local tool definitions: %v", names)
	}
	called := make(chan error, 1)
	go func() {
		status, body, err := rpc("old", "tools/call")
		if err == nil && (status != http.StatusOK || !strings.Contains(body, "fixture-read")) {
			err = fmt.Errorf("unexpected tool response %d %s", status, body)
		}
		called <- err
	}()
	select {
	case <-waiting:
	case <-time.After(2 * time.Second):
		t.Fatal("tool did not wait for Runner")
	}
	if runnerRequests.Load() != 0 {
		t.Fatal("tool was forwarded before Runner became ready")
	}
	close(unblock)
	if err := <-called; err != nil {
		t.Fatal(err)
	}
	if runnerRequests.Load() != 3 || phase.seal() == nil {
		t.Fatal("expected prepare, fenced Open, one tool call and recorded Runner")
	}
	if status, _, err := rpc("old", "tools/call"); err != nil || status != http.StatusUnauthorized || runnerRequests.Load() != 3 {
		t.Fatal("sealed turn retained authority", status, err)
	}
}

func TestChatSandboxChecksAuthorityBeforePreparing(t *testing.T) {
	ctx, cancel := context.WithCancel(t.Context())
	defer cancel()
	p := chatToolPhase{ctx: ctx, cancel: cancel, check: func(context.Context) error { return errors.New("not current") },
		waitRunner: func(context.Context) (*integration.Runner, error) {
			t.Error("revoked call waited for Runner or opened a window")
			return nil, errors.New("unexpected wait")
		}}
	if _, err := p.endpoint(ctx); err == nil {
		t.Fatal("revoked call was admitted")
	}
	quiet := 0
	work := repository.Work{Mode: "chat", ConversationID: "conv", Lifecycle: "active", ParentLifecycle: "active", BackgroundCount: &quiet}
	if !mayWarmChat(work) {
		t.Fatal("known quiet session cannot warm")
	}
	work.BackgroundCount = nil
	if mayWarmChat(work) {
		t.Fatal("unknown runtime cannot skip reconciliation")
	}
}

func TestCodexChatRunnerNegotiatesAndForwardsStatelessWire(t *testing.T) {
	var calls atomic.Int32
	target := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		calls.Add(1)
		if r.Header.Get("MCP-Protocol-Version") != codexRunnerWireVersion ||
			r.Header.Get("Accept") != "application/json, text/event-stream" ||
			r.Header.Get("Authorization") != "Bearer runner-bound" {
			t.Error("Runner did not receive the agreed wire or bound credentials")
		}
		if _, err := io.WriteString(w, `{"jsonrpc":"2.0","id":1,"result":{"content":[]}}`); err != nil {
			t.Error(err)
		}
	}))
	defer target.Close()
	ctx, cancel := context.WithCancel(t.Context())
	defer cancel()
	bridge := &chatToolBridge{active: &chatToolPhase{
		ctx: ctx, cancel: cancel, bearer: "fixture", fileProfile: "codex",
		check:  func(context.Context) error { return nil },
		opened: integration.Endpoint{URL: target.URL, Token: "runner-bound"},
	}}
	request := func(raw string) *httptest.ResponseRecorder {
		t.Helper()
		r := httptest.NewRequest("POST", "/", strings.NewReader(raw)).WithContext(t.Context())
		r.Header.Set("Authorization", "Bearer fixture")
		w := httptest.NewRecorder()
		bridge.serveHTTP(w, r)
		return w
	}
	init := request(`{"jsonrpc":"2.0","id":1,"method":"initialize","params":{"protocolVersion":"2099-01-01"}}`)
	if init.Code != 200 || !strings.Contains(init.Body.String(), codexRunnerWireVersion) || calls.Load() != 0 {
		t.Fatalf("discovery should negotiate the known revision without starting Runner: %d %s", init.Code, init.Body.String())
	}
	out := request(`{"jsonrpc":"2.0","id":1,"method":"tools/call","params":{"name":"read","arguments":{"path":"fixture.txt"}}}`)
	if out.Code != 200 || calls.Load() != 1 {
		t.Fatalf("wanted one forwarded call, got %d and %d", calls.Load(), out.Code)
	}
}

// A failed speculative Prepare must not poison the Runner for future turns.
// Exercise the HTTP bridge with a real Runner client and controlled first
// Prepare rejection; subsequent read and bash use one fenced execution window.
func TestChatSandboxRecoversFromFailedSpeculativePrepare(t *testing.T) {
	var prepares, opens, calls, allocations atomic.Int32
	var target *httptest.Server
	target = httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		switch {
		case strings.HasSuffix(r.URL.Path, "/prepare"):
			if prepares.Add(1) == 1 {
				w.WriteHeader(http.StatusConflict)
				if _, err := io.WriteString(w, `{"error":{"code":"execution_unresolved"}}`); err != nil {
					t.Error(err)
				}
				return
			}
			if _, err := fmt.Fprintf(w, `{"url":%q,"token":"builtin-token"}`, target.URL+"/mcp"); err != nil {
				t.Error(err)
			}
		case strings.HasSuffix(r.URL.Path, "/state"):
			if _, err := io.WriteString(w, `{"verified":true,"active":0,"unknown":0,"pending_writes":0}`); err != nil {
				t.Error(err)
			}
		case strings.HasSuffix(r.URL.Path, "/execution-window"):
			opens.Add(1)
			if _, err := io.WriteString(w, `{}`); err != nil {
				t.Error(err)
			}
		case r.URL.Path == "/mcp":
			calls.Add(1)
			var rpc chatToolRPC
			if err := json.NewDecoder(r.Body).Decode(&rpc); err != nil {
				t.Error(err)
			}
			if _, err := fmt.Fprintf(w, `{"jsonrpc":"2.0","id":%s,"result":{"content":[{"type":"text","text":%q}]}}`, rpc.ID, rpc.Params.Name+"-ok"); err != nil {
				t.Error(err)
			}
		default:
			t.Errorf("unexpected Runner path %s", r.URL.Path)
			w.WriteHeader(http.StatusNotFound)
		}
	}))
	defer target.Close()
	ctx, cancel := context.WithCancel(t.Context())
	defer cancel()
	work := repository.Work{Assignment: repository.Assignment{SessionID: NewID(), Generation: 1}}
	warm := &chatRunnerWarmup{done: make(chan struct{}), cancel: cancel}
	runner := &integration.Runner{URL: target.URL, Token: "runner-token", HTTP: target.Client()}
	if err := warm.prepare(ctx, work, func(context.Context, repository.Work) (*integration.Runner, error) {
		allocations.Add(1)
		return runner, nil
	}); err == nil {
		t.Fatal("expected speculative Prepare failure")
	}
	close(warm.done)
	got, err := warm.wait(ctx)
	if err != nil || got != runner || warm.finishedWithError() {
		t.Fatalf("speculative Prepare poisoned allocation: runner=%v err=%v", got != nil, err)
	}
	phaseCtx, phaseCancel := context.WithCancel(ctx)
	defer phaseCancel()
	phase := &chatToolPhase{ctx: phaseCtx, cancel: phaseCancel, work: work, bearer: "fixture", fileProfile: "codex",
		waitRunner: warm.wait, check: func(context.Context) error { return nil },
		verify: func(ctx context.Context, r *integration.Runner) error {
			state, err := r.State(ctx, work.SessionID)
			if err == nil && !state.Quiet() {
				return errors.New("Runner state is not quiet")
			}
			return err
		},
	}
	bridge := &chatToolBridge{active: phase}
	for _, name := range []string{"read", "bash_start"} {
		req := httptest.NewRequest("POST", "/", strings.NewReader(fmt.Sprintf(`{"jsonrpc":"2.0","id":1,"method":"tools/call","params":{"name":%q,"arguments":{}}}`, name))).WithContext(ctx)
		req.Header.Set("Authorization", "Bearer fixture")
		out := httptest.NewRecorder()
		bridge.serveHTTP(out, req)
		if out.Code != http.StatusOK || !strings.Contains(out.Body.String(), name+"-ok") {
			t.Fatalf("%s failed after speculative Prepare: %d %s", name, out.Code, out.Body.String())
		}
	}
	if allocations.Load() != 1 || prepares.Load() != 2 || opens.Load() != 1 || calls.Load() != 2 {
		t.Fatalf("unexpected attempts: allocation=%d prepare=%d open=%d calls=%d", allocations.Load(), prepares.Load(), opens.Load(), calls.Load())
	}
}

func TestChatSandboxReplacementPreparationFailureCanRetry(t *testing.T) {
	warm := &chatRunnerWarmup{done: make(chan struct{})}
	runner := &integration.Runner{}
	restoreErr := errors.New("replacement ledger unavailable")
	work := repository.Work{Assignment: repository.Assignment{SessionID: NewID(), Generation: 2}}
	if err := warm.prepare(t.Context(), work, func(context.Context, repository.Work) (*integration.Runner, error) {
		return runner, restoreErr
	}); err != nil {
		t.Fatal("required preparation error must stay separate from speculation", err)
	}
	close(warm.done)
	if _, err := warm.wait(t.Context()); !errors.Is(err, restoreErr) || !warm.finishedWithError() {
		t.Fatalf("replacement error not retained or cannot retry: %v", err)
	}
}
