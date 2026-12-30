package runtime

import (
	"context"

	"github.com/unrealm-ai/kikonow/agent-engine/internal/integration"
	"github.com/unrealm-ai/kikonow/agent-engine/internal/repository"
)

func (w *Worker) fenceHumanRequest(ctx context.Context, work repository.Work, turn repository.Turn, client harnessClient, steer *steering) (string, error) {
	id, err := w.Store.HumanRequestToFence(ctx, work, turn.ID)
	if err != nil || id == "" {
		return "", err
	}
	if err = w.finishSteering(ctx, work, turn, client, steer, false); err != nil {
		return "", err
	}
	return id, w.Store.FenceHumanRequest(ctx, work, turn.ID, id)
}

func (w *Worker) finishHumanRequest(ctx context.Context, writer *eventWriter, runner *integration.Runner, id string, problem error) (string, string, string) {
	if !w.retireCardTurn(ctx, writer, runner, id, writer.humanRequest, problem) {
		return "interrupted", "human_confirmation_unresolved", ""
	}
	return "interrupted", "awaiting_confirmation", ""
}
