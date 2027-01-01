package repository

import (
	"context"
	"database/sql"
	"errors"
	"time"

	"github.com/jackc/pgx/v5/pgconn"
	"github.com/unrealm-ai/kikonow/backend/internal/platform/service"
)

type WechatAuthStore struct {
	DB             *sql.DB
	HostInstall    bool
	InitCredits    func(context.Context, *sql.Tx, string) error
	RewardReferral func(context.Context, *sql.Tx, string, string) error
	OAuthApps      *service.OAuthAppService
}

func (s *WechatAuthStore) Allow(ctx context.Context, key string, limit int, window time.Duration) error {
	return (&AuthStore{DB: s.DB}).Allow(ctx, key, limit, window)
}

func (s *WechatAuthStore) HasWechatIdentity(ctx context.Context, accountID string) (bool, error) {
	var exists bool
	err := s.DB.QueryRowContext(ctx, `SELECT EXISTS(SELECT 1 FROM platform_account_wechat_identities WHERE account_id=$1)`, accountID).Scan(&exists)
	return exists, err
}

func (s *WechatAuthStore) CreateAttempt(ctx context.Context, a service.WechatAuthAttempt) error {
	// Opportunistically prune stale expired attempts without adding a background worker.
	_, _ = s.DB.ExecContext(ctx, `DELETE FROM platform_wechat_auth_attempts WHERE expires_at < now() - interval '24 hours'`) //nolint:errcheck // Best-effort cleanup of expired attempts before inserting a new attempt.
	var actor any
	if a.ActorID != "" {
		actor = a.ActorID
	}
	_, err := s.DB.ExecContext(ctx, `INSERT INTO platform_wechat_auth_attempts(
 id,purpose,state_hash,client_secret_hash,actor_id,session_hash,referral_code,app_id,app_pin,status,expires_at)
 VALUES($1,$2,$3,$4,$5,$6,$7,$8,$9,$10,$11)`,
		a.ID, a.Purpose, a.StateHash, a.ClientSecretHash, actor, a.SessionHash, a.ReferralCode, a.AppID, a.AppPin, a.Status, a.ExpiresAt)
	return err
}

func (s *WechatAuthStore) FindPendingAttemptByState(ctx context.Context, stateHash string) (service.WechatAuthAttempt, error) {
	var a service.WechatAuthAttempt
	var actor sql.NullString
	err := s.DB.QueryRowContext(ctx, `SELECT id,purpose,state_hash,client_secret_hash,actor_id,session_hash,referral_code,app_id,app_pin,status,expires_at
 FROM platform_wechat_auth_attempts WHERE state_hash=$1 AND status='pending'`, stateHash).
		Scan(&a.ID, &a.Purpose, &a.StateHash, &a.ClientSecretHash, &actor, &a.SessionHash, &a.ReferralCode, &a.AppID, &a.AppPin, &a.Status, &a.ExpiresAt)
	if err != nil {
		return service.WechatAuthAttempt{}, err
	}
	if actor.Valid {
		a.ActorID = actor.String
	}
	return a, nil
}

func (s *WechatAuthStore) MarkAttemptVerified(ctx context.Context, attemptID, appPin string, profile service.WechatProfile, verifiedAt time.Time) (bool, error) {
	res, err := s.DB.ExecContext(ctx, `UPDATE platform_wechat_auth_attempts
 SET status='verified',wechat_openid=$3,wechat_unionid=$4,wechat_nickname=$5,wechat_avatar_url=$6,verified_at=$7
 WHERE id=$1 AND status='pending' AND app_pin=$2 AND expires_at>now()`,
		attemptID, appPin, profile.OpenID, profile.UnionID, profile.Nickname, profile.AvatarURL, verifiedAt)
	if err != nil {
		return false, err
	}
	n, err := res.RowsAffected()
	return n == 1, err
}

