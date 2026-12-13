package service

import "testing"

func TestFeishuRegistrationProfileSnapshotAndRealScopeStates(t *testing.T) {
	profile := FeishuProfile()
	if profile.Version != "conversation-business-v9" || profile.ContactRange != "all" || len(profile.Groups) != 15 {
		t.Fatal(profile)
	}
	seen := map[string]bool{}
	for _, p := range FeishuPermissions() {
		if seen[p.Scope] {
			t.Fatal("duplicate", p.Scope)
		}
		seen[p.Scope] = true
	}
	if len(seen) != 145 {
		t.Fatalf("expected 145 distinct application scopes, got %d", len(seen))
	}
	for _, scope := range []string{FeishuContactRangeScope, FeishuAppAvailabilityScope, FeishuReceiptReactionScope, "approval:task", "minutes:minutes.transcript:export", "contact:user.employee_id:readonly"} {
		if !seen[scope] {
			t.Fatal(scope)
		}
	}
	legacy := profilePermissions(nil)
	for _, p := range legacy {
		if p.Scope == FeishuContactRangeScope {
			t.Fatal("old registration gained contact range consent")
		}
	}
	d := FeishuDiagnostics{CredentialStatus: "pass", BotStatus: "pass", DirectoryStatus: "pass", ScopeStatus: "pass", Permissions: FeishuPermissions()}
	for i := range d.Permissions {
		if d.Permissions[i].Required {
			d.Permissions[i].Status = "granted"
		}
	}
	d = registrationDiagnostics(profile, d)
	if !d.Ready {
		t.Fatal("optional scopes blocked core setup")
	}
	groups := permissionGroups(profile, &d)
	if groups[0].Status != "granted" || groups[1].Status != "unknown" || groups[2].ID != "receipt-reaction" || groups[2].Required || groups[2].Status != "unknown" {
		t.Fatal(groups)
	}
	d.Permissions[0].Status = "missing"
	if registrationDiagnostics(profile, d).Ready {
		t.Fatal("required scope silently accepted")
	}
}

func TestFeishuAppRegistrationRequestsAllChannelPluginScopes(t *testing.T) {
	current := map[string]FeishuPermission{}
	for _, p := range FeishuPermissions() {
		current[p.Scope] = p
	}
	for _, scope := range []string{
		"space:document:retrieve", "drive:drive.metadata:readonly", "search:docs:read", "drive:file:upload", "drive:file:download", "space:folder:create",
		"docs:document.media:upload", "docs:document.media:download", "docs:document:import", "docs:document:export", "vc:room:readonly",
		"im:chat:create", "im:chat:update", "im:chat.members:write_only", "im:chat.announcement:write_only",
		"docs:document:copy", "space:document:move", "space:document:shortcut", "space:document:delete", "wiki:node:copy",
		"docs:permission.member:retrieve", "docs:permission.member:auth",
		"base:form:read", "base:form:create", "base:form:update", "base:form:delete",
		"base:dashboard:read", "base:dashboard:create", "base:dashboard:update", "base:dashboard:delete",
		"base:workflow:read", "base:workflow:create", "base:workflow:update",
		"calendar:calendar:create", "calendar:calendar:update", "calendar:calendar:subscribe", "calendar:calendar.acl:read",
		"task:attachment:write", "task:section:write", "task:custom_field:write",
		"vc:reserve", "vc:reserve:readonly", "vc:meeting:readonly", "minutes:minutes.media:export", "minutes:permission:apply",
		"docx:document:readonly", "docx:document:create", "docx:document:write_only", "im:chat:read",
		"sheets:spreadsheet", "base:table:read", "base:record:retrieve", "base:app:create", "base:record:create", "base:record:update",
		"wiki:wiki:readonly", "wiki:node:create", "wiki:node:update",
		"minutes:minutes.basic:read", "minutes:minutes.transcript:export", "vc:meeting.meetingevent:read",
		"task:task:read", "task:task:writeonly", "approval:approval:readonly",
		"calendar:calendar:read", "calendar:calendar.event:read", "calendar:calendar.event:create", "calendar:calendar.event:update",
	} {
		p, ok := current[scope]
		if !ok || p.Required {
			t.Errorf("requested plugin scope must be present and must not block basic chat: %q", scope)
		}
	}
	// Older registrations replay the original profile rather than a new
	// request that would expand a previously consented application's scopes.
	old := &FeishuPermissionProfile{Version: "conversation-business-v5", Groups: []FeishuPermissionGroup{
		{ID: "tasks", Identity: "tenant", Scopes: []string{"task:task:write"}},
	}}
	for _, scope := range []string{"drive:drive", "bitable:app", "vc:room", "im:message.send_as_user", "vc:record", "minutes:minutes.upload:write"} {
		if _, ok := current[scope]; ok {
			t.Errorf("unrelated broad or user-identity scope in the default application profile: %q", scope)
		}
	}
	if requestsAppAvailability(old) {
		t.Fatal("already-issued QR gained the new scope")
	}
	if got := profilePermissions(old); len(got) != 1 || got[0].Scope != "task:task:write" {
		t.Fatalf("old profile changed: %+v", got)
	}
}
