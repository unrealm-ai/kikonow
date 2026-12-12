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
func channelPluginPins(ctx context.Context, tx *sql.Tx, w, employee string, out *service.ExecutionCapabilities) (map[string]bool, error) {
	managed := map[string]bool{}
	for _, pack := range out.Packages {
		if pack.ID != service.ChannelPackageID(w, employee, "feishu") {
			continue
		}
		for _, plugin := range pack.Plugins {
			if !slices.Contains(service.ChannelBusinessPlugins("feishu"), plugin.PluginID) {
				continue
			}
			managed[plugin.PluginID] = true
			var binding string
			var generation, identity int64
			err := tx.QueryRowContext(ctx, `SELECT id,connection_generation,identity_epoch FROM platform_channel_bindings
 WHERE workspace_id=$1 AND agent_id=$2 AND provider='feishu' AND enabled AND external_tenant_id<>'' AND bot_open_id<>''`, w, employee).
				Scan(&binding, &generation, &identity)
			if err == nil {
				out.Accounts = append(out.Accounts, service.ChannelPluginPin(binding, generation, identity, plugin))
			} else if !errors.Is(err, sql.ErrNoRows) {
				return nil, err
			}
		}
	}
	return managed, nil
}
