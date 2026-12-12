package service

import "context"

type ChannelPackageResult struct {
	ID      string `json:"id"`
	Name    string `json:"name"`
	Created bool   `json:"created"`
	Empty   bool   `json:"empty"`
}

func NewChannelBusinessPackage(b ChannelBinding) CapabilityPackage {
	p := NewDefaultEmployeePackage(b.AgentID)
	p.ID = ChannelPackageID(b.WorkspaceID, b.AgentID, b.Provider, b.IdentityEpoch)
	p.ChannelProvider = b.Provider
	p.ChannelBindingID = b.ID
	p.ChannelIdentityEpoch = b.IdentityEpoch
	p.Description = "使用当前渠道机器人授权的业务插件。"
	switch b.Provider {
	case "feishu":
		p.Name = "飞书能力包"
	case "dingtalk":
		p.Name = "钉钉能力包"
	case "wecom":
		p.Name = "企业微信能力包"
	}
	p.WorkScope = &WorkScope{Mode: "allowlist", EmployeeIDs: []string{}}
	return p
}

// ChannelPackageCreationEnabled gates both automatic creation and the manual
// creation API. Existing packages remain versioned and editable.
func ChannelPackageCreationEnabled(provider string) bool {
	return provider == "feishu"
}

type channelPackageTx interface {
	EnsureChannelBusinessPackage(context.Context, ChannelBinding) (ChannelPackageResult, error)
}

func (s *ChannelService) EnsureBusinessPackage(ctx context.Context, w, actor, employee, provider string) (ChannelPackageResult, error) {
	var out ChannelPackageResult
	if !ValidChannelProvider(provider) || !agentUUID(w) || !agentUUID(employee) {
		return out, Fail("invalid_channel", 400, "渠道或员工标识无效")
	}
	err := s.Store.WithWorkspace(ctx, w, func(tx ChannelTx) error {
		if err := AuthorizeEmployee(ctx, tx, actor, employee); err != nil {
			return err
		}
		if !ChannelPackageCreationEnabled(provider) {
			return Fail("channel_package_unavailable", 409, "此渠道不再新建能力包，已授权的机器人业务工具随渠道连接提供")
		}
		b, err := getChannelProvider(ctx, tx, employee, provider)
		if err != nil {
			return err
		}
		writer, ok := tx.(channelPackageTx)
		if !ok {
			return Fail("channel_package_unavailable", 503, "暂时无法创建渠道能力包")
		}
		out, err = writer.EnsureChannelBusinessPackage(ctx, b)
		return err
	})
	return out, err
}
