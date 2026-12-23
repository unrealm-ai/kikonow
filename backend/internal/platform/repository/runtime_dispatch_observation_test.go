package repository

import (
	"database/sql"
	"errors"
	"testing"

	"github.com/jackc/pgx/v5/pgconn"
	repository "github.com/unrealm-ai/kikoteam/backend/internal/manager/repository"
	manager "github.com/unrealm-ai/kikoteam/backend/internal/manager/service"
	"github.com/unrealm-ai/kikoteam/backend/internal/platform/service"
)

func TestRuntimeDispatchSystemOwnedFeishuGroupSharesBatchWithoutOwner(t *testing.T) {
	db, _, _, binding, owner, _ := directoryFixture(t)
	ctx := t.Context()
	store := &repository.Store{DB: db}
	mgr := &manager.Service{Store: store}
	const group = "oc_system_dispatch"
	conversation := resolveFeishuNotificationGroup(t, ctx, store, binding, owner, group)
	incoming := inboundFixture(binding.ID, "system-dispatch", "ou_group_member")
	incoming.ConnectionGeneration = binding.Generation
	incoming.ConfigRevision = binding.Revision
	incoming.RulesVersion = binding.RulesVersion
	incoming.ExternalTenantID = binding.TenantID
	incoming.ChatType, incoming.ExternalChatID, incoming.BotMentioned = "group", group, true
	receipt, err := store.ReceiveChannel(ctx, incoming)
	if err != nil {
		t.Fatal(err)
	}
	if err = store.ProcessChannelInbox(ctx, mgr); err != nil {
		t.Fatal(err)
	}
	var groupSession, groupInput string
	if err = db.QueryRowContext(ctx, `SELECT s.id,i.id FROM manager_channel_inbox n
 JOIN manager_inputs i ON i.id=n.input_id JOIN manager_sessions s ON s.id=i.session_id
 JOIN manager_conversations c ON c.id=s.conversation_id WHERE n.id=$1 AND c.id=$2
   AND c.system_owned AND c.channel_created_by IS NULL AND s.system_owned
   AND i.status='queued' AND i.trigger_agent_loop AND i.channel_principal_id IS NOT NULL AND i.submitted_by IS NULL`,
		receipt.ID, conversation).Scan(&groupSession, &groupInput); err != nil {
		t.Fatal("the human input must enter the existing system-owned conversation", err)
	}

	member := service.NewID()
	insertWorkspaceAccount(t, db, member, "dispatch-member@example.test")
	reviewExec(t, db, `INSERT INTO platform_members(workspace_id,user_id,role) VALUES($1,$2,'member')`, binding.WorkspaceID, member)
	reviewExec(t, db, `UPDATE platform_members SET status='disabled' WHERE workspace_id=$1 AND user_id=$2`, binding.WorkspaceID, owner)
	web, err := mgr.CreateConversation(ctx, binding.WorkspaceID, member, manager.CreateConversation{AgentID: binding.AgentID})
	if err != nil {
		t.Fatal(err)
	}
	webSession, _, err := mgr.CreateSession(ctx, binding.WorkspaceID, member, "", manager.CreateSession{ConversationID: web.ID, Mode: "chat"})
	if err != nil {
		t.Fatal(err)
	}
	webInput, _, err := mgr.SubmitInput(ctx, binding.WorkspaceID, member, webSession.ID, "live-member", "ordinary web input")
	if err != nil {
		t.Fatal(err)
	}
	_, _, err = mgr.SubmitInput(ctx, binding.WorkspaceID, owner, webSession.ID, "disabled-owner", "revoked owner's input")
	assertChannelError(t, err, "resource_not_found")
	engine := manager.NewID()
	if err = store.RegisterEngine(ctx, manager.Engine{ID: engine, HostID: "runtime-fixture", Endpoint: "http://127.0.0.1:9000", Capacity: 2}); err != nil {
		t.Fatal(err)
	}
	want := map[string]string{groupSession: groupInput, webSession.ID: webInput.ID}
	if err = store.DispatchObserved(ctx, func(obs repository.DispatchObservation) {
		if input, ok := want[obs.SessionID]; !ok || obs.EngineID != engine || obs.QueuedInputID == nil || *obs.QueuedInputID != input {
			t.Errorf("unexpected committed assignment: %+v", obs)
		}
		delete(want, obs.SessionID)
	}, nil); err != nil || len(want) != 0 {
		t.Fatalf("both sessions must be assigned in one batch with no active owner, missing=%v: %v", want, err)
	}
}

