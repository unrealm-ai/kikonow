package repository

import (
	"context"
	"database/sql"
	"errors"
	"slices"

	"github.com/unrealm-ai/kikoteam/backend/internal/platform/service"
)

// Bind a plugin only when the generated package was admitted for this input.
// Keep standalone installations usable when that channel package is not in
// scope. When both are in scope, use the bot for the one official tool family.
func channelPluginPins(ctx context.Context, tx *sql.Tx, w, employee string, out *service.ExecutionCapabilities, managed map[string]bool) error {
	for _, pack := range out.Packages {
		provider := pack.ChannelProvider
		if provider == "" || provider == "feishu" || pack.ChannelRetired || pack.ChannelBindingID == "" || pack.ChannelIdentityEpoch < 1 {
			continue
		}
		for _, plugin := range pack.Plugins {
			if !slices.Contains(service.ChannelBusinessPlugins(provider), plugin.PluginID) {
				continue
			}
			managed[plugin.PluginID] = true
			var binding string
			var generation, identity int64
			err := tx.QueryRowContext(ctx, `SELECT id,connection_generation,identity_epoch FROM platform_channel_bindings
 WHERE workspace_id=$1 AND agent_id=$2 AND provider=$3 AND enabled AND external_tenant_id<>'' AND bot_open_id<>''
 AND (provider='feishu' OR identity_verified_generation=connection_generation)
 AND id=$4 AND identity_epoch=$5`, w, employee, provider, pack.ChannelBindingID, pack.ChannelIdentityEpoch).
				Scan(&binding, &generation, &identity)
			if err == nil {
				out.Accounts = append(out.Accounts, service.ChannelPluginPin(binding, generation, identity, plugin))
			} else if !errors.Is(err, sql.ErrNoRows) {
				return err
			}
		}
	}
	return nil
}

// defaultChannelPluginPins uses the same scene and employee admission rules as
// the old default package, but does not create a package or connector account.
func (t *packageTx) defaultChannelPluginPins(ctx context.Context, actor, employee string, out *service.ExecutionCapabilities, managed map[string]bool) error {
	const bindingQuery = `SELECT id,connection_generation,identity_epoch FROM platform_channel_bindings
 WHERE workspace_id=$1 AND agent_id=$2 AND provider=$3 AND enabled AND external_tenant_id<>'' AND bot_open_id<>''
 AND (provider='feishu' OR identity_verified_generation=connection_generation)`
	for _, provider := range []string{"feishu", "dingtalk", "wecom"} {
		var b service.ChannelBinding
		b.WorkspaceID, b.AgentID, b.Provider = t.model.workspace, employee, provider
		err := t.model.tx.QueryRowContext(ctx, bindingQuery, b.WorkspaceID, employee, provider).Scan(&b.ID, &b.Generation, &b.IdentityEpoch)
		if errors.Is(err, sql.ErrNoRows) {
			continue
		}
		if err != nil {
			return err
		}
		p := service.NewChannelBusinessPackage(b)
		legacy, err := t.Get(ctx, employee, p.ID)
		if err != nil && !errors.Is(err, service.ErrWorkspaceMissing) {
			return err
		}
		// A v1 Feishu package is the untouched system default; a v1 WeCom
		// placeholder held no tools. Preserve all edited and disabled packages,
		// and all existing DingTalk packages, without widening their grants.
		if err == nil {
			pristine := legacy.Enabled && !legacy.ChannelRetired && legacy.Version == 1 &&
				(provider == "feishu" || provider == "wecom" && len(legacy.Plugins) == 0)
			if !pristine {
				continue
			}
			out.Packages = slices.DeleteFunc(out.Packages, func(pack service.CapabilityPackage) bool { return pack.ID == p.ID })
		}
		allowed, err := t.PackageScopeAllows(ctx, p, actor)
		if err != nil {
			return err
		}
		if !allowed {
			continue
		}
		if err = t.addDefaultChannelPluginPins(ctx, b, out, managed); err != nil {
			return err
		}
	}
	return nil
}

func (t *packageTx) addDefaultChannelPluginPins(ctx context.Context, b service.ChannelBinding, out *service.ExecutionCapabilities, managed map[string]bool) (returned error) {
	ids := service.ChannelDefaultBusinessPlugins(b.Provider)
	rows, err := t.model.tx.QueryContext(ctx, `SELECT p.id,p.current_version_id FROM platform_plugins p
 JOIN platform_plugin_versions v ON v.id=p.current_version_id
 WHERE p.id=ANY($1) AND p.workspace_id IS NULL AND p.enabled AND p.listed
 AND p.archived_at IS NULL AND v.distribution='manual' ORDER BY p.id`, ids)
	if err != nil {
		return err
	}
	defer func() {
		if err := rows.Close(); err != nil {
			returned = errors.Join(returned, err)
		}
	}()
	for rows.Next() {
		var plugin service.PackagePlugin
		if err = rows.Scan(&plugin.PluginID, &plugin.VersionID); err != nil {
			return err
		}
		pin := service.ChannelPluginPin(b.ID, b.Generation, b.IdentityEpoch, plugin)
		pin.ChannelDefault = true
		out.Accounts = append(out.Accounts, pin)
		if !service.IsManagedChannelCLIPlugin(plugin.PluginID) {
			managed[plugin.PluginID] = true
		} // CLI-only pins must not suppress a separately authorized MCP.
	}
	return rows.Err()
}
