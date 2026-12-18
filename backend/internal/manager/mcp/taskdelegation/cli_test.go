package taskdelegation

import (
	"bytes"
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"slices"
	"strings"
	"testing"

	manager "github.com/unrealm-ai/kikoteam/backend/internal/manager/service"
)

func TestKikoCLICatalogStripsMigratedTools(t *testing.T) {
	secret := strings.Repeat("k", 32)
	h, err := Handler(&manager.Delegation{Secret: secret}, nil)
	if err != nil {
		t.Fatal(err)
	}
	id := manager.DelegationIdentity{
		SessionID:    "11111111-1111-4111-8111-111111111111",
		EngineID:     "22222222-2222-4222-8222-222222222222",
		AssignmentID: "33333333-3333-4333-8333-333333333333",
		Generation:   1,
	}
	inputID := "44444444-4444-4444-8444-444444444444"

	listTools := func(grant manager.ChatToolCatalogGrant) []string {
		token, err := manager.SignChatToolCatalog(secret, grant)
		if err != nil {
			t.Fatal(err)
		}
		req := httptest.NewRequest(http.MethodPost, "/mcp/task-delegation?profile=conversation", bytes.NewBufferString(`{"jsonrpc":"2.0","id":1,"method":"tools/list","params":{}}`))
		req.Header.Set("Content-Type", "application/json")
		req.Header.Set("Accept", "application/json, text/event-stream")
		req.Header.Set("X-Kiko-Chat-Catalog", token)
		req.Header.Set("X-Kiko-Catalog-Input", inputID)
		rec := httptest.NewRecorder()
		h.ServeHTTP(rec, req)
		if rec.Code != http.StatusOK {
			t.Fatalf("tools/list HTTP %d: %s", rec.Code, rec.Body.String())
		}
		var resp struct {
			Result struct {
				Tools []struct {
					Name string `json:"name"`
				} `json:"tools"`
			} `json:"result"`
		}
		if err := json.Unmarshal(rec.Body.Bytes(), &resp); err != nil {
			t.Fatal(err)
		}
		names := make([]string, 0, len(resp.Result.Tools))
		for _, tool := range resp.Result.Tools {
			names = append(names, tool.Name)
		}
		slices.Sort(names)
		return names
	}

	// Private Web chat only exposes reply_with_files + task_card_start_sub_session
	webPrivate := listTools(manager.ChatToolCatalogGrant{
		Identity: id, InputID: inputID, Family: manager.ChatToolCatalogDelegation,
		Fixed: true, TaskCards: true, CanStartSubSession: true,
	})
	wantWebPrivate := []string{"reply_with_files", "task_card_start_sub_session"}
	if !slices.Equal(webPrivate, wantWebPrivate) {
		t.Fatalf("web private delegation tools: got %v, want %v", webPrivate, wantWebPrivate)
	}

	// Channel group with task detail enabled exposes only core delegation tools
	channelGroup := listTools(manager.ChatToolCatalogGrant{
		Identity: id, InputID: inputID, Family: manager.ChatToolCatalogDelegation,
		Channel: true, Group: true, Fixed: true, TaskCards: true, Detail: true,
	})
	wantChannelGroup := []string{"reply_with_files", "send_task_detail_link", "task_card_start_sub_session"}
	if !slices.Equal(channelGroup, wantChannelGroup) {
		t.Fatalf("channel group delegation tools: got %v, want %v", channelGroup, wantChannelGroup)
	}

	// Web group has no remaining delegation MCP tools
	webGroup := listTools(manager.ChatToolCatalogGrant{
		Identity: id, InputID: inputID, Family: manager.ChatToolCatalogDelegation,
		Group: true, Fixed: true,
	})
	if len(webGroup) != 0 {
		t.Fatalf("web group should expose zero delegation MCP tools, got %v", webGroup)
	}
}

type failingDelegationStore struct {
	manager.DelegationStore
	scope manager.DelegationScope
}

func (s failingDelegationStore) ConversationDelegationSource(_ context.Context, _ manager.DelegationIdentity) (manager.DelegationScope, error) {
	return s.scope, nil
}

func (s failingDelegationStore) DelegationSource(_ context.Context, _ manager.DelegationIdentity) (manager.DelegationScope, error) {
	return manager.DelegationScope{}, manager.Fail("dependency_unavailable", http.StatusServiceUnavailable, "数据库暂不可用")
}

func TestInvokeCLIRecoveryPointsToKikoCommands(t *testing.T) {
	id := manager.DelegationIdentity{SessionID: "22222222-2222-4222-8222-222222222222"}
	store := failingDelegationStore{
		scope: manager.DelegationScope{
			Identity:       id,
			WorkspaceID:    "11111111-1111-4111-8111-111111111111",
			InputID:        "33333333-3333-4333-8333-333333333333",
			ConversationID: "44444444-4444-4444-8444-444444444444",
		},
	}
	// Manager is nil so CallAuthorizedModel fails with dependency_unavailable -> unknown outcome.
	d := &manager.Delegation{Store: store}

	for _, tc := range []struct {
		op, rawArgs, wantTool string
	}{
		{"create_todo", `{"instruction":"明天跟进"}`, "kiko todo list"},
		{"create_scheduled_task", `{"instruction":"每日汇报","schedule":{"frequency":"daily","times":["09:00"]}}`, "kiko schedule list"},
		{"update_scheduled_task", `{"schedule_id":"55555555-5555-4555-8555-555555555555","enabled":false}`, "kiko schedule list"},
	} {
		out, status := InvokeCLI(t.Context(), d, id, tc.op, false, true, []byte(tc.rawArgs))
		if status != http.StatusServiceUnavailable {
			t.Fatalf("%s: expected 503, got %d (%#v)", tc.op, status, out)
		}
		raw, err := json.Marshal(out)
		if err != nil {
			t.Fatal(err)
		}
		body := string(raw)
		if !strings.Contains(body, `"tool":"`+tc.wantTool+`"`) || !strings.Contains(body, `"outcome":"unknown"`) {
			t.Fatalf("%s: expected CLI recovery pointing to %q with unknown outcome, got %s", tc.op, tc.wantTool, body)
		}
		if strings.Contains(body, "task_card_todo_list") || strings.Contains(body, "task_card_schedule_list") {
			t.Fatalf("%s: retired MCP name leaked in CLI recovery: %s", tc.op, body)
		}
	}
}
