package integration

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"mime"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"unicode/utf8"

	"github.com/google/jsonschema-go/jsonschema"
	"github.com/unrealm-ai/kikoteam/backend/internal/platform/service"
	toolcontract "github.com/unrealm-ai/kikoteam/contracts/mcp"
)

const (
	feishuBusinessEndpoint = "https://open.feishu.cn/open-apis"
	feishuBusinessBodyMax  = 256 << 10
	feishuBusinessTextMax  = 24 << 10
	feishuEventMaxSeconds  = 31 * 24 * 60 * 60
)

type feishuBusinessRoute struct {
	plugin, path string
	query        []string
	search       bool // Feishu's record query uses POST with an empty filter.
	transcript   bool
	approval     bool
}

var feishuBusinessRoutes = map[string]feishuBusinessRoute{
	"feishu_list_spreadsheet_sheets": {plugin: "feishu-workbooks", path: "/sheets/v3/spreadsheets/{spreadsheet_token}/sheets/query"},
	"feishu_read_spreadsheet_range":  {plugin: "feishu-workbooks", path: "/sheets/v2/spreadsheets/{spreadsheet_token}/values/{range}"},
	"feishu_list_bitable_tables": {plugin: "feishu-workbooks", path: "/bitable/v1/apps/{app_token}/tables",
		query: []string{"page_size", "page_token"}},
	"feishu_list_bitable_records": {plugin: "feishu-workbooks", path: "/bitable/v1/apps/{app_token}/tables/{table_id}/records/search", search: true,
		query: []string{"page_size", "page_token"}},
	"feishu_list_wiki_spaces": {plugin: "feishu-wiki", path: "/wiki/v2/spaces",
		query: []string{"page_size", "page_token"}},
	"feishu_list_wiki_nodes": {plugin: "feishu-wiki", path: "/wiki/v2/spaces/{space_id}/nodes",
		query: []string{"parent_node_token", "page_size", "page_token"}},
	"feishu_get_minutes":            {plugin: "feishu-minutes", path: "/minutes/v1/minutes/{minute_token}"},
	"feishu_get_minutes_transcript": {plugin: "feishu-minutes", path: "/minutes/v1/minutes/{minute_token}/transcript", transcript: true},
	"feishu_get_meeting":            {plugin: "feishu-meetings", path: "/vc/v1/meetings/{meeting_id}"},
	"feishu_list_tasks": {plugin: "feishu-tasks", path: "/task/v2/tasks",
		query: []string{"page_size", "page_token"}},
	"feishu_get_task":            {plugin: "feishu-tasks", path: "/task/v2/tasks/{task_guid}"},
	"feishu_get_approval_status": {plugin: "feishu-approvals", path: "/approval/v4/instances/{instance_code}", approval: true},
	"feishu_list_calendars": {plugin: "feishu-calendar", path: "/calendar/v4/calendars",
		query: []string{"page_size", "page_token"}},
	"feishu_list_calendar_events": {plugin: "feishu-calendar", path: "/calendar/v4/calendars/{calendar_id}/events",
		query: []string{"start_time", "end_time", "page_size", "page_token"}},
}

func (p *MCPProber) callFeishuBusiness(ctx context.Context, plugin service.RuntimePlugin, name string, args json.RawMessage) (json.RawMessage, error) {
	route, ok := feishuBusinessRoutes[name]
	if !ok || plugin.PluginID != service.CatalogID("plugin", route.plugin) || plugin.Endpoint != feishuBusinessEndpoint {
		return nil, mcpProtocolError()
	}
	endpoint, valid := feishuBusinessURL(route, name, args)
	if !valid {
		return feishuBusinessContent(true, "飞书工具参数无效，请按工具定义填写资源标识和查询条件。")
	}

	client := p.client()
	defer client.CloseIdleConnections()
	token, err := tenantToken(ctx, client, plugin.Headers["X-Lark-MCP-TAT"])
	if err != nil {
		return nil, err
	}

	var body io.Reader
	method := http.MethodGet
	if route.search {
		method, body = http.MethodPost, strings.NewReader("{}")
	}
	req, err := http.NewRequestWithContext(ctx, method, endpoint, body)
	if err != nil {
		return nil, mcpProtocolError()
	}
	req.Header.Set("Authorization", "Bearer "+token)
	if route.search {
		req.Header.Set("Content-Type", "application/json")
	}
	res, err := client.Do(req)
	if err != nil {
		return nil, service.Fail("mcp_unavailable", 502, "飞书服务暂不可达")
	}
	defer res.Body.Close() //nolint:errcheck // The response is read below.
	payload, err := io.ReadAll(io.LimitReader(res.Body, feishuBusinessBodyMax+1))
	if err != nil {
		return nil, service.Fail("mcp_unavailable", 502, "未收到完整的飞书回执")
	}
	return feishuBusinessResponse(route, res.StatusCode, res.Header.Get("Content-Type"), payload)
}

