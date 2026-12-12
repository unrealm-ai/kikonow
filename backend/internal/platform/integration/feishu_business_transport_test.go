package integration

import (
	"context"
	"encoding/json"
	"io"
	"net/http"
	"strings"
	"testing"

	"github.com/unrealm-ai/kikoteam/backend/internal/platform/service"
)

type feishuBusinessRoundTripper func(*http.Request) (*http.Response, error)

func (f feishuBusinessRoundTripper) RoundTrip(req *http.Request) (*http.Response, error) {
	return f(req)
}

func TestFeishuBusinessRoutes(t *testing.T) {
	for _, tc := range []struct{ name, args, path string }{
		{"feishu_list_spreadsheet_sheets", `"spreadsheet_token":"shtExample"`, "/sheets/v3/spreadsheets/shtExample/sheets/query"},
		{"feishu_read_spreadsheet_range", `"spreadsheet_token":"shtExample","range":"A0a1!A1:C5"`, "/sheets/v2/spreadsheets/shtExample/values/A0a1%21A1:C5?valueRenderOption=ToString"},
		{"feishu_list_bitable_tables", `"app_token":"bascExample"`, "/bitable/v1/apps/bascExample/tables?page_size=20"},
		{"feishu_list_bitable_records", `"app_token":"bascExample","table_id":"tblExample","page_size":3,"page_token":"ab/c+=="`, "/bitable/v1/apps/bascExample/tables/tblExample/records/search?page_size=3&page_token=ab%2Fc%2B%3D%3D"},
		{"feishu_list_wiki_spaces", "", "/wiki/v2/spaces?page_size=20"},
		{"feishu_list_wiki_nodes", `"space_id":"123","parent_node_token":"wikExample"`, "/wiki/v2/spaces/123/nodes?page_size=20&parent_node_token=wikExample"},
		{"feishu_get_minutes", `"minute_token":"obcnq3b9jl72l83w4f149w9c"`, "/minutes/v1/minutes/obcnq3b9jl72l83w4f149w9c"},
		{"feishu_get_minutes_transcript", `"minute_token":"obcnq3b9jl72l83w4f149w9c"`, "/minutes/v1/minutes/obcnq3b9jl72l83w4f149w9c/transcript?file_format=txt&need_speaker=false&need_timestamp=true"},
		{"feishu_get_meeting", `"meeting_id":"1234"`, "/vc/v1/meetings/1234"},
		{"feishu_list_tasks", "", "/task/v2/tasks?page_size=20"},
		{"feishu_get_task", `"task_guid":"abc123-456"`, "/task/v2/tasks/abc123-456"},
		{"feishu_get_approval_status", `"instance_code":"abc123-456"`, "/approval/v4/instances/abc123-456"},
		{"feishu_list_calendars", "", "/calendar/v4/calendars?page_size=50"},
		{"feishu_list_calendars", `"page_size":1,"page_token":"calendarPage"`, "/calendar/v4/calendars?page_size=50&page_token=calendarPage"},
		{"feishu_list_calendar_events", `"calendar_id":"example@group.calendar.feishu.cn","start_time":1765528400,"end_time":1765614800`, "/calendar/v4/calendars/example@group.calendar.feishu.cn/events?end_time=1765614800&page_size=20&start_time=1765528400"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			raw := tc.args
			if raw != "" {
				raw = "{" + raw + "}"
			}
			got, valid := feishuBusinessURL(feishuBusinessRoutes[tc.name], tc.name, json.RawMessage(raw))
			if !valid || got != feishuBusinessEndpoint+tc.path {
				t.Fatalf("url=%q, valid=%v, want %q", got, valid, feishuBusinessEndpoint+tc.path)
			}
		})
	}
}

