package integration

import (
	"encoding/json"
	"errors"
	"net/http"
	"reflect"
	"strings"
	"testing"

	"github.com/unrealm-ai/kikonow/backend/internal/platform/service"
)

func TestWecomBusinessWriteWire(t *testing.T) {
	tests := []struct {
		plugin, name, args, payload, response, id string
	}{
		{"wecom-docs", "wecom_create_document", `{"media_id":"mc_fixture","file_name":"sample.docx"}`, `{"media_id":"mc_fixture","file_name":"sample.docx","doc_type":"doc"}`, `{"docid":"doc_fixture","task_status":"succ"}`, "doc_fixture"},
		{"wecom-docs", "wecom_append_document", `{"docid":"doc_fixture","content":"first\nsecond"}`, `{"docid":"doc_fixture","content":"first\nsecond"}`, `{}`, "doc_fixture"},
		{"wecom-docs", "wecom_rename_document", `{"docid":"doc_fixture","new_name":"new title"}`, `{"docid":"doc_fixture","new_name":"new title"}`, `{}`, "doc_fixture"},
		{"wecom-workbooks", "wecom_create_spreadsheet_tab", `{"docid":"doc_fixture","name":"new tab"}`, `{"docid":"doc_fixture","name":"new tab"}`, `{"sheet_id":"tab_fixture","name":"new tab"}`, "tab_fixture"},
		{"wecom-workbooks", "wecom_set_spreadsheet_cell", `{"docid":"doc_fixture","sheet":"tab_fixture","range":"a2","value":"=literal text"}`, `{"docid":"doc_fixture","sheet":"tab_fixture","range":"A2","cell":{"value":"=literal text"},"verify":true}`, `{"affected_range":"A2","cell":{"value":"=literal text"}}`, "A2"},
		{"wecom-workbooks", "wecom_create_smart_sheet", `{"name":"new sheet","sheet_title":"Data"}`, `{"name":"new sheet","sheet_title":"Data"}`, `{"docid":"s3_fixture"}`, "s3_fixture"},
		{"wecom-workbooks", "wecom_add_smart_sheet_record", `{"docid":"s3_fixture","sheet_title":"Data","values":{"文档标题":"test","Count":2}}`, `{"docid":"s3_fixture","sheet_title":"Data","records":[{"values":{"文档标题":"test","Count":2}}]}`, `{"records":[{"record_id":"record_fixture"}]}`, "record_fixture"},
		{"wecom-workbooks", "wecom_update_smart_sheet_record", `{"docid":"s3_fixture","sheet_title":"Data","record_id":"record_fixture","values":{"Enabled":false}}`, `{"docid":"s3_fixture","sheet_title":"Data","records":[{"record_id":"record_fixture","values":{"Enabled":false}}]}`, `{"records":[{"record_id":"record_fixture"}]}`, "record_fixture"},
		{"wecom-smartpages", "wecom_create_smart_page", `{"name":"new smart doc"}`, `{"name":"new smart doc"}`, `{"url":"https://doc.weixin.qq.com/smartpage/a1_fixture?scode=private_share_code"}`, "a1_fixture"},
		{"wecom-smartpages", "wecom_rename_smart_page", `{"docid":"a1_fixture","page_id":"page_fixture","new_name":"new page name"}`, `{"docid":"a1_fixture","rename_page":{"page_id":"page_fixture","new_name":"new page name"}}`, `{"page_id":"page_fixture"}`, "page_fixture"},
		{"wecom-meetings", "wecom_create_meeting", `{"subject":"private meeting","begin_time":"2027-01-01 09:00:00","end_time":"2027-01-01 09:30:00"}`, `{"subject":"private meeting","begin_time":"2027-01-01 09:00:00","end_time":"2027-01-01 09:30:00"}`, `{"meeting_id":"meeting_fixture","meeting_link":"https://invalid.example/private_share_code"}`, "meeting_fixture"},
		{"wecom-tasks", "wecom_create_todo", `{"title":"test todo","description":"details"}`, `{"items":[{"title":"test todo","description":"details"}]}`, `{"items":[{"success":true,"todo_id":"td_fixture"}]}`, "td_fixture"},
		{"wecom-tasks", "wecom_update_todo", `{"todo_id":"td_fixture","title":"changed"}`, `{"items":[{"todo_id":"td_fixture","title":"changed"}]}`, `{"items":[{"success":true,"todo_id":"td_fixture"}]}`, "td_fixture"},
		{"wecom-calendar", "wecom_create_calendar_event", `{"subject":"private slot","begin_time":"2027-01-01 09:00:00","end_time":"2027-01-01 09:30:00"}`, `{"subject":"private slot","begin_time":"2027-01-01 09:00:00","end_time":"2027-01-01 09:30:00","reminders":{"is_remind":false},"allow_self_join":false}`, `{"schedule_id":"sched_fixture"}`, "sched_fixture"},
		{"wecom-calendar", "wecom_update_calendar_event", `{"schedule_id":"sched_fixture","subject":"new"}`, `{"schedule_id":"sched_fixture","subject":"new"}`, `{"detail":{"schedule_id":"sched_fixture","attendees":["private-person"]}}`, "sched_fixture"},
	}
	if len(tests) != len(wecomWriteMethods) {
		t.Fatal("every write route requires a wire test")
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			method, known := wecomWriteMethods[tt.name]
			if !known || len(method.paths) != 1 {
				t.Fatal("unrecognized write")
			}
			var requests []string
			p := MCPProber{Client: &http.Client{Transport: wecomTestTransport(func(req *http.Request) (*http.Response, error) {
				requests = append(requests, req.URL.Path)
				if req.Method != http.MethodPost || req.URL.Host != "qyapi.weixin.qq.com" || req.URL.Scheme != "https" || req.URL.RawQuery != "" {
					t.Fatal("unexpected upstream request")
				}
				if req.URL.Path == wecomBusinessAuth {
					return wecomTestAuth(t, req), nil
				}
				if req.Header.Get("Authorization") != "Bearer test-bearer-not-for-model" || req.Header.Get(wecomBusinessHeader) != "" {
					t.Fatal("unexpected configured account identity")
				}
				if req.URL.Path == wecomBusinessDiscovery {
					assertWecomJSON(t, wecomTestPayload(t, req), `{"service":"`+method.service+`"}`)
					return wecomWriteDiscovery(t, method), nil
				}
				assertWecomJSON(t, wecomTestPayload(t, req), tt.payload)
				return wecomTestGateway(t, tt.response), nil
			})}}
			body, err := p.CallTool(t.Context(), wecomTestRuntime(tt.plugin, tt.name), tt.name, json.RawMessage(tt.args))
			if err != nil || !strings.Contains(string(body), tt.id) || !strings.Contains(string(body), "applied") {
				t.Fatalf("missing write receipt %q %v", body, err)
			}
			if !reflect.DeepEqual(requests, []string{wecomBusinessAuth, wecomBusinessDiscovery, "/cli" + method.paths[0]}) {
				t.Fatalf("unexpected request sequence %v", requests)
			}
			for _, omitted := range []string{"test-bearer", "secret-demonstration", "private_share_code", "private-person"} {
				if strings.Contains(string(body), omitted) {
					t.Fatalf("response leaked %s", omitted)
				}
			}
		})
	}
}

