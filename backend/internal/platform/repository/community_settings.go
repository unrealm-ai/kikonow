package repository

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"

	"github.com/unrealm-ai/kikoteam/backend/internal/platform/service"
)

type CommunitySettingsStore struct{ DB *sql.DB }

func (s *CommunitySettingsStore) ReadAdmin(ctx context.Context, actor string) (service.CommunitySettings, bool, error) {
	var out service.CommunitySettings
	var version sql.NullInt64
	var enabled sql.NullBool
	var groupsRaw, contactsRaw []byte
	err := s.DB.QueryRowContext(ctx, `SELECT settings.version,settings.enabled,settings.groups,settings.contacts
 FROM platform_accounts a LEFT JOIN platform_community_settings settings ON settings.singleton
 WHERE a.id=$1 AND a.is_platform_admin`, actor).Scan(&version, &enabled, &groupsRaw, &contactsRaw)
	if errors.Is(err, sql.ErrNoRows) {
		return out, false, service.Fail("platform_admin_required", 403, "需要平台管理员权限")
	}
	if err != nil {
		return out, false, err
	}
	if !version.Valid {
		return out, false, nil
	}
	out, err = decodeCommunitySettingsRow(version.Int64, enabled.Bool, groupsRaw, contactsRaw)
	return out, true, err
}

func (s *CommunitySettingsStore) SaveAdmin(
	ctx context.Context,
	actor string,
	version int64,
	enabled bool,
	groups []service.CommunityGroup,
	contacts []service.CommunityContact,
) (service.CommunitySettings, error) {
	var out service.CommunitySettings
	groupsJSON, err := json.Marshal(groups)
	if err != nil {
		return out, err
	}
	contactsJSON, err := json.Marshal(contacts)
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
		row = tx.QueryRowContext(ctx, `INSERT INTO platform_community_settings(singleton,version,enabled,groups,contacts,updated_by)
 VALUES(true,1,$1,$2::jsonb,$3::jsonb,$4) ON CONFLICT DO NOTHING RETURNING version,enabled,groups,contacts`,
			enabled, string(groupsJSON), string(contactsJSON), actor)
	} else {
		row = tx.QueryRowContext(ctx, `UPDATE platform_community_settings
 SET version=version+1,enabled=$1,groups=$2::jsonb,contacts=$3::jsonb,updated_by=$4,updated_at=now()
 WHERE singleton AND version=$5 RETURNING version,enabled,groups,contacts`,
			enabled, string(groupsJSON), string(contactsJSON), actor, version)
	}
	var savedVersion int64
	var savedEnabled bool
	var savedGroups, savedContacts []byte
	err = row.Scan(&savedVersion, &savedEnabled, &savedGroups, &savedContacts)
	if errors.Is(err, sql.ErrNoRows) {
		return out, service.Fail("community_settings_version_conflict", 409, "用户群与联系方式设置已更新，请刷新后重试")
	}
	if err != nil {
		return out, err
	}
	out, err = decodeCommunitySettingsRow(savedVersion, savedEnabled, savedGroups, savedContacts)
	if err != nil {
		return out, err
	}
	return out, tx.Commit()
}

func (s *CommunitySettingsStore) ReadPublic(ctx context.Context) (service.CommunitySettings, bool, error) {
	var version int64
	var enabled bool
	var groupsRaw, contactsRaw []byte
	err := s.DB.QueryRowContext(ctx, `SELECT version,enabled,groups,contacts FROM platform_community_settings WHERE singleton`).
		Scan(&version, &enabled, &groupsRaw, &contactsRaw)
	if errors.Is(err, sql.ErrNoRows) {
		return service.CommunitySettings{}, false, nil
	}
	if err != nil {
		return service.CommunitySettings{}, false, err
	}
	out, err := decodeCommunitySettingsRow(version, enabled, groupsRaw, contactsRaw)
	return out, true, err
}

func decodeCommunitySettingsRow(version int64, enabled bool, groupsRaw, contactsRaw []byte) (service.CommunitySettings, error) {
	out := service.CommunitySettings{
		Version:  version,
		Source:   "database",
		Enabled:  enabled,
		Groups:   []service.CommunityGroup{},
		Contacts: []service.CommunityContact{},
	}
	if len(groupsRaw) > 0 {
		if err := json.Unmarshal(groupsRaw, &out.Groups); err != nil {
			return service.CommunitySettings{}, err
		}
	}
	if len(contactsRaw) > 0 {
		if err := json.Unmarshal(contactsRaw, &out.Contacts); err != nil {
			return service.CommunitySettings{}, err
		}
	}
	return out, nil
}
