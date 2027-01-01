package repository

import (
	"bytes"
	"context"
	"crypto/hmac"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	managerrepo "github.com/unrealm-ai/kikonow/backend/internal/manager/repository"
	manager "github.com/unrealm-ai/kikonow/backend/internal/manager/service"
	"github.com/unrealm-ai/kikonow/backend/internal/platform/service"
	"github.com/unrealm-ai/kikonow/backend/internal/webgw/webhook"
)

func TestPhase4LongTermMemoryOrgLookupAndCompactionCheckpoints(t *testing.T) {
	ctx := context.Background()
	db, sessions, _, w, owner, devAgent, _ := managerFixture(t)
	store := sessions.Store.(*managerrepo.Store)

	// 1. Long-term memory upsert, subject_key merge, search, expiry filter, and delete.
	m1, err := sessions.UpsertEmployeeMemory(ctx, w, owner, devAgent, manager.RememberMemoryInput{
		MemoryKind: manager.MemoryKindEpisodic,
		SubjectKey: "pref:release-window",
		Title:      "发布窗口约定",
		Content:    "核心服务仅在周二、周四上午发布",
	})
	if err != nil {
		t.Fatalf("upsert memory 1: %v", err)
	}
	// Upsert with same subject_key updates in place without creating duplicates.
	m1Updated, err := sessions.UpsertEmployeeMemory(ctx, w, owner, devAgent, manager.RememberMemoryInput{
		MemoryKind: manager.MemoryKindEpisodic,
		SubjectKey: "pref:release-window",
		Title:      "发布窗口更新",
		Content:    "核心服务仅在周三下午发布，需老板审批",
	})
	if err != nil || m1Updated.ID != m1.ID {
		t.Fatalf("expected subject_key upsert to update same row, got %+v vs %+v (%v)", m1Updated, m1, err)
	}
	// Insert an expired memory directly to verify expiration filtering.
	expiredID := service.NewID()
	if _, err = db.Exec(`INSERT INTO manager_employee_memories(id,workspace_id,agent_id,memory_kind,subject_key,title,content,valid_until)
 VALUES($1,$2,$3,'episodic','temp:expired','过期事项','周三下午临时通知',now()-interval '1 hour')`, expiredID, w, devAgent); err != nil {
		t.Fatal(err)
	}
	found, err := sessions.SearchEmployeeMemories(ctx, w, owner, devAgent, manager.MemorySearchQuery{
		Query:      "周三下午",
		MemoryKind: manager.MemoryKindEpisodic,
	})
	if err != nil || len(found) != 1 || found[0].ID != m1.ID {
		t.Fatalf("expected only active updated memory matching query, got %+v (%v)", found, err)
	}
	if err = sessions.DeleteEmployeeMemory(ctx, w, owner, devAgent, m1.ID); err != nil {
		t.Fatalf("delete memory: %v", err)
	}

	// 2. Org directory lookup (people + direct_manager_id + department leader_ids + AI employees).
	bindingID := service.NewID()
	if _, err = db.Exec(`INSERT INTO platform_channel_bindings(id,workspace_id,agent_id,provider,connection_generation,rules_version,config_revision,enabled,app_id,external_tenant_id,bot_open_id,credential_ciphertext,trigger,history,access)
 VALUES($1,$2,$3,'feishu',1,1,1,true,'cli_org_test','tenant-1','bot-1','\x01','{}','{}','{"mode":"all"}')`, bindingID, w, devAgent); err != nil {
		t.Fatal(err)
	}
	if _, err = db.Exec(`INSERT INTO platform_channel_directory_state(binding_id,identity_epoch,connection_generation,external_tenant_id,full_snapshot,last_result,expires_at)
 VALUES($1,1,1,'tenant-1',true,'ready',now()+interval '1 hour')`, bindingID); err != nil {
		t.Fatal(err)
	}
	if _, err = db.Exec(`INSERT INTO platform_channel_directory_users(binding_id,user_id,display_name,status,department_ids,memberships_known,direct_manager_id,direct_manager_known)
 VALUES($1,'u_bob','Bob Boss','active','["dep_eng"]'::jsonb,true,NULL,true),
       ($1,'u_alice','Alice Dev','active','["dep_eng"]'::jsonb,true,'u_bob',true)`, bindingID); err != nil {
		t.Fatal(err)
	}
	if _, err = db.Exec(`INSERT INTO platform_channel_directory_departments(binding_id,department_id,display_name,parent_id,leader_ids,leaders_known)
 VALUES($1,'dep_eng','Platform Engineering','', '["u_bob"]'::jsonb,true)`, bindingID); err != nil {
		t.Fatal(err)
	}
	orgRes, err := sessions.LookupWorkspaceOrg(ctx, w, owner, "Alice", "all", 15)
	if err != nil || len(orgRes.People) != 1 || orgRes.People[0].DirectManagerName != "Bob Boss" {
		t.Fatalf("unexpected org lookup for Alice: %+v (%v)", orgRes, err)
	}
	depRes, err := sessions.LookupWorkspaceOrg(ctx, w, owner, "Engineering", "departments", 15)
	if err != nil || len(depRes.Departments) != 1 || len(depRes.Departments[0].LeaderNames) != 1 || depRes.Departments[0].LeaderNames[0] != "Bob Boss" {
		t.Fatalf("unexpected department leader lookup: %+v (%v)", depRes, err)
	}
	empRes, err := sessions.LookupWorkspaceOrg(ctx, w, owner, "", "employees", 15)
	if err != nil || len(empRes.Employees) == 0 {
		t.Fatalf("expected AI employees in org lookup, got %+v (%v)", empRes, err)
	}

	// 3. Cross-conversation task card memory recall.
	conv, err := sessions.ResolveWebConversation(ctx, w, owner, devAgent)
	if err != nil {
		t.Fatal(err)
	}
	chatSession, _, err := sessions.CreateSession(ctx, w, owner, "mem-chat", manager.CreateSession{
		ConversationID: conv.ID, Mode: "chat", Input: &struct {
			Text string `json:"text"`
		}{Text: "回顾历史任务"},
	})
	if err != nil {
		t.Fatal(err)
	}
	histTaskID := service.NewID()
	if _, err = db.Exec(`INSERT INTO manager_tasks(id,workspace_id,conversation_id,source_chat_session_id,source_chat_input_id,agent_id,card_title,card_edition,planning_state)
 VALUES($1,$2,$3,$4,$5,$6,'支付网关重试改造',1,'started')`, histTaskID, w, conv.ID, chatSession.ID, chatSession.InitialInputID, devAgent); err != nil {
		t.Fatal(err)
	}
	if _, err = db.Exec(`INSERT INTO manager_task_card_editions(task_id,edition,requirements,state,result,progress)
 VALUES($1,1,'增加幂等键','delivered','已上线，零重复扣款','{}'::jsonb)`, histTaskID); err != nil {
		t.Fatal(err)
	}
	if _, err = sessions.SaveTaskPlan(ctx, w, owner, histTaskID, manager.SaveTaskPlanInput{
		BasePlanVersion: 0,
		Summary:         "支付幂等改造最终计划",
		Nodes:           []manager.TaskPlanNode{{NodeKey: "code", Title: "实现幂等键", NodeKind: manager.PlanNodeSwarmAgent, Status: "passed"}},
	}); err != nil {
		t.Fatal(err)
	}
	recalled, err := sessions.RecallEmployeeTaskMemories(ctx, w, owner, devAgent, "支付网关", 10)
	if err != nil || len(recalled) != 1 || recalled[0].TaskID != histTaskID || recalled[0].LatestPlanVersion != 1 || recalled[0].Result != "已上线，零重复扣款" {
		t.Fatalf("unexpected recalled task memories: %+v (%v)", recalled, err)
	}

	// 4. Cross-harness compaction checkpoint + auto memory graduation + HarnessConfig context_window & summary plumbing.
	if _, err = db.Exec(`UPDATE platform_model_profiles SET context_window=256000 WHERE id=(SELECT model_profile_id FROM platform_agents WHERE id=$1)`, devAgent); err != nil {
		t.Fatal(err)
	}
	if _, err = db.Exec(`UPDATE platform_model_profile_versions SET context_window=256000 WHERE profile_id=(SELECT model_profile_id FROM platform_agents WHERE id=$1)`, devAgent); err != nil {
		t.Fatal(err)
	}
	cp, err := sessions.SaveCompactionCheckpoint(ctx, chatSession.ID, manager.SaveCompactionCheckpointInput{
		Harness:         "codex",
		TurnCount:       14,
		EstimatedTokens: 195000,
		ContextWindow:   256000,
		Summary:         "已完成支付幂等改造，等待下一批需求。",
		PreservedTaskCards: []manager.PreservedTaskCard{
			{TaskID: histTaskID, Title: "支付网关重试改造", State: "delivered", PlanVersion: 1},
		},
		ExtractedMemories: []manager.RememberMemoryInput{{
			MemoryKind: manager.MemoryKindTaskCard,
			SubjectKey: "task:" + histTaskID,
			Title:      "支付重试幂等经验",
			Content:    "上游回调可能重复投递，必须以 order_id+attempt 建唯一索引。",
		}},
	})
	if err != nil || len(cp.ExtractedMemoryIDs) != 1 {
		t.Fatalf("save compaction checkpoint: %+v %v", cp, err)
	}
	graduated, err := sessions.SearchEmployeeMemories(ctx, w, owner, devAgent, manager.MemorySearchQuery{
		Query:      "唯一索引",
		MemoryKind: manager.MemoryKindTaskCard,
	})
	if err != nil || len(graduated) != 1 || graduated[0].ID != cp.ExtractedMemoryIDs[0] {
		t.Fatalf("expected compaction extracted memory to graduate to long-term memory, got %+v (%v)", graduated, err)
	}
	// Verify HarnessConfig includes both configured ContextWindow (256000) and CompactionSummary.
	engID := service.NewID()
	if err = store.RegisterEngine(ctx, manager.Engine{ID: engID, HostID: "p4-host", Endpoint: "http://127.0.0.1:1", Capacity: 4}); err != nil {
		t.Fatal(err)
	}
	assignID, turnID := service.NewID(), service.NewID()
	if _, err = db.Exec(`UPDATE manager_sessions SET engine_id=$2,assignment_id=$3,generation=2,active_turn_id=NULL WHERE id=$1`, chatSession.ID, engID, assignID); err != nil {
		t.Fatal(err)
	}
	if _, err = db.Exec(`INSERT INTO manager_turns(id,workspace_id,session_id,input_id,turn_no,status,assignment_id,generation) VALUES($1,$2,$3,$4,1,'running',$5,2)`, turnID, w, chatSession.ID, chatSession.InitialInputID, assignID); err != nil {
		t.Fatal(err)
	}
	if _, err = db.Exec(`UPDATE manager_sessions SET active_turn_id=$2 WHERE id=$1`, chatSession.ID, turnID); err != nil {
		t.Fatal(err)
	}
	if _, err = db.Exec(`UPDATE manager_inputs SET status='started',turn_id=$2 WHERE id=$1`, chatSession.InitialInputID, turnID); err != nil {
		t.Fatal(err)
	}
	hcfg, _, err := store.HarnessConfig(ctx, engID, chatSession.ID, assignID, 2, *chatSession.InitialInputID)
	if err != nil {
		t.Fatalf("HarnessConfig with compaction & context_window: %v", err)
	}
	if hcfg.Configuration.ContextWindow != 256000 || hcfg.CompactionSummary != cp.Summary {
		t.Fatalf("expected context_window=256000 and compaction_summary=%q, got window=%d summary=%q", cp.Summary, hcfg.Configuration.ContextWindow, hcfg.CompactionSummary)
	}
}

