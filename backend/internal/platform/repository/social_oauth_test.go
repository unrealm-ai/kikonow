package repository

import (
	"bytes"
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"

	"github.com/unrealm-ai/kikonow/backend/internal/platform/controller"
	"github.com/unrealm-ai/kikonow/backend/internal/platform/integration"
	mprepo "github.com/unrealm-ai/kikonow/backend/internal/platform/modelproxy/repository"
	"github.com/unrealm-ai/kikonow/backend/internal/platform/service"
)

const (
	testGoogleAuthRedirect = "https://kiko.example/api/v1/auth/callbacks/google"
	testGitHubAuthRedirect = "https://kiko.example/api/v1/auth/callbacks/github"
)

type fakeSocialProviderServer struct {
	mu       sync.Mutex
	google   map[string]service.SocialOAuthProfile
	github   map[string]service.SocialOAuthProfile
	lastPKCE string
}

func (f *fakeSocialProviderServer) start(t *testing.T) *httptest.Server {
	t.Helper()
	return httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		f.mu.Lock()
		defer f.mu.Unlock()
		switch r.URL.Path {
		case "/google/token":
			if err := r.ParseForm(); err != nil {
				http.Error(w, "bad form", http.StatusBadRequest)
				return
			}
			f.lastPKCE = r.Form.Get("code_verifier")
			code := r.Form.Get("code")
			if _, ok := f.google[code]; !ok {
				w.WriteHeader(http.StatusBadRequest)
				writeWechatTestJSON(t, w, map[string]any{"error": "invalid_grant"})
				return
			}
			writeWechatTestJSON(t, w, map[string]any{"access_token": "gtok-" + code, "token_type": "Bearer"})
		case "/google/userinfo":
			code := strings.TrimPrefix(r.Header.Get("Authorization"), "Bearer gtok-")
			p := f.google[code]
			writeWechatTestJSON(t, w, map[string]any{
				"sub":            p.ProviderUserID,
				"name":           p.DisplayName,
				"email":          p.Email,
				"email_verified": p.EmailVerified,
				"picture":        p.AvatarURL,
			})
		case "/github/token":
			if err := r.ParseForm(); err != nil {
				http.Error(w, "bad form", http.StatusBadRequest)
				return
			}
			code := r.Form.Get("code")
			if _, ok := f.github[code]; !ok {
				writeWechatTestJSON(t, w, map[string]any{"error": "bad_verification_code"})
				return
			}
			writeWechatTestJSON(t, w, map[string]any{"access_token": "ghtok-" + code, "token_type": "bearer"})
		case "/github/user":
			code := strings.TrimPrefix(r.Header.Get("Authorization"), "Bearer ghtok-")
			p := f.github[code]
			idNum := int64(90001)
			if p.ProviderUserID == "90002" {
				idNum = 90002
			} else if p.ProviderUserID == "90003" {
				idNum = 90003
			}
			writeWechatTestJSON(t, w, map[string]any{
				"id":         idNum,
				"login":      p.Login,
				"name":       p.DisplayName,
				"avatar_url": p.AvatarURL,
			})
		case "/github/user/emails":
			code := strings.TrimPrefix(r.Header.Get("Authorization"), "Bearer ghtok-")
			p := f.github[code]
			var items []map[string]any
			if p.Email != "" {
				items = append(items, map[string]any{
					"email":    p.Email,
					"primary":  true,
					"verified": p.EmailVerified,
				})
			}
			writeWechatTestJSON(t, w, items)
		default:
			http.NotFound(w, r)
		}
	}))
}

