package service

import (
	"context"
	"crypto/aes"
	"crypto/cipher"
	"crypto/rand"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"strings"
)

const (
	githubOAuthAAD = "kiko:oauth-app:plugin/github:v1"
	wechatOAuthAAD = "kiko:oauth-app:auth/wechat:v1"
)

type OAuthAppConfig struct {
	Version        int64
	Enabled        bool
	ClientID       string
	Ciphertext     []byte
	LegacyGrantPin string
}

type OAuthAppStatus struct {
	Provider        string `json:"provider"`
	Purpose         string `json:"purpose"`
	Version         int64  `json:"version"`
	Enabled         bool   `json:"enabled"`
	ClientID        string `json:"client_id"`
	HasClientSecret bool   `json:"has_client_secret"`
	Source          string `json:"source"`
	RedirectURI     string `json:"redirect_uri"`
	CallbackDomain  string `json:"callback_domain,omitempty"`
}

type WechatOAuthRuntime struct {
	Enabled     bool
	Version     int64
	AppID       string
	AppSecret   string
	AppPin      string
	RedirectURI string
}

type OAuthAppPatch struct {
	ExpectedVersion   *int64  `json:"expected_version"`
	Enabled           *bool   `json:"enabled"`
	ClientID          *string `json:"client_id,omitempty"`
	ClientSecret      *string `json:"client_secret,omitempty"`
	ClearClientSecret bool    `json:"clear_client_secret,omitempty"`
}

type OAuthAppRepository interface {
	ReadGitHubAdmin(context.Context, string) (OAuthAppConfig, error)
	UpdateGitHubAdmin(context.Context, string, func(OAuthAppConfig) (OAuthAppConfig, error)) (OAuthAppConfig, error)
}

type WechatOAuthAppRepository interface {
	ReadWechatAdmin(context.Context, string) (OAuthAppConfig, error)
	UpdateWechatAdmin(context.Context, string, func(OAuthAppConfig) (OAuthAppConfig, error)) (OAuthAppConfig, error)
	ReadWechatRuntime(context.Context) (OAuthAppConfig, error)
}

type OAuthAppService struct {
	Store                    OAuthAppRepository
	Secret                   []byte
	RedirectURI              string
	ResolveRedirectURI       func(context.Context) (string, error)
	WechatRedirectURI        string
	ResolveWechatRedirectURI func(context.Context) (string, error)
}

func (s *OAuthAppService) GitHubStatus(ctx context.Context, actor string) (OAuthAppStatus, error) {
	c, err := s.Store.ReadGitHubAdmin(ctx, actor)
	if err != nil {
		return OAuthAppStatus{}, err
	}
	return s.status(ctx, c)
}

func (s *OAuthAppService) status(ctx context.Context, c OAuthAppConfig) (OAuthAppStatus, error) {
	redirectURI := s.RedirectURI
	if s.ResolveRedirectURI != nil {
		var err error
		redirectURI, err = s.ResolveRedirectURI(ctx)
		if err != nil {
			return OAuthAppStatus{}, err
		}
	}
	out := OAuthAppStatus{Provider: "github", Purpose: "plugin", Version: c.Version, Enabled: c.Enabled,
		ClientID: c.ClientID, HasClientSecret: len(c.Ciphertext) > 0, Source: "database", RedirectURI: redirectURI}
	if c.Version == 0 {
		out.Source = "unset"
	}
	return out, nil
}

func (s *OAuthAppService) applyGitHubPatch(c OAuthAppConfig, p OAuthAppPatch) (OAuthAppConfig, error) {
	return s.applyOAuthPatch(c, p, githubOAuthAAD, "GitHub Client ID", "请填写有效的 GitHub OAuth 应用配置")
}

func (s *OAuthAppService) UpdateGitHub(ctx context.Context, actor string, p OAuthAppPatch) (OAuthAppStatus, error) {
	c, err := s.Store.UpdateGitHubAdmin(ctx, actor, func(c OAuthAppConfig) (OAuthAppConfig, error) {
		return s.applyGitHubPatch(c, p)
	})
	if err != nil {
		return OAuthAppStatus{}, err
	}
	return s.status(ctx, c)
}

func (s *OAuthAppService) wechatStore() (WechatOAuthAppRepository, error) {
	store, ok := s.Store.(WechatOAuthAppRepository)
	if !ok {
		return nil, Fail("wechat_login_unavailable", 503, "微信登录配置服务不可用")
	}
	return store, nil
}

