package runtime

import (
	"context"
	"errors"
	"log/slog"
	"os"
	"path/filepath"
	"time"

	"github.com/unrealm-ai/kikonow/agent-engine/internal/codexlab"
	hruntime "github.com/unrealm-ai/kikonow/agent-engine/internal/harness"
	"github.com/unrealm-ai/kikonow/agent-engine/internal/integration"
	"github.com/unrealm-ai/kikonow/agent-engine/internal/repository"
	"github.com/unrealm-ai/kikonow/contracts/prompts"
)

type Worker struct {
	Store              *repository.Store
	Backend            *integration.Backend
	Sandboxes          *Sandboxes
	Root, Pi, Launcher string
	Idle               time.Duration
	Log                *slog.Logger
	CodexMCP           *codexlab.MCPBridge
}

func (w *Worker) Run(ctx context.Context, a repository.Assignment, wake <-chan struct{}) {
	var client harnessClient
	var priorModel string
	var runner *integration.Runner
	var warmup *chatRunnerWarmup
	var bridge *chatToolBridge
	var verifiedQuiet, verifiedSettled bool
	relay := processCompletionRelay{backend: w.Backend, log: w.Log}
	harnessID := NewID()
	var current repository.Work
	var nextRecovery time.Time
	lastWork := time.Now()
	defer func() {
		w.closeSessionResources(ctx, current, client, runner, bridge, warmup)
	}()
	ticker := time.NewTicker(250 * time.Millisecond)
	defer ticker.Stop()
	for ctx.Err() == nil {
		value, err := w.Store.Refresh(ctx, a)
		if errors.Is(err, repository.ErrStale) {
			return
		}
		if err != nil {
			w.Log.Warn("Session state temporarily unavailable", "event", "session.read_failed", "session_id", a.SessionID)
			if !wait(ctx, ticker) {
				return
			}
			continue
		}
		current = value
		if w.reconcilePreviousTurn(ctx, current) {
			wait(ctx, ticker)
			continue
		}
		lazy, exit, retry := w.prepareIterationRunner(ctx, a, current, &runner, &bridge, &warmup, ticker)
		if exit {
			return
		}
		if retry {
			continue
		}
		if current.StopRevision > current.AppliedStopRevision && current.ActiveTurnID == nil {
			if w.handlePendingStop(ctx, a, current, runner, ticker) {
				return
			}
			continue
		}
		if current.Lifecycle == "archived" || current.ParentLifecycle == "archived" {
			return
		}
		// Refresh is a lock-free hint; Claim still revalidates identity and
		// eligibility in its transaction. Don't take those locks on an empty queue.
		// A proven quiet chat may proceed without waiting for speculative
		// sandbox preparation. Actual admission still occurs at tools/call.
		if lazy && runner == nil {
			verifiedQuiet, verifiedSettled = true, true
		} else if !w.refreshRunnerState(ctx, &current, runner, &verifiedQuiet, &verifiedSettled, &relay) {
			wait(ctx, ticker)
			continue
		}
		if releasableBlockReason(current.BlockReason) && !current.ChatGroup && time.Now().After(nextRecovery) {
			if w.reconcileNative(ctx, current) {
				nextRecovery = time.Time{}
				continue // refresh the guarded identity and activity before claiming
			}
			nextRecovery = time.Now().Add(30 * time.Second)
		}
		if !canAttemptClaim(current) {
			if w.shouldStopWhileIdle(ctx, current, lastWork, verifiedQuiet, verifiedSettled, wake, &relay) {
				return
			}
			continue
		}
		turn, err := w.Store.Claim(ctx, current, NewID())
		if err != nil {
			if errors.Is(err, repository.ErrStale) {
				return
			}
			w.Log.Warn("Input claim temporarily unavailable", "event", "input.claim_failed", "session_id", a.SessionID)
			if !wait(ctx, ticker) {
				return
			}
			continue
		}
		if turn == nil {
			if w.shouldStopWhileIdle(ctx, current, lastWork, verifiedQuiet, verifiedSettled, wake, &relay) {
				return
			}
			continue
		}
		verifiedQuiet, verifiedSettled = false, false // Tool execution may now add work to the Runner.
		w.logInputClaim(current, *turn, turn.Input, "turn")
		lastWork = time.Now()
		var ok bool
		client, priorModel, harnessID, ok = w.execute(ctx, current, *turn, client, priorModel, harnessID, runner, bridge, warmup)
		if !ok {
			return
		}
	}
}

func (w *Worker) closeSessionResources(ctx context.Context, current repository.Work, client harnessClient, runner *integration.Runner, bridge *chatToolBridge, warmup *chatRunnerWarmup) {
	if bridge != nil {
		bridge.close()
	}
	if warmup != nil {
		warmup.cancel()
		// The warming operation owns no execution window, but it might
		// already have opened a Runner binding that must be released.
		<-warmup.done
		if runner == nil {
			runner = warmup.runner
		}
	}
	w.cleanupSession(ctx, current, client, runner)
}

func (w *Worker) shouldStopWhileIdle(ctx context.Context, current repository.Work, lastWork time.Time, verifiedQuiet, verifiedSettled bool, wake <-chan struct{}, relay *processCompletionRelay) bool {
	if idleReleasable(current, lastWork, w.Idle, verifiedQuiet, verifiedSettled) {
		return true
	}
	return !waitForWork(ctx, wake, workerWaitQuiet(current, verifiedQuiet, verifiedSettled, relay))
}

func (w *Worker) prepareIterationRunner(ctx context.Context, a repository.Assignment, current repository.Work, runner **integration.Runner, bridge **chatToolBridge, warmup **chatRunnerWarmup, ticker *time.Ticker) (lazy, exit, retry bool) {
	lazy = mayWarmChat(current)
	if *bridge == nil {
		var err error
		*bridge, err = newChatToolBridge(ctx)
		lazy = lazy && err == nil
	}
	if *warmup != nil && *runner == nil {
		var canceled bool
		*runner, canceled = collectWarmupRunner(ctx, *warmup, lazy)
		if canceled {
			return lazy, true, false
		}
	}
	if lazy && *runner == nil && current.PendingInput && (*warmup == nil || (*warmup).finishedWithError()) {
		*warmup = w.warmChatRunner(ctx, current)
	}
	if !lazy && *runner == nil && current.Lifecycle == "active" && current.ParentLifecycle == "active" {
		*runner, exit, retry = w.prepareActiveRunner(ctx, a, current, ticker)
		return lazy, exit, retry
	}
	return lazy, false, false
}

