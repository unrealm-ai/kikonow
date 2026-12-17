package runtime

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/unrealm-ai/kikoteam/agent-engine/internal/integration"
	"github.com/unrealm-ai/kikoteam/agent-engine/internal/repository"
)

func TestClaudeCodePrivateGroupNativeState(t *testing.T) {
	root, temp := t.TempDir(), filepath.Join(t.TempDir(), "runtime")
	w := repository.Work{WorkspaceID: NewID(), Assignment: repository.Assignment{SessionID: NewID()}}
	for _, lane := range []groupNativeLane{{isolated: true, persistent: true, key: "actor-one"}, {isolated: true, persistent: true, key: "actor-two"}} {
		record, state, cwd, _, id, resume, err := prepareClaudeCodeDirectories(root, w, temp, NewID(), lane, false)
		if err != nil {
			t.Fatal(err)
		}
		if state != record || cwd != filepath.Join(temp, "work") || resume || !strings.HasSuffix(state, filepath.Join("cc", "group-contexts", lane.key)) {
			t.Fatal("invalid isolated group state")
		}
		if err = writeCodexSessionRecord(record, id, claudeCodeHarness); err != nil {
			t.Fatal(err)
		}
		_, _, _, _, next, resume, err := prepareClaudeCodeDirectories(root, w, temp, "", lane, false)
		if err != nil || !resume || next != id {
			t.Fatalf("group resume: %v %t", err, resume)
		}
	}
	_, state, _, _, _, resume, err := prepareClaudeCodeDirectories(root, w, temp, NewID(), groupNativeLane{isolated: true}, true)
	if err != nil || resume || state != filepath.Join(temp, "cc") {
		t.Fatalf("ephemeral state: %s %v %t", state, err, resume)
	}
	if info, err := os.Stat(state); err != nil || info.Mode().Perm() != 0700 {
		t.Fatal("ephemeral state not private")
	}
}

func TestClaudeCodeAcceptsOnlyMessages(t *testing.T) {
	var cfg integration.HarnessConfig
	cfg.Configuration.Harness = claudeCodeHarness
	for _, protocol := range []string{"anthropic_messages", "chat_completions", "openai_responses", "codex_local"} {
		cfg.Configuration.Protocol = protocol
		if (validateHarness(cfg) == nil) != (protocol == "anthropic_messages") {
			t.Fatalf("unexpected validation for %s", protocol)
		}
	}
}
