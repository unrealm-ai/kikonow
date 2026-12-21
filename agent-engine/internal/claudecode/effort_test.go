package claudecode

import (
	"slices"
	"strings"
	"testing"
)

func TestEffortArgsAndEnvironmentIsolation(t *testing.T) {
	t.Run("omits --effort when unset", func(t *testing.T) {
		c := New(Config{Model: "claude-opus-4-6", ID: "sess-1", Instruction: "Be helpful."})
		args, err := c.args(t.TempDir())
		if err != nil {
			t.Fatal(err)
		}
		if slices.Contains(args, "--effort") {
			t.Fatalf("expected no --effort flag when Effort is empty, got %v", args)
		}
	})

	t.Run("passes --effort for every supported Claude Code level", func(t *testing.T) {
		for _, effort := range []string{"low", "medium", "high", "xhigh", "max"} {
			c := New(Config{Model: "claude-opus-4-6", ID: "sess-1", Instruction: "Be helpful.", Effort: effort})
			args, err := c.args(t.TempDir())
			if err != nil {
				t.Fatalf("effort %q: %v", effort, err)
			}
			idx := slices.Index(args, "--effort")
			if idx < 0 || idx+1 >= len(args) || args[idx+1] != effort {
				t.Fatalf("effort %q not passed via --effort: %v", effort, args)
			}
		}
	})

	t.Run("rejects unsupported effort levels", func(t *testing.T) {
		for _, bad := range []string{"off", "minimal", "ultra", "bogus"} {
			c := New(Config{Model: "claude-opus-4-6", ID: "sess-1", Instruction: "Be helpful.", Effort: bad})
			if _, err := c.args(t.TempDir()); err == nil {
				t.Fatalf("expected error for unsupported Claude Code effort %q", bad)
			}
		}
	})

	t.Run("does not inherit host CLAUDE_CODE_EFFORT_LEVEL", func(t *testing.T) {
		t.Setenv("CLAUDE_CODE_EFFORT_LEVEL", "low")
		c := New(Config{Home: t.TempDir(), State: t.TempDir(), Scratch: t.TempDir(), Key: "sk-ant-test", Effort: "high"})
		for _, entry := range c.environment() {
			if strings.HasPrefix(strings.ToUpper(entry), "CLAUDE_CODE_EFFORT_LEVEL=") {
				t.Fatalf("host CLAUDE_CODE_EFFORT_LEVEL leaked into child environment: %s", entry)
			}
		}
	})
}
