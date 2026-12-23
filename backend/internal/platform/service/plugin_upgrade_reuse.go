package service

import (
	"context"
	"encoding/json"
	"errors"
	"strings"
)

// CompatiblePluginCredential deliberately compares the complete effective receiver,
// not only the host. An immutable version may change tool definitions freely.
func CompatiblePluginCredential(old, next Plugin, method string) bool {
	if old.ID != next.ID {
		return false
	}
	a, e := old.forAuthMethod(method)
	if e != nil {
		return false
	}
	b, e := next.forAuthMethod(method)
	if e != nil {
		return false
	}
	if a.Endpoint != b.Endpoint || a.AuthType != b.AuthType || !strings.EqualFold(a.HeaderName, b.HeaderName) {
		return false
	}
	if method != "oauth" {
		return true
	}
	if a.OAuth == nil || b.OAuth == nil {
		return false
	}
	return a.OAuth.Issuer == b.OAuth.Issuer &&
		a.OAuth.Resource == b.OAuth.Resource &&
		a.OAuth.ClientID == b.OAuth.ClientID &&
		a.OAuth.ID == b.OAuth.ID &&
		scopeSubset(a.OAuth.Scopes, b.OAuth.Scopes) && scopeSubset(b.OAuth.Scopes, a.OAuth.Scopes)
}

// Only internal upgrade orchestration may provide this receipt; it contains no
// credential bytes. The final workspace transaction rechecks its entire baseline.
type PreparedPluginReuse struct {
	Owner, AccountID, CredentialID string
	Version, CredentialRevision    int64
	SourceRevision                 int64
	Tools                          []MCPTool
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
		owner := ""
		if source.Source == "agent" {
			owner = employee
		}
		// A previously configured or revoked destination remains authoritative.
		_, e = t.Account(ctx, owner, r.ResourceID, r.ToVersionID)
		if e == nil {
			return nil
		}
		if !errors.Is(e, ErrWorkspaceMissing) {
			return e
		}
		a, e := t.Account(ctx, owner, r.ResourceID, r.FromVersionID)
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
		if a.CredentialSourceID != "" {
			original, e := t.GetVersion(ctx, r.ResourceID, a.CredentialVersionID)
			if e != nil {
				return e
			}
			if !CompatiblePluginCredential(original, to, a.AuthMethod) {
				return nil
			}
		}
		target, e = to.forAuthMethod(a.AuthMethod)
		if e != nil {
			return e
		}
		if a.AuthMethod == "oauth" {
			// A catalog GitHub app may have changed independently of the version.
			app, e := s.bindOAuthClient(ctx, t, &target)
			if e != nil {
				return e
			}
			raw, e := s.accountSecret(w, a, nil)
			if e != nil {
				return e
			}
			var tokens OAuthTokens
			if json.Unmarshal([]byte(raw), &tokens) != nil || !app.permitsGrant(tokens.GitHubAppPin) {
				return Fail("oauth_reconnect", 409, "需要重新连接 OAuth 账号")
			}
		}
		token, e = s.accessToken(ctx, t, w, target, a)
		if e != nil {
			return e
		}
		// Refresh may have updated the shared credential revision.
		a, e = t.Account(ctx, owner, r.ResourceID, r.FromVersionID)
		if e != nil {
			return e
		}
		result = &PreparedPluginReuse{Owner: owner, AccountID: a.ID, CredentialID: a.CredentialID(), Version: a.Version, CredentialRevision: a.CredentialRevision, SourceRevision: source.Revision}
		return nil
	})
	if err != nil || result == nil {
		return nil, err
	}
	// Probe outside the workspace transaction. No secret is returned or persisted
	// in a new row, and no pending capability is granted by this read.
	tools, err := s.probeAccount(ctx, target, token)
	if err != nil {
		return nil, err
	}
	if tools == nil {
		tools = []MCPTool{}
	}
	result.Tools = tools
	return result, nil
}

// Prepare a replacement on a changed receiver as a new independent grant.
// Compatible versions intentionally share rotations; a changed tenant cannot.
func prepareAccountReplacement(ctx context.Context, t PluginTx, p Plugin, a *PluginAccount, explicit bool) error {
	if a.CredentialSourceID == "" {
		return nil
	}
	root, e := t.GetVersion(ctx, a.PluginID, a.CredentialVersionID)
	if e != nil {
		return e
	}
	if CompatiblePluginCredential(root, p, p.AuthType) {
		return nil
	}
	if !explicit {
		return Fail("plugin_secret_required", 400, "认证目标已变更，请重新连接账号")
	}
	a.DetachCredential = true
	return nil
}
