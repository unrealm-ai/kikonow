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

// These are the provider result shapes observed from authorized read endpoints
// with no matching data. Use synthetic counts only; no business data is stored.
var wecomPermissionEmptyFixtures = map[string]map[string]any{
	"groups":    {"chats_count": 0, "has_more": false},
	"messages":  {"messages_count": 0, "has_more": false},
	"contacts":  {"users_count": 0},
	"documents": {"errcode": 0, "errmsg": "ok"},
	"meetings":  {"created_meetings_count": 0, "attended_meetings_count": 0, "has_more": false},
	"calendar":  {"schedule_list_count": 0},
	"todos":     {"items_count": 0, "has_more": false},
}

func TestWecomPermissionProbeReadOnlyAndErrors(t *testing.T) {
	for _, mode := range []string{"expired", "unsupported", "available", "authorized_empty", "revoked", "schema_mismatch"} {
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
					case "authorized_empty":
						writeWecomCLI(t, w, wecomPermissionEmptyFixtures["messages"])
					default:
						writeWecomCLI(t, w, map[string]any{"messages": []string{"private text"}})
					}
				default:
					for _, p := range wecomPermissionProbes(wecomPermissionJob{}, time.Now()) {
						if strings.TrimPrefix(r.URL.Path, "/cli") == p.paths[0] {
							if mode == "authorized_empty" {
								writeWecomCLI(t, w, wecomPermissionEmptyFixtures[p.key])
							} else {
								writeWecomCLI(t, w, map[string]any{p.resultFields[0]: []string{}})
							}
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
			expected := map[string]string{"expired": "expired", "unsupported": "unsupported", "available": "available", "authorized_empty": "available", "revoked": "not_checked", "schema_mismatch": "unavailable"}[mode]
			if out["messages"].Status != expected || out["groups"].Status != "available" {
				t.Fatal(out)
			}
			if mode == "authorized_empty" {
				for key, result := range out {
					if result.Status != "available" || result.ProviderCode != 0 {
						t.Fatalf("authorized empty %s: %#v", key, result)
					}
				}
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

func TestWecomPermissionResultEvidence(t *testing.T) {
	probes := map[string]wecomPermissionProbe{}
	for _, p := range wecomPermissionProbes(wecomPermissionJob{}, time.Now()) {
		probes[p.key] = p
	}
	for _, tt := range []struct {
		name, capability, body, want string
		code                         int
	}{
		{"non-empty legacy list", "meetings", `{"meetings":[{}]}`, "available", 0},
		{"non-empty current meeting list", "meetings", `{"created_meetings_count":1,"created_meetings":[{}],"attended_meetings_count":0}`, "available", 0},
		{"missing other meeting count", "meetings", `{"created_meetings_count":0}`, "unavailable", 0},
		{"positive meeting count without list", "meetings", `{"created_meetings_count":3,"attended_meetings_count":0}`, "unavailable", 0},
		{"positive meeting count with other list", "meetings", `{"created_meetings_count":3,"attended_meetings":[]}`, "unavailable", 0},
		{"nil meeting count", "meetings", `{"created_meetings_count":null,"attended_meetings_count":0}`, "unavailable", 0},
		{"old meeting zero count", "meetings", `{"meetings_count":0}`, "available", 0},
		{"count of wrong capability", "groups", `{"users_count":0}`, "unavailable", 0},
		{"positive group count without list", "groups", `{"chats_count":1}`, "unavailable", 0},
		{"null count", "messages", `{"messages_count":null}`, "unavailable", 0},
		{"string count", "calendar", `{"schedule_list_count":"0"}`, "unavailable", 0},
		{"non-integer count", "todos", `{"items_count":0.0}`, "unavailable", 0},
		{"negative count", "contacts", `{"users_count":-1}`, "unavailable", 0},
		{"null list", "groups", `{"chats":null,"chats_count":0}`, "unavailable", 0},
		{"arbitrary empty object", "documents", `{}`, "unavailable", 0},
		{"arbitrary success object", "groups", `{"errcode":0,"errmsg":"ok"}`, "unavailable", 0},
		{"missing document success message", "documents", `{"errcode":0}`, "unavailable", 0},
		{"malformed document error", "documents", `{"errcode":null,"errmsg":"ok"}`, "unavailable", 0},
		{"invalid document list", "documents", `{"errcode":0,"errmsg":"ok","docs":{}}`, "unavailable", 0},
		{"positive document count without list", "documents", `{"errcode":0,"errmsg":"ok","docs_count":1}`, "unavailable", 0},
		{"business expiry overrides fake zero count", "contacts", `{"errcode":850003,"users_count":0}`, "expired", 850003},
		{"business denial overrides array", "groups", `{"errcode":48002,"chats":[]}`, "denied", 48002},
		{"business unsupported", "documents", `{"errcode":853006,"errmsg":"ok"}`, "unsupported", 853006},
		{"business authentication failure", "documents", `{"errcode":853004,"errmsg":"ok"}`, "authentication_failed", 853004},
		{"unknown business error", "documents", `{"errcode":99999,"errmsg":"ok","docs":[]}`, "unavailable", 99999},
		{"malformed business code", "calendar", `{"errcode":"0","schedule_list_count":0}`, "unavailable", 0},
		{"body null", "documents", `null`, "unavailable", 0},
	} {
		t.Run(tt.name, func(t *testing.T) {
			var data map[string]json.RawMessage
			if err := json.Unmarshal([]byte(tt.body), &data); err != nil {
				t.Fatal(err)
			}
			out := wecomPermissionDataOutcome(probes[tt.capability], data)
			if out.Status != tt.want || out.ProviderCode != tt.code {
				t.Fatalf("got %#v, want %s/%d", out, tt.want, tt.code)
			}
		})
	}
}
