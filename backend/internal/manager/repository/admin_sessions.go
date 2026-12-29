package repository

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"strings"

	"github.com/unrealm-ai/kikonow/backend/internal/manager/service"
)

type rowQuerier interface {
	QueryRowContext(context.Context, string, ...any) *sql.Row
}

func requirePlatformAdmin(ctx context.Context, q rowQuerier, actor string) error {
	var allowed bool
	err := q.QueryRowContext(ctx, `SELECT is_platform_admin FROM platform_accounts WHERE id=$1 AND mcp_workspace_id IS NULL`, actor).Scan(&allowed)
	if errors.Is(err, sql.ErrNoRows) || (err == nil && !allowed) {
		return service.Fail("platform_admin_required", 403, "需要平台管理员权限")
	}
	return err
}

func escapeAdminLike(s string) string {
	r := strings.NewReplacer(`\`, `\\`, `%`, `\%`, `_`, `\_`)
	return r.Replace(s)
}

const adminSessionSourceSQL = `CASE
  WHEN p.debug_package_ids IS NOT NULL THEN 'debug'
  WHEN s.trigger_id IS NOT NULL THEN 'trigger'
  WHEN c.channel_binding_id IS NOT NULL THEN COALESCE(cb.provider, 'feishu')
  WHEN c.web_group_id IS NOT NULL THEN 'web_group'
  WHEN c.workspace_mcp THEN 'workspace_mcp'
  WHEN COALESCE(s.conversation_id, k.conversation_id) IS NOT NULL THEN 'web'
  ELSE 'task_space'
END`

const adminSessionLastActivitySQL = `COALESCE((SELECT e.created_at FROM manager_session_events e WHERE e.session_id=s.id AND e.seq=s.last_event_seq), s.created_at)`

const adminSessionLatestTurnStatusSQL = `(SELECT t.status FROM manager_turns t WHERE t.session_id=s.id ORDER BY t.turn_no DESC LIMIT 1)`

const adminSessionHasErrorSQL = `EXISTS(SELECT 1 FROM manager_turns t WHERE t.session_id=s.id AND (t.status IN ('failed','interrupted') OR t.error IS NOT NULL))`

const adminSessionTitleSQL = `COALESCE(NULLIF(s.title,''), NULLIF(k.card_title,''), NULLIF(c.title,''), '')`

const adminSessionModelNameSQL = `COALESCE(NULLIF(pm.name,''), NULLIF(mp.name,''), NULLIF(s.configuration->>'model_id',''), '')`

const adminSessionPreviewInputSQL = `COALESCE((
  SELECT left(regexp_replace(trim(i.text), E'\\s+', ' ', 'g'), 160)
  FROM manager_inputs i
  WHERE i.session_id=base.id AND trim(i.text)<>''
  ORDER BY (i.source_kind='user') DESC, i.seq DESC
  LIMIT 1
), '')`

const adminSessionPreviewReplySQL = `COALESCE((
  SELECT left(regexp_replace(trim(COALESCE(
    (SELECT string_agg(b->>'text', ' ') FROM jsonb_array_elements(e.event->'content') b WHERE b->>'type'='text'),
    ''
  )), E'\\s+', ' ', 'g'), 160)
  FROM manager_session_events e
  WHERE e.session_id=base.id AND e.event->>'type'='agent.message'
  ORDER BY e.seq DESC
  LIMIT 1
), (
  SELECT left(regexp_replace(trim(t.result_summary), E'\\s+', ' ', 'g'), 160)
  FROM manager_turns t
  WHERE t.session_id=base.id AND COALESCE(trim(t.result_summary),'')<>''
  ORDER BY t.turn_no DESC
  LIMIT 1
), '')`

const adminSessionScopedSelect = `
SELECT
  s.id,
  s.workspace_id,
  w.name AS workspace_name,
  s.agent_id,
  a.name AS agent_name,
  COALESCE(s.conversation_id, k.conversation_id) AS conversation_id,
  s.task_id,
  s.task_space_id,
  s.mode,
  ` + adminSessionSourceSQL + ` AS source,
  ` + adminSessionTitleSQL + ` AS title,
  s.lifecycle,
  acc.id AS account_id,
  COALESCE(acc.name, '') AS account_name,
  COALESCE(NULLIF(acc.email,''), NULLIF(acc.phone,''), NULLIF(wi.nickname,''), '') AS account_contact,
  COALESCE(NULLIF(s.configuration->>'harness',''), 'pi') AS harness,
  ` + adminSessionModelNameSQL + ` AS model_name,
  s.last_turn_no AS turn_count,
  s.last_input_seq AS input_count,
  ` + adminSessionLatestTurnStatusSQL + ` AS latest_turn_status,
  ` + adminSessionHasErrorSQL + ` AS has_error,
  s.created_at,
  ` + adminSessionLastActivitySQL + ` AS last_activity_at,
  COALESCE(acc.email, '') AS account_email,
  COALESCE(acc.phone, '') AS account_phone,
  COALESCE(wi.nickname, '') AS wechat_nickname,
  COALESCE(c.external_chat_id, '') AS external_chat_id,
  c.web_user_id AS conv_web_user_id,
  s.created_by AS sess_created_by,
  c.created_by AS conv_created_by,
  p.created_by AS space_created_by,
  c.channel_binding_id AS conv_channel_binding_id
FROM manager_sessions s
JOIN platform_workspaces w ON w.id=s.workspace_id
JOIN platform_agents a ON a.id=s.agent_id
LEFT JOIN manager_tasks k ON k.id=s.task_id
LEFT JOIN manager_conversations c ON c.id=COALESCE(s.conversation_id, k.conversation_id)
LEFT JOIN manager_task_spaces p ON p.id=s.task_space_id
LEFT JOIN platform_channel_bindings cb ON cb.id=c.channel_binding_id
LEFT JOIN platform_accounts acc ON acc.id=COALESCE(c.web_user_id, s.created_by, c.created_by, p.created_by)
LEFT JOIN platform_account_wechat_identities wi ON wi.account_id=acc.id
LEFT JOIN platform_proxy_models pm ON pm.id=CASE WHEN pg_input_is_valid(s.configuration->>'platform_model_id', 'uuid') THEN (s.configuration->>'platform_model_id')::uuid END
LEFT JOIN platform_model_profiles mp ON mp.id=CASE WHEN pg_input_is_valid(s.configuration->>'model_profile_id', 'uuid') THEN (s.configuration->>'model_profile_id')::uuid END`

const adminSessionOutputColumns = `
  base.id, base.workspace_id, base.workspace_name, base.agent_id, base.agent_name,
  base.conversation_id, base.task_id, base.task_space_id, base.mode, base.source,
  base.title, base.lifecycle, base.account_id, base.account_name, base.account_contact,
  base.harness, base.model_name, base.turn_count, base.input_count,
  base.latest_turn_status, base.has_error,
  ` + adminSessionPreviewInputSQL + ` AS preview_input,
  ` + adminSessionPreviewReplySQL + ` AS preview_reply,
  base.created_at, base.last_activity_at`

func scanAdminSessionSummary(row scanner) (service.AdminSessionSummary, error) {
	var v service.AdminSessionSummary
	err := row.Scan(
		&v.ID, &v.WorkspaceID, &v.WorkspaceName, &v.AgentID, &v.AgentName,
		&v.ConversationID, &v.TaskID, &v.TaskSpaceID, &v.Mode, &v.Source,
		&v.Title, &v.Lifecycle, &v.AccountID, &v.AccountName, &v.AccountContact,
		&v.Harness, &v.ModelName, &v.TurnCount, &v.InputCount,
		&v.LatestTurnStatus, &v.HasError,
		&v.PreviewInput, &v.PreviewReply,
		&v.CreatedAt, &v.LastActivityAt,
	)
	return v, err
}

func (s *Store) AdminSessions(ctx context.Context, actor string, f service.AdminSessionFilter) ([]service.AdminSessionSummary, error) {
	if err := requirePlatformAdmin(ctx, s.DB, actor); err != nil {
		return nil, err
	}
	exactUUID := ""
	if service.ValidID(f.Q) {
		exactUUID = f.Q
	}
	likePattern := ""
	if f.Q != "" {
		likePattern = "%" + escapeAdminLike(f.Q) + "%"
	}
	query := `WITH scoped AS (` + adminSessionScopedSelect + `),
paged AS (
  SELECT * FROM scoped
  WHERE ($1='' OR (
    conv_web_user_id=NULLIF($1,'')::uuid
    OR sess_created_by=NULLIF($1,'')::uuid
    OR conv_created_by=NULLIF($1,'')::uuid
    OR space_created_by=NULLIF($1,'')::uuid
    OR EXISTS(SELECT 1 FROM manager_inputs i WHERE i.session_id=scoped.id AND i.submitted_by=NULLIF($1,'')::uuid)
    OR (conv_channel_binding_id IS NOT NULL AND EXISTS(
      SELECT 1 FROM platform_members pm
      WHERE pm.workspace_id=scoped.workspace_id AND pm.user_id=NULLIF($1,'')::uuid AND pm.role='owner' AND pm.status='active'
    ))
  ))
  AND ($2='' OR conversation_id=NULLIF($2,'')::uuid)
  AND ($3='' OR mode=$3)
  AND ($4='' OR source=$4)
  AND ($5='' OR ($5='error' AND has_error) OR ($5<>'error' AND latest_turn_status=$5))
  AND ($6='' OR (
    ($7<>'' AND (id=NULLIF($7,'')::uuid OR conversation_id=NULLIF($7,'')::uuid OR task_id=NULLIF($7,'')::uuid))
    OR title ILIKE $6 ESCAPE '\'
    OR workspace_name ILIKE $6 ESCAPE '\'
    OR agent_name ILIKE $6 ESCAPE '\'
    OR account_name ILIKE $6 ESCAPE '\'
    OR account_email ILIKE $6 ESCAPE '\'
    OR account_phone ILIKE $6 ESCAPE '\'
    OR wechat_nickname ILIKE $6 ESCAPE '\'
    OR external_chat_id ILIKE $6 ESCAPE '\'
  ))
  AND ($8::timestamptz IS NULL OR last_activity_at >= $8)
  AND ($9::timestamptz IS NULL OR last_activity_at < $9)
  AND ($10::timestamptz IS NULL OR (last_activity_at, id) < ($10, NULLIF($11,'')::uuid))
  ORDER BY last_activity_at DESC, id DESC
  LIMIT $12
)
SELECT ` + adminSessionOutputColumns + `
FROM paged base
ORDER BY base.last_activity_at DESC, base.id DESC`

	rows, err := s.DB.QueryContext(ctx, query,
		f.AccountID, f.ConversationID, f.Mode, f.Source, f.Status,
		likePattern, exactUUID, f.From, f.To, f.BeforeTime, f.BeforeID, f.Limit,
	)
	if err != nil {
		return nil, err
	}
	defer func() { _ = rows.Close() }() //nolint:errcheck // Iteration errors are checked below.
	items := []service.AdminSessionSummary{}
	for rows.Next() {
		v, err := scanAdminSessionSummary(rows)
		if err != nil {
			return nil, err
		}
		items = append(items, v)
	}
	return items, rows.Err()
}

func (s *Store) AdminSessionDetail(ctx context.Context, actor, sessionID string) (service.AdminSessionDetail, error) {
	out := service.AdminSessionDetail{
		RelatedSessions: []service.AdminRelatedSession{},
		Turns:           []service.AdminSessionTurn{},
	}
	tx, err := s.DB.BeginTx(ctx, &sql.TxOptions{Isolation: sql.LevelRepeatableRead, ReadOnly: true})
	if err != nil {
		return out, err
	}
	defer func() { _ = tx.Rollback() }() //nolint:errcheck // Read-only transaction; rollback releases the snapshot.
	if err = requirePlatformAdmin(ctx, tx, actor); err != nil {
		return out, err
	}
	sessionQuery := `WITH base AS (` + adminSessionScopedSelect + ` WHERE s.id=$1)
SELECT ` + adminSessionOutputColumns + ` FROM base`
	out.Session, err = scanAdminSessionSummary(tx.QueryRowContext(ctx, sessionQuery, sessionID))
	if errors.Is(err, sql.ErrNoRows) {
		return out, service.Fail("resource_not_found", 404, "未找到对应会话")
	}
	if err != nil {
		return out, err
	}
	if out.Session.ConversationID != nil {
		if out.RelatedSessions, err = queryAdminRelatedSessions(ctx, tx, *out.Session.ConversationID); err != nil {
			return out, err
		}
	}
	out.Turns, err = queryAdminSessionTurns(ctx, tx, sessionID)
	return out, err
}

func queryAdminRelatedSessions(ctx context.Context, tx *sql.Tx, conversationID string) ([]service.AdminRelatedSession, error) {
	rows, err := tx.QueryContext(ctx, `
SELECT
  s.id,
  s.mode,
  s.task_id,
  `+adminSessionTitleSQL+` AS title,
  s.lifecycle,
  s.last_turn_no AS turn_count,
  `+adminSessionLatestTurnStatusSQL+` AS latest_turn_status,
  `+adminSessionHasErrorSQL+` AS has_error,
  s.created_at,
  `+adminSessionLastActivitySQL+` AS last_activity_at
FROM manager_sessions s
LEFT JOIN manager_tasks k ON k.id=s.task_id
LEFT JOIN manager_conversations c ON c.id=COALESCE(s.conversation_id, k.conversation_id)
WHERE COALESCE(s.conversation_id, k.conversation_id)=$1
ORDER BY (s.mode='chat') DESC, s.created_at ASC, s.id ASC
LIMIT 100`, conversationID)
	if err != nil {
		return nil, err
	}
	defer func() { _ = rows.Close() }() //nolint:errcheck // Iteration errors are checked below.
	items := []service.AdminRelatedSession{}
	for rows.Next() {
		var v service.AdminRelatedSession
		if err = rows.Scan(&v.ID, &v.Mode, &v.TaskID, &v.Title, &v.Lifecycle, &v.TurnCount, &v.LatestTurnStatus, &v.HasError, &v.CreatedAt, &v.LastActivityAt); err != nil {
			return nil, err
		}
		items = append(items, v)
	}
	return items, rows.Err()
}

func queryAdminSessionTurns(ctx context.Context, tx *sql.Tx, sessionID string) ([]service.AdminSessionTurn, error) {
	rows, err := tx.QueryContext(ctx, `
SELECT id, input_id, turn_no, status, result_summary, error, has_unknown_tool_results, started_at, finished_at
FROM manager_turns
WHERE session_id=$1
ORDER BY turn_no ASC
LIMIT 200`, sessionID)
	if err != nil {
		return nil, err
	}
	defer func() { _ = rows.Close() }() //nolint:errcheck // Iteration errors are checked below.
	items := []service.AdminSessionTurn{}
	for rows.Next() {
		var v service.AdminSessionTurn
		var failure []byte
		if err = rows.Scan(&v.ID, &v.InputID, &v.TurnNo, &v.Status, &v.ResultSummary, &failure, &v.HasUnknownToolResults, &v.StartedAt, &v.FinishedAt); err != nil {
			return nil, err
		}
		if len(failure) > 0 {
			v.Error = failure
		}
		items = append(items, v)
	}
	return items, rows.Err()
}

func (s *Store) AdminSessionEvents(ctx context.Context, actor, sessionID string, f service.EventFilter) ([]json.RawMessage, int64, error) {
	tx, err := s.DB.BeginTx(ctx, &sql.TxOptions{Isolation: sql.LevelRepeatableRead, ReadOnly: true})
	if err != nil {
		return nil, 0, err
	}
	defer func() { _ = tx.Rollback() }() //nolint:errcheck // Read-only transaction; rollback releases the snapshot.
	if err = requirePlatformAdmin(ctx, tx, actor); err != nil {
		return nil, 0, err
	}
	var workspaceID string
	var currentHigh int64
	err = tx.QueryRowContext(ctx, `SELECT workspace_id, last_event_seq FROM manager_sessions WHERE id=$1`, sessionID).Scan(&workspaceID, &currentHigh)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, 0, service.Fail("resource_not_found", 404, "未找到对应会话")
	}
	if err != nil {
		return nil, 0, err
	}
	high := f.High
	if high < 0 {
		high = currentHigh
	}
	query := `SELECT CASE WHEN event->>'type'='task.progress_updated' THEN event-'request_digest'-'metric_key' ELSE event END
FROM manager_session_events
WHERE workspace_id=$1 AND session_id=$2 AND seq>$3 AND seq<=$4 AND ($5='' OR event->>'turn_id'=$5) AND ($6=0 OR seq<$6)
ORDER BY seq`
	if f.Backward {
		query += ` DESC`
	}
	query += ` LIMIT $7`
	rows, err := tx.QueryContext(ctx, query, workspaceID, sessionID, f.After, high, f.Turn, f.Before, f.Limit)
	if err != nil {
		return nil, 0, err
	}
	defer func() { _ = rows.Close() }() //nolint:errcheck // Iteration errors are checked below.
	items := []json.RawMessage{}
	for rows.Next() {
		var raw json.RawMessage
		if err = rows.Scan(&raw); err != nil {
			return nil, 0, err
		}
		items = append(items, raw)
	}
	return items, high, rows.Err()
}
