package channel

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"sort"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/unrealm-ai/kikonow/event-hub/internal/channelhistory"
)

const wecomAPIOrigin = "https://qyapi.weixin.qq.com"

type wecomHistoryRecord struct {
	UserID string `json:"userid"`
	Name   string `json:"user_name"`
	Time   string `json:"send_time"`
	Type   string `json:"msg_type"`
	Text   struct {
		Content string `json:"content"`
	} `json:"text"`
	File struct {
		Name string `json:"file_name"`
	} `json:"file"`
	Mixed struct {
		Items []struct {
			Type string `json:"msg_type"`
			Text struct {
				Content string `json:"content"`
			} `json:"text"`
			File struct {
				Name string `json:"file_name"`
			} `json:"file"`
		} `json:"items"`
	} `json:"mixed"`
}
type wecomHistoryPage struct {
	Messages []wecomHistoryRecord `json:"messages"`
	HasMore  *bool                `json:"has_more"`
	Cursor   string               `json:"next_cursor"`
}

func (page wecomHistoryPage) valid(previousCount int, seen map[string]bool) bool {
	if page.HasMore == nil || page.Messages == nil || previousCount+len(page.Messages) > 10000 || len(page.Cursor) > 8192 {
		return false
	}
	return !*page.HasMore || (page.Cursor != "" && !seen[page.Cursor])
}

type wecomHistoryHTTP struct {
	client *http.Client
	origin string
	gate   channelhistory.Gate
	job    channelhistory.Job
}

func (h wecomHistoryHTTP) post(ctx context.Context, path string, payload any, token string) ([]byte, error) {
	data, err := json.Marshal(payload)
	if err != nil {
		return nil, err
	}
	req, err := http.NewRequestWithContext(ctx, "POST", h.origin+path, bytes.NewReader(data))
	if err != nil {
		return nil, err
	}
	req.Header.Set("Content-Type", "application/json")
	if token != "" {
		req.Header.Set("Authorization", "Bearer "+token)
	}
	resp, err := h.client.Do(req)
	if err != nil {
		reason := "transport_error"
		networkError, networkErrorOK := errors.AsType[net.Error](err)
		if errors.Is(err, context.Canceled) {
			reason = "canceled"
		} else if errors.Is(err, context.DeadlineExceeded) || (networkErrorOK && networkError.Timeout()) {
			reason = "timeout"
		}
		return nil, wecomHistoryError{code: "wecom_history_unavailable", step: path, reason: reason}
	}
	defer func() { _ = resp.Body.Close() }() //nolint:errcheck // Read errors are handled below.
	if resp.StatusCode != 200 {
		return nil, wecomHistoryError{code: "wecom_history_unavailable", step: path, reason: "http_status", httpStatus: resp.StatusCode}
	}
	raw, err := io.ReadAll(io.LimitReader(resp.Body, (4<<20)+1))
	if err != nil || len(raw) > 4<<20 {
		return nil, wecomHistoryError{code: "wecom_history_invalid_response", step: path, reason: "invalid_response", httpStatus: resp.StatusCode}
	}
	return raw, nil
}
func (h wecomHistoryHTTP) call(ctx context.Context, path string, payload any, token string, out any) error {
	data, err := json.Marshal(payload)
	if err != nil {
		return err
	}
	raw, err := h.post(ctx, path, map[string]string{"payload": string(data)}, token)
	if err != nil {
		return err
	}
	var envelope struct {
		Code    *int   `json:"errcode"`
		Results string `json:"results_json"`
	}
	if json.Unmarshal(raw, &envelope) != nil || envelope.Code == nil {
		return wecomHistoryError{code: "wecom_history_provider_error", step: path, reason: "invalid_envelope", httpStatus: http.StatusOK}
	}
	if *envelope.Code != 0 {
		return wecomHistoryError{code: "wecom_history_provider_error", step: path, reason: "provider_error", httpStatus: http.StatusOK, providerCode: envelope.Code, providerLayer: "envelope"}
	}
	var result struct {
		Result string `json:"result"`
		Error  *struct {
			Code int `json:"code"`
		} `json:"error"`
	}
	if json.Unmarshal([]byte(envelope.Results), &result) != nil {
		return wecomHistoryError{code: "wecom_history_invalid_result", step: path, reason: "invalid_result", httpStatus: http.StatusOK}
	}
	if result.Error != nil && result.Error.Code != 0 {
		return wecomHistoryError{code: "wecom_history_invalid_result", step: path, reason: "provider_error", httpStatus: http.StatusOK, providerCode: &result.Error.Code, providerLayer: "result"}
	}
	if json.Unmarshal([]byte(result.Result), out) != nil {
		return wecomHistoryError{code: "wecom_history_invalid_result", step: path, reason: "invalid_result", httpStatus: http.StatusOK}
	}
	return nil
}
func (h wecomHistoryHTTP) connect(ctx context.Context, b Binding, resource string) (string, error) {
	cacheable := h.origin == wecomAPIOrigin && b.Credentials.AppID != "" && b.Credentials.AppSecret != ""
	if cacheable {
		if tok, ok := getCachedWecomCLIToken(b.Credentials.AppID, b.Credentials.AppSecret, resource, time.Now()); ok {
			return tok, nil
		}
	}
	token, err := h.issueToken(ctx, b)
	if err != nil {
		return "", err
	}
	var discovery struct {
		Base      string `json:"base_url"`
		Resources map[string]struct {
			Methods map[string]struct {
				Method string `json:"http_method"`
				Path   string `json:"path"`
			} `json:"methods"`
		} `json:"resources"`
	}
	if err = h.call(ctx, "/cli/service/discovery", map[string]string{"service": "chat"}, token, &discovery); err != nil {
		return "", err
	}
	method := discovery.Resources[resource].Methods["list"]
	if (discovery.Base != "" && discovery.Base != wecomAPIOrigin+"/cli") || method.Method != "POST" || method.Path != "/chat/"+resource+"/list" {
		return "", wecomHistoryError{code: "wecom_history_discovery_mismatch", step: "/cli/service/discovery"}
	}
	if cacheable {
		putCachedWecomCLIToken(b.Credentials.AppID, b.Credentials.AppSecret, resource, token, time.Now())
	}
	return token, nil
}