func TestFeishuBusinessInvalidArgs(t *testing.T) {
	for _, tc := range []struct{ tool, args string }{
		{"feishu_get_task", `{"task_guid":"../abc"}`},
		{"feishu_get_task", `{"task_guid":"%2e%2e"}`},
		{"feishu_get_task", `{"task_guid":null}`},
		{"feishu_get_task", `{"task_guid":"ok","task_guid":"other"}`},
		{"feishu_get_task", `{"task_guid":"ok"} {}`},
		{"feishu_get_task", `{"task_guid":"ok","endpoint":"https://other.example"}`},
		{"feishu_get_task", `{"task_guid":12}`},
		{"feishu_get_meeting", `{"meeting_id":""}`},
		{"feishu_list_tasks", `[]`},
		{"feishu_list_tasks", `{"page_size":1.75}`},
		{"feishu_list_tasks", `{"page_size":51}`},
		{"feishu_list_tasks", `{"page_size":"1"}`},
		{"feishu_list_tasks", `{"page_token":"abc\u0000"}`},
		{"feishu_list_calendar_events", `{"calendar_id":"example","start_time":1,"end_time":3000000}`},
		{"feishu_list_calendar_events", `{"calendar_id":"example","start_time":21,"end_time":20}`},
		{"feishu_list_calendar_events", `{"calendar_id":"..","start_time":1,"end_time":2}`},
		{"feishu_list_calendar_events", `{"calendar_id":"example","start_time":1}`},
		{"feishu_get_minutes_transcript", `{"minute_token":"https://example.feishu.cn/minutes/abc"}`},
	} {
		t.Run(tc.tool+"/"+tc.args, func(t *testing.T) {
			if got, ok := feishuBusinessURL(feishuBusinessRoutes[tc.tool], tc.tool, json.RawMessage(tc.args)); ok {
				t.Fatalf("unexpectedly accepted args as %q", got)
			}
		})
	}
}

func TestFeishuBusinessUsesOnlyBoundApplication(t *testing.T) {
	var paths []string
	prober := &MCPProber{Client: &http.Client{Transport: feishuBusinessRoundTripper(func(r *http.Request) (*http.Response, error) {
		if r.URL.Scheme != "https" || r.URL.Host != "open.feishu.cn" {
			t.Fatalf("unexpected destination: %s", r.URL)
		}
		paths = append(paths, r.URL.Path)
		headers := http.Header{"Content-Type": {"application/json"}}
		const tokenPath = "/open-apis/auth/v3/tenant_access_token/internal"
		switch r.URL.Path {
		case tokenPath:
			if raw, err := io.ReadAll(r.Body); err != nil || string(raw) != `{"app_id":"cli_test","app_secret":"test_app_secret"}` ||
				r.Method != http.MethodPost || r.Header.Get("Authorization") != "" {
				t.Fatalf("incorrect tenant token request")
			}
			return &http.Response{StatusCode: 200, Header: headers, Body: io.NopCloser(strings.NewReader(`{"code":0,"tenant_access_token":"test_tenant_token"}`))}, nil
		case "/open-apis/bitable/v1/apps/bascTest/tables/tblTest/records/search":
			if raw, err := io.ReadAll(r.Body); err != nil || string(raw) != "{}" || r.Method != http.MethodPost ||
				r.Header.Get("Authorization") != "Bearer test_tenant_token" || r.Header.Get("X-Lark-MCP-TAT") != "" || r.URL.Query().Get("page_size") != "7" {
				t.Fatalf("incorrect read-only records request: %s (%s)", r.Method, r.URL)
			}
			return &http.Response{StatusCode: 200, Header: headers, Body: io.NopCloser(strings.NewReader(`{"code":0,"data":{"items":[]}}`))}, nil
		default:
			t.Fatalf("unexpected provider route: %s", r.URL.Path)
			return nil, nil
		}
	})}}
	plugin := service.RuntimePlugin{
		PluginID: service.CatalogID("plugin", "feishu-workbooks"),
		Endpoint: feishuBusinessEndpoint,
		Headers:  map[string]string{"X-Lark-MCP-TAT": `{"app_id":"cli_test","app_secret":"test_app_secret"}`},
	}
	const name = "feishu_list_bitable_records"
	got, err := prober.callFeishuBusiness(context.Background(), plugin, name, json.RawMessage(`{"app_token":"bascTest","table_id":"tblTest","page_size":7}`))
	if err != nil || len(paths) != 2 || !strings.Contains(string(got), `"isError":false`) || strings.Contains(string(got), "test_tenant_token") {
		t.Fatalf("got %s, err %v paths %v", got, err, paths)
	}
	got, err = prober.callFeishuBusiness(context.Background(), plugin, name, json.RawMessage(`{"app_token":"bascTest","table_id":"tblTest","app_id":"substituted"}`))
	if err != nil || len(paths) != 2 || !strings.Contains(string(got), `"isError":true`) {
		t.Fatalf("bad arguments must fail before authorization: got %s, err %v paths %v", got, err, paths)
	}
	plugin.Endpoint = "https://other.example"
	if _, err := prober.callFeishuBusiness(context.Background(), plugin, name, nil); err == nil || len(paths) != 2 {
		t.Fatalf("must reject non-official endpoint before contacting provider")
	}
	plugin.Endpoint = feishuBusinessEndpoint
	plugin.PluginID = service.CatalogID("plugin", "feishu-calendar")
	if _, err := prober.callFeishuBusiness(context.Background(), plugin, name, nil); err == nil || len(paths) != 2 {
		t.Fatalf("must reject cross-plugin dispatch before contacting provider")
	}
}

