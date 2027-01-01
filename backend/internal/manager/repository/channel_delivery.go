package repository

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"slices"
	"strings"
	"time"

	"github.com/unrealm-ai/kikonow/backend/internal/manager/service"
)

type channelReplyStage struct {
	name string
	run  func(context.Context) error
}

// MaterializeChannelReplies runs all reply stages in canonical order for callers
// and tests expecting a single synchronous sweep.
func (s *Store) MaterializeChannelReplies(ctx context.Context) error {
	return s.runChannelReplyStages(ctx, []channelReplyStage{
		{"intermediate", s.materializeChannelIntermediates},
		{"task_detail_context", s.materializeTaskDetailContexts},
		{"task_reply", s.materializeTaskReplies},
		{"process_reply", s.materializeProcessCompletionReplies},
		{"waiting_reply", s.resolveWaitingReplies},
		{"final_reply", s.materializeFinalChannelReplies},
		{"artifact", s.materializeArtifactReplies},
	})
}

// MaterializePrimaryChannelReplies is the low-latency lane for main chat prose
// so interactive replies never wait behind task reports, cards, or artifacts.
func (s *Store) MaterializePrimaryChannelReplies(ctx context.Context) error {
	return s.runChannelReplyStages(ctx, []channelReplyStage{
		{"intermediate", s.materializeChannelIntermediates},
		{"waiting_reply", s.resolveWaitingReplies},
		{"final_reply", s.materializeFinalChannelReplies},
	})
}

// MaterializeSecondaryChannelReplies handles task detail contexts, background
// task/process reports, and file/media artifacts independently of chat text.
func (s *Store) MaterializeSecondaryChannelReplies(ctx context.Context) error {
	return s.runChannelReplyStages(ctx, []channelReplyStage{
		{"task_detail_context", s.materializeTaskDetailContexts},
		{"task_reply", s.materializeTaskReplies},
		{"process_reply", s.materializeProcessCompletionReplies},
		{"artifact", s.materializeArtifactReplies},
	})
}

func (s *Store) runChannelReplyStages(ctx context.Context, stages []channelReplyStage) error {
	var result error
	for _, stage := range stages {
		if ctx.Err() != nil {
			return errors.Join(result, ctx.Err())
		}
		step, cancel := context.WithTimeout(ctx, 15*time.Second)
		err := stage.run(step)
		cancel()
		if err != nil {
			s.channelLog(ctx, "channel.materialization_retry", "stage", stage.name, "error_code", channelErrorCode(err))
			result = errors.Join(result, err)
		}
	}
	return result
}

type finalChannelReply struct {
	id, binding, input, rootInput, status, turn, provider, sessionID, turnID, handoffState string
	generation                                                                             int64
	cancelReason                                                                           string
	cardConfirmation                                                                       bool
}

