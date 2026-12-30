package repository

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"time"

	"github.com/unrealm-ai/kikonow/backend/internal/platform/service"
)

type WecomPermissionHealthStore struct{ DB *sql.DB }

const wecomHealthEligible = `b.provider='wecom' AND b.enabled AND b.external_tenant_id<>'' AND b.identity_verified_generation=b.connection_generation AND a.enabled`
const wecomHealthSame = `h.connection_generation=b.connection_generation AND h.config_revision=b.config_revision AND h.identity_epoch=b.identity_epoch`

func (s *WecomPermissionHealthStore) Read(ctx context.Context, b service.ChannelBinding, actor string, refresh bool) (service.WecomPermissionHealthView, error) {
	out := service.WecomPermissionHealthView{BindingID: b.ID, Generation: b.Generation, Revision: b.Revision, Results: service.WecomPermissionResults()}
	if b.ID == "" {
		return out, nil
	}
	tx, e := s.DB.BeginTx(ctx, nil)
	if e != nil {
		return out, e
	}
	defer func() { _ = tx.Rollback() }() //nolint:errcheck // Commit owns success.
	var enabled bool
	e = tx.QueryRowContext(ctx, `SELECT (`+wecomHealthEligible+`) FROM platform_channel_bindings b JOIN platform_agents a ON a.id=b.agent_id
 WHERE b.id=$1 AND b.workspace_id=$2 AND b.agent_id=$3 AND b.connection_generation=$4 AND b.config_revision=$5 AND b.identity_epoch=$6
 AND EXISTS(SELECT 1 FROM platform_members m WHERE m.workspace_id=b.workspace_id AND m.user_id=$7 AND m.status='active' AND platform_can_manage_agent(b.workspace_id,b.agent_id,m.user_id)) FOR UPDATE OF b`,
		b.ID, b.WorkspaceID, b.AgentID, b.Generation, b.Revision, b.IdentityEpoch, actor).Scan(&enabled)
	if errors.Is(e, sql.ErrNoRows) {
		return out, service.Fail("channel_changed", 409, "连接或权限已变化")
	}
	if e != nil {
		return out, e
	}
	if !enabled {
		return out, tx.Commit()
	}
	if refresh {
		_, e = tx.ExecContext(ctx, `INSERT INTO platform_wecom_permission_health(binding_id,connection_generation,config_revision,identity_epoch)
  VALUES($1,$2,$3,$4) ON CONFLICT(binding_id) DO UPDATE SET next_check_at=now(),
  connection_generation=EXCLUDED.connection_generation,config_revision=EXCLUDED.config_revision,identity_epoch=EXCLUDED.identity_epoch,
  results=CASE WHEN (platform_wecom_permission_health.connection_generation,platform_wecom_permission_health.config_revision,platform_wecom_permission_health.identity_epoch)=(EXCLUDED.connection_generation,EXCLUDED.config_revision,EXCLUDED.identity_epoch) THEN platform_wecom_permission_health.results ELSE '{}'::jsonb END,
  lease_token=CASE WHEN (platform_wecom_permission_health.connection_generation,platform_wecom_permission_health.config_revision,platform_wecom_permission_health.identity_epoch)=(EXCLUDED.connection_generation,EXCLUDED.config_revision,EXCLUDED.identity_epoch) THEN platform_wecom_permission_health.lease_token ELSE NULL END,
  lease_until=CASE WHEN (platform_wecom_permission_health.connection_generation,platform_wecom_permission_health.config_revision,platform_wecom_permission_health.identity_epoch)=(EXCLUDED.connection_generation,EXCLUDED.config_revision,EXCLUDED.identity_epoch) THEN platform_wecom_permission_health.lease_until ELSE NULL END`, b.ID, b.Generation, b.Revision, b.IdentityEpoch)
		if e != nil {
			return out, e
		}
	}
	var raw []byte
	e = tx.QueryRowContext(ctx, `SELECT results,(next_check_at<=now() OR COALESCE(lease_until>now(),false)) FROM platform_wecom_permission_health WHERE binding_id=$1 AND connection_generation=$2 AND config_revision=$3 AND identity_epoch=$4`, b.ID, b.Generation, b.Revision, b.IdentityEpoch).Scan(&raw, &out.Checking)
	if errors.Is(e, sql.ErrNoRows) {
		out.Checking = true
		return out, tx.Commit()
	}
	if e != nil {
		return out, e
	}
	if e = json.Unmarshal(raw, &out.Results); e != nil {
		return out, e
	}
	return out, tx.Commit()
}

