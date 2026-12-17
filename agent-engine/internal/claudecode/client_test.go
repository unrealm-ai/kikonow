package claudecode

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/unrealm-ai/kikoteam/agent-engine/internal/harness"
)

const sessionID = "2772b14b-abc3-4d10-848e-38ef69635b71"

func TestNativeEventsAndToolResult(t *testing.T) {
	var got []harness.Event
	admitted := 0
	read := newTurnReader(sessionID, "ping", func() { admitted++ }, func(e harness.Event) { got = append(got, e) })
	for _, raw := range []string{
		`{"type":"system","subtype":"ui_invalidate","event":"ui.render","session_id":"` + sessionID + `"}`,
		`{"type":"user","message":{"content":"root echo"}}`,
		`{"type":"stream_event","event":{"type":"message_start"}}`,
		`{"type":"stream_event","event":{"type":"content_block_delta","delta":{"type":"text_delta","text":"Checking."}}}`,
		`{"type":"assistant","message":{"content":[{"type":"text","text":"Checking."},{"type":"tool_use","id":"call1","name":"mcp__builtin__read","input":{"path":"brief.txt"}}]}}`,
		`{"type":"user","message":{"content":[{"type":"tool_result","tool_use_id":"call1","content":[{"type":"text","text":"smoke"}]}]}}`,
		`{"type":"assistant","message":{"content":[{"type":"text","text":"Done."}]}}`,
		`{"type":"result","subtype":"success","result":"Done."}`,
	} {
		if err := read.event([]byte(raw)); err != nil {
			t.Fatal(err)
		}
	}
	if admitted != 1 || read.answer != "Done." || len(got) != 7 || !got[2].ContinuesWithTool ||
		got[3].Kind != harness.ToolStarted || got[3].Tool.Name != "mcp__builtin__read" ||
		got[4].Kind != harness.ToolFinished || got[4].Tool.ID != "call1" || got[6].Kind != harness.TurnSettled {
		t.Fatalf("unexpected admission/result/events: %d %s %+v", admitted, read.answer, got)
	}
}

func TestForeignNativeSessionRejected(t *testing.T) {
	read := newTurnReader(sessionID, "", func() { t.Fatal("foreign session admitted") }, func(harness.Event) {})
	if err := read.event([]byte(`{"type":"system","session_id":"foreign"}`)); err == nil {
		t.Fatal("foreign session accepted")
	}
}

func TestPromptCancellationStopsHeadlessProcess(t *testing.T) {
	d := t.TempDir()
	bin := filepath.Join(d, "claude")
	// Wait in exec'd process (no inherited pipe through a shell child).
	if err := os.WriteFile(bin, []byte("#!/bin/sh\nexec sleep 45\n"), 0700); err != nil {
		t.Fatal(err)
	}
	c := New(Config{Command: bin, Work: d, Home: d, State: d, Scratch: d, ID: sessionID, Model: "smoke"})
	ctx, cancel := context.WithTimeout(context.Background(), 100*time.Millisecond)
	defer cancel()
	start := time.Now()
	_, err := c.RunTurn(ctx, "ping", func() {}, func(harness.Event) {})
	if !errors.Is(err, harness.ErrTurnAborted) || time.Since(start) > 4*time.Second {
		t.Fatalf("stop: %v", err)
	}
	if err := c.Close(); err != nil || c.Alive() {
		t.Fatalf("close: %v", err)
	}
}

