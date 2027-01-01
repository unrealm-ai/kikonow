package repository

import (
	"context"
	"database/sql"
	"errors"
	"os"
	"path/filepath"
	"time"

	"golang.org/x/sys/unix"
)

// Project a transient recovery reason on reads. Stop, archive and input
// reconciliation operate on the durable execution facts.
const publicBlockReason = `COALESCE(s.block_reason, CASE WHEN EXISTS (
	SELECT 1 FROM manager_engines e WHERE e.id=s.engine_id AND e.last_seen_at<=now()-interval '15 seconds'
) OR (s.engine_id IS NULL AND (s.active_turn_id IS NOT NULL OR EXISTS (
	SELECT 1 FROM manager_inputs i WHERE i.session_id=s.id AND i.status='queued' AND i.trigger_agent_loop
)) AND EXISTS (
	SELECT 1 FROM manager_conversation_sandboxes b JOIN manager_engines e ON e.id=b.manager_engine_id
	WHERE ` + sandboxMembers + ` AND
	(NOT e.accepting OR e.last_seen_at<=now()-interval '15 seconds' OR (b.sandbox_mode='podman' AND b.state='unknown'))
)) THEN 'engine_recovery_pending' END)`

// Engine IDs are unique per boot. The file is created and locked before
// registration, inherited by runtime processes, and never replaced or unlinked.
// Opening a missing file would manufacture evidence for a pre-upgrade Engine.
func (s *Store) engineStopped(id string) (bool, error) {
	if s.RuntimeRoot == "" {
		return false, nil
	}
	// The storage layout changed without changing registered Engine IDs.
	// Probe the original inodes. If both names exist, either can fence us.
	found := false
	for _, dir := range []string{"temp/runtime", "state/engines/instances"} {
		stopped, err := probeEngineLock(filepath.Join(s.RuntimeRoot, dir, id+".lock"))
		if errors.Is(err, os.ErrNotExist) {
			continue
		}
		if err != nil || !stopped {
			return false, err
		}
		found = true
	}
	return found, nil
}

func probeEngineLock(path string) (bool, error) {
	f, err := os.OpenFile(path, os.O_RDWR, 0)
	if err != nil {
		return false, err
	}
	err = unix.Flock(int(f.Fd()), unix.LOCK_EX|unix.LOCK_NB)
	closeErr := f.Close()
	if errors.Is(err, unix.EWOULDBLOCK) {
		return false, closeErr
	}
	return err == nil && closeErr == nil, errors.Join(err, closeErr)
}

// Release all assignments of a lost container generation in the same transaction
// that revokes its Runner scope. Pending Inputs and active Turns stay in place
// for normal dispatch and Turn recovery.
func (s *Store) releaseLostPodman(ctx context.Context, where string, args ...any) (int, error) {
	return s.retrySessionResult(ctx, func() (int, error) {
		var n int
		err := s.DB.QueryRowContext(ctx, `WITH lost AS (
			UPDATE manager_conversation_sandboxes b SET state='unknown'
			WHERE b.sandbox_mode='podman' AND b.state<>'stopped' AND `+where+`
			RETURNING b.id,b.manager_engine_id,b.instance_generation,b.conversation_id,b.task_id,b.session_id
		), released AS (
			UPDATE manager_sessions s SET engine_id=NULL,assignment_id=NULL,background_process_count=0,
				block_reason=NULLIF(s.block_reason,'sandbox_activity_unknown') FROM lost b
			WHERE s.engine_id=b.manager_engine_id AND `+sandboxMembers+`
		) SELECT count(*) FROM lost`, args...).Scan(&n)
		return n, err
	})
}

const unassignedRecovery = `(s.engine_id IS NULL AND (s.active_turn_id IS NOT NULL OR s.stop_revision>s.applied_stop_revision) AND s.generation>0)`

// A completed card boundary still needs a worker to reconcile the old
// Runner ledger, even when the Session has no queued model input.
const pendingCardBoundary = `(EXISTS(SELECT FROM manager_task_card_handoffs h
 WHERE h.source_session_id=s.id AND h.state='preparing' AND h.fenced_at IS NOT NULL)
 OR EXISTS(SELECT FROM manager_human_requests r WHERE r.session_id=s.id AND r.state='preparing'
 AND r.card_task_id IS NOT NULL AND r.card_gate_released_at IS NULL AND r.fenced_at IS NOT NULL))`

type dispatchInput struct {
	id        string
	createdAt time.Time
}

