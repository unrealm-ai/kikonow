package repository

import (
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"net/netip"
	"strings"
	"testing"

	"github.com/unrealm-ai/kikoteam/backend/internal/platform/controller"
	"github.com/unrealm-ai/kikoteam/backend/internal/platform/service"
)

func TestLocalFirstRunHTTP(t *testing.T) {
	for _, action := range []string{"empty", "existing"} {
		t.Run(action, func(t *testing.T) {
			ctx, db := t.Context(), workspaceTestDB(t)
			auth := &AuthStore{DB: db}
			store := &LocalFirstRunStore{Auth: auth}
			first := &service.LocalFirstRun{Store: store, Password: "kiko"}
			if action == "existing" {
				insertWorkspaceAccount(t, db, service.NewID(), "existing@example.test")
				raw, err := first.Initialize(ctx)
				if err != nil || raw != "" {
					t.Fatalf("existing database entered setup: err=%v", err)
				}
				return
			}
			raw, err := first.Initialize(ctx)
			if err != nil || len(raw) != 64 {
				t.Fatalf("first run token not issued: %v", err)
			}
			var w string
			if err := db.QueryRow("SELECT workspace_id FROM platform_local_first_run").Scan(&w); err != nil {
				t.Fatal(err)
			}
			if worked, err := (&HostedAssistantStore{DB: db}).ProvisionNext(ctx); err != nil || !worked {
				t.Fatal("assistant was not provisioned", err)
			}
			const origin = "https://kiko.example.test"
			h := (&controller.Server{Auth: &service.AuthService{Store: auth}, Origin: origin,
				LocalFirstRun: first, Assistants: &HostedAssistantStore{DB: db}, Workspaces: &service.WorkspaceService{Store: NewWorkspaceStore(db)}}).Handler()
			request := func(method, path, body, cookie, from string, status int) *httptest.ResponseRecorder {
				t.Helper()
				req := httptest.NewRequest(method, origin+path, strings.NewReader(body))
				req.Header.Set("Origin", from)
				req.Header.Set("X-CSRF-Protection", "1")
				if cookie != "" {
					req.Header.Set("Cookie", cookie)
				}
				result := httptest.NewRecorder()
				h.ServeHTTP(result, req)
				if result.Code != status {
					t.Fatalf("%s %s: %d, want %d (%s)", method, path, result.Code, status, result.Body)
				}
				return result
			}

			exchange := `{"token":"` + raw + `"}`
			request(http.MethodPost, "/api/v1/auth/local-first-run", exchange, "", "http://other.test", 403)
			issued := request(http.MethodPost, "/api/v1/auth/local-first-run", exchange, "", origin, 204)
			cookies := issued.Result().Cookies()
			if len(cookies) != 1 || !cookies[0].HttpOnly || cookies[0].SameSite != http.SameSiteStrictMode || cookies[0].Value == raw {
				t.Fatal("invalid session cookie")
			}
			request(http.MethodPost, "/api/v1/auth/local-first-run", exchange, "", origin, 401)
			cookie := cookies[0].Name + "=" + cookies[0].Value
			var me struct {
				User service.Account
			}
			if err := json.Unmarshal(request("GET", "/api/v1/me", "", cookie, origin, 200).Body.Bytes(), &me); err != nil || !me.User.IsPlatformAdmin || me.User.Name != "kiko" {
				t.Fatal("bootstrap should log in as local admin", me.User.Name, err)
			}
			request("POST", "/api/v1/auth/sessions", `{"email":"kiko@localhost","method":"password","password":"kiko"}`, "", origin, 200)
			assistant := "/api/v1/workspaces/" + w + "/assistant"
			var entry service.AssistantEntry
			result := request("GET", assistant, "", cookie, origin, 200)
			if err := json.Unmarshal(result.Body.Bytes(), &entry); err != nil || entry.AgentID == "" || strings.Contains(result.Body.String(), "local_codex_offer") {
				t.Fatal("assistant missing or obsolete model offer returned", err)
			}
			request("POST", "/api/v1/workspaces/"+w+"/local-first-run/codex", `{"accept":true}`, cookie, origin, 404)

			again, err := first.Initialize(ctx)
			if err != nil || again != "" {
				t.Fatal("second startup should not create a login or detect Codex again", err)
			}
		})
	}
}

func TestLocalFirstRunDeploymentBoundary(t *testing.T) {
	if !service.LocalFirstRunEnabled("https://kiko.example.test", "10.0.0.0/8", "1") ||
		service.LocalFirstRunEnabled("http://localhost:18080", "", "") {
		t.Fatal("launcher gate must be explicit but independent of bind address")
	}

	h := (&controller.Server{Origin: "https://example.test"}).Handler()
	r := httptest.NewRequest("POST", "https://example.test/api/v1/auth/local-first-run", strings.NewReader(`{}`))
	r.Header.Set("X-CSRF-Protection", "1")
	res := httptest.NewRecorder()
	h.ServeHTTP(res, r)
	if res.Code != 404 {
		t.Fatal("non-local deployment exposed local first-run route", res.Code)
	}
}

