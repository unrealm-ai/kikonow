package integration

import (
	"bytes"
	"context"
	"encoding/json"
	"io"
	"net/http"
	"net/url"
	"slices"
	"strconv"
	"strings"

	"github.com/unrealm-ai/kikoteam/backend/internal/platform/service"
)

type feishuEditRoute struct {
	plugin, method, path string
	prepare              func(map[string]any, url.Values) (map[string]any, bool)
	receipt              []string // Exact allowlisted paths from the provider's data object.
}

// A route always controls the method, URL, payload projection and response
// projection. The model can never choose an endpoint, token, notification
// option or general-purpose patch object.
var feishuEditRoutes = map[string]feishuEditRoute{
	"feishu_create_document":           {"feishu", http.MethodPost, "/docx/v1/documents", feishuProject("title", "folder_token"), []string{"document.document_id", "document.revision_id"}},
	"feishu_get_document_metadata":     {"feishu", http.MethodGet, "/docx/v1/documents/{document_id}", nil, []string{"document.document_id", "document.revision_id", "document.title"}},
	"feishu_list_document_blocks":      {"feishu", http.MethodGet, "/docx/v1/documents/{document_id}/blocks", feishuDocumentList, nil},
	"feishu_append_document_text":      {"feishu", http.MethodPost, "/docx/v1/documents/{document_id}/blocks/{document_id}/children", feishuAppendDocText, []string{"children[].block_id", "document_revision_id"}},
	"feishu_update_document_text":      {"feishu", http.MethodPatch, "/docx/v1/documents/{document_id}/blocks/{block_id}", feishuUpdateDocText, []string{"block.block_id", "document_revision_id"}},
	"feishu_create_spreadsheet":        {"feishu-workbooks", http.MethodPost, "/sheets/v3/spreadsheets", feishuProject("title", "folder_token"), []string{"spreadsheet.spreadsheet_token"}},
	"feishu_update_spreadsheet_values": {"feishu-workbooks", http.MethodPut, "/sheets/v2/spreadsheets/{spreadsheet_token}/values", feishuSpreadsheetValues, []string{"spreadsheetToken", "updatedRange", "updatedRows", "updatedColumns", "updatedCells", "revision"}},
	"feishu_create_bitable":            {"feishu-workbooks", http.MethodPost, "/bitable/v1/apps", feishuProject("name", "folder_token"), []string{"app.app_token", "app.default_table_id"}},
	"feishu_create_bitable_record":     {"feishu-workbooks", http.MethodPost, "/bitable/v1/apps/{app_token}/tables/{table_id}/records", feishuProject("fields"), []string{"record.record_id"}},
	"feishu_update_bitable_record":     {"feishu-workbooks", http.MethodPut, "/bitable/v1/apps/{app_token}/tables/{table_id}/records/{record_id}", feishuProject("fields"), []string{"record.record_id"}},
	"feishu_create_wiki_page":          {"feishu-wiki", http.MethodPost, "/wiki/v2/spaces/{space_id}/nodes", feishuCreateWikiPage, []string{"node.node_token", "node.obj_token"}},
	"feishu_rename_wiki_page":          {"feishu-wiki", http.MethodPost, "/wiki/v2/spaces/{space_id}/nodes/{node_token}/update_title", feishuProject("title"), []string{}},
	"feishu_create_task":               {"feishu-tasks", http.MethodPost, "/task/v2/tasks", feishuProject("summary", "description"), []string{"task.guid"}},
	"feishu_update_task":               {"feishu-tasks", http.MethodPatch, "/task/v2/tasks/{task_guid}", feishuUpdateTask, []string{"task.guid"}},
	"feishu_create_calendar_event":     {"feishu-calendar", http.MethodPost, "/calendar/v4/calendars/{calendar_id}/events", feishuCalendarChange(true), []string{"event.event_id"}},
	"feishu_update_calendar_event":     {"feishu-calendar", http.MethodPatch, "/calendar/v4/calendars/{calendar_id}/events/{event_id}", feishuCalendarChange(false), []string{"event.event_id"}},
}

func feishuBody(args map[string]any, keys ...string) map[string]any {
	body := make(map[string]any, len(keys))
	for _, key := range keys {
		if value, ok := args[key]; ok {
			body[key] = value
		}
	}
	return body
}

func feishuProject(keys ...string) func(map[string]any, url.Values) (map[string]any, bool) {
	return func(args map[string]any, _ url.Values) (map[string]any, bool) {
		return feishuBody(args, keys...), true
	}
}

func feishuCreateWikiPage(args map[string]any, _ url.Values) (map[string]any, bool) {
	body := feishuBody(args, "title", "parent_node_token")
	body["obj_type"], body["node_type"] = "docx", "origin"
	return body, true
}

func feishuDocRevision(args map[string]any, q url.Values) {
	q.Set("document_revision_id", strconv.FormatInt(int64(args["revision_id"].(float64)), 10))
}

