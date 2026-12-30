package channel

import (
	"context"
	"encoding/json"
	"errors"
	"github.com/unrealm-ai/kikonow/event-hub/internal/channelhistory"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"
)

func writeWecomCLI(t *testing.T, w http.ResponseWriter, value any) {
	t.Helper()
	raw, err := json.Marshal(value)
	if err != nil {
		t.Fatal(err)
	}
	wrapped, err := json.Marshal(map[string]string{"result": string(raw)})
	if err != nil {
		t.Fatal(err)
	}
	if err = json.NewEncoder(w).Encode(map[string]any{"errcode": 0, "results_json": string(wrapped)}); err != nil {
		t.Error(err)
	}
}
func TestWecomRecentHistoryUsesAdmittedTimeBoundaryNotMentionText(t *testing.T) {
	for _, mode := range []string{"valid", "suffix", "multiple_mentions", "plain", "missing_trigger", "foreign_discovery", "revoked", "same_text_records", "file", "mixed", "future"} {
		t.Run(mode, func(t *testing.T) {
			now := time.UnixMilli(1700000000500)
			trigger := now.UnixMilli()
			previous := trigger - 30000
			j := channelhistory.Job{ID: "job", BindingID: "binding", Generation: 1, Revision: 1, TenantID: "bot", ChatID: "group", Mode: "wecom_recent", TriggerID: "trusted-callback", TriggerText: "@助手 总结一下", TriggerTimeMS: trigger, PreviousTriggerID: "previous-callback", PreviousTriggerTimeMS: previous, Limit: 100}
			switch mode {
			case "suffix":
				j.TriggerText = "先总结@sre "
			case "multiple_mentions":
				j.TriggerText = "@某人 总结@sre @他人 "
			case "plain":
				j.TriggerText = "平台已授权本次回调"
			}
			b := Binding{ID: "binding", Provider: "wecom", Enabled: true, TenantID: "bot", Credentials: Credentials{AppID: "bot", AppSecret: "secret"}}
			requests, pages := 0, 0
			server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				requests++
				switch r.URL.Path {
				case "/cgi-bin/aibot/cli/get_cli_config":
					if err := json.NewEncoder(w).Encode(map[string]any{"errcode": 0, "token": "synthetic"}); err != nil {
						t.Error(err)
					}
				case "/cli/service/discovery":
					base := wecomAPIOrigin + "/cli"
					if mode == "foreign_discovery" {
						base = "https://attacker.invalid/cli"
					}
					writeWecomCLI(t, w, map[string]any{"base_url": base, "resources": map[string]any{"messages": map[string]any{"methods": map[string]any{"list": map[string]string{"http_method": "POST", "path": "/chat/messages/list"}}}}})
				case "/cli/chat/messages/list":
					pages++
					var envelope struct {
						Payload string `json:"payload"`
					}
					if err := json.NewDecoder(r.Body).Decode(&envelope); err != nil {
						t.Error(err)
					}
					var request map[string]any
					if err := json.Unmarshal([]byte(envelope.Payload), &request); err != nil {
						t.Error(err)
					}
					if request["chat_id"] != "group" || request["begin_time"] != wecomHistoryTime(previous/1000*1000+1000) || request["end_time"] != wecomHistoryTime(trigger/1000*1000) {
						t.Error("incorrect exact interval", request)
					}
					record := func(text string, offset int64) map[string]any {
						return map[string]any{"userid": "history-only-id", "user_name": "历史成员", "send_time": wecomHistoryTime(trigger + offset), "msg_type": "text", "text": map[string]string{"content": text}}
					}
					rows := []map[string]any{record("第一句", -20000), record("第二句", -10000), record("平台回调的同秒消息", 0)}
					switch mode {
					case "missing_trigger":
						rows = rows[:2]
					case "same_text_records":
						rows[1] = record("第一句", -10000)
					case "file":
						rows[1]["msg_type"] = "file"
						rows[1]["file"] = map[string]string{"file_name": "经营报告.pdf", "media_id": "secret-temporary-media"}
					case "mixed":
						rows[1]["msg_type"] = "mixed"
						rows[1]["mixed"] = map[string]any{"items": []map[string]any{{"msg_type": "text", "text": map[string]string{"content": "图文说明"}}, {"msg_type": "image", "image": map[string]string{"media_id": "secret-temporary-media"}}}}
					case "future":
						rows = append(rows, record("不应进入历史", 1000))
					}
					writeWecomCLI(t, w, map[string]any{"messages": rows, "has_more": false})
				default:
					t.Error("unexpected request", r.URL.Path)
					w.WriteHeader(404)
				}
			}))
			defer server.Close()
			gate := func(context.Context, channelhistory.Job) error {
				if mode == "revoked" && pages > 0 {
					return errors.New("revoked")
				}
				return nil
			}
			out, err := fetchWecomHistoryWithHTTP(context.Background(), b, j, gate, server.Client(), server.URL, now)
			fail := mode == "foreign_discovery" || mode == "revoked" || mode == "future"
			if (err != nil) != fail {
				t.Fatal(out, err)
			}
			if fail {
				return
			}
			if len(out.Messages) != 2 || out.Digest == "" || requests != 3 {
				t.Fatal(out, requests)
			}
			for _, m := range out.Messages {
				if m.ID != "" || m.RecordKey == "" || m.SenderType != "unknown" || m.SenderIDType != "" {
					t.Fatal("history identity fabricated", m)
				}
				if strings.Contains(m.Text, "secret-temporary-media") {
					t.Fatal("media identifier exposed")
				}
			}
			if mode == "same_text_records" && out.Messages[0].Text != out.Messages[1].Text {
				t.Fatal("distinct text records lost")
			}
			if mode == "file" && !strings.Contains(out.Messages[1].Text, "经营报告.pdf") {
				t.Fatal("file name lost", out)
			}
			if mode == "mixed" && (!strings.Contains(out.Messages[1].Text, "图文说明") || !strings.Contains(out.Messages[1].Text, "未读取附件")) {
				t.Fatal("mixed content lost", out)
			}
		})
	}
}

