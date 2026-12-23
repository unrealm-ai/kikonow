package repository

import (
	"database/sql"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/unrealm-ai/kikoteam/backend/internal/platform/integration"
	"github.com/unrealm-ai/kikoteam/backend/internal/platform/service"
)

func TestManagedCLIEndToEnd(t *testing.T) { testManagerRuntime(t, "cli") }

const fakePAT = "local-only-github-test-credential"
const fakeTenant = "t-local-only-tenant-credential"

type cliFixture struct {
	socket    string
	downloads atomic.Int32
	exchanges atomic.Int32
	offline   atomic.Bool
}

func newCLIFixture(t *testing.T) *cliFixture {
	t.Helper()
	dir, err := os.MkdirTemp("/tmp", "kiko-cli-")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		if err := os.RemoveAll(dir); err != nil {
			t.Error(err)
		}
	})
	f := &cliFixture{socket: filepath.Join(dir, "api.sock")}
	listener, err := net.Listen("unix", f.socket)
	if err != nil {
		t.Fatal(err)
	}
	srv := &http.Server{ReadHeaderTimeout: time.Second, Handler: http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/repos/example/cli/contents/sample.txt" || r.Method != "GET" || r.Header.Get("Authorization") != "token "+fakePAT && r.Header.Get("Authorization") != "Bearer "+fakePAT {
			http.Error(w, "unexpected request", http.StatusForbidden)
			return
		}
		f.downloads.Add(1)
		if _, err := io.WriteString(w, "from-local-github"); err != nil {
			t.Error(err)
		}
	})}
	go func() {
		if err := srv.Serve(listener); !errors.Is(err, http.ErrServerClosed) {
			t.Error(err)
		}
	}()
	t.Cleanup(func() { _ = srv.Close() })
	return f
}

func (f *cliFixture) RoundTrip(r *http.Request) (*http.Response, error) {
	data := ""
	switch {
	case r.URL.String() == "https://api.github.com/user" && r.Header.Get("Authorization") == "Bearer "+fakePAT:
		data = `{"login":"fixture"}`
	case r.URL.String() == "https://open.feishu.cn/open-apis/auth/v3/tenant_access_token/internal" && r.Method == "POST":
		body, err := io.ReadAll(r.Body)
		_ = r.Body.Close()
		if err != nil || !strings.Contains(string(body), "local-only-app-secret") {
			return nil, fmt.Errorf("missing app credentials")
		}
		f.exchanges.Add(1)
		if f.offline.Load() {
			return nil, errors.New("fixture token service offline")
		}
		data = `{"code":0,"expire":7200,"tenant_access_token":"` + fakeTenant + `"}`
	default:
		return nil, fmt.Errorf("unexpected provider request")
	}
	return &http.Response{StatusCode: 200, Body: io.NopCloser(strings.NewReader(data)), Header: make(http.Header)}, nil
}

