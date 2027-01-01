package repository

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/unrealm-ai/kikonow/backend/internal/platform/controller"
	"github.com/unrealm-ai/kikonow/backend/internal/platform/service"
)

func TestPlatformSMSSettingsRuntimeAndHTTP(t *testing.T) {
	ctx := t.Context()
	db := workspaceTestDB(t)
	authStore := &AuthStore{DB: db}
	smsStore := &SMSSettingsStore{DB: db}
	aliyunCandidate := service.SMSSettings{
		SMSPolicy:    service.SMSPolicy{Enabled: true},
		Provider:     service.SMSProviderAliyun,
		SignName:     "奇点科技",
		TemplateCode: "SMS_123456789",
		AccessKeyID:  "ak-aliyun-fixture",
	}
	var lastPhone, lastCode, lastProvider string
	sends := 0
	settings := &service.SMSSettingsService{
		Store:  smsStore,
		Secret: bytes.Repeat([]byte("s"), 32),
		SendTest: func(_ context.Context, d service.SMSSettingsDraft, phone, code string) error {
			sends++
			lastPhone = phone
			lastCode = code
			lastProvider = d.Provider
			if d.AccessKeySecret != "aliyun-fixture-secret-1" &&
				d.AccessKeySecret != "aliyun-fixture-secret-2" &&
				d.AccessKeySecret != "tencent-fixture-secret-1" {
				return errors.New("provider rejected secret")
			}
			return nil
		},
	}
	auth := &service.AuthService{
		Store:         authStore,
		SMSStore:      authStore,
		ReadSMSPolicy: settings.Policy,
		Secret:        settings.Secret,
	}
	_, adminToken, err := auth.RegisterWithPassword(ctx, "sms-admin@example.test", "Admin", "fixture-password", "sms-fixture")
	if err != nil {
		t.Fatal(err)
	}
	_, memberToken, err := auth.RegisterWithPassword(ctx, "sms-member@example.test", "Member", "fixture-password", "sms-fixture")
	if err != nil {
		t.Fatal(err)
	}
	h := (&controller.Server{Origin: "https://example.test", Auth: auth, SMSSettings: settings}).Handler()
	request := func(method, path, token string, value any, want int) *httptest.ResponseRecorder {
		t.Helper()
		raw, err := json.Marshal(value)
		if err != nil {
			t.Fatal(err)
		}
		r := httptest.NewRequest(method, path, bytes.NewReader(raw))
		r.Header.Set("X-CSRF-Protection", "1")
		r.Header.Set("Origin", "https://example.test")
		if token != "" {
			r.AddCookie(&http.Cookie{Name: "kiko_session", Value: token})
		}
		rw := httptest.NewRecorder()
		h.ServeHTTP(rw, r)
		if rw.Code != want {
			t.Fatalf("%s %s: status %d; want %d; body %s", method, path, rw.Code, want, rw.Body)
		}
		return rw
	}
	const path = "/api/v1/platform/sms-settings"
	const optionsPath = "/api/v1/auth/options"

	request("GET", path, "", nil, 401)
	request("GET", path, memberToken, nil, 403)
	unsetView := request("GET", path, adminToken, nil, 200)
	assertSafeSMSView(t, unsetView, "unset", 0)

	draft := service.SMSSettingsDraft{
		SMSSettings:     aliyunCandidate,
		AccessKeySecret: "aliyun-fixture-secret-1",
		TestPhone:       "13800138000",
	}
	request("POST", path+"/test", memberToken, draft, 403)
	if lastPhone != "" {
		t.Fatal("unauthorized SMS test reached provider")
	}

	initialReceipt := testSMSReceipt(t, request("POST", path+"/test", adminToken, draft, 200))
	if lastPhone != "+8613800138000" || len(lastCode) != 6 || lastProvider != service.SMSProviderAliyun {
		t.Fatalf("unexpected SMS test target: phone=%q code=%q provider=%q", lastPhone, lastCode, lastProvider)
	}

	badDrafts := map[string]func(*service.SMSSettingsDraft){
		"bad-provider":     func(d *service.SMSSettingsDraft) { d.Provider = "twilio" },
		"aliyun-sdk-appid": func(d *service.SMSSettingsDraft) { d.SDKAppID = "1400000001" },
		"aliyun-region":    func(d *service.SMSSettingsDraft) { d.Region = "BAD_REGION!" },
		"tencent-no-app": func(d *service.SMSSettingsDraft) {
			d.Provider = service.SMSProviderTencent
			d.SDKAppID = ""
		},
		"tencent-bad-region": func(d *service.SMSSettingsDraft) {
			d.Provider = service.SMSProviderTencent
			d.SDKAppID = "1400000001"
			d.Region = "INVALID REGION"
		},
		"missing-sign":     func(d *service.SMSSettingsDraft) { d.SignName = "" },
		"missing-template": func(d *service.SMSSettingsDraft) { d.TemplateCode = "" },
		"missing-ak":       func(d *service.SMSSettingsDraft) { d.AccessKeyID = "" },
		"crlf":             func(d *service.SMSSettingsDraft) { d.SignName = "bad\r\nsign" },
		"missing-secret":   func(d *service.SMSSettingsDraft) { d.AccessKeySecret = "" },
	}
	for name, mutate := range badDrafts {
		t.Run(name, func(t *testing.T) {
			bad := draft
			bad.AccessKeySecret = "fixture-direct-secret"
			mutate(&bad)
			for _, ep := range []struct{ method, path string }{{"PATCH", path}, {"POST", path + "/test"}} {
				out := request(ep.method, ep.path, adminToken, bad, 400)
				if !strings.Contains(out.Body.String(), "invalid_sms_settings") ||
					(bad.AccessKeySecret != "" && strings.Contains(out.Body.String(), bad.AccessKeySecret)) {
					t.Fatal(out.Body.String())
				}
			}
		})
	}
	badPhone := draft
	badPhone.TestPhone = "12345"
	out := request("POST", path+"/test", adminToken, badPhone, 400)
	if !strings.Contains(out.Body.String(), "invalid_phone") {
		t.Fatal(out.Body.String())
	}
	if sends != 1 {
		t.Fatalf("invalid SMS drafts reached provider: sends=%d", sends)
	}

	// Rejected provider test does not issue a receipt and cannot save.
	draft.AccessKeySecret = "rejected-secret"
	out = request("POST", path+"/test", adminToken, draft, 400)
	if !strings.Contains(out.Body.String(), "sms_test_failed") || strings.Contains(out.Body.String(), "test_receipt") {
		t.Fatal(out.Body.String())
	}
	out = request("PATCH", path, adminToken, draft, 400)
	if !strings.Contains(out.Body.String(), "sms_test_required") {
		t.Fatal(out.Body.String())
	}

	// Receipt bound to previous secret cannot authorize a different secret.
	draft.AccessKeySecret = "aliyun-fixture-secret-2"
	draft.TestReceipt = initialReceipt
	out = request("PATCH", path, adminToken, draft, 400)
	if !strings.Contains(out.Body.String(), "sms_test_required") {
		t.Fatal("receipt for a different effective secret was accepted")
	}

	// Test + save Aliyun settings.
	draft.TestReceipt = testSMSReceipt(t, request("POST", path+"/test", adminToken, draft, 200))
	view := request("PATCH", path, adminToken, draft, 200)
	assertSafeSMSView(t, view, "database", 1)
	if sends != 3 {
		t.Fatalf("saving must not send another SMS: sends=%d", sends)
	}
	record, err := smsStore.Read(ctx)
	if err != nil || len(record.Ciphertext) == 0 || bytes.Contains(record.Ciphertext, []byte(draft.AccessKeySecret)) {
		t.Fatal("expected encrypted stored SMS secret", err)
	}

	// Stale version conflict.
	request("PATCH", path, adminToken, draft, 409)

	// Auth options reflects sms_code_enabled without leaking credentials.
	flags := request("GET", optionsPath, "", nil, 200)
	if !strings.Contains(flags.Body.String(), `"sms_code_enabled":true`) || strings.Contains(flags.Body.String(), "ak-aliyun-fixture") {
		t.Fatalf("unexpected auth options: %s", flags.Body.String())
	}

	// Disabling while mutating fields or supplying secret fails.
	mutatingDisable := draft
	mutatingDisable.Version = 1
	mutatingDisable.Enabled = false
	mutatingDisable.AccessKeySecret = ""
	mutatingDisable.SignName = "OtherSign"
	request("PATCH", path, adminToken, mutatingDisable, 400)

	// Disabling with unchanged fields and empty secret succeeds and retains encrypted secret.
	draft.Version = 1
	draft.Enabled = false
	draft.AccessKeySecret = ""
	draft.TestReceipt = ""
	view = request("PATCH", path, adminToken, draft, 200)
	assertSafeSMSView(t, view, "database", 2)
	flags = request("GET", optionsPath, "", nil, 200)
	if !strings.Contains(flags.Body.String(), `"sms_code_enabled":false`) {
		t.Fatal("disabling SMS did not update auth options")
	}
	request("POST", "/api/v1/auth/sms-codes", "", map[string]string{"phone": "13800138000"}, 403)

	// Re-enabling reuses stored secret for same (provider, access_key_id, sdk_app_id), requiring a fresh test at version 2.
	draft.Version = 2
	draft.Enabled = true
	out = request("PATCH", path, adminToken, draft, 400)
	if !strings.Contains(out.Body.String(), "sms_test_required") {
		t.Fatal("expected fresh test receipt at version 2")
	}
	draft.TestReceipt = testSMSReceipt(t, request("POST", path+"/test", adminToken, draft, 200))
	view = request("PATCH", path, adminToken, draft, 200)
	assertSafeSMSView(t, view, "database", 3)
	effective, err := settings.Runtime(ctx)
	if err != nil || effective.AccessKeySecret != "aliyun-fixture-secret-2" || effective.Provider != service.SMSProviderAliyun {
		t.Fatalf("saved SMS secret not preserved: %+v err=%v", effective, err)
	}

	// Changing AccessKeyID or switching to Tencent must not reuse saved secret.
	tencent := service.SMSSettingsDraft{
		Version: 3,
		SMSSettings: service.SMSSettings{
			SMSPolicy:          service.SMSPolicy{Enabled: true},
			Provider:           service.SMSProviderTencent,
			SignName:           "奇点云",
			TemplateCode:       "2001001",
			SDKAppID:           "1400000001",
			AccessKeyID:        "ak-tencent-fixture",
			TemplateIncludeTTL: true,
		},
		TestPhone: "+86 138-0013-8000",
	}
	out = request("POST", path+"/test", adminToken, tencent, 400)
	if !strings.Contains(out.Body.String(), "invalid_sms_settings") {
		t.Fatal("switching provider must not reuse previous secret")
	}
	tencent.AccessKeySecret = "tencent-fixture-secret-1"
	tencent.TestReceipt = testSMSReceipt(t, request("POST", path+"/test", adminToken, tencent, 200))
	view = request("PATCH", path, adminToken, tencent, 200)
	assertSafeSMSView(t, view, "database", 4)
	effective, err = settings.Runtime(ctx)
	if err != nil || effective.Provider != service.SMSProviderTencent ||
		effective.Region != service.DefaultTencentSMSRegion ||
		!effective.TemplateIncludeTTL ||
		effective.AccessKeySecret != "tencent-fixture-secret-1" {
		t.Fatalf("unexpected Tencent runtime settings: %+v err=%v", effective, err)
	}

	// Unavailable table returns 503 on public options.
	if _, err := db.ExecContext(ctx, "ALTER TABLE platform_sms_settings RENAME TO missing_sms_settings_for_test"); err != nil {
		t.Fatal(err)
	}
	request("GET", optionsPath, "", nil, 503)
}

