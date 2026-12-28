package service

import (
	"context"
	"crypto/rand"
	"crypto/sha256"
	"crypto/subtle"
	"encoding/base64"
	"net/url"
	"strings"
	"time"
)

const (
	OAuthProviderGoogle      = "google"
	OAuthProviderGitHub      = "github"
	OAuthPurposeLogin        = "login"
	OAuthPurposeBind         = "bind"
	SocialOAuthAttemptTTL    = 10 * time.Minute
	SocialOAuthVerifiedGrace = 2 * time.Minute
	defaultGoogleAuthorize   = "https://accounts.google.com/o/oauth2/v2/auth"
	defaultGitHubAuthorize   = "https://github.com/login/oauth/authorize"
)

type SocialOAuthProfile struct {
	ProviderUserID string
	Email          string
	EmailVerified  bool
	Login          string
	DisplayName    string
	AvatarURL      string
}

type SocialOAuthAttempt struct {
	ID               string
	Provider         string
	Purpose          string
	StateHash        string
	ClientSecretHash string
	PKCEVerifier     string
	ActorID          string
	SessionHash      string
	ReferralCode     string
	ClientID         string
	AppPin           string
	Status           string
	ProviderUserID   string
	Email            string
	EmailVerified    bool
	Login            string
	DisplayName      string
	AvatarURL        string
	ErrorCode        string
	ErrorMessage     string
	ExpiresAt        time.Time
	VerifiedAt       *time.Time
	CompletedAt      *time.Time
}

type SocialOAuthStartResult struct {
	AttemptID     string    `json:"attempt_id"`
	AttemptSecret string    `json:"attempt_secret"`
	Provider      string    `json:"provider"`
	AuthorizeURL  string    `json:"authorize_url"`
	ExpiresAt     time.Time `json:"expires_at"`
}

type SocialOAuthBindingItem struct {
	Provider      string     `json:"provider"`
	Enabled       bool       `json:"enabled"`
	Bound         bool       `json:"bound"`
	CanUnbind     bool       `json:"can_unbind"`
	Email         string     `json:"email,omitempty"`
	EmailVerified bool       `json:"email_verified,omitempty"`
	Login         string     `json:"login,omitempty"`
	DisplayName   string     `json:"display_name,omitempty"`
	AvatarURL     string     `json:"avatar_url,omitempty"`
	BoundAt       *time.Time `json:"bound_at,omitempty"`
}

type SocialOAuthBindingsStatus struct {
	HasEmail      bool                   `json:"has_email"`
	Email         string                 `json:"email,omitempty"`
	EmailVerified bool                   `json:"email_verified"`
	HasPassword   bool                   `json:"has_password"`
	HasPhone      bool                   `json:"has_phone"`
	PhoneVerified bool                   `json:"phone_verified"`
	Google        SocialOAuthBindingItem `json:"google"`
	GitHub        SocialOAuthBindingItem `json:"github"`
}

type SocialOAuthCompleteResult struct {
	Status       string                  `json:"status"`
	Provider     string                  `json:"provider"`
	Purpose      string                  `json:"purpose,omitempty"`
	IsNewUser    *bool                   `json:"is_new_user,omitempty"`
	User         *Account                `json:"user,omitempty"`
	Binding      *SocialOAuthBindingItem `json:"binding,omitempty"`
	SessionToken string                  `json:"-"`
}

type SocialOAuthCallbackResult struct {
	AttemptID    string
	Provider     string
	Purpose      string
	OK           bool
	ErrorCode    string
	ErrorMessage string
}

type SocialOAuthProvider interface {
	ExchangeCode(ctx context.Context, clientID, clientSecret, code, redirectURI, pkceVerifier string) (SocialOAuthProfile, error)
}

type SocialOAuthLoginOutcome struct {
	Account   Account
	IsNewUser bool
}

type SocialOAuthStore interface {
	Allow(context.Context, string, int, time.Duration) error
	HasSocialIdentity(context.Context, string, string) (bool, error)
	CreateAttempt(context.Context, SocialOAuthAttempt) error
	FindPendingAttemptByState(context.Context, string, string) (SocialOAuthAttempt, error)
	MarkAttemptVerified(context.Context, string, string, SocialOAuthProfile, time.Time) (bool, error)
	MarkAttemptFailed(context.Context, string, string, string) error
	CompleteAttempt(context.Context, string, func(SocialOAuthAttemptTx) (SocialOAuthCompleteResult, error)) (SocialOAuthCompleteResult, error)
	ReadBindings(context.Context, string) (SocialOAuthBindingsStatus, error)
	UnbindIdentity(context.Context, string, string) error
}

