package repository

import (
	"context"
	"crypto/hmac"
	"crypto/sha256"
	"database/sql"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"net/http"
	"strings"
	"testing"
	"time"

	managerrepo "github.com/unrealm-ai/kikonow/backend/internal/manager/repository"
	manager "github.com/unrealm-ai/kikonow/backend/internal/manager/service"
	"github.com/unrealm-ai/kikonow/backend/internal/platform/service"
)

func expectedTriggerNotice(t *testing.T, prompt, body string) string {
	t.Helper()
	var report struct {
		Trigger struct {
			Event       string
			DisplayTime string `json:"display_time"`
		} `json:"trigger"`
	}
	channelTestRequire(t, json.Unmarshal([]byte(prompt[strings.LastIndexByte(prompt, '\n')+1:]), &report))
	if report.Trigger.DisplayTime == "" || !strings.Contains(report.Trigger.Event, report.Trigger.DisplayTime) {
		t.Fatal("missing event time in admitted report", prompt)
	}
	return body
}

func TestTriggerNotificationUsesAcceptedSource(t *testing.T) {
	db, store, w, actor, agent, conv, _ := triggerNoticeFixture(t)
	store.TriggerSecret = []byte(strings.Repeat("x", 32))
	ctx := t.Context()
	targets := json.RawMessage(`[{"conversation_id":"` + conv + `"}]`)
	save := func(name, kind, config string) manager.Trigger {
		t.Helper()
		binding, err := store.SaveTrigger(ctx, w, actor, agent, "", manager.TriggerWrite{
			Name: name, Kind: kind, Config: json.RawMessage(config), Enabled: true,
			AllowedActions: []string{"create_task"}, NotificationTargets: targets,
		})
		channelTestRequire(t, err)
		return binding
	}
	previousIssue := ""
	check := func(receipt manager.TriggerReceipt, status string, want ...string) {
		t.Helper()
		if status == "rejected" {
			reviewExec(t, db, `UPDATE manager_inputs SET status='rejected',rejection_reason='agent_disabled',finished_at=now() WHERE id=$1`, receipt.InputID)
		} else {
			turn := reviewStartTurn(t, db, w, receipt.SessionID, receipt.InputID, manager.NewID(), 1)
			endNoticeExecution(t, db, receipt.InputID)
			reviewExec(t, db, `UPDATE manager_turns SET status=$2 WHERE id=$1`, turn, status)
		}
		channelTestRequire(t, store.MaterializeTriggerNotifications(ctx))
		channelTestRequire(t, store.MaterializeTriggerNotifications(ctx))
		modelReply := "群回告：" + want[0]
		body := finishGroupReport(t, store, receipt.InputID, conv, modelReply)
		if previousIssue != "" && strings.Contains(body, previousIssue) {
			t.Fatalf("previous event mixed into report input: %q", body)
		}
		if strings.HasPrefix(want[0], "GitHub Issue #") {
			previousIssue = want[0]
		}
		var count int
		channelTestRequire(t, db.QueryRow(`SELECT count(*) FROM manager_trigger_notifications n
 JOIN manager_web_group_messages m ON m.id=n.web_message_id AND m.text=n.text
 WHERE n.source_input_id=$1 AND n.result_status=$2 AND n.status='sent' AND m.author_kind='assistant' AND m.text=$3`, receipt.InputID, status, expectedTriggerNotice(t, body, modelReply)).Scan(&count))
		if count != 1 {
			t.Fatalf("expected one delivered notice, found %d", count)
		}
		for _, value := range want {
			if !strings.Contains(body, value) {
				t.Fatalf("missing %q in %q", value, body)
			}
		}
		for _, value := range []string{"RAW_PAYLOAD", "RAW_ISSUE_BODY", "private thought", "token=secret", "/Users/", "@all", "https://example.test/", "Changed schedule"} {
			if strings.Contains(body, value) {
				t.Fatalf("unexpected %q in %q", value, body)
			}
		}
	}

	github := save("Issue", "webhook", `{"adapter":"github_issue","repositoryId":123,"repository":"acme/project","hookConfigured":true}`)
	secret, err := store.GithubSetupSecret(ctx, w, actor, agent, github.ID)
	channelTestRequire(t, err)
	for i, status := range []string{"interrupted", "completed", "failed", "canceled", "rejected"} {
		number := 97 + i
		body := []byte(fmt.Sprintf(`{"action":"opened","repository":{"id":123,"full_name":"acme/project"},"issue":{"id":%d,"number":%d,"title":"Verify @all [links](https://example.test/)","body":"RAW_ISSUE_BODY"}}`, 500+i, number))
		mac := hmac.New(sha256.New, []byte(secret))
		_, _ = mac.Write(body)
		at := time.Now().UTC().Truncate(time.Second)
		receipt, _, err := store.ReceiveTriggerGithub(ctx, github.ID, "sha256="+hex.EncodeToString(mac.Sum(nil)), "issues", manager.NewID(), body, at)
		channelTestRequire(t, err)
		check(receipt, status, fmt.Sprintf("GitHub Issue #%d", number), "acme/project", "Verify", fmt.Sprintf("https://github.com/acme/project/issues/%d", number), at.In(time.FixedZone("Shanghai", 8*60*60)).Format("2006-01-02 15:04:05"))
	}

	native := save("GitHub events", "webhook", `{"adapter":"event","source":"github","prompt":"Check the event."}`)
	githubRequest := manager.EventRequest{Header: make(http.Header), Body: []byte(`{"action":"opened","repository":{"id":123,"full_name":"acme/project"},"issue":{"id":700,"number":105,"title":"Native event","body":"RAW_ISSUE_BODY","html_url":"https://example.test/wrong"}}`)}
	mac := hmac.New(sha256.New, []byte(native.InitialCredential.Secret))
	_, _ = mac.Write(githubRequest.Body)
	githubRequest.Header.Set("Content-Type", "application/json")
	githubRequest.Header.Set("X-GitHub-Event", "issues")
	githubRequest.Header.Set("X-GitHub-Delivery", manager.NewID())
	githubRequest.Header.Set("X-Hub-Signature-256", "sha256="+hex.EncodeToString(mac.Sum(nil)))
	nativeReceipt, _, err := store.ReceiveNativeEvent(ctx, native.ID, githubRequest, time.Now())
	channelTestRequire(t, err)
	check(nativeReceipt, "completed", "GitHub Issue #105", "Native event", "https://github.com/acme/project/issues/105")

	hook := save("Invoice hook", "webhook", `{"adapter":"event","source":"custom","prompt":"Check the event."}`)
	credential, err := store.CreateTriggerCredential(ctx, w, actor, agent, hook.ID)
	channelTestRequire(t, err)
	request := manager.EventRequest{Header: make(http.Header),
		Body: []byte(`{"eventName":"invoice.updated","action":"close","businessKey":"invoice-41","entityId":41,"body":"RAW_PAYLOAD","password":"RAW_PAYLOAD"}`)}
	request.Header.Set("Content-Type", "application/json")
	request.Header.Set("Authorization", "Bearer "+credential.Secret)
	hookAt := time.Now().UTC().Truncate(time.Second)
	received, _, err := store.ReceiveNativeEvent(ctx, hook.ID, request, hookAt)
	channelTestRequire(t, err)
	var eventID string
	channelTestRequire(t, db.QueryRow(`SELECT event_id FROM manager_trigger_events WHERE id=$1`, received.EventID).Scan(&eventID))
	// Display timezone is part of the accepted event snapshot, not a mutable setting read on delivery.
	reviewExec(t, db, `UPDATE platform_timezone_settings SET timezone='America/New_York' WHERE singleton`)
	check(received, "completed", "invoice.updated", eventID, "action close", "businessKey invoice-41", "entityId 41", hookAt.In(time.FixedZone("Shanghai", 8*60*60)).Format("2006-01-02 15:04:05"))
	reviewExec(t, db, `UPDATE platform_timezone_settings SET timezone='Asia/Shanghai' WHERE singleton`)

	generic, err := store.SaveTrigger(ctx, w, actor, agent, "", manager.TriggerWrite{
		Name: "Generic commands", Kind: "webhook", Config: json.RawMessage(`{"adapter":"generic"}`), Enabled: true,
		AllowedActions: []string{"create_task", "supplement_task"}, NotificationTargets: targets,
	})
	channelTestRequire(t, err)
	first, err := signedTrigger(t, store, generic, *generic.InitialCredential, manager.TriggerCommand{
		Version: 1, EventID: "original-event", Action: "create_task", Description: "Check the record.",
	})
	channelTestRequire(t, err)
	followup, err := signedTrigger(t, store, generic, *generic.InitialCredential, manager.TriggerCommand{
		Version: 1, EventID: "followup-event", Action: "supplement_task", TaskID: first.TaskID, Description: "Check the new values.",
	})
	channelTestRequire(t, err)
	// The first finished turn is reportable with its supplement already queued.
	check(first, "completed", "original-event")
	check(followup, "interrupted", "followup-event", "supplement_task")

	schedule := save("Original schedule", "schedule", `{"cron":"* * * * *","timezone":"Asia/Shanghai","description":"Produce a report."}`)
	due := time.Now().UTC().Truncate(time.Minute).Add(-time.Minute)
	for _, status := range []string{"completed", "interrupted"} {
		reviewExec(t, db, `UPDATE manager_triggers SET name='Original schedule',next_due=$2 WHERE id=$1`, schedule.ID, due)
		tick, err := store.TickTriggerSchedule(ctx, schedule.ID, manager.TriggerScheduleTick{
			Version: schedule.Version, ExpectedDue: due, RecoveryStartedAt: due.Add(-time.Minute),
		})
		channelTestRequire(t, err)
		if tick.Receipt == nil {
			t.Fatalf("schedule accepted without a receipt: %+v", tick)
		}
		reviewExec(t, db, `UPDATE manager_triggers SET name='Changed schedule' WHERE id=$1`, schedule.ID)
		check(*tick.Receipt, status, "Original schedule", due.In(time.FixedZone("Shanghai", 8*60*60)).Format("2006-01-02 15:04:05"))
		due = due.Add(-time.Minute)
	}
}

