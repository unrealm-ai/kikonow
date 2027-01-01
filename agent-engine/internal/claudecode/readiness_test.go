package claudecode

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"os"
	"slices"
	"sync/atomic"
	"testing"
	"time"

	"github.com/unrealm-ai/kikonow/agent-engine/internal/harness"
)

func mockMCPServer(t *testing.T, tools func() ([]string, int)) *httptest.Server {
	t.Helper()
	return httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var req struct {
			ID     json.RawMessage
			Method string
		}
		if json.NewDecoder(r.Body).Decode(&req) != nil {
			w.WriteHeader(http.StatusBadRequest)
			return
		}
		switch req.Method {
		case "initialize":
			w.Header().Set("Content-Type", "application/json")
			checkFixtureIO(t, json.NewEncoder(w).Encode(map[string]any{
				"jsonrpc": "2.0", "id": req.ID,
				"result": map[string]any{
					"protocolVersion": "2025-11-25",
					"capabilities":    map[string]any{"tools": map[string]any{}},
					"serverInfo":      map[string]string{"name": "fixture", "version": "1"},
				},
			}))
		case "notifications/initialized":
			w.WriteHeader(http.StatusAccepted)
		case "tools/list":
			names, status := tools()
			if status != 0 && status != http.StatusOK {
				w.WriteHeader(status)
				return
			}
			defs := make([]map[string]any, 0, len(names))
			for _, name := range names {
				defs = append(defs, map[string]any{
					"name":        name,
					"description": "Fixture " + name,
					"inputSchema": map[string]any{"type": "object", "properties": map[string]any{}},
				})
			}
			w.Header().Set("Content-Type", "application/json")
			checkFixtureIO(t, json.NewEncoder(w).Encode(map[string]any{
				"jsonrpc": "2.0", "id": req.ID,
				"result": map[string]any{"tools": defs},
			}))
		default:
			w.WriteHeader(http.StatusBadRequest)
		}
	}))
}

func TestVerifyRequiredServersChecksRequiredAndSkipsOptional(t *testing.T) {
	okServer := mockMCPServer(t, func() ([]string, int) {
		return []string{"task_card_get", "task_card_submit_result"}, http.StatusOK
	})
	defer okServer.Close()

	missingToolServer := mockMCPServer(t, func() ([]string, int) {
		return []string{"task_card_get"}, http.StatusOK
	})
	defer missingToolServer.Close()

	failingServer := mockMCPServer(t, func() ([]string, int) {
		return nil, http.StatusBadGateway
	})
	defer failingServer.Close()

	// Optional broken server must not block when required servers are healthy.
	err := VerifyRequiredServers(t.Context(), map[string]Server{
		"task_cards": {Type: "http", URL: okServer.URL, Required: []string{"task_card_get", "task_card_submit_result"}},
		"plugin_opt": {Type: "http", URL: "http://127.0.0.1:1/mcp"},
	})
	if err != nil {
		t.Fatalf("optional failure blocked turn: %v", err)
	}

	// Missing required tool fails with MissingMCPServerError naming the server.
	err = VerifyRequiredServers(t.Context(), map[string]Server{
		"task_cards": {Type: "http", URL: missingToolServer.URL, Required: []string{"task_card_get", "task_card_submit_result"}},
	})
	if missing, ok := errors.AsType[*MissingMCPServerError](err); !ok || missing.Server != "task_cards" {
		t.Fatalf("missing tool: got %v", err)
	}

	// Unreachable or 502 required server fails.
	for name, endpoint := range map[string]string{"unreachable": "http://127.0.0.1:1/mcp", "bad_gateway": failingServer.URL} {
		t.Run(name, func(t *testing.T) {
			err := VerifyRequiredServers(t.Context(), map[string]Server{
				"builtin": {Type: "http", URL: endpoint, Required: []string{"Read"}},
			})
			if m, ok := errors.AsType[*MissingMCPServerError](err); !ok || m.Server != "builtin" {
				t.Fatalf("%s: got %v", name, err)
			}
		})
	}
}

