package app

import (
	"context"
	"log/slog"
	"time"

	"github.com/unrealm-ai/kikonow/backend/internal/manager/repository"
)

func startProactiveWatchdogWorker(ctx context.Context, store *repository.Store, log *slog.Logger) func() {
	child, cancel := context.WithCancel(ctx)
	done := make(chan struct{})
	go func() {
		defer close(done)
		ticker := time.NewTicker(15 * time.Second)
		defer ticker.Stop()
		for {
			select {
			case <-child.Done():
				return
			case <-ticker.C:
				work, stop := context.WithTimeout(child, 10*time.Second)
				summary, err := store.RunProactiveWatchdogPass(work)
				stop()
				if err != nil && child.Err() == nil && log != nil {
					log.Warn("Proactive watchdog pass partial error", "event", "watchdog.pass_retry")
				} else if log != nil && (summary.TimedOutSteps+summary.RemindedConfirmations+summary.TimedOutConfirmations+summary.DueTasks) > 0 {
					log.Info("Proactive watchdog dispatched wakeups", "event", "watchdog.wakeups",
						"timed_out_steps", summary.TimedOutSteps,
						"reminded_confirmations", summary.RemindedConfirmations,
						"timed_out_confirmations", summary.TimedOutConfirmations,
						"due_tasks", summary.DueTasks)
				}
			}
		}
	}()
	return func() { cancel(); <-done }
}
