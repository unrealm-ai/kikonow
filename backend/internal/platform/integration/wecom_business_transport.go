package integration

import (
	"bytes"
	"context"
	"crypto/rand"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"time"
	"unicode"
	"unicode/utf8"

	"github.com/unrealm-ai/kikonow/backend/internal/platform/service"
)

const (
	wecomBusinessOrigin      = "https://qyapi.weixin.qq.com"
	wecomBusinessBase        = wecomBusinessOrigin + "/cli"
	wecomBusinessHeader      = "X-Kiko-Wecom-Bot"
	wecomBusinessAuth        = "/cgi-bin/aibot/cli/get_cli_config"
	wecomBusinessDiscovery   = "/cli/service/discovery"
	wecomBusinessMaxResponse = 512 << 10
)

type wecomBusinessMethod struct {
	service, resource, method string
	paths                     []string
	fields                    []string
}

var wecomBusinessMethods = map[string]wecomBusinessMethod{
	"wecom_search_documents":         {"doc", "", "search", []string{"/doc/search", "/doc/search_doc"}, []string{"docs", "has_more", "next_cursor"}},
	"wecom_get_document":             {"doc", "contents", "get", []string{"/doc/contents/get", "/doc/get_doc_content", "/doc/get_content"}, []string{"docid", "doc_name", "content", "markdown"}},
	"wecom_list_spreadsheet_sheets":  {"sheet", "workbook", "get", []string{"/sheet/workbook/get", "/sheet/get_workbook", "/doc/sheet_get_workbook"}, []string{"docid", "sheets"}},
	"wecom_read_spreadsheet_range":   {"sheet", "cells", "get", []string{"/sheet/cells/get", "/sheet/get_cells", "/doc/sheet_get_cells"}, []string{"docid", "sheet_id", "cells", "actual_range", "truncated"}},
	"wecom_list_smart_sheet_tables":  {"smartsheet", "sheets", "list", []string{"/smartsheet/sheets/list", "/smartsheet/get_sheet", "/doc/smartsheet_get_sheet"}, []string{"docid", "sheets", "sheet_list"}},
	"wecom_list_smart_sheet_records": {"smartsheet", "records", "list", []string{"/smartsheet/records/list", "/smartsheet/get_records", "/doc/smartsheet_get_records"}, []string{"docid", "sheet_id", "records", "has_more", "next_cursor", "total"}},
	"wecom_get_smart_page":           {"smartpage", "pages", "get", []string{"/smartpage/pages/get", "/smartpage/get_pages", "/doc/smartpage_get_pages"}, []string{"docid", "pages"}},
	"wecom_get_meeting":              {"meeting", "", "get", []string{"/meeting/get", "/meeting/get_meeting", "/meeting/get_meeting_detail"}, []string{"meetings", "meetings_count"}},
	"wecom_list_todos":               {"todo", "", "list", []string{"/todo/list", "/todo/get_todo_list", "/todo/list_todo"}, []string{"items", "has_more", "next_cursor"}},
	"wecom_get_todo":                 {"todo", "", "get", []string{"/todo/get", "/todo/get_todo", "/todo/get_todo_detail"}, []string{"items"}},
	"wecom_list_calendar_events":     {"calendar", "schedules", "list", []string{"/calendar/schedules/list", "/calendar/get_schedule_list", "/schedule/get_schedule_list", "/schedule/list"}, []string{"schedules", "schedule_list", "has_more", "next_cursor"}},
}

type wecomBotCredential struct {
	ID     string `json:"app_id"`
	Secret string `json:"app_secret"`
}

func decodeWecomObject(data []byte, out any) bool {
	data = bytes.TrimSpace(data)
	if len(data) == 0 || data[0] != '{' {
		return false
	}
	d := json.NewDecoder(bytes.NewReader(data))
	d.DisallowUnknownFields()
	return d.Decode(out) == nil && d.Decode(new(any)) == io.EOF
}

