package repository

import (
	"context"
	"time"

	"github.com/unrealm-ai/kikonow/backend/internal/manager/service"
)

// Use the same visibility predicate as GET session. A left join keeps new
// sessions visible without fabricating completed turns or token counts.
func (s *Store) SessionReport(ctx context.Context, w, actor, id string) (service.SessionReport, error) {
	v := service.SessionReport{ID: id, Status: "idle", Usage: service.NewReportUsage("turn")}
	rows, err := s.DB.QueryContext(ctx, `SELECT t.status,t.started_at,t.finished_at,t.usage,
 (SELECT e.created_at FROM manager_session_events e WHERE e.session_id=$3 AND e.workspace_id=$1 AND e.event->>'type'='agent.message' ORDER BY seq LIMIT 1)`+
		sessionFrom+` LEFT JOIN manager_turns t ON t.session_id=s.id AND t.workspace_id=s.workspace_id
 WHERE s.workspace_id=$1 AND s.id=$3 AND `+sessionRead(ctx, actor)+` ORDER BY t.turn_no`, w, actor, id)
	if err != nil {
		return v, err
	}
	defer func() { _ = rows.Close() }() //nolint:errcheck // rows.Err covers read-only iteration.
	var start, end, first *time.Time
	found := false
	for rows.Next() {
		found = true
		var status *string
		var at *time.Time
		var raw []byte
		if err = rows.Scan(&status, &at, &end, &raw, &first); err != nil {
			return v, err
		}
		if status == nil {
			continue
		}
		if v.Metrics.Turns == 0 {
			start = at
		}
		v.Status = *status
		v.Metrics.Turns++
		v.Usage.Add(raw)
	}
	if err = rows.Err(); err != nil {
		return v, err
	}
	if !found {
		return v, service.Fail("resource_not_found", 404, "资源不存在")
	}
	v.Metrics.Elapsed = service.ElapsedMillis(start, end)
	v.Metrics.FirstMessage = service.ElapsedMillis(start, first)
	return v, nil
}

func (s *Store) PublishedArtifacts(ctx context.Context, w, actor, id string, at time.Time, after string, n int) ([]service.PublishedArtifact, error) {
	if _, err := s.Session(ctx, w, actor, id); err != nil {
		return nil, err
	}
	rows, err := s.DB.QueryContext(ctx, `SELECT f.id,f.version,f.name,f.media_type,f.size_bytes,f.created_at`+sessionFrom+
		` JOIN manager_task_artifacts f ON f.turn_id IN (SELECT t.id FROM manager_turns t WHERE t.session_id=s.id)
 OR f.id IN (SELECT r.artifact_id FROM manager_web_reply_artifacts r JOIN manager_turns t ON t.id=r.chat_turn_id WHERE t.session_id=s.id)
 WHERE s.workspace_id=$1 AND s.id=$3 AND `+sessionRead(ctx, actor)+publishedSessionArtifact()+
		` AND ($5='' OR (f.created_at,f.id)>($4::timestamptz,NULLIF($5,'')::uuid)) ORDER BY f.created_at,f.id LIMIT $6`, w, actor, id, at, after, n)
	if err != nil {
		return nil, err
	}
	defer func() { _ = rows.Close() }() //nolint:errcheck // rows.Err covers read-only iteration.
	items := []service.PublishedArtifact{}
	for rows.Next() {
		var v service.PublishedArtifact
		if err = rows.Scan(&v.ID, &v.Version, &v.Name, &v.MediaType, &v.Size, &v.Created); err != nil {
			return nil, err
		}
		items = append(items, v)
	}
	return items, rows.Err()
}

// Conversation projects are shared. Reject the entire read once any other
// session, principal or outstanding work can affect this directory.
func (s *Store) OutputScope(ctx context.Context, w, actor, id string) (service.OutputScope, error) {
	var v service.OutputScope
	var stable bool
	err := s.DB.QueryRowContext(ctx, `SELECT c.id,s.agent_id,
 COALESCE((SELECT t.id::text FROM manager_turns t WHERE t.session_id=s.id AND t.finished_at IS NOT NULL ORDER BY turn_no DESC LIMIT 1),''),
 s.active_turn_id IS NULL AND COALESCE(s.background_process_count, -1)=0 AND s.block_reason IS NULL
 AND s.applied_stop_revision=s.stop_revision AND NOT EXISTS(SELECT 1 FROM manager_inputs i WHERE i.session_id=s.id AND i.status IN ('queued','started'))`+sessionFrom+
		` WHERE s.workspace_id=$1 AND s.id=$3 AND `+sessionRead(ctx, actor)+`
 AND c.workspace_id=s.workspace_id AND c.agent_id=s.agent_id AND c.created_by=$2 AND s.created_by=$2 AND s.mode='task'
 AND c.lifecycle='active' AND s.lifecycle='active' AND a.enabled AND platform_agent_web_allowed(s.workspace_id,s.agent_id,$2)
 AND c.web_user_id IS NULL AND c.web_group_id IS NULL AND c.channel_binding_id IS NULL AND NOT c.workspace_mcp
 AND s.trigger_id IS NULL AND s.task_space_id IS NULL AND NOT platform_is_workspace_mcp($2)
 AND NOT EXISTS(SELECT 1 FROM manager_sessions other WHERE other.conversation_id=c.id AND other.id<>s.id)
 AND NOT EXISTS(SELECT 1 FROM manager_inputs i WHERE i.session_id=s.id AND i.submitted_by IS DISTINCT FROM $2::uuid)`, w, actor, id).Scan(&v.Conversation, &v.Agent, &v.Turn, &stable)
	if err != nil {
		return v, visibleError(err)
	}
	if !stable || v.Turn == "" {
		return v, service.Fail("output_busy", 409, "会话尚未停稳")
	}
	return v, nil
}