func TestWecomHistoryBoundarySecondsAndLimit(t *testing.T) {
	j := channelhistory.Job{TriggerTimeMS: 100500, PreviousTriggerID: "previous", PreviousTriggerTimeMS: 90050, Limit: 2}
	rows := []channelhistory.Message{{Text: "future", TimeMS: 101000}, {Text: "current same second", TimeMS: 100000}, {Text: "latest", TimeMS: 99000}, {Text: "earlier", TimeMS: 98000}, {Text: "older", TimeMS: 97000}, {Text: "previous same second", TimeMS: 90000}, {Text: "before previous", TimeMS: 89000}}
	out, done, err := selectWecomRecent(rows, j, true)
	if err != nil || !done || len(out) != 2 || out[0].Text != "earlier" || out[1].Text != "latest" {
		t.Fatal(out, done, err)
	}
	j.Limit = 100
	out, done, err = selectWecomRecent(rows, j, true)
	if err != nil || !done || len(out) != 3 || out[0].Text != "older" {
		t.Fatal(out, done, err)
	}
	if _, done, err = selectWecomRecent(rows, j, false); done || err != nil {
		t.Fatal("incomplete page acknowledged")
	}
	j.PreviousTriggerTimeMS = 100000
	out, done, err = selectWecomRecent(rows, j, true)
	if err != nil || !done || len(out) != 0 {
		t.Fatal("same second interval leaked", out, err)
	}
	raw := "2026-01-02 03:04:05"
	ms, err := parseWecomHistoryTime(raw)
	if err != nil || wecomHistoryTime(ms) != raw || time.UnixMilli(ms).UTC().Hour() != 19 {
		t.Fatal(ms, err)
	}
}

