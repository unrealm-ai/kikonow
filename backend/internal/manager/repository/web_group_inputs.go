package repository

import (
	"context"
	"database/sql"
	"errors"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/jackc/pgx/v5/pgconn"
	"github.com/unrealm-ai/kikonow/backend/internal/manager/service"
)

type webGroupJob struct {
	id, group, message, agent, actor, workspace string
	seq, groupEpoch, agentEpoch, memberEpoch    int64
	admissionEpoch                              int64
	agentEnabled                                bool
}

type webGroupInboxCursor struct {
	createdAt *time.Time
	id        string
}

const webGroupInboxAuthorized = `EXISTS(
 SELECT FROM platform_web_group_agents ga JOIN platform_web_group_members gm ON gm.group_id=ga.group_id
 WHERE ga.group_id=n.group_id AND ga.agent_id=n.agent_id AND gm.user_id=n.sender_id
   AND g.admission_epoch=n.group_epoch AND ga.admission_epoch=n.agent_epoch AND gm.admission_epoch=n.member_epoch
   AND platform_web_group_agent_allowed(g.workspace_id,n.group_id,n.agent_id,n.sender_id)
)`

// A full live queue cannot accept its next message. The eligibility check is
// only a scheduling hint: the transaction below still checks auth and capacity
// under their original locks. A revoked head remains eligible for rejection.
const webGroupInboxCandidate = `SELECT n.id,n.group_id,m.workspace_id,m.created_at
 FROM manager_web_group_inbox n
 JOIN manager_web_group_messages m ON m.id=n.message_id
 JOIN platform_web_groups g ON g.id=n.group_id
 JOIN platform_workspaces w ON w.id=g.workspace_id
 WHERE n.status='pending' AND (n.retry_at IS NULL OR n.retry_at<=now())
 AND ($1::timestamptz IS NULL OR (m.created_at,n.id)>($1,NULLIF($2,'')::uuid))
 AND NOT EXISTS(SELECT FROM manager_web_group_inbox p
  WHERE p.group_id=n.group_id AND p.agent_id=n.agent_id AND p.status='pending' AND p.message_seq<n.message_seq)
 AND CASE WHEN EXISTS(
  SELECT FROM manager_conversations c
  JOIN manager_sessions s ON s.conversation_id=c.id AND s.mode='chat'
  JOIN manager_inputs i ON i.session_id=s.id AND i.status='queued'
  WHERE c.web_group_id=n.group_id AND c.agent_id=n.agent_id
    AND c.web_group_epoch=n.group_epoch AND c.web_group_agent_epoch=n.agent_epoch
  GROUP BY s.id HAVING count(*) >= $3 AND bool_or(i.trigger_agent_loop)
 ) THEN NOT ` + webGroupInboxAuthorized + ` ELSE true END
 ORDER BY m.created_at,n.id LIMIT 1 FOR SHARE OF g SKIP LOCKED FOR KEY SHARE OF w SKIP LOCKED`

func (s *Store) ProcessWebGroupInbox(ctx context.Context) error {
	var after webGroupInboxCursor
	// Capacity is screened across all lanes in SQL. Bound race/lock retries
	// within this call, walking past the skipped heads rather than busy looping.
	for range 8 {
		next, processed, err := s.tryWebGroupInbox(ctx, after)
		if err != nil {
			if pg, ok := errors.AsType[*pgconn.PgError](err); next.createdAt == nil || !ok || pg.Code != "55P03" {
				return err
			}
		} else if processed || next.createdAt == nil {
			return nil
		}
		after = next
	}
	return nil
}

func (s *Store) tryWebGroupInbox(ctx context.Context, after webGroupInboxCursor) (webGroupInboxCursor, bool, error) {
	tx, err := s.DB.BeginTx(ctx, nil)
	if err != nil {
		return webGroupInboxCursor{}, false, err
	}
	defer func() { _ = tx.Rollback() }() //nolint:errcheck // Commit owns success.
	var job webGroupJob
	var createdAt time.Time
	err = tx.QueryRowContext(ctx, webGroupInboxCandidate, after.createdAt, after.id, service.InputQueueLimit).Scan(&job.id, &job.group, &job.workspace, &createdAt)
	if errors.Is(err, sql.ErrNoRows) {
		return webGroupInboxCursor{}, false, nil
	}
	if err != nil {
		return webGroupInboxCursor{}, false, err
	}
	next := webGroupInboxCursor{createdAt: &createdAt, id: job.id}
	// Keep group-first lock order. The group scan skips unavailable group rows;
	// bound waits on subsequent session, conversation and other row locks.
	if _, err = tx.ExecContext(ctx, `SET LOCAL lock_timeout = '100ms'`); err != nil {
		return next, false, err
	}
	processed, err := s.processWebGroupJob(ctx, tx, job)
	return next, processed, err
}

