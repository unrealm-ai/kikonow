package repository

import (
	"encoding/base64"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/unrealm-ai/kikoteam/backend/internal/platform/controller"
	"github.com/unrealm-ai/kikoteam/backend/internal/platform/service"
)

func TestSiteSettingsPlatformHTTP(t *testing.T) {
	db, _, _, _, actor, _, cookie := managerFixture(t)
	store := &SiteSettingsStore{DB: db}
	svc := &service.SiteSettingsService{Store: store}
	api := (&controller.Server{
		Auth:   &service.AuthService{Store: &AuthStore{DB: db}},
		Site:   svc,
		Origin: "https://kikoteam.com",
	}).Handler()

	callAdmin := func(method, body string, auth, csrf bool, status int) (service.SiteSettings, string) {
		t.Helper()
		r := httptest.NewRequest(method, "/api/v1/platform/site-settings", strings.NewReader(body))
		if auth {
			r.Header.Set("Cookie", cookie)
		}
		if csrf {
			r.Header.Set("Origin", "https://kikoteam.com")
			r.Header.Set("X-CSRF-Protection", "1")
		}
		w := httptest.NewRecorder()
		api.ServeHTTP(w, r)
		if w.Code != status {
			t.Fatalf("%s admin: got HTTP %d, want %d: %s", method, w.Code, status, w.Body)
		}
		var out service.SiteSettings
		if status == http.StatusOK {
			if err := json.Unmarshal(w.Body.Bytes(), &out); err != nil {
				t.Fatal(err)
			}
			return out, ""
		}
		var errBody struct {
			Error struct {
				Code string `json:"code"`
			} `json:"error"`
		}
		if err := json.Unmarshal(w.Body.Bytes(), &errBody); err != nil {
			t.Fatalf("%s admin: decode error: %v (%s)", method, err, w.Body)
		}
		return out, errBody.Error.Code
	}

	callPublic := func() service.SiteConfig {
		t.Helper()
		r := httptest.NewRequest(http.MethodGet, "/api/v1/site", nil)
		w := httptest.NewRecorder()
		api.ServeHTTP(w, r)
		if w.Code != http.StatusOK {
			t.Fatalf("GET /api/v1/site: got HTTP %d: %s", w.Code, w.Body)
		}
		var out service.SiteConfig
		if err := json.Unmarshal(w.Body.Bytes(), &out); err != nil {
			t.Fatal(err)
		}
		return out
	}

	// Anonymous public read returns built-in defaults before any admin save.
	pub := callPublic()
	if pub.WechatGroupQR != service.DefaultSiteWechatGroupQR ||
		len(pub.ContactEmails) != 1 || pub.ContactEmails[0] != service.DefaultSiteContactEmail ||
		pub.ContactPhone != "" ||
		pub.ICPFiling != service.DefaultSiteICPFiling ||
		pub.PublicSecurityFiling != "" ||
		pub.CompanyName != service.DefaultSiteCompanyName ||
		pub.CompanyWebsite != service.DefaultSiteCompanyWebsite {
		t.Fatalf("unexpected default public view: %+v", pub)
	}

	// Unauthenticated and non-admin callers cannot read or edit admin settings.
	callAdmin(http.MethodGet, "", false, false, http.StatusUnauthorized)
	if _, code := callAdmin(http.MethodGet, "", true, false, http.StatusForbidden); code != "platform_admin_required" {
		t.Fatalf("non-admin GET code = %q, want platform_admin_required", code)
	}
	const validPatch = `{"expected_version":0,"wechat_group_qr":"/brand/community-group-qr.jpg","contact_emails":["public@weizhilingyu.com","bd@weizhilingyu.com"],"contact_phone":"0571-88888888","icp_filing":"浙ICP备2023040519号-3","public_security_filing":"浙公网安备 33010602012345号","company_name":"杭州未知领域有限公司","company_website":"https://weizhilingyu.com"}`
	callAdmin(http.MethodPatch, validPatch, true, true, http.StatusForbidden)

	// Promote to platform admin and check CSRF and default response.
	reviewExec(t, db, `UPDATE platform_accounts SET is_platform_admin=true WHERE id=$1`, actor)
	callAdmin(http.MethodPatch, validPatch, true, false, http.StatusForbidden)

	got, _ := callAdmin(http.MethodGet, "", true, false, http.StatusOK)
	if got.Version != 0 || got.Source != "default" || got.ICPFiling != service.DefaultSiteICPFiling || len(got.ContactEmails) != 1 {
		t.Fatalf("unexpected initial admin read: %+v", got)
	}

	// Reject more than 3 emails.
	if _, code := callAdmin(http.MethodPatch, `{"expected_version":0,"wechat_group_qr":"","contact_emails":["a@b.com","c@d.com","e@f.com","g@h.com"],"contact_phone":"","icp_filing":"","public_security_filing":"","company_name":"","company_website":""}`, true, true, http.StatusBadRequest); code != "too_many_site_emails" {
		t.Fatalf("4 emails code = %q, want too_many_site_emails", code)
	}

	// First save persists custom settings and increments version to 1.
	got, _ = callAdmin(http.MethodPatch, validPatch, true, true, http.StatusOK)
	if got.Version != 1 || got.Source != "database" || len(got.ContactEmails) != 2 || got.ContactPhone != "0571-88888888" || got.PublicSecurityFiling != "浙公网安备 33010602012345号" {
		t.Fatalf("unexpected first save: %+v", got)
	}
	pub = callPublic()
	if len(pub.ContactEmails) != 2 || pub.ContactEmails[1] != "bd@weizhilingyu.com" || pub.ContactPhone != "0571-88888888" || pub.PublicSecurityFiling != "浙公网安备 33010602012345号" {
		t.Fatalf("unexpected public view after save: %+v", pub)
	}

	// Stale expected_version returns 409 conflict.
	if _, code := callAdmin(http.MethodPatch, validPatch, true, true, http.StatusConflict); code != "site_settings_version_conflict" {
		t.Fatalf("stale version code = %q, want site_settings_version_conflict", code)
	}

	// Upload a >16 KiB PNG QR data URL (exercises widened requestPolicy) and verify persistence.
	largePNG := append([]byte{0x89, 'P', 'N', 'G', '\r', '\n', 0x1a, '\n'}, make([]byte, 32*1024)...)
	qrDataURL := "data:image/png;base64," + base64.StdEncoding.EncodeToString(largePNG)
	payload, err := json.Marshal(map[string]any{
		"expected_version":       1,
		"wechat_group_qr":        qrDataURL,
		"contact_emails":         []string{"a@weizhilingyu.com", "b@weizhilingyu.com", "c@weizhilingyu.com"},
		"contact_phone":          "400-100-2000",
		"icp_filing":             "浙ICP备2023040519号-3",
		"public_security_filing": "",
		"company_name":           "杭州未知领域有限公司",
		"company_website":        "https://weizhilingyu.com",
	})
	if err != nil {
		t.Fatal(err)
	}
	got, _ = callAdmin(http.MethodPatch, string(payload), true, true, http.StatusOK)
	if got.Version != 2 || got.WechatGroupQR != qrDataURL || len(got.ContactEmails) != 3 {
		t.Fatalf("unexpected QR upload save: version=%d emails=%d", got.Version, len(got.ContactEmails))
	}

	// Clearing all optional fields persists empty values and never falls back to built-in defaults.
	clearPayload := `{"expected_version":2,"wechat_group_qr":"","contact_emails":[],"contact_phone":"","icp_filing":"","public_security_filing":"","company_name":"","company_website":""}`
	got, _ = callAdmin(http.MethodPatch, clearPayload, true, true, http.StatusOK)
	if got.Version != 3 || got.Source != "database" || got.WechatGroupQR != "" || len(got.ContactEmails) != 0 || got.ICPFiling != "" || got.CompanyName != "" || got.CompanyWebsite != "" {
		t.Fatalf("unexpected clear save: %+v", got)
	}
	pub = callPublic()
	if pub.WechatGroupQR != "" || len(pub.ContactEmails) != 0 || pub.ContactPhone != "" || pub.ICPFiling != "" || pub.PublicSecurityFiling != "" || pub.CompanyName != "" || pub.CompanyWebsite != "" {
		t.Fatalf("cleared settings leaked or fell back to defaults: %+v", pub)
	}
}
