package repository

import (
	"context"
	"database/sql"
	"errors"

	"github.com/unrealm-ai/kikonow/backend/internal/platform/service"
)

type OAuthAppStore struct{ DB *sql.DB }

const (
	githubOAuthKey = `hashtext('platform_oauth_app_configs'),hashtext('plugin/github')`
	wechatOAuthKey = `hashtext('platform_oauth_app_configs'),hashtext('auth/wechat')`
)

func readOAuthApp(ctx context.Context, q querier, provider, purpose string) (c service.OAuthAppConfig, err error) {
	err = q.QueryRowContext(ctx, `SELECT version,enabled,client_id,client_secret,legacy_grant_pin FROM platform_oauth_app_configs WHERE provider=$1 AND purpose=$2`, provider, purpose).
		Scan(&c.Version, &c.Enabled, &c.ClientID, &c.Ciphertext, &c.LegacyGrantPin)
	if errors.Is(err, sql.ErrNoRows) {
		return c, nil
	}
	return c, err
}

func readGitHubOAuthApp(ctx context.Context, tx *sql.Tx) (service.OAuthAppConfig, error) {
	return readOAuthApp(ctx, tx, "github", "plugin")
}

func readWechatOAuthApp(ctx context.Context, q querier) (service.OAuthAppConfig, error) {
	return readOAuthApp(ctx, q, "wechat", "auth")
}

func (t *pluginTx) GitHubOAuthApp(ctx context.Context) (service.OAuthAppConfig, error) {
	if _, err := t.model.tx.ExecContext(ctx, `SELECT pg_advisory_xact_lock_shared(`+githubOAuthKey+`)`); err != nil {
		return service.OAuthAppConfig{}, err
	}
	return readGitHubOAuthApp(ctx, t.model.tx)
}

func (s *OAuthAppStore) ReadGitHubAdmin(ctx context.Context, actor string) (service.OAuthAppConfig, error) {
	return s.readAdmin(ctx, actor, "github", "plugin")
}

func (s *OAuthAppStore) ReadWechatAdmin(ctx context.Context, actor string) (service.OAuthAppConfig, error) {
	return s.readAdmin(ctx, actor, "wechat", "auth")
}

func (s *OAuthAppStore) ReadWechatRuntime(ctx context.Context) (service.OAuthAppConfig, error) {
	return readWechatOAuthApp(ctx, s.DB)
}

func (s *OAuthAppStore) readAdmin(ctx context.Context, actor, provider, purpose string) (service.OAuthAppConfig, error) {
	var c service.OAuthAppConfig
	tx, err := s.DB.BeginTx(ctx, &sql.TxOptions{ReadOnly: true, Isolation: sql.LevelRepeatableRead})
	if err != nil {
		return c, err
	}
	defer func() { _ = tx.Rollback() }() //nolint:errcheck // Commit owns success.
	if err = requireSettingsAdmin(ctx, tx, actor, false); err != nil {
		return c, err
	}
	c, err = readOAuthApp(ctx, tx, provider, purpose)
	if err != nil {
		return c, err
	}
	return c, tx.Commit()
}

func (s *OAuthAppStore) UpdateGitHubAdmin(ctx context.Context, actor string, apply func(service.OAuthAppConfig) (service.OAuthAppConfig, error)) (service.OAuthAppConfig, error) {
	var c service.OAuthAppConfig
	tx, err := s.DB.BeginTx(ctx, nil)
	if err != nil {
		return c, err
	}
	defer func() { _ = tx.Rollback() }() //nolint:errcheck // Commit owns success.
	if err = requireSettingsAdmin(ctx, tx, actor, true); err != nil {
		return c, err
	}
	if _, err = tx.ExecContext(ctx, `SELECT pg_advisory_xact_lock(`+githubOAuthKey+`)`); err != nil {
		return c, err
	}
	c, err = readGitHubOAuthApp(ctx, tx)
	if err != nil {
		return c, err
	}
	c, err = apply(c)
	if err != nil {
		return c, err
	}
	if err = upsertOAuthApp(ctx, tx, "github", "plugin", c, actor); err != nil {
		return c, err
	}
	return c, tx.Commit()
}

