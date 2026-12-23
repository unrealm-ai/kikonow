package repository

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	ps "github.com/unrealm-ai/kikoteam/backend/internal/platform/service"
)

const installFixturePrompt = "GitHub Skill 已验证，帮我把它安装到当前 AI 员工"

func TestEmployeeManagementEngineWebSkillPermission(t *testing.T) {
	if os.Getenv("KIKO_RUNTIME_E2E") != "1" {
		t.Skip("enable real Engine/Pi runtime")
	}
	f := modelProxyFixture(t)
	ownerClient, memberClient := proxyBrowserClient(t), proxyBrowserClient(t)
	owner, w := f.register(t, ownerClient, "management-owner@example.test")
	member, _ := f.register(t, memberClient, "management-user@example.test")
	reviewExec(t, f.db, `INSERT INTO platform_members(workspace_id,user_id,role) VALUES($1,$2,'member')`, w, member)
	model := f.createModel(t, ownerClient, "chat_completions", true)
	employee := f.api(t, ownerClient, "POST", "/workspaces/"+w+"/agents", map[string]string{"name": "物流员工", "harness": "pi", "platform_model_id": model}, "", 201)["id"].(string)
	reviewExec(t, f.db, "UPDATE platform_credit_wallets SET balance_units=10000000000000 WHERE account_id=$1", owner)
	f.fixtureModel = func(out http.ResponseWriter, body map[string]any) bool {
		return employeeManagementFixtureReply(t, out, body)
	}
	root, err := filepath.Abs("../../../..")
	if err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithTimeout(t.Context(), 90*time.Second)
	defer cancel()
	stop := f.startEngine(t, ctx, root)
	defer stop()
	base := "/workspaces/" + w
	c := f.api(t, memberClient, "POST", base+"/conversations/web-direct", map[string]string{"agent_id": employee}, "", 200)
	// Use an actual Web message as the root; the model fixture drives the normal
	// delegation tool, then interprets the execution Agent's CLI denial.
	chat := f.api(t, memberClient, "POST", base+"/sessions", map[string]any{"mode": "chat", "conversation_id": c["id"], "input": map[string]string{"text": installFixturePrompt}}, ps.NewID(), 201)
	for ctx.Err() == nil {
		var result string
		err = f.db.QueryRowContext(ctx, `SELECT COALESCE(turn.result_summary,'') FROM manager_turns turn JOIN manager_sessions sess ON sess.id=turn.session_id
 JOIN manager_tasks task ON task.id=sess.task_id WHERE task.source_chat_session_id=$1 AND turn.status='completed' ORDER BY turn.finished_at DESC LIMIT 1`, chat["id"]).Scan(&result)
		if err == nil {
			if !strings.Contains(result, "没有权限") {
				t.Fatal("wrong execution result:", result)
			}
			var count int
			if err = f.db.QueryRow(`SELECT count(*) FROM manager_session_events e JOIN manager_sessions s ON s.id=e.session_id JOIN manager_tasks k ON k.id=s.task_id
 WHERE k.source_chat_session_id=$1 AND e.event->>'type'='agent.tool_result' AND e.event->>'title' LIKE '%bash_start%'`, chat["id"]).Scan(&count); err != nil || count != 2 {
				t.Fatal("expected two CLI tool results", count, err)
			}
			return
		}
		if !errors.Is(err, sql.ErrNoRows) {
			t.Fatal(err)
		}
		time.Sleep(250 * time.Millisecond)
	}
	t.Fatal("engine did not finish management task:", err)
}

func employeeManagementFixtureReply(t *testing.T, out http.ResponseWriter, body map[string]any) bool {
	t.Helper()
	b, err := json.Marshal(body)
	if err != nil {
		t.Error(err)
		return false
	}
	var r runtimeRequest
	if json.Unmarshal(b, &r) != nil || !strings.Contains(string(b), installFixturePrompt) {
		return false
	}
	var user string
	var results []string
	for _, m := range r.Messages {
		switch m.Role {
		case "user":
			user, results = reminderText(m.Content), nil
		case "tool":
			results = append(results, fmt.Sprint(m.Content))
		}
	}
	const denied = "你没有权限安装这个 Skill，请联系员工管理员。"
	if strings.Contains(user, "任务回告") || strings.Contains(user, "任务回报") {
		humanTextStream(t, out, denied)
		return true
	}
	tools := reportToolCatalog(r)
	if tools["mcp__task_delegation__task_card_start_sub_session"] != "" {
		fixtureHandoff(t, out, r, "安装 Skill 权限测试", installFixturePrompt, nil)
		return true
	}
	commands := []string{
		"kiko employee resources --resource-type skill --name 'GitHub logistics'",
		"kiko employee get --config-key capability_packages",
	}
	if len(results) == 1 && !strings.Contains(results[0], "exit_code") {
		t.Errorf("resource query did not finish: %.500s", results[0])
	}
	if len(results) >= len(commands) {
		if !strings.Contains(results[1], "employee_management_forbidden") {
			t.Errorf("employee config read did not return an authorization denial: %.500s", results[1])
		}
		humanTextStream(t, out, denied)
		return true
	}
	humanToolStream(t, out, []string{"mcp__builtin__bash_start"}, []any{map[string]any{
		"command": commands[len(results)], "yield_time_ms": 10000,
	}})
	return true
}
