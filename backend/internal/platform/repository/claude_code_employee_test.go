package repository

import (
	"errors"
	"testing"

	"github.com/jackc/pgx/v5/pgconn"

	managerrepo "github.com/unrealm-ai/kikoteam/backend/internal/manager/repository"
	manager "github.com/unrealm-ai/kikoteam/backend/internal/manager/service"
	"github.com/unrealm-ai/kikoteam/backend/internal/platform/service"
)

func TestClaudeCodeEmployeeWorkspaceModelAndProtocolProtection(t *testing.T) {
	db, models, workspace, actor := modelFixture(t)
	ctx := t.Context()
	employees := &service.AgentService{Store: NewAgentStore(db)}
	c := configForTest()
	c.Protocol = "anthropic_messages"
	proof, err := models.Test(ctx, workspace, actor, service.ModelTestRequest{ModelConfig: c})
	if err != nil {
		t.Fatal(err)
	}
	m, err := models.Save(ctx, workspace, actor, "", service.ModelSaveRequest{ModelConfig: c, TestReceipt: proof.Receipt})
	if err != nil {
		t.Fatal(err)
	}
	cc, err := employees.Create(ctx, workspace, actor, service.AgentCreate{Name: "CC", ModelProfileID: m.ID, Harness: "claude_code"})
	if err != nil || cc.Harness != "claude_code" || !cc.ModelAvailable {
		t.Fatalf("CC workspace employee not ready: %v %v", cc.Harness, err)
	}
	pi, err := employees.Create(ctx, workspace, actor, service.AgentCreate{Name: "Pi", ModelProfileID: m.ID})
	if err != nil || pi.Harness != "pi" {
		t.Fatalf("same Messages model must default to Pi: %v %v", pi.Harness, err)
	}
	chatService := &manager.Service{Store: &managerrepo.Store{DB: db}}
	for _, pair := range []struct{ employee, expected string }{{cc.ID, "queue"}, {pi.ID, "steer"}} {
		conversation, err := chatService.ResolveWebConversation(ctx, workspace, actor, pair.employee)
		if err != nil {
			t.Fatal(err)
		}
		session, _, err := chatService.CreateSession(ctx, workspace, actor, "initial-"+pair.employee, manager.CreateSession{
			ConversationID: conversation.ID, Mode: "chat", DeliveryMode: "steer",
			Input: &struct {
				Text string `json:"text"`
			}{Text: "initial"},
		})
		if err != nil {
			t.Fatal(err)
		}
		input, _, err := chatService.SubmitInputMode(ctx, workspace, actor, session.ID, "subsequent-"+pair.employee, "follow-up", "steer")
		if err != nil || input.DeliveryMode != pair.expected || input.Status != "queued" {
			t.Fatalf("delivery mode = %q, status = %q, err = %v; want mode %q", input.DeliveryMode, input.Status, err, pair.expected)
		}
		var initialMode string
		if err = db.QueryRowContext(ctx, `SELECT i.delivery_mode FROM manager_inputs i JOIN manager_sessions s ON s.initial_input_id=i.id WHERE s.id=$1`, session.ID).Scan(&initialMode); err != nil || initialMode != pair.expected {
			t.Fatalf("initial mode = %q, err = %v; want mode %q", initialMode, err, pair.expected)
		}
	}
	chat := saveTestModel(t, models, workspace, actor)
	assertMismatch := func(err error) {
		t.Helper()
		var failure *service.Error
		if !errors.As(err, &failure) || failure.Code != "agent_harness_model_mismatch" {
			t.Fatalf("expected agent_harness_model_mismatch, got %v", err)
		}
	}
	_, err = employees.Create(ctx, workspace, actor, service.AgentCreate{Name: "Mismatched", ModelProfileID: chat.ID, Harness: "claude_code"})
	assertMismatch(err)
	_, err = employees.Create(ctx, workspace, actor, service.AgentCreate{Name: "Platform proxy", PlatformModelID: service.NewID(), Harness: "claude_code"})
	assertMismatch(err)
	keyless := c
	keyless.Name, keyless.APIKey = "Keyless Messages", nil
	proof, err = models.Test(ctx, workspace, actor, service.ModelTestRequest{ModelConfig: keyless})
	if err != nil {
		t.Fatal(err)
	}
	keylessProfile, err := models.Save(ctx, workspace, actor, "", service.ModelSaveRequest{ModelConfig: keyless, TestReceipt: proof.Receipt})
	if err != nil {
		t.Fatal(err)
	}
	_, err = employees.Create(ctx, workspace, actor, service.AgentCreate{Name: "Keyless CC", ModelProfileID: keylessProfile.ID, Harness: "claude_code"})
	assertMismatch(err)

	c.Protocol = "chat_completions"
	proof, err = models.Test(ctx, workspace, actor, service.ModelTestRequest{ModelConfig: c, ProfileID: m.ID, Version: m.Version})
	if err != nil {
		t.Fatal(err)
	}
	_, err = models.Save(ctx, workspace, actor, m.ID, service.ModelSaveRequest{ModelConfig: c, TestReceipt: proof.Receipt, Version: m.Version})
	assertMismatch(err)
	blank := ""
	c.Protocol, c.APIKey = "anthropic_messages", &blank
	proof, err = models.Test(ctx, workspace, actor, service.ModelTestRequest{ModelConfig: c, ProfileID: m.ID, Version: m.Version})
	if err != nil {
		t.Fatal(err)
	}
	_, err = models.Save(ctx, workspace, actor, m.ID, service.ModelSaveRequest{ModelConfig: c, TestReceipt: proof.Receipt, Version: m.Version})
	assertMismatch(err)
	var protocol string
	if err := db.QueryRowContext(ctx, "SELECT protocol FROM platform_model_profiles WHERE id=$1", m.ID).Scan(&protocol); err != nil || protocol != "anthropic_messages" {
		t.Fatalf("blocked edit changed protocol: %v %v", protocol, err)
	}
	_, err = db.ExecContext(ctx, "UPDATE platform_agents SET harness='pi' WHERE id=$1", cc.ID)
	var pg *pgconn.PgError
	if !errors.As(err, &pg) || pg.Code != "23514" {
		t.Fatalf("immutable employee harness update was not rejected: %v", err)
	}
}
