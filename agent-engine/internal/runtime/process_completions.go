package runtime

import (
	"context"
	"log/slog"
	"time"

	"github.com/unrealm-ai/kikoteam/agent-engine/internal/integration"
	"github.com/unrealm-ai/kikoteam/agent-engine/internal/repository"
)

const (
	processCompletionBatchSize     = 16
	processCompletionBaseBackoff   = 2 * time.Second
	processCompletionMaxBackoff    = 30 * time.Second
	processCompletionReportTimeout = 3 * time.Second
	processCompletionAckTimeout    = 2 * time.Second
)

type processCompletionRelay struct {
	backend  *integration.Backend
	log      *slog.Logger
	retryAt  time.Time
	failures int
}

func (r *processCompletionRelay) backoffActive() bool {
	return !r.retryAt.IsZero() && time.Now().Before(r.retryAt)
}

// flush reports only the Runner's durable terminal evidence; a Manager receipt
// must commit before the corresponding Runner entry is removed.
func (r *processCompletionRelay) flush(ctx context.Context, work repository.Work, runner *integration.Runner, completions []integration.ProcessCompletion) bool {
	if len(completions) == 0 {
		r.retryAt = time.Time{}
		r.failures = 0
		return true
	}
	if time.Now().Before(r.retryAt) {
		return false
	}
	reportCtx, reportCancel := context.WithTimeout(ctx, processCompletionReportTimeout)
	acked, err := r.backend.ReportProcessCompletions(reportCtx, work, completions)
	reportCancel()
	if err == nil && len(acked) != 0 {
		ackCtx, ackCancel := context.WithTimeout(ctx, processCompletionAckTimeout)
		err = runner.AckProcessCompletions(ackCtx, work.SessionID, acked)
		ackCancel()
	}
	if err != nil {
		r.log.Warn("Process completion delivery pending", "event", "process.completion_pending", "session_id", work.SessionID)
	}
	if err != nil || len(acked) != len(completions) {
		// For example, the authorized task may still be awaiting a human
		// decision. Ordinary Inputs and stop remain independent of delivery.
		delay := processCompletionBaseBackoff << min(r.failures, 4)
		if delay > processCompletionMaxBackoff {
			delay = processCompletionMaxBackoff
		}
		r.failures++
		r.retryAt = time.Now().Add(delay)
		return false
	}
	r.retryAt = time.Time{}
	r.failures = 0
	// A full batch may have more trailing receipts. Recheck before idle release.
	return len(completions) < processCompletionBatchSize
}
