package controller

import (
	"context"
	"crypto/subtle"
	"encoding/json"
	"errors"
	"net/http"
	"net/url"
	"slices"
	"strconv"
	"time"

	cliserver "github.com/unrealm-ai/kikonow/backend/cli/server"
	"github.com/unrealm-ai/kikonow/backend/internal/manager/mcp/assistant"
	"github.com/unrealm-ai/kikonow/backend/internal/manager/service"
	platform "github.com/unrealm-ai/kikonow/backend/internal/platform/service"
)

func (s *Server) internalRoutes(mux *http.ServeMux) {
	mux.HandleFunc("/api/internal/v1/feishu-cli/{upstream...}", s.feishuCLIRelay)
	mux.HandleFunc("/api/internal/v1/wecom-cli/", s.wecomCLIRelay)
	mux.HandleFunc("/mcp/plugin-connections/{connection_id}", s.pluginRelay)
	mux.HandleFunc("POST /api/internal/v1/task-results/callback", s.internal(s.taskResult))
	mux.HandleFunc("POST /api/internal/v1/sessions/{session_id}/process-completions", s.internal(s.processCompletions))
	mux.HandleFunc("POST /api/internal/v1/sessions/{session_id}/compaction-checkpoints", s.internal(s.saveCompactionCheckpoint))
	mux.HandleFunc("GET /api/internal/v1/sessions/{session_id}/compaction-checkpoints/latest", s.internal(s.latestCompactionCheckpoint))
	mux.HandleFunc("POST /api/internal/v1/sessions/{session_id}/cli-environment", s.internalCredential(s.cliEnvironment, s.cliCredential))
	mux.HandleFunc("POST /api/internal/v1/sessions/{session_id}/capability-calls", s.internalCredential(s.capabilityCall, s.capabilityCredential))
	mux.HandleFunc("GET /api/internal/v1/engines/{engine_id}/sandboxes", s.internal(s.sandboxes))
	mux.HandleFunc("POST /api/internal/v1/sandbox-instances/{environment_id}/state", s.internal(s.sandboxState))
	mux.HandleFunc("GET /api/internal/v1/sandbox-instances/{environment_id}/config", s.internalCredential(s.sandboxConfig, func(r *http.Request) string {
		return s.runnerToken(r.PathValue("environment_id"), r.URL.Query().Get("engine_id"), r.URL.Query().Get("instance_generation"))
	}))
	for pattern, op := range map[string]func(*http.Request) (any, int, error){"POST /api/internal/v1/engines": s.registerEngine, "POST /api/internal/v1/engines/{engine_id}/heartbeat": s.heartbeatEngine, "GET /api/internal/v1/engines/{engine_id}/assignments": s.assignments, "GET /api/internal/v1/sessions/{session_id}/harness-config": s.harnessConfig, "POST /api/internal/v1/sessions/{session_id}/assignments/{assignment_id}/release": s.releaseAssignment} {
		mux.HandleFunc(pattern, s.internal(op))
	}
}
func (s *Server) internal(op func(*http.Request) (any, int, error)) http.HandlerFunc {
	return s.internalCredential(op, func(*http.Request) string { return s.EngineToken })
}
func (s *Server) internalCredential(op func(*http.Request) (any, int, error), credential func(*http.Request) string) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Cache-Control", "no-store")
		w.Header().Set("Content-Type", "application/json")
		requestID := service.NewID()
		w.Header().Set("X-Request-ID", requestID)
		if r.Header.Get("Origin") != "" || r.Header.Get("Cookie") != "" || len(s.EngineToken) < 32 || subtle.ConstantTimeCompare([]byte(r.Header.Get("Authorization")), []byte("Bearer "+credential(r))) != 1 {
			w.WriteHeader(401)
			if err := json.NewEncoder(w).Encode(map[string]any{"error": map[string]string{"code": "unauthenticated", "message": "内部服务身份无效", "request_id": requestID}}); err != nil && s.Logger != nil {
				s.Logger.Debug("Internal response closed", "event", "http.closed")
			}
			return
		}
		ctx, cancel := context.WithTimeout(r.Context(), 15*time.Second)
		defer cancel()
		r = r.WithContext(ctx)
		r.Body = http.MaxBytesReader(w, r.Body, 1<<20)
		var value any
		status := 200
		var err error
		if s.Engines == nil {
			err = service.Fail("dependency_unavailable", 503, "执行模块未配置")
		} else {
			value, status, err = op(r)
		}
		if err != nil {
			status = 503
			code, message := "dependency_unavailable", "执行依赖暂时不可用"
			if e, ok := errors.AsType[*service.Error](err); ok {
				status = e.Status
				code = e.Code
				message = e.Message
			} else if pe, ok := errors.AsType[*platform.Error](err); ok {
				status, code, message = pe.Status, pe.Code, pe.Message
			}
			value = map[string]any{"error": map[string]string{"code": code, "message": message, "request_id": requestID}}
			if s.Logger != nil {
				s.Logger.Warn("Engine operation failed", "event", "engine.request_failed", "route", r.Pattern, "error_code", code, "trace_id", requestID)
			}
		}
		w.WriteHeader(status)
		if err = json.NewEncoder(w).Encode(value); err != nil && s.Logger != nil {
			s.Logger.Debug("Internal response closed", "event", "http.closed")
		}
	}
}
func (s *Server) registerEngine(r *http.Request) (any, int, error) {
	var v service.Engine
	if err := decode(r, &v); err != nil {
		return nil, 400, err
	}
	u, err := url.Parse(v.Endpoint)
	if v.SandboxMode == "" {
		v.SandboxMode = "process"
	}
	if v.SandboxMode != "process" && v.SandboxMode != "podman" {
		return nil, 400, service.Fail("invalid_argument", 400, "不支持的环境运行模式")
	}
	if !service.ValidID(v.ID) || len(v.HostID) < 1 || len(v.HostID) > 256 || v.Capacity < 1 || v.Capacity > 1000 || err != nil || u.Host == "" || u.User != nil || u.RawQuery != "" || u.Fragment != "" || u.Scheme != "http" && u.Scheme != "https" {
		return nil, 400, service.Fail("invalid_argument", 400, "Engine 注册参数无效")
	}
	err = s.Engines.RegisterEngine(r.Context(), v)
	return v, 201, err
}
func (s *Server) heartbeatEngine(r *http.Request) (any, int, error) {
	var req struct {
		Seq       int64 `json:"heartbeat_seq,string"`
		Accepting bool  `json:"accepting"`
	}
	if err := decode(r, &req); err != nil {
		return nil, 400, err
	}
	id := r.PathValue("engine_id")
	if !service.ValidID(id) || req.Seq < 1 {
		return nil, 400, service.Fail("invalid_argument", 400, "心跳身份或序号无效")
	}
	err := s.Engines.HeartbeatEngine(r.Context(), id, req.Seq, req.Accepting)
	return map[string]bool{"accepted": err == nil}, 200, err
}
func (s *Server) assignments(r *http.Request) (any, int, error) {
	id := r.PathValue("engine_id")
	if !service.ValidID(id) {
		return nil, 400, service.Fail("invalid_argument", 400, "Engine 标识无效")
	}
	v, err := s.Engines.Assignments(r.Context(), id)
	return map[string]any{"items": v}, 200, err
}
func (s *Server) harnessConfig(r *http.Request) (_ any, _ int, returned error) {
	q := r.URL.Query()
	generation, err := strconv.ParseInt(q.Get("generation"), 10, 64)
	if err != nil || generation < 1 || !service.ValidID(q.Get("engine_id")) || !service.ValidID(q.Get("assignment_id")) || !service.ValidID(q.Get("input_id")) || !service.ValidID(r.PathValue("session_id")) {
		return nil, 400, service.Fail("invalid_argument", 400, "执行身份参数无效")
	}
	started := time.Now()
	var scopeMS, modelMS, resourceMS int64
	stage := "scope"
	defer func(ctx context.Context) {
		s.logHarnessConfigTimings(ctx, q.Get("input_id"), r.PathValue("session_id"), stage, started, scopeMS, modelMS, resourceMS, returned)
	}(r.Context())
	v, actor, err := s.Engines.HarnessConfig(r.Context(), q.Get("engine_id"), r.PathValue("session_id"), q.Get("assignment_id"), generation, q.Get("input_id"))
	scopeMS = time.Since(started).Milliseconds()
	if err != nil {
		return nil, 0, err
	}
	stage = "model"
	modelStart := time.Now()
	ctx := v.ExecutionContext(r.Context())
	id := service.DelegationIdentity{SessionID: v.SessionID, EngineID: q.Get("engine_id"), AssignmentID: q.Get("assignment_id"), Generation: generation}
	status, err := s.resolveHarnessModel(ctx, actor, &v)
	modelMS = time.Since(modelStart).Milliseconds()
	if err != nil {
		if status != 0 {
			return nil, status, err
		}
		return v, 200, err
	}
	stage = "resources"
	v.FixedChatCatalog = v.Mode == "chat" && q.Get("fixed_chat_catalog") == "1"
	v.ConfigureClientFeatures(q.Get("task_cards") == "1", q.Get("chat_prompt_sections") == "1", q.Get("sub_sessions") == "1")
	var signingErr bool
	resourceMS, signingErr, err = s.resolveHarnessResources(ctx, actor, id, &v)
	if err != nil {
		if signingErr {
			return nil, 0, err
		}
		return v, 200, err
	}
	stage = "tool_credentials"
	if err = s.signHarnessToolCredentials(ctx, actor, q.Get("input_id"), q.Get("feishu_cli") == "1", q.Get("wecom_cli") == "1", id, &v); err != nil {
		return v, 200, err
	}
	if s.deviceResources != nil {
		s.deviceResources(ctx, actor, id, &v)
	}
	service.ApplyHarnessPrompt(&v)
	stage = "ready"
	return v, 200, nil
}

