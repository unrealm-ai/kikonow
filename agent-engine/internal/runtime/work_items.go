package runtime

import (
	"context"
	"errors"
	"time"

	"github.com/unrealm-ai/kikonow/agent-engine/internal/harness"
	"github.com/unrealm-ai/kikonow/agent-engine/internal/integration"
	"github.com/unrealm-ai/kikonow/agent-engine/internal/repository"
)

func (w *Worker) fenceWorkBoundary(ctx context.Context, work repository.Work, turn repository.Turn, client harnessClient, steer *steering) (string, error) {
	id, err := w.Store.WorkBoundaryToFence(ctx, work, turn.ID)
	if err != nil || id == "" {
		return "", err
	}
	if err = w.finishSteering(ctx, work, turn, client, steer, false); err != nil {
		return "", err
	}
	return id, w.Store.FenceWorkBoundary(ctx, work, turn.ID, id)
}

func (w *Worker) finishWorkBoundary(ctx context.Context, writer *eventWriter, runner *integration.Runner, id string, problem error) (string, string, string) {
	if !w.retireCardTurn(ctx, writer, runner, id, writer.workBoundary, problem) {
		return "interrupted", "work_boundary_unresolved", ""
	}
	return "interrupted", "awaiting_work_commit", ""
}

// A successful close only fences new work from the old Turn. The owning
// worker reconciles the durable card intent after recording that Turn's end.
func (w *Worker) retireCardTurn(ctx context.Context, writer *eventWriter, runner *integration.Runner, id, receipt string, problem error) bool {
	writer.flush("interrupted")
	writer.finish()
	if problem != nil || writer.err != nil || id == "" || id != receipt {
		return false
	}
	if runner == nil {
		return true
	}
	finish, cancel := context.WithTimeout(context.WithoutCancel(ctx), 10*time.Second)
	defer cancel()
	if err := runner.CloseWindow(finish, writer.work.SessionID, writer.turn.ID); err != nil {
		w.Log.WarnContext(ctx, "Card turn window close unresolved", "turn_id", writer.turn.ID, "error", err)
		return false
	}
	return true
}

const (
	humanBoundaryKind = "human"
	workBoundaryKind  = "work"
)

type executionBoundary struct{ id, name string }

func (b executionBoundary) kind(writer *eventWriter, stopped bool) string {
	if stopped {
		return ""
	}
	if b.name == workBoundaryKind || writer.workBoundary != "" || writer.workUnresolved {
		return workBoundaryKind
	}
	if b.name == humanBoundaryKind || writer.humanRequest != "" || writer.humanUnresolved {
		return humanBoundaryKind
	}
	return ""
}

func nativeTerminalTool(mode string, update harness.Event) bool {
	name := update.Tool.Name
	return harness.ClosesTurn(mode, name)
}

func boundaryError(promptErr, confirmationErr error) error {
	if errors.Is(promptErr, harness.ErrTerminalToolBatch) {
		promptErr = nil
	}
	return errors.Join(promptErr, confirmationErr)
}

func (w *Worker) fenceBoundary(ctx context.Context, work repository.Work, turn repository.Turn, client harnessClient, steer *steering, humanEnabled, workEnabled bool) (executionBoundary, error) {
	if humanEnabled {
		id, err := w.fenceHumanRequest(ctx, work, turn, client, steer)
		if id != "" || err != nil {
			return executionBoundary{id: id, name: humanBoundaryKind}, err
		}
	}
	if workEnabled {
		id, err := w.fenceWorkBoundary(ctx, work, turn, client, steer)
		if id != "" || err != nil {
			return executionBoundary{id: id, name: workBoundaryKind}, err
		}
	}
	return executionBoundary{}, nil
}
