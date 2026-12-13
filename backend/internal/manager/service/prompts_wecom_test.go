package service

import (
	"strings"
	"testing"
)

func TestWecomCLIPromptOnlyWhenGranted(t *testing.T) {
	for _, mode := range []string{"chat", "task"} {
		for _, grant := range []string{"", "synthetic-not-for-rendering"} {
			cfg := HarnessConfig{Mode: mode, ChatPromptSections: true, WecomCLIGrant: grant, FeishuCLIGrant: "unrelated-grant"}
			ApplyHarnessPrompt(&cfg)
			text := cfg.Configuration.Instruction
			if cfg.ChatTurnInstruction != nil {
				text += *cfg.ChatTurnInstruction
			}
			if strings.Contains(text, "wecom-cli") != (grant != "") || strings.Contains(text, "synthetic-not-for-rendering") || !strings.Contains(text, "lark-cli") {
				t.Fatalf("unexpected CLI prompt for %s", mode)
			}
		}
	}
}
