//go:build device_demo

package repository

import (
	"bufio"
	"bytes"
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/http/httptest"
	"net/http/httputil"
	"net/url"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/unrealm-ai/kikonow/backend/internal/platform/service"
	"golang.org/x/crypto/bcrypt"
)

// Only the model is scripted. Run the actual server, database, Engine, Pi,
// Runner, selected device CLI (including interactive login) and system wc.
func TestDeviceBridgeEndToEnd(t *testing.T) {
	if os.Getenv("KIKO_RUNTIME_E2E") != "1" {
		t.Skip("set KIKO_RUNTIME_E2E=1 and build device-bridge first")
	}
	db, models, workspace, actor := modelFixture(t)
	dir := t.TempDir()
	root, err := filepath.Abs("../../../..")
	if err != nil {
		t.Fatal(err)
	}
	impl := os.Getenv("KIKO_TEST_DEVICE_IMPL")
	var cli string
	switch impl {
	case "", "ts":
		impl = "ts"
		cli = filepath.Join(root, "device-bridge/ts/dist/main.js")
	case "swift":
		cli = filepath.Join(root, "device-bridge/swift/.build/debug/kiko-device")
	default:
		t.Fatal("KIKO_TEST_DEVICE_IMPL must be ts or swift")
	}
	if binary := os.Getenv("KIKO_TEST_DEVICE_BINARY"); binary != "" {
		cli, err = filepath.Abs(binary)
		if err != nil {
			t.Fatal(err)
		}
	}
	if info, e := os.Stat(cli); e != nil || !info.Mode().IsRegular() || info.Mode().Perm()&0111 == 0 {
		t.Fatalf("missing device executable, run sh device-bridge/e2e/verify.sh %s or set KIKO_TEST_DEVICE_BINARY", impl)
	}
	t.Logf("Device implementation: %s", impl)
	// A cold Go link can dominate the test on development machines. Build the
	// services before starting the interactive, time-limited scenario.
	buildDeviceServices(t, root, dir)
	ctx, cancel := context.WithTimeout(context.Background(), 3*time.Minute)
	t.Cleanup(cancel)
	shared := filepath.Join(dir, "shared")
	if err = os.Mkdir(shared, 0700); err != nil {
		t.Fatal(err)
	}
	challenge := service.NewID()
	if err = os.WriteFile(filepath.Join(shared, "challenge.txt"), []byte(challenge+"\nsecond\nthird\n"), 0600); err != nil {
		t.Fatal(err)
	}
	script := &deviceModel{challenge: challenge}
	provider := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { script.reply(t, w, r) }))
	t.Cleanup(provider.Close)
	models.AllowLoopbackHTTP = true
	config := configForTest()
	config.BaseURL = provider.URL + "/v1"
	config.ModelID = "fixture-model"
	probe, err := models.Test(ctx, workspace, actor, service.ModelTestRequest{ModelConfig: config})
	if err != nil {
		t.Fatal(err)
	}
	model, err := models.Save(ctx, workspace, actor, "", service.ModelSaveRequest{ModelConfig: config, TestReceipt: probe.Receipt})
	if err != nil {
		t.Fatal(err)
	}
	if _, err = models.Change(ctx, workspace, actor, model.ID, "set-default", model.Version, true); err != nil {
		t.Fatal(err)
	}
	agents := &service.AgentService{Store: NewAgentStore(db)}
	create := func(name string) string {
		a, e := agents.Create(ctx, workspace, actor, service.AgentCreate{Name: name, ModelProfileID: model.ID})
		if e != nil {
			t.Fatal(e)
		}
		return a.ID
	}
	first, second := create("Device One"), create("Device Two")
	token, password := service.NewID(), service.NewID()+"_Ab1"
	hash, err := bcrypt.GenerateFromPassword([]byte(password), bcrypt.MinCost)
	if err != nil {
		t.Fatal(err)
	}
	reviewExec(t, db, "UPDATE platform_accounts SET password_hash=$1, is_platform_admin=true WHERE id=$2", string(hash), actor)
	reviewExec(t, db, "INSERT INTO platform_sessions(token_hash,account_id,expires_at) VALUES($1,$2,$3)", service.HashToken(token), actor, time.Now().Add(time.Hour))
	origin := runDeviceServices(t, ctx, db, root, dir, string(models.Secret))
	// Exercise a real lost offer and a lost acknowledgement after the file
	// was created. The agent and the approving account connect directly.
	deviceOrigin, checkLostResponses := deviceFaultProxy(t, origin)
	call := deviceWebClient(t, ctx, origin, token)
	base := "/api/v1/workspaces/" + workspace
	withBrowser := os.Getenv("KIKO_TEST_DEVICE_WEB") != ""
	browser := func(action, value string) {
		t.Helper()
		cmd := exec.CommandContext(ctx, "node", filepath.Join(root, "web/test/browser-device-bridge.mjs"), origin, workspace, action)
		cmd.Stdin = strings.NewReader(token + "\n" + value + "\n")
		if out, e := cmd.CombinedOutput(); e != nil {
			t.Fatalf("browser %s: %v %s", action, e, out)
		}
	}
	start := func(agent string, bindSession, window bool) string {
		t.Helper()
		args := []string{"serve", "--server", deviceOrigin, "--root", shared, "--state-dir", filepath.Join(dir, "ledger"), "--allow", "read,create,count-lines"}
		if window {
			args = []string{"demo-window", "--server", origin, "--state-dir", filepath.Join(dir, "ledger")}
		}
		if agent != "" {
			args = append(args, "--agent", agent)
		}
		cmd := exec.CommandContext(ctx, cli, args...)
		cmd.Stdin = strings.NewReader("yes\n")
		pipe, e := cmd.StdoutPipe()
		if e != nil {
			t.Fatal(e)
		}
		runDeviceChild(t, cmd, dir)
		scanner := bufio.NewScanner(pipe)
		field := func(key string) string {
			t.Helper()
			for scanner.Scan() {
				if v, ok := strings.CutPrefix(scanner.Text(), key+"="); ok {
					return v
				}
			}
			t.Fatalf("missing %s CLI field %s (%v)", impl, key, scanner.Err())
			return ""
		}
		code := field("user_code")
		if bindSession && withBrowser && !window {
			browser("pair", code)
		} else if bindSession {
			call("POST", base+"/device-grants", map[string]any{"user_code": code, "bind_session": true}, "")
		} else {
			approve := exec.CommandContext(ctx, cli, "authorize", "--server", origin, "--workspace", workspace)
			approve.Stdin = strings.NewReader("models@example.test\n" + password + "\n" + code + "\nyes\n")
			if out, e := approve.CombinedOutput(); e != nil {
				t.Fatalf("authorize: %v %s", e, out)
			}
		}
		grant := field("grant_id")
		if field("status") != "online" {
			t.Fatal("not online")
		}
		go func() {
			for scanner.Scan() {
			}
		}()
		return grant
	}
	sessions := map[string]string{}
	rounds := map[string]int{}
	chat := func(agent, mode string) {
		t.Helper()
		t.Logf("Web Chat %s (employee 1 = %v)", mode, agent == first)
		script.mu.Lock()
		script.mode, script.step, script.done = mode, 0, false
		script.mu.Unlock()
		rounds[agent]++
		text := map[string]string{"text": fmt.Sprintf("device acceptance %s %d", mode, rounds[agent])}
		if sessions[agent] == "" {
			conversation := call("POST", base+"/conversations/web-direct", map[string]string{"agent_id": agent}, "")["id"]
			session := call("POST", base+"/sessions", map[string]any{"conversation_id": conversation, "mode": "chat", "input": text}, service.NewID())
			sessions[agent] = base + "/sessions/" + session["id"].(string)
		} else {
			call("POST", sessions[agent]+"/inputs", text, service.NewID())
		}
		liveAwaitTurn(t, ctx, db, call, sessions[agent], rounds[agent])
		script.mu.Lock()
		defer script.mu.Unlock()
		if !script.done {
			t.Fatalf("model did not finish %s, stopped at step %d", mode, script.step)
		}
	}
	grant := start(first, false, false)
	chat(second, "hidden")
	chat(first, "files")
	checkLostResponses()
	data, err := os.ReadFile(filepath.Join(shared, "report.txt"))
	if err != nil || string(data) != challenge+" 3" {
		t.Fatalf("local report mismatch: %v", err)
	}
	admin := call("GET", "/api/v1/platform/devices", nil, "")
	items := admin["items"].([]any)
	if len(items) != 1 || items[0].(map[string]any)["operation_count"] != float64(4) || strings.Contains(fmt.Sprint(admin), challenge) {
		t.Fatalf("unexpected device metadata: %v", admin)
	}
	call("POST", base+"/device-grants/"+grant+"/revoke", map[string]any{}, "")
	chat(first, "hidden")
	grant = start("", false, false)
	chat(first, "read")
	chat(second, "read")
	var deviceID string
	for _, it := range call("GET", "/api/v1/platform/devices", nil, "")["items"].([]any) {
		v := it.(map[string]any)
		if v["grant_id"] == grant {
			deviceID = v["device_id"].(string)
		}
	}
	if deviceID == "" {
		t.Fatal("active device missing")
	}
	if withBrowser {
		browser("revoke", deviceID)
	} else {
		call("POST", "/api/v1/platform/devices/"+deviceID+"/revoke", map[string]any{}, "")
	}
	chat(second, "hidden")
	start("", true, false)
	chat(second, "read")
	reviewExec(t, db, "DELETE FROM platform_sessions WHERE token_hash=$1", service.HashToken(token))
	token = service.NewID()
	reviewExec(t, db, "INSERT INTO platform_sessions(token_hash,account_id,expires_at) VALUES($1,$2,$3)", service.HashToken(token), actor, time.Now().Add(time.Hour))
	call = deviceWebClient(t, ctx, origin, token)
	chat(first, "hidden")
	if os.Getenv("KIKO_TEST_DEVICE_WINDOW") == "1" {
		g := start(first, true, true)
		chat(first, "window")
		call("POST", base+"/device-grants/"+g+"/revoke", map[string]any{}, "")
		chat(first, "hidden")
	}
	if os.Getenv("KIKO_TEST_DEVICE_EMBEDDED") == "1" {
		id, wait := startEmbeddedDevice(t, ctx, dir, root, impl, cli, origin, workspace, token, func() string {
			for _, it := range call("GET", base+"/devices?q=Embedded", nil, "")["items"].([]any) {
				d := it.(map[string]any)
				if d["status"] == "online" && d["mode"] == "any" {
					return d["grant_id"].(string)
				}
			}
			return ""
		})
		chat(first, "embedded")
		chat(second, "embedded")
		call("POST", base+"/device-grants/"+id+"/revoke", map[string]any{}, "")
		wait()
		chat(second, "hidden")
	}
}

