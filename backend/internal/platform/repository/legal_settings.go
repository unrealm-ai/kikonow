package repository

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"

	"github.com/unrealm-ai/kikonow/backend/internal/platform/service"
)

type LegalSettingsStore struct{ DB *sql.DB }

func (s *LegalSettingsStore) ReadAdmin(ctx context.Context, actor string) (service.LegalSettings, bool, error) {
	var out service.LegalSettings
	var version sql.NullInt64
	var enabled, requireConsent sql.NullBool
	var docsRaw []byte
	var updatedAt sql.NullTime
	err := s.DB.QueryRowContext(ctx, `SELECT settings.version,settings.enabled,settings.require_consent_on_register,settings.documents,settings.updated_at
 FROM platform_accounts a LEFT JOIN platform_legal_settings settings ON settings.singleton
 WHERE a.id=$1 AND a.is_platform_admin`, actor).Scan(
		&version, &enabled, &requireConsent, &docsRaw, &updatedAt,
	)
	if errors.Is(err, sql.ErrNoRows) {
		return out, false, service.Fail("platform_admin_required", 403, "需要平台管理员权限")
	}
	if err != nil {
		return out, false, err
	}
	if !version.Valid {
		return out, false, nil
	}
	out, err = decodeLegalSettingsRow(version.Int64, enabled.Bool, requireConsent.Bool, docsRaw, updatedAt)
	return out, true, err
}

func (s *LegalSettingsStore) SaveAdmin(
	ctx context.Context,
	actor string,
	version int64,
	cfg service.LegalConfig,
) (service.LegalSettings, error) {
	var out service.LegalSettings
	docs := cfg.Documents
	if docs == nil {
		docs = []service.LegalDocument{}
	}
	docsJSON, err := json.Marshal(docs)
	if err != nil {
		return out, err
	}
	tx, err := s.DB.BeginTx(ctx, nil)
	if err != nil {
		return out, err
	}
	defer func() { _ = tx.Rollback() }() //nolint:errcheck // Commit owns success.
	if err = requireSettingsAdmin(ctx, tx, actor, true); err != nil {
		return out, err
	}
	var row *sql.Row
	if version == 0 {
		row = tx.QueryRowContext(ctx, `INSERT INTO platform_legal_settings(singleton,version,enabled,require_consent_on_register,documents,updated_by)
 VALUES(true,1,$1,$2,$3::jsonb,$4) ON CONFLICT DO NOTHING
 RETURNING version,enabled,require_consent_on_register,documents,updated_at`,
			cfg.Enabled, cfg.RequireConsentOnRegister, string(docsJSON), actor)
	} else {
		row = tx.QueryRowContext(ctx, `UPDATE platform_legal_settings
 SET version=version+1,enabled=$1,require_consent_on_register=$2,documents=$3::jsonb,updated_by=$4,updated_at=now()
 WHERE singleton AND version=$5
 RETURNING version,enabled,require_consent_on_register,documents,updated_at`,
			cfg.Enabled, cfg.RequireConsentOnRegister, string(docsJSON), actor, version)
	}
	var savedVersion int64
	var savedEnabled, savedRequireConsent bool
	var savedDocs []byte
	var savedUpdatedAt sql.NullTime
	err = row.Scan(&savedVersion, &savedEnabled, &savedRequireConsent, &savedDocs, &savedUpdatedAt)
	if errors.Is(err, sql.ErrNoRows) {
		return out, service.Fail("legal_settings_version_conflict", 409, "协议配置已更新，请刷新后重试")
	}
	if err != nil {
		return out, err
	}
	out, err = decodeLegalSettingsRow(savedVersion, savedEnabled, savedRequireConsent, savedDocs, savedUpdatedAt)
	if err != nil {
		return out, err
	}
	return out, tx.Commit()
}

func (s *LegalSettingsStore) ReadPublic(ctx context.Context) (service.LegalSettings, bool, error) {
	var version int64
	var enabled, requireConsent bool
	var docsRaw []byte
	var updatedAt sql.NullTime
	err := s.DB.QueryRowContext(ctx, `SELECT version,enabled,require_consent_on_register,documents,updated_at FROM platform_legal_settings WHERE singleton`).
		Scan(&version, &enabled, &requireConsent, &docsRaw, &updatedAt)
	if errors.Is(err, sql.ErrNoRows) {
		return service.LegalSettings{}, false, nil
	}
	if err != nil {
		return service.LegalSettings{}, false, err
	}
	out, err := decodeLegalSettingsRow(version, enabled, requireConsent, docsRaw, updatedAt)
	return out, true, err
}

func decodeLegalSettingsRow(
	version int64,
	enabled, requireConsent bool,
	docsRaw []byte,
	updatedAt sql.NullTime,
) (service.LegalSettings, error) {
	out := service.LegalSettings{
		Version: version,
		Source:  "database",
		LegalConfig: service.LegalConfig{
			Enabled:                  enabled,
			RequireConsentOnRegister: requireConsent,
			Documents:                []service.LegalDocument{},
		},
	}
	if updatedAt.Valid {
		ts := updatedAt.Time.UTC()
		out.UpdatedAt = &ts
	}
	if len(docsRaw) > 0 {
		if err := json.Unmarshal(docsRaw, &out.Documents); err != nil {
			return service.LegalSettings{}, err
		}
		if out.Documents == nil {
			out.Documents = []service.LegalDocument{}
		}
	}
	return out, nil
}