func (s *Store) materializeFinalChannelReplies(ctx context.Context) error {
	// Start at the Turn's original Inbox. Choose the last user message admitted
	// into its native context before completion. An existing reply covers the
	// Turn, even if an older Backend delivered it to another Inbox.
	rows, e := s.DB.QueryContext(ctx, `SELECT COALESCE(reply.id,n.id),n.binding_id,n.connection_generation,COALESCE(reply.input_id,i.id),i.id,i.status,COALESCE(t.status,''),b.provider,s.id,COALESCE(t.id::text,''),COALESCE(h.state,''),r.id IS NOT NULL,COALESCE(i.cancel_reason,'')
 FROM manager_channel_inbox n JOIN platform_channel_bindings b ON b.id=n.binding_id
 JOIN manager_inputs i ON i.id=n.input_id JOIN manager_sessions s ON s.id=i.session_id
 LEFT JOIN manager_turns t ON t.id=i.turn_id
 LEFT JOIN manager_task_card_handoffs h ON h.source_turn_id=t.id
   AND t.status='interrupted' AND t.error->>'code'='awaiting_work_commit'
 LEFT JOIN manager_human_requests r ON r.turn_id=t.id AND r.card_task_id IS NOT NULL AND r.replaces_request_id IS NULL
   AND t.status='interrupted' AND t.error->>'code'='awaiting_confirmation'
 LEFT JOIN LATERAL (
   SELECT dest.id, dest.input_id, d.id AS delivery_id
   FROM manager_inputs target JOIN manager_channel_inbox dest ON dest.input_id=target.id
   LEFT JOIN manager_channel_deliveries d ON d.inbox_id=dest.id AND d.kind='reply'
   WHERE target.session_id=i.session_id AND target.turn_id=t.id AND target.seq>i.seq AND dest.status='accepted'
   AND dest.binding_id=n.binding_id AND dest.connection_generation=n.connection_generation
   AND dest.conversation_id=n.conversation_id AND target.channel_principal_id=i.channel_principal_id
   AND target.source_kind='user' AND target.trigger_agent_loop
   AND (d.id IS NOT NULL OR (target.context_state='committed'
     AND (target.context_committed_at IS NULL OR target.context_committed_at<=t.finished_at)))
   ORDER BY (d.id IS NOT NULL) DESC,target.seq DESC,dest.id LIMIT 1
 ) reply ON true
 WHERE n.status='accepted' AND s.mode='chat' AND i.source_kind<>'task_report' AND NOT i.channel_silent AND reply.delivery_id IS NULL
 AND ((i.turn_id IS NULL AND i.status IN ('rejected','canceled'))
   OR (i.id=t.input_id AND t.status IN ('completed','failed','canceled','interrupted')))
 -- A fenced handoff has no outcome until the Manager commits or rejects it.
 AND COALESCE(h.state,'') NOT IN ('preparing','safe')
 AND NOT EXISTS(SELECT FROM manager_chat_intermediate_replies p WHERE p.turn_id=t.id)
 AND NOT EXISTS(SELECT FROM manager_channel_deliveries d WHERE d.inbox_id=n.id AND d.kind='reply')
 ORDER BY row_number() OVER (PARTITION BY s.id ORDER BY n.created_at,n.id),n.created_at,n.id LIMIT 50`)
	if e != nil {
		return e
	}
	defer func() { _ = rows.Close() }() //nolint:errcheck // Explicit closes report iteration/close failures.
	items := []finalChannelReply{}
	for rows.Next() {
		var v finalChannelReply
		if e = rows.Scan(&v.id, &v.binding, &v.generation, &v.input, &v.rootInput, &v.status, &v.turn, &v.provider, &v.sessionID, &v.turnID, &v.handoffState, &v.cardConfirmation, &v.cancelReason); e != nil {
			return errors.Join(e, rows.Close())
		}
		items = append(items, v)
	}
	if e = rows.Err(); e != nil {
		return errors.Join(e, rows.Close())
	}
	if e = rows.Close(); e != nil {
		return e
	}
	var result error
	skipped := make(map[string]bool)
	for _, v := range items {
		if skipped[v.sessionID] {
			continue
		}
		if err := runChannelMaterializationItem(ctx, func(step context.Context) error {
			return s.materializeFinalChannelReply(step, v)
		}); err != nil {
			s.channelLog(ctx, "channel.materialization_retry", "stage", "final_reply", "inbox_id", v.id, "error_code", channelErrorCode(err))
			skipped[v.sessionID] = true
			result = errors.Join(result, err)
		}
	}
	return result
}

