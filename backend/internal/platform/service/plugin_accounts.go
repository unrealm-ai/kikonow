package service

import (
	"context"
	"crypto/aes"
	"crypto/cipher"
	"crypto/rand"
	"crypto/sha256"
	"encoding/json"
	"errors"
	"strings"
	"time"
	"unicode/utf8"
)

func (s *PluginService) pluginCipher() (cipher.AEAD, error) {
	if len(s.Secret) < 32 {
		return nil, errors.New("plugin credential encryption unavailable")
	}
	k := sha256.Sum256(append([]byte("kiko:plugin-credential:v1:"), s.Secret...))
	b, e := aes.NewCipher(k[:])
	if e != nil {
		return nil, e
	}
	return cipher.NewGCM(b)
}
func (s *PluginService) accountSecret(w string, p PluginAccount, secret *string) (string, error) {
	if secret != nil {
		return *secret, nil
	}
	if len(p.Credential) == 0 {
		return "", nil
	}
	a, e := s.pluginCipher()
	if e != nil {
		return "", e
	}
	if len(p.Credential) < a.NonceSize() {
		return "", errors.New("invalid plugin ciphertext")
	}
	v, e := a.Open(nil, p.Credential[:a.NonceSize()], p.Credential[a.NonceSize():], []byte(w+":"+p.PluginID+":"+p.CredentialID()+":v1"))
	if e != nil {
		return "", errors.New("plugin credential authentication failed")
	}
	return string(v), nil
}
func (s *PluginService) encryptAccount(w string, p PluginAccount, secret string) ([]byte, error) {
	a, e := s.pluginCipher()
	if e != nil {
		return nil, e
	}
	n := make([]byte, a.NonceSize())
	if _, e = rand.Read(n); e != nil {
		return nil, e
	}
	return a.Seal(n, n, []byte(secret), []byte(w+":"+p.PluginID+":"+p.CredentialID()+":v1")), nil
}
func (s *PluginService) GetAccount(ctx context.Context, w, a, employee, plugin string, versions ...string) (PluginAccount, error) {
	var out PluginAccount
	e := s.Store.WithWorkspace(ctx, w, func(t PluginTx) error {
		if e := AuthorizeEmployee(ctx, t, a, employee); e != nil {
			return e
		}
		if e := connectionOwner(ctx, t, employee); e != nil {
			return e
		}
		var e error
		out, e = t.ManagedAccount(ctx, employee, plugin, firstVersion(versions), accountSelection(versions))
		return e
	})
	return out, e
}
func (s *PluginService) probeAccount(ctx context.Context, p Plugin, secret string) ([]MCPTool, error) {
	tools, _, err := s.probeAccountIdentity(ctx, p, secret)
	return tools, err
}

func (s *PluginService) probeAccountIdentity(ctx context.Context, p Plugin, secret string) ([]MCPTool, string, error) {
	if s.Probe == nil {
		return nil, "", Fail("mcp_unavailable", 503, "MCP 探测未配置")
	}
	tools, err := s.Probe.Probe(ctx, p, secret)
	if err != nil {
		return nil, "", err
	}
	if verifier, ok := s.Probe.(interface {
		VerifyConnectionIdentity(context.Context, Plugin, string) (string, error)
	}); ok {
		id, err := verifier.VerifyConnectionIdentity(ctx, p, secret)
		return tools, id, err
	}
	if verifier, ok := s.Probe.(interface {
		VerifyConnection(context.Context, Plugin, string) error
	}); ok {
		err = verifier.VerifyConnection(ctx, p, secret)
	}
	return tools, "", err
}

func (r *PluginAccountPut) validateStaticAccount(employee, plugin string) error {
	if IsCLIPlugin(plugin) && employee == "" {
		return Fail("cli_employee_required", 400, "请为指定员工单独连接 CLI 账号")
	}
	if err := validateAccountSelection(employee, *r); err != nil {
		return err
	}
	if r.TenantOAuth != nil {
		return Fail("invalid_plugin_credential", 400, "请从 OAuth 入口配置应用")
	}
	r.Name = strings.TrimSpace(r.Name)
	if (r.Name == "" && !IsWechatDraftPlugin(plugin)) || utf8.RuneCountInString(r.Name) > 100 || !agentUUID(r.PluginVersionID) || r.Version < 0 {
		return Fail("invalid_plugin_account", 400, "账号名称或版本无效")
	}
	if r.Secret != nil && (len(*r.Secret) > 8192 || strings.ContainsAny(*r.Secret, "\r\n\x00")) {
		return Fail("invalid_plugin_credential", 400, "插件凭据无效")
	}
	return nil
}