func (f *cliFixture) reply(t *testing.T, w http.ResponseWriter, b runtimeRequest) {
	var user string
	var results []string
	for _, m := range b.Messages {
		switch m.Role {
		case "user":
			user, results = fmt.Sprint(m.Content), nil
		case "tool":
			results = append(results, fmt.Sprint(m.Content))
		}
	}
	prompt := runtimeSystemPrompt(b)
	for _, secret := range []string{fakePAT, fakeTenant, "local-only-app-secret"} {
		if strings.Contains(fmt.Sprint(b.Messages), secret) {
			t.Error("credential reached model")
			humanTextStream(t, w, "failed")
			return
		}
	}
	tool := func(name string, args any) { humanToolStream(t, w, []string{"mcp__builtin__" + name}, []any{args}) }
	if strings.Contains(user, "cli-media") {
		if !strings.Contains(prompt, "ffmpeg-media") || strings.Contains(prompt, "github-files") {
			t.Error("unexpected media Skill set")
		}
		if len(results) == 0 {
			tool("bash_start", map[string]any{"command": `set -eu
test -z "${GH_TOKEN-}${LARKSUITE_CLI_TENANT_ACCESS_TOKEN-}"
ffmpeg -nostdin -v error -f lavfi -i sine=duration=0.2 -n sample.wav
ffprobe -v error -show_entries stream=codec_type sample.wav`, "yield_time_ms": 10000})
			return
		}
		if !strings.Contains(results[0], "audio") {
			t.Errorf("FFmpeg failed %.350s", results[0])
		}
	} else if strings.Contains(user, "cli-connected") {
		loc := regexp.MustCompile(`<location>([^<]+/github-files/SKILL\.md)</location>`).FindStringSubmatch(prompt)
		if loc == nil || !strings.Contains(prompt, "feishu-bot") {
			t.Error("CLI Skills missing")
			humanTextStream(t, w, "failed")
			return
		}
		switch len(results) {
		case 0:
			tool("read", map[string]string{"path": loc[1]})
			return
		case 1:
			if !strings.Contains(results[0], "gh api") {
				t.Error("GitHub Skill not read")
			}
			f.offline.Store(true)
			tool("bash_start", map[string]any{"command": "touch unexpected", "yield_time_ms": 10000})
			return
		case 2:
			if !strings.Contains(results[1], "cli_authorization_unavailable") || !strings.Contains(results[1], "without_cli_credentials") {
				t.Error("provider outage did not block launch with recovery guidance")
			}
			tool("bash_start", map[string]any{"without_cli_credentials": true, "command": `set -eu
test ! -e unexpected
test -z "${GH_TOKEN-}${LARKSUITE_CLI_TENANT_ACCESS_TOKEN-}${LARKSUITE_CLI_APP_ID-}${LARKSUITE_CLI_PROXY_KEY-}${KIKO_CLI_GRANT-}"
ffmpeg -version >/dev/null
echo cli-local`, "yield_time_ms": 10000})
			return
		case 3:
			if !strings.Contains(results[2], "cli-local") || f.exchanges.Load() != 2 {
				t.Error("credential-free launch failed during provider outage")
			}
			f.offline.Store(false)
			cmd := fmt.Sprintf(`set -eu
test -n "$GH_TOKEN" && test -n "$LARKSUITE_CLI_TENANT_ACCESS_TOKEN"
test -z "${LARKSUITE_CLI_APP_SECRET-}"
test "$LARKSUITE_CLI_APP_ID" = cli_fixture
export GH_CONFIG_DIR="$(mktemp -d)" GH_NO_UPDATE_NOTIFIER=1
printf 'http_unix_socket: %s\n' > "$GH_CONFIG_DIR/config.yml"
gh api repos/example/cli/contents/sample.txt -H 'Accept: application/vnd.github.raw+json' > downloaded.txt
test "$(cat downloaded.txt)" = from-local-github
# Git must resolve exactly the same PAT without echoing it into the transcript.
credential=$(printf "protocol=https\nhost=github.com\n\n" | git -c credential.helper= -c 'credential.helper=!gh auth git-credential' credential fill)
test "$(printf "%%s\n" "$credential" | sed -n 's/^password=//p')" = "$GH_TOKEN"
unset credential
lark-cli api GET /open-apis/bot/v3/info --dry-run --as bot > feishu.json
grep -q '"identity": "bot"' feishu.json
echo "$GH_TOKEN"
echo "$LARKSUITE_CLI_TENANT_ACCESS_TOKEN"
echo cli-success`, f.socket)
			tool("bash_start", map[string]any{"command": cmd, "yield_time_ms": 10000})
			return
		case 4:
			if !strings.Contains(results[3], "cli-success") || strings.Count(results[3], "[REDACTED]") < 2 {
				t.Errorf("CLI execution failed %.500s", results[3])
			}
			tool("bash_start", map[string]any{"command": `set -eu
test -n "$GH_TOKEN" && test -n "$LARKSUITE_CLI_TENANT_ACCESS_TOKEN"
test -z "${LARKSUITE_CLI_APP_SECRET-}"
test -n "$GH_CONFIG_DIR" && test -n "$LARKSUITE_CLI_CONFIG_DIR"
test "$GH_PROMPT_DISABLED" = 1
echo cli-reuse`, "yield_time_ms": 10000})
			return
		default:
			if !strings.Contains(results[4], "cli-reuse") {
				t.Error("second CLI launch failed")
			}
		}
	}
	humanTextStream(t, w, "OK")
}

