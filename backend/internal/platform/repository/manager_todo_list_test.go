package repository

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	cliserver "github.com/unrealm-ai/kikoteam/backend/cli/server"
	mr "github.com/unrealm-ai/kikoteam/backend/internal/manager/repository"
	manager "github.com/unrealm-ai/kikoteam/backend/internal/manager/service"
)

func TestPlannedTodoListCLIOnlyListsAuthorizedActiveTodos(t *testing.T) {
	db, m, d, scope := plannedFixture(t)
	ctx := t.Context()
	makeTodo := func(title string) manager.PlannedTask {
		t.Helper()
		out, err := d.Call(ctx, scope, "create_todo", manager.DelegationArgs{Title: &title, Instruction: "private brief " + title})
		if err != nil {
			t.Fatal(err)
		}
		return out.(manager.PlannedTask)
	}
	first, second := makeTodo("待办一"), makeTodo("待办二")
	started := makeTodo("已启动")
	if _, err := d.Call(ctx, scope, "start_todo", manager.DelegationArgs{TaskID: started.TaskID, ExpectedVersion: 1}); err != nil {
		t.Fatal(err)
	}
	canceled := makeTodo("已取消")
	if _, err := d.Call(ctx, scope, "cancel_todo", manager.DelegationArgs{TaskID: canceled.TaskID, ExpectedVersion: 1}); err != nil {
		t.Fatal(err)
	}
	archived := makeTodo("已归档")
	if _, err := m.ControlSession(ctx, scope.WorkspaceID, scope.ActorID, archived.SessionID, true); err != nil {
		t.Fatal(err)
	}

	d.Secret = strings.Repeat("t", 32)
	id := scope.Identity
	id.InputID = scope.InputID
	store := &mr.Store{DB: db}
	h := http.NewServeMux()
	(&cliserver.Server{Secret: d.Secret, Engines: store, Delegation: d}).Routes(h)
	type page struct {
		Items []struct {
			TaskID  string `json:"task_id"`
			Title   string `json:"title"`
			State   string `json:"planning_state"`
			Version string `json:"planning_version"`
		} `json:"items"`
		NextCursor string `json:"next_cursor"`
	}
	call := func(args string, want int) page {
		t.Helper()
		token := cliserver.EncodeGrant(d.Secret, cliserver.Grant{Identity: id, Scopes: []string{cliserver.ScopeTodo}, Mode: "chat", Until: time.Now().Add(time.Minute).Unix()})
		req := httptest.NewRequest("POST", "/api/internal/v1/kiko-cli/todo/list", strings.NewReader(args))
		req.Header.Set("Authorization", "Bearer "+token)
		req.Header.Set("Content-Type", "application/json")
		out := httptest.NewRecorder()
		h.ServeHTTP(out, req)
		var value page
		if out.Code != want || json.Unmarshal(out.Body.Bytes(), &value) != nil || strings.Contains(out.Body.String(), "private brief") {
			t.Fatal(out.Code, out.Body.String())
		}
		return value
	}
	p := call(`{"limit":1}`, 200)
	if len(p.Items) != 1 || p.Items[0].TaskID != second.TaskID || p.NextCursor == "" {
		t.Fatalf("bad first page: %+v", p)
	}
	cursor, err := json.Marshal(p.NextCursor)
	if err != nil {
		t.Fatal(err)
	}
	args := `{"cursor":` + string(cursor) + `}`
	next := call(args, 200)
	if len(next.Items) != 1 || next.Items[0].TaskID != first.TaskID || next.Items[0].Title != "待办一" || next.Items[0].State != "planned" || next.Items[0].Version != "1" || next.NextCursor != "" {
		t.Fatalf("bad second page: %+v", next)
	}
	if _, err = d.CallAuthorizedModel(ctx, scope, "list_sessions", manager.DelegationArgs{Cursor: p.NextCursor}); err == nil {
		t.Fatal("reused a todo cursor for a different list")
	}
	call(`{"task_id":"`+started.TaskID+`"}`, 400)
	if scopes := cliserver.ResolveScopes(manager.HarnessConfig{Mode: "chat", ReportOnly: true}, false); len(scopes) != 0 {
		t.Fatalf("report turn received CLI grants: %v", scopes)
	}
	var inputs int
	if err := db.QueryRowContext(ctx, `SELECT count(*) FROM manager_inputs WHERE session_id IN ($1,$2)`, first.SessionID, second.SessionID).Scan(&inputs); err != nil || inputs != 0 {
		t.Fatalf("listing generated execution inputs: %d (%v)", inputs, err)
	}
}
