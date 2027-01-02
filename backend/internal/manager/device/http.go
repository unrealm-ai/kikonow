package device

import (
	"bytes"
	"cmp"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"mime"
	"net"
	"net/http"
	"net/url"
	"slices"
	"strconv"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/unrealm-ai/kikonow/backend/internal/manager/service"
	platform "github.com/unrealm-ai/kikonow/backend/internal/platform/service"
)

type UserAuth func(*http.Request) (platform.Account, error)
type endpoint func(*http.Request) (any, int, error)

func (h *Hub) Mount(mux *http.ServeMux, auth UserAuth) {
	route := func(pattern string, op endpoint) {
		mux.HandleFunc(pattern, func(w http.ResponseWriter, r *http.Request) { h.handle(w, r, op) })
	}
	route("POST /api/v1/device-pairings", h.issue)
	route("POST /api/v1/device-pairings/exchange", h.exchange)
	for _, suffix := range []string{"activate", "poll", "close", "operations/{operation_id}/start", "operations/{operation_id}/complete"} {
		route("POST /api/v1/device-grants/{grant_id}/"+suffix, h.deviceOperation)
	}
	for _, pattern := range []string{
		"POST /api/v1/workspaces/{workspace_id}/device-pairings/inspect",
		"POST /api/v1/workspaces/{workspace_id}/device-grants",
		"POST /api/v1/workspaces/{workspace_id}/device-grants/{grant_id}/revoke",
		"GET /api/v1/workspaces/{workspace_id}/devices",
		"GET /api/v1/platform/devices",
		"POST /api/v1/platform/devices/{device_id}/revoke",
	} {
		route(pattern, func(r *http.Request) (any, int, error) { return h.manage(r, auth) })
	}
}

func (h *Hub) handle(w http.ResponseWriter, r *http.Request, op endpoint) {
	id := service.NewID()
	start := time.Now()
	w.Header().Set("X-Request-ID", id)
	w.Header().Set("Cache-Control", "no-store")
	w.Header().Set("Content-Type", "application/json")
	ctx, cancel := context.WithTimeout(r.Context(), 14*time.Second)
	defer cancel()
	r = r.WithContext(ctx)
	r.Body = http.MaxBytesReader(w, r.Body, 256<<10)
	result, status, err := op(r)
	code := ""
	if err != nil {
		status, code = 503, "dependency_unavailable"
		var de *Error
		var pe *platform.Error
		switch {
		case errors.As(err, &de):
			status, code = de.Status, de.Code
		case errors.As(err, &pe):
			status, code = pe.Status, pe.Code
		case errors.Is(err, context.Canceled):
			status, code = 409, "request_cancelled"
		}
		if status == 429 {
			w.Header().Set("Retry-After", "5")
		}
		result = map[string]any{"error": map[string]string{"code": code, "message": code, "request_id": id}}
	}
	w.WriteHeader(status)
	if status != 204 {
		if err = json.NewEncoder(w).Encode(result); err != nil {
			code = "response_write_failed"
		}
	}
	if code != "" || !strings.HasSuffix(r.Pattern, "/poll") {
		h.log.InfoContext(ctx, "Device request", "event", "device.request", "trace_id", id, "route", r.Pattern, "status", status, "error_code", code, "duration_ms", time.Since(start).Milliseconds())
	}
}

