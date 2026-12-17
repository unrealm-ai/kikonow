package claudecode

import (
	"bufio"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"github.com/unrealm-ai/kikoteam/agent-engine/internal/harness"
	"net/http"
	"net/http/httptest"
	"os"
	"os/exec"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"
)

// This tests the native streaming interface, not Client.Steer: the production
// adapter uses the KIKO queue until it can safely guarantee input disposition.
func TestPinnedClaudeStreamingInputBoundaries(t *testing.T) {
	bin := os.Getenv("KIKO_TEST_CLAUDE")
	if bin == "" {
		t.Skip("set KIKO_TEST_CLAUDE to validate the native stream-json interface")
	}
	for _, toolBusy := range []bool{false, true} {
		t.Run(map[bool]string{false: "generation_queues_next_turn", true: "mcp_tool_boundary_steers"}[toolBusy], func(t *testing.T) {
			const next = "STEER_PROBE_FROM_KIKO"
			const nextID = "24140ac0-00cf-4c99-a03b-d2fa12d1af9f"
			ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
			defer cancel()
			busy, release := make(chan struct{}, 1), make(chan struct{}, 1)
			inputs := make(chan json.RawMessage, 8)
			hold := func() {
				busy <- struct{}{}
				select {
				case <-release:
				case <-ctx.Done():
				}
			}
			mcp := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				if r.Method != http.MethodPost {
					w.WriteHeader(http.StatusMethodNotAllowed)
					return
				}
				var q struct {
					ID     json.RawMessage
					Method string
				}
				if json.NewDecoder(r.Body).Decode(&q) != nil {
					w.WriteHeader(http.StatusBadRequest)
					return
				}
				var result string
				switch q.Method {
				case "initialize":
					result = `{"protocolVersion":"2025-03-26","capabilities":{"tools":{}},"serverInfo":{"name":"probe","version":"1"}}`
				case "tools/list":
					result = `{"tools":[{"name":"read","description":"Reads fixture","inputSchema":{"type":"object","properties":{}}}]}`
				case "tools/call":
					hold()
					result = `{"content":[{"type":"text","text":"PROBE_TOOL_RESULT"}]}`
				default:
					w.WriteHeader(http.StatusAccepted)
					return
				}
				w.Header().Set("Content-Type", "application/json")
				writeFixtureEvent(t, w, `{"jsonrpc":"2.0","id":%s,"result":%s}`, q.ID, result)
			}))
			defer mcp.Close()
			var calls atomic.Int32
			upstream := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				if r.URL.Path != "/v1/messages" {
					http.NotFound(w, r)
					return
				}
				var q struct{ Messages json.RawMessage }
				if json.NewDecoder(r.Body).Decode(&q) != nil {
					w.WriteHeader(http.StatusBadRequest)
					return
				}
				i := calls.Add(1)
				inputs <- q.Messages
				w.Header().Set("Content-Type", "text/event-stream")
				sse := func(event, payload string) {
					writeFixtureEvent(t, w, "event: %s\ndata: %s\n\n", event, payload)
					w.(http.Flusher).Flush()
				}
				sse("message_start", fmt.Sprintf(`{"type":"message_start","message":{"id":"msg_%d","type":"message","role":"assistant","model":"claude-sonnet-4-6","content":[],"usage":{"input_tokens":1,"output_tokens":0}}}`, i))
				if i == 1 && !toolBusy {
					hold()
				}
				stop := "end_turn"
				if i == 1 && toolBusy {
					stop = "tool_use"
					sse("content_block_start", `{"type":"content_block_start","index":0,"content_block":{"type":"tool_use","id":"toolu_1","name":"mcp__builtin__read","input":{}}}`)
					sse("content_block_delta", `{"type":"content_block_delta","index":0,"delta":{"type":"input_json_delta","partial_json":"{}"}}`)
				} else {
					sse("content_block_start", `{"type":"content_block_start","index":0,"content_block":{"type":"text","text":""}}`)
					sse("content_block_delta", `{"type":"content_block_delta","index":0,"delta":{"type":"text_delta","text":"ANSWER"}}`)
				}
				sse("content_block_stop", `{"type":"content_block_stop","index":0}`)
				sse("message_delta", fmt.Sprintf(`{"type":"message_delta","delta":{"stop_reason":%q},"usage":{"output_tokens":2}}`, stop))
				sse("message_stop", `{"type":"message_stop"}`)
			}))
			defer upstream.Close()
			dir := t.TempDir()
			client := New(Config{Command: bin, Work: dir, Home: dir, State: dir, Scratch: dir,
				Model: "claude-sonnet-4-6", ID: sessionID, Key: "synthetic-only", BaseURL: upstream.URL,
				Servers: map[string]Server{"builtin": {Type: "http", URL: mcp.URL}}, Tools: []string{"mcp__builtin__read"}})
			args, err := client.args(dir)
			if err != nil {
				t.Fatal(err)
			}
			cmd := exec.CommandContext(ctx, bin, append(args, "--input-format", "stream-json", "--replay-user-messages")...)
			cmd.Dir, cmd.Env = dir, client.environment()
			in, err := cmd.StdinPipe()
			if err != nil {
				t.Fatal(err)
			}
			out, err := cmd.StdoutPipe()
			if err != nil {
				t.Fatal(err)
			}
			if err := cmd.Start(); err != nil {
				t.Fatal(err)
			}
			defer func() {
				cancel()
				_ = cmd.Wait() //nolint:errcheck // Reap the canceled fixture, whose exit status is immaterial.
			}()
			send := func(id, text string) error {
				return json.NewEncoder(in).Encode(map[string]any{"type": "user", "uuid": id, "session_id": sessionID,
					"message": map[string]string{"role": "user", "content": text}, "parent_tool_use_id": nil})
			}
			if err := send("dcde42cb-3ede-482a-9d1e-26caabb0f160", "ROOT_PROBE"); err != nil {
				t.Fatal(err)
			}
			select {
			case <-busy:
			case <-ctx.Done():
				t.Fatal("native fixture never became busy")
			}
			if err := send(nextID, next); err != nil {
				t.Fatal(err)
			}
			scan := bufio.NewScanner(out)
			scan.Buffer(make([]byte, 64<<10), 4<<20)
			started, queued, results := false, false, 0
			for scan.Scan() {
				var event struct {
					Type, State, Subtype string
					CommandUUID          string `json:"command_uuid"`
				}
				if err := json.Unmarshal(scan.Bytes(), &event); err != nil {
					t.Fatal(err)
				}
				if event.Type == "command_lifecycle" && event.CommandUUID == nextID {
					switch event.State {
					case "queued":
						queued = true
						release <- struct{}{}
					case "started":
						started = true
					}
				}
				if event.Type != "result" {
					continue
				}
				results++
				if event.Subtype != "success" {
					t.Fatalf("unexpected result: %s", event.Subtype)
				}
				if results == 1 && (!queued || started != toolBusy) {
					t.Fatalf("first result: steer queued=%t started=%t; tool busy=%t", queued, started, toolBusy)
				}
				if toolBusy || results == 2 {
					break
				}
			}
			if results != map[bool]int{false: 2, true: 1}[toolBusy] {
				t.Fatalf("unexpected native result count: %d", results)
			}
			var first, second json.RawMessage
			select {
			case first = <-inputs:
			default:
				t.Fatal("no first model request")
			}
			select {
			case second = <-inputs:
			default:
				t.Fatal("no second model request")
			}
			if strings.Contains(string(first), next) || !strings.Contains(string(second), next) ||
				strings.Contains(string(second), "PROBE_TOOL_RESULT") != toolBusy ||
				strings.Contains(string(second), "while you were working") != toolBusy {
				t.Fatal("unexpected location of the steering input in the provider transcript")
			}
		})
	}
}