type SocialOAuthAttemptTx interface {
	Attempt() SocialOAuthAttempt
	AppEnabledAndPinned(context.Context, string, string, string) (bool, error)
	LoginOrRegister(ctx context.Context, provider string, profile SocialOAuthProfile, displayName string, accountEmail string, workspace Workspace, tokenHash string, expiry time.Time, referralCode string, requireLegalConsent func() error) (SocialOAuthLoginOutcome, error)
	BindIdentity(ctx context.Context, actorID, provider string, profile SocialOAuthProfile) (SocialOAuthBindingItem, error)
	MarkAttemptCompleted(context.Context, time.Time) error
}

type SocialOAuthService struct {
	Store              SocialOAuthStore
	OAuthApps          *OAuthAppService
	GoogleProvider     SocialOAuthProvider
	GitHubProvider     SocialOAuthProvider
	ReadLegalPolicy    func(context.Context) (LegalConsentPolicy, error)
	GoogleAuthorizeURL string
	GitHubAuthorizeURL string
	Now                func() time.Time
}

func ValidSocialOAuthProvider(provider string) bool {
	return provider == OAuthProviderGoogle || provider == OAuthProviderGitHub
}

func socialProviderDisplayName(provider string) string {
	if provider == OAuthProviderGitHub {
		return "GitHub"
	}
	return "Google"
}

func (s *SocialOAuthService) now() time.Time {
	if s.Now != nil {
		return s.Now().UTC()
	}
	return time.Now().UTC()
}

func (s *SocialOAuthService) providerClient(provider string) SocialOAuthProvider {
	switch provider {
	case OAuthProviderGoogle:
		return s.GoogleProvider
	case OAuthProviderGitHub:
		return s.GitHubProvider
	default:
		return nil
	}
}

func (s *SocialOAuthService) authorizeBase(provider string) string {
	switch provider {
	case OAuthProviderGoogle:
		if base := strings.TrimSpace(s.GoogleAuthorizeURL); base != "" {
			return base
		}
		return defaultGoogleAuthorize
	case OAuthProviderGitHub:
		if base := strings.TrimSpace(s.GitHubAuthorizeURL); base != "" {
			return base
		}
		return defaultGitHubAuthorize
	default:
		return ""
	}
}

func (s *SocialOAuthService) Enabled(ctx context.Context, provider string) (bool, error) {
	if s.OAuthApps == nil || !ValidSocialOAuthProvider(provider) {
		return false, nil
	}
	return s.OAuthApps.SocialEnabled(ctx, provider)
}

func newPKCEVerifier() (string, error) {
	b := make([]byte, 32)
	if _, err := rand.Read(b); err != nil {
		return "", err
	}
	return base64.RawURLEncoding.EncodeToString(b), nil
}

func pkceS256Challenge(verifier string) string {
	sum := sha256.Sum256([]byte(verifier))
	return base64.RawURLEncoding.EncodeToString(sum[:])
}

