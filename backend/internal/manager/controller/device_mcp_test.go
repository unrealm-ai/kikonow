//go:build device_demo

package controller

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"reflect"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/unrealm-ai/kikonow/backend/internal/manager/device"
	"github.com/unrealm-ai/kikonow/backend/internal/manager/service"
	platform "github.com/unrealm-ai/kikonow/backend/internal/platform/service"
)

type deviceMCPFixture struct {
	service.EngineStore
	server    *Server
	mux       *http.ServeMux
	id        service.DelegationIdentity
	scope     device.Scope
	grant     string
	plugin    platform.RuntimePlugin
	available []string
	calls     int
	check     func(context.Context) error
	tool      string
	key       string
	args      json.RawMessage
}

func (f *deviceMCPFixture) DeviceScope(ctx context.Context, id service.DelegationIdentity) (device.Scope, error) {
	if id != f.id {
		return device.Scope{}, errors.New("assignment superseded")
	}
	return f.scope, ctx.Err()
}

func (f *deviceMCPFixture) Binding(workspace, owner, agent string) (string, bool) {
	return f.grant, f.grant != "" && f.scope.WorkspaceID == workspace && f.scope.OwnerID == owner && f.scope.AgentID == agent
}

func (f *deviceMCPFixture) Available(_ context.Context, s device.Scope) []string {
	if grant, ok := f.Binding(s.WorkspaceID, s.OwnerID, s.AgentID); !ok || s.GrantID != grant {
		return nil
	}
	if f.available != nil {
		return f.available
	}
	return []string{"device_status", "device_operation_status", "device_read_text", "device_create_text", "device_run_action", "device_window_snapshot", "device_press", "device_set_text"}
}

func (f *deviceMCPFixture) Call(ctx context.Context, scope device.Scope, name string, args json.RawMessage, key string, check func(context.Context) error) (json.RawMessage, error) {
	f.calls++
	want := f.scope
	want.GrantID = f.grant
	if scope != want {
		return nil, errors.New("untrusted call scope")
	}
	f.check, f.tool, f.key, f.args = check, name, key, args
	return json.RawMessage(`{"status":"success"}`), check(ctx)
}

func (f *deviceMCPFixture) config() service.HarnessConfig {
	return service.HarnessConfig{WorkspaceID: f.scope.WorkspaceID, ConversationID: f.scope.ConversationID,
		SessionID: f.scope.SessionID, AgentID: f.scope.AgentID, InputID: f.id.InputID,
		Mode: "chat", ChatExecution: true, FixedChatCatalog: true, ChatCatalogPrivate: true}
}

func (f *deviceMCPFixture) project(ctx context.Context, cfg *service.HarnessConfig) {
	id := f.id
	id.InputID = ""
	f.server.deviceResources(ctx, f.scope.OwnerID, id, cfg)
}

func newDeviceMCPFixture(t *testing.T) *deviceMCPFixture {
	t.Helper()
	id := service.DelegationIdentity{EngineID: service.NewID(), SessionID: service.NewID(), AssignmentID: service.NewID(), Generation: 3, InputID: service.NewID()}
	f := &deviceMCPFixture{id: id, grant: service.NewID(), mux: http.NewServeMux(),
		scope: device.Scope{WorkspaceID: service.NewID(), AgentID: service.NewID(), OwnerID: service.NewID(), ConversationID: service.NewID(),
			TurnID: service.NewID(), SessionID: id.SessionID, AssignmentID: id.AssignmentID, Generation: id.Generation, InputID: id.InputID, InputCreatedAt: time.Now()}}
	f.server = &Server{EngineToken: strings.Repeat("s", 32), Engines: f}
	f.server.Routes(f.mux)
	f.server.AttachDevices(f.mux, f)
	cfg := f.config()
	f.project(t.Context(), &cfg)
	if cfg.CapabilityToken == "" || len(cfg.Resources.Plugins) != 1 {
		t.Fatal("missing turn credentials")
	}
	f.plugin = cfg.Resources.Plugins[0]
	return f
}

func (f *deviceMCPFixture) request(body string, changes ...func(*http.Request)) *httptest.ResponseRecorder {
	r := httptest.NewRequest(http.MethodPost, f.plugin.Endpoint, strings.NewReader(body))
	r.Header.Set("Content-Type", "application/json")
	r.Header.Set("Accept", "application/json, text/event-stream")
	r.Header.Set("Mcp-Protocol-Version", "2025-11-25")
	r.Header.Set("Authorization", f.plugin.Headers["Authorization"])
	for _, change := range changes {
		change(r)
	}
	w := httptest.NewRecorder()
	f.mux.ServeHTTP(w, r)
	return w
}

func deviceRPC(name, arguments string) string {
	return fmt.Sprintf(`{"jsonrpc":"2.0","id":1,"method":"tools/call","params":{"name":%q,"arguments":%s}}`, name, arguments)
}