func TestWecomRecentGroupsProviderCapability(t *testing.T) {
	now := time.UnixMilli(1700000000000)
	b := Binding{Provider: "wecom", Enabled: true, TenantID: "bot", Credentials: Credentials{AppID: "bot", AppSecret: "secret"}}
	calls := 0
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/cgi-bin/aibot/cli/get_cli_config":
			if err := json.NewEncoder(w).Encode(map[string]any{"errcode": 0, "token": "synthetic"}); err != nil {
				t.Error(err)
			}
		case "/cli/service/discovery":
			writeWecomCLI(t, w, map[string]any{"resources": map[string]any{"groups": map[string]any{"methods": map[string]any{"list": map[string]string{"http_method": "POST", "path": "/chat/groups/list"}}}}})
		case "/cli/chat/groups/list":
			writeWecomCLI(t, w, map[string]any{"chats": []map[string]string{{"chat_id": "group", "chat_name": "最近群"}}, "has_more": true, "next_cursor": "next"})
		default:
			t.Error(r.URL.Path)
		}
	}))
	defer server.Close()
	out, err := listWecomRecentGroups(context.Background(), b, nil, func(context.Context) error { calls++; return nil }, server.Client(), server.URL, now)
	if err != nil || len(out.Items) != 1 || out.Items[0].ID != "group" || out.Next == nil || out.Next.Cursor != "next" || calls != 1 {
		t.Fatal(out, err, calls)
	}
	if _, err = listWecomRecentGroups(context.Background(), b, nil, nil, server.Client(), server.URL, now); err == nil {
		t.Fatal("missing authorization accepted")
	}
}

func TestWecomHistoryInitialLimitAndSameSecondNeedsNoProvider(t *testing.T) {
	now := time.UnixMilli(1700000000500)
	j := channelhistory.Job{ID: "job", BindingID: "binding", Generation: 1, Revision: 1, TenantID: "bot", ChatID: "group", Mode: "wecom_recent", TriggerID: "callback", TriggerTimeMS: now.UnixMilli(), Limit: 2}
	b := Binding{Provider: "wecom", Enabled: true, TenantID: "bot", Credentials: Credentials{AppID: "bot", AppSecret: "secret"}}
	rows := []channelhistory.Message{{Text: "current", TimeMS: j.TriggerTimeMS / 1000 * 1000}, {Text: "new", TimeMS: now.UnixMilli()/1000*1000 - 1000}, {Text: "old", TimeMS: now.UnixMilli()/1000*1000 - 2000}, {Text: "older", TimeMS: now.UnixMilli()/1000*1000 - 3000}}
	out, done, err := selectWecomRecent(rows, j, false)
	if err != nil || !done || len(out) != 2 || out[0].Text != "old" || out[1].Text != "new" {
		t.Fatal(out, done, err)
	}
	j.PreviousTriggerID = "prior"
	j.PreviousTriggerTimeMS = j.TriggerTimeMS - 200
	calls := 0
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		calls++
		t.Error("same-second interval must not call provider")
	}))
	defer server.Close()
	snap, err := fetchWecomHistoryWithHTTP(context.Background(), b, j, func(context.Context, channelhistory.Job) error { return nil }, server.Client(), server.URL, now)
	if err != nil || len(snap.Messages) != 0 || snap.Digest == "" || calls != 0 {
		t.Fatal(snap, err, calls)
	}
}

// A provider record can predate callback receipt by several seconds. With no
// provider ID/send-time anchor this is an unavoidable receive-time interval,
// not a promise of exact send-order reconstruction.
func TestWecomDelayedCallbackUsesReceiveTimeWithoutInventingAnchor(t *testing.T) {
	j := channelhistory.Job{TriggerTimeMS: 100500, TriggerText: "发送时的正文", Limit: 10}
	rows := []channelhistory.Message{{Text: "回调同秒", TimeMS: 100000}, {Text: "发送后接收前", TimeMS: 99000}, {Text: "发送时的正文", TimeMS: 98000}}
	got, done, err := selectWecomRecent(rows, j, true)
	if err != nil || !done || len(got) != 2 || got[0].Text != j.TriggerText || got[1].Text != "发送后接收前" {
		t.Fatal("receive-time limitation changed", got, err)
	}
}
