package repository

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"slices"
	"strings"
	"testing"
	"time"

	managercontroller "github.com/unrealm-ai/kikonow/backend/internal/manager/controller"
	managerrepo "github.com/unrealm-ai/kikonow/backend/internal/manager/repository"
	manager "github.com/unrealm-ai/kikonow/backend/internal/manager/service"
	"github.com/unrealm-ai/kikonow/backend/internal/platform/controller"
	"github.com/unrealm-ai/kikonow/backend/internal/platform/integration/skillasset"
	"github.com/unrealm-ai/kikonow/backend/internal/platform/service"
)

type projectTestProbe struct {
	tools []service.MCPTool
}

func (p *projectTestProbe) Probe(ctx context.Context, _ service.Plugin, _ string) ([]service.MCPTool, error) {
	return p.tools, ctx.Err()
}

func (p *projectTestProbe) CallTool(ctx context.Context, _ service.RuntimePlugin, name string, _ json.RawMessage) (json.RawMessage, error) {
	return json.RawMessage(`{"content":[{"type":"text","text":"ok:` + name + `"}]}`), ctx.Err()
}

func makeProjectTestTool(name string, readOnly bool) service.MCPTool {
	schema := json.RawMessage(`{"type":"object","properties":{}}`)
	h := sha256.Sum256(schema)
	return service.MCPTool{
		Name:         name,
		Description:  "tool " + name,
		InputSchema:  schema,
		SchemaDigest: hex.EncodeToString(h[:]),
		ReadOnly:     readOnly,
	}
}

func TestProjectsCRUDRBACAndManyToMany(t *testing.T) {
	db, models, ws, owner := modelFixture(t)
	ctx := t.Context()
	model := saveTestModel(t, models, ws, owner)

	projectStore := NewProjectStore(db)
	projects := &service.ProjectService{Store: projectStore, Runtime: projectStore}
	agents := &service.AgentService{Store: NewAgentStore(db)}
	plugins := &service.PluginService{Store: NewPluginStore(db), Secret: []byte(strings.Repeat("p", 40)), Probe: &projectTestProbe{tools: []service.MCPTool{makeProjectTestTool("read_item", true)}}}
	assistants := &HostedAssistantStore{DB: db}

	// Ensure workspace Super Agent exists.
	sa, err := assistants.EnsureWorkspaceAssistant(ctx, ws, owner)
	if err != nil || !sa.Created || sa.AgentID == "" {
		t.Fatalf("EnsureWorkspaceAssistant failed: %+v, err=%v", sa, err)
	}
	sa2, err := assistants.EnsureWorkspaceAssistant(ctx, ws, owner)
	if err != nil || sa2.Created || sa2.AgentID != sa.AgentID {
		t.Fatalf("EnsureWorkspaceAssistant not idempotent: %+v, err=%v", sa2, err)
	}

	empA, err := agents.Create(ctx, ws, owner, service.AgentCreate{Name: "Employee A", Role: "Billing", ModelProfileID: model.ID})
	if err != nil {
		t.Fatal(err)
	}
	memberAllowed := service.NewID()
	memberDenied := service.NewID()
	insertWorkspaceAccount(t, db, memberAllowed, "proj-allow@example.test")
	insertWorkspaceAccount(t, db, memberDenied, "proj-deny@example.test")
	if _, err = db.ExecContext(ctx, `INSERT INTO platform_members(workspace_id,user_id,role,status) VALUES($1,$2,'member','active'),($1,$3,'member','active')`, ws, memberAllowed, memberDenied); err != nil {
		t.Fatal(err)
	}

	plug, err := plugins.Create(ctx, ws, owner, service.PluginCreate{Name: "ERP", Endpoint: "https://erp.example.test/mcp", AuthType: "bearer"})
	if err != nil {
		t.Fatal(err)
	}
	secret := "erp-shared-secret"
	acc, err := plugins.PutAccount(ctx, ws, owner, "", plug.ID, service.PluginAccountPut{Name: "ERP Shared", PluginVersionID: plug.VersionID, Secret: &secret})
	if err != nil {
		t.Fatal(err)
	}

	// Non-admin cannot create a Project.
	if _, err = projects.Create(ctx, ws, memberAllowed, service.ProjectCreate{Name: "Forbidden"}); err == nil {
		t.Fatal("expected non-admin create to fail")
	} else {
		var se *service.Error
		if !errors.As(err, &se) || se.Status != 403 {
			t.Fatalf("expected 403, got %v", err)
		}
	}

	// Super Agent cannot be added as a Project execution AI Employee.
	if _, err = projects.Create(ctx, ws, owner, service.ProjectCreate{Name: "Bad", AgentIDs: []string{sa.AgentID}}); err == nil {
		t.Fatal("expected super agent assignment to fail")
	} else {
		var se *service.Error
		if !errors.As(err, &se) || se.Code != "project_super_agent_cannot_be_employee" || se.Status != 422 {
			t.Fatalf("expected 422 project_super_agent_cannot_be_employee, got %v", err)
		}
	}

	// Scenario #1 & #2: Create Project A with allowlist member_access, Emp A, and ERP plugin.
	permsA := service.DefaultProjectPermissions()
	permsA.MemberAccess.Mode = "allowlist"
	permsA.MemberAccess.AllowUserIDs = []string{memberAllowed}
	projA, err := projects.Create(ctx, ws, owner, service.ProjectCreate{
		Name:        "Project Alpha",
		Description: "Billing ops",
		Permissions: &permsA,
		AgentIDs:    []string{empA.ID},
		Plugins: []service.ProjectPluginInput{{
			PluginID:        plug.ID,
			AuthorizationID: acc.AuthorizationID,
			Enabled:         true,
		}},
	})
	if err != nil {
		t.Fatal(err)
	}
	if projA.Version != 1 || len(projA.Agents) != 1 || len(projA.Plugins) != 1 || projA.Plugins[0].EffectiveStatus != "ready" {
		t.Fatalf("unexpected projA: %+v", projA)
	}

	// Create Project B reusing the same Employee A (many-to-many).
	projB, err := projects.Create(ctx, ws, owner, service.ProjectCreate{
		Name:     "Project Beta",
		AgentIDs: []string{empA.ID},
	})
	if err != nil {
		t.Fatal(err)
	}

	// Verify Agent.Projects and Plugin.AssignedProjectCount additive read fields.
	gotEmp, err := agents.Get(ctx, ws, owner, empA.ID)
	if err != nil {
		t.Fatal(err)
	}
	if len(gotEmp.Projects) != 2 {
		t.Fatalf("expected employee in 2 projects, got %+v", gotEmp.Projects)
	}
	gotPlug, err := plugins.Get(ctx, ws, owner, plug.ID)
	if err != nil {
		t.Fatal(err)
	}
	if gotPlug.AssignedProjectCount != 1 {
		t.Fatalf("expected assigned_project_count=1, got %d", gotPlug.AssignedProjectCount)
	}

	// Member RBAC visibility: memberAllowed sees projA & projB; memberDenied sees only projB.
	listAllow, err := projects.List(ctx, ws, memberAllowed, service.ProjectListFilter{Status: "active"}, 1, 50)
	if err != nil || len(listAllow.Items) != 2 {
		t.Fatalf("memberAllowed list got %d items, err=%v", len(listAllow.Items), err)
	}
	listDeny, err := projects.List(ctx, ws, memberDenied, service.ProjectListFilter{Status: "active"}, 1, 50)
	if err != nil || len(listDeny.Items) != 1 || listDeny.Items[0].ID != projB.ID {
		t.Fatalf("memberDenied list got %+v, err=%v", listDeny.Items, err)
	}
	if _, err = projects.Get(ctx, ws, memberDenied, projA.ID); err == nil {
		t.Fatal("expected memberDenied get projA to be hidden")
	}

	// CAS version update + conflict check.
	newName := "Project Alpha v2"
	updatedA, err := projects.Update(ctx, ws, owner, projA.ID, service.ProjectPatch{Version: 1, Name: &newName})
	if err != nil || updatedA.Version != 2 || updatedA.Name != newName {
		t.Fatalf("update failed: %+v, err=%v", updatedA, err)
	}
	if _, err = projects.Update(ctx, ws, owner, projA.ID, service.ProjectPatch{Version: 1, Name: &newName}); err == nil {
		t.Fatal("expected stale version 409 conflict")
	} else {
		var se *service.Error
		if !errors.As(err, &se) || se.Code != "project_version_conflict" || se.Status != 409 {
			t.Fatalf("expected 409 project_version_conflict, got %v", err)
		}
	}

	// Removing Employee A from Project A does not affect Project B.
	if _, err = projects.ReplaceAgents(ctx, ws, owner, projA.ID, service.ProjectAgentsReplace{Version: updatedA.Version, Agents: []service.ProjectAgentInput{}}); err != nil {
		t.Fatal(err)
	}
	gotEmp, err = agents.Get(ctx, ws, owner, empA.ID)
	if err != nil || len(gotEmp.Projects) != 1 || gotEmp.Projects[0].ID != projB.ID {
		t.Fatalf("expected employee still in projB only, got %+v err=%v", gotEmp.Projects, err)
	}
}

