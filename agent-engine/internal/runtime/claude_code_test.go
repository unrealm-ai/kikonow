package runtime

import (
	"context"
	"encoding/json"
	"errors"
	"net"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"sync/atomic"
	"testing"

	"github.com/unrealm-ai/kikoteam/agent-engine/internal/codexlab"
	"github.com/unrealm-ai/kikoteam/agent-engine/internal/harness"
	"github.com/unrealm-ai/kikoteam/agent-engine/internal/integration"
	"github.com/unrealm-ai/kikoteam/agent-engine/internal/repository"
)

func TestClaudeCodePrivateGroupNativeState(t *testing.T) {
	root, temp := t.TempDir(), filepath.Join(t.TempDir(), "runtime")
	w := repository.Work{WorkspaceID: NewID(), Assignment: repository.Assignment{SessionID: NewID()}}
	for _, lane := range []groupNativeLane{{isolated: true, persistent: true, key: "actor-one"}, {isolated: true, persistent: true, key: "actor-two"}} {
		record, state, cwd, _, id, resume, err := prepareClaudeCodeDirectories(root, w, temp, NewID(), lane, false)
		if err != nil {
			t.Fatal(err)
		}
		if state != record || cwd != filepath.Join(temp, "work") || resume || !strings.HasSuffix(state, filepath.Join("cc", "group-contexts", lane.key)) {
			t.Fatal("invalid isolated group state")
		}
		if err = writeCodexSessionRecord(record, id, claudeCodeHarness); err != nil {
			t.Fatal(err)
		}
		_, _, _, _, next, resume, err := prepareClaudeCodeDirectories(root, w, temp, "", lane, false)
		if err != nil || !resume || next != id {
			t.Fatalf("group resume: %v %t", err, resume)
		}
	}
	_, state, _, _, _, resume, err := prepareClaudeCodeDirectories(root, w, temp, NewID(), groupNativeLane{isolated: true}, true)
	if err != nil || resume || state != filepath.Join(temp, "cc") {
		t.Fatalf("ephemeral state: %s %v %t", state, err, resume)
	}
	if info, err := os.Stat(state); err != nil || info.Mode().Perm() != 0700 {
		t.Fatal("ephemeral state not private")
	}
}

func TestClaudeCodeAcceptsOnlyMessages(t *testing.T) {
	var cfg integration.HarnessConfig
	cfg.Configuration.Harness = claudeCodeHarness
	for _, protocol := range []string{"anthropic_messages", "chat_completions", "openai_responses", "codex_local"} {
		cfg.Configuration.Protocol = protocol
		if (validateHarness(cfg) == nil) != (protocol == "anthropic_messages") {
			t.Fatalf("unexpected validation for %s", protocol)
		}
	}
}

