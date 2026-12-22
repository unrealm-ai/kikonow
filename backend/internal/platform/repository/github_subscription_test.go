package repository

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	managercontroller "github.com/unrealm-ai/kikoteam/backend/internal/manager/controller"
	managerrepo "github.com/unrealm-ai/kikoteam/backend/internal/manager/repository"
	manager "github.com/unrealm-ai/kikoteam/backend/internal/manager/service"
	"github.com/unrealm-ai/kikoteam/backend/internal/platform/service"
)

// Only the third-party GitHub operation is substituted. The management HTTP
// route, authorization, PostgreSQL and signing credential storage are real.
type setupGithubExternal struct {
	calls            int
	endpoint, secret string
}

func (s *setupGithubExternal) Resolve(_ context.Context, r manager.GithubSubscription) (int64, string, error) {
	if r.Repository != "acme/project" || r.Token != "test-pat" {
		return 0, "", errors.New("wrong setup input")
	}
	return 123, "acme/project", nil
}
func (s *setupGithubExternal) Configure(_ context.Context, repo, token, endpoint, secret string) error {
	if repo != "acme/project" || token != "test-pat" || !strings.HasPrefix(endpoint, "https://kiko.example/api/triggers/github/") || secret == "" {
		return errors.New("wrong hook config")
	}
	s.calls++
	if s.calls == 1 {
		s.endpoint = endpoint
		s.secret = secret
		return manager.Fail("github_hook_unavailable", 502, "injected external failure")
	}
	if s.endpoint != endpoint || s.secret != secret {
		return errors.New("retry changed callback identity")
	}
	return nil
}

func TestGithubSubscriptionHTTPSetupRetry(t *testing.T) {
	db, m, _, w, _, agent, cookie := managerFixture(t)
	st := m.Store.(*managerrepo.Store)
	st.TriggerSecret = []byte(strings.Repeat("x", 32))
	auth := &service.AuthService{Store: &AuthStore{DB: db}}
	external := &setupGithubExternal{}
	mux := http.NewServeMux()
	(&managercontroller.Server{Service: m, Origin: "https://kiko.example", GithubHooks: external, Authenticate: func(ctx context.Context, token string) (string, error) { v, e := auth.Me(ctx, token); return v.ID, e }}).Routes(mux)
	base := "/api/v1/workspaces/" + w + "/agents/" + agent + "/triggers"
	send := func(method, path, body string, want int) manager.Trigger {
		t.Helper()
		r := httptest.NewRequest(method, path, strings.NewReader(body))
		r.Header.Set("Cookie", cookie)
		r.Header.Set("X-CSRF-Protection", "1")
		r.Header.Set("Origin", "https://kiko.example")
		out := httptest.NewRecorder()
		mux.ServeHTTP(out, r)
		if out.Code != want {
			t.Fatalf("HTTP %d want %d %s", out.Code, want, out.Body.String())
		}
		if strings.Contains(out.Body.String(), "test-pat") || strings.Contains(out.Body.String(), "initial_credential") {
			t.Fatal("setup credential exposed")
		}
		var v manager.Trigger
		if e := json.Unmarshal(out.Body.Bytes(), &v); e != nil {
			t.Fatal(e)
		}
		return v
	}
	b := send("POST", base, `{"name":"Issue","kind":"webhook","enabled":true,"config":{"adapter":"github_issue"},"allowed_actions":["create_task"],"github_subscription":{"repository":"acme/project","token":"test-pat"}}`, 201)
	if b.Enabled || b.GithubSetupError != "github_hook_unavailable" || b.ID == "" {
		t.Fatal("expected paused retryable trigger", b.Enabled, b.GithubSetupError)
	}
	q := manager.TriggerWrite{Name: b.Name, Kind: b.Kind, Version: b.Version, Enabled: true, Config: b.Config, AllowedActions: b.AllowedActions, GithubSubscription: &manager.GithubSubscription{Repository: "acme/project", Token: "test-pat"}}
	raw, e := json.Marshal(q)
	if e != nil {
		t.Fatal(e)
	}
	updated := send("PUT", base+"/"+b.ID, string(raw), 200)
	if !updated.Enabled || updated.ID != b.ID || updated.GithubSetupError != "" || external.calls != 2 {
		t.Fatal("retry did not activate same trigger", updated.Enabled, external.calls)
	}
}
