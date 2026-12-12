package integration

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"reflect"
	"strings"
	"testing"

	"github.com/unrealm-ai/kikoteam/backend/internal/platform/service"
)

func TestFeishuWritesUseFixedVendorRoutes(t *testing.T) {
	cases := []struct {
		tool, plugin, method, path, args, body, response, receipt string
	}{
		{"feishu_create_document", "feishu", "POST", "/docx/v1/documents", `{"title":"Test","folder_token":"fldTest"}`, `{"title":"Test","folder_token":"fldTest"}`, `{"document":{"document_id":"docTest","revision_id":1}}`, "docTest"},
		{"feishu_get_document_metadata", "feishu", "GET", "/docx/v1/documents/docTest", `{"document_id":"docTest"}`, "", `{"document":{"document_id":"docTest","revision_id":1}}`, "docTest"},
		{"feishu_list_document_blocks", "feishu", "GET", "/docx/v1/documents/docTest/blocks?document_revision_id=1&page_size=10", `{"document_id":"docTest","revision_id":1}`, "", `{"items":[{"block_id":"childTest"}]}`, "childTest"},
		{"feishu_append_document_text", "feishu", "POST", "/docx/v1/documents/docTest/blocks/docTest/children?document_revision_id=1", `{"document_id":"docTest","revision_id":1,"paragraphs":["One","Two"]}`, `{"children":[{"block_type":2,"text":{"elements":[{"text_run":{"content":"One"}}]}},{"block_type":2,"text":{"elements":[{"text_run":{"content":"Two"}}]}}],"index":-1}`, `{"children":[{"block_id":"childTest"}],"document_revision_id":2}`, "childTest"},
		{"feishu_update_document_text", "feishu", "PATCH", "/docx/v1/documents/docTest/blocks/childTest?document_revision_id=2", `{"document_id":"docTest","revision_id":2,"block_id":"childTest","text":"Replaced"}`, `{"update_text_elements":{"elements":[{"text_run":{"content":"Replaced"}}]}}`, `{"block":{"block_id":"childTest"},"document_revision_id":3}`, "childTest"},
		{"feishu_create_spreadsheet", "feishu-workbooks", "POST", "/sheets/v3/spreadsheets", `{"title":"Workbook"}`, `{"title":"Workbook"}`, `{"spreadsheet":{"spreadsheet_token":"shtTest"}}`, "shtTest"},
		{"feishu_update_spreadsheet_values", "feishu-workbooks", "PUT", "/sheets/v2/spreadsheets/shtTest/values", `{"spreadsheet_token":"shtTest","range":"sheet!A1:B2","values":[["a",3],[true,"c"]]}`, `{"valueRange":{"range":"sheet!A1:B2","values":[["a",3],[true,"c"]]}}`, `{"spreadsheetToken":"shtTest","updatedCells":4}`, "shtTest"},
		{"feishu_create_bitable", "feishu-workbooks", "POST", "/bitable/v1/apps", `{"name":"Base","folder_token":"fldTest"}`, `{"name":"Base","folder_token":"fldTest"}`, `{"app":{"app_token":"appTest","default_table_id":"tblTest"}}`, "tblTest"},
		{"feishu_create_bitable_record", "feishu-workbooks", "POST", "/bitable/v1/apps/appTest/tables/tblTest/records", `{"app_token":"appTest","table_id":"tblTest","fields":{"Name":"Example"}}`, `{"fields":{"Name":"Example"}}`, `{"record":{"record_id":"recTest","fields":{"Name":"UNRELATED_VALUE"}}}`, "recTest"},
		{"feishu_update_bitable_record", "feishu-workbooks", "PUT", "/bitable/v1/apps/appTest/tables/tblTest/records/recTest", `{"app_token":"appTest","table_id":"tblTest","record_id":"recTest","fields":{"Amount":13}}`, `{"fields":{"Amount":13}}`, `{"record":{"record_id":"recTest"}}`, "recTest"},
		{"feishu_create_wiki_page", "feishu-wiki", "POST", "/wiki/v2/spaces/123/nodes", `{"space_id":"123","parent_node_token":"pTest","title":"Wiki"}`, `{"title":"Wiki","parent_node_token":"pTest","obj_type":"docx","node_type":"origin"}`, `{"node":{"node_token":"wikTest","obj_token":"docTest"}}`, "wikTest"},
		{"feishu_rename_wiki_page", "feishu-wiki", "POST", "/wiki/v2/spaces/123/nodes/wikTest/update_title", `{"space_id":"123","node_token":"wikTest","title":"New name"}`, `{"title":"New name"}`, `{}`, "ok"},
		{"feishu_create_task", "feishu-tasks", "POST", "/task/v2/tasks", `{"summary":"Test","description":"Example"}`, `{"summary":"Test","description":"Example"}`, `{"task":{"guid":"taskTest","members":["UNRELATED_VALUE"]}}`, "taskTest"},
		{"feishu_update_task", "feishu-tasks", "PATCH", "/task/v2/tasks/taskTest", `{"task_guid":"taskTest","description":""}`, `{"task":{"description":""},"update_fields":["description"]}`, `{"task":{"guid":"taskTest"}}`, "taskTest"},
		{"feishu_create_calendar_event", "feishu-calendar", "POST", "/calendar/v4/calendars/team@group.calendar.feishu.cn/events", `{"calendar_id":"team@group.calendar.feishu.cn","summary":"Test","start_time":1765528400,"end_time":1765529000}`, `{"summary":"Test","start_time":{"timestamp":"1765528400"},"end_time":{"timestamp":"1765529000"},"need_notification":false,"visibility":"private"}`, `{"event":{"event_id":"evtTest","attendees":["UNRELATED_VALUE"]}}`, "evtTest"},
		{"feishu_update_calendar_event", "feishu-calendar", "PATCH", "/calendar/v4/calendars/team@group.calendar.feishu.cn/events/evtTest", `{"calendar_id":"team@group.calendar.feishu.cn","event_id":"evtTest","summary":"Test"}`, `{"summary":"Test","need_notification":false}`, `{"event":{"event_id":"evtTest"}}`, "evtTest"},
	}
	if len(cases) != len(feishuEditRoutes) {
		t.Fatal("every authored route needs a wire fixture")
	}
	for _, tc := range cases {
		t.Run(tc.tool, func(t *testing.T) {
			hits := 0
			p := feishuEditMock(t, func(r *http.Request) (*http.Response, error) {
				hits++
				if r.Method != tc.method || r.URL.String() != feishuBusinessEndpoint+tc.path {
					t.Fatalf("unexpected route: %s %s", r.Method, r.URL)
				}
				if tc.body == "" {
					if r.Body != nil {
						t.Fatal("GET request contained a body")
					}
				} else {
					if r.Header.Get("Content-Type") != "application/json" {
						t.Fatal("missing request content type")
					}
					assertFeishuBody(t, r.Body, tc.body)
				}
				return fixtureResponse(`{"code":0,"data":` + tc.response + `,"msg":"UNRELATED_VALUE"}`), nil
			})
			got, err := p.CallTool(context.Background(), feishuEditFixturePlugin(tc.plugin), tc.tool, json.RawMessage(tc.args))
			if hits != 1 || err != nil || !strings.Contains(string(got), `"isError":false`) ||
				!strings.Contains(string(got), tc.receipt) || strings.Contains(string(got), "UNRELATED_VALUE") {
				t.Fatalf("calls=%d result=%s err=%v", hits, got, err)
			}
		})
	}
}

