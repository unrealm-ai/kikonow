package app

import (
	"context"
	"errors"
	"log/slog"
	"time"

	managerrepo "github.com/unrealm-ai/kikoteam/backend/internal/manager/repository"
	"github.com/unrealm-ai/kikoteam/backend/internal/platform/imagegen"
	mprepo "github.com/unrealm-ai/kikoteam/backend/internal/platform/modelproxy/repository"
	"github.com/unrealm-ai/kikoteam/backend/internal/platform/videogen"
)

// A Hub tick or local fallback wakes one bounded reconciliation batch; requests never wait for media I/O.
func startVideoWorker(parent context.Context, wake <-chan struct{}, videos *videogen.Service, log *slog.Logger) func() {
	ctx, cancel := context.WithCancel(parent)
	done := make(chan struct{})
	go func() {
		defer close(done)
		fallback := time.NewTicker(30 * time.Second)
		defer fallback.Stop()
		for {
			select {
			case <-ctx.Done():
				return
			case <-wake:
			case <-fallback.C:
			}
			batch, stop := context.WithTimeout(ctx, 110*time.Second)
			err := videos.Reconcile(batch)
			stop()
			if err != nil && ctx.Err() == nil {
				log.Warn("Video reconciliation deferred", "event", "video.reconcile_failed", "error_code", "video_reconcile_failed")
			}
		}
	}()
	return func() { cancel(); <-done }
}

// Local periodic reconciliation ensures task reports, model proxy calls, and image jobs
// still settle even when event-hub is absent or temporarily disconnected.
func startBackendReconcilers(parent context.Context, managerStore *managerrepo.Store, proxyStore mprepo.Store, images *imagegen.Service, log *slog.Logger) func() {
	ctx, cancel := context.WithCancel(parent)
	done := make(chan struct{})
	go func() {
		defer close(done)
		runRuntimeLane(ctx, nil, 30*time.Second, "backend.reconcile_failed", func(work context.Context) error {
			var combined error
			if managerStore != nil {
				step, stop := context.WithTimeout(work, 10*time.Second)
				_, err := managerStore.ReconcileTaskReports(step, 100)
				stop()
				combined = errors.Join(combined, err)
			}
			if proxyStore.DB != nil {
				step, stop := context.WithTimeout(work, 10*time.Second)
				err := proxyStore.Reconcile(step)
				stop()
				combined = errors.Join(combined, err)
			}
			if images != nil {
				step, stop := context.WithTimeout(work, 15*time.Second)
				err := images.Reconcile(step)
				stop()
				combined = errors.Join(combined, err)
			}
			return combined
		}, log)
	}()
	return func() { cancel(); <-done }
}