func (s *OAuthAppService) wechatRedirectURI(ctx context.Context) (string, error) {
	redirectURI := s.WechatRedirectURI
	if s.ResolveWechatRedirectURI != nil {
		var err error
		redirectURI, err = s.ResolveWechatRedirectURI(ctx)
		if err != nil {
			return "", err
		}
	}
	return redirectURI, nil
}

func (s *OAuthAppService) WechatStatus(ctx context.Context, actor string) (OAuthAppStatus, error) {
	store, err := s.wechatStore()
	if err != nil {
		return OAuthAppStatus{}, err
	}
	c, err := store.ReadWechatAdmin(ctx, actor)
	if err != nil {
		return OAuthAppStatus{}, err
	}
	return s.wechatStatus(ctx, c)
}

func (s *OAuthAppService) wechatStatus(ctx context.Context, c OAuthAppConfig) (OAuthAppStatus, error) {
	redirectURI, err := s.wechatRedirectURI(ctx)
	if err != nil {
		return OAuthAppStatus{}, err
	}
	out := OAuthAppStatus{
		Provider:        "wechat",
		Purpose:         "auth",
		Version:         c.Version,
		Enabled:         c.Enabled,
		ClientID:        c.ClientID,
		HasClientSecret: len(c.Ciphertext) > 0,
		Source:          "database",
		RedirectURI:     redirectURI,
		CallbackDomain:  CallbackDomainFromURI(redirectURI),
	}
	if c.Version == 0 {
		out.Source = "unset"
	}
	return out, nil
}

func (s *OAuthAppService) UpdateWechat(ctx context.Context, actor string, p OAuthAppPatch) (OAuthAppStatus, error) {
	store, err := s.wechatStore()
	if err != nil {
		return OAuthAppStatus{}, err
	}
	redirectURI, err := s.wechatRedirectURI(ctx)
	if err != nil {
		return OAuthAppStatus{}, err
	}
	c, err := store.UpdateWechatAdmin(ctx, actor, func(c OAuthAppConfig) (OAuthAppConfig, error) {
		if p.Enabled != nil && *p.Enabled && redirectURI == "" {
			return c, Fail("wechat_redirect_uri_required", 400, "请先在「平台管理」的「任务分享与附件」中配置对外访问地址后再启用微信登录")
		}
		return s.applyOAuthPatch(c, p, wechatOAuthAAD, "微信 AppID", "请填写有效的微信开放平台网站应用配置")
	})
	if err != nil {
		return OAuthAppStatus{}, err
	}
	return s.wechatStatus(ctx, c)
}

func (s *OAuthAppService) WechatEnabled(ctx context.Context) (bool, error) {
	rt, err := s.WechatRuntime(ctx)
	if err != nil {
		return false, err
	}
	return rt.Enabled, nil
}

func (s *OAuthAppService) WechatRuntime(ctx context.Context) (WechatOAuthRuntime, error) {
	store, ok := s.Store.(WechatOAuthAppRepository)
	if !ok {
		return WechatOAuthRuntime{}, nil
	}
	c, err := store.ReadWechatRuntime(ctx)
	if err != nil {
		return WechatOAuthRuntime{}, err
	}
	redirectURI, err := s.wechatRedirectURI(ctx)
	if err != nil {
		return WechatOAuthRuntime{}, err
	}
	if !c.Enabled || c.ClientID == "" || len(c.Ciphertext) == 0 || redirectURI == "" {
		return WechatOAuthRuntime{Version: c.Version, RedirectURI: redirectURI}, nil
	}
	secret, err := s.decryptWithAAD(c.Ciphertext, wechatOAuthAAD)
	if err != nil || secret == "" {
		return WechatOAuthRuntime{}, err
	}
	return WechatOAuthRuntime{
		Enabled:     true,
		Version:     c.Version,
		AppID:       c.ClientID,
		AppSecret:   secret,
		AppPin:      WechatAppPin(c.ClientID, secret),
		RedirectURI: redirectURI,
	}, nil
}

