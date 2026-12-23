package repository

import (
	"context"
	"encoding/json"
	"errors"
	"github.com/unrealm-ai/kikoteam/backend/internal/platform/controller"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/unrealm-ai/kikoteam/backend/internal/platform/integration"
	"github.com/unrealm-ai/kikoteam/backend/internal/platform/service"
)

func TestPluginUpgradeReusesCredentialAcrossVersions(t *testing.T) {
	ctx := context.Background()
	db, models, w, actor := modelFixture(t)
	model := saveTestModel(t, models, w, actor)
	agent, e := (&service.AgentService{Store: NewAgentStore(db)}).Create(ctx, w, actor, service.AgentCreate{Name: "Reviewer", ModelProfileID: model.ID})
	if e != nil {
		t.Fatal(e)
	}
	var calls atomic.Int64
	var deny atomic.Bool
	upstream := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		calls.Add(1)
		if r.URL.Path != "/mcp" || deny.Load() || (r.Header.Get("Authorization") != "Bearer old-key" && r.Header.Get("Authorization") != "Bearer rotated-key") {
			w.WriteHeader(401)
			return
		}
		var req struct {
			ID     any
			Method string
		}
		if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
			w.WriteHeader(400)
			return
		}
		w.Header().Set("Content-Type", "application/json")
		var result any
		switch req.Method {
		case "initialize":
			result = map[string]any{"protocolVersion": "2025-03-26", "capabilities": map[string]any{"tools": map[string]any{}}}
		case "notifications/initialized":
			w.WriteHeader(202)
			return
		case "tools/list":
			result = map[string]any{"tools": []any{map[string]any{"name": "read", "inputSchema": map[string]any{"type": "object"}}}}
		default:
			w.WriteHeader(400)
			return
		}
		if err := json.NewEncoder(w).Encode(map[string]any{"jsonrpc": "2.0", "id": req.ID, "result": result}); err != nil {
			t.Error(err)
		}
	}))
	defer upstream.Close()
	plugins := &service.PluginService{Store: NewPluginStore(db), Secret: []byte(strings.Repeat("s", 40)), Probe: &integration.MCPProber{Client: upstream.Client()}}
	packs := &service.PackageService{Store: NewPackageStore(db), Plugins: plugins}
	token := "upgrade-browser-session"
	reviewExec(t, db, `INSERT INTO platform_sessions(token_hash,account_id,expires_at) VALUES($1,$2,$3)`, service.HashToken(token), actor, time.Now().Add(time.Hour))
	handler := (&controller.Server{Auth: &service.AuthService{Store: &AuthStore{DB: db}}, Plugins: plugins, Packages: packs, Origin: "http://localhost"}).Handler()
	upgradeHTTP := func(r service.ResourceUpgrade) int {
		t.Helper()
		raw, e := json.Marshal(r)
		if e != nil {
			t.Fatal(e)
		}
		req := httptest.NewRequest("POST", "/api/v1/workspaces/"+w+"/agents/"+agent.ID+"/capability-upgrades", strings.NewReader(string(raw)))
		req.Header.Set("Cookie", "kiko_session="+token)
		req.Header.Set("X-CSRF-Protection", "1")
		rec := httptest.NewRecorder()
		handler.ServeHTTP(rec, req)
		if strings.Contains(rec.Body.String(), "old-key") || strings.Contains(rec.Body.String(), "rotated-key") {
			t.Fatal("credential leaked")
		}
		if rec.Code != 200 {
			t.Logf("HTTP %d %s", rec.Code, rec.Body.String())
		}
		return rec.Code
	}
	for _, owner := range []string{"", agent.ID} {
		p, e := plugins.Create(ctx, w, actor, service.PluginCreate{Name: "Remote", Endpoint: upstream.URL + "/mcp", AuthType: "bearer"})
		if e != nil {
			t.Fatal(e)
		}
		old := p.VersionID
		key := "old-key"
		a, e := plugins.PutAccount(ctx, w, actor, owner, p.ID, service.PluginAccountPut{Name: "Account", PluginVersionID: old, Secret: &key})
		if e != nil {
			t.Fatal(e)
		}
		pkg, e := packs.Create(ctx, w, actor, agent.ID, service.PackageCreate{Name: "Test " + owner, Plugins: []service.PackagePlugin{{PluginID: p.ID, VersionID: old}}})
		if e != nil {
			t.Fatal(e)
		}
		descr := "new tool definitions"
		p, e = plugins.Update(ctx, w, actor, p.ID, service.PluginPatch{Version: p.Version, Description: &descr})
		if e != nil {
			t.Fatal(e)
		}
		r := service.ResourceUpgrade{Kind: "plugin", ResourceID: p.ID, FromVersionID: old, ToVersionID: p.VersionID}
		deny.Store(true)
		if e = packs.Upgrade(ctx, w, actor, agent.ID, r); e == nil {
			t.Fatal("upgrade accepted denied credential")
		}
		deny.Store(false)
		still, e := packs.Get(ctx, w, actor, agent.ID, pkg.ID)
		if e != nil || still.Plugins[0].VersionID != old {
			t.Fatal("failed upgrade changed pin", e)
		}
		if status := upgradeHTTP(r); status != 200 {
			t.Fatal("upgrade without new secret", status)
		}
		if e = packs.Upgrade(ctx, w, actor, agent.ID, r); e != nil {
			t.Fatal("idempotent retry", e)
		}
		alias, e := plugins.GetAccount(ctx, w, actor, owner, p.ID, p.VersionID)
		if e != nil || alias.ID == a.ID || alias.CredentialID() != a.ID || !alias.Enabled || !alias.Validated {
			t.Fatal("missing shared grant", e)
		}
		var storedBytes int
		if e = db.QueryRow("SELECT octet_length(credential) FROM platform_plugin_connections WHERE id=$1", alias.ID).Scan(&storedBytes); e != nil || storedBytes != 0 {
			t.Fatal("credential duplicated", e, storedBytes)
		}
		source, e := plugins.ConnectionSource(ctx, w, actor, agent.ID, p.ID, p.VersionID, "", nil)
		if e != nil {
			t.Fatal(e)
		}
		pin := func(acc service.PluginAccount, v string) service.RuntimeAccountPin {
			return service.RuntimeAccountPin{ID: acc.ID, Version: acc.Version, PluginID: p.ID, PluginVersionID: v, Source: source.Source, SourceRevision: source.Revision}
		}
		for _, entry := range []struct {
			acc     service.PluginAccount
			version string
		}{{a, old}, {alias, p.VersionID}} {
			runtime, e := plugins.RuntimePlugin(ctx, w, actor, agent.ID, pin(entry.acc, entry.version), entry.version)
			if e != nil || runtime.Headers["Authorization"] != "Bearer old-key" {
				t.Fatal("in-flight or upgraded account unavailable", e)
			}
		}
		key = "rotated-key"
		alias, e = plugins.PutAccount(ctx, w, actor, owner, p.ID, service.PluginAccountPut{Name: "Account", Version: alias.Version, PluginVersionID: p.VersionID, Secret: &key})
		if e != nil {
			t.Fatal(e)
		}
		tx, e := db.BeginTx(ctx, nil)
		if e != nil {
			t.Fatal(e)
		}
		snapshot, e := SnapshotCapabilities(ctx, tx, w, actor, agent.ID)
		if rollbackErr := tx.Rollback(); rollbackErr != nil {
			t.Fatal(rollbackErr)
		}
		if e != nil {
			t.Fatal(e)
		}
		found := false
		for _, pin := range snapshot.Accounts {
			if pin.ID == alias.ID && pin.Version == alias.Version && pin.PluginVersionID == p.VersionID {
				found = true
			}
		}
		if !found {
			t.Fatal("new admission did not use effective credential revision")
		}
		prior, e := plugins.GetAccount(ctx, w, actor, owner, p.ID, old)
		if e != nil || prior.CredentialID() == alias.CredentialID() {
			t.Fatal("an unverifiable static credential replaced the original authorization", e)
		}
		runtime, e := plugins.RuntimePlugin(ctx, w, actor, agent.ID, pin(prior, old), old)
		if e != nil || runtime.Headers["Authorization"] != "Bearer old-key" {
			t.Fatal("old version switched identity", e)
		}
		// Never send a credential to a changed path, even on the same host.
		endpoint := upstream.URL + "/different"
		next, e := plugins.Update(ctx, w, actor, p.ID, service.PluginPatch{Version: p.Version, Endpoint: &endpoint})
		if e != nil {
			t.Fatal(e)
		}
		count := calls.Load()
		e = packs.Upgrade(ctx, w, actor, agent.ID, service.ResourceUpgrade{Kind: "plugin", ResourceID: p.ID, FromVersionID: p.VersionID, ToVersionID: next.VersionID})
		var issue *service.Error
		if !errors.As(e, &issue) || issue.Code != "plugin_account_required" || calls.Load() != count {
			t.Fatal("changed target accepted or contacted", e)
		}
		if e = plugins.RevokeAccount(ctx, w, actor, owner, p.ID, alias.Version, p.VersionID); e != nil {
			t.Fatal(e)
		}
		revoked, e := plugins.GetAccount(ctx, w, actor, owner, p.ID, p.VersionID)
		if e != nil || revoked.Enabled || revoked.Validated || len(revoked.Tools) != 0 {
			t.Fatal("replacement was not revoked", e)
		}
		prior, e = plugins.GetAccount(ctx, w, actor, owner, p.ID, old)
		if e != nil || !prior.Enabled || !prior.Validated || len(prior.Tools) == 0 {
			t.Fatal("revocation affected an independent authorization", e)
		}
	}
}