const deviceListRPC = `{"jsonrpc":"2.0","method":"tools/list","id":1}`

func (f *deviceMCPFixture) verifyCatalogue(t *testing.T, projected []platform.MCPTool) {
	t.Helper()
	response := f.request(deviceListRPC)
	var rpc struct {
		Result struct {
			Tools []struct {
				Name        string
				Description string
				InputSchema map[string]any
			}
		}
	}
	if response.Code != 200 || json.Unmarshal(response.Body.Bytes(), &rpc) != nil || len(rpc.Result.Tools) != len(projected) {
		t.Fatalf("device catalogue: %d %s", response.Code, response.Body)
	}
	for _, item := range rpc.Result.Tools {
		i := slices.IndexFunc(projected, func(tool platform.MCPTool) bool { return tool.Name == item.Name })
		var schema map[string]any
		if i < 0 || item.Description != projected[i].Description || json.Unmarshal(projected[i].InputSchema, &schema) != nil || !reflect.DeepEqual(schema, item.InputSchema) {
			t.Fatalf("device projection and MCP discovery diverged for %s", item.Name)
		}
	}
}

func TestDeviceMCPToolsAndArgumentBoundaries(t *testing.T) {
	f := newDeviceMCPFixture(t)
	if len(f.plugin.Tools) != 8 {
		t.Fatal("missing device tools")
	}
	f.verifyCatalogue(t, f.plugin.Tools)
	for _, test := range []struct{ tool, args, key string }{
		{"device_status", `{}`, ""},
		{"device_read_text", `{"path":"目录/a.txt"}`, ""},
		{"device_create_text", `{"path":"b.txt","text":"新内容","request_key":"write_1"}`, "write_1"},
		{"device_run_action", `{"action":"count-lines","path":"a.txt","request_key":"wc-1"}`, "wc-1"},
		{"device_window_snapshot", `{}`, ""},
		{"device_set_text", `{"snapshot_id":"s","element_id":"e","text":"值","request_key":"set.1"}`, "set.1"},
		{"device_press", `{"snapshot_id":"s","element_id":"e","request_key":"press"}`, "press"},
		{"device_operation_status", `{"request_key":"press"}`, "press"},
	} {
		before := f.calls
		w := f.request(deviceRPC(test.tool, test.args))
		if w.Code != 200 || !strings.Contains(w.Body.String(), "success") || f.calls != before+1 || f.tool != test.tool ||
			f.key != test.key || strings.Contains(string(f.args), "request_key") || !strings.HasPrefix(string(f.args), "{") {
			t.Fatalf("%s: %d %s (payload %s)", test.tool, w.Code, w.Body, f.args)
		}
	}
	for _, body := range []string{
		deviceRPC("unknown", `{}`),
		deviceRPC("device_status", `null`),
		deviceRPC("device_window_snapshot", `[]`),
		deviceRPC("device_status", `{"workspace_id":"spoof"}`),
		deviceRPC("device_read_text", `{"path":"a","path":"b"}`),
		deviceRPC("device_read_text", `{"path":"/etc/file"}`),
		deviceRPC("device_read_text", `{"path":"x/../y"}`),
		deviceRPC("device_read_text", `{"path":"x//y"}`),
		deviceRPC("device_read_text", `{"path":"x\\y"}`),
		deviceRPC("device_read_text", `{"path":"x\u0000y"}`),
		deviceRPC("device_read_text", `{"path":"`+strings.Repeat("界", 86)+`"}`),
		deviceRPC("device_run_action", `{"path":"a","action":"bash","request_key":"1"}`),
		deviceRPC("device_run_action", `{"path":"a","action":"count-lines","request_key":"1","command":"pwd"}`),
		deviceRPC("device_create_text", `{"path":"a","text":"new"}`),
		deviceRPC("device_create_text", `{"path":"a","text":42,"request_key":"1"}`),
		deviceRPC("device_create_text", `{"path":"a","text":"`+strings.Repeat("界", 11000)+`","request_key":"1"}`),
		deviceRPC("device_create_text", `{"path":"a","text":"\u0000","request_key":"1"}`),
		deviceRPC("device_press", `{"snapshot_id":"s","element_id":"e","request_key":"bad key"}`),
		deviceRPC("device_set_text", `{"snapshot_id":"s","element_id":"e","text":"`+strings.Repeat("界", 1400)+`","request_key":"1"}`),
		`{"jsonrpc":"2.0","method":"tools/call","params":{"name":"device_status","arguments":{}}}`,
		"[" + deviceRPC("device_status", `{}`) + "]",
	} {
		before := f.calls
		w := f.request(body)
		if f.calls != before || strings.Contains(w.Body.String(), "success") {
			t.Errorf("invalid call dispatched: %.150s", body)
		}
	}
}

