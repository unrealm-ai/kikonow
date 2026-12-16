package repository

import (
	"context"
	"database/sql"
	"errors"
	"net/netip"
	"sync/atomic"

	"github.com/unrealm-ai/kikoteam/backend/internal/platform/service"
)

type MCPNetworkSettingsStore struct {
	DB          *sql.DB
	LegacyValue string
	imported    atomic.Bool
}

func (s *MCPNetworkSettingsStore) EnsureImported(ctx context.Context) error {
	if s.imported.Load() {
		return nil
	}
	if err := s.importLegacy(ctx, s.LegacyValue); err != nil {
		return err
	}
	s.imported.Store(true)
	return nil
}

func (s *MCPNetworkSettingsStore) importLegacy(ctx context.Context, raw string) error {
	var exists bool
	if err := s.DB.QueryRowContext(ctx, `SELECT EXISTS(SELECT 1 FROM platform_mcp_network_settings WHERE singleton)`).Scan(&exists); err != nil || exists {
		return err
	}
	prefixes, err := service.ParseMCPPrivateCIDRs(raw, false)
	if err != nil {
		return err
	}
	_, err = s.DB.ExecContext(ctx, `INSERT INTO platform_mcp_network_settings(private_cidrs) VALUES($1) ON CONFLICT DO NOTHING`, service.FormatMCPPrivateCIDRs(prefixes))
	return err
}

func (s *MCPNetworkSettingsStore) Allowed(ctx context.Context) ([]netip.Prefix, error) {
	if err := s.EnsureImported(ctx); err != nil {
		return nil, err
	}
	var raw string
	if err := s.DB.QueryRowContext(ctx, `SELECT private_cidrs FROM platform_mcp_network_settings WHERE singleton`).Scan(&raw); err != nil {
		return nil, err
	}
	return service.ParseMCPPrivateCIDRs(raw, false)
}

func (s *MCPNetworkSettingsStore) Admin(ctx context.Context, actor string) (out service.MCPNetworkSettings, err error) {
	if err = s.EnsureImported(ctx); err != nil {
		return
	}
	err = s.DB.QueryRowContext(ctx, `SELECT s.version,s.private_cidrs
 FROM platform_accounts a CROSS JOIN platform_mcp_network_settings s
 WHERE s.singleton AND a.id=$1 AND a.is_platform_admin`, actor).Scan(&out.Version, &out.PrivateCIDRs)
	if errors.Is(err, sql.ErrNoRows) {
		err = service.Fail("platform_admin_required", 403, "需要平台管理员权限")
	}
	return
}

func (s *MCPNetworkSettingsStore) Save(ctx context.Context, actor string, patch service.MCPNetworkSettingsPatch) (out service.MCPNetworkSettings, err error) {
	if err = s.EnsureImported(ctx); err != nil {
		return
	}
	tx, err := s.DB.BeginTx(ctx, nil)
	if err != nil {
		return out, err
	}
	defer tx.Rollback() //nolint:errcheck // Commit owns success.
	if err = requireSettingsAdmin(ctx, tx, actor, true); err != nil {
		return out, err
	}
	if patch.Version <= 0 || patch.PrivateCIDRs == nil {
		return out, service.Fail("invalid_request", 400, "请提供当前版本及 MCP 私网 CIDR 列表")
	}
	prefixes, err := service.ParseMCPPrivateCIDRs(*patch.PrivateCIDRs, true)
	if err != nil {
		return out, err
	}
	err = tx.QueryRowContext(ctx, `UPDATE platform_mcp_network_settings SET version=version+1,private_cidrs=$1,updated_by=$2,updated_at=now()
 WHERE singleton AND version=$3 RETURNING version,private_cidrs`, service.FormatMCPPrivateCIDRs(prefixes), actor, patch.Version).Scan(&out.Version, &out.PrivateCIDRs)
	if errors.Is(err, sql.ErrNoRows) {
		return out, service.Fail("mcp_network_settings_version_conflict", 409, "MCP 私网设置已更新，请刷新后重试")
	}
	if err != nil {
		return out, err
	}
	return out, tx.Commit()
}
