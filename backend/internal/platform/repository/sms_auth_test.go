package repository

import (
	"bytes"
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/unrealm-ai/kikonow/backend/internal/platform/controller"
	mprepo "github.com/unrealm-ai/kikonow/backend/internal/platform/modelproxy/repository"
	"github.com/unrealm-ai/kikonow/backend/internal/platform/service"
)

func enableSMSFixture(t *testing.T, db *sql.DB, actor string) {
	t.Helper()
	if actor == "" {
		actor = service.NewID()
		reviewExec(t, db, `INSERT INTO platform_accounts(id,email,name) VALUES($1,'fixture-sms-admin@example.test','SMS Fixture')`, actor)
	}
	reviewExec(t, db, `INSERT INTO platform_sms_settings(singleton,version,enabled,provider,sign_name,template_code,region,sdk_app_id,access_key_id,template_include_ttl,updated_by)
	VALUES(true,1,true,'aliyun','FixtureSign','SMS_10001','','','ak-fixture',false,$1)`, actor)
}

func TestPostgresSMSAuthOneClickRegisterLoginAndPlatformInterop(t *testing.T) {
	ctx := t.Context()
	db := workspaceTestDB(t)
	enableSMSFixture(t, db, "")
	secret := bytes.Repeat([]byte("a"), 32)
	authStore := &AuthStore{DB: db, InitCredits: mprepo.Signup, RewardReferral: mprepo.RewardReferral}
	smsStore := &SMSSettingsStore{DB: db}
	smsSettings := &service.SMSSettingsService{
		Store:    smsStore,
		Secret:   secret,
		SendTest: func(context.Context, service.SMSSettingsDraft, string, string) error { return nil },
	}
	sink := &codeSink{}
	legalRequired := true
	auth := &service.AuthService{
		Store:         authStore,
		SMSStore:      authStore,
		SMSSender:     sink,
		Secret:        secret,
		ReadSMSPolicy: func(context.Context) (service.SMSPolicy, error) { return service.SMSPolicy{Enabled: true}, nil },
		ReadLegalPolicy: func(context.Context) (service.LegalConsentPolicy, error) {
			return service.LegalConsentPolicy{Required: legalRequired}, nil
		},
	}
	ws := &service.WorkspaceService{Store: NewWorkspaceStore(db), PublicURL: "https://kiko.example.test", MailSecret: secret}
	admins := &service.AdminService{Store: &AdminStore{DB: db}}
	referrals := &ReferralStore{DB: db}
	const origin = "https://kiko.example.test"
	h := (&controller.Server{
		Origin:      origin,
		Auth:        auth,
		Workspaces:  ws,
		Admin:       admins,
		Referrals:   referrals,
		SMSSettings: smsSettings,
	}).Handler()

	call := func(method, path, cookie string, body any, want int) *httptest.ResponseRecorder {
		t.Helper()
		var reader *bytes.Reader
		if body != nil {
			raw, err := json.Marshal(body)
			if err != nil {
				t.Fatal(err)
			}
			reader = bytes.NewReader(raw)
		} else {
			reader = bytes.NewReader(nil)
		}
		r := httptest.NewRequest(method, origin+"/api/v1"+path, reader)
		if method != http.MethodGet {
			r.Header.Set("X-CSRF-Protection", "1")
			r.Header.Set("Origin", origin)
		}
		if cookie != "" {
			r.Header.Set("Cookie", cookie)
		}
		rw := httptest.NewRecorder()
		h.ServeHTTP(rw, r)
		if rw.Code != want {
			t.Fatalf("%s %s: status %d want %d body=%s", method, path, rw.Code, want, rw.Body.String())
		}
		return rw
	}

	// 1. Request SMS code for unregistered phone (without +86 prefix).
	sendRes := call(http.MethodPost, "/auth/sms-codes", "", map[string]string{"phone": "13800138000"}, 200)
	var receipt service.ChallengeReceipt
	if err := json.Unmarshal(sendRes.Body.Bytes(), &receipt); err != nil || receipt.ID == "" || receipt.ResendAfter != 60 {
		t.Fatalf("unexpected receipt: %+v err=%v", receipt, err)
	}
	code := sink.code
	if len(code) != 6 {
		t.Fatalf("expected 6-digit SMS code, got %q", code)
	}

	// Immediate resend returns 429 resend_too_soon with Retry-After header.
	cooldownRes := call(http.MethodPost, "/auth/sms-codes", "", map[string]string{"phone": "+86 138-0013-8000"}, 429)
	if cooldownRes.Header().Get("Retry-After") == "" || !strings.Contains(cooldownRes.Body.String(), "resend_too_soon") {
		t.Fatalf("missing resend cooldown: header=%q body=%s", cooldownRes.Header().Get("Retry-After"), cooldownRes.Body.String())
	}

	// Wrong 6-digit code fails and increments attempts.
	wrongCode := "000000"
	if code == wrongCode {
		wrongCode = "999999"
	}
	call(http.MethodPost, "/auth/sms-sessions", "", map[string]any{
		"phone":        "13800138000",
		"code":         wrongCode,
		"challenge_id": receipt.ID,
	}, 400)
	var attempts int
	if err := db.QueryRowContext(ctx, `SELECT attempts FROM platform_sms_challenges WHERE id=$1`, receipt.ID).Scan(&attempts); err != nil || attempts != 1 {
		t.Fatalf("attempts = %d, err = %v", attempts, err)
	}

	// New account creation checks legal consent without consuming the valid SMS challenge.
	consentRes := call(http.MethodPost, "/auth/sms-sessions", "", map[string]any{
		"phone":        "13800138000",
		"code":         code,
		"challenge_id": receipt.ID,
	}, 400)
	if !strings.Contains(consentRes.Body.String(), "agreements_acceptance_required") {
		t.Fatalf("expected agreements_acceptance_required, got %s", consentRes.Body.String())
	}

	// Resubmit the same code with agreements_accepted=true -> 201, created=true, initial admin!
	regRes := call(http.MethodPost, "/auth/sms-sessions", "", map[string]any{
		"phone":               "13800138000",
		"code":                code,
		"challenge_id":        receipt.ID,
		"agreements_accepted": true,
	}, 201)
	var authBody struct {
		User    service.Account `json:"user"`
		Created bool            `json:"created"`
	}
	if err := json.Unmarshal(regRes.Body.Bytes(), &authBody); err != nil {
		t.Fatal(err)
	}
	// Make the new phone user a platform admin via DB so we can verify /accounts and /platform/referral-settings interop.
	if !authBody.Created || authBody.User.Phone != "+8613800138000" || !authBody.User.PhoneVerified ||
		authBody.User.Email != "" || !authBody.User.IsPlatformAdmin || authBody.User.Name != "用户 8000" {
		t.Fatalf("unexpected created SMS user: %+v", authBody)
	}
	cookies := regRes.Result().Cookies()
	if len(cookies) == 0 || cookies[0].Name != "kiko_session" || !cookies[0].HttpOnly {
		t.Fatalf("missing HttpOnly kiko_session cookie: %+v", cookies)
	}
	adminCookie := cookies[0].Name + "=" + cookies[0].Value

	// 2. Verify /me, personal workspace, members list, and admin /accounts search for phone-only user.
	meRes := call(http.MethodGet, "/me", adminCookie, nil, 200)
	var meBody struct {
		User       service.Account     `json:"user"`
		Workspaces []service.Workspace `json:"workspaces"`
	}
	if err := json.Unmarshal(meRes.Body.Bytes(), &meBody); err != nil {
		t.Fatal(err)
	}
	if meBody.User.ID != authBody.User.ID || meBody.User.Phone != "+8613800138000" || len(meBody.Workspaces) != 1 {
		t.Fatalf("unexpected /me response: %+v", meBody)
	}
	wsID := meBody.Workspaces[0].ID

	membersRes := call(http.MethodGet, "/workspaces/"+wsID+"/members", adminCookie, nil, 200)
	if !strings.Contains(membersRes.Body.String(), `"+8613800138000"`) {
		t.Fatalf("workspace members missing phone: %s", membersRes.Body.String())
	}

	accountsRes := call(http.MethodGet, "/accounts?q=13800138000", adminCookie, nil, 200)
	if !strings.Contains(accountsRes.Body.String(), `"+8613800138000"`) || !strings.Contains(accountsRes.Body.String(), `"phone_verified":true`) {
		t.Fatalf("admin account search by phone failed: %s", accountsRes.Body.String())
	}

	// 3. Repeat login for existing phone signs into the same account (200, created=false) without requiring agreements_accepted.
	reviewExec(t, db, `UPDATE platform_sms_challenges SET sent_at=now()-interval '61 seconds' WHERE id=$1`, receipt.ID)
	sendRes2 := call(http.MethodPost, "/auth/sms-codes", "", map[string]string{"phone": "+86 138-0013-8000"}, 200)
	var receipt2 service.ChallengeReceipt
	if err := json.Unmarshal(sendRes2.Body.Bytes(), &receipt2); err != nil {
		t.Fatal(err)
	}
	loginRes := call(http.MethodPost, "/auth/sms-sessions", "", map[string]any{
		"phone":        "+8613800138000",
		"code":         sink.code,
		"challenge_id": receipt2.ID,
	}, 200)
	var loginBody struct {
		User    service.Account `json:"user"`
		Created bool            `json:"created"`
	}
	if err := json.Unmarshal(loginRes.Body.Bytes(), &loginBody); err != nil {
		t.Fatal(err)
	}
	if loginBody.Created || loginBody.User.ID != authBody.User.ID {
		t.Fatalf("expected existing account sign-in, got %+v", loginBody)
	}

	// 4. Enable referrals and register a second phone user with inviter's referral code -> settles immediately.
	refCfgRes := call(http.MethodGet, "/platform/referral-settings", adminCookie, nil, 200)
	var refCfg struct {
		Version int64 `json:"version"`
	}
	if err := json.Unmarshal(refCfgRes.Body.Bytes(), &refCfg); err != nil {
		t.Fatal(err)
	}
	call(http.MethodPatch, "/platform/referral-settings", adminCookie, map[string]any{
		"expected_version": refCfg.Version,
		"enabled":          true,
	}, 200)
	myRefRes := call(http.MethodPost, "/referrals/me", adminCookie, map[string]any{}, 200)
	var myRef struct {
		Code string `json:"code"`
	}
	if err := json.Unmarshal(myRefRes.Body.Bytes(), &myRef); err != nil || myRef.Code == "" {
		t.Fatalf("unexpected /referrals/me: %s", myRefRes.Body.String())
	}

	legalRequired = false
	sendRes3 := call(http.MethodPost, "/auth/sms-codes", "", map[string]string{"phone": "13900139000"}, 200)
	var receipt3 service.ChallengeReceipt
	if err := json.Unmarshal(sendRes3.Body.Bytes(), &receipt3); err != nil {
		t.Fatal(err)
	}
	reg2Res := call(http.MethodPost, "/auth/sms-sessions", "", map[string]any{
		"phone":         "13900139000",
		"code":          sink.code,
		"challenge_id":  receipt3.ID,
		"referral_code": myRef.Code,
	}, 201)
	var user2Body struct {
		User    service.Account `json:"user"`
		Created bool            `json:"created"`
	}
	if err := json.Unmarshal(reg2Res.Body.Bytes(), &user2Body); err != nil {
		t.Fatal(err)
	}
	if !user2Body.Created || user2Body.User.IsPlatformAdmin || user2Body.User.Phone != "+8613900139000" {
		t.Fatalf("unexpected second SMS user: %+v", user2Body)
	}
	user2Cookie := reg2Res.Result().Cookies()[0].Name + "=" + reg2Res.Result().Cookies()[0].Value

	var rewardCount int
	if err := db.QueryRowContext(ctx, `SELECT count(*) FROM platform_credit_ledger WHERE account_id=$1 AND kind='referral_bonus'`, authBody.User.ID).Scan(&rewardCount); err != nil || rewardCount != 1 {
		t.Fatalf("expected immediate referral bonus settlement for phone-verified invitee, count=%d err=%v", rewardCount, err)
	}

	// 5. Phone-only user can accept a link invitation, but cannot accept an email-targeted invitation.
	linkInviteRes := call(http.MethodPost, "/workspaces/"+wsID+"/invitations", adminCookie, map[string]any{
		"kind": "link",
		"role": "member",
	}, 201)
	var linkInvite struct {
		Link string `json:"link"`
	}
	if err := json.Unmarshal(linkInviteRes.Body.Bytes(), &linkInvite); err != nil {
		t.Fatal(err)
	}
	parts := strings.Split(linkInvite.Link, "invitation_token=")
	if len(parts) != 2 || parts[1] == "" {
		t.Fatalf("unexpected invite link: %q", linkInvite.Link)
	}
	call(http.MethodPost, "/invitations/"+parts[1]+"/accept", user2Cookie, map[string]any{}, 200)

	// Enable mail fixture and create an email-targeted invite to verify phone-only user gets 403 invitation_email_mismatch.
	enableMailFixture(t, db, authBody.User.ID)
	emailWS := &service.WorkspaceService{
		Store:          NewWorkspaceStore(db),
		PublicURL:      origin,
		MailSecret:     secret,
		ReadMailPolicy: func(context.Context) (service.MailPolicy, error) { return service.MailPolicy{Enabled: true}, nil },
	}
	emailInvite, err := emailWS.CreateInvitation(ctx, authBody.User.ID, wsID, "target@example.test", "member")
	if err != nil {
		t.Fatal(err)
	}
	emailToken := strings.Split(emailInvite.Link, "invitation_token=")[1]
	mismatchRes := call(http.MethodPost, "/invitations/"+emailToken+"/accept", user2Cookie, map[string]any{}, 403)
	if !strings.Contains(mismatchRes.Body.String(), "invitation_email_mismatch") {
		t.Fatalf("expected invitation_email_mismatch for phone-only user, got %s", mismatchRes.Body.String())
	}
}