func (f *cliFixture) verify(t *testing.T, db *sql.DB, runtime *service.RuntimeService, workspace, actor, agent, base, root string, call func(string, string, any, string) map[string]any, wait func(func() bool)) {
	t.Helper()
	ctx := t.Context()
	catalog, err := service.BuiltinCatalog()
	if err != nil {
		t.Fatal(err)
	}
	if err = SyncCatalog(ctx, db, catalog, runtime.Skills.Assets); err != nil {
		t.Fatal(err)
	}
	runtime.Plugins.CLIProviders = integration.CLIProviders(&http.Client{Transport: f})
	var media, connected []service.PackagePlugin
	for _, p := range catalog.Plugins {
		if p.Key != "ffmpeg" && p.Key != "github-cli" && p.Key != "feishu-cli" {
			continue
		}
		ref := p.Ref()
		pin := service.PackagePlugin{PluginID: ref.ID, VersionID: ref.VersionID}
		if p.Auth == "none" {
			media = append(media, pin)
			continue
		}
		secret := fakePAT
		if p.Key == "feishu-cli" {
			secret = `{"app_id":"cli_fixture","app_secret":"local-only-app-secret"}`
		}
		put := service.PluginAccountPut{Name: "Test", PluginVersionID: ref.VersionID, Secret: &secret}
		if _, err = runtime.Plugins.PutAccount(ctx, workspace, actor, "", ref.ID, put); err == nil {
			t.Fatal("shared CLI account accepted")
		}
		account, e := runtime.Plugins.PutAccount(ctx, workspace, actor, agent, ref.ID, put)
		if e != nil {
			t.Fatal(e)
		}
		var encrypted []byte
		if e = db.QueryRowContext(ctx, "SELECT credential FROM platform_plugin_effective_connections WHERE id=$1", account.ID).Scan(&encrypted); e != nil || len(encrypted) == 0 || strings.Contains(string(encrypted), secret) {
			t.Fatal("credential storage failed", e)
		}
		connected = append(connected, pin)
	}
	run := func(label string, pins []service.PackagePlugin) {
		t.Helper()
		if _, e := runtime.Packages.Create(ctx, workspace, actor, agent, service.PackageCreate{Name: label, Plugins: pins}); e != nil {
			t.Fatal(e)
		}
		c := call("POST", base+"/conversations", map[string]any{"agent_id": agent}, "")["id"].(string)
		id := call("POST", base+"/sessions", map[string]any{"conversation_id": c, "mode": "task", "input": map[string]string{"text": label}}, label)["id"].(string)
		wait(func() bool {
			var n int
			return db.QueryRowContext(ctx, "SELECT count(*) FROM manager_turns WHERE session_id=$1 AND status='completed'", id).Scan(&n) == nil && n == 1
		})
		if label == "cli-connected" {
			data, e := os.ReadFile(filepath.Join(root, "workspaces", workspace, "projects", "conv-"+c, "downloaded.txt"))
			if e != nil || string(data) != "from-local-github" {
				t.Error("project file missing", e)
			}
		}
	}
	if len(media) != 1 || len(connected) != 2 {
		t.Fatal("expected exactly the three CLI fixtures")
	}
	run("cli-media", media)
	if f.exchanges.Load() != 1 {
		t.Error("media task requested a token")
	}
	run("cli-connected", connected)
	if f.downloads.Load() != 1 || f.exchanges.Load() != 3 {
		t.Errorf("downloads=%d token exchanges=%d", f.downloads.Load(), f.exchanges.Load())
	}
}
