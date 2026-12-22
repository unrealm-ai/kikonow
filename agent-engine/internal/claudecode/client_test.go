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
		got[3].Kind != harness.ToolStarted || got[3].Tool.Name != "read" || got[3].Tool.SourceKind != "mcp" || got[3].Tool.SourceName != "builtin" ||
		got[4].Kind != harness.ToolFinished || got[4].Tool.ID != "call1" || got[4].Tool.Name != "read" || got[4].Tool.SourceKind != "mcp" || got[4].Tool.SourceName != "builtin" || got[6].Kind != harness.TurnSettled {
		t.Fatalf("unexpected admission/result/events: %d %s %+v", admitted, read.answer, got)
	}
	res, ok := got[4].Tool.Result.(map[string]any)
	if !ok {
		t.Fatalf("expected normalized tool result map, got %#v", got[4].Tool.Result)
	}
	details, _ := res["details"].(map[string]any)
	if details["server"] != "builtin" || details["tool"] != "read" {
		t.Fatalf("unexpected tool details: %#v", details)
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
		history := marshalFixtureJSON(t, in.Messages)
		modelInput <- string(history) + string(in.System)
		answer := "FIRST_OK"
		if strings.Contains(selected, "second probe") {
			answer = "RESUMED_OK"
		}
		sse := func(name string, v any) {
			b := marshalFixtureJSON(t, v)
			writeFixtureEvent(t, w, "event: %s\ndata: %s\n\n", name, b)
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
		if i > 0 {
			if !strings.Contains(history, "FIRST_OK") {
				t.Fatalf("retained history not replayed: %s", history)
			}
			if strings.Contains(history, "Synthetic instruction generation 0.") {
				t.Fatal("the first invocation's instructions leaked into the resumed turn")
			}
		}
	}
	ephemeral := cfg
	ephemeral.State = t.TempDir()
	ephemeral.Ephemeral, ephemeral.Resume = true, false
	ephemeral.ID = "cf9bdfdb-a2cd-4350-a672-f0eb8a938d91"
	cc := New(ephemeral)
	defer func() { _ = cc.Close() }()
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
		checkFixtureIO(t, json.NewEncoder(w).Encode(map[string]any{"jsonrpc": "2.0", "id": req.ID, "result": result}))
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
			b := marshalFixtureJSON(t, v)
			writeFixtureEvent(t, w, "event: %s\ndata: %s\n\n", name, b)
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
	defer func() { _ = c.Close() }()
	var started, finished bool
	var finishedResult map[string]any
	answer, err := c.RunTurn(ctx, "Call the test MCP read tool.", func() {}, func(e harness.Event) {
		if e.Kind == harness.ToolStarted && e.Tool.Name == "read" && e.Tool.SourceKind == "mcp" && e.Tool.SourceName == "builtin" {
			started = true
		}
		if e.Kind == harness.ToolFinished && !e.Tool.Failed && e.Tool.Name == "read" && e.Tool.SourceKind == "mcp" && e.Tool.SourceName == "builtin" {
			finished = true
			finishedResult, _ = e.Tool.Result.(map[string]any)
		}
	})
	if err != nil || answer != "EXPLICIT_MCP_OK" || !started || !finished {
		t.Fatalf("tool turn: %v %q started=%t finished=%t", err, answer, started, finished)
	}
	details, _ := finishedResult["details"].(map[string]any)
	if details["server"] != "builtin" || details["tool"] != "read" {
		t.Fatalf("unexpected normalized result details: %#v", finishedResult)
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

func TestEnvironmentForwardsProxyAndProtectsLocalMCPBridge(t *testing.T) {
	t.Setenv("LANG", "en_US.UTF-8")
	t.Setenv("TZ", "UTC")
	t.Setenv("HTTPS_PROXY", "http://corp-proxy.example.test:8080")
	t.Setenv("http_proxy", "http://corp-proxy.example.test:8080")
	t.Setenv("NO_PROXY", "internal.example.test,localhost")
	t.Setenv("no_proxy", "")
	client := New(Config{
		Home: "/session/home", State: "/separate/cc", Scratch: "/session/temp",
		BaseURL: "https://chosen.example.test/v1", Key: "scoped-key",
		Servers: map[string]Server{
			"builtin": {Type: "http", URL: "http://127.0.0.1:41234/mcp/builtin"},
			"bridge":  {Type: "http", URL: "http://bridge.internal:41234/mcp/other"},
		},
	})
	envMap := map[string]string{}
	for _, entry := range client.environment() {
		if k, v, ok := strings.Cut(entry, "="); ok {
			envMap[k] = v
		}
	}
	for k, want := range map[string]string{
		"LANG":        "en_US.UTF-8",
		"TZ":          "UTC",
		"HTTPS_PROXY": "http://corp-proxy.example.test:8080",
		"http_proxy":  "http://corp-proxy.example.test:8080",
	} {
		if envMap[k] != want {
			t.Errorf("env %s = %q, want %q", k, envMap[k], want)
		}
	}
	for _, key := range []string{"NO_PROXY", "no_proxy"} {
		got := envMap[key]
		for _, required := range []string{"internal.example.test", "localhost", "127.0.0.1", "::1", "bridge.internal"} {
			if !strings.Contains(","+got+",", ","+required+",") {
				t.Errorf("%s=%q missing %q", key, got, required)
			}
		}
		if strings.Count(got, "localhost") != 1 {
			t.Errorf("%s=%q duplicated localhost", key, got)
		}
	}
}

func TestToolEventsNormalizeStructuredContentErrorsAndOrigins(t *testing.T) {
	var got []harness.Event
	read := newTurnReader(sessionID, "inspect", func() {}, func(e harness.Event) { got = append(got, e) })
	read.origins, read.servers = configuredToolOrigins(map[string]Server{
		"builtin":         {Tools: []string{"Read", "bash_start"}},
		"plugin__custom":  {Tools: []string{"nested__op"}},
		"task_delegation": {Tools: []string{"task_card_start_sub_session", "send_task_detail_link"}},
	})
	for _, raw := range []string{
		`{"type":"assistant","message":{"content":[{"type":"tool_use","id":"t_read","name":"mcp__builtin__Read","input":{"file_path":"notes.txt"}}]},"tool_use_meta":[{"id":"t_read","server_display_name":"builtin","tool_name":"Read"}]}`,
		`{"type":"user","message":{"content":[{"type":"tool_result","tool_use_id":"t_read","content":[{"type":"text","text":"Error: literal file line"}]}]},"tool_use_result":[{"type":"text","text":"Error: literal file line"}]}`,
		`{"type":"assistant","message":{"content":[{"type":"tool_use","id":"t_bash_run","name":"mcp__builtin__bash_start","input":{"command":"sleep 30"}}]}}`,
		`{"type":"user","message":{"content":[{"type":"tool_result","tool_use_id":"t_bash_run","content":"{\"state\":\"running\",\"process_id\":\"p1\"}"}]},"tool_use_result":{"content":"{\"state\":\"running\",\"process_id\":\"p1\"}","structuredContent":{"state":"running","process_id":"p1","chunks":[{"stream":"stdout","text":"running\n"}]}}}`,
		`{"type":"assistant","message":{"content":[{"type":"tool_use","id":"t_bash_err","name":"mcp__builtin__bash_start","input":{"command":"bad"}}]}}`,
		`{"type":"user","message":{"content":[{"type":"tool_result","tool_use_id":"t_bash_err","content":"Unknown error","is_error":true}]},"tool_use_result":"Error: Unknown error"}`,
		`{"type":"assistant","message":{"content":[{"type":"tool_use","id":"t_plugin","name":"mcp__plugin__custom__nested__op","input":{}}]}}`,
		`{"type":"user","message":{"content":[{"type":"tool_result","tool_use_id":"t_plugin","content":"ok"}]}}`,
	} {
		if err := read.event([]byte(raw)); err != nil {
			t.Fatal(err)
		}
	}
	byID := map[string]map[harness.EventKind]harness.ToolEvent{}
	for _, e := range got {
		if e.Kind != harness.ToolStarted && e.Kind != harness.ToolFinished {
			continue
		}
		if byID[e.Tool.ID] == nil {
			byID[e.Tool.ID] = map[harness.EventKind]harness.ToolEvent{}
		}
		byID[e.Tool.ID][e.Kind] = e.Tool
	}
	// Read with literal "Error:" text must stay succeeded (never guess failure from text).
	readEnd := byID["t_read"][harness.ToolFinished]
	if readEnd.Failed || readEnd.Name != "Read" || readEnd.SourceKind != "mcp" || readEnd.SourceName != "builtin" {
		t.Fatalf("unexpected Read finished: %+v", readEnd)
	}
	readRes := readEnd.Result.(map[string]any)
	if _, hasErr := readRes["isError"]; hasErr {
		t.Fatalf("plain text Error: must not set isError: %#v", readRes)
	}
	// Running bash keeps structuredContent and wraps string content as text block.
	runEnd := byID["t_bash_run"][harness.ToolFinished]
	runRes := runEnd.Result.(map[string]any)
	sc, _ := runRes["structuredContent"].(map[string]any)
	if runEnd.Failed || sc["state"] != "running" || sc["process_id"] != "p1" {
		t.Fatalf("running bash lost structuredContent: %#v", runRes)
	}
	blocks, _ := runRes["content"].([]any)
	if len(blocks) != 1 {
		t.Fatalf("expected wrapped text block, got %#v", runRes["content"])
	}
	// MCP error preserves is_error flag.
	errEnd := byID["t_bash_err"][harness.ToolFinished]
	errRes := errEnd.Result.(map[string]any)
	if !errEnd.Failed || errRes["isError"] != true {
		t.Fatalf("expected MCP error flag: %+v %#v", errEnd, errRes)
	}
	// Double underscores in server and tool names resolve via configured origins.
	pluginStart := byID["t_plugin"][harness.ToolStarted]
	pluginEnd := byID["t_plugin"][harness.ToolFinished]
	if pluginStart.Name != "nested__op" || pluginStart.SourceName != "plugin__custom" ||
		pluginEnd.Name != "nested__op" || pluginEnd.SourceName != "plugin__custom" {
		t.Fatalf("double-underscore origin mismatch: start=%+v end=%+v", pluginStart, pluginEnd)
	}
}

func TestPinnedClaudeToolEventsPreserveBodyBashStateDelegationAndDelivery(t *testing.T) {
	bin := os.Getenv("KIKO_TEST_CLAUDE")
	if bin == "" {
		t.Skip("set KIKO_TEST_CLAUDE to validate installed headless binary")
	}

	builtinSrv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var req struct {
			ID     json.RawMessage `json:"id"`
			Method string          `json:"method"`
			Params struct {
				Name      string         `json:"name"`
				Arguments map[string]any `json:"arguments"`
			} `json:"params"`
		}
		if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
			w.WriteHeader(http.StatusBadRequest)
			return
		}
		if req.Method == "notifications/initialized" {
			w.WriteHeader(http.StatusAccepted)
			return
		}
		w.Header().Set("Content-Type", "application/json")
		var result any
		switch req.Method {
		case "initialize":
			result = map[string]any{"protocolVersion": "2025-11-25", "capabilities": map[string]any{"tools": map[string]any{}}, "serverInfo": map[string]string{"name": "builtin", "version": "1.0"}}
		case "tools/list":
			result = map[string]any{"tools": []any{
				map[string]any{"name": "Read", "description": "Read file", "inputSchema": map[string]any{"type": "object", "properties": map[string]any{"file_path": map[string]any{"type": "string"}}}},
				map[string]any{"name": "bash_start", "description": "Start bash", "inputSchema": map[string]any{"type": "object", "properties": map[string]any{"mode": map[string]any{"type": "string"}}}},
			}}
		case "tools/call":
			switch req.Params.Name {
			case "Read":
				result = map[string]any{"content": []any{map[string]string{"type": "text", "text": "README_BODY_LINE_1"}}}
			case "bash_start":
				switch req.Params.Arguments["mode"] {
				case "running":
					result = map[string]any{"content": []any{}, "structuredContent": map[string]any{"state": "running", "process_id": "bg-1", "chunks": []any{map[string]any{"stream": "stdout", "text": "still going\n"}}}}
				case "nonzero":
					result = map[string]any{"content": []any{}, "structuredContent": map[string]any{"state": "exited", "exit_code": 2, "chunks": []any{map[string]any{"stream": "stderr", "text": "boom\n"}}}}
				default:
					result = map[string]any{"content": []any{map[string]string{"type": "text", "text": "spawn blocked"}}, "isError": true}
				}
			}
		}
		checkFixtureIO(t, json.NewEncoder(w).Encode(map[string]any{"jsonrpc": "2.0", "id": req.ID, "result": result}))
	}))
	defer builtinSrv.Close()

	delegationSrv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var req struct {
			ID     json.RawMessage `json:"id"`
			Method string          `json:"method"`
			Params struct{ Name string }
		}
		if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
			w.WriteHeader(http.StatusBadRequest)
			return
		}
		if req.Method == "notifications/initialized" {
			w.WriteHeader(http.StatusAccepted)
			return
		}
		w.Header().Set("Content-Type", "application/json")
		var result any
		switch req.Method {
		case "initialize":
			result = map[string]any{"protocolVersion": "2025-11-25", "capabilities": map[string]any{"tools": map[string]any{}}, "serverInfo": map[string]string{"name": "task_delegation", "version": "1.0"}}
		case "tools/list":
			result = map[string]any{"tools": []any{
				map[string]any{"name": "task_card_start_sub_session", "description": "Delegate", "inputSchema": map[string]any{"type": "object", "properties": map[string]any{}}},
				map[string]any{"name": "send_task_detail_link", "description": "Send link", "inputSchema": map[string]any{"type": "object", "properties": map[string]any{}}},
			}}
		case "tools/call":
			switch req.Params.Name {
			case "task_card_start_sub_session":
				sc := map[string]any{"accepted": true, "task_id": "22222222-2222-4222-8222-222222222222", "sub_session_id": "11111111-1111-4111-8111-111111111111"}
				raw := marshalFixtureJSON(t, sc)
				result = map[string]any{"content": []any{map[string]string{"type": "text", "text": string(raw)}}, "structuredContent": sc}
			case "send_task_detail_link":
				sc := map[string]any{"status": "queued", "task_id": "22222222-2222-4222-8222-222222222222"}
				raw := marshalFixtureJSON(t, sc)
				result = map[string]any{"content": []any{map[string]string{"type": "text", "text": string(raw)}}, "structuredContent": sc}
			}
		}
		checkFixtureIO(t, json.NewEncoder(w).Encode(map[string]any{"jsonrpc": "2.0", "id": req.ID, "result": result}))
	}))
	defer delegationSrv.Close()

	calls := 0
	upstream := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var in struct{ Model string }
		if err := json.NewDecoder(r.Body).Decode(&in); err != nil {
			t.Error(err)
			w.WriteHeader(http.StatusBadRequest)
			return
		}
		calls++
		sse := func(name string, v any) {
			b := marshalFixtureJSON(t, v)
			writeFixtureEvent(t, w, "event: %s\ndata: %s\n\n", name, b)
		}
		w.Header().Set("Content-Type", "text/event-stream")
		sse("message_start", map[string]any{"type": "message_start", "message": map[string]any{"id": fmt.Sprintf("msg_%d", calls), "type": "message", "role": "assistant", "model": in.Model, "content": []any{}, "stop_reason": nil, "usage": map[string]int{"input_tokens": 10, "output_tokens": 0}}})
		if calls == 1 {
			invocations := []struct {
				id, name, args string
			}{
				{"toolu_read", "mcp__builtin__Read", `{"file_path":"README.md"}`},
				{"toolu_run", "mcp__builtin__bash_start", `{"mode":"running"}`},
				{"toolu_nz", "mcp__builtin__bash_start", `{"mode":"nonzero"}`},
				{"toolu_err", "mcp__builtin__bash_start", `{"mode":"error"}`},
				{"toolu_del", "mcp__task_delegation__task_card_start_sub_session", `{}`},
				{"toolu_link", "mcp__task_delegation__send_task_detail_link", `{}`},
			}
			for i, inv := range invocations {
				sse("content_block_start", map[string]any{"type": "content_block_start", "index": i, "content_block": map[string]any{"type": "tool_use", "id": inv.id, "name": inv.name, "input": map[string]any{}}})
				sse("content_block_delta", map[string]any{"type": "content_block_delta", "index": i, "delta": map[string]string{"type": "input_json_delta", "partial_json": inv.args}})
				sse("content_block_stop", map[string]any{"type": "content_block_stop", "index": i})
			}
			sse("message_delta", map[string]any{"type": "message_delta", "delta": map[string]any{"stop_reason": "tool_use"}, "usage": map[string]int{"output_tokens": 10}})
			sse("message_stop", map[string]string{"type": "message_stop"})
			return
		}
		sse("content_block_start", map[string]any{"type": "content_block_start", "index": 0, "content_block": map[string]string{"type": "text", "text": ""}})
		sse("content_block_delta", map[string]any{"type": "content_block_delta", "index": 0, "delta": map[string]string{"type": "text_delta", "text": "ALL_EVENTS_OK"}})
		sse("content_block_stop", map[string]any{"type": "content_block_stop", "index": 0})
		sse("message_delta", map[string]any{"type": "message_delta", "delta": map[string]any{"stop_reason": "end_turn"}, "usage": map[string]int{"output_tokens": 2}})
		sse("message_stop", map[string]string{"type": "message_stop"})
	}))
	defer upstream.Close()

	d := t.TempDir()
	cfg := Config{
		Command: bin, Work: d, Home: d, State: d, Scratch: d,
		BaseURL: upstream.URL, Key: "local-smoke-key", ID: sessionID, Model: "claude-sonnet-4-6",
		Instruction: "Synthetic tool event test.",
		Servers: map[string]Server{
			"builtin":         {Type: "http", URL: builtinSrv.URL, Tools: []string{"Read", "bash_start"}, Required: []string{"Read"}},
			"task_delegation": {Type: "http", URL: delegationSrv.URL, Tools: []string{"task_card_start_sub_session", "send_task_detail_link"}},
		},
		Tools: []string{
			"mcp__builtin__Read", "mcp__builtin__bash_start",
			"mcp__task_delegation__task_card_start_sub_session", "mcp__task_delegation__send_task_detail_link",
		},
	}
	c := New(cfg)
	defer func() { _ = c.Close() }()
	ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
	defer cancel()

	starts := map[string]harness.ToolEvent{}
	finishes := map[string]harness.ToolEvent{}
	answer, err := c.RunTurn(ctx, "run synthetic tools", nil, func(e harness.Event) {
		switch e.Kind {
		case harness.ToolStarted:
			starts[e.Tool.ID] = e.Tool
		case harness.ToolFinished:
			finishes[e.Tool.ID] = e.Tool
		}
	})
	if err != nil || answer != "ALL_EVENTS_OK" {
		t.Fatalf("pinned CC turn failed: answer=%q err=%v", answer, err)
	}

	expectOrigin := func(id, server, tool string) {
		t.Helper()
		s, ok := starts[id]
		if !ok || s.Name != tool || s.SourceKind != "mcp" || s.SourceName != server {
			t.Fatalf("%s ToolStarted mismatch: %+v", id, s)
		}
		f, ok := finishes[id]
		if !ok || f.Name != tool || f.SourceKind != "mcp" || f.SourceName != server {
			t.Fatalf("%s ToolFinished mismatch: %+v", id, f)
		}
		res, _ := f.Result.(map[string]any)
		details, _ := res["details"].(map[string]any)
		if details["server"] != server || details["tool"] != tool {
			t.Fatalf("%s details mismatch: %#v", id, res)
		}
	}

	expectOrigin("toolu_read", "builtin", "Read")
	readRes := finishes["toolu_read"].Result.(map[string]any)
	if raw := marshalFixtureJSON(t, readRes["content"]); !strings.Contains(string(raw), "README_BODY_LINE_1") {
		t.Fatalf("Read missing body: %#v", readRes)
	}

	expectOrigin("toolu_run", "builtin", "bash_start")
	if sc, _ := finishes["toolu_run"].Result.(map[string]any)["structuredContent"].(map[string]any); finishes["toolu_run"].Failed || sc["state"] != "running" {
		t.Fatalf("running bash mismatch: %+v", finishes["toolu_run"])
	}

	expectOrigin("toolu_nz", "builtin", "bash_start")
	if sc, _ := finishes["toolu_nz"].Result.(map[string]any)["structuredContent"].(map[string]any); finishes["toolu_nz"].Failed || sc["exit_code"] != float64(2) {
		t.Fatalf("non-zero bash mismatch: %+v", finishes["toolu_nz"])
	}

	expectOrigin("toolu_err", "builtin", "bash_start")
	if !finishes["toolu_err"].Failed || finishes["toolu_err"].Result.(map[string]any)["isError"] != true {
		t.Fatalf("error bash mismatch: %+v", finishes["toolu_err"])
	}

	expectOrigin("toolu_del", "task_delegation", "task_card_start_sub_session")
	if sc, _ := finishes["toolu_del"].Result.(map[string]any)["structuredContent"].(map[string]any); sc["accepted"] != true || sc["task_id"] != "22222222-2222-4222-8222-222222222222" {
		t.Fatalf("delegation structuredContent mismatch: %+v", finishes["toolu_del"])
	}

	expectOrigin("toolu_link", "task_delegation", "send_task_detail_link")
	if sc, _ := finishes["toolu_link"].Result.(map[string]any)["structuredContent"].(map[string]any); sc["status"] != "queued" {
		t.Fatalf("delivery link structuredContent mismatch: %+v", finishes["toolu_link"])
	}
}

