package repository

import (
	"context"
	"database/sql"
	"errors"
	"time"

	"github.com/jackc/pgx/v5/pgconn"
	"github.com/unrealm-ai/kikonow/backend/internal/platform/service"
)

type SocialOAuthStore struct {
	DB             *sql.DB
	HostInstall    bool
	InitCredits    func(context.Context, *sql.Tx, string) error
	RewardReferral func(context.Context, *sql.Tx, string, string) error
	OAuthApps      *service.OAuthAppService
}

func (s *SocialOAuthStore) Allow(ctx context.Context, key string, limit int, window time.Duration) error {
	return (&AuthStore{DB: s.DB}).Allow(ctx, key, limit, window)
}

func (s *SocialOAuthStore) HasSocialIdentity(ctx context.Context, accountID, provider string) (bool, error) {
	var exists bool
	err := s.DB.QueryRowContext(ctx, `SELECT EXISTS(SELECT 1 FROM platform_account_oauth_identities WHERE account_id=$1 AND provider=$2)`, accountID, provider).Scan(&exists)
	return exists, err
}

func (s *SocialOAuthStore) CreateAttempt(ctx context.Context, a service.SocialOAuthAttempt) error {
	// Opportunistically prune stale expired attempts without adding a background worker.
	_, _ = s.DB.ExecContext(ctx, `DELETE FROM platform_oauth_auth_attempts WHERE expires_at < now() - interval '24 hours'`) //nolint:errcheck // Best-effort cleanup of expired attempts before inserting a new attempt.
	var actor any
	if a.ActorID != "" {
		actor = a.ActorID
	}
	_, err := s.DB.ExecContext(ctx, `INSERT INTO platform_oauth_auth_attempts(
 id,provider,purpose,state_hash,client_secret_hash,pkce_verifier,actor_id,session_hash,referral_code,client_id,app_pin,status,expires_at)
 VALUES($1,$2,$3,$4,$5,$6,$7,$8,$9,$10,$11,$12,$13)`,
		a.ID, a.Provider, a.Purpose, a.StateHash, a.ClientSecretHash, a.PKCEVerifier, actor, a.SessionHash, a.ReferralCode, a.ClientID, a.AppPin, a.Status, a.ExpiresAt)
	return err
}

func (s *SocialOAuthStore) FindPendingAttemptByState(ctx context.Context, provider, stateHash string) (service.SocialOAuthAttempt, error) {
	var a service.SocialOAuthAttempt
	var actor sql.NullString
	err := s.DB.QueryRowContext(ctx, `SELECT id,provider,purpose,state_hash,client_secret_hash,pkce_verifier,actor_id,session_hash,referral_code,client_id,app_pin,status,expires_at
 FROM platform_oauth_auth_attempts WHERE provider=$1 AND state_hash=$2 AND status='pending'`, provider, stateHash).
		Scan(&a.ID, &a.Provider, &a.Purpose, &a.StateHash, &a.ClientSecretHash, &a.PKCEVerifier, &actor, &a.SessionHash, &a.ReferralCode, &a.ClientID, &a.AppPin, &a.Status, &a.ExpiresAt)
	if err != nil {
		return service.SocialOAuthAttempt{}, err
	}
	if actor.Valid {
		a.ActorID = actor.String
	}
	return a, nil
}

func (s *SocialOAuthStore) MarkAttemptVerified(ctx context.Context, attemptID, appPin string, profile service.SocialOAuthProfile, verifiedAt time.Time) (bool, error) {
	res, err := s.DB.ExecContext(ctx, `UPDATE platform_oauth_auth_attempts
 SET status='verified',provider_user_id=$3,email=$4,email_verified=$5,login=$6,display_name=$7,avatar_url=$8,verified_at=$9
 WHERE id=$1 AND status='pending' AND app_pin=$2 AND expires_at>now()`,
		attemptID, appPin, profile.ProviderUserID, profile.Email, profile.EmailVerified, profile.Login, profile.DisplayName, profile.AvatarURL, verifiedAt)
	if err != nil {
		return false, err
	}
	n, err := res.RowsAffected()
	return n == 1, err
}

func (s *SocialOAuthStore) MarkAttemptFailed(ctx context.Context, attemptID, code, message string) error {
	_, err := s.DB.ExecContext(ctx, `UPDATE platform_oauth_auth_attempts
 SET status='failed',error_code=$2,error_message=$3
 WHERE id=$1 AND status='pending'`, attemptID, code, message)
	return err
}