func (s *PluginService) PutAccount(ctx context.Context, w, a, employee, plugin string, r PluginAccountPut) (PluginAccount, error) {
	if err := r.validateStaticAccount(employee, plugin); err != nil {
		return PluginAccount{}, err
	}
	var baseline staticConnectionBaseline
	e := s.Store.WithWorkspace(ctx, w, func(t PluginTx) error { return baseline.read(ctx, s, t, w, a, employee, plugin, r) })
	p, out := baseline.definition, baseline.account
	if e != nil {
		return PluginAccount{}, e
	}
	if p.AuthType != "none" && r.Secret == nil && (out.Version == 0 || out.PluginVersionID != r.PluginVersionID || out.AuthMethod != p.AuthType) {
		return PluginAccount{}, Fail("plugin_secret_required", 400, "首次接入或切换定义版本需要重新填写凭据")
	}
	secret, e := s.accountSecret(w, out, r.Secret)
	if e != nil {
		return PluginAccount{}, e
	}
	if p.AuthType == "none" {
		secret = ""
	} else if secret == "" {
		return PluginAccount{}, Fail("plugin_secret_required", 400, "请填写账号凭据")
	}
	tools, identity, e := s.verifyStaticAccount(ctx, p, secret, &r.Name)
	if e != nil {
		return PluginAccount{}, e
	}
	if p.AuthType != "none" {
		target, err := pluginCredentialTarget(p, p.AuthType)
		if err != nil {
			return PluginAccount{}, err
		}
		out.Target = target
	}
	out.Credential, e = s.encryptAccount(w, out, secret)
	if e != nil {
		return PluginAccount{}, e
	}
	out.PluginVersionID = r.PluginVersionID
	out.AuthMethod = p.AuthType
	if identity == "" && r.Secret == nil {
		identity = out.ExternalAccount
	}
	out.GrantedScopes, out.ExternalAccount, out.OAuthAppPin, out.ExpiresAt = "", identity, "", nil
	out.Source = "workspace"
	if employee != "" {
		out.Source = "agent"
	}
	out.Name = r.Name
	out.Version++
	out.Enabled = true
	out.Validated = true
	out.Tools = tools
	out.ValidatedAt = time.Now().UTC()
	e = s.Store.WithWorkspace(ctx, w, func(t PluginTx) error {
		return baseline.save(ctx, t, a, employee, plugin, r, &out)
	})
	if e == nil && IsCLIPlugin(plugin) {
		s.cliTokens.invalidate(w, employee, plugin)
	}
	return out, e
}

func (b staticConnectionBaseline) save(ctx context.Context, t PluginTx, actor, employee, plugin string, r PluginAccountPut, out *PluginAccount) error {
	if e := AuthorizeEmployee(ctx, t, actor, employee); e != nil {
		return e
	}
	if e := connectionOwner(ctx, t, employee); e != nil {
		return e
	}
	cur, e := t.Get(ctx, plugin)
	if e != nil {
		return e
	}
	if !cur.Enabled || cur.Version != b.currentVersion {
		return Fail("plugin_version_conflict", 409, "探测期间插件已更新，请重试")
	}
	if b.legacy != nil {
		cur, err := t.Account(ctx, employee, plugin, b.legacy.PluginVersionID)
		if err != nil {
			return err
		}
		if cur.Version != b.legacy.Version {
			return Fail("plugin_version_conflict", 409, "原账号已变更")
		}
	}
	if out.AuthorizationID != "" {
		prior, err := t.Account(ctx, employee, plugin, out.PluginVersionID, r.AuthorizationID)
		if err != nil {
			return err
		}
		if prior.AuthorizationID != out.AuthorizationID || prior.Version != out.Version-1 || prior.CredentialRevision != b.account.CredentialRevision {
			return Fail("plugin_version_conflict", 409, "原账号已变更")
		}
	}
	if err := t.SaveAccount(ctx, *out, r.Version == 0 || b.legacy != nil); err != nil {
		return err
	}
	if employee != "" {
		if out.AuthMethod != "none" {
			out.AuthorizationID = out.CredentialID()
			out.ReplacementID = ""
		}
		_, err := t.SetSource(ctx, employee, plugin, actor, "agent", &b.sourceRevision)
		return err
	}
	// Return the current number of employees using this shared connection.
	// They may already be assigned when the connection is first created.
	var err error
	grant := r.AuthorizationID
	if r.CreateAuthorization {
		grant = out.CredentialID()
	}
	*out, err = t.ManagedAccount(ctx, "", plugin, out.PluginVersionID, grant)
	return err
}