func (s *Store) processWebGroupJob(ctx context.Context, tx *sql.Tx, job webGroupJob) (bool, error) {
	err := tx.QueryRowContext(ctx, `SELECT message_id,agent_id,sender_id,message_seq,group_epoch,agent_epoch,member_epoch
 FROM manager_web_group_inbox WHERE id=$1 AND status='pending' AND (retry_at IS NULL OR retry_at<=now()) FOR UPDATE SKIP LOCKED`, job.id).
		Scan(&job.message, &job.agent, &job.actor, &job.seq, &job.groupEpoch, &job.agentEpoch, &job.memberEpoch)
	if errors.Is(err, sql.ErrNoRows) {
		return false, nil
	}
	if err != nil {
		return false, err
	}
	// Keep the inbox lock across rollback. A local failure may have already
	// created a session or inserted history. Never commit that partial work.
	if _, err = tx.ExecContext(ctx, "SAVEPOINT web_group_admission"); err != nil {
		return false, err
	}
	processed, err := s.admitWebGroupJob(ctx, tx, job)
	if err == nil {
		if !processed {
			return false, nil
		}
		return true, tx.Commit()
	}
	pg, pgOK := errors.AsType[*pgconn.PgError](err)
	if pgOK && pg.Code == "55P03" {
		return false, err
	}
	if _, rollbackErr := tx.ExecContext(ctx, "ROLLBACK TO SAVEPOINT web_group_admission"); rollbackErr != nil {
		return false, errors.Join(err, rollbackErr)
	}
	// Keep transient failures at the head of their own group/agent, even
	// between polling passes. Only confirmed invalid input is terminal.
	fatal := pg != nil && pg.Code == "23514" && pg.ConstraintName == "manager_inputs_text_check"
	code := channelErrorCode(err)
	if fatal {
		code = "invalid_input_text"
	}
	_, updateErr := tx.ExecContext(ctx, `UPDATE manager_web_group_inbox SET
 status=CASE WHEN $2 THEN 'rejected' ELSE 'pending' END, error_code=$3,reply_done=$2,
 retry_at=CASE WHEN $2 THEN NULL ELSE clock_timestamp()+interval '30 seconds' END
 WHERE id=$1 AND status='pending' AND input_id IS NULL`, job.id, fatal, code)
	if updateErr != nil {
		return false, errors.Join(err, updateErr)
	}
	if commitErr := tx.Commit(); commitErr != nil {
		return false, commitErr
	}
	s.channelLog(ctx, "web_group.inbox_processing_failed", "inbox_id", job.id, "error_code", code, "deferred", !fatal)
	return false, nil
}

func (s *Store) admitWebGroupJob(ctx context.Context, tx *sql.Tx, job webGroupJob) (bool, error) {
	allowed, err := job.authorize(ctx, tx)
	if err != nil {
		return false, err
	}
	if !allowed {
		_, err = tx.ExecContext(ctx, `UPDATE manager_web_group_inbox SET status='rejected',error_code='authorization_changed',reply_done=true WHERE id=$1`, job.id)
		if err != nil {
			return false, err
		}
		return true, nil
	}
	t, err := s.webGroupSession(ctx, tx, job)
	if err != nil {
		return false, err
	}
	if t.state.TriggerQueueFull() {
		return false, nil
	}
	if t.state.Conversation.Lifecycle != "active" {
		return false, visibleError(sql.ErrNoRows)
	}
	t.webGroupMemberEpoch = &job.memberEpoch
	if err = s.appendWebGroupJob(ctx, tx, t, job, 0); err != nil {
		return false, err
	}
	return true, nil
}

func (j *webGroupJob) authorize(ctx context.Context, tx *sql.Tx) (bool, error) {
	// The group is already locked. Pin the remaining mutable intake facts before
	// evaluating the policy so the result can cover all Inputs in this batch.
	err := tx.QueryRowContext(ctx, `SELECT a.enabled,a.admission_epoch FROM platform_agents a
 JOIN platform_members m ON m.workspace_id=a.workspace_id AND m.user_id=$3
 JOIN platform_web_group_members gm ON gm.workspace_id=a.workspace_id AND gm.group_id=$4 AND gm.user_id=m.user_id
 JOIN platform_web_group_agents ga ON ga.workspace_id=a.workspace_id AND ga.group_id=gm.group_id AND ga.agent_id=a.id
 WHERE a.workspace_id=$1 AND a.id=$2 FOR SHARE OF a,m,gm,ga`, j.workspace, j.agent, j.actor, j.group).
		Scan(&j.agentEnabled, &j.admissionEpoch)
	if errors.Is(err, sql.ErrNoRows) {
		return false, nil
	}
	if err != nil {
		return false, err
	}
	var allowed bool
	err = tx.QueryRowContext(ctx, `SELECT `+webGroupInboxAuthorized+` FROM manager_web_group_inbox n
 JOIN platform_web_groups g ON g.id=n.group_id WHERE n.id=$1`, j.id).Scan(&allowed)
	return allowed, err
}

