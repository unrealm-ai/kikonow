package channel

import (
	"context"
	"encoding/json"
	"errors"
	"log/slog"
	"net/http"
	"slices"
	"time"

	"github.com/unrealm-ai/kikonow/event-hub/internal/election"
)

const wecomHealthPath = "/api/internal/v1/wecom-permission-health"

type wecomPermissionResult struct {
	Status       string `json:"status"`
	ProviderCode int    `json:"provider_error_code,omitempty"`
}

type wecomPermissionJob struct {
	BindingID      string `json:"binding_id"`
	Generation     int64  `json:"connection_generation"`
	Revision       int64  `json:"config_revision"`
	IdentityEpoch  int64  `json:"identity_epoch"`
	TenantID       string `json:"external_tenant_id"`
	LeaseToken     string `json:"lease_token"`
	ChatID         string `json:"chat_id,omitempty"`
	HistoryEnabled bool   `json:"history_enabled"`
}

type WecomPermissionWorker struct {
	Backend *Backend
	Lookup  func(string) (Binding, bool)
	Logger  *slog.Logger
}

func (*WecomPermissionWorker) Recover(context.Context, *election.Session) error { return nil }
func (w *WecomPermissionWorker) Run(ctx context.Context, _ *election.Session) error {
	return runPermissionChecks(ctx, 15*time.Second, w.poll, w.Logger, "wecom.permission_health_retry")
}

func (w *WecomPermissionWorker) poll(ctx context.Context) error {
	var jobs struct {
		Items []wecomPermissionJob `json:"items"`
	}
	if err := w.Backend.request(ctx, "POST", wecomHealthPath+"/claim", struct{}{}, &jobs); err != nil {
		return err
	}
	for _, job := range jobs.Items {
		if err := w.runJob(ctx, job); err != nil {
			return err
		}
	}
	return nil
}

func (w *WecomPermissionWorker) runJob(ctx context.Context, j wecomPermissionJob) error {
	current := func() (Binding, bool) {
		b, ok := w.Lookup(j.BindingID)
		return b, ok && b.Enabled && b.Provider == "wecom" && b.Generation == j.Generation && b.Revision == j.Revision && b.TenantID == j.TenantID
	}
	b, ok := current()
	if !ok {
		return nil
	}
	budget, cancel := context.WithTimeout(ctx, 90*time.Second)
	defer cancel()
	h := wecomHistoryHTTP{client: &http.Client{Timeout: 5 * time.Second, CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}, origin: wecomAPIOrigin}
	results := probeWecomPermissions(budget, h, b, j, func() bool { _, ok := current(); return ok }, func(call context.Context) bool {
		return w.Backend.request(call, "POST", wecomHealthPath+"/authorize-history", j, nil) == nil
	})
	if ctx.Err() != nil {
		return ctx.Err()
	}
	if _, ok = current(); !ok {
		return nil
	}
	return w.Backend.request(ctx, "POST", wecomHealthPath+"/complete", struct {
		wecomPermissionJob
		Results map[string]wecomPermissionResult `json:"results"`
	}{j, results}, nil)
}

// Explicit safe read operations. Discovery alone is not proof of authorization;
// no resource identifiers are invented, and no response content is retained.
type wecomPermissionProbe struct {
	key, service, resource, method string
	paths, resultFields            []string
	payload                        map[string]any
}

func wecomPermissionProbes(j wecomPermissionJob, now time.Time) []wecomPermissionProbe {
	begin, end := wecomHistoryTime(now.Add(-time.Minute).UnixMilli()), wecomHistoryTime(now.UnixMilli())
	dateRange := map[string]any{"begin_time": begin, "end_time": end}
	keyword := "KikoPermissionProbeNoSuchContact921763"
	return []wecomPermissionProbe{
		{"groups", "chat", "groups", "list", []string{"/chat/groups/list"}, []string{"chats"}, dateRange},
		{"messages", "chat", "messages", "list", []string{"/chat/messages/list"}, []string{"messages"}, map[string]any{"chat_id": j.ChatID, "begin_time": begin, "end_time": end}},
		{"contacts", "contact", "users", "search", []string{"/contact/users/search", "/contact/search", "/contact/get_userlist"}, []string{"users"}, map[string]any{"keywords": []string{keyword}}},
		{"documents", "doc", "", "search", []string{"/doc/search", "/doc/search_doc"}, []string{"docs", "doc_list"}, map[string]any{"keywords": []string{keyword}, "search_scope": "title", "limit": 1}},
		{"meetings", "meeting", "", "list", []string{"/meeting/list", "/meeting/get_meeting_list"}, []string{"meetings", "meeting_ids"}, map[string]any{"begin_time": begin, "end_time": end, "limit": 1}},
		{"calendar", "calendar", "schedules", "list", []string{"/calendar/schedules/list", "/calendar/get_schedule_list", "/schedule/get_schedule_list", "/schedule/list"}, []string{"schedules", "schedule_list"}, dateRange},
		{"todos", "todo", "", "list", []string{"/todo/list", "/todo/get_todo_list", "/todo/list_todo"}, []string{"items", "todos"}, map[string]any{"limit": 1}},
	}
}

