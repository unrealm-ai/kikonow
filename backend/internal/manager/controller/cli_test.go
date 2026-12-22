package controller

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/unrealm-ai/kikoteam/backend/internal/manager/service"
	platform "github.com/unrealm-ai/kikoteam/backend/internal/platform/service"
)

type cliEngineFixture struct {
	service.EngineStore
	*skillCapabilityFixture
}

func TestCLIGrantRestrictedToActiveInputAndPurpose(t *testing.T) {
	id := service.DelegationIdentity{SessionID: service.NewID(), EngineID: service.NewID(), AssignmentID: service.NewID(), Generation: 1}
	input := service.NewID()
	cfg := service.HarnessConfig{Mode: "task", InputID: input}
	cfg.Resources.CLIAccounts = []platform.RuntimeAccountPin{{ID: service.NewID(), PluginID: platform.CatalogID("plugin", "github-cli"), Version: 1}}
	f := &cliEngineFixture{skillCapabilityFixture: &skillCapabilityFixture{cfg: cfg, active: service.NewID()}}
	server := &Server{Engines: f, Runtime: &platform.RuntimeService{}, EngineToken: strings.Repeat("x", 40)}
	mux := http.NewServeMux()
	server.internalRoutes(mux)
	if err := server.signResourceCredentials(&cfg, id); err != nil || cfg.CLIGrant == "" {
		t.Fatal("missing grant", err)
	}
	request := func(session, token string, want int) {
		t.Helper()
		r := httptest.NewRequest(http.MethodPost, "/api/internal/v1/sessions/"+session+"/cli-environment", nil)
		r.Header.Set("Authorization", "Bearer "+token)
		w := httptest.NewRecorder()
		mux.ServeHTTP(w, r)
		if w.Code != want || w.Header().Get("Cache-Control") != "no-store" {
			t.Fatalf("status=%d want %d", w.Code, want)
		}
	}
	request(id.SessionID, server.EngineToken, 401)
	request(id.SessionID, cfg.CapabilityToken, 401)
	request(service.NewID(), cfg.CLIGrant, 401)
	if !strings.HasPrefix(cfg.CLIGrant, "github-cli:") {
		t.Fatal("CLI grant missing policy identity")
	}
	request(id.SessionID, strings.Replace(cfg.CLIGrant, "github-cli:", "feishu-cli:", 1), 401)
	request(id.SessionID, "github-cli:"+strings.Repeat("0", 64)+cfg.CLIGrant[len("github-cli:")+64:], 401)
	request(id.SessionID, cfg.CLIGrant, 403)
	if f.calls != 1 {
		t.Fatalf("unexpected number of authorization checks %d", f.calls)
	}
	for _, restricted := range []service.HarnessConfig{{Mode: "chat", ChatExecution: true, ReportOnly: true}, {Mode: "task", WorkRole: "review"}, {Mode: "chat", ChatExecution: true, ConfirmationOnly: true}} {
		restricted.InputID = input
		restricted.Resources = cfg.Resources
		if err := server.signResourceCredentials(&restricted, id); err != nil || restricted.CLIGrant != "" {
			t.Fatal("restricted turn received a CLI grant", err)
		}
	}
}
