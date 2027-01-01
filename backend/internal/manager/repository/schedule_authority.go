package repository

import (
	"context"
	"database/sql"
	"errors"

	"github.com/unrealm-ai/kikonow/backend/internal/manager/service"
)

// The signed input is the current turn (or the already pinned committed
// steer). Authority for deferred work is the original user input or trusted
// trigger, never a synthetic speaker in the back-end task.
var scheduleAuthoritySQL = `SELECT s.workspace_id,s.agent_id,
 COALESCE(origin.session_id::text,trsrc.id::text,''),COALESCE(origin.id::text,ev.input_id::text,''),
 COALESCE(origin.submitted_by::text,origin.channel_principal_id::text,''),
 COALESCE(c.id::text,''),origin.channel_principal_id,COALESCE(origin.channel_generation,0),
 COALESCE(c.web_group_id IS NOT NULL,false),
 COALESCE(trsrc.task_space_id::text,''),COALESCE(tr.id::text,''),COALESCE(ev.binding_version,0),
 COALESCE(i.source_kind='task_report',false),` + pinnedDelegatingInput("$5") + `
 FROM manager_sessions s JOIN platform_agents a ON a.id=s.agent_id
 JOIN manager_turns t ON t.id=s.active_turn_id JOIN manager_inputs i ON i.id=t.input_id
 JOIN manager_inputs pinned ON pinned.id=$5 AND pinned.session_id=s.id
 LEFT JOIN manager_inputs origin ON origin.id=manager_followup_chat_source(pinned.id)
 LEFT JOIN manager_sessions chat ON chat.id=origin.session_id
 LEFT JOIN manager_conversations c ON c.id=chat.conversation_id
 LEFT JOIN manager_task_reports report ON report.id=i.report_id AND report.target_input_id=i.id
 LEFT JOIN manager_inputs report_input ON report_input.id=report.source_input_id AND report.status='admitted'
 LEFT JOIN manager_sessions trsrc ON trsrc.id=CASE WHEN s.trigger_id IS NOT NULL THEN s.id WHEN i.notification_id IS NOT NULL THEN report_input.session_id END
  AND trsrc.workspace_id=s.workspace_id AND trsrc.agent_id=s.agent_id AND trsrc.task_space_id IS NOT NULL
 LEFT JOIN manager_task_spaces space ON space.id=trsrc.task_space_id AND space.lifecycle='active'
 LEFT JOIN manager_triggers tr ON tr.id=trsrc.trigger_id AND tr.workspace_id=s.workspace_id AND tr.agent_id=s.agent_id AND tr.enabled
 LEFT JOIN manager_trigger_events ev ON ev.id=CASE WHEN trsrc.id=s.id THEN pinned.trigger_event_id ELSE report_input.trigger_event_id END
  AND ev.trigger_id=tr.id AND ev.workspace_id=s.workspace_id AND ev.agent_id=s.agent_id
  AND ev.task_id=trsrc.task_id AND ev.session_id=trsrc.id AND ev.status='accepted'
  AND ev.binding_version BETWEEN tr.min_execution_version AND tr.version
 WHERE s.id=$1 AND s.engine_id=$2 AND s.assignment_id=$3 AND s.generation=$4
 AND s.lifecycle='active' AND s.card_released_at IS NULL AND s.stop_revision=s.applied_stop_revision AND a.enabled
 AND ` + delegationTurnOwnership + ` AND manager_runtime_input_actor_allowed(pinned.id)
 AND manager_execution_epoch_matches(pinned.id,a.admission_epoch)
 AND NOT EXISTS(SELECT FROM manager_human_chat_inputs h WHERE h.input_id=pinned.id)
 AND (origin.id IS NOT NULL OR (space.id IS NOT NULL AND tr.id IS NOT NULL AND ev.id IS NOT NULL
  AND pinned.submitted_by IS NULL AND pinned.channel_principal_id IS NULL))`

type scheduleAuthorityQueryer interface {
	QueryRowContext(context.Context, string, ...any) *sql.Row
}

func readScheduleAuthority(ctx context.Context, db scheduleAuthorityQueryer, live service.DelegationIdentity, lock bool) (service.DelegationScope, error) {
	scope := service.DelegationScope{Identity: live, InputID: live.InputID, FollowupSchedule: true}
	var owner, authority string
	var principal *string
	var generation int64
	var webGroup, pinned bool
	query := scheduleAuthoritySQL
	if lock {
		query += " FOR SHARE OF a,s,t,i,pinned"
	}
	err := db.QueryRowContext(ctx, query, live.SessionID, live.EngineID, live.AssignmentID, live.Generation, live.InputID).
		Scan(&scope.WorkspaceID, &scope.AgentID, &owner, &authority, &scope.ActorID, &scope.ConversationID, &principal, &generation, &webGroup, &scope.TaskSpaceID, &scope.TriggerID, &scope.TriggerVersion, &scope.ReportOnly, &pinned)
	if errors.Is(err, sql.ErrNoRows) {
		return scope, service.Fail("access_revoked", 403, "当前定时操作的来源授权不可用")
	}
	if err != nil {
		return scope, err
	}
	if !pinned {
		return scope, delegationInputChanged()
	}
	if owner != "" {
		scope.Identity.SessionID = owner
		scope.InputID = authority
		if scope.ActorID != "" {
			scope.TaskSpaceID, scope.TriggerID, scope.TriggerVersion = "", "", 0
		}
	}
	if principal != nil {
		scope.Channel = &service.ChannelActor{ID: *principal, Generation: generation}
	}
	if webGroup {
		scope.WebGroup = &service.WebGroupExecution{ConversationID: scope.ConversationID}
	}
	return scope, nil
}

func (s *Store) ScheduleDelegationSource(ctx context.Context, id service.DelegationIdentity) (service.DelegationScope, error) {
	// Ordinary chat retains the existing committed-steer resolution and
	// exact input pin. Special turns and task mode use the same signed root
	// with a verified underlying authority instead.
	scope, err := s.ConversationDelegationSource(ctx, id)
	if err == nil && !scope.ReportOnly {
		// Only a real user input can use the legacy chat path.
		var ordinary bool
		if err = s.DB.QueryRowContext(ctx, `SELECT manager_ordinary_chat_source($1)`, scope.InputID).Scan(&ordinary); err != nil {
			return scope, err
		}
		if ordinary {
			return scope, nil
		}
		id = scope.Identity
	} else {
		if managerErr, ok := errors.AsType[*service.Error](err); ok && managerErr.Code == "delegation_input_changed" {
			return scope, err
		}
	}
	authorized, e := readScheduleAuthority(ctx, s.DB, id, false)
	if e != nil {
		return authorized, e
	}
	// Preserve the signed live identity for transaction-time revalidation;
	// the canonical owner is resolved again when the plan is accessed.
	authorized.Identity = id
	authorized.InputID = id.InputID
	return authorized, nil
}
