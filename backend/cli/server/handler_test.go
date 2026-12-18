package server

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"net"
	"net/http"
	"net/http/httptest"
	"slices"
	"strings"
	"testing"
	"time"

	cliclient "github.com/unrealm-ai/kikoteam/backend/cli/client"
	platformmcp "github.com/unrealm-ai/kikoteam/backend/internal/manager/mcp/platform"
	manager "github.com/unrealm-ai/kikoteam/backend/internal/manager/service"
	"github.com/unrealm-ai/kikoteam/backend/internal/platform/imagegen"
	platform "github.com/unrealm-ai/kikoteam/backend/internal/platform/service"
	"github.com/unrealm-ai/kikoteam/backend/internal/platform/videogen"
	"github.com/unrealm-ai/kikoteam/contracts/environment"
)

const (
	testSecret       = "0123456789abcdef0123456789abcdef"
	testSessionID    = "11111111-1111-4111-8111-111111111111"
	testEngineID     = "22222222-2222-4222-8222-222222222222"
	testAssignmentID = "33333333-3333-4333-8333-333333333333"
	testInputID      = "44444444-4444-4444-8444-444444444444"
	testWorkspaceID  = "55555555-5555-4555-8555-555555555555"
	testAgentID      = "66666666-6666-4666-8666-666666666666"
	testConvID       = "77777777-7777-4777-8777-777777777777"
	testSpaceID      = "88888888-8888-4888-8888-888888888888"
	testTriggerID    = "99999999-9999-4999-8999-999999999999"
)

func testIdentity() manager.DelegationIdentity {
	return manager.DelegationIdentity{
		InputID:      testInputID,
		SessionID:    testSessionID,
		EngineID:     testEngineID,
		AssignmentID: testAssignmentID,
		Generation:   1,
	}
}

func TestGrantEncodeDecode(t *testing.T) {
	now := time.Now()
	raw := EncodeGrant(testSecret, Grant{
		Identity: testIdentity(),
		Scopes:   []string{ScopeSchedule, ScopeTodo},
		Mode:     "chat",
		Until:    now.Add(10 * time.Minute).Unix(),
	})
	if raw == "" {
		t.Fatal("expected non-empty grant")
	}
	got, ok := DecodeGrant(testSecret, raw, now)
	if !ok || !slices.Equal(got.Scopes, []string{ScopeSchedule, ScopeTodo}) || got.Identity.InputID != testInputID {
		t.Fatalf("unexpected decoded grant: ok=%v got=%#v", ok, got)
	}
	if _, ok := DecodeGrant(testSecret, raw+"x", now); ok {
		t.Fatal("tampered grant should fail")
	}
	if _, ok := DecodeGrant(strings.Repeat("z", 32), raw, now); ok {
		t.Fatal("wrong secret should fail")
	}
	if _, ok := DecodeGrant(testSecret, raw, now.Add(20*time.Minute)); ok {
		t.Fatal("expired grant should fail")
	}
}