func assertWecomJSON(t *testing.T, actual, expected string) {
	t.Helper()
	var a, b any
	if json.Unmarshal([]byte(actual), &a) != nil || json.Unmarshal([]byte(expected), &b) != nil || !reflect.DeepEqual(a, b) {
		t.Fatalf("actual %s want %s", actual, expected)
	}
}

func wecomWriteDiscovery(t *testing.T, op wecomBusinessMethod) *http.Response {
	t.Helper()
	method := map[string]any{op.method: map[string]string{"http_method": "POST", "path": op.paths[0]}}
	result := map[string]any{"base_url": wecomBusinessBase}
	if op.resource == "" {
		result["methods"] = method
	} else {
		result["resources"] = map[string]any{op.resource: map[string]any{"methods": method}}
	}
	b, err := json.Marshal(result)
	if err != nil {
		t.Fatal(err)
	}
	return wecomTestGateway(t, string(b))
}

func TestWecomBusinessWriteDeniedBeforeNetwork(t *testing.T) {
	bad := []struct{ plugin, name, body string }{
		{"wecom-docs", "wecom_create_document", `{"media_id":"m123","file_name":"sample.txt","file_path":"/etc/passwd"}`},
		{"wecom-docs", "wecom_create_document", `{"media_id":"m123","file_name":"../sample.txt"}`},
		{"wecom-docs", "wecom_create_document", `{"media_id":"m123","file_name":"sample.xlsx"}`},
		{"wecom-docs", "wecom_create_document", `{"media_id":"m123","file_name":"sample.txt","overwrite_doc_id":"rec_1"}`},
		{"wecom-docs", "wecom_create_document", `{"media_id":"m123","file_name":"sample.txt","destination":"https://example.invalid"}`},
		{"wecom-docs", "wecom_append_document", `{"docid":"doc_1","content":"\u0000"}`},
		{"wecom-workbooks", "wecom_set_spreadsheet_cell", `{"docid":"d1","sheet":"t1","range":"A1:B2","value":5}`},
		{"wecom-workbooks", "wecom_set_spreadsheet_cell", `{"docid":"d1","sheet":"t1","range":"A1","value":{"formula":"=1+1"}}`},
		{"wecom-workbooks", "wecom_update_smart_sheet_record", `{"docid":"s3_fixture","sheet_title":"Data","record_id":"id1","values":{"Name":"first","Name":"last"}}`},
		{"wecom-workbooks", "wecom_update_smart_sheet_record", `{"docid":"s3_fixture","sheet_title":"Data","record_id":"id1","values":{"Owner":{"userId":"wo1"}}}`},
		{"wecom-smartpages", "wecom_rename_smart_page", `{"docid":"b1_published","page_id":"pg_1","new_name":"rename"}`},
		{"wecom-smartpages", "wecom_rename_smart_page", `{"docid":"a1_w","page_id":"pg_1","new_name":"rename","delete_page":{"page_id":"pg_2"}}`},
		{"wecom-tasks", "wecom_create_todo", `{"title":"todo","follower_ids":["wotest"]}`},
		{"wecom-tasks", "wecom_update_todo", `{"todo_id":"td_1"}`},
		{"wecom-calendar", "wecom_update_calendar_event", `{"schedule_id":"sched_1","begin_time":"2027-01-01 09:00:00"}`},
		{"wecom-calendar", "wecom_update_calendar_event", `{"schedule_id":"sched_1","begin_time":"2027-02-31 09:00:00","end_time":"2027-02-31 10:00:00"}`},
		{"wecom-calendar", "wecom_create_calendar_event", `{"subject":"private slot","begin_time":"2027-01-01 09:00:00","end_time":"2027-01-01 09:30:00","attendees":[{"userid":"wo1"}]}`},
		{"wecom-meetings", "wecom_create_meeting", `{"subject":"private meeting","begin_time":"2027-01-01 09:00:00","end_time":"2027-01-02 09:30:00"}`},
		{"wecom-meetings", "wecom_create_meeting", `{"subject":"private meeting","begin_time":"2027-01-01 09:00:00","end_time":"2027-01-01 09:30:00","attendees":[{"userid":"wo1"}]}`},
		{"wecom-docs", "wecom_create_todo", `{"title":"cross plugin"}`},
	}
	p := MCPProber{Client: &http.Client{Transport: wecomTestTransport(func(*http.Request) (*http.Response, error) {
		t.Fatal("invalid input was sent upstream")
		return nil, errors.New("unexpected remote call")
	})}}
	for _, c := range bad {
		body, err := p.CallTool(t.Context(), wecomTestRuntime(c.plugin, c.name), c.name, json.RawMessage(c.body))
		if err == nil || body != nil {
			t.Errorf("unexpected accepted request %s %s: %q", c.name, c.body, body)
		}
	}
	const action = "wecom_create_todo"
	priorVersion := wecomTestRuntime("wecom-tasks", "wecom_list_todos")
	if _, err := p.CallTool(t.Context(), priorVersion, action, json.RawMessage(`{"title":"no pinned tool"}`)); err == nil {
		t.Error("an old version was able to call the new write tool")
	}
}

