package repository

import (
	"testing"

	"github.com/unrealm-ai/kikoteam/backend/internal/platform/service"
)

func TestMCPNetworkSettingsImportOnceAndLiveUpdates(t *testing.T) {
	db, _, _, _, actor, _, _ := managerFixture(t)
	ctx := t.Context()
	store := &MCPNetworkSettingsStore{DB: db, LegacyValue: "10.1.2.3/16"}
	initial, err := store.Allowed(ctx)
	if err != nil || service.FormatMCPPrivateCIDRs(initial) != "10.1.0.0/16" {
		t.Fatalf("%v %v", initial, err)
	}
	if _, err := store.Admin(ctx, actor); err == nil {
		t.Fatal("non-admin read policy")
	}
	empty := ""
	if _, err := store.Save(ctx, actor, service.MCPNetworkSettingsPatch{Version: 1, PrivateCIDRs: &empty}); err == nil {
		t.Fatal("non-admin saved policy")
	}
	reviewExec(t, db, `UPDATE platform_accounts SET is_platform_admin=true WHERE id=$1`, actor)
	out, err := store.Save(ctx, actor, service.MCPNetworkSettingsPatch{Version: 1, PrivateCIDRs: &empty})
	if err != nil || out.Version != 2 || out.PrivateCIDRs != "" {
		t.Fatalf("%+v %v", out, err)
	}
	if _, err := store.Save(ctx, actor, service.MCPNetworkSettingsPatch{Version: 1, PrivateCIDRs: &empty}); err == nil {
		t.Fatal("stale save")
	}
	if got, err := store.Allowed(ctx); err != nil || len(got) != 0 {
		t.Fatalf("live policy %v %v", got, err)
	}
	replacement := &MCPNetworkSettingsStore{DB: db, LegacyValue: "ignored invalid environment"}
	if got, err := replacement.Allowed(ctx); err != nil || len(got) != 0 {
		t.Fatalf("environment reapplied: %v %v", got, err)
	}
}
