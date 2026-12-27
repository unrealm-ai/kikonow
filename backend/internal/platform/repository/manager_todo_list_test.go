package repository

import (
	"encoding/json"
	mr "github.com/unrealm-ai/kikonow/backend/internal/manager/repository"
	manager "github.com/unrealm-ai/kikonow/backend/internal/manager/service"
	"strings"
	"testing"
)

func plannedCardChat(t *testing.T) (*mr.Store, *manager.Service, *manager.Delegation, manager.DelegationScope) {
	t.Helper()
	_, m, _, workspace, actor, agent, _ := managerFixture(t)
	store := m.Store.(*mr.Store)
	work := audienceChat(t, m, store, workspace, actor, agent)
	scope, err := store.DelegationSource(t.Context(), work.Identity)
	if err != nil {
		t.Fatal(err)
	}
	return store, m, &manager.Delegation{Store: store, Manager: m}, scope
}

func TestUnifiedPlannedCardListOnlyActiveTodos(t *testing.T) {
	store, m, d, scope := plannedCardChat(t)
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

	work := manager.WorkScope{Identity: scope.Identity, InputID: scope.InputID}
	page := func(before string) ([]map[string]any, string) {
		t.Helper()
		result, err := store.WorkTool(ctx, work, "list_task_cards", manager.WorkArguments{BusinessState: "planned", BeforeTaskID: before, Limit: 1})
		if err != nil {
			t.Fatal(err)
		}
		raw, err := json.Marshal(result)
		if err != nil || strings.Contains(string(raw), "private brief") {
			t.Fatal(string(raw), err)
		}
		data := result.(map[string]any)
		return data["items"].([]map[string]any), data["next_before_task_id"].(string)
	}
	items, next := page("")
	if len(items) != 1 || items[0]["task_id"] != second.TaskID || next != second.TaskID {
		t.Fatal(items, next)
	}
	items, next = page(next)
	if len(items) != 1 || items[0]["task_id"] != first.TaskID || items[0]["title"] != "待办一" || items[0]["planning_state"] != "planned" || items[0]["planning_version"] != "1" || next != "" {
		t.Fatal(items, next)
	}
	var inputs int
	if err := store.DB.QueryRowContext(ctx, `SELECT count(*) FROM manager_inputs WHERE session_id IN ($1,$2)`, first.SessionID, second.SessionID).Scan(&inputs); err != nil || inputs != 0 {
		t.Fatalf("listing generated execution inputs: %d (%v)", inputs, err)
	}
}