func feishuEditMock(t *testing.T, dataHandler catalogTransport) *MCPProber {
	t.Helper()
	return &MCPProber{Client: &http.Client{Transport: catalogTransport(func(r *http.Request) (*http.Response, error) {
		if r.URL.Scheme != "https" || r.URL.Host != "open.feishu.cn" || r.Header.Get("X-Lark-MCP-TAT") != "" {
			t.Fatalf("wrong destination or unexpected internal header: %s", r.URL)
		}
		if r.URL.Path == "/open-apis/auth/v3/tenant_access_token/internal" {
			if r.Method != http.MethodPost || r.Header.Get("Authorization") != "" {
				t.Fatal("wrong token exchange")
			}
			assertFeishuBody(t, r.Body, `{"app_id":"cli_fixture","app_secret":"fixture_secret"}`)
			return fixtureResponse(`{"code":0,"tenant_access_token":"fixture_token"}`), nil
		}
		if r.Header.Get("Authorization") != "Bearer fixture_token" {
			t.Fatal("request did not use the bound app tenant token")
		}
		return dataHandler(r)
	})}}
}

func feishuEditFixturePlugin(key string) service.RuntimePlugin {
	id := service.CatalogID("plugin", key)
	def, _ := service.BusinessAdapter(id)
	tools := make([]service.MCPTool, 0, len(def.Tools))
	for _, name := range def.Tools {
		tools = append(tools, service.MCPTool{Name: name})
	}
	return service.RuntimePlugin{PluginID: id, Endpoint: def.Endpoint, Headers: map[string]string{
		def.Header: `{"app_id":"cli_fixture","app_secret":"fixture_secret"}`,
	}, Tools: tools}
}

func assertFeishuBody(t *testing.T, body io.Reader, wanted string) {
	t.Helper()
	var got, want any
	if err := json.NewDecoder(body).Decode(&got); err != nil {
		t.Fatal(err)
	}
	if err := json.Unmarshal([]byte(wanted), &want); err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("wire body got %+v expected %+v", got, want)
	}
}

