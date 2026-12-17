package repository

import (
	"context"
	"time"

	"github.com/unrealm-ai/kikoteam/backend/internal/platform/service"
)

type LocalFirstRunStore struct{ Auth *AuthStore }

func (s *LocalFirstRunStore) Initialize(ctx context.Context, account service.Account, w service.Workspace, hash string, expiry time.Time) (bool, error) {
	tx, err := s.Auth.DB.BeginTx(ctx, nil)
	if err != nil {
		return false, err
	}
	defer tx.Rollback() //nolint:errcheck // Commit owns success.
	if err := lockAdminInitialization(ctx, tx); err != nil {
		return false, err
	}
	var empty bool
	if err := tx.QueryRowContext(ctx, `SELECT NOT EXISTS (SELECT FROM platform_accounts)`).Scan(&empty); err != nil || !empty {
		return false, err
	}
	auth := &authTx{tx: tx, initCredits: s.Auth.InitCredits}
	if err := auth.CreateAccount(ctx, account); err != nil {
		return false, err
	}
	if err := auth.CreatePersonalWorkspace(ctx, account.ID, w); err != nil {
		return false, err
	}
	if _, err := tx.ExecContext(ctx, "UPDATE platform_admin_state SET initialized_by=NULL,initialized_at=NULL WHERE singleton"); err != nil {
		return false, err
	}
	if err := claimInitialAdmin(ctx, tx, account.ID); err != nil {
		return false, err
	}
	_, err = tx.ExecContext(ctx, `INSERT INTO platform_local_first_run(account_id,workspace_id,login_hash,login_expires_at)
 VALUES($1,$2,$3,$4)`, account.ID, w.ID, hash, expiry)
	if err != nil {
		return false, err
	}
	return true, tx.Commit()
}

func (s *LocalFirstRunStore) Redeem(ctx context.Context, offer, session string, expiry time.Time) error {
	// Consumption and creating the HTTP session are one statement, so even
	// concurrent redemptions can never issue more than one cookie.
	result, err := s.Auth.DB.ExecContext(ctx, `WITH redeemed AS (
 UPDATE platform_local_first_run SET login_hash=NULL
 WHERE singleton AND login_hash=$1 AND login_expires_at>now()
 RETURNING account_id
 ) INSERT INTO platform_sessions(token_hash,account_id,expires_at)
 SELECT $2,account_id,$3 FROM redeemed`, offer, session, expiry)
	if err != nil {
		return err
	}
	n, err := result.RowsAffected()
	if err == nil && n != 1 {
		return service.Fail("local_first_run_login_invalid", 401, "本地自动登录链接无效或已过期")
	}
	return err
}
