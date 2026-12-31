package repository

import (
	"context"
	"crypto/sha256"
	"database/sql"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"

	"github.com/unrealm-ai/kikonow/backend/internal/manager/service"
)

func rollbackChannelCLI(tx *sql.Tx, result *error) {
	if err := tx.Rollback(); err != nil && !errors.Is(err, sql.ErrTxDone) {
		*result = errors.Join(*result, fmt.Errorf("rollback channel CLI transaction: %w", err))
	}
}

// Authorize the exact provider conversation before its history is fetched.
// Native CLI reads use the existing frozen grant and lineage policy without
// creating a KIKO shared-history query or consuming that tool's page budget.
func (s *Store) ChannelCLIHistory(ctx context.Context, id service.DelegationIdentity, provider, binding, chat string) (grant string, err error) {
	input, err := s.SharedHistoryInput(ctx, id)
	if err != nil {
		return "", err
	}
	if s.cliCurrentDM(ctx, id, input, provider, binding, chat) {
		return "", nil
	}
	tx, err := s.DB.BeginTx(ctx, nil)
	if err != nil {
		return "", err
	}
	defer rollbackChannelCLI(tx, &err)
	if err = freezeHistoryGrants(ctx, tx, id, input); err != nil {
		return "", err
	}
	err = tx.QueryRowContext(ctx, `
 SELECT id FROM manager_group_history_grants WHERE input_id=$1 AND session_id=$2
 AND source_ref->>'provider'=$3 AND source_ref->>'binding_id'=$4 AND source_ref->>'external_id'=$5 AND manager_shared_history_grant_allowed(id)
 ORDER BY grant_kind,id LIMIT 1`, input, id.SessionID, provider, binding, chat).Scan(&grant)
	var allowed bool
	if err == nil {
		if allowed, err = cliRecordGroupHistory(ctx, tx, grant, input); err != nil {
			return "", err
		}
	} else if !errors.Is(err, sql.ErrNoRows) {
		return "", err
	}
	// A rejected lookup, including a lineage denial, still pins the audience.
	if err = tx.Commit(); err != nil {
		return "", err
	}
	if !allowed {
		return "", service.Fail("history_source_forbidden", 403, "历史来源未获授权")
	}
	return grant, nil
}

// The same transaction lock and ancestor check as manager_shared_history_record_read.
// Native reads persist only lineage, not provider messages.
func cliRecordGroupHistory(ctx context.Context, tx *sql.Tx, grant, input string) (bool, error) {
	var allowed bool
	err := tx.QueryRowContext(ctx, `SELECT manager_channel_cli_history_record_read($1,$2)`, grant, input).Scan(&allowed)
	return allowed, err
}

func (s *Store) cliCurrentDM(ctx context.Context, id service.DelegationIdentity, input, provider, binding, chat string) bool {
	return cliCurrentDMQuery(ctx, s.DB, id, input, provider, binding, chat)
}