func TestUnifiedPlannedCardLifecycle(t *testing.T) {
	store, _, d, scope := plannedCardChat(t)
	ctx := t.Context()
	work := manager.WorkScope{Identity: scope.Identity, InputID: scope.InputID}
	call := func(op string, arg manager.WorkArguments) any {
		t.Helper()
		v, err := store.WorkTool(ctx, work, op, arg)
		if err != nil {
			t.Fatal(op, err)
		}
		return v
	}
	create := manager.WorkArguments{DeferStart: true, RequestKey: "inventory", Title: "核对库存", Goal: "只读原表"}
	var receipt struct {
		TaskID     string `json:"task_id"`
		State      string `json:"planning_state"`
		Version    string `json:"planning_version"`
		Background bool   `json:"background"`
	}
	first := call("create_task", create).(json.RawMessage)
	if err := json.Unmarshal(first, &receipt); err != nil || receipt.TaskID == "" || receipt.State != "planned" || receipt.Version != "1" || receipt.Background {
		t.Fatal(string(first), err)
	}
	if retry := call("create_task", create).(json.RawMessage); string(first) != string(retry) {
		t.Fatal("creation retry", string(retry))
	}
	id := receipt.TaskID
	create.DeferStart = false
	if _, err := store.WorkTool(ctx, work, "create_task", create); err == nil {
		t.Fatal("changed start mode on retry")
	}
	plan := call("get_card", manager.WorkArguments{TaskID: id}).(manager.PlannedTask)
	if plan.InitialInputID != nil || plan.Instruction != create.Goal || plan.Version != 1 {
		t.Fatal(plan)
	}
	if _, err := d.Call(ctx, scope, "start_sub_session", manager.DelegationArgs{TaskID: id, Instruction: "替换要求"}); err == nil {
		t.Fatal("planned task started with replacement instructions")
	}
	supplement := manager.WorkArguments{TaskID: id, Changes: "按仓库分组", ExpectedVersion: 1}
	for range 2 {
		updated := call("supplement_card", supplement).(manager.PlannedTask)
		if updated.Instruction != "只读原表\n按仓库分组" || updated.Version != 2 || updated.InitialInputID != nil || updated.SessionID != plan.SessionID {
			t.Fatal(updated)
		}
	}
	start := manager.DelegationArgs{TaskID: id, ExpectedVersion: 1}
	if _, err := d.Call(ctx, scope, "start_sub_session", start); err == nil {
		t.Fatal("started a stale version")
	}
	if _, err := store.WorkTool(ctx, work, "stop_card", manager.WorkArguments{TaskID: id, ExpectedVersion: 1}); err == nil {
		t.Fatal("canceled a stale version")
	}
	start.ExpectedVersion = 2
	for _, again := range []bool{false, true} {
		result, err := d.Call(ctx, scope, "start_sub_session", start)
		if err != nil {
			t.Fatal(err)
		}
		v := result.(map[string]any)
		if v["sub_session_id"] != plan.SessionID || v["already_started"] != again {
			t.Fatal(v)
		}
	}
	if _, err := store.WorkTool(ctx, work, "stop_card", manager.WorkArguments{TaskID: id, ExpectedVersion: 2}); err == nil {
		t.Fatal("canceling a stale todo stopped a running card")
	}
	var count int
	var brief string
	if err := store.DB.QueryRowContext(ctx, `SELECT count(*),COALESCE(max(text),'') FROM manager_inputs WHERE session_id=$1`, plan.SessionID).Scan(&count, &brief); err != nil || count != 1 || brief != "只读原表\n按仓库分组" {
		t.Fatal(count, brief, err)
	}
}

func TestUnifiedPlannedCardFilesAndAudience(t *testing.T) {
	store, m, d, scope := plannedCardChat(t)
	ctx := t.Context()
	work := manager.WorkScope{Identity: scope.Identity, InputID: scope.InputID}
	db := store.DB
	a, b := manager.NewID(), manager.NewID()
	files := []manager.FileRef{{Kind: manager.FileInput, ID: a}, {Kind: manager.FileInput, ID: b}}
	create := manager.WorkArguments{Title: "核对", Goal: "私密目标", RequestKey: "audit", DeferStart: true, Files: files[:1]}
	if _, err := store.WorkTool(ctx, work, "create_task", create); err == nil {
		t.Fatal("ungranted attachment accepted")
	}
	raw, err := json.Marshal([]manager.Attachment{{ID: a, Name: "first.csv", Status: "ready"}, {ID: b, Name: "second.csv", Status: "ready"}})
	if err != nil {
		t.Fatal(err)
	}
	reviewExec(t, db, `UPDATE manager_inputs SET attachments=$2 WHERE id=$1`, scope.InputID, raw)
	result, err := store.WorkTool(ctx, work, "create_task", create)
	if err != nil {
		t.Fatal(err)
	}
	var card struct {
		ID string `json:"task_id"`
	}
	if err = json.Unmarshal(result.(json.RawMessage), &card); err != nil {
		t.Fatal(err)
	}
	updated, err := store.WorkTool(ctx, work, "supplement_card", manager.WorkArguments{TaskID: card.ID, ExpectedVersion: 1, Files: files})
	if err != nil {
		t.Fatal(err)
	}
	plan := updated.(manager.PlannedTask)
	if len(plan.Attachments) != 2 || plan.Attachments[0].ID != a || plan.Attachments[1].ID != b || plan.Instruction != create.Goal || plan.InitialInputID != nil {
		t.Fatal(plan)
	}
	follower := manager.NewID()
	reviewExec(t, db, `INSERT INTO platform_accounts(id,email,name) VALUES($1,'follower@plans.test','同事')`, follower)
	reviewExec(t, db, `INSERT INTO platform_members(workspace_id,user_id,role) VALUES($1,$2,'member')`, scope.WorkspaceID, follower)
	peer := audienceChat(t, m, store, scope.WorkspaceID, follower, scope.AgentID)
	query := manager.WorkArguments{TaskID: card.ID}
	if _, err = store.WorkTool(ctx, peer, "get_card", query); err == nil {
		t.Fatal("unshared plan was visible")
	}
	detail, err := m.GetTask(ctx, scope.WorkspaceID, scope.ActorID, card.ID)
	if err != nil {
		t.Fatal(err)
	}
	if err = m.ChangeCardFollower(ctx, scope.WorkspaceID, scope.ActorID, card.ID, manager.CardFollowerChange{Kind: "user", ID: follower, Version: detail.Card.Version}); err != nil {
		t.Fatal(err)
	}
	shared, err := store.WorkTool(ctx, peer, "get_card", query)
	if err != nil {
		t.Fatal(err)
	}
	text := string(shared.(json.RawMessage))
	if strings.Contains(text, create.Goal) || strings.Contains(text, a) || !strings.Contains(text, `"can_manage": false`) {
		t.Fatal(text)
	}
	for _, op := range []string{"supplement_card", "stop_card"} {
		if _, err = store.WorkTool(ctx, peer, op, manager.WorkArguments{TaskID: card.ID, ExpectedVersion: 2, Changes: "改要求"}); err == nil {
			t.Fatal("follower modified plan", op)
		}
	}
	for range 2 {
		v, e := store.WorkTool(ctx, work, "stop_card", manager.WorkArguments{TaskID: card.ID, ExpectedVersion: 2})
		if e != nil || v.(manager.PlannedTask).State != "canceled" {
			t.Fatal(v, e)
		}
	}
	if _, err = d.Call(ctx, scope, "start_sub_session", manager.DelegationArgs{TaskID: card.ID, ExpectedVersion: 3}); err == nil {
		t.Fatal("started a canceled plan")
	}
}