// One elected Hub claims at most one active binding per poll. A stale revision
// is immediately due; a lost worker's lease expires without losing old results.
func (s *WecomPermissionHealthStore) Claim(ctx context.Context) ([]service.WecomPermissionHealthJob, error) {
	tx, e := s.DB.BeginTx(ctx, nil)
	if e != nil {
		return nil, e
	}
	defer func() { _ = tx.Rollback() }() //nolint:errcheck // Commit owns success.
	var j service.WecomPermissionHealthJob
	e = tx.QueryRowContext(ctx, `SELECT b.id,b.connection_generation,b.config_revision,b.identity_epoch,b.external_tenant_id,
 COALESCE((b.history->>'enabled')::boolean,false),
 COALESCE((SELECT i.external_chat_id FROM manager_channel_inbox i WHERE i.binding_id=b.id AND i.identity_epoch=b.identity_epoch AND i.external_tenant_id=b.external_tenant_id
 AND i.connection_generation=b.connection_generation AND i.chat_type='group' AND i.status='accepted' AND i.input_id IS NOT NULL
 AND i.created_at>=now()-interval '7 days' AND manager_channel_actor_allowed(i.principal_id,i.conversation_id,b.connection_generation)
 ORDER BY i.created_at DESC LIMIT 1),'')
 FROM platform_channel_bindings b JOIN platform_agents a ON a.id=b.agent_id LEFT JOIN platform_wecom_permission_health h ON h.binding_id=b.id
 WHERE `+wecomHealthEligible+` AND (h.binding_id IS NULL OR NOT (`+wecomHealthSame+`) OR (h.next_check_at<=now() AND (h.lease_until IS NULL OR h.lease_until<=now())))
 ORDER BY h.next_check_at NULLS FIRST,b.id LIMIT 1 FOR UPDATE OF b SKIP LOCKED`).Scan(&j.BindingID, &j.Generation, &j.Revision, &j.IdentityEpoch, &j.TenantID, &j.HistoryEnabled, &j.ChatID)
	if errors.Is(e, sql.ErrNoRows) {
		return []service.WecomPermissionHealthJob{}, nil
	}
	if e != nil {
		return nil, e
	}
	j.LeaseToken = service.NewID()
	claimed, e := tx.ExecContext(ctx, `INSERT INTO platform_wecom_permission_health(binding_id,connection_generation,config_revision,identity_epoch,lease_token,lease_until) VALUES($1,$2,$3,$4,$5,now()+interval '2 minutes')
 ON CONFLICT(binding_id) DO UPDATE SET connection_generation=EXCLUDED.connection_generation,config_revision=EXCLUDED.config_revision,identity_epoch=EXCLUDED.identity_epoch,
 results=CASE WHEN (platform_wecom_permission_health.connection_generation,platform_wecom_permission_health.config_revision,platform_wecom_permission_health.identity_epoch)=(EXCLUDED.connection_generation,EXCLUDED.config_revision,EXCLUDED.identity_epoch) THEN platform_wecom_permission_health.results ELSE '{}'::jsonb END,
 next_check_at=now(),lease_token=EXCLUDED.lease_token,lease_until=EXCLUDED.lease_until
 WHERE (platform_wecom_permission_health.connection_generation,platform_wecom_permission_health.config_revision,platform_wecom_permission_health.identity_epoch)<>(EXCLUDED.connection_generation,EXCLUDED.config_revision,EXCLUDED.identity_epoch)
 OR (platform_wecom_permission_health.next_check_at<=now() AND (platform_wecom_permission_health.lease_until IS NULL OR platform_wecom_permission_health.lease_until<=now()))`, j.BindingID, j.Generation, j.Revision, j.IdentityEpoch, j.LeaseToken)
	if e != nil {
		return nil, e
	}
	n, e := claimed.RowsAffected()
	if e != nil {
		return nil, e
	}
	if n == 0 {
		return []service.WecomPermissionHealthJob{}, tx.Commit()
	}
	return []service.WecomPermissionHealthJob{j}, tx.Commit()
}

