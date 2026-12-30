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
	text := channelQuoteText(q, "inbox")
	if !strings.Contains(text, "actual-quote-id") || !strings.Contains(text, "报告.pdf") || !strings.Contains(text, "inbox:0") || strings.Contains(text, "secret-opaque-ciphertext") {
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
	if q, err = validateChannelQuote(v, "feishu"); err != nil || q == nil || !strings.Contains(channelQuoteText(q, "inbox"), "om_parent") {
		t.Fatal(q, err)
	}
	v.Quote.Text = "fabricated provider content"
	if _, err = validateChannelQuote(v, "feishu"); err == nil {
		t.Fatal("Feishu parent metadata fabricated body")
	}
}
