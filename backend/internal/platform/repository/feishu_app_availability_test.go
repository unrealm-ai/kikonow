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

	"github.com/unrealm-ai/kikonow/backend/internal/platform/controller"
	"github.com/unrealm-ai/kikonow/backend/internal/platform/service"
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
	for _, mode := range []string{"qr", "supplement", "rotated", "interrupted", "already_granted", "already_requested"} {
		t.Run(mode, func(t *testing.T) {
			testFeishuAvailability(t, mode)
		})
	}
}

func TestFeishuAvailabilityScheduleMigrationPreservesPendingLease(t *testing.T) {
	const previous = "000187_wecom_permission_health.sql"
	db, workspace, owner, model := legacyModelFixtureThrough(t, previous)
	ctx := t.Context()
	agent, binding, lease := service.NewID(), service.NewID(), service.NewID()
	reviewExec(t, db, `INSERT INTO platform_agents(id,workspace_id,name,model_profile_id,version,config_version,admission_epoch,creator_account_id)
		VALUES($1,$2,'Existing employee',$3,1,1,1,$4)`, agent, workspace, model, owner)
	reviewExec(t, db, `INSERT INTO platform_channel_bindings(id,workspace_id,agent_id,provider,enabled,connection_generation,rules_version,config_revision,app_id,credential_ciphertext,trigger,history,access)
		VALUES($1,$2,$3,'feishu',true,1,1,1,'cli_existing',''::bytea,'{}','{}','{}')`, binding, workspace, agent)
	reviewExec(t, db, `INSERT INTO platform_feishu_permission_checks(binding_id,connection_generation,diagnostics,next_check_at,lease_token,lease_until,availability_status,availability_requested_by)
		VALUES($1,1,'{"ready":true}',now()+interval '5 minutes',$2,now()+interval '90 seconds','applying',$3)`, binding, lease, owner)

	applyTestMigrations(t, ctx, db, previous, "000188_feishu_availability_schedule.sql")
	store := NewChannelStore(db)
	if claim, err := store.ClaimFeishuAvailabilityCheck(ctx); err != nil || claim != nil {
		t.Fatalf("claimed work during the prior version's active lease: %v, %v", claim, err)
	}
	reviewExec(t, db, `UPDATE platform_feishu_permission_checks SET lease_until=now() WHERE binding_id=$1`, binding)
	setup := &service.FeishuSetupService{Channels: &service.ChannelService{Store: store}}
	checkFeishuAvailability(t, setup, true)
	b := service.ChannelBinding{ID: binding, Generation: 1}
	if status, err := store.FeishuAvailabilityStatus(ctx, b); err != nil || status != "uncertain" {
		t.Fatalf("in-flight write recovery: status = %q, error = %v", status, err)
	}
	if d, err := store.FeishuPermissionDiagnostics(ctx, b); err != nil || d == nil || !d.Ready {
		t.Fatalf("diagnostic lost during approval recovery: %v, %v", d, err)
	}
	if claim, err := store.ClaimFeishuPermissionCheck(ctx); err != nil || claim != nil {
		t.Fatalf("approval recovery moved the diagnostic schedule: %v, %v", claim, err)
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
		if scope.Scope != service.FeishuAppAvailabilityScope {
			provider.scopes[scope.Scope] = "granted"
		}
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
	var binding service.ChannelBinding
	var err error
	if mode == "qr" {
		post("/registration", `{"all_contacts":false}`, 202)
		if !slices.ContainsFunc(provider.qrScopes, func(p service.FeishuPermission) bool {
			return p.Scope == service.FeishuAppAvailabilityScope && !p.Required
		}) {
			t.Fatal("new QR did not request availability by default")
		}
		now = now.Add(6 * time.Second)
		setup.AdvanceBackground(ctx, func(err error) { t.Error(err) })
		binding, err = channels.Get(ctx, workshop, actor, employee)
	} else {
		secret := "fixture-secret"
		binding, err = channels.PutProvider(ctx, workshop, actor, employee, "feishu", service.ChannelPut{
			AppID: "cli_supplement", AppSecret: &secret, Enabled: true,
			History: service.ChannelHistory{Limit: 100}, Access: service.ChannelAccess{Mode: "all"},
		})
	}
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
	skipWrite := mode == "already_granted" || mode == "already_requested"
	if mode != "qr" {
		switch mode {
		case "already_granted":
			provider.scopes[service.FeishuAppAvailabilityScope] = "granted"
		case "already_requested":
			provider.scopes[service.FeishuAppAvailabilityScope] = "awaiting"
		}
		delete(provider.scopes, "search:docs:read") // supplement an unrelated scope in every case
		preview := httptest.NewRequest(http.MethodGet, base+"/permission-supplement", nil)
		preview.Header.Set("Cookie", cookie)
		previewOut := httptest.NewRecorder()
		server.ServeHTTP(previewOut, preview)
		if previewOut.Code != 200 || status() != "" || len(provider.prepared) != 0 {
			t.Fatal("read-only preview started a permission request", previewOut.Code)
		}

		out := post("/permission-supplement", "{}", 200)
		var got service.FeishuPermissionSupplement
		if err := json.Unmarshal(out.Body.Bytes(), &got); err != nil {
			t.Fatal(err)
		}
		if got.VerificationURL == "" || !slices.Contains(provider.prepared, "search:docs:read") {
			t.Fatal("missing supplement link or unrelated scope", got)
		}
		if slices.Contains(provider.prepared, service.FeishuAppAvailabilityScope) == skipWrite {
			t.Fatal("supplement didn't match actual missing scopes", got, provider.prepared)
		}
	}
	wantBeforeGrant := "waiting_permission"
	if skipWrite {
		wantBeforeGrant = ""
	}
	if status() != wantBeforeGrant || len(provider.applied) != 0 {
		t.Fatal("unexpected queued availability before any provider write", status(), provider.applied)
	}
	checkFeishuAvailability(t, serviceFor(), !skipWrite)
	if status() != wantBeforeGrant || len(provider.applied) != 0 {
		t.Fatal("attempted write before a qualifying provider authorization")
	}
	checkFeishuAvailability(t, serviceFor(), false)
	provider.scopes[service.FeishuAppAvailabilityScope] = "granted"
	if mode == "supplement" {
		// A diagnostic poll must not apply the approved configuration or
		// interfere with the independent Backend approval schedule.
		if checked, err := setup.CheckNextBinding(ctx); err != nil || !checked || status() != "waiting_permission" || len(provider.applied) != 0 {
			t.Fatal("diagnostic poll advanced an approval", checked, err, status(), provider.applied)
		}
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
	check := func(wantDue bool) {
		t.Helper()
		if _, err := db.ExecContext(ctx, `UPDATE platform_feishu_permission_checks SET availability_next_check_at=now() WHERE binding_id=$1`, binding.ID); err != nil {
			t.Fatal(err)
		}
		checkFeishuAvailability(t, serviceFor(), !skipWrite && wantDue)
	}
	check(mode != "rotated")
	check(false) // a completed or interrupted operation must not replay
	wantStatus, wantWrites := "applied", 1
	switch mode {
	case "rotated", "already_granted", "already_requested":
		wantStatus, wantWrites = "", 0
	case "interrupted":
		wantStatus, wantWrites = "uncertain", 0
	}
	if status() != wantStatus || len(provider.applied) != wantWrites {
		t.Fatal("wrong durable availability outcome", mode, status(), provider.applied)
	}
	if !skipWrite && mode != "rotated" && mode != "interrupted" {
		out := post("/permission-supplement", "{}", 200)
		if status() != "applied" || len(provider.applied) != 1 {
			t.Fatal("supplement requeued an already-granted availability scope", out.Body)
		}
	}
}

func checkFeishuAvailability(t *testing.T, s *service.FeishuSetupService, wantDue bool) {
	t.Helper()
	if found, err := s.CheckNextAvailability(t.Context()); err != nil || found != wantDue {
		t.Fatalf("availability due = %t, want %t, error = %v", found, wantDue, err)
	}
}