func (s *SocialOAuthStore) CompleteAttempt(ctx context.Context, attemptID string, fn func(service.SocialOAuthAttemptTx) (service.SocialOAuthCompleteResult, error)) (service.SocialOAuthCompleteResult, error) {
	tx, err := s.DB.BeginTx(ctx, nil)
	if err != nil {
		return service.SocialOAuthCompleteResult{}, err
	}
	defer tx.Rollback() //nolint:errcheck // Commit owns success.

	// Follow platform lock ordering: platform_admin_state before attempt/account rows.
	if err = lockAdminInitialization(ctx, tx); err != nil {
		return service.SocialOAuthCompleteResult{}, err
	}

	var a service.SocialOAuthAttempt
	var actor sql.NullString
	var verifiedAt, completedAt sql.NullTime
	err = tx.QueryRowContext(ctx, `SELECT id,provider,purpose,state_hash,client_secret_hash,pkce_verifier,actor_id,session_hash,referral_code,client_id,app_pin,status,
 provider_user_id,email,email_verified,login,display_name,avatar_url,error_code,error_message,expires_at,verified_at,completed_at
 FROM platform_oauth_auth_attempts WHERE id=$1 FOR UPDATE`, attemptID).
		Scan(&a.ID, &a.Provider, &a.Purpose, &a.StateHash, &a.ClientSecretHash, &a.PKCEVerifier, &actor, &a.SessionHash, &a.ReferralCode, &a.ClientID, &a.AppPin, &a.Status,
			&a.ProviderUserID, &a.Email, &a.EmailVerified, &a.Login, &a.DisplayName, &a.AvatarURL, &a.ErrorCode, &a.ErrorMessage, &a.ExpiresAt, &verifiedAt, &completedAt)
	if errors.Is(err, sql.ErrNoRows) {
		return service.SocialOAuthCompleteResult{}, service.Fail("oauth_auth_not_found", 404, "授权会话不存在或已失效")
	}
	if err != nil {
		return service.SocialOAuthCompleteResult{}, err
	}
	if actor.Valid {
		a.ActorID = actor.String
	}
	if verifiedAt.Valid {
		t := verifiedAt.Time
		a.VerifiedAt = &t
	}
	if completedAt.Valid {
		t := completedAt.Time
		a.CompletedAt = &t
	}

	attemptTx := &socialOAuthAttemptTx{
		tx:             tx,
		attempt:        a,
		hostInstall:    s.HostInstall,
		initCredits:    s.InitCredits,
		rewardReferral: s.RewardReferral,
		oauthApps:      s.OAuthApps,
	}
	out, err := fn(attemptTx)
	if err != nil {
		return service.SocialOAuthCompleteResult{}, err
	}
	if err = tx.Commit(); err != nil {
		return service.SocialOAuthCompleteResult{}, err
	}
	return out, nil
}

type socialOAuthAttemptTx struct {
	tx             *sql.Tx
	attempt        service.SocialOAuthAttempt
	hostInstall    bool
	initCredits    func(context.Context, *sql.Tx, string) error
	rewardReferral func(context.Context, *sql.Tx, string, string) error
	oauthApps      *service.OAuthAppService
}

func (t *socialOAuthAttemptTx) Attempt() service.SocialOAuthAttempt { return t.attempt }

func (t *socialOAuthAttemptTx) AppEnabledAndPinned(ctx context.Context, provider, clientID, expectedPin string) (bool, error) {
	lockKey, err := socialOAuthAdvisoryKey(provider)
	if err != nil {
		return false, err
	}
	if _, err = t.tx.ExecContext(ctx, `SELECT pg_advisory_xact_lock_shared(`+lockKey+`)`); err != nil {
		return false, err
	}
	cfg, err := readSocialOAuthApp(ctx, t.tx, provider)
	if err != nil {
		return false, err
	}
	if t.oauthApps == nil {
		return cfg.Enabled && cfg.ClientID == clientID && len(cfg.Ciphertext) > 0, nil
	}
	return t.oauthApps.VerifySocialAppPin(provider, cfg, clientID, expectedPin)
}