func triggerNoticeFixture(t *testing.T) (*sql.DB, *managerrepo.Store, string, string, string, string, string) {
	t.Helper()
	db, w, actor, agent, g := triggerRuntimeFixture(t)
	ctx := context.Background()
	store := &managerrepo.Store{DB: db}
	group, conv := manager.NewID(), manager.NewID()
	exec := func(q string, args ...any) {
		t.Helper()
		if _, e := db.Exec(q, args...); e != nil {
			t.Fatal(e)
		}
	}
	exec(`INSERT INTO platform_web_groups(id,workspace_id,title,created_by)VALUES($1,$2,'notice group',$3)`, group, w, actor)
	exec(`INSERT INTO platform_web_group_members(group_id,workspace_id,user_id,role,status)VALUES($1,$2,$3,'owner','active')`, group, w, actor)
	exec(`INSERT INTO platform_web_group_agents(group_id,workspace_id,agent_id,status)VALUES($1,$2,$3,'active')`, group, w, agent)
	exec(`INSERT INTO manager_conversations(id,workspace_id,agent_id,created_by,web_group_id,web_group_epoch,web_group_agent_epoch)VALUES($1,$2,$3,$4,$5,1,1)`, conv, w, agent, actor, group)
	exec(`INSERT INTO manager_sessions(id,workspace_id,agent_id,conversation_id,created_by,mode,configuration)VALUES($1,$2,$3,$4,$5,'chat','{}')`, manager.NewID(), w, agent, conv, actor)
	var task string
	if e := db.QueryRow(`SELECT task_id FROM manager_trigger_events WHERE id=$1`, g.EventID).Scan(&task); e != nil {
		t.Fatal(e)
	}
	raw := json.RawMessage(`[{"conversation_id":"` + conv + `"}]`)
	tx, e := db.BeginTx(ctx, nil)
	if e != nil {
		t.Fatal(e)
	}
	if e = managerrepo.ValidateTriggerTargetsTx(ctx, tx, w, actor, agent, raw); e != nil {
		if rollbackErr := tx.Rollback(); rollbackErr != nil {
			t.Fatal(rollbackErr)
		}
		t.Fatal(e)
	}
	if e = managerrepo.SnapshotTriggerNotificationsTx(ctx, tx, g.TriggerID, task, 1, raw); e != nil {
		if rollbackErr := tx.Rollback(); rollbackErr != nil {
			t.Fatal(rollbackErr)
		}
		t.Fatal(e)
	}
	if e = tx.Commit(); e != nil {
		t.Fatal(e)
	}
	return db, store, w, actor, agent, conv, g.InputID
}
func endNoticeExecution(t *testing.T, db *sql.DB, input string) {
	t.Helper()
	for _, q := range []string{`UPDATE manager_turns SET status='completed',result_summary='public result <think>private thought</think> token=secret /Users/a/private',finished_at=now()WHERE input_id=$1`, `UPDATE manager_inputs SET status='processed',finished_at=now()WHERE id=$1`, `UPDATE manager_sessions SET active_turn_id=NULL,background_process_count=0 WHERE id=(SELECT session_id FROM manager_inputs WHERE id=$1)`} {
		if _, e := db.Exec(q, input); e != nil {
			t.Fatal(e)
		}
	}
}

