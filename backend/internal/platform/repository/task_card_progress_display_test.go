package repository

import (
	"encoding/json"
	"net/http/httptest"
	"slices"
	"testing"

	managerrepo "github.com/unrealm-ai/kikoteam/backend/internal/manager/repository"
	manager "github.com/unrealm-ai/kikoteam/backend/internal/manager/service"
)

func TestTaskCardTerminalStepsThroughReadAPI(t *testing.T) {
	db, m, mux, w, actor, agent, cookie := managerFixture(t)
	ctx := t.Context()
	conv, err := m.ResolveWebConversation(ctx, w, actor, agent)
	if err != nil {
		t.Fatal(err)
	}
	chat, _, err := m.CreateSession(ctx, w, actor, "", manager.CreateSession{ConversationID: conv.ID, Mode: "chat"})
	if err != nil {
		t.Fatal(err)
	}
	input, _, err := m.SubmitInput(ctx, w, actor, chat.ID, "plan", "Check and deliver the plan.")
	if err != nil {
		t.Fatal(err)
	}
	store := m.Store.(*managerrepo.Store)
	identity, _ := startHistoryTestTask(t, store, w, chat.ID, input.ID)
	scope := manager.WorkScope{Identity: identity.DelegationIdentity, InputID: input.ID}
	work := func(op string, args manager.WorkArguments) json.RawMessage {
		t.Helper()
		v, err := store.WorkTool(ctx, scope, op, args)
		if err != nil {
			t.Fatal(err)
		}
		raw, err := json.Marshal(v)
		if err != nil {
			t.Fatal(err)
		}
		return raw
	}
	makeCard := func(title string, review bool) string {
		t.Helper()
		var receipt struct {
			TaskID string `json:"task_id"`
		}
		raw := work("create_task", manager.WorkArguments{Title: title, Goal: title, RequestKey: title, NeedsAcceptance: review})
		if err := json.Unmarshal(raw, &receipt); err != nil || receipt.TaskID == "" {
			t.Fatal(string(raw), err)
		}
		return receipt.TaskID
	}
	base := "/api/v1/workspaces/" + w
	get := func(path string, result any) {
		t.Helper()
		req := httptest.NewRequest("GET", base+path, nil)
		req.Header.Set("Cookie", cookie)
		res := httptest.NewRecorder()
		mux.ServeHTTP(res, req)
		if res.Code != 200 || json.Unmarshal(res.Body.Bytes(), result) != nil {
			t.Fatalf("GET %s: %d %s", path, res.Code, res.Body.String())
		}
	}
	check := func(card manager.Task, state string, want []string) {
		t.Helper()
		if card.Card == nil || card.Card.State != state {
			t.Fatalf("expected card state %q, got %#v", state, card.Card)
		}
		for _, progress := range []*manager.ReportedProgress{card.Card.Progress, card.ReportedProgress} {
			var got []string
			if progress != nil {
				for _, step := range progress.Steps {
					got = append(got, step.Status)
				}
			}
			if !slices.Equal(got, want) {
				t.Fatalf("state %s steps %v, want %v", state, got, want)
			}
		}
	}
	original := []string{"pending", "in_progress", "done", "skipped"}
	finished := []string{"finished", "finished", "done", "skipped"}
	update := func(id string) {
		t.Helper()
		var steps []manager.ProgressStep
		for _, status := range original {
			steps = append(steps, manager.ProgressStep{ID: status, Label: status, Status: status})
		}
		request := manager.ProgressUpdate{TaskID: id, BaseVersion: "0", Summary: "Progress", Steps: &steps}
		steps[0].Status = "finished"
		if _, err := store.UpdateTaskProgress(ctx, scope, request); err == nil {
			t.Fatal("finished was accepted as a model step")
		}
		steps[0].Status = "pending"
		if _, err := store.UpdateTaskProgress(ctx, scope, request); err != nil {
			t.Fatal(err)
		}
	}
	delivered := makeCard("Delivery", true)
	update(delivered)
	path := "/tasks/" + delivered
	var detail manager.TaskDetail
	get(path, &detail)
	check(detail.Task, "working", original)
	work("finish_task", manager.WorkArguments{TaskID: delivered, Result: "Reviewed."})
	get(path, &detail)
	check(detail.Task, "review", original)
	if err := store.DecideCard(ctx, w, actor, delivered, 1, "delivered"); err != nil {
		t.Fatal(err)
	}
	get(path, &detail)
	check(detail.Task, "delivered", finished)
	var list manager.Page[manager.Task]
	get("/tasks?cards_only=true&q=Delivery", &list)
	if len(list.Items) != 1 || list.Items[0].TaskID != delivered {
		t.Fatalf("unexpected task list: %v", list.Items)
	}
	check(list.Items[0], "delivered", finished)
	var version int64
	if err := db.QueryRow(`SELECT event->>'card_version' FROM manager_session_events WHERE session_id=$1
 AND event->>'type'='task.card_updated' AND event->>'task_id'=$2 ORDER BY seq DESC LIMIT 1`, chat.ID, delivered).Scan(&version); err != nil || version != detail.Card.Version {
		t.Fatalf("card change event version %d, detail version %d: %v", version, detail.Card.Version, err)
	}
	var stored string
	if err := db.QueryRow(`SELECT progress->'steps'->1->>'status' FROM manager_task_card_editions WHERE task_id=$1`, delivered).Scan(&stored); err != nil || stored != "in_progress" {
		t.Fatalf("persisted status %q: %v", stored, err)
	}
	work("supplement_card", manager.WorkArguments{TaskID: delivered, Changes: "Check another period."})
	detail = manager.TaskDetail{}
	get(path, &detail)
	check(detail.Task, "working", nil)
	if detail.Card.Edition != 2 {
		t.Fatal(detail.Card.Edition)
	}
	update(delivered)
	get(path, &detail)
	check(detail.Task, "working", original)

	for _, title := range []string{"Has plan", "No plan"} {
		id := makeCard(title, false)
		var want []string
		if title == "Has plan" {
			update(id)
			want = finished
		}
		if err := store.DecideCard(ctx, w, actor, id, 1, "stopped"); err != nil {
			t.Fatal(err)
		}
		var result manager.TaskDetail
		get("/tasks/"+id, &result)
		check(result.Task, "stopped", want)
	}
}
