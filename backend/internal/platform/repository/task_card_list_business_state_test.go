package repository

import (
	"bytes"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"reflect"
	"sort"
	"strings"
	"testing"

	"github.com/unrealm-ai/kikonow/backend/internal/manager/mcp/workitems"
	manager "github.com/unrealm-ai/kikonow/backend/internal/manager/service"
)

// Exercise the real signed MCP catalogue and repository against PostgreSQL.
// The explicit state fixtures use the same durable facts as normal transitions.
func TestTaskCardListBusinessStatesMCP(t *testing.T) {
	store, m, d, scope := plannedCardChat(t)
	ctx, db := t.Context(), store.DB
	check := func(err error) {
		t.Helper()
		if err != nil {
			t.Fatal(err)
		}
	}
	owner := manager.WorkScope{Identity: scope.Identity, InputID: scope.InputID}
	ids := map[string][]string{}
	makeCard := func(label string) string {
		t.Helper()
		v, err := store.WorkTool(ctx, owner, "create_task", manager.WorkArguments{
			RequestKey: label, Title: "Needle " + label, Goal: "PRIVATE-BRIEF:" + label,
		})
		check(err)
		var card struct {
			TaskID string `json:"task_id"`
		}
		check(json.Unmarshal(v.(json.RawMessage), &card))
		if !manager.ValidID(card.TaskID) {
			t.Fatal(card)
		}
		return card.TaskID
	}
	todo := func(label string) manager.PlannedTask {
		t.Helper()
		title := "Needle " + label
		v, err := d.Call(ctx, scope, "create_todo", manager.DelegationArgs{Title: &title, Instruction: "PRIVATE-BRIEF:" + label})
		check(err)
		return v.(manager.PlannedTask)
	}
	start := func(p manager.PlannedTask) {
		t.Helper()
		_, err := d.Call(ctx, scope, "start_todo", manager.DelegationArgs{TaskID: p.TaskID, ExpectedVersion: p.Version})
		check(err)
	}
	remember := func(state, id string) { ids[state] = append(ids[state], id) }

	planned := todo("planned")
	remember("planned", planned.TaskID)
	archived := todo("archived")
	_, err := m.ControlSession(ctx, scope.WorkspaceID, scope.ActorID, archived.SessionID, true)
	check(err)
	for i := range 51 {
		remember("working", makeCard(fmt.Sprintf("working-%02d", i)))
	}
	completed := makeCard("completed")
	reviewExec(t, db, "UPDATE manager_task_card_editions SET state='delivered',result='done' WHERE task_id=$1", completed)
	remember("completed", completed)
	review := makeCard("review")
	reviewExec(t, db, "UPDATE manager_task_card_editions SET state='review',result='pending review' WHERE task_id=$1", review)
	remember("review", review)
	blocked := todo("blocked")
	start(blocked)
	reviewExec(t, db, "UPDATE manager_sessions SET background_process_count=NULL WHERE id=$1", blocked.SessionID)
	remember("blocked", blocked.TaskID)
	stopping := todo("stopping")
	start(stopping)
	reviewExec(t, db, "UPDATE manager_sessions SET stop_revision=stop_revision+1 WHERE id=$1", stopping.SessionID)
	reviewExec(t, db, "UPDATE manager_task_card_editions SET state='stopped' WHERE task_id=$1", stopping.TaskID)
	remember("stopping", stopping.TaskID)
	canceled := todo("canceled")
	_, err = d.Call(ctx, scope, "cancel_todo", manager.DelegationArgs{TaskID: canceled.TaskID, ExpectedVersion: canceled.Version})
	check(err)
	remember("canceled", canceled.TaskID)
	// Install a pending card confirmation last so setup does not reuse a
	// terminal tool batch or create two human requests for the same turn.
	confirmation := makeCard("confirmation")
	var turn string
	check(db.QueryRowContext(ctx, "SELECT active_turn_id FROM manager_sessions WHERE id=$1", scope.Identity.SessionID).Scan(&turn))
	reviewExec(t, db, `INSERT INTO manager_human_requests(id,workspace_id,agent_id,session_id,turn_id,input_id,authority_input_id,recipient,question,rules_version,stop_revision,state,fenced_at,card_task_id,card_edition)
 VALUES($1,$2,$3,$4,$5,$6,$6,'{}','{"question":"confirm?","answer_type":"decision"}',1,0,'pending',now(),$7,1)`,
		manager.NewID(), scope.WorkspaceID, scope.AgentID, scope.Identity.SessionID, turn, scope.InputID, confirmation)
	remember("confirmation", confirmation)

	// Another workspace member with the same employee does not inherit private
	// task-card visibility. Also create a same-title unrelated private card.
	peerID := manager.NewID()
	reviewExec(t, db, "INSERT INTO platform_accounts(id,email,name) VALUES($1,'list-peer@cards.test','peer')", peerID)
	reviewExec(t, db, "INSERT INTO platform_members(workspace_id,user_id,role) VALUES($1,$2,'member')", scope.WorkspaceID, peerID)
	peer := audienceChat(t, m, store, scope.WorkspaceID, peerID, scope.AgentID)
	v, err := store.WorkTool(ctx, peer, "create_task", manager.WorkArguments{RequestKey: "peer-only", Title: "Needle peer-only", Goal: "peer private"})
	check(err)
	var other struct {
		TaskID string `json:"task_id"`
	}
	check(json.Unmarshal(v.(json.RawMessage), &other))

	secret := strings.Repeat("s", 40)
	mux := http.NewServeMux()
	check(workitems.Register(mux, store, secret))
	type item struct {
		TaskID          string `json:"task_id"`
		BusinessState   string `json:"business_state"`
		PlanningState   string `json:"planning_state"`
		PlanningVersion string `json:"planning_version"`
	}
	type list struct {
		Items []item `json:"items"`
		Next  string `json:"next_before_task_id"`
	}
	type response struct {
		Error  json.RawMessage `json:"error"`
		Result struct {
			IsError    bool            `json:"isError"`
			Structured json.RawMessage `json:"structuredContent"`
			Tools      []struct {
				Name        string         `json:"name"`
				InputSchema map[string]any `json:"inputSchema"`
			} `json:"tools"`
		} `json:"result"`
	}
	call := func(work manager.WorkScope, method string, params any) response {
		t.Helper()
		token, err := manager.SignWorkTool(secret, "mcp-task-cards", work.InputID, work.Identity)
		check(err)
		body, err := json.Marshal(map[string]any{"jsonrpc": "2.0", "id": 1, "method": method, "params": params})
		check(err)
		req := httptest.NewRequest(http.MethodPost, "/mcp/work-items/task-cards", bytes.NewReader(body))
		req.Header.Set("Authorization", "Bearer "+token)
		req.Header.Set(manager.WorkInputHeader, work.InputID)
		req.Header.Set("Content-Type", "application/json")
		req.Header.Set("Accept", "application/json, text/event-stream")
		w := httptest.NewRecorder()
		mux.ServeHTTP(w, req)
		if w.Code != http.StatusOK {
			t.Fatal(w.Code, w.Body.String())
		}
		var out response
		check(json.Unmarshal(w.Body.Bytes(), &out))
		if strings.Contains(w.Body.String(), "PRIVATE-BRIEF") || strings.Contains(w.Body.String(), "peer private") {
			t.Fatal("list leaked instructions", w.Body.String())
		}
		return out
	}
	listCall := func(work manager.WorkScope, args map[string]any, wantError bool) list {
		t.Helper()
		out := call(work, "tools/call", map[string]any{"name": "task_card_list", "arguments": args})
		failed := out.Result.IsError || len(out.Error) > 0
		if failed != wantError {
			t.Fatal(args, out.Result.IsError, string(out.Error), string(out.Result.Structured))
		}
		var page list
		if !failed {
			check(json.Unmarshal(out.Result.Structured, &page))
		}
		return page
	}
	inventory := call(owner, "tools/list", map[string]any{}).Result.Tools
	states := []string{"all", "unfinished", "planned", "working", "confirmation", "review", "blocked", "stopping", "completed", "canceled"}
	found := false
	for _, tool := range inventory {
		if tool.Name != "task_card_list" {
			continue
		}
		found = true
		props := tool.InputSchema["properties"].(map[string]any)
		names := make([]string, 0, len(props))
		for name := range props {
			names = append(names, name)
		}
		sort.Strings(names)
		if !reflect.DeepEqual(names, []string{"before_task_id", "business_state", "limit", "project_id", "q"}) ||
			props["business_state"].(map[string]any)["default"] != "unfinished" ||
			props["limit"].(map[string]any)["default"] != float64(20) {
			t.Fatal("MCP contract", tool.InputSchema)
		}
		var enum []string
		for _, state := range props["business_state"].(map[string]any)["enum"].([]any) {
			enum = append(enum, state.(string))
		}
		if !reflect.DeepEqual(enum, states) {
			t.Fatal(enum)
		}
	}
	if !found {
		t.Fatal("list tool absent")
	}

	// Verify the eight precise state filters against independent fixture IDs.
	wantUnfinished := []string{}
	wantAll := []string{archived.TaskID}
	assertItems := func(p list, want []string, state string) {
		t.Helper()
		got := []string{}
		for _, it := range p.Items {
			got = append(got, it.TaskID)
			if state != "" && it.BusinessState != state {
				t.Fatal(state, it)
			}
			if it.PlanningState == "" || it.PlanningVersion == "" {
				t.Fatal("lost planning facts", it)
			}
		}
		sort.Strings(got)
		expected := append([]string{}, want...)
		sort.Strings(expected)
		if !reflect.DeepEqual(got, expected) || p.Next != "" {
			t.Fatal(state, got, expected, p.Next)
		}
	}
	collect := func(args map[string]any, size int) list {
		t.Helper()
		all := listCall(owner, args, false)
		page := all
		for page.Next != "" {
			if len(page.Items) != size || page.Next != page.Items[size-1].TaskID {
				t.Fatal("incorrect page or cursor", page)
			}
			args["before_task_id"] = page.Next
			page = listCall(owner, args, false)
			all.Items = append(all.Items, page.Items...)
			if len(all.Items) > 100 {
				t.Fatal("cursor repeated")
			}
		}
		all.Next = ""
		return all
	}
	for _, state := range states[2:] {
		page := collect(map[string]any{"q": "nEeDlE", "business_state": state, "limit": 50}, 50)
		want := ids[state]
		if state == "stopping" {
			// The prior state projection classifies a stopped, archived plan
			// as stopping; explicit status and all must preserve this fact.
			want = append(append([]string{}, want...), archived.TaskID)
		}
		assertItems(page, want, state)
		wantAll = append(wantAll, ids[state]...)
		if state != "completed" && state != "canceled" {
			wantUnfinished = append(wantUnfinished, ids[state]...)
		}
	}
	all := collect(map[string]any{"business_state": "all", "limit": 50}, 50)
	assertItems(all, wantAll, "")
	explicit := collect(map[string]any{"business_state": "unfinished", "limit": 50}, 50)
	assertItems(explicit, wantUnfinished, "")
	// Newest terminal cards must be skipped before the page limit. Default 20,
	// cursor exactly the final visible item, no omissions or duplicate IDs.
	assertItems(collect(map[string]any{}, 20), wantUnfinished, "")
	assertItems(listCall(owner, map[string]any{"q": "no match"}, false), nil, "")
	for _, bad := range []map[string]any{
		{"planning_state": "planned"}, {"business_state": "started"}, {"business_state": "unknown"},
		{"limit": 51}, {"limit": 0}, {"before_task_id": "not-uuid"}, {"q": strings.Repeat("x", 201)},
		{"before_task_id": other.TaskID},
	} {
		listCall(owner, bad, true)
	}
	assertItems(listCall(peer, map[string]any{"business_state": "all"}, false), []string{other.TaskID}, "working")
	listCall(peer, map[string]any{"business_state": "all", "before_task_id": planned.TaskID}, true)
	// Planned list still returns the exact authoritative version for a start.
	page := listCall(owner, map[string]any{"business_state": "planned"}, false)
	if len(page.Items) != 1 || page.Items[0].PlanningState != "planned" || page.Items[0].PlanningVersion != "1" {
		t.Fatal(page)
	}
	start(planned)
	assertItems(listCall(owner, map[string]any{"business_state": "planned"}, false), nil, "planned")
}