func (s *PluginService) verifyStaticAccount(ctx context.Context, p Plugin, secret string, name *string) ([]MCPTool, string, error) {
	if p.CLI != nil || IsCLIPlugin(p.ID) {
		return []MCPTool{}, "", s.verifyCLI(ctx, p, secret)
	}
	if !IsWechatDraftPlugin(p.ID) || *name != "" {
		return s.probeAccountIdentity(ctx, p, secret)
	}
	var in struct {
		AppID string `json:"app_id"`
	}
	if json.Unmarshal([]byte(secret), &in) != nil || in.AppID == "" {
		return nil, "", Fail("wechat_credential_invalid", 422, "公众号 AppID 无效")
	}
	verified, err := s.verifyWechatName(ctx, p, secret, in.AppID)
	if err != nil {
		return nil, "", err
	}
	*name = verified
	tools, err := WechatDraftTools()
	return tools, "", err
}

func (s *PluginService) RevokeAccount(ctx context.Context, w, a, employee, plugin string, version int64, versions ...string) error {
	var upstream OAuthTokens
	var materialErr error
	var def Plugin
	var key string
	err := s.Store.WithWorkspace(ctx, w, func(t PluginTx) error {
		if e := AuthorizeEmployee(ctx, t, a, employee); e != nil {
			return e
		}
		p, e := t.Account(ctx, employee, plugin, firstVersion(versions), accountSelection(versions))
		if e != nil {
			return e
		}
		if p.Version != version {
			return Fail("plugin_version_conflict", 409, "账号已更新，请刷新")
		}
		versionID := p.PluginVersionID
		if p.AuthorizationID != "" && p.AuthMethod == "oauth" {
			versionID = p.CredentialVersionID
		}
		def, materialErr = t.GetVersion(ctx, plugin, versionID)
		if materialErr == nil {
			def, materialErr = def.forAuthMethod(p.AuthMethod)
			if materialErr == nil && p.Target != nil {
				var matches bool
				matches, materialErr = matchesAccountTarget(ctx, t, p, def)
				if materialErr == nil && !matches {
					materialErr = Fail("plugin_authorization_changed", 403, "插件认证目标已变更")
				}
			}
		}
		if materialErr == nil && def.AuthType == "oauth" && len(p.Credential) > 0 {
			var app githubOAuthMaterial
			key, app, materialErr = s.clientKey(ctx, t, w, &def)
			if materialErr == nil {
				var raw string
				raw, materialErr = s.accountSecret(w, p, nil)
				if materialErr == nil {
					materialErr = json.Unmarshal([]byte(raw), &upstream)
					if materialErr == nil && !app.permitsGrant(upstream.GitHubAppPin) {
						materialErr = githubOAuthReconnect()
					}
				}
			}
		}
		p.Version++
		p.Enabled = false
		p.Validated = false
		p.Credential = []byte{}
		p.Tools = []MCPTool{}
		p.ExpiresAt = nil
		return t.SaveAccount(ctx, p, false)
	})
	if err == nil && IsCLIPlugin(plugin) {
		s.cliTokens.invalidate(w, employee, plugin)
	}
	if err == nil && materialErr != nil {
		return Fail("upstream_revocation_unconfirmed", 502, "本地连接已撤销，第三方撤销结果未确认")
	}
	if err != nil || upstream.Access == "" {
		return err
	}
	transport, e := s.oauthTransport()
	if e == nil {
		var m OAuthMetadata
		m, e = transport.Discover(ctx, def)
		if e == nil && m.Revocation != "" {
			for _, token := range []string{upstream.Refresh, upstream.Access} {
				if token != "" {
					if e = transport.Revoke(ctx, m, *def.OAuth, key, token); e != nil {
						break
					}
				}
			}
		}
	}
	if e != nil {
		return Fail("upstream_revocation_unconfirmed", 502, "本地连接已撤销，第三方撤销结果未确认")
	}
	return nil
}