func wecomBusinessError(code string) error {
	switch code {
	case "authorization_denied":
		return service.Fail("wecom_business_"+code, 403, "企业微信拒绝访问该业务接口或该资源")
	case "authentication_failed":
		return service.Fail("wecom_business_"+code, 422, "企业微信机器人授权不可用，请检查机器人连接与业务授权")
	case "unsupported":
		return service.Fail("wecom_business_"+code, 422, "该企业微信授权未开放此业务接口")
	case "content_unavailable":
		return service.Fail("wecom_business_"+code, 422, "企业微信未返回可直接读取的正文；未下载文件")
	case "invalid_arguments":
		return service.Fail("wecom_business_"+code, 400, "企业微信工具参数不符合约定")
	default:
		return service.Fail("wecom_business_"+code, 502, "企业微信业务接口暂时不可用或响应无效")
	}
}

func wecomUpstreamCode(code int) error {
	switch code {
	case 40001, 40014, 42001, 853004:
		return wecomBusinessError("authentication_failed")
	case 48002, 538005, 850002, 851003, 851008, 853006, 853007:
		return wecomBusinessError("authorization_denied")
	default:
		return wecomBusinessError("upstream_error")
	}
}

func validWecomText(s string, max int) bool {
	return strings.TrimSpace(s) != "" && utf8.ValidString(s) && utf8.RuneCountInString(s) <= max && strings.IndexFunc(s, unicode.IsControl) < 0
}

var wecomID = regexp.MustCompile(`^[a-zA-Z0-9_-]{1,256}$`)
var wecomRange = regexp.MustCompile(`^([A-Za-z]{1,3})([1-9][0-9]{0,6})(?::([A-Za-z]{1,3})([1-9][0-9]{0,6}))?$`)

func validWecomRange(s string) bool {
	parts := wecomRange.FindStringSubmatch(s)
	if parts == nil {
		return false
	}
	if parts[3] == "" {
		return true
	}
	col := func(value string) int {
		result := 0
		for _, c := range strings.ToUpper(value) {
			result = result*26 + int(c-'A'+1)
		}
		return result
	}
	startRow, startErr := strconv.Atoi(parts[2])
	endRow, endErr := strconv.Atoi(parts[4])
	if startErr != nil || endErr != nil {
		return false
	}
	startCol, endCol := col(parts[1]), col(parts[3])
	return startRow <= endRow && startCol <= endCol &&
		int64(endCol-startCol+1)*int64(endRow-startRow+1) <= 800
}

type wecomDocInput struct {
	ID string `json:"docid"`
}
type wecomPageInput struct {
	Limit  *int   `json:"limit,omitempty"`
	Cursor string `json:"cursor,omitempty"`
}

func (s *wecomPageInput) setLimit(maximum int) bool {
	if s.Limit == nil {
		v := 10
		s.Limit = &v
	}
	return *s.Limit >= 1 && *s.Limit <= maximum && (s.Cursor == "" || validWecomText(s.Cursor, 768))
}

func wecomBusinessInput(name string, raw []byte) (any, bool) {
	if len(raw) > 4096 {
		return nil, false
	}
	switch name {
	case "wecom_search_documents":
		var in struct {
			wecomPageInput
			Query string `json:"query"`
		}
		if decodeWecomObject(raw, &in) && validWecomText(in.Query, 80) && in.setLimit(30) {
			return struct {
				wecomPageInput
				Keywords []string `json:"keywords"`
				Scope    string   `json:"search_scope"`
			}{in.wecomPageInput, []string{strings.TrimSpace(in.Query)}, "title"}, true
		}
	case "wecom_get_document":
		var in wecomDocInput
		if decodeWecomObject(raw, &in) && wecomID.MatchString(in.ID) {
			return struct {
				wecomDocInput
				ContentType string `json:"content_type"`
			}{in, "markdown"}, true
		}
	case "wecom_list_spreadsheet_sheets", "wecom_list_smart_sheet_tables":
		var in wecomDocInput
		if decodeWecomObject(raw, &in) && wecomID.MatchString(in.ID) {
			return in, true
		}
	case "wecom_read_spreadsheet_range":
		var in struct {
			wecomDocInput
			Sheet string `json:"sheet"`
			Range string `json:"range"`
		}
		if decodeWecomObject(raw, &in) && wecomID.MatchString(in.ID) && validWecomText(in.Sheet, 128) && validWecomRange(in.Range) {
			return in, true
		}
	case "wecom_list_smart_sheet_records":
		var in struct {
			wecomDocInput
			wecomPageInput
			Sheet string `json:"sheet_title"`
		}
		if decodeWecomObject(raw, &in) && wecomID.MatchString(in.ID) && validWecomText(in.Sheet, 128) && in.setLimit(30) {
			return in, true
		}
	case "wecom_get_smart_page":
		var in struct {
			wecomDocInput
			PageID string `json:"page_id,omitempty"`
		}
		if decodeWecomObject(raw, &in) && wecomID.MatchString(in.ID) && (in.PageID == "" || wecomID.MatchString(in.PageID)) {
			if in.PageID == "" {
				return in, true
			}
			return map[string]string{"docid": in.ID, "page_id": in.PageID, "content_type": "markdown"}, true
		}
	default:
		return wecomPersonalBusinessInput(name, raw)
	}
	return nil, false
}

