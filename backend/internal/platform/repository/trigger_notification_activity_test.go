package repository

import (
	"encoding/json"
	"fmt"
	"strings"
	"testing"
)

func TestTriggerNotificationEndedTurnWithUnknownActivity(t *testing.T) {
	db, store, _, _, _, conv, input := triggerNoticeFixture(t)
	ctx := t.Context()
	endNoticeExecution(t, db, input)
	const session = " WHERE id=(SELECT session_id FROM manager_inputs WHERE id=$1)"
	setSession := func(fields string) {
		t.Helper()
		reviewExec(t, db, "UPDATE manager_sessions SET "+fields+session, input)
	}
	setTurn := func(fields string) {
		t.Helper()
		reviewExec(t, db, "UPDATE manager_turns SET "+fields+" WHERE input_id=$1", input)
	}
	assertNoNotice := func() {
		t.Helper()
		channelTestRequire(t, store.MaterializeTriggerNotifications(ctx))
		var count int
		channelTestRequire(t, db.QueryRow("SELECT count(*) FROM manager_trigger_notifications").Scan(&count))
		if count != 0 {
			t.Fatalf("premature notification: %d", count)
		}
	}
	// In-flight source work is never materialized as a finished round.
	setSession("background_process_count=NULL,block_reason='sandbox_activity_unknown'")
	setTurn("status='running',finished_at=NULL")
	assertNoNotice()
	setTurn("status='completed',finished_at=now(),has_unknown_tool_results=true")
	reviewExec(t, db, "UPDATE manager_inputs SET status='started',finished_at=NULL WHERE id=$1", input)
	assertNoNotice()
	reviewExec(t, db, "UPDATE manager_inputs SET status='processed',finished_at=now() WHERE id=$1", input)

	// A real ended turn with recorded result is visible even while the
	// sandbox activity inventory is unavailable, without claiming business completion.
	channelTestRequire(t, store.MaterializeTriggerNotifications(ctx))
	var status, resultStatus, body, contextStatus string
	channelTestRequire(t, db.QueryRow("SELECT status,result_status,text,context_status FROM manager_trigger_notifications WHERE source_input_id=$1", input).
		Scan(&status, &resultStatus, &body, &contextStatus))
	if status != "reporting" || resultStatus != "completed" || contextStatus != "admitted" ||
		!strings.Contains(body, "public result") || !strings.Contains(body, "后台活动状态尚未核实") ||
		!strings.Contains(body, "不代表整项任务完成") || strings.Contains(body, "private thought") ||
		strings.Contains(body, "token=secret") || strings.Contains(body, "/Users/") {
		t.Fatalf("unexpected notice status=%s result_status=%s context=%s body=%q", status, resultStatus, contextStatus, body)
	}
	channelTestRequire(t, store.MaterializeTriggerNotifications(ctx))
	setSession("background_process_count=0,block_reason=NULL")
	prompt := finishGroupReport(t, store, input, conv, body)
	var report map[string]any
	channelTestRequire(t, json.Unmarshal([]byte(prompt[strings.LastIndexByte(prompt, '\n')+1:]), &report))
	if report["background_activity_unknown"] != true || report["background_process_count"] != nil || report["has_unknown_tool_results"] != true {
		t.Fatalf("missing structured activity evidence: %v", report)
	}
	channelTestRequire(t, store.MaterializeTriggerNotifications(ctx))
	var count int
	var delivered string
	channelTestRequire(t, db.QueryRow("SELECT count(*),COALESCE(max(text),'') FROM manager_web_group_messages").Scan(&count, &delivered))
	if count != 1 || delivered != expectedTriggerNotice(t, prompt, body) {
		t.Fatalf("unexpected delivery count=%d body=%q", count, delivered)
	}
}

func TestTriggerReportCardEditionState(t *testing.T) {
	for _, tc := range []struct {
		state, outcome string
		superseded     bool
	}{
		{"working", "card_working", false}, {"review", "card_review", false}, {"awaiting_files", "card_awaiting_files", false},
		{"stopped", "card_stopped", false}, {"delivered", "completed", false}, {"delivered", "card_superseded", true},
	} {
		t.Run(tc.outcome, func(t *testing.T) {
			db, store, _, _, _, conv, input := triggerNoticeFixture(t)
			endNoticeExecution(t, db, input)
			var task string
			channelTestRequire(t, db.QueryRow("SELECT s.task_id FROM manager_sessions s JOIN manager_inputs i ON i.session_id=s.id WHERE i.id=$1", input).Scan(&task))
			reviewExec(t, db, "UPDATE manager_tasks SET card_title='fixture',card_goal='goal',card_edition=1 WHERE id=$1", task)
			reviewExec(t, db, "INSERT INTO manager_task_card_editions(task_id,edition,requirements,state,result) VALUES($1,1,'goal',$2,'committed result token=secret /Users/a/private')", task, tc.state)
			reviewExec(t, db, "INSERT INTO manager_task_card_inputs(input_id,task_id,edition) VALUES($1,$2,1)", input, task)
			if tc.superseded {
				reviewExec(t, db, "INSERT INTO manager_task_card_editions(task_id,edition,requirements) VALUES($1,2,'new goal')", task)
				reviewExec(t, db, "UPDATE manager_tasks SET card_edition=2 WHERE id=$1", task)
			}
			channelTestRequire(t, store.MaterializeTriggerNotifications(t.Context()))
			prompt := finishGroupReport(t, store, input, conv, "verified report")
			var r map[string]any
			channelTestRequire(t, json.Unmarshal([]byte(prompt[strings.LastIndexByte(prompt, '\n')+1:]), &r))
			interim := tc.outcome == "card_working" || tc.outcome == "card_review" || tc.outcome == "card_awaiting_files"
			if strings.Contains(fmt.Sprint(r["result"]), "public result") != interim {
				t.Fatalf("wrong interim result visibility: %s", prompt)
			}
			if r["outcome"] != tc.outcome || r["card_state"] != tc.state || strings.Contains(prompt, "token=secret") || strings.Contains(prompt, "/Users/") || strings.Contains(prompt, "committed result") != (tc.outcome == "completed") {
				t.Fatalf("wrong card report: %s", prompt)
			}
		})
	}
}
