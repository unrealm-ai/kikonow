package repository

import (
	"context"
	"database/sql"
	"errors"

	"github.com/unrealm-ai/kikonow/backend/internal/manager/service"
	platform "github.com/unrealm-ai/kikonow/backend/internal/platform/service"
)

// TurnAcceptsToolCalls verifies that the active turn matches the signed input
// and still accepts tool calls without reloading full HarnessConfig.
func (s *Store) TurnAcceptsToolCalls(ctx context.Context, v service.DelegationIdentity, input string) (bool, error) {
	var ok bool
	err := s.DB.QueryRowContext(ctx, `SELECT EXISTS(
 SELECT 1 FROM manager_sessions s JOIN manager_turns t ON t.id=s.active_turn_id
 WHERE s.id=$1 AND s.engine_id=$2 AND s.assignment_id=$3 AND s.generation=$4
 AND t.input_id=$5 AND t.status='running' AND t.assignment_id=s.assignment_id
 AND t.generation=s.generation AND s.stop_revision=s.applied_stop_revision
 AND manager_turn_accepts_tool_calls(t.id)
)`, v.SessionID, v.EngineID, v.AssignmentID, v.Generation, input).Scan(&ok)
	return ok, err
}

func (s *Store) CapabilityContext(ctx context.Context, v service.DelegationIdentity) (service.HarnessConfig, string, string, error) {
	var input string
	err := s.DB.QueryRowContext(ctx, `SELECT t.input_id FROM manager_sessions s JOIN manager_turns t ON t.id=s.active_turn_id WHERE s.id=$1 AND s.engine_id=$2 AND s.assignment_id=$3 AND s.generation=$4 AND manager_turn_accepts_tool_calls(t.id) AND t.status='running' AND t.assignment_id=s.assignment_id AND t.generation=s.generation AND s.stop_revision=s.applied_stop_revision`, v.SessionID, v.EngineID, v.AssignmentID, v.Generation).Scan(&input)
	if err != nil {
		return service.HarnessConfig{}, "", "", visibleError(err)
	}
	cfg, actor, err := s.HarnessConfig(ctx, v.EngineID, v.SessionID, v.AssignmentID, v.Generation, input)
	if err == nil && !cfg.EmployeeResourcesAllowed() {
		err = service.Fail("capability_forbidden", 403, "本轮未授权业务工具")
	}
	return cfg, actor, input, err
}

func (s *Store) RecordCapabilityCall(ctx context.Context, v service.DelegationIdentity, c service.CapabilityCall) error {
	if c.Status != "authorized" {
		return recordCapabilityCall(ctx, s.DB, v, c)
	}
	tx, err := s.DB.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer func() { _ = tx.Rollback() }() //nolint:errcheck // Commit or the operational error owns the result.
	var turn string
	err = tx.QueryRowContext(ctx, `SELECT s.active_turn_id FROM manager_sessions s
 WHERE s.id=$1 AND s.engine_id=$2 AND s.assignment_id=$3 AND s.generation=$4 AND s.active_turn_id IS NOT NULL
 FOR UPDATE OF s`, v.SessionID, v.EngineID, v.AssignmentID, v.Generation).Scan(&turn)
	if errors.Is(err, sql.ErrNoRows) {
		return service.Fail("capability_forbidden", 403, "当前执行窗口已关闭")
	}
	if err != nil {
		return err
	}
	if err = ensureTurnToolCallsOpen(ctx, tx, turn); err != nil {
		return err
	}
	if err = recordCapabilityCall(ctx, tx, v, c); err != nil {
		return err
	}
	return tx.Commit()
}

type capabilityCallWriter interface {
	ExecContext(context.Context, string, ...any) (sql.Result, error)
}

