package service

import (
	"context"
	"crypto/subtle"
	"errors"
	"net/url"
	"strings"
	"time"
)

const (
	WechatPurposeLogin       = "login"
	WechatPurposeBind        = "bind"
	WechatAttemptTTL         = 5 * time.Minute
	WechatVerifiedGrace      = 2 * time.Minute
	DefaultWechatDisplayName = "微信用户"
	defaultWechatAuthorize   = "https://open.weixin.qq.com/connect/qrconnect"
)

type WechatProfile struct {
	OpenID    string
	UnionID   string
	Nickname  string
	AvatarURL string
}

type WechatAuthAttempt struct {
	ID               string
	Purpose          string
	StateHash        string
	ClientSecretHash string
	ActorID          string
	SessionHash      string
	ReferralCode     string
	AppID            string
	AppPin           string
	Status           string
	WechatOpenID     string
	WechatUnionID    string
	WechatNickname   string
	WechatAvatarURL  string
	ErrorCode        string
	ErrorMessage     string
	ExpiresAt        time.Time
	VerifiedAt       *time.Time
	CompletedAt      *time.Time
}

type WechatStartResult struct {
	AttemptID     string    `json:"attempt_id"`
	AttemptSecret string    `json:"attempt_secret"`
	QRURL         string    `json:"qr_url"`
	AuthorizeURL  string    `json:"authorize_url"`
	ExpiresAt     time.Time `json:"expires_at"`
}

type WechatBindingStatus struct {
	Enabled       bool       `json:"enabled"`
	Bound         bool       `json:"bound"`
	CanUnbind     bool       `json:"can_unbind"`
	HasEmail      bool       `json:"has_email"`
	Email         string     `json:"email,omitempty"`
	EmailVerified bool       `json:"email_verified"`
	HasPassword   bool       `json:"has_password"`
	Nickname      string     `json:"nickname,omitempty"`
	AvatarURL     string     `json:"avatar_url,omitempty"`
	BoundAt       *time.Time `json:"bound_at,omitempty"`
}

type WechatCompleteResult struct {
	Status       string               `json:"status"`
	IsNewUser    *bool                `json:"is_new_user,omitempty"`
	User         *Account             `json:"user,omitempty"`
	Wechat       *WechatBindingStatus `json:"wechat,omitempty"`
	SessionToken string               `json:"-"`
}

type WechatCallbackResult struct {
	AttemptID    string
	OK           bool
	ErrorCode    string
	ErrorMessage string
}

type WechatOAuthProvider interface {
	ExchangeCode(ctx context.Context, appID, appSecret, code string) (WechatProfile, error)
}

type WechatLoginOutcome struct {
	Account   Account
	IsNewUser bool
}

type WechatAuthStore interface {
	Allow(context.Context, string, int, time.Duration) error
	HasWechatIdentity(context.Context, string) (bool, error)
	CreateAttempt(context.Context, WechatAuthAttempt) error
	FindPendingAttemptByState(context.Context, string) (WechatAuthAttempt, error)
	MarkAttemptVerified(context.Context, string, string, WechatProfile, time.Time) (bool, error)
	MarkAttemptFailed(context.Context, string, string, string) error
	CompleteAttempt(context.Context, string, func(WechatAttemptTx) (WechatCompleteResult, error)) (WechatCompleteResult, error)
	ReadWechatBinding(context.Context, string) (WechatBindingStatus, error)
	UnbindWechat(context.Context, string) error
}

type WechatAttemptTx interface {
	Attempt() WechatAuthAttempt
	WechatAppEnabledAndPinned(context.Context, string, string) (bool, error)
	LoginOrRegisterWechat(ctx context.Context, appID string, profile WechatProfile, displayName string, workspace Workspace, tokenHash string, expiry time.Time, referralCode string, requireLegalConsent func() error) (WechatLoginOutcome, error)
	BindWechatIdentity(ctx context.Context, actorID, appID string, profile WechatProfile) (WechatBindingStatus, error)
	MarkAttemptCompleted(context.Context, time.Time) error
	MarkAttemptFailed(context.Context, string, string) error
}

