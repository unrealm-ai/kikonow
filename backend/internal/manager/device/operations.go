package device

import (
	"context"
	"crypto/sha256"
	"encoding/json"
	"errors"
	"slices"
	"time"

	"github.com/unrealm-ai/kikonow/backend/internal/manager/service"
)

// Scope comes from the authenticated execution window, not MCP arguments.
type Scope struct {
	GrantID, WorkspaceID, OwnerID, AgentID, ConversationID, SessionID, InputID, TurnID, AssignmentID string
	Generation                                                                                       int64
	InputCreatedAt                                                                                   time.Time
}
type offer struct {
	Kind    string          `json:"kind"`
	ID      string          `json:"operation_id"`
	Tool    string          `json:"tool,omitempty"`
	Args    json.RawMessage `json:"arguments,omitempty"`
	Expires time.Time       `json:"expires_at,omitzero"`
}
type receipt struct {
	Status    string          `json:"status"`
	Result    json.RawMessage `json:"result,omitempty"`
	ErrorCode string          `json:"error_code,omitempty"`
}
type operation struct {
	offer
	scope    Scope
	digest   [32]byte
	check    func(context.Context) error
	ctx      context.Context
	started  bool
	done     chan struct{}
	outcome  receipt
	received [32]byte
}

var tools = map[string]string{
	"device_read_text":       "read",
	"device_create_text":     "create",
	"device_run_action":      "count-lines",
	"device_window_snapshot": "window",
	"device_set_text":        "window",
	"device_press":           "window",
}

// Available revalidates the original login and the activation boundary before
// publishing tools, including on an already running Pi process.
func (h *Hub) Available(ctx context.Context, s Scope) []string {
	h.mu.Lock()
	g, err := h.matchLocked(s)
	h.mu.Unlock()
	if err != nil {
		return nil
	}
	if g.sessionHash != "" {
		if _, err = h.lookup(ctx, g.WorkspaceID, g.owner, g.AgentID, g.sessionHash); err != nil {
			if canceled(err) {
				h.mu.Lock()
				h.closeLocked(g, "revoked")
				h.mu.Unlock()
			}
			return nil
		}
	}
	h.mu.Lock()
	defer h.mu.Unlock()
	if _, err = h.matchLocked(s); err != nil || ctx.Err() != nil {
		return nil
	}
	names := []string{"device_status", "device_operation_status"}
	for name, capability := range tools {
		if slices.Contains(g.Capabilities, capability) {
			names = append(names, name)
		}
	}
	return names
}

func (h *Hub) checkAccess(ctx context.Context, g *share, agent string, check func(context.Context) error) error {
	if check == nil || check(ctx) != nil {
		return fail(403, "window_closed")
	}
	if g.sessionHash != "" {
		if _, err := h.lookup(ctx, g.WorkspaceID, g.owner, agent, g.sessionHash); err != nil {
			return err
		}
	}
	return ctx.Err()
}

func (h *Hub) matchLocked(s Scope) (*share, error) {
	g := h.grants[s.GrantID]
	if g == nil || s.OwnerID != g.owner || s.WorkspaceID != g.WorkspaceID || s.AgentID == "" || g.AgentID != "" && g.AgentID != s.AgentID {
		return nil, fail(403, "device_forbidden")
	}
	h.expireLocked(g)
	if !g.closedAt.IsZero() || g.activatedAt.IsZero() || !s.InputCreatedAt.After(g.activatedAt) {
		return nil, fail(403, "grant_closed")
	}
	if h.now().Sub(g.LastSeenAt) > offlineAfter {
		return nil, fail(409, "device_offline")
	}
	return g, nil
}

