package controller

import (
	"bytes"
	"context"
	"encoding/json"
	jsonv2 "encoding/json/v2"
	"io"
	"net/http"
	"path"
	"slices"
	"strings"
	"time"

	"github.com/unrealm-ai/kikonow/backend/internal/manager/service"
	"github.com/unrealm-ai/kikonow/backend/internal/platform/integration"
	platform "github.com/unrealm-ai/kikonow/backend/internal/platform/service"
)

func wecomCLIPin(cfg service.HarnessConfig) (platform.RuntimeAccountPin, bool) {
	if !cfg.EmployeeResourcesAllowed() || cfg.ConfirmationOnly ||
		cfg.Mode == "task" && cfg.WorkRole != "ordinary" || cfg.Configuration.Capabilities == nil {
		return platform.RuntimeAccountPin{}, false
	}
	for _, pin := range cfg.Configuration.Capabilities.Accounts {
		if adapter, ok := platform.BusinessAdapter(pin.PluginID); ok && adapter.Provider == "wecom" &&
			pin.Source == platform.ChannelPluginSource && pin.ChannelDefault && pin.ChannelBindingID != "" {
			return pin, true
		}
	}
	return platform.RuntimeAccountPin{}, false
}

func (s *Server) prepareWecomCLI(v *service.HarnessConfig, id service.DelegationIdentity, supported bool) {
	if !supported || len(s.EngineToken) < 32 || s.Runtime == nil || s.Runtime.Channels == nil {
		return
	}
	pin, ok := wecomCLIPin(*v)
	if !ok {
		return
	}
	id.InputID = v.InputID
	// Reuse the existing signed execution identity with a provider-specific
	// signing key. Record the binding generation so the grant cannot follow a rebind.
	binding := platform.FeishuCLIBinding{ID: pin.ChannelBindingID, Generation: pin.Version, Epoch: pin.SourceRevision}
	v.WecomCLIGrant = encodeFeishuGrant(s.EngineToken+":wecom-cli", feishuCLIGrant{id, binding, time.Now().Add(65 * time.Minute).Unix()})
}

func (s *Server) wecomCLICredential(ctx context.Context, grant feishuCLIGrant) (string, bool) {
	id := grant.Identity
	cfg, _, err := s.Engines.HarnessConfig(ctx, id.EngineID, id.SessionID, id.AssignmentID, id.Generation, id.InputID)
	if err != nil {
		return "", false
	}
	pin, ok := wecomCLIPin(cfg)
	if !ok || !matchesFeishuCLIPin(pin, grant.Binding) {
		return "", false
	}
	credential, err := s.Runtime.Channels.WecomCLIBotCredential(ctx, cfg.WorkspaceID, cfg.AgentID, pin)
	return credential, err == nil
}

func (s *Server) prepareWecomOfficeRequest(w http.ResponseWriter, r *http.Request, grant feishuCLIGrant, route string, body []byte) ([]byte, string, []string, bool) {
	store, ok := s.Engines.(channelCLIHistoryStore)
	if !ok {
		feishuCLIError(w, 403, "WeCom authorization unavailable")
		return nil, "", nil, false
	}
	normalized, fields, parsed := canonicalizeWecomPayload(body)
	if !parsed && route != "/service/discovery" && route != "/remote_doc/get" && route != "/file/upload" && r.Header.Get("X-Long-Poll-TaskId") == "" {
		feishuCLIError(w, 400, "Invalid WeCom business request envelope")
		return nil, "", nil, false
	}
	var officeRefs []string
	if parsed {
		body = normalized
		officeRefs = wecomOfficeMediaRefs(fields)
	}
	if route == "/media/download" && (!parsed || len(officeRefs) == 0) {
		feishuCLIError(w, 403, "Media source not authorized. Re-query the permitted source.")
		return nil, "", nil, false
	}
	for _, ref := range officeRefs {
		if !s.wecomMediaAllowed(r.Context(), grant, ref) {
			feishuCLIError(w, 403, "Media source not authorized. Re-query the permitted source.")
			return nil, "", nil, false
		}
	}
	officeSource := route
	taskID := r.Header.Get("X-Long-Poll-TaskId")
	if route == "/task/query" {
		if taskID != "" || !parsed || jsonv2.Unmarshal(fields["taskid"], &taskID) != nil || taskID == "" {
			feishuCLIError(w, 403, "Unknown provider task")
			return nil, "", nil, false
		}
	}
	if taskID != "" {
		origin, e := store.ChannelCLIOfficeResource(r.Context(), grant.Identity, grant.Binding.ID, "poll:"+taskID)
		if e != nil || route != "/task/query" && origin != route {
			feishuCLIError(w, 403, "Provider task is not authorized")
			return nil, "", nil, false
		}
		officeSource = origin
	}
	return body, officeSource, officeRefs, true
}