func (s *SocialOAuthService) Start(ctx context.Context, provider, purpose, actorID, sessionToken, referralCode, source string) (SocialOAuthStartResult, error) {
	provider = strings.ToLower(strings.TrimSpace(provider))
	if !ValidSocialOAuthProvider(provider) {
		return SocialOAuthStartResult{}, Fail("invalid_oauth_provider", 400, "不支持的第三方登录方式")
	}
	purpose = strings.TrimSpace(purpose)
	if purpose == "" {
		purpose = OAuthPurposeLogin
	}
	if purpose != OAuthPurposeLogin && purpose != OAuthPurposeBind {
		return SocialOAuthStartResult{}, Fail("invalid_purpose", 400, "授权用途无效")
	}
	referralCode = strings.TrimSpace(referralCode)
	if len(referralCode) > 128 {
		return SocialOAuthStartResult{}, Fail("invalid_request", 400, "邀请码无效")
	}
	label := socialProviderDisplayName(provider)
	if purpose == OAuthPurposeBind {
		if actorID == "" || sessionToken == "" {
			return SocialOAuthStartResult{}, Fail("unauthenticated", 401, "请先登录")
		}
		if referralCode != "" {
			return SocialOAuthStartResult{}, Fail("invalid_request", 400, "绑定账号不接受邀请码")
		}
		if err := s.Store.Allow(ctx, "social-bind:"+provider+":"+HashToken(actorID), 20, 15*time.Minute); err != nil {
			return SocialOAuthStartResult{}, err
		}
		bound, err := s.Store.HasSocialIdentity(ctx, actorID, provider)
		if err != nil {
			return SocialOAuthStartResult{}, err
		}
		if bound {
			return SocialOAuthStartResult{}, Fail("oauth_already_bound", 409, "当前账号已绑定 "+label+"，如需更换请先解绑")
		}
	} else {
		actorID = ""
		sessionToken = ""
	}
	if err := s.Store.Allow(ctx, "social-start-ip:"+HashToken(source), 40, 15*time.Minute); err != nil {
		return SocialOAuthStartResult{}, err
	}
	if s.OAuthApps == nil {
		return SocialOAuthStartResult{}, Fail("oauth_login_disabled", 403, "当前部署未启用 "+label+" 登录")
	}
	rt, err := s.OAuthApps.SocialRuntime(ctx, provider)
	if err != nil {
		return SocialOAuthStartResult{}, err
	}
	if !rt.Enabled {
		return SocialOAuthStartResult{}, Fail("oauth_login_disabled", 403, "当前部署未启用 "+label+" 登录")
	}

	attemptID := NewID()
	state, err := newToken()
	if err != nil {
		return SocialOAuthStartResult{}, err
	}
	secret, err := newToken()
	if err != nil {
		return SocialOAuthStartResult{}, err
	}
	pkceVerifier := ""
	if provider == OAuthProviderGoogle {
		pkceVerifier, err = newPKCEVerifier()
		if err != nil {
			return SocialOAuthStartResult{}, err
		}
	}
	expiresAt := s.now().Add(SocialOAuthAttemptTTL)
	sessionHash := ""
	if sessionToken != "" {
		sessionHash = HashToken(sessionToken)
	}
	attempt := SocialOAuthAttempt{
		ID:               attemptID,
		Provider:         provider,
		Purpose:          purpose,
		StateHash:        HashToken(state),
		ClientSecretHash: HashToken(secret),
		PKCEVerifier:     pkceVerifier,
		ActorID:          actorID,
		SessionHash:      sessionHash,
		ReferralCode:     referralCode,
		ClientID:         rt.ClientID,
		AppPin:           rt.AppPin,
		Status:           "pending",
		ExpiresAt:        expiresAt,
	}
	if err = s.Store.CreateAttempt(ctx, attempt); err != nil {
		return SocialOAuthStartResult{}, err
	}

	return SocialOAuthStartResult{
		AttemptID:     attemptID,
		AttemptSecret: secret,
		Provider:      provider,
		AuthorizeURL:  s.buildAuthorizeURL(provider, rt.ClientID, rt.RedirectURI, state, pkceVerifier),
		ExpiresAt:     expiresAt,
	}, nil
}

func (s *SocialOAuthService) buildAuthorizeURL(provider, clientID, redirectURI, state, pkceVerifier string) string {
	q := url.Values{}
	q.Set("client_id", clientID)
	q.Set("redirect_uri", redirectURI)
	q.Set("state", state)
	if provider == OAuthProviderGoogle {
		q.Set("response_type", "code")
		q.Set("scope", "openid email profile")
		q.Set("prompt", "select_account")
		if pkceVerifier != "" {
			q.Set("code_challenge", pkceS256Challenge(pkceVerifier))
			q.Set("code_challenge_method", "S256")
		}
	} else {
		q.Set("scope", "read:user user:email")
	}
	return s.authorizeBase(provider) + "?" + q.Encode()
}

func (s *SocialOAuthService) markFailedBestEffort(ctx context.Context, attemptID, code, msg string) {
	_ = s.Store.MarkAttemptFailed(ctx, attemptID, code, msg) //nolint:errcheck // Best-effort failure marker; callback still renders the bridge page.
}