func (h wecomHistoryHTTP) issueToken(ctx context.Context, b Binding) (string, error) {
	now := time.Now().Unix()
	nonce := wireID("cli_")
	hash := sha256.Sum256([]byte(fmt.Sprintf("%s%s%d%s", b.Credentials.AppSecret, b.Credentials.AppID, now, nonce)))
	raw, err := h.post(ctx, "/cgi-bin/aibot/cli/get_cli_config", map[string]any{"bot_id": b.Credentials.AppID, "time": now, "nonce": nonce, "signature": hex.EncodeToString(hash[:]), "bind_source": 1}, "")
	if err != nil {
		return "", err
	}
	var auth struct {
		Code  *int   `json:"errcode"`
		Token string `json:"token"`
	}
	if json.Unmarshal(raw, &auth) != nil || auth.Code == nil {
		return "", wecomHistoryError{code: "wecom_history_authentication_failed", step: "/cgi-bin/aibot/cli/get_cli_config", reason: "invalid_envelope", httpStatus: http.StatusOK}
	}
	if *auth.Code != 0 {
		return "", wecomHistoryError{code: "wecom_history_authentication_failed", step: "/cgi-bin/aibot/cli/get_cli_config", reason: "provider_error", httpStatus: http.StatusOK, providerCode: auth.Code, providerLayer: "envelope"}
	}
	if auth.Token == "" || len(auth.Token) > 8192 || strings.ContainsAny(auth.Token, "\x00\r\n\t ") {
		return "", wecomHistoryError{code: "wecom_history_authentication_failed", step: "/cgi-bin/aibot/cli/get_cli_config", reason: "invalid_token", httpStatus: http.StatusOK}
	}
	return auth.Token, nil
}

var wecomBeijing = time.FixedZone("UTC+08:00", 8*3600)

func wecomHistoryTime(at int64) string {
	return time.UnixMilli(at).In(wecomBeijing).Format("2006-01-02 15:04:05")
}
func parseWecomHistoryTime(raw string) (int64, error) {
	t, err := time.ParseInLocation("2006-01-02 15:04:05", raw, wecomBeijing)
	if err != nil || t.Format("2006-01-02 15:04:05") != raw {
		return 0, wecomHistoryError{code: "wecom_history_invalid_time", step: "validate_history"}
	}
	return t.UnixMilli(), nil
}