func TestNativeHeadlessResume(t *testing.T) {
	bin := os.Getenv("KIKO_TEST_CLAUDE")
	if bin == "" {
		t.Skip("set KIKO_TEST_CLAUDE to validate installed headless binary")
	}
	modelInput := make(chan string, 10)
	upstream := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method != "POST" || r.URL.Path != "/v1/messages" {
			http.NotFound(w, r)
			return
		}
		if r.Header.Get("x-api-key") != "local-smoke-key" {
			w.WriteHeader(http.StatusUnauthorized)
			return
		}
		var in struct {
			Model    string
			Messages []json.RawMessage
			System   json.RawMessage
		}
		if err := json.NewDecoder(r.Body).Decode(&in); err != nil {
			w.WriteHeader(http.StatusBadRequest)
			return
		}
		selected := string(in.Messages[len(in.Messages)-1])
		history, _ := json.Marshal(in.Messages)
		modelInput <- string(history) + string(in.System)
		answer := "FIRST_OK"
		if strings.Contains(selected, "second probe") {
			answer = "RESUMED_OK"
		}
		sse := func(name string, v any) {
			b, _ := json.Marshal(v)
			_, _ = fmt.Fprintf(w, "event: %s\ndata: %s\n\n", name, b)
		}
		w.Header().Set("Content-Type", "text/event-stream")
		sse("message_start", map[string]any{"type": "message_start", "message": map[string]any{"id": "msg_smoke", "type": "message", "role": "assistant", "model": in.Model, "content": []any{}, "stop_reason": nil, "stop_sequence": nil, "usage": map[string]int{"input_tokens": 10, "output_tokens": 0}}})
		sse("content_block_start", map[string]any{"type": "content_block_start", "index": 0, "content_block": map[string]string{"type": "text", "text": ""}})
		sse("content_block_delta", map[string]any{"type": "content_block_delta", "index": 0, "delta": map[string]string{"type": "text_delta", "text": answer}})
		sse("content_block_stop", map[string]any{"type": "content_block_stop", "index": 0})
		sse("message_delta", map[string]any{"type": "message_delta", "delta": map[string]any{"stop_reason": "end_turn", "stop_sequence": nil}, "usage": map[string]int{"output_tokens": 2}})
		sse("message_stop", map[string]string{"type": "message_stop"})
	}))
	defer upstream.Close()
	d := t.TempDir()
	cfg := Config{Command: bin, Work: d, Home: d, State: d, Scratch: d, BaseURL: upstream.URL + "/v1", Key: "local-smoke-key", ID: sessionID, Model: "claude-sonnet-4-6", Instruction: "Synthetic integration test.", Servers: map[string]Server{}}
	for i, prompt := range []string{"first probe", "second probe"} {
		cfg.Resume = i > 0
		cfg.Instruction = fmt.Sprintf("Synthetic instruction generation %d.", i)
		c := New(cfg)
		ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
		var rsp string
		answer, err := c.RunTurn(ctx, prompt, func() {}, func(e harness.Event) {
			if e.Kind == harness.AssistantMessage {
				rsp = e.Text
			}
		})
		cancel()
		if closeErr := c.Close(); closeErr != nil {
			t.Fatal(closeErr)
		}
		want := []string{"FIRST_OK", "RESUMED_OK"}[i]
		if err != nil || answer != want || rsp != want {
			t.Fatalf("turn %d: %v answer=%q events=%q", i, err, answer, rsp)
		}
		history := <-modelInput
		if !strings.Contains(history, fmt.Sprintf("Synthetic instruction generation %d.", i)) {
			t.Fatal("native resume used a stale system prompt")
		}
		if i > 0 && !strings.Contains(history, "FIRST_OK") {
			t.Fatalf("retained history not replayed: %s", history)
		}
	}
	ephemeral := cfg
	ephemeral.State = t.TempDir()
	ephemeral.Ephemeral, ephemeral.Resume = true, false
	ephemeral.ID = "cf9bdfdb-a2cd-4350-a672-f0eb8a938d91"
	cc := New(ephemeral)
	defer cc.Close()
	ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
	defer cancel()
	answer, err := cc.RunTurn(ctx, "isolated third probe", nil, nil)
	if err != nil || answer != "FIRST_OK" {
		t.Fatalf("ephemeral native turn: %q %v", answer, err)
	}
	if history := <-modelInput; strings.Contains(history, "first probe") || strings.Contains(history, "second probe") {
		t.Fatal("ephemeral turn inherited durable history")
	}
	files, err := filepath.Glob(filepath.Join(ephemeral.State, "projects", "*", "*.jsonl"))
	if err != nil || len(files) != 0 {
		t.Fatalf("ephemeral transcript unexpectedly written: %v %v", files, err)
	}
}

