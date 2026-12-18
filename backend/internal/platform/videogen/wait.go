package videogen

import (
	"context"
	"errors"
	"time"

	"github.com/unrealm-ai/kikoteam/backend/internal/platform/service"
)

// CLIWaitTimeout bounds the wait for the result. The worker can still finish an
// accepted job after the CLI times out.
const CLIWaitTimeout = 30 * time.Minute

func (s *Service) RunAndWait(ctx context.Context, scope Scope, args Arguments) (Result, error) {
	ctx, cancel := context.WithTimeout(ctx, CLIWaitTimeout)
	defer cancel()
	id, o, err := s.submitGeneration(ctx, scope, args, true)
	if err != nil {
		return Result{}, err
	}
	result, err := s.waitForResult(ctx, scope, o, id)
	if errors.Is(err, context.DeadlineExceeded) {
		result.Error = "video_wait_timeout"
		result.Path = ""
		return result, nil
	}
	return result, err
}

func (s *Service) waitForResult(ctx context.Context, scope Scope, o owner, id string) (Result, error) {
	ticker := time.NewTicker(2 * time.Second)
	defer ticker.Stop()
	last := Result{ID: id}
	for {
		if err := s.checkWaitAuthority(ctx, scope, o); err != nil {
			return last, err
		}
		result, finalized, err := s.result(ctx, id)
		if err != nil {
			return last, err
		}
		last = result
		if result.Status == "pending_review" || finalized && result.Status == "failed" {
			return result, nil
		}
		if finalized && result.Status == "ready" {
			return result, s.materialize(ctx, o, id)
		}
		select {
		case <-ticker.C:
		case <-ctx.Done():
			return last, ctx.Err()
		}
	}
}

// A wait may outlive its turn, but cannot start a new job or follow a new
// assignment. Admit still requires an active turn and its pinned capability.
func (s *Service) checkWaitAuthority(ctx context.Context, scope Scope, o owner) error {
	var allowed bool
	err := s.DB.QueryRowContext(ctx, `SELECT EXISTS (
 SELECT FROM manager_sessions s JOIN manager_inputs i ON i.session_id=s.id
 JOIN manager_turns t ON t.id=i.turn_id AND t.session_id=s.id AND t.input_id=i.id
 JOIN platform_agents a ON a.id=s.agent_id
 LEFT JOIN manager_conversations c ON c.id=s.conversation_id LEFT JOIN manager_task_spaces p ON p.id=s.task_space_id
 WHERE s.id=$1 AND s.engine_id=$2 AND s.assignment_id=$3 AND s.generation=$4 AND i.id=$5
 AND t.assignment_id=s.assignment_id AND t.generation=s.generation AND t.status NOT IN ('stopping','canceled')
 AND s.lifecycle='active' AND COALESCE(c.lifecycle,p.lifecycle)='active' AND s.card_released_at IS NULL
 AND s.stop_revision=$6 AND s.stop_revision=s.applied_stop_revision AND i.seq>s.stop_input_seq
 AND manager_execution_epoch_matches(i.id,a.admission_epoch) AND manager_runtime_input_actor_allowed(i.id) AND a.enabled
 AND NOT EXISTS (SELECT FROM manager_human_requests h WHERE h.id=i.human_request_id AND h.state='revised')
 )`, scope.SessionID, scope.EngineID, scope.AssignmentID, scope.Generation, scope.Input, o.stop).Scan(&allowed)
	if err != nil {
		return err
	}
	if !allowed {
		return service.Fail("capability_forbidden", 403, "当前任务无视频生成权限")
	}
	return nil
}