// WechatAppPin binds an in-flight WeChat login attempt to the active app credentials.
func WechatAppPin(appID, secret string) string {
	secretDigest := sha256.Sum256([]byte(secret))
	sum := sha256.Sum256([]byte("wechat-auth-pin:v1:" + appID + ":" + hex.EncodeToString(secretDigest[:])))
	return hex.EncodeToString(sum[:])
}

// VerifyWechatAppPin validates an already-read OAuthAppConfig against an attempt's pinned app ID and secret digest.
func (s *OAuthAppService) VerifyWechatAppPin(c OAuthAppConfig, expectedAppID, expectedPin string) (bool, error) {
	if !c.Enabled || c.ClientID == "" || c.ClientID != expectedAppID || len(c.Ciphertext) == 0 {
		return false, nil
	}
	secret, err := s.decryptWithAAD(c.Ciphertext, wechatOAuthAAD)
	if err != nil || secret == "" {
		return false, err
	}
	return WechatAppPin(c.ClientID, secret) == expectedPin, nil
}

func (s *OAuthAppService) applyOAuthPatch(c OAuthAppConfig, p OAuthAppPatch, aad, idLabel, invalidMsg string) (OAuthAppConfig, error) {
	invalid := func() error { return Fail("invalid_oauth_app_config", 400, invalidMsg) }
	if p.ExpectedVersion == nil || *p.ExpectedVersion < 0 || p.Enabled == nil ||
		p.ClearClientSecret && (p.ClientSecret != nil || *p.Enabled) {
		return c, invalid()
	}
	if c.Version != *p.ExpectedVersion {
		return c, Fail("oauth_app_version_conflict", 409, "OAuth 应用配置已变化，请刷新")
	}
	var secret string
	if p.ClientID != nil {
		next := strings.TrimSpace(*p.ClientID)
		if next != c.ClientID {
			c.Ciphertext = nil
			secret = ""
			if *p.Enabled && p.ClientSecret == nil {
				return c, Fail("oauth_app_client_secret_required", 400, "更换 "+idLabel+" 时必须填写新应用的密钥")
			}
		}
		c.ClientID = next
	}
	if p.ClientSecret != nil {
		secret = *p.ClientSecret
		if secret == "" || strings.TrimSpace(secret) != secret {
			return c, invalid()
		}
	}
	if len(c.ClientID) > 256 || strings.ContainsAny(c.ClientID, " \t\r\n\x00") ||
		len(secret) > 8192 || strings.ContainsAny(secret, "\r\n\x00") {
		return c, invalid()
	}
	if p.ClearClientSecret {
		c.Ciphertext = nil
	}
	if secret != "" {
		var err error
		c.Ciphertext, err = s.encryptWithAAD(secret, aad)
		if err != nil {
			return c, err
		}
	}
	c.Enabled = *p.Enabled
	if c.Enabled && (c.ClientID == "" || len(c.Ciphertext) == 0) {
		return c, invalid()
	}
	c.Version++
	return c, nil
}

func (s *OAuthAppService) aeadWithAAD(aad string) (cipher.AEAD, error) {
	if len(s.Secret) < 32 {
		return nil, errors.New("OAuth app encryption unavailable")
	}
	key := sha256.Sum256(append([]byte(aad+":"), s.Secret...))
	b, err := aes.NewCipher(key[:])
	if err != nil {
		return nil, err
	}
	return cipher.NewGCM(b)
}

func (s *OAuthAppService) encryptWithAAD(secret, aad string) ([]byte, error) {
	a, err := s.aeadWithAAD(aad)
	if err != nil {
		return nil, err
	}
	nonce := make([]byte, a.NonceSize())
	if _, err = rand.Read(nonce); err != nil {
		return nil, err
	}
	return a.Seal(nonce, nonce, []byte(secret), []byte(aad)), nil
}

func (s *OAuthAppService) decryptWithAAD(raw []byte, aad string) (string, error) {
	a, err := s.aeadWithAAD(aad)
	if err != nil {
		return "", err
	}
	if len(raw) < a.NonceSize() {
		return "", errors.New("invalid OAuth app ciphertext")
	}
	value, err := a.Open(nil, raw[:a.NonceSize()], raw[a.NonceSize():], []byte(aad))
	if err != nil {
		return "", errors.New("OAuth app credential authentication failed")
	}
	return string(value), nil
}

func (s *OAuthAppService) decrypt(raw []byte) (string, error) {
	return s.decryptWithAAD(raw, githubOAuthAAD)
}