func collectWarmupRunner(ctx context.Context, warmup *chatRunnerWarmup, lazy bool) (*integration.Runner, bool) {
	select {
	case <-warmup.done:
		if warmup.err == nil {
			return warmup.runner, false
		}
		return nil, false
	default:
		if lazy {
			return nil, false
		}
		readyRunner, waitErr := warmup.wait(ctx)
		if waitErr == nil {
			return readyRunner, false
		}
		return nil, ctx.Err() != nil
	}
}

func (w *Worker) prepareActiveRunner(ctx context.Context, a repository.Assignment, current repository.Work, ticker *time.Ticker) (*integration.Runner, bool, bool) {
	runner, err := w.prepareRunner(ctx, current)
	// A pre-upgrade chat may still be assigned off its Conversation host.
	// Release only a verified idle assignment for regular dispatch.
	if canReassignChat(current, err) {
		return nil, true, false
	}
	if failure := launchFailure(err); failure != nil {
		// Only a quiet Session may claim a fresh Input. No model/tool call
		// is made. Normal Claim/Complete keeps admission and receipts atomic
		// with their corresponding events and avoids a queued retry loop.
		if sessionLocallyQuiet(current) && current.ActiveTurnID == nil {
			if canAttemptClaim(current) && current.StopRevision == current.AppliedStopRevision {
				turn, claimErr := w.Store.Claim(ctx, current, NewID())
				if claimErr != nil {
					w.Log.Warn("Claim after startup failure unavailable", "event", "input.claim_failed", "session_id", a.SessionID)
					return nil, !wait(ctx, ticker), true
				}
				if turn != nil {
					w.logInputClaim(current, *turn, turn.Input, "turn")
					w.finalizeTurnExecution(ctx, current, *turn, nil, integration.Endpoint{}, nil, failure, "failed", failure.code, "")
				}
			}
			return nil, true, false
		}
		select {
		case <-ctx.Done():
			return nil, true, false
		case <-time.After(time.Second):
			return nil, false, true
		}
	}
	if err != nil {
		w.Log.Warn("Sandbox preparation pending", "event", "sandbox.prepare_pending", "session_id", a.SessionID, "error", err)
		if e := w.recordActivity(ctx, current, integration.Activity{}, err); e != nil {
			w.Log.Warn("Sandbox activity report pending", "event", "session.activity_pending", "session_id", a.SessionID)
		}
		return nil, !wait(ctx, ticker), true
	}
	return runner, false, false
}

func (w *Worker) handlePendingStop(ctx context.Context, a repository.Assignment, current repository.Work, runner *integration.Runner, ticker *time.Ticker) bool {
	if runner != nil {
		if err := w.stopRunner(ctx, current, runner); err != nil {
			return !wait(ctx, ticker)
		}
	}
	if err := w.Store.AppliedStop(ctx, current, current.StopRevision); err != nil {
		w.Log.Warn("Stop confirmation pending", "event", "session.stop_pending", "session_id", a.SessionID)
	}
	return false
}

func (w *Worker) reconcilePreviousTurn(ctx context.Context, current repository.Work) bool {
	if current.ActiveTurnID == nil {
		return false
	}
	interrupted, err := w.Store.InterruptAbandonedTurn(ctx, current)
	if err != nil {
		w.Log.Warn("Interrupted Turn reconciliation pending", "event", "turn.recovery_pending", "session_id", current.SessionID)
		return true
	}
	if interrupted && current.ReportToChat != nil {
		w.reportTaskAsync(ctx, current.SessionID, *current.ActiveTurnID)
	}
	return interrupted
}

func canReassignChat(current repository.Work, err error) bool {
	return errors.Is(err, errSandboxNotAssigned) && current.Mode == "chat" &&
		current.BackgroundCount != nil && *current.BackgroundCount == 0 && current.BlockReason == nil
}

func (w *Worker) prepareRunner(ctx context.Context, current repository.Work) (*integration.Runner, error) {
	start := time.Now()
	runner, prep, err := w.Sandboxes.forWork(ctx, current)
	readyAt := time.Now()
	if err == nil && current.Generation > 1 {
		// Open the persistent activity ledger before observing the state of a
		// replacement Runner, whose in-memory bindings start empty.
		_, err = runner.Prepare(ctx, current.SessionID)
	}
	w.Log.Info("Sandbox preparation measured", "event", "sandbox.prepare_timing", "session_id", current.SessionID,
		"assignment_id", current.AssignmentID, "path", prep.path, "lookup_ms", prep.lookup.Milliseconds(),
		"runner_ms", readyAt.Sub(start).Milliseconds(), "restore_ms", time.Since(readyAt).Milliseconds(), "ready", err == nil)
	return runner, err
}

func (w *Worker) refreshRunnerState(ctx context.Context, current *repository.Work, runner *integration.Runner, verifiedQuiet, verifiedSettled *bool, relay *processCompletionRelay) bool {
	if runner == nil || (!current.PendingInput && !current.PendingCardBoundary && *verifiedQuiet && sessionLocallyQuiet(*current)) {
		return true
	}
	state, err := runner.State(ctx, current.SessionID)
	// Transport of terminal evidence is independent of activity certainty or
	// permission to execute another model turn (e.g. an unknown exit).
	settled := err == nil && state.Verified && relay.flush(ctx, *current, runner, state.Completions)
	if current.PendingCardBoundary && err == nil && state.Quiet() {
		// Arbitrary Bash in this binding can write the shared project or use
		// previously issued credentials. Other Sessions have separate bindings.
		if settleErr := w.Store.AdvanceCardBoundaries(ctx, *current); settleErr != nil {
			w.Log.WarnContext(ctx, "Card boundary reconciliation pending", "session_id", current.SessionID, "error", settleErr)
		}
	}
	if !w.ready(ctx, current, state, err) {
		*verifiedQuiet, *verifiedSettled = false, false
		return false
	}
	*verifiedSettled = settled
	*verifiedQuiet = sessionLocallyQuiet(*current) && settled
	return true
}

func canAttemptClaim(current repository.Work) bool {
	return current.PendingInput && current.BlockReason == nil && current.BackgroundCount != nil
}

func idleReleasable(current repository.Work, lastWork time.Time, idle time.Duration, verifiedQuiet, verifiedSettled bool) bool {
	if time.Since(lastWork) <= idle || current.PendingInput || current.ActiveTurnID != nil || current.PendingCardBoundary {
		return false
	}
	if verifiedQuiet && sessionLocallyQuiet(current) {
		return true
	}
	// Blocked sessions with no active turn, settled completions, and verified
	// zero background processes should release their Engine slot instead of
	// pinning capacity until operator intervention.
	return verifiedSettled && releasableBlockReason(current.BlockReason) && current.BackgroundCount != nil && *current.BackgroundCount == 0
}