// Call synchronously bridges one tool invocation. Only the requesting goroutine
// holds the result body. Replays return a receipt, never a second side effect.
func (h *Hub) Call(ctx context.Context, s Scope, tool string, args json.RawMessage, requestKey string, check func(context.Context) error) (json.RawMessage, error) {
	ctx, cancel := context.WithTimeout(ctx, 8*time.Second)
	defer cancel()
	h.mu.Lock()
	g, err := h.matchLocked(s)
	h.mu.Unlock()
	if err != nil {
		return nil, err
	}
	if err = h.checkAccess(ctx, g, s.AgentID, check); err != nil {
		return nil, err
	}
	h.mu.Lock()
	op, result, err := h.offerLocked(ctx, s, tool, args, requestKey, check)
	h.mu.Unlock()
	if err != nil || op == nil {
		return result, err
	}
	h.log.InfoContext(ctx, "Device operation offered", "event", "device.offered", "operation_id", op.ID, "grant_id", s.GrantID, "turn_id", s.TurnID, "tool", tool)
	select {
	case <-op.done:
	case <-ctx.Done():
		h.mu.Lock()
		h.abortLocked(g, op, "operation_timeout")
		h.mu.Unlock()
	}
	h.mu.Lock()
	out := op.outcome
	op.outcome.Result = nil
	h.mu.Unlock()
	if out.Status != "succeeded" {
		return nil, fail(409, out.ErrorCode)
	}
	if err = h.checkAccess(ctx, g, s.AgentID, check); err != nil {
		return nil, err
	}
	h.mu.Lock()
	_, err = h.matchLocked(s)
	h.mu.Unlock()
	if err != nil {
		return nil, err
	}
	return out.Result, nil
}
func (h *Hub) offerLocked(ctx context.Context, s Scope, tool string, args json.RawMessage, key string, check func(context.Context) error) (*operation, json.RawMessage, error) {
	g, err := h.matchLocked(s)
	if err != nil {
		return nil, nil, err
	}
	if tool == "device_status" {
		v, err := json.Marshal(map[string]any{"name": g.Name, "os": g.Environment.OS, "capabilities": g.Capabilities, "expires_at": g.ExpiresAt, "status": h.statusLocked(g)})
		return nil, v, err
	}
	if ctx.Err() != nil {
		return nil, nil, fail(409, "window_closed")
	}
	lookup := tool == "device_operation_status"
	if !lookup && !slices.Contains(g.Capabilities, tools[tool]) {
		return nil, nil, fail(403, "capability_forbidden")
	}
	if key == "" && tool != "device_read_text" && tool != "device_window_snapshot" {
		return nil, nil, fail(400, "missing_request_key")
	}
	digest := sha256.Sum256(args)
	// A second agent or turn cannot query the first turn's receipt.
	identity := s.TurnID + ":" + key
	if previous := g.keyed[identity]; previous != nil {
		if previous.scope != s || !lookup && (previous.Tool != tool || previous.digest != digest) {
			return nil, nil, fail(409, "request_key_conflict")
		}
		status := previous.outcome.Status
		if status == "" {
			status = "pending"
		}
		v, err := json.Marshal(map[string]any{"operation_id": previous.ID, "status": status, "error_code": previous.outcome.ErrorCode})
		return nil, v, err
	}
	if lookup {
		return nil, nil, fail(404, "operation_not_found")
	}
	if g.uncertain && key != "" {
		return nil, nil, fail(409, "operation_unknown")
	}
	if g.current != nil {
		return nil, nil, fail(409, "device_busy")
	}
	if g.OperationCount >= 256 {
		return nil, nil, fail(429, "operation_limit")
	}
	end, _ := ctx.Deadline()
	if end.After(g.ExpiresAt) {
		end = g.ExpiresAt
	}
	if end.Sub(h.now()) < time.Second {
		return nil, nil, fail(409, "operation_timeout")
	}
	op := &operation{offer: offer{"operation", service.NewID(), tool, args, end.Truncate(time.Second)}, scope: s, digest: digest, ctx: ctx, check: check, done: make(chan struct{})}
	g.current = op
	if key != "" {
		g.keyed[identity] = op
	}
	g.OperationCount++
	g.LastOperationAt = h.now().Truncate(time.Second)
	g.LastTool = tool
	g.signal()
	return op, nil, nil
}