func (s *SocialOAuthService) HandleCallback(ctx context.Context, provider, state, code, oauthErr string) SocialOAuthCallbackResult {
	provider = strings.ToLower(strings.TrimSpace(provider))
	state = strings.TrimSpace(state)
	code = strings.TrimSpace(code)
	oauthErr = strings.TrimSpace(oauthErr)
	label := socialProviderDisplayName(provider)
	if !ValidSocialOAuthProvider(provider) || state == "" {
		return SocialOAuthCallbackResult{Provider: provider, ErrorCode: "invalid_oauth_state", ErrorMessage: label + " 回调参数缺失，请重新发起登录"}
	}
	attempt, err := s.Store.FindPendingAttemptByState(ctx, provider, HashToken(state))
	if err != nil {
		return SocialOAuthCallbackResult{Provider: provider, ErrorCode: "oauth_auth_not_found", ErrorMessage: label + " 授权会话无效或已过期，请重新尝试"}
	}
	res := SocialOAuthCallbackResult{AttemptID: attempt.ID, Provider: provider, Purpose: attempt.Purpose}
	if !s.now().Before(attempt.ExpiresAt) {
		s.markFailedBestEffort(ctx, attempt.ID, "oauth_auth_expired", label+" 授权已过期，请重新发起登录")
		res.ErrorCode = "oauth_auth_expired"
		res.ErrorMessage = label + " 授权已过期，请重新发起登录"
		return res
	}
	if oauthErr != "" {
		if strings.EqualFold(oauthErr, "access_denied") {
			s.markFailedBestEffort(ctx, attempt.ID, "oauth_auth_cancelled", label+" 授权已取消")
			res.ErrorCode = "oauth_auth_cancelled"
			res.ErrorMessage = label + " 授权已取消"
			return res
		}
		s.markFailedBestEffort(ctx, attempt.ID, "oauth_exchange_failed", label+" 授权失败，请重新尝试")
		res.ErrorCode = "oauth_exchange_failed"
		res.ErrorMessage = label + " 授权失败，请重新尝试"
		return res
	}
	if code == "" {
		s.markFailedBestEffort(ctx, attempt.ID, "oauth_auth_cancelled", label+" 授权已取消")
		res.ErrorCode = "oauth_auth_cancelled"
		res.ErrorMessage = label + " 授权已取消"
		return res
	}
	client := s.providerClient(provider)
	if s.OAuthApps == nil || client == nil {
		s.markFailedBestEffort(ctx, attempt.ID, "oauth_login_disabled", "当前部署未启用 "+label+" 登录")
		res.ErrorCode = "oauth_login_disabled"
		res.ErrorMessage = "当前部署未启用 " + label + " 登录"
		return res
	}
	rt, err := s.OAuthApps.SocialRuntime(ctx, provider)
	if err != nil || !rt.Enabled || rt.ClientID != attempt.ClientID || rt.AppPin != attempt.AppPin {
		s.markFailedBestEffort(ctx, attempt.ID, "oauth_client_changed", label+" 登录配置已变更，请重新尝试")
		res.ErrorCode = "oauth_client_changed"
		res.ErrorMessage = label + " 登录配置已变更，请重新尝试"
		return res
	}

	profile, err := client.ExchangeCode(ctx, rt.ClientID, rt.ClientSecret, code, rt.RedirectURI, attempt.PKCEVerifier)
	if err != nil {
		codeStr, msg := extractServiceError(err, "oauth_exchange_failed", label+" 登录校验失败，请重新尝试")
		s.markFailedBestEffort(ctx, attempt.ID, codeStr, msg)
		res.ErrorCode = codeStr
		res.ErrorMessage = msg
		return res
	}
	if strings.TrimSpace(profile.ProviderUserID) == "" {
		s.markFailedBestEffort(ctx, attempt.ID, "oauth_exchange_failed", label+" 返回的身份信息不完整，请重新尝试")
		res.ErrorCode = "oauth_exchange_failed"
		res.ErrorMessage = label + " 返回的身份信息不完整，请重新尝试"
		return res
	}

	ok, err := s.Store.MarkAttemptVerified(ctx, attempt.ID, attempt.AppPin, profile, s.now())
	if err != nil || !ok {
		res.ErrorCode = "oauth_auth_expired"
		res.ErrorMessage = label + " 授权会话已失效，请重新尝试"
		return res
	}
	res.OK = true
	return res
}