func (s *OAuthAppStore) UpdateWechatAdmin(ctx context.Context, actor string, apply func(service.OAuthAppConfig) (service.OAuthAppConfig, error)) (service.OAuthAppConfig, error) {
	var c service.OAuthAppConfig
	tx, err := s.DB.BeginTx(ctx, nil)
	if err != nil {
		return c, err
	}
	defer func() { _ = tx.Rollback() }() //nolint:errcheck // Commit owns success.
	if err = lockAdminStateRow(ctx, tx); err != nil {
		return c, err
	}
	if err = requireSettingsAdmin(ctx, tx, actor, true); err != nil {
		return c, err
	}
	if _, err = tx.ExecContext(ctx, `SELECT pg_advisory_xact_lock(`+wechatOAuthKey+`)`); err != nil {
		return c, err
	}
	before, err := readWechatOAuthApp(ctx, tx)
	if err != nil {
		return c, err
	}
	c, err = apply(before)
	if err != nil {
		return c, err
	}
	if before.Enabled && !c.Enabled {
		if err = requireNonWechatLoginableAdmin(ctx, tx, nil); err != nil {
			return c, err
		}
	}
	if err = upsertOAuthApp(ctx, tx, "wechat", "auth", c, actor); err != nil {
		return c, err
	}
	return c, tx.Commit()
}

func upsertOAuthApp(ctx context.Context, tx *sql.Tx, provider, purpose string, c service.OAuthAppConfig, actor string) error {
	_, err := tx.ExecContext(ctx, `INSERT INTO platform_oauth_app_configs(provider,purpose,version,enabled,client_id,client_secret,legacy_grant_pin,updated_by)
 VALUES($1,$2,$3,$4,$5,COALESCE($6::bytea,''::bytea),$7,$8) ON CONFLICT(provider,purpose) DO UPDATE SET
 version=EXCLUDED.version,enabled=EXCLUDED.enabled,client_id=EXCLUDED.client_id,client_secret=EXCLUDED.client_secret,legacy_grant_pin=EXCLUDED.legacy_grant_pin,updated_by=EXCLUDED.updated_by,updated_at=now()`,
		provider, purpose, c.Version, c.Enabled, c.ClientID, c.Ciphertext, c.LegacyGrantPin, actor)
	return err
}

func readWechatLoginEnabled(ctx context.Context, db querier) (bool, error) {
	var enabled bool
	err := db.QueryRowContext(ctx, `SELECT EXISTS (SELECT 1 FROM platform_oauth_app_configs WHERE provider='wechat' AND purpose='auth' AND enabled AND COALESCE(client_id,'') <> '' AND octet_length(client_secret) > 0)`).Scan(&enabled)
	return enabled, err
}

func requireNonWechatLoginableAdmin(ctx context.Context, db querier, excluding *string) error {
	mailPolicy, err := readMailPolicy(ctx, db)
	if err != nil {
		return err
	}
	smsPolicy, err := readSMSPolicy(ctx, db)
	if err != nil {
		return err
	}
	var available bool
	err = db.QueryRowContext(ctx, `SELECT EXISTS (SELECT 1 FROM platform_accounts
		WHERE mcp_workspace_id IS NULL AND is_platform_admin
		AND (
			(COALESCE(email,'') <> '' AND (COALESCE(password_hash,'') <> '' OR ($2 AND email_verified)))
			OR ($3 AND phone_verified AND COALESCE(phone,'') <> '')
		)
		AND ($1::uuid IS NULL OR id <> $1))`, excluding, mailPolicy.Enabled, smsPolicy.Enabled).Scan(&available)
	if err != nil {
		return err
	}
	if !available {
		return service.Fail("platform_admin_login_required", 409, "关闭微信登录后须保留至少一位可通过邮箱或短信登录的平台管理员；请先为管理员绑定邮箱和密码")
	}
	return nil
}