// Simulate only the model boundary. Admission, prompt, routing and final
// delivery are exercised through the production report and outbox code.
func finishGroupReport(t *testing.T, store *managerrepo.Store, source, conversation, reply string) string {
	t.Helper()
	db := store.DB
	var input, w, chat, prompt string
	var admitted bool
	channelTestRequire(t, db.QueryRow(`SELECT i.id,i.workspace_id,i.session_id,i.text,
 manager_input_admission_allowed(i.id) AND manager_runtime_input_actor_allowed(i.id)
 AND manager_execution_epoch_matches(i.id,a.admission_epoch)
 FROM manager_trigger_notifications n JOIN manager_inputs i ON i.id=n.context_input_id AND i.notification_id=n.id
 JOIN manager_sessions s ON s.id=i.session_id AND s.conversation_id=n.conversation_id
 JOIN platform_agents a ON a.id=s.agent_id JOIN manager_task_reports r ON r.id=i.report_id AND r.target_input_id=i.id
 WHERE n.source_input_id=$1 AND n.conversation_id=$2 AND n.status='reporting' AND i.source_kind='task_report'
 AND i.trigger_agent_loop AND i.submitted_by IS NULL AND i.channel_principal_id IS NULL AND i.status='queued'`, source, conversation).Scan(&input, &w, &chat, &prompt, &admitted))
	if !admitted || !strings.Contains(prompt, "[系统消息] 任务回告") || !strings.Contains(prompt, `"trigger":`) || strings.Contains(prompt, "private thought") {
		t.Fatal("invalid report input", admitted, prompt)
	}
	turn := reviewStartTurn(t, db, w, chat, input, manager.NewID(), 1)
	endNoticeExecution(t, db, input)
	reviewExec(t, db, `UPDATE manager_turns SET result_summary=$2 WHERE id=$1`, turn, reply)
	channelTestRequire(t, store.MaterializeWebGroupReplies(t.Context()))
	channelTestRequire(t, store.MaterializeTriggerNotifications(t.Context()))
	return prompt
}

