package runtime

import (
	"context"
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"slices"
	"strings"

	"github.com/unrealm-ai/kikonow/agent-engine/internal/builtin"
	"github.com/unrealm-ai/kikonow/agent-engine/internal/harness"
	"github.com/unrealm-ai/kikonow/agent-engine/internal/integration"
	"github.com/unrealm-ai/kikonow/agent-engine/internal/pi"
	"github.com/unrealm-ai/kikonow/agent-engine/internal/repository"
	"github.com/unrealm-ai/kikonow/contracts/prompts"
)

const humanMCPServer = "human_confirmation"
const workMCPServer = "work_items"
const attachmentMCPServer = "input_attachments"

func (w *Worker) nativeDirectory(current repository.Work) string {
	return filepath.Join(sessionDataDirectory(w.Root, current.WorkspaceID, current.SessionID), "pi")
}

func (w *Worker) prepareConfiguration(ctx context.Context, current repository.Work, turn repository.Turn, cfg integration.HarnessConfig, endpoint integration.Endpoint) (preparedSession, string, error) {

	if !configurationOwnerMatches(current, cfg) {
		return preparedSession{}, "", errors.New("execution configuration identity mismatch")
	}
	if cfg.WebhookFile != nil {
		if err := w.materializeWebhookFile(current, *cfg.WebhookFile); err != nil {
			return preparedSession{}, "", err
		}
	}

	// Pi records its cwd in the native history. Recreate the same private
	// directory on every assignment before opening that history.
	temp, err := sessionNodePath("temp", current.SessionID)
	if err != nil {
		return preparedSession{}, "", err
	}
	if err := ensurePrivateDir(temp); err != nil {
		return preparedSession{}, "", err
	}
	native := w.nativeDirectory(current)
	out := preparedSession{
		SessionConfig: harness.SessionConfig{Instruction: cfg.Configuration.Instruction, Model: cfg.Model(),
			Chat: current.Mode == "chat", MCP: map[string]any{}},
		Directory: native, RuntimeDirectory: temp,
		PiCommand: w.Pi, Launcher: w.Launcher, ReasoningEffort: cfg.ReasoningEffort,
	}
	if w.Sandboxes != nil {
		out.Lifetime = w.Sandboxes.Lifetime
	}
	if restrictedChatConfirmation(cfg) {
		return w.prepareRestrictedConfirmation(out, turn.Input.ID, cfg)
	}
	if err := applyIsolatedGroupLane(&out, current, cfg, turn, native, temp); err != nil {
		return out, "", err
	}
	if turn.Input.CorrectionOnly && !harnessOptions(cfg.Configuration.Harness).persistGroupNative {
		// A revision is a provenance/reminder, not a business-tool embargo.
		out.Instruction += prompts.Text("turn/task-plan-only")
	}
	w.configureTurnHumanAndChatTools(&out, current, turn, cfg)
	if cfg.EmployeeResourcesAllowed() {
		out.Skills = cfg.Resources.Skills
		w.configureConversationFiles(&out, current, cfg)
		if err := w.configureEmployeeResources(ctx, &out, current, cfg); err != nil {
			return out, "", err
		}
	} else if current.Mode == "chat" {
		if _, _, err := w.linkSkills(ctx, current, nil); err != nil {
			return out, "", err
		}
	}
	w.configureEmployeeContext(&out, turn.Input.ID, cfg)
	configureBuiltin(&out, cfg, endpoint)
	return configurationSignature(out, cfg.APIKey, cfg.Resources.Skills...)
}

func applyIsolatedGroupLane(out *preparedSession, current repository.Work, cfg integration.HarnessConfig, turn repository.Turn, native, temp string) error {
	lane := groupLane(current, cfg, turn.Input)
	if !lane.isolated || harnessOptions(cfg.Configuration.Harness).persistGroupNative {
		return nil
	}
	if lane.persistent {
		if err := os.MkdirAll(filepath.Dir(native), 0700); err != nil {
			return err
		}
		if err := ensurePrivateDir(native); err != nil {
			return err
		}
		var err error
		if out.Directory, err = lane.directory(native); err != nil {
			return err
		}
		out.RuntimeDirectory, err = lane.directory(temp)
		return err
	}
	isolated, err := groupTurnDirectory(temp, turn.ID)
	if err != nil {
		return err
	}
	out.Directory = filepath.Join(isolated, "history")
	out.RuntimeDirectory = filepath.Join(isolated, "runtime")
	return nil
}

