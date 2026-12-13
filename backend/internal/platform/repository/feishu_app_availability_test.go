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

type availabilityProvider struct {
	*supplementProvider
	qrScopes []service.FeishuPermission
	applied  []string
}

func (p *availabilityProvider) BeginWithPermissions(ctx context.Context, name, description string, permissions []service.FeishuPermission) (service.FeishuBegin, error) {
	p.qrScopes = slices.Clone(permissions)
	return p.Begin(ctx, name, description)
}
func (p *availabilityProvider) ExpandAppAvailability(_ context.Context, app, secret string, guard func() error) error {
	if app != "cli_supplement" || secret != "fixture-secret" {
		return service.Fail("unexpected_binding", 409, "wrong app or generation")
	}
	if err := guard(); err != nil {
		return err
	}
	p.applied = append(p.applied, app)
	return nil
}

func TestFeishuWholeOrganizationAvailability(t *testing.T) {
	for _, mode := range []string{"qr", "supplement", "rotated", "interrupted", "already_granted"} {
		t.Run(mode, func(t *testing.T) {
			testFeishuAvailability(t, mode)
		})
	}
}

func testFeishuAvailability(t *testing.T, mode string) {
	t.Helper()
	db, _, _, workshop, actor, employee, cookie := managerFixture(t)
	ctx := t.Context()
	now := time.Now().UTC()
	store := NewChannelStore(db)
	channels := &service.ChannelService{Store: store, Secret: []byte(strings.Repeat("s", 32))}
	provider := &availabilityProvider{supplementProvider: &supplementProvider{
		setupProvider: &setupProvider{ready: true, result: service.FeishuPoll{State: "credentials_saved", AppID: "cli_supplement", Secret: "fixture-secret"}},
		scopes:        service.FeishuScopeInventory{},
	}}
	for _, scope := range service.FeishuPermissions() {
		provider.scopes[scope.Scope] = "granted"
	}
	serviceFor := func() *service.FeishuSetupService {
		return &service.FeishuSetupService{Store: &FeishuSetupStore{DB: db}, Channels: channels, Provider: provider, Now: func() time.Time { return now }}
	}
	setup := serviceFor()
	server := (&controller.Server{Auth: &service.AuthService{Store: &AuthStore{DB: db}}, Channels: channels, FeishuSetup: setup, Origin: "http://localhost"}).Handler()
	base := "/api/v1/workspaces/" + workshop + "/agents/" + employee + "/channels/feishu"
	post := func(route, body string, status int) *httptest.ResponseRecorder {
		t.Helper()
		r := httptest.NewRequest(http.MethodPost, base+route, strings.NewReader(body))
		r.Header.Set("Cookie", cookie)
		r.Header.Set("Idempotency-Key", "availability-fixture")
		r.Header.Set("X-CSRF-Protection", "1")
		out := httptest.NewRecorder()
		server.ServeHTTP(out, r)
		if out.Code != status {
			t.Fatalf("%s: HTTP %d: %s", route, out.Code, out.Body)
		}
		return out
	}
	body := `{"all_contacts":false}`
	if mode == "qr" {
		body = `{"all_contacts":false,"all_employees":true}`
	}
	post("/registration", body, 202)
	if slices.ContainsFunc(provider.qrScopes, func(p service.FeishuPermission) bool {
		return p.Scope == service.FeishuAppAvailabilityScope && !p.Required
	}) != (mode == "qr") {
		t.Fatal("QR didn't reflect explicit choice")
	}
	now = now.Add(6 * time.Second)
	setup.AdvanceBackground(ctx, func(err error) { t.Error(err) })
	binding, err := channels.Get(ctx, workshop, actor, employee)
	if err != nil {
		t.Fatal(err)
	}
	status := func() string {
		t.Helper()
		v, err := store.FeishuAvailabilityStatus(ctx, binding)
		if err != nil {
			t.Fatal(err)
		}
		return v
	}
	if mode != "qr" {
		post("/permission-supplement", "{}", 200)
		if status() != "" || slices.Contains(provider.prepared, service.FeishuAppAvailabilityScope) {
			t.Fatal("ordinary supplement changed app availability")
		}
		if mode == "already_granted" {
			provider.scopes[service.FeishuAppAvailabilityScope] = "granted"
		}
		out := post("/permission-supplement", `{"all_employees":true}`, 200)
		var got service.FeishuPermissionSupplement
		if err := json.Unmarshal(out.Body.Bytes(), &got); err != nil {
			t.Fatal(err)
		}
		wantURL := mode != "already_granted"
		if got.Availability != "waiting_permission" || (got.VerificationURL != "") != wantURL ||
			slices.Contains(provider.prepared, service.FeishuAppAvailabilityScope) != wantURL {
			t.Fatal("supplement not scoped to the explicit request", got)
		}
	}
	if status() != "waiting_permission" || len(provider.applied) != 0 {
		t.Fatal("did not persist the request without a provider write", status(), provider.applied)
	}

	if mode != "already_granted" {
		// The first pass observes the missing provider grant. No browser
		// action is consulted by the worker after the provider grants it.
		checkFeishuAvailability(t, serviceFor())
		if status() != "waiting_permission" || len(provider.applied) != 0 {
			t.Fatal("attempted write before provider authorization")
		}
		provider.scopes[service.FeishuAppAvailabilityScope] = "granted"
	}
	if mode == "rotated" {
		secret := "new-fixture-secret"
		rotated, err := channels.PutProvider(ctx, workshop, actor, employee, "feishu", service.ChannelPut{
			Version: binding.Revision, AppID: binding.AppID, AppSecret: &secret, Enabled: true,
			Trigger: binding.Trigger, History: binding.History, Access: binding.Access,
		})
		if err != nil || rotated.Generation <= binding.Generation {
			t.Fatal("fixture could not rotate credentials", err)
		}
		binding = rotated
	}
	if mode == "interrupted" {
		if _, err := db.ExecContext(ctx, `UPDATE platform_feishu_permission_checks SET availability_status='applying' WHERE binding_id=$1`, binding.ID); err != nil {
			t.Fatal(err)
		}
	}
	check := func() {
		t.Helper()
		if _, err := db.ExecContext(ctx, `UPDATE platform_feishu_permission_checks SET next_check_at=now() WHERE binding_id=$1`, binding.ID); err != nil {
			t.Fatal(err)
		}
		checkFeishuAvailability(t, serviceFor())
	}
	check()
	check() // a completed or interrupted operation must not replay
	wantStatus, wantWrites := "applied", 1
	if mode == "rotated" {
		wantStatus, wantWrites = "", 0
	} else if mode == "interrupted" {
		wantStatus, wantWrites = "uncertain", 0
	}
	if status() != wantStatus || len(provider.applied) != wantWrites {
		t.Fatal("wrong durable availability outcome", mode, status(), provider.applied)
	}
}

func checkFeishuAvailability(t *testing.T, s *service.FeishuSetupService) {
	t.Helper()
	if found, err := s.CheckNextBinding(t.Context()); err != nil || !found {
		t.Fatal("no due availability observation", found, err)
	}
}
