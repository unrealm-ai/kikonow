package runtime

import (
	"crypto/hmac"
	"crypto/sha256"
	"encoding/base64"
	"fmt"
	"strings"
	"testing"

	"github.com/unrealm-ai/kikonow/agent-engine/internal/integration"
	"github.com/unrealm-ai/kikonow/agent-engine/internal/repository"
)

func deviceProjectionFixture(t *testing.T) (*integration.Backend, repository.Work, repository.Turn, integration.HarnessConfig) {
	t.Helper()
	work := repository.Work{
		Assignment:  repository.Assignment{SessionID: NewID(), AssignmentID: NewID(), Generation: 2},
		WorkspaceID: NewID(), ConversationID: NewID(), AgentID: NewID(), EngineID: NewID(), Mode: "chat",
	}
	turn := repository.Turn{ID: NewID(), Input: repository.Input{ID: NewID(), PrincipalType: "web"}}
	b := &integration.Backend{URL: "http://127.0.0.1:1234", Token: strings.Repeat("x", 40), EngineID: work.EngineID}
	grant := NewID()
	// Use Manager's wire format, independently of the runtime verifier.
	body := fmt.Sprintf(`{"input_id":%q,"session_id":%q,"engine_id":%q,"assignment_id":%q,"generation":"%d"}`,
		turn.Input.ID, work.SessionID, work.EngineID, work.AssignmentID, work.Generation)
	mac := hmac.New(sha256.New, []byte(b.Token+"/device/"+grant+"/"+turn.ID))
	if _, err := mac.Write([]byte("task-delegation:" + body)); err != nil {
		t.Fatal(err)
	}
	token := "Bearer " + turn.ID + "." + base64.RawURLEncoding.EncodeToString([]byte(body)) + "." + base64.RawURLEncoding.EncodeToString(mac.Sum(nil))
	channel := false
	cfg := integration.HarnessConfig{
		SessionID: work.SessionID, WorkspaceID: work.WorkspaceID, ConversationID: work.ConversationID,
		AgentID: work.AgentID, Mode: work.Mode, ChatExecution: true, FixedChatCatalog: true, ChatCatalogChannel: &channel,
		Resources: integration.Resources{Plugins: []integration.Plugin{{
			PluginID: "device", AccountID: grant, Endpoint: "/mcp/plugin-connections/device-bridge/" + grant,
			Headers: map[string]string{"Authorization": token},
			Tools:   []integration.PluginTool{{Name: "device_status"}, {Name: "device_read_text"}},
		}}},
	}
	return b, work, turn, cfg
}

func TestCodexDeviceNeverUsesOrdinaryPluginRoutes(t *testing.T) {
	b, _, _, cfg := deviceProjectionFixture(t)
	if len(codexPluginRoutes(b.URL, cfg.Resources.Plugins)) != 0 {
		t.Fatal("device relay treated as an ordinary account relay")
	}
}
