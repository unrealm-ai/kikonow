package repository

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"

	"github.com/unrealm-ai/kikoteam/backend/internal/platform/service"
)

type SiteSettingsStore struct{ DB *sql.DB }

func (s *SiteSettingsStore) ReadAdmin(ctx context.Context, actor string) (service.SiteSettings, bool, error) {
	var out service.SiteSettings
	var version sql.NullInt64
	var wechatQR, contactPhone, icpFiling, publicSecurity, companyName, companyWebsite sql.NullString
	var emailsRaw []byte
	err := s.DB.QueryRowContext(ctx, `SELECT settings.version,settings.wechat_group_qr,settings.contact_emails,settings.contact_phone,settings.icp_filing,settings.public_security_filing,settings.company_name,settings.company_website
 FROM platform_accounts a LEFT JOIN platform_site_settings settings ON settings.singleton
 WHERE a.id=$1 AND a.is_platform_admin`, actor).Scan(
		&version, &wechatQR, &emailsRaw, &contactPhone, &icpFiling, &publicSecurity, &companyName, &companyWebsite,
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
	out, err = decodeSiteSettingsRow(
		version.Int64,
		wechatQR.String,
		emailsRaw,
		contactPhone.String,
		icpFiling.String,
		publicSecurity.String,
		companyName.String,
		companyWebsite.String,
	)
	return out, true, err
}

func (s *SiteSettingsStore) SaveAdmin(
	ctx context.Context,
	actor string,
	version int64,
	cfg service.SiteConfig,
) (service.SiteSettings, error) {
	var out service.SiteSettings
	emails := cfg.ContactEmails
	if emails == nil {
		emails = []string{}
	}
	emailsJSON, err := json.Marshal(emails)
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
		row = tx.QueryRowContext(ctx, `INSERT INTO platform_site_settings(singleton,version,wechat_group_qr,contact_emails,contact_phone,icp_filing,public_security_filing,company_name,company_website,updated_by)
 VALUES(true,1,$1,$2::jsonb,$3,$4,$5,$6,$7,$8) ON CONFLICT DO NOTHING
 RETURNING version,wechat_group_qr,contact_emails,contact_phone,icp_filing,public_security_filing,company_name,company_website`,
			cfg.WechatGroupQR, string(emailsJSON), cfg.ContactPhone, cfg.ICPFiling, cfg.PublicSecurityFiling, cfg.CompanyName, cfg.CompanyWebsite, actor)
	} else {
		row = tx.QueryRowContext(ctx, `UPDATE platform_site_settings
 SET version=version+1,wechat_group_qr=$1,contact_emails=$2::jsonb,contact_phone=$3,icp_filing=$4,public_security_filing=$5,company_name=$6,company_website=$7,updated_by=$8,updated_at=now()
 WHERE singleton AND version=$9
 RETURNING version,wechat_group_qr,contact_emails,contact_phone,icp_filing,public_security_filing,company_name,company_website`,
			cfg.WechatGroupQR, string(emailsJSON), cfg.ContactPhone, cfg.ICPFiling, cfg.PublicSecurityFiling, cfg.CompanyName, cfg.CompanyWebsite, actor, version)
	}
	var savedVersion int64
	var savedQR, savedPhone, savedICP, savedPublicSec, savedCompanyName, savedCompanyWebsite string
	var savedEmails []byte
	err = row.Scan(&savedVersion, &savedQR, &savedEmails, &savedPhone, &savedICP, &savedPublicSec, &savedCompanyName, &savedCompanyWebsite)
	if errors.Is(err, sql.ErrNoRows) {
		return out, service.Fail("site_settings_version_conflict", 409, "站点配置已更新，请刷新后重试")
	}
	if err != nil {
		return out, err
	}
	out, err = decodeSiteSettingsRow(savedVersion, savedQR, savedEmails, savedPhone, savedICP, savedPublicSec, savedCompanyName, savedCompanyWebsite)
	if err != nil {
		return out, err
	}
	return out, tx.Commit()
}

func (s *SiteSettingsStore) ReadPublic(ctx context.Context) (service.SiteSettings, bool, error) {
	var version int64
	var wechatQR, contactPhone, icpFiling, publicSecurity, companyName, companyWebsite string
	var emailsRaw []byte
	err := s.DB.QueryRowContext(ctx, `SELECT version,wechat_group_qr,contact_emails,contact_phone,icp_filing,public_security_filing,company_name,company_website FROM platform_site_settings WHERE singleton`).
		Scan(&version, &wechatQR, &emailsRaw, &contactPhone, &icpFiling, &publicSecurity, &companyName, &companyWebsite)
	if errors.Is(err, sql.ErrNoRows) {
		return service.SiteSettings{}, false, nil
	}
	if err != nil {
		return service.SiteSettings{}, false, err
	}
	out, err := decodeSiteSettingsRow(version, wechatQR, emailsRaw, contactPhone, icpFiling, publicSecurity, companyName, companyWebsite)
	return out, true, err
}

func decodeSiteSettingsRow(
	version int64,
	wechatQR string,
	emailsRaw []byte,
	contactPhone, icpFiling, publicSecurity, companyName, companyWebsite string,
) (service.SiteSettings, error) {
	out := service.SiteSettings{
		Version: version,
		Source:  "database",
		SiteConfig: service.SiteConfig{
			WechatGroupQR:        wechatQR,
			ContactEmails:        []string{},
			ContactPhone:         contactPhone,
			ICPFiling:            icpFiling,
			PublicSecurityFiling: publicSecurity,
			CompanyName:          companyName,
			CompanyWebsite:       companyWebsite,
		},
	}
	if len(emailsRaw) > 0 {
		if err := json.Unmarshal(emailsRaw, &out.ContactEmails); err != nil {
			return service.SiteSettings{}, err
		}
		if out.ContactEmails == nil {
			out.ContactEmails = []string{}
		}
	}
	return out, nil
}