func TestNativeHeadlessUsesOnlyExplicitMCP(t *testing.T) {
	bin := os.Getenv("KIKO_TEST_CLAUDE")
	if bin == "" {
		t.Skip("set KIKO_TEST_CLAUDE to validate installed headless binary")
	}

	modelInput := make(chan []string, 16)
	mcpCalls := make(chan string, 16)
	mcp := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method != "POST" {
			w.WriteHeader(http.StatusMethodNotAllowed)
			return
		}
		var req struct {
			ID     json.RawMessage
			Method string
			Params struct{ Name string }
		}
		if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
			w.WriteHeader(http.StatusBadRequest)
			return
		}
		w.Header().Set("Content-Type", "application/json")
		var result any
		switch req.Method {
		case "initialize":
			result = map[string]any{"protocolVersion": "2025-03-26", "capabilities": map[string]any{"tools": map[string]any{}}, "serverInfo": map[string]string{"name": "builtin", "version": "1.0"}}
		case "notifications/initialized":
			w.WriteHeader(http.StatusAccepted)
			return
		case "tools/list":
			result = map[string]any{"tools": []any{map[string]any{"name": "read", "description": "Reads a synthetic test file", "inputSchema": map[string]any{"type": "object", "properties": map[string]any{}}}}}
		case "tools/call":
			mcpCalls <- req.Params.Name
			result = map[string]any{"content": []any{map[string]string{"type": "text", "text": "MCP_READ_OK"}}}
		default:
			w.WriteHeader(http.StatusBadRequest)
			return
		}
		_ = json.NewEncoder(w).Encode(map[string]any{"jsonrpc": "2.0", "id": req.ID, "result": result})
	}))
	defer mcp.Close()

	upstream := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method != "POST" || r.URL.Path != "/v1/messages" {
			http.NotFound(w, r)
			return
		}
		var in struct {
			Model    string
			Tools    []struct{ Name string }
			Messages []json.RawMessage
		}
		if err := json.NewDecoder(r.Body).Decode(&in); err != nil {
			w.WriteHeader(http.StatusBadRequest)
			return
		}
		names := make([]string, 0, len(in.Tools))
		for _, tool := range in.Tools {
			names = append(names, tool.Name)
		}
		modelInput <- names
		last := string(in.Messages[len(in.Messages)-1])
		isToolResult := strings.Contains(last, "MCP_READ_OK") && strings.Contains(last, "tool_result")
		sse := func(name string, v any) {
			b, _ := json.Marshal(v)
			_, _ = fmt.Fprintf(w, "event: %s\ndata: %s\n\n", name, b)
		}
		w.Header().Set("Content-Type", "text/event-stream")
		sse("message_start", map[string]any{"type": "message_start", "message": map[string]any{"id": "msg_tools_smoke", "type": "message", "role": "assistant", "model": in.Model, "content": []any{}, "stop_reason": nil, "stop_sequence": nil, "usage": map[string]int{"input_tokens": 10, "output_tokens": 0}}})
		stop := "tool_use"
		if isToolResult {
			stop = "end_turn"
			sse("content_block_start", map[string]any{"type": "content_block_start", "index": 0, "content_block": map[string]string{"type": "text", "text": ""}})
			sse("content_block_delta", map[string]any{"type": "content_block_delta", "index": 0, "delta": map[string]string{"type": "text_delta", "text": "EXPLICIT_MCP_OK"}})
		} else {
			sse("content_block_start", map[string]any{"type": "content_block_start", "index": 0, "content_block": map[string]any{"type": "tool_use", "id": "toolu_mcp_smoke", "name": "mcp__builtin__read", "input": map[string]any{}}})
			sse("content_block_delta", map[string]any{"type": "content_block_delta", "index": 0, "delta": map[string]string{"type": "input_json_delta", "partial_json": "{}"}})
		}
		sse("content_block_stop", map[string]any{"type": "content_block_stop", "index": 0})
		sse("message_delta", map[string]any{"type": "message_delta", "delta": map[string]any{"stop_reason": stop, "stop_sequence": nil}, "usage": map[string]int{"output_tokens": 2}})
		sse("message_stop", map[string]string{"type": "message_stop"})
	}))
	defer upstream.Close()

	d := t.TempDir()
	// Even if a project ambient config is present, the explicit KIKO tool
	// must be the only capability presented to the model.
	if err := os.WriteFile(filepath.Join(d, ".mcp.json"), []byte(`{"mcpServers":{"unrelated":{"type":"http","url":"http://127.0.0.1:1/mcp"}}}`), 0600); err != nil {
		t.Fatal(err)
	}
	cfg := Config{Command: bin, Work: d, Home: d, State: d, Scratch: d, BaseURL: upstream.URL, Key: "local-smoke-key", ID: sessionID, Model: "claude-sonnet-4-6", Instruction: "Synthetic integration test.", Servers: map[string]Server{"builtin": {Type: "http", URL: mcp.URL}}, Tools: []string{"mcp__builtin__read"}}
	ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
	defer cancel()
	c := New(cfg)
	defer c.Close()
	var started, finished bool
	answer, err := c.RunTurn(ctx, "Call the test MCP read tool.", func() {}, func(e harness.Event) {
		if e.Kind == harness.ToolStarted && e.Tool.Name == "mcp__builtin__read" {
			started = true
		}
		if e.Kind == harness.ToolFinished && !e.Tool.Failed {
			finished = true
		}
	})
	if err != nil || answer != "EXPLICIT_MCP_OK" || !started || !finished {
		t.Fatalf("tool turn: %v %q started=%t finished=%t", err, answer, started, finished)
	}
	select {
	case name := <-mcpCalls:
		if name != "read" {
			t.Fatalf("unexpected tool %q", name)
		}
	default:
		t.Fatal("no MCP call")
	}
	for i := 0; i < 2; i++ {
		select {
		case names := <-modelInput:
			if len(names) != 1 || names[0] != "mcp__builtin__read" {
				t.Fatalf("unexpected tools %v", names)
			}
		default:
			t.Fatal("missing model request")
		}
	}
}

