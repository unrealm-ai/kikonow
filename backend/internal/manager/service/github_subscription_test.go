package service

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func TestGithubSubscriptionCreateAndRetry(t *testing.T) {
	const endpoint = "https://kiko.example/api/triggers/github/one"
	var created, updated int
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("Authorization") != "Bearer test-pat" {
			t.Error("missing authorization")
		}
		w.Header().Set("Content-Type", "application/json")
		writeJSON := func(body string) {
			if _, err := w.Write([]byte(body)); err != nil {
				t.Error(err)
			}
		}
		switch r.Method + " " + r.URL.Path {
		case "GET /repos/acme/project":
			writeJSON(`{"id":123,"full_name":"acme/project"}`)
		case "GET /repos/acme/project/hooks":
			if created == 0 {
				writeJSON(`[{"id":90,"config":{"url":"https://unrelated.example/hook"}}]`)
			} else {
				writeJSON(`[{"id":90,"config":{"url":"https://unrelated.example/hook"}},{"id":91,"config":{"url":"` + endpoint + `"}}]`)
			}
		case "POST /repos/acme/project/hooks", "PATCH /repos/acme/project/hooks/91":
			var b struct {
				Active bool
				Events []string
				Config map[string]string
			}
			if e := json.NewDecoder(r.Body).Decode(&b); e != nil || !b.Active || len(b.Events) != 1 || b.Events[0] != "issues" || b.Config["url"] != endpoint || b.Config["secret"] != "test-signing-key" || b.Config["insecure_ssl"] != "0" || b.Config["content_type"] != "json" {
				t.Error("wrong hook payload", e)
			}
			if r.Method == "POST" {
				created++
				w.WriteHeader(201)
			} else {
				updated++
			}
		default:
			t.Errorf("unexpected request %s %s", r.Method, r.URL.Path)
			w.WriteHeader(404)
		}
	}))
	defer server.Close()
	g := GithubHookClient{client: server.Client(), base: server.URL}
	setup := GithubSubscription{Repository: "https://github.com/acme/project", Token: "test-pat"}
	id, name, e := g.Resolve(context.Background(), setup)
	if e != nil || id != 123 || name != "acme/project" {
		t.Fatal(id, name, e)
	}
	for range 2 {
		if e = g.Configure(context.Background(), name, setup.Token, endpoint, "test-signing-key"); e != nil {
			t.Fatal(e)
		}
	}
	if created != 1 || updated != 1 {
		t.Fatal(created, updated)
	}
	for _, repo := range []string{"https://evil.test/acme/project", "acme/../evil", "acme/project?x=x", "acme/project%2fabc"} {
		if _, ok := GithubRepositoryName(repo); ok {
			t.Fatal("accepted", repo)
		}
	}
	if e = g.Configure(context.Background(), name, setup.Token, "http://localhost:8080/hook", "test-signing-key"); e == nil {
		t.Fatal("insecure endpoint accepted")
	}
}

func TestGithubSubscriptionPingAndIssueContext(t *testing.T) {
	cfg := TriggerWebhookConfig{Adapter: "github_issue", RepositoryID: 123, Repository: "acme/project", HookConfigured: true}
	ping := []byte(`{"repository":{"id":123,"full_name":"acme/project"}}`)
	if _, ignored, e := GithubTriggerCommand(ping, "ping", NewID(), cfg); e != nil || !ignored {
		t.Fatal(ignored, e)
	}
	if _, ignored, e := GithubTriggerCommand([]byte(strings.ReplaceAll(string(ping), "acme/project", "acme/renamed")), "ping", NewID(), cfg); e != nil || !ignored {
		t.Fatal("renamed repository ping rejected", ignored, e)
	}
	if _, _, e := GithubTriggerCommand([]byte(strings.ReplaceAll(string(ping), "123", "456")), "ping", NewID(), cfg); e == nil {
		t.Fatal("wrong repository ID accepted")
	}
	issue := []byte(`{"action":"opened","repository":{"id":123,"full_name":"acme/project"},"issue":{"id":456,"number":7,"title":"bug","body":"repro"}}`)
	cmd, ignored, e := GithubTriggerCommand(issue, "issues", NewID(), cfg)
	if e != nil || ignored || !strings.Contains(cmd.Description, "https://github.com/acme/project/issues/7") || cmd.EventID != "github-issue-opened-123-456" {
		t.Fatal(cmd, ignored, e)
	}
}

func TestGithubIssueRepositoryRename(t *testing.T) {
	cfg := TriggerWebhookConfig{Adapter: "github_issue", RepositoryID: 123, Repository: "acme/project", HookConfigured: true}
	raw := `{"action":"opened","repository":{"id":123,"full_name":"acme/renamed"},"issue":{"id":456,"number":7,"title":"bug"}}`
	cmd, ignored, err := GithubTriggerCommand([]byte(raw), "issues", NewID(), cfg)
	if err != nil || ignored || cmd.GithubIssue == nil || cmd.GithubIssue.Repository != "acme/renamed" ||
		!strings.Contains(cmd.Description, "https://github.com/acme/renamed/issues/7") ||
		strings.Contains(cmd.Description, "acme/project") || cmd.EventID != "github-issue-opened-123-456" {
		t.Fatal(cmd, ignored, err)
	}
	for _, payload := range []string{
		strings.Replace(raw, `"id":123`, `"id":456`, 1),
		strings.Replace(raw, "acme/renamed", "acme/../invalid", 1),
		strings.Replace(raw, "acme/renamed", "", 1),
	} {
		if _, _, err := GithubTriggerCommand([]byte(payload), "issues", NewID(), cfg); err == nil {
			t.Fatal("invalid source accepted", payload)
		}
	}
	installation := int64(44)
	cfg.InstallationID = &installation
	if _, _, err := GithubTriggerCommand([]byte(raw), "issues", NewID(), cfg); err == nil {
		t.Fatal("missing installation accepted")
	}
}