func TestPhase4ProactiveWatchdogAndBusinessEventBusRouting(t *testing.T) {
	ctx := context.Background()
	db, sessions, _, w, owner, devAgent, _ := managerFixture(t)
	store := sessions.Store.(*managerrepo.Store)

	// 1. Setup task card with stalled step run, expired human confirmation, and overdue deadline.
	conv, err := sessions.ResolveWebConversation(ctx, w, owner, devAgent)
	if err != nil {
		t.Fatal(err)
	}
	chatSession, _, err := sessions.CreateSession(ctx, w, owner, "wd-chat", manager.CreateSession{
		ConversationID: conv.ID, Mode: "chat", Input: &struct {
			Text string `json:"text"`
		}{Text: "监控任务进度"},
	})
	if err != nil {
		t.Fatal(err)
	}
	taskID := service.NewID()
	if _, err = db.Exec(`INSERT INTO manager_tasks(id,workspace_id,conversation_id,source_chat_session_id,source_chat_input_id,agent_id,card_title,card_edition,planning_state,due_at)
 VALUES($1,$2,$3,$4,$5,$6,'巡检超时验证卡',1,'started',now()-interval '10 minutes')`, taskID, w, conv.ID, chatSession.ID, chatSession.InitialInputID, devAgent); err != nil {
		t.Fatal(err)
	}
	if _, err = db.Exec(`INSERT INTO manager_task_card_editions(task_id,edition,requirements,state,result,progress)
 VALUES($1,1,'验证主动推进','working','','{}'::jsonb)`, taskID); err != nil {
		t.Fatal(err)
	}
	if _, err = sessions.SaveTaskPlan(ctx, w, owner, taskID, manager.SaveTaskPlanInput{
		BasePlanVersion: 0,
		Summary:         "巡检计划",
		Nodes:           []manager.TaskPlanNode{{NodeKey: "work", Title: "后台任务", NodeKind: manager.PlanNodeSwarmAgent}},
	}); err != nil {
		t.Fatal(err)
	}
	runs, err := sessions.DispatchSwarmSteps(ctx, w, owner, taskID, manager.DispatchStepsInput{
		Steps: []manager.DispatchStepSpec{{NodeKey: "work", Archetype: "coder", Instructions: "long step"}},
	})
	if err != nil || len(runs) != 1 {
		t.Fatalf("dispatch step: %+v %v", runs, err)
	}
	// Backdate step run so it exceeds timeout_seconds.
	if _, err = db.Exec(`UPDATE manager_task_step_runs SET started_at=now()-interval '2 hours',timeout_seconds=60 WHERE id=$1`, runs[0].ID); err != nil {
		t.Fatal(err)
	}
	// Seed an expired pending human confirmation on the same task card.
	turnID := service.NewID()
	if _, err = db.Exec(`INSERT INTO manager_turns(id,workspace_id,session_id,input_id,turn_no,status,assignment_id,generation,finished_at) VALUES($1,$2,$3,$4,1,'completed',$5,1,now())`, turnID, w, chatSession.ID, chatSession.InitialInputID, service.NewID()); err != nil {
		t.Fatal(err)
	}
	hrID := service.NewID()
	if _, err = db.Exec(`INSERT INTO manager_human_requests(
 id,workspace_id,session_id,agent_id,turn_id,input_id,authority_input_id,recipient,rules_version,question,stop_revision,state,fenced_at,card_task_id,card_edition,expires_at,escalation_candidate_id)
 VALUES($1,$2,$3,$4,$5,$6,$6,'{"kind":"web"}'::jsonb,1,'{"question":"请确认","answer_type":"decision"}'::jsonb,0,'pending',now(),$7,1,now()-interval '5 minutes','vp-eng')`,
		hrID, w, chatSession.ID, devAgent, turnID, chatSession.InitialInputID, taskID); err != nil {
		t.Fatal(err)
	}

	// Run proactive watchdog pass #1: expects 1 stalled step, 1 timed-out confirmation, and 1 overdue task.
	summary1, err := store.RunProactiveWatchdogPass(ctx)
	if err != nil {
		t.Fatalf("watchdog pass 1: %v", err)
	}
	if summary1.TimedOutSteps != 1 || summary1.TimedOutConfirmations != 1 || summary1.DueTasks != 1 {
		t.Fatalf("unexpected watchdog summary: %+v", summary1)
	}
	// Verify all three orchestrator_wake inputs arrived with expected kinds and escalation target.
	rows, err := db.Query(`SELECT text FROM manager_inputs WHERE session_id=$1 AND source_kind='orchestrator_wake' ORDER BY seq ASC`, chatSession.ID)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = rows.Close() }()
	var joined strings.Builder
	for rows.Next() {
		var txt string
		if err = rows.Scan(&txt); err != nil {
			t.Fatal(err)
		}
		joined.WriteString(txt)
	}
	if err = rows.Err(); err != nil {
		t.Fatal(err)
	}
	allWakes := joined.String()
	for _, want := range []string{"step_timeout", "human_confirmation_timeout", "vp-eng", "task_due"} {
		if !strings.Contains(allWakes, want) {
			t.Fatalf("expected watchdog wakes to include %q, got: %s", want, allWakes)
		}
	}
	// Run proactive watchdog pass #2 immediately: must be idempotent (0 duplicate wakes).
	summary2, err := store.RunProactiveWatchdogPass(ctx)
	if err != nil {
		t.Fatalf("watchdog pass 2: %v", err)
	}
	if summary2.TimedOutSteps != 0 || summary2.TimedOutConfirmations != 0 || summary2.DueTasks != 0 {
		t.Fatalf("expected idempotent 0 wakeups on pass 2, got %+v", summary2)
	}

	// 2. Workspace Business Event Bus conditional routing & webgw/webhook HTTP ingestion!
	secret := "kiko-route-secret-123"
	route, err := sessions.CreateEventRoute(ctx, w, owner, manager.WorkspaceEventRouteCreate{
		Name:          "Critical Alert Triage",
		SourceKind:    "webhook",
		EventType:     "alert.*",
		TargetAgentID: devAgent,
		MatchRules: []manager.EventMatchRule{
			{Path: "alert.severity", Op: "eq", Value: "critical"},
			{Path: "alert.service", Op: "prefix", Value: "pay"},
		},
		PromptTemplate: "收到严重告警 [{{event_type}}]：{{payload}}",
		Secret:         secret,
	})
	if err != nil || !route.HasSecret {
		t.Fatalf("create event route: %+v %v", route, err)
	}

	mux := http.NewServeMux()
	webhook.Handler{Manager: sessions}.Routes(mux)

	// 2a. Matching payload with WRONG secret -> 401 invalid_event_signature.
	critBody := []byte(`{"alert":{"severity":"critical","service":"payments-api"}}`)
	reqBad := httptest.NewRequest(http.MethodPost, "/api/v1/webhooks/workspaces/"+w+"/events?source=webhook&event_type=alert.fired", bytes.NewReader(critBody))
	reqBad.Header.Set("Authorization", "Bearer wrong-secret")
	recBad := httptest.NewRecorder()
	mux.ServeHTTP(recBad, reqBad)
	if recBad.Code != http.StatusUnauthorized {
		t.Fatalf("expected 401 on wrong secret, got %d body=%s", recBad.Code, recBad.Body.String())
	}

	// 2b. Non-matching payload (severity=info) -> 202 with matched_count=0 (recorded as unmatched).
	infoBody := []byte(`{"alert":{"severity":"info","service":"payments-api"}}`)
	reqInfo := httptest.NewRequest(http.MethodPost, "/api/v1/webhooks/workspaces/"+w+"/events?source=webhook&event_type=alert.fired", bytes.NewReader(infoBody))
	recInfo := httptest.NewRecorder()
	mux.ServeHTTP(recInfo, reqInfo)
	if recInfo.Code != http.StatusAccepted {
		t.Fatalf("expected 202 on unmatched event, got %d body=%s", recInfo.Code, recInfo.Body.String())
	}
	var infoRes manager.IngestWorkspaceEventResult
	if err = json.Unmarshal(recInfo.Body.Bytes(), &infoRes); err != nil || infoRes.MatchedCount != 0 {
		t.Fatalf("expected matched_count=0 for info alert, got %+v (%v)", infoRes, err)
	}

	// 2c. Matching payload with valid HMAC-SHA256 signature header -> 202 matched & dispatched!
	mac := hmac.New(sha256.New, []byte(manager.HashEventSecret(secret)))
	_, _ = mac.Write(critBody)
	sig := "sha256=" + hex.EncodeToString(mac.Sum(nil))
	reqGood := httptest.NewRequest(http.MethodPost, "/api/v1/webhooks/workspaces/"+w+"/events?source=webhook&event_type=alert.fired", bytes.NewReader(critBody))
	reqGood.Header.Set("X-Kiko-Event-Signature", sig)
	reqGood.Header.Set("X-Kiko-Event-ID", "evt-001")
	recGood := httptest.NewRecorder()
	mux.ServeHTTP(recGood, reqGood)
	if recGood.Code != http.StatusAccepted {
		t.Fatalf("expected 202 on signed matched event, got %d body=%s", recGood.Code, recGood.Body.String())
	}
	var goodRes manager.IngestWorkspaceEventResult
	if err = json.Unmarshal(recGood.Body.Bytes(), &goodRes); err != nil || goodRes.MatchedCount != 1 || len(goodRes.Deliveries) != 1 || goodRes.Deliveries[0].DispatchedInputID == nil {
		t.Fatalf("expected 1 matched dispatched event, got %+v (%v)", goodRes, err)
	}
	var dispatchedText string
	if err = db.QueryRow(`SELECT text FROM manager_inputs WHERE id=$1`, *goodRes.Deliveries[0].DispatchedInputID).Scan(&dispatchedText); err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(dispatchedText, "收到严重告警 [alert.fired]") || !strings.Contains(dispatchedText, "payments-api") {
		t.Fatalf("unexpected rendered event prompt: %s", dispatchedText)
	}
	deliveries, err := sessions.ListEventDeliveries(ctx, w, owner, 20)
	if err != nil || len(deliveries) != 2 {
		t.Fatalf("expected 2 delivery audit rows (1 unmatched + 1 matched), got %+v (%v)", deliveries, err)
	}
}