func TestTriggerReportUsesOnlyLiveModelAuthority(t *testing.T) {
	db, store, w, owner, agent, conv, source := triggerNoticeFixture(t)
	ctx := t.Context()
	// This fixture predates task cards. Give its existing target a new-card grant.
	reviewExec(t, db, `UPDATE manager_tasks SET card_creator_user_id=$1,card_title='private card title' WHERE id IN
 (SELECT task_id FROM manager_trigger_notification_targets WHERE conversation_id=$2)`, owner, conv)
	reviewExec(t, db, `INSERT INTO manager_task_card_followers(workspace_id,task_id,kind,subject_id,group_epoch)
 SELECT c.workspace_id,nt.task_id,'web_group',c.web_group_id,c.web_group_epoch
 FROM manager_trigger_notification_targets nt JOIN manager_conversations c ON c.id=nt.conversation_id WHERE c.id=$1`, conv)
	endNoticeExecution(t, db, source)
	channelTestRequire(t, store.MaterializeTriggerNotifications(ctx))
	var chat, input string
	channelTestRequire(t, db.QueryRow(`SELECT session_id,id FROM manager_inputs WHERE notification_id IS NOT NULL AND source_kind='task_report'`).Scan(&chat, &input))
	worker, _ := startHistoryTestTask(t, store, w, chat, input)
	config, speaker, err := store.HarnessConfig(ctx, worker.EngineID, chat, worker.AssignmentID, worker.Generation, input)
	channelTestRequire(t, err)
	if !config.ReportOnly || !config.CardEnabled || !config.EmployeeResourcesAllowed() || speaker != "" || config.TriggerID == "" || config.TriggerEventID == "" {
		t.Fatalf("unexpected trigger report authority: actor=%q cards=%v resources=%v trigger=%q event=%q", speaker, config.CardEnabled, config.EmployeeResourcesAllowed(), config.TriggerID, config.TriggerEventID)
	}
	tx, err := db.BeginTx(ctx, nil)
	channelTestRequire(t, err)
	defer func() { _ = tx.Rollback() }() //nolint:errcheck // Read-only fixture.
	model := &modelTx{tx: tx, workspace: w}
	channelTestRequire(t, model.AuthorizeAdmittedChatRuntime(ctx, input, "", agent))
	if model.AuthorizeAdmittedChatRuntime(ctx, input, owner, agent) == nil || (&pluginTx{model: model}).AuthorizeAdmittedChatRuntime(ctx, input, "", agent) == nil {
		t.Fatal("report borrowed a user or plugin identity")
	}
	grant := service.TriggerExecution{TriggerID: config.TriggerID, EventID: config.TriggerEventID, Version: config.TriggerVersion, InputID: input}
	channelTestRequire(t, (&pluginTx{model: model}).AuthorizeTriggerExecution(ctx, grant, "", agent, true))
	reviewExec(t, db, `DELETE FROM manager_task_card_followers WHERE task_id IN (SELECT task_id FROM manager_trigger_notification_targets WHERE conversation_id=$1)`, conv)
	if (&pluginTx{model: model}).AuthorizeTriggerExecution(ctx, grant, "", agent, true) == nil {
		t.Fatal("revoked report retained trigger plugin access")
	}
	if model.AuthorizeAdmittedChatRuntime(ctx, input, "", agent) == nil {
		t.Fatal("revoked report retained model access")
	}
	endNoticeExecution(t, db, input)
	channelTestRequire(t, store.MaterializeTriggerNotifications(ctx))
	var canceled bool
	channelTestRequire(t, db.QueryRow(`SELECT status='cancelled' AND NOT EXISTS(SELECT FROM manager_web_group_messages) FROM manager_trigger_notifications WHERE source_input_id=$1`, source).Scan(&canceled))
	if !canceled {
		t.Fatal("revoked report published")
	}
}

func TestTriggerNotificationWebStableAndIdempotent(t *testing.T) {
	db, store, w, actor, agent, conv, input := triggerNoticeFixture(t)
	ctx := context.Background()
	if e := store.MaterializeTriggerNotifications(ctx); e != nil {
		t.Fatal(e)
	}
	var count int
	if e := db.QueryRow(`SELECT count(*)FROM manager_trigger_notifications`).Scan(&count); e != nil || count != 0 {
		t.Fatal(count, e)
	}
	endNoticeExecution(t, db, input)
	if e := store.MaterializeTriggerNotifications(ctx); e != nil {
		t.Fatal(e)
	}
	if e := store.MaterializeTriggerNotifications(ctx); e != nil {
		t.Fatal(e)
	}
	channelTestRequire(t, db.QueryRow("SELECT count(*) FROM manager_web_group_messages").Scan(&count))
	if count != 0 {
		t.Fatal("sent before model reply")
	}
	prompt := finishGroupReport(t, store, input, conv, "这是群主对话的回告")
	channelTestRequire(t, store.MaterializeTriggerNotifications(ctx))
	var status, content, contextState string
	if e := db.QueryRow(`SELECT status,text,context_status FROM manager_trigger_notifications WHERE source_input_id=$1`, input).Scan(&status, &content, &contextState); e != nil {
		t.Fatal(e)
	}
	if status != "sent" || contextState != "admitted" || content != expectedTriggerNotice(t, prompt, "这是群主对话的回告") || strings.Contains(content, "private thought") || strings.Contains(content, "token=secret") || strings.Contains(content, "/Users/") {
		t.Fatal(status, contextState, content)
	}
	if e := db.QueryRow(`SELECT count(*)FROM manager_web_group_messages`).Scan(&count); e != nil || count != 1 {
		t.Fatal(count, e)
	}
	candidates, _, e := store.TriggerNotificationCandidates(ctx, w, actor, agent, 100)
	if e != nil || len(candidates) != 1 || candidates[0].ConversationID != conv {
		t.Fatal(candidates, e)
	}
	tx, e := db.BeginTx(ctx, nil)
	if e != nil {
		t.Fatal(e)
	}
	defer func() { _ = tx.Rollback() }() //nolint:errcheck // Test read transaction.
	if managerrepo.ValidateTriggerTargetsTx(ctx, tx, w, actor, agent, json.RawMessage(`[{"conversation_id":"`+conv+`","chat_id":"forged"}]`)) == nil {
		t.Fatal("forged raw target")
	}
}

