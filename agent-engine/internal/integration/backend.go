// Package integration provides bounded clients for the Backend control plane.
package integration

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"slices"
	"strconv"

	"github.com/unrealm-ai/kikonow/agent-engine/internal/harness"
	"github.com/unrealm-ai/kikonow/agent-engine/internal/repository"
	"github.com/unrealm-ai/kikonow/contracts/environment"
)

type _Items[T any] struct {
	Items []T `json:"items"`
}

type Backend struct {
	URL, Token, EngineID string
	FeishuCLI            func() bool
	WecomCLI             func() bool
	HTTP                 *http.Client
}
type HarnessConfig struct {
	KikoCLIScopes              []string     `json:"kiko_cli_scopes,omitempty"`
	KikoCLIGrant               string       `json:"kiko_cli_grant,omitempty"`
	WecomCLIGrant              string       `json:"wecom_cli_grant,omitempty"`
	FeishuCLIGrant             string       `json:"feishu_cli_grant,omitempty"`
	FeishuCLIAppID             string       `json:"feishu_cli_app_id,omitempty"`
	CLIGrant                   string       `json:"cli_grant,omitempty"`
	ChatCatalogGroup           bool         `json:"chat_catalog_group,omitempty"`
	ChatAdmissionKey           string       `json:"chat_admission_key,omitempty"`
	ReasoningEffort            string       `json:"reasoning_effort,omitempty"`
	ModelCatalogBaseURL        string       `json:"model_catalog_base_url,omitempty"`
	ModelCatalogID             string       `json:"model_catalog_id,omitempty"`
	ScheduleTimezone           string       `json:"schedule_timezone,omitempty"`
	PreserveAssistantCatalogue bool         `json:"preserve_assistant_catalogue,omitempty"`
	AssistantToolSet           string       `json:"assistant_tool_set"`
	AssistantMCPToken          string       `json:"assistant_mcp_token"`
	TaskDetailCardEnabled      bool         `json:"task_detail_card_enabled,omitempty"`
	ChatExecution              bool         `json:"chat_execution,omitempty"`
	ConfirmationOnly           bool         `json:"confirmation_only,omitempty"`
	ReportOnly                 bool         `json:"report_only,omitempty"`
	WorkRole                   string       `json:"work_role"`
	WorkMCPToken               string       `json:"work_mcp_token"`
	HumanToolsToken            string       `json:"human_tools_token"`
	CardBoundaryMCPToken       string       `json:"card_boundary_mcp_token,omitempty"`
	HumanMCPToken              string       `json:"human_mcp_token"`
	CardToken                  string       `json:"task_card_token,omitempty"`
	SubSessions                bool         `json:"sub_sessions,omitempty"`
	CardContext                string       `json:"task_card_context,omitempty"`
	TaskProgressToken          string       `json:"task_progress_token,omitempty"`
	PlanDagToken               string       `json:"plan_dag_token,omitempty"`
	StepWorkerToken            string       `json:"step_worker_token,omitempty"`
	ReviewerToken              string       `json:"reviewer_token,omitempty"`
	MemoryToken                string       `json:"memory_token,omitempty"`
	AttachmentToken            string       `json:"attachment_token"`
	CapabilityToken            string       `json:"capability_token"`
	Resources                  Resources    `json:"resources"`
	DelegationToken            string       `json:"delegation_token"`
	SessionID                  string       `json:"session_id"`
	WorkspaceID                string       `json:"workspace_id"`
	AgentID                    string       `json:"agent_id"`
	TaskSpaceID                string       `json:"task_space_id,omitempty"`
	TaskID                     string       `json:"task_id,omitempty"`
	ConversationID             string       `json:"conversation_id"`
	SandboxAccessMode          string       `json:"sandbox_access_mode,omitempty"`
	BuiltinProfile             string       `json:"builtin_profile,omitempty"`
	SessionRole                string       `json:"session_role,omitempty"`
	OrchestratorWake           bool         `json:"orchestrator_wake,omitempty"`
	OrchestratorFocusTaskID    string       `json:"orchestrator_focus_task_id,omitempty"`
	CompactionSummary          string       `json:"compaction_summary,omitempty"`
	Mode                       string       `json:"mode"`
	APIKey                     string       `json:"api_key"`
	WebhookFile                *WebhookFile `json:"webhook_file,omitempty"`
	Configuration              struct {
		Harness       string `json:"harness"`
		Vision        bool   `json:"supports_images"`
		ContextWindow int    `json:"context_window"`
		Protocol      string `json:"protocol"`
		BaseURL       string `json:"base_url"`
		ModelID       string `json:"model_id"`
		Instruction   string `json:"instruction"`
	} `json:"configuration"`

	ChatDelegationCatalogToken string  `json:"chat_delegation_catalog_token"`
	ChatHumanCatalogToken      string  `json:"chat_human_catalog_token"`
	FixedChatCatalog           bool    `json:"fixed_chat_catalog,omitempty"`
	ChatCatalogTaskCards       bool    `json:"chat_catalog_task_cards,omitempty"`
	ChatCatalogChannel         *bool   `json:"chat_catalog_channel"`
	ChatTurnInstruction        *string `json:"chat_turn_instruction"`
}

