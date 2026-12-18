package runtime

import (
	"github.com/unrealm-ai/kikoteam/agent-engine/internal/codexlab"
	"github.com/unrealm-ai/kikoteam/agent-engine/internal/integration"
	"github.com/unrealm-ai/kikoteam/agent-engine/internal/repository"
)

// Shared by the native HTTP adapters. The Manager-signed current Input selects
// the catalogue profile and remains authoritative on each tool invocation.
func configureNativeAssistantServers(servers map[string]codexlab.MCPServer, cfg integration.HarnessConfig, turn repository.Turn, backend string) {
	if !cfg.EmployeeResourcesAllowed() || cfg.ReportOnly || cfg.ConfirmationOnly || turn.Input.CorrectionOnly ||
		cfg.WorkRole == "assignee" || cfg.WorkRole == "review" || turn.Input.ID == "" {
		return
	}
	if cfg.AssistantToolSet == "demo" && cfg.AssistantMCPToken != "" {
		tools := []string{"get_order", "get_logistics", "get_support_history", "get_meeting_notes", "get_release_plan",
			"list_project_chat", "get_incident_logs", "get_incident_metrics", "get_release_changes", "get_oncall_runbook", "rollback_release"}
		servers["assistant_demo"] = nativeAssistantServer(backend, "demo", cfg.AssistantMCPToken, turn.Input.ID, tools)
	}
}

func nativeAssistantServer(backend, family, token, input string, tools []string) codexlab.MCPServer {
	return codexlab.MCPServer{
		URL:     backend + "/mcp/assistant/" + family,
		Headers: map[string]string{"Authorization": "Bearer " + token, "X-Kiko-Assistant-Input": input},
		Tools:   tools, RequiredTools: tools,
	}
}
