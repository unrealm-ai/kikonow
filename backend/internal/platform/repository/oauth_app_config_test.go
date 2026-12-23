package repository

import (
	"bytes"
	"context"
	"encoding/json"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/unrealm-ai/kikoteam/backend/internal/platform/controller"
	"github.com/unrealm-ai/kikoteam/backend/internal/platform/service"
)

const testGitHubRedirect = "https://kiko.example/api/v1/auth/callbacks/plugin-oauth"

func TestGitHubOAuthAppAdminHTTPStorageAndDisable(t *testing.T) {
	db, _, _, _, actor, _, cookie := managerFixture(t)
	ctx := context.Background()
	s := &service.OAuthAppService{Store: &OAuthAppStore{DB: db}, Secret: []byte(strings.Repeat("k", 40)),
		RedirectURI: testGitHubRedirect}
	h := (&controller.Server{OAuthApps: s, Auth: &service.AuthService{Store: &AuthStore{DB: db}}, Origin: "https://kiko.example"}).Handler()
	do := func(method, body string, auth, csrf bool, want int) service.OAuthAppStatus {
		t.Helper()
		r := httptest.NewRequest(method, "/api/v1/platform/oauth-apps/github", strings.NewReader(body))
		if auth {
			r.Header.Set("Cookie", cookie)
		}
		if csrf {
			r.Header.Set("X-CSRF-Protection", "1")
			r.Header.Set("Origin", "https://kiko.example")
		}
		w := httptest.NewRecorder()
		h.ServeHTTP(w, r)
		if w.Code != want || w.Header().Get("Cache-Control") != "no-store" || strings.Contains(w.Body.String(), "private-credential") {
			t.Fatalf("HTTP status=%d wanted=%d; unexpected cache or response metadata", w.Code, want)
		}
		var out service.OAuthAppStatus
		if want == 200 {
			if err := json.Unmarshal(w.Body.Bytes(), &out); err != nil {
				t.Fatal(err)
			}
		}
		return out
	}
	do("GET", "", false, false, 401)
	do("GET", "", true, false, 403) // Workspace owner is not a platform admin.
	reviewExec(t, db, `UPDATE platform_accounts SET is_platform_admin=true WHERE id=$1`, actor)
	got := do("GET", "", true, false, 200)
	if got.Version != 0 || got.Source != "unset" || got.Enabled || got.HasClientSecret || got.ClientID != "" || got.RedirectURI != testGitHubRedirect {
		t.Fatal("unset settings unexpectedly enabled", got)
	}
	do("PATCH", `{"expected_version":0,"enabled":false}`, true, false, 403)
	do("PATCH", `{"expected_version":0,"enabled":true,"clear_client_secret":true}`, true, true, 400)
	do("PATCH", `{"enabled":true}`, true, true, 400)
	do("PATCH", `{"expected_version":0,"enabled":true}`, true, true, 400)
	got = do("PATCH", `{"expected_version":0,"enabled":true,"client_id":"fixture-app","client_secret":"fixture-private-credential"}`, true, true, 200)
	if got.Version != 1 || got.Source != "database" || !got.Enabled || !got.HasClientSecret {
		t.Fatal("database settings not written", got)
	}
	var ciphertext []byte
	if err := db.QueryRowContext(ctx, `SELECT client_secret FROM platform_oauth_app_configs WHERE provider='github' AND purpose='plugin'`).Scan(&ciphertext); err != nil || len(ciphertext) < 28 || bytes.Contains(ciphertext, []byte("fixture-private-credential")) {
		t.Fatal("missing encryption", err)
	}
	do("PATCH", `{"expected_version":0,"enabled":false}`, true, true, 409)
	do("PATCH", `{"expected_version":1,"enabled":true,"client_id":"different-app"}`, true, true, 400)
	got = do("PATCH", `{"expected_version":1,"enabled":false,"client_id":"different-app"}`, true, true, 200)
	if got.Version != 2 || got.Source != "database" || got.Enabled || got.HasClientSecret || got.ClientID != "different-app" {
		t.Fatal("explicit disabled rotation reused credentials or fell back into the environment", got)
	}
	got = do("PATCH", `{"expected_version":2,"enabled":false,"clear_client_secret":true}`, true, true, 200)
	if got.Version != 3 || got.HasClientSecret {
		t.Fatal("explicit clear failed", got)
	}
}
