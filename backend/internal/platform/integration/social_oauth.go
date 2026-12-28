package integration

import (
	"context"
	"encoding/json"
	"io"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"time"
	"unicode"

	"github.com/unrealm-ai/kikonow/backend/internal/platform/service"
)

const (
	defaultGoogleTokenURL    = "https://oauth2.googleapis.com/token"
	defaultGoogleUserInfoURL = "https://openidconnect.googleapis.com/v1/userinfo"
	defaultGitHubTokenURL    = "https://github.com/login/oauth/access_token"
	defaultGitHubAPIBase     = "https://api.github.com"
)

// GoogleOAuthClient exchanges Google OAuth 2.0 / OIDC authorization codes for
// verified Google subject identities and profile metadata.
type GoogleOAuthClient struct {
	HTTP        *http.Client
	TokenURL    string
	UserInfoURL string
}

type googleTokenResponse struct {
	AccessToken      string `json:"access_token"`
	TokenType        string `json:"token_type"`
	Error            string `json:"error"`
	ErrorDescription string `json:"error_description"`
}

type googleUserInfoResponse struct {
	Sub           string `json:"sub"`
	Name          string `json:"name"`
	GivenName     string `json:"given_name"`
	FamilyName    string `json:"family_name"`
	Picture       string `json:"picture"`
	Email         string `json:"email"`
	EmailVerified bool   `json:"email_verified"`
}

func (c *GoogleOAuthClient) client() *http.Client {
	if c.HTTP != nil {
		return c.HTTP
	}
	return PublicHTTPClient(nil, 10*time.Second, 15*time.Second)
}

func (c *GoogleOAuthClient) tokenURL() string {
	if u := strings.TrimSpace(c.TokenURL); u != "" {
		return u
	}
	return defaultGoogleTokenURL
}

func (c *GoogleOAuthClient) userInfoURL() string {
	if u := strings.TrimSpace(c.UserInfoURL); u != "" {
		return u
	}
	return defaultGoogleUserInfoURL
}

func (c *GoogleOAuthClient) ExchangeCode(ctx context.Context, clientID, clientSecret, code, redirectURI, pkceVerifier string) (service.SocialOAuthProfile, error) {
	form := url.Values{}
	form.Set("grant_type", "authorization_code")
	form.Set("code", code)
	form.Set("client_id", clientID)
	form.Set("client_secret", clientSecret)
	form.Set("redirect_uri", redirectURI)
	if pkceVerifier != "" {
		form.Set("code_verifier", pkceVerifier)
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, c.tokenURL(), strings.NewReader(form.Encode()))
	if err != nil {
		return service.SocialOAuthProfile{}, service.Fail("oauth_exchange_failed", 502, "无法构建 Google 登录校验请求")
	}
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	req.Header.Set("Accept", "application/json")
	res, err := c.client().Do(req)
	if err != nil {
		return service.SocialOAuthProfile{}, service.Fail("oauth_exchange_failed", 502, "连接 Google 服务器失败，请稍后重试")
	}
	defer res.Body.Close() //nolint:errcheck // Read-only cleanup.

	var tok googleTokenResponse
	if err = json.NewDecoder(io.LimitReader(res.Body, 64<<10)).Decode(&tok); err != nil {
		return service.SocialOAuthProfile{}, service.Fail("oauth_exchange_failed", 502, "Google 登录响应格式无效，请稍后重试")
	}
	if tok.Error != "" {
		return service.SocialOAuthProfile{}, mapGoogleOAuthError(tok.Error)
	}
	accessToken := strings.TrimSpace(tok.AccessToken)
	if res.StatusCode != http.StatusOK || accessToken == "" {
		return service.SocialOAuthProfile{}, service.Fail("oauth_exchange_failed", 502, "Google 登录返回数据不完整，请重新尝试")
	}

	infoReq, err := http.NewRequestWithContext(ctx, http.MethodGet, c.userInfoURL(), nil)
	if err != nil {
		return service.SocialOAuthProfile{}, service.Fail("oauth_exchange_failed", 502, "无法构建 Google 用户信息请求")
	}
	infoReq.Header.Set("Authorization", "Bearer "+accessToken)
	infoReq.Header.Set("Accept", "application/json")
	infoRes, err := c.client().Do(infoReq)
	if err != nil {
		return service.SocialOAuthProfile{}, service.Fail("oauth_exchange_failed", 502, "获取 Google 用户信息失败，请稍后重试")
	}
	defer infoRes.Body.Close() //nolint:errcheck // Read-only cleanup.
	if infoRes.StatusCode != http.StatusOK {
		return service.SocialOAuthProfile{}, service.Fail("oauth_exchange_failed", 502, "Google 用户信息接口返回异常状态，请稍后重试")
	}
	var info googleUserInfoResponse
	if err = json.NewDecoder(io.LimitReader(infoRes.Body, 64<<10)).Decode(&info); err != nil {
		return service.SocialOAuthProfile{}, service.Fail("oauth_exchange_failed", 502, "Google 用户信息格式无效，请稍后重试")
	}
	sub := strings.TrimSpace(info.Sub)
	if sub == "" || len(sub) > 256 {
		return service.SocialOAuthProfile{}, service.Fail("oauth_exchange_failed", 502, "Google 返回的用户标识无效，请重新尝试")
	}
	email := ""
	emailVerified := false
	if info.EmailVerified {
		if normalized, normErr := service.NormalizeEmail(info.Email); normErr == nil {
			email = normalized
			emailVerified = true
		}
	}
	displayName := sanitizeSocialDisplayName(info.Name)
	if displayName == "" {
		displayName = sanitizeSocialDisplayName(strings.TrimSpace(info.GivenName + " " + info.FamilyName))
	}
	return service.SocialOAuthProfile{
		ProviderUserID: sub,
		Email:          email,
		EmailVerified:  emailVerified,
		DisplayName:    displayName,
		AvatarURL:      sanitizeGoogleAvatarURL(info.Picture),
	}, nil
}