func (s *Server) logHarnessConfigTimings(ctx context.Context, inputID, sessionID, stage string, started time.Time, scopeMS, modelMS, resourceMS int64, returned error) {
	if s.Logger == nil || returned == nil && time.Since(started) < 250*time.Millisecond {
		return
	}
	outcome := "ok"
	if returned != nil {
		outcome = "failed"
		if errors.Is(returned, context.DeadlineExceeded) {
			outcome = "timeout"
		} else if errors.Is(returned, context.Canceled) {
			outcome = "cancelled"
		}
	}
	s.Logger.InfoContext(ctx, "Harness configuration timings", "event", "engine.harness_config_stages",
		"input_id", inputID, "session_id", sessionID, "stage", stage, "outcome", outcome,
		"scope_ms", scopeMS, "model_ms", modelMS, "resources_ms", resourceMS, "elapsed_ms", time.Since(started).Milliseconds())
}

func (s *Server) resolveHarnessModel(ctx context.Context, actor string, v *service.HarnessConfig) (int, error) {
	// A trigger report has no human speaker. Only the running report can
	// request the model configured for this chat. Do not grant tool access.
	if v.Mode == "chat" && v.ReportOnly && actor == "" && v.TriggerID == "" {
		ctx = platform.WithAdmittedChatInput(ctx, v.InputID)
	}
	if s.ResolveModelKey == nil {
		return 503, service.Fail("configuration_unusable", 503, "模型配置未接入")
	}
	var err error
	if v.Configuration.PlatformModelID != "" {
		if s.ResolveOfficialModel == nil {
			return 503, service.Fail("configuration_unusable", 503, "官方模型未接入")
		}
		v.APIKey, err = s.ResolveOfficialModel(ctx, v.WorkspaceID, actor, v.AgentID, &v.Configuration)
	} else {
		v.APIKey, err = s.ResolveModelKey(ctx, v.WorkspaceID, actor, v.Configuration)
	}
	return 0, err
}