func TestProjectCapabilityIntersectionIsolationAndLiveRevocation(t *testing.T) {
	db, models, ws, owner := modelFixture(t)
	ctx := t.Context()
	model := saveTestModel(t, models, ws, owner)

	assets, err := skillasset.NewStore(ctx, skillasset.Config{LocalRoot: t.TempDir()})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		if closeErr := assets.Close(); closeErr != nil {
			t.Error(closeErr)
		}
	})

	projectStore := NewProjectStore(db)
	projects := &service.ProjectService{Store: projectStore, Runtime: projectStore}
	agents := &service.AgentService{Store: NewAgentStore(db)}
	skills := &service.SkillService{Store: NewSkillStore(db), Assets: assets}
	packages := &service.PackageService{Store: NewPackageStore(db)}

	readTool := makeProjectTestTool("get_invoice", true)
	writeTool := makeProjectTestTool("void_invoice", false)
	unannotatedTool := makeProjectTestTool("raw_exec", false)
	probe := &projectTestProbe{tools: []service.MCPTool{readTool, writeTool, unannotatedTool}}
	plugins := &service.PluginService{Store: NewPluginStore(db), Secret: []byte(strings.Repeat("k", 40)), Probe: probe}

	emp, err := agents.Create(ctx, ws, owner, service.AgentCreate{Name: "Auditor", ModelProfileID: model.ID})
	if err != nil {
		t.Fatal(err)
	}
	// Publish a Skill and attach BOTH the skill and a personal plugin to employee's package.
	imp, err := skills.Import(ctx, ws, owner, service.SkillImportRequest{Source: "manual", Name: "audit-skill", Description: "Audit", Body: "checklist"})
	if err != nil {
		t.Fatal(err)
	}
	sk, err := skills.Publish(ctx, ws, owner, "", service.SkillPublish{ImportID: imp.ID, Name: "Audit Skill"})
	if err != nil {
		t.Fatal(err)
	}
	personalPlug, err := plugins.Create(ctx, ws, owner, service.PluginCreate{Name: "PersonalCRM", Endpoint: "https://personal.example.test/mcp", AuthType: "bearer"})
	if err != nil {
		t.Fatal(err)
	}
	personalSec := "personal-sec"
	if _, err = plugins.PutAccount(ctx, ws, owner, emp.ID, personalPlug.ID, service.PluginAccountPut{Name: "Personal", PluginVersionID: personalPlug.VersionID, Secret: &personalSec}); err != nil {
		t.Fatal(err)
	}
	if _, err = packages.Create(ctx, ws, owner, emp.ID, service.PackageCreate{
		Name:    "EmpPkg",
		Skills:  []service.PackageSkill{{SkillID: sk.ID, VersionID: sk.CurrentVersion.ID}},
		Plugins: []service.PackagePlugin{{PluginID: personalPlug.ID, VersionID: personalPlug.VersionID}},
	}); err != nil {
		t.Fatal(err)
	}

	// Create Project plugin with workspace-shared authorization.
	projPlug, err := plugins.Create(ctx, ws, owner, service.PluginCreate{Name: "BillingMCP", Endpoint: "https://billing.example.test/mcp", AuthType: "bearer"})
	if err != nil {
		t.Fatal(err)
	}
	projSec := "billing-sec"
	projAcc, err := plugins.PutAccount(ctx, ws, owner, "", projPlug.ID, service.PluginAccountPut{Name: "Billing Shared", PluginVersionID: projPlug.VersionID, Secret: &projSec})
	if err != nil {
		t.Fatal(err)
	}

	// Verify CLI plugin is rejected with 422 project_plugin_invalid.
	cliPlugID := service.NewID()
	cliVerID := service.NewID()
	cliTx, err := db.BeginTx(ctx, nil)
	if err != nil {
		t.Fatal(err)
	}
	if _, err = cliTx.ExecContext(ctx, `SET CONSTRAINTS ALL DEFERRED`); err != nil {
		t.Fatal(err)
	}
	if _, err = cliTx.ExecContext(ctx, `INSERT INTO platform_plugins(id,workspace_id,name,description,enabled,version,current_version_id) VALUES($1,NULL,'MockCLI','cli',true,1,$2)`, cliPlugID, cliVerID); err != nil {
		t.Fatal(err)
	}
	if _, err = cliTx.ExecContext(ctx, `INSERT INTO platform_plugin_versions(id,workspace_id,plugin_id,version,name,description,endpoint,auth_type,execution_kind,distribution) VALUES($1,NULL,$2,1,'MockCLI','cli','cli://mock-cli','none','cli','manual')`, cliVerID, cliPlugID); err != nil {
		t.Fatal(err)
	}
	if err = cliTx.Commit(); err != nil {
		t.Fatal(err)
	}
	if _, err = projects.Create(ctx, ws, owner, service.ProjectCreate{
		Name:    "CLI Reject",
		Plugins: []service.ProjectPluginInput{{PluginID: cliPlugID, Enabled: true}},
	}); err == nil {
		t.Fatal("expected CLI plugin on project to be rejected")
	} else {
		var se *service.Error
		if !errors.As(err, &se) || se.Code != "project_plugin_invalid" || se.Status != 422 {
			t.Fatalf("expected 422 project_plugin_invalid, got %v", err)
		}
	}

	// Create Project with read_only tool policy & authorization whitelist.
	perms := service.DefaultProjectPermissions()
	perms.ToolPolicy.Mode = "read_only"
	perms.EnforceAuthorizationWhitelist = true
	perms.AllowedAuthorizationIDs = []string{projAcc.AuthorizationID}
	proj, err := projects.Create(ctx, ws, owner, service.ProjectCreate{
		Name:        "Audit Project",
		Permissions: &perms,
		AgentIDs:    []string{emp.ID},
		Plugins: []service.ProjectPluginInput{{
			PluginID:        projPlug.ID,
			AuthorizationID: projAcc.AuthorizationID,
			Enabled:         true,
		}},
	})
	if err != nil {
		t.Fatal(err)
	}
	if len(proj.Plugins) != 1 || proj.Plugins[0].EffectiveStatus != "ready" || !slices.Equal(proj.Plugins[0].EffectiveTools, []string{"get_invoice"}) {
		t.Fatalf("expected only read-only get_invoice, got %+v", proj.Plugins)
	}

	// Snapshot capabilities under ProjectExecution (and verify employee personal plugin + DefaultPlugins are excluded, while skills are preserved!).
	tx, err := db.BeginTx(ctx, nil)
	if err != nil {
		t.Fatal(err)
	}
	projCtx := service.WithProjectExecution(ctx, service.ProjectExecution{ProjectID: proj.ID})
	snap, err := SnapshotCapabilities(projCtx, tx, ws, owner, emp.ID)
	if err != nil {
		if rbErr := tx.Rollback(); rbErr != nil {
			t.Error(rbErr)
		}
		t.Fatal(err)
	}
	if err = tx.Commit(); err != nil {
		t.Fatal(err)
	}
	if len(snap.DefaultPlugins) != 0 {
		t.Fatalf("expected DefaultPlugins omitted in project snapshot, got %+v", snap.DefaultPlugins)
	}
	if snap.ProjectScope == nil || len(snap.ProjectScope.Plugins) != 1 || snap.ProjectScope.Plugins[0].PluginID != projPlug.ID {
		t.Fatalf("unexpected ProjectScope: %+v", snap.ProjectScope)
	}

	runtimeSvc := &service.RuntimeService{Packages: packages, Skills: skills, Plugins: plugins, Projects: projects}
	convID := service.NewID()
	sessionID := service.NewID()
	if _, err = db.ExecContext(ctx, `INSERT INTO manager_conversations(id,workspace_id,agent_id,created_by) VALUES($1,$2,$3,$4)`, convID, ws, emp.ID, owner); err != nil {
		t.Fatal(err)
	}
	if _, err = db.ExecContext(ctx, `INSERT INTO manager_sessions(id,workspace_id,agent_id,conversation_id,created_by,mode,configuration) VALUES($1,$2,$3,$4,$5,'chat','{}')`, sessionID, ws, emp.ID, convID, owner); err != nil {
		t.Fatal(err)
	}
	res, err := runtimeSvc.ResolveCatalog(projCtx, ws, owner, emp.ID, &snap, sessionID)
	if err != nil {
		t.Fatal(err)
	}
	if len(res.Skills) != 1 || res.Skills[0].SkillID != sk.ID {
		t.Fatalf("expected employee skill preserved, got %+v", res.Skills)
	}
	if len(res.Plugins) != 1 || res.Plugins[0].PluginID != projPlug.ID {
		t.Fatalf("expected only BillingMCP (no personal plugin leak), got %+v problems=%v", res.Plugins, res.Problems)
	}
	if len(res.Plugins[0].Tools) != 1 || res.Plugins[0].Tools[0].Name != "get_invoice" {
		t.Fatalf("expected only get_invoice under read_only, got %+v", res.Plugins[0].Tools)
	}

	// Test ForPlugin + ResolveInvocation (as used by pluginRelay).
	inv, err := runtimeSvc.ResolveInvocation(projCtx, ws, owner, emp.ID, snap.ForPlugin(projPlug.ID), sessionID)
	if err != nil || len(inv.Plugins) != 1 || len(inv.Plugins[0].Tools) != 1 || inv.Plugins[0].Headers["Authorization"] != "Bearer "+projSec {
		t.Fatalf("ResolveInvocation failed: %+v err=%v", inv, err)
	}

	// Live Revocation #1: tightening tool_policy to deny get_invoice immediately blocks on existing snapshot.
	tight := proj.Permissions
	tight.ToolPolicy.DeniedTools = []string{"get_invoice"}
	proj, err = projects.Update(ctx, ws, owner, proj.ID, service.ProjectPatch{Version: proj.Version, Permissions: &tight})
	if err != nil {
		t.Fatal(err)
	}
	invDenied, err := runtimeSvc.ResolveInvocation(projCtx, ws, owner, emp.ID, snap.ForPlugin(projPlug.ID), sessionID)
	if err != nil {
		t.Fatal(err)
	}
	if len(invDenied.Plugins) != 0 {
		t.Fatalf("expected live deny to block get_invoice immediately, got %+v", invDenied.Plugins)
	}

	// Restore tool policy and test authorization whitelist revocation.
	tight.ToolPolicy.DeniedTools = []string{}
	tight.AllowedAuthorizationIDs = []string{}
	proj, err = projects.Update(ctx, ws, owner, proj.ID, service.ProjectPatch{Version: proj.Version, Permissions: &tight})
	if err != nil {
		t.Fatal(err)
	}
	invWL, err := runtimeSvc.ResolveInvocation(projCtx, ws, owner, emp.ID, snap.ForPlugin(projPlug.ID), sessionID)
	if err != nil || len(invWL.Plugins) != 0 {
		t.Fatalf("expected authorization whitelist revocation to block, got %+v err=%v", invWL.Plugins, err)
	}

	// Restore whitelist, then test live revocation when switching explicit auth-A -> workspace default auth-B
	// while auth-A remains enabled in the workspace.
	tight.AllowedAuthorizationIDs = []string{projAcc.AuthorizationID}
	proj, err = projects.Update(ctx, ws, owner, proj.ID, service.ProjectPatch{Version: proj.Version, Permissions: &tight})
	if err != nil {
		t.Fatal(err)
	}
	explicitSec := "billing-explicit-sec"
	explicitAcc, err := plugins.PutAccount(ctx, ws, owner, "", projPlug.ID, service.PluginAccountPut{
		CreateAuthorization: true,
		Name:                "Billing Explicit Auth-A",
		PluginVersionID:     projPlug.VersionID,
		Secret:              &explicitSec,
	})
	if err != nil {
		t.Fatal(err)
	}
	tight.AllowedAuthorizationIDs = []string{projAcc.AuthorizationID, explicitAcc.AuthorizationID}
	proj, err = projects.Update(ctx, ws, owner, proj.ID, service.ProjectPatch{Version: proj.Version, Permissions: &tight})
	if err != nil {
		t.Fatal(err)
	}
	proj, err = projects.ReplacePlugins(ctx, ws, owner, proj.ID, service.ProjectPluginsReplace{
		Version: proj.Version,
		Plugins: []service.ProjectPluginInput{{
			PluginID:        projPlug.ID,
			VersionID:       projPlug.VersionID,
			AuthorizationID: explicitAcc.AuthorizationID,
			Enabled:         true,
		}},
	})
	if err != nil {
		t.Fatal(err)
	}
	txExplicit, err := db.BeginTx(ctx, nil)
	if err != nil {
		t.Fatal(err)
	}
	snapExplicit, err := SnapshotCapabilities(projCtx, txExplicit, ws, owner, emp.ID)
	if err != nil {
		if rbErr := txExplicit.Rollback(); rbErr != nil {
			t.Error(rbErr)
		}
		t.Fatal(err)
	}
	if err = txExplicit.Commit(); err != nil {
		t.Fatal(err)
	}
	invExplicit, err := runtimeSvc.ResolveInvocation(projCtx, ws, owner, emp.ID, snapExplicit.ForPlugin(projPlug.ID), sessionID)
	if err != nil || len(invExplicit.Plugins) != 1 || invExplicit.Plugins[0].Headers["Authorization"] != "Bearer "+explicitSec {
		t.Fatalf("expected explicit auth-A invocation to succeed, got %+v err=%v", invExplicit.Plugins, err)
	}
	// Switch Project plugin from explicit auth-A to workspace default (auth-B = projAcc) while auth-A stays enabled.
	proj, err = projects.ReplacePlugins(ctx, ws, owner, proj.ID, service.ProjectPluginsReplace{
		Version: proj.Version,
		Plugins: []service.ProjectPluginInput{{
			PluginID:  projPlug.ID,
			VersionID: projPlug.VersionID,
			Enabled:   true,
		}},
	})
	if err != nil {
		t.Fatal(err)
	}
	invSwitched, err := runtimeSvc.ResolveInvocation(projCtx, ws, owner, emp.ID, snapExplicit.ForPlugin(projPlug.ID), sessionID)
	if err != nil || len(invSwitched.Plugins) != 0 {
		t.Fatalf("expected switching explicit auth-A to workspace default auth-B to revoke active snapshot immediately, got %+v err=%v", invSwitched.Plugins, err)
	}

	// Archive Project → immediate live revocation with project_access_revoked.
	archived := "archived"
	if _, err = projects.Update(ctx, ws, owner, proj.ID, service.ProjectPatch{Version: proj.Version, Status: &archived}); err != nil {
		t.Fatal(err)
	}
	invArch, err := runtimeSvc.ResolveCatalog(ctx, ws, owner, emp.ID, &snap, sessionID)
	if err != nil {
		t.Fatal(err)
	}
	if len(invArch.Plugins) != 0 || !slices.Contains(invArch.Problems, "project_access_revoked") {
		t.Fatalf("expected archived project to revoke immediately, got plugins=%+v problems=%v", invArch.Plugins, invArch.Problems)
	}
}