func (s *WechatAuthStore) MarkAttemptFailed(ctx context.Context, attemptID, code, message string) error {
	_, err := s.DB.ExecContext(ctx, `UPDATE platform_wechat_auth_attempts
 SET status='failed',error_code=$2,error_message=$3
 WHERE id=$1 AND status='pending'`, attemptID, code, message)
	return err
}

func (s *WechatAuthStore) CompleteAttempt(ctx context.Context, attemptID string, fn func(service.WechatAttemptTx) (service.WechatCompleteResult, error)) (service.WechatCompleteResult, error) {
	tx, err := s.DB.BeginTx(ctx, nil)
	if err != nil {
		return service.WechatCompleteResult{}, err
	}
	defer tx.Rollback() //nolint:errcheck // Commit owns success.

	// Follow platform lock ordering: platform_admin_state before attempt/account rows.
	if err = lockAdminInitialization(ctx, tx); err != nil {
		return service.WechatCompleteResult{}, err
	}

	var a service.WechatAuthAttempt
	var actor sql.NullString
	var verifiedAt, completedAt sql.NullTime
	err = tx.QueryRowContext(ctx, `SELECT id,purpose,state_hash,client_secret_hash,actor_id,session_hash,referral_code,app_id,app_pin,status,
 wechat_openid,wechat_unionid,wechat_nickname,wechat_avatar_url,error_code,error_message,expires_at,verified_at,completed_at
 FROM platform_wechat_auth_attempts WHERE id=$1 FOR UPDATE`, attemptID).
		Scan(&a.ID, &a.Purpose, &a.StateHash, &a.ClientSecretHash, &actor, &a.SessionHash, &a.ReferralCode, &a.AppID, &a.AppPin, &a.Status,
			&a.WechatOpenID, &a.WechatUnionID, &a.WechatNickname, &a.WechatAvatarURL, &a.ErrorCode, &a.ErrorMessage, &a.ExpiresAt, &verifiedAt, &completedAt)
	if errors.Is(err, sql.ErrNoRows) {
		return service.WechatCompleteResult{}, service.Fail("wechat_auth_not_found", 404, "微信扫码会话不存在或已失效")
	}
	if err != nil {
		return service.WechatCompleteResult{}, err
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

	attemptTx := &wechatAttemptTx{
		tx:             tx,
		attempt:        a,
		hostInstall:    s.HostInstall,
		initCredits:    s.InitCredits,
		rewardReferral: s.RewardReferral,
		oauthApps:      s.OAuthApps,
	}
	out, err := fn(attemptTx)
	if err != nil {
		return service.WechatCompleteResult{}, err
	}
	if err = tx.Commit(); err != nil {
		return service.WechatCompleteResult{}, err
	}
	return out, nil
}

type wechatAttemptTx struct {
	tx             *sql.Tx
	attempt        service.WechatAuthAttempt
	hostInstall    bool
	initCredits    func(context.Context, *sql.Tx, string) error
	rewardReferral func(context.Context, *sql.Tx, string, string) error
	oauthApps      *service.OAuthAppService
}

func (t *wechatAttemptTx) Attempt() service.WechatAuthAttempt { return t.attempt }

func (t *wechatAttemptTx) WechatAppEnabledAndPinned(ctx context.Context, appID, expectedPin string) (bool, error) {
	if _, err := t.tx.ExecContext(ctx, `SELECT pg_advisory_xact_lock_shared(`+wechatOAuthKey+`)`); err != nil {
		return false, err
	}
	cfg, err := readWechatOAuthApp(ctx, t.tx)
	if err != nil {
		return false, err
	}
	if t.oauthApps == nil {
		return cfg.Enabled && cfg.ClientID == appID && len(cfg.Ciphertext) > 0, nil
	}
	return t.oauthApps.VerifyWechatAppPin(cfg, appID, expectedPin)
}

func (t *wechatAttemptTx) findExistingWechatAccount(ctx context.Context, appID string, profile service.WechatProfile) (string, bool, error) {
	var accountID string
	if profile.UnionID != "" {
		err := t.tx.QueryRowContext(ctx, `SELECT account_id FROM platform_account_wechat_identities
 WHERE unionid=$1 OR (app_id=$2 AND openid=$3) ORDER BY (unionid=$1) DESC LIMIT 1 FOR UPDATE`,
			profile.UnionID, appID, profile.OpenID).Scan(&accountID)
		if errors.Is(err, sql.ErrNoRows) {
			return "", false, nil
		}
		return accountID, err == nil, err
	}
	err := t.tx.QueryRowContext(ctx, `SELECT account_id FROM platform_account_wechat_identities
 WHERE app_id=$1 AND openid=$2 FOR UPDATE`, appID, profile.OpenID).Scan(&accountID)
	if errors.Is(err, sql.ErrNoRows) {
		return "", false, nil
	}
	return accountID, err == nil, err
}

func (t *wechatAttemptTx) LoginOrRegisterWechat(ctx context.Context, appID string, profile service.WechatProfile, displayName string, workspace service.Workspace, tokenHash string, expiry time.Time, referralCode string, requireLegalConsent func() error) (service.WechatLoginOutcome, error) {
	auth := &authTx{tx: t.tx, hostInstall: t.hostInstall, initCredits: t.initCredits, rewardReferral: t.rewardReferral}

	accountID, found, err := t.findExistingWechatAccount(ctx, appID, profile)
	if err != nil {
		return service.WechatLoginOutcome{}, err
	}
	if found {
		_, err = t.tx.ExecContext(ctx, `UPDATE platform_account_wechat_identities
 SET app_id=$2,openid=$3,unionid=CASE WHEN $4<>'' THEN $4 ELSE unionid END,
 nickname=CASE WHEN $5<>'' THEN $5 ELSE nickname END,
 avatar_url=CASE WHEN $6<>'' THEN $6 ELSE avatar_url END,
 updated_at=now() WHERE account_id=$1`,
			accountID, appID, profile.OpenID, profile.UnionID, profile.Nickname, profile.AvatarURL)
		if err != nil {
			if pe, ok := errors.AsType[*pgconn.PgError](err); ok && pe.Code == "23505" {
				return service.WechatLoginOutcome{}, service.Fail("wechat_identity_conflict", 409, "微信身份信息存在冲突，请联系管理员排查")
			}
			return service.WechatLoginOutcome{}, err
		}
		issued, err := auth.CreateSession(ctx, tokenHash, accountID, expiry)
		if err != nil {
			return service.WechatLoginOutcome{}, err
		}
		return service.WechatLoginOutcome{Account: issued, IsNewUser: false}, nil
	}

	if requireLegalConsent != nil {
		if err = requireLegalConsent(); err != nil {
			return service.WechatLoginOutcome{}, err
		}
	}

	fresh := service.Account{
		ID:          service.NewID(),
		Name:        displayName,
		WechatBound: true,
	}
	regCtx := ctx
	if referralCode != "" {
		regCtx = service.WithRegistrationReferral(ctx, referralCode)
	}
	if err = auth.CreateAccount(regCtx, fresh); err != nil {
		return service.WechatLoginOutcome{}, err
	}
	_, err = t.tx.ExecContext(ctx, `INSERT INTO platform_account_wechat_identities(account_id,app_id,openid,unionid,nickname,avatar_url)
 VALUES($1,$2,$3,$4,$5,$6)`, fresh.ID, appID, profile.OpenID, profile.UnionID, profile.Nickname, profile.AvatarURL)
	if err != nil {
		if pe, ok := errors.AsType[*pgconn.PgError](err); ok && pe.Code == "23505" {
			return service.WechatLoginOutcome{}, service.Fail("wechat_login_conflict", 409, "该微信号正在完成注册，请重新扫码登录")
		}
		return service.WechatLoginOutcome{}, err
	}
	if err = auth.CreatePersonalWorkspace(ctx, fresh.ID, workspace); err != nil {
		return service.WechatLoginOutcome{}, err
	}
	issued, err := auth.CreateSession(ctx, tokenHash, fresh.ID, expiry)
	if err != nil {
		return service.WechatLoginOutcome{}, err
	}
	return service.WechatLoginOutcome{Account: issued, IsNewUser: true}, nil
}

func (t *wechatAttemptTx) BindWechatIdentity(ctx context.Context, actorID, appID string, profile service.WechatProfile) (service.WechatBindingStatus, error) {
	var lockedID string
	err := t.tx.QueryRowContext(ctx, `SELECT id FROM platform_accounts WHERE id=$1 AND mcp_workspace_id IS NULL FOR UPDATE`, actorID).Scan(&lockedID)
	if errors.Is(err, sql.ErrNoRows) {
		return service.WechatBindingStatus{}, service.Fail("unauthenticated", 401, "请先登录")
	}
	if err != nil {
		return service.WechatBindingStatus{}, err
	}
	var alreadyBound bool
	err = t.tx.QueryRowContext(ctx, `SELECT EXISTS(SELECT 1 FROM platform_account_wechat_identities WHERE account_id=$1)`, actorID).Scan(&alreadyBound)
	if err != nil {
		return service.WechatBindingStatus{}, err
	}
	if alreadyBound {
		return service.WechatBindingStatus{}, service.Fail("wechat_already_bound", 409, "当前账号已绑定微信，如需更换请先解绑")
	}
	existingOwner, found, err := t.findExistingWechatAccount(ctx, appID, profile)
	if err != nil {
		return service.WechatBindingStatus{}, err
	}
	if found && existingOwner != actorID {
		return service.WechatBindingStatus{}, service.Fail("wechat_identity_in_use", 409, "该微信号已绑定其他账号，请更换微信或先解绑原账号")
	}
	_, err = t.tx.ExecContext(ctx, `INSERT INTO platform_account_wechat_identities(account_id,app_id,openid,unionid,nickname,avatar_url)
 VALUES($1,$2,$3,$4,$5,$6)`, actorID, appID, profile.OpenID, profile.UnionID, profile.Nickname, profile.AvatarURL)
	if err != nil {
		if pe, ok := errors.AsType[*pgconn.PgError](err); ok && pe.Code == "23505" {
			return service.WechatBindingStatus{}, service.Fail("wechat_identity_in_use", 409, "该微信号已绑定其他账号，请更换微信或先解绑原账号")
		}
		return service.WechatBindingStatus{}, err
	}
	return readWechatBindingStatus(ctx, t.tx, actorID)
}

func (t *wechatAttemptTx) MarkAttemptCompleted(ctx context.Context, completedAt time.Time) error {
	_, err := t.tx.ExecContext(ctx, `UPDATE platform_wechat_auth_attempts SET status='completed',completed_at=$2 WHERE id=$1`, t.attempt.ID, completedAt)
	return err
}

func (t *wechatAttemptTx) MarkAttemptFailed(ctx context.Context, code, message string) error {
	_, err := t.tx.ExecContext(ctx, `UPDATE platform_wechat_auth_attempts SET status='failed',error_code=$2,error_message=$3 WHERE id=$1`, t.attempt.ID, code, message)
	return err
}

func (s *WechatAuthStore) ReadWechatBinding(ctx context.Context, accountID string) (service.WechatBindingStatus, error) {
	return readWechatBindingStatus(ctx, s.DB, accountID)
}

func readWechatBindingStatus(ctx context.Context, q querier, accountID string) (service.WechatBindingStatus, error) {
	var out service.WechatBindingStatus
	var email, phone, passwordHash, nickname, avatarURL string
	var emailVerified, phoneVerified, googleBound, githubBound bool
	var boundAt sql.NullTime
	err := q.QueryRowContext(ctx, `SELECT COALESCE(a.email,''),a.email_verified,COALESCE(a.phone,''),a.phone_verified,COALESCE(a.password_hash,''),
 w.account_id IS NOT NULL,COALESCE(w.nickname,''),COALESCE(w.avatar_url,''),w.bound_at,
 EXISTS(SELECT 1 FROM platform_account_oauth_identities g WHERE g.account_id=a.id AND g.provider='google'),
 EXISTS(SELECT 1 FROM platform_account_oauth_identities gh WHERE gh.account_id=a.id AND gh.provider='github')
 FROM platform_accounts a LEFT JOIN platform_account_wechat_identities w ON w.account_id=a.id
 WHERE a.id=$1 AND a.mcp_workspace_id IS NULL`, accountID).
		Scan(&email, &emailVerified, &phone, &phoneVerified, &passwordHash, &out.Bound, &nickname, &avatarURL, &boundAt, &googleBound, &githubBound)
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
	if out.Bound {
		out.Nickname = nickname
		out.AvatarURL = avatarURL
		if boundAt.Valid {
			t := boundAt.Time
			out.BoundAt = &t
		}
		hasEmailFallback := email != "" && (passwordHash != "" || (methods.mail && emailVerified))
		hasSMSFallback := methods.sms && phone != "" && phoneVerified
		hasSocialFallback := (methods.google && googleBound) || (methods.github && githubBound)
		out.CanUnbind = hasEmailFallback || hasSMSFallback || hasSocialFallback
	}
	return out, nil
}

func (s *WechatAuthStore) UnbindWechat(ctx context.Context, accountID string) error {
	tx, err := s.DB.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback() //nolint:errcheck // Commit owns success.
	var email, phone, passwordHash string
	var emailVerified, phoneVerified, googleBound, githubBound bool
	err = tx.QueryRowContext(ctx, `SELECT COALESCE(email,''),email_verified,COALESCE(phone,''),phone_verified,COALESCE(password_hash,''),
 EXISTS(SELECT 1 FROM platform_account_oauth_identities g WHERE g.account_id=platform_accounts.id AND g.provider='google'),
 EXISTS(SELECT 1 FROM platform_account_oauth_identities gh WHERE gh.account_id=platform_accounts.id AND gh.provider='github')
 FROM platform_accounts WHERE id=$1 AND mcp_workspace_id IS NULL FOR UPDATE`, accountID).
		Scan(&email, &emailVerified, &phone, &phoneVerified, &passwordHash, &googleBound, &githubBound)
	if errors.Is(err, sql.ErrNoRows) {
		return service.Fail("unauthenticated", 401, "请先登录")
	}
	if err != nil {
		return err
	}
	var bound bool
	if err = tx.QueryRowContext(ctx, `SELECT EXISTS(SELECT 1 FROM platform_account_wechat_identities WHERE account_id=$1 FOR UPDATE)`, accountID).Scan(&bound); err != nil {
		return err
	}
	if !bound {
		return service.Fail("wechat_not_bound", 404, "当前账号尚未绑定微信")
	}
	methods, err := readActiveAdminLoginMethods(ctx, tx)
	if err != nil {
		return err
	}
	hasEmailFallback := email != "" && (passwordHash != "" || (methods.mail && emailVerified))
	hasSMSFallback := methods.sms && phone != "" && phoneVerified
	hasSocialFallback := (methods.google && googleBound) || (methods.github && githubBound)
	if !hasEmailFallback && !hasSMSFallback && !hasSocialFallback {
		return service.Fail("wechat_unbind_requires_fallback", 409, "解绑微信前请先绑定邮箱并设置登录密码，避免账号无法登录")
	}
	if _, err = tx.ExecContext(ctx, `DELETE FROM platform_account_wechat_identities WHERE account_id=$1`, accountID); err != nil {
		return err
	}
	return tx.Commit()
}
