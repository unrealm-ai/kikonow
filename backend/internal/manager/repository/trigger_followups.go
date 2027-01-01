package repository

import (
	"context"
	"crypto/sha256"
	"database/sql"
	"encoding/hex"
	"encoding/json"
	"errors"
	"time"

	"github.com/unrealm-ai/kikonow/backend/internal/manager/service"
)

// Every derived execution is an internal event with an immutable origin,
// source trigger version, and the same task-space. It is not a newly
// configured platform trigger and cannot grant a different employee or group.
func (s *Store) createTriggerFollowup(ctx context.Context, tx *sql.Tx, scope service.DelegationScope, key string, arg service.WorkArguments, at time.Time) (service.TriggerReceipt, error) {
	var out service.TriggerReceipt
	var cfg []byte
	var notice []byte
	var originTask string
	var epoch int64
	err := tx.QueryRowContext(ctx, `SELECT src.configuration,src.task_id,a.admission_epoch,COALESCE(ev.payload->'notification_context','{}'::jsonb)
 FROM manager_inputs i JOIN manager_sessions src ON src.id=i.session_id
 JOIN manager_tasks k ON k.id=src.task_id JOIN manager_task_spaces p ON p.id=src.task_space_id
 JOIN platform_agents a ON a.id=src.agent_id JOIN manager_triggers tr ON tr.id=src.trigger_id
 JOIN manager_trigger_events ev ON ev.id=i.trigger_event_id
 WHERE i.id=$1 AND src.workspace_id=$2 AND src.agent_id=$3 AND src.task_space_id=$4 AND tr.id=$5
 AND ev.binding_version=$6 AND ev.status='accepted' AND ev.task_id=k.id AND ev.session_id=src.id
 AND tr.enabled AND $6 BETWEEN tr.min_execution_version AND tr.version AND a.enabled AND p.lifecycle='active'
 AND src.lifecycle='active' AND src.card_released_at IS NULL
 AND manager_execution_epoch_matches(i.id,a.admission_epoch) AND manager_trigger_input_allowed(i.id)
 FOR SHARE OF a,tr,p,src`, scope.InputID, scope.WorkspaceID, scope.AgentID, scope.TaskSpaceID, scope.TriggerID, scope.TriggerVersion).
		Scan(&cfg, &originTask, &epoch, &notice)
	if errors.Is(err, sql.ErrNoRows) {
		return out, service.Fail("access_revoked", 403, "源触发任务授权已失效")
	}
	if err != nil {
		return out, err
	}
	if arg.RelatedTaskID != "" && arg.RelatedTaskID != originTask {
		return out, service.Fail("invalid_card", 400, "关联任务必须是当前来源任务")
	}
	payload, err := json.Marshal(map[string]any{"action": "create_task", "description": arg.Goal, "title": arg.Title, "source": "agent_followup", "source_input_id": scope.InputID, "requirements": arg, "notification_context": json.RawMessage(notice)})
	if err != nil {
		return out, err
	}
	hash := sha256.Sum256(payload)
	bodyHash := hex.EncodeToString(hash[:])
	requestHash := sha256.Sum256([]byte(scope.InputID + "\x00" + key))
	eventKey := "internal:followup:" + hex.EncodeToString(requestHash[:])
	eventID := service.NewID()
	err = tx.QueryRowContext(ctx, `INSERT INTO manager_trigger_events(id,trigger_id,workspace_id,agent_id,binding_version,event_id,body_hash,action,payload,occurred_at,derived_from_input_id)
 VALUES($1,$2,$3,$4,$5,$6,$7,'create_task',$8,$9,$10)
 ON CONFLICT(trigger_id,event_id) DO NOTHING RETURNING id`, eventID, scope.TriggerID, scope.WorkspaceID, scope.AgentID, scope.TriggerVersion, eventKey, bodyHash, payload, at, scope.InputID).Scan(&eventID)
	if errors.Is(err, sql.ErrNoRows) {
		var saved []byte
		err = tx.QueryRowContext(ctx, `SELECT receipt FROM manager_trigger_events WHERE trigger_id=$1 AND event_id=$2 AND body_hash=$3 AND derived_from_input_id=$4 AND status='accepted'`, scope.TriggerID, eventKey, bodyHash, scope.InputID).Scan(&saved)
		if errors.Is(err, sql.ErrNoRows) {
			return out, service.Fail("idempotency_conflict", 409, "跟进任务创建键已用于其他内容")
		}
		if err == nil {
			err = json.Unmarshal(saved, &out)
			out.Duplicate = true
		}
		return out, err
	}
	if err != nil {
		return out, err
	}
	out = service.TriggerReceipt{EventID: eventID, TaskID: service.NewID(), SessionID: service.NewID(), TaskSpaceID: scope.TaskSpaceID, Status: "accepted"}
	if _, err = tx.ExecContext(ctx, `INSERT INTO manager_tasks(id,workspace_id,task_space_id,agent_id,trigger_id,trigger_version,card_title,card_goal,related_task_id)
 VALUES($1,$2,$3,$4,$5,$6,$7,$8,$9)`, out.TaskID, scope.WorkspaceID, scope.TaskSpaceID, scope.AgentID, scope.TriggerID, scope.TriggerVersion, arg.Title, arg.Goal, originTask); err != nil {
		return out, err
	}
	// Inherit the exact notification audiences of the original execution,
	// not recipients just added to the platform trigger configuration.
	if _, err = tx.ExecContext(ctx, `WITH inherited AS (
 INSERT INTO manager_trigger_notification_targets(task_id,trigger_id,trigger_version,conversation_id,target)
 SELECT $1,trigger_id,$3,conversation_id,target FROM manager_trigger_notification_targets WHERE task_id=$2 RETURNING *
 )
 INSERT INTO manager_task_card_followers(workspace_id,task_id,kind,subject_id,group_epoch)
 SELECT $4,i.task_id,f.kind,f.subject_id,f.group_epoch FROM inherited i
 JOIN manager_task_card_followers f ON f.task_id=$2
 AND f.kind=CASE WHEN i.target->>'provider'='web' THEN 'web_group' ELSE 'channel_group' END
 AND f.subject_id=COALESCE(NULLIF(i.target->>'web_group_id','')::uuid,i.conversation_id)
 AND f.group_epoch=COALESCE((i.target->>'group_epoch')::bigint,0)
 ON CONFLICT DO NOTHING`, out.TaskID, originTask, scope.TriggerVersion, scope.WorkspaceID); err != nil {
		return out, err
	}
	if _, err = tx.ExecContext(ctx, `INSERT INTO manager_sessions(id,workspace_id,agent_id,task_id,task_space_id,trigger_id,trigger_version,mode,title,configuration)
 VALUES($1,$2,$3,$4,$5,$6,$7,'task',$8,$9)`, out.SessionID, scope.WorkspaceID, scope.AgentID, out.TaskID, scope.TaskSpaceID, scope.TriggerID, scope.TriggerVersion, arg.Title, cfg); err != nil {
		return out, err
	}
	t := &sessionTx{ctx: ctx, tx: tx, store: s, target: service.Target{Workspace: scope.WorkspaceID, TaskSpaceID: scope.TaskSpaceID, AgentID: scope.AgentID, Session: out.SessionID}}
	if err = t.refresh(); err != nil {
		return out, err
	}
	t.state.AdmissionEpoch = epoch
	if _, err = startCardEdition(ctx, tx, out.TaskID, 1, arg, true); err != nil {
		return out, err
	}
	// The current configuration may have changed since the accepted source.
	// Preserve the actual original creator, never the later trigger editor.
	if _, err = tx.ExecContext(ctx, `UPDATE manager_tasks k SET card_creator_user_id=p.card_creator_user_id,
      card_creator_principal_id=p.card_creator_principal_id FROM manager_tasks p WHERE k.id=$1 AND p.id=$2`, out.TaskID, originTask); err != nil {
		return out, err
	}
	out.InputID, err = appendTriggerInput(t, eventID, arg.Goal)
	if err != nil {
		return out, err
	}
	if err = t.SetInitialInput(out.InputID); err != nil {
		return out, err
	}
	// Update plan before publishing the accepted receipt. The source turn is
	// the real planner; no synthetic running-turn ID is manufactured.
	if len(arg.Steps) > 0 {
		var originTurn string
		if err = tx.QueryRowContext(ctx, `SELECT turn_id FROM manager_inputs WHERE id=$1`, scope.InputID).Scan(&originTurn); err != nil {
			return out, err
		}
		p := progressRecord{ReportedProgress: service.ReportedProgress{TurnID: originTurn, PlanVersion: "1", Steps: arg.InitialSteps()}}
		if err = saveCardProgress(ctx, tx, cardBinding{ID: out.TaskID, Edition: 1}, &p); err != nil {
			return out, err
		}
	}
	receipt, err := json.Marshal(out)
	if err != nil {
		return out, err
	}
	if _, err = tx.ExecContext(ctx, `UPDATE manager_trigger_events SET status='accepted',task_id=$2,session_id=$3,input_id=$4,receipt=$5 WHERE id=$1`, eventID, out.TaskID, out.SessionID, out.InputID, receipt); err != nil {
		return out, err
	}
	if err = t.Event("session.created", nil, nil, map[string]any{"session_id": out.SessionID, "task_id": out.TaskID, "trigger_id": scope.TriggerID}); err != nil {
		return out, err
	}
	return out, t.SnapshotEvent()
}