func (s *Server) resolveHarnessResources(ctx context.Context, actor string, id service.DelegationIdentity, v *service.HarnessConfig) (int64, bool, error) {
	resourceStart := time.Now()
	if !v.EmployeeResourcesAllowed() || s.Runtime == nil {
		return time.Since(resourceStart).Milliseconds(), false, nil
	}
	catalogScope := ctx
	if v.Mode == "chat" && v.ChatCatalogGroup {
		catalogScope = platform.WithGroupToolCatalog(ctx)
	}
	var err error
	v.Resources, err = s.Runtime.ResolveCatalog(catalogScope, v.WorkspaceID, actor, v.AgentID, v.Configuration.Capabilities, v.SessionID)
	if err != nil {
		return time.Since(resourceStart).Milliseconds(), false, err
	}
	if err = s.signResourceCredentials(v, id); err != nil {
		return time.Since(resourceStart).Milliseconds(), true, err
	}
	return time.Since(resourceStart).Milliseconds(), false, nil
}

func (s *Server) signHarnessToolCredentials(ctx context.Context, actor, inputID string, feishuCLI, wecomCLI bool, id service.DelegationIdentity, v *service.HarnessConfig) error {
	if !v.BuiltinBashDisabled() {
		s.prepareFeishuCLI(ctx, v, id, feishuCLI)
		s.prepareWecomCLI(v, id, wecomCLI)
		if err := s.prepareKikoCLI(ctx, v, actor, id); err != nil {
			return err
		}
	}
	if v.EmployeeResourcesAllowed() {
		if err := s.signBusinessCredentials(v, id); err != nil {
			return err
		}
	}
	if v.Mode == "chat" {
		if v.ChatCatalogChannel && (!v.ConfirmationOnly || v.FixedChatCatalog) {
			if settings, ok := s.Service.Store.(interface {
				TaskDetailLinksEnabled(context.Context) (bool, error)
			}); ok {
				enabled, settingsErr := settings.TaskDetailLinksEnabled(ctx)
				v.TaskDetailCardEnabled = settingsErr == nil && enabled
			}
		}
		if err := s.signChatCredentials(v, inputID, id); err != nil {
			return err
		}
	}
	if v.HumanTools {
		if err := s.signHumanToolCredentials(v, id); err != nil {
			return err
		}
	}
	if v.CardToken != "" && v.HumanToolsToken == "" {
		var err error
		if v.HumanToolsToken, err = service.SignHumanRuntime(s.EngineToken, v.InputID, id); err != nil {
			return err
		}
	}
	if nativeTurnScopedHarness(v.Configuration.Harness) && !v.ConfirmationOnly &&
		(v.CardToken != "" || v.CardBoundaryCorrection) {
		profile := v.Mode
		if v.HumanToolsToken == "" {
			var err error
			if v.HumanToolsToken, err = service.SignHumanRuntime(s.EngineToken, v.InputID, id); err != nil {
				return err
			}
		}
		var err error
		if v.CardBoundaryMCPToken, err = service.SignCardBoundaryMCP(s.EngineToken, profile, v.InputID, id); err != nil {
			return err
		}
	}
	if v.WorkRole == "ordinary" {
		if err := s.signWorkCredentials(v, id); err != nil {
			return err
		}
	}
	if !v.ConfirmationOnly && s.AssistantToolAllowed != nil {
		return s.assistantCredential(ctx, v, actor, id)
	}
	return nil
}