func (s *Store) materializeFinalChannelReply(ctx context.Context, v finalChannelReply) error {
	coverage, e := s.channelCoverage(ctx, v)
	if e != nil {
		return e
	}
	var before *int64
	if len(coverage.Segments) > 0 {
		before = &coverage.Segments[0].After
	}
	evs, e := s.DB.QueryContext(ctx, `SELECT event FROM manager_session_events
 WHERE session_id=$1 AND event->>'type'='agent.message' AND COALESCE(event->>'source_kind','') NOT IN ('reply_now','chat_intermediate')
 AND (event->>'turn_id'=$2 OR (event->>'turn_id' IS NULL AND event->>'input_id'=$3))
 AND (NOT $4 OR seq>(SELECT COALESCE(MAX(boundary.seq),9223372036854775807) FROM manager_session_events boundary
 WHERE boundary.session_id=$1 AND boundary.event->>'turn_id'=$2 AND boundary.event->>'type'='agent.tool_result'
 AND boundary.event->>'name' IN ('task_card_confirmation_request','task_card_handoff')))
 AND ($5::bigint IS NULL OR seq <= $5) ORDER BY seq`, v.sessionID, v.turnID, v.rootInput, v.cardConfirmation || v.handoffState == "committed", before)
	if e != nil {
		return e
	}
	defer func() { _ = evs.Close() }() //nolint:errcheck // Each iteration explicitly closes before continuing.
	texts := []string{}
	for evs.Next() {
		var raw []byte
		if e = evs.Scan(&raw); e != nil {
			return errors.Join(e, evs.Close())
		}
		var event struct {
			Content []struct {
				Type string `json:"type"`
				Text string `json:"text"`
			} `json:"content"`
		}
		if e = json.Unmarshal(raw, &event); e != nil {
			return errors.Join(e, evs.Close())
		}
		for _, part := range event.Content {
			if part.Type == "text" && part.Text != "" {
				texts = append(texts, part.Text)
			}
		}
	}
	if e = evs.Err(); e != nil {
		return errors.Join(e, evs.Close())
	}
	if e = evs.Close(); e != nil {
		return e
	}
	projection := coverage.project(v, texts)
	text, format := projection.text, projection.format
	if v.status == "processed" && (v.handoffState == "committed" || v.cardConfirmation) {
		if body := strings.TrimSpace(strings.Join(texts, "\n")); body != "" {
			text, format = body, channelReplyFormat(v.provider, "completed", body)
		} else if v.cardConfirmation {
			text, format = "已发起人工确认，任务将在收到答复后继续。", "text"
		} else {
			text, format = "已完成交接，接手员工将继续处理。", "text"
		}
	}
	deliveryID := service.NewID()
	state, code := projection.state, projection.reason
	if v.status == "canceled" && (v.turnID != "" || v.cancelReason != "session_stopped") {
		state, text, code = "cancelled", "", "cancellation_suppressed"
	}
	e = s.DB.QueryRowContext(ctx, `INSERT INTO manager_channel_deliveries AS d(id,inbox_id,binding_id,connection_generation,kind,text,content_format,status,error_code,waiting_turn_id,dispatch_retries)
 VALUES($1,$2,$3,$4,'reply',$5,$6,$7,NULLIF($8,''),$9,$10)
 ON CONFLICT(inbox_id,kind) DO UPDATE SET text=excluded.text,content_format=excluded.content_format,
 status=excluded.status,error_code=excluded.error_code,waiting_turn_id=excluded.waiting_turn_id,dispatch_retries=excluded.dispatch_retries,updated_at=now()
 WHERE d.waiting_turn_id IS NOT NULL AND d.waiting_turn_id=NULLIF($11,'')::uuid AND d.status IN ('pending','unknown')
 AND (excluded.waiting_turn_id IS NULL OR (d.status='pending' AND excluded.status='unknown')) RETURNING d.id`, deliveryID, v.id, v.binding, v.generation, text, format, state, code, projection.wait, projection.retries, v.turnID).Scan(&deliveryID)
	if errors.Is(e, sql.ErrNoRows) {
		return nil
	}
	if e != nil {
		return e
	}
	s.channelLog(ctx, "channel.outbox_persisted", "provider", v.provider, "binding_id", v.binding, "inbox_id", v.id, "input_id", v.input, "session_id", v.sessionID, "turn_id", v.turnID, "delivery_id", deliveryID, "kind", "reply", "status", state)
	return nil
}

func channelReplyText(inputStatus, turnStatus string, texts []string) string {
	text, _ := channelReplyContent("", inputStatus, turnStatus, texts)
	return text
}

// A terminal failure must not present intermediate model prose as a final answer.
func channelReplyContent(provider, inputStatus, turnStatus string, texts []string) (string, string) {
	if inputStatus == "rejected" {
		return "当前权限或员工配置已变更，本条消息未执行。", "text"
	}
	if inputStatus == "canceled" || turnStatus == "canceled" {
		return chatCancelledText, "text"
	}
	if turnStatus == "failed" || turnStatus == "interrupted" {
		return "本次处理未成功完成，请稍后重试。", "text"
	}
	if text := strings.TrimSpace(strings.Join(texts, "\n")); text != "" {
		return text, channelReplyFormat(provider, turnStatus, text)
	}
	return "本次处理已结束，没有可发送的文字回复。", "text"
}

func channelReplyFormat(provider, turnStatus, text string) string {
	if slices.Contains(markdownReplyProviders(turnStatus, text), provider) {
		return "markdown"
	}
	return "text"
}

func markdownReplyProviders(turnStatus, text string) []string {
	if turnStatus != "completed" || text == "" || strings.Contains(text, "![") || strings.Contains(strings.ToLower(text), "<img") {
		return nil
	}
	return []string{"feishu", "dingtalk"}
}

const deliverySelect = `d.id,d.lease_token,d.binding_id,d.connection_generation,n.external_chat_id,n.provider_message_id,n.thread_id,d.text,d.content_format,CASE WHEN d.authorized_at IS NULL THEN (SELECT provider FROM platform_channel_bindings WHERE id=d.binding_id) ELSE d.provider END,n.external_tenant_id,n.chat_type,CASE WHEN n.chat_type='direct' THEN n.sender_id ELSE '' END,COALESCE(d.provider_request_id,''),COALESCE(d.attempt_target_digest,''),COALESCE(d.query_token::text,''),d.kind,COALESCE(d.artifact_id::text,''),
 COALESCE((SELECT x.title FROM manager_task_detail_deliveries x WHERE x.delivery_id=d.id),''),
 COALESCE((SELECT x.state FROM manager_task_detail_deliveries x WHERE x.delivery_id=d.id),''),
 COALESCE((SELECT x.presentation FROM manager_task_detail_deliveries x WHERE x.delivery_id=d.id),'')`