func (w *Worker) configureTurnHumanAndChatTools(out *preparedSession, current repository.Work, turn repository.Turn, cfg integration.HarnessConfig) {
	if cfg.HumanToolsToken != "" && current.Mode == "task" && cfg.CardToken != "" {
		w.configureHumanTools(out, turn, cfg, cfg.HumanMCPToken != "")
	}
	if current.Mode == "task" {
		if cfg.CardToken != "" && cfg.HumanToolsToken != "" {
			out.HumanTools.CardConfirmationToken = cfg.HumanToolsToken
			out.HumanTools.CardConfirmationURL = w.Backend.URL + "/api/internal/v1/sessions/" + cfg.SessionID + "/human-tools"
		}
		if cfg.HumanMCPToken != "" {
			out.HumanTools.RecipientsMCPURL = w.Backend.URL + "/mcp/human-confirmations/task"
			out.HumanTools.RecipientsMCPToken = cfg.HumanMCPToken
		}
	}
	if cfg.EmployeeResourcesAllowed() {
		w.configureAssistantTurnMCP(out, turn.Input.ID, cfg)
	}
	if current.Mode == "chat" {
		w.configureChatTurnMCP(out, turn.Input.ID, cfg)
		if cfg.FixedChatCatalog {
			w.configureFixedChatWorkCatalogue(out, cfg)
			w.configureFixedChatPolicy(out, current.SessionID)
		}
		if cfg.CardToken != "" && cfg.HumanToolsToken != "" && !cfg.ConfirmationOnly {
			out.HumanTools.CardConfirmationToken = cfg.HumanToolsToken
			out.HumanTools.CardConfirmationURL = w.Backend.URL + "/api/internal/v1/sessions/" + cfg.SessionID + "/human-tools"
		}
	}
	out.HumanTools.PreserveAssistantCatalogue = cfg.PreserveAssistantCatalogue || turn.Input.HumanRequestID != nil || turn.Input.ConfirmationRequestID != nil
	if current.Mode == "task" && out.HumanTools.StableMCP {
		out.HumanTools.CataloguePath = filepath.Join(out.Directory, "mcp-schemas.json")
	}
}

func restrictedChatConfirmation(cfg integration.HarnessConfig) bool {
	return cfg.Mode == "chat" && cfg.ConfirmationOnly && cfg.FixedChatCatalog
}

func (w *Worker) prepareRestrictedConfirmation(out preparedSession, input string, cfg integration.HarnessConfig) (preparedSession, string, error) {
	// A designated confirmer without employee chat access must not load
	// the shared conversation journal, skills or business tool registry.
	restricted := filepath.Join(out.RuntimeDirectory, "confirmation", input)
	out.Directory, out.RuntimeDirectory = filepath.Join(restricted, "history"), filepath.Join(restricted, "runtime")
	out.HumanToolsExtension = w.humanToolsExtension()
	out.HumanTools = pi.HumanToolsConfig{Input: input, Mode: "chat", FixedChatCatalog: true, StableMCP: true, ConfirmationOnly: true}
	out.ChatPromptManaged = true
	out.Instruction = prompts.ChatConfirmationOnly()
	out.ChatMCP = map[string]harness.ChatMCPServer{}
	w.configureChatHumanMCP(&out, input, cfg)
	if _, ok := out.ChatMCP[humanMCPServer]; !ok || cfg.HumanMCPToken == "" {
		return preparedSession{}, "", errors.New("missing restricted confirmation authority")
	}
	return configurationSignature(out, cfg.APIKey)
}

func (w *Worker) configureEmployeeContext(out *preparedSession, inputID string, cfg integration.HarnessConfig) {
	if cfg.EmployeeResourcesAllowed() && !cfg.ConfirmationOnly {
		w.configureBusinessTools(out, inputID, cfg)
	}
}