func TestResolveScopesProfiles(t *testing.T) {
	caps := &platform.ExecutionCapabilities{
		DefaultPlugins: []platform.DefaultPluginPin{
			{
				PluginID:  platform.CatalogID("plugin", imagegen.Key),
				VersionID: "v-img",
				Handler:   "image_generation",
				Tools:     []platform.MCPTool{{Name: "generate_image"}, {Name: "edit_image"}},
			},
			{
				PluginID:  platform.CatalogID("plugin", videogen.Key),
				VersionID: "v-vid",
				Handler:   "video_generation",
				Tools:     []platform.MCPTool{{Name: "generate_video"}},
			},
		},
	}

	// Ordinary chat with group + default plugins + xhs
	chatCfg := manager.HarnessConfig{
		Mode:                       "chat",
		ChatExecution:              true,
		ChatCatalogGroup:           true,
		ConversationID:             testConvID,
		EmployeeManagementEligible: true,
		Configuration:              manager.Configuration{Capabilities: caps},
	}
	scopes := ResolveScopes(chatCfg, true)
	for _, want := range []string{ScopeSchedule, ScopeTodo, ScopeTriggerResult, ScopeEmployeeSelf, ScopeGroupHistory, ScopeImage, ScopeImageEdit, ScopeVideo, ScopeXhsComment, ScopeXhsNote} {
		if !slices.Contains(scopes, want) {
			t.Fatalf("expected scope %q in %v", want, scopes)
		}
	}
	if slices.Contains(scopes, ScopeEmployeeFull) || slices.Contains(scopes, ScopeSpaceHistory) {
		t.Fatalf("unexpected scope in ordinary chat: %v", scopes)
	}

	// ReportOnly & ConfirmationOnly & CorrectionOnly get zero CLI scopes
	reportCfg := chatCfg
	reportCfg.ReportOnly = true
	if got := ResolveScopes(reportCfg, true); len(got) != 0 {
		t.Fatalf("report turn must have no CLI scopes, got %v", got)
	}

	// KIKO assistant Web gets employee_full
	assistantCfg := chatCfg
	assistantCfg.KikoAssistant = true
	if got := ResolveScopes(assistantCfg, false); !slices.Contains(got, ScopeEmployeeFull) || slices.Contains(got, ScopeEmployeeSelf) {
		t.Fatalf("expected employee_full for KIKO assistant, got %v", got)
	}

	// TaskSpace trigger task gets space_history, no schedule/todo/group_history, no xhs_note
	spaceTaskCfg := manager.HarnessConfig{
		Mode:        "task",
		WorkRole:    "ordinary",
		CardEnabled: true,
		TriggerID:   testTriggerID,
		TaskSpaceID: testSpaceID,
	}
	spaceScopes := ResolveScopes(spaceTaskCfg, true)
	if !slices.Equal(spaceScopes, []string{ScopeSpaceHistory, ScopeXhsComment}) {
		t.Fatalf("unexpected TaskSpace scopes: %v", spaceScopes)
	}
}

type fakeEngineStore struct {
	cfg   manager.HarnessConfig
	actor string
	err   error
}

func (f fakeEngineStore) RegisterEngine(context.Context, manager.Engine) error { return nil }
func (f fakeEngineStore) HeartbeatEngine(context.Context, string, int64, bool) error {
	return nil
}
func (f fakeEngineStore) Dispatch(context.Context) error { return nil }
func (f fakeEngineStore) Assignments(context.Context, string) ([]manager.Assignment, error) {
	return nil, nil
}
func (f fakeEngineStore) HarnessConfig(context.Context, string, string, string, int64, string) (manager.HarnessConfig, string, error) {
	return f.cfg, f.actor, f.err
}
func (f fakeEngineStore) Release(context.Context, string, string, string, int64) error { return nil }
func (f fakeEngineStore) Sandboxes(context.Context, string, string) ([]environment.Descriptor, error) {
	return nil, nil
}
func (f fakeEngineStore) ReportEnvironment(context.Context, string, environment.Report) error {
	return nil
}

type fakeHistoryStore struct{}

func (fakeHistoryStore) SharedHistoryInput(context.Context, manager.DelegationIdentity) (string, error) {
	return testInputID, nil
}
func (fakeHistoryStore) ListSharedHistoryContexts(context.Context, manager.DelegationIdentity) ([]manager.SharedHistoryContext, error) {
	return []manager.SharedHistoryContext{{Ref: "ctx-1", Name: "研发群", Provider: "feishu", Coverage: "recent"}}, nil
}
func (fakeHistoryStore) SharedHistoryGrant(context.Context, manager.DelegationIdentity, string) (manager.SharedHistoryScope, error) {
	return manager.SharedHistoryScope{}, nil
}
func (fakeHistoryStore) RequestSharedGroupHistory(context.Context, manager.SharedHistoryScope, manager.SharedHistoryRequest) (manager.SharedHistoryResult, error) {
	return manager.SharedHistoryResult{}, nil
}
func (fakeHistoryStore) ReadSharedGroupHistory(context.Context, string, string) (manager.SharedHistoryResult, error) {
	return manager.SharedHistoryResult{}, nil
}
func (fakeHistoryStore) ContinueSharedGroupHistory(context.Context, string, string) (string, error) {
	return "", nil
}

type fakeXhs struct {
	calledAction string
}

func (f *fakeXhs) CallXiaohongshuCLI(_ context.Context, _ manager.HarnessConfig, _ string, _ manager.DelegationIdentity, action string, _ []byte) (any, int) {
	f.calledAction = action
	return map[string]any{"accounts": []any{}}, http.StatusOK
}