func scanDelivery(row scanner) (service.ChannelDelivery, error) {
	return scanDeliveryLease(row, false)
}

func scanDeliveryLease(row scanner, authorized bool) (service.ChannelDelivery, error) {
	var v service.ChannelDelivery
	var kind, cardTitle, cardState string
	e := row.Scan(&v.ID, &v.LeaseToken, &v.BindingID, &v.ConnectionGeneration, &v.ChatID, &v.ReplyToMessageID, &v.ThreadID, &v.Text, &v.Format, &v.Provider, &v.ExternalTenantID, &v.ChatType, &v.RecipientID, &v.ProviderRequestID, &v.TargetDigest, &v.QueryToken, &kind, &v.ArtifactID, &cardTitle, &cardState, &v.Presentation)
	if cardTitle != "" {
		// Link-only cards can display schedule metadata while leaving the report
		// reply to its own delivery.
		v.TaskDetailCard = &service.TaskDetailCard{Title: cardTitle, State: cardState, Description: v.Text}
	}
	// A private task result has its own authorized outbox operation. Address
	// the original user even if the interactive callback socket has expired.
	if strings.HasPrefix(kind, humanRejectionDeliveryPrefix) {
		v.ReplyToMessageID = ""
	}
	if v.Provider == "wecom" && v.ChatType == "direct" && v.ThreadID == "" && v.ChatID == v.RecipientID && (strings.HasPrefix(kind, "task_reply:") || strings.HasPrefix(kind, "process_reply:") || strings.HasPrefix(kind, "task_detail:") || v.ArtifactID != "") {
		v.ReplyToMessageID = ""
	}
	// The inbound anchor already formed part of the destination contract.
	// Confirm explicit support only on an ordinary, authorized send so a
	// newer Hub cannot infer this mode from an older Backend's reply hint.
	v.SessionWebhookEligible = authorized && v.Provider == "dingtalk" && dingSessionReply(kind, v.Format, v.ArtifactID != "") && v.ReplyToMessageID != ""
	v.OrdinaryReply = authorized && ordinaryReplyKind(kind)
	v.IdempotencyKey = v.ID
	return v, e
}

func ordinaryReplyKind(kind string) bool {
	return kind == "reply" || kind == "reply_now" || strings.HasPrefix(kind, "chat_intermediate:")
}

func dingSessionReply(kind, format string, artifact bool) bool {
	return ordinaryReplyKind(kind) && !artifact && (format == "text" || format == "markdown")
}

// Only confirmed pre-dispatch failures spend the retry budget.
const (
	maxArtifactDeliveryAttempts = 3
	maxTextDeliveryRetries      = 5
)
const deliveryWaitExpired = `(d.waiting_since IS NOT NULL AND d.waiting_since <= now() -
 CASE WHEN d.artifact_id IS NULL THEN interval '4 minutes' ELSE interval '90 seconds' END)`

// Eligibility is shared by candidate selection and the lane head guard so a
// payload unsupported by a legacy consumer cannot block its supported replies.
const claimableChannelPayload = `(d.content_format='text' OR ($2 AND d.content_format='markdown') OR ($3 AND d.artifact_id IS NOT NULL))
 AND ($4 OR d.kind NOT LIKE 'task_detail:%')
 AND ($5 OR d.kind NOT LIKE 'task_detail:body:%')
 AND (d.artifact_id IS NULL OR NOT EXISTS(
   SELECT FROM manager_artifact_selections current JOIN manager_artifact_selections earlier USING (chat_turn_id,inbox_id)
   JOIN manager_channel_deliveries prev ON prev.inbox_id=earlier.inbox_id AND prev.kind='artifact:'||earlier.chat_turn_id||':'||earlier.artifact_id
   WHERE current.inbox_id=d.inbox_id AND d.kind='artifact:'||current.chat_turn_id||':'||current.artifact_id
   AND earlier.position<current.position AND prev.status IN ('pending','leased','sending')))`