// History file identifiers are not stable authorization or attachment URLs.
// Preserve their names/types as quoted metadata, never fetch file bodies here.
func wecomHistoryText(record wecomHistoryRecord) string {
	file := func(name string) string {
		name = strings.TrimSpace(strings.Map(func(r rune) rune {
			if r < 32 || r == 127 {
				return ' '
			}
			return r
		}, name))
		if len([]rune(name)) > 256 {
			name = string([]rune(name)[:256])
		}
		if name == "" {
			return "[文件，未读取正文]"
		}
		return fmt.Sprintf("[文件：%q，未读取正文]", name)
	}
	switch record.Type {
	case "text":
		return record.Text.Content
	case "file":
		return file(record.File.Name)
	case "mixed":
		var parts []string
		for _, item := range record.Mixed.Items {
			switch item.Type {
			case "text":
				parts = append(parts, item.Text.Content)
			case "file":
				parts = append(parts, file(item.File.Name))
			default:
				parts = append(parts, "[非文本消息，未读取附件内容]")
			}
		}
		if len(parts) > 0 {
			return strings.Join(parts, "\n")
		}
	}
	return "[非文本消息，未读取附件内容]"
}

func fetchWecomHistory(ctx context.Context, b Binding, j channelhistory.Job, gate channelhistory.Gate) (channelhistory.Snapshot, error) {
	client := &http.Client{Timeout: 5 * time.Second, CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}
	return fetchWecomHistoryWithHTTP(ctx, b, j, gate, client, wecomAPIOrigin, time.Now())
}
func fetchWecomHistoryWithHTTP(ctx context.Context, b Binding, j channelhistory.Job, gate channelhistory.Gate, client *http.Client, origin string, now time.Time) (channelhistory.Snapshot, error) {
	empty := channelhistory.Snapshot{JobID: j.ID, TriggerID: j.TriggerID, Messages: []channelhistory.Message{}}
	if !validWecomHistoryJob(b, j) {
		return empty, wecomHistoryError{code: "wecom_recent_context_unavailable", step: "validate_request"}
	}
	if gate == nil {
		return empty, wecomHistoryError{code: "wecom_history_authorization_missing", step: "validate_request"}
	}
	if err := gate(ctx, j); err != nil {
		return empty, err
	}
	ctx, cancel := context.WithTimeout(ctx, 12*time.Second)
	defer cancel()
	// Provider history timestamps have only second precision. The authenticated
	// callback supplies a receive timestamp, not a history message identifier.
	// Exclude both boundary seconds; messages in them cannot be ordered safely.
	end := j.TriggerTimeMS / 1000 * 1000
	start := end - 7*86400000 + 60000
	minimum := (now.UnixMilli()+999)/1000*1000 - 7*86400000 + 60000
	if minimum > start {
		start = minimum
	}
	if start >= end {
		return empty, wecomHistoryError{code: "wecom_recent_context_out_of_range", step: "validate_request"}
	}
	if j.PreviousTriggerTimeMS > 0 {
		lower := j.PreviousTriggerTimeMS/1000*1000 + 1000
		if lower >= end {
			if err := gate(ctx, j); err != nil {
				return empty, err
			}
			return wecomHistorySnapshot(empty, []channelhistory.Message{}, false)
		}
		if lower > start {
			start = lower
		}
	}
	h := wecomHistoryHTTP{client: client, origin: origin, gate: gate, job: j}
	token, err := h.connect(ctx, b, "messages")
	if err != nil {
		return empty, err
	}

	var cursor string
	seen := map[string]bool{}
	descending := []channelhistory.Message{}
	for pageNumber := 0; pageNumber < 8; pageNumber++ {
		var page wecomHistoryPage
		payload := map[string]any{"chat_id": j.ChatID, "begin_time": wecomHistoryTime(start), "end_time": wecomHistoryTime(end)}
		if cursor != "" {
			payload["cursor"] = cursor
		}
		if err = h.call(ctx, "/cli/chat/messages/list", payload, token, &page); err != nil {
			if origin == wecomAPIOrigin {
				invalidateWecomCLIToken(b.Credentials.AppID, b.Credentials.AppSecret, "messages")
			}
			return empty, err
		}
		if !page.valid(len(descending), seen) {
			return empty, wecomHistoryError{code: "wecom_history_invalid_page", step: "validate_history"}
		}
		// Provider pages are ascending; reverse each page before appending older pages.
		for index := len(page.Messages) - 1; index >= 0; index-- {
			record := page.Messages[index]
			at, e := parseWecomHistoryTime(record.Time)
			if e != nil || at < start || at > end || !validWecomID(record.UserID) || record.Type == "" || len(record.Type) > 64 || len(record.Name) > 256 {
				return empty, wecomHistoryError{code: "wecom_history_invalid_record", step: "validate_history"}
			}
			text := wecomHistoryText(record)
			descending = append(descending, channelhistory.Message{RecordKey: fmt.Sprintf("page:%d:record:%d", pageNumber, index), SenderID: record.UserID, SenderName: record.Name, SenderType: "unknown", TimeMS: at, Type: record.Type, Text: text})
		}
		selected, done, e := selectWecomRecent(descending, j, !*page.HasMore)
		if e != nil {
			return empty, e
		}
		if done {
			if err = gate(ctx, j); err != nil {
				return empty, err
			}
			return wecomHistorySnapshot(empty, selected, *page.HasMore || len(wecomBeforeBoundary(descending, j)) > j.Limit)
		}
		if !*page.HasMore {
			break
		}
		seen[page.Cursor] = true
		cursor = page.Cursor
	}
	// The bounded page budget is exhausted; return only the already authorized
	// records, rather than discard useful context or fetch indefinitely.
	selected, _, e := selectWecomRecent(descending, j, true)
	if e != nil {
		return empty, e
	}
	if err = gate(ctx, j); err != nil {
		return empty, err
	}
	return wecomHistorySnapshot(empty, selected, true)
}