func TestMultiBlockIntermediateAndMaxTokensParsing(t *testing.T) {
	t.Run("split_text_and_tool_use_emits_intermediate_before_tool", func(t *testing.T) {
		var got []harness.Event
		read := newTurnReader(sessionID, "check", func() {}, func(e harness.Event) { got = append(got, e) })
		for _, raw := range []string{
			`{"type":"stream_event","event":{"type":"message_start"}}`,
			`{"type":"stream_event","event":{"type":"content_block_delta","delta":{"type":"text_delta","text":"Checking file first."}}}`,
			`{"type":"assistant","message":{"id":"msg_1","stop_reason":null,"content":[{"type":"text","text":"Checking file first."}]}}`,
			`{"type":"assistant","message":{"id":"msg_1","stop_reason":null,"content":[{"type":"tool_use","id":"call1","name":"mcp__builtin__Read","input":{"file_path":"a.txt"}}]}}`,
			`{"type":"stream_event","event":{"type":"message_delta","delta":{"stop_reason":"tool_use"}}}`,
			`{"type":"stream_event","event":{"type":"message_stop"}}`,
			`{"type":"user","message":{"content":[{"type":"tool_result","tool_use_id":"call1","content":[{"type":"text","text":"BODY"}]}]}}`,
			`{"type":"stream_event","event":{"type":"message_start"}}`,
			`{"type":"assistant","message":{"id":"msg_2","stop_reason":null,"content":[{"type":"text","text":"Final reply."}]}}`,
			`{"type":"stream_event","event":{"type":"message_delta","delta":{"stop_reason":"end_turn"}}}`,
			`{"type":"stream_event","event":{"type":"message_stop"}}`,
			`{"type":"result","subtype":"success","is_error":false,"stop_reason":"end_turn","result":"Final reply."}`,
		} {
			if err := read.event([]byte(raw)); err != nil {
				t.Fatal(err)
			}
		}
		var msgIdx, toolIdx, finalIdx = -1, -1, -1
		for i, e := range got {
			if e.Kind == harness.AssistantMessage && e.Text == "Checking file first." {
				msgIdx = i
				if !e.ContinuesWithTool {
					t.Fatalf("intermediate text missing ContinuesWithTool: %+v", e)
				}
			}
			if e.Kind == harness.ToolStarted && e.Tool.ID == "call1" {
				toolIdx = i
			}
			if e.Kind == harness.AssistantMessage && e.Text == "Final reply." {
				finalIdx = i
				if e.ContinuesWithTool {
					t.Fatalf("final reply unexpectedly marked ContinuesWithTool: %+v", e)
				}
			}
		}
		if msgIdx < 0 || toolIdx < 0 || finalIdx < 0 || msgIdx >= toolIdx || toolIdx >= finalIdx {
			t.Fatalf("unexpected event order msg=%d tool=%d final=%d events=%+v", msgIdx, toolIdx, finalIdx, got)
		}
	})

	t.Run("max_tokens_suppresses_synthetic_error_and_reports_truncated", func(t *testing.T) {
		var messages []string
		read := newTurnReader(sessionID, "long", func() {}, func(e harness.Event) {
			if e.Kind == harness.AssistantMessage {
				messages = append(messages, e.Text)
			}
		})
		for _, raw := range []string{
			`{"type":"stream_event","event":{"type":"message_start"}}`,
			`{"type":"assistant","message":{"id":"msg_1","stop_reason":null,"content":[{"type":"text","text":"partial output"}]}}`,
			`{"type":"stream_event","event":{"type":"message_delta","delta":{"stop_reason":"max_tokens"}}}`,
			`{"type":"stream_event","event":{"type":"message_stop"}}`,
			`{"type":"assistant","is_api_error_message":true,"api_error":"max_output_tokens","error":"max_output_tokens","message":{"id":"syn_1","model":"<synthetic>","stop_reason":"stop_sequence","content":[{"type":"text","text":"API Error: Claude's response exceeded the 32000 output token maximum."}]}}`,
			`{"type":"result","subtype":"success","is_error":true,"api_error":"max_output_tokens","stop_reason":"stop_sequence","result":"API Error: exceeded"}`,
		} {
			if err := read.event([]byte(raw)); err != nil {
				t.Fatal(err)
			}
		}
		if !errors.Is(read.terminalErr, harness.ErrOutputTruncated) {
			t.Fatalf("expected ErrOutputTruncated, got %v", read.terminalErr)
		}
		for _, m := range messages {
			if strings.Contains(m, "API Error") {
				t.Fatalf("synthetic API Error leaked as assistant message: %v", messages)
			}
		}
	})

	t.Run("max_tokens_recovered_by_continuation_succeeds", func(t *testing.T) {
		read := newTurnReader(sessionID, "long", func() {}, func(harness.Event) {})
		for _, raw := range []string{
			`{"type":"stream_event","event":{"type":"message_start"}}`,
			`{"type":"assistant","message":{"id":"msg_1","stop_reason":null,"content":[{"type":"text","text":"part 1"}]}}`,
			`{"type":"stream_event","event":{"type":"message_delta","delta":{"stop_reason":"max_tokens"}}}`,
			`{"type":"stream_event","event":{"type":"message_stop"}}`,
			`{"type":"stream_event","event":{"type":"message_start"}}`,
			`{"type":"assistant","message":{"id":"msg_2","stop_reason":null,"content":[{"type":"text","text":"part 2"}]}}`,
			`{"type":"stream_event","event":{"type":"message_delta","delta":{"stop_reason":"end_turn"}}}`,
			`{"type":"stream_event","event":{"type":"message_stop"}}`,
			`{"type":"result","subtype":"success","is_error":false,"stop_reason":"end_turn","result":"part 2"}`,
		} {
			if err := read.event([]byte(raw)); err != nil {
				t.Fatal(err)
			}
		}
		if read.terminalErr != nil || !read.result || read.answer != "part 2" {
			t.Fatalf("recovered continuation failed: err=%v result=%t answer=%q", read.terminalErr, read.result, read.answer)
		}
	})
}