type fakeDirectory struct{}

func (fakeDirectory) Read(context.Context, platform.EmployeeManagementCaller, string) (platform.Agent, error) {
	return platform.Agent{ID: testAgentID, Name: "小助手", CanManage: true}, nil
}
func (fakeDirectory) Employees(context.Context, platform.EmployeeManagementCaller, platform.ManagementQuery) (platform.ManagementPage[platform.EmployeeSummary], error) {
	return platform.ManagementPage[platform.EmployeeSummary]{Items: []platform.EmployeeSummary{}}, nil
}
func (fakeDirectory) Resources(context.Context, platform.EmployeeManagementCaller, string, string, platform.ManagementQuery) (platform.ManagementPage[platform.ManagementResource], error) {
	return platform.ManagementPage[platform.ManagementResource]{Items: []platform.ManagementResource{}}, nil
}
func (fakeDirectory) ResolveModel(context.Context, platform.EmployeeManagementCaller, string) (string, string, error) {
	return "", "", nil
}

func TestHandlerAuthAndDispatch(t *testing.T) {
	cfg := manager.HarnessConfig{
		SessionID:                  testSessionID,
		WorkspaceID:                testWorkspaceID,
		AgentID:                    testAgentID,
		ConversationID:             testConvID,
		InputID:                    testInputID,
		Mode:                       "chat",
		ChatExecution:              true,
		EmployeeManagementEligible: true,
	}
	xhs := &fakeXhs{}
	engines := &fakeEngineStore{cfg: cfg, actor: "actor-1"}
	srv := &Server{
		Secret:        testSecret,
		Engines:       engines,
		GroupHistory:  &manager.GroupHistoryRuntime{Store: fakeHistoryStore{}, Secret: testSecret},
		EmployeeTools: &platformmcp.Tools{Directory: fakeDirectory{}},
		Xiaohongshu:   xhs,
	}
	mux := http.NewServeMux()
	srv.Routes(mux)

	grant := EncodeGrant(testSecret, Grant{
		Identity: testIdentity(),
		Scopes:   []string{ScopeGroupHistory, ScopeEmployeeSelf, ScopeXhsComment},
		Mode:     "chat",
		Until:    time.Now().Add(time.Hour).Unix(),
	})

	call := func(path, body, token string, origin string) *httptest.ResponseRecorder {
		req := httptest.NewRequest(http.MethodPost, path, bytes.NewBufferString(body))
		if token != "" {
			req.Header.Set("Authorization", "Bearer "+token)
		}
		if origin != "" {
			req.Header.Set("Origin", origin)
		}
		rec := httptest.NewRecorder()
		mux.ServeHTTP(rec, req)
		return rec
	}

	// Origin rejected
	if rec := call("/api/internal/v1/kiko-cli/group-history/contexts", `{}`, grant, "https://evil.example"); rec.Code != http.StatusUnauthorized {
		t.Fatalf("expected 401 with Origin header, got %d", rec.Code)
	}

	// Group history happy path
	rec := call("/api/internal/v1/kiko-cli/group-history/contexts", `{}`, grant, "")
	if rec.Code != http.StatusOK || !strings.Contains(rec.Body.String(), "研发群") {
		t.Fatalf("unexpected group-history response: code=%d body=%s", rec.Code, rec.Body.String())
	}

	// Ordinary employee can call get, cannot call create
	rec = call("/api/internal/v1/kiko-cli/employee/get", `{}`, grant, "")
	if rec.Code != http.StatusOK || !strings.Contains(rec.Body.String(), "小助手") {
		t.Fatalf("unexpected employee/get response: code=%d body=%s", rec.Code, rec.Body.String())
	}
	rec = call("/api/internal/v1/kiko-cli/employee/create", `{"name":"x"}`, grant, "")
	if rec.Code != http.StatusForbidden {
		t.Fatalf("ordinary employee must be forbidden from create, got %d (%s)", rec.Code, rec.Body.String())
	}

	// Xhs comment scope allows accounts, blocks propose-note
	rec = call("/api/internal/v1/kiko-cli/xhs/accounts", `{}`, grant, "")
	if rec.Code != http.StatusOK || xhs.calledAction != "accounts" {
		t.Fatalf("unexpected xhs/accounts response: code=%d action=%q", rec.Code, xhs.calledAction)
	}
	rec = call("/api/internal/v1/kiko-cli/xhs/propose-note", `{"title":"a","content":"b"}`, grant, "")
	if rec.Code != http.StatusForbidden {
		t.Fatalf("missing xhs_note scope must be forbidden, got %d", rec.Code)
	}

	// Unscoped group rejected
	rec = call("/api/internal/v1/kiko-cli/schedule/list", `{}`, grant, "")
	if rec.Code != http.StatusForbidden {
		t.Fatalf("missing schedule scope must be forbidden, got %d", rec.Code)
	}

	// Revoked turn rejected immediately via live HarnessConfig
	engines.err = errors.New("turn finished")
	rec = call("/api/internal/v1/kiko-cli/group-history/contexts", `{}`, grant, "")
	if rec.Code != http.StatusForbidden {
		t.Fatalf("revoked turn must be rejected with 403, got %d", rec.Code)
	}
	var errResp map[string]any
	if err := json.Unmarshal(rec.Body.Bytes(), &errResp); err != nil || errResp["error"] == nil {
		t.Fatalf("expected structured error JSON, got %s", rec.Body.String())
	}
}