func configureBuiltin(out *preparedSession, cfg integration.HarnessConfig, endpoint integration.Endpoint) {
	if cfg.SandboxReadOnly() {
		out.SandboxReadOnly = true
	}
	if cfg.BuiltinBashDisabled() {
		out.BuiltinNoBash = true
		cfg.CLIGrant, cfg.KikoCLIGrant, cfg.FeishuCLIGrant, cfg.FeishuCLIAppID, cfg.WecomCLIGrant = "", "", "", "", ""
		cfg.KikoCLIScopes = nil
	}
	builtinNames := chatBuiltinNames
	if cfg.SandboxReadOnly() {
		builtinNames = chatReadOnlyBuiltinNames
	} else if cfg.BuiltinBashDisabled() {
		builtinNames = chatRWNoBashBuiltinNames
	}
	if cfg.Mode == "chat" && cfg.FixedChatCatalog && cfg.EmployeeResourcesAllowed() && endpoint.URL == "" {
		var catalogue struct {
			Tools []harness.MCPDefinition `json:"tools"`
		}
		if json.Unmarshal(builtin.Catalog, &catalogue) == nil {
			filtered := filterBuiltinCatalogTools(catalogue.Tools, builtinNames)
			out.ChatMCP[runnerMCPServer] = harness.ChatMCPServer{Headers: map[string]string{}, Tools: filtered,
				SchemaOnly: true, RequiredTools: builtinNames}
		}
		return
	}
	if endpoint.URL == "" || !cfg.EmployeeResourcesAllowed() {
		return
	}
	headers := map[string]string{"Authorization": "Bearer " + endpoint.Token}
	if cfg.Mode == "chat" {
		required := []string{"read"}
		if endpoint.LocalCatalog {
			required = builtinNames
		}
		out.ChatMCP[runnerMCPServer] = harness.ChatMCPServer{URL: endpoint.URL, Headers: headers, RequiredTools: required}
	} else if endpoint.LocalCatalog && out.HumanTools.StableMCP {
		configureTaskBuiltinBridge(out, endpoint.URL, headers, builtinNames)
	} else {
		out.MCP[runnerMCPServer] = map[string]any{"url": endpoint.URL, "headers": headers, "exposure": "direct"}
	}
}

func filterBuiltinCatalogTools(all []harness.MCPDefinition, allowed []string) []harness.MCPDefinition {
	out := make([]harness.MCPDefinition, 0, len(allowed))
	for _, tool := range all {
		if slices.Contains(allowed, tool.Name) {
			out = append(out, tool)
		}
	}
	return out
}

// Task and chat use the same signed, per-turn Engine dispatch point, while
// preserving Pi's native tool names and stable registrations on task turns.
func configureTaskBuiltinBridge(out *preparedSession, url string, headers map[string]string, allowed []string) {
	var catalogue struct {
		Tools []harness.MCPDefinition `json:"tools"`
	}
	if err := json.Unmarshal(builtin.Catalog, &catalogue); err != nil {
		return // Build-time contract verification precludes a malformed index.
	}
	if out.RelayServers == nil {
		out.RelayServers = map[string]harness.RelayServer{}
		out.RelayHeaders = map[string]map[string]string{}
	}
	tools := filterBuiltinCatalogTools(catalogue.Tools, allowed)
	exposure := make(map[string]string, len(tools))
	for _, tool := range tools {
		exposure[tool.Name] = "direct"
	}
	out.RelayServers[runnerMCPServer] = harness.RelayServer{URL: url, Tools: tools, ToolExposure: exposure}
	out.RelayHeaders[runnerMCPServer] = headers
}

// Rotate chat MCP transports at settled prompt boundaries without replacing Pi.
func (w *Worker) configureChatTurnMCP(out *preparedSession, input string, cfg integration.HarnessConfig) {
	out.HumanToolsExtension = w.humanToolsExtension()
	out.HumanTools.Mode, out.HumanTools.Input = "chat", input
	out.HumanTools.FixedChatCatalog = cfg.FixedChatCatalog
	out.HumanTools.StableMCP = cfg.FixedChatCatalog
	out.HumanTools.ReportOnly = false
	if cfg.FixedChatCatalog && out.Directory != "" {
		out.HumanTools.CataloguePath = filepath.Join(out.Directory, "mcp-schemas.json")
	}
	out.ChatMCP = map[string]harness.ChatMCPServer{}
	out.ChatPromptManaged = cfg.ChatTurnInstruction != nil
	if cfg.ChatTurnInstruction != nil {
		out.TurnContext.ChatTurnInstruction = *cfg.ChatTurnInstruction
	} else if cfg.AttachmentToken == "" {
		out.Instruction += prompts.Text("turn/chat-attachments-legacy")
	}
	w.configureChatHumanMCP(out, input, cfg)
	if cfg.DelegationToken != "" || cfg.ChatDelegationCatalogToken != "" {
		w.configureChatDelegation(out, input, cfg)
	}
}

