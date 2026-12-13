package service

import "context"

// FeishuCLIBinding identifies just the bot linked to the employee. The secret
// is only returned on a live credential request inside Backend, never in a grant.
type FeishuCLIBinding struct {
	ID, AppID         string
	Generation, Epoch int64
}

func (s *ChannelService) FeishuCLIBinding(ctx context.Context, workspace, employee string, pin *FeishuCLIBinding) (FeishuCLIBinding, string, error) {
	var out FeishuCLIBinding
	var secret string
	if s == nil || s.Store == nil {
		return out, "", ErrWorkspaceMissing
	}
	read := s.Store.WithWorkspace
	if store, ok := s.Store.(interface {
		WithBindingRead(context.Context, string, func(ChannelTx) error) error
	}); ok {
		read = store.WithBindingRead
	}
	err := read(ctx, workspace, func(t ChannelTx) error {
		b, err := getChannelProvider(ctx, t, employee, "feishu")
		if err != nil {
			return err
		}
		if !b.Enabled || b.AppID == "" || b.TenantID == "" || b.BotID == "" || b.Generation < 1 || b.IdentityEpoch < 1 {
			return ErrWorkspaceMissing
		}
		out = FeishuCLIBinding{ID: b.ID, AppID: b.AppID, Generation: b.Generation, Epoch: b.IdentityEpoch}
		if pin == nil {
			return nil
		}
		if out != *pin {
			return Fail("channel_plugin_revoked", 403, "飞书机器人已停用、换绑或更新凭证")
		}
		secret, err = s.open(b)
		return err
	})
	return out, secret, err
}
