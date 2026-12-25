package repository

import (
	"context"
	"crypto/hmac"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"strconv"
	"strings"
	"testing"

	managercontroller "github.com/unrealm-ai/kikonow/backend/internal/manager/controller"
	managerrepo "github.com/unrealm-ai/kikonow/backend/internal/manager/repository"
	manager "github.com/unrealm-ai/kikonow/backend/internal/manager/service"
	"github.com/unrealm-ai/kikonow/backend/internal/platform/service"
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

// Exercise the signed public callback and authenticated management GET through
// real PostgreSQL, with a rename between two Issue deliveries.
func TestGithubSubscriptionHTTPRepositoryRename(t *testing.T) {
	db, m, mux, w, actor, agent, cookie := managerFixture(t)
	st := m.Store.(*managerrepo.Store)
	st.TriggerSecret = []byte(strings.Repeat("x", 32))
	ctx := context.Background()
	q := manager.TriggerWrite{
		Kind: "webhook", Name: "Issue", Enabled: true,
		Config:         json.RawMessage(`{"adapter":"github_issue","repositoryId":123,"repository":"acme/project","hookConfigured":true}`),
		AllowedActions: []string{"create_task"},
	}
	b, err := st.SaveTrigger(ctx, w, actor, agent, "", q)
	if err != nil || b.InitialCredential == nil {
		t.Fatal(b, err)
	}
	body := func(repo string, id int, number int) string {
		return `{"action":"opened","repository":{"id":123,"full_name":"` + repo + `"},"issue":{"id":` + strconv.Itoa(id) + `,"number":` + strconv.Itoa(number) + `,"title":"bug"}}`
	}
	deliver := func(payload, event string, valid bool, want int) manager.TriggerReceipt {
		t.Helper()
		r := httptest.NewRequest(http.MethodPost, "https://kiko.example.test/api/triggers/github/"+b.ID, strings.NewReader(payload))
		mac := hmac.New(sha256.New, []byte(b.InitialCredential.Secret))
		_, _ = mac.Write([]byte(payload))
		sig := hex.EncodeToString(mac.Sum(nil))
		if !valid {
			sig = strings.Repeat("0", 64)
		}
		r.Header.Set("X-Hub-Signature-256", "sha256="+sig)
		r.Header.Set("X-GitHub-Event", event)
		r.Header.Set("X-GitHub-Delivery", manager.NewID())
		out := httptest.NewRecorder()
		mux.ServeHTTP(out, r)
		if out.Code != want {
			t.Fatalf("callback HTTP %d want %d: %s", out.Code, want, out.Body.String())
		}
		var receipt manager.TriggerReceipt
		if want == 202 || want == 200 {
			if err := json.Unmarshal(out.Body.Bytes(), &receipt); err != nil {
				t.Fatal(err)
			}
		}
		return receipt
	}
	checkName := func(name string, version int64) {
		t.Helper()
		r := httptest.NewRequest(http.MethodGet, "/api/v1/workspaces/"+w+"/agents/"+agent+"/triggers/"+b.ID, nil)
		r.Header.Set("Cookie", cookie)
		out := httptest.NewRecorder()
		mux.ServeHTTP(out, r)
		var tr manager.Trigger
		var c manager.TriggerWebhookConfig
		if out.Code != 200 || json.Unmarshal(out.Body.Bytes(), &tr) != nil || json.Unmarshal(tr.Config, &c) != nil ||
			c.Repository != name || c.RepositoryID != 123 || !tr.Enabled || !c.HookConfigured || tr.Version != version {
			t.Fatalf("unexpected trigger metadata %s want name=%s version=%d", out.Body.String(), name, version)
		}
	}
	old := body("acme/project", 456, 7)
	original := deliver(old, "issues", true, 202)
	renamed := body("acme/renamed", 457, 8)
	deliver(renamed, "issues", false, 401)
	deliver(strings.Replace(renamed, `"id":123`, `"id":999`, 1), "issues", true, 403)
	deliver(strings.Replace(renamed, "acme/renamed", "acme/../invalid", 1), "issues", true, 400)
	checkName("acme/project", b.Version)
	next := deliver(renamed, "issues", true, 202)
	if next.TaskID == "" || next.TaskID == original.TaskID {
		t.Fatal("new issue not accepted", next)
	}
	checkName("acme/renamed", b.Version+1)
	if again := deliver(old, "issues", true, 200); !again.Duplicate || again.TaskID != original.TaskID {
		t.Fatal("old event was not deduplicated", again)
	}
	if again := deliver(renamed, "issues", true, 200); !again.Duplicate || again.TaskID != next.TaskID {
		t.Fatal("new event was not deduplicated", again)
	}
	checkName("acme/renamed", b.Version+1)
	var minVersion int64
	var description, noticeRepo string
	if err := db.QueryRow(`SELECT t.min_execution_version,e.payload->>'description',e.payload#>>'{notification_context,github_issue,repository}' FROM manager_triggers t JOIN manager_trigger_events e ON e.trigger_id=t.id WHERE t.id=$1 AND e.id=$2`, b.ID, next.EventID).Scan(&minVersion, &description, &noticeRepo); err != nil ||
		minVersion != b.Version || !strings.Contains(description, "https://github.com/acme/renamed/issues/8") || noticeRepo != "acme/renamed" {
		t.Fatal(minVersion, description, noticeRepo, err)
	}
}