func (s *Store) webGroupSession(ctx context.Context, tx *sql.Tx, j webGroupJob) (*sessionTx, error) {
	var conversation string
	err := tx.QueryRowContext(ctx, `INSERT INTO manager_conversations(id,workspace_id,agent_id,created_by,web_group_id,web_group_epoch,web_group_agent_epoch) VALUES($1,$2,$3,$4,$5,$6,$7) ON CONFLICT(web_group_id,agent_id,web_group_epoch,web_group_agent_epoch) WHERE web_group_id IS NOT NULL DO UPDATE SET web_group_id=EXCLUDED.web_group_id RETURNING id`, service.NewID(), j.workspace, j.agent, j.actor, j.group, j.groupEpoch, j.agentEpoch).Scan(&conversation)
	if err != nil {
		return nil, err
	}
	t := &sessionTx{ctx: service.WithWebGroupExecution(ctx, service.WebGroupExecution{ConversationID: conversation}), tx: tx, target: service.Target{Workspace: j.workspace, Actor: j.actor, Conversation: conversation}, store: s}
	t.state.AgentID = j.agent
	t.state.OwnerLifecycle = "active"
	t.state.Conversation, err = scanConversation(tx.QueryRowContext(ctx, `SELECT `+conversationColumns+` FROM manager_conversations c WHERE c.id=$1`, conversation))
	if err != nil {
		return nil, err
	}
	t.state.AgentEnabled, t.state.AdmissionEpoch = j.agentEnabled, j.admissionEpoch
	err = tx.QueryRowContext(ctx, `SELECT id FROM manager_sessions WHERE conversation_id=$1 AND mode='chat' FOR UPDATE`, conversation).Scan(&t.target.Session)
	if err == nil {
		return t, t.refresh()
	}
	if !errors.Is(err, sql.ErrNoRows) {
		return nil, err
	}
	cfg, err := t.Configuration("chat")
	if err != nil {
		return nil, err
	}
	v := service.Session{ID: service.NewID(), WorkspaceID: j.workspace, AgentID: j.agent, ConversationID: conversation, CreatedBy: j.actor, Mode: "chat", Lifecycle: "active", Revision: 1, Configuration: cfg, CreatedAt: time.Now().UTC()}
	if err = t.InsertSession(v); err != nil {
		return nil, err
	}
	return t, nil
}
func (s *Store) appendWebGroupJob(ctx context.Context, tx *sql.Tx, t *sessionTx, j webGroupJob, floor int64) error {
	var boundary int64
	if err := tx.QueryRowContext(ctx, `SELECT web_group_boundary FROM manager_conversations WHERE id=$1`, t.target.Conversation).Scan(&boundary); err != nil {
		return err
	}
	if boundary > floor {
		floor = boundary
	}
	var enabled bool
	var limit int
	if err := tx.QueryRowContext(ctx, `SELECT (p.history->>'enabled')::boolean,(p.history->>'limit')::integer FROM platform_agents a CROSS JOIN LATERAL (SELECT platform_agent_usage_projection(a.usage_config,'web',NULL,0)->'history' AS history) p WHERE a.id=$1`, j.agent).Scan(&enabled, &limit); err != nil {
		return err
	}
	if !enabled || limit < 0 {
		limit = 0
	}
	if remaining := max(0, service.ChatContextLimit-t.state.Session.Execution.QueuedInputCount); remaining < limit {
		limit = remaining
	}
	rows, err := tx.QueryContext(ctx, `SELECT `+webMessageColumns+` FROM (SELECT * FROM manager_web_group_messages WHERE group_id=$1 AND seq>$2 AND seq<$3 ORDER BY seq DESC LIMIT $4) recent ORDER BY seq`, j.group, floor, j.seq, limit)
	if err != nil {
		return err
	}
	defer func() { _ = rows.Close() }() //nolint:errcheck // Explicit closes report errors.
	items := []service.WebGroupMessage{}
	for rows.Next() {
		v, e := scanWebMessage(rows)
		if e != nil {
			return errors.Join(e, rows.Close())
		}
		items = append(items, v)
	}
	if err = errors.Join(rows.Err(), rows.Close()); err != nil {
		return err
	}
	current, err := scanWebMessage(tx.QueryRowContext(ctx, `SELECT `+webMessageColumns+` FROM manager_web_group_messages WHERE id=$1`, j.message))
	if err != nil {
		return err
	}
	items = append(items, current)
	var trigger service.Input
	var historyGap bool
	for index, msg := range items {
		isTrigger := index == len(items)-1
		// Old assistant/system messages were not subject to the user input
		// limit. An invalid optional quotation must not reject the new request.
		if !isTrigger && !usableWebGroupHistory(msg) {
			historyGap = true
			continue
		}
		prefix, e := webGroupInputPrefix(ctx, tx, msg)
		if e != nil {
			return e
		}
		kind := "user"
		if msg.Kind != "user" {
			kind = "system"
		}
		input, e := t.insertInput(service.Input{ID: service.NewID(), SessionID: t.target.Session, SubmittedBy: j.actor, Text: msg.Text, DeliveryMode: "queue", SourceKind: kind, Status: "queued", TriggerAgentLoop: &isTrigger, CreatedAt: time.Now().UTC()}, prefix)
		if e != nil {
			return e
		}
		if e = t.Event("input.updated", &input.ID, nil, service.InputFields(input)); e != nil {
			return e
		}
		if isTrigger {
			trigger = input
		}
	}
	if _, err = tx.ExecContext(ctx, `UPDATE manager_conversations SET web_group_boundary=$2 WHERE id=$1`, t.target.Conversation, j.seq); err != nil {
		return err
	}
	if _, err = tx.ExecContext(ctx, `UPDATE manager_web_group_inbox SET status='accepted',retry_at=NULL,error_code=CASE WHEN $4 THEN 'history_input_unavailable' END,conversation_id=$2,input_id=$3 WHERE id=$1`, j.id, t.target.Conversation, trigger.ID, historyGap); err != nil {
		return err
	}
	return t.SnapshotEvent()
}
func usableWebGroupHistory(msg service.WebGroupMessage) bool {
	return msg.Text != "" && utf8.RuneCountInString(msg.Text) <= 65536
}

