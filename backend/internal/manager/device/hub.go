// Package device manages short-lived, user-initiated sharing in one Backend replica.
// No operation or credential can be resumed by a replacement process.
package device

import (
	"context"
	"crypto/rand"
	"crypto/sha256"
	"log/slog"
	"slices"
	"strings"
	"sync"
	"time"
	"unicode"
	"unicode/utf8"

	"github.com/unrealm-ai/kikonow/backend/internal/manager/service"
)

const (
	pairingLifetime   = 5 * time.Minute
	grantLifetime     = 15 * time.Minute
	activationTimeout = 2 * time.Minute
	keepHistory       = time.Hour
	offlineAfter      = 25 * time.Second
	maxGrants         = 512
)

type Error struct {
	Code   string
	Status int
}

func (e *Error) Error() string            { return e.Code }
func fail(status int, code string) *Error { return &Error{code, status} }

// Access is supplied by Backend, never by the device or model. DBTime is in
// the same clock domain as the original chat input.
type Access struct {
	WorkspaceName, OwnerName, AgentName string
	DBTime                              time.Time
}
type Lookup func(ctx context.Context, workspace, owner, agent, sessionHash string) (Access, error)
type Environment struct {
	OS            string `json:"os"`
	OSVersion     string `json:"os_version"`
	Arch          string `json:"arch"`
	CPUCount      int    `json:"cpu_count"`
	MemoryBytes   int64  `json:"memory_bytes"`
	ClientVersion string `json:"client_version"`
}
type PairRequest struct {
	Protocol     string      `json:"protocol_version"`
	Name         string      `json:"name"`
	AgentID      string      `json:"agent_id,omitempty"`
	Capabilities []string    `json:"capabilities"`
	Environment  Environment `json:"environment"`
}
type Grant struct {
	GrantID       string    `json:"grant_id"`
	DeviceID      string    `json:"device_id"`
	WorkspaceID   string    `json:"workspace_id"`
	WorkspaceName string    `json:"workspace_name"`
	OwnerName     string    `json:"owner_name"`
	AgentID       string    `json:"agent_id,omitempty"`
	AgentName     string    `json:"agent_name,omitempty"`
	Mode          string    `json:"mode"`
	Capabilities  []string  `json:"capabilities"`
	ExpiresAt     time.Time `json:"expires_at"`
}
type Device struct {
	Grant
	Name            string      `json:"name"`
	Environment     Environment `json:"environment"`
	Status          string      `json:"status"`
	CreatedAt       time.Time   `json:"created_at"`
	LastSeenAt      time.Time   `json:"last_seen_at,omitzero"`
	LastOperationAt time.Time   `json:"last_operation_at,omitzero"`
	LastTool        string      `json:"last_tool,omitempty"`
	LastError       string      `json:"last_error,omitempty"`
	OperationCount  int         `json:"operation_count"`
}
type pair struct {
	request    PairRequest
	expires    time.Time
	deviceCode [32]byte
	approved   *share
}
type share struct {
	Device
	owner, sessionHash string
	token              [32]byte
	activatedAt        time.Time
	closedAt           time.Time
	polling            bool
	wake               chan struct{}
	current            *operation
	// Only receipts, never completed operation arguments or result bodies.
	receipts  map[string]*operation
	keyed     map[string]*operation
	uncertain bool
}
type window struct {
	since time.Time
	count int
}

type Hub struct {
	mu      sync.Mutex
	lookup  Lookup
	log     *slog.Logger
	now     func() time.Time
	pairs   map[[32]byte]*pair
	grants  map[string]*share
	limits  map[string]window
	stopped bool
}

