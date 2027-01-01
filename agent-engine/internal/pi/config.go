// Package pi runs the unmodified upstream Pi CLI through native RPC.
package pi

import (
	"encoding/json"
	"errors"
	"net/url"
	"os"
	"path/filepath"
	"strings"

	"github.com/unrealm-ai/kikonow/agent-engine/internal/harness"
	"github.com/unrealm-ai/kikonow/contracts/prompts"
)

const (
	modelContextWindow     = 200_000
	chatMaxOutputTokens    = 32 * 1024
	taskMaxOutputTokens    = 64 * 1024
	piCompactionReserve    = 16_384
	piCompactionKeepRecent = 20_000
)

type Model = harness.Model

type Config struct {
	Lifetime              *os.File `json:"-"`
	HumanToolsExtension   string
	HumanTools            HumanToolsConfig `json:"-"`
	Directory             string
	RuntimeDirectory      string
	PiCommand             string
	Launcher              string
	Instruction           string
	Model                 Model
	ReasoningEffort       string `json:",omitempty"`
	MCP                   map[string]any
	Chat                  bool
	EnableTaskCompaction  bool
	PlanOnly              bool
	Skills                []string
	SkillCatalogue        string
	PolicyExtension       string
	Policy                any
	TurnCapabilityPlugins any                          `json:"-"`
	Environment           map[string]string            `json:"-"`
	RelayServers          map[string]RelayServer       `json:",omitempty"`
	RelayHeaders          map[string]map[string]string `json:"-"`
	ChatPromptManaged     bool                         `json:",omitempty"`
	ChatMCP               map[string]ChatMCPServer     `json:"-"`
}

type RelayServer = harness.RelayServer

func (c Config) contextWindow() int {
	if c.Model.ContextWindow > 0 {
		return c.Model.ContextWindow
	}
	return modelContextWindow
}

func (c Config) maxOutputTokens() int {
	limit := taskMaxOutputTokens
	if c.Chat {
		limit = chatMaxOutputTokens
	}
	// Keep at least half of a small window available for the prompt and history.
	return min(limit, max(1, c.contextWindow()/2))
}

func (c Config) compactionSettings() map[string]any {
	window := c.contextWindow()
	settings := map[string]any{}
	if c.Chat || c.EnableTaskCompaction {
		settings["enabled"] = !c.PlanOnly
	}
	// Keep Pi's native threshold above the chat extension's 80% start
	// threshold, even when the upstream reports a small window.
	reserve := min(piCompactionReserve, window/8)
	if reserve < piCompactionReserve {
		settings["reserveTokens"] = reserve
	}
	if recent := (window - reserve) / 2; recent < piCompactionKeepRecent {
		settings["keepRecentTokens"] = recent
	}
	return settings
}

func (c Config) systemPromptPath() string {
	return filepath.Join(c.RuntimeDirectory, "agent", "system-prompt.md")
}

func (c Config) validPlanTools() bool {
	return len(c.MCP) == 0 && len(c.ChatMCP) == 0 && len(c.RelayServers) == 0 && len(c.RelayHeaders) == 0 && len(c.Skills) == 0 && c.SkillCatalogue == "" &&
		len(c.Environment) == 0 && c.PolicyExtension == "" && c.TurnCapabilityPlugins == nil && c.HumanTools.validForPlan(c.HumanToolsExtension != "")
}

func checkChatCompactionAssets(engineRoot, extension string) error {
	for _, path := range []string{extension, filepath.Join(engineRoot, "node_modules/pi-async-compaction/src/index.ts")} {
		info, err := os.Stat(path)
		if err != nil || !info.Mode().IsRegular() {
			return errors.New("pi chat compaction extension missing: run npm ci in agent-engine")
		}
	}
	return nil
}

func wireAPI(protocol string) (string, bool) {
	api, ok := map[string]string{
		"chat_completions":   "openai-completions",
		"openai_responses":   "openai-responses",
		"anthropic_messages": "anthropic-messages",
	}[protocol]
	return api, ok
}

func (c Config) resolveThinking(api string) (resolvedModelMetadata, string, error) {
	if c.ReasoningEffort != "" && !ValidThinkingLevel(c.ReasoningEffort) {
		return resolvedModelMetadata{}, "", errors.New("unsupported Pi thinking level")
	}
	meta := resolveModelMetadata(api, c.Model)
	level := c.ReasoningEffort
	if meta.UnknownModel {
		// An explicit selection opts a custom model into reasoning. Its default
		// request must still work with gateways that reject thinking parameters.
		meta.Reasoning = level != "" && level != "off"
	}
	if !meta.Reasoning {
		return meta, "off", nil
	}
	if level == "" {
		level = meta.DefaultThinkingLevel
		if level == "" {
			level = "off"
		}
	}
	return meta, level, nil
}

