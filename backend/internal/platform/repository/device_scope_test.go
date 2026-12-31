//go:build device_demo

package repository

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	managercontroller "github.com/unrealm-ai/kikonow/backend/internal/manager/controller"
	"github.com/unrealm-ai/kikonow/backend/internal/manager/device"
	managerrepo "github.com/unrealm-ai/kikonow/backend/internal/manager/repository"
	manager "github.com/unrealm-ai/kikonow/backend/internal/manager/service"
)

type deviceScopeFixture struct {
	workspace, owner, agent, grant string
	check                          func(context.Context) error
}

func (f *deviceScopeFixture) Binding(workspace, owner, agent string) (string, bool) {
	return f.grant, workspace == f.workspace && owner == f.owner && agent == f.agent
}

func (f *deviceScopeFixture) Available(_ context.Context, s device.Scope) []string {
	if grant, ok := f.Binding(s.WorkspaceID, s.OwnerID, s.AgentID); !ok || s.GrantID != grant {
		return nil
	}
	return []string{"device_status"}
}

func (f *deviceScopeFixture) Call(ctx context.Context, _ device.Scope, _ string, _ json.RawMessage, _ string, check func(context.Context) error) (json.RawMessage, error) {
	f.check = check
	return json.RawMessage(`{"status":"online"}`), check(ctx)
}

func TestDeviceScopeRequiresRunningDirectWebInputAndCurrentAccess(t *testing.T) {
	ctx := t.Context()
	db, svc, _, workspace, owner, agent, _ := managerFixture(t)
	store := svc.Store.(*managerrepo.Store)
	conv, err := svc.ResolveWebConversation(ctx, workspace, owner, agent)
	channelTestRequire(t, err)
	session, _, err := svc.CreateSession(ctx, workspace, owner, "device", manager.CreateSession{
		ConversationID: conv.ID, Mode: "chat", Input: &struct {
			Text string `json:"text"`
		}{Text: "检查共享的设备"},
	})
	channelTestRequire(t, err)
	running, turn := startHistoryTestTask(t, store, workspace, session.ID, *session.InitialInputID)
	id := running.DelegationIdentity
	id.InputID = running.InputID
	scope, err := store.DeviceScope(ctx, id)
	channelTestRequire(t, err)
	if scope.WorkspaceID != workspace || scope.ConversationID != conv.ID || scope.AgentID != agent ||
		scope.OwnerID != owner || scope.InputID != running.InputID || scope.TurnID != turn || scope.InputCreatedAt.IsZero() {
		t.Fatalf("incorrect device scope: %+v", scope)
	}
	for _, change := range []func(*manager.DelegationIdentity){
		func(v *manager.DelegationIdentity) { v.Generation++ },
		func(v *manager.DelegationIdentity) { v.AssignmentID = manager.NewID() },
		func(v *manager.DelegationIdentity) { v.EngineID = manager.NewID() },
		func(v *manager.DelegationIdentity) { v.InputID = manager.NewID() },
	} {
		stale := id
		change(&stale)
		if _, err = store.DeviceScope(ctx, stale); err == nil {
			t.Errorf("stale identity accepted: %+v", stale)
		}
	}

	mux := http.NewServeMux()
	server := managercontroller.Server{Service: svc, Engines: store, EngineToken: strings.Repeat("d", 32),
		ResolveModelKey: func(context.Context, string, string, manager.Configuration) (string, error) { return "fixture", nil }}
	server.Routes(mux)
	hub := &deviceScopeFixture{workspace: workspace, owner: owner, agent: agent, grant: manager.NewID()}
	server.AttachDevices(mux, hub)
	path := "/api/internal/v1/sessions/" + session.ID + "/harness-config?fixed_chat_catalog=1&generation=1&engine_id=" +
		id.EngineID + "&assignment_id=" + id.AssignmentID + "&input_id=" + id.InputID
	request := httptest.NewRequest(http.MethodGet, path, nil)
	request.Header.Set("Authorization", "Bearer "+server.EngineToken)
	response := httptest.NewRecorder()
	mux.ServeHTTP(response, request)
	var cfg manager.HarnessConfig
	channelTestRequire(t, json.Unmarshal(response.Body.Bytes(), &cfg))
	if response.Code != 200 || !cfg.ChatExecution || cfg.CapabilityToken == "" || len(cfg.Resources.Plugins) != 1 {
		t.Fatalf("missing device connection: status=%d, chat=%v, plugins=%d", response.Code, cfg.ChatExecution, len(cfg.Resources.Plugins))
	}
	plugin := cfg.Resources.Plugins[0]
	request = httptest.NewRequest(http.MethodPost, plugin.Endpoint, strings.NewReader(`{"jsonrpc":"2.0","method":"tools/call","id":1,"params":{"name":"device_status","arguments":{}}}`))
	request.Header.Set("Authorization", plugin.Headers["Authorization"])
	request.Header.Set("Content-Type", "application/json")
	request.Header.Set("Accept", "application/json, text/event-stream")
	response = httptest.NewRecorder()
	mux.ServeHTTP(response, request)
	if response.Code != 200 || !strings.Contains(response.Body.String(), "online") || hub.check == nil {
		t.Fatalf("relay failed: %d %s", response.Code, response.Body)
	}
	channelTestRequire(t, hub.check(ctx))
	reviewExec(t, db, `UPDATE platform_agents SET usage_config=jsonb_set(usage_config,'{access,deny}',
 jsonb_build_array(jsonb_build_object('channel','web','kind','user','id',$2::text))) WHERE id=$1`, agent, owner)
	if hub.check(ctx) == nil {
		t.Fatal("revoked employee access was not rechecked")
	}
	reviewExec(t, db, `UPDATE platform_agents SET usage_config=jsonb_set(usage_config,'{access,deny}','[]') WHERE id=$1`, agent)
	channelTestRequire(t, hub.check(ctx))
	_, err = svc.ControlSession(ctx, workspace, owner, session.ID, false)
	channelTestRequire(t, err)
	if hub.check(ctx) == nil {
		t.Fatal("stopped turn retained device access")
	}
}
