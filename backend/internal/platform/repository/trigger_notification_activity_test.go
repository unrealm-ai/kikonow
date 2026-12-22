package repository

import (
	"strings"
	"testing"
)

func TestTriggerNotificationEndedTurnWithUnknownActivity(t *testing.T) {
	db, store, _, _, _, _, input := triggerNoticeFixture(t)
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
	// Existing readiness gates are still enforced.
	setSession("background_process_count=1,block_reason='sandbox_activity_unknown'")
	assertNoNotice()
	setSession("background_process_count=NULL,block_reason='remote_tool_outcome_unknown'")
	assertNoNotice()
	setSession("block_reason='sandbox_activity_unknown'")
	setTurn("result_summary=E' \\n\\t'")
	assertNoNotice()
	setTurn("result_summary='<think>private only</think>'")
	assertNoNotice()
	setTurn("result_summary='public result <think>private thought</think> token=secret /Users/a/private',has_unknown_tool_results=true")
	assertNoNotice()
	setTurn("has_unknown_tool_results=false,status='running',finished_at=NULL")
	assertNoNotice()
	setTurn("status='completed',finished_at=now()")
	setSession("stop_revision=applied_stop_revision+1")
	assertNoNotice()
	setSession("applied_stop_revision=stop_revision")
	reviewExec(t, db, "UPDATE manager_inputs SET status='queued',finished_at=NULL WHERE id=$1", input)
	assertNoNotice()
	reviewExec(t, db, "UPDATE manager_inputs SET status='processed',finished_at=now() WHERE id=$1", input)

	// A real ended turn with recorded result is visible even while the
	// sandbox activity inventory is unavailable, without claiming business completion.
	channelTestRequire(t, store.MaterializeTriggerNotifications(ctx))
	var status, resultStatus, body, contextStatus string
	channelTestRequire(t, db.QueryRow("SELECT status,result_status,text,context_status FROM manager_trigger_notifications WHERE source_input_id=$1", input).
		Scan(&status, &resultStatus, &body, &contextStatus))
	if status != "sent" || resultStatus != "completed" || contextStatus != "admitted" ||
		!strings.Contains(body, "public result") || !strings.Contains(body, "后台活动状态尚未核实") ||
		!strings.Contains(body, "不代表整项任务完成") || strings.Contains(body, "private thought") ||
		strings.Contains(body, "token=secret") || strings.Contains(body, "/Users/") {
		t.Fatalf("unexpected notice status=%s result_status=%s context=%s body=%q", status, resultStatus, contextStatus, body)
	}
	channelTestRequire(t, store.MaterializeTriggerNotifications(ctx))
	setSession("background_process_count=0,block_reason=NULL")
	channelTestRequire(t, store.MaterializeTriggerNotifications(ctx))
	var count int
	var delivered string
	channelTestRequire(t, db.QueryRow("SELECT count(*),COALESCE(max(text),'') FROM manager_web_group_messages").Scan(&count, &delivered))
	if count != 1 || delivered != body {
		t.Fatalf("unexpected delivery count=%d body=%q", count, delivered)
	}
}
