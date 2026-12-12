package repository

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/unrealm-ai/kikoteam/backend/internal/platform/controller"
	"github.com/unrealm-ai/kikoteam/backend/internal/platform/service"
)

type supplementProvider struct {
	*setupProvider
	scopes    service.FeishuScopeInventory
	prepared  []string
	updateApp string
}

func (p *supplementProvider) PermissionInventory(_ context.Context, app, secret string) (service.FeishuScopeInventory, error) {
	if app != "cli_supplement" || secret != "fixture-secret" {
		return nil, service.Fail("wrong_fixture", 502, "unexpected app")
	}
	return p.scopes, nil
}

func (p *supplementProvider) BeginPermissionUpdate(_ context.Context, app string, scopes []string) (service.FeishuBegin, error) {
	p.updateApp, p.prepared = app, slices.Clone(scopes)
	return service.FeishuBegin{URL: "https://open.feishu.cn/page/launcher?clientID=" + app + "&user_code=test", ExpiresIn: 600}, nil
}

func TestFeishuPermissionSupplementHTTPDoesNotReplaceBindingOrReapplyPending(t *testing.T) {
	db, _, _, workspace, actor, employee, cookie := managerFixture(t)
	ctx := context.Background()
	now := time.Now().UTC()
	provider := &supplementProvider{setupProvider: &setupProvider{
		ready: true, result: service.FeishuPoll{State: "credentials_saved", AppID: "cli_supplement", Secret: "fixture-secret"},
	}, scopes: service.FeishuScopeInventory{}}
	channels := &service.ChannelService{Store: &ChannelStore{DB: db}, Secret: []byte(strings.Repeat("s", 32))}
	setup := &service.FeishuSetupService{Store: &FeishuSetupStore{DB: db}, Channels: channels, Provider: provider, Now: func() time.Time { return now }}
	_, err := setup.StartWithContactRange(ctx, workspace, actor, employee, "supplement-fixture", false)
	if err != nil {
		t.Fatal(err)
	}
	now = now.Add(6 * time.Second)
	setup.AdvanceBackground(ctx, func(err error) { t.Error(err) })
	binding, err := channels.Get(ctx, workspace, actor, employee)
	if err != nil {
		t.Fatal(err)
	}
	for _, p := range service.FeishuPermissions() {
		provider.scopes[p.Scope] = "granted"
	}
	delete(provider.scopes, service.FeishuContactRangeScope)
	const absent, awaiting, uncertain = "wiki:wiki:readonly", "drive:file:upload", "docx:document:readonly"
	delete(provider.scopes, absent)
	provider.scopes[awaiting], provider.scopes[uncertain] = "awaiting", "unknown"
	auth := &service.AuthService{Store: &AuthStore{DB: db}}
	h := (&controller.Server{Auth: auth, Channels: channels, FeishuSetup: setup, Origin: "http://localhost"}).Handler()
	path := "/api/v1/workspaces/" + workspace + "/agents/" + employee + "/channels/feishu/permission-supplement"
	do := func(method, body string, csrf bool) *httptest.ResponseRecorder {
		t.Helper()
		req := httptest.NewRequest(method, path, strings.NewReader(body))
		req.Header.Set("Cookie", cookie)
		if csrf {
			req.Header.Set("X-CSRF-Protection", "1")
		}
		out := httptest.NewRecorder()
		h.ServeHTTP(out, req)
		return out
	}
	parse := func(raw *httptest.ResponseRecorder) service.FeishuPermissionSupplement {
		t.Helper()
		var result service.FeishuPermissionSupplement
		if raw.Code != 200 || raw.Header().Get("Cache-Control") != "no-store" || json.Unmarshal(raw.Body.Bytes(), &result) != nil || strings.Contains(raw.Body.String(), "fixture-secret") {
			t.Fatal(raw.Code, raw.Body.String())
		}
		return result
	}
	if r := do(http.MethodPost, "{}", false); r.Code != 403 {
		t.Fatal(r.Code)
	}
	if r := do(http.MethodPost, `{"app_id":"cli_wrong"}`, true); r.Code != 400 {
		t.Fatal(r.Code)
	}
	preview := parse(do(http.MethodGet, "", false))
	if preview.VerificationURL != "" || provider.updateApp != "" || !slices.Equal(preview.Missing, []string{absent}) ||
		!slices.Equal(preview.Awaiting, []string{awaiting}) || !slices.Equal(preview.Unconfirmed, []string{uncertain}) {
		t.Fatal(preview)
	}
	prepared := parse(do(http.MethodPost, "{}", true))
	if prepared.VerificationURL == "" || prepared.ExpiresAt == nil || provider.updateApp != binding.AppID || !slices.Equal(provider.prepared, []string{absent}) {
		t.Fatal(prepared, provider.prepared)
	}
	provider.scopes[absent] = "granted"
	after := parse(do(http.MethodGet, "", false))
	if len(after.Missing) != 0 || after.VerificationURL != "" {
		t.Fatal(after)
	}
	if same, err := channels.Get(ctx, workspace, actor, employee); err != nil || same.ID != binding.ID || same.Generation != binding.Generation || same.Revision != binding.Revision {
		t.Fatal("binding changed", err)
	}
	if provider.begins.Load() != 1 || provider.rangeWrites.Load() != 0 {
		t.Fatal("old app was recreated or expanded")
	}
}