func mapGoogleOAuthError(code string) error {
	switch strings.ToLower(strings.TrimSpace(code)) {
	case "invalid_grant":
		return service.Fail("oauth_code_invalid", 400, "Google 授权码无效或已过期，请重新登录")
	case "invalid_client", "unauthorized_client":
		return service.Fail("oauth_app_invalid", 502, "Google OAuth 应用凭据无效，请联系管理员核对 Client ID 和 Client Secret")
	default:
		return service.Fail("oauth_exchange_failed", 502, "Google 登录校验失败，请重新尝试")
	}
}

// GitHubAuthOAuthClient exchanges GitHub OAuth App authorization codes for
// verified GitHub numeric user IDs, logins, and verified non-noreply emails.
type GitHubAuthOAuthClient struct {
	HTTP     *http.Client
	TokenURL string
	APIBase  string
}

type githubAuthTokenResponse struct {
	AccessToken      string `json:"access_token"`
	TokenType        string `json:"token_type"`
	Scope            string `json:"scope"`
	Error            string `json:"error"`
	ErrorDescription string `json:"error_description"`
}

type githubAuthUserResponse struct {
	ID        int64  `json:"id"`
	Login     string `json:"login"`
	Name      string `json:"name"`
	AvatarURL string `json:"avatar_url"`
}

type githubAuthEmailItem struct {
	Email    string `json:"email"`
	Primary  bool   `json:"primary"`
	Verified bool   `json:"verified"`
}

func (c *GitHubAuthOAuthClient) client() *http.Client {
	if c.HTTP != nil {
		return c.HTTP
	}
	return PublicHTTPClient(nil, 10*time.Second, 15*time.Second)
}

func (c *GitHubAuthOAuthClient) tokenURL() string {
	if u := strings.TrimSpace(c.TokenURL); u != "" {
		return u
	}
	return defaultGitHubTokenURL
}

func (c *GitHubAuthOAuthClient) apiBase() string {
	if base := strings.TrimRight(strings.TrimSpace(c.APIBase), "/"); base != "" {
		return base
	}
	return defaultGitHubAPIBase
}

func (c *GitHubAuthOAuthClient) ExchangeCode(ctx context.Context, clientID, clientSecret, code, redirectURI, _ string) (service.SocialOAuthProfile, error) {
	form := url.Values{}
	form.Set("client_id", clientID)
	form.Set("client_secret", clientSecret)
	form.Set("code", code)
	form.Set("redirect_uri", redirectURI)
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, c.tokenURL(), strings.NewReader(form.Encode()))
	if err != nil {
		return service.SocialOAuthProfile{}, service.Fail("oauth_exchange_failed", 502, "无法构建 GitHub 登录校验请求")
	}
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	req.Header.Set("Accept", "application/json")
	req.Header.Set("User-Agent", "kikonow-auth")
	res, err := c.client().Do(req)
	if err != nil {
		return service.SocialOAuthProfile{}, service.Fail("oauth_exchange_failed", 502, "连接 GitHub 服务器失败，请稍后重试")
	}
	defer res.Body.Close() //nolint:errcheck // Read-only cleanup.

	var tok githubAuthTokenResponse
	if err = json.NewDecoder(io.LimitReader(res.Body, 64<<10)).Decode(&tok); err != nil {
		return service.SocialOAuthProfile{}, service.Fail("oauth_exchange_failed", 502, "GitHub 登录响应格式无效，请稍后重试")
	}
	if tok.Error != "" {
		return service.SocialOAuthProfile{}, mapGitHubOAuthError(tok.Error)
	}
	accessToken := strings.TrimSpace(tok.AccessToken)
	if res.StatusCode != http.StatusOK || accessToken == "" {
		return service.SocialOAuthProfile{}, service.Fail("oauth_exchange_failed", 502, "GitHub 登录返回数据不完整，请重新尝试")
	}

	var user githubAuthUserResponse
	if err = c.getGitHubJSON(ctx, "/user", accessToken, &user); err != nil {
		return service.SocialOAuthProfile{}, err
	}
	if user.ID <= 0 {
		return service.SocialOAuthProfile{}, service.Fail("oauth_exchange_failed", 502, "GitHub 返回的用户标识无效，请重新尝试")
	}

	profile := service.SocialOAuthProfile{
		ProviderUserID: strconv.FormatInt(user.ID, 10),
		Login:          sanitizeSocialDisplayName(user.Login),
		DisplayName:    sanitizeSocialDisplayName(user.Name),
		AvatarURL:      sanitizeGitHubAvatarURL(user.AvatarURL),
	}

	// Best-effort verified email lookup; GitHub users with private or noreply-only
	// addresses can still sign in without an account email.
	emailCtx, cancel := context.WithTimeout(ctx, 5*time.Second)
	defer cancel()
	var emails []githubAuthEmailItem
	if err = c.getGitHubJSON(emailCtx, "/user/emails", accessToken, &emails); err == nil {
		if email := pickVerifiedGitHubEmail(emails); email != "" {
			profile.Email = email
			profile.EmailVerified = true
		}
	}
	return profile, nil
}

