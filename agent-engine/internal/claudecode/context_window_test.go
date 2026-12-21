package claudecode

import (
	"slices"
	"strings"
	"testing"
)

func envMap(entries []string) map[string]string {
	out := make(map[string]string, len(entries))
	for _, entry := range entries {
		if k, v, ok := strings.Cut(entry, "="); ok {
			out[k] = v
		}
	}
	return out
}

func modelArg(t *testing.T, args []string) string {
	t.Helper()
	idx := slices.Index(args, "--model")
	if idx < 0 || idx+1 >= len(args) {
		t.Fatalf("missing --model in args: %v", args)
	}
	return args[idx+1]
}

func TestContextWindowArgsAndEnvironment(t *testing.T) {
	t.Run("unset context window omits env vars, preserves model, and isolates host env", func(t *testing.T) {
		t.Setenv("CLAUDE_CODE_MAX_CONTEXT_TOKENS", "500000")
		t.Setenv("CLAUDE_CODE_AUTO_COMPACT_WINDOW", "150000")
		c := New(Config{
			Model: "claude-sonnet-4-6", ID: "sess-1", Instruction: "Be helpful.",
			Home: t.TempDir(), State: t.TempDir(), Scratch: t.TempDir(), Key: "sk-ant-test",
		})
		args, err := c.args(t.TempDir())
		if err != nil {
			t.Fatal(err)
		}
		if got := modelArg(t, args); got != "claude-sonnet-4-6" {
			t.Fatalf("--model = %q, want claude-sonnet-4-6", got)
		}
		env := envMap(c.environment())
		if _, ok := env["CLAUDE_CODE_MAX_CONTEXT_TOKENS"]; ok {
			t.Fatalf("unexpected CLAUDE_CODE_MAX_CONTEXT_TOKENS in env: %v", env)
		}
		if _, ok := env["CLAUDE_CODE_AUTO_COMPACT_WINDOW"]; ok {
			t.Fatalf("unexpected CLAUDE_CODE_AUTO_COMPACT_WINDOW in env: %v", env)
		}
	})

	t.Run("third-party Anthropic model and official proxy UUID set CLAUDE_CODE_MAX_CONTEXT_TOKENS without [1m]", func(t *testing.T) {
		for _, tc := range []struct {
			name          string
			model         string
			contextWindow int
			wantMax       string
		}{
			{"minimax_256k", "MiniMax-M4", 256_000, "256000"},
			{"official_proxy_uuid_1m", "550e8400-e29b-41d4-a716-446655440000", 1_000_000, "1000000"},
			{"gateway_2m", "kimi-k3", 2_000_000, "2000000"},
		} {
			t.Run(tc.name, func(t *testing.T) {
				c := New(Config{
					Model: tc.model, ID: "sess-1", Instruction: "Be helpful.", ContextWindow: tc.contextWindow,
					Home: t.TempDir(), State: t.TempDir(), Scratch: t.TempDir(), Key: "sk-ant-test",
				})
				args, err := c.args(t.TempDir())
				if err != nil {
					t.Fatal(err)
				}
				if got := modelArg(t, args); got != tc.model {
					t.Fatalf("--model = %q, want unchanged %q", got, tc.model)
				}
				env := envMap(c.environment())
				if env["CLAUDE_CODE_MAX_CONTEXT_TOKENS"] != tc.wantMax {
					t.Fatalf("CLAUDE_CODE_MAX_CONTEXT_TOKENS = %q, want %q", env["CLAUDE_CODE_MAX_CONTEXT_TOKENS"], tc.wantMax)
				}
				if _, ok := env["CLAUDE_CODE_AUTO_COMPACT_WINDOW"]; ok {
					t.Fatalf("non-claude model should not set CLAUDE_CODE_AUTO_COMPACT_WINDOW: %v", env)
				}
			})
		}
	})

	t.Run("direct 1M-capable Claude models enable [1m] suffix without duplicating it", func(t *testing.T) {
		for _, tc := range []struct {
			model     string
			wantModel string
		}{
			{"claude-sonnet-4-6", "claude-sonnet-4-6[1m]"},
			{"claude-opus-4-6", "claude-opus-4-6[1m]"},
			{"claude-sonnet-4-5-20250929", "claude-sonnet-4-5-20250929[1m]"},
			{"claude-sonnet-4-6[1m]", "claude-sonnet-4-6[1m]"},
		} {
			c := New(Config{
				Model: tc.model, ID: "sess-1", Instruction: "Be helpful.", ContextWindow: 1_000_000,
				Home: t.TempDir(), State: t.TempDir(), Scratch: t.TempDir(), Key: "sk-ant-test",
			})
			args, err := c.args(t.TempDir())
			if err != nil {
				t.Fatal(err)
			}
			if got := modelArg(t, args); got != tc.wantModel {
				t.Fatalf("model %q -> --model %q, want %q", tc.model, got, tc.wantModel)
			}
			env := envMap(c.environment())
			if env["CLAUDE_CODE_MAX_CONTEXT_TOKENS"] != "1000000" || env["CLAUDE_CODE_AUTO_COMPACT_WINDOW"] != "1000000" {
				t.Fatalf("unexpected env for 1M Claude model: %v", env)
			}
		}
	})

	t.Run("direct non-1M Claude models never get [1m] suffix", func(t *testing.T) {
		for _, model := range []string{"claude-haiku-4-5", "claude-opus-4-5", "claude-3-5-sonnet-20241022"} {
			c := New(Config{
				Model: model, ID: "sess-1", Instruction: "Be helpful.", ContextWindow: 1_000_000,
				Home: t.TempDir(), State: t.TempDir(), Scratch: t.TempDir(), Key: "sk-ant-test",
			})
			args, err := c.args(t.TempDir())
			if err != nil {
				t.Fatal(err)
			}
			if got := modelArg(t, args); got != model {
				t.Fatalf("non-1M model %q unexpectedly rewritten to %q", model, got)
			}
		}
	})

	t.Run("direct Claude model with capped window sets CLAUDE_CODE_AUTO_COMPACT_WINDOW within supported bounds", func(t *testing.T) {
		c := New(Config{
			Model: "claude-opus-4-7", ID: "sess-1", Instruction: "Be helpful.", ContextWindow: 200_000,
			Home: t.TempDir(), State: t.TempDir(), Scratch: t.TempDir(), Key: "sk-ant-test",
		})
		args, err := c.args(t.TempDir())
		if err != nil {
			t.Fatal(err)
		}
		if got := modelArg(t, args); got != "claude-opus-4-7" {
			t.Fatalf("--model = %q, want claude-opus-4-7", got)
		}
		env := envMap(c.environment())
		if env["CLAUDE_CODE_AUTO_COMPACT_WINDOW"] != "200000" {
			t.Fatalf("CLAUDE_CODE_AUTO_COMPACT_WINDOW = %q, want 200000", env["CLAUDE_CODE_AUTO_COMPACT_WINDOW"])
		}

		small := New(Config{
			Model: "claude-sonnet-4-6", ID: "sess-1", Instruction: "Be helpful.", ContextWindow: 65_536,
			Home: t.TempDir(), State: t.TempDir(), Scratch: t.TempDir(), Key: "sk-ant-test",
		})
		smallEnv := envMap(small.environment())
		if _, ok := smallEnv["CLAUDE_CODE_AUTO_COMPACT_WINDOW"]; ok {
			t.Fatalf("below-100k Claude window should not set invalid CLAUDE_CODE_AUTO_COMPACT_WINDOW: %v", smallEnv)
		}
		if smallEnv["CLAUDE_CODE_MAX_CONTEXT_TOKENS"] != "65536" {
			t.Fatalf("CLAUDE_CODE_MAX_CONTEXT_TOKENS = %q, want 65536", smallEnv["CLAUDE_CODE_MAX_CONTEXT_TOKENS"])
		}
	})
}