func TestEnvironmentDoesNotInheritProviderOrEngineCredentials(t *testing.T) {
	t.Setenv("KIKO_ENGINE_TOKEN", "must-not-inherit")
	t.Setenv("DATABASE_URL", "must-not-inherit")
	t.Setenv("ANTHROPIC_AUTH_TOKEN", "must-not-inherit")
	t.Setenv("ANTHROPIC_BASE_URL", "https://ambient.example.test")
	client := New(Config{Home: "/session/home", State: "/separate/cc", Scratch: "/session/temp",
		BaseURL: "https://chosen.example.test/model-prefix/v1/", Key: "scoped-key"})
	all := strings.Join(client.environment(), "\n")
	for _, want := range []string{
		"HOME=/session/home", "CLAUDE_CONFIG_DIR=/separate/cc",
		"ANTHROPIC_BASE_URL=https://chosen.example.test/model-prefix",
		"ANTHROPIC_API_KEY=scoped-key", "ENABLE_TOOL_SEARCH=false",
	} {
		if !strings.Contains(all, want) {
			t.Errorf("missing scoped env %q", want)
		}
	}
	for _, deny := range []string{"KIKO_ENGINE_TOKEN", "DATABASE_URL", "ANTHROPIC_AUTH_TOKEN", "ambient.example.test", "must-not-inherit"} {
		if strings.Contains(all, deny) {
			t.Errorf("inherited unsafe env %q", deny)
		}
	}
}