// Read the same authored schema as registration. Accept exactly one JSON
// object and reject duplicate keys before schema validation.
func feishuBusinessArgs(name string, raw json.RawMessage) (map[string]any, bool) {
	return feishuParseArgs(name, raw, 4096)
}

func feishuParseArgs(name string, raw json.RawMessage, maxBytes int) (map[string]any, bool) {
	if len(raw) == 0 {
		raw = json.RawMessage("{}")
	}
	if len(raw) > maxBytes {
		return nil, false
	}
	d := json.NewDecoder(bytes.NewReader(raw))
	open, err := d.Token()
	if err != nil || open != json.Delim('{') {
		return nil, false
	}
	args := make(map[string]any)
	for d.More() {
		key, err := d.Token()
		k, ok := key.(string)
		if err != nil || !ok {
			return nil, false
		}
		if _, exists := args[k]; exists {
			return nil, false
		}
		var v any
		if d.Decode(&v) != nil {
			return nil, false
		}
		args[k] = v
	}
	closeToken, err := d.Token()
	if err != nil || closeToken != json.Delim('}') {
		return nil, false
	}
	if _, err := d.Token(); err != io.EOF {
		return nil, false
	}

	definition, err := toolcontract.Load(name, false)
	if err != nil {
		return nil, false
	}
	var schema jsonschema.Schema
	if json.Unmarshal(definition.InputSchema, &schema) != nil {
		return nil, false
	}
	resolved, err := schema.Resolve(nil)
	return args, err == nil && resolved.Validate(args) == nil
}

func feishuBusinessURL(route feishuBusinessRoute, name string, raw json.RawMessage) (string, bool) {
	args, ok := feishuBusinessArgs(name, raw)
	if !ok {
		return "", false
	}
	q := make(url.Values)
	path := route.path
	for k, v := range args {
		if s, ok := v.(string); ok {
			path = strings.ReplaceAll(path, "{"+k+"}", url.PathEscape(s))
		}
	}
	if strings.ContainsAny(path, "{}") {
		return "", false
	}
	for _, k := range route.query {
		switch v := args[k].(type) {
		case string:
			q.Set(k, v)
		case float64:
			q.Set(k, strconv.FormatFloat(v, 'f', 0, 64))
		case nil:
			if k == "page_size" {
				q.Set(k, "20")
			}
		}
	}
	if name == "feishu_list_calendars" {
		// The provider's calendar list requires at least 50. Keep the
		// existing KIKO limit at 50 and accept older callers' smaller values.
		q.Set("page_size", "50")
	}
	if name == "feishu_list_calendar_events" {
		start, startOK := args["start_time"].(float64)
		end, endOK := args["end_time"].(float64)
		if !startOK || !endOK || end <= start || end-start > feishuEventMaxSeconds {
			return "", false
		}
	}
	if route.transcript {
		q.Set("file_format", "txt")
		q.Set("need_speaker", "false")
		q.Set("need_timestamp", "true")
	}
	if name == "feishu_read_spreadsheet_range" {
		q.Set("valueRenderOption", "ToString")
	}
	if len(q) == 0 {
		return feishuBusinessEndpoint + path, true
	}
	return feishuBusinessEndpoint + path + "?" + q.Encode(), true
}