func workerWaitQuiet(current repository.Work, verifiedQuiet, verifiedSettled bool, relay *processCompletionRelay) bool {
	if current.PendingCardBoundary {
		return false
	}
	if verifiedQuiet || relay.backoffActive() {
		return true
	}
	return verifiedSettled && releasableBlockReason(current.BlockReason) && current.BackgroundCount != nil && *current.BackgroundCount == 0
}

func releasableBlockReason(reason *string) bool {
	return reason != nil && *reason == "native_identity_uncommitted"
}

func sessionLocallyQuiet(work repository.Work) bool {
	return work.BlockReason == nil && work.BackgroundCount != nil && *work.BackgroundCount == 0
}

func waitForWork(ctx context.Context, wake <-chan struct{}, quiet bool) bool {
	delay := 250 * time.Millisecond
	if quiet {
		delay = time.Second
	}
	timer := time.NewTimer(delay)
	defer timer.Stop()
	select {
	case <-ctx.Done():
		return false
	case <-wake:
		return true
	case <-timer.C:
		return true
	}
}

func (w *Worker) ready(ctx context.Context, current *repository.Work, state integration.Activity, err error) bool {
	if !activityAlreadyRecorded(*current, state, err) {
		if reportErr := w.recordActivity(ctx, *current, state, err); reportErr != nil {
			return false
		}
	}
	if !activityKnown(state, err) {
		return false
	}
	count := state.Active
	current.BackgroundCount = &count
	return true
}

func activityKnown(state integration.Activity, err error) bool {
	return err == nil && state.Verified && state.Unknown == 0 && (state.Active > 0 || state.PendingWrites == 0)
}

// Call this only with a fresh Refresh snapshot. Teardown and Turn completion
// deliberately report through the fenced write; their snapshots may be older.
func activityAlreadyRecorded(work repository.Work, state integration.Activity, err error) bool {
	if !activityKnown(state, err) {
		return work.BackgroundCount == nil && work.BlockReason != nil && *work.BlockReason == "sandbox_activity_unknown"
	}
	return work.BackgroundCount != nil && *work.BackgroundCount == state.Active && (work.BlockReason == nil || *work.BlockReason != "sandbox_activity_unknown")
}

func (w *Worker) cleanupSession(ctx context.Context, current repository.Work, client harnessClient, runner *integration.Runner) {
	cleanup, cancel := context.WithTimeout(context.WithoutCancel(ctx), 30*time.Second)
	defer cancel()
	if client != nil {
		if err := client.Close(); err != nil {
			w.Log.Error("Pi cleanup failed", "event", "session.cleanup_failed", "session_id", current.SessionID)
			return
		}
	}
	if current.SessionID == "" {
		return
	}
	if runner != nil {
		before, readErr := runner.State(cleanup, current.SessionID)
		state, releaseErr := runner.Release(cleanup, current.SessionID)
		if err := w.recordActivity(cleanup, current, state, releaseErr); err != nil || releaseErr != nil || !state.Quiet() {
			w.Log.Error("Session tool cleanup unresolved", "event", "session.cleanup_failed", "session_id", current.SessionID)
			return
		}
		// A shutdown may stop an active command or interrupt an undelivered
		// receipt. Keep its existing lease recoverable until the next Engine
		// restores the ledger, rather than dropping the session's wake source.
		if current.Lifecycle == "active" && current.ParentLifecycle == "active" &&
			(readErr != nil || !before.Quiet() || len(before.Completions) != 0) {
			return
		}
	}
	latest, err := w.Store.Refresh(cleanup, current.Assignment)
	if err != nil {
		return
	}
	if latest.StopRevision > latest.AppliedStopRevision {
		if err = w.Store.AppliedStop(cleanup, latest, latest.StopRevision); err != nil {
			w.Log.Warn("Stop confirmation pending", "event", "session.stop_pending", "session_id", current.SessionID)
			return
		}
	}
	for _, kind := range []string{"temp", "context"} {
		dir, err := w.sessionPath(kind, current)
		if err == nil {
			err = os.RemoveAll(dir)
		}
		if err != nil {
			w.Log.Warn("Session directory cleanup failed", "kind", kind, "session_id", current.SessionID, "error", err)
		}
	}
	if err := w.Backend.Release(cleanup, current); err != nil {
		w.Log.Warn("Assignment release awaits reconciliation", "event", "session.release_pending", "session_id", current.SessionID)
	}
}

func prepareTurnEndpoint(ctx context.Context, runner *integration.Runner, session string, cfg *integration.HarnessConfig, turn repository.Turn) (integration.Endpoint, error) {
	if runner == nil || !cfg.EmployeeResourcesAllowed() {
		return integration.Endpoint{}, nil
	}
	endpoint, err := runner.Prepare(ctx, session)
	if err != nil && cfg.Mode == "chat" && ctx.Err() == nil {
		// No window has opened for this Turn. Keep its conversation tools available.
		if !cfg.FixedChatCatalog {
			cfg.ChatExecution = false
			cfg.Resources = integration.Resources{}
		}
		message := prompts.Text("turn/chat-project-unavailable")
		if cfg.ChatTurnInstruction != nil {
			message = *cfg.ChatTurnInstruction + "\n" + message
		}
		cfg.ChatTurnInstruction = &message
		return integration.Endpoint{}, nil
	}
	return endpoint, err
}

type turnSetupTimings struct {
	stage          string
	started        time.Time
	configMS       int64
	runnerMS       int64
	localMS        int64
	piMS           int64
	credentialsMS  int64
	nativeCommitMS int64
	runnerOpenMS   int64
	piCloseMS      int64
	startup        hruntime.StartupTimings
}