func wecomHistorySnapshot(snapshot channelhistory.Snapshot, items []channelhistory.Message, truncated bool) (channelhistory.Snapshot, error) {
	raw, err := json.Marshal(items)
	if err != nil {
		return snapshot, err
	}
	hash := sha256.Sum256(raw)
	snapshot.Messages = items
	snapshot.Digest = hex.EncodeToString(hash[:])
	snapshot.Truncated = truncated
	return snapshot, nil
}

func wecomBeforeBoundary(rows []channelhistory.Message, j channelhistory.Job) []channelhistory.Message {
	upper := j.TriggerTimeMS / 1000 * 1000
	lower := int64(0)
	if j.PreviousTriggerTimeMS > 0 {
		lower = j.PreviousTriggerTimeMS / 1000 * 1000
	}
	out := make([]channelhistory.Message, 0, len(rows))
	for _, row := range rows {
		if row.TimeMS < upper && row.TimeMS > lower {
			out = append(out, row)
		}
	}
	// Provider pages have newest pages first, records ascending within a page.
	// Keep provider order for equal-second records; don't collapse identical text.
	sort.SliceStable(out, func(i, j int) bool { return out[i].TimeMS > out[j].TimeMS })
	return out
}

func selectWecomRecent(rows []channelhistory.Message, j channelhistory.Job, exhausted bool) ([]channelhistory.Message, bool, error) {
	before := wecomBeforeBoundary(rows, j)
	if len(before) < j.Limit && !exhausted {
		return nil, false, nil
	}
	count := min(len(before), j.Limit)
	out := make([]channelhistory.Message, 0, count)
	size, runes := 0, 0
	for i := count - 1; i >= 0; i-- {
		size += len(before[i].Text)
		runes += utf8.RuneCountInString(before[i].Text)
		if size > 128*1024 || runes > 32768 {
			return nil, false, wecomHistoryError{code: "wecom_recent_context_too_large", step: "validate_history"}
		}
		out = append(out, before[i])
	}
	return out, true, nil
}