func (s *SocialOAuthService) Complete(ctx context.Context, provider, attemptID, attemptSecret, actorID, sessionToken string, agreementsAccepted bool, source string) (SocialOAuthCompleteResult, error) {
	provider = strings.ToLower(strings.TrimSpace(provider))
	if !ValidSocialOAuthProvider(provider) {
		return SocialOAuthCompleteResult{}, Fail("invalid_oauth_provider", 400, "不支持的第三方登录方式")
	}
	attemptID = strings.TrimSpace(attemptID)
	attemptSecret = strings.TrimSpace(attemptSecret)
	if attemptID == "" || len(attemptSecret) < 32 || len(attemptSecret) > 128 {
		return SocialOAuthCompleteResult{}, Fail("invalid_request", 400, "第三方登录凭据无效")
	}
	if err := s.Store.Allow(ctx, "social-complete-ip:"+HashToken(source), 120, 15*time.Minute); err != nil {
		return SocialOAuthCompleteResult{}, err
	}
	label := socialProviderDisplayName(provider)
	secretHash := HashToken(attemptSecret)
	sessionHash := ""
	if sessionToken != "" {
		sessionHash = HashToken(sessionToken)
	}
	now := s.now()
	return s.Store.CompleteAttempt(ctx, attemptID, func(tx SocialOAuthAttemptTx) (SocialOAuthCompleteResult, error) {
		a := tx.Attempt()
		if a.Provider != provider || subtle.ConstantTimeCompare([]byte(secretHash), []byte(a.ClientSecretHash)) != 1 {
			return SocialOAuthCompleteResult{}, Fail("oauth_auth_not_found", 404, label+" 授权会话不存在或已失效")
		}
		if a.Purpose == OAuthPurposeBind {
			if actorID == "" || sessionHash == "" {
				return SocialOAuthCompleteResult{}, Fail("unauthenticated", 401, "请先登录")
			}
			if a.ActorID != actorID || subtle.ConstantTimeCompare([]byte(sessionHash), []byte(a.SessionHash)) != 1 {
				return SocialOAuthCompleteResult{}, Fail("oauth_auth_forbidden", 403, label+" 绑定会话与当前登录账号不匹配")
			}
		}
		switch a.Status {
		case "pending":
			if !now.Before(a.ExpiresAt) {
				return SocialOAuthCompleteResult{}, Fail("oauth_auth_expired", 410, label+" 授权已过期，请重新发起")
			}
			return SocialOAuthCompleteResult{Status: "pending", Provider: provider, Purpose: a.Purpose}, nil
		case "completed":
			return SocialOAuthCompleteResult{}, Fail("oauth_auth_consumed", 410, "本次 "+label+" 授权已完成，请勿重复提交")
		case "failed":
			code := a.ErrorCode
			if code == "" {
				code = "oauth_exchange_failed"
			}
			msg := a.ErrorMessage
			if msg == "" {
				msg = label + " 登录失败，请重新尝试"
			}
			return SocialOAuthCompleteResult{}, Fail(code, socialFailedHTTPStatus(code), msg)
		case "verified":
			deadline := a.ExpiresAt
			if a.VerifiedAt != nil {
				if grace := a.VerifiedAt.Add(SocialOAuthVerifiedGrace); grace.After(deadline) {
					deadline = grace
				}
			}
			if !now.Before(deadline) {
				return SocialOAuthCompleteResult{}, Fail("oauth_auth_expired", 410, label+" 授权已过期，请重新发起")
			}
			return s.finalizeVerified(ctx, tx, a, agreementsAccepted, now)
		default:
			return SocialOAuthCompleteResult{}, Fail("oauth_auth_not_found", 404, label+" 授权会话状态异常")
		}
	})
}