// Disconnect after the backend commits the response but before the CLI receives
// it. The third operation is the exclusive file creation. Duplicate delivery
// must produce one local write and one counted operation.
func deviceFaultProxy(t *testing.T, origin string) (string, func()) {
	t.Helper()
	upstream, err := url.Parse(origin)
	if err != nil {
		t.Fatal(err)
	}
	proxy := httputil.NewSingleHostReverseProxy(upstream)
	var offers, completions atomic.Int32
	proxy.ModifyResponse = func(r *http.Response) error {
		path := r.Request.URL.Path
		dropOffer := strings.HasSuffix(path, "/poll") && r.StatusCode == 200 && offers.Add(1) == 1
		dropAck := strings.HasSuffix(path, "/complete") && r.StatusCode == 204 && completions.Add(1) == 3
		if dropOffer || dropAck {
			return errors.New("test response lost")
		}
		return nil
	}
	proxy.ErrorHandler = func(http.ResponseWriter, *http.Request, error) { panic(http.ErrAbortHandler) }
	server := httptest.NewServer(proxy)
	t.Cleanup(server.Close)
	return server.URL, func() {
		t.Helper()
		if offers.Load() != 5 || completions.Load() != 5 {
			t.Fatalf("lost response recovery: got %d offers and %d receipts, want 5 of each", offers.Load(), completions.Load())
		}
	}
}

