package repository

import (
	"encoding/json"
	"fmt"
	"net/http"
	"strings"
	"testing"
	"time"
)

const ccDelegationRoot = "HARNESS_CC_DELEGATE_ROOT"
const ccDelegationChild = "HARNESS_CC_DELEGATE_CHILD"

func claudeDelegationFixture(t *testing.T, w http.ResponseWriter, body map[string]any) bool {
	t.Helper()
	input := strings.ReplaceAll(fmt.Sprint(body["messages"]), `\"`, `"`)
	if strings.Contains(input, ccDelegationChild) && !strings.Contains(input, ccDelegationRoot) {
		return claudeMessagesFixture(t, w, body, func() {})
	}
	if !strings.Contains(input, ccDelegationRoot) {
		return false
	}
	if childFieldID.MatchString(input) {
		return claudeMessagesFixture(t, w, body, func() {})
	}
	if id := cardFieldID.FindStringSubmatch(input); id != nil {
		return claudeDelegationTool(t, w, "mcp__task_delegation__task_card_start_sub_session", map[string]string{
			"task_id": id[1], "instructions": ccDelegationChild + " 核对合成测试记录后回复完成",
		})
	}
	return claudeDelegationTool(t, w, "mcp__task_cards__task_card_create", map[string]string{
		"title": "CC 委派测试", "goal": "核对合成测试记录", "request_key": "cc-delegate-e2e",
	})
}

func claudeDelegationTool(t *testing.T, w http.ResponseWriter, name string, args map[string]string) bool {
	t.Helper()
	w.Header().Set("Content-Type", "text/event-stream")
	emit := func(kind string, payload map[string]any) {
		t.Helper()
		payload["type"] = kind
		data, err := json.Marshal(payload)
		if err != nil {
			t.Error(err)
			return
		}
		writeFixture(t, w, "event: "+kind+"\ndata: "+string(data)+"\n\n")
	}
	raw, err := json.Marshal(args)
	if err != nil {
		t.Error(err)
		w.WriteHeader(http.StatusInternalServerError)
		return true
	}
	emit("message_start", map[string]any{"message": map[string]any{"id": "msg_delegate", "type": "message", "role": "assistant", "model": "actual", "content": []any{}, "usage": map[string]int{"input_tokens": 10, "output_tokens": 0}}})
	emit("content_block_start", map[string]any{"index": 0, "content_block": map[string]any{"type": "tool_use", "id": "toolu_" + name, "name": name, "input": map[string]any{}}})
	emit("content_block_delta", map[string]any{"index": 0, "delta": map[string]string{"type": "input_json_delta", "partial_json": string(raw)}})
	emit("content_block_stop", map[string]any{"index": 0})
	emit("message_delta", map[string]any{"delta": map[string]any{"stop_reason": "tool_use", "stop_sequence": nil}, "usage": map[string]int{"output_tokens": 2}})
	emit("message_stop", map[string]any{})
	return true
}

func assertClaudeDelegation(t *testing.T, fixture *proxyFixture, client *http.Client, base, parent string) {
	t.Helper()
	fixture.api(t, client, "POST", base+"/sessions/"+parent+"/inputs",
		map[string]string{"text": ccDelegationRoot + " 请创建后台任务来核对合成测试记录"}, "cc-delegation-e2e", 201)
	deadline := time.Now().Add(45 * time.Second)
	for time.Now().Before(deadline) {
		var childCompleted bool
		err := fixture.db.QueryRowContext(t.Context(), `SELECT EXISTS(
 SELECT FROM manager_tasks k JOIN manager_sessions s ON s.task_id=k.id
 JOIN manager_turns tr ON tr.session_id=s.id
 WHERE k.source_chat_session_id=$1 AND k.planning_state='started' AND
 s.mode='task' AND s.configuration->>'harness'='claude_code' AND
 tr.status='completed' AND tr.result_summary LIKE '%CC_DELEGATION_CHILD_OK%'
 AND EXISTS(SELECT FROM manager_turns origin WHERE origin.session_id=k.source_chat_session_id
 AND origin.status='completed' AND origin.result_summary LIKE '%CC_DELEGATION_PARENT_OK%')
 )`, parent).Scan(&childCompleted)
		if err != nil {
			t.Fatal(err)
		}
		if childCompleted {
			return
		}
		time.Sleep(150 * time.Millisecond)
	}
	events := fixture.api(t, client, "GET", base+"/sessions/"+parent+"/events?type=agent.tool_result", nil, "", 200)
	t.Fatalf("CC did not complete the delegated task via a child session: parent receipts=%v", events["items"])
}
