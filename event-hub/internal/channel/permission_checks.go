package channel

import (
	"context"
	"log/slog"
	"net/http"
	"time"

	"github.com/unrealm-ai/kikonow/event-hub/internal/election"
)

type FeishuPermissionWorker struct {
	Backend *Backend
	Logger  *slog.Logger
}

func (*FeishuPermissionWorker) Recover(context.Context, *election.Session) error { return nil }
func (w *FeishuPermissionWorker) Run(ctx context.Context, _ *election.Session) error {
	// A diagnostic can query multiple Feishu endpoints in a single Backend call.
	backend := *w.Backend
	client := *backend.HTTP
	client.Timeout = 74 * time.Second
	backend.HTTP = &client
	return runPermissionChecks(ctx, 5*time.Second, backend.checkFeishuPermissions, w.Logger, "feishu.permission_health_retry")
}

func (b *Backend) checkFeishuPermissions(ctx context.Context) error {
	for i := 0; i < 8 && ctx.Err() == nil; i++ {
		var result struct {
			Checked bool `json:"checked"`
		}
		err := b.request(ctx, http.MethodPost, "/api/internal/v1/feishu-permission-checks/run-next", struct{}{}, &result)
		if err != nil || !result.Checked {
			return err
		}
	}
	return ctx.Err()
}

func runPermissionChecks(ctx context.Context, interval time.Duration, poll func(context.Context) error, logger *slog.Logger, event string) error {
	ticker := time.NewTicker(interval)
	defer ticker.Stop()
	for ctx.Err() == nil {
		if err := poll(ctx); err != nil && ctx.Err() == nil && logger != nil {
			logger.WarnContext(ctx, "Channel permission check pending", "event", event)
		}
		select {
		case <-ctx.Done():
			return nil
		case <-ticker.C:
		}
	}
	return nil
}