func TestSuperAgentDelegationAntiBypassReportBackAndChannels(t *testing.T) {
	db, m, _, ws, owner, _, _ := managerFixture(t)
	store := m.Store.(*managerrepo.Store)
	store.SnapshotCapabilities = SnapshotCapabilities
	ctx := t.Context()

	var modelID string
	if err := db.QueryRowContext(ctx, `SELECT id FROM platform_model_profiles WHERE workspace_id=$1 LIMIT 1`, ws).Scan(&modelID); err != nil {
		t.Fatal(err)
	}
	assistants := &HostedAssistantStore{DB: db}
	sa, err := assistants.EnsureWorkspaceAssistant(ctx, ws, owner)
	if err != nil {
		t.Fatal(err)
	}
	// Ensure Super Agent has the workspace model bound.
	if _, err = db.ExecContext(ctx, `UPDATE platform_agents SET model_profile_id=$2,follows_default_model=false WHERE id=$1`, sa.AgentID, modelID); err != nil {
		t.Fatal(err)
	}

	agents := &service.AgentService{Store: NewAgentStore(db)}
	projEmp, err := agents.Create(ctx, ws, owner, service.AgentCreate{Name: "Project Worker", Role: "Executes project tasks", ModelProfileID: modelID})
	if err != nil {
		t.Fatal(err)
	}
	outsiderEmp, err := agents.Create(ctx, ws, owner, service.AgentCreate{Name: "Outsider Worker", Role: "Other", ModelProfileID: modelID})
	if err != nil {
		t.Fatal(err)
	}

	projectStore := NewProjectStore(db)
	projects := &service.ProjectService{Store: projectStore, Runtime: projectStore}
	perms := service.DefaultProjectPermissions()
	perms.ExecutionPolicy.RequireHumanConfirmationForWrites = true
	proj, err := projects.Create(ctx, ws, owner, service.ProjectCreate{
		Name:        "Ops Hub",
		Description: "Operations automation",
		Permissions: &perms,
		AgentIDs:    []string{projEmp.ID},
	})
	if err != nil {
		t.Fatal(err)
	}

	// Open Super Agent chat session.
	conv, err := m.ResolveWebConversation(ctx, ws, owner, sa.AgentID)
	if err != nil {
		t.Fatal(err)
	}
	chat, _, err := m.CreateSession(ctx, ws, owner, "sa-chat-1", manager.CreateSession{
		ConversationID: conv.ID,
		Mode:           "chat",
		Input: &struct {
			Text string `json:"text"`
		}{Text: "Check ops status"},
	})
	if err != nil {
		t.Fatal(err)
	}
	source, turnID := startHistoryTestTask(t, store, ws, chat.ID, *chat.InitialInputID)
	work := manager.WorkScope{Identity: source.DelegationIdentity, InputID: source.InputID}

	// Scenario #4a: Super Agent discovers visible projects via WorkTool("list_projects"/"get_project").
	listRes, err := store.WorkTool(ctx, work, "list_projects", manager.WorkArguments{Query: "Ops"})
	if err != nil {
		t.Fatal(err)
	}
	rawList, err := json.Marshal(listRes)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(rawList), proj.ID) || !strings.Contains(string(rawList), projEmp.ID) {
		t.Fatalf("list_projects missing expected project/employee: %s", rawList)
	}
	getRes, err := store.WorkTool(ctx, work, "get_project", manager.WorkArguments{ProjectID: proj.ID})
	if err != nil {
		t.Fatal(err)
	}
	rawGet, err := json.Marshal(getRes)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(rawGet), `"require_human_confirmation_for_writes":true`) {
		t.Fatalf("get_project missing execution policy: %s", rawGet)
	}

	// Scenario #4b: defer_start rejected on Project Task Card.
	if _, err = store.WorkTool(ctx, work, "create_task", manager.WorkArguments{
		RequestKey: "defer-bad", Title: "Bad", Goal: "Nope", ProjectID: proj.ID, DeferStart: true,
	}); err == nil {
		t.Fatal("expected defer_start on project card to fail")
	} else {
		var se *manager.Error
		if !errors.As(err, &se) || se.Code != "project_task_defer_unsupported" {
			t.Fatalf("expected project_task_defer_unsupported, got %v", err)
		}
	}

	// Create Project Task Card.
	createdRaw, err := store.WorkTool(ctx, work, "create_task", manager.WorkArguments{
		RequestKey: "ops-card-1", Title: "Inspect Ops", Goal: "Run ops health check", ProjectID: proj.ID,
	})
	if err != nil {
		t.Fatal(err)
	}
	var createdCard struct {
		TaskID    string `json:"task_id"`
		ProjectID string `json:"project_id"`
	}
	if err = json.Unmarshal(createdRaw.(json.RawMessage), &createdCard); err != nil {
		t.Fatal(err)
	}
	if createdCard.ProjectID != proj.ID {
		t.Fatalf("expected card project_id=%s, got %+v", proj.ID, createdCard)
	}

	// Scenario #4c: Anti-bypass — Super Agent cannot call task_card_start_sub_session on Project Task Card.
	del := &manager.Delegation{Manager: m, Store: store, Secret: strings.Repeat("d", 40)}
	delScope := manager.DelegationScope{
		Identity:       source.DelegationIdentity,
		InputID:        source.InputID,
		WorkspaceID:    ws,
		ActorID:        owner,
		ConversationID: conv.ID,
		AgentID:        sa.AgentID,
	}
	if _, err = del.CallAuthorizedModel(ctx, delScope, "start_sub_session", manager.DelegationArgs{
		TaskID: createdCard.TaskID, Instruction: "Do it myself",
	}); err == nil {
		t.Fatal("expected Super Agent start_sub_session on project card to fail")
	} else {
		var se *manager.Error
		if !errors.As(err, &se) || se.Code != "project_task_requires_handoff" || se.Status != 409 {
			t.Fatalf("expected 409 project_task_requires_handoff, got %v", err)
		}
	}

	// Scenario #4d: Eligible employees restricted strictly to Project AI Employees.
	hs := manager.HumanRuntimeScope{Identity: work.Identity, InputID: work.InputID}
	candsRes, err := store.CardHandoffTool(ctx, hs, "card_handoff_candidates", manager.WorkArguments{TaskID: createdCard.TaskID})
	if err != nil {
		t.Fatal(err)
	}
	rawCands, err := json.Marshal(candsRes)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(rawCands), projEmp.ID) || strings.Contains(string(rawCands), outsiderEmp.ID) {
		t.Fatalf("expected only projEmp in candidates, got %s", rawCands)
	}

	// Handoff to non-project employee rejected.
	if _, err = store.CardHandoffTool(ctx, hs, "card_handoff_prepare", manager.WorkArguments{
		TaskID: createdCard.TaskID, TargetEmployeeID: outsiderEmp.ID, Summary: "Try outsider", OperationID: "op-outsider",
	}); err == nil {
		t.Fatal("expected handoff to outsider employee to fail")
	}

	// Handoff to Project employee succeeds, snapshots ProjectScope, and dispatches with report_enabled = true.
	prep, err := store.CardHandoffTool(ctx, hs, "card_handoff_prepare", manager.WorkArguments{
		TaskID: createdCard.TaskID, TargetEmployeeID: projEmp.ID, Summary: "Run check", OperationID: "op-proj-emp",
	})
	if err != nil {
		t.Fatal(err)
	}
	handoffID := prep.(map[string]string)["id"]
	reviewExec(t, db, `UPDATE manager_turns SET status='interrupted',finished_at=now(),error='{"code":"awaiting_work_commit"}' WHERE id=$1`, turnID)
	reviewExec(t, db, `UPDATE manager_inputs SET status='processed',finished_at=now() WHERE id=$1`, work.InputID)
	reviewExec(t, db, `UPDATE manager_sessions SET active_turn_id=NULL WHERE id=$1`, chat.ID)
	reviewExec(t, db, `UPDATE manager_task_card_handoffs SET state='safe',fenced_at=now() WHERE id=$1`, handoffID)
	if err = store.ReconcileCardHandoffs(ctx); err != nil {
		t.Fatal(err)
	}

	var destSession, destInput string
	var reportEnabled bool
	var cfgRaw []byte
	if err = db.QueryRowContext(ctx, `SELECT s.id,s.initial_input_id,i.report_enabled,s.configuration
 FROM manager_task_card_handoffs h
 JOIN manager_sessions s ON s.id=h.destination_session_id
 JOIN manager_inputs i ON i.id=s.initial_input_id
 WHERE h.id=$1 AND h.state='committed'`, handoffID).Scan(&destSession, &destInput, &reportEnabled, &cfgRaw); err != nil {
		t.Fatal(err)
	}
	if !reportEnabled {
		t.Fatal("expected handed-off project task input to have report_enabled=true")
	}
	var destCfg manager.Configuration
	if err = json.Unmarshal(cfgRaw, &destCfg); err != nil {
		t.Fatal(err)
	}
	if destCfg.Capabilities == nil || destCfg.Capabilities.ProjectScope == nil || destCfg.Capabilities.ProjectScope.ProjectID != proj.ID {
		t.Fatalf("expected ProjectScope in dispatched session config, got %+v", destCfg.Capabilities)
	}

	// Verify HarnessConfig carries ProjectID & ProjectRequireWriteConfirmation,
	// ExecutionContext passes live runtime authorization, and task mode rejects list_projects.
	taskScope, taskTurnID := startHistoryTestTask(t, store, ws, destSession, destInput)
	hcfg, hactor, err := store.HarnessConfig(ctx, taskScope.EngineID, destSession, taskScope.AssignmentID, taskScope.Generation, destInput)
	if err != nil {
		t.Fatal(err)
	}
	if hcfg.ProjectID != proj.ID || !hcfg.ProjectRequireWriteConfirmation {
		t.Fatalf("expected HarnessConfig ProjectID=%s RequireWriteConfirm=true, got %+v", proj.ID, hcfg)
	}
	runtimeSvc := &service.RuntimeService{
		Packages: &service.PackageService{Store: NewPackageStore(db)},
		Skills:   &service.SkillService{Store: NewSkillStore(db)},
		Plugins:  &service.PluginService{Store: NewPluginStore(db), Secret: []byte(strings.Repeat("k", 40)), Probe: &projectTestProbe{}},
		Projects: projects,
	}
	if _, err = runtimeSvc.ResolveCatalog(hcfg.ExecutionContext(ctx), ws, hactor, projEmp.ID, hcfg.Configuration.Capabilities, destSession); err != nil {
		t.Fatalf("ResolveCatalog via handed-off HarnessConfig.ExecutionContext failed: %v", err)
	}
	if _, err = store.WorkTool(ctx, manager.WorkScope{Identity: taskScope.DelegationIdentity, InputID: destInput}, "list_projects", manager.WorkArguments{}); err == nil {
		t.Fatal("expected list_projects in task mode to be rejected")
	}

	// Finish employee turn and verify manager_task_reports wakes Super Agent's chat session!
	reviewExec(t, db, `UPDATE manager_turns SET status='completed',result_summary='Ops all green',finished_at=now() WHERE id=$1`, taskTurnID)
	reviewExec(t, db, `UPDATE manager_inputs SET status='processed',finished_at=now() WHERE id=$1`, destInput)
	reviewExec(t, db, `UPDATE manager_sessions SET active_turn_id=NULL WHERE id=$1`, destSession)
	report, err := store.ReportTaskResult(ctx, manager.TaskResult{TurnID: taskTurnID})
	if err != nil {
		t.Fatal(err)
	}
	if report.Status != "admitted" || report.TargetInputID == nil {
		t.Fatalf("expected admitted task report back to Super Agent chat, got %+v", report)
	}

	// Scenario #4e: Removing employee from Project between prepare and ReconcileCardHandoffs transitions handoff to blocked.
	// Finish the admitted report input on chat first so we can start a fresh user input in the same Super Agent chat.
	reviewExec(t, db, `UPDATE manager_inputs SET status='processed',finished_at=now() WHERE id=$1`, *report.TargetInputID)
	in2, _, err := m.SubmitInput(ctx, ws, owner, chat.ID, "sa-chat-2", "Second project task")
	if err != nil {
		t.Fatal(err)
	}
	turn2 := manager.NewID()
	reviewExec(t, db, `INSERT INTO manager_turns(id,workspace_id,session_id,input_id,turn_no,assignment_id,generation,status) VALUES($1,$2,$3,$4,2,$5,1,'running')`, turn2, ws, chat.ID, in2.ID, source.AssignmentID)
	reviewExec(t, db, `UPDATE manager_sessions SET active_turn_id=$2 WHERE id=$1`, chat.ID, turn2)
	reviewExec(t, db, `UPDATE manager_inputs SET status='started',turn_id=$2 WHERE id=$1`, in2.ID, turn2)
	work2 := manager.WorkScope{Identity: source.DelegationIdentity, InputID: in2.ID}
	card2Raw, err := store.WorkTool(ctx, work2, "create_task", manager.WorkArguments{
		RequestKey: "ops-card-2", Title: "Revoked Dispatch", Goal: "Should block on reconcile", ProjectID: proj.ID,
	})
	if err != nil {
		t.Fatal(err)
	}
	var card2 struct {
		TaskID string `json:"task_id"`
	}
	if err = json.Unmarshal(card2Raw.(json.RawMessage), &card2); err != nil {
		t.Fatal(err)
	}
	hs2 := manager.HumanRuntimeScope{Identity: work2.Identity, InputID: work2.InputID}
	prep2, err := store.CardHandoffTool(ctx, hs2, "card_handoff_prepare", manager.WorkArguments{
		TaskID: card2.TaskID, TargetEmployeeID: projEmp.ID, Summary: "Dispatch before revoke", OperationID: "op-revoke-test",
	})
	if err != nil {
		t.Fatal(err)
	}
	handoff2ID := prep2.(map[string]string)["id"]
	// Revoke employee from Project BEFORE ReconcileCardHandoffs runs.
	if _, err = projects.ReplaceAgents(ctx, ws, owner, proj.ID, service.ProjectAgentsReplace{Version: proj.Version, Agents: []service.ProjectAgentInput{}}); err != nil {
		t.Fatal(err)
	}
	reviewExec(t, db, `UPDATE manager_turns SET status='interrupted',finished_at=now(),error='{"code":"awaiting_work_commit"}' WHERE id=$1`, turn2)
	reviewExec(t, db, `UPDATE manager_inputs SET status='processed',finished_at=now() WHERE id=$1`, work2.InputID)
	reviewExec(t, db, `UPDATE manager_sessions SET active_turn_id=NULL WHERE id=$1`, chat.ID)
	reviewExec(t, db, `UPDATE manager_task_card_handoffs SET state='safe',fenced_at=now() WHERE id=$1`, handoff2ID)
	if err = store.ReconcileCardHandoffs(ctx); err != nil {
		t.Fatal(err)
	}
	var handoff2State string
	if err = db.QueryRowContext(ctx, `SELECT state FROM manager_task_card_handoffs WHERE id=$1`, handoff2ID).Scan(&handoff2State); err != nil {
		t.Fatal(err)
	}
	if handoff2State != "blocked" {
		t.Fatalf("expected revoked project employee handoff to transition to blocked, got %q", handoff2State)
	}

	// Scenario #5: Workspace IM Channels → Super Agent binding & inbound channel_inbox routing.
	channelsSvc := &service.ChannelService{Store: NewChannelStore(db), Secret: []byte(strings.Repeat("c", 40))}
	overview, err := assistants.WorkspaceChannels(ctx, ws, owner)
	if err != nil || !overview.SuperAgent.Ready || overview.SuperAgent.AgentID != sa.AgentID || len(overview.Channels) != 3 {
		t.Fatalf("unexpected WorkspaceChannels overview: %+v err=%v", overview, err)
	}
	appSec := "feishu-secret-123"
	binding, err := channelsSvc.Put(ctx, ws, owner, sa.AgentID, service.ChannelPut{
		AppID: "cli_superagent001", AppSecret: &appSec, Enabled: true,
		History: service.ChannelHistory{Limit: 20},
		Access:  service.ChannelAccess{Mode: "all"},
	})
	if err != nil {
		t.Fatal(err)
	}
	reviewExec(t, db, `UPDATE platform_channel_bindings SET external_tenant_id='tenant-1' WHERE id=$1`, binding.ID)
	receipt, err := store.ReceiveChannel(ctx, manager.ChannelInbound{
		BindingID: binding.ID, ConnectionGeneration: binding.Generation, ConfigRevision: binding.Revision, RulesVersion: binding.RulesVersion,
		ProviderEventID: "evt-sa-1", ProviderMessageID: "msg-sa-1", ExternalTenantID: "tenant-1", ExternalChatID: "oc_chat_1",
		ChatType: "direct", SenderID: "ou_user_1", Text: "hello super agent", MessageType: "text",
	})
	if err != nil || receipt.Status != "accepted" {
		t.Fatalf("ReceiveChannel failed: %+v err=%v", receipt, err)
	}
	if err = store.ProcessChannelInbox(ctx, m); err != nil {
		t.Fatal(err)
	}
	var routedAgent string
	if err = db.QueryRowContext(ctx, `SELECT agent_id FROM manager_conversations WHERE channel_binding_id=$1 AND external_chat_id='oc_chat_1'`, binding.ID).Scan(&routedAgent); err != nil {
		t.Fatal(err)
	}
	if routedAgent != sa.AgentID {
		t.Fatalf("expected channel inbox routed to Super Agent %s, got %s", sa.AgentID, routedAgent)
	}
}