func (s *Server) wecomCLIRelay(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Cache-Control", "no-store")
	raw, ok := strings.CutPrefix(r.Header.Get("Authorization"), "Bearer ")
	grant, valid := decodeFeishuGrant(s.EngineToken+":wecom-cli", raw, time.Now())
	if len(s.EngineToken) < 32 || !ok || !valid || r.Header.Get("Origin") != "" || r.Header.Get("Cookie") != "" {
		feishuCLIError(w, http.StatusUnauthorized, "WeCom CLI authorization is unavailable")
		return
	}
	if s.Engines == nil || s.Runtime == nil || s.Runtime.Channels == nil {
		feishuCLIError(w, http.StatusServiceUnavailable, "WeCom CLI authorization is unavailable")
		return
	}
	ctx := r.Context()
	credential, allowed := s.wecomCLICredential(ctx, grant)
	if !allowed {
		feishuCLIError(w, http.StatusForbidden, "The employee's WeCom binding or running turn is no longer authorized")
		return
	}
	route := strings.TrimPrefix(r.URL.EscapedPath(), "/api/internal/v1/wecom-cli")
	if !wecomRouteAllowed(r.Method, route) || r.URL.RawQuery != "" {
		feishuCLIError(w, 403, "WeCom CLI cannot access this interface")
		return
	}
	body, err := io.ReadAll(http.MaxBytesReader(w, r.Body, 100<<20))
	if err != nil {
		feishuCLIError(w, 413, "WeCom CLI request too large")
		return
	}
	a := wecomHistoryAccess(route, body)
	if a.read {
		if r.Header.Get("X-Long-Poll-TaskId") != "" {
			feishuCLIError(w, 403, "History polling requires an authorized source")
			return
		}
		var outer struct {
			Payload string `json:"payload"`
		}
		var inner map[string]json.RawMessage
		if jsonv2.Unmarshal(body, &outer) != nil || jsonv2.Unmarshal([]byte(outer.Payload), &inner) != nil {
			feishuCLIError(w, 400, "Invalid history request")
			return
		}
		normalized, err := json.Marshal(inner)
		if err != nil {
			feishuCLIError(w, 400, "Invalid history request")
			return
		}
		body, err = json.Marshal(map[string]string{"payload": string(normalized)})
		if err != nil {
			feishuCLIError(w, 400, "Invalid history request")
			return
		}
	}
	officeSource := route
	var officeRefs []string
	if !a.read {
		body, officeSource, officeRefs, ok = s.prepareWecomOfficeRequest(w, r, grant, route, body)
		if !ok {
			return
		}
	}
	chat, query, allowed := s.authorizeCLIHistory(ctx, grant, "wecom", a)
	if !allowed {
		feishuCLIError(w, 403, "Conversation history is not authorized")
		return
	}
	token, err := integration.IssueWecomCLIToken(ctx, credential)
	if err != nil {
		feishuCLIError(w, 502, "WeCom robot authorization failed")
		return
	}
	var check func([]byte) bool
	if a.read {
		check = func(result []byte) bool {
			if wecomHistoryLongTask(result) {
				return false
			}
			return s.recordCLIHistory(ctx, grant, "wecom", chat, query, result, route == "/chat/messages/list")
		}
	} else {
		check = func(result []byte) bool {
			for _, ref := range officeRefs {
				if !s.wecomMediaAllowed(ctx, grant, ref) {
					return false
				}
			}
			if _, ok := s.wecomCLICredential(ctx, grant); !ok {
				return false
			}
			resources := wecomOfficeResources(officeSource, result)
			if len(resources) == 0 {
				return true
			}
			store, ok := s.Engines.(channelCLIHistoryStore)
			return ok && store.ChannelCLIOfficeEvidence(ctx, grant.Identity, grant.Binding.ID, officeSource, resources) == nil
		}
	}
	client := &http.Client{Timeout: 60 * time.Second, CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}
	defer client.CloseIdleConnections()
	forwardWecomCLI(w, r, client, "https://qyapi.weixin.qq.com/cli"+route, token, body, check, route == "/chat/messages/list")
}

