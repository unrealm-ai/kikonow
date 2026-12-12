package integration

import (
	"context"
	"encoding/json"

	"github.com/unrealm-ai/kikoteam/backend/internal/platform/service"
)

func (p *MCPProber) probeBusinessTools(ctx context.Context, a service.ChannelBusinessAdapter, plugin service.Plugin, secret string) ([]service.MCPTool, error) {
	switch a.Provider {
	case "feishu":
		client := p.client()
		defer client.CloseIdleConnections()
		if _, err := tenantToken(ctx, client, secret); err != nil {
			return nil, err
		}
	case "wecom":
		return p.probeWecomBusiness(ctx, plugin, secret)
	case "dingtalk":
		if err := p.probeDingTalkBusiness(ctx, plugin, secret); err != nil {
			return nil, err
		}
	default:
		return nil, mcpProtocolError()
	}
	return plugin.ChannelBusinessTools, nil
}

func (p *MCPProber) callBusinessTool(ctx context.Context, a service.ChannelBusinessAdapter, plugin service.RuntimePlugin, name string, args json.RawMessage) (json.RawMessage, error) {
	switch a.Provider {
	case "feishu":
		if _, ok := feishuEditRoutes[name]; ok {
			return p.callFeishuEdit(ctx, plugin, name, args)
		}
		return p.callFeishuBusiness(ctx, plugin, name, args)
	case "wecom":
		return p.callWecomBusiness(ctx, plugin, name, args)
	case "dingtalk":
		return p.callDingTalkBusiness(ctx, plugin, name, args)
	default:
		return nil, mcpProtocolError()
	}
}
