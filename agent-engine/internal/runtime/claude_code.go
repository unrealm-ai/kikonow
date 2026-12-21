package runtime

import (
	"context"
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"

	"github.com/unrealm-ai/kikoteam/agent-engine/internal/claudecode"
	"github.com/unrealm-ai/kikoteam/agent-engine/internal/codexlab"
	"github.com/unrealm-ai/kikoteam/agent-engine/internal/harness"
	"github.com/unrealm-ai/kikoteam/agent-engine/internal/integration"
	"github.com/unrealm-ai/kikoteam/agent-engine/internal/repository"
)

const claudeCodeHarness = "claude_code"

type bridgedClaudeCode struct {
	*claudecode.Client
	cleanup         func()
	gate            *codexlab.TurnGate
	recordDirectory string
}

func (c *bridgedClaudeCode) Close() error {
	c.cleanup()
	return c.Client.Close()
}

func (c *bridgedClaudeCode) persistNativeReference() error {
	return writeCodexSessionRecord(c.recordDirectory, c.SessionID(), claudeCodeHarness)
}

func (c *bridgedClaudeCode) settleTools(ctx context.Context) (toolSettlement, error) {
	receipt, uncertain, err := c.gate.Seal(ctx)
	out := toolSettlement{humanUnresolved: uncertain == "human", workUnresolved: uncertain == "handoff"}
	switch receipt.Kind {
	case "human":
		out.humanRequest = receipt.ID
	case "handoff":
		out.workBoundary = receipt.ID
	}
	return out, err
}

func (w *Worker) planClaudeCode(current repository.Work, turn repository.Turn, cfg integration.HarnessConfig,
	endpoint *integration.Endpoint, config preparedSession, lane groupNativeLane) (turnLaunch, error) {
	if cfg.WorkRole == "assignee" || cfg.WorkRole == "review" || turn.Input.CorrectionOnly && cfg.CardBoundaryMCPToken == "" {
		return turnLaunch{}, errors.New("this execution scope is not supported by Claude Code")
	}
	if !cfg.EmployeeResourcesAllowed() {
		*endpoint = integration.Endpoint{}
	}
	servers := labServers(config.SessionConfig, *endpoint, w.Backend.URL,
		current.Mode == "chat" && cfg.SubSessions && cfg.CardToken != "" && !cfg.ReportOnly)
	if turn.Input.CorrectionOnly {
		servers = map[string]codexlab.MCPServer{}
	}
	configureClaudeRunner(servers)
	configureCodexBoundaries(servers, cfg, turn, w.Backend.URL)
	configureNativeAssistantServers(servers, cfg, turn, w.Backend.URL)
	cfg.Resources.Skills = config.Skills
	skills, err := w.projectCodexResources(current, turn, cfg, servers)
	if err != nil {
		return turnLaunch{}, err
	}
	if current.CardHandoffExecution && !turn.Input.CorrectionOnly {
		if err = requireCodexHandoffCardTools(servers); err != nil {
			return turnLaunch{}, err
		}
	}
	instruction := codexTurnInstructions(config.SessionConfig, servers)
	if skills != "" {
		instruction += "\n\n" + skills
	}
	if turn.Input.CorrectionOnly {
		if trusted := trustedSceneInstruction(turn.Input); trusted != "" {
			instruction += "\n\n" + trusted
		}
	}
	turnReminder := claudeTurnReminder(config.TurnContext, turn.Input)
	runtimeDir := config.RuntimeDirectory
	ephemeral := restrictedChatConfirmation(cfg) || lane.isolated && !lane.persistent
	if restrictedChatConfirmation(cfg) {
		parent := filepath.Dir(runtimeDir)
		if err := ensurePrivateDir(filepath.Dir(parent)); err != nil {
			return turnLaunch{}, err
		}
		if err := ensurePrivateDir(parent); err != nil {
			return turnLaunch{}, err
		}
	} else if ephemeral {
		// CC's durable group history is sharded independently of runtime
		// scratch. Keep an unauthorized/nonresumable turn's scratch isolated.
		parent, err := groupTurnDirectory(runtimeDir, turn.ID)
		if err != nil {
			return turnLaunch{}, err
		}
		runtimeDir = filepath.Join(parent, "runtime")
	}
	return turnLaunch{
		signature:              NewID(), // one native binding window per input
		nativeRuntimeDirectory: runtimeDir,
		humanBoundary:          cfg.CardBoundaryMCPToken != "",
		workBoundary:           cfg.CardBoundaryMCPToken != "" && !turn.Input.CorrectionOnly,
		allowCommentary:        cfg.EmployeeResourcesAllowed() && (turn.Input.PrincipalType == "web" || turn.Input.PrincipalType == "channel"),
		start: func(ctx context.Context, nativeID string, _ *harness.StartupTimings) (harness.Client, error) {
			return w.startClaudeCode(ctx, current, cfg, runtimeDir, nativeID, instruction, turnReminder, servers, lane, ephemeral)
		},
	}, nil
}

func claudeTurnReminder(turn harness.TurnContext, input repository.Input) string {
	var parts []string
	if reminder := turn.Reminder(false, false); reminder != "" {
		parts = append(parts, reminder)
	}
	if !input.CorrectionOnly {
		if trusted := strings.TrimSpace(trustedSceneInstruction(input)); trusted != "" {
			parts = append(parts, "<system-reminder>\n"+trusted+"\n</system-reminder>")
		}
	}
	return strings.Join(parts, "\n\n")
}