func TestDirectProjectTaskCreationAndConsistentReadVisibility(t *testing.T) {
	db, m, _, ws, owner, _, _ := managerFixture(t)
	store := m.Store.(*managerrepo.Store)
	store.SnapshotCapabilities = SnapshotCapabilities
	ctx := t.Context()

	var modelID string
	if err := db.QueryRowContext(ctx, `SELECT id FROM platform_model_profiles WHERE workspace_id=$1 LIMIT 1`, ws).Scan(&modelID); err != nil {
		t.Fatal(err)
	}
	agents := &service.AgentService{Store: NewAgentStore(db)}
	emp, err := agents.Create(ctx, ws, owner, service.AgentCreate{Name: "Restricted Emp", ModelProfileID: modelID})
	if err != nil {
		t.Fatal(err)
	}
	member1 := service.NewID()
	member2 := service.NewID()
	outsider := service.NewID()
	insertWorkspaceAccount(t, db, member1, "proj-m1@example.test")
	insertWorkspaceAccount(t, db, member2, "proj-m2@example.test")
	insertWorkspaceAccount(t, db, outsider, "proj-out@example.test")
	if _, err = db.ExecContext(ctx, `INSERT INTO platform_members(workspace_id,user_id,role,status) VALUES($1,$2,'member','active'),($1,$3,'member','active'),($1,$4,'member','active')`, ws, member1, member2, outsider); err != nil {
		t.Fatal(err)
	}

	// Restrict employee's standalone web_access so member1 is NOT allowed standalone,
	// proving POST /projects/{id}/tasks works purely via Project permissions!
	usage := &service.AgentUsageService{Store: &AgentUsageStore{DB: db}}
	uCfg, err := usage.Get(ctx, ws, owner, emp.ID)
	if err != nil {
		t.Fatal(err)
	}
	uCfg.UsageConfig.Access.Mode = "allowlist"
	uCfg.UsageConfig.Access.Allow = []service.UsageSelector{}
	if _, err = usage.Update(ctx, ws, owner, emp.ID, uCfg); err != nil {
		t.Fatal(err)
	}

	projectStore := NewProjectStore(db)
	projects := &service.ProjectService{Store: projectStore, Runtime: projectStore}
	perms := service.DefaultProjectPermissions()
	perms.MemberAccess.Mode = "allowlist"
	perms.MemberAccess.AllowUserIDs = []string{member1, member2}
	proj, err := projects.Create(ctx, ws, owner, service.ProjectCreate{
		Name:        "Direct Task Project",
		Permissions: &perms,
		AgentIDs:    []string{emp.ID},
	})
	if err != nil {
		t.Fatal(err)
	}

	// Scenario #6a: Direct Project task creation via Service + idempotent replay + conflict.
	req := manager.CreateProjectTask{Title: "Quarterly Audit", Goal: "Audit Q4 invoices", AgentID: emp.ID}
	task1, replay1, err := m.CreateProjectTask(ctx, ws, member1, proj.ID, "idem-proj-1", req)
	if err != nil || replay1 {
		t.Fatalf("CreateProjectTask failed: replay=%v err=%v", replay1, err)
	}
	if task1.ProjectID == nil || *task1.ProjectID != proj.ID || task1.Project == nil || task1.Project.Name != proj.Name {
		t.Fatalf("expected project fields on task, got %+v", task1)
	}
	taskReplay, replay2, err := m.CreateProjectTask(ctx, ws, member1, proj.ID, "idem-proj-1", req)
	if err != nil || !replay2 || taskReplay.TaskID != task1.TaskID {
		t.Fatalf("expected idempotent replay, got replay=%v id=%s err=%v", replay2, taskReplay.TaskID, err)
	}
	if _, _, err = m.CreateProjectTask(ctx, ws, member1, proj.ID, "idem-proj-1", manager.CreateProjectTask{Title: "Different", Goal: "Other", AgentID: emp.ID}); err == nil {
		t.Fatal("expected idempotency conflict")
	}

	// Verify direct Project task's HarnessConfig.ExecutionContext passes live runtime authorization
	// even though member1 has NO standalone web_access on the employee!
	var directInput string
	if err = db.QueryRowContext(ctx, `SELECT initial_input_id FROM manager_sessions WHERE id=$1`, task1.SessionID).Scan(&directInput); err != nil {
		t.Fatal(err)
	}
	directScope, _ := startHistoryTestTask(t, store, ws, task1.SessionID, directInput)
	directCfg, directActor, err := store.HarnessConfig(ctx, directScope.EngineID, task1.SessionID, directScope.AssignmentID, directScope.Generation, directInput)
	if err != nil {
		t.Fatal(err)
	}
	if directCfg.ProjectID != proj.ID {
		t.Fatalf("expected direct task HarnessConfig.ProjectID=%s, got %+v", proj.ID, directCfg)
	}
	runtimeSvc := &service.RuntimeService{
		Packages: &service.PackageService{Store: NewPackageStore(db)},
		Skills:   &service.SkillService{Store: NewSkillStore(db)},
		Plugins:  &service.PluginService{Store: NewPluginStore(db), Secret: []byte(strings.Repeat("k", 40)), Probe: &projectTestProbe{}},
		Projects: projects,
	}
	if _, err = runtimeSvc.ResolveCatalog(directCfg.ExecutionContext(ctx), ws, directActor, emp.ID, directCfg.Configuration.Capabilities, task1.SessionID); err != nil {
		t.Fatalf("ResolveCatalog via direct project task ExecutionContext failed: %v", err)
	}

	// Scenario #6b: Consistent read visibility for member2 (card_facts_only) across listTasks, getTask, listTaskReports; outsider blocked.
	listM2, err := m.ListTasks(ctx, ws, member2, "", manager.TaskFilter{Project: proj.ID, CardsOnly: true})
	if err != nil || len(listM2.Items) != 1 || !listM2.Items[0].CardFactsOnly || listM2.Items[0].SessionID != "" {
		t.Fatalf("expected member2 card_facts_only read in listTasks, got %+v err=%v", listM2.Items, err)
	}
	getM2, err := m.GetTask(ctx, ws, member2, task1.TaskID)
	if err != nil || !getM2.CardFactsOnly || getM2.ProjectID == nil || *getM2.ProjectID != proj.ID {
		t.Fatalf("expected member2 card_facts_only read in getTask, got %+v err=%v", getM2, err)
	}
	repM2, err := m.ListTaskReports(ctx, ws, member2, task1.TaskID, "", manager.ReportFilter{})
	if err != nil {
		t.Fatalf("expected member2 listTaskReports allowed, got %v", err)
	}
	_ = repM2

	// Outsider cannot read via listTasks, getTask, or listTaskReports.
	listOut, err := m.ListTasks(ctx, ws, outsider, "", manager.TaskFilter{Project: proj.ID, CardsOnly: true})
	if err != nil || len(listOut.Items) != 0 {
		t.Fatalf("expected outsider listTasks empty, got %+v err=%v", listOut.Items, err)
	}
	if _, err = m.GetTask(ctx, ws, outsider, task1.TaskID); err == nil {
		t.Fatal("expected outsider getTask 404")
	}
	if _, err = m.ListTaskReports(ctx, ws, outsider, task1.TaskID, "", manager.ReportFilter{}); err == nil {
		t.Fatal("expected outsider listTaskReports 404")
	}

	// Archive Project: historical Task Cards remain readable by member2, while creating new tasks is rejected (409 project_archived).
	archived := "archived"
	if _, err = projects.Update(ctx, ws, owner, proj.ID, service.ProjectPatch{Version: proj.Version, Status: &archived}); err != nil {
		t.Fatal(err)
	}
	if _, _, err = m.CreateProjectTask(ctx, ws, member1, proj.ID, "idem-proj-archived", req); err == nil {
		t.Fatal("expected archived project create task to fail")
	} else {
		var se *manager.Error
		if !errors.As(err, &se) || se.Code != "project_archived" || se.Status != 409 {
			t.Fatalf("expected 409 project_archived, got %v", err)
		}
	}
	getArchived, err := m.GetTask(ctx, ws, member2, task1.TaskID)
	if err != nil || !getArchived.CardFactsOnly || getArchived.Project == nil || getArchived.Project.Status != "archived" {
		t.Fatalf("expected historical task readable after project archive, got %+v err=%v", getArchived, err)
	}

	// End-to-end HTTP route smoke test for /projects, /channels, /super-agent/ensure, /tasks?project_id=..., and /projects/{id}/tasks.
	token := "proj-http-tok"
	if err = (&AuthStore{DB: db}).CreateSession(ctx, service.HashToken(token), owner, time.Now().Add(time.Hour)); err != nil {
		t.Fatal(err)
	}
	platAPI := (&controller.Server{
		Projects:   projects,
		Assistants: &HostedAssistantStore{DB: db},
		Auth:       &service.AuthService{Store: &AuthStore{DB: db}, Secret: []byte(strings.Repeat("s", 40))},
		Origin:     "http://localhost:8080",
	}).Handler()
	reqListProj := httptest.NewRequest(http.MethodGet, "/api/v1/workspaces/"+ws+"/projects?status=all", nil)
	reqListProj.AddCookie(&http.Cookie{Name: "kiko_session", Value: token})
	recProj := httptest.NewRecorder()
	platAPI.ServeHTTP(recProj, reqListProj)
	if recProj.Code != http.StatusOK || !strings.Contains(recProj.Body.String(), proj.ID) {
		t.Fatalf("GET /projects failed: %d body=%s", recProj.Code, recProj.Body.String())
	}
	reqEnsure := httptest.NewRequest(http.MethodPost, "/api/v1/workspaces/"+ws+"/super-agent/ensure", nil)
	reqEnsure.Header.Set("Origin", "http://localhost:8080")
	reqEnsure.Header.Set("X-CSRF-Protection", "1")
	reqEnsure.AddCookie(&http.Cookie{Name: "kiko_session", Value: token})
	recEnsure := httptest.NewRecorder()
	platAPI.ServeHTTP(recEnsure, reqEnsure)
	if recEnsure.Code != http.StatusOK || !strings.Contains(recEnsure.Body.String(), `"agent_id"`) {
		t.Fatalf("POST /super-agent/ensure failed: %d body=%s", recEnsure.Code, recEnsure.Body.String())
	}
	reqChans := httptest.NewRequest(http.MethodGet, "/api/v1/workspaces/"+ws+"/channels", nil)
	reqChans.AddCookie(&http.Cookie{Name: "kiko_session", Value: token})
	recChans := httptest.NewRecorder()
	platAPI.ServeHTTP(recChans, reqChans)
	if recChans.Code != http.StatusOK || !strings.Contains(recChans.Body.String(), `"super_agent"`) {
		t.Fatalf("GET /channels failed: %d body=%s", recChans.Code, recChans.Body.String())
	}

	mgrMux := http.NewServeMux()
	(&managercontroller.Server{
		Service: m,
		Authenticate: func(context.Context, string) (string, error) {
			return owner, nil
		},
		Origin: "http://localhost:8080",
	}).Routes(mgrMux)
	reqHTTP := httptest.NewRequest(http.MethodPost, "/api/v1/workspaces/"+ws+"/projects/not-a-uuid/tasks", bytes.NewBufferString(`{}`))
	reqHTTP.Header.Set("Origin", "http://localhost:8080")
	reqHTTP.Header.Set("X-CSRF-Protection", "1")
	reqHTTP.AddCookie(&http.Cookie{Name: "kiko_session", Value: "tok"})
	rec := httptest.NewRecorder()
	mgrMux.ServeHTTP(rec, reqHTTP)
	if rec.Code != http.StatusBadRequest {
		t.Fatalf("expected invalid project_id UUID to fail 400, got %d body=%s", rec.Code, rec.Body.String())
	}
	reqTasks := httptest.NewRequest(http.MethodGet, "/api/v1/workspaces/"+ws+"/tasks?project_id="+proj.ID+"&cards_only=true", nil)
	reqTasks.AddCookie(&http.Cookie{Name: "kiko_session", Value: "tok"})
	recTasks := httptest.NewRecorder()
	mgrMux.ServeHTTP(recTasks, reqTasks)
	if recTasks.Code != http.StatusOK || !strings.Contains(recTasks.Body.String(), task1.TaskID) {
		t.Fatalf("GET /tasks?project_id failed: %d body=%s", recTasks.Code, recTasks.Body.String())
	}
}
