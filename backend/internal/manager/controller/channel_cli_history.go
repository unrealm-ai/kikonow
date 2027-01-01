package controller

import (
	"bytes"
	"context"
	"encoding/json"
	jsonv2 "encoding/json/v2"
	"net/url"
	"strings"

	"github.com/unrealm-ai/kikonow/backend/internal/manager/service"
)

type channelCLIHistoryStore interface {
	ChannelCLIHistory(context.Context, service.DelegationIdentity, string, string, string) (string, error)
	ChannelCLIHistoryEvidence(context.Context, service.DelegationIdentity, string, string, string, string, []string) error
	ChannelCLIHistoryResource(context.Context, service.DelegationIdentity, string, string, string) (string, string, error)
	ChannelCLIQuotedMessage(context.Context, service.DelegationIdentity, string, string) (string, string, error)
	ChannelCLIQuoteEvidence(context.Context, service.DelegationIdentity, string, string) error
	ChannelCLIQuoteAttachment(context.Context, service.DelegationIdentity, string, string) (string, string, error)
	ChannelCLIOfficeEvidence(context.Context, service.DelegationIdentity, string, string, []string) error
	ChannelCLIOfficeResource(context.Context, service.DelegationIdentity, string, string) (string, error)
}

type cliHistoryAccess struct {
	chat, resource   string
	read             bool
	valid            bool
	quotedLookup     bool
	quotedAttachment bool
}

func feishuHistoryAccess(method string, target *url.URL) cliHistoryAccess {
	p := strings.Split(strings.TrimPrefix(target.Path, "/open-apis/im/v1/"), "/")
	if !strings.HasPrefix(target.Path, "/open-apis/im/v1/") {
		return cliHistoryAccess{valid: true}
	}
	if p[0] == "messages" {
		if len(p) == 1 && method == "GET" {
			q := target.Query()
			valid := len(q["container_id"]) == 1 && len(q["container_id_type"]) == 1 && q.Get("container_id") != ""
			if q.Get("container_id_type") == "thread" {
				return cliHistoryAccess{resource: "thread:" + q.Get("container_id"), read: true, valid: valid}
			}
			return cliHistoryAccess{chat: q.Get("container_id"), read: true, valid: valid && q.Get("container_id_type") == "chat"}
		}
		if len(p) > 1 && (method == "GET" || (method == "POST" && len(p) == 3 && (p[2] == "forward" || p[2] == "merge_forward"))) {
			return cliHistoryAccess{resource: p[1], read: true, valid: strings.HasPrefix(p[1], "om_"), quotedLookup: method == "GET" && len(p) == 2, quotedAttachment: method == "GET" && len(p) == 4 && p[2] == "resources" && p[3] != ""}
		}
	}
	return cliHistoryAccess{valid: true}
}

func feishuMessageScopes(ids []string, quotedLookup bool) ([]cliHistoryAccess, bool) {
	if len(ids) == 0 || len(ids) > 100 {
		return nil, false
	}
	var accesses []cliHistoryAccess
	for _, id := range ids {
		if !strings.HasPrefix(id, "om_") {
			return accesses, false
		}
		accesses = append(accesses, cliHistoryAccess{resource: id, read: true, valid: true, quotedLookup: quotedLookup})
	}
	return accesses, true
}

func feishuSearchScopes(raw json.RawMessage) ([]cliHistoryAccess, bool) {
	var filter map[string]json.RawMessage
	var chats []string
	if jsonv2.Unmarshal(raw, &filter) != nil || jsonv2.Unmarshal(filter["chat_ids"], &chats) != nil || len(chats) == 0 || len(chats) > 50 {
		return nil, false
	}
	var accesses []cliHistoryAccess
	for _, chat := range chats {
		if !strings.HasPrefix(chat, "oc_") {
			return nil, false
		}
		accesses = append(accesses, cliHistoryAccess{chat: chat, read: true, valid: true})
	}
	return accesses, true
}