func TestFeishuWriteRejectsUnsafeOrInvalidInputBeforeNetwork(t *testing.T) {
	p := &MCPProber{Client: &http.Client{Transport: catalogTransport(func(_ *http.Request) (*http.Response, error) {
		t.Fatal("invalid input contacted the network")
		return nil, nil
	})}}
	for _, tc := range []struct{ tool, plugin, args string }{
		{"feishu_create_document", "feishu", `{"title":" \t "}`},
		{"feishu_create_document", "feishu", `{"title":"Test","access_token":"substitute"}`},
		{"feishu_update_document_text", "feishu", `{"document_id":"doc","block_id":"b","revision_id":-1,"text":"x"}`},
		{"feishu_update_document_text", "feishu", `{"document_id":"https://example.invalid","block_id":"b","revision_id":1,"text":"x"}`},
		{"feishu_update_spreadsheet_values", "feishu-workbooks", `{"spreadsheet_token":"sht","range":"sheet!A1:B1","values":[["only one"]]}`},
		{"feishu_update_spreadsheet_values", "feishu-workbooks", `{"spreadsheet_token":"sht","range":"sheet!A1","values":[[" =SUM(A2:A3)"]]}`},
		{"feishu_create_bitable_record", "feishu-workbooks", `{"app_token":"app","table_id":"tbl","fields":{"":{"name":"unused"}}}`},
		{"feishu_update_task", "feishu-tasks", `{"task_guid":"test"}`},
		{"feishu_update_task", "feishu-tasks", `{"task_guid":"test","summary":"test","members":["someone"]}`},
		{"feishu_create_calendar_event", "feishu-calendar", `{"calendar_id":"..","summary":"Test","start_time":100,"end_time":110}`},
		{"feishu_create_calendar_event", "feishu-calendar", `{"calendar_id":"test","summary":"Test","start_time":100,"end_time":110,"need_notification":true}`},
		{"feishu_create_calendar_event", "feishu-calendar", `{"calendar_id":"test","summary":"Test","start_time":100,"end_time":99}`},
		{"feishu_update_calendar_event", "feishu-calendar", `{"calendar_id":"test","event_id":"evt","start_time":100}`},
	} {
		t.Run(tc.tool+"/"+tc.args, func(t *testing.T) {
			got, err := p.CallTool(context.Background(), feishuEditFixturePlugin(tc.plugin), tc.tool, json.RawMessage(tc.args))
			if err != nil || !strings.Contains(string(got), `"isError":true`) {
				t.Fatalf("unexpected argument handling: got=%s err=%v", got, err)
			}
		})
	}
	readOnly := feishuEditFixturePlugin("feishu")
	readOnly.Tools = []service.MCPTool{{Name: "fetch-doc"}, {Name: "list-docs"}}
	for _, chosen := range []service.RuntimePlugin{
		readOnly,
		feishuEditFixturePlugin("feishu-tasks"),
		{PluginID: service.CatalogID("plugin", "feishu"), Endpoint: "https://example.invalid", Headers: map[string]string{"X-Lark-MCP-TAT": "fixture"}},
		{PluginID: service.CatalogID("plugin", "feishu"), Endpoint: "https://mcp.feishu.cn/mcp"},
	} {
		if _, err := p.CallTool(context.Background(), chosen, "feishu_create_document", json.RawMessage(`{"title":"Test"}`)); err == nil {
			t.Fatal("write accepted an unpinned tool, foreign plugin, endpoint or missing authorization")
		}
	}
}

func TestFeishuWriteUnknownDoesNotRetryOrLeakError(t *testing.T) {
	for _, tc := range []struct {
		name    string
		handler func(*http.Request) (*http.Response, error)
		want    string
	}{
		{"transport", func(*http.Request) (*http.Response, error) {
			return nil, errors.New("PRIVATE_FIXTURE")
		}, "不要直接重试"},
		{"malformed", func(*http.Request) (*http.Response, error) { return fixtureResponse("PRIVATE_FIXTURE"), nil }, "不要直接重试"},
		{"vendor_rejected", func(*http.Request) (*http.Response, error) {
			return fixtureResponse(`{"code":99991672,"msg":"PRIVATE_FIXTURE"}`), nil
		}, "拒绝访问"},
		{"missing_receipt", func(*http.Request) (*http.Response, error) {
			return fixtureResponse(`{"code":0,"data":{},"msg":"PRIVATE_FIXTURE"}`), nil
		}, "不要直接重试"},
		{"missing_document_id", func(*http.Request) (*http.Response, error) {
			return fixtureResponse(`{"code":0,"data":{"document":{"revision_id":1}}}`), nil
		}, "不要直接重试"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			calls := 0
			p := feishuEditMock(t, func(r *http.Request) (*http.Response, error) {
				calls++
				return tc.handler(r)
			})
			got, err := p.CallTool(context.Background(), feishuEditFixturePlugin("feishu"), "feishu_create_document", json.RawMessage(`{"title":"Test"}`))
			if calls != 1 || err != nil || !strings.Contains(string(got), `"isError":true`) ||
				!strings.Contains(string(got), tc.want) || strings.Contains(string(got), "PRIVATE_FIXTURE") {
				t.Fatalf("calls=%d got=%s err=%v", calls, got, err)
			}
		})
	}
}