func (w *Worker) execute(ctx context.Context, current repository.Work, turn repository.Turn, client harnessClient, prior string, harness string, runner *integration.Runner, bridge *chatToolBridge, warmup *chatRunnerWarmup) (nextClient harnessClient, nextSignature, nextHarness string, keep bool) {
	timings := &turnSetupTimings{stage: "harness_config", started: time.Now()}
	cfg, err := w.Backend.Config(ctx, current, turn.Input.ID)
	timings.configMS = time.Since(timings.started).Milliseconds()
	var temporaryDir string
	restricted := err == nil && restrictedChatConfirmation(cfg)
	lane := groupNativeLane{}
	if err == nil {
		lane = groupLane(current, cfg, turn.Input)
	}
	if restricted || lane.isolated && !lane.persistent {
		// A restricted confirmation, group report, or unscoped group input
		// must not use the main journal or any persistent group shard.
		mainClient, mainPrior, mainHarness := client, prior, harness
		client, prior, harness = nil, "", ""
		defer func() {
			nextClient, nextSignature, nextHarness, keep = w.restoreIsolatedHarness(current, client, mainClient, mainPrior, mainHarness, temporaryDir, keep)
		}()
	}
	options := harnessOptions(cfg.Configuration.Harness)
	var endpoint integration.Endpoint
	var phase *chatToolPhase
	if err == nil {
		runner, endpoint, phase, err = w.prepareTurnRunner(ctx, current, turn, &cfg, options, runner, bridge, warmup, timings)
		if phase != nil {
			defer phase.cancel()
		}
	}
	var plan turnLaunch
	if err == nil {
		err = validateHarness(cfg)
	}
	if err == nil {
		plan, temporaryDir, err = w.prepareTurnLaunch(ctx, current, turn, cfg, &endpoint, options, lane, restricted, timings)
	}
	starting := err == nil && (client == nil || !client.Alive() || prior != plan.signature)
	if starting {
		var releaseBridge func()
		client, prior, harness, releaseBridge, err = w.startHarnessForTurn(ctx, current, turn.ID, client, prior, harness, plan, phase, bridge, options, lane, restricted, timings)
		if releaseBridge != nil {
			defer releaseBridge()
		}
	}
	status, code, summary := "failed", "configuration_unusable", ""
	if errors.Is(err, codexlab.ErrTaskCardMCPUnavailable) {
		code = "task_card_mcp_unavailable"
	}
	if err != nil && options.perTurnConnection && w.Log != nil {
		w.Log.Warn("Codex lab setup refused", "event", "codex.lab_setup_failed", "session_id", current.SessionID, "error", err)
	}
	if err == nil {
		var releaseBridge func()
		releaseBridge, err = w.openTurnExecution(ctx, current, turn, cfg, harness, runner, endpoint, phase, bridge, options, plan, starting, timings)
		if releaseBridge != nil {
			defer releaseBridge()
		}
	}
	w.logTurnSetupTimings(ctx, current, turn, timings, starting, err)
	if err != nil {
		if failure := launchFailure(err); failure != nil {
			code = failure.code
		}
		w.logPromptFailure(ctx, current, turn, promptFailure(timings.stage, err), nil)
	} else {
		turn.Usage = new(hruntime.TurnUsage)
		status, code, summary = w.prompt(ctx, current, turn, client, runner, phase, plan.nativeRuntimeDirectory,
			renderPromptInput(current, cfg, turn.Input), plan.humanBoundary, plan.workBoundary, cfg.ConfirmationOnly, plan.allowCommentary)
	}
	// The bridge is bound to this turn's tool routes, not a lease
	// that a later Turn or an idle native thread can reuse.
	if options.perTurnConnection && client != nil {
		if e := client.Close(); e != nil {
			w.Log.Warn("Codex connection close failed", "event", "codex.close_failed", "session_id", current.SessionID)
		}
		client = nil
	}
	if ctx.Err() != nil {
		status = "interrupted"
		code = "engine_shutdown"
	}
	return client, prior, harness, w.finalizeTurnExecution(ctx, current, turn, runner, endpoint, phase, err, status, code, summary)
}

func (w *Worker) restoreIsolatedHarness(current repository.Work, client, mainClient harnessClient, mainPrior, mainHarness, temporaryDir string, keep bool) (harnessClient, string, string, bool) {
	if client != nil {
		if closeErr := client.Close(); closeErr != nil {
			w.Log.Warn("Isolated harness close failed", "session_id", current.SessionID)
			// Let session cleanup retry this close, rather than
			// restoring a warm client while the other is still live.
			if mainClient != nil {
				_ = mainClient.Close() //nolint:errcheck // Retiring warm main client because isolated client close failed.
			}
			return client, "", "", false
		}
	}
	if temporaryDir != "" {
		if cleanupErr := os.RemoveAll(temporaryDir); cleanupErr != nil {
			w.Log.Warn("Isolated runtime directory cleanup failed", "session_id", current.SessionID)
		}
	}
	return mainClient, mainPrior, mainHarness, keep
}

func (w *Worker) openTurnExecution(ctx context.Context, current repository.Work, turn repository.Turn, cfg integration.HarnessConfig, harness string, runner *integration.Runner, endpoint integration.Endpoint, phase *chatToolPhase, bridge *chatToolBridge, options launchOptions, plan turnLaunch, starting bool, timings *turnSetupTimings) (func(), error) {
	var releaseBridge func()
	if phase != nil && !options.discoverBeforeTurn {
		phase.harness = harness
		bridge.configure(phase)
		releaseBridge = func() { bridge.configure(nil) }
	}
	if endpoint.URL != "" && phase == nil {
		timings.stage = "runner_open_window"
		at := time.Now()
		err := runner.Open(ctx, current, turn.ID, harness, cfg.CLIWindow())
		timings.runnerOpenMS = time.Since(at).Milliseconds()
		if err != nil {
			return releaseBridge, err
		}
	}
	if !starting && plan.prepareCredentials != nil {
		// Publish the next credentials only after the previous prompt settled
		// and Runner admitted this Turn in the same harness.
		timings.stage = "pi_turn_credentials"
		at := time.Now()
		err := plan.prepareCredentials()
		timings.credentialsMS = time.Since(at).Milliseconds()
		if err != nil {
			return releaseBridge, err
		}
	}
	return releaseBridge, nil
}

func (w *Worker) prepareTurnRunner(ctx context.Context, current repository.Work, turn repository.Turn, cfg *integration.HarnessConfig, options launchOptions, runner *integration.Runner, bridge *chatToolBridge, warmup *chatRunnerWarmup, timings *turnSetupTimings) (*integration.Runner, integration.Endpoint, *chatToolPhase, error) {
	timings.stage = "runner_prepare"
	at := time.Now()
	defer func() { timings.runnerMS = time.Since(at).Milliseconds() }()
	if bridge != nil && (cfg.FixedChatCatalog || !options.discoverBeforeTurn && current.Mode == "task" && runner != nil) && cfg.EmployeeResourcesAllowed() {
		phase := w.newChatToolPhase(ctx, current, turn, runner, warmup)
		phase.readOnly = cfg.SandboxReadOnly()
		phase.noBash = cfg.BuiltinBashDisabled()
		if !phase.noBash {
			phase.channelCLI = cfg.CLIWindow()
		}
		endpoint := integration.Endpoint{URL: bridge.url, Token: phase.bearer, LocalCatalog: true}
		if options.discoverBeforeTurn {
			endpoint.URL += "/" // The round-scoped MCP reverse proxy pins this exact path.
			phase.fileProfile = "codex"
			if cfg.Configuration.Harness == claudeCodeHarness {
				phase.fileProfile = "claude"
			}
			if w.Log != nil {
				phase.onFailure = func(err error) {
					w.Log.Warn("Codex Runner tool failed", "event", "codex.runner_tool_failed", "session_id", current.SessionID, "turn_id", turn.ID, "error", err)
				}
			}
		}
		return runner, endpoint, phase, nil
	}
	var err error
	var endpoint integration.Endpoint
	if options.discoverBeforeTurn || bridge == nil || !cfg.FixedChatCatalog {
		if runner == nil && warmup != nil {
			runner, err = warmup.wait(ctx)
		}
		if err == nil {
			endpoint, err = prepareTurnEndpoint(ctx, runner, current.SessionID, cfg, turn)
		}
	}
	return runner, endpoint, nil, err
}

