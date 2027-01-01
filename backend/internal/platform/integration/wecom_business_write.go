package integration

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"net/url"
	"strings"
	"time"
	"unicode"
	"unicode/utf8"

	"github.com/google/jsonschema-go/jsonschema"
	"github.com/unrealm-ai/kikonow/backend/internal/platform/service"
	toolcontract "github.com/unrealm-ai/kikonow/contracts/mcp"
)

// Method names and request bodies are from the official WeCom CLI references.
// Only destinations for these exact service/resource/method combinations
// advertised by the configured account are accepted. No URL or method comes
// from the model, no file directive is executed, and write failures never retry.
var wecomWriteMethods = map[string]wecomBusinessMethod{
	"wecom_create_document":           {"doc", "", "import", []string{"/doc/import"}, nil},
	"wecom_append_document":           {"doc", "contents", "append", []string{"/doc/contents/append"}, nil},
	"wecom_rename_document":           {"doc", "names", "update", []string{"/doc/names/update"}, nil},
	"wecom_create_spreadsheet_tab":    {"sheet", "subsheets", "create", []string{"/sheet/subsheets/create"}, nil},
	"wecom_set_spreadsheet_cell":      {"sheet", "cells", "set", []string{"/sheet/cells/set"}, nil},
	"wecom_create_smart_sheet":        {"smartsheet", "", "create", []string{"/smartsheet/create"}, nil},
	"wecom_add_smart_sheet_record":    {"smartsheet", "records", "add", []string{"/smartsheet/records/add"}, nil},
	"wecom_update_smart_sheet_record": {"smartsheet", "records", "update", []string{"/smartsheet/records/update"}, nil},
	"wecom_create_smart_page":         {"smartpage", "", "create", []string{"/smartpage/create"}, nil},
	"wecom_rename_smart_page":         {"smartpage", "pages", "update", []string{"/smartpage/pages/update"}, nil},
	"wecom_create_meeting":            {"meeting", "", "create", []string{"/meeting/create"}, nil},
	"wecom_create_todo":               {"todo", "", "create", []string{"/todo/create"}, nil},
	"wecom_update_todo":               {"todo", "", "update", []string{"/todo/update"}, nil},
	"wecom_create_calendar_event":     {"calendar", "schedules", "create", []string{"/calendar/schedules/create"}, nil},
	"wecom_update_calendar_event":     {"calendar", "schedules", "update", []string{"/calendar/schedules/update"}, nil},
}

func wecomMethod(name string) (op wecomBusinessMethod, write, ok bool) {
	if op, ok = wecomWriteMethods[name]; ok {
		return op, true, true
	}
	op, ok = wecomBusinessMethods[name]
	return op, false, ok
}

// Parse exactly one complete value, preventing conflicting duplicate keys
// even in nested records. JSON Schema validation below is the same authored
// boundary used in the model-facing catalog.
func decodeWecomWriteValue(d *json.Decoder, depth int) (any, bool) {
	t, err := d.Token()
	if err != nil || depth > 5 {
		return nil, false
	}
	if t == json.Delim('{') {
		return decodeWecomWriteObject(d, depth)
	}
	// The current model-facing write contracts have no array inputs.
	if _, delimiter := t.(json.Delim); delimiter {
		return nil, false
	}
	if s, ok := t.(string); ok && !safeWecomWriteText(s) {
		return nil, false
	}
	return t, true
}

func decodeWecomWriteObject(d *json.Decoder, depth int) (map[string]any, bool) {
	out := map[string]any{}
	for d.More() {
		t, err := d.Token()
		key, valid := t.(string)
		if err != nil || !valid || !validWecomText(key, 128) {
			return nil, false
		}
		if _, duplicate := out[key]; duplicate {
			return nil, false
		}
		value, ok := decodeWecomWriteValue(d, depth+1)
		if !ok {
			return nil, false
		}
		out[key] = value
	}
	t, err := d.Token()
	return out, err == nil && t == json.Delim('}')
}

func safeWecomWriteText(s string) bool {
	return utf8.ValidString(s) && strings.TrimSpace(s) != "" &&
		strings.IndexFunc(s, func(r rune) bool { return unicode.IsControl(r) && r != '\n' && r != '\t' && r != '\r' }) < 0
}

func readWecomWriteInput(name string, raw []byte) (map[string]any, bool) {
	if len(raw) > 16<<10 || !utf8.Valid(raw) {
		return nil, false
	}
	d := json.NewDecoder(bytes.NewReader(raw))
	value, ok := decodeWecomWriteValue(d, 0)
	args, object := value.(map[string]any)
	if !ok || !object {
		return nil, false
	}
	if _, err := d.Token(); err != io.EOF {
		return nil, false
	}
	def, err := toolcontract.Load(name, false)
	if err != nil {
		return nil, false
	}
	var schema jsonschema.Schema
	if json.Unmarshal(def.InputSchema, &schema) != nil {
		return nil, false
	}
	resolved, err := schema.Resolve(nil)
	return args, err == nil && resolved.Validate(args) == nil
}

