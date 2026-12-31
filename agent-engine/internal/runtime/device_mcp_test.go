//go:build device_demo

package runtime

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"sync/atomic"
	"testing"
	"time"

	"github.com/unrealm-ai/kikonow/agent-engine/internal/integration"
	"github.com/unrealm-ai/kikonow/agent-engine/internal/pi"
	"github.com/unrealm-ai/kikonow/agent-engine/internal/repository"
	toolcontract "github.com/unrealm-ai/kikonow/contracts/mcp"
)

// Exercise the installed upstream Pi and both production extensions across
// multiple prompts. Only the model and the remote HTTP endpoint are fixtures.
func TestDeviceToolsRotateWithinOnePiChat(t *testing.T) {
	root, err := filepath.Abs("../..")
	if err != nil {
		t.Fatal(err)
	}
	binary := filepath.Join(root, "node_modules/.bin/pi")
	if _, err = os.Stat(binary); err != nil {
		t.Skip("run npm ci in agent-engine to install pinned upstream Pi")
	}
	t.Setenv("KIKO_RUNTIME_TEMP_ROOT", t.TempDir())
	steps := []struct{ input, grant string }{
		{"unbound", ""}, {"first", "alpha"}, {"next", "alpha"}, {"revoked", ""}, {"restored", "beta"},
	}
	var step, calls, results atomic.Int32
	const endpoint = "/mcp/plugin-connections/device-bridge/"
	const nativeTool = "mcp__plugin_device__device_read_text"
	relay := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		want := steps[step.Load()]
		var msg struct {
			ID     json.RawMessage
			Method string
			Params struct {
				Name      string
				Arguments map[string]string
			}
		}
		if want.grant == "" || r.URL.Path != endpoint+want.grant || r.Header.Get("Authorization") != "Bearer signed-"+want.input ||
			json.NewDecoder(r.Body).Decode(&msg) != nil || msg.Method != "tools/call" || msg.Params.Name != "device_read_text" ||
			len(msg.Params.Arguments) != 1 || msg.Params.Arguments["path"] != "challenge.txt" {
			t.Errorf("turn %s: unexpected MCP request %s %s", want.input, r.URL.Path, msg.Method)
			w.WriteHeader(403)
			return
		}
		calls.Add(1)
		w.Header().Set("Content-Type", "application/json")
		if _, err := fmt.Fprintf(w, `{"jsonrpc":"2.0","id":%s,"result":{"content":[{"type":"text","text":"receipt-%s"}]}}`, msg.ID, want.input); err != nil {
			t.Error(err)
		}
	}))
	defer relay.Close()
	model := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		want := steps[step.Load()]
		var req struct {
			Messages []struct {
				Role    string
				Content json.RawMessage
			}
			Tools []struct{ Function struct{ Name string } }
		}
		body, err := io.ReadAll(r.Body)
		if err != nil || json.Unmarshal(body, &req) != nil || len(req.Messages) == 0 ||
			bytes.Contains(body, []byte("signed-")) || bytes.Contains(body, []byte(endpoint)) {
			t.Error("malformed model request or leaked device credentials")
			w.WriteHeader(400)
			return
		}
		have := false
		for _, tool := range req.Tools {
			have = have || tool.Function.Name == nativeTool
		}
		if have != (want.grant != "") {
			t.Errorf("turn %s: device exposure=%v", want.input, have)
		}
		last := req.Messages[len(req.Messages)-1]
		finish := "stop"
		delta := `{"role":"assistant","content":"done"}`
		if last.Role == "tool" {
			if !bytes.Contains(last.Content, []byte("receipt-"+want.input)) {
				t.Errorf("turn %s: incorrect tool result %s", want.input, last.Content)
			}
			results.Add(1)
		} else if have {
			finish = "tool_calls"
			delta = fmt.Sprintf(`{"role":"assistant","tool_calls":[{"index":0,"id":"call_%s","type":"function","function":{"name":"%s","arguments":"{\"path\":\"challenge.txt\"}"}}]}`, want.input, nativeTool)
		}
		w.Header().Set("Content-Type", "text/event-stream")
		for _, chunk := range []string{fmt.Sprintf(`{"index":0,"delta":%s,"finish_reason":null}`, delta), fmt.Sprintf(`{"index":0,"delta":{},"finish_reason":"%s"}`, finish)} {
			if _, err := fmt.Fprintf(w, "data: {\"id\":\"test\",\"object\":\"chat.completion.chunk\",\"choices\":[%s]}\n\n", chunk); err != nil {
				t.Error(err)
			}
		}
		if _, err := fmt.Fprint(w, "data: [DONE]\n\n"); err != nil {
			t.Error(err)
		}
	}))
	defer model.Close()

	ctx, cancel := context.WithTimeout(t.Context(), 45*time.Second)
	defer cancel()
	worker := Worker{Root: t.TempDir(), Backend: &integration.Backend{URL: relay.URL}, Pi: binary, Launcher: filepath.Join(root, "scripts/pi.sh")}
	chat := repository.Work{Assignment: repository.Assignment{SessionID: NewID()}, WorkspaceID: "w", AgentID: "a", ConversationID: "conv", Mode: "chat"}
	spec, err := toolcontract.Load("device_read_text", false)
	if err != nil {
		t.Fatal(err)
	}
	var client *pi.Client
	var signature string
	for index, current := range steps {
		step.Store(int32(index))
		cfg := integration.HarnessConfig{WorkspaceID: "w", AgentID: "a", ConversationID: "conv", SessionID: chat.SessionID,
			Mode: "chat", FixedChatCatalog: true, ChatExecution: true, APIKey: "fixture"}
		cfg.Configuration.Protocol, cfg.Configuration.BaseURL, cfg.Configuration.ModelID = "chat_completions", model.URL+"/v1", "fixture-model"
		if current.grant != "" {
			cfg.CapabilityToken = "signed-policy-" + current.input
			cfg.Resources.Plugins = []integration.Plugin{{PluginID: "device", AccountID: current.grant,
				Endpoint: endpoint + current.grant, Headers: map[string]string{"Authorization": "Bearer signed-" + current.input},
				Tools: []integration.PluginTool{{Name: spec.Name, Description: spec.Description, InputSchema: spec.InputSchema, SchemaDigest: digest(spec.InputSchema)}}}}
		}
		prepared, next, err := worker.prepareConfiguration(ctx, chat, repository.Turn{Input: repository.Input{ID: current.input}}, cfg, integration.Endpoint{})
		if err != nil {
			t.Fatal(err)
		}
		if index != 0 && next != signature {
			t.Fatal("device grants caused a Pi process restart")
		}
		signature = next
		// This fixture has no task-card server. Keep just the connection under test.
		delete(prepared.ChatMCP, "artifacts")
		config := prepared.piConfig()
		if err = config.PrepareHumanTools(); err != nil {
			t.Fatal(err)
		}
		if client == nil {
			client, err = pi.Start(ctx, config, "")
			if err != nil {
				t.Fatal(err)
			}
			defer client.Close() //nolint:errcheck // Explicit test teardown.
		}
		stop, err := client.Prompt(ctx, current.input, nil, func(u pi.Update) {
			if u["type"] == "extension_error" {
				t.Errorf("turn %s: extension error %v", current.input, u["error"])
			}
		})
		if err != nil || stop != "end_turn" {
			t.Fatalf("turn %s: stop=%s, err=%v", current.input, stop, err)
		}
	}
	if calls.Load() != 3 || results.Load() != 3 {
		t.Fatalf("device calls=%d delivered results=%d, want 3 each", calls.Load(), results.Load())
	}
}