func feishuDocumentList(args map[string]any, q url.Values) (map[string]any, bool) {
	feishuDocRevision(args, q)
	q.Set("page_size", "10")
	if n, ok := args["page_size"].(float64); ok {
		q.Set("page_size", strconv.FormatInt(int64(n), 10))
	}
	if cursor, ok := args["page_token"].(string); ok {
		q.Set("page_token", cursor)
	}
	return nil, true
}

func feishuTextElements(text any) []map[string]any {
	return []map[string]any{{"text_run": map[string]any{"content": text}}}
}

func feishuAppendDocText(args map[string]any, q url.Values) (map[string]any, bool) {
	feishuDocRevision(args, q)
	paragraphs := args["paragraphs"].([]any)
	children := make([]map[string]any, 0, len(paragraphs))
	for _, part := range paragraphs {
		children = append(children, map[string]any{
			"block_type": 2,
			"text":       map[string]any{"elements": feishuTextElements(part)},
		})
	}
	return map[string]any{"children": children, "index": -1}, true
}

func feishuUpdateDocText(args map[string]any, q url.Values) (map[string]any, bool) {
	feishuDocRevision(args, q)
	return map[string]any{"update_text_elements": map[string]any{"elements": feishuTextElements(args["text"])}}, true
}

func feishuUpdateTask(args map[string]any, _ url.Values) (map[string]any, bool) {
	var fields []string
	for _, key := range []string{"summary", "description"} {
		if _, ok := args[key]; ok {
			fields = append(fields, key)
		}
	}
	return map[string]any{"task": feishuBody(args, fields...), "update_fields": fields}, len(fields) != 0
}

func feishuCalendarChange(creating bool) func(map[string]any, url.Values) (map[string]any, bool) {
	return func(args map[string]any, _ url.Values) (map[string]any, bool) {
		body := feishuBody(args, "summary", "description")
		start, hasStart := args["start_time"].(float64)
		end, hasEnd := args["end_time"].(float64)
		if hasStart != hasEnd || hasStart && (end <= start || end-start > feishuEventMaxSeconds) {
			return nil, false
		}
		if hasStart {
			body["start_time"] = map[string]any{"timestamp": strconv.FormatInt(int64(start), 10)}
			body["end_time"] = map[string]any{"timestamp": strconv.FormatInt(int64(end), 10)}
		}
		if len(body) == 0 {
			return nil, false
		}
		body["need_notification"] = false
		if creating {
			body["visibility"] = "private"
		}
		return body, true
	}
}

func feishuCellCoordinates(cell string) (row, col int) {
	cell = strings.ToUpper(strings.ReplaceAll(cell, "$", ""))
	offset := 0
	for offset < len(cell) && cell[offset] >= 'A' && cell[offset] <= 'Z' {
		col = col*26 + int(cell[offset]-'A'+1)
		offset++
	}
	// The authored schema has already verified the numeric suffix.
	parsed, err := strconv.Atoi(cell[offset:])
	if err != nil {
		return 0, 0
	}
	row = parsed
	return row, col
}

func feishuSpreadsheetValues(args map[string]any, _ url.Values) (map[string]any, bool) {
	valueRange := args["range"].(string)
	_, cells, _ := strings.Cut(valueRange, "!")
	first, last, hasEnd := strings.Cut(cells, ":")
	if !hasEnd {
		last = first
		valueRange += ":" + first
	}
	r1, c1 := feishuCellCoordinates(first)
	r2, c2 := feishuCellCoordinates(last)
	rows, cols := r2-r1+1, c2-c1+1
	values := args["values"].([]any)
	if r1 <= 0 || c1 <= 0 || rows != len(values) || cols <= 0 || rows*cols > 100 {
		return nil, false
	}
	for _, line := range values {
		row := line.([]any)
		if len(row) != cols {
			return nil, false
		}
		for _, cell := range row {
			if text, ok := cell.(string); ok && strings.HasPrefix(strings.TrimSpace(text), "=") {
				return nil, false
			}
		}
	}
	return map[string]any{"valueRange": map[string]any{"range": valueRange, "values": values}}, true
}

func feishuEditInput(route feishuEditRoute, name string, raw json.RawMessage) (string, []byte, bool) {
	args, ok := feishuParseArgs(name, raw, 32<<10)
	if !ok {
		return "", nil, false
	}
	path := route.path
	for k, v := range args {
		if s, ok := v.(string); ok {
			if s == "." || s == ".." {
				if strings.Contains(path, "{"+k+"}") {
					return "", nil, false
				}
			}
			path = strings.ReplaceAll(path, "{"+k+"}", url.PathEscape(s))
		}
	}
	if strings.ContainsAny(path, "{}") || !feishuNonblankNames(args) {
		return "", nil, false
	}
	endpoint := feishuBusinessEndpoint + path
	if route.prepare == nil {
		return endpoint, nil, true
	}
	query := url.Values{}
	fields, ok := route.prepare(args, query)
	if !ok {
		return "", nil, false
	}
	if len(query) > 0 {
		endpoint += "?" + query.Encode()
	}
	if fields == nil {
		return endpoint, nil, true
	}
	data, err := json.Marshal(fields)
	return endpoint, data, err == nil
}