func (w *Worker) configureChatHumanMCP(out *preparedSession, input string, cfg integration.HarnessConfig) {
	// A schema-only grant cannot be used by the model. Older Managers
	// still support the original catalogue-only compatibility path.
	if cfg.HumanMCPToken == "" && (!cfg.FixedChatCatalog || cfg.ChatHumanCatalogToken == "") && (cfg.ChatCatalogChannel != nil || cfg.ChatHumanCatalogToken == "") {
		return
	}
	route := w.Backend.URL + "/mcp/human-confirmations/chat"
	if cfg.ChatHumanCatalogToken != "" {
		route += "?catalog=stable"
	}
	headers := chatCatalogHeaders(cfg.ChatHumanCatalogToken, input)
	if cfg.HumanMCPToken != "" {
		headers = map[string]string{"Authorization": "Bearer " + cfg.HumanMCPToken, "X-Kiko-Human-Input": input}
	}
	out.ChatMCP[humanMCPServer] = harness.ChatMCPServer{URL: route, Headers: headers,
		RequiredTools: []string{"task_card_confirmation_list", "task_card_confirmation_answer", "task_card_confirmation_receipt"}}
}

func chatCatalogHeaders(token, input string) map[string]string {
	return map[string]string{"X-Kiko-Chat-Catalog": token, "X-Kiko-Catalog-Input": input}
}

func (w *Worker) configureChatDelegation(out *preparedSession, input string, cfg integration.HarnessConfig) {
	if !cfg.FixedChatCatalog {
		return // Old delegate tool catalogues are not installed by the current Engine.
	}
	if !cfg.ChatCatalogTaskCards && cfg.ChatCatalogGroup && (cfg.ChatCatalogChannel == nil || !*cfg.ChatCatalogChannel) {
		return // A Web group without task cards has no delegation MCP tools.
	}
	headers := chatCatalogHeaders(cfg.ChatDelegationCatalogToken, input)
	if cfg.DelegationToken != "" {
		headers["Authorization"] = "Bearer " + cfg.DelegationToken
	}
	spec := harness.ChatMCPServer{
		URL:           w.Backend.URL + "/mcp/task-delegation?profile=conversation",
		Headers:       headers,
		RequiredTools: []string{"reply_with_files"},
		Revision:      "reply-with-files-v1+kiko-cli-v1",
		Exposure:      "hidden",
		Description:   "子会话委派与当前渠道支持的结果交付工具",
		ToolExposure: map[string]string{
			"send_task_detail_link": "direct",
			"reply_with_files":      "direct",
		},
	}
	if cfg.TaskDetailCardEnabled {
		spec.Revision += "+task-detail-enabled"
	}
	if cfg.ChatCatalogTaskCards {
		spec.Revision += "+deferred-cards-v1"
		spec.RequiredTools = []string{"task_card_start_sub_session"}
		// File replies have no Web group delivery path.
		if !cfg.ChatCatalogGroup || (cfg.ChatCatalogChannel != nil && *cfg.ChatCatalogChannel) {
			spec.RequiredTools = append(spec.RequiredTools, "reply_with_files")
		} else {
			delete(spec.ToolExposure, "reply_with_files")
			delete(spec.ToolExposure, "send_task_detail_link")
		}
		spec.ToolExposure["task_card_start_sub_session"] = "direct"
	}
	out.ChatMCP["task_delegation"] = spec
}

