package channel

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"
)

func TestWecomPermissionProbeReadOnlyAndErrors(t *testing.T) {
	for _, mode := range []string{"expired", "unsupported", "available", "revoked", "schema_mismatch"} {
		t.Run(mode, func(t *testing.T) {
			messageCalls := 0
			srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				switch r.URL.Path {
				case "/cgi-bin/aibot/cli/get_cli_config":
					if e := json.NewEncoder(w).Encode(map[string]any{"errcode": 0, "token": "synthetic"}); e != nil {
						t.Error(e)
					}
				case "/cli/service/discovery":
					var env struct {
						Payload string `json:"payload"`
					}
					if e := json.NewDecoder(r.Body).Decode(&env); e != nil {
						t.Fatal(e)
					}
					var payload map[string]string
					if e := json.Unmarshal([]byte(env.Payload), &payload); e != nil {
						t.Fatal(e)
					}
					service := payload["service"]
					methods := map[string]any{}
					resources := map[string]any{}
					j := wecomPermissionJob{}
					for _, p := range wecomPermissionProbes(j, time.Now()) {
						if p.service != service {
							continue
						}
						path := p.paths[0]
						if mode == "schema_mismatch" && p.key == "messages" {
							path = "/chat/messages/delete"
						}
						route := map[string]string{"http_method": "POST", "path": path}
						if p.resource == "" {
							methods[p.method] = route
						} else {
							resources[p.resource] = map[string]any{"methods": map[string]any{p.method: route}}
						}
					}
					writeWecomCLI(t, w, map[string]any{"base_url": wecomAPIOrigin + "/cli", "methods": methods, "resources": resources})
				case "/cli/chat/messages/list":
					messageCalls++
					switch mode {
					case "expired", "unsupported":
						code := 850003
						if mode == "unsupported" {
							code = 853006
						}
						if e := json.NewEncoder(w).Encode(map[string]any{"errcode": code, "errmsg": "private response"}); e != nil {
							t.Error(e)
						}
					default:
						writeWecomCLI(t, w, map[string]any{"messages": []string{"private text"}})
					}
				default:
					for _, p := range wecomPermissionProbes(wecomPermissionJob{}, time.Now()) {
						if strings.TrimPrefix(r.URL.Path, "/cli") == p.paths[0] {
							writeWecomCLI(t, w, map[string]any{p.resultFields[0]: []string{}})
							return
						}
					}
					t.Error("unexpected operation", r.URL.Path)
				}
			}))
			defer srv.Close()
			j := wecomPermissionJob{ChatID: "test-group", HistoryEnabled: true}
			h := wecomHistoryHTTP{client: srv.Client(), origin: srv.URL}
			out := probeWecomPermissions(t.Context(), h, Binding{Credentials: Credentials{AppID: "bot", AppSecret: "secret"}}, j, func() bool { return true }, func(context.Context) bool { return mode != "revoked" })
			expected := map[string]string{"expired": "expired", "unsupported": "unsupported", "available": "available", "revoked": "not_checked", "schema_mismatch": "unavailable"}[mode]
			if out["messages"].Status != expected || out["groups"].Status != "available" {
				t.Fatal(out)
			}
			if (mode == "revoked" || mode == "schema_mismatch") && messageCalls != 0 {
				t.Fatal("unauthorized/non-read operation called")
			}
			if mode == "expired" && out["messages"].ProviderCode != 850003 {
				t.Fatal(out)
			}
		})
	}
}