func (w *Worker) prepareTurnLaunch(ctx context.Context, current repository.Work, turn repository.Turn, cfg integration.HarnessConfig, endpoint *integration.Endpoint, options launchOptions, lane groupNativeLane, restricted bool, timings *turnSetupTimings) (turnLaunch, string, error) {
	timings.stage = "local_config"
	at := time.Now()
	prepared, signature, err := w.prepareConfiguration(ctx, current, turn, cfg, *endpoint)
	timings.localMS = time.Since(at).Milliseconds()
	prepared.TurnContext.ChatClock = chatScheduleClock(current, cfg, time.Now())
	if err != nil {
		return turnLaunch{}, "", err
	}
	if current.Mode == "chat" && !cfg.ConfirmationOnly && turn.Input.HasImageReference {
		appendChatReminder(&prepared, prompts.Text("turn/chat-image-reference-only"))
	}
	var temporaryDir string
	if restricted || lane.isolated && !lane.persistent && !options.persistGroupNative {
		temporaryDir = filepath.Dir(prepared.RuntimeDirectory)
	}
	plan, err := w.planHarness(current, turn, cfg, endpoint, prepared, signature, lane)
	if err == nil && cfg.Configuration.Harness == claudeCodeHarness && lane.isolated && !lane.persistent && !restricted {
		temporaryDir = filepath.Dir(plan.nativeRuntimeDirectory)
	}
	return plan, temporaryDir, err
}

func (w *Worker) startHarnessForTurn(ctx context.Context, current repository.Work, turnID string, client harnessClient, prior, harness string, plan turnLaunch, phase *chatToolPhase, bridge *chatToolBridge, options launchOptions, lane groupNativeLane, restricted bool, timings *turnSetupTimings) (harnessClient, string, string, func(), error) {
	timings.stage = "pi_start"
	var err error
	if client != nil {
		at := time.Now()
		err = client.Close()
		timings.piCloseMS = time.Since(at).Milliseconds()
		client = nil
	}
	if err == nil && plan.prepareCredentials != nil {
		at := time.Now()
		err = plan.prepareCredentials()
		timings.credentialsMS = time.Since(at).Milliseconds()
	}
	if err != nil {
		return client, prior, harness, nil, err
	}
	harness = NewID()
	nativeID := ""
	if !restricted && !lane.isolated && current.NativeSessionID != nil {
		nativeID = *current.NativeSessionID
	}
	if plan.resolveNative != nil {
		nativeID, err = plan.resolveNative(nativeID)
	}
	var releaseBridge func()
	at := time.Now()
	if err == nil {
		if options.discoverBeforeTurn && phase != nil {
			phase.harness = harness
			bridge.configure(phase)
			releaseBridge = func() { bridge.configure(nil) }
		}
		client, err = plan.start(ctx, nativeID, &timings.startup)
	}
	timings.piMS = time.Since(at).Milliseconds()
	if err != nil {
		return client, prior, harness, releaseBridge, err
	}
	prior = plan.signature
	err = w.commitNativeSession(ctx, current, turnID, client, lane, restricted, timings)
	if err != nil && !restricted && !lane.isolated {
		// Never reuse a warm client after an unverified binding, even if the
		// database was unavailable for the block marker as well.
		prior = ""
		if closeErr := client.Close(); closeErr == nil {
			client = nil
		} else {
			err = errors.Join(err, closeErr)
		}
	}
	return client, prior, harness, releaseBridge, err
}

func (w *Worker) commitNativeSession(ctx context.Context, current repository.Work, turnID string, client harnessClient, lane groupNativeLane, restricted bool, timings *turnSetupTimings) error {
	record, recordsNative := client.(nativeSessionRecord)
	if lane.persistent && recordsNative {
		at := time.Now()
		err := record.persistNativeReference()
		timings.nativeCommitMS = time.Since(at).Milliseconds()
		if err != nil {
			return err
		}
	}
	if restricted || lane.isolated {
		return nil
	}
	at := time.Now()
	err := w.Store.SetNative(ctx, current, turnID, client.SessionID())
	timings.nativeCommitMS = time.Since(at).Milliseconds()
	if err != nil {
		w.Log.Error("Native identity commit unresolved", "event", "session.native_unresolved", "session_id", current.SessionID, "turn_id", turnID)
		return err
	}
	if recordsNative {
		if e := record.persistNativeReference(); e != nil && w.Log != nil {
			w.Log.Warn("Codex Session record unavailable", "event", "codex.session_record_failed", "session_id", current.SessionID)
		}
	}
	return nil
}

func (w *Worker) logTurnSetupTimings(ctx context.Context, current repository.Work, turn repository.Turn, timings *turnSetupTimings, starting bool, err error) {
	if w.Log == nil {
		return
	}
	w.Log.InfoContext(ctx, "Turn setup timings", "event", "turn.setup_stages", "session_id", current.SessionID,
		"input_id", turn.Input.ID, "turn_id", turn.ID, "stage", timings.stage,
		"pi_started", starting, "ready", err == nil, "harness_config_ms", timings.configMS, "runner_prepare_ms", timings.runnerMS,
		"local_config_ms", timings.localMS, "pi_start_ms", timings.piMS, "elapsed_ms", time.Since(timings.started).Milliseconds(),
		"pi_close_ms", timings.piCloseMS, "credentials_prepare_ms", timings.credentialsMS, "native_session_commit_ms", timings.nativeCommitMS, "runner_open_window_ms", timings.runnerOpenMS,
		"pi_config_files_ms", timings.startup.Config.Milliseconds(), "pi_history_prepare_ms", timings.startup.History.Milliseconds(),
		"pi_spawn_ms", timings.startup.Spawn.Milliseconds(), "pi_rpc_get_state_ms", timings.startup.RPCState.Milliseconds(),
		"pi_session_metadata_ms", timings.startup.SessionMetadata.Milliseconds())
}

