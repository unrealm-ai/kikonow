package repository

import (
	"github.com/unrealm-ai/kikonow/backend/internal/manager/service"
	"strings"
	"testing"
)

func TestChannelQuoteMetadataNeverControlsOrExposesLocator(t *testing.T) {
	ordinal := 0
	v := service.ChannelInbound{ProviderMessageID: "current", Media: []service.MediaReference{{Kind: "file", Name: "报告.pdf", Locator: "secret-opaque-ciphertext"}}, Quote: &service.ChannelQuote{MessageType: "file", MessageID: "actual-quote-id", Attachments: []service.QuoteAttachment{{Kind: "file", Name: "报告.pdf", Ordinal: &ordinal}}}}
	q, err := validateChannelQuote(v, "wecom")
	if err != nil {
		t.Fatal(err)
	}
	text := channelQuoteText(q, "wecom", "inbox")
	if text != "引用附件 1：\"报告.pdf\"（本轮附件引用 ID：inbox:0）" || strings.Contains(text, "secret-opaque-ciphertext") {
		t.Fatal(text)
	}
	v.ControlEligible = true
	if _, err = validateChannelQuote(v, "wecom"); err == nil {
		t.Fatal("quote became control evidence")
	}
	v.ControlEligible = false
	wrong := 3
	q.Attachments[0].Ordinal = &wrong
	if _, err = validateChannelQuote(v, "wecom"); err == nil {
		t.Fatal("invented attachment ordinal accepted")
	}
	v = service.ChannelInbound{ProviderMessageID: "current", Quote: &service.ChannelQuote{MessageID: "om_parent"}}
	if q, err = validateChannelQuote(v, "feishu"); err != nil || q == nil || channelQuoteText(q, "feishu", "inbox") != "引用消息 ID：om_parent" {
		t.Fatal(q, err)
	}
	v.Quote.Text = "fabricated provider content"
	if _, err = validateChannelQuote(v, "feishu"); err == nil {
		t.Fatal("Feishu parent metadata fabricated body")
	}
}

func TestChannelQuoteTextOnlyPresentFields(t *testing.T) {
	ordinal := 0
	for _, test := range []struct {
		name, provider string
		quote          *service.ChannelQuote
		want           string
	}{
		{"feishu ID only", "feishu", &service.ChannelQuote{MessageID: "om_parent"}, "引用消息 ID：om_parent"},
		{"wecom text", "wecom", &service.ChannelQuote{MessageID: "actual-id", MessageType: "text", Text: "原文"}, "引用正文：\n原文"},
		{"wecom mixed", "wecom", &service.ChannelQuote{MessageType: "mixed", Text: "[引用附件 1]\n原文", Attachments: []service.QuoteAttachment{{Kind: "image", Ordinal: &ordinal}}}, "引用正文：\n[引用附件 1]\n原文\n引用附件 1：\"图片\"（本轮附件引用 ID：inbox:0）"},
		{"wecom missing locator", "wecom", &service.ChannelQuote{MessageType: "file", Attachments: []service.QuoteAttachment{{Kind: "file", Name: "报告.pdf"}}}, "引用附件 1：\"报告.pdf\""},
		{"wecom no displayed content", "wecom", &service.ChannelQuote{MessageType: "text", MessageID: "actual-id"}, ""},
		{"nil quote", "feishu", nil, ""},
	} {
		t.Run(test.name, func(t *testing.T) {
			if got := channelQuoteText(test.quote, test.provider, "inbox"); got != test.want {
				t.Fatalf("got %q, want %q", got, test.want)
			}
		})
	}
}