func TestClientToServerRoundTrip(t *testing.T) {
	cfg := manager.HarnessConfig{
		SessionID:                  testSessionID,
		WorkspaceID:                testWorkspaceID,
		AgentID:                    testAgentID,
		ConversationID:             testConvID,
		InputID:                    testInputID,
		Mode:                       "chat",
		ChatExecution:              true,
		EmployeeManagementEligible: true,
	}
	srv := &Server{
		Secret:        testSecret,
		Engines:       &fakeEngineStore{cfg: cfg, actor: "actor-1"},
		GroupHistory:  &manager.GroupHistoryRuntime{Store: fakeHistoryStore{}, Secret: testSecret},
		EmployeeTools: &platformmcp.Tools{Directory: fakeDirectory{}},
	}
	backendMux := http.NewServeMux()
	srv.Routes(backendMux)

	// Simulate Sandbox Runner's loopback proxy rewriting /kiko-cli/* -> /api/internal/v1/kiko-cli/*.
	proxy := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		r2 := r.Clone(r.Context())
		r2.URL.Path = "/api/internal/v1" + r.URL.Path
		backendMux.ServeHTTP(w, r2)
	}))
	defer proxy.Close()
	_, port, err := net.SplitHostPort(proxy.Listener.Addr().String())
	if err != nil {
		t.Fatal(err)
	}
	grant := EncodeGrant(testSecret, Grant{
		Identity: testIdentity(),
		Scopes:   []string{ScopeGroupHistory, ScopeEmployeeSelf},
		Mode:     "chat",
		Until:    time.Now().Add(time.Hour).Unix(),
	})
	lookup := func(k string) (string, bool) {
		switch k {
		case cliclient.EnvPort:
			return port, true
		case cliclient.EnvGrant:
			return grant, true
		default:
			return "", false
		}
	}

	var stdout, stderr bytes.Buffer
	code := cliclient.Run([]string{"group-history", "contexts"}, nil, &stdout, &stderr, lookup, "dev")
	if code != 0 || !strings.Contains(stdout.String(), "研发群") {
		t.Fatalf("round-trip group-history failed: code=%d stdout=%q stderr=%q", code, stdout.String(), stderr.String())
	}

	stdout.Reset()
	stderr.Reset()
	code = cliclient.Run([]string{"employee", "get"}, nil, &stdout, &stderr, lookup, "dev")
	if code != 0 || !strings.Contains(stdout.String(), "小助手") {
		t.Fatalf("round-trip employee get failed: code=%d stdout=%q stderr=%q", code, stdout.String(), stderr.String())
	}

	stdout.Reset()
	stderr.Reset()
	code = cliclient.Run([]string{"employee", "create", "--name", "越权员工"}, nil, &stdout, &stderr, lookup, "dev")
	if code != 2 || !strings.Contains(stderr.String(), "employee_management_forbidden") {
		t.Fatalf("expected forbidden exit 2 for ordinary employee create: code=%d stdout=%q stderr=%q", code, stdout.String(), stderr.String())
	}
}
