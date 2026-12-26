package repository

import (
	"bytes"
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"sync"
	"testing"

	"github.com/unrealm-ai/kikonow/backend/internal/platform/controller"
	"github.com/unrealm-ai/kikonow/backend/internal/platform/integration"
	mprepo "github.com/unrealm-ai/kikonow/backend/internal/platform/modelproxy/repository"
	"github.com/unrealm-ai/kikonow/backend/internal/platform/service"
)

const testWechatRedirect = "https://kiko.example/api/v1/auth/callbacks/wechat"

type fakeWechatProvider struct {
	mu       sync.Mutex
	profiles map[string]service.WechatProfile
	errByKey map[string]int
}

func writeWechatTestJSON(t *testing.T, w http.ResponseWriter, body any) {
	t.Helper()
	if err := json.NewEncoder(w).Encode(body); err != nil {
		t.Errorf("encode fake WeChat response failed: %v", err)
	}
}

func mustUnmarshalJSON(t *testing.T, raw []byte, dst any) {
	t.Helper()
	if err := json.Unmarshal(raw, dst); err != nil {
		t.Fatalf("json.Unmarshal failed: %v body=%s", err, string(raw))
	}
}

func mustParseURL(t *testing.T, raw string) *url.URL {
	t.Helper()
	parsed, err := url.Parse(raw)
	if err != nil {
		t.Fatalf("url.Parse(%q) failed: %v", raw, err)
	}
	return parsed
}

func (f *fakeWechatProvider) server(t *testing.T) *httptest.Server {
	t.Helper()
	return httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		f.mu.Lock()
		defer f.mu.Unlock()
		switch r.URL.Path {
		case "/sns/oauth2/access_token":
			code := r.URL.Query().Get("code")
			if errCode, ok := f.errByKey[code]; ok {
				writeWechatTestJSON(t, w, map[string]any{"errcode": errCode, "errmsg": "mock error"})
				return
			}
			p, ok := f.profiles[code]
			if !ok {
				writeWechatTestJSON(t, w, map[string]any{"errcode": 40029, "errmsg": "invalid code"})
				return
			}
			writeWechatTestJSON(t, w, map[string]any{
				"access_token": "tok-" + code,
				"openid":       p.OpenID,
				"unionid":      p.UnionID,
			})
		case "/sns/userinfo":
			tok := strings.TrimPrefix(r.URL.Query().Get("access_token"), "tok-")
			p := f.profiles[tok]
			writeWechatTestJSON(t, w, map[string]any{
				"openid":     p.OpenID,
				"unionid":    p.UnionID,
				"nickname":   p.Nickname,
				"headimgurl": p.AvatarURL,
			})
		default:
			http.NotFound(w, r)
		}
	}))
}

