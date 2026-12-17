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
	fixture.fixtureModel = func(w http.ResponseWriter, body map[string]any) bool {
		if body["max_tokens"] == nil {
			return false // default fixture handles OpenAI Chat Completions.
		}
		return claudeMessagesFixture(t, w, body)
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
	ctx, cancel := context.WithTimeout(t.Context(), 3*time.Minute)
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
}

func claudeMessagesFixture(t *testing.T, w http.ResponseWriter, body map[string]any) bool {
	t.Helper()
	input := fmt.Sprint(body["messages"])
	answer := "OK" // Model-profile text proof.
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
	sse("content_block_start", map[string]any{"index": 0, "content_block": map[string]string{"type": "text", "text": ""}})
	sse("content_block_delta", map[string]any{"index": 0, "delta": map[string]string{"type": "text_delta", "text": answer}})
	sse("content_block_stop", map[string]any{"index": 0})
	sse("message_delta", map[string]any{"delta": map[string]any{"stop_reason": "end_turn", "stop_sequence": nil}, "usage": map[string]int{"output_tokens": 2}})
	sse("message_stop", map[string]any{})
	return true
}
