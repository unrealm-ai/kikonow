package runtime

import (
	"bytes"
	"context"
	"crypto/subtle"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"slices"
	"strings"
	"sync"
	"time"

	"github.com/unrealm-ai/kikonow/agent-engine/internal/builtin"
	"github.com/unrealm-ai/kikonow/agent-engine/internal/integration"
	"github.com/unrealm-ai/kikonow/agent-engine/internal/repository"
)

type chatRunnerWarmup struct {
	done   chan struct{}
	cancel context.CancelFunc
	runner *integration.Runner
	err    error
}

func mayWarmChat(work repository.Work) bool {
	// Never bypass previous work recovery, pending stop, or unknown activity.
	return work.Mode == "chat" && work.ConversationID != "" && work.ActiveTurnID == nil && !work.PendingCardBoundary &&
		work.Lifecycle == "active" && work.ParentLifecycle == "active" &&
		work.StopRevision == work.AppliedStopRevision && sessionLocallyQuiet(work)
}

func (w *Worker) warmChatRunner(ctx context.Context, work repository.Work) *chatRunnerWarmup {
	ctx, cancel := context.WithTimeout(ctx, 25*time.Second)
	p := &chatRunnerWarmup{done: make(chan struct{}), cancel: cancel}
	go func() {
		defer close(p.done)
		defer cancel()
		if err := p.prepare(ctx, work, w.prepareRunner); err != nil && w.Log != nil {
			w.Log.Warn("Speculative session binding preparation failed", "event", "sandbox.prewarm_failed", "session_id", work.SessionID, "error", err)
		}
	}()
	return p
}

// The first-generation binding is speculative: no tool window has opened.
// Keep a successfully allocated Runner even if this Prepare fails; actual tool
// admission will Prepare again. Required replacement-ledger restoration is
// still part of prepareRunner and its error must not be ignored.
func (p *chatRunnerWarmup) prepare(ctx context.Context, work repository.Work, prepareRunner func(context.Context, repository.Work) (*integration.Runner, error)) error {
	p.runner, p.err = prepareRunner(ctx, work)
	if p.err == nil && work.Generation <= 1 {
		_, err := p.runner.Prepare(ctx, work.SessionID)
		return err
	}
	return nil
}

func (p *chatRunnerWarmup) wait(ctx context.Context) (*integration.Runner, error) {
	select {
	case <-p.done:
		return p.runner, p.err
	case <-ctx.Done():
		return nil, ctx.Err()
	}
}

func (p *chatRunnerWarmup) finishedWithError() bool {
	select {
	case <-p.done:
		return p.err != nil
	default:
		return false
	}
}

func (w *Worker) newChatToolPhase(ctx context.Context, work repository.Work, turn repository.Turn, runner *integration.Runner, warmup *chatRunnerWarmup) *chatToolPhase {
	ctx, cancel := context.WithCancel(ctx)
	return &chatToolPhase{ctx: ctx, cancel: cancel, work: work, turn: turn, bearer: NewID(),
		failedStart: make(chan *launchError, 1),
		waitRunner: func(ctx context.Context) (*integration.Runner, error) {
			if runner != nil {
				return runner, nil
			}
			if warmup == nil {
				return nil, errors.New("sandbox is unavailable")
			}
			return warmup.wait(ctx)
		},
		verify: func(ctx context.Context, runner *integration.Runner) error {
			state, err := runner.State(ctx, work.SessionID)
			if stateErr := w.recordActivity(ctx, work, state, err); stateErr != nil {
				return stateErr
			}
			if !activityKnown(state, err) {
				return errors.New("sandbox activity is not verified")
			}
			return nil
		},
		check: func(ctx context.Context) error { return w.Store.ToolWindowOpen(ctx, work, turn.ID) },
	}
}

