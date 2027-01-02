//go:build device_demo

package runtime

import (
	"crypto/hmac"
	"crypto/sha256"
	"encoding/base64"
	"encoding/json"
	"net/url"
	"slices"
	"strings"

	"github.com/unrealm-ai/kikonow/agent-engine/internal/codexlab"
	"github.com/unrealm-ai/kikonow/agent-engine/internal/integration"
	"github.com/unrealm-ai/kikonow/agent-engine/internal/repository"
)

// This is a turn-scoped Manager service. Never broaden codexPluginRoutes to
// accept arbitrary paths or non-UUID plugin IDs.
func projectCodexDevice(b *integration.Backend, work repository.Work, turn repository.Turn, cfg integration.HarnessConfig, servers map[string]codexlab.MCPServer) {
	if cfg.Mode != "chat" || cfg.ReportOnly || !cfg.FixedChatCatalog || !cfg.EmployeeResourcesAllowed() ||
		cfg.ChatCatalogGroup || cfg.ChatCatalogChannel == nil || *cfg.ChatCatalogChannel ||
		work.TaskID != "" || work.ChatGroup || turn.Input.CorrectionOnly || turn.Input.PrincipalType != "web" || turn.Input.ChannelPrincipalID != nil ||
		!configurationOwnerMatches(work, cfg) || b == nil {
		return
	}
	var match *integration.Plugin
	for i := range cfg.Resources.Plugins {
		if cfg.Resources.Plugins[i].PluginID == "device" {
			if match != nil {
				return
			}
			match = &cfg.Resources.Plugins[i]
		}
	}
	if match == nil || !uuidPattern.MatchString(match.AccountID) || match.Endpoint != "/mcp/plugin-connections/device-bridge/"+match.AccountID ||
		len(match.Headers) != 1 || !validDeviceTicket(b, work, turn, match.AccountID, match.Headers["Authorization"]) {
		return
	}
	base, err := url.Parse(b.URL)
	if err != nil || base.Scheme != "http" || base.Hostname() == "" || base.User != nil || base.RawQuery != "" ||
		base.ForceQuery || base.Fragment != "" || (base.Path != "" && base.Path != "/") {
		return
	}
	tools := codexDeviceToolNames(match)
	if !slices.Contains(tools, "device_status") {
		return
	}
	servers["plugin_device"] = codexlab.MCPServer{
		URL: base.JoinPath(match.Endpoint).String(), Headers: map[string]string{"Authorization": match.Headers["Authorization"]},
		Tools: tools, AwaitTool: "device_status",
	}
}

func codexDeviceToolNames(plugin *integration.Plugin) []string {
	var tools []string
	for _, tool := range plugin.Tools {
		switch tool.Name {
		case "device_status", "device_operation_status", "device_read_text", "device_create_text", "device_run_action",
			"device_window_snapshot", "device_set_text", "device_press":
			if slices.Contains(tools, tool.Name) {
				return nil
			}
			tools = append(tools, tool.Name)
		default:
			return nil
		}
	}
	slices.Sort(tools)
	return tools
}

// The Backend signs a DelegationIdentity with a grant- and turn-specific key.
// Verify the same envelope before publishing a native route. The Manager still
// verifies current device, user and execution permissions on every request.
func validDeviceTicket(b *integration.Backend, work repository.Work, turn repository.Turn, grant, auth string) bool {
	raw, ok := strings.CutPrefix(auth, "Bearer "+turn.ID+".")
	if !ok || len(raw) > 2048 || len(b.Token) < 32 || !uuidPattern.MatchString(turn.ID) || !uuidPattern.MatchString(turn.Input.ID) ||
		b.EngineID != work.EngineID || !uuidPattern.MatchString(b.EngineID) || !uuidPattern.MatchString(work.SessionID) ||
		!uuidPattern.MatchString(work.AssignmentID) || work.Generation < 1 {
		return false
	}
	payload, sig, ok := strings.Cut(raw, ".")
	if !ok {
		return false
	}
	data, err := base64.RawURLEncoding.DecodeString(payload)
	if err != nil || base64.RawURLEncoding.EncodeToString(data) != payload {
		return false
	}
	mac := hmac.New(sha256.New, []byte(b.Token+"/device/"+grant+"/"+turn.ID))
	if _, err = mac.Write(append([]byte("task-delegation:"), data...)); err != nil ||
		!hmac.Equal([]byte(sig), []byte(base64.RawURLEncoding.EncodeToString(mac.Sum(nil)))) {
		return false
	}
	var identity struct {
		InputID  string `json:"input_id"`
		EngineID string `json:"engine_id"`
		repository.Assignment
	}
	return json.Unmarshal(data, &identity) == nil && identity.InputID == turn.Input.ID &&
		identity.EngineID == b.EngineID && identity.Assignment == work.Assignment
}