// A separate host uses an existing login with either the Swift library or a
// TypeScript child over stdio. The child never receives the host login.
func startEmbeddedDevice(t *testing.T, ctx context.Context, dir, root, impl, cli, origin, workspace, token string, online func() string) (string, func()) {
	t.Helper()
	options, err := json.Marshal(map[string]string{"server": origin, "workspace": workspace, "cookie": token})
	if err != nil {
		t.Fatal(err)
	}
	file := filepath.Join(dir, "login.json")
	if err = os.WriteFile(file, options, 0600); err != nil {
		t.Fatal(err)
	}
	proc, cancel := context.WithTimeout(ctx, 75*time.Second)
	var cmd *exec.Cmd
	if impl == "swift" {
		// verify.sh already built and tested this bundle before starting the server.
		// Keep compilation outside the lifetime of the temporary login.
		cmd = exec.CommandContext(proc, "sh", filepath.Join(root, "device-bridge/swift/Scripts/test.sh"), "--skip-build", "--filter", "embeddedLoginSharesOnlyThisWorkspace")
		cmd.Env = os.Environ()
	} else {
		cmd = exec.CommandContext(proc, "node", filepath.Join(root, "device-bridge/e2e/host.mjs"), cli)
		cmd.Env = []string{"PATH=" + os.Getenv("PATH")}
	}
	cmd.Env = append(cmd.Env, "KIKO_DEVICE_EMBEDDED_FIXTURE="+file)
	var output bytes.Buffer
	cmd.Stdout = &output
	cmd.Stderr = &output
	if err = cmd.Start(); err != nil {
		cancel()
		t.Fatal(err)
	}
	done := make(chan struct{})
	go func() { err = cmd.Wait(); close(done) }()
	t.Cleanup(func() { cancel(); <-done })
	for {
		if id := online(); id != "" {
			return id, func() {
				t.Helper()
				<-done
				if err != nil {
					t.Fatalf("embedded test: %v %s", err, output.String())
				}
			}
		}
		select {
		case <-done:
			t.Fatalf("embedded exit before activation: %v %s", err, output.String())
		case <-time.After(200 * time.Millisecond):
		}
	}
}