func TestHostInstallIPBrowserRegistration(t *testing.T) {
	db := workspaceTestDB(t)
	auth := &AuthStore{DB: db, HostInstall: true}
	server := httptest.NewServer((&controller.Server{Auth: &service.AuthService{Store: auth}, DynamicIPOrigin: true}).Handler())
	defer server.Close()
	const origin = "http://192.0.2.44:18080"
	for _, tc := range []struct {
		from, csrf string
		want       int
	}{
		{"http://192.0.2.45:18080", "1", 403},
		{"http://192.0.2.44:18081", "1", 403},
		{origin, "", 403},
		{origin, "1", 201},
	} {
		b := strings.NewReader(`{"email":"ip-registration@example.test","name":"Host Admin","method":"password","password":"ordinary-test-password"}`)
		r, err := http.NewRequest("POST", server.URL+"/api/v1/auth/registrations", b)
		if err != nil {
			t.Fatal(err)
		}
		r.Host = "192.0.2.44:18080"
		r.Header.Set("X-CSRF-Protection", tc.csrf)
		r.Header.Set("Origin", tc.from)
		w, err := server.Client().Do(r)
		if err != nil {
			t.Fatal(err)
		}
		body, err := io.ReadAll(w.Body)
		_ = w.Body.Close()
		if err != nil {
			t.Fatal(err)
		}
		if w.StatusCode != tc.want {
			t.Fatalf("%s csrf=%q got %d want %d: %s", tc.from, tc.csrf, w.StatusCode, tc.want, body)
		}
		if w.StatusCode == 201 {
			cookies := w.Cookies()
			if len(cookies) != 1 || cookies[0].Secure || !cookies[0].HttpOnly || cookies[0].SameSite != http.SameSiteStrictMode {
				t.Fatal("direct IP cookies must be usable over HTTP but remain HttpOnly/SameSite")
			}
		}
	}
}

func TestHostConfiguredDomainBrowserLogin(t *testing.T) {
	ctx, db := t.Context(), workspaceTestDB(t)
	auth := &AuthStore{DB: db, HostInstall: true}
	a := service.Account{ID: service.NewID(), Name: "Host", Email: "host-domain@example.test"}
	const password = "ordinary-test-password"
	svc := &service.AuthService{Store: auth}
	admin, _, err := svc.RegisterWithPassword(ctx, a.Email, a.Name, password, "test")
	if err != nil {
		t.Fatal(err)
	}
	const configured = "https://kiko.example.test"
	settings := &TaskLinkSettingsStore{DB: db}
	if _, err := settings.SaveAdmin(ctx, admin.ID, 0, configured, false); err != nil {
		t.Fatal(err)
	}
	srv := httptest.NewServer((&controller.Server{Auth: svc, DynamicIPOrigin: true,
		TrustedProxies: []netip.Prefix{netip.MustParsePrefix("127.0.0.0/8")}, PublicOriginLookup: settings.PublicOrigin}).Handler())
	defer srv.Close()
	for _, tc := range []struct {
		host, origin string
		want         int
	}{
		{"unconfigured.example.test", configured, 403},
		{"kiko.example.test", "https://unconfigured.example.test", 403},
		{"kiko.example.test", configured, 200},
	} {
		req, err := http.NewRequest("POST", srv.URL+"/api/v1/auth/sessions", strings.NewReader(`{"email":"host-domain@example.test","password":"ordinary-test-password","method":"password"}`))
		if err != nil {
			t.Fatal(err)
		}
		req.Host = tc.host
		req.Header.Set("Origin", tc.origin)
		req.Header.Set("X-CSRF-Protection", "1")
		req.Header.Set("X-Forwarded-Proto", "https")
		resp, err := srv.Client().Do(req)
		if err != nil {
			t.Fatal(err)
		}
		body, readErr := io.ReadAll(resp.Body)
		_ = resp.Body.Close()
		if readErr != nil || resp.StatusCode != tc.want {
			t.Fatalf("%s: got %d, want %d: %s (%v)", tc.host, resp.StatusCode, tc.want, body, readErr)
		}
		if tc.want == 200 {
			cookies := resp.Cookies()
			if len(cookies) != 1 || !cookies[0].Secure || !cookies[0].HttpOnly || cookies[0].SameSite != http.SameSiteStrictMode {
				t.Fatal("expected secure session cookie behind configured HTTPS proxy")
			}
		}
	}
}