func feishuBusinessResponse(route feishuBusinessRoute, status int, contentType string, payload []byte) (json.RawMessage, error) {
	if status == http.StatusUnauthorized || status == http.StatusForbidden {
		return feishuBusinessRejected(status, 0)
	}
	if len(payload) > feishuBusinessBodyMax && !route.transcript {
		return feishuBusinessContent(true, "飞书返回内容过大，请缩小查询范围或减少每页条数。")
	}
	var reply struct {
		Code *int            `json:"code"`
		Data json.RawMessage `json:"data"`
	}
	// Vendor errors are JSON even for the transcript export endpoint. Never
	// forward upstream error messages, request IDs or token payloads.
	jsonReply := json.Unmarshal(payload, &reply) == nil && reply.Code != nil
	if jsonReply && *reply.Code != 0 {
		return feishuBusinessRejected(status, *reply.Code)
	}
	if status != http.StatusOK {
		return feishuBusinessRejected(status, 0)
	}
	if route.transcript {
		return feishuBusinessTranscript(contentType, payload, jsonReply)
	}
	if !jsonReply || len(reply.Data) == 0 || bytes.Equal(reply.Data, []byte("null")) {
		return feishuBusinessContent(true, "飞书未返回有效的查询结果。")
	}
	if route.approval {
		// The upstream API returns the whole form and workflow. Do not hand
		// these to the model when it only requested approval status.
		var state struct {
			Name     string `json:"approval_name,omitempty"`
			Number   string `json:"serial_number,omitempty"`
			Start    string `json:"start_time,omitempty"`
			End      string `json:"end_time,omitempty"`
			Status   string `json:"status"`
			Reverted bool   `json:"reverted,omitempty"`
		}
		if json.Unmarshal(reply.Data, &state) != nil || state.Status == "" {
			return feishuBusinessContent(true, "飞书未返回有效的审批状态。")
		}
		data, err := json.Marshal(state)
		if err != nil {
			return nil, err
		}
		reply.Data = data
	}
	var compact bytes.Buffer
	if json.Compact(&compact, reply.Data) != nil {
		return feishuBusinessContent(true, "飞书未返回有效的查询结果。")
	}
	if compact.Len() > feishuBusinessTextMax {
		return feishuBusinessContent(true, "查询结果过大，请缩小查询范围或减少每页条数。")
	}
	return feishuBusinessContent(false, compact.String())
}

func feishuBusinessTranscript(contentType string, payload []byte, jsonReply bool) (json.RawMessage, error) {
	mediaType, _, err := mime.ParseMediaType(contentType)
	if err != nil || jsonReply || (mediaType != "text/plain" && mediaType != "application/octet-stream") || len(payload) == 0 {
		return feishuBusinessContent(true, "飞书未返回有效的妙记逐字稿。")
	}
	prefix := payload[:min(len(payload), feishuBusinessTextMax)]
	if len(payload) > len(prefix) {
		// The byte bound can cut a final UTF-8 character in half.
		for i := 0; i < utf8.UTFMax && !utf8.Valid(prefix); i++ {
			prefix = prefix[:len(prefix)-1]
		}
	}
	if !utf8.Valid(prefix) || strings.ContainsRune(string(prefix), 0) {
		return feishuBusinessContent(true, "飞书返回了无法识别的妙记文本编码。")
	}
	body := strings.TrimPrefix(string(prefix), "\uFEFF")
	if len(payload) > feishuBusinessTextMax {
		body += "\n[妙记逐字稿超过工具输出限制，仅返回开头部分。]"
	}
	return feishuBusinessContent(false, body)
}

func feishuBusinessRejected(status, code int) (json.RawMessage, error) {
	switch {
	case status == http.StatusUnauthorized || status == http.StatusForbidden || code == 99991663 || code == 99991672:
		return feishuBusinessContent(true, "飞书拒绝访问：请检查当前绑定应用的接口权限及目标资源是否已授权。")
	case status == http.StatusNotFound:
		return feishuBusinessContent(true, "飞书未找到该资源，或当前应用不可访问。")
	case status == http.StatusTooManyRequests || status >= 500:
		return feishuBusinessContent(true, "飞书服务暂不可用，请稍后再试。")
	case code != 0:
		return feishuBusinessContent(true, fmt.Sprintf("飞书拒绝此次查询（错误码 %d）。请检查资源标识、应用权限和资源授权。", code))
	default:
		return feishuBusinessContent(true, "飞书未返回有效的查询结果。")
	}
}

func feishuBusinessContent(failed bool, body string) (json.RawMessage, error) {
	return json.Marshal(map[string]any{
		"isError": failed,
		"content": []map[string]string{{"type": "text", "text": body}},
	})
}