// Classify official compound IM endpoints by every chat/message identifier.
// Normalize JSON before upstream forwarding to give both parsers identical keys.
func feishuHistoryScopes(method string, target *url.URL, body []byte) ([]cliHistoryAccess, []byte, bool) {
	route := target.Path
	if _, err := url.ParseQuery(target.RawQuery); err != nil {
		return nil, body, false
	}
	if method == "GET" && route == "/open-apis/im/v1/messages/mget" {
		var ids []string
		for _, v := range target.Query()["message_ids"] {
			ids = append(ids, strings.Split(v, ",")...)
		}
		accesses, valid := feishuMessageScopes(ids, true)
		return accesses, body, valid
	}
	if method == "GET" && strings.HasPrefix(route, "/open-apis/im/v1/files/") && strings.HasSuffix(route, "/folder") {
		q := target.Query()
		return []cliHistoryAccess{{resource: q.Get("srcid"), read: true, valid: len(q["srcid"]) == 1 && len(q["srctype"]) == 1 && q.Get("srctype") == "message" && strings.HasPrefix(q.Get("srcid"), "om_")}}, body, true
	}
	if method == "GET" && route == "/open-apis/im/v1/pins" {
		q := target.Query()
		return []cliHistoryAccess{{chat: q.Get("chat_id"), read: true, valid: len(q["chat_id"]) == 1 && q.Get("chat_id") != ""}}, body, true
	}
	if method == "POST" && strings.HasPrefix(route, "/open-apis/im/v1/threads/") && strings.HasSuffix(route, "/forward") {
		id := strings.TrimSuffix(strings.TrimPrefix(route, "/open-apis/im/v1/threads/"), "/forward")
		return []cliHistoryAccess{{resource: "thread:" + id, read: true, valid: id != "" && !strings.Contains(id, "/")}}, body, true
	}
	if method == "POST" && (route == "/open-apis/im/v1/messages/search" || route == "/open-apis/im/v1/messages/merge_forward" || route == "/open-apis/im/v1/messages/reactions/batch_query" || route == "/open-apis/im/v1/messages/read_status") {
		// Keep numbers lossless when rebuilding the authorized request.
		var fields map[string]json.RawMessage
		if jsonv2.Unmarshal(body, &fields) != nil || fields == nil {
			return nil, body, false
		}
		normalized, err := json.Marshal(fields)
		if err != nil {
			return nil, body, false
		}
		if route == "/open-apis/im/v1/messages/search" {
			accesses, valid := feishuSearchScopes(fields["filter"])
			if !valid {
				return nil, body, false
			}
			return accesses, normalized, true
		}
		var ids []string
		switch route {
		case "/open-apis/im/v1/messages/merge_forward":
			if jsonv2.Unmarshal(fields["message_id_list"], &ids) != nil {
				return nil, body, false
			}
		case "/open-apis/im/v1/messages/read_status":
			if jsonv2.Unmarshal(fields["message_ids"], &ids) != nil {
				return nil, body, false
			}
		default:
			var queries []map[string]json.RawMessage
			if jsonv2.Unmarshal(fields["queries"], &queries) != nil {
				return nil, body, false
			}
			for _, q := range queries {
				var id string
				if jsonv2.Unmarshal(q["message_id"], &id) != nil {
					return nil, body, false
				}
				ids = append(ids, id)
			}
		}
		accesses, valid := feishuMessageScopes(ids, false)
		return accesses, normalized, valid
	}
	a := feishuHistoryAccess(method, target)
	return []cliHistoryAccess{a}, body, a.valid
}

func wecomHistoryAccess(route string, body []byte) cliHistoryAccess {
	switch route {
	case "/chat/messages/list", "/message/files/get":
		var wrapper struct {
			Payload string `json:"payload"`
		}
		if jsonv2.Unmarshal(body, &wrapper) != nil {
			return cliHistoryAccess{read: true}
		}
		var p map[string]json.RawMessage
		if jsonv2.Unmarshal([]byte(wrapper.Payload), &p) != nil {
			return cliHistoryAccess{read: true}
		}
		key := "chat_id"
		if route == "/message/files/get" {
			key = "media_id"
		}
		// Canonical reconstruction of the sensitive request happens in the relay,
		// so different JSON parsers cannot disagree on duplicate destination keys.
		var value string
		if jsonv2.Unmarshal(p[key], &value) != nil || value == "" {
			return cliHistoryAccess{read: true}
		}
		if key == "chat_id" {
			return cliHistoryAccess{chat: value, read: true, valid: true}
		}
		return cliHistoryAccess{resource: "media:" + value, read: true, valid: true}
	default:
		return cliHistoryAccess{valid: true}
	}
}

func (s *Server) authorizeCLIHistory(ctx context.Context, g feishuCLIGrant, provider string, a cliHistoryAccess) (string, string, bool) {
	if !a.valid {
		return "", "", false
	}
	if !a.read {
		return "", "", true
	}
	store, ok := s.Engines.(channelCLIHistoryStore)
	if !ok {
		return "", "", false
	}
	if a.resource != "" {
		chat, q, err := store.ChannelCLIHistoryResource(ctx, g.Identity, provider, g.Binding.ID, a.resource)
		return chat, q, err == nil
	}
	q, err := store.ChannelCLIHistory(ctx, g.Identity, provider, g.Binding.ID, a.chat)
	return a.chat, q, err == nil
}