func wecomWriteInput(name string, raw []byte) (map[string]any, bool) {
	in, ok := readWecomWriteInput(name, raw)
	if !ok {
		return nil, false
	}
	switch name {
	case "wecom_create_document":
		filename, _ := in["file_name"].(string)
		if !validWecomText(filename, 128) || strings.ContainsAny(filename, `:/\`) {
			return nil, false
		}
		in["doc_type"] = "doc"
	case "wecom_create_spreadsheet_tab":
		if strings.ContainsAny(in["name"].(string), `:/\?*[]`) {
			return nil, false
		}
	case "wecom_set_spreadsheet_cell":
		in["cell"] = map[string]any{"value": in["value"]}
		delete(in, "value")
		in["range"] = strings.ToUpper(in["range"].(string))
		in["verify"] = true
	case "wecom_add_smart_sheet_record", "wecom_update_smart_sheet_record":
		record := map[string]any{"values": in["values"]}
		if id, exists := in["record_id"]; exists {
			record["record_id"] = id
		}
		return map[string]any{"docid": in["docid"], "sheet_title": in["sheet_title"], "records": []any{record}}, true
	case "wecom_rename_smart_page":
		return map[string]any{"docid": in["docid"], "rename_page": map[string]any{"page_id": in["page_id"], "new_name": in["new_name"]}}, true
	case "wecom_create_todo", "wecom_update_todo":
		return map[string]any{"items": []any{in}}, true
	case "wecom_create_calendar_event", "wecom_update_calendar_event", "wecom_create_meeting":
		return wecomWriteTimeInput(name, in)
	}
	return in, true
}

func wecomWriteTimeInput(name string, in map[string]any) (map[string]any, bool) {
	first, hasFirst := in["begin_time"].(string)
	last, hasLast := in["end_time"].(string)
	if hasFirst != hasLast {
		return nil, false
	}
	if hasFirst {
		const layout = "2006-01-02 15:04:05"
		begin, e1 := time.Parse(layout, first)
		end, e2 := time.Parse(layout, last)
		if e1 != nil || e2 != nil || !end.After(begin) || (name == "wecom_create_meeting" && end.Sub(begin) > 24*time.Hour) {
			return nil, false
		}
	}
	if name == "wecom_create_calendar_event" {
		in["allow_self_join"] = false
		in["reminders"] = map[string]bool{"is_remind": false}
	}
	return in, true
}

func (p *MCPProber) runWecomWrite(ctx context.Context, plugin service.RuntimePlugin, op wecomBusinessMethod, name string, args json.RawMessage) (json.RawMessage, error) {
	input, valid := wecomWriteInput(name, args)
	if !valid {
		return nil, wecomBusinessError("invalid_arguments")
	}
	ctx, cancel := context.WithTimeout(ctx, 18*time.Second)
	defer cancel()
	client := p.client()
	defer client.CloseIdleConnections()
	token, creds, err := wecomBusinessToken(ctx, client, plugin.Headers[wecomBusinessHeader])
	if err != nil {
		return nil, err
	}
	path, err := wecomBusinessDiscover(ctx, client, token, op)
	if err != nil {
		return nil, err
	}
	return callWecomWrite(ctx, client, name, path, token, creds.Secret, input)
}

func callWecomWrite(ctx context.Context, client *http.Client, name, path, token, secret string, input map[string]any) (json.RawMessage, error) {
	result, err := wecomBusinessCall(ctx, client, path, token, input)
	if err != nil {
		if e, ok := errors.AsType[*service.Error](err); ok && (e.Code == "wecom_business_unavailable" || e.Code == "wecom_business_invalid_response" || e.Code == "wecom_business_upstream_error") {
			return nil, wecomWriteUnknown()
		}
		return nil, err
	}
	return wecomWriteReceipt(name, result, input, token, secret)
}

func wecomWriteUnknown() error {
	return service.Fail("wecom_write_outcome_unknown", 502, "企微写入结果未确认。请先在企微读取核实，不要重复提交。")
}

func wecomWriteRejected() error {
	return service.Fail("wecom_write_rejected", 422, "企微未接受这次写入，请检查授权与目标资源。")
}

func wecomReadReceiptID(src map[string]json.RawMessage, key string) (string, bool) {
	var id string
	err := json.Unmarshal(src[key], &id)
	return id, err == nil && wecomID.MatchString(id)
}

// Success receipts only return the smallest useful provider-authorized ID.
// Per-item business failures and missing receipts must not be reported as wins.
func wecomWriteReceipt(name string, src map[string]json.RawMessage, in map[string]any, token, secret string) (json.RawMessage, error) {
	if status := string(src["status"]); status == `"failed"` || status == `"error"` {
		return nil, wecomWriteRejected()
	}
	id, key, err := wecomWriteReceiptID(name, src, in)
	if err != nil {
		return nil, err
	}
	out := map[string]any{"status": "applied"}
	if key != "" {
		out[key] = id
	}
	clean := sanitizeWecomProjection(out, token, secret, 0)
	payload, err := json.Marshal(clean)
	if err != nil {
		return nil, wecomWriteUnknown()
	}
	return json.Marshal(map[string]any{"content": []map[string]string{{"type": "text", "text": string(payload)}}})
}

func wecomWriteReceiptID(name string, src map[string]json.RawMessage, in map[string]any) (string, string, error) {
	var key string
	switch name {
	case "wecom_create_document":
		var status string
		if json.Unmarshal(src["task_status"], &status) != nil || status != "succ" {
			return "", "", wecomWriteUnknown()
		}
		key = "docid"
	case "wecom_create_smart_page":
		if id, ok := wecomSmartPageID(src); ok {
			return id, "docid", nil
		}
		return "", "", wecomWriteUnknown()
	case "wecom_create_smart_sheet":
		key = "docid"
	case "wecom_create_spreadsheet_tab":
		key = "sheet_id"
	case "wecom_set_spreadsheet_cell":
		return wecomCellWriteReceipt(src, in)
	case "wecom_add_smart_sheet_record", "wecom_update_smart_sheet_record":
		return wecomRecordWriteReceipt(src, in)
	case "wecom_rename_smart_page":
		key = "page_id"
	case "wecom_create_meeting":
		key = "meeting_id"
	case "wecom_create_todo", "wecom_update_todo":
		return wecomTodoWriteReceipt(src, in)
	case "wecom_create_calendar_event":
		key = "schedule_id"
	case "wecom_update_calendar_event":
		var detail map[string]json.RawMessage
		if json.Unmarshal(src["detail"], &detail) != nil {
			return "", "", wecomWriteUnknown()
		}
		src, key = detail, "schedule_id"
	case "wecom_rename_document", "wecom_append_document":
		// The documented success receipt for rename is an empty object.
		return in["docid"].(string), "docid", nil
	}
	id, ok := wecomReadReceiptID(src, key)
	if !ok || (name == "wecom_update_calendar_event" && id != in["schedule_id"]) ||
		(name == "wecom_rename_smart_page" && id != in["rename_page"].(map[string]any)["page_id"]) {
		return "", "", wecomWriteUnknown()
	}
	return id, key, nil
}

// Some WeCom smart-document versions return an editing URL rather than
// a separate ID. Extract the ID from the official host only; never follow it.
func wecomSmartPageID(src map[string]json.RawMessage) (string, bool) {
	if id, ok := wecomReadReceiptID(src, "docid"); ok && strings.HasPrefix(id, "a1_") && len(id) > 3 {
		return id, true
	}
	var wire string
	if json.Unmarshal(src["url"], &wire) != nil {
		return "", false
	}
	u, err := url.Parse(wire)
	if err != nil || u.Scheme != "https" || u.Host != "doc.weixin.qq.com" || u.User != nil {
		return "", false
	}
	id, cut := strings.CutPrefix(u.Path, "/smartpage/")
	return id, cut && strings.HasPrefix(id, "a1_") && len(id) > 3 && wecomID.MatchString(id)
}

func wecomCellWriteReceipt(src map[string]json.RawMessage, in map[string]any) (string, string, error) {
	var affected string
	var cell struct {
		Value any `json:"value"`
	}
	if json.Unmarshal(src["affected_range"], &affected) != nil || !strings.EqualFold(affected, in["range"].(string)) ||
		json.Unmarshal(src["cell"], &cell) != nil || cell.Value != in["cell"].(map[string]any)["value"] {
		return "", "", wecomWriteUnknown()
	}
	return affected, "affected_range", nil
}

func firstWecomWriteRow(src map[string]json.RawMessage, key string) (map[string]json.RawMessage, bool) {
	var rows []map[string]json.RawMessage
	err := json.Unmarshal(src[key], &rows)
	if err != nil || len(rows) != 1 || rows[0] == nil {
		return nil, false
	}
	return rows[0], true
}

func wecomRecordWriteReceipt(src map[string]json.RawMessage, in map[string]any) (string, string, error) {
	first, ok := firstWecomWriteRow(src, "records")
	id, hasID := wecomReadReceiptID(first, "record_id")
	want := in["records"].([]any)[0].(map[string]any)["record_id"]
	if !ok || !hasID || (want != nil && want != id) {
		return "", "", wecomWriteUnknown()
	}
	return id, "record_id", nil
}

func wecomTodoWriteReceipt(src map[string]json.RawMessage, in map[string]any) (string, string, error) {
	first, ok := firstWecomWriteRow(src, "items")
	var success *bool
	if !ok || json.Unmarshal(first["success"], &success) != nil || success == nil {
		return "", "", wecomWriteUnknown()
	}
	if !*success {
		return "", "", wecomWriteRejected()
	}
	id, hasID := wecomReadReceiptID(first, "todo_id")
	want := in["items"].([]any)[0].(map[string]any)["todo_id"]
	if !hasID || (want != nil && want != id) {
		return "", "", wecomWriteUnknown()
	}
	return id, "todo_id", nil
}
