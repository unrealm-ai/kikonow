package client

import (
	"bytes"
	"encoding/base64"
	"encoding/json"
	"net"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func makePreviewGrant(t *testing.T, scopes []string, mode string) string {
	t.Helper()
	data, err := json.Marshal(grantPreview{Scopes: scopes, Mode: mode})
	if err != nil {
		t.Fatal(err)
	}
	return base64.RawURLEncoding.EncodeToString(data) + ".sig"
}

func startMockProxy(t *testing.T, wantGrant string, handle func(path string, body map[string]any) (int, any)) (string, func()) {
	t.Helper()
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("Authorization") != "Bearer "+wantGrant {
			w.WriteHeader(http.StatusUnauthorized)
			return
		}
		var body map[string]any
		if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
			w.WriteHeader(http.StatusBadRequest)
			return
		}
		status, resp := handle(r.URL.Path, body)
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(status)
		if err := json.NewEncoder(w).Encode(resp); err != nil {
			t.Errorf("encode mock proxy response: %v", err)
		}
	}))
	_, port, err := net.SplitHostPort(srv.Listener.Addr().String())
	if err != nil {
		t.Fatal(err)
	}
	return port, srv.Close
}

func TestVersionAndScopedHelp(t *testing.T) {
	var out, errBuf bytes.Buffer
	code := Run([]string{"--version"}, nil, &out, &errBuf, func(string) (string, bool) { return "", false }, "1.2.3")
	if code != 0 || strings.TrimSpace(out.String()) != "kiko 1.2.3" {
		t.Fatalf("unexpected version output: code=%d out=%q err=%q", code, out.String(), errBuf.String())
	}

	out.Reset()
	grant := makePreviewGrant(t, []string{"schedule", "employee_self", "image"}, "chat")
	lookup := func(k string) (string, bool) {
		if k == EnvGrant {
			return grant, true
		}
		return "", false
	}
	code = Run([]string{"--help"}, nil, &out, &errBuf, lookup, "dev")
	if code != 0 {
		t.Fatalf("expected 0, got %d", code)
	}
	text := out.String()
	for _, want := range []string{"schedule", "employee", "media"} {
		if !strings.Contains(text, want) {
			t.Fatalf("expected %q in scoped help:\n%s", want, text)
		}
	}
	for _, hidden := range []string{"todo", "xhs", "space-history", "edit-image", "video"} {
		if strings.Contains(text, hidden) {
			t.Fatalf("did not expect unauthorized %q in scoped help:\n%s", hidden, text)
		}
	}
	out.Reset()
	code = Run([]string{"employee", "--help"}, nil, &out, &errBuf, lookup, "dev")
	if code != 0 || strings.Contains(out.String(), "create") || strings.Contains(out.String(), "list ") {
		t.Fatalf("ordinary employee help should hide assistant-only commands:\n%s", out.String())
	}
}

