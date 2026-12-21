package runtime

import (
	"testing"

	"github.com/unrealm-ai/kikoteam/agent-engine/internal/integration"
	"github.com/unrealm-ai/kikoteam/agent-engine/internal/repository"
)

func TestPiReasoningEffortChangesStartupSignatureAndForwardsCatalogHints(t *testing.T) {
	w := &Worker{Root: t.TempDir(), Pi: "pi", Launcher: "/app/scripts/pi.sh"}
	work := repository.Work{
		Assignment:     repository.Assignment{SessionID: "00000000-0000-0000-0000-000000000010"},
		WorkspaceID:    "00000000-0000-0000-0000-000000000020",
		AgentID:        "00000000-0000-0000-0000-000000000030",
		ConversationID: "00000000-0000-0000-0000-000000000040",
		Mode:           "chat",
	}
	cfg := integration.HarnessConfig{
		SessionID:           work.SessionID,
		WorkspaceID:         work.WorkspaceID,
		AgentID:             work.AgentID,
		ConversationID:      work.ConversationID,
		Mode:                "chat",
		APIKey:              "kiko_agent_test",
		ModelCatalogBaseURL: "https://api.anthropic.com",
		ModelCatalogID:      "claude-opus-4-6",
	}
	cfg.Configuration.Harness = "pi"
	cfg.Configuration.Protocol = "anthropic_messages"
	cfg.Configuration.BaseURL = "http://127.0.0.1:8080/model-proxy"
	cfg.Configuration.ModelID = "550e8400-e29b-41d4-a716-446655440000"
	turn := repository.Turn{Input: repository.Input{ID: "input-1"}}

	defaultPrepared, sigDefault, err := w.prepareConfiguration(t.Context(), work, turn, cfg, integration.Endpoint{})
	if err != nil {
		t.Fatal(err)
	}
	piCfg := defaultPrepared.piConfig()
	if piCfg.ReasoningEffort != "" || piCfg.Model.CatalogBaseURL != "https://api.anthropic.com" || piCfg.Model.CatalogModelID != "claude-opus-4-6" {
		t.Fatalf("unexpected default piConfig: %+v", piCfg)
	}

	cfg.ReasoningEffort = "high"
	highPrepared, sigHigh, err := w.prepareConfiguration(t.Context(), work, turn, cfg, integration.Endpoint{})
	if err != nil {
		t.Fatal(err)
	}
	if highPrepared.piConfig().ReasoningEffort != "high" {
		t.Fatalf("expected ReasoningEffort=high, got %q", highPrepared.piConfig().ReasoningEffort)
	}
	if sigDefault == sigHigh {
		t.Fatal("changing Pi ReasoningEffort must change startup signature so Pi restarts on next turn")
	}

	cfg.ReasoningEffort = "off"
	_, sigOff, err := w.prepareConfiguration(t.Context(), work, turn, cfg, integration.Endpoint{})
	if err != nil {
		t.Fatal(err)
	}
	if sigHigh == sigOff || sigDefault == sigOff {
		t.Fatal("distinct Pi ReasoningEffort values must produce distinct startup signatures")
	}
}