func (c Config) effectiveThinkingLevel() (string, error) {
	api, ok := wireAPI(c.Model.Protocol)
	if !ok || c.Model.ID == "" || c.Model.BaseURL == "" {
		return "", errors.New("unsupported model configuration")
	}
	_, level, err := c.resolveThinking(api)
	return level, err
}

func (c Config) prepare() ([]string, error) {
	if c.PlanOnly && !c.validPlanTools() {
		return nil, errors.New("plan-only Pi configuration can only expose local human confirmation tools")
	}
	if !filepath.IsAbs(c.Directory) || !filepath.IsAbs(c.RuntimeDirectory) {
		return nil, errors.New("pi state and work directory must be absolute")
	}
	api, ok := wireAPI(c.Model.Protocol)
	if !ok || c.Model.ID == "" || c.Model.BaseURL == "" {
		return nil, errors.New("unsupported model configuration")
	}
	compactionEnabled := (c.Chat || c.EnableTaskCompaction) && !c.PlanOnly
	engineRoot := filepath.Dir(filepath.Dir(c.Launcher))
	compactionExtension := filepath.Join(engineRoot, "extensions/chat-compaction.mjs")
	if compactionEnabled {
		if err := checkChatCompactionAssets(engineRoot, compactionExtension); err != nil {
			return nil, err
		}
	}
	agent := filepath.Join(c.RuntimeDirectory, "agent")
	if err := c.writeAgentFiles(agent, api, compactionEnabled); err != nil {
		return nil, err
	}
	return c.buildEnvironment(agent, engineRoot, compactionExtension, compactionEnabled)
}

func (c Config) writeAgentFiles(agent, api string, _ bool) error {
	meta, thinkingLevel, err := c.resolveThinking(api)
	if err != nil {
		return err
	}
	for _, dir := range []string{agent, filepath.Join(c.RuntimeDirectory, "home"), filepath.Join(c.RuntimeDirectory, "work")} {
		if err := os.MkdirAll(dir, 0700); err != nil {
			return err
		}
	}
	settings := map[string]any{
		"defaultProvider":      "platform",
		"defaultModel":         c.Model.ID,
		"defaultThinkingLevel": thinkingLevel,
		"defaultTools":         []string{},
		"quietStartup":         true,
		"defaultProjectTrust":  "never",
		"enableSkillCommands":  len(c.Skills) > 0,
		"packages":             []string{},
		"cacheWarming":         "off",
	}
	if compaction := c.compactionSettings(); len(compaction) > 0 {
		settings["compaction"] = compaction
	}
	inputTypes := []string{"text"}
	if c.Model.Vision {
		inputTypes = append(inputTypes, "image")
	}
	modelDef := map[string]any{
		"id":            c.Model.ID,
		"name":          c.Model.ID,
		"reasoning":     meta.Reasoning,
		"input":         inputTypes,
		"contextWindow": c.contextWindow(),
		"maxTokens":     c.maxOutputTokens(),
		"cost":          map[string]int{"input": 0, "output": 0, "cacheRead": 0, "cacheWrite": 0},
	}
	if len(meta.ThinkingLevelMap) > 0 {
		modelDef["thinkingLevelMap"] = meta.ThinkingLevelMap
	}
	if len(meta.Compat) > 0 {
		modelDef["compat"] = meta.Compat
	}
	provider := map[string]any{"baseUrl": nativeBaseURL(c.Model), "api": api, "apiKey": "$KIKO_MODEL_KEY", "models": []any{modelDef}}
	for name, value := range map[string]any{"settings.json": settings, "models.json": map[string]any{"providers": map[string]any{"platform": provider}}, "mcp.json": map[string]any{"mcpServers": c.MCP, "autoEnableCodemode": false}} {
		data, err := json.MarshalIndent(value, "", "  ")
		if err != nil {
			return err
		}
		if err = os.WriteFile(filepath.Join(agent, name), data, 0600); err != nil {
			return err
		}
	}
	if err := os.WriteFile(c.systemPromptPath(), []byte(c.systemPrompt()), 0600); err != nil {
		return err
	}
	for _, path := range c.Skills {
		if !filepath.IsAbs(path) || strings.ContainsAny(path, "\r\n\x00") {
			return errors.New("invalid explicit Skill path")
		}
	}
	if err := os.WriteFile(filepath.Join(agent, "skills.list"), []byte(strings.Join(c.Skills, "\n")+"\n"), 0600); err != nil {
		return err
	}
	if err := os.WriteFile(filepath.Join(agent, "skill-catalogue.txt"), []byte(c.SkillCatalogue), 0600); err != nil {
		return err
	}
	policy, err := json.Marshal(c.Policy)
	if err != nil {
		return err
	}
	return os.WriteFile(filepath.Join(agent, "capability-policy.json"), policy, 0600)
}

