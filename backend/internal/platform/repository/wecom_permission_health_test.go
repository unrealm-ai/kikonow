package repository

import (
	"encoding/json"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/unrealm-ai/kikonow/backend/internal/platform/controller"
	"github.com/unrealm-ai/kikonow/backend/internal/platform/service"
)

func TestWecomPermissionHealthRealPG(t *testing.T) {
	db, contacts, b, actor := wecomContactFixture(t)
	ctx := t.Context()
	store := &WecomPermissionHealthStore{DB: db}
	actor2, token := setupAdminSessionWithoutCreatorRights(t, db, b.WorkspaceID)
	api := (&controller.Server{Channels: contacts.Channels, Auth: &service.AuthService{Store: &AuthStore{DB: db}}, WecomPermissionHealth: &service.WecomPermissionHealth{Channels: contacts.Channels, Store: store}}).Handler()
	path := "/api/v1/workspaces/" + b.WorkspaceID + "/agents/" + b.AgentID + "/channels/wecom/permission-health"
	read := func(method string, auth bool) *httptest.ResponseRecorder {
		t.Helper()
		req := httptest.NewRequest(method, path, strings.NewReader("{}"))
		if auth {
			req.Header.Set("Cookie", "kiko_session="+token)
			req.Header.Set("X-CSRF-Protection", "1")
		}
		w := httptest.NewRecorder()
		api.ServeHTTP(w, req)
		return w
	}
	if w := read("GET", false); w.Code != 401 {
		t.Fatal(w.Code)
	}
	view, e := store.Read(ctx, b, actor, false)
	if e != nil || !view.Checking || view.Results["groups"].Status != "not_checked" {
		t.Fatal(view, e)
	}
	claim := func(want int) []service.WecomPermissionHealthJob {
		t.Helper()
		j, e := store.Claim(ctx)
		if e != nil || len(j) != want {
			t.Fatal(j, e)
		}
		return j
	}
	j := claim(1)[0]
	claim(0)
	results := service.WecomPermissionResults()
	results["groups"] = service.WecomPermissionResult{Status: "expired", ProviderCode: 850003}
	results["contacts"] = service.WecomPermissionResult{Status: "available"}
	complete := func(j service.WecomPermissionHealthJob, res map[string]service.WecomPermissionResult) error {
		return store.Complete(ctx, service.WecomPermissionHealthCompletion{WecomPermissionHealthJob: j, Results: res})
	}
	if e := complete(j, results); e != nil {
		t.Fatal(e)
	}
	if e := complete(j, results); e == nil {
		t.Fatal("reused lease")
	}
	w := read("GET", true)
	var state service.WecomPermissionHealthView
	if w.Code != 200 || json.Unmarshal(w.Body.Bytes(), &state) != nil || state.Results["groups"].Status != "expired" || state.Results["groups"].CheckedAt == nil {
		t.Fatal(w.Code, w.Body.String())
	}
	if strings.Contains(w.Body.String(), "synthetic-bot-secret") {
		t.Fatal("credential leaked")
	}
	reviewExec(t, db, `UPDATE platform_members SET role='member' WHERE workspace_id=$1 AND user_id=$2`, b.WorkspaceID, actor2)
	if w := read("GET", true); w.Code != 403 {
		t.Fatal(w.Code)
	}
	if _, e := store.Read(ctx, b, actor, true); e != nil {
		t.Fatal(e)
	}
	j = claim(1)[0]
	if e := store.Observe(ctx, service.WecomPermissionObservation{BindingID: b.ID, Generation: b.Generation, Revision: b.Revision, Capability: "messages", ProviderCode: 850003}); e != nil {
		t.Fatal(e)
	}
	if e := complete(j, results); e == nil {
		t.Fatal("old probe overwrote observation")
	}
	j = claim(1)[0]
	for k := range results {
		results[k] = service.WecomPermissionResult{Status: "available"}
	}
	results["messages"] = service.WecomPermissionResult{Status: "not_checked"}
	if e := complete(j, results); e != nil {
		t.Fatal(e)
	}
	state, e = store.Read(ctx, b, actor, false)
	if e != nil || state.Results["messages"].Status != "expired" || state.Results["groups"].Status != "available" {
		t.Fatal(state, e)
	}
	claim(0)
	if _, e := store.Read(ctx, b, actor, true); e != nil {
		t.Fatal(e)
	}
	j = claim(1)[0]
	results["messages"] = service.WecomPermissionResult{Status: "unavailable"}
	if e := complete(j, results); e != nil {
		t.Fatal(e)
	}
	state, e = store.Read(ctx, b, actor, false)
	if e != nil || state.Results["messages"].Status != "expired" || state.Results["messages"].LastCheckFailedAt == nil {
		t.Fatal(state, e)
	}
	if _, e := store.Read(ctx, b, actor, true); e != nil {
		t.Fatal(e)
	}
	j = claim(1)[0]
	reviewExec(t, db, `UPDATE platform_channel_bindings SET config_revision=config_revision+1 WHERE id=$1`, b.ID)
	if e := complete(j, results); e == nil {
		t.Fatal("stale revision accepted")
	}
	b.Revision++
	state, e = store.Read(ctx, b, actor, false)
	if e != nil || state.Results["messages"].Status != "not_checked" {
		t.Fatal(state, e)
	}
	claim(1)
}

func TestWecomPermissionHealthHistoryScope(t *testing.T) {
	db, m, managerStore, _, _, _, binding := channelManagerFixture(t)
	ctx := t.Context()
	reviewExec(t, db, `UPDATE platform_channel_bindings SET provider='wecom',app_id='bot-test',external_tenant_id='bot-test',identity_verified_generation=connection_generation WHERE id=$1`, binding)
	receive := func(event, group string) {
		t.Helper()
		v := inboundFixture(binding, event, "member")
		v.ExternalTenantID, v.ExternalChatID, v.ChatType = "bot-test", group, "group"
		v.ProviderDirected, v.BotMentioned = true, true
		v.BotID, v.SenderIDType = "bot-test", "user_id"
		if _, e := managerStore.ReceiveChannel(ctx, v); e != nil {
			t.Fatal(e)
		}
	}
	receive("approved", "group-approved")
	if e := managerStore.ProcessChannelInbox(ctx, m); e != nil {
		t.Fatal(e)
	}
	reviewExec(t, db, `UPDATE platform_channel_bindings SET history='{"enabled":true,"limit":20}',access=jsonb_set(access,'{deny_chat_ids}','["group-denied"]') WHERE id=$1`, binding)
	receive("denied", "group-denied")
	// Even if observed, a denied group may not be probed.
	store := &WecomPermissionHealthStore{DB: db}
	jobs, e := store.Claim(ctx)
	if e != nil || len(jobs) != 1 {
		t.Fatal(jobs, e)
	}
	j := jobs[0]
	if j.ChatID != "group-approved" {
		t.Fatalf("want permitted group, got %q", j.ChatID)
	}
	if e = store.AuthorizeHistory(ctx, j); e != nil {
		t.Fatal(e)
	}
	wrong := j
	wrong.ChatID = "group-denied"
	if e = store.AuthorizeHistory(ctx, wrong); e == nil {
		t.Fatal("denied group authorized")
	}
	reviewExec(t, db, `UPDATE platform_channel_bindings SET access=jsonb_set(access,'{deny_chat_ids}','["group-approved"]') WHERE id=$1`, binding)
	if e = store.AuthorizeHistory(ctx, j); e == nil {
		t.Fatal("revoked group authorized")
	}
}
