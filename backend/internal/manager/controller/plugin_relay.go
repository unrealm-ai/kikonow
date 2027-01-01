package controller

import (
	"context"
	"crypto/hmac"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	jsonv2 "encoding/json/v2"
	"errors"
	"io"
	"net/http"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/unrealm-ai/kikonow/backend/internal/manager/service"
	platform "github.com/unrealm-ai/kikonow/backend/internal/platform/service"
)

// Bind the internal credential to one input, connection, assignment and generation.
// A new harness configuration issues a new credential; upstream tokens never leave Backend.
func relayKey(secret, connection, input, deadline string) string {
	mac := hmac.New(sha256.New, []byte(secret))
	_, _ = mac.Write([]byte("plugin-relay:" + connection + ":" + input + ":" + deadline))
	return hex.EncodeToString(mac.Sum(nil))
}
func signRelay(secret, connection, input string, id service.DelegationIdentity) (string, error) {
	deadline := strconv.FormatInt(time.Now().Add(2*time.Hour).Unix(), 10)
	token, e := service.SignDelegation(relayKey(secret, connection, input, deadline), id)
	return input + "." + deadline + "." + token, e
}

type relayStore interface {
	service.CapabilityStore
	FinishRelayCall(context.Context, service.DelegationIdentity, string, string, string) error
}
type remoteToolCaller interface {
	CallTool(context.Context, platform.RuntimePlugin, string, json.RawMessage) (json.RawMessage, error)
}
type relayRPC struct {
	JSONRPC string          `json:"jsonrpc"`
	ID      json.RawMessage `json:"id"`
	Method  string          `json:"method"`
	Params  struct {
		Name      string          `json:"name"`
		Arguments json.RawMessage `json:"arguments"`
		Protocol  string          `json:"protocolVersion"`
	} `json:"params"`
}

func (s *Server) pluginRelay(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Cache-Control", "no-store")
	conn := r.PathValue("connection_id")
	v, input, ok := s.relayIdentity(r, conn)
	if !ok {
		http.Error(w, "unauthorized", http.StatusUnauthorized)
		return
	}
	if r.Method != "POST" {
		w.Header().Set("Allow", "POST")
		w.WriteHeader(405)
		return
	}
	store, ok := s.Engines.(relayStore)
	if !ok || s.Runtime == nil {
		http.Error(w, "unavailable", http.StatusServiceUnavailable)
		return
	}
	var rpc relayRPC
	data, e := io.ReadAll(http.MaxBytesReader(w, r.Body, 1<<20))
	if e != nil || jsonv2.Unmarshal(data, &rpc) != nil || rpc.JSONRPC != "2.0" || len(rpc.ID) > 128 {
		http.Error(w, "invalid request", 400)
		return
	}
	cfg, actor, e := s.Engines.HarnessConfig(r.Context(), v.EngineID, v.SessionID, v.AssignmentID, v.Generation, input)
	if e != nil || !cfg.EmployeeResourcesAllowed() || cfg.Configuration.Capabilities == nil {
		http.Error(w, "forbidden", http.StatusForbidden)
		return
	}
	plugin := cfg.Configuration.Capabilities.PluginForAccount(conn)
	if plugin == "" {
		http.Error(w, "forbidden", http.StatusForbidden)
		return
	}
	s.serveRelayRPC(w, r, store, v, cfg, actor, input, conn, plugin, rpc)
}
func (s *Server) relayIdentity(r *http.Request, conn string) (service.DelegationIdentity, string, bool) {
	token, ok := strings.CutPrefix(r.Header.Get("Authorization"), "Bearer ")
	parts := strings.SplitN(token, ".", 3)
	if !ok || len(parts) != 3 || len(s.EngineToken) < 32 || !service.ValidID(conn) || !service.ValidID(parts[0]) || r.Header.Get("Cookie") != "" || r.Header.Get("Origin") != "" {
		return service.DelegationIdentity{}, "", false
	}
	expires, e := strconv.ParseInt(parts[1], 10, 64)
	v, e2 := service.VerifyDelegation(relayKey(s.EngineToken, conn, parts[0], parts[1]), parts[2])
	if e != nil || e2 != nil || time.Now().Unix() >= expires {
		return service.DelegationIdentity{}, "", false
	}
	return v, parts[0], true
}

type relayToolWindowChecker interface {
	TurnAcceptsToolCalls(context.Context, service.DelegationIdentity, string) (bool, error)
}

