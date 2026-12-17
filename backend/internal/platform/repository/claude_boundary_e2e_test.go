package repository

import (
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"strings"
	"testing"
	"time"

	managerrepo "github.com/unrealm-ai/kikoteam/backend/internal/manager/repository"
	manager "github.com/unrealm-ai/kikoteam/backend/internal/manager/service"
	platform "github.com/unrealm-ai/kikoteam/backend/internal/platform/service"
)

const ccHumanProbe = "CC_HUMAN_APPROVAL_FIXTURE"
const ccHumanGoal = "CC_HUMAN_GOAL_FIXTURE"
const ccHandoffProbe = "CC_HANDOFF_SOURCE_FIXTURE"
const ccHandoffBrief = "CC_HANDOFF_BRIEF_FIXTURE"

func claudeBoundaryFixture(t *testing.T, w http.ResponseWriter, body map[string]any, receiverID string) bool {
	t.Helper()
	input := fmt.Sprint(body["messages"])
	user := claudeLastUserText(body)
	var toolName, answer string
	var args any = map[string]any{}
	switch {
	case strings.Contains(user, ccHandoffBrief):
		answer = "CC_HANDOFF_RECEIVER_REPLY"
	case strings.Contains(input, ccHandoffProbe):
		results := claudeToolTexts(body)
		switch len(results) {
		case 0:
			toolName = "mcp__kiko_card_boundary__task_card_list_eligible_employees"
		case 1:
			if receiverID == "" || !strings.Contains(results[0], receiverID) {
				t.Errorf("eligible CC receiver not present: %v", results)
				http.Error(w, "missing eligible fixture receiver", http.StatusBadRequest)
				return true
			}
			toolName = "mcp__kiko_card_boundary__task_card_handoff"
			args = map[string]any{"target_employee_id": receiverID, "summary": ccHandoffBrief}
		default:
			answer = "CC_HANDOFF_SOURCE_REPLY"
		}
	case strings.Contains(user, ccHumanGoal) && strings.Contains(user, "approve"):
		answer = "CC_HUMAN_APPROVED_RESUME"
	case strings.Contains(input, ccHumanProbe):
		results := claudeToolTexts(body)
		switch len(results) {
		case 0:
			toolName = "mcp__kiko_card_boundary__task_card_confirmation_list_candidates"
		case 1:
			var list struct {
				Version string                        `json:"version"`
				Default *struct{ CandidateID string } `json:"default_recipient"`
			}
			if err := json.Unmarshal([]byte(results[0]), &list); err != nil || list.Default == nil || list.Default.CandidateID == "" {
				t.Errorf("missing real CC confirmation recipient fixture: %v (%v)", results, err)
				http.Error(w, "unexpected fixture tool result", http.StatusBadRequest)
				return true
			}
			toolName = "mcp__kiko_card_boundary__task_card_confirmation_request"
			args = map[string]any{"candidateId": list.Default.CandidateID, "rules_version": list.Version, "type": "approval",
				"background": "CC approval test", "goal": ccHumanGoal, "knownFacts": []any{},
				"completionCriteria": []string{"record local decision"}, "proposedAction": "Validate local mock workflow", "impactScope": "fixture only", "ifNotConfirmed": "Keep waiting"}
		default:
			answer = "CC_HUMAN_ASKED"
		}
	default:
		return false
	}
	if toolName != "" {
		var exists bool
		tools, _ := body["tools"].([]any)
		for _, item := range tools {
			if tool, ok := item.(map[string]any); ok && tool["name"] == toolName {
				exists = true
			}
		}
		if !exists {
			t.Errorf("real CC tool not visible: %s", toolName)
			http.Error(w, "missing tool in Claude request", http.StatusBadRequest)
			return true
		}
	}
	ccBoundaryStream(t, w, body["model"], toolName, args, answer)
	return true
}

func claudeLastUserText(body map[string]any) string {
	messages, _ := body["messages"].([]any)
	for i := len(messages) - 1; i >= 0; i-- {
		m, _ := messages[i].(map[string]any)
		if m["role"] != "user" {
			continue
		}
		switch content := m["content"].(type) {
		case string:
			return content
		case []any:
			var text []string
			for _, item := range content {
				b, _ := item.(map[string]any)
				if b["type"] == "text" {
					if s, ok := b["text"].(string); ok {
						text = append(text, s)
					}
				}
			}
			if len(text) != 0 {
				return strings.Join(text, "\n")
			}
		}
	}
	return ""
}

func claudeToolTexts(body map[string]any) []string {
	var results []string
	messages, _ := body["messages"].([]any)
	for _, message := range messages {
		m, _ := message.(map[string]any)
		content, _ := m["content"].([]any)
		for _, item := range content {
			b, _ := item.(map[string]any)
			if b["type"] != "tool_result" {
				continue
			}
			switch content := b["content"].(type) {
			case string:
				results = append(results, content)
			case []any:
				for _, c := range content {
					text, _ := c.(map[string]any)
					if s, ok := text["text"].(string); ok {
						results = append(results, s)
					}
				}
			}
		}
	}
	return results
}

