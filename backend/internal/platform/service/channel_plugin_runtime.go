package service

import (
	"context"
	"encoding/json"
	"slices"
	"strconv"
	"time"
)

// Only integrations that accept the channel application's credentials can be
// admitted from a channel package. A generic plugin account remains separate.
const ChannelPluginSource = "channel"

func ChannelPackageID(workspace, employee, provider string, epoch int64) string {
	key := workspace + ":" + employee + ":" + provider
	if epoch > 1 {
		key += ":" + strconv.FormatInt(epoch, 10)
	}
	return CatalogID("channel-package", key)
}

func channelPluginConnection(binding, plugin string) string {
	return CatalogID("channel-plugin-connection", binding+":"+plugin)
}

func ChannelPluginPin(binding string, generation, identity int64, plugin PackagePlugin) RuntimeAccountPin {
	return RuntimeAccountPin{
		ID: channelPluginConnection(binding, plugin.PluginID), PluginID: plugin.PluginID,
		PluginVersionID: plugin.VersionID, ChannelBindingID: binding, Source: ChannelPluginSource,
		Version: generation, SourceRevision: identity,
	}
}

func (s *RuntimeService) channelPlugin(ctx context.Context, w, actor, employee string, pin RuntimeAccountPin) (RuntimePlugin, Plugin, error) {
	var out RuntimePlugin
	var def Plugin
	adapter, enabled := BusinessAdapter(pin.PluginID)
	if s.Channels == nil || s.Channels.Store == nil || s.Plugins == nil || s.Plugins.Store == nil ||
		!enabled || adapter.Provider == "feishu" || !adapter.SupportsChannelBinding() || (pin.ChannelDefault && !adapter.DefaultOnBinding()) ||
		(!pin.ChannelDefault && !adapter.BotDefault) ||
		pin.ID != channelPluginConnection(pin.ChannelBindingID, pin.PluginID) {
		return out, def, Fail("channel_plugin_forbidden", 403, "渠道插件无可用机器人授权")
	}
	err := s.Plugins.Store.WithWorkspace(ctx, w, func(t PluginTx) error {
		if err := authorizeRuntime(ctx, t, actor, employee, func() error { return pluginAuthorize(ctx, t, actor, false) }); err != nil {
			return err
		}
		current, err := t.Get(ctx, pin.PluginID)
		if err != nil {
			return err
		}
		if !current.Enabled || current.Scope != "official" {
			return Fail("plugin_unavailable", 403, "插件已停用")
		}
		def, err = t.GetVersion(ctx, pin.PluginID, pin.PluginVersionID)
		return err
	})
	if err != nil {
		return out, def, err
	}
	if !adapter.MatchesPlugin(def) {
		return out, def, Fail("channel_plugin_forbidden", 403, "插件不支持绑定的机器人授权")
	}
	// Open just the pinned binding, never a supplied credential or a workspace
	// fallback. A rebind or credential rotation invalidates accepted old pins.
	read := s.Channels.Store.WithWorkspace
	if store, ok := s.Channels.Store.(interface {
		WithBindingRead(context.Context, string, func(ChannelTx) error) error
	}); ok {
		read = store.WithBindingRead
	}
	err = read(ctx, w, func(t ChannelTx) error {
		b, err := getChannelProvider(ctx, t, employee, adapter.Provider)
		if err != nil {
			return err
		}
		if !b.Enabled || b.ID != pin.ChannelBindingID || b.Generation != pin.Version ||
			b.IdentityEpoch != pin.SourceRevision || b.TenantID == "" || b.BotID == "" ||
			(adapter.Provider != "feishu" && b.IdentityVerifiedGeneration != b.Generation) {
			return Fail("channel_plugin_revoked", 403, "渠道机器人已停用、换绑或更新凭证")
		}
		secret, err := s.Channels.open(b)
		if err != nil {
			return Fail("channel_plugin_revoked", 403, "渠道机器人凭证不可用")
		}
		credential, err := json.Marshal(map[string]string{"app_id": b.AppID, "app_secret": secret})
		if err != nil {
			return err
		}
		out = RuntimePlugin{
			Source: pin.Source, SourceRevision: pin.SourceRevision, ChannelBindingID: b.ID,
			PluginID: pin.PluginID, VersionID: pin.PluginVersionID, AccountID: pin.ID, AccountVersion: pin.Version,
			Endpoint: def.Endpoint, Headers: map[string]string{def.HeaderName: string(credential)},
		}
		return nil
	})
	return out, def, err
}

func (s *RuntimeService) channelPluginTools(ctx context.Context, w, actor, employee, session, snapshot string, pin RuntimeAccountPin, probe, preferSaved bool) (RuntimePlugin, error) {
	p, def, err := s.channelPlugin(ctx, w, actor, employee, pin)
	if err != nil {
		return p, err
	}
	read := func(key string, discovered []MCPTool) error {
		return s.Plugins.Store.WithWorkspace(ctx, w, func(t PluginTx) error {
			var err error
			p.Tools, err = t.SessionTools(ctx, session, key, pin.PluginVersionID, discovered)
			return err
		})
	}
	if !probe {
		err = read(snapshot, nil)
		return p, err
	}
	catalogue := CatalogID("channel-tool-catalogue", pin.ID+":"+strconv.FormatInt(pin.Version, 10))
	if preferSaved {
		if err = read(catalogue, nil); err != nil {
			return p, err
		}
		if len(p.Tools) > 0 {
			err = read(snapshot, p.Tools)
			return p, err
		}
	}
	adapter, _ := BusinessAdapter(pin.PluginID)
	if adapter.Builtin && adapter.Provider != "wecom" {
		// The vendor API has no tool discovery. KIKO's immutable official
		// contract supplies schemas; the call itself verifies live bot scopes.
		err = read(snapshot, def.ChannelBusinessTools)
		return p, err
	}
	if s.Plugins.Probe == nil {
		return p, Fail("mcp_unavailable", 503, "MCP 未配置")
	}
	providerCtx := ctx
	if preferSaved {
		// Catalogue outages must not consume the whole conversation turn.
		var cancel context.CancelFunc
		providerCtx, cancel = context.WithTimeout(ctx, 2500*time.Millisecond)
		defer cancel()
	}
	live, err := s.Plugins.Probe.Probe(providerCtx, def, p.Headers[def.HeaderName])
	if err != nil {
		return p, err
	}
	live = slices.DeleteFunc(live, func(t MCPTool) bool { return !adapter.AllowsTool(t.Name) })
	if live == nil {
		live = []MCPTool{}
	}
	p, _, err = s.channelPlugin(ctx, w, actor, employee, pin)
	if err != nil {
		return p, err
	}
	if preferSaved && len(live) > 0 {
		if err = read(catalogue, live); err != nil {
			return p, err
		}
	}
	if err = read(snapshot, live); err == nil {
		p.Tools = intersectTools(p.Tools, live)
	}
	return p, err
}