func TestPinnedClaudeNativeMCPReadinessAndToolCatalogue(t *testing.T) {
	bin := os.Getenv("KIKO_TEST_CLAUDE")
	if bin == "" {
		t.Skip("set KIKO_TEST_CLAUDE to validate pinned Claude Code MCP loading")
	}

	// 1. Healthy required servers + broken optional plugin: model sees exact required tools.
	t.Run("healthy_required_with_broken_optional", func(t *testing.T) {
		builtinSrv := mockMCPServer(t, func() ([]string, int) {
			return []string{"Read", "bash_start"}, http.StatusOK
		})
		defer builtinSrv.Close()
		cardsSrv := mockMCPServer(t, func() ([]string, int) {
			return []string{"task_card_get", "task_card_submit_result"}, http.StatusOK
		})
		defer cardsSrv.Close()

		var modelTools []string
		upstream := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			var in struct {
				Model string
				Tools []struct{ Name string }
			}
			if json.NewDecoder(r.Body).Decode(&in) != nil {
				w.WriteHeader(http.StatusBadRequest)
				return
			}
			for _, tool := range in.Tools {
				modelTools = append(modelTools, tool.Name)
			}
			w.Header().Set("Content-Type", "text/event-stream")
			sse := func(ev, data string) { writeFixtureEvent(t, w, "event: %s\ndata: %s\n\n", ev, data) }
			sse("message_start", `{"type":"message_start","message":{"id":"msg_ok","type":"message","role":"assistant","model":"claude-sonnet-4-6","content":[],"usage":{"input_tokens":5,"output_tokens":0}}}`)
			sse("content_block_start", `{"type":"content_block_start","index":0,"content_block":{"type":"text","text":""}}`)
			sse("content_block_delta", `{"type":"content_block_delta","index":0,"delta":{"type":"text_delta","text":"READY_OK"}}`)
			sse("content_block_stop", `{"type":"content_block_stop","index":0}`)
			sse("message_delta", `{"type":"message_delta","delta":{"stop_reason":"end_turn"},"usage":{"output_tokens":2}}`)
			sse("message_stop", `{"type":"message_stop"}`)
		}))
		defer upstream.Close()

		servers := map[string]Server{
			"builtin":    {Type: "http", URL: builtinSrv.URL, Required: []string{"Read"}},
			"task_cards": {Type: "http", URL: cardsSrv.URL, Required: []string{"task_card_get", "task_card_submit_result"}},
			"plugin_opt": {Type: "http", URL: "http://127.0.0.1:1/mcp"},
		}
		if err := VerifyRequiredServers(t.Context(), servers); err != nil {
			t.Fatalf("pre-flight probe failed: %v", err)
		}
		dir := t.TempDir()
		ctx, cancel := context.WithTimeout(t.Context(), 20*time.Second)
		defer cancel()
		c := New(Config{
			Command: bin, Work: dir, Home: dir, State: dir, Scratch: dir,
			Model: "claude-sonnet-4-6", ID: sessionID, Key: "synthetic-only", BaseURL: upstream.URL,
			Servers: servers,
			Tools: []string{
				"mcp__builtin__Read", "mcp__builtin__bash_start",
				"mcp__task_cards__task_card_get", "mcp__task_cards__task_card_submit_result",
			},
		})
		defer func() { _ = c.Close() }()
		ans, err := c.RunTurn(ctx, "hello", nil, nil)
		if err != nil || ans != "READY_OK" {
			t.Fatalf("native run failed: ans=%q err=%v", ans, err)
		}
		slices.Sort(modelTools)
		want := []string{
			"mcp__builtin__Read", "mcp__builtin__bash_start",
			"mcp__task_cards__task_card_get", "mcp__task_cards__task_card_submit_result",
		}
		if !slices.Equal(modelTools, want) {
			t.Fatalf("model tools = %v, want %v", modelTools, want)
		}
	})

	// 2. Engine probe succeeds on first tools/list, then native CC sees a missing tool in init.
	t.Run("native_init_rejects_missing_tool_after_probe_passes", func(t *testing.T) {
		var listCount atomic.Int32
		flaky := mockMCPServer(t, func() ([]string, int) {
			if listCount.Add(1) == 1 {
				return []string{"task_card_get", "task_card_submit_result"}, http.StatusOK
			}
			return []string{"task_card_get"}, http.StatusOK
		})
		defer flaky.Close()

		var emitted atomic.Int32
		upstream := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			w.Header().Set("Content-Type", "text/event-stream")
			sse := func(ev, data string) { writeFixtureEvent(t, w, "event: %s\ndata: %s\n\n", ev, data) }
			sse("message_start", `{"type":"message_start","message":{"id":"msg_late","type":"message","role":"assistant","model":"claude-sonnet-4-6","content":[],"usage":{"input_tokens":5,"output_tokens":0}}}`)
			sse("content_block_start", `{"type":"content_block_start","index":0,"content_block":{"type":"text","text":""}}`)
			sse("content_block_delta", `{"type":"content_block_delta","index":0,"delta":{"type":"text_delta","text":"SHOULD_NOT_EMIT"}}`)
			sse("content_block_stop", `{"type":"content_block_stop","index":0}`)
			sse("message_delta", `{"type":"message_delta","delta":{"stop_reason":"end_turn"},"usage":{"output_tokens":2}}`)
			sse("message_stop", `{"type":"message_stop"}`)
		}))
		defer upstream.Close()

		servers := map[string]Server{
			"task_cards": {Type: "http", URL: flaky.URL, Required: []string{"task_card_get", "task_card_submit_result"}},
		}
		if err := VerifyRequiredServers(t.Context(), servers); err != nil {
			t.Fatalf("first probe should pass: %v", err)
		}
		dir := t.TempDir()
		ctx, cancel := context.WithTimeout(t.Context(), 20*time.Second)
		defer cancel()
		c := New(Config{
			Command: bin, Work: dir, Home: dir, State: dir, Scratch: dir,
			Model: "claude-sonnet-4-6", ID: sessionID, Key: "synthetic-only", BaseURL: upstream.URL,
			Servers: servers,
			Tools:   []string{"mcp__task_cards__task_card_get", "mcp__task_cards__task_card_submit_result"},
		})
		defer func() { _ = c.Close() }()
		accepted := false
		_, err := c.RunTurn(ctx, "hello", func() { accepted = true }, func(harness.Event) { emitted.Add(1) })
		if missing, ok := errors.AsType[*MissingMCPServerError](err); !ok || missing.Server != "task_cards" {
			t.Fatalf("expected MissingMCPServerError for task_cards, got %v", err)
		}
		if accepted || emitted.Load() != 0 {
			t.Fatalf("native init failure should reject before admitting turn: accepted=%t emitted=%d", accepted, emitted.Load())
		}
	})
}
