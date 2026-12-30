package channel

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func TestWecomHistoryFailureDiagnostics(t *testing.T) {
	tests := []struct {
		name, path, response, code, reason, layer string
		httpStatus                                int
		providerCode                              int
		auth                                      bool
	}{
		{"envelope", "/cli/chat/messages/list", `{"errcode":853006,"errmsg":"private-upstream-body"}`, "wecom_history_provider_error", "provider_error", "envelope", 200, 853006, false},
		{"nested", "/cli/chat/messages/list", `{"errcode":0,"results_json":"{\"error\":{\"code\":853006,\"message\":\"private-upstream-body\"}}"}`, "wecom_history_invalid_result", "provider_error", "result", 200, 853006, false},
		{"auth", "/cgi-bin/aibot/cli/get_cli_config", `{"errcode":850002,"token":"private-upstream-body"}`, "wecom_history_authentication_failed", "provider_error", "envelope", 200, 850002, true},
		{"discovery", "/cli/service/discovery", `{"errcode":853006,"errmsg":"private-upstream-body"}`, "wecom_history_provider_error", "provider_error", "envelope", 200, 853006, false},
		{"http", "/cli/chat/groups/list", "private-upstream-body", "wecom_history_unavailable", "http_status", "", 403, 0, false},
		{"malformed", "/cli/chat/messages/list", "private-upstream-body", "wecom_history_provider_error", "invalid_envelope", "", 200, 0, false},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				if r.URL.Path != tc.path {
					t.Errorf("unexpected path %s", r.URL.Path)
				}
				w.WriteHeader(tc.httpStatus)
				if _, err := w.Write([]byte(tc.response)); err != nil {
					t.Error(err)
				}
			}))
			defer server.Close()
			h := wecomHistoryHTTP{client: server.Client(), origin: server.URL}
			var err error
			if tc.auth {
				_, err = h.connect(context.Background(), Binding{Credentials: Credentials{AppID: "test-bot", AppSecret: "private-credential"}}, "messages")
			} else {
				var out wecomHistoryPage
				err = h.call(context.Background(), tc.path, map[string]string{"chat_id": "private-request-body"}, "private-token", &out)
			}
			if err == nil || err.Error() != tc.code {
				t.Fatalf("existing failure contract changed: %v", err)
			}
			var logs bytes.Buffer
			logger := slog.New(slog.NewJSONHandler(&logs, nil))
			logWecomHistoryFailure(context.Background(), logger, "recent_context", "job-id", "binding-id", err)
			for _, secret := range []string{"private-upstream-body", "private-request-body", "private-token", "private-credential", "test-bot"} {
				if strings.Contains(logs.String(), secret) {
					t.Fatal("sensitive data logged")
				}
			}
			var event map[string]any
			if err := json.Unmarshal(logs.Bytes(), &event); err != nil {
				t.Fatal(err)
			}
			for key, want := range map[string]any{"event": "wecom.history_failed", "operation": "recent_context", "job_id": "job-id", "binding_id": "binding-id", "step": tc.path, "error_code": tc.code, "reason": tc.reason, "http_status": float64(tc.httpStatus)} {
				if event[key] != want {
					t.Errorf("%s = %v, want %v", key, event[key], want)
				}
			}
			if tc.providerCode == 0 {
				if _, ok := event["provider_error_code"]; ok {
					t.Error("invented provider error code")
				}
			} else if event["provider_error_code"] != float64(tc.providerCode) || event["provider_error_layer"] != tc.layer {
				t.Error("provider code or layer lost")
			}
		})
	}
}

func TestWecomHistoryUnknownFailureDoesNotLogRawError(t *testing.T) {
	var logs bytes.Buffer
	logWecomHistoryFailure(context.Background(), slog.New(slog.NewJSONHandler(&logs, nil)), "shared_history", "job", "binding", errors.New("private-dependency-error"))
	if strings.Contains(logs.String(), "private-dependency-error") || !strings.Contains(logs.String(), `"error_code":"wecom_history_unavailable"`) {
		t.Fatal("unsafe or missing dependency diagnostics")
	}
}