func cliCurrentDMQuery(ctx context.Context, db interface {
	QueryRowContext(context.Context, string, ...any) *sql.Row
}, id service.DelegationIdentity, input, provider, binding, chat string) bool {
	var allowed bool
	err := db.QueryRowContext(ctx, `
 SELECT EXISTS(SELECT 1 FROM manager_sessions s
 JOIN manager_inputs i ON i.session_id=s.id
 JOIN manager_conversations c ON c.id=s.conversation_id
 JOIN manager_channel_principals p ON p.id=i.channel_principal_id AND p.id=c.channel_created_by
 JOIN platform_channel_bindings b ON b.id=c.channel_binding_id AND b.id=p.binding_id
 WHERE i.id=$1 AND s.id=$2 AND s.engine_id=$3 AND s.assignment_id=$4 AND s.generation=$5
 AND i.status='started' AND i.turn_id=s.active_turn_id AND i.source_kind='user'
 AND s.stop_revision=s.applied_stop_revision AND c.lifecycle='active' AND c.channel_chat_type='direct'
 AND b.id=$6 AND b.provider=$7 AND c.channel_identity_epoch=b.identity_epoch
 AND p.identity_epoch=b.identity_epoch AND i.channel_generation=b.connection_generation AND manager_input_actor_allowed(i.id)
 AND ((b.provider='feishu' AND c.external_chat_id=$8)
 OR (b.provider='wecom' AND EXISTS(SELECT 1 FROM platform_wecom_identity_mappings m JOIN platform_wecom_verifications v ON v.id=m.verification_id AND v.status='verified'
 WHERE m.binding_id=b.id AND m.identity_epoch=b.identity_epoch AND m.connection_generation=b.connection_generation AND m.callback_user_id=p.external_user_id AND m.search_user_id=$8))))`,
		input, id.SessionID, id.EngineID, id.AssignmentID, id.Generation, binding, provider, chat).Scan(&allowed)
	return err == nil && allowed
}

// Record only provider identifiers, never message bodies or credentials.
// An identifier is usable only in the originating Input with live authorization.
func (s *Store) ChannelCLIHistoryEvidence(ctx context.Context, id service.DelegationIdentity, provider, binding, chat, grant string, resources []string) (err error) {
	input, err := s.SharedHistoryInput(ctx, id)
	if err != nil {
		return err
	}
	if grant == "" && !s.cliCurrentDM(ctx, id, input, provider, binding, chat) {
		return service.Fail("history_source_forbidden", 403, "历史来源未获授权")
	}
	tx, err := s.DB.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer rollbackChannelCLI(tx, &err)
	var locked string
	if err = tx.QueryRowContext(ctx, `SELECT id FROM manager_inputs WHERE id=$1 AND status='started' FOR SHARE`, input).Scan(&locked); err != nil {
		return service.Fail("history_source_forbidden", 403, "执行已结束")
	}
	if grant == "" && !cliCurrentDMQuery(ctx, tx, id, input, provider, binding, chat) {
		return service.Fail("history_source_forbidden", 403, "历史来源未获授权")
	}
	if grant != "" {
		var belongs bool
		err = tx.QueryRowContext(ctx, `SELECT EXISTS(SELECT 1 FROM manager_group_history_grants WHERE id=$1 AND input_id=$2 AND source_ref->>'provider'=$3 AND source_ref->>'binding_id'=$4 AND source_ref->>'external_id'=$5)`, grant, input, provider, binding, chat).Scan(&belongs)
		if err != nil {
			return err
		}
		if !belongs {
			return service.Fail("history_source_forbidden", 403, "历史来源未获授权")
		}
		allowed, err := cliRecordGroupHistory(ctx, tx, grant, input)
		if err != nil {
			return err
		}
		if !allowed {
			return service.Fail("history_source_forbidden", 403, "历史来源未获授权")
		}
	}
	hashes := make([]string, 0, len(resources))
	for _, resource := range resources {
		if resource != "" && len(resource) <= 1024 {
			hashes = append(hashes, cliResourceHash(resource))
		}
	}
	raw, err := json.Marshal(hashes)
	if err != nil {
		return err
	}
	_, err = tx.ExecContext(ctx, `INSERT INTO manager_channel_cli_history_resources(input_id,provider,binding_id,source_kind,source_ref,grant_id,resource_id_hash)
 SELECT $1,$2,$3,'history',$4,NULLIF($5,'')::uuid,r FROM jsonb_array_elements_text(COALESCE(NULLIF($6::jsonb,'null'::jsonb),'[]')) r WHERE length(r)=64 ON CONFLICT DO NOTHING`, input, provider, binding, chat, grant, raw)
	if err != nil {
		return err
	}
	return tx.Commit()
}

type cliHistorySource struct{ chat, grant string }

