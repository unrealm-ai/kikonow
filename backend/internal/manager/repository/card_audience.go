package repository

import (
	"context"
	"database/sql"
	"encoding/json"
)

// Called only by the transaction that creates the card, after trigger targets
// have been snapshotted. An edit, replay or new edition must not restore a removal.
func initializeCardAudience(ctx context.Context, tx *sql.Tx, id string) error {
	_, err := tx.ExecContext(ctx, `WITH owner AS (
 SELECT k.id,COALESCE(t.created_by,i.submitted_by) AS person,i.channel_principal_id AS principal
 FROM manager_tasks k LEFT JOIN manager_inputs i ON i.id=k.source_chat_input_id AND i.session_id=k.source_chat_session_id
 AND i.workspace_id=k.workspace_id AND i.source_kind='user'
 LEFT JOIN manager_triggers t ON t.id=k.trigger_id AND t.workspace_id=k.workspace_id AND t.version=k.trigger_version
 WHERE k.id=$1
 ), card AS (
 UPDATE manager_tasks k SET card_creator_user_id=o.person,card_creator_principal_id=o.principal
 FROM owner o WHERE k.id=o.id RETURNING k.*
 )
 INSERT INTO manager_task_card_followers(workspace_id,task_id,kind,subject_id,group_epoch)
 SELECT k.workspace_id,k.id,CASE WHEN c.web_group_id IS NOT NULL THEN 'web_group'
 WHEN c.channel_chat_type='group' THEN 'channel_group'
 WHEN k.card_creator_user_id IS NOT NULL THEN 'user' ELSE 'principal' END,
 CASE WHEN c.web_group_id IS NOT NULL THEN c.web_group_id WHEN c.channel_chat_type='group' THEN c.id
 ELSE COALESCE(k.card_creator_user_id,k.card_creator_principal_id) END,COALESCE(c.web_group_epoch,0)
 FROM card k JOIN manager_conversations c ON c.id=k.conversation_id AND c.workspace_id=k.workspace_id
 WHERE NOT c.workspace_mcp AND (k.card_creator_user_id IS NOT NULL OR k.card_creator_principal_id IS NOT NULL)
 ON CONFLICT DO NOTHING`, id)
	return err
}

const legacyCard = `(k.card_creator_user_id IS NULL AND k.card_creator_principal_id IS NULL)`
const cardSpeaker = `(k.card_creator_user_id=i.submitted_by OR k.card_creator_principal_id=i.channel_principal_id)`
const chatCreator = `(` + cardSpeaker + ` OR (` + legacyCard + ` AND k.source_chat_session_id=i.session_id AND ` + channelCardOwner + `))`
const privateChat = `(aud.web_group_id IS NULL AND aud.channel_chat_type IS DISTINCT FROM 'group')`
const cardReader = ` JOIN manager_inputs i ON i.id=$3 AND i.workspace_id=k.workspace_id
 JOIN manager_sessions chat ON chat.id=i.session_id AND chat.mode='chat'
 JOIN manager_conversations aud ON aud.id=chat.conversation_id `

// lockWorkSource has already verified the admitted speaker. Group messages
// never inherit a speaker's private read grant.
const chatCanRead = `(i.source_kind='user' OR manager_followup_chat_source(i.id) IS NOT NULL) AND k.card_title IS NOT NULL AND
 (CASE WHEN ` + legacyCard + ` OR aud.workspace_mcp THEN k.source_chat_session_id=i.session_id AND ` + channelCardOwner + `
 WHEN ` + privateChat + ` THEN ` + cardSpeaker + ` OR EXISTS(SELECT FROM manager_task_card_followers f WHERE f.task_id=k.id
 AND ((f.kind='user' AND f.subject_id=i.submitted_by) OR (f.kind='principal' AND f.subject_id=i.channel_principal_id)))
 ELSE manager_card_group_follows(k.id,aud) END)`
const chatFullCard = `(` + legacyCard + ` OR (` + privateChat + ` AND ` + cardSpeaker + `))`
const chatTitle = `CASE WHEN k.trigger_id IS NOT NULL AND NOT COALESCE(` + chatFullCard + `,false) THEN '触发任务' ELSE k.card_title END`