type wecomPermissionRoute struct {
	Method string `json:"http_method"`
	Path   string `json:"path"`
	Base   string `json:"base_url"`
}
type wecomPermissionDiscovery struct {
	Base      string                          `json:"base_url"`
	Methods   map[string]wecomPermissionRoute `json:"methods"`
	Resources map[string]struct {
		Methods map[string]wecomPermissionRoute `json:"methods"`
	} `json:"resources"`
}

func (d wecomPermissionDiscovery) route(p wecomPermissionProbe) (string, bool) {
	route := d.Methods[p.method]
	if p.resource != "" {
		route = d.Resources[p.resource].Methods[p.method]
	}
	validBase := func(base string) bool { return base == "" || base == wecomAPIOrigin+"/cli" }
	return "/cli" + route.Path, validBase(d.Base) && validBase(route.Base) && route.Method == "POST" && slices.Contains(p.paths, route.Path)
}

func probeWecomPermissions(ctx context.Context, h wecomHistoryHTTP, b Binding, j wecomPermissionJob, allowed func() bool, authorizeHistory func(context.Context) bool) map[string]wecomPermissionResult {
	probes := wecomPermissionProbes(j, time.Now())
	results := map[string]wecomPermissionResult{}
	for _, p := range probes {
		results[p.key] = wecomPermissionResult{Status: "not_checked"}
	}
	if !allowed() {
		return results
	}
	token, err := h.issueToken(ctx, b)
	if err != nil {
		for _, p := range probes {
			results[p.key] = wecomPermissionOutcome(err)
		}
		return results
	}
	discovery := map[string]wecomPermissionDiscovery{}
	errorsByService := map[string]error{}
	for _, p := range probes {
		if !allowed() || ctx.Err() != nil {
			break
		}
		if p.key == "messages" && (!j.HistoryEnabled || !validWecomID(j.ChatID)) {
			continue
		}
		d, ok := discovery[p.service]
		e, attempted := errorsByService[p.service]
		if !ok && !attempted {
			e = h.call(ctx, "/cli/service/discovery", map[string]string{"service": p.service}, token, &d)
			errorsByService[p.service] = e
			discovery[p.service] = d
		}
		if e != nil {
			results[p.key] = wecomPermissionOutcome(e)
			continue
		}
		if p.key == "messages" && (authorizeHistory == nil || !authorizeHistory(ctx)) {
			continue
		}
		results[p.key] = probeWecomPermission(ctx, h, token, d, p)
	}
	return results
}
func probeWecomPermission(ctx context.Context, h wecomHistoryHTTP, token string, d wecomPermissionDiscovery, p wecomPermissionProbe) wecomPermissionResult {
	path, ok := d.route(p)
	if !ok {
		return wecomPermissionResult{Status: "unavailable"}
	}
	var data map[string]json.RawMessage
	if err := h.call(ctx, path, p.payload, token, &data); err != nil {
		return wecomPermissionOutcome(err)
	}
	return wecomPermissionDataOutcome(p, data)
}

// The gateway result can itself contain a provider status (for example,
// document search). Check it before inspecting any data fields.
func wecomPermissionDataOutcome(p wecomPermissionProbe, data map[string]json.RawMessage) wecomPermissionResult {
	unavailable := wecomPermissionResult{Status: "unavailable"}
	var code *int
	if raw, ok := data["errcode"]; ok {
		if json.Unmarshal(raw, &code) != nil || code == nil {
			return unavailable
		}
		if *code != 0 {
			return wecomPermissionOutcome(wecomHistoryError{providerCode: code})
		}
	}
	if wecomPermissionResultAvailable(p, data, code != nil) {
		return wecomPermissionResult{Status: "available"}
	}
	return unavailable
}