// Authorize the selected group immediately before reading it. Observed groups
// alone do not establish permission, and the accepted caller may have lost access.
func (s *WecomPermissionHealthStore) AuthorizeHistory(ctx context.Context, j service.WecomPermissionHealthJob) error {
	if !service.ValidWecomRefreshID(j.BindingID) || !service.ValidWecomRefreshID(j.LeaseToken) || j.ChatID == "" {
		return service.Fail("invalid_permission_health", 400, "权限检测请求无效")
	}
	var ok bool
	e := s.DB.QueryRowContext(ctx, `SELECT EXISTS(SELECT 1 FROM platform_channel_bindings b JOIN platform_agents a ON a.id=b.agent_id JOIN platform_wecom_permission_health h ON h.binding_id=b.id
 WHERE b.id=$1 AND `+wecomHealthEligible+` AND `+wecomHealthSame+` AND b.connection_generation=$2 AND b.config_revision=$3 AND b.identity_epoch=$4 AND b.external_tenant_id=$5
 AND h.lease_token=$6 AND h.lease_until>now() AND COALESCE((b.history->>'enabled')::boolean,false)
 AND EXISTS(SELECT 1 FROM manager_channel_inbox i WHERE i.binding_id=b.id AND i.identity_epoch=b.identity_epoch AND i.external_tenant_id=b.external_tenant_id AND i.connection_generation=b.connection_generation
 AND i.chat_type='group' AND i.external_chat_id=$7 AND i.status='accepted' AND i.input_id IS NOT NULL AND i.created_at>=now()-interval '7 days'
 AND manager_channel_actor_allowed(i.principal_id,i.conversation_id,b.connection_generation)))`, j.BindingID, j.Generation, j.Revision, j.IdentityEpoch, j.TenantID, j.LeaseToken, j.ChatID).Scan(&ok)
	if e != nil {
		return e
	}
	if !ok {
		return service.Fail("permission_health_scope_changed", 409, "群历史权限已变化")
	}
	return nil
}

func (s *WecomPermissionHealthStore) Complete(ctx context.Context, v service.WecomPermissionHealthCompletion) error {
	if !service.ValidWecomRefreshID(v.BindingID) || !service.ValidWecomRefreshID(v.LeaseToken) || !service.ValidateWecomPermissionResults(v.Results) {
		return service.Fail("invalid_permission_health", 400, "权限检测结果无效")
	}
	now := time.Now().UTC()
	checked := make(map[string]service.WecomPermissionResult, len(v.Results))
	retrySoon := false
	for key, r := range v.Results {
		if r.Status == "not_checked" {
			if key != "messages" {
				retrySoon = true
			}
			continue
		}
		r.CheckedAt = &now
		checked[key] = r
	}
	tx, e := s.DB.BeginTx(ctx, nil)
	if e != nil {
		return e
	}
	defer func() { _ = tx.Rollback() }() //nolint:errcheck // Commit owns success.
	var id string
	e = tx.QueryRowContext(ctx, `SELECT b.id FROM platform_channel_bindings b JOIN platform_agents a ON a.id=b.agent_id WHERE b.id=$1 AND `+wecomHealthEligible+` AND b.connection_generation=$2 AND b.config_revision=$3 AND b.identity_epoch=$4 AND b.external_tenant_id=$5 FOR UPDATE OF b`, v.BindingID, v.Generation, v.Revision, v.IdentityEpoch, v.TenantID).Scan(&id)
	if errors.Is(e, sql.ErrNoRows) {
		return service.Fail("channel_changed", 409, "连接配置已变化")
	}
	if e != nil {
		return e
	}
	// Keep a previously confirmed authorization problem visible through a
	// transient network/protocol failure; only a definitive new result clears it.
	var previousRaw []byte
	e = tx.QueryRowContext(ctx, `SELECT results FROM platform_wecom_permission_health WHERE binding_id=$1 AND connection_generation=$2 AND config_revision=$3 AND identity_epoch=$4 AND lease_token=$5 AND lease_until>now() FOR UPDATE`, v.BindingID, v.Generation, v.Revision, v.IdentityEpoch, v.LeaseToken).Scan(&previousRaw)
	if errors.Is(e, sql.ErrNoRows) {
		return service.Fail("permission_health_lease_changed", 409, "权限检测已变化")
	}
	if e != nil {
		return e
	}
	var previous map[string]service.WecomPermissionResult
	if e = json.Unmarshal(previousRaw, &previous); e != nil {
		return e
	}
	for key, value := range checked {
		old := previous[key]
		if value.Status == "unavailable" && (old.Status == "expired" || old.Status == "denied" || old.Status == "unsupported") {
			old.LastCheckFailedAt = &now
			checked[key] = old
		}
	}
	raw, e := json.Marshal(checked)
	if e != nil {
		return e
	}
	r, e := tx.ExecContext(ctx, `UPDATE platform_wecom_permission_health SET results=results||$2::jsonb,next_check_at=now()+CASE WHEN $7 THEN interval '10 minutes' ELSE interval '6 hours' END,lease_token=NULL,lease_until=NULL
 WHERE binding_id=$1 AND connection_generation=$3 AND config_revision=$4 AND identity_epoch=$5 AND lease_token=$6 AND lease_until>now()`, v.BindingID, raw, v.Generation, v.Revision, v.IdentityEpoch, v.LeaseToken, retrySoon)
	if e != nil {
		return e
	}
	n, e := r.RowsAffected()
	if e != nil {
		return e
	}
	if n != 1 {
		return service.Fail("permission_health_lease_changed", 409, "权限检测已变化")
	}
	return tx.Commit()
}

