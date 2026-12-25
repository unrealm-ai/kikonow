package app

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"io/fs"
	"log/slog"
	"math/rand/v2"
	"net"
	"net/http"
	"time"

	"github.com/unrealm-ai/kikonow/event-hub/database/postgres"
	"github.com/unrealm-ai/kikonow/event-hub/internal/election"
)

// Work is the future channel/scheduler integration boundary. Recover must finish
// before Run starts. Run must close its external connections and join its goroutines
// before returning after cancellation. It must not retain Session's raw SQL connection.
type Work interface {
	Recover(context.Context, *election.Session) error
	Run(context.Context, *election.Session) error
}

var ErrShutdownTimeout = errors.New("shutdown timed out; process must terminate")

// WorkFactory constructs a fresh set of channels and workers for each term.
// No old connection, polling state or delivery attempt is reused on reconnect.
type WorkFactory func(*slog.Logger) (Work, error)

// Run keeps the probe listener available and starts a new election only after
// a classified transient loss and verified cleanup of the old term.
//
//nolint:contextcheck // The elected term and bounded shutdown outlive caller cancellation to drain before unlocking.
func Run(ctx context.Context, cfg Config, files fs.FS, factory WorkFactory, logger *slog.Logger) (retErr error) {
	if err := cfg.Validate(); err != nil {
		return err
	}
	if logger == nil {
		logger = slog.Default()
	}
	if files == nil {
		return errors.New("migration filesystem is required")
	}
	if _, err := postgres.ValidateFiles(files); err != nil {
		return err
	}
	if factory == nil {
		return errors.New("work factory is required")
	}
	runCtx, cancel := context.WithCancelCause(ctx)
	defer cancel(nil)
	health := &Health{}
	work, err := factory(logger.With("term_generation", 1))
	if err != nil {
		return fmt.Errorf("configure work: %w", err)
	}
	set := func(phase string, pid int, termLogger *slog.Logger) {
		if health.set(phase, pid, work != nil) {
			termLogger.Info("lifecycle changed", "event", "lifecycle.changed", "phase", phase, "session_pid", pid)
		}
	}
	set("starting", 0, logger.With("term_generation", 1))
	listener, err := net.Listen("tcp", cfg.HealthAddr) //nolint:noctx // Process-owned probe listener; server.Shutdown below bounds its lifetime.
	if err != nil {
		return fmt.Errorf("listen for health checks: %w", err)
	}
	server := &http.Server{Handler: health.Handler(logger), ReadHeaderTimeout: 5 * time.Second, WriteTimeout: 5 * time.Second, IdleTimeout: 30 * time.Second}
	serverDone := make(chan struct{})
	var shutdownDeadline time.Time
	var generation uint64 = 1
	go func() {
		defer close(serverDone)
		if err := server.Serve(listener); err != nil && !errors.Is(err, http.ErrServerClosed) {
			cancel(fmt.Errorf("health server stopped: %w", err))
		}
	}()
	defer func() {
		if retErr != nil {
			set("failed", 0, logger.With("term_generation", generation))
		} else {
			set("stopped", 0, logger.With("term_generation", generation))
		}
		if shutdownDeadline.IsZero() {
			shutdownDeadline = time.Now().Add(cfg.ShutdownTimeout)
		}
		shutdown, stopShutdown := context.WithDeadline(context.Background(), shutdownDeadline)
		defer stopShutdown()
		if err := server.Shutdown(shutdown); err != nil {
			retErr = errors.Join(retErr, err, server.Close())
		}
		<-serverDone
	}()
	backoff := min(cfg.Election.RetryInterval, 30*time.Second)
	for {
		termLogger := logger.With("term_generation", generation)
		started := time.Now()
		result := runTerm(ctx, runCtx, cfg, files, work, func(phase string, pid int) { set(phase, pid, termLogger) }, termLogger)
		shutdownDeadline = result.shutdownDeadline
		if !result.retryable || runCtx.Err() != nil {
			return result.err
		}
		if time.Since(started) >= 30*time.Second {
			backoff = min(cfg.Election.RetryInterval, 30*time.Second)
		}
		delay := backoff + time.Duration(rand.Float64()*0.2*float64(backoff))
		termLogger.Warn("Leader term lost; old work and connection closed, retrying election", append([]any{"event", "leader.reconnecting", "session_pid", result.pid, "retry_ms", delay.Milliseconds()}, ErrorAttrs(result.err)...)...)
		// Only the outer process loop may leave the stopping phase. runTerm
		// has joined both goroutines and confirmed pgx physical cleanup.
		health.beginReconnect(work != nil)
		termLogger.Info("lifecycle changed", "event", "lifecycle.changed", "phase", "reconnecting", "session_pid", 0)
		shutdownDeadline = time.Time{}
		timer := time.NewTimer(delay)
		select {
		case <-runCtx.Done():
			timer.Stop()
			if ctx.Err() != nil {
				return nil
			}
			return context.Cause(runCtx)
		case <-timer.C:
		}
		if runCtx.Err() != nil {
			if ctx.Err() != nil {
				return nil
			}
			return context.Cause(runCtx)
		}
		backoff = min(backoff*2, 30*time.Second)
		generation++
		work, err = factory(logger.With("term_generation", generation))
		if err != nil {
			return fmt.Errorf("configure work: %w", err)
		}
	}
}