type WechatAuthService struct {
	Store           WechatAuthStore
	OAuthApps       *OAuthAppService
	Provider        WechatOAuthProvider
	ReadLegalPolicy func(context.Context) (LegalConsentPolicy, error)
	AuthorizeBase   string
	Now             func() time.Time
}

func (s *WechatAuthService) now() time.Time {
	if s.Now != nil {
		return s.Now().UTC()
	}
	return time.Now().UTC()
}

func (s *WechatAuthService) authorizeBase() string {
	if base := strings.TrimSpace(s.AuthorizeBase); base != "" {
		return base
	}
	return defaultWechatAuthorize
}

func (s *WechatAuthService) Enabled(ctx context.Context) (bool, error) {
	if s.OAuthApps == nil {
		return false, nil
	}
	return s.OAuthApps.WechatEnabled(ctx)
}

func (s *WechatAuthService) Start(ctx context.Context, purpose, actorID, sessionToken, referralCode, source string) (WechatStartResult, error) {
	purpose = strings.TrimSpace(purpose)
	if purpose == "" {
		purpose = WechatPurposeLogin
	}
	if purpose != WechatPurposeLogin && purpose != WechatPurposeBind {
		return WechatStartResult{}, Fail("invalid_purpose", 400, "微信授权用途无效")
	}
	referralCode = strings.TrimSpace(referralCode)
	if len(referralCode) > 128 {
		return WechatStartResult{}, Fail("invalid_request", 400, "邀请码无效")
	}
	if purpose == WechatPurposeBind {
		if actorID == "" || sessionToken == "" {
			return WechatStartResult{}, Fail("unauthenticated", 401, "请先登录")
		}
		if referralCode != "" {
			return WechatStartResult{}, Fail("invalid_request", 400, "绑定微信不接受邀请码")
		}
		if err := s.Store.Allow(ctx, "wechat-bind:"+HashToken(actorID), 20, 15*time.Minute); err != nil {
			return WechatStartResult{}, err
		}
		bound, err := s.Store.HasWechatIdentity(ctx, actorID)
		if err != nil {
			return WechatStartResult{}, err
		}
		if bound {
			return WechatStartResult{}, Fail("wechat_already_bound", 409, "当前账号已绑定微信，如需更换请先解绑")
		}
	} else {
		actorID = ""
		sessionToken = ""
	}
	if err := s.Store.Allow(ctx, "wechat-start-ip:"+HashToken(source), 40, 15*time.Minute); err != nil {
		return WechatStartResult{}, err
	}
	if s.OAuthApps == nil {
		return WechatStartResult{}, Fail("wechat_login_disabled", 403, "当前部署未启用微信扫码登录")
	}
	rt, err := s.OAuthApps.WechatRuntime(ctx)
	if err != nil {
		return WechatStartResult{}, err
	}
	if !rt.Enabled {
		return WechatStartResult{}, Fail("wechat_login_disabled", 403, "当前部署未启用微信扫码登录")
	}

	attemptID := NewID()
	state, err := newToken()
	if err != nil {
		return WechatStartResult{}, err
	}
	secret, err := newToken()
	if err != nil {
		return WechatStartResult{}, err
	}
	expiresAt := s.now().Add(WechatAttemptTTL)
	sessionHash := ""
	if sessionToken != "" {
		sessionHash = HashToken(sessionToken)
	}
	attempt := WechatAuthAttempt{
		ID:               attemptID,
		Purpose:          purpose,
		StateHash:        HashToken(state),
		ClientSecretHash: HashToken(secret),
		ActorID:          actorID,
		SessionHash:      sessionHash,
		ReferralCode:     referralCode,
		AppID:            rt.AppID,
		AppPin:           rt.AppPin,
		Status:           "pending",
		ExpiresAt:        expiresAt,
	}
	if err = s.Store.CreateAttempt(ctx, attempt); err != nil {
		return WechatStartResult{}, err
	}

	return WechatStartResult{
		AttemptID:     attemptID,
		AttemptSecret: secret,
		QRURL:         s.buildWechatQRURL(rt.AppID, rt.RedirectURI, state, true),
		AuthorizeURL:  s.buildWechatQRURL(rt.AppID, rt.RedirectURI, state, false),
		ExpiresAt:     expiresAt,
	}, nil
}