func TestAllSubcommandsProxyDispatch(t *testing.T) {
	const grant = "preview.signature"
	var gotPath string
	var gotBody map[string]any
	port, closeSrv := startMockProxy(t, grant, func(path string, body map[string]any) (int, any) {
		gotPath, gotBody = path, body
		return http.StatusOK, map[string]any{"ok": true, "path": path}
	})
	defer closeSrv()

	lookup := func(k string) (string, bool) {
		switch k {
		case EnvPort:
			return port, true
		case EnvGrant:
			return grant, true
		default:
			return "", false
		}
	}

	cases := []struct {
		name     string
		args     []string
		wantPath string
		check    func(t *testing.T, body map[string]any)
	}{
		{
			name:     "schedule create",
			args:     []string{"schedule", "create", "--instruction", "每天汇报", "--schedule", `{"frequency":"daily","times":["09:00"]}`, "--title", "日报"},
			wantPath: "/kiko-cli/schedule/create",
			check: func(t *testing.T, b map[string]any) {
				if b["instruction"] != "每天汇报" || b["title"] != "日报" {
					t.Fatalf("unexpected body: %#v", b)
				}
				if sched, ok := b["schedule"].(map[string]any); !ok || sched["frequency"] != "daily" {
					t.Fatalf("unexpected schedule: %#v", b["schedule"])
				}
			},
		},
		{
			name:     "schedule update enabled false",
			args:     []string{"schedule", "update", "--schedule-id", "sched-1", "--enabled", "false"},
			wantPath: "/kiko-cli/schedule/update",
			check: func(t *testing.T, b map[string]any) {
				if b["schedule_id"] != "sched-1" || b["enabled"] != false {
					t.Fatalf("unexpected body: %#v", b)
				}
			},
		},
		{
			name:     "todo update",
			args:     []string{"todo", "update", "--task-id", "t-1", "--expected-version", "3", "--instruction", "更新说明"},
			wantPath: "/kiko-cli/todo/update",
			check: func(t *testing.T, b map[string]any) {
				if b["task_id"] != "t-1" || b["expected_version"] != "3" {
					t.Fatalf("unexpected body: %#v", b)
				}
			},
		},
		{
			name:     "trigger result",
			args:     []string{"trigger", "result", "--notification-id", "n-1"},
			wantPath: "/kiko-cli/trigger/result",
			check: func(t *testing.T, b map[string]any) {
				if b["notification_id"] != "n-1" {
					t.Fatalf("unexpected body: %#v", b)
				}
			},
		},
		{
			name:     "employee update binding",
			args:     []string{"employee", "update", "--config-key", "capability_packages", "--version", "2", "--binding", `{"package_id":"p1","resource_type":"skill","action":"add","resource_id":"r1","resource_version_id":"v1"}`},
			wantPath: "/kiko-cli/employee/update",
			check: func(t *testing.T, b map[string]any) {
				if b["config_key"] != "capability_packages" || b["version"] != float64(2) {
					t.Fatalf("unexpected body: %#v", b)
				}
			},
		},
		{
			name:     "group-history messages",
			args:     []string{"group-history", "messages", "--context-ref", "ctx-1", "--limit", "25"},
			wantPath: "/kiko-cli/group-history/messages",
			check: func(t *testing.T, b map[string]any) {
				if b["context_ref"] != "ctx-1" || b["limit"] != float64(25) {
					t.Fatalf("unexpected body: %#v", b)
				}
			},
		},
		{
			name:     "space-history save",
			args:     []string{"space-history", "save", "--progress", "已完成巡检", "--result", "无异常"},
			wantPath: "/kiko-cli/space-history/save",
			check: func(t *testing.T, b map[string]any) {
				if b["progress"] != "已完成巡检" || b["result"] != "无异常" {
					t.Fatalf("unexpected body: %#v", b)
				}
			},
		},
		{
			name:     "media edit-image",
			args:     []string{"media", "edit-image", "--source-kind", "artifact", "--source-id", "art-1", "--prompt", "改成蓝色", "--request-key", "rk-1"},
			wantPath: "/kiko-cli/media/edit-image",
			check: func(t *testing.T, b map[string]any) {
				src, _ := b["source"].(map[string]any)
				if src["kind"] != "artifact" || src["id"] != "art-1" {
					t.Fatalf("unexpected source: %#v", b["source"])
				}
			},
		},
		{
			name:     "xhs propose-note multi images",
			args:     []string{"xhs", "propose-note", "--title", "周末探店", "--content", "太好吃了", "--image-path", "a.png", "--image-path", "b.png"},
			wantPath: "/kiko-cli/xhs/propose-note",
			check: func(t *testing.T, b map[string]any) {
				paths, _ := b["image_paths"].([]any)
				if len(paths) != 2 || paths[0] != "a.png" || paths[1] != "b.png" {
					t.Fatalf("unexpected image_paths: %#v", b["image_paths"])
				}
			},
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			var out, errBuf bytes.Buffer
			code := Run(tc.args, nil, &out, &errBuf, lookup, "dev")
			if code != 0 {
				t.Fatalf("code=%d stderr=%s", code, errBuf.String())
			}
			if gotPath != tc.wantPath {
				t.Fatalf("got path %q, want %q", gotPath, tc.wantPath)
			}
			tc.check(t, gotBody)
		})
	}
}

