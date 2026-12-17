package repository

import (
	"context"
	"encoding/json"
	"fmt"
	"net"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"sync/atomic"
	"testing"
	"time"
)

// Uses real HTTP, Postgres, Engine, Pi and Claude Code. The only model server is
// a local synthetic Messages endpoint; no Anthropic account/key is involved.
func TestClaudeMessagesMatchesPiAndResumesAfterEngineRestart(t *testing.T) {
	if os.Getenv("KIKO_TEST_CC_E2E") != "1" {
		t.Skip("set KIKO_TEST_CC_E2E=1 with built Runner/Pi and pinned claude on PATH")
	}
	if _, err := exec.LookPath("claude"); err != nil {
		t.Fatal(err)
	}
	fixture := modelProxyFixture(t)
	var boundaryReceiver atomic.Value
	boundaryReceiver.Store("")
	plainGenerating, finishPlain := make(chan struct{}, 1), make(chan struct{}, 1)
	fixture.fixtureModel = func(w http.ResponseWriter, body map[string]any) bool {
		if body["max_tokens"] == nil {
			return false // default fixture handles OpenAI Chat Completions.
		}
		if claudeFilesFixture(t, w, body) || claudeMultiBlockAndTruncationFixture(t, w, body) || claudeDelegationFixture(t, w, body) || claudeBoundaryFixture(t, w, body, boundaryReceiver.Load().(string)) {
			return true
		}
		return claudeMessagesFixture(t, w, body, func() {
			plainGenerating <- struct{}{}
			select {
			case <-finishPlain:
			case <-time.After(15 * time.Second):
				t.Error("plain generation was never released")
			}
		})
	}
	l, err := net.Listen("tcp4", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	addr := l.Addr().String()
	if err = l.Close(); err != nil {
		t.Fatal(err)
	}
	t.Setenv("KIKO_CODEX_MCP_BRIDGE_LISTEN", addr)
	t.Setenv("KIKO_CODEX_MCP_BRIDGE_INNER_ORIGIN", "http://"+addr)
	t.Setenv("KIKO_CONTEXT_ROOT", filepath.Join(t.TempDir(), "context"))
	t.Setenv("KIKO_RUNTIME_TEMP_ROOT", filepath.Join(t.TempDir(), "runtime"))
	root, err := filepath.Abs("../../../..")
	if err != nil {
		t.Fatal(err)
	}
	bin, storage := filepath.Join(t.TempDir(), "engine"), filepath.Join(t.TempDir(), "storage")
	ctx, cancel := context.WithTimeout(t.Context(), 5*time.Minute)
	defer cancel()
	build := exec.CommandContext(ctx, "go", "build", "-o", bin, "./cmd/agent-engine")
	build.Dir = filepath.Join(root, "agent-engine")
	if output, err := build.CombinedOutput(); err != nil {
		t.Fatalf("Engine build: %v %s", err, output)
	}

	client := proxyBrowserClient(t)
	admin := proxyBrowserClient(t)
	adminID, _ := fixture.register(t, admin, "cc-platform-admin@example.test")
	ownerID, wid := fixture.register(t, client, "cc-messages-e2e@example.test")
	reviewExec(t, fixture.db, `INSERT INTO platform_members(workspace_id,user_id,role) VALUES($1,$2,'admin')`, wid, adminID)
	officialID := fixture.createModel(t, admin, "anthropic_messages", false)
	fixture.api(t, admin, "POST", "/accounts/"+ownerID+"/credit-grants", map[string]string{"amount": "100", "reason": "CC billing test"}, "cc-billing", 201)
	base := "/workspaces/" + wid
	model := map[string]any{"name": "Synthetic Messages", "protocol": "anthropic_messages", "base_url": fixture.provider.URL + "/v1", "model_id": "actual", "api_key": "supplier-only"}
	proof := fixture.api(t, client, "POST", base+"/model-profiles/test", model, "", 200)
	model["test_receipt"] = proof["receipt"]
	modelID := fixture.api(t, client, "POST", base+"/model-profiles", model, "", 201)["id"]
	createEmployee := func(name, harness, modelField string, id any) (string, string) {
		t.Helper()
		employee := fixture.api(t, admin, "POST", base+"/agents", map[string]any{"name": name, "harness": harness, modelField: id}, "", 201)
		if employee["harness"] != harness {
			t.Fatalf("wrong harness %v", employee["harness"])
		}
		conv := fixture.api(t, client, "POST", base+"/conversations/web-direct", map[string]any{"agent_id": employee["id"]}, "", 200)
		session := fixture.api(t, client, "POST", base+"/sessions", map[string]any{"conversation_id": conv["id"], "mode": "chat"}, "", 201)
		return session["id"].(string), employee["id"].(string)
	}
	pi, _ := createEmployee("Pi Messages E2E", "pi", "model_profile_id", modelID)
	cc, workspaceEmployee := createEmployee("CC Messages E2E", "claude_code", "model_profile_id", modelID)
	officialCC, officialEmployee := createEmployee("CC Platform Messages", "claude_code", "platform_model_id", officialID)
	chatModel := fixture.createModel(t, admin, "chat_completions", false)
	fixture.api(t, admin, "POST", base+"/agents", map[string]any{"name": "Incompatible", "harness": "claude_code", "platform_model_id": chatModel}, "", 409)
	stop := fixture.startEngineBinary(t, ctx, root, bin, storage)
	defer func() {
		if stop != nil {
			stop()
		}
	}()
	submit := func(sid, text, marker string) {
		t.Helper()
		path := base + "/sessions/" + sid
		fixture.api(t, client, "POST", path+"/inputs", map[string]string{"text": text}, text, 201)
		deadline := time.Now().Add(30 * time.Second)
		for time.Now().Before(deadline) {
			events := fixture.api(t, client, "GET", path+"/events?type=agent.message", nil, "", 200)
			if strings.Contains(fmt.Sprint(events["items"]), marker) {
				turns := fixture.api(t, client, "GET", path+"/turns", nil, "", 200)
				if strings.Contains(fmt.Sprint(turns["items"]), "status:completed") {
					return
				}
			}
			time.Sleep(250 * time.Millisecond)
		}
		t.Fatalf("expected %s; turns %v", marker, fixture.api(t, client, "GET", path+"/turns", nil, "", 200))
	}
	submit(pi, "HARNESS_PI_START", "MESSAGES_PI_OK")
	submit(cc, "HARNESS_CC_START", "MESSAGES_CC_OK")
	submit(cc, "HARNESS_CC_FILES", "CC_FILES_OK")
	submit(officialCC, "HARNESS_CC_PLATFORM", "MESSAGES_CC_PLATFORM_OK")
	var payer, billedModel string
	var charged int64
	err = fixture.db.QueryRowContext(ctx, `SELECT l.account_id,u.model_id,l.amount_units
 FROM platform_credit_ledger l JOIN platform_model_usage u ON u.id=l.usage_id
 WHERE u.agent_id=$1 AND l.kind='model_charge'`, officialEmployee).Scan(&payer, &billedModel, &charged)
	if err != nil || payer != ownerID || billedModel != officialID || charged != -14000000 {
		t.Fatalf("CC platform charge: payer=%q model=%q amount=%d err=%v", payer, billedModel, charged, err)
	}
	var directUsage int
	err = fixture.db.QueryRowContext(ctx, `SELECT count(*) FROM platform_model_usage WHERE agent_id=$1`, workspaceEmployee).Scan(&directUsage)
	if err != nil || directUsage != 0 {
		t.Fatalf("workspace CC should not use the credit proxy: usage=%d err=%v", directUsage, err)
	}
	var native string
	if err := fixture.db.QueryRowContext(ctx, "SELECT native_session_id FROM manager_sessions WHERE id=$1", cc).Scan(&native); err != nil || native == "" {
		t.Fatalf("CC native identity: %v", err)
	}
	stop()
	stop = nil
	stop = fixture.startEngineBinary(t, ctx, root, bin, storage)
	submit(cc, "HARNESS_CC_RESUME", "MESSAGES_CC_RESUME_OK")
	var after string
	if err := fixture.db.QueryRowContext(ctx, "SELECT native_session_id FROM manager_sessions WHERE id=$1", cc).Scan(&after); err != nil || after != native {
		t.Fatalf("CC native identity changed after restart: %v", err)
	}
	steer, _ := createEmployee("CC Tool Boundary Steering", "claude_code", "model_profile_id", modelID)
	assertClaudeSteering(t, fixture, client, base, steer, nil, nil)
	plain, _ := createEmployee("CC Plain Generation Steering", "claude_code", "model_profile_id", modelID)
	assertClaudeSteering(t, fixture, client, base, plain, plainGenerating, finishPlain)
	delegation, _ := createEmployee("CC Delegation", "claude_code", "model_profile_id", modelID)
	assertClaudeDelegation(t, fixture, client, base, delegation)
	_, source := createEmployee("CC Approval and Handoff Source", "claude_code", "model_profile_id", modelID)
	_, receiver := createEmployee("CC Handoff Receiver", "claude_code", "model_profile_id", modelID)
	boundaryReceiver.Store(receiver)
	assertClaudeBoundaries(t, fixture, client, base, ownerID, source, receiver)
	multiblock, _ := createEmployee("CC MultiBlock Intermediate", "claude_code", "model_profile_id", modelID)
	truncated, _ := createEmployee("CC MaxTokens Truncated", "claude_code", "model_profile_id", modelID)
	assertClaudeMultiBlockAndTruncation(t, fixture, client, base, multiblock, truncated)
}

func assertClaudeSteering(t *testing.T, fixture *proxyFixture, client *http.Client, base, session string, plainGenerating <-chan struct{}, finishPlain chan<- struct{}) {
	t.Helper()
	path := base + "/sessions/" + session
	post := func(text string) string {
		t.Helper()
		input := fixture.api(t, client, "POST", path+"/inputs", map[string]string{"text": text, "delivery_mode": "steer"}, text, 201)
		return input["id"].(string)
	}
	until := func(label, endpoint, marker string) {
		t.Helper()
		deadline := time.Now().Add(30 * time.Second)
		for time.Now().Before(deadline) {
			resp := fixture.api(t, client, "GET", path+endpoint, nil, "", 200)
			if strings.Contains(fmt.Sprint(resp["items"]), marker) {
				return
			}
			time.Sleep(100 * time.Millisecond)
		}
		t.Fatalf("%s not observed", label)
	}
	var root, steering string
	wantSameTurn := plainGenerating == nil
	if wantSameTurn {
		root = post("HARNESS_CC_TOOL_STEER_ROOT")
		until("active Runner Bash call", "/events?type=agent.tool_use", "bash_start")
		steering = post("HARNESS_CC_STEER_INPUT")
		until("tool result and steering together in the model request", "/events?type=agent.message", "CC_SAME_TURN_STEER_OK")
	} else {
		root = post("HARNESS_CC_PLAIN_ROOT")
		select {
		case <-plainGenerating:
		case <-time.After(30 * time.Second):
			t.Fatal("plain generation did not start")
		}
		steering = post("HARNESS_CC_PLAIN_INPUT")
		finishPlain <- struct{}{}
		until("queued fallback reply", "/events?type=agent.message", "CC_PLAIN_NEXT_TURN_OK")
	}
	deadline := time.Now().Add(10 * time.Second)
	var rootTurn, steerTurn, contextState, status string
	for time.Now().Before(deadline) {
		err := fixture.db.QueryRowContext(t.Context(), `SELECT COALESCE(root.turn_id::text,''),COALESCE(steer.turn_id::text,''),COALESCE(steer.context_state,''),steer.status
 FROM manager_inputs root JOIN manager_inputs steer ON steer.session_id=root.session_id
 WHERE root.id=$1 AND steer.id=$2`, root, steering).Scan(&rootTurn, &steerTurn, &contextState, &status)
		if err != nil {
			t.Fatal(err)
		}
		if status == "processed" {
			break
		}
		time.Sleep(100 * time.Millisecond)
	}
	if rootTurn == "" || steerTurn == "" || (rootTurn == steerTurn) != wantSameTurn || contextState != "committed" || status != "processed" {
		t.Fatalf("steering placement: root=%q steer=%q want same turn=%t context=%q status=%q", rootTurn, steerTurn, wantSameTurn, contextState, status)
	}
}

func claudeMessagesFixture(t *testing.T, w http.ResponseWriter, body map[string]any, pausePlain func()) bool {
	t.Helper()
	input := fmt.Sprint(body["messages"])
	answer := "OK" // Model-profile text proof.
	if strings.Contains(input, ccDelegationChild) {
		answer = "CC_DELEGATION_CHILD_OK"
		if strings.Contains(input, ccDelegationRoot) {
			answer = "CC_DELEGATION_PARENT_OK"
		}
	}
	steeringRoot := strings.Contains(input, "HARNESS_CC_TOOL_STEER_ROOT")
	// The command argument also contains the marker, so require a tool result.
	hasToolResult := strings.Contains(input, "type:tool_result")
	toolReturned := strings.Contains(input, "CC_PROBE_TOOL_RETURNED") && hasToolResult
	toolCall := steeringRoot && !hasToolResult
	if steeringRoot && toolReturned {
		answer = "CC_TOOL_RESULT_WITHOUT_STEERING"
		if strings.Contains(input, "HARNESS_CC_STEER_INPUT") {
			answer = "CC_SAME_TURN_STEER_OK"
		}
	}
	plainRoot := strings.Contains(input, "HARNESS_CC_PLAIN_ROOT") && !strings.Contains(input, "HARNESS_CC_PLAIN_INPUT")
	if plainRoot {
		answer = "CC_PLAIN_FIRST_TURN_OK"
	} else if strings.Contains(input, "HARNESS_CC_PLAIN_INPUT") {
		answer = "CC_PLAIN_NEXT_TURN_OK"
	}
	if strings.Contains(input, "HARNESS_CC_RESUME") {
		answer = "HISTORY_MISSING"
		if strings.Contains(input, "MESSAGES_CC_OK") {
			answer = "MESSAGES_CC_RESUME_OK"
		}
	} else if strings.Contains(input, "HARNESS_CC_PLATFORM") {
		answer = "MESSAGES_CC_PLATFORM_OK"
	} else if strings.Contains(input, "HARNESS_CC_START") {
		answer = "MESSAGES_CC_OK"
	} else if strings.Contains(input, "HARNESS_PI_START") {
		answer = "MESSAGES_PI_OK"
	}
	usage := map[string]int{"input_tokens": 12, "output_tokens": 2}
	msg := map[string]any{"id": "msg_cc_e2e", "type": "message", "role": "assistant", "model": "actual",
		"content": []any{map[string]string{"type": "text", "text": answer}}, "stop_reason": "end_turn", "stop_sequence": nil, "usage": usage}
	if body["stream"] != true {
		w.Header().Set("Content-Type", "application/json")
		if err := json.NewEncoder(w).Encode(msg); err != nil {
			t.Error(err)
		}
		return true
	}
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
	msg["content"], msg["stop_reason"], msg["usage"] = []any{}, nil, map[string]int{"input_tokens": 12, "output_tokens": 0}
	sse("message_start", map[string]any{"message": msg})
	stop := "end_turn"
	if toolCall {
		stop = "tool_use"
		sse("content_block_start", map[string]any{"index": 0, "content_block": map[string]any{"type": "tool_use", "id": "toolu_steering_e2e", "name": "mcp__builtin__bash_start", "input": map[string]any{}}})
		sse("content_block_delta", map[string]any{"index": 0, "delta": map[string]string{"type": "input_json_delta", "partial_json": `{"command":"sleep 7; printf CC_PROBE_TOOL_RETURNED","yield_time_ms":10000}`}})
	} else {
		sse("content_block_start", map[string]any{"index": 0, "content_block": map[string]string{"type": "text", "text": ""}})
		sse("content_block_delta", map[string]any{"index": 0, "delta": map[string]string{"type": "text_delta", "text": answer}})
	}
	if plainRoot {
		if err := http.NewResponseController(w).Flush(); err != nil {
			t.Error(err)
		}
		pausePlain()
	}
	sse("content_block_stop", map[string]any{"index": 0})
	sse("message_delta", map[string]any{"delta": map[string]any{"stop_reason": stop, "stop_sequence": nil}, "usage": map[string]int{"output_tokens": 2}})
	sse("message_stop", map[string]any{})
	return true
}

func claudeFilesFixture(t *testing.T, w http.ResponseWriter, body map[string]any) bool {
	t.Helper()
	if !strings.Contains(claudeLastUserText(body), "HARNESS_CC_FILES") {
		return false
	}
	const file = "cc-native-parity.txt"
	steps := []struct {
		name string
		args map[string]any
		want string
	}{
		{"Write", map[string]any{"file_path": file, "content": "header\nold marker\n"}, "Wrote " + file},
		{"Edit", map[string]any{"file_path": file, "old_string": "old marker", "new_string": "new marker"}, "Updated " + file},
		{"Read", map[string]any{"file_path": file, "offset": 2, "limit": 1}, "2\tnew marker"},
		{"Glob", map[string]any{"pattern": "**/" + file}, file},
		{"Grep", map[string]any{"path": file, "pattern": "new marker", "output_mode": "count"}, file + ":1"},
	}
	catalog := map[string]map[string]any{}
	tools, _ := body["tools"].([]any)
	for _, raw := range tools {
		tool, _ := raw.(map[string]any)
		name, _ := tool["name"].(string)
		catalog[name] = tool
	}
	for _, step := range steps {
		if _, ok := catalog["mcp__builtin__"+step.name]; !ok {
			t.Errorf("Claude request missing Runner %s", step.name)
		}
	}
	for _, name := range []string{"mcp__builtin__apply_patch", "mcp__builtin__read", "Edit", "Bash"} {
		if _, ok := catalog[name]; ok {
			t.Errorf("Claude request unexpectedly exposes %s", name)
		}
	}
	for _, name := range []string{"start", "list", "poll", "write", "terminate"} {
		if _, ok := catalog["mcp__builtin__bash_"+name]; !ok {
			t.Errorf("Claude request missing shared Bash tool %s", name)
		}
	}
	results := claudeToolTexts(body)
	for i, step := range steps {
		if len(results) == i {
			ccBoundaryStream(t, w, body["model"], "mcp__builtin__"+step.name, step.args, "")
			return true
		}
		if !strings.Contains(results[i], step.want) {
			t.Errorf("Claude Runner %s returned %q; want %q", step.name, results[i], step.want)
			ccBoundaryStream(t, w, body["model"], "", nil, "CC_FILES_FAILED")
			return true
		}
	}
	ccBoundaryStream(t, w, body["model"], "", nil, "CC_FILES_OK")
	return true
}

func claudeMultiBlockAndTruncationFixture(t *testing.T, w http.ResponseWriter, body map[string]any) bool {
	t.Helper()
	input := fmt.Sprint(body["messages"])
	sse := func(kind string, event map[string]any) {
		event["type"] = kind
		data, err := json.Marshal(event)
		if err != nil {
			t.Error(err)
			return
		}
		writeFixture(t, w, "event: "+kind+"\ndata: "+string(data)+"\n\n")
	}
	switch {
	case strings.Contains(input, "HARNESS_CC_MULTIBLOCK"):
		w.Header().Set("Content-Type", "text/event-stream")
		hasToolResult := strings.Contains(input, "type:tool_result")
		sse("message_start", map[string]any{"message": map[string]any{"id": "msg_cc_multiblock", "role": "assistant", "type": "message", "model": body["model"], "content": []any{}, "stop_reason": nil, "usage": map[string]int{"input_tokens": 10, "output_tokens": 0}}})
		if !hasToolResult {
			sse("content_block_start", map[string]any{"index": 0, "content_block": map[string]string{"type": "text", "text": ""}})
			sse("content_block_delta", map[string]any{"index": 0, "delta": map[string]string{"type": "text_delta", "text": "CC_INTERMEDIATE_PRELUDE"}})
			sse("content_block_stop", map[string]any{"index": 0})
			sse("content_block_start", map[string]any{"index": 1, "content_block": map[string]any{"type": "tool_use", "id": "toolu_cc_multiblock_glob", "name": "mcp__builtin__Glob", "input": map[string]any{}}})
			sse("content_block_delta", map[string]any{"index": 1, "delta": map[string]string{"type": "input_json_delta", "partial_json": `{"pattern":"*"}`}})
			sse("content_block_stop", map[string]any{"index": 1})
			sse("message_delta", map[string]any{"delta": map[string]any{"stop_reason": "tool_use", "stop_sequence": nil}, "usage": map[string]int{"output_tokens": 4}})
		} else {
			sse("content_block_start", map[string]any{"index": 0, "content_block": map[string]string{"type": "text", "text": ""}})
			sse("content_block_delta", map[string]any{"index": 0, "delta": map[string]string{"type": "text_delta", "text": "CC_MULTIBLOCK_FINAL_OK"}})
			sse("content_block_stop", map[string]any{"index": 0})
			sse("message_delta", map[string]any{"delta": map[string]any{"stop_reason": "end_turn", "stop_sequence": nil}, "usage": map[string]int{"output_tokens": 2}})
		}
		sse("message_stop", map[string]any{})
		return true
	case strings.Contains(input, "HARNESS_CC_MAX_TOKENS"):
		w.Header().Set("Content-Type", "text/event-stream")
		sse("message_start", map[string]any{"message": map[string]any{"id": "msg_cc_max_tokens", "role": "assistant", "type": "message", "model": body["model"], "content": []any{}, "stop_reason": nil, "usage": map[string]int{"input_tokens": 10, "output_tokens": 0}}})
		sse("content_block_start", map[string]any{"index": 0, "content_block": map[string]string{"type": "text", "text": ""}})
		sse("content_block_delta", map[string]any{"index": 0, "delta": map[string]string{"type": "text_delta", "text": "CC_TRUNCATED_PARTIAL"}})
		sse("content_block_stop", map[string]any{"index": 0})
		sse("message_delta", map[string]any{"delta": map[string]any{"stop_reason": "max_tokens", "stop_sequence": nil}, "usage": map[string]int{"output_tokens": 5}})
		sse("message_stop", map[string]any{})
		return true
	default:
		return false
	}
}

func assertClaudeMultiBlockAndTruncation(t *testing.T, fixture *proxyFixture, client *http.Client, base, multiblockSession, truncatedSession string) {
	t.Helper()

	// 1. Multi-block (text + tool_use) in one Messages response persists intermediate text with chat_intermediate.
	mbInput := fixture.api(t, client, "POST", base+"/sessions/"+multiblockSession+"/inputs", map[string]string{"text": "HARNESS_CC_MULTIBLOCK"}, "cc-multiblock-e2e", 201)["id"].(string)
	deadline := time.Now().Add(30 * time.Second)
	for time.Now().Before(deadline) {
		var done bool
		err := fixture.db.QueryRowContext(t.Context(), `SELECT EXISTS(SELECT 1 FROM manager_turns WHERE input_id=$1 AND status='completed' AND result_summary='CC_MULTIBLOCK_FINAL_OK')`, mbInput).Scan(&done)
		if err != nil {
			t.Fatal(err)
		}
		if done {
			break
		}
		time.Sleep(150 * time.Millisecond)
	}
	var intermediateFound, finalFound bool
	rows, err := fixture.db.QueryContext(t.Context(), `SELECT COALESCE(event->>'source_kind',''), event::text FROM manager_session_events WHERE session_id=$1 AND event->>'input_id'=$2 AND event->>'type'='agent.message' ORDER BY seq`, multiblockSession, mbInput)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = rows.Close() }()
	for rows.Next() {
		var kind, raw string
		if err := rows.Scan(&kind, &raw); err != nil {
			t.Fatal(err)
		}
		if strings.Contains(raw, "CC_INTERMEDIATE_PRELUDE") && kind == "chat_intermediate" {
			intermediateFound = true
		}
		if strings.Contains(raw, "CC_MULTIBLOCK_FINAL_OK") && kind == "" {
			finalFound = true
		}
	}
	if err := rows.Err(); err != nil {
		t.Fatal(err)
	}
	if !intermediateFound || !finalFound {
		t.Fatalf("CC multi-block intermediate reply mismatch: intermediate=%t final=%t", intermediateFound, finalFound)
	}

	// 2. Exhausted max_tokens fails turn (never completed) and does not leak CC synthetic API Error bubble.
	mtInput := fixture.api(t, client, "POST", base+"/sessions/"+truncatedSession+"/inputs", map[string]string{"text": "HARNESS_CC_MAX_TOKENS"}, "cc-max-tokens-e2e", 201)["id"].(string)
	deadline = time.Now().Add(30 * time.Second)
	var mtStatus, mtCode string
	for time.Now().Before(deadline) {
		err := fixture.db.QueryRowContext(t.Context(), `SELECT status, COALESCE(error->>'code','') FROM manager_turns WHERE input_id=$1`, mtInput).Scan(&mtStatus, &mtCode)
		if err == nil && mtStatus != "" && mtStatus != "running" {
			break
		}
		time.Sleep(150 * time.Millisecond)
	}
	if mtStatus != "failed" || mtCode != "execution_failed" {
		t.Fatalf("CC max_tokens turn mismatch: status=%q error_code=%q", mtStatus, mtCode)
	}
	var leaked bool
	if err := fixture.db.QueryRowContext(t.Context(), `SELECT EXISTS(SELECT 1 FROM manager_session_events WHERE session_id=$1 AND event->>'input_id'=$2 AND event->>'type'='agent.message' AND (event::text LIKE '%API Error%' OR event::text LIKE '%CLAUDE_CODE_MAX_OUTPUT_TOKENS%'))`, truncatedSession, mtInput).Scan(&leaked); err != nil {
		t.Fatal(err)
	}
	if leaked {
		t.Fatal("CC synthetic max_output_tokens API Error leaked into persisted agent.message events")
	}
}