func testSMSReceipt(t *testing.T, w *httptest.ResponseRecorder) string {
	t.Helper()
	var out struct {
		OK      bool   `json:"ok"`
		Receipt string `json:"test_receipt"`
	}
	if err := json.Unmarshal(w.Body.Bytes(), &out); err != nil || !out.OK || out.Receipt == "" || strings.Contains(w.Body.String(), "fixture-secret") {
		t.Fatalf("missing or unsafe SMS receipt: body=%s err=%v", w.Body.String(), err)
	}
	return out.Receipt
}

func assertSafeSMSView(t *testing.T, w *httptest.ResponseRecorder, source string, version int64) {
	t.Helper()
	var out service.SMSSettingsView
	if err := json.Unmarshal(w.Body.Bytes(), &out); err != nil {
		t.Fatal(err)
	}
	if out.Version != version || out.Source != source || out.SecretConfigured != (version > 0) ||
		strings.Contains(w.Body.String(), `"access_key_secret":`) || strings.Contains(w.Body.String(), "fixture-secret") {
		t.Fatalf("unexpected SMS settings projection for source=%s version=%d: %s", source, version, w.Body.String())
	}
}

func TestDatabaseSMSDisablePreservesLoginableAdmin(t *testing.T) {
	ctx := t.Context()
	db := workspaceTestDB(t)
	authStore := &AuthStore{DB: db}
	smsStore := &SMSSettingsStore{DB: db}
	secret := bytes.Repeat([]byte("k"), 32)
	smsSettings := &service.SMSSettingsService{
		Store:    smsStore,
		Secret:   secret,
		SendTest: func(context.Context, service.SMSSettingsDraft, string, string) error { return nil },
	}
	sink := &codeSink{}
	auth := &service.AuthService{
		Store:         authStore,
		SMSStore:      authStore,
		SMSSender:     sink,
		ReadSMSPolicy: smsSettings.Policy,
		Secret:        secret,
	}

	// Bootstrap an email+password admin, enable SMS in DB, then register a phone-only user and hand off admin solely to the phone account.
	emailAdmin, _, err := auth.RegisterWithPassword(ctx, "backup-admin@example.test", "Backup", "fixture-password", "local")
	if err != nil {
		t.Fatal(err)
	}
	smsDraft := service.SMSSettingsDraft{
		SMSSettings: service.SMSSettings{
			SMSPolicy:    service.SMSPolicy{Enabled: true},
			Provider:     service.SMSProviderAliyun,
			SignName:     "测试签名",
			TemplateCode: "SMS_10001",
			AccessKeyID:  "ak-lockout-test",
		},
		AccessKeySecret: "secret-lockout-test",
		TestPhone:       "13800138000",
	}
	smsDraft.TestReceipt, err = smsSettings.Test(ctx, emailAdmin.ID, smsDraft)
	if err != nil {
		t.Fatal(err)
	}
	saved, err := smsSettings.Save(ctx, emailAdmin.ID, smsDraft)
	if err != nil {
		t.Fatal(err)
	}

	receipt, err := auth.RequestSMSCode(ctx, "13800138000", "auth", "local")
	if err != nil {
		t.Fatal(err)
	}
	phoneAdmin, _, created, err := auth.AuthenticateSMS(ctx, "13800138000", sink.code, receipt.ID, "local")
	if err != nil || !created || phoneAdmin.Email != "" {
		t.Fatalf("expected phone-only user: account=%+v created=%v err=%v", phoneAdmin, created, err)
	}
	adminStore := &AdminStore{DB: db}
	if _, err = adminStore.Set(ctx, emailAdmin.ID, phoneAdmin.ID, service.AdminPatch{Version: phoneAdmin.PlatformAdminVersion, IsPlatformAdmin: true}); err != nil {
		t.Fatal(err)
	}
	// Revoking emailAdmin succeeds while SMS is enabled because phoneAdmin can log in via SMS.
	revokedEmail, err := adminStore.Set(ctx, phoneAdmin.ID, emailAdmin.ID, service.AdminPatch{Version: emailAdmin.PlatformAdminVersion, IsPlatformAdmin: false})
	if err != nil {
		t.Fatalf("expected revoking password admin to succeed while SMS admin remains active: %v", err)
	}

	// Phone-only admin cannot run MailSettings.Test because it has no email address.
	mailSettings := &service.MailSettingsService{
		Store:    &MailSettingsStore{DB: db},
		Secret:   secret,
		SendTest: func(context.Context, service.MailSettingsDraft, string) error { return nil },
	}
	_, err = mailSettings.Test(ctx, phoneAdmin.ID, service.MailSettingsDraft{
		MailSettings: service.MailSettings{
			MailPolicy:  service.MailPolicy{Enabled: true},
			Address:     "mail.example.test:465",
			Host:        "mail.example.test",
			Username:    "sender",
			From:        "sender@example.test",
			ImplicitTLS: true,
		},
		Password: "smtp-fixture-password",
	})
	if failure, ok := errors.AsType[*service.Error](err); !ok || failure.Code != "admin_email_required" || failure.Status != 400 {
		t.Fatalf("expected 400 admin_email_required for phone-only admin mail test, got %v", err)
	}

	// Disabling SMS while only phone-only admin exists must be blocked (409 platform_admin_login_required).
	disableDraft := smsDraft
	disableDraft.Version = saved.Version
	disableDraft.Enabled = false
	disableDraft.AccessKeySecret = ""
	disableDraft.TestReceipt = ""
	_, err = smsSettings.Save(ctx, phoneAdmin.ID, disableDraft)
	if failure, ok := errors.AsType[*service.Error](err); !ok || failure.Code != "platform_admin_login_required" || failure.Status != 409 {
		t.Fatalf("expected 409 platform_admin_login_required when disabling SMS with only phone admin, got %v", err)
	}

	// Grant platform admin back to emailAdmin -> disabling SMS now succeeds.
	granted, err := adminStore.Set(ctx, phoneAdmin.ID, emailAdmin.ID, service.AdminPatch{Version: revokedEmail.Version, IsPlatformAdmin: true})
	if err != nil {
		t.Fatal(err)
	}
	disabled, err := smsSettings.Save(ctx, phoneAdmin.ID, disableDraft)
	if err != nil {
		t.Fatalf("expected SMS disable to succeed with password admin present: %v", err)
	}

	// Now SMS and Mail are both disabled -> revoking the password admin must fail.
	_, err = adminStore.Set(ctx, phoneAdmin.ID, emailAdmin.ID, service.AdminPatch{Version: granted.Version, IsPlatformAdmin: false})
	assertPlatformPasswordAdminError(t, err)

	// Re-enable SMS -> revoking the password admin is now permitted again.
	reenable := smsDraft
	reenable.Version = disabled.Version
	reenable.AccessKeySecret = ""
	reenable.TestReceipt, err = smsSettings.Test(ctx, phoneAdmin.ID, reenable)
	if err != nil {
		t.Fatal(err)
	}
	if _, err = smsSettings.Save(ctx, phoneAdmin.ID, reenable); err != nil {
		t.Fatal(err)
	}
	if _, err = adminStore.Set(ctx, phoneAdmin.ID, emailAdmin.ID, service.AdminPatch{Version: granted.Version, IsPlatformAdmin: false}); err != nil {
		t.Fatalf("expected revoking password admin to succeed while SMS admin remains active: %v", err)
	}
}