func TestInputFileAndStdinAndErrorCodes(t *testing.T) {
	const grant = "preview.signature"
	var gotBody map[string]any
	port, closeSrv := startMockProxy(t, grant, func(_ string, body map[string]any) (int, any) {
		gotBody = body
		if body["prompt"] == "forbidden" {
			return http.StatusForbidden, map[string]any{"error": map[string]string{"code": "forbidden", "message": "无权访问"}}
		}
		return http.StatusOK, map[string]any{"path": "gen.png"}
	})
	defer closeSrv()

	lookup := func(k string) (string, bool) {
		if k == EnvPort {
			return port, true
		}
		if k == EnvGrant {
			return grant, true
		}
		return "", false
	}

	// Read from stdin + flag override
	var out, errBuf bytes.Buffer
	code := Run([]string{"media", "image", "--input-file", "-", "--request-key", "rk-override"}, strings.NewReader(`{"prompt":"cats","request_key":"rk-old"}`), &out, &errBuf, lookup, "dev")
	if code != 0 || gotBody["prompt"] != "cats" || gotBody["request_key"] != "rk-override" {
		t.Fatalf("stdin failed: code=%d body=%#v err=%s", code, gotBody, errBuf.String())
	}

	// Read from file
	tmp := filepath.Join(t.TempDir(), "payload.json")
	if err := os.WriteFile(tmp, []byte(`{"prompt":"forbidden","request_key":"rk-2"}`), 0o600); err != nil {
		t.Fatal(err)
	}
	out.Reset()
	errBuf.Reset()
	code = Run([]string{"media", "image", "--input-file", tmp}, nil, &out, &errBuf, lookup, "dev")
	if code != 2 || !strings.Contains(errBuf.String(), "forbidden") {
		t.Fatalf("expected exit 2 with error JSON, got code=%d stderr=%q", code, errBuf.String())
	}

	// Missing env
	out.Reset()
	errBuf.Reset()
	code = Run([]string{"schedule", "list"}, nil, &out, &errBuf, func(string) (string, bool) { return "", false }, "dev")
	if code != 2 || !strings.Contains(errBuf.String(), "cli_unauthorized") {
		t.Fatalf("expected unauthorized error, got code=%d stderr=%q", code, errBuf.String())
	}
}

func TestTransportFailureEmitsCLIRecoveryForMutatingCommands(t *testing.T) {
	// Closed server port guarantees a deterministic transport failure.
	srv := httptest.NewServer(http.NotFoundHandler())
	_, port, err := net.SplitHostPort(srv.Listener.Addr().String())
	if err != nil {
		t.Fatal(err)
	}
	srv.Close()

	lookup := func(k string) (string, bool) {
		switch k {
		case EnvPort:
			return port, true
		case EnvGrant:
			return "preview.sig", true
		default:
			return "", false
		}
	}

	for _, tc := range []struct {
		args        []string
		wantRecover bool
		wantTool    string
		wantAction  string
	}{
		{[]string{"todo", "create", "--instruction", "整理周报"}, true, "kiko todo list", "query"},
		{[]string{"schedule", "create", "--instruction", "每日巡检", "--schedule", `{"frequency":"daily","times":["09:00"]}`}, true, "kiko schedule list", "query"},
		{[]string{"schedule", "update", "--schedule-id", "sched-1", "--enabled", "false"}, true, "kiko schedule list", "query"},
		{[]string{"media", "video", "--prompt", "日出", "--request-key", "rk-1"}, true, "kiko media video", "query"},
		{[]string{"xhs", "submit-note", "--proposal-id", "prop-1"}, true, "", "reply_text"},
		{[]string{"schedule", "list"}, false, "", ""},
	} {
		var out, errBuf bytes.Buffer
		code := Run(tc.args, nil, &out, &errBuf, lookup, "dev")
		if code != 1 {
			t.Fatalf("%v: expected exit 1, got %d (stderr=%s)", tc.args, code, errBuf.String())
		}
		var body struct {
			Error    map[string]string `json:"error"`
			Recovery *struct {
				Action       string            `json:"action"`
				Outcome      string            `json:"outcome"`
				Tool         string            `json:"tool"`
				Arguments    map[string]string `json:"arguments"`
				Instructions string            `json:"instructions"`
			} `json:"recovery"`
		}
		if err := json.Unmarshal(errBuf.Bytes(), &body); err != nil {
			t.Fatalf("%v: invalid stderr JSON %q: %v", tc.args, errBuf.String(), err)
		}
		if body.Error["code"] != "cli_transport_failed" {
			t.Fatalf("%v: unexpected error code %#v", tc.args, body.Error)
		}
		if !tc.wantRecover {
			if body.Recovery != nil {
				t.Fatalf("%v: read-only command should not emit unknown-outcome recovery: %#v", tc.args, body.Recovery)
			}
			continue
		}
		if body.Recovery == nil || body.Recovery.Outcome != "unknown" || body.Recovery.Action != tc.wantAction || body.Recovery.Tool != tc.wantTool {
			t.Fatalf("%v: unexpected recovery: %#v", tc.args, body.Recovery)
		}
		if strings.Contains(errBuf.String(), "task_card_todo_list") || strings.Contains(errBuf.String(), "task_card_schedule_list") {
			t.Fatalf("%v: retired MCP name leaked: %s", tc.args, errBuf.String())
		}
	}
}

