package service

import "testing"

func TestCompatiblePluginCredential(t *testing.T) {
	base := Plugin{ID: "same-plugin", Endpoint: "https://example.test/mcp", AuthType: "api_key", HeaderName: "X-API-Key"}
	tests := []struct {
		name string
		edit func(*Plugin)
		want bool
	}{
		{"description", func(p *Plugin) { p.Description = "new description" }, true},
		{"header case", func(p *Plugin) { p.HeaderName = "x-api-key" }, true},
		{"header changed", func(p *Plugin) { p.HeaderName = "X-Other" }, false},
		{"path changed", func(p *Plugin) { p.Endpoint = "https://example.test/other" }, false},
		{"host changed", func(p *Plugin) { p.Endpoint = "https://other.test/mcp" }, false},
		{"method changed", func(p *Plugin) { p.AuthType = "bearer" }, false},
		{"plugin changed", func(p *Plugin) { p.ID = "another-plugin" }, false},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			next := base
			tt.edit(&next)
			if got := CompatiblePluginCredential(base, next, "api_key"); got != tt.want {
				t.Fatal(got)
			}
		})
	}
	base.AuthType = "oauth"
	base.HeaderName = ""
	base.OAuth = &PluginOAuth{ID: "app", Issuer: "https://issuer.test", Resource: base.Endpoint, ClientID: "client", Scopes: "read write"}
	for _, tt := range []struct {
		name string
		edit func(*PluginOAuth)
		want bool
	}{
		{"same scopes reordered", func(p *PluginOAuth) { p.Scopes = "write read" }, true},
		{"scope changed", func(p *PluginOAuth) { p.Scopes = "read" }, false},
		{"issuer changed", func(p *PluginOAuth) { p.Issuer = "https://other.test" }, false},
		{"resource changed", func(p *PluginOAuth) { p.Resource = "https://example.test/other" }, false},
		{"client changed", func(p *PluginOAuth) { p.ClientID = "other" }, false},
		{"different application record", func(p *PluginOAuth) { p.ID = "other" }, false},
	} {
		t.Run(tt.name, func(t *testing.T) {
			next := base
			oauth := *base.OAuth
			next.OAuth = &oauth
			tt.edit(&oauth)
			if got := CompatiblePluginCredential(base, next, "oauth"); got != tt.want {
				t.Fatal(got)
			}
		})
	}
}