func (c *GitHubAuthOAuthClient) getGitHubJSON(ctx context.Context, path, accessToken string, dst any) error {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, c.apiBase()+path, nil)
	if err != nil {
		return service.Fail("oauth_exchange_failed", 502, "无法构建 GitHub 用户信息请求")
	}
	req.Header.Set("Authorization", "Bearer "+accessToken)
	req.Header.Set("Accept", "application/vnd.github+json")
	req.Header.Set("X-GitHub-Api-Version", "2022-11-28")
	req.Header.Set("User-Agent", "kikonow-auth")
	res, err := c.client().Do(req)
	if err != nil {
		return service.Fail("oauth_exchange_failed", 502, "获取 GitHub 用户信息失败，请稍后重试")
	}
	defer res.Body.Close() //nolint:errcheck // Read-only cleanup.
	if res.StatusCode != http.StatusOK {
		return service.Fail("oauth_exchange_failed", 502, "GitHub 用户信息接口返回异常状态，请稍后重试")
	}
	if err = json.NewDecoder(io.LimitReader(res.Body, 128<<10)).Decode(dst); err != nil {
		return service.Fail("oauth_exchange_failed", 502, "GitHub 用户信息格式无效，请稍后重试")
	}
	return nil
}

func pickVerifiedGitHubEmail(items []githubAuthEmailItem) string {
	fallback := ""
	for _, item := range items {
		if !item.Verified {
			continue
		}
		normalized, err := service.NormalizeEmail(item.Email)
		if err != nil || strings.HasSuffix(normalized, "@users.noreply.github.com") {
			continue
		}
		if item.Primary {
			return normalized
		}
		if fallback == "" {
			fallback = normalized
		}
	}
	return fallback
}

func mapGitHubOAuthError(code string) error {
	switch strings.ToLower(strings.TrimSpace(code)) {
	case "bad_verification_code", "expired_token":
		return service.Fail("oauth_code_invalid", 400, "GitHub 授权码无效或已过期，请重新登录")
	case "incorrect_client_credentials", "application_suspended", "redirect_uri_mismatch":
		return service.Fail("oauth_app_invalid", 502, "GitHub 登录 OAuth 应用凭据或回调地址无效，请联系管理员核对配置")
	default:
		return service.Fail("oauth_exchange_failed", 502, "GitHub 登录校验失败，请重新尝试")
	}
}

func sanitizeSocialDisplayName(raw string) string {
	var b strings.Builder
	for _, r := range strings.TrimSpace(raw) {
		if unicode.IsControl(r) {
			continue
		}
		b.WriteRune(r)
	}
	clean := strings.TrimSpace(b.String())
	runes := []rune(clean)
	if len(runes) > 100 {
		clean = strings.TrimSpace(string(runes[:100]))
	}
	return clean
}

func sanitizeGoogleAvatarURL(raw string) string {
	return sanitizeSocialAvatarURL(raw, func(host string) bool {
		return host == "googleusercontent.com" || strings.HasSuffix(host, ".googleusercontent.com")
	})
}

func sanitizeGitHubAvatarURL(raw string) string {
	return sanitizeSocialAvatarURL(raw, func(host string) bool {
		return host == "avatars.githubusercontent.com" || strings.HasSuffix(host, ".githubusercontent.com")
	})
}

func sanitizeSocialAvatarURL(raw string, allowHost func(string) bool) string {
	value := strings.TrimSpace(raw)
	if value == "" || len(value) > 2048 {
		return ""
	}
	u, err := url.Parse(value)
	if err != nil || u.User != nil || (u.Scheme != "https" && u.Scheme != "http") {
		return ""
	}
	host := strings.ToLower(u.Hostname())
	if !allowHost(host) {
		return ""
	}
	u.Scheme = "https"
	return u.String()
}