type staticConnectionBaseline struct {
	definition                     Plugin
	account                        PluginAccount
	currentVersion, sourceRevision int64
	legacy                         *PluginAccount
}

func (b *staticConnectionBaseline) read(ctx context.Context, s *PluginService, t PluginTx, w, a, employee, plugin string, r PluginAccountPut) error {
	if e := AuthorizeEmployee(ctx, t, a, employee); e != nil {
		return e
	}
	if e := connectionOwner(ctx, t, employee); e != nil {
		return e
	}
	current, e := t.Get(ctx, plugin)
	if e != nil {
		return e
	}
	if !current.Enabled {
		return Fail("plugin_disabled", 409, "插件已停用")
	}
	if employee != "" {
		src, err := t.Source(ctx, employee, plugin)
		if err != nil {
			return err
		}
		b.sourceRevision = src.Revision
	}
	b.currentVersion = current.Version
	b.definition, e = t.GetVersion(ctx, plugin, r.PluginVersionID)
	if e != nil {
		return e
	}
	if r.CreateAuthorization {
		b.account = PluginAccount{ID: NewID(), PluginID: plugin, Named: true}
		e = nil
	} else {
		b.account, e = t.Account(ctx, employee, plugin, r.PluginVersionID, r.AuthorizationID)
	}
	if errors.Is(e, ErrWorkspaceMissing) && r.AuthorizationID == "" {
		b.account = PluginAccount{ID: NewID(), AgentID: employee, PluginID: plugin, Tools: []MCPTool{}}
		if employee != "" && r.Version > 0 {
			existing, err := t.Account(ctx, employee, plugin, "")
			if err != nil {
				return err
			}
			if existing.Version != r.Version {
				return Fail("plugin_version_conflict", 409, "连接已更新")
			}
			b.legacy = &existing
		}
	} else if e != nil {
		return e
	}
	if b.legacy == nil && b.account.Version != r.Version {
		return Fail("plugin_version_conflict", 409, "账号已更新，请刷新")
	}
	method := r.AuthMethod
	if method == "" {
		method = b.account.AuthMethod
		if method == "" {
			method = b.definition.DefaultAuthMethod
		}
	}
	if method == "oauth" {
		return Fail("oauth_required", 409, "请通过 OAuth 连接账号")
	}
	b.definition, e = b.definition.forAuthMethod(method)
	if e != nil {
		return e
	}
	if b.definition.AuthType == "none" {
		if r.CreateAuthorization {
			return Fail("invalid_plugin_account", 400, "免认证插件无需新建授权")
		}
		return nil
	}
	sameIdentity := r.Secret == nil
	if !sameIdentity && b.account.AuthMethod == method && b.account.Enabled {
		previous, err := s.accountSecret(w, b.account, nil)
		if err != nil {
			return err
		}
		sameIdentity = previous == *r.Secret
	}
	return prepareAccountReplacement(ctx, t, b.definition, &b.account, sameIdentity, r.Secret != nil)
}

func validateAccountSelection(employee string, r PluginAccountPut) error {
	if r.AuthorizationID != "" && (!agentUUID(r.AuthorizationID) || employee != "") ||
		r.CreateAuthorization && (employee != "" || r.Version != 0) {
		return Fail("invalid_plugin_account", 400, "业务授权选择无效")
	}
	return nil
}

func accountSelection(versions []string) string {
	if len(versions) > 1 {
		return versions[1]
	}
	return ""
}