func TestDeviceMCPRevocationAndIsolation(t *testing.T) {
	f := newDeviceMCPFixture(t)
	for _, mutate := range []func(*service.HarnessConfig){
		func(v *service.HarnessConfig) { v.Mode = "task" },
		func(v *service.HarnessConfig) { v.ReportOnly = true },
		func(v *service.HarnessConfig) { v.ConfirmationOnly = true },
		func(v *service.HarnessConfig) { v.FixedChatCatalog = false },
		func(v *service.HarnessConfig) { v.ChatCatalogChannel = true },
		func(v *service.HarnessConfig) { v.ChatCatalogGroup = true },
		func(v *service.HarnessConfig) { v.ChatExecution = false },
		func(v *service.HarnessConfig) { v.AgentID = service.NewID() },
		func(v *service.HarnessConfig) { v.ConversationID = service.NewID() },
		func(v *service.HarnessConfig) { v.InputID = service.NewID() },
	} {
		cfg := f.config()
		mutate(&cfg)
		f.project(t.Context(), &cfg)
		if cfg.CapabilityToken != "" || len(cfg.Resources.Plugins) > 0 {
			t.Fatal("device authority escaped direct chat")
		}
	}
	body := deviceRPC("device_status", `{}`)
	for _, change := range []func(*http.Request){
		func(r *http.Request) { r.Header.Set("Cookie", "browser") },
		func(r *http.Request) { r.Header.Set("Origin", "http://localhost") },
		func(r *http.Request) { r.Header.Add("Authorization", "second") },
		func(r *http.Request) { r.Header.Set("Authorization", "Bearer "+f.server.EngineToken) },
		func(r *http.Request) { r.URL.Path = deviceRelayPath + service.NewID() },
		func(r *http.Request) { r.URL.RawQuery = "input_id=spoof" },
	} {
		if w := f.request(body, change); w.Code != 401 || f.calls != 0 {
			t.Fatalf("invalid credentials accepted: %d", w.Code)
		}
	}
	if w := f.request(body); w.Code != 200 || f.calls != 1 {
		t.Fatalf("missing initial call: %d", w.Code)
	}
	f.id.Generation++
	if w := f.request(body); w.Code != 403 || f.check(t.Context()) == nil {
		t.Fatal("assignment change did not close both admission and renewal")
	}
	f.id.Generation--
	f.scope.TurnID = service.NewID()
	if w := f.request(body); w.Code != 403 || f.check(t.Context()) == nil {
		t.Fatal("ticket crossed turn boundary")
	}
	f = newDeviceMCPFixture(t)
	f.grant = service.NewID()
	if w := f.request(body); w.Code != 403 || f.calls != 0 {
		t.Fatal("old ticket was redirected to a new device")
	}
	f.grant = ""
	cfg := f.config()
	cfg.CapabilityToken = "existing"
	cfg.Resources.Plugins = []platform.RuntimePlugin{{PluginID: "existing"}}
	f.project(t.Context(), &cfg)
	if len(cfg.Resources.Plugins) != 1 || cfg.Resources.Plugins[0].PluginID != "existing" || cfg.CapabilityToken != "existing" {
		t.Fatal("a disconnected device changed an ordinary user plugin")
	}
}

func TestDeviceMCPCatalogueMatchesCurrentPermissions(t *testing.T) {
	f := newDeviceMCPFixture(t)
	for _, permissions := range [][]string{
		{"device_status", "device_read_text", "device_operation_status"},
		{"device_status", "device_window_snapshot", "device_operation_status", "device_press", "device_set_text"},
		{"device_status", "device_create_text", "device_operation_status", "device_run_action"},
	} {
		f.available = permissions
		cfg := f.config()
		f.project(t.Context(), &cfg)
		if len(cfg.Resources.Plugins) != 1 || len(cfg.Resources.Plugins[0].Tools) != len(permissions) {
			t.Fatal("projection did not follow the grant")
		}
		f.verifyCatalogue(t, cfg.Resources.Plugins[0].Tools)
		for _, tool := range cfg.Resources.Plugins[0].Tools {
			if !slices.Contains(permissions, tool.Name) {
				t.Fatalf("unexpected device tool %s", tool.Name)
			}
		}
		before := f.calls
		w := f.request(deviceRPC("device_read_text", `{"path":"file.txt"}`))
		if slices.Contains(permissions, "device_read_text") {
			if f.calls != before+1 || !strings.Contains(w.Body.String(), "success") {
				t.Fatal("granted device tool was blocked")
			}
		} else if f.calls != before || !strings.Contains(w.Body.String(), "capability_forbidden") {
			t.Fatal("ungranted device tool reached the dispatcher")
		}
	}
	f.available = []string{}
	cfg := f.config()
	f.project(t.Context(), &cfg)
	if len(cfg.Resources.Plugins) != 0 || cfg.CapabilityToken != "" || f.request(deviceListRPC).Code != 403 {
		t.Fatal("expired session retained tools or credentials")
	}
}
