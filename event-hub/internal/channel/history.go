package channel

import (
	"context"
	"errors"
	"net/url"
	"reflect"
	"time"

	larkcore "github.com/larksuite/oapi-sdk-go/v3/core"
	"github.com/unrealm-ai/kikonow/event-hub/internal/channelhistory"
)

type historyItem struct {
	RecordKey    string                   `json:"record_key,omitempty"`
	SenderName   string                   `json:"sender_name,omitempty"`
	SenderTenant string                   `json:"sender_tenant,omitempty"`
	SenderIDType string                   `json:"sender_id_type,omitempty"`
	Mentions     []channelhistory.Mention `json:"mentions,omitempty"`
	ID           string                   `json:"message_id"`
	SenderID     string                   `json:"sender_id"`
	SenderType   string                   `json:"sender_type,omitempty"`
	Type         string                   `json:"message_type,omitempty"`
	Text         string                   `json:"text"`
	TimeMS       int64                    `json:"created_at_ms"`
}
type historyResult struct {
	Status    string        `json:"status"`
	Items     []historyItem `json:"items"`
	Digest    string        `json:"digest,omitempty"`
	Truncated bool          `json:"truncated,omitempty"`
	ErrorCode string        `json:"error_code"`
}
type historyFetch func(context.Context, Binding, channelhistory.Job, channelhistory.Gate) (channelhistory.Snapshot, error)

func RunHistory(ctx context.Context, b *Backend, lookup func(string) (Binding, bool)) error {
	return runHistory(ctx, b, lookup, fetchHistory)
}
func runHistory(ctx context.Context, b *Backend, lookup func(string) (Binding, bool), fetch historyFetch) error {
	return b.runChannelPoll(ctx, "history", func(ctx context.Context) ([]channelhistory.Job, error) {
		var batch struct {
			Items []channelhistory.Job `json:"items"`
		}
		err := b.request(ctx, "POST", "/api/internal/v1/channel-history/claim", map[string]int{"limit": 1}, &batch)
		return batch.Items, err
	}, func(ctx context.Context, j channelhistory.Job) error {
		return processHistory(ctx, b, lookup, fetch, j)
	})
}
func historyBinding(ctx context.Context, lookup func(string) (Binding, bool), j channelhistory.Job) (Binding, bool) {
	if ctx.Err() != nil {
		return Binding{}, false
	}
	v, ok := lookup(j.BindingID)
	return v, ok && v.Enabled && (v.Provider == "feishu" || v.Provider == "wecom") && v.Generation == j.Generation && v.History.Enabled && j.TenantID != "" && v.TenantID == j.TenantID
}
func processHistory(ctx context.Context, b *Backend, lookup func(string) (Binding, bool), fetch historyFetch, j channelhistory.Job) error {
	binding, ok := historyBinding(ctx, lookup, j)
	if !ok {
		return ctx.Err()
	}
	path := "/api/internal/v1/channel-history/" + url.PathEscape(j.ID)
	gate := func(call context.Context, job channelhistory.Job) error {
		if _, ok := historyBinding(call, lookup, job); !ok {
			return errors.New("history_binding_changed")
		}
		var authorized struct {
			channelhistory.Job
			Allowed bool `json:"allowed"`
		}
		if err := b.request(call, "POST", path+"/authorize", map[string]string{"lease_token": job.LeaseToken}, &authorized); err != nil {
			return err
		}
		if !authorized.Allowed || !reflect.DeepEqual(authorized.Job, job) {
			return errors.New("history_authorization_mismatch")
		}
		return nil
	}
	if err := gate(ctx, j); err != nil {
		if rejected, ok := errors.AsType[*BackendError](err); ok && rejected.Status == 409 {
			return nil
		}
		return err
	}
	// Already authorized above; check local binding continuity during pagination
	// without repeating Backend /authorize on every page.
	localGate := func(call context.Context, job channelhistory.Job) error {
		if call.Err() != nil {
			return call.Err()
		}
		if _, ok := historyBinding(call, lookup, job); !ok {
			return errors.New("history_binding_changed")
		}
		return nil
	}
	budget, cancel := context.WithTimeout(ctx, 15*time.Second)
	snapshot, err := fetch(budget, binding, j, localGate)
	cancel()
	if ctx.Err() != nil {
		return ctx.Err()
	}
	if err != nil && (err.Error() == "history_binding_changed" || err.Error() == "history_authorization_mismatch" || err.Error() == "history_authorization_revoked") {
		return nil
	}
	if err != nil && binding.Provider == "wecom" {
		logWecomHistoryFailure(ctx, b.Logger, "recent_context", j.ID, binding.ID, err)

	}
	providerFailure := err
	result := historyResult{Status: "unavailable", Items: []historyItem{}, ErrorCode: "history_unavailable"}
	if err == nil {
		result.Status = "complete"
		if snapshot.Truncated {
			result.Status = "partial"
		}
		result.ErrorCode = ""
		result.Digest = snapshot.Digest
		result.Truncated = snapshot.Truncated
		for _, m := range snapshot.Messages {
			result.Items = append(result.Items, historyItem{RecordKey: m.RecordKey, ID: m.ID, SenderID: m.SenderID, SenderType: m.SenderType, Type: m.Type, Text: m.Text, TimeMS: m.TimeMS, SenderName: m.SenderName, SenderTenant: m.SenderTenant, SenderIDType: m.SenderIDType, Mentions: m.Mentions})
		}
	}
	complete := func(r historyResult) error {
		return b.request(ctx, "POST", path+"/complete", struct {
			LeaseToken string        `json:"lease_token"`
			Snapshot   historyResult `json:"snapshot"`
		}{j.LeaseToken, r}, nil)
	}
	err = complete(result)
	if rejected, ok := errors.AsType[*BackendError](err); ok && rejected.Status == 400 && result.Status != "unavailable" {
		// Prevent a malformed provider snapshot from turning into a permanent
		// lease-expiry retry loop: degrade gracefully to unavailable once.
		err = complete(historyResult{Status: "unavailable", Items: []historyItem{}, ErrorCode: "history_unavailable"})
	}
	if rejected, ok := errors.AsType[*BackendError](err); ok && rejected.Status == 409 {
		// The snapshot deadline can pass after authorization. Manager already
		// owns recovery of an expired lease; this is not an elected-term error.
		return nil
	}
	if err == nil && binding.Provider == "wecom" && providerFailure != nil {
		b.observeWecomPermission(ctx, binding, "messages", providerFailure)
	}
	return err
}
func fetchHistory(ctx context.Context, b Binding, j channelhistory.Job, gate channelhistory.Gate) (channelhistory.Snapshot, error) {
	if b.Provider == "wecom" {
		return fetchWecomHistory(ctx, b, j, gate)
	}
	if b.Provider != "feishu" {
		return channelhistory.Snapshot{}, errors.New("history_provider_unsupported")
	}
	api := cachedLarkClient(b.Credentials.AppID, b.Credentials.AppSecret, false)
	reader := channelhistory.Reader{Authorize: gate, Get: func(call context.Context, path string) ([]byte, error) {
		resp, err := api.Get(call, path, nil, larkcore.AccessTokenTypeTenant)
		if err != nil {
			return nil, errors.New("history provider unavailable")
		}
		return resp.RawBody, nil
	}}
	return reader.Fetch(ctx, j)
}
