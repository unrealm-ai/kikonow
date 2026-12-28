package repository

import (
	"context"
	"database/sql"
	"encoding/json"

	"github.com/unrealm-ai/kikonow/backend/internal/manager/service"
)

// A group grant applies inside that group only. The task center is personal.
const webFollower = `EXISTS(SELECT FROM manager_task_card_followers f
 JOIN platform_members member ON member.workspace_id=f.workspace_id AND member.user_id=f.subject_id AND member.status='active'
 WHERE f.task_id=k.id AND f.kind='user' AND f.subject_id=$2)`

const cardConfirmer = `(SELECT manager_human_recipient_name(r.workspace_id,r.agent_id,r.recipient,false)
 FROM manager_human_requests r WHERE r.card_task_id=k.id AND r.card_edition=k.card_edition AND r.state='pending' AND r.card_gate_released_at IS NULL)`
const cardCreatorName = `COALESCE((SELECT name FROM platform_accounts WHERE id=k.card_creator_user_id),
 (SELECT provider||' · '||external_user_id FROM manager_channel_principals WHERE id=k.card_creator_principal_id))`

// Active workspace members permitted by a Project (active or archived) may read
// historical Task Card facts without gaining private chat/session visibility.
const projectCardReadable = `(k.project_id IS NOT NULL AND k.card_title IS NOT NULL AND platform_project_member_readable(k.workspace_id,k.project_id,$2::uuid))`

const webCardMetadata = `CASE WHEN k.card_title IS NOT NULL THEN jsonb_build_object(
 'can_manage',COALESCE(k.card_creator_user_id=$2,false),
 'shared_only',NOT (` + webCardAccess + ` OR ` + projectCardReadable + `),
 'creator',` + cardCreatorName + `,'confirmer',` + cardConfirmer + `,
 'followers',CASE WHEN k.card_creator_user_id=$2 THEN (
 SELECT jsonb_agg(jsonb_build_object('kind',f.kind,'id',f.subject_id,
 'name',COALESCE(u.name,g.title,p.provider||' · '||p.external_user_id,c.title,c.external_chat_id)) ORDER BY f.kind,f.subject_id)
 FROM manager_task_card_followers f
 LEFT JOIN platform_accounts u ON f.kind='user' AND u.id=f.subject_id
 LEFT JOIN platform_web_groups g ON f.kind='web_group' AND g.id=f.subject_id
 LEFT JOIN manager_channel_principals p ON f.kind='principal' AND p.id=f.subject_id
 LEFT JOIN manager_conversations c ON f.kind='channel_group' AND c.id=f.subject_id
 WHERE f.task_id=k.id) END) END`

// Use an allowlist for audience-only cards. Session titles, relationships,
// unpublished results and execution fields are private even if present in SQL.
func applyCardMetadata(v *service.Task, raw []byte, private bool) error {
	if v.Card == nil || len(raw) == 0 {
		return nil
	}
	if err := json.Unmarshal(raw, v.Card); err != nil {
		return err
	}
	c := v.Card
	if private {
		c.SharedOnly = false
	}
	if !c.SharedOnly {
		return nil
	}
	title := c.Title
	result := ""
	if v.Source.Kind == "trigger" {
		title = "触发任务"
	} else if c.State == "delivered" {
		result = c.Result
	}
	v.Card = &service.TaskCard{Title: title, Edition: c.Edition, Version: c.Version, State: c.State, BusinessState: c.BusinessState, Result: result, SharedOnly: true, RequiredFiles: []string{}, Files: []service.CardArtifact{}}
	v.Title = &v.Card.Title
	v.ReportedProgress = nil
	v.TaskSpaceID = nil
	v.Execution = service.Execution{State: "idle"}
	v.Revision = c.Version
	return nil
}

func loadCardTimeline(ctx context.Context, tx *sql.Tx, v *service.Task) error {
	var data []byte
	err := tx.QueryRowContext(ctx, `SELECT jsonb_agg(x ORDER BY x.at NULLS LAST,x.edition,x.kind,x.text) FROM (
 SELECT * FROM (
 SELECT ev.created_at AS at,'progress' AS kind,ev.event->>'summary' AS text, NULL::integer AS edition
 FROM manager_sessions s JOIN manager_session_events ev ON ev.session_id=s.id
 WHERE s.task_id=$1 AND ev.event->>'type'='task.progress_updated' AND ev.event->>'task_id'=$1::uuid::text
 UNION ALL SELECT (ed.progress->>'occurred_at')::timestamptz,'progress',ed.progress->>'summary',ed.edition
 FROM manager_task_card_editions ed JOIN manager_tasks k ON k.id=ed.task_id
 JOIN manager_turns t ON t.id::text=ed.progress->>'turn_id' AND t.session_id=k.source_chat_session_id
 WHERE ed.task_id=$1 AND ed.progress->>'summary'<>''
 UNION ALL SELECT created_at,'comment',body,NULL FROM manager_task_card_comments WHERE task_id=$1
 UNION ALL SELECT h.created_at,'handoff',a.name,h.edition FROM manager_task_card_handoffs h JOIN platform_agents a ON a.id=h.target_agent_id WHERE h.task_id=$1
 UNION ALL SELECT created_at,'confirmation',NULL,card_edition FROM manager_human_requests WHERE card_task_id=$1
 UNION ALL SELECT answered_at,'answered',NULL,card_edition FROM manager_human_requests WHERE card_task_id=$1 AND answered_at IS NOT NULL
 UNION ALL SELECT f.created_at,'file',f.name,ca.edition FROM manager_task_card_artifacts ca JOIN manager_task_artifacts f ON f.id=ca.artifact_id WHERE ca.task_id=$1
 -- The edition records the receipt but not its time. Never substitute a
 -- turn completion or notification time for user acceptance.
 UNION ALL SELECT NULL,CASE state WHEN 'review' THEN 'submitted' ELSE 'delivered' END,result,edition
 FROM manager_task_card_editions WHERE task_id=$1 AND state IN ('review','delivered')
 ) events ORDER BY at DESC,edition DESC,kind,text LIMIT 100
 ) x`, v.TaskID).Scan(&data)
	if err != nil || len(data) == 0 {
		return err
	}
	return json.Unmarshal(data, &v.Card.Timeline)
}

