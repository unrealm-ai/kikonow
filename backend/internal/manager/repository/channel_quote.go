package repository

import (
	"fmt"
	"strings"

	"github.com/unrealm-ai/kikonow/backend/internal/manager/service"
)

// A quote identifies presentation within the admitted event, not a new actor,
// audience, confirmation request or independent provider credential.
func validateChannelQuote(v service.ChannelInbound, provider string) (*service.ChannelQuote, error) {
	if v.Quote == nil {
		return nil, nil
	}
	q := *v.Quote
	invalid := func() (*service.ChannelQuote, error) {
		return nil, service.Fail("invalid_argument", 400, "渠道引用元数据无效")
	}
	if v.ControlEligible || len(q.MessageID) > 256 || strings.ContainsAny(q.MessageID, "\x00\r\n\t ") || strings.Contains(q.MessageID, "://") || q.MessageID == v.ProviderMessageID || len(q.MessageType) > 64 || strings.ContainsAny(q.MessageType, "\x00\r\n") || strings.ContainsRune(q.Text, 0) || len(q.Text)+len(v.Text) > 65536 || len(q.Attachments) > 32 {
		return invalid()
	}
	switch provider {
	case "feishu":
		// A Feishu parent_id callback proves only a reference, not its content
		// or attachment ownership. The authorized CLI resolves it separately.
		if q.MessageID == "" || q.MessageType != "" || q.Text != "" || len(q.Attachments) != 0 || v.ReplyMessageID != "" && v.ReplyMessageID != q.MessageID {
			return invalid()
		}
	case "wecom":
		if q.MessageType == "" || v.QuotedText != "" && v.QuotedText != q.Text {
			return invalid()
		}
	default:
		return invalid()
	}
	seen := map[int]bool{}
	for _, a := range q.Attachments {
		if (a.Kind != "image" && a.Kind != "file") || len(a.Name) > 240 || strings.ContainsAny(a.Name, "/\\\r\n\x00") || a.Name == "." || a.Name == ".." {
			return invalid()
		}
		if a.Ordinal != nil {
			i := *a.Ordinal
			if i < 0 || i >= len(v.Media) || seen[i] || v.Media[i].Kind != a.Kind || v.Media[i].Name != a.Name {
				return invalid()
			}
			seen[i] = true
		}
	}
	q.Text = strings.TrimSpace(redactTaskDetailBearer(q.Text))
	return &q, nil
}

func channelQuoteText(q *service.ChannelQuote, inbox string) string {
	if q == nil {
		return ""
	}
	var lines []string
	if q.MessageID != "" {
		lines = append(lines, "原消息 ID："+q.MessageID)
	}
	if q.MessageType != "" {
		lines = append(lines, "消息类型："+channelLabel(q.MessageType))
	}
	if q.Text != "" {
		lines = append(lines, "引用正文：\n"+redactTaskDetailBearer(q.Text))
	}
	for n, a := range q.Attachments {
		name := a.Name
		if name == "" {
			if a.Kind == "image" {
				name = "图片"
			} else {
				name = "文件"
			}
		}
		label := fmt.Sprintf("引用附件 %d：%q", n+1, name)
		if a.Ordinal != nil {
			label += fmt.Sprintf("（本轮附件引用 ID：%s:%d）", inbox, *a.Ordinal)
		} else {
			label += "（未提供可用下载信息）"
		}
		lines = append(lines, label)
	}
	if q.Text == "" && len(q.Attachments) == 0 {
		lines = append(lines, "原消息正文未随回调提供；若有已授权的原消息 ID，可按需查询。")
	}
	return strings.Join(lines, "\n")
}
