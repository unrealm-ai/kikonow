package repository

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"
	"time"

	managerrepo "github.com/unrealm-ai/kikonow/backend/internal/manager/repository"
)

// Drive model decisions with a local fixture; execute the actual Pi, Runner,
// Manager authorization, handoff commit, and recipient turn.
func TestPiTaskCardHandoffEndToEnd(t *testing.T) { testPiTaskCardHandoff(t, false) }

func TestManagerRuntimeWorkAmendmentsEndToEnd(t *testing.T) { testPiTaskCardHandoff(t, true) }

func testPiTaskCardHandoff(t *testing.T, revise bool) {
	if os.Getenv("KIKO_RUNTIME_E2E") != "1" {
		t.Skip("set KIKO_RUNTIME_E2E=1 for actual Engine/Pi process acceptance")
	}
	ctx, cancel := context.WithTimeout(t.Context(), 3*time.Minute)
	defer cancel()
	f := modelProxyFixture(t)
	client := proxyBrowserClient(t)
	owner, wid := f.register(t, client, "pi-card-handoff@example.test")
	base := "/workspaces/" + wid
	modelID := f.createModel(t, client, "chat_completions", false)
	f.api(t, client, "POST", "/accounts/"+owner+"/credit-grants", map[string]string{"amount": "1000", "reason": "Pi handoff fixture"}, "pi-handoff-credit", 201)
	create := func(name string) string {
		t.Helper()
		return f.api(t, client, "POST", base+"/agents", map[string]any{"name": name, "harness": "pi", "platform_model_id": modelID}, "", 201)["id"].(string)
	}
	source, recipient := create("Pi handoff sender"), create("Pi handoff recipient")
	conv := f.api(t, client, "POST", base+"/conversations/web-direct", map[string]any{"agent_id": source}, "", 200)
	sid := f.api(t, client, "POST", base+"/sessions", map[string]any{"conversation_id": conv["id"], "mode": "chat"}, "", 201)["id"].(string)
	const requirement = "核对原始报表，不回滚"
	const result = "PI_RECIPIENT_VERIFIED_REPORT"
	const grant = "PI_HANDOFF_FACTS"
	const changes = "PI_EXTRA_CHECK 再核对昨天的报表"
	const revised = "PI_REVISED_REPORT"
	cardID := regexp.MustCompile(`"task_id"\s*:\s*"([0-9a-f-]{36})"`)
	f.fixtureModel = func(w http.ResponseWriter, body map[string]any) bool {
		var req runtimeRequest
		data, err := json.Marshal(body)
		if err != nil {
			t.Error(err)
			return false
		}
		if err := json.Unmarshal(data, &req); err != nil {
			t.Error(err)
			return false
		}
		var user string
		var tools []string
		for _, m := range req.Messages {
			switch m.Role {
			case "user":
				user, tools = fmt.Sprint(m.Content), nil
			case "tool":
				tools = append(tools, fmt.Sprint(m.Content))
			}
		}
		call := func(name string, args map[string]any) bool {
			for _, candidate := range req.Tools {
				if candidate.Function.Name == name || strings.HasSuffix(candidate.Function.Name, "__"+name) {
					if !strings.Contains(string(candidate.Function.Parameters), `"task_id"`) {
						delete(args, "task_id") // The task's card is implicitly bound.
					}
					humanToolStream(t, w, []string{candidate.Function.Name}, []any{args})
					return true
				}
			}
			t.Errorf("required Pi handoff tool %s was unavailable", name)
			humanTextStream(t, w, "FIXTURE_MISSING_TOOL")
			return true
		}
		fail := func(why string) bool {
			t.Error(why)
			humanTextStream(t, w, "FIXTURE_HANDOFF_ERROR")
			return true
		}
		switch {
		case strings.Contains(user, "PI_REVISE_CARD"):
			sub := cardID.FindStringSubmatch(user)
			if len(sub) != 2 {
				return fail("missing revision target")
			}
			if len(tools) == 0 {
				return call("task_card_supplement", map[string]any{"task_id": sub[1], "changes": changes})
			}
			if !strings.Contains(tools[0], sub[1]) {
				return fail("revision wasn't accepted on the original card: " + tools[0])
			}
			humanTextStream(t, w, "修改已交给原接手员工。")
			return true
		case strings.Contains(user, changes):
			if len(tools) == 0 {
				return call("task_card_get", map[string]any{})
			}
			if !strings.Contains(tools[0], requirement) || !strings.Contains(tools[0], changes) {
				return fail("worker lost a requirement on revision: " + tools[0])
			}
			if len(tools) == 1 {
				return call("task_card_submit_result", map[string]any{"result": revised})
			}
			humanTextStream(t, w, revised)
			return true
		case strings.Contains(user, grant):
			sub := cardID.FindStringSubmatch(user)
			if len(sub) != 2 {
				return fail("recipient handoff input didn't identify the same card")
			}
			switch len(tools) {
			case 0:
				return call("task_card_get", map[string]any{"task_id": sub[1]})
			case 1:
				if !strings.Contains(tools[0], requirement) {
					return fail("recipient couldn't read the original card requirements")
				}
				return call("task_card_submit_result", map[string]any{"task_id": sub[1], "result": result})
			default:
				humanTextStream(t, w, result)
				return true
			}
		case strings.Contains(user, "PI_HANDOFF_START"):
			if len(tools) == 0 {
				return call("task_card_create", map[string]any{"title": "核对报表", "goal": requirement, "request_key": "pi-handoff-card"})
			}
			sub := cardID.FindStringSubmatch(tools[0])
			if len(sub) != 2 {
				return fail("Pi failed to create or identify the original task card")
			}
			switch len(tools) {
			case 1:
				return call("task_card_list_eligible_employees", map[string]any{"task_id": sub[1], "query": "Pi handoff recipient"})
			case 2:
				if !strings.Contains(tools[1], recipient) {
					return fail("Pi recipient missing from authorized handoff directory")
				}
				return call("task_card_handoff", map[string]any{"task_id": sub[1], "target_employee_id": recipient, "summary": grant})
			default:
				humanTextStream(t, w, "PI_HANDOFF_SENT")
				return true
			}
		default:
			return false
		}
	}
	repo, err := filepath.Abs("../../../..")
	if err != nil {
		t.Fatal(err)
	}
	temp := t.TempDir()
	root := confirmationRuntimeRoot(t, repo, temp)
	t.Setenv("KIKO_CONTEXT_ROOT", filepath.Join(temp, "context"))
	t.Setenv("KIKO_RUNTIME_TEMP_ROOT", filepath.Join(temp, "runtime"))
	if binary := os.Getenv("KIKO_TEST_ENGINE_BINARY"); binary != "" {
		defer f.startEngineBinary(t, ctx, root, binary, filepath.Join(temp, "state"))()
	} else {
		defer f.startEngineFrom(t, ctx, repo, root)()
	}
	route := base + "/sessions/" + sid
	f.api(t, client, "POST", route+"/inputs", map[string]string{"text": "PI_HANDOFF_START " + requirement}, "pi-handoff", 201)
	var destination, status, cardState, cardResult, task string
	requested := false
	deadline := time.Now().Add(time.Minute)
	store := &managerrepo.Store{DB: f.db}
	for time.Now().Before(deadline) {
		if err := store.ReconcileCardHandoffs(ctx); err != nil {
			t.Fatal(err)
		}
		err = f.db.QueryRowContext(ctx, `SELECT h.task_id,dst.id, COALESCE(turn.status,''), edition.state, edition.result
 FROM manager_task_card_handoffs h
 JOIN manager_task_card_editions edition ON edition.task_id=h.task_id AND edition.edition=h.edition
 JOIN manager_sessions dst ON dst.id=h.destination_session_id AND dst.task_id=h.task_id
 LEFT JOIN manager_turns turn ON turn.session_id=dst.id AND turn.input_id=dst.initial_input_id
 WHERE h.source_session_id=$1 AND h.source_agent_id=$2 AND h.target_agent_id=$3 AND h.state='committed'`, sid, source, recipient).Scan(&task, &destination, &status, &cardState, &cardResult)
		if err == nil && status == "completed" && cardState == "delivered" && cardResult == result {
			events := f.api(t, client, "GET", base+"/sessions/"+destination+"/events?type=agent.message", nil, "", 200)
			if strings.Contains(fmt.Sprint(events["items"]), result) {
				if !revise {
					return
				}
				if !requested {
					f.api(t, client, "POST", route+"/inputs", map[string]any{"text": `PI_REVISE_CARD {"task_id":"` + task + `"}`, "focus": map[string]string{"task_id": task}}, "pi-revise", 201)
					requested = true
				}
				var delivered bool
				if err := f.db.QueryRowContext(ctx, `SELECT EXISTS (
 SELECT FROM manager_task_card_editions e
 JOIN manager_task_card_inputs a ON a.task_id=e.task_id AND a.edition=e.edition
 JOIN manager_inputs i ON i.id=a.input_id
 WHERE e.task_id=$1 AND e.edition=2 AND e.state='delivered' AND e.result=$2 AND i.session_id=$3
 AND NOT EXISTS (SELECT FROM manager_task_card_editions v WHERE v.task_id=e.task_id AND v.edition=1 AND v.requirements LIKE '%'||$4||'%'))`, task, revised, destination, changes).Scan(&delivered); err != nil {
					t.Fatal(err)
				}
				if delivered {
					return
				}
			}
		}
		time.Sleep(150 * time.Millisecond)
	}
	events := f.api(t, client, "GET", route+"/events", nil, "", 200)
	if destination != "" {
		destEvents := f.api(t, client, "GET", base+"/sessions/"+destination+"/events?type=agent.tool_result", nil, "", 200)
		t.Logf("recipient tool receipts: %v", destEvents["items"])
	}
	t.Fatalf("Pi card failed to hand off and complete: destination=%q status=%q card=%q result=%q err=%v source events=%v", destination, status, cardState, cardResult, err, events["items"])
}
