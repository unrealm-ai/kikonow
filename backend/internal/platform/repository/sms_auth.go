package repository

import (
	"context"
	"database/sql"
	"errors"

	"github.com/unrealm-ai/kikonow/backend/internal/platform/service"
)

func (s *AuthStore) IssueSMS(ctx context.Context, c service.SMSChallenge) error {
	tx, e := s.DB.BeginTx(ctx, nil)
	if e != nil {
		return e
	}
	defer tx.Rollback() //nolint:errcheck // Best-effort cleanup after commit or original transaction failure.
	_, e = tx.ExecContext(ctx, `SELECT pg_advisory_xact_lock(hashtextextended($1,0))`, "sms:"+c.Phone+":"+c.Purpose)
	if e != nil {
		return e
	}
	var retry int
	e = tx.QueryRowContext(ctx, `SELECT GREATEST(0, COALESCE(ceil(extract(epoch FROM max(
 COALESCE(sent_at+($3*interval '1 second'), send_retry_at, created_at+($4*interval '1 second'))
 )-clock_timestamp())),0))::int
 FROM platform_sms_challenges WHERE phone=$1 AND purpose=$2 AND created_at>clock_timestamp()-interval '5 minutes'`,
		c.Phone, c.Purpose, service.SMSCodeResendSeconds, service.SMSCodeRetrySeconds).Scan(&retry)
	if e != nil {
		return e
	}
	if retry > 0 {
		return service.RetryEmailCode("resend_too_soon", 429, "请稍后重新发送验证码", retry)
	}
	_, e = tx.ExecContext(ctx, `UPDATE platform_sms_challenges SET consumed_at=now() WHERE phone=$1 AND purpose=$2 AND consumed_at IS NULL`, c.Phone, c.Purpose)
	if e != nil {
		return e
	}
	_, e = tx.ExecContext(ctx, `INSERT INTO platform_sms_challenges(id,phone,purpose,code_hash,expires_at,send_retry_at) VALUES($1,$2,$3,$4,$5,clock_timestamp()+($6*interval '1 second'))`,
		c.ID, c.Phone, c.Purpose, c.Hash, c.ExpiresAt, service.SMSCodeSendLeaseSeconds)
	if e != nil {
		return e
	}
	return tx.Commit()
}

func (s *AuthStore) FinishSMSChallengeSend(ctx context.Context, id string, sent bool) error {
	_, e := s.DB.ExecContext(ctx, `UPDATE platform_sms_challenges SET
 sent_at=CASE WHEN $2 THEN clock_timestamp() ELSE NULL END,
 consumed_at=CASE WHEN $2 THEN consumed_at ELSE COALESCE(consumed_at,clock_timestamp()) END,
 send_retry_at=CASE WHEN $2 THEN NULL ELSE clock_timestamp()+($3*interval '1 second') END
 WHERE id=$1 AND sent_at IS NULL`, id, sent, service.SMSCodeRetrySeconds)
	return e
}

func (s *AuthStore) ConsumeSMS(ctx context.Context, c service.SMSChallenge, fn func(service.SMSAuthTx) error) error {
	tx, e := s.DB.BeginTx(ctx, nil)
	if e != nil {
		return e
	}
	defer tx.Rollback() //nolint:errcheck // Best-effort cleanup after commit or original transaction failure.
	if e = lockAdminInitialization(ctx, tx); e != nil {
		return e
	}
	policy, err := readSMSPolicy(ctx, tx)
	if err != nil {
		return err
	}
	if !policy.Enabled {
		return service.Fail("sms_code_disabled", 403, "当前部署未启用短信验证码登录，请使用邮箱登录或联系管理员")
	}
	var hash string
	var attempts int
	var valid bool
	e = tx.QueryRowContext(ctx, `SELECT code_hash,attempts, consumed_at IS NULL AND expires_at>now() FROM platform_sms_challenges WHERE id::text=$1 AND phone=$2 AND purpose=$3 FOR UPDATE`,
		c.ID, c.Phone, c.Purpose).Scan(&hash, &attempts, &valid)
	if errors.Is(e, sql.ErrNoRows) {
		return invalidCode()
	}
	if e != nil {
		return e
	}
	if !valid || attempts >= 5 {
		return invalidCode()
	}
	if hash != c.Hash {
		_, e = tx.ExecContext(ctx, `UPDATE platform_sms_challenges SET attempts=attempts+1 WHERE id::text=$1`, c.ID)
		if e != nil {
			return e
		}
		if e = tx.Commit(); e != nil {
			return e
		}
		return invalidCode()
	}
	if _, e = tx.ExecContext(ctx, `SELECT pg_advisory_xact_lock(hashtextextended($1,0))`, "sms-account:"+c.Phone); e != nil {
		return e
	}
	if e = fn(&authTx{tx: tx, initCredits: s.InitCredits, rewardReferral: s.RewardReferral, hostInstall: s.HostInstall}); e != nil {
		return e
	}
	_, e = tx.ExecContext(ctx, `UPDATE platform_sms_challenges SET consumed_at=now() WHERE id::text=$1`, c.ID)
	if e != nil {
		return e
	}
	return tx.Commit()
}

func (t *authTx) FindAccountByPhone(ctx context.Context, phone string) (service.Account, error) {
	var a service.Account
	e := t.tx.QueryRowContext(ctx, `SELECT id,COALESCE(email,''),COALESCE(phone,''),name,email_verified,phone_verified,is_platform_admin,platform_admin_version,created_at,coalesce(password_hash,'') FROM platform_accounts WHERE mcp_workspace_id IS NULL AND phone=$1 FOR UPDATE`, phone).
		Scan(&a.ID, &a.Email, &a.Phone, &a.Name, &a.EmailVerified, &a.PhoneVerified, &a.IsPlatformAdmin, &a.PlatformAdminVersion, &a.CreatedAt, &a.PasswordHash)
	if errors.Is(e, sql.ErrNoRows) {
		return a, service.ErrNotFound
	}
	return a, e
}

func (t *authTx) VerifyPhone(ctx context.Context, id string) error {
	_, e := t.tx.ExecContext(ctx, `UPDATE platform_accounts SET phone_verified=true WHERE id=$1`, id)
	if e != nil {
		return e
	}
	return t.settleReferral(ctx, id)
}
