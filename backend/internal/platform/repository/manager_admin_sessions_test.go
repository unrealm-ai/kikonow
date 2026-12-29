package repository

import (
	"context"
	"encoding/json"
	"net/http/httptest"
	"net/url"
	"strconv"
	"testing"
	"time"

	manager "github.com/unrealm-ai/kikonow/backend/internal/manager/service"
	"github.com/unrealm-ai/kikonow/backend/internal/platform/service"
)

func TestManagerAdminSessionsHTTPAndAuthorization(t *testing.T) {
	db, m, mux, w1, adminID, agent1, adminCookie := managerFixture(t)
	ctx := context.Background()

	// Make actor a platform admin and create a second regular user in a separate workspace.
	reviewExec(t, db, `UPDATE platform_accounts SET is_platform_admin=true WHERE id=$1`, adminID)
	otherUser := manager.NewID()
	otherToken := "other-user-session-token"
	reviewExec(t, db, `INSERT INTO platform_accounts(id,email,name,password_hash,is_platform_admin) VALUES($1,'tester@example.test','Test User','fixture',false)`, otherUser)
	reviewExec(t, db, `INSERT INTO platform_sessions(token_hash,account_id,expires_at) VALUES($1,$2,$3)`, service.HashToken(otherToken), otherUser, time.Now().Add(time.Hour))
	otherCookie := "kiko_session=" + otherToken

	w2 := manager.NewID()
	reviewExec(t, db, `INSERT INTO platform_workspaces(id,name,description) VALUES($1,'Other Workspace','')`, w2)
	reviewExec(t, db, `INSERT INTO platform_members(workspace_id,user_id,role,status) VALUES($1,$2,'owner','active')`, w2, otherUser)
	models := &service.ModelService{Store: NewModelStore(db), Prober: modelProbeStub{}, Secret: []byte("test-model-secret-at-least-thirty-two-bytes"), NormalizeEndpoint: func(_ string, url string) (string, error) { return url, nil }}
	m2 := saveTestModel(t, models, w2, otherUser)
	agent2Obj, err := (&service.AgentService{Store: NewAgentStore(db)}).Create(ctx, w2, otherUser, service.AgentCreate{
		Name: "Sales Bot", Instruction: "sales prompt", ModelProfileID: m2.ID,
	})
	if err != nil {
		t.Fatal(err)
	}
	agent2 := agent2Obj.ID

	// Workspace 1: admin's own chat session (completed).
	c1, err := m.CreateConversation(ctx, w1, adminID, manager.CreateConversation{AgentID: agent1})
	if err != nil {
		t.Fatal(err)
	}
	chat1, _, err := m.CreateSession(ctx, w1, adminID, "admin-chat-1", manager.CreateSession{
		ConversationID: c1.ID, Mode: "chat",
		Input: &struct {
			Text string `json:"text"`
		}{Text: "Admin hello question"},
	})
	if err != nil {
		t.Fatal(err)
	}

	// Workspace 2: otherUser's private chat + spawned task sub-session (with error turn).
	c2, err := m.CreateConversation(ctx, w2, otherUser, manager.CreateConversation{AgentID: agent2})
	if err != nil {
		t.Fatal(err)
	}
	reviewExec(t, db, `UPDATE manager_conversations SET title='Customer QA Chat' WHERE id=$1`, c2.ID)
	chat2, _, err := m.CreateSession(ctx, w2, otherUser, "other-chat-1", manager.CreateSession{
		ConversationID: c2.ID, Mode: "chat",
		Input: &struct {
			Text string `json:"text"`
		}{Text: "Why did my invoice fail?"},
	})
	if err != nil {
		t.Fatal(err)
	}
	task2, _, err := m.CreateSession(ctx, w2, otherUser, "other-task-1", manager.CreateSession{
		ConversationID: c2.ID, Mode: "task",
		Input: &struct {
			Text string `json:"text"`
		}{Text: "Check invoice status"},
	})
	if err != nil {
		t.Fatal(err)
	}

	// Seed an official model session configuration with empty-string model_profile_id
	// to ensure PostgreSQL does not eagerly cast "" to uuid during JOIN evaluation.
	officialModelID := manager.NewID()
	reviewExec(t, db, `INSERT INTO platform_proxy_models(id,name,protocol,base_url,upstream_model_id,input_price_units,output_price_units,enabled,is_default,validated,version,tested_at,updated_by)
		VALUES($1,'Official QA Model','chat_completions','https://official.example.test/v1','official-qa',10000000,40000000,true,false,true,1,now(),$2)`, officialModelID, adminID)
	reviewExec(t, db, `UPDATE manager_sessions SET configuration = configuration || jsonb_build_object('platform_model_id',$2::text,'model_profile_id','') WHERE id=$1`, chat2.ID, officialModelID)

	// Seed turns and reliable events on chat2 and task2 after initial session events.
	turnChat2 := manager.NewID()
	turnTask2 := manager.NewID()
	assignID := manager.NewID()
	var chat2BaseSeq, task2BaseSeq int64
	if err = db.QueryRowContext(ctx, `SELECT last_event_seq FROM manager_sessions WHERE id=$1`, chat2.ID).Scan(&chat2BaseSeq); err != nil {
		t.Fatal(err)
	}
	if err = db.QueryRowContext(ctx, `SELECT last_event_seq FROM manager_sessions WHERE id=$1`, task2.ID).Scan(&task2BaseSeq); err != nil {
		t.Fatal(err)
	}
	reviewExec(t, db, `INSERT INTO manager_turns(id,workspace_id,session_id,input_id,turn_no,assignment_id,generation,status,result_summary,finished_at)
		VALUES($1,$2,$3,$4,1,$5,1,'completed','Invoice checked successfully.',now())`,
		turnChat2, w2, chat2.ID, *chat2.InitialInputID, assignID)
	mustJSON := func(v any) string {
		t.Helper()
		b, err := json.Marshal(v)
		if err != nil {
			t.Fatal(err)
		}
		return string(b)
	}
	s1, s2, s3 := chat2BaseSeq+1, chat2BaseSeq+2, chat2BaseSeq+3
	reviewExec(t, db, `UPDATE manager_sessions SET last_turn_no=1,last_event_seq=$2 WHERE id=$1`, chat2.ID, s3)
	evTool := mustJSON(map[string]any{
		"type": "agent.tool_use", "schema_version": 1, "seq": strconv.FormatInt(s1, 10),
		"session_id": chat2.ID, "turn_id": turnChat2, "tool_use_id": manager.NewID(),
		"name": "lookup_invoice", "status": "running", "input": map[string]any{"invoice_id": "INV-1"},
		"input_state": "available", "output_state": "unavailable", "occurred_at": "2026-12-29T10:00:01Z",
	})
	evProgress := mustJSON(map[string]any{
		"type": "task.progress_updated", "schema_version": 1, "seq": strconv.FormatInt(s2, 10),
		"session_id": chat2.ID, "turn_id": turnChat2, "summary": "checking",
		"request_digest": "secret-digest", "metric_key": "internal-key", "occurred_at": "2026-12-29T10:00:02Z",
	})
	evReply := mustJSON(map[string]any{
		"type": "agent.message", "schema_version": 1, "seq": strconv.FormatInt(s3, 10),
		"session_id": chat2.ID, "turn_id": turnChat2, "message_id": manager.NewID(),
		"status": "completed", "content": []map[string]string{{"type": "text", "text": "Your invoice failed because the tax ID was empty."}},
		"occurred_at": "2026-12-29T10:00:03Z",
	})
	reviewExec(t, db, `INSERT INTO manager_session_events(workspace_id,session_id,seq,event,created_at) VALUES
		($1,$2,$3,$4::jsonb,now() + interval '1 second'),
		($1,$2,$5,$6::jsonb,now() + interval '2 seconds'),
		($1,$2,$7,$8::jsonb,now() + interval '3 seconds')`,
		w2, chat2.ID, s1, evTool, s2, evProgress, s3, evReply,
	)

	reviewExec(t, db, `INSERT INTO manager_turns(id,workspace_id,session_id,input_id,turn_no,assignment_id,generation,status,error,finished_at)
		VALUES($1,$2,$3,$4,1,$5,1,'failed','{"code":"upstream_timeout","message":"provider timed out"}',now())`,
		turnTask2, w2, task2.ID, *task2.InitialInputID, assignID)
	tSeq := task2BaseSeq + 1
	reviewExec(t, db, `UPDATE manager_sessions SET last_turn_no=1,last_event_seq=$2 WHERE id=$1`, task2.ID, tSeq)
	evTurnFail := mustJSON(map[string]any{
		"type": "turn.updated", "schema_version": 1, "seq": strconv.FormatInt(tSeq, 10),
		"session_id": task2.ID, "turn_id": turnTask2, "turn_no": "1", "status": "failed",
		"error": map[string]string{"code": "upstream_timeout", "message": "provider timed out"}, "occurred_at": "2026-12-29T10:00:04Z",
	})
	reviewExec(t, db, `INSERT INTO manager_session_events(workspace_id,session_id,seq,event,created_at) VALUES
		($1,$2,$3,$4::jsonb,now() + interval '4 seconds')`,
		w2, task2.ID, tSeq, evTurnFail,
	)

	doGet := func(cookie, rawURL string) *httptest.ResponseRecorder {
		req := httptest.NewRequest("GET", rawURL, nil)
		if cookie != "" {
			req.Header.Set("Cookie", cookie)
		}
		res := httptest.NewRecorder()
		mux.ServeHTTP(res, req)
		return res
	}

	// 1. Unauthenticated -> 401; non-admin -> 403 on list, detail, events, and missing ID.
	if res := doGet("", "/api/v1/platform/sessions"); res.Code != 401 {
		t.Fatalf("expected 401 for unauthenticated list, got %d: %s", res.Code, res.Body.String())
	}
	for _, path := range []string{
		"/api/v1/platform/sessions",
		"/api/v1/platform/sessions/" + chat2.ID,
		"/api/v1/platform/sessions/" + manager.NewID(),
		"/api/v1/platform/sessions/" + chat2.ID + "/events",
	} {
		if res := doGet(otherCookie, path); res.Code != 403 {
			t.Fatalf("expected 403 for non-admin on %s, got %d: %s", path, res.Code, res.Body.String())
		}
	}

	// 2. Admin lists all sessions across workspaces with keyset pagination (limit=1).
	var seen []string
	cursor := ""
	for i := 0; i < 10; i++ {
		u := "/api/v1/platform/sessions?limit=1"
		if cursor != "" {
			u += "&cursor=" + url.QueryEscape(cursor)
		}
		res := doGet(adminCookie, u)
		if res.Code != 200 {
			t.Fatalf("list page %d failed: %d %s", i, res.Code, res.Body.String())
		}
		var page manager.Page[manager.AdminSessionSummary]
		if err := json.Unmarshal(res.Body.Bytes(), &page); err != nil {
			t.Fatal(err)
		}
		for _, item := range page.Items {
			seen = append(seen, item.ID)
		}
		if page.NextCursor == nil {
			break
		}
		cursor = *page.NextCursor
	}
	if len(seen) != 3 || seen[0] != task2.ID || seen[1] != chat2.ID || seen[2] != chat1.ID {
		t.Fatalf("unexpected paginated session order: %v (want %s, %s, %s)", seen, task2.ID, chat2.ID, chat1.ID)
	}

	// 3. Reusing cursor across changed filters fails with 400 invalid_cursor; unknown query param -> 400.
	firstPage := doGet(adminCookie, "/api/v1/platform/sessions?limit=1")
	var p1 manager.Page[manager.AdminSessionSummary]
	if err := json.Unmarshal(firstPage.Body.Bytes(), &p1); err != nil || p1.NextCursor == nil {
		t.Fatalf("expected cursor on first page: %v %s", err, firstPage.Body.String())
	}
	if res := doGet(adminCookie, "/api/v1/platform/sessions?limit=1&mode=chat&cursor="+url.QueryEscape(*p1.NextCursor)); res.Code != 400 {
		t.Fatalf("expected 400 on cross-filter cursor reuse, got %d: %s", res.Code, res.Body.String())
	}
	if res := doGet(adminCookie, "/api/v1/platform/sessions?unknown_param=1"); res.Code != 400 {
		t.Fatalf("expected 400 on unknown param, got %d", res.Code)
	}

	// 4. Filter by account_id, status=error, mode=chat, and q (email & exact UUID).
	res := doGet(adminCookie, "/api/v1/platform/sessions?account_id="+otherUser)
	if res.Code != 200 {
		t.Fatalf("account_id filter failed: %d %s", res.Code, res.Body.String())
	}
	var byUser manager.Page[manager.AdminSessionSummary]
	if err := json.Unmarshal(res.Body.Bytes(), &byUser); err != nil || len(byUser.Items) != 2 {
		t.Fatalf("expected 2 sessions for otherUser, got %+v (%v)", byUser.Items, err)
	}
	// Verify preview_input and preview_reply on chat2.
	var foundChat2 *manager.AdminSessionSummary
	for i := range byUser.Items {
		if byUser.Items[i].ID == chat2.ID {
			foundChat2 = &byUser.Items[i]
		}
	}
	if foundChat2 == nil || foundChat2.PreviewInput != "Why did my invoice fail?" ||
		foundChat2.PreviewReply != "Your invoice failed because the tax ID was empty." ||
		foundChat2.WorkspaceName != "Other Workspace" || foundChat2.AgentName != "Sales Bot" ||
		foundChat2.ModelName != "Official QA Model" ||
		foundChat2.AccountName != "Test User" || foundChat2.AccountContact != "tester@example.test" {
		t.Fatalf("unexpected chat2 summary: %+v", foundChat2)
	}

	resErr := doGet(adminCookie, "/api/v1/platform/sessions?status=error")
	var errPage manager.Page[manager.AdminSessionSummary]
	if err := json.Unmarshal(resErr.Body.Bytes(), &errPage); err != nil || len(errPage.Items) != 1 || errPage.Items[0].ID != task2.ID || !errPage.Items[0].HasError {
		t.Fatalf("expected only failed task2 for status=error, got %+v", errPage.Items)
	}

	resSearch := doGet(adminCookie, "/api/v1/platform/sessions?q="+url.QueryEscape(c2.ID))
	var searchPage manager.Page[manager.AdminSessionSummary]
	if err := json.Unmarshal(resSearch.Body.Bytes(), &searchPage); err != nil || len(searchPage.Items) != 2 {
		t.Fatalf("expected 2 sessions matching conversation UUID q, got %+v", searchPage.Items)
	}

	// 5. Session detail returns sibling sessions (chat first, then task) and turns.
	detailRes := doGet(adminCookie, "/api/v1/platform/sessions/"+chat2.ID)
	if detailRes.Code != 200 {
		t.Fatalf("detail failed: %d %s", detailRes.Code, detailRes.Body.String())
	}
	var detail manager.AdminSessionDetail
	if err := json.Unmarshal(detailRes.Body.Bytes(), &detail); err != nil {
		t.Fatal(err)
	}
	if detail.Session.ID != chat2.ID || len(detail.RelatedSessions) != 2 ||
		detail.RelatedSessions[0].ID != chat2.ID || detail.RelatedSessions[0].Mode != "chat" ||
		detail.RelatedSessions[1].ID != task2.ID || detail.RelatedSessions[1].Mode != "task" ||
		len(detail.Turns) != 1 || detail.Turns[0].ID != turnChat2 {
		t.Fatalf("unexpected detail response: %+v", detail)
	}
	if res := doGet(adminCookie, "/api/v1/platform/sessions/"+manager.NewID()); res.Code != 404 {
		t.Fatalf("expected 404 for missing session, got %d", res.Code)
	}

	// 6. Session events backward pagination returns chronological ascending order and strips private progress fields.
	ev1Res := doGet(adminCookie, "/api/v1/platform/sessions/"+chat2.ID+"/events?limit=2")
	if ev1Res.Code != 200 {
		t.Fatalf("events page 1 failed: %d %s", ev1Res.Code, ev1Res.Body.String())
	}
	var ev1 manager.AdminSessionEventsPage
	if err := json.Unmarshal(ev1Res.Body.Bytes(), &ev1); err != nil || len(ev1.Items) != 2 || ev1.NextCursor == nil {
		t.Fatalf("unexpected events page 1: %+v (%v)", ev1, err)
	}
	// Page 1 (backward limit=2) must contain s2 and s3 in ascending order; s2 must not expose request_digest/metric_key.
	var evMid, evLast map[string]any
	if err := json.Unmarshal(ev1.Items[0], &evMid); err != nil {
		t.Fatal(err)
	}
	if err := json.Unmarshal(ev1.Items[1], &evLast); err != nil {
		t.Fatal(err)
	}
	if evMid["type"] != "task.progress_updated" || evLast["type"] != "agent.message" {
		t.Fatalf("expected task.progress_updated then agent.message, got %v then %v", evMid["type"], evLast["type"])
	}
	if _, leaked := evMid["request_digest"]; leaked {
		t.Fatalf("request_digest leaked in admin session events: %v", evMid)
	}
	if _, leaked := evMid["metric_key"]; leaked {
		t.Fatalf("metric_key leaked in admin session events: %v", evMid)
	}

	// Fetch older page with next_cursor and verify ascending seq without duplicates.
	ev2Res := doGet(adminCookie, "/api/v1/platform/sessions/"+chat2.ID+"/events?limit=10&cursor="+url.QueryEscape(*ev1.NextCursor))
	var ev2 manager.AdminSessionEventsPage
	if err := json.Unmarshal(ev2Res.Body.Bytes(), &ev2); err != nil || len(ev2.Items) < 2 || ev2.NextCursor != nil {
		t.Fatalf("unexpected events page 2: %+v (%v)", ev2, err)
	}
	var evPrevLast map[string]any
	if err := json.Unmarshal(ev2.Items[len(ev2.Items)-1], &evPrevLast); err != nil {
		t.Fatal(err)
	}
	if evPrevLast["type"] != "agent.tool_use" {
		t.Fatalf("expected last item of older page to be agent.tool_use, got %v", evPrevLast["type"])
	}

	// Forward pagination + turn_id filter.
	evFwdRes := doGet(adminCookie, "/api/v1/platform/sessions/"+chat2.ID+"/events?direction=forward&limit=2&turn_id="+turnChat2)
	var evFwd manager.AdminSessionEventsPage
	if err := json.Unmarshal(evFwdRes.Body.Bytes(), &evFwd); err != nil || len(evFwd.Items) != 2 || evFwd.NextCursor == nil {
		t.Fatalf("unexpected forward turn events: %+v (%v)", evFwd, err)
	}

	// 7. Revoking platform admin immediately revokes access.
	reviewExec(t, db, `UPDATE platform_accounts SET is_platform_admin=false WHERE id=$1`, adminID)
	if res := doGet(adminCookie, "/api/v1/platform/sessions"); res.Code != 403 {
		t.Fatalf("expected 403 after admin revocation, got %d", res.Code)
	}
}