func TestGoogleAndGitHubLoginConfigRegistrationBindingAndAntiLockout(t *testing.T) {
	db, _, _, _, adminID, _, adminCookie := managerFixture(t)
	reviewExec(t, db, `UPDATE platform_accounts SET is_platform_admin=true WHERE id=$1`, adminID)
	reviewExec(t, db, `INSERT INTO platform_admin_state(singleton, initialized_by, initialized_at) VALUES(true, $1, now()) ON CONFLICT (singleton) DO UPDATE SET initialized_by=$1, initialized_at=now()`, adminID)
	var adminEmail string
	if err := db.QueryRowContext(context.Background(), `SELECT email FROM platform_accounts WHERE id=$1`, adminID).Scan(&adminEmail); err != nil {
		t.Fatal(err)
	}

	fakeProviders := &fakeSocialProviderServer{
		google: map[string]service.SocialOAuthProfile{
			"g-new-1": {
				ProviderUserID: "sub-google-new-1",
				Email:          "google.new@example.test",
				EmailVerified:  true,
				DisplayName:    "Google Newcomer",
				AvatarURL:      "https://lh3.googleusercontent.com/a/new1",
			},
			"g-return-1": {
				ProviderUserID: "sub-google-new-1",
				Email:          "google.new@example.test",
				EmailVerified:  true,
				DisplayName:    "Google Newcomer Updated",
				AvatarURL:      "https://lh3.googleusercontent.com/a/new1v2",
			},
			"g-existing-email": {
				ProviderUserID: "sub-google-collision",
				Email:          adminEmail,
				EmailVerified:  true,
				DisplayName:    "Collision Attempt",
			},
			"g-bind-admin": {
				ProviderUserID: "sub-google-admin",
				Email:          "admin.google@example.test",
				EmailVerified:  true,
				DisplayName:    "Admin Google",
			},
			"g-legal": {
				ProviderUserID: "sub-google-legal",
				Email:          "legal.google@example.test",
				EmailVerified:  true,
				DisplayName:    "Legal Google",
			},
		},
		github: map[string]service.SocialOAuthProfile{
			"gh-new-no-email": {
				ProviderUserID: "90001",
				Login:          "octo-private",
				DisplayName:    "Octo Private",
				AvatarURL:      "https://avatars.githubusercontent.com/u/90001?v=4",
			},
			"gh-bind-user": {
				ProviderUserID: "90002",
				Login:          "octo-bound",
				DisplayName:    "Octo Bound",
				Email:          "octo.bound@example.test",
				EmailVerified:  true,
			},
		},
	}
	srv := fakeProviders.start(t)
	defer srv.Close()

	secret := []byte(strings.Repeat("s", 40))
	authStore := &AuthStore{DB: db, InitCredits: mprepo.Signup, RewardReferral: mprepo.RewardReferral}
	mailSettings := &service.MailSettingsService{Store: &MailSettingsStore{DB: db}, Secret: secret}
	legalSettings := &service.LegalSettingsService{Store: &LegalSettingsStore{DB: db}, Site: &service.SiteSettingsService{Store: &SiteSettingsStore{DB: db}}}
	oauthApps := &service.OAuthAppService{
		Store:                 &OAuthAppStore{DB: db},
		Secret:                secret,
		GoogleRedirectURI:     testGoogleAuthRedirect,
		GitHubAuthRedirectURI: testGitHubAuthRedirect,
	}
	socialOAuth := &service.SocialOAuthService{
		Store: &SocialOAuthStore{
			DB:             db,
			InitCredits:    mprepo.Signup,
			RewardReferral: mprepo.RewardReferral,
			OAuthApps:      oauthApps,
		},
		OAuthApps: oauthApps,
		GoogleProvider: &integration.GoogleOAuthClient{
			HTTP:        srv.Client(),
			TokenURL:    srv.URL + "/google/token",
			UserInfoURL: srv.URL + "/google/userinfo",
		},
		GitHubProvider: &integration.GitHubAuthOAuthClient{
			HTTP:     srv.Client(),
			TokenURL: srv.URL + "/github/token",
			APIBase:  srv.URL + "/github",
		},
		ReadLegalPolicy: legalSettings.ConsentPolicy,
	}
	handler := (&controller.Server{
		Auth:          &service.AuthService{Store: authStore, Secret: secret, ReadMailPolicy: mailSettings.Policy, ReadLegalPolicy: legalSettings.ConsentPolicy},
		Workspaces:    &service.WorkspaceService{Store: NewWorkspaceStore(db), PublicURL: "https://kiko.example", ReadMailPolicy: mailSettings.Policy, MailSecret: secret},
		Admin:         &service.AdminService{Store: &AdminStore{DB: db}},
		MailSettings:  mailSettings,
		OAuthApps:     oauthApps,
		SocialOAuth:   socialOAuth,
		Legal:         legalSettings,
		Origin:        "https://kiko.example",
		SecureCookies: true,
	}).Handler()

	doJSON := func(method, path string, body any, cookie string) *httptest.ResponseRecorder {
		var reader *bytes.Reader
		if body == nil {
			reader = bytes.NewReader(nil)
		} else {
			raw, err := json.Marshal(body)
			if err != nil {
				t.Fatal(err)
			}
			reader = bytes.NewReader(raw)
		}
		req := httptest.NewRequest(method, path, reader)
		req.Header.Set("Origin", "https://kiko.example")
		if method != http.MethodGet && method != http.MethodHead {
			req.Header.Set("X-CSRF-Protection", "1")
			req.Header.Set("Content-Type", "application/json")
		}
		if cookie != "" {
			req.Header.Set("Cookie", cookie)
		}
		rec := httptest.NewRecorder()
		handler.ServeHTTP(rec, req)
		return rec
	}

	// 1. Before configuration: auth options report google_login_enabled=false, github_login_enabled=false.
	optRes := doJSON(http.MethodGet, "/api/v1/auth/options", nil, "")
	if optRes.Code != 200 || !strings.Contains(optRes.Body.String(), `"google_login_enabled":false`) || !strings.Contains(optRes.Body.String(), `"github_login_enabled":false`) {
		t.Fatalf("expected google/github disabled, got %d %s", optRes.Code, optRes.Body.String())
	}
	if startRes := doJSON(http.MethodPost, "/api/v1/auth/oauth/google/start", map[string]any{"purpose": "login"}, ""); startRes.Code != 403 {
		t.Fatalf("expected 403 when google disabled, got %d %s", startRes.Code, startRes.Body.String())
	}

	// 2. Admin configures Google & GitHub login apps independently of plugin OAuth.
	gGet := doJSON(http.MethodGet, "/api/v1/platform/oauth-apps/google", nil, adminCookie)
	if gGet.Code != 200 || !strings.Contains(gGet.Body.String(), testGoogleAuthRedirect) {
		t.Fatalf("unexpected google app get: %d %s", gGet.Code, gGet.Body.String())
	}
	gPatch := doJSON(http.MethodPatch, "/api/v1/platform/oauth-apps/google", map[string]any{
		"expected_version": 0,
		"enabled":          true,
		"client_id":        "google-client-1.apps.googleusercontent.com",
		"client_secret":    "google-secret-1",
	}, adminCookie)
	if gPatch.Code != 200 || strings.Contains(gPatch.Body.String(), "google-secret-1") {
		t.Fatalf("google patch failed or leaked secret: %d %s", gPatch.Code, gPatch.Body.String())
	}
	ghPatch := doJSON(http.MethodPatch, "/api/v1/platform/oauth-apps/github-auth", map[string]any{
		"expected_version": 0,
		"enabled":          true,
		"client_id":        "gh-login-client-1",
		"client_secret":    "gh-login-secret-1",
	}, adminCookie)
	if ghPatch.Code != 200 || strings.Contains(ghPatch.Body.String(), "gh-login-secret-1") {
		t.Fatalf("github-auth patch failed or leaked secret: %d %s", ghPatch.Code, ghPatch.Body.String())
	}

	// Plugin GitHub OAuth remains untouched and disabled.
	pluginGh := doJSON(http.MethodGet, "/api/v1/platform/oauth-apps/github", nil, adminCookie)
	if pluginGh.Code != 200 || !strings.Contains(pluginGh.Body.String(), `"enabled":false`) || !strings.Contains(pluginGh.Body.String(), `"purpose":"plugin"`) {
		t.Fatalf("github plugin oauth should remain independent and disabled: %d %s", pluginGh.Code, pluginGh.Body.String())
	}

	// Auth options now report both enabled.
	optRes = doJSON(http.MethodGet, "/api/v1/auth/options", nil, "")
	if optRes.Code != 200 || !strings.Contains(optRes.Body.String(), `"google_login_enabled":true`) || !strings.Contains(optRes.Body.String(), `"github_login_enabled":true`) {
		t.Fatalf("expected google/github enabled, got %d %s", optRes.Code, optRes.Body.String())
	}

	// 3. Google first-time login creates verified-email account + personal workspace + PKCE S256 check.
	startG := doJSON(http.MethodPost, "/api/v1/auth/oauth/google/start", map[string]any{"purpose": "login"}, "")
	if startG.Code != 201 {
		t.Fatalf("start google login failed: %d %s", startG.Code, startG.Body.String())
	}
	var startData service.SocialOAuthStartResult
	mustUnmarshalJSON(t, startG.Body.Bytes(), &startData)
	authURL := mustParseURL(t, startData.AuthorizeURL)
	state := authURL.Query().Get("state")
	if state == "" || authURL.Query().Get("code_challenge_method") != "S256" || authURL.Query().Get("code_challenge") == "" {
		t.Fatalf("expected PKCE S256 in Google authorize_url: %s", startData.AuthorizeURL)
	}
	// Wrong secret rejected on complete.
	if badSec := doJSON(http.MethodPost, "/api/v1/auth/oauth/google/complete", map[string]any{
		"attempt_id":     startData.AttemptID,
		"attempt_secret": strings.Repeat("x", 64),
	}, ""); badSec.Code != 404 {
		t.Fatalf("expected 404 for wrong attempt_secret, got %d", badSec.Code)
	}
	// Callback verifies code and renders bridge HTML.
	cbReq := httptest.NewRequest(http.MethodGet, "/api/v1/auth/callbacks/google?code=g-new-1&state="+state, nil)
	cbRec := httptest.NewRecorder()
	handler.ServeHTTP(cbRec, cbReq)
	if cbRec.Code != 200 || !strings.Contains(cbRec.Body.String(), "kiko:oauth-auth-callback") || fakeProviders.lastPKCE == "" {
		t.Fatalf("google callback failed: %d pkce=%q body=%s", cbRec.Code, fakeProviders.lastPKCE, cbRec.Body.String())
	}
	// Complete creates account + sets SameSite=Strict session cookie.
	compG := doJSON(http.MethodPost, "/api/v1/auth/oauth/google/complete", map[string]any{
		"attempt_id":     startData.AttemptID,
		"attempt_secret": startData.AttemptSecret,
	}, "")
	if compG.Code != 200 {
		t.Fatalf("complete google login failed: %d %s", compG.Code, compG.Body.String())
	}
	var compData service.SocialOAuthCompleteResult
	mustUnmarshalJSON(t, compG.Body.Bytes(), &compData)
	if compData.Status != "completed" || compData.IsNewUser == nil || !*compData.IsNewUser || compData.User == nil || compData.User.Email != "google.new@example.test" || !compData.User.EmailVerified || !compData.User.GoogleBound {
		t.Fatalf("unexpected google complete payload: %+v", compData)
	}
	googleCookies := recorderCookies(t, compG)
	if len(googleCookies) != 1 || googleCookies[0].Name != "kiko_session" || googleCookies[0].SameSite != http.SameSiteStrictMode {
		t.Fatalf("missing strict session cookie: %+v", googleCookies)
	}
	googleUserCookie := googleCookies[0].String()
	googleUserID := compData.User.ID

	// Replaying completed attempt returns 410.
	if replay := doJSON(http.MethodPost, "/api/v1/auth/oauth/google/complete", map[string]any{
		"attempt_id":     startData.AttemptID,
		"attempt_secret": startData.AttemptSecret,
	}, ""); replay.Code != 410 {
		t.Fatalf("expected 410 on replay, got %d", replay.Code)
	}

	// 4. Returning Google user logs into the same account without duplicating.
	startG2 := doJSON(http.MethodPost, "/api/v1/auth/oauth/google/start", map[string]any{"purpose": "login"}, "")
	var startData2 service.SocialOAuthStartResult
	mustUnmarshalJSON(t, startG2.Body.Bytes(), &startData2)
	state2 := mustParseURL(t, startData2.AuthorizeURL).Query().Get("state")
	handler.ServeHTTP(httptest.NewRecorder(), httptest.NewRequest(http.MethodGet, "/api/v1/auth/callbacks/google?code=g-return-1&state="+state2, nil))
	compG2 := doJSON(http.MethodPost, "/api/v1/auth/oauth/google/complete", map[string]any{
		"attempt_id":     startData2.AttemptID,
		"attempt_secret": startData2.AttemptSecret,
	}, "")
	var compData2 service.SocialOAuthCompleteResult
	mustUnmarshalJSON(t, compG2.Body.Bytes(), &compData2)
	if compG2.Code != 200 || compData2.IsNewUser == nil || *compData2.IsNewUser || compData2.User == nil || compData2.User.ID != googleUserID {
		t.Fatalf("expected returning google user %s, got %d %+v", googleUserID, compG2.Code, compData2)
	}

	// 5. Email collision with existing account is rejected (no silent account merge/takeover).
	startColl := doJSON(http.MethodPost, "/api/v1/auth/oauth/google/start", map[string]any{"purpose": "login"}, "")
	var collData service.SocialOAuthStartResult
	mustUnmarshalJSON(t, startColl.Body.Bytes(), &collData)
	collState := mustParseURL(t, collData.AuthorizeURL).Query().Get("state")
	handler.ServeHTTP(httptest.NewRecorder(), httptest.NewRequest(http.MethodGet, "/api/v1/auth/callbacks/google?code=g-existing-email&state="+collState, nil))
	compColl := doJSON(http.MethodPost, "/api/v1/auth/oauth/google/complete", map[string]any{
		"attempt_id":     collData.AttemptID,
		"attempt_secret": collData.AttemptSecret,
	}, "")
	if compColl.Code != 409 || !strings.Contains(compColl.Body.String(), "oauth_email_account_exists") {
		t.Fatalf("expected 409 oauth_email_account_exists, got %d %s", compColl.Code, compColl.Body.String())
	}

	// 6. GitHub login without verified public email creates an email-less account + workspace cleanly.
	startGH := doJSON(http.MethodPost, "/api/v1/auth/oauth/github/start", map[string]any{"purpose": "login"}, "")
	var ghStart service.SocialOAuthStartResult
	mustUnmarshalJSON(t, startGH.Body.Bytes(), &ghStart)
	ghState := mustParseURL(t, ghStart.AuthorizeURL).Query().Get("state")
	handler.ServeHTTP(httptest.NewRecorder(), httptest.NewRequest(http.MethodGet, "/api/v1/auth/callbacks/github?code=gh-new-no-email&state="+ghState, nil))
	compGH := doJSON(http.MethodPost, "/api/v1/auth/oauth/github/complete", map[string]any{
		"attempt_id":     ghStart.AttemptID,
		"attempt_secret": ghStart.AttemptSecret,
	}, "")
	if compGH.Code != 200 {
		t.Fatalf("github login failed: %d %s", compGH.Code, compGH.Body.String())
	}
	var ghComp service.SocialOAuthCompleteResult
	mustUnmarshalJSON(t, compGH.Body.Bytes(), &ghComp)
	if ghComp.User == nil || ghComp.User.Email != "" || !ghComp.User.GitHubBound || ghComp.User.GitHubLogin != "octo-private" {
		t.Fatalf("unexpected github user: %+v", ghComp.User)
	}
	ghCookies := recorderCookies(t, compGH)
	if len(ghCookies) != 1 {
		t.Fatalf("expected github session cookie, got %+v", ghCookies)
	}
	ghUserCookie := ghCookies[0].String()

	// 7. Unbind anti-lockout: Google-only user cannot unbind Google until binding GitHub (or password).
	if unbindErr := doJSON(http.MethodDelete, "/api/v1/me/oauth-identities/google", nil, googleUserCookie); unbindErr.Code != 409 {
		t.Fatalf("expected 409 unbind guard for google-only account, got %d %s", unbindErr.Code, unbindErr.Body.String())
	}
	// Bind GitHub to Google user, then unbinding Google succeeds!
	startBind := doJSON(http.MethodPost, "/api/v1/auth/oauth/github/start", map[string]any{"purpose": "bind"}, googleUserCookie)
	if startBind.Code != 201 {
		t.Fatalf("start github bind failed: %d %s", startBind.Code, startBind.Body.String())
	}
	var bindStart service.SocialOAuthStartResult
	mustUnmarshalJSON(t, startBind.Body.Bytes(), &bindStart)
	bindState := mustParseURL(t, bindStart.AuthorizeURL).Query().Get("state")
	handler.ServeHTTP(httptest.NewRecorder(), httptest.NewRequest(http.MethodGet, "/api/v1/auth/callbacks/github?code=gh-bind-user&state="+bindState, nil))
	// Completing bind with another user's cookie fails with 403.
	if crossBind := doJSON(http.MethodPost, "/api/v1/auth/oauth/github/complete", map[string]any{
		"attempt_id":     bindStart.AttemptID,
		"attempt_secret": bindStart.AttemptSecret,
	}, ghUserCookie); crossBind.Code != 403 {
		t.Fatalf("expected 403 cross-user bind, got %d %s", crossBind.Code, crossBind.Body.String())
	}
	compBind := doJSON(http.MethodPost, "/api/v1/auth/oauth/github/complete", map[string]any{
		"attempt_id":     bindStart.AttemptID,
		"attempt_secret": bindStart.AttemptSecret,
	}, googleUserCookie)
	if compBind.Code != 200 || !strings.Contains(compBind.Body.String(), `"bound":true`) || !strings.Contains(compBind.Body.String(), `"can_unbind":true`) {
		t.Fatalf("github bind complete failed: %d %s", compBind.Code, compBind.Body.String())
	}
	if unbindOK := doJSON(http.MethodDelete, "/api/v1/me/oauth-identities/google", nil, googleUserCookie); unbindOK.Code != 204 {
		t.Fatalf("expected 204 unbind google after binding github, got %d %s", unbindOK.Code, unbindOK.Body.String())
	}

	// 8. Legal consent enforcement preserves verified attempt so user can check consent and retry complete.
	reviewExec(t, db, `INSERT INTO platform_legal_settings(singleton,version,enabled,require_consent_on_register,documents,updated_by)
 VALUES(true,1,true,true,'[{"slug":"terms","builtin":true,"enabled":true,"require_consent":true,"show_in_footer":true,"title_zh":"用户协议","title_en":"Terms","content_zh":"正文","content_en":"Body"}]'::jsonb,$1)
 ON CONFLICT(singleton) DO UPDATE SET enabled=true,require_consent_on_register=true,documents=EXCLUDED.documents`, adminID)
	startLegal := doJSON(http.MethodPost, "/api/v1/auth/oauth/google/start", map[string]any{"purpose": "login"}, "")
	var legalStart service.SocialOAuthStartResult
	mustUnmarshalJSON(t, startLegal.Body.Bytes(), &legalStart)
	legalState := mustParseURL(t, legalStart.AuthorizeURL).Query().Get("state")
	handler.ServeHTTP(httptest.NewRecorder(), httptest.NewRequest(http.MethodGet, "/api/v1/auth/callbacks/google?code=g-legal&state="+legalState, nil))
	if noConsent := doJSON(http.MethodPost, "/api/v1/auth/oauth/google/complete", map[string]any{
		"attempt_id":     legalStart.AttemptID,
		"attempt_secret": legalStart.AttemptSecret,
	}, ""); noConsent.Code != 400 || !strings.Contains(noConsent.Body.String(), "agreements_acceptance_required") {
		t.Fatalf("expected 400 agreements_acceptance_required, got %d %s", noConsent.Code, noConsent.Body.String())
	}
	if withConsent := doJSON(http.MethodPost, "/api/v1/auth/oauth/google/complete", map[string]any{
		"attempt_id":          legalStart.AttemptID,
		"attempt_secret":      legalStart.AttemptSecret,
		"agreements_accepted": true,
	}, ""); withConsent.Code != 200 {
		t.Fatalf("expected 200 after accepting legal agreements, got %d %s", withConsent.Code, withConsent.Body.String())
	}

	// 9. Admin anti-lockout: if the only admin can only sign in via GitHub, disabling GitHub returns 409.
	reviewExec(t, db, `UPDATE platform_accounts SET is_platform_admin=false WHERE id=$1`, adminID)
	reviewExec(t, db, `UPDATE platform_accounts SET is_platform_admin=true WHERE id=$1`, ghComp.User.ID)
	if disableBlocked := doJSON(http.MethodPatch, "/api/v1/platform/oauth-apps/github-auth", map[string]any{
		"expected_version": 1,
		"enabled":          false,
	}, ghUserCookie); disableBlocked.Code != 409 || !strings.Contains(disableBlocked.Body.String(), "platform_admin_login_required") {
		t.Fatalf("expected 409 platform_admin_login_required when disabling github-only admin login, got %d %s", disableBlocked.Code, disableBlocked.Body.String())
	}
}

func recorderCookies(t *testing.T, rec *httptest.ResponseRecorder) []*http.Cookie {
	t.Helper()
	res := rec.Result()
	defer func() {
		if err := res.Body.Close(); err != nil {
			t.Errorf("close response body: %v", err)
		}
	}()
	return res.Cookies()
}
