package integration

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"strconv"
	"strings"
	"testing"

	"github.com/unrealm-ai/kikoteam/backend/internal/platform/service"
	contract "github.com/unrealm-ai/kikoteam/contracts/mcp"
)

type wecomTestTransport func(*http.Request) (*http.Response, error)

func (f wecomTestTransport) RoundTrip(req *http.Request) (*http.Response, error) { return f(req) }

const wecomTestCredentials = `{"app_id":"bot_demonstration","app_secret":"secret-demonstration"}`

func wecomTestRuntime(key, name string) service.RuntimePlugin {
	return service.RuntimePlugin{
		PluginID: service.CatalogID("plugin", key), Endpoint: wecomBusinessBase,
		Headers: map[string]string{wecomBusinessHeader: wecomTestCredentials},
		Tools:   []service.MCPTool{{Name: name}},
	}
}

func wecomTestReply(t *testing.T, value any) *http.Response {
	t.Helper()
	wire, err := json.Marshal(value)
	if err != nil {
		t.Fatal(err)
	}
	return &http.Response{StatusCode: http.StatusOK, Body: io.NopCloser(strings.NewReader(string(wire)))}
}

func wecomTestPayload(t *testing.T, req *http.Request) string {
	t.Helper()
	var payload map[string]string
	if err := json.NewDecoder(req.Body).Decode(&payload); err != nil {
		t.Fatal(err)
	}
	return payload["payload"]
}

func wecomTestGateway(t *testing.T, text string) *http.Response {
	t.Helper()
	message, err := json.Marshal(map[string]string{"result": text})
	if err != nil {
		t.Fatal(err)
	}
	return wecomTestReply(t, map[string]any{"errcode": 0, "results_json": string(message)})
}

func wecomTestAuth(t *testing.T, req *http.Request) *http.Response {
	t.Helper()
	if req.Header.Get("Authorization") != "" || req.Header.Get(wecomBusinessHeader) != "" {
		t.Fatal("auth bootstrap should not send a credential header")
	}
	var in struct {
		ID      string `json:"bot_id"`
		Time    int64  `json:"time"`
		Nonce   string `json:"nonce"`
		Signing string `json:"signature"`
		Source  int    `json:"bind_source"`
	}
	if err := json.NewDecoder(req.Body).Decode(&in); err != nil {
		t.Fatal(err)
	}
	sig := sha256.Sum256([]byte("secret-demonstration" + in.ID + strconv.FormatInt(in.Time, 10) + in.Nonce))
	if in.ID != "bot_demonstration" || in.Time <= 0 || in.Nonce == "" || in.Source != 1 || in.Signing != hex.EncodeToString(sig[:]) {
		t.Fatal("incorrect signed authentication")
	}
	return wecomTestReply(t, map[string]any{"errcode": 0, "token": "test-bearer-not-for-model"})
}

