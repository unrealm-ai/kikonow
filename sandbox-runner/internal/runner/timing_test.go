package runner

import (
	"bytes"
	"encoding/json"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"strconv"
	"strings"
	"sync/atomic"
	"testing"

	"github.com/unrealm-ai/kikonow/contracts/environment"
)

type timingTransport func(*http.Request) (*http.Response, error)

func (f timingTransport) RoundTrip(r *http.Request) (*http.Response, error) { return f(r) }

func TestWarmBindingDiagnosticsSeparatePrepareAndWindow(t *testing.T) {
	env := testScope()
	env.Generation = 1
	env.Mode = environment.Process
	session, assignment, harness, turn := uuid(), uuid(), uuid(), uuid()
	env.Sessions = []sessionScope{{SessionID: session, AssignmentID: &assignment, Generation: 2,
		Lifecycle: "active", EngineID: &env.EngineID, ConversationID: env.ConversationID}}
	var logs bytes.Buffer
	calls := 0
	var configReads atomic.Int32
	upstream := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		configReads.Add(1)
		if err := json.NewEncoder(w).Encode(env); err != nil {
			t.Error(err)
		}
	}))
	defer upstream.Close()
	internal := &http.Client{Transport: timingTransport(func(r *http.Request) (*http.Response, error) {
		calls++
		if r.URL.Path != "/execution-window" || r.Method != http.MethodPost {
			t.Errorf("unexpected builtin call: %s %s", r.Method, r.URL.Path)
		}
		return &http.Response{StatusCode: 200, Body: io.NopCloser(strings.NewReader("{}"))}, nil
	})}
	s := &server{scope: env, config: Config{EnvironmentID: env.ID, Mode: environment.Process, InstanceGeneration: 1, EngineID: env.EngineID, BackendURL: upstream.URL,
		ConfigToken: "fixture-backend-token", ManagementToken: "fixture-management-token"},
		log: slog.New(slog.NewJSONHandler(&logs, nil)), backend: upstream.Client(), bindings: map[string]*binding{
			session: {client: internal, done: make(chan struct{}), url: "http://localhost:1234/fixture-mcp", token: "fixture-mcp-token"},
		}}
	prepare := httptest.NewRequest(http.MethodPost, "/sessions/"+session+"/prepare", nil)
	prepare.SetPathValue("session_id", session)
	prepare.Header.Set("Authorization", "Bearer fixture-management-token")
	prepared := httptest.NewRecorder()
	s.handle(s.prepare)(prepared, prepare)
	if prepared.Code != 200 || !strings.Contains(prepared.Body.String(), "fixture-mcp-token") || configReads.Load() != 0 || calls != 0 {
		t.Fatalf("prepare must reuse the warm binding without extra calls: status=%d", prepared.Code)
	}
	body, err := json.Marshal(map[string]string{"assignment_id": assignment, "generation": "2", "harness_instance_id": harness, "turn_id": turn})
	if err != nil {
		t.Fatal(err)
	}
	open := httptest.NewRequest(http.MethodPost, "/sessions/"+session+"/execution-window", bytes.NewReader(body))
	open.SetPathValue("session_id", session)
	open.Header.Set("Authorization", "Bearer fixture-management-token")
	opened := httptest.NewRecorder()
	s.handle(s.open)(opened, open)
	if opened.Code != 200 || configReads.Load() != 1 || calls != 1 {
		t.Fatalf("open status=%d backend config=%d builtin calls=%d", opened.Code, configReads.Load(), calls)
	}
	text := logs.String()
	for _, expected := range []string{"runner.prepare_timing", "runner.open_window_timing", session, assignment, turn,
		"runner_lock_wait_ms", "window_config_ms", "window_publish_ms", `"binding":"reused"`} {
		if !strings.Contains(text, expected) {
			t.Errorf("missing timing field %s", expected)
		}
	}
	for _, secret := range []string{"fixture-backend-token", "fixture-management-token", "fixture-mcp-token", "fixture-mcp", "localhost:1234"} {
		if strings.Contains(text, secret) {
			t.Errorf("private endpoint or token present in timing logs")
		}
	}
}

func TestCloseWindowAndStopDiscardAllGrants(t *testing.T) {
	for _, stopFirst := range []bool{false, true} {
		name := "close"
		if stopFirst {
			name = "stop"
		}
		t.Run(name, func(t *testing.T) {
			session, turn := uuid(), uuid()
			opened := window{Revision: 3, AssignmentID: uuid(), Generation: 1, HarnessID: uuid(), TurnID: turn, Open: true, Token: strings.Repeat("x", 64),
				windowGrants: windowGrants{CLIGrant: "fixture", KikoCLIGrant: "fixture", WecomCLIGrant: "fixture", FeishuCLIGrant: "fixture", FeishuCLIAppID: "fixture"}}
			attempts := 0
			b := &binding{window: opened, done: make(chan struct{}), client: &http.Client{Transport: timingTransport(func(r *http.Request) (*http.Response, error) {
				attempts++
				var supplied map[string]json.RawMessage
				if err := json.NewDecoder(r.Body).Decode(&supplied); err != nil {
					t.Fatal(err)
				}
				for key := range supplied {
					if strings.Contains(key, "grant") || key == "feishu_cli_app_id" {
						t.Fatalf("closed %s sends %s", r.URL.Path, key)
					}
				}
				if string(supplied["open"]) != "false" || string(supplied["turn_id"]) != strconv.Quote(turn) {
					t.Fatalf("wrong closed window: %v", supplied)
				}
				if attempts == 1 {
					return &http.Response{StatusCode: 503, Body: io.NopCloser(strings.NewReader("{}"))}, nil
				}
				return &http.Response{StatusCode: 200, Body: io.NopCloser(strings.NewReader(`{"verified":true}`))}, nil
			})}}
			s := &server{bindings: map[string]*binding{session: b}}
			req := httptest.NewRequest(http.MethodPost, "/", strings.NewReader(`{"turn_id":"`+turn+`"}`))
			req.SetPathValue("session_id", session)
			first := s.closeWindow
			if stopFirst {
				first = s.stop
			}
			if _, err := first(req); err == nil {
				t.Fatal("expected the first management request to fail")
			}
			retry := httptest.NewRequest(http.MethodPost, "/", strings.NewReader(`{"turn_id":"`+turn+`"}`))
			retry.SetPathValue("session_id", session)
			if _, err := s.closeWindow(retry); err != nil {
				t.Fatal(err)
			}
			if _, err := s.stop(retry); err != nil || attempts != 3 {
				t.Fatalf("stop retry: attempts=%d, err=%v", attempts, err)
			}
		})
	}
}