func TestRuntimeDispatchReportsCandidateFailureAndRetries(t *testing.T) {
	db, mgr, _, workspace, actor, agent, _ := managerFixture(t)
	ctx := t.Context()
	store := mgr.Store.(*repository.Store)
	conversation, err := mgr.CreateConversation(ctx, workspace, actor, manager.CreateConversation{AgentID: agent})
	if err != nil {
		t.Fatal(err)
	}
	create := func(title string) string {
		t.Helper()
		req := manager.CreateSession{ConversationID: conversation.ID, Mode: "task", Title: &title}
		req.Input = &struct {
			Text string `json:"text"`
		}{Text: "queued dispatch fixture"}
		session, _, err := mgr.CreateSession(ctx, workspace, actor, title, req)
		if err != nil {
			t.Fatal(err)
		}
		return session.ID
	}
	blocked, next := create("blocked"), create("next")
	reviewExec(t, db, `CREATE FUNCTION fail_fixture_assignment() RETURNS trigger LANGUAGE plpgsql AS $$
 BEGIN RAISE EXCEPTION 'fixture dispatch failure' USING ERRCODE='P0001'; END $$`)
	reviewExec(t, db, `CREATE TRIGGER fail_fixture_assignment BEFORE UPDATE OF engine_id ON manager_sessions
 FOR EACH ROW WHEN (NEW.title='blocked' AND NEW.engine_id IS NOT NULL) EXECUTE FUNCTION fail_fixture_assignment()`)
	engine := manager.NewID()
	if err = store.RegisterEngine(ctx, manager.Engine{ID: engine, HostID: "runtime-fixture", Endpoint: "http://127.0.0.1:9000", Capacity: 2}); err != nil {
		t.Fatal(err)
	}
	var assigned []string
	var failures []*repository.DispatchFailure
	onAssigned := func(obs repository.DispatchObservation) { assigned = append(assigned, obs.SessionID) }
	onFailure := func(failure *repository.DispatchFailure) { failures = append(failures, failure) }
	if err = store.DispatchObserved(ctx, onAssigned, onFailure); err != nil || len(assigned) != 1 || assigned[0] != next || len(failures) != 1 {
		t.Fatalf("expected the next candidate to commit and one failure, assigned=%v failures=%v err=%v", assigned, failures, err)
	}
	failure := failures[0]
	var postgres *pgconn.PgError
	if failure.Step != "write_assignment" || failure.WorkspaceID != workspace || failure.SessionID != blocked || !errors.As(failure, &postgres) || postgres.Code != "P0001" {
		t.Fatalf("missing failed step or candidate: %+v", failure)
	}
	reviewExec(t, db, `DROP TRIGGER fail_fixture_assignment ON manager_sessions`)
	if err = store.DispatchObserved(ctx, onAssigned, onFailure); err != nil || len(assigned) != 2 || assigned[1] != blocked || len(failures) != 1 {
		t.Fatalf("failed candidate did not retry after the cursor wrapped, assigned=%v failures=%v err=%v", assigned, failures, err)
	}
}

