package repository

import (
	"context"
	"database/sql"

	"github.com/unrealm-ai/kikoteam/backend/internal/platform/service"
)

type DeveloperModeStore struct{ DB *sql.DB }

// InitializeHostDeveloperMode changes only the initial default of a pristine host database.
func (s *DeveloperModeStore) InitializeHostDeveloperMode(ctx context.Context) error {
	tx, err := s.DB.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback() //nolint:errcheck // Commit owns successful completion.
	if err := lockAdminInitialization(ctx, tx); err != nil {
		return err
	}
	if err := initializeHostDeveloperMode(ctx, tx); err != nil {
		return err
	}
	return tx.Commit()
}

// Caller holds the same database lock as first administrator registration.
func initializeHostDeveloperMode(ctx context.Context, tx *sql.Tx) error {
	_, err := tx.ExecContext(ctx, `UPDATE platform_developer_mode_settings
 SET enabled=false,updated_at=clock_timestamp()
 WHERE singleton AND enabled AND version=0 AND updated_by IS NULL
   AND NOT EXISTS (SELECT FROM platform_accounts)
   AND NOT EXISTS (SELECT FROM platform_admin_state WHERE singleton AND initialized_at IS NOT NULL)`)
	return err
}

const developerModeRow = `SELECT version,enabled FROM platform_developer_mode_settings WHERE singleton`

func (s *DeveloperModeStore) ReadAdmin(ctx context.Context, actor string) (out service.DeveloperModeSettings, err error) {
	tx, err := s.DB.BeginTx(ctx, nil)
	if err != nil {
		return out, err
	}
	defer tx.Rollback() //nolint:errcheck // Read transaction.
	if err = requireSettingsAdmin(ctx, tx, actor, false); err != nil {
		return out, err
	}
	if err = tx.QueryRowContext(ctx, developerModeRow).Scan(&out.Version, &out.Enabled); err != nil {
		return out, err
	}
	return out, tx.Commit()
}

func (s *DeveloperModeStore) SaveAdmin(ctx context.Context, actor string, version int64, enabled bool) (out service.DeveloperModeSettings, err error) {
	tx, err := s.DB.BeginTx(ctx, nil)
	if err != nil {
		return out, err
	}
	defer tx.Rollback() //nolint:errcheck // Commit owns successful completion.
	if err = requireSettingsAdmin(ctx, tx, actor, true); err != nil {
		return out, err
	}
	if err = tx.QueryRowContext(ctx, developerModeRow+` FOR UPDATE`).Scan(&out.Version, &out.Enabled); err != nil {
		return out, err
	}
	if out.Version != version {
		return out, service.Fail("developer_mode_version_conflict", 409, "开发者模式已更新，请刷新后重试")
	}
	if out.Enabled != enabled {
		err = tx.QueryRowContext(ctx, `UPDATE platform_developer_mode_settings
 SET enabled=$1,version=version+1,updated_by=$2,updated_at=clock_timestamp()
 WHERE singleton RETURNING version,enabled`, enabled, actor).Scan(&out.Version, &out.Enabled)
		if err != nil {
			return out, err
		}
	}
	return out, tx.Commit()
}

func (t *modelTx) DeveloperModeEnabled(ctx context.Context, lock bool) (enabled bool, err error) {
	query := `SELECT enabled FROM platform_developer_mode_settings WHERE singleton`
	if lock {
		query += ` FOR SHARE`
	}
	err = t.tx.QueryRowContext(ctx, query).Scan(&enabled)
	return enabled, err
}