func nativeTurnScopedHarness(harness string) bool {
	return harness == "codex" || harness == "claude_code"
}

func (s *Server) signResourceCredentials(v *service.HarnessConfig, id service.DelegationIdentity) error {
	if digest := platform.CLIAccountDigest(v.Resources.CLIAccounts); digest != "" && allowsCLI(*v) && !v.SandboxReadOnly() && service.ValidID(v.InputID) {
		signed, err := service.SignChatCapability(s.EngineToken+"/cli/"+digest, v.InputID, id)
		if err != nil {
			return err
		}
		v.CLIGrant = digest + "." + signed
	}
	if v.ConversationID == "" {
		v.Resources.Plugins = slices.DeleteFunc(v.Resources.Plugins, func(p platform.RuntimePlugin) bool { return platform.IsWechatDraftPlugin(p.PluginID) })
	}
	for i := range v.Resources.Plugins {
		p := &v.Resources.Plugins[i]
		token, err := signRelay(s.EngineToken, p.AccountID, v.InputID, id)
		if err != nil {
			return err
		}
		p.Endpoint = "/mcp/plugin-connections/" + p.AccountID
		p.Headers = map[string]string{"Authorization": "Bearer " + token}
	}
	var err error
	if v.Mode == "chat" || nativeTurnScopedHarness(v.Configuration.Harness) {
		if len(v.Resources.Plugins)+len(v.Resources.Skills) == 0 {
			return nil
		}
		v.CapabilityToken, err = service.SignChatCapability(s.EngineToken, v.InputID, id)
	} else {
		v.CapabilityToken, err = service.SignCapability(s.EngineToken, id)
	}
	return err
}