type deviceModel struct {
	mu              sync.Mutex
	mode, challenge string
	step            int
	done            bool
}

func (s *deviceModel) reply(t *testing.T, w http.ResponseWriter, r *http.Request) {
	var b runtimeRequest
	if err := json.NewDecoder(r.Body).Decode(&b); err != nil || len(b.Messages) == 0 {
		t.Error("unexpected model request")
		http.Error(w, "invalid", 400)
		return
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	const prefix = "mcp__plugin_device__device_"
	names := map[string]bool{}
	for _, tool := range b.Tools {
		if name, ok := strings.CutPrefix(tool.Function.Name, prefix); ok {
			names[name] = true
		}
	}
	invoke := func(name string, args map[string]string) {
		if !names[name] {
			t.Errorf("missing %s in %v", name, names)
			humanTextStream(t, w, "missing tool")
			return
		}
		s.step++
		humanToolStream(t, w, []string{prefix + name}, []any{args})
	}
	// Pi can append a capability reminder after a tool response. Check the
	// result of the latest assistant call only, never an earlier turn.
	var last string
	for i := len(b.Messages) - 1; i >= 0 && b.Messages[i].Role != "assistant"; i-- {
		if b.Messages[i].Role == "tool" {
			last = fmt.Sprint(b.Messages[i].Content)
			break
		}
	}
	require := func(marker string) bool {
		if strings.Contains(last, marker) {
			return true
		}
		t.Errorf("step %d expected %q in %.500s", s.step, marker, last)
		humanTextStream(t, w, "unexpected tool response")
		return false
	}
	switch {
	case s.mode == "window":
		if names["read_text"] || names["run_action"] {
			t.Error("file capability in window grant")
		}
		s.done = s.window(t, w, last, invoke)
		if !s.done {
			return
		}
	case s.mode == "hidden":
		if len(names) != 0 {
			t.Error("tools visible outside grant")
		}
	case s.step == 0:
		if s.mode == "embedded" && (names["create_text"] || names["run_action"]) {
			t.Error("embedded read-only grant exposed additional actions")
		}
		if names["window_snapshot"] || names["press"] {
			t.Error("desktop capability in file grant")
		}
		invoke("read_text", map[string]string{"path": "challenge.txt"})
		return
	case s.step == 1:
		if !require(s.challenge) {
			return
		}
		if s.mode == "files" {
			invoke("run_action", map[string]string{"action": "count-lines", "path": "challenge.txt", "request_key": "count-1"})
			return
		}
	case s.step == 2 || s.step == 3:
		if s.step == 2 && !require(`"line_count":3`) {
			return
		}
		if s.step == 3 && !require("report.txt") {
			return
		}
		invoke("create_text", map[string]string{"path": "report.txt", "text": s.challenge + " 3", "request_key": "write-1"})
		return
	case s.step == 4:
		if !require("succeeded") {
			return
		}
		invoke("read_text", map[string]string{"path": "report.txt"})
		return
	case s.step == 5:
		if !require(s.challenge + " 3") {
			return
		}
	}
	s.done = true
	humanTextStream(t, w, "device acceptance complete")
}

func (s *deviceModel) window(t *testing.T, w http.ResponseWriter, last string, invoke func(string, map[string]string)) bool {
	bad := func() bool {
		t.Errorf("invalid AppKit response at step %d: %.500s", s.step, last)
		humanTextStream(t, w, "invalid window result")
		return false
	}
	if s.step%2 == 0 {
		if s.step > 0 && !strings.Contains(last, `"ok":true`) {
			return bad()
		}
		invoke("window_snapshot", map[string]string{})
		return false
	}
	var snapshot struct {
		ID       string `json:"snapshot_id"`
		Elements []struct {
			ID    string `json:"element_id"`
			Value string `json:"value"`
		} `json:"elements"`
	}
	idx := strings.IndexByte(last, '{')
	if idx < 0 || json.NewDecoder(strings.NewReader(last[idx:])).Decode(&snapshot) != nil || snapshot.ID == "" {
		return bad()
	}
	values := map[string]string{}
	for _, v := range snapshot.Elements {
		values[v.ID] = v.Value
	}
	if len(values) != 3 {
		return bad()
	}
	switch s.step {
	case 1:
		invoke("set_text", map[string]string{"snapshot_id": snapshot.ID, "element_id": "input", "text": s.challenge, "request_key": "fill"})
	case 3:
		if values["input"] != s.challenge || values["result"] != "" {
			return bad()
		}
		invoke("press", map[string]string{"snapshot_id": snapshot.ID, "element_id": "echo", "request_key": "click"})
	case 5:
		if values["result"] != s.challenge {
			return bad()
		}
		return true
	default:
		return bad()
	}
	return false
}

func buildDeviceServices(t *testing.T, root, dir string) {
	t.Helper()
	for _, build := range []struct{ folder, name, target string }{
		{"backend", "backend", "./cmd/backend"},
		{"backend", "kiko", "./cli/cmd/kiko"},
		{"agent-engine", "engine", "./cmd/agent-engine"},
	} {
		cmd := exec.CommandContext(t.Context(), "go", "build", "-tags", "device_demo", "-o", filepath.Join(dir, build.name), build.target)
		cmd.Dir = filepath.Join(root, build.folder)
		if out, e := cmd.CombinedOutput(); e != nil {
			t.Fatalf("%v: %s", e, out)
		}
	}
}

func runDeviceServices(t *testing.T, ctx context.Context, db *sql.DB, root, dir, secret string) string {
	t.Helper()
	var schema string
	if e := db.QueryRowContext(ctx, "SELECT current_schema()").Scan(&schema); e != nil {
		t.Fatal(e)
	}
	dsn, err := url.Parse(os.Getenv("BACKEND_TEST_DATABASE_URL"))
	if err != nil {
		t.Fatal(err)
	}
	q := dsn.Query()
	q.Set("search_path", schema)
	dsn.RawQuery = q.Encode()
	l, e := net.Listen("tcp", "127.0.0.1:0")
	if e != nil {
		t.Fatal(e)
	}
	addr := l.Addr().String()
	if e = l.Close(); e != nil {
		t.Fatal(e)
	}
	origin := "http://" + addr
	env := []string{"PATH=" + os.Getenv("PATH"), "HOME=" + dir, "DATABASE_URL=" + dsn.String(), "KIKO_HTTP_ADDRESS=" + addr, "KIKO_BACKEND_URL=" + origin,
		"KIKO_PUBLIC_ORIGIN=" + origin, "KIKO_ENGINE_TOKEN=" + service.NewID(), "KIKO_REPO_ROOT=" + root, "KIKO_CLI_BIN=" + filepath.Join(dir, "kiko"),
		"KIKO_STORAGE_LOCAL_ROOT=" + filepath.Join(dir, "state"), "KIKO_CONTEXT_ROOT=" + filepath.Join(dir, "context"), "KIKO_RUNTIME_TEMP_ROOT=" + filepath.Join(dir, "runtime"),
		"KIKO_ENGINE_HOST_ID=device-acceptance", "KIKO_ENGINE_IDLE_TIMEOUT=30s", "KIKO_SANDBOX_MODE=process"}
	backend := exec.CommandContext(ctx, filepath.Join(dir, "backend"))
	backend.Env = append(env, "KIKO_AUTH_SECRET="+secret)
	if web := os.Getenv("KIKO_TEST_DEVICE_WEB"); web != "" {
		backend.Env = append(backend.Env, "KIKO_WEB_DIR="+web)
	}
	runDeviceChild(t, backend, dir)
	client := http.Client{Timeout: time.Second}
	for i := 0; i < 150; i++ {
		res, e := client.Get(origin + "/readyz")
		if e == nil {
			_ = res.Body.Close()
			if res.StatusCode == 204 {
				break
			}
		}
		if i == 149 {
			t.Fatal("backend did not start")
		}
		time.Sleep(100 * time.Millisecond)
	}
	engine := exec.CommandContext(ctx, filepath.Join(dir, "engine"))
	engine.Env = env
	runDeviceChild(t, engine, dir)
	return origin
}

func runDeviceChild(t *testing.T, cmd *exec.Cmd, dir string) {
	t.Helper()
	cmd.Dir = dir
	f, e := os.CreateTemp(dir, filepath.Base(cmd.Path)+"-*.log")
	if e != nil {
		t.Fatal(e)
	}
	cmd.Stderr = f
	if cmd.Stdout == nil {
		cmd.Stdout = f
	}
	if e = cmd.Start(); e != nil {
		_ = f.Close()
		t.Fatal(e)
	}
	t.Cleanup(func() {
		if err := cmd.Process.Signal(os.Interrupt); err != nil && !errors.Is(err, os.ErrProcessDone) {
			t.Error(err)
		}
		done := make(chan struct{})
		go func() {
			if err := cmd.Wait(); err != nil {
				t.Logf("%s exited: %v", filepath.Base(cmd.Path), err)
			}
			close(done)
		}()
		select {
		case <-done:
		case <-time.After(6 * time.Second):
			_ = cmd.Process.Kill()
			<-done
		}
		_ = f.Close()
		if t.Failed() {
			lines, err := os.ReadFile(f.Name())
			if err != nil {
				t.Error(err)
				return
			}
			t.Logf("%s: %s", filepath.Base(cmd.Path), lines[max(0, len(lines)-2200):])
		}
	})
}

func deviceWebClient(t *testing.T, ctx context.Context, origin, token string) func(string, string, any, string) map[string]any {
	client := http.Client{Timeout: 5 * time.Second}
	return func(method, path string, value any, key string) map[string]any {
		t.Helper()
		var b bytes.Buffer
		if value != nil {
			if e := json.NewEncoder(&b).Encode(value); e != nil {
				t.Fatal(e)
			}
		}
		req, e := http.NewRequestWithContext(ctx, method, origin+path, &b)
		if e != nil {
			t.Fatal(e)
		}
		req.AddCookie(&http.Cookie{Name: "kiko_session", Value: token})
		req.Header.Set("X-CSRF-Protection", "1")
		req.Header.Set("Content-Type", "application/json")
		if key != "" {
			req.Header.Set("Idempotency-Key", key)
		}
		res, e := client.Do(req)
		if e != nil {
			t.Fatal(e)
		}
		defer func() { _ = res.Body.Close() }()
		body, e := io.ReadAll(res.Body)
		if e != nil || res.StatusCode/100 != 2 {
			t.Fatalf("%s %s status %d %s: %v", method, path, res.StatusCode, body, e)
		}
		var v map[string]any
		if len(body) > 0 {
			if e = json.Unmarshal(body, &v); e != nil {
				t.Fatal(e)
			}
		}
		return v
	}
}
