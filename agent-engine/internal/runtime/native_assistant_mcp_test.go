package runtime

import (
	"testing"

	"github.com/unrealm-ai/kikoteam/agent-engine/internal/codexlab"
	"github.com/unrealm-ai/kikoteam/agent-engine/internal/integration"
	"github.com/unrealm-ai/kikoteam/agent-engine/internal/repository"
)

func TestNativeAssistantToolsFollowManagerGrant(t *testing.T) {
	for _, tc := range []struct {
		name                        string
		report, confirm, correction bool
		wantDemo                    bool
	}{
		{name: "ordinary", wantDemo: true},
		{name: "report", report: true},
		{name: "confirmation", confirm: true},
		{name: "correction", correction: true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			servers := map[string]codexlab.MCPServer{}
			cfg := integration.HarnessConfig{
				Mode: "chat", ChatExecution: true,
				AssistantToolSet: "demo", AssistantMCPToken: "demo-grant", ReportOnly: tc.report, ConfirmationOnly: tc.confirm,
			}
			turn := repository.Turn{Input: repository.Input{ID: "turn-input", CorrectionOnly: tc.correction}}
			configureNativeAssistantServers(servers, cfg, turn, "http://backend:8080")
			if _, hasManagement := servers["employee_management"]; hasManagement {
				t.Fatal("retired employee_management MCP must not be mounted")
			}
			demo, hasDemo := servers["assistant_demo"]
			if hasDemo != tc.wantDemo {
				t.Fatalf("unexpected assistant demo MCP tools: demo=%t %v", hasDemo, demo.Tools)
			}
			if hasDemo && (demo.URL != "http://backend:8080/mcp/assistant/demo" ||
				demo.Headers["Authorization"] != "Bearer demo-grant" || demo.Headers["X-Kiko-Assistant-Input"] != "turn-input") {
				t.Fatal("demo route lost its input grant")
			}
		})
	}
}