func (s *Server) signChatCredentials(v *service.HarnessConfig, input string, id service.DelegationIdentity) error {
	var err error
	if !v.ConfirmationOnly {
		delegationID := id
		if v.FixedChatCatalog {
			delegationID.InputID = input
		}
		v.DelegationToken, err = service.SignDelegation(s.EngineToken, delegationID)
		if err != nil {
			return err
		}
	}
	grant := service.ChatToolCatalogGrant{Identity: id, InputID: input, Family: service.ChatToolCatalogDelegation, Channel: v.ChatCatalogChannel, Group: v.ChatCatalogGroup, Fixed: v.FixedChatCatalog, Detail: v.TaskDetailCardEnabled}
	v.ChatCatalogTaskCards = v.FixedChatCatalog
	grant.TaskCards = v.ChatCatalogTaskCards
	grant.CanStartSubSession = grant.TaskCards && v.SubSessions && v.CardToken != "" && !v.ConfirmationOnly
	v.ChatDelegationCatalogToken, err = service.SignChatToolCatalog(s.EngineToken, grant)
	if err == nil && (v.ChatCatalogPrivate || v.FixedChatCatalog) {
		grant.Family = service.ChatToolCatalogHuman
		v.ChatHumanCatalogToken, err = service.SignChatToolCatalog(s.EngineToken, grant)
	}
	return err
}

func (s *Server) prepareKikoCLI(ctx context.Context, v *service.HarnessConfig, actor string, id service.DelegationIdentity) error {
	xhsAuthorized := false
	if xiaohongshuExecution(*v) && len(xiaohongshuBindingIDs(v.Configuration.Capabilities.Packages)) > 0 {
		accounts, err := s.effectiveXiaohongshuAccounts(ctx, *v, actor)
		if err != nil {
			return err
		}
		xhsAuthorized = len(accounts) > 0
	}
	cliserver.Prepare(s.EngineToken, v, id, xhsAuthorized)
	return nil
}

func (s *Server) signBusinessCredentials(v *service.HarnessConfig, id service.DelegationIdentity) error {
	if v.ConfirmationOnly {
		return nil
	}
	return s.signContextCredentials(v, id)
}

