package service

import (
	"context"
	"errors"
	"time"
)

type PluginOAuth struct {
	ReadTools []string `json:"read_tools,omitempty"`
	ID        string   `json:"id,omitempty"`
	Issuer    string   `json:"issuer"`
	ClientID  string   `json:"client_id"`
	Resource  string   `json:"resource"`
	Scopes    string   `json:"scopes"`
}
type OAuthClientInput struct {
	ReadTools    []string `json:"read_tools,omitempty"`
	Issuer       string   `json:"issuer"`
	ClientID     string   `json:"client_id"`
	ClientSecret string   `json:"client_secret,omitempty"`
	Resource     string   `json:"resource"`
	Scopes       string   `json:"scopes"`
}
type ConnectionSource struct {
	Source             string          `json:"source"`
	AuthorizationID    string          `json:"authorization_id,omitempty"`
	AvailableAccounts  []PluginAccount `json:"available_accounts,omitempty"`
	CanSelectShared    bool            `json:"can_select_shared"`
	Revision           int64           `json:"revision"`
	Account            *PluginAccount  `json:"account,omitempty"`
	WorkspaceAvailable *bool           `json:"workspace_available,omitempty"`
}
type OAuthAttempt struct {
	AuthorizationID                                                                      string
	CreateAuthorization                                                                  bool
	RedirectURI                                                                          string
	TenantClientID, GitHubAppPin                                                         string
	StateHash, Workspace, Actor, SessionHash, Agent, Plugin, PluginVersion, Name, Issuer string
	AccountVersion, SourceRevision                                                       int64
	Verifier                                                                             []byte
}
type ConnectionTx interface {
	ManagedAccount(context.Context, string, string, string, ...string) (PluginAccount, error)
	NoteDiscoveredTools(context.Context, RuntimeAccountPin, []MCPTool) error
	SessionTools(context.Context, string, string, string, []MCPTool) ([]MCPTool, error)
	SaveTenantOAuth(context.Context, Plugin) error
	Source(context.Context, string, string) (ConnectionSource, error)
	SetSource(context.Context, string, string, string, string, *int64, ...string) (ConnectionSource, error)
	SharedAccounts(context.Context, string, string) ([]PluginAccount, error)
	SharedAuthorization(context.Context, string, string) (PluginAccount, error)
	SaveVerifiedCatalog(context.Context, VerifiedPluginCatalog) error
	SaveAttempt(context.Context, OAuthAttempt) error
	TakeAttempt(context.Context, string, string, string) (OAuthAttempt, error)
	ClientSecret(context.Context, string) ([]byte, error)
	RefreshAccount(context.Context, PluginAccount) error
}

func connectionOwner(ctx context.Context, t PluginTx, agent string) error {
	if agent == "" {
		return nil
	}
	return t.AgentExists(ctx, agent)
}
func firstVersion(v []string) string {
	if len(v) > 0 {
		return v[0]
	}
	return ""
}
func (s *PluginService) SharedAccounts(ctx context.Context, w, actor string) ([]PluginAccount, error) {
	var out []PluginAccount
	err := s.Store.WithWorkspace(ctx, w, func(t PluginTx) error {
		if e := pluginAuthorize(ctx, t, actor, true); e != nil {
			return e
		}
		var e error
		out, e = t.SharedAccounts(ctx, "", "")
		return e
	})
	return out, err
}
func (s *PluginService) ConnectionSource(ctx context.Context, w, actor, agent, plugin, version, source string, revision *int64, grants ...string) (ConnectionSource, error) {
	var out ConnectionSource
	var catalog *VerifiedPluginCatalog
	if revision != nil && IsCLIPlugin(plugin) && source != "agent" {
		return out, Fail("cli_employee_required", 400, "CLI 仅支持员工专属连接")
	}
	if revision != nil && source == "workspace" && firstVersion(grants) != "" {
		var err error
		catalog, err = s.prepareNamedAuthorization(ctx, w, actor, agent, plugin, version, firstVersion(grants))
		if err != nil {
			return out, err
		}
	}
	err := s.Store.WithWorkspace(ctx, w, func(t PluginTx) error {
		if e := AuthorizeEmployee(ctx, t, actor, agent); e != nil {
			return e
		}
		if e := t.AgentExists(ctx, agent); e != nil {
			return e
		}
		p, e := resolvePluginVersion(ctx, t, plugin, version)
		if e != nil {
			return e
		}
		version = p.VersionID
		member, e := t.Member(ctx, actor)
		if e != nil {
			return e
		}
		manageShared := member.Role == "owner" || member.Role == "admin"
		current, e := t.Source(ctx, agent, plugin)
		if e != nil {
			return e
		}
		out = current
		if revision != nil {
			grant := firstVersion(grants)
			if catalog != nil {
				if err := t.SaveVerifiedCatalog(ctx, *catalog); err != nil {
					return err
				}
			}
			if err := validatePluginAccountSelection(ctx, t, p, current, source, grant, manageShared); err != nil {
				return err
			}
			out, e = t.SetSource(ctx, agent, plugin, actor, source, revision, grant)
			if e != nil {
				return e
			}
		}
		out.CanSelectShared = manageShared && !IsCLIPlugin(plugin)
		if out.CanSelectShared {
			out.AvailableAccounts, e = compatibleSharedAccounts(ctx, t, p)
			if e != nil {
				return e
			}
		}
		if out.Source == "none" {
			return nil
		}
		owner := ""
		if out.Source == "agent" {
			owner = agent
		}
		a, e := t.ManagedAccount(ctx, owner, plugin, version, out.AuthorizationID)
		if e != nil && !errors.Is(e, ErrWorkspaceMissing) {
			return e
		}
		if e == nil {
			out.Account = &a
		}
		if p.Scope == "official" && p.Endpoint == WechatDraftEndpoint {
			shared := a
			if owner != "" {
				shared, e = t.Account(ctx, "", plugin, version)
				if e != nil && !errors.Is(e, ErrWorkspaceMissing) {
					return e
				}
			}
			// When a private connection is selected, reveal only whether the
			// shared connection can be selected, not its account metadata.
			available := shared.Enabled && shared.Validated
			out.WorkspaceAvailable = &available
		}
		return nil
	})
	return out, err
}