func forwardWecomCLI(w http.ResponseWriter, r *http.Request, client *http.Client, endpoint, token string, body []byte, check func([]byte) bool, redact bool) {
	out, err := http.NewRequestWithContext(r.Context(), r.Method, endpoint, bytes.NewReader(body))
	if err != nil {
		feishuCLIError(w, 502, "WeCom request unavailable")
		return
	}
	for _, k := range []string{"Content-Type", "Accept", "Range", "X-Long-Poll-TaskId"} {
		if v := r.Header.Get(k); v != "" {
			out.Header.Set(k, v)
		}
	}
	out.Header.Set("Authorization", "Bearer "+token)
	res, err := client.Do(out)
	if err != nil {
		feishuCLIError(w, 502, "WeCom request failed")
		return
	}
	defer res.Body.Close() //nolint:errcheck // Response body is checked before exposure.
	if res.StatusCode >= 300 && res.StatusCode < 400 {
		feishuCLIError(w, 502, "WeCom redirect is not supported")
		return
	}
	result, err := io.ReadAll(io.LimitReader(res.Body, (100<<20)+1))
	if err != nil || len(result) > 100<<20 {
		feishuCLIError(w, 502, "WeCom response too large or incomplete")
		return
	}
	if bytes.Contains(result, []byte(token)) {
		feishuCLIError(w, 502, "Invalid provider credential response")
		return
	}
	if check != nil && !check(result) {
		feishuCLIError(w, 403, "WeCom resource authorization changed")
		return
	}
	if redact {
		result = redactCLIHistoryResponse(result)
	}
	for _, k := range []string{"Content-Type", "Content-Disposition", "Content-Range", "Accept-Ranges"} {
		if v := res.Header.Get(k); v != "" {
			w.Header().Set(k, v)
		}
	}
	w.WriteHeader(res.StatusCode)
	_, _ = w.Write(result) //nolint:errcheck // The response has already started.
}

func wecomRouteAllowed(method, route string) bool {
	if method != "POST" && method != "GET" || !strings.HasPrefix(route, "/") || strings.ContainsAny(route, "%\\") || path.Clean(route) != route {
		return false
	}
	switch route {
	case "/service/discovery", "/remote_doc/get", "/file/upload", "/task/query":
		return true
	case "/chat/groups/list", "/chat/messages/list", "/message/files/get", "/message/send", "/message/aibot/send", "/message/aibot/sessions/list":
		return method == "POST"
	}
	family, _, _ := strings.Cut(strings.TrimPrefix(route, "/"), "/")
	return slices.Contains([]string{"calendar", "contact", "disk", "doc", "mail", "media", "meeting", "sheet", "smartpage", "smartsheet", "todo", "slide"}, family)
}
