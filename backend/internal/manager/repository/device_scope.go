//go:build device_demo

package repository

import (
	"context"

	"github.com/unrealm-ai/kikonow/backend/internal/manager/device"
	"github.com/unrealm-ai/kikonow/backend/internal/manager/service"
)

// DeviceScope always checks the live root of a fixed Web direct chat. Admission
// snapshots can outlive a permission change, so also check current Web access.
// Release row locks at the end of the query, before any device I/O.
func (s *Store) DeviceScope(ctx context.Context, id service.DelegationIdentity) (device.Scope, error) {
	scope := device.Scope{SessionID: id.SessionID, AssignmentID: id.AssignmentID, Generation: id.Generation, InputID: id.InputID}
	err := s.DB.QueryRowContext(ctx, `SELECT s.workspace_id,c.web_user_id,s.agent_id,c.id,t.id,i.created_at`+delegationFrom+
		` AND `+delegationTurnOwnership+`
 AND i.id=$5 AND i.workspace_id=s.workspace_id AND c.workspace_id=s.workspace_id AND c.agent_id=s.agent_id
 AND s.stop_revision=s.applied_stop_revision AND i.seq>s.stop_input_seq AND manager_turn_accepts_tool_calls(t.id)
 AND s.task_id IS NULL AND s.task_space_id IS NULL AND s.trigger_id IS NULL
 AND c.web_user_id=i.submitted_by AND NOT c.workspace_mcp AND c.channel_binding_id IS NULL AND c.web_group_id IS NULL
 AND i.workspace_mcp_version IS NULL AND i.channel_principal_id IS NULL AND i.source_kind='user' AND i.trigger_agent_loop
 AND i.confirmation_request_id IS NULL AND i.human_request_id IS NULL AND i.focus_task_id IS NULL
 AND i.delegated_from_input_id IS NULL AND i.work_assignment_id IS NULL AND i.card_handoff_id IS NULL AND i.trigger_event_id IS NULL
 AND EXISTS(SELECT FROM platform_accounts ac WHERE ac.id=i.submitted_by AND ac.mcp_workspace_id IS NULL)
 AND platform_agent_web_allowed(s.workspace_id,s.agent_id,i.submitted_by)
 FOR SHARE OF s,t`, id.SessionID, id.EngineID, id.AssignmentID, id.Generation, id.InputID).
		Scan(&scope.WorkspaceID, &scope.OwnerID, &scope.AgentID, &scope.ConversationID, &scope.TurnID, &scope.InputCreatedAt)
	if err != nil {
		return device.Scope{}, visibleError(err)
	}
	return scope, nil
}