func resolvePluginVersion(ctx context.Context, t PluginTx, plugin, version string) (Plugin, error) {
	if version == "" {
		current, err := t.Get(ctx, plugin)
		if err != nil {
			return Plugin{}, err
		}
		version = current.VersionID
	}
	return t.GetVersion(ctx, plugin, version)
}

func compatibleSharedAccounts(ctx context.Context, t PluginTx, p Plugin) ([]PluginAccount, error) {
	accounts, err := t.SharedAccounts(ctx, p.ID, p.VersionID)
	if err != nil || p.AuthType == "none" {
		return accounts, err
	}
	seen := map[string]bool{}
	for _, account := range accounts {
		seen[account.AuthorizationID] = true
	}
	grants, err := t.SharedAccounts(ctx, p.ID, "")
	if err != nil {
		return nil, err
	}
	for _, grant := range grants {
		if grant.AuthorizationID == "" || seen[grant.AuthorizationID] || !grant.Enabled || !grant.Validated {
			continue
		}
		compatible, err := matchesAccountTarget(ctx, t, grant, p)
		if err != nil {
			return nil, err
		}
		if compatible {
			accounts = append(accounts, grant)
		}
	}
	return accounts, nil
}

func validatePluginAccountSelection(ctx context.Context, t PluginTx, p Plugin, current ConnectionSource, source, grant string, manageShared bool) error {
	switch source {
	case "agent", "none", "workspace":
	default:
		return Fail("invalid_source", 400, "账号来源无效")
	}
	if grant == "" {
		if source == "workspace" && (current.AuthorizationID != "" || !manageShared && current.Source != "workspace") {
			return Fail("workspace_forbidden", 403, "请由空间管理员选择共享连接")
		}
		return nil
	}
	if !agentUUID(grant) || source != "workspace" {
		return Fail("invalid_plugin_account", 400, "共享授权无效")
	}
	if !manageShared {
		return Fail("workspace_forbidden", 403, "没有分配共享连接的权限")
	}
	selected, err := t.Account(ctx, "", p.ID, p.VersionID, grant)
	if err != nil && !errors.Is(err, ErrWorkspaceMissing) {
		return err
	}
	if !selected.Enabled || !selected.Validated {
		return Fail("plugin_account_required", 409, "这个插件版本没有可用的共享授权")
	}
	return nil
}

type OAuthTokens struct {
	GitHubAppPin    string `json:"kiko_github_app_pin,omitempty"`
	ExternalAccount string `json:"account_id,omitempty"`
	Access          string `json:"access_token"`
	Refresh         string `json:"refresh_token"`
	Scope           string `json:"scope"`
	Type            string `json:"token_type"`
	ExpiresIn       int64  `json:"expires_in"`
}
type OAuthMetadata struct {
	Issuer, Authorization, Token, Revocation string
	ResponseIssuer                           bool
	Methods                                  []string
}
type OAuthTransport interface {
	Discover(context.Context, Plugin) (OAuthMetadata, error)
	Exchange(context.Context, OAuthMetadata, PluginOAuth, string, map[string]string) (OAuthTokens, error)
	Revoke(context.Context, OAuthMetadata, PluginOAuth, string, string) error
}

func tokenExpiry(t OAuthTokens) *time.Time {
	if t.ExpiresIn <= 0 {
		return nil
	}
	v := time.Now().UTC().Add(time.Duration(t.ExpiresIn) * time.Second)
	return &v
}
func pinnedConnection(ctx context.Context, t PluginTx, agent string, pin RuntimeAccountPin) (PluginAccount, error) {
	if pin.Source == "project" {
		return t.Account(ctx, "", pin.PluginID, pin.PluginVersionID, pin.AuthorizationID)
	}
	src, e := t.Source(ctx, agent, pin.PluginID)
	if e != nil {
		return PluginAccount{}, e
	}
	want := pin.Source
	if want == "" {
		want = "agent"
	}
	if src.Source == "none" || src.Source != want || src.Revision != pin.SourceRevision {
		return PluginAccount{}, Fail("plugin_authorization_changed", 403, "插件连接来源已变更")
	}
	owner := ""
	if want == "agent" {
		owner = agent
	}
	return t.Account(ctx, owner, pin.PluginID, pin.PluginVersionID, src.AuthorizationID)
}