// Some real read responses omit empty arrays and return only an explicit zero
// count. Recognize the concrete response shape for each capability, not an
// arbitrary *_count field or generic success object.
func wecomPermissionResultAvailable(p wecomPermissionProbe, data map[string]json.RawMessage, explicitSuccess bool) bool {
	if p.key == "meetings" && hasWecomMeetingLists(data) {
		// The current meeting list API separates created and attended meetings.
		// Both lists need evidence; a positive count without its list is not
		// sufficient, even if the other count is zero.
		return wecomPermissionCollection(data, []string{"created_meetings"}, "created_meetings_count") &&
			wecomPermissionCollection(data, []string{"attended_meetings"}, "attended_meetings_count")
	}
	countField := map[string]string{
		"groups": "chats_count", "messages": "messages_count", "contacts": "users_count",
		"documents": "docs_count", "meetings": "meetings_count",
		"calendar": "schedule_list_count", "todos": "items_count",
	}[p.key]
	if wecomPermissionCollection(data, p.resultFields, countField) {
		return true
	}
	// Document search may return only its explicit business success status
	// when there are no matches. Do not use this fallback for other methods
	// or when search data is present but malformed.
	if p.key != "documents" || !explicitSuccess || hasWecomPermissionFields(data, p.resultFields...) || hasWecomPermissionFields(data, countField) {
		return false
	}
	var message string
	return json.Unmarshal(data["errmsg"], &message) == nil && message == "ok"
}

func hasWecomMeetingLists(data map[string]json.RawMessage) bool {
	return hasWecomPermissionFields(data, "created_meetings", "created_meetings_count", "attended_meetings", "attended_meetings_count")
}

func hasWecomPermissionFields(data map[string]json.RawMessage, keys ...string) bool {
	for _, key := range keys {
		if _, ok := data[key]; ok {
			return true
		}
	}
	return false
}

func wecomPermissionCollection(data map[string]json.RawMessage, listFields []string, countField string) bool {
	for _, key := range listFields {
		var items []json.RawMessage
		if json.Unmarshal(data[key], &items) == nil && items != nil {
			return true
		}
	}
	// A malformed or null list is not evidence of an empty collection.
	if hasWecomPermissionFields(data, listFields...) || countField == "" {
		return false
	}
	return string(data[countField]) == "0"
}

func wecomPermissionOutcome(err error) wecomPermissionResult {
	result := wecomPermissionResult{Status: "unavailable"}
	failure, failureOK := errors.AsType[wecomHistoryError](err)
	if !failureOK {
		return result
	}
	if failure.providerCode != nil {
		result.ProviderCode = *failure.providerCode
		switch result.ProviderCode {
		case 850003:
			result.Status = "expired"
		case 850002, 48002:
			result.Status = "denied"
		case 853006:
			result.Status = "unsupported"
		case 40001, 40014, 42001, 853004:
			result.Status = "authentication_failed"
		}
	} else if failure.httpStatus == 401 {
		result.Status = "authentication_failed"
	}
	return result
}

// Real message failures complement periodic checks. Only provider-confirmed
// permission errors are persisted; observation failure never changes task flow.
func (b *Backend) observeWecomPermission(ctx context.Context, binding Binding, key string, err error) {
	result := wecomPermissionOutcome(err)
	if result.ProviderCode == 0 || (result.Status != "expired" && result.Status != "denied" && result.Status != "unsupported") {
		return
	}
	budget, cancel := context.WithTimeout(ctx, time.Second)
	defer cancel()
	if e := b.request(budget, "POST", wecomHealthPath+"/observe", struct {
		BindingID    string `json:"binding_id"`
		Generation   int64  `json:"connection_generation"`
		Revision     int64  `json:"config_revision"`
		Capability   string `json:"capability"`
		ProviderCode int    `json:"provider_error_code"`
	}{binding.ID, binding.Generation, binding.Revision, key, result.ProviderCode}, nil); e != nil {
		if b.Logger != nil {
			b.Logger.WarnContext(ctx, "Wecom permission observation unavailable", "event", "wecom.permission_observation_failed", "binding_id", traceID(binding.ID), "capability", key)
		}
	}
}