func TestTriggerNotificationSkipsLockedResultSource(t *testing.T) {
	db, store, workspace, actor, agent, originalConversation, input := triggerNoticeFixture(t)
	ctx := t.Context()
	endNoticeExecution(t, db, input)
	var task, trigger string
	channelTestRequire(t, db.QueryRowContext(ctx, `SELECT task_id,trigger_id FROM manager_trigger_notification_targets WHERE conversation_id=$1`, originalConversation).Scan(&task, &trigger))
	group, conversation, notice := manager.NewID(), manager.NewID(), manager.NewID()
	reviewExec(t, db, `INSERT INTO platform_web_groups(id,workspace_id,title,created_by) VALUES($1,$2,'other group',$3)`, group, workspace, actor)
	reviewExec(t, db, `INSERT INTO platform_web_group_agents(group_id,workspace_id,agent_id,status) VALUES($1,$2,$3,'active')`, group, workspace, agent)
	reviewExec(t, db, `INSERT INTO manager_conversations(id,workspace_id,agent_id,created_by,web_group_id,web_group_epoch,web_group_agent_epoch)
 VALUES($1,$2,$3,$4,$5,1,1)`, conversation, workspace, agent, actor, group)
	tx, err := db.BeginTx(ctx, nil)
	channelTestRequire(t, err)
	defer func() { _ = tx.Rollback() }() //nolint:errcheck // Commit owns success.
	channelTestRequire(t, managerrepo.SnapshotTriggerNotificationsTx(ctx, tx, trigger, task, 1, json.RawMessage(`[{"conversation_id":"`+conversation+`"}]`)))
	channelTestRequire(t, tx.Commit())
	reviewExec(t, db, `INSERT INTO manager_trigger_notifications(id,task_id,source_input_id,conversation_id,trigger_id,trigger_version,target,text,result_status,status)
 SELECT $1,task_id,$2,conversation_id,trigger_id,trigger_version,target,'ready to send','completed','pending'
 FROM manager_trigger_notification_targets WHERE task_id=$3 AND conversation_id=$4`, notice, input, task, conversation)

	lock := channelTestLock(t, db, `SELECT s.id FROM manager_sessions s JOIN manager_inputs i ON i.session_id=s.id WHERE i.id=$1 FOR UPDATE OF s`, input)
	step, cancel := context.WithTimeout(ctx, 3*time.Second)
	defer cancel()
	channelTestRequire(t, store.MaterializeTriggerNotifications(step))
	var status string
	channelTestRequire(t, db.QueryRowContext(ctx, `SELECT status FROM manager_trigger_notifications WHERE id=$1`, notice).Scan(&status))
	if status != "sent" {
		t.Fatalf("ready notice did not send while the source was locked: %s", status)
	}
	channelTestRequire(t, lock.Rollback())
	channelTestRequire(t, store.MaterializeTriggerNotifications(ctx))
	channelTestRequire(t, db.QueryRowContext(ctx, `SELECT status FROM manager_trigger_notifications WHERE source_input_id=$1 AND conversation_id=$2`,
		input, originalConversation).Scan(&status))
	if status != "reporting" {
		t.Fatalf("skipped result did not send after releasing the lock: %s", status)
	}
}