func (s *Server) serveRelayRPC(w http.ResponseWriter, r *http.Request, store relayStore, v service.DelegationIdentity, cfg service.HarnessConfig, actor, input, conn, plugin string, rpc relayRPC) {
	ctx := cfg.ExecutionContext(r.Context())
	w.Header().Set("Content-Type", "application/json")
	send := func(value any) {
		//nolint:errcheck // The caller may disconnect after the upstream outcome was recorded.
		_ = json.NewEncoder(w).Encode(map[string]any{"jsonrpc": "2.0", "id": rpc.ID, "result": value})
	}
	fail := func(code int, message string) {
		//nolint:errcheck // The caller may disconnect after the upstream outcome was recorded.
		_ = json.NewEncoder(w).Encode(map[string]any{"jsonrpc": "2.0", "id": rpc.ID, "error": map[string]any{"code": code, "message": message}})
	}
	switch rpc.Method {
	case "initialize":
		version := rpc.Params.Protocol
		switch version {
		case "2024-11-05", "2025-03-26", "2025-06-18", "2025-11-25":
		default:
			version = "2025-03-26"
		}
		send(map[string]any{"protocolVersion": version, "serverInfo": map[string]string{"name": "kiko-plugin-connection", "version": "1"}, "capabilities": map[string]any{"tools": map[string]any{}}})
		return
	case "notifications/initialized", "notifications/cancelled":
		w.WriteHeader(202)
		return
	case "ping":
		send(map[string]any{})
		return
	case "tools/list", "tools/call":
	default:
		fail(-32601, "Unsupported MCP method")
		return
	}
	if rpc.Method == "tools/call" && !verifyRelayToolWindow(ctx, store, v, input) {
		fail(-32001, "Execution window closed")
		return
	}
	resources, current, e := s.resolveRelayPlugin(ctx, cfg, actor, conn, plugin, rpc.Method)
	if e != nil {
		fail(-32001, "Connection unavailable")
		return
	}
	if rpc.Method == "tools/list" {
		list := []map[string]any{}
		for _, tool := range current.Tools {
			list = append(list, map[string]any{"name": tool.Name, "description": tool.Description, "inputSchema": tool.InputSchema})
		}
		send(map[string]any{"tools": list})
		return
	}
	if len(rpc.ID) == 0 || len(rpc.Params.Name) == 0 || len(rpc.Params.Name) > 200 {
		fail(-32602, "Invalid tool call")
		return
	}
	reason := "capability_forbidden"
	if slices.Contains(resources.Problems, "plugin_probe_failed:"+plugin) {
		reason = "plugin_probe_failed"
	}
	call := relayAuditCall(conn, plugin, actor, input, reason, rpc, current)
	caller, ok := s.Runtime.Plugins.Probe.(remoteToolCaller)
	if !ok {
		fail(-32000, "Transport unavailable")
		return
	}
	if e = store.RecordCapabilityCall(ctx, v, call); e != nil {
		fail(-32001, "Execution window closed")
		return
	}
	if reason == "plugin_probe_failed" && call.Status != "authorized" {
		fail(-32000, "Unable to verify upstream tools; retry the read")
		return
	}
	if call.Status != "authorized" {
		fail(-32001, "Tool not authorized")
		return
	}
	result, status, errorCode, message, e := s.invokeRelayTool(ctx, cfg, caller, current, call.Tool, rpc.Params.Arguments)
	// The remote call is over even if the model disconnected. Record its
	// result independently, without retrying any external operation.
	finishCtx, cancel := context.WithTimeout(context.WithoutCancel(ctx), 2*time.Second)
	defer cancel()
	if finishErr := finishRelayCallWithRetry(finishCtx, store, v, call.ID, status, errorCode); finishErr != nil {
		if s.Logger != nil {
			s.Logger.ErrorContext(finishCtx, "Remote MCP tool outcome could not be recorded", "event", "mcp.call_receipt_failed", "call_id", call.ID, "session_id", v.SessionID, "plugin_id", plugin, "tool", call.Tool, "outcome", status, "error_code", errorCode)
		}
		fail(-32000, "Remote outcome could not be recorded")
		return
	}
	if status != "succeeded" && s.Logger != nil {
		s.Logger.WarnContext(finishCtx, "Remote MCP tool failed", "event", "mcp.call_failed", "call_id", call.ID, "session_id", v.SessionID, "plugin_id", plugin, "tool", call.Tool, "outcome", status, "error_code", errorCode)
	}
	if e != nil {
		// JSON-RPC failure is still a real tool error, not a successful tool result.
		//nolint:errcheck // The caller may disconnect after the upstream outcome was recorded.
		_ = json.NewEncoder(w).Encode(map[string]any{"jsonrpc": "2.0", "id": rpc.ID, "error": map[string]any{
			"code": -32000, "message": errorCode + ": " + message + " (outcome: " + status + ")",
			"data": map[string]string{"error_code": errorCode, "outcome": status},
		}})
		return
	}
	send(result)
}

func verifyRelayToolWindow(ctx context.Context, store relayStore, v service.DelegationIdentity, input string) bool {
	if checker, ok := store.(relayToolWindowChecker); ok {
		open, err := checker.TurnAcceptsToolCalls(ctx, v, input)
		return err == nil && open
	}
	_, _, active, err := store.CapabilityContext(ctx, v)
	return err == nil && active == input
}

