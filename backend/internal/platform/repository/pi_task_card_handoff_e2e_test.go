package repository

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/url"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strings"
	"testing"
	"time"

	managerrepo "github.com/unrealm-ai/kikonow/backend/internal/manager/repository"
	manager "github.com/unrealm-ai/kikonow/backend/internal/manager/service"
)

// Drive model decisions with a local fixture; execute the actual Pi, Runner,
// Manager authorization, handoff commit, and recipient turn.
func TestPiTaskCardHandoffEndToEnd(t *testing.T) { testPiTaskCardHandoff(t, false, false) }

func TestPiTaskCardHandoffWaitsForSourceBash(t *testing.T) {
	testPiTaskCardHandoff(t, false, true)
}

func TestPiTaskCardHandoffBrowserAfterRestart(t *testing.T) {
	if os.Getenv("KIKO_TEST_HANDOFF_BROWSER") == "" {
		t.Skip("set KIKO_TEST_HANDOFF_BROWSER for browser acceptance")
	}
	testPiTaskCardHandoff(t, false, false)
}

func TestManagerRuntimeWorkAmendmentsEndToEnd(t *testing.T) { testPiTaskCardHandoff(t, true, false) }

func testPiTaskCardHandoff(t *testing.T, revise, holdBash bool) {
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
	var releaseBash string
	if holdBash {
		releaseBash = filepath.Join(t.TempDir(), "release-source-bash")
	}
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
		req, _ = splitProjectedReminder(req)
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
		case strings.Contains(user, "[系统消息] 任务回告") && strings.Contains(user, result):
			humanTextStream(t, w, "PI_HANDOFF_REPORTED")
			return true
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
		case strings.Contains(user, "PI_HANDOFF_OTHER"):
			humanTextStream(t, w, "PI_OTHER_ROUND_COMPLETED")
			return true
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
				if holdBash {
					return call("bash_start", map[string]any{"command": fmt.Sprintf("while [ ! -f %q ]; do sleep 0.1; done", releaseBash), "yield_time_ms": 0})
				}
				return call("task_card_handoff", map[string]any{"task_id": sub[1], "target_employee_id": recipient, "summary": grant})
			case 3:
				if holdBash {
					if !strings.Contains(tools[2], "running") {
						return fail("source Bash did not start: " + tools[2])
					}
					return call("task_card_handoff", map[string]any{"task_id": sub[1], "target_employee_id": recipient, "summary": grant})
				}
				humanTextStream(t, w, "PI_HANDOFF_SENT")
				return true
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
	browser := ""
	if t.Name() == "TestPiTaskCardHandoffBrowserAfterRestart" {
		browser = os.Getenv("KIKO_TEST_HANDOFF_BROWSER")
	}
	var stop func()
	binary := os.Getenv("KIKO_TEST_ENGINE_BINARY")
	if binary != "" {
		stop = f.startEngineBinary(t, ctx, root, binary, filepath.Join(temp, "state"))
	} else {
		stop = f.startEngineFrom(t, ctx, repo, root)
	}
	defer func() {
		if stop != nil {
			stop()
		}
	}()
	browserPhase := func(phase, task string) {
		t.Helper()
		u, e := url.Parse(f.server.URL)
		if e != nil {
			t.Fatal(e)
		}
		token := ""
		for _, c := range client.Jar.Cookies(u) {
			if c.Name == "kiko_session" {
				token = c.Value
			}
		}
		if token == "" {
			t.Fatal("missing fixture session cookie")
		}
		cmd := exec.CommandContext(ctx, "node", browser, f.server.URL, wid, source, phase, task)
		cmd.Stdin = strings.NewReader(token)
		if out, e := cmd.CombinedOutput(); e != nil {
			t.Fatalf("browser handoff %s: %v %s", phase, e, out)
		} else {
			t.Logf("%s", out)
		}
	}
	route := base + "/sessions/" + sid
	if browser != "" {
		if binary == "" {
			t.Fatal("browser restart requires KIKO_TEST_ENGINE_BINARY")
		}
		// Wait for the actual Engine registration/heartbeat before interrupting it.
		// Stopping a process before it registers would test process launch, not restart recovery.
		var firstEngine string
		readyBy := time.Now().Add(15 * time.Second)
		for time.Now().Before(readyBy) {
			if f.db.QueryRowContext(ctx, `SELECT id FROM manager_engines WHERE host_id='model-proxy-test' AND accepting AND heartbeat_seq>0 ORDER BY last_seen_at DESC LIMIT 1`).Scan(&firstEngine) == nil {
				break
			}
			time.Sleep(100 * time.Millisecond)
		}
		if firstEngine == "" {
			t.Fatal("Engine did not become ready before restart")
		}
		stop()
		stop = nil
		stop = f.startEngineBinary(t, ctx, root, binary, filepath.Join(temp, "state"))
		browserPhase("begin", "")
	} else {
		f.api(t, client, "POST", route+"/inputs", map[string]string{"text": "PI_HANDOFF_START " + requirement}, "pi-handoff", 201)
	}
	if holdBash {
		waitingBy := time.Now().Add(30 * time.Second)
		var waiting bool
		for time.Now().Before(waitingBy) {
			err = f.db.QueryRowContext(ctx, `SELECT EXISTS(SELECT FROM manager_task_card_handoffs h
 JOIN manager_turns t ON t.id=h.source_turn_id JOIN manager_sessions s ON s.id=h.source_session_id
 WHERE s.id=$1 AND h.state='preparing' AND h.destination_session_id IS NULL
 AND t.finished_at IS NOT NULL AND s.background_process_count>0)`, sid).Scan(&waiting)
			if err != nil {
				t.Fatal(err)
			}
			if waiting {
				break
			}
			time.Sleep(100 * time.Millisecond)
		}
		if !waiting {
			t.Fatal("source turn did not end with the card waiting for its live Bash")
		}
		f.api(t, client, "POST", route+"/inputs", map[string]string{"text": "PI_HANDOFF_OTHER"}, "pi-other-round", 201)
		waitingBy = time.Now().Add(30 * time.Second)
		for time.Now().Before(waitingBy) {
			err = f.db.QueryRowContext(ctx, `SELECT EXISTS(SELECT FROM manager_turns t
 JOIN manager_task_card_handoffs h ON h.source_session_id=t.session_id
 WHERE t.session_id=$1 AND t.result_summary='PI_OTHER_ROUND_COMPLETED' AND h.state='preparing')`, sid).Scan(&waiting)
			if err != nil {
				t.Fatal(err)
			}
			if waiting {
				break
			}
			time.Sleep(100 * time.Millisecond)
		}
		if !waiting {
			t.Fatal("unrelated chat turn did not finish while the handoff was waiting")
		}
		if err = os.WriteFile(releaseBash, nil, 0600); err != nil {
			t.Fatal(err)
		}
	}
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
				detail := f.api(t, client, "GET", base+"/tasks/"+task, nil, "", 200)
				if detail["conversation_id"] != conv["id"] {
					t.Fatalf("task detail no longer belongs to the original chat: %v", detail["conversation_id"])
				}
				items := f.api(t, client, "GET", base+"/tasks?conversation_id="+conv["id"].(string), nil, "", 200)
				if !strings.Contains(fmt.Sprint(items["items"]), task) {
					t.Fatalf("task missing from original conversation after handoff")
				}

				if !revise {
					if browser != "" {
						// The receiver's completed result must be admitted back to the original chat and rendered.
						var reportTurn string
						e := f.db.QueryRowContext(ctx, `SELECT id FROM manager_turns WHERE session_id=$1 AND status='completed' ORDER BY turn_no LIMIT 1`, destination).Scan(&reportTurn)
						if e != nil {
							t.Fatal(e)
						}
						// Normal callback and recovery converge on the same receipt.
						if _, e = store.ReportTaskResult(ctx, manager.TaskResult{TurnID: reportTurn}); e != nil {
							t.Fatal(e)
						}
						browserPhase("verify", task)
						var reports int
						if e = f.db.QueryRowContext(ctx, `SELECT count(*) FROM manager_task_reports WHERE source_turn_id=$1 AND target_session_id=$2 AND status='admitted'`, reportTurn, sid).Scan(&reports); e != nil || reports != 1 {
							t.Fatalf("original chat reports=%d err=%v", reports, e)
						}
					}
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
