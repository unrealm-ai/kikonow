package channel

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"net/http"
	"net/url"
	"regexp"
	"strings"
	"sync"
	"time"
)

type BackendError struct{ Status int }

func (e *BackendError) Error() string { return fmt.Sprintf("channel backend status %d", e.Status) }

type liveBindingEntry struct {
	binding              Binding
	filter               *Filter
	reportedStatus       string
	reportedGeneration   int64
	reportedRulesVersion int64
	reportedRevision     int64
}

type liveBindingStore struct {
	mu    sync.RWMutex
	items map[string]liveBindingEntry
}

type Backend struct {
	dingReplies          *dingSessionReplies
	live                 *liveBindingStore
	Logger               *slog.Logger
	notificationDelivery bool
	humanNoticeDelivery  bool
	OnObserved           func()
	URL, Token           string
	HTTP                 *http.Client
}

func (b *Backend) setLiveBinding(v Binding) {
	if b == nil || b.live == nil {
		return
	}
	f, err := Compile(v.Trigger)
	if err != nil {
		return
	}
	b.live.mu.Lock()
	if b.live.items == nil {
		b.live.items = map[string]liveBindingEntry{}
	}
	entry := liveBindingEntry{binding: v, filter: f}
	if prev, ok := b.live.items[v.ID]; ok && prev.reportedGeneration == v.Generation {
		entry.reportedStatus = prev.reportedStatus
		entry.reportedGeneration = prev.reportedGeneration
		entry.reportedRulesVersion = prev.reportedRulesVersion
		entry.reportedRevision = prev.reportedRevision
	}
	b.live.items[v.ID] = entry
	b.live.mu.Unlock()
}

func (b *Backend) recordApplied(id string, v Applied) {
	if b == nil || b.live == nil {
		return
	}
	b.live.mu.Lock()
	if entry, ok := b.live.items[id]; ok && entry.binding.Generation == v.Generation {
		if entry.reportedGeneration != v.Generation || v.Revision >= entry.reportedRevision {
			entry.reportedStatus = v.Status
			entry.reportedGeneration = v.Generation
			entry.reportedRulesVersion = v.RulesVersion
			entry.reportedRevision = v.Revision
			b.live.items[id] = entry
		}
	}
	b.live.mu.Unlock()
}

func (b *Backend) pendingHotApplyStatus(v Binding) (string, bool) {
	if b == nil || b.live == nil {
		return "", false
	}
	b.live.mu.RLock()
	defer b.live.mu.RUnlock()
	entry, ok := b.live.items[v.ID]
	if !ok || entry.reportedGeneration != v.Generation {
		return "", false
	}
	if entry.reportedStatus == "" || entry.reportedStatus == "failed" {
		return "", false
	}
	if entry.reportedRevision == v.Revision && entry.reportedRulesVersion == v.RulesVersion {
		return "", false
	}
	return entry.reportedStatus, true
}

func (b *Backend) deleteLiveBinding(id string) {
	if b == nil || b.live == nil {
		return
	}
	b.live.mu.Lock()
	delete(b.live.items, id)
	b.live.mu.Unlock()
}

func (b *Backend) currentLiveBinding(fallback Binding, fallbackFilter *Filter) (Binding, *Filter) {
	if b == nil || b.live == nil {
		return fallback, fallbackFilter
	}
	b.live.mu.RLock()
	entry, ok := b.live.items[fallback.ID]
	b.live.mu.RUnlock()
	if !ok || entry.binding.Generation != fallback.Generation {
		return fallback, fallbackFilter
	}
	out := entry.binding
	if out.BotOpenID == "" {
		out.BotOpenID = fallback.BotOpenID
	}
	if out.TenantID == "" {
		out.TenantID = fallback.TenantID
	}
	f := entry.filter
	if f == nil {
		f = fallbackFilter
	}
	return out, f
}

func NewBackend(base, token string) (*Backend, error) {
	u, e := url.Parse(base)
	if e != nil || u.Host == "" || (u.Scheme != "https" && u.Scheme != "http") || u.User != nil || u.RawQuery != "" || u.Fragment != "" || token == "" {
		return nil, errors.New("invalid channel backend configuration")
	}
	return &Backend{dingReplies: &dingSessionReplies{}, live: &liveBindingStore{}, URL: strings.TrimRight(base, "/"), Token: token, HTTP: &http.Client{Timeout: 10 * time.Second, CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}}, nil
}

// ReconcileTaskReports carries no task content; Manager owns the transaction.
func (b *Backend) ReconcileTaskReports(ctx context.Context) error {
	return b.request(ctx, "POST", "/api/internal/v1/task-results/reconcile", map[string]int{"limit": 100}, nil)
}
func (b *Backend) ReconcileModelUsage(ctx context.Context) error {
	return b.request(ctx, "POST", "/api/internal/v1/model-proxy/reconcile", nil, nil)
}

// requestJSON discards partially decoded values on transport or protocol errors.
func (b *Backend) requestJSON[Out any](ctx context.Context, method, path string, body any) (Out, error) {
	var out Out
	if err := b.request(ctx, method, path, body, &out); err != nil {
		var zero Out
		return zero, err
	}
	return out, nil
}

