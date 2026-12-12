package integration

import (
	"context"
	"encoding/json"

	"github.com/unrealm-ai/kikoteam/backend/internal/platform/service"
)

func (p *MCPProber) probeBusinessCredential(ctx context.Context, a service.ChannelBusinessAdapter, plugin service.Plugin, secret string) error {
	switch a.Provider {
	case "feishu":
		client := p.client()
		defer client.CloseIdleConnections()
		_, err := tenantToken(ctx, client, secret)
		return err
	case "wecom":
		return p.probeWecomBusiness(ctx, plugin, secret)
	case "dingtalk":
		return p.probeDingTalkBusiness(ctx, plugin, secret)
	default:
		return mcpProtocolError()
	}
}

func (p *MCPProber) callBusinessTool(ctx context.Context, a service.ChannelBusinessAdapter, plugin service.RuntimePlugin, name string, args json.RawMessage) (json.RawMessage, error) {
	switch a.Provider {
	case "feishu":
		return p.callFeishuBusiness(ctx, plugin, name, args)
	case "wecom":
		return p.callWecomBusiness(ctx, plugin, name, args)
	case "dingtalk":
		return p.callDingTalkBusiness(ctx, plugin, name, args)
	default:
		return nil, mcpProtocolError()
	}
}