func TestPostgresSMSCodeConcurrencySingleUseAndAttemptLimit(t *testing.T) {
	ctx := t.Context()
	db := workspaceTestDB(t)
	enableSMSFixture(t, db, "")
	sink := &codeSink{}
	auth := &service.AuthService{
		Store:          &AuthStore{DB: db},
		SMSSender:      sink,
		SMSCodeEnabled: true,
		Secret:         bytes.Repeat([]byte("c"), 32),
	}

	c, err := auth.RequestSMSCode(ctx, "13700137000", "auth", "local")
	if err != nil {
		t.Fatal(err)
	}
	code := sink.code

	var wg sync.WaitGroup
	results := make(chan error, 4)
	for range 4 {
		wg.Go(func() {
			_, _, _, err := auth.AuthenticateSMS(ctx, "13700137000", code, c.ID, "local")
			results <- err
		})
	}
	wg.Wait()
	close(results)
	okCount := 0
	for err := range results {
		if err == nil {
			okCount++
		}
	}
	if okCount != 1 {
		t.Fatalf("expected exactly 1 concurrent SMS consumption, got %d", okCount)
	}
	var accountCount int
	if err := db.QueryRowContext(ctx, `SELECT count(*) FROM platform_accounts WHERE phone='+8613700137000'`).Scan(&accountCount); err != nil || accountCount != 1 {
		t.Fatalf("expected 1 phone account, got %d err=%v", accountCount, err)
	}

	// Resend invalidates previous challenge and 5 wrong attempts exhaust the new challenge.
	reviewExec(t, db, `UPDATE platform_sms_challenges SET sent_at=now()-interval '61 seconds' WHERE phone='+8613700137000'`)
	oldC, err := auth.RequestSMSCode(ctx, "13700137000", "auth", "local")
	if err != nil {
		t.Fatal(err)
	}
	oldCode := sink.code
	reviewExec(t, db, `UPDATE platform_sms_challenges SET sent_at=now()-interval '61 seconds' WHERE id=$1`, oldC.ID)
	newC, err := auth.RequestSMSCode(ctx, "13700137000", "auth", "local")
	if err != nil {
		t.Fatal(err)
	}
	rightCode := sink.code
	if _, _, _, err = auth.AuthenticateSMS(ctx, "13700137000", oldCode, oldC.ID, "local"); err == nil {
		t.Fatal("previous SMS challenge remained valid after resend")
	}
	wrong := "111111"
	if rightCode == wrong {
		wrong = "222222"
	}
	for range 5 {
		if _, _, _, err = auth.AuthenticateSMS(ctx, "13700137000", wrong, newC.ID, "local"); err == nil {
			t.Fatal("wrong SMS code accepted")
		}
	}
	if _, _, _, err = auth.AuthenticateSMS(ctx, "13700137000", rightCode, newC.ID, "local"); err == nil {
		t.Fatal("attempt-exhausted SMS code accepted")
	}
}