func (s *Server) resolveRelayPlugin(ctx context.Context, cfg service.HarnessConfig, actor, conn, plugin, method string) (platform.RuntimeResources, platform.RuntimePlugin, error) {
	if method == "tools/list" && cfg.Mode == "chat" && cfg.ChatCatalogGroup {
		ctx = platform.WithGroupToolCatalog(ctx)
	}
	// Use persisted validated tool catalog instead of executing a live external
	// MCP tools/list probe before every single tools/call; unvalidated connectors
	// still probe live inside ResolveInvocation, which retrieves real credentials.
	var resources platform.RuntimeResources
	var err error
	if method == "tools/call" {
		resources, err = s.Runtime.ResolveInvocation(ctx, cfg.WorkspaceID, actor, cfg.AgentID, cfg.Configuration.Capabilities.ForPlugin(plugin), cfg.SessionID)
	} else {
		resources, err = s.Runtime.Resolve(ctx, cfg.WorkspaceID, actor, cfg.AgentID, cfg.Configuration.Capabilities.ForPlugin(plugin), cfg.SessionID, false)
	}
	if err != nil {
		return resources, platform.RuntimePlugin{}, err
	}
	for _, p := range resources.Plugins {
		if p.AccountID == conn {
			return resources, p, nil
		}
	}
	return resources, platform.RuntimePlugin{}, nil
}

func (s *Server) invokeRelayTool(ctx context.Context, cfg service.HarnessConfig, caller remoteToolCaller, current platform.RuntimePlugin, tool string, rawArgs json.RawMessage) (json.RawMessage, string, string, string, error) {
	args := rawArgs
	if len(args) == 0 {
		args = json.RawMessage("{}")
	}
	var result json.RawMessage
	var err error
	if current.PluginID == platform.CatalogID("plugin", "github") && tool == platform.GitHubPushCommit {
		result, err = s.callGitHubPush(ctx, cfg, current, args)
	} else if platform.IsWechatDraftPlugin(current.PluginID) {
		result, err = s.callWechatDraft(ctx, cfg, current, tool, args)
	} else {
		result, err = caller.CallTool(ctx, current, tool, args)
	}
	var outcome struct {
		Error bool `json:"isError"`
	}
	if err == nil && (len(result) == 0 || string(result) == "null" || json.Unmarshal(result, &outcome) != nil) {
		err = platform.Fail("mcp_protocol_error", 502, "Invalid MCP tool result")
	}
	status, errorCode, message := "succeeded", "", ""
	if err != nil {
		status, errorCode, message = relayFailure(current, tool, err)
		if status == "unknown" {
			message += "; verify the original outcome before any retry"
		}
	} else if outcome.Error {
		status, errorCode = "failed", "mcp_upstream_tool_error"
	}
	return result, status, errorCode, message, err
}

func finishRelayCallWithRetry(ctx context.Context, store relayStore, v service.DelegationIdentity, callID, status, errorCode string) error {
	var finishErr error
	for attempt, delay := range []time.Duration{0, 50 * time.Millisecond, 150 * time.Millisecond} {
		if attempt > 0 {
			timer := time.NewTimer(delay)
			select {
			case <-ctx.Done():
				timer.Stop()
			case <-timer.C:
			}
		}
		finishErr = store.FinishRelayCall(ctx, v, callID, status, errorCode)
		if finishErr == nil {
			return nil
		}
		if conflict, ok := errors.AsType[*service.Error](finishErr); ok && conflict.Status == 409 {
			return finishErr
		}
	}
	return finishErr
}

// Categorize only locally generated, sanitized errors. Never forward arbitrary
// upstream bodies or credentials. Unknown/unannotated tools may have written.
func relayFailure(plugin platform.RuntimePlugin, tool string, cause error) (status, code, message string) {
	status, code, message = "unknown", "mcp_upstream_error", "Upstream tool outcome unavailable"
	if _, ok := errors.AsType[*platform.MCPNotDispatched](cause); plugin.ReadOnlyTool(tool) || ok {
		status = "failed"
	}
	if err, ok := errors.AsType[*platform.Error](cause); ok {
		switch err.Code {
		case "mcp_auth_failed":
			return "failed", err.Code, "Upstream authentication or permission denied"
		case "mcp_network_error":
			return status, err.Code, "Upstream network, timeout or endpoint policy error"
		case "mcp_protocol_error":
			return status, err.Code, "Invalid or oversized upstream MCP response"
		case "mcp_upstream_http_error", "mcp_upstream_rpc_error":
			return status, err.Code, err.Message
		case "mcp_unavailable":
			return status, err.Code, "Upstream service unavailable"
		}
	}
	return
}

func relayAuditCall(conn, plugin, actor, input, reason string, rpc relayRPC, current platform.RuntimePlugin) service.CapabilityCall {
	call := service.CapabilityCall{ID: service.NewID(), NativeID: "relay:" + conn + ":" + string(rpc.ID), InputID: input, Tool: rpc.Params.Name, PluginID: plugin, Status: "denied", ErrorCode: &reason, Actor: actor, Source: current.Source, SourceRevision: current.SourceRevision}
	for _, tool := range current.Tools {
		if tool.Name == call.Tool {
			call.Status = "authorized"
			call.ErrorCode = nil
			call.VersionID = &current.VersionID
			call.AccountID = &current.AccountID
			if current.Source == platform.ChannelPluginSource {
				call.AccountID = &current.ChannelBindingID
			}
			call.AccountVersion = &current.AccountVersion
			call.SchemaDigest = &tool.SchemaDigest
			break
		}
	}
	return call
}
