package repository

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/unrealm-ai/kikonow/backend/internal/platform/controller"
	"github.com/unrealm-ai/kikonow/backend/internal/platform/service"
)

func TestLegalSettingsPlatformHTTP(t *testing.T) {
	db, _, _, _, actor, _, cookie := managerFixture(t)
	siteSvc := &service.SiteSettingsService{Store: &SiteSettingsStore{DB: db}}
	legalSvc := &service.LegalSettingsService{Store: &LegalSettingsStore{DB: db}, Site: siteSvc}
	authSvc := &service.AuthService{
		Store:           &AuthStore{DB: db},
		Secret:          []byte("legal-settings-test-auth-secret-01"),
		ReadLegalPolicy: legalSvc.ConsentPolicy,
	}
	api := (&controller.Server{
		Auth:   authSvc,
		Site:   siteSvc,
		Legal:  legalSvc,
		Origin: "https://kikoteam.com",
	}).Handler()

	callAdmin := func(method, body string, auth, csrf bool, status int) (service.LegalSettings, string) {
		t.Helper()
		r := httptest.NewRequest(method, "/api/v1/platform/legal-settings", strings.NewReader(body))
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
		var out service.LegalSettings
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

	callPublicSite := func() struct {
		service.SiteConfig
		Legal service.PublicLegalSummary `json:"legal"`
	} {
		t.Helper()
		r := httptest.NewRequest(http.MethodGet, "/api/v1/site", nil)
		w := httptest.NewRecorder()
		api.ServeHTTP(w, r)
		if w.Code != http.StatusOK {
			t.Fatalf("GET /api/v1/site: got HTTP %d: %s", w.Code, w.Body)
		}
		var out struct {
			service.SiteConfig
			Legal service.PublicLegalSummary `json:"legal"`
		}
		if err := json.Unmarshal(w.Body.Bytes(), &out); err != nil {
			t.Fatal(err)
		}
		return out
	}

	callPublicDoc := func(slug string, wantStatus int) service.PublicLegalDocument {
		t.Helper()
		r := httptest.NewRequest(http.MethodGet, "/api/v1/legal/documents/"+slug, nil)
		w := httptest.NewRecorder()
		api.ServeHTTP(w, r)
		if w.Code != wantStatus {
			t.Fatalf("GET /api/v1/legal/documents/%s: got HTTP %d, want %d: %s", slug, w.Code, wantStatus, w.Body)
		}
		var out service.PublicLegalDocument
		if wantStatus == http.StatusOK {
			if err := json.Unmarshal(w.Body.Bytes(), &out); err != nil {
				t.Fatal(err)
			}
		}
		return out
	}

	callRegister := func(body string, wantStatus int) string {
		t.Helper()
		r := httptest.NewRequest(http.MethodPost, "/api/v1/auth/registrations", strings.NewReader(body))
		r.Header.Set("Origin", "https://kikoteam.com")
		r.Header.Set("X-CSRF-Protection", "1")
		w := httptest.NewRecorder()
		api.ServeHTTP(w, r)
		if w.Code != wantStatus {
			t.Fatalf("POST /api/v1/auth/registrations: got HTTP %d, want %d: %s", w.Code, wantStatus, w.Body)
		}
		if wantStatus == http.StatusCreated {
			return ""
		}
		var errBody struct {
			Error struct {
				Code string `json:"code"`
			} `json:"error"`
		}
		if err := json.Unmarshal(w.Body.Bytes(), &errBody); err != nil {
			t.Fatal(err)
		}
		return errBody.Error.Code
	}

	// Default state: disabled publicly, docs 404, registration does not require agreements_accepted.
	site := callPublicSite()
	if site.Legal.Enabled || site.Legal.RequireConsentOnRegister || len(site.Legal.Documents) != 0 {
		t.Fatalf("legal should default to disabled on public site: %+v", site.Legal)
	}
	callPublicDoc("terms", http.StatusNotFound)
	callPublicDoc("privacy", http.StatusNotFound)
	callRegister(`{"method":"password","email":"before-enable@example.test","name":"Before","password":"valid-password-1"}`, http.StatusCreated)

	// Unauthenticated and non-admin callers cannot read or write admin legal settings.
	callAdmin(http.MethodGet, "", false, false, http.StatusUnauthorized)
	if _, code := callAdmin(http.MethodGet, "", true, false, http.StatusForbidden); code != "platform_admin_required" {
		t.Fatalf("non-admin GET code = %q, want platform_admin_required", code)
	}

	// Promote to platform admin and check initial defaults.
	reviewExec(t, db, `UPDATE platform_accounts SET is_platform_admin=true WHERE id=$1`, actor)
	initial, _ := callAdmin(http.MethodGet, "", true, false, http.StatusOK)
	if initial.Version != 0 || initial.Source != "default" || initial.Enabled || len(initial.Documents) != 2 || len(initial.DefaultDocuments) != 2 {
		t.Fatalf("unexpected initial legal settings: version=%d source=%q enabled=%v docs=%d defaults=%d",
			initial.Version, initial.Source, initial.Enabled, len(initial.Documents), len(initial.DefaultDocuments))
	}

	// Enable default User Agreement + Privacy Policy plus a custom Cookie Policy.
	docsToSave := append(initial.Documents, service.LegalDocument{
		Slug:           "cookies",
		Enabled:        true,
		RequireConsent: false,
		ShowInFooter:   true,
		TitleZH:        "Cookie 政策",
		TitleEN:        "Cookie Policy",
		ContentZH:      "# Cookie 政策\n由 {{company_name}} 提供。",
		ContentEN:      "# Cookie Policy\nOperated by {{company_name}}.",
	})
	enablePayload, err := json.Marshal(map[string]any{
		"expected_version":            0,
		"enabled":                     true,
		"require_consent_on_register": true,
		"documents":                   docsToSave,
	})
	if err != nil {
		t.Fatal(err)
	}
	callAdmin(http.MethodPatch, string(enablePayload), true, false, http.StatusForbidden)
	saved, _ := callAdmin(http.MethodPatch, string(enablePayload), true, true, http.StatusOK)
	if saved.Version != 1 || saved.Source != "database" || !saved.Enabled || !saved.RequireConsentOnRegister || len(saved.Documents) != 3 || saved.UpdatedAt == nil {
		t.Fatalf("unexpected saved legal settings: %+v", saved)
	}

	// Public site exposes lightweight metadata for all 3 active documents.
	site = callPublicSite()
	if !site.Legal.Enabled || !site.Legal.RequireConsentOnRegister || len(site.Legal.Documents) != 3 {
		t.Fatalf("unexpected public site legal summary after enable: %+v", site.Legal)
	}

	// Public legal document endpoint serves interpolated content and sibling navigation.
	termsDoc := callPublicDoc("terms", http.StatusOK)
	if termsDoc.Slug != "terms" || len(termsDoc.Documents) != 3 || !strings.Contains(termsDoc.ContentZH, service.DefaultSiteCompanyName) || !strings.Contains(termsDoc.ContentEN, service.DefaultCompanyNameEN) {
		t.Fatalf("unexpected public terms doc: slug=%q siblings=%d", termsDoc.Slug, len(termsDoc.Documents))
	}
	cookieDoc := callPublicDoc("cookies", http.StatusOK)
	if !strings.Contains(cookieDoc.ContentZH, service.DefaultSiteCompanyName) || !strings.Contains(cookieDoc.ContentEN, service.DefaultCompanyNameEN) {
		t.Fatalf("custom policy interpolation failed: zh=%q en=%q", cookieDoc.ContentZH, cookieDoc.ContentEN)
	}

	// Registration now enforces agreements_accepted=true on the server.
	if code := callRegister(`{"method":"password","email":"no-consent@example.test","name":"NoConsent","password":"valid-password-1"}`, http.StatusBadRequest); code != "agreements_acceptance_required" {
		t.Fatalf("missing consent code = %q, want agreements_acceptance_required", code)
	}
	callRegister(`{"method":"password","email":"with-consent@example.test","name":"WithConsent","password":"valid-password-1","agreements_accepted":true}`, http.StatusCreated)

	// Stale expected_version returns 409 conflict.
	if _, code := callAdmin(http.MethodPatch, string(enablePayload), true, true, http.StatusConflict); code != "legal_settings_version_conflict" {
		t.Fatalf("stale version code = %q, want legal_settings_version_conflict", code)
	}

	// Disabling hides public documents and relaxes registration consent again.
	disablePayload, err := json.Marshal(map[string]any{
		"expected_version":            1,
		"enabled":                     false,
		"require_consent_on_register": true,
		"documents":                   saved.Documents,
	})
	if err != nil {
		t.Fatal(err)
	}
	disabled, _ := callAdmin(http.MethodPatch, string(disablePayload), true, true, http.StatusOK)
	if disabled.Version != 2 || disabled.Enabled {
		t.Fatalf("unexpected disabled settings: %+v", disabled)
	}
	site = callPublicSite()
	if site.Legal.Enabled || len(site.Legal.Documents) != 0 {
		t.Fatalf("public site should hide legal when disabled: %+v", site.Legal)
	}
	callPublicDoc("terms", http.StatusNotFound)
	callRegister(`{"method":"password","email":"after-disable@example.test","name":"AfterDisable","password":"valid-password-1"}`, http.StatusCreated)
}
