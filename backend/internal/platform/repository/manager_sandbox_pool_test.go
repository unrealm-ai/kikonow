package repository

import (
	"context"
	"strings"
	"testing"

	managerrepo "github.com/unrealm-ai/kikonow/backend/internal/manager/repository"
	manager "github.com/unrealm-ai/kikonow/backend/internal/manager/service"
	"github.com/unrealm-ai/kikonow/backend/internal/platform/service"
	"github.com/unrealm-ai/kikonow/contracts/environment"
)

func TestWorkspaceSandboxPoolTemplatesAttachmentsAndRO(t *testing.T) {
	ctx := context.Background()
	db, sessions, _, w, owner, devAgent, _ := managerFixture(t)
	store := sessions.Store.(*managerrepo.Store)

	// Create a second AI employee (Reviewer) in the same workspace via AgentService.
	var modelID string
	if err := db.QueryRow(`SELECT model_profile_id FROM platform_agents WHERE id=$1`, devAgent).Scan(&modelID); err != nil {
		t.Fatal(err)
	}
	revEmp, err := (&service.AgentService{Store: NewAgentStore(db)}).Create(ctx, w, owner, service.AgentCreate{
		Name: "Reviewer", Role: "Code Reviewer", Instruction: "Inspect diffs read-only", ModelProfileID: modelID,
	})
	if err != nil {
		t.Fatalf("create reviewer employee: %v", err)
	}
	reviewer := revEmp.ID

	// 1. Create a workspace sandbox template.
	tpl, err := sessions.CreateSandboxTemplate(ctx, w, owner, manager.SandboxTemplateCreate{
		Name:          "Go CI Template",
		Description:   "Isolated Go build image",
		ImageRef:      "ghcr.io/example/go-sandbox:v1",
		MemoryMB:      4096,
		PidsLimit:     512,
		NetworkPolicy: environment.NetworkNone,
	})
	if err != nil {
		t.Fatalf("create template: %v", err)
	}

	// 2. Create a persistent shared git sandbox in the workspace pool.
	persistent, err := sessions.CreateWorkspaceSandbox(ctx, w, owner, manager.WorkspaceSandboxCreate{
		Name:          "Core Repo Shared",
		LifecycleKind: environment.LifecyclePersistent,
		RepoKind:      environment.RepoGit,
		TemplateID:    &tpl.ID,
		KeepAlive:     true,
	})
	if err != nil || !persistent.PoolManaged || persistent.OwnershipKind != environment.OwnershipWorkspace || !persistent.KeepAlive {
		t.Fatalf("create persistent sandbox: %+v %v", persistent, err)
	}

	// 3. Create two conversations/sessions (Dev + Reviewer) and attach both to the SAME workspace sandbox.
	devConv, err := sessions.ResolveWebConversation(ctx, w, owner, devAgent)
	if err != nil {
		t.Fatal(err)
	}
	devTaskA, _, err := sessions.CreateSession(ctx, w, owner, "wt-a", manager.CreateSession{
		ConversationID: devConv.ID, Mode: "task", Input: &struct {
			Text string `json:"text"`
		}{Text: "write code"},
	})
	if err != nil {
		t.Fatal(err)
	}
	devTaskB, _, err := sessions.CreateSession(ctx, w, owner, "wt-b", manager.CreateSession{
		ConversationID: devConv.ID, Mode: "task", Input: &struct {
			Text string `json:"text"`
		}{Text: "write tests"},
	})
	if err != nil {
		t.Fatal(err)
	}
	revConv, err := sessions.ResolveWebConversation(ctx, w, owner, reviewer)
	if err != nil {
		t.Fatal(err)
	}
	revTask, _, err := sessions.CreateSession(ctx, w, owner, "rev-1", manager.CreateSession{
		ConversationID: revConv.ID, Mode: "task", Input: &struct {
			Text string `json:"text"`
		}{Text: "review code"},
	})
	if err != nil {
		t.Fatal(err)
	}

	// Parallel git_worktree attachments on the same persistent sandbox succeed with distinct worktrees.
	attA, err := sessions.AttachSandboxSession(ctx, w, owner, persistent.ID, manager.SandboxAttachmentCreate{
		SessionID:       devTaskA.ID,
		AccessMode:      environment.AccessReadWrite,
		IsolationMode:   environment.IsolationGitWorktree,
		WorktreeRelPath: ".kiko-worktrees/step-code",
		WorktreeBranch:  "kiko/step-code",
	})
	if err != nil {
		t.Fatalf("attach worktree A: %v", err)
	}
	// Duplicate worktree branch must conflict (409).
	if _, err = sessions.AttachSandboxSession(ctx, w, owner, persistent.ID, manager.SandboxAttachmentCreate{
		SessionID:       devTaskB.ID,
		AccessMode:      environment.AccessReadWrite,
		IsolationMode:   environment.IsolationGitWorktree,
		WorktreeRelPath: ".kiko-worktrees/step-test",
		WorktreeBranch:  "kiko/step-code",
	}); err == nil {
		t.Fatal("expected worktree branch conflict")
	}
	attB, err := sessions.AttachSandboxSession(ctx, w, owner, persistent.ID, manager.SandboxAttachmentCreate{
		SessionID:       devTaskB.ID,
		AccessMode:      environment.AccessReadWrite,
		IsolationMode:   environment.IsolationGitWorktree,
		WorktreeRelPath: ".kiko-worktrees/step-test",
		WorktreeBranch:  "kiko/step-test",
	})
	if err != nil {
		t.Fatalf("attach worktree B: %v", err)
	}

	// Cross-employee Reviewer attaches to the exact same sandbox in read-only mode.
	attRev, err := sessions.AttachSandboxSession(ctx, w, owner, persistent.ID, manager.SandboxAttachmentCreate{
		SessionID:     revTask.ID,
		AccessMode:    environment.AccessReadOnly,
		IsolationMode: environment.IsolationShared,
	})
	if err != nil || attRev.AccessMode != environment.AccessReadOnly || attRev.AgentID != reviewer {
		t.Fatalf("attach reviewer RO: %+v %v", attRev, err)
	}

	// 4. Register an Engine and run Dispatch -> all 3 sessions colocate onto the pooled sandbox & descriptor carries template + RO/worktree metadata.
	engID := service.NewID()
	if err = store.RegisterEngine(ctx, manager.Engine{ID: engID, HostID: "pool-host", Endpoint: "http://127.0.0.1:1", Capacity: 10}); err != nil {
		t.Fatal(err)
	}
	if err = store.Dispatch(ctx); err != nil {
		t.Fatal(err)
	}
	descs, err := store.Sandboxes(ctx, engID, persistent.ID)
	if err != nil || len(descs) != 1 {
		t.Fatalf("Sandboxes(%s): len=%d err=%v", persistent.ID, len(descs), err)
	}
	d := descs[0]
	if !d.IsWorkspaceOwned() || d.MemoryMB != 4096 || d.PidsLimit != 512 || d.NetworkPolicy != environment.NetworkNone || d.ImageRef != "ghcr.io/example/go-sandbox:v1" {
		t.Fatalf("descriptor template mismatch: %+v", d)
	}
	if len(d.Sessions) != 3 {
		t.Fatalf("expected 3 attached sessions in descriptor, got %d: %+v", len(d.Sessions), d.Sessions)
	}
	foundRO, foundWT := false, false
	for _, s := range d.Sessions {
		if s.SessionID == revTask.ID && s.IsReadOnly() && s.AgentID == reviewer {
			foundRO = true
		}
		if s.SessionID == devTaskA.ID && s.IsolationMode == environment.IsolationGitWorktree && s.WorktreeBranch == "kiko/step-code" {
			foundWT = true
		}
	}
	if !foundRO || !foundWT {
		t.Fatalf("missing RO or worktree session projection: foundRO=%v foundWT=%v sessions=%+v", foundRO, foundWT, d.Sessions)
	}

	// Verify HarnessConfig exposes SandboxAccessMode = "ro" for Reviewer.
	var revAssign, revInput string
	var revGen int64
	if err = db.QueryRow(`SELECT assignment_id,generation,initial_input_id FROM manager_sessions WHERE id=$1`, revTask.ID).Scan(&revAssign, &revGen, &revInput); err != nil {
		t.Fatal(err)
	}
	revTurn := service.NewID()
	reviewExec(t, db, `INSERT INTO manager_turns(id,workspace_id,session_id,input_id,turn_no,assignment_id,generation,status) VALUES($1,$2,$3,$4,1,$5,$6,'running')`, revTurn, w, revTask.ID, revInput, revAssign, revGen)
	reviewExec(t, db, `UPDATE manager_inputs SET status='started',turn_id=$2 WHERE id=$1`, revInput, revTurn)
	reviewExec(t, db, `UPDATE manager_sessions SET active_turn_id=$2 WHERE id=$1`, revTask.ID, revTurn)
	hcfg, _, err := store.HarnessConfig(ctx, engID, revTask.ID, revAssign, revGen, revInput)
	if err != nil || !hcfg.SandboxReadOnly() {
		t.Fatalf("expected HarnessConfig SandboxReadOnly=true for reviewer, got %+v err=%v", hcfg.SandboxAccessMode, err)
	}

	// 5. Destroy blocked while active attachments exist.
	if _, err = sessions.DestroyWorkspaceSandbox(ctx, w, owner, persistent.ID); err == nil {
		t.Fatal("expected destroy to fail while attachments are active")
	}

	// 6. Test dir_lock overlap conflict and ephemeral auto-destroy on last release.
	ephemeral, err := sessions.CreateWorkspaceSandbox(ctx, w, owner, manager.WorkspaceSandboxCreate{
		Name:          "One-Shot Check",
		LifecycleKind: environment.LifecycleEphemeral,
		RepoKind:      environment.RepoPlain,
	})
	if err != nil {
		t.Fatal(err)
	}
	s1, _, err := sessions.CreateSession(ctx, w, owner, "dl-1", manager.CreateSession{ConversationID: devConv.ID, Mode: "task"})
	if err != nil {
		t.Fatal(err)
	}
	s2, _, err := sessions.CreateSession(ctx, w, owner, "dl-2", manager.CreateSession{ConversationID: devConv.ID, Mode: "task"})
	if err != nil {
		t.Fatal(err)
	}
	att1, err := sessions.AttachSandboxSession(ctx, w, owner, ephemeral.ID, manager.SandboxAttachmentCreate{
		SessionID:     s1.ID,
		AccessMode:    environment.AccessReadWrite,
		IsolationMode: environment.IsolationDirLock,
		WriteScopes:   []string{"docs/api"},
	})
	if err != nil {
		t.Fatalf("dir_lock attach 1: %v", err)
	}
	// Overlapping parent/child scope must fail with conflict.
	if _, err = sessions.AttachSandboxSession(ctx, w, owner, ephemeral.ID, manager.SandboxAttachmentCreate{
		SessionID:     s2.ID,
		AccessMode:    environment.AccessReadWrite,
		IsolationMode: environment.IsolationDirLock,
		WriteScopes:   []string{"docs/api/v1"},
	}); err == nil {
		t.Fatal("expected overlapping dir_lock conflict")
	}
	// Non-overlapping scope succeeds.
	att2, err := sessions.AttachSandboxSession(ctx, w, owner, ephemeral.ID, manager.SandboxAttachmentCreate{
		SessionID:     s2.ID,
		AccessMode:    environment.AccessReadWrite,
		IsolationMode: environment.IsolationDirLock,
		WriteScopes:   []string{"tests"},
	})
	if err != nil {
		t.Fatalf("non-overlapping dir_lock attach 2: %v", err)
	}

	// Releasing both attachments auto-destroys the stopped ephemeral sandbox.
	if _, err = sessions.ReleaseSandboxAttachment(ctx, w, owner, ephemeral.ID, att1.ID); err != nil {
		t.Fatal(err)
	}
	if _, err = sessions.ReleaseSandboxAttachment(ctx, w, owner, ephemeral.ID, att2.ID); err != nil {
		t.Fatal(err)
	}
	gotEph, err := sessions.GetWorkspaceSandbox(ctx, w, owner, ephemeral.ID)
	if err != nil || gotEph.Lifecycle != "destroyed" || gotEph.DestroyedAt == nil {
		t.Fatalf("expected stopped ephemeral sandbox to auto-destroy after last release: %+v %v", gotEph, err)
	}
	_ = attA
	_ = attB
}