func TestPostgresSMSCodeSendRetryFencesConcurrentAttempts(t *testing.T) {
	db := workspaceTestDB(t)
	ctx, cancel := context.WithTimeout(t.Context(), 10*time.Second)
	defer cancel()
	const phone = "13600136000"
	started := make(chan struct{})
	release := make(chan struct{})
	var once sync.Once
	defer once.Do(func() { close(release) })

	auth := &service.AuthService{
		Store: &AuthStore{DB: db},
		SMSSender: testCodeMailer(func(context.Context, string, string, string) error {
			close(started)
			<-release
			return context.DeadlineExceeded
		}),
		SMSCodeEnabled: true,
		Secret:         bytes.Repeat([]byte("r"), 32),
	}

	result := make(chan error, 1)
	go func() {
		_, err := auth.RequestSMSCode(ctx, phone, "auth", "local")
		result <- err
	}()
	select {
	case <-started:
	case err := <-result:
		t.Fatalf("first SMS send exited early: %v", err)
	case <-ctx.Done():
		t.Fatal(ctx.Err())
	}

	_, err := auth.RequestSMSCode(ctx, phone, "auth", "local")
	if retry, ok := errors.AsType[*service.EmailCodeRetry](err); !ok || retry.Cause.Code != "resend_too_soon" || retry.Seconds <= 1 {
		t.Fatalf("in-flight SMS send was not fenced: %v", err)
	}

	once.Do(func() { close(release) })
	select {
	case err = <-result:
	case <-ctx.Done():
		t.Fatal(ctx.Err())
	}
	if retry, ok := errors.AsType[*service.EmailCodeRetry](err); !ok || retry.Cause.Code != "sms_delivery_failed" || retry.Seconds != 1 {
		t.Fatalf("failed SMS send did not return 1s retry: %v", err)
	}

	reviewExec(t, db, `UPDATE platform_sms_challenges SET send_retry_at=now()-interval '1 second', created_at=now()-interval '2 seconds' WHERE phone='+8613600136000'`)
	auth.SMSSender = &codeSink{}
	receipt, err := auth.RequestSMSCode(ctx, phone, "auth", "local")
	if err != nil || receipt.ResendAfter != 60 {
		t.Fatalf("retry after failure failed: receipt=%+v err=%v", receipt, err)
	}
	_, err = auth.RequestSMSCode(ctx, phone, "auth", "local")
	if retry, ok := errors.AsType[*service.EmailCodeRetry](err); !ok || retry.Cause.Code != "resend_too_soon" || retry.Seconds <= 30 || retry.Seconds > 60 {
		t.Fatalf("60s success cooldown missing: %v", err)
	}
}
