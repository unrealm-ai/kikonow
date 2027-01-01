package compaction

import (
	"strings"
	"testing"
)

func TestResolveContextWindowAndBudgetStrategies(t *testing.T) {
	if got := ResolveContextWindow(512_000, "deepseek-chat"); got != 512_000 {
		t.Fatalf("configured context window = %d, want 512000", got)
	}
	if got := ResolveContextWindow(0, "gemini-2.5-pro"); got != 1_000_000 {
		t.Fatalf("gemini-2.5-pro context window = %d, want 1000000", got)
	}
	if got := ResolveContextWindow(0, "deepseek-reasoner"); got != 128_000 {
		t.Fatalf("deepseek context window = %d, want 128000", got)
	}
	if got := ResolveContextWindow(0, "claude-sonnet-4"); got != 200_000 {
		t.Fatalf("claude context window = %d, want 200000", got)
	}
	if got := ResolveContextWindow(0, "custom-unknown-model"); got != DefaultContextWindow {
		t.Fatalf("default context window = %d, want %d", got, DefaultContextWindow)
	}

	piChat := EvaluateBudget(BudgetInput{Harness: "pi", Mode: "chat", ModelID: "deepseek-chat", EstimatedTokens: 100_000})
	if !piChat.ShouldCompact || piChat.Strategy != StrategyPiAsync {
		t.Fatalf("unexpected pi chat decision: %+v", piChat)
	}
	piTask := EvaluateBudget(BudgetInput{Harness: "pi", Mode: "task", ModelID: "deepseek-chat", EstimatedTokens: 110_000})
	if !piTask.ShouldCompact || piTask.Strategy != StrategyPiTaskCompact {
		t.Fatalf("unexpected pi task decision: %+v", piTask)
	}
	codex := EvaluateBudget(BudgetInput{Harness: "codex", Mode: "task", ModelID: "gpt-4o", EstimatedTokens: 115_000})
	if !codex.ShouldCompact || codex.Strategy != StrategyStructuredRollover {
		t.Fatalf("unexpected codex decision: %+v", codex)
	}
	claude := EvaluateBudget(BudgetInput{Harness: "claude_code", Mode: "chat", ModelID: "claude-sonnet-4", EstimatedTokens: 160_000})
	if !claude.ShouldCompact || claude.Strategy != StrategyStructuredRollover {
		t.Fatalf("unexpected claude decision: %+v", claude)
	}
	under := EvaluateBudget(BudgetInput{Harness: "pi", Mode: "chat", ModelID: "gemini-2.5-pro", EstimatedTokens: 100_000})
	if under.ShouldCompact || under.Strategy != StrategyNone {
		t.Fatalf("expected no compaction at 10%% usage: %+v", under)
	}

	prompt := BuildRolloverPrompt("Plan v2 approved by reviewer.", []PreservedTaskCard{
		{TaskID: "t-1", Title: "New Feature", State: "working", PlanVersion: 2, WaitingConfirmation: true},
	})
	for _, want := range []string{"task_id=t-1", `title="New Feature"`, "plan_version=v2", "waiting_confirmation=true", "Plan v2 approved by reviewer."} {
		if !strings.Contains(prompt, want) {
			t.Fatalf("rollover prompt missing %q: %s", want, prompt)
		}
	}
}