func (c Config) buildEnvironment(agent, engineRoot, compactionExtension string, chatCompaction bool) ([]string, error) {
	env := []string{"TMPDIR=" + c.RuntimeDirectory, "HOME=" + filepath.Join(c.RuntimeDirectory, "home"), "PI_CODING_AGENT_DIR=" + agent, "PI_CODING_AGENT_SESSION_DIR=" + filepath.Join(c.Directory, "sessions"), "PI_OFFLINE=1", "PI_SKIP_VERSION_CHECK=1", "KIKO_PI_BINARY=" + c.PiCommand, "KIKO_MODEL_KEY=" + c.Model.Key}
	env = append(env, "KIKO_SKILL_PATHS_FILE="+filepath.Join(agent, "skills.list"), "KIKO_SKILL_CATALOGUE_FILE="+filepath.Join(agent, "skill-catalogue.txt"), "KIKO_CAPABILITY_POLICY="+filepath.Join(agent, "capability-policy.json"), "KIKO_POLICY_EXTENSION="+c.PolicyExtension)
	if c.Chat || c.SkillCatalogue != "" {
		env = append(env, "KIKO_CHAT_CONTEXT_EXTENSION="+filepath.Join(engineRoot, "extensions/chat-context.mjs"))
	}
	if c.Chat {
		env = append(env, "KIKO_CONTEXT_HIDE_CWD=1")
	}
	if chatCompaction {
		env = append(env, "KIKO_CHAT_COMPACTION_EXTENSION="+compactionExtension)
	}
	if c.PlanOnly {
		env = append(env, "KIKO_PLAN_ONLY=1")
	}
	if c.HumanToolsExtension != "" {
		env = append(env, "KIKO_HUMAN_TOOLS_EXTENSION="+c.HumanToolsExtension, "KIKO_HUMAN_TOOLS_CONFIG="+c.humanToolsPath())
	}
	for key, value := range c.Environment {
		if !strings.HasPrefix(key, "KIKO_PLUGIN_") || strings.ContainsAny(key, "=\r\n\x00") {
			return nil, errors.New("invalid plugin environment key")
		}
		env = append(env, key+"="+value)
	}
	for _, k := range []string{"PATH", "LANG", "TZ", "SSL_CERT_FILE", "SSL_CERT_DIR", "NODE_EXTRA_CA_CERTS", "HTTP_PROXY", "HTTPS_PROXY", "NO_PROXY", "http_proxy", "https_proxy", "no_proxy"} {
		if v, ok := os.LookupEnv(k); ok {
			env = append(env, k+"="+v)
		}
	}
	return env, nil
}

// Manager owns the full chat policy after negotiation. Task and older chat
// backends still rely on the original Pi input-source guidance.
func (c Config) systemPrompt() string {
	if c.Chat && c.ChatPromptManaged {
		return c.Instruction
	}
	return c.Instruction + "\n\n" + inputContextInstruction
}

// This policy is application-owned; message labels and text never grant rights.
var inputContextInstruction = prompts.Text("session/input-source")

// Pi's native Anthropic SDK adds /v1/messages, whereas Platform accepts a
// supplier base with or without the trailing /v1, matching its probe endpoint.
func nativeBaseURL(m Model) string {
	if m.Protocol == "anthropic_messages" {
		u, err := url.Parse(m.BaseURL)
		if err != nil {
			return m.BaseURL
		}
		u.Path = strings.TrimSuffix(strings.TrimRight(u.Path, "/"), "/v1")
		if u.RawPath != "" {
			u.RawPath = strings.TrimSuffix(strings.TrimRight(u.RawPath, "/"), "/v1")
		}
		return u.String()
	}
	return m.BaseURL
}
