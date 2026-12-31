package repository

import (
	"encoding/json"
	"errors"
	"strings"
	"testing"

	managerrepo "github.com/unrealm-ai/kikonow/backend/internal/manager/repository"
	manager "github.com/unrealm-ai/kikonow/backend/internal/manager/service"
)

func TestUnifiedCardSupplementKeepsRequirements(t *testing.T) {
	for _, tc := range []struct {
		name, state string
		background  bool
		changes     string
		files       []manager.Deliverable
		wantEdition int
		wantFiles   string
	}{
		{"inline_after_submit", "review", false, "从 10 秒改成 15 秒", nil, 2, `["video/mp4"]`},
		{"background_after_submit", "delivered", true, "从 10 秒改成 15 秒", []manager.Deliverable{{Filename: "final.mp4"}}, 2, `["final.mp4"]`},
		{"inline_clear_files", "working", false, "", []manager.Deliverable{}, 1, `[]`},
		{"background_metadata_only", "working", true, "", []manager.Deliverable{{Filename: "final.mp4"}}, 1, `["final.mp4"]`},
	} {
		t.Run(tc.name, func(t *testing.T) {
			db, m, _, w, owner, agent, _ := managerFixture(t)
			ctx := t.Context()
			check := func(err error) {
				t.Helper()
				if err != nil {
					t.Fatal(err)
				}
			}
			conv, err := m.ResolveWebConversation(ctx, w, owner, agent)
			check(err)
			chat, _, err := m.CreateSession(ctx, w, owner, "supplement-origin", manager.CreateSession{ConversationID: conv.ID, Mode: "chat", Input: &struct {
				Text string `json:"text"`
			}{Text: "制作十秒短片，再按补充继续"}})
			check(err)
			store := m.Store.(*managerrepo.Store)
			identity, _ := startHistoryTestTask(t, store, w, chat.ID, *chat.InitialInputID)
			scope := manager.WorkScope{Identity: identity.DelegationIdentity, InputID: *chat.InitialInputID}
			const brief = "做 10 秒短片，使用 MP4，不加字幕"
			made, err := store.WorkTool(ctx, scope, "create_task", manager.WorkArguments{RequestKey: "story", Title: "短片", Goal: brief, Deliverables: []manager.Deliverable{{MediaType: "video/mp4"}}, Steps: []string{"核对原素材"}})
			check(err)
			var id struct {
				Task string `json:"task_id"`
			}
			check(json.Unmarshal(made.(json.RawMessage), &id))
			var worker string
			if tc.background {
				ds, err := store.DelegationSource(ctx, identity.DelegationIdentity)
				check(err)
				d := manager.Delegation{Manager: m, Store: store}
				value, err := d.CallModel(ctx, ds, "start_sub_session", manager.DelegationArgs{TaskID: id.Task, Instruction: "复用原卡"})
				check(err)
				worker = value.(map[string]any)["sub_session_id"].(string)
			}
			reviewExec(t, db, `UPDATE manager_task_card_editions SET state=$2 WHERE task_id=$1 AND edition=1`, id.Task, tc.state)
			arg := manager.WorkArguments{TaskID: id.Task, Changes: tc.changes, Deliverables: tc.files, NeedsAcceptance: true}
			out, err := store.WorkTool(ctx, scope, "supplement_card", arg)
			check(err)
			receipt := out.(map[string]any)
			if receipt["task_id"] != id.Task || receipt["edition"] != tc.wantEdition {
				t.Fatalf("expected same card and correct edition: %v", receipt)
			}
			_, err = store.WorkTool(ctx, scope, "supplement_card", arg)
			check(err)
			var requirements, files string
			var acceptance bool
			check(db.QueryRow(`SELECT e.requirements,to_json(e.required_files)::text,e.needs_acceptance FROM manager_tasks k JOIN manager_task_card_editions e ON (e.task_id,e.edition)=(k.id,k.card_edition) WHERE k.id=$1`, id.Task).Scan(&requirements, &files, &acceptance))
			if !strings.Contains(requirements, brief) || tc.changes != "" && strings.Count(requirements, tc.changes) != 1 || !acceptance || files != tc.wantFiles {
				t.Fatalf("wrong requirements/files/acceptance: %q %q %v", requirements, files, acceptance)
			}
			if tc.wantEdition > 1 {
				var old string
				check(db.QueryRow(`SELECT requirements FROM manager_task_card_editions WHERE task_id=$1 AND edition=1`, id.Task).Scan(&old))
				if old != brief {
					t.Fatalf("rewrote previous edition: %q", old)
				}
			}
			if tc.background {
				var session, text string
				var edition int
				check(db.QueryRow(`SELECT i.session_id,i.text,b.edition FROM manager_inputs i JOIN manager_task_card_inputs b ON b.input_id=i.id WHERE i.id=$1 AND b.task_id=$2`, receipt["input_id"], id.Task).Scan(&session, &text, &edition))
				if session != worker || edition != tc.wantEdition || tc.changes == "" && !strings.Contains(text, "更新了本任务的交付要求") {
					t.Fatalf("wrong supplement input routing: %s %d %q", session, edition, text)
				}
			}
			if tc.changes == "" && tc.files != nil && len(tc.files) == 0 {
				// A retry changing explicit clearing to omission is not the same write.
				arg.Deliverables = nil
				_, err := store.WorkTool(ctx, scope, "supplement_card", arg)
				var conflict *manager.Error
				if !errors.As(err, &conflict) || conflict.Code != "idempotency_conflict" {
					t.Fatalf("empty-vs-omitted checklist was not fenced: %v", err)
				}
			}
		})
	}
}

