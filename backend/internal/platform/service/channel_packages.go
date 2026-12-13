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

// EnsureBusinessPackage remains as a compatibility endpoint for old clients
// that still try to create a package. It never mutates channel or package data.
func (s *ChannelService) EnsureBusinessPackage(ctx context.Context, w, actor, employee, provider string) (ChannelPackageResult, error) {
	if !ValidChannelProvider(provider) || !agentUUID(w) || !agentUUID(employee) {
		return ChannelPackageResult{}, Fail("invalid_channel", 400, "渠道或员工标识无效")
	}
	err := s.Store.WithWorkspace(ctx, w, func(tx ChannelTx) error {
		if err := AuthorizeEmployee(ctx, tx, actor, employee); err != nil {
			return err
		}
		return Fail("channel_package_unavailable", 409, "此渠道不再新建能力包，已授权的机器人业务工具随渠道连接提供")
	})
	return ChannelPackageResult{}, err
}