func TestCLIHTTPRejectionsAndTemporaryFailures(t *testing.T) {
	const grant = "preview.signature"
	for _, tc := range []struct {
		status int
		code   string
		exit   int
	}{
		{http.StatusNotFound, "resource_not_found", 2},
		{http.StatusConflict, "delegation_input_changed", 2},
		{http.StatusRequestEntityTooLarge, "payload_too_large", 2},
		{http.StatusRequestTimeout, "request_timeout", 1},
		{http.StatusTooManyRequests, "rate_limited", 1},
		{http.StatusServiceUnavailable, "dependency_unavailable", 1},
	} {
		t.Run(tc.code, func(t *testing.T) {
			port, closeSrv := startMockProxy(t, grant, func(string, map[string]any) (int, any) {
				return tc.status, map[string]any{"error": map[string]string{"code": tc.code}}
			})
			defer closeSrv()
			env := map[string]string{EnvGrant: grant, EnvPort: port}
			var out, stderr bytes.Buffer
			exit := Run([]string{"todo", "list"}, nil, &out, &stderr, func(key string) (string, bool) {
				value, ok := env[key]
				return value, ok
			}, "dev")
			if exit != tc.exit || out.Len() != 0 || !strings.Contains(stderr.String(), tc.code) {
				t.Fatalf("HTTP %d: exit=%d stdout=%q stderr=%q", tc.status, exit, out.String(), stderr.String())
			}
		})
	}
}

func TestCLIRejectsTrailingAndOversizedJSONBeforeRequest(t *testing.T) {
	file := filepath.Join(t.TempDir(), "params.json")
	if err := os.WriteFile(file, []byte("{} trailing"), 0o600); err != nil {
		t.Fatal(err)
	}
	for _, tc := range []struct {
		name  string
		args  []string
		stdin string
		want  string
	}{
		{"json text", []string{"todo", "list", "--json", "{} trailing"}, "", "只允许一个 JSON 值"},
		{"two values", []string{"todo", "list", "--json", "{} {}"}, "", "只允许一个 JSON 值"},
		{"file", []string{"todo", "list", "--input-file", file}, "", "只允许一个 JSON 值"},
		{"stdin", []string{"todo", "list", "--input-file", "-"}, "{} []", "只允许一个 JSON 值"},
		{"oversize stdin", []string{"todo", "list", "--input-file", "-"}, "{}" + strings.Repeat(" ", 2<<20), "不能超过 2 MiB"},
		{"nested flag", []string{"schedule", "create", "--instruction", "巡检", "--schedule", "{} trailing"}, "", "只允许一个 JSON 值"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			var out, stderr bytes.Buffer
			exit := Run(tc.args, strings.NewReader(tc.stdin), &out, &stderr, func(string) (string, bool) { return "", false }, "dev")
			if exit != 2 || out.Len() != 0 || !strings.Contains(stderr.String(), tc.want) {
				t.Fatalf("exit=%d stdout=%q stderr=%q", exit, out.String(), stderr.String())
			}
		})
	}
	var payload map[string]any
	if err := decodeObject([]byte("{} \t\r\n"), &payload); err != nil || payload == nil {
		t.Fatalf("valid trailing whitespace must be accepted: %#v, %v", payload, err)
	}
}