// Lock only the durable head of each destination. SKIP LOCKED skips that
// destination, not just its first row; accepted/unknown sends are never retried
// and no longer occupy a lane once the actual send attempt has returned.
const claimChannelDeliveriesSQL = `WITH eligible AS MATERIALIZED (
 SELECT d.id,d.created_at,d.status,d.lease_until,n.binding_id,n.connection_generation,
   n.external_tenant_id,n.external_chat_id,n.chat_type,n.thread_id
 FROM manager_channel_deliveries d JOIN manager_channel_inbox n ON n.id=d.inbox_id
 WHERE d.status='sending' OR (d.status='leased' AND d.lease_until>now())
 OR ((d.status='pending' OR (d.status='leased' AND d.lease_until<now()))
   AND (` + claimableChannelPayload + `))
 ), claimed AS (
 SELECT d.id FROM manager_channel_deliveries d JOIN eligible x ON x.id=d.id
 WHERE (d.status='pending' OR (d.status='leased' AND d.lease_until<now()))
 AND (x.status='pending' OR (x.status='leased' AND x.lease_until<now()))
 AND ` + claimableChannelPayload + `
 AND d.waiting_turn_id IS NULL AND (d.retry_at IS NULL OR d.retry_at<=now())
 AND NOT ` + deliveryWaitExpired + `
 AND (NOT $6 OR NOT EXISTS (
   SELECT 1 FROM eligible p
   WHERE p.id<>x.id
   AND (p.binding_id,p.connection_generation,p.external_tenant_id,p.external_chat_id,p.chat_type,p.thread_id)=
       (x.binding_id,x.connection_generation,x.external_tenant_id,x.external_chat_id,x.chat_type,x.thread_id)
   AND (p.status='sending' OR (p.status='leased' AND p.lease_until>now()) OR (p.created_at,p.id)<(x.created_at,x.id))
 ))
 ORDER BY d.created_at,d.id FOR UPDATE OF d SKIP LOCKED LIMIT $1),
 updated AS (UPDATE manager_channel_deliveries d SET status='leased',lease_token=gen_random_uuid(),lease_until=now()+interval '30 seconds',attempts=attempts+1,waiting_since=COALESCE(waiting_since,now()),retry_at=NULL,updated_at=now() FROM claimed WHERE d.id=claimed.id RETURNING d.*)
 SELECT ` + deliverySelect + ` FROM updated d JOIN manager_channel_inbox n ON n.id=d.inbox_id ORDER BY d.created_at,d.id`

// Keep each maintenance pass bounded and independent of the claim. Until
// settled, a locked, expired send or exhausted artifact can hold its own
// destination head but never another destination's database transaction.
func (s *Store) settleChannelDeliveries(ctx context.Context) {
	s.runChannelMaintenance(ctx, "expire_sends", `WITH picked AS MATERIALIZED (
 SELECT id FROM manager_channel_deliveries WHERE status='sending' AND lease_until<now()
 ORDER BY lease_until,id LIMIT $1 FOR UPDATE SKIP LOCKED
 ) UPDATE manager_channel_deliveries d SET status='unknown',error_code='send_lease_expired',updated_at=now()
 FROM picked WHERE d.id=picked.id`, channelMaintenanceBatch)
	s.runChannelMaintenance(ctx, "expire_unavailable", `WITH picked AS MATERIALIZED (
 SELECT d.id FROM manager_channel_deliveries d WHERE `+deliveryWaitExpired+`
 AND (d.status='pending' OR (d.status='leased' AND d.lease_until<now()))
 ORDER BY d.waiting_since,d.id LIMIT $1 FOR UPDATE SKIP LOCKED
 ) UPDATE manager_channel_deliveries d SET status='failed',error_code='delivery_connection_unavailable',
 lease_until=NULL,confirmed_at=now(),updated_at=now()
 FROM picked WHERE d.id=picked.id`, channelMaintenanceBatch)
}

func (s *Store) ReleaseChannelDelivery(ctx context.Context, id, lease string) error {
	if !service.ValidID(id) || !service.ValidID(lease) {
		return service.Fail("invalid_argument", 400, "投递身份无效")
	}
	// A replay or a replaced lease cannot touch an authorized attempt.
	_, err := s.DB.ExecContext(ctx, `WITH target AS (
 SELECT d.id,b.enabled AND b.connection_generation=d.connection_generation AND b.identity_epoch=n.identity_epoch
  AND b.external_tenant_id=n.external_tenant_id AND n.binding_id=b.id AS current_binding
 FROM manager_channel_deliveries d JOIN manager_channel_inbox n ON n.id=d.inbox_id
 JOIN platform_channel_bindings b ON b.id=d.binding_id WHERE d.id=$1)
 UPDATE manager_channel_deliveries d SET status=CASE WHEN target.current_binding THEN 'pending' ELSE 'cancelled' END,lease_until=NULL,
 retry_at=CASE WHEN target.current_binding THEN clock_timestamp()+interval '5 seconds' END,
 error_code=CASE WHEN target.current_binding THEN 'binding_unavailable_before_send' ELSE 'binding_unavailable' END,updated_at=now()
 FROM target WHERE d.id=target.id AND d.lease_token=$2 AND d.status='leased' AND d.lease_until>clock_timestamp()`, id, lease)
	return err
}