func feishuNonblankNames(args map[string]any) bool {
	for _, key := range []string{"title", "name", "summary"} {
		if s, ok := args[key].(string); ok && strings.TrimSpace(s) == "" {
			return false
		}
	}
	if fields, ok := args["fields"].(map[string]any); ok {
		for key := range fields {
			if strings.TrimSpace(key) == "" {
				return false
			}
		}
	}
	return true
}

func (p *MCPProber) callFeishuEdit(ctx context.Context, plugin service.RuntimePlugin, name string, raw json.RawMessage) (json.RawMessage, error) {
	route, ok := feishuEditRoutes[name]
	adapter, allowed := service.BusinessAdapter(plugin.PluginID)
	if !ok || !allowed || adapter.Key != route.plugin || plugin.Endpoint != adapter.Endpoint ||
		!adapter.AuthoredTool(name) || plugin.Headers[adapter.Header] == "" ||
		!slices.ContainsFunc(plugin.Tools, func(t service.MCPTool) bool { return t.Name == name }) {
		return nil, mcpProtocolError()
	}
	endpoint, data, ok := feishuEditInput(route, name, raw)
	if !ok {
		return feishuBusinessContent(true, "飞书工具参数无效。请核对具体资源、范围、字段和版本。")
	}
	client := p.client()
	defer client.CloseIdleConnections()
	token, err := tenantToken(ctx, client, plugin.Headers[adapter.Header])
	if err != nil {
		return nil, err
	}
	return sendFeishuEdit(ctx, client, token, route, endpoint, data)
}

func sendFeishuEdit(ctx context.Context, client *http.Client, token string, route feishuEditRoute, endpoint string, data []byte) (json.RawMessage, error) {
	var body io.Reader
	if data != nil {
		body = bytes.NewReader(data)
	}
	req, err := http.NewRequestWithContext(ctx, route.method, endpoint, body)
	if err != nil {
		return nil, mcpProtocolError()
	}
	req.Header.Set("Authorization", "Bearer "+token)
	if body != nil {
		req.Header.Set("Content-Type", "application/json")
	}
	res, err := client.Do(req)
	if err != nil {
		return feishuUnconfirmedEdit(route)
	}
	defer res.Body.Close() //nolint:errcheck // The response is read below.
	payload, err := io.ReadAll(io.LimitReader(res.Body, feishuBusinessBodyMax+1))
	if err != nil {
		return feishuUnconfirmedEdit(route)
	}
	if route.method == http.MethodGet && route.receipt == nil {
		return feishuBusinessResponse(feishuBusinessRoute{}, res.StatusCode, res.Header.Get("Content-Type"), payload)
	}
	return feishuEditResponse(route, res.StatusCode, payload)
}

func feishuUnconfirmedEdit(route feishuEditRoute) (json.RawMessage, error) {
	if route.method == http.MethodGet {
		return nil, service.Fail("mcp_unavailable", 502, "未收到飞书查询回执")
	}
	return feishuBusinessContent(true, "飞书写入结果未确认。先查询确认实际状态，不要直接重试。")
}

func feishuEditResponse(route feishuEditRoute, status int, payload []byte) (json.RawMessage, error) {
	if status == http.StatusUnauthorized || status == http.StatusForbidden {
		return feishuBusinessRejected(status, 0)
	}
	if status >= 500 || len(payload) > feishuBusinessBodyMax {
		return feishuUnconfirmedEdit(route)
	}
	var reply struct {
		Code *int           `json:"code"`
		Data map[string]any `json:"data"`
	}
	if json.Unmarshal(payload, &reply) != nil || reply.Code == nil {
		return feishuUnconfirmedEdit(route)
	}
	if *reply.Code != 0 || status < 200 || status >= 300 {
		return feishuBusinessRejected(status, *reply.Code)
	}
	out := make(map[string]any, len(route.receipt))
	for _, key := range route.receipt {
		if val, ok := feishuReceiptValue(reply.Data, key); ok {
			out[key] = val
		}
	}
	if len(route.receipt) != 0 {
		if _, ok := out[route.receipt[0]]; !ok {
			return feishuUnconfirmedEdit(route)
		}
	}
	out["ok"] = true
	encoded, err := json.Marshal(out)
	if err != nil {
		return nil, err
	}
	return feishuBusinessContent(false, string(encoded))
}

func feishuReceiptValue(data map[string]any, path string) (any, bool) {
	key, rest, dotted := strings.Cut(path, ".")
	if prefix, array := strings.CutSuffix(key, "[]"); array {
		var result []any
		items, _ := data[prefix].([]any)
		for _, item := range items {
			if object, ok := item.(map[string]any); ok {
				if v, ok := feishuReceiptValue(object, rest); ok {
					result = append(result, v)
				}
			}
		}
		return result, len(result) > 0
	}
	if dotted {
		object, ok := data[key].(map[string]any)
		if !ok {
			return nil, false
		}
		return feishuReceiptValue(object, rest)
	}
	switch v := data[key].(type) {
	case string:
		return v, strings.TrimSpace(v) != "" && len(v) <= 1024
	case float64, bool:
		return v, true
	default:
		return nil, false
	}
}
