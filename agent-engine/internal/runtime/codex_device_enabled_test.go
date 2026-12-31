//go:build device_demo

package runtime

import (
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"slices"
	"strings"
	"sync/atomic"
	"testing"

	"github.com/unrealm-ai/kikonow/agent-engine/internal/codexlab"
)

func TestCodexDeviceRejectsForgedOrStaleRoutes(t *testing.T) {
	for _, scenario := range []string{
		"non-web", "group", "channel", "task", "correction", "report", "not-fixed", "different-owner", "duplicate",
		"wrong-path", "absolute", "query", "wrong-grant", "changed-grant-and-path", "other-plugin", "unknown-tool",
		"other-engine", "wrong-secret", "forged-ticket", "stale-turn", "different-input", "new-generation", "extra-header",
	} {
		t.Run(scenario, func(t *testing.T) {
			b, work, turn, cfg := deviceProjectionFixture(t)
			p := &cfg.Resources.Plugins[0]
			switch scenario {
			case "non-web":
				turn.Input.PrincipalType = "trigger"
			case "group":
				cfg.ChatCatalogGroup = true
			case "channel":
				*cfg.ChatCatalogChannel = true
			case "task":
				cfg.Mode, work.Mode = "task", "task"
			case "correction":
				turn.Input.CorrectionOnly = true
			case "report":
				cfg.ReportOnly = true
			case "not-fixed":
				cfg.FixedChatCatalog = false
			case "different-owner":
				cfg.AgentID = NewID()
			case "duplicate":
				cfg.Resources.Plugins = append(cfg.Resources.Plugins, *p)
			case "wrong-path":
				p.Endpoint = "/mcp/plugin-connections/" + p.AccountID
			case "absolute":
				p.Endpoint = "http://127.0.0.1:1" + p.Endpoint
			case "query":
				p.Endpoint += "?extra=true"
			case "wrong-grant":
				p.AccountID = NewID()
			case "changed-grant-and-path":
				p.AccountID = NewID()
				p.Endpoint = "/mcp/plugin-connections/device-bridge/" + p.AccountID
			case "other-plugin":
				p.PluginID = NewID()
			case "unknown-tool":
				p.Tools[1].Name = "device_unknown"
			case "other-engine":
				b.EngineID = NewID()
				work.EngineID = b.EngineID
			case "wrong-secret":
				b.Token = strings.Repeat("y", 40)
			case "forged-ticket":
				p.Headers["Authorization"] += "a"
			case "stale-turn":
				turn.ID = NewID()
			case "different-input":
				turn.Input.ID = NewID()
			case "new-generation":
				work.Generation++
			case "extra-header":
				p.Headers["Cookie"] = "x"
			}
			servers := map[string]codexlab.MCPServer{"runner": {URL: "unchanged"}}
			projectCodexDevice(b, work, turn, cfg, servers)
			if len(servers) != 1 || servers["runner"].URL != "unchanged" {
				t.Fatal("invalid device configuration changed the server map")
			}
		})
	}
}

func TestCodexDeviceBridgeUsesScopedRelayAndRevokesOnCleanup(t *testing.T) {
	b, work, turn, cfg := deviceProjectionFixture(t)
	plugin := cfg.Resources.Plugins[0]
	var calls atomic.Int32
	manager := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		calls.Add(1)
		if r.URL.RequestURI() != plugin.Endpoint || r.Header.Get("Authorization") != plugin.Headers["Authorization"] ||
			r.Header.Get("Cookie") != "" || r.Header.Get("X-Kiko-Actor") != "" {
			t.Error("wrong relay path or authorization")
		}
		w.Header().Set("Content-Type", "application/json")
		if _, err := w.Write([]byte(`{"jsonrpc":"2.0","id":1,"result":{"content":[{"type":"text","text":"ok"}]}}`)); err != nil {
			t.Error(err)
		}
	}))
	defer manager.Close()
	b.URL = manager.URL
	servers := map[string]codexlab.MCPServer{}
	projectCodexDevice(b, work, turn, cfg, servers)
	server := servers["plugin_device"]
	if len(servers) != 1 || server.AwaitTool != "device_status" || !slices.Equal(server.Tools, []string{"device_read_text", "device_status"}) {
		t.Fatal("unexpected device tool set")
	}
	wire := httptest.NewUnstartedServer(nil)
	defer wire.Close()
	bridge, err := codexlab.NewMCPBridge("http://"+wire.Listener.Addr().String(), "", b.URL)
	if err != nil {
		t.Fatal(err)
	}
	wire.Config.Handler = bridge
	wire.Start()
	applied, _, cleanup, err := bridge.RegisterTurn(servers, false)
	if err != nil {
		t.Fatal(err)
	}
	defer cleanup()
	route := applied["plugin_device"]
	if !strings.HasPrefix(route.URL, wire.URL+"/kiko-codex-mcp/") || len(route.Headers) != 0 || strings.Contains(route.URL, plugin.AccountID) {
		t.Fatal("exposed the grant or Manager credentials to the native client")
	}
	call := func(name string, want int) {
		t.Helper()
		body := fmt.Sprintf(`{"jsonrpc":"2.0","id":1,"method":"tools/call","params":{"name":%q,"arguments":{"path":"challenge.txt"}}}`, name)
		req, err := http.NewRequestWithContext(t.Context(), http.MethodPost, route.URL, strings.NewReader(body))
		if err != nil {
			t.Fatal(err)
		}
		req.Header.Set("Authorization", "Bearer caller")
		req.Header.Set("Cookie", "test=caller")
		req.Header.Set("X-Kiko-Actor", "caller")
		res, err := wire.Client().Do(req)
		if err != nil {
			t.Fatal(err)
		}
		defer func() { _ = res.Body.Close() }()
		data, err := io.ReadAll(res.Body)
		if err != nil || want == http.StatusOK && !strings.Contains(string(data), `"text":"ok"`) {
			t.Fatalf("%s: missing Manager response, err = %v", name, err)
		}
		if res.StatusCode != want {
			t.Fatalf("%s: got HTTP %d, want %d", name, res.StatusCode, want)
		}
	}
	call("device_read_text", http.StatusOK)
	call("device_run_action", http.StatusForbidden)
	cleanup()
	call("device_read_text", http.StatusNotFound)
	if calls.Load() != 1 {
		t.Fatalf("Manager received %d requests, want 1", calls.Load())
	}
}