func (s *SocialOAuthService) finalizeVerified(ctx context.Context, tx SocialOAuthAttemptTx, a SocialOAuthAttempt, agreementsAccepted bool, now time.Time) (SocialOAuthCompleteResult, error) {
	label := socialProviderDisplayName(a.Provider)
	pinned, err := tx.AppEnabledAndPinned(ctx, a.Provider, a.ClientID, a.AppPin)
	if err != nil {
		return SocialOAuthCompleteResult{}, err
	}
	if !pinned {
		return SocialOAuthCompleteResult{}, Fail("oauth_client_changed", 409, label+" 登录配置已变更，请重新尝试")
	}
	profile := SocialOAuthProfile{
		ProviderUserID: a.ProviderUserID,
		Email:          a.Email,
		EmailVerified:  a.EmailVerified,
		Login:          a.Login,
		DisplayName:    a.DisplayName,
		AvatarURL:      a.AvatarURL,
	}
	if a.Purpose == OAuthPurposeBind {
		binding, err := tx.BindIdentity(ctx, a.ActorID, a.Provider, profile)
		if err != nil {
			return SocialOAuthCompleteResult{}, err
		}
		binding.Enabled = true
		if err = tx.MarkAttemptCompleted(ctx, now); err != nil {
			return SocialOAuthCompleteResult{}, err
		}
		return SocialOAuthCompleteResult{
			Status:   "completed",
			Provider: a.Provider,
			Purpose:  OAuthPurposeBind,
			Binding:  &binding,
		}, nil
	}

	rawToken, err := newToken()
	if err != nil {
		return SocialOAuthCompleteResult{}, err
	}
	accountEmail := ""
	if profile.EmailVerified && profile.Email != "" {
		if normalized, normErr := NormalizeEmail(profile.Email); normErr == nil {
			if a.Provider != OAuthProviderGitHub || !strings.HasSuffix(normalized, "@users.noreply.github.com") {
				accountEmail = normalized
			}
		}
	}
	displayName := resolveSocialDisplayName(a.Provider, profile, accountEmail)
	requireConsent := func() error {
		if s.ReadLegalPolicy == nil {
			return nil
		}
		policy, pErr := s.ReadLegalPolicy(ctx)
		if pErr != nil {
			return pErr
		}
		if policy.Required && !agreementsAccepted {
			return Fail("agreements_acceptance_required", 400, "请先阅读并同意相关协议后再完成 "+label+" 注册")
		}
		return nil
	}
	outcome, err := tx.LoginOrRegister(ctx, a.Provider, profile, displayName, accountEmail, personalWorkspace(displayName), HashToken(rawToken), now.Add(30*24*time.Hour), a.ReferralCode, requireConsent)
	if err != nil {
		return SocialOAuthCompleteResult{}, err
	}
	if err = tx.MarkAttemptCompleted(ctx, now); err != nil {
		return SocialOAuthCompleteResult{}, err
	}
	isNew := outcome.IsNewUser
	user := outcome.Account
	return SocialOAuthCompleteResult{
		Status:       "completed",
		Provider:     a.Provider,
		Purpose:      OAuthPurposeLogin,
		IsNewUser:    &isNew,
		User:         &user,
		SessionToken: rawToken,
	}, nil
}

func resolveSocialDisplayName(provider string, profile SocialOAuthProfile, accountEmail string) string {
	candidates := []string{profile.DisplayName, profile.Login}
	if local, _, ok := strings.Cut(accountEmail, "@"); ok {
		candidates = append(candidates, local)
	}
	for _, raw := range candidates {
		clean := strings.TrimSpace(raw)
		if clean == "" {
			continue
		}
		runes := []rune(clean)
		if len(runes) > 100 {
			clean = strings.TrimSpace(string(runes[:100]))
		}
		if clean != "" {
			return clean
		}
	}
	if provider == OAuthProviderGitHub {
		return "GitHub User"
	}
	return "Google User"
}

func (s *SocialOAuthService) Bindings(ctx context.Context, actorID string) (SocialOAuthBindingsStatus, error) {
	status, err := s.Store.ReadBindings(ctx, actorID)
	if err != nil {
		return SocialOAuthBindingsStatus{}, err
	}
	googleEnabled, err := s.Enabled(ctx, OAuthProviderGoogle)
	if err != nil {
		return SocialOAuthBindingsStatus{}, err
	}
	githubEnabled, err := s.Enabled(ctx, OAuthProviderGitHub)
	if err != nil {
		return SocialOAuthBindingsStatus{}, err
	}
	status.Google.Enabled = googleEnabled
	status.GitHub.Enabled = githubEnabled
	return status, nil
}

func (s *SocialOAuthService) Unbind(ctx context.Context, provider, actorID string) error {
	provider = strings.ToLower(strings.TrimSpace(provider))
	if !ValidSocialOAuthProvider(provider) {
		return Fail("invalid_oauth_provider", 400, "不支持的第三方登录方式")
	}
	return s.Store.UnbindIdentity(ctx, actorID, provider)
}

func socialFailedHTTPStatus(code string) int {
	switch code {
	case "oauth_auth_cancelled", "oauth_code_invalid", "invalid_oauth_state":
		return 400
	case "oauth_login_disabled":
		return 403
	case "oauth_client_changed", "oauth_already_bound", "oauth_identity_in_use", "oauth_email_account_exists":
		return 409
	case "oauth_auth_expired", "oauth_auth_consumed":
		return 410
	default:
		return 502
	}
}