func (t *socialOAuthAttemptTx) LoginOrRegister(ctx context.Context, provider string, profile service.SocialOAuthProfile, displayName string, accountEmail string, workspace service.Workspace, tokenHash string, expiry time.Time, referralCode string, requireLegalConsent func() error) (service.SocialOAuthLoginOutcome, error) {
	auth := &authTx{tx: t.tx, hostInstall: t.hostInstall, initCredits: t.initCredits, rewardReferral: t.rewardReferral}

	var accountID string
	err := t.tx.QueryRowContext(ctx, `SELECT account_id FROM platform_account_oauth_identities
 WHERE provider=$1 AND provider_user_id=$2 FOR UPDATE`, provider, profile.ProviderUserID).Scan(&accountID)
	if err != nil && !errors.Is(err, sql.ErrNoRows) {
		return service.SocialOAuthLoginOutcome{}, err
	}
	if err == nil {
		_, err = t.tx.ExecContext(ctx, `UPDATE platform_account_oauth_identities
 SET email=CASE WHEN $3<>'' THEN $3 ELSE email END,
 email_verified=CASE WHEN $3<>'' THEN $4 ELSE email_verified END,
 login=CASE WHEN $5<>'' THEN $5 ELSE login END,
 display_name=CASE WHEN $6<>'' THEN $6 ELSE display_name END,
 avatar_url=CASE WHEN $7<>'' THEN $7 ELSE avatar_url END,
 updated_at=now() WHERE account_id=$1 AND provider=$2`,
			accountID, provider, profile.Email, profile.EmailVerified, profile.Login, profile.DisplayName, profile.AvatarURL)
		if err != nil {
			return service.SocialOAuthLoginOutcome{}, err
		}
		issued, err := auth.CreateSession(ctx, tokenHash, accountID, expiry)
		if err != nil {
			return service.SocialOAuthLoginOutcome{}, err
		}
		return service.SocialOAuthLoginOutcome{Account: issued, IsNewUser: false}, nil
	}

	label := "Google"
	if provider == service.OAuthProviderGitHub {
		label = "GitHub"
	}
	// Never silently merge an OAuth login into an existing email account; prevent pre-registration takeover.
	if accountEmail != "" {
		var exists bool
		if err = t.tx.QueryRowContext(ctx, `SELECT EXISTS(SELECT 1 FROM platform_accounts WHERE mcp_workspace_id IS NULL AND email=$1)`, accountEmail).Scan(&exists); err != nil {
			return service.SocialOAuthLoginOutcome{}, err
		}
		if exists {
			return service.SocialOAuthLoginOutcome{}, service.Fail("oauth_email_account_exists", 409, "该邮箱已注册账号，请先使用原方式登录后，在「账号与安全」中绑定 "+label+" 登录")
		}
	}

	if requireLegalConsent != nil {
		if err = requireLegalConsent(); err != nil {
			return service.SocialOAuthLoginOutcome{}, err
		}
	}

	fresh := service.Account{
		ID:            service.NewID(),
		Email:         accountEmail,
		EmailVerified: accountEmail != "",
		Name:          displayName,
		GoogleBound:   provider == service.OAuthProviderGoogle,
		GitHubBound:   provider == service.OAuthProviderGitHub,
	}
	regCtx := ctx
	if referralCode != "" {
		regCtx = service.WithRegistrationReferral(ctx, referralCode)
	}
	if err = auth.CreateAccount(regCtx, fresh); err != nil {
		if svcErr, ok := errors.AsType[*service.Error](err); ok && svcErr.Code == "account_exists" {
			return service.SocialOAuthLoginOutcome{}, service.Fail("oauth_email_account_exists", 409, "该邮箱已注册账号，请先使用原方式登录后，在「账号与安全」中绑定 "+label+" 登录")
		}
		return service.SocialOAuthLoginOutcome{}, err
	}
	_, err = t.tx.ExecContext(ctx, `INSERT INTO platform_account_oauth_identities(account_id,provider,provider_user_id,email,email_verified,login,display_name,avatar_url)
 VALUES($1,$2,$3,$4,$5,$6,$7,$8)`,
		fresh.ID, provider, profile.ProviderUserID, profile.Email, profile.EmailVerified, profile.Login, profile.DisplayName, profile.AvatarURL)
	if err != nil {
		if pe, ok := errors.AsType[*pgconn.PgError](err); ok && pe.Code == "23505" {
			return service.SocialOAuthLoginOutcome{}, service.Fail("oauth_login_conflict", 409, "该 "+label+" 账号正在完成注册，请重新登录")
		}
		return service.SocialOAuthLoginOutcome{}, err
	}
	if err = auth.CreatePersonalWorkspace(ctx, fresh.ID, workspace); err != nil {
		return service.SocialOAuthLoginOutcome{}, err
	}
	issued, err := auth.CreateSession(ctx, tokenHash, fresh.ID, expiry)
	if err != nil {
		return service.SocialOAuthLoginOutcome{}, err
	}
	return service.SocialOAuthLoginOutcome{Account: issued, IsNewUser: true}, nil
}

