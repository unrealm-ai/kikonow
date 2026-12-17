package repository

import (
	"context"
	"encoding/json"
	"fmt"
	"net"
	"net/http"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"
	"time"

	managerrepo "github.com/unrealm-ai/kikoteam/backend/internal/manager/repository"
	manager "github.com/unrealm-ai/kikoteam/backend/internal/manager/service"
	platform "github.com/unrealm-ai/kikoteam/backend/internal/platform/service"
)

func cxMatrixTool(list any, suffix, namespace string) (string, string) {
	items, _ := list.([]any)
	for _, raw := range items {
		item, _ := raw.(map[string]any)
		name, _ := item["name"].(string)
		if item["type"] == "namespace" {
			if n, ns := cxMatrixTool(item["tools"], suffix, name); n != "" {
				return n, ns
			}
		}
		if name == suffix || strings.HasSuffix(name, "__"+suffix) {
			return name, namespace
		}
	}
	return "", ""
}

// Exercise the real Manager, Engine, Runner and an authenticated, isolated
// built-in Codex App Server against a synthetic localhost Responses endpoint.
func TestCXUserFacingWorkflowMatrix(t *testing.T) {
	if os.Getenv("KIKO_RESPONSES_CODEX_WS_URL") == "" {
		t.Skip("isolated pinned Codex app server required")
	}
	l, err := net.Listen("tcp4", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	addr := l.Addr().String()
	if err = l.Close(); err != nil {
		t.Fatal(err)
	}
	for k, v := range map[string]string{"KIKO_CODEX_MCP_BRIDGE_LISTEN": addr, "KIKO_CODEX_MCP_BRIDGE_INNER_ORIGIN": "http://" + addr, "KIKO_CONTEXT_ROOT": t.TempDir(), "KIKO_RUNTIME_TEMP_ROOT": t.TempDir(), "KIKO_LOCAL_CODEX_WS_URL": "", "KIKO_LOCAL_CODEX_WS_TOKEN": ""} {
		t.Setenv(k, v)
	}
	f := modelProxyFixture(t)
	var receiver string
	f.fixtureModel = func(w http.ResponseWriter, b map[string]any) bool { return cxMatrixReply(t, w, b, receiver) }
	web := proxyBrowserClient(t)
	owner, ws := f.register(t, web, "cx-workflow-matrix@example.test")
	base := "/workspaces/" + ws
	model := map[string]any{"name": "Isolated Responses", "protocol": "openai_responses", "base_url": f.provider.URL + "/v1", "model_id": "actual", "api_key": "supplier-only"}
	proof := f.api(t, web, "POST", base+"/model-profiles/test", model, "", 200)
	model["test_receipt"] = proof["receipt"]
	m := f.api(t, web, "POST", base+"/model-profiles", model, "", 201)["id"]
	newAgent := func(n string) string {
		return f.api(t, web, "POST", base+"/agents", map[string]any{"name": n, "model_profile_id": m, "harness": "codex"}, "", 201)["id"].(string)
	}
	sender := newAgent("Synthetic CX sender")
	receiver = newAgent("Synthetic CX receiver")
	ref := platform.SelectionRef{Kind: "user", Provider: "web", WorkspaceID: ws, AgentID: sender, ExternalID: owner}
	f.api(t, web, "PATCH", base+"/agents/"+sender+"/human-recipients", manager.HumanRecipients{Version: 1, Recipients: []manager.HumanRecipient{{Ref: ref, IsDefault: true}}}, "", 200)
	store := &managerrepo.Store{DB: f.db}
	ctx, cancel := context.WithTimeout(t.Context(), 3*time.Minute)
	defer cancel()
	root, err := filepath.Abs("../../../..")
	if err != nil {
		t.Fatal(err)
	}
	stop := f.startEngine(t, ctx, root)
	defer stop()
	invoke := func(agent, mode, prompt string) string {
		c := f.api(t, web, "POST", base+"/conversations/web-direct", map[string]any{"agent_id": agent}, "", 200)["id"]
		return f.api(t, web, "POST", base+"/sessions", map[string]any{"conversation_id": c, "mode": mode, "input": map[string]string{"text": prompt}}, prompt, 201)["id"].(string)
	}
	get := func(p string) map[string]any { return f.api(t, web, "GET", base+p, nil, "", 200) }
	wait := func(label, sid string, until func() bool) {
		t.Helper()
		for deadline := time.Now().Add(26 * time.Second); time.Now().Before(deadline); time.Sleep(200 * time.Millisecond) {
			if until() {
				t.Log("PASS " + label)
				return
			}
		}
		t.Fatalf("%s: session %s turns=%v events=%v", label, sid, get("/sessions/" + sid + "/turns")["items"], get("/sessions/" + sid + "/events")["items"])
	}
	waitText := func(label, sid, marker string) {
		wait(label, sid, func() bool {
			return strings.Contains(fmt.Sprint(get("/sessions/" + sid + "/events?type=agent.message")["items"]), marker)
		})
	}
	chat := invoke(sender, "chat", "BUILTIN_CX_MAIN_MATRIX")
	waitText("main dialogue", chat, "CX_MAIN_REPLIED")
	f.api(t, web, "POST", base+"/sessions/"+chat+"/inputs", map[string]any{"text": "BUILTIN_CX_DELEGATE_MATRIX"}, "cx-delegate", 201)
	var delegated string
	wait("delegation created a real linked background session", chat, func() bool {
		return f.db.QueryRowContext(ctx, `SELECT s.id FROM manager_sessions s JOIN manager_tasks t ON t.id=s.task_id WHERE t.source_chat_session_id=$1 AND t.card_title='CX Delegate Matrix' AND s.id<>$1`, chat).Scan(&delegated) == nil
	})
	waitText("delegated employee actually ran", delegated, "CX_DELEGATE_CHILD_REPLIED")
	f.api(t, web, "POST", base+"/sessions/"+chat+"/inputs", map[string]any{"text": "BUILTIN_CX_HANDOFF_MATRIX"}, "cx-handoff", 201)
	var received string
	wait("card handoff committed to a second CX employee", chat, func() bool {
		if e := store.ReconcileCardHandoffs(ctx); e != nil {
			t.Error(e)
			return false
		}
		return f.db.QueryRowContext(ctx, `SELECT destination_session_id FROM manager_task_card_handoffs WHERE source_session_id=$1 AND target_agent_id=$2 AND state='committed'`, chat, receiver).Scan(&received) == nil
	})
	waitText("handoff destination actually ran", received, "CX_HANDOFF_RECEIVER_REPLIED")
	// Seed the standard approval fixture card for a task created through HTTP.
	// The approval request, answer and resumption below go through the actual MCP and HTTP routes.
	c := f.api(t, web, "POST", base+"/conversations", map[string]any{"agent_id": sender}, "", 201)["id"]
	approval := f.api(t, web, "POST", base+"/sessions", map[string]any{"conversation_id": c, "mode": "task", "input": map[string]string{"text": "BUILTIN_CX_APPROVAL_MATRIX"}}, "cx-approval-start", 201)["id"].(string)
	var initial, requestID string
	if e := f.db.QueryRowContext(ctx, `SELECT initial_input_id FROM manager_sessions WHERE id=$1`, approval).Scan(&initial); e != nil {
		t.Fatal(e)
	}
	attachHumanTestCard(t, f.db, approval, initial)
	wait("task paused for human approval", approval, func() bool {
		return f.db.QueryRowContext(ctx, `SELECT id FROM manager_human_requests WHERE session_id=$1 AND state='pending'`, approval).Scan(&requestID) == nil
	})
	f.api(t, web, "POST", base+"/human-requests/"+requestID+"/answer", manager.HumanAnswer{Version: 1, Decision: "approve"}, "cx-approval", 200)
	waitText("human approval resumed its task", approval, "CX_APPROVAL_RESUMED")
}

func cxMatrixReply(t *testing.T, w http.ResponseWriter, b map[string]any, receiver string) bool {
	if b["input"] == nil {
		return false
	}
	input, _ := b["input"].([]any)
	latest := ""
	outputs := map[string]string{}
	for _, raw := range input {
		item, _ := raw.(map[string]any)
		if item["role"] == "user" {
			latest = fmt.Sprint(item["content"])
			outputs = map[string]string{}
		}
		if id, ok := item["call_id"].(string); ok && strings.Contains(fmt.Sprint(item["type"]), "output") {
			rawOut := item["output"]
			if s, ok := rawOut.(string); ok {
				outputs[id] = s
			} else {
				data, err := json.Marshal(rawOut)
				if err != nil {
					t.Error(err)
					return false
				}
				outputs[id] = string(data)
			}
		}
	}
	action, reply := "probe", "OK"
	var tool string
	var arg map[string]any
	switch {
	case strings.Contains(latest, "BUILTIN_CX_MAIN_MATRIX"):
		action, reply = "main", "CX_MAIN_REPLIED"
	case strings.Contains(latest, "人工决定") || strings.Contains(latest, "已收到本任务的人工答复"):
		action, reply = "resumed", "CX_APPROVAL_RESUMED"
	case strings.Contains(latest, "CX_HANDOFF_TO_RECEIVER"):
		action, reply = "received", "CX_HANDOFF_RECEIVER_REPLIED"
	case strings.Contains(latest, "CX_DELEGATE_TO_CHILD"):
		action, reply = "child", "CX_DELEGATE_CHILD_REPLIED"
	case strings.Contains(latest, "BUILTIN_CX_DELEGATE_MATRIX"), strings.Contains(latest, "BUILTIN_CX_HANDOFF_MATRIX"):
		handoff := strings.Contains(latest, "BUILTIN_CX_HANDOFF_MATRIX")
		mode, title := "delegate", "CX Delegate Matrix"
		if handoff {
			mode, title = "handoff", "CX Handoff Matrix"
		}
		if created := outputs["call_"+mode+"_create"]; created == "" {
			action, tool, arg = mode+"_create", "task_card_create", map[string]any{"title": title, "goal": "Check a synthetic workflow", "request_key": "cx-matrix-" + mode}
		} else if outputs["call_"+mode+"_send"] == "" {
			id := regexp.MustCompile(`[0-9a-f]{8}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{12}`).FindString(created)
			if id == "" {
				t.Errorf("card create receipt invalid %s", created)
				http.Error(w, "card not created", 400)
				return true
			}
			if handoff {
				action, tool, arg = mode+"_send", "task_card_handoff", map[string]any{"task_id": id, "target_employee_id": receiver, "summary": "CX_HANDOFF_TO_RECEIVER"}
			}
			if !handoff {
				action, tool, arg = mode+"_send", "task_card_start_sub_session", map[string]any{"task_id": id, "instructions": "CX_DELEGATE_TO_CHILD"}
			}
		} else {
			action, reply = mode+"_done", "CX_MATRIX_SENT"
		}
	case strings.Contains(latest, "BUILTIN_CX_APPROVAL_MATRIX"):
		if outputs["call_ask"] != "" {
			action, reply = "waiting", "CX_WAITING"
		}
		if outputs["call_list"] == "" {
			action, tool, arg = "list", "task_card_confirmation_list_candidates", map[string]any{}
		}
		if raw := outputs["call_list"]; raw != "" && outputs["call_ask"] == "" {
			match := func(p string) string {
				m := regexp.MustCompile(p).FindStringSubmatch(strings.ReplaceAll(raw, `\"`, `"`))
				if len(m) > 1 {
					return m[1]
				}
				return ""
			}
			version, candidate := match(`"version"\s*:\s*"([^"]+)"`), match(`"candidateId"\s*:\s*"([^"]+)"`)
			if version == "" || candidate == "" {
				t.Errorf("candidate result unreadable: %s", raw)
				http.Error(w, "unreadable candidate", 400)
				return true
			}
			action, tool, arg = "ask", "task_card_confirmation_request", map[string]any{"candidateId": candidate, "rules_version": version, "type": "approval", "background": "Synthetic workflow check", "goal": "Confirm synthetic report?", "knownFacts": []any{}, "completionCriteria": []string{"Record approval"}, "proposedAction": "Generate a synthetic report", "impactScope": "Synthetic fixture data", "ifNotConfirmed": "Wait"}
		}
	}
	if action == "probe" && b["stream"] == true && !strings.Contains(latest, "任务回告") {
		t.Logf("CX synthetic model fallback: latest=%s", latest)
	}
	start := map[string]any{"id": "msg_" + action, "type": "message", "role": "assistant", "status": "in_progress", "content": []any{}}
	finish := map[string]any{"id": "msg_" + action, "type": "message", "role": "assistant", "status": "completed", "content": []any{map[string]any{"type": "output_text", "text": reply, "annotations": []any{}}}}
	args, argumentEvent := "", "response.function_call_arguments.delta"
	if tool != "" {
		rawArgs, err := json.Marshal(arg)
		if err != nil {
			t.Error(err)
			return false
		}
		args = string(rawArgs)
		name, ns := cxMatrixTool(b["tools"], tool, "")
		kind, field := "function_call", "arguments"
		if name == "" {
			for _, raw := range input {
				item, _ := raw.(map[string]any)
				if item["type"] == "additional_tools" {
					name, ns = cxMatrixTool(item["tools"], "exec", "")
				}
			}
			if name != "exec" || ns != "functions" {
				t.Errorf("MCP %s absent on wire: %v", tool, b["tools"])
				http.Error(w, "missing tool", 400)
				return true
			}
			args = fmt.Sprintf("const t = ALL_TOOLS.find(x => x.name.endsWith(%q)); if (!t) throw Error('missing approved MCP tool'); text(JSON.stringify(await tools[t.name](%s)));", "__"+tool, args)
			kind, field, argumentEvent = "custom_tool_call", "input", "response.custom_tool_call_input.delta"
		}
		start = map[string]any{"id": "msg_" + action, "type": kind, "call_id": "call_" + action, "name": name, field: "", "status": "in_progress"}
		finish = map[string]any{"id": "msg_" + action, "type": kind, "call_id": "call_" + action, "name": name, field: args, "status": "completed"}
		if ns != "" {
			start["namespace"], finish["namespace"] = ns, ns
		}
	}
	resp := func(status string, items []any) map[string]any {
		return map[string]any{"id": "resp_" + action, "object": "response", "model": "actual", "status": status, "output": items, "usage": map[string]any{"input_tokens": 10, "output_tokens": 5, "total_tokens": 15, "input_tokens_details": map[string]int{"cached_tokens": 0}, "output_tokens_details": map[string]int{"reasoning_tokens": 0}}}
	}
	if b["stream"] != true {
		w.Header().Set("Content-Type", "application/json")
		if err := json.NewEncoder(w).Encode(resp("completed", []any{finish})); err != nil {
			t.Error(err)
		}
		return true
	}
	w.Header().Set("Content-Type", "text/event-stream")
	emit := func(event string, fields map[string]any) {
		fields["type"] = event
		encoded, err := json.Marshal(fields)
		if err != nil {
			t.Error(err)
			return
		}
		writeFixture(t, w, "event: "+event+"\ndata: "+string(encoded)+"\n\n")
	}
	emit("response.created", map[string]any{"response": resp("in_progress", []any{})})
	emit("response.output_item.added", map[string]any{"output_index": 0, "item": start})
	if tool != "" {
		emit(argumentEvent, map[string]any{"item_id": "msg_" + action, "output_index": 0, "delta": args})
	} else {
		emit("response.output_text.delta", map[string]any{"item_id": "msg_" + action, "output_index": 0, "delta": reply})
	}
	emit("response.output_item.done", map[string]any{"output_index": 0, "item": finish})
	emit("response.completed", map[string]any{"response": resp("completed", []any{finish})})
	return true
}
