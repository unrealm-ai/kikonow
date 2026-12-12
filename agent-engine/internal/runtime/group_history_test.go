package runtime

import (
	"testing"

	"github.com/unrealm-ai/kikoteam/agent-engine/internal/integration"
	"github.com/unrealm-ai/kikoteam/agent-engine/internal/repository"
)

func TestGroupHistoryMCPRequiresAuthorizedConversation(t *testing.T) {
	t.Setenv("KIKO_RUNTIME_TEMP_ROOT", t.TempDir())
	w := repository.Work{WorkspaceID: NewID(), AgentID: NewID(), ConversationID: NewID(), TaskID: NewID(), Mode: "task", Assignment: repository.Assignment{SessionID: NewID()}}
	cfg := integration.HarnessConfig{WorkspaceID: w.WorkspaceID, AgentID: w.AgentID, ConversationID: w.ConversationID, TaskID: w.TaskID, SessionID: w.SessionID, Mode: "task", GroupHistoryToken: "purpose-token"}
	worker := Worker{Root: t.TempDir(), Backend: &integration.Backend{URL: "http://localhost:8080"}}
	out, _, e := worker.prepareConfiguration(t.Context(), w, repository.Turn{}, cfg, integration.Endpoint{})
	if e != nil {
		t.Fatal(e)
	}
	if _, ok := out.MCP["group_history"]; !ok {
		t.Fatal("task missing authorized history MCP")
	}
	w.Mode = "chat"
	cfg.Mode = "chat"
	cfg.ChatExecution = true
	out, _, e = worker.prepareConfiguration(t.Context(), w, repository.Turn{}, cfg, integration.Endpoint{})
	if e != nil {
		t.Fatal(e)
	}
	if _, ok := out.ChatMCP["group_history"]; !ok {
		t.Fatal("chat missing authorized history MCP")
	}
	cfg.ChatExecution = false
	out, _, e = worker.prepareConfiguration(t.Context(), w, repository.Turn{}, cfg, integration.Endpoint{})
	if e != nil {
		t.Fatal(e)
	}
	if _, ok := out.ChatMCP["group_history"]; ok {
		t.Fatal("restricted chat got group authority")
	}
	w.Mode = "task"
	cfg.Mode = "task"
	w.TaskSpaceID = NewID()
	cfg.TaskSpaceID = w.TaskSpaceID
	w.ConversationID = ""
	cfg.ConversationID = ""
	out, _, e = worker.prepareConfiguration(t.Context(), w, repository.Turn{}, cfg, integration.Endpoint{})
	if e != nil {
		t.Fatal(e)
	}
	if _, ok := out.MCP["group_history"]; ok {
		t.Fatal("TaskSpace got group authority")
	}
}