func (w *Worker) configureEmployeeResources(ctx context.Context, out *preparedSession, current repository.Work, cfg integration.HarnessConfig) error {
	dir, missing, err := w.linkSkills(ctx, current, out.Skills)
	if err != nil {
		return err
	}
	if dir != "" {
		out.PiSkillPaths = []string{dir}
		out.SkillCatalogue, err = harness.LinkedSkillCatalogue(dir)
		if err != nil {
			return err
		}
	}
	if current.Mode == "task" || len(cfg.Resources.Plugins) > 0 || dir != "" {
		w.configureRemotePlugins(out, current, cfg)
	}
	problems := append(cfg.Resources.Problems, missing...)
	if len(problems) != 0 {
		data, err := json.Marshal(problems)
		if err != nil {
			return err
		}
		message := prompts.Fill("turn/capability-unavailable", map[string]string{"problems_json": string(data)})
		if out.Chat {
			appendChatReminder(out, message)
		} else {
			appendTaskInstruction(out, message)
		}
	}
	return nil
}

func appendChatReminder(out *preparedSession, message string) {
	out.TurnContext.ChatTurnInstruction = strings.TrimSpace(out.TurnContext.ChatTurnInstruction + "\n\n" + message)
}

func appendTaskInstruction(out *preparedSession, message string) {
	if !out.Chat {
		out.Instruction += message
	}
}

func (w *Worker) configureCardTools(out *preparedSession, cfg integration.HarnessConfig) {
	headers := map[string]string{"Authorization": "Bearer " + cfg.CardToken, "X-Kiko-Work-Input": out.HumanTools.Input}
	url := w.Backend.URL + "/mcp/work-items/task-cards"
	submit := "task_card_submit_result"
	chatTools := []string{"task_card_create", "task_card_supplement", "task_card_stop", "task_card_get", "task_card_list"}
	exposure := map[string]string{submit: "direct", "file_materialize": "direct", "task_card_get": "direct"}
	if cfg.Mode == "task" {
		exposure["save_artifact_to_task_card"] = "direct"
		exposure["task_card_create"] = "direct"
		out.RelayServers["task_cards"] = harness.RelayServer{URL: url + "?profile=task", ToolExposure: exposure}
		out.RelayHeaders["task_cards"] = headers
		return
	}
	for _, name := range chatTools {
		exposure[name] = "direct"
	}
	out.ChatMCP["task_cards"] = harness.ChatMCPServer{URL: url, Revision: "deferred-cards-v1", Headers: headers, Exposure: "hidden", ToolExposure: exposure, RequiredTools: append(chatTools, submit, "file_materialize")}
	out.ChatMCP["task_progress"] = harness.ChatMCPServer{URL: w.Backend.URL + "/mcp/task-progress", Headers: map[string]string{"Authorization": "Bearer " + cfg.TaskProgressToken, "X-Kiko-Progress-Input": out.HumanTools.Input}, RequiredTools: []string{"task_card_update_progress"}}
}

func (w *Worker) configureFixedChatWorkCatalogue(out *preparedSession, cfg integration.HarnessConfig) {
	input := out.HumanTools.Input
	headers := func(token, key string) map[string]string {
		if token != "" {
			return map[string]string{"Authorization": "Bearer " + token, key: input}
		}
		return chatCatalogHeaders(cfg.ChatDelegationCatalogToken, input)
	}
	out.ChatMCP["artifacts"] = harness.ChatMCPServer{URL: w.Backend.URL + "/mcp/work-items/chat-artifacts?profile=conversation",
		Headers: headers(cfg.WorkMCPToken, "X-Kiko-Work-Input"), RequiredTools: []string{"save_artifact_to_task_card"}}
	if !cfg.ChatCatalogTaskCards {
		return
	}
	w.configureCardTools(out, cfg)
	for _, item := range []struct{ key, token, inputHeader string }{
		{"task_cards", cfg.CardToken, "X-Kiko-Work-Input"}, {"task_progress", cfg.TaskProgressToken, "X-Kiko-Progress-Input"},
	} {
		spec := out.ChatMCP[item.key]
		spec.URL += "?profile=conversation"
		spec.Headers = headers(item.token, item.inputHeader)
		out.ChatMCP[item.key] = spec
	}
}