func (s *Store) ClaimChannelDeliveries(ctx context.Context, limit int, supportsMarkdown bool, supportsMedia ...bool) ([]service.ChannelDelivery, error) {
	if limit < 1 || limit > 50 {
		return nil, service.Fail("invalid_argument", 400, "投递批量无效")
	}
	s.settleChannelDeliveries(ctx)
	tx, e := s.DB.BeginTx(ctx, nil)
	if e != nil {
		return nil, e
	}
	defer func() { _ = tx.Rollback() }() //nolint:errcheck // Preserve operation error.
	media := len(supportsMedia) > 0 && supportsMedia[0]
	taskDetail := len(supportsMedia) > 1 && supportsMedia[1]
	taskDetailBody := len(supportsMedia) > 2 && supportsMedia[2]
	ordered := len(supportsMedia) > 3 && supportsMedia[3]
	rows, e := tx.QueryContext(ctx, claimChannelDeliveriesSQL, limit, supportsMarkdown, media, taskDetail, taskDetailBody, ordered)
	if e != nil {
		return nil, e
	}
	defer func() { _ = rows.Close() }() //nolint:errcheck // Explicit close checked before commit.
	out := []service.ChannelDelivery{}
	for rows.Next() {
		v, e := scanDelivery(rows)
		if e != nil {
			return nil, errors.Join(e, rows.Close())
		}
		out = append(out, v)
	}
	if e = rows.Err(); e != nil {
		return nil, errors.Join(e, rows.Close())
	}
	if e = rows.Close(); e != nil {
		return nil, e
	}
	return out, tx.Commit()
}
func (s *Store) AuthorizeChannelDelivery(ctx context.Context, id, lease string) (service.ChannelDelivery, error) {
	var out service.ChannelDelivery
	if !service.ValidID(id) || !service.ValidID(lease) {
		return out, service.Fail("invalid_argument", 400, "投递身份无效")
	}
	tx, e := s.DB.BeginTx(ctx, nil)
	if e != nil {
		return out, e
	}
	defer func() { _ = tx.Rollback() }() //nolint:errcheck // Preserve operation error.
	// Match lifecycle lock order: binding first, delivery second. This prevents
	// revocation (binding -> queued deliveries) racing authorization inversely.
	var binding string
	e = tx.QueryRowContext(ctx, `SELECT b.id FROM manager_channel_deliveries d JOIN platform_channel_bindings b ON b.id=d.binding_id WHERE d.id=$1 AND d.lease_token=$2 FOR SHARE OF b`, id, lease).Scan(&binding)
	if errors.Is(e, sql.ErrNoRows) {
		return out, service.Fail("lease_lost", 409, "投递租约已失效")
	}
	if e != nil {
		return out, e
	}
	var allowed, recheck bool
	// Fixed refusals may be sent to an authenticated inbound sender without
	// granting them access to a conversation. Model output must keep the authorized destination.
	e = tx.QueryRowContext(ctx, `SELECT `+deliveryAllowedExpression+`,d.kind='reply' AND (d.dispatch_retries>0 OR EXISTS(
 SELECT FROM manager_inputs i WHERE i.id=n.input_id AND i.status='canceled'))
 FROM manager_channel_deliveries d JOIN manager_channel_inbox n ON n.id=d.inbox_id JOIN platform_channel_bindings b ON b.id=d.binding_id JOIN platform_agents a ON a.id=b.agent_id WHERE d.id=$1 AND d.lease_token=$2 AND d.status='leased' AND d.lease_until>clock_timestamp() AND NOT `+deliveryWaitExpired+` FOR UPDATE OF d FOR SHARE OF b,a`, id, lease).Scan(&allowed, &recheck)
	if errors.Is(e, sql.ErrNoRows) {
		return out, service.Fail("lease_lost", 409, "投递租约已失效")
	}
	if e != nil {
		return out, e
	}
	if !allowed {
		if _, e = tx.ExecContext(ctx, `UPDATE manager_channel_deliveries SET status='cancelled',error_code='access_revoked',updated_at=now() WHERE id=$1`, id); e != nil {
			return out, e
		}
		if e = tx.Commit(); e != nil {
			return out, e
		}
		return out, service.Fail("access_revoked", 409, "投递权限已撤销")
	}
	if _, e = tx.ExecContext(ctx, `UPDATE manager_channel_deliveries SET status='sending',waiting_since=NULL,error_code=NULL,provider=(SELECT provider FROM platform_channel_bindings WHERE id=binding_id),authorized_at=CASE WHEN (SELECT provider FROM platform_channel_bindings WHERE id=binding_id)='dingtalk' THEN clock_timestamp() ELSE now() END,lease_until=now()+CASE WHEN artifact_id IS NULL THEN interval '45 seconds' ELSE interval '3 minutes' END,updated_at=now() WHERE id=$1`, id); e != nil {
		return out, e
	}
	out, e = scanDeliveryLease(tx.QueryRowContext(ctx, `SELECT `+deliverySelect+` FROM manager_channel_deliveries d JOIN manager_channel_inbox n ON n.id=d.inbox_id WHERE d.id=$1`, id), true)
	if e != nil {
		return out, e
	}
	if e = s.populateTaskDetailCard(ctx, tx, &out, true); e != nil {
		var issue *service.Error
		if !errors.As(e, &issue) || issue.Status >= 500 {
			return service.ChannelDelivery{}, e
		}
		if _, cleanupErr := tx.ExecContext(ctx, `UPDATE manager_channel_deliveries SET status='cancelled',error_code=$2,updated_at=now() WHERE id=$1`, id, issue.Code); cleanupErr != nil {
			return service.ChannelDelivery{}, cleanupErr
		}
		if _, cleanupErr := tx.ExecContext(ctx, `UPDATE manager_task_detail_deliveries SET sealed_url=NULL WHERE delivery_id=$1`, id); cleanupErr != nil {
			return service.ChannelDelivery{}, cleanupErr
		}
		return service.ChannelDelivery{}, errors.Join(e, tx.Commit())
	}
	out.TargetDigest = deliveryTargetDigest(out)
	if _, e = tx.ExecContext(ctx, `UPDATE manager_channel_deliveries SET attempt_target_digest=$2 WHERE id=$1`, id, out.TargetDigest); e != nil {
		return out, e
	}
	out.RecheckReply = recheck
	out.Allowed = true
	return out, tx.Commit()
}

