package channel

import (
	"encoding/json"
	"testing"

	larkevent "github.com/larksuite/oapi-sdk-go/v3/event"
	larkim "github.com/larksuite/oapi-sdk-go/v3/service/im/v1"
)

func TestEmployeeScopedGroupAndThreadRouting(t *testing.T) {
	for _, tc := range []struct {
		name, chat, thread, text, mention, senderType string
		a, b                                          bool
	}{
		{"ordinary group", "group", "", "hello", "", "user", false, false},
		{"mention A", "group", "", "hello", "bot-a", "user", true, false},
		{"mention B in topic", "group", "topic", "hello", "bot-b", "user", false, true},
		{"keyword A in topic", "group", "topic", "alpha", "", "user", true, false},
		{"keyword B", "group", "", "beta", "", "user", false, true},
		{"textual mention is not identity", "group", "topic", "@bot-b", "", "user", false, false},
		{"direct", "p2p", "", "hello", "", "user", true, true},
		{"direct topic", "p2p", "topic", "hello", "", "user", true, true},
		{"bot reminder not an inbound trigger", "group", "", "reminder", "", "app", false, false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			for i, binding := range []Binding{
				{ID: "a", BotOpenID: "bot-a", Trigger: Trigger{Mention: true, Keywords: []string{"alpha"}}},
				{ID: "b", BotOpenID: "bot-b", Trigger: Trigger{Mention: true, Keywords: []string{"beta"}}},
			} {
				binding.TenantID = "tenant"
				binding.Credentials.AppID = "app-" + binding.ID
				f, err := Compile(binding.Trigger)
				if err != nil {
					t.Fatal(err)
				}
				content, err := json.Marshal(map[string]string{"text": tc.text})
				if err != nil {
					t.Fatal(err)
				}
				event := &larkim.P2MessageReceiveV1{
					EventV2Base: &larkevent.EventV2Base{Header: &larkevent.EventHeader{EventID: "event", AppID: binding.Credentials.AppID, TenantKey: "tenant"}},
					Event: &larkim.P2MessageReceiveV1Data{
						Sender:  &larkim.EventSender{SenderId: &larkim.UserId{OpenId: ptr("sender")}, SenderType: ptr(tc.senderType)},
						Message: &larkim.EventMessage{MessageId: ptr("message"), ParentId: ptr("trusted-parent"), ChatId: ptr("chat"), ChatType: ptr(tc.chat), ThreadId: ptr(tc.thread), MessageType: ptr("text"), Content: ptr(string(content))},
					},
				}
				if tc.mention != "" {
					event.Event.Message.Mentions = []*larkim.MentionEvent{{Id: &larkim.UserId{OpenId: ptr(tc.mention)}}}
				}
				got, matched, err := normalize(binding, f, event)
				want := tc.a
				if i == 1 {
					want = tc.b
				}
				if err != nil || matched != want {
					t.Fatalf("employee %s: matched=%v want=%v err=%v", binding.ID, matched, want, err)
				}
				wantQuote := ""
				if tc.chat == "p2p" && tc.thread == "" {
					wantQuote = "trusted-parent"
				}
				if got.ReplyMessageID != wantQuote {
					t.Fatalf("quote escaped the main private conversation: %+v", got)
				}
				if got.ThreadID != tc.thread || got.BindingID != binding.ID {
					t.Fatalf("lost routing identity: %+v", got)
				}
			}
		})
	}
}

func TestSuperAgentChannelBindingRoutingAndCompatibility(t *testing.T) {
	superAgentID := "11111111-1111-4111-8111-111111111111"
	legacyAgentID := "22222222-2222-4222-8222-222222222222"
	superBinding := Binding{
		ID: "binding-super", WorkspaceID: "ws-1", AgentID: superAgentID,
		Provider: "feishu", Generation: 1, RulesVersion: 1, Revision: 1, Enabled: true,
		AppID: "cli_super", TenantID: "tenant-1", BotOpenID: "bot-super",
		Credentials: Credentials{AppID: "cli_super", AppSecret: "secret-super"},
		Trigger:     Trigger{Mention: true},
	}
	legacyBinding := Binding{
		ID: "binding-legacy", WorkspaceID: "ws-1", AgentID: legacyAgentID,
		Provider: "wecom", Generation: 1, RulesVersion: 1, Revision: 1, Enabled: true,
		AppID: "wecom_legacy", TenantID: "wecom_legacy", BotOpenID: "wecom_legacy",
		Credentials: Credentials{AppID: "wecom_legacy", AppSecret: "secret-legacy"},
		Trigger:     Trigger{Mention: true},
	}
	snap, err := filterValidBindings(Snapshot{Revision: 1, Items: []Binding{superBinding, legacyBinding}}, nil)
	if err != nil || len(snap.Items) != 2 {
		t.Fatalf("super-agent and legacy bindings must coexist cleanly: len=%d err=%v", len(snap.Items), err)
	}
	rebound := superBinding
	rebound.AgentID = "33333333-3333-4333-8333-333333333333"
	if bindingNeedsReconnect(superBinding, rebound) {
		t.Fatal("agent target update alone must not force transport reconnect")
	}
	rotated := superBinding
	rotated.Generation = 2
	if !bindingNeedsReconnect(superBinding, rotated) {
		t.Fatal("generation bump must still trigger transport reconnect")
	}
	f, err := Compile(superBinding.Trigger)
	if err != nil {
		t.Fatal(err)
	}
	content, err := json.Marshal(map[string]string{"text": "帮我在客服项目建一个退款核查任务"})
	if err != nil {
		t.Fatal(err)
	}
	event := &larkim.P2MessageReceiveV1{
		EventV2Base: &larkevent.EventV2Base{Header: &larkevent.EventHeader{EventID: "evt-sa-1", AppID: superBinding.Credentials.AppID, TenantKey: superBinding.TenantID}},
		Event: &larkim.P2MessageReceiveV1Data{
			Sender:  &larkim.EventSender{SenderId: &larkim.UserId{OpenId: ptr("user-1")}, SenderType: ptr("user")},
			Message: &larkim.EventMessage{MessageId: ptr("msg-sa-1"), ChatId: ptr("chat-sa-1"), ChatType: ptr("p2p"), MessageType: ptr("text"), Content: ptr(string(content))},
		},
	}
	got, matched, err := normalize(superBinding, f, event)
	if err != nil || !matched || got.BindingID != superBinding.ID || got.SenderID != "user-1" {
		t.Fatalf("super agent inbound normalization failed: matched=%v err=%v got=%+v", matched, err, got)
	}
}