func (s *Server) recordCLIHistory(ctx context.Context, g feishuCLIGrant, provider, chat, query string, raw []byte, collect bool) bool {
	store, ok := s.Engines.(channelCLIHistoryStore)
	if !ok {
		return false
	}
	if provider == "feishu" {
		if _, ok = s.feishuCLICredential(ctx, g); !ok {
			return false
		}
	} else if _, ok = s.wecomCLICredential(ctx, g); !ok {
		return false
	}
	var resources []string
	if collect {
		resources = cliHistoryResources(provider, raw)
	}
	return store.ChannelCLIHistoryEvidence(ctx, g.Identity, provider, g.Binding.ID, chat, query, resources) == nil
}

func cliHistoryResources(provider string, raw []byte) []string {
	var items []json.RawMessage
	if provider == "wecom" {
		var envelope struct {
			Code    *int   `json:"errcode"`
			Results string `json:"results_json"`
		}
		var response struct {
			Result string `json:"result"`
		}
		var page struct {
			Messages []json.RawMessage `json:"messages"`
		}
		if json.Unmarshal(raw, &envelope) != nil || envelope.Code == nil || *envelope.Code != 0 || json.Unmarshal([]byte(envelope.Results), &response) != nil || json.Unmarshal([]byte(response.Result), &page) != nil {
			return nil
		}
		items = page.Messages
	} else {
		var page struct {
			Code *int `json:"code"`
			Data struct {
				Items []json.RawMessage `json:"items"`
			} `json:"data"`
		}
		if json.Unmarshal(raw, &page) != nil || page.Code == nil || *page.Code != 0 {
			return nil
		}
		items = page.Data.Items
	}
	var ids []string
	for _, item := range items {
		if provider == "feishu" {
			var msg struct {
				ID       string `json:"message_id"`
				ThreadID string `json:"thread_id"`
			}
			if json.Unmarshal(item, &msg) == nil && strings.HasPrefix(msg.ID, "om_") {
				ids = append(ids, msg.ID)
				if msg.ThreadID != "" {
					ids = append(ids, "thread:"+msg.ThreadID)
				}
			}
			continue
		}
		var msg struct {
			File, Image, Voice, Video struct {
				MediaID string `json:"media_id"`
			}
			Mixed struct {
				Items []struct {
					Image struct {
						MediaID string `json:"media_id"`
					} `json:"image"`
				} `json:"items"`
			}
		}
		if json.Unmarshal(item, &msg) != nil {
			continue
		}
		for _, v := range []string{msg.File.MediaID, msg.Image.MediaID, msg.Voice.MediaID, msg.Video.MediaID} {
			if v != "" {
				ids = append(ids, "media:"+v)
			}
		}
		for _, v := range msg.Mixed.Items {
			if v.Image.MediaID != "" {
				ids = append(ids, "media:"+v.Image.MediaID)
			}
		}
	}
	return ids
}

// Evidence from a compound result is never attributed to any other chat.
func feishuHistoryPageForChat(raw []byte, chat string) []byte {
	var page struct {
		Code *int `json:"code"`
		Data struct {
			Items []json.RawMessage `json:"items"`
		} `json:"data"`
	}
	if json.Unmarshal(raw, &page) != nil || page.Code == nil || *page.Code != 0 {
		return nil
	}
	items := []json.RawMessage{}
	for _, item := range page.Data.Items {
		var m struct {
			ChatID string `json:"chat_id"`
		}
		if json.Unmarshal(item, &m) == nil && m.ChatID == chat {
			items = append(items, item)
		}
	}
	page.Data.Items = items
	result, err := json.Marshal(page)
	if err != nil {
		return nil
	}
	return result
}