func TestStartClaudeCodePreFlightMCPReadinessAndLazyRunner(t *testing.T) {
	// Put a stub "claude" on PATH that fails the test if spawned during blocked cases.
	binDir := t.TempDir()
	claudeStub := filepath.Join(binDir, "claude")
	if err := os.WriteFile(claudeStub, []byte("#!/bin/sh\necho unexpected-spawn >&2\nexit 99\n"), 0700); err != nil {
		t.Fatal(err)
	}
	t.Setenv("PATH", binDir+string(os.PathListSeparator)+os.Getenv("PATH"))

	var modelHits atomic.Int32
	modelSrv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		modelHits.Add(1)
		w.WriteHeader(http.StatusInternalServerError)
	}))
	defer modelSrv.Close()

	// Real MCPBridge listening on loopback.
	ln, err := net.Listen("tcp4", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	origin := "http://" + ln.Addr().String()
	bridge, err := codexlab.NewMCPBridge(origin, "", origin)
	if err != nil {
		t.Fatal(err)
	}
	srv := &http.Server{Handler: bridge}
	go func() {
		if err := srv.Serve(ln); err != nil && !errors.Is(err, http.ErrServerClosed) {
			t.Error(err)
		}
	}()
	defer func() { _ = srv.Close() }()

	newMockMCP := func(tools []string, status int) *httptest.Server {
		return httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			var req struct {
				ID     json.RawMessage
				Method string
			}
			if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
				t.Error(err)
				w.WriteHeader(http.StatusBadRequest)
				return
			}
			switch req.Method {
			case "initialize":
				w.Header().Set("Content-Type", "application/json")
				if err := json.NewEncoder(w).Encode(map[string]any{
					"jsonrpc": "2.0", "id": req.ID,
					"result": map[string]any{"protocolVersion": "2025-11-25", "capabilities": map[string]any{"tools": map[string]any{}}, "serverInfo": map[string]string{"name": "mock", "version": "1"}},
				}); err != nil {
					t.Error(err)
				}
			case "notifications/initialized":
				w.WriteHeader(http.StatusAccepted)
			case "tools/list":
				if status != http.StatusOK {
					w.WriteHeader(status)
					return
				}
				defs := make([]map[string]any, 0, len(tools))
				for _, name := range tools {
					defs = append(defs, map[string]any{"name": name, "description": name, "inputSchema": map[string]any{"type": "object"}})
				}
				w.Header().Set("Content-Type", "application/json")
				if err := json.NewEncoder(w).Encode(map[string]any{"jsonrpc": "2.0", "id": req.ID, "result": map[string]any{"tools": defs}}); err != nil {
					t.Error(err)
				}
			}
		}))
	}

	missingCard := newMockMCP([]string{"task_card_get"}, http.StatusOK)
	defer missingCard.Close()
	brokenBuiltin := newMockMCP(nil, http.StatusBadGateway)
	defer brokenBuiltin.Close()

	root := t.TempDir()
	worker := &Worker{Root: root, CodexMCP: bridge}
	work := repository.Work{WorkspaceID: NewID(), Assignment: repository.Assignment{SessionID: NewID()}}
	var cfg integration.HarnessConfig
	cfg.APIKey = "synthetic-only"
	cfg.Configuration.Harness = claudeCodeHarness
	cfg.Configuration.Protocol = "anthropic_messages"
	cfg.Configuration.ModelID = "claude-sonnet-4-6"
	cfg.Configuration.BaseURL = modelSrv.URL

	// 1. Unreachable required MCP fails before launching Claude Code.
	_, err = worker.startClaudeCode(t.Context(), work, cfg, filepath.Join(t.TempDir(), "rt1"), "", "inst", "", map[string]codexlab.MCPServer{
		"task_cards": {URL: "http://127.0.0.1:1/mcp", Tools: []string{"task_card_create"}, RequiredTool: "task_card_create"},
	}, groupNativeLane{}, true)
	if err == nil {
		t.Fatal("unreachable required MCP should fail")
	}

	// 2. Handoff task_cards missing task_card_submit_result returns ErrTaskCardMCPUnavailable.
	_, err = worker.startClaudeCode(t.Context(), work, cfg, filepath.Join(t.TempDir(), "rt2"), "", "inst", "", map[string]codexlab.MCPServer{
		"task_cards": {
			URL:           missingCard.URL + "/mcp",
			Tools:         []string{"task_card_get", "task_card_submit_result"},
			RequiredTools: []string{"task_card_get", "task_card_submit_result"},
		},
	}, groupNativeLane{}, true)
	if !errors.Is(err, codexlab.ErrTaskCardMCPUnavailable) {
		t.Fatalf("handoff missing tool: got %v, want ErrTaskCardMCPUnavailable", err)
	}

	// 3. Builtin discovery failure blocks start.
	_, err = worker.startClaudeCode(t.Context(), work, cfg, filepath.Join(t.TempDir(), "rt3"), "", "inst", "", map[string]codexlab.MCPServer{
		runnerMCPServer: {URL: brokenBuiltin.URL + "/mcp", Tools: claudeBuiltinNames, RequiredTool: "Read"},
	}, groupNativeLane{}, true)
	if err == nil {
		t.Fatal("broken builtin discovery should fail")
	}

	// 4. Builtin via chatToolBridge discovers Read without starting Runner, and broken optional plugin does not block.
	chatBridge, err := newChatToolBridge()
	if err != nil {
		t.Fatal(err)
	}
	defer chatBridge.close()
	var runnerStarted atomic.Bool
	phase := &chatToolPhase{
		ctx:         t.Context(),
		bearer:      NewID(),
		fileProfile: "claude",
		waitRunner: func(context.Context) (*integration.Runner, error) {
			runnerStarted.Store(true)
			return nil, errors.New("runner should not start during tools/list discovery")
		},
	}
	chatBridge.configure(phase)
	defer chatBridge.configure(nil)

	client, err := worker.startClaudeCode(t.Context(), work, cfg, filepath.Join(t.TempDir(), "rt4"), "", "inst", "", map[string]codexlab.MCPServer{
		runnerMCPServer: {
			URL:          chatBridge.url + "/",
			Headers:      map[string]string{"Authorization": "Bearer " + phase.bearer, runnerProfileHeader: "claude"},
			Tools:        claudeBuiltinNames,
			RequiredTool: "Read",
		},
		"plugin_optional": {URL: "http://127.0.0.1:1/mcp", Tools: []string{"opt_tool"}, AwaitTool: "opt_tool"},
	}, groupNativeLane{}, true)
	if err != nil {
		t.Fatalf("healthy builtin + broken optional should pass: %v", err)
	}
	_ = client.Close()
	if runnerStarted.Load() {
		t.Fatal("builtin discovery prematurely started Runner")
	}
	if modelHits.Load() != 0 {
		t.Fatalf("model received %d requests during pre-flight failures", modelHits.Load())
	}
}