func (w *Worker) startClaudeCode(ctx context.Context, current repository.Work, cfg integration.HarnessConfig, runtimeDir, nativeID, instruction, turnReminder string,
	servers map[string]codexlab.MCPServer, lane groupNativeLane, ephemeral bool) (harness.Client, error) {
	command, err := exec.LookPath("claude")
	if err != nil {
		return nil, errors.New("built-in Claude Code executable is unavailable")
	}
	if cfg.APIKey == "" {
		return nil, errors.New("an authorized Messages API key is required for Claude Code")
	}
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	if w.CodexMCP == nil {
		return nil, errors.New("a per-turn MCP bridge is required for Claude Code")
	}
	record, state, work, home, nativeID, resume, err := prepareClaudeCodeDirectories(w.Root, current, runtimeDir, nativeID, lane, ephemeral)
	if err != nil {
		return nil, err
	}
	window := &codexlab.ToolSteeringWindow{}
	routes, gate, cleanup, err := w.CodexMCP.RegisterSteerableTurn(servers, window)
	if err != nil {
		return nil, err
	}
	mcp := make(map[string]claudecode.Server, len(routes))
	var tools []string
	for name, route := range routes {
		var required []string
		if route.RequiredTool != "" {
			required = append(required, route.RequiredTool)
		}
		for _, tool := range route.RequiredTools {
			if !slices.Contains(required, tool) {
				required = append(required, tool)
			}
		}
		mcp[name] = claudecode.Server{Type: "http", URL: route.URL, Tools: route.Tools, Required: required}
		for _, tool := range route.Tools {
			tools = append(tools, "mcp__"+name+"__"+tool)
		}
	}
	if err := claudecode.VerifyRequiredServers(ctx, mcp); err != nil {
		cleanup()
		var missing *claudecode.MissingMCPServerError
		if errors.As(err, &missing) && missing.Server == "task_cards" && len(routes["task_cards"].RequiredTools) > 0 {
			return nil, codexlab.ErrTaskCardMCPUnavailable
		}
		return nil, err
	}
	slices.Sort(tools)
	client := claudecode.New(claudecode.Config{
		Command: command, Work: work, Home: home, State: state, Scratch: runtimeDir,
		Model: cfg.Configuration.ModelID, BaseURL: cfg.Configuration.BaseURL, Key: cfg.APIKey,
		ID: nativeID, Instruction: instruction, TurnReminder: turnReminder,
		Effort: cfg.ReasoningEffort, ContextWindow: cfg.Configuration.ContextWindow,
		Resume: resume, Ephemeral: ephemeral,
		Servers: mcp, Tools: tools, ToolSteering: window, RevokeTools: gate.CloseAdmission,
	})
	return &bridgedClaudeCode{Client: client, cleanup: cleanup, gate: gate, recordDirectory: record}, nil
}

func prepareClaudeCodeDirectories(root string, work repository.Work, runtimeDir, nativeID string, lane groupNativeLane, ephemeral bool) (record, state, cwd, home, id string, resume bool, err error) {
	if !filepath.IsAbs(root) || !filepath.IsAbs(runtimeDir) || !uuidPattern.MatchString(work.WorkspaceID) || !uuidPattern.MatchString(work.SessionID) {
		err = errors.New("invalid Claude Code session path")
		return
	}
	if err = ensurePrivateDir(runtimeDir); err != nil {
		return
	}
	cwd, home = filepath.Join(runtimeDir, "work"), filepath.Join(runtimeDir, "home")
	for _, path := range []string{cwd, home} {
		if err = ensurePrivateDir(path); err != nil {
			return
		}
	}
	if ephemeral {
		state = filepath.Join(runtimeDir, "cc")
		err = ensurePrivateDir(state)
		id = NewID()
		return
	}
	record = root
	for _, part := range []string{"workspaces", work.WorkspaceID, "sessions", work.SessionID, "cc"} {
		record = filepath.Join(record, part)
		if err = os.Mkdir(record, 0700); err != nil && !errors.Is(err, os.ErrExist) {
			return
		}
		var info os.FileInfo
		info, err = os.Lstat(record)
		if err != nil {
			return
		}
		if !info.IsDir() {
			err = errors.New("unsafe Claude Code session directory")
			return
		}
	}
	if err = requirePrivateDir(record); err != nil {
		return
	}
	if lane.persistent {
		record, err = lane.directory(record)
		if err != nil {
			return
		}
		nativeID, err = groupNativeRecord(record, claudeCodeHarness)
		if err != nil {
			return
		}
	}
	if nativeID != "" && !uuidPattern.MatchString(nativeID) {
		err = errors.New("invalid Claude Code session ID")
		return
	}
	state, id, resume = record, nativeID, nativeID != ""
	if id == "" {
		id = NewID()
	}
	return
}

// The Runner executes the same managed Bash tools for every harness. Only the
// file/search contract differs; the existing bridge and scope are unchanged.
func configureClaudeRunner(servers map[string]codexlab.MCPServer) {
	if runner, ok := servers[runnerMCPServer]; ok {
		runner.Headers[runnerProfileHeader] = "claude"
		runner.Tools, runner.RequiredTool = claudeBuiltinNames, "Read"
		servers[runnerMCPServer] = runner
	}
}