// Release the query connection before revalidating the sources.
func (s *Store) cliHistorySources(ctx context.Context, input, provider, binding, resource string) (sources []cliHistorySource, err error) {
	rows, err := s.DB.QueryContext(ctx, `SELECT source_ref,COALESCE(grant_id::text,'') FROM manager_channel_cli_history_resources WHERE input_id=$1 AND provider=$2 AND binding_id=$3 AND resource_id_hash=$4 AND source_kind='history' AND (grant_id IS NULL OR manager_shared_history_grant_allowed(grant_id))`, input, provider, binding, cliResourceHash(resource))
	if err != nil {
		return nil, err
	}
	defer func() {
		if closeErr := rows.Close(); closeErr != nil {
			err = errors.Join(err, closeErr)
		}
	}()
	for rows.Next() {
		var v cliHistorySource
		if err = rows.Scan(&v.chat, &v.grant); err != nil {
			return nil, err
		}
		sources = append(sources, v)
	}
	return sources, rows.Err()
}

func (s *Store) ChannelCLIHistoryResource(ctx context.Context, id service.DelegationIdentity, provider, binding, resource string) (string, string, error) {
	input, err := s.SharedHistoryInput(ctx, id)
	if err != nil {
		return "", "", err
	}
	sources, err := s.cliHistorySources(ctx, input, provider, binding, resource)
	if err != nil {
		return "", "", err
	}
	for _, v := range sources {
		if v.grant == "" {
			if s.cliCurrentDM(ctx, id, input, provider, binding, v.chat) {
				return v.chat, v.grant, nil
			}
			continue
		}
		if err = s.ChannelCLIHistoryEvidence(ctx, id, provider, binding, v.chat, v.grant, nil); err == nil {
			return v.chat, v.grant, nil
		}
	}
	return "", "", service.Fail("history_resource_forbidden", 403, "附件或消息不属于已授权历史")
}

func cliResourceHash(resource string) string {
	sum := sha256.Sum256([]byte(resource))
	return hex.EncodeToString(sum[:])
}

// Office media and asynchronous task IDs use the same transient evidence
// store, but never grant chat-history access. The caller has already verified
// the binding's current capability and provider credential.
func (s *Store) ChannelCLIOfficeEvidence(ctx context.Context, id service.DelegationIdentity, binding, route string, resources []string) (err error) {
	if len(resources) == 0 {
		return nil
	}
	cfg, _, input, err := s.CapabilityContext(ctx, id)
	if err != nil {
		return err
	}
	if input != id.InputID || !cfg.EmployeeResourcesAllowed() {
		return service.Fail("capability_forbidden", 403, "执行已结束")
	}
	tx, err := s.DB.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer rollbackChannelCLI(tx, &err)
	var locked string
	if err = tx.QueryRowContext(ctx, `SELECT id FROM manager_inputs WHERE id=$1 AND status='started' FOR SHARE`, input).Scan(&locked); err != nil {
		return service.Fail("capability_forbidden", 403, "执行已结束")
	}
	var hashes []string
	for _, v := range resources {
		if v != "" && len(v) <= 1024 {
			hashes = append(hashes, cliResourceHash(v))
		}
	}
	raw, err := json.Marshal(hashes)
	if err != nil {
		return err
	}
	_, err = tx.ExecContext(ctx, `INSERT INTO manager_channel_cli_history_resources(input_id,provider,binding_id,source_kind,source_ref,resource_id_hash)
 SELECT $1,'wecom',$2,'office',$3,v FROM jsonb_array_elements_text(COALESCE(NULLIF($4::jsonb,'null'::jsonb),'[]')) v ON CONFLICT DO NOTHING`, input, binding, route, raw)
	if err != nil {
		return err
	}
	return tx.Commit()
}