func TestWecomBusinessReadDocumentTitle(t *testing.T) {
	ctx := context.Background()
	log := []string{}
	prober := MCPProber{Client: &http.Client{Transport: wecomTestTransport(func(req *http.Request) (*http.Response, error) {
		log = append(log, req.URL.Path)
		if req.Method != http.MethodPost || req.URL.Scheme != "https" || req.URL.Host != "qyapi.weixin.qq.com" || req.URL.RawQuery != "" || req.Header.Get(wecomBusinessHeader) != "" {
			t.Fatalf("unexpected request: %s", req.URL.Path)
		}
		if req.URL.Path == wecomBusinessAuth {
			return wecomTestAuth(t, req), nil
		}
		if req.Header.Get("Authorization") != "Bearer test-bearer-not-for-model" {
			t.Fatal("missing bearer")
		}
		switch req.URL.Path {
		case wecomBusinessDiscovery:
			if payload := wecomTestPayload(t, req); payload != `{"service":"doc"}` {
				t.Fatal(payload)
			}
			return wecomTestGateway(t, `{"base_url":"https://qyapi.weixin.qq.com/cli/","methods":{"search":{"http_method":"POST","path":"/doc/search"}}}`), nil
		case "/cli/doc/search":
			payload := wecomTestPayload(t, req)
			want := `{"limit":10,"keywords":["work plan"],"search_scope":"title"}`
			if payload != want {
				t.Fatalf("payload = %s; want %s", payload, want)
			}
			return wecomTestGateway(t, `{"docs":[{"docid":"a1_user_test","doc_name":"test plan","url":"https://unexpected.invalid/file","title_highlight":["don't traverse returned links"],"extra":{"token":"test-bearer-not-for-model"}}],"has_more":false}`), nil
		default:
			t.Fatalf("Unexpected outbound path: %s", req.URL.Path)
			return nil, nil
		}
	})}}
	plugin := wecomTestRuntime("wecom-docs", "wecom_search_documents")
	data, err := prober.CallTool(ctx, plugin, "wecom_search_documents", json.RawMessage(`{"query":"work plan"}`))
	if err != nil || !strings.Contains(string(data), "test plan") || strings.Contains(string(data), "test-bearer") || strings.Contains(string(data), "unexpected.invalid") || len(log) != 3 {
		t.Fatalf("result: %s, err: %v; requests: %v", data, err, log)
	}
}

func TestWecomBusinessForbiddenRouteNeverRuns(t *testing.T) {
	for name, schema := range map[string]string{
		"write":                        `{"methods":{"search":{"http_method":"POST","path":"/doc/delete"}}}`,
		"absolute":                     `{"methods":{"search":{"http_method":"POST","path":"https://untrusted.invalid/doc/search"}}}`,
		"same host credential leakage": `{"methods":{"search":{"http_method":"POST","path":"/doc/search?key=secret"}}}`,
		"service override":             `{"base_url":"https://untrusted.invalid/cli","methods":{"search":{"http_method":"POST","path":"/doc/search"}}}`,
		"route override":               `{"methods":{"search":{"base_url":"https://untrusted.invalid/cli","http_method":"POST","path":"/doc/search"}}}`,
		"unknown":                      `{"methods":{"delete":{"http_method":"POST","path":"/doc/search"}}}`,
	} {
		t.Run(name, func(t *testing.T) {
			var calls int
			p := MCPProber{Client: &http.Client{Transport: wecomTestTransport(func(req *http.Request) (*http.Response, error) {
				calls++
				switch req.URL.Path {
				case wecomBusinessAuth:
					return wecomTestAuth(t, req), nil
				case wecomBusinessDiscovery:
					return wecomTestGateway(t, schema), nil
				default:
					t.Fatal("unexpected business operation")
					return nil, nil
				}
			})}}
			data, err := p.callWecomBusiness(context.Background(), wecomTestRuntime("wecom-docs", "wecom_search_documents"), "wecom_search_documents", json.RawMessage(`{"query":"safe"}`))
			if err == nil || data != nil || calls != 2 {
				t.Fatalf("unexpected result: %s %v calls=%d", data, err, calls)
			}
		})
	}
}