func TestChatTriggerTaskResultScope(t *testing.T) {
	db, store, w, owner, agent, conversation, source := triggerNoticeFixture(t)
	ctx := t.Context()
	member := manager.NewID()
	insertWorkspaceAccount(t, db, member, "trigger-result-member@example.test")
	reviewExec(t, db, `INSERT INTO platform_members(workspace_id,user_id,role,status) VALUES($1,$2,'member','active')`, w, member)
	reviewExec(t, db, `UPDATE platform_agents SET usage_config=jsonb_set(usage_config,'{access}','{"mode":"allowlist","group_members_enabled":true,"allow":[],"deny":[]}'::jsonb) WHERE id=$1`, agent)
	var group string
	if err := db.QueryRow(`SELECT web_group_id FROM manager_conversations WHERE id=$1`, conversation).Scan(&group); err != nil {
		t.Fatal(err)
	}
	secondGroup, otherGroup := manager.NewID(), manager.NewID()
	for _, g := range []string{secondGroup, otherGroup} {
		reviewExec(t, db, `INSERT INTO platform_web_groups(id,workspace_id,title,created_by) VALUES($1,$2,'other group',$3)`, g, w, owner)
		reviewExec(t, db, `INSERT INTO platform_web_group_agents(group_id,workspace_id,agent_id,status) VALUES($1,$2,$3,'active')`, g, w, agent)
	}
	for _, g := range []string{group, secondGroup, otherGroup} {
		reviewExec(t, db, `INSERT INTO platform_web_group_members(group_id,workspace_id,user_id,role,status) VALUES($1,$2,$3,'member','active')`, g, w, member)
	}
	secondConversation := manager.NewID()
	reviewExec(t, db, `INSERT INTO manager_conversations(id,workspace_id,agent_id,created_by,web_group_id,web_group_epoch,web_group_agent_epoch)
 VALUES($1,$2,$3,$4,$5,1,1)`, secondConversation, w, agent, owner, secondGroup)
	reviewExec(t, db, `INSERT INTO manager_sessions(id,workspace_id,agent_id,conversation_id,created_by,mode,configuration)
 VALUES($1,$2,$3,$4,$5,'chat','{}')`, manager.NewID(), w, agent, secondConversation, owner)
	var task, trigger string
	if err := db.QueryRow(`SELECT s.task_id,s.trigger_id FROM manager_inputs i JOIN manager_sessions s ON s.id=i.session_id WHERE i.id=$1`, source).Scan(&task, &trigger); err != nil {
		t.Fatal(err)
	}
	tx, err := db.BeginTx(ctx, nil)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = tx.Rollback() }() //nolint:errcheck // Roll back the test write on failure.
	// Keep the original group's legacy receipt and exercise a new group
	// snapshot with a real card and a private Hook payload.
	reviewExec(t, db, `UPDATE manager_tasks SET card_creator_user_id=$2,card_title='private hook title',card_goal='private goal' WHERE id=$1`, task, owner)
	reviewExec(t, db, `INSERT INTO manager_task_card_editions(task_id,edition,requirements) VALUES($1,1,'private hook')`, task)
	reviewExec(t, db, `INSERT INTO manager_task_card_followers(workspace_id,task_id,kind,subject_id,group_epoch) VALUES($1,$2,'web_group',$3,1)`, w, task, group)
	targets := json.RawMessage(fmt.Sprintf(`[{"conversation_id":%q}]`, secondConversation))
	if err := managerrepo.SnapshotTriggerNotificationsTx(ctx, tx, trigger, task, 1, targets); err != nil {
		t.Fatal(err)
	}
	if err := tx.Commit(); err != nil {
		t.Fatal(err)
	}
	endNoticeExecution(t, db, source)
	reviewExec(t, db, `UPDATE manager_turns SET status='failed',error='{"code":"event_persistence_failed","message":"private runtime error"}' WHERE input_id=$1`, source)
	if err := store.MaterializeTriggerNotifications(ctx); err != nil {
		t.Fatal(err)
	}
	var notice, taskSession string
	if err := db.QueryRow(`SELECT n.id,i.session_id FROM manager_trigger_notifications n JOIN manager_inputs i ON i.id=n.source_input_id
 WHERE n.source_input_id=$1 AND n.conversation_id=$2`, source, conversation).Scan(&notice, &taskSession); err != nil {
		t.Fatal(err)
	}
	firstPrompt := finishGroupReport(t, store, source, conversation, "甲群回告")
	secondPrompt := finishGroupReport(t, store, source, secondConversation, "乙群回告")
	var secondNotice string
	if err := db.QueryRow(`SELECT id FROM manager_trigger_notifications WHERE source_input_id=$1 AND conversation_id=$2`, source, secondConversation).Scan(&secondNotice); err != nil {
		t.Fatal(err)
	}
	reminderTrigger, reminderEvent, reminderNotice := manager.NewID(), manager.NewID(), manager.NewID()
	reviewExec(t, db, `INSERT INTO manager_triggers(id,workspace_id,agent_id,kind,config,allowed_actions,created_by)
 VALUES($1,$2,$3,'schedule','{}','["send_message"]',$4)`, reminderTrigger, w, agent, owner)
	reviewExec(t, db, `INSERT INTO manager_trigger_events(id,trigger_id,workspace_id,agent_id,binding_version,event_id,body_hash,action,payload,occurred_at)
 VALUES($1,$2,$3,$4,1,'reminder',$5,'send_message','{}',now())`, reminderEvent, reminderTrigger, w, agent, strings.Repeat("a", 64))
	reviewExec(t, db, `INSERT INTO manager_trigger_notifications(id,reminder_event_id,conversation_id,trigger_id,trigger_version,target,text,result_status,status,confirmed_at)
 SELECT $1,$2,conversation_id,$3,1,target,'fixed reminder','scheduled_reminder','sent',now() FROM manager_trigger_notifications WHERE id=$4`,
		reminderNotice, reminderEvent, reminderTrigger, notice)

	newInput := manager.NewID()
	reviewExec(t, db, `INSERT INTO manager_inputs(id,workspace_id,session_id,submitted_by,admission_epoch,seq,text,status)
 VALUES($1,$2,$3,$4,1,2,'new private input','processed')`, newInput, w, taskSession, owner)
	reviewExec(t, db, `INSERT INTO manager_turns(id,workspace_id,session_id,input_id,turn_no,assignment_id,generation,status,result_summary,finished_at)
 SELECT $1,workspace_id,session_id,$2,2,assignment_id,generation,'completed','new private result',now() FROM manager_turns WHERE input_id=$3`,
		manager.NewID(), newInput, source)

	engine := manager.NewID()
	secret := strings.Repeat("q", 40)
	m := &manager.Service{Store: store, CursorSecret: []byte(secret)}
	if err := store.RegisterEngine(ctx, manager.Engine{ID: engine, HostID: "trigger-results", Endpoint: "http://127.0.0.1:1", Capacity: 10}); err != nil {
		t.Fatal(err)
	}
	startChat := func(g string) manager.DelegationIdentity {
		t.Helper()
		msg, _, e := m.PostWebGroupMessage(ctx, w, member, g, "ask-for-trigger-result", manager.WebGroupPost{Text: "刚才那次任务为什么失败", MentionAgentIDs: []string{agent}})
		if e != nil {
			t.Fatal(e)
		}
		if e = store.ProcessWebGroupInbox(ctx); e != nil {
			t.Fatal(e)
		}
		if e = store.Dispatch(ctx); e != nil {
			t.Fatal(e)
		}
		id := manager.DelegationIdentity{EngineID: engine}
		var input string
		e = db.QueryRow(`SELECT s.id,s.assignment_id,s.generation,i.id FROM manager_web_group_inbox q
 JOIN manager_inputs i ON i.id=q.input_id JOIN manager_sessions s ON s.id=i.session_id WHERE q.message_id=$1`, msg.ID).
			Scan(&id.SessionID, &id.AssignmentID, &id.Generation, &input)
		if e != nil {
			t.Fatal(e)
		}
		reviewStartTurn(t, db, w, id.SessionID, input, id.AssignmentID, id.Generation)
		id.InputID = input
		return id
	}
	token := startChat(group)
	secondToken := startChat(secondGroup)
	work := func(id manager.DelegationIdentity) manager.WorkScope {
		return manager.WorkScope{Identity: id, InputID: id.InputID}
	}
	query := manager.WorkArguments{TaskID: task}
	for id, expected := range map[manager.DelegationIdentity]string{token: expectedTriggerNotice(t, firstPrompt, "甲群回告"), secondToken: expectedTriggerNotice(t, secondPrompt, "乙群回告")} {
		raw, e := store.WorkTool(ctx, work(id), "get_card", query)
		if e != nil {
			t.Fatal(e)
		}
		var result map[string]any
		channelTestRequire(t, json.Unmarshal(raw.(json.RawMessage), &result))
		if result["result"] != expected || result["published_at"] == nil || result["result_status"] != "failed" || result["can_manage"] != false || result["requirements"] != nil || result["business_state"] == nil || strings.Contains(string(raw.(json.RawMessage)), "private") {
			t.Fatal(result)
		}
		list, e := store.WorkTool(ctx, work(id), "list_task_cards", manager.WorkArguments{BusinessState: "all"})
		channelTestRequire(t, e)
		data, e := json.Marshal(list)
		channelTestRequire(t, e)
		encodedExpected, e := json.Marshal(expected)
		channelTestRequire(t, e)
		if !strings.Contains(string(data), string(encodedExpected)) || strings.Contains(string(data), "private") || strings.Contains(string(data), "fixed reminder") {
			t.Fatal(string(data))
		}
		if _, e = store.WorkTool(ctx, work(id), "stop_card", query); e == nil {
			t.Fatal("group member stopped trigger")
		}
	}
	other := startChat(otherGroup)
	if _, e := store.WorkTool(ctx, work(other), "get_card", query); e == nil {
		t.Fatal("other group saw card")
	}
	channelTestRequire(t, m.ChangeCardFollower(ctx, w, owner, task, manager.CardFollowerChange{ID: secondGroup, Kind: "web_group", Version: 1, Remove: true}))
	if _, e := store.WorkTool(ctx, work(secondToken), "get_card", query); e == nil {
		t.Fatal("revoked group saw card")
	}
	reviewExec(t, db, `UPDATE manager_trigger_notifications SET status='unknown' WHERE id=$1`, notice)
	raw, err := store.WorkTool(ctx, work(token), "get_card", query)
	channelTestRequire(t, err)
	if strings.Contains(string(raw.(json.RawMessage)), "甲群回告") {
		t.Fatal("unconfirmed delivery disclosed")
	}

}