func TestFeishuBusinessResultPrivacyAndLimits(t *testing.T) {
	for _, tc := range []struct {
		tool, media, data, want, forbidden string
		status                             int
		failed                             bool
	}{
		{"feishu_get_approval_status", "application/json", `{"code":0,"data":{"status":"APPROVED","form":"PRIVATE_FORM","task_list":["PRIVATE_TASK"],"comment_list":["PRIVATE_COMMENT"],"approval_name":"Expense"}}`, "APPROVED", "PRIVATE_", 200, false},
		{"feishu_get_task", "application/json", `{"code":99991672,"msg":"PRIVATE_TOKEN"}`, "拒绝访问", "PRIVATE_", 200, true},
		{"feishu_get_task", "application/json", `{"code":102009,"msg":"PRIVATE_VALUE"}`, "102009", "PRIVATE_", 200, true},
		{"feishu_get_task", "application/json", `{"msg":"PRIVATE_ERROR"}`, "拒绝访问", "PRIVATE_", 403, true},
		{"feishu_get_task", "application/json", `{"data":{"item":{}}}`, "未返回有效", "", 200, true},
		{"feishu_get_task", "application/json", `{"code":0,"data":{"body":"` + strings.Repeat("z", feishuBusinessTextMax) + `"}}`, "结果过大", strings.Repeat("z", 30), 200, true},
		{"feishu_get_minutes_transcript", "application/octet-stream", "转写逐字稿", "转写逐字稿", "", 200, false},
		{"feishu_get_minutes_transcript", "text/plain", `{"code":2091005,"msg":"PRIVATE_TOKEN"}`, "2091005", "PRIVATE_", 200, true},
		{"feishu_get_minutes_transcript", "text/plain", " " + strings.Repeat("中", feishuBusinessBodyMax), "仅返回开头部分", "�", 200, false},
		{"feishu_get_minutes_transcript", "text/html", "<html>PRIVATE_TOKEN</html>", "未返回有效", "PRIVATE_", 200, true},
		{"feishu_get_minutes_transcript", "application/octet-stream", "unsupported\x00binary", "编码", "unsupported", 200, true},
	} {
		t.Run(tc.tool+"/"+tc.want, func(t *testing.T) {
			got, err := feishuBusinessResponse(feishuBusinessRoutes[tc.tool], tc.status, tc.media, []byte(tc.data))
			var result struct {
				Failed  bool                          `json:"isError"`
				Content []struct{ Type, Text string } `json:"content"`
			}
			if err != nil || json.Unmarshal(got, &result) != nil || len(result.Content) != 1 || result.Content[0].Type != "text" || result.Failed != tc.failed {
				t.Fatalf("invalid tool result: %s, err %v", got, err)
			}
			body := result.Content[0].Text
			if !strings.Contains(body, tc.want) || tc.forbidden != "" && strings.Contains(body, tc.forbidden) {
				t.Fatalf("result missing %q or leaks %q", tc.want, tc.forbidden)
			}
		})
	}
}