// A committed supplement is effective on the original card, but its executing
// Session may still be finishing the earlier prompt. That prompt must not
// make the amended card terminal before the queued supplement is consumed.
func TestTaskCardFinishWaitsForQueuedSupplement(t *testing.T) {
	db, m, _, w, owner, agent, _ := managerFixture(t)
	ctx := t.Context()
	check := func(err error) {
		t.Helper()
		if err != nil {
			t.Fatal(err)
		}
	}
	conv, err := m.ResolveWebConversation(ctx, w, owner, agent)
	check(err)
	chat, _, err := m.CreateSession(ctx, w, owner, "release-source", manager.CreateSession{ConversationID: conv.ID, Mode: "chat", Input: &struct {
		Text string `json:"text"`
	}{Text: "提交推送测试代码"}})
	check(err)
	store := m.Store.(*managerrepo.Store)
	origin, originTurn := startHistoryTestTask(t, store, w, chat.ID, *chat.InitialInputID)
	source := manager.WorkScope{Identity: origin.DelegationIdentity, InputID: *chat.InitialInputID}
	raw, err := store.WorkTool(ctx, source, "create_task", manager.WorkArguments{RequestKey: "release", Title: "模拟发布", Goal: "提交推送测试代码"})
	check(err)
	var card struct {
		ID string `json:"task_id"`
	}
	check(json.Unmarshal(raw.(json.RawMessage), &card))
	ds, err := store.DelegationSource(ctx, origin.DelegationIdentity)
	check(err)
	d := manager.Delegation{Manager: m, Store: store}
	value, err := d.CallModel(ctx, ds, "start_sub_session", manager.DelegationArgs{TaskID: card.ID, Instruction: "先模拟推送"})
	check(err)
	worker := value.(map[string]any)["sub_session_id"].(string)
	var first string
	check(db.QueryRow(`SELECT initial_input_id FROM manager_sessions WHERE id=$1`, worker).Scan(&first))
	execution, workerTurn := startHistoryTestTask(t, store, w, worker, first)
	// End the initial main-chat prompt, then receive a new user prompt while
	// the original worker turn remains active.
	reviewExec(t, db, `UPDATE manager_turns SET status='completed',finished_at=now() WHERE id=$1`, originTurn)
	reviewExec(t, db, `UPDATE manager_inputs SET status='processed',finished_at=now() WHERE id=$1`, source.InputID)
	reviewExec(t, db, `UPDATE manager_sessions SET active_turn_id=NULL WHERE id=$1`, chat.ID)
	userInput, _, err := m.SubmitInput(ctx, w, owner, chat.ID, "release-supplement", "等镜像打包好，确认后部署")
	check(err)
	nextOriginTurn := manager.NewID()
	reviewExec(t, db, `INSERT INTO manager_turns(id,workspace_id,session_id,input_id,turn_no,assignment_id,generation,status)
 VALUES($1,$2,$3,$4,2,$5,1,'running')`, nextOriginTurn, w, chat.ID, userInput.ID, origin.AssignmentID)
	reviewExec(t, db, `UPDATE manager_inputs SET status='started',turn_id=$2 WHERE id=$1`, userInput.ID, nextOriginTurn)
	reviewExec(t, db, `UPDATE manager_sessions SET active_turn_id=$2 WHERE id=$1`, chat.ID, nextOriginTurn)
	out, err := store.WorkTool(ctx, manager.WorkScope{Identity: origin.DelegationIdentity, InputID: userInput.ID}, "supplement_card", manager.WorkArguments{TaskID: card.ID, Changes: "等镜像打包好，确认后部署"})
	check(err)
	receipt := out.(map[string]any)
	queued := receipt["input_id"].(string)
	if receipt["task_id"] != card.ID || receipt["edition"] != 1 || receipt["status"] != "queued" {
		t.Fatalf("supplement did not reuse the active card: %v", receipt)
	}
	old := manager.WorkScope{Identity: execution.DelegationIdentity, InputID: first}
	var version int64
	check(db.QueryRow(`SELECT card_version FROM manager_tasks WHERE id=$1`, card.ID).Scan(&version))
	_, err = store.WorkTool(ctx, old, "finish_task", manager.WorkArguments{TaskID: card.ID, Result: "推送成功"})
	var failure *manager.Error
	if !errors.As(err, &failure) || failure.Code != "task_card_supplement_pending" {
		t.Fatalf("old prompt must not deliver amended card: %v", err)
	}
	var state, result, status, queuedSession string
	var after int64
	check(db.QueryRow(`SELECT e.state,e.result,k.card_version,i.status,i.session_id FROM manager_task_card_editions e
 JOIN manager_tasks k ON k.id=e.task_id JOIN manager_task_card_inputs b ON (b.task_id,b.edition)=(e.task_id,e.edition)
 JOIN manager_inputs i ON i.id=b.input_id WHERE e.task_id=$1 AND e.edition=1 AND i.id=$2`, card.ID, queued).Scan(&state, &result, &after, &status, &queuedSession))
	if state != "working" || result != "" || after != version || status != "queued" || queuedSession != worker {
		t.Fatalf("finish rejection changed card or queue: %s %q %d %s %s", state, result, after, status, queuedSession)
	}
	// Model consumes the supplement in the original Session's next turn.
	reviewExec(t, db, `UPDATE manager_turns SET status='completed',finished_at=now() WHERE id=$1`, workerTurn)
	reviewExec(t, db, `UPDATE manager_inputs SET status='processed',finished_at=now() WHERE id=$1`, first)
	next := manager.NewID()
	reviewExec(t, db, `INSERT INTO manager_turns(id,workspace_id,session_id,input_id,turn_no,assignment_id,generation,status)
 VALUES($1,$2,$3,$4,2,$5,1,'running')`, next, w, worker, queued, execution.AssignmentID)
	reviewExec(t, db, `UPDATE manager_inputs SET status='started',turn_id=$2 WHERE id=$1`, queued, next)
	reviewExec(t, db, `UPDATE manager_sessions SET active_turn_id=$2 WHERE id=$1`, worker, next)
	current := manager.WorkScope{Identity: execution.DelegationIdentity, InputID: queued}
	finish := manager.WorkArguments{TaskID: card.ID, Result: "镜像成功，审批后部署并验证健康"}
	_, err = store.WorkTool(ctx, current, "finish_task", finish)
	check(err)
	_, err = store.WorkTool(ctx, current, "finish_task", finish)
	check(err) // lost reply retry remains idempotent
	check(db.QueryRow(`SELECT state,result FROM manager_task_card_editions WHERE task_id=$1 AND edition=1`, card.ID).Scan(&state, &result))
	if state != "delivered" || result != finish.Result {
		t.Fatalf("consumed supplement did not finish the same card: %s %q", state, result)
	}
}

