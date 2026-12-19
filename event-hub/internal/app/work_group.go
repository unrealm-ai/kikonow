package app

import (
	"context"
	"errors"
	"log/slog"
	"time"

	"github.com/unrealm-ai/kikoteam/event-hub/internal/election"
)

// WorkGroup shares one elected term; all children stop before releasing it.
type WorkGroup []Work

func (g WorkGroup) Recover(ctx context.Context, s *election.Session) error {
	for _, w := range g {
		if err := w.Recover(ctx, s); err != nil {
			return err
		}
	}
	return nil
}
func (g WorkGroup) Run(ctx context.Context, s *election.Session) error {
	ctx, cancel := context.WithCancel(ctx)
	defer cancel()
	done := make(chan error, len(g))
	for _, w := range g {
		go func() { done <- w.Run(ctx, s) }()
	}
	var result error
	for range g {
		err := <-done
		if ctx.Err() == nil && err == nil {
			err = errors.New("elected worker exited unexpectedly")
		}
		result = errors.Join(result, err)
		cancel()
	}
	return result
}

type supervisedWork struct {
	name   string
	work   Work
	logger *slog.Logger
}

// Supervise isolates a non-core background worker so an unexpected exit restarts
// only that worker with bounded backoff instead of cancelling the whole Hub.
func Supervise(name string, w Work, logger *slog.Logger) Work {
	return supervisedWork{name: name, work: w, logger: logger}
}

func (s supervisedWork) Recover(ctx context.Context, sess *election.Session) error {
	return s.work.Recover(ctx, sess)
}

func (s supervisedWork) Run(ctx context.Context, sess *election.Session) error {
	const (
		minBackoff = time.Second
		maxBackoff = 30 * time.Second
	)
	delay := minBackoff
	for ctx.Err() == nil {
		started := time.Now()
		err := s.work.Run(ctx, sess)
		if ctx.Err() != nil {
			return nil
		}
		if time.Since(started) >= maxBackoff {
			delay = minBackoff
		}
		if s.logger != nil {
			attrs := []any{"event", "worker.restarting", "worker", s.name, "retry_ms", delay.Milliseconds()}
			if err != nil {
				attrs = append(attrs, ErrorAttrs(err)...)
			}
			s.logger.WarnContext(ctx, "Background worker exited; restarting locally", attrs...)
		}
		timer := time.NewTimer(delay)
		select {
		case <-ctx.Done():
			timer.Stop()
			return nil
		case <-timer.C:
		}
		delay = min(delay*2, maxBackoff)
	}
	return nil
}