// Leave binary attachments intact. Remove only KIKO task bearer links from
// JSON strings (including provider JSON-in-string content), as in existing
// automatic/group history. All other metadata remains untouched.
func redactCLIHistoryResponse(raw []byte) []byte {
	var data any
	decoder := json.NewDecoder(bytes.NewReader(raw))
	decoder.UseNumber()
	if decoder.Decode(&data) != nil {
		return raw
	}
	var redact func(any, int) (any, bool)
	redact = func(v any, depth int) (any, bool) {
		if depth > 12 {
			return v, false
		}
		switch x := v.(type) {
		case string:
			if strings.HasPrefix(strings.TrimSpace(x), "{") || strings.HasPrefix(strings.TrimSpace(x), "[") {
				var nested any
				d := json.NewDecoder(strings.NewReader(x))
				d.UseNumber()
				if d.Decode(&nested) == nil {
					if n, changed := redact(nested, depth+1); changed {
						if r, err := json.Marshal(n); err == nil {
							return string(r), true
						}
					}
				}
			}
			text := service.RedactTaskDetailBearer(x)
			return text, text != x
		case []any:
			changed := false
			for i, c := range x {
				if n, ok := redact(c, depth+1); ok {
					x[i] = n
					changed = true
				}
			}
			return x, changed
		case map[string]any:
			changed := false
			for k, c := range x {
				if n, ok := redact(c, depth+1); ok {
					x[k] = n
					changed = true
				}
			}
			return x, changed
		default:
			return v, false
		}
	}
	if result, changed := redact(data, 0); changed {
		if r, err := json.Marshal(result); err == nil {
			return r
		}
	}
	return raw
}

// Only message-list/detail and pin/search APIs may mint identifiers.
// In particular, downloaded JSON files cannot masquerade as history results.
func feishuMayCollectEvidence(method, route string) bool {
	if method == "GET" {
		if route == "/open-apis/im/v1/messages" || route == "/open-apis/im/v1/messages/mget" || route == "/open-apis/im/v1/pins" {
			return true
		}
		tail := strings.TrimPrefix(route, "/open-apis/im/v1/messages/")
		return tail != route && strings.HasPrefix(tail, "om_") && !strings.Contains(tail, "/")
	}
	return method == "POST" && route == "/open-apis/im/v1/messages/search"
}

// The native CLI automatically polls arbitrary returned task IDs. History
// operations are synchronous; fail closed on an unexpected polling response.
func wecomHistoryLongTask(raw []byte) bool {
	var envelope struct {
		TaskID  string `json:"taskid"`
		Results string `json:"results_json"`
	}
	if json.Unmarshal(raw, &envelope) != nil {
		return false
	}
	if envelope.TaskID != "" {
		return true
	}
	var result struct {
		TaskID string `json:"taskid"`
	}
	return json.Unmarshal([]byte(envelope.Results), &result) == nil && result.TaskID != ""
}

// For generic media, only typed provider-issued IDs from known office
// acquisition responses count as provenance. Never scan document/mail text.
func wecomOfficeResources(route string, raw []byte) []string {
	// File bytes may themselves be JSON and must not mint task/media evidence.
	if strings.HasSuffix(route, "/download") || route == "/message/files/get" {
		return nil
	}
	type response struct {
		Code    *int   `json:"errcode"`
		Results string `json:"results_json"`
		Result  string `json:"result"`
		TaskID  string `json:"taskid"`
		Error   *struct {
			Code int `json:"code"`
		} `json:"error"`
	}
	var envelope response
	if json.Unmarshal(raw, &envelope) != nil || (envelope.Code != nil && *envelope.Code != 0) || (envelope.Error != nil && envelope.Error.Code != 0) {
		return nil
	}
	result := envelope
	if envelope.Results != "" {
		if json.Unmarshal([]byte(envelope.Results), &result) != nil || (result.Error != nil && result.Error.Code != 0) {
			return nil
		}
	}
	var ids []string
	for _, v := range []string{envelope.TaskID, result.TaskID} {
		if v != "" {
			ids = append(ids, "poll:"+v)
		}
	}
	type media struct {
		MediaID string `json:"media_id"`
	}
	payload := raw
	if result.Result != "" {
		payload = []byte(result.Result)
	}
	switch route {
	case "/file/upload", "/media/upload":
		var uploaded media
		if json.Unmarshal(payload, &uploaded) == nil && uploaded.MediaID != "" {
			ids = append(ids, "media:"+uploaded.MediaID)
		}
	case "/mail/get":
		var page struct {
			MailList []struct {
				Attachments  []media `json:"attachments"`
				InlineImages []media `json:"inline_images"`
			} `json:"mail_list"`
		}
		if json.Unmarshal(payload, &page) == nil {
			for _, m := range page.MailList {
				for _, v := range append(m.Attachments, m.InlineImages...) {
					if v.MediaID != "" {
						ids = append(ids, "media:"+v.MediaID)
					}
				}
			}
		}
	}
	return ids
}

func (s *Server) wecomMediaAllowed(ctx context.Context, g feishuCLIGrant, resource string) bool {
	store, ok := s.Engines.(channelCLIHistoryStore)
	if !ok {
		return false
	}
	if _, _, err := store.ChannelCLIHistoryResource(ctx, g.Identity, "wecom", g.Binding.ID, resource); err == nil {
		return true
	}
	_, err := store.ChannelCLIOfficeResource(ctx, g.Identity, g.Binding.ID, resource)
	return err == nil
}

