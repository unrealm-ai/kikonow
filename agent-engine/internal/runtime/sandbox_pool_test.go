package runtime

import (
	"os"
	"path/filepath"
	"reflect"
	"slices"
	"testing"

	"github.com/unrealm-ai/kikonow/agent-engine/internal/harness"
	"github.com/unrealm-ai/kikonow/agent-engine/internal/integration"
	"github.com/unrealm-ai/kikonow/agent-engine/internal/repository"
	"github.com/unrealm-ai/kikonow/contracts/environment"
)

func TestSandboxMatchesWorkspacePoolAndCrossEmployeeRO(t *testing.T) {
	wsID, envID, devAgent, revAgent, revSession := NewID(), NewID(), NewID(), NewID(), NewID()
	pool := environment.Descriptor{
		ID:            envID,
		WorkspaceID:   wsID,
		OwnershipKind: environment.OwnershipWorkspace,
		LifecycleKind: environment.LifecyclePersistent,
		Sessions: []environment.Session{{
			SessionID:     revSession,
			AgentID:       revAgent,
			AccessMode:    environment.AccessReadOnly,
			IsolationMode: environment.IsolationShared,
		}},
	}
	work := repository.Work{Assignment: repository.Assignment{SessionID: revSession}, WorkspaceID: wsID, AgentID: revAgent}
	if !sandboxMatches(pool, work) {
		t.Fatal("expected workspace pooled sandbox to match attached reviewer session")
	}
	if sandboxMatches(pool, repository.Work{Assignment: repository.Assignment{SessionID: NewID()}, WorkspaceID: wsID, AgentID: devAgent}) {
		t.Fatal("unattached session should not match workspace pooled sandbox")
	}

	// Cross-employee RO attachment on a conversation sandbox matches even though AgentID differs.
	conv := environment.Descriptor{
		ID:             NewID(),
		WorkspaceID:    wsID,
		AgentID:        devAgent,
		ConversationID: NewID(),
		Sessions: []environment.Session{{
			SessionID:  revSession,
			AgentID:    revAgent,
			AccessMode: environment.AccessReadOnly,
		}},
	}
	if !sandboxMatches(conv, work) {
		t.Fatal("expected cross-employee RO attachment on conversation sandbox to match")
	}
}