func (t *socialOAuthAttemptTx) BindIdentity(ctx context.Context, actorID, provider string, profile service.SocialOAuthProfile) (service.SocialOAuthBindingItem, error) {
	label := "Google"
	if provider == service.OAuthProviderGitHub {
		label = "GitHub"
	}
	var lockedID string
	err := t.tx.QueryRowContext(ctx, `SELECT id FROM platform_accounts WHERE id=$1 AND mcp_workspace_id IS NULL FOR UPDATE`, actorID).Scan(&lockedID)
	if errors.Is(err, sql.ErrNoRows) {
		return service.SocialOAuthBindingItem{}, service.Fail("unauthenticated", 401, "请先登录")
	}
	if err != nil {
		return service.SocialOAuthBindingItem{}, err
	}
	var alreadyBound bool
	if err = t.tx.QueryRowContext(ctx, `SELECT EXISTS(SELECT 1 FROM platform_account_oauth_identities WHERE account_id=$1 AND provider=$2)`, actorID, provider).Scan(&alreadyBound); err != nil {
		return service.SocialOAuthBindingItem{}, err
	}
	if alreadyBound {
		return service.SocialOAuthBindingItem{}, service.Fail("oauth_already_bound", 409, "当前账号已绑定 "+label+"，如需更换请先解绑")
	}
	var existingOwner string
	err = t.tx.QueryRowContext(ctx, `SELECT account_id FROM platform_account_oauth_identities WHERE provider=$1 AND provider_user_id=$2 FOR UPDATE`, provider, profile.ProviderUserID).Scan(&existingOwner)
	if err != nil && !errors.Is(err, sql.ErrNoRows) {
		return service.SocialOAuthBindingItem{}, err
	}
	if err == nil && existingOwner != actorID {
		return service.SocialOAuthBindingItem{}, service.Fail("oauth_identity_in_use", 409, "该 "+label+" 账号已绑定其他用户，请更换账号或先解绑原账号")
	}
	_, err = t.tx.ExecContext(ctx, `INSERT INTO platform_account_oauth_identities(account_id,provider,provider_user_id,email,email_verified,login,display_name,avatar_url)
 VALUES($1,$2,$3,$4,$5,$6,$7,$8)`,
		actorID, provider, profile.ProviderUserID, profile.Email, profile.EmailVerified, profile.Login, profile.DisplayName, profile.AvatarURL)
	if err != nil {
		if pe, ok := errors.AsType[*pgconn.PgError](err); ok && pe.Code == "23505" {
			return service.SocialOAuthBindingItem{}, service.Fail("oauth_identity_in_use", 409, "该 "+label+" 账号已绑定其他用户，请更换账号或先解绑原账号")
		}
		return service.SocialOAuthBindingItem{}, err
	}
	all, err := readSocialBindingsStatus(ctx, t.tx, actorID)
	if err != nil {
		return service.SocialOAuthBindingItem{}, err
	}
	if provider == service.OAuthProviderGitHub {
		return all.GitHub, nil
	}
	return all.Google, nil
}

func (t *socialOAuthAttemptTx) MarkAttemptCompleted(ctx context.Context, completedAt time.Time) error {
	_, err := t.tx.ExecContext(ctx, `UPDATE platform_oauth_auth_attempts SET status='completed',completed_at=$2 WHERE id=$1`, t.attempt.ID, completedAt)
	return err
}

func (s *SocialOAuthStore) ReadBindings(ctx context.Context, accountID string) (service.SocialOAuthBindingsStatus, error) {
	return readSocialBindingsStatus(ctx, s.DB, accountID)
}