func New(lookup Lookup, logger *slog.Logger) *Hub {
	if logger == nil {
		logger = slog.Default()
	}
	return &Hub{lookup: lookup, log: logger, now: func() time.Time { return time.Now().UTC() }, pairs: make(map[[32]byte]*pair), grants: make(map[string]*share), limits: make(map[string]window)}
}
func (h *Hub) Run(ctx context.Context) {
	clock := time.NewTicker(5 * time.Second)
	defer clock.Stop()
	for {
		select {
		case <-ctx.Done():
			h.mu.Lock()
			h.stopped = true
			for _, g := range h.grants {
				h.closeLocked(g, "revoked")
			}
			clear(h.pairs)
			h.mu.Unlock()
			return
		case <-clock.C:
			h.mu.Lock()
			h.cleanupLocked()
			h.mu.Unlock()
		}
	}
}
func (h *Hub) cleanupLocked() {
	now := h.now()
	for k, v := range h.pairs {
		if !now.Before(v.expires) {
			delete(h.pairs, k)
		}
	}
	for k, g := range h.grants {
		h.expireLocked(g)
		if !g.closedAt.IsZero() && now.Sub(g.closedAt) >= keepHistory {
			delete(h.grants, k)
		}
	}
	for k, w := range h.limits {
		if now.Sub(w.since) >= time.Minute {
			delete(h.limits, k)
		}
	}
}
func (h *Hub) expireLocked(g *share) {
	now := h.now()
	if !now.Before(g.ExpiresAt) || g.activatedAt.IsZero() && now.Sub(g.CreatedAt) >= activationTimeout {
		h.closeLocked(g, "expired")
	}
}
func (g *share) signal() { close(g.wake); g.wake = make(chan struct{}) }
func (h *Hub) closeLocked(g *share, status string) {
	if !g.closedAt.IsZero() {
		return
	}
	g.closedAt = h.now()
	g.Status = status
	if g.current != nil {
		h.abortLocked(g, g.current, "grant_closed")
	}
	g.signal()
	h.log.Info("Device sharing closed", "event", "device.closed", "grant_id", g.GrantID, "status", status)
}
func (h *Hub) statusLocked(g *share) string {
	h.expireLocked(g)
	switch {
	case !g.closedAt.IsZero():
		return g.Status
	case g.activatedAt.IsZero():
		return "pending"
	case h.now().Sub(g.LastSeenAt) > offlineAfter:
		return "offline"
	case g.current != nil:
		return "busy"
	case g.LastError != "":
		return "error"
	default:
		return "online"
	}
}
func (h *Hub) allow(key string, limit int) bool {
	h.mu.Lock()
	defer h.mu.Unlock()
	w := h.limits[key]
	now := h.now()
	if now.Sub(w.since) >= time.Minute {
		w = window{since: now}
	}
	if w.count >= limit || (w.count == 0 && len(h.limits) >= 4096) {
		return false
	}
	w.count++
	h.limits[key] = w
	return true
}
func tokenHash(v string) [32]byte { return sha256.Sum256([]byte(v)) }
func userHash(v string) [32]byte {
	return tokenHash(strings.ToUpper(strings.ReplaceAll(strings.TrimSpace(v), "-", "")))
}
func validLabel(v string, maxLen int) bool {
	return strings.TrimSpace(v) != "" && utf8.RuneCountInString(v) <= maxLen && strings.IndexFunc(v, func(r rune) bool { return unicode.IsControl(r) || unicode.Is(unicode.Cf, r) }) < 0
}
func (p PairRequest) valid() bool {
	env := p.Environment
	if p.Protocol != "v1" || !validLabel(p.Name, 80) || (p.AgentID != "" && !service.ValidID(p.AgentID)) || len(p.Capabilities) == 0 || len(p.Capabilities) > 4 {
		return false
	}
	if (env.OS != "macos" && env.OS != "linux") || !validLabel(env.OSVersion, 128) || !validLabel(env.Arch, 32) || !validLabel(env.ClientVersion, 32) || env.CPUCount < 1 || env.MemoryBytes < 1 {
		return false
	}
	for i, c := range p.Capabilities {
		if !slices.Contains([]string{"read", "create", "count-lines", "window"}, c) || slices.Contains(p.Capabilities[:i], c) || c == "window" && env.OS != "macos" {
			return false
		}
	}
	return true
}

type pairingCodes struct {
	DeviceCode string    `json:"device_code"`
	UserCode   string    `json:"user_code"`
	ExpiresAt  time.Time `json:"expires_at"`
	Interval   int       `json:"interval"`
}

func (h *Hub) pairDevice(p PairRequest) (pairingCodes, error) {
	if !p.valid() {
		return pairingCodes{}, fail(400, "invalid_device")
	}
	h.mu.Lock()
	defer h.mu.Unlock()
	h.cleanupLocked()
	if h.stopped || len(h.pairs) >= 256 {
		return pairingCodes{}, fail(429, "rate_limited")
	}
	p.AgentID = strings.ToLower(p.AgentID)
	for {
		code := strings.ToUpper(rand.Text()[:8])
		if h.pairs[userHash(code)] != nil {
			continue
		}
		cred := rand.Text() + rand.Text()
		expires := h.now().Add(pairingLifetime).Truncate(time.Second)
		h.pairs[userHash(code)] = &pair{request: p, expires: expires, deviceCode: tokenHash(cred)}
		return pairingCodes{cred, code[:4] + "-" + code[4:], expires, 2}, nil
	}
}

type approval struct {
	UserCode    string `json:"user_code"`
	AgentID     string `json:"agent_id,omitempty"`
	BindSession bool   `json:"bind_session,omitempty"`
}
type preview struct {
	PairRequest
	AgentName string    `json:"agent_name,omitempty"`
	ExpiresAt time.Time `json:"expires_at"`
}