func (w *Worker) finalizeTurnExecution(ctx context.Context, current repository.Work, turn repository.Turn, runner *integration.Runner, endpoint integration.Endpoint, phase *chatToolPhase, setupErr error, status, code, summary string) bool {
	finish, cancel := context.WithTimeout(context.WithoutCancel(ctx), 10*time.Second)
	defer cancel()
	if phase != nil {
		runner = phase.seal()
	}
	windowFailed := false
	if phase != nil && runner != nil || phase == nil && endpoint.URL != "" && current.Mode == "chat" {
		if e := runner.CloseWindow(finish, current.SessionID, turn.ID); e != nil {
			windowFailed = true
			w.Log.Error("Execution window close unresolved", "session_id", current.SessionID, "error", e)
			if actErr := w.recordActivity(finish, current, integration.Activity{}, e); actErr != nil {
				w.Log.Warn("Activity report pending", "event", "session.activity_pending", "session_id", current.SessionID)
			}
		}
	}
	if runner != nil && !windowFailed {
		state, e := runner.State(finish, current.SessionID)
		if e = w.recordActivity(finish, current, state, e); e != nil {
			w.Log.Warn("Activity report pending", "event", "session.activity_pending", "session_id", current.SessionID)
		}
	}
	if setupErr != nil && turn.Input.NeedsContextReceipt {
		if err := w.Store.ContextReceipt(finish, current, turn.Input.ID, "absent"); err != nil {
			w.Log.Error("Context receipt commit failed", "event", "input.context_pending", "session_id", current.SessionID)
			return false
		}
	}
	if err := w.completeTurnWithRetry(finish, current, turn, status, code, summary); err != nil {
		var sqlFailure interface{ SQLState() string }
		state := ""
		if errors.As(err, &sqlFailure) {
			state = sqlFailure.SQLState()
		}
		w.Log.Error("Turn result commit failed", "event", "turn.commit_failed", "session_id", current.SessionID, "turn_id", turn.ID, "sqlstate", state)
		return false
	}
	w.Log.Info("Turn finished", "event", "turn.finished", "session_id", current.SessionID, "turn_id", turn.ID, "input_id", turn.Input.ID, "status", status, "error_code", code)
	if current.Mode == "task" && current.ReportToChat != nil && code != "awaiting_work_commit" && code != "work_boundary_unresolved" {
		w.reportTaskAsync(ctx, current.SessionID, turn.ID)
	}
	return !windowFailed
}

func (w *Worker) completeTurnWithRetry(ctx context.Context, current repository.Work, turn repository.Turn, status, code, summary string) error {
	err := w.Store.Complete(ctx, current, turn, status, code, summary)
	if err == nil || errors.Is(err, repository.ErrStale) || ctx.Err() != nil {
		return err
	}
	// Check whether the previous attempt actually committed before retrying once.
	timer := time.NewTimer(200 * time.Millisecond)
	select {
	case <-ctx.Done():
		timer.Stop()
		return err
	case <-timer.C:
	}
	if latest, refreshErr := w.Store.Refresh(ctx, current.Assignment); refreshErr == nil &&
		(latest.ActiveTurnID == nil || *latest.ActiveTurnID != turn.ID) {
		return nil
	}
	return w.Store.Complete(ctx, current, turn, status, code, summary)
}

func (w *Worker) reportTaskAsync(ctx context.Context, sessionID, turnID string) {
	if w.Backend == nil {
		return
	}
	go func() {
		reportCtx, cancel := context.WithTimeout(context.WithoutCancel(ctx), 3*time.Second)
		defer cancel()
		if err := w.Backend.ReportTask(reportCtx, turnID); err != nil && w.Log != nil {
			w.Log.Warn("Task report awaits reconciliation", "event", "task.report_pending", "session_id", sessionID, "turn_id", turnID)
		}
	}()
}

func (w *Worker) recordActivity(ctx context.Context, work repository.Work, state integration.Activity, err error) error {
	wasUnknown := work.BlockReason != nil && *work.BlockReason == "sandbox_activity_unknown"
	if !activityKnown(state, err) {
		reason := "sandbox_activity_unknown"
		if w.Log != nil && !wasUnknown {
			cause := "unsettled_writes"
			switch {
			case err != nil:
				cause = "runner_state_request_failed"
			case !state.Verified:
				cause = "runner_state_unverified"
			case state.Unknown != 0:
				cause = "unknown_processes"
			}
			w.Log.Warn("Sandbox activity not confirmed", "event", "session.activity_unknown", "session_id", work.SessionID,
				"assignment_id", work.AssignmentID, "generation", work.Generation, "reason", cause,
				"verified", state.Verified, "active", state.Active, "unknown", state.Unknown, "pending_writes", state.PendingWrites)
		}
		return w.Store.Activity(ctx, work, nil, &reason)
	}
	if w.Log != nil && wasUnknown {
		w.Log.Info("Sandbox activity confirmed again", "event", "session.activity_recovered", "session_id", work.SessionID,
			"assignment_id", work.AssignmentID, "generation", work.Generation,
			"active", state.Active, "unknown", state.Unknown, "pending_writes", state.PendingWrites)
	}
	return w.Store.Activity(ctx, work, &state.Active, nil)
}
func (w *Worker) stopRunner(ctx context.Context, work repository.Work, runner *integration.Runner) error {
	state, err := runner.Stop(ctx, work.SessionID)
	if e := w.recordActivity(ctx, work, state, err); e != nil {
		return e
	}
	if err != nil {
		return err
	}
	if !state.Quiet() {
		return errors.New("runner cleanup is not quiet")
	}
	return nil
}
func wait(ctx context.Context, t *time.Ticker) bool {
	select {
	case <-ctx.Done():
		return false
	case <-t.C:
		return true
	}
}