func (s *WechatAuthService) buildWechatQRURL(appID, redirectURI, state string, embedded bool) string {
	q := url.Values{}
	q.Set("appid", appID)
	q.Set("redirect_uri", redirectURI)
	q.Set("response_type", "code")
	q.Set("scope", "snsapi_login")
	q.Set("state", state)
	if embedded {
		q.Set("login_type", "jssdk")
		q.Set("self_redirect", "true")
		q.Set("style", "black")
	}
	return s.authorizeBase() + "?" + q.Encode() + "#wechat_redirect"
}

func (s *WechatAuthService) markAttemptFailedBestEffort(ctx context.Context, attemptID, code, msg string) {
	_ = s.Store.MarkAttemptFailed(ctx, attemptID, code, msg) //nolint:errcheck // Best-effort failure marker; callback still renders the error page.
}

func (s *WechatAuthService) HandleCallback(ctx context.Context, state, code string) WechatCallbackResult {
	state = strings.TrimSpace(state)
	code = strings.TrimSpace(code)
	if state == "" {
		return WechatCallbackResult{ErrorCode: "invalid_wechat_state", ErrorMessage: "微信回调参数缺失，请重新扫码"}
	}
	attempt, err := s.Store.FindPendingAttemptByState(ctx, HashToken(state))
	if err != nil {
		return WechatCallbackResult{ErrorCode: "wechat_auth_not_found", ErrorMessage: "微信扫码会话无效或已过期，请刷新二维码"}
	}
	if !s.now().Before(attempt.ExpiresAt) {
		s.markAttemptFailedBestEffort(ctx, attempt.ID, "wechat_auth_expired", "微信扫码已过期，请刷新二维码")
		return WechatCallbackResult{AttemptID: attempt.ID, ErrorCode: "wechat_auth_expired", ErrorMessage: "微信扫码已过期，请刷新二维码"}
	}
	if code == "" {
		s.markAttemptFailedBestEffort(ctx, attempt.ID, "wechat_auth_cancelled", "微信授权已取消，请重新扫码")
		return WechatCallbackResult{AttemptID: attempt.ID, ErrorCode: "wechat_auth_cancelled", ErrorMessage: "微信授权已取消，请重新扫码"}
	}
	if s.OAuthApps == nil || s.Provider == nil {
		s.markAttemptFailedBestEffort(ctx, attempt.ID, "wechat_login_disabled", "当前部署未启用微信扫码登录")
		return WechatCallbackResult{AttemptID: attempt.ID, ErrorCode: "wechat_login_disabled", ErrorMessage: "当前部署未启用微信扫码登录"}
	}
	rt, err := s.OAuthApps.WechatRuntime(ctx)
	if err != nil || !rt.Enabled || rt.AppID != attempt.AppID || rt.AppPin != attempt.AppPin {
		s.markAttemptFailedBestEffort(ctx, attempt.ID, "oauth_client_changed", "微信登录配置已变更，请刷新二维码重试")
		return WechatCallbackResult{AttemptID: attempt.ID, ErrorCode: "oauth_client_changed", ErrorMessage: "微信登录配置已变更，请刷新二维码重试"}
	}

	profile, err := s.Provider.ExchangeCode(ctx, rt.AppID, rt.AppSecret, code)
	if err != nil {
		codeStr, msg := extractServiceError(err, "wechat_exchange_failed", "微信登录校验失败，请刷新二维码重试")
		s.markAttemptFailedBestEffort(ctx, attempt.ID, codeStr, msg)
		return WechatCallbackResult{AttemptID: attempt.ID, ErrorCode: codeStr, ErrorMessage: msg}
	}

	ok, err := s.Store.MarkAttemptVerified(ctx, attempt.ID, attempt.AppPin, profile, s.now())
	if err != nil || !ok {
		return WechatCallbackResult{AttemptID: attempt.ID, ErrorCode: "wechat_auth_expired", ErrorMessage: "微信扫码会话已失效，请刷新二维码"}
	}
	return WechatCallbackResult{AttemptID: attempt.ID, OK: true}
}