func TestClaudeSteerReceiptRequiresNativeUUIDAndProviderAdmission(t *testing.T) {
	s := &streamInput{next: &nativeSteer{id: "target", text: "identical text", ack: make(chan struct{}, 1)}}
	emitted := 0
	record := func(e harness.Event) {
		if e.Kind != harness.UserMessage || !e.UserTextKnown || e.Text != "identical text" {
			t.Errorf("unexpected event %#v", e)
		}
		emitted++
	}
	s.lifecycle(packet{CommandUUID: "other", State: "started"})
	s.admit(record)
	s.lifecycle(packet{CommandUUID: "target", State: "queued"})
	s.admit(record)
	if emitted != 0 {
		t.Fatal("queue or wrong UUID incorrectly committed input")
	}
	s.lifecycle(packet{CommandUUID: "target", State: "started"})
	s.admit(record)
	s.admit(record)
	if emitted != 1 {
		t.Fatalf("admission receipt emitted %d times", emitted)
	}
}

func TestClaudeSteerFallbackRequiresExplicitEvidence(t *testing.T) {
	for _, p := range []struct {
		name         string
		initial      *nativeSteer
		result, want bool
	}{
		{"not started with healthy first-result ledger", &nativeSteer{text: "unstarted"}, true, true},
		{"started but no model receipt", &nativeSteer{text: "unknown", started: true}, true, false},
		{"missing root ledger", &nativeSteer{text: "unknown"}, false, false},
	} {
		t.Run(p.name, func(t *testing.T) {
			s := &streamInput{next: p.initial, resultHasReceipts: p.result}
			s.collectUnstarted()
			if (len(s.removed) == 1) != p.want {
				t.Fatalf("unexpected requeue proof %#v", s.removed)
			}
		})
	}
}