// Capture explicit media-reference fields, not literal text or arbitrary strings.
func wecomOfficeMediaRefs(fields map[string]json.RawMessage) []string {
	var refs []string
	var walk func(any, int)
	walk = func(v any, depth int) {
		if depth > 30 {
			return
		}
		switch x := v.(type) {
		case map[string]any:
			for k, v := range x {
				if strings.EqualFold(k, "media_id") || strings.EqualFold(k, "file_content_media") {
					if id, ok := v.(string); ok && id != "" {
						refs = append(refs, "media:"+id)
					}
				}
				walk(v, depth+1)
			}
		case []any:
			for _, v := range x {
				walk(v, depth+1)
			}
		}
	}
	for k, v := range fields {
		var x any
		if json.Unmarshal(v, &x) == nil {
			walk(map[string]any{k: x}, 0)
		}
	}
	return refs
}

func canonicalizeWecomPayload(body []byte) ([]byte, map[string]json.RawMessage, bool) {
	var outer map[string]json.RawMessage
	if json.Unmarshal(body, &outer) != nil {
		return body, nil, false
	}
	var inner string
	if json.Unmarshal(outer["payload"], &inner) != nil {
		return body, nil, false
	}
	var parsed map[string]any
	decoder := json.NewDecoder(strings.NewReader(inner))
	decoder.UseNumber()
	if decoder.Decode(&parsed) != nil {
		return body, nil, false
	}
	encoded, err := json.Marshal(parsed)
	if err != nil {
		return body, nil, false
	}
	var fields map[string]json.RawMessage
	if json.Unmarshal(encoded, &fields) != nil {
		return body, nil, false
	}
	outer["payload"], err = json.Marshal(string(encoded))
	if err != nil {
		return body, nil, false
	}
	normalized, err := json.Marshal(outer)
	return normalized, fields, err == nil
}

func feishuPageMatchesChats(raw []byte, chats []string) bool {
	var page struct {
		Data struct {
			Items []struct {
				ChatID string `json:"chat_id"`
			} `json:"items"`
		} `json:"data"`
	}
	if json.Unmarshal(raw, &page) != nil {
		return true
	}
	for _, v := range page.Data.Items {
		if v.ChatID == "" {
			continue
		}
		matched := false
		for _, chat := range chats {
			if v.ChatID == chat {
				matched = true
				break
			}
		}
		if !matched {
			return false
		}
	}
	return true
}

// Unlike ordinary previously-proven IDs, an initial quote lookup requires
// exact provider response identity, including an explicit chat_id.
func feishuQuotedMessagesMatch(raw []byte, required map[string]string, requested map[string]bool) bool {
	if len(required) == 0 {
		return true
	}
	var page struct {
		Code *int `json:"code"`
		Data struct {
			Items []struct {
				ID     string `json:"message_id"`
				ChatID string `json:"chat_id"`
			} `json:"items"`
		} `json:"data"`
	}
	if json.Unmarshal(raw, &page) != nil || page.Code == nil {
		return false
	}
	if *page.Code != 0 {
		return len(page.Data.Items) == 0
	}
	seen := map[string]bool{}
	for _, item := range page.Data.Items {
		if !requested[item.ID] || seen[item.ID] {
			return false
		}
		seen[item.ID] = true
		if chat, ok := required[item.ID]; ok && (item.ChatID == "" || item.ChatID != chat) {
			return false
		}
	}
	for id := range required {
		if !seen[id] {
			return false
		}
	}
	return true
}

// Exclude quote-only messages (and their thread IDs) from ordinary history
// evidence even when an mget returns a mixture from the same chat.
func feishuHistoryWithoutQuotes(raw []byte, quotes map[string]string) []byte {
	if len(quotes) == 0 {
		return raw
	}
	var page struct {
		Code *int `json:"code"`
		Data struct {
			Items []json.RawMessage `json:"items"`
		} `json:"data"`
	}
	if json.Unmarshal(raw, &page) != nil || page.Code == nil {
		return nil
	}
	kept := make([]json.RawMessage, 0, len(page.Data.Items))
	for _, item := range page.Data.Items {
		var m struct {
			ID string `json:"message_id"`
		}
		if json.Unmarshal(item, &m) != nil {
			return nil
		}
		if _, quoted := quotes[m.ID]; !quoted {
			kept = append(kept, item)
		}
	}
	page.Data.Items = kept
	out, err := json.Marshal(page)
	if err != nil {
		return nil
	}
	return out
}
