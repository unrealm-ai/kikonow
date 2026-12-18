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

func TestCommunitySettingsPlatformHTTP(t *testing.T) {
	db, _, _, _, actor, _, cookie := managerFixture(t)
	store := &CommunitySettingsStore{DB: db}
	svc := &service.CommunitySettingsService{Store: store}
	api := (&controller.Server{
		Auth:      &service.AuthService{Store: &AuthStore{DB: db}},
		Community: svc,
		Origin:    "https://kikoteam.com",
	}).Handler()

	callAdmin := func(method, body string, auth, csrf bool, status int) (service.CommunitySettings, string) {
		t.Helper()
		r := httptest.NewRequest(method, "/api/v1/platform/community-settings", strings.NewReader(body))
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
		var out service.CommunitySettings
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

	callPublic := func() service.CommunityPublicView {
		t.Helper()
		r := httptest.NewRequest(http.MethodGet, "/api/v1/community", nil)
		w := httptest.NewRecorder()
		api.ServeHTTP(w, r)
		if w.Code != http.StatusOK {
			t.Fatalf("GET /api/v1/community: got HTTP %d: %s", w.Code, w.Body)
		}
		var out service.CommunityPublicView
		if err := json.Unmarshal(w.Body.Bytes(), &out); err != nil {
			t.Fatal(err)
		}
		return out
	}

	// Anonymous public read returns built-in default before any admin save.
	pub := callPublic()
	if !pub.Enabled || len(pub.Groups) != 1 || pub.Groups[0].QRImage != service.DefaultCommunityGroupQRPath || len(pub.Contacts) != 1 {
		t.Fatalf("unexpected default public view: %+v", pub)
	}

	// Unauthenticated and non-admin callers cannot read or edit admin settings.
	callAdmin(http.MethodGet, "", false, false, http.StatusUnauthorized)
	if _, code := callAdmin(http.MethodGet, "", true, false, http.StatusForbidden); code != "platform_admin_required" {
		t.Fatalf("non-admin GET code = %q, want platform_admin_required", code)
	}
	const validPatch = `{"expected_version":0,"enabled":true,"groups":[{"name":"官方交流群","description":"扫码入群","qr_image":"/brand/community-group-qr.jpg","link_url":""}],"contacts":[{"kind":"email","label":"商务合作","value":"bd@kikoteam.com","description":"工作日回复","qr_image":""}]}`
	callAdmin(http.MethodPatch, validPatch, true, true, http.StatusForbidden)

	// Promote to platform admin and check CSRF and default response.
	reviewExec(t, db, `UPDATE platform_accounts SET is_platform_admin=true WHERE id=$1`, actor)
	callAdmin(http.MethodPatch, validPatch, true, false, http.StatusForbidden)

	got, _ := callAdmin(http.MethodGet, "", true, false, http.StatusOK)
	if got.Version != 0 || got.Source != "default" || !got.Enabled || len(got.Groups) != 1 || len(got.Contacts) != 1 {
		t.Fatalf("unexpected initial admin read: %+v", got)
	}

	// Enabling with empty groups and contacts is rejected.
	if _, code := callAdmin(http.MethodPatch, `{"expected_version":0,"enabled":true,"groups":[],"contacts":[]}`, true, true, http.StatusBadRequest); code != "community_settings_incomplete" {
		t.Fatalf("empty enabled code = %q, want community_settings_incomplete", code)
	}

	// First save persists custom settings and increments version to 1.
	got, _ = callAdmin(http.MethodPatch, validPatch, true, true, http.StatusOK)
	if got.Version != 1 || got.Source != "database" || !got.Enabled || got.Groups[0].Name != "官方交流群" || got.Contacts[0].Value != "bd@kikoteam.com" {
		t.Fatalf("unexpected first save: %+v", got)
	}
	pub = callPublic()
	if !pub.Enabled || len(pub.Groups) != 1 || pub.Groups[0].Name != "官方交流群" || pub.Contacts[0].Value != "bd@kikoteam.com" {
		t.Fatalf("unexpected public view after save: %+v", pub)
	}

	// Stale expected_version returns 409 conflict.
	if _, code := callAdmin(http.MethodPatch, validPatch, true, true, http.StatusConflict); code != "community_settings_version_conflict" {
		t.Fatalf("stale version code = %q, want community_settings_version_conflict", code)
	}

	// Upload a >16 KiB PNG QR data URL (exercises widened requestPolicy) and verify persistence.
	largePNG := append([]byte{0x89, 'P', 'N', 'G', '\r', '\n', 0x1a, '\n'}, make([]byte, 32*1024)...)
	qrDataURL := "data:image/png;base64," + base64.StdEncoding.EncodeToString(largePNG)
	payload, err := json.Marshal(map[string]any{
		"expected_version": 1,
		"enabled":          true,
		"groups": []map[string]string{
			{"name": "新群二维码", "description": "长期有效", "qr_image": qrDataURL, "link_url": "https://applink.feishu.cn/client/chat/chatter/add_by_link?link_token=demo"},
		},
		"contacts": []map[string]string{
			{"kind": "wechat", "label": "官方客服", "value": "kiko_helper", "description": "备注公司名", "qr_image": qrDataURL},
		},
	})
	if err != nil {
		t.Fatal(err)
	}
	got, _ = callAdmin(http.MethodPatch, string(payload), true, true, http.StatusOK)
	if got.Version != 2 || got.Groups[0].QRImage != qrDataURL || got.Contacts[0].QRImage != qrDataURL {
		t.Fatalf("unexpected QR upload save: version=%d", got.Version)
	}

	// Disabling keeps saved drafts in admin view, hides them publicly, and never falls back to built-in default.
	disablePayload, err := json.Marshal(map[string]any{
		"expected_version": 2,
		"enabled":          false,
		"groups":           got.Groups,
		"contacts":         got.Contacts,
	})
	if err != nil {
		t.Fatal(err)
	}
	got, _ = callAdmin(http.MethodPatch, string(disablePayload), true, true, http.StatusOK)
	if got.Version != 3 || got.Source != "database" || got.Enabled || len(got.Groups) != 1 {
		t.Fatalf("unexpected disable save: %+v", got)
	}
	pub = callPublic()
	if pub.Enabled || len(pub.Groups) != 0 || len(pub.Contacts) != 0 {
		t.Fatalf("disabled settings leaked or fell back to default: %+v", pub)
	}
}
