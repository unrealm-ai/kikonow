package codexlab

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/gorilla/websocket"
)

func TestCodexContextWindowConfigOverride(t *testing.T) {
	for _, tc := range []struct {
		name          string
		protocol      string
		native        string
		contextWindow int
		wantMethod    string
		wantPresent   bool
		wantValue     float64
	}{
		{
			name:          "api_responses_start_passes_model_context_window",
			protocol:      "openai_responses",
			contextWindow: 400_000,
			wantMethod:    "thread/start",
			wantPresent:   true,
			wantValue:     400_000,
		},
		{
			name:          "api_responses_resume_passes_model_context_window",
			protocol:      "openai_responses",
			native:        "existing-thread",
			contextWindow: 1_000_000,
			wantMethod:    "thread/resume",
			wantPresent:   true,
			wantValue:     1_000_000,
		},
		{
			name:          "api_responses_omits_when_unset",
			protocol:      "openai_responses",
			contextWindow: 0,
			wantMethod:    "thread/start",
			wantPresent:   false,
		},
		{
			name:          "codex_local_never_overrides_model_context_window",
			protocol:      "codex_local",
			contextWindow: 400_000,
			wantMethod:    "thread/start",
			wantPresent:   false,
		},
	} {
		t.Run(tc.name, func(t *testing.T) {
			seenMethod := make(chan string, 1)
			seenConfig := make(chan map[string]any, 1)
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
					case "account/read":
						result["account"] = map[string]string{"type": "chatgpt"}
					case "thread/read":
						result["thread"] = map[string]any{"id": tc.native, "status": map[string]string{"type": "idle"}}
					case "thread/start", "thread/resume":
						seenMethod <- req.Method
						cfg, _ := req.Params["config"].(map[string]any)
						seenConfig <- cfg
						id := "api-thread"
						if tc.native != "" {
							id = tc.native
						}
						result["thread"] = map[string]any{"id": id, "status": map[string]string{"type": "idle"}}
					default:
						t.Errorf("unexpected method: %s", req.Method)
						return
					}
					if err := socket.WriteJSON(map[string]any{"id": req.ID, "result": result}); err != nil {
						return
					}
				}
			}))
			defer server.Close()

			wsURL := "ws" + strings.TrimPrefix(server.URL, "http")
			if tc.protocol == "codex_local" {
				t.Setenv("KIKO_LOCAL_CODEX_WS_URL", wsURL)
				t.Setenv("KIKO_LOCAL_CODEX_WS_TOKEN", "fixture-token")
				t.Setenv("KIKO_LOCAL_CODEX_DIR", "")
			} else {
				t.Setenv("KIKO_RESPONSES_CODEX_WS_URL", wsURL)
				t.Setenv("KIKO_RESPONSES_CODEX_WS_TOKEN", "fixture-token")
			}

			provider := Provider{
				Protocol:      tc.protocol,
				ContextWindow: tc.contextWindow,
			}
			if tc.protocol == "openai_responses" {
				provider.BaseURL = "https://api.openai.com/v1"
				provider.APIKey = "sk-test"
			}
			c, err := Start(t.Context(), "gpt-5.4", t.TempDir(), "instructions", tc.native, nil, provider)
			if err != nil {
				t.Fatal(err)
			}
			if err := c.Close(); err != nil {
				t.Error(err)
			}
			if gotMethod := <-seenMethod; gotMethod != tc.wantMethod {
				t.Fatalf("method = %q, want %q", gotMethod, tc.wantMethod)
			}
			cfg := <-seenConfig
			got, has := cfg["model_context_window"]
			if has != tc.wantPresent {
				t.Fatalf("model_context_window present=%v (val=%v), want present=%v", has, got, tc.wantPresent)
			}
			if tc.wantPresent && got != tc.wantValue {
				t.Fatalf("model_context_window = %v, want %v", got, tc.wantValue)
			}
		})
	}
}
