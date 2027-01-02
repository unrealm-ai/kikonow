//go:build device_demo

package controller

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"slices"
	"strings"
	"time"
	"unicode"
	"unicode/utf8"

	sdk "github.com/modelcontextprotocol/go-sdk/mcp"
	"github.com/unrealm-ai/kikonow/backend/internal/manager/device"
	"github.com/unrealm-ai/kikonow/backend/internal/manager/service"
	platform "github.com/unrealm-ai/kikonow/backend/internal/platform/service"
	toolcontract "github.com/unrealm-ai/kikonow/contracts/mcp"
)

const deviceRelayPath = "/mcp/plugin-connections/device-bridge/"

type deviceDispatcher interface {
	Binding(workspace, owner, agent string) (string, bool)
	Available(context.Context, device.Scope) []string
	Call(context.Context, device.Scope, string, json.RawMessage, string, func(context.Context) error) (json.RawMessage, error)
}

type deviceScopeStore interface {
	DeviceScope(context.Context, service.DelegationIdentity) (device.Scope, error)
}

type deviceRelay struct {
	server *Server
	store  deviceScopeStore
	hub    deviceDispatcher
	tools  []platform.MCPTool
	mcp    http.Handler
}

type deviceCallContext struct {
	scope device.Scope
	tools []string
	check func(context.Context) error
}

type deviceCallKey struct{}

// AttachDevices adds an internal, turn-scoped MCP connection. The normal
// employee plugin catalogue and its account credentials remain untouched.
func (s *Server) AttachDevices(mux *http.ServeMux, hub deviceDispatcher) {
	store, ok := s.Engines.(deviceScopeStore)
	if !ok || len(s.EngineToken) < 32 || hub == nil {
		return
	}
	relay := &deviceRelay{server: s, store: store, hub: hub}
	server := sdk.NewServer(&sdk.Implementation{Name: "kiko-device", Version: "1.0.0"}, nil)
	for _, name := range []string{"device_status", "device_read_text", "device_create_text", "device_run_action",
		"device_window_snapshot", "device_set_text", "device_press", "device_operation_status"} {
		spec, err := toolcontract.Load(name, false)
		if err != nil {
			panic(err) // Invalid embedded contract.
		}
		digest := sha256.Sum256(spec.InputSchema)
		relay.tools = append(relay.tools, platform.MCPTool{Name: name, Description: spec.Description,
			InputSchema: spec.InputSchema, SchemaDigest: hex.EncodeToString(digest[:])})
		// Typed SDK handlers validate against the same schema sent to the Engine.
		sdk.AddTool(server, &sdk.Tool{Name: name, Description: spec.Description, InputSchema: spec.InputSchema},
			func(ctx context.Context, _ *sdk.CallToolRequest, args map[string]string) (*sdk.CallToolResult, any, error) {
				return relay.call(ctx, name, args), nil, nil
			})
	}
	server.AddReceivingMiddleware(filterDeviceTools)
	relay.mcp = sdk.NewStreamableHTTPHandler(func(*http.Request) *sdk.Server { return server },
		&sdk.StreamableHTTPOptions{Stateless: true, JSONResponse: true})
	mux.Handle("POST "+deviceRelayPath+"{grant_id}", relay)
	s.deviceResources = relay.project
}

// The SDK allocates a new list for each request. Filter that response without
// mutating shared server registrations or retaining any user's permissions.
func filterDeviceTools(next sdk.MethodHandler) sdk.MethodHandler {
	return func(ctx context.Context, method string, req sdk.Request) (sdk.Result, error) {
		result, err := next(ctx, method, req)
		if list, ok := result.(*sdk.ListToolsResult); ok && list != nil {
			call, _ := ctx.Value(deviceCallKey{}).(deviceCallContext)
			list.Tools = slices.DeleteFunc(list.Tools, func(tool *sdk.Tool) bool {
				return !slices.Contains(call.tools, tool.Name)
			})
		}
		return result, err
	}
}

func (d *deviceRelay) key(grant, turn string) string {
	return d.server.EngineToken + "/device/" + grant + "/" + turn
}

func (d *deviceRelay) project(ctx context.Context, actor string, id service.DelegationIdentity, v *service.HarnessConfig) {
	if v.Mode != "chat" || v.ReportOnly || !v.FixedChatCatalog || !v.ChatCatalogPrivate || !v.EmployeeResourcesAllowed() ||
		v.ChatCatalogChannel || v.ChatCatalogGroup || v.CardBoundaryCorrection || v.TaskID != "" || v.TaskSpaceID != "" ||
		v.ConversationID == "" || !service.ValidID(v.InputID) {
		return
	}
	grant, bound := d.hub.Binding(v.WorkspaceID, actor, v.AgentID)
	if !bound || !service.ValidID(grant) {
		return
	}
	// A device lookup failure must never fail a chat configuration.
	ctx, cancel := context.WithTimeout(ctx, time.Second)
	defer cancel()
	root := id
	root.InputID = v.InputID
	scope, err := d.store.DeviceScope(ctx, root)
	if err != nil || scope.WorkspaceID != v.WorkspaceID || scope.OwnerID != actor || scope.AgentID != v.AgentID ||
		scope.ConversationID != v.ConversationID || !service.ValidID(scope.TurnID) {
		return
	}
	scope.GrantID = grant
	names := d.hub.Available(ctx, scope)
	if len(names) == 0 {
		return
	}
	tools := slices.DeleteFunc(slices.Clone(d.tools), func(tool platform.MCPTool) bool { return !slices.Contains(names, tool.Name) })
	token, err := service.SignDelegation(d.key(grant, scope.TurnID), root)
	if err != nil {
		return
	}
	if v.CapabilityToken == "" {
		capability, err := service.SignChatCapability(d.server.EngineToken, v.InputID, id)
		if err != nil {
			return
		}
		v.CapabilityToken = capability
	}
	v.Resources.Plugins = append(v.Resources.Plugins, platform.RuntimePlugin{
		PluginID: "device", AccountID: grant, Endpoint: deviceRelayPath + grant, Tools: tools,
		Headers: map[string]string{"Authorization": "Bearer " + scope.TurnID + "." + token},
	})
}

