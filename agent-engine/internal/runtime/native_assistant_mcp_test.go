package runtime

import (
	"slices"
	"testing"

	"github.com/unrealm-ai/kikoteam/agent-engine/internal/codexlab"
	"github.com/unrealm-ai/kikoteam/agent-engine/internal/integration"
	"github.com/unrealm-ai/kikoteam/agent-engine/internal/repository"
)

func TestNativeAssistantToolsFollowManagerGrant(t *testing.T) {
	for _, tc := range []struct {
		name, profile                      string
		report, confirm, correction        bool
		wantManagement, wantFull, wantDemo bool
	}{
		{name: "ordinary", profile: "ordinary.grant", wantManagement: true, wantDemo: true},
		{name: "assistant", profile: "full.grant", wantManagement: true, wantFull: true, wantDemo: true},
		{name: "unsigned profile", profile: "unknown.grant", wantDemo: true},
		{name: "report", profile: "full.grant", report: true},
		{name: "confirmation", profile: "full.grant", confirm: true},
		{name: "correction", profile: "full.grant", correction: true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			servers := map[string]codexlab.MCPServer{}
			cfg := integration.HarnessConfig{
				Mode: "chat", ChatExecution: true, EmployeeManagementToken: tc.profile,
				AssistantToolSet: "demo", AssistantMCPToken: "demo-grant", ReportOnly: tc.report, ConfirmationOnly: tc.confirm,
			}
			turn := repository.Turn{Input: repository.Input{ID: "turn-input", CorrectionOnly: tc.correction}}
			configureNativeAssistantServers(servers, cfg, turn, "http://backend:8080")
			management, hasManagement := servers["employee_management"]
			demo, hasDemo := servers["assistant_demo"]
			if hasManagement != tc.wantManagement || hasDemo != tc.wantDemo ||
				slices.Contains(management.Tools, "create_employee") != tc.wantFull ||
				slices.Contains(management.Tools, "list_employees") != tc.wantFull {
				t.Fatalf("unexpected assistant MCP tools: management=%t %v, demo=%t %v", hasManagement, management.Tools, hasDemo, demo.Tools)
			}
			if hasManagement && (management.URL != "http://backend:8080/mcp/assistant/platform" ||
				management.Headers["Authorization"] != "Bearer "+tc.profile || management.Headers["X-Kiko-Assistant-Input"] != "turn-input") {
				t.Fatal("management route lost its input grant")
			}
		})
	}
}