type workerResult struct {
	phase string
	err   error
}
type termResult struct {
	err              error
	retryable        bool
	pid              int
	shutdownDeadline time.Time
}

// runTerm never retries work. It can only classify a drained, closed term for
// a new election. Failed migrations, unexpected worker exits and cleanup
// failures stay fatal even in a reconnecting process.
//
//nolint:contextcheck // The elected term and bounded shutdown outlive caller cancellation to drain before unlocking.
func runTerm(ctx, runCtx context.Context, cfg Config, files fs.FS, work Work, set func(string, int), logger *slog.Logger) (result termResult) {
	session, err := election.Acquire(runCtx, cfg.Election, func(phase string) { set(phase, 0) })
	if err != nil {
		if ctx.Err() == nil {
			result.err = errors.Join(err, context.Cause(runCtx))
		}
		return result
	}
	result.pid = session.PID()
	workCtx, stopWork := context.WithCancel(session.Context())
	defer stopWork()
	workerDone := make(chan workerResult, 1)
	monitorDone := make(chan error, 1)
	go func() {
		monitorDone <- session.Monitor(workCtx, cfg.Election.HeartbeatInterval, cfg.Election.HeartbeatTimeout)
	}()
	go func() { workerDone <- runWorker(workCtx, cfg, files, work, session, set, logger) }()
	var worker workerResult
	var monitorErr error
	workerFinished, monitorFinished := false, false
	stopSource := "process_context"
	var retErr error
	select {
	case <-runCtx.Done():
		if ctx.Err() == nil {
			retErr = context.Cause(runCtx)
		}
	case <-session.Context().Done():
		stopSource = "leader_session"
		retErr = context.Cause(session.Context())
	case worker = <-workerDone:
		stopSource = "worker"
		workerFinished = true
		retErr = worker.err
		if retErr == nil && workCtx.Err() == nil {
			retErr = errors.New("leader worker exited unexpectedly")
		}
	case monitorErr = <-monitorDone:
		stopSource = "leader_monitor"
		monitorFinished = true
		retErr = fmt.Errorf("monitor: %w", monitorErr)
	}
	attrs := []any{"event", "shutdown.started", "source", stopSource, "session_pid", session.PID()}
	if retErr != nil {
		attrs = append(attrs, ErrorAttrs(retErr)...)
	}
	logger.Info("event hub term shutdown started", attrs...)
	set("stopping", session.PID())
	graceful := ctx.Err() != nil && retErr == nil && session.Context().Err() == nil
	if graceful {
		session.Drain()
	} else {
		session.Stop()
	}
	stopWork()
	shutdown, stopShutdown := context.WithTimeout(context.Background(), cfg.ShutdownTimeout)
	defer stopShutdown()
	result.shutdownDeadline, _ = shutdown.Deadline()
	for !workerFinished || !monitorFinished {
		select {
		case <-shutdown.Done():
			result.err = errors.Join(retErr, ErrShutdownTimeout)
			return result
		case worker = <-workerDone:
			workerFinished = true
		case monitorErr = <-monitorDone:
			monitorFinished = true
		}
	}
	cause := context.Cause(session.Context())
	if errors.Is(cause, election.ErrLost) {
		retErr = errors.Join(retErr, cause)
	}
	cleanupErr := errors.Join(shutdownError(worker.err), shutdownError(monitorErr))
	closeErr := session.Close(shutdown)
	if shutdown.Err() != nil {
		closeErr = errors.Join(closeErr, ErrShutdownTimeout)
	}
	result.err = errors.Join(retErr, cleanupErr, closeErr)
	result.retryable = election.RetryReason(cause) != "" && worker.phase != "migrating" && closeErr == nil &&
		// Any other worker/monitor failure or shutdown failure remains fatal.
		unexpectedTermError(result.err, cause) == nil && runCtx.Err() == nil
	return result
}