// Reuse the authenticated directory identities for both search and mutation.
// A caller cannot submit arbitrary external identifiers or display names.
const followerCandidates = `
 SELECT 'user' AS kind,u.id,u.name,0::bigint AS epoch FROM platform_members m
 JOIN platform_accounts u ON u.id=m.user_id AND u.mcp_workspace_id IS NULL
 WHERE m.workspace_id=$1 AND m.status='active'
 UNION ALL
 SELECT 'web_group',g.id,g.title,g.admission_epoch FROM platform_web_groups g
 JOIN platform_web_group_members gm ON gm.group_id=g.id AND gm.status='active' AND gm.user_id=$2
 WHERE g.workspace_id=$1 AND g.status='active'
 UNION ALL
 SELECT 'channel_group',c.id,b.provider||' · '||COALESCE(c.title,c.external_chat_id),0
 FROM manager_conversations c JOIN platform_channel_bindings b ON b.id=c.channel_binding_id
 WHERE c.workspace_id=$1 AND c.lifecycle='active' AND c.channel_chat_type='group'
 AND b.enabled AND b.identity_epoch=c.channel_identity_epoch AND b.external_tenant_id=c.channel_tenant_id
 AND platform_can_manage_agent(c.workspace_id,c.agent_id,$2)
 AND manager_channel_group_allowed(b.id,b.identity_epoch,c.channel_tenant_id,c.external_chat_id,'')
 UNION ALL
 SELECT 'principal',p.id,p.provider||' · '||p.external_user_id,0
 FROM manager_channel_principals p JOIN platform_channel_bindings b ON b.id=p.binding_id
 WHERE p.workspace_id=$1 AND b.enabled AND b.identity_epoch=p.identity_epoch AND b.external_tenant_id=p.external_tenant_id
 AND platform_can_manage_agent(p.workspace_id,b.agent_id,$2)`

const webCreator = `k.workspace_id=$1 AND k.card_creator_user_id=$2 AND k.id=$3 AND k.card_title IS NOT NULL
 AND EXISTS(SELECT FROM platform_members m JOIN platform_accounts u ON u.id=m.user_id AND u.mcp_workspace_id IS NULL
 WHERE m.workspace_id=k.workspace_id AND m.user_id=$2 AND m.status='active')`

func (s *Store) CardCandidates(ctx context.Context, w, actor, id, q string) ([]service.CardFollower, error) {
	if !webCardsScope(ctx, true) {
		return nil, cardConflict()
	}
	rows, err := s.DB.QueryContext(ctx, `SELECT kind,id,name FROM (`+followerCandidates+`) choices
 WHERE EXISTS(SELECT FROM manager_tasks k WHERE `+webCreator+`)
 AND NOT EXISTS(SELECT FROM manager_task_card_followers f WHERE f.task_id=$3 AND f.kind=choices.kind AND f.subject_id=choices.id)
 AND position(lower($4) in lower(name))>0 ORDER BY name,kind,id LIMIT 50`, w, actor, id, q)
	if err != nil {
		return nil, err
	}
	defer rows.Close() //nolint:errcheck // Iteration errors are returned below.
	out := []service.CardFollower{}
	for rows.Next() {
		var v service.CardFollower
		if err = rows.Scan(&v.Kind, &v.ID, &v.Name); err != nil {
			return nil, err
		}
		out = append(out, v)
	}
	return out, rows.Err()
}

func (s *Store) ChangeCardFollower(ctx context.Context, w, actor, id string, v service.CardFollowerChange) error {
	if !webCardsScope(ctx, true) {
		return cardConflict()
	}
	tx, err := s.DB.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer func() { _ = tx.Rollback() }() //nolint:errcheck // Commit owns success.
	var version int64
	if err = tx.QueryRowContext(ctx, `SELECT k.card_version FROM manager_tasks k WHERE `+webCreator+` FOR UPDATE OF k`, w, actor, id).Scan(&version); err != nil {
		return visibleError(err)
	}
	if version != v.Version {
		return cardConflict()
	}
	var res sql.Result
	if v.Remove {
		res, err = tx.ExecContext(ctx, `DELETE FROM manager_task_card_followers WHERE task_id=$1 AND kind=$2 AND subject_id=$3`, id, v.Kind, v.ID)
	} else {
		res, err = tx.ExecContext(ctx, `INSERT INTO manager_task_card_followers(workspace_id,task_id,kind,subject_id,group_epoch)
 SELECT $1,$3,kind,id,epoch FROM (`+followerCandidates+`) choices WHERE kind=$4 AND id=$5 ON CONFLICT DO NOTHING`, w, actor, id, v.Kind, v.ID)
	}
	if err != nil {
		return err
	}
	count, err := res.RowsAffected()
	if err != nil {
		return err
	}
	if count != 1 {
		return cardConflict()
	}
	if err = cardVersion(ctx, tx, cardBinding{ID: id}); err != nil {
		return err
	}
	return tx.Commit()
}