type chatToolPhase struct {
	mu          sync.RWMutex
	ctx         context.Context
	cancel      context.CancelFunc
	work        repository.Work
	turn        repository.Turn
	harness     string
	channelCLI  integration.ChannelCLIWindow
	readOnly    bool
	noBash      bool
	bearer      string
	fileProfile string
	onFailure   func(error)
	waitRunner  func(context.Context) (*integration.Runner, error)
	check       func(context.Context) error
	verify      func(context.Context, *integration.Runner) error
	runner      *integration.Runner
	opened      integration.Endpoint
	openErr     error
	failedStart chan *launchError
}

func (p *chatToolPhase) endpoint(ctx context.Context) (integration.Endpoint, error) {
	if p.ctx.Err() != nil || ctx.Err() != nil {
		return integration.Endpoint{}, context.Canceled
	}
	// Fast path: once this turn's execution window is open, avoid per-tool DB
	// queries and write-lock contention. Closing or stopping cancels p.ctx.
	p.mu.RLock()
	if p.openErr == nil && p.opened.URL != "" {
		ep := p.opened
		p.mu.RUnlock()
		return ep, nil
	}
	p.mu.RUnlock()

	p.mu.Lock()
	defer p.mu.Unlock()
	if p.ctx.Err() != nil || ctx.Err() != nil {
		return integration.Endpoint{}, context.Canceled
	}
	if p.openErr != nil || p.opened.URL != "" {
		return p.opened, p.openErr
	}
	if err := p.check(ctx); err != nil {
		return integration.Endpoint{}, err
	}
	runner, err := p.waitRunner(ctx)
	if err != nil {
		// Prewarming is speculative. Only a Turn that actually requested
		// its Runner should fail when startup is unavailable.
		if failure := launchFailure(err); failure != nil {
			p.openErr = failure
			select {
			case p.failedStart <- failure:
			default:
			}
		}
		return integration.Endpoint{}, err
	}
	if runner == nil {
		return integration.Endpoint{}, errors.New("sandbox is unavailable")
	}
	if err = p.check(ctx); err != nil {
		return integration.Endpoint{}, err
	}
	ep, err := runner.Prepare(ctx, p.work.SessionID)
	if err != nil {
		return integration.Endpoint{}, err
	}
	if p.verify != nil {
		if err = p.verify(ctx, runner); err != nil {
			return integration.Endpoint{}, err
		}
	}
	// Even an ambiguous Open (e.g. reply lost) must be fenced at turn end.
	p.runner = runner
	if err = runner.Open(ctx, p.work, p.turn.ID, p.harness, p.channelCLI); err != nil {
		p.openErr = err
		return integration.Endpoint{}, err
	}
	p.opened = ep
	return ep, nil
}

func (p *chatToolPhase) seal() *integration.Runner {
	p.cancel()
	return p.usedRunner()
}

func (p *chatToolPhase) usedRunner() *integration.Runner {
	p.mu.RLock()
	defer p.mu.RUnlock()
	return p.runner
}

// This listener is accessed only by the Pi adapter in the Engine. The
// adapter's per-call ticket pins credentials to the originating turn.
type chatToolBridge struct {
	server *http.Server
	url    string
	mu     sync.RWMutex
	active *chatToolPhase
}

func newChatToolBridge(ctx context.Context) (*chatToolBridge, error) {
	l, err := (&net.ListenConfig{}).Listen(ctx, "tcp4", "127.0.0.1:0")
	if err != nil {
		return nil, err
	}
	b := &chatToolBridge{url: "http://" + l.Addr().String()}
	b.server = &http.Server{Handler: http.HandlerFunc(b.serveHTTP), ReadHeaderTimeout: 5 * time.Second, ReadTimeout: 15 * time.Second}
	go func() { _ = b.server.Serve(l) }() //nolint:errcheck // Scope exit closes the private listener.
	return b, nil
}

func (b *chatToolBridge) configure(p *chatToolPhase) {
	b.mu.Lock()
	defer b.mu.Unlock()
	b.active = p
}

func (b *chatToolBridge) close() {
	_ = b.server.Close() //nolint:errcheck // Private transport is retired with its owner.
}

type chatToolRPC struct {
	ID     json.RawMessage
	Method string
	Params struct {
		Name            string
		ProtocolVersion string
	}
}