func runWorker(ctx context.Context, cfg Config, files fs.FS, work Work, session *election.Session, set func(string, int), logger *slog.Logger) workerResult {
	set("migrating", session.PID())
	err := session.Do(ctx, cfg.MigrationTimeout, func(ctx context.Context, conn *sql.Conn) error {
		logger.Info("migration started", "event", "migration.started", "session_pid", session.PID())
		return postgres.Migrate(ctx, conn, files, logger)
	})
	if err != nil {
		return workerResult{"migrating", fmt.Errorf("migrate: %w", err)}
	}
	if ctx.Err() != nil {
		return workerResult{"recovering", ctx.Err()}
	}
	if work != nil {
		set("recovering", session.PID())
		if err := work.Recover(ctx, session); err != nil {
			return workerResult{"recovering", fmt.Errorf("recover: %w", err)}
		}
	}
	if ctx.Err() != nil {
		return workerResult{"recovering", ctx.Err()}
	}
	set("running", session.PID())
	if work == nil {
		<-ctx.Done()
		return workerResult{"running", nil}
	}
	return workerResult{"running", work.Run(ctx, session)}
}

// unexpectedTermError filters only expected cancellation and errors belonging
// to the exact session loss. A joined independent cleanup error is never hidden.
func unexpectedTermError(err, cause error) error {
	if err == nil || err == context.Canceled || err == election.ErrStopping {
		return nil
	} //nolint:errorlint // Filter leaves, not joins.
	if joined, ok := err.(interface{ Unwrap() []error }); ok {
		var result error
		for _, child := range joined.Unwrap() {
			result = errors.Join(result, unexpectedTermError(child, cause))
		}
		return result
	}
	if wrapped, ok := err.(interface{ Unwrap() error }); ok && unexpectedTermError(wrapped.Unwrap(), cause) == nil {
		return nil
	}
	if errors.Is(cause, err) {
		return nil
	}
	return err
}

// Only expected cancellation/closed-admission results are normal during shutdown.
// A joined error may also contain a real cleanup failure, so filter leaf errors.
func shutdownError(err error) error {
	if err == nil || err == context.Canceled || err == election.ErrStopping { //nolint:errorlint // Match leaves only; errors.Is on a join would discard unrelated cleanup failures.
		return nil
	}
	if joined, ok := err.(interface{ Unwrap() []error }); ok {
		var result error
		for _, child := range joined.Unwrap() {
			result = errors.Join(result, shutdownError(child))
		}
		return result
	}
	if wrapped, ok := err.(interface{ Unwrap() error }); ok && shutdownError(wrapped.Unwrap()) == nil {
		return nil
	}
	return err
}
