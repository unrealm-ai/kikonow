package controller

import (
	"errors"
	"strings"
	"testing"

	platform "github.com/unrealm-ai/kikoteam/backend/internal/platform/service"
)

func TestRelayFailureOutcomeAndErrorClass(t *testing.T) {
	github := platform.RuntimePlugin{PluginID: platform.CatalogID("plugin", "github"), Endpoint: "https://api.githubcopilot.com/mcp/readonly"}
	read := platform.RuntimePlugin{Tools: []platform.MCPTool{{Name: "lookup", ReadOnly: true}}}
	for _, tc := range []struct {
		name         string
		plugin       platform.RuntimePlugin
		tool         string
		err          error
		status, code string
	}{
		{"github cached read", github, "search_issues", platform.Fail("mcp_network_error", 502, "secret"), "failed", "mcp_network_error"},
		{"declared read", read, "lookup", platform.Fail("mcp_protocol_error", 502, "secret"), "failed", "mcp_protocol_error"},
		{"write timeout", github, platform.GitHubCreateIssue, platform.Fail("mcp_network_error", 502, "secret"), "unknown", "mcp_network_error"},
		{"before dispatch", github, platform.GitHubCreateIssue, &platform.MCPNotDispatched{Cause: platform.Fail("mcp_protocol_error", 502, "secret")}, "failed", "mcp_protocol_error"},
		{"auth rejection", github, platform.GitHubCreateIssue, platform.Fail("mcp_auth_failed", 422, "secret"), "failed", "mcp_auth_failed"},
		{"unannotated write", platform.RuntimePlugin{}, "mutate", errors.New("secret"), "unknown", "mcp_upstream_error"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			status, code, msg := relayFailure(tc.plugin, tc.tool, tc.err)
			if status != tc.status || code != tc.code || strings.Contains(msg, "secret") {
				t.Fatalf("status=%s code=%s message=%s", status, code, msg)
			}
		})
	}
}