func (b *chatToolBridge) serveHTTP(w http.ResponseWriter, r *http.Request) {
	b.mu.RLock()
	p := b.active
	b.mu.RUnlock()
	if p == nil || p.ctx.Err() != nil || r.URL.Path != "/" || r.Header.Get("Origin") != "" ||
		subtle.ConstantTimeCompare([]byte(r.Header.Get("Authorization")), []byte("Bearer "+p.bearer)) != 1 {
		w.WriteHeader(http.StatusUnauthorized)
		return
	}
	if r.Method != http.MethodPost {
		w.WriteHeader(http.StatusMethodNotAllowed)
		return
	}
	body, err := io.ReadAll(http.MaxBytesReader(w, r.Body, 1<<20))
	var rpc chatToolRPC
	if err != nil || json.Unmarshal(body, &rpc) != nil {
		w.WriteHeader(http.StatusBadRequest)
		return
	}
	switch rpc.Method {
	case "initialize":
		version := rpc.Params.ProtocolVersion
		if p.fileProfile != "" {
			version = codexRunnerWireVersion
		}
		writeChatToolResult(w, rpc.ID, map[string]any{
			"protocolVersion": version, "serverInfo": map[string]string{"name": "kiko-builtin", "version": "1"},
			"capabilities": map[string]any{"tools": map[string]any{}},
		})
	case "tools/list":
		catalog := builtin.Catalog
		if p.fileProfile == "claude" {
			catalog = builtin.ClaudeCatalog()
		} else if p.fileProfile != "" {
			catalog = builtin.CodexCatalog()
		}
		writeChatToolResult(w, rpc.ID, catalog)
	case "ping":
		writeChatToolResult(w, rpc.ID, map[string]any{})
	case "notifications/initialized", "notifications/cancelled":
		w.WriteHeader(http.StatusAccepted)
	case "resources/list":
		writeChatToolResult(w, rpc.ID, map[string]any{"resources": []any{}})
	case "resources/templates/list":
		writeChatToolResult(w, rpc.ID, map[string]any{"resourceTemplates": []any{}})
	case "tools/call":
		if !slices.Contains(p.runnerToolNames(), rpc.Params.Name) || len(rpc.ID) == 0 {
			writeChatToolError(w, rpc.ID, "工具不在内置目录中")
			return
		}
		if err := forwardChatTool(w, r, p, body); err != nil {
			if p.onFailure != nil {
				p.onFailure(err)
			}
			writeChatToolError(w, rpc.ID, "沙箱工具暂不可用，或执行结果未确认；不要自动重试写操作")
		}
	default:
		w.WriteHeader(http.StatusBadRequest)
	}
}

// Codex and Runner support the legacy stateless JSON-RPC transport at this
// revision. The fixed Engine discovery response and the upstream call must
// agree rather than advertise the client version without negotiating it.
const codexRunnerWireVersion = "2025-11-25"

