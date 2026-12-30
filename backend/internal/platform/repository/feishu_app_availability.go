package repository

import (
	"context"
	"database/sql"
	"errors"

	"github.com/unrealm-ai/kikonow/backend/internal/platform/service"
)

func (t *setupTx) QueueFeishuAvailability(ctx context.Context, b service.ChannelBinding, actor string) (string, error) {
	var status string
	err := t.tx.QueryRowContext(ctx, `UPDATE platform_feishu_permission_checks
		SET availability_requested_by=CASE WHEN availability_status IN ('waiting_permission','applying') THEN availability_requested_by ELSE $3::uuid END,
		availability_status=CASE WHEN availability_status IN ('waiting_permission','applying') THEN availability_status ELSE 'waiting_permission' END,
		availability_next_check_at=now(),next_check_at=now()
		WHERE binding_id=$1 AND connection_generation=$2 RETURNING availability_status`, b.ID, b.Generation, actor).Scan(&status)
	return status, err
}

func (s *ChannelStore) ClaimFeishuAvailabilityCheck(ctx context.Context) (*service.FeishuPermissionClaim, error) {
	return s.claimFeishuCheck(ctx, feishuCheckCandidate+`
		AND c.availability_status IN ('waiting_permission','applying') AND c.availability_next_check_at<=now()
		ORDER BY c.availability_next_check_at,c.binding_id LIMIT 1 FOR UPDATE OF c SKIP LOCKED`)
}

func (s *ChannelStore) FinishFeishuAvailabilityCheck(ctx context.Context, claim service.FeishuPermissionClaim) error {
	_, err := s.DB.ExecContext(ctx, `UPDATE platform_feishu_permission_checks
		SET availability_next_check_at=now()+interval '30 seconds',lease_token=NULL,lease_until=NULL
		WHERE binding_id=$1 AND connection_generation=$2 AND lease_token=$3 AND lease_until>now()`,
		claim.Binding.ID, claim.Binding.Generation, claim.Token)
	return err
}

func (s *ChannelStore) FeishuAvailabilityStatus(ctx context.Context, b service.ChannelBinding) (string, error) {
	var status string
	err := s.DB.QueryRowContext(ctx, `SELECT availability_status FROM platform_feishu_permission_checks
		WHERE binding_id=$1 AND connection_generation=$2`, b.ID, b.Generation).Scan(&status)
	if errors.Is(err, sql.ErrNoRows) {
		return "", nil
	}
	return status, err
}

func (s *ChannelStore) SetFeishuAvailability(ctx context.Context, claim service.FeishuPermissionClaim, old, status string) error {
	b := claim.Binding
	result, err := s.DB.ExecContext(ctx, `UPDATE platform_feishu_permission_checks c SET availability_status=$5
		FROM platform_channel_bindings b WHERE c.binding_id=$1 AND c.connection_generation=$2
		AND c.lease_token=$3 AND c.lease_until>now() AND c.availability_status=$4
		AND b.id=c.binding_id AND b.enabled AND b.connection_generation=c.connection_generation
		AND b.app_id=$6 AND b.identity_epoch=$7`, b.ID, b.Generation, claim.Token, old, status, b.AppID, b.IdentityEpoch)
	if err != nil {
		return err
	}
	n, err := result.RowsAffected()
	if err == nil && n == 0 {
		return service.Fail("feishu_supplement_binding_changed", 409, "飞书绑定或可用范围处理状态已变化")
	}
	return err
}
