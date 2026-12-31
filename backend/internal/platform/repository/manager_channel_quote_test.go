package repository

import (
	"context"
	manager "github.com/unrealm-ai/kikonow/backend/internal/manager/service"
	"strings"
	"testing"
)

func TestManagerStructuredWecomQuoteAttachmentInput(t *testing.T) {
	db, m, s, _, _, _, binding := channelManagerFixture(t)
	ctx := context.Background()
	reviewExec(t, db, `UPDATE platform_channel_bindings SET provider='wecom',app_id='bot',bot_open_id='bot',external_tenant_id='bot',history=jsonb_set(history,'{enabled}','false') WHERE id=$1`, binding)
	v := inboundFixture(binding, "quote-fixture", "callback-user")
	v.ExternalTenantID = "bot"
	v.BotID = "bot"
	v.SenderIDType = "user_id"
	v.ProviderDirected = true
	v.Text = "分析引用附件"
	v.CreatedAtMS = 200000
	v.ChatType = "group"
	v.ExternalChatID = "group"
	ordinal := 0
	v.Quote = &manager.ChannelQuote{MessageType: "file", MessageID: "actual-quote-id", Attachments: []manager.QuoteAttachment{{Kind: "file", Name: "报告.pdf", Ordinal: &ordinal}}}
	v.Media = []manager.MediaReference{{Kind: "file", Name: "报告.pdf", Locator: "opaque-encrypted-fixture"}}
	receipt, err := s.ReceiveChannel(ctx, v)
	if err != nil {
		t.Fatal(err)
	}
	if err = s.ProcessChannelInbox(ctx, m); err != nil {
		t.Fatal(err)
	}
	var text, metadata, attachments string
	if err = db.QueryRow(`SELECT i.text,n.message_metadata::text,i.attachments::text FROM manager_channel_inbox n JOIN manager_inputs i ON i.id=n.input_id WHERE n.id=$1`, receipt.ID).Scan(&text, &metadata, &attachments); err != nil {
		t.Fatal(err)
	}
	if strings.Contains(text, "actual-quote-id") || !strings.Contains(text, "[引用消息]\n引用附件 1：\"报告.pdf\"（本轮附件引用 ID："+receipt.ID+":0）") || !strings.Contains(attachments, receipt.ID+":0") || !strings.Contains(metadata, "actual-quote-id") {
		t.Fatal("quote or material missing", text, metadata, attachments)
	}
	for _, value := range []string{text, metadata, attachments} {
		if strings.Contains(value, "opaque-encrypted-fixture") {
			t.Fatal("locator exposed")
		}
	}
}

func TestManagerFeishuGroupQuoteNotConfirmationEvidence(t *testing.T) {
	db, m, s, _, _, _, binding := channelManagerFixture(t)
	ctx := context.Background()
	reviewExec(t, db, `UPDATE platform_channel_bindings SET history=jsonb_set(history,'{enabled}','false') WHERE id=$1`, binding)
	v := inboundFixture(binding, "feishu-quote-fixture", "user")
	v.ChatType = "group"
	v.ExternalChatID = "group"
	v.BotMentioned = true
	v.Text = "分析引用消息"
	v.CreatedAtMS = 200000
	v.Quote = &manager.ChannelQuote{MessageID: "om_parent"}
	receipt, err := s.ReceiveChannel(ctx, v)
	if err != nil {
		t.Fatal(err)
	}
	if err = s.ProcessChannelInbox(ctx, m); err != nil {
		t.Fatal(err)
	}
	var text, parent, control string
	err = db.QueryRow(`SELECT i.text,n.message_metadata->'quote'->>'message_id',COALESCE(n.message_metadata->>'reply_message_id','') FROM manager_channel_inbox n JOIN manager_inputs i ON i.id=n.input_id WHERE n.id=$1`, receipt.ID).Scan(&text, &parent, &control)
	if err != nil || parent != "om_parent" || control != "" || !strings.HasSuffix(text, "[引用消息]\n引用消息 ID：om_parent") {
		t.Fatal("group quote became confirmation or lost reference", text, parent, control, err)
	}
}