func TestTriggerNotificationReceiptUnknownNeverResends(t *testing.T) {
	db, store, _, _, _, _, input := triggerNoticeFixture(t)
	ctx := context.Background()
	endNoticeExecution(t, db, input)
	const summary = "**代码变更**\n\n- 提交 `40d77a3`\n  - token=secret"
	reviewExec(t, db, `UPDATE manager_turns SET result_summary=$2 WHERE input_id=$1`, input, summary)
	// Simulate the IM outbox after the report turn. Delivery receipts do not
	// depend on the original execution or a second model run.
	reviewExec(t, db, `INSERT INTO manager_trigger_notifications(id,task_id,source_input_id,conversation_id,trigger_id,trigger_version,target,text,result_status,content_format)
 SELECT gen_random_uuid(),task_id,$1,conversation_id,trigger_id,trigger_version,target||'{"provider":"feishu","binding_id":"11111111-1111-4111-8111-111111111111","chat_id":"real-group","generation":1}'::jsonb,
 $2,'completed','markdown' FROM manager_trigger_notification_targets`, input, strings.ReplaceAll(summary, "token=secret", "[已隐藏]"))
	ds, e := store.ClaimTriggerNotifications(ctx, 10)
	if e != nil || len(ds) != 1 {
		t.Fatal(ds, e)
	}
	d := ds[0]
	const want = "**代码变更**\n\n- 提交 `40d77a3`\n  - [已隐藏]"
	if d.Format != "markdown" || d.Text != want || d.ArtifactID != "" || d.Provider != "feishu" || d.ChatID != "real-group" {
		t.Fatalf("unexpected claimed notification: format=%q provider=%q chat=%q text=%q", d.Format, d.Provider, d.ChatID, d.Text)
	}
	// A fixture represents a send already authorized before a later revocation.
	digest := strings.Repeat("a", 64)
	if _, e = db.Exec(`UPDATE manager_trigger_notifications SET status='sending',attempt_target_digest=$2,authorized_at=now(),lease_until=now()-interval '1 minute'WHERE id=$1`, d.ID, digest); e != nil {
		t.Fatal(e)
	}
	ds, e = store.ClaimTriggerNotifications(ctx, 10)
	if e != nil || len(ds) != 0 {
		t.Fatal("unknown resent", ds, e)
	}
	v := manager.DeliveryCompletion{LeaseToken: d.LeaseToken, TargetDigest: digest, Status: "sent", ProviderMessageID: "real-message", EvidenceType: "send_response", EvidenceID: "real-message"}
	bad := v
	bad.TargetDigest = strings.Repeat("b", 64)
	if store.CompleteTriggerNotification(ctx, d.ID, bad) == nil {
		t.Fatal("bad digest")
	}
	if e = store.CompleteTriggerNotification(ctx, d.ID, v); e != nil {
		t.Fatal(e)
	}
	if e = store.CompleteTriggerNotification(ctx, d.ID, v); e != nil {
		t.Fatal(e)
	}
	bad = v
	bad.ProviderMessageID = "different-message"
	bad.EvidenceID = "different-message"
	if store.CompleteTriggerNotification(ctx, d.ID, bad) == nil {
		t.Fatal("conflicting message evidence accepted")
	}
	var status string
	var receipts int
	if e = db.QueryRow(`SELECT status FROM manager_trigger_notifications WHERE id=$1`, d.ID).Scan(&status); e != nil || status != "sent" {
		t.Fatal(status, e)
	}
	if e = db.QueryRow(`SELECT count(*)FROM manager_trigger_notification_receipts WHERE notification_id=$1`, d.ID).Scan(&receipts); e != nil || receipts != 1 {
		t.Fatal(receipts, e)
	}
	ds, e = store.ClaimTriggerNotifications(ctx, 10)
	if e != nil || len(ds) != 0 {
		t.Fatal(ds, e)
	}
}

