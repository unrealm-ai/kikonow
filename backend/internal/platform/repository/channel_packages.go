package repository

import (
	"context"
	"errors"

	"github.com/unrealm-ai/kikoteam/backend/internal/platform/service"
)

func (t *channelTx) retireChannelBusinessPackage(ctx context.Context, binding service.ChannelBinding, oldEpoch int64) error {
	writer := &packageTx{model: &modelTx{tx: t.tx, workspace: t.workspace}}
	id := service.ChannelPackageID(binding.WorkspaceID, binding.AgentID, binding.Provider, oldEpoch)
	p, err := writer.Get(ctx, binding.AgentID, id)
	if errors.Is(err, service.ErrWorkspaceMissing) {
		return nil
	}
	if err != nil {
		return err
	}
	if p.ChannelBindingID != binding.ID || p.ChannelIdentityEpoch != oldEpoch || p.ChannelRetired {
		return nil
	}
	p.Enabled = false
	p.ChannelRetired = true
	p.Version++
	return writer.Save(ctx, p, false)
}