func (d *deviceRelay) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Cache-Control", "no-store")
	grant := r.PathValue("grant_id")
	raw, bearer := strings.CutPrefix(r.Header.Get("Authorization"), "Bearer ")
	turn, token, _ := strings.Cut(raw, ".")
	if !bearer || len(r.Header.Values("Authorization")) != 1 || len(r.Header.Values("Origin")) != 0 ||
		len(r.Header.Values("Cookie")) != 0 || r.URL.RawQuery != "" || !service.ValidID(grant) || !service.ValidID(turn) {
		w.WriteHeader(http.StatusUnauthorized)
		return
	}
	id, err := service.VerifyDelegation(d.key(grant, turn), token)
	if err != nil || !service.ValidID(id.InputID) {
		w.WriteHeader(http.StatusUnauthorized)
		return
	}
	data, err := io.ReadAll(http.MaxBytesReader(w, r.Body, 256<<10))
	if err != nil || !validDeviceRPC(data) {
		w.WriteHeader(http.StatusBadRequest)
		return
	}
	ctx, cancel := context.WithTimeout(r.Context(), 12*time.Second)
	defer cancel()
	scope, err := d.store.DeviceScope(ctx, id)
	if err != nil || scope.TurnID != turn {
		w.WriteHeader(http.StatusForbidden)
		return
	}
	bound := scope
	bound.GrantID = grant
	names := d.hub.Available(ctx, bound)
	if len(names) == 0 {
		w.WriteHeader(http.StatusForbidden)
		return
	}
	call := deviceCallContext{scope: bound, tools: names, check: func(ctx context.Context) error {
		live, err := d.store.DeviceScope(ctx, id)
		if err != nil || live != scope {
			return &device.Error{Status: 403, Code: "execution_window_closed"}
		}
		return nil
	}}
	r.Body = io.NopCloser(bytes.NewReader(data))
	d.mcp.ServeHTTP(w, r.WithContext(context.WithValue(ctx, deviceCallKey{}, call)))
}

func validDeviceRPC(data []byte) bool {
	var rpc relayRPC
	if !utf8.Valid(data) || uniqueKeys(json.NewDecoder(bytes.NewReader(data)), 0) != nil ||
		json.Unmarshal(data, &rpc) != nil || rpc.JSONRPC != "2.0" || len(rpc.ID) > 128 {
		return false
	}
	if rpc.Method != "tools/call" {
		return true
	}
	// The SDK accepts null as an empty input. Device tools explicitly require
	// an object and a request ID, even when no parameters are needed.
	return len(rpc.ID) > 0 && string(rpc.ID) != "null" && len(rpc.Params.Arguments) > 0 && rpc.Params.Arguments[0] == '{'
}

func (d *deviceRelay) call(ctx context.Context, name string, args map[string]string) *sdk.CallToolResult {
	result := func(text string, failed bool) *sdk.CallToolResult {
		return &sdk.CallToolResult{IsError: failed, Content: []sdk.Content{&sdk.TextContent{Text: text}}}
	}
	call, ok := ctx.Value(deviceCallKey{}).(deviceCallContext)
	if !ok || !slices.Contains(call.tools, name) {
		return result("capability_forbidden", true)
	}
	if !validDeviceArgs(name, args) {
		return result("invalid_device_arguments", true)
	}
	key := args["request_key"]
	delete(args, "request_key")
	data, err := json.Marshal(args)
	if err != nil {
		return result("invalid_device_arguments", true)
	}
	out, err := d.hub.Call(ctx, call.scope, name, data, key, call.check)
	if err == nil {
		return result(string(out), false)
	}
	var failure *device.Error
	if errors.As(err, &failure) {
		return result(failure.Code, true)
	}
	return result("device_unavailable", true)
}

// The schema limits characters. Also enforce the Swift executor's byte and
// path component limits here so invalid operations never reach the device.
func validDeviceArgs(name string, args map[string]string) bool {
	text := args["text"]
	if strings.ContainsRune(text, 0) || len(text) > 32<<10 || name == "device_set_text" && len(text) > 4096 {
		return false
	}
	for _, key := range []string{"snapshot_id", "element_id"} {
		if id := args[key]; len(id) > 128 || strings.IndexFunc(id, unicode.IsControl) >= 0 {
			return false
		}
	}
	path, present := args["path"]
	if !present {
		return true
	}
	if len(path) > 1024 || strings.Contains(path, "\\") || strings.IndexFunc(path, unicode.IsControl) >= 0 || strings.Count(path, "/") >= 32 {
		return false
	}
	for part := range strings.SplitSeq(path, "/") {
		if len(part) == 0 || len(part) > 255 || part == "." || part == ".." {
			return false
		}
	}
	return true
}