type recordedEvent struct {
	kind   string
	fields map[string]any
}

type memoryEventSink struct {
	events []recordedEvent
}

func (m *memoryEventSink) Event(_ context.Context, _ repository.Work, _ repository.Turn, kind string, fields map[string]any) error {
	raw, err := json.Marshal(fields)
	if err != nil {
		return err
	}
	var copied map[string]any
	if err := json.Unmarshal(raw, &copied); err != nil {
		return err
	}
	m.events = append(m.events, recordedEvent{kind: kind, fields: copied})
	return nil
}

func TestEventWriterNormalizesClaudeCodeToolsAndRedactsPrivateReceipts(t *testing.T) {
	sink := &memoryEventSink{}
	w := &eventWriter{ctx: t.Context(), store: sink, tools: map[string]*toolState{}}

	// 1. Public Read event has unprefixed name + mcp/builtin source from ToolStarted.
	w.update(harness.Event{Kind: harness.ToolStarted, Tool: harness.ToolEvent{
		ID: "call-read", Name: "Read", NameKnown: true, SourceKind: "mcp", SourceName: "builtin",
		Args: map[string]any{"file_path": "brief.txt"}, ArgsKnown: true,
	}})
	w.update(harness.Event{Kind: harness.ToolFinished, Tool: harness.ToolEvent{
		ID: "call-read", Name: "Read", NameKnown: true, SourceKind: "mcp", SourceName: "builtin",
		Result: map[string]any{
			"content": []any{map[string]any{"type": "text", "text": "HELLO_BODY"}},
			"details": map[string]any{"server": "builtin", "tool": "Read"},
		},
		ResultKnown: true,
	}})

	// 2. Private confirmation and handoff tools keep normalized name/source and redact all input/output.
	for _, priv := range []struct {
		id, name string
		secret   string
	}{
		{"call-confirm", "task_card_confirmation_request", "SECRET_CONFIRM_RECEIPT"},
		{"call-handoff", "task_card_handoff", "SECRET_HANDOFF_RECEIPT"},
	} {
		w.update(harness.Event{Kind: harness.ToolStarted, Tool: harness.ToolEvent{
			ID: priv.id, Name: priv.name, NameKnown: true, SourceKind: "mcp", SourceName: "kiko_card_boundary",
			Args: map[string]any{"secret_arg": priv.secret}, ArgsKnown: true,
		}})
		w.update(harness.Event{Kind: harness.ToolFinished, Tool: harness.ToolEvent{
			ID: priv.id, Name: priv.name, NameKnown: true, SourceKind: "mcp", SourceName: "kiko_card_boundary",
			Result: map[string]any{
				"content":           []any{map[string]any{"type": "text", "text": priv.secret}},
				"structuredContent": map[string]any{"private_token": priv.secret},
				"details":           map[string]any{"server": "kiko_card_boundary", "tool": priv.name},
			},
			ResultKnown: true,
		}})
	}

	if len(sink.events) != 6 {
		t.Fatalf("expected 6 published events, got %d", len(sink.events))
	}
	readStart := sink.events[0]
	readSrc, _ := readStart.fields["source"].(map[string]any)
	if readStart.kind != "agent.tool_use" || readStart.fields["name"] != "Read" || readSrc["kind"] != "mcp" || readSrc["name"] != "builtin" {
		t.Fatalf("Read ToolStarted was not normalized from start: %#v", readStart.fields)
	}
	for i := 2; i < 6; i++ {
		ev := sink.events[i]
		src, _ := ev.fields["source"].(map[string]any)
		if src["kind"] != "mcp" || src["name"] != "kiko_card_boundary" {
			t.Fatalf("private tool %d lost mcp source: %#v", i, ev.fields)
		}
		if ev.fields["input_state"] != "unavailable" || ev.fields["output_state"] != "unavailable" || ev.fields["input"] != nil || ev.fields["output"] != nil {
			t.Fatalf("private tool %d leaked input/output: %#v", i, ev.fields)
		}
		raw, err := json.Marshal(ev.fields)
		if err != nil {
			t.Fatal(err)
		}
		if strings.Contains(string(raw), "SECRET_") {
			t.Fatalf("private secret appeared in public event %d: %s", i, raw)
		}
	}
}