func parse(r *http.Request, v any) error {
	invalid := fail(400, "invalid_argument")
	media, params, err := mime.ParseMediaType(r.Header.Get("Content-Type"))
	if len(r.URL.RawQuery) > 0 || len(r.Header.Values("Content-Type")) != 1 || err != nil || media != "application/json" ||
		params["charset"] != "" && !strings.EqualFold(params["charset"], "utf-8") {
		return invalid
	}
	raw, err := io.ReadAll(r.Body)
	if err != nil || !utf8.Valid(raw) || len(bytes.TrimSpace(raw)) == 0 || bytes.TrimSpace(raw)[0] != '{' {
		return invalid
	}
	// Token walk rejects ambiguous duplicate keys, including nested metadata.
	if !uniqueJSON(json.NewDecoder(bytes.NewReader(raw)), 0) {
		return invalid
	}
	dec := json.NewDecoder(bytes.NewReader(raw))
	dec.DisallowUnknownFields()
	if dec.Decode(v) != nil || dec.Decode(&struct{}{}) != io.EOF {
		return invalid
	}
	return nil
}
func uniqueJSON(d *json.Decoder, depth int) bool {
	if depth > 12 {
		return false
	}
	t, err := d.Token()
	if err != nil {
		return false
	}
	delim, ok := t.(json.Delim)
	if !ok {
		return true
	}
	seen := map[string]bool{}
	for d.More() {
		if delim == '{' {
			k, e := d.Token()
			name, valid := k.(string)
			name = strings.ToLower(name)
			if e != nil || !valid || seen[name] {
				return false
			}
			seen[name] = true
		}
		if !uniqueJSON(d, depth+1) {
			return false
		}
	}
	_, err = d.Token()
	return err == nil
}
func deviceCredential(r *http.Request, anonymous bool) (string, error) {
	if len(r.Header.Values("Cookie")) > 0 || len(r.Header.Values("Origin")) > 0 {
		return "", fail(401, "unsupported_credentials")
	}
	a := r.Header.Values("Authorization")
	if anonymous && len(a) == 0 {
		return "", nil
	}
	if !anonymous && len(a) == 1 {
		if token, ok := strings.CutPrefix(a[0], "Bearer "); ok && token != "" {
			return token, nil
		}
	}
	return "", fail(401, "unauthenticated")
}
func (h *Hub) issue(r *http.Request) (any, int, error) {
	if _, err := deviceCredential(r, true); err != nil {
		return nil, 0, err
	}
	host, _, splitErr := net.SplitHostPort(r.RemoteAddr)
	if splitErr != nil {
		host = r.RemoteAddr
	}
	if !h.allow("pair:"+host, 30) {
		return nil, 0, fail(429, "rate_limited")
	}
	var p PairRequest
	if err := parse(r, &p); err != nil {
		return nil, 0, err
	}
	v, err := h.pairDevice(p)
	return v, 201, err
}
func (h *Hub) exchange(r *http.Request) (any, int, error) {
	token, err := deviceCredential(r, false)
	if err != nil {
		return nil, 0, err
	}
	if err = parse(r, &struct{}{}); err != nil {
		return nil, 0, err
	}
	x, err := h.exchangeToken(token)
	if err == nil && x == nil {
		return map[string]int{"interval": 2}, 202, nil
	}
	return x, 200, err
}
func (h *Hub) deviceOperation(r *http.Request) (any, int, error) {
	token, err := deviceCredential(r, false)
	if err != nil {
		return nil, 0, err
	}
	action := r.URL.Path[strings.LastIndexByte(r.URL.Path, '/')+1:]
	g, err := h.authenticate(r.PathValue("grant_id"), token, action == "complete" || action == "close")
	if err != nil {
		return nil, 0, err
	}
	ctx := r.Context()
	if action == "poll" {
		var body struct {
			ID string `json:"operation_id,omitempty"`
		}
		if err = parse(r, &body); err != nil {
			return nil, 0, err
		}
		if body.ID != "" {
			err = h.permit(ctx, g, body.ID, true)
			if canceled(err) {
				return offer{Kind: "cancel", ID: body.ID}, 200, nil
			}
			return nil, 204, err
		}
		if g.sessionHash != "" {
			if _, err = h.lookup(ctx, g.WorkspaceID, g.owner, g.AgentID, g.sessionHash); err != nil {
				if canceled(err) {
					h.mu.Lock()
					h.closeLocked(g, "revoked")
					h.mu.Unlock()
				}
				return nil, 0, err
			}
		}
		v, e := h.poll(ctx, g)
		if v == nil {
			return nil, 204, e
		}
		return v, 200, e
	}
	if action == "complete" {
		var body receipt
		if err = parse(r, &body); err != nil {
			return nil, 0, err
		}
		return nil, 204, h.complete(g, r.PathValue("operation_id"), body)
	}
	if err = parse(r, &struct{}{}); err != nil {
		return nil, 0, err
	}
	switch action {
	case "activate":
		err = h.activate(ctx, g)
	case "start":
		err = h.permit(ctx, g, r.PathValue("operation_id"), false)
	case "close":
		h.mu.Lock()
		h.closeLocked(g, "revoked")
		h.mu.Unlock()
	default:
		return nil, 0, fail(404, "resource_not_found")
	}
	return nil, 204, err
}

