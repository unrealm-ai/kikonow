package repository

import (
	"context"
	"database/sql"
	"errors"
	"slices"

	"github.com/unrealm-ai/kikoteam/backend/internal/platform/service"
)

// The same channel config lock serializes first binding and the manual button.
func (t *channelTx) EnsureChannelBusinessPackage(ctx context.Context, b service.ChannelBinding) (service.ChannelPackageResult, error) {
	p := service.NewChannelBusinessPackage(b)
	writer := &packageTx{model: &modelTx{tx: t.tx, workspace: t.workspace}}
	current, err := writer.Get(ctx, b.AgentID, p.ID)
	create := errors.Is(err, service.ErrWorkspaceMissing)
	if err != nil && !create {
		return service.ChannelPackageResult{}, err
	}
	if !create {
		p = current
	}
	changed := false
	for _, id := range service.ChannelBusinessPlugins(b.Provider) {
		if len(p.Plugins) >= 100 || slices.ContainsFunc(p.Plugins, func(pin service.PackagePlugin) bool { return pin.PluginID == id }) {
			continue
		}
		var version string
		err := t.tx.QueryRowContext(ctx, `SELECT p.current_version_id FROM platform_plugins p
 JOIN platform_plugin_versions v ON v.id=p.current_version_id
 WHERE p.id=$1 AND p.workspace_id IS NULL AND p.enabled AND p.listed
 AND p.archived_at IS NULL AND v.distribution='manual'`, id).Scan(&version)
		if errors.Is(err, sql.ErrNoRows) {
			continue
		}
		if err != nil {
			return service.ChannelPackageResult{}, err
		}
		p.Plugins = append(p.Plugins, service.PackagePlugin{PluginID: id, VersionID: version})
		changed = true
	}
	if changed && !create {
		p.Version++
	}
	if create || changed {
		if err := writer.Save(ctx, p, create); err != nil {
			return service.ChannelPackageResult{}, err
		}
	}
	return service.ChannelPackageResult{ID: p.ID, Name: p.Name, Created: create, Empty: len(p.Plugins) == 0}, nil
}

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
