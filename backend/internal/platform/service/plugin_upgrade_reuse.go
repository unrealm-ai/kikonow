package service

import (
	"context"
	"encoding/json"
	"errors"
	"slices"
	"strings"
)

// PluginCredentialTarget is the receiver and application for which a business
// account was verified. It contains no credential material.
type PluginCredentialTarget struct {
	Endpoint   string `json:"endpoint"`
	Method     string `json:"method"`
	Header     string `json:"header,omitempty"`
	Issuer     string `json:"issuer,omitempty"`
	Resource   string `json:"resource,omitempty"`
	ClientID   string `json:"client_id,omitempty"`
	OAuthAppID string `json:"oauth_app_id,omitempty"`
	Scopes     string `json:"scopes,omitempty"`
}

func pluginCredentialTarget(p Plugin, method string) (*PluginCredentialTarget, error) {
	effective, err := p.forAuthMethod(method)
	if err != nil {
		return nil, err
	}
	target := &PluginCredentialTarget{Endpoint: effective.Endpoint, Method: method, Header: strings.ToLower(effective.HeaderName)}
	if method == "oauth" {
		if effective.OAuth == nil {
			return nil, Fail("oauth_client_required", 409, "插件缺少 OAuth 应用")
		}
		target.Issuer, target.Resource = effective.OAuth.Issuer, effective.OAuth.Resource
		target.ClientID, target.OAuthAppID = effective.OAuth.ClientID, effective.OAuth.ID
		scopes := strings.Fields(effective.OAuth.Scopes)
		slices.Sort(scopes)
		target.Scopes = strings.Join(slices.Compact(scopes), " ")
	}
	return target, nil
}

func CompatiblePluginCredential(old, next Plugin, method string) bool {
	if old.ID != next.ID {
		return false
	}
	if old.CLI != nil || next.CLI != nil {
		if old.CLI == nil || next.CLI == nil || !next.compatibleCLI() || old.CLI.Auth.Type != next.CLI.Auth.Type || old.CLI.Auth.Provider != next.CLI.Auth.Provider ||
			!slices.EqualFunc(old.CLI.Auth.Fields, next.CLI.Auth.Fields, func(a, b CLIField) bool { return a.Key == b.Key && a.Secret == b.Secret }) {
			return false
		}
	}
	a, err := pluginCredentialTarget(old, method)
	if err != nil {
		return false
	}
	b, err := pluginCredentialTarget(next, method)
	return err == nil && *a == *b
}

func matchesAccountTarget(ctx context.Context, t PluginTx, account PluginAccount, plugin Plugin) (bool, error) {
	if account.AuthMethod == "none" {
		return plugin.AuthType == "none", nil
	}
	if account.Target != nil {
		expected, err := pluginCredentialTarget(plugin, account.AuthMethod)
		return err == nil && *account.Target == *expected, nil
	}
	// Older grants retain their original version until explicitly verified again.
	original, err := t.GetVersion(ctx, account.PluginID, account.CredentialVersionID)
	if err != nil {
		return false, err
	}
	return CompatiblePluginCredential(original, plugin, account.AuthMethod), nil
}

// Only internal upgrade orchestration may provide this receipt; it contains no
// credential bytes. The final workspace transaction rechecks its entire baseline.
type PreparedPluginReuse struct {
	Owner, AccountID, CredentialID, SelectedAuthorizationID string
	Version, CredentialRevision                             int64
	SourceRevision                                          int64
	Tools                                                   []MCPTool
}

func (s *PluginService) prepareUpgradeReuse(ctx context.Context, w, actor, employee string, r ResourceUpgrade) (*PreparedPluginReuse, error) {
	var result *PreparedPluginReuse
	var target Plugin
	var token string
	err := s.Store.WithWorkspace(ctx, w, func(t PluginTx) error {
		if e := AuthorizeEmployee(ctx, t, actor, employee); e != nil {
			return e
		}
		current, e := t.Get(ctx, r.ResourceID)
		if e != nil {
			return e
		}
		if !current.Enabled || current.VersionID != r.ToVersionID {
			return Fail("capability_version_conflict", 409, "资源版本已变更，请刷新后再升级")
		}
		source, e := t.Source(ctx, employee, r.ResourceID)
		if e != nil {
			return e
		}
		if source.Source == "none" {
			return nil
		}
		owner := ""
		if source.Source == "agent" {
			owner = employee
		}
		// A previously configured or revoked destination remains authoritative.
		_, e = t.Account(ctx, owner, r.ResourceID, r.ToVersionID, source.AuthorizationID)
		if e == nil {
			return nil
		}
		if !errors.Is(e, ErrWorkspaceMissing) {
			return e
		}
		a, e := t.Account(ctx, owner, r.ResourceID, r.FromVersionID, source.AuthorizationID)
		if errors.Is(e, ErrWorkspaceMissing) {
			return nil
		}
		if e != nil {
			return e
		}
		if !a.Enabled || !a.Validated || a.AuthMethod == "none" {
			return nil
		}
		from, e := t.GetVersion(ctx, r.ResourceID, r.FromVersionID)
		if e != nil {
			return e
		}
		to, e := t.GetVersion(ctx, r.ResourceID, r.ToVersionID)
		if e != nil {
			return e
		}
		if !CompatiblePluginCredential(from, to, a.AuthMethod) {
			return nil
		}
		compatible, e := matchesAccountTarget(ctx, t, a, to)
		if e != nil || !compatible {
			return e
		}
		target, e = to.forAuthMethod(a.AuthMethod)
		if e != nil {
			return e
		}
		token, e = s.pluginUpgradeToken(ctx, t, w, target, a)
		if e != nil {
			return e
		}
		// Refresh may have updated the shared credential revision.
		a, e = t.Account(ctx, owner, r.ResourceID, r.FromVersionID, source.AuthorizationID)
		if e != nil {
			return e
		}
		result = &PreparedPluginReuse{Owner: owner, AccountID: a.ID, CredentialID: a.CredentialID(), Version: a.Version, CredentialRevision: a.CredentialRevision, SourceRevision: source.Revision, SelectedAuthorizationID: source.AuthorizationID}
		return nil
	})
	if err != nil || result == nil {
		return nil, err
	}
	// Probe outside the workspace transaction. No secret is returned or persisted
	// in a new row, and no pending capability is granted by this read.
	var tools []MCPTool
	if target.CLI != nil {
		err = s.verifyCLI(ctx, target, token)
	} else {
		tools, err = s.probeAccount(ctx, target, token)
	}
	if err != nil {
		return nil, err
	}
	if tools == nil {
		tools = []MCPTool{}
	}
	result.Tools = tools
	return result, nil
}