func ccBoundaryStream(t *testing.T, w http.ResponseWriter, model any, name string, args any, answer string) {
	t.Helper()
	w.Header().Set("Content-Type", "text/event-stream")
	sse := func(kind string, event map[string]any) {
		event["type"] = kind
		data, err := json.Marshal(event)
		if err != nil {
			t.Error(err)
			return
		}
		writeFixture(t, w, "event: "+kind+"\ndata: "+string(data)+"\n\n")
	}
	id := "msg_fixture_" + name
	sse("message_start", map[string]any{"message": map[string]any{"id": id, "role": "assistant", "type": "message", "model": model, "content": []any{},
		"stop_reason": nil, "usage": map[string]int{"input_tokens": 12, "output_tokens": 0}}})
	stop := "end_turn"
	if name != "" {
		stop = "tool_use"
		raw, err := json.Marshal(args)
		if err != nil {
			t.Error(err)
			return
		}
		sse("content_block_start", map[string]any{"index": 0, "content_block": map[string]any{"type": "tool_use", "id": "toolu_" + name, "name": name, "input": map[string]any{}}})
		sse("content_block_delta", map[string]any{"index": 0, "delta": map[string]string{"type": "input_json_delta", "partial_json": string(raw)}})
	} else {
		sse("content_block_start", map[string]any{"index": 0, "content_block": map[string]string{"type": "text", "text": ""}})
		sse("content_block_delta", map[string]any{"index": 0, "delta": map[string]string{"type": "text_delta", "text": answer}})
	}
	sse("content_block_stop", map[string]any{"index": 0})
	sse("message_delta", map[string]any{"delta": map[string]any{"stop_reason": stop, "stop_sequence": nil}, "usage": map[string]int{"output_tokens": 2}})
	sse("message_stop", map[string]any{})
}

func assertClaudeBoundaries(t *testing.T, fixture *proxyFixture, client *http.Client, base, owner, source, receiver string) {
	t.Helper()
	ctx := t.Context()
	workspace := strings.TrimPrefix(base, "/workspaces/")
	ref := platform.SelectionRef{Kind: "user", Provider: "web", WorkspaceID: workspace, AgentID: source, ExternalID: owner}
	fixture.api(t, client, "PATCH", base+"/agents/"+source+"/human-recipients", manager.HumanRecipients{Version: 1, Recipients: []manager.HumanRecipient{{Ref: ref, IsDefault: true}}}, "", 200)
	task := func(probe string) (sid, card string) {
		conversation := fixture.api(t, client, "POST", base+"/conversations", map[string]string{"agent_id": source}, "", 201)["id"]
		sid = fixture.api(t, client, "POST", base+"/sessions", map[string]any{"conversation_id": conversation, "mode": "task", "input": map[string]string{"text": probe}}, probe, 201)["id"].(string)
		var root string
		if err := fixture.db.QueryRowContext(ctx, `SELECT initial_input_id,task_id FROM manager_sessions WHERE id=$1`, sid).Scan(&root, &card); err != nil {
			t.Fatal(err)
		}
		attachHumanTestCard(t, fixture.db, sid, root)
		return
	}
	wait := func(label string, successful func() bool) {
		t.Helper()
		deadline := time.Now().Add(30 * time.Second)
		for time.Now().Before(deadline) {
			if successful() {
				return
			}
			time.Sleep(100 * time.Millisecond)
		}
		t.Fatalf("real CC did not complete %s", label)
	}
	hasReply := func(sid, marker string) bool {
		items := fixture.api(t, client, "GET", base+"/sessions/"+sid+"/events?type=agent.message", nil, "", 200)["items"]
		return strings.Contains(fmt.Sprint(items), marker)
	}

	human, _ := task(ccHumanProbe)
	var request string
	wait("human approval request", func() bool {
		return fixture.db.QueryRowContext(ctx, `SELECT id FROM manager_human_requests WHERE session_id=$1 AND state='pending'`, human).Scan(&request) == nil
	})
	fixture.api(t, client, "POST", base+"/human-requests/"+request+"/answer", manager.HumanAnswer{Version: 1, Decision: "approve"}, "", 200)
	wait("approved continuation", func() bool {
		var committed bool
		err := fixture.db.QueryRowContext(ctx, `SELECT EXISTS(SELECT 1 FROM manager_human_requests r JOIN manager_inputs i ON i.id=r.resume_input_id
 WHERE r.id=$1 AND r.state='approved' AND i.session_id=$2 AND i.status='processed' AND i.context_state='committed')`, request, human).Scan(&committed)
		return err == nil && committed && hasReply(human, "CC_HUMAN_APPROVED_RESUME")
	})

	_, card := task(ccHandoffProbe)
	var assigned string
	store := &managerrepo.Store{DB: fixture.db}
	wait("handoff to another CC employee", func() bool {
		if err := store.ReconcileCardHandoffs(ctx); err != nil {
			t.Error(errors.Join(errors.New("fixture handoff reconciliation"), err))
			return false
		}
		return fixture.db.QueryRowContext(ctx, `SELECT destination_session_id FROM manager_task_card_handoffs WHERE task_id=$1 AND target_agent_id=$2 AND state='committed'`, card, receiver).Scan(&assigned) == nil
	})
	// The task initiator should not gain visibility into the receiving
	// employee's private execution session merely because of the handoff.
	fixture.api(t, client, "GET", base+"/sessions/"+assigned+"/events?type=agent.message", nil, "", 404)
	wait("receiving employee reply", func() bool {
		var replied bool
		err := fixture.db.QueryRowContext(ctx, `SELECT EXISTS(SELECT 1 FROM manager_session_events WHERE session_id=$1 AND event->>'type'='agent.message' AND event::text LIKE '%CC_HANDOFF_RECEIVER_REPLY%')`, assigned).Scan(&replied)
		return err == nil && replied
	})
}