func TestWecomBusinessWriteDoesNotRetryOrReportUnknownOutcomeAsSuccessful(t *testing.T) {
	for _, tc := range []struct{ name, response string }{
		{"connection_lost_after_sending", ""},
		{"unknown_pending", `{"taskid":"private_task_id"}`},
		{"unexpected_success_shape", `{"items":[{"success":true}]}`},
		{"upstream_scope_rejected", `{"errcode":851003,"errmsg":"private upstream scope"}`},
		{"item_rejected", `{"items":[{"success":false,"errmsg":"private upstream scope"}]}`},
	} {
		t.Run(tc.name, func(t *testing.T) {
			writes := 0
			op := wecomWriteMethods["wecom_create_todo"]
			p := MCPProber{Client: &http.Client{Transport: wecomTestTransport(func(req *http.Request) (*http.Response, error) {
				switch req.URL.Path {
				case wecomBusinessAuth:
					return wecomTestAuth(t, req), nil
				case wecomBusinessDiscovery:
					return wecomWriteDiscovery(t, op), nil
				default:
					writes++
					if tc.response != "" {
						return wecomTestGateway(t, tc.response), nil
					}
					return nil, errors.New("private upstream socket error")
				}
			})}}
			body, err := p.CallTool(t.Context(), wecomTestRuntime("wecom-tasks", "wecom_create_todo"), "wecom_create_todo", json.RawMessage(`{"title":"example"}`))
			if writes != 1 || body != nil || err == nil || strings.Contains(err.Error(), "private") {
				t.Fatalf("writes=%d body=%q err=%v", writes, body, err)
			}
			e, eOK := errors.AsType[*service.Error](err)
			if !eOK {
				t.Fatal("expected structured error")
			}
			expect := "wecom_write_outcome_unknown"
			if tc.name == "upstream_scope_rejected" {
				expect = "wecom_business_authorization_denied"
			}
			if tc.name == "item_rejected" {
				expect = "wecom_write_rejected"
			}
			if e.Code != expect {
				t.Fatalf("error code %s want %s", e.Code, expect)
			}
		})
	}
}