func TestPluginUpgradeSharesOAuthRefreshAcrossVersions(t *testing.T) {
	ctx := context.Background()
	db, models, w, actor := modelFixture(t)
	model := saveTestModel(t, models, w, actor)
	agent, e := (&service.AgentService{Store: NewAgentStore(db)}).Create(ctx, w, actor, service.AgentCreate{Name: "Reviewer", ModelProfileID: model.ID})
	if e != nil {
		t.Fatal(e)
	}
	f := newOAuthLedger(t)
	plugins := &service.PluginService{Store: NewPluginStore(db), Probe: &integration.MCPProber{Client: f.Client()}, Secret: []byte(strings.Repeat("x", 40)), RedirectURI: "https://kiko.example.test/api/v1/auth/callbacks/plugin-oauth"}
	p, e := plugins.Create(ctx, w, actor, service.PluginCreate{Name: "ledger", Endpoint: f.URL + "/ledger", AuthType: "oauth", OAuth: &service.OAuthClientInput{Issuer: f.URL, ClientID: "kiko", ClientSecret: "fixture-app-secret", Scopes: "ledger.read"}})
	if e != nil {
		t.Fatal(e)
	}
	old := p.VersionID
	consent := func(definition, identity string, revision int64) service.PluginAccount {
		t.Helper()
		return authorizeLedgerAccount(t, ctx, plugins, f, w, actor, p.ID, definition, identity, revision)
	}
	a := consent(old, "team", 0)
	packs := &service.PackageService{Store: NewPackageStore(db), Plugins: plugins}
	_, e = packs.Create(ctx, w, actor, agent.ID, service.PackageCreate{Name: "ledger", Plugins: []service.PackagePlugin{{PluginID: p.ID, VersionID: old}}})
	if e != nil {
		t.Fatal(e)
	}
	descr := "updated ledger"
	p, e = plugins.Update(ctx, w, actor, p.ID, service.PluginPatch{Version: p.Version, Description: &descr})
	if e != nil {
		t.Fatal(e)
	}
	e = packs.Upgrade(ctx, w, actor, agent.ID, service.ResourceUpgrade{Kind: "plugin", ResourceID: p.ID, FromVersionID: old, ToVersionID: p.VersionID})
	if e != nil {
		t.Fatal(e)
	}
	next, e := plugins.GetAccount(ctx, w, actor, "", p.ID, p.VersionID)
	if e != nil || next.CredentialID() != a.ID {
		t.Fatal("no shared OAuth grant", e)
	}
	reviewExec(t, db, "UPDATE platform_plugin_authorizations SET expires_at=now() WHERE id=(SELECT authorization_id FROM platform_plugin_connections WHERE id=$1)", a.ID)
	pins := []service.RuntimeAccountPin{{Source: "workspace", PluginID: p.ID, ID: a.ID, Version: a.Version, PluginVersionID: old}, {Source: "workspace", PluginID: p.ID, ID: next.ID, Version: next.Version, PluginVersionID: p.VersionID}}
	results := make(chan string, 2)
	errs := make(chan error, 2)
	for _, pin := range pins {
		go func() {
			runtime, e := plugins.RuntimePlugin(ctx, w, actor, agent.ID, pin, pin.PluginVersionID)
			errs <- e
			results <- runtime.Headers["Authorization"]
		}()
	}
	for range pins {
		if e = <-errs; e != nil {
			t.Fatal(e)
		}
	}
	if first, second := <-results, <-results; first == "" || first != second {
		t.Fatal("OAuth refresh diverged")
	}
	_, refreshes, _ := f.counts()
	if refreshes != 1 {
		t.Fatalf("refreshed %d times", refreshes)
	}
	if e = plugins.RevokeAccount(ctx, w, actor, "", p.ID, next.Version, p.VersionID); e != nil {
		t.Fatal(e)
	}
	if _, e = plugins.RuntimePlugin(ctx, w, actor, agent.ID, pins[0], old); e == nil {
		t.Fatal("original continued after alias revoked")
	}
	revoked, e := plugins.GetAccount(ctx, w, actor, "", p.ID, old)
	if e != nil || revoked.Enabled || revoked.Validated {
		t.Fatal("revocation did not reach the older version", e)
	}
	reconnected := consent(p.VersionID, "team", revoked.Version)
	previous, e := plugins.GetAccount(ctx, w, actor, "", p.ID, old)
	if e != nil || previous.CredentialID() != reconnected.CredentialID() || !previous.Enabled || !previous.Validated || len(previous.Tools) == 0 {
		t.Fatal("same-account reconnect did not restore the older validated catalogue", e)
	}
	replacement := consent(p.VersionID, "private", reconnected.Version)
	previous, e = plugins.GetAccount(ctx, w, actor, "", p.ID, old)
	if e != nil || previous.ExternalAccount != "team" || replacement.ExternalAccount != "private" || previous.CredentialID() == replacement.CredentialID() {
		t.Fatal("new account changed the prior authorization", e)
	}
}

func authorizeLedgerAccount(t *testing.T, ctx context.Context, plugins *service.PluginService, f *oauthLedger, w, actor, plugin, version, identity string, revision int64) service.PluginAccount {
	t.Helper()
	authorization, e := plugins.AuthorizeOAuth(ctx, w, actor, "browser", "", plugin, service.PluginAccountPut{Name: identity, PluginVersionID: version, Version: revision})
	if e != nil {
		t.Fatal(e)
	}
	req, e := http.NewRequestWithContext(ctx, "GET", authorization, nil)
	if e != nil {
		t.Fatal(e)
	}
	req.AddCookie(&http.Cookie{Name: "ledger_login", Value: identity})
	browser := *f.Client()
	browser.CheckRedirect = func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }
	response, e := browser.Do(req)
	if e != nil {
		t.Fatal(e)
	}
	if e = response.Body.Close(); e != nil {
		t.Fatal(e)
	}
	redirect, e := url.Parse(response.Header.Get("Location"))
	if e != nil {
		t.Fatal(e)
	}
	a, e := plugins.CompleteOAuth(ctx, actor, "browser", redirect.Query().Get("state"), redirect.Query().Get("code"), f.URL)
	if e != nil {
		t.Fatal(e)
	}
	return a
}