const chatCancelledText = "本次处理已取消，未完成。"

// A stopped input has no execution rights. This exception only authorizes
// the built-in status on its own inbound message, never model content.
const stoppedChannelNotice = `d.kind='reply' AND d.content_format='text' AND d.text='` + chatCancelledText + `'
 AND d.artifact_id IS NULL AND n.status='accepted' AND b.id=n.binding_id AND n.connection_generation=d.connection_generation
 AND n.identity_epoch=b.identity_epoch AND manager_channel_actor_allowed(n.principal_id,n.conversation_id,d.connection_generation)
 AND EXISTS (SELECT FROM manager_inputs i JOIN manager_sessions s ON s.id=i.session_id
 JOIN manager_conversations c ON c.id=s.conversation_id JOIN manager_channel_principals p ON p.id=n.principal_id
 WHERE i.id=n.input_id AND i.status='canceled' AND i.cancel_reason='session_stopped' AND i.turn_id IS NULL
 AND i.source_kind='user' AND i.trigger_agent_loop AND i.channel_principal_id=p.id AND p.external_user_id=n.sender_id
 AND i.channel_generation=n.connection_generation AND s.mode='chat' AND s.lifecycle='active' AND c.lifecycle='active'
 AND c.id=n.conversation_id AND s.agent_id=a.id AND c.external_chat_id=n.external_chat_id
 AND c.channel_chat_type=n.chat_type AND c.channel_thread_id=n.thread_id AND manager_execution_epoch_matches(i.id,a.admission_epoch))
 AND NOT EXISTS (SELECT FROM manager_task_detail_deliveries x WHERE x.delivery_id=d.id)`