func wecomPersonalBusinessInput(name string, raw []byte) (any, bool) {
	switch name {
	case "wecom_get_meeting":
		var in struct {
			ID         string `json:"meeting_id"`
			Occurrence string `json:"sub_meeting_id,omitempty"`
		}
		if decodeWecomObject(raw, &in) && wecomID.MatchString(in.ID) && (in.Occurrence == "" || wecomID.MatchString(in.Occurrence)) {
			ids := map[string]string{"meeting_id": in.ID}
			if in.Occurrence != "" {
				ids["sub_meeting_id"] = in.Occurrence
			}
			return map[string]any{"meeting_ids": []map[string]string{ids}}, true
		}
	case "wecom_list_todos":
		var in wecomPageInput
		if decodeWecomObject(raw, &in) && in.setLimit(20) {
			return in, true
		}
	case "wecom_get_todo":
		var in struct {
			ID string `json:"todo_id"`
		}
		if decodeWecomObject(raw, &in) && wecomID.MatchString(in.ID) {
			return map[string]any{"items": []map[string]string{{"todo_id": in.ID}}}, true
		}
	case "wecom_list_calendar_events":
		var in struct {
			Begin string `json:"begin_time"`
			End   string `json:"end_time"`
		}
		if decodeWecomObject(raw, &in) {
			const layout = "2006-01-02 15:04:05"
			begin, e1 := time.Parse(layout, in.Begin)
			end, e2 := time.Parse(layout, in.End)
			if e1 == nil && e2 == nil && end.After(begin) && end.Sub(begin) <= 30*24*time.Hour {
				return in, true
			}
		}
	}
	return nil, false
}

func doWecomBusiness(ctx context.Context, client *http.Client, path, token string, body any) (map[string]json.RawMessage, error) {
	data, err := json.Marshal(body)
	if err != nil {
		return nil, wecomBusinessError("invalid_arguments")
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, wecomBusinessOrigin+path, bytes.NewReader(data))
	if err != nil {
		return nil, wecomBusinessError("invalid_arguments")
	}
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Accept", "application/json")
	if token != "" {
		req.Header.Set("Authorization", "Bearer "+token)
	}
	res, err := client.Do(req)
	if err != nil {
		return nil, wecomBusinessError("unavailable")
	}
	defer res.Body.Close() //nolint:errcheck // All results are read before closing.
	switch {
	case res.StatusCode == http.StatusUnauthorized:
		return nil, wecomBusinessError("authentication_failed")
	case res.StatusCode == http.StatusForbidden:
		return nil, wecomBusinessError("authorization_denied")
	case res.StatusCode < 200 || res.StatusCode >= 300:
		return nil, wecomBusinessError("unavailable")
	}
	data, err = io.ReadAll(io.LimitReader(res.Body, wecomBusinessMaxResponse+1))
	var out map[string]json.RawMessage
	if err != nil || len(data) > wecomBusinessMaxResponse || json.Unmarshal(data, &out) != nil || out == nil {
		return nil, wecomBusinessError("invalid_response")
	}
	var code *int
	if json.Unmarshal(out["errcode"], &code) != nil || code == nil {
		return nil, wecomBusinessError("invalid_response")
	}
	if *code != 0 {
		return nil, wecomUpstreamCode(*code)
	}
	return out, nil
}

// The vendor endpoint is fixed. Do not apply the generic MCP private-address
// policy to this ordinary HTTPS client or follow a redirect with credentials.
var wecomCLIAuthClient = &http.Client{
	Timeout: 12 * time.Second,
	CheckRedirect: func(*http.Request, []*http.Request) error {
		return http.ErrUseLastResponse
	},
}