func (h *Hub) approve(ctx context.Context, workspace, owner, sessionHash string, in approval, inspect bool) (any, error) {
	key := userHash(in.UserCode)
	h.mu.Lock()
	p := h.pairs[key]
	h.mu.Unlock()
	if p == nil {
		return nil, fail(404, "invalid_pairing_code")
	}
	agent := strings.ToLower(in.AgentID)
	if agent == "" {
		agent = p.request.AgentID
	}
	if agent != "" && !service.ValidID(agent) {
		return nil, fail(400, "invalid_agent")
	}
	if p.request.AgentID != "" && agent != p.request.AgentID {
		return nil, fail(409, "agent_mismatch")
	}
	if !in.BindSession {
		sessionHash = ""
	}
	a, err := h.lookup(ctx, workspace, owner, agent, sessionHash)
	if err != nil {
		return nil, err
	}
	h.mu.Lock()
	defer h.mu.Unlock()
	h.cleanupLocked()
	if h.pairs[key] != p {
		return nil, fail(410, "pairing_expired")
	}
	if g := p.approved; g != nil {
		if !inspect && g.owner == owner && g.WorkspaceID == workspace && g.AgentID == agent && g.sessionHash == sessionHash && g.closedAt.IsZero() {
			return g.Grant, nil
		}
		return nil, fail(409, "pairing_claimed")
	}
	if inspect {
		return preview{p.request, a.AgentName, p.expires}, nil
	}
	if len(h.grants) >= maxGrants {
		return nil, fail(429, "rate_limited")
	}
	for _, g := range h.grants {
		if g.closedAt.IsZero() && g.WorkspaceID == workspace && g.owner == owner && (agent == "" || g.AgentID == "" || g.AgentID == agent) {
			return nil, fail(409, "device_conflict")
		}
	}
	now := h.now().Truncate(time.Second)
	v := Grant{GrantID: service.NewID(), DeviceID: service.NewID(), WorkspaceID: workspace, WorkspaceName: a.WorkspaceName, OwnerName: a.OwnerName, AgentID: agent, AgentName: a.AgentName, Mode: "any", Capabilities: p.request.Capabilities, ExpiresAt: now.Add(grantLifetime)}
	if agent != "" {
		v.Mode = "single"
	}
	g := &share{Device: Device{Grant: v, Name: p.request.Name, Environment: p.request.Environment, CreatedAt: now}, owner: owner, sessionHash: sessionHash, wake: make(chan struct{}), keyed: make(map[string]*operation), receipts: make(map[string]*operation)}
	h.grants[v.GrantID] = g
	p.approved = g
	h.log.InfoContext(ctx, "Device sharing approved", "event", "device.approved", "grant_id", v.GrantID, "workspace_id", workspace, "owner_id", owner, "mode", v.Mode)
	return v, nil
}

type exchange struct {
	Grant
	Token string `json:"token"`
}

func (h *Hub) exchangeToken(secret string) (*exchange, error) {
	h.mu.Lock()
	defer h.mu.Unlock()
	digest := tokenHash(secret)
	for k, p := range h.pairs {
		if p.deviceCode != digest {
			continue
		}
		if !h.now().Before(p.expires) {
			delete(h.pairs, k)
			return nil, fail(410, "pairing_expired")
		}
		g := p.approved
		if g == nil {
			return nil, nil
		}
		delete(h.pairs, k)
		h.expireLocked(g)
		if !g.closedAt.IsZero() {
			return nil, fail(410, "grant_closed")
		}
		token := rand.Text() + rand.Text()
		g.token = tokenHash(token)
		return &exchange{g.Grant, token}, nil
	}
	return nil, fail(401, "invalid_pairing_code")
}
func (h *Hub) authenticate(id, token string, receipt bool) (*share, error) {
	h.mu.Lock()
	defer h.mu.Unlock()
	g := h.grants[id]
	if token == "" || g == nil || g.token != tokenHash(token) {
		return nil, fail(401, "invalid_device_token")
	}
	h.expireLocked(g)
	if !g.closedAt.IsZero() && !receipt {
		return nil, fail(410, "grant_closed")
	}
	return g, nil
}
func (h *Hub) activate(ctx context.Context, g *share) error {
	a, err := h.lookup(ctx, g.WorkspaceID, g.owner, g.AgentID, g.sessionHash)
	if err != nil {
		return err
	}
	h.mu.Lock()
	defer h.mu.Unlock()
	h.expireLocked(g)
	if !g.closedAt.IsZero() {
		return fail(410, "grant_closed")
	}
	if g.activatedAt.IsZero() {
		g.activatedAt = a.DBTime
		g.LastSeenAt = h.now().Truncate(time.Second)
		h.log.InfoContext(ctx, "Device sharing active", "event", "device.active", "grant_id", g.GrantID)
	}
	return nil
}
func (h *Hub) Binding(workspace, owner, agent string) (string, bool) {
	h.mu.Lock()
	defer h.mu.Unlock()
	for _, g := range h.grants {
		if g.owner == owner && g.WorkspaceID == workspace && (g.AgentID == "" || g.AgentID == agent) && !g.activatedAt.IsZero() && g.closedAt.IsZero() && h.now().Before(g.ExpiresAt) && h.now().Sub(g.LastSeenAt) <= offlineAfter {
			return g.GrantID, true
		}
	}
	return "", false
}