func (w *Worker) prompt(ctx context.Context, work repository.Work, turn repository.Turn, client harnessClient, runner *integration.Runner, phase *chatToolPhase, runtimeDirectory, inputText string, humanEnabled, workEnabled, confirmationOnly, allowNativeCommentary bool) (string, string, string) {
	entered := time.Now()
	latest, err := w.Store.Refresh(ctx, work.Assignment)
	refresh := time.Since(entered)
	if err != nil {
		return "failed", "execution_state_unavailable", ""
	}
	if promptStopped(latest, turn) {
		return "canceled", "", ""
	}
	promptCtx, cancel := context.WithCancelCause(ctx)
	var failedStart <-chan *launchError
	if phase != nil {
		failedStart = phase.failedStart
	}
	executionLimit := executionBudget(work.Mode, confirmationOnly)
	executionDeadline := time.Now().Add(executionLimit)
	defer cancel(nil)
	steeringState := &steering{}
	root := turn.Input
	root.Text = inputText
	steeringState.pending.Store(&root)
	writer := &eventWriter{ctx: ctx, store: w.Store, work: work, turn: turn, tools: map[string]*toolState{}, allowNativeCommentary: allowNativeCommentary}
	done := make(chan error, 1)
	requests := make(chan hruntime.Event)
	pending := make(map[string]nativeConfirmation)
	parked := false
	var confirmErr error
	var boundary executionBoundary
	go func() {
		done <- w.readPrompt(ctx, promptCtx, cancel, writer, client, runtimeDirectory, inputText, requests, steeringState, entered, refresh)
	}()
	check := time.NewTicker(500 * time.Millisecond)
	defer check.Stop()
	stopped := false
	refreshFailures := 0
	for {
		select {
		case failure := <-failedStart:
			cancel(failure)
		case update := <-requests:
			request, e := openConfirmation(promptCtx, w.Store, work, turn.ID, update.Confirmation)
			if e != nil {
				confirmErr = e
				cancel(promptFailure("confirmation_open", e))
				continue
			}
			pending[request.action.RequestID] = request
		case err := <-done:
			return w.settlePromptResult(ctx, promptCtx, work, turn, writer, client, runner, phase, steeringState, runtimeDirectory, boundary, len(pending) > 0, parked, stopped, humanEnabled, workEnabled, err, confirmErr)
		case <-check.C:
			w.handlePromptTick(ctx, promptCtx, cancel, work, turn, client, &runner, phase, pending, steeringState, executionLimit, &executionDeadline, &refreshFailures, &stopped, &parked, &confirmErr)
		case <-ctx.Done():
			cancel(nil)
		}
	}
}

func (w *Worker) settlePromptResult(ctx, promptCtx context.Context, work repository.Work, turn repository.Turn, writer *eventWriter, client harnessClient, runner *integration.Runner, phase *chatToolPhase, steeringState *steering, runtimeDirectory string, boundary executionBoundary, hasPending, parked, stopped, humanEnabled, workEnabled bool, err, confirmErr error) (string, string, string) {
	if tools, ok := client.(nativeToolSettler); ok {
		sealCtx, sealCancel := context.WithTimeout(context.WithoutCancel(ctx), 10*time.Second)
		receipt, gateErr := tools.settleTools(sealCtx)
		sealCancel()
		writer.humanRequest, writer.workBoundary = receipt.humanRequest, receipt.workBoundary
		writer.humanUnresolved, writer.workUnresolved = receipt.humanUnresolved, receipt.workUnresolved
		if gateErr != nil {
			// No durable boundary can be released while any call from
			// this native turn could still complete on the other side.
			err = errors.Join(err, gateErr)
			confirmErr = errors.Join(confirmErr, gateErr)
		}
	}
	if phase != nil {
		// A cached runner from an earlier turn does not prove this
		// phase opened a window. seal returns its actual admission.
		runner = phase.seal()
		if failure := launchFailure(phase.openErr); failure != nil {
			err = errors.Join(err, failure)
		}
	}
	w.logChatMCPReadiness(ctx, work, turn, runtimeDirectory)
	// After the runtime finishes naturally, settle durable card
	// intents. No assignee starts while the original turn is active.
	if !stopped && boundary.name == "" && confirmErr == nil && (humanEnabled || workEnabled) {
		settleCtx, settleCancel := context.WithTimeout(context.WithoutCancel(ctx), 10*time.Second)
		boundary, confirmErr = w.fenceBoundary(settleCtx, work, turn, client, steeringState, humanEnabled, workEnabled)
		settleCancel()
	}
	// A steer can race the native terminal batch: Pi may append
	// its user event then hit the local provider abort guard before
	// inference. The reader requeued that input instead of committing it.
	if steeringState.lateTerminalSteer && errors.Is(err, hruntime.ErrTurnAborted) &&
		(writer.humanRequest != "" || writer.workBoundary != "") && context.Cause(promptCtx) == nil {
		err = nil
	}
	switch boundary.kind(writer, stopped) {
	case workBoundaryKind:
		return w.finishWorkBoundary(ctx, writer, runner, boundary.id, boundaryError(err, confirmErr))
	case humanBoundaryKind:
		return w.finishHumanRequest(ctx, writer, runner, boundary.id, boundaryError(err, confirmErr))
	}
	status, code, summary := w.finishPrompt(ctx, writer, client, steeringState, hasPending, parked, stopped, err, confirmErr)
	if status == "failed" {
		w.logPromptFailure(ctx, work, turn, context.Cause(promptCtx), errors.Join(err, confirmErr, writer.err))
	}
	return status, code, summary
}

func (w *Worker) handlePromptTick(ctx, promptCtx context.Context, cancel context.CancelCauseFunc, work repository.Work, turn repository.Turn, client harnessClient, runner **integration.Runner, phase *chatToolPhase, pending map[string]nativeConfirmation, steeringState *steering, executionLimit time.Duration, executionDeadline *time.Time, refreshFailures *int, stopped, parked *bool, confirmErr *error) {
	latest, err := w.Store.Refresh(ctx, work.Assignment)
	if err != nil {
		if errors.Is(err, repository.ErrStale) {
			*stopped = true
			cancel(promptFailure("assignment_refresh", err))
			return
		}
		*refreshFailures++
		if *refreshFailures >= 3 {
			cancel(promptFailure("assignment_refresh", err))
		}
		return
	}
	*refreshFailures = 0
	if promptStopped(latest, turn) {
		*stopped = true
		cancel(nil)
	}
	if *stopped || promptCtx.Err() != nil {
		return
	}
	if len(pending) > 0 {
		if phase != nil {
			*runner = phase.usedRunner()
		}
		var retire bool
		retire, *confirmErr = w.checkConfirmations(promptCtx, latest, turn, client, *runner, pending)
		if *confirmErr != nil {
			cancel(promptFailure("confirmation_poll", *confirmErr))
			return
		}
		// A native confirmation pauses execution. On resumption keep the
		// original turn type's execution budget, including restricted turns.
		*executionDeadline = time.Now().Add(executionLimit)
		if retire {
			// Clear explicitly unconsumed steers before closing the native queue.
			*confirmErr = w.finishSteering(promptCtx, work, turn, client, steeringState, false)
			if *confirmErr == nil {
				*confirmErr = client.Close()
			}
			*parked = *confirmErr == nil
			cancel(promptFailure("confirmation_park", *confirmErr))
		}
		return
	}
	// A confirmation tool grant does not change how an ordinary turn
	// receives input. ClaimSteering isolates the confirmation-only
	// channel scope and separately prioritizes native popup answers.
	if steerErr := w.steerOrExpire(promptCtx, latest, turn, client, steeringState, *executionDeadline); steerErr != nil {
		cancel(steerErr)
	}
}
func promptStopped(work repository.Work, turn repository.Turn) bool {
	return work.ParentLifecycle == "archived" || work.Lifecycle == "archived" ||
		(work.StopRevision > work.AppliedStopRevision && turn.Input.Seq <= work.StopSeq)
}