// IssueWecomCLIToken exchanges a verified binding's credentials for the
// trusted Backend relay. Never return the provider credential or token to a CLI child.
func IssueWecomCLIToken(ctx context.Context, credential string) (string, error) {
	token, _, err := wecomBusinessToken(ctx, wecomCLIAuthClient, credential)
	return token, err
}

func wecomBusinessToken(ctx context.Context, client *http.Client, secret string) (string, wecomBotCredential, error) {
	var in wecomBotCredential
	if len(secret) > 8192 || !decodeWecomObject([]byte(secret), &in) || !wecomID.MatchString(in.ID) || !validWecomText(in.Secret, 4096) {
		return "", wecomBotCredential{}, wecomBusinessError("authentication_failed")
	}
	now := time.Now()
	var random [8]byte
	if _, err := rand.Read(random[:]); err != nil {
		return "", wecomBotCredential{}, wecomBusinessError("unavailable")
	}
	nonce := fmt.Sprintf("cli_%d_%s", now.UnixMilli(), hex.EncodeToString(random[:]))
	signature := sha256.Sum256([]byte(in.Secret + in.ID + strconv.FormatInt(now.Unix(), 10) + nonce))
	result, err := doWecomBusiness(ctx, client, wecomBusinessAuth, "", map[string]any{
		"bot_id": in.ID, "time": now.Unix(), "nonce": nonce, "signature": hex.EncodeToString(signature[:]), "bind_source": 1,
	})
	if err != nil {
		return "", wecomBotCredential{}, err
	}
	var token string
	if json.Unmarshal(result["token"], &token) != nil || !validWecomText(token, 8192) || strings.IndexFunc(token, unicode.IsSpace) >= 0 {
		return "", wecomBotCredential{}, wecomBusinessError("invalid_response")
	}
	return token, in, nil
}

func wecomBusinessCall(ctx context.Context, client *http.Client, path, token string, body any) (map[string]json.RawMessage, error) {
	payload, err := json.Marshal(body)
	if err != nil {
		return nil, wecomBusinessError("invalid_arguments")
	}
	out, err := doWecomBusiness(ctx, client, path, token, map[string]string{"payload": string(payload)})
	if err != nil {
		return nil, err
	}
	var wire string
	var gateway struct {
		Error *struct {
			Code *int `json:"code"`
		} `json:"error"`
		Result json.RawMessage `json:"result"`
	}
	if json.Unmarshal(out["results_json"], &wire) != nil || json.Unmarshal([]byte(wire), &gateway) != nil {
		return nil, wecomBusinessError("invalid_response")
	}
	if gateway.Error != nil {
		if gateway.Error.Code == nil {
			return nil, wecomBusinessError("invalid_response")
		}
		if *gateway.Error.Code != 0 {
			return nil, wecomUpstreamCode(*gateway.Error.Code)
		}
	}
	if len(gateway.Result) > 0 && gateway.Result[0] == '"' && json.Unmarshal(gateway.Result, &wire) == nil {
		gateway.Result = []byte(wire)
	}
	var result map[string]json.RawMessage
	if json.Unmarshal(gateway.Result, &result) != nil || result == nil {
		return nil, wecomBusinessError("invalid_response")
	}
	if raw := result["errcode"]; raw != nil {
		var code *int
		if json.Unmarshal(raw, &code) != nil || code == nil {
			return nil, wecomBusinessError("invalid_response")
		}
		if *code != 0 {
			return nil, wecomUpstreamCode(*code)
		}
	}
	return result, nil
}

type wecomBusinessRoute struct {
	Path       string `json:"path"`
	BaseURL    string `json:"base_url"`
	HTTPMethod string `json:"http_method"`
}
type wecomBusinessResource struct {
	Methods map[string]wecomBusinessRoute `json:"methods"`
}

func wecomBusinessDiscover(ctx context.Context, client *http.Client, token string, op wecomBusinessMethod) (string, error) {
	result, err := wecomBusinessCall(ctx, client, wecomBusinessDiscovery, token, map[string]string{"service": op.service})
	if err != nil {
		return "", err
	}
	return wecomBusinessDiscoveredRoute(result, op)
}