func forwardChatTool(w http.ResponseWriter, r *http.Request, p *chatToolPhase, body []byte) error {
	wait, stop := context.WithTimeout(r.Context(), 20*time.Second)
	stopOnTurnEnd := context.AfterFunc(p.ctx, stop) //nolint:contextcheck // Also cancel when the owning turn phase ends.
	ep, err := p.endpoint(wait)
	stopOnTurnEnd()
	stop()
	if err != nil || p.ctx.Err() != nil {
		return errors.New("sandbox tool not admitted")
	}
	// After admission the original RPC has its usual lifespan. Runner owns
	// stopping and settlement; no request is automatically replayed here.
	ctx, cancel := context.WithCancel(r.Context())
	defer cancel()
	stopOnTurnEnd = context.AfterFunc(p.ctx, cancel) //nolint:contextcheck // Also cancel when the owning turn phase ends.
	defer stopOnTurnEnd()
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, ep.URL, bytes.NewReader(body))
	if err != nil {
		return err
	}
	for _, name := range []string{"Content-Type", "Accept", "MCP-Protocol-Version"} {
		req.Header.Set(name, r.Header.Get(name))
	}
	if p.fileProfile != "" {
		req.Header.Set("Content-Type", "application/json")
		req.Header.Set("Accept", "application/json, text/event-stream")
		req.Header.Set("MCP-Protocol-Version", codexRunnerWireVersion)
		req.Header.Set(runnerProfileHeader, p.fileProfile)
	}
	req.Header.Set("Authorization", "Bearer "+ep.Token)
	client := http.Client{CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}
	resp, err := client.Do(req)
	if err != nil {
		return errors.New("sandbox tool transport failed")
	}
	defer func() { _ = resp.Body.Close() }() //nolint:errcheck // No writes are made to the upstream response body.
	if resp.StatusCode != http.StatusOK {
		return fmt.Errorf("sandbox tool transport HTTP %d", resp.StatusCode)
	}
	w.Header().Set("Content-Type", resp.Header.Get("Content-Type"))
	w.WriteHeader(http.StatusOK)
	var dst io.Writer = w
	if strings.HasPrefix(resp.Header.Get("Content-Type"), "text/event-stream") {
		dst = chatToolStream{w}
	}
	_, _ = io.Copy(dst, resp.Body) //nolint:errcheck // Never append a second RPC response after streaming has begun.
	return nil
}

type chatToolStream struct{ http.ResponseWriter }

func (s chatToolStream) Write(p []byte) (int, error) {
	n, err := s.ResponseWriter.Write(p)
	if err == nil {
		err = http.NewResponseController(s.ResponseWriter).Flush()
	}
	return n, err
}

var chatBuiltinNames = []string{"read", "write", "edit", "ls", "find", "grep", "bash_start", "bash_list", "bash_poll", "bash_write", "bash_terminate"}
var chatRWNoBashBuiltinNames = []string{"read", "write", "edit", "ls", "find", "grep"}
var chatReadOnlyBuiltinNames = []string{"read", "ls", "find", "grep"}

const (
	runnerMCPServer     = "builtin"
	runnerProfileHeader = "X-Kiko-Runner-Profile"
)

var codexBuiltinNames = []string{"read", "write", "apply_patch", "view_image", "ls", "find", "grep", "bash_start", "bash_list", "bash_poll", "bash_write", "bash_terminate"}
var codexRWNoBashBuiltinNames = []string{"read", "write", "apply_patch", "view_image", "ls", "find", "grep"}
var codexReadOnlyBuiltinNames = []string{"read", "view_image", "ls", "find", "grep"}

var claudeBuiltinNames = append(builtin.ClaudeFileNames(), "bash_start", "bash_list", "bash_poll", "bash_write", "bash_terminate")
var claudeRWNoBashBuiltinNames = builtin.ClaudeFileNames()
var claudeReadOnlyBuiltinNames = []string{"Read", "Glob", "Grep"}

func (p *chatToolPhase) runnerToolNames() []string {
	if p.fileProfile == "claude" {
		if p.readOnly {
			return claudeReadOnlyBuiltinNames
		}
		if p.noBash {
			return claudeRWNoBashBuiltinNames
		}
		return claudeBuiltinNames
	}
	if p.fileProfile != "" {
		if p.readOnly {
			return codexReadOnlyBuiltinNames
		}
		if p.noBash {
			return codexRWNoBashBuiltinNames
		}
		return codexBuiltinNames
	}
	if p.readOnly {
		return chatReadOnlyBuiltinNames
	}
	if p.noBash {
		return chatRWNoBashBuiltinNames
	}
	return chatBuiltinNames
}

func writeChatToolError(w http.ResponseWriter, id json.RawMessage, message string) {
	writeChatToolResult(w, id, map[string]any{
		"isError": true, "content": []map[string]string{{"type": "text", "text": message}},
	})
}

func writeChatToolResult(w http.ResponseWriter, id json.RawMessage, result any) {
	w.Header().Set("Content-Type", "application/json")
	_ = json.NewEncoder(w).Encode(map[string]any{"jsonrpc": "2.0", "id": id, "result": result}) //nolint:errcheck // A disconnected Pi cannot receive an RPC response.
}