func readSocialBindingsStatus(ctx context.Context, q querier, accountID string) (service.SocialOAuthBindingsStatus, error) {
	var out service.SocialOAuthBindingsStatus
	out.Google = service.SocialOAuthBindingItem{Provider: service.OAuthProviderGoogle}
	out.GitHub = service.SocialOAuthBindingItem{Provider: service.OAuthProviderGitHub}
	var email, phone, passwordHash string
	var emailVerified, phoneVerified, wechatBound bool
	var gBound, ghBound bool
	var gEmail, gLogin, gName, gAvatar string
	var ghEmail, ghLogin, ghName, ghAvatar string
	var gEmailVerified, ghEmailVerified bool
	var gBoundAt, ghBoundAt sql.NullTime

	err := q.QueryRowContext(ctx, `SELECT COALESCE(a.email,''),a.email_verified,COALESCE(a.phone,''),a.phone_verified,COALESCE(a.password_hash,''),
 EXISTS(SELECT 1 FROM platform_account_wechat_identities w WHERE w.account_id=a.id),
 g.account_id IS NOT NULL,COALESCE(g.email,''),COALESCE(g.email_verified,false),COALESCE(g.login,''),COALESCE(g.display_name,''),COALESCE(g.avatar_url,''),g.bound_at,
 gh.account_id IS NOT NULL,COALESCE(gh.email,''),COALESCE(gh.email_verified,false),COALESCE(gh.login,''),COALESCE(gh.display_name,''),COALESCE(gh.avatar_url,''),gh.bound_at
 FROM platform_accounts a
 LEFT JOIN platform_account_oauth_identities g ON g.account_id=a.id AND g.provider='google'
 LEFT JOIN platform_account_oauth_identities gh ON gh.account_id=a.id AND gh.provider='github'
 WHERE a.id=$1 AND a.mcp_workspace_id IS NULL`, accountID).
		Scan(&email, &emailVerified, &phone, &phoneVerified, &passwordHash, &wechatBound,
			&gBound, &gEmail, &gEmailVerified, &gLogin, &gName, &gAvatar, &gBoundAt,
			&ghBound, &ghEmail, &ghEmailVerified, &ghLogin, &ghName, &ghAvatar, &ghBoundAt)
	if errors.Is(err, sql.ErrNoRows) {
		return out, service.Fail("unauthenticated", 401, "请先登录")
	}
	if err != nil {
		return out, err
	}
	methods, err := readActiveAdminLoginMethods(ctx, q)
	if err != nil {
		return out, err
	}
	out.Email = email
	out.HasEmail = email != ""
	out.EmailVerified = emailVerified
	out.HasPassword = passwordHash != ""
	out.HasPhone = phone != ""
	out.PhoneVerified = phoneVerified

	hasBaseFallback := (email != "" && (passwordHash != "" || (methods.mail && emailVerified))) ||
		(methods.sms && phone != "" && phoneVerified) ||
		(methods.wechat && wechatBound)

	if gBound {
		out.Google.Bound = true
		out.Google.Email = gEmail
		out.Google.EmailVerified = gEmailVerified
		out.Google.Login = gLogin
		out.Google.DisplayName = gName
		out.Google.AvatarURL = gAvatar
		if gBoundAt.Valid {
			t := gBoundAt.Time
			out.Google.BoundAt = &t
		}
		out.Google.CanUnbind = hasBaseFallback || (methods.github && ghBound)
	}
	if ghBound {
		out.GitHub.Bound = true
		out.GitHub.Email = ghEmail
		out.GitHub.EmailVerified = ghEmailVerified
		out.GitHub.Login = ghLogin
		out.GitHub.DisplayName = ghName
		out.GitHub.AvatarURL = ghAvatar
		if ghBoundAt.Valid {
			t := ghBoundAt.Time
			out.GitHub.BoundAt = &t
		}
		out.GitHub.CanUnbind = hasBaseFallback || (methods.google && gBound)
	}
	return out, nil
}

func (s *SocialOAuthStore) UnbindIdentity(ctx context.Context, accountID, provider string) error {
	label := "Google"
	if provider == service.OAuthProviderGitHub {
		label = "GitHub"
	}
	tx, err := s.DB.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback() //nolint:errcheck // Commit owns success.

	var lockedID string
	err = tx.QueryRowContext(ctx, `SELECT id FROM platform_accounts WHERE id=$1 AND mcp_workspace_id IS NULL FOR UPDATE`, accountID).Scan(&lockedID)
	if errors.Is(err, sql.ErrNoRows) {
		return service.Fail("unauthenticated", 401, "请先登录")
	}
	if err != nil {
		return err
	}
	status, err := readSocialBindingsStatus(ctx, tx, accountID)
	if err != nil {
		return err
	}
	item := status.Google
	if provider == service.OAuthProviderGitHub {
		item = status.GitHub
	}
	if !item.Bound {
		return service.Fail("oauth_not_bound", 404, "当前账号尚未绑定 "+label)
	}
	if !item.CanUnbind {
		return service.Fail("oauth_unbind_requires_fallback", 409, "解绑 "+label+" 前请先保留至少一种其他可用登录方式（如邮箱和密码），避免账号无法登录")
	}
	if _, err = tx.ExecContext(ctx, `DELETE FROM platform_account_oauth_identities WHERE account_id=$1 AND provider=$2`, accountID, provider); err != nil {
		return err
	}
	return tx.Commit()
}