func (w *Worker) finishPrompt(ctx context.Context, writer *eventWriter, client harnessClient, steeringState *steering, pending, parked, stopped bool, err, confirmErr error) (string, string, string) {
	if pending && !client.Alive() && !stopped && confirmErr == nil {
		// EOF alone is insufficient evidence that the old process is gone.
		confirmErr = client.Close()
		parked = confirmErr == nil
	}
	if parked && !stopped {
		writer.flush("interrupted")
		writer.finish()
		if writer.err != nil {
			return "failed", "event_persistence_failed", ""
		}
		return "interrupted", "awaiting_confirmation", writer.answer
	}
	err = errors.Join(err, confirmErr)
	finishCtx, finishCancel := context.WithTimeout(context.WithoutCancel(ctx), 3*time.Second)
	steerErr := w.finishSteering(finishCtx, writer.work, writer.turn, client, steeringState, stopped)
	finishCancel()
	if steerErr != nil {
		if err == nil {
			w.logPromptFailure(ctx, writer.work, writer.turn, promptFailure("steering_cleanup", steerErr), nil)
		}
		err = errors.Join(err, steerErr)
	}
	status, code := "completed", ""
	var setupFailure promptSetupError
	if stopped {
		status = "canceled"
	} else if failure := launchFailure(err); failure != nil {
		status, code = "failed", failure.code
	} else if errors.As(err, &setupFailure) {
		status, code = "failed", string(setupFailure)
	} else if err != nil || writer.err != nil {
		status = "failed"
		code = "execution_failed"
	}
	messageStatus := "completed"
	if status != "completed" {
		messageStatus = "interrupted"
	}
	writer.flush(messageStatus)
	writer.finish()
	if writer.err != nil {
		status = "failed"
		code = "event_persistence_failed"
	}
	return status, code, writer.answer
}

type promptSetupError string

func (e promptSetupError) Error() string { return "[kiko_" + string(e) + "]" }

func promptSetupFailure(u hruntime.Event) error {
	if u.Kind != hruntime.SetupFailed {
		return nil
	}
	for _, err := range [...]promptSetupError{"assistant_mcp_unavailable", "human_mcp_unavailable"} {
		if u.Text == err.Error() {
			return err
		}
	}
	return nil
}

func (w *Worker) readPrompt(ctx, promptCtx context.Context, cancel context.CancelCauseFunc, writer *eventWriter, client harnessClient, runtimeDirectory, promptText string, requests chan<- hruntime.Event, state *steering, entered time.Time, refresh time.Duration) error {
	var setupErr error
	submitted := time.Now()
	var accepted, firstOutput time.Time
	defer func() {
		w.logPiPromptTiming(ctx, writer.work, writer.turn, runtimeDirectory, entered, submitted, accepted, firstOutput, refresh)
	}()
	recordRoot := func(status string) {
		if writer.turn.Input.NeedsContextReceipt {
			if e := w.Store.ContextReceipt(ctx, writer.work, writer.turn.Input.ID, status); e != nil {
				setupErr = e
				cancel(promptFailure("input_delivery", e))
			}
		}
	}
	_, err := client.RunTurn(promptCtx, promptText, func() {
		accepted = time.Now()
		recordRoot("committed")
	}, func(u hruntime.Event) {
		if u.Kind == hruntime.SteeringRemoved {
			state.recordCancelRemoval(writer.turn, u.RemovedSteering)
			return
		}
		if firstOutput.IsZero() && firstPiOutput(u) {
			firstOutput = time.Now()
		}
		if u.Kind == hruntime.TurnSettled {
			state.settled.Store(true)
		}
		if e := promptSetupFailure(u); e != nil {
			setupErr = errors.Join(setupErr, e)
		}
		if u.Kind == hruntime.NativeConfirmation {
			select {
			case requests <- u:
			case <-promptCtx.Done():
			}
			return
		}
		if u.Kind == hruntime.ToolStarted && nativeTerminalTool(writer.work.Mode, u) {
			state.terminal.Store(true)
			if queued := state.pending.Load(); queued != nil && queued.ID != writer.turn.Input.ID {
				drainCtx, drainCancel := context.WithTimeout(promptCtx, 3*time.Second)
				e := w.finishSteering(drainCtx, writer.work, writer.turn, client, state, false)
				drainCancel()
				if e != nil {
					setupErr = errors.Join(setupErr, e)
					cancel(promptFailure("steering_cleanup", e))
				}
			}
		}
		if input := state.matchingUser(u); input != nil {
			if input.ID != writer.turn.Input.ID {
				var e error
				if state.terminal.Load() && (writer.humanRequest != "" || writer.workBoundary != "") || writer.humanUnresolved || writer.workUnresolved {
					// A hard terminal receipt closes Pi's provider gate. A later
					// native user event is not evidence of any model processing.
					e = w.Store.ReturnSteering(ctx, writer.work, writer.turn, input.ID)
					state.lateTerminalSteer = e == nil
				} else {
					e = w.Store.ContextReceipt(ctx, writer.work, input.ID, "committed")
				}
				if e != nil {
					setupErr = errors.Join(setupErr, e)
					cancel(promptFailure("input_delivery", e))
					return
				}
			}
			state.pending.CompareAndSwap(input, nil)
		}
		writer.update(u)
		if u.Kind == hruntime.ToolFinished && nativeTerminalTool(writer.work.Mode, u) && writer.humanRequest == "" &&
			writer.workBoundary == "" && !writer.humanUnresolved && !writer.workUnresolved {
			state.terminal.Store(false) // A definite rejection keeps this turn live.
		}
		if writer.err != nil {
			cancel(promptFailure("event_persistence", writer.err))
		}
	})
	if errors.Is(err, hruntime.ErrInputRejected) {
		recordRoot("absent")
	}
	return errors.Join(err, setupErr)
}