const deliveryAllowedExpression = `b.enabled AND b.connection_generation=d.connection_generation AND (b.external_tenant_id<>'' AND b.external_tenant_id=n.external_tenant_id) AND (n.chat_type='direct' OR (manager_channel_group_allowed(n.binding_id,n.identity_epoch,n.external_tenant_id,n.external_chat_id,n.sender_id) AND NOT EXISTS(SELECT 1 FROM manager_channel_groups g WHERE g.binding_id=n.binding_id AND g.identity_epoch=n.identity_epoch AND g.external_tenant_id=n.external_tenant_id AND g.external_chat_id=n.external_chat_id AND g.watermark_ms>n.trigger_created_at_ms) AND NOT EXISTS(SELECT 1 FROM manager_channel_group_members gm WHERE gm.binding_id=n.binding_id AND gm.identity_epoch=n.identity_epoch AND gm.external_tenant_id=n.external_tenant_id AND gm.external_chat_id=n.external_chat_id AND gm.member_id=n.sender_id AND gm.watermark_ms>n.trigger_created_at_ms)))
 AND (d.kind<>'reply' OR NOT EXISTS(
 SELECT FROM manager_inputs i JOIN manager_sessions s ON s.id=i.session_id JOIN manager_turns t ON t.id=i.turn_id
 JOIN manager_inputs root ON root.id=t.input_id JOIN manager_conversations c ON c.id=s.conversation_id
 WHERE i.id=n.input_id AND t.channel_final_parts IS NOT NULL AND t.status='completed'
 AND (root.seq<=s.stop_input_seq OR s.lifecycle<>'active' OR c.lifecycle<>'active' OR NOT manager_runtime_input_actor_allowed(root.id))))
 AND (d.kind NOT LIKE 'human_rejection:%' OR (n.status='accepted' AND manager_human_channel_inbox_current(n.id,n.principal_id)
  AND EXISTS(SELECT FROM manager_inputs i JOIN manager_sessions src ON src.id=i.session_id
   WHERE i.id=n.input_id AND src.conversation_id=n.conversation_id AND src.lifecycle='active'
    AND i.channel_principal_id=n.principal_id AND i.admission_epoch=a.admission_epoch AND manager_input_actor_allowed(i.id))))
 AND ((d.kind<>'reply_now' AND d.kind NOT LIKE 'chat_intermediate:%') OR EXISTS(SELECT FROM manager_inputs ri
 JOIN manager_sessions rs ON rs.id=ri.session_id JOIN manager_conversations rc ON rc.id=rs.conversation_id
 WHERE ri.id=n.input_id AND rs.conversation_id=n.conversation_id AND rs.mode='chat' AND rs.lifecycle='active'
  AND rc.lifecycle='active' AND ri.source_kind='user' AND ri.status IN ('started','processed')
  AND manager_execution_epoch_matches(ri.id,a.admission_epoch) AND ri.seq>rs.stop_input_seq AND manager_runtime_input_actor_allowed(ri.id)))
 AND (d.kind NOT LIKE 'process_reply:%' OR EXISTS(
  SELECT FROM manager_inputs i JOIN manager_turns t ON t.input_id=i.id
  JOIN manager_process_completions p ON (p.session_id,p.process_id)=(i.session_id,i.process_completion_id)
  WHERE d.kind='process_reply:'||t.id::text AND p.reply_origin_input_id=n.input_id
  AND manager_runtime_input_actor_allowed(i.id) AND manager_runtime_input_actor_allowed(n.input_id)))
 AND (d.artifact_id IS NULL OR NOT EXISTS(
  SELECT FROM manager_artifact_selections sel JOIN manager_turns t ON t.id=sel.chat_turn_id
  JOIN manager_inputs i ON i.id=t.input_id
  WHERE sel.inbox_id=d.inbox_id AND d.kind='artifact:'||t.id::text||':'||sel.artifact_id::text
  AND i.process_completion_id IS NOT NULL AND NOT (manager_runtime_input_actor_allowed(i.id) AND manager_runtime_input_actor_allowed(n.input_id))))
 AND CASE d.kind WHEN 'fixed' THEN true
 ELSE a.enabled AND CASE
 WHEN EXISTS(SELECT FROM manager_inputs stopped WHERE stopped.id=n.input_id AND stopped.status='canceled')
 THEN (` + stoppedChannelNotice + `)
 ELSE (CASE
 WHEN d.kind IN ('reply','reply_now') OR d.kind LIKE 'chat_intermediate:%' OR d.kind LIKE 'task_reply:%' OR d.kind LIKE 'process_reply:%' OR (d.artifact_id IS NOT NULL AND d.kind LIKE 'artifact:%')
 THEN COALESCE(manager_admitted_chat_input_live(n.input_id),manager_channel_actor_allowed(n.principal_id,n.conversation_id,d.connection_generation))
 ELSE manager_channel_actor_allowed(n.principal_id,n.conversation_id,d.connection_generation) END
 OR (d.kind='reply' AND manager_human_chat_input_allowed(n.input_id))) END END`