func wecomBusinessDiscoveredRoute(result map[string]json.RawMessage, op wecomBusinessMethod) (string, error) {
	if raw, exists := result["base_url"]; exists {
		var base string
		if json.Unmarshal(raw, &base) != nil || strings.TrimSuffix(base, "/") != wecomBusinessBase {
			return "", wecomBusinessError("invalid_response")
		}
	}
	var found wecomBusinessRoute
	var ok bool
	if op.resource == "" {
		var methods map[string]wecomBusinessRoute
		if raw := result["methods"]; raw != nil && json.Unmarshal(raw, &methods) != nil {
			return "", wecomBusinessError("invalid_response")
		}
		found, ok = methods[op.method]
	} else {
		var resources map[string]wecomBusinessResource
		if raw := result["resources"]; raw != nil && json.Unmarshal(raw, &resources) != nil {
			return "", wecomBusinessError("invalid_response")
		}
		found, ok = resources[op.resource].Methods[op.method]
	}
	if !ok {
		return "", wecomBusinessError("unsupported")
	}
	if found.HTTPMethod != http.MethodPost || !slices.Contains(op.paths, found.Path) || (found.BaseURL != "" && strings.TrimSuffix(found.BaseURL, "/") != wecomBusinessBase) {
		return "", wecomBusinessError("unsupported")
	}
	return "/cli" + found.Path, nil
}

func (p *MCPProber) probeWecomBusiness(ctx context.Context, plugin service.Plugin, credential string) ([]service.MCPTool, error) {
	def, ok := service.BusinessAdapter(plugin.ID)
	if !ok || def.Provider != "wecom" || !def.MatchesPlugin(plugin) || len(plugin.ChannelBusinessTools) == 0 {
		return nil, wecomBusinessError("authorization_denied")
	}
	ctx, cancel := context.WithTimeout(ctx, 18*time.Second)
	defer cancel()
	client := p.client()
	defer client.CloseIdleConnections()
	token, _, err := wecomBusinessToken(ctx, client, credential)
	if err != nil {
		return nil, err
	}
	return resolveWecomCatalogue(ctx, client, token, def, plugin.ChannelBusinessTools)
}

type wecomBusinessDiscoveryResult struct {
	routes map[string]json.RawMessage
	err    error
}

// Only discovery is called during account setup. A valid legacy/read-only
// grant remains usable even when the same provider doesn't advertise writes.
// Only the immutable version being pinned is considered, not all current tools.
func resolveWecomCatalogue(ctx context.Context, client *http.Client, token string, def service.ChannelBusinessAdapter, version []service.MCPTool) ([]service.MCPTool, error) {
	byService := map[string]wecomBusinessDiscoveryResult{}
	out := make([]service.MCPTool, 0, len(version))
	for _, tool := range version {
		op, write, ok := wecomMethod(tool.Name)
		if !ok || !def.AllowsTool(tool.Name) {
			return nil, wecomBusinessError("unsupported")
		}
		status, present := byService[op.service]
		if !present {
			status.routes, status.err = wecomBusinessCall(ctx, client, wecomBusinessDiscovery, token, map[string]string{"service": op.service})
			byService[op.service] = status
		}
		err := status.err
		if err == nil {
			_, err = wecomBusinessDiscoveredRoute(status.routes, op)
		}
		if err != nil && !write {
			return nil, err
		}
		if err == nil {
			out = append(out, tool)
		}
	}
	return out, nil
}

func (p *MCPProber) callWecomBusiness(ctx context.Context, plugin service.RuntimePlugin, name string, args json.RawMessage) (json.RawMessage, error) {
	def, ok := service.BusinessAdapter(plugin.PluginID)
	op, write, named := wecomMethod(name)
	if !ok || !named || def.Provider != "wecom" || plugin.Endpoint != wecomBusinessBase || !def.AllowsTool(name) ||
		!slices.ContainsFunc(plugin.Tools, func(t service.MCPTool) bool { return t.Name == name }) {
		return nil, wecomBusinessError("authorization_denied")
	}
	if write {
		return p.runWecomWrite(ctx, plugin, op, name, args)
	}
	input, valid := wecomBusinessInput(name, args)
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
	result, err := wecomBusinessCall(ctx, client, path, token, input)
	if err != nil {
		return nil, err
	}
	return projectWecomBusiness(name, op, result, token, creds.Secret)
}

