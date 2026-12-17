package claudecode

import (
	"bufio"
	"context"
	"encoding/json"
	"fmt"
	"github.com/unrealm-ai/kikoteam/agent-engine/internal/harness"
	"net/http"
	"net/http/httptest"
	"os"
	"os/exec"
	"strings"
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
				fmt.Fprintf(w, `{"jsonrpc":"2.0","id":%s,"result":%s}`, q.ID, result)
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
					fmt.Fprintf(w, "event: %s\ndata: %s\n\n", event, payload)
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
			defer func() { cancel(); _ = cmd.Wait() }()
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