func (s *WechatAuthService) Complete(ctx context.Context, attemptID, attemptSecret, actorID, sessionToken string, agreementsAccepted bool, source string) (WechatCompleteResult, error) {
	attemptID = strings.TrimSpace(attemptID)
	attemptSecret = strings.TrimSpace(attemptSecret)
	if attemptID == "" || len(attemptSecret) < 32 || len(attemptSecret) > 128 {
		return WechatCompleteResult{}, Fail("invalid_request", 400, "微信登录凭据无效")
	}
	if err := s.Store.Allow(ctx, "wechat-complete-ip:"+HashToken(source), 360, 15*time.Minute); err != nil {
		return WechatCompleteResult{}, err
	}
	secretHash := HashToken(attemptSecret)
	sessionHash := ""
	if sessionToken != "" {
		sessionHash = HashToken(sessionToken)
	}
	now := s.now()
	return s.Store.CompleteAttempt(ctx, attemptID, func(tx WechatAttemptTx) (WechatCompleteResult, error) {
		a := tx.Attempt()
		if subtle.ConstantTimeCompare([]byte(secretHash), []byte(a.ClientSecretHash)) != 1 {
			return WechatCompleteResult{}, Fail("wechat_auth_not_found", 404, "微信扫码会话不存在或已失效")
		}
		if a.Purpose == WechatPurposeBind {
			if actorID == "" || sessionHash == "" {
				return WechatCompleteResult{}, Fail("unauthenticated", 401, "请先登录")
			}
			if a.ActorID != actorID || subtle.ConstantTimeCompare([]byte(sessionHash), []byte(a.SessionHash)) != 1 {
				return WechatCompleteResult{}, Fail("wechat_auth_forbidden", 403, "微信绑定会话与当前登录账号不匹配")
			}
		}
		switch a.Status {
		case "pending":
			if !now.Before(a.ExpiresAt) {
				return WechatCompleteResult{}, Fail("wechat_auth_expired", 410, "微信扫码已过期，请刷新二维码")
			}
			return WechatCompleteResult{Status: "pending"}, nil
		case "completed":
			return WechatCompleteResult{}, Fail("wechat_auth_consumed", 410, "本次微信扫码已完成，请勿重复提交")
		case "failed":
			code := a.ErrorCode
			if code == "" {
				code = "wechat_exchange_failed"
			}
			msg := a.ErrorMessage
			if msg == "" {
				msg = "微信登录失败，请刷新二维码重试"
			}
			return WechatCompleteResult{}, Fail(code, wechatFailedHTTPStatus(code), msg)
		case "verified":
			deadline := a.ExpiresAt
			if a.VerifiedAt != nil {
				if grace := a.VerifiedAt.Add(WechatVerifiedGrace); grace.After(deadline) {
					deadline = grace
				}
			}
			if !now.Before(deadline) {
				return WechatCompleteResult{}, Fail("wechat_auth_expired", 410, "微信扫码已过期，请刷新二维码")
			}
			return s.finalizeVerified(ctx, tx, a, agreementsAccepted, now)
		default:
			return WechatCompleteResult{}, Fail("wechat_auth_not_found", 404, "微信扫码会话状态异常")
		}
	})
}