// A real upstream denial updates just the observed capability immediately. It
// invalidates any in-flight probe so an older success cannot mask the denial.
func (s *WecomPermissionHealthStore) Observe(ctx context.Context, v service.WecomPermissionObservation) error {
	if !service.ValidWecomRefreshID(v.BindingID) || !service.ValidWecomPermissionCapability(v.Capability) {
		return service.Fail("invalid_permission_health", 400, "权限检测结果无效")
	}
	status := service.WecomPermissionStatus(v.ProviderCode)
	if status != "expired" && status != "denied" && status != "unsupported" {
		return service.Fail("invalid_permission_health", 400, "不支持该权限观察结果")
	}
	now := time.Now().UTC()
	raw, e := json.Marshal(map[string]service.WecomPermissionResult{v.Capability: {Status: status, ProviderCode: v.ProviderCode, CheckedAt: &now}})
	if e != nil {
		return e
	}
	tx, e := s.DB.BeginTx(ctx, nil)
	if e != nil {
		return e
	}
	defer func() { _ = tx.Rollback() }() //nolint:errcheck // Commit owns success.
	var epoch int64
	e = tx.QueryRowContext(ctx, `SELECT b.identity_epoch FROM platform_channel_bindings b JOIN platform_agents a ON a.id=b.agent_id WHERE b.id=$1 AND `+wecomHealthEligible+` AND b.connection_generation=$2 AND b.config_revision=$3 FOR UPDATE OF b`, v.BindingID, v.Generation, v.Revision).Scan(&epoch)
	if errors.Is(e, sql.ErrNoRows) {
		return service.Fail("channel_changed", 409, "连接配置已变化")
	}
	if e != nil {
		return e
	}
	_, e = tx.ExecContext(ctx, `INSERT INTO platform_wecom_permission_health(binding_id,connection_generation,config_revision,identity_epoch,results) VALUES($1,$2,$3,$4,$5)
 ON CONFLICT(binding_id) DO UPDATE SET connection_generation=EXCLUDED.connection_generation,config_revision=EXCLUDED.config_revision,identity_epoch=EXCLUDED.identity_epoch,
 results=CASE WHEN (platform_wecom_permission_health.connection_generation,platform_wecom_permission_health.config_revision,platform_wecom_permission_health.identity_epoch)=(EXCLUDED.connection_generation,EXCLUDED.config_revision,EXCLUDED.identity_epoch) THEN platform_wecom_permission_health.results||EXCLUDED.results ELSE EXCLUDED.results END,
 next_check_at=CASE WHEN platform_wecom_permission_health.lease_token IS NOT NULL THEN now() ELSE LEAST(platform_wecom_permission_health.next_check_at,now()+interval '6 hours') END,
 lease_token=NULL,lease_until=NULL`, v.BindingID, v.Generation, v.Revision, epoch, raw)
	if e != nil {
		return e
	}
	return tx.Commit()
}