func (s *Server) signContextCredentials(v *service.HarnessConfig, id service.DelegationIdentity) error {
	var err error
	if v.ConversationID != "" {
		contextID := id
		if v.Mode == "chat" {
			contextID.InputID = v.InputID
		}
		v.AttachmentToken, err = service.SignInputAttachment(s.EngineToken, contextID)
	}
	if err == nil && v.Mode == "chat" {
		v.WorkMCPToken, err = service.SignWorkTool(s.EngineToken, "mcp-chat-artifacts", v.InputID, id)
	}
	if err == nil && v.CardEnabled {
		v.CardToken, err = service.SignWorkTool(s.EngineToken, "mcp-task-cards", v.InputID, id)
	}
	if err == nil && (v.Mode == "task" || v.CardEnabled) {
		v.TaskProgressToken, err = service.SignWorkTool(s.EngineToken, service.ProgressAudience, v.InputID, id)
	}
	isOrdinary := v.SessionRole == "" || v.SessionRole == service.SessionRoleOrdinary
	if err == nil && isOrdinary && (v.Mode == "task" || v.CardEnabled) {
		v.PlanDagToken, err = service.SignWorkTool(s.EngineToken, "mcp-plan-dag", v.InputID, id)
	}
	if err == nil && v.SessionRole == service.SessionRoleSwarmWorker {
		v.StepWorkerToken, err = service.SignWorkTool(s.EngineToken, "mcp-step-worker", v.InputID, id)
	}
	if err == nil && v.SessionRole == service.SessionRoleReviewer {
		v.ReviewerToken, err = service.SignWorkTool(s.EngineToken, "mcp-reviewer", v.InputID, id)
	}
	if err == nil && (isOrdinary || v.SessionRole == service.SessionRoleReviewer) {
		v.MemoryToken, err = service.SignWorkTool(s.EngineToken, "mcp-memory", v.InputID, id)
	}
	return err
}

func (s *Server) signWorkCredentials(v *service.HarnessConfig, id service.DelegationIdentity) error {
	var err error
	v.WorkMCPToken, err = service.SignWorkTool(s.EngineToken, "mcp-ordinary", v.InputID, id)
	return err
}

func (s *Server) signHumanToolCredentials(v *service.HarnessConfig, identity service.DelegationIdentity) error {
	token, err := service.SignHumanRuntime(s.EngineToken, v.InputID, identity)
	if err != nil {
		return err
	}
	v.HumanToolsToken = token
	v.HumanMCPToken, err = service.SignHumanMCP(s.EngineToken, v.Mode, v.InputID, identity)
	return err
}

func (s *Server) releaseAssignment(r *http.Request) (any, int, error) {
	var req struct {
		EngineID   string `json:"engine_id"`
		Generation int64  `json:"generation,string"`
	}
	if err := decode(r, &req); err != nil {
		return nil, 400, err
	}
	if !service.ValidID(req.EngineID) || !service.ValidID(r.PathValue("session_id")) || !service.ValidID(r.PathValue("assignment_id")) || req.Generation < 1 {
		return nil, 400, service.Fail("invalid_argument", 400, "分配身份无效")
	}
	err := s.Engines.Release(r.Context(), req.EngineID, r.PathValue("session_id"), r.PathValue("assignment_id"), req.Generation)
	return map[string]bool{"released": err == nil}, 200, err
}

func (s *Server) assistantCredential(ctx context.Context, v *service.HarnessConfig, actor string, id service.DelegationIdentity) error {
	if !v.EmployeeResourcesAllowed() || v.Configuration.Capabilities == nil {
		return nil
	}
	const key = "demo"
	ok, err := s.AssistantToolAllowed(ctx, v.WorkspaceID, actor, v.AgentID, key, v.Configuration.Capabilities)
	if err != nil || !ok {
		return err
	}
	v.AssistantToolSet = key
	v.AssistantMCPToken, err = assistant.Token(s.EngineToken, v.InputID, key, id)
	return err
}