// Use the actual reply confirmed for this group. Different Web employees
// share a group, but their conversations have different IDs.
const chatDelivery = ` LEFT JOIN LATERAL (
 SELECT n.text,n.confirmed_at,n.result_status FROM manager_trigger_notifications n
 JOIN manager_conversations dest ON dest.id=n.conversation_id
 WHERE n.task_id=k.id AND k.trigger_id IS NOT NULL AND n.status='sent' AND n.confirmed_at IS NOT NULL
 AND (dest.id=aud.id OR (dest.web_group_id=aud.web_group_id AND dest.web_group_epoch=aud.web_group_epoch))
 ORDER BY n.confirmed_at DESC,n.id DESC LIMIT 1
 ) sent ON true `
const chatSharedResult = `CASE WHEN ` + chatFullCard + ` THEN ed.result
 WHEN k.trigger_id IS NOT NULL THEN COALESCE(sent.text,'')
 WHEN ed.state='delivered' THEN ed.result ELSE '' END`

func getChatCard(ctx context.Context, tx *sql.Tx, src workSource, id string) (any, error) {
	var full, origin bool
	var planning string
	var data json.RawMessage
	err := tx.QueryRowContext(ctx, `SELECT COALESCE(`+chatFullCard+`,false), k.planning_state, COALESCE(k.source_chat_session_id=i.session_id,false),
 jsonb_build_object('task_id',k.id,'planning_state',k.planning_state,'planning_version',k.planning_version::text,'title',`+chatTitle+`,'edition',ed.edition,'business_state',`+cardBusinessState+`,
 'handler',a.name,'published_at',sent.confirmed_at,'result_status',sent.result_status,'result',`+chatSharedResult+`,'can_manage',COALESCE(`+chatCreator+`,false))
 || CASE WHEN k.project_id IS NOT NULL THEN jsonb_build_object('project_id',k.project_id,'project_name',COALESCE((SELECT pj.name FROM platform_projects pj WHERE pj.workspace_id=k.workspace_id AND pj.id=k.project_id),'')) ELSE '{}'::jsonb END
 `+cardFactsFrom+cardReader+chatDelivery+` WHERE k.id=$1 AND i.session_id=$2 AND `+chatCanRead, id, src.session, src.input).Scan(&full, &planning, &origin, &data)
	if err == sql.ErrNoRows {
		return nil, cardConflict()
	}
	if err != nil {
		return nil, err
	}
	if !full {
		return data, nil
	}
	if planning != "started" {
		plan, err := readPlannedTask(ctx, tx, id)
		plan.BusinessState = planning
		if !origin {
			plan.AvailableActions["start"] = false
		}
		return plan, err
	}
	return cardReceipt(ctx, tx, id, true)
}

const cardBusinessState = `CASE
 WHEN k.planning_state='canceled' THEN 'canceled'
 WHEN ed.state='stopped' THEN CASE WHEN ` + settledCard + ` THEN 'canceled' ELSE 'stopping' END
 WHEN ed.state='delivered' THEN 'completed' WHEN ed.state='review' THEN 'review'
 WHEN hb.reason IS NOT NULL OR EXISTS(SELECT FROM manager_task_card_handoffs h WHERE h.task_id=k.id AND h.edition=ed.edition AND h.state='blocked')
 OR (s.mode='task' AND (` + publicBlockReason + ` IS NOT NULL OR s.background_process_count IS NULL))
 OR EXISTS(SELECT FROM manager_human_requests r WHERE r.card_task_id=k.id AND r.card_edition=ed.edition AND r.card_gate_released_at IS NULL AND r.state='blocked') THEN 'blocked'
 WHEN EXISTS(SELECT FROM manager_human_requests r WHERE r.card_task_id=k.id AND r.card_edition=ed.edition AND r.card_gate_released_at IS NULL AND r.state='pending') THEN 'confirmation'
 WHEN k.planning_state='planned' THEN 'planned' ELSE 'working' END`

var cardFactsFrom = taskOwner + ` JOIN manager_task_card_editions ed ON (ed.task_id,ed.edition)=(k.id,k.card_edition) ` + taskHandoffBlock("s", "k", "ed")
