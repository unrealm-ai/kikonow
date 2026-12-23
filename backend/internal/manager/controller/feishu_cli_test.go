package controller

import (
	"strings"
	"testing"
	"time"

	"github.com/unrealm-ai/kikoteam/backend/internal/manager/service"
	platform "github.com/unrealm-ai/kikoteam/backend/internal/platform/service"
)

func TestFeishuCLIGrantPinsLiveBindingAndCredentialScope(t *testing.T) {
	key := strings.Repeat("a", 48)
	now := time.Unix(1760000000, 0)
	id := service.DelegationIdentity{InputID: "787b07f7-dba3-4db4-883c-f9a864a01c6b"}
	binding := platform.FeishuCLIBinding{ID: "binding", AppID: "cli_test", Generation: 2, Epoch: 1}
	raw := encodeFeishuGrant(key, feishuCLIGrant{Identity: id, Binding: binding, Until: now.Add(time.Minute).Unix()})
	grant, ok := decodeFeishuGrant(key, raw, now)
	if !ok || grant.Binding != binding || grant.Identity.InputID != id.InputID {
		t.Fatal("valid grant did not preserve the exact input and binding")
	}
	if _, ok = decodeFeishuGrant(key, raw, now.Add(time.Minute)); ok {
		t.Fatal("expired grant accepted")
	}
	if _, ok = decodeFeishuGrant(strings.Repeat("b", 48), raw, now); ok {
		t.Fatal("another engine key accepted")
	}
	pin := platform.ChannelPluginPin(binding.ID, binding.Generation, binding.Epoch, platform.PackagePlugin{PluginID: platform.CatalogID("plugin", "feishu"), VersionID: "allowed"})
	pin.ChannelDefault = true
	cfg := service.HarnessConfig{Mode: "chat", ChatExecution: true, Configuration: service.Configuration{Capabilities: &platform.ExecutionCapabilities{Accounts: []platform.RuntimeAccountPin{pin}}}}
	if len(admittedFeishuCLIPins(cfg)) != 1 || !matchesFeishuCLIPin(pin, binding) {
		t.Fatal("expected direct Feishu binding")
	}
	stale := binding
	stale.Generation++
	if matchesFeishuCLIPin(pin, stale) {
		t.Fatal("stale pin accepted")
	}
	for _, tc := range []struct {
		name  string
		apply func(*service.HarnessConfig)
	}{
		{"explicit Feishu CLI account", func(c *service.HarnessConfig) {
			c.CLIGrant = "signed-grant"
			c.Resources.CLIAccounts = []platform.RuntimeAccountPin{{PluginID: platform.CatalogID("plugin", "feishu-cli")}}
		}},
		{"report", func(c *service.HarnessConfig) { c.ReportOnly = true }},
		{"confirmation", func(c *service.HarnessConfig) { c.ConfirmationOnly = true }},
		{"handoff", func(c *service.HarnessConfig) { c.Mode, c.WorkRole = "task", "assignee" }},
		{"correction loan", func(c *service.HarnessConfig) { c.CardBoundaryCorrection = true }},
		{"custom package", func(c *service.HarnessConfig) {
			legacy := pin
			legacy.ChannelDefault = false
			c.Configuration.Capabilities = &platform.ExecutionCapabilities{Accounts: []platform.RuntimeAccountPin{legacy}}
		}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			copy := cfg
			tc.apply(&copy)
			if len(admittedFeishuCLIPins(copy)) != 0 {
				t.Fatal("unexpected CLI eligibility")
			}
		})
	}
}