type stubToolSteering struct {
	mu     sync.Mutex
	active int
}

func (s *stubToolSteering) Available() bool {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.active > 0
}

func (s *stubToolSteering) Hold() func() {
	s.mu.Lock()
	if s.active == 0 {
		s.mu.Unlock()
		return nil
	}
	return s.mu.Unlock
}

func (s *stubToolSteering) enter() func() {
	s.mu.Lock()
	s.active++
	s.mu.Unlock()
	return func() {
		s.mu.Lock()
		s.active--
		s.mu.Unlock()
	}
}

func TestClaudeSteerSeparatesClosedWindowFromStoppedTurnAndUnackedWrite(t *testing.T) {
	win := &stubToolSteering{}
	r, w, err := os.Pipe()
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = r.Close() }()
	defer func() { _ = w.Close() }()

	c := New(Config{ID: sessionID, ToolSteering: win})
	c.stream = &streamInput{file: w, session: sessionID}

	// Closed window returns ErrSteerWindowClosed without touching stdin.
	if _, err := c.Steer(t.Context(), "missed"); !errors.Is(err, harness.ErrSteerWindowClosed) {
		t.Fatalf("closed window: got %v, want ErrSteerWindowClosed", err)
	}

	// Open window with stopped stream returns ErrSteerNotAdmitted.
	leave := win.enter()
	c.stream.stopped = true
	if _, err := c.Steer(t.Context(), "after-stop"); !errors.Is(err, harness.ErrSteerNotAdmitted) {
		t.Fatalf("stopped stream: got %v, want ErrSteerNotAdmitted", err)
	}
	c.stream.stopped = false

	// Written to stdin without ACK still returns "queued", never ErrSteerWindowClosed.
	ctx, cancel := context.WithTimeout(t.Context(), 50*time.Millisecond)
	defer cancel()
	disp, err := c.Steer(ctx, "written-no-ack")
	leave()
	if err != nil || disp != "queued" {
		t.Fatalf("unacked write: disp=%q err=%v", disp, err)
	}
	buf := make([]byte, 4096)
	n, err := r.Read(buf)
	if err != nil || !strings.Contains(string(buf[:n]), "written-no-ack") {
		t.Fatalf("stdin missing written steer: n=%d err=%v", n, err)
	}
}

