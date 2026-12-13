package service

import (
	"context"
	"encoding/json"
)

// WecomCLIBotCredential opens only the robot credential pinned at execution
// admission. This value stays in Backend and is used solely to mint a token.
func (s *ChannelService) WecomCLIBotCredential(ctx context.Context, workspace, employee string, pin RuntimeAccountPin) (string, error) {
	if s == nil || s.Store == nil || pin.Source != ChannelPluginSource {
		return "", ErrWorkspaceMissing
	}
	var credential string
	read := s.Store.WithWorkspace
	if store, ok := s.Store.(interface {
		WithBindingRead(context.Context, string, func(ChannelTx) error) error
	}); ok {
		read = store.WithBindingRead
	}
	err := read(ctx, workspace, func(t ChannelTx) error {
		b, err := getChannelProvider(ctx, t, employee, "wecom")
		if err != nil {
			return err
		}
		if !b.Enabled || b.ID != pin.ChannelBindingID || b.Generation != pin.Version ||
			b.IdentityEpoch != pin.SourceRevision || b.TenantID == "" || b.BotID == "" ||
			b.IdentityVerifiedGeneration != b.Generation {
			return Fail("channel_plugin_revoked", 403, "企业微信绑定已停用或变更")
		}
		secret, err := s.open(b)
		if err != nil {
			return err
		}
		raw, err := json.Marshal(map[string]string{"app_id": b.AppID, "app_secret": secret})
		credential = string(raw)
		return err
	})
	return credential, err
}