// KIKO does not execute CLI content/file directives or forward upstream
// transport/error envelopes. Do not follow any upstream URI or local path.
func projectWecomBusiness(name string, op wecomBusinessMethod, src map[string]json.RawMessage, token, secret string) (json.RawMessage, error) {
	projected := make(map[string]any, len(op.fields))
	for _, key := range op.fields {
		raw, exists := src[key]
		if !exists {
			continue
		}
		var value any
		d := json.NewDecoder(bytes.NewReader(raw))
		d.UseNumber()
		if d.Decode(&value) != nil {
			return nil, wecomBusinessError("invalid_response")
		}
		projected[key] = value
	}
	if len(projected) == 0 {
		return nil, wecomBusinessError("invalid_response")
	}
	switch name {
	case "wecom_get_document":
		if text, ok := projected["content"].(string); !ok || text == "" {
			if text, ok = projected["markdown"].(string); !ok || text == "" {
				return nil, wecomBusinessError("content_unavailable")
			}
		}
	case "wecom_search_documents":
		docs, ok := projected["docs"].([]any)
		if !ok {
			return nil, wecomBusinessError("invalid_response")
		}
		for i, raw := range docs {
			doc, ok := raw.(map[string]any)
			if !ok {
				return nil, wecomBusinessError("invalid_response")
			}
			out := map[string]any{}
			for _, key := range []string{"docid", "doc_name", "doc_type", "create_time", "modify_time"} {
				if v, present := doc[key]; present {
					out[key] = v
				}
			}
			docs[i] = out
		}
	case "wecom_get_meeting":
		meetings, ok := projected["meetings"].([]any)
		if !ok {
			return nil, wecomBusinessError("invalid_response")
		}
		for i, raw := range meetings {
			meeting, ok := raw.(map[string]any)
			if !ok {
				return nil, wecomBusinessError("invalid_response")
			}
			out := map[string]any{}
			for _, key := range []string{"meeting_id", "sub_meeting_id", "subject", "begin_time", "end_time", "meeting_status", "has_note_permission"} {
				if v, present := meeting[key]; present {
					out[key] = v
				}
			}
			if meeting["has_note_permission"] == true {
				var notes []map[string]string
				if list, ok := meeting["notes"].([]any); ok {
					for _, entry := range list {
						note, _ := entry.(map[string]any)
						if content, ok := note["note_content"].(string); ok && content != "" {
							notes = append(notes, map[string]string{"note_content": content})
						}
					}
				}
				if len(notes) > 0 {
					out["notes"] = notes
				}
			}
			meetings[i] = out
		}
	}
	projectedClean := sanitizeWecomProjection(projected, token, secret, 0)
	output, err := json.Marshal(projectedClean)
	if err != nil || len(output) > 128<<10 {
		return nil, wecomBusinessError("invalid_response")
	}
	return json.Marshal(map[string]any{
		"content": []map[string]string{{"type": "text", "text": string(output)}},
	})
}

func sanitizeWecomProjection(value any, token, secret string, depth int) any {
	if depth > 28 {
		return nil
	}
	replacer := strings.NewReplacer(token, "[redacted]", secret, "[redacted]")
	switch x := value.(type) {
	case map[string]any:
		for key, v := range x {
			canonical := strings.NewReplacer("_", "", "-", "").Replace(strings.ToLower(key))
			if slices.Contains([]string{"token", "accesstoken", "refreshtoken", "authorization", "secret", "appsecret", "apikey", "uakey", "signature", "password", "passwords", "passcode", "meetingpassword", "meetingcode", "shorturl", "errmsg", "error", "file", "filepath", "filepaths", "fileurl", "filename", "filelist", "url", "joinurl", "meetinglink", "downloads", "attachments", "mediaid", "recordingurl", "noteslink", "contenturl", "downloadurl"}, canonical) ||
				strings.Contains(key, token) || strings.Contains(key, secret) {
				delete(x, key)
				continue
			}
			x[key] = sanitizeWecomProjection(v, token, secret, depth+1)
		}
	case []any:
		for i, v := range x {
			x[i] = sanitizeWecomProjection(v, token, secret, depth+1)
		}
	case []map[string]string:
		for _, v := range x {
			for k, s := range v {
				v[k] = replacer.Replace(s)
			}
		}
	case string:
		return replacer.Replace(x)
	}
	return value
}