func TestPinnedClaudeMultiBlockIntermediateAndMaxTokens(t *testing.T) {
	bin := os.Getenv("KIKO_TEST_CLAUDE")
	if bin == "" {
		t.Skip("set KIKO_TEST_CLAUDE to validate installed headless binary")
	}

	mcpSrv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var req struct {
			ID     json.RawMessage `json:"id"`
			Method string          `json:"method"`
		}
		if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
			t.Error(err)
			w.WriteHeader(http.StatusBadRequest)
			return
		}
		if req.Method == "notifications/initialized" {
			w.WriteHeader(http.StatusAccepted)
			return
		}
		w.Header().Set("Content-Type", "application/json")
		var result any
		switch req.Method {
		case "initialize":
			result = map[string]any{"protocolVersion": "2025-11-25", "capabilities": map[string]any{"tools": map[string]any{}}, "serverInfo": map[string]string{"name": "builtin", "version": "1.0"}}
		case "tools/list":
			result = map[string]any{"tools": []any{map[string]any{"name": "Read", "description": "Read", "inputSchema": map[string]any{"type": "object", "properties": map[string]any{}}}}}
		case "tools/call":
			result = map[string]any{"content": []any{map[string]string{"type": "text", "text": "FILE_OK"}}}
		}
		checkFixtureIO(t, json.NewEncoder(w).Encode(map[string]any{"jsonrpc": "2.0", "id": req.ID, "result": result}))
	}))
	defer mcpSrv.Close()

	runScenario := func(t *testing.T, mode string) (string, []harness.Event, error) {
		t.Helper()
		hits := 0
		upstream := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			var in struct{ Model string }
			if err := json.NewDecoder(r.Body).Decode(&in); err != nil {
				t.Error(err)
				w.WriteHeader(http.StatusBadRequest)
				return
			}
			hits++
			sse := func(name string, v any) {
				b := marshalFixtureJSON(t, v)
				writeFixtureEvent(t, w, "event: %s\ndata: %s\n\n", name, b)
			}
			w.Header().Set("Content-Type", "text/event-stream")
			sse("message_start", map[string]any{"type": "message_start", "message": map[string]any{"id": fmt.Sprintf("msg_%d", hits), "type": "message", "role": "assistant", "model": in.Model, "content": []any{}, "stop_reason": nil, "usage": map[string]int{"input_tokens": 10, "output_tokens": 0}}})
			switch {
			case mode == "multiblock" && hits == 1:
				sse("content_block_start", map[string]any{"type": "content_block_start", "index": 0, "content_block": map[string]string{"type": "text", "text": ""}})
				sse("content_block_delta", map[string]any{"type": "content_block_delta", "index": 0, "delta": map[string]string{"type": "text_delta", "text": "Checking file first."}})
				sse("content_block_stop", map[string]any{"type": "content_block_stop", "index": 0})
				sse("content_block_start", map[string]any{"type": "content_block_start", "index": 1, "content_block": map[string]any{"type": "tool_use", "id": "toolu_mb", "name": "mcp__builtin__Read", "input": map[string]any{}}})
				sse("content_block_delta", map[string]any{"type": "content_block_delta", "index": 1, "delta": map[string]string{"type": "input_json_delta", "partial_json": "{}"}})
				sse("content_block_stop", map[string]any{"type": "content_block_stop", "index": 1})
				sse("message_delta", map[string]any{"type": "message_delta", "delta": map[string]any{"stop_reason": "tool_use"}, "usage": map[string]int{"output_tokens": 5}})
			case mode == "max_tokens" || (mode == "recovered" && hits == 1):
				sse("content_block_start", map[string]any{"type": "content_block_start", "index": 0, "content_block": map[string]string{"type": "text", "text": ""}})
				sse("content_block_delta", map[string]any{"type": "content_block_delta", "index": 0, "delta": map[string]string{"type": "text_delta", "text": "PARTIAL_CHUNK"}})
				sse("content_block_stop", map[string]any{"type": "content_block_stop", "index": 0})
				sse("message_delta", map[string]any{"type": "message_delta", "delta": map[string]any{"stop_reason": "max_tokens"}, "usage": map[string]int{"output_tokens": 5}})
			default:
				sse("content_block_start", map[string]any{"type": "content_block_start", "index": 0, "content_block": map[string]string{"type": "text", "text": ""}})
				sse("content_block_delta", map[string]any{"type": "content_block_delta", "index": 0, "delta": map[string]string{"type": "text_delta", "text": "FINAL_AFTER_TOOL"}})
				sse("content_block_stop", map[string]any{"type": "content_block_stop", "index": 0})
				sse("message_delta", map[string]any{"type": "message_delta", "delta": map[string]any{"stop_reason": "end_turn"}, "usage": map[string]int{"output_tokens": 2}})
			}
			sse("message_stop", map[string]string{"type": "message_stop"})
		}))
		defer upstream.Close()
		d := t.TempDir()
		c := New(Config{
			Command: bin, Work: d, Home: d, State: d, Scratch: d,
			BaseURL: upstream.URL, Key: "local-smoke-key", ID: sessionID, Model: "claude-sonnet-4-6",
			Instruction: "Synthetic test.", Ephemeral: true,
			Servers: map[string]Server{"builtin": {Type: "http", URL: mcpSrv.URL, Tools: []string{"Read"}, Required: []string{"Read"}}},
			Tools:   []string{"mcp__builtin__Read"},
		})
		defer func() { _ = c.Close() }()
		ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
		defer cancel()
		var events []harness.Event
		answer, err := c.RunTurn(ctx, "run "+mode, nil, func(e harness.Event) { events = append(events, e) })
		return answer, events, err
	}

	t.Run("multiblock_intermediate", func(t *testing.T) {
		answer, events, err := runScenario(t, "multiblock")
		if err != nil || answer != "FINAL_AFTER_TOOL" {
			t.Fatalf("multiblock turn failed: answer=%q err=%v", answer, err)
		}
		var interIdx, toolIdx, finalIdx = -1, -1, -1
		for i, e := range events {
			if e.Kind == harness.AssistantMessage && e.Text == "Checking file first." {
				interIdx = i
				if !e.ContinuesWithTool {
					t.Fatalf("pinned CC intermediate reply lost ContinuesWithTool: %+v", e)
				}
			}
			if e.Kind == harness.ToolStarted && e.Tool.Name == "Read" {
				toolIdx = i
			}
			if e.Kind == harness.AssistantMessage && e.Text == "FINAL_AFTER_TOOL" {
				finalIdx = i
				if e.ContinuesWithTool {
					t.Fatalf("pinned CC final reply unexpectedly marked ContinuesWithTool: %+v", e)
				}
			}
		}
		if interIdx < 0 || toolIdx < 0 || finalIdx < 0 || interIdx >= toolIdx || toolIdx >= finalIdx {
			t.Fatalf("unexpected pinned CC event order inter=%d tool=%d final=%d events=%+v", interIdx, toolIdx, finalIdx, events)
		}
	})

	t.Run("max_tokens_exhausted", func(t *testing.T) {
		_, events, err := runScenario(t, "max_tokens")
		if !errors.Is(err, harness.ErrOutputTruncated) {
			t.Fatalf("expected ErrOutputTruncated from pinned CC, got %v", err)
		}
		for _, e := range events {
			if e.Kind == harness.AssistantMessage && (strings.Contains(e.Text, "API Error") || strings.Contains(e.Text, "CLAUDE_CODE_MAX_OUTPUT_TOKENS")) {
				t.Fatalf("synthetic max_output_tokens error leaked as assistant message: %+v", e)
			}
		}
	})

	t.Run("max_tokens_recovered", func(t *testing.T) {
		answer, _, err := runScenario(t, "recovered")
		if err != nil || answer != "FINAL_AFTER_TOOL" {
			t.Fatalf("recovered continuation failed: answer=%q err=%v", answer, err)
		}
	})
}

func checkFixtureIO(t *testing.T, err error) {
	t.Helper()
	if err != nil {
		t.Error(err)
	}
}

func marshalFixtureJSON(t *testing.T, value any) []byte {
	t.Helper()
	body, err := json.Marshal(value)
	checkFixtureIO(t, err)
	return body
}

func writeFixtureEvent(t *testing.T, w http.ResponseWriter, format string, args ...any) {
	t.Helper()
	_, err := fmt.Fprintf(w, format, args...)
	checkFixtureIO(t, err)
}