func (b *Backend) request(ctx context.Context, method, path string, in, out any) error {
	var body io.Reader
	if in != nil {
		data, e := json.Marshal(in)
		if e != nil {
			return e
		}
		body = bytes.NewReader(data)
	}
	req, e := http.NewRequestWithContext(ctx, method, b.URL+path, body)
	if e != nil {
		return e
	}
	req.Header.Set("Authorization", "Bearer "+b.Token)
	if inbound, ok := in.(Inbound); ok && inbound.FeishuTriggerMatched && path == "/api/internal/v1/channel-inbox" {
		req.Header.Set("X-Kiko-Feishu-Trigger-Matched", "1")
	}
	if method == http.MethodPost && path == "/api/internal/v1/channel-deliveries/claim" {
		req.Header.Set("X-Kiko-Delivery-Markdown", "1")
		req.Header.Set("X-Kiko-Delivery-Media", "1")
	}
	if method == http.MethodPost && path == "/api/internal/v1/channel-deliveries/claim" {
		req.Header.Set("X-Kiko-Delivery-Task-Detail", "1")
		req.Header.Set("X-Kiko-Delivery-Task-Detail-Body", "1")
		req.Header.Set("X-Kiko-Delivery-Ordered-Lanes", "1")
	}
	if method == http.MethodPost && strings.HasPrefix(path, "/api/internal/v1/trigger-notifications/") && strings.HasSuffix(path, "/authorize") {
		req.Header.Set("X-Kiko-Delivery-Task-Detail", "1")
		req.Header.Set("X-Kiko-Trigger-Result-Card", "1")
	}
	req.Header.Set("Content-Type", "application/json")
	resp, e := b.HTTP.Do(req)
	if e != nil {
		return classifyBackendFailure(e)
	}
	defer resp.Body.Close() //nolint:errcheck // Read-only HTTP body cleanup.
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return &BackendError{Status: resp.StatusCode}
	}
	if out != nil {
		if e = json.NewDecoder(io.LimitReader(resp.Body, responseLimit(path))).Decode(out); e != nil {
			return backendInvalidResponse
		}
	}
	return nil
}
func responseLimit(path string) int64 {
	if strings.HasPrefix(path, "/api/internal/v1/channel-deliveries/") && strings.HasSuffix(path, "/content") {
		return (outboundMediaLimit * 4 / 3) + 65536
	}
	return 8 << 20
}
func (b *Backend) Snapshot(ctx context.Context) (Snapshot, error) {
	return b.requestJSON[Snapshot](ctx, "GET", "/api/internal/v1/channel-bindings", nil)
}
func (b *Backend) Applied(ctx context.Context, id string, v Applied) error {
	err := b.request(ctx, "POST", "/api/internal/v1/channel-bindings/"+url.PathEscape(id)+"/applied", v, nil)
	if err == nil {
		b.recordApplied(id, v)
		if b.OnObserved != nil && (v.BotOpenID != "" || v.TenantID != "") {
			b.OnObserved()
		}
	}
	return err
}

var inboxIDPattern = regexp.MustCompile(`^[0-9a-fA-F]{8}-[0-9a-fA-F]{4}-[0-9a-fA-F]{4}-[0-9a-fA-F]{4}-[0-9a-fA-F]{12}$`)

type inboundReceipt struct {
	ID           string `json:"id"`
	Status       string `json:"status"`
	ControlReply string `json:"control_reply,omitempty"`
}

func (b *Backend) Inbound(ctx context.Context, v any) error {
	_, err := b.receiveInbound(ctx, v)
	return err
}

func (b *Backend) receiveInbound(ctx context.Context, v any) (inboundReceipt, error) {
	inbound, _ := v.(Inbound)
	if len(inbound.Media) > 0 {
		sealed, e := sealMedia(inbound, b.Token)
		if e != nil {
			return inboundReceipt{}, e
		}
		v = sealed
	}
	b.traceInbound(ctx, "channel.inbound.forward", "", inbound, "started")
	outcome := "failed"
	defer func() { b.traceInbound(ctx, "channel.inbound.forward_result", "", inbound, outcome) }()

	receipt, err := b.requestJSON[inboundReceipt](ctx, "POST", "/api/internal/v1/channel-inbox", v)
	if err != nil {
		return inboundReceipt{}, err
	}
	if !inboxIDPattern.MatchString(receipt.ID) || (receipt.Status != "accepted" && receipt.Status != "duplicate") {
		return inboundReceipt{}, errors.New("invalid durable inbox receipt")
	}
	outcome = receipt.Status
	b.trace(ctx, "channel.inbound.durable_receipt", "provider", inbound.LogProvider, "binding_id", traceID(inbound.BindingID), "provider_event_id", traceID(inbound.EventID), "provider_message_id", traceID(inbound.MessageID), "inbox_id", receipt.ID, "outcome", receipt.Status)
	return receipt, nil
}
