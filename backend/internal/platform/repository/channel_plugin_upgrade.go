package repository

import (
	"context"
	"database/sql"
	"errors"
	"slices"

	"github.com/unrealm-ai/kikoteam/backend/internal/platform/service"
)

// A managed package upgrades independently of manual installations of the
// same plugin. Never replace its existing channel identity with a plugin account.
func (t *packageTx) upgradeChannelPlugin(ctx context.Context, agent string, r service.ResourceUpgrade) error {
	pkg, err := t.Get(ctx, agent, r.PackageID)
	if err != nil {
		return err
	}
	adapter, ok := service.BusinessAdapter(r.ResourceID)
	if !ok || !adapter.BotDefault || pkg.ChannelRetired || pkg.ChannelBindingID == "" ||
		pkg.ChannelProvider != adapter.Provider {
		return service.Fail("channel_plugin_forbidden", 403, "只能升级当前渠道机器人支持的插件")
	}
	pos := slices.IndexFunc(pkg.Plugins, func(pin service.PackagePlugin) bool { return pin.PluginID == r.ResourceID })
	if pos < 0 {
		return service.Fail("resource_unbound", 409, "该能力包未使用此插件")
	}
	if err := t.lockChannelUpgradeBinding(ctx, pkg); err != nil {
		return err
	}
	state, err := t.ValidatePlugin(ctx, service.PackagePlugin{PluginID: r.ResourceID})
	if err != nil {
		return err
	}
	selected := pkg.Plugins[pos].VersionID
	if !state.Enabled || state.CurrentVersionID != r.ToVersionID || (selected != r.FromVersionID && selected != r.ToVersionID) {
		return channelUpgradeConflict()
	}
	plugin, err := (&pluginTx{model: t.model}).GetVersion(ctx, r.ResourceID, r.ToVersionID)
	if err != nil {
		return err
	}
	if !adapter.MatchesPlugin(plugin) {
		return service.Fail("channel_plugin_forbidden", 403, "新版插件不支持当前机器人凭证")
	}
	if selected == r.ToVersionID {
		return nil
	}
	return t.replaceChannelUpgradePin(ctx, pkg, r)
}

func (t *packageTx) lockChannelUpgradeBinding(ctx context.Context, pkg service.CapabilityPackage) error {
	var id string
	err := t.model.tx.QueryRowContext(ctx, `SELECT id FROM platform_channel_bindings
 WHERE workspace_id=$1 AND agent_id=$2 AND provider=$3 AND id=$4 AND identity_epoch=$5
 AND enabled AND external_tenant_id<>'' AND bot_open_id<>''
 AND (provider='feishu' OR identity_verified_generation=connection_generation) FOR SHARE`,
		t.model.workspace, pkg.AgentID, pkg.ChannelProvider, pkg.ChannelBindingID, pkg.ChannelIdentityEpoch).Scan(&id)
	if errors.Is(err, sql.ErrNoRows) {
		return service.Fail("channel_plugin_revoked", 409, "请先恢复当前渠道机器人绑定，再升级插件")
	}
	return err
}

func (t *packageTx) replaceChannelUpgradePin(ctx context.Context, pkg service.CapabilityPackage, r service.ResourceUpgrade) error {
	// Serialize with edits to this package and do not overwrite a concurrent upgrade.
	var id string
	err := t.model.tx.QueryRowContext(ctx, `UPDATE platform_capability_packages SET version=version+1,updated_at=now()
 WHERE workspace_id=$1 AND agent_id=$2 AND id=$3 AND version=$4 RETURNING id`,
		t.model.workspace, pkg.AgentID, pkg.ID, pkg.Version).Scan(&id)
	if errors.Is(err, sql.ErrNoRows) {
		return channelUpgradeConflict()
	}
	if err != nil {
		return err
	}
	err = t.model.tx.QueryRowContext(ctx, `UPDATE platform_capability_package_plugins SET version_id=$5
 WHERE workspace_id=$1 AND package_id=$2 AND plugin_id=$3 AND version_id=$4 RETURNING package_id`,
		t.model.workspace, pkg.ID, r.ResourceID, r.FromVersionID, r.ToVersionID).Scan(&id)
	if errors.Is(err, sql.ErrNoRows) {
		return channelUpgradeConflict()
	}
	if err != nil {
		return err
	}
	return t.recordVersion(ctx, pkg.AgentID, pkg.ID, nil)
}

func channelUpgradeConflict() error {
	return service.Fail("capability_version_conflict", 409, "资源版本已变更，请刷新后再升级")
}
