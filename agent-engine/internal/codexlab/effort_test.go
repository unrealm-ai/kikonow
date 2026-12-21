package codexlab

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/gorilla/websocket"
	"github.com/unrealm-ai/kikoteam/agent-engine/internal/harness"
)

func TestAPIResponsesEffortRespectsOverrideAndOmitsDefault(t *testing.T) {
	for _, tc := range []struct {
		name       string
		effort     string
		wantSet    bool
		wantEffort string
	}{
		{"default_omits_effort", "", false, ""},
		{"explicit_high", "high", true, "high"},
		{"explicit_xhigh", "xhigh", true, "xhigh"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			seen := make(chan map[string]any, 1)
			server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				upgrader := websocket.Upgrader{}
				socket, err := upgrader.Upgrade(w, r, nil)
				if err != nil {
					t.Error(err)
					return
				}
				defer func() {
					if err := socket.Close(); err != nil {
						t.Log(err)
					}
				}()
				for {
					var req struct {
						ID     int
						Method string
						Params map[string]any
					}
					if socket.ReadJSON(&req) != nil {
						return
					}
					result := map[string]any{}
					switch req.Method {
					case "initialized":
						continue
					case "initialize", "mcpServerStatus/list":
					case "thread/start":
						result["thread"] = map[string]string{"id": "api-thread"}
					case "turn/start":
						seen <- req.Params
						result["turn"] = map[string]string{"id": "api-turn"}
					default:
						t.Errorf("unexpected method: %s", req.Method)
						return
					}
					if err := socket.WriteJSON(map[string]any{"id": req.ID, "result": result}); err != nil {
						return
					}
					if req.Method == "turn/start" {
						if err := socket.WriteJSON(map[string]any{"method": "turn/completed", "params": map[string]any{
							"threadId": "api-thread", "turn": map[string]string{"id": "api-turn", "status": "completed"},
						}}); err != nil {
							return
						}
					}
				}
			}))
			defer server.Close()
			t.Setenv("KIKO_RESPONSES_CODEX_WS_URL", "ws"+strings.TrimPrefix(server.URL, "http"))
			t.Setenv("KIKO_RESPONSES_CODEX_WS_TOKEN", "fixture-token")

			c, err := Start(t.Context(), "gpt-5.4", t.TempDir(), "instructions", "", nil, Provider{
				Protocol: "openai_responses",
				BaseURL:  "https://api.openai.com/v1",
				APIKey:   "sk-test",
				Effort:   tc.effort,
			})
			if err != nil {
				t.Fatal(err)
			}
			_, err = c.RunTurn(t.Context(), "hello", nil, func(harness.Event) {})
			if closeErr := c.Close(); closeErr != nil {
				t.Error(closeErr)
			}
			if err != nil {
				t.Fatal(err)
			}
			params := <-seen
			got, has := params["effort"]
			if has != tc.wantSet {
				t.Fatalf("turn/start effort present=%v (val=%v), want present=%v", has, got, tc.wantSet)
			}
			if tc.wantSet && got != tc.wantEffort {
				t.Fatalf("turn/start effort = %v, want %q", got, tc.wantEffort)
			}
		})
	}
}