func (h *Hub) manage(r *http.Request, auth UserAuth) (any, int, error) {
	if _, ok := platform.WorkspaceMCPFrom(r.Context()); ok || len(r.Header.Values("Authorization")) != 0 {
		return nil, 0, fail(401, "unsupported_credentials")
	}
	actor, err := auth(r)
	if err != nil {
		return nil, 0, err
	}
	workspace := strings.ToLower(r.PathValue("workspace_id"))
	if workspace == "" {
		if !actor.IsPlatformAdmin {
			return nil, 0, fail(403, "platform_admin_required")
		}
	} else if !service.ValidID(workspace) {
		return nil, 0, fail(400, "invalid_workspace")
	}
	// ServeMux also dispatches HEAD to GET patterns. Keep both methods out of approval.
	list := r.Method == http.MethodGet || r.Method == http.MethodHead
	if list || strings.HasSuffix(r.Pattern, "/revoke") {
		if workspace != "" {
			if _, err = h.lookup(r.Context(), workspace, actor.ID, "", ""); err != nil {
				return nil, 0, err
			}
		}
		if list {
			value, e := h.list(r, workspace, actor.ID)
			return value, 200, e
		}
		if err = parse(r, &struct{}{}); err != nil {
			return nil, 0, err
		}
		return nil, 204, h.revoke(r, workspace, actor.ID)
	}
	if !h.allow("approve:"+actor.ID, 30) {
		return nil, 0, fail(429, "rate_limited")
	}
	var a approval
	inspect := strings.HasSuffix(r.Pattern, "/inspect")
	status := 201
	if inspect {
		status = 200
		var inspectBody struct {
			Code string `json:"user_code"`
		}
		err = parse(r, &inspectBody)
		a.UserCode = inspectBody.Code
	} else {
		err = parse(r, &a)
	}
	if err != nil {
		return nil, 0, err
	}
	var sessionHash string
	if a.BindSession {
		cookie, e := r.Cookie("kiko_session")
		if e != nil || cookie.Value == "" {
			return nil, 0, fail(401, "unauthenticated")
		}
		sessionHash = platform.HashToken(cookie.Value)
	}
	v, err := h.approve(r.Context(), workspace, actor.ID, sessionHash, a, inspect)
	return v, status, err
}
func (h *Hub) revoke(r *http.Request, workspace, actor string) error {
	h.mu.Lock()
	defer h.mu.Unlock()
	for _, g := range h.grants {
		if (workspace == "" && g.DeviceID == r.PathValue("device_id")) || (workspace == g.WorkspaceID && g.owner == actor && g.GrantID == r.PathValue("grant_id")) {
			h.closeLocked(g, "revoked")
			h.log.InfoContext(r.Context(), "Device revoked", "event", "device.revoked", "actor_id", actor, "grant_id", g.GrantID)
			return nil
		}
	}
	return fail(404, "device_not_found")
}

type page struct {
	Items  []Device       `json:"items"`
	Page   int            `json:"page"`
	Size   int            `json:"page_size"`
	Total  int            `json:"total"`
	Counts map[string]int `json:"counts"`
}

func (h *Hub) list(r *http.Request, workspace, actor string) (page, error) {
	query, err := url.ParseQuery(r.URL.RawQuery)
	invalid := fail(400, "invalid_filter")
	if err != nil || !utf8.ValidString(query.Get("q")) {
		return page{}, invalid
	}
	for k, values := range query {
		if len(values) != 1 || !slices.Contains([]string{"page", "page_size", "status", "q"}, k) {
			return page{}, invalid
		}
	}
	p, pErr := strconv.Atoi(cmp.Or(query.Get("page"), "1"))
	n, nErr := strconv.Atoi(cmp.Or(query.Get("page_size"), "20"))
	if pErr != nil || nErr != nil {
		return page{}, invalid
	}
	status, q := query.Get("status"), strings.ToLower(strings.TrimSpace(query.Get("q")))
	counts := map[string]int{"online": 0, "busy": 0, "offline": 0, "pending": 0, "error": 0, "expired": 0, "revoked": 0, "total": 0}
	if _, ok := counts[status]; p < 1 || p > 1000000 || n < 1 || n > 100 || len([]rune(q)) > 100 || status == "total" || status != "" && !ok {
		return page{}, invalid
	}
	var items []Device
	h.mu.Lock()
	h.cleanupLocked()
	for _, g := range h.grants {
		if workspace != "" && (g.WorkspaceID != workspace || g.owner != actor) {
			continue
		}
		d := g.Device
		d.Status = h.statusLocked(g)
		counts["total"]++
		counts[d.Status]++
		if status != "" && status != d.Status {
			continue
		}
		if q != "" && !strings.Contains(strings.ToLower(fmt.Sprint(d.Name, " ", d.DeviceID, " ", d.OwnerName, " ", d.WorkspaceName, " ", d.AgentName, " ", d.Environment.OS, " ", d.Environment.Arch)), q) {
			continue
		}
		items = append(items, d)
	}
	h.mu.Unlock()
	slices.SortFunc(items, func(a, b Device) int {
		if v := b.CreatedAt.Compare(a.CreatedAt); v != 0 {
			return v
		}
		return cmp.Compare(b.DeviceID, a.DeviceID)
	})
	start := min(len(items), (p-1)*n)
	return page{append([]Device{}, items[start:min(start+n, len(items))]...), p, n, len(items), counts}, nil
}