func TestReadOnlyHarnessToolsAndCLIGrantStripping(t *testing.T) {
	cfg := integration.HarnessConfig{
		Mode:              "task",
		SandboxAccessMode: environment.AccessReadOnly,
		CLIGrant:          "cli.grant",
		KikoCLIGrant:      "kiko.grant",
		FeishuCLIGrant:    "feishu.grant",
		WecomCLIGrant:     "wecom.grant",
	}
	if !cfg.SandboxReadOnly() {
		t.Fatal("expected SandboxReadOnly() = true")
	}
	if win := cfg.CLIWindow(); win != (integration.ChannelCLIWindow{}) {
		t.Fatalf("expected empty CLIWindow in read-only mode, got %+v", win)
	}

	phase := &chatToolPhase{readOnly: true}
	if !reflect.DeepEqual(phase.runnerToolNames(), chatReadOnlyBuiltinNames) {
		t.Fatalf("pi RO tools = %v", phase.runnerToolNames())
	}
	phase.fileProfile = "codex"
	if !reflect.DeepEqual(phase.runnerToolNames(), codexReadOnlyBuiltinNames) {
		t.Fatalf("codex RO tools = %v", phase.runnerToolNames())
	}
	phase.fileProfile = "claude"
	if !reflect.DeepEqual(phase.runnerToolNames(), claudeReadOnlyBuiltinNames) {
		t.Fatalf("claude RO tools = %v", phase.runnerToolNames())
	}

	out := &preparedSession{}
	out.HumanTools.StableMCP = true
	configureBuiltin(out, cfg, integration.Endpoint{URL: "http://127.0.0.1:9999/mcp", Token: "tok", LocalCatalog: true})
	if !out.SandboxReadOnly {
		t.Fatal("expected preparedSession.SandboxReadOnly = true")
	}
	relay := out.RelayServers[runnerMCPServer]
	var names []string
	for _, tool := range relay.Tools {
		names = append(names, tool.Name)
	}
	slices.Sort(names)
	want := slices.Clone(chatReadOnlyBuiltinNames)
	slices.Sort(want)
	if !reflect.DeepEqual(names, want) {
		t.Fatalf("relay builtin tools = %v, want %v", names, want)
	}

	servers := labServers(harness.SessionConfig{SandboxReadOnly: true}, integration.Endpoint{URL: "http://127.0.0.1:9999/mcp", Token: "tok"}, "http://127.0.0.1:8080", false)
	if !reflect.DeepEqual(servers[runnerMCPServer].Tools, codexReadOnlyBuiltinNames) {
		t.Fatalf("codex labServers RO tools = %v", servers[runnerMCPServer].Tools)
	}
	configureClaudeRunner(servers, true, true)
	if !reflect.DeepEqual(servers[runnerMCPServer].Tools, claudeReadOnlyBuiltinNames) {
		t.Fatalf("claude labServers RO tools = %v", servers[runnerMCPServer].Tools)
	}

	// Verify rw_no_bash keeps file write tools while removing bash_* and CLI grants.
	noBashCfg := integration.HarnessConfig{
		Mode:           "task",
		BuiltinProfile: "rw_no_bash",
		CLIGrant:       "cli.grant",
	}
	if noBashCfg.SandboxReadOnly() || !noBashCfg.BuiltinBashDisabled() {
		t.Fatalf("unexpected rw_no_bash flags: ro=%v noBash=%v", noBashCfg.SandboxReadOnly(), noBashCfg.BuiltinBashDisabled())
	}
	if win := noBashCfg.CLIWindow(); win != (integration.ChannelCLIWindow{}) {
		t.Fatalf("expected empty CLIWindow in rw_no_bash mode, got %+v", win)
	}
	noBashServers := labServers(harness.SessionConfig{BuiltinNoBash: true}, integration.Endpoint{URL: "http://127.0.0.1:9999/mcp", Token: "tok"}, "http://127.0.0.1:8080", false)
	if !reflect.DeepEqual(noBashServers[runnerMCPServer].Tools, codexRWNoBashBuiltinNames) {
		t.Fatalf("codex labServers rw_no_bash tools = %v", noBashServers[runnerMCPServer].Tools)
	}
	configureClaudeRunner(noBashServers, false, true)
	if !reflect.DeepEqual(noBashServers[runnerMCPServer].Tools, claudeRWNoBashBuiltinNames) {
		t.Fatalf("claude labServers rw_no_bash tools = %v", noBashServers[runnerMCPServer].Tools)
	}
}

func TestContainerArgsWorkspaceTemplateAndCleanupDestroyedSandbox(t *testing.T) {
	root := t.TempDir()
	wsID, envID, engID := NewID(), NewID(), NewID()
	sb := &Sandboxes{
		Root:   root,
		Podman: &Podman{imageID: "0123456789abcdef0123456789abcdef0123456789abcdef0123456789abcdef"},
	}
	desc := environment.Descriptor{
		ID:            envID,
		WorkspaceID:   wsID,
		EngineID:      engID,
		Generation:    1,
		OwnershipKind: environment.OwnershipWorkspace,
		LifecycleKind: environment.LifecycleEphemeral,
		DestroyFiles:  true,
		MemoryMB:      4096,
		PidsLimit:     512,
		NetworkPolicy: environment.NetworkNone,
		ImageRef:      "ghcr.io/example/custom-sandbox:v1",
	}
	args, err := sb.containerArgs(desc)
	if err != nil {
		t.Fatalf("containerArgs failed: %v", err)
	}
	for _, wantFlag := range []string{"--memory=4096m", "--pids-limit=512", "--init", "--network=none", "ghcr.io/example/custom-sandbox:v1"} {
		if !slices.Contains(args, wantFlag) {
			t.Fatalf("expected flag %q in container args %v", wantFlag, args)
		}
	}
	project := environment.SandboxProjectDir(root, wsID, envID)
	if err := os.WriteFile(filepath.Join(project, "temp.txt"), []byte("ephemeral"), 0600); err != nil {
		t.Fatal(err)
	}
	sb.cleanupDestroyedSandbox(desc)
	if _, err := os.Stat(project); !os.IsNotExist(err) {
		t.Fatalf("expected ephemeral sandbox project directory to be deleted, stat err=%v", err)
	}
}