func (t *sessionTx) needsAssignment() (bool, *dispatchInput, error) {
	var current *string
	var recoverWork, expiredProcess, pendingCard bool
	if err := t.tx.QueryRowContext(t.ctx, `SELECT s.engine_id,`+unassignedRecovery+`,
		COALESCE(e.sandbox_mode='process' AND e.last_seen_at<=now()-interval '15 seconds',false),`+pendingCardBoundary+`
		FROM manager_sessions s LEFT JOIN manager_engines e ON e.id=s.engine_id WHERE s.id=$1`, t.target.Session).Scan(&current, &recoverWork, &expiredProcess, &pendingCard); err != nil {
		return false, nil, err
	}
	if expiredProcess {
		stopped, err := t.store.engineStopped(*current)
		return stopped, nil, err
	}
	if current != nil {
		return false, nil, nil
	}
	if recoverWork {
		return true, nil, nil
	}
	session := t.state.Session
	if !t.state.AgentEnabled || t.state.OwnerLifecycle != "active" || session.Lifecycle != "active" {
		return false, nil, nil
	}
	if pendingCard {
		return true, nil, nil
	}
	if session.Execution.QueuedInputCount == 0 {
		return false, nil, nil
	}
	// One live trigger is enough to reserve an Engine. Claim will settle any
	// rejected siblings and recheck eligibility against the current state.
	var input dispatchInput
	err := t.tx.QueryRowContext(t.ctx, `SELECT i.id,i.created_at FROM manager_inputs i
 WHERE i.session_id=$1 AND i.status='queued' AND i.trigger_agent_loop AND i.work_assignment_id IS NULL AND i.work_submission_id IS NULL
 AND ($3 OR i.confirmation_request_id IS NOT NULL OR i.human_request_id IS NOT NULL) AND `+queuedInputAdmission+`
 ORDER BY i.seq LIMIT 1`, session.ID, t.state.AdmissionEpoch, len(session.Execution.RequiredActions) == 0).Scan(&input.id, &input.createdAt)
	if errors.Is(err, sql.ErrNoRows) {
		return false, nil, nil
	}
	return err == nil, &input, err
}

// Lock the sandbox before selecting its next manager. A healthy manager keeps
// its placement even at capacity. A completed release also fences idle legacy
// Runners: no Pi/tool window remains and opening another requires a current
// assignment and a fresh scope from Backend.
func (t *sessionTx) dispatchSandbox() (string, *string, string, error) {
	var box string
	var manager sql.NullString
	var available, handedOff bool
	var mode, state string
	err := t.tx.QueryRowContext(t.ctx, `SELECT b.id,b.manager_engine_id,b.sandbox_mode,b.state,
		COALESCE(e.accepting AND e.last_seen_at>now()-interval '15 seconds',false),
		COALESCE(NOT e.accepting AND b.state IN ('preparing','stopped') AND NOT EXISTS (
			SELECT 1 FROM manager_sessions s WHERE `+sandboxMembers+` AND `+sandboxUnsettled+`),false)
		FROM manager_conversation_sandboxes b LEFT JOIN manager_engines e ON e.id=b.manager_engine_id
		WHERE EXISTS(SELECT 1 FROM manager_sandbox_attachments att WHERE att.sandbox_id=b.id AND att.session_id=$2 AND att.state='active')
		   OR b.conversation_id=$1 OR b.session_id=$2
		ORDER BY CASE WHEN EXISTS(SELECT 1 FROM manager_sandbox_attachments att WHERE att.sandbox_id=b.id AND att.session_id=$2 AND att.state='active') THEN 0 ELSE 1 END
		LIMIT 1 FOR UPDATE OF b`,
		nullID(t.target.Conversation), t.target.Session).Scan(&box, &manager, &mode, &state, &available, &handedOff)
	if errors.Is(err, sql.ErrNoRows) {
		return "", nil, "", nil
	}
	if err != nil {
		return "", nil, "", err
	}
	if !manager.Valid {
		return box, nil, "", nil
	}
	mgr := manager.String
	if mode == "podman" {
		if state == "unknown" || state == "stopped" {
			return box, nil, mode, nil
		}
		return box, &mgr, mode, nil
	}
	if available {
		return box, &mgr, mode, nil
	}
	if !handedOff {
		stopped, err := t.store.engineStopped(mgr)
		if err != nil || !stopped {
			return box, &mgr, mode, err
		}
	}
	return box, nil, mode, nil
}
