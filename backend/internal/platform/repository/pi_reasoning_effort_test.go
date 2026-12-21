package repository

import (
	"errors"
	"testing"

	managerrepo "github.com/unrealm-ai/kikoteam/backend/internal/manager/repository"
	manager "github.com/unrealm-ai/kikoteam/backend/internal/manager/service"
	"github.com/unrealm-ai/kikoteam/backend/internal/platform/service"
)

func TestPostgresHarnessReasoningEffortLifecycleAndPerTurnResolution(t *testing.T) {
	ctx := t.Context()
	db, models, w, actor := modelFixture(t)
	agents := service.AgentService{Store: NewAgentStore(db)}

	chatModel := saveTestModel(t, models, w, actor)

	responsesCfg := configForTest()
	responsesCfg.Protocol, responsesCfg.Name, responsesCfg.ModelID = "openai_responses", "API Responses", "gpt-5.4"
	respReceipt, err := models.Test(ctx, w, actor, service.ModelTestRequest{ModelConfig: responsesCfg})
	if err != nil {
		t.Fatal(err)
	}
	responsesModel, err := models.Save(ctx, w, actor, "", service.ModelSaveRequest{ModelConfig: responsesCfg, TestReceipt: respReceipt.Receipt})
	if err != nil {
		t.Fatal(err)
	}

	anthropicCfg := configForTest()
	anthropicCfg.Protocol, anthropicCfg.Name, anthropicCfg.ModelID = "anthropic_messages", "Claude", "claude-opus-4-6"
	anthReceipt, err := models.Test(ctx, w, actor, service.ModelTestRequest{ModelConfig: anthropicCfg})
	if err != nil {
		t.Fatal(err)
	}
	anthropicModel, err := models.Save(ctx, w, actor, "", service.ModelSaveRequest{ModelConfig: anthropicCfg, TestReceipt: anthReceipt.Receipt})
	if err != nil {
		t.Fatal(err)
	}

	// 1. Pi employee: 7 levels + sibling isolation + model switch preservation + invalid rejection.
	piEmp, err := agents.Create(ctx, w, actor, service.AgentCreate{Name: "Pi Worker", ModelProfileID: chatModel.ID})
	if err != nil || piEmp.Harness != "pi" || piEmp.ReasoningEffort != "" {
		t.Fatalf("create Pi employee: %+v, %v", piEmp, err)
	}
	sibling, err := agents.Create(ctx, w, actor, service.AgentCreate{Name: "Pi Sibling", ModelProfileID: chatModel.ID})
	if err != nil {
		t.Fatal(err)
	}

	initialConfigVersion := piEmp.ConfigVersion
	for _, level := range service.PiReasoningEfforts() {
		effort := level
		piEmp, err = agents.Update(ctx, w, actor, piEmp.ID, service.AgentPatch{Version: piEmp.Version, ReasoningEffort: &effort})
		if err != nil || piEmp.ReasoningEffort != level || piEmp.ConfigVersion != initialConfigVersion {
			t.Fatalf("set Pi effort %q: %+v, %v", level, piEmp, err)
		}
	}
	sibling, err = agents.Get(ctx, w, actor, sibling.ID)
	if err != nil || sibling.ReasoningEffort != "" {
		t.Fatalf("Pi effort leaked to sibling: %+v, %v", sibling, err)
	}
	invalidUltra := "ultra"
	if _, err = agents.Update(ctx, w, actor, piEmp.ID, service.AgentPatch{Version: piEmp.Version, ReasoningEffort: &invalidUltra}); err == nil {
		t.Fatal("invalid Pi effort accepted")
	}
	var serviceErr *service.Error
	if !errors.As(err, &serviceErr) || serviceErr.Code != "reasoning_effort_unavailable" {
		t.Fatalf("unexpected error for invalid Pi effort: %v", err)
	}

	high := "high"
	piEmp, err = agents.Update(ctx, w, actor, piEmp.ID, service.AgentPatch{Version: piEmp.Version, ReasoningEffort: &high})
	if err != nil || piEmp.ReasoningEffort != "high" {
		t.Fatalf("set high before switch: %+v, %v", piEmp, err)
	}
	piEmp, err = agents.Update(ctx, w, actor, piEmp.ID, service.AgentPatch{Version: piEmp.Version, ModelProfileID: &responsesModel.ID})
	if err != nil || piEmp.ReasoningEffort != "high" || piEmp.ModelProfileID != responsesModel.ID {
		t.Fatalf("Pi effort not preserved on model switch: %+v, %v", piEmp, err)
	}

	// 2. API Codex (workspace + official platform model): accepts low/medium/high/xhigh, rejects off/minimal/max/ultra.
	apiCodex, err := agents.Create(ctx, w, actor, service.AgentCreate{Name: "API Codex", ModelProfileID: responsesModel.ID, Harness: "codex"})
	if err != nil {
		t.Fatal(err)
	}
	for _, level := range service.APICodexReasoningEfforts() {
		effort := level
		apiCodex, err = agents.Update(ctx, w, actor, apiCodex.ID, service.AgentPatch{Version: apiCodex.Version, ReasoningEffort: &effort})
		if err != nil || apiCodex.ReasoningEffort != level {
			t.Fatalf("set API Codex effort %q: %+v, %v", level, apiCodex, err)
		}
	}
	for _, bad := range []string{"off", "minimal", "max", "ultra"} {
		effort := bad
		if _, err = agents.Update(ctx, w, actor, apiCodex.ID, service.AgentPatch{Version: apiCodex.Version, ReasoningEffort: &effort}); err == nil {
			t.Fatalf("API Codex accepted unsupported effort %q", bad)
		}
	}

	// 3. Claude Code: accepts low/medium/high/xhigh/max, rejects off/minimal/ultra.
	ccEmp, err := agents.Create(ctx, w, actor, service.AgentCreate{Name: "Claude Code", ModelProfileID: anthropicModel.ID, Harness: "claude_code"})
	if err != nil {
		t.Fatal(err)
	}
	for _, level := range service.ClaudeCodeReasoningEfforts() {
		effort := level
		ccEmp, err = agents.Update(ctx, w, actor, ccEmp.ID, service.AgentPatch{Version: ccEmp.Version, ReasoningEffort: &effort})
		if err != nil || ccEmp.ReasoningEffort != level {
			t.Fatalf("set Claude Code effort %q: %+v, %v", level, ccEmp, err)
		}
	}
	for _, bad := range []string{"off", "minimal", "ultra"} {
		effort := bad
		if _, err = agents.Update(ctx, w, actor, ccEmp.ID, service.AgentPatch{Version: ccEmp.Version, ReasoningEffort: &effort}); err == nil {
			t.Fatalf("Claude Code accepted unsupported effort %q", bad)
		}
	}

	// Database CHECK constraint enforces harness-specific allowed values directly.
	if _, err = db.ExecContext(ctx, `UPDATE platform_agents SET reasoning_effort='ultra' WHERE id=$1`, piEmp.ID); err == nil {
		t.Fatal("DB constraint allowed invalid Pi effort")
	}
	if _, err = db.ExecContext(ctx, `UPDATE platform_agents SET reasoning_effort='off' WHERE id=$1`, ccEmp.ID); err == nil {
		t.Fatal("DB constraint allowed off on Claude Code")
	}

	// Official platform models for Pi and API Codex + workspace Claude Code:
	// verify Manager HarnessConfig resolves live ReasoningEffort per turn.
	reviewExec(t, db, `INSERT INTO platform_credit_wallets(account_id) VALUES($1) ON CONFLICT DO NOTHING`, actor)
	officialAnthropicID := service.NewID()
	reviewExec(t, db, `INSERT INTO platform_proxy_models(id,name,protocol,base_url,upstream_model_id,input_price_units,output_price_units,enabled,is_default,validated,version,updated_by)
 VALUES($1,'Official Claude','anthropic_messages','https://api.anthropic.com','claude-opus-4-6',10,20,true,false,true,1,$2)`, officialAnthropicID, actor)
	officialResponsesID := service.NewID()
	reviewExec(t, db, `INSERT INTO platform_proxy_models(id,name,protocol,base_url,upstream_model_id,input_price_units,output_price_units,enabled,is_default,validated,version,updated_by)
 VALUES($1,'Official GPT','openai_responses','https://api.openai.com/v1','gpt-5.4',10,20,true,false,true,1,$2)`, officialResponsesID, actor)

	officialPi, err := agents.Create(ctx, w, actor, service.AgentCreate{Name: "Official Pi", PlatformModelID: officialAnthropicID})
	if err != nil {
		t.Fatal(err)
	}
	officialAPICodex, err := agents.Create(ctx, w, actor, service.AgentCreate{Name: "Official API Codex", PlatformModelID: officialResponsesID, Harness: "codex"})
	if err != nil {
		t.Fatal(err)
	}
	for i, agentID := range []string{officialPi.ID, officialAPICodex.ID} {
		reviewExec(t, db, `INSERT INTO platform_agent_model_keys(agent_id,workspace_id,payer_account_id,key_hash,key_ciphertext)
 VALUES($1,$2,$3,decode($4,'hex'),'\x00'::bytea)`, agentID, w, actor, []string{"01", "02"}[i])
	}
	if _, err = db.ExecContext(ctx, `UPDATE platform_agents SET reasoning_effort='max' WHERE id=$1`, officialAPICodex.ID); err == nil {
		t.Fatal("DB constraint allowed max on official platform API Codex")
	}

	store := &managerrepo.Store{DB: db}
	m := &manager.Service{Store: store}
	engine := manager.NewID()
	if err := store.RegisterEngine(ctx, manager.Engine{ID: engine, HostID: "harness-reasoning-test", Endpoint: "http://127.0.0.1:1", Capacity: 8}); err != nil {
		t.Fatal(err)
	}

	verifyTurnEffort := func(emp service.Agent, efforts []string, wantCatalogBase, wantCatalogID string) {
		t.Helper()
		conversation, err := m.CreateConversation(ctx, w, actor, manager.CreateConversation{AgentID: emp.ID})
		if err != nil {
			t.Fatal(err)
		}
		session, _, err := m.CreateSession(ctx, w, actor, "", manager.CreateSession{ConversationID: conversation.ID, Mode: "chat"})
		if err != nil {
			t.Fatal(err)
		}
		for _, effort := range efforts {
			val := effort
			emp, err = agents.Update(ctx, w, actor, emp.ID, service.AgentPatch{Version: emp.Version, ReasoningEffort: &val})
			if err != nil || emp.ReasoningEffort != effort {
				t.Fatalf("update %s effort %q: %+v, %v", emp.Harness, effort, emp, err)
			}
			input, _, err := m.SubmitInput(ctx, w, actor, session.ID, manager.NewID(), emp.Harness+" turn "+effort)
			if err != nil {
				t.Fatal(err)
			}
			if err = store.Dispatch(ctx); err != nil {
				t.Fatal(err)
			}
			var assignment string
			var generation int64
			if err = db.QueryRowContext(ctx, `SELECT assignment_id,generation FROM manager_sessions WHERE id=$1`, session.ID).Scan(&assignment, &generation); err != nil {
				t.Fatal(err)
			}
			turn := reviewStartTurn(t, db, w, session.ID, input.ID, assignment, generation)
			run, _, err := store.HarnessConfig(ctx, engine, session.ID, assignment, generation, input.ID)
			if err != nil {
				t.Fatalf("HarnessConfig %s effort=%q: %v", emp.Harness, effort, err)
			}
			if run.ReasoningEffort != effort {
				t.Fatalf("HarnessConfig %s ReasoningEffort = %q, want %q", emp.Harness, run.ReasoningEffort, effort)
			}
			if run.ModelCatalogBaseURL != wantCatalogBase || run.ModelCatalogID != wantCatalogID {
				t.Fatalf("HarnessConfig %s catalog hints = (%q, %q), want (%q, %q)", emp.Harness, run.ModelCatalogBaseURL, run.ModelCatalogID, wantCatalogBase, wantCatalogID)
			}
			reviewFinishTurn(t, db, session.ID, input.ID, turn)
		}
	}

	verifyTurnEffort(officialPi, []string{"", "high", "off", "max", ""}, "https://api.anthropic.com", "claude-opus-4-6")
	verifyTurnEffort(ccEmp, []string{"", "medium", "max", ""}, "", "")
	verifyTurnEffort(officialAPICodex, []string{"", "high", "xhigh", ""}, "", "")
}