func webGroupInputPrefix(ctx context.Context, tx *sql.Tx, m service.WebGroupMessage) (string, error) {
	name := channelLabel(m.DisplayName)
	if name == "" {
		name = "群成员"
	}
	if m.Kind != "user" {
		return "[系统消息]" + name + "：", nil
	}
	text := "[说话人=" + name + "]"
	names := []string{}
	for _, id := range m.MentionAgentIDs {
		var label string
		if err := tx.QueryRowContext(ctx, `SELECT name FROM platform_agents WHERE id=$1`, id).Scan(&label); err != nil {
			return "", err
		}
		label = strings.ReplaceAll(channelLabel(label), ",", "，")
		if label != "" {
			names = append(names, label)
		}
	}
	if len(names) > 0 {
		text += "[被@人=" + strings.Join(names, ",") + "]"
	}
	return text, nil
}

// Every input (including delegated tasks/reports) records the member generation.
func (t *sessionTx) stampWebGroupInput(v service.Input) error {
	if v.NotificationID != nil {
		return nil // The authorized notification has no member identity.
	}
	id := v.ID
	if t.webGroupMemberEpoch != nil {
		_, err := t.tx.ExecContext(t.ctx, `UPDATE manager_inputs SET web_group_member_epoch=$2 WHERE id=$1`, id, *t.webGroupMemberEpoch)
		return err
	}
	if t.target.TaskSpaceID != "" {
		return nil
	}
	var group *string
	if err := t.tx.QueryRowContext(t.ctx, `SELECT web_group_id FROM manager_conversations WHERE id=$1`, t.target.Conversation).Scan(&group); err != nil {
		return err
	}
	if group == nil {
		return nil
	}
	var epoch int64
	if err := t.tx.QueryRowContext(t.ctx, `SELECT gm.admission_epoch FROM platform_web_group_members gm WHERE gm.group_id=$1 AND gm.user_id=$2
 AND COALESCE((
  SELECT manager_task_report_origin_live(r.id) AND i.session_id=chat.id AND i.submitted_by=gm.user_id
   AND origin.submitted_by=gm.user_id AND origin.web_group_member_epoch=gm.admission_epoch AND chat.conversation_id=$3
  FROM manager_inputs i JOIN manager_task_reports r ON r.id=i.report_id
  JOIN manager_inputs origin ON origin.id=r.origin_chat_input_id
  JOIN manager_sessions chat ON chat.id=r.target_session_id
  WHERE i.id=$4 AND i.source_kind='task_report'),manager_web_group_actor_allowed($3,$2))`, *group, t.target.Actor, t.target.Conversation, id).Scan(&epoch); err != nil {
		return visibleError(err)
	}
	_, err := t.tx.ExecContext(t.ctx, `UPDATE manager_inputs SET web_group_member_epoch=$2 WHERE id=$1`, id, epoch)
	return err
}