func TestUnifiedPlannedCardChannelGroup(t *testing.T) {
	db, m, store, w, _, _, binding := channelManagerFixture(t)
	ctx := t.Context()
	in := inboundFixture(binding, "save-plan", "owner")
	in.ChatType, in.ExternalChatID, in.BotMentioned = "group", "plans", true
	receipt, err := store.ReceiveChannel(ctx, in)
	if err != nil {
		t.Fatal(err)
	}
	if err = store.ProcessChannelInbox(ctx, m); err != nil {
		t.Fatal(err)
	}
	var chat, input string
	if err = db.QueryRow(`SELECT i.session_id,i.id FROM manager_channel_inbox n JOIN manager_inputs i ON i.id=n.input_id WHERE n.id=$1`, receipt.ID).Scan(&chat, &input); err != nil {
		t.Fatal(err)
	}
	ident, _ := startHistoryTestTask(t, store, w, chat, input)
	scope, err := store.DelegationSource(ctx, ident.DelegationIdentity)
	if err != nil {
		t.Fatal(err)
	}
	work := manager.WorkScope{Identity: scope.Identity, InputID: input}
	out, err := store.WorkTool(ctx, work, "create_task", manager.WorkArguments{Title: "盘点", Goal: "按仓库核对", RequestKey: "group-plan", DeferStart: true})
	if err != nil {
		t.Fatal(err)
	}
	var card struct {
		ID string `json:"task_id"`
	}
	if err = json.Unmarshal(out.(json.RawMessage), &card); err != nil {
		t.Fatal(err)
	}
	out, err = store.WorkTool(ctx, work, "get_card", manager.WorkArguments{TaskID: card.ID})
	if err != nil {
		t.Fatal(err)
	}
	var view struct {
		Version string `json:"planning_version"`
		Manage  bool   `json:"can_manage"`
	}
	if err = json.Unmarshal(out.(json.RawMessage), &view); err != nil || view.Version != "1" || !view.Manage || strings.Contains(string(out.(json.RawMessage)), "按仓库核对") {
		t.Fatal(view, err)
	}
	d := manager.Delegation{Store: store, Manager: m}
	if _, err = d.Call(ctx, scope, "start_sub_session", manager.DelegationArgs{TaskID: card.ID, ExpectedVersion: 1}); err != nil {
		t.Fatal(err)
	}
	var admitted bool
	if err = db.QueryRow(`SELECT manager_runtime_input_admission_allowed(s.initial_input_id) FROM manager_sessions s WHERE s.task_id=$1`, card.ID).Scan(&admitted); err != nil || !admitted {
		t.Fatal(admitted, err)
	}
}