func TestWecomWriteDiscoveryIsOptionalAndPinned(t *testing.T) {
	for _, tc := range []struct {
		name, versionWrite, route string
		expected                  int
	}{
		{"legacy_read_only_version", "", `{"path":"/todo/create","http_method":"POST"}`, 1},
		{"missing_write_route", "wecom_create_todo", "", 1},
		{"remote_host_not_accepted", "wecom_create_todo", `{"path":"/todo/create","http_method":"POST","base_url":"https://example.invalid/cli"}`, 1},
		{"arbitrary_mutation_path_not_accepted", "wecom_create_todo", `{"path":"/todo/delete","http_method":"POST"}`, 1},
		{"validated_write_route", "wecom_create_todo", `{"path":"/todo/create","http_method":"POST"}`, 2},
	} {
		t.Run(tc.name, func(t *testing.T) {
			calls := 0
			p := MCPProber{Client: &http.Client{Transport: wecomTestTransport(func(req *http.Request) (*http.Response, error) {
				calls++
				switch req.URL.Path {
				case wecomBusinessAuth:
					return wecomTestAuth(t, req), nil
				case wecomBusinessDiscovery:
					schema := `{"methods":{"list":{"path":"/todo/list","http_method":"POST"}`
					if tc.route != "" {
						schema += `,"create":` + tc.route
					}
					return wecomTestGateway(t, schema+`}}`), nil
				default:
					t.Fatal("probe must never perform a write")
					return nil, errors.New("unexpected method")
				}
			})}}
			plugin := service.Plugin{ID: service.CatalogID("plugin", "wecom-tasks"), Scope: "official", Endpoint: wecomBusinessBase, AuthType: "api_key", HeaderName: wecomBusinessHeader, ChannelBusinessTools: []service.MCPTool{{Name: "wecom_list_todos"}}}
			if tc.versionWrite != "" {
				plugin.ChannelBusinessTools = append(plugin.ChannelBusinessTools, service.MCPTool{Name: tc.versionWrite})
			}
			live, err := p.Probe(t.Context(), plugin, wecomTestCredentials)
			if err != nil || len(live) != tc.expected || calls != 2 || live[0].Name != "wecom_list_todos" || (tc.expected == 2 && live[1].Name != tc.versionWrite) {
				t.Fatalf("calls=%d tools=%v err=%v", calls, live, err)
			}
		})
	}
}