// WecomGroupRange is retained across pages. This is a provider capability, not
// a public endpoint or authorization to discover arbitrary installations.
type WecomGroupRange struct {
	BeginMS, EndMS int64
	Cursor         string
}
type WecomRecentGroup struct {
	ID              string `json:"chat_id"`
	Name            string `json:"chat_name"`
	LastMessageTime string `json:"last_msg_time"`
}
type WecomRecentGroups struct {
	Items []WecomRecentGroup
	Next  *WecomGroupRange
}

func ListWecomRecentGroups(ctx context.Context, b Binding, range_ *WecomGroupRange, authorize func(context.Context) error) (WecomRecentGroups, error) {
	client := &http.Client{Timeout: 5 * time.Second, CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}
	return listWecomRecentGroups(ctx, b, range_, authorize, client, wecomAPIOrigin, time.Now())
}
func listWecomRecentGroups(ctx context.Context, b Binding, range_ *WecomGroupRange, authorize func(context.Context) error, client *http.Client, origin string, now time.Time) (WecomRecentGroups, error) {
	out := WecomRecentGroups{Items: []WecomRecentGroup{}}
	if authorize == nil || !b.Enabled || b.Provider != "wecom" || b.TenantID != b.Credentials.AppID {
		return out, wecomHistoryError{code: "wecom_group_scope_invalid", step: "validate_group_list"}
	}
	r := WecomGroupRange{EndMS: now.UnixMilli() / 1000 * 1000}
	r.BeginMS = r.EndMS - 7*86400000 + 60000
	if range_ != nil {
		r = *range_
	}
	if r.BeginMS < now.UnixMilli()-7*86400000 || r.EndMS > now.UnixMilli()+1000 || r.EndMS <= r.BeginMS || r.BeginMS%1000 != 0 || r.EndMS%1000 != 0 || len(r.Cursor) > 8192 || strings.ContainsAny(r.Cursor, "\x00\r\n") {
		return out, wecomHistoryError{code: "wecom_group_range_invalid", step: "validate_group_list"}
	}
	if err := authorize(ctx); err != nil {
		return out, err
	}
	h := wecomHistoryHTTP{client: client, origin: origin, gate: func(call context.Context, _ channelhistory.Job) error { return authorize(call) }}
	token, err := h.connect(ctx, b, "groups")
	if err != nil {
		return out, err
	}
	payload := map[string]any{"begin_time": wecomHistoryTime(r.BeginMS), "end_time": wecomHistoryTime(r.EndMS)}
	if r.Cursor != "" {
		payload["cursor"] = r.Cursor
	}
	var page struct {
		Groups  []WecomRecentGroup `json:"chats"`
		HasMore *bool              `json:"has_more"`
		Cursor  string             `json:"next_cursor"`
	}
	if err = h.call(ctx, "/cli/chat/groups/list", payload, token, &page); err != nil {
		if origin == wecomAPIOrigin {
			invalidateWecomCLIToken(b.Credentials.AppID, b.Credentials.AppSecret, "groups")
		}
		return out, err
	}
	if page.Groups == nil || page.HasMore == nil || len(page.Groups) > 10000 || len(page.Cursor) > 8192 || (*page.HasMore && (page.Cursor == "" || page.Cursor == r.Cursor)) {
		return out, wecomHistoryError{code: "wecom_group_page_invalid", step: "validate_group_list"}
	}
	for _, g := range page.Groups {
		if !validWecomID(g.ID) || len(g.Name) > 1024 {
			return out, wecomHistoryError{code: "wecom_group_invalid", step: "validate_group_list"}
		}
	}
	out.Items = page.Groups
	if *page.HasMore {
		r.Cursor = page.Cursor
		out.Next = &r
	}
	return out, nil
}

func validWecomHistoryJob(b Binding, j channelhistory.Job) bool {
	return b.Enabled && b.Provider == "wecom" && j.Mode == "wecom_recent" && j.ThreadID == "" && j.ChatID != "" && j.TenantID == b.Credentials.AppID && j.TriggerTimeMS > 0 && j.Limit >= 1 && j.Limit <= 100 && ((j.PreviousTriggerID == "" && j.PreviousTriggerTimeMS == 0) || (j.PreviousTriggerID != "" && j.PreviousTriggerID != j.TriggerID && j.PreviousTriggerTimeMS > 0 && j.PreviousTriggerTimeMS <= j.TriggerTimeMS))
}