func (s *Store) ChannelCLIOfficeResource(ctx context.Context, id service.DelegationIdentity, binding, resource string) (string, error) {
	cfg, _, input, err := s.CapabilityContext(ctx, id)
	if err != nil {
		return "", err
	}
	if input != id.InputID || !cfg.EmployeeResourcesAllowed() {
		return "", service.Fail("capability_forbidden", 403, "执行已结束")
	}
	var route string
	err = s.DB.QueryRowContext(ctx, `SELECT source_ref FROM manager_channel_cli_history_resources WHERE input_id=$1 AND provider='wecom' AND binding_id=$2 AND resource_id_hash=$3 AND source_kind='office' AND grant_id IS NULL LIMIT 1`, input, binding, cliResourceHash(resource)).Scan(&route)
	if err != nil {
		return "", service.Fail("history_resource_forbidden", 403, "媒体来源未验证，请先查询已授权来源")
	}
	return route, nil
}

// A provider-authenticated Feishu parent_id in the exact current Input
// permits a one-message lookup, not an attachment or forward. The relay must
// independently verify the returned message's chat before exposing content
// or issuing resource evidence.
func (s *Store) ChannelCLIQuotedMessage(ctx context.Context, id service.DelegationIdentity, binding, message string) (string, string, error) {
	input, err := s.SharedHistoryInput(ctx, id)
	if err != nil {
		return "", "", err
	}
	var chat string
	err = s.DB.QueryRowContext(ctx, `SELECT c.external_chat_id FROM manager_inputs i
 JOIN manager_sessions s ON s.id=i.session_id
 JOIN manager_conversations c ON c.id=s.conversation_id
 JOIN manager_channel_inbox n ON n.input_id=i.id AND n.conversation_id=c.id
 JOIN platform_channel_bindings b ON b.id=c.channel_binding_id AND b.id=n.binding_id
 WHERE i.id=$1 AND s.id=$2 AND b.id=$3 AND b.provider='feishu'
 AND n.status='accepted' AND n.message_metadata->'quote'->>'message_id'=$4
 AND n.principal_id=i.channel_principal_id AND n.external_chat_id=c.external_chat_id AND n.external_tenant_id=b.external_tenant_id AND n.chat_type=c.channel_chat_type AND n.thread_id=c.channel_thread_id AND n.identity_epoch=b.identity_epoch
 AND n.connection_generation=b.connection_generation AND manager_input_actor_allowed(i.id)`, input, id.SessionID, binding, message).Scan(&chat)
	if err != nil {
		return "", "", service.Fail("history_resource_forbidden", 403, "引用消息不属于当前已授权输入")
	}
	grant, err := s.ChannelCLIHistory(ctx, id, "feishu", binding, chat)
	return chat, grant, err
}

// A separate, domain-separated hash namespace within the existing transient
// evidence table. No CLI route can directly supply this synthetic resource.
// It grants only message-scoped attachment download for the current quote.
func quoteResource(message string) string { return "quote-attachment:" + message }

func (s *Store) ChannelCLIQuoteEvidence(ctx context.Context, id service.DelegationIdentity, binding, message string) error {
	chat, grant, err := s.ChannelCLIQuotedMessage(ctx, id, binding, message)
	if err != nil {
		return err
	}
	return s.ChannelCLIHistoryEvidence(ctx, id, "feishu", binding, chat, grant, []string{quoteResource(message)})
}

func (s *Store) ChannelCLIQuoteAttachment(ctx context.Context, id service.DelegationIdentity, binding, message string) (string, string, error) {
	chat, grant, err := s.ChannelCLIQuotedMessage(ctx, id, binding, message)
	if err != nil {
		return "", "", err
	}
	provedChat, provedGrant, err := s.ChannelCLIHistoryResource(ctx, id, "feishu", binding, quoteResource(message))
	if err != nil {
		return "", "", err
	}
	if provedChat != chat || provedGrant != grant {
		return "", "", service.Fail("history_resource_forbidden", 403, "引用附件来源未验证")
	}
	return chat, grant, nil
}