func TestWechatLoginAdminConfigRegistrationLoginBindingAndAntiLockout(t *testing.T) {
	db, _, _, _, adminID, _, adminCookie := managerFixture(t)
	ctx := context.Background()
	reviewExec(t, db, `UPDATE platform_accounts SET is_platform_admin=true WHERE id=$1`, adminID)
	reviewExec(t, db, `INSERT INTO platform_admin_state(singleton, initialized_by, initialized_at) VALUES(true, $1, now()) ON CONFLICT (singleton) DO UPDATE SET initialized_by=$1, initialized_at=now()`, adminID)

	fakeWX := &fakeWechatProvider{
		profiles: map[string]service.WechatProfile{
			"code-new-1": {
				OpenID:    "openid-new-1",
				UnionID:   "unionid-new-1",
				Nickname:  "微信新用户",
				AvatarURL: "http://thirdwx.qlogo.cn/mmopen/new1.png",
			},
			"code-return-1": {
				OpenID:    "openid-new-1",
				UnionID:   "unionid-new-1",
				Nickname:  "微信新用户改名",
				AvatarURL: "https://thirdwx.qlogo.cn/mmopen/new1v2.png",
			},
			"code-bind-admin": {
				OpenID:    "openid-admin-wx",
				UnionID:   "unionid-admin-wx",
				Nickname:  "管理员微信",
				AvatarURL: "https://thirdwx.qlogo.cn/mmopen/admin.png",
			},
			"code-legal-new": {
				OpenID:   "openid-legal-1",
				UnionID:  "unionid-legal-1",
				Nickname: "协议用户",
			},
		},
		errByKey: map[string]int{},
	}
	wxServer := fakeWX.server(t)
	defer wxServer.Close()

	secret := []byte(strings.Repeat("w", 40))
	authStore := &AuthStore{DB: db, InitCredits: mprepo.Signup, RewardReferral: mprepo.RewardReferral}
	mailSettings := &service.MailSettingsService{Store: &MailSettingsStore{DB: db}, Secret: secret}
	legalSettings := &service.LegalSettingsService{Store: &LegalSettingsStore{DB: db}, Site: &service.SiteSettingsService{Store: &SiteSettingsStore{DB: db}}}
	oauthApps := &service.OAuthAppService{
		Store:             &OAuthAppStore{DB: db},
		Secret:            secret,
		WechatRedirectURI: testWechatRedirect,
	}
	wechatAuth := &service.WechatAuthService{
		Store: &WechatAuthStore{
			DB:             db,
			InitCredits:    mprepo.Signup,
			RewardReferral: mprepo.RewardReferral,
			OAuthApps:      oauthApps,
		},
		OAuthApps:       oauthApps,
		Provider:        &integration.WechatOAuthClient{HTTP: wxServer.Client(), APIBase: wxServer.URL},
		ReadLegalPolicy: legalSettings.ConsentPolicy,
	}
	authSvc := &service.AuthService{
		Store:           authStore,
		Secret:          secret,
		ReadMailPolicy:  mailSettings.Policy,
		ReadLegalPolicy: legalSettings.ConsentPolicy,
	}
	srv := (&controller.Server{
		Auth:         authSvc,
		WechatAuth:   wechatAuth,
		Workspaces:   &service.WorkspaceService{Store: NewWorkspaceStore(db), PublicURL: "https://kiko.example", ReadMailPolicy: mailSettings.Policy, MailSecret: secret},
		OAuthApps:    oauthApps,
		MailSettings: mailSettings,
		Referrals:    &ReferralStore{DB: db},
		Origin:       "https://kiko.example",
	}).Handler()

	reqJSON := func(method, path, body, cookie string, csrf bool) *httptest.ResponseRecorder {
		t.Helper()
		r := httptest.NewRequest(method, path, strings.NewReader(body))
		if cookie != "" {
			r.Header.Set("Cookie", cookie)
		}
		if csrf {
			r.Header.Set("X-CSRF-Protection", "1")
			r.Header.Set("Origin", "https://kiko.example")
		}
		w := httptest.NewRecorder()
		srv.ServeHTTP(w, r)
		return w
	}

	// 1. Before configuration: auth options report wechat_login_enabled=false, start returns 403.
	optRes := reqJSON("GET", "/api/v1/auth/options", "", "", false)
	if optRes.Code != 200 || !strings.Contains(optRes.Body.String(), `"wechat_login_enabled":false`) {
		t.Fatalf("expected wechat_login_enabled=false, got %d %s", optRes.Code, optRes.Body.String())
	}
	startDisabled := reqJSON("POST", "/api/v1/auth/wechat/start", `{"purpose":"login"}`, "", true)
	if startDisabled.Code != 403 {
		t.Fatalf("expected 403 when disabled, got %d %s", startDisabled.Code, startDisabled.Body.String())
	}

	// 2. Platform admin reads & configures WeChat Open Platform website app.
	getCfg := reqJSON("GET", "/api/v1/platform/oauth-apps/wechat", "", adminCookie, false)
	if getCfg.Code != 200 {
		t.Fatalf("GET wechat oauth config failed: %d %s", getCfg.Code, getCfg.Body.String())
	}
	var status service.OAuthAppStatus
	if err := json.Unmarshal(getCfg.Body.Bytes(), &status); err != nil {
		t.Fatal(err)
	}
	if status.Version != 0 || status.Source != "unset" || status.CallbackDomain != "kiko.example" || status.RedirectURI != testWechatRedirect {
		t.Fatalf("unexpected initial wechat config: %+v", status)
	}

	saveCfg := reqJSON("PATCH", "/api/v1/platform/oauth-apps/wechat", `{"expected_version":0,"enabled":true,"client_id":"wx1234567890abcdef","client_secret":"super-secret-wechat-key"}`, adminCookie, true)
	if saveCfg.Code != 200 || strings.Contains(saveCfg.Body.String(), "super-secret-wechat-key") {
		t.Fatalf("PATCH wechat config failed or leaked secret: %d %s", saveCfg.Code, saveCfg.Body.String())
	}
	var ciphertext []byte
	if err := db.QueryRowContext(ctx, `SELECT client_secret FROM platform_oauth_app_configs WHERE provider='wechat' AND purpose='auth'`).Scan(&ciphertext); err != nil || len(ciphertext) < 28 || bytes.Contains(ciphertext, []byte("super-secret-wechat-key")) {
		t.Fatalf("expected encrypted secret in DB: err=%v len=%d", err, len(ciphertext))
	}

	// Auth options now report wechat_login_enabled=true.
	optRes = reqJSON("GET", "/api/v1/auth/options", "", "", false)
	if optRes.Code != 200 || !strings.Contains(optRes.Body.String(), `"wechat_login_enabled":true`) {
		t.Fatalf("expected wechat_login_enabled=true, got %d %s", optRes.Code, optRes.Body.String())
	}

	// Enable referral rewards and create a referral code for admin.
	reviewExec(t, db, `UPDATE platform_credit_settings SET referral_rewards_enabled=true, referral_rewards_version=2 WHERE id=1`)
	refRes := reqJSON("POST", "/api/v1/referrals/me", `{}`, adminCookie, true)
	if refRes.Code != 200 {
		t.Fatalf("create referral code failed: %d %s", refRes.Code, refRes.Body.String())
	}
	var refLink struct {
		Code string `json:"code"`
	}
	mustUnmarshalJSON(t, refRes.Body.Bytes(), &refLink)

	// 3. Brand-new WeChat QR auto-registration flow (with referral code).
	startRes := reqJSON("POST", "/api/v1/auth/wechat/start", `{"purpose":"login","referral_code":"`+refLink.Code+`"}`, "", true)
	if startRes.Code != 201 {
		t.Fatalf("start wechat auth failed: %d %s", startRes.Code, startRes.Body.String())
	}
	var started service.WechatStartResult
	if err := json.Unmarshal(startRes.Body.Bytes(), &started); err != nil {
		t.Fatal(err)
	}
	qrParsed, err := url.Parse(started.QRURL)
	if err != nil {
		t.Fatal(err)
	}
	state := qrParsed.Query().Get("state")
	if qrParsed.Query().Get("self_redirect") != "true" || qrParsed.Query().Get("scope") != "snsapi_login" || state == "" {
		t.Fatalf("unexpected qr_url: %s", started.QRURL)
	}

	// Polling while pending returns 202.
	pendRes := reqJSON("POST", "/api/v1/auth/wechat/complete", `{"attempt_id":"`+started.AttemptID+`","attempt_secret":"`+started.AttemptSecret+`"}`, "", true)
	if pendRes.Code != 202 {
		t.Fatalf("expected 202 pending, got %d %s", pendRes.Code, pendRes.Body.String())
	}
	// Wrong attempt_secret returns 404.
	badSecRes := reqJSON("POST", "/api/v1/auth/wechat/complete", `{"attempt_id":"`+started.AttemptID+`","attempt_secret":"`+strings.Repeat("0", 64)+`"}`, "", true)
	if badSecRes.Code != 404 {
		t.Fatalf("expected 404 for wrong attempt_secret, got %d", badSecRes.Code)
	}

	// WeChat callback delivers code + state.
	cbRes := reqJSON("GET", "/api/v1/auth/callbacks/wechat?code=code-new-1&state="+url.QueryEscape(state), "", "", false)
	if cbRes.Code != 200 || !strings.Contains(cbRes.Header().Get("Content-Security-Policy"), "frame-ancestors 'self'") || !strings.Contains(cbRes.Body.String(), "kiko:wechat-auth-callback") {
		t.Fatalf("unexpected callback response: %d csp=%s body=%s", cbRes.Code, cbRes.Header().Get("Content-Security-Policy"), cbRes.Body.String())
	}

	// Finalize login/registration -> 200 + session cookie + is_new_user=true.
	compRes := reqJSON("POST", "/api/v1/auth/wechat/complete", `{"attempt_id":"`+started.AttemptID+`","attempt_secret":"`+started.AttemptSecret+`"}`, "", true)
	if compRes.Code != 200 {
		t.Fatalf("complete wechat registration failed: %d %s", compRes.Code, compRes.Body.String())
	}
	var comp service.WechatCompleteResult
	if err = json.Unmarshal(compRes.Body.Bytes(), &comp); err != nil {
		t.Fatal(err)
	}
	if comp.Status != "completed" || comp.IsNewUser == nil || !*comp.IsNewUser || comp.User == nil || comp.User.Name != "微信新用户" || comp.User.Email != "" || !comp.User.WechatBound || comp.User.IsPlatformAdmin {
		t.Fatalf("unexpected registration result: %+v", comp)
	}
	wxUserID := comp.User.ID
	var wxCookie string
	for _, c := range compRes.Result().Cookies() {
		if c.Name == "kiko_session" && c.Value != "" {
			if !c.HttpOnly || c.SameSite != http.SameSiteStrictMode {
				t.Fatalf("expected HttpOnly SameSite=Strict cookie, got %+v", c)
			}
			wxCookie = c.Name + "=" + c.Value
		}
	}
	if wxCookie == "" {
		t.Fatal("missing kiko_session cookie on WeChat registration")
	}

	// Re-submitting same attempt returns 410 consumed.
	replayRes := reqJSON("POST", "/api/v1/auth/wechat/complete", `{"attempt_id":"`+started.AttemptID+`","attempt_secret":"`+started.AttemptSecret+`"}`, "", true)
	if replayRes.Code != 410 {
		t.Fatalf("expected 410 on replayed attempt, got %d %s", replayRes.Code, replayRes.Body.String())
	}

	// Verify /me returns user + personal workspace, and referral was rewarded immediately.
	meRes := reqJSON("GET", "/api/v1/me", "", wxCookie, false)
	if meRes.Code != 200 {
		t.Fatalf("/me failed: %d %s", meRes.Code, meRes.Body.String())
	}
	var meBody struct {
		User       service.Account     `json:"user"`
		Workspaces []service.Workspace `json:"workspaces"`
	}
	if err = json.Unmarshal(meRes.Body.Bytes(), &meBody); err != nil {
		t.Fatal(err)
	}
	if meBody.User.ID != wxUserID || !meBody.User.WechatBound || len(meBody.Workspaces) != 1 {
		t.Fatalf("unexpected /me result: %+v", meBody)
	}
	var rewarded bool
	if err = db.QueryRowContext(ctx, `SELECT rewarded_at IS NOT NULL FROM platform_referral_attributions WHERE new_account_id=$1`, wxUserID).Scan(&rewarded); err != nil || !rewarded {
		t.Fatalf("expected immediate referral reward for WeChat signup: rewarded=%v err=%v", rewarded, err)
	}

	// 4. Repeat scan by same WeChat user logs into existing account without creating a duplicate.
	start2 := reqJSON("POST", "/api/v1/auth/wechat/start", `{"purpose":"login"}`, "", true)
	var s2 service.WechatStartResult
	mustUnmarshalJSON(t, start2.Body.Bytes(), &s2)
	u2 := mustParseURL(t, s2.QRURL)
	_ = reqJSON("GET", "/api/v1/auth/callbacks/wechat?code=code-return-1&state="+url.QueryEscape(u2.Query().Get("state")), "", "", false)
	comp2Res := reqJSON("POST", "/api/v1/auth/wechat/complete", `{"attempt_id":"`+s2.AttemptID+`","attempt_secret":"`+s2.AttemptSecret+`"}`, "", true)
	if comp2Res.Code != 200 {
		t.Fatalf("repeat login failed: %d %s", comp2Res.Code, comp2Res.Body.String())
	}
	var comp2 service.WechatCompleteResult
	mustUnmarshalJSON(t, comp2Res.Body.Bytes(), &comp2)
	if comp2.IsNewUser == nil || *comp2.IsNewUser || comp2.User == nil || comp2.User.ID != wxUserID || comp2.User.WechatNickname != "微信新用户改名" {
		t.Fatalf("expected returning login for same account: %+v", comp2)
	}

	// 5. Legal consent requirement blocks NEW WeChat registration until accepted, without discarding verified attempt.
	reviewExec(t, db, `INSERT INTO platform_legal_settings(singleton,version,enabled,require_consent_on_register,documents,updated_by)
 VALUES(true,1,true,true,'[{"slug":"terms","builtin":true,"enabled":true,"require_consent":true,"show_in_footer":true,"title_zh":"用户协议","title_en":"Terms","content_zh":"条款","content_en":"Terms"}]'::jsonb,$1)`, adminID)
	startLegal := reqJSON("POST", "/api/v1/auth/wechat/start", `{"purpose":"login"}`, "", true)
	var sl service.WechatStartResult
	mustUnmarshalJSON(t, startLegal.Body.Bytes(), &sl)
	ul := mustParseURL(t, sl.QRURL)
	_ = reqJSON("GET", "/api/v1/auth/callbacks/wechat?code=code-legal-new&state="+url.QueryEscape(ul.Query().Get("state")), "", "", false)
	noConsent := reqJSON("POST", "/api/v1/auth/wechat/complete", `{"attempt_id":"`+sl.AttemptID+`","attempt_secret":"`+sl.AttemptSecret+`"}`, "", true)
	if noConsent.Code != 400 || !strings.Contains(noConsent.Body.String(), "agreements_acceptance_required") {
		t.Fatalf("expected agreements_acceptance_required, got %d %s", noConsent.Code, noConsent.Body.String())
	}
	withConsent := reqJSON("POST", "/api/v1/auth/wechat/complete", `{"attempt_id":"`+sl.AttemptID+`","attempt_secret":"`+sl.AttemptSecret+`","agreements_accepted":true}`, "", true)
	if withConsent.Code != 200 {
		t.Fatalf("expected success after accepting agreements, got %d %s", withConsent.Code, withConsent.Body.String())
	}

	// 6. Anti-lockout on WeChat-only user unbinding, then bind email+password, then unbind succeeds!
	unbindBlocked := reqJSON("DELETE", "/api/v1/me/wechat", "", wxCookie, true)
	if unbindBlocked.Code != 409 || !strings.Contains(unbindBlocked.Body.String(), "wechat_unbind_requires_fallback") {
		t.Fatalf("expected 409 wechat_unbind_requires_fallback, got %d %s", unbindBlocked.Code, unbindBlocked.Body.String())
	}
	bindEmailRes := reqJSON("POST", "/api/v1/me/email", `{"email":"wechat-upgraded@example.test","password":"strong-password-1"}`, wxCookie, true)
	if bindEmailRes.Code != 200 {
		t.Fatalf("bind email failed: %d %s", bindEmailRes.Code, bindEmailRes.Body.String())
	}
	wxStatusRes := reqJSON("GET", "/api/v1/me/wechat", "", wxCookie, false)
	var wxStatus service.WechatBindingStatus
	mustUnmarshalJSON(t, wxStatusRes.Body.Bytes(), &wxStatus)
	if !wxStatus.Bound || !wxStatus.CanUnbind || !wxStatus.HasEmail || !wxStatus.HasPassword {
		t.Fatalf("expected can_unbind=true after binding email+password: %+v", wxStatus)
	}
	unbindOK := reqJSON("DELETE", "/api/v1/me/wechat", "", wxCookie, true)
	if unbindOK.Code != 204 {
		t.Fatalf("expected 204 unbind after fallback email bound, got %d %s", unbindOK.Code, unbindOK.Body.String())
	}

	// 7. Existing email+password admin binds WeChat, duplicate binding rejected, then unbinds cleanly.
	startBind := reqJSON("POST", "/api/v1/auth/wechat/start", `{"purpose":"bind"}`, adminCookie, true)
	if startBind.Code != 201 {
		t.Fatalf("start bind failed: %d %s", startBind.Code, startBind.Body.String())
	}
	var sb service.WechatStartResult
	mustUnmarshalJSON(t, startBind.Body.Bytes(), &sb)
	ub := mustParseURL(t, sb.QRURL)
	_ = reqJSON("GET", "/api/v1/auth/callbacks/wechat?code=code-bind-admin&state="+url.QueryEscape(ub.Query().Get("state")), "", "", false)
	// Another user cannot steal the bind attempt.
	wrongActor := reqJSON("POST", "/api/v1/auth/wechat/complete", `{"attempt_id":"`+sb.AttemptID+`","attempt_secret":"`+sb.AttemptSecret+`"}`, wxCookie, true)
	if wrongActor.Code != 403 {
		t.Fatalf("expected 403 for wrong bind actor, got %d %s", wrongActor.Code, wrongActor.Body.String())
	}
	compBind := reqJSON("POST", "/api/v1/auth/wechat/complete", `{"attempt_id":"`+sb.AttemptID+`","attempt_secret":"`+sb.AttemptSecret+`"}`, adminCookie, true)
	if compBind.Code != 200 || !strings.Contains(compBind.Body.String(), `"bound":true`) {
		t.Fatalf("complete bind failed: %d %s", compBind.Code, compBind.Body.String())
	}
	// Another user trying to bind the same WeChat identity gets 409 wechat_identity_in_use.
	startBindConflict := reqJSON("POST", "/api/v1/auth/wechat/start", `{"purpose":"bind"}`, wxCookie, true)
	var sbc service.WechatStartResult
	mustUnmarshalJSON(t, startBindConflict.Body.Bytes(), &sbc)
	ubc := mustParseURL(t, sbc.QRURL)
	_ = reqJSON("GET", "/api/v1/auth/callbacks/wechat?code=code-bind-admin&state="+url.QueryEscape(ubc.Query().Get("state")), "", "", false)
	compConflict := reqJSON("POST", "/api/v1/auth/wechat/complete", `{"attempt_id":"`+sbc.AttemptID+`","attempt_secret":"`+sbc.AttemptSecret+`"}`, wxCookie, true)
	if compConflict.Code != 409 || !strings.Contains(compConflict.Body.String(), "wechat_identity_in_use") {
		t.Fatalf("expected 409 wechat_identity_in_use, got %d %s", compConflict.Code, compConflict.Body.String())
	}

	// 8. Rotating WeChat secret invalidates in-flight attempts.
	startRot := reqJSON("POST", "/api/v1/auth/wechat/start", `{"purpose":"login"}`, "", true)
	var sr service.WechatStartResult
	mustUnmarshalJSON(t, startRot.Body.Bytes(), &sr)
	ur := mustParseURL(t, sr.QRURL)
	_ = reqJSON("GET", "/api/v1/auth/callbacks/wechat?code=code-return-1&state="+url.QueryEscape(ur.Query().Get("state")), "", "", false)
	rotateCfg := reqJSON("PATCH", "/api/v1/platform/oauth-apps/wechat", `{"expected_version":1,"enabled":true,"client_secret":"rotated-wechat-secret"}`, adminCookie, true)
	if rotateCfg.Code != 200 {
		t.Fatalf("rotate secret failed: %d %s", rotateCfg.Code, rotateCfg.Body.String())
	}
	staleComp := reqJSON("POST", "/api/v1/auth/wechat/complete", `{"attempt_id":"`+sr.AttemptID+`","attempt_secret":"`+sr.AttemptSecret+`"}`, "", true)
	if staleComp.Code != 409 || !strings.Contains(staleComp.Body.String(), "oauth_client_changed") {
		t.Fatalf("expected 409 oauth_client_changed after secret rotation, got %d %s", staleComp.Code, staleComp.Body.String())
	}

	// 9. Admin cannot disable WeChat if the only platform admin has no email/SMS login method.
	reviewExec(t, db, `UPDATE platform_accounts SET email=NULL, password_hash=NULL, email_verified=false WHERE id=$1`, adminID)
	disableLocked := reqJSON("PATCH", "/api/v1/platform/oauth-apps/wechat", `{"expected_version":2,"enabled":false}`, adminCookie, true)
	if disableLocked.Code != 409 || !strings.Contains(disableLocked.Body.String(), "platform_admin_login_required") {
		t.Fatalf("expected 409 platform_admin_login_required, got %d %s", disableLocked.Code, disableLocked.Body.String())
	}
}