func TestWecomBusinessPermissionResponseAndNotes(t *testing.T) {
	name := "wecom_get_meeting"
	op := wecomBusinessMethods[name]
	src := map[string]json.RawMessage{"meetings": json.RawMessage(`[
		{"meeting_id":"m1","has_note_permission":false,"notes":[{"note_content":"unpermitted"}]},
		{"meeting_id":"m2","has_note_permission":true,"notes":[{"note_content":"usable summary test-bearer-not-for-model","todo_content":"not queried"}],"joining_url":"https://private.invalid"}]`)}
	data, err := projectWecomBusiness(name, op, src, "test-bearer-not-for-model", "secret-demonstration")
	if err != nil || !strings.Contains(string(data), "usable summary") || strings.Contains(string(data), "unpermitted") || strings.Contains(string(data), "test-bearer") || strings.Contains(string(data), "private.invalid") || strings.Contains(string(data), "not queried") {
		t.Fatalf("unexpected result %s: %v", data, err)
	}
	doc := map[string]json.RawMessage{"docid": json.RawMessage(`"example"`), "file_path": json.RawMessage(`"/fake/download.md"`)}
	data, err = projectWecomBusiness("wecom_get_document", wecomBusinessMethods["wecom_get_document"], doc, "test-bearer-not-for-model", "secret-demonstration")
	var apiErr *service.Error
	if data != nil || !errors.As(err, &apiErr) || apiErr.Code != "wecom_business_content_unavailable" {
		t.Fatalf("file result = %s, %v", data, err)
	}
}

func TestWecomBusinessProbeDoesNotReadRecords(t *testing.T) {
	var calls int
	p := MCPProber{Client: &http.Client{Transport: wecomTestTransport(func(req *http.Request) (*http.Response, error) {
		calls++
		switch req.URL.Path {
		case wecomBusinessAuth:
			return wecomTestAuth(t, req), nil
		case wecomBusinessDiscovery:
			if payload := wecomTestPayload(t, req); payload != `{"service":"calendar"}` {
				t.Fatal(payload)
			}
			return wecomTestGateway(t, `{"resources":{"schedules":{"methods":{"list":{"http_method":"POST","path":"/calendar/schedules/list"}}}}}`), nil
		default:
			t.Fatalf("Probing should not fetch business records: %s", req.URL.Path)
			return nil, nil
		}
	})}}
	plugin := service.Plugin{ID: service.CatalogID("plugin", "wecom-calendar"), Scope: "official", Endpoint: wecomBusinessBase, AuthType: "api_key", HeaderName: wecomBusinessHeader}
	plugin.ChannelBusinessTools = []service.MCPTool{{Name: "wecom_list_calendar_events"}}
	if loaded, err := p.probeWecomBusiness(context.Background(), plugin, wecomTestCredentials); err != nil || calls != 2 || len(loaded) != 1 {
		t.Fatalf("probe calls=%d err=%v", calls, err)
	}
}

func TestWecomBusinessContractsAndBoundedArguments(t *testing.T) {
	for name := range wecomBusinessMethods {
		if _, err := contract.Load(name, false); err != nil {
			t.Fatalf("contract %s: %v", name, err)
		}
	}
	for _, test := range []struct {
		tool, data string
		valid      bool
	}{
		{"wecom_get_todo", `{"todo_id":"td_test"}`, true},
		{"wecom_get_todo", `{"todo_id":"https://file.invalid/a"}`, false},
		{"wecom_get_todo", `{"todo_id":"td_test","method":"delete"}`, false},
		{"wecom_get_todo", `null`, false},
		{"wecom_list_todos", `{}`, true},
		{"wecom_list_todos", `{"limit":21}`, false},
		{"wecom_list_calendar_events", `{"begin_time":"2026-11-01 16:00:00","end_time":"2026-11-01 17:00:00"}`, true},
		{"wecom_list_calendar_events", `{"begin_time":"2026-11-01 16:00:00","end_time":"2026-12-31 17:00:00"}`, false},
		{"wecom_read_spreadsheet_range", `{"docid":"s1_test","sheet":"source","range":"A1:H100"}`, true},
		{"wecom_read_spreadsheet_range", `{"docid":"s1_test","sheet":"source","range":"A1:H101"}`, false},
		{"wecom_read_spreadsheet_range", `{"docid":"s1_test","sheet":"source","range":"H1:A100"}`, false},
	} {
		_, ok := wecomBusinessInput(test.tool, []byte(test.data))
		if ok != test.valid {
			t.Errorf("%s with %s = %t; want %t", test.tool, test.data, ok, test.valid)
		}
	}
}
