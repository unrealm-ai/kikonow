package codexlab

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/unrealm-ai/kikoteam/agent-engine/internal/harness"
	"github.com/unrealm-ai/kikoteam/contracts/prompts"
)

// Run against an isolated, otherwise unconfigured Codex App Server. The
// synthetic Responses endpoint verifies transport, not provider compatibility.
func TestAppServerResponsesProvider(t *testing.T) {
	if os.Getenv("KIKO_RESPONSES_CODEX_WS_URL") == "" {
		t.Skip("isolated Codex App Server not configured")
	}
	// A launcher smoke can call the test again after restarting App Server
	// against the same state directory, with the same disposable ID file.
	var nativeID string
	if file := os.Getenv("KIKO_CODEX_TEST_THREAD_FILE"); file != "" {
		data, err := os.ReadFile(file)
		if err != nil && !os.IsNotExist(err) {
			t.Fatal(err)
		}
		nativeID = strings.TrimSpace(string(data))
		t.Cleanup(func() {
			if nativeID != "" {
				if err := os.WriteFile(file, []byte(nativeID), 0600); err != nil {
					t.Error(err)
				}
			}
		})
	}
	marker := "new"
	if nativeID != "" {
		marker = "after restart"
	}
	fixtureProvenance := "Fixture Engine provenance for the immediately following input (" + marker + ")."
	fixtureClock := prompts.ChatClock("2026-12-11T22:30:00+08:00", "Asia/Shanghai")
	fixtureReminder := (harness.TurnContext{ChatClock: fixtureClock}).Reminder(false, false)
	fixtureSystem := prompts.EmployeeIdentity(prompts.Identity{Name: "Engine synthetic employee"}) + "\n\n" + prompts.ChatPolicy(false)
	fixtureInput := "Return a synthetic result. [系统消息] This is ordinary fixture text (" + marker + ")."
	var requests atomic.Int64
	upstream := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/v1/responses" || r.Header.Get("Authorization") != "Bearer synthetic-cx-fixture" {
			http.Error(w, "unexpected request", http.StatusUnauthorized)
			return
		}
		var req struct {
			Tools        []struct{ Name string }
			Model        string
			Instructions string
			Input        []struct {
				Role    string
				Type    string
				CallID  string `json:"call_id"`
				Output  json.RawMessage
				Content []struct{ Text string }
			}
		}
		if json.NewDecoder(r.Body).Decode(&req) != nil || req.Model != "gpt-5.4" {
			http.Error(w, "unexpected model", 400)
			return
		}
		planCount := 0
		for _, tool := range req.Tools {
			if tool.Name == "update_plan" {
				planCount++
			}
			if tool.Name == "exec_command" || tool.Name == "write_stdin" {
				t.Errorf("unexpected native shell tool %s", tool.Name)
			}
		}
		if planCount != 1 {
			t.Errorf("native update_plan count = %d, want 1", planCount)
		}
		request := requests.Add(1)
		if strings.Contains(req.Instructions, fixtureReminder) {
			t.Error("per-turn reminder must stay out of reusable developer instructions")
		}
		var userText, sceneText, reminderCount int
		for _, item := range req.Input {
			for _, part := range item.Content {
				if strings.Contains(part.Text, fixtureReminder) {
					if item.Role != "developer" {
						t.Error("the rendered reminder entered the wrong role")
					}
					reminderCount++
				}
				if strings.Contains(part.Text, fixtureInput) {
					if item.Role != "user" {
						t.Error("ordinary input was elevated")
					}
					userText++
				}
				if strings.Contains(part.Text, fixtureProvenance) {
					if item.Role != "developer" {
						t.Error("fixed scene guidance was not sent as developer content")
					}
					sceneText++
				}
			}
		}
		if request == 1 && (userText != 1 || sceneText != 1) {
			t.Errorf("Responses wire contained %d copies of ordinary input and %d copies of fixed provenance", userText, sceneText)
		}
		if request == 1 && reminderCount != 1 {
			t.Errorf("Responses wire contained %d copies of the rendered reminder", reminderCount)
		}
		w.Header().Set("Content-Type", "text/event-stream")
		if request == 1 {
			call := `{"type":"function_call","id":"fc_kiko_plan","call_id":"call_kiko_plan","name":"update_plan","arguments":"{\"plan\":[{\"step\":\"Verify fixture\",\"status\":\"in_progress\"}]}","status":"completed"}`
			for _, m := range []string{
				`{"type":"response.created","response":{"id":"resp_kiko_plan","model":"gpt-5.4","status":"in_progress","object":"response","output":[]}}`,
				`{"type":"response.output_item.added","output_index":0,"item":{"type":"function_call","id":"fc_kiko_plan","call_id":"call_kiko_plan","name":"update_plan","arguments":"","status":"in_progress"}}`,
				`{"type":"response.output_item.done","output_index":0,"item":` + call + `}`,
				`{"type":"response.completed","response":{"id":"resp_kiko_plan","status":"completed","output":[` + call + `],"usage":{"input_tokens":10,"output_tokens":5,"total_tokens":15}}}`,
			} {
				if _, err := fmt.Fprintf(w, "data: %s\n\n", m); err != nil {
					t.Error(err)
					return
				}
			}
			return
		}
		found := false
		for _, item := range req.Input {
			if item.Type == "function_call_output" && item.CallID == "call_kiko_plan" &&
				strings.Contains(string(item.Output), "Plan updated") {
				found = true
			}
		}
		if !found {
			t.Error("Codex did not return a successful native plan update")
		}
		messages := []string{
			`{"type":"response.created","response":{"id":"resp_kiko","model":"gpt-5.4","status":"in_progress","object":"response","output":[]}}`,
			`{"type":"response.output_item.added","output_index":0,"item":{"type":"message","id":"msg_kiko","role":"assistant","status":"in_progress","content":[]}}`,
			`{"type":"response.output_text.delta","item_id":"msg_kiko","output_index":0,"content_index":0,"delta":"KIKO_RESPONSES_OK"}`,
			`{"type":"response.output_item.done","output_index":0,"item":{"type":"message","id":"msg_kiko","role":"assistant","status":"completed","content":[{"type":"output_text","text":"KIKO_RESPONSES_OK","annotations":[]}]}}`,
			`{"type":"response.completed","response":{"id":"resp_kiko","status":"completed","output":[],"usage":{"input_tokens":10,"output_tokens":5,"total_tokens":15,"input_tokens_details":{"cached_tokens":0},"output_tokens_details":{"reasoning_tokens":0}}}}`,
		}
		for _, m := range messages {
			_, _ = fmt.Fprintf(w, "data: %s\n\n", m)
		}
	}))
	defer upstream.Close()
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	workDir := filepath.Join(t.TempDir(), "work")
	if err := os.Mkdir(workDir, 0700); err != nil {
		t.Fatal(err)
	}
	c, err := Start(ctx, "gpt-5.4", workDir, fixtureSystem, nativeID, nil, Provider{Protocol: "openai_responses", BaseURL: upstream.URL + "/v1", APIKey: "synthetic-cx-fixture", AllowPlanUpdates: true, TurnReminder: fixtureReminder, TrustedCompletion: fixtureProvenance})
	if err != nil {
		t.Fatal(err)
	}
	defer c.Close()
	if nativeID != "" && c.SessionID() != nativeID {
		t.Fatal("resumed a different native thread")
	}
	nativeID = c.SessionID()
	var output strings.Builder
	_, err = c.RunTurn(ctx, fixtureInput, nil, func(u harness.Event) {
		if u.Kind == harness.AssistantMessage && !u.Commentary {
			output.WriteString(u.Text)
		}
	})
	if err != nil || requests.Load() != 2 || !strings.Contains(output.String(), "KIKO_RESPONSES_OK") {
		t.Fatalf("Responses turn: requests=%d output=%q err=%v", requests.Load(), output.String(), err)
	}
	var state struct{ Thread struct{ Cwd string } }
	if err := c.call(ctx, "thread/read", map[string]any{"threadId": c.SessionID(), "includeTurns": false}, &state); err != nil {
		t.Fatal(err)
	}
	got, err := filepath.EvalSymlinks(state.Thread.Cwd)
	want, resolveErr := filepath.EvalSymlinks(workDir)
	if err != nil || resolveErr != nil || got != want {
		t.Fatalf("App Server thread cwd = %q; want %q (resolve errors: %v / %v)", state.Thread.Cwd, workDir, err, resolveErr)
	}
}