func TestHumanRejectionEmptyReasonStillNotifiesCreator(t *testing.T) {
	ctx := context.Background()
	db, sessions, _, w, owner, a, _ := managerFixture(t)
	store := sessions.Store.(*managerrepo.Store)
	conversation, err := sessions.ResolveWebConversation(ctx, w, owner, a)
	if err != nil {
		t.Fatal(err)
	}
	chat, _, err := sessions.CreateSession(ctx, w, owner, "", manager.CreateSession{ConversationID: conversation.ID, Mode: "chat"})
	if err != nil {
		t.Fatal(err)
	}
	task, _, err := sessions.CreateSession(ctx, w, owner, "human-rejection-empty", manager.CreateSession{
		ConversationID: conversation.ID, Mode: "task", Input: &struct {
			Text string `json:"text"`
		}{Text: "上线审批"},
	})
	if err != nil {
		t.Fatal(err)
	}
	var input string
	if err = db.QueryRow(`SELECT initial_input_id FROM manager_sessions WHERE id=$1`, task.ID).Scan(&input); err != nil {
		t.Fatal(err)
	}
	approver, request := humanRejectionFixture(t, db, store, w, owner, a, task.ID, input)
	// Simulates clicking native Feishu/DingTalk/WeCom card Reject with no reason text.
	out := humanRejectionHTTP(t, sessions, store, approver, w, request, `{"version":"1","decision":"reject"}`)
	if out.Code != 200 || !strings.Contains(out.Body.String(), "rejected") {
		t.Fatalf("empty-reason reject: %d %s", out.Code, out.Body)
	}
	if err = store.MaterializeHumanRejectionNotices(ctx); err != nil {
		t.Fatal(err)
	}
	var outcome, text string
	err = db.QueryRow(`SELECT n.outcome,e.event->'content'->0->>'text'
 FROM manager_human_rejection_notices n
 JOIN manager_session_events e ON e.session_id=$2 AND e.event->>'source_kind'='human_rejection_notice' AND e.event->>'message_id'=n.request_id::text
 WHERE n.request_id=$1`, request, chat.ID).Scan(&outcome, &text)
	if err != nil || outcome != "web_published" || !strings.Contains(text, "人工确认已拒绝，任务没有继续执行") {
		t.Fatalf("expected empty-reason rejection notice delivered, outcome=%q text=%q err=%v", outcome, text, err)
	}
}