func TestTriggerNoticeUsesAdmittedDestinationNotOriginalManager(t *testing.T) {
	db, store, workspace, actor, employee, conv, input := triggerNoticeFixture(t)
	ctx := t.Context()
	var trigger, group string
	if err := db.QueryRow(`SELECT s.trigger_id,c.web_group_id FROM manager_inputs i JOIN manager_sessions s ON s.id=i.session_id
 JOIN manager_conversations c ON c.id=$2 WHERE i.id=$1`, input, conv).Scan(&trigger, &group); err != nil {
		t.Fatal(err)
	}
	// A configuration edit is not a retry with fresh authority. Removing the
	// administrator cannot change an already approved, still-live audience.
	reviewExec(t, db, `UPDATE manager_triggers SET version=version+1 WHERE id=$1`, trigger)
	reviewExec(t, db, `UPDATE platform_members SET status='disabled' WHERE workspace_id=$1 AND user_id=$2`, workspace, actor)
	var manages bool
	if err := db.QueryRow("SELECT platform_can_manage_agent($1,$2,$3)", workspace, employee, actor).Scan(&manages); err != nil || manages {
		t.Fatal(manages, err)
	}
	endNoticeExecution(t, db, input)
	if err := store.MaterializeTriggerNotifications(ctx); err != nil {
		t.Fatal(err)
	}
	finishGroupReport(t, store, input, conv, "已汇报")
	var status, dest string
	if err := db.QueryRow(`SELECT status,target->>'web_group_id' FROM manager_trigger_notifications WHERE source_input_id=$1`, input).Scan(&status, &dest); err != nil || status != "sent" || dest != group {
		t.Fatal(status, dest, err)
	}
}
