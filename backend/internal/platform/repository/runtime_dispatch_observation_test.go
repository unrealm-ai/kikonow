package repository

import (
	"database/sql"
	"testing"

	repository "github.com/unrealm-ai/kikoteam/backend/internal/manager/repository"
	manager "github.com/unrealm-ai/kikoteam/backend/internal/manager/service"
)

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
	if err = store.DispatchObserved(ctx, onAssigned); err != nil || len(observed) != 0 {
		t.Fatalf("without an Engine: observations=%d err=%v", len(observed), err)
	}
	engine := manager.NewID()
	if err = store.RegisterEngine(ctx, manager.Engine{ID: engine, HostID: "runtime-fixture", Endpoint: "http://127.0.0.1:9000", Capacity: 1}); err != nil {
		t.Fatal(err)
	}
	for range 2 {
		if err = store.DispatchObserved(ctx, onAssigned); err != nil {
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
	if err = store.DispatchObserved(ctx, func(value repository.DispatchObservation) { observed = value }); err != nil {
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