func (w *Worker) configureBusinessTools(out *preparedSession, inputID string, cfg integration.HarnessConfig) {
	if cfg.CardToken != "" && !cfg.FixedChatCatalog {
		w.configureCardTools(out, cfg)
	}
	if cfg.Mode == "task" && cfg.TaskProgressToken != "" {
		out.RelayServers["task_progress"] = harness.RelayServer{URL: w.Backend.URL + "/mcp/task-progress?profile=task", ToolExposure: map[string]string{"task_card_update_progress": "direct"}}
		out.RelayHeaders["task_progress"] = map[string]string{"Authorization": "Bearer " + cfg.TaskProgressToken, "X-Kiko-Progress-Input": out.HumanTools.Input}
	}
	workInput := out.HumanTools.Input
	if workInput == "" {
		workInput = inputID
	}
	w.configurePlanAndMemoryTools(out, workInput, cfg)
}

func (w *Worker) configurePlanAndMemoryTools(out *preparedSession, inputID string, cfg integration.HarnessConfig) {
	mount := func(name, path, token string, tools []string) {
		if token == "" {
			return
		}
		headers := map[string]string{"Authorization": "Bearer " + token, "X-Kiko-Work-Input": inputID}
		url := w.Backend.URL + path
		if cfg.Mode == "chat" {
			if out.ChatMCP == nil {
				out.ChatMCP = map[string]harness.ChatMCPServer{}
			}
			exposure := make(map[string]string, len(tools))
			for _, tool := range tools {
				exposure[tool] = "direct"
			}
			out.ChatMCP[name] = harness.ChatMCPServer{URL: url, Headers: headers, ToolExposure: exposure, RequiredTools: tools}
			return
		}
		if out.RelayServers == nil {
			out.RelayServers = map[string]harness.RelayServer{}
		}
		if out.RelayHeaders == nil {
			out.RelayHeaders = map[string]map[string]string{}
		}
		exposure := make(map[string]string, len(tools))
		for _, tool := range tools {
			exposure[tool] = "direct"
		}
		out.RelayServers[name] = harness.RelayServer{URL: url, ToolExposure: exposure}
		out.RelayHeaders[name] = headers
	}
	mount("plan_dag", "/mcp/work-items/plan-dag", cfg.PlanDagToken, []string{
		"task_card_save_plan", "task_card_dispatch_step", "task_card_dispatch_review_step", "workspace_list_pool_capabilities",
	})
	mount("step_worker", "/mcp/work-items/step-worker", cfg.StepWorkerToken, []string{
		"step_submit_output", "step_report_blocker",
	})
	mount("reviewer", "/mcp/work-items/reviewer", cfg.ReviewerToken, []string{
		"task_card_submit_review_verdict",
	})
	mount("employee_memory", "/mcp/work-items/memory", cfg.MemoryToken, []string{
		"memory_remember", "memory_search", "memory_recall_tasks", "org_lookup",
	})
}

func (w *Worker) configureConversationFiles(out *preparedSession, current repository.Work, cfg integration.HarnessConfig) {
	if current.ConversationID != "" && !out.Model.Vision {
		appendTaskInstruction(out, prompts.Text("turn/no-vision"))
	}
	if cfg.ConfirmationOnly {
		return
	}
	if current.Mode == "chat" && cfg.WorkMCPToken != "" && !cfg.FixedChatCatalog {
		out.ChatMCP["artifacts"] = harness.ChatMCPServer{URL: w.Backend.URL + "/mcp/work-items/chat-artifacts", Headers: map[string]string{"Authorization": "Bearer " + cfg.WorkMCPToken, "X-Kiko-Work-Input": out.HumanTools.Input}, RequiredTools: []string{"save_artifact_to_task_card"}}
	}
	if cfg.AttachmentToken == "" || current.ConversationID == "" {
		return
	}
	// When the card lane is present its materializer also resolves input
	// attachments. Otherwise older clients use this narrower lane.
	hasCardLane := (cfg.FixedChatCatalog && cfg.ChatCatalogTaskCards) || (!cfg.FixedChatCatalog && cfg.CardToken != "")
	if !hasCardLane {
		name, url := attachmentMCPServer, w.Backend.URL+"/mcp/input-attachments"
		if cfg.Mode == "task" {
			url += "?profile=task"
		} else if cfg.FixedChatCatalog {
			name = "task_cards" // Keep one model tool name even in attachment-only chat.
		}
		configureContextMCP(out, name, url, cfg.AttachmentToken, "file_materialize")
	}
}