func (s *PluginService) pluginUpgradeToken(ctx context.Context, t PluginTx, w string, target Plugin, a PluginAccount) (string, error) {
	if target.isCatalogGitHubOAuth() {
		app, err := s.bindOAuthClient(ctx, t, &target)
		if err != nil {
			return "", err
		}
		raw, err := s.accountSecret(w, a, nil)
		if err != nil {
			return "", err
		}
		var tokens OAuthTokens
		if json.Unmarshal([]byte(raw), &tokens) != nil || !app.permitsGrant(tokens.GitHubAppPin) {
			return "", githubOAuthReconnect()
		}
	}
	return s.accessToken(ctx, t, w, target, a)
}

// VerifiedPluginCatalog carries tools and the grant revisions that were
// verified outside the workspace transaction.
type VerifiedPluginCatalog struct {
	AuthorizationID, PluginID, VersionID string
	Version, CredentialRevision          int64
	Tools                                []MCPTool
	target                               PluginCredentialTarget
}

func (c VerifiedPluginCatalog) Matches(p Plugin, account PluginAccount) bool {
	current, err := pluginCredentialTarget(p, account.AuthMethod)
	return err == nil && p.Enabled && *current == c.target
}

func (s *PluginService) prepareNamedAuthorization(ctx context.Context, w, actor, employee, plugin, version, grant string) (*VerifiedPluginCatalog, error) {
	if !agentUUID(grant) || version != "" && !agentUUID(version) {
		return nil, Fail("invalid_plugin_account", 400, "共享授权无效")
	}
	var target Plugin
	var catalog *VerifiedPluginCatalog
	var token string
	err := s.Store.WithWorkspace(ctx, w, func(t PluginTx) error {
		if err := AuthorizeEmployee(ctx, t, actor, employee); err != nil {
			return err
		}
		if err := pluginAuthorize(ctx, t, actor, true); err != nil {
			return err
		}
		var err error
		target, err = resolvePluginVersion(ctx, t, plugin, version)
		if err != nil {
			return err
		}
		_, err = t.Account(ctx, "", plugin, target.VersionID, grant)
		if !errors.Is(err, ErrWorkspaceMissing) {
			return err
		}
		account, err := t.SharedAuthorization(ctx, plugin, grant)
		if err != nil {
			return err
		}
		match, err := matchesAccountTarget(ctx, t, account, target)
		if err != nil {
			return err
		}
		if !match || !target.Enabled || !account.Enabled || !account.Validated {
			return Fail("plugin_account_required", 409, "共享授权与此插件版本不兼容")
		}
		target, err = target.forAuthMethod(account.AuthMethod)
		if err != nil {
			return err
		}
		token, err = s.pluginUpgradeToken(ctx, t, w, target, account)
		if err != nil {
			return err
		}
		account, err = t.SharedAuthorization(ctx, plugin, grant)
		if err != nil {
			return err
		}
		confirmedTarget, err := pluginCredentialTarget(target, account.AuthMethod)
		if err != nil {
			return err
		}
		catalog = &VerifiedPluginCatalog{AuthorizationID: grant, PluginID: plugin, VersionID: target.VersionID,
			Version: account.Version, CredentialRevision: account.CredentialRevision, target: *confirmedTarget}
		return nil
	})
	if err != nil || catalog == nil {
		return nil, err
	}
	catalog.Tools, err = s.probeAccount(ctx, target, token)
	return catalog, err
}

// Replacement of unknown or changed business identity gets a new authorization.
func prepareAccountReplacement(ctx context.Context, t PluginTx, p Plugin, a *PluginAccount, sameIdentity, explicit bool) error {
	if a.Version == 0 {
		return nil
	}
	if a.AuthorizationID != "" && sameIdentity && a.AuthMethod == p.AuthType {
		matches, err := matchesAccountTarget(ctx, t, *a, p)
		if err != nil {
			return err
		}
		if matches {
			return nil
		}
	}
	if !explicit {
		return Fail("plugin_secret_required", 400, "认证信息已变更，请重新连接账号")
	}
	a.ReplacementID = NewID()
	return nil
}