func TestRuntimeDispatchObservationRequiresCommittedAssignment(t *testing.T) {
	db, svc, _, workspace, actor, agent, _ := managerFixture(t)
	ctx := t.Context()
	conv, err := svc.CreateConversation(ctx, workspace, actor, manager.CreateConversation{AgentID: agent})
	if err != nil {
		t.Fatal(err)
	}
	req := manager.CreateSession{ConversationID: conv.ID, Mode: "chat"}
	req.Input = &struct {
		Text string `json:"text"`
	}{Text: "runtime observation fixture"}
	chat, _, err := svc.CreateSession(ctx, workspace, actor, "runtime-assignment-observation", req)
	if err != nil {
		t.Fatal(err)
	}
	store := &repository.Store{DB: db}
	observed := []repository.DispatchObservation{}
	onAssigned := func(value repository.DispatchObservation) {
		var persisted string
		if err := db.QueryRowContext(ctx, `SELECT assignment_id FROM manager_sessions WHERE id=$1`, value.SessionID).Scan(&persisted); err != nil || persisted != value.AssignmentID {
			t.Errorf("observation preceded commit: assignment=%s err=%v", persisted, err)
		}
		observed = append(observed, value)
	}
	if err = store.DispatchObserved(ctx, onAssigned, nil); err != nil || len(observed) != 0 {
		t.Fatalf("without an Engine: observations=%d err=%v", len(observed), err)
	}
	engine := manager.NewID()
	if err = store.RegisterEngine(ctx, manager.Engine{ID: engine, HostID: "runtime-fixture", Endpoint: "http://127.0.0.1:9000", Capacity: 1}); err != nil {
		t.Fatal(err)
	}
	for range 2 {
		if err = store.DispatchObserved(ctx, onAssigned, nil); err != nil {
			t.Fatal(err)
		}
	}
	if len(observed) != 1 {
		t.Fatalf("duplicate or missing assignment observations: %d", len(observed))
	}
	got := observed[0]
	if got.SessionID != chat.ID || got.EngineID != engine || got.QueuedAt == nil || got.QueuedInputID == nil || *got.QueuedInputID != *chat.InitialInputID {
		t.Fatalf("observation lost durable input correlation: %+v", got)
	}
}

func TestRuntimeDispatchDefersMixedQueueCleanupToAssignedEngine(t *testing.T) {
	db, svc, _, workspace, actor, agent, _ := managerFixture(t)
	ctx := t.Context()
	conv, err := svc.CreateConversation(ctx, workspace, actor, manager.CreateConversation{AgentID: agent})
	if err != nil {
		t.Fatal(err)
	}
	chat, _, err := svc.CreateSession(ctx, workspace, actor, "", manager.CreateSession{ConversationID: conv.ID, Mode: "chat"})
	if err != nil {
		t.Fatal(err)
	}
	stale, _, err := svc.SubmitInput(ctx, workspace, actor, chat.ID, "stale", "queued before employee restart")
	if err != nil {
		t.Fatal(err)
	}
	reviewExec(t, db, `UPDATE platform_agents SET enabled=false,admission_epoch=admission_epoch+1 WHERE id=$1`, agent)
	reviewExec(t, db, `UPDATE platform_agents SET enabled=true WHERE id=$1`, agent)
	live, _, err := svc.SubmitInput(ctx, workspace, actor, chat.ID, "live", "queued after employee restart")
	if err != nil {
		t.Fatal(err)
	}
	store := svc.Store.(*repository.Store)
	engine := manager.NewID()
	if err = store.RegisterEngine(ctx, manager.Engine{ID: engine, HostID: "runtime-fixture", Endpoint: "http://127.0.0.1:9000", Capacity: 1}); err != nil {
		t.Fatal(err)
	}
	var observed repository.DispatchObservation
	if err = store.DispatchObserved(ctx, func(value repository.DispatchObservation) { observed = value }, nil); err != nil {
		t.Fatal(err)
	}
	if observed.EngineID != engine || observed.SessionID != chat.ID || observed.QueuedInputID == nil || *observed.QueuedInputID != live.ID {
		t.Fatalf("dispatch did not select the live input: %+v", observed)
	}
	var status string
	var reason sql.NullString
	if err = db.QueryRow(`SELECT status,rejection_reason FROM manager_inputs WHERE id=$1`, stale.ID).Scan(&status, &reason); err != nil || status != "queued" || reason.Valid {
		t.Fatalf("manager settled an assigned queue: status=%s reason=%v err=%v", status, reason, err)
	}
}