func (s *Store) DispatchFollowupSchedule(ctx context.Context, plan service.ChatScheduleDispatch, run service.ChatScheduleRun) (service.Session, error) {
	return s.retrySessionResult(ctx, func() (service.Session, error) {
		tx, err := s.DB.BeginTx(ctx, nil)
		if err != nil {
			return service.Session{}, err
		}
		defer func() { _ = tx.Rollback() }() //nolint:errcheck // Explicit commit.
		var pinned string
		err = tx.QueryRowContext(ctx, `SELECT id FROM manager_chat_schedules WHERE id=$1 AND version=$2 AND next_due=$3 AND status='active' AND next_due<=clock_timestamp()
 AND workspace_id=$4 AND task_space_id=$5 AND owner_trigger_id=$6 AND owner_trigger_version=$7 AND authorization_input_id=$8 FOR UPDATE`,
			run.ID, run.Tick.Version, run.Tick.ExpectedDue, plan.Scope.WorkspaceID, plan.Scope.TaskSpaceID, plan.Scope.TriggerID, plan.Scope.TriggerVersion, plan.Scope.InputID).Scan(&pinned)
		if errors.Is(err, sql.ErrNoRows) {
			return service.Session{}, service.Fail("chat_schedule_stale", 409, "定时计划已变更")
		}
		if err != nil {
			return service.Session{}, err
		}
		title := "任务空间定时跟进"
		if plan.Title != nil {
			title = *plan.Title
		}
		receipt, err := s.createTriggerFollowup(ctx, tx, plan.Scope, run.ID+":"+run.Tick.ExpectedDue.UTC().Format(time.RFC3339Nano), service.WorkArguments{Title: title, Goal: plan.Instruction}, run.Tick.ExpectedDue)
		if err != nil {
			return service.Session{}, err
		}
		if _, err = finishChatSchedule(ctx, tx, run, "accepted", "", &receipt.TaskID); err != nil {
			return service.Session{}, err
		}
		v := service.Session{ID: receipt.SessionID, TaskID: &receipt.TaskID, InitialInputID: &receipt.InputID}
		return v, tx.Commit()
	})
}