func configureContextMCP(out *preparedSession, name, url, token, tool string) {
	headers := map[string]string{"Authorization": "Bearer " + token}
	if out.Chat {
		out.ChatMCP[name] = harness.ChatMCPServer{URL: url, Headers: headers, RequiredTools: []string{tool}}
		return
	}
	out.MCP[name] = map[string]any{"url": url, "headers": headers, "exposure": "direct"}
}

func (w *Worker) configureHumanTools(out *preparedSession, turn repository.Turn, cfg integration.HarnessConfig, recipientsMCP bool) {
	out.HumanToolsExtension = w.humanToolsExtension()
	out.HumanTools = pi.HumanToolsConfig{
		URL:   w.Backend.URL + "/api/internal/v1/sessions/" + cfg.SessionID + "/human-tools",
		Token: cfg.HumanToolsToken, Input: turn.Input.ID, Mode: cfg.Mode, RecipientsMCP: recipientsMCP,
	}
}

// Enable the existing extension throughout an ordinary task Session, including
// turns that have no Assistant authorization. A missing grant removes its
// registration at the next prompt boundary, not the native Pi process.
func (w *Worker) configureAssistantTurnMCP(out *preparedSession, input string, cfg integration.HarnessConfig) {
	out.HumanToolsExtension = w.humanToolsExtension()
	out.HumanTools.Mode, out.HumanTools.Input = cfg.Mode, input
	out.HumanTools.StableMCP = cfg.Mode == "task"
	if cfg.AssistantToolSet == "demo" {
		out.HumanTools.AssistantDemoToken = cfg.AssistantMCPToken
	}
	if out.HumanTools.AssistantDemoToken != "" {
		out.HumanTools.AssistantMCPBaseURL = w.Backend.URL + "/mcp/assistant"
	}
}

func (w *Worker) humanToolsExtension() string {
	return filepath.Join(filepath.Dir(filepath.Dir(w.Launcher)), "extensions/human-tools.mjs")
}

func configurationSignature(out preparedSession, key string, skills ...integration.Skill) (preparedSession, string, error) {
	if len(skills) == 0 {
		skills = nil
	}
	// The key is included only in this in-memory hash, never in a public event.
	data, err := json.Marshal(struct {
		Config      pi.Config
		Skills      []integration.Skill
		Key         string
		Environment map[string]string
		// Local definitions are registered at startup. Only their shape and
		// endpoint belong here; the input and bearer rotate between prompts.
		HasHumanTools    bool
		RecipientsMCPURL string
		RecipientsMCP    bool
	}{out.piConfig(), skills, key, out.Environment, out.HumanTools.Token != "", out.HumanTools.RecipientsMCPURL, out.HumanTools.RecipientsMCP})
	if err != nil {
		return out, "", err
	}
	return out, digest(data), nil
}