func TestPinnedClaudeSteerRetriesLaterToolWindowOrNextTurn(t *testing.T) {
	bin := os.Getenv("KIKO_TEST_CLAUDE")
	if bin == "" {
		t.Skip("set KIKO_TEST_CLAUDE to validate pinned Claude Code steering windows")
	}
	for _, hasSecondTool := range []bool{true, false} {
		t.Run(map[bool]string{true: "missed_short_tool_then_long_tool", false: "missed_short_tool_then_next_turn"}[hasSecondTool], func(t *testing.T) {
			const steerText = "STEER_AFTER_SHORT_RACE"
			ctx, cancel := context.WithTimeout(t.Context(), 25*time.Second)
			defer cancel()
			win := &stubToolSteering{}
			shortDone := make(chan struct{})
			longEntered, longRelease := make(chan struct{}, 1), make(chan struct{}, 1)
			var steerCalls atomic.Int32
			mcp := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				var q struct {
					ID     json.RawMessage
					Method string
					Params struct{ Name string }
				}
				if json.NewDecoder(r.Body).Decode(&q) != nil {
					w.WriteHeader(http.StatusBadRequest)
					return
				}
				var result any
				switch q.Method {
				case "initialize":
					result = map[string]any{"protocolVersion": "2025-03-26", "capabilities": map[string]any{"tools": map[string]any{}}, "serverInfo": map[string]string{"name": "builtin", "version": "1"}}
				case "tools/list":
					result = map[string]any{"tools": []any{
						map[string]any{"name": "Read", "description": "Short read", "inputSchema": map[string]any{"type": "object", "properties": map[string]any{}}},
						map[string]any{"name": "bash_start", "description": "Long bash", "inputSchema": map[string]any{"type": "object", "properties": map[string]any{}}},
					}}
				case "tools/call":
					leave := win.enter()
					if q.Params.Name == "Read" {
						// Return immediately so the race misses this window.
						leave()
						close(shortDone)
						result = map[string]any{"content": []any{map[string]string{"type": "text", "text": "SHORT_OK"}}}
					} else {
						longEntered <- struct{}{}
						select {
						case <-longRelease:
						case <-ctx.Done():
						}
						leave()
						result = map[string]any{"content": []any{map[string]string{"type": "text", "text": "LONG_OK"}}}
					}
				default:
					w.WriteHeader(http.StatusAccepted)
					return
				}
				w.Header().Set("Content-Type", "application/json")
				checkFixtureIO(t, json.NewEncoder(w).Encode(map[string]any{"jsonrpc": "2.0", "id": q.ID, "result": result}))
			}))
			defer mcp.Close()

			var modelCalls atomic.Int32
			var seenSteerInTurn1 atomic.Int32
			upstream := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				if r.URL.Path != "/v1/messages" {
					http.NotFound(w, r)
					return
				}
				var q struct{ Messages json.RawMessage }
				if json.NewDecoder(r.Body).Decode(&q) != nil {
					w.WriteHeader(http.StatusBadRequest)
					return
				}
				callNo := modelCalls.Add(1)
				msgs := string(q.Messages)
				if strings.Contains(msgs, steerText) {
					seenSteerInTurn1.Add(1)
				}
				w.Header().Set("Content-Type", "text/event-stream")
				sse := func(ev, data string) {
					writeFixtureEvent(t, w, "event: %s\ndata: %s\n\n", ev, data)
					w.(http.Flusher).Flush()
				}
				sse("message_start", fmt.Sprintf(`{"type":"message_start","message":{"id":"msg_%d","type":"message","role":"assistant","model":"claude-sonnet-4-6","content":[],"usage":{"input_tokens":1,"output_tokens":0}}}`, callNo))
				stop := "end_turn"
				switch {
				case callNo == 1:
					stop = "tool_use"
					sse("content_block_start", `{"type":"content_block_start","index":0,"content_block":{"type":"tool_use","id":"toolu_short","name":"mcp__builtin__Read","input":{}}}`)
					sse("content_block_delta", `{"type":"content_block_delta","index":0,"delta":{"type":"input_json_delta","partial_json":"{}"}}`)
				case callNo == 2 && hasSecondTool:
					stop = "tool_use"
					sse("content_block_start", `{"type":"content_block_start","index":0,"content_block":{"type":"tool_use","id":"toolu_long","name":"mcp__builtin__bash_start","input":{}}}`)
					sse("content_block_delta", `{"type":"content_block_delta","index":0,"delta":{"type":"input_json_delta","partial_json":"{}"}}`)
				default:
					reply := "TURN_DONE"
					if strings.Contains(msgs, steerText) {
						reply = "CONSUMED_STEER_OK"
					}
					sse("content_block_start", `{"type":"content_block_start","index":0,"content_block":{"type":"text","text":""}}`)
					sse("content_block_delta", fmt.Sprintf(`{"type":"content_block_delta","index":0,"delta":{"type":"text_delta","text":%q}}`, reply))
				}
				sse("content_block_stop", `{"type":"content_block_stop","index":0}`)
				sse("message_delta", fmt.Sprintf(`{"type":"message_delta","delta":{"stop_reason":%q},"usage":{"output_tokens":2}}`, stop))
				sse("message_stop", `{"type":"message_stop"}`)
			}))
			defer upstream.Close()

			dir := t.TempDir()
			cfg := Config{
				Command: bin, Work: dir, Home: dir, State: dir, Scratch: dir,
				Model: "claude-sonnet-4-6", ID: sessionID, Key: "synthetic-only", BaseURL: upstream.URL,
				Servers:      map[string]Server{"builtin": {Type: "http", URL: mcp.URL}},
				Tools:        []string{"mcp__builtin__Read", "mcp__builtin__bash_start"},
				ToolSteering: win,
			}
			client := New(cfg)
			defer func() { _ = client.Close() }()

			var steerUserEvents atomic.Int32
			done := make(chan struct{})
			var turn1Ans string
			var turn1Err error
			go func() {
				defer close(done)
				turn1Ans, turn1Err = client.RunTurn(ctx, "ROOT_START", nil, func(e harness.Event) {
					if e.Kind == harness.UserMessage && e.Text == steerText {
						steerUserEvents.Add(1)
					}
				})
			}()

			<-shortDone
			// Simulate losing the race on the short tool window.
			if _, err := client.Steer(ctx, steerText); !errors.Is(err, harness.ErrSteerWindowClosed) {
				t.Fatalf("short window race: got %v, want ErrSteerWindowClosed", err)
			}
			steerCalls.Add(1)

			if hasSecondTool {
				<-longEntered
				disp, err := client.Steer(ctx, steerText)
				if err != nil || disp != "queued" {
					t.Fatalf("second window steer failed: disp=%q err=%v", disp, err)
				}
				steerCalls.Add(1)
				longRelease <- struct{}{}
				<-done
				if turn1Err != nil || turn1Ans != "CONSUMED_STEER_OK" {
					t.Fatalf("same-turn retry: ans=%q err=%v", turn1Ans, turn1Err)
				}
				if steerUserEvents.Load() != 1 || seenSteerInTurn1.Load() != 1 {
					t.Fatalf("expected exactly one same-turn steer consumption: userEvents=%d modelSeen=%d",
						steerUserEvents.Load(), seenSteerInTurn1.Load())
				}
				return
			}

			<-done
			if turn1Err != nil || turn1Ans != "TURN_DONE" || steerUserEvents.Load() != 0 || seenSteerInTurn1.Load() != 0 {
				t.Fatalf("turn 1 without second window: ans=%q err=%v userEvents=%d seen=%d",
					turn1Ans, turn1Err, steerUserEvents.Load(), seenSteerInTurn1.Load())
			}
			// Next turn resumes and consumes the requeued input.
			cfg.Resume = true
			nextClient := New(cfg)
			defer func() { _ = nextClient.Close() }()
			turn2Ans, turn2Err := nextClient.RunTurn(ctx, steerText, nil, nil)
			if turn2Err != nil || turn2Ans != "CONSUMED_STEER_OK" {
				t.Fatalf("next turn fallback: ans=%q err=%v", turn2Ans, turn2Err)
			}
		})
	}
}