func (c HarnessConfig) EmployeeResourcesAllowed() bool {
	return !c.ConfirmationOnly && (c.Mode == "task" || c.Mode == "chat" && c.ChatExecution)
}

func (c HarnessConfig) SandboxReadOnly() bool {
	return c.SandboxAccessMode == environment.AccessReadOnly || c.BuiltinProfile == "ro_no_bash"
}

func (c HarnessConfig) BuiltinBashDisabled() bool {
	return c.SandboxReadOnly() || c.BuiltinProfile == "rw_no_bash"
}

func (c HarnessConfig) HasKikoCLIScope(scope string) bool {
	return slices.Contains(c.KikoCLIScopes, scope)
}

type WebhookFile struct {
	EventID string `json:"event_id"`
	SHA256  string `json:"sha256"`
	Body    []byte `json:"body"`
}

func (c HarnessConfig) Model() harness.Model {
	return harness.Model{
		Vision:         c.Configuration.Vision,
		ContextWindow:  c.Configuration.ContextWindow,
		Protocol:       c.Configuration.Protocol,
		BaseURL:        c.Configuration.BaseURL,
		ID:             c.Configuration.ModelID,
		CatalogBaseURL: c.ModelCatalogBaseURL,
		CatalogModelID: c.ModelCatalogID,
		Key:            c.APIKey,
	}
}

// callJSON discards partially decoded values on transport or protocol errors.
func (b *Backend) callJSON[Out any](ctx context.Context, method, path string, body any) (Out, error) {
	var out Out
	if err := b.Call(ctx, method, path, body, &out); err != nil {
		var zero Out
		return zero, err
	}
	return out, nil
}

func (b *Backend) Call(ctx context.Context, method, path string, body, out any) error {
	var data []byte
	var err error
	if body != nil {
		data, err = json.Marshal(body)
		if err != nil {
			return err
		}
	}
	req, err := http.NewRequestWithContext(ctx, method, b.URL+"/api/internal/v1"+path, bytes.NewReader(data))
	if err != nil {
		return err
	}
	req.Header.Set("Authorization", "Bearer "+b.Token)
	req.Header.Set("Content-Type", "application/json")
	res, err := b.HTTP.Do(req)
	if err != nil {
		return err
	}
	defer func() { _ = res.Body.Close() }() //nolint:errcheck // Read/drain failures are handled below.
	if res.StatusCode < 200 || res.StatusCode >= 300 {
		return fmt.Errorf("backend operation returned HTTP %d", res.StatusCode)
	}
	if out == nil {
		_, err = io.Copy(io.Discard, io.LimitReader(res.Body, 1<<20))
		return err
	}
	return json.NewDecoder(io.LimitReader(res.Body, 32<<20)).Decode(out)
}
func (b *Backend) Assignments(ctx context.Context) ([]repository.Assignment, error) {
	out, err := b.callJSON[_Items[repository.Assignment]](ctx, "GET", "/engines/"+b.EngineID+"/assignments", nil)
	return out.Items, err
}
func (b *Backend) Config(ctx context.Context, w repository.Work, input string) (HarnessConfig, error) {
	q := url.Values{"engine_id": {b.EngineID}, "assignment_id": {w.AssignmentID}, "generation": {strconv.FormatInt(w.Generation, 10)}, "input_id": {input}}
	q.Set("task_cards", "1")
	q.Set("sub_sessions", "1")
	q.Set("fixed_chat_catalog", "1")
	if b.FeishuCLI != nil && b.FeishuCLI() {
		q.Set("feishu_cli", "1")
	}
	if b.WecomCLI != nil && b.WecomCLI() {
		q.Set("wecom_cli", "1")
	}
	if w.Mode == "chat" {
		q.Set("chat_prompt_sections", "1")
	}
	return b.callJSON[HarnessConfig](ctx, "GET", "/sessions/"+w.SessionID+"/harness-config?"+q.Encode(), nil)
}
func (b *Backend) Release(ctx context.Context, w repository.Work) error {
	return b.Call(ctx, "POST", "/sessions/"+w.SessionID+"/assignments/"+w.AssignmentID+"/release", map[string]string{"engine_id": b.EngineID, "generation": strconv.FormatInt(w.Generation, 10)}, nil)
}
