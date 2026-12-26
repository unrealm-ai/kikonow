package repository

import (
	"context"
	"database/sql"
	"errors"

	"github.com/unrealm-ai/kikonow/backend/internal/platform/service"
)

type SMSSettingsStore struct{ DB *sql.DB }

func (s *SMSSettingsStore) Read(ctx context.Context) (r service.SMSSettingsRecord, e error) {
	e = s.DB.QueryRowContext(ctx, `SELECT version, enabled, provider, sign_name, template_code, region, sdk_app_id, access_key_id, template_include_ttl, access_key_secret_ciphertext FROM platform_sms_settings WHERE singleton`).
		Scan(&r.Version, &r.Enabled, &r.Provider, &r.SignName, &r.TemplateCode, &r.Region, &r.SDKAppID, &r.AccessKeyID, &r.TemplateIncludeTTL, &r.Ciphertext)
	if errors.Is(e, sql.ErrNoRows) {
		e = nil
	}
	return r, e
}

func (s *SMSSettingsStore) ReadPolicy(ctx context.Context) (service.SMSPolicy, error) {
	return readSMSPolicy(ctx, s.DB)
}

func readSMSPolicy(ctx context.Context, db querier) (service.SMSPolicy, error) {
	var policy service.SMSPolicy
	err := db.QueryRowContext(ctx, `SELECT enabled FROM platform_sms_settings WHERE singleton`).Scan(&policy.Enabled)
	if errors.Is(err, sql.ErrNoRows) {
		return policy, nil
	}
	return policy, err
}

func (s *SMSSettingsStore) RequireAdmin(ctx context.Context, actor string) error {
	_, err := mailAdminEmail(ctx, s.DB, actor, false)
	return err
}

func (s *SMSSettingsStore) Save(ctx context.Context, actor string, version int64, r service.SMSSettingsRecord) (service.SMSSettingsRecord, error) {
	tx, err := s.DB.BeginTx(ctx, nil)
	if err != nil {
		return service.SMSSettingsRecord{}, err
	}
	defer tx.Rollback() //nolint:errcheck // Commit or the original error determines the result.
	if err = lockAdminStateRow(ctx, tx); err != nil {
		return service.SMSSettingsRecord{}, err
	}
	if _, err = mailAdminEmail(ctx, tx, actor, true); err != nil {
		return service.SMSSettingsRecord{}, err
	}
	if !r.Enabled {
		if err = requireNonSMSLoginableAdmin(ctx, tx, nil); err != nil {
			return service.SMSSettingsRecord{}, err
		}
	}
	args := []any{r.Enabled, r.Provider, r.SignName, r.TemplateCode, r.Region, r.SDKAppID, r.AccessKeyID, r.TemplateIncludeTTL, r.Ciphertext, actor}
	if version == 0 {
		err = tx.QueryRowContext(ctx, `INSERT INTO platform_sms_settings(singleton,version,enabled,provider,sign_name,template_code,region,sdk_app_id,access_key_id,template_include_ttl,access_key_secret_ciphertext,updated_by)
		 VALUES(true,1,$1,$2,$3,$4,$5,$6,$7,$8,$9,$10) ON CONFLICT (singleton) DO NOTHING RETURNING version`, args...).Scan(&r.Version)
	} else {
		err = tx.QueryRowContext(ctx, `UPDATE platform_sms_settings SET version=version+1,enabled=$1,provider=$2,sign_name=$3,template_code=$4,
		 region=$5,sdk_app_id=$6,access_key_id=$7,template_include_ttl=$8,access_key_secret_ciphertext=$9,updated_by=$10,updated_at=now() WHERE singleton AND version=$11 RETURNING version`, append(args, version)...).Scan(&r.Version)
	}
	if errors.Is(err, sql.ErrNoRows) {
		err = service.SMSSettingsConflict()
	}
	if err != nil {
		return service.SMSSettingsRecord{}, err
	}
	return r, tx.Commit()
}

func requireNonSMSLoginableAdmin(ctx context.Context, db querier, excluding *string) error {
	mailPolicy, err := readMailPolicy(ctx, db)
	if err != nil {
		return err
	}
	wechatEnabled, err := readWechatLoginEnabled(ctx, db)
	if err != nil {
		return err
	}
	var available bool
	err = db.QueryRowContext(ctx, `SELECT EXISTS (SELECT 1 FROM platform_accounts
		WHERE is_platform_admin AND (
			(COALESCE(email,'') <> '' AND (COALESCE(password_hash,'') <> '' OR ($2 AND email_verified)))
			OR ($3 AND EXISTS (SELECT 1 FROM platform_account_wechat_identities w WHERE w.account_id = platform_accounts.id))
		)
		AND ($1::uuid IS NULL OR id <> $1))`, excluding, mailPolicy.Enabled, wechatEnabled).Scan(&available)
	if err != nil {
		return err
	}
	if !available {
		return service.Fail("platform_admin_login_required", 409, "关闭短信后须保留至少一位可通过邮箱或微信登录的平台管理员；请先为管理员配置其他登录方式")
	}
	return nil
}