func recordCapabilityCall(ctx context.Context, db capabilityCallWriter, v service.DelegationIdentity, c service.CapabilityCall) error {
	var adapter platform.ChannelBusinessAdapter
	if c.Source == platform.ChannelPluginSource && c.Status == "authorized" {
		var ok bool
		adapter, ok = platform.BusinessAdapter(c.PluginID)
		if !ok || !adapter.SupportsChannelBinding() || !adapter.AllowsTool(c.Tool) {
			return service.Fail("capability_forbidden", 403, "渠道插件不允许使用此工具")
		}
	}
	result, err := db.ExecContext(ctx, `INSERT INTO manager_capability_calls(id,workspace_id,session_id,turn_id,native_tool_call_id,plugin_id,plugin_version_id,account_id,account_version,tool_name,schema_digest,status,error_code,finished_at,connection_source,actor_ref,agent_id)
 SELECT $5,s.workspace_id,s.id,t.id,$6,$7,$8,$9,$10,$11,$12,$13,$14,CASE WHEN $13='authorized' THEN NULL ELSE now() END,NULLIF($16,''),NULLIF($17,''),s.agent_id FROM manager_sessions s JOIN manager_turns t ON t.id=s.active_turn_id WHERE s.id=$1 AND s.engine_id=$2 AND s.assignment_id=$3 AND s.generation=$4 AND ($13<>'authorized'
 OR ($16='channel' AND $6 LIKE 'relay:%' AND EXISTS (
 SELECT FROM platform_channel_bindings b, platform_plugins p JOIN platform_plugin_versions pv ON pv.plugin_id=p.id
 WHERE b.workspace_id=s.workspace_id AND b.agent_id=s.agent_id AND b.id=$9 AND b.enabled AND b.provider=$19
 AND b.external_tenant_id<>'' AND b.bot_open_id<>'' AND b.connection_generation=$10 AND b.identity_epoch=$18
 AND (b.provider='feishu' OR b.identity_verified_generation=b.connection_generation)
 AND p.workspace_id IS NULL AND p.builtin_key=$20 AND p.enabled AND p.archived_at IS NULL
 AND p.id=$7 AND pv.id=$8 AND pv.endpoint=$21 AND pv.auth_type='api_key' AND pv.header_name=$22))
 OR ($16<>'channel' AND EXISTS (
 SELECT FROM platform_plugin_effective_connections pc JOIN platform_plugins p ON p.id=pc.plugin_id
 LEFT JOIN platform_agent_plugin_connection_settings choice ON choice.workspace_id=pc.workspace_id AND choice.agent_id=s.agent_id AND choice.plugin_id=pc.plugin_id
 WHERE pc.workspace_id=s.workspace_id AND pc.id=$9 AND pc.version=$10 AND pc.plugin_id=$7 AND pc.plugin_version_id=$8 AND pc.enabled AND pc.validated AND p.enabled AND p.archived_at IS NULL
 AND COALESCE(choice.source,'workspace')<>'none'
 AND pc.agent_id IS NOT DISTINCT FROM platform_plugin_connection_owner(s.workspace_id,s.agent_id,pc.plugin_id)
 AND ((choice.authorization_id IS NULL AND pc.default_connection) OR choice.authorization_id=pc.authorization_id)
 AND COALESCE(choice.revision,0)=$18)))
 AND t.status='running' AND t.input_id=$15 AND manager_runtime_input_actor_allowed(t.input_id) AND t.assignment_id=$3 AND t.generation=$4 AND s.stop_revision=s.applied_stop_revision AND s.lifecycle='active' AND (EXISTS(SELECT 1 FROM manager_conversations c WHERE c.id=s.conversation_id AND c.lifecycle='active') OR EXISTS(SELECT 1 FROM manager_task_spaces p WHERE p.id=s.task_space_id AND p.lifecycle='active'))`, v.SessionID, v.EngineID, v.AssignmentID, v.Generation, c.ID, c.NativeID, c.PluginID, c.VersionID, c.AccountID, c.AccountVersion, c.Tool, c.SchemaDigest, c.Status, c.ErrorCode, c.InputID, c.Source, c.Actor, c.SourceRevision, adapter.Provider, adapter.Key, adapter.Endpoint, adapter.Header)
	if err != nil {
		return err
	}
	n, err := result.RowsAffected()
	if err == nil && n != 1 {
		return service.Fail("capability_forbidden", 403, "当前执行窗口已关闭")
	}
	return err
}

func (s *Store) FinishCapabilityCall(ctx context.Context, v service.DelegationIdentity, id, status, input string) error {
	return s.finishCapabilityCall(ctx, v, id, status, input, false, "")
}
func (s *Store) FinishRelayCall(ctx context.Context, v service.DelegationIdentity, id, status, errorCode string) error {
	return s.finishCapabilityCall(ctx, v, id, status, "", true, errorCode)
}
func (s *Store) finishCapabilityCall(ctx context.Context, v service.DelegationIdentity, id, status, input string, relay bool, errorCode string) error {
	// The signed scope identifies the original assignment. Its Turn retains that
	// identity even when the Session releases its slot or receives a new assignment.
	result, err := s.DB.ExecContext(ctx, `UPDATE manager_capability_calls c SET status=$5,finished_at=now(),error_code=NULLIF($8,'')
 FROM manager_turns t WHERE c.id=$4 AND c.session_id=$1 AND c.turn_id=t.id
 AND t.assignment_id=$2 AND t.generation=$3 AND (c.status='authorized' OR (c.status='unknown' AND c.error_code='turn_finished_without_receipt'))
 AND (c.native_tool_call_id LIKE 'relay:%')=$6 AND ($7='' OR t.input_id::text=$7)`,
		v.SessionID, v.AssignmentID, v.Generation, id, status, relay, input, errorCode)
	if err != nil {
		return err
	}
	n, err := result.RowsAffected()
	if err == nil && n != 1 {
		return service.Fail("capability_call_conflict", 409, "调用记录不存在或已结束")
	}
	return err
}