func configurationOwnerMatches(w repository.Work, c integration.HarnessConfig) bool {
	if c.SessionID != w.SessionID || c.WorkspaceID != w.WorkspaceID || c.AgentID != w.AgentID || c.Mode != w.Mode || c.TaskID != w.TaskID {
		return false
	}
	if w.TaskSpaceID != "" {
		return w.Mode == "task" && w.TaskID != "" && w.ConversationID == "" && c.ConversationID == "" && c.TaskSpaceID == w.TaskSpaceID
	}
	return w.ConversationID != "" && c.ConversationID == w.ConversationID && c.TaskSpaceID == ""
}
func (w *Worker) configureRemotePlugins(out *preparedSession, current repository.Work, cfg integration.HarnessConfig) {
	out.RelayServers = map[string]harness.RelayServer{}
	out.RelayHeaders = map[string]map[string]string{}
	serverNames := map[string]string{}
	counts := map[string]int{}
	for _, p := range cfg.Resources.Plugins {
		counts[p.PluginID]++
	}
	for _, plugin := range cfg.Resources.Plugins {
		name := "plugin_" + plugin.PluginID
		if counts[plugin.PluginID] > 1 {
			name = "plugin_" + plugin.AccountID
		}
		serverNames[plugin.AccountID] = name
		exposure := map[string]string{}
		for _, tool := range plugin.Tools {
			exposure[tool.Name] = "direct"
		}
		if strings.HasPrefix(plugin.Endpoint, "/mcp/plugin-connections/") {
			revision := pluginCatalogueRevision(plugin.Tools)
			if current.Mode == "chat" {
				tools := make([]string, 0, len(plugin.Tools))
				definitions := relayToolDefinitions(plugin.Tools)
				for _, tool := range definitions {
					tools = append(tools, tool.Name)
				}
				out.ChatMCP[name] = harness.ChatMCPServer{URL: w.Backend.URL + plugin.Endpoint, Headers: plugin.Headers, Exposure: "hidden", ToolExposure: exposure, RequiredTools: tools, Revision: revision, Tools: definitions}
				continue
			}
			out.RelayServers[name] = harness.RelayServer{URL: w.Backend.URL + plugin.Endpoint, ToolExposure: exposure, Revision: revision, Tools: relayToolDefinitions(plugin.Tools)}
			out.RelayHeaders[name] = plugin.Headers
			continue
		}
		headers := map[string]string{}
		if out.Environment == nil {
			out.Environment = map[string]string{}
		}
		for header, value := range plugin.Headers {
			key := "KIKO_PLUGIN_" + strings.ReplaceAll(name, "-", "") + "_AUTH"
			out.Environment[key] = value
			headers[header] = "${" + key + "}"
		}
		out.MCP[name] = map[string]any{"url": plugin.Endpoint, "headers": headers, "exposure": "hidden", "toolExposure": exposure}
	}
	if cfg.CapabilityToken != "" {
		out.PolicyExtension = filepath.Join(filepath.Dir(filepath.Dir(w.Launcher)), "extensions/capability-policy.mjs")
		policyPlugins := []map[string]any{}
		for _, p := range cfg.Resources.Plugins {
			relay := strings.HasPrefix(p.Endpoint, "/mcp/plugin-connections/")
			policyPlugins = append(policyPlugins, map[string]any{"plugin_id": p.PluginID, "account_id": p.AccountID, "server": serverNames[p.AccountID], "tools": p.Tools, "relay": relay, "manager_enforced_relay": relay && out.HumanTools.StableMCP})
		}
		token := cfg.CapabilityToken
		if current.Mode == "chat" {
			out.HumanTools.CapabilityToken = token
			token = ""
		}
		if current.Mode == "chat" && cfg.FixedChatCatalog {
			out.TurnCapabilityPlugins = policyPlugins
		} else {
			out.Policy = map[string]any{"url": w.Backend.URL + "/api/internal/v1/sessions/" + current.SessionID + "/capability-calls", "token": token, "plugins": policyPlugins}
		}
	}
}

func (w *Worker) configureFixedChatPolicy(out *preparedSession, session string) {
	out.PolicyExtension = filepath.Join(filepath.Dir(filepath.Dir(w.Launcher)), "extensions/capability-policy.mjs")
	out.Policy = map[string]any{"url": w.Backend.URL + "/api/internal/v1/sessions/" + session + "/capability-calls", "turn_catalogue": true}
	out.TurnCapabilityPlugins = []any{}
}

// SchemaDigest is attached by Backend from the validated plugin contract.
func pluginCatalogueRevision(tools []integration.PluginTool) string {
	var b strings.Builder
	for _, tool := range tools {
		b.WriteString(tool.Name)
		b.WriteByte(0)
		b.WriteString(tool.SchemaDigest)
		b.WriteByte(0)
		b.WriteString(tool.Description)
		b.WriteByte(0)
	}
	return digest([]byte(b.String()))
}

// Relays use Manager's validated schema, without relying on a live tool server
// during role/turn changes. This grants no execution authority.
func relayToolDefinitions(tools []integration.PluginTool) []harness.MCPDefinition {
	out := make([]harness.MCPDefinition, 0, len(tools))
	for _, tool := range tools {
		out = append(out, harness.MCPDefinition{Name: tool.Name, Description: tool.Description, InputSchema: tool.InputSchema})
	}
	return out
}