func (s *WechatAuthService) finalizeVerified(ctx context.Context, tx WechatAttemptTx, a WechatAuthAttempt, agreementsAccepted bool, now time.Time) (WechatCompleteResult, error) {
	pinned, err := tx.WechatAppEnabledAndPinned(ctx, a.AppID, a.AppPin)
	if err != nil {
		return WechatCompleteResult{}, err
	}
	if !pinned {
		return WechatCompleteResult{}, Fail("oauth_client_changed", 409, "微信登录配置已变更，请重新扫码")
	}
	profile := WechatProfile{
		OpenID:    a.WechatOpenID,
		UnionID:   a.WechatUnionID,
		Nickname:  a.WechatNickname,
		AvatarURL: a.WechatAvatarURL,
	}
	if a.Purpose == WechatPurposeBind {
		binding, err := tx.BindWechatIdentity(ctx, a.ActorID, a.AppID, profile)
		if err != nil {
			return WechatCompleteResult{}, err
		}
		binding.Enabled = true
		if err = tx.MarkAttemptCompleted(ctx, now); err != nil {
			return WechatCompleteResult{}, err
		}
		return WechatCompleteResult{Status: "completed", Wechat: &binding}, nil
	}

	rawToken, err := newToken()
	if err != nil {
		return WechatCompleteResult{}, err
	}
	displayName := strings.TrimSpace(profile.Nickname)
	if displayName == "" {
		displayName = DefaultWechatDisplayName
	}
	requireConsent := func() error {
		if s.ReadLegalPolicy == nil {
			return nil
		}
		policy, pErr := s.ReadLegalPolicy(ctx)
		if pErr != nil {
			return pErr
		}
		if policy.Required && !agreementsAccepted {
			return Fail("agreements_acceptance_required", 400, "请先阅读并同意相关协议后再完成微信注册")
		}
		return nil
	}
	outcome, err := tx.LoginOrRegisterWechat(ctx, a.AppID, profile, displayName, personalWorkspace(displayName), HashToken(rawToken), now.Add(30*24*time.Hour), a.ReferralCode, requireConsent)
	if err != nil {
		return WechatCompleteResult{}, err
	}
	if err = tx.MarkAttemptCompleted(ctx, now); err != nil {
		return WechatCompleteResult{}, err
	}
	isNew := outcome.IsNewUser
	user := outcome.Account
	return WechatCompleteResult{
		Status:       "completed",
		IsNewUser:    &isNew,
		User:         &user,
		SessionToken: rawToken,
	}, nil
}

func (s *WechatAuthService) BindingStatus(ctx context.Context, actorID string) (WechatBindingStatus, error) {
	status, err := s.Store.ReadWechatBinding(ctx, actorID)
	if err != nil {
		return WechatBindingStatus{}, err
	}
	enabled, err := s.Enabled(ctx)
	if err != nil {
		return WechatBindingStatus{}, err
	}
	status.Enabled = enabled
	return status, nil
}

func (s *WechatAuthService) Unbind(ctx context.Context, actorID string) error {
	return s.Store.UnbindWechat(ctx, actorID)
}

func extractServiceError(err error, fallbackCode, fallbackMsg string) (string, string) {
	if e, ok := errors.AsType[*Error](err); ok {
		return e.Code, e.Message
	}
	return fallbackCode, fallbackMsg
}

func wechatFailedHTTPStatus(code string) int {
	switch code {
	case "wechat_auth_cancelled", "wechat_code_invalid", "invalid_wechat_state":
		return 400
	case "wechat_login_disabled":
		return 403
	case "oauth_client_changed", "wechat_already_bound", "wechat_identity_in_use":
		return 409
	case "wechat_auth_expired", "wechat_auth_consumed":
		return 410
	default:
		return 502
	}
}