func TestTaskCardFinishIgnoresOtherCardAndCanceledSupplement(t *testing.T) {
	db, m, _, w, owner, agent, _ := managerFixture(t)
	ctx := t.Context()
	check := func(err error) {
		t.Helper()
		if err != nil {
			t.Fatal(err)
		}
	}
	conv, err := m.ResolveWebConversation(ctx, w, owner, agent)
	check(err)
	chat, _, err := m.CreateSession(ctx, w, owner, "two-cards", manager.CreateSession{ConversationID: conv.ID, Mode: "chat", Input: &struct {
		Text string `json:"text"`
	}{Text: "处理两件独立事项"}})
	check(err)
	store := m.Store.(*managerrepo.Store)
	id, _ := startHistoryTestTask(t, store, w, chat.ID, *chat.InitialInputID)
	scope := manager.WorkScope{Identity: id.DelegationIdentity, InputID: *chat.InitialInputID}
	create := func(key string, review bool) string {
		t.Helper()
		out, err := store.WorkTool(ctx, scope, "create_task", manager.WorkArguments{RequestKey: key, Title: key, Goal: "处理" + key, NeedsAcceptance: review})
		check(err)
		var card struct {
			ID string `json:"task_id"`
		}
		check(json.Unmarshal(out.(json.RawMessage), &card))
		return card.ID
	}
	first, second := create("first", false), create("second", true)
	comment, err := m.AddWebCardComment(ctx, w, owner, second, "supplement-second", "补充第二件事项")
	check(err)
	var input string
	check(db.QueryRow(`SELECT queued_input_id FROM manager_task_card_comments WHERE id=$1`, comment.ID).Scan(&input))
	_, err = store.WorkTool(ctx, scope, "finish_task", manager.WorkArguments{TaskID: first, Result: "第一件完成"})
	check(err) // unrelated card in the same chat must not block this one
	_, err = store.WorkTool(ctx, scope, "finish_task", manager.WorkArguments{TaskID: second, Result: "第二件完成"})
	var failure *manager.Error
	if !errors.As(err, &failure) || failure.Code != "task_card_supplement_pending" {
		t.Fatalf("queued Web supplement must block old result: %v", err)
	}
	reviewExec(t, db, `UPDATE manager_inputs SET status='canceled',finished_at=now() WHERE id=$1`, input)
	_, err = store.WorkTool(ctx, scope, "finish_task", manager.WorkArguments{TaskID: second, Result: "第二件完成"})
	check(err)
	var state string
	check(db.QueryRow(`SELECT state FROM manager_task_card_editions WHERE task_id=$1 AND edition=1`, second).Scan(&state))
	if state != "review" {
		t.Fatalf("canceled supplement should not block acceptance: %s", state)
	}
}