// Poll only wakes for the bound grant. Duplicate long polls cannot displace an
// active receiver. A second offer after a lost HTTP response has the same ID.
func (h *Hub) poll(ctx context.Context, g *share) (*offer, error) {
	timer := time.NewTimer(10 * time.Second)
	defer timer.Stop()
	h.mu.Lock()
	if g.polling {
		h.mu.Unlock()
		return nil, fail(409, "poll_in_progress")
	}
	g.polling = true
	defer func() { g.polling = false; h.mu.Unlock() }()
	for {
		h.expireLocked(g)
		if !g.closedAt.IsZero() {
			return nil, fail(410, "grant_closed")
		}
		if g.activatedAt.IsZero() {
			return nil, fail(409, "not_active")
		}
		g.LastSeenAt = h.now().Truncate(time.Second)
		if op := g.current; op != nil && !op.started {
			if !h.liveLocked(g, op) {
				continue
			}
			result := op.offer
			return &result, nil
		}
		ch := g.wake
		h.mu.Unlock()
		select {
		case <-ctx.Done():
			h.mu.Lock()
			return nil, ctx.Err()
		case <-timer.C:
			h.mu.Lock()
			return nil, nil
		case <-ch:
			h.mu.Lock()
		}
	}
}
func (h *Hub) liveLocked(g *share, op *operation) bool {
	h.expireLocked(g)
	if g.current != op {
		return false
	}
	if op.ctx.Err() != nil || !h.now().Before(op.Expires) {
		h.abortLocked(g, op, "operation_timeout")
		return false
	}
	return true
}
func (h *Hub) permit(ctx context.Context, g *share, id string, renew bool) error {
	h.mu.Lock()
	op := g.current
	if op == nil || op.ID != id || renew && !op.started || !h.liveLocked(g, op) {
		h.mu.Unlock()
		return fail(409, "operation_inactive")
	}
	check := op.check
	h.mu.Unlock()
	// Never wait for PostgreSQL with the state lock held.
	err := h.checkAccess(ctx, g, op.scope.AgentID, check)
	h.mu.Lock()
	defer h.mu.Unlock()
	if !h.liveLocked(g, op) {
		return fail(409, "operation_inactive")
	}
	if err != nil {
		h.abortLocked(g, op, "window_closed")
		return err
	}
	if !op.started {
		op.started = true
		op.Args = nil
		h.log.InfoContext(ctx, "Device operation permitted", "event", "device.started", "grant_id", g.GrantID, "operation_id", op.ID)
	}
	g.LastSeenAt = h.now().Truncate(time.Second)
	return nil
}
func (h *Hub) finishLocked(g *share, op *operation, out receipt) {
	op.outcome = out
	op.Args = nil
	op.check = nil
	op.ctx = nil
	g.LastError = out.ErrorCode
	if out.Status == "unknown" {
		g.uncertain = true
	}
	if g.uncertain {
		g.LastError = "operation_unknown"
	}
	g.current = nil
	g.receipts[op.ID] = op
	g.signal()
	close(op.done)
	h.log.Info("Device operation ended", "event", "device.finished", "grant_id", g.GrantID, "operation_id", op.ID, "outcome", out.Status, "error_code", out.ErrorCode)
}
func (h *Hub) abortLocked(g *share, op *operation, code string) {
	if g.current != op {
		return
	}
	out := receipt{Status: "failed", ErrorCode: code}
	if op.started {
		out = receipt{Status: "unknown", ErrorCode: "operation_unknown"}
	}
	h.finishLocked(g, op, out)
}
func (h *Hub) complete(g *share, id string, out receipt) error {
	if !slices.Contains([]string{"succeeded", "failed", "unknown", "cancelled"}, out.Status) || !allowedError(out.ErrorCode) {
		return fail(400, "invalid_receipt")
	}
	if out.Status == "succeeded" {
		if len(out.Result) == 0 || out.Result[0] != '{' || out.ErrorCode != "" {
			return fail(400, "invalid_receipt")
		}
	} else {
		if out.Status == "unknown" {
			out.ErrorCode = "operation_unknown"
		} else if out.ErrorCode == "" {
			out.ErrorCode = "operation_" + out.Status
		}
		out.Result = nil
	}
	b, e := json.Marshal(out)
	if e != nil {
		return fail(400, "invalid_receipt")
	}
	digest := sha256.Sum256(b)
	h.mu.Lock()
	defer h.mu.Unlock()
	h.expireLocked(g)
	if prior := g.receipts[id]; prior != nil {
		if prior.received == digest {
			return nil
		}
		// A cancelled offer might still be in flight. Acknowledge its first
		// negative receipt without replacing the original terminal state.
		late := prior.outcome.Status == "unknown" || !prior.started && out.Status != "succeeded"
		if late && prior.received == ([32]byte{}) && h.now().Sub(prior.Expires) < time.Minute {
			prior.received = digest
			h.log.Info("Late device receipt", "event", "device.late_receipt", "operation_id", id, "outcome", out.Status)
			return nil
		}
		return fail(409, "receipt_conflict")
	}
	op := g.current
	if op == nil || op.ID != id || !op.started && out.Status == "succeeded" {
		return fail(409, "operation_inactive")
	}
	if !h.liveLocked(g, op) {
		return fail(409, "operation_inactive")
	}
	if out.Status == "succeeded" && !validResult(op.Tool, out.Result) {
		return fail(400, "invalid_receipt")
	}
	op.received = digest
	g.LastSeenAt = h.now().Truncate(time.Second)
	h.finishLocked(g, op, out)
	return nil
}

func canceled(err error) bool {
	var fault *Error
	return errors.As(err, &fault) && (fault.Status == 409 || fault.Status == 403 || fault.Status == 410)
}
